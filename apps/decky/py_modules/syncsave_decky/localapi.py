"""Client of the local API of the Daemon (contracts/localapi/localapi-v1.yaml).

The Daemon writes the address and the token of its local API in its state
folder each time it starts; they are read again at each call. Every call
returns {"ok": True, "result": ...} or {"ok": False, "code": ...}, code being
"unreachable" (no address or token, connection refused, timeout, unreadable
answer) or the problem code of the Daemon. Nothing here raises.
"""

import json
import os
import time
import urllib.error
import urllib.parse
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

PREPARE_EXPIRED = "gate_expired"


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """Never follows a redirect: urllib would resend the Authorization
    header, and so the token, to wherever the answer points."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):  # noqa: ARG002 - signature of urllib
        return None


# The local API is on the loopback: never through a proxy of the environment,
# never redirected elsewhere.
_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}), _NoRedirect())

_LOOPBACK_HOSTS = ("127.0.0.1", "[::1]", "localhost")


def loopback_addr(addr):
    """addr when it is host:port on the loopback (127.0.0.1, [::1] or
    localhost, port 1 to 65535), else None: the token is never sent to
    another host, whatever the address file says."""
    host, sep, port = addr.rpartition(":")
    if not sep or host not in _LOOPBACK_HOSTS or not port.isdigit() or not port.isascii():
        return None
    if not 0 < int(port) < 65536:
        return None
    return addr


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
    """(address, token) of the running Daemon, or None when either is missing
    or the address is not on the loopback."""
    folder = state_dir(home, env)
    addr = loopback_addr(_read(os.path.join(folder, ADDR_FILE)))
    token = _read(os.path.join(folder, TOKEN_FILE))
    if not addr or not token or any(c in token for c in "\r\n"):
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


def prepare(home, adapter, timeout=None, env=None, deadline_ms=None, now=time.time):
    """POST /v1/prepare before the game starts, closed after timeout seconds
    (the time left before the gate lets the game start).

    deadline_ms is that same moment on the system clock, in milliseconds
    since the epoch, as the frontend computed it: it only shortens the
    timeout, so that a call that waited before reaching this backend opens
    no request the Daemon could still serve once the game started (INV-3).
    With less than PREPARE_MIN_TIMEOUT left, nothing is sent and the answer
    is {"ok": False, "code": "gate_expired"}."""
    left = prepare_timeout(timeout)
    if isinstance(deadline_ms, (int, float)) and not isinstance(deadline_ms, bool) and deadline_ms == deadline_ms:
        left = min(left, deadline_ms / 1000.0 - now())
        if left < PREPARE_MIN_TIMEOUT:
            return {"ok": False, "code": PREPARE_EXPIRED}
    return request(home, "POST", "/v1/prepare", {"adapter": adapter}, left, env)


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


# Story 5.2: the panel, the conflict modal, the history and the pairing.
# Every operation below relays one operation of the local API; the Daemon
# archives before it writes (INV-7), the plugin writes nothing itself.

# Reads (status, conflicts, history) answer within 5 s; a choice and a
# restoration synchronise and may download a save; the account and the
# pairing ask the Service.
READ_TIMEOUT = 5.0
WRITE_TIMEOUT = 120.0
ACCOUNT_TIMEOUT = 30.0

INVALID_REQUEST = "invalid_request"
DEVICE_TYPE = "steam_deck"


def _texts(*values):
    """True when every value is a non-empty string."""
    return all(isinstance(v, str) and v != "" for v in values)


def _invalid():
    return {"ok": False, "code": INVALID_REQUEST}


def panel_status(home, env=None):
    """GET /v1/status for the panel."""
    return status(home, env, READ_TIMEOUT)


def conflicts(home, env=None):
    """GET /v1/conflicts: the open Conflicts in the order of the Service."""
    return request(home, "GET", "/v1/conflicts", None, READ_TIMEOUT, env)


def resolve(home, version, env=None):
    """POST /v1/resolutions: the explicit choice of the player (INV-5)."""
    if not _texts(version):
        return _invalid()
    return request(home, "POST", "/v1/resolutions", {"version": version}, WRITE_TIMEOUT, env)


def later(home, ref, env=None):
    """POST /v1/postponements for one Conflict. An empty ref would postpone
    every Conflict: the plugin never sends it (no grouped action)."""
    if not _texts(ref):
        return _invalid()
    return request(home, "POST", "/v1/postponements", {"ref": ref}, READ_TIMEOUT, env)


def history(home, adapter, title_id, env=None):
    """GET /v1/history?adapter=&title_id=, newest reception first."""
    if not _texts(adapter, title_id):
        return _invalid()
    query = urllib.parse.urlencode({"adapter": adapter, "title_id": title_id})
    return request(home, "GET", "/v1/history?" + query, None, READ_TIMEOUT, env)


def restore(home, adapter, title_id, version, env=None):
    """POST /v1/restorations: an older Version becomes the Head again."""
    if not _texts(adapter, title_id, version):
        return _invalid()
    body = {"adapter": adapter, "title_id": title_id, "version": version}
    return request(home, "POST", "/v1/restorations", body, WRITE_TIMEOUT, env)


def create_account(home, env=None):
    """POST /v1/account: a new account with the Deck as its first Device,
    without any input (INV-20)."""
    return request(home, "POST", "/v1/account", {"device_type": DEVICE_TYPE}, ACCOUNT_TIMEOUT, env)


def start_join(home, env=None):
    """POST /v1/join: asks for a pairing code to show."""
    return request(home, "POST", "/v1/join", {"device_type": DEVICE_TYPE}, ACCOUNT_TIMEOUT, env)


def join_status(home, env=None):
    """GET /v1/join: asks the Service once whether the code was approved."""
    return request(home, "GET", "/v1/join", None, ACCOUNT_TIMEOUT, env)


def cancel_join(home, env=None):
    """DELETE /v1/join: forgets the pairing in progress."""
    return request(home, "DELETE", "/v1/join", None, READ_TIMEOUT, env)


def pair(home, code, env=None):
    """POST /v1/approvals: approves the code another Device shows, sent as
    typed (the Daemon ignores spaces, dashes and case)."""
    if not _texts(code):
        return _invalid()
    return request(home, "POST", "/v1/approvals", {"pairing_code": code}, ACCOUNT_TIMEOUT, env)


def mark_first_launch(home, env=None):
    """POST /v1/setup/launch: the start of the measure of the first
    synchronisation (OKR-5); the Daemon records it once."""
    return request(home, "POST", "/v1/setup/launch", None, READ_TIMEOUT, env)


# Story 5.3: the licence screen. The purchase link and the access link to
# the account space carry a single-use reference: they go to the frontend in
# the answer only, never in a log line of this backend nor in an error.

LINK_REQUEST_TIMEOUT = 30.0
RECOVER_TIMEOUT = SYNC_TIMEOUT


def _link(answer):
    """The answer of a link operation, reduced to {url, expires_at}; an
    answer without a string url is unreachable."""
    if not answer.get("ok"):
        return answer
    result = answer.get("result")
    if not isinstance(result, dict) or not _texts(result.get("url")):
        return {"ok": False, "code": UNREACHABLE}
    expires = result.get("expires_at")
    return {"ok": True, "result": {"url": result["url"], "expires_at": expires if isinstance(expires, str) else None}}


def purchase_link(home, env=None):
    """POST /v1/purchases: the address of the purchase page on the Service.
    No payment happens in the plugin (E05-REQ-65)."""
    return _link(request(home, "POST", "/v1/purchases", None, LINK_REQUEST_TIMEOUT, env))


def account_link(home, env=None):
    """POST /v1/account/link: the single-use access link to the web account
    space."""
    return _link(request(home, "POST", "/v1/account/link", None, LINK_REQUEST_TIMEOUT, env))


def recover(home, env=None):
    """POST /v1/sync to get the saves of the account on the Deck while the
    licence suspends the upload (E05-REQ-66, INV-15). The Daemon archives
    before it writes and never writes over a version of this device not sent
    yet (INV-3, INV-7).

    Returns {"ok": True, "result": {"written", "kept", "conflict", "failed",
    "waiting", "missed"}}: the items written in a save folder, the items
    whose local version stays (local_changes or upload_pending), those in
    conflict, those failed, those whose emulator is open (nothing written,
    the Daemon writes at its closing) and those still behind or unverified
    without a write (followup review 2026-12-11: never "already the latest"
    for a save that was not written).
    """
    answer = request(home, "POST", "/v1/sync", None, RECOVER_TIMEOUT, env)
    if not answer.get("ok"):
        return answer
    items = []
    result = answer.get("result")
    if isinstance(result, dict) and isinstance(result.get("items"), list):
        items = [i for i in result["items"] if isinstance(i, dict)]
    counts = {"written": 0, "kept": 0, "conflict": 0, "failed": 0, "waiting": 0, "missed": 0}
    for item in items:
        state = item.get("state")
        if item.get("written") is True:
            counts["written"] += 1
        elif state == "failed":
            counts["failed"] += 1
        elif state == "conflict":
            counts["conflict"] += 1
        elif item.get("cause") == "emulator_running":
            counts["waiting"] += 1
        elif state in ("local_changes", "upload_pending"):
            counts["kept"] += 1
        elif item.get("cause") == "save_removed":
            continue  # deleted from this Deck by the player: nothing was missed
        elif state in ("behind", "unverified"):
            counts["missed"] += 1
    return {"ok": True, "result": counts}
