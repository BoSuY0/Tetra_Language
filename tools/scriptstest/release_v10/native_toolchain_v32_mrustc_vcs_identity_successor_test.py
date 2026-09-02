#!/usr/bin/env python3
"""Native V32 MRustC VCS-identity successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v32_source_capture.py"
V31 = ROOT / "docs/architecture/native_toolchain_capsule_v31.md"
V32 = ROOT / "docs/architecture/native_toolchain_capsule_v32.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v31/failed-attempts/"
    "HOST_I-V133-7bfa0c8c-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v31/diagnostics/"
    "mrustc-vcs-identity-v134.v1.json"
)
V31_SHA256 = "f69b2c79ad7a10d701da63ab5f2d599fed2edbe0a1f7311f91dd3c02fb9c0198"
FAILURE_SHA256 = "82d0a4c01ab22048b65b45296e7d471b3776e6e647d50c083c894772fa23705f"
DIAGNOSTIC_SHA256 = "71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v32_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V32 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV32MRustCVCSIdentitySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V31.read_bytes()).hexdigest(), V31_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(hashlib.sha256(DIAGNOSTIC.read_bytes()).hexdigest(), DIAGNOSTIC_SHA256)
        authority = V32.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V32", authority)
        self.assertIn(f"Parent SHA-256: `{V31_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)
        self.assertIn(f"`{DIAGNOSTIC_SHA256}`", authority)

    def test_v133_failure_is_exact_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(failure["failure_message"], "WebPKI VCS identity missing: peeled_commit")
        self.assertEqual(failure["source_id"], self.module.MRUSTC_SOURCE_ID)
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["external_upload_performed"])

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

    def test_only_mrustc_vcs_fields_change_in_the_acquisition_plan(self):
        before_rows = self.predecessor["acquisition_plan"]["literal_rows"]
        after_rows = self.recipe["acquisition_plan"]["literal_rows"]
        changed = [
            current["source_id"]
            for prior, current in zip(before_rows, after_rows, strict=True)
            if prior != current
        ]
        self.assertEqual(changed, [self.module.MRUSTC_SOURCE_ID])
        mrustc = next(row for row in after_rows if row["source_id"] == self.module.MRUSTC_SOURCE_ID)
        self.assertEqual(mrustc["vcs_ref"], self.module.MRUSTC_COMMIT)
        self.assertEqual(mrustc["peeled_commit"], self.module.MRUSTC_COMMIT)
        self.assertEqual(mrustc["tree"], self.module.MRUSTC_TREE)
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor[key], key)

    def test_only_capture_consumers_move_to_v18_recipe_role(self):
        predecessor = json.loads((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes())
        changed = {
            row["ordinal"]
            for prior, row in zip(predecessor["rows"], self.registry["rows"], strict=True)
            if prior != row
        }
        self.assertEqual(changed, {2, 14})
        for ordinal in changed:
            roles = {
                item["schema_role"]
                for collection in ("inputs", "outputs")
                for item in self.registry["rows"][ordinal][collection]
                if item["object_kind"] == "RECIPE"
            }
            self.assertEqual(roles, {"native-bootstrap-recipe.v18"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(self.recipe["recipe_id"], "ca2cbac1df6185f7cf288a7fc420b50970ea163eb121509cdc77cd4477033d55")
        self.assertEqual(self.registry["registry_id"], "7ede2409cc4dee1d5d3163e81b63bc3c3ddb0dc7a13d39d3de08eff2c1793599")
        self.assertEqual(self.registry["rows"][2]["row_id"], "958fb2cbe9f934744aeae6187a53e934c68b6423797004e9b6f94f551d5e414d")
        self.assertEqual(self.registry["rows"][14]["row_id"], "63287cee062368ca78659d1a2385ff24f0bd1a872a9efe4713a20435109673e0")
        self.assertEqual(self.module.destination_set(self.recipe), "f353ab46d7a2c6b7e10c38551f8f80fb0f5c3c65ac2764226b66ac21cc0b64a1")

    def test_producer_runner_and_pair_verifier_select_v32(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV18", producer)
        self.assertIn("native-bootstrap-recipe.v18.json", runner)
        self.assertIn("native-toolchain-v32/source-intel", runner)
        self.assertIn("native-toolchain-v32/source-amd", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V32"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV18", verifier)


if __name__ == "__main__":
    unittest.main()
