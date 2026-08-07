#!/usr/bin/env python3
"""Render the V13 native command/source registry identity."""

from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
import struct


ROOT = Path(__file__).resolve().parents[3]
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
V12_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V12"
V12_REGISTRY_ID = "ff4682af8b5b32b0d3adb1d31143a7a7ae619fa69240cbcbcc930eaba4fec165"
V13_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V13"


def canonical(value: object) -> bytes:
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(
        domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


def render(current: dict[str, object]) -> dict[str, object]:
    decision = current.get("decision_id")
    if decision not in {V12_DECISION, V13_DECISION}:
        raise ValueError("registry predecessor is neither V12 nor V13")
    if decision == V12_DECISION and current.get("registry_id") != V12_REGISTRY_ID:
        raise ValueError("V12 registry identity drift")
    value = copy.deepcopy(current)
    value["decision_id"] = V13_DECISION
    value["registry_id"] = identity(
        "tetra.release.native-command-source-registry.v1", value, "registry_id"
    )
    return value


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = parser.parse_args()
    current = json.loads(REGISTRY.read_text(encoding="utf-8"))
    rendered = json.dumps(render(current), ensure_ascii=False, indent=2) + "\n"
    if args.write:
        REGISTRY.write_text(rendered, encoding="utf-8")
        return 0
    if REGISTRY.read_text(encoding="utf-8") != rendered:
        raise SystemExit("native command/source registry is not the canonical V13 rendering")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
