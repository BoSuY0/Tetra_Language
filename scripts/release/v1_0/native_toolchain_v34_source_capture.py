#!/usr/bin/env python3
"""Render the Native V34 secondary GNU mirror recovery authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v19.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v18.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v20.json"
REGISTRY = RELEASE / "native-command-source-registry.v19.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v20.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v19.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V34"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V33"
PREDECESSOR_RECIPE_ID = (
    "6a08c489183bfbf73754a80d5f5cb415078611aaf9ae6281dac9a4835b543930"
)
PREDECESSOR_RECIPE_SHA256 = (
    "ca9fa224e37f24352b6228ee3f04f050a4ea2e98bbea636ea0a82beb9874ef6f"
)
PREDECESSOR_REGISTRY_ID = (
    "014d58aabb617ae62ffe375c642702352e7f489ee442786a067942934c13db60"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "c6615daa3a42f21958fb398cedb05254234aa947581ff8e6d6f2d1e3a38c77f0"
)
PRIMARY_GNU_ORIGIN = "https://sunsite.icm.edu.pl"
PRIMARY_GNU_PREFIX = "/pub/gnu"
MIRROR_GNU_ORIGIN = "https://mirror.kumi.systems"
MIRROR_GNU_HOST = "mirror.kumi.systems"
MIRROR_GNU_PREFIX = "/gnu"
GNU_SOURCE_IDS = {
    "SL-GCC-16_1",
    "SL-BINUTILS-2_46_1",
    "SL-GMP-6_3",
    "SL-MPFR-4_2_2",
    "SL-MPC-1_3_1",
}


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v18.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV19"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v19; "
        "outer ID key registry_id; V34 advances capture and pair verification "
        "to recipe V20 after moving the exact GNU objects to a second official mirror."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v19.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV20"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v20; outer ID "
        "key recipe_id; V34 preserves every V33 source byte, digest and authentication "
        "policy while moving all exact GNU objects to a second official HTTPS mirror."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V33 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V33 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v19":
                    item["schema_role"] = "native-bootstrap-recipe.v20"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v20"
            if role == "native-bootstrap-recipe.v19" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v19", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V33 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V33 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 17
    rows = plan["literal_rows"]
    expected_modes = {
        "SL-GCC-16_1": "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1",
        "SL-BINUTILS-2_46_1": "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1",
        "SL-GMP-6_3": "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1",
        "SL-MPC-1_3_1": "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1",
    }
    for source_id, expected_mode in expected_modes.items():
        source = next(row for row in rows if row["source_id"] == source_id)
        if source["authentication_mode"] != expected_mode:
            raise ValueError(f"Native V33 {source_id} authentication predecessor mismatch")
    changed = set()
    for source in rows:
        if source["initial_origin"] != PRIMARY_GNU_ORIGIN:
            continue
        if source["source_id"] not in GNU_SOURCE_IDS:
            raise ValueError("Native V33 unexpected GNU source row")
        if (
            not source["initial_path"].startswith(PRIMARY_GNU_PREFIX + "/")
            or source["terminal_host"] != "sunsite.icm.edu.pl"
            or source["terminal_path"] != source["initial_path"]
            or source["redirect_count"] != 0
            or source["redirects"]
        ):
            raise ValueError("Native V33 GNU terminal identity mismatch")
        source["initial_origin"] = MIRROR_GNU_ORIGIN
        source["initial_path"] = (
            MIRROR_GNU_PREFIX + source["initial_path"][len(PRIMARY_GNU_PREFIX) :]
        )
        source["terminal_host"] = MIRROR_GNU_HOST
        source["terminal_path"] = source["initial_path"]
        for authentication in source["authentication_objects"]:
            if (
                authentication["origin"] != PRIMARY_GNU_ORIGIN
                or not authentication["path"].startswith(PRIMARY_GNU_PREFIX + "/")
            ):
                raise ValueError("Native V33 GNU authentication origin mismatch")
            authentication["origin"] = MIRROR_GNU_ORIGIN
            authentication["path"] = (
                MIRROR_GNU_PREFIX
                + authentication["path"][len(PRIMARY_GNU_PREFIX) :]
            )
            bind(
                "tetra.release.authentication-object.v1",
                authentication,
                "row_id",
            )
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != GNU_SOURCE_IDS:
        raise ValueError("Native V33 GNU source row set mismatch")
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
        "generation": 18,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v20", value, "recipe_id")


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
            raise SystemExit("Native V34 source-capture outputs are stale: " + ", ".join(stale))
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
