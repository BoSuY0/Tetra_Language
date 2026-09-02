#!/usr/bin/env python3
"""Render the Native V20 source-capture recipe and command registry."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v5.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v4.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v6.json"
REGISTRY = RELEASE / "native-command-source-registry.v5.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v6.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v5.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V20"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V18"
PREDECESSOR_RECIPE_ID = (
    "f3ec2ce10a21d1e80e1ded9ca3c312f7788a2ff44a436f0d63d43ff90896c35c"
)
PREDECESSOR_RECIPE_SHA256 = (
    "b657b7341baec5d0549e6b2379dc02d3bbbb6248882c2e91c9f8d4d981abcecf"
)
PREDECESSOR_REGISTRY_ID = (
    "8e64b15157270b3efcafbd865fdd8107252a581f76c29d1eb3c9a1107a53a669"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "f85c9dfb92eb2234133228d8b1f8136e855fe373b71d6adeb7baa266467cdce6"
)
LIVE_SOURCE_ID = "SL-LIVE-BOOTSTRAP-9A268C4C"
LIVE_COMMIT = "9a268c4c39cae952b268bc86da342be2175f03d4"
LIVE_TREE = "a1cdd49e41776ce150b790fe18f93c7611a142ae"


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v4.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV5"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v5; "
        "outer ID key registry_id; V20 advances capture and pair verification "
        "to recipe V6 without mutating V18."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v5.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV6"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v6; outer ID "
        "key recipe_id; V20 binds the authenticated live-bootstrap commit "
        "and tree without mutating V18."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V18 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V18 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v5":
                    item["schema_role"] = "native-bootstrap-recipe.v6"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v6"
            if role == "native-bootstrap-recipe.v5" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v5", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V18 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V18 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 3
    rows = plan["literal_rows"]
    live = next(row for row in rows if row["source_id"] == LIVE_SOURCE_ID)
    if live.get("vcs_ref") != LIVE_COMMIT or live.get("peeled_commit") or live.get("tree"):
        raise ValueError("Native V18 live-bootstrap VCS predecessor mismatch")
    live.update({"peeled_commit": LIVE_COMMIT, "tree": LIVE_TREE})
    bind("tetra.release.native-bootstrap-source-row.v2", live, "row_id")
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
        "generation": 4,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v6", value, "recipe_id")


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
            raise SystemExit("Native V20 source-capture outputs are stale: " + ", ".join(stale))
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
