"""Story 5.4: the Daemon of the Deck replaced when a newer plugin is installed
over it, and updated from the panel. A fake systemd starts and stops a fake
Daemon, whose binary is a text file: "0.2.0", "0.2.0 dead" (says its version,
never answers) or "broken" (does not run)."""

import asyncio
import json
import os
import unittest
from unittest import mock

from syncsave_decky import localapi, setup, update

from .support import TOKEN, FakeDaemon, TempHome, capture_logger
from .test_main import load_main

UNIT_TEXT = "[Service]\nExecStart=%h/.local/bin/syncsave daemon\n"
PAGE = "https://sync.example.test/download"


def version_of(path):
    with open(path, "r", encoding="utf-8") as f:
        first = f.read().split(" ")[0].strip()
    return first if setup.parse_version(first) else ""


class Deck:
    """The home of a Deck, its systemd user manager and its Daemon."""

    def __init__(self, test, installed, bundled, plugin="0.2.0", unit=True):
        self.t = TempHome()
        test.addCleanup(self.t.cleanup)
        self.log, self.capture = capture_logger("syncsave-test-%s" % test.id())
        self.daemon = FakeDaemon()
        test.addCleanup(self.daemon.close)
        self.binary = setup.binary_path(self.t.home)
        self.calls = []
        self.clock = 0.0
        self.restart_at = None
        self.playing = False
        self.active = False
        self.foreign = False
        if installed is not None:
            self.write(self.binary, installed)
        self.write(os.path.join(self.t.plugin, "bin", "syncsave"), bundled)
        self.write(os.path.join(self.t.plugin, "package.json"), json.dumps({"version": plugin}))
        if unit:
            self.write(os.path.join(self.t.home, ".config", "systemd", "user", "syncsave.service"), UNIT_TEXT)

    @staticmethod
    def write(path, text):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)

    def content(self):
        with open(self.binary, "r", encoding="utf-8") as f:
            return f.read()

    def leftovers(self):
        return sorted(n for n in os.listdir(os.path.dirname(self.binary)) if n != "syncsave")

    def start(self):
        self.active = True
        text = self.content()
        if " " in text or not setup.parse_version(text):
            return
        self.daemon.routes[("GET", "/v1/status")] = (200, {"queue_length": 0, "daemon_version": text})
        self.t.write_endpoint(self.daemon.addr)

    def stop(self):
        self.active = False
        self.restart_at = None
        for name in (localapi.ADDR_FILE, localapi.TOKEN_FILE):
            path = os.path.join(self.t.state, name)
            if os.path.exists(path):
                os.unlink(path)

    def run(self, cmd, **_kwargs):
        verb = cmd[2]
        self.calls.append(verb)
        code = 0
        if verb == "is-active":
            code = 0 if self.active and not self.foreign else 3
        elif verb == "stop":
            self.stop()
        elif verb in ("start", "enable"):
            self.start()
        return mock.Mock(returncode=code)

    def sleep(self, seconds):
        self.clock += seconds
        if self.restart_at is not None and self.clock >= self.restart_at:
            self.stop()
            self.start()

    def ensure(self):
        return setup.ensure_daemon(
            self.t.home, self.t.plugin, {}, run=self.run, log=self.log, version_of=version_of,
            busy=lambda: self.playing, sleep=self.sleep, now=lambda: self.clock,
        )

    def publish(self, version, binary=None, **answer):
        """The answers of the Daemon to the update; binary: what it installs."""

        def apply():
            if binary is not None:
                # As ReplaceExecutable: by renames, never in place.
                self.write(self.binary + ".incoming", binary)
                os.replace(self.binary + ".incoming", self.binary)
                self.restart_at = self.clock + 5
            return {"state": "installed", "kind": "daemon", "current_version": "0.1.0", "available_version": version,
                    "restart_required": True, "download_url": PAGE, **answer}

        self.daemon.routes[("POST", "/v1/update/apply")] = (200, apply)

    def apply(self):
        with mock.patch.object(setup, "binary_version", version_of):
            return update.apply(
                self.t.home, {}, self.log, run=self.run, busy=lambda: self.playing, sleep=self.sleep, now=lambda: self.clock
            )

    def applied(self):
        return [r for r in self.daemon.requests if r[1] == "/v1/update/apply"]


