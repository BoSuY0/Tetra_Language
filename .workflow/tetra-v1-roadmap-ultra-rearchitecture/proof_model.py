#!/usr/bin/env python3
"""Pure typed-proof model and deterministic case expander for the v1 roadmap."""

from __future__ import annotations

import copy
import hashlib
import itertools
import json
import struct
from typing import Any


EXIT_CODES = {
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

DIAGNOSTICS = {
    "RAW_COMMAND_RESULT_DIGEST_MISMATCH": "SEAL_REJECTED",
    "TASK_CAPABILITY_INVALID": "PRECONDITION_REJECTED",
    "TASK_COMMAND_DEADLINE": "DEADLINE_EXPIRED",
    "TASK_COMMAND_FAILED": "PRODUCER_FAILED",
    "TASK_CONTRACT_DIGEST_MISMATCH": "AUTHORING_CONTRACT_INVALID",
    "TASK_DECLARED_OUTPUT_MISSING": "DOMAIN_VALIDATION_REJECTED",
    "TASK_DOMAIN_RULE_REJECTED": "DOMAIN_VALIDATION_REJECTED",
    "TASK_INPUT_DIGEST_MISMATCH": "PRECONDITION_REJECTED",
    "TASK_INVALIDATION_AXIS_DRIFT": "INTEGRATION_REJECTED",
    "TASK_OUTPUT_SCHEMA_INVALID": "DOMAIN_VALIDATION_REJECTED",
    "TASK_PREDECESSOR_INVALID": "PRECONDITION_REJECTED",
    "TASK_PROOF_ROLE_ALIAS": "SEAL_REJECTED",
    "TASK_ROLLBACK_POSTCONDITION_FAILED": "RECOVERY_FAILED_FATAL",
    "TASK_STATIC_POLICY_REJECTED": "DOMAIN_VALIDATION_REJECTED",
    "TASK_UNDECLARED_OUTPUT": "DOMAIN_VALIDATION_REJECTED",
}

MUTATION_PARAMETER_VALUES: dict[str, dict[str, Any]] = {
    "BIT_FLIP": {"bit_index": 0},
    "CAP_PLUS_ONE": {"increment": 1},
    "DESTINATION_SUBSTITUTE": {"destination": "https://invalid.example"},
    "DIGEST_SUBSTITUTE": {"replacement_sha256": "0" * 64},
    "DUPLICATE": {"copy_count": 2},
    "EXPIRE": {"age_seconds_u64": "1"},
    "EXTRA_OUTPUT": {"relative_path": "__undeclared_proof_output__"},
    "FAULT_POINT_ABORT": {"abort_phase": "BEFORE_COMMIT"},
    "OMIT": {},
    "REORDER": {"permutation": "REVERSE"},
    "REPLAY": {"generation_delta": 1},
    "REVOKE": {"revocation_state": "REVOKED"},
    "ROLE_ALIAS": {"alias_mode": "SAME_PROCESS_IDENTITY"},
    "ROLLBACK_POSTCONDITION_CORRUPT": {
        "corruption_kind": "FINAL_PREDICATE_FALSE",
    },
    "SCHEMA_FIELD_SUBSTITUTE": {"replacement_kind": "TYPE_MISMATCH"},
    "SHORT_IO": {"retained_bytes_u64": "0"},
    "SIGNAL": {"signal_number": 9},
    "STALE_GENERATION": {"generation_delta": 1},
    "TIMEOUT": {"deadline_ns_u64": "1"},
}

INVALIDATION_AXES = [
    "source",
    "toolchain",
    "action",
    "image",
    "target",
    "schema",
    "ABI",
    "runtime",
    "decision",
    "threshold",
    "calibration",
    "corpus",
    "golden",
    "asset",
    "font",
    "host",
    "external-capability",
]

PROFILE_LIMITS = {
    "maximum_task_contract_jcs_bytes_u64": "16777216",
    "maximum_selector_items": 4096,
    "maximum_family_expanded_cases": 65536,
    "maximum_manifest_jcs_bytes_u64": "67108864",
    "maximum_total_expanded_cases": 1048576,
    "maximum_identifier_utf8_bytes": 256,
    "maximum_path_utf8_bytes": 4096,
}


def _jcs(value: object) -> bytes:
    return json.dumps(
        value,
        ensure_ascii=False,
        sort_keys=True,
        separators=(",", ":"),
        allow_nan=False,
    ).encode("utf-8")


def _framed_digest(domain: bytes, value: object) -> str:
    canonical = _jcs(value)
    return hashlib.sha256(
        domain + struct.pack(">Q", len(canonical)) + canonical
    ).hexdigest()


def _task_digest(domain: bytes, task_id: str, value: object) -> str:
    task = task_id.encode("utf-8")
    canonical = _jcs(value)
    return hashlib.sha256(
        domain
        + struct.pack(">I", len(task))
        + task
        + struct.pack(">Q", len(canonical))
        + canonical
    ).hexdigest()


def _parameter(
    name: str,
    value_type: str,
    *,
    required: bool = True,
    maximum_items: int = 0,
    maximum_utf8_bytes: int = 4096,
) -> dict[str, object]:
    return {
        "name": name,
        "value_type": value_type,
        "required": required,
        "maximum_items": maximum_items,
        "maximum_utf8_bytes": maximum_utf8_bytes,
    }


def _instruction(opcode: str, *operands: str) -> dict[str, object]:
    return {
        "opcode": opcode,
        "operand_names": list(operands),
    }


def _object_type(type_id: str) -> str:
    """Return the nominal VM stack type for one closed proof input type."""
    return f"OBJECT<{type_id}>"


def _opcode_signature(
    opcode: str,
    operand_roles: list[str],
    stack_input_types: list[str],
    stack_output_types: list[str],
    *,
    terminal: bool = False,
) -> dict[str, object]:
    return {
        "opcode": opcode,
        "operand_roles": operand_roles,
        "stack_input_types": stack_input_types,
        "stack_output_types": stack_output_types,
        "terminal": terminal,
    }


def _opcode_signatures() -> list[dict[str, object]]:
    """Freeze the straight-line typed proof VM stack and operand ABI."""
    a7 = _object_type("tetra.release.a7-observation.v1")
    aggregate = _object_type("tetra.remote-publish-aggregate.v1")
    capability_set = _object_type("tetra.external-capability-receipt-set.v1")
    claim_row = _object_type("tetra.surface.text-evidence-claim-row.v1")
    claim_set = _object_type("tetra.proof.claim-verdict-set.v1")
    file_output = _object_type("tetra.proof.file-output.v1")
    forbidden_set = _object_type("tetra.proof.forbidden-observation-set.v1")
    raw_result = _object_type("tetra.release.raw-command-result.v1")
    registry = _object_type("tetra.surface.text-evidence-claim-registry.v1")
    rollback = _object_type("tetra.proof.rollback-receipt.v1")
    state = _object_type("tetra.proof.state-snapshot.v1")
    step = _object_type("tetra.remote-publish-step-receipt.v1")
    tree = _object_type("tetra.proof.tree-output.v1")
    rows = [
        _opcode_signature("A7_AUTHORIZED", [], [a7, "STRING", "STRING", "STRING"], ["BOOL"]),
        _opcode_signature("A7_INPUT_LOCATOR_EQUALS", [], [a7, "STRING"], ["BOOL"]),
        _opcode_signature("AGGREGATE_CONTAINS_STEP", [], [aggregate, step], ["BOOL"]),
        _opcode_signature(
            "AGGREGATE_DESTINATION_SET_EQUALS", [],
            [aggregate, "STRING_ARRAY"], ["BOOL"],
        ),
        _opcode_signature(
            "AGGREGATE_INPUT_LOCATOR_EQUALS", [], [aggregate, "STRING"], ["BOOL"],
        ),
        _opcode_signature("ALL_TRUE", ["BOOL_COUNT"], ["$BOOL_COUNT"], ["BOOL"]),
        _opcode_signature(
            "CAPABILITY_SET_VALID", [],
            [capability_set, "STRING_ARRAY", "STRING", "STRING"], ["BOOL"],
        ),
        _opcode_signature("COMMAND_OUTPUT_BOUND", [], [raw_result, "STRING", "STRING"], ["BOOL"]),
        _opcode_signature(
            "EXTERNAL_COMMIT_STATE_EQUALS", [],
            [aggregate, "STRING", "STRING"], ["BOOL"],
        ),
        _opcode_signature(
            "EXTERNAL_DESTINATION_VALID", [],
            [step, "STRING", "STRING", "STRING", "INTEGER"], ["BOOL"],
        ),
        _opcode_signature("EXTERNAL_REMOTE_IMMUTABLE", [], [step, "STRING"], ["BOOL"]),
        _opcode_signature(
            "EXTERNAL_SUBJECTS_MATCH", [],
            [step, aggregate, "STRING", "STRING"], ["BOOL"],
        ),
        _opcode_signature("FIELD_STRING", ["FIELD_NAME"], [claim_row], ["STRING"]),
        _opcode_signature("FILE_DIGEST_RULE_MATCH", [], [file_output, "STRING", "STRING"], ["BOOL"]),
        _opcode_signature("FILE_REGULAR_NO_SYMLINK", [], [file_output], ["BOOL"]),
        _opcode_signature(
            "FORBIDDEN_OBSERVATION_ABSENT", [],
            [forbidden_set, "STRING", "STRING_ARRAY"], ["BOOL"],
        ),
        _opcode_signature("LOAD_INPUT", ["INPUT_TYPE_ID"], [], ["$INPUT_TYPE"]),
        _opcode_signature("LOAD_PARAMETER", ["PARAMETER_NAME"], [], ["$PARAMETER_TYPE"]),
        _opcode_signature(
            "LOOKUP_UNIQUE_BY_ID", ["FIELD_NAME"],
            [registry, "STRING"], [claim_row],
        ),
        _opcode_signature("OBJECT_JCS_SHA256", [], [claim_row], ["SHA256"]),
        _opcode_signature("PRIVATE_STAGE_VALID", [], [state], ["BOOL"]),
        _opcode_signature("RAW_INPUT_SHA256", [], [registry], ["SHA256"]),
        _opcode_signature(
            "RAW_RESULT_INPUT_LOCATOR_EQUALS", [],
            [raw_result, "STRING"], ["BOOL"],
        ),
        _opcode_signature(
            "REGISTRY_INPUT_LOCATOR_EQUALS", [], [registry, "STRING"], ["BOOL"],
        ),
        _opcode_signature("RETURN", [], ["BOOL"], ["VERDICT"], terminal=True),
        _opcode_signature("ROLLBACK_POSTCONDITION_VALID", [], [rollback], ["BOOL"]),
        _opcode_signature("SHA256_EQUALS", [], ["SHA256", "SHA256"], ["BOOL"]),
        _opcode_signature("STATE_DIGEST_UNCHANGED", [], [state], ["BOOL"]),
        _opcode_signature("STEP_INPUT_LOCATOR_EQUALS", [], [step, "STRING"], ["BOOL"]),
        _opcode_signature(
            "JSON_RESOLUTION_BOUND", [],
            [
                file_output, "STRING", "STRING", "STRING", "STRING",
                "STRING", "STRING",
                "STRING_ARRAY", "STRING_ARRAY",
            ],
            ["BOOL"],
        ),
        _opcode_signature(
            "STRICT_JSON_SYNTAX_VALID", [],
            [file_output, "STRING", "STRING"], ["BOOL"],
        ),
        _opcode_signature("STRING_EQUALS", [], ["STRING", "STRING"], ["BOOL"]),
        _opcode_signature(
            "TASK_AGGREGATE_VALID", [],
            [
                claim_set, raw_result, "STRING_ARRAY", "STRING_ARRAY",
                "STRING_ARRAY",
            ],
            ["BOOL"],
        ),
        _opcode_signature("TREE_MERKLE_VALID", [], [tree, "STRING", "STRING"], ["BOOL"]),
    ]
    return sorted(rows, key=lambda item: str(item["opcode"]).encode("utf-8"))


def _predicate(
    module_id: str,
    inputs: list[str],
    parameters: list[dict[str, object]],
    program: list[dict[str, object]],
    reject_exit_class: str,
) -> dict[str, object]:
    return {
        "predicate_module_id": module_id,
        "input_type_ids": sorted(inputs, key=lambda item: item.encode("utf-8")),
        "output_type_id": "tetra.proof.verdict.v1",
        "parameter_fields": sorted(
            parameters,
            key=lambda item: str(item["name"]).encode("utf-8"),
        ),
        "opcode_program": program,
        "maximum_steps": len(program),
        "maximum_stack_depth": 32,
        "pass_exit_class": "SUCCESS",
        "reject_exit_class": reject_exit_class,
        "implementation_owner_ids": ["WK-EXE-01", "WK-EXE-03"],
    }


def _text_claim_program() -> list[dict[str, object]]:
    registry = "tetra.surface.text-evidence-claim-registry.v1"

    def lookup() -> list[dict[str, object]]:
        return [
            _instruction("LOAD_INPUT", registry),
            _instruction("LOAD_PARAMETER", "claim_id"),
            _instruction("LOOKUP_UNIQUE_BY_ID", "claim_id"),
        ]

    return [
        _instruction("LOAD_INPUT", registry),
        _instruction("LOAD_PARAMETER", "authority_path"),
        _instruction("REGISTRY_INPUT_LOCATOR_EQUALS"),
        _instruction("LOAD_INPUT", registry),
        _instruction("RAW_INPUT_SHA256"),
        _instruction("LOAD_PARAMETER", "authority_sha256"),
        _instruction("SHA256_EQUALS"),
        *lookup(),
        _instruction("OBJECT_JCS_SHA256"),
        _instruction("LOAD_PARAMETER", "claim_payload_sha256"),
        _instruction("SHA256_EQUALS"),
        *lookup(),
        _instruction("FIELD_STRING", "claim_id"),
        _instruction("LOAD_PARAMETER", "claim_id"),
        _instruction("STRING_EQUALS"),
        *lookup(),
        _instruction("FIELD_STRING", "evidence_schema"),
        _instruction("LOAD_PARAMETER", "evidence_schema"),
        _instruction("STRING_EQUALS"),
        *lookup(),
        _instruction("FIELD_STRING", "producer_task_id"),
        _instruction("LOAD_PARAMETER", "producer_task_id"),
        _instruction("STRING_EQUALS"),
        _instruction("ALL_TRUE", "6"),
        _instruction("RETURN"),
    ]


def _predicate_modules() -> list[dict[str, object]]:
    file_input = "tetra.proof.file-output.v1"
    raw_input = "tetra.release.raw-command-result.v1"
    common_file_parameters = [
        _parameter("digest_rule", "STRING"),
        _parameter("locator", "STRING"),
        _parameter("producer_command_id", "STRING"),
    ]

    def bytes_program() -> list[dict[str, object]]:
        return [
            _instruction("LOAD_INPUT", file_input),
            _instruction("FILE_REGULAR_NO_SYMLINK"),
            _instruction("LOAD_INPUT", file_input),
            _instruction("LOAD_PARAMETER", "digest_rule"),
            _instruction("LOAD_PARAMETER", "locator"),
            _instruction("FILE_DIGEST_RULE_MATCH"),
            _instruction("LOAD_INPUT", raw_input),
            _instruction("LOAD_PARAMETER", "producer_command_id"),
            _instruction("LOAD_PARAMETER", "locator"),
            _instruction("COMMAND_OUTPUT_BOUND"),
        ]

    def external_program(*, publication: bool) -> list[dict[str, object]]:
        step = "tetra.remote-publish-step-receipt.v1"
        aggregate = "tetra.remote-publish-aggregate.v1"
        capability = "tetra.external-capability-receipt-set.v1"
        rows = [
            _instruction("LOAD_INPUT", capability),
            _instruction("LOAD_PARAMETER", "required_capability_ids"),
            _instruction("LOAD_PARAMETER", "destination_locator"),
            _instruction("LOAD_PARAMETER", "destination_scheme"),
            _instruction("CAPABILITY_SET_VALID"),
            _instruction("LOAD_INPUT", step),
            _instruction("LOAD_PARAMETER", "destination_locator"),
            _instruction("LOAD_PARAMETER", "destination_scheme"),
            _instruction("LOAD_PARAMETER", "destination_id"),
            _instruction("LOAD_PARAMETER", "destination_sequence"),
            _instruction("EXTERNAL_DESTINATION_VALID"),
            _instruction("LOAD_INPUT", step),
            _instruction("LOAD_INPUT", aggregate),
            _instruction("LOAD_PARAMETER", "request_subject_sha256_pointer"),
            _instruction("LOAD_PARAMETER", "response_subject_sha256_pointer"),
            _instruction("EXTERNAL_SUBJECTS_MATCH"),
            _instruction("LOAD_INPUT", step),
            _instruction("LOAD_PARAMETER", "remote_version_or_etag_pointer"),
            _instruction("EXTERNAL_REMOTE_IMMUTABLE"),
            _instruction("LOAD_INPUT", aggregate),
            _instruction("LOAD_INPUT", step),
            _instruction("AGGREGATE_CONTAINS_STEP"),
            _instruction("LOAD_INPUT", aggregate),
            _instruction("LOAD_PARAMETER", "ordered_destination_ids"),
            _instruction("AGGREGATE_DESTINATION_SET_EQUALS"),
            _instruction("LOAD_INPUT", aggregate),
            _instruction("LOAD_PARAMETER", "authenticated_commit_state"),
            _instruction("LOAD_PARAMETER", "publication_boundary"),
            _instruction("EXTERNAL_COMMIT_STATE_EQUALS"),
            _instruction("LOAD_INPUT", step),
            _instruction("LOAD_PARAMETER", "step_receipt_locator"),
            _instruction("STEP_INPUT_LOCATOR_EQUALS"),
            _instruction("LOAD_INPUT", aggregate),
            _instruction("LOAD_PARAMETER", "aggregate_receipt_locator"),
            _instruction("AGGREGATE_INPUT_LOCATOR_EQUALS"),
            _instruction("LOAD_INPUT", raw_input),
            _instruction("LOAD_PARAMETER", "producer_command_id"),
            _instruction("LOAD_PARAMETER", "destination_locator"),
            _instruction("COMMAND_OUTPUT_BOUND"),
            _instruction("LOAD_INPUT", raw_input),
            _instruction("LOAD_PARAMETER", "raw_command_result_locator"),
            _instruction("RAW_RESULT_INPUT_LOCATOR_EQUALS"),
        ]
        count = 11
        if publication:
            a7 = "tetra.release.a7-observation.v1"
            rows.extend([
                _instruction("LOAD_INPUT", a7),
                _instruction("LOAD_PARAMETER", "a7_observation_locator"),
                _instruction("A7_INPUT_LOCATOR_EQUALS"),
                _instruction("LOAD_INPUT", a7),
                _instruction("LOAD_PARAMETER", "a7_observation_locator"),
                _instruction("LOAD_PARAMETER", "classifier_outcome_locator"),
                _instruction("LOAD_PARAMETER", "credential_receipt_locator"),
                _instruction("A7_AUTHORIZED"),
            ])
            count += 2
        rows.extend([_instruction("ALL_TRUE", str(count)), _instruction("RETURN")])
        return rows

    external_parameters = [
        _parameter("aggregate_receipt_locator", "STRING"),
        _parameter("authenticated_commit_state", "STRING"),
        _parameter("destination_id", "STRING"),
        _parameter("destination_locator", "STRING"),
        _parameter("destination_scheme", "STRING"),
        _parameter("destination_sequence", "INTEGER"),
        _parameter(
            "ordered_destination_ids", "STRING_ARRAY", maximum_items=64,
        ),
        _parameter("producer_command_id", "STRING"),
        _parameter("publication_boundary", "STRING"),
        _parameter("raw_command_result_locator", "STRING"),
        _parameter("remote_version_or_etag_pointer", "STRING"),
        _parameter("request_subject_sha256_pointer", "STRING"),
        _parameter("response_subject_sha256_pointer", "STRING"),
        _parameter(
            "required_capability_ids", "STRING_ARRAY", maximum_items=16,
        ),
        _parameter("step_receipt_locator", "STRING"),
    ]
    json_resolution_parameters = [
        _parameter("schema_document_locator", "STRING"),
        _parameter("schema_fragment", "STRING"),
        _parameter("schema_id", "STRING"),
        _parameter("schema_resolution_class", "STRING"),
        _parameter("schema_resolution_id", "STRING"),
        _parameter("schema_resolution_sha256", "STRING"),
        _parameter(
            "validator_command_ids", "STRING_ARRAY", maximum_items=2,
        ),
        _parameter(
            "validator_source_paths", "STRING_ARRAY", maximum_items=2,
        ),
    ]

    def json_validation_program() -> list[dict[str, object]]:
        return [
            _instruction("LOAD_INPUT", file_input),
            _instruction("LOAD_PARAMETER", "duplicate_key_policy"),
            _instruction("LOAD_PARAMETER", "canonicalization_policy"),
            _instruction("STRICT_JSON_SYNTAX_VALID"),
            _instruction("LOAD_INPUT", file_input),
            _instruction("LOAD_PARAMETER", "schema_id"),
            _instruction("LOAD_PARAMETER", "schema_resolution_class"),
            _instruction("LOAD_PARAMETER", "schema_resolution_id"),
            _instruction("LOAD_PARAMETER", "schema_resolution_sha256"),
            _instruction("LOAD_PARAMETER", "schema_document_locator"),
            _instruction("LOAD_PARAMETER", "schema_fragment"),
            _instruction("LOAD_PARAMETER", "validator_command_ids"),
            _instruction("LOAD_PARAMETER", "validator_source_paths"),
            _instruction("JSON_RESOLUTION_BOUND"),
        ]
    modules = [
        _predicate(
            "CANONICAL_STATE_UNCHANGED_V1",
            ["tetra.proof.state-snapshot.v1"],
            [],
            [
                _instruction("LOAD_INPUT", "tetra.proof.state-snapshot.v1"),
                _instruction("STATE_DIGEST_UNCHANGED"),
                _instruction("RETURN"),
            ],
            "INTEGRATION_REJECTED",
        ),
        _predicate(
            "DECLARED_BYTES_OUTPUT_V1",
            [file_input, raw_input],
            common_file_parameters,
            [*bytes_program(), _instruction("ALL_TRUE", "3"), _instruction("RETURN")],
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "DECLARED_EVIDENCE_ENVELOPE_V1",
            [file_input, raw_input],
            [
                *common_file_parameters,
                _parameter("canonicalization_policy", "STRING"),
                _parameter("duplicate_key_policy", "STRING"),
                *json_resolution_parameters,
            ],
            [
                *bytes_program(),
                *json_validation_program(),
                _instruction("ALL_TRUE", "5"),
                _instruction("RETURN"),
            ],
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "DECLARED_EXTERNAL_OUTPUT_V1",
            [
                "tetra.external-capability-receipt-set.v1",
                "tetra.remote-publish-aggregate.v1",
                "tetra.remote-publish-step-receipt.v1",
                raw_input,
            ],
            external_parameters,
            external_program(publication=False),
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "DECLARED_JSON_OUTPUT_V1",
            [file_input, raw_input],
            [
                *common_file_parameters,
                _parameter("canonicalization_policy", "STRING"),
                _parameter("duplicate_key_policy", "STRING"),
                *json_resolution_parameters,
            ],
            [
                *bytes_program(),
                *json_validation_program(),
                _instruction("ALL_TRUE", "5"),
                _instruction("RETURN"),
            ],
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "DECLARED_PUBLICATION_OUTPUT_V1",
            [
                "tetra.external-capability-receipt-set.v1",
                "tetra.release.a7-observation.v1",
                "tetra.remote-publish-aggregate.v1",
                "tetra.remote-publish-step-receipt.v1",
                raw_input,
            ],
            [
                *external_parameters,
                _parameter("a7_observation_locator", "STRING"),
                _parameter("classifier_outcome_locator", "STRING"),
                _parameter("credential_receipt_locator", "STRING"),
            ],
            external_program(publication=True),
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "DECLARED_TREE_OUTPUT_V1",
            ["tetra.proof.tree-output.v1", raw_input],
            common_file_parameters,
            [
                _instruction("LOAD_INPUT", "tetra.proof.tree-output.v1"),
                _instruction("LOAD_PARAMETER", "digest_rule"),
                _instruction("LOAD_PARAMETER", "locator"),
                _instruction("TREE_MERKLE_VALID"),
                _instruction("LOAD_INPUT", raw_input),
                _instruction("LOAD_PARAMETER", "producer_command_id"),
                _instruction("LOAD_PARAMETER", "locator"),
                _instruction("COMMAND_OUTPUT_BOUND"),
                _instruction("ALL_TRUE", "2"),
                _instruction("RETURN"),
            ],
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "FORBIDDEN_OBSERVATION_ABSENT_V1",
            ["tetra.proof.forbidden-observation-set.v1"],
            [
                _parameter("detector_command_ids", "STRING_ARRAY", maximum_items=4096),
                _parameter("observation_pointer", "STRING"),
                _parameter("rule_id", "STRING"),
            ],
            [
                _instruction("LOAD_INPUT", "tetra.proof.forbidden-observation-set.v1"),
                _instruction("LOAD_PARAMETER", "rule_id"),
                _instruction("LOAD_PARAMETER", "detector_command_ids"),
                _instruction("FORBIDDEN_OBSERVATION_ABSENT"),
                _instruction("RETURN"),
            ],
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "PRIVATE_STAGE_STATE_V1",
            ["tetra.proof.state-snapshot.v1"],
            [],
            [
                _instruction("LOAD_INPUT", "tetra.proof.state-snapshot.v1"),
                _instruction("PRIVATE_STAGE_VALID"),
                _instruction("RETURN"),
            ],
            "PRECONDITION_REJECTED",
        ),
        _predicate(
            "ROLLBACK_POSTCONDITION_V1",
            ["tetra.proof.rollback-receipt.v1"],
            [],
            [
                _instruction("LOAD_INPUT", "tetra.proof.rollback-receipt.v1"),
                _instruction("ROLLBACK_POSTCONDITION_VALID"),
                _instruction("RETURN"),
            ],
            "RECOVERY_FAILED_FATAL",
        ),
        _predicate(
            "TASK_AGGREGATE_V1",
            ["tetra.proof.claim-verdict-set.v1", raw_input],
            [
                _parameter("forbidden_rule_ids", "STRING_ARRAY", maximum_items=4096),
                _parameter("required_claim_ids", "STRING_ARRAY", maximum_items=4096),
                _parameter("required_command_ids", "STRING_ARRAY", maximum_items=4096),
            ],
            [
                _instruction("LOAD_INPUT", "tetra.proof.claim-verdict-set.v1"),
                _instruction("LOAD_INPUT", raw_input),
                _instruction("LOAD_PARAMETER", "required_claim_ids"),
                _instruction("LOAD_PARAMETER", "required_command_ids"),
                _instruction("LOAD_PARAMETER", "forbidden_rule_ids"),
                _instruction("TASK_AGGREGATE_VALID"),
                _instruction("RETURN"),
            ],
            "DOMAIN_VALIDATION_REJECTED",
        ),
        _predicate(
            "TEXT_EVIDENCE_AUTHORITY_V1",
            ["tetra.surface.text-evidence-claim-registry.v1"],
            [
                _parameter("authority_path", "STRING"),
                _parameter("authority_sha256", "SHA256"),
                _parameter("claim_id", "STRING"),
                _parameter("claim_payload_sha256", "SHA256"),
                _parameter("evidence_schema", "STRING"),
                _parameter("producer_task_id", "STRING"),
            ],
            _text_claim_program(),
            "DOMAIN_VALIDATION_REJECTED",
        ),
    ]
    return sorted(modules, key=lambda item: str(item["predicate_module_id"]).encode())


def _operator_parameter_fields(operator_id: str) -> list[dict[str, object]]:
    values = MUTATION_PARAMETER_VALUES[operator_id]
    result = []
    for name, value in values.items():
        if isinstance(value, int):
            value_type = "INTEGER"
        elif name.endswith("_sha256"):
            value_type = "SHA256"
        elif name.endswith("_u64"):
            value_type = "U64_DECIMAL"
        else:
            value_type = "STRING"
        result.append(_parameter(name, value_type))
    return sorted(result, key=lambda item: str(item["name"]).encode())


def _mutation_operators() -> list[dict[str, object]]:
    rows = []
    for operator_id in sorted(MUTATION_PARAMETER_VALUES, key=lambda item: item.encode()):
        rows.append(
            {
                "mutation_operator_id": operator_id,
                "target_kind_ids": [
                    "CAPABILITY_RECEIPT",
                    "COMMAND_RESULT",
                    "GRAPH_ROW",
                    "LOCATOR",
                    "PREDECESSOR",
                    "ROLE_BINDING",
                    "SEMANTIC_AXIS",
                    "STATE",
                ],
                "parameter_fields": _operator_parameter_fields(operator_id),
                "maximum_steps": 64,
                "maximum_mutated_bytes_u64": "4096",
                "failure_atomicity": "PRIVATE_STAGE_CREATE_ONLY",
            }
        )
    return rows


def _rollback_profiles() -> list[dict[str, object]]:
    definitions = {
        "ATOMIC_EXCHANGE_ROLLBACK": (
            "before generation selector publication",
            ["archive failed evidence", "retain selected generation", "reject selector advance"],
            "identical transaction or strictly newer generation",
            "old-or-new valid generation",
            ["in-place rewrite", "mixed-generation selection"],
            "old valid generation remains selected or a complete new generation is selected",
        ),
        "EXTERNAL_POST_COMMIT_NO_ROLLBACK": (
            "after authenticated_external_commit_observed becomes true",
            ["append partial receipt", "read back exact remote state", "stop further writes"],
            "no destructive rollback; same-byte continuation after fresh A7 only",
            "attempt-ID and subject-digest guarded",
            ["force update", "remote delete", "visibility revert"],
            "remote observations are explicit and no unrecorded mutation occurs",
        ),
        "EXTERNAL_PREFLIGHT_NO_WRITE": (
            "before authenticated_external_commit_observed becomes true",
            ["perform zero external writes", "record NO_GO or UNDECIDED"],
            "fresh intent and authenticated observation",
            "zero-write preflight",
            ["credential request", "publication", "signing"],
            "zero external writes and unchanged publication state",
        ),
        "NO_MUTATION": (
            "before candidate or external mutation",
            ["leave all state unchanged", "retain rejection evidence"],
            "fresh identical validated input only",
            "trivial no-mutation",
            ["delete user data", "rewrite canonical state"],
            "canonical bytes and authority pointers are unchanged",
        ),
        "PRIVATE_STAGE_DISCARD": (
            "before integration commit",
            ["close task-owned descriptors", "discard verified private stage", "retain evidence"],
            "new run ID and fresh private stage",
            "generation and identity guarded",
            ["delete user-owned path", "git clean", "git reset"],
            "no declared output is integrated and canonical state is unchanged",
        ),
        "PROCESS_REAP_AND_RESOURCE_CLOSE": (
            "after process or resource creation and before integration",
            ["cancel unstarted work", "close affine descriptors", "reap owned processes"],
            "fresh generation after complete reap",
            "generation and close-once guarded",
            ["publish partial output", "reuse live generation"],
            "zero task-owned live processes or descriptors and no integrated output",
        ),
        "SECRET_ZEROIZE_REAP_AND_EXIT_GROUP": (
            "after secret adoption",
            ["close affine descriptors", "raw exit_group", "zero and reread secret pages"],
            "fresh process and credential generation only",
            "terminal process lifecycle",
            ["hot key reuse", "post-ready munlock", "secret log"],
            "process exited with no live credential owner or readiness receipt",
        ),
    }
    rows = []
    for profile_id in sorted(definitions, key=lambda item: item.encode()):
        trigger, actions, retry, idem, forbidden, predicate = definitions[profile_id]
        rows.append(
            {
                "profile_id": profile_id,
                "trigger_boundary": trigger,
                "ordered_actions": actions,
                "retry_policy": retry,
                "idempotence": idem,
                "preserved_raw_evidence": True,
                "forbidden_cleanup": sorted(forbidden, key=lambda item: item.encode()),
                "final_predicate": predicate,
            }
        )
    return rows


def build_profile() -> dict[str, object]:
    value = {
        "schema": "tetra.v1.roadmap.proof-profile.v1",
        "opcode_signatures": _opcode_signatures(),
        "predicate_modules": _predicate_modules(),
        "mutation_operators": _mutation_operators(),
        "exit_classes": [
            {"exit_class": key, "exit_code": EXIT_CODES[key]}
            for key in sorted(EXIT_CODES, key=lambda item: item.encode())
        ],
        "diagnostic_codes": [
            {"diagnostic_code": key, "exit_class": DIAGNOSTICS[key]}
            for key in sorted(DIAGNOSTICS, key=lambda item: item.encode())
        ],
        "rollback_profiles": _rollback_profiles(),
        "limits": PROFILE_LIMITS,
    }
    value["proof_profile_sha256"] = _framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0",
        value,
    )
    return value


