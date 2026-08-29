#!/usr/bin/env python3
"""Render the Native V61 per-descriptor Debian transport successor."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v46.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v45.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v47.json"
REGISTRY = RELEASE / "native-command-source-registry.v46.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v47.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v46.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V61"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V60"
PACKAGE_REDIRECT_POLICY = "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"
PREDECESSOR_RECIPE_ID = (
    "24c179c435447d2ab595852e47248639be226bcf9dd7f4f330ff17746ef8c1e8"
)
PREDECESSOR_RECIPE_SHA256 = (
    "a706ec39af6a62ba7ef094d974340c80dedd62d983c6e4cc8fa64e405f3bced5"
)
PREDECESSOR_REGISTRY_ID = (
    "61f31b943383ebd5ac2aadaf221a3f17f90684d758a640a36d54ee9803bbf084"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "130130266936a85f4f83042b7d514aea0ec414eb9ddd0110645d2e22c7c2cc98"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v45.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV46"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v46; "
        "outer ID key registry_id; V61 advances capture and pair verification "
        "to recipe V47 for per-descriptor derived Debian transport proof."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v46.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV47"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v47; outer ID "
        "key recipe_id; V61 preserves every V60 source and derivation tuple. "
        "The producer proves each derived Debian transport before it deduplicates "
        "verified content with the same signed digest."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V60 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V60 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v46":
                    item["schema_role"] = "native-bootstrap-recipe.v47"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v47"
            if role == "native-bootstrap-recipe.v46" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v46", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V60 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V60 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 44
    rules = plan["derivation_rules"]
    if len(rules) != 3:
        raise ValueError("Native V60 derivation rule count mismatch")
    debian_rule = rules[0]
    expected_parameters = [
        "binary_all_source_id=SL-DEBIAN-BOOKWORM-PACKAGES-ALL",
        "binary_amd64_source_id=SL-DEBIAN-BOOKWORM-PACKAGES-AMD64",
        "sources_source_id=SL-DEBIAN-BOOKWORM-SOURCES",
        "snapshot_origin=https://snapshot.debian.org",
        "snapshot_prefix=/archive/debian/20260715T000000Z",
        "root_packages=bash,bc,binutils,bison,build-essential,bzip2,coreutils,diffutils,file,findutils,flex,g++,gawk,gcc,grep,gzip,libssl-dev,make,patch,perl,pkgconf,python3,qemu-system-x86,sed,tar,xz-utils",
        "inrelease_redirect_status=302",
        "inrelease_terminal_path=/file/736a99b8b096598d48c438eb356bd074fecfbf23/InRelease",
        "package_redirect_policy=" + PACKAGE_REDIRECT_POLICY,
    ]
    if (
        debian_rule.get("ordinal") != 0
        or debian_rule.get("kind") != "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1"
        or debian_rule.get("parameter_count") != 9
        or debian_rule.get("parameters") != expected_parameters
    ):
        raise ValueError("Native V60 Debian derivation predecessor mismatch")
    plan.update({
        "ordered_literal_rows_sha256": ordered(
            "tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows",
            plan["literal_rows"],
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
        "generation": 45,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v47", value, "recipe_id")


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
                "Native V61 source-capture outputs are stale: " + ", ".join(stale)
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
