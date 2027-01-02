# Settings of dmgbuild for the disk image players open: the application on the
# left, the Applications folder on the right, an arrow between them. No text:
# the image is the same in every language.
import os.path

application = defines["app"]  # noqa: F821
here = defines["here"]  # noqa: F821

files = [(application, "SyncSave.app")]
symlinks = {"Applications": "/Applications"}
icon = os.path.join(here, "..", "..", "apps", "desktop", "src-tauri", "icons", "icon.icns")
background = os.path.join(here, "background.png")
icon_locations = {"SyncSave.app": (160, 190), "Applications": (480, 190)}
window_rect = ((200, 200), (640, 428))
default_view = "icon-view"
show_icon_preview = False
show_status_bar = show_tab_view = show_toolbar = show_pathbar = show_sidebar = False
icon_size = 112
text_size = 13
# zlib: release-files.sh opens it on Linux.
format = "UDZO"
filesystem = "HFS+"
