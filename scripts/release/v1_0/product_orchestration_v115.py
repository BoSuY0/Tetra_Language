#!/usr/bin/env python3
"""Render V115 with strict JSON ingress and immutable-plan line authority."""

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
    """The V115 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V114_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v114.py"
V114_POINTER = "docs/contracts/release/v1-authority-manifest.v114.json"
V114_POINTER_SHA256 = (
    "caa42021c223ecec0ad63229f138129271618d7cc8aa5c8680f9c366d50da940"
)
V114_SOURCE_COMMIT = "b25f18929cf38b4481f2bfe3643d5e89c141b34c"
SUCCESSOR_PATH = "docs/architecture/ci_ingress_line_authority_successor_v1.md"
SOURCE_PHASE_IDS = (
    "V1-042#implementation",
    "V1-068#implementation",
    "V1-101#implementation",
)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = "V1-000A#implementation"
AFFECTED_TASK_IDS = (
    "V1-042",
    "V1-068",
    "V1-073B",
    "V1-073D",
    "V1-073E",
    "V1-101",
    "V1-114",
)
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v115"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v115"
V114_OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v114.json",
    "docs/contracts/release/v1-roadmap-task-io.v114.json",
    "docs/contracts/release/v1-external-capabilities.v113.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v113.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v114.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v114.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v116.json",
    "docs/contracts/release/v1-roadmap-coverage.v114.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v113.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v114.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v113.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v112.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v114-"
        "actor-broker-final-materialization-phase-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v114.json",
    V114_POINTER,
)
OUTPUT_ORDER = (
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
    "docs/contracts/release/v1-authority-manifest.v115.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V114_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v114_actor_broker_final_materialization_"
    "phase_authority_successor_test.py"
)
V115_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v115_ci_ingress_line_authority_successor_test.py"
)
PLAN_PATHS = (
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v110-"
        "surface-host-authority-successor.md"
    ),
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v111-"
        "surface-release-gate-command-authority-successor.md"
    ),
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v112-"
        "native-prefix-readiness-authority-successor.md"
    ),
)
PLAN_SHA256 = (
    "fd8df2ea98f499320caced146ea001db2eb647c548d15cdb7723f0ffc4588cb0",
    "8148f0db4718950ecd3f1c8013466f7a474a48b3425638ce5c0ce817271b553f",
    "4b9a81f240d4c198f74d19c0a7da1ca08b05990a0e01535f1cb16e6a30326052",
)
STRICT_INGRESS_PATHS = (
    "compiler/internal/actorremoteabi/executable_closure_v1.go",
    "compiler/internal/semantics/remoteclosure/cmd/p74-go-interpreter/main.go",
    "compiler/internal/semantics/remoteclosure/schema_v1.go",
    "tools/cmd/p74-dual-conformance/main.go",
    "tools/cmd/validate-actor-runtime-integrated/main.go",
)
LINE_AUTHORITY_TASK_FILES = (
    "E:tools/cmd/validate/line-length/exact_fixture_authority.go",
    "N:tools/cmd/validate/line-length/immutable_authority_plan_exceptions.go",
    "N:tools/cmd/validate/line-length/immutable_authority_plan_exceptions_test.go",
)
RUNTIME_TRUST_TASK_FILES = (
    "G:compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
    "G:compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
)
SECURITY_TASK_FILES = (
    "E:tools/cmd/validate-security-privacy-v1/main_test.go",
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V114_POINTER,
            "scripts/release/v1_0/product_orchestration_v114.py",
            "scripts/release/v1_0/validate-v1-roadmap-v114.py",
            V114_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v115.py",
            "scripts/release/v1_0/validate-v1-roadmap-v115.py",
            V115_TEST_PATH,
            SUCCESSOR_PATH,
            "cli/internal/actornet/broker_launcher_v1.go",
            "compiler/internal/actorremoteabi/executable_closure_v1.go",
            (
                "compiler/internal/semantics/remoteclosure/cmd/"
                "p74-go-interpreter/main.go"
            ),
            "compiler/internal/semantics/remoteclosure/schema_v1.go",
            "compiler/internal/linker/linkcore/linkcore.go",
            "compiler/internal/lower/lower_suite_test.go",
            "compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
            "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
            "docs/contracts/actors/remote-entry-causal-manifest.v1.json",
            "docs/contracts/release/v1-line-length-exact-fixtures.v1.json",
            "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
            "tools/cmd/p74-dual-conformance/main.go",
            "tools/cmd/validate-security-privacy-v1/main.go",
            "tools/cmd/validate-security-privacy-v1/main_test.go",
            "tools/cmd/validate-actor-runtime-integrated/main.go",
            "tools/cmd/validate-actor-runtime-integrated/main_test.go",
            "tools/cmd/validate/line-length/exact_fixture_authority.go",
            (
                "tools/cmd/validate/line-length/"
                "immutable_authority_plan_exceptions.go"
            ),
            (
                "tools/cmd/validate/line-length/"
                "immutable_authority_plan_exceptions_test.go"
            ),
            *PLAN_PATHS,
        )
    )
)


OLD_TDD_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/scriptstest/workflows",
    "-run",
    "V1Evidence",
    "-count=1",
]
TDD_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/scriptstest/workflows",
    "./tools/cmd/validate/line-length",
    "./tools/scriptstest/structure",
    "./compiler/internal/runtimeobjecttrustvalidate",
    "./tools/cmd/validate-security-privacy-v1",
    "-run",
    (
        "V1Evidence|ImmutableAuthorityPlan|ProductionJSONIngress|ExactFixture|"
        "RuntimeObjectManifest|ForbiddenIPCReceivePrimitives"
    ),
    "-count=1",
]
OLD_GRAPH_FOCUSED = [
    (
        "go test -buildvcs=false ./tools/scriptstest/workflows "
        "-run 'V1Evidence' -count=1"
    ),
    "actionlint .github/workflows/ci.yml .github/workflows/v1-evidence.yml",
]
GRAPH_FOCUSED = [
    (
        "go test -buildvcs=false ./tools/scriptstest/workflows "
        "./tools/cmd/validate/line-length ./tools/scriptstest/structure "
        "./compiler/internal/runtimeobjecttrustvalidate "
        "./tools/cmd/validate-security-privacy-v1 "
        "-run 'V1Evidence|ImmutableAuthorityPlan|ProductionJSONIngress|"
        "ExactFixture|RuntimeObjectManifest|ForbiddenIPCReceivePrimitives' "
        "-count=1"
    ),
    OLD_GRAPH_FOCUSED[1],
]
OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE = (
    " Regenerate compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go "
    "and docs/contracts/runtime/runtime-object-trust-manifest.v1.json atomically "
    "with one official runtime-object-trust generator invocation after every "
    "trusted-unit source change, then replay the same invocation and require "
    "byte equality for both outputs."
)
RUNTIME_TRUST_IMPLEMENTATION_CLAUSE = (
    " Regenerate compiler/internal/runtimeobjecttrust/generated_denials_v1.go "
    "with the official denial invocation first. Then regenerate "
    "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go and "
    "docs/contracts/runtime/runtime-object-trust-manifest.v1.json atomically "
    "with the official Linux invocation after every trusted-unit source change. "
    "Replay both invocations in that order and require byte equality for all "
    "three outputs."
)
SOURCE_DIGEST_REPAIRS = (
    (
        "V1-042",
        "compiler/internal/linker/linkcore/linkcore.go",
        "2c4dc0f08f98bfd7b554bc1f792bab201dddb2eb204618e2017e1a962978ed9f",
        "665145eb35bbe0422229f4485187e2b3e4ae9239c275ae7e6af139fcbc23e324",
    ),
    (
        "V1-042",
        "compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
        "3d35e59ef9f0d3a2aebf5a736afa6f797375d9cf518b24036387bf9c97337d2c",
        "fef0089e671723a8e0bb23921ac3af546b5fb9d317fab57ee03e838eed9c9669",
    ),
    (
        "V1-042",
        "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
        "de9d203b1654e7b27f1798df0682082f7e027672acf071e96b29e276615c027b",
        "adca38209dd75f46438396cbd9b40a723979cdc9f48187b5fe6026ca1b4e7332",
    ),
    (
        "V1-042",
        "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
        "85e0d8ff7073e1197c6c511b62e37d95b5fe6cbb04bd783351b83a807215d88a",
        "1c31e24bd36dbadb444f936245787fa286717e6ffc471c2d9068231a5fe93074",
    ),
    (
        "V1-073E",
        "compiler/internal/actorremoteabi/executable_closure_v1.go",
        "78717a15ab77fff2ecce224242c494e6deab67174b9799b0cee07a0a0cdb1bee",
        "aae24554027e7445c40e0e1c3433a81514e3273f40e96610bbf860defa9c9591",
    ),
    (
        "V1-073B",
        "compiler/internal/semantics/remoteclosure/cmd/p74-go-interpreter/main.go",
        "4dba645186fa842e6620b6d38e5c4e869695ddc03272d7ec30af8cca990970b5",
        "3277336541a726e5d4b378bba4c2197ec24c8d7da5a25e573c9b49bed3fabffd",
    ),
    (
        "V1-073B",
        "compiler/internal/semantics/remoteclosure/schema_v1.go",
        "2d729bf492580003bdb9e417d7456b53113fdf7eb7e5ba97efba02a11f8a394d",
        "900765346fca34207d42e350ee26e608add9c84d7072b63e3913cea075333794",
    ),
    (
        "V1-073E",
        "docs/contracts/actors/remote-entry-causal-manifest.v1.json",
        "e615188daa8ab5bf7b30b6c5d2a250ef6760672f2764d542012ce80eb45e3caa",
        "689edbc1cb57570be4805e32f3d080e8c2a083ee19477974ba41c73a3c6c66d8",
    ),
    (
        "V1-100",
        "docs/contracts/release/v1-line-length-exact-fixtures.v1.json",
        "6543ebeb2d0eeb8928c9b9a9478f08af32bd51312d6ef06941c86b7efb16a695",
        "5b8b4c3c80e6af5e057b27a15c7c3fdbe5d7a5fbb85d76fe63a81cce75b256ad",
    ),
    (
        "V1-073D",
        "tools/cmd/p74-dual-conformance/main.go",
        "265edda1b905ac7294e25fc9f8c90e7142028ad679687b3527ae21f436597794",
        "6e01137ff19ba6a5309fe28754c7cecfd4ed4ff72b7fbebadac34aa144d853db",
    ),
    (
        "V1-068",
        "tools/cmd/validate-actor-runtime-integrated/main.go",
        "36c2b365d716f2be6368b573ffa4d624bf33478c9c7ae26dc8a5f484a7149d0e",
        "128a3d43ac2d3ca669fe80490ef15ef96c5e4633728137c9ea50e9f486d987dc",
    ),
    (
        "V1-068",
        "tools/cmd/validate-actor-runtime-integrated/main_test.go",
        "b966063a009618cd43162e62bb893f41a4a61572a946b2801bddf86ed75f3fde",
        "6582f59ead0b0d4b7e8a88dde9766148879c86cfe91f0f2e2c04e4766f64cd37",
    ),
    (
        "V1-101",
        "tools/cmd/validate-security-privacy-v1/main.go",
        "617eaaa89821bed3faca75615a87d3b7d701e9645a5563e73a20a181eef5f293",
        "91de1bb8b9711c9c93eeccdc99a733995a50a9dc718bc475012fe5c6b99e1e7c",
    ),
    (
        "V1-101",
        "tools/cmd/validate-security-privacy-v1/main_test.go",
        "9eae4c0c3bcca1409232fad4d10d06c2962b8ead2fe93be9ebfa3df29808dd7b",
        "c4e7cd97b95cbfa48ba45ad293c0090e4a180d2600abd192be36445a4917a05a",
    ),
    (
        "V1-114",
        "tools/cmd/validate/line-length/exact_fixture_authority.go",
        "77fa6aaf8182550aa335e09c7756f2df92a31c65b4729b03b4a3c80b48c9ecd8",
        "8cb25408d48cf03291f31bbf756d1211d167f8f9b05c9da823706fff6659f03a",
    ),
    (
        "V1-114",
        "tools/cmd/validate/line-length/immutable_authority_plan_exceptions.go",
        "ABSENT",
        "729855e21606345acff804fa8cde1e5f75ee17b443ebcaf2becb9289f02ffde6",
    ),
    (
        "V1-114",
        (
            "tools/cmd/validate/line-length/"
            "immutable_authority_plan_exceptions_test.go"
        ),
        "ABSENT",
        "d8e99d11d2845553debf4c25a741052dc01d5cd6f80a37a6799f2e234f11c4a1",
    ),
)
REPAIR_ROWS_SHA256 = (
    "18ddd057b5c902ebdd27a49738a09d63fa52b34d46a649d30d9331785d288f5f"
)
SOURCE_PATH_SET_SHA256 = (
    "003766847ed5710569478ce4c6f28fad54b1c5e2b7f233f96e6326ec0b7a8094"
)
JOURNAL = ".product-orchestration-v115-transaction.json"


def _load_v114_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v114_for_v115", V114_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V114 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V114 = _load_v114_module()
_BASE = _V114._BASE
_PHASE_PROJECTION = _V114._PHASE_PROJECTION
_DESCENDANTS = _V114._DESCENDANTS
_PATH_REPLACEMENTS = dict(zip(V114_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V114_GENERATION_CACHE: dict[str, Any] | None = None
_V114_GENERATION_ROOT: Path | None = None
_V115_GENERATION_CACHE: dict[str, Any] | None = None
_V115_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V114._json_bytes(value, canonical=canonical)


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
                "V1-042",
                "task_graph.implement.runtime_trust_transaction_sha256",
                _constant_digest(OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE),
                _constant_digest(RUNTIME_TRUST_IMPLEMENTATION_CLAUSE),
            ),
            (
                "V1-042",
                "task_graph.files.runtime_trust_generated_go",
                "ABSENT",
                _constant_digest(RUNTIME_TRUST_TASK_FILES),
            ),
            (
                "V1-101",
                "task_graph.files.security_validator_test",
                "ABSENT",
                _constant_digest(SECURITY_TASK_FILES),
            ),
            (
                "V1-114",
                "tdd.0.argv_sha256",
                _constant_digest(OLD_TDD_ARGV),
                _constant_digest(TDD_ARGV),
            ),
            (
                "V1-114",
                "task_graph.focused_sha256",
                _constant_digest(OLD_GRAPH_FOCUSED),
                _constant_digest(GRAPH_FOCUSED),
            ),
            (
                "V1-114",
                "task_graph.files.line_authority",
                "ABSENT",
                _constant_digest(LINE_AUTHORITY_TASK_FILES),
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
    digest = hashlib.sha256(b"tetra-v115-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode())
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V115 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V115 source inventory has duplicate paths")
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
            raise ValidationFailure(f"V115 source path is invalid: {path}")


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V115 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.ci-ingress-line-authority-successor.v1",
            "decision=ADR-CI-INGRESS-LINE-AUTHORITY-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V114_POINTER}",
            f"predecessor_sha256={V114_POINTER_SHA256}",
            f"predecessor_source_commit={V114_SOURCE_COMMIT}",
            f"root_phases={','.join(SOURCE_PHASE_IDS)}",
            f"next_ready_phase={NEXT_READY_PHASE}",
            "strict_json_ingress=SHARED_STRICTJSON_ONLY",
            "runtime_trust_transaction=DENIALS_THEN_LINUX_AND_INVENTORY",
            "ipc_receive_truncation=OUTPUT_FLAG_INSPECTION_ONLY",
            "line_plan_exceptions=EXACT_PATH_AND_WHOLE_FILE_SHA256",
            "line_fixture_generation=2",
            "line_baseline_growth=FORBIDDEN",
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
        "# CI ingress and immutable-plan line authority successor\n\n"
        "V115 preserves immutable V114.\n"
        "It refreshes the runtime-trust denial Go file first.\n"
        "It then refreshes the Linux Go file and inventory atomically.\n"
        "It routes five production JSON ingress paths through the shared "
        "bounded strict decoder.\n"
        "It distinguishes an input MSG_TRUNC flag from output flag inspection.\n"
        "It refreshes the exact line-fixture generation.\n"
        "The selectors are unchanged in the current lower test file.\n"
        "It gives the three immutable V110-V112 plans exact whole-file digest "
        "exceptions.\n"
        "The ratchet baseline does not grow.\n"
        "V1-042, V1-068, and V1-101 implementation are the invalidation roots.\n"
        "V1-000A remains the next repository-local phase.\n"
        "No external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_CI_INGRESS_LINE_AUTHORITY_SUCCESSOR_V1 -->\n"
        "```text\n"
        + _normative_projection()
        + "```\n"
        "<!-- END TETRA_V1_CI_INGRESS_LINE_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_CI_INGRESS_LINE_REPAIR_ROWS_V1 -->\n"
        "```text\n"
        + _repair_rows_projection()
        + "```\n"
        "<!-- END TETRA_V1_CI_INGRESS_LINE_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V115 repair-row digest drift")
    if _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V115 source path-set digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V115 decision bytes differ from the renderer")
    if _extract_projection(
        text, "TETRA_V1_CI_INGRESS_LINE_AUTHORITY_SUCCESSOR_V1"
    ) != _normative_projection():
        raise ValidationFailure("V115 normative projection drift")
    if _extract_projection(
        text, "TETRA_V1_CI_INGRESS_LINE_REPAIR_ROWS_V1"
    ) != _repair_rows_projection():
        raise ValidationFailure("V115 repair-row projection drift")


def validate_v114_snapshot(root: Path) -> None:
    global _V114_GENERATION_CACHE, _V114_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V114_POINTER).read_bytes()).hexdigest() != (
        V114_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V114 predecessor drift")
    if _V114_GENERATION_CACHE is not None and _V114_GENERATION_ROOT == root:
        return
    generation = _V114.load_generation(root)
    _V114.validate_generation(root, generation)
    _V114_GENERATION_CACHE = generation
    _V114_GENERATION_ROOT = root


def load_v114_generation(root: Path) -> dict[str, Any]:
    validate_v114_snapshot(root)
    if _V114_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V114 predecessor is absent")
    return copy.deepcopy(_V114_GENERATION_CACHE)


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
        ("product-orchestration-v114", "product-orchestration-v115"),
        ("tetra.v1.roadmap.task-graph.v114", "tetra.v1.roadmap.task-graph.v115"),
        ("tetra.v1.roadmap.task-io.v114", "tetra.v1.roadmap.task-io.v115"),
        ("tetra.v1.external-capabilities.v113", "tetra.v1.external-capabilities.v114"),
        (
            "tetra.v1.roadmap.evidence-contracts.v113",
            "tetra.v1.roadmap.evidence-contracts.v114",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v114",
            "tetra.v1.roadmap.proof-registry.v115",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v114",
            "tetra.v1.roadmap.proof-case-manifest.v115",
        ),
        ("tetra.v1.roadmap.proof-cases.v114", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v116", "tetra.v1.invalidation-graph.v117"),
        ("tetra.v1.roadmap.coverage.v114", "tetra.v1.roadmap.coverage.v115"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v113",
            "tetra.v1.roadmap.local-output-contract-catalog.v114",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v114",
            "tetra.v1.roadmap-authority-registry.v115",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v113",
            "tetra.v1.roadmap.output-content-registry.v114",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v112",
            "tetra.v1.roadmap.generation-closure.v113",
        ),
        ("tetra.v1.authority-manifest.v114", "tetra.v1.authority-manifest.v115"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v115"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v115",
        "task_io": "tetra.v1.roadmap.task-io.v115",
        "capabilities": "tetra.v1.external-capabilities.v114",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v114",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v115",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v115",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v114"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v115"}
        )


def _repair_task_contract(generation: dict[str, Any]) -> None:
    runtime_detail = _graph_task(generation["task_graph"], "V1-042")[
        "authored_task_detail"
    ]
    implementation = runtime_detail["implement"][2]
    if implementation.count(OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE) != 1:
        raise ValidationFailure("V115 predecessor V1-042 RTM transaction drift")
    runtime_detail["implement"][2] = implementation.replace(
        OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE,
        RUNTIME_TRUST_IMPLEMENTATION_CLAUSE,
    )
    for value in RUNTIME_TRUST_TASK_FILES:
        if value not in runtime_detail["files"]:
            runtime_detail["files"].append(value)

    security_detail = _graph_task(generation["task_graph"], "V1-101")[
        "authored_task_detail"
    ]
    for value in SECURITY_TASK_FILES:
        if value not in security_detail["files"]:
            security_detail["files"].append(value)

    task = _io_task(generation["task_io"], "V1-114")
    command = next(row for row in task["commands"] if row["id"] == "V1-114.tdd.0")
    if command["argv"] != OLD_TDD_ARGV:
        raise ValidationFailure("V115 predecessor V1-114 tdd command drift")
    command["argv"] = copy.deepcopy(TDD_ARGV)
    detail = _graph_task(generation["task_graph"], "V1-114")[
        "authored_task_detail"
    ]
    if detail["focused"] != OLD_GRAPH_FOCUSED:
        raise ValidationFailure("V115 predecessor V1-114 focused detail drift")
    detail["focused"] = copy.deepcopy(GRAPH_FOCUSED)
    for value in LINE_AUTHORITY_TASK_FILES:
        if value not in detail["files"]:
            detail["files"].append(value)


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
        "generation": "product-orchestration-v115",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "CI_INGRESS_LINE_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "STRICT_JSON_AND_IMMUTABLE_PLAN_LINE_AUTHORITY_GAPS",
        "observed_failure_codes": [
            "PRODUCTION_JSON_INGRESS_BYPASSED_SHARED_STRICT_DECODER",
            "IMMUTABLE_AUTHORITY_PLAN_LINE_ABOVE_RATCHET",
            "EXACT_LINE_FIXTURE_SOURCE_DIGEST_STALE",
            "RUNTIME_TRUST_INVENTORY_CURRENT_SOURCE_MISMATCH",
            "IPC_OUTPUT_TRUNCATION_FLAG_FALSE_POSITIVE",
        ],
        "mismatched_task_ids": list(AFFECTED_TASK_IDS),
        "mismatched_command_ids": ["V1-114.tdd.0"],
        "mismatched_output_locators": [],
        "mismatched_output_rows": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V114_SOURCE_COMMIT,
        "predecessor_authority_sha256": V114_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "strict_json_ingress_change": "SHARED_BOUNDED_STRICTJSON",
        "line_baseline_change": "NONE",
        "line_plan_exception_change": "THREE_EXACT_WHOLE_FILE_DIGEST_BINDINGS",
        "line_fixture_change": "GENERATION_1_TO_2_CURRENT_SOURCE_REFRESH",
        "runtime_trust_change": (
            "DENIALS_THEN_ATOMIC_LINUX_AND_INVENTORY_REFRESH"
        ),
        "ipc_receive_truncation_change": "OUTPUT_FLAG_INSPECTION_ALLOWED",
        "focused_command_change": "ADD_STRICT_INGRESS_AND_LINE_AUTHORITY_TESTS",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_graph_v1_114_files",
            "task_graph_v1_114_focused_detail",
            "task_io_v1_114_tdd_0_argv",
            "strict_json_ingress_sources",
            "remote_entry_causal_manifest_source_digests",
            "line_length_exact_fixture_generation",
            "line_length_immutable_authority_plan_exceptions",
            "runtime_object_trust_generated_go_and_inventory",
            "security_validator_input_output_truncation_distinction",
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
    banned = ("json.NewDecoder", "json.Unmarshal", ".DisallowUnknownFields")
    for path in STRICT_INGRESS_PATHS:
        text = (root / path).read_text()
        found = [token for token in banned if token in text]
        if found:
            raise ValidationFailure(f"V115 strict JSON bypass remains in {path}: {found}")
    security_paths = {
        "cli/internal/actornet/broker_launcher_v1.go": (
            "6609fdb33b0706863f08069a3abae6d7d823525d693a87fe563238321f34e01f"
        ),
        "tools/cmd/validate-security-privacy-v1/main.go": (
            "91de1bb8b9711c9c93eeccdc99a733995a50a9dc718bc475012fe5c6b99e1e7c"
        ),
        "tools/cmd/validate-security-privacy-v1/main_test.go": (
            "c4e7cd97b95cbfa48ba45ad293c0090e4a180d2600abd192be36445a4917a05a"
        ),
    }
    for path, digest in security_paths.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V115 security source digest drift: {path}")
    security_validator = (
        root / "tools/cmd/validate-security-privacy-v1/main.go"
    ).read_text()
    if "usesInputMessageTruncationV1" not in security_validator:
        raise ValidationFailure("V115 IPC input/output truncation guard drift")
    for path, digest in zip(PLAN_PATHS, PLAN_SHA256, strict=True):
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V115 immutable plan digest drift: {path}")
    fixture = json.loads(
        (root / "docs/contracts/release/v1-line-length-exact-fixtures.v1.json")
        .read_bytes()
    )
    lower_digest = hashlib.sha256(
        (root / "compiler/internal/lower/lower_suite_test.go").read_bytes()
    ).hexdigest()
    rows = [
        row
        for row in fixture["fixtures"]
        if row["path_components"]
        == ["compiler", "internal", "lower", "lower_suite_test.go"]
    ]
    if (
        fixture.get("generation_u64", 0) < 2
        or len(rows) != 17
        or any(row["file_sha256"] != lower_digest for row in rows)
    ):
        raise ValidationFailure("V115 exact line-fixture refresh drift")
    manifest = json.loads(
        (root / "docs/contracts/actors/remote-entry-causal-manifest.v1.json")
        .read_bytes()
    )
    bound = {
        row["location"]: row
        for row in manifest["entries"]
        if row["location"]
        in {
            "tools/cmd/p74-dual-conformance/main.go",
            "compiler/internal/actorremoteabi/executable_closure_v1.go",
        }
    }
    if len(bound) != 2:
        raise ValidationFailure("V115 causal source rows are incomplete")
    for path, row in bound.items():
        raw = (root / path).read_bytes()
        digest = hashlib.sha256(raw).hexdigest()
        if (
            row["raw_bytes"] != len(raw)
            or row["selected_bytes"] != len(raw)
            or row["raw_sha256"] != digest
            or row["selected_sha256"] != digest
        ):
            raise ValidationFailure(f"V115 causal source row drift: {path}")
    runtime_inventory_path = (
        root / "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
    )
    runtime_generated_path = (
        root
        / "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go"
    )
    runtime_denials_path = (
        root / "compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
    )
    if hashlib.sha256(runtime_inventory_path.read_bytes()).hexdigest() != (
        "f97929cfddae814d4ac2b1514936b6923dceeafbf2669a1174074f108acd87f7"
    ):
        raise ValidationFailure("V115 runtime-trust inventory digest drift")
    if hashlib.sha256(runtime_generated_path.read_bytes()).hexdigest() != (
        "54f36941546e717ffef5de041b85c27f5cdf162913c2d7651e975840ecf45870"
    ):
        raise ValidationFailure("V115 runtime-trust generated Go digest drift")
    if hashlib.sha256(runtime_denials_path.read_bytes()).hexdigest() != (
        "6c55260acaaa153e3d3c7985abab52b162f88d771a8b0ab9156ff6550372577a"
    ):
        raise ValidationFailure("V115 runtime-trust denial Go digest drift")
    runtime_inventory = json.loads(runtime_inventory_path.read_bytes())
    if runtime_inventory.get("schema") != (
        "tetra.runtime-object-trust-manifest.inventory.v1"
    ):
        raise ValidationFailure("V115 runtime-trust inventory identity drift")
    for index, row in enumerate(runtime_inventory.get("inputs", [])):
        path = row.get("path")
        digest = row.get("sha256")
        if not isinstance(path, str) or not isinstance(digest, str):
            raise ValidationFailure(
                f"V115 runtime-trust inventory input {index} is invalid"
            )
        current = "sha256:" + hashlib.sha256((root / path).read_bytes()).hexdigest()
        if digest != current:
            raise ValidationFailure(
                f"V115 runtime-trust inventory input {index} is stale"
            )


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v114_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_task_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V115 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v117",
        "generation": "product-orchestration-v115",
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
            "predecessor_authority_sha256": V114_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V115_GENERATION_CACHE, _V115_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V115_GENERATION_CACHE is None or _V115_GENERATION_ROOT != root:
        _V115_GENERATION_CACHE = _build_generation_uncached(root)
        _V115_GENERATION_ROOT = root
    return copy.deepcopy(_V115_GENERATION_CACHE)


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
    runtime_detail = _graph_task(generation["task_graph"], "V1-042")[
        "authored_task_detail"
    ]
    if (
        RUNTIME_TRUST_IMPLEMENTATION_CLAUSE
        not in runtime_detail["implement"][2]
        or OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE
        in runtime_detail["implement"][2]
        or any(value not in runtime_detail["files"] for value in RUNTIME_TRUST_TASK_FILES)
    ):
        raise ValidationFailure("V115 V1-042 RTM transaction repair drift")
    security_detail = _graph_task(generation["task_graph"], "V1-101")[
        "authored_task_detail"
    ]
    if any(value not in security_detail["files"] for value in SECURITY_TASK_FILES):
        raise ValidationFailure("V115 V1-101 security validator scope drift")
    task = _io_task(generation["task_io"], "V1-114")
    command = next(row for row in task["commands"] if row["id"] == "V1-114.tdd.0")
    detail = _graph_task(generation["task_graph"], "V1-114")[
        "authored_task_detail"
    ]
    if command["argv"] != TDD_ARGV or detail["focused"] != GRAPH_FOCUSED:
        raise ValidationFailure("V115 V1-114 command repair drift")
    if any(value not in detail["files"] for value in LINE_AUTHORITY_TASK_FILES):
        raise ValidationFailure("V115 V1-114 line-authority file scope drift")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE
        or transition.get("authority_repair_root_phase_ids")
        != list(SOURCE_PHASE_IDS)
    ):
        raise ValidationFailure("V115 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V115 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V115 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V115 {key} digest closure drift")
    predecessor = load_v114_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V115 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v114_snapshot(root)
    if generation.get("generation") != "product-orchestration-v115":
        raise ValidationFailure("V115 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v115",
        "task_io": "tetra.v1.roadmap.task-io.v115",
        "capabilities": "tetra.v1.external-capabilities.v114",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v114",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v115",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v115",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v114"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V115 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v115":
            raise ValidationFailure(f"V115 {key} generation mismatch")
    _validate_repair(root, generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v117"
        or invalidation.get("generation") != "product-orchestration-v115"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V115 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v115"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V115 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V115 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V115 CI ingress and line repair\n\n"
        "V115 preserves immutable V114.\n"
        "The runtime-trust denial Go file is refreshed first.\n"
        "The Linux Go file and inventory are then refreshed atomically.\n"
        "Five production JSON ingress paths now use the shared strict decoder.\n"
        "The IPC validator permits only output MSG_TRUNC flag inspection.\n"
        "Three immutable authority plans have exact whole-file digest exceptions.\n"
        "The ratchet baseline does not change or grow.\n"
        "The exact line-fixture registry advances to generation 2.\n"
        "V1-042, V1-068, and V1-101 implementation are the invalidation roots.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v115",
            "generation": "product-orchestration-v115",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v114",
            "generation": "product-orchestration-v115",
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
            "schema": "tetra.v1.roadmap.generation-closure.v113",
            "generation": "product-orchestration-v115",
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
        b"tetra-product-orchestration-v115\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v115",
            "manifest_version": 115,
            "generation": "product-orchestration-v115",
            "active": True,
            "predecessor": {
                "path": V114_POINTER,
                "sha256": V114_POINTER_SHA256,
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
    return _V114._matches_output(path, expected)


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V115 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V115 JSON member: {path}")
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
            raise ValidationFailure(f"mixed or stale V115 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V115 renderer source binding drift: {path}")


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
                "authoritative V115 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V115 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v115-stage-", dir=root)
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
                "published V115 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V115 CI ingress and line renderer"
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
        print(f"product-orchestration-v115: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
