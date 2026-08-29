#!/usr/bin/env python3
"""Render the Native V53 protocols signature response-override authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v38.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v37.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v39.json"
REGISTRY = RELEASE / "native-command-source-registry.v38.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v39.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v38.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V53"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V52"
PREDECESSOR_RECIPE_ID = (
    "f709816d572b07eeb8134c192940e7fd3311c73b2af47202d3196d4e3f0699f9"
)
PREDECESSOR_RECIPE_SHA256 = (
    "ae80def04caf92e61b508ff71b21d585fcd6921bbdf2891f29b4f9156548d0c8"
)
PREDECESSOR_REGISTRY_ID = (
    "2a887ac4b945b604a7259efcad62ace7db3536bf6af6cf0257a4e3fba954ced5"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "7981cfb0e809a0c107c2309bdb76623c5e94414436b380216e36a13f2e3f813a"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v37.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV38"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v38; "
        "outer ID key registry_id; V53 advances capture and pair verification "
        "to recipe V39 after adding the exact Wayland protocols detached-signature "
        "SigV4 response-override acceptance."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v38.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV39"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v39; outer ID "
        "key recipe_id; V53 preserves every V52 acquisition tuple and advances "
        "only the exact protocols signature response-override producer generation."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V52 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V52 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v38":
                    item["schema_role"] = "native-bootstrap-recipe.v39"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v39"
            if role == "native-bootstrap-recipe.v38" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v38", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V52 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V52 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 36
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
            raise ValueError("Native V52 Wayland protocols redirect predecessor mismatch")
        changed.add(source["source_id"])
    if changed != {"SL-WAYLAND-PROTOCOLS-1_49"}:
        raise ValueError("Native V52 Wayland protocols source row set mismatch")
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
        "generation": 37,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v39", value, "recipe_id")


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
                "Native V53 source-capture outputs are stale: " + ", ".join(stale)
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
