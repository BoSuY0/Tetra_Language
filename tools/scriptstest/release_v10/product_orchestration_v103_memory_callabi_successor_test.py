#!/usr/bin/env python3
"""Immutable Product Orchestration V103 Memory CallABI successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v103.py"
V102_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v102.json"
V102_MANIFEST_SHA256 = (
    "9486fd65599a9f04f4873535f9e042894a91db852e18885595bb4ec08e710b9a"
)
V103_MANIFEST_SHA256 = (
    "563f31da8a741bef9370b0a9a8aada4421f517c45f57a454499b9d56c3f045b5"
)
_MODULE = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v103_test",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V103 Memory CallABI renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


class ProductOrchestrationV103MemoryCallABISuccessorTest(unittest.TestCase):
    def test_v102_and_v103_manifests_are_exact_immutable_bytes(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V102_MANIFEST.read_bytes()).hexdigest(),
            V102_MANIFEST_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / module.ACTIVE_POINTER).read_bytes()).hexdigest(),
            V103_MANIFEST_SHA256,
        )

    def test_v103_content_rows_are_exact_and_canonical(self):
        module = load_module()
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_bytes())
        self.assertEqual(manifest["content_row_count"], len(module.OUTPUT_ORDER) - 1)
        for path, row in zip(
            module.OUTPUT_ORDER[:-1],
            manifest["content_rows"],
            strict=True,
        ):
            payload = (ROOT / path).read_bytes()
            self.assertEqual(
                row,
                {
                    "path": path,
                    "bytes_u64": str(len(payload)),
                    "sha256": hashlib.sha256(payload).hexdigest(),
                },
            )
            if path == module.OUTPUT_ORDER[12]:
                self.assertTrue(payload.startswith(b"# Tetra v1"))
                continue
            self.assertEqual(
                payload,
                module._json_bytes(json.loads(payload), canonical=True),
            )

    def test_v103_source_rows_and_generation_digest_are_self_consistent(self):
        module = load_module()
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_bytes())
        source_rows = manifest["source_rows"]
        self.assertEqual(manifest["source_row_count"], len(module.SOURCE_PATHS))
        self.assertEqual(
            [row["path"] for row in source_rows],
            list(module.SOURCE_PATHS),
        )
        for row in source_rows:
            self.assertGreater(int(row["bytes_u64"]), 0)
            self.assertEqual(len(row["sha256"]), 64)
            int(row["sha256"], 16)
        digest = hashlib.sha256(
            b"tetra-product-orchestration-v103\0"
            + b"".join(
                bytes.fromhex(row["sha256"])
                for row in [*manifest["content_rows"], *source_rows]
            )
        ).hexdigest()
        self.assertEqual(manifest["generation_sha256"], digest)

    def test_v103_records_the_exact_v1_013_delta_and_closure(self):
        module = load_module()
        graph = json.loads((ROOT / module.OUTPUT_ORDER[0]).read_bytes())
        invalidation = json.loads((ROOT / module.OUTPUT_ORDER[6]).read_bytes())
        nodes, edges, order = module._PHASE_PROJECTION(graph)
        expected = module._descendants(nodes, edges, order, module.SOURCE_PHASE)
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["source_phase_ids"], [module.SOURCE_PHASE])
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 250)
        self.assertEqual(expected[0], "V1-013#implementation")
        self.assertFalse(successor["prior_product_evidence_reusable"])

    def test_v103_pointer_is_the_exact_immutable_v104_predecessor(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_bytes())
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 103)
        self.assertEqual(manifest["predecessor"]["path"], module.V102_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"],
            V102_MANIFEST_SHA256,
        )


if __name__ == "__main__":
    unittest.main()
