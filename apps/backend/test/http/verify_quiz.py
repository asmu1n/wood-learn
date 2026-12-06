"""Run the batch-one HTTP acceptance cases against a disposable MySQL database."""
import argparse
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import socket
import subprocess
from tempfile import TemporaryDirectory
from threading import Thread
import time
from urllib.error import HTTPError, URLError
from urllib.request import ProxyHandler, Request, build_opener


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


class FixtureModel(BaseHTTPRequestHandler):
    def do_POST(self):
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
        elif "qa-invalid-output" in messages:
            result = {**PAPER, "questions": []}
        else:
            result = PAPER

        body = json.dumps({
            "id": "fixture-1",
            "object": "chat.completion",
            "created": 1,
            "model": request["model"],
            "choices": [{
                "index": 0, "finish_reason": "stop",
                "message": {"role": "assistant", "content": json.dumps(result, ensure_ascii=False)},
            }],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        try:
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError):
            pass

    def read_request(self):
        size = int(self.headers["Content-Length"])
        return json.loads(self.rfile.read(size))

    def log_message(self, *_):
        pass


class Client:
    def __init__(self, port):
        self.base = f"http://127.0.0.1:{port}"
        self.opener = build_opener(ProxyHandler({}))

    def request(self, path, status, *, payload=None, code=0, show=True):
        request = Request(self.base + path)
        if payload is not None:
            request.data = json.dumps(payload).encode()
            request.add_header("Content-Type", "application/json")
        try:
            response = self.opener.open(request, timeout=3)
        except HTTPError as error:
            response = error
        with response:
            body = json.load(response)
            assert response.status == status, (path, response.status, body)
            assert response.headers.get_content_type() == "application/json", path
            if path != "/health":
                assert set(body) == {"code", "data", "message"} and body["code"] == code, (path, body)
                if code == 0:
                    assert body["message"] == "ok", body
                else:
                    assert body["data"] is None and body["message"], body
            if show:
                print(f"{request.get_method()} {path} -> {response.status} {json.dumps(body, ensure_ascii=False)}")
            return body, response.headers

    def poll(self, path, expected):
        deadline = time.monotonic() + 12
        while time.monotonic() < deadline:
            body, _ = self.request(path, 200, show=False)
            data = body["data"]
            if data["status"] in {"completed", "failed"}:
                assert data["status"] == expected, (path, data)
                print(f"GET {path} -> 200 {json.dumps(body, ensure_ascii=False)}")
                return data
            assert data["status"] in {"pending", "running"}, (path, data)
            time.sleep(0.1)
        raise AssertionError(f"{path} did not finish")


@contextmanager
def run_server(binary, dsn, model_config):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    env = {
        **os.environ,
        "HTTP_ADDR": f"127.0.0.1:{port}",
        "MYSQL_DSN": dsn,
        "SILICONFLOW_API_KEY": "fixture-key",
    }
    process = subprocess.Popen([binary, "-config", model_config], env=env)
    client = Client(port)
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


def create_quiz(client, topic):
    body, headers = client.request("/api/quiz-tasks", 202, payload={
        "topic": topic, "questionCount": 3, "difficulty": "easy",
    })
    path = f'/api/quiz-tasks/{body["data"]["taskId"]}'
    assert headers["Location"] == path
    return path


def answers(option_ids):
    return {"answers": [
        {"questionId": f"q{index}", "selectedOptionIds": options}
        for index, options in enumerate(option_ids, 1)
    ]}


def submit(client, path, payload, correct_count):
    body, headers = client.request(path, 201, payload=payload)
    data = body["data"]
    report_path = f'/api/submissions/{data["submissionId"]}/report'
    assert headers["Location"] == report_path
    assert data["correctCount"] == correct_count and data["questionCount"] == 3
    return data, report_path


def verify(binary, dsn, model_config):
    with run_server(binary, dsn, model_config) as client:
        client.request("/api/quiz-tasks", 400, payload={"topic": " ", "questionCount": 3}, code=40000)
        client.request("/api/quiz-tasks", 400, payload={"topic": "Go", "questionCount": 2}, code=40000)
        client.request("/api/quiz-tasks/00000000-0000-4000-8000-000000000000", 404, code=40001)
        client.request("/api/submissions/00000000-0000-4000-8000-000000000000/report", 404, code=40001)

        quiz_path = create_quiz(client, "Go 基础")
        quiz = client.poll(quiz_path, "completed")["result"]
        assert len(quiz["questions"]) == 3
        assert {question["id"] for question in quiz["questions"]} == {"q1", "q2", "q3"}
        assert all(set(question) == {
            "id", "type", "stem", "options", "difficulty", "knowledgePoint",
        } for question in quiz["questions"])

        path = f'/api/quizzes/{quiz["quizId"]}/submissions'
        for invalid in (
            answers([["Z"], ["A", "C"], ["A"]]),
            answers([["A"], ["A", "A"], ["A"]]),
        ):
            client.request(path, 400, payload=invalid, code=40000)
        client.request(path, 400, payload=answers([["A"]]), code=40000)
        score, report_path = submit(client, path, answers([["A"], ["C", "A"], ["B"]]), 2)
        assert [item["correct"] for item in score["results"]] == [True, True, False]
        report = client.poll(report_path, "completed")
        assert all(report[key] == value for key, value in score.items())
        assert report["feedback"]["recommendations"]

        score, failed_report_path = submit(client, path, answers([["B"], ["C"], ["B"]]), 0)
        failed_report = client.poll(failed_report_path, "failed")
        assert all(failed_report[key] == value for key, value in score.items())
        assert "feedback" not in failed_report and failed_report["error"]

        invalid = client.poll(create_quiz(client, "qa-invalid-output"), "failed")
        assert "result" not in invalid and invalid["error"]
        timeout = client.poll(create_quiz(client, "qa-model-timeout"), "failed")
        assert "result" not in timeout and "超时" in timeout["error"]

    with run_server(binary, dsn, model_config) as client:
        assert client.request(quiz_path, 200)[0]["data"]["result"] == quiz
        assert client.request(report_path, 200)[0]["data"] == report
        assert client.request(failed_report_path, 200)[0]["data"] == failed_report
    print("PASS: quiz, scoring, reports, failure paths, and persistence after restart")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    dsn = os.environ.get("WOOD_TEST_MYSQL_DSN")
    if not dsn:
        parser.error("WOOD_TEST_MYSQL_DSN must point to a disposable MySQL database")

    model = ThreadingHTTPServer(("127.0.0.1", 0), FixtureModel)
    thread = Thread(target=model.serve_forever, daemon=True)
    thread.start()
    try:
        with TemporaryDirectory() as directory:
            config = Path(directory) / "config.yml"
            config.write_text(f"""\
http:
  address: 127.0.0.1:8080
llm:
  provider: fixture
  base_url: "http://127.0.0.1:{model.server_port}"
  model: deepseek-ai/DeepSeek-V4.1-Flash
  timeout: 1s
""", encoding="utf-8")
            verify(str(args.binary.resolve()), dsn, config)
    finally:
        model.shutdown()
        model.server_close()
        thread.join()


if __name__ == "__main__":
    main()
