#!/usr/bin/env python3
"""Render the Native V24 source-capture recipe and command registry."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v9.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v8.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v10.json"
REGISTRY = RELEASE / "native-command-source-registry.v9.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v10.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v9.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V24"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V23"
PREDECESSOR_RECIPE_ID = (
    "dfbe9029adac48d1a9ffba6869d2306b667a6ec23ca8fcb0d18bca2433a8b326"
)
PREDECESSOR_RECIPE_SHA256 = (
    "4327622f55c707e5e97ad848e7c864c1bb72a61ce8138aca0bd3ec3ce40304b5"
)
PREDECESSOR_REGISTRY_ID = (
    "104b48dc9813648fbef20d27f228bd5e97f317bc1882e4974f0021d0dac167ab"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "441dd2ee369d41e975c7da84b0255f077f48ee3f715caa714f804417b476d808"
)
GNU_KEYRING_OBJECT_ID = "AUTH-GNU-KEYRING"
GNU_KEYRING_PREDECESSOR_BYTES = 3675217
GNU_KEYRING_PREDECESSOR_SHA256 = (
    "5de4e5fc372d8c32fd6cf154f4250c4d882d1cd4f765fe4f1bc2602bc8bf1510"
)
GNU_KEYRING_BYTES = 3687794
GNU_KEYRING_SHA256 = (
    "b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608"
)
GNU_SOURCE_IDS = {
    "SL-GCC-16_1",
    "SL-BINUTILS-2_46_1",
    "SL-GMP-6_3",
    "SL-MPFR-4_2_2",
    "SL-MPC-1_3_1",
}


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v8.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV9"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v9; "
        "outer ID key registry_id; V24 advances capture and pair verification "
        "to recipe V10 without mutating V23."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v9.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV10"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v10; outer ID "
        "key recipe_id; V24 pins the observed GNU keyring bytes while preserving "
        "every V23 source archive and transport identity."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V23 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V23 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v9":
                    item["schema_role"] = "native-bootstrap-recipe.v10"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v10"
            if role == "native-bootstrap-recipe.v9" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v9", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V23 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V23 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 7
    rows = plan["literal_rows"]
    affected = {row["source_id"]: row for row in rows if row["source_id"] in GNU_SOURCE_IDS}
    if set(affected) != GNU_SOURCE_IDS:
        raise ValueError("Native V23 GNU keyring consumer set mismatch")
    for source_id in sorted(affected):
        source = affected[source_id]
        objects = [
            item for item in source.get("authentication_objects", [])
            if item.get("object_id") == GNU_KEYRING_OBJECT_ID
        ]
        if len(objects) != 1:
            raise ValueError(f"Native V23 GNU keyring object mismatch: {source_id}")
        keyring = objects[0]
        if (
            keyring.get("kind") != "KEYRING"
            or keyring.get("origin") != "https://ftp.gnu.org"
            or keyring.get("path") != "/gnu/gnu-keyring.gpg"
            or keyring.get("bytes") != GNU_KEYRING_PREDECESSOR_BYTES
            or keyring.get("sha256") != GNU_KEYRING_PREDECESSOR_SHA256
        ):
            raise ValueError(f"Native V23 GNU keyring identity mismatch: {source_id}")
        keyring.update({"bytes": GNU_KEYRING_BYTES, "sha256": GNU_KEYRING_SHA256})
        bind("tetra.release.authentication-object.v1", keyring, "row_id")
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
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
        "generation": 8,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v10", value, "recipe_id")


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
            raise SystemExit("Native V24 source-capture outputs are stale: " + ", ".join(stale))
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
