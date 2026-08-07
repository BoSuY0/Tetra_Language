#!/usr/bin/env python3
"""Fail-closed validator for the active Product Orchestration V13 generation."""

from __future__ import annotations

import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
from typing import Any


ROOT = Path(__file__).resolve().parents[3]
RENDERER = ROOT / "scripts/release/v1_0/product_orchestration_v13.py"


class ValidationFailure(RuntimeError):
    """The published V13 generation cannot be trusted for promotion."""


def _load_renderer():
    spec = importlib.util.spec_from_file_location("tetra_product_orchestration_v13", RENDERER)
    if spec is None or spec.loader is None:
        raise ValidationFailure("V13 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def _reject_duplicate_pairs(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise ValidationFailure(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def _load_strict(path: Path) -> dict[str, Any]:
    try:
        value = json.loads(
            path.read_text(encoding="utf-8"),
            object_pairs_hook=_reject_duplicate_pairs,
            parse_constant=lambda value: (_ for _ in ()).throw(
                ValidationFailure(f"non-finite JSON number: {value}")
            ),
        )
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise ValidationFailure(f"invalid JSON: {path}: {error}") from error
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {path}")
    return value


def validate(root: Path) -> dict[str, Any]:
    renderer = _load_renderer()
    manifest_path = root / renderer.ACTIVE_POINTER
    manifest = _load_strict(manifest_path)
    if manifest.get("schema") != "tetra.v1.authority-manifest.v16":
        raise ValidationFailure("authority manifest schema mismatch")
    if manifest.get("manifest_version") != 13:
        raise ValidationFailure("authority manifest version mismatch")
    if manifest.get("generation") != "product-orchestration-v13" or manifest.get("active") is not True:
        raise ValidationFailure("V13 manifest is not active")
    if manifest.get("pointer_publish_policy") != "ACTIVE_MANIFEST_REPLACED_LAST":
        raise ValidationFailure("active pointer publication policy mismatch")
    if manifest.get("content_row_count") != len(renderer.OUTPUT_ORDER) - 1:
        raise ValidationFailure("manifest content closure cardinality mismatch")
    rows = manifest.get("content_rows")
    if not isinstance(rows, list) or [row.get("path") for row in rows] != list(renderer.OUTPUT_ORDER[:-1]):
        raise ValidationFailure("manifest content closure order mismatch")
    for row in rows:
        payload = (root / row["path"]).read_bytes()
        if row.get("bytes_u64") != str(len(payload)):
            raise ValidationFailure(f"manifest byte count mismatch: {row['path']}")
        if row.get("sha256") != hashlib.sha256(payload).hexdigest():
            raise ValidationFailure(f"manifest digest mismatch: {row['path']}")
        if row["path"].endswith(".json"):
            _load_strict(root / row["path"])
    source_rows = manifest.get("source_rows")
    if not isinstance(source_rows, list) or [row.get("path") for row in source_rows] != list(renderer.SOURCE_PATHS):
        raise ValidationFailure("manifest renderer-source closure mismatch")
    for row in source_rows:
        payload = (root / row["path"]).read_bytes()
        if row.get("bytes_u64") != str(len(payload)) or row.get("sha256") != hashlib.sha256(payload).hexdigest():
            raise ValidationFailure(f"renderer source binding mismatch: {row['path']}")
    predecessor = manifest.get("predecessor", {})
    predecessor_path = predecessor.get("path")
    if predecessor_path != renderer.V12_POINTER or predecessor.get("state") != "IMMUTABLE_REPLAY_INPUT":
        raise ValidationFailure("V12 predecessor binding mismatch")
    predecessor_payload = (root / predecessor_path).read_bytes()
    if predecessor.get("sha256") != hashlib.sha256(predecessor_payload).hexdigest():
        raise ValidationFailure("V12 predecessor digest mismatch")
    if predecessor.get("sha256") != renderer.V12_POINTER_SHA256:
        raise ValidationFailure("V12 predecessor does not match frozen renderer binding")
    generation = renderer.load_generation(root)
    renderer.validate_generation(root, generation)
    renderer.run(root, write=False)
    return {
        "schema": "tetra.v1.roadmap-v13-validation-report.v1",
        "status": "PASS",
        "promotion_contract_valid": True,
        "generation": manifest["generation"],
        "generation_sha256": manifest["generation_sha256"],
        "content_rows_verified": len(rows),
        "source_rows_verified": len(source_rows),
        "product_task_count": len(generation["task_graph"]["tasks"]),
        "bootstrap_task_count": len(generation["task_graph"]["bootstrap_tasks"]),
        "phase_node_count": generation["invalidation"]["phase_node_count"],
        "phase_cycle_count": generation["invalidation"]["phase_cycle_count"],
    }


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate Product Orchestration V13")
    parser.add_argument("--check", action="store_true")
    options = parser.parse_args(arguments)
    del options
    try:
        report = validate(ROOT)
    except (ValidationFailure, OSError, KeyError, TypeError, ValueError) as error:
        print(json.dumps({
            "schema": "tetra.v1.roadmap-v13-validation-report.v1",
            "status": "FAIL", "promotion_contract_valid": False,
            "error": str(error),
        }, sort_keys=True))
        return 1
    print(json.dumps(report, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
