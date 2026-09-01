#!/usr/bin/env python3
"""Render the Native V48 exact second Wayland protocols archive redirect."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v33.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v32.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v34.json"
REGISTRY = RELEASE / "native-command-source-registry.v33.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v34.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v33.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V48"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V47"
PREDECESSOR_RECIPE_ID = (
    "a083ae4d75c9dccdba1b598891f547f61fa4164a61e8f3faae32e4d64947a575"
)
PREDECESSOR_RECIPE_SHA256 = (
    "0e6c6a173d87e18c3bf3f0ec16516bbeaa2da406a2030682b57464436480aa57"
)
PREDECESSOR_REGISTRY_ID = (
    "1bace7214a1fabe189a6f91563014cfbd639e3714e7e80a3200ce5415918aac2"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "a94f0ded7a71cfc00423ae2d868f8aba5ecd69dbecdbe1de3a3c8e0ea932c1f5"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v32.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV33"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v33; "
        "outer ID key registry_id; V48 advances capture and pair verification "
        "to recipe V34 after binding the exact observed second Wayland protocols "
        "archive redirect."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v33.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV34"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v34; outer ID "
        "key recipe_id; V48 adds only the exact second Wayland protocols archive "
        "redirect observed by the consumed V156 Intel attempt."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V47 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V47 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v33":
                    item["schema_role"] = "native-bootstrap-recipe.v34"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v34"
            if role == "native-bootstrap-recipe.v33" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v33", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V47 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V47 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 31
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-WAYLAND-PROTOCOLS-1_49":
            continue
        expected_path = (
            "/wayland/wayland-protocols/-/releases/1.49/downloads/"
            "wayland-protocols-1.49.tar.xz"
        )
        first_redirect = {
            "destination_host": "gitlab.freedesktop.org",
            "destination_path": (
                "/-/project/2891/uploads/"
                "7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz"
            ),
            "ordinal": 0,
            "row_id": "ff0cae04dc71b59807f4e51d1c4316a736203c67c33d0432c8adf43c0a4a647d",
            "source_host": "gitlab.freedesktop.org",
            "status": 302,
        }
        if (
            source["initial_origin"] != "https://gitlab.freedesktop.org"
            or source["initial_path"] != expected_path
            or source["terminal_host"] != "gitlab.freedesktop.org"
            or source["terminal_path"] != first_redirect["destination_path"]
            or source["redirect_count"] != 1
            or source["redirects"] != [first_redirect]
            or source["authentication_mode"] != "OPENPGP_DETACHED_V1"
        ):
            raise ValueError("Native V47 Wayland protocols redirect predecessor mismatch")
        redirect = {
            "ordinal": 1,
            "status": 302,
            "source_host": "gitlab.freedesktop.org",
            "destination_host": "fsn1.your-objectstorage.com",
            "destination_path": (
                "/fdo-gitlab-uploads/%40hashed/09/c2/"
                "09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/"
                "7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz"
            ),
        }
        bind("tetra.release.source-redirect-row.v1", redirect, "row_id")
        source["redirect_count"] = 2
        source["redirects"] = [first_redirect, redirect]
        source["terminal_host"] = redirect["destination_host"]
        source["terminal_path"] = redirect["destination_path"]
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != {"SL-WAYLAND-PROTOCOLS-1_49"}:
        raise ValueError("Native V47 Wayland protocols source row set mismatch")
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
        "generation": 32,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v34", value, "recipe_id")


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
                "Native V48 source-capture outputs are stale: " + ", ".join(stale)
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
