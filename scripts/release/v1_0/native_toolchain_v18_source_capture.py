#!/usr/bin/env python3
"""Render the Native V18 source-capture recipe and command registry."""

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
PREDECESSOR_RECIPE = RELEASE / "native-bootstrap-recipe.v4.json"
PREDECESSOR_REGISTRY = RELEASE / "native-command-source-registry.v3.json"
RECIPE = RELEASE / "native-bootstrap-recipe.v5.json"
REGISTRY = RELEASE / "native-command-source-registry.v4.json"
RECIPE_SCHEMA = CONTRACTS / "native-bootstrap-recipe.v5.schema.json"
REGISTRY_SCHEMA = CONTRACTS / "native-command-source-registry.v4.schema.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V18"
PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V16"
PREDECESSOR_RECIPE_ID = (
    "80f1e28f5d6b6257d9702e9373c8182e231b4eeecb1af693239e300313a24483"
)
PREDECESSOR_RECIPE_SHA256 = (
    "af8cf55cb148414908613ac07e229a0cc3e0af7629df0e565bd66e21f222e507"
)
PREDECESSOR_REGISTRY_ID = (
    "d01562feb25701f4bff20dd3cd22a58feef5e47203ba30dee5f966e0041e19bd"
)
PREDECESSOR_REGISTRY_SHA256 = (
    "b6b2d92818cb69eed695f1991acdb52f50bdbfe60a3ef7abefb5aa1b72aab11c"
)
INRELEASE_TERMINAL = "/file/736a99b8b096598d48c438eb356bd074fecfbf23/InRelease"
DEBIAN_ROWS = {
    "SL-DEBIAN-BOOKWORM-PACKAGES-ALL": (
        "Packages-all.xz",
        "/archive/debian/20260715T000000Z/dists/bookworm/main/binary-all/Packages.xz",
        "/file/3056ef668e719209f9a93014dd52c4a2e45fc400/"
        "743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481",
    ),
    "SL-DEBIAN-BOOKWORM-PACKAGES-AMD64": (
        "Packages-amd64.xz",
        "/archive/debian/20260715T000000Z/dists/bookworm/main/binary-amd64/Packages.xz",
        "/file/efe5b90ec48b9c017922c5aa4996807d0f044064/"
        "9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5",
    ),
    "SL-DEBIAN-BOOKWORM-SOURCES": (
        "Sources.xz",
        "/archive/debian/20260715T000000Z/dists/bookworm/main/source/Sources.xz",
        "/file/b5d2189a5f7dd344fab97d8e372bbb852c7644b9/"
        "92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8",
    ),
}


def _registry_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-command-source-registry.v3.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + REGISTRY_SCHEMA.name
    value["title"] = "NativeCommandSourceRegistryV4"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v4; "
        "outer ID key registry_id; V18 advances capture and pair verification "
        "to the corrected executable recipe without mutating V16."
    )
    value["properties"]["schema"] = {"const": SCHEMA + REGISTRY_SCHEMA.name}
    return value


def _recipe_schema(root: Path) -> dict[str, object]:
    value = json.loads(
        (root / CONTRACTS / "native-bootstrap-recipe.v4.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA + RECIPE_SCHEMA.name
    value["title"] = "NativeBootstrapRecipeV5"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v5; outer ID "
        "key recipe_id; V18 repairs exact Debian snapshot paths, redirects, "
        "and authentication-object execution without mutating V16."
    )
    value["properties"]["schema"] = {"const": SCHEMA + RECIPE_SCHEMA.name}
    value["properties"]["command_registry"] = {"$ref": REGISTRY_SCHEMA.name}
    return value


def _registry(root: Path) -> dict[str, object]:
    raw = (root / PREDECESSOR_REGISTRY).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_REGISTRY_SHA256:
        raise ValueError("Native V16 command registry predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("registry_id") != PREDECESSOR_REGISTRY_ID
    ):
        raise ValueError("Native V16 command registry predecessor mismatch")
    rows = value["rows"]
    for row in rows:
        if row["ordinal"] not in {2, 14}:
            continue
        for collection in ("inputs", "outputs"):
            for item in row[collection]:
                if item["schema_role"] == "native-bootstrap-recipe.v4":
                    item["schema_role"] = "native-bootstrap-recipe.v5"
                    bind("tetra.release.command-io-row.v1", item, "row_id")
        row["schema_roles"] = [
            "native-bootstrap-recipe.v5"
            if role == "native-bootstrap-recipe.v4" else role
            for role in row["schema_roles"]
        ]
        bind("tetra.release.native-command-source-row.v1", row, "row_id")
    value.update({
        "schema": SCHEMA + REGISTRY_SCHEMA.name,
        "decision_id": DECISION,
        "ordered_rows_sha256": hashlib.sha256(canonical(rows)).hexdigest(),
    })
    return bind(
        "tetra.release.native-command-source-registry.v4", value, "registry_id"
    )


def _redirect(terminal: str) -> dict[str, object]:
    return bind(
        "tetra.release.source-redirect-row.v1",
        {
            "ordinal": 0,
            "status": 302,
            "source_host": "snapshot.debian.org",
            "destination_host": "snapshot.debian.org",
            "destination_path": terminal,
        },
        "row_id",
    )


def _recipe(root: Path, registry: dict[str, object]) -> dict[str, object]:
    raw = (root / PREDECESSOR_RECIPE).read_bytes()
    if hashlib.sha256(raw).hexdigest() != PREDECESSOR_RECIPE_SHA256:
        raise ValueError("Native V16 recipe predecessor bytes mismatch")
    value = copy.deepcopy(json.loads(raw))
    if (
        value.get("decision_id") != PREDECESSOR_DECISION
        or value.get("recipe_id") != PREDECESSOR_RECIPE_ID
    ):
        raise ValueError("Native V16 recipe predecessor mismatch")
    plan = value["acquisition_plan"]
    plan["decision_id"] = DECISION
    plan["generation"] = 2
    rows = plan["literal_rows"]
    for row in rows:
        source_id = row["source_id"]
        if source_id not in DEBIAN_ROWS:
            continue
        filename, initial_path, terminal_path = DEBIAN_ROWS[source_id]
        row.update({
            "filename": filename,
            "initial_path": initial_path,
            "redirect_count": 1,
            "redirects": [_redirect(terminal_path)],
            "terminal_host": "snapshot.debian.org",
            "terminal_path": terminal_path,
        })
        source_object = next(
            item for item in row["authentication_objects"]
            if item["object_id"] == source_id
        )
        source_object["path"] = initial_path
        bind("tetra.release.authentication-object.v1", source_object, "row_id")
        bind("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
    debian_rule = next(
        rule for rule in plan["derivation_rules"]
        if rule["kind"] == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1"
    )
    debian_rule["parameters"] = [
        *debian_rule["parameters"],
        "inrelease_redirect_status=302",
        "inrelease_terminal_path=" + INRELEASE_TERMINAL,
    ]
    debian_rule["parameter_count"] = len(debian_rule["parameters"])
    bind("tetra.release.source-derivation-rule.v1", debian_rule, "row_id")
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
        "generation": 3,
        "command_registry": registry,
    })
    return bind("tetra.release.native-bootstrap-recipe.v5", value, "recipe_id")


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
            raise SystemExit("Native V18 source-capture outputs are stale: " + ", ".join(stale))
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
