from __future__ import annotations

import hashlib
import json
import struct
import unittest

from scripts.release.v1_0 import p74_reference_interpreter as p74


class ReferenceInterpreterTests(unittest.TestCase):
    def test_strict_json_rejects_duplicates_and_trailing_tokens(self) -> None:
        with self.assertRaisesRegex(p74.P74Error, "P74_FRAMING"):
            p74.strict_json(b'{"a":1,"a":2}\n')
        with self.assertRaisesRegex(p74.P74Error, "P74_FRAMING"):
            p74.strict_json(b'{"a":1} []\n')

    def test_strict_json_rejects_text_framing_mutations(self) -> None:
        for raw in (b'{}', b'{}\r\n', b'\xef\xbb\xbf{}\n', b'{"a":"\0"}\n'):
            with self.subTest(raw=raw), self.assertRaisesRegex(p74.P74Error, "P74_FRAMING"):
                p74.strict_json(raw)

    def test_canonical_json_is_order_independent(self) -> None:
        self.assertEqual(p74.canonical({"b": 1, "a": [True, None]}), b'{"a":[true,null],"b":1}')

    def test_checked_u64_arithmetic(self) -> None:
        self.assertEqual(p74.checked_add(1, 2), 3)
        self.assertEqual(p74.checked_mul(3, 4), 12)
        with self.assertRaisesRegex(p74.P74Error, "P74_RESOURCE_LIMIT"):
            p74.checked_add(p74.U64_MAX, 1)
        with self.assertRaisesRegex(p74.P74Error, "P74_RESOURCE_LIMIT"):
            p74.checked_mul(p74.U64_MAX, 2)

    def test_fault_classes_are_closed(self) -> None:
        self.assertEqual(p74.classify_axis("OPCODE_FIELD_CODE_MISSING"), 4)
        self.assertEqual(p74.classify_axis("QUERIES_TYPE_SINGLE_FAULT"), 5)
        self.assertEqual(p74.classify_axis("MANDATORY_cleanup_children"), 11)
        self.assertEqual(p74.classify_axis("RESOURCE_LIMIT_PLUS_ONE"), 13)
        with self.assertRaisesRegex(p74.P74Error, "P74_INTERNAL_HARNESS"):
            p74.classify_axis("UNKNOWN")

    def test_outcome_encoding_matches_fixed_abi(self) -> None:
        fixture = {
            "fixture_id": "V1F-00001", "fixture_kind": "RULE",
            "program_category": "TYPE", "program_id": 1, "program_ref": "x",
            "polarity": "POSITIVE", "base_environment": {},
            "base_environment_sha256": hashlib.sha256(b"{}").hexdigest(),
            "fault_axis": "NONE",
            "mutation": {"operator": "NONE", "json_pointer": "", "before_sha256": "0" * 64,
                         "operand": None},
            "expected_failure_class": 0, "coverage_obligations": ["RULE_PROGRAM:TYPE:x"],
        }
        raw = p74.encode_outcome(fixture, hashlib.sha256(b"{}").digest(), bytes(range(32)))
        self.assertEqual(len(raw), 192)
        self.assertEqual(raw[:8], b"T4RSOV1\0")
        self.assertEqual(struct.unpack_from(">HH", raw, 8), (1, 192))
        self.assertEqual(raw[12], 1)
        self.assertEqual(raw[144:176], hashlib.sha256(b"").digest())
        self.assertEqual(raw[176:192], bytes(16))

    def test_reject_outcome_has_zero_payload(self) -> None:
        fixture = {
            "fixture_id": "V1F-00001", "fixture_kind": "RULE",
            "program_category": "TYPE", "program_id": 1, "program_ref": "x",
            "polarity": "SINGLE_FAULT", "base_environment": {},
            "base_environment_sha256": hashlib.sha256(b"{}").hexdigest(),
            "fault_axis": "SURPLUS_FIELD",
            "mutation": {"operator": "REPLACE", "json_pointer": "/framing",
                         "before_sha256": "0" * 64, "operand": 1},
            "expected_failure_class": 3, "coverage_obligations": ["SURPLUS_FIELD"],
        }
        raw = p74.encode_outcome(fixture, hashlib.sha256(b"{}").digest(), bytes(range(32)))
        self.assertEqual(raw[12], 2)
        self.assertEqual(struct.unpack_from(">H", raw, 14)[0], 3)
        self.assertEqual(raw[32:64], bytes(32))
        self.assertEqual(raw[128:192], bytes(64))

    def test_graph_root_is_stable_under_fixture_order(self) -> None:
        left = {"polarity": "POSITIVE", "program_category": "A", "program_ref": "x"}
        right = {"polarity": "POSITIVE", "program_category": "B", "program_ref": "y"}
        self.assertEqual(p74.graph_root([left, right]), p74.graph_root([right, left]))

    def test_graph_root_rejects_duplicate_identity(self) -> None:
        fixture = {"polarity": "POSITIVE", "program_category": "A", "program_ref": "x"}
        with self.assertRaisesRegex(p74.P74Error, "P74_GRAPH_CLOSURE"):
            p74.graph_root([fixture, json.loads(json.dumps(fixture))])

    def test_path_validation_rejects_escape(self) -> None:
        for path in ("", "/absolute", "../escape", "a//b", "a/../b"):
            with self.subTest(path=path), self.assertRaisesRegex(p74.P74Error, "P74_CAPTURE"):
                p74.validate_path(path)


if __name__ == "__main__":
    unittest.main()
