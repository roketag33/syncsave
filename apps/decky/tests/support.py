"""Shared fixtures: a temporary HOME and a fake Daemon serving the local API."""

import json
import logging
import os
import shutil
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TOKEN = "ab" * 32


class TempHome:
    """A temporary HOME with the state folder of the Daemon at its default place."""

    def __init__(self):
        self.root = tempfile.mkdtemp(prefix="syncsave-decky-")
        self.home = os.path.join(self.root, "home")
        os.makedirs(self.home)
        self.state = os.path.join(self.home, ".local", "state", "syncsave")
        os.makedirs(self.state)
        self.plugin = os.path.join(self.root, "plugin")
        os.makedirs(os.path.join(self.plugin, "bin"))
        with open(os.path.join(self.plugin, "bin", "syncsave"), "wb") as f:
            f.write(b"#!/bin/sh\n# fake syncsave binary\n")
        with open(os.path.join(self.plugin, "bin", "syncsave.service"), "wb") as f:
            f.write(b"[Unit]\nDescription=SyncSave\n")

    def write_endpoint(self, addr, token=TOKEN):
        with open(os.path.join(self.state, "localapi.addr"), "w", encoding="utf-8") as f:
            f.write(addr + "\n")
        with open(os.path.join(self.state, "localapi.token"), "w", encoding="utf-8") as f:
            f.write(token + "\n")

    def cleanup(self):
        shutil.rmtree(self.root, ignore_errors=True)


class FakeDaemon:
    """A local API on 127.0.0.1: routes maps (method, path) to (status, body),
    body being a JSON value, a list of them served in turn, or a function."""

    def __init__(self, routes=None):
        self.routes = dict(routes or {})
        self.requests = []
        daemon = self

        class Handler(BaseHTTPRequestHandler):
            def _serve(self):
                length = int(self.headers.get("Content-Length") or 0)
                raw = self.rfile.read(length) if length else b""
                body = json.loads(raw) if raw else None
                daemon.requests.append((self.command, self.path, self.headers.get("Authorization"), body))
                status, payload = daemon.routes.get((self.command, self.path), (404, {"code": "not_found"}))
                if isinstance(payload, list) and payload and isinstance(payload[0], dict) and "__seq__" in payload[0]:
                    payload = payload.pop(0)["__seq__"] if len(payload) > 1 else payload[0]["__seq__"]
                if callable(payload):
                    payload = payload()
                data = json.dumps(payload).encode("utf-8")
                self.send_response(status)
                ctype = "application/json" if status < 400 else "application/problem+json"
                self.send_header("Content-Type", ctype)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            do_GET = _serve
            do_POST = _serve
            do_DELETE = _serve

            def log_message(self, *args):
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def addr(self):
        host, port = self.server.server_address[:2]
        return "%s:%d" % (host, port)

    def close(self):
        self.server.shutdown()
        self.server.server_close()


def seq(*bodies):
    """A route body served in turn, the last one repeated."""
    return [{"__seq__": b} for b in bodies]


class Capture(logging.Handler):
    """Collects the formatted log lines of a logger."""

    def __init__(self):
        super().__init__(logging.DEBUG)
        self.lines = []

    def emit(self, record):
        self.lines.append(record.getMessage())


def capture_logger(name):
    logger = logging.getLogger(name)
    logger.setLevel(logging.DEBUG)
    logger.propagate = False
    handler = Capture()
    logger.addHandler(handler)
    return logger, handler
