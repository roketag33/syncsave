"""Installs and starts the Daemon as a systemd user service (E05-REQ-04/05).

The plugin ships the Daemon (bin/syncsave) and its unit (bin/syncsave.service).
At load, ensure_daemon:

(a) does nothing when a Daemon already answers its local API;
(b) does nothing when the lock of a Daemon is held (it is starting, or runs
    without its local API yet);
(c) only starts the unit when one is already installed (for example by the
    desktop Linux package): nothing is overwritten;
(d) else copies the binary to ~/.local/bin (unless a binary is already
    there: it is kept) and the unit to the systemd user folder, then reloads
    systemd and enables the unit.

Story 5.4: before that, when the Daemon in ~/.local/bin is older than the one
of the plugin (the player installed a newer plugin over the old one), it is
replaced: stop, one atomic rename, start; the old binary comes back when the
new one does not start. A newer Daemon, one of the same version, one whose
version cannot be read, a link, and the Daemon of the desktop application are
never replaced. Nothing is replaced while a game runs or a save is written:
the outcome is then "postponed" and the caller tries again later.

Logs name files only, never a home-based path nor the token (E05-REQ-24
also forbids touching any Steam file: nothing here reads or writes one).
"""

import filecmp
import json
import logging
import os
import re
import shutil
import subprocess
import threading
import time

from . import localapi

try:  # Linux only; the tests run some parts on other systems.
    import fcntl
except ImportError:  # pragma: no cover - not on Linux
    fcntl = None

UNIT = "syncsave.service"
BINARY = "syncsave"
SYSTEMCTL_TIMEOUT = 30

RUNNING = "running"
LOCKED = "locked"
STARTED = "started"
INSTALLED = "installed"
FAILED = "failed"
# Story 5.4.
UPGRADED = "upgraded"
ROLLED_BACK = "rolled_back"
POSTPONED = "postponed"

VERSION_TIMEOUT = 10
# How long a new Daemon has to answer its local API, and how long it must
# still answer after that. It serves it before anything long.
START_WAIT = 45.0
SETTLE_WAIT = 3.0
POLL_EVERY = 1.0

# One change of the Daemon at a time: the setup at load, or an update asked
# from the panel (update.py).
LOCK = threading.Lock()

_logger = logging.getLogger("syncsave_decky")


def unit_dir(home, env):
    """${XDG_CONFIG_HOME:-<home>/.config}/systemd/user."""
    xdg = env.get("XDG_CONFIG_HOME", "")
    base = xdg if xdg and os.path.isabs(xdg) else os.path.join(home, ".config")
    return os.path.join(base, "systemd", "user")


def lock_held(path):
    """True when another process holds an exclusive flock on path. Never
    creates the file; a missing file or a system without flock is not held."""
    if fcntl is None:
        return False
    try:
        fd = os.open(path, os.O_RDONLY)
    except OSError:
        return False
    try:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return True
        except OSError:
            return False
        fcntl.flock(fd, fcntl.LOCK_UN)
        return False
    finally:
        os.close(fd)


def _install_file(src, dst, mode):
    """Copies src to dst atomically: a temporary file beside dst, then rename."""
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    tmp = "%s.tmp-%d" % (dst, os.getpid())
    try:
        shutil.copyfile(src, tmp)
        os.chmod(tmp, mode)
        os.replace(tmp, dst)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def systemctl_env(env):
    """The environment of systemctl --user: Decky runs plugins without a full
    session environment, so XDG_RUNTIME_DIR defaults to /run/user/<uid>."""
    out = dict(env)
    if not out.get("XDG_RUNTIME_DIR"):
        getuid = getattr(os, "getuid", None)
        if getuid is not None:
            out["XDG_RUNTIME_DIR"] = "/run/user/%d" % getuid()
    return out


def _systemctl(run, env, log, *args, expected=False):
    # expected: a refusal is an answer, not a failure to log.
    cmd = ["systemctl", "--user", *args]
    label = " ".join(cmd)
    try:
        done = run(
            cmd,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=SYSTEMCTL_TIMEOUT,
            check=False,
        )
    except Exception as err:  # noqa: BLE001 - missing systemctl, timeout
        log.warning("%s could not run (%s)", label, type(err).__name__)
        return False
    code = getattr(done, "returncode", 1)
    if code != 0 and not expected:
        log.warning("%s failed (exit %s)", label, code)
    return code == 0


def binary_path(home):
    """The Daemon the unit starts."""
    return os.path.join(home, ".local", "bin", BINARY)


def previous_path(home):
    """The binary set aside while a new one proves that it starts."""
    return binary_path(home) + ".previous"


