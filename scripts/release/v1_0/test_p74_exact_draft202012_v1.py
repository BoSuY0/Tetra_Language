#!/usr/bin/env python3
"""Focused tests for the bounded P74 Draft 2020-12 profile."""

from __future__ import annotations

import copy
import importlib.util
import json
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
ENGINE_PATH = ROOT / "scripts/release/v1_0/p74_exact_draft202012_v1.py"
SCHEMA_PATH = (
    ROOT / "docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json"
)
INSTANCE_PATH = ROOT / "docs/contracts/release/v1-roadmap-json-resolution.v2.json"


def load_engine():
    spec = importlib.util.spec_from_file_location("p74_exact_profile", ENGINE_PATH)
    if spec is None or spec.loader is None:
        raise AssertionError("cannot load P74 engine")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class P74MaxLengthTest(unittest.TestCase):
    def setUp(self) -> None:
        self.engine = load_engine()

    def test_current_v2_json_authority_schema_compiles_and_validates(self) -> None:
        schema = json.loads(SCHEMA_PATH.read_text(encoding="utf-8"))
        instance = json.loads(INSTANCE_PATH.read_text(encoding="utf-8"))
        self.assertGreater(
            self.engine.validate_schema_and_instance(schema, instance),
            0,
        )

    def test_max_length_boundary_is_enforced(self) -> None:
        schema = {
            "$schema": self.engine.DIALECT,
            "type": "string",
            "maxLength": 3,
        }
        self.assertGreater(
            self.engine.validate_schema_and_instance(schema, "abc"),
            0,
        )
        with self.assertRaisesRegex(
            self.engine.Draft202012Reject,
            "maxLength mismatch",
        ):
            self.engine.validate_schema_and_instance(schema, "abcd")

    def test_invalid_max_length_values_reject_at_compile_time(self) -> None:
        base = {
            "$schema": self.engine.DIALECT,
            "type": "string",
            "maxLength": 3,
        }
        for invalid in (-1, True, "3"):
            with self.subTest(invalid=invalid):
                schema = copy.deepcopy(base)
                schema["maxLength"] = invalid
                with self.assertRaisesRegex(
                    self.engine.Draft202012Reject,
                    "invalid maxLength",
                ):
                    self.engine.validate_schema_and_instance(schema, "abc")

    def test_inverted_string_bounds_reject_at_compile_time(self) -> None:
        schema = {
            "$schema": self.engine.DIALECT,
            "type": "string",
            "minLength": 4,
            "maxLength": 3,
        }
        with self.assertRaisesRegex(
            self.engine.Draft202012Reject,
            "inverted string bounds",
        ):
            self.engine.validate_schema_and_instance(schema, "abc")


if __name__ == "__main__":
    unittest.main()
