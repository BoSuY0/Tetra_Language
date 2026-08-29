#!/usr/bin/env python3
"""Native V62 canonical transport-observation number successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v62_source_capture.py"
V62 = ROOT / "docs/architecture/native_toolchain_capsule_v62.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v61/failed-attempts/HOST_I-V170-46592be7-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v61/diagnostics/transport-observation-number-successor-v171.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v62_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V62 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV62TransportObservationNumberTest(unittest.TestCase):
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
        self.assertEqual(len(identities), 206)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"])
            self.assertIn(schema["$id"], identities)

    def test_recipe_preserves_all_v61_sources_rules_and_topology(self):
        predecessor = self.predecessor_recipe
        for key in (
            "source_rows",
            "derivation_rules",
            "command_rows",
            "test_rows",
            "lane_rows",
        ):
            if key in self.recipe:
                self.assertEqual(self.recipe[key], predecessor[key], key)
        self.assertEqual(
            self.recipe["acquisition_plan"]["literal_rows"],
            predecessor["acquisition_plan"]["literal_rows"],
        )
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            predecessor["acquisition_plan"]["derivation_rules"],
        )
        self.assertEqual(self.recipe["generation"], 46)
        self.assertEqual(self.recipe["acquisition_plan"]["generation"], 45)

    def test_only_capture_consumers_move_to_v48_recipe_role(self):
        changed = {
            row["ordinal"]
            for prior, row in zip(
                self.predecessor_registry["rows"],
                self.registry["rows"],
                strict=True,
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v48"})

    def test_v170_failure_is_sealed_and_diagnosis_is_canonical(self):
        failure_raw = FAILURE.read_bytes()
        failure = json.loads(failure_raw)
        diagnostic_raw = DIAGNOSTIC.read_bytes()
        diagnostic = json.loads(diagnostic_raw)
        self.assertEqual(
            hashlib.sha256(failure_raw).hexdigest(),
            "a5c59a388a5d2c886a16fff13243ad79d2290adedeb041b9cd4c31abb4c017fc",
        )
        self.assertEqual(
            hashlib.sha256(diagnostic_raw).hexdigest(),
            "043cdede4444b3d097cdc861eb8c116afd8bad4cc1f6498b3332dedd90a404f4",
        )
        self.assertEqual(
            failure["failure_message"],
            "SOURCE_ATTESTATION_INVALID: TRANSPORT_OBSERVATION_MISMATCH",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(
            diagnostic_raw,
            json.dumps(diagnostic, sort_keys=True, separators=(",", ":")).encode()
            + b"\n",
        )
        self.assertTrue(diagnostic["root_cause"]["all_reindex_sites_affected"])
        self.assertEqual(
            diagnostic["root_cause"]["final_validator_numeric_type"],
            "ENCODING_JSON_NUMBER_ONLY",
        )
        self.assertFalse(diagnostic["selected_successor"]["receipt_reuse_permitted"])

    def test_capture_reindexes_all_transport_rows_with_canonical_numbers(self):
        expansion = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/expansion.go"
        ).read_text(encoding="utf-8")
        producer = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go"
        ).read_text(encoding="utf-8")
        runner = (
            ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go"
        ).read_text(encoding="utf-8")
        verifier = (
            ROOT / "tools/internal/nativebootstrapverify/verify.go"
        ).read_text(encoding="utf-8")
        contract = (
            ROOT / "tools/internal/nativebootstrapcontract/recipe.go"
        ).read_text(encoding="utf-8")
        self.assertEqual(producer.count("appendTransportObservations"), 3)
        self.assertEqual(expansion.count("appendTransportObservations"), 1)
        self.assertIn("json.Number(strconv.Itoa(len(observations)))", producer)
        self.assertNotIn('row["ordinal"] = len(observations)', producer)
        self.assertNotIn('row["ordinal"], row["attempt"] = len(observations)', expansion)
        self.assertIn("contract.ValidateExecutableRecipeV48", producer)
        self.assertIn("native-bootstrap-recipe.v48.json", runner)
        self.assertIn("native-bootstrap-recipe.v47.json", runner)
        self.assertIn("native-toolchain-v62/source-intel", runner)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V62"', verifier)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V61"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV48", verifier)
        self.assertIn("ValidateExecutableRecipeV48", contract)

    def test_v62_authority_document_binds_the_exact_profile(self):
        authority = V62.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V62", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("canonical `json.Number`", authority)
        self.assertIn("source-disjoint verifier", authority)


if __name__ == "__main__":
    unittest.main()
