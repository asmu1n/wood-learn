"""Run the quiz, user, and web retrieval HTTP acceptance cases against a disposable PostgreSQL database."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import socket
import subprocess
from tempfile import TemporaryDirectory
from threading import Lock, Thread
import time
from urllib.error import HTTPError, URLError
from urllib.parse import parse_qs, urlsplit
from urllib.request import ProxyHandler, Request, build_opener
from uuid import uuid4


PAPER = {
    "title": "Go 基础",
    "summary": "检查声明、零值以及切片。",
    "questions": [
        {
            "id": "model-1", "type": "single", "stem": "哪个关键字声明常量？",
            "options": [
                {"id": "A", "text": "const"}, {"id": "B", "text": "var"},
                {"id": "C", "text": "type"}, {"id": "D", "text": "func"},
            ],
            "difficulty": "easy", "knowledgePoint": "声明",
            "correctOptionIds": ["A"], "explanation": "const 声明常量。",
        },
        {
            "id": "model-2", "type": "multiple", "stem": "哪些是 Go 内置类型？",
            "options": [
                {"id": "A", "text": "int"}, {"id": "B", "text": "class"},
                {"id": "C", "text": "bool"}, {"id": "D", "text": "arraylist"},
            ],
            "difficulty": "easy", "knowledgePoint": "内置类型",
            "correctOptionIds": ["A", "C"], "explanation": "int 和 bool 是内置类型。",
        },
        {
            "id": "model-3", "type": "judge", "stem": "切片的零值是 nil。",
            "options": [{"id": "A", "text": "正确"}, {"id": "B", "text": "错误"}],
            "difficulty": "easy", "knowledgePoint": "切片",
            "correctOptionIds": ["A"], "explanation": "未经初始化的切片为 nil。",
        },
    ],
}


SEARCH_URL = "https://example.org/clearstone"
EXTRACT_URL = "https://example.org/notes"
MISSING_URL = "https://example.org/missing"
UNAVAILABLE_URL = "https://example.org/unavailable"
SEARCH_FACT = "澄石计划的启动日期是 2031 年 4 月 12 日"
EXTRACT_FACT = "蓝杉计划的档案编号是 A-417X"


class FixtureProviders(BaseHTTPRequestHandler):
    used_codes = set()
    tavily_calls = []
    lock = Lock()

    def do_GET(self):
        url = urlsplit(self.path)
        query = parse_qs(url.query)
        if url.path != "/sns/jscode2session" or any(
            query.get(field) != [value] for field, value in {
                "appid": "fixture-app", "secret": "fixture-wechat-secret",
                "grant_type": "authorization_code",
            }.items()
        ):
            self.send_error(400)
            return
        code = query.get("js_code", [""])[0]
        if code == "upstream-error":
            self.send_error(503)
            return
        with self.lock:
            if not code.startswith("login-"):
                result = {"errcode": 40029}
            elif code in self.used_codes:
                result = {"errcode": 40163}
            else:
                self.used_codes.add(code)
                result = {"openid": code.rsplit("-", 1)[0], "session_key": "wechat-fixture-session"}
        self.write_json(result)

    def do_POST(self):
        if self.path in ("/tavily/search", "/tavily/extract"):
            self.tavily()
            return
        if self.path != "/chat/completions" or self.headers.get("Authorization") != "Bearer fixture-key":
            self.send_error(400)
            return
        request = self.read_request()
        if request.get("model") != "deepseek-ai/DeepSeek-V4.1-Flash":
            self.send_error(400, "unexpected model")
            return
        if request.get("response_format") != {"type": "json_object"}:
            self.send_error(400, "expected json_object")
            return
        messages = []
        for message in request["messages"]:
            content = message["content"]
            if isinstance(content, str):
                messages.append(content)
            else:
                messages.extend(part["text"] for part in content if part["type"] == "text")
        messages = "\n".join(messages)
        if "qa-model-timeout" in messages:
            time.sleep(3)
        if "判分" in messages:
            if '"correctCount":0' in messages:
                self.send_error(400)
                return
            assert '"correctCount":2' in messages, messages
            result = {"summary": "声明与类型掌握良好。", "recommendations": ["复习切片零值。"]}
        elif "qa-web-" in messages:
            facts = []
            if SEARCH_FACT in messages:
                facts.append(("澄石计划何时启动？", "2031 年 4 月 12 日"))
            if EXTRACT_FACT in messages:
                facts.append(("蓝杉计划的档案编号是什么？", "A-417X"))
            assert "fixture-content-after-limit" not in messages
            questions = PAPER["questions"].copy()
            for i, (stem, answer) in enumerate(facts):
                questions[i] = {
                    **PAPER["questions"][0], "stem": stem, "knowledgePoint": "网页材料",
                    "options": [{"id": key, "text": text} for key, text in
                                zip("ABCD", [answer, "备选一", "备选二", "备选三"])],
                    "explanation": f"网页材料中记载了 {answer}。",
                }
            result = {**PAPER, "questions": questions}
        elif "qa-invalid-output" in messages:
            result = {**PAPER, "questions": []}
        else:
            result = PAPER

        self.write_json({
            "id": "fixture-1",
            "object": "chat.completion",
            "created": 1,
            "model": request["model"],
            "choices": [{
                "index": 0, "finish_reason": "stop",
                "message": {"role": "assistant", "content": json.dumps(result, ensure_ascii=False)},
            }],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
        })

    def tavily(self):
        if self.headers.get("Authorization") != "Bearer fixture-tavily-key":
            self.send_error(401)
            return
        request = self.read_request()
        with self.lock:
            self.tavily_calls.append((self.path, request))
        if self.path == "/tavily/search":
            query = request["query"]
            assert request["search_depth"] == "basic" and request["max_results"] == 3
            if "qa-web-search-error" in query:
                self.send_error(503)
                return
            if "qa-web-search-timeout" in query:
                time.sleep(0.6)
            if "qa-web-search-empty" in query:
                self.write_json({"results": []})
                return
            self.write_json({"results": [
                {"url": SEARCH_URL, "title": "澄石计划", "content": SEARCH_FACT},
                {"url": "http://localhost/source", "title": "非公开链接", "content": "不可用"},
            ]})
            return

        urls = request["urls"]
        assert request["format"] == "text" and request["extract_depth"] == "basic"
        if UNAVAILABLE_URL in urls:
            self.send_error(503)
            return
        results = [
            {"url": url, "raw_content": EXTRACT_FACT + "长" * 1600 + "fixture-content-after-limit"}
            for url in urls if url != MISSING_URL
        ]
        failed = [{"url": url, "error": "unavailable"} for url in urls if url == MISSING_URL]
        self.write_json({"results": results, "failed_results": failed})

    def write_json(self, payload):
        body = json.dumps(payload).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        try:
            self.end_headers()
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError):
            pass

    def read_request(self):
        size = int(self.headers["Content-Length"])
        return json.loads(self.rfile.read(size))

    def log_message(self, *_):
        pass


class Client:
    def __init__(self, base, token=""):
        self.base = base
        self.token = token
        self.opener = build_opener(ProxyHandler({}))

    def request(self, path, status, *, payload=None, code=0, show=True, key=None, method=None):
        request = Request(self.base + path, method=method)
        if self.token:
            request.add_header("Authorization", f"Bearer {self.token}")
        if key:
            request.add_header("Idempotency-Key", key)
        if payload is not None:
            request.data = json.dumps(payload).encode()
            request.add_header("Content-Type", "application/json")
        try:
            response = self.opener.open(request, timeout=3)
        except HTTPError as error:
            response = error
        with response:
            body = json.load(response)
            assert response.status in (status if isinstance(status, tuple) else (status,)), (path, response.status, body)
            assert response.headers.get_content_type() == "application/json", path
            if path != "/health":
                assert set(body) == {"code", "data", "message"} and body["code"] == code, (path, body)
                if code == 0:
                    assert body["message"] == "ok", body
                else:
                    assert body["data"] is None and body["message"], body
            if show:
                print(f"{request.get_method()} {path} -> {response.status} {json.dumps(body, ensure_ascii=False)}")
            return body, response.headers, response.status

    def poll(self, path, expected):
        deadline = time.monotonic() + 12
        while time.monotonic() < deadline:
            body, _, _ = self.request(path, 200, show=False)
            data = body["data"]
            if data["status"] in {"completed", "failed"}:
                assert data["status"] == expected, (path, data)
                print(f"GET {path} -> 200 {json.dumps(body, ensure_ascii=False)}")
                return data
            assert data["status"] in {"pending", "running"}, (path, data)
            time.sleep(0.1)
        raise AssertionError(f"{path} did not finish")


def server_environment(dsn, address):
    return {
        **os.environ,
        "HTTP_ADDR": address,
        "POSTGRES_DSN": dsn,
        "SILICONFLOW_API_KEY": "fixture-key",
        "WOOD_TEST_EMBEDDING_API_KEY": "fixture-embedding-key",
        "WECHAT_APP_SECRET": "fixture-wechat-secret",
        "TAVILY_API_KEY": "fixture-tavily-key",
        "DASHSCOPE_API_KEY": "fixture-image-key",
        "APP_R2_ACCESS_KEY_ID": "fixture-storage-id",
        "APP_R2_SECRET_ACCESS_KEY": "fixture-storage-key",
    }


def verify_startup_validation(binary, dsn, config):
    for variable in ("POSTGRES_DSN", "TAVILY_API_KEY", "DASHSCOPE_API_KEY", "APP_R2_SECRET_ACCESS_KEY"):
        env = server_environment(dsn, "127.0.0.1:0")
        env[variable] = ""
        process = subprocess.run([binary, "-config", config], env=env, capture_output=True, text=True, timeout=5)
        assert process.returncode == 1 and "server.config_failed" in process.stderr, process.stderr
        assert variable in process.stderr and "server.listening" not in process.stderr, process.stderr
    print("PASS: missing required credentials prevent the HTTP server from starting")


@contextmanager
def run_server(binary, dsn, model_config):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    env = server_environment(dsn, f"127.0.0.1:{port}")
    process = subprocess.Popen([binary, "-config", model_config], env=env)
    client = Client(f"http://127.0.0.1:{port}")
    try:
        deadline = time.monotonic() + 20
        while time.monotonic() < deadline:
            try:
                client.request("/health", 200, show=False)
                break
            except URLError:
                if process.poll() is not None:
                    raise RuntimeError(f"server exited with code {process.returncode}")
                time.sleep(0.1)
        else:
            raise RuntimeError("server did not start")
        yield client
    finally:
        if process.poll() is None:
            process.terminate()
        try:
            process.wait(timeout=10)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait()
            raise


def create_quiz(client, topic, **web):
    body, headers, _ = client.request("/api/quizzes/tasks", 202, payload={
        "topic": topic, "questionCount": 3, "difficulty": "easy", **web,
    })
    path = f'/api/quizzes/tasks/{body["data"]["taskId"]}'
    assert headers["Location"] == path
    return path


def answers(option_ids):
    return {"answers": [
        {"questionId": f"q{index}", "selectedOptionIds": options}
        for index, options in enumerate(option_ids, 1)
    ]}


def login(client, code):
    body, headers, _ = client.request("/api/auth/wechat/login", 200, payload={"code": code}, show=False)
    assert headers["Cache-Control"] == "no-store"
    data = body["data"]
    assert set(data) == {"userId", "token", "expiresAt"}
    return Client(client.base, data["token"]), data["userId"]


def submission(client, path, payload, key, status):
    body, headers, actual_status = client.request(path, status, payload=payload, key=key, show=False)
    data = body["data"]
    report_path = f'/api/quizzes/submissions/{data["submissionId"]}/report'
    assert headers["Location"] == report_path
    return data, report_path, actual_status


def verify(binary, dsn, model_config):
    run_id = uuid4().hex
    login_path = "/api/auth/wechat/login"
    with run_server(binary, dsn, model_config) as anonymous:
        for path in ("/api/me", "/api/quizzes/submissions", "/api/quizzes/tasks/no-access",
                     "/api/quizzes/submissions/no-access/report"):
            anonymous.request(path, 401, code=40100)
        anonymous.request("/api/quizzes/tasks", 401, payload={}, code=40100)
        anonymous.request("/api/quizzes/no-access/submissions", 401, payload={}, code=40100)
        anonymous.request(login_path, 401, payload={"code": "invalid"}, code=40100)
        anonymous.request(login_path, 503, payload={"code": "upstream-error"}, code=50300)
        client, user_id = login(anonymous, f"login-{run_id}-a-1")
        again, same_id = login(anonymous, f"login-{run_id}-a-2")
        other, other_id = login(anonymous, f"login-{run_id}-b-1")
        assert user_id == same_id and user_id != other_id and client.token != again.token
        anonymous.request(login_path, 401, payload={"code": f"login-{run_id}-a-1"}, code=40100)
        Client(anonymous.base, "a" * 43).request("/api/me", 401, code=40100)
        assert again.request("/api/me", 200)[0]["data"]["totalXp"] == 0
        nickname = "学" * 100
        avatar_url = "https://example.org/user-avatar.png"
        for method in ("PATCH", "POST"):
            anonymous.request("/api/me", 401, payload={"nickname": nickname}, code=40100, method=method)
            for patch in ({}, {"nickname": nickname + "超"}, {"avatarUrl": "javascript:alert(1)"}):
                client.request("/api/me", 400, payload=patch, code=40000, method=method)
        updated = client.request("/api/me", 200, payload={
            "nickname": nickname, "avatarUrl": avatar_url,
        }, method="PATCH")[0]["data"]
        assert updated["nickname"] == nickname and updated["avatarUrl"] == avatar_url
        cleared = client.request("/api/me", 200, payload={"avatarUrl": ""}, method="POST")[0]["data"]
        assert cleared["avatarUrl"] == "" and cleared["nickname"] == nickname
        updated = client.request("/api/me", 200, payload={"avatarUrl": avatar_url}, method="PATCH")[0]["data"]
        assert updated["nickname"] == nickname and updated["avatarUrl"] == avatar_url
        assert other.request("/api/me", 200)[0]["data"]["nickname"] == ""


        for env in ("WOOD_TEST_LEGACY_TASK_PATH", "WOOD_TEST_LEGACY_REPORT_PATH"):
            if path := os.environ.get(env):
                client.request(path, 404, code=40001)

        client.request("/api/quizzes/tasks", 400, payload={"topic": " ", "questionCount": 3}, code=40000)
        client.request("/api/quizzes/tasks", 400, payload={"topic": "Go", "questionCount": 2}, code=40000)
        client.request("/api/quizzes/tasks/invalid", 404, code=40001)
        client.request("/api/quizzes/tasks/00000000-0000-4000-8000-000000000000", 404, code=40001)
        client.request("/api/quizzes/submissions/00000000-0000-4000-8000-000000000000/report", 404, code=40001)

        quiz_path = create_quiz(client, "Go 基础")
        other.request(quiz_path, 404, code=40001)
        quiz = client.poll(quiz_path, "completed")["result"]
        assert {question["id"] for question in quiz["questions"]} == {"q1", "q2", "q3"}
        assert all(set(question) == {
            "id", "type", "stem", "options", "difficulty", "knowledgePoint",
        } for question in quiz["questions"])

        path = f'/api/quizzes/{quiz["quizId"]}/submissions'
        payload = answers([["A"], ["C", "A"], ["B"]])
        payload["answers"][0]["durationMs"] = 1200
        payload["answers"][2]["durationMs"] = 0
        invalid_duration = answers([["A"], ["A", "C"], ["B"]])
        invalid_duration["answers"][0]["durationMs"] = -1
        key = str(uuid4())
        for invalid in (
            answers([["Z"], ["A", "C"], ["A"]]),
            answers([["A"], ["A", "A"], ["A"]]),
            answers([["A"]]),
            invalid_duration,
        ):
            client.request(path, 400, payload=invalid, code=40000, key=key)
        client.request(path, 400, payload=payload, code=40000)
        client.request(path, 400, payload=payload, code=40000, key="00000000-0000-0000-0000-000000000000")
        other.request(path, 404, payload=payload, code=40001, key=key)

        with ThreadPoolExecutor(max_workers=6) as pool:
            submissions = list(pool.map(
                lambda _: submission(client, path, payload, key, (200, 201)), range(6)
            ))
        assert sorted(item[2] for item in submissions) == [200] * 5 + [201]
        score, report_path, _ = submissions[0]
        assert all(item[:2] == (score, report_path) for item in submissions)
        print("Concurrent retries -> one HTTP 201 and five HTTP 200 with the same submission")
        assert score["correctCount"] == 2 and score["experienceGained"] == 14
        assert [item["correct"] for item in score["results"]] == [True, True, False]
        reordered = answers([["A"], ["A", "C"], ["B"]])
        reordered["answers"][0]["durationMs"] = 1200
        reordered["answers"][2]["durationMs"] = 0
        assert submission(client, path, reordered, key.upper(), 200)[0] == score
        reordered["answers"][0]["durationMs"] = 1201
        client.request(path, 409, payload=reordered, code=40900, key=key)
        wrong = answers([["B"], ["C"], ["B"]])
        client.request(path, 409, payload=wrong, code=40900, key=key)

        assert client.request("/api/me", 200)[0]["data"] == {
            "id": user_id, "submissionCount": 1, "totalXp": 14, "correctCount": 2, "questionCount": 3,
            "nickname": nickname, "avatarUrl": avatar_url, "averageAccuracy": 67,
        }
        page = client.request("/api/quizzes/submissions?pageSize=1", 200)[0]["data"]
        assert page["total"] == 1 and page["items"][0]["submissionId"] == score["submissionId"]
        other.request(report_path, 404, code=40001)
        assert other.request("/api/quizzes/submissions", 200)[0]["data"]["items"] == []
        assert other.request("/api/me", 200)[0]["data"]["totalXp"] == 0
        default_page = client.request("/api/quizzes/submissions", 200)[0]["data"]
        assert default_page["page"] == 1 and default_page["pageSize"] == 10
        for query in ("page=", "pageSize=", "page=0", "pageSize=0", "page=invalid", "page=1000001", "pageSize=51"):
            client.request(f"/api/quizzes/submissions?{query}", 400, code=40000)

        report = client.poll(report_path, "completed")
        assert all(report[field] == value for field, value in score.items())
        assert report["feedback"]["recommendations"]
        detail_path = f'/api/quizzes/submissions/{score["submissionId"]}'
        anonymous.request(detail_path, 401, code=40100)
        other.request(detail_path, 404, code=40001)
        detail = client.request(detail_path, 200)[0]["data"]
        assert detail["topic"] == "Go 基础" and detail["quiz"] == quiz and detail["report"] == report
        assert detail["averageDurationMs"] == 600
        assert [item.get("durationMs") for item in detail["report"]["results"]] == [1200, None, 0]


        wrong_score, failed_report_path, _ = submission(client, path, wrong, str(uuid4()), 201)
        assert wrong_score["correctCount"] == 0 and wrong_score["experienceGained"] == 10
        failed_report = client.poll(failed_report_path, "failed")
        assert all(failed_report[field] == value for field, value in wrong_score.items())
        assert "feedback" not in failed_report and failed_report["error"]
        old_style = client.request(f'/api/quizzes/submissions/{wrong_score["submissionId"]}', 200)[0]["data"]
        assert "averageDurationMs" not in old_style
        assert all("durationMs" not in item for item in old_style["report"]["results"])

        profile = client.request("/api/me", 200)[0]["data"]
        assert profile["totalXp"] == 24 and profile["submissionCount"] == 2

        pages = [client.request(f"/api/quizzes/submissions?page={page}&pageSize=1", 200)[0]["data"] for page in (1, 2)]
        assert all(page["total"] == 2 and len(page["items"]) == 1 for page in pages)
        assert {page["items"][0]["submissionId"] for page in pages} == {
            score["submissionId"], wrong_score["submissionId"],
        }

        incorrect = client.poll(create_quiz(client, "qa-invalid-output"), "failed")
        assert "result" not in incorrect and incorrect["error"]
        timeout = client.poll(create_quiz(client, "qa-model-timeout"), "failed")
        assert "result" not in timeout and "超时" in timeout["error"]

    with run_server(binary, dsn, model_config) as anonymous:
        client = Client(anonymous.base, client.token)
        assert client.request(quiz_path, 200)[0]["data"]["result"] == quiz
        assert client.request(report_path, 200)[0]["data"] == report
        assert client.request(failed_report_path, 200)[0]["data"] == failed_report
        assert submission(client, path, payload, key, 200)[0] == score
        assert client.request("/api/me", 200)[0]["data"] == profile
        assert client.request(detail_path, 200)[0]["data"] == detail

    expired_config = model_config.with_name("short-session.yml")
    expired_config.write_text(model_config.read_text().replace("session_ttl: 720h", "session_ttl: 3s"))
    with run_server(binary, dsn, expired_config) as anonymous:
        client, _ = login(anonymous, f"login-{run_id}-a-expiry")
        client.request("/api/me", 200)
        time.sleep(3.1)
        client.request("/api/me", 401, code=40100)

    print("PASS: WeChat login, profile edits, timed history detail, idempotency, XP, expiry, and restart")


def verify_web(binary, dsn, model_config):
    run_id = uuid4().hex

    with run_server(binary, dsn, model_config) as anonymous:
        client, _ = login(anonymous, f"login-{run_id}-web-1")
        calls = FixtureProviders.tavily_calls
        before = len(calls)
        ordinary = client.poll(create_quiz(client, "qa-web-no-opt-in"), "completed")["result"]
        assert "sources" not in ordinary and "webNotices" not in ordinary and len(calls) == before

        search_path = create_quiz(client, "qa-web-search", webSearch=True)
        search = client.poll(search_path, "completed")["result"]
        assert search["sources"] == [{"url": SEARCH_URL, "title": "澄石计划", "kind": "search"}]
        assert "webNotices" not in search and len(calls) == before + 1
        assert search["questions"][0]["stem"] == "澄石计划何时启动？"
        assert search["questions"][0]["options"][0]["text"] == "2031 年 4 月 12 日"
        assert "correctOptionIds" not in search["questions"][0]

        extraction = client.poll(create_quiz(
            client, "qa-web-extract", sourceUrls=[EXTRACT_URL, EXTRACT_URL + "#section"]
        ), "completed")["result"]
        assert extraction["sources"] == [{"url": EXTRACT_URL, "kind": "extract"}]
        assert extraction["questions"][0]["options"][0]["text"] == "A-417X"
        assert calls[-1] == ("/tavily/extract", {
            "urls": [EXTRACT_URL], "extract_depth": "basic", "format": "text",
        })

        combined_path = create_quiz(client, "qa-web-combined", webSearch=True, sourceUrls=[EXTRACT_URL, MISSING_URL])
        both = client.poll(combined_path, "completed")["result"]
        assert {item["kind"] for item in both["sources"]} == {"search", "extract"}
        assert both["webNotices"][0]["code"] == "extract_partial"
        assert {question["options"][0]["text"] for question in both["questions"]} >= {
            "2031 年 4 月 12 日", "A-417X",
        }
        assert len(calls) == before + 4

        for topic, fields, expected in (
            ("qa-web-search-error", {"webSearch": True}, "search_unavailable"),
            ("qa-web-search-timeout", {"webSearch": True}, "search_unavailable"),
            ("qa-web-search-empty", {"webSearch": True}, "search_empty"),
            ("qa-web-extract-error", {"sourceUrls": [UNAVAILABLE_URL]}, "extract_unavailable"),
            ("qa-web-extract-empty", {"sourceUrls": [MISSING_URL]}, "extract_empty"),
        ):
            fallback = client.poll(create_quiz(client, topic, **fields), "completed")["result"]
            assert fallback["webNotices"][0]["code"] == expected and "sources" not in fallback
            assert fallback["questions"][0]["stem"] == PAPER["questions"][0]["stem"]

        before = len(calls)
        for urls in (
            ["http://127.0.0.1/"],
            ["http://100.100.100.200/"],
            ["https://data.internal/report"],
            ["https://user:password@example.org/"],
            ["file:///tmp/source"],
            [SEARCH_URL, EXTRACT_URL, MISSING_URL, UNAVAILABLE_URL],
        ):
            client.request("/api/quizzes/tasks", 400, payload={
                "topic": "qa-web-invalid-link", "questionCount": 3, "sourceUrls": urls,
            }, code=40000)
        assert len(calls) == before

    with run_server(binary, dsn, model_config) as restarted:
        client = Client(restarted.base, client.token)
        assert client.request(search_path, 200)[0]["data"]["result"] == search
        assert client.request(combined_path, 200)[0]["data"]["result"] == both
        assert len(calls) == before

    print("PASS: Tavily search, extraction, grounded prompts, notices, links, and persisted sources")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--pdf-command", default="pdftotext")
    args = parser.parse_args()
    dsn = os.environ.get("WOOD_TEST_POSTGRES_DSN")
    if not dsn:
        parser.error("WOOD_TEST_POSTGRES_DSN must point to a disposable PostgreSQL database")

    model = ThreadingHTTPServer(("127.0.0.1", 0), FixtureProviders)
    thread = Thread(target=model.serve_forever, daemon=True)
    thread.start()
    try:
        with TemporaryDirectory() as directory:
            config = Path(directory) / "config.yml"
            config.write_text(f"""\
