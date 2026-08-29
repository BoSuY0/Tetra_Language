#!/usr/bin/env python3
"""Native V58 bounded cryptographic Packaging provenance checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v58_source_capture.py"
V58 = ROOT / "docs/architecture/native_toolchain_capsule_v58.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v57/failed-attempts/HOST_I-V166-96de8371-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v57/diagnostics/packaging-provenance-bounded-cryptographic-successor-v167.v1.json"
STABLE_CORE_SHA256 = "bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v58_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V58 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV58PackagingProvenanceAuthorityTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor_recipe = json.loads(
            (ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes()
        )
        cls.predecessor_registry = json.loads(
            (ROOT / cls.module.PREDECESSOR_REGISTRY).read_bytes()
        )

    def test_rendered_files_are_current_and_schema_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, str(relative))
        identities = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        self.assertEqual(len(identities), 202)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"])
            self.assertIn(schema["$id"], identities)

    def test_only_exact_packaging_provenance_profile_changes(self):
        rows = self.recipe["acquisition_plan"]["literal_rows"]
        predecessor_rows = self.predecessor_recipe["acquisition_plan"]["literal_rows"]
        changed = {
            row["source_id"]
            for prior, row in zip(predecessor_rows, rows, strict=True)
            if prior != row
        }
        self.assertEqual(changed, {"SL-PACKAGING-26_2"})
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor_recipe["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)
        source = next(row for row in rows if row["source_id"] == "SL-PACKAGING-26_2")
        predecessor_source = next(
            row for row in predecessor_rows if row["source_id"] == "SL-PACKAGING-26_2"
        )
        provenance = next(
            row for row in source["authentication_objects"]
            if row["object_id"] == "AUTH-PACKAGING-26_2-PROVENANCE"
        )
        predecessor_provenance = next(
            row for row in predecessor_source["authentication_objects"]
            if row["object_id"] == "AUTH-PACKAGING-26_2-PROVENANCE"
        )
        self.assertEqual(
            source["authentication_mode"],
            "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1",
        )
        self.assertEqual(provenance["bytes"], 16777216)
        self.assertEqual(provenance["sha256"], STABLE_CORE_SHA256)
        self.assertEqual(
            provenance["kind"], "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF"
        )
        self.assertEqual(
            provenance["verification_profile"],
            "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1",
        )
        normalized = json.loads(json.dumps(source))
        normalized["authentication_mode"] = predecessor_source["authentication_mode"]
        normalized_provenance = next(
            row for row in normalized["authentication_objects"]
            if row["object_id"] == "AUTH-PACKAGING-26_2-PROVENANCE"
        )
        for key in ("bytes", "kind", "sha256", "verification_profile", "row_id"):
            normalized_provenance[key] = predecessor_provenance[key]
        normalized["row_id"] = predecessor_source["row_id"]
        self.assertEqual(normalized, predecessor_source)

    def test_only_capture_consumers_move_to_v44_recipe_role(self):
        changed = {
            row["ordinal"]
            for prior, row in zip(
                self.predecessor_registry["rows"], self.registry["rows"], strict=True
            )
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v44"})

    def test_v166_failure_proves_prefix_digests_are_not_complete_authority(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "851402e2d72108ea8817cbfab4ceacaed2c56946bc0cdac06e1d718ab5f4b529",
        )
        self.assertEqual(failure["source_id"], "SL-PACKAGING-26_2")
        self.assertEqual(failure["object_id"], "AUTH-PACKAGING-26_2-PROVENANCE")
        self.assertEqual(failure["expected_artifact_bytes"], 9601)
        self.assertEqual(failure["received_artifact_bytes"], 9602)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        observed = diagnostic["observed_failures"]
        self.assertFalse(observed["whole_response_bytes_known"])
        self.assertFalse(observed["whole_response_sha256_known"])
        self.assertFalse(diagnostic["root_cause"]["exact_digest_rebinding_safe"])
        self.assertIn("EXPECTED_BYTES_PLUS_ONE", diagnostic["root_cause"]["confirmed"])
        selected = diagnostic["selected_successor"]
        self.assertEqual(selected["maximum_provenance_bytes"], 16777216)
        self.assertEqual(selected["stable_core_sha256"], STABLE_CORE_SHA256)
        self.assertFalse(selected["payload_validation_weakened"])
        self.assertFalse(selected["network_policy_changed"])
        self.assertFalse(selected["source_archive_bytes_or_digest_changed"])

    def test_active_surfaces_replay_v58_after_v59_successor(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        contract = (ROOT / "tools/internal/nativebootstrapcontract/recipe.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV44", producer)
        self.assertIn("contract.ValidateExecutableRecipeV43", producer)
        self.assertIn("stageReaderBounded", producer)
        self.assertIn("pep740StableCoreSHA256", producer)
        self.assertIn("native-bootstrap-recipe.v45.json", runner)
        self.assertIn("native-bootstrap-recipe.v44.json", runner)
        self.assertIn("native-bootstrap-recipe.v43.json", runner)
        self.assertIn("native-toolchain-v59/source-intel", runner)
        self.assertIn("native-toolchain-v58/source-intel", runner)

        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V59"', verifier)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V58"', verifier)
        self.assertIn("v57DecisionID", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV44", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV43", verifier)
        self.assertIn("normalizedDigestEvidence", verifier)
        self.assertIn("pep740StableCoreSHA256", verifier)
        self.assertIn("ValidateExecutableRecipeV44", contract)
        self.assertIn("ValidateExecutableRecipeV43", contract)

    def test_v58_authority_document_binds_safe_dynamic_boundary(self):
        authority = V58.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V58", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("expected bytes plus one", authority.lower())
        self.assertIn("inclusionProof", authority)
        self.assertIn("16 MiB", authority)
        self.assertIn(STABLE_CORE_SHA256, authority)


if __name__ == "__main__":
    unittest.main()
