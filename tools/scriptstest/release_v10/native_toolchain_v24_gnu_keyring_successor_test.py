#!/usr/bin/env python3
"""Native V24 GNU keyring identity successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v24_source_capture.py"
V23 = ROOT / "docs/architecture/native_toolchain_capsule_v23.md"
V24 = ROOT / "docs/architecture/native_toolchain_capsule_v24.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v23/failed-attempts/"
    "HOST_I-V125-89af4015-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v23/diagnostics/"
    "gnu-keyring-mutation-v126.v1.json"
)
V23_SHA256 = "d9a0fca925e118d8b1643558a9385e2e98563e40174cf3c8d9ab86605b0ec15e"
FAILURE_SHA256 = "d5b33c36872eddac2436526b8678d6ca1a204f35537f77598523b91e4b42f35c"
DIAGNOSTIC_SHA256 = "cc3d39e9a29ffc5443fa2944c1439fbba6d29304d3969ba732fa0b005ae05579"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v24_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V24 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV24GNUKeyringSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V23.read_bytes()).hexdigest(), V23_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(
            hashlib.sha256(DIAGNOSTIC.read_bytes()).hexdigest(), DIAGNOSTIC_SHA256
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        authority = V24.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V24`", authority)
        self.assertIn(f"Parent SHA-256: `{V23_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v125_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_ARTIFACT_SIZE_MISMATCH")
        self.assertEqual(failure["failure_message"], "source artifact size mismatch")
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

    def test_receipt_free_diagnostic_is_not_promotion_evidence(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertFalse(diagnostic["external_upload_performed"])
        self.assertEqual(diagnostic["publication_state"], "NO_PUBLICATION")
        self.assertEqual(
            diagnostic["predecessor_identity"],
            {
                "object_id": "AUTH-GNU-KEYRING",
                "origin": "https://ftp.gnu.org",
                "path": "/gnu/gnu-keyring.gpg",
                "bytes": self.module.GNU_KEYRING_PREDECESSOR_BYTES,
                "sha256": self.module.GNU_KEYRING_PREDECESSOR_SHA256,
            },
        )
        self.assertEqual(
            diagnostic["observed_identity"]["bytes"], self.module.GNU_KEYRING_BYTES
        )
        self.assertEqual(
            diagnostic["observed_identity"]["sha256"], self.module.GNU_KEYRING_SHA256
        )

    def test_rendered_files_are_current_and_schema_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, str(relative))
        identity_registry = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"], str(relative))
            self.assertIn(schema["$id"], identity_registry, str(relative))

    def test_v24_changes_only_the_five_gnu_keyring_identities(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(
            current_plan["derivation_rules"], predecessor_plan["derivation_rules"]
        )
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])

        predecessor_rows = {
            row["source_id"]: row for row in predecessor_plan["literal_rows"]
        }
        current_rows = {row["source_id"]: row for row in current_plan["literal_rows"]}
        self.assertEqual(set(current_rows), set(predecessor_rows))
        changed = set()
        for source_id, current in current_rows.items():
            predecessor = predecessor_rows[source_id]
            if source_id not in self.module.GNU_SOURCE_IDS:
                self.assertEqual(current, predecessor, source_id)
                continue
            changed.add(source_id)
            normalized = copy.deepcopy(current)
            normalized["row_id"] = predecessor["row_id"]
            current_keyring = next(
                item for item in normalized["authentication_objects"]
                if item["object_id"] == self.module.GNU_KEYRING_OBJECT_ID
            )
            predecessor_keyring = next(
                item for item in predecessor["authentication_objects"]
                if item["object_id"] == self.module.GNU_KEYRING_OBJECT_ID
            )
            self.assertNotEqual(current["row_id"], predecessor["row_id"])
            self.assertNotEqual(current_keyring["row_id"], predecessor_keyring["row_id"])
            current_keyring.update(copy.deepcopy(predecessor_keyring))
            self.assertEqual(normalized, predecessor, source_id)
        self.assertEqual(changed, self.module.GNU_SOURCE_IDS)

    def test_only_capture_consumers_move_to_v10_recipe_role(self):
        recipe_roles = {
            row["ordinal"]: {
                item["schema_role"]
                for collection in ("inputs", "outputs")
                for item in row[collection]
                if item["object_kind"] == "RECIPE"
            }
            for row in self.registry["rows"]
        }
        self.assertEqual(recipe_roles[1], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v10"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v10"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "6e6da67d0e61e0510fb95ee4c45be4ff5a922b5280d3f98cfb6baa9d35e3df6c",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "a469f0118a80d585229b3bcf7dc294f69a06a6d041ea301cc1147d3c47195221",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "463d1b42db8c0e4d78a5c21a75117b8854a6fddf745064d6fa30e697301fe64d",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "c67f6a3272f0a1347da59383c6dd5025d02db874c58f0c25c12d7883ececa6dc",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "9144ea7f9d8249d80fd428eaa1feaa17b5e7e9584594d0adeb704088094019e9",
        )


if __name__ == "__main__":
    unittest.main()
