import hashlib
import importlib.util
import json
import subprocess
import sys
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
SCHEMAS = ROOT / "docs/contracts/release"
RELEASE = ROOT / "docs/release/v1_0"
V16 = ROOT / "docs/architecture/native_toolchain_capsule_v16.md"
V17 = ROOT / "docs/architecture/native_toolchain_capsule_v17.md"
SCRIPT = ROOT / "scripts/release/v1_0/native_toolchain_v17_dynamic_hosts.py"
V16_SHA256 = "b1d118c9783cccd132244b90458535e00b258e55db1b7828186146788a9080d8"
SCHEMA_NAMES = (
    "bootstrap-host-observation.v1.schema.json",
    "heterogeneous-bootstrap-host-profile.v2.schema.json",
    "vmm-backend-registry.v1.schema.json",
    "dynamic-bootstrap-host-pair-selection.v1.schema.json",
    "bootstrap-vmm-feasibility.v2.schema.json",
)


def canonical(value):
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode()


def identity(domain, value, key):
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(
        domain.encode() + b"\0" + len(payload).to_bytes(8, "big") + payload
    ).hexdigest()


class NativeToolchainV17DynamicHostsTest(unittest.TestCase):
    def load_module(self):
        spec = importlib.util.spec_from_file_location("native_v17", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        return module

    def test_v16_authority_bytes_are_immutable(self):
        self.assertEqual(hashlib.sha256(V16.read_bytes()).hexdigest(), V16_SHA256)

    def test_v17_authority_selects_dynamic_physical_x86_64_hosts(self):
        text = V17.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V17`", text)
        self.assertIn(f"Parent SHA-256: `{V16_SHA256}`", text)
        self.assertIn("`dynamic-x86_64-bootstrap-host-pair-v2`", text)
        self.assertIn("same CPU vendor, family, and model", text)
        self.assertIn("does not supply either physical host lease", text)

    def test_schema_family_is_closed_and_cpu_identity_is_not_whitelisted(self):
        for name in SCHEMA_NAMES:
            schema = json.loads((SCHEMAS / name).read_bytes())
            self.assertEqual(
                schema["$schema"], "https://json-schema.org/draft/2020-12/schema"
            )
            self.assertFalse(schema["additionalProperties"], name)
        observation = json.loads(
            (SCHEMAS / SCHEMA_NAMES[0]).read_bytes()
        )
        cpu = observation["properties"]["cpu"]["properties"]
        self.assertEqual(
            observation["properties"]["architecture"], {"const": "x86_64"}
        )
        self.assertEqual(cpu["vendor_raw_hex"]["pattern"], "^[0-9a-f]{24}$")
        self.assertNotIn("enum", cpu["vendor_raw_hex"])
        self.assertNotIn("enum", cpu["family"])
        self.assertNotIn("enum", cpu["model"])
        self.assertEqual(cpu["long_mode"], {"const": True})
        self.assertEqual(cpu["sse2"], {"const": True})
        self.assertEqual(cpu["hypervisor_cpuid_bit"], {"const": False})

    def test_examples_accept_i9_arbitrary_models_and_unknown_vendor_bytes(self):
        module = self.load_module()
        examples = (
            module.test_observation(
                "GenuineIntel", family=6, model=183, stepping=1, suffix="i9"
            ),
            module.test_observation(
                "AuthenticAMD", family=26, model=222, stepping=7, suffix="amd"
            ),
            module.test_observation(
                "UnknownVndr!", family=91, model=777, stepping=3, suffix="unknown"
            ),
        )
        for example in examples:
            module.validate_host_observation(example)

    def test_examples_reject_non_x86_virtual_missing_features_and_malformed(self):
        module = self.load_module()
        cases = []
        for field, value in (
            ("architecture", "aarch64"),
            ("architecture", "riscv64"),
        ):
            item = module.test_observation(
                "GenuineIntel", family=6, model=183, stepping=1, suffix=value
            )
            item[field] = value
            cases.append(item)
        virtual = module.test_observation(
            "GenuineIntel", family=6, model=183, stepping=1, suffix="virtual"
        )
        virtual["cpu"]["hypervisor_cpuid_bit"] = True
        cases.append(virtual)
        no_long_mode = module.test_observation(
            "GenuineIntel", family=6, model=183, stepping=1, suffix="long-mode"
        )
        no_long_mode["cpu"]["long_mode"] = False
        cases.append(no_long_mode)
        no_sse2 = module.test_observation(
            "GenuineIntel", family=6, model=183, stepping=1, suffix="sse2"
        )
        no_sse2["cpu"]["sse2"] = False
        cases.append(no_sse2)
        malformed = module.test_observation(
            "GenuineIntel", family=6, model=183, stepping=1, suffix="malformed"
        )
        malformed["unexpected"] = True
        cases.append(malformed)
        for case in cases:
            with self.assertRaises(ValueError):
                module.validate_host_observation(case)

    def test_backend_registry_is_versioned_pinned_and_source_independent(self):
        registry = json.loads(
            (RELEASE / "bootstrap-vmm-backend-registry.v1.json").read_bytes()
        )
        self.assertEqual(registry["generation"], 1)
        self.assertEqual(
            [row["backend_id"] for row in registry["rows"]],
            ["qemu-tcg-11.0.2", "bochs-3.0"],
        )
        self.assertEqual([row["ordinal"] for row in registry["rows"]], [0, 1])
        schema = json.loads(
            (SCHEMAS / "vmm-backend-registry.v1.schema.json").read_bytes()
        )
        self.assertEqual(schema["properties"]["generation"], {"const": 1})
        self.assertEqual(schema["properties"]["row_count"], {"const": 2})
        self.assertEqual(schema["properties"]["rows"]["maxItems"], 2)
        self.assertEqual(
            {row["source_archive"]["source_id"] for row in registry["rows"]},
            {"SL-QEMU-11_0_2", "SL-BOCHS-3_0"},
        )
        self.assertEqual(
            len({row["source_root_sha256"] for row in registry["rows"]}), 2
        )
        self.assertEqual(
            registry["registry_id"],
            identity(
                "tetra.release.vmm-backend-registry.v1",
                registry,
                "registry_id",
            ),
        )

    def test_profile_uses_only_generic_v2_capability_bindings(self):
        schema = json.loads(
            (SCHEMAS / "heterogeneous-bootstrap-host-profile.v2.schema.json")
            .read_bytes()
        )
        keys = schema["properties"]["capability_binding_keys"]["const"]
        self.assertEqual(
            keys,
            [
                "host_0_observation_sha256",
                "host_1_observation_sha256",
                "host_0_tpm_quote_sha256",
                "host_1_tpm_quote_sha256",
                "host_0_backing_root_id",
                "host_1_backing_root_id",
                "backend_registry_sha256",
                "independence_proof_sha256",
                "lease_pair_sha256",
            ],
        )
        self.assertNotIn("intel", canonical(schema).decode())
        self.assertNotIn("amd", canonical(schema).decode())

    def test_renderer_check_is_clean(self):
        completed = subprocess.run(
            [sys.executable, str(SCRIPT), "--check", "--root", str(ROOT)],
            cwd=ROOT,
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertEqual(completed.returncode, 0, completed.stderr)

    def test_freeze_and_ledger_select_v17(self):
        freeze = (ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md").read_text(
            encoding="utf-8"
        )
        ledger = (RELEASE / "technical_decision_ledger.md").read_text(
            encoding="utf-8"
        )
        self.assertIn("`docs/architecture/native_toolchain_capsule_v17.md`", freeze)
        self.assertNotIn("`docs/architecture/native_toolchain_capsule_v16.md`", freeze)
        self.assertIn(
            "## TD-035 — Native Toolchain V17 dynamic x86-64 bootstrap hosts",
            ledger,
        )


if __name__ == "__main__":
    unittest.main()
