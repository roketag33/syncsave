"""Backend helpers of the SyncSave Decky plugin (standard library only).

localapi talks to the local API of the Daemon; setup installs and starts the
Daemon as a systemd user service. Neither ever touches a save: only the
Daemon knows where saves live (E05-REQ-06).
"""
