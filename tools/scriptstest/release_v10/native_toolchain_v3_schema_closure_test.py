#!/usr/bin/env python3
"""Structural checks for the V3 90-schema set under the active V4 override."""

from __future__ import annotations

import json
from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[3]
ARCHITECTURE = ROOT / "docs/architecture/native_toolchain_capsule_v3.md"
SHA256_PATTERN = "^[0-9a-f]{64}$"


def authority_rows() -> list[dict[str, object]]:
    text = ARCHITECTURE.read_text(encoding="utf-8")
    registry = text.split("## 13. Exact identity, schema-owner, and domain registry", 1)[1]
    registry = registry.split("## 14. Schema closure and independent replay", 1)[0]
    rows = []
    pattern = re.compile(
        r"^\d+\. type=(?P<type>\w+)\n"
        r"   id_key=(?P<id_key>[a-z0-9_]+)\n"
        r"   domain=(?P<domain>\S+)\n"
        r"   schema_path=\n     docs/contracts/release/\n     (?P<basename>\S+)\n"
        r"   schema_uri=\n     https://tetra-lang.org/schemas/release/\n     (?P=basename)$",
        re.MULTILINE,
    )
    authoritative = text.split("## Appendix B", 1)[0]
    for match in pattern.finditer(registry):
        type_name = match.group("type")
        layout = re.search(
            r"(?:Each )?" + re.escape(type_name) +
            r" has exactly:\n\n((?:    .*\n)+)",
            authoritative,
        )
        if layout is None:
            raise AssertionError(f"missing field layout: {type_name}")
        fields = " ".join(line.strip() for line in layout.group(1).splitlines()).split()
        if type_name == "NativeCommandSourceRowV1":
            fields.insert(fields.index("schema_roles"), "transport_bindings")
        if type_name == "NativeBootstrapCaptureReceiptV1":
            fields.insert(fields.index("cas_root"), "response_set_id")
        if type_name == "NativeBootstrapRecipeV2":
            fields.insert(fields.index("source_rows"), "generation")
            fields.insert(fields.index("source_rows"), "command_registry")
        rows.append({
            "type": type_name,
            "id_key": match.group("id_key"),
            "domain": match.group("domain"),
            "path": "docs/contracts/release/" + match.group("basename"),
            "uri": "https://tetra-lang.org/schemas/release/" + match.group("basename"),
            "fields": fields,
        })
    return rows


