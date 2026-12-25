"""Converts an uploaded PDF or DOCX to Markdown over HTTP, with MarkItDown.

MarkItDown ships a library and a CLI but no HTTP server, so this adds one:

    POST /convert  body: the file, Content-Type: its type  ->  text/markdown
    GET  /health

The files come from users, so none is trusted. Each conversion runs in a process
of its own, which can crash, or hang and be killed, without taking the server
along. The file goes in over stdin: MarkItDown never gets a path or a URL to open,
and only the parser for the file's type is loaded. With all of them, a broken PDF
would pass as plain text.
"""

import io
import subprocess
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from markitdown import MarkItDown, StreamInfo
from markitdown.converters import DocxConverter, PdfConverter

PORT = 8000
MAX_BYTES = 5 << 20
# Below the API's own limit on the call, so the API gets this server's answer.
# A CV takes about a second.
TIMEOUT_SECONDS = 10
EXTENSIONS = {
    "application/pdf": ".pdf",
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
}
CONVERTERS = {".pdf": PdfConverter, ".docx": DocxConverter}

# Each conversion can take a CPU and a few hundred MB.
slots = threading.BoundedSemaphore(2)


def convert_stdin(extension: str):
    """What the process of one conversion does: the file on stdin, Markdown on stdout."""
    markitdown = MarkItDown(enable_builtins=False)
    markitdown.register_converter(CONVERTERS[extension]())
    file = io.BytesIO(sys.stdin.buffer.read())
    result = markitdown.convert_stream(file, stream_info=StreamInfo(extension=extension))
    sys.stdout.buffer.write(result.markdown.encode(errors="replace"))


def convert(data: bytes, extension: str) -> tuple[int, bytes]:
    """The HTTP status and body that answer a file."""
    if not slots.acquire(timeout=TIMEOUT_SECONDS / 2):
        return 503, b"busy"
    try:
        done = subprocess.run(
            [sys.executable, __file__, extension],
            input=data,
            capture_output=True,
            timeout=TIMEOUT_SECONDS,
        )
    except subprocess.TimeoutExpired:
        return 504, b"the file takes too long to convert"
    finally:
        slots.release()
    if done.returncode < 0:
        # Killed, for its use of memory.
        print("conversion killed by signal", -done.returncode, file=sys.stderr, flush=True)
        return 504, b"the file takes too much memory to convert"
    if done.returncode != 0:
        # The last line names the error; the file's text is never logged.
        reason = done.stderr.decode(errors="replace").strip().splitlines()[-1:]
        print("conversion failed:", *reason, file=sys.stderr, flush=True)
        return 422, b"the file could not be converted"
    return 200, done.stdout


class Handler(BaseHTTPRequestHandler):
    # Drops a client that stops sending in the middle of a request.
    timeout = 30

    def do_GET(self):
        if self.path == "/health":
            self.answer(200, b"ok")
        else:
            self.answer(404, b"not found")

    def do_POST(self):
        if self.path != "/convert":
            return self.answer(404, b"not found")
        extension = EXTENSIONS.get(self.headers.get_content_type())
        if extension is None:
            return self.answer(415, b"send a PDF or DOCX file")
        try:
            length = int(self.headers["Content-Length"])
        except (TypeError, ValueError):
            return self.answer(411, b"Content-Length is required")
        if length < 1:
            return self.answer(400, b"the file is empty")
        if length > MAX_BYTES:
            return self.answer(413, b"the file is too large")
        data = self.rfile.read(length)
        if len(data) < length:
            return self.answer(400, b"the file is incomplete")
        self.answer(*convert(data, extension))

    def answer(self, status: int, body: bytes):
        # An unread body would be taken for the next request.
        self.close_connection = True
        self.send_response(status)
        self.send_header("Content-Type", "text/markdown; charset=utf-8" if status == 200 else "text/plain")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_request(self, code="-", size="-"):
        # The health check would fill the log.
        if self.path != "/health":
            super().log_request(code, size)


if __name__ == "__main__":
    if len(sys.argv) > 1:
        convert_stdin(sys.argv[1])
    else:
        ThreadingHTTPServer(("", PORT), Handler).serve_forever()
