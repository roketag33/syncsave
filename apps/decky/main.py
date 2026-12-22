"""Python backend of the SyncSave Decky plugin.

It runs as the user (no "root" flag), makes sure the Daemon runs as a systemd
user service, and relays the calls of the frontend to the local API of the
Daemon. Every callable returns {"ok": True, "result": ...} or
{"ok": False, "code": ...} and never raises to the frontend.
"""

import asyncio
import logging
import os
import sys

_HERE = os.path.dirname(os.path.abspath(__file__))
_MODULES = os.path.join(_HERE, "py_modules")
if _MODULES not in sys.path:
    sys.path.insert(0, _MODULES)

from syncsave_decky import localapi, setup, update  # noqa: E402

try:  # Only inside Decky Loader; the tests import this module without it.
    import decky  # type: ignore[import-not-found]
except ImportError:  # pragma: no cover - outside Decky
    decky = None


def _logger():
    if decky is not None and getattr(decky, "logger", None) is not None:
        return decky.logger
    return logging.getLogger("syncsave_decky")


def _home():
    if decky is not None and getattr(decky, "DECKY_USER_HOME", None):
        return decky.DECKY_USER_HOME
    return os.path.expanduser("~")


def _plugin_dir():
    if decky is not None and getattr(decky, "DECKY_PLUGIN_DIR", None):
        return decky.DECKY_PLUGIN_DIR
    return _HERE


async def _in_thread(fn, *args):
    """Runs a blocking call off the event loop of Decky; never raises."""
    try:
        return await asyncio.get_running_loop().run_in_executor(None, fn, *args)
    except Exception as err:  # noqa: BLE001 - nothing reaches the frontend
        _logger().error("backend call failed (%s)", type(err).__name__)
        return {"ok": False, "code": localapi.UNREACHABLE}


# How long a Daemon to replace waits before the next look: a game runs, or a
# save is on its way.
RETRY_SECONDS = 60


class Plugin:
    # The last outcome of setup.ensure_daemon, told to the panel.
    setup_outcome = ""

    async def _main(self):
        home, plugin_dir, log = _home(), _plugin_dir(), _logger()

        def run():
            try:
                outcome = setup.ensure_daemon(home, plugin_dir, os.environ, log=log)
                log.info("Daemon setup: %s", outcome)
                self.setup_outcome = outcome
            except Exception as err:  # noqa: BLE001 - the plugin loads anyway
                log.error("Daemon setup failed (%s)", type(err).__name__)

        try:
            await asyncio.get_running_loop().run_in_executor(None, run)
            while self.setup_outcome == setup.POSTPONED:
                await asyncio.sleep(RETRY_SECONDS)
                await asyncio.get_running_loop().run_in_executor(None, run)
        except Exception as err:  # noqa: BLE001
            log.error("Daemon setup failed (%s)", type(err).__name__)

    async def _unload(self):
        _logger().info("SyncSave plugin unloaded")

    async def link_shortcut(self, game_id: str):
        return await _in_thread(localapi.link_shortcut, _home(), str(game_id))

    async def prepare(self, adapter: str, timeout: float = localapi.PREPARE_TIMEOUT, deadline_ms=None):
        # timeout: the seconds left before the gate lets the game start;
        # deadline_ms: the same moment on the system clock (ms since the
        # epoch), so that a call that waited in Decky opens no late request.
        return await _in_thread(localapi.prepare, _home(), str(adapter), timeout, None, deadline_ms)

    async def finish(self, adapter: str):
        return await _in_thread(localapi.finish, _home(), str(adapter))

    async def sync(self):
        return await _in_thread(localapi.sync, _home())

    # Story 5.2. The arguments go to localapi as received: it refuses
    # anything but a non-empty string without a request. No answer holds
    # the token of the local API, which stays in this backend.

    async def status(self):
        return await _in_thread(localapi.panel_status, _home())

    async def conflicts(self):
        return await _in_thread(localapi.conflicts, _home())

    async def resolve(self, version=None):
        return await _in_thread(localapi.resolve, _home(), version)

    async def later(self, ref=None):
        return await _in_thread(localapi.later, _home(), ref)

    async def history(self, adapter=None, title_id=None):
        return await _in_thread(localapi.history, _home(), adapter, title_id)

    async def restore(self, adapter=None, title_id=None, version=None):
        return await _in_thread(localapi.restore, _home(), adapter, title_id, version)

    async def create_account(self):
        return await _in_thread(localapi.create_account, _home())

    async def start_join(self):
        return await _in_thread(localapi.start_join, _home())

    async def join_status(self):
        return await _in_thread(localapi.join_status, _home())

    async def cancel_join(self):
        return await _in_thread(localapi.cancel_join, _home())

    async def pair(self, code=None):
        return await _in_thread(localapi.pair, _home(), code)

    async def mark_first_launch(self):
        return await _in_thread(localapi.mark_first_launch, _home())

    # Story 5.3. The links carry a single-use reference: they are returned
    # to the frontend and never logged.

    async def purchase_link(self):
        return await _in_thread(localapi.purchase_link, _home())

    async def account_link(self):
        return await _in_thread(localapi.account_link, _home())

    async def recover(self):
        return await _in_thread(localapi.recover, _home())

    # Story 5.4. The Daemon verifies, downloads and installs; this backend
    # only watches that the new one starts.

    async def update_check(self):
        return await _in_thread(update.check, _home(), _plugin_dir(), None, self.setup_outcome)

    async def update_apply(self):
        answer = await _in_thread(update.apply, _home(), None, _logger())
        if answer.get("ok") and answer["result"].get("state") == "installed":
            # What failed when the plugin was installed is settled.
            self.setup_outcome = ""
        return answer
