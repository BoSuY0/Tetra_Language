#!/usr/bin/env python3
"""Render the Native V29 source-capture recipe and command registry."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v14.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v13.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v15.json"
REGISTRY = RELEASE / "native-command-source-registry.v14.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v15.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v14.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V29"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V28"
PREDECESSOR_RECIPE_ID = (
    "7a473e7332b95cbddb8f7d77476d968fb74b0b273f81b249aa2348c5f7dec642"
)
PREDECESSOR_RECIPE_SHA256 = (
    "9c9e28302bc3ecb2110e4e161915b9d74410b4b544ad9322f88da51c0717cb6b"
)
PREDECESSOR_REGISTRY_ID = (
    "4771be2c933709f591f9ee1cc4c3e8831d375e23c48aff125aca0a394c3ead70"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "54d798e6692cefa1df211f0007f1ed61d7b8ad7efa6bf186ed16e5ba8edf2aa0"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v13.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV14"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v14; "
        "outer ID key registry_id; V29 advances capture and pair verification "
        "to recipe V15 without mutating V28."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v14.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV15"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v15; outer ID "
        "key recipe_id; V29 permits primary expiry only for the exact frozen "
        "GMP 6.3 and MPC 1.3.1 release tuples."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V28 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V28 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v14":
                    item["schema_role"] = "native-bootstrap-recipe.v15"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v15"
            if role == "native-bootstrap-recipe.v14" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v14", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V28 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V28 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 12
    rows = plan["literal_rows"]
    binutils = next(row for row in rows if row["source_id"] == "SL-BINUTILS-2_46_1")
    if (
        binutils["authentication_mode"]
        != "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1"
    ):
        raise ValueError("Native V28 Binutils authentication predecessor mismatch")
    for source_id in ("SL-GMP-6_3", "SL-MPC-1_3_1"):
        source = next(row for row in rows if row["source_id"] == source_id)
        if source["authentication_mode"] != "OPENPGP_DETACHED_V1":
            raise ValueError(
                f"Native V28 {source_id} authentication predecessor mismatch"
            )
        source["authentication_mode"] = (
            "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1"
        )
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
        "generation": 13,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v15", value, "recipe_id")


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
            raise SystemExit("Native V29 source-capture outputs are stale: " + ", ".join(stale))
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
