#!/usr/bin/env python3
"""Frozen V1-011 Surface import authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/capture-v1-011-surface-authority.py"
AUTHORITY = (
    ROOT
    / "docs/contracts/release/v1-011-surface-import-authority.v1.json"
)
SURFACE = Path(
    "/home/tetra/.codex/worktrees/Tetra_Language/codex-surface-2"
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "capture_v1_011_surface_authority", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V1-011 authority capture module is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class V1011SurfaceAuthorityTest(unittest.TestCase):
    def test_published_authority_matches_exact_frozen_snapshot(self):
        module = load_module()
        published = json.loads(AUTHORITY.read_text(encoding="utf-8"))
        captured = module.capture_authority(SURFACE)
        self.assertEqual(published, captured)
        module.validate_authority(captured)
        self.assertEqual(captured["source"]["commit"], "383384adc0589d7535fc1e236620b72fdf87bc1b")
        self.assertEqual(captured["source"]["tree"], "2dbbb779aa765d191b715307a221bde263787237")
        self.assertEqual(captured["source"]["status_sha256"], "78725f2a67895077ebb0ffcc75e245c7604e2600c1f58ef2351434da51176aa0")
        self.assertEqual(captured["source"]["binary_diff_sha256"], "95b8812fd994f90057b572bb7e48811201e0d104d56dafa3ff3504461831e507")
        self.assertEqual(captured["source"]["untracked_names_sha256"], "f8432ad7b0b4c03dabd747478cea9ce97e6e1f5e271ff0e59ed660e65e8758f5")
        self.assertEqual(captured["row_count"], 415)
        self.assertEqual(captured["included_count"], 414)
        self.assertEqual(captured["excluded_count"], 1)
        modes = {row["path"]: row["mode_octal"] for row in captured["rows"]}
        self.assertEqual(
            modes["scripts/release/surface/surface-dev-workflow-smoke.sh"],
            "100755",
        )

    def test_goal_is_the_only_excluded_path(self):
        module = load_module()
        authority = module.capture_authority(SURFACE)
        excluded = [row for row in authority["rows"] if not row["included"]]
        self.assertEqual(
            excluded,
            [{
                "path": "GOAL.md",
                "status": " M",
                "origin": "tracked",
                "operation": "UPSERT",
                "classification": "WORKFLOW_STATE",
                "included": False,
                "mode_octal": "100644",
                "bytes_u64": excluded[0]["bytes_u64"],
                "sha256": excluded[0]["sha256"],
            }],
        )

    def test_classification_is_total_and_deterministic(self):
        module = load_module()
        self.assertEqual(module.classify_path("GOAL.md"), ("WORKFLOW_STATE", False))
        self.assertEqual(module.classify_path("docs/a.md"), ("VERSIONED_DOC", True))
        self.assertEqual(module.classify_path("a/testdata/x"), ("TEST", True))
        self.assertEqual(module.classify_path("a/x_test.go"), ("TEST", True))
        self.assertEqual(module.classify_path("benchmarks/x.tetra"), ("TEST", True))
        self.assertEqual(module.classify_path("compiler/x.go"), ("SOURCE", True))

    def test_symlink_snapshot_fails_closed(self):
        module = load_module()
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "target").write_text("target", encoding="utf-8")
            (root / "link").symlink_to("target")
            with self.assertRaises(module.AuthorityFailure):
                module._row_for_path(root, "??", "link")


if __name__ == "__main__":
    unittest.main()
