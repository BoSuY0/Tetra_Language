#!/usr/bin/env python3
"""Independent read-only replay for the P74 typed semantic contract.

This verifier intentionally does not import the renderer.  It reconstructs the
closed registries, Go AST coverage, template framing and T4RECLV1 envelope from
the persisted contract bytes.  Any exception is a failed evidence run.
"""

from __future__ import annotations

import argparse
import copy
import ctypes
import errno
import fcntl
import hashlib
import json
import os
import re
import secrets
import select
import signal
import stat
import struct
import subprocess
import sys
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, Callable, Mapping, Sequence


DEFAULT_ROOT = Path(__file__).resolve().parents[3]
ROOT = DEFAULT_ROOT
ACTORS = ROOT / "docs/contracts/actors"
OPCODE = ACTORS / "remote-semantic-ir-opcodes.v1.json"
FORMAL = ACTORS / "remote-semantic-ir-validator-programs.v1.json"
SCHEMA = ACTORS / "remote-semantic-ir-validator-programs.v1.schema.json"
GOLDENS = ACTORS / "remote-semantic-ir-goldens.v1.json"
FRONTEND = ROOT / "compiler/internal/frontend/frontend_core.go"
CLOSURE = ACTORS / "remote-entry-executable-closure.v1.schema.json"
SCHEMA_ENGINE = ROOT / "scripts/release/v1_0/p74_exact_draft202012_v1.py"
SCHEMA_ENGINE_IDENTITY = (
    ACTORS / "remote-semantic-ir-schema-engine.v1.json"
)
CAUSAL_CONTRACT = ACTORS / "remote-semantic-ir-causal-sources.v5.json"
P31_HANDOFF_REL = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
    "P31-actor-successor-stable-handoff-v3-g8.md"
)
FRONTEND_PROGRAM_DIGEST_DOMAIN = "tetra.actor.remote-frontend-program.v1\0"
FRONTEND_PROGRAM_CANONICALIZATION = (
    "JSON_UTF8_SORTED_KEYS_COMPACT_INTEGER_V1"
)

CAUSAL_PATHS = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P117-planning-authority-boundary-v1.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P161-p74-current-authority-verifier-v3.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P74-remote-entry-executable-closure-v1.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P828-p31-v5-g8-causal-authority.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/"
    "render_remote_semantic_contracts.py",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
    "P156-open-contradiction-closure.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
    "P108-p74-postrepair-independent.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
    "P160-p157-authority-verifier-independent.md",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/"
    "verify_remote_semantic_contracts.py",
    "compiler/internal/frontend/frontend_core.go",
    "compiler/internal/releasecontract/descriptor.go",
    "compiler/internal/releasecontract/types.go",
    "compiler/internal/semantics/model/function_contract.go",
    "compiler/internal/semantics/model/remote_entry_contract_projection_test.go",
    "compiler/internal/semantics/model/types.go",
    "docs/architecture/actor_distribution_v1.md",
    "docs/architecture/actor_language_api_v1.md",
    "docs/architecture/actor_relations_supervision_v1.md",
    "docs/architecture/actor_runtime_integrated_v1.md",
    "docs/architecture/actor_runtime_v1.md",
    "docs/architecture/actor_structured_scope_v1.md",
    "docs/architecture/actor_task_composite_layout_v1.md",
    "docs/architecture/actor_task_entry_abi_v1.md",
    "docs/architecture/actor_task_program_dispatch_v1.md",
    "docs/architecture/actor_task_program_registry_v1.md",
    "docs/architecture/actor_wire_v1.md",
    "docs/architecture/execution_kernel_memrt_binding_v1.md",
    "docs/architecture/execution_kernel_v1.md",
    "docs/architecture/linux_x64_control_flow_security_profile_v1.md",
    "docs/architecture/native_toolchain_capsule_v3.md",
    "docs/architecture/remote_entry_executable_closure_v1.md",
    "docs/architecture/remote_entry_executable_evidence_v1.md",
    "docs/architecture/security_supply_chain_v1.md",
    "docs/architecture/supervisor_factory_registry_v1.md",
    "docs/architecture/trust_bootstrap_v1.md",
    "docs/contracts/actors/generated-remote-actor-entry-registry.v1.json",
    "docs/contracts/actors/remote-entry-executable-closure.v1.schema.json",
    "docs/contracts/actors/remote-entry-implementation-binding.v1.schema.json",
    "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json",
    "docs/contracts/actors/remote-semantic-ir-goldens.v1.json",
    "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json",
    "docs/contracts/actors/remote-semantic-ir-schema-engine.v1.json",
    "docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json",
    "docs/contracts/actors/remote-semantic-ir-validator-programs.v1.schema.json",
    "scripts/release/v1_0/p74_exact_draft202012_v1.py",
    "scripts/release/v1_0/test_validate_remote_semantic_contracts.py",
    "scripts/release/v1_0/validate-remote-semantic-contracts.py",
    "tools/scriptstest/release_v10/"
    "remote_entry_executable_closure_contract_test.go",
)
MAX_CAUSAL_FILES = 64
MAX_ONE_FILE_BYTES = 33_554_432
MAX_CAPTURED_BYTES = 268_435_456
CAUSAL_DIGEST_DOMAIN = b"tetra.p74.structural-causal-set.v6\0"
EXPECTED_CAUSAL_PATH_COUNT = 49
GIT_EXECUTABLE = "/usr/bin/git"
GIT_HEAD_TIMEOUT_SECONDS = 5
GIT_HEAD_MAX_OUTPUT_BYTES = 72
GIT_EXECUTABLE_MAX_BYTES = 67_108_864
GIT_VERSION_MAX_OUTPUT_BYTES = 128
GIT_METADATA_MAX_CONFIG_BYTES = 65_536
GIT_METADATA_MAX_REF_BYTES = 512
GIT_METADATA_MAX_PACKED_REFS_BYTES = 8_388_608
GIT_METADATA_MAX_INDEX_ENTRIES = 128
GIT_HEAD_ENVIRONMENT = {
    "PATH": "/usr/bin:/bin",
    "HOME": "/nonexistent",
    "LANG": "C",
    "LC_ALL": "C",
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_CONFIG_GLOBAL": "/dev/null",
    "GIT_NO_REPLACE_OBJECTS": "1",
    "GIT_NO_LAZY_FETCH": "1",
    "GIT_ALLOW_PROTOCOL": "",
    "GIT_PROTOCOL_FROM_USER": "0",
    "GIT_OPTIONAL_LOCKS": "0",
    "GIT_TERMINAL_PROMPT": "0",
    "GIT_ASKPASS": "/bin/false",
    "SSH_ASKPASS": "/bin/false",
}
GIT_HEAD_COMMAND_CONFIG = {
    "safe.directory": "*",
    "protocol.allow": "never",
    "credential.helper": "",
    "core.fsmonitor": "false",
    "maintenance.auto": "false",
    "gc.auto": "0",
}
GIT_HEAD_PROCESS_LIFECYCLE = {
    "session": "NEW_SESSION_PROCESS_GROUP",
    "timeout_action": "SIGKILL_PROCESS_GROUP_THEN_WAIT_LEADER",
    "oversize_action": "SIGKILL_PROCESS_GROUP_THEN_WAIT_LEADER",
    "leader_reap": "MANDATORY",
    "group_exit": "MANDATORY_BEFORE_TYPED_REJECTION",
    "descendant_stdout": "OWNED_UNTIL_EOF_OR_PROCESS_GROUP_KILL",
}
P31_HEAD_AUTHENTICATION = {
    "resolver": "SANITIZED_SYSTEM_GIT_OBJECT_IDENTITY_V2",
    "executable": GIT_EXECUTABLE,
    "executable_binding": {
        "open": "O_RDONLY_O_CLOEXEC_O_NOFOLLOW_RETAINED_FD",
        "invocation": "PROC_SELF_FD_WITH_PASS_FDS",
        "evidence": "SHA256_SIZE_FILE_IDENTITY_EXACT_VERSION",
        "format": "ELF_ONLY",
        "dynamic_dependencies": (
            "OS_DYNAMIC_LOADER_AND_LIBRARIES_ENVIRONMENT_TRUST_BOUNDARY"
        ),
        "resolver_migration_contract": (
            "docs/architecture/native_toolchain_capsule_v3.md"
        ),
        "provenance": "HOST_OS_DYNAMIC_TRUST_CURRENT_GENERATION",
    },
    "root_binding": "SAME_RETAINED_REPOSITORY_ROOT_DESCRIPTOR",
    "metadata_anchor": "RETAINED_IN_ROOT_DOT_GIT_DIRECTORY_O_NOFOLLOW",
    "revision": "HEAD^{commit}",
    "object_format": "GIT_REV_PARSE_SHOW_OBJECT_FORMAT",
    "environment": {
        "inheritance": "EMPTY",
        "variables": GIT_HEAD_ENVIRONMENT,
    },
    "command_config": GIT_HEAD_COMMAND_CONFIG,
    "process_lifecycle": GIT_HEAD_PROCESS_LIFECYCLE,
    "external_io": "LOCAL_OBJECTS_ONLY_NO_FETCH_HELPER_OR_NETWORK",
    "timeout_milliseconds": GIT_HEAD_TIMEOUT_SECONDS * 1000,
    "stdout": "EXACT_OBJECT_FORMAT_LF_ALGORITHM_SIZED_OID_LF",
    "stability": "BEFORE_AND_AFTER_COMPLETE_CAUSAL_CAPTURE_EQUAL",
    "metadata_locality": {
        "layout": "IN_ROOT_DOT_GIT_NOFOLLOW_CLOSED_V1",
        "commondir": "FORBIDDEN",
        "alternates": "FORBIDDEN_INCLUDING_HTTP_ALTERNATES",
        "config": "BOUNDED_NOFOLLOW_CLOSED_INERT_PINNED_GIT_CONFIG_GRAMMAR",
        "head_and_ref": "REGULAR_NOFOLLOW_RETAINED_AND_REPLAYED",
        "object_store": "NOFOLLOW_LOCAL_LOOSE_OR_BOUNDED_LOCAL_PACK_METADATA",
    },
}
CAUSAL_RESULT_COUNT_ABI = {
    "base_field": "causal_base_file_count",
    "base_value": EXPECTED_CAUSAL_PATH_COUNT,
    "optional_join_field": "causal_optional_join_file_count",
    "optional_join_absent_value": 0,
    "optional_join_present_value": 1,
    "captured_field": "causal_captured_file_count",
    "captured_relation": "BASE_PLUS_OPTIONAL_JOIN",
}
P161_DECISION_REL = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P161-p74-current-authority-verifier-v3.md"
)
P171_DECISION_REL = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P828-p31-v5-g8-causal-authority.md"
)
P31_V3_SHARED_API_ABI = "tetra.p31.shared-authority-api.v1"
P31_V3_SCHEMA = "tetra.p31.actor-kernel-semantic-handoff.v3"
P31_V3_STATUS = "SEMANTIC_WRITE_SCOPE_QUIET"
P31_V3_MARKER = "TETRA_P31_HANDOFF_V3"
P31_V3_PRODUCER_REL = "scripts/release/v1_0/validate-remote-semantic-contracts.py"
P31_V3_CAUSAL_CONTRACT_REL = (
    "docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json"
)
P31_V3_RENDERER_REL = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py"
)
P31_V3_TOOLCHAIN_CAPSULE_REL = "docs/architecture/native_toolchain_capsule_v3.md"
P31_V3_MAX_BYTES = 262_144
P31_V3_MAX_LINES = 256
P31_V3_MAX_REVIEWS = 4
P31_V3_REQUIRED_REVIEWS = 2
P31_V3_REQUIRED_INPUT_COUNT = 24
P31_V3_MAX_JCS_DEPTH = 16
P31_V3_SOURCE_MANIFEST_DOMAIN = b"tetra.p31.source-manifest.v3\0"
P31_V3_INPUT_MANIFEST_DOMAIN = b"tetra.p31.input-manifest.v1\0"
P31_V3_SOURCE_SET_DOMAIN = b"tetra.p31.source-set.v3\0"
P31_V3_INVALIDATION_DOMAIN = b"tetra.p31.invalidation-set.v1\0"
P31_V3_REVIEW_MANIFEST_DOMAIN = b"tetra.p31.review-manifest.v1\0"
P31_V3_REVIEW_MARKER = "TETRA_P31_REVIEW_V1"
P31_V3_REVIEW_SCHEMA = "tetra.p31.independent-review.v1"
P31_V3_REVIEW_ROLE = "FINAL_INDEPENDENT_P31_REVIEWER"
P31_V3_REVIEW_AUTHORSHIP_EVIDENCE = "COORDINATOR_OBSERVED_AGENT_MEMO"
P31_V3_REVIEW_MAX_AUTHORED_PATHS = 32
P31_V3_ATTESTATION_SCHEMA_SHA256 = (
    "61e8d1bba1d71f4521dc8a030ba38f73301d529e6f1880f502d9501cfbb59312"
)
P31_V3_FORBIDDEN_REVIEWER_IDS = frozenset(
    {"/root", "/root/p161_p157_verifier_repair"}
)
FORBIDDEN_RECEIPT_FIELDS = (
    "aggregate_digest_sha256",
    "aggregate_receipt_sha256",
    "causal_set_sha256",
    "self_digest_sha256",
    "whole_file_sha256",
)
RECEIPT_PLACEMENT_PROFILE = {
    "schema": "tetra.p74.receipt-placement.v1",
    "aggregate_receipt": {
        "owner": "OUTER_AUTHORITY_ONLY",
        "causal_member_storage": "FORBIDDEN",
    },
    "whole_file_digest": {
        "causal_member_storage": "FORBIDDEN",
    },
    "forbidden_structured_fields": list(FORBIDDEN_RECEIPT_FIELDS),
}
RECEIPT_PLACEMENT_CONTRACT = {
    "decision_path": {
        "prefix_id": "DECISIONS",
        "leaf": "P161-p74-current-authority-verifier-v3.md",
    },
    "profile_marker": "TETRA_P74_RECEIPT_PLACEMENT_V1",
    "profile_schema": "tetra.p74.receipt-placement.v1",
    "aggregate_digest_owner": "OUTER_AUTHORITY_ONLY",
    "forbidden_structured_fields": list(FORBIDDEN_RECEIPT_FIELDS),
}
RULE_CATEGORY_NAMES = frozenset(
    {
        "immediate_constraint",
        "compound_constraint",
        "pattern_cardinality",
        "child_rule",
        "operand_rule",
        "result_rule",
        "ownership_rule",
        "effect_rule",
        "remote_disposition",
    }
)
RULE_REGISTRY_FIELDS = frozenset({"dispatch", "categories"})
RULE_ROW_FIELDS = frozenset(
    {
        "token",
        "algorithm_id",
        "algorithm",
        "ordered_inputs",
        "success",
        "failure",
    }
)
RULE_DISPATCH_V1 = {
    "key": "category_then_exact_token_bytes",
    "implementation": "EXHAUSTIVE_COMPILED_SWITCH_V1",
    "unknown_category": "REJECT_BEFORE_ROOT",
    "unknown_token": "REJECT_BEFORE_ROOT",
    "duplicate_token": "REJECT_SCHEMA",
    "unreferenced_token": "REJECT_SCHEMA",
    "missing_referenced_token": "REJECT_SCHEMA",
    "default_accept_case": "FORBIDDEN",
}
EFFECT_BITS_V1 = {
    "actors": 1,
    "alloc": 2,
    "budget": 4,
    "capability": 8,
    "capsule.io": 16,
    "capsule.mem": 32,
    "control": 64,
    "io": 128,
    "islands": 256,
    "link": 512,
    "mem": 1024,
    "mmio": 2048,
    "privacy": 4096,
    "runtime": 8192,
    "surface": 16384,
}
EFFECT_RULE_V1 = {
    "token": "EXACT_FLOOR_CHILD_CONTRACT_UNION",
    "operation": "bitwise_or_exact",
    "ordered_inputs": [
        "opcode.effect_floor",
        "children.effect_bits",
        "bound_function_contract.effect_bits",
        "bound_runtime_contract.effect_bits",
    ],
    "extra_or_missing_bits": "REJECT",
}
OWNERSHIP_MODES_V1 = {
    "OWNED": 0,
    "BORROW": 1,
    "INOUT": 2,
    "CONSUME": 3,
}
OPCODE_FIELDS = frozenset(
    {
        "code",
        "name",
        "immediate",
        "immediate_id",
        "min_children",
        "max_children",
        "child_rule",
        "result_rule",
        "operand_rule",
        "effect_floor",
        "effect_rule",
        "ownership",
        "ownership_rule",
        "remote",
    }
)


class P74Reject(Exception):
    """Base class for an expected, typed P74 validation rejection."""


class CaptureReject(P74Reject):
    pass


class FramingReject(P74Reject):
    pass


class SchemaReject(P74Reject):
    pass


class OpcodeContractReject(P74Reject):
    pass


class SemanticContractReject(P74Reject):
    pass


class HarnessReject(P74Reject):
    pass


class P31AuthorityReject(CaptureReject):
    """Typed rejection for the P31 v3 source authority or handoff."""


class P31InstallReject(CaptureReject):
    """Typed rejection for the create-once P31 v3 installation transaction."""


@dataclass(frozen=True)
class FileIdentity:
    device: int
    inode: int
    mode: int
    uid: int
    gid: int
    links: int
    size: int
    mtime_ns: int
    ctime_ns: int


@dataclass
class CapturedFile:
    relative: str
    descriptor: int
    identity: FileIdentity
    raw: bytes
    sha256: str


@dataclass(frozen=True)
class GitExecutableAuthority:
    path: str
    sha256: str
    bytes: int
    version: str
    identity: FileIdentity


@dataclass
class RepositoryIdentity:
    object_format: str
    oid: str
    resolver_executable: GitExecutableAuthority
    executable_descriptor: int | None = field(
        default=None,
        compare=False,
        repr=False,
    )
    metadata_authority: GitMetadataAuthority | None = field(
        default=None,
        compare=False,
        repr=False,
    )

    def verify_retained(
        self,
        root_fd: int,
        git_directory: int,
    ) -> None:
        try:
            self._verify_retained(root_fd, git_directory)
        except P31AuthorityReject:
            raise
        except (CaptureReject, FramingReject, OSError) as error:
            raise P31AuthorityReject(
                "repository identity retained replay failed: "
                f"{type(error).__name__}: {error}"
            ) from error

    def _verify_retained(
        self,
        root_fd: int,
        git_directory: int,
    ) -> None:
        del root_fd
        require(
            self.executable_descriptor is not None
            and self.metadata_authority is not None,
            "repository identity has no live retained authority",
            P31AuthorityReject,
        )
        descriptor = self.executable_descriptor
        before = os.fstat(descriptor)
        require(
            file_identity(before) == self.resolver_executable.identity
            and before.st_size == self.resolver_executable.bytes,
            "retained Git executable identity changed",
            P31AuthorityReject,
        )
        os.lseek(descriptor, 0, os.SEEK_SET)
        raw = read_descriptor_once(descriptor, before.st_size, GIT_EXECUTABLE)
        os.lseek(descriptor, 0, os.SEEK_SET)
        require(
            hashlib.sha256(raw).hexdigest() == self.resolver_executable.sha256
            and file_identity(os.fstat(descriptor))
            == self.resolver_executable.identity,
            "retained Git executable bytes changed",
            P31AuthorityReject,
        )
        path_descriptor = os.open(
            GIT_EXECUTABLE,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW,
        )
        try:
            require(
                file_identity(os.fstat(path_descriptor))
                == self.resolver_executable.identity,
                "Git executable path no longer names retained authority",
                P31AuthorityReject,
            )
        finally:
            os.close(path_descriptor)
        verify_git_metadata_authority(git_directory, self.metadata_authority)

    def close(self) -> None:
        if self.metadata_authority is not None:
            close_capture(self.metadata_authority.captured)
            self.metadata_authority = None
        if self.executable_descriptor is not None:
            try:
                os.close(self.executable_descriptor)
            except OSError:
                pass
            self.executable_descriptor = None


@dataclass(frozen=True)
class P31V3SourceAuthority:
    contract_relative: str
    contract_sha256: str
    raw: bytes
    source_paths: tuple[str, ...]
    source_set_sha256: str
    source_count: int
    attestation_schema: dict[str, Any]
    attestation_schema_sha256: str
    invalidation_order: tuple[str, ...]
    outer_receipt_path: str
    acceptance_review_path: str


@dataclass(frozen=True)
class P31V3Document:
    raw: bytes
    attestation: dict[str, Any]
    sha256: str


@dataclass
class P31InputCapture:
    paths: tuple[str, ...]
    raw: dict[str, bytes]
    manifest_read1_sha256: str
    manifest_read2_sha256: str
    retained: dict[str, CapturedFile]

    def close(self) -> None:
        close_capture(self.retained)
        self.retained = {}


@dataclass
class GitMetadataAuthority:
    paths: tuple[str, ...]
    captured: dict[str, CapturedFile]
    expected_oid: str
    metadata_identities: tuple[tuple[str, FileIdentity], ...]


CAPTURED_BYTES: dict[str, bytes] = {}


def configure_paths(root: Path) -> None:
    global ROOT, ACTORS, OPCODE, FORMAL, SCHEMA, GOLDENS, FRONTEND, CLOSURE
    global SCHEMA_ENGINE, SCHEMA_ENGINE_IDENTITY, CAUSAL_CONTRACT
    ROOT = root
    ACTORS = ROOT / "docs/contracts/actors"
    OPCODE = ACTORS / "remote-semantic-ir-opcodes.v1.json"
    FORMAL = ACTORS / "remote-semantic-ir-validator-programs.v1.json"
    SCHEMA = ACTORS / "remote-semantic-ir-validator-programs.v1.schema.json"
    GOLDENS = ACTORS / "remote-semantic-ir-goldens.v1.json"
    FRONTEND = ROOT / "compiler/internal/frontend/frontend_core.go"
    CLOSURE = ACTORS / "remote-entry-executable-closure.v1.schema.json"
    SCHEMA_ENGINE = ROOT / "scripts/release/v1_0/p74_exact_draft202012_v1.py"
    SCHEMA_ENGINE_IDENTITY = (
        ACTORS / "remote-semantic-ir-schema-engine.v1.json"
    )
    CAUSAL_CONTRACT = ACTORS / "remote-semantic-ir-causal-sources.v5.json"


def file_identity(info: os.stat_result) -> FileIdentity:
    return FileIdentity(
        device=info.st_dev,
        inode=info.st_ino,
        mode=info.st_mode,
        uid=info.st_uid,
        gid=info.st_gid,
        links=info.st_nlink,
        size=info.st_size,
        mtime_ns=info.st_mtime_ns,
        ctime_ns=info.st_ctime_ns,
    )


def validate_relative_path(relative: str) -> tuple[str, ...]:
    require(
        isinstance(relative, str)
        and relative
        and len(relative.encode("utf-8")) <= 512,
        "invalid causal path",
        CaptureReject,
    )
    path = Path(relative)
    require(
        not path.is_absolute()
        and all(part not in {"", ".", ".."} for part in path.parts),
        f"noncanonical causal path: {relative}",
        CaptureReject,
    )
    return path.parts


