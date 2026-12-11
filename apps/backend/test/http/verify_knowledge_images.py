"""Run the private knowledge and quiz image HTTP acceptance cases."""
import argparse
from base64 import b64decode
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from http.server import ThreadingHTTPServer
from hashlib import sha256
from io import BytesIO
import json
import os
from pathlib import Path
import socket
import subprocess
from tempfile import TemporaryDirectory
from threading import Event, Thread
import time
from urllib.error import HTTPError, URLError
from urllib.parse import unquote, urlsplit
from urllib.request import Request
from uuid import uuid4
from zipfile import ZIP_DEFLATED, ZipFile

from verify_quiz import Client, FixtureProviders, PAPER, create_quiz, login

PNG = b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jf2QAAAAASUVORK5CYII=")
PRIVATE_FACT = "蓝桐账本的档案编号是 J-921B。"


class Fixtures(FixtureProviders):
    objects = {}
    requests = []
    private_document_embedded = Event()
    release_private_embedding = Event()

    def do_POST(self):
        if self.path == "/embedding/embeddings":
            self.embed()
            return
        if self.path == "/dashscope/generation":
            self.generate_image()
            return
        if self.path != "/chat/completions":
            super().do_POST()
            return
        if self.headers.get("Authorization") != "Bearer fixture-key":
            self.send_error(401)
            return
        request = self.read_request()
        assert request["response_format"] == {"type": "json_object"}
        messages = []
        for message in request["messages"]:
            content = message["content"]
            if isinstance(content, str):
                messages.append(content)
            else:
                messages.extend(part["text"] for part in content if part["type"] == "text")
        prompt = "\n".join(messages)
        if "qa-kb-active" in prompt:
            time.sleep(0.7)
        questions = PAPER["questions"].copy()
        if "qa-kb-doc" in prompt and PRIVATE_FACT in prompt:
            assert '"documentId":' not in prompt
            questions[0] = {
                **questions[0], "stem": "蓝桐账本的档案编号是什么？",
                "options": [{"id": key, "text": text} for key, text in
                            zip("ABCD", ["J-921B", "其他一", "其他二", "其他三"])],
            }
        for marker in ("qa-dash-error", "qa-r2-error", "qa-bad-image-host"):
            if marker in prompt:
                questions = [
                    {**question, "stem": question["stem"] + " " + marker}
                    for question in questions
                ]
        self.write_json({
            "id": "chat-fixture",
            "object": "chat.completion",
            "created": 1,
            "model": request["model"],
            "choices": [{
                "index": 0, "finish_reason": "stop",
                "message": {"role": "assistant", "content": json.dumps({**PAPER, "questions": questions}, ensure_ascii=False)},
            }],
        })

    def embed(self):
        if self.headers.get("Authorization") != "Bearer fixture-embedding-key":
            self.send_error(401)
            return
        request = self.read_request()
        assert request["dimensions"] == 1024
        assert request["model"] == "text-embedding-v4"
        data = []
        for index, value in enumerate(request["input"]):
            relevant = PRIVATE_FACT in value or "semantic-signal" in value
            direction = [0, 1] if relevant else [1, 0]
            data.append({"index": index, "embedding": direction + [0] * 1022})
        if any(PRIVATE_FACT in value for value in request["input"]):
            self.private_document_embedded.set()
            if not self.release_private_embedding.wait(6):
                self.send_error(503)
                return
        self.write_json({"data": list(reversed(data))})

    def generate_image(self):
        if self.headers.get("Authorization") != "Bearer image-fixture-key":
            self.send_error(401)
            return
        request = self.read_request()
        assert request["model"] == "qwen-image-3.0"
        assert request["parameters"] == {"size": "1024*1024", "n": 1, "watermark": False}
        prompt = request["input"]["messages"][0]["content"][0]["text"]
        assert "J-921B" not in prompt
        with self.lock:
            self.requests.append(prompt)
        if "qa-dash-error" in prompt:
            self.send_error(503)
            return
        host = f"http://127.0.0.1:{self.server.server_port}"
        path = "/temp/r2-error.png" if "qa-r2-error" in prompt else "/temp/image.png"
        if "qa-bad-image-host" in prompt:
            path = "/temp/forbidden.png"
            host = f"http://localhost:{self.server.server_port}"
        self.write_json({"output": {"choices": [{"message": {"content": [{"image": host + path}]}}]}})

    def do_PUT(self):
        path = unquote(urlsplit(self.path).path)
        if not self.r2_request(path):
            return
        assert self.headers["Content-Type"] == "image/png"
        body = self.rfile.read(int(self.headers["Content-Length"]))
        assert self.headers["x-amz-content-sha256"] in (sha256(body).hexdigest(), "UNSIGNED-PAYLOAD")
        if body.endswith(b"r2-error"):
            self.r2_error(403, "AccessDenied")
            return
        with self.lock:
            self.objects[path] = body
        self.send_response(200)
        self.send_header("Content-Length", "0")
        self.end_headers()

    def do_GET(self):
        path = unquote(urlsplit(self.path).path)
        if path.startswith("/temp/"):
            assert not self.headers.get("Authorization")
            assert path != "/temp/forbidden.png", "provider returned a disallowed hostname"
            self.binary(PNG + (b"r2-error" if path.endswith("/r2-error.png") else b""))
        elif path.startswith("/fixture-bucket/"):
            if not self.r2_request(path):
                return
            with self.lock:
                body = self.objects.get(path)
            if body is None:
                self.r2_error(404, "NoSuchKey")
                return
            self.binary(body)
        else:
            super().do_GET()

    def r2_request(self, path):
        auth = self.headers.get("Authorization", "")
        if not path.startswith("/fixture-bucket/") or not auth.startswith(
            "AWS4-HMAC-SHA256 Credential=fixture-r2-id/"
        ) or "/auto/s3/aws4_request" not in auth or "Signature=" not in auth:
            self.r2_error(403, "AccessDenied")
            return False
        assert "x-amz-acl" not in self.headers
        return True

    def r2_error(self, status, code):
        body = f"<Error><Code>{code}</Code></Error>".encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/xml")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def binary(self, body):
        self.send_response(200)
        self.send_header("Content-Type", "image/png")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def docx(message):
    buffer = BytesIO()
    with ZipFile(buffer, "w", ZIP_DEFLATED) as archive:
        archive.writestr("word/document.xml", f"""
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body><w:p><w:r><w:t>{message}</w:t></w:r></w:p></w:body></w:document>""")
    return buffer.getvalue()


