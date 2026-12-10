import os
import socket
import unittest

from syncsave_decky import localapi

from .support import TOKEN, FakeDaemon, TempHome, seq


def closed_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


class StateDirTest(unittest.TestCase):
    def test_xdg_state_home_when_absolute(self):
        absolute = os.path.abspath(os.path.join(os.sep, "state"))
        self.assertEqual(localapi.state_dir("h", {"XDG_STATE_HOME": absolute}), os.path.join(absolute, "syncsave"))

    def test_default_when_unset_or_relative(self):
        expected = os.path.join("h", ".local", "state", "syncsave")
        self.assertEqual(localapi.state_dir("h", {}), expected)
        self.assertEqual(localapi.state_dir("h", {"XDG_STATE_HOME": "relative"}), expected)


class LocalApiTest(unittest.TestCase):
    """E05-REQ-06/07: the backend answers ok or a code, never raises."""

    def setUp(self):
        self.t = TempHome()
        self.env = {}

    def tearDown(self):
        self.t.cleanup()

    def serve(self, routes):
        daemon = FakeDaemon(routes)
        self.addCleanup(daemon.close)
        self.t.write_endpoint(daemon.addr)
        return daemon

    def test_no_daemon_is_unreachable(self):
        for call in (
            lambda: localapi.link_shortcut(self.t.home, "1", self.env),
            lambda: localapi.prepare(self.t.home, "dolphin-emu", self.env),
            lambda: localapi.finish(self.t.home, "dolphin-emu", self.env),
            lambda: localapi.sync(self.t.home, self.env),
        ):
            self.assertEqual(call(), {"ok": False, "code": "unreachable"})

    def test_refused_connection_is_unreachable(self):
        self.t.write_endpoint("127.0.0.1:%d" % closed_port())
        self.assertEqual(localapi.prepare(self.t.home, "retroarch", self.env), {"ok": False, "code": "unreachable"})
        self.assertFalse(localapi.answers(self.t.home, self.env))

    def test_answer_with_token(self):
        link = {"game_id": "42", "linked": True, "adapter": "dolphin", "adapters": ["dolphin"], "name": "dolphin-emu"}
        daemon = self.serve({("POST", "/v1/shortcuts/resolve"): (200, link)})
        self.assertEqual(localapi.link_shortcut(self.t.home, "42", self.env), {"ok": True, "result": link})
        self.assertEqual(daemon.requests, [("POST", "/v1/shortcuts/resolve", "Bearer " + TOKEN, {"game_id": "42"})])

    def test_problem_gives_its_code(self):
        problem = {"type": "about:blank", "title": "Unknown adapter", "status": 404, "code": "unknown_adapter"}
        self.serve({("POST", "/v1/prepare"): (404, problem)})
        self.assertEqual(localapi.prepare(self.t.home, "nope", self.env), {"ok": False, "code": "unknown_adapter"})

    def test_unreadable_answer_is_unreachable(self):
        self.serve({("POST", "/v1/finish"): (500, "not a problem")})
        self.assertEqual(localapi.finish(self.t.home, "dolphin-emu", self.env), {"ok": False, "code": "unreachable"})

    def test_sync_counts_by_queue_length(self):
        status = lambda n: {"enrolled": True, "saves": [], "queue_length": n, "upload_delays": [], "sessions": []}  # noqa: E731
        items = [
            {"adapter": "a", "state": "up_to_date"},
            {"adapter": "b", "state": "failed"},
            {"adapter": "c", "state": "upload_pending"},
            {"adapter": "d", "state": "upload_pending"},
        ]
        daemon = self.serve(
            {
                ("GET", "/v1/status"): (200, seq(status(5), status(2))),
                ("POST", "/v1/sync"): (200, {"items": items}),
            }
        )
        self.assertEqual(
            localapi.sync(self.t.home, self.env),
            {"ok": True, "result": {"sent": 3, "failed": 1, "pending": 2}},
        )
        self.assertEqual([r[:2] for r in daemon.requests], [("GET", "/v1/status"), ("POST", "/v1/sync"), ("GET", "/v1/status")])

    def test_sync_never_counts_below_zero(self):
        status = lambda n: {"queue_length": n}  # noqa: E731
        self.serve(
            {
                ("GET", "/v1/status"): (200, seq(status(0), status(4))),
                ("POST", "/v1/sync"): (200, {"items": []}),
            }
        )
        self.assertEqual(localapi.sync(self.t.home, self.env)["result"]["sent"], 0)

    def test_addr_and_token_are_read_at_each_call(self):
        self.t.write_endpoint("127.0.0.1:%d" % closed_port())
        self.assertFalse(localapi.answers(self.t.home, self.env))
        self.serve({("GET", "/v1/status"): (200, {"queue_length": 0})})
        self.assertTrue(localapi.answers(self.t.home, self.env))


if __name__ == "__main__":
    unittest.main()