def open_relative_no_follow(root_fd: int, relative: str) -> int:
    parts = validate_relative_path(relative)
    directory = os.dup(root_fd)
    try:
        for part in parts[:-1]:
            next_directory = os.open(
                part,
                os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
                dir_fd=directory,
            )
            os.close(directory)
            directory = next_directory
        return os.open(
            parts[-1],
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK,
            dir_fd=directory,
        )
    except OSError as error:
        raise CaptureReject(
            f"no-follow open failed for {relative}: {error.strerror}"
        ) from error
    finally:
        os.close(directory)


def validate_text_framing(relative: str, raw: bytes) -> str:
    require(len(raw) > 0, f"empty authority {relative}", FramingReject)
    require(
        not raw.startswith(b"\xef\xbb\xbf"),
        f"UTF-8 BOM forbidden in {relative}",
        FramingReject,
    )
    require(b"\0" not in raw, f"NUL forbidden in {relative}", FramingReject)
    require(b"\r" not in raw, f"CR forbidden in {relative}", FramingReject)
    require(
        raw.endswith(b"\n") and not raw.endswith(b"\n\n"),
        f"{relative} must end in exactly one LF",
        FramingReject,
    )
    try:
        return raw.decode("utf-8", "strict")
    except UnicodeError as error:
        raise FramingReject(f"invalid UTF-8 in {relative}") from error


def read_descriptor_once(descriptor: int, size: int, relative: str) -> bytes:
    require(
        0 <= size <= MAX_ONE_FILE_BYTES,
        f"file size outside bound for {relative}: {size}",
        CaptureReject,
    )
    chunks: list[bytes] = []
    total = 0
    while True:
        try:
            chunk = os.read(descriptor, min(65_536, size - total + 1))
        except BlockingIOError as error:
            raise CaptureReject(f"non-regular blocking read for {relative}") from error
        if not chunk:
            break
        total += len(chunk)
        require(
            total <= size and total <= MAX_ONE_FILE_BYTES,
            f"file grew while reading {relative}",
            CaptureReject,
        )
        chunks.append(chunk)
    raw = b"".join(chunks)
    require(len(raw) == size, f"short read for {relative}", CaptureReject)
    return raw


def capture_one(root_fd: int, relative: str) -> CapturedFile:
    descriptor = open_relative_no_follow(root_fd, relative)
    try:
        before = os.fstat(descriptor)
        require(stat.S_ISREG(before.st_mode), f"not regular: {relative}", CaptureReject)
        require(before.st_nlink == 1, f"link count is not one: {relative}", CaptureReject)
        require(
            before.st_uid == os.getuid(),
            f"unexpected file owner: {relative}",
            CaptureReject,
        )
        require(
            stat.S_IMODE(before.st_mode) & 0o022 == 0,
            f"group/other writable authority: {relative}",
            CaptureReject,
        )
        raw = read_descriptor_once(descriptor, before.st_size, relative)
        after = os.fstat(descriptor)
        identity = file_identity(before)
        require(
            identity == file_identity(after),
            f"descriptor identity changed during read: {relative}",
            CaptureReject,
        )
        validate_text_framing(relative, raw)
        return CapturedFile(
            relative=relative,
            descriptor=descriptor,
            identity=identity,
            raw=raw,
            sha256=hashlib.sha256(raw).hexdigest(),
        )
    except Exception:
        os.close(descriptor)
        raise


def capture_set(root_fd: int, paths: tuple[str, ...]) -> dict[str, CapturedFile]:
    require(
        0 < len(paths) <= MAX_CAUSAL_FILES
        and tuple(sorted(paths, key=lambda item: item.encode("utf-8"))) == paths
        and len(set(paths)) == len(paths),
        "causal path set is not exact, sorted and bounded",
        CaptureReject,
    )
    captured: dict[str, CapturedFile] = {}
    total = 0
    try:
        for relative in paths:
            item = capture_one(root_fd, relative)
            total += len(item.raw)
            require(
                total <= MAX_CAPTURED_BYTES,
                "complete capture exceeds byte bound",
                CaptureReject,
            )
            captured[relative] = item
        return captured
    except Exception:
        close_capture(captured)
        raise


def close_capture(captured: dict[str, CapturedFile]) -> None:
    for item in captured.values():
        try:
            os.close(item.descriptor)
        except OSError:
            pass


def verify_retained_captured_file(item: CapturedFile) -> None:
    before = os.fstat(item.descriptor)
    require(
        file_identity(before) == item.identity,
        f"retained descriptor drift: {item.relative}",
        CaptureReject,
    )
    os.lseek(item.descriptor, 0, os.SEEK_SET)
    replay = read_descriptor_once(
        item.descriptor,
        before.st_size,
        item.relative,
    )
    os.lseek(item.descriptor, 0, os.SEEK_SET)
    require(
        replay == item.raw
        and hashlib.sha256(replay).hexdigest() == item.sha256
        and file_identity(os.fstat(item.descriptor)) == item.identity,
        f"retained descriptor bytes changed: {item.relative}",
        CaptureReject,
    )


def verify_capture_pair(
    root_fd: int,
    paths: tuple[str, ...],
    first: dict[str, CapturedFile],
    second: dict[str, CapturedFile],
) -> None:
    for relative in paths:
        left = first[relative]
        right = second[relative]
        require(
            left.identity == right.identity and left.raw == right.raw,
            f"two-read complete-set instability: {relative}",
            CaptureReject,
        )
        verify_retained_captured_file(left)
        replay_fd = open_relative_no_follow(root_fd, relative)
        try:
            require(
                file_identity(os.fstat(replay_fd)) == left.identity,
                f"path identity no longer names retained file: {relative}",
                CaptureReject,
            )
        finally:
            os.close(replay_fd)


def open_repository_root(root: Path) -> int:
    try:
        return os.open(
            root,
            os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
        )
    except OSError as error:
        raise CaptureReject(f"repository root open failed: {error.strerror}") from error


def kill_and_reap_process_group(process: subprocess.Popen[bytes]) -> None:
    """Kill the resolver's complete session and reap its direct child."""

    kill_error: OSError | None = None
    try:
        os.killpg(process.pid, signal.SIGKILL)
    except ProcessLookupError:
        pass
    except OSError as error:
        kill_error = error
    try:
        process.wait(timeout=1)
    except subprocess.TimeoutExpired as error:
        try:
            process.kill()
        except ProcessLookupError:
            pass
        try:
            process.wait(timeout=1)
        except subprocess.TimeoutExpired as second_error:
            raise CaptureReject(
                "REAP_BOUND_EXCEEDED: Git resolver leader was not reaped"
            ) from second_error
        raise CaptureReject(
            "REAP_BOUND_EXCEEDED: Git resolver exceeded the first reap bound"
        ) from error
    if kill_error is not None:
        raise CaptureReject(
            f"Git resolver process-group kill failed: {kill_error.strerror}"
        ) from kill_error
    deadline = time.monotonic() + 1
    while True:
        try:
            os.killpg(process.pid, 0)
        except ProcessLookupError:
            break
        except OSError as error:
            raise CaptureReject(
                f"Git resolver process-group probe failed: {error.strerror}"
            ) from error
        if time.monotonic() >= deadline:
            raise CaptureReject("Git resolver process group survived cancellation")
        time.sleep(0.005)


def reject_bounded_process(
    process: subprocess.Popen[bytes],
    reason: str,
) -> None:
    try:
        kill_and_reap_process_group(process)
    finally:
        if process.stdout is not None and not process.stdout.closed:
            process.stdout.close()
    raise CaptureReject(reason)


def bounded_process_stdout(
    process: subprocess.Popen[bytes],
    *,
    limit: int,
    timeout_seconds: float,
) -> bytes:
    require(process.stdout is not None, "Git resolver stdout pipe absent", CaptureReject)
    descriptor = process.stdout.fileno()
    try:
        os.set_blocking(descriptor, False)
        deadline = time.monotonic() + timeout_seconds
        output = bytearray()
        while True:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                reject_bounded_process(
                    process,
                    "Git HEAD resolution exceeded its time bound",
                )
            readable, _, _ = select.select([descriptor], [], [], remaining)
            if not readable:
                continue
            chunk = os.read(descriptor, limit + 1 - len(output))
            if not chunk:
                break
            output.extend(chunk)
            if len(output) > limit:
                reject_bounded_process(
                    process,
                    "Git HEAD output exceeded its byte bound",
                )
    except OSError as error:
        try:
            kill_and_reap_process_group(process)
        finally:
            if not process.stdout.closed:
                process.stdout.close()
        raise CaptureReject(f"Git HEAD capture failed: {error.strerror}") from error
    try:
        process.wait(timeout=max(0.001, deadline - time.monotonic()))
    except subprocess.TimeoutExpired as error:
        try:
            kill_and_reap_process_group(process)
        finally:
            if not process.stdout.closed:
                process.stdout.close()
        raise CaptureReject("Git HEAD resolution exceeded its time bound") from error
    process.stdout.close()
    return bytes(output)


def open_git_metadata_anchor(root_fd: int) -> int:
    try:
        git_directory = os.open(
            ".git",
            os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
            dir_fd=root_fd,
        )
    except OSError as error:
        raise CaptureReject(
            f"in-root no-follow Git metadata anchor unavailable: {error.strerror}"
        ) from error
    try:
        metadata = os.fstat(git_directory)
        require(
            stat.S_ISDIR(metadata.st_mode)
            and metadata.st_uid == os.getuid()
            and stat.S_IMODE(metadata.st_mode) & 0o022 == 0,
            "Git metadata anchor is not a current-user non-writable directory",
            CaptureReject,
        )
        return git_directory
    except Exception:
        os.close(git_directory)
        raise


def open_relative_no_follow_optional(root_fd: int, relative: str) -> int | None:
    parts = validate_relative_path(relative)
    directory = os.dup(root_fd)
    try:
        for part in parts[:-1]:
            try:
                next_directory = os.open(
                    part,
                    os.O_RDONLY
                    | os.O_CLOEXEC
                    | os.O_DIRECTORY
                    | os.O_NOFOLLOW,
                    dir_fd=directory,
                )
            except FileNotFoundError:
                return None
            os.close(directory)
            directory = next_directory
        try:
            return os.open(
                parts[-1],
                os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK,
                dir_fd=directory,
            )
        except FileNotFoundError:
            return None
    except OSError as error:
        raise CaptureReject(
            f"no-follow metadata open failed for {relative}: {error.strerror}"
        ) from error
    finally:
        os.close(directory)


def require_git_metadata_absent(git_directory: int, relative: str) -> None:
    descriptor = open_relative_no_follow_optional(git_directory, relative)
    if descriptor is None:
        return
    os.close(descriptor)
    raise CaptureReject(f"forbidden external Git metadata authority: {relative}")


def validate_git_config_authority(raw: bytes) -> None:
    require(
        0 < len(raw) <= GIT_METADATA_MAX_CONFIG_BYTES,
        "Git local config exceeds its byte bound",
        CaptureReject,
    )
    text = validate_text_framing(".git/config", raw)
    section = ""
    subsection: str | None = None
    seen: set[tuple[str, str | None, str]] = set()
    for line_number, source_line in enumerate(text.splitlines(), 1):
        stripped = source_line.strip()
        if not stripped or stripped.startswith(("#", ";")):
            continue
        require(
            not source_line.endswith("\\"),
            f"Git config continuation forbidden at line {line_number}",
            CaptureReject,
        )
        if stripped.startswith("["):
            match = re.fullmatch(
                r'\[([A-Za-z0-9.-]+)(?:\s+"([^"\\]*)")?\]',
                stripped,
            )
            require(
                match is not None,
                f"Git config section framing rejected at line {line_number}",
                CaptureReject,
            )
            section = match.group(1).lower()
            subsection = match.group(2)
            require(
                section in {"core", "extensions", "remote", "branch"},
                f"Git local config section is outside closed grammar: {section}",
                CaptureReject,
            )
            continue
        require(
            bool(section),
            f"Git config key outside a section at line {line_number}",
            CaptureReject,
        )
        key_match = re.match(r"([A-Za-z][A-Za-z0-9-]*)", stripped)
        require(
            key_match is not None,
            f"Git config key framing rejected at line {line_number}",
            CaptureReject,
        )
        key = key_match.group(1).lower()
        remainder = stripped[key_match.end() :].strip()
        require(
            remainder.startswith("=") and bool(remainder[1:].strip()),
            f"Git config value framing rejected: {section}.{key}",
            CaptureReject,
        )
        value = remainder[1:].strip()
        identity = (section, subsection, key)
        require(
            identity not in seen,
            f"duplicate Git config authority: {section}.{key}",
            CaptureReject,
        )
        seen.add(identity)
        if section == "core":
            require(subsection is None, "core subsection forbidden", CaptureReject)
            allowed = {
                "repositoryformatversion": {"0", "1"},
                "filemode": {"true", "false"},
                "bare": {"false"},
                "logallrefupdates": {"true", "false"},
            }
            require(
                key in allowed and value.lower() in allowed[key],
                f"core Git config is outside closed grammar: {key}",
                CaptureReject,
            )
        elif section == "extensions":
            require(
                subsection is None
                and key == "objectformat"
                and value == "sha256",
                "Git extensions config is outside SHA-256 object-format grammar",
                CaptureReject,
            )
        elif section == "remote":
            require(
                isinstance(subsection, str)
                and re.fullmatch(r"[A-Za-z0-9._-]+", subsection) is not None,
                "Git remote subsection is not inert/canonical",
                CaptureReject,
            )
            if key == "url":
                require(
                    re.fullmatch(r"https://[!-~]+", value) is not None,
                    "Git remote URL is outside the inert HTTPS grammar",
                    CaptureReject,
                )
            elif key == "fetch":
                require(
                    value
                    == f"+refs/heads/*:refs/remotes/{subsection}/*",
                    "Git remote fetch refspec is outside the inert grammar",
                    CaptureReject,
                )
            else:
                raise CaptureReject(
                    f"Git remote config key is outside closed grammar: {key}"
                )
        else:
            require(
                section == "branch"
                and isinstance(subsection, str)
                and re.fullmatch(r"[A-Za-z0-9._/-]+", subsection) is not None,
                "Git branch subsection is not canonical",
                CaptureReject,
            )
            if key == "remote":
                require(
                    re.fullmatch(r"[A-Za-z0-9._-]+", value) is not None,
                    "Git branch remote is outside inert grammar",
                    CaptureReject,
                )
            elif key == "merge":
                validate_git_ref_name(value)
            elif key == "vscode-merge-base":
                require(
                    re.fullmatch(
                        r"(?:refs/remotes/)?[A-Za-z0-9._-]+/[A-Za-z0-9._/-]+",
                        value,
                    )
                    is not None,
                    "Git vscode merge base is outside inert ref grammar",
                    CaptureReject,
                )
            else:
                raise CaptureReject(
                    f"Git branch config key is outside closed grammar: {key}"
                )


def validate_git_ref_name(relative: str) -> None:
    require(
        re.fullmatch(r"refs/(heads|tags)/[A-Za-z0-9][A-Za-z0-9._/-]*", relative)
        is not None
        and "//" not in relative
        and ".." not in relative
        and "@{" not in relative
        and not relative.endswith(("/", ".", ".lock")),
        "Git HEAD names a ref outside the closed supported layout",
        CaptureReject,
    )
    validate_relative_path(relative)


def parse_exact_git_oid(raw: bytes, label: str) -> str:
    require(
        len(raw) <= GIT_METADATA_MAX_REF_BYTES
        and re.fullmatch(rb"(?:[0-9a-f]{40}|[0-9a-f]{64})\n", raw) is not None,
        f"{label} is not one algorithm-sized lowercase object ID",
        CaptureReject,
    )
    return raw[:-1].decode("ascii")


def packed_ref_oid(raw: bytes, ref_name: str) -> str:
    require(
        len(raw) <= GIT_METADATA_MAX_PACKED_REFS_BYTES,
        "packed-refs exceeds its byte bound",
        CaptureReject,
    )
    text = validate_text_framing(".git/packed-refs", raw)
    matches: list[str] = []
    for line in text.splitlines():
        if not line or line.startswith(("#", "^")):
            continue
        match = re.fullmatch(r"([0-9a-f]{40}|[0-9a-f]{64}) ([!-~]+)", line)
        require(match is not None, "packed-refs row framing rejected", CaptureReject)
        if match.group(2) == ref_name:
            matches.append(match.group(1))
    require(
        len(matches) == 1,
        "Git symbolic HEAD has no unique local loose/packed ref",
        CaptureReject,
    )
    return matches[0]


def metadata_tree_identities(
    git_directory: int,
    relative: str,
    *,
    depth: int = 0,
) -> tuple[tuple[str, FileIdentity], ...]:
    require(depth <= 2, "Git metadata tree exceeds depth bound", CaptureReject)
    descriptor = open_relative_no_follow_optional(git_directory, relative)
    if descriptor is None:
        return ()
    rows: list[tuple[str, FileIdentity]] = []
    try:
        info = os.fstat(descriptor)
        require(
            stat.S_ISDIR(info.st_mode)
            and info.st_uid == os.getuid()
            and stat.S_IMODE(info.st_mode) & 0o022 == 0,
            f"Git metadata directory is not local/no-follow: {relative}",
            CaptureReject,
        )
        rows.append((relative, file_identity(info)))
        names = sorted(os.listdir(descriptor))
        require(
            len(names) <= GIT_METADATA_MAX_INDEX_ENTRIES,
            f"Git metadata directory exceeds entry bound: {relative}",
            CaptureReject,
        )
        for name in names:
            require(
                name not in {"", ".", ".."} and "/" not in name,
                "Git metadata directory contains a noncanonical entry",
                CaptureReject,
            )
            child_relative = f"{relative}/{name}"
            child = os.open(
                name,
                os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK,
                dir_fd=descriptor,
            )
            try:
                child_info = os.fstat(child)
            finally:
                os.close(child)
            require(
                child_info.st_uid == os.getuid()
                and stat.S_IMODE(child_info.st_mode) & 0o022 == 0,
                f"Git metadata entry is not current-user non-writable: {child_relative}",
                CaptureReject,
            )
            if stat.S_ISDIR(child_info.st_mode):
                rows.extend(
                    metadata_tree_identities(
                        git_directory,
                        child_relative,
                        depth=depth + 1,
                    )
                )
            else:
                require(
                    stat.S_ISREG(child_info.st_mode)
                    and child_info.st_nlink == 1,
                    f"Git metadata entry is not regular: {child_relative}",
                    CaptureReject,
                )
                rows.append((child_relative, file_identity(child_info)))
        return tuple(rows)
    finally:
        os.close(descriptor)


def capture_git_metadata_authority(git_directory: int) -> GitMetadataAuthority:
    require_git_metadata_absent(git_directory, "commondir")
    require_git_metadata_absent(git_directory, "objects/info/alternates")
    require_git_metadata_absent(git_directory, "objects/info/http-alternates")
    discovery_paths = ("HEAD", "config")
    discovery_capture = capture_p31_v3_input_pair(
        git_directory,
        discovery_paths,
    )
    first: dict[str, CapturedFile] = {}
    second: dict[str, CapturedFile] = {}
    try:
        discovery = discovery_capture.raw
        validate_git_config_authority(discovery["config"])
        head_raw = discovery["HEAD"]
        require(
            len(head_raw) <= GIT_METADATA_MAX_REF_BYTES,
            "Git HEAD exceeds its byte bound",
            CaptureReject,
        )
        if head_raw.startswith(b"ref: "):
            try:
                ref_name = head_raw[5:-1].decode("ascii", "strict")
            except UnicodeError as error:
                raise CaptureReject("Git symbolic HEAD is not ASCII") from error
            require(
                head_raw.endswith(b"\n") and head_raw.count(b"\n") == 1,
                "Git symbolic HEAD framing rejected",
                CaptureReject,
            )
            validate_git_ref_name(ref_name)
            ref_descriptor = open_relative_no_follow_optional(
                git_directory,
                ref_name,
            )
            if ref_descriptor is None:
                paths = tuple(sorted(("HEAD", "config", "packed-refs")))
            else:
                os.close(ref_descriptor)
                paths = tuple(sorted(("HEAD", "config", ref_name)))
        else:
            ref_name = ""
            paths = discovery_paths
        first = capture_set(git_directory, paths)
        second = capture_set(git_directory, paths)
        verify_capture_pair(git_directory, paths, first, second)
        for relative in discovery_paths:
            retained = discovery_capture.retained[relative]
            require(
                retained.identity == first[relative].identity
                and retained.raw == first[relative].raw
                and file_identity(os.fstat(retained.descriptor))
                == retained.identity,
                "Git metadata changed during authority discovery",
                CaptureReject,
            )
        validate_git_config_authority(first["config"].raw)
        if ref_name:
            expected_oid = (
                parse_exact_git_oid(first[ref_name].raw, "Git loose HEAD ref")
                if ref_name in first
                else packed_ref_oid(first["packed-refs"].raw, ref_name)
            )
        else:
            expected_oid = parse_exact_git_oid(first["HEAD"].raw, "Git detached HEAD")
        loose_relative = f"objects/{expected_oid[:2]}/{expected_oid[2:]}"
        loose = open_relative_no_follow_optional(git_directory, loose_relative)
        if loose is not None:
            try:
                loose_info = os.fstat(loose)
                require(
                    stat.S_ISREG(loose_info.st_mode)
                    and loose_info.st_uid == os.getuid()
                    and loose_info.st_nlink == 1
                    and stat.S_IMODE(loose_info.st_mode) & 0o022 == 0,
                    "Git HEAD loose object is not local/no-follow",
                    CaptureReject,
                )
                metadata = ((loose_relative, file_identity(loose_info)),)
            finally:
                os.close(loose)
        else:
            metadata = metadata_tree_identities(git_directory, "objects/pack")
            require(
                len(metadata) > 1,
                "Git HEAD object is absent from the closed local object layout",
                CaptureReject,
            )
        metadata += metadata_tree_identities(git_directory, "objects/info")
        retained = first
        first = {}
        return GitMetadataAuthority(
            paths=paths,
            captured=retained,
            expected_oid=expected_oid,
            metadata_identities=tuple(sorted(metadata)),
        )
    finally:
        close_capture(second)
        close_capture(first)
        discovery_capture.close()


def verify_git_metadata_authority(
    git_directory: int,
    authority: GitMetadataAuthority,
) -> None:
    require_git_metadata_absent(git_directory, "commondir")
    require_git_metadata_absent(git_directory, "objects/info/alternates")
    require_git_metadata_absent(git_directory, "objects/info/http-alternates")
    replay: dict[str, CapturedFile] = {}
    try:
        replay = capture_set(git_directory, authority.paths)
        verify_capture_pair(
            git_directory,
            authority.paths,
            authority.captured,
            replay,
        )
        validate_git_config_authority(replay["config"].raw)
        expected_oid = authority.expected_oid
        loose_relative = f"objects/{expected_oid[:2]}/{expected_oid[2:]}"
        loose = open_relative_no_follow_optional(git_directory, loose_relative)
        if loose is not None:
            try:
                current = ((loose_relative, file_identity(os.fstat(loose))),)
            finally:
                os.close(loose)
        else:
            current = metadata_tree_identities(git_directory, "objects/pack")
        current += metadata_tree_identities(git_directory, "objects/info")
        require(
            tuple(sorted(current)) == authority.metadata_identities,
            "Git object metadata changed across identity resolution",
            CaptureReject,
        )
    finally:
        close_capture(replay)


