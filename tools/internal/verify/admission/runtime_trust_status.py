#!/usr/bin/env python3
"""Report the V1 input check used by RTM2008 without changing the checkout.

This is an observation, not a complete runtime-trust validation. A command
is known to be doomed by this mismatch only if it actually validates trust.
"""

import hashlib
import json
import os
import re
import sys


def check(root):
    path = os.path.join(root, "docs/contracts/runtime/runtime-object-trust-manifest.v1.json")
    try:
        with open(path, "rb") as source:
            document = json.load(source)
        inputs = document["inputs"]
        if not isinstance(inputs, list) or not 1 <= len(inputs) <= 4096:
            return "stale"
        previous = ""
        for item in inputs:
            rel = item["path"]
            expected = item["sha256"]
            if (item["class"] != "Existing" or not isinstance(rel, str)
                    or not rel or len(rel) > 240 or "\\" in rel
                    or os.path.isabs(rel) or os.path.normpath(rel) != rel
                    or rel in (".", "..") or rel.startswith("../")
                    or rel <= previous or not isinstance(expected, str)
                    or not re.fullmatch(r"sha256:[0-9a-f]{64}", expected)):
                return "stale"
            previous = rel
            try:
                with open(os.path.join(root, rel), "rb") as source:
                    actual = hashlib.sha256(source.read()).hexdigest()
            except OSError:
                return "stale"
            if "sha256:" + actual != expected:
                return "stale"
        return "fresh"
    except (KeyError, TypeError, ValueError, OSError):
        return "unknown"


if __name__ == "__main__":
    print(check(sys.argv[1]))
