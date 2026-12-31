import os
import socket
import unittest
import urllib.request
from unittest import mock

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
            lambda: localapi.prepare(self.t.home, "dolphin-emu", env=self.env),
            lambda: localapi.finish(self.t.home, "dolphin-emu", self.env),
            lambda: localapi.sync(self.t.home, self.env),
        ):
            self.assertEqual(call(), {"ok": False, "code": "unreachable"})

    def test_refused_connection_is_unreachable(self):
        self.t.write_endpoint("127.0.0.1:%d" % closed_port())
        self.assertEqual(localapi.prepare(self.t.home, "retroarch", env=self.env), {"ok": False, "code": "unreachable"})
        self.assertFalse(localapi.answers(self.t.home, self.env))

    def test_answer_with_token(self):
        link = {"game_id": "42", "linked": True, "adapter": "dolphin", "adapters": ["dolphin"], "name": "dolphin-emu"}
        daemon = self.serve({("POST", "/v1/shortcuts/resolve"): (200, link)})
        self.assertEqual(localapi.link_shortcut(self.t.home, "42", self.env), {"ok": True, "result": link})
        self.assertEqual(daemon.requests, [("POST", "/v1/shortcuts/resolve", "Bearer " + TOKEN, {"game_id": "42"})])

    def test_problem_gives_its_code(self):
        problem = {"type": "about:blank", "title": "Unknown adapter", "status": 404, "code": "unknown_adapter"}
        self.serve({("POST", "/v1/prepare"): (404, problem)})
        self.assertEqual(localapi.prepare(self.t.home, "nope", env=self.env), {"ok": False, "code": "unknown_adapter"})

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

    def test_sync_counts_the_items_it_sent_when_the_status_times_out(self):
        # The status reads fail (the Daemon holds its lock at the wake-up):
        # the items the sync sent still count.
        items = [
            {"adapter": "a", "state": "up_to_date", "action": "upload"},
            {"adapter": "b", "state": "up_to_date", "action": "download"},
            {"adapter": "c", "state": "up_to_date"},
        ]
        self.serve({("POST", "/v1/sync"): (200, {"items": items})})
        self.assertEqual(localapi.sync(self.t.home, self.env)["result"]["sent"], 1)

    def test_sync_takes_the_larger_count(self):
        status = lambda n: {"queue_length": n}  # noqa: E731
        items = [{"adapter": "a", "state": "up_to_date", "action": "upload"}]
        self.serve(
            {
                ("GET", "/v1/status"): (200, seq(status(3), status(0))),
                ("POST", "/v1/sync"): (200, {"items": items}),
            }
        )
        self.assertEqual(localapi.sync(self.t.home, self.env)["result"]["sent"], 3)

    def test_sync_waits_longer_for_the_status_before(self):
        timeouts = []
        real = localapi.request

        def spy(home, method, path, body=None, timeout=localapi.STATUS_TIMEOUT, env=None):
            timeouts.append((method, path, timeout))
            return real(home, method, path, body, timeout, env)

        self.serve({("GET", "/v1/status"): (200, {"queue_length": 0}), ("POST", "/v1/sync"): (200, {"items": []})})
        with mock.patch.object(localapi, "request", side_effect=spy):
            localapi.sync(self.t.home, self.env)
        self.assertEqual(timeouts[0], ("GET", "/v1/status", 10.0))

    def test_prepare_closes_with_the_time_left(self):
        timeouts = []
        real = localapi.request

        def spy(home, method, path, body=None, timeout=localapi.STATUS_TIMEOUT, env=None):
            timeouts.append(timeout)
            return real(home, method, path, body, timeout, env)

        self.serve({("POST", "/v1/prepare"): (200, {"items": []})})
        with mock.patch.object(localapi, "request", side_effect=spy):
            for left in (7.5, 0.05, None, "odd", 30):
                self.assertTrue(localapi.prepare(self.t.home, "dolphin-emu", left, self.env)["ok"])
        self.assertEqual(timeouts, [7.5, 0.2, 9.5, 9.5, 9.5])

    def test_prepare_deadline_only_shortens_and_expires_without_a_request(self):
        # Followup review, INV-3: a call that waited before reaching the
        # backend opens no request once the gate may have let the game start.
        timeouts = []
        real = localapi.request

        def spy(home, method, path, body=None, timeout=localapi.STATUS_TIMEOUT, env=None):
            timeouts.append(timeout)
            return real(home, method, path, body, timeout, env)

        daemon = self.serve({("POST", "/v1/prepare"): (200, {"items": []})})
        clock = lambda: 1000.0  # noqa: E731
        with mock.patch.object(localapi, "request", side_effect=spy):
            # 3 s left on the system clock: the 7.5 s of the frontend shrink.
            self.assertTrue(localapi.prepare(self.t.home, "x", 7.5, self.env, 1_003_000, clock)["ok"])
            # A deadline later than the timeout never lengthens it.
            self.assertTrue(localapi.prepare(self.t.home, "x", 2.0, self.env, 1_060_000, clock)["ok"])
            # Past or nearly past: nothing is sent.
            for deadline in (999_000, 1_000_100):
                self.assertEqual(
                    localapi.prepare(self.t.home, "x", 7.5, self.env, deadline, clock),
                    {"ok": False, "code": "gate_expired"},
                )
            # An odd deadline is ignored.
            self.assertTrue(localapi.prepare(self.t.home, "x", 1.0, self.env, "soon", clock)["ok"])
        self.assertEqual(timeouts, [3.0, 2.0, 1.0])
        self.assertEqual(len(daemon.requests), 3)

    def test_token_never_leaves_the_loopback(self):
        # Followup review: an address file that names another host is not
        # followed; the token is never sent there.
        for addr in ("example.com:80", "10.0.0.1:8080", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:99999",
                     "127.0.0.1:80/x", "user@127.0.0.1:80", ""):
            self.t.write_endpoint(addr)
            self.assertIsNone(localapi.endpoint(self.t.home, self.env), addr)
            self.assertEqual(localapi.status(self.t.home, self.env), {"ok": False, "code": "unreachable"})
        for addr in ("127.0.0.1:4100", "[::1]:4100", "localhost:4100"):
            self.t.write_endpoint(addr)
            self.assertEqual(localapi.endpoint(self.t.home, self.env), (addr, TOKEN))

    def test_redirect_is_not_followed(self):
        # Followup review: urllib would resend the Authorization header to
        # the target of a redirect; the backend follows none.
        target = FakeDaemon({("GET", "/v1/status"): (200, {"queue_length": 0})})
        self.addCleanup(target.close)
        source = self.serve({})
        source.routes[("GET", "/v1/status")] = (302, {"code": "moved"})
        location = "http://%s/v1/status" % target.addr

        import http.server

        original = http.server.BaseHTTPRequestHandler.end_headers

        def end_headers(handler):
            if handler.server is source.server and handler.command == "GET":
                handler.send_header("Location", location)
            original(handler)

        with mock.patch.object(http.server.BaseHTTPRequestHandler, "end_headers", end_headers):
            answer = localapi.status(self.t.home, self.env)
            self.assertEqual(answer, {"ok": False, "code": "moved"})
            self.assertEqual(target.requests, [])
            # Control: a plain opener follows it, with the token.
            plain = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            with mock.patch.object(localapi, "_OPENER", plain):
                self.assertTrue(localapi.status(self.t.home, self.env)["ok"])
        self.assertEqual([r[2] for r in target.requests], ["Bearer " + TOKEN])

    def test_story_5_2_relays_each_operation(self):
        # Story 5.2: one request per operation, with its method, path, body
        # and timeout; the answer is relayed and never holds the token.
        version = "sha256:" + "1" * 64
        routes = {
            ("GET", "/v1/status"): (200, {"enrolled": True, "saves": [], "queue_length": 0, "upload_delays": [], "sessions": []}),
            ("GET", "/v1/conflicts"): (200, {"conflicts": [], "offline": False}),
            ("POST", "/v1/resolutions"): (200, {"chosen": version}),
            ("POST", "/v1/postponements"): (200, {"conflicts": []}),
            ("GET", "/v1/history?adapter=dolphin&title_id=GALE01"): (200, {"versions": []}),
            ("POST", "/v1/restorations"): (200, {"version_id": version}),
            ("POST", "/v1/account"): (200, {"device_name": "Deck"}),
            ("POST", "/v1/join"): (200, {"state": "waiting", "pairing_code": "7K4M-Q2XD", "expires_in_ms": 600000}),
            ("GET", "/v1/join"): (200, {"state": "linked", "expires_in_ms": 0}),
            ("DELETE", "/v1/join"): (200, {"state": "none", "expires_in_ms": 0}),
            ("POST", "/v1/approvals"): (200, {"device_name": "PC", "device_type": "pc"}),
            ("POST", "/v1/setup/launch"): (200, {"enrolled": False}),
        }
        daemon = self.serve(routes)
        timeouts = []
        real = localapi.request

        def spy(home, method, path, body=None, timeout=localapi.STATUS_TIMEOUT, env=None):
            timeouts.append((method, path.split("?")[0], timeout))
            return real(home, method, path, body, timeout, env)

        h, e = self.t.home, self.env
        calls = [
            lambda: localapi.panel_status(h, e),
            lambda: localapi.conflicts(h, e),
            lambda: localapi.resolve(h, version, e),
            lambda: localapi.later(h, "c0ffee00-0000-4000-8000-000000000001", e),
            lambda: localapi.history(h, "dolphin", "GALE01", e),
            lambda: localapi.restore(h, "dolphin", "GALE01", version, e),
            lambda: localapi.create_account(h, e),
            lambda: localapi.start_join(h, e),
            lambda: localapi.join_status(h, e),
            lambda: localapi.cancel_join(h, e),
            lambda: localapi.pair(h, "ab cd-2345", e),
            lambda: localapi.mark_first_launch(h, e),
        ]
        with mock.patch.object(localapi, "request", side_effect=spy):
            answers = [call() for call in calls]
        for answer in answers:
            self.assertTrue(answer["ok"], answer)
            self.assertNotIn(TOKEN, repr(answer))
        bodies = [(r[0], r[1], r[3]) for r in daemon.requests]
        self.assertEqual(
            bodies,
            [
                ("GET", "/v1/status", None),
                ("GET", "/v1/conflicts", None),
                ("POST", "/v1/resolutions", {"version": version}),
                ("POST", "/v1/postponements", {"ref": "c0ffee00-0000-4000-8000-000000000001"}),
                ("GET", "/v1/history?adapter=dolphin&title_id=GALE01", None),
                ("POST", "/v1/restorations", {"adapter": "dolphin", "title_id": "GALE01", "version": version}),
                ("POST", "/v1/account", {"device_type": "steam_deck"}),
                ("POST", "/v1/join", {"device_type": "steam_deck"}),
                ("GET", "/v1/join", None),
                ("DELETE", "/v1/join", None),
                ("POST", "/v1/approvals", {"pairing_code": "ab cd-2345"}),
                ("POST", "/v1/setup/launch", None),
            ],
        )
        self.assertTrue(all(r[2] == "Bearer " + TOKEN for r in daemon.requests))
        self.assertEqual(
            [t[2] for t in timeouts],
            [5.0, 5.0, 120.0, 5.0, 5.0, 120.0, 30.0, 30.0, 30.0, 5.0, 30.0, 5.0],
        )

    def test_story_5_2_history_encodes_its_query(self):
        daemon = self.serve({("GET", "/v1/history?adapter=a+b&title_id=x%26y%3Dz"): (200, {"versions": []})})
        self.assertTrue(localapi.history(self.t.home, "a b", "x&y=z", self.env)["ok"])
        self.assertEqual(daemon.requests[0][1], "/v1/history?adapter=a+b&title_id=x%26y%3Dz")

    def test_story_5_2_refuses_empty_or_odd_arguments_without_a_request(self):
        daemon = self.serve({})
        h, e = self.t.home, self.env
        refused = {"ok": False, "code": "invalid_request"}
        for bad in ("", None, 42, ["x"]):
            self.assertEqual(localapi.resolve(h, bad, e), refused)
            # An empty ref would postpone every Conflict: never sent.
            self.assertEqual(localapi.later(h, bad, e), refused)
            self.assertEqual(localapi.history(h, bad, "GALE01", e), refused)
            self.assertEqual(localapi.history(h, "dolphin", bad, e), refused)
            self.assertEqual(localapi.restore(h, "dolphin", "GALE01", bad, e), refused)
            self.assertEqual(localapi.restore(h, bad, "GALE01", "1a2b3c4d", e), refused)
            self.assertEqual(localapi.pair(h, bad, e), refused)
        self.assertEqual(daemon.requests, [])

    def test_story_5_2_problem_codes_are_relayed(self):
        for path, method, code, call in (
            ("/v1/approvals", "POST", "pairing_code_expired", lambda: localapi.pair(self.t.home, "7K4M-Q2XD", self.env)),
            ("/v1/account", "POST", "too_many_accounts", lambda: localapi.create_account(self.t.home, self.env)),
            ("/v1/restorations", "POST", "conflict_open",
             lambda: localapi.restore(self.t.home, "dolphin", "GALE01", "1a2b3c4d", self.env)),
        ):
            self.serve({(method, path): (409, {"code": code})})
            self.assertEqual(call(), {"ok": False, "code": code})

    def test_story_5_3_links_and_recover(self):
        buy = "https://sync.example/buy?ref=spr_" + "A" * 43
        open_url = "https://sync.example/account/open?t=sal_" + "B" * 43
        items = [
            {"adapter": "eden", "state": "up_to_date", "action": "fetch", "written": True},
            {"adapter": "lichii", "state": "local_changes", "cause": "licence_trial_ended", "action": "none", "written": False},
            {"adapter": "dolphin", "state": "up_to_date", "action": "nothing", "written": False},
            {"adapter": "ppsspp", "state": "conflict", "action": "conflict", "written": False},
            {"adapter": "rpcs3", "state": "failed", "action": "none", "written": False},
            # Followup review: the emulator is open, nothing is written until it closes.
            {"adapter": "pcsx2", "state": "behind", "cause": "emulator_running", "action": "fetch", "written": False},
            {"adapter": "cemu", "state": "behind", "cause": "fetch_unavailable", "action": "none", "written": False},
            # A save the player deleted from this Deck counts nowhere.
            {"adapter": "melonds", "state": "behind", "cause": "save_removed", "action": "none", "written": False},
        ]
        daemon = self.serve({
            ("POST", "/v1/purchases"): (200, {"url": buy, "expires_at": "2026-12-11T13:00:00Z"}),
            ("POST", "/v1/account/link"): (200, {"url": open_url, "expires_at": "2026-12-11T12:15:00Z"}),
            ("POST", "/v1/sync"): (200, {"items": items}),
        })
        timeouts = []
        real = localapi.request

        def spy(home, method, path, body=None, timeout=localapi.STATUS_TIMEOUT, env=None):
            timeouts.append(timeout)
            return real(home, method, path, body, timeout, env)

        h, e = self.t.home, self.env
        with mock.patch.object(localapi, "request", side_effect=spy):
            bought = localapi.purchase_link(h, e)
            opened = localapi.account_link(h, e)
            recovered = localapi.recover(h, e)
        self.assertEqual(bought, {"ok": True, "result": {"url": buy, "expires_at": "2026-12-11T13:00:00Z"}})
        self.assertEqual(opened, {"ok": True, "result": {"url": open_url, "expires_at": "2026-12-11T12:15:00Z"}})
        self.assertEqual(recovered, {"ok": True, "result": {"written": 1, "kept": 1, "conflict": 1, "failed": 1, "waiting": 1, "missed": 1}})
        self.assertEqual(
            [(r[0], r[1], r[3]) for r in daemon.requests],
            [("POST", "/v1/purchases", None), ("POST", "/v1/account/link", None), ("POST", "/v1/sync", None)],
        )
        self.assertEqual(timeouts, [30.0, 30.0, 300.0])
        for answer in (bought, opened, recovered):
            self.assertNotIn(TOKEN, repr(answer))

    def test_story_5_3_link_problems_and_odd_answers(self):
        for path, status, code, call in (
            ("/v1/purchases", 503, "purchase_unavailable", localapi.purchase_link),
            ("/v1/purchases", 409, "not_enrolled", localapi.purchase_link),
            ("/v1/account/link", 400, "invalid_device_token", localapi.account_link),
            ("/v1/account/link", 503, "service_unreachable", localapi.account_link),
            ("/v1/sync", 409, "not_enrolled", localapi.recover),
        ):
            self.serve({("POST", path): (status, {"code": code})})
            self.assertEqual(call(self.t.home, self.env), {"ok": False, "code": code})
        # An answer without a url is no link.
        self.serve({("POST", "/v1/purchases"): (200, {"expires_at": "2026-12-11T13:00:00Z"})})
        self.assertEqual(localapi.purchase_link(self.t.home, self.env), {"ok": False, "code": "unreachable"})
        self.assertEqual(localapi.purchase_link(self.t.home + "-none", self.env), {"ok": False, "code": "unreachable"})

    def test_addr_and_token_are_read_at_each_call(self):
        self.t.write_endpoint("127.0.0.1:%d" % closed_port())
        self.assertFalse(localapi.answers(self.t.home, self.env))
        self.serve({("GET", "/v1/status"): (200, {"queue_length": 0})})
        self.assertTrue(localapi.answers(self.t.home, self.env))


if __name__ == "__main__":
    unittest.main()