def resolve_repository_head(root_fd: int) -> str:
    """Resolve one verified commit ID without trusting handoff-provided bytes."""

    git_directory = open_git_metadata_anchor(root_fd)
    identity: RepositoryIdentity | None = None
    try:
        identity = resolve_repository_identity_from_anchor(root_fd, git_directory)
        return identity.oid
    finally:
        if identity is not None:
            identity.close()
        os.close(git_directory)


def resolve_repository_head_from_anchor(root_fd: int, git_directory: int) -> str:
    """Compatibility projection of the algorithm-sized repository identity."""

    identity = resolve_repository_identity_from_anchor(root_fd, git_directory)
    try:
        return identity.oid
    finally:
        identity.close()


def open_retained_git_executable() -> tuple[int, GitExecutableAuthority]:
    try:
        descriptor = os.open(
            GIT_EXECUTABLE,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW,
        )
    except OSError as error:
        raise CaptureReject(f"Git resolver unavailable: {error.strerror}") from error
    try:
        before = os.fstat(descriptor)
        identity = file_identity(before)
        require(
            stat.S_ISREG(before.st_mode)
            and before.st_uid in {0, os.getuid()}
            and before.st_nlink == 1
            and (
                (
                    before.st_uid == 0
                    and stat.S_IMODE(before.st_mode) & 0o022 == 0
                )
                or (
                    before.st_uid == os.getuid()
                    and stat.S_IMODE(before.st_mode) & 0o222 == 0
                )
            )
            and stat.S_IMODE(before.st_mode) & 0o111 != 0
            and 0 < before.st_size <= GIT_EXECUTABLE_MAX_BYTES,
            "Git resolver is not a retained non-writable executable file",
            CaptureReject,
        )
        raw = read_descriptor_once(descriptor, before.st_size, GIT_EXECUTABLE)
        require(
            raw.startswith(b"\x7fELF"),
            "Git resolver is not the supported ELF executable layout",
            CaptureReject,
        )
        os.lseek(descriptor, 0, os.SEEK_SET)
        retained_path = f"/proc/self/fd/{descriptor}"
        try:
            version_process = subprocess.Popen(
                (retained_path, "--version"),
                cwd="/",
                env=GIT_HEAD_ENVIRONMENT,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                pass_fds=(descriptor,),
                start_new_session=True,
            )
        except OSError as error:
            raise CaptureReject(
                f"retained Git version resolver launch failed: {error.strerror}"
            ) from error
        version_raw = bounded_process_stdout(
            version_process,
            limit=GIT_VERSION_MAX_OUTPUT_BYTES,
            timeout_seconds=GIT_HEAD_TIMEOUT_SECONDS,
        )
        require(
            version_process.returncode == 0
            and re.fullmatch(rb"git version [0-9]+(?:\.[0-9]+){1,3}\n", version_raw)
            is not None,
            "retained Git version output is not exact",
            CaptureReject,
        )
        require(
            file_identity(os.fstat(descriptor)) == identity,
            "retained Git executable identity changed during version capture",
            CaptureReject,
        )
        return (
            descriptor,
            GitExecutableAuthority(
                path=GIT_EXECUTABLE,
                sha256=hashlib.sha256(raw).hexdigest(),
                bytes=len(raw),
                version=version_raw[:-1].decode("ascii"),
                identity=identity,
            ),
        )
    except Exception:
        os.close(descriptor)
        raise


def _resolve_repository_identity_from_anchor(
    root_fd: int,
    git_directory: int,
) -> RepositoryIdentity:
    """Resolve object format and HEAD commit through retained descriptors.

    The resolver has no inherited environment, no permitted transport, no
    credential helper, no lazy object fetch and a bounded process-group
    lifetime.  SHA-1 and SHA-256 repositories are accepted only with the
    algorithm-sized lowercase object ID emitted by the same invocation.
    """

    executable_fd, executable_authority = open_retained_git_executable()
    metadata_authority: GitMetadataAuthority | None = None
    try:
        metadata_authority = capture_git_metadata_authority(git_directory)
        command = (
            f"/proc/self/fd/{executable_fd}",
            "--no-pager",
            "--no-replace-objects",
            "-c",
            "safe.directory=*",
            "-c",
            "protocol.allow=never",
            "-c",
            "credential.helper=",
            "-c",
            "core.fsmonitor=false",
            "-c",
            "maintenance.auto=false",
            "-c",
            "gc.auto=0",
            f"--git-dir=/proc/self/fd/{git_directory}",
            f"--work-tree=/proc/self/fd/{root_fd}",
            "rev-parse",
            "--show-object-format",
            "--verify",
            "--end-of-options",
            "HEAD^{commit}",
        )
        try:
            process = subprocess.Popen(
                command,
                cwd="/",
                env=GIT_HEAD_ENVIRONMENT,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                pass_fds=(root_fd, git_directory, executable_fd),
                start_new_session=True,
            )
        except OSError as error:
            raise CaptureReject(
                f"Git resolver launch failed: {error.strerror}"
            ) from error
        stdout = bounded_process_stdout(
            process,
            limit=GIT_HEAD_MAX_OUTPUT_BYTES,
            timeout_seconds=GIT_HEAD_TIMEOUT_SECONDS,
        )
        verify_git_metadata_authority(git_directory, metadata_authority)
        require(
            file_identity(os.fstat(executable_fd))
            == executable_authority.identity,
            "retained Git executable changed during identity resolution",
            CaptureReject,
        )
        match = re.fullmatch(rb"(sha1|sha256)\n([0-9a-f]+)\n", stdout)
        require(
            process.returncode == 0
            and len(stdout) <= GIT_HEAD_MAX_OUTPUT_BYTES
            and match is not None,
            "Git identity did not resolve to one exact format/OID pair",
            CaptureReject,
        )
        object_format = match.group(1).decode("ascii")
        oid = match.group(2).decode("ascii")
        expected_digits = {"sha1": 40, "sha256": 64}[object_format]
        require(
            len(oid) == expected_digits
            and oid == metadata_authority.expected_oid,
            "Git object ID does not match retained local HEAD/ref authority",
            CaptureReject,
        )
        identity = RepositoryIdentity(
            object_format=object_format,
            oid=oid,
            resolver_executable=executable_authority,
            executable_descriptor=executable_fd,
            metadata_authority=metadata_authority,
        )
        executable_fd = -1
        metadata_authority = None
        return identity
    finally:
        if metadata_authority is not None:
            close_capture(metadata_authority.captured)
        if executable_fd >= 0:
            os.close(executable_fd)


def resolve_repository_identity_from_anchor(
    root_fd: int,
    git_directory: int,
) -> RepositoryIdentity:
    """Return one live typed repository-identity lease or fail closed."""

    try:
        return _resolve_repository_identity_from_anchor(root_fd, git_directory)
    except P31AuthorityReject:
        raise
    except (CaptureReject, FramingReject, OSError) as error:
        raise P31AuthorityReject(
            "repository identity authority rejected: "
            f"{type(error).__name__}: {error}"
        ) from error


def capture_repository(
    root_fd: int,
    paths: tuple[str, ...],
) -> tuple[dict[str, bytes], str]:
    first: dict[str, CapturedFile] = {}
    second: dict[str, CapturedFile] = {}
    try:
        first = capture_set(root_fd, paths)
        second = capture_set(root_fd, paths)
        verify_capture_pair(root_fd, paths, first, second)
        preimage = bytearray(CAUSAL_DIGEST_DOMAIN)
        for relative in paths:
            item = first[relative]
            preimage.extend(relative.encode("utf-8"))
            preimage.append(0)
            preimage.extend(bytes.fromhex(item.sha256))
            preimage.extend(struct.pack(">Q", len(item.raw)))
        return (
            {relative: first[relative].raw for relative in paths},
            hashlib.sha256(preimage).hexdigest(),
        )
    except OSError as error:
        raise CaptureReject(f"identity replay failed: {error.strerror}") from error
    finally:
        close_capture(second)
        close_capture(first)


def relative_for(path: Path) -> str:
    try:
        return path.relative_to(ROOT).as_posix()
    except ValueError as error:
        raise CaptureReject(f"path escapes repository root: {path}") from error


def raw_for(path: Path) -> bytes:
    relative = relative_for(path)
    require(relative in CAPTURED_BYTES, f"uncaptured authority: {relative}", CaptureReject)
    return CAPTURED_BYTES[relative]


