"""Client of the local API of the Daemon (contracts/localapi/localapi-v1.yaml).

The Daemon writes the address and the token of its local API in its state
folder each time it starts; they are read again at each call. Every call
returns {"ok": True, "result": ...} or {"ok": False, "code": ...}, code being
"unreachable" (no address or token, connection refused, timeout, unreadable
answer) or the problem code of the Daemon. Nothing here raises.
"""

import json
import os
import urllib.error
import urllib.request

UNREACHABLE = "unreachable"

ADDR_FILE = "localapi.addr"
TOKEN_FILE = "localapi.token"
LOCK_FILE = "syncsave.lock"

# Timeouts in seconds. prepare stays under the 10 s cap of the gate; finish
# and sync may upload saves.
LINK_TIMEOUT = 3.0
# The frontend gives prepare the time left before the cap (10 s from the
# launch signal, less 0.5 s); this is only the bound of a missing or odd value.
PREPARE_TIMEOUT = 9.5
PREPARE_MIN_TIMEOUT = 0.2
FINISH_TIMEOUT = 300.0
SYNC_TIMEOUT = 300.0
STATUS_TIMEOUT = 2.0
# The status read before a catch-up waits longer: at a wake-up the Daemon
# may hold its lock for its own catch-up.
SYNC_STATUS_TIMEOUT = 10.0

# The local API is on the loopback: never through a proxy of the environment.
_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def state_dir(home, env=None):
    """The state folder of the Daemon: $XDG_STATE_HOME/syncsave when that is
    an absolute path, else <home>/.local/state/syncsave."""
    env = os.environ if env is None else env
    xdg = env.get("XDG_STATE_HOME", "")
    if xdg and os.path.isabs(xdg):
        return os.path.join(xdg, "syncsave")
    return os.path.join(home, ".local", "state", "syncsave")


def _read(path):
    try:
        with open(path, "r", encoding="utf-8") as f:
            return f.read().strip()
    except OSError:
        return ""


def endpoint(home, env=None):
    """(address, token) of the running Daemon, or None when either is missing."""
    folder = state_dir(home, env)
    addr = _read(os.path.join(folder, ADDR_FILE))
    token = _read(os.path.join(folder, TOKEN_FILE))
    if not addr or not token:
        return None
    return addr, token


def _problem_code(body):
    try:
        problem = json.loads(body.decode("utf-8"))
    except (ValueError, UnicodeDecodeError):
        return None
    if isinstance(problem, dict):
        code = problem.get("code")
        if isinstance(code, str) and code:
            return code
    return None


def request(home, method, path, body=None, timeout=STATUS_TIMEOUT, env=None):
    """Calls the local API; returns {"ok": True, "result": <JSON>} or
    {"ok": False, "code": <code>}."""
    found = endpoint(home, env)
    if found is None:
        return {"ok": False, "code": UNREACHABLE}
    addr, token = found
    data = None
    headers = {"Authorization": "Bearer " + token, "Accept": "application/json"}
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request("http://" + addr + path, data=data, headers=headers, method=method)
    try:
        with _OPENER.open(req, timeout=timeout) as resp:
            raw = resp.read()
    except urllib.error.HTTPError as err:
        try:
            raw = err.read()
        except Exception:  # noqa: BLE001 - an unreadable problem is unreachable
            raw = b""
        finally:
            err.close()
        code = _problem_code(raw)
        return {"ok": False, "code": code or UNREACHABLE}
    except Exception:  # noqa: BLE001 - refused, timeout, reset, bad address
        return {"ok": False, "code": UNREACHABLE}
    if not raw:
        return {"ok": True, "result": None}
    try:
        return {"ok": True, "result": json.loads(raw.decode("utf-8"))}
    except (ValueError, UnicodeDecodeError):
        return {"ok": False, "code": UNREACHABLE}


def answers(home, env=None):
    """True when a Daemon answers GET /v1/status with any HTTP answer."""
    found = endpoint(home, env)
    if found is None:
        return False
    addr, token = found
    req = urllib.request.Request(
        "http://" + addr + "/v1/status", headers={"Authorization": "Bearer " + token}, method="GET"
    )
    try:
        with _OPENER.open(req, timeout=STATUS_TIMEOUT):
            return True
    except urllib.error.HTTPError as err:
        err.close()
        return True
    except Exception:  # noqa: BLE001 - nobody answers
        return False


def link_shortcut(home, game_id, env=None):
    """POST /v1/shortcuts/resolve: is this Steam shortcut a game of SyncSave?"""
    return request(home, "POST", "/v1/shortcuts/resolve", {"game_id": str(game_id)}, LINK_TIMEOUT, env)


def prepare_timeout(timeout):
    """The timeout of a prepare request: the time left the frontend gave,
    within [PREPARE_MIN_TIMEOUT, PREPARE_TIMEOUT]; PREPARE_TIMEOUT when absent
    or not a number."""
    try:
        value = float(timeout)
    except (TypeError, ValueError):
        return PREPARE_TIMEOUT
    if value != value:  # NaN
        return PREPARE_TIMEOUT
    return min(max(value, PREPARE_MIN_TIMEOUT), PREPARE_TIMEOUT)


def prepare(home, adapter, timeout=None, env=None):
    """POST /v1/prepare before the game starts, closed after timeout seconds
    (the time left before the gate lets the game start)."""
    return request(home, "POST", "/v1/prepare", {"adapter": adapter}, prepare_timeout(timeout), env)


def finish(home, adapter, env=None):
    """POST /v1/finish after the game stops."""
    return request(home, "POST", "/v1/finish", {"adapter": adapter}, FINISH_TIMEOUT, env)


def status(home, env=None, timeout=STATUS_TIMEOUT):
    """GET /v1/status."""
    return request(home, "GET", "/v1/status", None, timeout, env)


def _queue_length(answer):
    if not answer.get("ok") or not isinstance(answer.get("result"), dict):
        return None
    value = answer["result"].get("queue_length")
    return value if isinstance(value, int) and value >= 0 else None


def sync(home, env=None):
    """POST /v1/sync, counted for the catch-up toast.

    Returns {"ok": True, "result": {"sent", "failed", "pending"}}.
    [ASSUMPTION: SyncResult does not say how many queued versions left, so
    "sent" is the larger of two counts: queue_length of GET /v1/status before
    the sync minus queue_length after it (never below 0), and the items of
    the sync answer it sent (action upload, state up_to_date). "failed" and
    "pending" count the items in state failed and upload_pending.]
    """
    before = _queue_length(status(home, env, SYNC_STATUS_TIMEOUT))
    answer = request(home, "POST", "/v1/sync", None, SYNC_TIMEOUT, env)
    if not answer.get("ok"):
        return answer
    after = _queue_length(status(home, env))
    by_queue = 0
    if before is not None and after is not None:
        by_queue = max(before - after, 0)
    items = []
    result = answer.get("result")
    if isinstance(result, dict) and isinstance(result.get("items"), list):
        items = [i for i in result["items"] if isinstance(i, dict)]
    by_items = sum(1 for i in items if i.get("action") == "upload" and i.get("state") == "up_to_date")
    sent = max(by_queue, by_items)
    failed = sum(1 for i in items if i.get("state") == "failed")
    pending = sum(1 for i in items if i.get("state") == "upload_pending")
    return {"ok": True, "result": {"sent": sent, "failed": failed, "pending": pending}}
