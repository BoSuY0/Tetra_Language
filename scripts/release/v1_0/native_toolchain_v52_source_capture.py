#!/usr/bin/env python3
"""Render the Native V52 protocols signature query diagnostic authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v37.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v36.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v38.json"
REGISTRY = RELEASE / "native-command-source-registry.v37.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v38.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v37.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V52"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V51"
PREDECESSOR_RECIPE_ID = (
    "6fce5334445624d2170245e1c128ba65fd17aa957e34de51689d8df0ad6f11a8"
)
PREDECESSOR_RECIPE_SHA256 = (
    "f9c7dfa11b41c6f46a159d59b49f993b115abf6ea38486f56af789821d32747c"
)
PREDECESSOR_REGISTRY_ID = (
    "fb10b6e7a15673dfd874f4c254ecd47ef028a46b1335bc3eaeb8288141155c23"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "6065344f7f98c62cd3533f97c080f0233a019c45b056e87c094ffa9a31232e80"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v36.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV37"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v37; "
        "outer ID key registry_id; V52 advances capture and pair verification "
        "to recipe V38 after adding sanitized Wayland protocols detached-signature "
        "response-profile diagnostics."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v37.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV38"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v38; outer ID "
        "key recipe_id; V52 preserves every V51 acquisition tuple and advances "
        "only the sanitized diagnostic-capable producer generation."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V51 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V51 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v37":
                    item["schema_role"] = "native-bootstrap-recipe.v38"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v38"
            if role == "native-bootstrap-recipe.v37" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v37", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V51 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V51 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 35
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-WAYLAND-PROTOCOLS-1_49":
            continue
        expected_initial_path = (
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
        second_redirect = {
            "ordinal": 1,
            "status": 302,
            "source_host": "gitlab.freedesktop.org",
            "destination_host": "fsn1.your-objectstorage.com",
            "destination_path": (
                "/fdo-gitlab-uploads/%40hashed/09/c2/"
                "09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/"
                "7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz"
            ),
            "row_id": "8d4ac3c85e753dd40ba0b5757efb2d228263a91d7e136ea273f0aafceca0ffb5",
        }
        if (
            source["initial_origin"] != "https://gitlab.freedesktop.org"
            or source["initial_path"] != expected_initial_path
            or source["terminal_host"] != second_redirect["destination_host"]
            or source["terminal_path"] != second_redirect["destination_path"]
            or source["redirect_count"] != 2
            or source["redirects"] != [first_redirect, second_redirect]
            or source["authentication_mode"] != "OPENPGP_DETACHED_V1"
        ):
            raise ValueError("Native V51 Wayland protocols redirect predecessor mismatch")
        changed.add(source["source_id"])
    if changed != {"SL-WAYLAND-PROTOCOLS-1_49"}:
        raise ValueError("Native V51 Wayland protocols source row set mismatch")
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
        "generation": 36,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v38", value, "recipe_id")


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
                "Native V52 source-capture outputs are stale: " + ", ".join(stale)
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
