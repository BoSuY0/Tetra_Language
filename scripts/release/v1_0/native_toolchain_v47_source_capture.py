#!/usr/bin/env python3
"""Render the Native V47 exact Wayland protocols archive redirect authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v32.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v31.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v33.json"
REGISTRY = RELEASE / "native-command-source-registry.v32.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v33.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v32.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V47"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V46"
PREDECESSOR_RECIPE_ID = (
    "8409a506bdad49c569cdcb95cc519a0d14dc4524ccc189a900b639b19dda6e58"
)
PREDECESSOR_RECIPE_SHA256 = (
    "361857d9d5bdef0379086f79f917dfee9b7a4da0ee14a9dbbe60a5eb85b00eff"
)
PREDECESSOR_REGISTRY_ID = (
    "942eabeaeba94950aea60362e3dbc6b9405839c230f80ccdaa449f6984892638"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "ecb822ca379763cc408d57db540ed41dc1f32e9afb324d7cc8bac73e2b8d2a50"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v31.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV32"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v32; "
        "outer ID key registry_id; V47 advances capture and pair verification "
        "to recipe V33 after binding the exact observed Wayland protocols "
        "archive redirect."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v32.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV33"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v33; outer ID "
        "key recipe_id; V47 adds only the exact Wayland protocols archive "
        "redirect observed by the consumed V155 Intel attempt."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V46 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V46 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v32":
                    item["schema_role"] = "native-bootstrap-recipe.v33"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v33"
            if role == "native-bootstrap-recipe.v32" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v32", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V46 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V46 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 30
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-WAYLAND-PROTOCOLS-1_49":
            continue
        expected_path = (
            "/wayland/wayland-protocols/-/releases/1.49/downloads/"
            "wayland-protocols-1.49.tar.xz"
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
            raise ValueError("Native V46 Wayland protocols redirect predecessor mismatch")
        redirect = {
            "ordinal": 0,
            "status": 302,
            "source_host": "gitlab.freedesktop.org",
            "destination_host": "gitlab.freedesktop.org",
            "destination_path": (
                "/-/project/2891/uploads/"
                "7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz"
            ),
        }
        bind("tetra.release.source-redirect-row.v1", redirect, "row_id")
        source["redirect_count"] = 1
        source["redirects"] = [redirect]
        source["terminal_host"] = redirect["destination_host"]
        source["terminal_path"] = redirect["destination_path"]
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != {"SL-WAYLAND-PROTOCOLS-1_49"}:
        raise ValueError("Native V46 Wayland protocols source row set mismatch")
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
        "generation": 31,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v33", value, "recipe_id")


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
                "Native V47 source-capture outputs are stale: " + ", ".join(stale)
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
