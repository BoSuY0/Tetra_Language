#!/usr/bin/env python3
"""Render the Native V55 artifact-size digest diagnostic authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v40.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v39.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v41.json"
REGISTRY = RELEASE / "native-command-source-registry.v40.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v41.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v40.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V55"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V54"
PREDECESSOR_RECIPE_ID = (
    "73407b8d6a850d891c48d47b0add7ff6125ce6668d503ba2fcdadc01a4a08b50"
)
PREDECESSOR_RECIPE_SHA256 = (
    "bfeaf10377eee0c4d56b46aa9852c658ed3e90c1ce9f452b0ab7f121df75f5a4"
)
PREDECESSOR_REGISTRY_ID = (
    "d8fc4102de4a981e0ba0d851e03408e50a0bf6511234c8e3af1d6d33a59d4ffc"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "66ca454a8c189533167d4d83a2e73e7a3b8e7026d7a5ac19d3d1c69d329c5865"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v39.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV40"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v40; "
        "outer ID key registry_id; V55 advances capture and pair verification "
        "to recipe V41 after adding the sanitized received digest to size mismatches."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v40.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV41"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v41; outer ID "
        "key recipe_id; V55 preserves every V54 acquisition and acceptance tuple "
        "and advances only sanitized artifact-size digest diagnostics."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V54 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V54 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v40":
                    item["schema_role"] = "native-bootstrap-recipe.v41"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v41"
            if role == "native-bootstrap-recipe.v40" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v40", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V54 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V54 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 38
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-MARKUPSAFE-3_0_3":
            continue
        provenance = next(
            item for item in source["authentication_objects"]
            if item["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        if (
            source["authentication_mode"] != "PEP_740_DSSE_REKOR_FULCIO_CT_V1"
            or source["expected_size"] != 80313
            or source["sha256"]
            != "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698"
            or provenance["bytes"] != 9208
            or provenance["sha256"]
            != "826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9"
            or provenance["origin"] != "https://pypi.org"
            or provenance["path"]
            != "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance"
        ):
            raise ValueError("Native V54 MarkupSafe provenance predecessor mismatch")
        changed.add(source["source_id"])
    if changed != {"SL-MARKUPSAFE-3_0_3"}:
        raise ValueError("Native V54 MarkupSafe source row set mismatch")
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
        "generation": 39,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v41", value, "recipe_id")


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
        stale = [
            str(path)
            for path, raw in outputs.items()
            if not (ROOT / path).is_file() or (ROOT / path).read_bytes() != raw
        ]
        if stale:
            raise SystemExit(
                "Native V55 source-capture outputs are stale: " + ", ".join(stale)
            )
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