class ReinstallTest(unittest.TestCase):
    """E05-REQ-75 to E05-REQ-77: a plugin installed over an older one."""

    def clean(self, deck):
        self.assertEqual(deck.leftovers(), [])
        for line in deck.capture.lines:
            self.assertNotIn(deck.t.root, line)
            self.assertNotIn(TOKEN, line)

    def test_newer_daemon_replaces_the_running_one(self):
        deck = Deck(self, "0.1.0", "0.2.0")
        deck.start()
        self.assertEqual(deck.ensure(), setup.UPGRADED)
        self.assertEqual(deck.content(), "0.2.0")
        self.assertEqual(deck.calls, ["is-active", "stop", "start"])
        self.clean(deck)
        # The next load changes nothing.
        deck.calls.clear()
        self.assertEqual(deck.ensure(), setup.RUNNING)
        self.assertEqual(deck.calls, [])

    def test_newer_daemon_replaces_a_stopped_one(self):
        deck = Deck(self, "0.1.0", "0.2.0")
        self.assertEqual(deck.ensure(), setup.UPGRADED)
        self.assertEqual((deck.content(), deck.calls), ("0.2.0", ["start"]))
        self.clean(deck)

    def test_newer_daemon_without_a_unit_gets_one(self):
        deck = Deck(self, "0.1.0", "0.2.0", unit=False)
        self.assertEqual(deck.ensure(), setup.UPGRADED)
        self.assertEqual((deck.content(), deck.calls), ("0.2.0", ["daemon-reload", "enable"]))

    def test_older_same_or_unreadable_versions_change_nothing(self):
        for installed, bundled, plugin in (
            ("0.3.0", "0.2.0", "0.2.0"),
            ("0.2.0", "0.2.0", "0.2.0"),
            ("0.10.0", "0.9.0", "0.9.0"),
            ("not a version", "0.2.0", "0.2.0"),
            ("0.1.0", "0.2.0", "nonsense"),
        ):
            with self.subTest(installed=installed, plugin=plugin):
                deck = Deck(self, installed, bundled, plugin)
                deck.start()
                self.assertIn(deck.ensure(), (setup.RUNNING, setup.STARTED))
                self.assertEqual(deck.content(), installed)
                self.assertNotIn("stop", deck.calls)
                self.clean(deck)

    def test_new_daemon_that_does_not_start_gives_way_to_the_old_one(self):
        deck = Deck(self, "0.1.0", "0.2.0 dead")
        deck.start()
        self.assertEqual(deck.ensure(), setup.ROLLED_BACK)
        self.assertEqual(deck.content(), "0.1.0")
        self.assertTrue(localapi.answers(deck.t.home, {}))
        self.clean(deck)
        # Not tried again at each load; a later version is.
        deck.calls.clear()
        self.assertEqual(deck.ensure(), setup.RUNNING)
        self.assertEqual(deck.calls, [])
        deck.write(os.path.join(deck.t.plugin, "bin", "syncsave"), "0.2.1")
        deck.write(os.path.join(deck.t.plugin, "package.json"), '{"version": "0.2.1"}')
        self.assertEqual(deck.ensure(), setup.UPGRADED)
        self.assertEqual(deck.content(), "0.2.1")

    def test_new_binary_that_does_not_run_never_stops_the_old_one(self):
        deck = Deck(self, "0.1.0", "broken")
        deck.start()
        self.assertEqual(deck.ensure(), setup.ROLLED_BACK)
        self.assertEqual((deck.content(), deck.calls), ("0.1.0", ["is-active"]))
        self.clean(deck)

    def test_waits_for_the_game_then_for_the_synchronisation(self):
        deck = Deck(self, "0.1.0", "0.2.0")
        deck.start()
        deck.playing = True
        self.assertEqual(deck.ensure(), setup.POSTPONED)
        deck.playing = False
        with mock.patch.object(localapi, "status", return_value={"ok": False, "code": localapi.UNREACHABLE}):
            self.assertEqual(deck.ensure(), setup.POSTPONED)
        self.assertEqual(deck.content(), "0.1.0")
        self.assertNotIn("stop", deck.calls)
        self.assertEqual(deck.ensure(), setup.UPGRADED)

    def test_the_daemon_of_the_application_and_another_unit_are_left_alone(self):
        deck = Deck(self, "0.1.0", "0.2.0")
        deck.start()
        deck.foreign = True
        self.assertEqual(deck.ensure(), setup.RUNNING)
        other = Deck(self, "0.1.0", "0.2.0")
        other.write(os.path.join(other.t.home, ".config", "systemd", "user", "syncsave.service"),
                    "[Service]\nExecStart=/opt/syncsave daemon\n")
        self.assertEqual(other.ensure(), setup.STARTED)
        self.assertEqual((deck.content(), other.content()), ("0.1.0", "0.1.0"))

    def test_a_change_cut_before_its_end_is_finished_at_the_next_load(self):
        for binary, outcome, left in (("0.2.0", setup.STARTED, "0.2.0"), ("0.2.0 dead", setup.ROLLED_BACK, "0.1.0")):
            with self.subTest(binary=binary):
                deck = Deck(self, binary, "0.2.0")
                deck.write(setup.previous_path(deck.t.home), "0.1.0")
                self.assertEqual(deck.ensure(), outcome)
                self.assertEqual(deck.content(), left)
                self.clean(deck)

    def test_main_tries_again_once_the_game_is_over(self):
        main = load_main()
        outcomes = [setup.POSTPONED, setup.POSTPONED, setup.UPGRADED]
        waits = []

        async def no_wait(seconds):
            waits.append(seconds)

        plugin = main.Plugin()
        with mock.patch.object(main.setup, "ensure_daemon", side_effect=lambda *_a, **_k: outcomes.pop(0)), \
                mock.patch.object(main.asyncio, "sleep", no_wait):
            asyncio.run(plugin._main())
        self.assertEqual((plugin.setup_outcome, waits), (setup.UPGRADED, [main.RETRY_SECONDS] * 2))

    def test_versions_and_games(self):
        order = ["0.1.0-dev", "0.1.0", "0.1.1", "0.2.0", "0.10.0", "1.0.0"]
        self.assertEqual(sorted(reversed(order), key=setup.parse_version), order)
        for bad in ("", "1.2", "v1.2.3", "01.2.3", "1.2.3\n", None, 3):
            self.assertIsNone(setup.parse_version(bad))
        t = TempHome()
        self.addCleanup(t.cleanup)
        proc = os.path.join(t.root, "proc")
        Deck.write(os.path.join(proc, "10", "cmdline"), "steam\0-gamepadui\0")
        Deck.write(os.path.join(proc, "self", "cmdline"), "SteamLaunch\0")
        self.assertFalse(setup.game_running(proc))
        Deck.write(os.path.join(proc, "11", "cmdline"), "reaper\0SteamLaunch\0AppId=1\0--\0dolphin-emu\0")
        self.assertTrue(setup.game_running(proc))
        self.assertFalse(setup.game_running(os.path.join(t.root, "absent")))