def pdf():
    content = b"BT /F1 12 Tf 20 70 Td (Visible PDF text for Wood Learn) Tj ET\n"
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 250 100] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
        b"<< /Length " + str(len(content)).encode() + b" >>\nstream\n" + content + b"endstream",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    ]
    data = bytearray(b"%PDF-1.4\n")
    offsets = []
    for number, body in enumerate(objects, 1):
        offsets.append(len(data))
        data.extend(f"{number} 0 obj\n".encode() + body + b"\nendobj\n")
    xref = len(data)
    data.extend(f"xref\n0 {len(objects) + 1}\n0000000000 65535 f \n".encode())
    for offset in offsets:
        data.extend(f"{offset:010d} 00000 n \n".encode())
    data.extend(f"trailer\n<< /Size {len(objects)+1} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n".encode())
    return bytes(data)


def upload(client, filename, data, status=202, code=0, *, original_name=None, extra_parts=()):
    boundary = uuid4().hex
    parts = list(extra_parts)
    if original_name is not None:
        parts.append(('name="fileName"', original_name))
    fields = b"".join(
        f"--{boundary}\r\nContent-Disposition: form-data; {disposition}\r\n\r\n{value}\r\n".encode()
        for disposition, value in parts
    )
    body = (
        f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{filename}\"\r\n"
        "Content-Type: application/octet-stream\r\n\r\n"
    ).encode() + data + f"\r\n--{boundary}--\r\n".encode()
    request = Request(client.base + "/api/knowledge/documents", fields + body, {
        "Content-Type": f"multipart/form-data; boundary={boundary}",
        "Authorization": f"Bearer {client.token}",
    })
    try:
        result = client.opener.open(request, timeout=5)
    except HTTPError as error:
        result = error
    with result:
        obj = json.load(result)
        expected = status if isinstance(status, tuple) else (status,)
        expected_code = (0 if result.status == 202 else code)
        assert result.status in expected and obj["code"] == expected_code, obj
        if result.status != 202:
            return
        path = result.headers["Location"]
        assert path.endswith(obj["data"]["documentId"]) and obj["data"]["status"] == "pending"
        assert "chunks" not in obj["data"] and "payload" not in obj["data"]
        print(f"POST /api/knowledge/documents {filename} -> 202")
        return path


