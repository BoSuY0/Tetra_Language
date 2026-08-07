#!/usr/bin/env python3
"""Render the Native V16 command registry over immutable V15 bytes."""

from __future__ import annotations

import argparse
import copy
import hashlib
import json
import struct
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
PREDECESSOR = ROOT / "docs/release/v1_0/native-command-source-registry.v2.json"
OUTPUT = ROOT / "docs/release/v1_0/native-command-source-registry.v3.json"
V15_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V15"
V16_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V16"


def canonical(value: object) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(
        domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


def identify(domain: str, value: dict[str, object], key: str) -> None:
    value[key] = identity(domain, value, key)


def render(predecessor: dict[str, object]) -> dict[str, object]:
    if predecessor.get("decision_id") != V15_DECISION:
        raise ValueError("registry predecessor is not V15")
    value = copy.deepcopy(predecessor)
    rows = value.get("rows")
    if not isinstance(rows, list) or len(rows) != 15:
        raise ValueError("registry row closure differs")
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        changed = False
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                role = item["schema_role"]
                if role in {"native-bootstrap-recipe.v2", "native-bootstrap-recipe.v3"}:
                    item["schema_role"] = "native-bootstrap-recipe.v4"
                    identify("tetra.release.command-io-row.v1", item, "row_id")
                    changed = True
        roles = [
            "native-bootstrap-recipe.v4"
            if role in {"native-bootstrap-recipe.v2", "native-bootstrap-recipe.v3"}
            else role
            for role in row["schema_roles"]
        ]
        if roles != row["schema_roles"]:
            row["schema_roles"] = roles
            changed = True
        if changed:
            identify("tetra.release.native-command-source-row.v1", row, "row_id")
    value["schema"] = (
        "https://tetra-lang.org/schemas/release/"
        "native-command-source-registry.v3.schema.json"
    )
    value["decision_id"] = V16_DECISION
    value["ordered_rows_sha256"] = hashlib.sha256(canonical(rows)).hexdigest()
    value["registry_id"] = identity(
        "tetra.release.native-command-source-registry.v3", value, "registry_id"
    )
    return value


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = parser.parse_args()
    rendered = json.dumps(
        render(json.loads(PREDECESSOR.read_bytes())), ensure_ascii=False, indent=2
    ) + "\n"
    if args.write:
        OUTPUT.write_text(rendered, encoding="utf-8")
        return 0
    if not OUTPUT.exists() or OUTPUT.read_text(encoding="utf-8") != rendered:
        raise SystemExit("native command/source registry V3 is stale")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
