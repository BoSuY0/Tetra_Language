import hashlib
import json
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
SCHEMAS = ROOT / "docs/contracts/release"
RELEASE = ROOT / "docs/release/v1_0"
V15 = ROOT / "docs/architecture/native_toolchain_capsule_v15.md"
V16 = ROOT / "docs/architecture/native_toolchain_capsule_v16.md"
RECIPE = RELEASE / "native-bootstrap-recipe.v4.json"
V3_RECIPE = RELEASE / "native-bootstrap-recipe.v3.json"
V3_SHA256 = "48f54daf3aae10ca6a2f9e09c0bf72517544eb7c6e9afcd9f1c5733d9d55e739"
V15_SHA256 = "d337e55832006791beb3004dae3166dcb40b52ebc4c296da7c16d5586f513fee"
SCHEMA_NAMES = (
    "native-recipe-executable-reference.v1.schema.json",
    "native-recipe-object-reference.v1.schema.json",
    "native-recipe-output-reference.v1.schema.json",
    "native-recipe-command-row.v3.schema.json",
    "native-recipe-test-row.v3.schema.json",
    "native-bootstrap-recipe.v4.schema.json",
    "native-command-source-registry.v3.schema.json",
)


class NativeToolchainV16RecipeSuccessorTest(unittest.TestCase):
    def load_recipe(self):
        return json.loads(RECIPE.read_bytes())

    def test_v3_recipe_bytes_are_immutable(self):
        self.assertEqual(hashlib.sha256(V3_RECIPE.read_bytes()).hexdigest(), V3_SHA256)

    def test_v16_authority_binds_the_immutable_v15_parent_and_runtime_boundary(self):
        self.assertEqual(hashlib.sha256(V15.read_bytes()).hexdigest(), V15_SHA256)
        text = V16.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V16`", text)
        self.assertIn(f"Parent SHA-256: `{V15_SHA256}`", text)
        self.assertIn("This topology is not a runtime binding or build receipt.", text)
        self.assertIn("cannot select an ambient compiler", text)

    def test_v4_recipe_is_nonempty_and_drops_only_the_false_build_nonclaim(self):
        recipe = self.load_recipe()
        self.assertEqual(
            recipe["schema"],
            "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v4.schema.json",
        )
        self.assertEqual(recipe["command_row_count"], 33)
        self.assertEqual(recipe["command_row_count"], len(recipe["command_rows"]))
        self.assertEqual(recipe["test_row_count"], 5)
        self.assertEqual(recipe["test_row_count"], len(recipe["test_rows"]))
        self.assertNotIn("NO_COMPILER_BUILD", recipe["nonclaims"]["claims"])
        self.assertIn(
            "STATIC_TOPOLOGY_NOT_RUNTIME_BINDING", recipe["nonclaims"]["claims"]
        )

    def test_v4_topology_covers_phase_c_rust_go_lanes_and_tests(self):
        recipe = self.load_recipe()
        groups = {}
        for row in recipe["command_rows"]:
            groups.setdefault(row["phase"], []).append(row)
        self.assertEqual(len(groups["PHASE_C"]), 3)
        self.assertEqual(len(groups["NATIVE"]), 10)
        self.assertEqual(len(groups["RUST"]), 9)
        self.assertEqual(len(groups["GO"]), 6)
        self.assertEqual(len(groups["LANE"]), 5)
        self.assertEqual(
            {row["lane"] for row in groups["LANE"]},
            {row["lane_kind"] for row in recipe["lane_rows"]},
        )
        row_ids = {row["row_id"] for row in recipe["command_rows"]}
        row_one_id = next(
            row["row_id"]
            for row in recipe["command_registry"]["rows"]
            if row["executable_id"] == "build-native-bootstrap-capsule"
        )
        self.assertEqual(
            {row["command_row_id"] for row in recipe["test_rows"]},
            {row["row_id"] for row in groups["LANE"]},
        )
        for ordinal, row in enumerate(recipe["command_rows"]):
            self.assertEqual(row["ordinal"], ordinal)
            self.assertEqual(row["command_source_row_id"], row_one_id)
            self.assertTrue(set(row["dependencies"]) <= row_ids)
            self.assertTrue(
                all(
                    next(
                        candidate["ordinal"]
                        for candidate in recipe["command_rows"]
                        if candidate["row_id"] == dependency
                    )
                    < ordinal
                    for dependency in row["dependencies"]
                )
            )

    def test_v4_schema_family_is_closed_and_identity_registered(self):
        identity_registry = json.loads(
            (
                ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json"
            ).read_bytes()
        )
        for name in SCHEMA_NAMES:
            schema = json.loads((SCHEMAS / name).read_bytes())
            self.assertFalse(schema["additionalProperties"], name)
            self.assertIn(schema["$id"], identity_registry, name)
        recipe_schema = json.loads(
            (SCHEMAS / "native-bootstrap-recipe.v4.schema.json").read_bytes()
        )
        self.assertEqual(recipe_schema["properties"]["command_rows"]["minItems"], 1)
        self.assertEqual(recipe_schema["properties"]["test_rows"]["minItems"], 1)

    def test_registry_migrates_only_consumers_implemented_for_v4(self):
        registry = json.loads(
            (RELEASE / "native-command-source-registry.v3.json").read_bytes()
        )
        roles = {
            row["ordinal"]: {
                item["schema_role"]
                for item in row["inputs"]
                if item["object_kind"] == "RECIPE"
            }
            for row in registry["rows"]
        }
        self.assertEqual(roles[1], {"native-bootstrap-recipe.v2"})
        self.assertEqual(roles[2], {"native-bootstrap-recipe.v4"})
        self.assertEqual(roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(roles[14], {"native-bootstrap-recipe.v4"})

    def test_freeze_and_ledger_select_v16_without_runtime_evidence_claims(self):
        freeze = (
            ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
        ).read_text(encoding="utf-8")
        ledger = (
            ROOT / "docs/release/v1_0/technical_decision_ledger.md"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "`docs/architecture/native_toolchain_capsule_v16.md`", freeze
        )
        self.assertNotIn(
            "`docs/architecture/native_toolchain_capsule_v15.md`", freeze
        )
        self.assertIn(
            "## TD-034 — Native Toolchain V16 executable-recipe interface",
            ledger,
        )
        self.assertIn("no source capture, source lock, source CAS", ledger)


if __name__ == "__main__":
    unittest.main()
