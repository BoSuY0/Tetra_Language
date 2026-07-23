#!/usr/bin/env python3
"""Render the immutable schema-URI to identity-domain registry for G0 tools."""

from __future__ import annotations

import argparse
import json
import re
from pathlib import Path


PATTERN = re.compile(
    r"Identity domain (?P<domain>[a-z0-9_.-]+); outer ID key (?P<key>[a-z0-9_]+);"
)
OUTPUT = Path("tools/internal/nativebootstrapcontract/identity-registry.json")


def render(root: Path) -> bytes:
    rows: dict[str, dict[str, str]] = {}
    for path in sorted((root / "docs/contracts/release").glob("*.schema.json")):
        document = json.loads(path.read_bytes())
        match = PATTERN.search(document.get("$comment", ""))
        if match is None:
            continue
        uri = document.get("$id")
        if not isinstance(uri, str) or uri in rows:
            raise ValueError(f"invalid or duplicate schema URI: {path}")
        rows[uri] = {"domain": match.group("domain"), "id_key": match.group("key")}
    # V3 freezes 90 identities; the V11 acquisition-plan successor adds the
    # plan and derivation-rule layouts without altering any predecessor.
    if len(rows) != 92:
        raise ValueError(f"identity registry cardinality is {len(rows)}, expected 92")
    return json.dumps(rows, sort_keys=True, separators=(",", ":")).encode()


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path("."))
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    expected = render(args.root)
    target = args.root / OUTPUT
    if args.check:
        if not target.exists() or target.read_bytes() != expected:
            raise SystemExit(f"stale: {OUTPUT}")
    else:
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(expected)
    print(OUTPUT, len(expected))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
