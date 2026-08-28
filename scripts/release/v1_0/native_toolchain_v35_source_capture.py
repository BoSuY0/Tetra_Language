#!/usr/bin/env python3
"""Render the Native V35 exact Go download redirect authority."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v20.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v19.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v21.json"
REGISTRY = RELEASE / "native-command-source-registry.v20.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v21.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v20.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V35"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V34"
PREDECESSOR_RECIPE_ID = (
    "ec165e21038ec1ec5d7a92fd94fd496da98697e6b8c7b5825ca3e7a49c1e7155"
)
PREDECESSOR_RECIPE_SHA256 = (
    "933955411c6a964fbdf1318c897e4a857a0cbe8ef29751c41b638f823d944f7e"
)
PREDECESSOR_REGISTRY_ID = (
    "ae84bb00d562303c45d5f41dabe52837f89aedf8eb7a994c3c46ce8b673ace61"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "1469c6c3595f9b9a8510a10b2178f430c48944c2c0b8917f930930e8811152b8"
)
GO_SOURCE_IDS = {
    "SL-GO-1_17_13",
    "SL-GO-1_20_14",
    "SL-GO-1_22_12",
    "SL-GO-1_24_6",
    "SL-GO-1_26_5",
}


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v19.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV20"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v20; "
        "outer ID key registry_id; V35 advances capture and pair verification "
        "to recipe V21 after declaring the exact later-Go redirect tuples."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v20.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV21"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v21; outer ID "
        "key recipe_id; V35 preserves every V34 source byte, digest and "
        "authentication policy while declaring one exact go.dev to "
        "dl.google.com redirect for each later Go source archive."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V34 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V34 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v20":
                    item["schema_role"] = "native-bootstrap-recipe.v21"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v21"
            if role == "native-bootstrap-recipe.v20" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v20", value, "registry_id"
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V34 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V34 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 18
    rows = plan["literal_rows"]
    changed = set()
    for source in rows:
        if source["source_id"] not in GO_SOURCE_IDS:
            continue
        filename = source["filename"]
        if (
            source["initial_origin"] != "https://go.dev"
            or source["initial_path"] != f"/dl/{filename}"
            or source["terminal_host"] != "go.dev"
            or source["terminal_path"] != source["initial_path"]
            or source["redirect_count"] != 0
            or source["redirects"]
            or source["authentication_mode"] != "WEBPKI_PLUS_COUNCIL_SHA256"
        ):
            raise ValueError(f"Native V34 {source['source_id']} redirect predecessor mismatch")
        redirect = {
            "ordinal": 0,
            "status": 302,
            "source_host": "go.dev",
            "destination_host": "dl.google.com",
            "destination_path": f"/go/{filename}",
        }
        bind("tetra.release.source-redirect-row.v1", redirect, "row_id")
        source["redirect_count"] = 1
        source["redirects"] = [redirect]
        source["terminal_host"] = "dl.google.com"
        source["terminal_path"] = f"/go/{filename}"
        bind("tetra.release.native-bootstrap-source-row.v2", source, "row_id")
        changed.add(source["source_id"])
    if changed != GO_SOURCE_IDS:
        raise ValueError("Native V34 later-Go source row set mismatch")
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
        "generation": 19,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v21", value, "recipe_id")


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
                "Native V35 source-capture outputs are stale: " + ", ".join(stale)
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
