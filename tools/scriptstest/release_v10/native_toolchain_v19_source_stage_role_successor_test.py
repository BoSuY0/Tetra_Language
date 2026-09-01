#!/usr/bin/env python3
"""Native V19 source-stage role repair successor checks."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V18 = ROOT / "docs/architecture/native_toolchain_capsule_v18.md"
V19 = ROOT / "docs/architecture/native_toolchain_capsule_v19.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/"
    "HOST_I-V120-4d43d1de-failure.json"
)
PRODUCER = ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST = ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
V18_SHA256 = "5e87a16b995711c950bb8371ce2679c941f7e02e3cfc7187bef23786cb601af8"
FAILURE_SHA256 = "c42ba0bdb1e4e7e17c55213688f7eea3cdff3314f4676a69c17f18d064daab31"
RECIPE_SHA256 = "b657b7341baec5d0549e6b2379dc02d3bbbb6248882c2e91c9f8d4d981abcecf"
REGISTRY_SHA256 = "f85c9dfb92eb2234133228d8b1f8136e855fe373b71d6adeb7baa266467cdce6"


class NativeToolchainV19SourceStageRoleSuccessorTest(unittest.TestCase):
    def test_parent_and_failed_attempt_are_frozen(self):
        self.assertEqual(hashlib.sha256(V18.read_bytes()).hexdigest(), V18_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        authority = V19.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V19`", authority)
        self.assertIn(f"Parent SHA-256: `{V18_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v120_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_ARTIFACT_DIGEST_MISMATCH")
        self.assertEqual(failure["failure_message"], "source archive stage identity mismatch")
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)

    def test_recipe_registry_and_destination_identity_are_unchanged(self):
        recipe_path = ROOT / "docs/release/v1_0/native-bootstrap-recipe.v5.json"
        registry_path = ROOT / "docs/release/v1_0/native-command-source-registry.v4.json"
        self.assertEqual(hashlib.sha256(recipe_path.read_bytes()).hexdigest(), RECIPE_SHA256)
        self.assertEqual(hashlib.sha256(registry_path.read_bytes()).hexdigest(), REGISTRY_SHA256)
        authority = V19.read_text(encoding="utf-8")
        self.assertIn("destination_set_sha256=80d2154ebca24b6ccd5e0515c6d258bc13d34b59c0c6386e81e5cd33ad6427db", authority)

    def test_producer_normalizes_only_the_exact_source_digest(self):
        producer = PRODUCER.read_text(encoding="utf-8")
        test = PRODUCER_TEST.read_text(encoding="utf-8")
        self.assertIn("normalizeSourceArchiveStage(source, digest, &stage)", producer)
        self.assertIn("if digest == source.expectedSHA256", producer)
        self.assertIn('stage.kind = "SOURCE_ARCHIVE"', producer)
        self.assertIn("TestNormalizeSourceAuthenticationObjectAsSourceArchive", test)
        self.assertIn("unrelated stage kind", test)


if __name__ == "__main__":
    unittest.main()
