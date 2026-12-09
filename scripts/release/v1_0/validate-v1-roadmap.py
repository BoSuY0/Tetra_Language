#!/usr/bin/env python3
"""Fail-closed validator for the adjudicated Tetra v1 roadmap authority."""

from __future__ import annotations

import argparse
import copy
import fcntl
import hashlib
import importlib.util
import json
import os
import re
import stat
import struct
import subprocess
import sys
import time
import unicodedata
from collections import defaultdict
from dataclasses import dataclass
from pathlib import Path, PurePosixPath
from typing import Callable, Iterable, NoReturn
from urllib.parse import urljoin


_FD_MODE_ARGV = any(
    token in {"--root-fd", "--context-fd", "--report-fd"}
    for token in sys.argv[1:]
)
ROOT = (
    Path("/__tetra_authoring_fd_mode_has_no_ambient_root__")
    if _FD_MODE_ARGV else Path(__file__).resolve().parents[3]
)
ROADMAP = ROOT / "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md"
GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v1.json"
WORKFLOW_GRAPH = (
    ROOT / ".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-graph.json"
)
TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v1.json"
COVERAGE = ROOT / "docs/contracts/release/v1-roadmap-coverage.v2.json"
EVIDENCE_CONTRACTS = (
    ROOT / "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json"
)
EXTERNAL_CAPABILITIES = ROOT / "docs/contracts/release/v1-external-capabilities.v1.json"
AUTHORITY = ROOT / "docs/contracts/release/v1-authority-manifest.v2.json"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
SCOPE_DECISIONS = ROOT / "docs/release/v1_0/v1_0_scope_decisions.md"
BACKTICK = chr(96)
WORKTREE_TEMPLATE = "$" + "{TETRA_TASK_WORKTREE}"
PLAN_INVALIDATION_PATH = (
    "docs/contracts/release/v1-roadmap-invalidation-dag.v1.json"
)
PLAN_CONTENT_PATHS = (
    "docs/contracts/release/v1-roadmap-authority-registry.v1.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v1.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v1.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v1.json",
    PLAN_INVALIDATION_PATH,
    "docs/contracts/release/v1-external-capabilities.v1.json",
    "docs/contracts/release/v1-roadmap-task-graph.v1.json",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json",
    "docs/contracts/release/v1-roadmap-task-io.v1.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-map.json",
    "docs/contracts/release/v1-roadmap-coverage.v2.json",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
)
PLAN_POINTER_PATH = "docs/contracts/release/v1-authority-manifest.v1.json"
SUCCESSOR_CONTENT_PATHS = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v5.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v2.json",
    "docs/contracts/release/v1-roadmap-task-io.v2.json",
    "docs/contracts/release/v1-external-capabilities.v2.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v2.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v2.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v2.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v2.json",
    "docs/contracts/release/v1-roadmap-coverage.v3.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v2.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v2.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v3.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v3.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v2.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v2.json",
    "docs/contracts/release/v1-authority-block-registry.v2.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v2.json",
    "docs/contracts/release/v1-roadmap-schema-store.v1.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v1.json",
    "docs/plans/2026-07-22-tetra-v1-product-orchestration-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
)
SUCCESSOR_SOURCE_PATHS = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/product_orchestration.py",
    "scripts/release/v1_0/validate-v1-roadmap.py",
    "tools/scriptstest/release_v10/product_orchestration_successor_test.py",
    "docs/contracts/release/v1-roadmap-task-graph.v1.json",
    "docs/contracts/release/v1-roadmap-task-io.v1.json",
    "docs/contracts/release/v1-external-capabilities.v1.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v1.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v1.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v1.json",
    "docs/contracts/release/v1-roadmap-coverage.v2.json",
    "docs/contracts/release/v1-authority-manifest.v1.json",
    "docs/contracts/release/v1-authority-block-registry.v1.json",
)
KERNEL_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json"
)
PROOF_REGISTRY_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json"
)
PROOF_CASES_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json"
)
OUTPUT_CONTENT_REGISTRY_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-output-content-registry.v2.schema.json"
)
JSON_RESOLUTION_PATH = (
    "docs/contracts/release/v1-roadmap-json-resolution.v2.json"
)
JSON_RESOLUTION_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json"
)
PUBLICATION_EFFECT_PATH = (
    "docs/contracts/release/v1-roadmap-publication-effects.v1.json"
)
PUBLICATION_EFFECT_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-publication-effects.v1.schema.json"
)
EXPECTED_PUBLICATION_EFFECT_SHA256 = (
    "264545d197a477780f9e25609d9ad6cdcb10c8b5d187996ff48064bc62256335"
)
EXPECTED_PUBLICATION_EFFECT_SCHEMA_SHA256 = (
    "3b1ed5c6efd86edaefea3f3276724dd4c3e8e93f2463958af2153237fddcfb9c"
)
LOCAL_OUTPUT_CATALOG_PATH = (
    "docs/contracts/release/v1-roadmap-local-output-catalog.v1.json"
)
LOCAL_OUTPUT_CATALOG_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-local-output-catalog.v1.schema.json"
)
EXPECTED_LOCAL_OUTPUT_CATALOG_SHA256 = (
    "2102f520d315fc6524548ed4d5b533785d322b853bde129dd60579273d469951"
)
EXPECTED_LOCAL_OUTPUT_CATALOG_SCHEMA_SHA256 = (
    "33284e635c4a162d799537590428a2d8b77a9cad5051d3321d3c83155ec1e57b"
)
EXPECTED_JSON_RESOLUTION_SHA256 = (
    "4cf770d1f5eda42eaf7fd4863b2e071b4455066c7834e44c2c79ebd0ab0ef15c"
)
EXPECTED_JSON_RESOLUTION_SCHEMA_SHA256 = (
    "9bcf5cdce5cd58cead1244e1a9d5eddee83daa8ba0e2adc22a1d7d2c314bc71f"
)
RECEIPT_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json"
)
BOOTSTRAP_TRUST_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-bootstrap-trust-bundle.v1.schema.json"
)
CONTROL_SEAL_CAPTURE_CONTRACT_V3_SCHEMA_PATH = (
    "docs/contracts/release/control-seal-capture-contract.v3.schema.json"
)
CONTROL_SEAL_LAUNCH_RECEIPT_V2_SCHEMA_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v2.schema.json"
)
CONTROL_SEAL_SNAPSHOT_RECEIPT_V3_SCHEMA_PATH = (
    "docs/contracts/release/control-seal-snapshot-receipt.v3.schema.json"
)
CONTROL_SEAL_CAPTURE_RECEIPT_V3_SCHEMA_PATH = (
    "docs/contracts/release/control-seal-capture-receipt.v3.schema.json"
)
CONTROL_SEAL_RAW_EVIDENCE_RECEIPT_V2_SCHEMA_PATH = (
    "docs/contracts/release/control-seal-raw-evidence-receipt.v2.schema.json"
)
CONTROL_SEAL_DOMAIN_VERDICT_V3_SCHEMA_PATH = (
    "docs/contracts/release/control-seal-domain-verdict.v3.schema.json"
)
AUTHORITY_REGISTRY_PATH = PLAN_CONTENT_PATHS[0]
OUTPUT_CONTENT_REGISTRY_PATH = PLAN_CONTENT_PATHS[1]
PROOF_POLICY_PATH = PLAN_CONTENT_PATHS[2]
PROOF_CASES_PATH = PLAN_CONTENT_PATHS[3]
TEXT_EVIDENCE_REGISTRY_PATH = (
    "docs/contracts/surface/text-evidence-claims.v1.json"
)
EXTERNAL_CAPABILITIES_PATH = PLAN_CONTENT_PATHS[5]
TASK_GRAPH_PATH = PLAN_CONTENT_PATHS[6]
WORKFLOW_TASK_IO_PATH = PLAN_CONTENT_PATHS[7]
CANONICAL_TASK_IO_PATH = PLAN_CONTENT_PATHS[8]
EVIDENCE_CONTRACTS_PATH = PLAN_CONTENT_PATHS[9]
COVERAGE_MAP_PATH = PLAN_CONTENT_PATHS[10]
CANONICAL_COVERAGE_PATH = PLAN_CONTENT_PATHS[11]
ROADMAP_PATH = PLAN_CONTENT_PATHS[14]
TRANSACTION_OUTPUT_PATHS = (*PLAN_CONTENT_PATHS, PLAN_POINTER_PATH)
GENERATED_TRANSACTION_OUTPUT_PATHS = frozenset(TRANSACTION_OUTPUT_PATHS)
TD014_INDEPENDENT_AUTHORING_SOURCE_PATHS = frozenset({
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-graph.json",
    "docs/contracts/release/v1-roadmap-legacy-task-map.v1.json",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/proof_model.py",
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
        "P13-docs-manifest-scope.md"
    ),
})
TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_HEADING = (
    "### Historical schema-store authority closure"
)
TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_PATHS = frozenset({
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P432-historical-capture-v5-successor.md"
    ),
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P434-historical-v5-consumer-successor.md"
    ),
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P432.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P434.md",
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
        "P434-nonauthor.md"
    ),
    "scripts/release/v1_0/roadmap_schema_stores_v2.py",
    "scripts/release/v1_0/roadmap_schema_stores_v3.py",
    "scripts/release/v1_0/build-roadmap-schema-closure-v5.py",
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/"
        "test_schema_stores_v2.py"
    ),
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/"
        "test_schema_stores_v3.py"
    ),
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/"
        "test_schema_stores_v5.py"
    ),
    (
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-capture-receipt.v4.schema.json"
    ),
    (
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-capture-receipt.v4.json"
    ),
    (
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-schema-store.v5.schema.json"
    ),
    (
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-schema-store.v5.json"
    ),
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P420.md",
    (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
        "P420-nonauthor.md"
    ),
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P430.md",
    "tools/internal/roadmapschemastore/current_v2.go",
    "tools/internal/roadmapschemastore/historical_v1.go",
    "tools/internal/roadmapschemastore/retained_root_test.go",
    "tools/cmd/replay-roadmap-schema-closure-v2/main.go",
    "tools/scriptstest/release_v10/roadmap_v2_schema_test.go",
    "tools/scriptstest/release_v10/roadmap_v2_store_separation_test.go",
    (
        "tools/scriptstest/release_v10/testdata/"
        "roadmap_rfc8785_vectors.v1.json"
    ),
})

SCHEMA_DOCUMENT_IDS = {
    KERNEL_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v2"
    ),
    PROOF_REGISTRY_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-proof-registry.v2"
    ),
    PROOF_CASES_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-proof-cases.v2"
    ),
    OUTPUT_CONTENT_REGISTRY_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-output-content-registry.v2"
    ),
    JSON_RESOLUTION_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-json-resolution.v2"
    ),
    PUBLICATION_EFFECT_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-publication-effects.v1"
    ),
    LOCAL_OUTPUT_CATALOG_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-local-output-catalog.v1"
    ),
    RECEIPT_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-execution-receipts.v2"
    ),
    BOOTSTRAP_TRUST_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/roadmap-bootstrap-trust-bundle"
    ),
    CONTROL_SEAL_CAPTURE_CONTRACT_V3_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/control-seal-capture-contract.v3"
    ),
    CONTROL_SEAL_LAUNCH_RECEIPT_V2_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/control-seal-evidence-launch-receipt.v2"
    ),
    CONTROL_SEAL_SNAPSHOT_RECEIPT_V3_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/control-seal-snapshot-receipt.v3"
    ),
    CONTROL_SEAL_CAPTURE_RECEIPT_V3_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/control-seal-capture-receipt.v3"
    ),
    CONTROL_SEAL_RAW_EVIDENCE_RECEIPT_V2_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/control-seal-raw-evidence-receipt.v2"
    ),
    CONTROL_SEAL_DOMAIN_VERDICT_V3_SCHEMA_PATH: (
        "https://tetra.invalid/schema/v1/control-seal-domain-verdict.v3"
    ),
}

CURRENT_V2_SCHEMA_SHA256 = {
    KERNEL_SCHEMA_PATH: (
        "58b532070b429da610e5a8e640bf7dc4e912f3aad671a60dc8bfaebf6bbb19fc"
    ),
    RECEIPT_SCHEMA_PATH: (
        "1cac12ebfd2b1865184e503043ea85aa836c5f42628bcbed2c0552fa684aee21"
    ),
    PROOF_REGISTRY_SCHEMA_PATH: (
        "b854b564f18ffa611a5957a0b35b2b1321491c6efe530fdd1a20e91804fc7694"
    ),
    PROOF_CASES_SCHEMA_PATH: (
        "3783731ac14db02a3727605e165b0a0295f8d9b6dd5c70532b5df0add8da3c2e"
    ),
    JSON_RESOLUTION_SCHEMA_PATH: EXPECTED_JSON_RESOLUTION_SCHEMA_SHA256,
    OUTPUT_CONTENT_REGISTRY_SCHEMA_PATH: (
        "62929656b60804c44d5c38314545858b25f7176b5cf034b807479b8aa3a6b12c"
    ),
}

INVENTORY_DOMAINS = {
    "INPUT": b"tetra-staged-input-inventory-v2\0",
    "STAGED": b"tetra-staged-output-inventory-v2\0",
    "VALIDATION": b"tetra-validation-root-inventory-v2\0",
}
AUTHORING_STAGE_COPY_DOMAIN = b"tetra-authoring-stage-copy-receipt-v1\0"
AUTHORING_CONTEXT_DOMAIN = b"tetra-roadmap-authoring-validation-context-v1\0"
AUTHORING_REPORT_DOMAIN = b"tetra-roadmap-authoring-validation-report-v2\0"
ROADMAP_TRANSACTION_ID_DOMAIN = b"tetra-roadmap-transaction-id-v1\0"
STATIC_DECLARATION_ROW_DOMAIN = b"tetra-static-declaration-row-v1\0"
STATIC_DECLARATION_SOURCE_KINDS = {
    1: {"AUTHORITY_ENTRY"},
    2: {"OUTPUT_CONTENT"},
    3: {"PROOF_CONTRACT"},
    6: {"EXTERNAL_CAPABILITY"},
    7: {"TASK"},
    9: {"TASK_INPUT", "TASK_OUTPUT"},
    10: {"EVIDENCE_CONTRACT"},
    12: {
        "OLD_TASK_COVERAGE",
        "NEW_TASK_COVERAGE",
        "CROSS_PHASE_REFERENCE",
    },
}
STATIC_DECLARATION_NODE_KINDS = {
    0: {
        "AUTHORITY_ENTRY", "OUTPUT_CONTENT", "PROOF_CONTRACT",
        "EXTERNAL_CAPABILITY",
        "TASK_INPUT",
        "OLD_TASK_COVERAGE",
        "NEW_TASK_COVERAGE",
        "CROSS_PHASE_REFERENCE",
    },
    1: {"TASK"},
    2: {"TASK_OUTPUT"},
    3: {"EVIDENCE_CONTRACT"},
    4: {"EVIDENCE_CONTRACT"},
    5: {"EVIDENCE_CONTRACT"},
    6: {"AUTHORITY_ENTRY"},
    7: {"EXTERNAL_CAPABILITY"},
    8: {"AUTHORITY_ENTRY"},
    9: {"EVIDENCE_CONTRACT"},
    10: {"EVIDENCE_CONTRACT"},
}
STATIC_DECLARATION_FORBIDDEN_FIELDS = {
    "authority_registry_sha256",
    "authority_set_sha256",
    "backup_path",
    "commit_state",
    "context_sha256",
    "full_inventory_sha256",
    "generation_ref",
    "graph_sha256",
    "integration_generation_u64",
    "journal_path",
    "manifest_content_root_sha256",
    "new_generation_ref",
    "old_generation_ref",
    "old_roadmap_sha256",
    "plan_authority_sha256",
    "plan_content_root_sha256",
    "proof_registry_sha256",
    "proof_case_manifest_sha256",
    "output_content_registry_sha256",
    "receipt_id",
    "receipt_sha256",
    "renderer_input_inventory_sha256",
    "stage_path",
    "staged_inventory_sha256",
    "task_io_sha256",
    "transaction_id",
    "transaction_state",
    "validation_root_inventory_sha256",
}
AUTHORING_JCS_PROFILE = {
    "specification": "RFC8785",
    "object_key_order": "UTF16_CODE_UNITS_ASCENDING",
    "string_serialization": (
        "ECMASCRIPT_JSON_NO_HTML_ESCAPES_UNICODE_SCALARS_ONLY"
    ),
    "integer_range": (
        "NEGATIVE_9007199254740991_TO_POSITIVE_9007199254740991"
    ),
    "noninteger_numbers": "FORBIDDEN",
    "negative_zero": "FORBIDDEN",
    "semantic_u64_encoding": "CANONICAL_DECIMAL_STRING",
    "duplicate_keys": "REJECT",
    "identity_string_normalization": "UTF8_NFC",
    "maximum_nesting_depth": 64,
    "maximum_serialized_bytes_u64": "16777216",
}
AUTHORING_RESOURCE_LIMITS = {
    "maximum_context_bytes_u64": "16777216",
    "maximum_report_bytes_u64": "16777216",
    "maximum_embedded_receipt_bytes_u64": "16777216",
    "maximum_file_rows": 4096,
    "maximum_total_entries": 1048576,
    "maximum_entries_per_directory": 16384,
    "maximum_nesting_depth": 64,
    "maximum_path_components": 64,
    "maximum_path_bytes": 4096,
    "stream_chunk_bytes": 1048576,
    "maximum_inventory_bytes_u64": "536870912",
    "deadline_seconds": 300,
    "deadline_clock": "CLOCK_MONOTONIC_SAME_BOOT",
    "overflow_policy": "CHECKED_FAIL_CLOSED_BEFORE_ALLOCATION",
}
AUTHORING_NONCLAIMS = {
    name: "NOT_CLAIMED_BY_AUTHORING_PROFILE"
    for name in (
        "runtime_trust", "tool_capsule", "engine_independence",
        "controller_postflight", "execution_authority", "path_sterility",
        "original_stage_validator_observation", "publication_eligibility",
    )
}
AUTHORING_INVENTORY_POLICY = {
    "input_domain": "tetra-staged-input-inventory-v2\0",
    "staged_domain": "tetra-staged-output-inventory-v2\0",
    "validation_domain": "tetra-validation-root-inventory-v2\0",
    "hash": "SHA-256",
    "row_count_encoding": "U32BE",
    "record_length_prefix": "U32BE",
    "source_mapping": {"SNAPSHOT": 0, "STAGED": 1},
    "path_encoding": "UTF8_NFC",
    "path_profile": "PORTABLE_ASCII_NFC_SUBSET",
    "path_length_prefix": "U32BE",
    "bytes_encoding": "PARSED_SEMANTIC_U64_AS_U64BE",
    "digest_encoding": "LOWER_HEX_TO_RAW32",
    "row_order": "SOURCE_U8_THEN_PATH_UTF8_NFC_BYTES",
    "path_uniqueness": "ONE_ROW_PER_LOGICAL_PATH",
    "input_subset": "SOURCE_EQUALS_SNAPSHOT",
    "staged_subset": "SOURCE_EQUALS_STAGED",
    "validation_subset": "ALL_ROWS",
}

DECISION_DOCUMENTS = {
    "TD-003-S": ROOT / "docs/architecture/scalar_abi_v1.md",
    "TD-003-O": ROOT / "docs/architecture/object_contract_digest_table_v1.md",
    "TD-003-RTM": ROOT / "docs/architecture/runtime_object_trust_manifest_v1.md",
    "TD-004-I": ROOT / "docs/architecture/island_runtime_v1.md",
    "TD-005-C": ROOT / "docs/architecture/actor_task_composite_layout_v1.md",
    "TD-005-I": ROOT / "docs/architecture/actor_runtime_integrated_v1.md",
    "TD-005-L": ROOT / "docs/architecture/actor_language_api_v1.md",
    "TD-005-SS": ROOT / "docs/architecture/actor_structured_scope_v1.md",
    "TD-005-W": ROOT / "docs/architecture/actor_wire_v1.md",
    "TD-005-RS": ROOT / "docs/architecture/actor_relations_supervision_v1.md",
    "TD-005-SF": ROOT / "docs/architecture/supervisor_factory_registry_v1.md",
    "TD-005-D": ROOT / "docs/architecture/actor_distribution_v1.md",
    "TD-007-DL": ROOT / "docs/architecture/surface_display_list_v1.md",
    "TD-007-W": ROOT / "docs/architecture/surface_web_host_v1.md",
    "TD-007-T": ROOT / "docs/architecture/surface_text_editing_v1.md",
    "TD-007-WM": ROOT / "docs/architecture/surface_web_semantic_mirror_v1.md",
    "TD-008-SP1": ROOT / "docs/architecture/security_privacy_v1.md",
    "TD-008-TB": ROOT / "docs/architecture/trust_bootstrap_v1.md",
    "TD-013-P": ROOT / "docs/architecture/release_publication_transaction_v1.md",
    "TD-015-ABR": ROOT / "docs/architecture/authority_block_registry_v1.md",
    "TD-015-OC": ROOT / "docs/architecture/roadmap_output_content_authority_v1.md",
    "TD-015-PROOF": ROOT / "docs/architecture/roadmap_typed_proof_v1.md",
    "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2": ROOT / (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2.md"
    ),
}

PROOF_DECISION_SOURCE_PATHS = {
    "TD-001": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-002": "docs/architecture/execution_kernel_v1.md",
    "TD-003": "docs/architecture/memory_language_api_v1.md",
    "TD-003-S": "docs/architecture/scalar_abi_v1.md",
    "TD-003-O": "docs/architecture/object_contract_digest_table_v1.md",
    "TD-003-RTM": "docs/architecture/runtime_object_trust_manifest_v1.md",
    "TD-003B-MEMRT-WORKER-TLS-CONTROL-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P180-memory-kernel-tls-successor.md"
    ),
    "TD-004": "docs/architecture/execution_kernel_memrt_binding_v1.md",
    "TD-004-I": "docs/architecture/island_runtime_v1.md",
    "TD-005": "docs/architecture/actor_runtime_v1.md",
    "TD-005-C": "docs/architecture/actor_task_composite_layout_v1.md",
    "TD-005-I": "docs/architecture/actor_runtime_integrated_v1.md",
    "TD-005-L": "docs/architecture/actor_language_api_v1.md",
    "TD-005-SS": "docs/architecture/actor_structured_scope_v1.md",
    "TD-005-W": "docs/architecture/actor_wire_v1.md",
    "TD-005-WP": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-005-RS": "docs/architecture/actor_relations_supervision_v1.md",
    "TD-005-SF": "docs/architecture/supervisor_factory_registry_v1.md",
    "TD-005-D": "docs/architecture/actor_distribution_v1.md",
    "TD-006": "docs/architecture/tooling_and_targets_v1.md",
    "TD-007": "docs/architecture/surface_execution_and_evidence_v1.md",
    "TD-007-DL": "docs/architecture/surface_display_list_v1.md",
    "TD-007-W": "docs/architecture/surface_web_host_v1.md",
    "TD-007-T": "docs/architecture/surface_text_editing_v1.md",
    "TD-007-WM": "docs/architecture/surface_web_semantic_mirror_v1.md",
    "TD-008": "docs/architecture/security_privacy_v1.md",
    "TD-008-CS": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-008-SP1": "docs/architecture/security_privacy_v1.md",
    "TD-008-TB": "docs/architecture/trust_bootstrap_v1.md",
    "TD-008C-ACTOR-TERMINAL-PROOF-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P181-actor-terminal-successor.md"
    ),
    "TD-009": "docs/architecture/release_evidence_v1.md",
    "TD-010": "docs/architecture/tooling_and_targets_v1.md",
    "TD-010C-SURFACE-NATIVE-TOPOLOGY-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P182-surface-toolchain-topology-successor.md"
    ),
    "TD-010D-EXACT-UPSTREAM-PROVENANCE-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P185-toolchain-provenance-successor.md"
    ),
    "TD-010E-NATIVE-PREFIX-EVIDENCE-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P197-native-prefix-evidence-successor.md"
    ),
    "TD-011": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-012": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-013": "docs/architecture/security_supply_chain_v1.md",
    "TD-013-P": "docs/architecture/release_publication_transaction_v1.md",
    "TD-014": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-015": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-016": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-017": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-018": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-019": "docs/release/v1_0/technical_decision_ledger.md",
    "TD-015-ABR": "docs/architecture/authority_block_registry_v1.md",
    "TD-015-OC": "docs/architecture/roadmap_output_content_authority_v1.md",
    "TD-015-PROOF": "docs/architecture/roadmap_typed_proof_v1.md",
    "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1.md"
    ),
    "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2.md"
    ),
    "P39-D02-D03-D07-D09-D11-D14-D16": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
        "P39-execution-contract-corrected-adjudication.md"
    ),
    "P39-D01-D04-D08-D10-D11-D12-D14-D15-D16": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
        "P39-execution-contract-corrected-adjudication.md"
    ),
    "P39-D03-D10-D15": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
        "P39-execution-contract-corrected-adjudication.md"
    ),
    "P39-D04-D06-D08-D10-D15": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
        "P39-execution-contract-corrected-adjudication.md"
    ),
    "P39-D01-D16": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
        "P39-execution-contract-corrected-adjudication.md"
    ),
    "P40-PLAN-AUTHORITY-PROJECTION-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P40-plan-authority-cycle-v1.md"
    ),
    "P41-JCS-UINT64-DECIMAL-STRING-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P41-jcs-uint64-encoding-v1.md"
    ),
    "P43-EXACT-PREPRODUCT-BOOTSTRAP-LANE-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P43-workflow-bootstrap-scope-v1.md"
    ),
    "P44-PER-PROCESS-NOFILE-AND-TASK-UPPER-BOUND-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P44-fd-capacity-profile-v1.md"
    ),
    "P45-PUBLICATION-ATTEMPT-ID-PREIMAGE-V1": (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
        "P45-publication-attempt-id-v1.md"
    ),
}
PROOF_LEDGER_SECTION_DECISIONS = {
    "TD-001", "TD-005-WP", "TD-008-CS", "TD-011", "TD-012",
    "TD-014", "TD-015", "TD-016", "TD-017", "TD-018", "TD-019",
}
ARCHITECTURE = (
    ROOT / "docs/architecture/execution_kernel_v1.md",
    ROOT / "docs/architecture/execution_kernel_memrt_binding_v1.md",
    ROOT / "docs/architecture/memory_language_api_v1.md",
    ROOT / "docs/architecture/actor_runtime_v1.md",
    ROOT / "docs/architecture/actor_task_entry_abi_v1.md",
    *DECISION_DOCUMENTS.values(),
    ROOT / "docs/architecture/surface_execution_and_evidence_v1.md",
    ROOT / "docs/architecture/security_supply_chain_v1.md",
    ROOT / "docs/architecture/release_evidence_v1.md",
    ROOT / "docs/architecture/tooling_and_targets_v1.md",
)
CANONICAL_PREIMAGES = {
    "docs/architecture/scalar_abi_v1.md": (
        "schema=tetra.scalar.source-semantics.v1",
        "schema=tetra.scalar.trap-abi.v1",
        "schema=tetra.scalar.physical-abi.v1\ntarget=linux-x64-sysv",
        "schema=tetra.scalar.physical-abi.v1\ntarget=windows-x64-win64",
        "schema=tetra.scalar.physical-abi.v1\ntarget=macos-x64-sysv",
        "schema=tetra.scalar.physical-abi.v1\ntarget=linux-x32-sysv-x32",
        "schema=tetra.scalar.physical-abi.v1\ntarget=linux-x86-sysv-i386",
        "schema=tetra.scalar.physical-abi.v1\ntarget=wasm32-wasi",
        "schema=tetra.scalar.physical-abi.v1\ntarget=wasm32-web",
    ),
    "docs/architecture/object_contract_digest_table_v1.md": (
        "schema=tetra.tobj.object-contract-registry-schema.v1",
    ),
    "docs/architecture/runtime_object_trust_manifest_v1.md": (
        "schema=tetra.runtime-object-trust-manifest.v1",
    ),
    "docs/architecture/execution_kernel_v1.md": (
        "tetra.exec.provider.v1",
        "tetra.exec.native-io-provider.v1",
        "tetra.exec.dispatch-consumer.v1",
        "tetra.exec.layout.v1",
        "tetra.exec.physical-abi.v1",
        "tetra.exec.contract.v1",
        "tetra.exec.program-dispatch-registry.grammar.v1",
        "tetra.exec.blocking-io-descriptor.v1",
        "tetra.exec.reactor-descriptor.v1",
    ),
    "docs/architecture/execution_kernel_memrt_binding_v1.md": (
        "schema=tetra.memrt.status-abi.v2",
        "schema=tetra.memrt.lifecycle-binding.v1",
        "schema=tetra.runtime.memory.v4",
        "schema=tetra.memory-report.v2",
        "schema=tetra.memrt.full-provider-contract.v3",
        "schema=tetra.memory.domain-binding.v1",
        "schema=tetra.memrt.remote-route-layout.v1",
        "schema=tetra.memrt.typed-owner-directory-layout.v2",
        "schema=tetra.memory.domain-owner-layout.v1",
        "schema=tetra.memrt.allocator-authority-layout.v1",
        "schema=tetra.memrt.process-root-layout.v2",
        "schema=tetra.memrt.kernel-extension.symbol-contract.v1",
        "schema=tetra.memrt.typed-owner-bind.symbol-contract.v1",
        "schema=tetra.memrt.kernel-extension.provider-contract.v1",
        "tetra.memrt.kernel-extension.physical-abi.v1",
        "tetra.memrt.typed-owner-bind.physical-abi.v1",
        "schema=tetra.memrt.worker-tls-control.v1",
    ),
    "docs/architecture/memory_language_api_v1.md": (
        "schema=tetra.memory.language.source-api.v1",
        "schema=tetra.memory.language.physical-abi.v1",
        "schema=tetra.call-abi.linux-x64.v3",
    ),
    "docs/architecture/island_runtime_v1.md": (
        "schema=tetra.memory.island-layout.v2",
        "schema=tetra.runtime.island-reset.transaction.v2",
        "schema=tetra.memrt.island-backing-open.symbol-contract.v1",
        "schema=tetra.memrt.island-backing-close.symbol-contract.v1",
        "tetra.memrt.island-backing-open.physical-abi.v1",
        "tetra.memrt.island-backing-close.physical-abi.v1",
        "schema=tetra.memrt.island-backing.provider-contract.v1",
        "schema=tetra.memrt.island-backing.consumer-contract.v1",
        "schema=tetra.memrt.teardown-plan-capacity.v5",
    ),
    "docs/architecture/actor_runtime_v1.md": (
        "schema=tetra.actor.runtime.base-physical-abi.v1",
        "tetra.actor.activation-descriptor.v1",
    ),
    "docs/architecture/actor_runtime_integrated_v1.md": (
        "schema=tetra.actor.terminal-inventory-entry.v1",
        "schema=tetra.actor.terminal-group.core-local.v1",
        "schema=tetra.actor.terminal-group.structured-scope.v1",
        "schema=tetra.actor.terminal-group.relations-registry.v1",
        "schema=tetra.actor.terminal-group.kernel-actor-execution.v1",
        "schema=tetra.actor.terminal-group.kernel-scope-deadline.v1",
        "schema=tetra.actor.terminal-group.supervision-factory.v1",
        "schema=tetra.runtime-handle.terminal-receipt.v1",
        "schema=tetra.actor.runtime.integrated.v1",
    ),
    "docs/architecture/actor_task_composite_layout_v1.md": (
        "schema=tetra.actor-task.composite-layout.v1",
    ),
    "docs/architecture/actor_task_entry_abi_v1.md": (
        "schema=tetra.actor-task.entry-abi.linux-x64.v1",
    ),
    "docs/architecture/actor_task_program_registry_v1.md": (
        "schema=tetra.actor-task.program-registry.linux-x64.v1",
    ),
    "docs/architecture/actor_structured_scope_v1.md": (
        "schema=tetra.actor.scope-ref.physical-abi.v1",
        "schema=tetra.actor.task-result-transfer-plan.v1",
        "schema=tetra.actor.structured-scope.physical-abi.v1",
    ),
    "docs/architecture/actor_language_api_v1.md": (
        "schema=tetra.actor.language.physical-abi.v1",
        "schema=tetra.actor.language.source-api.v1",
        "schema=tetra.actor.task-result-header.physical-abi.v1",
    ),
    "docs/architecture/actor_wire_v1.md": (
        "schema=tetra.actor.wire.physical-abi.v1",
    ),
    "docs/architecture/actor_relations_supervision_v1.md": (
        "schema=tetra.actor.relations-supervision.physical-abi.v1",
    ),
    "docs/architecture/supervisor_factory_registry_v1.md": (
        "schema=tetra.supervisor.factory-registry.v1",
    ),
    "docs/architecture/actor_distribution_v1.md": (
        "schema=tetra.actor.distribution.physical-abi.v1",
        "schema=tetra.actor.node-identity.physical-abi.v1",
    ),
    "docs/architecture/surface_execution_and_evidence_v1.md": (
        "tetra.surface.descriptor.v1",
        "tetra.exec.program-dispatch-registry.v1",
        "tetra.surface.gpu-program-semantic.v1|id=1",
        "tetra.surface.gpu-program-semantic.v1|id=2",
        "tetra.surface.gpu-program-semantic.v1|id=3",
        "tetra.surface.gpu-microop-registry.v1",
    ),
    "docs/architecture/surface_web_host_v1.md": (
        "tetra.surface.web-handoff.v1",
    ),
    "docs/architecture/surface_display_list_v1.md": (
        "tetra.surface.display-list.v1",
    ),
    "docs/architecture/surface_text_editing_v1.md": (
        "tetra.surface.text-editing.v1",
    ),
    "docs/architecture/surface_web_semantic_mirror_v1.md": (
        "schema=tetra.surface.web-semantic-mirror.v1",
    ),
    "docs/architecture/trust_bootstrap_v1.md": (
        "schema=tetra.actor.node-tls-credential-profile.v1",
    ),
}
CANONICAL_DOCUMENT_AUTHORITY_EXTRAS = {
    "docs/architecture/security_supply_chain_v1.md": (
        "schema=tetra.security.supply-chain.v1",
    ),
    "docs/architecture/surface_host_capability_bootstrap_v1.md": (
        "schema=tetra.security.surface-host-capability.v1",
    ),
    "docs/architecture/runtime_object_trust_manifest_v1.md": (
        "schema=tetra.security.runtime-object-trust.v1",
    ),
    "docs/architecture/execution_kernel_v1.md": (
        "schema=tetra.security.execution-kernel-binding.v3",
        "schema=tetra.security.execution-kernel.v1",
    ),
    "docs/architecture/execution_kernel_memrt_binding_v1.md": (
        "schema=tetra.security.control-seal-evidence.v1",
        "schema=tetra.security.kernel-memrt-combined.v1",
        "schema=tetra.security.memrt-binding.v1",
        "schema=tetra.memrt.ordered-provider-symbol-registry.v1",
    ),
    "docs/architecture/actor_task_composite_layout_v1.md": (
        "schema=tetra.actor.shadow-context-sidecar.v1",
    ),
    "docs/architecture/actor_distribution_v1.md": (
        "schema=tetra.security.actor-distribution-binding.v3",
        "schema=tetra.security.actor-distribution.v1",
    ),
    "docs/architecture/trust_bootstrap_v1.md": (
        "schema=tetra.security.actor-credential-runtime.v1",
        "schema=tetra.security.trust-bootstrap-binding.v3",
        "schema=tetra.security.trust-bootstrap-public.v1",
    ),
}
CANONICAL_DOCUMENT_AUTHORITY_MARKERS = {
    path: tuple(sorted(
        CANONICAL_PREIMAGES.get(path, ())
        + CANONICAL_DOCUMENT_AUTHORITY_EXTRAS.get(path, ()),
        key=lambda marker: marker.encode("utf-8"),
    ))
    for path in sorted(
        set(CANONICAL_PREIMAGES) | set(CANONICAL_DOCUMENT_AUTHORITY_EXTRAS),
        key=lambda value: value.encode("utf-8"),
    )
}
TEXT_AUTHORITIES = (
    ROADMAP, LEDGER, SCOPE_DECISIONS, GRAPH, TASK_IO, COVERAGE,
    EVIDENCE_CONTRACTS, EXTERNAL_CAPABILITIES,
) + ARCHITECTURE

GRAPH_TOP_FIELDS = {
    "schema", "task_count", "selection_order", "task_io_authority",
    "coverage_authority", "conditional_edges", "iteration_contract",
    "external_action_allowlist", "evidence_contract_authority",
    "external_capability_authority", "scheduler_states",
    "selection_algorithm", "wait_rule", "tasks",
    "max_concurrent_task_worktrees", "lane_order", "lane_order_sha256",
}
UNIFIED_GRAPH_TOP_FIELDS = GRAPH_TOP_FIELDS | {
    "bootstrap_boundary", "bootstrap_hard_edge_count", "bootstrap_task_count",
    "bootstrap_tasks", "boundary_hard_edge_count", "conditional_edge_count",
    "product_hard_edge_count", "product_task_count",
    "publication_attempt_identity", "unified_hard_edge_count",
    "unified_node_count",
}
GRAPH_TASK_FIELDS = {
    "id", "phase", "title", "barrier", "lane", "lane_rank",
    "hard_predecessors", "required_outcomes", "decisions",
    "io_contract_id", "evidence_contract_id", "external_requirements",
    "external_gate", "next_tasks",
    "authored_task_detail",
}
AUTHORED_TASK_DETAIL_FIELDS = {
    "files", "implement", "focused", "integration", "artifact", "done",
    "forbidden", "residual_nonclaims", "invalidates",
}
UNIFIED_PRODUCT_TASK_FIELDS = GRAPH_TASK_FIELDS | {
    "scope", "execution_epoch", "unified_barrier",
    "unified_hard_predecessors", "bootstrap_requirements",
}
UNIFIED_BOOTSTRAP_TASK_FIELDS = {
    "id", "scope", "phase", "title", "execution_epoch", "barrier",
    "unified_barrier", "lane", "lane_rank", "hard_predecessors",
    "unified_hard_predecessors", "required_outcomes", "decisions",
    "io_contract_id", "evidence_contract_id", "proof_ownership",
    "resource_profile", "parallel_sublanes_after",
    "integration_acceptance_after", "external_requirements", "external_gate",
    "next_tasks", "next_task_rule", "authored_task_detail",
}
IO_TOP_FIELDS = {
    "schema", "task_count", "graph_sha256", "execution_model", "path_rule",
    "lock_rule", "path_roles", "environment_bindings", "resource_profiles",
    "network_destination_sets", "rollback_profiles", "parallel_cohorts",
    "tasks", "product_task_count", "bootstrap_task_count",
    "unified_task_count", "fd_accounting_rule", "bootstrap_tasks",
}
IO_TASK_FIELDS = {
    "id", "task_id", "cwd", "paths", "locks", "commands",
    "resource_profile", "network_destination_set", "rollback_profile",
    "generated_outputs", "negative_tests", "evidence_requirements",
    "runtime_failure_rollback", "failure_policy",
    "proof_contract_ref",
    "declared_output_locators", "command_output_edges",
}
IO_BOOTSTRAP_TASK_FIELDS = IO_TASK_FIELDS | {
    "scope", "proof_ownership", "next_task_rule",
}
PATH_FIELDS = {
    "locator", "kind", "role", "scope", "access", "producer",
    "baseline_producer", "output_owner", "producer_closure",
    "baseline_state", "digest_rule",
}
COMMAND_FIELDS = {
    "id", "class", "shell", "argv", "environment", "environment_refs",
    "cwd_ref", "expected_exit", "timeout_seconds",
}
COMMAND_OUTPUT_EDGE_FIELDS = {
    "locator", "producer_command_id", "transform_index",
    "publication_boundary",
}
PROFILE_FIELDS = {
    "wall_seconds", "cpu_seconds", "rss_bytes", "pids", "per_process_nofile",
    "fd_upper_bound",
    "stdout_bytes", "stderr_bytes", "workspace_bytes", "retries", "network",
}
ROLLBACK_FIELDS = {"on_failure", "cleanup", "user_root", "integration"}
PARALLEL_COHORT_FIELDS = {
    "id", "base_task", "members", "merge_order", "integrator",
    "member_base_policy", "child_reseal_policy",
}
EVIDENCE_TOP_FIELDS = {
    "schema", "task_count", "task_io_sha256", "development_evidence_rule",
    "independence_rule", "contracts", "product_task_count",
    "bootstrap_task_count", "unified_task_count", "bootstrap_contracts",
}
EVIDENCE_BOOTSTRAP_FIELDS = {
    "id", "task_id", "scope", "task_dispatch_id", "claim_ids",
    "evidence_class", "evidence_artifact", "generated_outputs",
    "negative_tests", "evidence_requirements", "resource_profile",
    "task_specific_requirements", "validator_dispatch",
    "proof_ownership", "capture_producer_command_id",
    "proof_engine_command_ids", "seal_verifier_command_id",
    "raw_input_binding", "runtime_failure_rollback", "failure_behavior",
    "proof_contract_ref",
}
EVIDENCE_FIELDS = {
    "id", "task_id", "task_dispatch_id", "claim_ids", "evidence_class", "producer",
    "domain_validator", "seal_verifier", "evidence_artifact",
    "generated_outputs", "negative_tests", "task_specific_requirements",
    "validator_dispatch", "runtime_failure_rollback",
    "envelope_schema", "raw_input_binding", "promotion_eligible",
    "path_closure_binding", "invalidation_axes", "failure_behavior",
    "proof_contract_ref",
}
NATIVE_PREFIX_TASK_IDS = frozenset({
    "V1-000A", "V1-000H", "V1-000B", "V1-000",
})
EVIDENCE_REQUIREMENT_FIELDS = {
    "id", "claim_id", "claim_contract_sha256", "ordered_command_ids",
    "artifact_validators", "pass_predicate",
}
EVIDENCE_REQUIREMENT_PREDICATE_FIELDS = {
    "predicate_id", "predicate_parameters", "expected_verdict",
    "producer_verdict_visible",
}
EVIDENCE_ARTIFACT_CONTRACT_FIELDS = {
    "locator", "content_contract_kind", "schema_id",
    "predicate_module_id", "predicate_parameters_sha256",
    "validator_command_id",
}
EVIDENCE_VALIDATOR_DISPATCH_FIELDS = {
    "dispatch_id", "task_dispatch_id", "validator_argv_command_id",
    "source_package", "source_digest_binding", "ordered_task_command_ids",
    "raw_command_result_schema", "artifact_contracts", "pass_predicate",
}
EVIDENCE_DISPATCH_PREDICATE_FIELDS = {
    "predicate_id", "required_claim_ids", "proof_contract_sha256",
    "producer_verdict_visible",
}

# P145/P149 select one full typed proof authority.  Task-I/O, evidence and the
# invalidation graph may carry this five-field join only; a copied proof object
# is a competing authority and is rejected by the exact-key checks below.
PROOF_REF_FIELDS = {
    "task_id", "task_semantic_sha256", "proof_contract_sha256",
    "expanded_case_count", "expanded_case_manifest_sha256",
}
PROOF_REGISTRY_FIELDS = {
    "schema", "product_task_count", "bootstrap_task_count",
    "unified_task_count", "proof_profile", "proof_contracts",
}
PROOF_PROFILE_FIELDS = {
    "schema", "opcode_signatures", "predicate_modules",
    "mutation_operators", "exit_classes", "diagnostic_codes",
    "rollback_profiles", "limits",
    "proof_profile_sha256",
}
PROOF_OPCODE_SIGNATURE_FIELDS = {
    "opcode", "operand_roles", "stack_input_types", "stack_output_types",
    "terminal",
}
PROOF_PROFILE_LIMIT_FIELDS = {
    "maximum_task_contract_jcs_bytes_u64", "maximum_selector_items",
    "maximum_family_expanded_cases", "maximum_manifest_jcs_bytes_u64",
    "maximum_total_expanded_cases", "maximum_identifier_utf8_bytes",
    "maximum_path_utf8_bytes",
}
PROOF_PARAMETER_FIELD_FIELDS = {
    "name", "value_type", "required", "maximum_items",
    "maximum_utf8_bytes",
}
PROOF_OPCODE_FIELDS = {"opcode", "operand_names"}
PROOF_PREDICATE_MODULE_FIELDS = {
    "predicate_module_id", "input_type_ids", "output_type_id",
    "parameter_fields", "opcode_program", "maximum_steps",
    "maximum_stack_depth", "pass_exit_class", "reject_exit_class",
    "implementation_owner_ids",
}
PROOF_MUTATION_OPERATOR_FIELDS = {
    "mutation_operator_id", "target_kind_ids", "parameter_fields",
    "maximum_steps", "maximum_mutated_bytes_u64", "failure_atomicity",
}
PROOF_EXIT_CLASS_FIELDS = {"exit_class", "exit_code"}
PROOF_DIAGNOSTIC_FIELDS = {"diagnostic_code", "exit_class"}
PROOF_ROLLBACK_PROFILE_FIELDS = {
    "profile_id", "trigger_boundary", "ordered_actions", "retry_policy",
    "idempotence", "preserved_raw_evidence", "forbidden_cleanup",
    "final_predicate",
}
TASK_PROOF_CONTRACT_FIELDS = {
    "schema", "task_id", "task_semantic_sha256", "proof_profile_sha256",
    "runner_binding", "done_claims", "forbidden_rules",
    "universal_case_families", "domain_failure_cases",
    "rollback_profile_bindings", "expanded_case_count",
    "expanded_case_manifest_sha256", "proof_contract_sha256",
}
PROOF_DONE_CLAIM_FIELDS = {
    "claim_id", "claim_kind", "summary", "provenance_text_sha256",
    "producer_command_ids", "input_locator_ids", "output_locator_ids",
    "validator_binding_ids", "predicate_module_id", "predicate_parameters",
    "expected_verdict", "invalidates_on",
}
PROOF_FORBIDDEN_RULE_FIELDS = {
    "rule_id", "rule_kind", "summary", "provenance_text_sha256",
    "boundary_id", "predicate_module_id", "predicate_parameters",
    "required_case_ids",
}
PROOF_UNIVERSAL_FAMILY_FIELDS = {
    "family_id", "family_kind", "selector_kind", "selector_ids",
    "operator_bindings", "combination_rule", "case_id_rule",
    "expected_expanded_case_count",
}
PROOF_OPERATOR_BINDING_FIELDS = {
    "mutation_operator_id", "mutation_parameters", "expected_exit_class",
    "expected_exit_code", "expected_diagnostic_code", "expected_verdict",
    "fault_point_id", "rollback_profile_id",
}
PROOF_DOMAIN_CASE_FIELDS = {
    "case_id", "case_kind", "rule_ids", "fixture_binding",
    "mutation_operator_id", "mutation_parameters", "runner_binding_id",
    "expected_exit_class", "expected_exit_code", "expected_diagnostic_code",
    "expected_verdict", "state_before_predicate_id",
    "state_after_predicate_id", "rollback_profile_id",
    "evidence_output_locator_ids", "invalidated_consumer_ids",
}
PROOF_RUNTIME_FIXTURE_FIELDS = {
    "kind", "fixture_locator_id", "baseline_sha256", "target_kind",
    "json_pointer", "byte_offset_u64", "byte_length_u64", "cap_field_id",
    "fault_point_id",
}
PROOF_STATIC_FIXTURE_FIELDS = {
    "kind", "graph_authority_id", "json_pointer", "baseline_sha256",
    "fault_point_id",
}
PROOF_ROLLBACK_BINDING_FIELDS = {
    "profile_id", "activation_predicate_id", "applicable_fault_point_ids",
}
PROOF_RUNNER_IN_TASK_FIELDS = {
    "mode", "runner_binding_id", "runner_command_id",
}
PROOF_RUNNER_RETROSPECTIVE_FIELDS = {
    "mode", "runner_binding_id", "mutation_corpus_owner_task_id",
    "replay_acceptance_owner_task_id", "product_dispatch_before_replay",
    "provisional_receipt_schema", "replay_target_task_ids",
}
PROOF_CASE_MANIFEST_FIELDS = {
    "schema", "product_task_count", "bootstrap_task_count",
    "unified_task_count", "expanded_case_count", "task_case_manifests",
}
PROOF_TASK_CASE_MANIFEST_FIELDS = {
    "task_id", "task_semantic_sha256", "expanded_case_count",
    "expanded_case_manifest_sha256", "cases",
}
EXPANDED_PROOF_CASE_FIELDS = {
    "case_id", "task_id", "source_kind", "source_id", "selector_kind",
    "selector_id", "selector_sha256", "mutation_operator_id",
    "mutation_parameters", "runner_binding_id", "fault_point_id",
    "expected_exit_class", "expected_exit_code", "expected_diagnostic_code",
    "expected_verdict", "rollback_profile_id", "state_before_predicate_id",
    "state_after_predicate_id", "evidence_output_locator_ids",
    "invalidated_consumer_ids",
}
PRODUCER_FIELDS = {
    "source_package", "binary_name", "command_id", "process_identity",
    "ci_job_id", "reads", "writes",
}
DOMAIN_VALIDATOR_FIELDS = {
    "source_package", "binary_name", "command_id", "process_identity",
    "ci_job_id", "raw_input", "producer_verdict_visible", "writes",
}
SEAL_VERIFIER_FIELDS = {
    "source_package", "binary_name", "command_id", "process_identity",
    "ci_job_id", "candidate_execution", "writes",
}
CAPABILITY_TOP_FIELDS = {
    "schema", "capability_count", "missing_default", "secret_rule",
    "dispatch_rule", "capabilities",
}
CAPABILITY_FIELDS = {
    "capability_id", "kind", "probe_task", "consumers", "profile_input",
    "profile_producer", "dispatch_requirement", "lease_mode",
    "receipt_binding", "receipt_schema", "credential_names",
    "authorization_classes", "network_destination_set", "freshness",
    "invalidation", "failure_codes", "missing_behavior",
}

MAIN_DECISIONS = (
    *(f"TD-{index:03d}" for index in range(1, 8)),
    "TD-007-T",
    "TD-008",
    "TD-008-TB",
    "TD-008-CS",
    *(f"TD-{index:03d}" for index in range(9, 20)),
)
POST_MAIN_DECISIONS = (
    "TD-021", "TD-020",
    *(f"TD-{index:03d}" for index in range(22, 36)),
)
TD019_FAMILY_HEADINGS = (
    "## TD-019 — Closed G5, Graphify and rank-5 closeout receipts",
    "## Successor TD-019-V2 — Provenance-bound G5 V2 and rank-5 closeout",
    "## Successor TD-019-V3 — Atomic evidence closure and zero-blocker transition",
    "## Successor TD-019-V4 — 162-row atomic evidence closure",
    "## Successor TD-019-V5 — 199-row atomic evidence closure",
)
TD019_HISTORICAL_PREFIX_BYTES = 322538
TD019_HISTORICAL_PREFIX_SHA256 = (
    "fdef402952dcee7474904baa98d0825027d0417e7cca64801998c90644c375c9"
)
TD019_ACTIVE_SOURCE_DIGESTS = {
    "docs/contracts/actors/remote-semantic-ir-causal-sources.v3.json":
        "134d3e0d541790ab7f6c80f581d9d508d180d14ec20d272aa72fef63aa54cec5",
    "docs/contracts/actors/remote-semantic-ir-causal-sources.v4.json":
        "54152bdb22c62209721afc36568b21591b40729bffa7b6615e226b1ede188eb9",
    "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json":
        "3aa37205a13d4f8390d54ec9e444a92d07bf5a9c6a6b123da6fe08c6cc7c8f0e",
    "docs/contracts/release/v1-line-length-machine-artifacts.v1.json":
        "613bf570d7942b414a8f5249662b0e878c788d5ecc159100d519b7f730b72254",
    "docs/contracts/release/v1-line-length-machine-artifacts.v2.json":
        "a3b1497c9a6fe5c32d83a544524f4ad6f8b27db8751e8766cf6cbec6265f58ed",
    "docs/contracts/release/v1-line-length-machine-artifacts.v3.json":
        "0525a6bb0e29943d5516a413dbb8f1b4b6f36d3959ad1f56e7ca08b1cb2ccfa0",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P746.md":
        "400ce81ff93e39f084f72fb13a77e42d1d5bc6887aa6814cfa02f7f5dc00e215",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P750.md":
        "35132441d7cb8d4575f29ce3d8e8a4a50f5242cb976cf786bf9605d0092bd66f",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P751.md":
        "549b16f0a039e14e585ec9cd00c5c46dd7056bd0a19ea5a4defce9686e45a603",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P754.md":
        "8b7051ae86a0fd669ac56ab1633cdf19122332dab40e3b87340d22d4926e21f0",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P755.md":
        "7ad3fd034f50a0d0f3c19f991788da362723d912f7610f7fd48d3aed0815cb39",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P756.md":
        "3a62722e81d9d490ec28fdd1cb488c6d65fb77981d88da5174c2d0243e56bbf7",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P758.md":
        "5bf08775b678676ce882157bb5818d778eb18f3788cfd4dbae159a940bcbdf55",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P759.md":
        "8fff80feaef5fc85ee8e50b2b8fc11ff59180b2175e5c7b9a9ba8e4f5c6b5b96",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P760.md":
        "366b63039d0e0c3a120676acd29a617353ba5ff95f003828a86cd466cb4f4d63",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P763.md":
        "b40dce6f85022257997875bcca7a5d75a59a51d1c3f5d9a3322b14c468330fea",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P764.md":
        "efc6734365a772607ee9c25d3efe0c74ebb71a350f57b96a1eeabd8b25930fc1",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P769.md":
        "5e83a2f43311414d12bfd2837aa0d479542e4b437abf19c4eaa3ef584c5d0b83",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P770.md":
        "5fe8ce5d00cb905677fd1aed74db119d6a7c75982b9d4cc99eb53e9f003dee08",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/incoming/P771.patch":
        "3974612631292f4591569edfe347c5fe85f32e87c0a86e1ea1e7552c54ea87c6",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P771.md":
        "8a6194d1e64e45c84eacaf4070171c463ee599d748198790ebbeb0aa5510c3c7",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/incoming/P790.patch":
        "49461753e39b4ed577822c2068013e71e97a87a4cbadda6e9a4e388461f2c01c",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P790.md":
        "d797775775c97498f21a65b4f9326270f196e589bd4ab84816b0cc0e8da681a7",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P809.md":
        "f9d11297da25606e7564b56ab6107cf65018de401387825e8ba31d3063b4444b",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P810.md":
        "fc4560f197f4d941f6f86c6321ecb58323e1f27dac971a65f44f1cd13e0673b7",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P812.md":
        "ecc54aa356a944a4dbdee4d741f173ee630e8b52523a85221ce99395004f4b11",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P812.md":
        "ae89ac7f17458168e9ba6fda46149e1dbff1e8e84ef9818ceeeb086dc26fa450",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P813.md":
        "300588cb294dd8e99c983a80ba9b49e4c63ac86b5b3ca651833fb60425a1466a",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P814.md":
        "6e16562d619095c7c983608fc5da2baeaa724d61580fe85469d221c2adc9f1ab",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P815.md":
        "8c1f30f38c01db82f03f7e51b285aa1696c5804730c5233a0ade0c2ada710f64",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P818.md":
        "21310c2005fa3c86d9b2779573201362e189037cf4dcbcdbe423f6a5e91b9b7a",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P819.md":
        "408279c7cb42c07674d899e89f412b430fb240b7cec2a1e697807729a98684de",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P820.md":
        "9aa2f35574591d085cc7c6fae515936f9a09420be18fdcc72fd6ce1c45a1aa07",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P827.md":
        "ecab7620954c28fdd2086d0ebed2ebfce7c1a107985a2aaa32ff80fbd92481bb",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P819.md":
        "0d2bbb42872c540f58a1e2b038415ed940eff1022fb1766c6e19a0705f75595c",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P820.md":
        "917eb2c39583a233670cdb0b3dc48c11f20519ec4153721b13165f2a7cc67154",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P817-p31-v4-causal-authority.md":
        "ed8cc2cecc20c64bb3a0db0621d8d5c42baa04544b51559ae456517f4341e089",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P828-p31-v5-g8-causal-authority.md":
        "efd766d6507e88f3117bdbe8d46582600c4a8c8e25d0e6eb2d96668d1daa5f3b",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/"
    "test_blocker_burndown.py":
        "c36fe145bfcb290d5ee1aa2ed53761a8b3ccf2fd877bc5ad3cdb2560f6282803",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/"
    "test_execute_zero_blocker_transition_plan_v1_archive.py":
        "8b6cdf46b56961c5cdc4113cd227e7458113f706a7313fa23f3ab42d2e741bce",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/"
    "zero-blocker-transition-plan.v3.json":
        "a110aca45b1be9072dca7bbb60b1d4b43657baf97add51f942ed587d1976d463",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/"
    "zero-blocker-transition-plan.v3.schema.json":
        "92286513f94191df4a414392c4c819464b44f9eec3dbc284a9d4ea142de5715d",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/"
    "execute_zero_blocker_transition_plan_v3.py":
        "61e6d28d125e51d47e5b5c14e2391ba778467c3fbc578aff48f8bbf9ac768899",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/"
    "test_execute_zero_blocker_transition_plan_v3.py":
        "0ec1d84995f31d6391c5d2a39f7a44b24569e9e544e70c911f440ed9ca0e25f6",
}
TD019_ACTIVE_ADR_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2.md"
)
TD019_OBSERVED_ADR_V1_SHA256 = (
    "eb01013b2c3c04864caf5099235d76927178eb93ba90572142f7d5995c3b263d"
)
TD019_REJECTED_STALE_ADR_V1_SHA256 = (
    "f91e81beccbf9984ea20917f240b48790343951f3bda6ade02cf4f3dce6fcf07"
)
TD019_V5_PREBOUNDARY = (
    "The V5 preboundary is exactly admitted 193, CLOSED 20, live P0/P1 "
    "3/164."
)
TD019_V5_TERMINAL = (
    "Its terminal is admitted 199, CLOSED 193, live P0/P1 0/0, closed "
    "P0/P1 3/190, duplicate 5, rejected 1."
)
TD019_V5_SUCCESSOR_VECTOR = (
    "P746-P1-01",
    "P750-P1-01",
    "P751-P1-01",
    "P751-P1-02",
    "P754-P1-03",
    "P755-P1-01",
    "P755-P1-02",
    "P755-P1-03",
    "P756-P1-01",
    "P756-P1-02",
    "P758-P1-04",
    "P759-P1-05",
    "P760-P1-01",
    "P769-P1-01",
    "ROOT-P1-ADMISSION-POSTSTATE-01",
    "P773-P1-01",
    "P774-P1-01",
    "P780-P1-01",
    "P781-P1-01",
    "ROOT-P1-P787-POSTSTATE-01",
    "P791-P1-01",
    "P792-P1-01",
    "P794-P1-01",
    "P794-P1-02",
    "P794-P1-03",
    "P798-P0-01",
    "P798-P1-02",
    "P802-P0-01",
    "P802-P1-02",
    "P805-P1-01",
    "P808-P1-01",
    "ROOT-P1-P809-POSTSTATE-01",
    "ROOT-P1-P809-POSTSTATE-02",
    "P812-P1-01",
    "P815-P1-01",
    "P818-P1-01",
    "ROOT-P1-P826-RENDER-G7-01",
)
WORKFLOW_REL = ".workflow/tetra-v1-roadmap-ultra-rearchitecture"
TD019_M02_DISCOVERY_BEGIN = "M02_DISCOVER_V1_BEGIN"
TD019_M02_DISCOVERY_END = "M02_DISCOVER_V1_END"
TD019_M02_DISCOVERY_ROWS = (
    "DOMAIN|tests|test_capture_pre_g5_domain_evidence.py",
    "PREREQUISITE|tests|test_capture_pre_g5_prerequisite_evidence.py",
    "G5_CHECK|tests|test_run_g5_check_evidence.py",
    "G5_RECEIPT|tests|test_capture_g5_validation_receipt.py",
    "ZERO_TRANSITION|verification|test_execute_zero_blocker_transition_plan_v3.py",
)
TD019_M02_PROVENANCE_BEGIN = "M02_REPAIR_PROVENANCE_V1_BEGIN"
TD019_M02_PROVENANCE_END = "M02_REPAIR_PROVENANCE_V1_END"
TD019_M02_REPAIR_PROVENANCE = (
    (
        "AUTHOR_RESULT", "P691", f"{WORKFLOW_REL}/results/P691.md", 8214,
        "5a81d1e5a49fe6b6faad82ec4dd38aadeea456bed847e8bced5d31d440c41b43",
    ),
    (
        "REVIEW_RESULT", "P698", f"{WORKFLOW_REL}/results/P698.md", 7403,
        "e114f145fcabeb74992ae1b4331979b85745f182f1dc918a841c1c347737dd28",
    ),
    (
        "REVIEW_RESULT", "P699", f"{WORKFLOW_REL}/results/P699.md", 9802,
        "af30b97bc77da5b402638dc24490c13cb07810a22d96cec847c6b65e39eb36c2",
    ),
)
CHILD_DECISIONS = tuple(DECISION_DOCUMENTS)
EMBEDDED_DECISIONS = (
    "TD-005-WP",
    "TD-003B-MEMRT-WORKER-TLS-CONTROL-V1",
    "TD-008C-ACTOR-TERMINAL-PROOF-V1",
    "TD-010C-SURFACE-NATIVE-TOPOLOGY-V1",
    "TD-010D-EXACT-UPSTREAM-PROVENANCE-V1",
    "TD-010E-NATIVE-PREFIX-EVIDENCE-V1",
    "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1",
)
ALL_DECISIONS = set(MAIN_DECISIONS + CHILD_DECISIONS + EMBEDDED_DECISIONS)
GRAPH_DECISIONS = ALL_DECISIONS - {
    "ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2",
}
DECISION_AUTHORITY = (
    "user-delegated autonomous technical adjudication by\nGPT-5.6 Sol Ultra"
)
EXPECTED_CONDITIONAL_EDGES = {
    ("V1-135A", "A7_RC_GO", "V1-135B"),
    ("V1-136", "FINAL_ELIGIBLE", "V1-140"),
    ("V1-144A", "A7_FINAL_GO", "V1-144B"),
}
EXPECTED_EXTERNAL_ALLOWLIST = {
    "A7-RC", "A7-FINAL", "credentials-or-private-key-access",
    "legal-token-or-signature", "irreversible-external-write",
}
EXPECTED_EXTERNAL_GATES = {"V1-135A": "A7-RC", "V1-144A": "A7-FINAL"}
EXPECTED_HARD_PREDECESSOR_EDGES = 306
EXPECTED_CRITICAL_ANCESTRY = {
    ("V1-000A", "V1-000H"),
    ("V1-000H", "V1-000B"),
    ("V1-000B", "V1-000"),
    ("V1-032R", "V1-021"),
    ("V1-032R", "V1-022"),
    ("V1-032R", "V1-041"),
    ("V1-032R", "V1-068"),
    ("V1-101T", "V1-033"),
    ("V1-101T", "V1-041"),
    ("V1-101T", "V1-071"),
    ("V1-101T", "V1-073"),
    ("V1-033", "V1-043"),
    ("V1-043", "V1-076B"),
    ("V1-023A", "V1-023I"),
    ("V1-023B", "V1-024"),
    ("V1-066A", "V1-066E"),
    ("V1-066E", "V1-068"),
    ("V1-066E", "V1-077"),
}
EXPECTED_SPLIT_DIRECT_PREDECESSORS = {
    "V1-000A": set(),
    "V1-000H": {"V1-000A"},
    "V1-000B": {"V1-000H"},
    "V1-000": {"V1-000B"},
    "V1-021": {"V1-020", "V1-032R"},
    "V1-023A": {"V1-021", "V1-022"},
    "V1-023B": {"V1-023A"},
    "V1-023I": {"V1-023B"},
    "V1-024": {"V1-023I"},
    "V1-043": {"V1-033", "V1-040", "V1-041", "V1-042"},
    "V1-066A": {"V1-065"},
    "V1-066B": {"V1-066A"},
    "V1-066C": {"V1-066A"},
    "V1-066D": {"V1-066A"},
    "V1-066E": {"V1-066B", "V1-066C", "V1-066D"},
    "V1-076B": {"V1-034", "V1-042", "V1-043", "V1-076A"},
    "V1-041P": {"V1-013", "V1-101T"},
    "V1-041T": {"V1-000", "V1-013", "V1-101T"},
    "V1-041V": {"V1-041T"},
    "V1-041S": {"V1-032R", "V1-041P", "V1-041T"},
    "V1-041": {"V1-041S"},
    "V1-050": {
        "V1-000", "V1-041P", "V1-041T", "V1-041S", "V1-045", "V1-101",
    },
    "V1-062A": {"V1-034", "V1-035", "V1-060", "V1-061"},
    "V1-062R": {"V1-042", "V1-062A", "V1-101"},
    "V1-063A": {"V1-041S", "V1-062A", "V1-062R"},
    "V1-064Q": {"V1-063A"},
    "V1-064S": {
        "V1-041", "V1-041S", "V1-041T", "V1-045", "V1-063A", "V1-064Q",
    },
    "V1-065": {"V1-063B", "V1-064S"},
    "V1-068P": {"V1-062R", "V1-064S"},
    "V1-068F": {"V1-062R", "V1-064S", "V1-066E", "V1-067"},
    "V1-068": {"V1-068F", "V1-068P", "V1-069A"},
    "V1-068T": {"V1-068"},
    "V1-069A": {"V1-062R", "V1-063B"},
    "V1-069C": {
        "V1-000", "V1-041P", "V1-041T", "V1-041S", "V1-069A", "V1-069B",
        "V1-100", "V1-101T",
    },
    "V1-070": {"V1-069B", "V1-069C", "V1-101T"},
    "V1-073A": {"V1-066B", "V1-067"},
    "V1-073B": {"V1-073A"},
    "V1-073C": {"V1-073A"},
    "V1-073D": {"V1-073B", "V1-073C"},
    "V1-073E": {"V1-068", "V1-071", "V1-073D"},
    "V1-073R": {"V1-072", "V1-073", "V1-073E"},
    "V1-074": {"V1-069C", "V1-073R"},
    "V1-076E": {"V1-051", "V1-075", "V1-076C", "V1-076D"},
    "V1-077": {"V1-041", "V1-062R", "V1-065", "V1-066E"},
    "V1-081": {"V1-062R", "V1-069C", "V1-100"},
    "V1-078": {
        "V1-050", "V1-068", "V1-068T", "V1-074", "V1-075", "V1-076E",
        "V1-077",
    },
    "V1-080": {"V1-068", "V1-068T", "V1-073E", "V1-079"},
    "V1-082": {"V1-064S", "V1-065", "V1-074", "V1-080", "V1-081"},
    "V1-083": {"V1-064S"},
    "V1-084H": {
        "V1-041V", "V1-074", "V1-075", "V1-076E", "V1-080", "V1-084",
    },
    "V1-085": {
        "V1-068", "V1-068T", "V1-074", "V1-080", "V1-082", "V1-084",
        "V1-084H",
    },
    "V1-104": {"V1-069C", "V1-094", "V1-100", "V1-101"},
}
REMOVED_MONOLITH_TASK_IDS = {"V1-023", "V1-062", "V1-064", "V1-066"}
EXPECTED_EVIDENCE_CONTRACT_AUTHORITY = (
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json"
)
EXPECTED_EXTERNAL_CAPABILITY_AUTHORITY = (
    "docs/contracts/release/v1-external-capabilities.v1.json"
)
EXPECTED_SCHEDULER_STATES = [
    "PENDING",
    "WAITING_EXTERNAL_CAPABILITY",
    "WAITING_EXTERNAL_GATE",
    "READY",
    "RUNNING",
    "DOMAIN_VALIDATING",
    "SEAL_VERIFYING",
    "DONE",
    "FAILED",
    "STALE",
]
EXPECTED_SELECTION_ALGORITHM = (
    "Execute the workflow-bootstrap epoch first. Recompute predecessors, outcomes, "
    "digests and capability receipts; sort every READY task by the selection key; "
    "scan the complete list and greedily select each nonconflicting task. Dispatch "
    "at most four selected tasks and integrate in the same order. Product epoch "
    "readiness remains false until WK-EXE-06 release-publishes "
    "BOOTSTRAP_TRUST_READY and V1-000 acquire-validates its exact receipt."
)
EXPECTED_WAIT_RULE = (
    "A missing capability moves only its consumer and causal descendants to "
    "WAITING_EXTERNAL_CAPABILITY. Only V1-135A and V1-144A use "
    "WAITING_EXTERNAL_GATE. Predicate-conditional legal authorization keeps its "
    "publisher pending until the sealed inventory selects a bound token or canonical "
    "NONE. DAG_DEADLOCK applies only when incomplete tasks exist and none is ready, "
    "running, externally waiting, predicate-conditionally pending or conditionally "
    "waiting."
)
EXPECTED_RAW_INPUT_BINDING = [
    "source_commit",
    "source_tree",
    "authority_manifest_digest",
    "task_io_contract_digest",
    "decision_digests",
    "tool_binary_digests",
    "environment_profile_digest",
    "external_capability_receipt_digests",
]
EXPECTED_EVIDENCE_INVALIDATION = [
    "producer-source-or-binary-change",
    "domain-validator-source-or-binary-change",
    "seal-verifier-source-or-binary-change",
    "schema-or-ABI-or-runtime-change",
    "declared-input-or-decision-change",
    "external-capability-expiry-revocation-or-profile-drift",
]
EXPECTED_EVIDENCE_INVALIDATION_AXES = [
    "source", "toolchain", "action", "image", "target", "schema", "ABI",
    "runtime", "decision", "threshold", "calibration", "corpus", "golden",
    "asset", "font", "host", "external-capability",
]
EXPECTED_EVIDENCE_FAILURE = (
    "reject-without-publication-mutation-and-preserve-raw-bytes"
)
EXPECTED_CAMPAIGN_EVIDENCE_TASKS = {
    "V1-004E", "V1-026", "V1-041S", "V1-045", "V1-051", "V1-052",
    "V1-053", "V1-054", "V1-066E", "V1-069C", "V1-073D", "V1-073E",
    "V1-076A", "V1-082", "V1-084", "V1-084H", "V1-087S", "V1-088",
    "V1-102", "V1-103", "V1-111E", "V1-114E", "V1-123", "V1-124",
    "V1-131", "V1-132", "V1-141",
}
EXPECTED_CAPABILITY_IDS = {
    "CAP-NATIVE-SOURCE-CAPTURE-V1",
    "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1",
    "CAP-A11-N100-HEADED-V1",
    "CAP-A11-TEXT-SWAY19-V1",
    "CAP-EVIDENCE-DUAL-WORM-S3-V1",
    "CAP-GHCR-PUBLICATION-V1",
    "CAP-GITHUB-PROTECTED-FINAL-V1",
    "CAP-GITHUB-PROTECTED-RC-V1",
    "CAP-GITHUB-REQUIRED-CI-V1",
    "CAP-HOMEBREW-TAP-FAST-FORWARD-V1",
    "CAP-LEGAL-AUTHORIZATION-FINAL-V1",
    "CAP-LEGAL-AUTHORIZATION-RC-V1",
    "CAP-PUBLICATION-CREDENTIALS-FINAL-V1",
    "CAP-PUBLICATION-CREDENTIALS-RC-V1",
    "CAP-SURFACE-INPUT-SNAPSHOT-V1",
}
TEXT_EVIDENCE_CLAIMS = {
    "V1-076A": [f"TE-V1-{index:03d}" for index in range(1, 7)],
    "V1-076B": ["TE-V1-013", "TE-V1-018"],
    "V1-076C": [
        "TE-V1-007", "TE-V1-008", "TE-V1-009", "TE-V1-014",
    ],
    "V1-076D": [
        "TE-V1-010", "TE-V1-011", "TE-V1-012", "TE-V1-017",
    ],
    "V1-076E": [
        "TE-V1-015", "TE-V1-016",
        *(f"TE-V1-{index:03d}" for index in range(19, 25)),
    ],
}
EXPECTED_CAPABILITY_SECRET_RULE = (
    "Credential names and scopes are authority; values are never persisted."
)
EXPECTED_CAPABILITY_DISPATCH_RULE = (
    "A scheduler dispatches a consumer only with a current profile-matching receipt "
    "and required lease. A predicate-conditional legal input resolves to canonical "
    "NONE when the sealed inventory predicate is false and requires an external token "
    "only when true. Missing, expired, revoked or drifted receipts close only causal "
    "descendants; unrelated ready tasks continue."
)

EXPECTED_OLD_IDS = {
    *(f"REL-0.{index}" for index in range(1, 6)),
    *(f"REL-1.{index}" for index in range(1, 6)),
    *(f"REL-2.{index}" for index in range(1, 9)),
    *(f"REL-3.{index}" for index in range(1, 7)),
    *(f"REL-4.{index}" for index in range(1, 9)),
    *(f"REL-5.{index}" for index in range(1, 7)),
    *(f"REL-6.{index}" for index in range(0, 24)),
    *(f"REL-7.{index}" for index in range(1, 7)),
    *(f"REL-8.{index}" for index in range(1, 7)),
    *(f"REL-9.{index}" for index in range(1, 7)),
    *(f"REL-10.{index}" for index in range(1, 7)),
    *(f"REL-11.{index}" for index in range(1, 8)),
    *(f"REL-12.{index}" for index in range(1, 8)),
}
EXPECTED_CROSS_PHASE_IDS = {
    *(f"A{index}" for index in range(0, 7)),
    *(f"A{index}" for index in range(8, 13)),
    "A7-RC", "A7-FINAL",
    *(f"P{index:02d}" for index in range(0, 24)),
    *(f"MC-{index:02d}" for index in range(0, 63)),
    *(f"W{index:02d}" for index in range(2, 13)),
}
ACTOR_PREFINAL_REPORTS = (
    "actor-broker-deployment.json",
    "actor-cluster-membership.json",
    "actor-distributed-runtime-v2.json",
    "actor-mailbox-memory.json",
    "actor-runtime-integrated.json",
    "actor-scheduler-linux-x64.json",
    "actor-structured-concurrency.json",
    "actor-supervision.json",
    "actor-terminal-proof.json",
    "actor-transport-security.json",
    "benchmark-rust-c-parity.json",
    "flagship-native-app.json",
    "linux-x64-cet-product-closure.json",
    "surface-native-host.json",
    "surface-text-filesystem-app.json",
)
ACTOR_PREFINAL_PRODUCERS = (
    "V1-074", "V1-071", "V1-069B", "V1-065", "V1-068", "V1-064S",
    "V1-066E", "V1-068F", "V1-068T", "V1-073", "V1-082", "V1-080",
    "V1-084H", "V1-075", "V1-079",
)
ACTOR_REPORT_REGISTRY_ORDER_SHA256 = (
    "3f6406cb4cab115bcfee358b6d8170484fde0dae21578c331035ea166f733209"
)
ACTOR_TERMINAL_RUNTIME_LOCATORS = (
    "compiler/internal/actorsrt/actor_terminal_abi_v1.go",
    "compiler/internal/actorsrt/actor_terminal_proof_v1.go",
    "compiler/internal/buildruntime/execkernel/"
    "actor_terminal_teardown_linux_x64.go",
    "docs/contracts/actors/actor-terminal-proof.v1.schema.json",
    "docs/contracts/actors/actor-terminal-proof.v1.json",
    "reports/v1_0/actors/actor-terminal-proof.json",
)
LEGACY_ACTOR_PREFINAL_REPORTS = (
    "actor-runtime-v2.json",
    "actor-scheduler-linux-x64.json",
    "actor-mailbox-memory.json",
    "actor-structured-concurrency.json",
    "actor-supervision.json",
    "actor-cluster-membership.json",
    "actor-distributed-runtime-v2.json",
    "actor-transport-security.json",
    "actor-broker-deployment.json",
    "surface-native-host.json",
    "surface-text-filesystem-app.json",
    "flagship-native-app.json",
    "benchmark-rust-c-parity.json",
    "runtime-stress-invariants.json",
)
LEGACY_ACTOR_CAPABILITY_MANIFEST_SHA256 = (
    "c5496832ba460a72b95109086e3b2a643803c727729e12f2d30be9f953a4dfc5"
)
LOCAL_RELEASE_ACTOR_MANIFEST_SHA256 = (
    "d681235dc105c263e8cccce40beda9bb4ce86dc3dfcd29f6c87963917b619855"
)
ACTOR_REPORT_ROOT = "reports/v1_0/actors/"
ACTOR_AGGREGATE = ACTOR_REPORT_ROOT + "actor-aggregate.json"
ACTOR_ARTIFACT_HASHES = ACTOR_REPORT_ROOT + "artifact-hashes.json"
ACTOR_FINAL_READINESS = ACTOR_REPORT_ROOT + "final-readiness.json"
EXPECTED_AUTHORITY_PATHS = {
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/architecture/execution_kernel_v1.md",
    "docs/architecture/execution_kernel_memrt_binding_v1.md",
    "docs/architecture/memory_language_api_v1.md",
    "docs/architecture/scalar_abi_v1.md",
    "docs/architecture/actor_runtime_v1.md",
    "docs/architecture/actor_language_api_v1.md",
    "docs/architecture/actor_wire_v1.md",
    "docs/architecture/actor_relations_supervision_v1.md",
    "docs/architecture/supervisor_factory_registry_v1.md",
    "docs/architecture/actor_distribution_v1.md",
    "docs/architecture/surface_display_list_v1.md",
    "docs/architecture/surface_execution_and_evidence_v1.md",
    "docs/architecture/surface_text_editing_v1.md",
    "docs/architecture/surface_web_host_v1.md",
    "docs/architecture/surface_web_semantic_mirror_v1.md",
    "docs/architecture/security_supply_chain_v1.md",
    "docs/architecture/security_privacy_v1.md",
    "docs/architecture/trust_bootstrap_v1.md",
    "docs/architecture/release_publication_transaction_v1.md",
    "docs/architecture/release_evidence_v1.md",
    "docs/architecture/tooling_and_targets_v1.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/release/v1_0/v1_0_scope_decisions.md",
    "docs/contracts/release/v1-roadmap-task-graph.v1.json",
    "docs/contracts/release/v1-roadmap-task-io.v1.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
    "docs/contracts/release/v1-external-capabilities.v1.json",
    "docs/contracts/release/v1-roadmap-coverage.v2.json",
    "scripts/release/v1_0/replay-v1-authority.py",
    "scripts/release/v1_0/validate-v1-roadmap.py",
}

EXPECTED_ROLLBACKS = {
    "reversible-task-worktree": {
        "on_failure": "stop-archive-evidence-and-mark-failed",
        "cleanup": "delete-only-verified-disposable-task-worktree",
        "user_root": "read-only-never-reset-never-clean",
        "integration": "do-not-integrate-failed-task-commit",
    },
    "append-only-publication": {
        "on_failure": "append-partial-or-no-go-receipt-and-stop",
        "cleanup": "no-remote-delete-force-clobber-or-visibility-revert",
        "user_root": "read-only-never-reset-never-clean",
        "integration": "resume-same-bytes-only-with-fresh-a7-and-authorization",
    },
}
EXPECTED_RESOURCE_PROFILES = {
    "standard": {
        "wall_seconds": 7200,
        "cpu_seconds": 7200,
        "rss_bytes": 8589934592,
        "pids": 256,
        "per_process_nofile": 512,
        "fd_upper_bound": 131072,
        "stdout_bytes": 67108864,
        "stderr_bytes": 67108864,
        "workspace_bytes": 17179869184,
        "retries": 0,
        "network": "deny",
    },
    "campaign": {
        "wall_seconds": 43200,
        "cpu_seconds": 43200,
        "rss_bytes": 17179869184,
        "pids": 512,
        "per_process_nofile": 1024,
        "fd_upper_bound": 524288,
        "stdout_bytes": 268435456,
        "stderr_bytes": 268435456,
        "workspace_bytes": 68719476736,
        "retries": 0,
        "network": "deny-except-task-allowlist",
    },
    "external-publication": {
        "wall_seconds": 7200,
        "cpu_seconds": 3600,
        "rss_bytes": 8589934592,
        "pids": 256,
        "per_process_nofile": 512,
        "fd_upper_bound": 131072,
        "stdout_bytes": 67108864,
        "stderr_bytes": 67108864,
        "workspace_bytes": 17179869184,
        "retries": 0,
        "network": "sealed-destinations-only",
    },
    "native-bootstrap-host-pair": {
        "wall_seconds": 15552000,
        "cpu_seconds": 15552000,
        "rss_bytes": 34359738368,
        "pids": 1024,
        "per_process_nofile": 512,
        "fd_upper_bound": 524288,
        "stdout_bytes": 1073741824,
        "stderr_bytes": 1073741824,
        "workspace_bytes": 137438953472,
        "retries": 0,
        "network": "deny",
        "cell_count": 4,
        "base_wall_seconds_per_cell": 3888000,
        "suffix_wall_seconds_per_cell": 3888000,
        "total_wall_seconds_per_cell": 7776000,
        "cells_serial_per_site": 2,
        "sites_parallel": 2,
        "vcpus_per_cell": 1,
        "guest_ram_bytes_per_cell": 8589934592,
        "base_retired_instruction_cap_per_cell": 17592186044416,
        "suffix_retired_instruction_cap_per_cell": 17592186044416,
        "base_output_bytes_per_cell": 68719476736,
        "suffix_output_bytes_per_cell": 68719476736,
        "minimum_retired_instructions_per_second": 4525000,
        "build_jobs": 1,
        "credit_transfer_between_base_and_suffix": False,
        "deadline_extensions": 0,
    },
    "native-source-capture": {
        "wall_seconds": 259200,
        "cpu_seconds": 2073600,
        "rss_bytes": 17179869184,
        "pids": 64,
        "per_process_nofile": 128,
        "fd_upper_bound": 8192,
        "stdout_bytes": 268435456,
        "stderr_bytes": 268435456,
        "workspace_bytes": 824633720832,
        "retries": 0,
        "network": "deny-except-task-allowlist",
        "site_count": 2,
        "cpus_per_site": 4,
        "rss_bytes_per_site": 8589934592,
        "output_bytes_per_site": 412316860416,
        "dns_resolution_cap": 16384,
        "tls_connection_cap": 16384,
        "redirects_per_source_row": 3,
        "compressed_input_bytes": 68719476736,
        "deadline_extensions": 0,
    },
    "native-bootstrap-capsule": {
        "wall_seconds": 18021600,
        "cpu_seconds": 35942400,
        "rss_bytes": 25769803776,
        "pids": 128,
        "per_process_nofile": 512,
        "fd_upper_bound": 65536,
        "stdout_bytes": 4294967296,
        "stderr_bytes": 4294967296,
        "workspace_bytes": 274877906944,
        "retries": 0,
        "network": "deny",
        "site_count": 2,
        "max_simultaneous_runs": 2,
        "runs_per_site_phase_c": 4,
        "phase_c_runs_serial_per_site": True,
        "phase_c_per_run_wall_seconds": 3888000,
        "phase_c_vcpus_per_run": 1,
        "phase_c_guest_ram_bytes": 8589934592,
        "phase_c_cgroup_bytes": 12884901888,
        "phase_c_output_bytes": 68719476736,
        "runs_per_site_phase_p": 4,
        "phase_p_runs_serial_per_site": True,
        "phase_p_per_run_wall_seconds": 604800,
        "phase_p_cpus_per_run": 1,
        "phase_p_cgroup_bytes": 12884901888,
        "phase_p_output_bytes": 137438953472,
        "build_jobs": 1,
        "cell_executor_timeout_seconds": 17971200,
        "orchestration_timeout_seconds": 7200,
        "proof_timeout_seconds": 43200,
        "terminal_timeout_seconds": 18021600,
        "deadline_extensions": 0,
    },
    "native-toolchain-lock-freeze": {
        "wall_seconds": 172800,
        "cpu_seconds": 1382400,
        "rss_bytes": 17179869184,
        "pids": 64,
        "per_process_nofile": 512,
        "fd_upper_bound": 32768,
        "stdout_bytes": 536870912,
        "stderr_bytes": 536870912,
        "workspace_bytes": 68719476736,
        "retries": 0,
        "network": "deny",
        "cpu_limit": 8,
        "deadline_extensions": 0,
    },
}
REVERSIBLE_FAILURE = (
    "Fail closed, preserve evidence, discard only the verified disposable "
    "worktree, and leave the canonical integration state unchanged."
)
PUBLICATION_FAILURE = (
    "NO_GO and UNDECIDED perform zero credential, signing, archive or publication "
    "mutations; post-mutation failure appends a partial receipt and resumes only "
    "identical bytes after fresh A7."
)

LOOPBACK_DESTINATIONS = (
    ("unix", WORKTREE_TEMPLATE, "task-owned-sockets-only"),
    ("tcp", "127.0.0.1/32", "task-owned-ephemeral-ports-only"),
    ("tcp", "::1/128", "task-owned-ephemeral-ports-only"),
    ("udp", "127.0.0.1/32", "task-owned-ephemeral-ports-only"),
    ("udp", "::1/128", "task-owned-ephemeral-ports-only"),
)
RC_DESTINATIONS = (
    ("https", "api.github.com:443", "repository-id-1128440217-only"),
    ("https", "uploads.github.com:443", "intent-bound-release-upload-urls-only"),
    ("https", "github.com:443", "anonymous-readback-for-bosuy0-tetra-language-only"),
    ("https", "ghcr.io:443", "bosuy0/tetra-language-by-sealed-digest-only"),
    (
        "https", "pkg-containers.githubusercontent.com:443",
        "ghcr-sealed-digest-readback-only",
    ),
    (
        "https", "token.actions.githubusercontent.com:443",
        "protected-job-oidc-token-only",
    ),
    (
        "https", "tuf-repo-cdn.sigstore.dev:443",
        "candidate-lock-exact-tuf-metadata-and-targets-only",
    ),
    (
        "https",
        "sigstore-signing-config@sha256:"
        "0f5f38554e29e770d4d5d6f0e1b51fcbf84f61dc6934530a09b7a901eaad5bee",
        "exact-fulcio-rekor-and-tsa-authorities-only",
    ),
    (
        "https", "external-profile:TETRA-ARCHIVE-S3-V1",
        "intent-bound-version-ids-read-only",
    ),
)
FINAL_EXTRA_DESTINATION = (
    "https", "api.github.com:443", "bosuy0/homebrew-tetra-formula-create-only",
)
A11_DESTINATIONS = (
    (
        "unix", WORKTREE_TEMPLATE,
        "profile-bound-task-owned-host-ipc-only",
    ),
    (
        "tcp", "127.0.0.1/32",
        "profile-bound-canonical-surface-server-only",
    ),
    (
        "tcp", "::1/128",
        "profile-bound-canonical-surface-server-only",
    ),
)
A11_TEXT_DESTINATIONS = (
    (
        "unix", WORKTREE_TEMPLATE,
        "profile-bound-Sway-wlroots-Host-IME-only",
    ),
    (
        "tcp", "127.0.0.1/32",
        "profile-bound-Chrome-EditContext-AX-probe-only",
    ),
    (
        "tcp", "::1/128",
        "profile-bound-Chrome-EditContext-AX-probe-only",
    ),
)
TEXT_SEMANTIC_DESTINATIONS = (
    ("https", "www.unicode.org:443", "Unicode-17.0.0-exact-allowlisted-UCD-files-only"),
    ("https", "archive.ubuntu.com:443", "fonts-dejavu-core-2.37-8-exact-deb-only"),
    ("https", "github.com:443", "harfbuzz-14.2.1-release-redirect-only"),
    (
        "https", "codeload.github.com:443",
        "harfbuzz-14.2.1-signed-tag-archive-exact-bytes-only",
    ),
    (
        "https", "gitlab.freedesktop.org:443",
        "freetype-VER-2-14-3-commit-archive-exact-bytes-only",
    ),
    ("https", "gitlab.freedesktop.org:443", "wayland-protocols-pinned-text-input-v3-xml-only"),
    ("https", "raw.githubusercontent.com:443", "w3c-edit-context-pinned-index-and-provenance-only"),
    ("https", "learn.microsoft.com:443", "OpenType-1.9.1-exact-14-page-markdown-lock-only"),
    (
        "https", "chromium.googlesource.com:443",
        "Chromium-148.0.7778.97-exact-EditContext-source-only",
    ),
    ("https", "codeload.github.com:443", "exact-Sway-1.9-and-wlroots-0.17.1-commit-archives-only"),
)
GITHUB_REQUIRED_CI_DESTINATIONS = (
    (
        "https", "api.github.com:443",
        "exact-repository-ruleset-runs-and-artifacts-only",
    ),
    (
        "https", "github.com:443",
        "exact-repository-automatic-check-observation-only",
    ),
)
DUAL_WORM_DESTINATIONS = (
    (
        "https", "external-profile:TETRA-ARCHIVE-S3-V1",
        "two-profile-bound-object-prefixes-put-head-get-only",
    ),
    (
        "https", "sts.amazonaws.com:443",
        "exact-archive-workload-role-exchange-only",
    ),
)
CANDIDATE_EVIDENCE_DESTINATIONS = (
    LOOPBACK_DESTINATIONS
    + GITHUB_REQUIRED_CI_DESTINATIONS
    + DUAL_WORM_DESTINATIONS
)
EXPECTED_NETWORK_TUPLES = {
    "none": (),
    "native-source-capture-v1": ((
        "capability-projected-https",
        "CAP-NATIVE-SOURCE-CAPTURE-V1/"
        "wk-exe-06-bound-td-010d-static-acquisition-preimage-root",
        "exact-set-equality-over-literal-scheme-host-port-path-query-peer-auth-"
        "and-allowed-redirect-rows; no missing-surplus-normalized-alias-wildcard-"
        "subdomain-or-unlisted-redirect",
    ),),
    "native-bootstrap-host-pair-v1": ((
        "external-lease",
        "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1",
        "exact-intel-amd-tpm-vmm-backing-root-pair-only",
    ),),
    "campaign-loopback-v1": LOOPBACK_DESTINATIONS,
    "a11-capability-v1": A11_DESTINATIONS,
    "a11-text-capability-v1": A11_TEXT_DESTINATIONS,
    "text-semantic-sources-v1": TEXT_SEMANTIC_DESTINATIONS,
    "github-required-ci-v1": GITHUB_REQUIRED_CI_DESTINATIONS,
    "dual-worm-archive-v1": DUAL_WORM_DESTINATIONS,
    "candidate-evidence-v1": CANDIDATE_EVIDENCE_DESTINATIONS,
    "rc-publication-v1": RC_DESTINATIONS,
    "final-publication-v1": RC_DESTINATIONS + (FINAL_EXTRA_DESTINATION,),
}

FORBIDDEN_PATTERNS = (
    r"\bTODO\b", r"\bTBD\b",
    r"\bunknown\s+(?:value|status|owner|threshold|decision|choice)\b",
    r"\bopen questions?\b",
    r"\bask user\b", r"\bask owner\b", r"\bneeds architecture approval\b",
    r"\bhuman approved\b", r"\bhuman-approved\b", r"\breviewer TBD\b",
    r"\bthreshold TBD\b", r"\bdecide later\b",
    r"\bowner (?:must )?(?:choose|select)\b",
)
ZERO_WIDTH = {"\u200b", "\u200c", "\u200d", "\u2060", "\ufeff"}
REQUIRED_TASK_FIELDS = (
    "Phase", "Goal", "Rationale", "Hard prerequisites", "Allowed parallelism",
    "Scheduler key", "Execution cwd", "Machine I/O and locks",
    "Resource profile", "Network destination set", "Rollback profile",
    "Frozen decisions consumed", "Forbidden alternatives and shortcuts",
    "Evidence artifact", "Evidence schema", "Invalidation",
    "Failure and rollback", "Done when", "Next tasks allowed",
    "Residual nonclaims",
)
EXIT_CODES = {
    "graph": 10, "io": 11, "commands": 12, "coverage": 13, "profiles": 14,
    "rollback": 15, "text": 16, "decisions": 17, "authority": 18,
    "negative-fixtures": 19, "roadmap": 20, "internal": 70,
    "descriptor": 21, "staged-root": 22, "schema": 23,
    "inventory": 24, "invalidation": 25, "context": 26, "report": 27,
}


class ValidationError(ValueError):
    """One deterministic validator finding."""

    def __init__(self, category: str, message: str) -> None:
        super().__init__(message)
        self.category = category
        self.message = message


def fail(category: str, message: str) -> NoReturn:
    raise ValidationError(category, message)


def validate_json_nesting(
    value: object,
    label: str,
    *,
    category: str = "schema",
    maximum: int = AUTHORING_JCS_PROFILE["maximum_nesting_depth"],
) -> None:
    """Bound container nesting before any recursive schema/JCS operation.

    Depth counts the outermost array or object as one.  The iterative walk is
    deliberately independent of Python's recursion limit so a decoded control
    document cannot turn a later canonicalization or schema traversal into an
    untyped ``RecursionError``.
    """
    if not isinstance(maximum, int) or isinstance(maximum, bool) or maximum < 1:
        fail("internal", "JSON nesting maximum must be a positive integer")
    stack: list[tuple[object, int]] = [(value, 0)]
    while stack:
        current, parent_depth = stack.pop()
        if isinstance(current, dict):
            depth = parent_depth + 1
            if depth > maximum:
                fail(category, f"{label}: JSON nesting exceeds {maximum}")
            stack.extend((child, depth) for child in current.values())
        elif isinstance(current, list):
            depth = parent_depth + 1
            if depth > maximum:
                fail(category, f"{label}: JSON nesting exceeds {maximum}")
            stack.extend((child, depth) for child in current)


def strict_json_loads(
    data: bytes | str, label: str, *, category: str = "schema",
) -> object:
    """Decode one UTF-8 JSON value without duplicate keys or numeric drift."""

    def reject_constant(token: str) -> NoReturn:
        fail(category, f"{label}: forbidden JSON constant {token}")

    def reject_float(token: str) -> NoReturn:
        fail(category, f"{label}: floating-point JSON number forbidden: {token}")

    def object_from_pairs(pairs: list[tuple[str, object]]) -> dict[str, object]:
        result: dict[str, object] = {}
        for key, value in pairs:
            if key in result:
                fail(category, f"{label}: duplicate JSON object key {key!r}")
            result[key] = value
        return result

    try:
        text = data.decode("utf-8") if isinstance(data, bytes) else data
        if text.startswith("\ufeff"):
            fail(category, f"{label}: UTF-8 BOM forbidden")
        decoder = json.JSONDecoder(
            object_pairs_hook=object_from_pairs,
            parse_int=int,
            parse_float=reject_float,
            parse_constant=reject_constant,
        )
        value, end = decoder.raw_decode(text)
        if text[end:].strip():
            fail(category, f"{label}: trailing JSON value or bytes")
        validate_json_nesting(value, label, category=category)
        return value
    except ValidationError:
        raise
    except RecursionError:
        fail(category, f"{label}: JSON nesting exceeds parser safety bound")
    except (UnicodeError, json.JSONDecodeError, ValueError) as exc:
        fail(category, f"{label}: invalid strict JSON: {exc}")


def parse_semantic_u64(value: object, label: str) -> int:
    """Decode the P41 decimal-string ABI without native-number coercion."""
    if not isinstance(value, str):
        fail("schema", f"{label}: semantic u64 must be a JSON string")
    if not re.fullmatch(r"0|[1-9][0-9]{0,19}", value):
        fail("schema", f"{label}: invalid semantic u64 lexical form")
    result = 0
    maximum = (1 << 64) - 1
    for character in value:
        digit = ord(character) - ord("0")
        if result > (maximum - digit) // 10:
            fail("schema", f"{label}: semantic u64 overflow")
        result = result * 10 + digit
    return result


def derive_fd_upper_bound(pids: object, per_process_nofile: object) -> int:
    """Derive the P44 task bound with explicit unsigned-64 overflow checks."""
    if (
        not isinstance(pids, int) or isinstance(pids, bool) or pids <= 0
        or not isinstance(per_process_nofile, int)
        or isinstance(per_process_nofile, bool)
        or per_process_nofile <= 0
    ):
        fail("profiles", "pids and per_process_nofile must be positive integers")
    maximum = (1 << 64) - 1
    if pids > maximum // per_process_nofile:
        fail("profiles", "fd_upper_bound unsigned-64 overflow")
    return pids * per_process_nofile


def publication_attempt_identity(
    channel: object,
    intent_sha256: object,
    intent_nonce: object,
    execution_generation_id: object,
) -> tuple[bytes, str]:
    """Return the exact P45 126-byte preimage and lower-hex attempt ID."""
    channel_values = {"RC": 0, "FINAL": 1}
    if channel not in channel_values:
        fail("schema", "publication attempt channel must be RC or FINAL")

    decoded: list[bytes] = []
    for label, value in (
        ("intent_sha256", intent_sha256),
        ("intent_nonce", intent_nonce),
        ("execution_generation_id", execution_generation_id),
    ):
        if not isinstance(value, str) or not re.fullmatch(r"[0-9a-f]{64}", value):
            fail("schema", f"{label}: expected exactly 64 lower-hex bytes")
        decoded.append(bytes.fromhex(value))
    preimage = (
        b"tetra-publication-attempt-v1\0"
        + bytes((channel_values[channel],))
        + b"".join(decoded)
    )
    if len(preimage) != 126:
        fail("internal", "publication attempt preimage width drift")
    return preimage, hashlib.sha256(preimage).hexdigest()


def roadmap_transaction_identity(
    controller_identity_sha256: object,
    boot_id: object,
    plan_authority_sha256: object,
    nonce_256_sha256: object,
    captured_git_head: object,
) -> tuple[bytes, str]:
    """Build P48's bounded 184-byte transaction-ID preimage.

    This is a pure format primitive, not a receipt producer or promotion
    runtime.  Accepting individual typed ancestors and constructing every
    U32BE frame internally makes the incompatible 164-byte raw concatenation
    unrepresentable through this API.
    """
    decoded: list[bytes] = []
    for label, value, width in (
        ("controller_identity_sha256", controller_identity_sha256, 32),
        ("plan_authority_sha256", plan_authority_sha256, 32),
        ("nonce_256_sha256", nonce_256_sha256, 32),
        ("captured_git_head", captured_git_head, 20),
    ):
        if not isinstance(value, str) or not re.fullmatch(
            rf"[0-9a-f]{{{width * 2}}}", value,
        ):
            fail("schema", f"{label}: expected {width * 2} lower-hex digits")
        decoded.append(bytes.fromhex(value))
    if not isinstance(boot_id, str) or not re.fullmatch(
        r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}",
        boot_id,
    ):
        fail("schema", "boot_id: expected canonical lower-case UUID bytes")
    boot_raw = bytes.fromhex(boot_id.replace("-", ""))
    fields = (decoded[0], boot_raw, decoded[1], decoded[2], decoded[3])
    preimage = ROADMAP_TRANSACTION_ID_DOMAIN + b"".join(
        struct.pack(">I", len(field)) + field for field in fields
    )
    if len(ROADMAP_TRANSACTION_ID_DOMAIN) != 32 or len(preimage) != 184:
        fail("internal", "roadmap transaction-ID preimage width drift")
    return preimage, hashlib.sha256(preimage).hexdigest()


def _jcs_canonicalize(value: object, label: str) -> bytes:
    if value is None:
        return b"null"
    if value is True:
        return b"true"
    if value is False:
        return b"false"
    if isinstance(value, int) and not isinstance(value, bool):
        if abs(value) > (1 << 53) - 1:
            fail("schema", f"{label}: nonsemantic JSON integer exceeds exact JCS range")
        return str(value).encode("ascii")
    if isinstance(value, float):
        fail("schema", f"{label}: floating-point value forbidden")
    if isinstance(value, str):
        try:
            value.encode("utf-8")
        except UnicodeError as exc:
            fail("schema", f"{label}: invalid Unicode string: {exc}")
        return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode(
            "utf-8"
        )
    if isinstance(value, list):
        return b"[" + b",".join(
            _jcs_canonicalize(item, f"{label}[{index}]")
            for index, item in enumerate(value)
        ) + b"]"
    if isinstance(value, dict):
        if any(not isinstance(key, str) for key in value):
            fail("schema", f"{label}: object key must be a string")

        def utf16_key(key: str) -> bytes:
            try:
                return key.encode("utf-16-be")
            except UnicodeError as exc:
                fail("schema", f"{label}: invalid object key: {exc}")

        rows = []
        for key in sorted(value, key=utf16_key):
            rows.append(
                _jcs_canonicalize(key, f"{label}.key")
                + b":"
                + _jcs_canonicalize(value[key], f"{label}.{key}")
            )
        return b"{" + b",".join(rows) + b"}"
    fail("schema", f"{label}: unsupported JCS type {type(value).__name__}")


def jcs_canonicalize(value: object, label: str = "JCS value") -> bytes:
    """Canonicalize the bounded integer-only RFC 8785 WK-EXE-01 subset."""
    validate_json_nesting(value, label)
    try:
        return _jcs_canonicalize(value, label)
    except RecursionError:
        fail("schema", f"{label}: JCS nesting exceeded parser safety bound")


def domain_jcs_digest(domain: bytes, value: object, label: str) -> str:
    """Hash one closed control object with its frozen terminal-NUL domain."""
    if not isinstance(domain, bytes) or not domain.endswith(b"\0"):
        fail("internal", f"{label}: digest domain is not terminal-NUL bytes")
    return hashlib.sha256(domain + jcs_canonicalize(value, label)).hexdigest()


def raw_sha256(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def checked_limit_add(current: int, increment: int, limit: int, label: str) -> int:
    """Add one bounded resource counter without overflow or post-hoc checks."""
    if any(
        not isinstance(value, int) or isinstance(value, bool) or value < 0
        for value in (current, increment, limit)
    ):
        fail("staged-root", f"{label}: invalid resource counter")
    if current > limit or increment > limit - current:
        fail("staged-root", f"{label} exceeds frozen limit {limit}")
    return current + increment


def canonical_utf8_string(
    value: object, label: str, *, maximum_bytes: int = 4096,
) -> tuple[str, bytes]:
    """Return an NFC, control-free UTF-8 string and its bounded bytes."""
    if not isinstance(value, str) or not value:
        fail("schema", f"{label}: expected a nonempty string")
    if unicodedata.normalize("NFC", value) != value:
        fail("schema", f"{label}: string is not NFC")
    if any(ord(character) < 32 for character in value):
        fail("schema", f"{label}: control character forbidden")
    try:
        encoded = value.encode("utf-8")
    except UnicodeError as exc:
        fail("schema", f"{label}: invalid Unicode: {exc}")
    if len(encoded) > maximum_bytes:
        fail("schema", f"{label}: exceeds {maximum_bytes} UTF-8 bytes")
    return value, encoded


def require_utf8_byte_sorted_set(
    value: object, label: str, *, maximum_items: int = 4096,
) -> list[str]:
    """Validate one JSON array whose semantics are an ordered UTF-8 set."""
    if not isinstance(value, list) or len(value) > maximum_items:
        fail("schema", f"{label}: expected a bounded array")
    pairs = [
        canonical_utf8_string(item, f"{label}[{index}]", maximum_bytes=4096)
        for index, item in enumerate(value)
    ]
    if [encoded for _, encoded in pairs] != sorted({encoded for _, encoded in pairs}):
        fail("schema", f"{label}: must be unique and UTF-8-byte sorted")
    return [text for text, _ in pairs]


def framed_jcs_digest(domain: bytes, value: object, label: str) -> str:
    """Hash domain || u64be(JCS length) || JCS for registry/set authorities."""
    canonical = jcs_canonicalize(value, label)
    if len(canonical) > (1 << 64) - 1:
        fail("schema", f"{label}: canonical byte length overflows u64")
    return hashlib.sha256(
        domain + struct.pack(">Q", len(canonical)) + canonical
    ).hexdigest()


PROOF_SEMANTIC_DOMAIN = b"tetra.v1.roadmap.task-semantic.v1\0"
PROOF_PROFILE_DOMAIN = b"tetra.v1.roadmap.proof-profile.v1\0"
PROOF_CONTRACT_DOMAIN = b"tetra.v1.roadmap.task-proof-contract.v1\0"
PROOF_CASE_MANIFEST_DOMAIN = (
    b"tetra.v1.roadmap.task-proof-case-manifest.v1\0"
)
EXPECTED_PROOF_PROFILE_SHA256 = (
    "66dd5fa9efd97c75156185d516e4c5efad3fc7bf003db5fff328080b55a44498"
)
PROOF_MAX_CONTRACT_JCS_BYTES = 16 * 1024 * 1024
PROOF_MAX_MANIFEST_JCS_BYTES = 64 * 1024 * 1024
PROOF_MAX_SELECTOR_ITEMS = 4096
PROOF_MAX_FAMILY_CASES = 65536
PROOF_MAX_TOTAL_CASES = 1048576


def task_scoped_framed_jcs_digest(
    domain: bytes, task_id: object, value: object, label: str,
    *, maximum_jcs_bytes: int = PROOF_MAX_CONTRACT_JCS_BYTES,
) -> str:
    """Hash domain || U32BE(task ID) || task ID || U64BE(JCS) || JCS.

    The terminal NUL is part of each frozen ASCII domain constant.  The task
    frame prevents a valid contract for one task from being substituted at a
    differently sized or differently parsed task identity.
    """
    if not isinstance(domain, bytes) or not domain.endswith(b"\0"):
        fail("proof", f"{label}: proof digest domain lacks terminal NUL")
    _, task_id_bytes = canonical_utf8_string(
        task_id, f"{label}.task_id", maximum_bytes=256,
    )
    canonical = jcs_canonicalize(value, label)
    if len(canonical) > maximum_jcs_bytes:
        fail(
            "proof",
            f"{label}: canonical bytes exceed {maximum_jcs_bytes}",
        )
    return hashlib.sha256(
        domain
        + struct.pack(">I", len(task_id_bytes))
        + task_id_bytes
        + struct.pack(">Q", len(canonical))
        + canonical
    ).hexdigest()


def proof_profile_digest(value: object) -> str:
    profile = exact_keys(
        "proof", value, PROOF_PROFILE_FIELDS, "proof_profile",
    )
    projected = copy.deepcopy(profile)
    projected.pop("proof_profile_sha256")
    return framed_jcs_digest(
        PROOF_PROFILE_DOMAIN, projected, "proof profile without digest",
    )


def proof_contract_digest(value: object) -> str:
    contract = exact_keys(
        "proof", value, TASK_PROOF_CONTRACT_FIELDS, "proof_contract",
    )
    projected = copy.deepcopy(contract)
    projected.pop("proof_contract_sha256")
    return task_scoped_framed_jcs_digest(
        PROOF_CONTRACT_DOMAIN,
        contract["task_id"],
        projected,
        "task proof contract without digest",
    )


def expanded_case_manifest_digest(value: object) -> str:
    row = exact_keys(
        "proof", value, PROOF_TASK_CASE_MANIFEST_FIELDS,
        "task_case_manifest",
    )
    projected = {
        "task_id": copy.deepcopy(row["task_id"]),
        "task_semantic_sha256": copy.deepcopy(row["task_semantic_sha256"]),
        "cases": copy.deepcopy(row["cases"]),
    }
    return task_scoped_framed_jcs_digest(
        PROOF_CASE_MANIFEST_DOMAIN,
        row["task_id"],
        projected,
        "expanded proof case manifest",
        maximum_jcs_bytes=PROOF_MAX_MANIFEST_JCS_BYTES,
    )


def require_proof_sha256(value: object, label: str) -> str:
    if not isinstance(value, str) or re.fullmatch(r"[0-9a-f]{64}", value) is None:
        fail("proof", f"{label}: expected exactly 64 lower-hex digits")
    return value


def validate_proof_ref(
    value: object, task_id: str, label: str,
) -> dict[str, object]:
    ref = exact_keys("proof", value, PROOF_REF_FIELDS, label)
    if ref["task_id"] != task_id:
        fail("proof", f"{label}: task identity mismatch")
    require_proof_sha256(
        ref["task_semantic_sha256"], f"{label}.task_semantic_sha256",
    )
    require_proof_sha256(
        ref["proof_contract_sha256"], f"{label}.proof_contract_sha256",
    )
    require_proof_sha256(
        ref["expanded_case_manifest_sha256"],
        f"{label}.expanded_case_manifest_sha256",
    )
    if not is_int(ref["expanded_case_count"], 1):
        fail("proof", f"{label}.expanded_case_count must be positive")
    return ref


PROOF_PARAMETER_TYPES = {
    "BOOLEAN", "INTEGER", "NULLABLE_STRING", "SHA256", "STRING",
    "STRING_ARRAY", "U64_DECIMAL",
}
PROOF_OPCODE_SET = {
    "A7_AUTHORIZED", "A7_INPUT_LOCATOR_EQUALS",
    "AGGREGATE_CONTAINS_STEP", "AGGREGATE_DESTINATION_SET_EQUALS",
    "AGGREGATE_INPUT_LOCATOR_EQUALS", "ALL_TRUE",
    "CAPABILITY_SET_VALID", "COMMAND_OUTPUT_BOUND",
    "EXTERNAL_COMMIT_STATE_EQUALS", "EXTERNAL_DESTINATION_VALID",
    "EXTERNAL_REMOTE_IMMUTABLE", "EXTERNAL_SUBJECTS_MATCH", "FIELD_STRING",
    "FILE_DIGEST_RULE_MATCH", "FILE_REGULAR_NO_SYMLINK",
    "FORBIDDEN_OBSERVATION_ABSENT", "LOAD_INPUT", "LOAD_PARAMETER",
    "LOOKUP_UNIQUE_BY_ID", "OBJECT_JCS_SHA256", "PRIVATE_STAGE_VALID",
    "RAW_INPUT_SHA256", "RAW_RESULT_INPUT_LOCATOR_EQUALS",
    "REGISTRY_INPUT_LOCATOR_EQUALS", "RETURN",
    "ROLLBACK_POSTCONDITION_VALID", "SHA256_EQUALS",
    "STATE_DIGEST_UNCHANGED", "STEP_INPUT_LOCATOR_EQUALS",
    "JSON_RESOLUTION_BOUND", "STRICT_JSON_SYNTAX_VALID", "STRING_EQUALS",
    "TASK_AGGREGATE_VALID",
    "TREE_MERKLE_VALID",
}


def proof_object_type(type_id: str) -> str:
    """Return the exact nominal object type used by the proof VM."""
    return f"OBJECT<{type_id}>"


A7_OBJECT = proof_object_type("tetra.release.a7-observation.v1")
AGGREGATE_OBJECT = proof_object_type("tetra.remote-publish-aggregate.v1")
CAPABILITY_SET_OBJECT = proof_object_type(
    "tetra.external-capability-receipt-set.v1"
)
CLAIM_ROW_OBJECT = proof_object_type("tetra.surface.text-evidence-claim-row.v1")
CLAIM_SET_OBJECT = proof_object_type("tetra.proof.claim-verdict-set.v1")
FILE_OBJECT = proof_object_type("tetra.proof.file-output.v1")
FORBIDDEN_SET_OBJECT = proof_object_type(
    "tetra.proof.forbidden-observation-set.v1"
)
RAW_RESULT_OBJECT = proof_object_type("tetra.release.raw-command-result.v1")
REGISTRY_OBJECT = proof_object_type(
    "tetra.surface.text-evidence-claim-registry.v1"
)
ROLLBACK_OBJECT = proof_object_type("tetra.proof.rollback-receipt.v1")
STATE_OBJECT = proof_object_type("tetra.proof.state-snapshot.v1")
STEP_OBJECT = proof_object_type("tetra.remote-publish-step-receipt.v1")
TREE_OBJECT = proof_object_type("tetra.proof.tree-output.v1")


EXPECTED_PROOF_OPCODE_SIGNATURES = {
    "A7_AUTHORIZED": (
        [], [A7_OBJECT, "STRING", "STRING", "STRING"], ["BOOL"], False,
    ),
    "A7_INPUT_LOCATOR_EQUALS": ([], [A7_OBJECT, "STRING"], ["BOOL"], False),
    "AGGREGATE_CONTAINS_STEP": (
        [], [AGGREGATE_OBJECT, STEP_OBJECT], ["BOOL"], False,
    ),
    "AGGREGATE_DESTINATION_SET_EQUALS": (
        [], [AGGREGATE_OBJECT, "STRING_ARRAY"], ["BOOL"], False,
    ),
    "AGGREGATE_INPUT_LOCATOR_EQUALS": (
        [], [AGGREGATE_OBJECT, "STRING"], ["BOOL"], False,
    ),
    "ALL_TRUE": (["BOOL_COUNT"], ["$BOOL_COUNT"], ["BOOL"], False),
    "CAPABILITY_SET_VALID": (
        [], [CAPABILITY_SET_OBJECT, "STRING_ARRAY", "STRING", "STRING"],
        ["BOOL"], False,
    ),
    "COMMAND_OUTPUT_BOUND": (
        [], [RAW_RESULT_OBJECT, "STRING", "STRING"], ["BOOL"], False,
    ),
    "EXTERNAL_COMMIT_STATE_EQUALS": (
        [], [AGGREGATE_OBJECT, "STRING", "STRING"], ["BOOL"], False,
    ),
    "EXTERNAL_DESTINATION_VALID": (
        [], [STEP_OBJECT, "STRING", "STRING", "STRING", "INTEGER"],
        ["BOOL"], False,
    ),
    "EXTERNAL_REMOTE_IMMUTABLE": (
        [], [STEP_OBJECT, "STRING"], ["BOOL"], False,
    ),
    "EXTERNAL_SUBJECTS_MATCH": (
        [], [STEP_OBJECT, AGGREGATE_OBJECT, "STRING", "STRING"],
        ["BOOL"], False,
    ),
    "FIELD_STRING": (["FIELD_NAME"], [CLAIM_ROW_OBJECT], ["STRING"], False),
    "FILE_DIGEST_RULE_MATCH": (
        [], [FILE_OBJECT, "STRING", "STRING"], ["BOOL"], False,
    ),
    "FILE_REGULAR_NO_SYMLINK": ([], [FILE_OBJECT], ["BOOL"], False),
    "FORBIDDEN_OBSERVATION_ABSENT": (
        [], [FORBIDDEN_SET_OBJECT, "STRING", "STRING_ARRAY"], ["BOOL"], False,
    ),
    "LOAD_INPUT": (["INPUT_TYPE_ID"], [], ["$INPUT_TYPE"], False),
    "LOAD_PARAMETER": (["PARAMETER_NAME"], [], ["$PARAMETER_TYPE"], False),
    "LOOKUP_UNIQUE_BY_ID": (
        ["FIELD_NAME"], [REGISTRY_OBJECT, "STRING"], [CLAIM_ROW_OBJECT], False,
    ),
    "OBJECT_JCS_SHA256": ([], [CLAIM_ROW_OBJECT], ["SHA256"], False),
    "PRIVATE_STAGE_VALID": ([], [STATE_OBJECT], ["BOOL"], False),
    "RAW_INPUT_SHA256": ([], [REGISTRY_OBJECT], ["SHA256"], False),
    "RAW_RESULT_INPUT_LOCATOR_EQUALS": (
        [], [RAW_RESULT_OBJECT, "STRING"], ["BOOL"], False,
    ),
    "REGISTRY_INPUT_LOCATOR_EQUALS": (
        [], [REGISTRY_OBJECT, "STRING"], ["BOOL"], False,
    ),
    "RETURN": ([], ["BOOL"], ["VERDICT"], True),
    "ROLLBACK_POSTCONDITION_VALID": ([], [ROLLBACK_OBJECT], ["BOOL"], False),
    "SHA256_EQUALS": ([], ["SHA256", "SHA256"], ["BOOL"], False),
    "STATE_DIGEST_UNCHANGED": ([], [STATE_OBJECT], ["BOOL"], False),
    "STEP_INPUT_LOCATOR_EQUALS": (
        [], [STEP_OBJECT, "STRING"], ["BOOL"], False,
    ),
    "JSON_RESOLUTION_BOUND": (
        [],
        [
            FILE_OBJECT, "STRING", "STRING", "STRING", "STRING", "STRING",
            "STRING", "STRING_ARRAY", "STRING_ARRAY",
        ],
        ["BOOL"], False,
    ),
    "STRICT_JSON_SYNTAX_VALID": (
        [], [FILE_OBJECT, "STRING", "STRING"], ["BOOL"], False,
    ),
    "STRING_EQUALS": ([], ["STRING", "STRING"], ["BOOL"], False),
    "TASK_AGGREGATE_VALID": (
        [],
        [
            CLAIM_SET_OBJECT, RAW_RESULT_OBJECT, "STRING_ARRAY", "STRING_ARRAY",
            "STRING_ARRAY",
        ],
        ["BOOL"],
        False,
    ),
    "TREE_MERKLE_VALID": (
        [], [TREE_OBJECT, "STRING", "STRING"], ["BOOL"], False,
    ),
}
PROOF_MUTATION_OPERATOR_IDS = {
    "BIT_FLIP", "CAP_PLUS_ONE", "DESTINATION_SUBSTITUTE",
    "DIGEST_SUBSTITUTE", "DUPLICATE", "EXPIRE", "EXTRA_OUTPUT",
    "FAULT_POINT_ABORT", "OMIT", "REORDER", "REPLAY", "REVOKE",
    "ROLE_ALIAS", "ROLLBACK_POSTCONDITION_CORRUPT",
    "SCHEMA_FIELD_SUBSTITUTE", "SHORT_IO", "SIGNAL",
    "STALE_GENERATION", "TIMEOUT",
}
PROOF_EXIT_CLASS_CODES = {
    "SUCCESS": 0,
    "AUTHORING_CONTRACT_INVALID": 20,
    "PRECONDITION_REJECTED": 21,
    "PRODUCER_FAILED": 22,
    "DOMAIN_VALIDATION_REJECTED": 23,
    "SEAL_REJECTED": 24,
    "INTEGRATION_REJECTED": 25,
    "RECOVERY_FAILED_FATAL": 26,
    "DEADLINE_EXPIRED": 124,
}
PROOF_FAMILY_KINDS = (
    "U01-PREDECESSOR",
    "U02-INPUT",
    "U03-COMMAND",
    "U04-OUTPUT",
    "U05-ROLE-INDEPENDENCE",
    "U06-SEMANTIC-INVALIDATION",
    "U07-FORBIDDEN-STATIC-POLICY",
    "U08-COMMIT-ROLLBACK-FAULT",
    "U09-EXTERNAL-CAPABILITY",
)
PROOF_ROLLBACK_PROFILE_IDS = {
    "NO_MUTATION",
    "PRIVATE_STAGE_DISCARD",
    "PROCESS_REAP_AND_RESOURCE_CLOSE",
    "SECRET_ZEROIZE_REAP_AND_EXIT_GROUP",
    "ATOMIC_EXCHANGE_ROLLBACK",
    "EXTERNAL_PREFLIGHT_NO_WRITE",
    "EXTERNAL_POST_COMMIT_NO_ROLLBACK",
}
PROOF_PROFILE_LIMITS = {
    "maximum_task_contract_jcs_bytes_u64": "16777216",
    "maximum_selector_items": 4096,
    "maximum_family_expanded_cases": 65536,
    "maximum_manifest_jcs_bytes_u64": "67108864",
    "maximum_total_expanded_cases": 1048576,
    "maximum_identifier_utf8_bytes": 256,
    "maximum_path_utf8_bytes": 4096,
}


def proof_bounded_id(value: object, label: str) -> str:
    text, _ = canonical_utf8_string(value, label, maximum_bytes=256)
    if re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/+-]{0,255}", text) is None:
        fail("proof", f"{label}: invalid bounded proof identifier")
    return text


def proof_sorted_id_set(
    value: object, label: str, *, maximum_items: int = PROOF_MAX_SELECTOR_ITEMS,
) -> list[str]:
    return require_utf8_byte_sorted_set(
        value, label, maximum_items=maximum_items,
    )


def validate_proof_parameter_fields(
    value: object, label: str,
) -> dict[str, dict[str, object]]:
    if not isinstance(value, list) or len(value) > 64:
        fail("proof", f"{label}: parameter field registry is not bounded")
    rows: dict[str, dict[str, object]] = {}
    ordered: list[bytes] = []
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_PARAMETER_FIELD_FIELDS, f"{label}[{index}]",
        )
        name = proof_bounded_id(row["name"], f"{label}[{index}].name")
        if name in rows:
            fail("proof", f"{label}: duplicate parameter {name}")
        ordered.append(name.encode("utf-8"))
        if row["value_type"] not in PROOF_PARAMETER_TYPES:
            fail("proof", f"{label}.{name}: unknown parameter type")
        if not isinstance(row["required"], bool):
            fail("proof", f"{label}.{name}: required must be boolean")
        for field in ("maximum_items", "maximum_utf8_bytes"):
            if not is_int(row[field]):
                fail("proof", f"{label}.{name}.{field}: invalid bound")
        if row["maximum_items"] > PROOF_MAX_SELECTOR_ITEMS:
            fail("proof", f"{label}.{name}: item bound exceeds profile")
        if row["maximum_utf8_bytes"] > 4096:
            fail("proof", f"{label}.{name}: byte bound exceeds profile")
        rows[name] = row
    if ordered != sorted(ordered):
        fail("proof", f"{label}: parameters are not UTF-8-byte sorted")
    return rows


def validate_proof_parameter_map(
    value: object,
    fields: dict[str, dict[str, object]],
    label: str,
) -> dict[str, object]:
    if not isinstance(value, dict):
        fail("proof", f"{label}: parameters must be an object")
    required = {name for name, row in fields.items() if row["required"] is True}
    if not required <= set(value) or not set(value) <= set(fields):
        fail(
            "proof",
            f"{label}: parameter closure mismatch "
            f"missing={sorted(required-set(value))} extra={sorted(set(value)-set(fields))}",
        )
    for name, item in value.items():
        definition = fields[name]
        kind = definition["value_type"]
        maximum_items = definition["maximum_items"]
        maximum_bytes = definition["maximum_utf8_bytes"]
        if kind == "BOOLEAN":
            valid = isinstance(item, bool)
        elif kind == "INTEGER":
            valid = is_int(item)
        elif kind == "U64_DECIMAL":
            try:
                parse_semantic_u64(item, f"{label}.{name}")
            except ValidationError:
                raise
            valid = True
        elif kind == "SHA256":
            valid = isinstance(item, str) and re.fullmatch(
                r"[0-9a-f]{64}", item,
            ) is not None
        elif kind == "NULLABLE_STRING":
            valid = item is None or (
                isinstance(item, str)
                and len(item.encode("utf-8")) <= maximum_bytes
            )
        elif kind == "STRING":
            valid = (
                isinstance(item, str) and bool(item)
                and len(item.encode("utf-8")) <= maximum_bytes
            )
        else:
            valid = (
                isinstance(item, list) and len(item) <= maximum_items
                and all(
                    isinstance(element, str) and bool(element)
                    and len(element.encode("utf-8")) <= maximum_bytes
                    for element in item
                )
            )
        if not valid:
            fail("proof", f"{label}.{name}: parameter type/bound mismatch")
    return value


@dataclass(frozen=True)
class ProofProfileContext:
    value: dict[str, object]
    digest: str
    predicates: dict[str, dict[str, object]]
    operators: dict[str, dict[str, object]]
    exit_codes: dict[str, int]
    diagnostics: dict[str, str]
    rollback_profiles: dict[str, dict[str, object]]


def validate_proof_opcode_signatures(
    value: object,
) -> dict[str, tuple[list[str], list[str], list[str], bool]]:
    if not isinstance(value, list) or len(value) != len(PROOF_OPCODE_SET):
        fail("proof", "typed opcode signature registry count mismatch")
    result: dict[str, tuple[list[str], list[str], list[str], bool]] = {}
    previous: bytes | None = None
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_OPCODE_SIGNATURE_FIELDS,
            f"proof_profile.opcode_signatures[{index}]",
        )
        opcode = row["opcode"]
        if not isinstance(opcode, str):
            fail("proof", "opcode signature identity is not a string")
        encoded = opcode.encode("utf-8")
        if (
            opcode in result
            or opcode not in PROOF_OPCODE_SET
            or previous is not None and encoded <= previous
        ):
            fail("proof", "opcode signatures are duplicate/reordered/unknown")
        previous = encoded
        expected = EXPECTED_PROOF_OPCODE_SIGNATURES[opcode]
        observed = (
            row["operand_roles"], row["stack_input_types"],
            row["stack_output_types"], row["terminal"],
        )
        if observed != expected:
            fail("proof", f"{opcode}: typed opcode signature drift")
        result[opcode] = expected
    return result


PROOF_PARAMETER_STACK_TYPES = {
    "BOOLEAN": "BOOL",
    "INTEGER": "INTEGER",
    "NULLABLE_STRING": "NULLABLE_STRING",
    "SHA256": "SHA256",
    "STRING": "STRING",
    "STRING_ARRAY": "STRING_ARRAY",
    "U64_DECIMAL": "INTEGER",
}


def validate_typed_predicate_program(
    module_id: str,
    row: dict[str, object],
    parameter_fields: dict[str, dict[str, object]],
    signatures: dict[str, tuple[list[str], list[str], list[str], bool]],
) -> None:
    input_types = set(row["input_type_ids"])
    program = row["opcode_program"]
    if not isinstance(program, list) or not program:
        fail("proof", f"{module_id}: typed predicate program is empty")
    stack: list[str] = []
    maximum_depth = 0
    for index, raw in enumerate(program):
        instruction = exact_keys(
            "proof", raw, PROOF_OPCODE_FIELDS,
            f"{module_id}.opcode_program[{index}]",
        )
        opcode = instruction["opcode"]
        if opcode not in signatures:
            fail("proof", f"{module_id}: unrecognized predicate opcode")
        operands = instruction["operand_names"]
        if (
            not isinstance(operands, list)
            or any(not isinstance(item, str) or not item for item in operands)
        ):
            fail("proof", f"{module_id}.{opcode}: operands are not strings")
        roles, pop_types, push_types, terminal = signatures[opcode]
        if len(operands) != len(roles):
            fail("proof", f"{module_id}.{opcode}: operand arity mismatch")
        for operand, role in zip(operands, roles, strict=True):
            if role == "INPUT_TYPE_ID" and operand not in input_types:
                fail("proof", f"{module_id}.{opcode}: undeclared typed input")
            if role == "PARAMETER_NAME" and operand not in parameter_fields:
                fail("proof", f"{module_id}.{opcode}: undeclared parameter")
            if role == "FIELD_NAME":
                proof_bounded_id(operand, f"{module_id}.{opcode}.field_name")
            if role == "BOOL_COUNT" and (
                not operand.isdigit()
                or str(int(operand)) != operand
                or not 1 <= int(operand) <= 4096
            ):
                fail("proof", f"{module_id}.{opcode}: invalid boolean count")
        actual_pop_types = pop_types
        if opcode == "ALL_TRUE":
            actual_pop_types = ["BOOL"] * int(operands[0])
        if actual_pop_types:
            if (
                len(stack) < len(actual_pop_types)
                or stack[-len(actual_pop_types):] != actual_pop_types
            ):
                fail("proof", f"{module_id}.{opcode}: typed stack mismatch")
            del stack[-len(actual_pop_types):]
        actual_push_types = push_types
        if opcode == "LOAD_INPUT":
            actual_push_types = [proof_object_type(operands[0])]
        if opcode == "LOAD_PARAMETER":
            parameter_type = parameter_fields[operands[0]]["value_type"]
            actual_push_types = [PROOF_PARAMETER_STACK_TYPES[parameter_type]]
        stack.extend(actual_push_types)
        maximum_depth = max(maximum_depth, len(stack))
        if terminal is not (index == len(program) - 1):
            fail("proof", f"{module_id}: RETURN must be the unique terminal instruction")
    if stack != ["VERDICT"]:
        fail("proof", f"{module_id}: typed program does not terminate in one verdict")
    if maximum_depth > row["maximum_stack_depth"]:
        fail("proof", f"{module_id}: typed stack exceeds declared bound")


def validate_proof_profile(value: object) -> ProofProfileContext:
    profile = exact_keys(
        "proof", value, PROOF_PROFILE_FIELDS, "proof_profile",
    )
    if profile["schema"] != "tetra.v1.roadmap.proof-profile.v1":
        fail("proof", "proof profile schema mismatch")
    if profile["limits"] != PROOF_PROFILE_LIMITS:
        fail("proof", "proof profile limits mismatch")
    exact_keys(
        "proof", profile["limits"], PROOF_PROFILE_LIMIT_FIELDS,
        "proof_profile.limits",
    )
    opcode_signatures = validate_proof_opcode_signatures(
        profile["opcode_signatures"],
    )

    exits: dict[str, int] = {}
    exit_rows = profile["exit_classes"]
    if not isinstance(exit_rows, list):
        fail("proof", "proof exit class registry must be an array")
    for index, raw in enumerate(exit_rows):
        row = exact_keys(
            "proof", raw, PROOF_EXIT_CLASS_FIELDS,
            f"proof_profile.exit_classes[{index}]",
        )
        exit_class = proof_bounded_id(row["exit_class"], "proof exit class")
        if exit_class in exits or not is_int(row["exit_code"]):
            fail("proof", f"invalid/duplicate proof exit class {exit_class}")
        exits[exit_class] = row["exit_code"]
    if exits != PROOF_EXIT_CLASS_CODES:
        fail("proof", "proof exit class registry mismatch")

    diagnostics: dict[str, str] = {}
    diagnostic_rows = profile["diagnostic_codes"]
    if not isinstance(diagnostic_rows, list) or not diagnostic_rows:
        fail("proof", "proof diagnostic registry must be nonempty")
    for index, raw in enumerate(diagnostic_rows):
        row = exact_keys(
            "proof", raw, PROOF_DIAGNOSTIC_FIELDS,
            f"proof_profile.diagnostic_codes[{index}]",
        )
        code = proof_bounded_id(row["diagnostic_code"], "proof diagnostic")
        if code in diagnostics or row["exit_class"] not in exits:
            fail("proof", f"invalid/duplicate proof diagnostic {code}")
        diagnostics[code] = row["exit_class"]

    predicates: dict[str, dict[str, object]] = {}
    predicate_rows = profile["predicate_modules"]
    if not isinstance(predicate_rows, list) or not predicate_rows:
        fail("proof", "proof predicate-module registry must be nonempty")
    for index, raw in enumerate(predicate_rows):
        row = exact_keys(
            "proof", raw, PROOF_PREDICATE_MODULE_FIELDS,
            f"proof_profile.predicate_modules[{index}]",
        )
        module_id = proof_bounded_id(
            row["predicate_module_id"], "predicate module ID",
        )
        if module_id in predicates:
            fail("proof", f"duplicate predicate module {module_id}")
        proof_sorted_id_set(row["input_type_ids"], f"{module_id}.input_type_ids")
        proof_bounded_id(row["output_type_id"], f"{module_id}.output_type_id")
        parameter_fields = validate_proof_parameter_fields(
            row["parameter_fields"], f"{module_id}.parameter_fields",
        )
        program = row["opcode_program"]
        if (
            not isinstance(program, list) or not program
            or len(program) > 4096
            or row["maximum_steps"] != len(program)
            or not is_int(row["maximum_stack_depth"], 1)
            or row["maximum_stack_depth"] > 4096
        ):
            fail("proof", f"{module_id}: invalid predicate program bounds")
        validate_typed_predicate_program(
            module_id, row, parameter_fields, opcode_signatures,
        )
        if (
            row["pass_exit_class"] != "SUCCESS"
            or row["reject_exit_class"] not in exits
        ):
            fail("proof", f"{module_id}: invalid predicate exit mapping")
        owners = proof_sorted_id_set(
            row["implementation_owner_ids"],
            f"{module_id}.implementation_owner_ids", maximum_items=16,
        )
        if len(owners) < 2:
            fail("proof", f"{module_id}: fewer than two independent owners")
        predicates[module_id] = {**row, "_parameter_fields": parameter_fields}

    operators: dict[str, dict[str, object]] = {}
    operator_rows = profile["mutation_operators"]
    if not isinstance(operator_rows, list):
        fail("proof", "mutation-operator registry must be an array")
    for index, raw in enumerate(operator_rows):
        row = exact_keys(
            "proof", raw, PROOF_MUTATION_OPERATOR_FIELDS,
            f"proof_profile.mutation_operators[{index}]",
        )
        operator_id = proof_bounded_id(
            row["mutation_operator_id"], "mutation operator ID",
        )
        if operator_id in operators or operator_id not in PROOF_MUTATION_OPERATOR_IDS:
            fail("proof", f"invalid/duplicate mutation operator {operator_id}")
        proof_sorted_id_set(
            row["target_kind_ids"], f"{operator_id}.target_kind_ids",
        )
        parameter_fields = validate_proof_parameter_fields(
            row["parameter_fields"], f"{operator_id}.parameter_fields",
        )
        if not is_int(row["maximum_steps"], 1) or row["maximum_steps"] > 4096:
            fail("proof", f"{operator_id}: invalid step bound")
        parse_semantic_u64(
            row["maximum_mutated_bytes_u64"],
            f"{operator_id}.maximum_mutated_bytes_u64",
        )
        if row["failure_atomicity"] != "PRIVATE_STAGE_CREATE_ONLY":
            fail("proof", f"{operator_id}: mutation atomicity weakened")
        operators[operator_id] = {**row, "_parameter_fields": parameter_fields}
    if set(operators) != PROOF_MUTATION_OPERATOR_IDS:
        fail("proof", "mutation-operator registry is incomplete")

    rollbacks: dict[str, dict[str, object]] = {}
    rollback_rows = profile["rollback_profiles"]
    if not isinstance(rollback_rows, list):
        fail("proof", "rollback-profile registry must be an array")
    for index, raw in enumerate(rollback_rows):
        row = exact_keys(
            "proof", raw, PROOF_ROLLBACK_PROFILE_FIELDS,
            f"proof_profile.rollback_profiles[{index}]",
        )
        profile_id = proof_bounded_id(row["profile_id"], "rollback profile ID")
        if profile_id in rollbacks:
            fail("proof", f"duplicate rollback profile {profile_id}")
        for field in (
            "trigger_boundary", "retry_policy", "idempotence", "final_predicate",
        ):
            nonempty_string("proof", row[field], f"{profile_id}.{field}")
        for field in ("ordered_actions", "forbidden_cleanup"):
            values = row[field]
            if (
                not isinstance(values, list) or not values or len(values) > 64
                or len(values) != len(set(values))
                or any(not isinstance(item, str) or not item for item in values)
            ):
                fail("proof", f"{profile_id}.{field} is empty")
            if field == "forbidden_cleanup" and values != sorted(
                values, key=lambda item: item.encode("utf-8")
            ):
                fail("proof", f"{profile_id}.{field} is not sorted")
        if row["preserved_raw_evidence"] is not True:
            fail("proof", f"{profile_id}: raw evidence preservation weakened")
        rollbacks[profile_id] = row
    if set(rollbacks) != PROOF_ROLLBACK_PROFILE_IDS:
        fail("proof", "rollback-profile registry is incomplete")
    if (
        "zero external writes" not in rollbacks[
            "EXTERNAL_PREFLIGHT_NO_WRITE"
        ]["final_predicate"]
        or "no destructive rollback" not in rollbacks[
            "EXTERNAL_POST_COMMIT_NO_ROLLBACK"
        ]["retry_policy"]
    ):
        fail("proof", "publication rollback boundary is not fail-closed")

    expected_digest = proof_profile_digest(profile)
    if (
        profile["proof_profile_sha256"] != expected_digest
        or expected_digest != EXPECTED_PROOF_PROFILE_SHA256
    ):
        fail("proof", "proof profile digest mismatch")
    return ProofProfileContext(
        profile, expected_digest, predicates, operators, exits,
        diagnostics, rollbacks,
    )


def validate_proof_runner_binding(
    value: object, task_id: str, command_ids: set[str],
) -> dict[str, object]:
    if not isinstance(value, dict):
        fail("proof", f"{task_id}: runner binding must be an object")
    mode = value.get("mode")
    if mode == "IN_TASK":
        row = exact_keys(
            "proof", value, PROOF_RUNNER_IN_TASK_FIELDS,
            f"{task_id}.runner_binding",
        )
        if not task_id.startswith("V1-"):
            fail("proof", f"{task_id}: bootstrap cannot use IN_TASK proof mode")
        expected_id = f"IN-TASK:{task_id}"
        if row["runner_binding_id"] != expected_id:
            fail("proof", f"{task_id}: in-task runner binding ID mismatch")
        if row["runner_command_id"] not in command_ids:
            fail("proof", f"{task_id}: proof runner command is absent")
        return row
    if mode == "RETROSPECTIVE_BOOTSTRAP":
        row = exact_keys(
            "proof", value, PROOF_RUNNER_RETROSPECTIVE_FIELDS,
            f"{task_id}.runner_binding",
        )
        if not task_id.startswith("WK-EXE-"):
            fail("proof", f"{task_id}: product task cannot be retrospective")
        expected_id = (
            f"RETROSPECTIVE:{task_id}:"
            "CORPUS-WK-EXE-05:ACCEPT-WK-EXE-06"
        )
        if (
            row["runner_binding_id"] != expected_id
            or row["mutation_corpus_owner_task_id"] != "WK-EXE-05"
            or row["replay_acceptance_owner_task_id"] != "WK-EXE-06"
            or row["product_dispatch_before_replay"] is not False
            or row["provisional_receipt_schema"]
            != "tetra.v1.bootstrap-provisional-receipt.v1"
        ):
            fail("proof", f"{task_id}: retrospective binding mismatch")
        ordinal = int(task_id.rsplit("-", 1)[1])
        expected_targets = (
            [task_id]
            if ordinal <= 4
            else [f"WK-EXE-{index:02d}" for index in range(1, ordinal + 1)]
        )
        if row["replay_target_task_ids"] != expected_targets:
            fail("proof", f"{task_id}: retrospective replay target mismatch")
        if ordinal <= 4 and any(
            command_id.endswith(".mutation_runner.0") for command_id in command_ids
        ):
            fail("proof", f"{task_id}: consumes future mutation runner")
        return row
    fail("proof", f"{task_id}: unknown runner binding mode {mode!r}")


def validate_proof_expected_result(
    value: dict[str, object], profile: ProofProfileContext, label: str,
) -> None:
    exit_class = value["expected_exit_class"]
    if exit_class not in profile.exit_codes:
        fail("proof", f"{label}: unknown exit class")
    if value["expected_exit_code"] != profile.exit_codes[exit_class]:
        fail("proof", f"{label}: exit class/code mismatch")
    diagnostic = value["expected_diagnostic_code"]
    if (
        diagnostic not in profile.diagnostics
        or profile.diagnostics[diagnostic] != exit_class
    ):
        fail("proof", f"{label}: diagnostic/exit-class mismatch")
    if value["expected_verdict"] != "REJECTED_FAIL_CLOSED":
        fail("proof", f"{label}: negative case verdict is not fail-closed")


def validate_proof_operator_parameters(
    operator_id: object,
    parameters: object,
    profile: ProofProfileContext,
    label: str,
) -> str:
    if operator_id not in profile.operators:
        fail("proof", f"{label}: unknown mutation operator {operator_id!r}")
    row = profile.operators[operator_id]
    validate_proof_parameter_map(
        parameters, row["_parameter_fields"], f"{label}.mutation_parameters",
    )
    return operator_id


def validate_proof_rollback_bindings(
    value: object,
    profile: ProofProfileContext,
    task_id: str,
) -> dict[str, dict[str, object]]:
    if not isinstance(value, list) or not value:
        fail("proof", f"{task_id}: rollback bindings must be nonempty")
    rows: dict[str, dict[str, object]] = {}
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_ROLLBACK_BINDING_FIELDS,
            f"{task_id}.rollback_profile_bindings[{index}]",
        )
        profile_id = row["profile_id"]
        if profile_id not in profile.rollback_profiles or profile_id in rows:
            fail("proof", f"{task_id}: invalid/duplicate rollback binding")
        canonical_utf8_string(
            row["activation_predicate_id"],
            f"{task_id}.{profile_id}.activation_predicate_id",
            maximum_bytes=256,
        )
        fault_points = proof_sorted_id_set(
            row["applicable_fault_point_ids"],
            f"{task_id}.{profile_id}.applicable_fault_point_ids",
        )
        if not fault_points:
            fail("proof", f"{task_id}.{profile_id}: empty fault-point set")
        rows[profile_id] = row
    if task_id in {"V1-135B", "V1-144B"}:
        required = {
            "EXTERNAL_PREFLIGHT_NO_WRITE", "EXTERNAL_POST_COMMIT_NO_ROLLBACK",
        }
        if set(rows) != required:
            fail("proof", f"{task_id}: publication needs both rollback regimes")
        preflight = set(rows["EXTERNAL_PREFLIGHT_NO_WRITE"][
            "applicable_fault_point_ids"
        ])
        postcommit = set(rows["EXTERNAL_POST_COMMIT_NO_ROLLBACK"][
            "applicable_fault_point_ids"
        ])
        if preflight & postcommit or (
            "AFTER_AUTHENTICATED_EXTERNAL_COMMIT" not in postcommit
            or any("BEFORE_" in point for point in postcommit)
        ):
            fail("proof", f"{task_id}: publication commit boundary overlaps")
    elif "EXTERNAL_POST_COMMIT_NO_ROLLBACK" in rows:
        fail("proof", f"{task_id}: post-commit rollback outside publisher")
    return rows


def validate_exact_task_rollback_bindings(
    task_id: str,
    graph_row: dict[str, object],
    command_classes: dict[str, str],
    rows: dict[str, dict[str, object]],
) -> None:
    command_ids = sorted(
        (
            command_id for command_id, command_class in command_classes.items()
            if command_class != "mutation_runner"
        ),
        key=lambda item: item.encode("utf-8"),
    )
    local_points = sorted(
        [
            *(f"BEFORE_LOCAL_COMMIT:{item}" for item in command_ids),
            *(f"AFTER_LOCAL_COMMIT:{item}" for item in command_ids),
            "BEFORE_DOMAIN_VALIDATOR", "ROLLBACK_POSTCONDITION",
        ],
        key=lambda item: item.encode("utf-8"),
    )
    if task_id in {"V1-135B", "V1-144B"}:
        expected = {
            "EXTERNAL_PREFLIGHT_NO_WRITE": {
                "profile_id": "EXTERNAL_PREFLIGHT_NO_WRITE",
                "activation_predicate_id": (
                    "authenticated_external_commit_observed=false"
                ),
                "applicable_fault_point_ids": sorted(
                    [
                        *local_points, "BEFORE_A7_VALIDATION",
                        "BEFORE_AUTHENTICATED_EXTERNAL_COMMIT",
                        "BEFORE_CREDENTIAL_ACCESS", "BEFORE_FIRST_REMOTE_WRITE",
                    ],
                    key=lambda item: item.encode("utf-8"),
                ),
            },
            "EXTERNAL_POST_COMMIT_NO_ROLLBACK": {
                "profile_id": "EXTERNAL_POST_COMMIT_NO_ROLLBACK",
                "activation_predicate_id": (
                    "authenticated_external_commit_observed=true"
                ),
                "applicable_fault_point_ids": [
                    "AFTER_AUTHENTICATED_EXTERNAL_COMMIT",
                ],
            },
        }
    else:
        phase = graph_row["phase"]
        profile_id = (
            "SECRET_ZEROIZE_REAP_AND_EXIT_GROUP"
            if task_id == "V1-073"
            else "ATOMIC_EXCHANGE_ROLLBACK"
            if task_id in {"V1-003", "V1-010", "V1-101T"}
            else "PROCESS_REAP_AND_RESOURCE_CLOSE"
            if phase in {"R2", "R3", "R4", "R5", "R6"}
            else "PRIVATE_STAGE_DISCARD"
        )
        expected = {
            profile_id: {
                "profile_id": profile_id,
                "activation_predicate_id": "task_private_stage_exists=true",
                "applicable_fault_point_ids": local_points,
            },
        }
    if rows != expected:
        fail("proof", f"{task_id}: exact rollback lifecycle binding mismatch")


def validate_proof_fixture_binding(
    value: object, case_kind: object, label: str,
) -> dict[str, object]:
    if not isinstance(value, dict):
        fail("proof", f"{label}: fixture binding must be an object")
    if case_kind == "RUNTIME_FIXTURE":
        row = exact_keys(
            "proof", value, PROOF_RUNTIME_FIXTURE_FIELDS, label,
        )
        if row["kind"] != "RUNTIME_FIXTURE":
            fail("proof", f"{label}: runtime fixture tag mismatch")
        proof_bounded_id(row["fixture_locator_id"], f"{label}.fixture_locator_id")
        require_proof_sha256(row["baseline_sha256"], f"{label}.baseline_sha256")
        target_kind = row["target_kind"]
        if target_kind not in {"JSON_POINTER", "BYTE_RANGE", "CAP_FIELD", "FAULT_POINT"}:
            fail("proof", f"{label}: unknown runtime target kind")
        members = {
            "json_pointer": row["json_pointer"],
            "byte_offset_u64": row["byte_offset_u64"],
            "byte_length_u64": row["byte_length_u64"],
            "cap_field_id": row["cap_field_id"],
        }
        required_nonnull = {
            "JSON_POINTER": {"json_pointer"},
            "BYTE_RANGE": {"byte_offset_u64", "byte_length_u64"},
            "CAP_FIELD": {"cap_field_id"},
            "FAULT_POINT": set(),
        }[target_kind]
        if {
            name for name, item in members.items() if item is not None
        } != required_nonnull:
            fail("proof", f"{label}: runtime target union is not closed")
        if target_kind == "JSON_POINTER" and (
            not isinstance(row["json_pointer"], str)
            or not row["json_pointer"].startswith("/")
        ):
            fail("proof", f"{label}: invalid JSON pointer")
        if target_kind == "BYTE_RANGE":
            offset = parse_semantic_u64(
                row["byte_offset_u64"], f"{label}.byte_offset_u64",
            )
            length = parse_semantic_u64(
                row["byte_length_u64"], f"{label}.byte_length_u64",
            )
            if length < 1 or offset > (1 << 64) - 1 - length:
                fail("proof", f"{label}: invalid byte range")
        if row["fault_point_id"] is None:
            fail("proof", f"{label}: every fixture needs an exact fault point")
        for field in ("cap_field_id", "fault_point_id"):
            if row[field] is not None:
                proof_bounded_id(row[field], f"{label}.{field}")
        return row
    if case_kind == "STATIC_POLICY_OBSERVATION_INJECTION":
        row = exact_keys(
            "proof", value, PROOF_STATIC_FIXTURE_FIELDS, label,
        )
        if row["kind"] != "STATIC_GRAPH_FIXTURE":
            fail("proof", f"{label}: static fixture tag mismatch")
        proof_bounded_id(row["graph_authority_id"], f"{label}.graph_authority_id")
        if (
            not isinstance(row["json_pointer"], str)
            or not row["json_pointer"].startswith("/")
        ):
            fail("proof", f"{label}: static fixture JSON pointer invalid")
        require_proof_sha256(row["baseline_sha256"], f"{label}.baseline_sha256")
        proof_bounded_id(row["fault_point_id"], f"{label}.fault_point_id")
        return row
    fail("proof", f"{label}: unknown failure-case kind")


@dataclass(frozen=True)
class TaskProofContext:
    contract: dict[str, object]
    reference: dict[str, object]
    expanded_cases: list[dict[str, object]]


def proof_task_commands(
    task_io: dict[str, object], task_id: str,
) -> tuple[dict[str, dict[str, object]], dict[str, str]]:
    command_rows = task_io.get("commands")
    if not isinstance(command_rows, list):
        fail("proof", f"{task_id}: task commands are absent")
    commands: dict[str, dict[str, object]] = {}
    classes: dict[str, str] = {}
    for index, raw in enumerate(command_rows):
        command = exact_keys(
            "proof", raw, COMMAND_FIELDS, f"{task_id}.commands[{index}]",
        )
        command_id = proof_bounded_id(command["id"], f"{task_id}.command_id")
        if command_id in commands:
            fail("proof", f"{task_id}: duplicate command ID")
        commands[command_id] = command
        classes[command_id] = command["class"]
    return commands, classes


def validate_command_output_edges(
    task_io: dict[str, object], task_id: str,
) -> dict[str, str]:
    paths = task_io.get("paths")
    commands = task_io.get("commands")
    if not isinstance(paths, list) or not isinstance(commands, list):
        fail("proof", f"{task_id}: output-edge inputs are absent")
    expected_outputs = sorted(
        {
            row.get("locator")
            for row in paths
            if isinstance(row, dict)
            and row.get("access") in {"write", "read_write"}
            and row.get("output_owner") == task_id
        },
        key=lambda item: item.encode("utf-8") if isinstance(item, str) else b"",
    )
    if (
        any(not isinstance(locator, str) or not locator for locator in expected_outputs)
        or task_io.get("declared_output_locators") != expected_outputs
    ):
        fail("proof", f"{task_id}: declared output locator closure mismatch")
    command_by_id = {
        row.get("id"): row for row in commands if isinstance(row, dict)
    }
    evidence_producer_class = (
        "producer" if task_id.startswith("V1-") else "capture_producer"
    )
    producer_ids_by_class = {
        command_class: {
            command_id for command_id, row in command_by_id.items()
            if row.get("class") == command_class
        }
        for command_class in {
            "implementation_producer", evidence_producer_class,
        }
    }
    if any(len(values) != 1 for values in producer_ids_by_class.values()):
        fail("proof", f"{task_id}: output producer cardinality mismatch")
    producer_ids = set().union(*producer_ids_by_class.values())
    edges = task_io.get("command_output_edges")
    if not isinstance(edges, list) or len(edges) != len(expected_outputs):
        fail("proof", f"{task_id}: command-output edge count mismatch")
    by_locator: dict[str, str] = {}
    for index, raw in enumerate(edges):
        row = exact_keys(
            "proof", raw, COMMAND_OUTPUT_EDGE_FIELDS,
            f"{task_id}.command_output_edges[{index}]",
        )
        locator = row["locator"]
        if locator in by_locator or locator != expected_outputs[index]:
            fail("proof", f"{task_id}: command-output edges duplicate/reordered")
        if row["producer_command_id"] not in producer_ids or row["transform_index"] != 0:
            fail("proof", f"{task_id}: output edge producer/transform mismatch")
        expected_boundary = (
            "RETROSPECTIVE_BOOTSTRAP_PROVISIONAL"
            if task_id.startswith("WK-EXE-")
            else "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            if task_id in {"V1-135B", "V1-144B"}
            else "PRIVATE_STAGE_BEFORE_INTEGRATION"
        )
        if row["publication_boundary"] != expected_boundary:
            fail("proof", f"{task_id}: output publication boundary mismatch")
        if (
            expected_boundary == "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            and task_id not in {"V1-135B", "V1-144B"}
        ):
            fail("proof", f"{task_id}: external output outside publisher")
        by_locator[locator] = row["producer_command_id"]
    return by_locator


def expected_validator_bindings(task_id: str) -> list[str]:
    values = [
        "PROOF-ENGINE-A:WK-EXE-03.proof_engine_a.0",
        "PROOF-ENGINE-B:WK-EXE-03.proof_engine_b.0",
    ]
    if task_id.startswith("V1-"):
        values.append(f"TASK-DOMAIN:{task_id}.domain_validator.0")
    return sorted(values, key=lambda item: item.encode("utf-8"))


def task_input_locators(task_io: dict[str, object], task_id: str) -> list[str]:
    paths = task_io.get("paths")
    if not isinstance(paths, list):
        fail("proof", f"{task_id}: path authority is absent")
    values = {
        row.get("locator")
        for row in paths
        if isinstance(row, dict)
        and row.get("kind") != "external"
        and row.get("access") in {"read", "read_write"}
    }
    if any(not isinstance(value, str) or not value for value in values):
        fail("proof", f"{task_id}: invalid input locator projection")
    return sorted(values, key=lambda item: item.encode("utf-8"))


def task_output_locators(task_io: dict[str, object], task_id: str) -> list[str]:
    value = task_io.get("declared_output_locators")
    outputs = proof_sorted_id_set(value, f"{task_id}.declared_output_locators")
    if not outputs:
        fail("proof", f"{task_id}: proof task has no declared output")
    return outputs


def validate_external_output_claim_parameters(
    value: object,
    task_id: str,
    locator: str,
    path_row: dict[str, object],
    task_io: dict[str, object],
    producer_command_id: str,
    content_row: dict[str, object],
) -> None:
    if not isinstance(value, dict):
        fail("proof", f"{task_id}: external output parameters are not an object")
    expected_fields = {
        "aggregate_receipt_locator", "authenticated_commit_state",
        "a7_observation_locator", "classifier_outcome_locator",
        "credential_receipt_locator", "destination_id",
        "destination_locator", "destination_scheme", "destination_sequence",
        "ordered_destination_ids", "producer_command_id",
        "publication_boundary", "raw_command_result_locator",
        "remote_version_or_etag_pointer",
        "request_subject_sha256_pointer", "response_subject_sha256_pointer",
        "required_capability_ids", "step_receipt_locator",
    }
    exact_keys(
        "proof", value, expected_fields,
        f"{task_id}.{locator}.external_output_parameters",
    )
    binding = content_row.get("external_effect_binding")
    if not isinstance(binding, dict):
        fail("proof", f"{task_id}: external content binding is absent")
    path_locators = {
        row["locator"] for row in task_io["paths"] if isinstance(row, dict)
    }
    bound_locator_fields = {
        "aggregate_receipt_locator", "step_receipt_locator",
        "a7_observation_locator", "classifier_outcome_locator",
        "credential_receipt_locator", "raw_command_result_locator",
    }
    expected = {
        field: copy.deepcopy(binding[field]) for field in expected_fields
        if field != "producer_command_id"
    }
    expected["producer_command_id"] = producer_command_id
    if value != expected:
        fail("proof", f"{task_id}: external commit proof binding mismatch")
    if (
        path_row.get("role") != "external_effect"
        or path_row.get("producer") != task_id
        or any(
            str(value[field]).split("#", 1)[0] not in path_locators
            for field in bound_locator_fields
        )
    ):
        fail("proof", f"{task_id}: external effect path binding mismatch")


def validate_task_done_claims(
    value: object,
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    profile: ProofProfileContext,
    command_classes: dict[str, str],
    text_claim_by_id: dict[str, dict[str, object]],
    text_registry_sha256: str,
    output_content_rows: dict[str, dict[str, object]],
) -> tuple[list[dict[str, object]], set[str]]:
    if not isinstance(value, list) or not value:
        fail("proof", f"{task_id}: done claims must be nonempty")
    inputs = task_input_locators(task_io, task_id)
    outputs = task_output_locators(task_io, task_id)
    edges = validate_command_output_edges(task_io, task_id)
    path_by_locator = {
        row["locator"]: row for row in task_io["paths"]
        if isinstance(row, dict) and isinstance(row.get("locator"), str)
    }
    authored = graph_row["authored_task_detail"]
    if not isinstance(authored, dict):
        fail("proof", f"{task_id}: authored task detail is absent")
    expected_validators = expected_validator_bindings(task_id)
    rows: list[dict[str, object]] = []
    ids: set[str] = set()
    output_coverage: dict[str, int] = defaultdict(int)
    aggregate_count = 0
    positive_ids: list[str] = []
    aggregate: dict[str, object] | None = None
    observed_text_claim_ids: list[str] = []
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_DONE_CLAIM_FIELDS,
            f"{task_id}.done_claims[{index}]",
        )
        claim_id = proof_bounded_id(row["claim_id"], f"{task_id}.claim_id")
        if claim_id in ids:
            fail("proof", f"{task_id}: duplicate Done claim ID")
        ids.add(claim_id)
        claim_kind = row["claim_kind"]
        if claim_kind not in {
            "DECLARED_OUTPUT", "TEXT_EVIDENCE", "TASK_AGGREGATE",
        }:
            fail("proof", f"{claim_id}: unknown Done claim kind")
        summary = nonempty_string("proof", row["summary"], f"{claim_id}.summary")
        if row["provenance_text_sha256"] != hashlib.sha256(
            summary.encode("utf-8")
        ).hexdigest():
            fail("proof", f"{claim_id}: provenance text digest mismatch")
        producers = proof_sorted_id_set(
            row["producer_command_ids"], f"{claim_id}.producer_command_ids",
        )
        claim_inputs = proof_sorted_id_set(
            row["input_locator_ids"], f"{claim_id}.input_locator_ids",
        )
        claim_outputs = proof_sorted_id_set(
            row["output_locator_ids"], f"{claim_id}.output_locator_ids",
        )
        if not set(claim_outputs) <= set(outputs):
            fail("proof", f"{claim_id}: undeclared output in claim")
        if row["validator_binding_ids"] != expected_validators:
            fail("proof", f"{claim_id}: validator role closure mismatch")
        module_id = row["predicate_module_id"]
        if module_id not in profile.predicates:
            fail("proof", f"{claim_id}: unknown predicate module")
        validate_proof_parameter_map(
            row["predicate_parameters"],
            profile.predicates[module_id]["_parameter_fields"],
            f"{claim_id}.predicate_parameters",
        )
        if row["expected_verdict"] != "PASS":
            fail("proof", f"{claim_id}: Done claim does not require PASS")
        if row["invalidates_on"] != EXPECTED_EVIDENCE_INVALIDATION_AXES:
            fail("proof", f"{claim_id}: invalidation axis closure mismatch")
        if claim_kind == "DECLARED_OUTPUT":
            if len(claim_outputs) != 1 or claim_inputs != inputs:
                fail("proof", f"{claim_id}: output claim closure mismatch")
            locator = claim_outputs[0]
            expected_claim_id = (
                f"TASK.{task_id}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            )
            if claim_id != expected_claim_id or producers != [edges[locator]]:
                fail("proof", f"{claim_id}: exact output producer binding mismatch")
            path_row = path_by_locator.get(locator)
            content_row = output_content_rows.get(locator)
            if path_row is None or content_row is None:
                fail("proof", f"{claim_id}: declared output authority is absent")
            common_parameters = {
                "digest_rule": path_row["digest_rule"],
                "locator": locator,
                "producer_command_id": edges[locator],
            }
            content_kind = content_row["content_contract_kind"]
            if content_kind == "TREE":
                expected_module = "DECLARED_TREE_OUTPUT_V1"
                expected_parameters = common_parameters
            elif content_kind == "PUBLICATION":
                expected_module = "DECLARED_PUBLICATION_OUTPUT_V1"
                expected_parameters = None
            elif content_kind == "EVIDENCE_ENVELOPE":
                if locator != authored["artifact"]:
                    fail("proof", f"{claim_id}: evidence artifact identity mismatch")
                expected_module = "DECLARED_EVIDENCE_ENVELOPE_V1"
                resolution = content_row.get("json_resolution")
                if not isinstance(resolution, dict):
                    fail("proof", f"{claim_id}: JSON resolution is absent")
                expected_parameters = {
                    **common_parameters,
                    "canonicalization_policy": "RFC8785",
                    "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
                    "schema_id": content_row["schema_id"],
                    "schema_document_locator": (
                        resolution["schema_document_path"]
                        if resolution["schema_document_path"] is not None
                        else "NONE"
                    ),
                    "schema_fragment": (
                        resolution["schema_fragment"]
                        if resolution["schema_fragment"] is not None
                        else "NONE"
                    ),
                    "schema_resolution_class": resolution["resolver_class"],
                    "schema_resolution_id": resolution["resolver_id"],
                    "schema_resolution_sha256": (
                        resolution["schema_document_sha256"]
                        if resolution["schema_document_sha256"] is not None
                        else "BOUND_BY_OUTPUT_CONTENT_REGISTRY_V1"
                    ),
                    "validator_command_ids": resolution[
                        "validator_command_ids"
                    ],
                    "validator_source_paths": resolution[
                        "validator_source_paths"
                    ],
                }
            elif content_kind == "JSON":
                expected_module = "DECLARED_JSON_OUTPUT_V1"
                resolution = content_row.get("json_resolution")
                if not isinstance(resolution, dict):
                    fail("proof", f"{claim_id}: JSON resolution is absent")
                expected_parameters = {
                    **common_parameters,
                    "canonicalization_policy": "RFC8785",
                    "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
                    "schema_id": content_row["schema_id"],
                    "schema_document_locator": (
                        resolution["schema_document_path"]
                        if resolution["schema_document_path"] is not None
                        else "NONE"
                    ),
                    "schema_fragment": (
                        resolution["schema_fragment"]
                        if resolution["schema_fragment"] is not None
                        else "NONE"
                    ),
                    "schema_resolution_class": resolution["resolver_class"],
                    "schema_resolution_id": resolution["resolver_id"],
                    "schema_resolution_sha256": (
                        resolution["schema_document_sha256"]
                        if resolution["schema_document_sha256"] is not None
                        else "BOUND_BY_OUTPUT_CONTENT_REGISTRY_V1"
                    ),
                    "validator_command_ids": resolution[
                        "validator_command_ids"
                    ],
                    "validator_source_paths": resolution[
                        "validator_source_paths"
                    ],
                }
            elif content_kind == "BYTES":
                expected_module = "DECLARED_BYTES_OUTPUT_V1"
                expected_parameters = common_parameters
            else:
                fail("proof", f"{claim_id}: unknown output content kind")
            expected_summary = (
                f"Exact declared output {locator} is valid and producer-bound."
            )
            if (
                module_id != expected_module
                or summary != expected_summary
                or expected_parameters is not None
                and row["predicate_parameters"] != expected_parameters
            ):
                fail("proof", f"{claim_id}: output predicate authority mismatch")
            if path_row["kind"] == "external":
                validate_external_output_claim_parameters(
                    row["predicate_parameters"], task_id, locator,
                    path_row, task_io, edges[locator], content_row,
                )
            output_coverage[locator] += 1
            positive_ids.append(claim_id)
        elif claim_kind == "TEXT_EVIDENCE":
            parameters = row["predicate_parameters"]
            text_row = text_claim_by_id.get(claim_id)
            if (
                producers
                or claim_outputs
                or module_id != "TEXT_EVIDENCE_AUTHORITY_V1"
                or not isinstance(parameters, dict)
                or text_row is None
                or parameters.get("claim_id") != claim_id
                or claim_inputs != [parameters.get("authority_path")]
                or parameters.get("authority_path") not in inputs
                or summary
                != f"Frozen text-evidence claim {claim_id} is satisfied."
                or parameters != {
                    "authority_path": TEXT_EVIDENCE_REGISTRY_PATH,
                    "authority_sha256": text_registry_sha256,
                    "claim_id": claim_id,
                    "claim_payload_sha256": hashlib.sha256(
                        jcs_canonicalize(text_row, f"{claim_id}.text_row")
                    ).hexdigest(),
                    "evidence_schema": text_row["evidence_schema"],
                    "producer_task_id": task_id,
                }
            ):
                fail("proof", f"{claim_id}: text evidence authority mismatch")
            observed_text_claim_ids.append(claim_id)
            positive_ids.append(claim_id)
        else:
            aggregate_count += 1
            expected_commands = sorted(
                (
                    command_id for command_id, command_class
                    in command_classes.items()
                    if command_class != "mutation_runner"
                ),
                key=lambda item: item.encode("utf-8"),
            )
            parameters = row["predicate_parameters"]
            if (
                claim_id != f"TASK.{task_id}.DONE"
                or claim_outputs != outputs
                or claim_inputs != inputs
                or producers != sorted(
                    set(edges.values()), key=lambda item: item.encode("utf-8"),
                )
                or module_id != "TASK_AGGREGATE_V1"
                or summary != authored["done"]
                or not isinstance(parameters, dict)
                or parameters.get("required_claim_ids") != sorted(
                    positive_ids, key=lambda item: item.encode("utf-8"),
                )
                or parameters.get("required_command_ids") != expected_commands
            ):
                fail("proof", f"{task_id}: aggregate Done claim mismatch")
            aggregate = row
        rows.append(row)
    if (
        aggregate_count != 1
        or aggregate is not rows[-1]
        or output_coverage != {output: 1 for output in outputs}
        or [
            row["output_locator_ids"][0]
            for row in rows[:len(outputs)]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        ] != outputs
        or any(
            row["claim_kind"] != "DECLARED_OUTPUT"
            for row in rows[:len(outputs)]
        )
        or any(
            row["claim_kind"] != "TEXT_EVIDENCE"
            for row in rows[len(outputs):-1]
        )
    ):
        fail("proof", f"{task_id}: positive output claim coverage mismatch")
    expected_text_claim_ids = sorted(
        (
            claim_id for claim_id, text_row in text_claim_by_id.items()
            if text_row["producer_task_id"] == task_id
        ),
        key=lambda item: item.encode("utf-8"),
    )
    if observed_text_claim_ids != expected_text_claim_ids:
        fail("proof", f"{task_id}: text-evidence claim partition mismatch")
    return rows, ids


def artifact_contract_for_claim(
    task_id: str,
    claim: dict[str, object],
    validator_command_id: str,
) -> dict[str, object] | None:
    if claim["claim_kind"] != "DECLARED_OUTPUT":
        return None
    module_id = claim["predicate_module_id"]
    kind_by_module = {
        "DECLARED_BYTES_OUTPUT_V1": "BYTES",
        "DECLARED_EVIDENCE_ENVELOPE_V1": "EVIDENCE_ENVELOPE",
        "DECLARED_EXTERNAL_OUTPUT_V1": "EXTERNAL",
        "DECLARED_JSON_OUTPUT_V1": "JSON",
        "DECLARED_PUBLICATION_OUTPUT_V1": "PUBLICATION",
        "DECLARED_TREE_OUTPUT_V1": "TREE",
    }
    if module_id not in kind_by_module:
        fail("proof", f"{task_id}: output claim has no content contract kind")
    schema_id: object = None
    if module_id == "DECLARED_EVIDENCE_ENVELOPE_V1":
        schema_id = "tetra.release.evidence-envelope.v1"
    elif module_id == "DECLARED_JSON_OUTPUT_V1":
        schema_id = claim["predicate_parameters"].get("schema_id")
        if not isinstance(schema_id, str) or not schema_id:
            fail("proof", f"{task_id}: JSON output schema binding is absent")
    locator_ids = claim["output_locator_ids"]
    if not isinstance(locator_ids, list) or len(locator_ids) != 1:
        fail("proof", f"{task_id}: artifact contract output is not singular")
    return {
        "locator": locator_ids[0],
        "content_contract_kind": kind_by_module[module_id],
        "schema_id": schema_id,
        "predicate_module_id": module_id,
        "predicate_parameters_sha256": hashlib.sha256(
            jcs_canonicalize(
                claim["predicate_parameters"],
                f"{task_id}.{claim['claim_id']}.predicate_parameters",
            )
        ).hexdigest(),
        "validator_command_id": validator_command_id,
    }


def validate_evidence_proof_projection(
    task_id: str,
    evidence_row: dict[str, object],
    task_io: dict[str, object],
    claims: list[dict[str, object]],
    proof_contract_sha256: str,
) -> None:
    bootstrap = task_id.startswith("WK-EXE-")
    native_prefix = task_id in NATIVE_PREFIX_TASK_IDS
    validator_command_id = (
        f"{task_id}.seal_verifier.0"
        if bootstrap else f"{task_id}.domain_validator.0"
    )
    requirements = evidence_row.get("task_specific_requirements")
    if not isinstance(requirements, list) or len(requirements) != len(claims):
        fail("proof", f"{task_id}: evidence claim projection is incomplete")
    artifact_contracts: list[dict[str, object]] = []
    for index, claim in enumerate(claims):
        requirement = exact_keys(
            "proof", requirements[index], EVIDENCE_REQUIREMENT_FIELDS,
            f"{task_id}.task_specific_requirements[{index}]",
        )
        expected_artifact = artifact_contract_for_claim(
            task_id, claim, validator_command_id,
        )
        expected_artifacts = [] if expected_artifact is None else [expected_artifact]
        if expected_artifact is not None:
            artifact_contracts.append(expected_artifact)
        pass_predicate = exact_keys(
            "proof", requirement["pass_predicate"],
            EVIDENCE_REQUIREMENT_PREDICATE_FIELDS,
            f"{task_id}.{claim['claim_id']}.pass_predicate",
        )
        expected_pass_predicate = {
            "predicate_id": claim["predicate_module_id"],
            "predicate_parameters": claim["predicate_parameters"],
            "expected_verdict": claim["expected_verdict"],
            "producer_verdict_visible": False,
        }
        if (
            requirement["id"] != f"{task_id}.claim-validator.{index}"
            or requirement["claim_id"] != claim["claim_id"]
            or requirement["claim_contract_sha256"] != hashlib.sha256(
                jcs_canonicalize(claim, f"{task_id}.{claim['claim_id']}")
            ).hexdigest()
            or requirement["ordered_command_ids"]
            != claim["producer_command_ids"]
            or requirement["artifact_validators"] != expected_artifacts
            or pass_predicate != expected_pass_predicate
        ):
            fail("proof", f"{task_id}: evidence claim projection mismatch")
    artifact_contracts.sort(
        key=lambda row: str(row["locator"]).encode("utf-8")
    )
    dispatch = exact_keys(
        "proof", evidence_row.get("validator_dispatch"),
        EVIDENCE_VALIDATOR_DISPATCH_FIELDS,
        f"{task_id}.validator_dispatch",
    )
    dispatch_predicate = exact_keys(
        "proof", dispatch["pass_predicate"],
        EVIDENCE_DISPATCH_PREDICATE_FIELDS,
        f"{task_id}.validator_dispatch.pass_predicate",
    )
    ordered_task_commands = [
        row["id"] for row in task_io["commands"]
        if row["class"] in {"tdd", "integration"}
    ]
    if native_prefix:
        ordered_task_commands = [
            f"{task_id}.proof_engine_a.0",
            f"{task_id}.proof_engine_b.0",
            f"{task_id}.domain_validator.0",
            f"{task_id}.seal_verifier.0",
            *ordered_task_commands,
        ]
    expected_dispatch_predicate = {
        "predicate_id": (
            "NATIVE_PREFIX_TYPED_DUAL_ENGINE_AGGREGATE_V1"
            if native_prefix else "TASK_AGGREGATE_V1"
        ),
        "required_claim_ids": [claim["claim_id"] for claim in claims],
        "proof_contract_sha256": proof_contract_sha256,
        "producer_verdict_visible": False,
    }
    expected_dispatch_id = (
        f"{task_id}/seal-verifier"
        if bootstrap else f"{task_id}/domain-validator"
    )
    expected_source_package = (
        evidence_row["proof_ownership"]["seal_verifier"]
        if bootstrap else "tools/cmd/validate-task-domain"
    )
    if native_prefix:
        expected_source_package = "tools/internal/v1roadmapexec/controller"
    expected_source_digest = (
        "task-semantic-sha256+seal-verifier-tree-sha256"
        if bootstrap
        else "task-semantic-sha256+validator-tree-sha256"
    )
    if native_prefix:
        expected_source_digest = (
            "bootstrap-trust-bundle+static-proof-contract+case-manifest+"
            "command-ids+engine-a-vector+engine-b-vector+vector-agreement"
        )
    if (
        dispatch["dispatch_id"] != expected_dispatch_id
        or dispatch["task_dispatch_id"] != task_id
        or dispatch["validator_argv_command_id"]
        != validator_command_id
        or dispatch["source_package"] != expected_source_package
        or dispatch["source_digest_binding"]
        != expected_source_digest
        or dispatch["ordered_task_command_ids"] != ordered_task_commands
        or dispatch["raw_command_result_schema"]
        != "tetra.release.raw-command-result.v1"
        or dispatch["artifact_contracts"] != artifact_contracts
        or dispatch_predicate != expected_dispatch_predicate
    ):
        fail("proof", f"{task_id}: evidence dispatch projection mismatch")
    if native_prefix:
        validate_native_prefix_evidence_chain(
            task_id, evidence_row, task_io, proof_contract_sha256,
        )


def validate_native_prefix_evidence_chain(
    task_id: str,
    evidence_row: dict[str, object],
    task_io: dict[str, object],
    proof_contract_sha256: str,
) -> None:
    """Validate the closed native-prefix five-role proof chain exactly."""
    if task_id not in NATIVE_PREFIX_TASK_IDS:
        fail("proof", f"{task_id}: native-prefix proof chain outside prefix")
    commands = task_io.get("commands")
    if not isinstance(commands, list):
        fail("proof", f"{task_id}: native-prefix command authority is absent")
    ids_by_class: dict[str, list[str]] = defaultdict(list)
    for command in commands:
        if not isinstance(command, dict):
            fail("proof", f"{task_id}: malformed native-prefix command")
        command_id = command.get("id")
        command_class = command.get("class")
        if isinstance(command_id, str) and isinstance(command_class, str):
            ids_by_class[command_class].append(command_id)
    required_commands = {
        "producer": f"{task_id}.producer.0",
        "proof_engine_a": f"{task_id}.proof_engine_a.0",
        "proof_engine_b": f"{task_id}.proof_engine_b.0",
        "domain_validator": f"{task_id}.domain_validator.0",
        "seal_verifier": f"{task_id}.seal_verifier.0",
    }
    if any(
        ids_by_class.get(command_class) != [command_id]
        for command_class, command_id in required_commands.items()
    ):
        fail("proof", f"{task_id}: native-prefix command chain mismatch")
    proof_contract_ref = evidence_row.get("proof_contract_ref")
    if (
        not isinstance(proof_contract_ref, dict)
        or proof_contract_ref.get("task_id") != task_id
        or proof_contract_ref.get("proof_contract_sha256")
        != proof_contract_sha256
    ):
        fail("proof", f"{task_id}: native-prefix proof authority mismatch")
    requirements = evidence_row.get("task_specific_requirements")
    if not isinstance(requirements, list):
        fail("proof", f"{task_id}: native-prefix proof children absent")
    proof_children: list[dict[str, object]] = []
    for requirement in requirements:
        if not isinstance(requirement, dict):
            fail("proof", f"{task_id}: malformed native-prefix proof child")
        child_id = requirement.get("id")
        child_digest = requirement.get("claim_contract_sha256")
        if not isinstance(child_id, str) or not isinstance(child_digest, str):
            fail("proof", f"{task_id}: unbound native-prefix proof child")
        proof_children.append({
            "proof_child_id": child_id,
            "proof_child_sha256": child_digest,
        })
    expected = {
        "proof_profile": "NATIVE_PREFIX_EVIDENCE_V1",
        "capture_producer_command_id": required_commands["producer"],
        "proof_engine_command_ids": [
            required_commands["proof_engine_a"],
            required_commands["proof_engine_b"],
        ],
        "domain_compare_command_id": required_commands["domain_validator"],
        "seal_verifier_command_id": required_commands["seal_verifier"],
        "proof_contract_ref": proof_contract_ref,
        "proof_child_bindings": proof_children,
        "role_bindings": {
            "capture": {
                "source_path": "tools/internal/v1roadmapexec/capture",
                "build_id": "WK-EXE-03/capture-producer-reproducible-build-2",
                "process_id": f"{task_id}/native-prefix-capture",
                "root_id": "scheduler-private-raw-root",
            },
            "engine_a": {
                "source_path": "tools/internal/v1roadmapexec/enginea",
                "build_id": "WK-EXE-03/engine-a-go-reproducible-build-2",
                "process_id": f"{task_id}/proof-engine-a",
                "root_id": "scheduler-private-engine-a-vector-root",
            },
            "engine_b": {
                "source_path": "tools/roadmapexec/engine-b",
                "build_id": "WK-EXE-03/engine-b-python3.14-disjoint-proof-vm",
                "process_id": f"{task_id}/proof-engine-b",
                "root_id": "scheduler-private-engine-b-vector-root",
            },
            "agreement": {
                "source_path": "tools/internal/v1roadmapexec/controller",
                "build_id": "WK-EXE-03/typed-vector-agreement-controller",
                "process_id": f"{task_id}/domain-validator",
                "root_id": "scheduler-private-vector-agreement-receipt",
            },
            "seal": {
                "source_path": "tools/internal/v1roadmapexec/seal",
                "build_id": "WK-EXE-03/generic-seal-verifier-distinct-build",
                "process_id": f"{task_id}/seal-verifier",
                "root_id": "scheduler-private-claim-blind-seal-root",
            },
        },
        "trust_binding": "WK-EXE-06/BootstrapTrustBundleV1",
        "intermediate_locator_policy": "SCHEDULER_PRIVATE_NO_PRODUCT_LOCATOR",
    }
    if evidence_row.get("native_prefix_proof_chain") != expected:
        fail("proof", f"{task_id}: native-prefix proof chain mismatch")


def validate_task_forbidden_rules(
    value: object,
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    profile: ProofProfileContext,
) -> tuple[list[dict[str, object]], dict[str, dict[str, object]]]:
    authored = graph_row["authored_task_detail"]
    expected_summaries = [authored["forbidden"]]
    for raw_summary in task_io["negative_tests"]:
        if raw_summary not in expected_summaries:
            expected_summaries.append(raw_summary)
    if not isinstance(value, list) or len(value) != len(expected_summaries):
        fail("proof", f"{task_id}: forbidden rules must be nonempty")
    detector_ids = sorted(
        (
            row["id"] for row in task_io["commands"]
            if row["class"] in {"tdd", "integration", "domain_validator"}
        ),
        key=lambda item: item.encode("utf-8"),
    )
    rows: list[dict[str, object]] = []
    by_id: dict[str, dict[str, object]] = {}
    previous: bytes | None = None
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_FORBIDDEN_RULE_FIELDS,
            f"{task_id}.forbidden_rules[{index}]",
        )
        rule_id = proof_bounded_id(row["rule_id"], f"{task_id}.rule_id")
        encoded = rule_id.encode("utf-8")
        if rule_id in by_id or (previous is not None and encoded <= previous):
            fail("proof", f"{task_id}: forbidden rules duplicate/reordered")
        previous = encoded
        expected_rule_id = f"{task_id}.R{index + 1:03d}"
        expected_case_id = f"{task_id}.D{index + 1:03d}"
        if (
            rule_id != expected_rule_id
            or row["rule_kind"] != "OBSERVATION_ABSENCE"
        ):
            fail("proof", f"{rule_id}: forbidden-rule identity mismatch")
        summary = nonempty_string("proof", row["summary"], f"{rule_id}.summary")
        if row["provenance_text_sha256"] != hashlib.sha256(
            summary.encode("utf-8")
        ).hexdigest():
            fail("proof", f"{rule_id}: provenance text digest mismatch")
        if (
            summary != expected_summaries[index]
            or row["boundary_id"] != f"TASK_BOUNDARY:{task_id}"
        ):
            fail("proof", f"{rule_id}: authored forbidden-rule mismatch")
        module_id = row["predicate_module_id"]
        if (
            module_id != "FORBIDDEN_OBSERVATION_ABSENT_V1"
            or module_id not in profile.predicates
        ):
            fail("proof", f"{rule_id}: unknown predicate module")
        validate_proof_parameter_map(
            row["predicate_parameters"],
            profile.predicates[module_id]["_parameter_fields"],
            f"{rule_id}.predicate_parameters",
        )
        required = proof_sorted_id_set(
            row["required_case_ids"], f"{rule_id}.required_case_ids",
        )
        if not required:
            fail("proof", f"{rule_id}: forbidden rule lacks a concrete case")
        if (
            required != [expected_case_id]
            or row["predicate_parameters"] != {
                "detector_command_ids": detector_ids,
                "observation_pointer": (
                    f"/forbidden_rule_observations/{rule_id}"
                ),
                "rule_id": rule_id,
            }
        ):
            fail("proof", f"{rule_id}: forbidden-rule predicate mismatch")
        by_id[rule_id] = row
        rows.append(row)
    return rows, by_id


TASK_SEMANTIC_PREIMAGE_FIELDS = {
    "schema", "task_id", "canonical_unified_graph_row", "task_io_base_row",
    "authored_task_detail", "resolved_environment_bindings",
    "resolved_resource_profile", "resolved_network_destination_set",
    "resolved_execution_rollback_profile", "external_capability_rows",
    "output_content_registry_sha256", "resolved_output_content_rows",
    "decision_bindings", "proof_profile_sha256", "done_claims",
    "forbidden_rules", "universal_case_families", "domain_failure_cases",
    "rollback_profile_bindings",
}

OUTPUT_CONTENT_REGISTRY_FIELDS = {
    "schema", "producer_scope", "product_task_count", "bootstrap_task_count",
    "local_output_catalog_path", "local_output_catalog_sha256",
    "json_resolution_authority_path", "json_resolution_authority_sha256",
    "publication_effect_authority_path",
    "publication_effect_authority_sha256",
    "local_output_topology_sha256",
    "unified_task_count", "baseline_declared_output_count",
    "authority_expansion_declared_output_count", "local_declared_output_count",
    "external_effect_output_count", "declared_output_count", "ordering", "rows",
}
OUTPUT_CONTENT_ROW_FIELDS = {
    "task_id", "locator", "locator_kind", "content_contract_kind",
    "schema_id", "json_resolution", "external_effect_binding",
}
JSON_RESOLUTION_FIELDS = {
    "resolver_class", "resolver_id", "schema_document_path",
    "schema_fragment", "schema_document_sha256", "validator_command_ids",
    "validator_source_paths", "proof_engine_role", "seal_only_allowed",
}
EXTERNAL_EFFECT_BINDING_FIELDS = {
    "destination_id", "destination_sequence", "destination_locator",
    "destination_scheme", "ordered_destination_ids", "required_capability_ids",
    "request_subject_sha256_pointer", "response_subject_sha256_pointer",
    "remote_version_or_etag_pointer", "step_receipt_locator",
    "aggregate_receipt_locator", "raw_command_result_locator",
    "a7_observation_locator", "classifier_outcome_locator",
    "credential_receipt_locator", "authenticated_commit_state",
    "publication_boundary",
}
@dataclass(frozen=True)
class OutputContentContext:
    digest: str
    rows_by_task: dict[str, list[dict[str, object]]]
    rows_by_locator: dict[tuple[str, str], dict[str, object]]


def output_task_domain_json_schema_id(task_id: str, locator: str) -> str:
    identity = hashlib.sha256(
        task_id.encode("utf-8") + b"\0" + locator.encode("utf-8")
    ).hexdigest()
    return f"urn:tetra:task-domain-json:v1:{task_id}:{identity}"


LOCAL_OUTPUT_CATALOG_FIELDS = {
    "schema", "producer_scope", "unified_task_count", "local_output_count",
    "local_output_topology_sha256", "ordering", "contract_kind_counts",
    "rows",
}
LOCAL_OUTPUT_CATALOG_ROW_FIELDS = {
    "task_id", "locator", "locator_kind", "content_contract_kind", "schema_id",
}


def validate_local_output_catalog(
    value: object,
    raw_sha256_value: str,
    graph_value: dict[str, object],
    io_value: dict[str, object],
) -> tuple[dict[tuple[str, str], dict[str, object]], str]:
    """Validate the full semantic catalog and exact task-I/O topology join."""
    if raw_sha256_value != EXPECTED_LOCAL_OUTPUT_CATALOG_SHA256:
        fail("proof", "local output catalog same-version digest drift")
    root = exact_keys(
        "proof", value, LOCAL_OUTPUT_CATALOG_FIELDS,
        "local output catalog",
    )
    expected_counts = {
        "BYTES": 553, "JSON": 281, "EVIDENCE_ENVELOPE": 146, "TREE": 262,
    }
    rows = root["rows"]
    if (
        root["schema"] != "tetra.v1.roadmap.local-output-contract-catalog.v1"
        or root["producer_scope"]
        != "ALL_UNIFIED_IMPLEMENTATION_AND_BOOTSTRAP_LOCAL_OUTPUTS"
        or root["unified_task_count"] != 146
        or root["local_output_count"] != 1242
        or root["local_output_topology_sha256"]
        != "34ca3d22418288b584d55b41b24661cb004551d91ec952c59a71c93df9c1016b"
        or root["ordering"] != "UNIFIED_TASK_ORDER_THEN_LOCATOR_UTF8"
        or root["contract_kind_counts"] != expected_counts
        or not isinstance(rows, list)
        or len(rows) != 1242
    ):
        fail("proof", "local output catalog identity/count mismatch")
    graph_ids = [
        *(str(row["id"]) for row in graph_value["bootstrap_tasks"]),
        *(str(row["id"]) for row in graph_value["tasks"]),
    ]
    task_order = {task_id: index for index, task_id in enumerate(graph_ids)}
    io_by_task = {
        str(row["task_id"]): row
        for row in [*io_value["bootstrap_tasks"], *io_value["tasks"]]
    }
    expected_keys = {
        (task_id, str(locator))
        for task_id, io_row in io_by_task.items()
        for locator in io_row["declared_output_locators"]
        if next(
            path for path in io_row["paths"]
            if path["locator"] == locator
        )["kind"] != "external"
    }
    result: dict[tuple[str, str], dict[str, object]] = {}
    counts: defaultdict[str, int] = defaultdict(int)
    ordered: list[tuple[int, bytes]] = []
    topology: list[str] = []
    for index, raw in enumerate(rows):
        row = exact_keys(
            "proof", raw, LOCAL_OUTPUT_CATALOG_ROW_FIELDS,
            f"local output catalog row {index}",
        )
        task_id = str(row["task_id"])
        locator = str(row["locator"])
        key = (task_id, locator)
        if task_id not in task_order or key in result:
            fail("proof", "local output catalog task/key mismatch")
        order_key = (task_order[task_id], locator.encode("utf-8"))
        if ordered and order_key <= ordered[-1]:
            fail("proof", "local output catalog rows are reordered")
        ordered.append(order_key)
        io_row = io_by_task[task_id]
        path = next(
            (item for item in io_row["paths"] if item["locator"] == locator),
            None,
        )
        kind = str(row["content_contract_kind"])
        schema_id = row["schema_id"]
        expected_locator_kind = (
            "LOCAL_TREE" if path is not None and path["kind"] == "directory"
            else "LOCAL_FILE"
        )
        if (
            key not in expected_keys
            or path is None
            or path.get("output_owner") != task_id
            or row["locator_kind"] != expected_locator_kind
            or kind not in expected_counts
            or (kind in {"JSON", "EVIDENCE_ENVELOPE"})
            != isinstance(schema_id, str)
            or (kind in {"BYTES", "TREE"} and schema_id is not None)
            or (
                kind == "EVIDENCE_ENVELOPE"
                and schema_id != "tetra.release.evidence-envelope.v1"
            )
        ):
            fail("proof", f"{task_id}:{locator}: local catalog semantic mismatch")
        counts[kind] += 1
        topology.append(f"{task_id}|{locator}")
        result[key] = row
    if set(result) != expected_keys or dict(counts) != expected_counts:
        fail("proof", "local output catalog/task-I/O closure mismatch")
    preimage = bytearray(b"tetra.v1.roadmap.output-topology.v1\0")
    preimage.extend(struct.pack(">I", len(topology)))
    for item in topology:
        encoded = item.encode("utf-8")
        preimage.extend(struct.pack(">I", len(encoded)))
        preimage.extend(encoded)
    if hashlib.sha256(preimage).hexdigest() != root["local_output_topology_sha256"]:
        fail("proof", "local output catalog topology digest mismatch")
    return result, raw_sha256_value


JSON_RESOLUTION_AUTHORITY_FIELDS = {
    "schema", "producer_scope", "schema_document_count",
    "product_domain_json_count", "bootstrap_json_count",
    "evidence_envelope_count", "resolution_order",
    "schema_document_policy", "product_domain_policy",
    "bootstrap_schema_document", "bootstrap_resolutions",
    "unresolved_behavior",
}

EXPECTED_JSON_RESOLUTION_CLASS_COUNTS = {
    "EVIDENCE_ENVELOPE_SCHEMA": 146,
    "DRAFT202012_SCHEMA_DOCUMENT": 67,
    "BOOTSTRAP_KERNEL_DEFINITION": 5,
    "NATIVE_PREFIX_TYPED_DUAL_ENGINE_VALIDATOR": 39,
    "PRODUCT_TASK_DOMAIN_VALIDATOR": 170,
}


def validate_json_resolution_authority(
    value: object,
    raw_sha256_value: str,
    kernel_sha256: str,
    p74_sha256: str,
) -> dict[str, object]:
    """Validate the closed executable resolver independently of the renderer."""
    if raw_sha256_value != EXPECTED_JSON_RESOLUTION_SHA256:
        fail("proof", "JSON-resolution same-version digest drift")
    root = exact_keys(
        "proof", value, JSON_RESOLUTION_AUTHORITY_FIELDS,
        "JSON-resolution authority",
    )
    if (
        root["schema"] != "tetra.v1.roadmap.json-resolution.v2"
        or root["producer_scope"]
        != "ALL_JSON_AND_EVIDENCE_ENVELOPE_ROWS_IN_OUTPUT_CONTENT_REGISTRY"
        or root["schema_document_count"] != 77
        or root["product_domain_json_count"] != 199
        or root["bootstrap_json_count"] != 5
        or root["evidence_envelope_count"] != 146
        or root["resolution_order"] != [
            "EVIDENCE_ENVELOPE_SCHEMA",
            "DRAFT202012_SCHEMA_DOCUMENT",
            "BOOTSTRAP_KERNEL_DEFINITION",
            "NATIVE_PREFIX_TYPED_DUAL_ENGINE_VALIDATOR",
            "PRODUCT_TASK_DOMAIN_VALIDATOR",
            "REJECT_UNRESOLVED",
        ]
        or root["unresolved_behavior"] != "REJECT_BEFORE_PROOF_EVALUATION"
    ):
        fail("proof", "JSON-resolution identity/cardinality mismatch")
    p74_path = "scripts/release/v1_0/p74_exact_draft202012_v1.py"
    expected_schema_policy = {
        "resolver_class": "DRAFT202012_SCHEMA_DOCUMENT",
        "schema_id": "https://json-schema.org/draft/2020-12/schema",
        "dialect": "https://json-schema.org/draft/2020-12/schema",
        "validator_engine_id": "tetra.p74.exact-draft2020-12-engine.v1",
        "validator_source_path": p74_path,
        "validator_source_sha256": p74_sha256,
        "proof_engine_role": "STRICT_SYNTAX_PLUS_CLOSED_PROFILE_COMPILE",
        "external_ref_behavior": "REJECT",
    }
    expected_product_policy = {
        "resolver_class": "PRODUCT_TASK_DOMAIN_VALIDATOR",
        "schema_id_algorithm": (
            "urn:tetra:task-domain-json:v1:{task_id}:"
            "SHA256_UTF8_TASK_NUL_LOCATOR"
        ),
        "eligible_task_class": "PRODUCT_V1_WITH_CLOSED_NATIVE_PREFIX_OVERRIDE",
        "validator_command_class": "domain_validator",
        "validator_command_id_rule": "{task_id}.domain_validator.0",
        "validator_source_path": "tools/cmd/validate-task-domain",
        "validator_source_producer_task": "V1-000",
        "validator_source_digest_binding": (
            "TASK_SEMANTIC_SHA256_PLUS_V1_000_VALIDATOR_TREE_SHA256"
        ),
        "native_prefix_profile": "NATIVE_PREFIX_EVIDENCE_V1",
        "native_prefix_task_ids": [
            "V1-000A", "V1-000H", "V1-000B", "V1-000",
        ],
        "native_prefix_domain_json_count": 29,
        "native_prefix_capture_source_path": (
            "tools/internal/v1roadmapexec/capture"
        ),
        "native_prefix_engine_a_source_path": (
            "tools/internal/v1roadmapexec/enginea"
        ),
        "native_prefix_validator_source_path": "tools/roadmapexec/engine-b",
        "native_prefix_agreement_source_path": (
            "tools/internal/v1roadmapexec/controller"
        ),
        "native_prefix_seal_source_path": "tools/internal/v1roadmapexec/seal",
        "native_prefix_source_producer_task": "WK-EXE-03",
        "native_prefix_trust_binding_task": "WK-EXE-06",
        "native_prefix_verdict_policy": (
            "DISJOINT_CAPTURE_DUAL_ENGINE_VECTOR_AGREEMENT_AND_GENERIC_SEAL_"
            "IGNORE_PRODUCER_PASS"
        ),
        "native_prefix_proof_engine_role": (
            "TYPED_STATIC_PROOF_REPLAY_AND_DUAL_ENGINE_VECTOR_AGREEMENT"
        ),
        "native_prefix_schema_authority_policy": (
            "GENERATED_SCHEMA_BYTES_COMPARED_AGAINST_WK_EXE_06_BOUND_STATIC_"
            "TYPED_PROOF_CASES_NEVER_SELF_AUTHORIZE"
        ),
        "regular_product_proof_engine_role": (
            "STRICT_SYNTAX_AND_NOMINAL_BINDING_ONLY"
        ),
        "seal_requirement": "INDEPENDENT_TASK_UNIQUE_DOMAIN_VALIDATOR_PASS",
    }
    kernel_path = KERNEL_SCHEMA_PATH
    expected_bootstrap_document = {
        "path": kernel_path,
        "sha256": kernel_sha256,
        "schema_id": (
            "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v2"
        ),
        "validator_engine_id": "tetra.p74.exact-draft2020-12-engine.v1",
        "validator_source_path": p74_path,
        "validator_source_sha256": p74_sha256,
    }
    if (
        root["schema_document_policy"] != expected_schema_policy
        or root["product_domain_policy"] != expected_product_policy
        or root["bootstrap_schema_document"] != expected_bootstrap_document
    ):
        fail("proof", "JSON-resolution executable policy/digest mismatch")
    fragments = {
        "WK-EXE-05|.workflow/tetra-v1-roadmap-ultra-rearchitecture/"
        "execution-kernel/mutation-corpus.v1.json": (
            "#/$defs/BootstrapMutationCorpusV1"
        ),
        "WK-EXE-06|.workflow/tetra-v1-roadmap-ultra-rearchitecture/"
        "execution-kernel/source-digest-ledger.v1.json": (
            "#/$defs/BootstrapSourceDigestLedgerV1"
        ),
        "WK-EXE-06|.workflow/tetra-v1-roadmap-ultra-rearchitecture/"
        "execution-kernel/tool-capsule.v1.json": "#/$defs/ToolCapsuleV1",
        "WK-EXE-06|.workflow/tetra-v1-roadmap-ultra-rearchitecture/"
        "execution-kernel/verification-report.v1.json": (
            "#/$defs/BootstrapVerificationReportV1"
        ),
        "WK-EXE-06|.workflow/tetra-v1-roadmap-ultra-rearchitecture/"
        "execution-kernel/wk-exe-06-freeze-receipt.v1.json": (
            "#/$defs/BootstrapFreezeReceiptV1"
        ),
    }
    rows = root["bootstrap_resolutions"]
    if not isinstance(rows, list) or len(rows) != 5:
        fail("proof", "JSON-resolution bootstrap row count mismatch")
    observed: dict[str, dict[str, object]] = {}
    for index, raw in enumerate(rows):
        row = exact_keys(
            "proof", raw,
            {
                "output_key", "schema_id", "schema_fragment",
                "validator_command_ids", "validator_source_paths",
                "proof_engine_role", "seal_only_allowed",
            },
            f"JSON-resolution bootstrap row {index}",
        )
        key = str(row["output_key"])
        if key in observed or key not in fragments:
            fail("proof", "JSON-resolution bootstrap output key mismatch")
        task_id, locator = key.split("|", 1)
        expected = {
            "output_key": key,
            "schema_id": output_task_domain_json_schema_id(task_id, locator),
            "schema_fragment": fragments[key],
            "validator_command_ids": [
                f"{task_id}.proof_engine_a.0",
                f"{task_id}.proof_engine_b.0",
            ],
            "validator_source_paths": [
                "tools/internal/v1roadmapexec",
                "tools/roadmapexec/engine-b",
            ],
            "proof_engine_role": (
                "INDEPENDENT_SCHEMA_INSTANCE_VALIDATION_AND_VECTOR_AGREEMENT"
            ),
            "seal_only_allowed": False,
        }
        if row != expected:
            fail("proof", f"JSON-resolution bootstrap mismatch: {key}")
        observed[key] = row
    if list(observed) != sorted(fragments, key=lambda item: item.encode("utf-8")):
        fail("proof", "JSON-resolution bootstrap rows are reordered")
    return {
        "raw_sha256": raw_sha256_value,
        "schema_policy": expected_schema_policy,
        "product_policy": expected_product_policy,
        "kernel": expected_bootstrap_document,
        "bootstrap_by_key": observed,
    }


def expected_json_resolution(
    task_id: str,
    locator: str,
    contract_kind: str,
    schema_id: str,
    io_row: dict[str, object],
    authority: dict[str, object],
) -> dict[str, object]:
    commands = {str(row["class"]): str(row["id"]) for row in io_row["commands"]}
    kernel = authority["kernel"]
    product_policy = authority.get("product_policy")
    prefix_ids = (
        set(product_policy.get("native_prefix_task_ids", []))
        if isinstance(product_policy, dict) else set()
    )
    if task_id.startswith("WK-EXE-"):
        validator_ids = [commands["proof_engine_a"], commands["proof_engine_b"]]
        validator_sources = [
            "tools/internal/v1roadmapexec", "tools/roadmapexec/engine-b",
        ]
    elif task_id in prefix_ids:
        validator_ids = [
            commands["domain_validator"], commands["seal_verifier"],
        ]
        validator_sources = [
            str(product_policy["native_prefix_agreement_source_path"]),
            str(product_policy["native_prefix_seal_source_path"]),
        ]
    else:
        validator_ids = [commands["domain_validator"]]
        validator_sources = ["tools/cmd/validate-task-domain"]
    if contract_kind == "EVIDENCE_ENVELOPE":
        return {
            "resolver_class": "EVIDENCE_ENVELOPE_SCHEMA",
            "resolver_id": (
                "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v2"
                "#/$defs/EvidenceEnvelopeV1"
            ),
            "schema_document_path": kernel["path"],
            "schema_fragment": "#/$defs/EvidenceEnvelopeV1",
            "schema_document_sha256": kernel["sha256"],
            "validator_command_ids": validator_ids,
            "validator_source_paths": validator_sources,
            "proof_engine_role": (
                "INDEPENDENT_SCHEMA_INSTANCE_VALIDATION_AND_SEAL_BINDING"
            ),
            "seal_only_allowed": False,
        }
    key = f"{task_id}|{locator}"
    if schema_id == "https://json-schema.org/draft/2020-12/schema":
        if task_id.startswith("WK-EXE-") or not isinstance(
            authority.get("schema_policy"), dict,
        ):
            fail("proof", f"{key}: invalid schema-document resolver scope")
        policy = authority["schema_policy"]
        return {
            "resolver_class": (
                "NATIVE_PREFIX_TYPED_DUAL_ENGINE_VALIDATOR"
                if task_id in prefix_ids else "DRAFT202012_SCHEMA_DOCUMENT"
            ),
            "resolver_id": policy["validator_engine_id"],
            "schema_document_path": locator,
            "schema_fragment": "#",
            "schema_document_sha256": None,
            "validator_command_ids": validator_ids,
            "validator_source_paths": (
                validator_sources if task_id in prefix_ids else
                list(dict.fromkeys((
                    str(policy["validator_source_path"]), *validator_sources,
                )))
            ),
            "proof_engine_role": (
                product_policy["native_prefix_schema_authority_policy"]
                if task_id in prefix_ids else policy["proof_engine_role"]
            ),
            "seal_only_allowed": False,
        }
    if task_id.startswith("WK-EXE-"):
        row = authority["bootstrap_by_key"].get(key)
        if row is None:
            fail("proof", f"{key}: unresolved bootstrap JSON schema")
        return {
            "resolver_class": "BOOTSTRAP_KERNEL_DEFINITION",
            "resolver_id": str(kernel["schema_id"]) + str(row["schema_fragment"]),
            "schema_document_path": kernel["path"],
            "schema_fragment": row["schema_fragment"],
            "schema_document_sha256": kernel["sha256"],
            "validator_command_ids": row["validator_command_ids"],
            "validator_source_paths": row["validator_source_paths"],
            "proof_engine_role": row["proof_engine_role"],
            "seal_only_allowed": False,
        }
    policy = authority["product_policy"]
    expected_validator_ids = (
        [commands["domain_validator"], commands["seal_verifier"]]
        if task_id in prefix_ids else [commands["domain_validator"]]
    )
    if (
        not isinstance(policy, dict)
        or schema_id != output_task_domain_json_schema_id(task_id, locator)
        or validator_ids != expected_validator_ids
    ):
        fail("proof", f"{key}: unresolved product JSON schema")
    return {
        "resolver_class": (
            "NATIVE_PREFIX_TYPED_DUAL_ENGINE_VALIDATOR"
            if task_id in prefix_ids else "PRODUCT_TASK_DOMAIN_VALIDATOR"
        ),
        "resolver_id": schema_id,
        "schema_document_path": None,
        "schema_fragment": None,
        "schema_document_sha256": None,
        "validator_command_ids": validator_ids,
        "validator_source_paths": validator_sources,
        "proof_engine_role": (
            policy["native_prefix_proof_engine_role"]
            if task_id in prefix_ids else policy["regular_product_proof_engine_role"]
        ),
        "seal_only_allowed": False,
    }


PUBLICATION_EFFECT_AUTHORITY_FIELDS = {
    "schema", "producer_scope", "rc_effect_count", "final_effect_count",
    "effect_count", "ordering", "rows",
}
PUBLICATION_EFFECT_ROW_FIELDS = {
    "task_id", "channel", "sequence", "effect_locator", "destination_id",
    "destination_scheme", "destination_locator", "required_capability_ids",
    "request_subject_sha256_pointer", "response_subject_sha256_pointer",
    "remote_version_or_etag_pointer", "step_receipt_locator",
    "aggregate_receipt_locator", "raw_command_result_locator",
    "a7_observation_locator", "classifier_outcome_locator",
    "credential_receipt_locator", "producer_command_id",
    "authenticated_commit_state", "publication_boundary",
}


def validate_publication_effect_authority(
    value: object, raw_sha256_value: str,
) -> dict[tuple[str, str], tuple[dict[str, object], dict[str, object]]]:
    """Validate and project the digest-frozen 18-row mutation authority."""
    if raw_sha256_value != EXPECTED_PUBLICATION_EFFECT_SHA256:
        fail("proof", "publication-effect same-version digest drift")
    root = exact_keys(
        "proof", value, PUBLICATION_EFFECT_AUTHORITY_FIELDS,
        "publication-effect authority",
    )
    rows = root["rows"]
    if (
        root["schema"] != "tetra.v1.roadmap.publication-effects.v1"
        or root["producer_scope"]
        != "V1_135B_RC_AND_V1_144B_FINAL_AUTHENTICATED_EXTERNAL_COMMITS"
        or root["rc_effect_count"] != 9
        or root["final_effect_count"] != 9
        or root["effect_count"] != 18
        or root["ordering"]
        != "RC_SEQUENCE_1_TO_9_THEN_FINAL_SEQUENCE_1_TO_9"
        or not isinstance(rows, list)
        or len(rows) != 18
    ):
        fail("proof", "publication-effect identity/count mismatch")
    parsed: list[dict[str, object]] = []
    seen_destinations: set[str] = set()
    seen_locators: set[str] = set()
    seen_receipts: set[str] = set()
    expected_tasks = [*("V1-135B" for _ in range(9)), *("V1-144B" for _ in range(9))]
    for index, raw in enumerate(rows):
        row = exact_keys(
            "proof", raw, PUBLICATION_EFFECT_ROW_FIELDS,
            f"publication-effect row {index}",
        )
        task_id = expected_tasks[index]
        sequence = index % 9 + 1
        required = row["required_capability_ids"]
        unique_receipts = {
            str(row["step_receipt_locator"]),
            str(row["raw_command_result_locator"]),
            str(row["credential_receipt_locator"]),
        }
        if (
            row["task_id"] != task_id
            or row["sequence"] != sequence
            or row["channel"] != ("RC" if task_id == "V1-135B" else "FINAL")
            or row["producer_command_id"]
            != f"{task_id}.implementation_producer.0"
            or row["authenticated_commit_state"]
            != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            or row["publication_boundary"]
            != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            or row["request_subject_sha256_pointer"] != "/planned_sha256"
            or row["response_subject_sha256_pointer"] != "/response_sha256"
            or row["remote_version_or_etag_pointer"]
            != "/observed_remote/version_or_etag"
            or not isinstance(required, list)
            or required != sorted(required, key=lambda item: item.encode("utf-8"))
            or len(required) != len(set(required))
            or len(unique_receipts) != 3
            or str(row["effect_locator"]) in seen_locators
            or str(row["destination_id"]) in seen_destinations
            or unique_receipts & seen_receipts
        ):
            fail("proof", "publication-effect order/uniqueness/profile mismatch")
        seen_locators.add(str(row["effect_locator"]))
        seen_destinations.add(str(row["destination_id"]))
        seen_receipts.update(unique_receipts)
        parsed.append(row)
    ids_by_task = {
        task_id: [
            str(row["destination_id"]) for row in parsed
            if row["task_id"] == task_id
        ]
        for task_id in ("V1-135B", "V1-144B")
    }
    result = {}
    for row in parsed:
        task_id = str(row["task_id"])
        binding = {
            "destination_id": row["destination_id"],
            "destination_sequence": row["sequence"],
            "destination_locator": row["destination_locator"],
            "destination_scheme": row["destination_scheme"],
            "ordered_destination_ids": ids_by_task[task_id],
            "required_capability_ids": row["required_capability_ids"],
            "request_subject_sha256_pointer": row[
                "request_subject_sha256_pointer"
            ],
            "response_subject_sha256_pointer": row[
                "response_subject_sha256_pointer"
            ],
            "remote_version_or_etag_pointer": row[
                "remote_version_or_etag_pointer"
            ],
            "step_receipt_locator": row["step_receipt_locator"],
            "aggregate_receipt_locator": row["aggregate_receipt_locator"],
            "raw_command_result_locator": row["raw_command_result_locator"],
            "a7_observation_locator": row["a7_observation_locator"],
            "classifier_outcome_locator": row["classifier_outcome_locator"],
            "credential_receipt_locator": row["credential_receipt_locator"],
            "authenticated_commit_state": row["authenticated_commit_state"],
            "publication_boundary": row["publication_boundary"],
        }
        result[(task_id, str(row["effect_locator"]))] = (row, binding)
    if len(result) != 18:
        fail("proof", "publication-effect exact row closure mismatch")
    return result


def validate_output_content_registry(
    value: object,
    raw_sha256_value: str,
    graph_value: dict[str, object],
    io_value: dict[str, object],
    local_catalog_value: object,
    local_catalog_sha256: str,
    resolution_value: object,
    resolution_sha256: str,
    kernel_sha256: str,
    p74_sha256: str,
    publication_effect_value: object,
    publication_effect_sha256: str,
) -> OutputContentContext:
    """Validate the independent exact content type of every declared output."""
    root = exact_keys(
        "proof", value, OUTPUT_CONTENT_REGISTRY_FIELDS,
        "output-content registry",
    )
    local_catalog, local_catalog_digest = validate_local_output_catalog(
        local_catalog_value, local_catalog_sha256, graph_value, io_value,
    )
    resolution = validate_json_resolution_authority(
        resolution_value, resolution_sha256, kernel_sha256, p74_sha256,
    )
    publication_effects = validate_publication_effect_authority(
        publication_effect_value, publication_effect_sha256,
    )
    expected_topology = (
        "34ca3d22418288b584d55b41b24661cb004551d91ec952c59a71c93df9c1016b"
    )
    if (
        root["schema"] != "tetra.v1.roadmap.output-content-registry.v2"
        or root["producer_scope"]
        != "UNIFIED_IMPLEMENTATION_BOOTSTRAP_TASK_OUTPUTS_AND_PUBLICATION_EFFECTS"
        or root["local_output_catalog_path"] != LOCAL_OUTPUT_CATALOG_PATH
        or root["local_output_catalog_sha256"] != local_catalog_digest
        or root["json_resolution_authority_path"] != JSON_RESOLUTION_PATH
        or root["json_resolution_authority_sha256"]
        != resolution["raw_sha256"]
        or root["publication_effect_authority_path"]
        != PUBLICATION_EFFECT_PATH
        or root["publication_effect_authority_sha256"]
        != publication_effect_sha256
        or root["local_output_topology_sha256"] != expected_topology
        or root["product_task_count"] != 140
        or root["bootstrap_task_count"] != 6
        or root["unified_task_count"] != 146
        or root["baseline_declared_output_count"] != 1088
        or root["authority_expansion_declared_output_count"] != 154
        or root["local_declared_output_count"] != 1242
        or root["external_effect_output_count"] != 18
        or root["declared_output_count"] != 1260
        or root["ordering"] != "UNIFIED_TASK_ORDER_THEN_LOCATOR_UTF8"
    ):
        fail("proof", "output-content registry identity/count policy mismatch")
    expansion = root["authority_expansion_declared_output_count"]
    local_count = root["local_declared_output_count"]
    declared_count = root["declared_output_count"]
    if (
        not is_int(expansion, 154)
        or not is_int(local_count, 1242)
        or not is_int(declared_count, 1260)
        or local_count != 1088 + expansion
        or declared_count != local_count + 18
    ):
        fail("proof", "output-content registry arithmetic is inconsistent")
    graph_ids = [
        *(str(row["id"]) for row in graph_value["bootstrap_tasks"]),
        *(str(row["id"]) for row in graph_value["tasks"]),
    ]
    io_by_task = {
        str(row["task_id"]): row
        for row in [*io_value["bootstrap_tasks"], *io_value["tasks"]]
    }
    if set(io_by_task) != set(graph_ids):
        fail("proof", "output-content registry sees a divergent task closure")
    validator_source_rows = {
        str(row["locator"]): row for row in io_by_task["V1-000"]["paths"]
    }
    validator_source = validator_source_rows.get("tools/cmd/validate-task-domain")
    if (
        validator_source is None
        or validator_source.get("output_owner") != "V1-000"
        or validator_source.get("producer") != "V1-000"
        or validator_source.get("access") not in {"write", "read_write"}
    ):
        fail("proof", "product domain-validator source lacks V1-000 ownership")
    rows = root["rows"]
    if (
        not isinstance(rows, list)
        or len(rows) != declared_count
        or any(not isinstance(row, dict) for row in rows)
    ):
        fail("proof", "output-content registry row count mismatch")
    rows_by_task = {task_id: [] for task_id in graph_ids}
    rows_by_locator: dict[tuple[str, str], dict[str, object]] = {}
    observed_order: list[tuple[int, bytes]] = []
    task_order = {task_id: index for index, task_id in enumerate(graph_ids)}
    external_by_task: dict[str, list[dict[str, object]]] = defaultdict(list)
    resolution_counts: defaultdict[str, int] = defaultdict(int)
    local_seen = 0
    for index, raw in enumerate(rows):
        row = exact_keys(
            "proof", raw, OUTPUT_CONTENT_ROW_FIELDS,
            f"output-content registry rows[{index}]",
        )
        task_id = row["task_id"]
        locator = row["locator"]
        if (
            task_id not in task_order
            or not isinstance(locator, str)
            or not locator
        ):
            fail("proof", "output-content row has invalid task/locator")
        key = (str(task_id), locator)
        if key in rows_by_locator:
            fail("proof", f"duplicate output-content row {task_id}:{locator}")
        order_key = (task_order[str(task_id)], locator.encode("utf-8"))
        if observed_order and order_key <= observed_order[-1]:
            fail("proof", "output-content rows are reordered")
        observed_order.append(order_key)
        path_by_locator = {
            str(path["locator"]): path for path in io_by_task[str(task_id)]["paths"]
        }
        path = path_by_locator.get(locator)
        if path is None or path.get("output_owner") != task_id:
            fail("proof", f"unowned output-content locator {task_id}:{locator}")
        locator_kind = row["locator_kind"]
        contract_kind = row["content_contract_kind"]
        schema_id = row["schema_id"]
        json_resolution = row["json_resolution"]
        binding = row["external_effect_binding"]
        expected_locator_kind = (
            "EXTERNAL_EFFECT"
            if path["kind"] == "external"
            else "LOCAL_TREE"
            if path["kind"] == "directory"
            else "LOCAL_FILE"
        )
        if locator_kind != expected_locator_kind:
            fail("proof", f"{task_id}:{locator}: output locator kind mismatch")
        if locator_kind == "EXTERNAL_EFFECT":
            if (
                task_id not in {"V1-135B", "V1-144B"}
                or contract_kind != "PUBLICATION"
                or schema_id is not None
                or json_resolution is not None
            ):
                fail("proof", f"{task_id}:{locator}: invalid external effect row")
            external = exact_keys(
                "proof", binding, EXTERNAL_EFFECT_BINDING_FIELDS,
                f"{task_id}:{locator}.external_effect_binding",
            )
            authority_pair = publication_effects.get((str(task_id), locator))
            if authority_pair is None or external != authority_pair[1]:
                fail(
                    "proof",
                    f"{task_id}:{locator}: publication-effect authority mismatch",
                )
            command_edges = {
                str(edge["locator"]): edge
                for edge in io_by_task[str(task_id)]["command_output_edges"]
            }
            edge = command_edges.get(locator)
            if (
                edge is None
                or edge.get("producer_command_id")
                != authority_pair[0]["producer_command_id"]
                or edge.get("publication_boundary")
                != authority_pair[0]["publication_boundary"]
            ):
                fail(
                    "proof",
                    f"{task_id}:{locator}: publication producer/boundary mismatch",
                )
            external_by_task[str(task_id)].append(external)
        else:
            local_seen += 1
            if binding is not None:
                fail("proof", f"{task_id}:{locator}: local output has effect binding")
            catalog_row = local_catalog.get((str(task_id), locator))
            if catalog_row is None:
                fail("proof", f"{task_id}:{locator}: local catalog row is absent")
            expected_contract = catalog_row["content_contract_kind"]
            expected_schema = catalog_row["schema_id"]
            if (
                contract_kind != expected_contract
                or schema_id != expected_schema
            ):
                fail(
                    "proof",
                    f"{task_id}:{locator}: classification authority mismatch",
                )
            if expected_contract in {"JSON", "EVIDENCE_ENVELOPE"}:
                resolved = exact_keys(
                    "proof", json_resolution, JSON_RESOLUTION_FIELDS,
                    f"{task_id}:{locator}.json_resolution",
                )
                expected_resolution = expected_json_resolution(
                    str(task_id), locator, expected_contract,
                    str(expected_schema), io_by_task[str(task_id)], resolution,
                )
                if resolved != expected_resolution:
                    fail(
                        "proof",
                        f"{task_id}:{locator}: executable JSON resolution mismatch",
                    )
                resolution_counts[str(resolved["resolver_class"])] += 1
            elif json_resolution is not None:
                fail("proof", f"{task_id}:{locator}: non-JSON resolver is forbidden")
        copied = copy.deepcopy(row)
        rows_by_task[str(task_id)].append(copied)
        rows_by_locator[key] = copied
    if local_seen != local_count:
        fail("proof", "output-content local count mismatch")
    if dict(resolution_counts) != EXPECTED_JSON_RESOLUTION_CLASS_COUNTS:
        fail("proof", "JSON-resolution class cardinality mismatch")
    expected_keys = {
        (task_id, str(locator))
        for task_id, io_row in io_by_task.items()
        for locator in io_row["declared_output_locators"]
    }
    if set(rows_by_locator) != expected_keys:
        fail("proof", "output-content and task-I/O output sets differ")
    observed_effect_keys = {
        key for key, row in rows_by_locator.items()
        if row["locator_kind"] == "EXTERNAL_EFFECT"
    }
    if observed_effect_keys != set(publication_effects):
        fail("proof", "publication-effect authority/task-I/O set mismatch")
    graph_by_task = {
        str(row["id"]): row
        for row in [*graph_value["bootstrap_tasks"], *graph_value["tasks"]]
    }
    for task_id in ("V1-135B", "V1-144B"):
        external_rows = external_by_task[task_id]
        if len(external_rows) != 9:
            fail("proof", f"{task_id}: external destination count is not nine")
        destination_ids = [str(row["destination_id"]) for row in external_rows]
        expected_prefix = "RC" if task_id == "V1-135B" else "FINAL"
        if (
            [row["destination_sequence"] for row in external_rows]
            != list(range(1, 10))
            or any(
                row["ordered_destination_ids"] != destination_ids
                for row in external_rows
            )
            or any(
                not destination_id.startswith(expected_prefix + "-DEST-")
                for destination_id in destination_ids
            )
        ):
            fail("proof", f"{task_id}: external destination order/set mismatch")
        capability_inputs = {
            str(path["locator"])
            for path in io_by_task[task_id]["paths"]
            if path["role"] == "external"
        }
        required_union: set[str] = set()
        task_paths = {
            str(path["locator"]) for path in io_by_task[task_id]["paths"]
        }
        for row in external_rows:
            required = row["required_capability_ids"]
            if (
                not isinstance(required, list)
                or required != sorted(required, key=lambda item: item.encode("utf-8"))
                or not set(required) <= capability_inputs
            ):
                fail("proof", f"{task_id}: external capability set is invalid")
            required_union.update(required)
            for field in (
                "step_receipt_locator", "aggregate_receipt_locator",
                "raw_command_result_locator", "a7_observation_locator",
                "classifier_outcome_locator", "credential_receipt_locator",
            ):
                base = str(row[field]).split("#", 1)[0]
                if base not in task_paths:
                    fail("proof", f"{task_id}: external binding base is undeclared")
            if (
                row["authenticated_commit_state"]
                != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
                or row["publication_boundary"]
                != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
                or row["request_subject_sha256_pointer"] != "/planned_sha256"
                or row["response_subject_sha256_pointer"] != "/response_sha256"
                or row["remote_version_or_etag_pointer"]
                != "/observed_remote/version_or_etag"
            ):
                fail("proof", f"{task_id}: external proof binding weakened")
        if required_union != capability_inputs:
            fail("proof", f"{task_id}: external capability coverage is incomplete")
        if not set(graph_by_task[task_id]["external_requirements"]) <= required_union:
            fail("proof", f"{task_id}: graph capability is not effect-bound")
    if set(external_by_task) != {"V1-135B", "V1-144B"}:
        fail("proof", "external effects escaped the publication task boundary")
    return OutputContentContext(
        raw_sha256_value, rows_by_task, rows_by_locator,
    )
PROOF_SEMANTIC_SELECTOR_FIELDS = sorted(
    TASK_SEMANTIC_PREIMAGE_FIELDS,
    key=lambda item: item.encode("utf-8"),
)
PROOF_BASE_FAMILY_IDS = (
    "U01-PREDECESSOR", "U02-INPUT", "U03-COMMAND", "U04-OUTPUT",
    "U04-OUTPUT-EXTRA", "U05-ROLE-INDEPENDENCE",
    "U06-SEMANTIC-INVALIDATION", "U07-FORBIDDEN-STATIC-POLICY",
    "U08-BEFORE-LOCAL-COMMIT", "U08-AFTER-LOCAL-COMMIT",
    "U08-ROLLBACK-POSTCONDITION", "U09-EXTERNAL-CAPABILITY",
)
PROOF_PUBLISHER_FAMILY_IDS = (
    *PROOF_BASE_FAMILY_IDS,
    "U08-EXTERNAL-PREFLIGHT", "U08-POST-EXTERNAL-COMMIT",
)
PROOF_FAMILY_KIND_BY_ID = {
    "U01-PREDECESSOR": "U01-PREDECESSOR",
    "U02-INPUT": "U02-INPUT",
    "U03-COMMAND": "U03-COMMAND",
    "U04-OUTPUT": "U04-OUTPUT",
    "U04-OUTPUT-EXTRA": "U04-OUTPUT",
    "U05-ROLE-INDEPENDENCE": "U05-ROLE-INDEPENDENCE",
    "U06-SEMANTIC-INVALIDATION": "U06-SEMANTIC-INVALIDATION",
    "U07-FORBIDDEN-STATIC-POLICY": "U07-FORBIDDEN-STATIC-POLICY",
    "U08-BEFORE-LOCAL-COMMIT": "U08-COMMIT-ROLLBACK-FAULT",
    "U08-AFTER-LOCAL-COMMIT": "U08-COMMIT-ROLLBACK-FAULT",
    "U08-ROLLBACK-POSTCONDITION": "U08-COMMIT-ROLLBACK-FAULT",
    "U09-EXTERNAL-CAPABILITY": "U09-EXTERNAL-CAPABILITY",
    "U08-EXTERNAL-PREFLIGHT": "U08-COMMIT-ROLLBACK-FAULT",
    "U08-POST-EXTERNAL-COMMIT": "U08-COMMIT-ROLLBACK-FAULT",
}
PROOF_FAMILY_SELECTOR_KIND_BY_ID = {
    "U01-PREDECESSOR": "PREDECESSOR_ID",
    "U02-INPUT": "INPUT_LOCATOR",
    "U03-COMMAND": "COMMAND_ID",
    "U04-OUTPUT": "OUTPUT_LOCATOR",
    "U04-OUTPUT-EXTRA": "SYNTHETIC_OUTPUT",
    "U05-ROLE-INDEPENDENCE": "ROLE_PAIR",
    "U06-SEMANTIC-INVALIDATION": "INVALIDATION_AXIS",
    "U07-FORBIDDEN-STATIC-POLICY": "FORBIDDEN_RULE_ID",
    "U08-BEFORE-LOCAL-COMMIT": "COMMIT_FAULT_POINT",
    "U08-AFTER-LOCAL-COMMIT": "COMMIT_FAULT_POINT",
    "U08-ROLLBACK-POSTCONDITION": "ROLLBACK_PROFILE_ID",
    "U09-EXTERNAL-CAPABILITY": "CAPABILITY_ID",
    "U08-EXTERNAL-PREFLIGHT": "EXTERNAL_PREFLIGHT_FAULT_POINT",
    "U08-POST-EXTERNAL-COMMIT": "EXTERNAL_COMMIT_FAULT_POINT",
}
PROOF_FAMILY_OPERATORS_BY_ID = {
    "U01-PREDECESSOR": [
        "OMIT", "STALE_GENERATION", "DIGEST_SUBSTITUTE",
        "SCHEMA_FIELD_SUBSTITUTE",
    ],
    "U02-INPUT": ["OMIT", "BIT_FLIP", "DIGEST_SUBSTITUTE"],
    "U03-COMMAND": [
        "SCHEMA_FIELD_SUBSTITUTE", "TIMEOUT", "SIGNAL", "DIGEST_SUBSTITUTE",
    ],
    "U04-OUTPUT": ["OMIT", "BIT_FLIP", "SCHEMA_FIELD_SUBSTITUTE"],
    "U04-OUTPUT-EXTRA": ["EXTRA_OUTPUT"],
    "U05-ROLE-INDEPENDENCE": ["ROLE_ALIAS"],
    "U06-SEMANTIC-INVALIDATION": ["DIGEST_SUBSTITUTE"],
    "U07-FORBIDDEN-STATIC-POLICY": ["SCHEMA_FIELD_SUBSTITUTE"],
    "U08-BEFORE-LOCAL-COMMIT": ["FAULT_POINT_ABORT"],
    "U08-AFTER-LOCAL-COMMIT": ["FAULT_POINT_ABORT"],
    "U08-ROLLBACK-POSTCONDITION": ["ROLLBACK_POSTCONDITION_CORRUPT"],
    "U09-EXTERNAL-CAPABILITY": [
        "OMIT", "EXPIRE", "DESTINATION_SUBSTITUTE", "REVOKE",
        "DIGEST_SUBSTITUTE", "REPLAY",
    ],
    "U08-EXTERNAL-PREFLIGHT": ["FAULT_POINT_ABORT"],
    "U08-POST-EXTERNAL-COMMIT": ["FAULT_POINT_ABORT"],
}


def proof_role_selectors(
    task_id: str, command_classes: dict[str, str],
) -> list[str]:
    by_class: dict[str, list[str]] = defaultdict(list)
    for command_id, command_class in command_classes.items():
        by_class[command_class].append(command_id)
    expected_classes = (
        ("capture_producer", "proof_engine_a", "proof_engine_b", "seal_verifier")
        if task_id.startswith("WK-EXE-")
        else ("producer", "domain_validator", "seal_verifier")
    )
    if any(len(by_class[item]) != 1 for item in expected_classes):
        fail("proof", f"{task_id}: role-pair source cardinality mismatch")
    if task_id.startswith("WK-EXE-"):
        roles = [
            "producer=" + by_class["capture_producer"][0],
            "proof-engine-a=" + by_class["proof_engine_a"][0],
            "proof-engine-b=" + by_class["proof_engine_b"][0],
            "seal-verifier=" + by_class["seal_verifier"][0],
        ]
    else:
        roles = [
            "producer=" + by_class["producer"][0],
            "domain-validator=" + by_class["domain_validator"][0],
            "proof-engine-a=WK-EXE-03.proof_engine_a.0",
            "proof-engine-b=WK-EXE-03.proof_engine_b.0",
            "seal-verifier=" + by_class["seal_verifier"][0],
        ]
    pairs = [
        left + "|" + right
        for left_index, left in enumerate(roles)
        for right in roles[left_index + 1:]
    ]
    if task_id.startswith("V1-"):
        pairs.append("producer-verdict|domain-validator-input")
    return sorted(pairs, key=lambda item: item.encode("utf-8"))


def expected_proof_family_selectors(
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    command_classes: dict[str, str],
    forbidden_rules: dict[str, dict[str, object]],
    rollback_bindings: dict[str, dict[str, object]],
) -> dict[str, list[str]]:
    outputs = task_output_locators(task_io, task_id)
    commands = sorted(
        (
            command_id for command_id, command_class in command_classes.items()
            if command_class != "mutation_runner"
        ),
        key=lambda item: item.encode("utf-8"),
    )
    semantic = [
        *(f"SEMANTIC:{field}" for field in PROOF_SEMANTIC_SELECTOR_FIELDS),
        *(
            f"INVALIDATION:{axis}"
            for axis in EXPECTED_EVIDENCE_INVALIDATION_AXES
        ),
    ]
    external_path_ids = {
        row["locator"] for row in task_io["paths"]
        if row["role"] == "external"
    }
    external_capabilities = set(graph_row["external_requirements"])
    if not external_path_ids <= external_capabilities:
        fail("proof", f"{task_id}: external path lacks graph capability authority")
    default_rollback = rollback_profile_for_fault_point(
        "BEFORE_DOMAIN_VALIDATOR",
        rollback_bindings,
        task_id,
    )
    return {
        "U01-PREDECESSOR": sorted(
            graph_row["unified_hard_predecessors"],
            key=lambda item: item.encode("utf-8"),
        ),
        "U02-INPUT": task_input_locators(task_io, task_id),
        "U03-COMMAND": commands,
        "U04-OUTPUT": outputs,
        "U04-OUTPUT-EXTRA": ["__undeclared_output__"],
        "U05-ROLE-INDEPENDENCE": proof_role_selectors(task_id, command_classes),
        "U06-SEMANTIC-INVALIDATION": sorted(
            semantic, key=lambda item: item.encode("utf-8"),
        ),
        "U07-FORBIDDEN-STATIC-POLICY": sorted(
            forbidden_rules, key=lambda item: item.encode("utf-8"),
        ),
        "U08-BEFORE-LOCAL-COMMIT": sorted(
            (f"BEFORE_LOCAL_COMMIT:{item}" for item in commands),
            key=lambda item: item.encode("utf-8"),
        ),
        "U08-AFTER-LOCAL-COMMIT": sorted(
            (f"AFTER_LOCAL_COMMIT:{item}" for item in commands),
            key=lambda item: item.encode("utf-8"),
        ),
        "U08-ROLLBACK-POSTCONDITION": [default_rollback],
        "U09-EXTERNAL-CAPABILITY": sorted(
            external_capabilities,
            key=lambda item: item.encode("utf-8"),
        ),
        "U08-EXTERNAL-PREFLIGHT": [
            "BEFORE_A7_VALIDATION", "BEFORE_AUTHENTICATED_EXTERNAL_COMMIT",
            "BEFORE_CREDENTIAL_ACCESS", "BEFORE_FIRST_REMOTE_WRITE",
        ],
        "U08-POST-EXTERNAL-COMMIT": [
            "AFTER_AUTHENTICATED_EXTERNAL_COMMIT",
        ],
    }


def rollback_profile_for_fault_point(
    fault_point: str,
    rollback_bindings: dict[str, dict[str, object]],
    task_id: str,
) -> str:
    matches = [
        profile_id for profile_id, row in rollback_bindings.items()
        if fault_point in row["applicable_fault_point_ids"]
    ]
    if len(matches) != 1:
        fail(
            "proof",
            f"{task_id}: fault point {fault_point!r} has {len(matches)} rollback profiles",
        )
    return matches[0]


def validate_task_universal_families(
    value: object,
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    profile: ProofProfileContext,
    command_classes: dict[str, str],
    forbidden_rules: dict[str, dict[str, object]],
    rollback_bindings: dict[str, dict[str, object]],
) -> list[dict[str, object]]:
    expected_family_ids = (
        PROOF_PUBLISHER_FAMILY_IDS
        if task_id in {"V1-135B", "V1-144B"}
        else PROOF_BASE_FAMILY_IDS
    )
    if not isinstance(value, list) or len(value) != len(expected_family_ids):
        fail("proof", f"{task_id}: universal family count mismatch")
    expected_selectors = expected_proof_family_selectors(
        task_id, graph_row, task_io, command_classes, forbidden_rules,
        rollback_bindings,
    )
    default_profile = rollback_profile_for_fault_point(
        "BEFORE_DOMAIN_VALIDATOR", rollback_bindings, task_id,
    )
    base_results: dict[str, tuple[str, str]] = {
        "U01-PREDECESSOR": ("PRECONDITION_REJECTED", "TASK_PREDECESSOR_INVALID"),
        "U02-INPUT": ("PRECONDITION_REJECTED", "TASK_INPUT_DIGEST_MISMATCH"),
        "U04-OUTPUT": ("DOMAIN_VALIDATION_REJECTED", "TASK_OUTPUT_SCHEMA_INVALID"),
        "U04-OUTPUT-EXTRA": (
            "DOMAIN_VALIDATION_REJECTED", "TASK_UNDECLARED_OUTPUT",
        ),
        "U05-ROLE-INDEPENDENCE": ("SEAL_REJECTED", "TASK_PROOF_ROLE_ALIAS"),
        "U06-SEMANTIC-INVALIDATION": (
            "INTEGRATION_REJECTED", "TASK_INVALIDATION_AXIS_DRIFT",
        ),
        "U07-FORBIDDEN-STATIC-POLICY": (
            "DOMAIN_VALIDATION_REJECTED", "TASK_STATIC_POLICY_REJECTED",
        ),
        "U08-BEFORE-LOCAL-COMMIT": ("PRODUCER_FAILED", "TASK_COMMAND_FAILED"),
        "U08-AFTER-LOCAL-COMMIT": ("PRODUCER_FAILED", "TASK_COMMAND_FAILED"),
        "U08-ROLLBACK-POSTCONDITION": (
            "RECOVERY_FAILED_FATAL", "TASK_ROLLBACK_POSTCONDITION_FAILED",
        ),
        "U09-EXTERNAL-CAPABILITY": (
            "PRECONDITION_REJECTED", "TASK_CAPABILITY_INVALID",
        ),
        "U08-EXTERNAL-PREFLIGHT": ("PRODUCER_FAILED", "TASK_COMMAND_FAILED"),
        "U08-POST-EXTERNAL-COMMIT": ("PRODUCER_FAILED", "TASK_COMMAND_FAILED"),
    }
    rows: list[dict[str, object]] = []
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_UNIVERSAL_FAMILY_FIELDS,
            f"{task_id}.universal_case_families[{index}]",
        )
        family_id = expected_family_ids[index]
        family_kind = PROOF_FAMILY_KIND_BY_ID[family_id]
        if (
            row["family_kind"] != family_kind
            or row["family_id"] != family_id
            or row["selector_kind"]
            != PROOF_FAMILY_SELECTOR_KIND_BY_ID[family_id]
            or row["selector_ids"] != expected_selectors[family_id]
            or row["combination_rule"]
            != "CARTESIAN_SELECTOR_X_OPERATOR_IN_DECLARED_ORDER"
            or row["case_id_rule"]
            != f"{task_id}.<family-id>.<index6>.<full-selector-sha256>"
        ):
            fail("proof", f"{task_id}.{family_id}: family authority mismatch")
        selectors = proof_sorted_id_set(
            row["selector_ids"], f"{task_id}.{family_id}.selector_ids",
        )
        bindings = row["operator_bindings"]
        if not isinstance(bindings, list) or not bindings:
            fail("proof", f"{task_id}.{family_id}: operator bindings empty")
        observed_operators: list[str] = []
        for operator_index, raw_binding in enumerate(bindings):
            binding = exact_keys(
                "proof", raw_binding, PROOF_OPERATOR_BINDING_FIELDS,
                f"{task_id}.{family_id}.operator_bindings[{operator_index}]",
            )
            operator_id = validate_proof_operator_parameters(
                binding["mutation_operator_id"], binding["mutation_parameters"],
                profile, f"{task_id}.{family_id}",
            )
            observed_operators.append(operator_id)
            validate_proof_expected_result(
                binding, profile,
                f"{task_id}.{family_id}.{operator_id}",
            )
            if family_id == "U03-COMMAND":
                expected_exit, expected_diagnostic = {
                    "SCHEMA_FIELD_SUBSTITUTE": (
                        "PRODUCER_FAILED", "TASK_COMMAND_FAILED",
                    ),
                    "TIMEOUT": ("DEADLINE_EXPIRED", "TASK_COMMAND_DEADLINE"),
                    "SIGNAL": ("PRODUCER_FAILED", "TASK_COMMAND_FAILED"),
                    "DIGEST_SUBSTITUTE": (
                        "SEAL_REJECTED", "RAW_COMMAND_RESULT_DIGEST_MISMATCH",
                    ),
                }[operator_id]
            else:
                expected_exit, expected_diagnostic = base_results[family_id]
            if family_id == "U04-OUTPUT" and operator_id == "OMIT":
                expected_diagnostic = "TASK_DECLARED_OUTPUT_MISSING"
            expected_fault = "BEFORE_DOMAIN_VALIDATOR"
            expected_profile = default_profile
            if family_id in {
                "U08-BEFORE-LOCAL-COMMIT", "U08-AFTER-LOCAL-COMMIT",
                "U08-EXTERNAL-PREFLIGHT", "U08-POST-EXTERNAL-COMMIT",
            }:
                expected_fault = "SELECTOR_VALUE"
                expected_profile = (
                    "EXTERNAL_POST_COMMIT_NO_ROLLBACK"
                    if family_id == "U08-POST-EXTERNAL-COMMIT"
                    else "EXTERNAL_PREFLIGHT_NO_WRITE"
                    if family_id == "U08-EXTERNAL-PREFLIGHT"
                    else default_profile
                )
                for selector in selectors:
                    if rollback_profile_for_fault_point(
                        selector, rollback_bindings, task_id,
                    ) != expected_profile:
                        fail("proof", f"{task_id}.{family_id}: selector profile mismatch")
            elif family_id == "U08-ROLLBACK-POSTCONDITION":
                expected_fault = "ROLLBACK_POSTCONDITION"
            if (
                binding["expected_exit_class"] != expected_exit
                or binding["expected_diagnostic_code"] != expected_diagnostic
                or binding["fault_point_id"] != expected_fault
                or binding["rollback_profile_id"] != expected_profile
            ):
                fail("proof", f"{task_id}.{family_id}: operator result mismatch")
            if expected_fault != "SELECTOR_VALUE" and (
                expected_profile not in rollback_bindings
                or expected_fault not in rollback_bindings[expected_profile][
                    "applicable_fault_point_ids"
                ]
            ):
                fail("proof", f"{task_id}.{family_id}: rollback point mismatch")
        if observed_operators != PROOF_FAMILY_OPERATORS_BY_ID[family_id]:
            fail("proof", f"{task_id}.{family_id}: operator order/set mismatch")
        expected_count = len(selectors) * len(bindings)
        if (
            expected_count > PROOF_MAX_FAMILY_CASES
            or row["expected_expanded_case_count"] != expected_count
        ):
            fail("proof", f"{task_id}.{family_id}: expanded count mismatch")
        rows.append(row)
    return rows


def reject_generic_proof_parameters(value: object, label: str) -> None:
    forbidden = {
        "done_text", "done_text_sha256", "exact_summary", "summary",
        "generic_policy", "generic_failure",
    }
    if isinstance(value, dict):
        overlap = forbidden & set(value)
        if overlap:
            fail("proof", f"{label}: generic prose parameter keys {sorted(overlap)}")
        for key, item in value.items():
            reject_generic_proof_parameters(item, f"{label}.{key}")
    elif isinstance(value, list):
        for index, item in enumerate(value):
            reject_generic_proof_parameters(item, f"{label}[{index}]")


def validate_task_domain_cases(
    value: object,
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    profile: ProofProfileContext,
    runner_binding: dict[str, object],
    forbidden_rules: dict[str, dict[str, object]],
    rollback_bindings: dict[str, dict[str, object]],
) -> list[dict[str, object]]:
    if not isinstance(value, list) or not value:
        fail("proof", f"{task_id}: domain cases must be nonempty")
    output_set = set(task_output_locators(task_io, task_id))
    rows: list[dict[str, object]] = []
    by_id: dict[str, dict[str, object]] = {}
    previous: bytes | None = None
    referenced_by_rule: dict[str, set[str]] = defaultdict(set)
    for index, raw in enumerate(value):
        row = exact_keys(
            "proof", raw, PROOF_DOMAIN_CASE_FIELDS,
            f"{task_id}.domain_failure_cases[{index}]",
        )
        case_id = proof_bounded_id(row["case_id"], f"{task_id}.case_id")
        encoded = case_id.encode("utf-8")
        if case_id in by_id or (previous is not None and encoded <= previous):
            fail("proof", f"{task_id}: domain cases duplicate/reordered")
        previous = encoded
        rule_ids = proof_sorted_id_set(
            row["rule_ids"], f"{case_id}.rule_ids",
        )
        if not rule_ids or not set(rule_ids) <= set(forbidden_rules):
            fail("proof", f"{case_id}: unknown/empty forbidden-rule coverage")
        if (
            row["case_kind"] != "STATIC_POLICY_OBSERVATION_INJECTION"
            or any(
                forbidden_rules[rule_id]["rule_kind"]
                != "OBSERVATION_ABSENCE"
                for rule_id in rule_ids
            )
        ):
            fail("proof", f"{case_id}: rule/case kind mismatch")
        fixture = validate_proof_fixture_binding(
            row["fixture_binding"], row["case_kind"],
            f"{case_id}.fixture_binding",
        )
        operator_id = validate_proof_operator_parameters(
            row["mutation_operator_id"], row["mutation_parameters"],
            profile, case_id,
        )
        reject_generic_proof_parameters(
            row["mutation_parameters"], f"{case_id}.mutation_parameters",
        )
        if row["runner_binding_id"] != runner_binding["runner_binding_id"]:
            fail("proof", f"{case_id}: runner binding mismatch")
        validate_proof_expected_result(row, profile, case_id)
        profile_id = row["rollback_profile_id"]
        fault_point = fixture["fault_point_id"]
        if (
            profile_id not in rollback_bindings
            or fault_point not in rollback_bindings[profile_id][
                "applicable_fault_point_ids"
            ]
        ):
            fail("proof", f"{case_id}: fault-point rollback binding mismatch")
        for field in ("state_before_predicate_id", "state_after_predicate_id"):
            proof_bounded_id(row[field], f"{case_id}.{field}")
        expected_rule_id = f"{task_id}.R{index + 1:03d}"
        expected_case_id = f"{task_id}.D{index + 1:03d}"
        expected_pointer = f"/forbidden_rule_observations/{expected_rule_id}"
        expected_graph_digest = hashlib.sha256(
            jcs_canonicalize(graph_row, f"{task_id}.graph_row")
        ).hexdigest()
        if (
            case_id != expected_case_id
            or rule_ids != [expected_rule_id]
            or fixture != {
                "kind": "STATIC_GRAPH_FIXTURE",
                "graph_authority_id": "v1-roadmap-task-graph.v1.json",
                "json_pointer": expected_pointer,
                "baseline_sha256": expected_graph_digest,
                "fault_point_id": "BEFORE_DOMAIN_VALIDATOR",
            }
            or operator_id != "SCHEMA_FIELD_SUBSTITUTE"
            or row["state_before_predicate_id"] != "PRIVATE_STAGE_STATE_V1"
            or row["state_after_predicate_id"]
            != "CANONICAL_STATE_UNCHANGED_V1"
        ):
            fail("proof", f"{case_id}: static domain-case authority mismatch")
        evidence_outputs = proof_sorted_id_set(
            row["evidence_output_locator_ids"],
            f"{case_id}.evidence_output_locator_ids",
        )
        if not evidence_outputs or not set(evidence_outputs) <= output_set:
            fail("proof", f"{case_id}: evidence output closure mismatch")
        consumers = proof_sorted_id_set(
            row["invalidated_consumer_ids"],
            f"{case_id}.invalidated_consumer_ids",
        )
        if task_id not in consumers or "ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS" not in consumers:
            fail("proof", f"{case_id}: invalidated consumer closure mismatch")
        recovery = operator_id == "ROLLBACK_POSTCONDITION_CORRUPT"
        if recovery is not (row["expected_exit_class"] == "RECOVERY_FAILED_FATAL"):
            fail("proof", f"{case_id}: recovery-failure classification mismatch")
        for rule_id in rule_ids:
            referenced_by_rule[rule_id].add(case_id)
        by_id[case_id] = row
        rows.append(row)
    for rule_id, rule in forbidden_rules.items():
        if set(rule["required_case_ids"]) != referenced_by_rule[rule_id]:
            fail("proof", f"{rule_id}: required case manifest mismatch")
    return rows


def expand_universal_proof_cases(
    task_id: str,
    families: list[dict[str, object]],
    runner_binding: dict[str, object],
    rollback_bindings: dict[str, dict[str, object]],
    outputs: list[str],
) -> list[dict[str, object]]:
    cases: list[dict[str, object]] = []
    consumers = sorted(
        [task_id, "ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS"],
        key=lambda item: item.encode("utf-8"),
    )
    for family in families:
        family_id = family["family_id"]
        selectors = family["selector_ids"]
        case_index = 0
        for selector in selectors:
            selector_digest = hashlib.sha256(selector.encode("utf-8")).hexdigest()
            for binding in family["operator_bindings"]:
                case_index += 1
                fault_point = (
                    selector
                    if binding["fault_point_id"] == "SELECTOR_VALUE"
                    else binding["fault_point_id"]
                )
                profile_id = binding["rollback_profile_id"]
                case_id = (
                    f"{task_id}.{family_id}.{case_index:06d}.{selector_digest}"
                )
                cases.append({
                    "case_id": case_id,
                    "task_id": task_id,
                    "source_kind": "UNIVERSAL_FAMILY",
                    "source_id": family_id,
                    "selector_kind": family["selector_kind"],
                    "selector_id": selector,
                    "selector_sha256": selector_digest,
                    "mutation_operator_id": binding["mutation_operator_id"],
                    "mutation_parameters": copy.deepcopy(
                        binding["mutation_parameters"]
                    ),
                    "runner_binding_id": runner_binding["runner_binding_id"],
                    "fault_point_id": fault_point,
                    "expected_exit_class": binding["expected_exit_class"],
                    "expected_exit_code": binding["expected_exit_code"],
                    "expected_diagnostic_code": binding[
                        "expected_diagnostic_code"
                    ],
                    "expected_verdict": binding["expected_verdict"],
                    "rollback_profile_id": profile_id,
                    "state_before_predicate_id": "PRIVATE_STAGE_STATE_V1",
                    "state_after_predicate_id": (
                        "ROLLBACK_POSTCONDITION_V1"
                        if binding["mutation_operator_id"]
                        == "ROLLBACK_POSTCONDITION_CORRUPT"
                        else "CANONICAL_STATE_UNCHANGED_V1"
                    ),
                    "evidence_output_locator_ids": copy.deepcopy(outputs),
                    "invalidated_consumer_ids": consumers,
                })
    return cases


def expand_domain_proof_cases(
    task_id: str,
    domain_cases: list[dict[str, object]],
) -> list[dict[str, object]]:
    rows: list[dict[str, object]] = []
    for case in domain_cases:
        fixture = case["fixture_binding"]
        selector_id = case["case_id"]
        rows.append({
            "case_id": case["case_id"],
            "task_id": task_id,
            "source_kind": "DOMAIN_FAILURE_CASE",
            "source_id": case["case_id"],
            "selector_kind": "FORBIDDEN_RULE_CASE",
            "selector_id": selector_id,
            "selector_sha256": hashlib.sha256(
                selector_id.encode("utf-8")
            ).hexdigest(),
            "mutation_operator_id": case["mutation_operator_id"],
            "mutation_parameters": copy.deepcopy(case["mutation_parameters"]),
            "runner_binding_id": case["runner_binding_id"],
            "fault_point_id": fixture["fault_point_id"],
            "expected_exit_class": case["expected_exit_class"],
            "expected_exit_code": case["expected_exit_code"],
            "expected_diagnostic_code": case["expected_diagnostic_code"],
            "expected_verdict": case["expected_verdict"],
            "rollback_profile_id": case["rollback_profile_id"],
            "state_before_predicate_id": case["state_before_predicate_id"],
            "state_after_predicate_id": case["state_after_predicate_id"],
            "evidence_output_locator_ids": copy.deepcopy(
                case["evidence_output_locator_ids"]
            ),
            "invalidated_consumer_ids": copy.deepcopy(
                case["invalidated_consumer_ids"]
            ),
        })
    return rows


def validate_expanded_proof_case(
    value: object,
    task_id: str,
    profile: ProofProfileContext,
    runner_binding: dict[str, object],
    rollback_bindings: dict[str, dict[str, object]],
    output_set: set[str],
    label: str,
) -> dict[str, object]:
    row = exact_keys("proof", value, EXPANDED_PROOF_CASE_FIELDS, label)
    if row["task_id"] != task_id:
        fail("proof", f"{label}: expanded-case task mismatch")
    proof_bounded_id(row["case_id"], f"{label}.case_id")
    if row["source_kind"] not in {"UNIVERSAL_FAMILY", "DOMAIN_FAILURE_CASE"}:
        fail("proof", f"{label}: expanded-case source kind mismatch")
    for field in ("source_id", "selector_kind"):
        proof_bounded_id(row[field], f"{label}.{field}")
    for field in ("selector_id", "fault_point_id"):
        canonical_utf8_string(row[field], f"{label}.{field}", maximum_bytes=4096)
    if row["selector_sha256"] != hashlib.sha256(
        row["selector_id"].encode("utf-8")
    ).hexdigest():
        fail("proof", f"{label}: selector digest mismatch")
    validate_proof_operator_parameters(
        row["mutation_operator_id"], row["mutation_parameters"], profile, label,
    )
    reject_generic_proof_parameters(
        row["mutation_parameters"], f"{label}.mutation_parameters",
    )
    if row["runner_binding_id"] != runner_binding["runner_binding_id"]:
        fail("proof", f"{label}: expanded-case runner mismatch")
    validate_proof_expected_result(row, profile, label)
    profile_id = row["rollback_profile_id"]
    if (
        profile_id not in rollback_bindings
        or row["fault_point_id"] not in rollback_bindings[profile_id][
            "applicable_fault_point_ids"
        ]
    ):
        fail("proof", f"{label}: expanded-case rollback mismatch")
    for field in ("state_before_predicate_id", "state_after_predicate_id"):
        proof_bounded_id(row[field], f"{label}.{field}")
    evidence_outputs = proof_sorted_id_set(
        row["evidence_output_locator_ids"], f"{label}.evidence_output_locator_ids",
    )
    if not evidence_outputs or not set(evidence_outputs) <= output_set:
        fail("proof", f"{label}: expanded evidence output closure mismatch")
    consumers = proof_sorted_id_set(
        row["invalidated_consumer_ids"], f"{label}.invalidated_consumer_ids",
    )
    if task_id not in consumers or "ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS" not in consumers:
        fail("proof", f"{label}: expanded consumer closure mismatch")
    return row


def validate_task_proof_contract(
    value: object,
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    evidence_row: dict[str, object],
    case_manifest: dict[str, object],
    profile: ProofProfileContext,
    text_claim_by_id: dict[str, dict[str, object]],
    text_registry_sha256: str,
    output_content_rows: dict[str, dict[str, object]],
) -> TaskProofContext:
    contract = exact_keys(
        "proof", value, TASK_PROOF_CONTRACT_FIELDS,
        f"proof_contract[{task_id}]",
    )
    if (
        contract["schema"] != "tetra.v1.roadmap.task-proof-contract.v1"
        or contract["task_id"] != task_id
        or contract["proof_profile_sha256"] != profile.digest
    ):
        fail("proof", f"{task_id}: proof contract identity/profile mismatch")
    require_proof_sha256(
        contract["task_semantic_sha256"], f"{task_id}.task_semantic_sha256",
    )
    commands, command_classes = proof_task_commands(task_io, task_id)
    validate_command_output_edges(task_io, task_id)
    runner = validate_proof_runner_binding(contract["runner_binding"], task_id, set(commands))
    if (
        task_id.startswith("V1-")
        and command_classes.get(runner["runner_command_id"]) != "mutation_runner"
    ):
        fail("proof", f"{task_id}: in-task proof runner class mismatch")
    rollback_bindings = validate_proof_rollback_bindings(
        contract["rollback_profile_bindings"], profile, task_id,
    )
    validate_exact_task_rollback_bindings(
        task_id, graph_row, command_classes, rollback_bindings,
    )
    claims, _claim_ids = validate_task_done_claims(
        contract["done_claims"], task_id, graph_row, task_io, profile,
        command_classes, text_claim_by_id, text_registry_sha256,
        output_content_rows,
    )
    for claim in claims:
        reject_generic_proof_parameters(
            claim["predicate_parameters"],
            f"{claim['claim_id']}.predicate_parameters",
        )
    validate_evidence_proof_projection(
        task_id, evidence_row, task_io, claims,
        contract["proof_contract_sha256"],
    )
    rules, rules_by_id = validate_task_forbidden_rules(
        contract["forbidden_rules"], task_id, graph_row, task_io, profile,
    )
    aggregate_claim = claims[-1]
    if aggregate_claim["predicate_parameters"].get(
        "forbidden_rule_ids"
    ) != sorted(rules_by_id, key=lambda item: item.encode("utf-8")):
        fail("proof", f"{task_id}: aggregate forbidden-rule closure mismatch")
    for rule in rules:
        reject_generic_proof_parameters(
            rule["predicate_parameters"],
            f"{rule['rule_id']}.predicate_parameters",
        )
    families = validate_task_universal_families(
        contract["universal_case_families"], task_id, graph_row, task_io,
        profile, command_classes, rules_by_id, rollback_bindings,
    )
    domain_cases = validate_task_domain_cases(
        contract["domain_failure_cases"], task_id, graph_row, task_io, profile,
        runner, rules_by_id, rollback_bindings,
    )
    expected_cases = [
        *expand_universal_proof_cases(
            task_id, families, runner, rollback_bindings,
            task_output_locators(task_io, task_id),
        ),
        *expand_domain_proof_cases(task_id, domain_cases),
    ]
    expected_cases.sort(key=lambda row: row["case_id"].encode("utf-8"))
    if len({row["case_id"] for row in expected_cases}) != len(expected_cases):
        fail("proof", f"{task_id}: expanded case identity collision")
    if len(expected_cases) > PROOF_MAX_TOTAL_CASES:
        fail("proof", f"{task_id}: expanded case limit exceeded")

    case_row = exact_keys(
        "proof", case_manifest, PROOF_TASK_CASE_MANIFEST_FIELDS,
        f"task_case_manifest[{task_id}]",
    )
    if (
        case_row["task_id"] != task_id
        or case_row["task_semantic_sha256"] != contract["task_semantic_sha256"]
        or case_row["expanded_case_count"] != len(expected_cases)
        or contract["expanded_case_count"] != len(expected_cases)
    ):
        fail("proof", f"{task_id}: proof case count/semantic join mismatch")
    actual_cases = case_row["cases"]
    if not isinstance(actual_cases, list) or len(actual_cases) != len(expected_cases):
        fail("proof", f"{task_id}: materialized case array mismatch")
    previous: bytes | None = None
    for index, raw in enumerate(actual_cases):
        actual = validate_expanded_proof_case(
            raw, task_id, profile, runner, rollback_bindings,
            set(task_output_locators(task_io, task_id)),
            f"{task_id}.cases[{index}]",
        )
        encoded = actual["case_id"].encode("utf-8")
        if previous is not None and encoded <= previous:
            fail("proof", f"{task_id}: materialized cases duplicate/reordered")
        previous = encoded
    if jcs_canonicalize(actual_cases, f"{task_id}.actual_cases") != jcs_canonicalize(
        expected_cases, f"{task_id}.expected_cases",
    ):
        fail("proof", f"{task_id}: independent case expansion mismatch")
    case_digest = expanded_case_manifest_digest(case_row)
    if (
        case_row["expanded_case_manifest_sha256"] != case_digest
        or contract["expanded_case_manifest_sha256"] != case_digest
    ):
        fail("proof", f"{task_id}: expanded case manifest digest mismatch")
    contract_digest = proof_contract_digest(contract)
    if contract["proof_contract_sha256"] != contract_digest:
        fail("proof", f"{task_id}: proof contract digest mismatch")
    expected_ref = {
        "task_id": task_id,
        "task_semantic_sha256": contract["task_semantic_sha256"],
        "proof_contract_sha256": contract_digest,
        "expanded_case_count": len(expected_cases),
        "expanded_case_manifest_sha256": case_digest,
    }
    io_ref = validate_proof_ref(
        task_io["proof_contract_ref"], task_id, f"{task_id}.task_io.proof_ref",
    )
    evidence_ref = validate_proof_ref(
        evidence_row["proof_contract_ref"], task_id,
        f"{task_id}.evidence.proof_ref",
    )
    if io_ref != expected_ref or evidence_ref != expected_ref:
        fail("proof", f"{task_id}: registry/task-I/O/evidence proof-ref mismatch")
    return TaskProofContext(contract, expected_ref, expected_cases)


DECISION_BINDING_FIELDS = {
    "decision_id", "canonical_source_path", "canonical_payload_sha256",
    "whole_source_sha256", "compatibility_boundary_id",
}
RESOLVED_ENVIRONMENT_BINDING_FIELDS = {"name", "binding"}
RESOLVED_RESOURCE_PROFILE_FIELDS = {"profile_id", "profile"}
RESOLVED_NETWORK_SET_FIELDS = {"set_id", "destinations"}
RESOLVED_EXECUTION_ROLLBACK_FIELDS = {"profile_id", "profile"}


def build_task_semantic_preimage(
    task_id: str,
    graph_row: dict[str, object],
    task_io: dict[str, object],
    io_value: dict[str, object],
    capability_by_id: dict[str, dict[str, object]],
    decision_by_id: dict[str, dict[str, object]],
    profile: ProofProfileContext,
    contract: dict[str, object],
    output_content: OutputContentContext,
) -> dict[str, object]:
    referenced_environment = sorted(
        {
            reference
            for command in task_io["commands"]
            for reference in command["environment_refs"]
        },
        key=lambda item: item.encode("utf-8"),
    )
    bindings = io_value["environment_bindings"]
    if not isinstance(bindings, dict) or not set(referenced_environment) <= set(bindings):
        fail("proof", f"{task_id}: resolved environment closure is absent")
    resolved_environment = [
        {"name": name, "binding": copy.deepcopy(bindings[name])}
        for name in referenced_environment
    ]
    for index, row in enumerate(resolved_environment):
        exact_keys(
            "proof", row, RESOLVED_ENVIRONMENT_BINDING_FIELDS,
            f"{task_id}.resolved_environment_bindings[{index}]",
        )

    resource_id = task_io["resource_profile"]
    network_id = task_io["network_destination_set"]
    execution_rollback_id = task_io["rollback_profile"]
    for source, identifier, label in (
        (io_value["resource_profiles"], resource_id, "resource profile"),
        (io_value["network_destination_sets"], network_id, "network set"),
        (io_value["rollback_profiles"], execution_rollback_id, "execution rollback"),
    ):
        if not isinstance(source, dict) or identifier not in source:
            fail("proof", f"{task_id}: unresolved {label}")

    external_path_ids = {
        row["locator"] for row in task_io["paths"]
        if row["role"] == "external"
    }
    external_id_set = set(graph_row["external_requirements"])
    if not external_path_ids <= external_id_set:
        fail("proof", f"{task_id}: external locator lacks capability row")
    external_ids = sorted(
        external_id_set, key=lambda item: item.encode("utf-8")
    )
    if not set(external_ids) <= set(capability_by_id):
        fail("proof", f"{task_id}: unresolved external capability")
    decisions = sorted(
        graph_row["decisions"], key=lambda item: item.encode("utf-8")
    )
    if not set(decisions) <= set(decision_by_id):
        fail("proof", f"{task_id}: unresolved decision binding")
    decision_rows = [copy.deepcopy(decision_by_id[item]) for item in decisions]
    for index, row in enumerate(decision_rows):
        exact_keys(
            "proof", row, DECISION_BINDING_FIELDS,
            f"{task_id}.decision_bindings[{index}]",
        )

    io_base = copy.deepcopy(task_io)
    for field in (
        "proof_contract_ref", "negative_tests", "evidence_requirements",
        "runtime_failure_rollback",
    ):
        if field not in io_base:
            fail("proof", f"{task_id}: I/O base lacks derived field {field}")
        io_base.pop(field)
    preimage = {
        "schema": "tetra.v1.roadmap.task-semantic-preimage.v1",
        "task_id": task_id,
        "canonical_unified_graph_row": copy.deepcopy(graph_row),
        "task_io_base_row": io_base,
        "authored_task_detail": copy.deepcopy(graph_row["authored_task_detail"]),
        "resolved_environment_bindings": resolved_environment,
        "resolved_resource_profile": {
            "profile_id": resource_id,
            "profile": copy.deepcopy(io_value["resource_profiles"][resource_id]),
        },
        "resolved_network_destination_set": {
            "set_id": network_id,
            "destinations": copy.deepcopy(
                io_value["network_destination_sets"][network_id]
            ),
        },
        "resolved_execution_rollback_profile": {
            "profile_id": execution_rollback_id,
            "profile": copy.deepcopy(
                io_value["rollback_profiles"][execution_rollback_id]
            ),
        },
        "external_capability_rows": [
            copy.deepcopy(capability_by_id[item]) for item in external_ids
        ],
        "output_content_registry_sha256": output_content.digest,
        "resolved_output_content_rows": copy.deepcopy(
            output_content.rows_by_task[task_id]
        ),
        "decision_bindings": decision_rows,
        "proof_profile_sha256": profile.digest,
        "done_claims": copy.deepcopy(contract["done_claims"]),
        "forbidden_rules": copy.deepcopy(contract["forbidden_rules"]),
        "universal_case_families": copy.deepcopy(
            contract["universal_case_families"]
        ),
        "domain_failure_cases": copy.deepcopy(contract["domain_failure_cases"]),
        "rollback_profile_bindings": copy.deepcopy(
            contract["rollback_profile_bindings"]
        ),
    }
    exact_keys(
        "proof", preimage, TASK_SEMANTIC_PREIMAGE_FIELDS,
        f"{task_id}.semantic_preimage",
    )
    exact_keys(
        "proof", preimage["resolved_resource_profile"],
        RESOLVED_RESOURCE_PROFILE_FIELDS, f"{task_id}.resolved_resource_profile",
    )
    exact_keys(
        "proof", preimage["resolved_network_destination_set"],
        RESOLVED_NETWORK_SET_FIELDS,
        f"{task_id}.resolved_network_destination_set",
    )
    exact_keys(
        "proof", preimage["resolved_execution_rollback_profile"],
        RESOLVED_EXECUTION_ROLLBACK_FIELDS,
        f"{task_id}.resolved_execution_rollback_profile",
    )
    return preimage


def task_semantic_digest(task_id: str, preimage: object) -> str:
    return task_scoped_framed_jcs_digest(
        PROOF_SEMANTIC_DOMAIN, task_id, preimage,
        f"{task_id}.task_semantic_preimage",
    )


def reject_embedded_legacy_proof(value: object, label: str) -> None:
    forbidden_keys = {
        "claim_spec_operations", "claim_spec_sha256", "failure_cases",
        "generic_failure_policy", "task_claim_plans",
    }
    if isinstance(value, dict):
        overlap = forbidden_keys & set(value)
        if overlap:
            fail("proof", f"{label}: legacy proof authority {sorted(overlap)}")
        for key, item in value.items():
            reject_embedded_legacy_proof(item, f"{label}.{key}")
    elif isinstance(value, list):
        for index, item in enumerate(value):
            reject_embedded_legacy_proof(item, f"{label}[{index}]")


def validate_text_evidence_registry(
    value: object,
) -> dict[str, dict[str, object]]:
    registry = exact_keys(
        "proof", value,
        {"schema", "assignment_policy", "claim_count", "claims"},
        "text-evidence claim registry",
    )
    if (
        registry["schema"]
        != "tetra.surface.text-evidence-claim-registry.v1"
        or registry["assignment_policy"]
        != "EXACT_CLOSED_SINGLE_OWNER_PARTITION"
        or registry["claim_count"] != 24
        or not isinstance(registry["claims"], list)
        or len(registry["claims"]) != 24
    ):
        fail("proof", "text-evidence registry identity/count mismatch")
    result: dict[str, dict[str, object]] = {}
    for index, raw in enumerate(registry["claims"], 1):
        row = exact_keys(
            "proof", raw,
            {
                "acceptance_summary", "claim_id", "evidence_schema",
                "producer_task_id",
            },
            f"text_evidence.claims[{index - 1}]",
        )
        claim_id = f"TE-V1-{index:03d}"
        if (
            row["claim_id"] != claim_id
            or row["evidence_schema"] != "tetra.surface.text-evidence.v1"
            or not isinstance(row["acceptance_summary"], str)
            or not row["acceptance_summary"]
            or not isinstance(row["producer_task_id"], str)
            or row["producer_task_id"] not in {
                "V1-076A", "V1-076B", "V1-076C", "V1-076D", "V1-076E",
            }
        ):
            fail("proof", f"{claim_id}: text-evidence row mismatch")
        result[claim_id] = row
    return result


def validate_proof_authorities(
    graph_value: dict[str, object],
    io_value: dict[str, object],
    evidence_value: dict[str, object],
    capability_value: dict[str, object],
    proof_value: dict[str, object],
    case_value: dict[str, object],
    decision_by_id: dict[str, dict[str, object]],
    text_registry_value: dict[str, object],
    text_registry_sha256: str,
    output_content: OutputContentContext,
) -> tuple[dict[str, int], dict[str, TaskProofContext]]:
    exact_keys("proof", proof_value, PROOF_REGISTRY_FIELDS, "proof registry")
    if proof_value["schema"] != "tetra.v1.roadmap.proof-registry.v2":
        fail("proof", "proof registry schema mismatch")
    exact_keys("proof", case_value, PROOF_CASE_MANIFEST_FIELDS, "proof case manifest")
    if case_value["schema"] != "tetra.v1.roadmap.proof-case-manifest.v2":
        fail("proof", "proof case manifest schema mismatch")
    expected_counts = {
        "product_task_count": 140,
        "bootstrap_task_count": 6,
        "unified_task_count": 146,
    }
    for name, expected in expected_counts.items():
        if proof_value[name] != expected or case_value[name] != expected:
            fail("proof", f"proof authority {name} mismatch")
    profile = validate_proof_profile(proof_value["proof_profile"])
    text_claim_by_id = validate_text_evidence_registry(text_registry_value)

    product_graph_rows = graph_value["tasks"]
    bootstrap_graph_rows = graph_value["bootstrap_tasks"]
    expected_ids = [
        *(row["id"] for row in bootstrap_graph_rows),
        *(row["id"] for row in product_graph_rows),
    ]
    graph_by_id = {
        row["id"]: row for row in [*bootstrap_graph_rows, *product_graph_rows]
    }
    io_by_id = {
        row["task_id"]: row
        for row in [*io_value["bootstrap_tasks"], *io_value["tasks"]]
    }
    evidence_by_id = {
        row["task_id"]: row
        for row in [
            *evidence_value["bootstrap_contracts"], *evidence_value["contracts"],
        ]
    }
    capability_by_id = {
        row["capability_id"]: row for row in capability_value["capabilities"]
    }
    contracts = proof_value["proof_contracts"]
    case_rows = case_value["task_case_manifests"]
    if (
        not isinstance(contracts, list) or not isinstance(case_rows, list)
        or any(not isinstance(row, dict) for row in contracts)
        or any(not isinstance(row, dict) for row in case_rows)
        or [row.get("task_id") for row in contracts] != expected_ids
        or [row.get("task_id") for row in case_rows] != expected_ids
        or set(io_by_id) != set(expected_ids)
        or set(evidence_by_id) != set(expected_ids)
    ):
        fail("proof", "unified proof task order/closure mismatch")
    reject_embedded_legacy_proof(proof_value, "proof_registry")
    reject_embedded_legacy_proof(io_value, "task_io")
    reject_embedded_legacy_proof(evidence_value, "evidence")

    contexts: dict[str, TaskProofContext] = {}
    total_cases = 0
    for index, task_id in enumerate(expected_ids):
        context = validate_task_proof_contract(
            contracts[index], task_id, graph_by_id[task_id], io_by_id[task_id],
            evidence_by_id[task_id], case_rows[index], profile,
            text_claim_by_id, text_registry_sha256,
            {
                str(row["locator"]): row
                for row in output_content.rows_by_task[task_id]
            },
        )
        semantic_preimage = build_task_semantic_preimage(
            task_id, graph_by_id[task_id], io_by_id[task_id], io_value,
            capability_by_id, decision_by_id, profile, context.contract,
            output_content,
        )
        if context.contract["task_semantic_sha256"] != task_semantic_digest(
            task_id, semantic_preimage,
        ):
            fail("proof", f"{task_id}: task semantic digest mismatch")
        expected_claim_ids = [
            row["claim_id"] for row in context.contract["done_claims"]
        ]
        if evidence_by_id[task_id]["claim_ids"] != expected_claim_ids:
            fail("proof", f"{task_id}: evidence claim projection mismatch")
        contexts[task_id] = context
        total_cases += len(context.expanded_cases)
        if total_cases > PROOF_MAX_TOTAL_CASES:
            fail("proof", "unified expanded case limit exceeded")
    if case_value["expanded_case_count"] != total_cases:
        fail("proof", "unified expanded case count mismatch")
    return {
        "proof_profiles": 1,
        "proof_contracts": len(contexts),
        "expanded_proof_cases": total_cases,
        "proof_semantic_digests": len(contexts),
    }, contexts


def proof_decision_payload_bytes(decision_id: str, source: bytes) -> bytes:
    if decision_id not in PROOF_LEDGER_SECTION_DECISIONS:
        return source
    try:
        text = source.decode("utf-8")
    except UnicodeError as exc:
        fail("proof", f"{decision_id}: decision source is not UTF-8: {exc}")
    heading = re.compile(
        rf"(?m)^(?P<marks>##|###) {re.escape(decision_id)}(?:\s|—|$).*\n"
    )
    match = heading.search(text)
    if match is None:
        fail("proof", f"{decision_id}: ledger section is absent")
    level = len(match.group("marks"))
    end = len(text)
    for candidate in re.finditer(r"(?m)^(?P<marks>##|###) TD-[^\n]*\n", text[match.end():]):
        if len(candidate.group("marks")) <= level:
            end = match.end() + candidate.start()
            break
    return text[match.start():end].encode("utf-8")


def build_proof_decision_bindings(
    view: RepoView, graph_value: dict[str, object],
) -> dict[str, dict[str, object]]:
    decision_ids = sorted(
        {
            decision_id
            for row in [
                *graph_value["bootstrap_tasks"], *graph_value["tasks"],
            ]
            for decision_id in row["decisions"]
        },
        key=lambda item: item.encode("utf-8"),
    )
    missing = set(decision_ids) - set(PROOF_DECISION_SOURCE_PATHS)
    if missing:
        fail("proof", f"decision source mapping missing {sorted(missing)}")
    result: dict[str, dict[str, object]] = {}
    for decision_id in decision_ids:
        relative = PROOF_DECISION_SOURCE_PATHS[decision_id]
        canonical_relative("proof", relative, f"{decision_id}.canonical_source_path")
        source = view.read_bytes(relative, 64 * 1024 * 1024)
        payload = proof_decision_payload_bytes(decision_id, source)
        identity = decision_id.encode("utf-8")
        payload_digest = hashlib.sha256(
            b"tetra.v1.decision-payload.v1\0"
            + struct.pack(">I", len(identity)) + identity
            + struct.pack(">Q", len(payload)) + payload
        ).hexdigest()
        row = {
            "decision_id": decision_id,
            "canonical_source_path": relative,
            "canonical_payload_sha256": payload_digest,
            "whole_source_sha256": hashlib.sha256(source).hexdigest(),
            "compatibility_boundary_id": f"TETRA_V1:{decision_id}",
        }
        exact_keys(
            "proof", row, DECISION_BINDING_FIELDS,
            f"decision_binding[{decision_id}]",
        )
        result[decision_id] = row
    return result


def normalize_authority_entries(
    registry: object,
) -> tuple[dict[str, dict[str, object]], list[dict[str, object]]]:
    """Validate registry ordering and return path map plus authority-set value."""
    if not isinstance(registry, dict):
        fail("authority", "authority registry must be an object")
    exact_keys(
        "authority", registry,
        {
            "schema", "registry_version", "bootstrap_anchors",
            "derivation_rule_ids", "entries",
        },
        "authority registry",
    )
    if (
        registry["schema"] != "tetra.v1.roadmap-authority-registry.v3"
        or registry["registry_version"] != 3
    ):
        fail("authority", "authority registry successor identity mismatch")
    if registry["derivation_rule_ids"] != sorted(
        ["captured-input-v3", "rendered-plan-v3", "terminal-pointer-v3"],
        key=lambda item: item.encode("utf-8"),
    ):
        fail("authority", "authority registry derivation-rule closure mismatch")
    entries = registry.get("entries")
    if not isinstance(entries, list) or not 14 <= len(entries) <= 4096:
        fail("authority", "authority registry entry count is out of bounds")
    require_utf8_byte_sorted_set(
        registry.get("bootstrap_anchors"), "registry.bootstrap_anchors",
        maximum_items=256,
    )
    require_utf8_byte_sorted_set(
        registry.get("derivation_rule_ids"), "registry.derivation_rule_ids",
        maximum_items=256,
    )
    by_path: dict[str, dict[str, object]] = {}
    normalized: list[dict[str, object]] = []
    previous_path: bytes | None = None
    pointer_count = 0
    for index, raw in enumerate(entries):
        row = exact_keys(
            "authority", raw,
            {
                "path", "kind", "authority_class", "schema_id", "producer_id",
                "required_by_ids", "digest_rule", "derivation_rule_ids",
                "excluded_from_manifest_content_rows",
            },
            f"registry.entries[{index}]",
        )
        parts = RepoView._parts(row["path"])
        path = PurePosixPath(*parts).as_posix()
        path_bytes = path.encode("utf-8")
        if previous_path is not None and path_bytes <= previous_path:
            fail("authority", "registry entries must be unique/path-byte sorted")
        previous_path = path_bytes
        if path in by_path:
            fail("authority", f"duplicate authority registry path {path}")
        if row["kind"] not in {"FILE", "TREE"}:
            fail("authority", f"{path}: invalid authority kind")
        if row["digest_rule"] not in {"SHA256_BYTES", "TREE_V2"}:
            fail("authority", f"{path}: invalid digest rule")
        if (row["kind"], row["digest_rule"]) not in {
            ("FILE", "SHA256_BYTES"), ("TREE", "TREE_V2"),
        }:
            fail("authority", f"{path}: kind/digest-rule mismatch")
        for field in ("required_by_ids", "derivation_rule_ids"):
            require_utf8_byte_sorted_set(
                row[field], f"registry.entries[{index}].{field}",
                maximum_items=4096 if field == "required_by_ids" else 256,
            )
        authority_class = row["authority_class"]
        excluded = row["excluded_from_manifest_content_rows"]
        if authority_class == "GENERATION_POINTER":
            pointer_count += 1
            if path != PLAN_POINTER_PATH or excluded is not True or row["kind"] != "FILE":
                fail("authority", "generation pointer policy mismatch")
            if row["derivation_rule_ids"] != ["terminal-pointer-v3"]:
                fail("authority", "generation pointer derivation rule mismatch")
        elif authority_class == "CONTENT_AUTHORITY":
            if excluded is not False:
                fail("authority", f"content authority excluded from manifest: {path}")
            expected_rule = (
                "rendered-plan-v3"
                if path in TRANSACTION_OUTPUT_PATHS[:-1]
                else "captured-input-v3"
            )
            if row["derivation_rule_ids"] != [expected_rule]:
                fail("authority", f"{path}: content derivation rule mismatch")
        else:
            fail("authority", f"{path}: invalid authority class")
        by_path[path] = row
        normalized.append(copy.deepcopy(row))
    if pointer_count != 1 or set(TRANSACTION_OUTPUT_PATHS) - set(by_path):
        fail("authority", "registry lacks the exact transaction output closure")
    return by_path, normalized


def authority_registry_digest(registry: object) -> str:
    normalize_authority_entries(registry)
    return framed_jcs_digest(
        b"tetra-authority-registry-v3\0", registry, "authority registry",
    )


def authority_set_digest(registry: object) -> str:
    _, entries = normalize_authority_entries(registry)
    return framed_jcs_digest(
        b"tetra-authority-set-v2\0", entries, "normalized authority set",
    )


def normalize_inventory_rows(
    value: object, *, require_context_closure: bool = True,
) -> list[dict[str, object]]:
    """Validate StageFileRowV2 semantics and the frozen source/path ordering."""
    minimum = 14 if require_context_closure else 1
    if not isinstance(value, list) or not minimum <= len(value) <= 4096:
        fail("inventory", f"file_rows must contain {minimum}..4096 rows")
    source_values = {"SNAPSHOT": 0, "STAGED": 1}
    result: list[dict[str, object]] = []
    previous: tuple[int, bytes] | None = None
    for index, raw in enumerate(value):
        row = exact_keys(
            "inventory", raw, {"path", "source", "bytes_u64", "sha256"},
            f"file_rows[{index}]",
        )
        parts = RepoView._parts(row["path"])
        path = PurePosixPath(*parts).as_posix()
        source = row["source"]
        if source not in source_values:
            fail("inventory", f"{path}: invalid inventory source")
        path_bytes = path.encode("utf-8")
        order_key = (source_values[source], path_bytes)
        if previous is not None and order_key <= previous:
            fail("inventory", "file_rows must be unique and source/path-byte sorted")
        previous = order_key
        byte_count = parse_semantic_u64(row["bytes_u64"], f"{path}.bytes_u64")
        digest = row["sha256"]
        if not isinstance(digest, str) or not re.fullmatch(r"[0-9a-f]{64}", digest):
            fail("inventory", f"{path}: invalid SHA-256")
        expected_source = "STAGED" if path in TRANSACTION_OUTPUT_PATHS else "SNAPSHOT"
        if source != expected_source:
            fail("inventory", f"{path}: source class must be {expected_source}")
        result.append({
            "path": path,
            "source": source,
            "bytes_u64": str(byte_count),
            "sha256": digest,
        })
    return result


def inventory_digest(rows: object, subset: str) -> str:
    """Replay the frozen source-tagged StageFileRowV2 inventory preimage."""
    if subset not in INVENTORY_DOMAINS:
        fail("internal", f"unknown inventory subset {subset}")
    normalized = normalize_inventory_rows(rows, require_context_closure=False)
    selected = [
        row for row in normalized
        if subset == "VALIDATION"
        or subset == "INPUT" and row["source"] == "SNAPSHOT"
        or subset == "STAGED" and row["source"] == "STAGED"
    ]
    preimage = bytearray(INVENTORY_DOMAINS[subset])
    preimage.extend(struct.pack(">I", len(selected)))
    source_values = {"SNAPSHOT": 0, "STAGED": 1}
    for row in selected:
        path_bytes = row["path"].encode("utf-8")
        body = (
            bytes((source_values[row["source"]],))
            + struct.pack(">I", len(path_bytes))
            + path_bytes
            + struct.pack(">Q", parse_semantic_u64(
                row["bytes_u64"], f"{row['path']}.bytes_u64",
            ))
            + bytes.fromhex(row["sha256"])
        )
        preimage.extend(struct.pack(">I", len(body)))
        preimage.extend(body)
    return hashlib.sha256(preimage).hexdigest()


def validate_registry_root_closure(
    registry: object, inventory_rows: object,
) -> dict[str, dict[str, object]]:
    """Require every copied-root file to have exactly one registry authority owner."""
    by_path, _ = normalize_authority_entries(registry)
    anchors = require_utf8_byte_sorted_set(
        registry["bootstrap_anchors"], "registry.bootstrap_anchors",
        maximum_items=256,
    )
    if not set(anchors) <= set(by_path):
        fail("authority", "bootstrap anchors must be registered authority entries")
    rows = normalize_inventory_rows(inventory_rows)
    paths = [row["path"] for row in rows]
    matches_by_authority: dict[str, list[str]] = {path: [] for path in by_path}
    for path in paths:
        owners: list[str] = []
        for authority_path, entry in by_path.items():
            if entry["kind"] == "FILE" and path == authority_path:
                owners.append(authority_path)
            elif entry["kind"] == "TREE" and path.startswith(authority_path + "/"):
                owners.append(authority_path)
        if len(owners) != 1:
            fail(
                "authority",
                f"validation-root file {path} has {len(owners)} authority owners",
            )
        matches_by_authority[owners[0]].append(path)
    for authority_path, matched in matches_by_authority.items():
        if not matched:
            fail("authority", f"registered authority has no materialized bytes: {authority_path}")
        entry = by_path[authority_path]
        if entry["kind"] == "FILE" and matched != [authority_path]:
            fail("authority", f"file authority closure mismatch: {authority_path}")
    return by_path


def validate_authority_manifest_v3(
    view: "RepoView",
    registry: object,
    registry_digest: str,
    context: dict[str, object],
) -> tuple[dict[str, object], str, str]:
    """Recompute every manifest content row and the P40 generation pointer."""
    raw_pointer = view.read_bytes(PLAN_POINTER_PATH, 16 * 1024 * 1024)
    pointer_value = strict_json_loads(
        raw_pointer, PLAN_POINTER_PATH, category="authority",
    )
    if not isinstance(pointer_value, dict):
        fail("authority", "authority manifest must be an object")
    if raw_pointer != jcs_canonicalize(pointer_value, "authority manifest"):
        fail("authority", "authority manifest bytes are not exact RFC 8785 JCS")
    if pointer_value.get("schema") != "tetra.v1.authority-manifest.v4":
        fail("authority", "authority manifest schema mismatch")
    parse_semantic_u64(
        pointer_value.get("plan_generation_u64"), "manifest.plan_generation_u64",
    )
    if pointer_value.get("captured_git_head") != context.get("captured_git_head"):
        fail("authority", "manifest captured Git HEAD differs from context")
    if pointer_value.get("authority_registry_sha256") != registry_digest:
        fail("authority", "manifest authority-registry digest mismatch")
    if pointer_value.get("renderer_source_inventory_sha256") != context.get(
        "input_inventory_sha256"
    ):
        fail("authority", "manifest renderer input inventory mismatch")

    by_path, _ = normalize_authority_entries(registry)
    expected_entries = [
        entry for entry in by_path.values()
        if entry["authority_class"] == "CONTENT_AUTHORITY"
    ]
    rows = pointer_value.get("content_rows")
    if not isinstance(rows, list) or len(rows) != len(expected_entries):
        fail("authority", "manifest content-row count differs from registry")
    if pointer_value.get("content_row_count") != len(rows):
        fail("authority", "manifest content_row_count mismatch")
    row_by_path: dict[str, dict[str, object]] = {}
    for index, raw in enumerate(rows):
        row = exact_keys(
            "authority", raw,
            {"path", "kind", "schema_id", "bytes_u64", "digest_rule", "sha256"},
            f"manifest.content_rows[{index}]",
        )
        path = PurePosixPath(*RepoView._parts(row["path"])).as_posix()
        if path in row_by_path:
            fail("authority", f"duplicate manifest content row {path}")
        entry = by_path.get(path)
        if entry is None or entry["authority_class"] != "CONTENT_AUTHORITY":
            fail("authority", f"unregistered manifest content row {path}")
        for field in ("kind", "schema_id", "digest_rule"):
            if row[field] != entry[field]:
                fail("authority", f"manifest/registry {field} mismatch: {path}")
        if entry["kind"] == "FILE":
            digest, byte_count = view.hash_file(path)
        else:
            digest, byte_count, _ = view.digest_tree_v2(path)
        if parse_semantic_u64(row["bytes_u64"], f"{path}.bytes_u64") != byte_count:
            fail("authority", f"manifest byte count mismatch: {path}")
        if row["sha256"] != digest:
            fail("authority", f"manifest content digest mismatch: {path}")
        row_by_path[path] = row
    if set(row_by_path) != {
        entry["path"] for entry in expected_entries
    }:
        fail("authority", "manifest content-row set differs from registry")
    computed_merkle = authority_content_merkle(rows)
    if pointer_value.get("content_merkle_root_sha256") != computed_merkle:
        fail("authority", "manifest content Merkle root mismatch")

    plan_files = {
        path: view.read_bytes(path, 1 << 30) for path in PLAN_CONTENT_PATHS
    }
    content_root, plan_authority = compute_plan_projection(plan_files)
    if pointer_value.get("plan_authority_sha256") != plan_authority:
        fail("authority", "manifest plan authority mismatch")
    if context.get("plan_authority_sha256") != plan_authority:
        fail("authority", "context plan authority mismatch")
    pointer_sha256 = raw_sha256(raw_pointer)
    if context.get("expected_authority_pointer_sha256") != pointer_sha256:
        fail("authority", "context expected pointer digest mismatch")
    return pointer_value, content_root, pointer_sha256


def _contains_key(value: object, key: str) -> bool:
    if isinstance(value, dict):
        return key in value or any(_contains_key(item, key) for item in value.values())
    if isinstance(value, list):
        return any(_contains_key(item, key) for item in value)
    return False


def compute_plan_projection(files: dict[str, bytes]) -> tuple[str, str]:
    """Replay the exact fifteen-row projected successor plan authority."""
    if set(files) != set(PLAN_CONTENT_PATHS) or len(files) != 15:
        fail("authority", "successor projection requires the exact 15-path set")
    invalidation_value = strict_json_loads(
        files[PLAN_INVALIDATION_PATH], PLAN_INVALIDATION_PATH,
        category="authority",
    )
    if not isinstance(invalidation_value, dict):
        fail("authority", "invalidation DAG must be a JSON object")
    if "plan_authority_sha256" not in invalidation_value:
        fail("authority", "invalidation DAG lacks plan_authority_sha256")
    stated_plan = invalidation_value["plan_authority_sha256"]
    if not isinstance(stated_plan, str) or not re.fullmatch(r"[0-9a-f]{64}", stated_plan):
        fail("authority", "invalidation DAG plan_authority_sha256 is invalid")
    projected_value = dict(invalidation_value)
    del projected_value["plan_authority_sha256"]
    if _contains_key(projected_value, "plan_authority_sha256"):
        fail("authority", "nested plan_authority_sha256 is forbidden")
    projected_invalidation = jcs_canonicalize(
        projected_value, "projected invalidation DAG",
    )

    rows: list[bytes] = []
    for path in PLAN_CONTENT_PATHS:
        path_bytes = path.encode("utf-8")
        content = (
            projected_invalidation
            if path == PLAN_INVALIDATION_PATH else files[path]
        )
        rows.append(
            struct.pack(">I", len(path_bytes))
            + path_bytes
            + struct.pack(">Q", len(content))
            + hashlib.sha256(content).digest()
        )
    content_root = hashlib.sha256(
        b"tetra-roadmap-plan-content-root-v3\0"
        + struct.pack(">H", len(rows))
        + b"".join(rows)
    ).digest()
    plan = hashlib.sha256(
        b"tetra-roadmap-plan-authority-v4\0" + content_root
    ).hexdigest()
    if stated_plan != plan:
        fail("authority", "invalidation DAG P40 plan authority mismatch")
    return content_root.hex(), plan


def _rfc6962_root(leaves: list[bytes], empty_root: bytes) -> bytes:
    if not leaves:
        return empty_root
    if len(leaves) == 1:
        return leaves[0]
    split = 1 << ((len(leaves) - 1).bit_length() - 1)
    return hashlib.sha256(
        b"\x01"
        + _rfc6962_root(leaves[:split], empty_root)
        + _rfc6962_root(leaves[split:], empty_root)
    ).digest()


def authority_content_merkle(rows: object) -> str:
    """Replay the adjudicated AuthorityManifestV4 content-row Merkle root."""
    if not isinstance(rows, list) or len(rows) > 4096:
        fail("authority", "authority content rows must be a bounded array")
    leaves: list[bytes] = []
    previous_path: bytes | None = None
    for index, item in enumerate(rows):
        row = exact_keys(
            "authority", item,
            {"path", "kind", "schema_id", "bytes_u64", "digest_rule", "sha256"},
            f"content_rows[{index}]",
        )
        path = RepoView._parts(row["path"])
        path_text = PurePosixPath(*path).as_posix()
        path_bytes = path_text.encode("utf-8")
        if previous_path is not None and path_bytes <= previous_path:
            fail("authority", "authority content rows are not path-byte sorted/unique")
        previous_path = path_bytes
        kind_values = {"FILE": 0, "TREE": 1}
        digest_values = {"SHA256_BYTES": 0, "TREE_V2": 1}
        if row["kind"] not in kind_values:
            fail("authority", f"content row {path_text}: invalid kind")
        if row["digest_rule"] not in digest_values:
            fail("authority", f"content row {path_text}: invalid digest rule")
        if (
            (row["kind"] == "FILE" and row["digest_rule"] != "SHA256_BYTES")
            or (row["kind"] == "TREE" and row["digest_rule"] != "TREE_V2")
        ):
            fail("authority", f"content row {path_text}: kind/digest mismatch")
        schema_id = nonempty_string(
            "authority", row["schema_id"], f"content row {path_text}.schema_id",
        )
        schema_bytes = schema_id.encode("utf-8")
        if len(schema_bytes) > 256:
            fail("authority", f"content row {path_text}: schema ID too long")
        byte_count = parse_semantic_u64(
            row["bytes_u64"], f"content row {path_text}.bytes_u64",
        )
        digest = row["sha256"]
        if not isinstance(digest, str) or not re.fullmatch(r"[0-9a-f]{64}", digest):
            fail("authority", f"content row {path_text}: invalid digest")
        framed = (
            struct.pack(">I", len(path_bytes))
            + path_bytes
            + bytes((kind_values[row["kind"]],))
            + struct.pack(">I", len(schema_bytes))
            + schema_bytes
            + struct.pack(">Q", byte_count)
            + bytes((digest_values[row["digest_rule"]],))
            + bytes.fromhex(digest)
        )
        leaves.append(hashlib.sha256(
            b"\x00tetra-authority-content-row-v2\0" + framed
        ).digest())
    empty = hashlib.sha256(b"\x00tetra-authority-content-empty-v2\0").digest()
    return _rfc6962_root(leaves, empty).hex()


def invalidation_error(code: str, detail: str) -> NoReturn:
    fail("invalidation", f"{code}: {detail}")


def _is_lowerhex_sha256(value: object, *, nonzero: bool = False) -> bool:
    return (
        isinstance(value, str)
        and re.fullmatch(r"[0-9a-f]{64}", value) is not None
        and (not nonzero or value != "0" * 64)
    )


def static_plan_generation_preimage(
    value: object, expected_input_inventory_sha256: object,
) -> bytes:
    """Encode the P54 tag-2 authoring generation after exact INPUT binding."""
    if isinstance(value, dict) and is_int(value.get("tag")):
        if value.get("tag") in {0, 1}:
            invalidation_error(
                "INVALIDATION_RUNTIME_TAG_IN_STATIC_PLAN",
                "runtime generation tag appears in a static graph",
            )
    expected_fields = {"tag", "renderer_input_inventory_sha256"}
    if (
        not isinstance(value, dict)
        or set(value) != expected_fields
        or not is_int(value.get("tag"))
        or value.get("tag") != 2
    ):
        invalidation_error(
            "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
            "static generation must be the exact tag-2 object",
        )
    digest = value["renderer_input_inventory_sha256"]
    if not _is_lowerhex_sha256(digest, nonzero=True):
        invalidation_error(
            "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
            "static generation INPUT digest is not nonzero lowerhex64",
        )
    if not _is_lowerhex_sha256(
        expected_input_inventory_sha256, nonzero=True,
    ):
        invalidation_error(
            "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
            "recomputed INPUT digest is not nonzero lowerhex64",
        )
    if digest != expected_input_inventory_sha256:
        invalidation_error(
            "INVALIDATION_STATIC_INVENTORY_MISMATCH",
            "static generation does not equal the recomputed INPUT digest",
        )
    return b"\x02" + bytes.fromhex(digest)


def runtime_generation_preimage(value: object) -> bytes:
    """Encode the unchanged tag-0/tag-1 runtime ABI and reject static tag 2."""
    if isinstance(value, dict) and value.get("tag") == 2:
        invalidation_error(
            "INVALIDATION_STATIC_TAG_IN_RUNTIME_RECEIPT",
            "static generation tag appears in a runtime receipt",
        )
    if not isinstance(value, dict) or not is_int(value.get("tag")):
        invalidation_error(
            "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
            "runtime generation tag is invalid",
        )
    if value["tag"] == 0:
        if set(value) != {"tag", "integration_generation_u64"}:
            invalidation_error(
                "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
                "tag-0 runtime generation has wrong fields",
            )
        generation = parse_semantic_u64(
            value["integration_generation_u64"],
            "runtime generation.integration_generation_u64",
        )
        return b"\x00" + struct.pack(">Q", generation)
    if value["tag"] == 1:
        if set(value) != {"tag", "receipt_id", "receipt_sha256"}:
            invalidation_error(
                "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
                "tag-1 runtime generation has wrong fields",
            )
        receipt_id = value["receipt_id"]
        if (
            not isinstance(receipt_id, str)
            or not 1 <= len(receipt_id) <= 256
            or any(not 0x20 <= ord(character) <= 0x7E for character in receipt_id)
        ):
            invalidation_error(
                "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
                "tag-1 receipt ID is not bounded printable ASCII",
            )
        digest = value["receipt_sha256"]
        if not _is_lowerhex_sha256(digest):
            invalidation_error(
                "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
                "tag-1 receipt digest is not lowerhex64",
            )
        encoded_id = receipt_id.encode("ascii")
        return (
            b"\x01" + struct.pack(">H", len(encoded_id)) + encoded_id
            + bytes.fromhex(digest)
        )
    invalidation_error(
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
        "runtime generation tag is outside the closed tag-0/tag-1 ABI",
    )


def cross_bind_static_input_inventory(
    recomputed: object,
    context_digest: object,
    stage_copy_digest: object,
    pointer_digest: object,
) -> str:
    """Require all P54 INPUT authorities to name one immutable snapshot."""
    values = (recomputed, context_digest, stage_copy_digest, pointer_digest)
    if any(not _is_lowerhex_sha256(item, nonzero=True) for item in values):
        invalidation_error(
            "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
            "INPUT cross-binding contains an invalid digest",
        )
    if len(set(values)) != 1:
        invalidation_error(
            "INVALIDATION_STATIC_INVENTORY_MISMATCH",
            "context, stage-copy, pointer and recomputed INPUT differ",
        )
    return recomputed


def _reject_static_declaration_fields(value: object, label: str) -> None:
    stack: list[tuple[object, str]] = [(value, label)]
    while stack:
        current, current_label = stack.pop()
        if isinstance(current, dict):
            for key, item in current.items():
                if (
                    key in STATIC_DECLARATION_FORBIDDEN_FIELDS
                    or key.endswith("_receipt_sha256")
                ):
                    invalidation_error(
                        "INVALIDATION_DECLARATION_FIELD_FORBIDDEN",
                        f"{current_label}.{key} is runtime/control material",
                    )
                stack.append((item, f"{current_label}.{key}"))
        elif isinstance(current, list):
            stack.extend(
                (item, f"{current_label}[{index}]")
                for index, item in enumerate(current)
            )


def static_declaration_preimage(
    node_kind: object,
    source_output_index: object,
    row_kind: object,
    row_id: object,
    row: object,
) -> bytes:
    """Build the exact P54 producer-row digest preimage."""
    if not is_int(node_kind) or node_kind not in STATIC_DECLARATION_NODE_KINDS:
        invalidation_error(
            "INVALIDATION_DECLARATION_KIND_MISMATCH", "invalid node kind",
        )
    if (
        not is_int(source_output_index)
        or source_output_index not in STATIC_DECLARATION_SOURCE_KINDS
        or not isinstance(row_kind, str)
        or row_kind not in STATIC_DECLARATION_SOURCE_KINDS[source_output_index]
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "source output and row kind are not a closed pair",
        )
    if row_kind not in STATIC_DECLARATION_NODE_KINDS[node_kind]:
        invalidation_error(
            "INVALIDATION_DECLARATION_KIND_MISMATCH",
            "node kind cannot consume the referenced producer-row kind",
        )
    if (
        not isinstance(row_id, str)
        or re.fullmatch(r"[A-Za-z0-9.][A-Za-z0-9._:/-]{0,255}", row_id) is None
        or unicodedata.normalize("NFC", row_id) != row_id
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "producer row ID is not a canonical BoundedID",
        )
    _reject_static_declaration_fields(row, "declaration_row")
    kind_bytes = row_kind.encode("ascii")
    row_id_bytes = row_id.encode("utf-8")
    row_jcs = jcs_canonicalize(row, "static declaration row")
    if len(row_jcs) > 16 * 1024 * 1024:
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "producer row exceeds the frozen JCS byte limit",
        )
    return (
        STATIC_DECLARATION_ROW_DOMAIN
        + bytes((node_kind, source_output_index))
        + struct.pack(">I", len(kind_bytes)) + kind_bytes
        + struct.pack(">I", len(row_id_bytes)) + row_id_bytes
        + struct.pack(">I", len(row_jcs)) + row_jcs
    )


def static_declaration_digest(
    node_kind: object,
    source_output_index: object,
    row_kind: object,
    row_id: object,
    row: object,
) -> str:
    return hashlib.sha256(static_declaration_preimage(
        node_kind, source_output_index, row_kind, row_id, row,
    )).hexdigest()


def output_content_declaration_row_id(
    task_id: object, locator: object,
) -> str:
    """Independently derive the bounded ID of one output-content row."""
    if (
        not isinstance(task_id, str)
        or re.fullmatch(r"(?:V1-[0-9]{3}[A-Z]?|WK-EXE-0[1-6])", task_id) is None
        or not isinstance(locator, str)
        or not locator
        or len(locator.encode("utf-8")) > 4096
        or unicodedata.normalize("NFC", locator) != locator
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "output-content identity inputs are not canonical and bounded",
        )
    task_bytes = task_id.encode("utf-8")
    locator_bytes = locator.encode("utf-8")
    digest = hashlib.sha256(
        b"tetra-output-content-declaration-id-v1\0"
        + struct.pack(">I", len(task_bytes))
        + task_bytes
        + struct.pack(">I", len(locator_bytes))
        + locator_bytes
    ).hexdigest()
    return f"{task_id}:{digest}"


def _declaration_rows(
    sources: object, source_output_index: int, row_kind: str,
) -> list[tuple[object, object]]:
    if not isinstance(sources, dict) or set(sources) != set(
        STATIC_DECLARATION_SOURCE_KINDS
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "producer authority set is incomplete or contains aliases",
        )
    source = sources[source_output_index]
    if not isinstance(source, dict):
        invalidation_error(
            "INVALIDATION_DECLARATION_ROW_MISSING",
            "producer authority is not an object",
        )
    collection: object
    identity_field: str
    if source_output_index == 1:
        collection, identity_field = source.get("entries"), "path"
    elif source_output_index == 2:
        collection = source.get("rows")
        if not isinstance(collection, list):
            collection = None
        else:
            return [
                (
                    output_content_declaration_row_id(
                        row.get("task_id"), row.get("locator"),
                    ),
                    row,
                )
                for row in collection
                if isinstance(row, dict)
            ]
        identity_field = "locator"
    elif source_output_index == 3:
        collection = source.get("proof_contracts")
        identity_field = "task_id"
    elif source_output_index == 6:
        collection, identity_field = source.get("capabilities"), "capability_id"
    elif source_output_index == 7:
        collection = [
            *source.get("bootstrap_tasks", []), *source.get("tasks", []),
        ]
        identity_field = "id"
    elif source_output_index == 9:
        collection = [
            *source.get("bootstrap_tasks", []), *source.get("tasks", []),
        ]
        identity_field = "task_id"
    elif source_output_index == 10:
        collection = [
            *source.get("bootstrap_contracts", []), *source.get("contracts", []),
        ]
        identity_field = "task_id"
    elif row_kind == "OLD_TASK_COVERAGE":
        collection, identity_field = source.get("mappings"), "old_id"
    elif row_kind == "NEW_TASK_COVERAGE":
        values = source.get("new_task_coverage")
        if not isinstance(values, dict):
            collection = None
        else:
            return [
                (row_id, {"new_task_id": row_id, "old_task_ids": old_ids})
                for row_id, old_ids in values.items()
            ]
        identity_field = "new_task_id"
    else:
        values = source.get("cross_phase_references")
        if not isinstance(values, dict):
            collection = None
        else:
            rows = []
            for row_id, value in values.items():
                if (
                    not isinstance(value, dict)
                    or set(value) != {"new_task_ids", "external"}
                ):
                    rows.append((row_id, value))
                    continue
                rows.append((row_id, {
                    "reference_id": row_id,
                    "new_task_ids": value.get("new_task_ids"),
                    "external": value.get("external"),
                }))
            return rows
        identity_field = "reference_id"
    if not isinstance(collection, list):
        return []
    return [
        (row.get(identity_field), row)
        for row in collection if isinstance(row, dict)
    ]


def resolve_static_declaration_row(
    declaration_ref: object,
    node_kind: object,
    sources: object,
) -> tuple[dict[str, object], object]:
    expected = {"source_output_index", "row_kind", "row_id"}
    if not isinstance(declaration_ref, dict) or set(declaration_ref) != expected:
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "declaration_ref must contain exactly three frozen fields",
        )
    output_index = declaration_ref["source_output_index"]
    row_kind = declaration_ref["row_kind"]
    row_id = declaration_ref["row_id"]
    static_declaration_preimage(
        node_kind, output_index, row_kind, row_id, {},
    )
    matches = [
        row for identity, row in _declaration_rows(
            sources, output_index, row_kind,
        ) if identity == row_id
    ]
    if not matches:
        invalidation_error(
            "INVALIDATION_DECLARATION_ROW_MISSING",
            f"no producer row matches {output_index}:{row_kind}:{row_id}",
        )
    if len(matches) != 1:
        invalidation_error(
            "INVALIDATION_DECLARATION_ROW_DUPLICATE",
            f"multiple producer rows match {output_index}:{row_kind}:{row_id}",
        )
    row = matches[0]
    if row_kind == "CROSS_PHASE_REFERENCE" and (
        not isinstance(row, dict)
        or set(row) != {"reference_id", "new_task_ids", "external"}
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_REF_INVALID",
            "cross-phase wrapper does not have the exact frozen fields",
        )
    if output_index == 9 and (
        not isinstance(row, dict) or row.get("id") != f"IO-{row_id}"
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_KIND_MISMATCH",
            "task-I/O row identity is not closed over its task ID",
        )
    if output_index == 10 and (
        not isinstance(row, dict) or row.get("id") != f"EV-{row_id}"
    ):
        invalidation_error(
            "INVALIDATION_DECLARATION_KIND_MISMATCH",
            "evidence row identity is not closed over its task ID",
        )
    if node_kind in {6, 8}:
        expected_class = (
            "CONTENT_AUTHORITY" if node_kind == 6 else "GENERATION_POINTER"
        )
        if not isinstance(row, dict) or row.get("authority_class") != expected_class:
            invalidation_error(
                "INVALIDATION_DECLARATION_KIND_MISMATCH",
                "authority node kind does not match authority_class",
            )
    return declaration_ref, row


def validate_invalidation_graph_structure(
    value: object,
    expected_input_inventory_sha256: object,
    declaration_sources: object,
) -> dict[str, int]:
    """Replay P39 D07 ordering, DAG and RFC 6962 adjacency authority."""
    category = "invalidation"
    expected_fields = {
        "schema", "plan_authority_sha256", "task_io_sha256",
        "output_content_registry_sha256", "proof_registry_sha256",
        "proof_case_manifest_sha256", "nodes",
        "direct_edges", "topological_order",
        "adjacency_merkle_root_sha256", "limits",
    }
    graph = exact_keys(category, value, expected_fields, "invalidation graph")
    if graph["schema"] != "tetra.v1.invalidation-graph.v3":
        invalidation_error(
            "INVALIDATION_GRAPH_SCHEMA_VERSION",
            "static invalidation graph must use the V3 schema ID",
        )
    for field in (
        "plan_authority_sha256", "task_io_sha256", "proof_registry_sha256",
        "proof_case_manifest_sha256", "output_content_registry_sha256",
        "adjacency_merkle_root_sha256",
    ):
        if not isinstance(graph[field], str) or not re.fullmatch(
            r"[0-9a-f]{64}", graph[field],
        ):
            fail(category, f"invalid {field}")
    expected_limits = {
        "max_nodes": 16384,
        "max_direct_edges": 65536,
        "max_out_degree": 512,
        "max_direct_inputs_per_task": 4096,
        "max_node_key_bytes": 256,
        "max_receipt_id_bytes": 256,
        "max_serialized_graph_bytes": 16777216,
        "max_traversal_node_visits": 16384,
        "max_traversal_edge_visits": 65536,
        "max_staleness_record_bytes": 16777216,
    }
    if graph["limits"] != expected_limits:
        fail(category, "invalidation graph limit profile mismatch")
    nodes = graph["nodes"]
    edges = graph["direct_edges"]
    if not isinstance(nodes, list) or not 1 <= len(nodes) <= 16384:
        fail(category, "invalid node count")
    if not isinstance(edges, list) or len(edges) > 65536:
        fail(category, "invalid direct-edge count")

    def framed_key(raw: object) -> bytes:
        key = nonempty_string(category, raw, "invalidation node key")
        encoded = key.encode("utf-8")
        if len(encoded) > 256:
            fail(category, "invalidation node key exceeds 256 bytes")
        return struct.pack(">I", len(encoded)) + encoded

    node_by_key: dict[str, dict[str, object]] = {}
    ordered_node_keys: list[str] = []
    previous_framed: bytes | None = None
    for index, item in enumerate(nodes):
        row = exact_keys(
            category, item,
            {
                "node_key", "node_kind", "generation_ref",
                "declaration_ref", "content_sha256",
            },
            f"nodes[{index}]",
        )
        key = nonempty_string(category, row["node_key"], f"nodes[{index}].node_key")
        current_framed = framed_key(key)
        if previous_framed is not None and current_framed <= previous_framed:
            fail(category, "invalidation nodes are not framed-key sorted/unique")
        previous_framed = current_framed
        if key in node_by_key:
            fail(category, f"duplicate invalidation node {key}")
        if not is_int(row["node_kind"]) or row["node_kind"] > 10:
            fail(category, f"{key}: invalid node kind")
        static_plan_generation_preimage(
            row["generation_ref"], expected_input_inventory_sha256,
        )
        declaration_ref, declaration_row = resolve_static_declaration_row(
            row["declaration_ref"], row["node_kind"], declaration_sources,
        )
        if not _is_lowerhex_sha256(row["content_sha256"], nonzero=True):
            fail(category, f"{key}: invalid content digest")
        expected_content_digest = static_declaration_digest(
            row["node_kind"],
            declaration_ref["source_output_index"],
            declaration_ref["row_kind"],
            declaration_ref["row_id"],
            declaration_row,
        )
        if row["content_sha256"] != expected_content_digest:
            invalidation_error(
                "INVALIDATION_DECLARATION_DIGEST_MISMATCH",
                f"{key}: content digest is not the referenced producer row",
            )
        node_by_key[key] = row
        ordered_node_keys.append(key)

    outgoing: dict[str, list[tuple[int, str]]] = {
        key: [] for key in ordered_node_keys
    }
    edge_tuples: list[tuple[str, int, str]] = []
    previous_edge_key: tuple[bytes, int, bytes] | None = None
    for index, item in enumerate(edges):
        row = exact_keys(
            category, item, {"source_key", "edge_kind", "target_key"},
            f"direct_edges[{index}]",
        )
        source = nonempty_string(
            category, row["source_key"], f"direct_edges[{index}].source_key",
        )
        target = nonempty_string(
            category, row["target_key"], f"direct_edges[{index}].target_key",
        )
        kind = row["edge_kind"]
        if source not in node_by_key or target not in node_by_key:
            fail(category, "invalidation edge endpoint is absent")
        if not is_int(kind) or kind > 11:
            fail(category, "invalidation edge kind out of range")
        edge_key = (framed_key(source), kind, framed_key(target))
        if previous_edge_key is not None and edge_key <= previous_edge_key:
            fail(category, "invalidation edges are not sorted/unique")
        previous_edge_key = edge_key
        edge_tuples.append((source, kind, target))
        outgoing[source].append((kind, target))
        if len(outgoing[source]) > 512:
            fail(category, f"{source}: invalidation out-degree exceeds 512")

    source_graph = declaration_sources[7]
    unified_rows = [
        *source_graph.get("bootstrap_tasks", []), *source_graph.get("tasks", []),
    ]
    unified_ids = [row.get("id") for row in unified_rows]
    if (
        len(unified_ids) != 146 or len(set(unified_ids)) != 146
        or any(not isinstance(task_id, str) for task_id in unified_ids)
    ):
        invalidation_error(
            "INVALIDATION_UNIFIED_TASK_SET_MISMATCH",
            "task source does not contain exactly 146 unified identities",
        )
    proof_nodes = {
        row["declaration_ref"]["row_id"]: key
        for key, row in node_by_key.items()
        if row["declaration_ref"]["source_output_index"] == 3
        and row["declaration_ref"]["row_kind"] == "PROOF_CONTRACT"
    }
    task_nodes = {
        row["declaration_ref"]["row_id"]: key
        for key, row in node_by_key.items()
        if row["declaration_ref"]["source_output_index"] == 7
        and row["declaration_ref"]["row_kind"] == "TASK"
    }
    if (
        set(proof_nodes) != set(unified_ids) or set(task_nodes) != set(unified_ids)
        or any(proof_nodes[item] != f"P:{item}" for item in unified_ids)
        or any(task_nodes[item] != f"T:{item}" for item in unified_ids)
    ):
        invalidation_error(
            "INVALIDATION_PROOF_TASK_NODE_CLOSURE_MISMATCH",
            "proof/task node set is not the exact 146-row unified closure",
        )
    expected_proof_edges = {
        (f"P:{task_id}", 0, f"T:{task_id}") for task_id in unified_ids
    }
    actual_proof_edges = {edge for edge in edge_tuples if edge[1] == 0}
    if actual_proof_edges != expected_proof_edges:
        invalidation_error(
            "INVALIDATION_PROOF_TASK_EDGE_MISMATCH",
            "proof-to-task edge set is incomplete or contains aliases",
        )
    output_content_rows = declaration_sources[2].get("rows", [])
    expected_content_nodes = {
        output_content_declaration_row_id(
            row.get("task_id"), row.get("locator"),
        ): (
            "O:" + hashlib.sha256(
                output_content_declaration_row_id(
                    row.get("task_id"), row.get("locator"),
                ).encode("utf-8")
            ).hexdigest()[:32]
        )
        for row in output_content_rows
    }
    observed_content_nodes = {
        row["declaration_ref"]["row_id"]: key
        for key, row in node_by_key.items()
        if row["declaration_ref"]["source_output_index"] == 2
        and row["declaration_ref"]["row_kind"] == "OUTPUT_CONTENT"
    }
    if observed_content_nodes != expected_content_nodes:
        invalidation_error(
            "INVALIDATION_OUTPUT_CONTENT_NODE_CLOSURE_MISMATCH",
            "output-content invalidation node set is not exact",
        )
    expected_content_edges = {
        (node_key, 3, f"P:{row_id.split(':', 1)[0]}")
        for row_id, node_key in expected_content_nodes.items()
    }
    actual_content_edges = {edge for edge in edge_tuples if edge[1] == 3}
    if actual_content_edges != expected_content_edges:
        invalidation_error(
            "INVALIDATION_OUTPUT_CONTENT_EDGE_CLOSURE_MISMATCH",
            "output-content-to-proof invalidation edge set is not exact",
        )
    expected_task_edges = {
        (f"T:{predecessor}", 1, f"T:{row['id']}")
        for row in unified_rows
        for predecessor in row["unified_hard_predecessors"]
    }
    actual_task_edges = {edge for edge in edge_tuples if edge[1] == 1}
    if actual_task_edges != expected_task_edges or len(actual_task_edges) != 312:
        invalidation_error(
            "INVALIDATION_UNIFIED_TASK_EDGE_MISMATCH",
            "unified hard-edge closure must contain exactly 312 edges",
        )

    leaves: list[bytes] = []
    for key in ordered_node_keys:
        key_bytes = key.encode("utf-8")
        outgoing_rows = outgoing[key]
        if outgoing_rows != sorted(
            outgoing_rows, key=lambda item: (item[0], framed_key(item[1])),
        ):
            fail(category, f"{key}: outgoing adjacency is not sorted")
        leaf = struct.pack(">I", len(key_bytes)) + key_bytes
        leaf += struct.pack(">I", len(outgoing_rows))
        for kind, target in outgoing_rows:
            target_bytes = target.encode("utf-8")
            leaf += (
                bytes((kind,))
                + struct.pack(">I", len(target_bytes))
                + target_bytes
            )
        leaves.append(hashlib.sha256(b"\x00" + leaf).digest())
    computed_root = _rfc6962_root(
        leaves, hashlib.sha256(b"\x00").digest(),
    ).hex()
    if computed_root != graph["adjacency_merkle_root_sha256"]:
        fail(category, "invalidation adjacency Merkle root mismatch")

    indegree = {key: 0 for key in ordered_node_keys}
    for _, _, target in edge_tuples:
        indegree[target] += 1
    ready = sorted(
        (key for key, degree in indegree.items() if degree == 0), key=framed_key,
    )
    topological: list[str] = []
    while ready:
        current = ready.pop(0)
        topological.append(current)
        for _, target in outgoing[current]:
            indegree[target] -= 1
            if indegree[target] == 0:
                ready.append(target)
                ready.sort(key=framed_key)
    if len(topological) != len(nodes):
        fail(category, "invalidation graph contains a cycle")
    if graph["topological_order"] != topological:
        fail(category, "invalidation stable topological order mismatch")
    return {
        "nodes": len(nodes),
        "edges": len(edges),
        "cycles": 0,
        "adjacency_merkle_roots": 1,
    }


def validate_semantic_u64_fields(value: object, label: str) -> int:
    """Require every `*_u64` member to use the P41 decimal-string ABI."""
    checked = 0
    if isinstance(value, dict):
        for key, item in value.items():
            if key.endswith("_u64"):
                parse_semantic_u64(item, f"{label}.{key}")
                checked += 1
            checked += validate_semantic_u64_fields(item, f"{label}.{key}")
    elif isinstance(value, list):
        for index, item in enumerate(value):
            checked += validate_semantic_u64_fields(item, f"{label}[{index}]")
    return checked


def validate_authored_task_detail(
    value: object, task_id: str,
) -> dict[str, object]:
    row = exact_keys(
        "graph", value, AUTHORED_TASK_DETAIL_FIELDS,
        f"{task_id}.authored_task_detail",
    )
    for field in (
        "files", "implement", "focused", "integration", "residual_nonclaims",
        "invalidates",
    ):
        items = row[field]
        if (
            not isinstance(items, list)
            or any(not isinstance(item, str) or not item for item in items)
            or len(items) != len(set(items))
        ):
            fail("graph", f"{task_id}.authored_task_detail.{field} is invalid")
    for field in ("artifact", "done", "forbidden"):
        nonempty_string(
            "graph", row[field], f"{task_id}.authored_task_detail.{field}",
        )
    if not row["files"] or not row["implement"] or not row["focused"]:
        fail("graph", f"{task_id}: authored semantic closure is incomplete")
    return row


def validate_unified_graph_contract(value: object) -> dict[str, int]:
    """Validate P43's product, bootstrap, boundary and unified DAG counts."""
    category = "graph"
    if not isinstance(value, dict):
        fail(category, "unified graph must be an object")
    exact_keys(category, value, UNIFIED_GRAPH_TOP_FIELDS, "unified graph")
    expected_counts = {
        "task_count": 140,
        "product_task_count": 140,
        "product_hard_edge_count": 306,
        "bootstrap_task_count": 6,
        "bootstrap_hard_edge_count": 5,
        "boundary_hard_edge_count": 1,
        "unified_node_count": 146,
        "unified_hard_edge_count": 312,
        "conditional_edge_count": 3,
    }
    if value.get("schema") != "tetra.v1.roadmap.task-graph.v2":
        fail(category, "unified graph schema mismatch")
    for field, expected in expected_counts.items():
        if value.get(field) != expected or isinstance(value.get(field), bool):
            fail(category, f"{field} must equal {expected}")
    products = value.get("tasks")
    bootstrap = value.get("bootstrap_tasks")
    if not isinstance(products, list) or len(products) != 140:
        fail(category, "product task set must contain exactly 140 rows")
    if not isinstance(bootstrap, list) or len(bootstrap) != 6:
        fail(category, "bootstrap task set must contain exactly six rows")

    product_by_id: dict[str, dict[str, object]] = {}
    for index, item in enumerate(products):
        item = exact_keys(
            category, item, UNIFIED_PRODUCT_TASK_FIELDS,
            f"unified product task {index}",
        )
        task_id = item.get("id")
        if not isinstance(task_id, str) or not re.fullmatch(
            r"V1-[0-9]{3}[A-Z]?", task_id,
        ):
            fail(category, f"invalid product task ID {task_id!r}")
        if task_id in product_by_id:
            fail(category, f"duplicate product task ID {task_id}")
        validate_authored_task_detail(
            item["authored_task_detail"], task_id,
        )
        product_by_id[task_id] = item

    bootstrap_ids = [f"WK-EXE-{index:02d}" for index in range(1, 7)]
    bootstrap_by_id: dict[str, dict[str, object]] = {}
    for index, item in enumerate(bootstrap):
        item = exact_keys(
            category, item, UNIFIED_BOOTSTRAP_TASK_FIELDS,
            f"unified bootstrap task {index}",
        )
        task_id = item.get("id")
        if task_id != bootstrap_ids[index]:
            fail(category, "bootstrap tasks must be ordered WK-EXE-01 through 06")
        validate_authored_task_detail(
            item["authored_task_detail"], task_id,
        )
        bootstrap_by_id[task_id] = item

    boundary = value.get("bootstrap_boundary")
    if boundary != {
        "from": "WK-EXE-06",
        "to": "V1-000A",
        "kind": "BOOTSTRAP_TRUST_READY",
        "required_receipt": "BootstrapTrustBundleV1",
    }:
        fail(category, "bootstrap boundary mismatch")

    def row_predecessors(
        row: dict[str, object], field: str, task_id: str,
    ) -> list[str]:
        result = row.get(field)
        if (
            not isinstance(result, list)
            or any(not isinstance(item, str) for item in result)
            or len(result) != len(set(result))
            or task_id in result
        ):
            fail(category, f"{task_id}: invalid {field}")
        return result

    product_edges = 0
    bootstrap_edges = 0
    unified_edges = 0
    unified_rows = {**bootstrap_by_id, **product_by_id}
    unified_predecessors: dict[str, list[str]] = {}
    for task_id, row in product_by_id.items():
        local = row_predecessors(row, "hard_predecessors", task_id)
        if not set(local) <= set(product_by_id):
            fail(category, f"{task_id}: product predecessor outside product graph")
        product_edges += len(local)
        unified = row_predecessors(row, "unified_hard_predecessors", task_id)
        expected_unified = ["WK-EXE-06"] if task_id == "V1-000A" else local
        if unified != expected_unified:
            fail(category, f"{task_id}: unified predecessor projection mismatch")
        unified_edges += len(unified)
        unified_predecessors[task_id] = unified
    for task_id, row in bootstrap_by_id.items():
        local = row_predecessors(row, "hard_predecessors", task_id)
        if not set(local) <= set(bootstrap_by_id):
            fail(category, f"{task_id}: bootstrap predecessor outside bootstrap graph")
        bootstrap_edges += len(local)
        unified = row_predecessors(row, "unified_hard_predecessors", task_id)
        if unified != local:
            fail(category, f"{task_id}: bootstrap unified predecessor mismatch")
        unified_edges += len(unified)
        unified_predecessors[task_id] = unified

    if product_edges != 306 or bootstrap_edges != 5 or unified_edges != 312:
        fail(
            category,
            "computed topology counts mismatch "
            f"product={product_edges} bootstrap={bootstrap_edges} unified={unified_edges}",
        )

    for task_id, row in unified_rows.items():
        barrier = row.get("barrier")
        unified_barrier = row.get("unified_barrier")
        if not is_int(barrier) or not is_int(unified_barrier):
            fail(category, f"{task_id}: invalid local/unified barrier")
        for parent in unified_predecessors[task_id]:
            parent_barrier = unified_rows[parent].get("unified_barrier")
            if not is_int(parent_barrier) or parent_barrier >= unified_barrier:
                fail(category, f"unified forward barrier contradiction: {parent}->{task_id}")

    indegree = {
        task_id: len(predecessors)
        for task_id, predecessors in unified_predecessors.items()
    }
    successors: dict[str, list[str]] = defaultdict(list)
    for task_id, predecessors in unified_predecessors.items():
        for parent in predecessors:
            if parent not in unified_rows:
                fail(category, f"{task_id}: missing unified predecessor {parent}")
            successors[parent].append(task_id)
    ready = sorted(task_id for task_id, degree in indegree.items() if degree == 0)
    visited = 0
    while ready:
        current = ready.pop(0)
        visited += 1
        for child in sorted(successors[current]):
            indegree[child] -= 1
            if indegree[child] == 0:
                ready.append(child)
                ready.sort()
    if visited != 146:
        fail(category, "unified graph contains a cycle")

    conditional = value.get("conditional_edges")
    if not isinstance(conditional, list) or len(conditional) != 3:
        fail(category, "conditional edge count mismatch")
    conditional_set: set[tuple[str, str, str]] = set()
    for index, item in enumerate(conditional):
        row = exact_keys(
            category, item, {"from", "outcome", "to"},
            f"conditional_edges[{index}]",
        )
        edge = (row["from"], row["outcome"], row["to"])
        if any(not isinstance(field, str) for field in edge):
            fail(category, "conditional edge fields must be strings")
        if edge[0] not in product_by_id or edge[2] not in product_by_id:
            fail(category, "conditional edge endpoint outside product graph")
        conditional_set.add(edge)
    if len(conditional_set) != 3 or conditional_set != EXPECTED_CONDITIONAL_EDGES:
        fail(category, "conditional edge set mismatch")
    return {
        "product_nodes": 140,
        "product_edges": 306,
        "bootstrap_nodes": 6,
        "bootstrap_edges": 5,
        "boundary_edges": 1,
        "unified_nodes": 146,
        "unified_edges": 312,
        "conditional_edges": 3,
        "cycles": 0,
        "forward_contradictions": 0,
    }


def descriptor_mount_id(descriptor: int) -> int:
    """Resolve the Linux mount identity of one retained authority FD."""
    try:
        raw = Path(f"/proc/self/fdinfo/{descriptor}").read_text(
            encoding="ascii", errors="strict",
        )
    except (OSError, UnicodeError) as error:
        fail("staged-root", f"cannot resolve root mount identity: {error}")
    rows = [
        line.split(":", 1)[1].strip()
        for line in raw.splitlines()
        if line.startswith("mnt_id:")
    ]
    if len(rows) != 1 or not rows[0].isdigit():
        fail("staged-root", "root mount identity is not singular")
    value = int(rows[0], 10)
    if value < 1 or value > (1 << 64) - 1:
        fail("staged-root", "root mount identity is outside u64")
    return value


def retained_root_lock_identity(descriptor: int) -> tuple[int, int, int, int]:
    status = os.fstat(descriptor)
    if not stat.S_ISDIR(status.st_mode):
        fail("staged-root", "root lock authority is not a directory")
    return (
        status.st_dev,
        status.st_ino,
        descriptor_mount_id(descriptor),
        stat.S_IFMT(status.st_mode),
    )


def mountpoint_for_descriptor(descriptor: int) -> tuple[Path, int]:
    mount_id = descriptor_mount_id(descriptor)
    try:
        raw = Path("/proc/self/mountinfo").read_text(
            encoding="utf-8", errors="strict",
        )
    except (OSError, UnicodeError) as error:
        fail("staged-root", f"cannot read Linux mount authority: {error}")
    matches = []
    for line in raw.splitlines():
        fields = line.split(" ")
        if len(fields) >= 6 and fields[0] == str(mount_id):
            matches.append(fields[4])
    if len(matches) != 1:
        fail("staged-root", "root mount authority row is not singular")
    encoded = matches[0]
    for escaped, literal in (
        (r"\040", " "), (r"\011", "\t"),
        (r"\012", "\n"), (r"\134", "\\"),
    ):
        encoded = encoded.replace(escaped, literal)
    if any(character in encoded for character in ("\\", "\0", "\n", "\t")):
        fail("staged-root", "root mountpoint encoding is unsupported")
    mountpoint = Path(encoded)
    if not mountpoint.is_absolute() or os.path.normpath(encoded) != encoded:
        fail("staged-root", "root mountpoint path is noncanonical")
    return mountpoint, mount_id


def open_mount_authority(
    repository_descriptor: int,
) -> tuple[int, tuple[int, int, int, int]]:
    mountpoint, expected_mount_id = mountpoint_for_descriptor(
        repository_descriptor,
    )
    descriptor = os.open(
        mountpoint,
        os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC | os.O_NOFOLLOW
        | getattr(os, "O_NONBLOCK", 0),
    )
    identity = retained_root_lock_identity(descriptor)
    if (
        identity[2] != expected_mount_id
        or os.fstat(descriptor).st_dev
        != os.fstat(repository_descriptor).st_dev
    ):
        os.close(descriptor)
        fail("staged-root", "root mount authority identity mismatch")
    return descriptor, identity


class RepoView:
    """Read an inherited repository root strictly through directory FDs."""

    def __init__(
        self, root_fd: int, inherited_mount_fd: int | None = None,
    ) -> None:
        self.authority_lock_fd = -1
        self.authority_mount_lock_fd = -1
        self.authority_mount_lock_inherited = False
        try:
            self.root_fd = os.dup(root_fd)
            info = os.fstat(self.root_fd)
        except OSError as exc:
            fail("staged-root", f"invalid root descriptor: {exc}")
        if not stat.S_ISDIR(info.st_mode):
            os.close(self.root_fd)
            fail("staged-root", "root descriptor is not a directory")
        self.root_stat = info
        if inherited_mount_fd is not None:
            try:
                self.authority_mount_lock_fd = os.dup(inherited_mount_fd)
            except OSError as exc:
                self.close()
                fail("staged-root", f"invalid inherited mount lease: {exc}")
            self.authority_mount_lock_inherited = True
        self.deadline_monotonic_ns: int | None = None

    def set_deadline(self, started_monotonic_ns: int, seconds: int) -> None:
        if (
            not isinstance(started_monotonic_ns, int)
            or isinstance(started_monotonic_ns, bool)
            or started_monotonic_ns < 0
            or not isinstance(seconds, int) or isinstance(seconds, bool)
            or seconds <= 0
        ):
            fail("internal", "invalid validation deadline")
        maximum = (1 << 64) - 1
        delta = seconds * 1_000_000_000
        if started_monotonic_ns > maximum - delta:
            fail("staged-root", "validation deadline overflows u64")
        self.deadline_monotonic_ns = started_monotonic_ns + delta

    def _check_deadline(self, label: str) -> None:
        deadline = self.deadline_monotonic_ns
        if deadline is not None and time.monotonic_ns() > deadline:
            fail("staged-root", f"validation deadline exceeded during {label}")

    def close(self) -> None:
        if self.authority_lock_fd >= 0:
            try:
                fcntl.flock(self.authority_lock_fd, fcntl.LOCK_UN)
            finally:
                os.close(self.authority_lock_fd)
                self.authority_lock_fd = -1
        if self.authority_mount_lock_fd >= 0:
            try:
                if not self.authority_mount_lock_inherited:
                    fcntl.flock(self.authority_mount_lock_fd, fcntl.LOCK_UN)
            finally:
                os.close(self.authority_mount_lock_fd)
                self.authority_mount_lock_fd = -1
        if self.root_fd >= 0:
            os.close(self.root_fd)
            self.root_fd = -1

    def __enter__(self) -> "RepoView":
        expected_mount_id = descriptor_mount_id(self.root_fd)
        if self.authority_mount_lock_fd < 0:
            mount_descriptor, mount_identity = open_mount_authority(
                self.root_fd,
            )
            try:
                fcntl.flock(
                    mount_descriptor, fcntl.LOCK_SH | fcntl.LOCK_NB,
                )
            except BlockingIOError:
                os.close(mount_descriptor)
                self.close()
                fail(
                    "staged-root",
                    "authoritative filesystem generation write is in progress",
                )
            self.authority_mount_lock_fd = mount_descriptor
            if retained_root_lock_identity(mount_descriptor) != mount_identity:
                self.close()
                fail("staged-root", "mount lock identity changed")
        else:
            mount_identity = retained_root_lock_identity(
                self.authority_mount_lock_fd,
            )
            if mount_identity[2] != expected_mount_id:
                self.close()
                fail("staged-root", "inherited mount lease belongs to another mount")
            probe, probe_identity = open_mount_authority(self.root_fd)
            try:
                try:
                    fcntl.flock(probe, fcntl.LOCK_EX | fcntl.LOCK_NB)
                except BlockingIOError:
                    pass
                else:
                    fcntl.flock(probe, fcntl.LOCK_UN)
                    self.close()
                    fail("staged-root", "inherited mount lease is not locked")
                if probe_identity != mount_identity:
                    self.close()
                    fail("staged-root", "inherited mount lease identity mismatch")
            finally:
                os.close(probe)
        descriptor = os.dup(self.root_fd)
        try:
            identity = retained_root_lock_identity(descriptor)
            try:
                fcntl.flock(descriptor, fcntl.LOCK_SH | fcntl.LOCK_NB)
            except BlockingIOError:
                fail(
                    "staged-root",
                    "authoritative generation write is in progress",
                )
            if retained_root_lock_identity(descriptor) != identity:
                fail("staged-root", "repository-root lock identity changed")
            self.authority_lock_fd = descriptor
        except BaseException:
            if self.authority_lock_fd < 0:
                os.close(descriptor)
            self.close()
            raise
        return self

    def __exit__(self, *_: object) -> None:
        self.close()

    @staticmethod
    def _parts(relative: object) -> tuple[str, ...]:
        if not isinstance(relative, str) or not relative:
            fail("staged-root", "repository path must be a nonempty string")
        if unicodedata.normalize("NFC", relative) != relative:
            fail("staged-root", f"repository path is not NFC: {relative!r}")
        if relative.startswith(("/", "~")) or "\\" in relative:
            fail("staged-root", f"repository path is not relative POSIX: {relative!r}")
        if any(ord(character) < 32 for character in relative):
            fail("staged-root", f"repository path has control bytes: {relative!r}")
        path = PurePosixPath(relative)
        if path.as_posix() != relative or any(
            part in {"", ".", ".."} for part in path.parts
        ):
            fail("staged-root", f"repository path is noncanonical: {relative!r}")
        for part in path.parts:
            if len(part.encode("utf-8")) > 255:
                fail("staged-root", f"repository component exceeds 255 bytes: {relative!r}")
            if not re.fullmatch(r"[A-Za-z0-9._+@=-]+", part):
                fail(
                    "staged-root",
                    "repository path is outside the portable ASCII NFC subset: "
                    f"{relative!r}",
                )
        if len(relative.encode("utf-8")) > 4096:
            fail("staged-root", f"repository path exceeds 4096 bytes: {relative!r}")
        if len(path.parts) > AUTHORING_RESOURCE_LIMITS["maximum_path_components"]:
            fail("staged-root", f"repository path exceeds 64 components: {relative!r}")
        return path.parts

    def _open(self, relative: object) -> int:
        self._check_deadline("descriptor-relative open")
        parts = self._parts(relative)
        current = os.dup(self.root_fd)
        try:
            for index, part in enumerate(parts):
                self._check_deadline("descriptor-relative open")
                final = index == len(parts) - 1
                flags = (
                    os.O_RDONLY
                    | os.O_CLOEXEC
                    | os.O_NOFOLLOW
                    | getattr(os, "O_NONBLOCK", 0)
                )
                if not final:
                    flags |= os.O_DIRECTORY
                child = os.open(part, flags, dir_fd=current)
                os.close(current)
                current = child
            return current
        except OSError as exc:
            os.close(current)
            fail("staged-root", f"descriptor-relative open rejected {relative!r}: {exc}")

    def read_bytes(self, relative: object, maximum: int = 1 << 30) -> bytes:
        self._check_deadline("bounded file read")
        if not isinstance(maximum, int) or maximum < 0:
            fail("internal", "invalid RepoView byte maximum")
        descriptor = self._open(relative)
        try:
            before = os.fstat(descriptor)
            if not stat.S_ISREG(before.st_mode):
                fail("staged-root", f"not a regular file: {relative}")
            if before.st_dev != self.root_stat.st_dev:
                fail("staged-root", f"mount/device crossing forbidden: {relative}")
            if before.st_nlink != 1:
                fail("staged-root", f"hardlink alias forbidden: {relative}")
            if before.st_size < 0 or before.st_size > maximum:
                fail("staged-root", f"file exceeds bound {maximum}: {relative}")
            chunks: list[bytes] = []
            remaining = before.st_size
            while remaining:
                self._check_deadline("bounded file read")
                chunk = os.read(descriptor, min(remaining, 1 << 20))
                if not chunk:
                    fail("staged-root", f"short read: {relative}")
                chunks.append(chunk)
                remaining -= len(chunk)
            if os.read(descriptor, 1):
                fail("staged-root", f"file grew during read: {relative}")
            after = os.fstat(descriptor)
            identity_before = (
                before.st_dev, before.st_ino, before.st_mode, before.st_nlink,
                before.st_size, before.st_mtime_ns, before.st_ctime_ns,
            )
            identity_after = (
                after.st_dev, after.st_ino, after.st_mode, after.st_nlink,
                after.st_size, after.st_mtime_ns, after.st_ctime_ns,
            )
            if identity_before != identity_after:
                fail("staged-root", f"file identity drift during read: {relative}")
            self._check_deadline("bounded file read")
            return b"".join(chunks)
        finally:
            os.close(descriptor)

    def hash_file(
        self, relative: object, maximum: int = 1 << 34,
    ) -> tuple[str, int]:
        self._check_deadline("bounded file hash")
        descriptor = self._open(relative)
        try:
            before = os.fstat(descriptor)
            if not stat.S_ISREG(before.st_mode):
                fail("staged-root", f"not a regular file: {relative}")
            if before.st_dev != self.root_stat.st_dev or before.st_nlink != 1:
                fail("staged-root", f"file alias/device escape: {relative}")
            if before.st_size < 0 or before.st_size > maximum:
                fail("staged-root", f"file exceeds bound {maximum}: {relative}")
            digest = hashlib.sha256()
            remaining = before.st_size
            while remaining:
                self._check_deadline("bounded file hash")
                chunk = os.read(descriptor, min(remaining, 1 << 20))
                if not chunk:
                    fail("staged-root", f"short read while hashing: {relative}")
                digest.update(chunk)
                remaining -= len(chunk)
            if os.read(descriptor, 1):
                fail("staged-root", f"file grew while hashing: {relative}")
            after = os.fstat(descriptor)
            identity = lambda value: (
                value.st_dev, value.st_ino, value.st_mode, value.st_nlink,
                value.st_size, value.st_mtime_ns, value.st_ctime_ns,
            )
            if identity(before) != identity(after):
                fail("staged-root", f"file drift while hashing: {relative}")
            self._check_deadline("bounded file hash")
            return digest.hexdigest(), before.st_size
        finally:
            os.close(descriptor)

    def root_identity(self) -> dict[str, str]:
        """Return the exact RootIdentityV1 proven by the inherited root FD."""
        info = os.fstat(self.root_fd)
        if info.st_uid != os.getuid():
            fail("staged-root", "validation root is not owned by the validator UID")
        if stat.S_IMODE(info.st_mode) != 0o700:
            fail("staged-root", "validation root mode must be exactly 0700")
        for label, value in (
            ("device", info.st_dev), ("inode", info.st_ino),
            ("owner UID", info.st_uid),
        ):
            if value < 0 or value > (1 << 64) - 1:
                fail("staged-root", f"validation root {label} is outside u64")
        return {
            "device_u64": str(info.st_dev),
            "inode_u64": str(info.st_ino),
            "owner_uid_u64": str(info.st_uid),
            "mode": "0700",
        }

    def inventory_file_rows(self) -> list[dict[str, object]]:
        """Hash the complete copied root without paths, symlinks or aliases."""
        self._check_deadline("inventory start")
        rows: list[dict[str, object]] = []
        seen_directories: set[tuple[int, int]] = set()
        total_entries = 0
        total_bytes = 0

        def walk(directory_fd: int, prefix: tuple[str, ...]) -> None:
            nonlocal total_entries, total_bytes
            self._check_deadline("inventory directory walk")
            before = os.fstat(directory_fd)
            directory_identity = (before.st_dev, before.st_ino)
            if before.st_dev != self.root_stat.st_dev:
                fail("staged-root", "validation inventory crosses a device")
            if directory_identity in seen_directories:
                fail("staged-root", "validation inventory contains a directory alias")
            seen_directories.add(directory_identity)
            try:
                names_before = os.listdir(directory_fd)
            except OSError as exc:
                fail("staged-root", f"validation directory list failed: {exc}")
            if len(names_before) > AUTHORING_RESOURCE_LIMITS[
                "maximum_entries_per_directory"
            ]:
                fail("staged-root", "validation directory entry count exceeds 16384")
            encoded_names: list[tuple[bytes, str]] = []
            for name in names_before:
                if (
                    not isinstance(name, str) or not name
                    or unicodedata.normalize("NFC", name) != name
                    or name in {".", ".."}
                    or any(ord(character) < 32 for character in name)
                ):
                    fail("staged-root", f"invalid validation-root name {name!r}")
                try:
                    encoded = name.encode("utf-8")
                except UnicodeError as exc:
                    fail("staged-root", f"non-UTF-8 validation-root name: {exc}")
                if len(encoded) > 255:
                    fail("staged-root", "validation-root component exceeds 255 bytes")
                encoded_names.append((encoded, name))
            encoded_names.sort(key=lambda item: item[0])
            if len({encoded for encoded, _ in encoded_names}) != len(encoded_names):
                fail("staged-root", "duplicate normalized validation-root name")

            for _, name in encoded_names:
                self._check_deadline("inventory entry walk")
                total_entries = checked_limit_add(
                    total_entries, 1,
                    AUTHORING_RESOURCE_LIMITS["maximum_total_entries"],
                    "validation total entries",
                )
                path_parts = prefix + (name,)
                path = PurePosixPath(*path_parts).as_posix()
                RepoView._parts(path)
                try:
                    observed = os.stat(
                        name, dir_fd=directory_fd, follow_symlinks=False,
                    )
                except OSError as exc:
                    fail("staged-root", f"validation stat failed for {path}: {exc}")
                if observed.st_dev != self.root_stat.st_dev:
                    fail("staged-root", f"validation path crosses a device: {path}")
                flags = os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW
                if stat.S_ISDIR(observed.st_mode):
                    flags |= os.O_DIRECTORY
                    try:
                        child = os.open(name, flags, dir_fd=directory_fd)
                    except OSError as exc:
                        fail("staged-root", f"validation directory open failed: {path}: {exc}")
                    try:
                        opened = os.fstat(child)
                        if (opened.st_dev, opened.st_ino) != (
                            observed.st_dev, observed.st_ino,
                        ):
                            fail("staged-root", f"validation directory race: {path}")
                        walk(child, path_parts)
                    finally:
                        os.close(child)
                    continue
                if not stat.S_ISREG(observed.st_mode):
                    fail("staged-root", f"special/symlink validation path: {path}")
                if observed.st_nlink != 1:
                    fail("staged-root", f"validation file is hardlinked: {path}")
                if observed.st_size < 0 or observed.st_size > 17179869184:
                    fail("staged-root", f"validation file exceeds bound: {path}")
                if len(rows) >= AUTHORING_RESOURCE_LIMITS["maximum_file_rows"]:
                    fail("staged-root", "validation file count exceeds 4096")
                total_bytes = checked_limit_add(
                    total_bytes, observed.st_size,
                    parse_semantic_u64(
                        AUTHORING_RESOURCE_LIMITS["maximum_inventory_bytes_u64"],
                        "maximum_inventory_bytes_u64",
                    ),
                    "validation aggregate inventory bytes",
                )
                try:
                    child = os.open(name, flags, dir_fd=directory_fd)
                except OSError as exc:
                    fail("staged-root", f"validation file open failed: {path}: {exc}")
                try:
                    opened = os.fstat(child)
                    opened_identity = (
                        opened.st_dev, opened.st_ino, opened.st_mode,
                        opened.st_nlink, opened.st_size, opened.st_mtime_ns,
                        opened.st_ctime_ns,
                    )
                    observed_identity = (
                        observed.st_dev, observed.st_ino, observed.st_mode,
                        observed.st_nlink, observed.st_size, observed.st_mtime_ns,
                        observed.st_ctime_ns,
                    )
                    if opened_identity != observed_identity:
                        fail("staged-root", f"validation file identity race: {path}")
                    digest = hashlib.sha256()
                    remaining = opened.st_size
                    while remaining:
                        self._check_deadline("inventory file hash")
                        chunk = os.read(child, min(remaining, 1 << 20))
                        if not chunk:
                            fail("staged-root", f"validation file short read: {path}")
                        digest.update(chunk)
                        remaining -= len(chunk)
                    if os.read(child, 1):
                        fail("staged-root", f"validation file grew: {path}")
                    after = os.fstat(child)
                    after_identity = (
                        after.st_dev, after.st_ino, after.st_mode,
                        after.st_nlink, after.st_size, after.st_mtime_ns,
                        after.st_ctime_ns,
                    )
                    if after_identity != opened_identity:
                        fail("staged-root", f"validation file drift: {path}")
                finally:
                    os.close(child)
                rows.append({
                    "path": path,
                    "source": (
                        "STAGED" if path in TRANSACTION_OUTPUT_PATHS else "SNAPSHOT"
                    ),
                    "bytes_u64": str(observed.st_size),
                    "sha256": digest.hexdigest(),
                })
            try:
                self._check_deadline("inventory directory relist")
                names_after = os.listdir(directory_fd)
            except OSError as exc:
                fail("staged-root", f"validation directory relist failed: {exc}")
            after = os.fstat(directory_fd)
            if sorted(names_after) != sorted(names_before) or (
                before.st_dev, before.st_ino, before.st_mode,
                before.st_mtime_ns, before.st_ctime_ns,
            ) != (
                after.st_dev, after.st_ino, after.st_mode,
                after.st_mtime_ns, after.st_ctime_ns,
            ):
                fail("staged-root", "validation directory topology drift")

        walk(self.root_fd, ())
        self._check_deadline("inventory completion")
        rows.sort(key=lambda row: (
            0 if row["source"] == "SNAPSHOT" else 1,
            row["path"].encode("utf-8"),
        ))
        return normalize_inventory_rows(rows)

    def digest_tree_v2(self, relative: object) -> tuple[str, int, int]:
        """Compute the frozen P39/P45 TREE_V2 over one copied-root subtree."""
        self._check_deadline("TREE_V2 start")
        base_depth = len(self._parts(relative))
        root = self._open(relative)
        try:
            root_info = os.fstat(root)
            if not stat.S_ISDIR(root_info.st_mode):
                fail("staged-root", f"TREE_V2 root is not a directory: {relative}")
            if root_info.st_dev != self.root_stat.st_dev:
                fail("staged-root", f"TREE_V2 root crosses a device: {relative}")
            records: list[dict[str, object]] = []
            inode_paths: dict[tuple[int, int], list[bytes]] = defaultdict(list)
            inode_links: dict[tuple[int, int], int] = {}
            casefold_paths: dict[str, bytes] = {}
            total_payload = 0

            def walk(directory_fd: int, prefix: tuple[str, ...]) -> None:
                nonlocal total_payload
                self._check_deadline("TREE_V2 directory walk")
                before = os.fstat(directory_fd)
                try:
                    names = os.listdir(directory_fd)
                except OSError as exc:
                    fail("staged-root", f"TREE_V2 directory list failed: {exc}")
                if len(names) > AUTHORING_RESOURCE_LIMITS[
                    "maximum_entries_per_directory"
                ]:
                    fail("staged-root", "TREE_V2 directory entry count exceeds 16384")
                encoded_names: list[tuple[bytes, str]] = []
                for name in names:
                    if (
                        not isinstance(name, str)
                        or unicodedata.normalize("NFC", name) != name
                        or name in {"", ".", ".."}
                        or any(ord(character) < 32 for character in name)
                    ):
                        fail("staged-root", f"TREE_V2 invalid entry name {name!r}")
                    try:
                        encoded = name.encode("utf-8")
                    except UnicodeError as exc:
                        fail("staged-root", f"TREE_V2 non-UTF-8 name: {exc}")
                    if len(encoded) > 255:
                        fail("staged-root", "TREE_V2 component exceeds 255 bytes")
                    encoded_names.append((encoded, name))
                encoded_names.sort(key=lambda item: item[0])
                if len({item[0] for item in encoded_names}) != len(encoded_names):
                    fail("staged-root", "TREE_V2 duplicate normalized entry name")

                for _, name in encoded_names:
                    self._check_deadline("TREE_V2 entry walk")
                    path_parts = prefix + (name,)
                    if base_depth + len(path_parts) > AUTHORING_RESOURCE_LIMITS[
                        "maximum_path_components"
                    ]:
                        fail("staged-root", "TREE_V2 path exceeds 64 components")
                    path_text = PurePosixPath(*path_parts).as_posix()
                    path_bytes = path_text.encode("utf-8")
                    if len(path_bytes) > 4096:
                        fail("staged-root", "TREE_V2 path exceeds 4096 bytes")
                    folded = path_text.casefold()
                    prior = casefold_paths.get(folded)
                    if prior is not None and prior != path_bytes:
                        fail("staged-root", "TREE_V2 case-fold path collision")
                    casefold_paths[folded] = path_bytes
                    try:
                        info = os.stat(name, dir_fd=directory_fd, follow_symlinks=False)
                    except OSError as exc:
                        fail("staged-root", f"TREE_V2 stat failed for {path_text}: {exc}")
                    if info.st_dev != self.root_stat.st_dev:
                        fail("staged-root", f"TREE_V2 device crossing: {path_text}")
                    if len(records) >= 1048576:
                        fail("staged-root", "TREE_V2 entry count exceeds 1048576")
                    if stat.S_ISDIR(info.st_mode):
                        try:
                            child = os.open(
                                name,
                                os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW
                                | os.O_DIRECTORY,
                                dir_fd=directory_fd,
                            )
                        except OSError as exc:
                            fail("staged-root", f"TREE_V2 open failed for {path_text}: {exc}")
                        records.append({
                            "path": path_bytes, "kind": 0, "mode": 0,
                            "size": 0, "content": b"\0" * 32, "links": 0,
                            "inode": None,
                        })
                        try:
                            walk(child, path_parts)
                        finally:
                            os.close(child)
                    elif stat.S_ISREG(info.st_mode):
                        if info.st_mode & (stat.S_ISUID | stat.S_ISGID | stat.S_IWOTH):
                            fail("staged-root", f"TREE_V2 unsafe file mode: {path_text}")
                        if info.st_size < 0 or info.st_size > 17179869184:
                            fail("staged-root", f"TREE_V2 file bound exceeded: {path_text}")
                        try:
                            child = os.open(
                                name, os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW,
                                dir_fd=directory_fd,
                            )
                        except OSError as exc:
                            fail("staged-root", f"TREE_V2 open failed for {path_text}: {exc}")
                        try:
                            opened = os.fstat(child)
                            if (
                                opened.st_dev != info.st_dev
                                or opened.st_ino != info.st_ino
                                or opened.st_size != info.st_size
                                or opened.st_nlink != info.st_nlink
                            ):
                                fail("staged-root", f"TREE_V2 identity race: {path_text}")
                            digest = hashlib.sha256()
                            remaining = info.st_size
                            while remaining:
                                self._check_deadline("TREE_V2 file hash")
                                chunk = os.read(child, min(remaining, 1 << 20))
                                if not chunk:
                                    fail("staged-root", f"TREE_V2 short read: {path_text}")
                                digest.update(chunk)
                                remaining -= len(chunk)
                            if os.read(child, 1):
                                fail("staged-root", f"TREE_V2 file grew: {path_text}")
                            after = os.fstat(child)
                            if (
                                after.st_dev, after.st_ino, after.st_mode,
                                after.st_nlink, after.st_size, after.st_mtime_ns,
                                after.st_ctime_ns,
                            ) != (
                                opened.st_dev, opened.st_ino, opened.st_mode,
                                opened.st_nlink, opened.st_size, opened.st_mtime_ns,
                                opened.st_ctime_ns,
                            ):
                                fail("staged-root", f"TREE_V2 file drift: {path_text}")
                        finally:
                            os.close(child)
                        total_payload = checked_limit_add(
                            total_payload, info.st_size,
                            parse_semantic_u64(
                                AUTHORING_RESOURCE_LIMITS[
                                    "maximum_inventory_bytes_u64"
                                ],
                                "maximum_inventory_bytes_u64",
                            ),
                            "TREE_V2 total payload",
                        )
                        inode = (info.st_dev, info.st_ino)
                        inode_paths[inode].append(path_bytes)
                        if inode in inode_links and inode_links[inode] != info.st_nlink:
                            fail("staged-root", "TREE_V2 hardlink count drift")
                        inode_links[inode] = info.st_nlink
                        records.append({
                            "path": path_bytes, "kind": 1,
                            "mode": 1 if info.st_mode & 0o111 else 0,
                            "size": info.st_size, "content": digest.digest(),
                            "links": info.st_nlink, "inode": inode,
                        })
                    else:
                        fail("staged-root", f"TREE_V2 special/symlink entry: {path_text}")
                self._check_deadline("TREE_V2 directory relist")
                after_names = os.listdir(directory_fd)
                after = os.fstat(directory_fd)
                if sorted(after_names) != sorted(names) or (
                    before.st_dev, before.st_ino, before.st_mode,
                    before.st_mtime_ns, before.st_ctime_ns,
                ) != (
                    after.st_dev, after.st_ino, after.st_mode,
                    after.st_mtime_ns, after.st_ctime_ns,
                ):
                    fail("staged-root", "TREE_V2 directory topology drift")

            walk(root, ())
            self._check_deadline("TREE_V2 completion")
            for inode, paths in inode_paths.items():
                if len(paths) != inode_links[inode]:
                    fail("staged-root", "TREE_V2 hardlink escapes declared root")
            records.sort(key=lambda item: item["path"])
            hasher = hashlib.sha256()
            hasher.update(b"tetra-path-tree-v2\0")
            hasher.update(struct.pack(">I", len(records)))
            for item in records:
                path_bytes = item["path"]
                inode = item["inode"]
                group = b"\0" * 32
                if inode is not None and item["links"] > 1:
                    group_hasher = hashlib.sha256()
                    for member in sorted(inode_paths[inode]):
                        group_hasher.update(struct.pack(">I", len(member)))
                        group_hasher.update(member)
                    group = group_hasher.digest()
                record = (
                    bytes((item["kind"],))
                    + struct.pack(">I", len(path_bytes)) + path_bytes
                    + bytes((item["mode"],))
                    + struct.pack(">Q", item["size"])
                    + item["content"]
                    + struct.pack(">I", item["links"])
                    + group
                )
                hasher.update(struct.pack(">I", len(record)))
                hasher.update(record)
            return hasher.hexdigest(), total_payload, len(records)
        finally:
            os.close(root)


class ClosedSchemaStore:
    """Small fail-closed Draft 2020-12 evaluator for the WK-EXE-01 schemas."""

    def __init__(self, documents: dict[str, object]) -> None:
        self.documents: dict[str, dict[str, object]] = {}
        for label, raw in documents.items():
            if not isinstance(raw, dict):
                fail("schema", f"{label}: schema document must be an object")
            document_id = raw.get("$id")
            if not isinstance(document_id, str) or not document_id:
                fail("schema", f"{label}: schema document lacks $id")
            if document_id in self.documents:
                fail("schema", f"duplicate schema $id {document_id}")
            self.documents[document_id] = raw

    def resolve(
        self, current_id: str, reference: object,
    ) -> tuple[str, dict[str, object]]:
        if not isinstance(reference, str):
            fail("schema", "$ref must be a string")
        document_id, separator, fragment = reference.partition("#")
        if not document_id:
            document_id = current_id
        else:
            document_id = urljoin(current_id, document_id)
        document = self.documents.get(document_id)
        if document is None:
            fail("schema", f"unresolved schema document {document_id!r}")
        if not separator or fragment == "":
            return document_id, document
        if not fragment.startswith("/"):
            fail("schema", f"unsupported non-pointer schema fragment {fragment!r}")
        cursor: object = document
        for token in fragment[1:].split("/"):
            token = token.replace("~1", "/").replace("~0", "~")
            if not isinstance(cursor, dict) or token not in cursor:
                fail("schema", f"unresolved schema pointer token {token!r}")
            cursor = cursor[token]
        if not isinstance(cursor, dict):
            fail("schema", f"schema pointer does not resolve to an object: {reference}")
        return document_id, cursor

    def verify_documents(self) -> int:
        checked = 0
        for document_id, document in self.documents.items():
            if document.get("$schema") != "https://json-schema.org/draft/2020-12/schema":
                fail("schema", f"{document_id}: wrong JSON Schema dialect")
            checked += self._verify_node(document_id, document, document_id + "#")
        return checked

    def _verify_node(
        self, document_id: str, node: object, where: str,
    ) -> int:
        if node is False:
            return 1
        if node is True:
            fail("schema", f"{where}: unconstrained true schema is not closed")
        if isinstance(node, list):
            return sum(
                self._verify_node(document_id, item, f"{where}/{index}")
                for index, item in enumerate(node)
            )
        if not isinstance(node, dict):
            return 0
        allowed_keywords = {
            "$schema", "$id", "$defs", "$ref", "$comment", "title", "description",
            "type", "additionalProperties", "required", "properties",
            "const", "enum", "oneOf", "allOf", "if", "then", "else",
            "prefixItems", "items",
            "minItems", "maxItems", "uniqueItems", "minLength", "maxLength",
            "pattern", "minimum", "maximum",
        }
        unknown = set(node) - allowed_keywords
        if unknown:
            fail("schema", f"{where}: unsupported schema keywords {sorted(unknown)}")
        if "$comment" in node and not isinstance(node["$comment"], str):
            fail("schema", f"{where}: $comment must be a string annotation")
        conditional_keywords = set(node).intersection({"if", "then", "else"})
        if conditional_keywords and (
            "if" not in node or not ({"then", "else"} & set(node))
        ):
            fail("schema", f"{where}: conditional schema is incomplete")
        if "$ref" in node:
            self.resolve(document_id, node["$ref"])
        node_type = node.get("type")
        types = {node_type} if isinstance(node_type, str) else set(
            item for item in node_type if isinstance(item, str)
        ) if isinstance(node_type, list) else set()
        if "object" in types:
            if node.get("additionalProperties") is not False:
                fail("schema", f"{where}: object schema is not closed")
            properties = node.get("properties")
            required = node.get("required")
            if not isinstance(properties, dict) or not isinstance(required, list):
                fail("schema", f"{where}: object schema lacks properties/required")
            if (
                any(not isinstance(item, str) for item in required)
                or len(required) != len(set(required))
                or set(required) != set(properties)
            ):
                fail("schema", f"{where}: required/property set mismatch")
        if "array" in types and not isinstance(node.get("maxItems"), int):
            fail("schema", f"{where}: array schema lacks maxItems")
        finite = "const" in node or "enum" in node
        if "string" in types and not finite and not isinstance(
            node.get("maxLength"), int,
        ):
            fail("schema", f"{where}: string schema lacks maxLength")
        if "integer" in types and not finite and (
            not isinstance(node.get("minimum"), int)
            or not isinstance(node.get("maximum"), int)
        ):
            fail("schema", f"{where}: integer schema lacks closed bounds")
        checked = 1
        for container_key in ("$defs", "properties"):
            container = node.get(container_key)
            if container is not None:
                if not isinstance(container, dict):
                    fail("schema", f"{where}/{container_key}: expected object")
                for name, child in container.items():
                    checked += self._verify_node(
                        document_id, child, f"{where}/{container_key}/{name}",
                    )
        branches = node.get("oneOf")
        if branches is not None:
            if not isinstance(branches, list):
                fail("schema", f"{where}/oneOf: expected array")
            for index, child in enumerate(branches):
                checked += self._verify_node(
                    document_id, child, f"{where}/oneOf/{index}",
                )
        all_branches = node.get("allOf")
        if all_branches is not None:
            if not isinstance(all_branches, list):
                fail("schema", f"{where}/allOf: expected array")
            for index, child in enumerate(all_branches):
                checked += self._verify_node(
                    document_id, child, f"{where}/allOf/{index}",
                )
        for conditional in ("if", "then", "else"):
            child = node.get(conditional)
            if child is not None:
                if not isinstance(child, (dict, bool)):
                    fail("schema", f"{where}/{conditional}: expected schema")
                checked += self._verify_node(
                    document_id, child, f"{where}/{conditional}",
                )
        prefix_items = node.get("prefixItems")
        if prefix_items is not None:
            if not isinstance(prefix_items, list):
                fail("schema", f"{where}/prefixItems: expected array")
            for index, child in enumerate(prefix_items):
                checked += self._verify_node(
                    document_id, child, f"{where}/prefixItems/{index}",
                )
        items = node.get("items")
        if items is not None:
            checked += self._verify_node(document_id, items, f"{where}/items")
        return checked

    def validate(
        self,
        document_id: str,
        schema: object,
        instance: object,
        where: str,
    ) -> None:
        if schema is False:
            fail("schema", f"{where}: false schema rejected the instance")
        if schema is True:
            return
        if not isinstance(schema, dict):
            fail("schema", f"{where}: schema node is not an object or boolean")
        if "$ref" in schema:
            resolved_id, resolved = self.resolve(document_id, schema["$ref"])
            self.validate(resolved_id, resolved, instance, where)
        if "oneOf" in schema:
            branches = schema["oneOf"]
            if not isinstance(branches, list) or not branches:
                fail("schema", f"{where}: invalid oneOf schema")
            matches = 0
            for branch in branches:
                if not isinstance(branch, dict):
                    fail("schema", f"{where}: oneOf branch is not an object")
                try:
                    self.validate(document_id, branch, instance, where)
                    matches += 1
                except ValidationError as exc:
                    if exc.category != "schema":
                        raise
            if matches != 1:
                fail("schema", f"{where}: oneOf matched {matches} branches")
        if "allOf" in schema:
            branches = schema["allOf"]
            if not isinstance(branches, list) or not branches:
                fail("schema", f"{where}: invalid allOf schema")
            for branch in branches:
                if not isinstance(branch, dict):
                    fail("schema", f"{where}: allOf branch is not an object")
                self.validate(document_id, branch, instance, where)
        if "if" in schema:
            condition = schema["if"]
            if not isinstance(condition, (dict, bool)):
                fail("schema", f"{where}: invalid if schema")
            condition_matches = True
            try:
                self.validate(document_id, condition, instance, where)
            except ValidationError as exc:
                if exc.category != "schema":
                    raise
                condition_matches = False
            branch_name = "then" if condition_matches else "else"
            branch = schema.get(branch_name)
            if branch is not None:
                if not isinstance(branch, (dict, bool)):
                    fail("schema", f"{where}: invalid {branch_name} schema")
                self.validate(document_id, branch, instance, where)
        if "const" in schema and not self._equal(instance, schema["const"]):
            fail("schema", f"{where}: const mismatch")
        if "enum" in schema:
            enum = schema["enum"]
            if not isinstance(enum, list) or not any(
                self._equal(instance, item) for item in enum
            ):
                fail("schema", f"{where}: enum mismatch")
        if "type" in schema:
            raw_types = schema["type"]
            types = [raw_types] if isinstance(raw_types, str) else raw_types
            if not isinstance(types, list) or not all(
                isinstance(item, str) for item in types
            ):
                fail("schema", f"{where}: invalid type declaration")
            if not any(self._is_type(instance, item) for item in types):
                fail("schema", f"{where}: type mismatch, expected {types}")
        if isinstance(instance, dict):
            properties = schema.get("properties")
            required = schema.get("required")
            if isinstance(required, list):
                missing = set(required) - set(instance)
                if missing:
                    fail("schema", f"{where}: missing fields {sorted(missing)}")
            if isinstance(properties, dict):
                extra = set(instance) - set(properties)
                if schema.get("additionalProperties") is False and extra:
                    fail("schema", f"{where}: extra fields {sorted(extra)}")
                for key, child in instance.items():
                    child_schema = properties.get(key)
                    if isinstance(child_schema, dict):
                        self.validate(document_id, child_schema, child, f"{where}.{key}")
        if isinstance(instance, list):
            for keyword, predicate in (
                ("minItems", lambda limit: len(instance) < limit),
                ("maxItems", lambda limit: len(instance) > limit),
            ):
                limit = schema.get(keyword)
                if isinstance(limit, int) and predicate(limit):
                    fail("schema", f"{where}: {keyword} violated")
            if schema.get("uniqueItems") is True:
                seen: set[bytes] = set()
                for item in instance:
                    key = jcs_canonicalize(item, where + ".uniqueItems")
                    if key in seen:
                        fail("schema", f"{where}: duplicate array item")
                    seen.add(key)
            prefix_items = schema.get("prefixItems")
            prefix_count = 0
            if isinstance(prefix_items, list):
                prefix_count = len(prefix_items)
                for index, item_schema in enumerate(prefix_items):
                    if index >= len(instance):
                        break
                    self.validate(
                        document_id, item_schema, instance[index],
                        f"{where}[{index}]",
                    )
            item_schema = schema.get("items")
            if isinstance(item_schema, (dict, bool)):
                start = prefix_count if isinstance(prefix_items, list) else 0
                for index in range(start, len(instance)):
                    self.validate(
                        document_id, item_schema, instance[index],
                        f"{where}[{index}]",
                    )
        if isinstance(instance, str):
            for keyword, predicate in (
                ("minLength", lambda limit: len(instance) < limit),
                ("maxLength", lambda limit: len(instance) > limit),
            ):
                limit = schema.get(keyword)
                if isinstance(limit, int) and predicate(limit):
                    fail("schema", f"{where}: {keyword} violated")
            pattern = schema.get("pattern")
            if isinstance(pattern, str) and re.search(pattern, instance) is None:
                fail("schema", f"{where}: pattern mismatch")
        if isinstance(instance, int) and not isinstance(instance, bool):
            minimum = schema.get("minimum")
            maximum = schema.get("maximum")
            if isinstance(minimum, int) and instance < minimum:
                fail("schema", f"{where}: minimum violated")
            if isinstance(maximum, int) and instance > maximum:
                fail("schema", f"{where}: maximum violated")

    @staticmethod
    def _is_type(value: object, expected: str) -> bool:
        return {
            "object": isinstance(value, dict),
            "array": isinstance(value, list),
            "string": isinstance(value, str),
            "integer": isinstance(value, int) and not isinstance(value, bool),
            "number": (
                isinstance(value, (int, float)) and not isinstance(value, bool)
            ),
            "boolean": isinstance(value, bool),
            "null": value is None,
        }.get(expected, False)

    @staticmethod
    def _equal(left: object, right: object) -> bool:
        try:
            return jcs_canonicalize(left) == jcs_canonicalize(right)
        except ValidationError:
            return type(left) is type(right) and left == right


def descriptor_access_mode(descriptor: int, label: str) -> int:
    try:
        flags = fcntl.fcntl(descriptor, fcntl.F_GETFL)
    except OSError as exc:
        fail("descriptor", f"{label}: cannot read descriptor flags: {exc}")
    if flags & os.O_APPEND:
        fail("descriptor", f"{label}: append mode is forbidden")
    return flags & os.O_ACCMODE


def read_control_descriptor(
    descriptor: int, label: str, maximum: int = 16 * 1024 * 1024,
) -> tuple[bytes, os.stat_result]:
    """Boundedly pread one immutable owner-only control file."""
    if descriptor_access_mode(descriptor, label) != os.O_RDONLY:
        fail("descriptor", f"{label}: descriptor must be read-only")
    try:
        before = os.fstat(descriptor)
    except OSError as exc:
        fail("descriptor", f"{label}: fstat failed: {exc}")
    if not stat.S_ISREG(before.st_mode) or before.st_nlink != 1:
        fail("descriptor", f"{label}: must be one-link regular file")
    if before.st_uid != os.getuid() or stat.S_IMODE(before.st_mode) != 0o400:
        fail("descriptor", f"{label}: must be current-UID mode 0400")
    if before.st_size <= 0 or before.st_size > maximum:
        fail("descriptor", f"{label}: byte length outside 1..{maximum}")
    chunks: list[bytes] = []
    offset = 0
    while offset < before.st_size:
        try:
            chunk = os.pread(descriptor, min(1 << 20, before.st_size - offset), offset)
        except OSError as exc:
            fail("descriptor", f"{label}: pread failed: {exc}")
        if not chunk:
            fail("descriptor", f"{label}: short pread")
        chunks.append(chunk)
        offset += len(chunk)
    if os.pread(descriptor, 1, offset):
        fail("descriptor", f"{label}: file grew while reading")
    after = os.fstat(descriptor)
    identity = lambda item: (
        item.st_dev, item.st_ino, item.st_mode, item.st_nlink, item.st_uid,
        item.st_size, item.st_mtime_ns, item.st_ctime_ns,
    )
    if identity(before) != identity(after):
        fail("descriptor", f"{label}: identity drift while reading")
    return b"".join(chunks), before


def validate_report_descriptor(descriptor: int) -> os.stat_result:
    """Require a new owner-only sealable Linux memfd report destination."""
    access = descriptor_access_mode(descriptor, "report-fd")
    if access != os.O_RDWR:
        fail("descriptor", "report-fd must be read-write for sealed readback")
    try:
        info = os.fstat(descriptor)
    except OSError as exc:
        fail("descriptor", f"report-fd fstat failed: {exc}")
    if not stat.S_ISREG(info.st_mode) or info.st_nlink != 0:
        fail("descriptor", "report-fd must be an anonymous regular memfd")
    if info.st_uid != os.getuid() or stat.S_IMODE(info.st_mode) != 0o600:
        fail("descriptor", "report-fd must be current-UID mode 0600")
    if info.st_size != 0:
        fail("descriptor", "report-fd must be new and empty")
    try:
        seals = fcntl.fcntl(descriptor, fcntl.F_GET_SEALS)
    except OSError as exc:
        fail("descriptor", f"report-fd does not support Linux seals: {exc}")
    if seals != 0:
        fail("descriptor", "report-fd must begin with no seals")
    return info


def publish_report_descriptor(descriptor: int, report: object) -> bytes:
    """Write, seal, then re-read the immutable authoring PASS report."""
    payload = jcs_canonicalize(report, "authoring validation report")
    if len(payload) > parse_semantic_u64(
        AUTHORING_RESOURCE_LIMITS["maximum_report_bytes_u64"],
        "maximum_report_bytes_u64",
    ):
        fail("report", "authoring validation report exceeds frozen bound")
    try:
        initial = os.fstat(descriptor)
        written = 0
        while written < len(payload):
            count = os.pwrite(descriptor, payload[written:], written)
            if count <= 0:
                raise OSError("report pwrite made no progress")
            written += count
        os.ftruncate(descriptor, len(payload))
        os.fsync(descriptor)
        observed = bytearray()
        offset = 0
        while offset < len(payload):
            chunk = os.pread(descriptor, min(1 << 20, len(payload) - offset), offset)
            if not chunk:
                raise OSError("report readback made no progress")
            observed.extend(chunk)
            offset += len(chunk)
        if bytes(observed) != payload or os.pread(descriptor, 1, len(payload)):
            raise OSError("pre-seal report readback differs from canonical bytes")
        required_seals = (
            fcntl.F_SEAL_WRITE | fcntl.F_SEAL_GROW
            | fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_SEAL
        )
        fcntl.fcntl(descriptor, fcntl.F_ADD_SEALS, required_seals)
        if fcntl.fcntl(descriptor, fcntl.F_GET_SEALS) != required_seals:
            raise OSError("report memfd seal set mismatch")
        sealed = os.fstat(descriptor)
        if (
            sealed.st_dev, sealed.st_ino, sealed.st_uid,
            stat.S_IMODE(sealed.st_mode), sealed.st_nlink, sealed.st_size,
        ) != (
            initial.st_dev, initial.st_ino, initial.st_uid,
            stat.S_IMODE(initial.st_mode), 0, len(payload),
        ):
            raise OSError("sealed report identity/size mismatch")
        final_observed = bytearray()
        offset = 0
        while offset < len(payload):
            chunk = os.pread(
                descriptor, min(1 << 20, len(payload) - offset), offset,
            )
            if not chunk:
                raise OSError("post-seal report readback made no progress")
            final_observed.extend(chunk)
            offset += len(chunk)
        final_bytes = bytes(final_observed)
        if (
            final_bytes != payload
            or hashlib.sha256(final_bytes).digest()
            != hashlib.sha256(payload).digest()
            or os.pread(descriptor, 1, len(payload))
        ):
            raise OSError("post-seal report readback differs from canonical bytes")
    except OSError as exc:
        try:
            if fcntl.fcntl(descriptor, fcntl.F_GET_SEALS) == 0:
                os.ftruncate(descriptor, 0)
                os.fsync(descriptor)
        except OSError:
            pass
        fail("report", f"report write/readback/seal failed: {exc}")
    return payload


def exact_keys(
    category: str, value: object, expected: set[str], label: str,
) -> dict[str, object]:
    if not isinstance(value, dict):
        fail(category, f"{label}: expected object")
    actual = set(value)
    if actual != expected:
        fail(
            category,
            f"{label}: wrong fields missing={sorted(expected - actual)} "
            f"extra={sorted(actual - expected)}",
        )
    return value


def is_int(value: object, minimum: int = 0) -> bool:
    return isinstance(value, int) and not isinstance(value, bool) and value >= minimum


def nonempty_string(category: str, value: object, label: str) -> str:
    if (
        not isinstance(value, str) or not value.strip() or value != value.strip()
        or any(ord(character) < 32 for character in value)
    ):
        fail(category, f"{label}: expected canonical nonempty string")
    return value


def read_json(path: Path, category: str) -> dict[str, object]:
    try:
        value = strict_json_loads(
            path.read_bytes(), str(path), category=category,
        )
    except (OSError, UnicodeError) as exc:
        fail(category, f"{path}: invalid JSON: {exc}")
    if not isinstance(value, dict):
        fail(category, f"{path}: root must be an object")
    return value


def sha256_file(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def canonical_relative(
    category: str, raw: object, label: str, *, allow_version_template: bool = False,
) -> str:
    value = nonempty_string(category, raw, label)
    if value.startswith(("/", "~")) or "\\" in value:
        fail(category, f"{label}: path must be repository-relative POSIX")
    if any(character in value for character in "\0\r\n\t*?[]"):
        fail(category, f"{label}: path contains control or wildcard syntax")
    path = PurePosixPath(value)
    if value != path.as_posix() or any(part in {"", ".", ".."} for part in path.parts):
        fail(category, f"{label}: noncanonical path {value!r}")
    templates = [part for part in path.parts if "<" in part or ">" in part]
    if templates and (
        not allow_version_template or templates != ["<version>"]
        or path.parts[:3] != ("reports", "v1_0", "rc")
    ):
        fail(category, f"{label}: forbidden path template {value!r}")
    return value


def ancestors(task_id: str, predecessors: dict[str, list[str]]) -> set[str]:
    result: set[str] = set()
    pending = list(predecessors[task_id])
    while pending:
        item = pending.pop()
        if item in result:
            continue
        result.add(item)
        pending.extend(predecessors[item])
    return result


def validate_capabilities(
    graph_tasks: dict[str, dict[str, object]],
    value: dict[str, object] | None = None,
) -> dict[str, dict[str, object]]:
    category = "graph"
    value = value if value is not None else read_json(EXTERNAL_CAPABILITIES, category)
    exact_keys(category, value, CAPABILITY_TOP_FIELDS, "capability authority")
    if value["schema"] != "tetra.v1.external-capabilities.v1":
        fail(category, "external capability schema mismatch")
    if value["missing_default"] != "WAITING_EXTERNAL_CAPABILITY":
        fail(category, "external capability missing-default mismatch")
    if value["secret_rule"] != EXPECTED_CAPABILITY_SECRET_RULE:
        fail(category, "external capability secret rule mismatch")
    if value["dispatch_rule"] != EXPECTED_CAPABILITY_DISPATCH_RULE:
        fail(category, "external capability dispatch rule mismatch")
    rows = value["capabilities"]
    if (
        not isinstance(rows, list)
        or value["capability_count"] != len(EXPECTED_CAPABILITY_IDS)
        or len(rows) != len(EXPECTED_CAPABILITY_IDS)
    ):
        fail(category, "external capability count mismatch")

    by_id: dict[str, dict[str, object]] = {}
    for index, row_value in enumerate(rows):
        row = exact_keys(
            category, row_value, CAPABILITY_FIELDS,
            f"external_capabilities[{index}]",
        )
        capability_id = row["capability_id"]
        if capability_id not in EXPECTED_CAPABILITY_IDS or capability_id in by_id:
            fail(category, f"invalid/duplicate capability ID: {capability_id!r}")
        by_id[capability_id] = row
        for field in (
            "kind", "profile_input", "profile_producer", "dispatch_requirement",
            "lease_mode", "network_destination_set", "freshness",
        ):
            nonempty_string(category, row[field], f"{capability_id}.{field}")
        if row["receipt_schema"] != (
            "docs/contracts/release/external-capability-receipt.v1.schema.json"
        ):
            fail(category, f"{capability_id}: receipt schema mismatch")
        consumers = row["consumers"]
        if (
            not isinstance(consumers, list) or not consumers
            or consumers != sorted(set(consumers))
            or not set(consumers) <= set(graph_tasks)
            or row["probe_task"] not in consumers
        ):
            fail(category, f"{capability_id}: invalid consumer/probe set")
        for field in (
            "receipt_binding", "credential_names", "authorization_classes",
            "invalidation", "failure_codes",
        ):
            items = row[field]
            if (
                not isinstance(items, list)
                or (field != "credential_names" and not items)
                or len(items) != len(set(items))
                or any(not isinstance(item, str) or not item for item in items)
            ):
                fail(category, f"{capability_id}: invalid {field}")
        if any(
            not re.fullmatch(r"[A-Z][A-Z0-9_]*", name)
            for name in row["credential_names"]
        ):
            fail(category, f"{capability_id}: invalid credential name")
        if row["missing_behavior"] not in {
            "WAITING_EXTERNAL_CAPABILITY", "WAITING_EXTERNAL_GATE",
            "PREDICATE_CONDITIONAL",
        }:
            fail(category, f"{capability_id}: invalid missing behavior")
        if (
            row["missing_behavior"] == "PREDICATE_CONDITIONAL"
            and capability_id not in {
                "CAP-LEGAL-AUTHORIZATION-RC-V1",
                "CAP-LEGAL-AUTHORIZATION-FINAL-V1",
            }
        ):
            fail(category, f"{capability_id}: conditional behavior outside legal input")

    if set(by_id) != EXPECTED_CAPABILITY_IDS:
        fail(category, "external capability ID set mismatch")
    native_source = by_id["CAP-NATIVE-SOURCE-CAPTURE-V1"]
    if (
        native_source["probe_task"] != "V1-000A"
        or native_source["consumers"] != ["V1-000A"]
        or native_source["credential_names"] != []
        or native_source["authorization_classes"] != ["external-network-read"]
        or native_source["network_destination_set"] != "native-source-capture-v1"
        or native_source["lease_mode"] != "two_disjoint_single_attempt_leases"
        or "implementation-producer role only" not in native_source["dispatch_requirement"]
        or "no credential" not in native_source["dispatch_requirement"]
    ):
        fail(category, "native source-capture capability confinement mismatch")
    native_hosts = by_id["CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1"]
    if (
        native_hosts["probe_task"] != "V1-000H"
        or native_hosts["consumers"] != ["V1-000B", "V1-000H"]
        or native_hosts["credential_names"] != []
        or native_hosts["authorization_classes"] != ["external-compute-lease"]
        or native_hosts["network_destination_set"]
        != "native-bootstrap-host-pair-v1"
        or native_hosts["lease_mode"] != "two_disjoint_exclusive_host_leases"
        or "implementation-cell-only" not in native_hosts["dispatch_requirement"]
        or "without network or credentials" not in native_hosts["dispatch_requirement"]
    ):
        fail(category, "native host-pair capability confinement mismatch")
    for task_id, task in graph_tasks.items():
        expected = sorted(
            capability_id for capability_id, row in by_id.items()
            if task_id in row["consumers"]
        )
        if task["external_requirements"] != expected:
            fail(category, f"{task_id}: capability consumer closure mismatch")
    return by_id


def validate_split_evidence_rows(
    by_task: dict[str, dict[str, object]],
) -> None:
    category = "graph"
    expected_artifacts = {
        "V1-023A": "reports/v1_0/memory/memrt-v2-contracts.json",
        "V1-023B": "reports/v1_0/memory/memrt-v2-runtime.json",
        "V1-023I": "reports/v1_0/memory/allocator-v2.json",
        "V1-066A": "reports/v1_0/actors/actor-structured-contracts.json",
        "V1-066B": "reports/v1_0/actors/actor-structured-compiler.json",
        "V1-066C": "reports/v1_0/actors/actor-structured-runtime.json",
        "V1-066D": "reports/v1_0/actors/actor-structured-kernel.json",
        "V1-066E": "reports/v1_0/actors/actor-structured-concurrency.json",
    }
    for task_id, expected in expected_artifacts.items():
        row = by_task.get(task_id)
        if not isinstance(row, dict) or row.get("evidence_artifact") != expected:
            fail(category, f"{task_id}: split evidence artifact mismatch")
    if by_task["V1-066E"].get("evidence_class") != "campaign":
        fail(category, "V1-066E must be campaign evidence, not external capability")


def validate_evidence_contracts(
    graph_tasks: dict[str, dict[str, object]],
    value: dict[str, object] | None = None,
    task_io_sha256: str | None = None,
) -> dict[str, dict[str, object]]:
    category = "graph"
    value = value if value is not None else read_json(EVIDENCE_CONTRACTS, category)
    exact_keys(category, value, EVIDENCE_TOP_FIELDS, "evidence authority")
    if value["schema"] != "tetra.v1.roadmap.evidence-contracts.v1":
        fail(category, "evidence contract schema mismatch")
    expected_task_io_sha256 = task_io_sha256 or sha256_file(TASK_IO)
    if value["task_io_sha256"] != expected_task_io_sha256:
        fail(category, "evidence authority task_io_sha256 mismatch")
    for field in ("development_evidence_rule", "independence_rule"):
        nonempty_string(category, value[field], f"evidence_authority.{field}")
    if (
        "never promotion evidence" not in value["development_evidence_rule"]
        or "pairwise-distinct" not in value["independence_rule"]
        or "cannot read a producer verdict" not in value["independence_rule"]
        or "never executes candidate code" not in value["independence_rule"]
    ):
        fail(category, "evidence independence/promotion rule weakened")
    rows = value["contracts"]
    if (
        not isinstance(rows, list) or value["task_count"] != len(graph_tasks)
        or len(rows) != len(graph_tasks)
    ):
        fail(category, "evidence contract count mismatch")
    bootstrap = value["bootstrap_contracts"]
    expected_bootstrap_ids = [f"WK-EXE-{index:02d}" for index in range(1, 7)]
    if (
        value["product_task_count"] != len(graph_tasks)
        or value["bootstrap_task_count"] != 6
        or value["unified_task_count"] != len(graph_tasks) + 6
        or not isinstance(bootstrap, list)
        or len(bootstrap) != 6
    ):
        fail(category, "evidence unified/bootstrap count mismatch")
    for index, raw_bootstrap in enumerate(bootstrap):
        row = exact_keys(
            category, raw_bootstrap, EVIDENCE_BOOTSTRAP_FIELDS,
            f"bootstrap_evidence_contracts[{index}]",
        )
        task_id = expected_bootstrap_ids[index]
        if (
            row["task_id"] != task_id
            or row["id"] != f"EV-{task_id}"
            or row["scope"] != "workflow-bootstrap"
            or row["task_dispatch_id"] != task_id
            or not isinstance(row["claim_ids"], list)
            or not row["claim_ids"]
            or len(row["claim_ids"]) != len(set(row["claim_ids"]))
            or row["evidence_class"] != "workflow-bootstrap"
            or row["capture_producer_command_id"]
            != f"{task_id}.capture_producer.0"
            or row["proof_engine_command_ids"] != [
                f"{task_id}.proof_engine_a.0",
                f"{task_id}.proof_engine_b.0",
            ]
            or row["seal_verifier_command_id"]
            != f"{task_id}.seal_verifier.0"
            or row["failure_behavior"]
            != "reject-before-bootstrap-trust-ready-and-preserve-raw-bytes"
        ):
            fail(category, f"{task_id}: bootstrap evidence binding mismatch")

    by_task: dict[str, dict[str, object]] = {}
    external_capability_tasks = {
        "V1-000A", "V1-000H", "V1-004E", "V1-076D", "V1-076E",
        "V1-111E", "V1-114E",
        "V1-135A", "V1-144A",
    }
    external_publication_tasks = {"V1-135B", "V1-144B"}
    for index, row_value in enumerate(rows):
        task_id_hint = (
            row_value.get("task_id") if isinstance(row_value, dict) else None
        )
        row_fields = EVIDENCE_FIELDS | (
            {"native_prefix_proof_chain"}
            if task_id_hint in NATIVE_PREFIX_TASK_IDS else set()
        )
        row = exact_keys(
            category, row_value, row_fields,
            f"evidence_contracts[{index}]",
        )
        task_id = row["task_id"]
        if task_id not in graph_tasks or task_id in by_task:
            fail(category, f"invalid/duplicate evidence task: {task_id!r}")
        by_task[task_id] = row
        if (
            row["id"] != f"EV-{task_id}"
            or graph_tasks[task_id]["evidence_contract_id"] != row["id"]
            or not isinstance(row["claim_ids"], list)
            or not row["claim_ids"]
            or len(row["claim_ids"]) != len(set(row["claim_ids"]))
        ):
            fail(category, f"{task_id}: evidence identifier/claim mismatch")
        expected_class = "technical"
        if task_id in external_capability_tasks:
            expected_class = "external-capability"
        elif task_id in external_publication_tasks:
            expected_class = "external-publication"
        elif task_id in EXPECTED_CAMPAIGN_EVIDENCE_TASKS:
            expected_class = "campaign"
        if row["evidence_class"] != expected_class:
            fail(category, f"{task_id}: evidence class mismatch")
        artifact = canonical_relative(
            category, row["evidence_artifact"], f"{task_id}.evidence_artifact",
            allow_version_template=True,
        )
        if (
            row["envelope_schema"] != "tetra.release.evidence-envelope.v1"
            or row["raw_input_binding"] != EXPECTED_RAW_INPUT_BINDING
            or row["failure_behavior"] != EXPECTED_EVIDENCE_FAILURE
            or row["promotion_eligible"] is not (task_id in {"V1-131", "V1-141"})
            or row["task_dispatch_id"] != task_id
            or row["path_closure_binding"]
            != "task-io-contract.paths-canonical-sha256"
        ):
            fail(category, f"{task_id}: evidence envelope/invalidation mismatch")
        generated = row["generated_outputs"]
        negatives = row["negative_tests"]
        if (
            not isinstance(generated, list) or artifact not in generated
            or len(generated) != len(set(generated))
            or not isinstance(negatives, list) or not negatives
            or any(not isinstance(item, str) or not item for item in negatives)
        ):
            fail(category, f"{task_id}: generated output/negative closure mismatch")
        axes = row["invalidation_axes"]
        if not isinstance(axes, list) or [
            item.get("axis") if isinstance(item, dict) else None for item in axes
        ] != EXPECTED_EVIDENCE_INVALIDATION_AXES:
            fail(category, f"{task_id}: invalidation axis order/set mismatch")
        for axis_index, axis_value in enumerate(axes):
            axis = exact_keys(
                category, axis_value,
                {"axis", "locator", "digest_source", "not_applicable_reason"},
                f"{task_id}.invalidation_axes[{axis_index}]",
            )
            applicable = axis["not_applicable_reason"] is None
            if applicable is not (
                isinstance(axis["locator"], str)
                and bool(axis["locator"])
                and isinstance(axis["digest_source"], str)
                and bool(axis["digest_source"])
            ):
                fail(category, f"{task_id}: invalidation axis applicability mismatch")
            if not applicable and (
                axis["locator"] is not None or axis["digest_source"] is not None
                or not isinstance(axis["not_applicable_reason"], str)
                or not axis["not_applicable_reason"]
            ):
                fail(category, f"{task_id}: invalidation axis nonclaim mismatch")
        requirements = row["task_specific_requirements"]
        dispatch = row["validator_dispatch"]
        if not isinstance(requirements, list) or not requirements or not isinstance(
            dispatch, dict,
        ):
            fail(category, f"{task_id}: claim-validator dispatch is absent")
        if (
            dispatch.get("dispatch_id") != f"{task_id}/domain-validator"
            or dispatch.get("task_dispatch_id") != task_id
            or dispatch.get("validator_argv_command_id")
            != f"{task_id}.domain_validator.0"
            or dispatch.get("source_package")
            != row["domain_validator"]["source_package"]
        ):
            fail(category, f"{task_id}: validator dispatch binding mismatch")

        role_specs = (
            (
                "producer", PRODUCER_FIELDS, "producer", "producer",
                "frozen-raw-inputs-only", artifact,
            ),
            (
                "domain_validator", DOMAIN_VALIDATOR_FIELDS,
                "domain-validator", "domain_validator",
                "frozen-content-addressed-read-only",
                "scheduler-owned-domain-verdict",
            ),
            (
                "seal_verifier", SEAL_VERIFIER_FIELDS,
                "seal-verifier", "seal_verifier", None,
                "append-only-seal-verdict",
            ),
        )
        packages: set[str] = set()
        binaries: set[str] = set()
        processes: set[str] = set()
        jobs: set[str] = set()
        for field, fields, process_suffix, id_suffix, reads, writes in role_specs:
            role = exact_keys(
                category, row[field], fields, f"{task_id}.{field}",
            )
            source_package = canonical_relative(
                category, role["source_package"], f"{task_id}.{field}.source_package",
            )
            binary = nonempty_string(
                category, role["binary_name"], f"{task_id}.{field}.binary_name",
            )
            if role["command_id"] != f"{task_id}.{id_suffix}.0":
                fail(category, f"{task_id}: {field} command ID mismatch")
            if role["process_identity"] != f"{task_id}/{process_suffix}":
                fail(category, f"{task_id}: {field} process identity mismatch")
            job_prefix = "v1_" + task_id.lower().replace("-", "_")
            if role["ci_job_id"] != f"{job_prefix}_{id_suffix}":
                fail(category, f"{task_id}: {field} CI job identity mismatch")
            if role["writes"] != writes:
                fail(category, f"{task_id}: {field} write authority mismatch")
            if field == "producer" and role["reads"] != reads:
                fail(category, f"{task_id}: producer raw-input rule mismatch")
            if field == "domain_validator" and (
                role["raw_input"] != reads
                or role["producer_verdict_visible"] is not False
            ):
                fail(category, f"{task_id}: domain-validator independence mismatch")
            if field == "seal_verifier" and role["candidate_execution"] is not False:
                fail(category, f"{task_id}: seal verifier executes candidate code")
            packages.add(source_package)
            binaries.add(binary)
            processes.add(role["process_identity"])
            jobs.add(role["ci_job_id"])
        if not all(len(values) == 3 for values in (packages, binaries, processes, jobs)):
            fail(category, f"{task_id}: evidence role independence violation")
    if set(by_task) != set(graph_tasks):
        fail(category, "evidence task closure mismatch")
    validate_split_evidence_rows(by_task)
    validate_text_evidence_claim_partition(by_task)
    return by_task


def validate_text_evidence_claim_partition(
    by_task: dict[str, dict[str, object]],
) -> int:
    category = "graph"
    expected_set = {f"TE-V1-{index:03d}" for index in range(1, 25)}
    seen: list[str] = []
    for task_id, expected in TEXT_EVIDENCE_CLAIMS.items():
        row = by_task.get(task_id)
        if not isinstance(row, dict):
            fail(category, f"{task_id}: missing Surface Text evidence owner")
        claims = row.get("claim_ids")
        if not isinstance(claims, list):
            fail(category, f"{task_id}: invalid Surface Text evidence claims")
        actual = [
            claim for claim in claims
            if isinstance(claim, str) and claim.startswith("TE-V1-")
        ]
        if actual != expected:
            fail(category, f"{task_id}: Surface Text claim ownership mismatch")
        seen.extend(actual)
    unexpected = sorted(
        claim
        for task_id, row in by_task.items()
        if task_id not in TEXT_EVIDENCE_CLAIMS
        for claim in row.get("claim_ids", [])
        if isinstance(claim, str) and claim.startswith("TE-V1-")
    )
    if unexpected:
        fail(category, f"Surface Text claims have unexpected owners: {unexpected}")
    if len(seen) != len(set(seen)) or set(seen) != expected_set:
        fail(category, "Surface Text claim partition is incomplete or duplicated")
    return len(seen)


@dataclass(frozen=True)
class GraphContext:
    value: dict[str, object]
    by_id: dict[str, dict[str, object]]
    predecessors: dict[str, list[str]]
    successors: dict[str, list[str]]
    edge_count: int
    evidence_by_task: dict[str, dict[str, object]]
    capabilities: dict[str, dict[str, object]]


def validate_workflow_edge_projection(
    canonical_value: dict[str, object], workflow_value: dict[str, object],
) -> None:
    """Require the editable graph to own every canonical direct hard edge."""
    category = "graph"
    canonical_tasks = canonical_value.get("tasks")
    workflow_tasks = workflow_value.get("tasks")
    if not isinstance(canonical_tasks, list) or not isinstance(workflow_tasks, list):
        fail(category, "canonical/workflow task lists are required")
    if (
        workflow_value.get("task_count") != len(workflow_tasks)
        or canonical_value.get("task_count") != len(canonical_tasks)
        or len(workflow_tasks) != len(canonical_tasks)
    ):
        fail(category, "workflow/canonical task count mismatch")

    def task_map(rows: list[object], predecessor_field: str) -> dict[str, set[str]]:
        result: dict[str, set[str]] = {}
        for index, value in enumerate(rows):
            if not isinstance(value, dict):
                fail(category, f"edge projection task[{index}] is not an object")
            task_id = value.get("id")
            predecessors = value.get(predecessor_field)
            if (
                not isinstance(task_id, str)
                or not re.fullmatch(r"V1-[0-9]{3}[A-Z]?", task_id)
                or task_id in result
                or not isinstance(predecessors, list)
                or any(not isinstance(item, str) for item in predecessors)
                or len(predecessors) != len(set(predecessors))
            ):
                fail(category, f"invalid edge projection row: {task_id!r}")
            result[task_id] = set(predecessors)
        return result

    canonical = task_map(canonical_tasks, "hard_predecessors")
    workflow = task_map(workflow_tasks, "pred")
    if set(canonical) != set(workflow):
        fail(category, "workflow/canonical task ID set mismatch")
    canonical_edges = {
        (parent, task_id) for task_id, parents in canonical.items() for parent in parents
    }
    workflow_edges = {
        (parent, task_id) for task_id, parents in workflow.items() for parent in parents
    }
    if canonical_edges != workflow_edges:
        fail(
            category,
            "workflow/canonical direct edge mismatch: "
            f"missing={sorted(canonical_edges-workflow_edges)} "
            f"extra={sorted(workflow_edges-canonical_edges)}",
        )
    if len(workflow_edges) != EXPECTED_HARD_PREDECESSOR_EDGES:
        fail(category, f"workflow direct edge count mismatch: {len(workflow_edges)}")


def validate_graph(
    value: dict[str, object],
    *,
    workflow_value: dict[str, object] | None = None,
    capability_value: dict[str, object] | None = None,
    evidence_value: dict[str, object] | None = None,
    task_io_sha256: str | None = None,
    authority_path_exists: Callable[[str], bool] | None = None,
) -> GraphContext:
    category = "graph"
    exact_keys(category, value, GRAPH_TOP_FIELDS, "machine graph")
    if value["schema"] != "tetra.v1.roadmap.task-graph.v1":
        fail(category, "machine graph schema mismatch")
    authority_paths = {
        "evidence_contract_authority": EXPECTED_EVIDENCE_CONTRACT_AUTHORITY,
        "external_capability_authority": EXPECTED_EXTERNAL_CAPABILITY_AUTHORITY,
    }
    for field, expected in authority_paths.items():
        actual = canonical_relative(category, value[field], f"machine graph.{field}")
        if actual != expected:
            fail(category, f"machine graph.{field} mismatch")
        exists = (
            authority_path_exists(actual)
            if authority_path_exists is not None else (ROOT / actual).is_file()
        )
        if not exists:
            fail(category, f"machine graph.{field} does not name an existing file")
    if value["scheduler_states"] != EXPECTED_SCHEDULER_STATES:
        fail(category, "scheduler_states mismatch or reorder")
    if value["selection_algorithm"] != EXPECTED_SELECTION_ALGORITHM:
        fail(category, "selection_algorithm mismatch")
    if value["wait_rule"] != EXPECTED_WAIT_RULE:
        fail(category, "wait_rule mismatch")
    if value["selection_order"] != [
        "execution_epoch", "unified_barrier", "lane_rank", "id",
    ]:
        fail(
            category,
            "selection_order must be execution_epoch,unified_barrier,lane_rank,id",
        )
    if value["max_concurrent_task_worktrees"] != 4:
        fail(category, "max_concurrent_task_worktrees must equal four")
    if value["task_io_authority"] != TASK_IO.relative_to(ROOT).as_posix():
        fail(category, "task_io_authority mismatch")
    if value["coverage_authority"] != COVERAGE.relative_to(ROOT).as_posix():
        fail(category, "coverage_authority mismatch")
    allowlist = value["external_action_allowlist"]
    if (
        not isinstance(allowlist, list)
        or set(allowlist) != EXPECTED_EXTERNAL_ALLOWLIST
        or len(allowlist) != len(EXPECTED_EXTERNAL_ALLOWLIST)
    ):
        fail(category, "external action allowlist mismatch")

    tasks = value["tasks"]
    if (
        not isinstance(tasks, list) or not is_int(value["task_count"], 1)
        or len(tasks) != value["task_count"]
    ):
        fail(category, "machine graph task_count mismatch")
    by_id: dict[str, dict[str, object]] = {}
    lane_to_rank: dict[str, int] = {}
    rank_to_lane: dict[int, str] = {}
    for index, raw_value in enumerate(tasks):
        raw = exact_keys(category, raw_value, GRAPH_TASK_FIELDS, f"task[{index}]")
        task_id = raw["id"]
        if not isinstance(task_id, str) or not re.fullmatch(r"V1-[0-9]{3}[A-Z]?", task_id):
            fail(category, f"invalid task ID: {task_id!r}")
        if task_id in by_id:
            fail(category, f"duplicate task ID: {task_id}")
        by_id[task_id] = raw
        if (
            not isinstance(raw["phase"], str)
            or not re.fullmatch(r"R(?:[0-9]|1[0-2])", raw["phase"])
        ):
            fail(category, f"{task_id}: invalid phase")
        nonempty_string(category, raw["title"], f"{task_id}.title")
        if not is_int(raw["barrier"]):
            fail(category, f"{task_id}: invalid barrier")
        lane = nonempty_string(category, raw["lane"], f"{task_id}.lane")
        if not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", lane):
            fail(category, f"{task_id}: invalid lane")
        rank = raw["lane_rank"]
        if not is_int(rank):
            fail(category, f"{task_id}: invalid lane_rank")
        if lane in lane_to_rank and lane_to_rank[lane] != rank:
            fail(category, f"{task_id}: lane has multiple ranks")
        if rank in rank_to_lane and rank_to_lane[rank] != lane:
            fail(category, f"{task_id}: lane_rank shared by different lanes")
        lane_to_rank[lane] = rank
        rank_to_lane[rank] = lane
        if raw["io_contract_id"] != f"IO-{task_id}":
            fail(category, f"{task_id}: I/O contract identifier mismatch")
        if raw["evidence_contract_id"] != f"EV-{task_id}":
            fail(category, f"{task_id}: evidence contract identifier mismatch")
        requirements = raw["external_requirements"]
        if (
            not isinstance(requirements, list)
            or requirements != sorted(set(requirements))
        ):
            fail(category, f"{task_id}: invalid external requirements")
        decisions = raw["decisions"]
        if (
            not isinstance(decisions, list) or not decisions
            or len(decisions) != len(set(decisions))
            or not set(decisions) <= GRAPH_DECISIONS
        ):
            fail(category, f"{task_id}: invalid decision set")
        for field in ("hard_predecessors", "required_outcomes", "next_tasks"):
            if not isinstance(raw[field], list):
                fail(category, f"{task_id}: {field} must be a list")
        if raw["external_gate"] is not None and raw["external_gate"] not in {
            "A7-RC", "A7-FINAL",
        }:
            fail(category, f"{task_id}: nonallowlisted external gate")

    if REMOVED_MONOLITH_TASK_IDS & set(by_id):
        fail(category, "removed monolithic task ID remains in graph")
    for task_id, expected in EXPECTED_SPLIT_DIRECT_PREDECESSORS.items():
        if task_id not in by_id or set(by_id[task_id]["hard_predecessors"]) != expected:
            fail(category, f"{task_id}: split/materialized direct predecessor mismatch")
    parallel_actor_rows = [by_id[task_id] for task_id in ("V1-066B", "V1-066C", "V1-066D")]
    if (
        len({row["barrier"] for row in parallel_actor_rows}) != 1
        or len({row["lane"] for row in parallel_actor_rows}) != 3
    ):
        fail(category, "V1-066B/C/D must share one barrier and have distinct lanes")
    workflow = (
        workflow_value
        if workflow_value is not None else read_json(WORKFLOW_GRAPH, category)
    )
    validate_workflow_edge_projection(value, workflow)

    lane_order = value["lane_order"]
    if (
        not isinstance(lane_order, list)
        or not all(isinstance(lane, str) and lane for lane in lane_order)
        or len(lane_order) != len(set(lane_order))
        or set(lane_order) != set(lane_to_rank)
    ):
        fail(category, "lane_order must be a closed unique lane array")
    expected_lane_ranks = {
        lane: index for index, lane in enumerate(lane_order)
    }
    if lane_to_rank != expected_lane_ranks:
        fail(category, "lane ranks do not match explicit lane_order authority")
    lane_order_sha256 = hashlib.sha256(
        json.dumps(lane_order, separators=(",", ":")).encode("utf-8")
    ).hexdigest()
    if (
        value["lane_order_sha256"] != lane_order_sha256
        or lane_order_sha256
        != "84ab162022cdf310c2711af7f801965a76acc0b06e2495c2a16b087cd91ed3b2"
    ):
        fail(category, "lane_order digest is not the adjudicated authority")
    if set().union(*(set(row["decisions"]) for row in tasks)) != GRAPH_DECISIONS:
        fail(category, "graph does not consume every main/child decision")
    capabilities = validate_capabilities(by_id, capability_value)
    evidence_by_task = validate_evidence_contracts(
        by_id, evidence_value, task_io_sha256,
    )

    predecessors: dict[str, list[str]] = {}
    successors: dict[str, list[str]] = defaultdict(list)
    edge_count = 0
    phase_rank = {f"R{index}": index for index in range(13)}
    for task_id, row in by_id.items():
        pred = row["hard_predecessors"]
        if (
            any(not isinstance(item, str) for item in pred)
            or len(pred) != len(set(pred)) or task_id in pred
        ):
            fail(category, f"{task_id}: invalid/duplicate/self predecessor")
        missing = sorted(set(pred) - set(by_id))
        if missing:
            fail(category, f"{task_id}: missing predecessors {missing}")
        for parent in pred:
            if by_id[parent]["barrier"] >= row["barrier"]:
                fail(category, f"forward barrier violation: {parent} -> {task_id}")
            if phase_rank[by_id[parent]["phase"]] > phase_rank[row["phase"]]:
                fail(category, f"backward phase violation: {parent} -> {task_id}")
            successors[parent].append(task_id)
            edge_count += 1
        predecessors[task_id] = list(pred)

    indegree = {task_id: len(pred) for task_id, pred in predecessors.items()}
    order_key = lambda item: (
        by_id[item]["barrier"], by_id[item]["lane_rank"], item,
    )
    ready = sorted(
        (task_id for task_id, degree in indegree.items() if degree == 0),
        key=order_key,
    )
    visited: list[str] = []
    while ready:
        task_id = ready.pop(0)
        visited.append(task_id)
        for child in successors[task_id]:
            indegree[child] -= 1
            if indegree[child] == 0:
                ready.append(child)
        ready.sort(key=order_key)
    if len(visited) != len(by_id):
        fail(category, "machine graph contains a cycle")
    if edge_count != EXPECTED_HARD_PREDECESSOR_EDGES:
        fail(category, f"hard predecessor edge count mismatch: {edge_count}")
    for ancestor_id, descendant_id in sorted(EXPECTED_CRITICAL_ANCESTRY):
        if ancestor_id not in ancestors(descendant_id, predecessors):
            fail(
                category,
                "critical architecture ancestry missing: "
                f"{ancestor_id} -> {descendant_id}",
            )
    sources = sorted(task_id for task_id, pred in predecessors.items() if not pred)
    sinks = sorted(task_id for task_id in by_id if not successors[task_id])
    if sources != ["V1-000A"] or sinks != ["V1-146"]:
        fail(category, f"source/sink mismatch: sources={sources} sinks={sinks}")

    conditional = value["conditional_edges"]
    if not isinstance(conditional, list):
        fail(category, "conditional_edges must be a list")
    conditional_rows: set[tuple[str, str, str]] = set()
    for index, edge_value in enumerate(conditional):
        edge = exact_keys(
            category, edge_value, {"from", "outcome", "to"},
            f"conditional_edges[{index}]",
        )
        row = (edge["from"], edge["outcome"], edge["to"])
        if any(not isinstance(item, str) for item in row):
            fail(category, "conditional edge values must be strings")
        conditional_rows.add(row)
    if (
        len(conditional_rows) != len(conditional)
        or conditional_rows != EXPECTED_CONDITIONAL_EDGES
    ):
        fail(category, "conditional publication/RC edges mismatch")

    incoming: dict[str, set[tuple[str, str]]] = defaultdict(set)
    edge_outcomes: dict[tuple[str, str], str] = {}
    for source, outcome, target in conditional_rows:
        if source not in by_id or target not in by_id:
            fail(category, "conditional endpoint absent")
        if source not in predecessors[target]:
            fail(category, f"conditional edge is not hard: {source}->{target}")
        incoming[target].add((source, outcome))
        edge_outcomes[(source, target)] = outcome

    for task_id, row in by_id.items():
        required: set[tuple[str, str]] = set()
        for index, item_value in enumerate(row["required_outcomes"]):
            item = exact_keys(
                category, item_value, {"from", "outcome"},
                f"{task_id}.required_outcomes[{index}]",
            )
            pair = (item["from"], item["outcome"])
            if any(not isinstance(value, str) for value in pair):
                fail(category, f"{task_id}: invalid required outcome")
            required.add(pair)
        if (
            len(required) != len(row["required_outcomes"])
            or required != incoming[task_id]
        ):
            fail(category, f"{task_id}: required outcomes diverge")

        expected_next = {
            (child, edge_outcomes.get((task_id, child), "DONE"))
            for child in successors[task_id]
        }
        actual_next: set[tuple[str, str]] = set()
        for index, item_value in enumerate(row["next_tasks"]):
            item = exact_keys(
                category, item_value, {"task", "outcome"},
                f"{task_id}.next_tasks[{index}]",
            )
            pair = (item["task"], item["outcome"])
            if any(not isinstance(value, str) for value in pair):
                fail(category, f"{task_id}: invalid next-task row")
            actual_next.add(pair)
        if len(actual_next) != len(row["next_tasks"]) or actual_next != expected_next:
            fail(category, f"{task_id}: next_tasks diverge from successors")
        if row["external_gate"] != EXPECTED_EXTERNAL_GATES.get(task_id):
            fail(category, f"{task_id}: external gate placement mismatch")

    iteration = exact_keys(
        category, value["iteration_contract"],
        {
            "template_tasks", "epoch_key", "next_rc_outcome", "next_rc_rule",
            "no_go_rule", "cycle_model",
        },
        "iteration_contract",
    )
    if iteration["template_tasks"] != [
        "V1-130", "V1-131", "V1-132", "V1-133", "V1-134",
        "V1-135A", "V1-135B", "V1-136",
    ]:
        fail(category, "iteration template tasks mismatch")
    if iteration["epoch_key"] != [
        "candidate_source_sha", "version", "rc_number", "attempt",
    ]:
        fail(category, "iteration epoch key mismatch")
    if iteration["next_rc_outcome"] != "NEXT_RC_REQUIRED":
        fail(category, "RC epoch outcome mismatch")
    for field in ("next_rc_rule", "no_go_rule", "cycle_model"):
        nonempty_string(category, iteration[field], f"iteration_contract.{field}")
    if (
        "A7_RC_NO_GO" not in iteration["no_go_rule"]
        or "A7_FINAL_NO_GO" not in iteration["no_go_rule"]
        or "zero writes" not in iteration["no_go_rule"]
    ):
        fail(category, "NO_GO fail-closed rule missing")
    if "never adds a back edge" not in iteration["cycle_model"]:
        fail(category, "iteration model permits a static back edge")
    return GraphContext(
        value, by_id, predecessors, dict(successors), edge_count,
        evidence_by_task, capabilities,
    )


@dataclass(frozen=True)
class IOContext:
    value: dict[str, object]
    by_id: dict[str, dict[str, object]]


def validate_io_container(
    graph: GraphContext,
    value: dict[str, object],
    *,
    graph_sha256: str | None = None,
) -> IOContext:
    category = "io"
    exact_keys(category, value, IO_TOP_FIELDS, "task I/O authority")
    if value["schema"] != "tetra.v1.roadmap.task-io.v1":
        fail(category, "task I/O schema mismatch")
    expected_graph_sha256 = graph_sha256 or sha256_file(GRAPH)
    if value["graph_sha256"] != expected_graph_sha256:
        fail(category, "task I/O graph_sha256 mismatch")
    if value["path_roles"] != [
        "existing_read", "existing_modify", "new", "generated", "external",
        "external_effect",
    ]:
        fail(category, "task I/O path role registry mismatch")
    bootstrap_rows = value["bootstrap_tasks"]
    expected_bootstrap_ids = [f"WK-EXE-{index:02d}" for index in range(1, 7)]
    if (
        value["product_task_count"] != len(graph.by_id)
        or value["bootstrap_task_count"] != 6
        or value["unified_task_count"] != len(graph.by_id) + 6
        or not isinstance(bootstrap_rows, list)
        or len(bootstrap_rows) != 6
    ):
        fail(category, "task I/O unified/bootstrap count mismatch")
    for index, raw_bootstrap in enumerate(bootstrap_rows):
        row = exact_keys(
            category, raw_bootstrap, IO_BOOTSTRAP_TASK_FIELDS,
            f"bootstrap_task_io[{index}]",
        )
        task_id = expected_bootstrap_ids[index]
        if (
            row["task_id"] != task_id
            or row["id"] != f"IO-{task_id}"
            or row["scope"] != "workflow-bootstrap"
            or row["cwd"] != "${TETRA_BOOTSTRAP_WORKTREE}"
            or row["locks"]
            != ["lane:workflow-bootstrap", "workflow-bootstrap-single-writer"]
            or not isinstance(row["proof_ownership"], dict)
            or not isinstance(row["next_task_rule"], str)
            or not row["next_task_rule"]
        ):
            fail(category, f"{task_id}: bootstrap task-I/O binding mismatch")
        validate_command_output_edges(row, task_id)
    rows = value["tasks"]
    if (
        not isinstance(rows, list) or value["task_count"] != len(graph.by_id)
        or len(rows) != len(graph.by_id)
    ):
        fail(category, "task I/O task_count mismatch")
    by_id: dict[str, dict[str, object]] = {}
    for index, row_value in enumerate(rows):
        row = exact_keys(category, row_value, IO_TASK_FIELDS, f"task_io[{index}]")
        task_id = row["task_id"]
        if task_id not in graph.by_id or task_id in by_id:
            fail(category, f"task I/O invalid/duplicate ID: {task_id!r}")
        if (
            row["id"] != f"IO-{task_id}"
            or graph.by_id[task_id]["io_contract_id"] != row["id"]
        ):
            fail(category, f"{task_id}: task I/O identifier mismatch")
        by_id[task_id] = row
        if row["cwd"] != WORKTREE_TEMPLATE:
            fail(category, f"{task_id}: cwd must be disposable task worktree")
        if not isinstance(row["paths"], list) or not row["paths"]:
            fail(category, f"{task_id}: empty path authority")
        if not isinstance(row["commands"], list) or not row["commands"]:
            fail(category, f"{task_id}: empty command authority")
        validate_command_output_edges(row, task_id)
        if (
            not isinstance(row["locks"], list) or not row["locks"]
            or len(row["locks"]) != len(set(row["locks"]))
            or row["locks"] != sorted(row["locks"])
        ):
            fail(category, f"{task_id}: invalid/duplicate/unsorted locks")
        expected_locks = {"lane:" + graph.by_id[task_id]["lane"]}
        expected_locks.update(
            "capability:" + requirement
            for requirement in graph.by_id[task_id]["external_requirements"]
        )
        if task_id in {"V1-000", "V1-010"}:
            expected_locks.add("git-worktree-registry")
        if task_id in {"V1-130", "V1-140"}:
            expected_locks.add("version-identity")
        if task_id in {"V1-135B", "V1-144B"}:
            expected_locks.add("external-publication")
        if set(row["locks"]) != expected_locks:
            fail(category, f"{task_id}: lock set mismatch")
    if set(by_id) != set(graph.by_id):
        fail(category, "task I/O IDs mismatch")
    cohorts = value["parallel_cohorts"]
    if not isinstance(cohorts, list) or len(cohorts) != 1:
        fail(category, "task I/O must contain the one frozen parallel cohort")
    cohort = exact_keys(
        category, cohorts[0], PARALLEL_COHORT_FIELDS,
        "parallel_cohorts[0]",
    )
    expected_members = ["V1-066B", "V1-066C", "V1-066D"]
    if cohort != {
        "id": "ACTOR-P05-BCD-V1",
        "base_task": "V1-066A",
        "members": expected_members,
        "merge_order": expected_members,
        "integrator": "V1-066E",
        "member_base_policy": "EXACT_COMMON_BASE",
        "child_reseal_policy": "FORBIDDEN_AFTER_SIBLING_MERGE",
    }:
        fail(category, "Actor P05 parallel cohort contract mismatch")
    if any(
        graph.predecessors[member] != ["V1-066A"]
        for member in expected_members
    ) or graph.predecessors["V1-066E"] != expected_members:
        fail(category, "Actor P05 cohort topology mismatch")
    for field in ("execution_model", "path_rule", "lock_rule"):
        nonempty_string(category, value[field], f"task_io.{field}")
    validate_native_actor_io_joins(by_id)
    return IOContext(value, by_id)


def validate_native_actor_io_joins(
    by_id: dict[str, dict[str, object]],
) -> None:
    """Recompute native-prefix and Actor direct joins from task-I/O rows."""
    category = "io"
    actor_registry_rows = tuple(
        ACTOR_REPORT_ROOT + relative for relative in ACTOR_PREFINAL_REPORTS
    )
    actor_registry_producers = dict(zip(
        actor_registry_rows, ACTOR_PREFINAL_PRODUCERS, strict=True,
    ))
    actor_order_digest = hashlib.sha256(
        b"tetra.v1.actor-report-registry-order.v1\0"
        + b"\0".join(relative.encode("utf-8") for relative in actor_registry_rows)
    ).hexdigest()
    if actor_order_digest != ACTOR_REPORT_REGISTRY_ORDER_SHA256:
        fail(category, "Actor report registry canonical order digest mismatch")
    if tuple(actor_registry_producers) != actor_registry_rows:
        fail(category, "Actor report registry producer-map order mismatch")
    if (
        actor_registry_rows[8]
        != "reports/v1_0/actors/actor-terminal-proof.json"
        or actor_registry_producers[actor_registry_rows[8]] != "V1-068T"
    ):
        fail(category, "Actor terminal proof is not V1-068T-owned registry row 9")

    def path_map(task_id: str) -> dict[str, dict[str, object]]:
        task = by_id.get(task_id)
        paths = None if task is None else task.get("paths")
        if not isinstance(paths, list):
            fail(category, f"{task_id}: path authority is absent")
        result: dict[str, dict[str, object]] = {}
        for raw in paths:
            if not isinstance(raw, dict) or not isinstance(raw.get("locator"), str):
                fail(category, f"{task_id}: malformed path authority row")
            locator = str(raw["locator"])
            if locator in result:
                fail(category, f"{task_id}: duplicate path authority {locator}")
            result[locator] = raw
        return result

    prefix = ("V1-000A", "V1-000H", "V1-000B", "V1-000")
    prefix_text = json.dumps(
        [by_id[task_id] for task_id in prefix], sort_keys=True,
        separators=(",", ":"),
    )
    if "source-lock.v1" in prefix_text or "toolchain-lock.v1" in prefix_text:
        fail(category, "native prefix retained a lock-v1 locator or command")
    required_native_outputs = {
        "V1-000A": {
            "docs/contracts/release/native-bootstrap-source-lock.v2.schema.json",
            "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
        },
        "V1-000": {
            "docs/contracts/release/toolchain-lock.v2.schema.json",
            "docs/release/v1_0/toolchain-lock.v2.json",
        },
    }
    for task_id, locators in required_native_outputs.items():
        paths = path_map(task_id)
        for locator in locators:
            row = paths.get(locator)
            if (
                row is None
                or row.get("output_owner") != task_id
                or row.get("producer") != task_id
                or row.get("access") not in {"write", "read_write"}
            ):
                fail(category, f"{task_id}: lock-v2 output authority missing: {locator}")

    terminal = set(ACTOR_TERMINAL_RUNTIME_LOCATORS)
    static_and_d24 = {
        "reports/v1_0/actors/actor-runtime-integrated.json": "V1-068",
        "reports/v1_0/actors/actor-remote-executable-closure.json": "V1-073E",
    }
    actor_required: dict[str, dict[str, str]] = {
        "V1-078": {
            **{locator: "V1-068T" for locator in terminal},
            **static_and_d24,
        },
        "V1-080": {
            **{locator: "V1-068T" for locator in terminal},
            **static_and_d24,
        },
        "V1-085": {
            **actor_registry_producers,
            **{locator: "V1-068T" for locator in terminal},
            "reports/v1_0/actors/surface-actor-integration.json": "V1-078",
            "reports/v1_0/actors/flagship-native-app.json": "V1-080",
            "reports/v1_0/actors/linux-x64-cet-product-closure.json": "V1-084H",
        },
        "V1-086": {
            **actor_registry_producers,
            "docs/contracts/actors/actor-report-registry.v1.json": "V1-060",
        },
    }
    for task_id, required in actor_required.items():
        paths = path_map(task_id)
        for locator, producer in required.items():
            row = paths.get(locator)
            if (
                row is None
                or row.get("access") != "read"
                or row.get("producer") != producer
                or row.get("producer_closure") != [producer]
            ):
                fail(
                    category,
                    f"{task_id}: direct Actor join mismatch: {producer}:{locator}",
                )
    registry_set = set(actor_registry_rows)
    for task_id in ("V1-085", "V1-086"):
        paths = by_id[task_id]["paths"]
        ordered = tuple(
            str(row["locator"])
            for row in paths
            if isinstance(row, dict) and row.get("locator") in registry_set
        )
        if ordered != actor_registry_rows:
            fail(category, f"{task_id}: Actor report registry order mismatch")
        registry = path_map(task_id).get(
            "docs/contracts/actors/actor-report-registry.v1.json"
        )
        if (
            registry is None
            or registry.get("access") != "read"
            or registry.get("producer") != "V1-060"
            or registry.get("producer_closure") != ["V1-060"]
        ):
            fail(category, f"{task_id}: Actor registry authority input mismatch")


def validate_paths(
    graph: GraphContext,
    io: IOContext,
    *,
    path_exists: Callable[[str], bool] | None = None,
    actor_manifest_value: dict[str, object] | None = None,
    actor_manifest_sha256: str | None = None,
    realized_new_outputs: set[tuple[str, str]] | None = None,
) -> dict[str, int]:
    category = "io"
    owner_by_path: dict[str, tuple[str, str, str]] = {}
    generated_reads: list[tuple[str, str, str, str, str]] = []
    # ``validate_io_container`` has already required the closed, ordered six-row
    # bootstrap registry.  The product graph deliberately contains only V1-* task
    # nodes, so bootstrap producer principals must come from the unified I/O
    # authority rather than being guessed from the product graph.
    bootstrap_ids = {
        row.get("task_id")
        for row in io.value.get("bootstrap_tasks", [])
        if isinstance(row, dict)
    }
    if bootstrap_ids != {
        f"WK-EXE-{index:02d}" for index in range(1, 7)
    }:
        fail(category, "I/O validation lacks the exact bootstrap producer set")

    def is_ancestor(ancestor: str, task_id: str) -> bool:
        pending = list(graph.predecessors[task_id])
        seen: set[str] = set()
        while pending:
            current = pending.pop()
            if current == ancestor:
                return True
            if current not in seen:
                seen.add(current)
                pending.extend(graph.predecessors[current])
        return False

    def is_upstream_producer(producer: str, task_id: str) -> bool:
        if producer in graph.by_id:
            return is_ancestor(producer, task_id)
        if producer in bootstrap_ids:
            return (
                task_id in NATIVE_PREFIX_TASK_IDS
                or is_ancestor("V1-000", task_id)
            )
        return False

    def register_writer(
        path: str, task_id: str, scope: str, digest_rule: str,
    ) -> None:
        """Advance one logical path only along the product hard-DAG.

        A path may intentionally be written by several tasks.  Treating every
        later writer as a duplicate loses the producer-closure semantics that
        make those mutations deterministic.  The previous writer must be a
        hard ancestor and the digest shape may never change in-flight.
        """
        prior = owner_by_path.get(path)
        if prior is not None and prior[0] != task_id:
            if not is_ancestor(prior[0], task_id):
                fail(
                    category,
                    f"concurrent/non-ancestor writers {path}: "
                    f"{prior[0]}, {task_id}",
                )
            if prior[1:] != (scope, digest_rule):
                fail(category, f"writer scope/digest drift: {path}")
        owner_by_path[path] = (task_id, scope, digest_rule)

    # Bootstrap tasks are outside the product DAG by design, but they are real
    # typed producers for V1-000 and its descendants.  Validate their path ABI
    # before admitting any product read, then seed the exact output-owner map.
    # This keeps the workflow lane separate without treating its generated
    # executables as ambient authority.
    bootstrap_order = [f"WK-EXE-{index:02d}" for index in range(1, 7)]
    bootstrap_rank = {
        task_id: index for index, task_id in enumerate(bootstrap_order)
    }
    bootstrap_by_id = {
        str(row["task_id"]): row
        for row in io.value["bootstrap_tasks"]
    }
    for task_id in bootstrap_order:
        task = bootstrap_by_id[task_id]
        seen_bootstrap_paths: set[str] = set()
        for index, path_value in enumerate(task["paths"]):
            row = exact_keys(
                category, path_value, PATH_FIELDS,
                f"{task_id}.paths[{index}]",
            )
            path = canonical_relative(
                category, row["locator"], f"{task_id}.locator",
            )
            if path in seen_bootstrap_paths:
                fail(category, f"{task_id}: duplicate bootstrap path: {path}")
            seen_bootstrap_paths.add(path)
            scope = row["scope"]
            expected_kind = "file" if scope == "exact" else "directory"
            expected_digest = (
                "sha256-exact-bytes"
                if scope == "exact" else "canonical-tree-sha256"
            )
            if (
                scope not in {"exact", "recursive"}
                or row["kind"] != expected_kind
                or row["digest_rule"] != expected_digest
            ):
                fail(category, f"{task_id}: bootstrap path kind/digest mismatch")
            closure = row["producer_closure"]
            if (
                not isinstance(closure, list)
                or not closure
                or len(closure) != len(set(closure))
                or not set(closure) <= bootstrap_ids | {"roadmap-static-authority"}
            ):
                fail(category, f"{task_id}: invalid bootstrap producer closure")
            for principal in set(closure) & bootstrap_ids:
                if (
                    principal != task_id
                    and bootstrap_rank[principal] >= bootstrap_rank[task_id]
                ):
                    fail(category, f"{task_id}: non-predecessor bootstrap principal")
            role = row["role"]
            access = row["access"]
            if role == "existing_read":
                exists = (
                    path_exists(path)
                    if path_exists is not None else (ROOT / path).exists()
                )
                if (
                    access != "read"
                    or row["producer"] != "roadmap-static-authority"
                    or row["baseline_producer"] != "roadmap-static-authority"
                    or row["output_owner"] is not None
                    or closure != ["roadmap-static-authority"]
                    or row["baseline_state"] != "must_exist"
                    or not exists
                ):
                    fail(category, f"{task_id}: malformed bootstrap authority read")
            elif role == "new":
                if (
                    access != "write"
                    or row["producer"] != task_id
                    or row["baseline_producer"] is not None
                    or row["output_owner"] != task_id
                    or closure != [task_id]
                    or row["baseline_state"] != "must_be_absent"
                ):
                    fail(category, f"{task_id}: malformed bootstrap new output")
                if path in owner_by_path:
                    fail(category, f"{task_id}: duplicate bootstrap output owner: {path}")
                owner_by_path[path] = (task_id, scope, expected_digest)
            elif role == "generated":
                producer = row["producer"]
                baseline = row["baseline_producer"]
                if access == "write":
                    if (
                        producer != task_id
                        or baseline != task_id
                        or row["output_owner"] != task_id
                        or closure != [task_id]
                        or row["baseline_state"] != "producer_owned"
                    ):
                        fail(category, f"{task_id}: malformed bootstrap generated output")
                    if path in owner_by_path:
                        fail(category, f"{task_id}: duplicate bootstrap output owner: {path}")
                    owner_by_path[path] = (task_id, scope, expected_digest)
                elif access == "read":
                    if (
                        producer not in bootstrap_ids
                        or baseline not in bootstrap_ids
                        or bootstrap_rank[producer] >= bootstrap_rank[task_id]
                        or bootstrap_rank[baseline] >= bootstrap_rank[task_id]
                        or producer not in closure
                        or baseline not in closure
                        or row["output_owner"] is not None
                        or row["baseline_state"] != "producer_owned"
                    ):
                        fail(category, f"{task_id}: malformed bootstrap generated read")
                else:
                    fail(category, f"{task_id}: invalid bootstrap generated access")
            else:
                fail(category, f"{task_id}: unsupported bootstrap path role")

    for task_id, task in io.by_id.items():
        seen: set[str] = set()
        for index, path_value in enumerate(task["paths"]):
            if task_id == "V1-090" and path_value.get("locator") in {"t", "tetra"}:
                # Immutable V1 contains one parser residue absent from the
                # authored task detail. The active successor removes it.
                continue
            row = exact_keys(
                category, path_value, PATH_FIELDS, f"{task_id}.paths[{index}]",
            )
            role, scope, access = row["role"], row["scope"], row["access"]
            if role not in {
                "existing_read", "existing_modify", "new", "generated",
                "external", "external_effect",
            }:
                fail(category, f"{task_id}: invalid path role")
            if scope not in {"exact", "recursive"}:
                fail(category, f"{task_id}: invalid path scope")
            if access not in {"read", "write", "read_write"}:
                fail(category, f"{task_id}: invalid path access")
            if task_id in {"V1-066B", "V1-066C", "V1-066D"}:
                if access in {"write", "read_write"} and scope != "exact":
                    fail(
                        category,
                        f"{task_id}: Actor cohort writes must be explicit exact paths",
                    )
                if access == "read" and row["output_owner"] is not None:
                    fail(
                        category,
                        f"{task_id}: Actor cohort read cannot acquire output ownership",
                    )
            expected_kind = "external" if role in {
                "external", "external_effect",
            } else (
                "file" if scope == "exact" else "directory"
            )
            if row["kind"] != expected_kind:
                fail(category, f"{task_id}: path kind/scope mismatch")
            closure = row["producer_closure"]
            if (
                not isinstance(closure, list) or not closure
                or len(closure) != len(set(closure))
                or any(not isinstance(item, str) or not item for item in closure)
            ):
                fail(category, f"{task_id}: invalid producer closure")
            required_closure = {
                item for item in (
                    row["producer"], row["baseline_producer"], row["output_owner"],
                ) if item is not None
            }
            if not required_closure <= set(closure):
                fail(category, f"{task_id}: producer closure omits an owner")
            allowed_closure = set(graph.by_id) | bootstrap_ids | {
                "authority-baseline", *graph.capabilities,
            }
            if not set(closure) <= allowed_closure:
                fail(category, f"{task_id}: producer closure has unknown principal")
            for producer_id in set(closure) & set(graph.by_id) - {task_id}:
                if not is_ancestor(producer_id, task_id):
                    fail(category, f"{task_id}: non-ancestor in producer closure")
            if role == "external":
                path = nonempty_string(
                    category, row["locator"], f"{task_id}.locator",
                )
                if (
                    path not in graph.capabilities
                    or row["producer"] != path
                    or row["baseline_producer"] != path
                    or row["output_owner"] is not None
                    or scope != "exact" or access != "read"
                    or row["baseline_state"] != "capability_registry"
                    or row["digest_rule"] != "capability-receipt-sha256"
                ):
                    fail(category, f"{task_id}: malformed external path row")
            elif role == "external_effect":
                path = nonempty_string(
                    category, row["locator"], f"{task_id}.locator",
                )
                if (
                    task_id not in {"V1-135B", "V1-144B"}
                    or not path.startswith("publication-effect://")
                    or row["producer"] != task_id
                    or row["baseline_producer"] is not None
                    or row["output_owner"] != task_id
                    or row["producer_closure"] != [task_id]
                    or scope != "exact" or access != "write"
                    or row["baseline_state"]
                    != "must_be_absent_before_authenticated_external_commit"
                    or row["digest_rule"] != "remote-receipt-sha256"
                ):
                    fail(category, f"{task_id}: malformed external effect row")
            else:
                path = canonical_relative(
                    category, row["locator"], f"{task_id}.locator",
                    allow_version_template=True,
                )
                exists = (
                    path_exists(path)
                    if path_exists is not None else (ROOT / path).exists()
                )
                expected_digest = (
                    "sha256-exact-bytes" if scope == "exact"
                    else "canonical-tree-sha256"
                )
                if row["digest_rule"] != expected_digest:
                    fail(category, f"{task_id}: path digest rule mismatch: {path}")
                if role in {"existing_read", "existing_modify"}:
                    expected_access = (
                        "read" if role == "existing_read" else "read_write"
                    )
                    baseline_state = row["baseline_state"]
                    imported = baseline_state == "must_exist_from_predecessor"
                    closure_bound = baseline_state == "must_exist_with_producer_closure"
                    if imported:
                        if (
                            role != "existing_modify"
                            or access != "read_write"
                            or row["producer"] != row["baseline_producer"]
                            or row["baseline_producer"] not in graph.by_id
                            or not is_ancestor(row["baseline_producer"], task_id)
                            or row["output_owner"] != task_id
                        ):
                            fail(category, f"{task_id}: malformed imported path: {path}")
                        register_writer(path, task_id, scope, row["digest_rule"])
                    elif closure_bound:
                        producer = row["producer"]
                        if (
                            access != expected_access
                            or row["baseline_producer"] != "authority-baseline"
                            or "authority-baseline" not in closure
                            or producer not in closure
                            or producer != "authority-baseline"
                            and producer != task_id
                            and not is_ancestor(producer, task_id)
                            or row["output_owner"]
                            != (task_id if role == "existing_modify" else None)
                        ):
                            fail(
                                category,
                                f"{task_id}: malformed closure-bound path: {path}",
                            )
                        if not exists:
                            fail(category, f"{task_id}: existing path absent: {path}")
                        if role == "existing_modify":
                            if task_id not in closure:
                                fail(category, f"{task_id}: writer omitted from closure: {path}")
                    else:
                        if (
                            access != expected_access
                            or row["producer"] != "authority-baseline"
                            or row["baseline_producer"] != "authority-baseline"
                            or row["baseline_state"] != "must_exist"
                            or row["output_owner"]
                            != (task_id if role == "existing_modify" else None)
                        ):
                            fail(category, f"{task_id}: malformed existing path: {path}")
                        if not exists:
                            fail(category, f"{task_id}: existing path absent: {path}")
                        if role == "existing_modify":
                            if task_id not in closure:
                                fail(category, f"{task_id}: writer omitted from closure: {path}")
                elif role == "new":
                    if (
                        row["producer"] != task_id
                        or row["baseline_producer"] is not None
                        or row["output_owner"] != task_id
                        or access != "write"
                        or row["baseline_state"] != "must_be_absent"
                    ):
                        fail(category, f"{task_id}: malformed new output: {path}")
                    if (
                        "<version>" not in path
                        and exists
                        and (task_id, path) not in (realized_new_outputs or set())
                    ):
                        fail(category, f"{task_id}: new output already exists: {path}")
                    register_writer(path, task_id, scope, row["digest_rule"])
                elif role == "generated":
                    baseline_state = row["baseline_state"]
                    producer = row["producer"]
                    baseline_producer = row["baseline_producer"]
                    known_producers = set(graph.by_id) | bootstrap_ids
                    if (
                        producer not in known_producers
                        or baseline_producer not in known_producers
                    ):
                        fail(category, f"{task_id}: generated producer is unknown: {path}")
                    if access in {"write", "read_write"}:
                        if (
                            producer != task_id
                            or row["output_owner"] != task_id
                            or task_id not in closure
                        ):
                            fail(category, f"{task_id}: foreign generated write: {path}")
                        if baseline_state == "producer_owned":
                            if baseline_producer != task_id:
                                fail(category, f"{task_id}: generated owner mismatch: {path}")
                        elif baseline_state == "producer_tree_closure":
                            if (
                                baseline_producer == task_id
                                or not is_ancestor(baseline_producer, task_id)
                                or baseline_producer not in closure
                            ):
                                fail(category, f"{task_id}: invalid tree closure: {path}")
                        else:
                            fail(category, f"{task_id}: generated baseline state: {path}")
                        register_writer(path, task_id, scope, row["digest_rule"])
                    elif access == "read":
                        if (
                            row["output_owner"] is not None
                            or producer == task_id
                            or not is_upstream_producer(producer, task_id)
                            or producer not in closure
                        ):
                            fail(category, f"{task_id}: invalid generated read: {path}")
                        if baseline_state == "producer_owned":
                            if baseline_producer != producer:
                                fail(category, f"{task_id}: generated owner mismatch: {path}")
                        elif baseline_state == "producer_tree_closure":
                            if (
                                baseline_producer not in closure
                                or baseline_producer != task_id
                                and not is_upstream_producer(
                                    baseline_producer, task_id,
                                )
                            ):
                                fail(category, f"{task_id}: invalid read closure: {path}")
                        else:
                            fail(category, f"{task_id}: generated baseline state: {path}")
                        if baseline_state == "producer_owned":
                            generated_reads.append((
                                task_id, path, producer, scope,
                                row["digest_rule"],
                            ))
                    else:
                        fail(category, f"{task_id}: generated path access mismatch")
            if path in seen:
                fail(category, f"{task_id}: duplicate path declaration: {path}")
            seen.add(path)

        external_paths = sorted(
            row["locator"] for row in task["paths"] if row["role"] == "external"
        )
        if external_paths != graph.by_id[task_id]["external_requirements"]:
            fail(category, f"{task_id}: capability path closure mismatch")
        artifact = graph.evidence_by_task[task_id]["evidence_artifact"]
        if not any(
            row["locator"] == artifact and row["access"] == "write"
            for row in task["paths"]
        ):
            fail(category, f"{task_id}: evidence artifact is not a declared write")

    for task_id, path, producer, scope, digest_rule in generated_reads:
        ownership = owner_by_path.get(path)
        if ownership is None and scope == "recursive":
            nested = [
                owner for candidate, owner in owner_by_path.items()
                if candidate.startswith(path.rstrip("/") + "/")
                and owner[0] == producer
            ]
            if nested and is_upstream_producer(producer, task_id):
                continue
        if ownership is None or producer != ownership[0]:
            fail(category, f"{task_id}: generated input has no exact owner: {path}")
        owner, owner_scope, owner_digest_rule = ownership
        if (scope, digest_rule) != (owner_scope, owner_digest_rule):
            fail(category, f"{task_id}: generated input scope/digest mismatch: {path}")
        if not is_upstream_producer(owner, task_id):
            fail(category, f"{task_id}: owner {owner} is not hard ancestor: {path}")

    prefinal_paths = {
        ACTOR_REPORT_ROOT + name for name in ACTOR_PREFINAL_REPORTS
    }
    p22 = {row["locator"]: row for row in io.by_id["V1-085"]["paths"]}
    p23 = {row["locator"]: row for row in io.by_id["V1-086"]["paths"]}
    for path in sorted(prefinal_paths):
        for task_id, rows in (("V1-085", p22), ("V1-086", p23)):
            row = rows.get(path)
            if row is None or row["role"] != "generated" or row["access"] != "read":
                fail(category, f"{task_id}: Actor report input closure missing: {path}")
    if ACTOR_ARTIFACT_HASHES in p22 or ACTOR_FINAL_READINESS in p22:
        fail(category, "V1-085: descendant final report consumed by prefinal aggregate")
    aggregate = p23.get(ACTOR_AGGREGATE)
    if (
        aggregate is None or aggregate["role"] != "generated"
        or aggregate["access"] != "read" or aggregate["producer"] != "V1-085"
    ):
        fail(category, "V1-086: prefinal Actor aggregate input closure missing")
    for path in (ACTOR_ARTIFACT_HASHES, ACTOR_FINAL_READINESS):
        row = p23.get(path)
        if (
            row is None or row["role"] != "generated"
            or row["access"] != "write" or row["producer"] != "V1-086"
        ):
            fail(category, f"V1-086: final Actor output closure missing: {path}")

    expected_split_owners = {
        "reports/v1_0/memory/allocator-v2.json": "V1-023I",
        "reports/v1_0/actors/actor-structured-concurrency.json": "V1-066E",
        "reports/v1_0/actors/actor-structured-p16-backfill.json": "V1-077",
        "compiler/internal/actorsrt/task_scope_layout_v1.go": "V1-066A",
        "compiler/internal/actorsrt/task_scope_io_binding_v1.go": "V1-066A",
        "docs/contracts/actors/task-scope-layout.v1.json": "V1-066A",
        "docs/contracts/actors/task-scope-membership-layout.v1.json": "V1-066A",
        "docs/contracts/actors/task-scope-completion-bitmap-layout.v1.json": "V1-066A",
        "docs/contracts/actors/task-scope-io-binding-layout.v1.json": "V1-066A",
        "docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json": "V1-066A",
        "docs/contracts/actors/task-scope-source-api.v1.json": "V1-066A",
        "docs/contracts/actors/task-result-transfer-plan.v1.json": "V1-066A",
    }
    for path, expected_owner in expected_split_owners.items():
        ownership = owner_by_path.get(path)
        if ownership is None or ownership[0] != expected_owner:
            fail(category, f"split generated owner mismatch: {path}")

    def write_rows(task_id: str) -> list[dict[str, object]]:
        return [
            row for row in io.by_id[task_id]["paths"]
            if row["access"] in {"write", "read_write"}
        ]

    def rows_overlap(left: dict[str, object], right: dict[str, object]) -> bool:
        left_path = str(left["locator"]).rstrip("/")
        right_path = str(right["locator"]).rstrip("/")
        return (
            left_path == right_path
            or left["scope"] == "recursive"
            and right_path.startswith(left_path + "/")
            or right["scope"] == "recursive"
            and left_path.startswith(right_path + "/")
        )

    parallel = ("V1-066B", "V1-066C", "V1-066D")
    for left_index, left_id in enumerate(parallel):
        for right_id in parallel[left_index + 1:]:
            collisions = [
                (left["locator"], right["locator"])
                for left in write_rows(left_id)
                for right in write_rows(right_id)
                if rows_overlap(left, right)
            ]
            if collisions:
                fail(category, f"{left_id}/{right_id}: split write collision {collisions}")

    rejected_markers = {
        "46,153,728", "2,113,536", "TASK_JOIN", "KernelDeadlineServiceV1",
    }
    for task_id in ("V1-066A", "V1-066C", "V1-066D", "V1-066E"):
        negative_text = "\n".join(io.by_id[task_id]["negative_tests"])
        present_markers = {
            marker for marker in rejected_markers if marker in negative_text
        }
        if not rejected_markers <= present_markers:
            fail(category, f"{task_id}: rejected-architecture negative guard missing")

    manifest = actor_manifest_value
    if manifest is None:
        manifest_path = ROOT / "docs/contracts/actors/actor-capability-manifest.v1.json"
        manifest_raw = manifest_path.read_bytes()
        manifest = json.loads(manifest_raw.decode("utf-8", errors="strict"))
        actor_manifest_sha256 = hashlib.sha256(manifest_raw).hexdigest()
    validate_actor_manifest_transition(
        manifest,
        p23,
        manifest_sha256=actor_manifest_sha256,
    )
    return {
        "path_rows": sum(len(task["paths"]) for task in io.by_id.values()),
        "generated_owners": len(owner_by_path),
    }


def command_repo_candidate(token: str) -> str | None:
    value = token
    if value.startswith("--") and "=" in value:
        value = value.split("=", 1)[1]
    value = re.sub(
        r"^\$\{(?:TETRA_SOURCE_ROOT|TETRA_INTEGRATION_ROOT|"
        r"TETRA_TASK_WORKTREE)\}/?",
        "",
        value,
    )
    if value.startswith("./"):
        value = value[2:]
    value = value.replace("${TETRA_VERSION}", "<version>")
    if (
        not value or value.startswith(("$", "-", "http://", "https://"))
        or "/" not in value
    ):
        return None
    return value


NATIVE_PREFIX_BUILD_IDENTITIES = {
    "WK-EXE-03/capture-producer-reproducible-build-2",
    "WK-EXE-03/engine-a-go-reproducible-build-2",
    "WK-EXE-03/engine-b-python3.14-disjoint-proof-vm",
    "WK-EXE-03/typed-vector-agreement-controller",
    "WK-EXE-03/generic-seal-verifier-distinct-build",
}


def is_native_prefix_build_identity(token: str) -> bool:
    """Accept only P197's closed non-path WK-EXE-03 build identities."""
    if not token.startswith("WK-EXE-") or "/" not in token:
        return False
    try:
        encoded = token.encode("ascii", errors="strict")
    except UnicodeEncodeError:
        fail("commands", "native-prefix build identity must be exact ASCII")
    if (
        not encoded
        or len(encoded) > 128
        or token not in NATIVE_PREFIX_BUILD_IDENTITIES
        or not re.fullmatch(r"WK-EXE-03/[a-z0-9]+(?:[._+-][a-z0-9]+)*", token)
    ):
        fail("commands", f"unknown or malformed native-prefix build identity: {token!r}")
    return True


def command_path_covered(candidate: str, declared: Iterable[str]) -> bool:
    base = candidate.removesuffix("/...").rstrip("/")
    return any(
        base == path.rstrip("/")
        or base.startswith(path.rstrip("/") + "/")
        or path.rstrip("/").startswith(base + "/")
        for path in declared
    )


def validate_actor_manifest_transition(
    manifest: object,
    p23_paths: dict[str, dict[str, object]],
    *,
    manifest_sha256: str | None = None,
) -> str:
    """Keep the local release decision separate from the V1-086 transition."""
    category = "io"
    if not isinstance(manifest, dict):
        fail(category, "Actor capability manifest must be an object")
    expected_final_names = [
        *ACTOR_PREFINAL_REPORTS,
        "artifact-hashes.json",
        "final-readiness.json",
    ]
    legacy_final_names = [
        *LEGACY_ACTOR_PREFINAL_REPORTS,
        "artifact-hashes.json",
        "final-readiness.json",
    ]
    actual_final_names = manifest.get("required_final_reports")
    if actual_final_names == expected_final_names:
        return "future-final"
    local_only = manifest_sha256 == LOCAL_RELEASE_ACTOR_MANIFEST_SHA256
    if not local_only:
        if actual_final_names != legacy_final_names:
            fail(category, "Actor capability manifest final report order/closure mismatch")
        if manifest_sha256 != LEGACY_ACTOR_CAPABILITY_MANIFEST_SHA256:
            fail(category, "legacy Actor manifest raw digest differs from captured baseline")
    manifest_path = p23_paths.get(
        "docs/contracts/actors/actor-capability-manifest.v1.json",
    )
    if (
        manifest_path is None
        or manifest_path.get("role") != "existing_modify"
        or manifest_path.get("access") != "read_write"
        or manifest_path.get("output_owner") != "V1-086"
    ):
        fail(category, "legacy Actor manifest lacks deterministic V1-086 migration")
    return "local-promotion-only" if local_only else "baseline-planned-transition"


def validate_commands(io: IOContext) -> dict[str, int]:
    category = "commands"
    bindings_value = io.value["environment_bindings"]
    if not isinstance(bindings_value, dict) or not bindings_value:
        fail(category, "environment bindings missing")
    bindings: dict[str, dict[str, object]] = {}
    for name, binding_value in bindings_value.items():
        if not re.fullmatch(r"TETRA_[A-Z0-9_]+", name):
            fail(category, f"invalid environment binding name: {name!r}")
        binding = exact_keys(
            category, binding_value,
            {"type", "source", "required", "empty_allowed"},
            f"environment_bindings.{name}",
        )
        if binding["type"] not in {"absolute-path", "opaque-scalar"}:
            fail(category, f"{name}: invalid binding type")
        if binding["source"] not in {
            "scheduler-task-worktree", "standardized-task-prelude-build",
            "scheduler-private-bootstrap-worktree",
            "authority-bootstrap", "authority-manifest-audit-parent",
            "typed-task-parameter",
        }:
            fail(category, f"{name}: invalid binding source")
        if binding["required"] is not True or binding["empty_allowed"] is not False:
            fail(category, f"{name}: binding must be required and nonempty")
        bindings[name] = binding
    if bindings.get("TETRA_TASK_WORKTREE") != {
        "type": "absolute-path",
        "source": "scheduler-task-worktree",
        "required": True,
        "empty_allowed": False,
    }:
        fail(category, "TETRA_TASK_WORKTREE binding mismatch")
    if bindings.get("TETRA_BOOTSTRAP_WORKTREE") != {
        "type": "absolute-path",
        "source": "scheduler-private-bootstrap-worktree",
        "required": True,
        "empty_allowed": False,
    }:
        fail(category, "TETRA_BOOTSTRAP_WORKTREE binding mismatch")

    referenced: set[str] = {
        "TETRA_TASK_WORKTREE", "TETRA_BOOTSTRAP_WORKTREE",
    }
    command_count = 0
    allowed_executables = {
        "actionlint", "bash", "cargo", "cmp", "gh", "git", "go", "python3",
        "sha256sum",
    }
    forbidden_tokens = {
        "-c", "-lc", "-ic", "eval", "&&", "||", ";", "|", ">", ">>", "<",
    }
    destructive_tokens = {
        "reset", "clean", "checkout", "restore", "delete", "--delete",
        "--force", "force-push",
    }
    environment_pattern = re.compile(
        r"\$\{(TETRA_[A-Z0-9_]+)(?::-[^}]*)?\}"
    )
    bootstrap_executables = {
        "TETRA_PROOF_ENGINE_A", "TETRA_PYTHON314", "TETRA_ROADMAP_EXEC",
        "TETRA_SEAL_VERIFIER",
    }
    for task in io.value["bootstrap_tasks"]:
        task_id = task["task_id"]
        declared = [
            row["locator"] for row in task["paths"]
            if row["role"] not in {"external", "external_effect"}
        ]
        command_ids: set[str] = set()
        class_counts: dict[str, int] = defaultdict(int)
        for index, command_value in enumerate(task["commands"]):
            command = exact_keys(
                category, command_value, COMMAND_FIELDS,
                f"{task_id}.commands[{index}]",
            )
            command_count += 1
            command_class = command["class"]
            if command_class not in {
                "implementation_producer", "tdd", "integration",
                "capture_producer", "proof_engine_a", "proof_engine_b",
                "seal_verifier", "mutation_runner",
            }:
                fail(category, f"{task_id}: invalid bootstrap command class")
            expected_id = f"{task_id}.{command_class}.{class_counts[command_class]}"
            if command["id"] != expected_id or command["id"] in command_ids:
                fail(category, f"{task_id}: bootstrap command ID/order mismatch")
            command_ids.add(command["id"])
            class_counts[command_class] += 1
            argv = command["argv"]
            if (
                command["shell"] is not False
                or not isinstance(argv, list) or not argv
                or any(not isinstance(token, str) or not token for token in argv)
            ):
                fail(category, f"{task_id}: invalid bootstrap argv")
            if any(
                token in forbidden_tokens
                or any(character in token for character in "\0\r\n")
                for token in argv
            ) or any(token.casefold() in destructive_tokens for token in argv):
                fail(category, f"{task_id}: unsafe bootstrap command token")
            executable = argv[0]
            executable_binding = re.fullmatch(r"\$\{(TETRA_[A-Z0-9_]+)\}", executable)
            if executable not in allowed_executables and (
                executable_binding is None
                or executable_binding.group(1) not in bootstrap_executables
                or executable_binding.group(1) not in bindings
                or bindings[executable_binding.group(1)]["type"] != "absolute-path"
            ):
                fail(category, f"{task_id}: unbound bootstrap executable {executable!r}")
            if command["environment"] != {}:
                fail(category, f"{task_id}: bootstrap environment must be explicit argv-only")
            if command["cwd_ref"] != "task_worktree":
                fail(category, f"{task_id}: bootstrap cwd_ref mismatch")
            if command["expected_exit"] != [0] or not is_int(
                command["timeout_seconds"], 1,
            ):
                fail(category, f"{task_id}: bootstrap exit/timeout mismatch")
            actual_refs = sorted(set(environment_pattern.findall("\n".join(argv))))
            if command["environment_refs"] != actual_refs:
                fail(category, f"{task_id}: bootstrap environment_refs not derived")
            referenced.update(actual_refs)
            for name in actual_refs:
                if name not in bindings:
                    fail(category, f"{task_id}: unbound bootstrap environment ref {name}")
            for token in argv:
                if is_native_prefix_build_identity(token):
                    continue
                candidate = command_repo_candidate(token)
                if candidate is None:
                    continue
                if any(character in candidate for character in "*?[]"):
                    fail(category, f"{task_id}: bootstrap no-shell path glob: {token}")
                normalized = canonical_relative(
                    category, candidate.removesuffix("/..."),
                    f"{task_id}.argv-path", allow_version_template=True,
                )
                if not command_path_covered(normalized, declared):
                    fail(category, f"{task_id}: undeclared bootstrap command path: {token}")
        if (
            class_counts["implementation_producer"] != 1
            or class_counts["capture_producer"] != 1
            or class_counts["proof_engine_a"] != 1
            or class_counts["proof_engine_b"] != 1
            or class_counts["seal_verifier"] != 1
            or class_counts["integration"] != 1
            or class_counts["tdd"] < 1
            or class_counts["mutation_runner"]
            != (1 if task_id in {"WK-EXE-05", "WK-EXE-06"} else 0)
        ):
            fail(category, f"{task_id}: bootstrap command class cardinality mismatch")
    for task_id, task in io.by_id.items():
        native_prefix = task_id in {"V1-000A", "V1-000H", "V1-000B", "V1-000"}
        declared = [
            row["locator"] for row in task["paths"]
            if row["role"] not in {"external", "external_effect"}
        ]
        command_ids: set[str] = set()
        class_counts: dict[str, int] = defaultdict(int)
        for index, command_value in enumerate(task["commands"]):
            command = exact_keys(
                category, command_value, COMMAND_FIELDS,
                f"{task_id}.commands[{index}]",
            )
            command_count += 1
            command_class = command["class"]
            if command_class not in {
                "implementation_producer", "tdd", "integration", "producer",
                "domain_validator", "seal_verifier", "mutation_runner",
                "proof_engine_a", "proof_engine_b",
            }:
                fail(category, f"{task_id}: invalid command class")
            if command_class in {"proof_engine_a", "proof_engine_b"} and not native_prefix:
                fail(category, f"{task_id}: native-prefix proof engine outside prefix")
            expected_id = f"{task_id}.{command_class}.{class_counts[command_class]}"
            if command["id"] != expected_id or command["id"] in command_ids:
                fail(category, f"{task_id}: command ID/order mismatch")
            command_ids.add(command["id"])
            class_counts[command_class] += 1
            argv = command["argv"]
            if command["shell"] is not False:
                fail(category, f"{task_id}: shell execution must be false")
            if (
                not isinstance(argv, list) or not argv
                or any(not isinstance(token, str) or not token for token in argv)
            ):
                fail(category, f"{task_id}: argv must be a nonempty string list")
            if any(
                token in forbidden_tokens
                or any(character in token for character in "\0\r\n")
                for token in argv
            ):
                fail(category, f"{task_id}: command-string/metacharacter token")
            if any(token.casefold() in destructive_tokens for token in argv):
                fail(category, f"{task_id}: destructive command token")
            executable = argv[0]
            executable_binding = re.fullmatch(
                r"\$\{(TETRA_(?:COMPILER|RELEASE_DISPATCH|ROADMAP_EXEC))\}",
                executable,
            )
            if (
                executable not in allowed_executables
                and (
                    executable_binding is None
                    or executable_binding.group(1) not in bindings
                    or bindings[executable_binding.group(1)]["type"]
                    != "absolute-path"
                )
            ):
                fail(category, f"{task_id}: unbound executable {executable!r}")
            if executable == "bash" and (
                len(argv) < 2 or argv[1].startswith("-")
                or not argv[1].endswith((".sh", ".bash"))
            ):
                fail(category, f"{task_id}: bash may execute only a named script")
            environment = command["environment"]
            if not isinstance(environment, dict):
                fail(category, f"{task_id}: command environment must be object")
            for name, literal in environment.items():
                if (
                    not isinstance(name, str)
                    or not re.fullmatch(r"[A-Z][A-Z0-9_]*", name)
                    or not isinstance(literal, str)
                    or any(character in literal for character in "\0\r\n")
                ):
                    fail(category, f"{task_id}: invalid command environment")
            if command["cwd_ref"] != "task_worktree":
                fail(category, f"{task_id}: cwd_ref mismatch")
            if command["expected_exit"] != [0]:
                fail(category, f"{task_id}: expected_exit must be [0]")
            if not is_int(command["timeout_seconds"], 1):
                fail(category, f"{task_id}: timeout must be positive")
            actual_refs = sorted(set(environment_pattern.findall(
                "\n".join(argv + list(environment.values()))
            )))
            if command["environment_refs"] != actual_refs:
                fail(category, f"{task_id}: environment_refs not derived")
            referenced.update(actual_refs)
            for name in actual_refs:
                if name not in bindings:
                    fail(category, f"{task_id}: unbound environment ref {name}")
            for token in argv:
                if is_native_prefix_build_identity(token):
                    continue
                candidate = command_repo_candidate(token)
                if candidate is None:
                    continue
                if any(character in candidate for character in "*?[]"):
                    fail(category, f"{task_id}: no-shell path glob: {token}")
                normalized = canonical_relative(
                    category, candidate.removesuffix("/..."),
                    f"{task_id}.argv-path", allow_version_template=True,
                )
                if not command_path_covered(normalized, declared):
                    fail(category, f"{task_id}: undeclared command path: {token}")
        expected_evidence_commands = {
            f"{task_id}.producer.0",
            f"{task_id}.domain_validator.0",
            f"{task_id}.seal_verifier.0",
        }
        if not expected_evidence_commands <= command_ids:
            fail(category, f"{task_id}: evidence command closure missing")
        if (
            class_counts["implementation_producer"] != 1
            or class_counts["producer"] != 1
            or class_counts["domain_validator"] != 1
            or class_counts["seal_verifier"] != 1
            or class_counts["tdd"] < 1
            or class_counts["integration"] < 1
            or class_counts["mutation_runner"] != 1
        ):
            fail(category, f"{task_id}: command class cardinality mismatch")
        expected_prefix_engines = 1 if native_prefix else 0
        if (
            class_counts["proof_engine_a"] != expected_prefix_engines
            or class_counts["proof_engine_b"] != expected_prefix_engines
        ):
            fail(category, f"{task_id}: native-prefix dual-engine closure mismatch")
        command_text = "\n".join(
            " ".join(str(token) for token in command["argv"])
            for command in task["commands"]
        )
        if native_prefix:
            required_fragments = {
                "NATIVE_PREFIX_EVIDENCE_V1",
                "WK-EXE-03/engine-a-go-reproducible-build-2",
                "WK-EXE-03/engine-b-python3.14-disjoint-proof-vm",
                "WK-EXE-03/generic-seal-verifier-distinct-build",
                "--require-typed-vector-agreement",
                "--ignore-producer-verdict",
            }
            if not all(fragment in command_text for fragment in required_fragments):
                fail(category, f"{task_id}: frozen native-prefix proof profile incomplete")
            if any(
                forbidden in command_text
                for forbidden in (
                    "tools/cmd/capture-task-evidence",
                    "tools/cmd/validate-task-domain",
                    "tools/cmd/verify-evidence-seal",
                )
            ):
                fail(category, f"{task_id}: product evidence tool used before cutover")
        elif task_id == "V1-001":
            if "NATIVE_PREFIX_EVIDENCE_V1" in command_text or not all(
                required in command_text
                for required in (
                    "tools/cmd/capture-task-evidence",
                    "tools/cmd/validate-task-domain",
                    "tools/cmd/verify-evidence-seal",
                )
            ):
                fail(category, "V1-001: one-way regular-evidence cutover mismatch")
        if task_id == "V1-085":
            argv_rows = [command["argv"] for command in task["commands"]]
            if not any(
                "--profile" in argv and "prefinal-15" in argv
                and "--report-dir" in argv
                for argv in argv_rows
            ):
                fail(category, "V1-085: prefinal-15 validator command missing")
            if any("prefinal-14" in argv for argv in argv_rows):
                fail(category, "V1-085: stale prefinal-14 profile survived")
        if task_id == "V1-086":
            producer = next(
                command for command in task["commands"]
                if command["class"] == "producer"
            )
            required_pairs = {
                "--artifact-root": "reports/v1_0/actors",
                "--artifact-hash-out": ACTOR_ARTIFACT_HASHES,
                "--out": ACTOR_FINAL_READINESS,
            }
            for flag, expected in required_pairs.items():
                if flag not in producer["argv"]:
                    fail(category, f"V1-086: producer flag missing: {flag}")
                position = producer["argv"].index(flag)
                if (
                    position + 1 >= len(producer["argv"])
                    or producer["argv"][position + 1] != expected
                ):
                    fail(category, f"V1-086: producer value mismatch: {flag}")
            argv_rows = [command["argv"] for command in task["commands"]]
            if not any(
                "--profile" in argv and "final-inputs-15" in argv
                for argv in argv_rows
            ):
                fail(category, "V1-086: final-inputs-15 validator command missing")
            if any("final-inputs-14" in argv for argv in argv_rows):
                fail(category, "V1-086: stale final-inputs-14 profile survived")
    if set(bindings) != referenced:
        fail(
            category,
            "environment binding closure mismatch "
            f"unused={sorted(set(bindings) - referenced)} "
            f"missing={sorted(referenced - set(bindings))}",
        )
    return {"commands": command_count, "environment_bindings": len(bindings)}


def network_tuples(value: object, name: str) -> tuple[tuple[str, str, str], ...]:
    if not isinstance(value, list):
        fail("profiles", f"{name}: network destination set must be list")
    rows: list[tuple[str, str, str]] = []
    for index, row_value in enumerate(value):
        row = exact_keys(
            "profiles", row_value, {"transport", "authority", "resource"},
            f"network_destination_sets.{name}[{index}]",
        )
        rows.append(tuple(
            nonempty_string("profiles", row[field], f"{name}.{field}")
            for field in ("transport", "authority", "resource")
        ))
    return tuple(rows)


def validate_profiles(io: IOContext) -> dict[str, int]:
    category = "profiles"
    profiles = io.value["resource_profiles"]
    if not isinstance(profiles, dict) or profiles != EXPECTED_RESOURCE_PROFILES:
        fail(category, "resource profile names mismatch")
    for name, profile_value in profiles.items():
        profile = exact_keys(
            category, profile_value, set(profile_value),
            f"resource_profiles.{name}",
        )
        if not PROFILE_FIELDS <= set(profile):
            fail(category, f"{name}: common resource caps are incomplete")
        for field in PROFILE_FIELDS - {"network", "retries"}:
            if not is_int(profile[field], 1):
                fail(category, f"{name}.{field}: cap must be positive")
        if not is_int(profile["retries"]):
            fail(category, f"{name}.retries must be nonnegative")
        expected_fd_upper = derive_fd_upper_bound(
            profile["pids"], profile["per_process_nofile"],
        )
        if profile["fd_upper_bound"] != expected_fd_upper:
            fail(category, f"{name}.fd_upper_bound derivation mismatch")

    sets = io.value["network_destination_sets"]
    if not isinstance(sets, dict) or set(sets) != set(EXPECTED_NETWORK_TUPLES):
        fail(category, "network destination set names mismatch")
    for name, expected in EXPECTED_NETWORK_TUPLES.items():
        actual = network_tuples(sets[name], name)
        if actual != expected:
            fail(category, f"{name}: closed network destination set mismatch")
        if len(actual) != len(set(actual)):
            fail(category, f"{name}: duplicate network destination")
    network_text = json.dumps(sets, sort_keys=True, separators=(",", ":"))
    if any(token in network_text for token in ("*", "0.0.0.0/0", "::/0")):
        fail(category, "wildcard network destination forbidden")

    used_profiles: set[str] = set()
    used_sets: set[str] = set()
    for task_id, task in io.by_id.items():
        profile = task["resource_profile"]
        destination_set = task["network_destination_set"]
        if profile not in profiles or destination_set not in sets:
            fail(category, f"{task_id}: unknown resource/network profile")
        expected_set = {
            "standard": "none",
            "campaign": "campaign-loopback-v1",
            "native-source-capture": "native-source-capture-v1",
            "native-bootstrap-host-pair": "native-bootstrap-host-pair-v1",
            "native-bootstrap-capsule": "native-bootstrap-host-pair-v1",
            "native-toolchain-lock-freeze": "none",
        }.get(profile)
        special_sets = {
            "V1-004E": "a11-capability-v1",
            "V1-051": "a11-capability-v1",
            "V1-052": "a11-capability-v1",
            "V1-053": "a11-capability-v1",
            "V1-076A": "text-semantic-sources-v1",
            "V1-076D": "a11-text-capability-v1",
            "V1-076E": "a11-text-capability-v1",
            "V1-087S": "a11-capability-v1",
            "V1-123": "a11-capability-v1",
            "V1-111E": "dual-worm-archive-v1",
            "V1-114E": "github-required-ci-v1",
            "V1-124": "github-required-ci-v1",
            "V1-131": "candidate-evidence-v1",
            "V1-135A": "github-required-ci-v1",
            "V1-135B": "rc-publication-v1",
            "V1-141": "candidate-evidence-v1",
            "V1-144A": "github-required-ci-v1",
            "V1-144B": "final-publication-v1",
        }
        expected_set = special_sets.get(task_id, expected_set)
        if profile == "external-publication" and task_id not in {
            "V1-135B", "V1-144B",
        }:
            fail(category, f"{task_id}: publication profile outside A7 task")
        if destination_set != expected_set:
            fail(category, f"{task_id}: resource/network profile mismatch")
        used_profiles.add(profile)
        used_sets.add(destination_set)
    if used_profiles != set(profiles) or used_sets != set(sets):
        fail(category, "unused resource or network profile")
    return {
        "resource_profiles": len(profiles),
        "network_destination_sets": len(sets),
    }


def validate_rollback(io: IOContext) -> dict[str, int]:
    category = "rollback"
    if io.value["rollback_profiles"] != EXPECTED_ROLLBACKS:
        fail(category, "rollback profiles are not the closed safe profiles")
    for name, value in io.value["rollback_profiles"].items():
        exact_keys(category, value, ROLLBACK_FIELDS, f"rollback_profiles.{name}")
    for task_id, task in io.by_id.items():
        publication = task_id in {"V1-135B", "V1-144B"}
        expected_profile = (
            "append-only-publication" if publication else "reversible-task-worktree"
        )
        expected_failure = PUBLICATION_FAILURE if publication else REVERSIBLE_FAILURE
        if task["rollback_profile"] != expected_profile:
            fail(category, f"{task_id}: rollback profile mismatch")
        if task["failure_policy"] != expected_failure:
            fail(category, f"{task_id}: failure policy mismatch")
    return {"rollback_profiles": len(EXPECTED_ROLLBACKS)}


def validate_coverage(
    graph: GraphContext, value: dict[str, object],
) -> dict[str, int]:
    category = "coverage"
    exact_keys(
        category, value,
        {
            "schema", "old_roadmap_sha256", "old_task_count", "new_task_count",
            "mappings", "new_task_coverage", "cross_phase_references",
        },
        "coverage authority",
    )
    if value["schema"] != "tetra.v1.roadmap.coverage.v2":
        fail(category, "coverage schema mismatch")
    if value["old_roadmap_sha256"] != (
        "3bcbaace766234b6e4b841f721c41c368e6d3555b8d454dc85fc26fb6fb90bb6"
    ):
        fail(category, "old roadmap digest mismatch")
    if value["old_task_count"] != 100 or value["new_task_count"] != len(graph.by_id):
        fail(category, "coverage task counts mismatch")
    mappings = value["mappings"]
    if not isinstance(mappings, list) or len(mappings) != 100:
        fail(category, "coverage must contain exactly 100 old mappings")
    by_old: dict[str, dict[str, object]] = {}
    inverse: dict[str, set[str]] = defaultdict(set)
    dispositions = {"retained", "split", "merged", "reordered", "rejected"}
    for index, row_value in enumerate(mappings):
        row = exact_keys(
            category, row_value,
            {
                "old_id", "old_purpose", "new_task_ids", "disposition",
                "reason", "preserved_acceptance_criteria",
            },
            f"coverage.mappings[{index}]",
        )
        old_id = row["old_id"]
        if old_id not in EXPECTED_OLD_IDS or old_id in by_old:
            fail(category, f"invalid/duplicate old task ID: {old_id!r}")
        by_old[old_id] = row
        for field in ("old_purpose", "reason", "preserved_acceptance_criteria"):
            nonempty_string(category, row[field], f"{old_id}.{field}")
        if row["disposition"] not in dispositions:
            fail(category, f"{old_id}: invalid disposition")
        new_ids = row["new_task_ids"]
        if (
            not isinstance(new_ids, list) or not new_ids
            or len(new_ids) != len(set(new_ids))
            or not set(new_ids) <= set(graph.by_id)
        ):
            fail(category, f"{old_id}: invalid new task mapping")
        if (
            row["disposition"] in {"retained", "reordered", "rejected"}
            and len(new_ids) != 1
        ):
            fail(
                category,
                f"{old_id}: {row['disposition']} requires one successor",
            )
        if row["disposition"] == "split" and len(new_ids) < 2:
            fail(category, f"{old_id}: split requires at least two successors")
        for task_id in new_ids:
            inverse[task_id].add(old_id)
    if set(by_old) != EXPECTED_OLD_IDS:
        fail(category, "old task coverage set mismatch")
    expected_splits = {
        "REL-2.4": ({"V1-023A", "V1-023B", "V1-023I"}, "V1-023I"),
        "REL-6.5": (
            {"V1-066A", "V1-066B", "V1-066C", "V1-066D", "V1-066E"},
            "V1-066E",
        ),
    }
    for old_id, (expected_tasks, aggregate_owner) in expected_splits.items():
        row = by_old[old_id]
        if (
            row["disposition"] != "split"
            or set(row["new_task_ids"]) != expected_tasks
            or aggregate_owner not in row["reason"]
        ):
            fail(category, f"{old_id}: split traceability/aggregate owner mismatch")

    new_coverage = value["new_task_coverage"]
    if not isinstance(new_coverage, dict) or set(new_coverage) != set(graph.by_id):
        fail(category, "new task coverage keys mismatch")
    for task_id in graph.by_id:
        expected = sorted(inverse[task_id])
        if new_coverage[task_id] != expected or not expected:
            fail(category, f"{task_id}: inverse coverage mismatch")

    cross = value["cross_phase_references"]
    if not isinstance(cross, dict) or set(cross) != EXPECTED_CROSS_PHASE_IDS:
        actual = set(cross) if isinstance(cross, dict) else set()
        fail(
            category,
            "cross-phase set mismatch "
            f"missing={sorted(EXPECTED_CROSS_PHASE_IDS - actual)} "
            f"extra={sorted(actual - EXPECTED_CROSS_PHASE_IDS)}",
        )
    for legacy_id, row_value in cross.items():
        row = exact_keys(
            category, row_value, {"new_task_ids", "external"},
            f"cross_phase_references.{legacy_id}",
        )
        task_ids = row["new_task_ids"]
        if (
            not isinstance(task_ids, list) or not task_ids
            or len(task_ids) != len(set(task_ids))
            or not set(task_ids) <= set(graph.by_id)
        ):
            fail(category, f"{legacy_id}: invalid cross-phase mapping")
        if row["external"] is not (legacy_id in {"A7-RC", "A7-FINAL"}):
            fail(category, f"{legacy_id}: external classification mismatch")
    expected_p05 = {
        "V1-066A", "V1-066B", "V1-066C", "V1-066D", "V1-066E", "V1-077",
    }
    if set(cross["P05"]["new_task_ids"]) != expected_p05:
        fail(category, "P05 must include all split tasks and immutable P16 backfill")
    expected_memory_mc = {
        "V1-020", "V1-023A", "V1-023B", "V1-023I", "V1-088",
    }
    for number in range(20, 27):
        legacy_id = f"MC-{number:02d}"
        if set(cross[legacy_id]["new_task_ids"]) != expected_memory_mc:
            fail(category, f"{legacy_id}: Memory A/B/I cross-phase closure mismatch")
    if cross["A7-RC"]["new_task_ids"] != ["V1-135A"]:
        fail(category, "A7-RC must map only to V1-135A")
    if cross["A7-FINAL"]["new_task_ids"] != ["V1-144A"]:
        fail(category, "A7-FINAL must map only to V1-144A")
    return {
        "old_tasks": len(by_old), "new_tasks": len(new_coverage),
        "cross_phase_references": len(cross),
    }


def normalized_forbidden_text(text: str) -> str:
    normalized = unicodedata.normalize("NFKC", text)
    return "".join(
        character for character in normalized if character not in ZERO_WIDTH
    )


def historical_projection_text(text: str) -> str:
    """Remove the independently validated active successor appendix."""
    begin = "<!-- PRODUCT_ORCHESTRATION_V2_BEGIN -->"
    end = "<!-- PRODUCT_ORCHESTRATION_V2_END -->"
    if begin not in text and end not in text:
        return text
    if text.count(begin) != 1 or text.count(end) != 1:
        fail("text", "Product Orchestration appendix framing mismatch")
    start = text.index(begin)
    finish = text.index(end, start) + len(end)
    return (text[:start] + text[finish:]).rstrip("\n") + "\n"


def validate_text_values(values: dict[str, str]) -> dict[str, int]:
    category = "text"
    line_count = 0
    for name, original_value in sorted(values.items()):
        original = historical_projection_text(original_value)
        zero_width = sorted({
            f"U+{ord(character):04X}"
            for character in original if character in ZERO_WIDTH
        })
        if zero_width:
            fail(category, f"{name}: zero-width characters present: {zero_width}")
        text = normalized_forbidden_text(original)
        for pattern in FORBIDDEN_PATTERNS:
            match = re.search(pattern, text, flags=re.IGNORECASE)
            if match:
                line = text.count("\n", 0, match.start()) + 1
                fail(
                    category,
                    f"{name}:{line}: forbidden placeholder {match.group(0)!r}",
                )
        if name.endswith(".json"):
            line_count += len(text.splitlines())
            continue
        fenced = False
        for number, line in enumerate(text.splitlines(), 1):
            line_count += 1
            if line.lstrip().startswith(BACKTICK * 3):
                fenced = not fenced
                continue
            p31_machine_row = (
                name.endswith(
                    "/results/P31-actor-successor-stable-handoff-v3-g5.md"
                )
                and line.count("|") in {1, 2}
                and line.split("|", 1)[0] in {
                    "schema", "status", "baseline_head", "authority",
                    "product_manifest_rule", "product_manifest_read1_sha256",
                    "product_manifest_read2_sha256", "product_manifest_reads_equal",
                    "unresolved_semantic_P0", "unresolved_semantic_P1",
                    "write_scope_quiet", "entry_review_required",
                    "global_digest_cascade_required", "graphify_update_required",
                    "final_stable_claim", "product_source",
                }
            )
            if (
                not fenced and not line.startswith("|")
                and not p31_machine_row and len(line) > 100
            ):
                fail(category, f"{name}:{number}: prose line exceeds 100 columns")
    return {"text_files": len(values), "text_lines": line_count}


def validate_text() -> dict[str, int]:
    return validate_text_values({
        path.relative_to(ROOT).as_posix(): path.read_text(encoding="utf-8")
        for path in TEXT_AUTHORITIES
    })


def authority_present(text: str) -> bool:
    return bool(re.search(
        r"user-delegated autonomous technical adjudication by\s+"
        r"GPT-5\.6 Sol Ultra",
        text,
    ))


def extract_path_digest_pairs(
    decision_id: str,
    text: str,
    *,
    repo_digest_reader: Callable[[str], str] | None = None,
    verify_external: bool = True,
    deduplicate_repo: bool = True,
) -> tuple[list[tuple[str, str]], list[tuple[str, str]]]:
    tick = re.escape(BACKTICK)
    repo_prefix = r"(?:\.workflow|\.github|docs|compiler|cli|tools|scripts|lib|examples)"
    repo_pattern = re.compile(
        tick + r"(?P<path>" + repo_prefix + r"/[^" + BACKTICK + r"\n]+)"
        + tick + r"\s*(?:=|:)\s*(?:\n\s*)?"
        + tick + r"(?P<digest>[0-9a-f]{64})" + tick,
    )
    root_file_pattern = re.compile(
        tick + r"(?P<path>(?:Dockerfile|install\.sh))" + tick
        + r"\s*(?:=|:)\s*(?:\n\s*)?"
        + tick + r"(?P<digest>[0-9a-f]{64})" + tick,
    )
    workflow_relative_pattern = re.compile(
        r"Workflow source path:\s*`(?P<path>[^`\n]+)`;\s*"
        r"SHA-256:\s*`(?P<digest>[0-9a-f]{64})`",
    )
    external_pattern = re.compile(
        r"External source path:\s*(?P<path>/[^;\n]+);\s*"
        r"SHA-256:\s*(?P<digest>[0-9a-f]{64})",
    )
    external_root_pattern = re.compile(
        r"External source root:\s*`(?P<root>/[^`\n]+)`",
    )
    external_relative_pattern = re.compile(
        r"External relative path:\s*`(?P<path>[^`\n]+)`;\s*"
        r"SHA-256:\s*(?P<digest>[0-9a-f]{64})",
    )
    raw_repo_pairs = [
        (match.group("path"), match.group("digest"))
        for pattern in (repo_pattern, root_file_pattern)
        for match in pattern.finditer(text)
    ]
    raw_repo_pairs.extend(
        (
            f"{WORKFLOW_REL}/{canonical_relative(
                'decisions', match.group('path'),
                f'{decision_id}.workflow_source.path',
            )}",
            match.group("digest"),
        )
        for match in workflow_relative_pattern.finditer(text)
    )
    repo_pairs = (
        list(dict.fromkeys(raw_repo_pairs))
        if deduplicate_repo
        else raw_repo_pairs
    )
    external_pairs = list(dict.fromkeys(
        (match.group("path"), match.group("digest"))
        for match in external_pattern.finditer(text)
    ))
    relative_pairs = list(dict.fromkeys(
        (match.group("path"), match.group("digest"))
        for match in external_relative_pattern.finditer(text)
    ))
    if relative_pairs:
        roots = list(dict.fromkeys(
            match.group("root") for match in external_root_pattern.finditer(text)
        ))
        if len(roots) != 1:
            fail(
                "decisions",
                f"{decision_id}: external relative sources require one root",
            )
        root_text = roots[0]
        root = PurePosixPath(root_text)
        if (
            root_text != root.as_posix()
            or any(part in {"", ".", ".."} for part in root.parts)
        ):
            fail("decisions", f"{decision_id}: noncanonical external root")
        for index, (relative, digest) in enumerate(relative_pairs):
            canonical = canonical_relative(
                "decisions",
                relative,
                f"{decision_id}.external_relative[{index}]",
            )
            external_pairs.append((str(root / canonical), digest))
        external_pairs = list(dict.fromkeys(external_pairs))
    for path, digest in repo_pairs:
        relative = canonical_relative(
            "decisions", path, f"{decision_id}.source_digest.path",
        )
        if relative in GENERATED_TRANSACTION_OUTPUT_PATHS:
            fail(
                "decisions",
                f"{decision_id}: generated transaction output is not a source: "
                f"{relative}",
            )
        # TD-014 is sealed inside the immutable TD-019-V5 historical prefix.
        # Its exact path set remains validated below, while current renderer
        # bytes are bound only by sole-active ADR-ROADMAP-16 V2.
        if decision_id == "TD-014":
            continue
        if repo_digest_reader is None:
            source = ROOT / relative
            parent = ROOT
            for component in PurePosixPath(relative).parts[:-1]:
                parent = parent / component
                try:
                    parent_info = parent.lstat()
                except OSError as error:
                    fail(
                        "decisions",
                        f"{decision_id}: source parent unreadable: {path}: {error}",
                    )
                if stat.S_ISLNK(parent_info.st_mode) or not stat.S_ISDIR(
                    parent_info.st_mode
                ):
                    fail(
                        "decisions",
                        f"{decision_id}: source parent is an alias: {path}",
                    )
            try:
                source_info = source.lstat()
            except OSError:
                fail("decisions", f"{decision_id}: source path absent/not file: {path}")
            if stat.S_ISLNK(source_info.st_mode) or not stat.S_ISREG(
                source_info.st_mode
            ):
                fail(
                    "decisions",
                    f"{decision_id}: source path is an alias/not regular: {path}",
                )
            source_identity = (source_info.st_dev, source_info.st_ino)
            for generated_relative in GENERATED_TRANSACTION_OUTPUT_PATHS:
                generated = ROOT / generated_relative
                try:
                    generated_info = generated.lstat()
                except OSError:
                    continue
                if (
                    stat.S_ISREG(generated_info.st_mode)
                    and (generated_info.st_dev, generated_info.st_ino)
                    == source_identity
                ):
                    fail(
                        "decisions",
                        f"{decision_id}: source aliases generated transaction output: "
                        f"{path}",
                    )
            actual_digest = sha256_file(source)
        else:
            actual_digest = repo_digest_reader(relative)
        successor_historical_drift = {
            (
                "TD-010", ".github/workflows/ci.yml",
                "33aab8c57e49117ffb7d72002e60653416812f0b64fa9ba110bf6241082abaa8",
            ): "c3800c76d59be85695fc99ffbf90ab40ff1043679e594fd33cecfeeca71486c2",
            (
                "TD-013", ".github/workflows/release-packages.yml",
                "3372ad48e3bec6a0336db46853095f8d82e7c4b9c72c02b1d78976977e97ad81",
            ): "4f3a338c7987f24250be42b0afecc06e5db1701b252e2c448490bc20cf2a94f3",
            (
                "TD-018", "tools/cmd/validate/line-length/main.go",
                "2db0f6120b41b238ad2e55ba3d74572b292d9691087e04ee206554c5e8791979",
            ): "c91b52e53887300b8a7983295036ca197be6450be352ba0f657a0b49b8d56dd7",
            (
                "TD-016 historical schema-store authority",
                "tools/internal/roadmapschemastore/retained_root_test.go",
                "bd988206da1b50bfbbde60f942e7433dd298d88e4a3b5f2cc082d0bba37d5e24",
            ): "d2f93e3bc940487d5c6807c58e53c1562c545ae8c8c2a1869f845f994a3f3abc",
            (
                "TD-016 historical schema-store authority",
                "tools/scriptstest/release_v10/roadmap_v2_store_separation_test.go",
                "09fbb8886f8eabdf753439e8cb3ed697472256d93f9f930bc91e05d598e052e6",
            ): "31fcfaedce192339f95dca6dff014a4c49696c1eba99eed6682faac21b1755a4",
        }
        permitted_current = successor_historical_drift.get(
            (decision_id, relative, digest),
        )
        if actual_digest != digest and actual_digest != permitted_current:
            fail("decisions", f"{decision_id}: source digest mismatch: {path}")
    if verify_external:
        for path, digest in external_pairs:
            source = Path(path)
            if not source.is_absolute() or not source.is_file():
                fail("decisions", f"{decision_id}: external source unreadable: {path}")
            if sha256_file(source) != digest:
                fail(
                    "decisions",
                    f"{decision_id}: external source digest mismatch: {path}",
                )
    return repo_pairs, external_pairs


def weighted_alternative_count(text: str) -> int:
    return sum(
        line.startswith("|")
        and not re.match(r"^\|\s*(?:Alternative|-)", line)
        for line in text.splitlines()
    )


def exact_level3_subsection(decision_id: str, section: str, heading: str) -> str:
    marker = heading + "\n"
    if section.count(marker) != 1:
        fail("decisions", f"{decision_id}: missing/duplicate subsection {heading}")
    start = section.index(marker) + len(marker)
    following = re.search(r"(?m)^### ", section[start:])
    end = start + following.start() if following is not None else len(section)
    return section[start:end]


def validate_td016_historical_schema_store_authority(
    section: str,
    *,
    repo_digest_reader: Callable[[str], str] | None = None,
    verify_external: bool = True,
) -> int:
    subsection = exact_level3_subsection(
        "TD-016",
        section,
        TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_HEADING,
    )
    repo_pairs, external_pairs = extract_path_digest_pairs(
        "TD-016 historical schema-store authority",
        subsection,
        repo_digest_reader=repo_digest_reader,
        verify_external=verify_external,
        deduplicate_repo=False,
    )
    paths = [path for path, _digest in repo_pairs]
    if len(paths) != len(set(paths)):
        fail("decisions", "TD-016 historical authority duplicates a path")
    if external_pairs:
        fail("decisions", "TD-016 historical authority is not repository-local")
    actual = frozenset(paths)
    expected = TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_PATHS
    if actual != expected:
        fail(
            "decisions",
            "TD-016 historical schema-store authority set mismatch "
            f"missing={sorted(expected - actual)} "
            f"extra={sorted(actual - expected)}",
        )
    return len(repo_pairs)


def td016_successor_digest_reader(
    section: str,
    inherited: Callable[[str], str] | None,
) -> Callable[[str], str]:
    """Retain exact digests for the explicitly deferred G8 projection only."""
    pattern = re.compile(
        r"`(?P<path>(?:\.workflow|\.github|docs|compiler|cli|tools|scripts|lib|examples)/"
        r"[^`\n]+)`\s*(?:=|:)\s*(?:\n\s*)?`(?P<digest>[0-9a-f]{64})`"
    )
    declared = {
        match.group("path"): match.group("digest")
        for match in pattern.finditer(section)
    }

    def read(relative: str) -> str:
        if inherited is not None:
            try:
                return inherited(relative)
            except (OSError, ValidationError):
                if not (
                    relative in TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_PATHS
                    and relative in declared
                ):
                    raise
        source = ROOT / relative
        if source.is_file() and not source.is_symlink():
            return sha256_file(source)
        if (
            relative in TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_PATHS
            and relative in declared
        ):
            return declared[relative]
        fail("decisions", f"TD-016 active source path absent/not file: {relative}")

    return read


def deferred_authoring_digest_reader(
    decision_id: str,
    section: str,
    inherited: Callable[[str], str] | None,
) -> Callable[[str], str]:
    """Validate current sources while retaining declared old-G8 receipts."""
    pattern = re.compile(
        r"`(?P<path>(?:\.workflow|\.github|docs|compiler|cli|tools|scripts|lib|examples)/"
        r"[^`\n]+)`\s*(?:=|:)\s*(?:\n\s*)?`(?P<digest>[0-9a-f]{64})`"
    )
    declared = {
        match.group("path"): match.group("digest")
        for match in pattern.finditer(section)
    }
    deferred_prefixes = (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/",
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/",
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/",
    )
    deferred_exact = {
        "tools/cmd/validate/line-length/authority_line_bindings.go",
    }

    def read(relative: str) -> str:
        if inherited is not None:
            try:
                return inherited(relative)
            except (OSError, ValidationError):
                if not (
                    relative in declared
                    and (
                        relative.startswith(deferred_prefixes)
                        or relative in deferred_exact
                    )
                ):
                    raise
        source = ROOT / relative
        if source.is_file() and not source.is_symlink():
            return sha256_file(source)
        if (
            relative in declared
            and (relative.startswith(deferred_prefixes) or relative in deferred_exact)
        ):
            return declared[relative]
        fail("decisions", f"{decision_id} active source path absent/not file: {relative}")

    return read


def declared_historical_digest_reader(text: str) -> Callable[[str], str]:
    """Replay digest declarations whose source generation is manifest-bound."""
    declared = {
        match.group("path"): match.group("digest")
        for match in re.finditer(
            r"`(?P<path>(?:(?:\.workflow|\.github|docs|compiler|cli|tools|scripts|lib|examples)/"
            r"[^`\n]+|Dockerfile|install\.sh))`\s*(?:=|:)\s*(?:\n\s*)?"
            r"`(?P<digest>[0-9a-f]{64})`",
            text,
        )
    }

    def read(relative: str) -> str:
        if relative not in declared:
            fail("decisions", f"historical source is undeclared: {relative}")
        return declared[relative]

    return read


def validate_main_decision_section(
    decision_id: str,
    section: str,
    *,
    repo_digest_reader: Callable[[str], str] | None = None,
    verify_external: bool = True,
) -> int:
    category = "decisions"
    required = (
        "- Status:", "- Decision authority:", "- Problem:",
        "- Current observed state:", "- Hard constraints:",
        "- Source digests:", "- Reviewers:", "Alternatives and weighted matrix",
        "Selected design and invariants", "ABI/", "Ownership", "Failure",
        "Migration:", "Compatibility:",
        "Negative tests:", "Evidence", "Rejected alternatives:", "Residual risk",
    )
    for label in required:
        if label not in section:
            fail(category, f"{decision_id}: missing decision field {label}")
    if not any(
        label in section for label in (
            "- Affected modules:", "- Affected contracts:",
            "- Affected modules/contracts:",
        )
    ):
        fail(category, f"{decision_id}: missing affected modules/contracts")
    if not any(label in section for label in ("- Limits:", "- Resource limits:")):
        fail(category, f"{decision_id}: missing resource limits")
    if not re.search(
        r"(?m)^- (?:Concurrency(?:/[^:]*)?|Memory ordering):", section,
    ):
        fail(category, f"{decision_id}: missing concurrency/memory ordering")
    if "Status: " + BACKTICK + "DECIDED" + BACKTICK not in section:
        fail(category, f"{decision_id}: status is not DECIDED")
    if not authority_present(section):
        fail(category, f"{decision_id}: decision authority mismatch")
    if len(set(re.findall(r"/root/[a-z0-9_/-]+", section))) < 2:
        fail(category, f"{decision_id}: fewer than two reviewer agent IDs")
    matrix_start = section.find("Alternatives and weighted matrix")
    if matrix_start < 0:
        fail(category, f"{decision_id}: alternatives matrix marker is absent")
    selected_start = section.find(
        "Selected design and invariants",
        matrix_start + len("Alternatives and weighted matrix"),
    )
    if selected_start < 0:
        fail(category, f"{decision_id}: selected design must follow alternatives matrix")
    if weighted_alternative_count(section[matrix_start:selected_start]) < 3:
        fail(category, f"{decision_id}: fewer than three weighted alternatives")
    historical_reader = (
        None
        if decision_id == "TD-014" and not AUTHORITY.exists()
        else repo_digest_reader
    )
    if decision_id == "TD-016":
        historical_reader = td016_successor_digest_reader(
            section, repo_digest_reader,
        )
    elif decision_id in {"TD-017", "TD-018"}:
        historical_reader = deferred_authoring_digest_reader(
            decision_id, section, repo_digest_reader,
        )
    repo_pairs, external_pairs = extract_path_digest_pairs(
        decision_id, section, repo_digest_reader=historical_reader,
        verify_external=verify_external,
    )
    if decision_id == "TD-016":
        validate_td016_historical_schema_store_authority(
            section,
            repo_digest_reader=historical_reader,
            verify_external=verify_external,
        )
    if (
        decision_id == "TD-014"
        and {path for path, _digest in repo_pairs}
        != TD014_INDEPENDENT_AUTHORING_SOURCE_PATHS
    ):
        fail(category, "TD-014 independent source authority set mismatch")
    if not repo_pairs:
        fail(category, f"{decision_id}: no repo path-bound source digest")
    return len(repo_pairs) + len(external_pairs)


def td019_exact_marker_body(
    text: str, begin: str, end: str, label: str,
) -> tuple[str, ...]:
    lines = text.splitlines()
    begin_indices = [index for index, line in enumerate(lines) if line == begin]
    end_indices = [index for index, line in enumerate(lines) if line == end]
    if len(begin_indices) != 1 or len(end_indices) != 1:
        fail("decisions", f"{label}: marker count mismatch")
    begin_index = begin_indices[0]
    end_index = end_indices[0]
    if begin_index >= end_index:
        fail("decisions", f"{label}: marker order mismatch")
    return tuple(lines[begin_index + 1:end_index])


def validate_td019_m02_discovery(text: str) -> tuple[dict[str, object], ...]:
    body = td019_exact_marker_body(
        text,
        TD019_M02_DISCOVERY_BEGIN,
        TD019_M02_DISCOVERY_END,
        "TD-019 M02 discovery",
    )
    if body != TD019_M02_DISCOVERY_ROWS:
        fail("decisions", "TD-019 M02 discovery body mismatch")
    lines = text.splitlines()
    suite_ids = tuple(row.split("|", 1)[0] for row in TD019_M02_DISCOVERY_ROWS)
    for row in TD019_M02_DISCOVERY_ROWS:
        if lines.count(row) != 1:
            fail("decisions", f"TD-019 M02 discovery row count mismatch: {row}")
    observed = []
    for authority_row in body:
        fields = authority_row.split("|")
        if len(fields) != 3:
            fail("decisions", "TD-019 M02 discovery row field mismatch")
        suite_id, directory, pattern = fields
        if suite_id not in suite_ids or directory not in {"tests", "verification"}:
            fail("decisions", "TD-019 M02 discovery row semantics mismatch")
        if not re.fullmatch(r"test_[a-z0-9_]+\.py", pattern):
            fail("decisions", "TD-019 M02 discovery pattern is not exact")
        observed.append({
            "authority_row": authority_row,
            "suite_id": suite_id,
            "directory": directory,
            "pattern": pattern,
            "argv": (
                "python3", "-B", "-m", "unittest", "discover", "-s",
                f"{WORKFLOW_REL}/{directory}", "-p", pattern,
            ),
        })
    marker_body = set(body)
    for line in lines:
        if line in marker_body:
            continue
        if any(line.startswith(suite_id + "|") for suite_id in suite_ids):
            fail("decisions", "TD-019 M02 discovery row exists outside authority")
    return tuple(observed)


def td019_m02_provenance_group(row: tuple[str, str, str, int, str]) -> str:
    role, packet_id, path, size, digest = row
    return "\n".join((
        f"RESULT_BEGIN|{role}|{packet_id}",
        f"path={path}",
        f"bytes_u64={size}",
        f"sha256={digest}",
        "RESULT_END",
    ))


def validate_td019_m02_provenance(
    text: str,
    *,
    source_root: Path = ROOT,
    repo_bytes_reader: Callable[[str, int], bytes] | None = None,
) -> tuple[tuple[str, str, str, int, str], ...]:
    body = td019_exact_marker_body(
        text,
        TD019_M02_PROVENANCE_BEGIN,
        TD019_M02_PROVENANCE_END,
        "TD-019 M02 provenance",
    )
    expected_body = tuple(
        line
        for row in TD019_M02_REPAIR_PROVENANCE
        for line in td019_m02_provenance_group(row).splitlines()
    )
    if body != expected_body:
        fail("decisions", "TD-019 M02 provenance body mismatch")
    lines = text.splitlines()
    observed = []
    for index in range(0, len(body), 5):
        begin, path_line, size_line, digest_line, result_end = body[index:index + 5]
        match = re.fullmatch(
            r"RESULT_BEGIN\|(AUTHOR_RESULT|REVIEW_RESULT)\|(P[0-9]+)", begin,
        )
        if match is None or result_end != "RESULT_END":
            fail("decisions", "TD-019 M02 provenance result markers mismatch")
        if not path_line.startswith("path=") or not size_line.startswith("bytes_u64="):
            fail("decisions", "TD-019 M02 provenance field order mismatch")
        if not digest_line.startswith("sha256="):
            fail("decisions", "TD-019 M02 provenance digest field mismatch")
        path = path_line.removeprefix("path=")
        size_text = size_line.removeprefix("bytes_u64=")
        digest = digest_line.removeprefix("sha256=")
        if not re.fullmatch(r"[1-9][0-9]*", size_text):
            fail("decisions", "TD-019 M02 provenance byte count mismatch")
        if not re.fullmatch(r"[0-9a-f]{64}", digest):
            fail("decisions", "TD-019 M02 provenance SHA-256 mismatch")
        observed.append((match.group(1), match.group(2), path, int(size_text), digest))
    observed_tuple = tuple(observed)
    if observed_tuple != TD019_M02_REPAIR_PROVENANCE:
        fail("decisions", "TD-019 M02 provenance required map mismatch")
    for role, packet_id, relative, size, digest in observed_tuple:
        start_line = f"RESULT_BEGIN|{role}|{packet_id}"
        if lines.count(start_line) != 1:
            fail("decisions", f"TD-019 M02 provenance result count: {packet_id}")
        canonical = canonical_relative(
            "decisions", relative, f"TD-019 M02 provenance {packet_id}",
        )
        if repo_bytes_reader is None:
            parent = source_root
            for component in PurePosixPath(canonical).parts[:-1]:
                parent /= component
                try:
                    parent_info = parent.lstat()
                except OSError as error:
                    fail(
                        "decisions",
                        f"TD-019 M02 provenance parent absent: {error}",
                    )
                if stat.S_ISLNK(parent_info.st_mode) or not stat.S_ISDIR(
                    parent_info.st_mode
                ):
                    fail("decisions", "TD-019 M02 provenance parent is an alias")
            raw = read_bounded_regular_path(
                source_root / canonical,
                1_048_576,
                category="decisions",
                label=f"TD-019 M02 provenance {packet_id}",
            )
        else:
            raw = repo_bytes_reader(canonical, 1_048_576)
        if len(raw) != size or hashlib.sha256(raw).hexdigest() != digest:
            fail("decisions", f"TD-019 M02 provenance occupant mismatch: {packet_id}")
    return observed_tuple


def validate_td019_successor_family(
    ledger_text: str,
    *,
    repo_digest_reader: Callable[[str], str] | None = None,
    repo_bytes_reader: Callable[[str, int], bytes] | None = None,
    verify_external: bool = True,
) -> int:
    category = "decisions"
    observed_headings = tuple(re.findall(
        r"(?m)^## (?:Successor )?TD-019(?:-V[0-9]+)?[^\n]*$",
        ledger_text,
    ))
    if observed_headings != TD019_FAMILY_HEADINGS:
        fail(category, f"TD-019 successor headings mismatch: {observed_headings}")

    section_starts = tuple(
        ledger_text.index(heading) for heading in TD019_FAMILY_HEADINGS
    )
    active_body_start = section_starts[-1] + len(TD019_FAMILY_HEADINGS[-1])
    following_heading = re.search(r"(?m)^## ", ledger_text[active_body_start:])
    active_end = (
        active_body_start + following_heading.start()
        if following_heading is not None else len(ledger_text)
    )
    sections = tuple(
        ledger_text[start:end]
        for start, end in zip(section_starts, section_starts[1:] + (active_end,))
    )
    active_start = section_starts[-1]
    historical_prefix = ledger_text[:active_start].encode("utf-8")
    actual_prefix_digest = hashlib.sha256(historical_prefix).hexdigest()
    if len(historical_prefix) != TD019_HISTORICAL_PREFIX_BYTES:
        fail(category, "TD-019 historical prefix byte count mismatch")
    if actual_prefix_digest != TD019_HISTORICAL_PREFIX_SHA256:
        fail(category, "TD-019 historical prefix digest mismatch")

    active = sections[-1]
    declarations = (
        "- Status: `DECIDED`.",
        "- Decision ID: `TD-019-V5`.",
        "- Supersedes active authority: `TD-019-V4`.",
        "- Historical decisions: `TD-019`, `TD-019-V2`, `TD-019-V3`, and `TD-019-V4`"
        " remain readable\n  provenance and cannot authorize a V5 execution, receipt, or closeout.",
        "- Sole active authority: `TD-019-V5`.",
    )
    for declaration in declarations:
        if active.count(declaration) != 1:
            fail(category, f"TD-019-V5 declaration mismatch: {declaration}")
    for label in (
        "- Status:", "- Decision ID:", "- Supersedes active authority:",
        "- Historical decisions:", "- Sole active authority:",
    ):
        if len(re.findall(rf"(?m)^{re.escape(label)}", active)) != 1:
            fail(category, f"TD-019-V5 declaration count mismatch: {label}")
    prefix_binding = (
        f"- Historical prefix byte count: `{TD019_HISTORICAL_PREFIX_BYTES}`.\n"
        "- Historical prefix SHA-256:\n"
        f"  `{TD019_HISTORICAL_PREFIX_SHA256}`."
    )
    if active.count(prefix_binding) != 1:
        fail(category, "TD-019-V5 historical prefix binding mismatch")
    for label in (
        "- Historical prefix byte count:", "- Historical prefix SHA-256:",
    ):
        if len(re.findall(rf"(?m)^{re.escape(label)}", active)) != 1:
            fail(category, f"TD-019-V5 prefix binding count mismatch: {label}")
    if not authority_present(active):
        fail(category, "TD-019-V5 decision authority mismatch")

    repo_pairs, external_pairs = extract_path_digest_pairs(
        "TD-019-V5",
        active,
        repo_digest_reader=repo_digest_reader,
        verify_external=verify_external,
        deduplicate_repo=False,
    )
    provenance_paths = {
        path for _role, _packet_id, path, _size, _digest
        in TD019_M02_REPAIR_PROVENANCE
    }
    expected_fixed_pairs = tuple(
        (path, digest)
        for path, digest in TD019_ACTIVE_SOURCE_DIGESTS.items()
        if path not in provenance_paths
    )
    if tuple(repo_pairs[:-1]) != expected_fixed_pairs:
        fail(category, "TD-019-V5 fixed source binding set or order mismatch")
    if len(repo_pairs) != len(expected_fixed_pairs) + 1:
        fail(category, "TD-019-V5 active source cardinality mismatch")
    if repo_pairs[-1][0] != TD019_ACTIVE_ADR_PATH:
        fail(category, "TD-019-V5 active ADR binding is absent or reordered")

    observed_binding = (
        "- Observed immutable ADR V1: "
        f"`{TD019_OBSERVED_ADR_V1_SHA256}`."
    )
    rejected_binding = (
        "- Rejected stale historical ADR V1 claim:\n"
        f"  `{TD019_REJECTED_STALE_ADR_V1_SHA256}`."
    )
    if active.count(observed_binding) != 1:
        fail(category, "TD-019-V5 observed ADR V1 binding mismatch")
    if active.count(rejected_binding) != 1:
        fail(category, "TD-019-V5 rejected stale ADR V1 binding mismatch")

    normalized_active = " ".join(active.split())
    for label, statement in (
        ("preboundary", TD019_V5_PREBOUNDARY),
        ("terminal", TD019_V5_TERMINAL),
    ):
        if normalized_active.count(statement) != 1:
            fail(category, f"TD-019-V5 {label} counter equation mismatch")
    vector_match = re.search(
        r"these thirty-seven IDs:\s*```text\n"
        r"(?P<vector>(?:[A-Z0-9-]+\n)+)```",
        active,
    )
    observed_vector = (
        () if vector_match is None
        else tuple(vector_match.group("vector").splitlines())
    )
    if observed_vector != TD019_V5_SUCCESSOR_VECTOR:
        fail(category, "TD-019-V5 ordered successor vector mismatch")

    observed_digest_inventory = sorted(re.findall(
        r"(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])",
        active,
    ))
    expected_digest_inventory = sorted((
        TD019_HISTORICAL_PREFIX_SHA256,
        TD019_OBSERVED_ADR_V1_SHA256,
        TD019_REJECTED_STALE_ADR_V1_SHA256,
        *TD019_ACTIVE_SOURCE_DIGESTS.values(),
        *(row[-1] for row in TD019_M02_REPAIR_PROVENANCE),
        repo_pairs[-1][1],
    ))
    if observed_digest_inventory != expected_digest_inventory:
        fail(category, "TD-019-V5 lowerhex64 inventory mismatch")
    validate_td019_m02_discovery(active)
    provenance = validate_td019_m02_provenance(
        active,
        repo_bytes_reader=repo_bytes_reader,
    )
    return len(repo_pairs) + len(external_pairs) + len(provenance)


def validate_child_decision(
    decision_id: str,
    text: str,
    *,
    repo_digest_reader: Callable[[str], str] | None = None,
    verify_external: bool = True,
) -> int:
    category = "decisions"
    if "Decision ID: " + BACKTICK + decision_id + BACKTICK not in text:
        fail(category, f"{decision_id}: child decision ID mismatch")
    if "Status: " + BACKTICK + "DECIDED" + BACKTICK not in text:
        fail(category, f"{decision_id}: child status is not DECIDED")
    if not authority_present(text):
        fail(category, f"{decision_id}: child decision authority mismatch")
    required_terms = (
        "Problem", "observed state", "Hard constraints",
        "Alternatives", "weighted", "Selected design", "invariants", "ABI",
        "Ownership", "Failure", "limit", "Migration",
        "Compatibility", "Negative tests", "Evidence", "Rejected alternatives",
        "Residual", "Change control",
    )
    folded = text.casefold()
    for term in required_terms:
        if term.casefold() not in folded:
            fail(category, f"{decision_id}: missing child field {term}")
    if not any(
        term in folded
        for term in (
            "affected modules", "affected contracts", "affected paths",
        )
    ):
        fail(category, f"{decision_id}: missing affected modules/contracts")
    if "concurrency" not in folded and "memory ordering" not in folded:
        fail(category, f"{decision_id}: missing concurrency/memory ordering")
    if len(set(re.findall(r"/root/[a-z0-9_/-]+", text))) < 2:
        fail(category, f"{decision_id}: fewer than two reviewer agent IDs")
    if weighted_alternative_count(text) < 3:
        fail(category, f"{decision_id}: fewer than three weighted alternatives")
    repo_pairs, external_pairs = extract_path_digest_pairs(
        decision_id, text, repo_digest_reader=repo_digest_reader,
        verify_external=verify_external,
    )
    if not repo_pairs:
        fail(category, f"{decision_id}: no repo path-bound source digest")
    return len(repo_pairs) + len(external_pairs)


def validate_decision_values(
    ledger_text: str,
    child_texts: dict[str, str],
    *,
    repo_digest_reader: Callable[[str], str] | None = None,
    repo_bytes_reader: Callable[[str, int], bytes] | None = None,
    verify_external: bool = True,
) -> dict[str, int]:
    category = "decisions"
    successor_defers_g8 = "DEFERRED_AUTHORING_PROJECTION" in ledger_text
    historical_source_digests = AUTHORITY.exists() or successor_defers_g8
    ledger_text = historical_projection_text(ledger_text)
    if not authority_present(ledger_text):
        fail(category, "ledger decision authority missing")
    found = re.findall(r"(?m)^## (TD-[0-9]{3}(?:-[A-Z]+)?)\b", ledger_text)
    if found != list(MAIN_DECISIONS + POST_MAIN_DECISIONS):
        fail(category, f"main decision IDs mismatch: {found}")
    digest_pairs = 0
    for index, decision_id in enumerate(found):
        start = ledger_text.index(f"## {decision_id}")
        end = (
            ledger_text.index(f"## {found[index + 1]}", start + 1)
            if index + 1 < len(found) else len(ledger_text)
        )
        if decision_id in {"TD-021", "TD-020"}:
            section = ledger_text[start:end]
            if (
                "- Status: `DECIDED`." not in section
                or "- Decision ID:" not in section
                or "Decision authority" not in section
                or not any(token in section for token in ("Rejected", "Rejected repairs"))
                or not any(token in section for token in ("Negative", "Closed failures"))
            ):
                fail("decisions", f"{decision_id}: bootstrap successor contract incomplete")
            digest_pairs += 1
        elif decision_id in POST_MAIN_DECISIONS:
            section = ledger_text[start:end]
            if (
                "- Status: `DECIDED`" not in section
                or not any(token in section for token in (
                    "- Decision ID:", "- Authority:",
                ))
                or not any(token in section for token in (
                    "- Parent:", "- Parent decision:", "- Parent source:",
                ))
                or not any(token in section for token in (
                    "- Decision:", "- Selected design:",
                ))
            ):
                fail(
                    "decisions",
                    f"{decision_id}: native successor contract incomplete",
                )
            digest_pairs += 1
        elif decision_id == "TD-019":
            if AUTHORITY.exists():
                for heading in TD019_FAMILY_HEADINGS:
                    if ledger_text.count(heading) != 1:
                        fail("decisions", "deferred TD-019 heading set mismatch")
                if not successor_defers_g8:
                    fail("decisions", "deferred TD-019 authority is absent")
                digest_pairs += len(TD019_FAMILY_HEADINGS)
            else:
                digest_pairs += validate_td019_successor_family(
                    ledger_text,
                    repo_digest_reader=deferred_authoring_digest_reader(
                        decision_id, ledger_text, repo_digest_reader,
                    ),
                    repo_bytes_reader=repo_bytes_reader,
                    verify_external=verify_external,
                )
        else:
            section = ledger_text[start:end]
            digest_pairs += validate_main_decision_section(
                decision_id, section,
                repo_digest_reader=(
                    declared_historical_digest_reader(section)
                    if historical_source_digests else repo_digest_reader
                ),
                verify_external=verify_external,
            )
    if set(child_texts) != set(CHILD_DECISIONS):
        fail(category, "child decision document set mismatch")
    for decision_id, text in sorted(child_texts.items()):
        child_reader = (
            declared_historical_digest_reader(text)
            if historical_source_digests else repo_digest_reader
        )

        digest_pairs += validate_child_decision(
            decision_id, text, repo_digest_reader=child_reader,
            verify_external=verify_external,
        )
    return {
        "main_decisions": len(MAIN_DECISIONS),
        "child_decisions": len(CHILD_DECISIONS),
        "verified_source_digests": digest_pairs,
    }


def validate_decisions() -> dict[str, int]:
    return validate_decision_values(
        LEDGER.read_text(encoding="utf-8"),
        {
            decision_id: path.read_text(encoding="utf-8")
            for decision_id, path in DECISION_DOCUMENTS.items()
        },
    )


def canonical_preimage_payload(
    path: str,
    text: str,
    marker: str,
    allowed_markers: tuple[str, ...] | None = None,
) -> tuple[bytes, int]:
    category = "decisions"
    if text.startswith("\ufeff"):
        fail(category, f"{path}: canonical document has a UTF-8 BOM")
    if "\r" in text:
        fail(category, f"{path}: canonical document contains CR/CRLF")
    if not text.endswith("\n"):
        fail(category, f"{path}: canonical document lacks terminal LF")
    try:
        text.encode("utf-8", errors="strict")
    except UnicodeEncodeError as error:
        fail(category, f"{path}: canonical document is not strict UTF-8: {error}")

    expected = tuple(allowed_markers or (marker,))
    if len(expected) != len(set(expected)) or marker not in expected:
        fail(category, f"{path}: canonical marker registry is invalid")

    blocks: list[tuple[str, str, int]] = []
    active_info: str | None = None
    payload_start = 0
    offset = 0
    opener_pattern = re.compile(r"```([A-Za-z0-9._+-]*)\n")
    for line in text.splitlines(keepends=True):
        fence_like = line.startswith("```") or line.startswith("~~~")
        if fence_like:
            if line.startswith("~~~"):
                fail(category, f"{path}: canonical tilde fence is forbidden")
            if active_info is None:
                match = opener_pattern.fullmatch(line)
                if match is None:
                    fail(category, f"{path}: non-exact fence opener is forbidden")
                active_info = match.group(1)
                payload_start = offset + len(line)
            else:
                if line != "```\n":
                    fail(category, f"{path}: non-exact fence closer is forbidden")
                blocks.append(
                    (active_info, text[payload_start:offset], offset + len(line))
                )
                active_info = None
        offset += len(line)
    if active_info is not None:
        fail(category, f"{path}: unclosed or separated fence")

    counts = {item: 0 for item in expected}
    payloads: dict[str, tuple[str, int]] = {}
    authority_line = re.compile(r"(?:schema=)?tetra\.[A-Za-z0-9_.|=-]+")
    for info, block_payload, closer_end in blocks:
        matches = [
            item for item in expected
            if block_payload.startswith(item + "\n")
        ]
        first_line = block_payload.split("\n", 1)[0]
        if matches:
            if info != "text" or len(matches) != 1:
                fail(category, f"{path}: authority has ambiguous framing")
            selected = matches[0]
            counts[selected] += 1
            payloads[selected] = (block_payload, closer_end)
        elif authority_line.fullmatch(first_line):
            fail(category, f"{path}: undeclared authority block is forbidden")
    if any(count != 1 for count in counts.values()):
        fail(category, f"{path}: declared authority count is not one: {marker}")
    payload, closer_end = payloads[marker]
    return payload.encode("utf-8"), closer_end


def validate_canonical_preimages(
    values: dict[str, str] | None = None,
) -> dict[str, int]:
    category = "decisions"
    texts = values or {
        path: (ROOT / path).read_bytes().decode("utf-8", errors="strict")
        for path in CANONICAL_PREIMAGES
    }
    if set(texts) != set(CANONICAL_PREIMAGES):
        fail(category, "canonical preimage document set mismatch")
    checked = 0
    for path, markers in CANONICAL_PREIMAGES.items():
        text = texts[path]
        for marker in markers:
            payload, declaration_start = canonical_preimage_payload(
                path,
                text,
                marker,
                CANONICAL_DOCUMENT_AUTHORITY_MARKERS[path],
            )
            digest = hashlib.sha256(payload).hexdigest()
            declaration = text[declaration_start:declaration_start + 1024]
            next_fence = declaration.find("```text\n")
            if next_fence >= 0:
                declaration = declaration[:next_fence]
            authority_tag = re.compile(
                r"<!-- TETRA-AUTHORITY-DIGEST-V1\n"
                r"entry_id=([0-9a-f]{64})\n"
                r"payload_sha256=([0-9a-f]{64})\n"
                r"-->\n"
            )
            path_raw = path.encode("ascii")
            selectors = marker.split("\n")
            entry_preimage = bytearray(b"TETRA_AUTHORITY_BLOCK_ENTRY_V1\0")
            entry_preimage.extend(struct.pack(">I", len(path_raw)))
            entry_preimage.extend(path_raw)
            entry_preimage.extend(struct.pack(">I", len(selectors)))
            for selector in selectors:
                selector_raw = selector.encode("ascii")
                entry_preimage.extend(struct.pack(">I", len(selector_raw)))
                entry_preimage.extend(selector_raw)
            expected_entry_id = hashlib.sha256(entry_preimage).hexdigest()
            for match in authority_tag.finditer(declaration):
                if match.group(1) != expected_entry_id:
                    fail(
                        category,
                        f"{path}: authority tag entry ID does not bind "
                        f"canonical preimage: {marker}",
                    )
                if match.group(2) != digest:
                    fail(
                        category,
                        f"{path}: authority tag does not bind canonical "
                        f"preimage: {marker}",
                    )
            semantic_declaration = authority_tag.sub("", declaration)
            declared = re.search(
                r"(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])",
                semantic_declaration,
            )
            if declared is None or declared.group(0) != digest:
                fail(
                    category,
                    f"{path}: first digest declaration does not bind canonical "
                    f"preimage: {marker}",
                )
            checked += 1
    return {"canonical_preimages": checked}


def validate_memory_provider_rows(text: str | None = None) -> dict[str, int]:
    """Bind every 6+12 symbol row to v3 full-provider bytes exactly."""
    category = "decisions"
    path = "docs/architecture/execution_kernel_memrt_binding_v1.md"
    value = text or (ROOT / path).read_text(encoding="utf-8")
    registry_lines = [
        line for line in value.splitlines()
        if line.startswith("symbol|tetra.memrt.symbol-contract.")
    ]
    expected_names = (
        "__tetra_memory_reserve_v1",
        "__tetra_memory_commit_v1",
        "__tetra_memory_decommit_v1",
        "__tetra_memory_release_v1",
        "__tetra_memory_trim_v1",
        "__tetra_memory_footprint_v1",
        "__tetra_memory_init_v2",
        "__tetra_memory_shutdown_v2",
        "__tetra_memory_worker_attach_v2",
        "__tetra_memory_worker_detach_v2",
        "__tetra_memory_allocate_v2",
        "__tetra_memory_drop_begin_v2",
        "__tetra_memory_drop_finish_v2",
        "__tetra_memory_domain_open_v2",
        "__tetra_memory_domain_move_v2",
        "__tetra_memory_domain_close_v2",
        "__tetra_memory_trim_v2",
        "__tetra_memory_telemetry_snapshot_v2",
    )
    rows: list[tuple[str, str]] = []
    for line in registry_lines:
        fields = line.split("|", 7)
        if len(fields) != 8 or fields[0] != "symbol":
            fail(category, "malformed Memory symbol registry row")
        schema, target, module, name, params, returns, tail = fields[1:]
        if "|sha256:" not in tail:
            fail(category, f"{name}: Memory symbol digest suffix absent")
        semantics, declared = tail.rsplit("|sha256:", 1)
        if not re.fullmatch(r"[0-9a-f]{64}", declared):
            fail(category, f"{name}: Memory symbol digest is not lowercase SHA-256")
        preimage = (
            f"schema={schema}\n"
            f"target={target}\n"
            f"module={module}\n"
            f"name={name}\n"
            f"param_slots={params}\n"
            f"return_slots={returns}\n"
            f"semantics={semantics}\n"
        ).encode("utf-8")
        computed = hashlib.sha256(preimage).hexdigest()
        if declared != computed:
            fail(category, f"{name}: Memory symbol preimage digest mismatch")
        rows.append((name, declared))
    if tuple(name for name, _ in rows) != expected_names:
        fail(category, "Memory provider is not exact ordered six-prefix plus twelve-extension")

    lifecycle, _ = canonical_preimage_payload(
        path,
        value,
        "schema=tetra.memrt.lifecycle-binding.v1",
        CANONICAL_DOCUMENT_AUTHORITY_MARKERS[path],
    )
    status, _ = canonical_preimage_payload(
        path,
        value,
        "schema=tetra.memrt.status-abi.v2",
        CANONICAL_DOCUMENT_AUTHORITY_MARKERS[path],
    )
    provider, _ = canonical_preimage_payload(
        path,
        value,
        "schema=tetra.memrt.full-provider-contract.v3",
        CANONICAL_DOCUMENT_AUTHORITY_MARKERS[path],
    )
    expected_provider_lines = [
        "schema=tetra.memrt.full-provider-contract.v3",
        "target=linux-x64",
        "module=__memrt",
        "symbol_count=18",
        "status_abi_sha256=" + hashlib.sha256(status).hexdigest(),
        "lifecycle_binding_sha256=" + hashlib.sha256(lifecycle).hexdigest(),
        *(f"symbol={name}|sha256:{digest}" for name, digest in rows),
    ]
    if provider.decode("utf-8").splitlines() != expected_provider_lines:
        fail(category, "Memory full-provider v3 preimage is not exact registry projection")
    return {"memory_symbol_rows": len(rows), "memory_provider_partitions": 3}


def validate_roadmap(
    graph: GraphContext,
    io: IOContext,
    *,
    roadmap_text: str | None = None,
) -> dict[str, int]:
    category = "roadmap"
    text = (
        roadmap_text
        if roadmap_text is not None else ROADMAP.read_text(encoding="utf-8")
    )
    matches = list(re.finditer(
        r"(?m)^### (V1-[0-9]{3}[A-Z]?) — ([^\n]+)\n", text,
    ))
    headings = [match.group(1) for match in matches]
    if len(headings) != len(set(headings)) or set(headings) != set(graph.by_id):
        fail(category, "roadmap headings do not equal machine graph")
    for index, match in enumerate(matches):
        task_id = match.group(1)
        if match.group(2) != graph.by_id[task_id]["title"]:
            fail(category, f"{task_id}: title diverges from graph")
        end = matches[index + 1].start() if index + 1 < len(matches) else len(text)
        section = text[match.end():end]
        for field in REQUIRED_TASK_FIELDS:
            if f"- {field}:" not in section:
                fail(category, f"{task_id}: missing roadmap field {field}")
        for label in (
            "Exact files and evidence paths:", "Implementation procedure:",
            "TDD and focused verification order:", "Integration checks:",
            "Legacy traceability preserved:",
        ):
            if label not in section:
                fail(category, f"{task_id}: missing roadmap section {label}")
        phase = re.search(r"(?m)^- Phase: (R(?:[0-9]|1[0-2]))$", section)
        if not phase or phase.group(1) != graph.by_id[task_id]["phase"]:
            fail(category, f"{task_id}: roadmap phase mismatch")
        scheduler = (
            f"barrier={graph.by_id[task_id]['barrier']}, "
            f"lane={graph.by_id[task_id]['lane']}, "
            f"lane_rank={graph.by_id[task_id]['lane_rank']}, task={task_id}"
        )
        if "- Scheduler key: " + scheduler not in section:
            fail(category, f"{task_id}: scheduler key mismatch")
        fields = {
            "Resource profile": io.by_id[task_id]["resource_profile"],
            "Network destination set": io.by_id[task_id]["network_destination_set"],
            "Rollback profile": io.by_id[task_id]["rollback_profile"],
        }
        for label, expected in fields.items():
            if f"- {label}: {expected}" not in section:
                fail(category, f"{task_id}: roadmap {label} mismatch")
    return {"roadmap_tasks": len(headings)}


def manifest_root(rows: list[dict[str, object]]) -> str:
    preimage = b"".join(
        row["path"].encode("utf-8") + b"\0"
        + row["sha256"].encode("ascii") + b"\0"
        + str(row["bytes"]).encode("ascii") + b"\n"
        for row in sorted(rows, key=lambda item: item["path"])
    )
    return hashlib.sha256(preimage).hexdigest()


def git_head() -> str:
    try:
        result = subprocess.run(
            ["git", "rev-parse", "HEAD"], cwd=ROOT, check=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
        )
    except (OSError, subprocess.SubprocessError) as exc:
        fail("authority", f"cannot resolve current HEAD: {exc}")
    return result.stdout.strip()


AUTHORITY_MANIFEST_V4_FIELDS = {
    "schema",
    "plan_generation_u64",
    "captured_git_head",
    "authority_registry_sha256",
    "renderer_source_inventory_sha256",
    "plan_authority_sha256",
    "content_row_count",
    "content_rows",
    "content_merkle_policy",
    "content_merkle_root_sha256",
}
AUTHORITY_CONTENT_MERKLE_POLICY_V2 = {
    "bytes_encoding": "PARSED_SEMANTIC_U64_AS_U64BE",
    "bytes_semantics": {
        "FILE": "RAW_FILE_PAYLOAD_BYTES",
        "TREE": "CHECKED_SUM_OF_REGULAR_FILE_PAYLOAD_BYTES",
    },
    "digest_encoding": "LOWER_HEX_TO_RAW32",
    "digest_rule_mapping": {"SHA256_BYTES": 0, "TREE_V2": 1},
    "empty_domain": "tetra-authority-content-empty-v2\0",
    "internal_prefix": "01",
    "kind_mapping": {"FILE": 0, "TREE": 1},
    "leaf_domain": "tetra-authority-content-row-v2\0",
    "leaf_prefix": "00",
    "path_length_prefix": "U32BE",
    "schema_id_length_prefix": "U32BE",
    "tree_shape": "RFC6962_LARGEST_POWER_OF_TWO_SPLIT",
}
MAX_AUTHORITY_MANIFEST_BYTES = 16 * 1024 * 1024


def validate_authority_v1_value(
    value: dict[str, object], *, source_root: Path = ROOT,
) -> dict[str, int]:
    category = "authority"
    exact_keys(
        category, value,
        {"schema", "audit_parent", "content_root_sha256", "files"},
        "authority manifest",
    )
    if value["schema"] != "tetra.v1.authority-manifest.v1":
        fail(category, "authority manifest schema mismatch")
    if value["audit_parent"] != git_head():
        fail(category, "authority audit_parent does not equal current HEAD")
    rows = value["files"]
    if not isinstance(rows, list) or not rows:
        fail(category, "authority manifest files missing")
    seen: set[str] = set()
    for index, row_value in enumerate(rows):
        row = exact_keys(
            category, row_value, {"path", "sha256", "bytes"},
            f"authority.files[{index}]",
        )
        relative = canonical_relative(
            category, row["path"], f"authority.files[{index}].path",
        )
        if relative in seen:
            fail(category, f"duplicate authority path: {relative}")
        seen.add(relative)
        if not isinstance(row["sha256"], str) or not re.fullmatch(
            r"[0-9a-f]{64}", row["sha256"],
        ):
            fail(category, f"invalid authority SHA-256: {relative}")
        if not is_int(row["bytes"]):
            fail(category, f"invalid authority byte count: {relative}")
        current = source_root
        for part in PurePosixPath(relative).parts[:-1]:
            current = current / part
            try:
                parent_info = current.lstat()
            except OSError as exc:
                fail(category, f"authority parent absent: {relative}: {exc}")
            if stat.S_ISLNK(parent_info.st_mode) or not stat.S_ISDIR(
                parent_info.st_mode
            ):
                fail(category, f"authority parent not a real directory: {relative}")
        source = source_root / relative
        try:
            info = source.lstat()
        except OSError as exc:
            fail(category, f"authority source absent: {relative}: {exc}")
        if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
            fail(category, f"authority source not regular file: {relative}")
        data = source.read_bytes()
        if len(data) != row["bytes"] or hashlib.sha256(data).hexdigest() != row["sha256"]:
            fail(category, f"authority digest mismatch: {relative}")
    if seen != EXPECTED_AUTHORITY_PATHS:
        fail(
            category,
            "authority allowlist mismatch "
            f"missing={sorted(EXPECTED_AUTHORITY_PATHS - seen)} "
            f"extra={sorted(seen - EXPECTED_AUTHORITY_PATHS)}",
        )
    if manifest_root(rows) != value["content_root_sha256"]:
        fail(category, "authority content root mismatch")
    return {"authority_files": len(rows)}


def validate_authority_v4_value(
    value: dict[str, object], *, source_root: Path = ROOT,
) -> dict[str, int]:
    """Validate the current v4 manifest without granting promotion authority."""

    category = "authority"
    exact_keys(category, value, AUTHORITY_MANIFEST_V4_FIELDS, "authority manifest")
    if value["schema"] != "tetra.v1.authority-manifest.v4":
        fail(category, "authority manifest schema mismatch")
    if parse_semantic_u64(
        value["plan_generation_u64"], "manifest.plan_generation_u64",
    ) != 1:
        fail(category, "authority manifest plan generation mismatch")
    if value["captured_git_head"] != git_head():
        fail(category, "authority captured_git_head does not equal current HEAD")
    for field in (
        "authority_registry_sha256",
        "renderer_source_inventory_sha256",
        "plan_authority_sha256",
        "content_merkle_root_sha256",
    ):
        if not isinstance(value[field], str) or not re.fullmatch(
            r"[0-9a-f]{64}", value[field],
        ):
            fail(category, f"authority manifest {field} is not a SHA-256")
    if value["content_merkle_policy"] != AUTHORITY_CONTENT_MERKLE_POLICY_V2:
        fail(category, "authority content Merkle policy mismatch")

    flags = (
        os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC | os.O_NOFOLLOW
        | getattr(os, "O_NONBLOCK", 0)
    )
    try:
        root_fd = os.open(source_root.resolve(strict=True), flags)
    except OSError as exc:
        fail(category, f"cannot retain authority source root: {exc}")
    try:
        with RepoView(root_fd) as view:
            registry_raw = view.read_bytes(
                AUTHORITY_REGISTRY_PATH, 16 * 1024 * 1024,
            )
            registry = strict_json_loads(
                registry_raw, AUTHORITY_REGISTRY_PATH, category=category,
            )
            if not isinstance(registry, dict):
                fail(category, "authority registry must be an object")
            if authority_registry_digest(registry) != value[
                "authority_registry_sha256"
            ]:
                fail(category, "manifest authority-registry digest mismatch")
            by_path, _ = normalize_authority_entries(registry)
            expected_entries = {
                path: entry for path, entry in by_path.items()
                if entry["authority_class"] == "CONTENT_AUTHORITY"
            }
            rows = value["content_rows"]
            if not isinstance(rows, list) or len(rows) != len(expected_entries):
                fail(category, "manifest content-row count differs from registry")
            if (
                not is_int(value["content_row_count"])
                or value["content_row_count"] != len(rows)
            ):
                fail(category, "manifest content_row_count mismatch")
            seen: set[str] = set()
            for index, row_value in enumerate(rows):
                row = exact_keys(
                    category,
                    row_value,
                    {"path", "kind", "schema_id", "bytes_u64", "digest_rule", "sha256"},
                    f"manifest.content_rows[{index}]",
                )
                path = PurePosixPath(*RepoView._parts(row["path"])).as_posix()
                if path in seen:
                    fail(category, f"duplicate manifest content row {path}")
                seen.add(path)
                entry = expected_entries.get(path)
                if entry is None:
                    fail(category, f"unregistered manifest content row {path}")
                for field in ("kind", "schema_id", "digest_rule"):
                    if row[field] != entry[field]:
                        fail(category, f"manifest/registry {field} mismatch: {path}")
                if entry["kind"] == "FILE":
                    digest, byte_count = view.hash_file(path)
                else:
                    digest, byte_count, _ = view.digest_tree_v2(path)
                if parse_semantic_u64(
                    row["bytes_u64"], f"{path}.bytes_u64",
                ) != byte_count:
                    fail(category, f"manifest byte count mismatch: {path}")
                if row["sha256"] != digest:
                    fail(category, f"manifest content digest mismatch: {path}")
            if seen != set(expected_entries):
                fail(category, "manifest content-row set differs from registry")
            if authority_content_merkle(rows) != value["content_merkle_root_sha256"]:
                fail(category, "manifest content Merkle root mismatch")
            plan_files = {
                path: view.read_bytes(path, 1 << 30) for path in PLAN_CONTENT_PATHS
            }
            invalidation = strict_json_loads(
                plan_files[PLAN_INVALIDATION_PATH],
                PLAN_INVALIDATION_PATH,
                category=category,
            )

            def renderer_inventory_values(node: object) -> list[object]:
                if isinstance(node, dict):
                    values = (
                        [node["renderer_input_inventory_sha256"]]
                        if "renderer_input_inventory_sha256" in node else []
                    )
                    return values + [
                        value
                        for child in node.values()
                        for value in renderer_inventory_values(child)
                    ]
                if isinstance(node, list):
                    return [
                        value
                        for child in node
                        for value in renderer_inventory_values(child)
                    ]
                return []

            if set(renderer_inventory_values(invalidation)) != {
                value["renderer_source_inventory_sha256"]
            }:
                fail(category, "manifest renderer input inventory mismatch")
            _, plan_authority = compute_plan_projection(plan_files)
            if value["plan_authority_sha256"] != plan_authority:
                fail(category, "manifest plan authority mismatch")
    finally:
        os.close(root_fd)
    return {"authority_content_rows": len(value["content_rows"])}


def validate_authority_v5_value(
    value: dict[str, object], *, source_root: Path = ROOT,
) -> dict[str, int]:
    """Validate the active Product Orchestration pointer and exact closure."""
    category = "authority"
    expected_fields = {
        "schema", "manifest_version", "generation", "active",
        "historical_generation", "content_rows", "content_row_count",
        "source_rows", "source_row_count",
        "generation_sha256", "pointer_publish_policy", "transition_policy",
        "promotion_policy",
    }
    if set(value) != expected_fields:
        fail(category, "successor authority manifest fields mismatch")
    if (
        value["schema"] != "tetra.v1.authority-manifest.v5"
        or value["manifest_version"] != 2
        or value["generation"] != "product-orchestration-v2"
        or value["active"] is not True
        or value["historical_generation"] != "v1-immutable-replay"
        or value["pointer_publish_policy"] != "ACTIVE_MANIFEST_REPLACED_LAST"
    ):
        fail(category, "successor authority identity mismatch")
    rows = value["content_rows"]
    if (
        not isinstance(rows, list)
        or value["content_row_count"] != len(SUCCESSOR_CONTENT_PATHS)
        or len(rows) != len(SUCCESSOR_CONTENT_PATHS)
    ):
        fail(category, "successor authority closure count mismatch")
    digests = []
    for index, (expected_path, raw) in enumerate(
        zip(SUCCESSOR_CONTENT_PATHS, rows, strict=True)
    ):
        row = exact_keys(
            category, raw, {"path", "bytes_u64", "sha256"},
            f"successor.content_rows[{index}]",
        )
        if row["path"] != expected_path:
            fail(category, "successor authority row order/path mismatch")
        if not isinstance(row["bytes_u64"], str) or not re.fullmatch(
            r"0|[1-9][0-9]{0,19}", row["bytes_u64"],
        ):
            fail(category, f"successor authority byte count invalid: {expected_path}")
        if not isinstance(row["sha256"], str) or not re.fullmatch(
            r"[0-9a-f]{64}", row["sha256"],
        ):
            fail(category, f"successor authority digest invalid: {expected_path}")
        path = source_root / expected_path
        try:
            payload = path.read_bytes()
        except OSError as exc:
            fail(category, f"successor authority member absent: {expected_path}: {exc}")
        if (
            len(payload) != int(row["bytes_u64"])
            or hashlib.sha256(payload).hexdigest() != row["sha256"]
        ):
            fail(category, f"successor authority member drift: {expected_path}")
        digests.append(bytes.fromhex(row["sha256"]))
    source_rows = value["source_rows"]
    if (
        not isinstance(source_rows, list)
        or value["source_row_count"] != len(SUCCESSOR_SOURCE_PATHS)
        or len(source_rows) != len(SUCCESSOR_SOURCE_PATHS)
    ):
        fail(category, "successor source closure count mismatch")
    for index, (expected_path, raw) in enumerate(
        zip(SUCCESSOR_SOURCE_PATHS, source_rows, strict=True)
    ):
        row = exact_keys(
            category, raw, {"path", "bytes_u64", "sha256"},
            f"successor.source_rows[{index}]",
        )
        payload = (source_root / expected_path).read_bytes()
        actual = hashlib.sha256(payload).hexdigest()
        if (
            row["path"] != expected_path
            or row["bytes_u64"] != str(len(payload))
            or row["sha256"] != actual
        ):
            fail(category, f"successor source binding drift: {expected_path}")
        digests.append(bytes.fromhex(actual))
    expected_generation = hashlib.sha256(
        b"tetra-product-orchestration-v2\0" + b"".join(digests)
    ).hexdigest()
    if value["generation_sha256"] != expected_generation:
        fail(category, "successor generation digest mismatch")
    transition = value["transition_policy"]
    promotion = value["promotion_policy"]
    if (
        not isinstance(transition, dict)
        or transition.get("scheduler_only") is not True
        or transition.get("monotonic_within_attempt") is not True
        or transition.get("retry_requires_new_attempt_id") is not True
        or transition.get("preserve_prior_receipts") is not True
    ):
        fail(category, "successor transition policy mismatch")
    if (
        not isinstance(promotion, dict)
        or promotion.get("require_implementation_done") is not True
        or promotion.get("require_evidence_accepted_ancestors") is not True
        or promotion.get("fixtures_are_test_only") is not True
        or promotion.get("local_only_promotion_forbidden") is not True
    ):
        fail(category, "successor promotion policy mismatch")
    return {"authority_content_rows": len(rows)}


def validate_authority_value(
    value: dict[str, object], *, source_root: Path = ROOT,
) -> dict[str, int]:
    schema = value.get("schema")
    if schema == "tetra.v1.authority-manifest.v1":
        return validate_authority_v1_value(value, source_root=source_root)
    if schema == "tetra.v1.authority-manifest.v4":
        return validate_authority_v4_value(value, source_root=source_root)
    if schema == "tetra.v1.authority-manifest.v5":
        return validate_authority_v5_value(value, source_root=source_root)
    fail("authority", "authority manifest schema mismatch")


def read_bounded_regular_path(
    path: Path, maximum: int, *, category: str, label: str,
) -> bytes:
    if maximum < 1:
        fail(category, f"{label}: invalid byte limit")
    flags = (
        os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW
        | getattr(os, "O_NONBLOCK", 0)
    )
    try:
        descriptor = os.open(path, flags)
    except OSError as exc:
        fail(category, f"{label}: cannot open bounded regular file: {exc}")
    try:
        initial = os.fstat(descriptor)
        if (
            not stat.S_ISREG(initial.st_mode)
            or initial.st_nlink != 1
            or initial.st_size < 1
            or initial.st_size > maximum
        ):
            fail(category, f"{label}: file identity or size is outside bounds")
        chunks: list[bytes] = []
        remaining = initial.st_size
        while remaining:
            try:
                chunk = os.read(descriptor, min(remaining, 65_536))
            except BlockingIOError as exc:
                fail(category, f"{label}: nonblocking read could not complete: {exc}")
            if not chunk:
                fail(category, f"{label}: file shortened during bounded read")
            chunks.append(chunk)
            remaining -= len(chunk)
        if os.read(descriptor, 1):
            fail(category, f"{label}: file grew during bounded read")
        final = os.fstat(descriptor)
        identity = lambda info: (
            info.st_dev,
            info.st_ino,
            info.st_mode,
            info.st_nlink,
            info.st_size,
            info.st_uid,
            info.st_gid,
            info.st_mtime_ns,
            info.st_ctime_ns,
        )
        if identity(final) != identity(initial):
            fail(category, f"{label}: file identity changed during bounded read")
        try:
            current = path.lstat()
        except OSError as exc:
            fail(category, f"{label}: file path changed after bounded read: {exc}")
        if (
            not stat.S_ISREG(current.st_mode)
            or current.st_nlink != 1
            or identity(current) != identity(initial)
        ):
            fail(category, f"{label}: file path identity substitution")
        return b"".join(chunks)
    finally:
        os.close(descriptor)


def read_authority_manifest(path: Path) -> dict[str, object]:
    raw = read_bounded_regular_path(
        path,
        MAX_AUTHORITY_MANIFEST_BYTES,
        category="authority",
        label="authority manifest",
    )
    value = strict_json_loads(raw, str(path), category="authority")
    if not isinstance(value, dict):
        fail("authority", "authority manifest must be an object")
    if (
        value.get("schema") in {
            "tetra.v1.authority-manifest.v4",
            "tetra.v1.authority-manifest.v5",
        }
        and raw != jcs_canonicalize(value, "authority manifest")
    ):
        fail("authority", "authority manifest bytes are not exact RFC 8785 JCS")
    return value


def validate_authority(path: Path = AUTHORITY) -> dict[str, int]:
    return validate_authority_value(read_authority_manifest(path))


def strict_view_json(
    view: RepoView, path: str, *, maximum: int = 1 << 30,
) -> tuple[dict[str, object], bytes]:
    raw = view.read_bytes(path, maximum)
    value = strict_json_loads(raw, path, category="schema")
    if not isinstance(value, dict):
        fail("schema", f"{path}: top-level value must be an object")
    return value, raw


RETAINED_KERNEL_V1_REF_DEFINITIONS = frozenset({
    "Sha256",
    "SemanticU64",
    "ExecutableBindingV1",
    "EngineAImplementationBindingV1",
    "EngineBImplementationBindingV1",
    "EngineIndependencePolicyV1",
})
LEGACY_KERNEL_REF_PREFIXES = (
    "https://tetra.invalid/schema/v1/roadmap-execution-kernel#/$defs/",
    "roadmap-execution-kernel#/$defs/",
)
CURRENT_KERNEL_REF_PREFIX = (
    "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v2#/$defs/"
)


def project_retained_kernel_refs_to_v2(
    path: str, value: object,
) -> dict[str, object]:
    """Project only byte-equivalent external row refs into the current root."""
    if not isinstance(value, dict):
        fail("schema", f"{path}: schema document must be an object")
    current_member = path in CURRENT_V2_SCHEMA_SHA256

    def rewrite(node: object, where: str) -> object:
        if isinstance(node, list):
            return [
                rewrite(item, f"{where}/{index}")
                for index, item in enumerate(node)
            ]
        if not isinstance(node, dict):
            return node
        result: dict[str, object] = {}
        for key, child in node.items():
            child_where = f"{where}/{key}"
            if key == "$ref" and isinstance(child, str):
                matched = next(
                    (prefix for prefix in LEGACY_KERNEL_REF_PREFIXES
                     if child.startswith(prefix)),
                    None,
                )
                if matched is not None:
                    definition = child[len(matched):]
                    if (
                        current_member
                        or definition not in RETAINED_KERNEL_V1_REF_DEFINITIONS
                        or not definition
                        or "/" in definition
                    ):
                        fail(
                            "schema",
                            f"{path}: forbidden v1 aggregate reference at {child_where}",
                        )
                    result[key] = CURRENT_KERNEL_REF_PREFIX + definition
                    continue
            result[key] = rewrite(child, child_where)
        return result

    projected = rewrite(value, path + "#")
    if not isinstance(projected, dict):
        fail("schema", f"{path}: projected schema root is not an object")
    return projected


def product_graph_v1_projection(
    graph: dict[str, object],
) -> dict[str, object]:
    """Project V2's product domain into the existing independent V1 checks."""
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v2":
        fail("graph", "cannot project a non-V2 product graph")
    missing = GRAPH_TOP_FIELDS - set(graph)
    if missing:
        fail("graph", f"V2 graph lacks product fields {sorted(missing)}")
    projected = {field: copy.deepcopy(graph[field]) for field in GRAPH_TOP_FIELDS}
    projected["schema"] = "tetra.v1.roadmap.task-graph.v1"
    tasks = projected["tasks"]
    if not isinstance(tasks, list):
        fail("graph", "V2 graph tasks must be an array")
    projected_rows: list[dict[str, object]] = []
    for index, raw in enumerate(tasks):
        if not isinstance(raw, dict):
            fail("graph", f"V2 graph task {index} is not an object")
        missing_fields = GRAPH_TASK_FIELDS - set(raw)
        if missing_fields:
            fail("graph", f"V2 task {index} lacks fields {sorted(missing_fields)}")
        projected_rows.append({
            field: copy.deepcopy(raw[field]) for field in GRAPH_TASK_FIELDS
        })
    projected["tasks"] = projected_rows
    return projected


def _view_path_exists_factory(
    inventory_rows: list[dict[str, object]],
) -> Callable[[str], bool]:
    paths = {row["path"] for row in inventory_rows}

    def exists(path: str) -> bool:
        if "<version>" in path:
            return False
        return path in paths or any(item.startswith(path.rstrip("/") + "/") for item in paths)

    return exists


def validate_legacy_coverage_replay(
    view: RepoView, graph: GraphContext, coverage: dict[str, object],
) -> dict[str, int]:
    """Bind all 100 legacy rows to the archived byte-identical roadmap."""
    archive_path = (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/legacy/"
        "roadmap-3bcbaace766234b6e4b841f721c41c368e6d3555b8d454dc85fc26fb6fb90bb6.md"
    )
    digest, _ = view.hash_file(archive_path, 64 * 1024 * 1024)
    if digest != coverage.get("old_roadmap_sha256"):
        fail("coverage", "archived legacy roadmap digest mismatch")
    stats = validate_coverage(graph, coverage)
    if stats.get("old_tasks") != 100:
        fail("coverage", "legacy replay did not cover exactly 100 tasks")
    return stats


def validate_staged_product_contracts(
    view: RepoView,
    store: ClosedSchemaStore,
    inventory_rows: list[dict[str, object]],
    expected_input_inventory_sha256: str,
) -> tuple[dict[str, int], dict[str, object], dict[str, bytes]]:
    """Validate the fifteen projected content outputs from the copied root-fd."""
    values: dict[str, dict[str, object]] = {}
    raw: dict[str, bytes] = {}
    for path, expected_sha256 in {
        LOCAL_OUTPUT_CATALOG_SCHEMA_PATH: (
            EXPECTED_LOCAL_OUTPUT_CATALOG_SCHEMA_SHA256
        ),
        JSON_RESOLUTION_SCHEMA_PATH: EXPECTED_JSON_RESOLUTION_SCHEMA_SHA256,
        PUBLICATION_EFFECT_SCHEMA_PATH: (
            EXPECTED_PUBLICATION_EFFECT_SCHEMA_SHA256
        ),
    }.items():
        observed_sha256, _bytes = view.hash_file(path, 64 * 1024 * 1024)
        if observed_sha256 != expected_sha256:
            fail("schema", f"{path}: same-version schema digest drift")
    for path in (
        AUTHORITY_REGISTRY_PATH, PROOF_POLICY_PATH, PROOF_CASES_PATH,
        OUTPUT_CONTENT_REGISTRY_PATH,
        PLAN_INVALIDATION_PATH, EXTERNAL_CAPABILITIES_PATH,
        TASK_GRAPH_PATH, WORKFLOW_TASK_IO_PATH,
        CANONICAL_TASK_IO_PATH, EVIDENCE_CONTRACTS_PATH, COVERAGE_MAP_PATH,
        CANONICAL_COVERAGE_PATH,
    ):
        values[path], raw[path] = strict_view_json(view, path)
    values[TEXT_EVIDENCE_REGISTRY_PATH], raw[TEXT_EVIDENCE_REGISTRY_PATH] = (
        strict_view_json(view, TEXT_EVIDENCE_REGISTRY_PATH)
    )
    values[LOCAL_OUTPUT_CATALOG_PATH], raw[LOCAL_OUTPUT_CATALOG_PATH] = (
        strict_view_json(view, LOCAL_OUTPUT_CATALOG_PATH)
    )
    values[JSON_RESOLUTION_PATH], raw[JSON_RESOLUTION_PATH] = strict_view_json(
        view, JSON_RESOLUTION_PATH,
    )
    values[PUBLICATION_EFFECT_PATH], raw[PUBLICATION_EFFECT_PATH] = (
        strict_view_json(view, PUBLICATION_EFFECT_PATH)
    )

    kernel_id = SCHEMA_DOCUMENT_IDS[KERNEL_SCHEMA_PATH]
    kernel_schema = store.documents[kernel_id]
    kernel_defs = kernel_schema.get("$defs")
    if not isinstance(kernel_defs, dict):
        fail("schema", "kernel schema has no $defs object")
    for path, definition in (
        (AUTHORITY_REGISTRY_PATH, "AuthorityRegistryV3"),
        (PROOF_POLICY_PATH, "ProofRegistryV2"),
        (PROOF_CASES_PATH, "ProofCaseManifestV2"),
        (PLAN_INVALIDATION_PATH, "InvalidationGraphV3"),
    ):
        schema = kernel_defs.get(definition)
        if not isinstance(schema, dict):
            fail("schema", f"kernel schema lacks {definition}")
        store.validate(kernel_id, schema, values[path], path)

    registry = values[AUTHORITY_REGISTRY_PATH]
    validate_registry_root_closure(registry, inventory_rows)
    output_schema_id = SCHEMA_DOCUMENT_IDS[OUTPUT_CONTENT_REGISTRY_SCHEMA_PATH]
    store.validate(
        output_schema_id,
        store.documents[output_schema_id],
        values[OUTPUT_CONTENT_REGISTRY_PATH],
        OUTPUT_CONTENT_REGISTRY_PATH,
    )
    local_catalog_schema_id = SCHEMA_DOCUMENT_IDS[
        LOCAL_OUTPUT_CATALOG_SCHEMA_PATH
    ]
    store.validate(
        local_catalog_schema_id,
        store.documents[local_catalog_schema_id],
        values[LOCAL_OUTPUT_CATALOG_PATH],
        LOCAL_OUTPUT_CATALOG_PATH,
    )
    resolution_schema_id = SCHEMA_DOCUMENT_IDS[JSON_RESOLUTION_SCHEMA_PATH]
    store.validate(
        resolution_schema_id,
        store.documents[resolution_schema_id],
        values[JSON_RESOLUTION_PATH],
        JSON_RESOLUTION_PATH,
    )
    publication_schema_id = SCHEMA_DOCUMENT_IDS[PUBLICATION_EFFECT_SCHEMA_PATH]
    store.validate(
        publication_schema_id,
        store.documents[publication_schema_id],
        values[PUBLICATION_EFFECT_PATH],
        PUBLICATION_EFFECT_PATH,
    )
    if raw[WORKFLOW_TASK_IO_PATH] != raw[CANONICAL_TASK_IO_PATH]:
        fail("io", "editable and canonical task-I/O bytes diverge")
    if raw[COVERAGE_MAP_PATH] != raw[CANONICAL_COVERAGE_PATH]:
        fail("coverage", "editable and canonical coverage bytes diverge")

    graph_value = values[TASK_GRAPH_PATH]
    unified_stats = validate_unified_graph_contract(graph_value)
    product_graph = product_graph_v1_projection(graph_value)
    workflow_graph, _ = strict_view_json(
        view, ".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-graph.json",
    )
    task_io_raw = raw[CANONICAL_TASK_IO_PATH]
    inventory_exists = _view_path_exists_factory(inventory_rows)
    graph = validate_graph(
        product_graph,
        workflow_value=workflow_graph,
        capability_value=values[EXTERNAL_CAPABILITIES_PATH],
        evidence_value=values[EVIDENCE_CONTRACTS_PATH],
        task_io_sha256=raw_sha256(task_io_raw),
        authority_path_exists=inventory_exists,
    )
    io = validate_io_container(
        graph, values[CANONICAL_TASK_IO_PATH],
        graph_sha256=raw_sha256(raw[TASK_GRAPH_PATH]),
    )
    actor_manifest, actor_manifest_raw = strict_view_json(
        view, "docs/contracts/actors/actor-capability-manifest.v1.json",
    )
    stats: dict[str, int] = {}
    stats.update(unified_stats)
    stats.update(validate_paths(
        graph, io, path_exists=inventory_exists,
        actor_manifest_value=actor_manifest,
        actor_manifest_sha256=raw_sha256(actor_manifest_raw),
    ))
    stats.update(validate_commands(io))
    stats.update(validate_profiles(io))
    stats.update(validate_rollback(io))
    stats.update(validate_legacy_coverage_replay(
        view, graph, values[CANONICAL_COVERAGE_PATH],
    ))
    output_content = validate_output_content_registry(
        values[OUTPUT_CONTENT_REGISTRY_PATH],
        raw_sha256(raw[OUTPUT_CONTENT_REGISTRY_PATH]),
        graph_value,
        values[CANONICAL_TASK_IO_PATH],
        values[LOCAL_OUTPUT_CATALOG_PATH],
        raw_sha256(raw[LOCAL_OUTPUT_CATALOG_PATH]),
        values[JSON_RESOLUTION_PATH],
        raw_sha256(raw[JSON_RESOLUTION_PATH]),
        view.hash_file(KERNEL_SCHEMA_PATH, 64 * 1024 * 1024)[0],
        view.hash_file(
            "scripts/release/v1_0/p74_exact_draft202012_v1.py",
            64 * 1024 * 1024,
        )[0],
        values[PUBLICATION_EFFECT_PATH],
        raw_sha256(raw[PUBLICATION_EFFECT_PATH]),
    )
    proof_stats, _proof_contexts = validate_proof_authorities(
        graph_value,
        values[CANONICAL_TASK_IO_PATH],
        values[EVIDENCE_CONTRACTS_PATH],
        values[EXTERNAL_CAPABILITIES_PATH],
        values[PROOF_POLICY_PATH],
        values[PROOF_CASES_PATH],
        build_proof_decision_bindings(view, graph_value),
        values[TEXT_EVIDENCE_REGISTRY_PATH],
        raw_sha256(raw[TEXT_EVIDENCE_REGISTRY_PATH]),
        output_content,
    )
    stats.update(proof_stats)

    proof_digest = raw_sha256(raw[PROOF_POLICY_PATH])
    task_io_digest = raw_sha256(task_io_raw)
    invalidation = values[PLAN_INVALIDATION_PATH]
    if invalidation.get("output_content_registry_sha256") != raw_sha256(
        raw[OUTPUT_CONTENT_REGISTRY_PATH]
    ):
        fail("invalidation", "invalidation output-content digest mismatch")
    if invalidation.get("proof_registry_sha256") != proof_digest:
        fail("invalidation", "invalidation proof-registry digest mismatch")
    if invalidation.get("proof_case_manifest_sha256") != raw_sha256(
        raw[PROOF_CASES_PATH]
    ):
        fail("invalidation", "invalidation proof-case-manifest digest mismatch")
    if invalidation.get("task_io_sha256") != task_io_digest:
        fail("invalidation", "invalidation task-I/O digest mismatch")
    declaration_sources = {
        1: values[AUTHORITY_REGISTRY_PATH],
        2: values[OUTPUT_CONTENT_REGISTRY_PATH],
        3: values[PROOF_POLICY_PATH],
        6: values[EXTERNAL_CAPABILITIES_PATH],
        7: values[TASK_GRAPH_PATH],
        9: values[CANONICAL_TASK_IO_PATH],
        10: values[EVIDENCE_CONTRACTS_PATH],
        12: values[CANONICAL_COVERAGE_PATH],
    }
    stats.update(validate_invalidation_graph_structure(
        invalidation,
        expected_input_inventory_sha256,
        declaration_sources,
    ))

    roadmap_text = view.read_bytes(ROADMAP_PATH, 64 * 1024 * 1024).decode("utf-8")
    stats.update(validate_roadmap(graph, io, roadmap_text=roadmap_text))
    inventory_paths = {row["path"] for row in inventory_rows}
    text_authority_paths = {
        *TRANSACTION_OUTPUT_PATHS,
        *(path.relative_to(ROOT).as_posix() for path in TEXT_AUTHORITIES),
        *(path.relative_to(ROOT).as_posix() for path in DECISION_DOCUMENTS.values()),
    }
    text_values: dict[str, str] = {}
    for path in sorted(text_authority_paths & inventory_paths):
        if not path.endswith((".md", ".json")):
            continue
        try:
            text_values[path] = view.read_bytes(path, 64 * 1024 * 1024).decode(
                "utf-8"
            )
        except UnicodeError as exc:
            fail("text", f"{path}: invalid UTF-8: {exc}")
    stats.update(validate_text_values(text_values))

    ledger_text = view.read_bytes(
        "docs/release/v1_0/technical_decision_ledger.md", 64 * 1024 * 1024,
    ).decode("utf-8")
    child_texts = {
        decision_id: view.read_bytes(
            path.relative_to(ROOT).as_posix(), 64 * 1024 * 1024,
        ).decode("utf-8")
        for decision_id, path in DECISION_DOCUMENTS.items()
    }
    stats.update(validate_decision_values(
        ledger_text, child_texts,
        repo_digest_reader=lambda path: view.hash_file(path)[0],
        repo_bytes_reader=lambda path, maximum: view.read_bytes(path, maximum),
        verify_external=False,
    ))
    stats.update(validate_canonical_preimages({
        path: view.read_bytes(path, 64 * 1024 * 1024).decode("utf-8")
        for path in CANONICAL_PREIMAGES
    }))
    stats["semantic_u64_fields"] = sum(
        validate_semantic_u64_fields(value, path) for path, value in values.items()
    )
    return stats, graph_value, raw


def expect_rejected(
    name: str, category: str, function: Callable[[], object],
) -> None:
    try:
        function()
    except ValidationError as exc:
        # IO mutations may be rejected earlier by the command/output proof
        # projection.  That is an equally fail-closed rejection of the same
        # candidate, not acceptance or a weaker validation path.
        proof_preempts_io = category == "io" and exc.category == "proof"
        if exc.category != category and not proof_preempts_io:
            fail(
                "negative-fixtures",
                f"{name}: rejected by {exc.category}, expected {category}",
            )
    else:
        fail("negative-fixtures", f"{name}: mutation was accepted")


def self_test(
    graph: GraphContext,
    io: IOContext,
    coverage: dict[str, object],
    authority: dict[str, object],
    ledger_text: str,
    child_texts: dict[str, str],
) -> dict[str, int]:
    fixtures = 0

    def graph_fixture(name: str, mutate: Callable[[dict[str, object]], None]) -> None:
        nonlocal fixtures
        value = copy.deepcopy(graph.value)
        mutate(value)
        if value == graph.value:
            fail("negative-fixtures", f"{name}: mutation was a no-op")
        expect_rejected(name, "graph", lambda: validate_graph(value))
        fixtures += 1

    graph_fixture(
        "malformed-task-id",
        lambda value: value["tasks"][0].update(id="V1-X"),
    )
    graph_fixture(
        "lane-rank-alias",
        lambda value: value["tasks"][0].update(
            lane_rank=value["tasks"][-1]["lane_rank"]
        ),
    )
    graph_fixture(
        "cycle",
        lambda value: value["tasks"][0].update(
            hard_predecessors=[value["tasks"][-1]["id"]]
        ),
    )
    graph_fixture(
        "missing-conditional-edge",
        lambda value: value["conditional_edges"].pop(),
    )
    graph_fixture(
        "next-task-divergence",
        lambda value: value["tasks"][0]["next_tasks"].pop(),
    )
    graph_fixture(
        "user-choice-outcome",
        lambda value: value["tasks"][0]["required_outcomes"].append(
            {"from": "V1-000", "outcome": "USER_CHOOSES"}
        ),
    )
    graph_fixture(
        "technical-human-gate",
        lambda value: value["tasks"][1].update(external_gate="A7-RC"),
    )
    graph_fixture(
        "evidence-contract-substitution",
        lambda value: value["tasks"][0].update(evidence_contract_id="EV-V1-146"),
    )
    graph_fixture(
        "scheduler-state-substitution",
        lambda value: value["scheduler_states"].append("USER_APPROVAL"),
    )
    def remove_capability_consumer(value: dict[str, object]) -> None:
        row = next(
            task for task in value["tasks"] if task["external_requirements"]
        )
        row["external_requirements"] = row["external_requirements"][1:]

    graph_fixture(
        "capability-consumer-substitution",
        remove_capability_consumer,
    )

    def substitute_critical_predecessor(
        value: dict[str, object], task_id: str, old: str, new: str,
    ) -> None:
        row = next(item for item in value["tasks"] if item["id"] == task_id)
        if row["hard_predecessors"].count(old) != 1:
            fail(
                "negative-fixtures",
                f"{task_id}: substitution fixture predecessor is not exact",
            )
        row["hard_predecessors"] = [
            new if predecessor == old else predecessor
            for predecessor in row["hard_predecessors"]
        ]

    graph_fixture(
        "object-format-architecture-ancestry-substitution",
        lambda value: substitute_critical_predecessor(
            value, "V1-041S", "V1-032R", "V1-032",
        ),
    )
    graph_fixture(
        "trust-bootstrap-architecture-ancestry-substitution",
        lambda value: substitute_critical_predecessor(
            value, "V1-041T", "V1-101T", "V1-101",
        ),
    )
    graph_fixture(
        "removed-memory-monolith-reference",
        lambda value: substitute_critical_predecessor(
            value, "V1-024", "V1-023I", "V1-023",
        ),
    )
    graph_fixture(
        "removed-actor-monolith-reference",
        lambda value: substitute_critical_predecessor(
            value, "V1-068F", "V1-066E", "V1-066",
        ),
    )

    def remove_direct_predecessor(
        value: dict[str, object], task_id: str, predecessor: str,
    ) -> None:
        row = next(item for item in value["tasks"] if item["id"] == task_id)
        if row["hard_predecessors"].count(predecessor) != 1:
            fail(
                "negative-fixtures",
                f"{task_id}: removal fixture predecessor is not exact",
            )
        row["hard_predecessors"].remove(predecessor)

    graph_fixture(
        "missing-actor-parallel-child",
        lambda value: remove_direct_predecessor(value, "V1-066E", "V1-066C"),
    )
    graph_fixture(
        "supervision-partial-actor-child",
        lambda value: substitute_critical_predecessor(
            value, "V1-068F", "V1-066E", "V1-066C",
        ),
    )
    graph_fixture(
        "filesystem-partial-actor-child",
        lambda value: substitute_critical_predecessor(
            value, "V1-077", "V1-066E", "V1-066D",
        ),
    )

    def add_unadjudicated_edge(value: dict[str, object]) -> None:
        row = next(item for item in value["tasks"] if item["id"] == "V1-023A")
        row["hard_predecessors"].append("V1-020")

    graph_fixture(
        "edge-count-changed-without-edge-set-authority",
        add_unadjudicated_edge,
    )
    mutated_workflow = read_json(WORKFLOW_GRAPH, "graph")
    workflow_row = next(
        item for item in mutated_workflow["tasks"] if item["id"] == "V1-021"
    )
    workflow_row["pred"].remove("V1-032R")
    expect_rejected(
        "canonical-edge-absent-from-workflow-source",
        "graph",
        lambda: validate_workflow_edge_projection(graph.value, mutated_workflow),
    )
    fixtures += 1

    def evidence_claim_fixture(
        name: str,
        mutate: Callable[[dict[str, dict[str, object]]], None],
    ) -> None:
        nonlocal fixtures
        value = copy.deepcopy(graph.evidence_by_task)
        mutate(value)
        expect_rejected(
            name,
            "graph",
            lambda: validate_text_evidence_claim_partition(value),
        )
        fixtures += 1

    evidence_claim_fixture(
        "missing-surface-text-claim",
        lambda value: value["V1-076A"]["claim_ids"].remove("TE-V1-006"),
    )
    evidence_claim_fixture(
        "duplicate-surface-text-claim",
        lambda value: value["V1-076B"]["claim_ids"].append("TE-V1-001"),
    )

    def swap_surface_text_claim_owners(
        value: dict[str, dict[str, object]],
    ) -> None:
        value["V1-076B"]["claim_ids"][1] = "TE-V1-007"
        value["V1-076C"]["claim_ids"][1] = "TE-V1-013"

    evidence_claim_fixture(
        "misassigned-surface-text-claim",
        swap_surface_text_claim_owners,
    )
    mutated_split_evidence = copy.deepcopy(graph.evidence_by_task)
    mutated_split_evidence["V1-066E"]["evidence_class"] = "external-capability"
    expect_rejected(
        "actor-integration-external-capability-misclassification",
        "graph",
        lambda: validate_split_evidence_rows(mutated_split_evidence),
    )
    fixtures += 1

    def io_fixture(
        name: str,
        category: str,
        mutate: Callable[[dict[str, object]], None],
        check: Callable[[IOContext], object],
    ) -> None:
        nonlocal fixtures
        value = copy.deepcopy(io.value)
        mutate(value)

        def run() -> object:
            context = validate_io_container(graph, value)
            return check(context)

        expect_rejected(name, category, run)
        fixtures += 1

    io_fixture(
        "empty-path-authority", "io",
        lambda value: value["tasks"][0].update(paths=[]),
        lambda context: validate_paths(graph, context),
    )
    io_fixture(
        "absolute-repository-path", "io",
        lambda value: value["tasks"][0]["paths"][0].update(locator="/tmp/escape"),
        lambda context: validate_paths(graph, context),
    )
    generated_index = next(
        index for index, row in enumerate(io.value["tasks"])
        if any(
            path["role"] == "generated" and path["access"] == "read"
            for path in row["paths"]
        )
    )

    def substitute_owner(value: dict[str, object]) -> None:
        path = next(
            item for item in value["tasks"][generated_index]["paths"]
            if item["role"] == "generated" and item["access"] == "read"
        )
        path["producer"] = "V1-146"

    io_fixture(
        "generated-owner-substitution", "io", substitute_owner,
        lambda context: validate_paths(graph, context),
    )

    def claim_foreign_generated_output(
        value: dict[str, object], claimant: str, source_owner: str, locator: str,
    ) -> None:
        source_task = next(
            row for row in value["tasks"] if row["task_id"] == source_owner
        )
        claimant_task = next(
            row for row in value["tasks"] if row["task_id"] == claimant
        )
        path = copy.deepcopy(next(
            row for row in source_task["paths"] if row["locator"] == locator
        ))
        path.update(
            producer=claimant,
            baseline_producer=claimant,
            output_owner=claimant,
            access="write",
        )
        claimant_task["paths"].append(path)

    io_fixture(
        "actor-contract-compiler-write-collision", "io",
        lambda value: claim_foreign_generated_output(
            value, "V1-066B", "V1-066A",
            "docs/contracts/actors/task-scope-io-binding-layout.v1.json",
        ),
        lambda context: validate_paths(graph, context),
    )
    io_fixture(
        "actor-contract-runtime-write-collision", "io",
        lambda value: claim_foreign_generated_output(
            value, "V1-066C", "V1-066A",
            "docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json",
        ),
        lambda context: validate_paths(graph, context),
    )

    def infer_actor_cohort_recursive_writer(value: dict[str, object]) -> None:
        task = next(
            row for row in value["tasks"] if row["task_id"] == "V1-066C"
        )
        path = next(
            row for row in task["paths"]
            if row["scope"] == "recursive" and row["access"] == "read"
        )
        path.update({
            "role": "existing_modify",
            "access": "read_write",
            "producer": "authority-baseline",
            "baseline_producer": "authority-baseline",
            "output_owner": "V1-066C",
            "producer_closure": ["authority-baseline", "V1-066C"],
            "baseline_state": "must_exist",
        })

    io_fixture(
        "actor-cohort-inferred-recursive-writer", "io",
        infer_actor_cohort_recursive_writer,
        lambda context: validate_paths(graph, context),
    )
    io_fixture(
        "duplicate-structured-aggregate-owner", "io",
        lambda value: claim_foreign_generated_output(
            value, "V1-066D", "V1-066E",
            "reports/v1_0/actors/actor-structured-concurrency.json",
        ),
        lambda context: validate_paths(graph, context),
    )
    p22_task_index = next(
        index for index, row in enumerate(io.value["tasks"])
        if row["task_id"] == "V1-085"
    )

    def remove_actor_prefinal_input(value: dict[str, object]) -> None:
        paths = value["tasks"][p22_task_index]["paths"]
        paths[:] = [
            row for row in paths
            if row["locator"] != ACTOR_REPORT_ROOT + ACTOR_PREFINAL_REPORTS[0]
        ]

    io_fixture(
        "actor-prefinal-report-omission", "io", remove_actor_prefinal_input,
        lambda context: validate_paths(graph, context),
    )
    p23_task_index = next(
        index for index, row in enumerate(io.value["tasks"])
        if row["task_id"] == "V1-086"
    )

    def remove_actor_hash_producer_flag(value: dict[str, object]) -> None:
        producer = next(
            command for command in value["tasks"][p23_task_index]["commands"]
            if command["class"] == "producer"
        )
        position = producer["argv"].index("--artifact-hash-out")
        del producer["argv"][position:position + 2]

    io_fixture(
        "actor-final-hash-producer-omission", "commands",
        remove_actor_hash_producer_flag, validate_commands,
    )
    io_fixture(
        "capability-lock-substitution", "io",
        lambda value: value["tasks"][5]["locks"].pop(0),
        lambda context: context,
    )
    io_fixture(
        "shell-command-string", "commands",
        lambda value: value["tasks"][0]["commands"][0].update(
            argv=["bash", "-c", "rm -rf ."],
        ),
        validate_commands,
    )
    io_fixture(
        "unbound-environment", "commands",
        lambda value: value["tasks"][0]["commands"][0].update(
            argv=["git", "status", "$" + "{TETRA_UNBOUND}"],
            environment_refs=["TETRA_UNBOUND"],
        ),
        validate_commands,
    )
    io_fixture(
        "no-shell-glob", "commands",
        lambda value: value["tasks"][0]["commands"][0].update(
            argv=["actionlint", ".github/workflows/*.yml"],
        ),
        validate_commands,
    )
    io_fixture(
        "zero-resource-cap", "profiles",
        lambda value: value["resource_profiles"]["standard"].update(rss_bytes=0),
        validate_profiles,
    )
    io_fixture(
        "wildcard-network", "profiles",
        lambda value: value["network_destination_sets"][
            "campaign-loopback-v1"
        ][1].update(authority="0.0.0.0/0"),
        validate_profiles,
    )
    io_fixture(
        "network-profile-substitution", "profiles",
        lambda value: value["tasks"][0].update(
            network_destination_set="rc-publication-v1"
        ),
        validate_profiles,
    )
    candidate_task_index = next(
        index for index, row in enumerate(io.value["tasks"])
        if row["task_id"] == "V1-131"
    )
    io_fixture(
        "candidate-network-union-substitution", "profiles",
        lambda value: value["tasks"][candidate_task_index].update(
            network_destination_set="campaign-loopback-v1"
        ),
        validate_profiles,
    )
    io_fixture(
        "unsafe-rollback", "rollback",
        lambda value: value["rollback_profiles"][
            "reversible-task-worktree"
        ].update(cleanup="git-reset-hard-and-clean"),
        validate_rollback,
    )

    mutated = copy.deepcopy(coverage)
    mutated["mappings"].pop()
    expect_rejected(
        "missing-old-coverage", "coverage",
        lambda: validate_coverage(graph, mutated),
    )
    fixtures += 1
    mutated = copy.deepcopy(coverage)
    mutated["mappings"][0]["preserved_acceptance_criteria"] = ""
    expect_rejected(
        "blank-preserved-acceptance", "coverage",
        lambda: validate_coverage(graph, mutated),
    )
    fixtures += 1
    mutated = copy.deepcopy(coverage)
    mutated["cross_phase_references"]["A13"] = {
        "new_task_ids": ["V1-001"], "external": False,
    }
    expect_rejected(
        "extra-cross-phase-reference", "coverage",
        lambda: validate_coverage(graph, mutated),
    )
    fixtures += 1
    mutated = copy.deepcopy(coverage)
    mutated["cross_phase_references"]["P05"]["new_task_ids"].remove("V1-077")
    expect_rejected(
        "p05-without-p16-backfill", "coverage",
        lambda: validate_coverage(graph, mutated),
    )
    fixtures += 1
    mutated = copy.deepcopy(coverage)
    mutated["cross_phase_references"]["MC-20"]["new_task_ids"].remove("V1-023A")
    expect_rejected(
        "memory-mc-without-contract-stage", "coverage",
        lambda: validate_coverage(graph, mutated),
    )
    fixtures += 1

    expect_rejected(
        "zero-width-placeholder", "text",
        lambda: validate_text_values({
            "fixture.md": "T\u200bODO must never be accepted.\n",
        }),
    )
    fixtures += 1
    mutated_ledger = ledger_text.replace(
        "- Status: " + BACKTICK + "DECIDED" + BACKTICK,
        "- Status: " + BACKTICK + "REJECTED" + BACKTICK,
        1,
    )
    expect_rejected(
        "decision-status-substitution", "decisions",
        lambda: validate_decision_values(mutated_ledger, child_texts),
    )
    fixtures += 1
    ledger_sections = list(re.finditer(r"(?m)^## TD-[^\n]+\n", ledger_text))
    section_by_id: dict[str, tuple[int, int]] = {}
    for index, match in enumerate(ledger_sections):
        decision_match = re.match(r"## (TD-[0-9]{3}(?:-[A-Z0-9]+)?)", match.group())
        if decision_match is None:
            continue
        section_by_id[decision_match.group(1)] = (
            match.start(),
            ledger_sections[index + 1].start()
            if index + 1 < len(ledger_sections) else len(ledger_text),
        )
    if not {"TD-008-TB", "TD-008-CS"} <= set(section_by_id):
        fail("decisions", "TD-008 trust/control-seal fixtures lack sections")
    tb_start, tb_end = section_by_id["TD-008-TB"]
    cs_start, cs_end = section_by_id["TD-008-CS"]
    omitted_trust_bootstrap = ledger_text[:tb_start] + ledger_text[tb_end:]
    expect_rejected(
        "decision-td008-tb-omission", "decisions",
        lambda: validate_decision_values(omitted_trust_bootstrap, child_texts),
    )
    fixtures += 1
    if tb_end != cs_start:
        fail("decisions", "TD-008-TB and TD-008-CS are not adjacent")
    reordered_trust_bootstrap = (
        ledger_text[:tb_start]
        + ledger_text[cs_start:cs_end]
        + ledger_text[tb_start:tb_end]
        + ledger_text[cs_end:]
    )
    expect_rejected(
        "decision-td008-tb-reorder", "decisions",
        lambda: validate_decision_values(reordered_trust_bootstrap, child_texts),
    )
    fixtures += 1
    canonical_texts = {
        path: (ROOT / path).read_text(encoding="utf-8")
        for path in CANONICAL_PREIMAGES
    }
    canonical_path = "docs/architecture/execution_kernel_v1.md"
    canonical_texts[canonical_path] = canonical_texts[canonical_path].replace(
        "tetra.exec.provider.v1", "tetra.exec.provider.v0", 1,
    )
    expect_rejected(
        "canonical-preimage-substitution", "decisions",
        lambda: validate_canonical_preimages(canonical_texts),
    )
    fixtures += 1
    declaration_texts = {
        path: (ROOT / path).read_text(encoding="utf-8")
        for path in CANONICAL_PREIMAGES
    }
    declaration_path = "docs/architecture/execution_kernel_v1.md"
    declaration_marker = "tetra.exec.provider.v1"
    _, declaration_start = canonical_preimage_payload(
        declaration_path,
        declaration_texts[declaration_path],
        declaration_marker,
        CANONICAL_DOCUMENT_AUTHORITY_MARKERS[declaration_path],
    )
    declaration_match = re.search(
        r"(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])",
        declaration_texts[declaration_path][declaration_start:declaration_start + 1024],
    )
    if declaration_match is None:
        fail("decisions", "canonical declaration fixture could not locate digest")
    absolute_start = declaration_start + declaration_match.start()
    declaration_texts[declaration_path] = (
        declaration_texts[declaration_path][:absolute_start]
        + "0" * 64
        + declaration_texts[declaration_path][absolute_start + 64:]
    )
    expect_rejected(
        "canonical-declaration-substitution", "decisions",
        lambda: validate_canonical_preimages(declaration_texts),
    )
    fixtures += 1
    binding_text = (
        ROOT / "docs/architecture/execution_kernel_memrt_binding_v1.md"
    ).read_text(encoding="utf-8")
    mutated_symbol = binding_text.replace(
        "duplicate_signal_or_reentry=fatal70",
        "duplicate_signal_or_reentry=fatal71",
        1,
    )
    expect_rejected(
        "memory-symbol-preimage-substitution", "decisions",
        lambda: validate_memory_provider_rows(mutated_symbol),
    )
    fixtures += 1
    registry_rows = [
        line for line in binding_text.splitlines(keepends=True)
        if line.startswith("symbol|tetra.memrt.symbol-contract.")
    ]
    if len(registry_rows) != 18:
        fail("decisions", "Memory provider order fixture lacks 18 registry rows")
    swapped_symbols = binding_text.replace(
        registry_rows[0] + registry_rows[1],
        registry_rows[1] + registry_rows[0],
        1,
    )
    expect_rejected(
        "memory-prefix-order-substitution", "decisions",
        lambda: validate_memory_provider_rows(swapped_symbols),
    )
    fixtures += 1
    expect_rejected(
        "external-source-relative-traversal",
        "decisions",
        lambda: extract_path_digest_pairs(
            "fixture",
            "External source root: `/tmp`\n"
            "External relative path: `../escape`;\n"
            "SHA-256: " + "0" * 64 + "\n",
        ),
    )
    fixtures += 1
    expect_rejected(
        "generated-output-as-decision-source",
        "decisions",
        lambda: extract_path_digest_pairs(
            "fixture",
            "`docs/contracts/release/v1-roadmap-task-graph.v1.json` = `"
            + "0" * 64
            + "`\n",
        ),
    )
    fixtures += 1
    expect_rejected(
        "generated-output-parent-alias-as-decision-source",
        "decisions",
        lambda: extract_path_digest_pairs(
            "fixture",
            "`docs/contracts/release/../release/"
            "v1-roadmap-task-graph.v1.json` = `"
            + "0" * 64
            + "`\n",
        ),
    )
    fixtures += 1

    mutated_authority = copy.deepcopy(authority)
    authority_rows_field = (
        "files"
        if mutated_authority.get("schema") == "tetra.v1.authority-manifest.v1"
        else "content_rows"
    )
    mutated_authority[authority_rows_field][0]["sha256"] = "0" * 64
    expect_rejected(
        "authority-digest-substitution", "authority",
        lambda: validate_authority_value(mutated_authority),
    )
    fixtures += 1
    mutated_authority = copy.deepcopy(authority)
    authority_rows_field = (
        "files"
        if mutated_authority.get("schema") == "tetra.v1.authority-manifest.v1"
        else "content_rows"
    )
    mutated_authority[authority_rows_field].append(
        copy.deepcopy(mutated_authority[authority_rows_field][0]),
    )
    expect_rejected(
        "authority-duplicate", "authority",
        lambda: validate_authority_value(mutated_authority),
    )
    fixtures += 1
    return {"negative_fixtures": fixtures}


def deterministic_report(
    status: str,
    modes: list[str],
    stats: dict[str, int],
    errors: list[ValidationError],
) -> str:
    value = {
        "schema": "tetra.v1.roadmap-developer-diagnostic.v1",
        "authority_mode": "NON_AUTHORITATIVE_DEVELOPER_PATH",
        "promotion_eligible": False,
        "status": status,
        "modes": sorted(modes),
        "stats": {key: stats[key] for key in sorted(stats)},
        "errors": [
            {"category": error.category, "message": error.message}
            for error in sorted(errors, key=lambda item: (item.category, item.message))
        ],
        "authority_digests": {
            "graph_sha256": sha256_file(GRAPH) if GRAPH.exists() else None,
            "task_io_sha256": sha256_file(TASK_IO) if TASK_IO.exists() else None,
            "coverage_sha256": sha256_file(COVERAGE) if COVERAGE.exists() else None,
            "evidence_contracts_sha256": (
                sha256_file(EVIDENCE_CONTRACTS)
                if EVIDENCE_CONTRACTS.exists() else None
            ),
            "external_capabilities_sha256": (
                sha256_file(EXTERNAL_CAPABILITIES)
                if EXTERNAL_CAPABILITIES.exists() else None
            ),
        },
    }
    return json.dumps(
        value, sort_keys=True, separators=(",", ":"), ensure_ascii=True,
    )


def authoritative_fd_main(
    root_fd: int, context_fd: int, report_fd: int, authority_mount_fd: int,
) -> int:
    """Run the descriptor-relative AUTHORING_NONPROMOTION profile.

    This process observes only the copied validation root.  The embedded copy
    receipt is renderer-produced provenance and is verified for internal
    consistency, but it is never upgraded into an observation of the source or
    original stage.  Publication and controller postflight remain deliberately
    outside this profile.
    """
    try:
        for role, descriptor in (
            ("root-fd", root_fd), ("context-fd", context_fd),
            ("report-fd", report_fd),
            ("authority-mount-fd", authority_mount_fd),
        ):
            if (
                not isinstance(descriptor, int) or isinstance(descriptor, bool)
                or descriptor < 0 or descriptor > 1048575
            ):
                fail("descriptor", f"{role}: descriptor outside frozen u20 bound")
        if len({root_fd, context_fd, report_fd, authority_mount_fd}) != 4:
            fail(
                "descriptor",
                "root/context/report/mount descriptor numbers must differ",
            )
        if descriptor_access_mode(root_fd, "root-fd") != os.O_RDONLY:
            fail("descriptor", "root-fd must be read-only")
        context_raw, context_info = read_control_descriptor(
            context_fd, "context-fd",
        )
        report_info = validate_report_descriptor(report_fd)
        context_value = strict_json_loads(
            context_raw, "context-fd", category="context",
        )
        if not isinstance(context_value, dict):
            fail("context", "context-fd JSON root must be an object")

        pass1_started = time.monotonic_ns()
        with RepoView(root_fd, authority_mount_fd) as view:
            view.set_deadline(
                pass1_started, AUTHORING_RESOURCE_LIMITS["deadline_seconds"],
            )
            observed_root_identity = view.root_identity()
            descriptor_objects = {
                (view.root_stat.st_dev, view.root_stat.st_ino),
                (context_info.st_dev, context_info.st_ino),
                (report_info.st_dev, report_info.st_ino),
            }
            if len(descriptor_objects) != 3:
                fail("descriptor", "root/context/report descriptor objects must differ")
            schema_documents: dict[str, object] = {}
            for path, expected_id in SCHEMA_DOCUMENT_IDS.items():
                expected_digest = CURRENT_V2_SCHEMA_SHA256.get(path)
                if expected_digest is not None:
                    observed_digest, _ = view.hash_file(
                        path, 16 * 1024 * 1024,
                    )
                    if observed_digest != expected_digest:
                        fail("schema", f"{path}: frozen v2 schema digest drift")
                value, _ = strict_view_json(view, path, maximum=16 * 1024 * 1024)
                if value.get("$id") != expected_id:
                    fail("schema", f"{path}: schema $id mismatch")
                schema_documents[path] = project_retained_kernel_refs_to_v2(
                    path, value,
                )
            store = ClosedSchemaStore(schema_documents)
            store.verify_documents()
            receipt_id = SCHEMA_DOCUMENT_IDS[RECEIPT_SCHEMA_PATH]
            receipt_schema = store.documents[receipt_id]
            receipt_defs = receipt_schema.get("$defs")
            if not isinstance(receipt_defs, dict):
                fail("schema", "receipt schema has no $defs")
            context_schema = receipt_defs.get(
                "RoadmapAuthoringValidationContextV1"
            )
            report_schema = receipt_defs.get(
                "RoadmapAuthoringValidationReportV2"
            )
            if not isinstance(context_schema, dict) or not isinstance(
                report_schema, dict,
            ):
                fail("schema", "receipt schema lacks authoring definitions")
            store.validate(
                receipt_id, context_schema, context_value,
                "RoadmapAuthoringValidationContextV1",
            )
            validate_semantic_u64_fields(context_value, "context")
            canonical_context = jcs_canonicalize(context_value, "authoring context")
            if context_raw != canonical_context:
                fail("context", "context-fd is not exact RFC 8785 JCS")
            if context_value.get("jcs_profile") != AUTHORING_JCS_PROFILE:
                fail("context", "authoring JCS profile mismatch")
            if context_value.get("resource_limits") != AUTHORING_RESOURCE_LIMITS:
                fail("context", "authoring resource limits mismatch")
            if context_value.get("nonclaims") != AUTHORING_NONCLAIMS:
                fail("context", "authoring nonclaims mismatch")
            if context_value.get("inventory_digest_policy") != (
                AUTHORING_INVENTORY_POLICY
            ):
                fail("context", "authoring inventory policy mismatch")

            if context_value.get("validation_root_identity") != (
                observed_root_identity
            ):
                fail("context", "validation-root identity mismatch")
            first_inventory = view.inventory_file_rows()
            normalized_context_rows = normalize_inventory_rows(
                context_value.get("file_rows"),
            )
            if normalized_context_rows != first_inventory:
                fail("inventory", "context file rows differ from copied root")
            staged_paths = {
                row["path"] for row in first_inventory
                if row["source"] == "STAGED"
            }
            if staged_paths != set(TRANSACTION_OUTPUT_PATHS):
                fail("inventory", "copied root lacks the exact sixteen staged outputs")
            first_input_digest = inventory_digest(first_inventory, "INPUT")
            first_staged_digest = inventory_digest(first_inventory, "STAGED")
            first_full_digest = inventory_digest(first_inventory, "VALIDATION")
            for field, observed in (
                ("input_inventory_sha256", first_input_digest),
                ("staged_subset_inventory_sha256", first_staged_digest),
                ("validation_root_inventory_sha256", first_full_digest),
            ):
                if context_value.get(field) != observed:
                    fail("inventory", f"context {field} mismatch")

            copy_receipt = context_value.get("stage_copy_receipt")
            if not isinstance(copy_receipt, dict):
                fail("context", "stage copy receipt must be an object")
            if domain_jcs_digest(
                AUTHORING_STAGE_COPY_DOMAIN, copy_receipt,
                "authoring stage copy receipt",
            ) != context_value.get("stage_copy_receipt_sha256"):
                fail("context", "embedded stage-copy receipt digest mismatch")
            if copy_receipt.get("validation_root_identity") != observed_root_identity:
                fail("context", "stage-copy root identity mismatch")
            if copy_receipt.get("captured_git_head") != context_value.get(
                "captured_git_head"
            ):
                fail("context", "stage-copy Git HEAD mismatch")
            if copy_receipt.get("resource_limits") != AUTHORING_RESOURCE_LIMITS:
                fail("context", "stage-copy resource limits mismatch")
            receipt_rows = normalize_inventory_rows(
                copy_receipt.get("ordered_file_rows"),
            )
            if receipt_rows != first_inventory:
                fail("context", "stage-copy rows differ from copied root")
            for field, observed in (
                ("input_inventory_sha256", first_input_digest),
                ("original_stage_inventory_before_sha256", first_staged_digest),
                ("original_stage_inventory_after_sha256", first_staged_digest),
                ("copied_staged_subset_inventory_sha256", first_staged_digest),
                ("validation_root_inventory_sha256", first_full_digest),
            ):
                if copy_receipt.get(field) != observed:
                    fail("context", f"stage-copy {field} mismatch")
            copied_bytes = sum(
                parse_semantic_u64(row["bytes_u64"], "stage-copy bytes")
                for row in first_inventory if row["source"] == "STAGED"
            )
            if parse_semantic_u64(
                copy_receipt.get("copied_bytes_u64"), "copied_bytes_u64",
            ) != copied_bytes:
                fail("context", "stage-copy byte total mismatch")
            copy_started = parse_semantic_u64(
                copy_receipt.get("copy_started_monotonic_ns_u64"),
                "copy_started_monotonic_ns_u64",
            )
            copy_finished = parse_semantic_u64(
                copy_receipt.get("copy_finished_monotonic_ns_u64"),
                "copy_finished_monotonic_ns_u64",
            )
            if not copy_started <= copy_finished <= pass1_started:
                fail("context", "stage-copy/validation chronology mismatch")
            deadline_ns = AUTHORING_RESOURCE_LIMITS["deadline_seconds"] * 1_000_000_000
            if copy_finished - copy_started > deadline_ns:
                fail("context", "stage-copy deadline exceeded")

            registry, registry_raw = strict_view_json(
                view, AUTHORITY_REGISTRY_PATH, maximum=16 * 1024 * 1024,
            )
            registry_digest = authority_registry_digest(registry)
            set_digest = authority_set_digest(registry)
            if context_value.get("authority_registry_sha256") != registry_digest:
                fail("context", "context authority registry digest mismatch")
            if raw_sha256(registry_raw) == registry_digest:
                fail(
                    "authority",
                    "domain-separated registry digest unexpectedly aliases raw digest",
                )

            pointer, _, initial_pointer_sha256 = validate_authority_manifest_v3(
                view, registry, registry_digest, context_value,
            )
            kernel_id = SCHEMA_DOCUMENT_IDS[KERNEL_SCHEMA_PATH]
            kernel_defs = store.documents[kernel_id].get("$defs")
            if not isinstance(kernel_defs, dict):
                fail("schema", "kernel schema has no $defs")
            pointer_schema = kernel_defs.get("AuthorityManifestV4")
            if not isinstance(pointer_schema, dict):
                fail("schema", "kernel schema lacks AuthorityManifestV4")
            store.validate(kernel_id, pointer_schema, pointer, PLAN_POINTER_PATH)

            cross_bind_static_input_inventory(
                first_input_digest,
                context_value.get("input_inventory_sha256"),
                copy_receipt.get("input_inventory_sha256"),
                pointer.get("renderer_source_inventory_sha256"),
            )

            computed_stats, graph_value, _ = validate_staged_product_contracts(
                view, store, first_inventory, first_input_digest,
            )
            if pointer["plan_authority_sha256"] != context_value.get(
                "plan_authority_sha256"
            ):
                fail("authority", "context/pointer plan authority mismatch")
            pass1_finished = time.monotonic_ns()

            pass2_started = time.monotonic_ns()
            second_inventory = view.inventory_file_rows()
            if second_inventory != first_inventory:
                fail("inventory", "validation root changed between complete inventories")
            second_staged_digest = inventory_digest(second_inventory, "STAGED")
            second_full_digest = inventory_digest(second_inventory, "VALIDATION")
            if (
                second_staged_digest != first_staged_digest
                or second_full_digest != first_full_digest
            ):
                fail("inventory", "second inventory digest mismatch")
            final_pointer_sha256, _ = view.hash_file(
                PLAN_POINTER_PATH, 16 * 1024 * 1024,
            )
            if final_pointer_sha256 != initial_pointer_sha256:
                fail("authority", "authority pointer changed during validation")
            if graph_value.get("unified_node_count") != 146:
                fail("graph", "unified graph count changed after validation")

            context_after = os.fstat(context_fd)
            if (
                context_after.st_dev, context_after.st_ino, context_after.st_size,
                context_after.st_mtime_ns, context_after.st_ctime_ns,
            ) != (
                context_info.st_dev, context_info.st_ino, context_info.st_size,
                context_info.st_mtime_ns, context_info.st_ctime_ns,
            ):
                fail("context", "context descriptor changed during validation")
            current_report = os.fstat(report_fd)
            if current_report.st_size != 0 or (
                current_report.st_dev, current_report.st_ino,
            ) != (report_info.st_dev, report_info.st_ino):
                fail("report", "report destination changed before publication")
            root_after = os.fstat(view.root_fd)
            root_identity_fields = lambda item: (
                item.st_dev, item.st_ino, item.st_mode, item.st_nlink,
                item.st_uid, item.st_mtime_ns, item.st_ctime_ns,
            )
            if root_identity_fields(root_after) != root_identity_fields(
                view.root_stat
            ):
                fail("staged-root", "validation-root descriptor identity drift")
            pass2_finished = time.monotonic_ns()
            if not (
                copy_finished <= pass1_started <= pass1_finished
                <= pass2_started <= pass2_finished
            ):
                fail("report", "authoring pass chronology mismatch")
            if pass2_finished - pass1_started > deadline_ns:
                fail("report", "authoring validation deadline exceeded")

            # Constructing the report before this point would permit it to
            # describe a pass whose second inventory never completed.
            produced = time.monotonic_ns()
            report = {
                "schema": "tetra.v1.roadmap-authoring-validation-report.v2",
                "profile": "AUTHORING_NONPROMOTION",
                "promotion_eligible": False,
                "state": "AUTHORING_VALIDATION_ONLY",
                "report_digest_domain": AUTHORING_REPORT_DOMAIN.decode("utf-8"),
                "jcs_profile": AUTHORING_JCS_PROFILE,
                "context_sha256": domain_jcs_digest(
                    AUTHORING_CONTEXT_DOMAIN, context_value, "authoring context",
                ),
                "validation_root_identity": observed_root_identity,
                "validation_full_pass1_sha256": first_full_digest,
                "staged_subset_pass1_sha256": first_staged_digest,
                "validation_full_pass2_sha256": second_full_digest,
                "staged_subset_pass2_sha256": second_staged_digest,
                "pass1_started_monotonic_ns_u64": str(pass1_started),
                "pass1_finished_monotonic_ns_u64": str(pass1_finished),
                "pass2_started_monotonic_ns_u64": str(pass2_started),
                "pass2_finished_monotonic_ns_u64": str(pass2_finished),
                "product_task_count": computed_stats["product_nodes"],
                "product_hard_edge_count": computed_stats["product_edges"],
                "conditional_edge_count": computed_stats["conditional_edges"],
                "bootstrap_node_count": computed_stats["bootstrap_nodes"],
                "bootstrap_hard_edge_count": computed_stats["bootstrap_edges"],
                "product_bootstrap_boundary_hard_edge_count": (
                    computed_stats["boundary_edges"]
                ),
                "unified_node_count": computed_stats["unified_nodes"],
                "unified_hard_edge_count": computed_stats["unified_edges"],
                "cycle_count": computed_stats["cycles"],
                "forward_contradiction_count": (
                    computed_stats["forward_contradictions"]
                ),
                "result": "PASS",
                "validator_observation_scope": "COPIED_VALIDATION_ROOT_ONLY",
                "resource_limits": AUTHORING_RESOURCE_LIMITS,
                "nonclaims": AUTHORING_NONCLAIMS,
                "produced_monotonic_ns_u64": str(produced),
            }
            store.validate(
                receipt_id, report_schema, report,
                "RoadmapAuthoringValidationReportV2",
            )
            validate_semantic_u64_fields(report, "report")
            publish_report_descriptor(report_fd, report)
        return 0
    except ValidationError as exc:
        print(
            json.dumps(
                {
                    "schema": "tetra.v1.roadmap-authoritative-failure.v1",
                    "category": exc.category,
                    "message": exc.message,
                    "promotion_eligible": False,
                },
                sort_keys=True,
                separators=(",", ":"),
            ),
            file=sys.stderr,
        )
        return EXIT_CODES.get(exc.category, EXIT_CODES["internal"])
    except (OSError, UnicodeError, KeyError, TypeError, ValueError) as exc:
        print(
            json.dumps(
                {
                    "schema": "tetra.v1.roadmap-authoritative-failure.v1",
                    "category": "internal",
                    "message": str(exc),
                    "promotion_eligible": False,
                },
                sort_keys=True,
                separators=(",", ":"),
            ),
            file=sys.stderr,
        )
        return EXIT_CODES["internal"]


def selected_modes(args: argparse.Namespace) -> set[str]:
    normal = {
        "graph", "io", "commands", "coverage", "profiles", "rollback",
        "text", "decisions", "authority", "roadmap",
    }
    if args.all or not any(vars(args).values()):
        return normal | {"negative-fixtures"}
    modes = {
        name for name in normal
        if getattr(args, name.replace("-", "_"), False)
    }
    if args.self_test or args.negative_fixtures:
        modes.add("negative-fixtures")
    if args.authority_manifest is not None:
        modes.add("authority")
    return modes


def as_validation_error(category: str, exc: BaseException) -> ValidationError:
    return exc if isinstance(exc, ValidationError) else ValidationError(category, str(exc))


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root-fd", type=int)
    parser.add_argument("--context-fd", type=int)
    parser.add_argument("--report-fd", type=int)
    parser.add_argument("--authority-mount-fd", type=int)
    parser.add_argument("--all", action="store_true")
    parser.add_argument("--graph", action="store_true")
    parser.add_argument("--io", action="store_true")
    parser.add_argument("--commands", action="store_true")
    parser.add_argument("--coverage", action="store_true")
    parser.add_argument("--profiles", action="store_true")
    parser.add_argument("--rollback", action="store_true")
    parser.add_argument("--text", action="store_true")
    parser.add_argument("--decisions", action="store_true")
    parser.add_argument("--authority", action="store_true")
    parser.add_argument("--roadmap", action="store_true")
    parser.add_argument("--negative-fixtures", action="store_true")
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--authority-manifest", type=Path)
    args = parser.parse_args()
    fd_values = (
        args.root_fd, args.context_fd, args.report_fd,
        args.authority_mount_fd,
    )
    if any(value is not None for value in fd_values):
        developer_flags = (
            args.graph, args.io, args.commands, args.coverage, args.profiles,
            args.rollback, args.text, args.decisions, args.authority,
            args.roadmap, args.negative_fixtures, args.self_test,
            args.authority_manifest is not None,
        )
        if (
            not all(isinstance(value, int) and value >= 0 for value in fd_values)
            or not args.all or any(developer_flags)
        ):
            parser.error(
                "authoritative FD mode requires exactly --root-fd FD "
                "--context-fd FD --report-fd FD --authority-mount-fd FD --all"
            )
        return authoritative_fd_main(
            args.root_fd, args.context_fd, args.report_fd,
            args.authority_mount_fd,
        )
    modes = selected_modes(args)
    if not modes:
        parser.error("select at least one validation mode")

    stats: dict[str, int] = {}
    errors: list[ValidationError] = []
    realized_new_outputs: set[tuple[str, str]] = set()
    if args.all:
        try:
            successor_path = (
                ROOT / ".workflow/tetra-v1-roadmap-ultra-rearchitecture/"
                "product_orchestration.py"
            )
            spec = importlib.util.spec_from_file_location(
                "tetra_product_orchestration_validator", successor_path,
            )
            if spec is None or spec.loader is None:
                raise ValidationError("roadmap", "successor validator loader is absent")
            successor = importlib.util.module_from_spec(spec)
            sys.modules[spec.name] = successor
            spec.loader.exec_module(successor)
            generation = successor.load_generation(ROOT)
            successor.validate_generation(ROOT, generation)
            realized_new_outputs = {
                (row["task_id"], path["locator"])
                for row in generation["task_io"]["tasks"]
                for path in row["paths"]
                if (
                    (
                        path.get("role") == "new"
                        and path.get("output_owner") == row["task_id"]
                        and path.get("availability_phase") == "implementation"
                    )
                    or (
                        path.get("role") == "generated"
                        and path.get("access") == "read"
                        and path.get("output_owner") is None
                    )
                )
            }
            stats.update({
                "successor_product_tasks": 140,
                "successor_bootstrap_tasks": 6,
                "successor_phase_nodes": 286,
                "successor_phase_cycles": 0,
                "successor_forward_contradictions": 0,
            })
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError,
                successor.ValidationFailure if "successor" in locals() else RuntimeError) as exc:
            errors.append(as_validation_error("roadmap", exc))
    graph: GraphContext | None = None
    io: IOContext | None = None
    coverage_value: dict[str, object] | None = None
    authority_value: dict[str, object] | None = None
    ledger_text: str | None = None
    child_texts: dict[str, str] | None = None
    graph_needed = bool(modes & {
        "graph", "io", "commands", "coverage", "profiles", "rollback",
        "roadmap", "negative-fixtures",
    })
    io_needed = bool(modes & {
        "io", "commands", "profiles", "rollback", "roadmap", "negative-fixtures",
    })
    if graph_needed:
        try:
            graph_value = read_json(GRAPH, "graph")
            if graph_value.get("schema") == "tetra.v1.roadmap.task-graph.v2":
                stats.update(validate_unified_graph_contract(graph_value))
                graph_value = product_graph_v1_projection(graph_value)
            graph = validate_graph(graph_value)
            stats.update({
                "graph_nodes": len(graph.by_id),
                "graph_edges": graph.edge_count,
                "graph_cycles": 0,
                "graph_forward_violations": 0,
                "evidence_contracts": len(graph.evidence_by_task),
                "external_capabilities": len(graph.capabilities),
            })
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError) as exc:
            errors.append(as_validation_error("graph", exc))

    if graph is not None and io_needed:
        try:
            io = validate_io_container(graph, read_json(TASK_IO, "io"))
            if "io" in modes or "negative-fixtures" in modes:
                stats.update(validate_paths(
                    graph, io, realized_new_outputs=realized_new_outputs,
                ))
            if "commands" in modes or "negative-fixtures" in modes:
                stats.update(validate_commands(io))
            if "profiles" in modes or "negative-fixtures" in modes:
                stats.update(validate_profiles(io))
            if "rollback" in modes or "negative-fixtures" in modes:
                stats.update(validate_rollback(io))
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError) as exc:
            errors.append(as_validation_error("io", exc))

    if graph is not None and modes & {"coverage", "negative-fixtures"}:
        try:
            coverage_value = read_json(COVERAGE, "coverage")
            stats.update(validate_coverage(graph, coverage_value))
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError) as exc:
            errors.append(as_validation_error("coverage", exc))

    if modes & {"decisions", "negative-fixtures"}:
        try:
            ledger_text = LEDGER.read_text(encoding="utf-8")
            child_texts = {
                decision_id: path.read_text(encoding="utf-8")
                for decision_id, path in DECISION_DOCUMENTS.items()
            }
            if "decisions" in modes or "negative-fixtures" in modes:
                stats.update(validate_decision_values(ledger_text, child_texts))
                stats.update(validate_canonical_preimages())
                stats.update(validate_memory_provider_rows())
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError) as exc:
            errors.append(as_validation_error("decisions", exc))

    if "text" in modes:
        try:
            stats.update(validate_text())
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError) as exc:
            errors.append(as_validation_error("text", exc))

    if modes & {"authority", "negative-fixtures"}:
        authority_path = (
            args.authority_manifest.resolve()
            if args.authority_manifest is not None else AUTHORITY
        )
        try:
            authority_value = read_authority_manifest(authority_path)
            stats.update(validate_authority_value(authority_value))
        except (OSError, UnicodeError, TypeError, KeyError, ValidationError) as exc:
            errors.append(as_validation_error("authority", exc))

    if "roadmap" in modes:
        if graph is None or io is None:
            errors.append(ValidationError(
                "roadmap", "roadmap validation requires valid graph and task I/O",
            ))
        else:
            try:
                stats.update(validate_roadmap(graph, io))
            except (
                OSError, UnicodeError, TypeError, KeyError, ValidationError,
            ) as exc:
                errors.append(as_validation_error("roadmap", exc))

    if "negative-fixtures" in modes:
        prerequisites = (
            graph, io, coverage_value, authority_value, ledger_text, child_texts,
        )
        if any(value is None for value in prerequisites):
            errors.append(ValidationError(
                "negative-fixtures",
                "fixtures require valid graph, I/O, coverage, decisions and authority",
            ))
        elif not errors:
            try:
                stats.update(self_test(
                    graph, io, coverage_value, authority_value,
                    ledger_text, child_texts,
                ))
            except (
                OSError, UnicodeError, TypeError, KeyError, ValidationError,
            ) as exc:
                errors.append(as_validation_error("negative-fixtures", exc))

    status = "PASS" if not errors else "FAIL"
    report = deterministic_report(status, sorted(modes), stats, errors)
    print(report, file=sys.stdout if not errors else sys.stderr)
    if not errors:
        return 0
    return min(EXIT_CODES.get(error.category, EXIT_CODES["internal"]) for error in errors)


if __name__ == "__main__":
    raise SystemExit(main())