def _operator_binding(
    operator_id: str,
    exit_class: str,
    diagnostic: str,
    fault_point_id: str,
    rollback_profile_id: str,
) -> dict[str, object]:
    return {
        "mutation_operator_id": operator_id,
        "mutation_parameters": copy.deepcopy(MUTATION_PARAMETER_VALUES[operator_id]),
        "expected_exit_class": exit_class,
        "expected_exit_code": EXIT_CODES[exit_class],
        "expected_diagnostic_code": diagnostic,
        "expected_verdict": "REJECTED_FAIL_CLOSED",
        "fault_point_id": fault_point_id,
        "rollback_profile_id": rollback_profile_id,
    }


def _default_rollback(task_id: str, phase: str) -> str:
    if task_id == "V1-073":
        return "SECRET_ZEROIZE_REAP_AND_EXIT_GROUP"
    if task_id in {"V1-003", "V1-010", "V1-101T"}:
        return "ATOMIC_EXCHANGE_ROLLBACK"
    if phase in {"R2", "R3", "R4", "R5", "R6"}:
        return "PROCESS_REAP_AND_RESOURCE_CLOSE"
    return "PRIVATE_STAGE_DISCARD"


def _rollback_bindings(
    task_id: str,
    phase: str,
    command_ids: list[str],
) -> tuple[list[dict[str, object]], str]:
    local_fault_points = [
        *[f"BEFORE_LOCAL_COMMIT:{value}" for value in command_ids],
        *[f"AFTER_LOCAL_COMMIT:{value}" for value in command_ids],
        "BEFORE_DOMAIN_VALIDATOR",
        "ROLLBACK_POSTCONDITION",
    ]
    if task_id in {"V1-135B", "V1-144B"}:
        return (
            [
                {
                    "profile_id": "EXTERNAL_PREFLIGHT_NO_WRITE",
                    "activation_predicate_id": (
                        "authenticated_external_commit_observed=false"
                    ),
                    "applicable_fault_point_ids": sorted(
                        [
                            *local_fault_points,
                            "BEFORE_A7_VALIDATION",
                            "BEFORE_AUTHENTICATED_EXTERNAL_COMMIT",
                            "BEFORE_CREDENTIAL_ACCESS",
                            "BEFORE_FIRST_REMOTE_WRITE",
                        ],
                        key=lambda item: item.encode("utf-8"),
                    ),
                },
                {
                    "profile_id": "EXTERNAL_POST_COMMIT_NO_ROLLBACK",
                    "activation_predicate_id": (
                        "authenticated_external_commit_observed=true"
                    ),
                    "applicable_fault_point_ids": [
                        "AFTER_AUTHENTICATED_EXTERNAL_COMMIT",
                    ],
                },
            ],
            "EXTERNAL_PREFLIGHT_NO_WRITE",
        )
    profile_id = _default_rollback(task_id, phase)
    return (
        [
            {
                "profile_id": profile_id,
                "activation_predicate_id": "task_private_stage_exists=true",
                "applicable_fault_point_ids": sorted(
                    local_fault_points,
                    key=lambda item: item.encode("utf-8"),
                ),
            }
        ],
        profile_id,
    )


