import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from io import BytesIO

from pypdf import PdfReader
from pypdf.errors import PdfReadError

MAX_BYTES = 32 * 1024 * 1024
MAX_PAGES = 1200


class Parser(BaseHTTPRequestHandler):
    def reply(self, status, result):
        payload = json.dumps(result, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_POST(self):
        if self.path != "/parse":
            return self.reply(404, {"error": "unknown endpoint"})
        try:
            length = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            return self.reply(400, {"error": "invalid length"})
        if self.headers.get_content_type() != "application/pdf":
            return self.reply(415, {"error": "expected a PDF"})
        if not 0 < length <= MAX_BYTES:
            return self.reply(413, {"error": "PDF exceeds upload limit"})
        self.connection.settimeout(30)
        try:
            pdf = PdfReader(BytesIO(self.rfile.read(length)))
            if pdf.is_encrypted or len(pdf.pages) > MAX_PAGES:
                return self.reply(422, {"error": "encrypted PDF or page limit exceeded"})
            pages = []
            text_size = 0
            for number, page in enumerate(pdf.pages, 1):
                text = page.extract_text().replace("\x00", "").strip()
                if text:
                    text_size += len(text.encode())
                    if text_size > MAX_BYTES:
                        return self.reply(422, {"error": "extracted text exceeds limit"})
                    pages.append({"page_no": number, "markdown": text})
            self.reply(200, {"pages": pages})
        except (PdfReadError, ValueError, TimeoutError, RecursionError):
            self.reply(422, {"error": "could not read PDF"})


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8001), Parser).serve_forever()
