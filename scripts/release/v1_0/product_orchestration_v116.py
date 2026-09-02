#!/usr/bin/env python3
"""Render V116 with current remote-entry commands and relation race closure."""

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
    """The V116 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V115_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v115.py"
V115_POINTER = "docs/contracts/release/v1-authority-manifest.v115.json"
V115_POINTER_SHA256 = (
    "9ca0be5cdf62b6df4f563f6ed2fd49a3f81a9f915fea217a73cca3aebe463ca4"
)
V115_SOURCE_COMMIT = "16da12bac98db180080b52142c131f623d86da10"
SUCCESSOR_PATH = "docs/architecture/remote_relation_authority_successor_v1.md"
SOURCE_PHASE_IDS = (
    "V1-067#implementation",
    "V1-073A#implementation",
    "V1-073E#implementation",
    "V1-073R#implementation",
)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = "V1-000A#implementation"
AFFECTED_TASK_IDS = (
    "V1-067",
    "V1-073A",
    "V1-073E",
    "V1-073R",
)
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v116"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v116"
V115_OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v115.json",
    "docs/contracts/release/v1-roadmap-task-io.v115.json",
    "docs/contracts/release/v1-external-capabilities.v114.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v114.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v115.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v115.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v117.json",
    "docs/contracts/release/v1-roadmap-coverage.v115.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v114.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v115.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v114.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v113.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v115-"
        "ci-ingress-line-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v115.json",
    V115_POINTER,
)
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v116.json",
    "docs/contracts/release/v1-roadmap-task-io.v116.json",
    "docs/contracts/release/v1-external-capabilities.v115.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v115.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v116.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v116.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v118.json",
    "docs/contracts/release/v1-roadmap-coverage.v116.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v115.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v116.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v115.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v114.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v116-"
        "remote-relation-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v116.json",
    "docs/contracts/release/v1-authority-manifest.v116.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V115_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v115_ci_ingress_line_authority_successor_test.py"
)
V116_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v116_remote_relation_authority_successor_test.py"
)
FOUNDATION_TEST_PATH = (
    "compiler/internal/semantics/remoteclosure/foundation_v1_test.go"
)
REMOTE_CLOSURE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "remote_entry_executable_closure_contract_test.go"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V115_POINTER,
            "scripts/release/v1_0/product_orchestration_v115.py",
            "scripts/release/v1_0/validate-v1-roadmap-v115.py",
            V115_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v116.py",
            "scripts/release/v1_0/validate-v1-roadmap-v116.py",
            V116_TEST_PATH,
            SUCCESSOR_PATH,
            "compiler/internal/actorsrt/relations_v1.go",
            "compiler/internal/actorsrt/relations_v1_test.go",
            "compiler/internal/actorsrt/remote_monitor_v1.go",
            "compiler/internal/semantics/remoteclosure/cmd/p74-authority/main.go",
            "compiler/internal/semantics/remoteclosure/vm_v1_test.go",
            "tools/cmd/p74-authority/main.go",
            FOUNDATION_TEST_PATH,
            REMOTE_CLOSURE_TEST_PATH,
        )
    )
)

V1_073A_OLD_TDD_0 = [
    "python3",
    "scripts/release/v1_0/validate-remote-semantic-contracts.py",
    "--contract-foundation-only",
]
V1_073A_TDD_0 = [
    "go", "test", "-buildvcs=false",
    "./compiler/internal/semantics/remoteclosure",
    "-run", "RemoteEntryContractFoundation$", "-count=1",
]
V1_073A_OLD_TDD_1 = [
    "go", "test", "-buildvcs=false", "./tools/scriptstest/release_v10",
    "-run", "RemoteEntryContractFoundation", "-count=1",
]
V1_073A_TDD_1 = [
    "go", "test", "-buildvcs=false",
    "./compiler/internal/semantics/remoteclosure",
    "-run", "RemoteEntryContractFoundationRejectsMutations", "-count=1",
]
V1_073A_OLD_FOCUSED = [
    "python3 scripts/release/v1_0/validate-remote-semantic-contracts.py --contract-foundation-only",
    "go test -buildvcs=false ./tools/scriptstest/release_v10 -run 'RemoteEntryContractFoundation' -count=1",
]
V1_073A_FOCUSED = [
    "go test -buildvcs=false ./compiler/internal/semantics/remoteclosure -run 'RemoteEntryContractFoundation$' -count=1",
    "go test -buildvcs=false ./compiler/internal/semantics/remoteclosure -run 'RemoteEntryContractFoundationRejectsMutations' -count=1",
]
V1_073E_OLD_TDD_0 = [
    "python3",
    "scripts/release/v1_0/validate-remote-semantic-contracts.py",
]
V1_073E_TDD_0 = [
    "go", "test", "-buildvcs=false",
    "./compiler/internal/semantics/remoteclosure",
    "-run", "FrozenCorpusExecutesCompletely|FixtureSchemaRejectsMissingPositive",
    "-count=1",
]
V1_073E_OLD_TDD_1 = [
    "go", "test", "-buildvcs=false", "./tools/scriptstest/release_v10",
    "-run", "RemoteEntryExecutableClosure", "-count=1",
]
V1_073E_TDD_1 = [
    "go", "test", "-buildvcs=false", "./tools/scriptstest/release_v10",
    "-run",
    (
        "RemoteClosureEnvelopeAndReceipts|RemoteRegistrySemanticValidator|"
        "RemoteClosureProductClosesReviewedGrammar|RemoteClosureProfileDigestReproduces"
    ),
    "-count=1",
]
V1_073E_OLD_INTEGRATION_0 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/p74-authority", "verify",
    "--root", "${TETRA_INTEGRATION_ROOT}",
    "--manifest", "docs/contracts/actors/remote-entry-causal-manifest.v1.json",
    "--fixtures", "docs/contracts/actors/remote-semantic-execution-fixtures.v1.json",
    "--out", "${TETRA_EVIDENCE_ROOT}/actors/remote-entry-executable-closure-v1",
]
V1_073E_INTEGRATION_0 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/p74-authority", "verify",
    "--go-only", "--root", "${TETRA_INTEGRATION_ROOT}",
    "--fixtures", "docs/contracts/actors/remote-semantic-execution-fixtures.v1.json",
    "--out", "${TETRA_EVIDENCE_ROOT}/actors/remote-entry-executable-closure-v1",
]
V1_073E_OLD_FOCUSED = [
    "python3 scripts/release/v1_0/validate-remote-semantic-contracts.py",
    "go test -buildvcs=false ./tools/scriptstest/release_v10 -run 'RemoteEntryExecutableClosure' -count=1",
]
V1_073E_FOCUSED = [
    "go test -buildvcs=false ./compiler/internal/semantics/remoteclosure -run 'FrozenCorpusExecutesCompletely|FixtureSchemaRejectsMissingPositive' -count=1",
    (
        "go test -buildvcs=false ./tools/scriptstest/release_v10 -run '"
        "RemoteClosureEnvelopeAndReceipts|RemoteRegistrySemanticValidator|"
        "RemoteClosureProductClosesReviewedGrammar|RemoteClosureProfileDigestReproduces' "
        "-count=1"
    ),
]
SOURCE_DIGEST_REPAIRS = (
    (
        "V1-067",
        "compiler/internal/actorsrt/relations_v1.go",
        "b1b4c0285920084b63fda3c475e26520aab6fe5c7eae0de72299c86ee9eac681",
        "8c5d77434b293a463018896ae0a63659043c67ff009281ab563829379126d243",
    ),
    (
        "V1-073R",
        "compiler/internal/actorsrt/remote_monitor_v1.go",
        "d0a3ae2d62a7d8b4eebb246eac252bd0f3812b7534eb6691e4860bbaa8764031",
        "5d8b1d120d94fdefb4a9398861790c376026acd0b06c7a7085af1e31600f61ba",
    ),
)
REPAIR_ROWS_SHA256 = (
    "6c32a0efe333fc53f4eeabda386b1a8f2e3106cfa75bb58b97c20aabd443c8a6"
)
SOURCE_PATH_SET_SHA256 = (
    "c84a802396fa1dbdd5db3e6b3d438b0e8511c08eb10dedb6d0993ae94ed7a3fc"
)
JOURNAL = ".product-orchestration-v116-transaction.json"


def _load_v115_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v115_for_v116", V115_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V115 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V115 = _load_v115_module()
_BASE = _V115._BASE
_PHASE_PROJECTION = _V115._PHASE_PROJECTION
_DESCENDANTS = _V115._DESCENDANTS
_PATH_REPLACEMENTS = dict(zip(V115_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V115_GENERATION_CACHE: dict[str, Any] | None = None
_V115_GENERATION_ROOT: Path | None = None
_V116_GENERATION_CACHE: dict[str, Any] | None = None
_V116_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V115._json_bytes(value, canonical=canonical)


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(
        json.dumps(
            value,
            ensure_ascii=False,
            separators=(",", ":"),
            sort_keys=True,
        ).encode("utf-8")
    ).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = [
        (task_id, f"source[{path}].sha256", old, new)
        for task_id, path, old, new in SOURCE_DIGEST_REPAIRS
    ]
    rows.extend(
        (
            (
                "V1-073A",
                "tdd.0.argv_sha256",
                _constant_digest(V1_073A_OLD_TDD_0),
                _constant_digest(V1_073A_TDD_0),
            ),
            (
                "V1-073A",
                "tdd.1.argv_sha256",
                _constant_digest(V1_073A_OLD_TDD_1),
                _constant_digest(V1_073A_TDD_1),
            ),
            (
                "V1-073A",
                "task_graph.focused_sha256",
                _constant_digest(V1_073A_OLD_FOCUSED),
                _constant_digest(V1_073A_FOCUSED),
            ),
            (
                "V1-073A",
                "task_graph.files.foundation_authority_test",
                "ABSENT",
                _constant_digest(("E:" + FOUNDATION_TEST_PATH,)),
            ),
            (
                "V1-073E",
                "tdd.0.argv_sha256",
                _constant_digest(V1_073E_OLD_TDD_0),
                _constant_digest(V1_073E_TDD_0),
            ),
            (
                "V1-073E",
                "tdd.1.argv_sha256",
                _constant_digest(V1_073E_OLD_TDD_1),
                _constant_digest(V1_073E_TDD_1),
            ),
            (
                "V1-073E",
                "integration.0.argv_sha256",
                _constant_digest(V1_073E_OLD_INTEGRATION_0),
                _constant_digest(V1_073E_INTEGRATION_0),
            ),
            (
                "V1-073E",
                "task_graph.focused_sha256",
                _constant_digest(V1_073E_OLD_FOCUSED),
                _constant_digest(V1_073E_FOCUSED),
            ),
        )
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    raw = "".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()
    return hashlib.sha256(raw).hexdigest()


def _path_set_digest() -> str:
    raw = "".join(path + "\n" for path in SOURCE_PATHS).encode()
    return hashlib.sha256(raw).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v116-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode())
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V116 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V116 source inventory has duplicate paths")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path
            or "\\" in path
            or pure.is_absolute()
            or ".." in pure.parts
            or str(pure) != path
            or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V116 source path is invalid: {path}")


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V116 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.remote-relation-authority-successor.v1",
            "decision=ADR-REMOTE-RELATION-AUTHORITY-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V115_POINTER}",
            f"predecessor_sha256={V115_POINTER_SHA256}",
            f"predecessor_source_commit={V115_SOURCE_COMMIT}",
            f"root_phases={','.join(SOURCE_PHASE_IDS)}",
            f"next_ready_phase={NEXT_READY_PHASE}",
            "remote_foundation_validator=CURRENT_GO_AUTHORITY_TESTS",
            "remote_executable_verifier=GO_ONLY_WITHOUT_RETIRED_MANIFEST",
            "relation_terminal_owner=CONTROL_CAS_BEFORE_RECORD_READ",
            "relation_race_test=GO_RACE_REQUIRED",
            "external_publication=NOT_AUTHORIZED",
            f"source_path_count={len(SOURCE_PATHS)}",
            f"source_path_set_sha256={SOURCE_PATH_SET_SHA256}",
            f"repair_row_count={len(REPAIR_ROWS)}",
            f"repair_row_set_sha256={REPAIR_ROWS_SHA256}",
            "",
        )
    )


def _repair_rows_projection() -> str:
    return "".join("|".join(row) + "\n" for row in REPAIR_ROWS)


def _decision_text() -> str:
    return (
        "# Remote-entry command and relation control authority successor\n\n"
        "V116 preserves immutable V115.\n"
        "It replaces two retired or empty remote-entry test routes.\n"
        "It invokes the active P74 verifier in Go-only mode without a retired manifest.\n"
        "It claims monitor terminal control before reading mutable record fields.\n"
        "The focused relation race test is mandatory.\n"
        "V1-067, V1-073A, V1-073E, and V1-073R implementation are the roots.\n"
        "V1-000A remains the next repository-local phase.\n"
        "No external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_REMOTE_RELATION_AUTHORITY_SUCCESSOR_V1 -->\n"
        "```text\n"
        + _normative_projection()
        + "```\n"
        "<!-- END TETRA_V1_REMOTE_RELATION_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_REMOTE_RELATION_REPAIR_ROWS_V1 -->\n"
        "```text\n"
        + _repair_rows_projection()
        + "```\n"
        "<!-- END TETRA_V1_REMOTE_RELATION_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V116 repair-row digest drift")
    if _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V116 source path-set digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V116 decision bytes differ from the renderer")
    if _extract_projection(
        text, "TETRA_V1_REMOTE_RELATION_AUTHORITY_SUCCESSOR_V1"
    ) != _normative_projection():
        raise ValidationFailure("V116 normative projection drift")
    if _extract_projection(
        text, "TETRA_V1_REMOTE_RELATION_REPAIR_ROWS_V1"
    ) != _repair_rows_projection():
        raise ValidationFailure("V116 repair-row projection drift")


def validate_v115_snapshot(root: Path) -> None:
    global _V115_GENERATION_CACHE, _V115_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V115_POINTER).read_bytes()).hexdigest() != (
        V115_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V115 predecessor drift")
    if _V115_GENERATION_CACHE is not None and _V115_GENERATION_ROOT == root:
        return
    generation = _V115.load_generation(root)
    _V115.validate_generation(root, generation)
    _V115_GENERATION_CACHE = generation
    _V115_GENERATION_ROOT = root


def load_v115_generation(root: Path) -> dict[str, Any]:
    validate_v115_snapshot(root)
    if _V115_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V115 predecessor is absent")
    return copy.deepcopy(_V115_GENERATION_CACHE)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value):
            value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)):
            value[index] = _replace(value[index])
        return value
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    replacements = (
        ("product-orchestration-v115", "product-orchestration-v116"),
        ("tetra.v1.roadmap.task-graph.v115", "tetra.v1.roadmap.task-graph.v116"),
        ("tetra.v1.roadmap.task-io.v115", "tetra.v1.roadmap.task-io.v116"),
        ("tetra.v1.external-capabilities.v114", "tetra.v1.external-capabilities.v115"),
        (
            "tetra.v1.roadmap.evidence-contracts.v114",
            "tetra.v1.roadmap.evidence-contracts.v115",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v115",
            "tetra.v1.roadmap.proof-registry.v116",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v115",
            "tetra.v1.roadmap.proof-case-manifest.v116",
        ),
        ("tetra.v1.roadmap.proof-cases.v115", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v117", "tetra.v1.invalidation-graph.v118"),
        ("tetra.v1.roadmap.coverage.v115", "tetra.v1.roadmap.coverage.v116"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v114",
            "tetra.v1.roadmap.local-output-contract-catalog.v115",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v115",
            "tetra.v1.roadmap-authority-registry.v116",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v114",
            "tetra.v1.roadmap.output-content-registry.v115",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v113",
            "tetra.v1.roadmap.generation-closure.v114",
        ),
        ("tetra.v1.authority-manifest.v115", "tetra.v1.authority-manifest.v116"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v116"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v116",
        "task_io": "tetra.v1.roadmap.task-io.v116",
        "capabilities": "tetra.v1.external-capabilities.v115",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v115",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v116",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v116",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v115"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v116"}
        )


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task_a = _io_task(generation["task_io"], "V1-073A")
    command_repairs_a = {
        "V1-073A.tdd.0": (V1_073A_OLD_TDD_0, V1_073A_TDD_0),
        "V1-073A.tdd.1": (V1_073A_OLD_TDD_1, V1_073A_TDD_1),
    }
    for command_id, (old, new) in command_repairs_a.items():
        command = next(row for row in task_a["commands"] if row["id"] == command_id)
        if command["argv"] != old:
            raise ValidationFailure(f"V116 predecessor {command_id} drift")
        command["argv"] = copy.deepcopy(new)
    detail_a = _graph_task(generation["task_graph"], "V1-073A")[
        "authored_task_detail"
    ]
    if detail_a["focused"] != V1_073A_OLD_FOCUSED:
        raise ValidationFailure("V116 predecessor V1-073A focused detail drift")
    detail_a["focused"] = copy.deepcopy(V1_073A_FOCUSED)
    foundation_file = "E:" + FOUNDATION_TEST_PATH
    if foundation_file not in detail_a["files"]:
        detail_a["files"].append(foundation_file)

    task_e = _io_task(generation["task_io"], "V1-073E")
    command_repairs_e = {
        "V1-073E.tdd.0": (V1_073E_OLD_TDD_0, V1_073E_TDD_0),
        "V1-073E.tdd.1": (V1_073E_OLD_TDD_1, V1_073E_TDD_1),
        "V1-073E.integration.0": (
            V1_073E_OLD_INTEGRATION_0,
            V1_073E_INTEGRATION_0,
        ),
    }
    for command_id, (old, new) in command_repairs_e.items():
        command = next(row for row in task_e["commands"] if row["id"] == command_id)
        if command["argv"] != old:
            raise ValidationFailure(f"V116 predecessor {command_id} drift")
        command["argv"] = copy.deepcopy(new)
    detail_e = _graph_task(generation["task_graph"], "V1-073E")[
        "authored_task_detail"
    ]
    if detail_e["focused"] != V1_073E_OLD_FOCUSED:
        raise ValidationFailure("V116 predecessor V1-073E focused detail drift")
    detail_e["focused"] = copy.deepcopy(V1_073E_FOCUSED)


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v116",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "REMOTE_RELATION_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "REMOTE_COMMAND_AND_RELATION_CONTROL_OWNERSHIP_GAPS",
        "observed_failure_codes": [
            "REMOTE_FOUNDATION_VALIDATOR_FLAG_UNSUPPORTED",
            "REMOTE_FOUNDATION_SELECTOR_MATCHED_NO_TESTS",
            "REMOTE_EXECUTABLE_SELECTOR_MATCHED_NO_TESTS",
            "REMOTE_EXECUTABLE_VERIFIER_DUAL_MODE_INACTIVE",
            "RELATION_RECORD_READ_BEFORE_CONTROL_CLAIM",
        ],
        "mismatched_task_ids": list(AFFECTED_TASK_IDS),
        "mismatched_command_ids": [
            "V1-073A.tdd.0",
            "V1-073A.tdd.1",
            "V1-073E.tdd.0",
            "V1-073E.tdd.1",
            "V1-073E.integration.0",
        ],
        "mismatched_output_locators": [],
        "mismatched_output_rows": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V115_SOURCE_COMMIT,
        "predecessor_authority_sha256": V115_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "remote_foundation_change": "CURRENT_GO_AUTHORITY_TESTS",
        "remote_executable_change": "GO_ONLY_ACTIVE_VERIFIER",
        "relation_control_change": "CAS_BEFORE_MUTABLE_RECORD_READ",
        "focused_command_change": "MATCH_NONEMPTY_CURRENT_TEST_SELECTORS",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_graph_v1_073a_files_and_focused_detail",
            "task_graph_v1_073e_focused_detail",
            "task_io_v1_073a_tdd_argv",
            "task_io_v1_073e_tdd_and_integration_argv",
            "relations_v1_terminal_control_claim",
            "remote_monitor_v1_claimed_subject_terminalization",
            "authority_successor_invalidation_root",
            "transition_policy_authority_repair_ready_phase",
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _invalidated_phases(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS:
        invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _validate_source_semantics(root: Path) -> None:
    expected = {
        "compiler/internal/actorsrt/relations_v1.go": (
            "8c5d77434b293a463018896ae0a63659043c67ff009281ab563829379126d243"
        ),
        "compiler/internal/actorsrt/remote_monitor_v1.go": (
            "5d8b1d120d94fdefb4a9398861790c376026acd0b06c7a7085af1e31600f61ba"
        ),
        FOUNDATION_TEST_PATH: (
            "40e7191970c4af554c22509802c0904a5b2c9069d3d948a4e2d4d59c25901307"
        ),
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V116 remote/relation source digest drift: {path}")
    relations = (root / "compiler/internal/actorsrt/relations_v1.go").read_text()
    function = relations.split("func (runtimeState *RelationRuntimeV1) terminalizeMonitorV1(", 1)[1]
    function = function.split("func (runtimeState *RelationRuntimeV1) terminalizeDetachedNodeWatchV1(", 1)[0]
    claim = "if !record.Control.CompareAndSwap(active, claimed)"
    mutable_read = "if record.OwnerRef.RouteIndex != 0"
    if function.count(claim) != 1 or function.count(mutable_read) != 1:
        raise ValidationFailure("V116 relation terminal claim shape drift")
    if function.index(claim) > function.index(mutable_read):
        raise ValidationFailure("V116 relation record is read before terminal control claim")
    remote = (root / "compiler/internal/actorsrt/remote_monitor_v1.go").read_text()
    if (
        "TerminalizeClaimedRemoteMonitorSubjectV1" not in remote
        or "TerminalizeRemoteMonitorSubjectV1" in remote
        or "record.Control.Load() != claimed" not in remote
    ):
        raise ValidationFailure("V116 claimed remote-monitor terminalization drift")
    authority = (
        root
        / "compiler/internal/semantics/remoteclosure/cmd/p74-authority/main.go"
    ).read_text()
    if "--go-only" not in authority or "if !*goOnly" not in authority:
        raise ValidationFailure("V116 active P74 Go-only authority drift")
    foundation = (root / FOUNDATION_TEST_PATH).read_text()
    for selector in (
        "TestRemoteEntryContractFoundation",
        "TestRemoteEntryContractFoundationRejectsMutations",
    ):
        if selector not in foundation:
            raise ValidationFailure(f"V116 foundation selector is absent: {selector}")


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v115_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_task_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V116 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v118",
        "generation": "product-orchestration-v116",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(
            root, invalidated
        ),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": list(SOURCE_PHASE_IDS),
            "predecessor_authority_sha256": V115_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V116_GENERATION_CACHE, _V116_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V116_GENERATION_CACHE is None or _V116_GENERATION_ROOT != root:
        _V116_GENERATION_CACHE = _build_generation_uncached(root)
        _V116_GENERATION_ROOT = root
    return copy.deepcopy(_V116_GENERATION_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = json.loads((root / ACTIVE_POINTER).read_bytes())
    return {
        "generation": manifest["generation"],
        "task_graph": json.loads((root / OUTPUT_ORDER[0]).read_bytes()),
        "task_io": json.loads((root / OUTPUT_ORDER[1]).read_bytes()),
        "capabilities": json.loads((root / OUTPUT_ORDER[2]).read_bytes()),
        "evidence": json.loads((root / OUTPUT_ORDER[3]).read_bytes()),
        "proof_modules": json.loads((root / OUTPUT_ORDER[4]).read_bytes()),
        "proof_cases": json.loads((root / OUTPUT_ORDER[5]).read_bytes()),
        "invalidation": json.loads((root / OUTPUT_ORDER[6]).read_bytes()),
        "coverage": json.loads((root / OUTPUT_ORDER[7]).read_bytes()),
        "local_output_catalog": json.loads((root / OUTPUT_ORDER[8]).read_bytes()),
        "scoped_proof_cases": json.loads(
            (root / SCOPED_PROOF_CASES_PATH).read_bytes()
        ),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_repair(root: Path, generation: dict[str, Any]) -> None:
    task_a = _io_task(generation["task_io"], "V1-073A")
    expected_a = {
        "V1-073A.tdd.0": V1_073A_TDD_0,
        "V1-073A.tdd.1": V1_073A_TDD_1,
    }
    for command_id, argv in expected_a.items():
        command = next(row for row in task_a["commands"] if row["id"] == command_id)
        if command["argv"] != argv:
            raise ValidationFailure(f"V116 {command_id} repair drift")
    detail_a = _graph_task(generation["task_graph"], "V1-073A")[
        "authored_task_detail"
    ]
    if (
        detail_a["focused"] != V1_073A_FOCUSED
        or "E:" + FOUNDATION_TEST_PATH not in detail_a["files"]
    ):
        raise ValidationFailure("V116 V1-073A authority-test scope drift")

    task_e = _io_task(generation["task_io"], "V1-073E")
    expected_e = {
        "V1-073E.tdd.0": V1_073E_TDD_0,
        "V1-073E.tdd.1": V1_073E_TDD_1,
        "V1-073E.integration.0": V1_073E_INTEGRATION_0,
    }
    for command_id, argv in expected_e.items():
        command = next(row for row in task_e["commands"] if row["id"] == command_id)
        if command["argv"] != argv:
            raise ValidationFailure(f"V116 {command_id} repair drift")
    detail_e = _graph_task(generation["task_graph"], "V1-073E")[
        "authored_task_detail"
    ]
    if detail_e["focused"] != V1_073E_FOCUSED:
        raise ValidationFailure("V116 V1-073E focused command drift")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE
        or transition.get("authority_repair_root_phase_ids")
        != list(SOURCE_PHASE_IDS)
    ):
        raise ValidationFailure("V116 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V116 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V116 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V116 {key} digest closure drift")
    predecessor = load_v115_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V116 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v115_snapshot(root)
    if generation.get("generation") != "product-orchestration-v116":
        raise ValidationFailure("V116 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v116",
        "task_io": "tetra.v1.roadmap.task-io.v116",
        "capabilities": "tetra.v1.external-capabilities.v115",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v115",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v116",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v116",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v115"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V116 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v116":
            raise ValidationFailure(f"V116 {key} generation mismatch")
    _validate_repair(root, generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v118"
        or invalidation.get("generation") != "product-orchestration-v116"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V116 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v116"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V116 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V116 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V116 remote and relation authority repair\n\n"
        "V116 preserves immutable V115.\n"
        "Current Go tests own the remote-entry contract foundation.\n"
        "Current Go tests own the remote executable closure.\n"
        "The P74 integration route uses Go-only mode and no retired manifest.\n"
        "Monitor terminalization claims control before it reads mutable fields.\n"
        "The focused relation race test proves the concurrent demonitor boundary.\n"
        "V1-067, V1-073A, V1-073E, and V1-073R implementation are the "
        "invalidation roots.\n"
        "V1-000A implementation remains the next repository-local phase.\n"
        "This successor does not authorize external publication.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    keys = (
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "invalidation",
        "coverage",
        "local_output_catalog",
    )
    for index, key in enumerate(keys):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v116",
            "generation": "product-orchestration-v116",
            "active_pointer": ACTIVE_POINTER,
            "entries": [
                {
                    "path": path,
                    "kind": "FILE",
                    "authority_class": (
                        "GENERATION_POINTER"
                        if path == ACTIVE_POINTER
                        else "CONTENT_AUTHORITY"
                    ),
                }
                for path in registry_paths
            ],
        },
        canonical=True,
    )
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.output-content-registry.v115",
            "generation": "product-orchestration-v116",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode()
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"], canonical=True
    )
    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v114",
            "generation": "product-orchestration-v116",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
    )
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v116\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v116",
            "manifest_version": 116,
            "generation": "product-orchestration-v116",
            "active": True,
            "predecessor": {
                "path": V115_POINTER,
                "sha256": V115_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
            "native_authority": generation["native_authority"],
            "content_rows": content_rows,
            "content_row_count": len(content_rows),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
            "generation_sha256": generation_digest,
            "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
            "transition_policy": generation["transition_policy"],
            "promotion_policy": generation["promotion_policy"],
        },
        canonical=True,
    )
    return {path: values[path] for path in OUTPUT_ORDER}


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V115._matches_output(path, expected)


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V116 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V116 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V116 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V116 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V116 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V116 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v116-stage-", dir=root)
    )
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(
            _json_bytes(
                {
                    "schema": "tetra.v1.product-orchestration-transaction.v1",
                    "state": "PREPARED",
                    "output_order": list(OUTPUT_ORDER),
                    "active_pointer": ACTIVE_POINTER,
                },
                canonical=True,
            )
        )
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V116 member differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        journal.unlink()
        return {
            "mode": "write",
            "status": "published",
            "output_count": output_count,
            "generation_sha256": generation_sha256,
        }
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path)
            destination = root / path
            backup = backups / str(index)
            if backup.exists():
                os.replace(backup, destination)
            elif destination.exists():
                destination.unlink()
        if journal.exists():
            journal.unlink()
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Product Orchestration V116 remote and relation renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try:
        if options.write_contracts:
            result = write_contract_sources(ROOT)
        else:
            result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        StopIteration,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v116: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