def _runner_binding(task_id: str, commands: list[dict[str, object]]) -> dict[str, object]:
    if task_id.startswith("WK-EXE-"):
        ordinal = int(task_id.rsplit("-", 1)[1])
        replay_targets = (
            [f"WK-EXE-{index:02d}" for index in range(1, ordinal + 1)]
            if ordinal >= 5
            else [task_id]
        )
        return {
            "mode": "RETROSPECTIVE_BOOTSTRAP",
            "runner_binding_id": (
                f"RETROSPECTIVE:{task_id}:"
                "CORPUS-WK-EXE-05:ACCEPT-WK-EXE-06"
            ),
            "mutation_corpus_owner_task_id": "WK-EXE-05",
            "replay_acceptance_owner_task_id": "WK-EXE-06",
            "product_dispatch_before_replay": False,
            "provisional_receipt_schema": (
                "tetra.v1.bootstrap-provisional-receipt.v1"
            ),
            "replay_target_task_ids": replay_targets,
        }
    command_ids = [
        str(row["id"])
        for row in commands
        if row["class"] == "mutation_runner"
    ]
    if len(command_ids) != 1:
        raise ValueError(f"{task_id}: mutation runner ownership is not singular")
    return {
        "mode": "IN_TASK",
        "runner_binding_id": f"IN-TASK:{task_id}",
        "runner_command_id": command_ids[0],
    }


