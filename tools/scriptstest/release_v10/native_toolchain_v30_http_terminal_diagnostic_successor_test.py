#!/usr/bin/env python3
"""Native V30 query-free HTTP terminal diagnostic successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v30_source_capture.py"
V29 = ROOT / "docs/architecture/native_toolchain_capsule_v29.md"
V30 = ROOT / "docs/architecture/native_toolchain_capsule_v30.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v29/failed-attempts/"
    "HOST_I-V131-4ad8699e-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v29/diagnostics/"
    "http-terminal-identity-v132.v1.json"
)
V29_SHA256 = "2cbbbf74102644913993bfb7f839a22823114eb29da18ae003ec4a0cedf491a6"
FAILURE_SHA256 = "3c05d0fd9f79f6b4d3c413da850f57c3e6bc9a930bb60b13ff010de993f71c18"
DIAGNOSTIC_SHA256 = "42308bd4e018757006a796ad9278e942ecf54fbbce638d63ecf6b99b0d207cc0"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v30_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V30 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV30HTTPTerminalDiagnosticSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V29.read_bytes()).hexdigest(), V29_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(hashlib.sha256(DIAGNOSTIC.read_bytes()).hexdigest(), DIAGNOSTIC_SHA256)
        authority = V30.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V30", authority)
        self.assertIn(f"Parent SHA-256: `{V29_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)
        self.assertIn(f"`{DIAGNOSTIC_SHA256}`", authority)

    def test_v131_failure_is_consumed_unknown_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(failure["failure_message"], "HTTP terminal identity mismatch")
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertIn("UNKNOWN_CURRENT_PRODUCER", failure["terminal_context_state"])
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertEqual(
            diagnostic["root_cause"]["network_failure_cause"],
            "UNKNOWN_NOT_EMITTED_BY_CONSUMED_V131_ATTEMPT",
        )
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["external_upload_performed"])

    def test_rendered_files_are_current_and_schema_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, str(relative))
        identity_registry = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        self.assertEqual(len(identity_registry), 142)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"], str(relative))
            self.assertIn(schema["$id"], identity_registry, str(relative))

    def test_v30_preserves_the_complete_v29_acquisition_and_topology(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["literal_rows"], predecessor_plan["literal_rows"])
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])

    def test_only_capture_consumers_move_to_v16_recipe_role(self):
        predecessor = json.loads((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes())
        changed = {
            row["ordinal"]
            for before, row in zip(predecessor["rows"], self.registry["rows"], strict=True)
            if before != row
        }
        self.assertEqual(changed, {2, 14})
        for ordinal in changed:
            row = self.registry["rows"][ordinal]
            roles = {
                item["schema_role"]
                for collection in ("inputs", "outputs")
                for item in row[collection]
                if item["object_kind"] == "RECIPE"
            }
            self.assertEqual(roles, {"native-bootstrap-recipe.v16"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(self.recipe["recipe_id"], "63664e0960615d0ec74a267b74712577086df12194567d2acb36e3d893181ace")
        self.assertEqual(self.registry["registry_id"], "a7e023facb8fa55625fd466e5dd4d2fee2591f73f32eb8aedb86da332998a62d")
        self.assertEqual(self.registry["rows"][2]["row_id"], "b59248708d03b4343a154accfb2b15ebf7bc097b65fd6b6990d9e0ab69172462")
        self.assertEqual(self.registry["rows"][14]["row_id"], "517764b49149d38d305069b79f7796d5f5c81e5c7f1dc5fafb980f2c447dc9a1")
        self.assertEqual(self.module.destination_set(self.recipe), "0ea0b9395a02c6790c81ccf3d7d3c3c72ef23551d2a127a69cab42b6cb990335")

    def test_diagnostic_is_bounded_and_query_free(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        self.assertIn("httpTerminalIdentityMismatchError", source)
        self.assertIn("requestURL.EscapedPath()", source)
        self.assertNotIn("requestURL.RawQuery", source)
        self.assertIn("TestHTTPTerminalIdentityMismatchErrorBindsContextWithoutQuery", regression)
        self.assertIn("native-bootstrap-recipe.v16.json", runner)
        self.assertIn("native-toolchain-v30/source-intel", runner)
        self.assertIn("native-toolchain-v30/source-amd", runner)


if __name__ == "__main__":
    unittest.main()