_VERSION = re.compile(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?", re.ASCII)


def parse_version(text):
    """X.Y.Z as a tuple that orders versions (a pre-release comes before its
    release), None for anything else."""
    match = _VERSION.fullmatch(text) if isinstance(text, str) else None
    if match is None:
        return None
    return (int(match[1]), int(match[2]), int(match[3]), 0 if match[4] else 1)


def plugin_version(plugin_dir):
    """The version of the plugin, which is the one of the Daemon it ships
    (packaging/version.mjs, packaging/check-daemon.sh); "" when unreadable."""
    try:
        with open(os.path.join(plugin_dir, "package.json"), "r", encoding="utf-8") as f:
            version = json.load(f).get("version")
    except (OSError, ValueError, AttributeError):
        return ""
    return version if parse_version(version) else ""


def binary_version(path):
    """What `syncsave version` says ("syncsave/0.2.0 (linux/amd64)"), "" when
    the file does not run or says something else."""
    try:
        done = subprocess.run(
            [path, "version"],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            timeout=VERSION_TIMEOUT,
            check=False,
        )
    except Exception:  # noqa: BLE001 - does not run on this system, timeout
        return ""
    if done.returncode != 0:
        return ""
    first = done.stdout.decode("utf-8", "replace").split(" ", 1)[0].strip()
    name, _, version = first.partition("/")
    return version if name == BINARY and parse_version(version) else ""


def game_running(proc="/proc"):
    """True while Steam runs a game or a shortcut.

    [HYPOTHÈSE : Steam starts each of them under a process whose arguments
    hold "SteamLaunch" (reaper SteamLaunch AppId=… -- …); to be checked on a
    real Steam Deck. The Daemon checks the emulators itself before it installs.]
    """
    try:
        pids = [name for name in os.listdir(proc) if name.isdigit()]
    except OSError:
        return False
    for pid in pids:
        try:
            with open(os.path.join(proc, pid, "cmdline"), "rb") as f:
                if b"SteamLaunch" in f.read().split(b"\0"):
                    return True
        except OSError:
            continue
    return False


def _refused_file(home, env):
    # Beside the state folder of the Daemon, never in it.
    return localapi.state_dir(home, env) + "-decky-refused"


def _refused_version(home, env):
    try:
        with open(_refused_file(home, env), "r", encoding="utf-8") as f:
            return f.read(64).strip()
    except OSError:
        return ""


def _refuse(home, env, version, log):
    """Remembers a version that did not start, so that the next loads do not
    stop a Daemon that works to try it again."""
    if not version:
        return
    try:
        path = _refused_file(home, env)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(version + "\n")
    except OSError:
        log.warning("the refused version could not be recorded")


def _unlink(path):
    try:
        os.unlink(path)
    except OSError:
        pass


def set_aside(home):
    """Keeps the binary in place under a second name; False when there is no
    regular file to keep. The binary itself never moves."""
    binary, previous = binary_path(home), previous_path(home)
    if os.path.islink(binary) or not os.path.isfile(binary):
        return False
    _unlink(previous)
    try:
        os.link(binary, previous)
    except OSError:
        shutil.copy2(binary, previous)
    return True


def replaced(home):
    """True when the binary in place is no longer the one set aside."""
    binary, previous = binary_path(home), previous_path(home)
    try:
        if os.path.samefile(binary, previous):
            return False
        return not filecmp.cmp(binary, previous, shallow=False)
    except OSError:
        return os.path.isfile(previous)


def forget_previous(home):
    _unlink(previous_path(home))


def starts(home, env, sleep=time.sleep, now=time.monotonic, limit=START_WAIT, ready=None):
    """Waits until the Daemon answers, and still answers a moment later: one
    that stops at once is not started."""
    ready = ready or (lambda: localapi.answers(home, env))
    deadline = now() + limit
    while True:
        if ready():
            sleep(SETTLE_WAIT)
            if ready():
                return True
        if now() >= deadline:
            return False
        sleep(POLL_EVERY)


def roll_back(home, env, run, log, version=""):
    """Puts the binary set aside back in place and starts it."""
    sysenv = systemctl_env(env)
    _refuse(home, env, version, log)
    _systemctl(run, sysenv, log, "stop", UNIT)
    try:
        os.replace(previous_path(home), binary_path(home))
    except OSError:
        log.error("the previous %s could not be put back", BINARY)
    _systemctl(run, sysenv, log, "start", UNIT)
    log.error("the new %s did not start: the previous one is back", BINARY)


def _unit_starts_our_binary(unit):
    try:
        with open(unit, "r", encoding="utf-8") as f:
            lines = f.read().splitlines()
    except (OSError, UnicodeDecodeError):
        return False
    return any(line.startswith("ExecStart=%h/.local/bin/" + BINARY) for line in lines)


def _replace_older(home, plugin_dir, env, run, log, version_of, busy):
    """Replaces an older Daemon by the one of the plugin. Returns UPGRADED once
    the new binary is in place (not started yet), POSTPONED, ROLLED_BACK when
    the new one does not even run, or "" when there is nothing to do."""
    binary = binary_path(home)
    source = os.path.join(plugin_dir, "bin", BINARY)
    if os.path.islink(binary) or not os.path.isfile(binary) or not os.path.isfile(source):
        return ""
    version = plugin_version(plugin_dir)
    if not version or version == _refused_version(home, env):
        return ""
    installed = parse_version(version_of(binary))
    if installed is None or parse_version(version) <= installed:
        return ""
    unit = os.path.join(unit_dir(home, env), UNIT)
    if os.path.lexists(unit) and not _unit_starts_our_binary(unit):
        log.info("%s starts another Daemon: kept as it is", UNIT)
        return ""
    sysenv = systemctl_env(env)
    answering = localapi.answers(home, env)
    running = answering or lock_held(os.path.join(localapi.state_dir(home, env), localapi.LOCK_FILE))
    if running and not _systemctl(run, sysenv, log, "is-active", "--quiet", UNIT, expected=True):
        log.info("the running Daemon is not the one of %s: kept as it is", UNIT)
        return ""
    # A status takes the lock of the operations: no answer means that a save
    # may be on its way.
    if busy() or (running and localapi.status(home, env, localapi.SYNC_STATUS_TIMEOUT).get("code") == localapi.UNREACHABLE):
        log.info("a newer %s waits for the end of the game or of the synchronisation", BINARY)
        return POSTPONED

    staged = "%s.new-%d" % (binary, os.getpid())
    try:
        _install_file(source, staged, 0o755)
        if version_of(staged) != version:
            log.error("the %s of the plugin does not run: the installed one is kept", BINARY)
            _refuse(home, env, version, log)
            return ROLLED_BACK
        if running and not _systemctl(run, sysenv, log, "stop", UNIT):
            return ""
        set_aside(home)
        os.replace(staged, binary)
    except OSError:
        log.error("could not replace %s: the installed one is kept", BINARY)
        return ""
    finally:
        _unlink(staged)
    log.info("replaced %s by version %s", BINARY, version)
    return UPGRADED


def ensure_daemon(
    home,
    plugin_dir,
    env=None,
    run=subprocess.run,
    log=None,
    version_of=binary_version,
    busy=game_running,
    sleep=time.sleep,
    now=time.monotonic,
):
    """Makes sure a Daemon runs; returns running, locked, started, installed
    or failed, and since story 5.4 upgraded, rolled_back or postponed. Never
    raises."""
    log = log or _logger
    env = dict(os.environ if env is None else env)
    try:
        with LOCK:
            change = _replace_older(home, plugin_dir, env, run, log, version_of, busy)
            outcome = _ensure(home, plugin_dir, env, run, log)
            # Also a binary set aside by a change the power cut before its end.
            if replaced(home):
                if not starts(home, env, sleep, now):
                    roll_back(home, env, run, log, version_of(binary_path(home)) or plugin_version(plugin_dir))
                    return ROLLED_BACK
            forget_previous(home)
            return change or outcome
    except Exception as err:  # noqa: BLE001 - the plugin must load anyway
        log.error("setting up the Daemon failed (%s)", type(err).__name__)
        return FAILED


def _ensure(home, plugin_dir, env, run, log):
    if localapi.answers(home, env):
        log.info("the Daemon already answers")
        return RUNNING
    if lock_held(os.path.join(localapi.state_dir(home, env), localapi.LOCK_FILE)):
        log.info("%s is held: the Daemon is running", localapi.LOCK_FILE)
        return LOCKED

    units = unit_dir(home, env)
    unit = os.path.join(units, UNIT)
    sysenv = systemctl_env(env)
    # lexists: a unit installed as a link (even a dangling one) is the
    # player's, never replaced.
    if os.path.lexists(unit):
        log.info("%s already installed: starting it", UNIT)
        return STARTED if _systemctl(run, sysenv, log, "start", UNIT) else FAILED

    src_bin = os.path.join(plugin_dir, "bin", BINARY)
    src_unit = os.path.join(plugin_dir, "bin", UNIT)
    if not os.path.isfile(src_bin) or not os.path.isfile(src_unit):
        log.error("%s or %s is missing from the plugin", BINARY, UNIT)
        return FAILED
    dst_bin = os.path.join(home, ".local", "bin", BINARY)
    if os.path.lexists(dst_bin):
        # Followup review: a Daemon already at that place (installed by the
        # Linux package, by hand, or updated by AD-24 since) is kept: the
        # plugin never downgrades nor replaces it, it only adds the unit.
        # [HYPOTHÈSE : a binary without its unit is a Daemon to start, not a
        # leftover to replace.]
        log.info("%s already installed: kept as it is", BINARY)
    else:
        try:
            _install_file(src_bin, dst_bin, 0o755)
        except OSError:
            # The error text could hold a path: only the file name is logged.
            log.error("could not install %s", BINARY)
            return FAILED
    try:
        _install_file(src_unit, unit, 0o644)
    except OSError:
        log.error("could not install %s", UNIT)
        return FAILED
    log.info("installed %s and %s", BINARY, UNIT)
    if not _systemctl(run, sysenv, log, "daemon-reload"):
        return FAILED
    if not _systemctl(run, sysenv, log, "enable", "--now", UNIT):
        return FAILED
    return INSTALLED
