#!/usr/bin/env python3
"""Render the Native V25 source-capture recipe and command registry."""

from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path

from native_toolchain_v14_static import bind, canonical, ordered


ROOT = Path(__file__).resolve().parents[3]
SCHEMA = "https://tetra-lang.org/schemas/release/"
RELEASE = Path("docs/release/v1_0")
CONTRACTS = Path("docs/contracts/release")
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v10.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v9.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v11.json"
REGISTRY = RELEASE / "native-command-source-registry.v10.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v11.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v10.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V25"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V24"
PREDECESSOR_RECIPE_ID = (
    "6e6da67d0e61e0510fb95ee4c45be4ff5a922b5280d3f98cfb6baa9d35e3df6c"
)
PREDECESSOR_RECIPE_SHA256 = (
    "4feb957128cd8559f34dd4f0b278bacb73a02983e7e60fc0e4699a1aa89b77b2"
)
PREDECESSOR_REGISTRY_ID = (
    "a469f0118a80d585229b3bcf7dc294f69a06a6d041ea301cc1147d3c47195221"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "e6f0fc5a1492bd02481fdeb2cb6e9721d68f171f013bdb8900e34fe5e5f32304"
)
GCC_SOURCE_ID = "SL-GCC-16_1"
GCC_PREDECESSOR_MODE = "OPENPGP_DETACHED_V1"
GCC_MODE = "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1"
GCC_ARCHIVE_BYTES = 102456900
GCC_ARCHIVE_SHA256 = "50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79"
GCC_SIGNATURE_BYTES = 543
GCC_SIGNATURE_SHA256 = "33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246"
GCC_SIGNER_FINGERPRINT = "D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62"


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v9.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV10"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v10; "
        "outer ID key registry_id; V25 advances capture and pair verification "
        "to recipe V11 without mutating V24."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v10.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV11"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v11; outer ID "
        "key recipe_id; V25 permits SHA-1 only for the exact pinned GCC 16.1 "
        "legacy signature tuple while preserving every V24 object identity."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V24 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V24 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v10":
                    item["schema_role"] = "native-bootstrap-recipe.v11"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v11"
            if role == "native-bootstrap-recipe.v10" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v10", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V24 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V24 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 8
    rows = plan["literal_rows"]
    gcc = [row for row in rows if row["source_id"] == GCC_SOURCE_ID]
    if len(gcc) != 1:
        raise ValueError("Native V24 GCC source row mismatch")
    source = gcc[0]
    signatures = [
        item for item in source.get("authentication_objects", [])
        if item.get("object_id") == "SIG-GCC-16_1"
    ]
    if (
        source.get("authentication_mode") != GCC_PREDECESSOR_MODE
        or source.get("expected_size") != GCC_ARCHIVE_BYTES
        or source.get("sha256") != GCC_ARCHIVE_SHA256
        or len(signatures) != 1
        or signatures[0].get("bytes") != GCC_SIGNATURE_BYTES
        or signatures[0].get("sha256") != GCC_SIGNATURE_SHA256
        or signatures[0].get("signer_fingerprint") != GCC_SIGNER_FINGERPRINT
    ):
        raise ValueError("Native V24 GCC legacy signature tuple mismatch")
    source["authentication_mode"] = GCC_MODE
    bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
    plan.update({
        "ordered_literal_rows_sha256": ordered(
            "tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows",
            rows,
        ),
        "ordered_derivation_rules_sha256": ordered(
            "tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules",
            plan["derivation_rules"],
        ),
    })
    bind("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id")
    value.update({
        "schema": SCHEMA + RECIPE_SCHEMA.name,
        "decision_id": DECISION,
        "generation": 9,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v11", value, "recipe_id")


def destination_set(recipe: dict[str, object]) -> str:
    plan = recipe["acquisition_plan"]
    payload = canonical({
        "schema": "tetra.native-source-acquisition-preimage.v2",
        "decision_id": DECISION,
        "recipe_id": recipe["recipe_id"],
        "literal_rows": plan["literal_rows"],
        "derivation_rules": plan["derivation_rules"],
    })
    return hashlib.sha256(payload).hexdigest()


def render(root: Path) -> dict[Path, bytes]:
    registry = _registry(root)
    recipe = _recipe(root, registry)
    return {
        REGISTRY_SCHEMA: canonical(_registry_schema(root)) + b"\n",
        RECIPE_SCHEMA: canonical(_recipe_schema(root)) + b"\n",
        REGISTRY: canonical(registry) + b"\n",
        RECIPE: canonical(recipe),
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = parser.parse_args()
    outputs = render(ROOT)
    if args.write:
        for relative, raw in outputs.items():
            path = ROOT / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(raw)
    else:
        stale = [str(path) for path, raw in outputs.items()
                 if not (ROOT / path).is_file() or (ROOT / path).read_bytes() != raw]
        if stale:
            raise SystemExit("Native V25 source-capture outputs are stale: " + ", ".join(stale))
    recipe = json.loads(outputs[RECIPE])
    print(json.dumps({
        "decision_id": DECISION,
        "recipe_id": recipe["recipe_id"],
        "registry_id": recipe["command_registry"]["registry_id"],
        "capture_row_id": recipe["command_registry"]["rows"][2]["row_id"],
        "verifier_row_id": recipe["command_registry"]["rows"][14]["row_id"],
        "destination_set_sha256": destination_set(recipe),
    }, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
