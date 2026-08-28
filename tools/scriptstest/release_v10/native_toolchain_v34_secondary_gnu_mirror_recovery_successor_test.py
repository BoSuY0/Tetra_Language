#!/usr/bin/env python3
"""Native V34 secondary GNU mirror recovery successor checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v34_source_capture.py"
MIRROR_ORIGIN = "https://mirror.kumi.systems"
MIRROR_PREFIX = "/gnu"
PRIMARY_ORIGIN = "https://sunsite.icm.edu.pl"
PRIMARY_PREFIX = "/pub/gnu"
V34 = ROOT / "docs/architecture/native_toolchain_capsule_v34.md"
GNU_SOURCE_IDS = {
    "SL-GCC-16_1",
    "SL-BINUTILS-2_46_1",
    "SL-GMP-6_3",
    "SL-MPFR-4_2_2",
    "SL-MPC-1_3_1",
}


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v34_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V34 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV34SecondaryGNUMirrorRecoverySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads(
            (ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes()
        )

    def test_rendered_files_are_current_and_schema_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, str(relative))
        identity_registry = json.loads(
            (
                ROOT
                / "tools/internal/nativebootstrapcontract/identity-registry.json"
            ).read_bytes()
        )
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"], str(relative))
            self.assertIn(schema["$id"], identity_registry, str(relative))

    def test_only_exact_gnu_origins_move_to_official_mirror(self):
        before_rows = self.predecessor["acquisition_plan"]["literal_rows"]
        after_rows = self.recipe["acquisition_plan"]["literal_rows"]
        changed = {
            current["source_id"]
            for prior, current in zip(before_rows, after_rows, strict=True)
            if prior != current
        }
        self.assertEqual(changed, GNU_SOURCE_IDS)
        for prior, current in zip(before_rows, after_rows, strict=True):
            if current["source_id"] not in GNU_SOURCE_IDS:
                self.assertEqual(current, prior)
                continue
            self.assertEqual(current["initial_origin"], MIRROR_ORIGIN)
            self.assertEqual(
                current["initial_path"],
                MIRROR_PREFIX + prior["initial_path"][len(PRIMARY_PREFIX) :],
            )
            self.assertEqual(current["terminal_host"], "mirror.kumi.systems")
            self.assertEqual(current["terminal_path"], current["initial_path"])
            self.assertEqual(current["expected_size"], prior["expected_size"])
            self.assertEqual(current["sha256"], prior["sha256"])
            self.assertEqual(
                current["authentication_mode"], prior["authentication_mode"]
            )
            for prior_object, current_object in zip(
                prior["authentication_objects"],
                current["authentication_objects"],
                strict=True,
            ):
                self.assertEqual(current_object["origin"], MIRROR_ORIGIN)
                self.assertEqual(
                    current_object["path"],
                    MIRROR_PREFIX
                    + prior_object["path"][len(PRIMARY_PREFIX) :],
                )
                for key in (
                    "object_id",
                    "kind",
                    "bytes",
                    "sha256",
                    "authority_role",
                    "signer_fingerprint",
                    "verification_profile",
                ):
                    self.assertEqual(current_object[key], prior_object[key], key)
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor[key], key)

    def test_no_primary_gnu_origin_remains(self):
        for source in self.recipe["acquisition_plan"]["literal_rows"]:
            self.assertNotEqual(source["initial_origin"], PRIMARY_ORIGIN)
            for authentication in source["authentication_objects"]:
                self.assertNotEqual(authentication["origin"], PRIMARY_ORIGIN)

    def test_only_capture_consumers_move_to_v20_recipe_role(self):
        predecessor = json.loads(
            (ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()
        )
        changed = {
            row["ordinal"]
            for prior, row in zip(
                predecessor["rows"], self.registry["rows"], strict=True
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v20"})

    def test_v34_authority_binds_exact_successor_identities(self):
        authority = V34.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V34", authority)
        self.assertIn(
            "reports/v1_0/provenance/native-toolchain-v33/failed-attempts/"
            "HOST_I-V140-799d828f-failure.json",
            authority,
        )
        self.assertIn(
            "reports/v1_0/provenance/native-toolchain-v33/diagnostics/"
            "gnu-secondary-mirror-recovery-v141.v1.json",
            authority,
        )
        self.assertEqual(
            self.recipe["recipe_id"],
            "ec165e21038ec1ec5d7a92fd94fd496da98697e6b8c7b5825ca3e7a49c1e7155",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "ae84bb00d562303c45d5f41dabe52837f89aedf8eb7a994c3c46ce8b673ace61",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "b4fac2adfb49eb86c3c1abb8c3a3fe9bef555e99032d78b595f1703db85f2af4",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "0662ac3755379029d0a115097365ce10b80ccd1ab892491d3f6721bd08427f19",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "cb78c1c8d4ab5fc3e8fcbe1494e8b964ff58e1b28e96712fa5665fc790a66253",
        )

    def test_producer_runner_and_pair_verifier_select_v34(self):
        producer = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go"
        ).read_text()
        runner = (
            ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go"
        ).read_text()
        verifier = (
            ROOT / "tools/internal/nativebootstrapverify/verify.go"
        ).read_text()
        self.assertIn("contract.ValidateExecutableRecipeV20", producer)
        self.assertIn("native-bootstrap-recipe.v20.json", runner)
        self.assertIn("native-toolchain-v34/source-intel", runner)
        self.assertIn("native-toolchain-v34/source-amd", runner)
        self.assertIn(
            'activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V34"', verifier
        )
        self.assertIn("contract.ValidateExecutableRecipeV20", verifier)


if __name__ == "__main__":
    unittest.main()
