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

from syncsave_decky import localapi, setup  # noqa: E402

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


class Plugin:
    async def _main(self):
        home, plugin_dir, log = _home(), _plugin_dir(), _logger()

        def run():
            try:
                outcome = setup.ensure_daemon(home, plugin_dir, os.environ, log=log)
                log.info("Daemon setup: %s", outcome)
            except Exception as err:  # noqa: BLE001 - the plugin loads anyway
                log.error("Daemon setup failed (%s)", type(err).__name__)

        try:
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