class PanelUpdateTest(unittest.TestCase):
    """E05-REQ-70 to E05-REQ-74 and E05-REQ-79, on the side of the backend."""

    def deck(self, installed="0.1.0"):
        deck = Deck(self, installed, installed, plugin="0.1.0")
        deck.start()
        return deck

    def test_check_gives_both_versions_and_the_address(self):
        deck = self.deck()
        deck.daemon.routes[("POST", "/v1/update/check")] = (200, {
            "state": "available", "current_version": "0.1.0", "available_version": "0.2.0", "kind": "daemon",
            "target": "linux-amd64", "restart_required": False, "download_url": PAGE, "field_of_the_future": {"a": 1},
        })
        self.assertEqual(update.check(deck.t.home, deck.t.plugin, {}), {"ok": True, "result": {
            "state": "available", "current_version": "0.1.0", "available_version": "0.2.0", "kind": "daemon",
            "download_url": PAGE, "plugin_version": "0.1.0",
        }})
        self.assertEqual(update.check(deck.t.home, deck.t.plugin, {}, setup.ROLLED_BACK)["result"]["setup"], "rolled_back")
        self.assertEqual(deck.applied(), [])

    def test_apply_installs_then_waits_for_the_new_daemon(self):
        deck = self.deck()
        deck.publish("0.2.0", binary="0.2.0")
        answer = deck.apply()
        self.assertEqual(answer["result"]["state"], "installed")
        self.assertEqual((answer["result"]["current_version"], answer["result"]["restarted"]), ("0.2.0", True))
        self.assertEqual((deck.content(), deck.leftovers()), ("0.2.0", []))
        # The Daemon restarts by its own unit, never by the plugin.
        self.assertEqual(deck.calls, [])

    def test_a_refused_signature_is_relayed(self):
        deck = self.deck()
        deck.publish("0.2.0", state="refused", code="update_invalid_signature", available_version="")
        self.assertEqual(deck.apply()["result"], {
            "state": "refused", "code": "update_invalid_signature", "current_version": "0.1.0", "kind": "daemon", "download_url": PAGE,
        })
        self.assertEqual((deck.content(), deck.leftovers(), deck.calls), ("0.1.0", [], []))

    def test_an_update_that_does_not_start_is_taken_back(self):
        deck = self.deck()
        deck.publish("0.2.0", binary="0.2.0 dead")
        self.assertEqual(deck.apply()["result"]["state"], "rolled_back")
        self.assertEqual((deck.content(), deck.leftovers(), deck.calls), ("0.1.0", [], ["stop", "start"]))
        self.assertTrue(localapi.answers(deck.t.home, {}))

    def test_nothing_is_asked_while_a_game_runs(self):
        deck = self.deck()
        deck.publish("0.2.0", binary="0.2.0")
        deck.playing = True
        self.assertEqual(deck.apply()["result"], {"state": "postponed", "code": "update_game_running"})
        self.assertEqual((deck.applied(), deck.leftovers()), ([], []))

    def test_one_change_at_a_time(self):
        deck = self.deck()
        busy = {"ok": False, "code": "update_in_progress"}
        with setup.LOCK:
            self.assertEqual(update.check(deck.t.home, deck.t.plugin, {}), busy)
            self.assertEqual(deck.apply(), busy)
        self.assertEqual(deck.daemon.requests, [])

    def test_answer_lost_while_the_daemon_restarts(self):
        deck = self.deck()
        deck.publish("0.2.0", binary="0.2.0")
        status, body = deck.daemon.routes[("POST", "/v1/update/apply")]
        # An unreadable answer, after the binary changed.
        deck.daemon.routes[("POST", "/v1/update/apply")] = (500, lambda: body() and "cut")
        self.assertEqual(deck.apply()["result"]["state"], "installed")
        self.assertEqual((deck.content(), deck.leftovers()), ("0.2.0", []))

    def test_daemon_of_the_application_restarts_later(self):
        deck = self.deck()
        deck.publish("0.2.0", kind="desktop")
        result = deck.apply()["result"]
        self.assertEqual((result["state"], result["current_version"], "restarted" in result), ("installed", "0.1.0", False))
        self.assertEqual((deck.content(), deck.leftovers(), deck.calls), ("0.1.0", [], []))

    def test_new_plugin_with_a_daemon_that_cannot_update(self):
        # Its unknown routes answer not_found, as the local API always did.
        deck = self.deck()
        self.assertEqual(update.check(deck.t.home, deck.t.plugin, {}),
                         {"ok": True, "result": {"state": "unsupported", "plugin_version": "0.1.0"}})
        self.assertEqual(deck.apply(), {"ok": True, "result": {"state": "unsupported"}})
        self.assertEqual(deck.leftovers(), [])

    def test_an_installed_update_settles_the_failure_of_the_setup(self):
        main = load_main()
        plugin = main.Plugin()
        for state, left in (("refused", setup.ROLLED_BACK), ("installed", "")):
            plugin.setup_outcome = setup.ROLLED_BACK
            with mock.patch.object(main.update, "apply", return_value={"ok": True, "result": {"state": state}}):
                asyncio.run(plugin.update_apply())
            self.assertEqual(plugin.setup_outcome, left)

    def test_main_relays_and_never_raises(self):
        main = load_main()
        deck = self.deck()
        log, _ = capture_logger("syncsave-test-update-main")
        with mock.patch.object(main, "_home", lambda: deck.t.home), \
                mock.patch.object(main, "_plugin_dir", lambda: deck.t.plugin), \
                mock.patch.object(main, "_logger", lambda: log), \
                mock.patch.dict(os.environ, {"XDG_STATE_HOME": ""}):
            plugin = main.Plugin()
            self.assertEqual(asyncio.run(plugin.update_check())["result"]["state"], "unsupported")
            self.assertEqual(asyncio.run(plugin.update_apply())["result"]["state"], "unsupported")
            deck.stop()
            self.assertEqual(asyncio.run(plugin.update_check()), {"ok": False, "code": "unreachable"})
            self.assertEqual(asyncio.run(plugin.update_apply()), {"ok": False, "code": "unreachable"})


if __name__ == "__main__":
    unittest.main()
