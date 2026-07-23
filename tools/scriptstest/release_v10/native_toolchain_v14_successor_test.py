import hashlib
import importlib.util
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]


def load_module(path: Path):
    spec = importlib.util.spec_from_file_location("native_toolchain_v14_registry", path)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class NativeToolchainV14SuccessorTest(unittest.TestCase):
    def test_authority_and_registry_are_exact_successors(self):
        authority = ROOT / "docs/architecture/native_toolchain_capsule_v14.md"
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V14`", authority.read_text())
        self.assertEqual(
            hashlib.sha256((ROOT / "docs/architecture/native_toolchain_capsule_v13.md").read_bytes()).hexdigest(),
            "676909ea5d30684d787addbd1839f304f1fbd81a3abd8c70bc4a1c4c66d811f9",
        )
        module = load_module(ROOT / "scripts/release/v1_0/native_toolchain_v14_registry.py")
        registry = json.loads((ROOT / "docs/release/v1_0/native-command-source-registry.v1.json").read_text())
        self.assertEqual(module.render(registry), registry)
        self.assertEqual(registry["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V14")


if __name__ == "__main__":
    unittest.main()