http:
  address: "${{HTTP_ADDR}}"
database:
  dsn: "${{POSTGRES_DSN}}"
llm:
  provider: fixture
  api_key: "${{SILICONFLOW_API_KEY}}"
  base_url: "http://127.0.0.1:{model.server_port}"
  model: deepseek-ai/DeepSeek-V4.1-Flash
  timeout: 1s
wechat:
  app_id: fixture-app
  app_secret: "${{WECHAT_APP_SECRET}}"
  code_to_session_url: "http://127.0.0.1:{model.server_port}/sns/jscode2session"
  timeout: 1s
  session_ttl: 720h
knowledge:
  max_documents_per_user: 10
  parse_timeout: 15s
  pdf_command: {json.dumps(args.pdf_command)}
rag:
  timeout: 1s
  embedding:
    base_url: "http://127.0.0.1:{model.server_port}/embedding"
    model: fixture-embedding
    dimensions: 1024
    api_key: "${{WOOD_TEST_EMBEDDING_API_KEY}}"
tavily:
  api_key: "${{TAVILY_API_KEY}}"
  base_url: "http://127.0.0.1:{model.server_port}/tavily"
  timeout: 250ms
images:
  endpoint: "http://127.0.0.1:{model.server_port}/unused-images"
  model: fixture-image
  size: "1024*1024"
  timeout: 2s
  concurrency: 1
  daily_limit: 2
  download_hosts: ["127.0.0.1"]
  api_key: "${{DASHSCOPE_API_KEY}}"
r2:
  endpoint: "http://127.0.0.1:{model.server_port}"
  bucket: fixture-bucket
  timeout: 2s
  access_key_id: "${{APP_R2_ACCESS_KEY_ID}}"
  secret_access_key: "${{APP_R2_SECRET_ACCESS_KEY}}"
""", encoding="utf-8")
            binary = str(args.binary.resolve())
            verify_startup_validation(binary, dsn, config)
            verify(binary, dsn, config)
            verify_web(binary, dsn, config)
    finally:
        model.shutdown()
        model.server_close()
        thread.join()


if __name__ == "__main__":
    main()
