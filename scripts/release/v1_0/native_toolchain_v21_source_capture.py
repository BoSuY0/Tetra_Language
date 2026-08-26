#!/usr/bin/env python3
"""Render the Native V21 source-capture recipe and command registry."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v6.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v5.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v7.json"
REGISTRY = RELEASE / "native-command-source-registry.v6.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v7.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v6.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V21"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V20"
PREDECESSOR_RECIPE_ID = (
    "706dbb7013dc21e01ef36f801b244c79f650661416a53853ab0b0023a5c8b0ca"
)
PREDECESSOR_RECIPE_SHA256 = (
    "a1c3f1dd8b267e020e884dc0ac5c763fba4160252cdc72461e1751c93c508c83"
)
PREDECESSOR_REGISTRY_ID = (
    "89a7f7776d18c08a77c80237eb97d6150a107f5af2a7213f54eda590998c8208"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "d717d6ac33b9d70b6e0b6e088bd08f4e39f0900a2eda5d85ee9d04cf84cb5bc3"
)
GLIBC_SOURCE_ID = "SL-GLIBC-GIT-1C9988E"
GLIBC_SOURCEWARE_ORIGIN = "https://sourceware.org"
GLIBC_SOURCEWARE_PATH = "/git/glibc.git"
GLIBC_MIRROR_ORIGIN = "https://github.com"
GLIBC_MIRROR_PATH = "/bminor/glibc.git"


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v5.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV6"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v6; "
        "outer ID key registry_id; V21 advances capture and pair verification "
        "to recipe V7 without mutating V20."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v6.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV7"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v7; outer ID "
        "key recipe_id; V21 changes only the glibc smart-HTTP transport mirror "
        "while retaining the pinned tag, commit, tree, and archive identity."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V20 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V20 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v6":
                    item["schema_role"] = "native-bootstrap-recipe.v7"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v7"
            if role == "native-bootstrap-recipe.v6" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v6", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V20 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V20 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 4
    rows = plan["literal_rows"]
    glibc = next(row for row in rows if row["source_id"] == GLIBC_SOURCE_ID)
    authentication_objects = glibc.get("authentication_objects", [])
    if (
        glibc.get("initial_origin") != GLIBC_SOURCEWARE_ORIGIN
        or glibc.get("initial_path") != GLIBC_SOURCEWARE_PATH
        or glibc.get("terminal_host") != "sourceware.org"
        or glibc.get("terminal_path") != GLIBC_SOURCEWARE_PATH
        or glibc.get("vcs_repository")
        != GLIBC_SOURCEWARE_ORIGIN + GLIBC_SOURCEWARE_PATH
        or len(authentication_objects) != 1
        or authentication_objects[0].get("origin") != GLIBC_SOURCEWARE_ORIGIN
        or authentication_objects[0].get("path") != GLIBC_SOURCEWARE_PATH
    ):
        raise ValueError("Native V20 glibc smart-HTTP predecessor mismatch")
    glibc.update({
        "initial_origin": GLIBC_MIRROR_ORIGIN,
        "initial_path": GLIBC_MIRROR_PATH,
        "terminal_host": "github.com",
        "terminal_path": GLIBC_MIRROR_PATH,
        "vcs_repository": GLIBC_MIRROR_ORIGIN + GLIBC_MIRROR_PATH,
    })
    authentication_objects[0].update({
        "origin": GLIBC_MIRROR_ORIGIN,
        "path": GLIBC_MIRROR_PATH,
    })
    bind(
        "tetra.release.authentication-object.v1",
        authentication_objects[0],
        "row_id",
    )
    bind("tetra.release.native-bootstrap-source-row.v2", glibc, "row_id")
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
        "generation": 5,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v7", value, "recipe_id")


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
            raise SystemExit("Native V21 source-capture outputs are stale: " + ", ".join(stale))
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
