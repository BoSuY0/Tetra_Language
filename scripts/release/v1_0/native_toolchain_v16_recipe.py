#!/usr/bin/env python3
"""Render the Native Toolchain V16 executable-recipe reference closure."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
from typing import Any

from native_toolchain_v14_static import bind, canonical, nonclaims


ROOT = Path(__file__).resolve().parents[3]
SCHEMA_BASE = "https://tetra-lang.org/schemas/release/"
SCHEMA_ROOT = Path("docs/contracts/release")
RELEASE_ROOT = Path("docs/release/v1_0")
V3_RECIPE = RELEASE_ROOT / "native-bootstrap-recipe.v3.json"
V3_REGISTRY = RELEASE_ROOT / "native-command-source-registry.v3.json"
V4_RECIPE = RELEASE_ROOT / "native-bootstrap-recipe.v4.json"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V16"
NAMES = (
    "native-recipe-executable-reference.v1.schema.json",
    "native-recipe-object-reference.v1.schema.json",
    "native-recipe-output-reference.v1.schema.json",
    "native-recipe-command-row.v3.schema.json",
    "native-recipe-test-row.v3.schema.json",
    "native-bootstrap-recipe.v4.schema.json",
    "native-command-source-registry.v3.schema.json",
)
HEX = {"type": "string", "pattern": "^[0-9a-f]{64}$"}
TOKEN = {"type": "string", "pattern": "^[A-Z][A-Z0-9_]{0,95}$"}
IDENTIFIER = {"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$"}
NULL = {"type": "null"}


def ref(name: str) -> dict[str, str]:
    return {"$ref": name}


def closed(properties: dict[str, Any], required: tuple[str, ...] | None = None) -> dict[str, Any]:
    return {
        "type": "object",
        "additionalProperties": False,
        "required": list(required or properties),
        "properties": properties,
    }


def identity_schema(
    name: str, title: str, domain: str, id_key: str,
    properties: dict[str, Any], all_of: list[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    value = {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": SCHEMA_BASE + name,
        "title": title,
        "$comment": (
            f"Identity domain {domain}; outer ID key {id_key}; RFC 8785 and "
            "Native Toolchain V16 executable-recipe preimages are normative."
        ),
        **closed(properties),
    }
    if all_of:
        value["allOf"] = all_of
    return value


def nullable(schema: dict[str, Any]) -> dict[str, Any]:
    return {"oneOf": [NULL, schema]}


def reference_arms() -> list[dict[str, Any]]:
    return [
        {
            "if": {"properties": {"kind": {"const": "G0_COMMAND_SOURCE"}}},
            "then": {
                "properties": {
                    "command_source_row_id": HEX,
                    "source_id": NULL,
                    "producer_row_id": NULL,
                    "output_name": NULL,
                    "expected_sha256": NULL,
                }
            },
        },
        {
            "if": {"properties": {"kind": {"const": "SOURCE_LOCK_MEMBER"}}},
            "then": {
                "properties": {
                    "command_source_row_id": NULL,
                    "source_id": IDENTIFIER,
                    "producer_row_id": NULL,
                    "output_name": NULL,
                    "expected_sha256": HEX,
                }
            },
        },
        {
            "if": {"properties": {"kind": {"const": "PRIOR_COMMAND_OUTPUT"}}},
            "then": {
                "properties": {
                    "command_source_row_id": NULL,
                    "source_id": NULL,
                    "producer_row_id": HEX,
                    "output_name": TOKEN,
                    "expected_sha256": NULL,
                }
            },
        },
    ]


def executable_reference_schema() -> dict[str, Any]:
    return identity_schema(
        NAMES[0], "NativeRecipeExecutableReferenceV1",
        "tetra.release.native-recipe-executable-reference.v1", "reference_id",
        {
            "kind": {"enum": [
                "G0_COMMAND_SOURCE", "SOURCE_LOCK_MEMBER", "PRIOR_COMMAND_OUTPUT"
            ]},
            "command_source_row_id": nullable(HEX),
            "source_id": nullable(IDENTIFIER),
            "producer_row_id": nullable(HEX),
            "output_name": nullable(TOKEN),
            "expected_sha256": nullable(HEX),
            "reference_id": HEX,
        },
        reference_arms(),
    )


def object_reference_schema() -> dict[str, Any]:
    return identity_schema(
        NAMES[1], "NativeRecipeObjectReferenceV1",
        "tetra.release.native-recipe-object-reference.v1", "reference_id",
        {
            "ordinal": {"type": "integer", "minimum": 0, "maximum": 4294967295},
            "object_kind": TOKEN,
            "kind": {"enum": ["SOURCE_LOCK_MEMBER", "PRIOR_COMMAND_OUTPUT"]},
            "source_id": nullable(IDENTIFIER),
            "producer_row_id": nullable(HEX),
            "output_name": nullable(TOKEN),
            "expected_sha256": nullable(HEX),
            "reference_id": HEX,
        },
        [
            {
                "if": {"properties": {"kind": {"const": "SOURCE_LOCK_MEMBER"}}},
                "then": {"properties": {
                    "source_id": IDENTIFIER, "producer_row_id": NULL,
                    "output_name": NULL, "expected_sha256": HEX,
                }},
            },
            {
                "if": {"properties": {"kind": {"const": "PRIOR_COMMAND_OUTPUT"}}},
                "then": {"properties": {
                    "source_id": NULL, "producer_row_id": HEX,
                    "output_name": TOKEN, "expected_sha256": NULL,
                }},
            },
        ],
    )


def output_reference_schema() -> dict[str, Any]:
    return identity_schema(
        NAMES[2], "NativeRecipeOutputReferenceV1",
        "tetra.release.native-recipe-output-reference.v1", "reference_id",
        {
            "ordinal": {"type": "integer", "minimum": 0, "maximum": 4294967295},
            "name": TOKEN,
            "object_kind": TOKEN,
            "relative_path": {
                "type": "string",
                "pattern": "^(?!/)(?!.*(?:^|/)\\.\\.?(?:/|$))(?!.*\\x00).{1,4096}$",
            },
            "reference_id": HEX,
        },
    )


def command_row_schema() -> dict[str, Any]:
    return identity_schema(
        NAMES[3], "NativeRecipeCommandRowV3",
        "tetra.release.native-recipe-command-row.v3", "row_id",
        {
            "ordinal": {"type": "integer", "minimum": 0, "maximum": 4294967295},
            "phase": {"enum": ["PHASE_C", "NATIVE", "RUST", "GO", "LANE"]},
            "stage": TOKEN,
            "lane": nullable(TOKEN),
            "command_source_row_id": HEX,
            "executable": ref(NAMES[0]),
            "dependency_count": {"type": "integer", "minimum": 0, "maximum": 4294967295},
            "dependencies": {
                "type": "array", "items": HEX, "maxItems": 65535, "uniqueItems": True,
            },
            "input_count": {"type": "integer", "minimum": 0, "maximum": 4294967295},
            "inputs": {"type": "array", "items": ref(NAMES[1]), "maxItems": 65535},
            "output_count": {"type": "integer", "minimum": 1, "maximum": 4294967295},
            "outputs": {
                "type": "array", "items": ref(NAMES[2]), "minItems": 1,
                "maxItems": 65535,
            },
            "failure_class": TOKEN,
            "row_id": HEX,
        },
        [{
            "if": {"properties": {"phase": {"const": "LANE"}}},
            "then": {"properties": {"lane": TOKEN}},
            "else": {"properties": {"lane": NULL}},
        }],
    )


def test_row_schema() -> dict[str, Any]:
    return identity_schema(
        NAMES[4], "NativeRecipeTestRowV3",
        "tetra.release.native-recipe-test-row.v3", "row_id",
        {
            "ordinal": {"type": "integer", "minimum": 0, "maximum": 4294967295},
            "test_id": IDENTIFIER,
            "owner": TOKEN,
            "command_row_id": HEX,
            "input_count": {"type": "integer", "minimum": 1, "maximum": 4294967295},
            "inputs": {"type": "array", "items": HEX, "minItems": 1, "maxItems": 65535},
            "expected_exit": {"const": 0},
            "expected_output_count": {
                "type": "integer", "minimum": 1, "maximum": 4294967295,
            },
            "expected_outputs": {
                "type": "array", "items": TOKEN, "minItems": 1, "maxItems": 65535,
            },
            "failure_class": TOKEN,
            "row_id": HEX,
        },
    )


def recipe_schema(root: Path) -> dict[str, Any]:
    value = json.loads(
        (root / SCHEMA_ROOT / "native-bootstrap-recipe.v3.schema.json").read_bytes()
    )
    value["$id"] = SCHEMA_BASE + NAMES[5]
    value["title"] = "NativeBootstrapRecipeV4"
    value["$comment"] = (
        "Identity domain tetra.release.native-bootstrap-recipe.v4; outer ID "
        "key recipe_id; V16 separates immutable executable topology from "
        "runtime G0, source-lock, and prior-output bindings."
    )
    value["properties"]["schema"] = {"const": SCHEMA_BASE + NAMES[5]}
    value["properties"]["command_registry"] = {
        "$ref": NAMES[6]
    }
    value["properties"]["command_row_count"]["minimum"] = 1
    value["properties"]["command_rows"] = {
        "type": "array", "items": ref(NAMES[3]), "minItems": 1, "maxItems": 65535,
    }
    value["properties"]["test_row_count"]["minimum"] = 1
    value["properties"]["test_rows"] = {
        "type": "array", "items": ref(NAMES[4]), "minItems": 1, "maxItems": 65535,
    }
    return value


def registry_schema(root: Path) -> dict[str, Any]:
    value = json.loads(
        (
            root / SCHEMA_ROOT /
            "native-command-source-registry.v2.schema.json"
        ).read_bytes()
    )
    value["$id"] = SCHEMA_BASE + NAMES[6]
    value["title"] = "NativeCommandSourceRegistryV3"
    value["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v3; "
        "outer ID key registry_id; V16 advances recipe consumers to the "
        "nonempty executable topology without mutating V2."
    )
    value["properties"]["schema"] = {"const": SCHEMA_BASE + NAMES[6]}
    return value


def executable(kind: str, *, command_row: str | None = None,
               source_id: str | None = None, producer: str | None = None,
               output: str | None = None, sha256: str | None = None) -> dict[str, Any]:
    value = {
        "kind": kind,
        "command_source_row_id": command_row,
        "source_id": source_id,
        "producer_row_id": producer,
        "output_name": output,
        "expected_sha256": sha256,
    }
    return bind(
        "tetra.release.native-recipe-executable-reference.v1",
        value, "reference_id",
    )


def source_input(ordinal: int, source_id: str, source_sha: dict[str, str]) -> dict[str, Any]:
    return bind(
        "tetra.release.native-recipe-object-reference.v1",
        {
            "ordinal": ordinal, "object_kind": "SOURCE_ARTIFACT",
            "kind": "SOURCE_LOCK_MEMBER", "source_id": source_id,
            "producer_row_id": None, "output_name": None,
            "expected_sha256": source_sha[source_id],
        },
        "reference_id",
    )


def prior_input(ordinal: int, producer: str, output: str,
                object_kind: str = "BUILD_ARTIFACT") -> dict[str, Any]:
    return bind(
        "tetra.release.native-recipe-object-reference.v1",
        {
            "ordinal": ordinal, "object_kind": object_kind,
            "kind": "PRIOR_COMMAND_OUTPUT", "source_id": None,
            "producer_row_id": producer, "output_name": output,
            "expected_sha256": None,
        },
        "reference_id",
    )


def output_ref(ordinal: int, name: str, stage: str,
               object_kind: str = "BUILD_ARTIFACT") -> dict[str, Any]:
    return bind(
        "tetra.release.native-recipe-output-reference.v1",
        {
            "ordinal": ordinal, "name": name, "object_kind": object_kind,
            "relative_path": f"topology/{stage.lower().replace('_', '-')}/{name.lower()}",
        },
        "reference_id",
    )


def render_recipe(root: Path) -> dict[str, Any]:
    predecessor = json.loads((root / V3_RECIPE).read_bytes())
    registry = json.loads((root / V3_REGISTRY).read_bytes())
    build_row_id = next(
        row["row_id"] for row in registry["rows"]
        if row["executable_id"] == "build-native-bootstrap-capsule"
    )
    plan = predecessor["acquisition_plan"]
    source_sha = {row["source_id"]: row["sha256"] for row in plan["literal_rows"]}
    for rule in plan["derivation_rules"]:
        parameters = dict(parameter.split("=", 1) for parameter in rule["parameters"])
        if "output_source_id" in parameters and "output_sha256" in parameters:
            source_sha[parameters["output_source_id"]] = parameters["output_sha256"]
    rows: list[dict[str, Any]] = []
    by_stage: dict[str, dict[str, Any]] = {}

    def add(
        phase: str, stage: str, sources: tuple[str, ...] = (),
        dependencies: tuple[str, ...] = (), executable_stage: str | None = None,
        lane: str | None = None, output_name: str = "RESULT",
        object_kind: str = "BUILD_ARTIFACT",
    ) -> dict[str, Any]:
        dependency_rows = [by_stage[name] for name in dependencies]
        inputs = [
            source_input(index, source_id, source_sha)
            for index, source_id in enumerate(sources)
        ]
        dependency_input_base = len(inputs)
        inputs.extend(
            prior_input(
                dependency_input_base + index,
                row["row_id"],
                row["outputs"][0]["name"],
            )
            for index, row in enumerate(dependency_rows)
        )
        if executable_stage is None:
            executable_value = executable(
                "G0_COMMAND_SOURCE", command_row=build_row_id
            )
        else:
            producer = by_stage[executable_stage]
            executable_value = executable(
                "PRIOR_COMMAND_OUTPUT", producer=producer["row_id"],
                output=producer["outputs"][0]["name"],
            )
        value = {
            "ordinal": len(rows), "phase": phase, "stage": stage, "lane": lane,
            "command_source_row_id": build_row_id,
            "executable": executable_value,
            "dependency_count": len(dependency_rows),
            "dependencies": [row["row_id"] for row in dependency_rows],
            "input_count": len(inputs), "inputs": inputs,
            "output_count": 1,
            "outputs": [output_ref(0, output_name, stage, object_kind)],
            "failure_class": "NATIVE_BUILD_DAG_MISMATCH",
        }
        row = bind("tetra.release.native-recipe-command-row.v3", value, "row_id")
        rows.append(row)
        by_stage[stage] = row
        return row

    add("PHASE_C", "SEED_A_DEBIAN_SIGNED_CLOSURE",
        ("SL-DEBIAN-BOOKWORM-PACKAGES-AMD64",))
    add("PHASE_C", "SEED_B_LIVE_BOOTSTRAP_TO_GCC_10_5_0",
        ("SL-LIVE-BOOTSTRAP-9A268C4C",), ("SEED_A_DEBIAN_SIGNED_CLOSURE",))
    add("PHASE_C", "CONVERGE_GCC_16_1_BINUTILS_2_46_1_GLIBC_2_43",
        ("SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GLIBC-GIT-1C9988E"),
        ("SEED_B_LIVE_BOOTSTRAP_TO_GCC_10_5_0",), output_name="C_COMPILER")

    native = (
        ("LINUX_HEADERS", ("SL-LINUX-6_18_38",)),
        ("MATH_LIBS", ("SL-GMP-6_3", "SL-MPFR-4_2_2", "SL-MPC-1_3_1", "SL-ISL-0_27")),
        ("BINUTILS_BOOTSTRAP", ("SL-BINUTILS-2_46_1",)),
        ("GCC_BOOTSTRAP", ("SL-GCC-16_1",)),
        ("GCC_STAGE_COMPARE", ()),
        ("GLIBC", ("SL-GLIBC-GIT-1C9988E",)),
        ("FINAL_BINUTILS_GCC", ("SL-BINUTILS-2_46_1", "SL-GCC-16_1")),
        ("HOST_BUILD_TOOLS", (
            "SL-ZLIB-1_3_1", "SL-LIBFFI-3_7_1", "SL-PCRE2-10_47",
            "SL-PYTHON-3_14_6", "SL-MESON-1_11_2", "SL-CMAKE-4_3_4",
            "SL-NINJA-1_13_2", "SL-GLIB-2_88_2",
        )),
        ("QEMU_TCG", ("SL-QEMU-11_0_2",)),
    )
    previous = "CONVERGE_GCC_16_1_BINUTILS_2_46_1_GLIBC_2_43"
    for stage, sources in native:
        add("NATIVE", stage, sources, (previous,), executable_stage=previous,
            output_name="C_COMPILER" if stage in {"GCC_BOOTSTRAP", "FINAL_BINUTILS_GCC"} else "RESULT")
        previous = stage

    rust_sources = (
        ("MRUSTC_0_12_0", "SL-MRUSTC-0_12_0"),
        ("RUST_1_90_0", "SL-RUST-1_90_0"),
        ("RUST_1_91_1", "SL-RUST-1_91_1"),
        ("RUST_1_92_0", "SL-RUST-1_92_0"),
        ("RUST_1_93_1", "SL-RUST-1_93_1"),
        ("RUST_1_94_1", "SL-RUST-1_94_1"),
        ("RUST_1_95_0", "SL-RUST-1_95_0"),
        ("RUST_1_96_0", "SL-RUST-1_96_0"),
        ("RUST_1_97_1", "SL-RUST-1_97_1"),
    )
    previous = "FINAL_BINUTILS_GCC"
    for stage, source_id in rust_sources:
        add("RUST", stage, (source_id,), (previous,), executable_stage=previous,
            output_name="RUST_COMPILER", object_kind="COMPILER")
        previous = stage

    go_sources = (
        ("GO_1_4_MAINTAINED", "SL-GO-1_4-MAINTAINED"),
        ("GO_1_17_13", "SL-GO-1_17_13"),
        ("GO_1_20_14", "SL-GO-1_20_14"),
        ("GO_1_22_12", "SL-GO-1_22_12"),
        ("GO_1_24_6", "SL-GO-1_24_6"),
        ("GO_1_26_5", "SL-GO-1_26_5"),
    )
    previous = "FINAL_BINUTILS_GCC"
    for stage, source_id in go_sources:
        add("GO", stage, (source_id,), (previous,), executable_stage=previous,
            output_name="GO_COMPILER", object_kind="COMPILER")
        previous = stage

    lane_dependencies = {
        "GO_RELEASE_TOOLS": "GO_1_26_5",
        "TETRA_NATIVE": "FINAL_BINUTILS_GCC",
        "LINUX_TRACE_KERNEL_NATIVE": "QEMU_TCG",
        "SURFACE_HOST_NATIVE": "HOST_BUILD_TOOLS",
        "ACTOR_BROKER_NATIVE": "RUST_1_97_1",
    }
    lane_rows = predecessor["lane_rows"]
    lane_commands = []
    for lane_row in lane_rows:
        lane = lane_row["lane_kind"]
        dependency = lane_dependencies[lane]
        lane_commands.append(add(
            "LANE", "LANE_" + lane, tuple(lane_row["source_members"]),
            (dependency,), executable_stage=dependency, lane=lane,
            output_name="LANE_OUTPUT", object_kind="LANE_OUTPUT",
        ))

    add(
        "NATIVE", "INSTALL_DECLARED_OUTPUTS", (),
        (
            "FINAL_BINUTILS_GCC",
            *(row["stage"] for row in lane_commands),
        ),
        executable_stage="FINAL_BINUTILS_GCC", output_name="INSTALLED_MANIFEST",
        object_kind="MANIFEST",
    )

    tests = []
    for ordinal, row in enumerate(lane_commands):
        lane = row["lane"]
        value = {
            "ordinal": ordinal, "test_id": "lane-" + lane.lower().replace("_", "-"),
            "owner": "BUILD_NATIVE_BOOTSTRAP_CAPSULE",
            "command_row_id": row["row_id"], "input_count": 1,
            "inputs": [row["row_id"]], "expected_exit": 0,
            "expected_output_count": 1, "expected_outputs": ["LANE_OUTPUT"],
            "failure_class": "NATIVE_BUILD_DAG_MISMATCH",
        }
        tests.append(bind("tetra.release.native-recipe-test-row.v3", value, "row_id"))

    claims = [
        claim for claim in predecessor["nonclaims"]["claims"]
        if claim != "NO_COMPILER_BUILD"
    ]
    claims.append("STATIC_TOPOLOGY_NOT_RUNTIME_BINDING")
    value = dict(predecessor)
    value.pop("recipe_id")
    value.update({
        "schema": SCHEMA_BASE + NAMES[5],
        "decision_id": DECISION,
        "generation": 2,
        "command_registry": registry,
        "command_row_count": len(rows),
        "command_rows": rows,
        "test_row_count": len(tests),
        "test_rows": tests,
        "nonclaims": nonclaims(*claims),
    })
    return bind("tetra.release.native-bootstrap-recipe.v4", value, "recipe_id")


def render(root: Path) -> dict[Path, bytes]:
    schemas = (
        executable_reference_schema(),
        object_reference_schema(),
        output_reference_schema(),
        command_row_schema(),
        test_row_schema(),
        recipe_schema(root),
        registry_schema(root),
    )
    result = {
        SCHEMA_ROOT / name: canonical(value) + b"\n"
        for name, value in zip(NAMES, schemas, strict=True)
    }
    result[V4_RECIPE] = canonical(render_recipe(root))
    return result


def write_outputs(root: Path, outputs: dict[Path, bytes], check: bool) -> None:
    stale = []
    for relative, raw in outputs.items():
        target = root / relative
        if check:
            if not target.exists() or target.read_bytes() != raw:
                stale.append(relative.as_posix())
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        temporary = target.with_name(target.name + ".tmp")
        temporary.write_bytes(raw)
        os.replace(temporary, target)
    if stale:
        raise SystemExit("stale Native V16 recipe outputs: " + ", ".join(stale))


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    parser.add_argument("--root", type=Path, default=ROOT)
    args = parser.parse_args()
    outputs = render(args.root)
    write_outputs(args.root, outputs, args.check)
    for path, raw in outputs.items():
        print(path, len(raw))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
