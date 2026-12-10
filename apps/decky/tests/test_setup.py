import os
import stat
import subprocess
import sys
import unittest

from syncsave_decky import localapi, setup

from .support import TOKEN, FakeDaemon, TempHome, capture_logger

LINUX = sys.platform.startswith("linux")


class FakeRun:
    """Stands for subprocess.run: records the commands, answers exit code 0."""

    def __init__(self, code=0):
        self.code = code
        self.calls = []
        self.envs = []

    def __call__(self, cmd, env=None, **_kwargs):
        self.calls.append(list(cmd))
        self.envs.append(env)
        return subprocess.CompletedProcess(cmd, self.code)


class EnsureDaemonTest(unittest.TestCase):
    def setUp(self):
        self.t = TempHome()
        self.addCleanup(self.t.cleanup)
        self.env = {}
        self.log, self.capture = capture_logger("syncsave-test-%s" % self.id())
        self.bin = os.path.join(self.t.home, ".local", "bin", "syncsave")
        self.unit = os.path.join(self.t.home, ".config", "systemd", "user", "syncsave.service")

    def ensure(self, run):
        return setup.ensure_daemon(self.t.home, self.t.plugin, self.env, run=run, log=self.log)

    def assert_logs_clean(self):
        for line in self.capture.lines:
            self.assertNotIn(TOKEN, line)
            self.assertNotIn(self.t.root, line)
            self.assertNotIn(self.t.home, line)

    def test_req04_installs_then_enables(self):
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.INSTALLED)
        with open(self.bin, "rb") as f:
            self.assertEqual(f.read(), b"#!/bin/sh\n# fake syncsave binary\n")
        with open(self.unit, "rb") as f:
            self.assertEqual(f.read(), b"[Unit]\nDescription=SyncSave\n")
        self.assertEqual(
            run.calls,
            [
                ["systemctl", "--user", "daemon-reload"],
                ["systemctl", "--user", "enable", "--now", "syncsave.service"],
            ],
        )
        if LINUX:
            self.assertEqual(stat.S_IMODE(os.stat(self.bin).st_mode), 0o755)
            self.assertEqual(stat.S_IMODE(os.stat(self.unit).st_mode), 0o644)
            self.assertEqual(run.envs[0]["XDG_RUNTIME_DIR"], "/run/user/%d" % os.getuid())
        leftovers = [n for n in os.listdir(os.path.dirname(self.bin)) if ".tmp-" in n]
        self.assertEqual(leftovers, [])
        self.assert_logs_clean()

    def test_req04_install_failure_is_logged_without_path(self):
        # .local/bin cannot be created: .local is a file.
        os.makedirs(self.t.home, exist_ok=True)
        local = os.path.join(self.t.home, ".local")
        os.rename(local, local + ".moved")
        with open(local, "w") as f:
            f.write("not a folder")
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.FAILED)
        self.assertEqual(run.calls, [])
        self.assertTrue(any("syncsave" in line for line in self.capture.lines))
        self.assert_logs_clean()

    def test_systemctl_failure_is_failed(self):
        self.assertEqual(self.ensure(FakeRun(code=1)), setup.FAILED)
        self.assert_logs_clean()

    def test_missing_systemctl_is_failed(self):
        def run(*_args, **_kwargs):
            raise FileNotFoundError(2, "No such file", os.path.join(self.t.home, "systemctl"))

        self.assertEqual(self.ensure(run), setup.FAILED)
        self.assert_logs_clean()

    def test_req05_answering_daemon_is_left_alone(self):
        daemon = FakeDaemon({("GET", "/v1/status"): (200, {"queue_length": 0})})
        self.addCleanup(daemon.close)
        self.t.write_endpoint(daemon.addr)
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.RUNNING)
        self.assertEqual(run.calls, [])
        self.assertFalse(os.path.exists(self.bin))
        self.assertFalse(os.path.exists(self.unit))
        self.assert_logs_clean()

    def test_req05_any_http_answer_counts(self):
        daemon = FakeDaemon({("GET", "/v1/status"): (401, {"code": "unauthorized"})})
        self.addCleanup(daemon.close)
        self.t.write_endpoint(daemon.addr)
        self.assertEqual(self.ensure(FakeRun()), setup.RUNNING)

    @unittest.skipUnless(LINUX, "flock is Linux only")
    def test_req05_held_lock_is_left_alone(self):
        import fcntl

        lock = os.path.join(self.t.state, localapi.LOCK_FILE)
        fd = os.open(lock, os.O_RDWR | os.O_CREAT, 0o600)
        self.addCleanup(os.close, fd)
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.LOCKED)
        self.assertEqual(run.calls, [])
        self.assertFalse(os.path.exists(self.bin))
        # A free lock does not stop the install, and is never created.
        fcntl.flock(fd, fcntl.LOCK_UN)
        self.assertFalse(setup.lock_held(lock))
        self.assertFalse(setup.lock_held(os.path.join(self.t.state, "absent.lock")))
        self.assertFalse(os.path.exists(os.path.join(self.t.state, "absent.lock")))

    def test_existing_unit_is_only_started(self):
        os.makedirs(os.path.dirname(self.unit))
        with open(self.unit, "wb") as f:
            f.write(b"[Unit]\nDescription=from the desktop package\n")
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.STARTED)
        self.assertEqual(run.calls, [["systemctl", "--user", "start", "syncsave.service"]])
        with open(self.unit, "rb") as f:
            self.assertEqual(f.read(), b"[Unit]\nDescription=from the desktop package\n")
        self.assertFalse(os.path.exists(self.bin))

    def test_existing_binary_is_kept_only_the_unit_is_added(self):
        # Followup review: a Daemon already in ~/.local/bin (Linux package,
        # updated since by AD-24) is never replaced by the one of the plugin.
        os.makedirs(os.path.dirname(self.bin))
        with open(self.bin, "wb") as f:
            f.write(b"#!/bin/sh\n# newer syncsave\n")
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.INSTALLED)
        with open(self.bin, "rb") as f:
            self.assertEqual(f.read(), b"#!/bin/sh\n# newer syncsave\n")
        self.assertTrue(os.path.isfile(self.unit))
        self.assertEqual(run.calls[-1], ["systemctl", "--user", "enable", "--now", "syncsave.service"])
        self.assert_logs_clean()

    @unittest.skipUnless(LINUX, "symbolic links")
    def test_dangling_unit_link_is_not_replaced(self):
        os.makedirs(os.path.dirname(self.unit))
        os.symlink(os.path.join(self.t.root, "absent.service"), self.unit)
        run = FakeRun()
        self.assertEqual(self.ensure(run), setup.STARTED)
        self.assertTrue(os.path.islink(self.unit))
        self.assertFalse(os.path.exists(self.bin))

    def test_xdg_config_home_unit_dir(self):
        config = os.path.join(self.t.root, "config")
        self.assertEqual(setup.unit_dir("h", {"XDG_CONFIG_HOME": config}), os.path.join(config, "systemd", "user"))
        self.assertEqual(setup.unit_dir("h", {}), os.path.join("h", ".config", "systemd", "user"))

    def test_req24_steam_shortcuts_untouched(self):
        vdf = os.path.join(self.t.home, ".steam", "steam", "userdata", "123", "config", "shortcuts.vdf")
        os.makedirs(os.path.dirname(vdf))
        content = b"\x00shortcuts\x00\x000\x00\x02appid\x00\x15\xcd\x5b\x07\x01AppName\x00Dolphin\x00\x08\x08\x08"
        with open(vdf, "wb") as f:
            f.write(content)
        before = os.stat(vdf).st_mtime_ns
        self.assertEqual(self.ensure(FakeRun()), setup.INSTALLED)
        with open(vdf, "rb") as f:
            self.assertEqual(f.read(), content)
        self.assertEqual(os.stat(vdf).st_mtime_ns, before)


