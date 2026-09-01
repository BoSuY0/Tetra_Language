#!/usr/bin/env python3
"""Native V20 live-bootstrap VCS identity successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v20_source_capture.py"
V2 = ROOT / "docs/architecture/native_toolchain_capsule_v2.md"
V19 = ROOT / "docs/architecture/native_toolchain_capsule_v19.md"
V20 = ROOT / "docs/architecture/native_toolchain_capsule_v20.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/"
    "HOST_I-V121-54976a0f-failure.json"
)
V2_SHA256 = "bd485101c9673a6229ece2d5ab0fedacdd0d49406639996b65b5b5f6248c1321"
V19_SHA256 = "47cbcc1856a5006782e0e6890136be466b39c107ccc7193e2d2a64bffe9b9427"
FAILURE_SHA256 = "57a3a567d243c8aa79544e7754d401783ce35b7a54da2655b734be9a6f109221"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v20_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V20 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV20LiveBootstrapIdentitySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])

    def test_predecessors_failure_and_authority_parent_are_frozen(self):
        self.assertEqual(hashlib.sha256(V2.read_bytes()).hexdigest(), V2_SHA256)
        self.assertEqual(hashlib.sha256(V19.read_bytes()).hexdigest(), V19_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        authority = V20.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V20`", authority)
        self.assertIn(f"Parent SHA-256: `{V19_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v121_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["failure_message"],
            "WebPKI VCS identity missing: peeled_commit",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)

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

    def test_live_bootstrap_row_binds_frozen_commit_and_tree(self):
        authority = V2.read_text(encoding="utf-8")
        self.assertIn(self.module.LIVE_COMMIT, authority)
        self.assertIn(self.module.LIVE_TREE, authority)
        live = next(
            row for row in self.recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == self.module.LIVE_SOURCE_ID
        )
        self.assertEqual(live["vcs_ref"], self.module.LIVE_COMMIT)
        self.assertEqual(live["peeled_commit"], self.module.LIVE_COMMIT)
        self.assertEqual(live["tree"], self.module.LIVE_TREE)

    def test_only_capture_consumers_move_to_v6_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v6"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v6"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "706dbb7013dc21e01ef36f801b244c79f650661416a53853ab0b0023a5c8b0ca",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "89a7f7776d18c08a77c80237eb97d6150a107f5af2a7213f54eda590998c8208",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "8cbda0f07447fac7b32ef2349c0eb0ddbe88667540a60836feca8740b8bec759",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "f34d9170bf7956b53a3d47821aae7b54deaca66ecf7bfb3cf8f96b0ce07aa72c",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "c284137bd62b9fbe8ccbb64beb29905309d20fde0dbea0a032f0410c3d8e161e",
        )


if __name__ == "__main__":
    unittest.main()