def reject_duplicate_pairs(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    value: dict[str, Any] = {}
    for key, item in pairs:
        if key in value:
            raise FramingReject(f"duplicate JSON key: {key}")
        value[key] = item
    return value


def strict_json_loads(raw: str) -> Any:
    try:
        return json.loads(raw, object_pairs_hook=reject_duplicate_pairs)
    except FramingReject:
        raise
    except (json.JSONDecodeError, UnicodeError) as error:
        raise FramingReject(f"invalid strict JSON: {error}") from error


def load(path: Path) -> dict[str, Any]:
    value = strict_json_loads(validate_text_framing(relative_for(path), raw_for(path)))
    require(isinstance(value, dict), f"{path} is not a JSON object")
    return value


def sha(path: Path) -> str:
    return hashlib.sha256(raw_for(path)).hexdigest()


def require(
    condition: bool,
    message: str,
    reject: type[P74Reject] = SemanticContractReject,
) -> None:
    if not condition:
        raise reject(message)


def apply_exact_draft202012(
    schema: dict[str, Any],
    instance: dict[str, Any],
) -> int:
    identity = load(SCHEMA_ENGINE_IDENTITY)
    expected_keys = {
        "schema",
        "schema_version",
        "engine_id",
        "implementation_path",
        "implementation_bytes",
        "implementation_sha256",
        "dialect",
        "keyword_profile_id",
        "keywords",
        "external_reference_resolution",
        "network",
        "max_schema_depth",
        "max_evaluation_steps",
        "result_scope",
        "decision_id",
        "decision_authority",
    }
    require(
        set(identity) == expected_keys,
        "schema-engine identity has open or missing fields",
        SchemaReject,
    )
    engine_raw = raw_for(SCHEMA_ENGINE)
    require(
        identity["schema"] == "tetra.actor.remote-semantic-ir-schema-engine.v1"
        and identity["schema_version"] == 1
        and identity["engine_id"] == "tetra.p74.exact-draft2020-12-engine.v1"
        and identity["implementation_path"] == relative_for(SCHEMA_ENGINE)
        and identity["implementation_bytes"] == len(engine_raw)
        and identity["implementation_sha256"]
        == hashlib.sha256(engine_raw).hexdigest()
        and identity["dialect"]
        == "https://json-schema.org/draft/2020-12/schema"
        and identity["keyword_profile_id"]
        == "tetra.p74.draft2020-12-keyword-profile.v1"
        and identity["external_reference_resolution"] == "FORBIDDEN"
        and identity["network"] == "FORBIDDEN"
        and identity["max_schema_depth"] == 64
        and identity["max_evaluation_steps"] == 2_000_000
        and identity["result_scope"] == "STRUCTURAL_BASELINE_NONPROMOTABLE"
        and identity["decision_id"] == "P157-P74-CURRENT-AUTHORITY-VERIFIER-V2",
        "schema-engine implementation identity drift",
        SchemaReject,
    )
    namespace: dict[str, Any] = {
        "__builtins__": __builtins__,
        "__file__": str(SCHEMA_ENGINE),
        "__name__": "tetra_p74_captured_schema_engine_v1",
    }
    try:
        exec(
            compile(engine_raw, str(SCHEMA_ENGINE), "exec", dont_inherit=True),
            namespace,
        )
    except Exception as error:
        raise HarnessReject("captured schema engine failed to load") from error
    require(
        namespace.get("ENGINE_ID") == identity["engine_id"]
        and namespace.get("DIALECT") == identity["dialect"]
        and namespace.get("KEYWORD_PROFILE_ID") == identity["keyword_profile_id"]
        and namespace.get("MAX_SCHEMA_DEPTH") == identity["max_schema_depth"]
        and namespace.get("MAX_EVALUATION_STEPS")
        == identity["max_evaluation_steps"]
        and sorted(namespace.get("_KEYWORDS", ())) == identity["keywords"],
        "loaded schema engine differs from pinned profile",
        SchemaReject,
    )
    validator = namespace.get("validate_schema_and_instance")
    rejection = namespace.get("Draft202012Reject")
    require(
        callable(validator) and isinstance(rejection, type),
        "captured schema engine exports are incomplete",
        SchemaReject,
    )
    try:
        steps = validator(schema, instance)
    except rejection as error:
        raise SchemaReject(f"Draft 2020-12 rejection: {error}") from error
    except Exception as error:
        raise HarnessReject("schema engine raised an untyped exception") from error
    require(
        isinstance(steps, int) and 0 < steps <= identity["max_evaluation_steps"],
        "schema engine emitted an invalid step count",
        SchemaReject,
    )
    return steps


def exact_string_token_set(
    registry: dict[str, Any],
    category: str,
) -> set[str]:
    rows = registry.get(category)
    require(
        isinstance(rows, list) and rows,
        f"missing rule category {category}",
        OpcodeContractReject,
    )
    tokens: set[str] = set()
    for index, row in enumerate(rows, 1):
        require(
            isinstance(row, dict)
            and set(row) == RULE_ROW_FIELDS,
            f"unclosed {category} registry row {index}",
            OpcodeContractReject,
        )
        token = row["token"]
        identifier = row["algorithm_id"]
        algorithm = row["algorithm"]
        ordered_inputs = row["ordered_inputs"]
        require(
            isinstance(token, str)
            and token
            and isinstance(identifier, int)
            and not isinstance(identifier, bool)
            and identifier == index
            and isinstance(algorithm, str)
            and re.fullmatch(r"[A-Z][A-Z0-9_]*", algorithm) is not None
            and isinstance(ordered_inputs, list)
            and ordered_inputs
            and all(isinstance(value, str) and value for value in ordered_inputs)
            and len(set(ordered_inputs)) == len(ordered_inputs)
            and row["success"] == "CONTINUE"
            and row["failure"] == "REJECT_BEFORE_ROOT",
            f"invalid {category} registry row {index}",
            OpcodeContractReject,
        )
        require(
            token not in tokens,
            f"duplicate {category} token {token}",
            OpcodeContractReject,
        )
        tokens.add(token)
    return tokens


def validate_complete_opcode_rows(opcodes: dict[str, Any]) -> dict[int, str]:
    rows = opcodes.get("opcodes")
    require(
        isinstance(rows, list) and len(rows) == 64,
        "opcode row count is not 64",
        OpcodeContractReject,
    )
    layouts = opcodes.get("immediate_layouts")
    require(
        isinstance(layouts, dict) and len(layouts) == 20,
        "immediate layout count is not 20",
        OpcodeContractReject,
    )
    immediate_by_id: dict[int, str] = {}
    for name, layout in layouts.items():
        require(
            isinstance(name, str)
            and isinstance(layout, dict)
            and set(layout) == {"id", "encoding", "fields", "constraints"},
            f"invalid immediate layout {name}",
            OpcodeContractReject,
        )
        identifier = layout["id"]
        require(
            isinstance(identifier, int)
            and not isinstance(identifier, bool)
            and identifier not in immediate_by_id,
            f"duplicate or invalid immediate id for {name}",
            OpcodeContractReject,
        )
        immediate_by_id[identifier] = name
    require(
        set(immediate_by_id) == set(range(20)),
        "immediate IDs are not dense 0..19",
        OpcodeContractReject,
    )

    registry = opcodes.get("validator_rule_registry")
    require(
        isinstance(registry, dict)
        and set(registry) == RULE_REGISTRY_FIELDS
        and registry.get("dispatch") == RULE_DISPATCH_V1,
        "validator rule registry is not exact",
        OpcodeContractReject,
    )
    categories = registry.get("categories")
    require(
        isinstance(categories, dict) and set(categories) == RULE_CATEGORY_NAMES,
        "validator rule category set is not exact",
        OpcodeContractReject,
    )
    category_tokens = {
        category: exact_string_token_set(categories, category)
        for category in sorted(RULE_CATEGORY_NAMES)
    }
    child_tokens = category_tokens["child_rule"]
    result_tokens = category_tokens["result_rule"]
    operand_tokens = category_tokens["operand_rule"]
    effect_tokens = category_tokens["effect_rule"]
    ownership_tokens = category_tokens["ownership_rule"]
    remote_tokens = category_tokens["remote_disposition"]
    definitions: dict[str, dict[str, Any]] = {}
    for name in (
        "child_rules",
        "result_rules",
        "operand_rules",
        "ownership_rules",
    ):
        value = opcodes.get(name)
        require(
            isinstance(value, dict),
            f"opcode {name} definition registry is not an object",
            OpcodeContractReject,
        )
        definitions[name] = value
    require(
        child_tokens == set(definitions["child_rules"])
        and result_tokens == set(definitions["result_rules"])
        and operand_tokens == set(definitions["operand_rules"])
        and ownership_tokens == set(definitions["ownership_rules"]),
        "opcode rule registry differs from rule definitions",
        OpcodeContractReject,
    )
    effect_rule = opcodes.get("effect_rule")
    require(
        effect_rule == EFFECT_RULE_V1
        and effect_tokens == {effect_rule.get("token")},
        "effect-rule registry is not exact",
        OpcodeContractReject,
    )
    effect_bits = opcodes.get("effect_bits")
    require(
        isinstance(effect_bits, dict)
        and effect_bits == EFFECT_BITS_V1
        and all(
            isinstance(value, int) and not isinstance(value, bool)
            for value in effect_bits.values()
        ),
        "effect-bit u32 name/value registry is not exact",
        OpcodeContractReject,
    )
    values = list(effect_bits.values())
    require(
        all(
            isinstance(value, int)
            and not isinstance(value, bool)
            and value > 0
            and value <= 0xFFFF_FFFF
            and value & (value - 1) == 0
            for value in values
        )
        and len(set(values)) == len(values),
        "effect-bit registry is not unique powers of two",
        OpcodeContractReject,
    )
    allowed_effects = 0
    for value in values:
        allowed_effects |= value
    ownership_modes = opcodes.get("ownership_modes")
    require(
        isinstance(ownership_modes, dict)
        and ownership_modes == OWNERSHIP_MODES_V1
        and all(
            isinstance(value, int) and not isinstance(value, bool)
            for value in ownership_modes.values()
        ),
        "ownership-mode registry is not exact",
        OpcodeContractReject,
    )

    names: set[str] = set()
    code_to_name: dict[int, str] = {}
    for index, row in enumerate(rows, 1):
        require(
            isinstance(row, dict),
            f"opcode row {index} is not an object",
            OpcodeContractReject,
        )
        require(
            set(row) == OPCODE_FIELDS,
            f"opcode row {index} does not have exactly fourteen fields",
            OpcodeContractReject,
        )
        code = row["code"]
        name = row["name"]
        require(
            isinstance(code, int)
            and not isinstance(code, bool)
            and code == index,
            f"opcode code is not dense at row {index}",
            OpcodeContractReject,
        )
        require(
            isinstance(name, str)
            and re.fullmatch(r"[A-Z][A-Z0-9_]*", name) is not None
            and name not in names,
            f"opcode name is invalid or duplicate at code {code}",
            OpcodeContractReject,
        )
        names.add(name)
        code_to_name[code] = name
        immediate = row["immediate"]
        immediate_id = row["immediate_id"]
        require(
            isinstance(immediate, str)
            and isinstance(immediate_id, int)
            and not isinstance(immediate_id, bool)
            and immediate_by_id.get(immediate_id) == immediate,
            f"opcode {code} immediate name/ID mismatch",
            OpcodeContractReject,
        )
        minimum = row["min_children"]
        maximum = row["max_children"]
        require(
            isinstance(minimum, int)
            and not isinstance(minimum, bool)
            and isinstance(maximum, int)
            and not isinstance(maximum, bool)
            and 0 <= minimum <= maximum <= 65_535,
            f"opcode {code} child bounds invalid",
            OpcodeContractReject,
        )
        child_rule = row["child_rule"]
        result_rule = row["result_rule"]
        operand_rule = row["operand_rule"]
        require(
            isinstance(child_rule, str) and child_rule in child_tokens,
            f"opcode {code} child rule unbound",
            OpcodeContractReject,
        )
        require(
            isinstance(result_rule, str) and result_rule in result_tokens,
            f"opcode {code} result rule unbound",
            OpcodeContractReject,
        )
        require(
            isinstance(operand_rule, str) and operand_rule in operand_tokens,
            f"opcode {code} operand rule unbound",
            OpcodeContractReject,
        )
        floor = row["effect_floor"]
        require(
            isinstance(floor, int)
            and not isinstance(floor, bool)
            and 0 <= floor <= 0xFFFF_FFFF
            and floor & ~allowed_effects == 0,
            f"opcode {code} effect floor invalid",
            OpcodeContractReject,
        )
        opcode_effect_rule = row["effect_rule"]
        require(
            isinstance(opcode_effect_rule, str)
            and opcode_effect_rule in effect_tokens,
            f"opcode {code} effect rule unbound",
            OpcodeContractReject,
        )
        ownership = row["ownership"]
        require(
            isinstance(ownership, list)
            and ownership
            and all(isinstance(value, str) for value in ownership)
            and len(set(ownership)) == len(ownership)
            and all(value in ownership_modes for value in ownership),
            f"opcode {code} ownership set invalid",
            OpcodeContractReject,
        )
        ownership_rule = row["ownership_rule"]
        require(
            isinstance(ownership_rule, str)
            and ownership_rule in ownership_tokens,
            f"opcode {code} ownership rule unbound",
            OpcodeContractReject,
        )
        remote = row["remote"]
        require(
            isinstance(remote, str) and remote in remote_tokens,
            f"opcode {code} remote disposition unbound",
            OpcodeContractReject,
        )
    return code_to_name


def require_exact_keys(
    value: Any,
    keys: set[str],
    label: str,
    reject: type[P74Reject] = P31AuthorityReject,
) -> dict[str, Any]:
    require(
        isinstance(value, dict) and set(value) == keys,
        f"{label} fields are not exact",
        reject,
    )
    return value


def require_sha256(value: Any, label: str) -> str:
    require(
        isinstance(value, str)
        and re.fullmatch(r"[0-9a-f]{64}", value) is not None,
        f"{label} is not one lowercase SHA-256",
        P31AuthorityReject,
    )
    return value


def p31_source_set_sha256(paths: Sequence[str]) -> str:
    preimage = bytearray(P31_V3_SOURCE_SET_DOMAIN)
    for relative in paths:
        preimage.extend(relative.encode("utf-8"))
        preimage.append(0)
    return hashlib.sha256(preimage).hexdigest()


def p31_manifest_sha256(
    paths: Sequence[str],
    captured_bytes: Mapping[str, bytes],
) -> str:
    preimage = bytearray(P31_V3_SOURCE_MANIFEST_DOMAIN)
    for relative in paths:
        raw = captured_bytes[relative]
        preimage.extend(relative.encode("utf-8"))
        preimage.append(0)
        preimage.extend(hashlib.sha256(raw).digest())
        preimage.extend(struct.pack(">Q", len(raw)))
    return hashlib.sha256(preimage).hexdigest()


def p31_input_manifest_sha256(
    paths: Sequence[str],
    captured_bytes: Mapping[str, bytes],
) -> str:
    preimage = bytearray(P31_V3_INPUT_MANIFEST_DOMAIN)
    for relative in paths:
        raw = captured_bytes[relative]
        preimage.extend(relative.encode("utf-8"))
        preimage.append(0)
        preimage.extend(hashlib.sha256(raw).digest())
        preimage.extend(struct.pack(">Q", len(raw)))
    return hashlib.sha256(preimage).hexdigest()


def p31_review_manifest_sha256(reviews: Sequence[Mapping[str, Any]]) -> str:
    preimage = bytearray(P31_V3_REVIEW_MANIFEST_DOMAIN)
    for review in reviews:
        preimage.extend(review["path"].encode("utf-8"))
        preimage.append(0)
        preimage.extend(bytes.fromhex(review["sha256"]))
        preimage.extend(review["reviewer_agent_id"].encode("ascii"))
        preimage.append(0)
        preimage.extend(review["role"].encode("ascii"))
        preimage.append(0)
        preimage.extend(review["authorship_evidence_kind"].encode("ascii"))
        preimage.append(0)
        preimage.extend(bytes.fromhex(review["reviewed_subject_sha256"]))
        preimage.extend(str(review["unresolved_findings"]["p0"]).encode("ascii"))
        preimage.append(0)
        preimage.extend(str(review["unresolved_findings"]["p1"]).encode("ascii"))
        preimage.append(0)
    return hashlib.sha256(preimage).hexdigest()


def p31_json_depth(value: Any, depth: int = 0) -> int:
    require(
        depth <= P31_V3_MAX_JCS_DEPTH,
        "P31 v3 JCS nesting exceeds its bound",
        P31AuthorityReject,
    )
    if isinstance(value, dict):
        require(
            all(isinstance(key, str) for key in value),
            "P31 v3 JCS object contains a non-string key",
            P31AuthorityReject,
        )
        return max(
            (p31_json_depth(item, depth + 1) for item in value.values()),
            default=depth,
        )
    if isinstance(value, list):
        return max(
            (p31_json_depth(item, depth + 1) for item in value),
            default=depth,
        )
    require(
        value is None
        or isinstance(value, (str, bool))
        or (isinstance(value, int) and not isinstance(value, bool)),
        "P31 v3 JCS subset forbids floating or foreign values",
        P31AuthorityReject,
    )
    if isinstance(value, str):
        require(
            all(0x20 <= ord(character) <= 0x7E for character in value),
            "P31 v3 JCS subset requires printable ASCII strings",
            P31AuthorityReject,
        )
    return depth


def p31_jcs_bytes(value: Any) -> bytes:
    p31_json_depth(value)
    try:
        encoded = json.dumps(
            value,
            ensure_ascii=False,
            allow_nan=False,
            separators=(",", ":"),
            sort_keys=True,
        ).encode("utf-8")
    except (TypeError, ValueError, UnicodeError) as error:
        raise P31AuthorityReject("P31 v3 JCS serialization failed") from error
    require(
        b"\n" not in encoded and b"\r" not in encoded and b"\0" not in encoded,
        "P31 v3 JCS payload is not one framed line",
        P31AuthorityReject,
    )
    return encoded


def render_p31_v3_markdown(attestation: Mapping[str, Any]) -> bytes:
    body = p31_jcs_bytes(dict(attestation))
    raw = (
        f"<!-- BEGIN {P31_V3_MARKER} -->\n```json\n".encode()
        + body
        + f"\n```\n<!-- END {P31_V3_MARKER} -->\n".encode()
    )
    require(
        len(raw) <= P31_V3_MAX_BYTES
        and raw.count(b"\n") <= P31_V3_MAX_LINES,
        "P31 v3 Markdown exceeds its resource bound",
        P31AuthorityReject,
    )
    return raw


def p31_reviewed_subject(
    authority: P31V3SourceAuthority,
    captured_bytes: Mapping[str, bytes],
) -> dict[str, str]:
    return {
        "schema": P31_V3_SCHEMA,
        "producer_sha256": hashlib.sha256(
            captured_bytes[P31_V3_PRODUCER_REL]
        ).hexdigest(),
        "renderer_sha256": hashlib.sha256(
            captured_bytes[P31_V3_RENDERER_REL]
        ).hexdigest(),
        "source_contract_sha256": authority.contract_sha256,
        "source_set_sha256": authority.source_set_sha256,
        "source_manifest_sha256": p31_manifest_sha256(
            authority.source_paths,
            captured_bytes,
        ),
    }


def _parse_p31_v3_review(
    *,
    relative: str,
    raw: bytes,
    authority: P31V3SourceAuthority,
    captured_bytes: Mapping[str, bytes],
) -> dict[str, Any]:
    validate_p31_review_path(relative)
    validate_text_framing(relative, raw)
    opener = f"<!-- BEGIN {P31_V3_REVIEW_MARKER} -->\n```json\n".encode()
    closer = f"\n```\n<!-- END {P31_V3_REVIEW_MARKER} -->\n".encode()
    require(
        raw.count(opener) == 1 and raw.count(closer) == 1,
        f"P31 review block is not unique: {relative}",
        P31AuthorityReject,
    )
    start = raw.index(opener) + len(opener)
    end = raw.index(closer, start)
    payload = raw[start:end]
    require(
        payload and b"\n" not in payload,
        f"P31 review block is not one JCS line: {relative}",
        P31AuthorityReject,
    )
    try:
        review = strict_json_loads(payload.decode("utf-8", "strict"))
    except UnicodeError as error:
        raise P31AuthorityReject(f"P31 review is not UTF-8: {relative}") from error
    require(
        isinstance(review, dict) and p31_jcs_bytes(review) == payload,
        f"P31 review payload is not canonical JCS: {relative}",
        P31AuthorityReject,
    )
    review = require_exact_keys(
        review,
        {
            "schema",
            "reviewer_agent_id",
            "role",
            "authorship_evidence_kind",
            "reviewed_subject",
            "verdict",
            "unresolved_findings",
            "authored_paths",
            "decision_authority",
        },
        f"P31 review {relative}",
    )
    reviewer = review["reviewer_agent_id"]
    require(
        isinstance(reviewer, str)
        and re.fullmatch(r"/root/p[0-9][A-Za-z0-9_/-]*", reviewer) is not None
        and reviewer not in P31_V3_FORBIDDEN_REVIEWER_IDS,
        f"P31 review has a root/author/invalid reviewer ID: {relative}",
        P31AuthorityReject,
    )
    require(
        review["schema"] == P31_V3_REVIEW_SCHEMA
        and review["role"] == P31_V3_REVIEW_ROLE
        and review["authorship_evidence_kind"]
        == P31_V3_REVIEW_AUTHORSHIP_EVIDENCE
        and review["reviewed_subject"]
        == p31_reviewed_subject(authority, captured_bytes)
        and review["verdict"] == "ACCEPT"
        and review["unresolved_findings"] == {"p0": 0, "p1": 0}
        and review["decision_authority"]
        == "user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra",
        f"P31 review subject/verdict authority mismatch: {relative}",
        P31AuthorityReject,
    )
    authored_paths = review["authored_paths"]
    require(
        isinstance(authored_paths, list)
        and 1 <= len(authored_paths) <= P31_V3_REVIEW_MAX_AUTHORED_PATHS
        and all(isinstance(path, str) for path in authored_paths)
        and authored_paths
        == sorted(authored_paths, key=lambda item: item.encode("utf-8"))
        and len(set(authored_paths)) == len(authored_paths)
        and relative in authored_paths,
        f"P31 review authored_paths is not sorted/unique/self-bound: {relative}",
        P31AuthorityReject,
    )
    for path in authored_paths:
        validate_relative_path(path)
    reviewed_authorities = {
        authority.contract_relative,
        P31_V3_PRODUCER_REL,
        P31_V3_RENDERER_REL,
        *authority.source_paths,
    }
    require(
        reviewed_authorities.isdisjoint(authored_paths),
        f"P31 reviewer authored a reviewed authority: {relative}",
        P31AuthorityReject,
    )
    return {
        "path": relative,
        "sha256": hashlib.sha256(raw).hexdigest(),
        "reviewer_agent_id": reviewer,
        "role": P31_V3_REVIEW_ROLE,
        "authorship_evidence_kind": P31_V3_REVIEW_AUTHORSHIP_EVIDENCE,
        "reviewed_subject_sha256": hashlib.sha256(
            p31_jcs_bytes(review["reviewed_subject"])
        ).hexdigest(),
        "unresolved_findings": dict(review["unresolved_findings"]),
    }


def parse_p31_v3_review(
    *,
    relative: str,
    raw: bytes,
    authority: P31V3SourceAuthority,
    captured_bytes: Mapping[str, bytes],
) -> dict[str, Any]:
    try:
        return _parse_p31_v3_review(
            relative=relative,
            raw=raw,
            authority=authority,
            captured_bytes=captured_bytes,
        )
    except P31AuthorityReject:
        raise
    except (CaptureReject, FramingReject, UnicodeError) as error:
        raise P31AuthorityReject(
            f"P31 review authority rejected: {type(error).__name__}: {error}"
        ) from error


def _parse_p31_v3_markdown(
    raw: bytes,
    authority: P31V3SourceAuthority,
) -> P31V3Document:
    """Parse one byte-exact P31 v3 document under persisted authority."""

    validate_text_framing(P31_HANDOFF_REL, raw)
    require(
        len(raw) <= P31_V3_MAX_BYTES
        and raw.count(b"\n") <= P31_V3_MAX_LINES,
        "P31 v3 document exceeds its resource bound",
        P31AuthorityReject,
    )
    opener = f"<!-- BEGIN {P31_V3_MARKER} -->\n```json\n".encode()
    closer = f"\n```\n<!-- END {P31_V3_MARKER} -->\n".encode()
    require(
        raw.count(opener) == 1
        and raw.count(closer) == 1
        and raw.startswith(opener)
        and raw.endswith(closer),
        "P31 v3 framing is not unique and exact",
        P31AuthorityReject,
    )
    payload = raw[len(opener) : -len(closer)]
    require(
        payload and b"\n" not in payload,
        "P31 v3 payload is not one JCS line",
        P31AuthorityReject,
    )
    try:
        value = strict_json_loads(payload.decode("utf-8", "strict"))
    except UnicodeError as error:
        raise P31AuthorityReject("P31 v3 payload is not UTF-8") from error
    require(
        isinstance(value, dict) and p31_jcs_bytes(value) == payload,
        "P31 v3 payload is not canonical JCS subset bytes",
        P31AuthorityReject,
    )
    validate_p31_v3_attestation_shape(value, authority)
    require(
        render_p31_v3_markdown(value) == raw,
        "P31 v3 whole-document deterministic rendering drift",
        P31AuthorityReject,
    )
    return P31V3Document(
        raw=raw,
        attestation=value,
        sha256=hashlib.sha256(raw).hexdigest(),
    )


def parse_p31_v3_markdown(
    raw: bytes,
    authority: P31V3SourceAuthority,
) -> P31V3Document:
    """Normalize all subordinate framing faults to the public P31 type."""

    try:
        return _parse_p31_v3_markdown(raw, authority)
    except P31AuthorityReject:
        raise
    except (CaptureReject, FramingReject, UnicodeError) as error:
        raise P31AuthorityReject(
            f"P31 handoff authority rejected: {type(error).__name__}: {error}"
        ) from error


def validate_bound_file_row(value: Any, label: str) -> dict[str, Any]:
    row = require_exact_keys(value, {"path", "sha256", "bytes"}, label)
    validate_relative_path(row["path"])
    require_sha256(row["sha256"], f"{label}.sha256")
    require(
        isinstance(row["bytes"], int)
        and not isinstance(row["bytes"], bool)
        and 0 < row["bytes"] <= MAX_ONE_FILE_BYTES,
        f"{label}.bytes is outside its bound",
        P31AuthorityReject,
    )
    return row


def validate_p31_v3_attestation_shape(
    value: Any,
    authority: P31V3SourceAuthority,
) -> None:
    top = require_exact_keys(
        value,
        {
            "schema",
            "status",
            "authority",
            "repository",
            "git_resolver",
            "producer",
            "renderer",
            "source_contract",
            "source_manifest",
            "input_capture",
            "review_manifest_sha256",
            "independent_reviews",
            "unresolved_findings",
            "write_scope_quiet",
            "gates",
            "invalidation",
            "outer_authority",
        },
        "P31 v3 attestation",
    )
    require(
        top["schema"] == P31_V3_SCHEMA
        and top["status"] == P31_V3_STATUS
        and top["authority"]
        == "user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra",
        "P31 v3 identity fields drift",
        P31AuthorityReject,
    )
    git_resolver = require_exact_keys(
        top["git_resolver"],
        {
            "path",
            "sha256",
            "bytes",
            "version",
            "identity",
            "identity_sha256",
            "resolver_migration_contract_path",
            "resolver_migration_contract_sha256",
            "provenance",
            "dynamic_dependency_trust",
        },
        "P31 v3 Git resolver",
    )
    resolver_identity = require_exact_keys(
        git_resolver["identity"],
        {"device", "inode", "mode", "uid", "gid", "links"},
        "P31 v3 Git resolver identity",
    )
    require_sha256(git_resolver["sha256"], "P31 v3 Git executable digest")
    require_sha256(
        git_resolver["identity_sha256"],
        "P31 v3 Git executable identity digest",
    )
    require_sha256(
        git_resolver["resolver_migration_contract_sha256"],
        "P31 v3 resolver migration contract digest",
    )
    require(
        git_resolver["path"] == GIT_EXECUTABLE
        and isinstance(git_resolver["bytes"], int)
        and not isinstance(git_resolver["bytes"], bool)
        and 0 < git_resolver["bytes"] <= GIT_EXECUTABLE_MAX_BYTES
        and isinstance(git_resolver["version"], str)
        and re.fullmatch(
            r"git version [0-9]+(?:\.[0-9]+){1,3}",
            git_resolver["version"],
        )
        is not None
        and all(
            isinstance(item, int) and not isinstance(item, bool) and item >= 0
            for item in resolver_identity.values()
        )
        and resolver_identity["links"] == 1
        and git_resolver["identity_sha256"]
        == hashlib.sha256(p31_jcs_bytes(resolver_identity)).hexdigest()
        and git_resolver["resolver_migration_contract_path"]
        == P31_V3_TOOLCHAIN_CAPSULE_REL
        and git_resolver["provenance"]
        == "HOST_OS_DYNAMIC_TRUST_CURRENT_GENERATION"
        and git_resolver["dynamic_dependency_trust"]
        == "OS_DYNAMIC_LOADER_AND_LIBRARIES_ENVIRONMENT_TRUST_BOUNDARY",
        "P31 v3 retained Git executable authority drift",
        P31AuthorityReject,
    )
    repository = require_exact_keys(
        top["repository"],
        {"object_format", "commit_oid"},
        "P31 v3 repository",
    )
    object_format = repository["object_format"]
    oid = repository["commit_oid"]
    digits = {"sha1": 40, "sha256": 64}
    require(
        isinstance(object_format, str)
        and object_format in digits
        and isinstance(oid, str)
        and re.fullmatch(r"[0-9a-f]+", oid) is not None
        and len(oid) == digits[object_format],
        "P31 v3 repository identity is not algorithm-sized",
        P31AuthorityReject,
    )
    producer = validate_bound_file_row(top["producer"], "P31 v3 producer")
    renderer = validate_bound_file_row(top["renderer"], "P31 v3 renderer")
    require(
        producer["path"] == P31_V3_PRODUCER_REL
        and renderer["path"] == P31_V3_RENDERER_REL,
        "P31 v3 executable owners drift",
        P31AuthorityReject,
    )
    source_contract = require_exact_keys(
        top["source_contract"],
        {"path", "sha256", "bytes", "source_count", "source_set_sha256"},
        "P31 v3 source contract",
    )
    validate_relative_path(source_contract["path"])
    require_sha256(source_contract["sha256"], "P31 v3 source contract digest")
    require_sha256(
        source_contract["source_set_sha256"],
        "P31 v3 source-set digest",
    )
    require(
        source_contract["path"] == authority.contract_relative
        and source_contract["sha256"] == authority.contract_sha256
        and isinstance(source_contract["bytes"], int)
        and not isinstance(source_contract["bytes"], bool)
        and source_contract["bytes"] == len(authority.raw)
        and source_contract["source_count"] == authority.source_count
        and source_contract["source_set_sha256"] == authority.source_set_sha256,
        "P31 v3 persisted source authority binding drift",
        P31AuthorityReject,
    )
    manifest = require_exact_keys(
        top["source_manifest"],
        {"capture_reads", "read1_sha256", "read2_sha256", "reads_equal", "rows"},
        "P31 v3 source manifest",
    )
    require_sha256(manifest["read1_sha256"], "P31 v3 manifest read1")
    require_sha256(manifest["read2_sha256"], "P31 v3 manifest read2")
    require(
        manifest["capture_reads"] == 2
        and manifest["reads_equal"] is True
        and manifest["read1_sha256"] == manifest["read2_sha256"]
        and isinstance(manifest["rows"], list)
        and len(manifest["rows"]) == authority.source_count,
        "P31 v3 two-capture manifest invariant drift",
        P31AuthorityReject,
    )
    row_paths = tuple(
        validate_bound_file_row(row, f"P31 v3 source row {index}")["path"]
        for index, row in enumerate(manifest["rows"])
    )
    require(
        row_paths == authority.source_paths,
        "P31 v3 source rows do not follow persisted ordered authority",
        P31AuthorityReject,
    )
    input_capture = require_exact_keys(
        top["input_capture"],
        {
            "domain",
            "input_count",
            "read1_sha256",
            "read2_sha256",
            "reads_equal",
            "lease_profile",
            "post_install_replay_required",
        },
        "P31 v3 complete input capture",
    )
    require_sha256(
        input_capture["read1_sha256"],
        "P31 v3 complete input capture read1",
    )
    require_sha256(
        input_capture["read2_sha256"],
        "P31 v3 complete input capture read2",
    )
    require(
        input_capture["domain"] == r"tetra.p31.input-manifest.v1\u0000"
        and input_capture["input_count"] == P31_V3_REQUIRED_INPUT_COUNT
        and input_capture["read1_sha256"]
        == input_capture["read2_sha256"]
        and input_capture["reads_equal"] is True
        and input_capture["lease_profile"]
        == "RETAIN_FDS_REHASH_PATH_INODE_V1"
        and input_capture["post_install_replay_required"] is True,
        "P31 v3 complete input capture invariant drift",
        P31AuthorityReject,
    )
    reviews = top["independent_reviews"]
    require(
        isinstance(reviews, list)
        and len(reviews) == P31_V3_REQUIRED_REVIEWS,
        "P31 v3 requires exactly two independent reviews",
        P31AuthorityReject,
    )
    review_paths: list[str] = []
    reviewer_ids: list[str] = []
    for index, review_value in enumerate(reviews):
        review = require_exact_keys(
            review_value,
            {
                "path",
                "sha256",
                "reviewer_agent_id",
                "role",
                "authorship_evidence_kind",
                "reviewed_subject_sha256",
                "unresolved_findings",
            },
            f"P31 v3 review {index}",
        )
        validate_p31_review_path(review["path"])
        require_sha256(review["sha256"], f"P31 v3 review {index} digest")
        require_sha256(
            review["reviewed_subject_sha256"],
            f"P31 v3 review {index} subject digest",
        )
        require(
            isinstance(review["reviewer_agent_id"], str)
            and re.fullmatch(
                r"/root/p[0-9][A-Za-z0-9_/-]*",
                review["reviewer_agent_id"],
            )
            is not None
            and review["reviewer_agent_id"] not in P31_V3_FORBIDDEN_REVIEWER_IDS
            and review["role"] == P31_V3_REVIEW_ROLE
            and review["authorship_evidence_kind"]
            == P31_V3_REVIEW_AUTHORSHIP_EVIDENCE
            and review["unresolved_findings"] == {"p0": 0, "p1": 0},
            f"P31 v3 review {index} identity/role drift",
            P31AuthorityReject,
        )
        review_paths.append(review["path"])
        reviewer_ids.append(review["reviewer_agent_id"])
    require(
        review_paths == sorted(review_paths, key=lambda item: item.encode("utf-8"))
        and len(set(review_paths)) == len(review_paths)
        and len(set(reviewer_ids)) == len(reviewer_ids)
        and p31_review_manifest_sha256(reviews)
        == require_sha256(
            top["review_manifest_sha256"],
            "P31 v3 review manifest",
        ),
        "P31 v3 review authority is not sorted, unique and bound",
        P31AuthorityReject,
    )
    require(
        top["unresolved_findings"] == {"p0": 0, "p1": 0}
        and top["write_scope_quiet"] is True
        and top["gates"]
        == {
            "entry_review_required": True,
            "global_digest_cascade_required": True,
            "graphify_update_required": True,
            "final_stable_claim": False,
        },
        "P31 v3 quiet/gate state is not fail-closed",
        P31AuthorityReject,
    )
    invalidation = require_exact_keys(
        top["invalidation"],
        {"domain", "ordered_inputs", "sha256"},
        "P31 v3 invalidation",
    )
    require_sha256(invalidation["sha256"], "P31 v3 invalidation digest")
    require(
        invalidation["domain"] == r"tetra.p31.invalidation-set.v1\u0000"
        and tuple(invalidation["ordered_inputs"]) == authority.invalidation_order,
        "P31 v3 invalidation descriptor drift",
        P31AuthorityReject,
    )
    require(
        top["outer_authority"]
        == {
            "receipt_path": authority.outer_receipt_path,
            "acceptance_review_path": authority.acceptance_review_path,
            "placement": "OUTER_AUTHORITY_ONLY",
        },
        "P31 v3 outer receipt ownership drift",
        P31AuthorityReject,
    )


def validate_p31_review_path(relative: Any) -> str:
    require(
        isinstance(relative, str),
        "P31 v3 review path is not a string",
        P31AuthorityReject,
    )
    validate_relative_path(relative)
    allowed = (
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/",
        ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/",
    )
    forbidden = {P31_HANDOFF_REL}
    require(
        relative.startswith(allowed)
        and relative
        not in {
            *forbidden,
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/"
            "P169-p74-current-authority-receipt.json",
            ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
            "P170-p74-current-authority-acceptance.md",
        }
        and relative.endswith(".md"),
        "P31 v3 review path is outside the independent-review authority",
        P31AuthorityReject,
    )
    return relative


def p31_invalidation_sha256(
    authority: P31V3SourceAuthority,
    attestation: Mapping[str, Any],
) -> str:
    values = {
        "repository.object_format": attestation["repository"]["object_format"],
        "repository.commit_oid": attestation["repository"]["commit_oid"],
        "git_resolver.sha256": attestation["git_resolver"]["sha256"],
        "git_resolver.bytes": str(attestation["git_resolver"]["bytes"]),
        "git_resolver.version": attestation["git_resolver"]["version"],
        "git_resolver.identity_sha256": attestation["git_resolver"][
            "identity_sha256"
        ],
        "git_resolver.resolver_migration_contract_sha256": attestation[
            "git_resolver"
        ][
            "resolver_migration_contract_sha256"
        ],
        "producer.sha256": attestation["producer"]["sha256"],
        "producer.bytes": str(attestation["producer"]["bytes"]),
        "renderer.sha256": attestation["renderer"]["sha256"],
        "renderer.bytes": str(attestation["renderer"]["bytes"]),
        "source_contract.sha256": attestation["source_contract"]["sha256"],
        "source_contract.bytes": str(attestation["source_contract"]["bytes"]),
        "input_capture.read1_sha256": attestation["input_capture"][
            "read1_sha256"
        ],
        "source_manifest.read1_sha256": attestation["source_manifest"][
            "read1_sha256"
        ],
        "review_manifest_sha256": attestation["review_manifest_sha256"],
    }
    require(
        tuple(values) == authority.invalidation_order,
        "P31 v3 invalidation implementation order drift",
        P31AuthorityReject,
    )
    preimage = bytearray(P31_V3_INVALIDATION_DOMAIN)
    for name in authority.invalidation_order:
        preimage.extend(name.encode("ascii"))
        preimage.append(0)
        preimage.extend(values[name].encode("ascii"))
        preimage.append(0)
    return hashlib.sha256(preimage).hexdigest()


def verify_p31_v3_from_capture(
    *,
    document: P31V3Document,
    authority: P31V3SourceAuthority,
    repository_identity: RepositoryIdentity,
    captured_bytes: Mapping[str, bytes],
) -> None:
    """Verify P31 against bytes captured by the caller's retained transaction."""

    value = document.attestation
    validate_p31_v3_attestation_shape(value, authority)
    require(
        value["repository"]
        == {
            "object_format": repository_identity.object_format,
            "commit_oid": repository_identity.oid,
        },
        "P31 v3 repository identity does not match authenticated HEAD",
        P31AuthorityReject,
    )
    require(
        value["git_resolver"]
        == p31_git_resolver_record(repository_identity, captured_bytes),
        "P31 v3 Git executable/toolchain authority is not current",
        P31AuthorityReject,
    )

    def verify_bound(row: Mapping[str, Any], label: str) -> None:
        relative = row["path"]
        require(
            relative in captured_bytes,
            f"P31 v3 {label} was not captured",
            P31AuthorityReject,
        )
        raw = captured_bytes[relative]
        require(
            row["bytes"] == len(raw)
            and row["sha256"] == hashlib.sha256(raw).hexdigest(),
            f"P31 v3 {label} bytes do not match",
            P31AuthorityReject,
        )

    verify_bound(value["producer"], "producer")
    verify_bound(value["renderer"], "renderer")
    contract = value["source_contract"]
    require(
        contract["path"] in captured_bytes
        and captured_bytes[contract["path"]] == authority.raw,
        "P31 v3 source contract bytes do not match bootstrapped authority",
        P31AuthorityReject,
    )
    for index, row in enumerate(value["source_manifest"]["rows"]):
        verify_bound(row, f"source row {index}")
    manifest_digest = p31_manifest_sha256(authority.source_paths, captured_bytes)
    require(
        value["source_manifest"]["read1_sha256"] == manifest_digest
        and value["source_manifest"]["read2_sha256"] == manifest_digest,
        "P31 v3 source manifest digest does not match captured bytes",
        P31AuthorityReject,
    )
    review_paths = tuple(
        review["path"] for review in value["independent_reviews"]
    )
    complete_paths = p31_input_paths(authority, review_paths)
    require(
        all(relative in captured_bytes for relative in complete_paths),
        "P31 v3 complete input authority was not captured",
        P31AuthorityReject,
    )
    complete_digest = p31_input_manifest_sha256(
        complete_paths,
        captured_bytes,
    )
    require(
        len(complete_paths) == P31_V3_REQUIRED_INPUT_COUNT
        and value["input_capture"]["input_count"] == len(complete_paths)
        and value["input_capture"]["read1_sha256"] == complete_digest
        and value["input_capture"]["read2_sha256"] == complete_digest,
        "P31 v3 complete input capture digest does not match captured bytes",
        P31AuthorityReject,
    )
    for index, review in enumerate(value["independent_reviews"]):
        relative = review["path"]
        require(
            relative in captured_bytes,
            f"P31 v3 review {index} was not captured",
            P31AuthorityReject,
        )
        parsed_review = parse_p31_v3_review(
            relative=relative,
            raw=captured_bytes[relative],
            authority=authority,
            captured_bytes=captured_bytes,
        )
        require(
            review == parsed_review,
            f"P31 v3 review {index} identity does not match captured block",
            P31AuthorityReject,
        )
    require(
        value["invalidation"]["sha256"]
        == p31_invalidation_sha256(authority, value),
        "P31 v3 invalidation digest does not recompute",
        P31AuthorityReject,
    )
    forbidden = set(FORBIDDEN_RECEIPT_FIELDS)

    def reject_receipt_fields(candidate: Any) -> None:
        if isinstance(candidate, dict):
            require(
                not forbidden.intersection(candidate),
                "P31 v3 embeds a forbidden outer receipt field",
                P31AuthorityReject,
            )
            for nested in candidate.values():
                reject_receipt_fields(nested)
        elif isinstance(candidate, list):
            for nested in candidate:
                reject_receipt_fields(nested)

    reject_receipt_fields(value)


def validate_p31_handoff(
    *,
    required: bool,
    authority: P31V3SourceAuthority,
    repository_identity: RepositoryIdentity | None,
    captured_bytes: Mapping[str, bytes] | None = None,
) -> str:
    if P31_HANDOFF_REL not in CAPTURED_BYTES:
        require(
            not required,
            "final P31 v3 handoff is required but absent",
            P31AuthorityReject,
        )
        return "ABSENT_PLANNED_NOT_IMPLEMENTED"
    require(
        repository_identity is not None and captured_bytes is not None,
        "P31 v3 join has no retained authenticated capture",
        P31AuthorityReject,
    )
    document = parse_p31_v3_markdown(CAPTURED_BYTES[P31_HANDOFF_REL], authority)
    verify_p31_v3_from_capture(
        document=document,
        authority=authority,
        repository_identity=repository_identity,
        captured_bytes=captured_bytes,
    )
    return "BOUND_CURRENT_GENERATION_V3"


def validate_receipt_placement_profile() -> None:
    raw = CAPTURED_BYTES.get(P161_DECISION_REL)
    require(
        isinstance(raw, bytes),
        "P161 receipt-placement authority is not captured",
        CaptureReject,
    )
    marker = "TETRA_P74_RECEIPT_PLACEMENT_V1"
    opener = f"<!-- BEGIN {marker} -->\n```json\n".encode()
    closer = f"```\n<!-- END {marker} -->\n".encode()
    require(
        raw.count(opener) == 1 and raw.count(closer) == 1,
        "P161 receipt-placement profile framing is not unique",
        CaptureReject,
    )
    start = raw.index(opener) + len(opener)
    end = raw.index(closer, start)
    try:
        profile = strict_json_loads(raw[start:end].decode("utf-8", "strict"))
    except UnicodeError as error:
        raise CaptureReject("P161 receipt-placement profile is not UTF-8") from error
    require(
        isinstance(profile, dict) and profile == RECEIPT_PLACEMENT_PROFILE,
        "P161 receipt-placement profile drift",
        CaptureReject,
    )

    def reject_forbidden_keys(value: Any) -> None:
        if isinstance(value, dict):
            require(
                not set(value).intersection(FORBIDDEN_RECEIPT_FIELDS),
                "forbidden receipt digest stored in causal-member profile",
                CaptureReject,
            )
            for nested in value.values():
                reject_forbidden_keys(nested)
        elif isinstance(value, list):
            for nested in value:
                reject_forbidden_keys(nested)

    reject_forbidden_keys(profile)
    decision_digest = hashlib.sha256(raw).hexdigest().encode("ascii")
    require(
        decision_digest not in raw,
        "P161 decision embeds its current whole-file digest",
        CaptureReject,
    )


def validate_causal_contract_value(contract: dict[str, Any]) -> None:
    top_fields = {
        "schema",
        "schema_version",
        "decision_id",
        "digest_domain",
        "path_prefixes",
        "required_paths",
        "required_path_count",
        "optional_join",
        "capture",
        "limits",
        "result_count_abi",
        "receipt_placement",
        "result_scope",
    }
    require(
        set(contract) == top_fields,
        "causal-source top-level fields are not exact",
        CaptureReject,
    )
    require(
        contract["schema"]
        == "tetra.actor.remote-semantic-ir-causal-sources.v5"
        and contract["schema_version"] == 5
        and contract["decision_id"] == "P828-P31-V5-G8-CAUSAL-AUTHORITY"
        and contract["result_scope"] == "STRUCTURAL_BASELINE_NONPROMOTABLE",
        "causal-source identity fields drift",
        CaptureReject,
    )
    digest_domain = contract["digest_domain"]
    require(
        isinstance(digest_domain, str)
        and digest_domain.replace("\\u0000", "\0")
        == CAUSAL_DIGEST_DOMAIN.decode("utf-8"),
        "causal-source digest domain drift",
        CaptureReject,
    )
    prefixes = contract["path_prefixes"]
    require(
        isinstance(prefixes, dict)
        and prefixes
        == {
            "DECISIONS": (
                ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions"
            ),
            "RESULTS": ".workflow/tetra-v1-roadmap-ultra-rearchitecture/results",
            "REVIEWS": ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews",
        },
        "causal-source path-prefix table drift",
        CaptureReject,
    )

    def expand_path(value: Any) -> str:
        if isinstance(value, str):
            return value
        require(
            isinstance(value, dict) and set(value) == {"prefix_id", "leaf"},
            "invalid prefixed causal path object",
            CaptureReject,
        )
        prefix_id = value["prefix_id"]
        leaf = value["leaf"]
        require(
            isinstance(prefix_id, str)
            and isinstance(leaf, str)
            and prefix_id in prefixes
            and leaf
            and "/" not in leaf
            and leaf not in {".", ".."},
            "invalid prefixed causal path members",
            CaptureReject,
        )
        return prefixes[prefix_id] + "/" + leaf

    path_values = contract["required_paths"]
    require(
        isinstance(path_values, list),
        "causal-source required_paths is not an array",
        CaptureReject,
    )
    required_paths = tuple(expand_path(value) for value in path_values)
    required_count = contract["required_path_count"]
    require(
        isinstance(required_count, int)
        and not isinstance(required_count, bool)
        and required_count == EXPECTED_CAUSAL_PATH_COUNT
        and len(required_paths) == EXPECTED_CAUSAL_PATH_COUNT
        and required_paths == CAUSAL_PATHS,
        "causal-source path set or count drift",
        CaptureReject,
    )
    optional = contract["optional_join"]
    optional_fields = {
        "path",
        "schema",
        "source_count",
        "ordered_source_paths",
        "source_set_digest",
        "source_manifest_digest",
        "absent_state",
        "present_state",
        "head_authentication",
        "shared_api",
        "framing",
        "limits",
        "review_authority",
        "outer_authority",
        "invalidation",
        "attestation_schema_sha256",
        "attestation_schema",
    }
    require(
        isinstance(optional, dict) and set(optional) == optional_fields,
        "causal-source optional join is not a closed object",
        CaptureReject,
    )
    source_count = optional["source_count"]
    head_authentication = optional["head_authentication"]
    source_paths = optional["ordered_source_paths"]
    require(
        expand_path(optional["path"]) == P31_HANDOFF_REL
        and optional["schema"] == P31_V3_SCHEMA
        and isinstance(source_count, int)
        and not isinstance(source_count, bool)
        and source_count == 19
        and isinstance(source_paths, list)
        and len(source_paths) == source_count
        and all(isinstance(item, str) for item in source_paths)
        and tuple(sorted(source_paths, key=lambda item: item.encode("utf-8")))
        == tuple(source_paths)
        and len(set(source_paths)) == source_count
        and all(item in required_paths for item in source_paths)
        and optional["absent_state"] == "ABSENT_PLANNED_NOT_IMPLEMENTED"
        and optional["present_state"] == "BOUND_CURRENT_GENERATION_V3"
        and isinstance(head_authentication, dict)
        and head_authentication == P31_HEAD_AUTHENTICATION,
        "causal-source P31 join contract drift",
        CaptureReject,
    )
    source_set = optional["source_set_digest"]
    source_manifest = optional["source_manifest_digest"]
    require(
        isinstance(source_set, dict)
        and source_set
        == {
            "domain": r"tetra.p31.source-set.v3\u0000",
            "encoding": "DOMAIN_THEN_REPEATED_UTF8_PATH_NUL",
            "sha256": p31_source_set_sha256(source_paths),
        }
        and isinstance(source_manifest, dict)
        and source_manifest
        == {
            "domain": r"tetra.p31.source-manifest.v3\u0000",
            "encoding": (
                "DOMAIN_THEN_REPEATED_UTF8_PATH_NUL_RAW_SHA256_U64_BE_BYTES"
            ),
        },
        "P31 v3 persisted source digest authority drift",
        CaptureReject,
    )
    shared_api = optional["shared_api"]
    require(
        isinstance(shared_api, dict)
        and shared_api
        == {
            "abi": P31_V3_SHARED_API_ABI,
            "module_path": P31_V3_PRODUCER_REL,
            "exports": [
                "load_p31_v3_source_authority",
                "resolve_repository_identity_from_anchor",
                "parse_p31_v3_markdown",
                "verify_p31_v3_from_capture",
            ],
            "single_owner": "P74_VALIDATOR_MODULE",
            "duplicate_parser_or_source_tuple": "FORBIDDEN",
            "repository_identity_lease": (
                "RETAINED_EXECUTABLE_HEAD_CONFIG_REF_OBJECT_METADATA_V1"
            ),
            "lease_close": "CALLER_AFTER_FINAL_AUTHORITY_REPLAY",
            "authority_reject": "P31AuthorityReject",
        },
        "P31 v3 shared API descriptor drift",
        CaptureReject,
    )
    require(
        optional["framing"]
        == {
            "encoding": "UTF8_NO_BOM_NUL_CR_EXACTLY_ONE_FINAL_LF",
            "begin": f"<!-- BEGIN {P31_V3_MARKER} -->",
            "fence": "```json",
            "payload": "ONE_RFC8785_JCS_SUBSET_OBJECT_LINE",
            "end": f"<!-- END {P31_V3_MARKER} -->",
            "whole_document": "DETERMINISTIC_RENDER_EXACT_EQUALITY",
        }
        and optional["limits"]
        == {
            "document_bytes": P31_V3_MAX_BYTES,
            "document_lines": P31_V3_MAX_LINES,
            "json_depth": P31_V3_MAX_JCS_DEPTH,
            "source_rows": source_count,
            "independent_reviews": P31_V3_REQUIRED_REVIEWS,
            "maximum_reviews": P31_V3_MAX_REVIEWS,
        },
        "P31 v3 framing or resource bounds drift",
        CaptureReject,
    )
    require(
        optional["review_authority"]
        == {
            "marker": P31_V3_REVIEW_MARKER,
            "schema": P31_V3_REVIEW_SCHEMA,
            "role": P31_V3_REVIEW_ROLE,
            "required_review_count": P31_V3_REQUIRED_REVIEWS,
            "artifact_suffix": ".md",
            "reviewer_identity": (
                "TWO_DISTINCT_DECLARED_NON_ROOT_NON_AUTHOR_AGENT_IDS"
            ),
            "authorship_evidence_kind": P31_V3_REVIEW_AUTHORSHIP_EVIDENCE,
            "trust_boundary": (
                "STRUCTURAL_DECLARATION_P170_MUST_ATTEST_OBSERVED_"
                "ASSIGNMENT_AND_RESULT"
            ),
            "verdict": "ACCEPT_WITH_ZERO_P0_P1",
            "manifest_domain": r"tetra.p31.review-manifest.v1\u0000",
            "manifest_nul_byte": 0,
            "manifest_encoding": (
                "D_PATH_N_SHA256_AGENT_N_ROLE_N_KIND_N_"
                "SUBJECT_SHA256_P0_N_P1_N"
            ),
            "subject_fields": [
                "schema",
                "producer_sha256",
                "renderer_sha256",
                "source_contract_sha256",
                "source_set_sha256",
                "source_manifest_sha256",
            ],
            "authored_paths": (
                "SORTED_UNIQUE_CONTAINS_REVIEW_AND_DISJOINT_FROM_"
                "REVIEWED_AUTHORITIES"
            ),
            "decision_authority": (
                "user-delegated autonomous technical adjudication by "
                "GPT-5.6 Sol Ultra"
            ),
        },
        "P31 v3 independent-review authority drift",
        CaptureReject,
    )
    outer = optional["outer_authority"]
    receipt_path = expand_path(outer.get("receipt_path")) if isinstance(
        outer,
        dict,
    ) else ""
    acceptance_review_path = expand_path(
        outer.get("acceptance_review_path")
    ) if isinstance(outer, dict) else ""
    require(
        isinstance(outer, dict)
        and set(outer)
        == {
            "receipt_path",
            "acceptance_review_path",
            "placement",
            "production_owner",
            "p31_owns_or_aggregates_receipt",
        }
        and outer["placement"] == "OUTSIDE_CAUSAL_SET_AFTER_P31_INSTALL"
        and outer["production_owner"] == "P169_THEN_P170"
        and outer["p31_owns_or_aggregates_receipt"] is False
        and receipt_path not in required_paths
        and acceptance_review_path not in required_paths,
        "P31 v3 outer authority placement drift",
        CaptureReject,
    )
    validate_relative_path(receipt_path)
    validate_relative_path(acceptance_review_path)
    invalidation = optional["invalidation"]
    invalidation_order = (
        "repository.object_format",
        "repository.commit_oid",
        "git_resolver.sha256",
        "git_resolver.bytes",
        "git_resolver.version",
        "git_resolver.identity_sha256",
        "git_resolver.resolver_migration_contract_sha256",
        "producer.sha256",
        "producer.bytes",
        "renderer.sha256",
        "renderer.bytes",
        "source_contract.sha256",
        "source_contract.bytes",
        "input_capture.read1_sha256",
        "source_manifest.read1_sha256",
        "review_manifest_sha256",
    )
    require(
        isinstance(invalidation, dict)
        and invalidation
        == {
            "domain": r"tetra.p31.invalidation-set.v1\u0000",
            "ordered_inputs": list(invalidation_order),
            "encoding": (
                "DOMAIN_THEN_REPEATED_ASCII_NAME_NUL_ASCII_VALUE_NUL"
            ),
            "invalidating_change": (
                "ANY_ORDERED_INPUT_CHANGE_REQUIRES_NEW_CREATE_ONCE_PATH"
            ),
        },
        "P31 v3 invalidation authority drift",
        CaptureReject,
    )
    attestation_schema = optional["attestation_schema"]
    require(
        isinstance(attestation_schema, dict)
        and optional["attestation_schema_sha256"]
        == P31_V3_ATTESTATION_SCHEMA_SHA256
        == hashlib.sha256(p31_jcs_bytes(attestation_schema)).hexdigest()
        and attestation_schema.get("$schema")
        == "https://json-schema.org/draft/2020-12/schema"
        and attestation_schema.get("$id")
        == "urn:tetra:p31:actor-kernel-semantic-handoff:v3"
        and attestation_schema.get("type") == "object"
        and attestation_schema.get("additionalProperties") is False
        and set(attestation_schema)
        == {
            "$schema",
            "$id",
            "title",
            "type",
            "additionalProperties",
            "required",
            "properties",
            "$defs",
        }
        and set(attestation_schema["required"])
        == set(attestation_schema["properties"])
        and len(attestation_schema["required"]) == 17
        and set(attestation_schema["$defs"])
        == {"sha256", "path", "bytes", "boundFile", "review"},
        "P31 v3 attestation schema is not closed",
        CaptureReject,
    )
    capture = contract["capture"]
    limits = contract["limits"]
    result_count_abi = contract["result_count_abi"]
    receipt_placement = contract["receipt_placement"]
    require(
        isinstance(capture, dict)
        and capture
        == {
            "root": "ONE_RETAINED_DIRECTORY_DESCRIPTOR",
            "path_resolution": "COMPONENT_WISE_O_NOFOLLOW_BENEATH_ROOT",
            "file_type": "REGULAR_LINK_COUNT_ONE_CURRENT_UID_NOT_GROUP_OR_OTHER_WRITABLE",
            "read": "ONE_READ_PER_DESCRIPTOR_PARSE_AND_HASH_SAME_BYTES",
            "framing": "UTF8_NO_BOM_NUL_CR_EXACTLY_ONE_FINAL_LF",
            "stability": (
                "TWO_SETS_EQUAL_FDS_LIVE_THROUGH_INSTALL_SAME_FD_"
                "REHASH_PATH_INODE_REPLAY"
            ),
            "install": (
                "NONBLOCKING_PARENT_LOCK_O_TMPFILE_LINKAT_EMPTY_PATH_"
                "NOREPLACE_FSYNC_REPLAY_NO_PATH_DELETE"
            ),
        },
        "causal-source capture contract drift",
        CaptureReject,
    )
    require(
        isinstance(limits, dict)
        and limits
        == {
            "causal_files": MAX_CAUSAL_FILES,
            "one_file_bytes": MAX_ONE_FILE_BYTES,
            "captured_bytes": MAX_CAPTURED_BYTES,
        },
        "causal-source limit contract drift",
        CaptureReject,
    )
    require(
        isinstance(result_count_abi, dict)
        and result_count_abi == CAUSAL_RESULT_COUNT_ABI,
        "causal result-count ABI drift",
        CaptureReject,
    )
    require(
        isinstance(receipt_placement, dict)
        and receipt_placement == RECEIPT_PLACEMENT_CONTRACT,
        "causal receipt-placement contract drift",
        CaptureReject,
    )


def validate_causal_contract() -> None:
    validate_causal_contract_value(load(CAUSAL_CONTRACT))
    validate_receipt_placement_profile()


def p31_authority_from_contract_bytes(raw: bytes) -> P31V3SourceAuthority:
    try:
        contract = strict_json_loads(
            validate_text_framing(P31_V3_CAUSAL_CONTRACT_REL, raw)
        )
    except (FramingReject, UnicodeError) as error:
        raise P31AuthorityReject("P31 v3 source contract framing rejected") from error
    require(
        isinstance(contract, dict),
        "P31 v3 source contract is not an object",
        P31AuthorityReject,
    )
    try:
        validate_causal_contract_value(contract)
    except CaptureReject as error:
        raise P31AuthorityReject(str(error)) from error
    optional = contract["optional_join"]
    source_paths = tuple(optional["ordered_source_paths"])
    source_set = optional["source_set_digest"]
    invalidation = optional["invalidation"]
    outer = optional["outer_authority"]

    def expand_bound_path(value: Mapping[str, str]) -> str:
        return (
            contract["path_prefixes"][value["prefix_id"]]
            + "/"
            + value["leaf"]
        )

    return P31V3SourceAuthority(
        contract_relative=P31_V3_CAUSAL_CONTRACT_REL,
        contract_sha256=hashlib.sha256(raw).hexdigest(),
        raw=raw,
        source_paths=source_paths,
        source_set_sha256=source_set["sha256"],
        source_count=optional["source_count"],
        attestation_schema=copy.deepcopy(optional["attestation_schema"]),
        attestation_schema_sha256=optional["attestation_schema_sha256"],
        invalidation_order=tuple(invalidation["ordered_inputs"]),
        outer_receipt_path=expand_bound_path(outer["receipt_path"]),
        acceptance_review_path=expand_bound_path(
            outer["acceptance_review_path"]
        ),
    )


def load_p31_v3_source_authority(root_fd: int) -> P31V3SourceAuthority:
    """Load the sole ordered P31 source/schema authority with two real reads."""

    paths = (P31_V3_CAUSAL_CONTRACT_REL,)
    first: dict[str, CapturedFile] = {}
    second: dict[str, CapturedFile] = {}
    try:
        first = capture_set(root_fd, paths)
        second = capture_set(root_fd, paths)
        verify_capture_pair(root_fd, paths, first, second)
        raw = first[P31_V3_CAUSAL_CONTRACT_REL].raw
        return p31_authority_from_contract_bytes(raw)
    except P31AuthorityReject:
        raise
    except (CaptureReject, FramingReject, OSError) as error:
        raise P31AuthorityReject(
            "P31 v3 authority identity replay failed: "
            f"{type(error).__name__}: {error}"
        ) from error
    finally:
        close_capture(second)
        close_capture(first)


def p31_bound_file(relative: str, raw: bytes) -> dict[str, Any]:
    return {
        "path": relative,
        "sha256": hashlib.sha256(raw).hexdigest(),
        "bytes": len(raw),
    }


def p31_git_resolver_record(
    identity: RepositoryIdentity,
    captured_bytes: Mapping[str, bytes],
) -> dict[str, Any]:
    require(
        P31_V3_TOOLCHAIN_CAPSULE_REL in captured_bytes,
        "P31 v3 resolver migration contract was not captured",
        P31AuthorityReject,
    )
    executable = identity.resolver_executable
    file_identity_record = {
        "device": executable.identity.device,
        "inode": executable.identity.inode,
        "mode": executable.identity.mode,
        "uid": executable.identity.uid,
        "gid": executable.identity.gid,
        "links": executable.identity.links,
    }
    return {
        "path": executable.path,
        "sha256": executable.sha256,
        "bytes": executable.bytes,
        "version": executable.version,
        "identity": file_identity_record,
        "identity_sha256": hashlib.sha256(
            p31_jcs_bytes(file_identity_record)
        ).hexdigest(),
        "resolver_migration_contract_path": P31_V3_TOOLCHAIN_CAPSULE_REL,
        "resolver_migration_contract_sha256": hashlib.sha256(
            captured_bytes[P31_V3_TOOLCHAIN_CAPSULE_REL]
        ).hexdigest(),
        "provenance": "HOST_OS_DYNAMIC_TRUST_CURRENT_GENERATION",
        "dynamic_dependency_trust": (
            "OS_DYNAMIC_LOADER_AND_LIBRARIES_ENVIRONMENT_TRUST_BOUNDARY"
        ),
    }


def capture_p31_v3_input_pair(
    root_fd: int,
    paths: tuple[str, ...],
) -> P31InputCapture:
    """Capture the complete P31 input set twice and retain/replay identities."""

    first: dict[str, CapturedFile] = {}
    second: dict[str, CapturedFile] = {}
    try:
        first = capture_set(root_fd, paths)
        second = capture_set(root_fd, paths)
        verify_capture_pair(root_fd, paths, first, second)
        left = {relative: first[relative].raw for relative in paths}
        right = {relative: second[relative].raw for relative in paths}
        retained = first
        first = {}
        return P31InputCapture(
            paths=paths,
            raw=left,
            manifest_read1_sha256=p31_input_manifest_sha256(paths, left),
            manifest_read2_sha256=p31_input_manifest_sha256(paths, right),
            retained=retained,
        )
    except P31AuthorityReject:
        raise
    except (CaptureReject, FramingReject, OSError) as error:
        raise P31AuthorityReject(
            "P31 v3 input identity replay failed: "
            f"{type(error).__name__}: {error}"
        ) from error
    finally:
        close_capture(second)
        close_capture(first)


def verify_p31_input_capture_continuity(
    root_fd: int,
    before: P31InputCapture,
    after: P31InputCapture,
) -> None:
    """Reject byte-identical inode exchange across P31 lifecycle stages."""

    require(
        set(before.paths).issubset(after.paths),
        "P31 v3 replay omits a retained input authority",
        P31AuthorityReject,
    )
    for relative in before.paths:
        left = before.retained[relative]
        right = after.retained[relative]
        try:
            verify_retained_captured_file(left)
        except (CaptureReject, OSError) as error:
            raise P31AuthorityReject(
                "P31 v3 retained input replay failed: "
                f"{relative}: {type(error).__name__}: {error}"
            ) from error
        require(
            left.identity == right.identity
            and before.raw[relative] == after.raw[relative],
            f"P31 v3 retained authority changed across lifecycle: {relative}",
            P31AuthorityReject,
        )
        replay_fd = open_relative_no_follow(root_fd, relative)
        try:
            require(
                file_identity(os.fstat(replay_fd)) == left.identity,
                f"P31 v3 path no longer names retained authority: {relative}",
                P31AuthorityReject,
            )
        finally:
            os.close(replay_fd)


def parse_p31_review_specs(specs: Sequence[str]) -> tuple[str, ...]:
    require(
        len(specs) == P31_V3_REQUIRED_REVIEWS,
        "P31 v3 capture requires exactly two review artifact paths",
        P31AuthorityReject,
    )
    rows: list[str] = []
    for relative in specs:
        require(
            isinstance(relative, str) and "=" not in relative,
            "P31 v3 review argument must be one path, not caller authority",
            P31AuthorityReject,
        )
        validate_p31_review_path(relative)
        rows.append(relative)
    rows.sort(key=lambda relative: relative.encode("utf-8"))
    require(
        len(set(rows)) == len(rows),
        "P31 v3 review bindings are not independent",
        P31AuthorityReject,
    )
    return tuple(rows)


def p31_input_paths(
    authority: P31V3SourceAuthority,
    review_paths: Sequence[str],
    *,
    include_handoff: bool = False,
) -> tuple[str, ...]:
    paths = {
        P31_V3_PRODUCER_REL,
        P31_V3_RENDERER_REL,
        authority.contract_relative,
        *authority.source_paths,
        *review_paths,
    }
    if include_handoff:
        paths.add(P31_HANDOFF_REL)
    ordered = tuple(sorted(paths, key=lambda item: item.encode("utf-8")))
    require(
        len(ordered)
        == 3 + authority.source_count + len(review_paths) + int(include_handoff),
        "P31 v3 input authorities overlap unexpectedly",
        P31AuthorityReject,
    )
    return ordered


def build_p31_v3_document(
    *,
    authority: P31V3SourceAuthority,
    repository_identity: RepositoryIdentity,
    captured_bytes: Mapping[str, bytes],
    review_paths: Sequence[str],
    manifest_read1_sha256: str,
    manifest_read2_sha256: str,
    unresolved_p0: int,
    unresolved_p1: int,
    write_scope_quiet: bool,
) -> P31V3Document:
    require(
        unresolved_p0 == 0
        and unresolved_p1 == 0
        and write_scope_quiet is True,
        "P31 v3 capture requires zero P0/P1 and explicit quiet scope",
        P31AuthorityReject,
    )
    require(
        manifest_read1_sha256 == manifest_read2_sha256,
        "P31 v3 complete input captures differ",
        P31AuthorityReject,
    )
    reviews = []
    for relative in review_paths:
        require(
            relative in captured_bytes,
            f"P31 v3 review was not captured: {relative}",
            P31AuthorityReject,
        )
        reviews.append(
            parse_p31_v3_review(
                relative=relative,
                raw=captured_bytes[relative],
                authority=authority,
                captured_bytes=captured_bytes,
            )
        )
    require(
        len({review["reviewer_agent_id"] for review in reviews})
        == P31_V3_REQUIRED_REVIEWS
        and unresolved_p0
        == sum(review["unresolved_findings"]["p0"] for review in reviews)
        and unresolved_p1
        == sum(review["unresolved_findings"]["p1"] for review in reviews),
        "P31 v3 caller counts disagree with derived independent reviews",
        P31AuthorityReject,
    )
    source_manifest_digest = p31_manifest_sha256(
        authority.source_paths,
        captured_bytes,
    )
    attestation: dict[str, Any] = {
        "schema": P31_V3_SCHEMA,
        "status": P31_V3_STATUS,
        "authority": (
            "user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra"
        ),
        "repository": {
            "object_format": repository_identity.object_format,
            "commit_oid": repository_identity.oid,
        },
        "git_resolver": p31_git_resolver_record(
            repository_identity,
            captured_bytes,
        ),
        "producer": p31_bound_file(
            P31_V3_PRODUCER_REL,
            captured_bytes[P31_V3_PRODUCER_REL],
        ),
        "renderer": p31_bound_file(
            P31_V3_RENDERER_REL,
            captured_bytes[P31_V3_RENDERER_REL],
        ),
        "source_contract": {
            **p31_bound_file(authority.contract_relative, authority.raw),
            "source_count": authority.source_count,
            "source_set_sha256": authority.source_set_sha256,
        },
        "source_manifest": {
            "capture_reads": 2,
            "read1_sha256": source_manifest_digest,
            "read2_sha256": source_manifest_digest,
            "reads_equal": True,
            "rows": [
                p31_bound_file(relative, captured_bytes[relative])
                for relative in authority.source_paths
            ],
        },
        "input_capture": {
            "domain": r"tetra.p31.input-manifest.v1\u0000",
            "input_count": P31_V3_REQUIRED_INPUT_COUNT,
            "read1_sha256": manifest_read1_sha256,
            "read2_sha256": manifest_read2_sha256,
            "reads_equal": True,
            "lease_profile": "RETAIN_FDS_REHASH_PATH_INODE_V1",
            "post_install_replay_required": True,
        },
        "review_manifest_sha256": p31_review_manifest_sha256(reviews),
        "independent_reviews": reviews,
        "unresolved_findings": {"p0": unresolved_p0, "p1": unresolved_p1},
        "write_scope_quiet": write_scope_quiet,
        "gates": {
            "entry_review_required": True,
            "global_digest_cascade_required": True,
            "graphify_update_required": True,
            "final_stable_claim": False,
        },
        "invalidation": {
            "domain": r"tetra.p31.invalidation-set.v1\u0000",
            "ordered_inputs": list(authority.invalidation_order),
            "sha256": "0" * 64,
        },
        "outer_authority": {
            "receipt_path": authority.outer_receipt_path,
            "acceptance_review_path": authority.acceptance_review_path,
            "placement": "OUTER_AUTHORITY_ONLY",
        },
    }
    attestation["invalidation"]["sha256"] = p31_invalidation_sha256(
        authority,
        attestation,
    )
    raw = render_p31_v3_markdown(attestation)
    document = parse_p31_v3_markdown(raw, authority)
    verify_p31_v3_from_capture(
        document=document,
        authority=authority,
        repository_identity=repository_identity,
        captured_bytes=captured_bytes,
    )
    return document


def open_relative_parent(root_fd: int, relative: str) -> tuple[int, str]:
    parts = validate_relative_path(relative)
    directory = os.dup(root_fd)
    try:
        for part in parts[:-1]:
            next_directory = os.open(
                part,
                os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW,
                dir_fd=directory,
            )
            os.close(directory)
            directory = next_directory
        info = os.fstat(directory)
        require(
            stat.S_ISDIR(info.st_mode)
            and info.st_uid == os.getuid()
            and stat.S_IMODE(info.st_mode) & 0o022 == 0,
            "P31 v3 target parent is not a current-user non-writable directory",
            P31InstallReject,
        )
        return directory, parts[-1]
    except Exception:
        os.close(directory)
        raise


def write_all(descriptor: int, raw: bytes) -> None:
    offset = 0
    while offset < len(raw):
        written = os.write(descriptor, raw[offset:])
        require(
            written > 0,
            "P31 v3 stage write made no progress",
            P31InstallReject,
        )
        offset += written


def link_p31_anonymous_create_once(
    stage_fd: int,
    parent_fd: int,
    target_name: str,
) -> None:
    """Atomically give an O_TMPFILE inode its single create-once name."""

    linkat = getattr(ctypes.CDLL(None, use_errno=True), "linkat", None)
    require(
        linkat is not None,
        "P31 v3 Linux linkat capability is unavailable",
        P31InstallReject,
    )
    linkat.argtypes = [
        ctypes.c_int,
        ctypes.c_char_p,
        ctypes.c_int,
        ctypes.c_char_p,
        ctypes.c_int,
    ]
    linkat.restype = ctypes.c_int
    ctypes.set_errno(0)
    result = linkat(
        stage_fd,
        ctypes.c_char_p(b""),
        parent_fd,
        ctypes.c_char_p(os.fsencode(target_name)),
        0x1000,  # Linux AT_EMPTY_PATH.
    )
    if result == 0:
        return
    code = ctypes.get_errno()
    if code == errno.EEXIST:
        raise FileExistsError(code, os.strerror(code), target_name)
    raise P31InstallReject(
        "P31 v3 anonymous create-once link failed: "
        f"errno={code} ({os.strerror(code)})"
    )


def install_p31_v3_create_once(
    root_fd: int,
    raw: bytes,
    post_install_verify: Callable[[], None],
) -> None:
    """Publish P31 from an anonymous inode without pathname cleanup races."""

    require(
        0 < len(raw) <= P31_V3_MAX_BYTES,
        "P31 v3 install payload is outside its bound",
        P31InstallReject,
    )
    parent_fd, target_name = open_relative_parent(root_fd, P31_HANDOFF_REL)
    stage_fd = -1
    installed_identity: FileIdentity | None = None
    try:
        try:
            fcntl.flock(parent_fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError as error:
            raise P31InstallReject("P31 v3 install authority is busy") from error
        try:
            os.stat(target_name, dir_fd=parent_fd, follow_symlinks=False)
        except FileNotFoundError:
            pass
        except OSError as error:
            raise P31InstallReject(
                f"P31 v3 target inspection failed: {error.strerror}"
            ) from error
        else:
            raise P31InstallReject("P31 v3 target already exists")
        anonymous_flag = getattr(os, "O_TMPFILE", 0)
        require(
            anonymous_flag != 0,
            "P31 v3 Linux O_TMPFILE capability is unavailable",
            P31InstallReject,
        )
        try:
            stage_fd = os.open(
                ".",
                os.O_RDWR | anonymous_flag | os.O_CLOEXEC | os.O_NOFOLLOW,
                0o600,
                dir_fd=parent_fd,
            )
        except OSError as error:
            raise P31InstallReject(
                "P31 v3 anonymous stage creation failed: "
                f"errno={error.errno} ({error.strerror})"
            ) from error
        os.fchmod(stage_fd, 0o600)
        write_all(stage_fd, raw)
        os.fsync(stage_fd)
        stage_info = os.fstat(stage_fd)
        os.lseek(stage_fd, 0, os.SEEK_SET)
        require(
            stat.S_ISREG(stage_info.st_mode)
            and stage_info.st_uid == os.getuid()
            and stat.S_IMODE(stage_info.st_mode) == 0o600
            and stage_info.st_nlink == 0
            and stage_info.st_size == len(raw)
            and read_descriptor_once(
                stage_fd,
                stage_info.st_size,
                "anonymous P31 stage",
            )
            == raw,
            "P31 v3 anonymous stage replay failed",
            P31InstallReject,
        )
        owned_stage_identity = file_identity(stage_info)
        try:
            link_p31_anonymous_create_once(stage_fd, parent_fd, target_name)
        except FileExistsError as error:
            raise P31InstallReject(
                "P31 v3 target won the create-once race"
            ) from error
        linked_stage_info = os.fstat(stage_fd)
        require(
            linked_stage_info.st_dev == owned_stage_identity.device
            and linked_stage_info.st_ino == owned_stage_identity.inode
            and stat.S_IMODE(linked_stage_info.st_mode) == 0o600
            and linked_stage_info.st_nlink == 1
            and linked_stage_info.st_size == len(raw),
            "P31 v3 anonymous stage identity drifted after publication",
            P31InstallReject,
        )
        target_fd = os.open(
            target_name,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW,
            dir_fd=parent_fd,
        )
        try:
            installed_info = os.fstat(target_fd)
            require(
                installed_info.st_dev == owned_stage_identity.device
                and installed_info.st_ino == owned_stage_identity.inode
                and stat.S_IMODE(installed_info.st_mode) == 0o600
                and installed_info.st_nlink == 1
                and installed_info.st_size == len(raw)
                and read_descriptor_once(
                    target_fd,
                    installed_info.st_size,
                    target_name,
                )
                == raw,
                "P31 v3 published target is not the anonymous stage inode",
                P31InstallReject,
            )
            installed_identity = file_identity(installed_info)
        finally:
            os.close(target_fd)
        os.fsync(parent_fd)
        post_install_verify()
        target_fd = os.open(
            target_name,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW,
            dir_fd=parent_fd,
        )
        try:
            info = os.fstat(target_fd)
            require(
                file_identity(info) == installed_identity
                and stat.S_IMODE(info.st_mode) == 0o600
                and info.st_nlink == 1
                and read_descriptor_once(target_fd, info.st_size, target_name) == raw,
                "P31 v3 installed target replay failed",
                P31InstallReject,
            )
        finally:
            os.close(target_fd)
        os.fsync(parent_fd)
    except OSError as error:
        raise P31InstallReject(
            "P31 v3 install syscall failed: "
            f"errno={error.errno} ({error.strerror})"
        ) from error
    finally:
        if stage_fd >= 0:
            try:
                os.close(stage_fd)
            except OSError:
                pass
        try:
            fcntl.flock(parent_fd, fcntl.LOCK_UN)
        except OSError:
            pass
        try:
            os.close(parent_fd)
        except OSError:
            pass


def verify_existing_p31_v3(root: Path) -> P31V3Document:
    configure_paths(root)
    root_fd = open_repository_root(root)
    git_directory: int | None = None
    identity_before: RepositoryIdentity | None = None
    identity_after: RepositoryIdentity | None = None
    handoff_capture: P31InputCapture | None = None
    complete_capture: P31InputCapture | None = None
    try:
        authority = load_p31_v3_source_authority(root_fd)
        git_directory = open_git_metadata_anchor(root_fd)
        identity_before = resolve_repository_identity_from_anchor(
            root_fd,
            git_directory,
        )
        handoff_capture = capture_p31_v3_input_pair(
            root_fd,
            (P31_HANDOFF_REL,),
        )
        document = parse_p31_v3_markdown(
            handoff_capture.raw[P31_HANDOFF_REL],
            authority,
        )
        review_paths = tuple(
            review["path"]
            for review in document.attestation["independent_reviews"]
        )
        paths = p31_input_paths(authority, review_paths, include_handoff=True)
        complete_capture = capture_p31_v3_input_pair(root_fd, paths)
        verify_p31_input_capture_continuity(
            root_fd,
            handoff_capture,
            complete_capture,
        )
        captured = complete_capture.raw
        require(
            complete_capture.manifest_read1_sha256
            == complete_capture.manifest_read2_sha256
            and captured[P31_HANDOFF_REL] == document.raw
            and captured[authority.contract_relative] == authority.raw,
            "P31 v3 verification capture changed after bootstrap",
            P31AuthorityReject,
        )
        identity_before.verify_retained(root_fd, git_directory)
        identity_after = resolve_repository_identity_from_anchor(
            root_fd,
            git_directory,
        )
        require(
            identity_before == identity_after,
            "Git identity changed across P31 v3 verification",
            P31AuthorityReject,
        )
        verify_p31_v3_from_capture(
            document=document,
            authority=authority,
            repository_identity=identity_after,
            captured_bytes=captured,
        )
        return document
    finally:
        if complete_capture is not None:
            complete_capture.close()
        if handoff_capture is not None:
            handoff_capture.close()
        if identity_after is not None:
            identity_after.close()
        if identity_before is not None:
            identity_before.close()
        if git_directory is not None:
            os.close(git_directory)
        os.close(root_fd)


def capture_p31_v3(
    root: Path,
    *,
    review_specs: Sequence[str],
    unresolved_p0: int | None,
    unresolved_p1: int | None,
    write_scope_quiet: bool,
) -> P31V3Document:
    configure_paths(root)
    review_paths = parse_p31_review_specs(review_specs)
    require(
        unresolved_p0 is not None and unresolved_p1 is not None,
        "P31 v3 capture requires explicit P0 and P1 counts",
        P31AuthorityReject,
    )
    root_fd = open_repository_root(root)
    git_directory: int | None = None
    identity_before: RepositoryIdentity | None = None
    identity_after_capture: RepositoryIdentity | None = None
    initial_capture: P31InputCapture | None = None
    try:
        authority = load_p31_v3_source_authority(root_fd)
        paths = p31_input_paths(authority, review_paths)
        git_directory = open_git_metadata_anchor(root_fd)
        identity_before = resolve_repository_identity_from_anchor(
            root_fd,
            git_directory,
        )
        initial_capture = capture_p31_v3_input_pair(root_fd, paths)
        captured = initial_capture.raw
        require(
            captured[authority.contract_relative] == authority.raw,
            "P31 v3 source authority changed after bootstrap",
            P31AuthorityReject,
        )
        document = build_p31_v3_document(
            authority=authority,
            repository_identity=identity_before,
            captured_bytes=captured,
            review_paths=review_paths,
            manifest_read1_sha256=initial_capture.manifest_read1_sha256,
            manifest_read2_sha256=initial_capture.manifest_read2_sha256,
            unresolved_p0=unresolved_p0,
            unresolved_p1=unresolved_p1,
            write_scope_quiet=write_scope_quiet,
        )
        identity_before.verify_retained(root_fd, git_directory)
        identity_after_capture = resolve_repository_identity_from_anchor(
            root_fd,
            git_directory,
        )
        require(
            identity_before == identity_after_capture,
            "Git identity changed across P31 v3 production capture",
            P31AuthorityReject,
        )
        identity_after_capture.close()
        identity_after_capture = None

        def post_install_verify() -> None:
            post_paths = p31_input_paths(
                authority,
                review_paths,
                include_handoff=True,
            )
            post_capture = capture_p31_v3_input_pair(
                root_fd,
                post_paths,
            )
            identity_after_install: RepositoryIdentity | None = None
            try:
                verify_p31_input_capture_continuity(
                    root_fd,
                    initial_capture,
                    post_capture,
                )
                post = post_capture.raw
                require(
                    post_capture.manifest_read1_sha256
                    == post_capture.manifest_read2_sha256
                    and post[P31_HANDOFF_REL] == document.raw,
                    "P31 v3 post-install authority replay drift",
                    P31InstallReject,
                )
                identity_before.verify_retained(root_fd, git_directory)
                identity_after_install = resolve_repository_identity_from_anchor(
                    root_fd,
                    git_directory,
                )
                require(
                    identity_after_install == identity_before,
                    "Git identity changed across P31 v3 installation",
                    P31InstallReject,
                )
                installed = parse_p31_v3_markdown(
                    post[P31_HANDOFF_REL],
                    authority,
                )
                verify_p31_v3_from_capture(
                    document=installed,
                    authority=authority,
                    repository_identity=identity_after_install,
                    captured_bytes=post,
                )
            finally:
                if identity_after_install is not None:
                    identity_after_install.close()
                post_capture.close()

        install_p31_v3_create_once(root_fd, document.raw, post_install_verify)
        return document
    finally:
        if initial_capture is not None:
            initial_capture.close()
        if identity_after_capture is not None:
            identity_after_capture.close()
        if identity_before is not None:
            identity_before.close()
        if git_directory is not None:
            os.close(git_directory)
        os.close(root_fd)


def optional_regular_exists(root_fd: int, relative: str) -> bool:
    parent_fd, name = open_relative_parent(root_fd, relative)
    try:
        try:
            descriptor = os.open(
                name,
                os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK,
                dir_fd=parent_fd,
            )
        except FileNotFoundError:
            return False
        except OSError as error:
            raise CaptureReject(
                f"cannot inspect optional authority {relative}: {error.strerror}"
            ) from error
        try:
            info = os.fstat(descriptor)
            require(
                stat.S_ISREG(info.st_mode),
                f"optional authority is not a regular file: {relative}",
                CaptureReject,
            )
            return True
        finally:
            os.close(descriptor)
    finally:
        os.close(parent_fd)


def walk_expression(
    value: Any,
    expressions: set[str],
    functions: set[str],
    paths: set[str],
    views: dict[str, set[str]],
    depth: int = 0,
) -> None:
    require(isinstance(value, dict) and depth <= 32, "invalid expression tree")
    kind = value.get("expr")
    require(kind in expressions, f"unknown expression {kind}")
    if kind == "REF":
        require(set(value) == {"expr", "path"} and value["path"] in paths, "bad REF")
        return
    if kind == "CONST":
        require(set(value) == {"expr", "type", "value"}, "bad CONST")
        return
    if kind == "QUERY":
        require(set(value) == {"expr", "view", "keys", "field"}, "bad QUERY")
        require(
            value["view"] in views and value["field"] in views[value["view"]],
            "unknown query view or field",
        )
        for key in value["keys"]:
            walk_expression(key, expressions, functions, paths, views, depth + 1)
        return
    if kind == "APPLY":
        require(set(value) == {"expr", "fn", "args"} and value["fn"] in functions, "bad APPLY")
        for argument in value["args"]:
            walk_expression(argument, expressions, functions, paths, views, depth + 1)
        return
    require(set(value) == {"expr", "items"}, "bad LIST")
    for item in value["items"]:
        walk_expression(item, expressions, functions, paths, views, depth + 1)


UNSIGNED = {"U8", "U16", "U32", "U64"}


def vector_element(value: str) -> str | None:
    if value.startswith("VECTOR<") and value.endswith(">"):
        return value[7:-1]
    return None


def validate_const(value: dict[str, Any]) -> str:
    type_name = value["type"]
    raw = value["value"]
    if type_name == "BOOL":
        require(isinstance(raw, bool), "invalid BOOL constant")
    elif type_name in UNSIGNED:
        width = int(type_name[1:])
        require(
            isinstance(raw, int)
            and not isinstance(raw, bool)
            and 0 <= raw < (1 << width),
            f"invalid {type_name} constant",
        )
    elif type_name == "I32":
        require(
            isinstance(raw, int)
            and not isinstance(raw, bool)
            and -(1 << 31) <= raw < (1 << 31),
            "invalid I32 constant",
        )
    else:
        require(
            type_name == "OUTCOME"
            and raw in {"VALID_REMOTE", "VALID_LOCAL_ONLY", "INVALID"},
            "forbidden constant type",
        )
    return type_name


def infer_type(
    value: dict[str, Any],
    paths: dict[str, str],
    views: dict[str, tuple[list[str], str, dict[str, str]]],
    depth: int = 0,
) -> str:
    require(isinstance(value, dict) and depth <= 32, "invalid typed expression")
    kind = value["expr"]
    if kind == "REF":
        return paths[value["path"]]
    if kind == "CONST":
        return validate_const(value)
    if kind == "QUERY":
        key_types, result_type, fields = views[value["view"]]
        actual = [infer_type(key, paths, views, depth + 1) for key in value["keys"]]
        require(actual == key_types, f"query key type mismatch {value['view']}")
        return result_type if value["field"] == "SELF" else fields[value["field"]]
    if kind == "LIST":
        types = [infer_type(item, paths, views, depth + 1) for item in value["items"]]
        require(types and len(set(types)) == 1, "heterogeneous or empty LIST")
        return f"VECTOR<{types[0]}>"
    require(kind == "APPLY", "unknown typed expression")
    fn = value["fn"]
    args = [infer_type(item, paths, views, depth + 1) for item in value["args"]]
    if fn == "LENGTH":
        require(len(args) == 1 and (args[0] == "BYTES" or vector_element(args[0])), "bad LENGTH")
        return "U64"
    if fn in {"CHECKED_ADD", "CHECKED_SUB", "DIV_EXACT"}:
        require(len(args) == 2 and args[0] == args[1] and args[0] in UNSIGNED, f"bad {fn}")
        return args[0]
    if fn == "TO_U64":
        require(len(args) == 1 and args[0] in UNSIGNED, "bad TO_U64")
        return "U64"
    if fn == "INDEX":
        element = vector_element(args[0]) if args else None
        require(len(args) == 2 and element is not None and args[1] in UNSIGNED, "bad INDEX")
        return element
    if fn == "SLICE":
        element = vector_element(args[0]) if args else None
        require(
            len(args) == 3
            and element is not None
            and args[1] in UNSIGNED
            and args[2] in UNSIGNED,
            "bad SLICE",
        )
        return args[0]
    signatures = {
        "LAST_OR_UNIT": (["VECTOR<TYPE_DIGEST>", "TYPE_DIGEST"], "TYPE_DIGEST"),
        "TYPE_VECTOR": (["VECTOR<CHILD_ROW>"], "VECTOR<TYPE_DIGEST>"),
        "OWNERSHIP_VECTOR": (["VECTOR<CHILD_ROW>"], "VECTOR<OWNERSHIP>"),
        "TYPE_JOIN_EXACT": (["VECTOR<TYPE_DIGEST>"], "TYPE_DIGEST"),
        "OWNERSHIP_JOIN_EXACT": (
            ["VECTOR<TYPE_DIGEST>", "VECTOR<OWNERSHIP>"],
            "OWNERSHIP",
        ),
        "SHA256": (["BYTES"], "DIGEST32"),
        "BORROWED_TYPE": (["TYPE_DIGEST"], "TYPE_DIGEST"),
        "OPTIONAL_TYPE": (["TYPE_DIGEST"], "TYPE_DIGEST"),
    }
    require(fn in signatures and args == signatures[fn][0], f"bad {fn} signature")
    return signatures[fn][1]


def validate_instruction_types(
    instruction: dict[str, Any],
    paths: dict[str, str],
    views: dict[str, tuple[list[str], str, dict[str, str]]],
) -> None:
    op = instruction["op"]

    def typ(field: str) -> str:
        return infer_type(instruction[field], paths, views)

    if op == "ASSERT_EQ":
        require(typ("left") == typ("right"), "ASSERT_EQ type mismatch")
    elif op == "ASSERT_IN":
        expected = typ("value")
        require(
            all(infer_type(item, paths, views) == expected for item in instruction["members"]),
            "ASSERT_IN type mismatch",
        )
    elif op == "ASSERT_MEMBER_OF":
        require(vector_element(typ("members")) == typ("value"), "ASSERT_MEMBER_OF mismatch")
    elif op == "ASSERT_BOUNDS":
        require(
            all(typ(field) in UNSIGNED for field in ("value", "minimum", "maximum")),
            "ASSERT_BOUNDS mismatch",
        )
    elif op == "ASSERT_VECTOR_EQ":
        left, right = typ("left"), typ("right")
        require(left == right and vector_element(left) is not None, "ASSERT_VECTOR_EQ mismatch")
    elif op == "ASSERT_CANONICAL":
        require(typ("value") == "BYTES", "ASSERT_CANONICAL mismatch")
    elif op == "ASSERT_INTEGER_V1":
        require(
            [typ("value"), typ("bit_width"), typ("type_ref")] == ["BYTES", "U16", "U32"],
            "ASSERT_INTEGER_V1 mismatch",
        )
    elif op == "ASSERT_MATCH_CURSOR":
        require(
            [typ("arms"), typ("has_default"), typ("children")]
            == ["VECTOR<MATCH_ARM>", "BOOL", "VECTOR<CHILD_ROW>"],
            "ASSERT_MATCH_CURSOR mismatch",
        )
    elif op == "ASSERT_RANGE_CHILDREN":
        require(
            [typ("loop_kind"), typ("children")] == ["U8", "VECTOR<CHILD_ROW>"],
            "ASSERT_RANGE_CHILDREN mismatch",
        )
    elif op == "ASSERT_PATTERN_CARDINALITY":
        require(
            [typ("pattern"), typ("children")] == ["PATTERN_ROW", "VECTOR<CHILD_ROW>"],
            "ASSERT_PATTERN_CARDINALITY mismatch",
        )
    elif op == "ASSERT_EFFECT_UNION":
        require(
            [typ("floor"), typ("children"), typ("bound_contracts"), typ("actual")]
            == ["EFFECT_BITS", "VECTOR<CHILD_ROW>", "EFFECT_BITS", "EFFECT_BITS"],
            "ASSERT_EFFECT_UNION mismatch",
        )
    elif op == "ASSERT_SOURCE_ORDER":
        actual, retained = typ("actual"), typ("retained")
        require(
            actual == retained and vector_element(actual) is not None,
            "ASSERT_SOURCE_ORDER mismatch",
        )
    elif op == "ASSERT_CHILDREN_POSTORDER_VALIDATED":
        require(typ("children") == "VECTOR<CHILD_ROW>", "ASSERT_CHILDREN mismatch")
    elif op == "ASSERT_RETURN_SHAPE":
        require(
            [typ("children"), typ("enclosing_result")]
            == ["VECTOR<CHILD_ROW>", "TYPE_DIGEST"],
            "ASSERT_RETURN_SHAPE mismatch",
        )
    elif op == "ASSERT_TYPE_JOINABLE":
        require(typ("types") == "VECTOR<TYPE_DIGEST>", "ASSERT_TYPE_JOINABLE mismatch")
    elif op == "RESULT_EQ":
        require(typ("value") == "TYPE_DIGEST", "RESULT_EQ mismatch")
    elif op == "OWNERSHIP_EQ":
        require(typ("value") == "OWNERSHIP", "OWNERSHIP_EQ mismatch")
    elif op == "ASSERT_PRESENT":
        typ("value")
    else:
        require(
            op == "SET_OUTCOME"
            and instruction["value"] in {"VALID_REMOTE", "VALID_LOCAL_ONLY", "INVALID"},
            f"untyped instruction {op}",
        )


def collect_apply_functions(value: Any) -> set[str]:
    if isinstance(value, list):
        found: set[str] = set()
        for item in value:
            found.update(collect_apply_functions(item))
        return found
    if not isinstance(value, dict):
        return set()
    found = {value["fn"]} if value.get("expr") == "APPLY" else set()
    for child in value.values():
        found.update(collect_apply_functions(child))
    return found


def frontend_shapes(
    source: str,
    projection: list[dict[str, Any]],
) -> tuple[list[dict[str, Any]], bytes]:
    rows = []
    encoded = bytearray(b"tetra.actor.remote-frontend-ast-shape.v1\0")
    for projected in projection:
        name = projected["go_type"]
        match = re.search(
            rf"(?m)^type {re.escape(name)} struct \{{\n(.*?)^\}}$",
            source,
            re.DOTALL,
        )
        require(match is not None, f"missing frontend struct {name}")
        fields = []
        for raw in match.group(1).splitlines():
            line = raw.strip()
            if not line or line.startswith("//"):
                continue
            parts = line.split()
            require(
                len(parts) == 2
                and re.fullmatch(r"[A-Za-z][A-Za-z0-9_]*", parts[0]) is not None,
                f"unsupported field shape {name}",
            )
            fields.append({"name": parts[0], "go_type": parts[1]})
        row = {
            "type_id": projected["type_id"],
            "interface": projected["interface"],
            "go_type": name,
            "fields": fields,
        }
        rows.append(row)
        encoded.extend(
            (
                f"{row['type_id']}|{row['interface']}|{name}|{len(fields)}|"
                + ",".join(f"{field['name']}:{field['go_type']}" for field in fields)
                + "\n"
            ).encode("ascii")
        )
    return rows, bytes(encoded)


def read_u16(raw: bytes, offset: int) -> tuple[int, int]:
    require(offset + 2 <= len(raw), "truncated u16")
    return struct.unpack(">H", raw[offset:offset + 2])[0], offset + 2


def read_string(raw: bytes, offset: int) -> tuple[str, int]:
    size, offset = read_u16(raw, offset)
    require(offset + size <= len(raw), "truncated string")
    try:
        value = raw[offset:offset + size].decode("utf-8", "strict")
    except UnicodeError as error:
        raise SemanticContractReject("invalid UTF-8 in binary string") from error
    return value, offset + size


def canonical_frontend_program(value: dict[str, Any]) -> bytes:
    return json.dumps(
        value,
        ensure_ascii=False,
        allow_nan=False,
        sort_keys=True,
        separators=(",", ":"),
    ).encode("utf-8")


def frontend_program_sha256(
    value: dict[str, Any],
    binary: dict[str, Any],
) -> str:
    require(
        binary["program_digest_domain"] == FRONTEND_PROGRAM_DIGEST_DOMAIN,
        "frontend program digest domain drift",
    )
    require(
        binary["program_digest_canonicalization"]
        == FRONTEND_PROGRAM_CANONICALIZATION,
        "frontend program canonicalization drift",
    )
    preimage = binary["program_digest_domain"].encode("utf-8")
    return hashlib.sha256(preimage + canonical_frontend_program(value)).hexdigest()


def parse_template(
    raw: bytes,
    opcode_names: dict[int, str],
    binary: dict[str, Any],
) -> dict[str, Any]:
    require(raw[:4] == b"F74P", "bad template magic")
    offset = 4
    version, offset = read_u16(raw, offset)
    program_id, offset = read_u16(raw, offset)
    require(version == 1 and offset + 34 <= len(raw), "bad template version")
    program_sha256 = raw[offset:offset + 32].hex()
    offset += 32
    outcome, cleanup = raw[offset:offset + 2]
    offset += 2
    outcome_names = {value: key for key, value in binary["outcome_ids"].items()}
    cleanup_names = {value: key for key, value in binary["cleanup_ids"].items()}
    require(outcome in outcome_names and cleanup in cleanup_names, "bad template outcome")
    ast_type, offset = read_string(raw, offset)
    selector_case, offset = read_string(raw, offset)
    node_count, offset = read_u16(raw, offset)
    require(node_count > 0, "empty template")
    nodes = []
    for local_id in range(1, node_count + 1):
        actual, offset = read_u16(raw, offset)
        opcode, offset = read_u16(raw, offset)
        require(actual == local_id and opcode in opcode_names, "bad template node")
        codec, offset = read_string(raw, offset)
        binding_count, offset = read_u16(raw, offset)
        bindings = []
        for _ in range(binding_count):
            binding, offset = read_string(raw, offset)
            bindings.append(binding)
        role_count, offset = read_u16(raw, offset)
        roles = []
        for _ in range(role_count):
            role, offset = read_string(raw, offset)
            roles.append(role)
        nodes.append({
            "local_id": local_id,
            "opcode": opcode_names[opcode],
            "child_roles": roles,
            "immediate_codec": codec,
            "immediate_bindings": bindings,
        })
    root, offset = read_u16(raw, offset)
    require(1 <= root <= node_count and offset == len(raw), "bad root or trailing bytes")
    return {
        "program_id": program_id,
        "program_sha256": program_sha256,
        "ast_type": ast_type,
        "selector_case": selector_case,
        "outcome": outcome_names[outcome],
        "cleanup_mode": cleanup_names[cleanup],
        "nodes": nodes,
        "root_local_id": root,
    }


def require_template_program_equal(
    decoded: dict[str, Any],
    program: dict[str, Any],
    binary: dict[str, Any],
) -> None:
    require(
        decoded == {
            "program_id": program["program_id"],
            "program_sha256": frontend_program_sha256(program, binary),
            "ast_type": program["ast_type"],
            "selector_case": program["selector_case"],
            "outcome": program["outcome"],
            "cleanup_mode": program["cleanup"]["mode"],
            "nodes": program["nodes"],
            "root_local_id": program["root_local_id"],
        },
        "template/program complete-field digest or decoded projection drift",
    )


def parse_artifact(raw: bytes, closure: dict[str, Any], opcode_sha: str) -> None:
    contract = closure["x-tetra-binary-contract"]
    header = contract["header_bytes"]
    first = contract["first_payload_offset"]
    require(raw[:8] == b"T4RECLV1" and len(raw) >= first, "bad closure artifact")
    require(struct.unpack(">Q", raw[32:40])[0] == len(raw), "artifact length mismatch")
    require(raw[72:104].hex() == opcode_sha, "artifact opcode digest drift")
    directory = raw[header:first]
    domain = contract["directory_digest_domain"].replace("\\u0000", "\0").encode()
    require(hashlib.sha256(domain + directory).digest() == raw[168:200], "directory digest drift")
    cursor = first
    for index, tag in enumerate(contract["section_tags"]):
        row = directory[index * 64:(index + 1) * 64]
        actual_tag, flags, ordinal = struct.unpack(">HHI", row[:8])
        offset, size, count = struct.unpack(">QQQ", row[8:32])
        require(
            actual_tag == tag["tag"] and flags == 0 and ordinal == index and offset == cursor,
            "noncanonical directory row",
        )
        payload = raw[offset:offset + size]
        require(hashlib.sha256(payload).digest() == row[32:64], "section digest drift")
        require(len(payload) >= 8 and struct.unpack(">Q", payload[:8])[0] == count, "count drift")
        cursor += size
    require(cursor == len(raw), "artifact gap or trailing bytes")


def negative_self_test(
    opcodes: dict[str, Any],
    formal: dict[str, Any],
    schema: dict[str, Any],
    goldens: dict[str, Any],
    closure: dict[str, Any],
) -> int:
    opcode_names = {row["code"]: row["name"] for row in opcodes["opcodes"]}
    template = bytes.fromhex(
        "".join(goldens["frontend_lowering_golden_vectors"][0]["encoded_hex_chunks"])
    )
    first_vector = goldens["frontend_lowering_golden_vectors"][0]
    first_program = formal["frontend_programs"][first_vector["program_ref"]]
    binary_contract = formal["template_binary_v1"]
    decoded_template = parse_template(template, opcode_names, binary_contract)
    artifact = bytes.fromhex(
        "".join(
            goldens["closure_artifact_golden_vectors"][0]["artifact"]["encoded_hex_chunks"]
        )
    )
    rejected = 0

    def expect_reject(
        callback: Any,
        name: str,
        expected: type[P74Reject] = SemanticContractReject,
    ) -> None:
        nonlocal rejected
        try:
            callback()
        except expected:
            rejected += 1
            return
        except P74Reject as error:
            raise HarnessReject(
                f"negative mutation {name} raised {type(error).__name__}, "
                f"want {expected.__name__}"
            ) from error
        except Exception as error:
            raise HarnessReject(
                f"negative mutation {name} raised untyped "
                f"{type(error).__name__}"
            ) from error
        raise HarnessReject(f"negative mutation accepted: {name}")

    expect_reject(
        lambda: strict_json_loads('{"duplicate":1,"duplicate":2}'),
        "duplicate_json_key",
        FramingReject,
    )

    framing_source = raw_for(OPCODE)
    for name, candidate in {
        "framing_bom": b"\xef\xbb\xbf" + framing_source,
        "framing_cr": framing_source[:-1] + b"\r\n",
        "framing_missing_lf": framing_source[:-1],
        "framing_double_lf": framing_source + b"\n",
    }.items():
        expect_reject(
            lambda candidate=candidate: validate_text_framing(name, candidate),
            name,
            FramingReject,
        )

    invalid_schema = copy.deepcopy(schema)
    invalid_schema["properties"]["frontend_ast_projection"]["maxItems"] = 36
    expect_reject(
        lambda: apply_exact_draft202012(invalid_schema, formal),
        "schema_max_items_below_instance",
        SchemaReject,
    )

    opcode_mutations: dict[str, Any] = {
        "opcode_unknown_effect_rule": lambda row: row.__setitem__(
            "effect_rule", "P108_UNKNOWN_EFFECT"
        ),
        "opcode_effect_floor_u32_plus_one": lambda row: row.__setitem__(
            "effect_floor", 4_294_967_296
        ),
        "opcode_unknown_ownership_rule": lambda row: row.__setitem__(
            "ownership_rule", "P108_UNKNOWN_OWNERSHIP"
        ),
        "opcode_unknown_ownership_value": lambda row: row.__setitem__(
            "ownership", ["P108_UNKNOWN"]
        ),
        "opcode_unknown_remote": lambda row: row.__setitem__(
            "remote", "P108_UNKNOWN_REMOTE"
        ),
        "opcode_surplus_key": lambda row: row.__setitem__(
            "p108_unconsumed", True
        ),
        "opcode_immediate_name_id_mismatch": lambda row: row.__setitem__(
            "immediate", "NONE" if row["immediate_id"] != 0 else "INTEGER"
        ),
    }
    for name, mutate in opcode_mutations.items():
        candidate = copy.deepcopy(opcodes)
        mutate(candidate["opcodes"][2])
        expect_reject(
            lambda candidate=candidate: validate_complete_opcode_rows(candidate),
            name,
            OpcodeContractReject,
        )

    for field in sorted(OPCODE_FIELDS):
        candidate = copy.deepcopy(opcodes)
        row = candidate["opcodes"][2]
        row[field] = [{}] if field == "ownership" else []
        expect_reject(
            lambda candidate=candidate: validate_complete_opcode_rows(candidate),
            f"opcode_wrong_json_type_{field}",
            OpcodeContractReject,
        )

    def mutate_effect_bit_u40(candidate: dict[str, Any]) -> None:
        candidate["effect_bits"]["P160_HUGE"] = 1 << 40

    def mutate_effect_bit_missing(candidate: dict[str, Any]) -> None:
        del candidate["effect_bits"]["actors"]

    def mutate_effect_bit_wrong_type(candidate: dict[str, Any]) -> None:
        candidate["effect_bits"]["actors"] = "1"

    def mutate_category_extra(candidate: dict[str, Any]) -> None:
        candidate["validator_rule_registry"]["categories"]["p160_extra"] = []

    def mutate_category_missing(candidate: dict[str, Any]) -> None:
        del candidate["validator_rule_registry"]["categories"][
            "immediate_constraint"
        ]

    def mutate_category_wrong_type(candidate: dict[str, Any]) -> None:
        candidate["validator_rule_registry"]["categories"]["child_rule"] = {}

    def mutate_rule_row_extra(candidate: dict[str, Any]) -> None:
        candidate["validator_rule_registry"]["categories"]["child_rule"][0][
            "p160_extra"
        ] = True

    def mutate_rule_row_missing(candidate: dict[str, Any]) -> None:
        del candidate["validator_rule_registry"]["categories"]["child_rule"][0][
            "algorithm"
        ]

    def mutate_rule_row_wrong_type(candidate: dict[str, Any]) -> None:
        candidate["validator_rule_registry"]["categories"]["child_rule"][0][
            "ordered_inputs"
        ] = [{}]

    def mutate_registry_extra(candidate: dict[str, Any]) -> None:
        candidate["validator_rule_registry"]["p160_extra"] = True

    def mutate_dispatch(candidate: dict[str, Any]) -> None:
        candidate["validator_rule_registry"]["dispatch"][
            "default_accept_case"
        ] = "ALLOW"

    registry_mutations = {
        "effect_bit_u40": mutate_effect_bit_u40,
        "effect_bit_missing": mutate_effect_bit_missing,
        "effect_bit_wrong_type": mutate_effect_bit_wrong_type,
        "rule_category_extra": mutate_category_extra,
        "rule_category_missing": mutate_category_missing,
        "rule_category_wrong_type": mutate_category_wrong_type,
        "rule_row_extra": mutate_rule_row_extra,
        "rule_row_missing": mutate_rule_row_missing,
        "rule_row_wrong_type": mutate_rule_row_wrong_type,
        "rule_registry_extra": mutate_registry_extra,
        "rule_dispatch_mutation": mutate_dispatch,
    }
    for definition in (
        "child_rules",
        "result_rules",
        "operand_rules",
        "ownership_rules",
    ):
        registry_mutations[f"definition_registry_wrong_type_{definition}"] = (
            lambda candidate, definition=definition: candidate.__setitem__(
                definition,
                1,
            )
        )
    for name, mutate in registry_mutations.items():
        candidate = copy.deepcopy(opcodes)
        mutate(candidate)
        expect_reject(
            lambda candidate=candidate: validate_complete_opcode_rows(candidate),
            name,
            OpcodeContractReject,
        )

    before_generic_fault = rejected
    try:
        expect_reject(
            lambda: {}["missing"],
            "generic_key_error_must_not_count",
        )
    except HarnessReject:
        pass
    else:
        raise HarnessReject("generic KeyError counted as typed rejection")
    require(
        rejected == before_generic_fault,
        "generic harness fault changed negative count",
        HarnessReject,
    )

    first_node_offset = 42
    _, first_node_offset = read_string(template, first_node_offset)
    _, first_node_offset = read_string(template, first_node_offset)
    _, first_node_offset = read_u16(template, first_node_offset)
    template_mutations = {
        "template_truncated": template[:-1],
        "template_trailing": template + b"\0",
        "template_magic": bytes([template[0] ^ 0xFF]) + template[1:],
        "template_version": template[:4] + b"\0\2" + template[6:],
        "template_outcome": template[:40] + b"\0" + template[41:],
        "template_first_local_id": (
            template[:first_node_offset]
            + b"\0\2"
            + template[first_node_offset + 2:]
        ),
        "template_first_opcode": (
            template[:first_node_offset + 2]
            + b"\xff\xff"
            + template[first_node_offset + 4:]
        ),
    }
    for name, candidate in template_mutations.items():
        expect_reject(
            lambda candidate=candidate: parse_template(
                candidate,
                opcode_names,
                formal["template_binary_v1"],
            ),
            name,
        )

    digest_mutation = bytearray(template)
    digest_mutation[8] ^= 0xFF
    expect_reject(
        lambda: require_template_program_equal(
            parse_template(bytes(digest_mutation), opcode_names, binary_contract),
            first_program,
            binary_contract,
        ),
        "template_program_digest",
    )

    field_mutations = {
        "program_selector": lambda candidate: candidate.__setitem__(
            "selector_case", "MUTATED_SELECTOR"
        ),
        "program_child_role": lambda candidate: candidate["nodes"][0][
            "child_roles"
        ].append("MUTATED_ROLE"),
        "program_immediate_binding": lambda candidate: candidate["nodes"][0][
            "immediate_bindings"
        ].append("MUTATED_BINDING"),
        "program_cleanup_mode": lambda candidate: candidate["cleanup"].__setitem__(
            "mode", "EXIT_TO_FUNCTION"
        ),
        "program_capability_codec": lambda candidate: candidate["nodes"][0].__setitem__(
            "immediate_codec", "CAPABILITY_REF"
        ),
        "program_evaluation": lambda candidate: candidate.__setitem__(
            "evaluation", "REVERSED_CHILD_ORDER"
        ),
        "program_cleanup_algorithm": lambda candidate: candidate["cleanup"].__setitem__(
            "algorithm", "DERIVE_CLEANUPS"
        ),
        "program_invariants": lambda candidate: candidate["invariants"].append(
            "MUTATED_INVARIANT"
        ),
        "program_token": lambda candidate: candidate.__setitem__(
            "token", "MUTATED_TOKEN"
        ),
    }
    for name, mutate in field_mutations.items():
        candidate = copy.deepcopy(first_program)
        mutate(candidate)
        expect_reject(
            lambda candidate=candidate: require_template_program_equal(
                decoded_template,
                candidate,
                binary_contract,
            ),
            name,
        )

    effect_instruction = copy.deepcopy(
        formal["programs"]["effect_rule"][
            "EXACT_FLOOR_CHILD_CONTRACT_UNION"
        ]["code"][0]
    )
    effect_instruction["actual"]["path"] = "NODE.result_type"
    vm = formal["vm"]
    path_types = {row["path"]: row["type"] for row in vm["context_paths"]}
    typed_views = {
        row["name"]: (
            row["key_types"],
            row["result_type"],
            {field["name"]: field["type"] for field in row["result_fields"]},
        )
        for row in formal["environment_v1"]["views"]
    }
    expect_reject(
        lambda: validate_instruction_types(
            effect_instruction,
            path_types,
            typed_views,
        ),
        "effect_type_substitution",
    )
    ownership_instruction = copy.deepcopy(
        formal["programs"]["ownership_rule"]["BORROW"]["code"][0]
    )
    ownership_instruction["value"]["path"] = "NODE.effect_bits"
    expect_reject(
        lambda: validate_instruction_types(
            ownership_instruction,
            path_types,
            typed_views,
        ),
        "ownership_type_substitution",
    )
    expect_reject(
        lambda: infer_type(
            {
                "expr": "CONST",
                "type": "U8",
                "value": 256,
            },
            {},
            {},
        ),
        "vm_constant_type_overflow",
    )
    expect_reject(
        lambda: infer_type(
            {
                "expr": "APPLY",
                "fn": "SHA256",
                "args": [],
            },
            {},
            {},
        ),
        "vm_apply_arity",
    )
    expect_reject(
        lambda: require(
            formal["provenance"]["frontend_source_sha256"]
            == hashlib.sha256(raw_for(FRONTEND) + b"\n").hexdigest(),
            "mutated frontend source accepted",
        ),
        "frontend_source_field",
    )
    second_vector = goldens["frontend_lowering_golden_vectors"][1]
    second_program = formal["frontend_programs"][second_vector["program_ref"]]
    expect_reject(
        lambda: require_template_program_equal(
            decoded_template,
            second_program,
            binary_contract,
        ),
        "program_golden_disagreement",
    )

    artifact_mutations: dict[str, bytes] = {
        "artifact_truncated": artifact[:-1],
        "artifact_trailing": artifact + b"\0",
    }
    for name, offset in {
        "artifact_magic": 0,
        "artifact_total": 39,
        "artifact_opcode": 72,
        "artifact_directory_digest": 168,
        "artifact_tag": 384,
        "artifact_ordinal": 391,
        "artifact_offset": 399,
        "artifact_payload_digest": 416,
        "artifact_payload": 1152,
    }.items():
        candidate = bytearray(artifact)
        candidate[offset] ^= 0xFF
        artifact_mutations[name] = bytes(candidate)
    for name, candidate in artifact_mutations.items():
        expect_reject(
            lambda candidate=candidate: parse_artifact(
                candidate,
                closure,
                sha(OPCODE),
            ),
            name,
        )
    require(rejected >= 48, "negative self-test coverage is incomplete", HarnessReject)
    return rejected


def main(
    root: Path,
    *,
    self_test: bool = False,
    require_p31: bool = False,
) -> None:
    global CAPTURED_BYTES
    configure_paths(root)
    root_fd = open_repository_root(root)
    git_directory: int | None = None
    authority: P31V3SourceAuthority | None = None
    repository_identity: RepositoryIdentity | None = None
    identity_before: RepositoryIdentity | None = None
    p31_capture: P31InputCapture | None = None
    p31_captured: dict[str, bytes] | None = None
    try:
        authority = load_p31_v3_source_authority(root_fd)
        p31_present = optional_regular_exists(root_fd, P31_HANDOFF_REL)
        capture_paths = tuple(
            sorted(
                CAUSAL_PATHS + ((P31_HANDOFF_REL,) if p31_present else ()),
                key=lambda item: item.encode("utf-8"),
            )
        )
        if p31_present:
            git_directory = open_git_metadata_anchor(root_fd)
            identity_before = resolve_repository_identity_from_anchor(
                root_fd,
                git_directory,
            )
        CAPTURED_BYTES, causal_digest = capture_repository(root_fd, capture_paths)
        require(
            CAPTURED_BYTES[authority.contract_relative] == authority.raw,
            "causal source authority changed after bootstrap",
            P31AuthorityReject,
        )
        if p31_present:
            require(
                git_directory is not None,
                "retained Git metadata anchor disappeared",
                CaptureReject,
            )
            bootstrap_document = parse_p31_v3_markdown(
                CAPTURED_BYTES[P31_HANDOFF_REL],
                authority,
            )
            review_paths = tuple(
                review["path"]
                for review in bootstrap_document.attestation[
                    "independent_reviews"
                ]
            )
            p31_paths = p31_input_paths(
                authority,
                review_paths,
                include_handoff=True,
            )
            p31_capture = capture_p31_v3_input_pair(root_fd, p31_paths)
            p31_captured = p31_capture.raw
            require(
                p31_capture.manifest_read1_sha256
                == p31_capture.manifest_read2_sha256
                and all(
                    p31_captured[relative] == CAPTURED_BYTES[relative]
                    for relative in set(p31_captured).intersection(CAPTURED_BYTES)
                ),
                "P31 v3 authority differs between causal and handoff captures",
                P31AuthorityReject,
            )
            identity_before.verify_retained(root_fd, git_directory)
            identity_after = resolve_repository_identity_from_anchor(
                root_fd,
                git_directory,
            )
            require(
                identity_before == identity_after,
                "Git identity changed across complete causal/P31 capture",
                P31AuthorityReject,
            )
            repository_identity = identity_after
    finally:
        if p31_capture is not None:
            p31_capture.close()
        if identity_before is not None:
            identity_before.close()
        if repository_identity is not None:
            repository_identity.close()
        if git_directory is not None:
            os.close(git_directory)
        os.close(root_fd)
    require(authority is not None, "P31 v3 source authority unavailable")
    validate_causal_contract()
    p31_join = validate_p31_handoff(
        required=require_p31,
        authority=authority,
        repository_identity=repository_identity,
        captured_bytes=p31_captured,
    )
    opcodes = load(OPCODE)
    formal = load(FORMAL)
    schema = load(SCHEMA)
    goldens = load(GOLDENS)
    closure = load(CLOSURE)

    schema_steps = apply_exact_draft202012(schema, formal)
    opcode_names = validate_complete_opcode_rows(opcodes)
    require(
        schema["$schema"] == "https://json-schema.org/draft/2020-12/schema",
        "wrong JSON Schema dialect",
        SchemaReject,
    )
    require(set(formal) == set(schema["required"]), "formal top-level schema closure drift")
    closed_fields = (
        "vm",
        "environment_v1",
        "frontend_selector_contract",
        "template_binary_v1",
        "closure_checks",
    )
    for field in closed_fields:
        require(
            formal[field] == schema["properties"][field]["const"],
            f"formal {field} differs from its closed schema",
        )
    provenance_schema = schema["properties"]["provenance"]
    require(
        set(formal["provenance"]) == set(provenance_schema["required"]),
        "provenance schema closure drift",
    )
    for field, spec in provenance_schema["properties"].items():
        if "const" in spec:
            require(
                formal["provenance"][field] == spec["const"],
                f"provenance {field} differs from schema",
            )
    reference = opcodes["formal_validator_programs"]
    require(reference["sha256"] == sha(FORMAL), "formal digest drift")
    require(reference["schema_sha256"] == sha(SCHEMA), "formal schema digest drift")
    require(goldens["source_contract"]["sha256"] == sha(OPCODE), "golden opcode drift")
    require(goldens["formal_validator_programs"]["sha256"] == sha(FORMAL), "golden formal drift")

    vm = formal["vm"]
    require(vm["kind"] == "BOUNDED_NON_TURING_TYPED_TREE_VM_V1", "wrong VM")
    require(
        all(
            vm[name] == "FORBIDDEN"
            for name in (
                "arbitrary_jumps",
                "recursion",
                "host_callbacks",
                "map_iteration",
            )
        ),
        "VM escape hatch",
    )
    expressions = set(vm["expression_kinds"])
    functions = set(vm["apply_functions"])
    path_types = {row["path"]: row["type"] for row in vm["context_paths"]}
    paths = set(path_types)
    require(len(paths) == len(vm["context_paths"]), "duplicate context path")
    require(
        [row["path_id"] for row in vm["context_paths"]]
        == list(range(1, len(vm["context_paths"]) + 1)),
        "nondense context path IDs",
    )
    require(
        [row["id"] for row in vm["instruction_set"]]
        == list(range(1, len(vm["instruction_set"]) + 1)),
        "nondense instruction IDs",
    )
    require(
        [row["id"] for row in vm["apply_function_set"]]
        == list(range(1, len(vm["apply_function_set"]) + 1))
        and [row["fn"] for row in vm["apply_function_set"]] == vm["apply_functions"],
        "APPLY registry drift",
    )
    instruction_shapes = {
        row["op"]: {"op", *row["required"]}
        for row in vm["instruction_set"]
    }
    require(len(instruction_shapes) == len(vm["instruction_set"]), "duplicate instruction")
    environment = formal["environment_v1"]
    require(
        environment["immutability"] == "SEALED_BEFORE_FIRST_PROGRAM"
        and environment["cardinality"] == "EXACTLY_ONE_OR_INVALID",
        "open EnvironmentV1",
    )
    views = {
        row["name"]: {field["name"] for field in row["result_fields"]}
        for row in environment["views"]
    }
    typed_views = {
        row["name"]: (
            row["key_types"],
            row["result_type"],
            {field["name"]: field["type"] for field in row["result_fields"]},
        )
        for row in environment["views"]
    }
    require(len(views) == len(environment["views"]), "duplicate query view")

    registry = opcodes["validator_rule_registry"]["categories"]
    require(set(registry) == set(formal["programs"]), "category drift")
    used_instructions: set[str] = set()
    used_apply_functions: set[str] = set()
    for category, rows in registry.items():
        programs = formal["programs"][category]
        require({row["token"] for row in rows} == set(programs), "program closure drift")
        for index, row in enumerate(rows, 1):
            require(row["algorithm_id"] == index, "nondense algorithm ID")
            value = programs[row["token"]]
            require(value["algorithm_id"] == index and 0 < len(value["code"]) <= 64, "bad program")
            for instruction in value["code"]:
                op = instruction.get("op")
                require(
                    op in instruction_shapes
                    and set(instruction) == instruction_shapes[op],
                    "bad instruction",
                )
                used_instructions.add(op)
                for field, operand in instruction.items():
                    if field == "op" or isinstance(operand, str):
                        continue
                    if isinstance(operand, list):
                        for item in operand:
                            walk_expression(item, expressions, functions, paths, views)
                    else:
                        walk_expression(operand, expressions, functions, paths, views)
                    used_apply_functions.update(collect_apply_functions(operand))
                validate_instruction_types(instruction, path_types, typed_views)
    frontend_consumers = {row["op"] for row in vm["frontend_instruction_consumers"]}
    require(
        used_instructions | frontend_consumers == set(instruction_shapes),
        "instruction consumer closure drift",
    )
    require(used_apply_functions == functions, "APPLY consumer closure drift")

    source = validate_text_framing(relative_for(FRONTEND), raw_for(FRONTEND))
    require(
        formal["provenance"]["frontend_source_sha256"] == sha(FRONTEND),
        "frontend source digest drift",
    )
    matches = re.findall(
        r"func \([A-Za-z]+ \*([A-Za-z][A-Za-z0-9_]*)\) (stmtNode|exprNode)\(\)",
        source,
    )
    actual = {(name, "Stmt" if kind == "stmtNode" else "Expr") for name, kind in matches}
    projected = {(row["go_type"], row["interface"]) for row in formal["frontend_ast_projection"]}
    require(actual == projected and len(actual) == 37, "frontend AST coverage drift")
    shapes, shape_preimage = frontend_shapes(source, formal["frontend_ast_projection"])
    require(
        shapes == formal["frontend_ast_shape_v1"]["rows"]
        and hashlib.sha256(shape_preimage).hexdigest()
        == formal["frontend_ast_shape_v1"]["sha256"],
        "frontend AST field-shape drift",
    )
    program_refs = {
        ref
        for row in formal["frontend_ast_projection"]
        for ref in row["program_refs"]
    }
    require(program_refs == set(formal["frontend_programs"]), "frontend program closure drift")
    selector = formal["frontend_selector_contract"]
    side_tables = {
        row["name"]: set(row["classes"])
        for row in selector["semantic_side_tables"]
    }
    classifier_cases: dict[str, set[str]] = {}
    for name, spec in selector["classifiers"].items():
        if "cases" in spec:
            classifier_cases[name] = set(spec["cases"])
        elif "cross_product" in spec:
            classifier_cases[name] = {
                f"{left}_{right}"
                for left in spec["cross_product"]["lvalue_class"]
                for right in spec["cross_product"]["assignment_form"]
            }
        elif spec["cases_from"] == "RemoteCallClassV1.classes":
            classifier_cases[name] = side_tables["RemoteCallClassV1"]
        else:
            require(
                spec["cases_from"] == "RemoteAggregateClassV1.classes",
                "unknown selector class source",
            )
            classifier_cases[name] = side_tables["RemoteAggregateClassV1"]
    for row in formal["frontend_ast_projection"]:
        selected = {
            formal["frontend_programs"][token]["selector_case"]
            for token in row["program_refs"]
        }
        require(selected == classifier_cases[row["selector"]], "selector case drift")
        require(
            all(
                formal["frontend_programs"][token]["ast_type"] == row["go_type"]
                for token in row["program_refs"]
            ),
            "selector AST type drift",
        )

    vectors = goldens["frontend_lowering_golden_vectors"]
    require(len(vectors) == len(program_refs), "frontend vector coverage drift")
    for index, vector in enumerate(vectors, 1):
        raw = bytes.fromhex("".join(vector["encoded_hex_chunks"]))
        require(hashlib.sha256(raw).hexdigest() == vector["sha256"], "template digest drift")
        decoded = parse_template(raw, opcode_names, formal["template_binary_v1"])
        expected = formal["frontend_programs"][vector["program_ref"]]
        require_template_program_equal(
            decoded,
            expected,
            formal["template_binary_v1"],
        )
        require(decoded["program_id"] == index, "template program ID drift")
        try:
            parse_template(raw[:-1], opcode_names, formal["template_binary_v1"])
        except SemanticContractReject:
            pass
        else:
            raise ValueError("template truncation accepted")

    coverage = goldens["typed_vm_required_coverage"]
    require(len(coverage["instructions"]) == len(instruction_shapes), "instruction coverage drift")
    require(len(coverage["expressions"]) == len(expressions), "expression coverage drift")
    require(len(coverage["apply_functions"]) == len(functions), "function coverage drift")
    require(len(coverage["queries"]) == len(views), "query coverage drift")
    require(
        len(coverage["required_independent_implementations"]) == 2
        and all(
            row["status"] == "REQUIRED_BY_IMPLEMENTATION_TASK_NOT_CURRENT_EVIDENCE"
            for row in coverage["required_independent_implementations"]
        ),
        "independent interpreter requirement drift",
    )

    artifact = goldens["closure_artifact_golden_vectors"][0]["artifact"]
    artifact_raw = bytes.fromhex("".join(artifact["encoded_hex_chunks"]))
    require(hashlib.sha256(artifact_raw).hexdigest() == artifact["sha256"], "artifact digest drift")
    parse_artifact(artifact_raw, closure, sha(OPCODE))

    negative_mutations = (
        negative_self_test(opcodes, formal, schema, goldens, closure)
        if self_test
        else 0
    )
    rule_programs = sum(len(value) for value in formal["programs"].values())
    result = {
        "status": "STRUCTURAL_BASELINE_NONPROMOTABLE",
        "claim_scope": "PLAN_CONSISTENT_NO_PRODUCTION_VM_EVIDENCE",
        "schema_engine": "tetra.p74.exact-draft2020-12-engine.v1",
        "schema_evaluation_steps": schema_steps,
        "causal_base_file_count": EXPECTED_CAUSAL_PATH_COUNT,
        "causal_optional_join_file_count": int(p31_present),
        "causal_captured_file_count": len(capture_paths),
        "causal_set_sha256": causal_digest,
        "p31_v3_join": p31_join,
        "go_product_interpreter": "PLANNED_NOT_IMPLEMENTED",
        "python_independent_interpreter": "PLANNED_NOT_IMPLEMENTED",
        "opcode_sha256": sha(OPCODE),
        "formal_sha256": sha(FORMAL),
        "schema_sha256": sha(SCHEMA),
        "goldens_sha256": sha(GOLDENS),
        "frontend_types": len(projected),
        "frontend_programs": len(program_refs),
        "validator_programs": rule_programs,
        "rule_programs": rule_programs,
        "negative_mutations": negative_mutations,
        "query_views": len(views),
    }
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=DEFAULT_ROOT)
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--json", action="store_true")
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--capture-p31-v3", action="store_true")
    action.add_argument("--verify-p31-v3", action="store_true")
    action.add_argument("--print-p31-v3-schema", action="store_true")
    parser.add_argument("--require-p31-v3", action="store_true")
    parser.add_argument("--p31-review", action="append", default=[])
    parser.add_argument("--p31-unresolved-p0", type=int)
    parser.add_argument("--p31-unresolved-p1", type=int)
    parser.add_argument("--p31-write-scope-quiet", action="store_true")
    arguments = parser.parse_args()
    try:
        capture_only_options = (
            bool(arguments.p31_review)
            or arguments.p31_unresolved_p0 is not None
            or arguments.p31_unresolved_p1 is not None
            or arguments.p31_write_scope_quiet
        )
        require(
            arguments.capture_p31_v3
            or not capture_only_options,
            "P31 v3 capture options require --capture-p31-v3",
            P31AuthorityReject,
        )
        require(
            not arguments.require_p31_v3
            or not (
                arguments.capture_p31_v3
                or arguments.verify_p31_v3
                or arguments.print_p31_v3_schema
            ),
            "--require-p31-v3 belongs only to structural validation mode",
            P31AuthorityReject,
        )
        if arguments.capture_p31_v3:
            document = capture_p31_v3(
                arguments.root,
                review_specs=arguments.p31_review,
                unresolved_p0=arguments.p31_unresolved_p0,
                unresolved_p1=arguments.p31_unresolved_p1,
                write_scope_quiet=arguments.p31_write_scope_quiet,
            )
            print(
                json.dumps(
                    {
                        "status": "P31_V3_INSTALLED_CREATE_ONCE",
                        "path": P31_HANDOFF_REL,
                        "bytes": len(document.raw),
                    },
                    sort_keys=True,
                )
            )
        elif arguments.verify_p31_v3:
            document = verify_existing_p31_v3(arguments.root)
            print(
                json.dumps(
                    {
                        "status": "BOUND_CURRENT_GENERATION_V3",
                        "path": P31_HANDOFF_REL,
                        "repository_object_format": document.attestation[
                            "repository"
                        ]["object_format"],
                    },
                    sort_keys=True,
                )
            )
        elif arguments.print_p31_v3_schema:
            configure_paths(arguments.root)
            root_descriptor = open_repository_root(arguments.root)
            try:
                source_authority = load_p31_v3_source_authority(root_descriptor)
            finally:
                os.close(root_descriptor)
            sys.stdout.buffer.write(
                p31_jcs_bytes(source_authority.attestation_schema) + b"\n"
            )
        else:
            main(
                arguments.root,
                self_test=arguments.self_test,
                require_p31=arguments.require_p31_v3,
            )
    except P74Reject as error:
        print(f"{type(error).__name__}: {error}", file=sys.stderr)
        raise SystemExit(1) from None
    except Exception as error:
        print(f"INTERNAL_HARNESS:{type(error).__name__}", file=sys.stderr)
        raise SystemExit(2) from None