@unittest.skipUnless(LINUX, "runs a fake systemctl shell script")
class FakeSystemctlTest(unittest.TestCase):
    """E05-REQ-04 with a real process: a fake systemctl on PATH."""

    def setUp(self):
        self.t = TempHome()
        self.addCleanup(self.t.cleanup)
        fakebin = os.path.join(self.t.root, "fakebin")
        os.makedirs(fakebin)
        self.record = os.path.join(self.t.root, "systemctl.log")
        script = os.path.join(fakebin, "systemctl")
        with open(script, "w") as f:
            f.write('#!/bin/sh\necho "$*" >> "%s"\n' % self.record)
        os.chmod(script, 0o755)
        self.env = {"PATH": fakebin + os.pathsep + os.environ.get("PATH", "")}

    def test_install_enable(self):
        log, capture = capture_logger("syncsave-test-fake-systemctl")
        outcome = setup.ensure_daemon(self.t.home, self.t.plugin, self.env, log=log)
        self.assertEqual(outcome, setup.INSTALLED)
        with open(self.record) as f:
            self.assertEqual(f.read().splitlines(), ["--user daemon-reload", "--user enable --now syncsave.service"])
        self.assertTrue(os.path.exists(os.path.join(self.t.home, ".local", "bin", "syncsave")))
        for line in capture.lines:
            self.assertNotIn(self.t.root, line)


if __name__ == "__main__":
    unittest.main()
