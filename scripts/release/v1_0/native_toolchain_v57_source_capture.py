#!/usr/bin/env python3
"""Render the Native V57 bounded cryptographic PEP 740 successor."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v42.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v41.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v43.json"
REGISTRY = RELEASE / "native-command-source-registry.v42.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v43.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v42.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V57"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V56"
PREDECESSOR_RECIPE_ID = (
    "085cdb4c83d9d686c3f1a23527164c1c6a7ea1776b3f0961ed33a3b2edb42c1a"
)
PREDECESSOR_RECIPE_SHA256 = (
    "b03626f33e8d1c832590db7fdc350f19762c718f601548c6ecd3dfd244bd69cf"
)
PREDECESSOR_REGISTRY_ID = (
    "2b7144470a90739b3a6a8b6902b1ca3c54a0459f6826a74def262cda3b990cac"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "a356a9dd873abd93d95d163ddf7ef3f9deaae749a388675defa747a5233d5607"
)


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v41.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV42"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v42; "
        "outer ID key registry_id; V57 advances capture and pair verification "
        "to recipe V43 for bounded complete PEP 740 provenance validation."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v42.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV43"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v43; outer ID "
        "key recipe_id; V57 preserves every V56 acquisition rule except the exact "
        "MarkupSafe provenance object, which uses a bounded complete response, an "
        "exact stable core, and cryptographic Rekor inclusion-proof validation."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V56 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V56 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v42":
                    item["schema_role"] = "native-bootstrap-recipe.v43"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v43"
            if role == "native-bootstrap-recipe.v42" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v42", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V56 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V56 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 40
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] != "SL-MARKUPSAFE-3_0_3":
            continue
        provenance = next(
            item for item in source["authentication_objects"]
            if item["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        if (
            source["authentication_mode"] != "PEP_740_DSSE_REKOR_FULCIO_CT_V1"
            or source["expected_size"] != 80313
            or source["sha256"]
            != "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698"
            or provenance["bytes"] != 9209
            or provenance["sha256"]
            != "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315"
            or provenance["kind"] != "PEP_740_PROVENANCE"
            or provenance["verification_profile"] != "PEP_740_V1"
            or provenance["origin"] != "https://pypi.org"
            or provenance["path"]
            != "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance"
        ):
            raise ValueError("Native V56 MarkupSafe provenance predecessor mismatch")
        source["authentication_mode"] = (
            "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1"
        )
        provenance.update({
            "bytes": 16777216,
            "kind": "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF",
            "sha256": "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b",
            "verification_profile": "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1",
        })
        bind("tetra.release.authentication-object.v1", provenance, "row_id")
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != {"SL-MARKUPSAFE-3_0_3"}:
        raise ValueError("Native V56 MarkupSafe source row set mismatch")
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
        "generation": 41,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v43", value, "recipe_id")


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
                "Native V57 source-capture outputs are stale: " + ", ".join(stale)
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
