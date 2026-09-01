#!/usr/bin/env python3
"""Product Orchestration V102 canonical JSON successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v102.py"
V101_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v101.json"
V101_MANIFEST_SHA256 = (
    "a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93"
)
_MODULE = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v102_test", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V102 canonical JSON renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


class ProductOrchestrationV102CanonicalJSONSuccessorTest(unittest.TestCase):
    def test_v101_and_v102_manifests_are_exact_immutable_bytes(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V101_MANIFEST.read_bytes()).hexdigest(),
            V101_MANIFEST_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / module.ACTIVE_POINTER).read_bytes()).hexdigest(),
            "9486fd65599a9f04f4873535f9e042894a91db852e18885595bb4ec08e710b9a",
        )

    def test_v102_content_rows_are_exact_and_canonical(self):
        module = load_module()
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_bytes())
        self.assertEqual(manifest["content_row_count"], len(module.OUTPUT_ORDER) - 1)
        for path, row in zip(
            module.OUTPUT_ORDER[:-1],
            manifest["content_rows"],
            strict=True,
        ):
            payload = (ROOT / path).read_bytes()
            self.assertEqual(row, {
                "path": path,
                "bytes_u64": str(len(payload)),
                "sha256": hashlib.sha256(payload).hexdigest(),
            })
            if path == module.OUTPUT_ORDER[12]:
                self.assertTrue(payload.startswith(b"# Tetra v1"))
                continue
            self.assertEqual(
                payload,
                module._json_bytes(json.loads(payload), canonical=True),
            )

    def test_v102_records_the_exact_v1_002_delta_and_closure(self):
        module = load_module()
        task_io = json.loads((ROOT / module.OUTPUT_ORDER[1]).read_bytes())
        task = next(
            row
            for row in task_io["tasks"]
            if row["task_id"] == module.TASK_ID
        )
        self.assertEqual(task["negative_tests"].count(module.NEGATIVE_ROW), 1)
        graph = json.loads((ROOT / module.OUTPUT_ORDER[0]).read_bytes())
        invalidation = json.loads((ROOT / module.OUTPUT_ORDER[6]).read_bytes())
        nodes, edges, order = module._PHASE_PROJECTION(graph)
        expected = module._descendants(
            nodes, edges, order, module.SOURCE_PHASE
        )
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["source_phase_ids"], [module.SOURCE_PHASE])
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 252)
        self.assertEqual(expected[0], "V1-002#implementation")

    def test_v102_pointer_is_the_exact_immutable_v103_predecessor(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads(
            (
                ROOT / "docs/contracts/release/v1-authority-manifest.v102.json"
            ).read_bytes()
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 102)
        self.assertEqual(manifest["predecessor"]["path"], module.V101_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V101_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
