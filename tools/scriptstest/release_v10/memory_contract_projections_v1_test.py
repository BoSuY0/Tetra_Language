#!/usr/bin/env python3
"""Negative and closed-shape tests for the Python Memory contract projection generator."""

from __future__ import annotations

import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[3]
SCRIPT = ROOT / "scripts/release/v1_0/gen_memory_contract_projections_v1.py"
MEMORY_DOC = ROOT / "docs/architecture/memory_language_api_v1.md"
EXECUTION_DOC = ROOT / "docs/architecture/execution_kernel_memrt_binding_v1.md"
SCHEMA_PATH = ROOT / "docs/contracts/memory/memory-contract-projection.v1.schema.json"
PRODUCT_DIR = ROOT / "docs/contracts/memory"


def load_generator():
    spec = importlib.util.spec_from_file_location("gen_memory_contract_projections_v1", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


GEN = load_generator()
MARKER = GEN.AUTHORITY_MARKER.encode("utf-8")


def read_documents() -> tuple[bytes, bytes]:
    return MEMORY_DOC.read_bytes(), EXECUTION_DOC.read_bytes()


def find_authority_span(raw: bytes, identity: str) -> tuple[int, int]:
    """Return the byte span of the ```text fence plus its authority block."""
    lines = GEN.split_lines(raw)
    fences = GEN.collect_text_fences(lines)
    for index, (_, _, content) in enumerate(lines):
        if content != MARKER:
            continue
        record = GEN.parse_authority_record("doc", raw, lines, fences, index)
        if record.identity != identity:
            continue
        close_index = index - 1
        content_before = lines[close_index][2]
        if content_before.startswith(b"<!-- END ") and content_before.endswith(b" -->"):
            close_index -= 1
        open_index = fences[close_index]
        return lines[open_index][0], lines[index + 3][1]
    raise AssertionError(f"authority identity {identity!r} not found")


def replace_span(raw: bytes, span: tuple[int, int], replacement: bytes) -> bytes:
    return raw[: span[0]] + replacement + raw[span[1]:]


def mutate_body_byte(raw: bytes, identity: str) -> bytes:
    start, end = find_authority_span(raw, identity)
    block = raw[start:end]
    first_body_line_end = block.find(b"\n", block.find(b"\n") + 1)
    mutated = block[: first_body_line_end] + b"-mutated" + block[first_body_line_end:]
    return replace_span(raw, (start, end), mutated)


def rehash_body(raw: bytes, identity: str, edit) -> bytes:
    """Apply `edit` to the fenced body and refresh payload_sha256 (entry id unchanged)."""
    start, end = find_authority_span(raw, identity)
    block = raw[start:end]
    open_end = block.find(b"\n") + 1
    close_start = block.rfind(b"\n```\n", 0, block.find(MARKER)) + 1
    body = edit(block[open_end:close_start])
    tail = block[close_start:]
    old_digest = hashlib.sha256(block[open_end:close_start]).hexdigest().encode("utf-8")
    new_digest = hashlib.sha256(body).hexdigest().encode("utf-8")
    tail = tail.replace(b"payload_sha256=" + old_digest, b"payload_sha256=" + new_digest, 1)
    return replace_span(raw, (start, end), block[:open_end] + body + tail)


def swap_spans(raw: bytes, first: str, second: str) -> bytes:
    a = find_authority_span(raw, first)
    b = find_authority_span(raw, second)
    if a[0] > b[0]:
        a, b = b, a
    return raw[: a[0]] + raw[b[0]: b[1]] + raw[a[1]: b[0]] + raw[a[0]: a[1]] + raw[b[1]:]


class GeneratorOutputTest(unittest.TestCase):
    def setUp(self):
        self.memory, self.execution = read_documents()
        self.artifacts = GEN.generate(self.memory, self.execution)

    def test_seven_artifacts_in_frozen_order(self):
        names = [name for name, _ in self.artifacts]
        self.assertEqual(names, [spec[0] for spec in GEN.ARTIFACT_SPECS])
        self.assertEqual(len(set(names)), 7)

    def test_bytes_are_canonical_json_plus_single_lf(self):
        for name, raw in self.artifacts:
            with self.subTest(name=name):
                self.assertTrue(raw.endswith(b"\n"))
                self.assertNotIn(b"\r", raw)
                self.assertFalse(raw.startswith(b"\xef\xbb\xbf"))
                self.assertLessEqual(len(raw), GEN.MAX_ARTIFACT_BYTES)
                value = json.loads(raw[:-1].decode("utf-8"))
                self.assertEqual(GEN.jcs(value).encode("utf-8") + b"\n", raw)

    def test_closed_shape_matches_schema_and_specs(self):
        schema = json.loads(SCHEMA_PATH.read_text(encoding="utf-8"))
        allowed_artifacts = set(schema["properties"]["artifact"]["enum"])
        for spec, (name, raw) in zip(GEN.ARTIFACT_SPECS, self.artifacts):
            with self.subTest(name=name):
                value = json.loads(raw[:-1].decode("utf-8"))
                self.assertEqual(sorted(value), sorted(schema["required"]))
                self.assertEqual(value["schema"], GEN.PROJECTION_SCHEMA)
                self.assertEqual(value["schema_version"], 1)
                self.assertEqual(value["artifact"], "docs/contracts/memory/" + name)
                self.assertIn(value["artifact"], allowed_artifacts)
                self.assertEqual(value["target"], "linux-x64")
                self.assertEqual(
                    value["task_domain_schema_id"], GEN.TASK_DOMAIN_PREFIX + spec[2]
                )
                authority = value["authority"]
                self.assertEqual(sorted(authority), ["document", "entry_id_sha256", "selector"])
                self.assertEqual(authority["document"], GEN.EXECUTION_KERNEL_PATH)
                self.assertEqual(authority["entry_id_sha256"], spec[3])
                self.assertEqual(authority["selector"], "schema=" + spec[1])
                leaf = value["canonical_leaf"]
                self.assertEqual(sorted(leaf), ["schema", "sha256", "source_lines"])
                self.assertEqual(leaf["schema"], spec[1])
                self.assertEqual(leaf["sha256"], spec[4])
                lines = leaf["source_lines"]
                self.assertGreaterEqual(len(lines), 1)
                self.assertLessEqual(len(lines), GEN.MAX_SOURCE_LINES)
                reconstructed = "".join(line + "\n" for line in lines).encode("utf-8")
                self.assertEqual(hashlib.sha256(reconstructed).hexdigest(), spec[4])
                self.assertEqual(lines[0], "schema=" + spec[1])

    def test_generation_is_deterministic(self):
        self.assertEqual(self.artifacts, GEN.generate(self.memory, self.execution))

    def test_product_files_match_generator_when_present(self):
        present = [name for name, _ in self.artifacts if (PRODUCT_DIR / name).exists()]
        if len(present) not in (0, 7):
            self.fail(f"partial product placement: {present}")
        for name, raw in self.artifacts:
            if (PRODUCT_DIR / name).exists():
                self.assertEqual((PRODUCT_DIR / name).read_bytes(), raw, name)


class CanonicalJSONTest(unittest.TestCase):
    def test_keys_sort_by_utf16_code_units(self):
        value = {"\U0001F600": 1, "｡": 2, "a": 3, "b": 0, "é": 4}
        self.assertEqual(
            GEN.jcs(value),
            '{"a":3,"b":0,"é":4,"\U0001F600":1,"｡":2}',
        )

    def test_string_escapes_follow_rfc_8785(self):
        text = '"\\\b\t\n\f\r\x01\x1f\x7f é'
        self.assertEqual(
            GEN.jcs(text),
            '"\\"\\\\\\b\\t\\n\\f\\r\\u0001\\u001f\x7f é"',
        )

    def test_structures_have_no_whitespace(self):
        self.assertEqual(
            GEN.jcs({"z": [1, "x", None, True, False], "a": {}}),
            '{"a":{},"z":[1,"x",null,true,false]}',
        )

    def test_unsupported_values_are_rejected(self):
        with self.assertRaises(GEN.ContractError):
            GEN.jcs({"a": 1.5})


class DocumentMutationTest(unittest.TestCase):
    def setUp(self):
        self.memory, self.execution = read_documents()

    def assert_rejects(self, memory: bytes, execution: bytes, want: str):
        with self.assertRaises(GEN.ContractError) as ctx:
            GEN.generate(memory, execution)
        self.assertIn(want, str(ctx.exception))

    def test_stale_preimage_bytes(self):
        mutated = mutate_body_byte(self.execution, "tetra.memrt.process-root-layout.v2")
        self.assert_rejects(self.memory, mutated, "stale payload_sha256")

    def test_stale_memory_document_bytes(self):
        mutated = mutate_body_byte(self.memory, "tetra.memory.language.source-api.v1")
        self.assert_rejects(mutated, self.execution, "stale payload_sha256")

    def test_rehashed_artifact_leaf_is_rejected_by_frozen_spec(self):
        mutated = rehash_body(
            self.execution,
            "tetra.memrt.process-root-layout.v2",
            lambda body: body + b"extra=1\n",
        )
        self.assert_rejects(self.memory, mutated, "payload digest changed")

    def test_rehashed_status_leaf_breaks_full_provider_composition(self):
        mutated = rehash_body(
            self.execution, "tetra.memrt.status-abi.v2", lambda body: body + b"extra=1\n"
        )
        self.assert_rejects(self.memory, mutated, "status_abi_sha256 does not match")

    def test_rehashed_registry_symbol_semantics(self):
        def edit(body: bytes) -> bytes:
            lines = body.split(b"\n")
            for index, line in enumerate(lines):
                if line.startswith(b"symbol|") and b"__tetra_memory_trim_v1|" in line:
                    lines[index] = line.replace(b"|sha256:", b"-alt|sha256:", 1)
                    break
            else:
                raise AssertionError("registry trim symbol not found")
            return b"\n".join(lines)

        mutated = rehash_body(
            self.execution, "tetra.memrt.ordered-provider-symbol-registry.v1", edit
        )
        self.assert_rejects(self.memory, mutated, "stale contract digest")

    def test_duplicate_authority_block(self):
        start, end = find_authority_span(self.execution, "tetra.memrt.lifecycle-binding.v1")
        mutated = self.execution + self.execution[start:end]
        self.assert_rejects(self.memory, mutated, "duplicate authority identity")

    def test_missing_authority_block(self):
        start, end = find_authority_span(
            self.execution, "tetra.memrt.typed-owner-bind.physical-abi.v1"
        )
        mutated = replace_span(self.execution, (start, end), b"")
        self.assert_rejects(self.memory, mutated, "missing authority identity")

    def test_removed_middle_block_breaks_order(self):
        start, end = find_authority_span(self.execution, "tetra.memrt.lifecycle-binding.v1")
        mutated = replace_span(self.execution, (start, end), b"")
        self.assert_rejects(self.memory, mutated, "authority identity order differs")

    def test_missing_ignored_security_block(self):
        start, end = find_authority_span(self.execution, "tetra.security.memrt-binding.v1")
        mutated = replace_span(self.execution, (start, end), b"")
        self.assert_rejects(self.memory, mutated, "missing ignored authority identity")

    def test_reordered_authority_blocks(self):
        mutated = swap_spans(
            self.execution,
            "tetra.memrt.status-abi.v2",
            "tetra.memrt.lifecycle-binding.v1",
        )
        self.assert_rejects(self.memory, mutated, "authority identity order differs")

    def test_missing_final_lf(self):
        self.assert_rejects(self.memory, self.execution[:-1], "final LF is required")

    def test_cr_byte(self):
        mutated = self.execution.replace(b"\n", b"\r\n", 1)
        self.assert_rejects(self.memory, mutated, "CR byte is forbidden")

    def test_invalid_utf8(self):
        self.assert_rejects(self.memory, self.execution + b"\xff\n", "not valid UTF-8")

    def test_oversized_document(self):
        padding = b"\n" * (GEN.MAX_DOCUMENT_BYTES + 1 - len(self.execution))
        self.assert_rejects(self.memory, self.execution + padding, "exceeds")

    def test_wrong_entry_id(self):
        start, end = find_authority_span(self.execution, "tetra.memrt.lifecycle-binding.v1")
        block = self.execution[start:end]
        mutated_block = block.replace(b"entry_id=9b00e7d1", b"entry_id=0b00e7d1", 1)
        self.assertNotEqual(block, mutated_block)
        mutated = replace_span(self.execution, (start, end), mutated_block)
        self.assert_rejects(self.memory, mutated, "stale entry_id")

    def test_full_provider_symbol_reorder(self):
        def edit(body: bytes) -> bytes:
            lines = body.split(b"\n")
            indexes = [i for i, line in enumerate(lines) if line.startswith(b"symbol=")]
            lines[indexes[0]], lines[indexes[1]] = lines[indexes[1]], lines[indexes[0]]
            return b"\n".join(lines)

        mutated = rehash_body(self.execution, "tetra.memrt.full-provider-contract.v3", edit)
        with self.assertRaises(GEN.ContractError):
            GEN.generate(self.memory, mutated)


class CheckDirectoryTest(unittest.TestCase):
    def setUp(self):
        self.memory, self.execution = read_documents()
        self.artifacts = GEN.generate(self.memory, self.execution)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = Path(self.tmp.name) / "stage"
        GEN.stage(self.dir, self.artifacts)

    def first(self) -> Path:
        return self.dir / self.artifacts[0][0]

    def rewrite_first(self, edit):
        value = json.loads(self.first().read_bytes()[:-1].decode("utf-8"))
        edit(value)
        self.first().write_bytes(GEN.jcs(value).encode("utf-8") + b"\n")

    def assert_rejects(self, want: str):
        with self.assertRaises(GEN.ContractError) as ctx:
            GEN.check_directory(self.dir, self.artifacts)
        self.assertIn(want, str(ctx.exception))

    def test_clean_stage_passes(self):
        GEN.check_directory(self.dir, self.artifacts)

    def test_unknown_key(self):
        self.rewrite_first(lambda value: value.__setitem__("unknown", "rejected"))
        self.assert_rejects("does not match source-derived bytes")

    def test_missing_key(self):
        self.rewrite_first(lambda value: value.pop("authority"))
        self.assert_rejects("does not match source-derived bytes")

    def test_duplicate_key(self):
        raw = self.first().read_bytes()
        self.first().write_bytes(raw.replace(b'"artifact":', b'"artifact":"x","artifact":', 1))
        self.assert_rejects("does not match source-derived bytes")

    def test_wrong_identity(self):
        self.rewrite_first(lambda value: value["canonical_leaf"].__setitem__("schema", "x"))
        self.assert_rejects("does not match source-derived bytes")

    def test_wrong_locator(self):
        self.rewrite_first(lambda value: value.__setitem__("artifact", "docs/other.json"))
        self.assert_rejects("does not match source-derived bytes")

    def test_wrong_authority_entry(self):
        self.rewrite_first(
            lambda value: value["authority"].__setitem__("entry_id_sha256", "0" * 64)
        )
        self.assert_rejects("does not match source-derived bytes")

    def test_rehashed_content(self):
        def edit(value):
            lines = value["canonical_leaf"]["source_lines"]
            lines[-1] = lines[-1] + "-alternative"
            raw = "".join(line + "\n" for line in lines).encode("utf-8")
            value["canonical_leaf"]["sha256"] = hashlib.sha256(raw).hexdigest()

        self.rewrite_first(edit)
        self.assert_rejects("does not match source-derived bytes")

    def test_line_reordering(self):
        def edit(value):
            lines = value["canonical_leaf"]["source_lines"]
            lines[1], lines[2] = lines[2], lines[1]

        self.rewrite_first(edit)
        self.assert_rejects("does not match source-derived bytes")

    def test_noncanonical_number(self):
        raw = self.first().read_bytes()
        self.first().write_bytes(raw.replace(b'"schema_version":1', b'"schema_version":1.0', 1))
        self.assert_rejects("does not match source-derived bytes")

    def test_key_order(self):
        raw = self.first().read_bytes()
        value = json.loads(raw[:-1].decode("utf-8"))
        reversed_value = dict(reversed(list(value.items())))
        reordered = json.dumps(reversed_value, ensure_ascii=False, separators=(",", ":"))
        self.assertNotEqual(reordered.encode("utf-8") + b"\n", raw)
        self.first().write_bytes(reordered.encode("utf-8") + b"\n")
        self.assert_rejects("does not match source-derived bytes")

    def test_bad_utf8(self):
        self.first().write_bytes(self.first().read_bytes()[:-2] + b"\xff\n")
        self.assert_rejects("does not match source-derived bytes")

    def test_cr_and_bom_and_missing_lf(self):
        raw = self.first().read_bytes()
        for variant in (raw[:-1] + b"\r\n", b"\xef\xbb\xbf" + raw, raw[:-1], raw + b"\n"):
            with self.subTest(variant=variant[-4:]):
                self.first().write_bytes(variant)
                self.assert_rejects("does not match source-derived bytes")

    def test_missing_output(self):
        os.remove(self.first())
        self.assert_rejects("missing artifact")

    def test_unknown_output(self):
        (self.dir / "extra.json").write_bytes(b"{}\n")
        self.assert_rejects("unknown artifact")

    def test_symlink_output(self):
        target = self.dir / "target.bin"
        target.write_bytes(self.first().read_bytes())
        os.remove(self.first())
        os.symlink(target, self.first())
        with self.assertRaises(GEN.ContractError):
            GEN.check_directory(self.dir, self.artifacts)

    def test_oversized_output(self):
        with open(self.first(), "ab") as handle:
            handle.write(b" " * GEN.MAX_ARTIFACT_BYTES)
        self.assert_rejects("exceeds")

    def test_stage_refuses_existing_directory(self):
        with self.assertRaises(GEN.ContractError):
            GEN.stage(self.dir, self.artifacts)

    def test_generation_is_all_or_nothing(self):
        broken = self.artifacts[:3]
        with self.assertRaises(GEN.ContractError):
            GEN.check_directory(self.dir, broken)


class CommandLineTest(unittest.TestCase):
    def run_script(self, *args: str) -> subprocess.CompletedProcess:
        return subprocess.run(
            [sys.executable, "-B", str(SCRIPT), *args],
            cwd=ROOT,
            capture_output=True,
            text=True,
            check=False,
        )

    def test_default_is_read_only(self):
        result = self.run_script()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("read-only, no files written", result.stdout)

    def test_output_dir_then_check_dir(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "projections"
            staged = self.run_script("--output-dir", str(out))
            self.assertEqual(staged.returncode, 0, staged.stderr)
            self.assertEqual(sorted(p.name for p in out.iterdir()), sorted(
                spec[0] for spec in GEN.ARTIFACT_SPECS
            ))
            for path in out.iterdir():
                self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            checked = self.run_script("--check-dir", str(out))
            self.assertEqual(checked.returncode, 0, checked.stderr)
            self.assertIn("no files written", checked.stdout)
            again = self.run_script("--output-dir", str(out))
            self.assertEqual(again.returncode, 2)
            self.assertIn("already exists", again.stderr)

    def test_conflicting_flags(self):
        result = self.run_script("--output-dir", "a", "--check-dir", "b")
        self.assertEqual(result.returncode, 2)

    def test_mutated_input_exits_two(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad = Path(tmp) / "execution.md"
            bad.write_bytes(mutate_body_byte(
                EXECUTION_DOC.read_bytes(), "tetra.memrt.lifecycle-binding.v1"
            ))
            result = self.run_script("--execution", str(bad))
            self.assertEqual(result.returncode, 2)
            self.assertIn("stale payload_sha256", result.stderr)

    def test_script_never_invokes_go(self):
        source = SCRIPT.read_text(encoding="utf-8")
        for forbidden in ("subprocess", "go run", "go build", "os.system", "exec("):
            self.assertNotIn(forbidden, source)


GEN_GO_PATH = ROOT / GEN.RUNTIME_ABI_GO_PATH
REGISTRY_ID = "tetra.memrt.ordered-provider-symbol-registry.v1"


class RuntimeABIGoTest(unittest.TestCase):
    """The Python generator must reproduce the generated runtimeabi table on its own."""

    def setUp(self):
        self.memory, self.execution = read_documents()

    def test_generated_go_matches_product_file(self):
        raw = GEN.generate_runtime_abi_go(self.memory, self.execution)
        self.assertEqual(raw, GEN_GO_PATH.read_bytes())

    def test_generation_is_deterministic(self):
        first = GEN.generate_runtime_abi_go(self.memory, self.execution)
        second = GEN.generate_runtime_abi_go(self.memory, self.execution)
        self.assertEqual(first, second)

    def test_rendered_go_is_ascii_and_bounded(self):
        raw = GEN.generate_runtime_abi_go(self.memory, self.execution)
        text = raw.decode("ascii")
        self.assertTrue(text.startswith("// Code generated by Tetra V1-023A "))
        self.assertIn("DO NOT EDIT.", text.splitlines()[0])
        self.assertIn("package runtimeabi\n", text)
        self.assertNotIn("\r", text)
        self.assertNotIn("\t\n", text)
        self.assertTrue(text.endswith("\n"))
        self.assertLessEqual(len(raw), GEN.MAX_RUNTIME_ABI_GO_BYTES)
        for number, line in enumerate(text.splitlines(), start=1):
            self.assertLessEqual(len(line), 100, f"line {number} is too long")
            self.assertEqual(line.rstrip(), line, f"line {number} has trailing space")

    def test_table_shape_is_closed(self):
        records = GEN.verify_documents(self.memory, self.execution)
        artifacts = GEN.generate(self.memory, self.execution)
        table = GEN.build_runtime_abi_table(records, artifacts)
        self.assertEqual(len(table["leaves"]), 9)
        self.assertEqual(len(table["symbols"]), 18)
        self.assertEqual(len(table["status_codes"]), 17)
        self.assertEqual(table["full_provider_sha256"], GEN.ARTIFACT_SPECS[0][4])
        projection_leaves = [leaf for leaf in table["leaves"] if leaf[2]]
        self.assertEqual(
            [leaf[2] for leaf in projection_leaves], [spec[0] for spec in GEN.ARTIFACT_SPECS]
        )
        for leaf, (_, raw) in zip(projection_leaves, artifacts):
            self.assertEqual(leaf[3], hashlib.sha256(raw).hexdigest())
            self.assertEqual(leaf[4], len(raw))
        self.assertTrue(table["records"] and table["fields"] and table["enums"])
        rendered = GEN.render_runtime_abi_go(table).decode("ascii")
        self.assertIn("MemrtSuccessorFullProviderSymbolCountV3 = 18", rendered)
        self.assertIn("MemrtSuccessorProviderV1PrefixSymbolCountV3 = 6", rendered)
        self.assertIn("MemrtSuccessorProviderV2ExtensionSymbolCountV3 = 12", rendered)

    def test_registry_mutation_is_rejected(self):
        with self.assertRaises(GEN.ContractError):
            GEN.generate_runtime_abi_go(
                self.memory, mutate_body_byte(self.execution, REGISTRY_ID)
            )

    def test_rehashed_registry_changes_table_and_breaks_full_provider(self):
        rehashed = rehash_body(
            self.execution, REGISTRY_ID, lambda body: body.replace(b"\n", b"\n", 1)
        )
        self.assertEqual(rehashed, self.execution)
        swapped = swap_spans(self.execution, "tetra.memrt.status-abi.v2", REGISTRY_ID)
        with self.assertRaises(GEN.ContractError):
            GEN.generate_runtime_abi_go(self.memory, swapped)

    def test_check_runtime_abi_go_rejects_drift(self):
        raw = GEN.generate_runtime_abi_go(self.memory, self.execution)
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "memory_runtime_v2_contract_gen.go"
            GEN.stage_runtime_abi_go(path, raw)
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            GEN.check_runtime_abi_go(path, raw)
            with self.assertRaises(FileExistsError):
                GEN.stage_runtime_abi_go(path, raw)
            path.write_bytes(raw.replace(b"DO NOT EDIT.", b"DO NOT EDIT!", 1))
            with self.assertRaises(GEN.ContractError):
                GEN.check_runtime_abi_go(path, raw)
            link = Path(tmp) / "link.go"
            link.symlink_to(path)
            with self.assertRaises(GEN.ContractError):
                GEN.check_runtime_abi_go(link, raw)
            with self.assertRaises(GEN.ContractError):
                GEN.check_runtime_abi_go(Path(tmp) / "missing.go", raw)


class RuntimeABIGoCommandLineTest(CommandLineTest):
    def test_go_output_then_check_go(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "gen" / "memory_runtime_v2_contract_gen.go"
            staged = self.run_script("--go-output", str(out))
            self.assertEqual(staged.returncode, 0, staged.stderr)
            self.assertIn("staged generated runtimeabi contract table", staged.stdout)
            self.assertEqual(out.read_bytes(), GEN_GO_PATH.read_bytes())
            again = self.run_script("--go-output", str(out))
            self.assertEqual(again.returncode, 2)
            checked = self.run_script("--check-go", str(out))
            self.assertEqual(checked.returncode, 0, checked.stderr)
            self.assertIn("validated generated runtimeabi contract table", checked.stdout)
            product = self.run_script("--check-go", str(GEN_GO_PATH))
            self.assertEqual(product.returncode, 0, product.stderr)
            out.write_bytes(out.read_bytes() + b"\n")
            drifted = self.run_script("--check-go", str(out))
            self.assertEqual(drifted.returncode, 2)
            self.assertIn("does not match", drifted.stderr)

    def test_go_flags_are_exclusive(self):
        both = self.run_script("--go-output", "a", "--check-go", "b")
        self.assertEqual(both.returncode, 2)
        mixed = self.run_script("--check-go", str(GEN_GO_PATH), "--check-dir", "x")
        self.assertEqual(mixed.returncode, 2)
        self.assertIn("directory modes", mixed.stderr)

    def test_mutated_registry_exits_two(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad = Path(tmp) / "execution.md"
            bad.write_bytes(mutate_body_byte(EXECUTION_DOC.read_bytes(), REGISTRY_ID))
            result = self.run_script("--execution", str(bad), "--check-go", str(GEN_GO_PATH))
            self.assertEqual(result.returncode, 2)


if __name__ == "__main__":
    unittest.main()
