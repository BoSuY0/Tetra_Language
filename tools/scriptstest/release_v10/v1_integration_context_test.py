#!/usr/bin/env python3
"""Contract checks for the isolated V1 integration context records."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import struct
import subprocess
import unittest


ROOT = Path(__file__).resolve().parents[3]
CONTEXT = ROOT / ".workflow/tetra-v1-integration/execution-context.json"
WORKTREE = ROOT / ".workflow/tetra-v1-integration/worktree.json"
WRAPPER = ROOT / "tools/bootstrap/v1-toolchain.sh"
PRE_EDIT_HEAD = "31698ec03f5e43c800cbac7e9792f2efdfca51f4"
PRE_EDIT_TREE = "7c13c13a5b787c36651620eb3326f79b5be765a2"
EMPTY_SHA256 = hashlib.sha256(b"").hexdigest()


def canonical(value: object) -> bytes:
    return json.dumps(
        value,
        ensure_ascii=False,
        sort_keys=True,
        separators=(",", ":"),
    ).encode("utf-8")


def object_id(domain: str, body: dict[str, object]) -> str:
    payload = canonical(body)
    framed = domain.encode("ascii") + b"\0" + struct.pack(">Q", len(payload)) + payload
    return hashlib.sha256(framed).hexdigest()


def load_canonical(path: Path) -> dict[str, object]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != canonical(value):
        raise AssertionError(f"{path} is not canonical JSON")
    return value


class V1IntegrationContextTest(unittest.TestCase):
    def test_execution_context_is_confined_and_producer_bound(self):
        context = load_canonical(CONTEXT)
        self.assertEqual(
            set(context),
            {
                "branch", "context_id", "execution_cwd", "integration_root",
                "lock_path", "lock_state", "nonclaims", "producer_task_id",
                "schema", "schema_version", "source_root", "source_root_access",
                "toolchain_wrapper", "toolchain_wrapper_sha256", "write_scope",
            },
        )
        self.assertEqual(context["schema"], "tetra.v1.integration-execution-context.v1")
        self.assertEqual(context["schema_version"], 1)
        self.assertEqual(context["producer_task_id"], "V1-000")
        self.assertEqual(context["branch"], "codex/tetra-v1-implementation")
        self.assertEqual(context["integration_root"], str(ROOT))
        self.assertEqual(context["execution_cwd"], str(ROOT))
        self.assertNotEqual(context["source_root"], context["integration_root"])
        self.assertEqual(context["source_root_access"], "READ_ONLY_PROVENANCE")
        self.assertEqual(context["write_scope"], "INTEGRATION_ROOT_ONLY")
        self.assertEqual(context["lock_state"], "PENDING_EXTERNAL_V1_000A_V1_000B")
        self.assertEqual(
            context["toolchain_wrapper_sha256"],
            hashlib.sha256(WRAPPER.read_bytes()).hexdigest(),
        )
        body = dict(context)
        observed = body.pop("context_id")
        self.assertEqual(
            observed,
            object_id("tetra.v1.integration-execution-context.v1", body),
        )

    def test_worktree_record_binds_clean_pre_edit_state_and_context(self):
        context_raw = CONTEXT.read_bytes()
        record = load_canonical(WORKTREE)
        self.assertEqual(
            set(record),
            {
                "branch", "execution_context", "execution_context_sha256",
                "integration_root", "pre_edit_head", "pre_edit_status",
                "pre_edit_status_sha256", "pre_edit_tree", "producer_task_id",
                "record_id", "schema", "schema_version", "toolchain_wrapper",
                "toolchain_wrapper_sha256", "user_worktree_reused",
            },
        )
        self.assertEqual(record["schema"], "tetra.v1.integration-worktree.v1")
        self.assertEqual(record["schema_version"], 1)
        self.assertEqual(record["producer_task_id"], "V1-000")
        self.assertEqual(record["branch"], "codex/tetra-v1-implementation")
        self.assertEqual(record["integration_root"], str(ROOT))
        self.assertEqual(record["pre_edit_head"], PRE_EDIT_HEAD)
        self.assertEqual(record["pre_edit_tree"], PRE_EDIT_TREE)
        self.assertEqual(record["pre_edit_status"], "")
        self.assertEqual(record["pre_edit_status_sha256"], EMPTY_SHA256)
        self.assertFalse(record["user_worktree_reused"])
        self.assertEqual(
            record["execution_context_sha256"],
            hashlib.sha256(context_raw).hexdigest(),
        )
        self.assertEqual(
            record["toolchain_wrapper_sha256"],
            hashlib.sha256(WRAPPER.read_bytes()).hexdigest(),
        )
        body = dict(record)
        observed = body.pop("record_id")
        self.assertEqual(observed, object_id("tetra.v1.integration-worktree.v1", body))

    def test_pre_edit_commit_and_tree_remain_in_repository(self):
        result = subprocess.run(
            ["git", "cat-file", "-e", f"{PRE_EDIT_HEAD}^{{commit}}"],
            cwd=ROOT,
            check=False,
        )
        self.assertEqual(result.returncode, 0)
        tree = subprocess.check_output(
            ["git", "rev-parse", f"{PRE_EDIT_HEAD}^{{tree}}"],
            cwd=ROOT,
            text=True,
        ).strip()
        self.assertEqual(tree, PRE_EDIT_TREE)


if __name__ == "__main__":
    unittest.main()
