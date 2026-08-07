import hashlib
import importlib.util
import json
import os
import struct
import subprocess
import tempfile
import unittest
from unittest import mock
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
SCRIPT = ROOT / "scripts/release/v1_0/native_toolchain_v14_static.py"


def load_renderer():
    spec = importlib.util.spec_from_file_location("native_toolchain_v14_static", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


RENDERER = load_renderer()


class NativeToolchainV14StaticTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.outputs = RENDERER.render(ROOT, None)
        cls.values = {path: json.loads(raw) for path, raw in cls.outputs.items()}

    def test_closed_static_cardinalities_and_terminal_identity(self):
        plan = self.values[RENDERER.PLAN_PATH]
        self.assertEqual(plan["literal_row_count"], 47)
        self.assertEqual(len(plan["literal_rows"]), 47)
        self.assertEqual(plan["derivation_rule_count"], 3)
        self.assertEqual(
            [row["kind"] for row in plan["derivation_rules"]],
            [
                "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1",
                "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1",
                "NORMALIZED_GIT_ARCHIVE_V1",
            ],
        )
        terminal = [row for row in plan["literal_rows"] if row["source_id"] == "SL-RUST-1_97_1"]
        self.assertEqual(len(terminal), 1)
        self.assertEqual(terminal[0]["ordinal"], 29)
        self.assertEqual(terminal[0]["verification_level"], "AUDIT_BYTES_VERIFIED")
        self.assertEqual(terminal[0]["expected_size"], 242787896)
        self.assertEqual(terminal[0]["sha256"], "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2")

        matrix = self.values[RENDERER.MATRIX_PATH]
        self.assertEqual(matrix["row_count"], 8)
        corpus = self.values[RENDERER.CORPUS_PATH]
        self.assertEqual(corpus["source_tree"]["entry_count"], 323914)
        self.assertEqual(len(corpus["source_tree"]["rows"]), 323914)
        self.assertEqual(corpus["file_binding_count"], 5)
        self.assertEqual(corpus["test_row_count"], 5)
        self.assertIn("STATIC_EXPECTATION_NOT_SOURCE_CAPTURE", corpus["nonclaims"]["claims"])

    def test_outer_ids_and_ordered_digests_replay(self):
        checks = (
            (RENDERER.PLAN_PATH, "tetra.release.native-bootstrap-acquisition-plan.v1", "plan_id"),
            (RENDERER.PATCH_SET_PATH, "tetra.release.native-patch-set.v1", "patch_set_id"),
            (RENDERER.MATRIX_PATH, "tetra.release.phase-p-matrix.v3", "matrix_id"),
            (RENDERER.CORPUS_PATH, "tetra.release.rust-repair-corpus.v1", "corpus_id"),
            (RENDERER.RECIPE_PATH, "tetra.release.native-bootstrap-recipe.v3", "recipe_id"),
        )
        for path, domain, key in checks:
            value = self.values[path]
            self.assertEqual(value[key], RENDERER.identity(domain, value, key), path)
        plan = self.values[RENDERER.PLAN_PATH]
        self.assertEqual(
            plan["ordered_literal_rows_sha256"],
            RENDERER.ordered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", plan["literal_rows"]),
        )
        self.assertEqual(
            plan["ordered_derivation_rules_sha256"],
            RENDERER.ordered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", plan["derivation_rules"]),
        )

    def test_all_nested_static_identities_replay(self):
        plan = self.values[RENDERER.PLAN_PATH]
        for row in plan["literal_rows"]:
            self.assertEqual(row["row_id"], RENDERER.identity("tetra.release.native-bootstrap-source-row.v2", row, "row_id"))
            for authentication in row["authentication_objects"]:
                self.assertEqual(authentication["row_id"], RENDERER.identity("tetra.release.authentication-object.v1", authentication, "row_id"))
            for location in row["redirects"]:
                self.assertEqual(location["row_id"], RENDERER.identity("tetra.release.source-redirect-row.v1", location, "row_id"))
        for rule in plan["derivation_rules"]:
            self.assertEqual(rule["row_id"], RENDERER.identity("tetra.release.source-derivation-rule.v1", rule, "row_id"))

        patch_set = self.values[RENDERER.PATCH_SET_PATH]
        for row in patch_set["patches"]:
            self.assertEqual(row["row_id"], RENDERER.identity("tetra.release.native-patch-row.v1", row, "row_id"))
        matrix = self.values[RENDERER.MATRIX_PATH]
        for row in matrix["rows"]:
            self.assertEqual(row["row_id"], RENDERER.identity("tetra.release.phase-p-matrix-row.v3", row, "row_id"))

        corpus = self.values[RENDERER.CORPUS_PATH]
        tree = corpus["source_tree"]
        self.assertEqual(tree["source_tree_id"], RENDERER.identity("tetra.release.rust-extracted-tree.v1", tree, "source_tree_id"))
        self.assertEqual(tree["ordered_rows_sha256"], RENDERER.ordered("tetra.release.rust-extracted-tree.v1.ordered-rows", tree["rows"]))
        for ordinal, row in enumerate(tree["rows"]):
            self.assertEqual(row["ordinal"], ordinal)
            self.assertEqual(row["row_id"], RENDERER.identity("tetra.release.rust-tree-entry-row.v1", row, "row_id"))
        self.assertEqual(tree["stage0_row"], tree["rows"][tree["stage0_row"]["ordinal"]])
        for binding in corpus["file_bindings"]:
            self.assertEqual(binding["binding_id"], RENDERER.identity("tetra.release.source-file-binding.v1", binding, "binding_id"))
        for row in corpus["test_rows"]:
            self.assertEqual(row["row_id"], RENDERER.identity("tetra.release.rust-repair-test-row.v1", row, "row_id"))
            for environment in row["environment"]:
                self.assertEqual(environment["row_id"], RENDERER.identity("tetra.release.environment-row.v1", environment, "row_id"))

    def test_phase_cell_alias_preimage_and_patch_chain(self):
        aliases = ["P3-A-I-1", "P3-A-I-2", "P3-B-I-1", "P3-B-I-2", "P3-A-A-1", "P3-A-A-2", "P3-B-A-1", "P3-B-A-2"]
        matrix = self.values[RENDERER.MATRIX_PATH]
        for alias, row in zip(aliases, matrix["rows"]):
            raw = alias.encode()
            expected = hashlib.sha256(b"tetra.release.phase-p-cell-id.v1\0" + struct.pack(">Q", len(raw)) + raw).hexdigest()
            self.assertEqual(row["cell_id"], expected)

        source = Path("/home/tetra/.cache/tetra-language/rust-tree-v8-row5/src/bootstrap")
        if not source.exists():
            self.skipTest("exact Rust 1.97.1 bootstrap subtree is not cached")
        with tempfile.TemporaryDirectory(prefix="tetra-v14-patches-") as directory:
            target = Path(directory) / "src/bootstrap"
            target.parent.mkdir(parents=True)
            subprocess.run(["cp", "-a", str(source), str(target)], check=True)
            for patch in RENDERER.PATCH_PATHS:
                subprocess.run(["git", "-C", directory, "apply", "--check", str(ROOT / patch)], check=True)
                subprocess.run(["git", "-C", directory, "apply", str(ROOT / patch)], check=True)
            subprocess.run(["python3", "-m", "py_compile", str(target / "bootstrap.py")], check=True)
            vendor = Path(directory) / "vendor"
            vendor.mkdir()
            vendor_fd = os.open(vendor, os.O_RDONLY | os.O_DIRECTORY)
            rustc_fd = os.open("/bin/true", os.O_RDONLY)
            try:
                spec = importlib.util.spec_from_file_location("patched_rust_bootstrap", target / "bootstrap.py")
                patched = importlib.util.module_from_spec(spec)
                spec.loader.exec_module(patched)

                class FakeBuild:
                    use_vendored_sources = True
                    use_locked_deps = True
                    rust_root = directory
                    jobs = "1"

                    def get_toml(self, key, section=None):
                        if (key, section) == ("remap-debuginfo", "rust"):
                            return "true"
                        if (key, section) in (("download-ci-llvm", "llvm"), ("download-rustc", "rust")):
                            return "false"
                        return None

                build = FakeBuild()
                deterministic = {
                    "TETRA_NATIVE_BOOTSTRAP": "1", "TETRA_VENDOR_FD": str(vendor_fd),
                    "CARGO_NET_OFFLINE": "true", "CARGO_HOME": "/nonexistent",
                    "LC_ALL": "C", "LANG": "C", "TZ": "UTC", "PYTHONHASHSEED": "0",
                    "SOURCE_DATE_EPOCH": "1783990773", "ZERO_AR_DATE": "1", "ARFLAGS": "crD",
                    "RANLIBFLAGS": "-D", "TETRA_SORTED_OBJECTS": "1",
                    "TETRA_HOSTNAME": "tetra-bootstrap", "TETRA_RANDOM_SEED": "tetra-rust-1.97.1",
                    "TETRA_SOURCE_PREFIX": "/tetra/source", "TETRA_BUILD_PREFIX": "/tetra/build",
                    "TETRA_STAGE0_RUSTC_FD": str(rustc_fd),
                }
                with mock.patch.dict(os.environ, deterministic, clear=True):
                    patched.tetra_require_hermetic_vendor_only(build)
                    patched.tetra_require_reproducible_environment(build)
                    self.assertEqual(patched.RustBuild.program_config(build, "rustc"), "/proc/self/fd/" + str(rustc_fd))
                with mock.patch.dict(os.environ, {**deterministic, "CARGO_NET_OFFLINE": "false"}, clear=True):
                    with self.assertRaises(RuntimeError):
                        patched.tetra_require_hermetic_vendor_only(build)
            finally:
                os.close(rustc_fd)
                os.close(vendor_fd)

    def test_checked_files_are_canonical_and_current(self):
        for relative, raw in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), raw, relative)
            self.assertEqual(RENDERER.canonical(json.loads(raw)), raw, relative)


if __name__ == "__main__":
    unittest.main()
