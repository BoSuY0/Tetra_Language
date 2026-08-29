#!/usr/bin/env python3
"""Focused tests for the Native V49 source-capture kit launcher."""

from __future__ import annotations

import importlib.util
from pathlib import Path
import stat
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_source_capture_kit_v49.py"
RUNNER = ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go"


def load_module():
    spec = importlib.util.spec_from_file_location("native_source_capture_kit_v49", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Native V49 kit launcher renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeSourceCaptureKitV49Test(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()

    def test_launcher_uses_only_active_v49_output_roots(self):
        launcher = self.module.render_run_site().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertNotIn("native-toolchain-v48/source-intel", launcher)
        self.assertNotIn("native-toolchain-v48/source-amd", launcher)
        runner = RUNNER.read_text()
        self.assertIn(f'intelOutput      = "{self.module.INTEL_OUTPUT}"', runner)
        self.assertIn(f'amdOutput        = "{self.module.AMD_OUTPUT}"', runner)

    def test_write_then_check_is_exact_and_executable(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.module.write(root)
            self.module.check(root)
            launcher = root / "scripts/run-site.sh"
            self.assertEqual(launcher.read_bytes(), self.module.render_run_site())
            self.assertEqual(stat.S_IMODE(launcher.stat().st_mode), 0o755)
            packager = root / "scripts/package-evidence.sh"
            self.assertEqual(packager.read_bytes(), self.module.render_package_evidence())
            self.assertEqual(stat.S_IMODE(packager.stat().st_mode), 0o755)

    def test_packager_uses_only_active_v49_roots_and_v158_archive(self):
        packager = self.module.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, packager)
        self.assertIn(self.module.AMD_OUTPUT, packager)
        self.assertIn("tetra-v158-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v48", packager)
        self.assertNotIn("tetra-v157", packager)

    def test_check_rejects_the_consumed_v157_stale_root(self):
        stale = self.module.render_run_site().replace(
            b"native-toolchain-v49/source-intel",
            b"native-toolchain-v48/source-intel",
        )
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            target = root / "scripts/run-site.sh"
            target.parent.mkdir()
            target.write_bytes(stale)
            target.chmod(0o755)
            with self.assertRaisesRegex(RuntimeError, "launcher differs"):
                self.module.check(root)


if __name__ == "__main__":
    unittest.main()
