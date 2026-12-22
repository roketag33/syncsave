"""The update asked from the panel (story 5.4).

The Daemon does the work: it reads the signed manifest of the Service,
verifies it, downloads and installs its own new version (AD-24). This module
relays the two operations of the local API, refuses to start while a game
runs, then watches that the new Daemon starts, and puts the previous one back
when it does not. The plugin itself is updated by Decky only.
"""

import os
import subprocess
import time

from . import localapi, setup

CHECK_TIMEOUT = 30.0
# The Daemon gives a download 30 minutes, then installs.
APPLY_TIMEOUT = 35 * 60.0

IN_PROGRESS = "update_in_progress"
UNSUPPORTED = "unsupported"
GAME_RUNNING = "update_game_running"

_FIELDS = ("state", "code", "current_version", "available_version", "kind", "download_url")


def _result(result, **more):
    """The fields the panel reads; what an older or a newer Daemon does not
    say, or says otherwise, is left out."""
    source = result if isinstance(result, dict) else {}
    out = {k: source[k] for k in _FIELDS if isinstance(source.get(k), str) and source[k] != ""}
    out.update({k: v for k, v in more.items() if v})
    return {"ok": True, "result": out}


def _is_missing(answer):
    """A Daemon without the update operations answers not_found."""
    return not answer.get("ok") and answer.get("code") == "not_found"


def check(home, plugin_dir, env=None, setup_outcome=""):
    """POST /v1/update/check: is a newer version published? Installs nothing.
    Adds the version of the plugin, for the panel to compare, and whether the
    Daemon of the plugin had to be taken back at load."""
    if setup.LOCK.locked():
        return {"ok": False, "code": IN_PROGRESS}
    more = {
        "plugin_version": setup.plugin_version(plugin_dir),
        "setup": setup_outcome if setup_outcome == setup.ROLLED_BACK else "",
    }
    answer = localapi.request(home, "POST", "/v1/update/check", None, CHECK_TIMEOUT, env)
    if _is_missing(answer):
        return _result({}, state=UNSUPPORTED, **more)
    if not answer.get("ok"):
        return answer
    return _result(answer.get("result"), **more)


def apply(
    home,
    env=None,
    log=None,
    run=subprocess.run,
    busy=setup.game_running,
    sleep=time.sleep,
    now=time.monotonic,
):
    """POST /v1/update/apply, once the player asked for it. Answers when the
    new Daemon runs ("installed"), when the previous one is back
    ("rolled_back"), or with the refusal of the Daemon."""
    if not setup.LOCK.acquire(blocking=False):
        return {"ok": False, "code": IN_PROGRESS}
    try:
        return _apply(home, env, log or setup._logger, run, busy, sleep, now)
    finally:
        setup.LOCK.release()


def _apply(home, env, log, run, busy, sleep, now):
    if busy():
        return _result({}, state=setup.POSTPONED, code=GAME_RUNNING)
    env = dict(os.environ if env is None else env)
    try:
        setup.set_aside(home)
    except OSError:
        # No copy, no way back: nothing is installed.
        log.error("the installed Daemon could not be set aside")
        setup.forget_previous(home)
        return _result({}, state="refused", code="update_install_failed")

    answer = localapi.request(home, "POST", "/v1/update/apply", None, APPLY_TIMEOUT, env)
    result = answer.get("result") if isinstance(answer.get("result"), dict) else {}
    swapped = setup.replaced(home)
    if not (answer.get("ok") and result.get("state") == "installed") and not swapped:
        setup.forget_previous(home)
        if _is_missing(answer):
            return _result({}, state=UNSUPPORTED)
        return _result(result) if answer.get("ok") else answer

    # Installed; or the answer was lost while the Daemon stopped to restart.
    version = result.get("available_version") or setup.binary_version(setup.binary_path(home))

    def ready():
        status = localapi.status(home, env)
        return status["ok"] and isinstance(status["result"], dict) and status["result"].get("daemon_version") == version

    if setup.starts(home, env, sleep, now, ready=ready):
        setup.forget_previous(home)
        log.info("the Daemon runs version %s", version)
        return _result(result, state="installed", current_version=version, available_version=version, restarted=True)
    if not swapped:
        # The application of the desktop holds this Daemon and restarts itself.
        setup.forget_previous(home)
        return _result(result, state="installed", available_version=version)
    setup.roll_back(home, env, run, log, version)
    return _result(result, state=setup.ROLLED_BACK)
