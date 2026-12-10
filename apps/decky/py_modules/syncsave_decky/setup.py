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

Logs name files only, never a home-based path nor the token (E05-REQ-24
also forbids touching any Steam file: nothing here reads or writes one).
"""

import logging
import os
import shutil
import subprocess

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


def _systemctl(run, env, log, *args):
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
    if code != 0:
        log.warning("%s failed (exit %s)", label, code)
        return False
    return True


def ensure_daemon(home, plugin_dir, env=None, run=subprocess.run, log=None):
    """Makes sure a Daemon runs; returns running, locked, started, installed
    or failed. Never raises."""
    log = log or _logger
    env = dict(os.environ if env is None else env)
    try:
        return _ensure(home, plugin_dir, env, run, log)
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
