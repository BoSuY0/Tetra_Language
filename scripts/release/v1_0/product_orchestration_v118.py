#!/usr/bin/env python3
"""Render V118 with executable V1-000A fd-only capture authority."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V118 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V117_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v117.py"
V117_POINTER = "docs/contracts/release/v1-authority-manifest.v117.json"
V117_POINTER_SHA256 = "5503375d0139cce5a58ace4b6393a988dccd9555fdbe7810d57a1d7e6a16a287"
V117_SOURCE_COMMIT = "dbd7eb7a0addc51e4c1e48ea82ecaad4f8823909"
SUCCESSOR_PATH = "docs/architecture/native_source_capture_execution_authority_successor_v1.md"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v16/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v16/source-amd"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v118"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v118"


def _load_v117_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v117_for_v118", V117_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V117 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V117 = _load_v117_module()
_BASE = _V117._BASE
_PHASE_PROJECTION = _V117._PHASE_PROJECTION
_DESCENDANTS = _V117._DESCENDANTS
V117_OUTPUT_ORDER = _V117.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v118.json",
    "docs/contracts/release/v1-roadmap-task-io.v118.json",
    "docs/contracts/release/v1-external-capabilities.v117.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v117.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v118.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v118.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v120.json",
    "docs/contracts/release/v1-roadmap-coverage.v118.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v117.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v118.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v117.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v116.json",
    "docs/plans/2026-08-26-tetra-v1-product-orchestration-v118-native-source-capture-execution-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v118.json",
    "docs/contracts/release/v1-authority-manifest.v118.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V117_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v117_actor_parity_campaign_authority_successor_test.py"
)
V118_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v118_native_source_capture_execution_authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V117_POINTER,
    "scripts/release/v1_0/product_orchestration_v117.py",
    "scripts/release/v1_0/validate-v1-roadmap-v117.py",
    V117_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v118.py",
    "scripts/release/v1_0/validate-v1-roadmap-v118.py",
    V118_TEST_PATH,
    SUCCESSOR_PATH,
    "docs/architecture/native_toolchain_capsule_v9.md",
    "docs/architecture/native_toolchain_capsule_v13.md",
    "docs/architecture/native_toolchain_capsule_v16.md",
    "docs/contracts/release/external-capability-receipt.v1.schema.json",
    "docs/release/v1_0/native-bootstrap-recipe.v4.json",
    "docs/release/v1_0/native-command-source-registry.v3.json",
    "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    "tools/cmd/capture-native-bootstrap-sources/main.go",
    "tools/cmd/capture-native-bootstrap-sources/main_test.go",
    "tools/cmd/verify-native-bootstrap-capture/main.go",
    "tools/cmd/verify-native-bootstrap-capture/main_test.go",
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
_PATH_REPLACEMENTS = dict(zip(V117_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

OLD_TDD_0 = [
    "go", "test", "-buildvcs=false", "./tools/internal/nativebootstrapcapture",
    "./tools/cmd/capture-native-bootstrap-sources", "./tools/cmd/verify-native-bootstrap-capture", "-count=1",
]
TDD_0 = [
    "go", "test", "-buildvcs=false", "./tools/cmd/capture-native-bootstrap-sources",
    "./tools/cmd/verify-native-bootstrap-capture", "./tools/cmd/run-native-bootstrap-source-capture",
    "./tools/internal/nativebootstrapverify", "-count=1",
]
OLD_TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/capture-native-bootstrap-sources/main.go",
    "--mode", "live", "--site", "intel", "--source-lock",
    "docs/release/v1_0/native-bootstrap-source-lock.v2.json", "--capability-receipt",
    "${TETRA_INTEL_CAPABILITY_RECEIPT}", "--authentication-matrix",
    "docs/release/v1_0/source-authentication-matrix.v1.json", "--ca-bundle",
    "${TETRA_FROZEN_CA_BUNDLE}", "--cas-root", "${TETRA_INTEL_STAGE}/cas",
    "--out", "${TETRA_INTEL_STAGE}/capture.json",
]
TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_I", "--capability-receipt",
    "${TETRA_INTEL_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", "reports/v1_0/provenance/native-toolchain-v16/source-intel",
]
OLD_TDD_2 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/capture-native-bootstrap-sources/main.go",
    "--mode", "live", "--site", "amd", "--source-lock",
    "docs/release/v1_0/native-bootstrap-source-lock.v2.json", "--capability-receipt",
    "${TETRA_AMD_CAPABILITY_RECEIPT}", "--authentication-matrix",
    "docs/release/v1_0/source-authentication-matrix.v1.json", "--ca-bundle",
    "${TETRA_FROZEN_CA_BUNDLE}", "--cas-root", "${TETRA_AMD_STAGE}/cas",
    "--out", "${TETRA_AMD_STAGE}/capture.json",
]
TDD_2 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_A", "--capability-receipt",
    "${TETRA_AMD_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", "reports/v1_0/provenance/native-toolchain-v16/source-amd",
]
OLD_TDD_3 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/verify-native-bootstrap-capture/main.go",
    "--source-lock", "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
    "--intel", "${TETRA_INTEL_STAGE}/capture.json", "--amd", "${TETRA_AMD_STAGE}/capture.json",
    "--out", "${TETRA_REPORT}/native-bootstrap-pair-verdict.json",
]
TDD_3 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "verify-pair", "--intel-root", "reports/v1_0/provenance/native-toolchain-v16/source-intel",
    "--amd-root", "reports/v1_0/provenance/native-toolchain-v16/source-amd",
]
OLD_FOCUSED = [
    "go test -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources/main.go ./tools/cmd/verify-native-bootstrap-capture/main.go -count=1",
    "go run -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources/main.go --site intel --network exact-source-lock --out <intel-stage>",
    "go run -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources/main.go --site amd --network exact-source-lock --out <amd-stage>",
    "go run -buildvcs=false ./tools/cmd/verify-native-bootstrap-capture/main.go --intel <intel-stage> --amd <amd-stage> --out <report>",
]
FOCUSED = [
    "go test -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources ./tools/cmd/verify-native-bootstrap-capture ./tools/cmd/run-native-bootstrap-source-capture ./tools/internal/nativebootstrapverify -count=1",
    "go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_I --capability-receipt <intel-receipt> --keyring <debian-keyring> --output-root reports/v1_0/provenance/native-toolchain-v16/source-intel",
    "go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_A --capability-receipt <amd-receipt> --keyring <debian-keyring> --output-root reports/v1_0/provenance/native-toolchain-v16/source-amd",
    "go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture verify-pair --intel-root reports/v1_0/provenance/native-toolchain-v16/source-intel --amd-root reports/v1_0/provenance/native-toolchain-v16/source-amd",
]

REPAIR_ROWS_SHA256 = "855c6938faf3ad8c3d5a932aea74f6b713608047f87571e6efe0001059d1905a"
SOURCE_PATH_SET_SHA256 = "fd051514f81fae9019d3ee500658e76e498da7eeb2312f564b7ce5ced54d4efa"
JOURNAL = ".product-orchestration-v118-transaction.json"
_V117_GENERATION_CACHE: dict[str, Any] | None = None
_V117_GENERATION_ROOT: Path | None = None
_V118_GENERATION_CACHE: dict[str, Any] | None = None
_V118_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V117._json_bytes(value, canonical=canonical)


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "tdd.0.argv_sha256", _constant_digest(OLD_TDD_0), _constant_digest(TDD_0)),
        (TASK_ID, "tdd.1.argv_sha256", _constant_digest(OLD_TDD_1), _constant_digest(TDD_1)),
        (TASK_ID, "tdd.2.argv_sha256", _constant_digest(OLD_TDD_2), _constant_digest(TDD_2)),
        (TASK_ID, "tdd.3.argv_sha256", _constant_digest(OLD_TDD_3), _constant_digest(TDD_3)),
        (TASK_ID, "task_graph.focused_sha256", _constant_digest(OLD_FOCUSED), _constant_digest(FOCUSED)),
        (TASK_ID, "capture_transport", "PATH_FLAGS_AND_PROXY_PROFILE", "FD_ONLY_V9_V16_PROFILE"),
        (TASK_ID, "capture_input_fds", "ABSENT", "RECIPE_3_CA_4_KEYRING_5"),
        (TASK_ID, "capture_output_fds", "ABSENT", "CAS_6_RECEIPT_7_RESPONSE_SET_8"),
        (TASK_ID, "verify_fd_profile", "PATH_FLAGS", "INTEL_3_AMD_4_RECIPE_5_CAS_6_7_OUTPUTS_8_11"),
        (TASK_ID, "capability_fixture_policy", "GENERIC_ONLY", "REAL_CURRENT_NON_FIXTURE_ONLY"),
        (TASK_ID, "capability_independence", "UNBOUND_PAIR", "DISTINCT_LEASE_ATTEMPT_DOMAIN"),
        (TASK_ID, "capability_network_policy", "PROXY_ONLY", "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1"),
        (TASK_ID, "recipe", "SOURCE_LOCK_V2_INPUT", "NATIVE_BOOTSTRAP_RECIPE_V4_INPUT"),
        (TASK_ID, "ca_bundle", "CALLER_SELECTED_PATH", "WK_EXE_06_FROZEN_MEMBER"),
        (TASK_ID, "debian_keyring", "UNBOUND_PATH", "EXACT_SHA256_AND_SIZE"),
        (TASK_ID, "evidence_tree", "LEGACY_FLAT_RECEIPTS", "V16_TWO_SITE_TREES_PLUS_FINAL_LOCK"),
        (TASK_ID, "runner_source", "ABSENT", RUNNER_PATH),
        (TASK_ID, "invalidation_root", "IMPLEMENTATION", "EVIDENCE"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v118-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V118 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V118 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-execution-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-EXECUTION-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V117_POINTER}", f"predecessor_sha256={V117_POINTER_SHA256}",
        f"predecessor_source_commit={V117_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "distinct_lease_attempt_independence_domains=REQUIRED",
        "recipe=docs/release/v1_0/native-bootstrap-recipe.v4.json",
        "recipe_sha256=af8cf55cb148414908613ac07e229a0cc3e0af7629df0e565bd66e21f222e507",
        "command_registry=docs/release/v1_0/native-command-source-registry.v3.json",
        "command_registry_sha256=b6b2d92818cb69eed695f1991acdb52f50bdbfe60a3ef7abefb5aa1b72aab11c",
        "ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem",
        "ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
        "debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017",
        "external_publication=NOT_AUTHORIZED", f"source_path_count={len(SOURCE_PATHS)}",
        f"source_path_set_sha256={SOURCE_PATH_SET_SHA256}", f"repair_row_count={len(REPAIR_ROWS)}",
        f"repair_row_set_sha256={REPAIR_ROWS_SHA256}", "",
    ))


def _repair_rows_projection() -> str:
    return "".join("|".join(row) + "\n" for row in REPAIR_ROWS)


def _decision_text() -> str:
    return (
        "# Native source capture execution authority successor\n\n"
        "V118 preserves immutable V117.\n"
        "It replaces the stale path-based V1-000A capture commands with the active V9/V16 fd-only\n"
        "producer and verifier routes.\n"
        "The manifest-bound launcher validates two real, current, non-fixture site receipts before it\n"
        "creates sealed input descriptors.\n"
        "The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,\n"
        "ambient trust store, or retry.\n"
        "The two site receipts must bind distinct lease, attempt, and independence-domain identities.\n"
        "V1-000A evidence is the invalidation root and waits for the two external site receipts.\n"
        "No fixture is promotion evidence.\nNo external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_EXECUTION_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_EXECUTION_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_EXECUTION_REPAIR_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_EXECUTION_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V118 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V118 decision bytes differ from renderer")


def validate_v117_snapshot(root: Path) -> None:
    global _V117_GENERATION_CACHE, _V117_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V117_POINTER).read_bytes()).hexdigest() != V117_POINTER_SHA256:
        raise ValidationFailure("immutable Product V117 predecessor drift")
    if _V117_GENERATION_CACHE is None or _V117_GENERATION_ROOT != root:
        generation = _V117.load_generation(root)
        _V117.validate_generation(root, generation)
        _V117_GENERATION_CACHE, _V117_GENERATION_ROOT = generation, root


def load_v117_generation(root: Path) -> dict[str, Any]:
    validate_v117_snapshot(root)
    if _V117_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V117 predecessor is absent")
    return copy.deepcopy(_V117_GENERATION_CACHE)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value): value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)): value[index] = _replace(value[index])
        return value
    if not isinstance(value, str): return value
    for old, new in _PATH_REPLACEMENTS.items(): value = value.replace(old, new)
    for old, new in (
        ("product-orchestration-v117", "product-orchestration-v118"),
        ("tetra.v1.roadmap.task-graph.v117", "tetra.v1.roadmap.task-graph.v118"),
        ("tetra.v1.roadmap.task-io.v117", "tetra.v1.roadmap.task-io.v118"),
        ("tetra.v1.external-capabilities.v116", "tetra.v1.external-capabilities.v117"),
        ("tetra.v1.roadmap.evidence-contracts.v116", "tetra.v1.roadmap.evidence-contracts.v117"),
        ("tetra.v1.roadmap.proof-registry.v117", "tetra.v1.roadmap.proof-registry.v118"),
        ("tetra.v1.roadmap.proof-case-manifest.v117", "tetra.v1.roadmap.proof-case-manifest.v118"),
        ("tetra.v1.roadmap.proof-cases.v117", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v119", "tetra.v1.invalidation-graph.v120"),
        ("tetra.v1.roadmap.coverage.v117", "tetra.v1.roadmap.coverage.v118"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v116", "tetra.v1.roadmap.local-output-contract-catalog.v117"),
        ("tetra.v1.roadmap-authority-registry.v117", "tetra.v1.roadmap-authority-registry.v118"),
        ("tetra.v1.roadmap.output-content-registry.v116", "tetra.v1.roadmap.output-content-registry.v117"),
        ("tetra.v1.roadmap.generation-closure.v115", "tetra.v1.roadmap.generation-closure.v116"),
        ("tetra.v1.authority-manifest.v117", "tetra.v1.authority-manifest.v118"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v118"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v118", "task_io": "tetra.v1.roadmap.task-io.v118",
        "capabilities": "tetra.v1.external-capabilities.v117", "evidence": "tetra.v1.roadmap.evidence-contracts.v117",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v118", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v118",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v117",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v118"})


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    repairs = {
        "V1-000A.tdd.0": (OLD_TDD_0, TDD_0, []),
        "V1-000A.tdd.1": (OLD_TDD_1, TDD_1, ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"]),
        "V1-000A.tdd.2": (OLD_TDD_2, TDD_2, ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"]),
        "V1-000A.tdd.3": (OLD_TDD_3, TDD_3, []),
    }
    for command_id, (old, new, environment) in repairs.items():
        command = next(row for row in task["commands"] if row["id"] == command_id)
        if command["argv"] != old: raise ValidationFailure(f"V118 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The HOST_I V16 source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The HOST_A V16 source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind the exact recipe, registry, no-proxy network policy and credential/repository absence proofs.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock and pair-validation artifacts only after both candidate locks and CAS roots agree.",
        "No fixture, legacy path grammar, proxy, credential, repository mount, ambient trust root, second DNS resolution or retry is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "proxy-only" not in detail["implement"][2]:
        raise ValidationFailure("V118 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (RUNNER_PATH, RUNNER_TEST_PATH, "docs/release/v1_0/native-bootstrap-recipe.v4.json", "docs/release/v1_0/native-command-source-registry.v3.json", "tools/roadmapexec/capsule/ca/ca-bundle.pem"):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2 and the exact V16 recipe/registry. "
        "Acquire two real current CAP-NATIVE-SOURCE-CAPTURE-V1 receipts for HOST_I and HOST_A with distinct lease, attempt and independence-domain identities. "
        "Use direct anonymous HTTPS with no proxy. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, creates sealed recipe/CA/keyring fds 3/4/5, and invokes the registered capture producer with CAS/receipt/response outputs on fds 6/7/8. "
        "After both site trees exist, invoke the independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not use the legacy path-based capture grammar, a fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable mirror, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both real independent site trees bind exact V9/V16 fd-only capture objects, capability receipts and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "proxy-only" not in capability["dispatch_requirement"]:
        raise ValidationFailure("V118 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V16 recipe, registry, frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; no retry or receipt replay",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V16 fd-only recipe and command-registry preimage",
        "receipt_binding": [
            "site_id", "independence_domain", "destination_set_sha256", "recipe_id",
            "command_registry_id", "network_policy", "credential_absence_proof",
            "repository_absence_proof", "single_dns_resolution",
        ],
        "invalidation": [
            "lease-expiry-or-replay", "site-or-independence-domain-alias", "recipe-registry-or-destination-drift",
            "dns-or-redirect-retry", "credential-repository-proxy-or-trust-policy-drift", "fixture-receipt",
        ],
    })


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    return {
        "schema": SCOPED_SCHEMA, "product_task_count": 1, "bootstrap_task_count": 0,
        "unified_task_count": 1, "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v118", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_EXECUTION_AUTHORITY_SUCCESSOR_V1", "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_STALE_PATH_GRAMMAR_AND_PROXY_CAPABILITY_PROFILE",
        "observed_failure_codes": ["NATIVE_SCHEMA_MISMATCH", "CAPABILITY_PROFILE_MISMATCH", "CAPTURE_COMMAND_UNAVAILABLE", "PAIR_VERIFIER_COMMAND_UNAVAILABLE"],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["V1-000A.tdd.0", "V1-000A.tdd.1", "V1-000A.tdd.2", "V1-000A.tdd.3"],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V117_SOURCE_COMMIT,
        "predecessor_authority_sha256": V117_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "LEGACY_PATH_FLAGS_TO_V9_V16_FD_ONLY_LAUNCHER",
        "capability_profile_change": "PROXY_ONLY_TO_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "pair_independence_change": "DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": ["v1_000a_tdd_argv", "v1_000a_focused_commands", "v1_000a_capability_profile", "v1_000a_fd_transport", "v1_000a_evidence_requirements", "transition_waiting_external_capability"],
        "repair_row_count": len(REPAIR_ROWS), "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "waiting_external_capability_ids": [CAPABILITY_ID], "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True, "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False, "invalidated_phase_ids": invalidated, "invalidated_phase_count": len(invalidated),
    }


def _validate_source_semantics(root: Path) -> None:
    expected = {
        "docs/release/v1_0/native-bootstrap-recipe.v4.json": "af8cf55cb148414908613ac07e229a0cc3e0af7629df0e565bd66e21f222e507",
        "docs/release/v1_0/native-command-source-registry.v3.json": "b6b2d92818cb69eed695f1991acdb52f50bdbfe60a3ef7abefb5aa1b72aab11c",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V118 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in ("DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11", "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT"):
        if fragment not in runner: raise ValidationFailure(f"V118 launcher semantics drift: {fragment}")


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v117_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V118 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v120", "generation": "product-orchestration-v118",
        "phase_nodes": nodes, "phase_edges": edges, "phase_topological_order": order,
        "phase_node_count": len(nodes), "phase_edge_count": len(edges), "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(root, invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100", "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": list(SOURCE_PHASE_IDS), "authority_repair_waiting_external_capability_ids": [CAPABILITY_ID],
        "predecessor_authority_sha256": V117_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V118_GENERATION_CACHE, _V118_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V118_GENERATION_CACHE is None or _V118_GENERATION_ROOT != root:
        _V118_GENERATION_CACHE, _V118_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V118_GENERATION_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = json.loads((root / ACTIVE_POINTER).read_bytes())
    return {
        "generation": manifest["generation"], "task_graph": json.loads((root / OUTPUT_ORDER[0]).read_bytes()),
        "task_io": json.loads((root / OUTPUT_ORDER[1]).read_bytes()), "capabilities": json.loads((root / OUTPUT_ORDER[2]).read_bytes()),
        "evidence": json.loads((root / OUTPUT_ORDER[3]).read_bytes()), "proof_modules": json.loads((root / OUTPUT_ORDER[4]).read_bytes()),
        "proof_cases": json.loads((root / OUTPUT_ORDER[5]).read_bytes()), "invalidation": json.loads((root / OUTPUT_ORDER[6]).read_bytes()),
        "coverage": json.loads((root / OUTPUT_ORDER[7]).read_bytes()), "local_output_catalog": json.loads((root / OUTPUT_ORDER[8]).read_bytes()),
        "scoped_proof_cases": json.loads((root / SCOPED_PROOF_CASES_PATH).read_bytes()), "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"], "promotion_policy": manifest["promotion_policy"],
    }


def _validate_repair(root: Path, generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"]); commands = {row["id"]: row for row in task["commands"]}
    for command_id, argv in {"V1-000A.tdd.0": TDD_0, "V1-000A.tdd.1": TDD_1, "V1-000A.tdd.2": TDD_2, "V1-000A.tdd.3": TDD_3}.items():
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V118 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V118 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "legacy path-based" not in detail["forbidden"] or "fd-only" not in detail["done"]:
        raise ValidationFailure("V118 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V118 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID]:
        raise ValidationFailure("V118 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V118 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V118 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V118 {key} digest closure drift")
    predecessor = load_v117_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V118 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v117_snapshot(root)
    if generation.get("generation") != "product-orchestration-v118": raise ValidationFailure("V118 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v118", "task_io": "tetra.v1.roadmap.task-io.v118",
        "capabilities": "tetra.v1.external-capabilities.v117", "evidence": "tetra.v1.roadmap.evidence-contracts.v117",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v118", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v118", "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v117",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v118":
            raise ValidationFailure(f"V118 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v120" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V118 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v118" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V118 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V118 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"]["invalidated_phase_ids"]
    return {
        "ready_phase_count": 0, "next_ready_phase": NEXT_READY_PHASE, "repository_local_phase_ids": [],
        "waiting_external_capability_ids": [CAPABILITY_ID], "proof_ref_mismatch_count": 0,
        "selector_identity_mismatch_count": 0, "expanded_proof_case_count": generation["proof_cases"]["expanded_case_count"],
        "repair_row_count": len(REPAIR_ROWS), "invalidated_phase_count": len(invalidated), "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS), "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V118 native source capture execution repair\n\n"
        "V118 preserves immutable V117.\nThe V1-000A capture and pair-verification commands now use the active V9/V16 fd profiles.\n"
        "The exact recipe, registry, CA bundle and Debian keyring identities are frozen.\n"
        "Two real current non-fixture site receipts with distinct independence identities remain mandatory.\n"
        "V1-000A evidence waits for that external capability.\nNo external publication is authorized.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root); validate_generation(root, generation); values: dict[str, bytes] = {}
    keys = ("task_graph", "task_io", "capabilities", "evidence", "proof_modules", "proof_cases", "invalidation", "coverage", "local_output_catalog")
    for index, key in enumerate(keys): values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v118", "generation": "product-orchestration-v118", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v117", "generation": "product-orchestration-v118", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v116", "generation": "product-orchestration-v118", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v118\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v118", "manifest_version": 118, "generation": "product-orchestration-v118", "active": True,
        "predecessor": {"path": V117_POINTER, "sha256": V117_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V118 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V118 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V118 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V118 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _V117._matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V118 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V118 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v118-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _V117._matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V118 member differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation); journal.unlink()
        return {"mode": "write", "status": "published", "output_count": output_count, "generation_sha256": generation_sha256}
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path); destination = root / path; backup = backups / str(index)
            if backup.exists(): os.replace(backup, destination)
            elif destination.exists(): destination.unlink()
        if journal.exists(): journal.unlink()
        raise
    finally: shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Product Orchestration V118 native source-capture execution renderer")
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v118: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
