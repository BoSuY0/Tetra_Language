import importlib.util
import pathlib
import sys
import unittest

sys.dont_write_bytecode = True
MODULE_PATH = pathlib.Path(__file__).with_name("engine.py")
SPEC = importlib.util.spec_from_file_location("tetra_engine_b", MODULE_PATH)
ENGINE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(ENGINE)


class EngineBTests(unittest.TestCase):
    def test_duplicate_keys_and_default_pass_reject(self):
        with self.assertRaisesRegex(ValueError, "duplicate"):
            ENGINE.strict_loads('{"schema":"x","schema":"x"}')
        with self.assertRaisesRegex(ValueError, "CLAIM_OPCODE_FORBIDDEN"):
            ENGINE.validate_closed_profile(
                {"declared_opcodes": ["LOAD_INPUT", "RETURN"], "programs": [["LOAD_INPUT", "DEFAULT_PASS", "RETURN"]]}
            )

    def test_raw_mutation_rejects(self):
        with self.assertRaisesRegex(ValueError, "RAW_OBJECT_DIGEST_MISMATCH"):
            ENGINE.verify_object_bytes({"bytes_u64": "3", "sha256": "0" * 64}, b"abc")

    def test_bootstrap_proof_task_range(self):
        for task in ("WK-EXE-03", "WK-EXE-04", "WK-EXE-05", "WK-EXE-06"):
            ENGINE.validate_task_id(task)
        for task in ("WK-EXE-02", "WK-EXE-07", "wk-exe-04"):
            with self.assertRaisesRegex(ValueError, "TASK_CONTRACT_DIGEST_MISMATCH"):
                ENGINE.validate_task_id(task)

    def test_freeze_generation_commitment_vector_and_invalid_digest(self):
        self.assertEqual(
            ENGINE.generation_commitment("11" * 32, "22" * 32, "33" * 32, "44" * 32),
            "05ea6fdb284fddaaa65244a90405de03c7d44861f475000c55e5d1a8cf1221c2",
        )
        for invalid in ("0" * 63, "GG" * 32, "AA" * 32):
            with self.assertRaisesRegex(ValueError, "BOOTSTRAP_GENERATION_COMMITMENT_INPUT_INVALID"):
                ENGINE.generation_commitment(invalid, "22" * 32, "33" * 32, "44" * 32)


if __name__ == "__main__":
    unittest.main()
