#!/usr/bin/env python3
"""Render the Native V38 exact second Wayland redirect authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v23.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v22.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v24.json"
REGISTRY = RELEASE / "native-command-source-registry.v23.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v24.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v23.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V38"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V37"
PREDECESSOR_RECIPE_ID = (
    "d18f00d9f77b231445e6e4ede2b9d9c9e9a3f587f01a2c83e5e253ddd3d7cd58"
)
PREDECESSOR_RECIPE_SHA256 = (
    "7073ea83c45c1e0104bf7bba341008baad655d6535c1afc44befb29aba9bf406"
)
PREDECESSOR_REGISTRY_ID = (
    "39e8c340b0a68835a62bd4075c8353cd05fc8b776e89e3c2abebeca18819da58"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "2b189b3a2b19892b62f03838df21e74a02e93f9ef73aaefd65d5a8ee55ad3b3a"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v22.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV23"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v23; "
        "outer ID key registry_id; V38 advances capture and pair verification "
        "to recipe V24 after binding the exact second Wayland redirect."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v23.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV24"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v24; outer ID "
        "key recipe_id; V38 adds only the exact second Wayland redirect and "
        "terminal host/path from the consumed V145 diagnostic."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V37 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V37 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v23":
                    item["schema_role"] = "native-bootstrap-recipe.v24"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v24"
            if role == "native-bootstrap-recipe.v23" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v23", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V37 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V37 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 21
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
            or source["terminal_path"] != (
                "/-/project/121/uploads/"
                "188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
            )
            or source["redirect_count"] != 1
            or source["redirects"] != [{
                "destination_host": "gitlab.freedesktop.org",
                "destination_path": (
                    "/-/project/121/uploads/"
                    "188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
                ),
                "ordinal": 0,
                "row_id": "8cb4be0f1b5f9c204939eae29b7746e4dee07ed3d519b90eba5f5e771c236817",
                "source_host": "gitlab.freedesktop.org",
                "status": 302,
            }]
            or source["authentication_mode"] != "OPENPGP_DETACHED_V1"
        ):
            raise ValueError("Native V37 Wayland redirect predecessor mismatch")
        redirect = {
            "ordinal": 1,
            "status": 302,
            "source_host": "gitlab.freedesktop.org",
            "destination_host": "fsn1.your-objectstorage.com",
            "destination_path": (
                "/fdo-gitlab-uploads/%40hashed/89/aa/"
                "89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/"
                "188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
            ),
        }
        bind("tetra.release.source-redirect-row.v1", redirect, "row_id")
        source["redirect_count"] = 2
        source["redirects"].append(redirect)
        source["terminal_host"] = redirect["destination_host"]
        source["terminal_path"] = redirect["destination_path"]
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != {"SL-WAYLAND-1_25"}:
        raise ValueError("Native V37 Wayland source row set mismatch")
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
        "generation": 22,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v24", value, "recipe_id")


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
                "Native V38 source-capture outputs are stale: " + ", ".join(stale)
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