def _validator_bindings(task_id: str) -> list[str]:
    values = [
        "PROOF-ENGINE-A:WK-EXE-03.proof_engine_a.0",
        "PROOF-ENGINE-B:WK-EXE-03.proof_engine_b.0",
    ]
    if not task_id.startswith("WK-EXE-"):
        values.append(f"TASK-DOMAIN:{task_id}.domain_validator.0")
    return sorted(values, key=lambda item: item.encode("utf-8"))


def _input_locators(io_row: dict[str, object]) -> list[str]:
    values = {
        str(row["locator"])
        for row in io_row["paths"]
        if row["kind"] != "external"
        and row["access"] in {"read", "read_write"}
    }
    return sorted(values, key=lambda item: item.encode("utf-8"))


def _external_capability_ids(
    graph_row: dict[str, object],
    io_row: dict[str, object],
) -> list[str]:
    values = set(str(value) for value in graph_row["external_requirements"])
    values.update(
        str(row["locator"])
        for row in io_row["paths"]
        if row["role"] == "external"
    )
    return sorted(values, key=lambda item: item.encode("utf-8"))


def _json_resolution_parameters(
    binding: dict[str, object],
) -> dict[str, object]:
    required = {
        "schema_id", "resolver_class", "resolver_id",
        "schema_document_path", "schema_fragment",
        "schema_document_sha256", "validator_command_ids",
        "validator_source_paths", "proof_engine_role", "seal_only_allowed",
    }
    if set(binding) != required or binding["seal_only_allowed"] is not False:
        raise ValueError("JSON resolution binding is not closed/fail-closed")
    validator_ids = binding["validator_command_ids"]
    validator_sources = binding["validator_source_paths"]
    if (
        not isinstance(validator_ids, list)
        or not validator_ids
        or len(validator_ids) > 2
        or len(set(validator_ids)) != len(validator_ids)
        or not isinstance(validator_sources, list)
        or not validator_sources
        or len(validator_sources) > 2
        or len(set(validator_sources)) != len(validator_sources)
    ):
        raise ValueError("JSON resolution validator role set is invalid")
    return {
        "schema_document_locator": (
            binding["schema_document_path"]
            if binding["schema_document_path"] is not None else "NONE"
        ),
        "schema_fragment": (
            binding["schema_fragment"]
            if binding["schema_fragment"] is not None else "NONE"
        ),
        "schema_id": binding["schema_id"],
        "schema_resolution_class": binding["resolver_class"],
        "schema_resolution_id": binding["resolver_id"],
        "schema_resolution_sha256": (
            binding["schema_document_sha256"]
            if binding["schema_document_sha256"] is not None
            else "BOUND_BY_OUTPUT_CONTENT_REGISTRY_V1"
        ),
        "validator_command_ids": validator_ids,
        "validator_source_paths": validator_sources,
    }


