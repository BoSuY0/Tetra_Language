#!/usr/bin/env python3
"""Render the immutable schema-URI to identity-domain registry for G0 tools."""

from __future__ import annotations

import argparse
import json
import re
from pathlib import Path


PATTERN = re.compile(r"Identity domain (?P<domain>[a-z0-9_.-]+);")
OUTER_KEY = re.compile(r"outer ID key (?P<key>[a-z0-9_]+);")
ID_KEY_OVERRIDES = {
    "capture-receipt.v2.schema.json": "receipt_id",
    "native-bootstrap-acquisition-plan.v1.schema.json": "plan_id",
    "native-bootstrap-recipe.v3.schema.json": "recipe_id",
}
OUTPUT = Path("tools/internal/nativebootstrapcontract/identity-registry.json")


def render(root: Path) -> bytes:
    rows: dict[str, dict[str, str]] = {}
    for path in sorted((root / "docs/contracts/release").glob("*.schema.json")):
        document = json.loads(path.read_bytes())
        comment = document.get("$comment", "")
        match = PATTERN.search(comment)
        if match is None:
            continue
        key_match = OUTER_KEY.search(comment)
        id_key = key_match.group("key") if key_match else ID_KEY_OVERRIDES.get(path.name)
        if id_key is None:
            raise ValueError(f"identity key is not declared: {path}")
        uri = document.get("$id")
        if not isinstance(uri, str) or uri in rows:
            raise ValueError(f"invalid or duplicate schema URI: {path}")
        required = document.get("required")
        properties = document.get("properties")
        if not isinstance(required, list) or not isinstance(properties, dict):
            raise ValueError(f"identity schema lacks closed root keys: {path}")
        rows[uri] = {
            "domain": match.group("domain"),
            "id_key": id_key,
            "required": sorted(required),
            "properties": sorted(properties),
            "closed": document.get("additionalProperties") is False,
        }
    if len(rows) != 182:
        raise ValueError(f"identity registry cardinality is {len(rows)}, expected 182")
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