def wait_document(client, path, status):
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        body, _, _ = client.request(path, 200, show=False)
        doc = body["data"]
        assert "chunks" not in doc and "payload" not in doc
        if doc["status"] in {"ready", "failed"}:
            assert doc["status"] == status, doc
            print(f"GET document {doc['fileName']} -> 200 {doc['status']} ({doc['chunkCount']} chunks)")
            return doc
        time.sleep(0.1)
    raise AssertionError("document did not finish")


@contextmanager
def server(binary, dsn, config):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    env = {
        **os.environ,
        "HTTP_ADDR": f"127.0.0.1:{port}",
        "POSTGRES_DSN": dsn,
        "WECHAT_APP_SECRET": "fixture-wechat-secret",
        "SILICONFLOW_API_KEY": "fixture-key",
        "TAVILY_API_KEY": "fixture-tavily-key",
        "WOOD_TEST_EMBEDDING_API_KEY": "fixture-embedding-key",
        "DASHSCOPE_API_KEY": "image-fixture-key",
        "APP_R2_ACCESS_KEY_ID": "fixture-r2-id",
        "APP_R2_SECRET_ACCESS_KEY": "fixture-r2-key",
    }
    process = subprocess.Popen([binary, "-config", config], env=env)
    client = Client(f"http://127.0.0.1:{port}")
    try:
        deadline = time.monotonic() + 20
        while time.monotonic() < deadline:
            try:
                client.request("/health", 200, show=False)
                break
            except URLError:
                if process.poll() is not None:
                    raise RuntimeError(f"server exited: {process.returncode}")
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


def read_image(client, path):
    request = Request(client.base + path, headers={"Authorization": f"Bearer {client.token}"})
    with client.opener.open(request, timeout=3) as response:
        assert response.status == 200
        assert response.headers.get_content_type() == "image/png"
        assert response.headers["Cache-Control"] == "no-store"
        assert response.headers["X-Content-Type-Options"] == "nosniff"
        assert response.read() == PNG


