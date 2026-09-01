#!/usr/bin/env python3
"""Render the Native V37 exact Wayland redirect authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v22.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v21.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v23.json"
REGISTRY = RELEASE / "native-command-source-registry.v22.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v23.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v22.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V37"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V36"
PREDECESSOR_RECIPE_ID = (
    "ab87f47c551ae3112bcbdc49f0e202806ae2d66b9509a17c83cacd620c929935"
)
PREDECESSOR_RECIPE_SHA256 = (
    "0cc9de3588f77e680b839ec3cd9ec79626030da8bce0ea3e67294e86b543a7b6"
)
PREDECESSOR_REGISTRY_ID = (
    "06496f8ba11f85b75c4a52286483689a8a8483dc4e672d5b61367cb083198bd3"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "155d2d217b0e5dd97bcb2a9b7d54d723e4d0e62266430a325642e0b5bffed0a8"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v21.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV22"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v22; "
        "outer ID key registry_id; V37 advances capture and pair verification "
        "to recipe V23 after binding the exact Wayland archive redirect."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v22.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV23"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v23; outer ID "
        "key recipe_id; V37 changes only the Wayland archive redirect and "
        "terminal host/path from the exact consumed V144 diagnostic."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V36 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V36 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v22":
                    item["schema_role"] = "native-bootstrap-recipe.v23"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v23"
            if role == "native-bootstrap-recipe.v22" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v22", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V36 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V36 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 20
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-WAYLAND-1_25":
            continue
        expected_path = (
            "/wayland/wayland/-/releases/1.25.0/downloads/"
            "wayland-1.25.0.tar.xz"
        )
        if (
            source["initial_origin"] != "https://gitlab.freedesktop.org"
            or source["initial_path"] != expected_path
            or source["terminal_host"] != "gitlab.freedesktop.org"
            or source["terminal_path"] != expected_path
            or source["redirect_count"] != 0
            or source["redirects"]
            or source["authentication_mode"] != "OPENPGP_DETACHED_V1"
        ):
            raise ValueError("Native V36 Wayland redirect predecessor mismatch")
        redirect = {
            "ordinal": 0,
            "status": 302,
            "source_host": "gitlab.freedesktop.org",
            "destination_host": "gitlab.freedesktop.org",
            "destination_path": (
                "/-/project/121/uploads/"
                "188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
            ),
        }
        bind("tetra.release.source-redirect-row.v1", redirect, "row_id")
        source["redirect_count"] = 1
        source["redirects"] = [redirect]
        source["terminal_host"] = redirect["destination_host"]
        source["terminal_path"] = redirect["destination_path"]
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != {"SL-WAYLAND-1_25"}:
        raise ValueError("Native V36 Wayland source row set mismatch")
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
        "generation": 21,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v23", value, "recipe_id")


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
                "Native V37 source-capture outputs are stale: " + ", ".join(stale)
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