def _claims(
    task_id: str,
    io_row: dict[str, object],
    detail: dict[str, object],
    text_claim_rows: list[dict[str, object]],
    text_authority_path: str,
    text_authority_sha256: str,
    json_schema_bindings: dict[str, dict[str, object]],
    external_output_bindings: dict[str, dict[str, object]],
) -> list[dict[str, object]]:
    edges = {
        str(row["locator"]): str(row["producer_command_id"])
        for row in io_row["command_output_edges"]
    }
    paths = {str(row["locator"]): row for row in io_row["paths"]}
    inputs = _input_locators(io_row)
    if text_claim_rows and text_authority_path not in inputs:
        raise ValueError(
            f"{task_id}: text-evidence authority is not a declared input"
        )
    validators = _validator_bindings(task_id)
    claims: list[dict[str, object]] = []
    positive_ids: list[str] = []
    for locator in io_row["declared_output_locators"]:
        locator = str(locator)
        digest = hashlib.sha256(locator.encode("utf-8")).hexdigest()
        claim_id = f"TASK.{task_id}.OUTPUT.{digest}"
        positive_ids.append(claim_id)
        path = paths[locator]
        if path["kind"] == "directory":
            module_id = "DECLARED_TREE_OUTPUT_V1"
            parameters = {
                "digest_rule": str(path["digest_rule"]),
                "locator": locator,
                "producer_command_id": edges[locator],
            }
        elif path["kind"] == "external":
            module_id = (
                "DECLARED_PUBLICATION_OUTPUT_V1"
                if task_id in {"V1-135B", "V1-144B"}
                else "DECLARED_EXTERNAL_OUTPUT_V1"
            )
            binding = external_output_bindings.get(locator)
            required = {
                "a7_observation_locator", "aggregate_receipt_locator",
                "authenticated_commit_state", "classifier_outcome_locator",
                "credential_receipt_locator", "destination_id",
                "destination_locator", "destination_scheme",
                "destination_sequence", "ordered_destination_ids",
                "publication_boundary", "raw_command_result_locator",
                "remote_version_or_etag_pointer",
                "request_subject_sha256_pointer",
                "required_capability_ids", "response_subject_sha256_pointer",
                "step_receipt_locator",
            }
            if binding is None or set(binding) != required:
                raise ValueError(
                    f"{task_id}: external output binding is not closed: {locator}"
                )
            parameters = {
                "a7_observation_locator": binding["a7_observation_locator"],
                "aggregate_receipt_locator": binding[
                    "aggregate_receipt_locator"
                ],
                "authenticated_commit_state": binding[
                    "authenticated_commit_state"
                ],
                "classifier_outcome_locator": binding[
                    "classifier_outcome_locator"
                ],
                "credential_receipt_locator": binding[
                    "credential_receipt_locator"
                ],
                "destination_id": binding["destination_id"],
                "destination_locator": binding["destination_locator"],
                "destination_scheme": binding["destination_scheme"],
                "destination_sequence": binding["destination_sequence"],
                "ordered_destination_ids": binding[
                    "ordered_destination_ids"
                ],
                "producer_command_id": edges[locator],
                "publication_boundary": binding["publication_boundary"],
                "raw_command_result_locator": binding[
                    "raw_command_result_locator"
                ],
                "remote_version_or_etag_pointer": binding[
                    "remote_version_or_etag_pointer"
                ],
                "request_subject_sha256_pointer": binding[
                    "request_subject_sha256_pointer"
                ],
                "required_capability_ids": binding[
                    "required_capability_ids"
                ],
                "response_subject_sha256_pointer": binding[
                    "response_subject_sha256_pointer"
                ],
                "step_receipt_locator": binding["step_receipt_locator"],
            }
        elif locator == detail["artifact"]:
            module_id = "DECLARED_EVIDENCE_ENVELOPE_V1"
            binding = json_schema_bindings.get(locator)
            if binding is None:
                raise ValueError(
                    f"{task_id}: evidence envelope lacks exact JSON resolution"
                )
            parameters = {
                "canonicalization_policy": "RFC8785",
                "digest_rule": str(path["digest_rule"]),
                "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
                "locator": locator,
                "producer_command_id": edges[locator],
                **_json_resolution_parameters(binding),
            }
        elif locator in json_schema_bindings:
            module_id = "DECLARED_JSON_OUTPUT_V1"
            binding = json_schema_bindings[locator]
            schema_id = binding.get("schema_id")
            if not isinstance(schema_id, str) or schema_id == "tetra.task.output.v1":
                raise ValueError(f"{task_id}: JSON output lacks an exact schema")
            parameters = {
                "canonicalization_policy": "RFC8785",
                "digest_rule": str(path["digest_rule"]),
                "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
                "locator": locator,
                "producer_command_id": edges[locator],
                **_json_resolution_parameters(binding),
            }
        else:
            module_id = "DECLARED_BYTES_OUTPUT_V1"
            parameters = {
                "digest_rule": str(path["digest_rule"]),
                "locator": locator,
                "producer_command_id": edges[locator],
            }
        summary = f"Exact declared output {locator} is valid and producer-bound."
        claims.append(
            {
                "claim_id": claim_id,
                "claim_kind": "DECLARED_OUTPUT",
                "summary": summary,
                "provenance_text_sha256": hashlib.sha256(
                    summary.encode("utf-8")
                ).hexdigest(),
                "producer_command_ids": [edges[locator]],
                "input_locator_ids": inputs,
                "output_locator_ids": [locator],
                "validator_binding_ids": validators,
                "predicate_module_id": module_id,
                "predicate_parameters": parameters,
                "expected_verdict": "PASS",
                "invalidates_on": INVALIDATION_AXES,
            }
        )
    for text_row in text_claim_rows:
        claim_id = str(text_row["claim_id"])
        positive_ids.append(claim_id)
        summary = f"Frozen text-evidence claim {claim_id} is satisfied."
        claims.append(
            {
                "claim_id": claim_id,
                "claim_kind": "TEXT_EVIDENCE",
                "summary": summary,
                "provenance_text_sha256": hashlib.sha256(
                    summary.encode("utf-8")
                ).hexdigest(),
                "producer_command_ids": [],
                "input_locator_ids": [text_authority_path],
                "output_locator_ids": [],
                "validator_binding_ids": validators,
                "predicate_module_id": "TEXT_EVIDENCE_AUTHORITY_V1",
                "predicate_parameters": {
                    "authority_path": text_authority_path,
                    "authority_sha256": text_authority_sha256,
                    "claim_id": claim_id,
                    "claim_payload_sha256": hashlib.sha256(
                        _jcs(text_row)
                    ).hexdigest(),
                    "evidence_schema": str(text_row["evidence_schema"]),
                    "producer_task_id": str(text_row["producer_task_id"]),
                },
                "expected_verdict": "PASS",
                "invalidates_on": INVALIDATION_AXES,
            }
        )
    command_ids = sorted(
        {
            str(row["id"])
            for row in io_row["commands"]
            if row["class"] != "mutation_runner"
        },
        key=lambda item: item.encode("utf-8"),
    )
    authored_rules = [str(detail["forbidden"])]
    claims.append(
        {
            "claim_id": f"TASK.{task_id}.DONE",
            "claim_kind": "TASK_AGGREGATE",
            "summary": str(detail["done"]),
            "provenance_text_sha256": hashlib.sha256(
                str(detail["done"]).encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": sorted(
                set(edges.values()), key=lambda item: item.encode("utf-8")
            ),
            "input_locator_ids": inputs,
            "output_locator_ids": sorted(
                [str(value) for value in io_row["declared_output_locators"]],
                key=lambda item: item.encode("utf-8"),
            ),
            "validator_binding_ids": validators,
            "predicate_module_id": "TASK_AGGREGATE_V1",
            "predicate_parameters": {
                "forbidden_rule_ids": [
                    f"{task_id}.R{index:03d}"
                    for index in range(1, len(authored_rules) + 1)
                ],
                "required_claim_ids": sorted(
                    positive_ids, key=lambda item: item.encode("utf-8")
                ),
                "required_command_ids": command_ids,
            },
            "expected_verdict": "PASS",
            "invalidates_on": INVALIDATION_AXES,
        }
    )
    return claims


def _rule_texts(detail: dict[str, object]) -> list[str]:
    values = [str(detail["forbidden"])]
    for value in detail.get("negative_tests", []):
        text = str(value)
        if text not in values:
            values.append(text)
    return values


