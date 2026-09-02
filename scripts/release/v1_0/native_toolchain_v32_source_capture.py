#!/usr/bin/env python3
"""Render the Native V32 MRustC VCS-identity source-capture authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v17.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v16.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v18.json"
REGISTRY = RELEASE / "native-command-source-registry.v17.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v18.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v17.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V32"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V31"
PREDECESSOR_RECIPE_ID = (
    "babcdaeadd0482f4d425130226930af79a0b7aa86fc4cdc2881a059c9b3ea3eb"
)
PREDECESSOR_RECIPE_SHA256 = (
    "e6c94c07b421bca1663b49342f2e4dede52e785938b06889637346a72550f1fd"
)
PREDECESSOR_REGISTRY_ID = (
    "cd06506de68b8f6a3b2aa1208d5979db2726b6a4721ae8c465f6547bca696052"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "6cec65689be24ab84f3cda6a0462f69c472692cdbbb6574a9bfd0da52697f284"
)
MRUSTC_SOURCE_ID = "SL-MRUSTC-0_12_0"
MRUSTC_COMMIT = "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca"
MRUSTC_TREE = "7a2135bf0768053832312e17c2568005f61d9dec"


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v16.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV17"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v17; "
        "outer ID key registry_id; V32 advances capture and pair verification "
        "to recipe V18 after binding the missing MRustC VCS identity."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v17.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV18"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v18; outer ID "
        "key recipe_id; V32 preserves every V31 identity except the incomplete MRustC row and binds "
        "its exact peeled commit and tree from an existing rehashed Git object preimage."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V31 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V31 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v17":
                    item["schema_role"] = "native-bootstrap-recipe.v18"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v18"
            if role == "native-bootstrap-recipe.v17" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v17", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V31 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V31 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 15
    rows = plan["literal_rows"]
    expected_modes = {
        "SL-GCC-16_1": "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1",
        "SL-BINUTILS-2_46_1": "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1",
        "SL-GMP-6_3": "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1",
        "SL-MPC-1_3_1": "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1",
    }
    for source_id, expected_mode in expected_modes.items():
        source = next(row for row in rows if row["source_id"] == source_id)
        if source["authentication_mode"] != expected_mode:
            raise ValueError(f"Native V31 {source_id} authentication predecessor mismatch")
    mrustc = next(row for row in rows if row["source_id"] == MRUSTC_SOURCE_ID)
    if (
        mrustc.get("authentication_mode") != "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"
        or mrustc.get("vcs_ref") != MRUSTC_COMMIT
        or mrustc.get("peeled_commit")
        or mrustc.get("tree")
    ):
        raise ValueError("Native V31 MRustC VCS predecessor mismatch")
    mrustc.update({"peeled_commit": MRUSTC_COMMIT, "tree": MRUSTC_TREE})
    bind("tetra.release.native-bootstrap-source-row.v2", mrustc, "row_id")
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
        "generation": 16,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v18", value, "recipe_id")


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
            raise SystemExit("Native V32 source-capture outputs are stale: " + ", ".join(stale))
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
