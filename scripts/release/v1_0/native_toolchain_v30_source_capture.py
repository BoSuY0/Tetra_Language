#!/usr/bin/env python3
"""Render the Native V30 HTTP terminal-diagnostic source-capture authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v15.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v14.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v16.json"
REGISTRY = RELEASE / "native-command-source-registry.v15.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v16.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v15.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V30"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V29"
PREDECESSOR_RECIPE_ID = (
    "a8fe995d87ed31612a5994482b85a68ca3c4f73595b152bdf8d1aef3336b0bc5"
)
PREDECESSOR_RECIPE_SHA256 = (
    "316cb7fcf6e31e8a3e277c7b94cb7f1bb92d6cb23a8353ab50c7f7cf59095501"
)
PREDECESSOR_REGISTRY_ID = (
    "f7971cbcf320fdb428fd26226fa3bcb26c2c756d48129c76192988028f3459fd"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "3b6b113774a8fd0b255de602eaaec3247ae6a0f0fb256bfa53ad6d7dd7b2098a"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v14.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV15"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v15; "
        "outer ID key registry_id; V30 advances capture and pair verification "
        "to recipe V16 without mutating any V29 acquisition identity."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v15.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV16"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v16; outer ID "
        "key recipe_id; V30 preserves every V29 acquisition identity and adds "
        "bounded query-free HTTP terminal-failure context in the producer."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V29 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V29 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v15":
                    item["schema_role"] = "native-bootstrap-recipe.v16"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v16"
            if role == "native-bootstrap-recipe.v15" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v15", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V29 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V29 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 13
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
            raise ValueError(f"Native V29 {source_id} authentication predecessor mismatch")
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
        "generation": 14,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v16", value, "recipe_id")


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
            raise SystemExit("Native V30 source-capture outputs are stale: " + ", ".join(stale))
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
