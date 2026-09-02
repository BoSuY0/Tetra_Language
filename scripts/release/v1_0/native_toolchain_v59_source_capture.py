#!/usr/bin/env python3
"""Render the Native V59 bound live-bootstrap archive-root successor."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v44.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v43.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v45.json"
REGISTRY = RELEASE / "native-command-source-registry.v44.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v45.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v44.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V59"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V58"
LIVE_BOOTSTRAP_ARCHIVE_ROOT = (
    "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4"
)
PREDECESSOR_RECIPE_ID = (
    "a5d6c6695bc724818283d225f024bab55c0f88c39634cc3fa6645174546c7cf5"
)
PREDECESSOR_RECIPE_SHA256 = (
    "b3e3e2490c768901d1090d71424996dd04ce6c768e0319e10b4b2f40b8eafe09"
)
PREDECESSOR_REGISTRY_ID = (
    "240de6e4f85122c22db755a62fe8f8b3033d130c7342468674ec4372d3def93b"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "7726a20e1b103e75325137a2078d57560c5d6463cd666254709ab44b28713d71"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v43.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV44"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v44; "
        "outer ID key registry_id; V59 advances capture and pair verification "
        "to recipe V45 for exact live-bootstrap archive-root resolution."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v44.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV45"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v45; outer ID "
        "key recipe_id; V59 preserves every V58 source row and binds the exact "
        "authenticated GitHub archive root before resolving repository-relative "
        "live-bootstrap manifest and step paths."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V58 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V58 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v44":
                    item["schema_role"] = "native-bootstrap-recipe.v45"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v45"
            if role == "native-bootstrap-recipe.v44" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v44", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V58 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V58 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 42
    rules = plan["derivation_rules"]
    if len(rules) != 3:
        raise ValueError("Native V58 derivation rule count mismatch")
    live_rule = rules[1]
    expected_parameters = [
        "repository_source_id=SL-LIVE-BOOTSTRAP-9A268C4C",
        "manifest_path=steps/manifest",
        "steps_root=steps",
        "cut_step=gcc-10.5.0",
        "mirror_origin=https://live-bootstrap.stikonas.eu",
        "mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1",
    ]
    if (
        live_rule.get("ordinal") != 1
        or live_rule.get("kind")
        != "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1"
        or live_rule.get("parameter_count") != 6
        or live_rule.get("parameters") != expected_parameters
    ):
        raise ValueError("Native V58 live-bootstrap derivation predecessor mismatch")
    live_rule["parameters"].append(
        "archive_root=" + LIVE_BOOTSTRAP_ARCHIVE_ROOT
    )
    live_rule["parameter_count"] = len(live_rule["parameters"])
    bind("tetra.release.source-derivation-rule.v1", live_rule, "row_id")
    plan.update({
        "ordered_literal_rows_sha256": ordered(
            "tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows",
            plan["literal_rows"],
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
        "generation": 43,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v45", value, "recipe_id")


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
                "Native V59 source-capture outputs are stale: " + ", ".join(stale)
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
