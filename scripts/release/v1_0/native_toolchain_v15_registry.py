#!/usr/bin/env python3
"""Render the Native V15 command/source registry and final row-7 roles."""

from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
import struct


ROOT = Path(__file__).resolve().parents[3]
PREDECESSOR = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v2.json"
V14_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V14"
V14_REGISTRY_ID = "98e9b73ffa16db58eeebad79f22abbda8bc1f17641d3b31f12b4475e3da35439"
V15_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V15"


def canonical(value: object) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode()


def digest(value: object) -> str:
    return hashlib.sha256(canonical(value)).hexdigest()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(
        domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


def identify(domain: str, value: dict[str, object], key: str) -> dict[str, object]:
    value[key] = identity(domain, value, key)
    return value


def render(current: dict[str, object]) -> dict[str, object]:
    decision = current.get("decision_id")
    if decision != V14_DECISION:
        raise ValueError("registry predecessor is not V14")
    if current.get("registry_id") != V14_REGISTRY_ID:
        raise ValueError("V14 registry identity drift")

    value = copy.deepcopy(current)
    rows = value["rows"]
    if not isinstance(rows, list) or len(rows) != 15:
        raise ValueError("registry row closure differs")
    row = rows[7]
    if row.get("executable_id") != "publish-a8-product-binding":
        raise ValueError("row 7 is not the publisher")

    input_roles = {
        "ARCH_REVIEWS": "a8-product-review-set.v1",
        "PUBLICATION_ROOT": "publication-root-capability.v2",
        "STAGING_ROOT": "publication-root-capability.v2",
    }
    for item in row["inputs"]:
        if item["name"] in input_roles:
            item["schema_role"] = input_roles[item["name"]]
            identify("tetra.release.command-io-row.v1", item, "row_id")

    output_roles = {
        "GENERATION": "a8-product-publication-generation.v1",
        "CLAIM": "a8-product-publication-claim.v2",
        "POINTER": "a8-product-publication-pointer.v1",
        "TRANSACTION_RECEIPT": "a8-product-publication-transaction.v2",
    }
    for item in row["outputs"]:
        item["schema_role"] = output_roles[item["name"]]
        identify("tetra.release.command-io-row.v1", item, "row_id")

    row["schema_roles"] = [
        "a8-product-publication-claim.v2",
        "a8-product-publication-generation.v1",
        "a8-product-publication-pointer.v1",
        "a8-product-publication-transaction.v2",
        "accepted-a8-product-binding.v3",
        "publication-root-capability.v2",
    ]
    identify("tetra.release.native-command-source-row.v1", row, "row_id")

    value["schema"] = (
        "https://tetra-lang.org/schemas/release/"
        "native-command-source-registry.v2.schema.json"
    )
    value["decision_id"] = V15_DECISION
    value["ordered_rows_sha256"] = digest(rows)
    value["registry_id"] = identity(
        "tetra.release.native-command-source-registry.v2", value, "registry_id"
    )
    return value


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = parser.parse_args()
    current = json.loads(PREDECESSOR.read_text(encoding="utf-8"))
    rendered = json.dumps(render(current), ensure_ascii=False, indent=2) + "\n"
    if args.write:
        REGISTRY.write_text(rendered, encoding="utf-8")
        return 0
    if not REGISTRY.exists() or REGISTRY.read_text(encoding="utf-8") != rendered:
        raise SystemExit("native command/source registry is not the canonical V15 rendering")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