def verify(binary, dsn, config):
    run_id = uuid4().hex
    with server(binary, dsn, config) as guest:
        guest.request("/api/knowledge/documents", 401, code=40100)
        upload(guest, "guest.txt", b"hello", 401, 40100)
        owner, _ = login(guest, f"login-{run_id}-owner-1")
        other, _ = login(guest, f"login-{run_id}-other-1")
        for query in ("page=", "pageSize=", "page=-1", "pageSize=0", "pageSize=invalid", "page=1000001", "pageSize=51"):
            owner.request(f"/api/knowledge/documents?{query}", 400, code=40000)

        doc_path = upload(owner, "notes.md", ("早年气象测量。 " * 1000 + PRIVATE_FACT).encode())
        try:
            assert Fixtures.private_document_embedded.wait(5), "upload did not start embedding before the first quiz"
            processing = owner.request(doc_path, 200)[0]["data"]
            assert processing["status"] == "processing" and processing["chunkCount"] > 4, processing
            owner.request("/api/quizzes/tasks", 409, payload={
                "topic": "qa-kb-indexing", "questionCount": 3, "documentId": processing["documentId"],
            }, code=40900)
        finally:
            Fixtures.release_private_embedding.set()
        doc = wait_document(owner, doc_path, "ready")
        assert doc["chunkCount"] > 4
        other.request(doc_path, 404, code=40001)
        guest.request(doc_path, 401, code=40100, method="DELETE")
        other.request(doc_path, 404, code=40001, method="DELETE")
        active = create_quiz(owner, "qa-kb-active", documentId=doc["documentId"])
        owner.request(doc_path, 409, code=40900, method="DELETE")
        owner.poll(active, "completed")
        assert other.request("/api/knowledge/documents", 200)[0]["data"]["items"] == []
        other.request("/api/quizzes/tasks", 404, payload={
            "topic": "qa-kb-doc 蓝桐账本", "questionCount": 3, "documentId": doc["documentId"],
        }, code=40001)

        plain_path = upload(owner, "temporary-upload", b"plain text", original_name="微信会话.txt")
        assert wait_document(owner, plain_path, "ready")["fileName"] == "微信会话.txt"
        data = [("fixture.docx", docx("private DOCX text")), ("fixture.pdf", pdf())]
        for name, contents in data:
            assert wait_document(owner, upload(owner, name, contents), "ready")["chunkCount"] == 1
        invalid = wait_document(owner, upload(owner, "invalid.txt", b"\xff"), "failed")
        assert invalid["error"] and invalid["chunkCount"] == 0
        owner.request("/api/quizzes/tasks", 409, payload={
            "topic": "qa-kb-failed", "questionCount": 3, "documentId": invalid["documentId"],
        }, code=40900)
        upload(owner, "format.exe", b"irrelevant", 400, 40000)
        for name in ("", "中" * 86):
            upload(owner, "valid.txt", b"plain text", 400, 40000, original_name=name)
        single_path = upload(other, "second.txt", b"ignored file content", original_name="second.txt", extra_parts=[
            ('name="file"; filename="temporary-upload"', "first"),
            ('name="fileName"', "first.txt"),
            ('name="extra"', "ignored field"),
        ])
        single = wait_document(other, single_path, "ready")
        assert single["fileName"] == "first.txt" and single["size"] == len(b"first")
        assert len(other.request("/api/knowledge/documents", 200)[0]["data"]["items"]) == 1
        other.request(single_path, 200, method="DELETE")
        upload(owner, "large.txt", b"x" * (10 * 1024 * 1024 + 1), 413, 40000)
        items = owner.request("/api/knowledge/documents?page=1&pageSize=10", 200)[0]["data"]["items"]
        assert len(items) == 5 and all("payload" not in item and "chunks" not in item for item in items)

        start_calls = len(Fixtures.requests)
        quiz_path = create_quiz(owner, "qa-kb-doc semantic-signal", documentId=doc["documentId"], generateImages=True)
        quiz = owner.poll(quiz_path, "completed")["result"]
        assert quiz["questions"][0]["options"][0]["text"] == "J-921B"
        assert quiz["knowledgeSource"]["documentId"] == doc["documentId"]
        assert 1 <= quiz["knowledgeSource"]["chunkCount"] <= 4
        images = []
        for question in quiz["questions"]:
            if "imageUrl" in question:
                image_path = question["imageUrl"]
                assert image_path == f'/api/quizzes/{quiz["quizId"]}/images/{question["id"]}'
                images.append(image_path)
        assert len(images) == 2 and len(Fixtures.requests) == start_calls + 2, (
            quiz, len(Fixtures.requests) - start_calls, len(Fixtures.objects),
        )
        assert quiz["imageNotices"][0]["code"] == "image_quota_partial"
        for asset in images:
            read_image(owner, asset)
            other.request(asset, 404, code=40001)
            guest.request(asset, 401, code=40100)

        exhausted = owner.poll(create_quiz(owner, "qa-image-quota", generateImages=True), "completed")["result"]
        assert exhausted["imageNotices"][0]["code"] == "image_quota_exhausted"
        assert len(Fixtures.requests) == start_calls + 2

        for marker in ("qa-dash-error", "qa-r2-error", "qa-bad-image-host"):
            independent, _ = login(guest, f"login-{run_id}-{marker}-1")
            calls = len(Fixtures.requests)
            fallback = independent.poll(create_quiz(independent, marker, generateImages=True), "completed")["result"]
            assert {note["code"] for note in fallback["imageNotices"]} == {
                "image_quota_partial", "image_generation_failed",
            }
            assert all("imageUrl" not in question for question in fallback["questions"])
            assert len(Fixtures.requests) == calls + 2

    assert Fixtures.objects and all(
        key.startswith("/fixture-bucket/wood-check/quiz-images/") for key in Fixtures.objects
    )
    changed_prefix = config.with_name("different-r2-prefix.yml")
    changed_prefix.write_text(config.read_text().replace("key_prefix: wood-check", "key_prefix: newer-assets"))
    with server(binary, dsn, changed_prefix) as guest:
        owner = Client(guest.base, owner.token)
        assert owner.request(quiz_path, 200)[0]["data"]["result"] == quiz
        read_image(owner, images[0])
        assert owner.request(doc_path, 200)[0]["data"] == doc
        assert owner.request(doc_path, 200, method="DELETE")[0]["data"] is None
        owner.request(doc_path, 404, code=40001)
        owner.request(doc_path, 404, code=40001, method="DELETE")
        owner.request("/api/quizzes/tasks", 404, payload={
            "topic": "deleted source", "questionCount": 3, "documentId": doc["documentId"],
        }, code=40001)
        assert owner.request(quiz_path, 200)[0]["data"]["result"] == quiz
        assert all(item["documentId"] != doc["documentId"] for item in
                   owner.request("/api/knowledge/documents", 200)[0]["data"]["items"])


    print("PASS: uploads, document isolation, retrieval, private R2, image quota, failures, and restart")


