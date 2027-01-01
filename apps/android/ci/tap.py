"""Presses a button of the running emulator by its text, as a player sees it.

    tap.py TEXT [PACKAGE...]

TEXT is a regular expression for the whole text, whatever its case; with
packages, the button belongs to one of them. Waits up to 90 s for it.
"""

import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

wanted, packages = re.compile(sys.argv[1], re.IGNORECASE), sys.argv[2:]
end = time.monotonic() + 90
seen = []
while time.monotonic() < end:
    subprocess.run(["adb", "shell", "uiautomator", "dump", "/sdcard/window.xml"], capture_output=True, timeout=60)
    raw = subprocess.run(["adb", "exec-out", "cat", "/sdcard/window.xml"], capture_output=True, timeout=60).stdout
    subprocess.run(["adb", "shell", "rm", "-f", "/sdcard/window.xml"], capture_output=True, timeout=60)
    try:
        nodes = list(ET.fromstring(raw).iter("node"))
    except ET.ParseError:
        nodes = []
    seen = [(n.get("package"), n.get("text")) for n in nodes if n.get("text")]
    found = [n for n in nodes if wanted.fullmatch(n.get("text", "")) and (not packages or n.get("package") in packages)]
    # A title may say the same as the button under it.
    found.sort(key=lambda n: n.get("clickable") != "true")
    if found:
        left, top, right, bottom = map(int, re.findall(r"\d+", found[0].get("bounds")))
        subprocess.run(["adb", "shell", "input", "tap", str((left + right) // 2), str((top + bottom) // 2)], check=True)
        print("pressed", found[0].get("text"), "of", found[0].get("package"))
        sys.exit(0)
    time.sleep(1)
print("not seen:", sys.argv[1], "among", seen)
sys.exit(1)
