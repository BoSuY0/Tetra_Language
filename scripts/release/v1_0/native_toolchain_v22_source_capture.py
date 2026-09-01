#!/usr/bin/env python3
"""Render the Native V22 source-capture recipe and command registry."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v7.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v6.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v8.json"
REGISTRY = RELEASE / "native-command-source-registry.v7.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v8.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v7.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V22"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V21"
PREDECESSOR_RECIPE_ID = (
    "9fbf2cf5f48909ffc105a85ed80c8350c97c2b68181635a83c7ff7f52e288f23"
)
PREDECESSOR_RECIPE_SHA256 = (
    "8b640f0b02cfa070bc310f319fc69607b5e3b9160d317e44a4143890a7ebdc70"
)
PREDECESSOR_REGISTRY_ID = (
    "56f93c6d239b9d13799a5e44cd6d716dd3b586a65153e72be501db247b72f8ca"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "90136c63941e3477c8c5eab678a6d185bd3813392e76dfd6004b6af532cad772"
)
GLIBC_SOURCE_ID = "SL-GLIBC-GIT-1C9988E"
GLIBC_PREDECESSOR_ORIGIN = "https://github.com"
GLIBC_PREDECESSOR_PATH = "/bminor/glibc.git"
GLIBC_MIRROR_ORIGIN = "https://gitlab.com"
GLIBC_MIRROR_PATH = "/x86-glibc/glibc.git"


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v6.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV7"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v7; "
        "outer ID key registry_id; V22 advances capture and pair verification "
        "to recipe V8 without mutating V21."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v7.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV8"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v8; outer ID "
        "key recipe_id; V22 replaces the incomplete V21 glibc transport with "
        "one mirror that exposes every frozen tag, commit, and tree identity."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V21 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V21 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v7":
                    item["schema_role"] = "native-bootstrap-recipe.v8"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v8"
            if role == "native-bootstrap-recipe.v7" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v7", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V21 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V21 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 5
    rows = plan["literal_rows"]
    glibc = next(row for row in rows if row["source_id"] == GLIBC_SOURCE_ID)
    authentication_objects = glibc.get("authentication_objects", [])
    if (
        glibc.get("initial_origin") != GLIBC_PREDECESSOR_ORIGIN
        or glibc.get("initial_path") != GLIBC_PREDECESSOR_PATH
        or glibc.get("terminal_host") != "github.com"
        or glibc.get("terminal_path") != GLIBC_PREDECESSOR_PATH
        or glibc.get("vcs_repository")
        != GLIBC_PREDECESSOR_ORIGIN + GLIBC_PREDECESSOR_PATH
        or len(authentication_objects) != 1
        or authentication_objects[0].get("origin") != GLIBC_PREDECESSOR_ORIGIN
        or authentication_objects[0].get("path") != GLIBC_PREDECESSOR_PATH
    ):
        raise ValueError("Native V21 glibc mirror predecessor mismatch")
    glibc.update({
        "initial_origin": GLIBC_MIRROR_ORIGIN,
        "initial_path": GLIBC_MIRROR_PATH,
        "terminal_host": "gitlab.com",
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
        "generation": 6,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v8", value, "recipe_id")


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
            raise SystemExit("Native V22 source-capture outputs are stale: " + ", ".join(stale))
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