def verify_concurrent_quota(binary, dsn, config):
    with server(binary, dsn, config) as first, server(binary, dsn, config) as second:
        owner, _ = login(first, f"login-{uuid4().hex}-quota-1")
        peer = Client(second.base, owner.token)
        with ThreadPoolExecutor(max_workers=2) as pool:
            work = list(pool.map(lambda client: create_quiz(client, "qa-image-concurrent", generateImages=True), [owner, peer]))
        results = [owner.poll(path, "completed")["result"] for path in work]
        assert sum("imageUrl" in q for result in results for q in result["questions"]) == 2
        assert {notice["code"] for result in results for notice in result["imageNotices"]} == {
            "image_quota_partial", "image_quota_exhausted",
        }
        paths = [upload(owner, f"quota-{i}.txt", b"test") for i in range(9)]
        with ThreadPoolExecutor(max_workers=2) as pool:
            results = list(pool.map(lambda client: upload(
                client, "quota-concurrent.txt", b"test", (202, 409), 40900
            ), [owner, peer]))
        assert sum(path is not None for path in results) == 1
        upload(owner, "too-many.txt", b"test", 409, 40900)
        assert len(owner.request("/api/knowledge/documents?pageSize=50", 200)[0]["data"]["items"]) == 10
        owner.request(paths[0], 200, method="DELETE")
        assert upload(peer, "slot-reused.txt", b"test")
    print("PASS: document limit and deletion are consistent across two backend processes")
    print("PASS: image quota is shared by two concurrent backend processes")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--pdf-command", default="pdftotext")
    args = parser.parse_args()
    dsn = os.environ.get("WOOD_TEST_POSTGRES_DSN")
    if not dsn:
        parser.error("WOOD_TEST_POSTGRES_DSN must point to a disposable PostgreSQL database")
    fixtures = ThreadingHTTPServer(("127.0.0.1", 0), Fixtures)
    thread = Thread(target=fixtures.serve_forever, daemon=True)
    thread.start()
    try:
        with TemporaryDirectory() as directory:
            config = Path(directory) / "config.yml"
            url = f"http://127.0.0.1:{fixtures.server_port}"
            config.write_text(f"""\
http:
  address: "${{HTTP_ADDR}}"
database:
  dsn: "${{POSTGRES_DSN}}"
llm:
  provider: fixture
  api_key: "${{SILICONFLOW_API_KEY}}"
  base_url: "{url}"
  model: deepseek-ai/DeepSeek-V4.1-Flash
  timeout: 3s
wechat:
  app_id: fixture-app
  app_secret: "${{WECHAT_APP_SECRET}}"
  code_to_session_url: "{url}/sns/jscode2session"
  timeout: 2s
  session_ttl: 720h
knowledge:
  max_documents_per_user: 10
  parse_timeout: 8s
  pdf_command: {json.dumps(args.pdf_command)}
rag:
  timeout: 8s
  embedding:
    base_url: "{url}/embedding"
    model: text-embedding-v4
    dimensions: 1024
    api_key: "${{WOOD_TEST_EMBEDDING_API_KEY}}"
tavily:
  base_url: "{url}/tavily"
  api_key: "${{TAVILY_API_KEY}}"
  timeout: 2s
images:
  api_key: "${{DASHSCOPE_API_KEY}}"
  endpoint: "{url}/dashscope/generation"
  model: qwen-image-3.0
  size: "1024*1024"
  timeout: 5s
  concurrency: 2
  daily_limit: 2
  download_hosts: ["127.0.0.1"]
r2:
  bucket: fixture-bucket
  access_key_id: "${{APP_R2_ACCESS_KEY_ID}}"
  secret_access_key: "${{APP_R2_SECRET_ACCESS_KEY}}"
  endpoint: "{url}"
  key_prefix: wood-check
  timeout: 5s
""", encoding="utf-8")
            binary = str(args.binary.resolve())
            verify(binary, dsn, config)
            verify_concurrent_quota(binary, dsn, config)
    finally:
        fixtures.shutdown()
        fixtures.server_close()
        thread.join()


if __name__ == "__main__":
    main()
