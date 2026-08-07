#!/usr/bin/env python3
"""Render the final P339 schema family selected by Native Toolchain V15."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
from typing import Any


ROOT = Path(__file__).resolve().parents[3]
OUT = Path("docs/contracts/release")
SCHEMA_BASE = "https://tetra-lang.org/schemas/release/"
NAMES = (
    "descriptor-identity.v2.schema.json",
    "publication-root-capability.v2.schema.json",
    "a8-product-publication-lock.v2.schema.json",
    "a8-product-claim-target.v1.schema.json",
    "acceptance-receipt.v2.schema.json",
    "a8-product-publication-claim.v2.schema.json",
    "a8-product-attempt-index-row.v2.schema.json",
    "a8-product-archive-binding.v1.schema.json",
    "a8-product-attempt-terminal-summary.v1.schema.json",
    "a8-product-journal-entry.v2.schema.json",
    "a8-product-transaction-outcome.v2.schema.json",
    "a8-product-publication-step.v2.schema.json",
    "a8-product-publication-transaction.v2.schema.json",
    "environment-row.v2.schema.json",
    "native-command-source-row.v2.schema.json",
    "native-command-source-registry.v2.schema.json",
    "command-io-row.v2.schema.json",
)
HEX = {"type": "string", "pattern": "^[0-9a-f]{64}$"}
U32 = {"type": "integer", "minimum": 0, "maximum": 4294967295}
U53 = {"type": "integer", "minimum": 0, "maximum": 9007199254740991}
POS_U53 = {"type": "integer", "minimum": 1, "maximum": 9007199254740991}
RELATIVE = {
    "type": "string",
    "pattern": "^(?!/)(?!.*(?:^|/)\\.\\.?(?:/|$))(?!.*\\x00).{1,4096}$",
}


def canonical(value: object) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode()


def ref(name: str) -> dict[str, str]:
    return {"$ref": name}


def nullable(value: dict[str, Any]) -> dict[str, Any]:
    return {"oneOf": [{"type": "null"}, value]}


def closed(properties: dict[str, Any], *, required: tuple[str, ...] | None = None) -> dict[str, Any]:
    return {
        "type": "object",
        "additionalProperties": False,
        "required": list(required or properties),
        "properties": properties,
    }


def schema(name: str, title: str, properties: dict[str, Any], *,
           defs: dict[str, Any] | None = None,
           all_of: list[dict[str, Any]] | None = None,
           domain: str | None = None,
           id_key: str | None = None) -> dict[str, Any]:
    value: dict[str, Any] = {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": SCHEMA_BASE + name,
        "title": title,
        **closed(properties),
    }
    if domain is not None and id_key is not None:
        value["$comment"] = (
            f"Identity domain {domain}; outer ID key {id_key}; "
            "RFC 8785 and Native Toolchain V15/P339 preimages are normative."
        )
    if defs:
        value["$defs"] = defs
    if all_of:
        value["allOf"] = all_of
    return value


def descriptor_identity() -> dict[str, Any]:
    return schema(NAMES[0], "DescriptorIdentityV2", {
        "descriptor_role": {
            "type": "string", "pattern": "^[A-Z][A-Z0-9_]{0,95}$"
        },
        "mount_id": U53,
        "device_major": U53,
        "device_minor": U53,
        "inode": U53,
        "file_type": {"enum": ["DIRECTORY", "REGULAR_FILE"]},
        "mode": {"type": "integer", "minimum": 0, "maximum": 4095},
        "uid": U53,
        "gid": U53,
        "nlink": U53,
        "identity_id": HEX,
    }, domain="tetra.release.descriptor-identity.v2", id_key="identity_id")


def publication_root_capability() -> dict[str, Any]:
    return schema(NAMES[1], "PublicationRootCapabilityV2", {
        "descriptor_identity": ref(NAMES[0]),
        "fd_number": {"enum": [10, 15]},
        "access": {"const": "READ_WRITE"},
        "resolution_policy": {
            "const": "RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_XDEV"
        },
        "capability_id": HEX,
    }, domain="tetra.release.publication-root-capability.v2", id_key="capability_id")


def publication_lock() -> dict[str, Any]:
    return schema(NAMES[2], "LockIdentityV2", {
        "schema": {"const": SCHEMA_BASE + NAMES[2]},
        "publication_root_capability_id": HEX,
        "root_mount_id": U53,
        "root_device": U53,
        "root_inode": U53,
        "lock_name": {"const": "publication.lock.v1"},
        "lock_device": U53,
        "lock_inode": U53,
        "lock_link_count": {"const": 1},
        "parent_device": U53,
        "parent_inode": U53,
        "range_start": {"const": 0},
        "range_length": {"const": 0},
        "owner_uid": U53,
        "mode": {"const": 384},
        "permanent_no_replace": {"const": True},
        "lock_id": HEX,
    }, domain="tetra.release.a8-product-publication-lock.v2", id_key="lock_id")


def claim_target() -> dict[str, Any]:
    return schema(NAMES[3], "ClaimTargetV1", {
        "schema": {"const": SCHEMA_BASE + NAMES[3]},
        "capsule_id": HEX,
        "binding_id": HEX,
        "generation": POS_U53,
        "claim_directory": RELATIVE,
        "binding_path": RELATIVE,
        "acceptance_receipt_path": RELATIVE,
    })


def acceptance_receipt() -> dict[str, Any]:
    return schema(NAMES[4], "A8ProductAcceptanceReceiptV2", {
        "schema": {"const": SCHEMA_BASE + NAMES[4]},
        "gate_kind": {"const": "A8-PRODUCT"},
        "candidate": ref("object-binding.v1.schema.json"),
        "architecture_review_set": ref("a8-product-review-set.v1.schema.json"),
        "production_review_set": ref("a8-product-review-set.v1.schema.json"),
        "author_disjointness": ref("author-disjointness.v1.schema.json"),
        "publisher": {"type": "string", "pattern": "^/root/[a-z0-9_-]{1,64}$"},
        "publisher_sha256": HEX,
        "command_row_id": HEX,
        "source_digest_set": ref("source-digest-set.v1.schema.json"),
        "publication_generation": ref(
            "a8-product-publication-generation.v1.schema.json"
        ),
        "claim": ref(NAMES[3]),
        "pointer": ref("a8-product-pointer-target.v1.schema.json"),
        "limits": ref("limit-profile.v1.schema.json"),
        "nonclaims": ref("nonclaim-set.v1.schema.json"),
        "receipt_id": HEX,
    }, domain="tetra.release.acceptance-receipt.v2", id_key="receipt_id")


def publication_claim() -> dict[str, Any]:
    return schema(NAMES[5], "A8ProductPublicationClaimV2", {
        "schema": {"const": SCHEMA_BASE + NAMES[5]},
        "decision_id": {"type": "string", "pattern": "^[A-Za-z0-9_-]{1,96}$"},
        "capsule_id": HEX,
        "binding_id": HEX,
        "binding_sha256": HEX,
        "acceptance_receipt_id": HEX,
        "acceptance_receipt_sha256": HEX,
        "generation": POS_U53,
        "generation_record": ref(
            "a8-product-publication-generation.v1.schema.json"
        ),
        "claim_target": ref(NAMES[3]),
        "pointer_target": ref("a8-product-pointer-target.v1.schema.json"),
        "publisher": {"type": "string", "pattern": "^/root/[a-z0-9_-]{1,64}$"},
        "publisher_sha256": HEX,
        "source_digest_set": ref("source-digest-set.v1.schema.json"),
        "limits": ref("limit-profile.v1.schema.json"),
        "nonclaims": ref("nonclaim-set.v1.schema.json"),
        "claim_id": HEX,
    }, domain="tetra.release.a8-product-publication-claim.v2", id_key="claim_id")


def attempt_index() -> dict[str, Any]:
    return schema(NAMES[6], "AttemptIndexRowV2", {
        "schema": {"const": SCHEMA_BASE + NAMES[6]},
        "attempt_ordinal": POS_U53,
        "attempt_id": HEX,
        "publication_root_capability_id": HEX,
        "staging_root_capability_id": HEX,
        "capsule_id": HEX,
        "binding_id": HEX,
        "publisher_identity_id": HEX,
        "staging_relative": {
            "type": "string",
            "pattern": "^\\.tetra-a8/attempts/[0-9a-f]{64}$",
        },
        "journal_relative": {
            "type": "string",
            "pattern": "^\\.tetra-a8/attempts/[0-9a-f]{64}/journal$",
        },
        "initial_state": {"const": "ATTEMPT_INDEXED"},
        "row_id": HEX,
    }, domain="tetra.release.a8-product-attempt-index-row.v2", id_key="row_id")


def archive_binding() -> dict[str, Any]:
    return schema(NAMES[7], "ArchiveBindingV1", {
        "schema": {"const": SCHEMA_BASE + NAMES[7]},
        "attempt_ordinal": POS_U53,
        "attempt_id": HEX,
        "archive_leaf": {
            "type": "string",
            "pattern": "^[0-9]{16}-[0-9a-f]{64}$",
        },
        "archive_relative": {
            "type": "string",
            "pattern": "^\\.tetra-a8/archive/[0-9]{16}-[0-9a-f]{64}$",
        },
        "archive_directory_identity_id": HEX,
        "archive_intent_entry_id": HEX,
        "archive_intent_entry_sha256": HEX,
        "receipt_durable_entry_id": HEX,
        "receipt_durable_entry_sha256": HEX,
        "binding_id": HEX,
    }, domain="tetra.release.a8-product-archive-binding.v1", id_key="binding_id")


def terminal_summary() -> dict[str, Any]:
    return schema(NAMES[8], "AttemptTerminalSummaryV1", {
        "schema": {"const": SCHEMA_BASE + NAMES[8]},
        "attempt_ordinal": POS_U53,
        "attempt_id": HEX,
        "index_row_id": HEX,
        "disposition": {
            "enum": [
                "FAILED_PRECOMMIT_ARCHIVED",
                "COMMITTED_ARCHIVED",
                "EQUAL_REPLAY_ARCHIVED",
                "UNEQUAL_CONFLICT_ARCHIVED",
            ]
        },
        "active_directory_present": {"const": False},
        "archive_directory_present": {"const": True},
        "archive_binding": ref(NAMES[7]),
        "basis_entry_id": HEX,
        "basis_entry_sha256": HEX,
        "receipt_id": HEX,
        "summary_id": HEX,
    }, domain="tetra.release.a8-product-attempt-terminal-summary.v1", id_key="summary_id")


def outcome_schema() -> dict[str, Any]:
    properties = {
        "kind": {
            "enum": [
                "CREATED", "EQUAL_REPLAY", "RECOVERED",
                "UNEQUAL_CONFLICT", "FAILED",
            ]
        },
        "commit_state": {"enum": ["COMMITTED", "ALREADY_COMMITTED", "NOT_COMMITTED"]},
        "claim": nullable(ref("object-binding.v1.schema.json")),
        "pointer": nullable(ref("object-binding.v1.schema.json")),
        "failure": nullable(ref("failure-receipt.v1.schema.json")),
        "failure_stage": nullable({
            "enum": [
                "LOCK", "PREFLIGHT", "ATTEMPT_INDEX", "GENERATION", "CLAIM",
                "IMMUTABLE_POINTER", "CURRENT_INTENT", "RECEIPT", "ARCHIVE",
                "RECOVERY",
            ]
        }),
        "canonical_change_count": {"enum": [0, 1]},
        "recovery_required": {"type": "boolean"},
        "outcome_id": HEX,
    }
    success = {
        "properties": {
            "claim": ref("object-binding.v1.schema.json"),
            "pointer": ref("object-binding.v1.schema.json"),
            "failure": {"type": "null"},
            "failure_stage": {"type": "null"},
            "recovery_required": {"const": False},
        }
    }
    arms = [
        {
            "if": {"properties": {"kind": {"const": "CREATED"}}},
            "then": {**success, "properties": {
                **success["properties"],
                "commit_state": {"const": "COMMITTED"},
                "canonical_change_count": {"const": 1},
            }},
        },
        {
            "if": {"properties": {"kind": {"const": "EQUAL_REPLAY"}}},
            "then": {**success, "properties": {
                **success["properties"],
                "commit_state": {"const": "ALREADY_COMMITTED"},
                "canonical_change_count": {"const": 0},
            }},
        },
        {
            "if": {"properties": {"kind": {"const": "RECOVERED"}}},
            "then": {**success, "properties": {
                **success["properties"],
                "commit_state": {"const": "COMMITTED"},
                "canonical_change_count": {"const": 1},
            }},
        },
        {
            "if": {"properties": {"kind": {"const": "UNEQUAL_CONFLICT"}}},
            "then": {"properties": {
                "commit_state": {"const": "NOT_COMMITTED"},
                "claim": {"type": "null"},
                "pointer": {"type": "null"},
                "failure": ref("failure-receipt.v1.schema.json"),
                "failure_stage": {"enum": ["PREFLIGHT", "RECOVERY"]},
                "canonical_change_count": {"const": 0},
                "recovery_required": {"const": False},
            }},
        },
        {
            "if": {"properties": {"kind": {"const": "FAILED"}}},
            "then": {"properties": {
                "commit_state": {"const": "NOT_COMMITTED"},
                "claim": {"type": "null"},
                "pointer": {"type": "null"},
                "failure": ref("failure-receipt.v1.schema.json"),
                "failure_stage": {"not": {"type": "null"}},
                "canonical_change_count": {"const": 0},
                "recovery_required": {"const": False},
            }},
        },
    ]
    return schema(
        NAMES[10], "TransactionOutcomeV2", properties, all_of=arms,
        domain="tetra.release.a8-product-transaction-outcome.v2",
        id_key="outcome_id",
    )


def step_schema() -> dict[str, Any]:
    return schema(NAMES[11], "PublicationStepRowV2", {
        "ordinal": U32,
        "step_kind": {"type": "string", "pattern": "^[A-Z][A-Z0-9_]{0,95}$"},
        "target_binding": ref("object-binding.v1.schema.json"),
        "write_complete": {"type": "boolean"},
        "fdatasync_complete": {"type": "boolean"},
        "readback_complete": {"type": "boolean"},
        "install_complete": {"type": "boolean"},
        "parent_fsync_complete": {"type": "boolean"},
        "row_id": HEX,
    }, domain="tetra.release.a8-product-publication-step.v2", id_key="row_id")


def journal_payload_defs() -> dict[str, Any]:
    object_binding = ref("object-binding.v1.schema.json")
    fsync_observation = {"const": True}
    return {
        "AttemptIndexedPayload": closed({
            "attempt_index": ref(NAMES[6]),
        }),
        "PreflightValidatedPayload": closed({
            "candidate": object_binding,
            "architecture_reviews": object_binding,
            "production_reviews": object_binding,
            "source_set": object_binding,
            "publication_root": ref(NAMES[1]),
            "staging_root": ref(NAMES[1]),
            "lock_parent": ref(NAMES[0]),
            "lock_object": ref(NAMES[0]),
            "predecessor_pointer": nullable(
                ref("a8-product-publication-pointer.v1.schema.json")
            ),
            "validation_report": object_binding,
        }),
        "GenerationReservedPayload": closed({
            "generation": ref("a8-product-publication-generation.v1.schema.json"),
            "generation_binding": object_binding,
        }),
        "ClaimInstalledPayload": closed({
            "claim_target": ref(NAMES[3]),
            "binding": object_binding,
            "acceptance_receipt": object_binding,
            "claim": object_binding,
            "claim_parent": ref(NAMES[0]),
            "readback": object_binding,
        }),
        "ImmutablePointerInstalledPayload": closed({
            "pointer_target": ref("a8-product-pointer-target.v1.schema.json"),
            "pointer_binding": object_binding,
        }),
        "CurrentInstallIntentPayload": closed({
            "predecessor_pointer_id": nullable(HEX),
            "new_pointer_id": HEX,
            "staged_pointer": object_binding,
            "install_kind": {
                "enum": ["FIRST_NOREPLACE", "PREDECESSOR_CHECKED_REPLACE"]
            },
            "commit_parent_identity_id": HEX,
        }),
        "CurrentCommittedPayload": closed({
            "pointer": object_binding,
            "commit_readback": object_binding,
            "root_fsync_complete": fsync_observation,
            "commit_entry_kind": {"const": "CURRENT_POINTER"},
        }),
        "EqualReplayClassifiedPayload": closed({
            "equal_binding_count": {"const": 5},
            "equal_bindings": {
                "type": "array",
                "items": object_binding,
                "minItems": 5,
                "maxItems": 5,
            },
        }),
        "UnequalConflictClassifiedPayload": closed({
            "failure": ref("failure-receipt.v1.schema.json"),
        }),
        "FailedPrecommitPayload": closed({
            "failure": ref("failure-receipt.v1.schema.json"),
            "failure_stage": {
                "enum": [
                    "LOCK", "PREFLIGHT", "ATTEMPT_INDEX", "GENERATION", "CLAIM",
                    "IMMUTABLE_POINTER", "CURRENT_INTENT", "RECEIPT", "ARCHIVE",
                    "RECOVERY",
                ]
            },
            "canonical_change_count": {"const": 0},
        }),
        "ReceiptPreparedPayload": closed({
            "outcome": ref(NAMES[10]),
            "step_count": U32,
            "steps": {
                "type": "array",
                "items": ref(NAMES[11]),
                "maxItems": 65535,
            },
        }),
        "ReceiptInstalledPayload": closed({
            "receipt_id": HEX,
            "bytes": U53,
            "sha256": HEX,
            "installed_relative": {
                "type": "string",
                "pattern": "^\\.tetra-a8/receipts/[0-9a-f]{64}\\.transaction\\.v2\\.json$",
            },
            "readback": object_binding,
        }),
        "ReceiptDurablePayload": closed({
            "receipt_id": HEX,
            "bytes": U53,
            "sha256": HEX,
            "receipt_parent_identity": ref(NAMES[0]),
            "parent_fsync_complete": fsync_observation,
        }),
        "AttemptArchiveIntentPayload": closed({
            "destination_relative": {
                "type": "string",
                "pattern": "^\\.tetra-a8/archive/[0-9]{16}-[0-9a-f]{64}$",
            },
            "receipt_durable_entry": object_binding,
        }),
        "AttemptArchivedPayload": closed({
            "archive_binding": ref(NAMES[7]),
            "terminal_summary": ref(NAMES[8]),
            "archive_directory_identity": ref(NAMES[0]),
            "source_parent_fsync_complete": fsync_observation,
            "archive_parent_fsync_complete": fsync_observation,
        }),
    }


def journal_schema() -> dict[str, Any]:
    states = (
        ("ATTEMPT_INDEXED", "AttemptIndexedPayload"),
        ("PREFLIGHT_VALIDATED", "PreflightValidatedPayload"),
        ("GENERATION_RESERVED", "GenerationReservedPayload"),
        ("CLAIM_INSTALLED", "ClaimInstalledPayload"),
        ("IMMUTABLE_POINTER_INSTALLED", "ImmutablePointerInstalledPayload"),
        ("CURRENT_INSTALL_INTENT", "CurrentInstallIntentPayload"),
        ("CURRENT_COMMITTED", "CurrentCommittedPayload"),
        ("EQUAL_REPLAY_CLASSIFIED", "EqualReplayClassifiedPayload"),
        ("UNEQUAL_CONFLICT_CLASSIFIED", "UnequalConflictClassifiedPayload"),
        ("FAILED_PRECOMMIT", "FailedPrecommitPayload"),
        ("RECEIPT_PREPARED", "ReceiptPreparedPayload"),
        ("RECEIPT_INSTALLED", "ReceiptInstalledPayload"),
        ("RECEIPT_DURABLE", "ReceiptDurablePayload"),
        ("ATTEMPT_ARCHIVE_INTENT", "AttemptArchiveIntentPayload"),
        ("ATTEMPT_ARCHIVED", "AttemptArchivedPayload"),
    )
    properties = {
        "schema": {"const": SCHEMA_BASE + NAMES[9]},
        "attempt_id": HEX,
        "ordinal": U32,
        "state": {"enum": [state for state, _ in states]},
        "prior_entry_id": nullable(HEX),
        "prior_entry_sha256": nullable(HEX),
        "publication_root_identity_id": HEX,
        "staging_root_identity_id": HEX,
        "payload": {"type": "object"},
        "entry_id": HEX,
    }
    all_of = [
        {
            "if": {"properties": {"state": {"const": state}}},
            "then": {"properties": {"payload": {"$ref": f"#/$defs/{definition}"}}},
        }
        for state, definition in states
    ]
    all_of.extend([
        {
            "if": {"properties": {"ordinal": {"const": 0}}},
            "then": {"properties": {
                "prior_entry_id": {"type": "null"},
                "prior_entry_sha256": {"type": "null"},
            }},
        },
        {
            "if": {"properties": {"ordinal": {"minimum": 1}}},
            "then": {"properties": {
                "prior_entry_id": HEX,
                "prior_entry_sha256": HEX,
            }},
        },
    ])
    return schema(
        NAMES[9], "JournalEntryV2", properties,
        defs=journal_payload_defs(), all_of=all_of,
        domain="tetra.release.a8-product-journal-entry.v2",
        id_key="entry_id",
    )


def transaction_receipt() -> dict[str, Any]:
    properties = {
        "schema": {"const": SCHEMA_BASE + NAMES[12]},
        "decision_id": {"const": "TD-010F-A8-PRODUCT-CAPSULE-V3-P339"},
        "attempt_id": HEX,
        "publisher": {"type": "string", "pattern": "^/root/[a-z0-9_-]{1,64}$"},
        "publisher_sha256": HEX,
        "candidate": nullable(ref("object-binding.v1.schema.json")),
        "capsule_id": HEX,
        "binding_id": HEX,
        "lock_identity": ref("a8-product-publication-lock.v2.schema.json"),
        "predecessor_pointer": nullable(
            ref("a8-product-publication-pointer.v1.schema.json")
        ),
        "generation": nullable(POS_U53),
        "generation_record": nullable(
            ref("a8-product-publication-generation.v1.schema.json")
        ),
        "claim": nullable(ref("object-binding.v1.schema.json")),
        "pointer": nullable(ref("object-binding.v1.schema.json")),
        "receipt_basis_entry_id": HEX,
        "receipt_basis_entry_sha256": HEX,
        "step_count": U32,
        "steps": {
            "type": "array",
            "items": ref(NAMES[10]),
            "maxItems": 65535,
        },
        "outcome": ref(NAMES[10]),
        "limits": ref("limit-profile.v1.schema.json"),
        "nonclaims": ref("nonclaim-set.v1.schema.json"),
        "receipt_id": HEX,
    }
    all_of = [
        {
            "if": {
                "properties": {
                    "outcome": {
                        "properties": {
                            "kind": {
                                "enum": [
                                    "CREATED", "EQUAL_REPLAY", "RECOVERED"
                                ]
                            }
                        }
                    }
                }
            },
            "then": {
                "properties": {
                    "candidate": ref("object-binding.v1.schema.json"),
                    "generation": POS_U53,
                    "generation_record": ref(
                        "a8-product-publication-generation.v1.schema.json"
                    ),
                }
            },
        }
    ]
    return schema(
        NAMES[12], "A8ProductPublicationTransactionReceiptV2", properties,
        all_of=all_of,
        domain="tetra.release.a8-product-publication-transaction.v2",
        id_key="receipt_id",
    )


def environment_row_schema(root: Path) -> dict[str, Any]:
    predecessor = json.loads(
        (root / OUT / "environment-row.v1.schema.json").read_bytes()
    )
    predecessor["$id"] = SCHEMA_BASE + NAMES[13]
    predecessor["title"] = "EnvironmentRowV2"
    predecessor["$comment"] = (
        "Identity domain tetra.release.environment-row.v1; outer ID key "
        "row_id; V2 preserves the row identity domain and admits the frozen "
        "empty PATH value."
    )
    predecessor["properties"]["value"]["minLength"] = 0
    return predecessor


def command_source_row_schema(root: Path) -> dict[str, Any]:
    predecessor = json.loads(
        (root / OUT / "native-command-source-row.v1.schema.json").read_bytes()
    )
    predecessor["$id"] = SCHEMA_BASE + NAMES[14]
    predecessor["title"] = "NativeCommandSourceRowV2"
    predecessor["$comment"] = (
        "Identity domain tetra.release.native-command-source-row.v1; outer ID "
        "key row_id; V2 preserves the row identity domain while resolving the "
        "versioned executable rule from the V2 registry schema."
    )
    predecessor["properties"]["executable"] = {
        "$ref": "native-command-source-registry.v2.schema.json"
        "#/$defs/CommandExecutableRuleV1"
    }
    predecessor["properties"]["environment"]["items"] = {"$ref": NAMES[13]}
    predecessor["properties"]["inputs"]["items"] = {"$ref": NAMES[16]}
    predecessor["properties"]["outputs"]["items"] = {"$ref": NAMES[16]}
    transport_arm = predecessor["$defs"]["TransportArmV1"]
    transport_arm["properties"].update({
        "argv_index": U32,
        "flag_name": {
            "type": "string",
            "pattern": "^--[a-z0-9][a-z0-9-]{0,126}$",
        },
        "capability_object_kind": {
            "type": "string",
            "pattern": "^[A-Z][A-Z0-9_]{0,95}$",
        },
        "child_output_object_kinds": {
            "type": "array",
            "items": {
                "type": "string",
                "pattern": "^[A-Z][A-Z0-9_]{0,95}$",
            },
            "minItems": 1,
            "maxItems": 64,
            "uniqueItems": True,
        },
        "exec_kind": {
            "type": "string",
            "pattern": "^[A-Z][A-Z0-9_]{0,95}$",
        },
        "executable_fd_role": {
            "type": "string",
            "pattern": "^[A-Z][A-Z0-9_]{0,95}$",
        },
        "argument_value": {
            "type": "string",
            "minLength": 1,
            "maxLength": 4096,
        },
    })
    return predecessor


def registry_schema(root: Path) -> dict[str, Any]:
    predecessor = json.loads(
        (root / OUT / "native-command-source-registry.v1.schema.json").read_bytes()
    )
    predecessor["$id"] = SCHEMA_BASE + NAMES[15]
    predecessor["title"] = "NativeCommandSourceRegistryV2"
    predecessor["$comment"] = (
        "Identity domain tetra.release.native-command-source-registry.v2; "
        "outer ID key registry_id; RFC 8785 and Native Toolchain V15/P339 "
        "preimages are normative."
    )
    predecessor["properties"]["schema"] = {"const": SCHEMA_BASE + NAMES[15]}
    predecessor["properties"]["rows"]["items"] = {"$ref": NAMES[14]}
    predecessor["$defs"]["CommandExecutableRuleV1"]["properties"]["go"][
        "oneOf"
    ][1]["properties"]["build_argv"]["minItems"] = 8
    predecessor["$defs"]["CommandExecutableRuleV1"]["properties"]["go"][
        "oneOf"
    ][1]["properties"]["build_environment"]["items"] = {"$ref": NAMES[13]}
    predecessor["$defs"]["CommandExecutableRuleV1"]["properties"]["python"][
        "oneOf"
    ][1]["properties"]["environment"]["items"] = {"$ref": NAMES[13]}
    return predecessor


def command_io_row_schema(root: Path) -> dict[str, Any]:
    predecessor = json.loads(
        (root / OUT / "command-io-row.v1.schema.json").read_bytes()
    )
    predecessor["$id"] = SCHEMA_BASE + NAMES[16]
    predecessor["title"] = "CommandIoRowV2"
    predecessor["$comment"] = (
        "Identity domain tetra.release.command-io-row.v1; outer ID key row_id; "
        "V2 preserves the row identity domain while admitting the frozen "
        "lowercase dotted schema roles and executable owner identifiers."
    )
    token = {
        "type": "string",
        "pattern": "^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$",
    }
    predecessor["properties"]["schema_role"] = token
    predecessor["properties"]["owner"] = token
    return predecessor


def render(root: Path) -> dict[Path, bytes]:
    values = (
        descriptor_identity(),
        publication_root_capability(),
        publication_lock(),
        claim_target(),
        acceptance_receipt(),
        publication_claim(),
        attempt_index(),
        archive_binding(),
        terminal_summary(),
        journal_schema(),
        outcome_schema(),
        step_schema(),
        transaction_receipt(),
        environment_row_schema(root),
        command_source_row_schema(root),
        registry_schema(root),
        command_io_row_schema(root),
    )
    return {
        OUT / name: canonical(value) + b"\n"
        for name, value in zip(NAMES, values, strict=True)
    }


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
        raise SystemExit("stale Native V15 static outputs: " + ", ".join(stale))


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    parser.add_argument("--root", type=Path, default=ROOT)
    args = parser.parse_args()
    root = args.root.resolve()
    outputs = render(root)
    write_outputs(root, outputs, args.check)
    for relative, raw in outputs.items():
        print(relative.as_posix(), len(raw))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