class NativeToolchainV3SchemaClosureTest(unittest.TestCase):
    def test_exact_identity_schema_pair_map_and_closed_fields(self):
        rows = authority_rows()
        self.assertEqual(len(rows), 90)
        self.assertEqual(len({row["type"] for row in rows}), 90)
        self.assertEqual(len({row["path"] for row in rows}), 90)
        self.assertEqual(len({row["uri"] for row in rows}), 90)
        expected_paths = {str(row["path"]) for row in rows}
        for row in rows:
            path = ROOT / str(row["path"])
            self.assertTrue(path.is_file(), str(row["path"]))
            schema = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(schema["$schema"], "https://json-schema.org/draft/2020-12/schema")
            self.assertEqual(schema["$id"], row["uri"])
            self.assertEqual(schema["title"], row["type"])
            self.assertEqual(schema["type"], "object")
            self.assertFalse(schema["additionalProperties"])
            self.assertEqual(schema["required"], row["fields"])
            self.assertEqual(list(schema["properties"]), row["fields"])
            self.assertTrue(all(schema["properties"][field] for field in row["fields"]))
            id_schema = schema["properties"][str(row["id_key"])]
            self.assertEqual(id_schema.get("type"), "string")
            self.assertEqual(id_schema.get("pattern"), SHA256_PATTERN)
            if "schema" in row["fields"]:
                self.assertEqual(schema["properties"]["schema"], {"const": row["uri"]})
            for field, contract in schema["properties"].items():
                if field.endswith("_count") or field in {"ordinal", "generation"}:
                    self.assertEqual(contract.get("type"), "integer", (row["type"], field))
                    minimum = 1 if (row["type"], field) == ("NativeBootstrapRecipeV2", "generation") else 0
                    self.assertEqual(contract.get("minimum"), minimum, (row["type"], field))
                if field == "bytes" or field.endswith("_bytes"):
                    self.assertEqual(contract.get("type"), "integer", (row["type"], field))
                    self.assertEqual(contract.get("minimum"), 0, (row["type"], field))
                    self.assertLessEqual(
                        contract.get("maximum"), 9007199254740991,
                        (row["type"], field),
                    )
                reference = contract.get("$ref")
                if reference is not None and not reference.startswith("#"):
                    resolved = "docs/contracts/release/" + reference.split("#", 1)[0]
                    self.assertIn(resolved, expected_paths, (row["type"], field, reference))

        nested_owners = {
            "A8ProductReviewSubjectV1": {
                "ArchitectureReviewSubjectArmV1", "ProductionReviewSubjectArmV1",
            },
            "A8ProductReviewV1": {"ResidualReviewNonclaimV1"},
            "A8ProductAcceptanceReceiptV1": {"ClaimTargetV1"},
            "NativeCommandSourceRegistryV1": {
                "CommandSourceRuleV1", "CommandExecutableRuleV1",
                "CommandBindingEvidenceV1",
            },
            "NativeCommandSourceRowV1": {"TransportBindingV1", "TransportArmV1"},
            "A8ProductPublicationTransactionReceiptV1": {
                "PublicationStepRowV1", "TransactionOutcomeV1",
            },
        }
        by_type = {
            str(row["type"]): json.loads(
                (ROOT / str(row["path"])).read_text(encoding="utf-8")
            )
            for row in rows
        }
        for owner, nested in nested_owners.items():
            self.assertEqual(set(by_type[owner].get("$defs", {})), nested)

        metadata = by_type["RustBootstrapMetadataReceiptV1"]
        for field in (
            "source_row", "source_tree", "tree_replay", "stage0_binding",
            "vendored_closure", "patch_set",
        ):
            self.assertEqual(
                metadata["properties"][field],
                {"$ref": "object-binding.v1.schema.json"},
                ("RustBootstrapMetadataReceiptV1", field),
            )
        authentication = by_type["AuthenticationObjectV1"]
        self.assertEqual(
            authentication["properties"]["object_id"]["pattern"],
            "^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$",
        )
        source_row = by_type["SourceLockRowV2"]
        for field in ("tag_object", "peeled_commit", "tree"):
            self.assertEqual(source_row["properties"][field]["oneOf"][0], {"const": ""})
            self.assertEqual(source_row["properties"][field]["oneOf"][1]["pattern"], "^[0-9a-f]{40}$")
        tree_entry = by_type["TreeEntryRowV1"]
        self.assertEqual(tree_entry["properties"]["hardlink_group"]["oneOf"][1]["type"], "integer")
        for field in ("sha256", "link_target", "hardlink_group"):
            self.assertEqual(tree_entry["properties"][field]["oneOf"][0], {"type": "null"})
        self.assertEqual(by_type["PatchRowV1"]["properties"]["semantic_contract"]["type"], "string")
        self.assertNotIn("pattern", by_type["PatchRowV1"]["properties"]["semantic_contract"])
        self.assertEqual(metadata["properties"]["site"]["enum"], ["HOST_I", "HOST_A"])
        self.assertEqual(metadata["properties"]["result"]["enum"], ["PASS", "FAIL"])
        failure = by_type["FailureReceiptV1"]
        self.assertEqual(failure["properties"]["exit_status"]["minimum"], 1)
        self.assertEqual(failure["properties"]["diagnostic_bytes"]["maximum"], 65536)
        self.assertEqual(failure["properties"]["publication_state"], {"const": "NO_PUBLICATION"})
        extracted_tree = by_type["RustExtractedTreeManifestV1"]
        self.assertIn("Native Toolchain V6", extracted_tree["$comment"])
        self.assertEqual(
            extracted_tree["properties"]["root_name"],
            {"const": "rustc-1.97.1-src"},
        )
        self.assertEqual(
            extracted_tree["properties"]["archive_profile"],
            {"const": "RUST_1_97_1_SOURCE_V2"},
        )
        for field, value in {
            "entry_count": 323914,
            "directory_count": 42427,
            "regular_count": 281339,
            "symlink_count": 148,
            "hardlink_group_count": 0,
        }.items():
            self.assertEqual(extracted_tree["properties"][field]["const"], value)
        self.assertEqual(extracted_tree["properties"]["rows"]["minItems"], 323914)
        self.assertEqual(extracted_tree["properties"]["rows"]["maxItems"], 323914)
        link_target = by_type["TreeEntryRowV1"]["properties"]["link_target"]["oneOf"][1]
        self.assertEqual(link_target["type"], "string")
        self.assertEqual(link_target["minLength"], 1)
        self.assertEqual(link_target["maxLength"], 240)
        self.assertEqual(link_target["pattern"], "^(?!/)(?!.*\\x00).+$")

    def test_all_schemas_reject_missing_and_additional_fields_by_construction(self):
        for row in authority_rows():
            schema = json.loads((ROOT / str(row["path"])).read_text(encoding="utf-8"))
            declared = set(schema["properties"])
            required = set(schema["required"])
            for field in declared:
                self.assertNotEqual(required - {field}, required)
            self.assertFalse(schema["additionalProperties"])
            self.assertNotIn("unexpected", declared)

    def test_capsule_uses_bindings_and_toolchain_lock_schema_is_finite(self):
        by_type = {
            str(row["type"]): json.loads(
                (ROOT / str(row["path"])).read_text(encoding="utf-8")
            )
            for row in authority_rows()
        }
        binding = {"$ref": "object-binding.v1.schema.json"}
        capsule = by_type["NativeBootstrapCapsuleV2"]
        for field in (
            "source_lock", "recipe", "command_registry", "patch_set", "host_pair",
            "phase_c", "phase_p", "equality", "qualification", "acquire",
            "rust_terminal", "go_terminal", "python_terminal", "lane_set",
            "installed_tree", "merkle_dag", "toolchain_lock",
        ):
            self.assertEqual(capsule["properties"][field], binding, field)
        for field in ("build_receipts", "output_manifests"):
            self.assertEqual(
                capsule["properties"][field],
                {
                    "type": "array",
                    "items": binding,
                    "minItems": 8,
                    "maxItems": 8,
                },
                field,
            )

        lock = by_type["ToolchainLockV2"]
        self.assertEqual(lock["properties"]["capsule"], binding)
        self.assertEqual(lock["properties"]["schema_version"]["const"], 2)
        self.assertEqual(lock["properties"]["lane_count"]["const"], 5)
        self.assertEqual(lock["properties"]["lanes"]["minItems"], 5)
        self.assertEqual(lock["properties"]["lanes"]["maxItems"], 5)


if __name__ == "__main__":
    unittest.main()
