#!/usr/bin/env python3
"""V1-011 exact Surface replay tests."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/replay-v1-011-surface.py"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "replay_v1_011_surface", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V1-011 replay module is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def fixture_authority() -> dict:
    return {
        "schema": "tetra.v1.surface-import-authority.v1",
        "source": {
            "commit": "a" * 40,
            "tree": "b" * 40,
            "status_sha256": "c" * 64,
            "binary_diff_sha256": "d" * 64,
            "untracked_names_sha256": "e" * 64,
        },
        "classification_policy": {
            "workflow_state": ["GOAL.md"],
            "versioned_doc_prefixes": ["docs/"],
            "test_rules": ["suffix:_test.go"],
            "default": "SOURCE",
            "excluded_classes": ["WORKFLOW_STATE"],
        },
        "rows": [
            {
                "path": "GOAL.md",
                "status": " M",
                "origin": "tracked",
                "operation": "UPSERT",
                "classification": "WORKFLOW_STATE",
                "included": False,
                "mode_octal": "100644",
                "bytes_u64": "8",
                "sha256": digest(b"external"),
            },
            {
                "path": "delete.txt",
                "status": " D",
                "origin": "tracked",
                "operation": "DELETE",
                "classification": "SOURCE",
                "included": True,
                "mode_octal": "100644",
                "terminal_state": "must_be_absent_after_replay",
            },
            {
                "path": "new.txt",
                "status": "??",
                "origin": "untracked",
                "operation": "UPSERT",
                "classification": "SOURCE",
                "included": True,
                "mode_octal": "100644",
                "bytes_u64": "3",
                "sha256": digest(b"new"),
            },
            {
                "path": "tracked.txt",
                "status": " M",
                "origin": "tracked",
                "operation": "UPSERT",
                "classification": "SOURCE",
                "included": True,
                "mode_octal": "100755",
                "bytes_u64": "7",
                "sha256": digest(b"changed"),
            },
        ],
        "row_count": 4,
        "included_count": 3,
        "excluded_count": 1,
        "upsert_count": 2,
        "delete_count": 1,
    }


class V1011SurfaceReplayTest(unittest.TestCase):
    def test_direct_replay_rejects_descendant_destination(self):
        module = load_module()
        completed = mock.Mock(returncode=0, stdout="f" * 40 + "\n", stderr="")
        with mock.patch.object(module.subprocess, "run", return_value=completed):
            with self.assertRaisesRegex(
                module.ReplayFailure, "three-way merge"
            ):
                module._verify_exact_destination_base(
                    Path("/destination"), fixture_authority()
                )

    def test_replay_applies_exact_bytes_deletion_and_preserves_goal(self):
        module = load_module()
        with tempfile.TemporaryDirectory() as temp:
            base = Path(temp)
            source, destination = base / "source", base / "destination"
            source.mkdir()
            destination.mkdir()
            (source / "GOAL.md").write_bytes(b"external")
            (source / "new.txt").write_bytes(b"new")
            (source / "tracked.txt").write_bytes(b"changed")
            (source / "tracked.txt").chmod(0o755)
            (destination / "GOAL.md").write_bytes(b"protected")
            (destination / "delete.txt").write_bytes(b"delete")
            (destination / "tracked.txt").write_bytes(b"old")
            policy = destination / "docs/contracts/surface/policy.json"
            manifest = destination / ".workflow/surface/manifest.json"

            result = module.replay(
                source, destination, fixture_authority(), policy, manifest
            )
            self.assertEqual(result["status"], "PASS")
            self.assertEqual((destination / "GOAL.md").read_bytes(), b"protected")
            self.assertFalse((destination / "delete.txt").exists())
            self.assertEqual((destination / "new.txt").read_bytes(), b"new")
            self.assertEqual((destination / "tracked.txt").read_bytes(), b"changed")
            self.assertEqual((destination / "tracked.txt").stat().st_mode & 0o777, 0o755)
            self.assertEqual(json.loads(policy.read_text())["schema"], "tetra.v1.surface-input-policy.v1")
            self.assertEqual(json.loads(manifest.read_text())["replayed_count"], 3)
            module.check_replay(
                source, destination, fixture_authority(), policy, manifest
            )

    def test_source_digest_mismatch_leaves_destination_unchanged(self):
        module = load_module()
        with tempfile.TemporaryDirectory() as temp:
            base = Path(temp)
            source, destination = base / "source", base / "destination"
            source.mkdir()
            destination.mkdir()
            (source / "GOAL.md").write_bytes(b"external")
            (source / "new.txt").write_bytes(b"bad")
            (source / "tracked.txt").write_bytes(b"changed")
            (source / "tracked.txt").chmod(0o755)
            (destination / "GOAL.md").write_bytes(b"protected")
            (destination / "delete.txt").write_bytes(b"delete")
            (destination / "tracked.txt").write_bytes(b"old")
            before = {
                path.name: path.read_bytes()
                for path in destination.iterdir()
                if path.is_file()
            }
            with self.assertRaises(module.ReplayFailure):
                module.replay(
                    source,
                    destination,
                    fixture_authority(),
                    destination / "policy.json",
                    destination / "manifest.json",
                )
            after = {
                path.name: path.read_bytes()
                for path in destination.iterdir()
                if path.is_file()
            }
            self.assertEqual(after, before)

    def test_apply_failure_rolls_back_prior_changes(self):
        module = load_module()
        with tempfile.TemporaryDirectory() as temp:
            base = Path(temp)
            source, destination = base / "source", base / "destination"
            source.mkdir()
            destination.mkdir()
            (source / "GOAL.md").write_bytes(b"external")
            (source / "new.txt").write_bytes(b"new")
            (source / "tracked.txt").write_bytes(b"changed")
            (source / "tracked.txt").chmod(0o755)
            (destination / "GOAL.md").write_bytes(b"protected")
            (destination / "delete.txt").write_bytes(b"delete")
            (destination / "tracked.txt").write_bytes(b"old")
            original = module._install_file
            calls = 0

            def fail_second(*args, **kwargs):
                nonlocal calls
                calls += 1
                if calls == 2:
                    raise OSError("injected apply failure")
                return original(*args, **kwargs)

            with mock.patch.object(module, "_install_file", side_effect=fail_second):
                with self.assertRaises(OSError):
                    module.replay(
                        source,
                        destination,
                        fixture_authority(),
                        destination / "policy.json",
                        destination / "manifest.json",
                    )
            self.assertEqual((destination / "GOAL.md").read_bytes(), b"protected")
            self.assertEqual((destination / "delete.txt").read_bytes(), b"delete")
            self.assertEqual((destination / "tracked.txt").read_bytes(), b"old")
            self.assertFalse((destination / "new.txt").exists())


if __name__ == "__main__":
    unittest.main()