def _rules_and_domain_cases(
    task_id: str,
    graph_row: dict[str, object],
    io_row: dict[str, object],
    detail: dict[str, object],
    runner_binding_id: str,
    rollback_profile_id: str,
) -> tuple[list[dict[str, object]], list[dict[str, object]]]:
    detector_ids = sorted(
        {
            str(row["id"])
            for row in io_row["commands"]
            if row["class"] in {"tdd", "integration", "domain_validator"}
        },
        key=lambda item: item.encode("utf-8"),
    )
    output_ids = sorted(
        [str(value) for value in io_row["declared_output_locators"]],
        key=lambda item: item.encode("utf-8"),
    )
    graph_digest = hashlib.sha256(_jcs(graph_row)).hexdigest()
    rules = []
    cases = []
    for index, summary in enumerate(_rule_texts(detail), 1):
        rule_id = f"{task_id}.R{index:03d}"
        case_id = f"{task_id}.D{index:03d}"
        pointer = f"/forbidden_rule_observations/{rule_id}"
        rules.append(
            {
                "rule_id": rule_id,
                "rule_kind": "OBSERVATION_ABSENCE",
                "summary": summary,
                "provenance_text_sha256": hashlib.sha256(
                    summary.encode("utf-8")
                ).hexdigest(),
                "boundary_id": f"TASK_BOUNDARY:{task_id}",
                "predicate_module_id": "FORBIDDEN_OBSERVATION_ABSENT_V1",
                "predicate_parameters": {
                    "detector_command_ids": detector_ids,
                    "observation_pointer": pointer,
                    "rule_id": rule_id,
                },
                "required_case_ids": [case_id],
            }
        )
        cases.append(
            {
                "case_id": case_id,
                "case_kind": "STATIC_POLICY_OBSERVATION_INJECTION",
                "rule_ids": [rule_id],
                "fixture_binding": {
                    "kind": "STATIC_GRAPH_FIXTURE",
                    "graph_authority_id": "v1-roadmap-task-graph.v1.json",
                    "json_pointer": pointer,
                    "baseline_sha256": graph_digest,
                    "fault_point_id": "BEFORE_DOMAIN_VALIDATOR",
                },
                "mutation_operator_id": "SCHEMA_FIELD_SUBSTITUTE",
                "mutation_parameters": copy.deepcopy(
                    MUTATION_PARAMETER_VALUES["SCHEMA_FIELD_SUBSTITUTE"]
                ),
                "runner_binding_id": runner_binding_id,
                "expected_exit_class": "DOMAIN_VALIDATION_REJECTED",
                "expected_exit_code": EXIT_CODES["DOMAIN_VALIDATION_REJECTED"],
                "expected_diagnostic_code": "TASK_DOMAIN_RULE_REJECTED",
                "expected_verdict": "REJECTED_FAIL_CLOSED",
                "state_before_predicate_id": "PRIVATE_STAGE_STATE_V1",
                "state_after_predicate_id": "CANONICAL_STATE_UNCHANGED_V1",
                "rollback_profile_id": rollback_profile_id,
                "evidence_output_locator_ids": output_ids,
                "invalidated_consumer_ids": sorted(
                    [
                        task_id,
                        "ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS",
                    ],
                    key=lambda item: item.encode("utf-8"),
                ),
            }
        )
    return rules, cases


def _family(
    task_id: str,
    family_id: str,
    family_kind: str,
    selector_kind: str,
    selectors: list[str],
    bindings: list[dict[str, object]],
) -> dict[str, object]:
    selectors = sorted(set(selectors), key=lambda item: item.encode("utf-8"))
    count = len(selectors) * len(bindings)
    return {
        "family_id": family_id,
        "family_kind": family_kind,
        "selector_kind": selector_kind,
        "selector_ids": selectors,
        "operator_bindings": bindings,
        "combination_rule": "CARTESIAN_SELECTOR_X_OPERATOR_IN_DECLARED_ORDER",
        "case_id_rule": (
            f"{task_id}.<family-id>.<index6>.<full-selector-sha256>"
        ),
        "expected_expanded_case_count": count,
    }


