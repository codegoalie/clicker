#!/usr/bin/env python3
"""clicker wake link: GET /w/<key> marks the task as wanted and redirects to the
Remote Control session. Anything else is a bare 404. Never logs."""
import hmac
import html
import os
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

CFG = os.path.join(os.path.expanduser("~"), ".config", "clicker")


def read(name):
    try:
        with open(os.path.join(CFG, name)) as f:
            return f.read().strip()
    except OSError:
        return ""


class H(BaseHTTPRequestHandler):
    server_version = "wake"
    sys_version = ""

    def log_message(self, *a):
        pass

    def reply(self, code, body=b"", ctype="text/plain"):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("Referrer-Policy", "no-referrer")
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
        key = read("wake-key")
        path = self.path.split("?", 1)[0]
        got = path[3:] if path.startswith("/w/") else None
        if not key or got is None or not hmac.compare_digest(got.encode(), key.encode()):
            return self.reply(404)
        with open(os.path.join(CFG, "wake"), "a"):
            pass
        os.utime(os.path.join(CFG, "wake"), None)
        url = read("remote-url")
        if url.startswith("https://claude.ai/"):
            u = html.escape(url, quote=True)
            page = ('<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1">'
                    '<meta http-equiv=refresh content="3;url=%s"><title>Waking</title>'
                    '<p>Waking the agent. Redirecting in a few seconds.</p><p><a href="%s">Open the session</a></p>' % (u, u))
        else:
            page = '<!doctype html><meta charset=utf-8><title>Awake</title><p>Awake.</p>'
        self.reply(200, page.encode(), "text/html; charset=utf-8")


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8099), H).serve_forever()
