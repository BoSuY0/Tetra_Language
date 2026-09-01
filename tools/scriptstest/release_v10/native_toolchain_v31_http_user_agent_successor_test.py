#!/usr/bin/env python3
"""Native V31 exact HTTP user-agent successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v31_source_capture.py"
V30 = ROOT / "docs/architecture/native_toolchain_capsule_v30.md"
V31 = ROOT / "docs/architecture/native_toolchain_capsule_v31.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v30/failed-attempts/"
    "HOST_I-V132-7bc06bf1-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v30/diagnostics/"
    "http-user-agent-v133.v1.json"
)
V30_SHA256 = "b66556e981eed9108d82f808224c94b0e02822f1f97a2f60f4c8cb73aec73106"
FAILURE_SHA256 = "bdaae8b79e5058c58df1bd2e59387a2d8a2e1934299261629d12237339cc840f"
DIAGNOSTIC_SHA256 = "bc1a8faa3b9797531838efbc2becee03de1cfa3db3229838f424a84ae634b555"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v31_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V31 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV31HTTPUserAgentSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V30.read_bytes()).hexdigest(), V30_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(hashlib.sha256(DIAGNOSTIC.read_bytes()).hexdigest(), DIAGNOSTIC_SHA256)
        authority = V31.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V31", authority)
        self.assertIn(f"Parent SHA-256: `{V30_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)
        self.assertIn(f"`{DIAGNOSTIC_SHA256}`", authority)

    def test_v132_failure_is_exact_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(failure["source_id"], "SL-ISL-0_27")
        self.assertEqual(failure["object_id"], "SL-ISL-0_27")
        self.assertEqual(failure["http_status"], 403)
        self.assertEqual(failure["terminal_host"], "libisl.sourceforge.io")
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertIn("EMITTED_QUERY_FREE", failure["terminal_context_state"])
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertEqual(
            diagnostic["root_cause"]["network_failure_cause"],
            "SOURCEFORGE_CLOUDFLARE_REJECTED_GO_DEFAULT_USER_AGENT",
        )
        replay = diagnostic["root_cause"]["controlled_replay"]
        self.assertEqual(replay["go_default_user_agent_http_status"], 403)
        self.assertEqual(replay["selected_user_agent_http_status"], 200)
        self.assertEqual(replay["selected_user_agent_sha256"], replay["expected_sha256"])
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["external_upload_performed"])

    def test_rendered_files_are_current_and_schema_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, str(relative))
        identity_registry = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        self.assertGreaterEqual(len(identity_registry), 144)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"], str(relative))
            self.assertIn(schema["$id"], identity_registry, str(relative))

    def test_v31_preserves_the_complete_v30_acquisition_and_topology(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["literal_rows"], predecessor_plan["literal_rows"])
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])

    def test_only_capture_consumers_move_to_v17_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v17"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(self.recipe["recipe_id"], "babcdaeadd0482f4d425130226930af79a0b7aa86fc4cdc2881a059c9b3ea3eb")
        self.assertEqual(self.registry["registry_id"], "cd06506de68b8f6a3b2aa1208d5979db2726b6a4721ae8c465f6547bca696052")
        self.assertEqual(self.registry["rows"][2]["row_id"], "b02d85e65bc7966d74025ba3d686b2febd56b01aae05df0bbbd5e8574c027cbd")
        self.assertEqual(self.registry["rows"][14]["row_id"], "d4d4e91a9840b8690f3e89fc813c185286ffc6e05102045f58ffa1be86186808")
        self.assertEqual(self.module.destination_set(self.recipe), "0fbf84bcce26b4a665fbf5038f6808be64b93c15fca73fc2b8e3047e1bb8b073")

    def test_every_https_get_uses_the_exact_explicit_user_agent(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        self.assertIn('sourceCaptureUserAgent = "Tetra-Native-Source-Capture/1.0"', source)
        self.assertEqual(source.count("applySourceCaptureHTTPHeaders(request)"), 3)
        self.assertIn('request.Header.Set("User-Agent", sourceCaptureUserAgent)', source)
        self.assertIn("TestApplySourceCaptureHTTPHeadersUsesExactUserAgent", regression)
        self.assertIn("native-bootstrap-recipe.v17.json", runner)
        self.assertIn("native-toolchain-v31/source-intel", runner)
        self.assertIn("native-toolchain-v31/source-amd", runner)


if __name__ == "__main__":
    unittest.main()
