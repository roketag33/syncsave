"""Tests of the Python backend of the Decky plugin.

Run from the root of the repository:
    python3 -m unittest discover -s apps/decky/tests -t apps/decky
"""

import os
import sys

_MODULES = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "py_modules")
if _MODULES not in sys.path:
    sys.path.insert(0, _MODULES)
