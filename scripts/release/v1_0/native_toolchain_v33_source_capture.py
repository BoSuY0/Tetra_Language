#!/usr/bin/env python3
"""Render the Native V33 GNU mirror recovery source-capture authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v18.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v17.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v19.json"
REGISTRY = RELEASE / "native-command-source-registry.v18.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v19.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v18.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V33"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V32"
PREDECESSOR_RECIPE_ID = (
    "ca2cbac1df6185f7cf288a7fc420b50970ea163eb121509cdc77cd4477033d55"
)
PREDECESSOR_RECIPE_SHA256 = (
    "c982155a3be6f8d97d554c75e85651251ff6db2ee11bcc0e1d2ce7f52a5f86c2"
)
PREDECESSOR_REGISTRY_ID = (
    "7ede2409cc4dee1d5d3163e81b63bc3c3ddb0dc7a13d39d3de08eff2c1793599"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "588b2c67fa8d4064dbf35cd12fc79ae771e54d47bfd18b9b3a993d071b7538cb"
)
PRIMARY_GNU_ORIGIN = "https://ftp.gnu.org"
PRIMARY_GNU_PREFIX = "/gnu"
MIRROR_GNU_ORIGIN = "https://sunsite.icm.edu.pl"
MIRROR_GNU_HOST = "sunsite.icm.edu.pl"
MIRROR_GNU_PREFIX = "/pub/gnu"
GNU_SOURCE_IDS = {
    "SL-GCC-16_1",
    "SL-BINUTILS-2_46_1",
    "SL-GMP-6_3",
    "SL-MPFR-4_2_2",
    "SL-MPC-1_3_1",
}


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v17.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV18"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v18; "
        "outer ID key registry_id; V33 advances capture and pair verification "
        "to recipe V19 after moving the exact GNU objects to one official mirror."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v18.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV19"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v19; outer ID "
        "key recipe_id; V33 preserves every V32 source byte, digest and authentication "
        "policy while moving all exact GNU objects to one official HTTPS mirror."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V32 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V32 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v18":
                    item["schema_role"] = "native-bootstrap-recipe.v19"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v19"
            if role == "native-bootstrap-recipe.v18" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v18", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V32 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V32 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 16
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
            raise ValueError(f"Native V32 {source_id} authentication predecessor mismatch")
    changed = set()
    for source in rows:
        if source["initial_origin"] != PRIMARY_GNU_ORIGIN:
            continue
        if source["source_id"] not in GNU_SOURCE_IDS:
            raise ValueError("Native V32 unexpected GNU source row")
        if (
            not source["initial_path"].startswith(PRIMARY_GNU_PREFIX + "/")
            or source["terminal_host"] != "ftp.gnu.org"
            or source["terminal_path"] != source["initial_path"]
            or source["redirect_count"] != 0
            or source["redirects"]
        ):
            raise ValueError("Native V32 GNU terminal identity mismatch")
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
                raise ValueError("Native V32 GNU authentication origin mismatch")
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
        raise ValueError("Native V32 GNU source row set mismatch")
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
        "generation": 17,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v19", value, "recipe_id")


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
            raise SystemExit("Native V33 source-capture outputs are stale: " + ", ".join(stale))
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
