#!/usr/bin/env python3
"""Render the Native V58 bounded cryptographic PEP 740 successor."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v43.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v42.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v44.json"
REGISTRY = RELEASE / "native-command-source-registry.v43.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v44.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v43.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V58"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V57"
PREDECESSOR_RECIPE_ID = (
    "dd388acaa826e9c04489eff6c8918436d32331263d3bbc41f4c5feffc6caac6d"
)
PREDECESSOR_RECIPE_SHA256 = (
    "6b575fc236b48b48be951fe62fd49ab10ebf658acb36b15d3b0476d9b8b1e181"
)
PREDECESSOR_REGISTRY_ID = (
    "d0c6bb05d45ef36c29a191ff7e6b217dabee4ea39cf86ba4ec4303c74ca0e861"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "ac3ed0db8ec2df56fc762d6414252579e782a0403bf17650a921c5d5d1674bb1"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v42.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV43"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v43; "
        "outer ID key registry_id; V58 advances capture and pair verification "
        "to recipe V44 for bounded complete PEP 740 provenance validation."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v43.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV44"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v44; outer ID "
        "key recipe_id; V58 preserves every V57 acquisition rule except the exact "
        "packaging provenance object, which uses a bounded complete response, an "
        "exact stable core, and cryptographic Rekor inclusion-proof validation."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V57 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V57 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v43":
                    item["schema_role"] = "native-bootstrap-recipe.v44"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v44"
            if role == "native-bootstrap-recipe.v43" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v43", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V57 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V57 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 41
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-PACKAGING-26_2":
            continue
        provenance = next(
            item for item in source["authentication_objects"]
            if item["object_id"] == "AUTH-PACKAGING-26_2-PROVENANCE"
        )
        if (
            source["authentication_mode"] != "PEP_740_DSSE_REKOR_FULCIO_CT_V1"
            or source["expected_size"] != 228134
            or source["sha256"]
            != "ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661"
            or provenance["bytes"] != 9601
            or provenance["sha256"]
            != "27fb8591c0c3459e6852a1fbc3314f92e652a6dfaf0b68751cfef0b4bbe19e38"
            or provenance["kind"] != "PEP_740_PROVENANCE"
            or provenance["verification_profile"] != "PEP_740_V1"
            or provenance["origin"] != "https://pypi.org"
            or provenance["path"]
            != "/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance"
        ):
            raise ValueError("Native V57 packaging provenance predecessor mismatch")
        source["authentication_mode"] = (
            "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1"
        )
        provenance.update({
            "bytes": 16777216,
            "kind": "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF",
            "sha256": "bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212",
            "verification_profile": "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1",
        })
        bind("tetra.release.authentication-object.v1", provenance, "row_id")
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != {"SL-PACKAGING-26_2"}:
        raise ValueError("Native V57 packaging source row set mismatch")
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
        "generation": 42,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v44", value, "recipe_id")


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
                "Native V58 source-capture outputs are stale: " + ", ".join(stale)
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
