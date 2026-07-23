#!/usr/bin/env python3
"""Native V15 build/publication closure successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
V14 = ROOT / "docs/architecture/native_toolchain_capsule_v14.md"
V15 = ROOT / "docs/architecture/native_toolchain_capsule_v15.md"
RENDERER = ROOT / "scripts/release/v1_0/native_toolchain_v15_static.py"
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v2.json"
V14_SHA256 = "dd86727653539814c917db9309334efd423f722cdb88e0da881d992c7efdab3a"

P339_SCHEMAS = (
    "descriptor-identity.v2.schema.json",
    "publication-root-capability.v2.schema.json",
    "a8-product-publication-lock.v2.schema.json",
    "a8-product-claim-target.v1.schema.json",
    "acceptance-receipt.v2.schema.json",
    "a8-product-publication-claim.v2.schema.json",
    "a8-product-attempt-index-row.v2.schema.json",
    "a8-product-archive-binding.v1.schema.json",
    "a8-product-attempt-terminal-summary.v1.schema.json",
    "a8-product-journal-entry.v2.schema.json",
    "a8-product-transaction-outcome.v2.schema.json",
    "a8-product-publication-step.v2.schema.json",
    "a8-product-publication-transaction.v2.schema.json",
    "environment-row.v2.schema.json",
    "native-command-source-row.v2.schema.json",
    "native-command-source-registry.v2.schema.json",
    "command-io-row.v2.schema.json",
)
V1_IMMUTABLE_SHA256 = {
    "a8-product-publication-lock.v1.schema.json":
        "ad2f0b1ba72f3cc3bf7c417b0fee8ff80fd4b9213a35e30fd7aae980fce5fdd9",
    "acceptance-receipt.v1.schema.json":
        "e511114997a16270469bed8591b84a99e1dd08805ca6ff1c8ffbf23767626264",
    "a8-product-publication-claim.v1.schema.json":
        "1773d788f405c2213f43d5d220cd815ddd9bf651df2c7d38dd9a7bfa1b5914ab",
}
V1_REGISTRY_SHA256 = "5c9b6a42072f59279b59b108bf4cbf0757ecd5f1cbaf87e6d1142188fad27656"


def load_renderer():
    spec = importlib.util.spec_from_file_location("native_toolchain_v15_static", RENDERER)
    if spec is None or spec.loader is None:
        raise AssertionError("V15 static renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV15SuccessorTest(unittest.TestCase):
    def test_v14_is_immutable_and_v15_names_only_closed_surfaces(self):
        self.assertEqual(hashlib.sha256(V14.read_bytes()).hexdigest(), V14_SHA256)
        text = V15.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V15`", text)
        self.assertIn(f"Parent SHA-256: `{V14_SHA256}`", text)
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V3-P339", text)
        self.assertIn("executable-recipe", text)

    def test_v1_publication_schemas_and_command_registry_are_immutable(self):
        for name, digest in V1_IMMUTABLE_SHA256.items():
            self.assertEqual(
                hashlib.sha256(
                    (ROOT / "docs/contracts/release" / name).read_bytes()
                ).hexdigest(),
                digest,
                name,
            )
        self.assertEqual(
            hashlib.sha256(
                (
                    ROOT
                    / "docs/release/v1_0/native-command-source-registry.v1.json"
                ).read_bytes()
            ).hexdigest(),
            V1_REGISTRY_SHA256,
        )

    def test_p339_schema_family_is_complete_and_canonical(self):
        renderer = load_renderer()
        outputs = renderer.render(ROOT)
        self.assertEqual(
            tuple(path.name for path in outputs),
            P339_SCHEMAS,
        )
        for name in P339_SCHEMAS:
            path = ROOT / "docs/contracts/release" / name
            value = json.loads(path.read_bytes())
            self.assertEqual(value["$schema"], "https://json-schema.org/draft/2020-12/schema")
            self.assertEqual(
                value["$id"],
                "https://tetra-lang.org/schemas/release/" + name,
            )
            self.assertFalse(value.get("additionalProperties", True), name)
            self.assertEqual(path.read_bytes(), renderer.canonical(value) + b"\n", name)
            self.assertEqual(outputs[path.relative_to(ROOT)], path.read_bytes(), name)

    def test_active_row_seven_uses_final_p339_roles(self):
        registry = json.loads(REGISTRY.read_bytes())
        self.assertEqual(registry["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V15")
        row = registry["rows"][7]
        self.assertEqual(row["executable_id"], "publish-a8-product-binding")
        inputs = {item["name"]: item["schema_role"] for item in row["inputs"]}
        outputs = {item["name"]: item["schema_role"] for item in row["outputs"]}
        self.assertEqual(inputs["PUBLICATION_ROOT"], "publication-root-capability.v2")
        self.assertEqual(inputs["STAGING_ROOT"], "publication-root-capability.v2")
        self.assertEqual(inputs["ARCH_REVIEWS"], "a8-product-review-set.v1")
        self.assertEqual(
            outputs,
            {
                "GENERATION": "a8-product-publication-generation.v1",
                "CLAIM": "a8-product-publication-claim.v2",
                "POINTER": "a8-product-publication-pointer.v1",
                "TRANSACTION_RECEIPT": "a8-product-publication-transaction.v2",
            },
        )
        self.assertEqual(
            row["schema_roles"],
            [
                "a8-product-publication-claim.v2",
                "a8-product-publication-generation.v1",
                "a8-product-publication-pointer.v1",
                "a8-product-publication-transaction.v2",
                "accepted-a8-product-binding.v3",
                "publication-root-capability.v2",
            ],
        )

    def test_identity_registry_covers_every_new_p339_identity(self):
        registry = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        non_identity = {"a8-product-claim-target.v1.schema.json"}
        for name in P339_SCHEMAS:
            if name in non_identity:
                continue
            schema_value = json.loads(
                (ROOT / "docs/contracts/release" / name).read_bytes()
            )
            self.assertIn(schema_value["$id"], registry, name)

    def test_failed_attempt_receipt_does_not_require_a_nonexistent_generation(self):
        receipt = json.loads(
            (
                ROOT
                / "docs/contracts/release/a8-product-publication-transaction.v2.schema.json"
            ).read_bytes()
        )
        self.assertEqual(
            receipt["properties"]["generation"]["oneOf"][0],
            {"type": "null"},
        )
        self.assertEqual(
            receipt["properties"]["generation_record"]["oneOf"][0],
            {"type": "null"},
        )
        self.assertEqual(
            receipt["properties"]["candidate"]["oneOf"][0],
            {"type": "null"},
        )
        successful_arm = receipt["allOf"][0]["then"]["properties"]
        self.assertEqual(
            successful_arm["candidate"],
            {"$ref": "object-binding.v1.schema.json"},
        )

    def test_publisher_contract_accepts_the_real_hyphenated_executable_path(self):
        renderer = load_renderer()
        for document in (
            renderer.acceptance_receipt(),
            renderer.publication_claim(),
            renderer.transaction_receipt(),
        ):
            self.assertEqual(
                document["properties"]["publisher"]["pattern"],
                r"^/root/[a-z0-9_-]{1,64}$",
            )

    def test_v2_registry_schema_accepts_the_frozen_eight_argument_go_build(self):
        schema_value = json.loads(
            (
                ROOT
                / "docs/contracts/release/native-command-source-registry.v2.schema.json"
            ).read_bytes()
        )
        self.assertEqual(
            schema_value["$defs"]["CommandExecutableRuleV1"]["properties"]["go"][
                "oneOf"
            ][1]["properties"]["build_argv"]["minItems"],
            8,
        )


if __name__ == "__main__":
    unittest.main()