def _families(
    task_id: str,
    graph_row: dict[str, object],
    io_row: dict[str, object],
    rules: list[dict[str, object]],
    rollback_profile_id: str,
) -> list[dict[str, object]]:
    before = "BEFORE_DOMAIN_VALIDATOR"
    command_by_class = {
        str(row["class"]): str(row["id"]) for row in io_row["commands"]
    }
    if task_id.startswith("WK-EXE-"):
        role_bindings = [
            "producer=" + command_by_class["capture_producer"],
            "proof-engine-a=" + command_by_class["proof_engine_a"],
            "proof-engine-b=" + command_by_class["proof_engine_b"],
            "seal-verifier=" + command_by_class["seal_verifier"],
        ]
    else:
        role_bindings = [
            "producer=" + command_by_class["producer"],
            "domain-validator=" + command_by_class["domain_validator"],
            "proof-engine-a=WK-EXE-03.proof_engine_a.0",
            "proof-engine-b=WK-EXE-03.proof_engine_b.0",
            "seal-verifier=" + command_by_class["seal_verifier"],
        ]
    role_pairs = [
        left + "|" + right
        for left, right in itertools.combinations(role_bindings, 2)
    ]
    if not task_id.startswith("WK-EXE-"):
        role_pairs.append("producer-verdict|domain-validator-input")
    families = [
        _family(
            task_id,
            "U01-PREDECESSOR",
            "U01-PREDECESSOR",
            "PREDECESSOR_ID",
            [str(value) for value in graph_row["unified_hard_predecessors"]],
            [
                _operator_binding(
                    operator,
                    "PRECONDITION_REJECTED",
                    "TASK_PREDECESSOR_INVALID",
                    before,
                    rollback_profile_id,
                )
                for operator in (
                    "OMIT",
                    "STALE_GENERATION",
                    "DIGEST_SUBSTITUTE",
                    "SCHEMA_FIELD_SUBSTITUTE",
                )
            ],
        ),
        _family(
            task_id,
            "U02-INPUT",
            "U02-INPUT",
            "INPUT_LOCATOR",
            _input_locators(io_row),
            [
                _operator_binding(
                    operator,
                    "PRECONDITION_REJECTED",
                    "TASK_INPUT_DIGEST_MISMATCH",
                    before,
                    rollback_profile_id,
                )
                for operator in ("OMIT", "BIT_FLIP", "DIGEST_SUBSTITUTE")
            ],
        ),
        _family(
            task_id,
            "U03-COMMAND",
            "U03-COMMAND",
            "COMMAND_ID",
            [
                str(row["id"])
                for row in io_row["commands"]
                if row["class"] != "mutation_runner"
            ],
            [
                _operator_binding(
                    "SCHEMA_FIELD_SUBSTITUTE",
                    "PRODUCER_FAILED",
                    "TASK_COMMAND_FAILED",
                    before,
                    rollback_profile_id,
                ),
                _operator_binding(
                    "TIMEOUT",
                    "DEADLINE_EXPIRED",
                    "TASK_COMMAND_DEADLINE",
                    before,
                    rollback_profile_id,
                ),
                _operator_binding(
                    "SIGNAL",
                    "PRODUCER_FAILED",
                    "TASK_COMMAND_FAILED",
                    before,
                    rollback_profile_id,
                ),
                _operator_binding(
                    "DIGEST_SUBSTITUTE",
                    "SEAL_REJECTED",
                    "RAW_COMMAND_RESULT_DIGEST_MISMATCH",
                    before,
                    rollback_profile_id,
                ),
            ],
        ),
        _family(
            task_id,
            "U04-OUTPUT",
            "U04-OUTPUT",
            "OUTPUT_LOCATOR",
            [str(value) for value in io_row["declared_output_locators"]],
            [
                _operator_binding(
                    "OMIT",
                    "DOMAIN_VALIDATION_REJECTED",
                    "TASK_DECLARED_OUTPUT_MISSING",
                    before,
                    rollback_profile_id,
                ),
                _operator_binding(
                    "BIT_FLIP",
                    "DOMAIN_VALIDATION_REJECTED",
                    "TASK_OUTPUT_SCHEMA_INVALID",
                    before,
                    rollback_profile_id,
                ),
                _operator_binding(
                    "SCHEMA_FIELD_SUBSTITUTE",
                    "DOMAIN_VALIDATION_REJECTED",
                    "TASK_OUTPUT_SCHEMA_INVALID",
                    before,
                    rollback_profile_id,
                ),
            ],
        ),
        _family(
            task_id,
            "U04-OUTPUT-EXTRA",
            "U04-OUTPUT",
            "SYNTHETIC_OUTPUT",
            ["__undeclared_output__"],
            [
                _operator_binding(
                    "EXTRA_OUTPUT",
                    "DOMAIN_VALIDATION_REJECTED",
                    "TASK_UNDECLARED_OUTPUT",
                    before,
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U05-ROLE-INDEPENDENCE",
            "U05-ROLE-INDEPENDENCE",
            "ROLE_PAIR",
            role_pairs,
            [
                _operator_binding(
                    "ROLE_ALIAS",
                    "SEAL_REJECTED",
                    "TASK_PROOF_ROLE_ALIAS",
                    before,
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U06-SEMANTIC-INVALIDATION",
            "U06-SEMANTIC-INVALIDATION",
            "INVALIDATION_AXIS",
            [
                *[
                    "SEMANTIC:" + field
                    for field in (
                        "schema",
                        "task_id",
                        "canonical_unified_graph_row",
                        "task_io_base_row",
                        "authored_task_detail",
                        "resolved_environment_bindings",
                        "resolved_resource_profile",
                        "resolved_network_destination_set",
                        "resolved_execution_rollback_profile",
                        "external_capability_rows",
                        "output_content_registry_sha256",
                        "resolved_output_content_rows",
                        "decision_bindings",
                        "proof_profile_sha256",
                        "done_claims",
                        "forbidden_rules",
                        "universal_case_families",
                        "domain_failure_cases",
                        "rollback_profile_bindings",
                    )
                ],
                *["INVALIDATION:" + axis for axis in INVALIDATION_AXES],
            ],
            [
                _operator_binding(
                    "DIGEST_SUBSTITUTE",
                    "INTEGRATION_REJECTED",
                    "TASK_INVALIDATION_AXIS_DRIFT",
                    before,
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U07-FORBIDDEN-STATIC-POLICY",
            "U07-FORBIDDEN-STATIC-POLICY",
            "FORBIDDEN_RULE_ID",
            [str(row["rule_id"]) for row in rules],
            [
                _operator_binding(
                    "SCHEMA_FIELD_SUBSTITUTE",
                    "DOMAIN_VALIDATION_REJECTED",
                    "TASK_STATIC_POLICY_REJECTED",
                    "BEFORE_DOMAIN_VALIDATOR",
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U08-BEFORE-LOCAL-COMMIT",
            "U08-COMMIT-ROLLBACK-FAULT",
            "COMMIT_FAULT_POINT",
            [
                f"BEFORE_LOCAL_COMMIT:{row['id']}"
                for row in io_row["commands"]
                if row["class"] != "mutation_runner"
            ],
            [
                _operator_binding(
                    "FAULT_POINT_ABORT",
                    "PRODUCER_FAILED",
                    "TASK_COMMAND_FAILED",
                    "SELECTOR_VALUE",
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U08-AFTER-LOCAL-COMMIT",
            "U08-COMMIT-ROLLBACK-FAULT",
            "COMMIT_FAULT_POINT",
            [
                f"AFTER_LOCAL_COMMIT:{row['id']}"
                for row in io_row["commands"]
                if row["class"] != "mutation_runner"
            ],
            [
                _operator_binding(
                    "FAULT_POINT_ABORT",
                    "PRODUCER_FAILED",
                    "TASK_COMMAND_FAILED",
                    "SELECTOR_VALUE",
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U08-ROLLBACK-POSTCONDITION",
            "U08-COMMIT-ROLLBACK-FAULT",
            "ROLLBACK_PROFILE_ID",
            [rollback_profile_id],
            [
                _operator_binding(
                    "ROLLBACK_POSTCONDITION_CORRUPT",
                    "RECOVERY_FAILED_FATAL",
                    "TASK_ROLLBACK_POSTCONDITION_FAILED",
                    "ROLLBACK_POSTCONDITION",
                    rollback_profile_id,
                )
            ],
        ),
        _family(
            task_id,
            "U09-EXTERNAL-CAPABILITY",
            "U09-EXTERNAL-CAPABILITY",
            "CAPABILITY_ID",
            _external_capability_ids(graph_row, io_row),
            [
                _operator_binding(
                    operator,
                    "PRECONDITION_REJECTED",
                    "TASK_CAPABILITY_INVALID",
                    before,
                    rollback_profile_id,
                )
                for operator in (
                    "OMIT",
                    "EXPIRE",
                    "DESTINATION_SUBSTITUTE",
                    "REVOKE",
                    "DIGEST_SUBSTITUTE",
                    "REPLAY",
                )
            ],
        ),
    ]
    if task_id in {"V1-135B", "V1-144B"}:
        families.extend(
            [
                _family(
                    task_id,
                    "U08-EXTERNAL-PREFLIGHT",
                    "U08-COMMIT-ROLLBACK-FAULT",
                    "EXTERNAL_PREFLIGHT_FAULT_POINT",
                    [
                        "BEFORE_A7_VALIDATION",
                        "BEFORE_AUTHENTICATED_EXTERNAL_COMMIT",
                        "BEFORE_CREDENTIAL_ACCESS",
                        "BEFORE_FIRST_REMOTE_WRITE",
                    ],
                    [
                        _operator_binding(
                            "FAULT_POINT_ABORT",
                            "PRODUCER_FAILED",
                            "TASK_COMMAND_FAILED",
                            "SELECTOR_VALUE",
                            "EXTERNAL_PREFLIGHT_NO_WRITE",
                        )
                    ],
                ),
                _family(
                    task_id,
                    "U08-POST-EXTERNAL-COMMIT",
                    "U08-COMMIT-ROLLBACK-FAULT",
                    "EXTERNAL_COMMIT_FAULT_POINT",
                    ["AFTER_AUTHENTICATED_EXTERNAL_COMMIT"],
                    [
                        _operator_binding(
                            "FAULT_POINT_ABORT",
                            "PRODUCER_FAILED",
                            "TASK_COMMAND_FAILED",
                            "SELECTOR_VALUE",
                            "EXTERNAL_POST_COMMIT_NO_ROLLBACK",
                        )
                    ],
                ),
            ]
        )
    return families


def _expand_cases(
    task_id: str,
    runner_binding_id: str,
    families: list[dict[str, object]],
    domain_cases: list[dict[str, object]],
    output_ids: list[str],
) -> list[dict[str, object]]:
    cases: list[dict[str, object]] = []
    for family in families:
        index = 0
        for selector in family["selector_ids"]:
            selector = str(selector)
            selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
            for binding in family["operator_bindings"]:
                index += 1
                fault_point_id = str(binding["fault_point_id"])
                if fault_point_id == "SELECTOR_VALUE":
                    fault_point_id = selector
                cases.append(
                    {
                        "case_id": (
                            f"{task_id}.{family['family_id']}.{index:06d}."
                            f"{selector_sha}"
                        ),
                        "task_id": task_id,
                        "source_kind": "UNIVERSAL_FAMILY",
                        "source_id": family["family_id"],
                        "selector_kind": family["selector_kind"],
                        "selector_id": selector,
                        "selector_sha256": selector_sha,
                        "mutation_operator_id": binding["mutation_operator_id"],
                        "mutation_parameters": copy.deepcopy(
                            binding["mutation_parameters"]
                        ),
                        "runner_binding_id": runner_binding_id,
                        "fault_point_id": fault_point_id,
                        "expected_exit_class": binding["expected_exit_class"],
                        "expected_exit_code": binding["expected_exit_code"],
                        "expected_diagnostic_code": binding[
                            "expected_diagnostic_code"
                        ],
                        "expected_verdict": binding["expected_verdict"],
                        "rollback_profile_id": binding["rollback_profile_id"],
                        "state_before_predicate_id": "PRIVATE_STAGE_STATE_V1",
                        "state_after_predicate_id": (
                            "ROLLBACK_POSTCONDITION_V1"
                            if binding["mutation_operator_id"]
                            == "ROLLBACK_POSTCONDITION_CORRUPT"
                            else "CANONICAL_STATE_UNCHANGED_V1"
                        ),
                        "evidence_output_locator_ids": output_ids,
                        "invalidated_consumer_ids": sorted(
                            [
                                task_id,
                                "ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS",
                            ],
                            key=lambda item: item.encode("utf-8"),
                        ),
                    }
                )
        if index != family["expected_expanded_case_count"]:
            raise ValueError(f"{task_id}: family expansion count drift")
    for row in domain_cases:
        selector = str(row["case_id"])
        cases.append(
            {
                "case_id": row["case_id"],
                "task_id": task_id,
                "source_kind": "DOMAIN_FAILURE_CASE",
                "source_id": row["case_id"],
                "selector_kind": "FORBIDDEN_RULE_CASE",
                "selector_id": selector,
                "selector_sha256": hashlib.sha256(
                    selector.encode("utf-8")
                ).hexdigest(),
                "mutation_operator_id": row["mutation_operator_id"],
                "mutation_parameters": copy.deepcopy(row["mutation_parameters"]),
                "runner_binding_id": row["runner_binding_id"],
                "fault_point_id": row["fixture_binding"]["fault_point_id"],
                "expected_exit_class": row["expected_exit_class"],
                "expected_exit_code": row["expected_exit_code"],
                "expected_diagnostic_code": row["expected_diagnostic_code"],
                "expected_verdict": row["expected_verdict"],
                "rollback_profile_id": row["rollback_profile_id"],
                "state_before_predicate_id": row["state_before_predicate_id"],
                "state_after_predicate_id": row["state_after_predicate_id"],
                "evidence_output_locator_ids": row["evidence_output_locator_ids"],
                "invalidated_consumer_ids": row["invalidated_consumer_ids"],
            }
        )
    cases.sort(key=lambda row: str(row["case_id"]).encode("utf-8"))
    if len({str(row["case_id"]) for row in cases}) != len(cases):
        raise ValueError(f"{task_id}: expanded proof case IDs are not unique")
    return cases


def _resolved_environment_bindings(
    io_model: dict[str, object],
    io_row: dict[str, object],
) -> list[dict[str, object]]:
    names = sorted(
        {
            str(name)
            for command in io_row["commands"]
            for name in command["environment_refs"]
        },
        key=lambda item: item.encode("utf-8"),
    )
    return [
        {"name": name, "binding": io_model["environment_bindings"][name]}
        for name in names
    ]


def build_proof_authorities(
    *,
    graph_model: dict[str, object],
    task_io_base: dict[str, object],
    external_capabilities: dict[str, object],
    decision_bindings_by_task: dict[str, list[dict[str, object]]],
    task_details: dict[str, dict[str, object]],
    bootstrap_details: dict[str, dict[str, object]],
    text_evidence_claim_rows: list[dict[str, object]],
    text_authority_path: str,
    text_authority_sha256: str,
    json_schema_bindings_by_task: dict[
        str, dict[str, dict[str, object]]
    ],
    external_output_bindings_by_task: dict[
        str, dict[str, dict[str, object]]
    ],
    output_content_registry_sha256: str,
    output_content_rows_by_task: dict[str, list[dict[str, object]]],
) -> dict[str, object]:
    profile = build_profile()
    profile_digest = str(profile["proof_profile_sha256"])
    graph_rows = {
        str(row["id"]): row
        for row in [*graph_model["bootstrap_tasks"], *graph_model["tasks"]]
    }
    io_rows = {
        str(row["task_id"]): row
        for row in [*task_io_base["bootstrap_tasks"], *task_io_base["tasks"]]
    }
    capability_rows = {
        str(row["capability_id"]): row
        for row in external_capabilities["capabilities"]
    }
    ordered_ids = [
        *[str(row["id"]) for row in graph_model["bootstrap_tasks"]],
        *[str(row["id"]) for row in graph_model["tasks"]],
    ]
    if (
        text_authority_path
        != "docs/contracts/surface/text-evidence-claims.v1.json"
        or len(text_authority_sha256) != 64
        or any(character not in "0123456789abcdef"
               for character in text_authority_sha256)
    ):
        raise ValueError("text-evidence authority path/digest is not exact")
    task_ids = set(ordered_ids)
    if (
        not set(json_schema_bindings_by_task) <= task_ids
        or not set(external_output_bindings_by_task) <= task_ids
        or set(output_content_rows_by_task) != task_ids
    ):
        raise ValueError("output proof binding names an unknown task")
    if (
        len(output_content_registry_sha256) != 64
        or any(
            character not in "0123456789abcdef"
            for character in output_content_registry_sha256
        )
    ):
        raise ValueError("output-content registry digest is not exact")
    for task_id in ordered_ids:
        io_row = io_rows[task_id]
        outputs = set(str(value) for value in io_row["declared_output_locators"])
        paths = {str(row["locator"]): row for row in io_row["paths"]}
        json_bindings = json_schema_bindings_by_task.get(task_id, {})
        external_bindings = external_output_bindings_by_task.get(task_id, {})
        if not isinstance(json_bindings, dict) or not isinstance(
            external_bindings, dict
        ):
            raise ValueError(f"{task_id}: output proof binding is not an object")
        if (
            not set(json_bindings) <= outputs
            or not set(external_bindings) <= outputs
            or set(json_bindings) & set(external_bindings)
        ):
            raise ValueError(f"{task_id}: output proof binding closure mismatch")
        for locator, binding in json_bindings.items():
            if (
                paths[locator]["kind"] != "file"
                or not isinstance(binding, dict)
                or not isinstance(binding.get("schema_id"), str)
                or not binding.get("schema_id")
                or binding.get("schema_id") == "tetra.task.output.v1"
            ):
                raise ValueError(f"{task_id}: invalid exact JSON schema binding")
            _json_resolution_parameters(binding)
        external_outputs = {
            locator for locator in outputs if paths[locator]["kind"] == "external"
        }
        if set(external_bindings) != external_outputs:
            raise ValueError(f"{task_id}: external output binding is incomplete")
        content_rows = output_content_rows_by_task[task_id]
        if (
            not isinstance(content_rows, list)
            or [str(row.get("locator")) for row in content_rows]
            != sorted(outputs, key=lambda item: item.encode("utf-8"))
        ):
            raise ValueError(f"{task_id}: output-content rows are incomplete")
    text_rows_by_task: dict[str, list[dict[str, object]]] = {}
    prior_claim_id: bytes | None = None
    if len(text_evidence_claim_rows) != 24:
        raise ValueError("text-evidence registry must contain exactly 24 rows")
    for index, row in enumerate(text_evidence_claim_rows, 1):
        if set(row) != {
            "acceptance_summary", "claim_id", "evidence_schema",
            "producer_task_id",
        }:
            raise ValueError("text-evidence claim row field set is not closed")
        claim_id = str(row["claim_id"])
        if claim_id != f"TE-V1-{index:03d}":
            raise ValueError("text-evidence claim identity/order is not exact")
        encoded_claim_id = claim_id.encode("utf-8")
        if prior_claim_id is not None and encoded_claim_id <= prior_claim_id:
            raise ValueError("text-evidence claims are not UTF-8 ordered")
        prior_claim_id = encoded_claim_id
        task_id = str(row["producer_task_id"])
        if (
            task_id not in ordered_ids
            or row["evidence_schema"] != "tetra.surface.text-evidence.v1"
            or not str(row["acceptance_summary"])
        ):
            raise ValueError(f"invalid text-evidence claim row {claim_id}")
        text_rows_by_task.setdefault(task_id, []).append(copy.deepcopy(row))
    contracts = []
    case_rows = []
    refs: dict[str, dict[str, object]] = {}
    for task_id in ordered_ids:
        graph_row = graph_rows[task_id]
        io_row = io_rows[task_id]
        detail = (
            bootstrap_details[task_id]
            if task_id.startswith("WK-EXE-")
            else task_details[task_id]
        )
        runner = _runner_binding(task_id, io_row["commands"])
        proof_command_ids = sorted(
            [
                str(row["id"])
                for row in io_row["commands"]
                if row["class"] != "mutation_runner"
            ],
            key=lambda item: item.encode("utf-8"),
        )
        rollback_bindings, default_rollback = _rollback_bindings(
            task_id,
            str(graph_row["phase"]),
            proof_command_ids,
        )
        claims = _claims(
            task_id,
            io_row,
            detail,
            text_rows_by_task.get(task_id, []),
            text_authority_path,
            text_authority_sha256,
            json_schema_bindings_by_task.get(task_id, {}),
            external_output_bindings_by_task.get(task_id, {}),
        )
        rules, domain_cases = _rules_and_domain_cases(
            task_id,
            graph_row,
            io_row,
            detail,
            str(runner["runner_binding_id"]),
            default_rollback,
        )
        # TASK_AGGREGATE is created before authored negative-test rows are expanded.
        claims[-1]["predicate_parameters"]["forbidden_rule_ids"] = [
            str(row["rule_id"]) for row in rules
        ]
        families = _families(
            task_id,
            graph_row,
            io_row,
            rules,
            default_rollback,
        )
        external_rows = [
            capability_rows[capability_id]
            for capability_id in _external_capability_ids(graph_row, io_row)
        ]
        task_io_semantic = copy.deepcopy(io_row)
        for field in (
            "proof_contract_ref",
            "negative_tests",
            "evidence_requirements",
            "runtime_failure_rollback",
        ):
            task_io_semantic.pop(field, None)
        resource_id = str(io_row["resource_profile"])
        network_id = str(io_row["network_destination_set"])
        rollback_id = str(io_row["rollback_profile"])
        semantic = {
            "schema": "tetra.v1.roadmap.task-semantic-preimage.v1",
            "task_id": task_id,
            "canonical_unified_graph_row": graph_row,
            "task_io_base_row": task_io_semantic,
            "authored_task_detail": graph_row["authored_task_detail"],
            "resolved_environment_bindings": _resolved_environment_bindings(
                task_io_base, io_row
            ),
            "resolved_resource_profile": {
                "profile_id": resource_id,
                "profile": task_io_base["resource_profiles"][resource_id],
            },
            "resolved_network_destination_set": {
                "set_id": network_id,
                "destinations": task_io_base["network_destination_sets"][network_id],
            },
            "resolved_execution_rollback_profile": {
                "profile_id": rollback_id,
                "profile": task_io_base["rollback_profiles"][rollback_id],
            },
            "external_capability_rows": external_rows,
            "output_content_registry_sha256": output_content_registry_sha256,
            "resolved_output_content_rows": copy.deepcopy(
                output_content_rows_by_task[task_id]
            ),
            "decision_bindings": decision_bindings_by_task[task_id],
            "proof_profile_sha256": profile_digest,
            "done_claims": claims,
            "forbidden_rules": rules,
            "universal_case_families": families,
            "domain_failure_cases": domain_cases,
            "rollback_profile_bindings": rollback_bindings,
        }
        semantic_sha = _task_digest(
            b"tetra.v1.roadmap.task-semantic.v1\0",
            task_id,
            semantic,
        )
        output_ids = sorted(
            [str(value) for value in io_row["declared_output_locators"]],
            key=lambda item: item.encode("utf-8"),
        )
        cases = _expand_cases(
            task_id,
            str(runner["runner_binding_id"]),
            families,
            domain_cases,
            output_ids,
        )
        case_row = {
            "task_id": task_id,
            "task_semantic_sha256": semantic_sha,
            "expanded_case_count": len(cases),
            "expanded_case_manifest_sha256": "",
            "cases": cases,
        }
        case_digest_value = {
            "task_id": task_id,
            "task_semantic_sha256": semantic_sha,
            "cases": cases,
        }
        case_sha = _task_digest(
            b"tetra.v1.roadmap.task-proof-case-manifest.v1\0",
            task_id,
            case_digest_value,
        )
        case_row["expanded_case_manifest_sha256"] = case_sha
        contract = {
            "schema": "tetra.v1.roadmap.task-proof-contract.v1",
            "task_id": task_id,
            "task_semantic_sha256": semantic_sha,
            "proof_profile_sha256": profile_digest,
            "runner_binding": runner,
            "done_claims": claims,
            "forbidden_rules": rules,
            "universal_case_families": families,
            "domain_failure_cases": domain_cases,
            "rollback_profile_bindings": rollback_bindings,
            "expanded_case_count": len(cases),
            "expanded_case_manifest_sha256": case_sha,
        }
        contract_sha = _task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            task_id,
            contract,
        )
        contract["proof_contract_sha256"] = contract_sha
        reference = {
            "task_id": task_id,
            "task_semantic_sha256": semantic_sha,
            "proof_contract_sha256": contract_sha,
            "expanded_case_count": len(cases),
            "expanded_case_manifest_sha256": case_sha,
        }
        contracts.append(contract)
        case_rows.append(case_row)
        refs[task_id] = reference
    total_cases = sum(int(row["expanded_case_count"]) for row in case_rows)
    if total_cases > PROFILE_LIMITS["maximum_total_expanded_cases"]:
        raise ValueError("unified expanded proof case count exceeds frozen bound")
    registry = {
        "schema": "tetra.v1.roadmap.proof-registry.v2",
        "product_task_count": len(graph_model["tasks"]),
        "bootstrap_task_count": len(graph_model["bootstrap_tasks"]),
        "unified_task_count": len(ordered_ids),
        "proof_profile": profile,
        "proof_contracts": contracts,
    }
    case_manifest = {
        "schema": "tetra.v1.roadmap.proof-case-manifest.v2",
        "product_task_count": len(graph_model["tasks"]),
        "bootstrap_task_count": len(graph_model["bootstrap_tasks"]),
        "unified_task_count": len(ordered_ids),
        "expanded_case_count": total_cases,
        "task_case_manifests": case_rows,
    }
    return {
        "proof_registry": registry,
        "proof_case_manifest": case_manifest,
        "proof_references": refs,
        "contracts_by_task": {
            str(row["task_id"]): row for row in contracts
        },
    }
