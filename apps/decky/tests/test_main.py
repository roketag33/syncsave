import asyncio
import functools
import importlib.util
import logging
import os
import unittest
from unittest import mock

from syncsave_decky import setup

from .support import TOKEN, FakeDaemon, TempHome, capture_logger
from .test_setup import FakeRun

_MAIN = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "main.py")


def load_main():
    spec = importlib.util.spec_from_file_location("syncsave_decky_main", _MAIN)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class PluginTest(unittest.TestCase):
    """The callables of the frontend: ok or a code, never an exception."""

    def setUp(self):
        self.main = load_main()
        self.t = TempHome()
        self.addCleanup(self.t.cleanup)
        self.log, self.capture = capture_logger("syncsave-test-main-%s" % self.id())
        patches = [
            mock.patch.object(self.main, "_home", lambda: self.t.home),
            mock.patch.object(self.main, "_plugin_dir", lambda: self.t.plugin),
            mock.patch.object(self.main, "_logger", lambda: self.log),
            mock.patch.dict(os.environ, {"XDG_STATE_HOME": "", "XDG_CONFIG_HOME": ""}),
        ]
        for p in patches:
            p.start()
            self.addCleanup(p.stop)
        self.plugin = self.main.Plugin()

    def test_unreachable_without_daemon(self):
        for call in (
            self.plugin.link_shortcut("12345678901234567890"),
            self.plugin.prepare("dolphin-emu"),
            self.plugin.finish("dolphin-emu"),
            self.plugin.sync(),
        ):
            self.assertEqual(asyncio.run(call), {"ok": False, "code": "unreachable"})

    def test_ok_with_daemon(self):
        daemon = FakeDaemon({("POST", "/v1/finish"): (200, {"items": [{"adapter": "dolphin", "state": "up_to_date"}]})})
        self.addCleanup(daemon.close)
        self.t.write_endpoint(daemon.addr)
        answer = asyncio.run(self.plugin.finish("dolphin-emu"))
        self.assertEqual(answer, {"ok": True, "result": {"items": [{"adapter": "dolphin", "state": "up_to_date"}]}})

    def story_5_2_calls(self):
        p = self.plugin
        version = "sha256:" + "2" * 64
        return [
            p.status(),
            p.conflicts(),
            p.resolve(version),
            p.later(version),
            p.history("dolphin", "GALE01"),
            p.restore("dolphin", "GALE01", version),
            p.create_account(),
            p.start_join(),
            p.join_status(),
            p.cancel_join(),
            p.pair("7K4M-Q2XD"),
            p.mark_first_launch(),
        ]

    def test_story_5_2_unreachable_without_daemon(self):
        for call in self.story_5_2_calls():
            self.assertEqual(asyncio.run(call), {"ok": False, "code": "unreachable"})

    def test_story_5_2_answers_never_hold_the_token(self):
        # Every route answers, and one of them even echoes the request: the
        # token sent to the Daemon never comes back to the frontend.
        daemon = FakeDaemon()
        self.addCleanup(daemon.close)
        for method, path in (
            ("GET", "/v1/status"), ("GET", "/v1/conflicts"), ("POST", "/v1/resolutions"),
            ("POST", "/v1/postponements"), ("GET", "/v1/history?adapter=dolphin&title_id=GALE01"),
            ("POST", "/v1/restorations"), ("POST", "/v1/account"), ("POST", "/v1/join"), ("GET", "/v1/join"),
            ("DELETE", "/v1/join"), ("POST", "/v1/approvals"), ("POST", "/v1/setup/launch"),
        ):
            daemon.routes[(method, path)] = (200, {"state": "none", "expires_in_ms": 0})
        self.t.write_endpoint(daemon.addr)
        answers = [asyncio.run(call) for call in self.story_5_2_calls()]
        self.assertEqual(len(daemon.requests), 12)
        for answer in answers:
            self.assertTrue(answer["ok"], answer)
            self.assertNotIn(TOKEN, repr(answer))
        self.assert_logs_clean()

    def test_story_5_2_odd_arguments_send_nothing(self):
        daemon = FakeDaemon()
        self.addCleanup(daemon.close)
        self.t.write_endpoint(daemon.addr)
        for call in (self.plugin.resolve(None), self.plugin.later(""), self.plugin.history("dolphin"),
                     self.plugin.restore("dolphin", "GALE01"), self.plugin.pair(None)):
            self.assertEqual(asyncio.run(call), {"ok": False, "code": "invalid_request"})
        self.assertEqual(daemon.requests, [])

    def test_story_5_3_links_are_never_logged(self):
        buy = "https://sync.example/buy?ref=spr_" + "C" * 43
        open_url = "https://sync.example/account/open?t=sal_" + "D" * 43
        daemon = FakeDaemon({
            ("POST", "/v1/purchases"): (200, {"url": buy, "expires_at": "2026-12-11T13:00:00Z"}),
            ("POST", "/v1/account/link"): (200, {"url": open_url, "expires_at": "2026-12-11T12:15:00Z"}),
            ("POST", "/v1/sync"): (200, {"items": [{"adapter": "eden", "state": "up_to_date", "written": True}]}),
        })
        self.addCleanup(daemon.close)
        self.t.write_endpoint(daemon.addr)
        root_level = logging.getLogger().level
        root, root_capture = capture_logger("")
        self.addCleanup(root.setLevel, root_level)
        self.addCleanup(root.removeHandler, root_capture)
        self.assertEqual(asyncio.run(self.plugin.purchase_link())["result"]["url"], buy)
        self.assertEqual(asyncio.run(self.plugin.account_link())["result"]["url"], open_url)
        recovered = asyncio.run(self.plugin.recover())
        self.assertEqual(recovered, {"ok": True, "result": {"written": 1, "kept": 0, "conflict": 0, "failed": 0, "waiting": 0, "missed": 0}})
        self.assertNotIn(TOKEN, repr(recovered))
        # A crash whose message holds the link logs only its type.
        with mock.patch.object(self.main.localapi, "purchase_link", side_effect=RuntimeError(buy)):
            self.assertEqual(asyncio.run(self.plugin.purchase_link()), {"ok": False, "code": "unreachable"})
        for line in self.capture.lines + root_capture.lines:
            self.assertNotIn("spr_", line)
            self.assertNotIn("sal_", line)
            self.assertNotIn("sync.example", line)
        self.assert_logs_clean()

    def test_story_5_3_unreachable_without_daemon(self):
        for call in (self.plugin.purchase_link(), self.plugin.account_link(), self.plugin.recover()):
            self.assertEqual(asyncio.run(call), {"ok": False, "code": "unreachable"})

    def test_prepare_passes_the_time_left(self):
        with mock.patch.object(self.main.localapi, "prepare", return_value={"ok": True, "result": None}) as prepare:
            asyncio.run(self.plugin.prepare("dolphin-emu", 6.5, 1_700_000_006_500))
        self.assertEqual(prepare.call_args.args[1:], ("dolphin-emu", 6.5, None, 1_700_000_006_500))

    def test_a_crash_never_reaches_the_frontend(self):
        with mock.patch.object(self.main.localapi, "prepare", side_effect=RuntimeError(self.t.home)):
            self.assertEqual(asyncio.run(self.plugin.prepare("x")), {"ok": False, "code": "unreachable"})
        self.assert_logs_clean()

    def test_main_logs_hold_no_token_nor_home(self):
        daemon = FakeDaemon({("GET", "/v1/status"): (200, {"queue_length": 0})})
        self.addCleanup(daemon.close)
        real = setup.ensure_daemon
        run = FakeRun()
        with mock.patch.object(self.main.setup, "ensure_daemon", functools.partial(real, run=run)):
            asyncio.run(self.plugin._main())  # no Daemon: installs
            self.t.write_endpoint(daemon.addr)
            asyncio.run(self.plugin._main())  # Daemon answers
            asyncio.run(self.plugin._unload())
        self.assertEqual(len(run.calls), 2)
        self.assertTrue(self.capture.lines)
        self.assert_logs_clean()

    def assert_logs_clean(self):
        for line in self.capture.lines:
            self.assertNotIn(TOKEN, line)
            self.assertNotIn(self.t.root, line)


if __name__ == "__main__":
    unittest.main()
