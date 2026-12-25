"""Runs against the real MarkItDown, so inside the image: python -m unittest"""

import io
import subprocess
import threading
import unittest
import urllib.error
import urllib.request
import zipfile
from http.server import ThreadingHTTPServer
from unittest import mock

import server

PDF, DOCX = server.EXTENSIONS


def pdf(text: str) -> bytes:
    """A one-page PDF that shows text."""
    stream = f"BT /F1 12 Tf 72 720 Td ({text}) Tj ET".encode()
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R"
        b" /Resources << /Font << /F1 5 0 R >> >> >>",
        b"<< /Length %d >>\nstream\n%s\nendstream" % (len(stream), stream),
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    ]
    out, offsets = b"%PDF-1.4\n", []
    for number, body in enumerate(objects, 1):
        offsets.append(len(out))
        out += b"%d 0 obj\n%s\nendobj\n" % (number, body)
    table = b"".join(b"%010d 00000 n \n" % offset for offset in offsets)
    return out + (
        b"xref\n0 6\n0000000000 65535 f \n%strailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n"
        % (table, len(out))
    )


def docx(text: str) -> bytes:
    """A Word document with one paragraph."""
    package = "http://schemas.openxmlformats.org/package/2006"
    office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
    word = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
    file = io.BytesIO()
    with zipfile.ZipFile(file, "w") as archive:
        archive.writestr(
            "[Content_Types].xml",
            f'<Types xmlns="{package}/content-types">'
            '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
            f'<Override PartName="/word/document.xml" ContentType="{DOCX}.main+xml"/></Types>',
        )
        archive.writestr(
            "_rels/.rels",
            f'<Relationships xmlns="{package}/relationships">'
            f'<Relationship Id="r1" Type="{office}/officeDocument" Target="word/document.xml"/></Relationships>',
        )
        archive.writestr(
            "word/document.xml",
            f'<w:document xmlns:w="{word}"><w:body><w:p><w:r><w:t>{text}</w:t></w:r></w:p></w:body></w:document>',
        )
    return file.getvalue()


class ServerTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.http = ThreadingHTTPServer(("127.0.0.1", 0), server.Handler)
        threading.Thread(target=cls.http.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.http.shutdown()
        cls.http.server_close()

    def post(self, body: bytes, content_type: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.http.server_port}/convert"
        request = urllib.request.Request(url, body, {"Content-Type": content_type})
        try:
            with urllib.request.urlopen(request) as response:
                return response.status, response.read().decode()
        except urllib.error.HTTPError as error:
            with error:
                return error.code, error.read().decode()

    def test_converts_pdf_and_docx(self):
        for content_type, file in ((PDF, pdf("Dewi Lestari")), (DOCX, docx("Déwi Lestari"))):
            status, text = self.post(file, content_type)
            self.assertEqual(status, 200, text)
            self.assertIn("wi Lestari", text)

    def test_text_is_utf8(self):
        self.assertIn("Déwi – 日本", self.post(docx("Déwi – 日本"), DOCX)[1])

    def test_refuses_what_it_cannot_convert(self):
        self.assertEqual(self.post(b"%PDF-1.4\nbroken", PDF)[0], 422)
        self.assertEqual(self.post(b"PK\x03\x04broken", DOCX)[0], 422)
        self.assertEqual(self.post(docx("Dewi"), PDF)[0], 422)
        self.assertEqual(self.post(b"hello", "text/plain")[0], 415)
        self.assertEqual(self.post(b"", PDF)[0], 400)

    def test_refuses_a_large_file(self):
        with mock.patch.object(server, "MAX_BYTES", 10):
            self.assertEqual(self.post(b"x" * 11, PDF)[0], 413)

    def test_stops_a_slow_conversion(self):
        with mock.patch.object(server, "TIMEOUT_SECONDS", 0.01):
            self.assertEqual(self.post(pdf("Dewi"), PDF)[0], 504)
        # Its slot is free again.
        self.assertEqual(self.post(pdf("Dewi"), PDF)[0], 200)

    def test_reports_a_killed_conversion(self):
        killed = subprocess.CompletedProcess([], -9, b"", b"")
        with mock.patch.object(server.subprocess, "run", return_value=killed):
            self.assertEqual(self.post(pdf("Dewi"), PDF)[0], 504)


if __name__ == "__main__":
    unittest.main()
