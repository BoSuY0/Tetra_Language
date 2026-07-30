#!/usr/bin/env python3
"""Render Native V17 dynamic physical x86-64 host authorities."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import struct
from pathlib import Path
from typing import Any


ROOT = Path(__file__).resolve().parents[3]
SCHEMA_ROOT = Path("docs/contracts/release")
RELEASE_ROOT = Path("docs/release/v1_0")
SCHEMA_BASE = "https://tetra-lang.org/schemas/release/"
DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V17"
PROFILE = "dynamic-x86_64-bootstrap-host-pair-v2"
PHYSICAL_RAM_MIN = 17_179_869_184
MEMORY_MAX = 12_884_901_888
MEMORY_HIGH = 11_811_160_064
HEX_PATTERN = "^[0-9a-f]{64}$"
NAMES = (
    "bootstrap-host-observation.v1.schema.json",
    "heterogeneous-bootstrap-host-profile.v2.schema.json",
    "vmm-backend-registry.v1.schema.json",
    "dynamic-bootstrap-host-pair-selection.v1.schema.json",
    "bootstrap-vmm-feasibility.v2.schema.json",
)
CAPABILITY_BINDING_KEYS = [
    "host_0_observation_sha256",
    "host_1_observation_sha256",
    "host_0_tpm_quote_sha256",
    "host_1_tpm_quote_sha256",
    "host_0_backing_root_id",
    "host_1_backing_root_id",
    "backend_registry_sha256",
    "independence_proof_sha256",
    "lease_pair_sha256",
]
INDEPENDENCE_FIELDS = [
    "machine_id",
    "tpm_ek_sha256",
    "tpm_nonce_quote_sha256",
    "host_lease_id",
    "kernel_sha256",
    "kernel_config_sha256",
    "kernel_recipe_sha256",
    "kernel_builder_root_sha256",
    "harness_source_sha256",
    "harness_executable_sha256",
    "harness_builder_root_sha256",
    "harness_implementation_sha256",
    "storage_id",
    "backing_root_id",
]


def canonical(value: object) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode()


def identity(domain: str, value: dict[str, Any], key: str) -> str:
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(
        domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


def bind(domain: str, value: dict[str, Any], key: str) -> dict[str, Any]:
    value[key] = identity(domain, value, key)
    return value


def closed(
    properties: dict[str, Any], required: tuple[str, ...] | None = None
) -> dict[str, Any]:
    return {
        "type": "object",
        "additionalProperties": False,
        "required": list(required or properties),
        "properties": properties,
    }


def schema(name: str, title: str, body: dict[str, Any]) -> dict[str, Any]:
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": SCHEMA_BASE + name,
        "title": title,
        **body,
    }


HEX = {"type": "string", "pattern": HEX_PATTERN}
TOKEN = {"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9_.:-]{0,255}$"}
RELATIVE_PATH = {
    "type": "string",
    "pattern": "^(?!/)(?!.*(?:^|/)\\.\\.?(?:/|$))(?!.*\\x00).{1,4096}$",
}
RFC3339 = {
    "type": "string",
    "format": "date-time",
    "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$",
}


def isolation_schema() -> dict[str, Any]:
    return closed(
        {
            "network_absent": {"const": True},
            "swap_absent": {"const": True},
            "zram_absent": {"const": True},
            "zswap_enabled": {"const": False},
            "overcommit_memory": {"const": 2},
            "overcommit_ratio": {"const": 100},
            "overcommit_kbytes": {"const": 0},
            "memory_max": {"const": MEMORY_MAX},
            "memory_high": {"const": MEMORY_HIGH},
            "memory_swap_max": {"const": 0},
            "memory_oom_group": {"const": True},
            "pids_max": {"const": 64},
            "zero_memory_events": {"const": True},
        }
    )


def host_observation_schema() -> dict[str, Any]:
    return schema(
        NAMES[0],
        "Tetra runtime physical x86-64 bootstrap host observation v1",
        closed(
            {
                "schema": {
                    "const": "tetra.release.bootstrap-host-observation.v1"
                },
                "observation_id": HEX,
                "captured_at": RFC3339,
                "host_lease_id": TOKEN,
                "architecture": {"const": "x86_64"},
                "cpu": closed(
                    {
                        "vendor_raw_hex": {
                            "type": "string",
                            "pattern": "^[0-9a-f]{24}$",
                        },
                        "family": {
                            "type": "integer",
                            "minimum": 0,
                            "maximum": 4294967295,
                        },
                        "model": {
                            "type": "integer",
                            "minimum": 0,
                            "maximum": 4294967295,
                        },
                        "stepping": {
                            "type": "integer",
                            "minimum": 0,
                            "maximum": 255,
                        },
                        "long_mode": {"const": True},
                        "sse2": {"const": True},
                        "hypervisor_cpuid_bit": {"const": False},
                    }
                ),
                "physical_ram_bytes": {
                    "type": "integer",
                    "minimum": PHYSICAL_RAM_MIN,
                },
                "tpm": closed(
                    {
                        "version": {"const": "2.0"},
                        "measured_boot": {"const": True},
                        "cas_nonce_quote": {"const": True},
                        "fresh_quote": {"const": True},
                        "ek_sha256": HEX,
                        "nonce_quote_sha256": HEX,
                    }
                ),
                "iommu": {"const": "enabled"},
                "measured_boot": closed(
                    {
                        "kernel_sha256": HEX,
                        "kernel_config_sha256": HEX,
                        "kernel_recipe_sha256": HEX,
                        "kernel_builder_root_sha256": HEX,
                        "boot_pcrs_sha256": HEX,
                        "initramfs_sha256": HEX,
                        "harness_source_sha256": HEX,
                        "harness_executable_sha256": HEX,
                        "harness_builder_root_sha256": HEX,
                        "harness_implementation_sha256": HEX,
                        "syscall_trace": {"const": True},
                        "signer_chain_sha256": HEX,
                    }
                ),
                "isolation": isolation_schema(),
                "identities": closed(
                    {
                        "machine_id": TOKEN,
                        "storage_id": TOKEN,
                        "backing_root_id": TOKEN,
                    }
                ),
                "fixture": {"type": "boolean"},
            }
        ),
    )


def host_profile_schema() -> dict[str, Any]:
    return schema(
        NAMES[1],
        "Tetra dynamic heterogeneous bootstrap host profile v2",
        closed(
            {
                "schema": {
                    "const": "tetra.release.heterogeneous-bootstrap-host-profile.v2"
                },
                "profile_id": {"const": PROFILE},
                "decision_id": {"const": DECISION},
                "generation": {"const": 2},
                "architecture": {"const": "x86_64"},
                "host_slots": {"const": ["HOST_0", "HOST_1"]},
                "physical_ram_min": {"const": PHYSICAL_RAM_MIN},
                "required_cpu_features": {"const": ["long_mode", "sse2"]},
                "reject_hypervisor_cpuid_bit": {"const": True},
                "tpm": closed(
                    {
                        "version": {"const": "2.0"},
                        "measured_boot": {"const": True},
                        "cas_nonce_quote": {"const": True},
                        "fresh_quote": {"const": True},
                    }
                ),
                "iommu": {"const": "enabled"},
                "isolation": isolation_schema(),
                "machine": {
                    "$ref": "deterministic-bootstrap-machine.v1.schema.json"
                },
                "campaign": closed(
                    {
                        "seeds": {"const": ["a", "b"]},
                        "nonpromoting": {"const": True},
                        "destroy_output": {"const": True},
                        "cross_cell_cache": {"const": False},
                        "base_cut": {
                            "const": "BOOTSTRAP_CONVERGENCE_CAPSULE_V1:GCC-10.5.0"
                        },
                        "go_suffix": {
                            "const": "GO_BOOTSTRAP_REHEARSAL_SUFFIX_V1:20260507+go1.17.13"
                        },
                        "jobs": {"const": 1},
                        "task_wall_seconds": {"const": 15_552_000},
                    }
                ),
                "capability_binding_keys": {"const": CAPABILITY_BINDING_KEYS},
                "cross_host_independence": closed(
                    {
                        "cpu_identity": {"const": "may-match"},
                        "machine_id": {"const": "distinct"},
                        "tpm_ek": {"const": "distinct"},
                        "tpm_nonce_quote": {"const": "distinct"},
                        "lease": {"const": "distinct"},
                        "kernel_ancestry": {"const": "distinct"},
                        "harness_ancestry": {"const": "distinct"},
                        "vmm_source_root": {"const": "distinct"},
                        "storage": {"const": "distinct"},
                        "backing_root": {"const": "distinct"},
                    }
                ),
                "profile_sha256": HEX,
            }
        ),
    )


def backend_registry_schema() -> dict[str, Any]:
    backend = closed(
        {
            "ordinal": {
                "type": "integer",
                "minimum": 0,
                "maximum": 4294967295,
            },
            "backend_id": TOKEN,
            "version": TOKEN,
            "execution_core": TOKEN,
            "hardware_acceleration": {"const": False},
            "source_archive": closed(
                {
                    "source_id": TOKEN,
                    "url": {
                        "type": "string",
                        "format": "uri",
                        "pattern": "^https://",
                    },
                    "bytes": {"type": "integer", "minimum": 1},
                    "sha256": HEX,
                }
            ),
            "patch": closed({"path": RELATIVE_PATH, "sha256": HEX}),
            "launcher": TOKEN,
            "source_root_sha256": HEX,
            "row_id": HEX,
        }
    )
    result = schema(
        NAMES[2],
        "Tetra append-only VMM backend registry v1",
        closed(
            {
                "schema": {"const": "tetra.release.vmm-backend-registry.v1"},
                "decision_id": {"const": DECISION},
                "generation": {
                    "type": "integer",
                    "minimum": 1,
                    "maximum": 4294967295,
                },
                "predecessor_registry_id": {
                    "oneOf": [{"type": "null"}, HEX]
                },
                "append_only": {"const": True},
                "row_count": {
                    "type": "integer",
                    "minimum": 2,
                    "maximum": 65535,
                },
                "rows": {
                    "type": "array",
                    "minItems": 2,
                    "maxItems": 65535,
                    "items": {"$ref": "#/$defs/backend"},
                },
                "registry_id": HEX,
            }
        ),
    )
    result["$defs"] = {"backend": backend}
    return result


def pair_selection_schema() -> dict[str, Any]:
    host = closed(
        {
            "slot": {"enum": ["HOST_0", "HOST_1"]},
            "observation_sha256": HEX,
            "observation": {"$ref": NAMES[0]},
            "backend_ordinal": {
                "type": "integer",
                "minimum": 0,
                "maximum": 4294967295,
            },
            "backend_id": TOKEN,
            "backend_row_id": HEX,
            "backend_source_root_sha256": HEX,
        }
    )
    proof_entry = closed(
        {
            "field": {"enum": INDEPENDENCE_FIELDS},
            "host_0_sha256": HEX,
            "host_1_sha256": HEX,
        }
    )
    proof = closed(
        {
            "schema": {
                "const": "tetra.release.bootstrap-host-independence-proof.v1"
            },
            "entries": {
                "type": "array",
                "minItems": len(INDEPENDENCE_FIELDS),
                "maxItems": len(INDEPENDENCE_FIELDS),
                "items": proof_entry,
            },
            "proof_id": HEX,
        }
    )
    result = schema(
        NAMES[3],
        "Tetra deterministic dynamic bootstrap host pair selection v1",
        closed(
            {
                "schema": {
                    "const": "tetra.release.dynamic-bootstrap-host-pair-selection.v1"
                },
                "profile": {"$ref": NAMES[1]},
                "profile_sha256": HEX,
                "backend_registry": {"$ref": NAMES[2]},
                "backend_registry_sha256": HEX,
                "capability_receipt": {
                    "$ref": "external-capability-receipt.v1.schema.json"
                },
                "capability_receipt_sha256": HEX,
                "hosts": {
                    "type": "array",
                    "minItems": 2,
                    "maxItems": 2,
                    "items": {"$ref": "#/$defs/host"},
                },
                "independence_proof": proof,
                "independence_proof_sha256": HEX,
                "lease_pair_sha256": HEX,
                "selection_id": HEX,
            }
        ),
    )
    result["$defs"] = {"host": host}
    return result


def feasibility_schema() -> dict[str, Any]:
    return schema(
        NAMES[4],
        "Tetra dynamic bootstrap VMM feasibility receipt v2",
        closed(
            {
                "schema": {
                    "const": "tetra.release.bootstrap-vmm-feasibility.v2"
                },
                "selection_id": HEX,
                "selection_sha256": HEX,
                "capability_receipt_sha256": HEX,
                "lease_id": TOKEN,
                "attempt_id": TOKEN,
                "profile_id": {"const": PROFILE},
                "profile_sha256": HEX,
                "slot": {"enum": ["HOST_0", "HOST_1"]},
                "observation_sha256": HEX,
                "backend_registry_sha256": HEX,
                "backend": TOKEN,
                "seed": {"enum": ["a", "b"]},
                "machine_id": {"const": "TETRA_DETERMINISTIC_MACHINE_V1"},
                "instruction_count": {
                    "type": "integer",
                    "minimum": 1,
                    "maximum": 17_592_186_044_416,
                },
                "host_nanoseconds": {
                    "type": "integer",
                    "minimum": 1,
                    "maximum": 3_888_000_000_000_000,
                },
                "integer_rate": {"type": "integer", "minimum": 4_525_000},
                "guest_peak_rss": {
                    "type": "integer",
                    "minimum": 0,
                    "maximum": 8_589_934_592,
                },
                "cgroup_memory_peak": {
                    "type": "integer",
                    "minimum": 0,
                    "maximum": MEMORY_MAX,
                },
                "page_cache_charge": {
                    "type": "integer",
                    "minimum": 0,
                    "maximum": MEMORY_MAX,
                },
                "memory_events": closed(
                    {
                        "high": {"const": 0},
                        "max": {"const": 0},
                        "oom": {"const": 0},
                        "oom_kill": {"const": 0},
                        "oom_group_kill": {"const": 0},
                    }
                ),
                "output_bytes": {
                    "type": "integer",
                    "minimum": 0,
                    "maximum": 68_719_476_736,
                },
                "exit_status": {"const": 0},
                "base_cut_complete": {"const": True},
                "suffix": closed(
                    {
                        "maintained_bootstrap_built": {"const": True},
                        "dist_tests_passed": {"const": True},
                        "hello_passed": {"const": True},
                        "hello_stdout": {"const": "hello, world\n"},
                        "go_1_17_13_built": {"const": True},
                        "std_cmd_tests_passed": {"const": True},
                        "go_1_17_13_hello_passed": {"const": True},
                    }
                ),
                "transcript_root_sha256": HEX,
                "nonpromoting_tree_sha256": HEX,
                "independent_decode_agrees": {"const": True},
                "output_destroyed": {"const": True},
                "cache_destroyed": {"const": True},
                "nonpromoting": {"const": True},
                "fixture": {"const": False},
                "receipt_sha256": HEX,
            }
        ),
    )


def source_root(row: dict[str, Any]) -> str:
    value = {
        "execution_core": row["execution_core"],
        "source_archive": row["source_archive"],
        "patch": row["patch"],
    }
    payload = canonical(value)
    return hashlib.sha256(
        b"tetra.release.vmm-backend-source-root.v1\0"
        + struct.pack(">Q", len(payload))
        + payload
    ).hexdigest()


def backend_registry() -> dict[str, Any]:
    rows = [
        {
            "ordinal": 0,
            "backend_id": "qemu-tcg-11.0.2",
            "version": "11.0.2",
            "execution_core": "TCG",
            "hardware_acceleration": False,
            "source_archive": {
                "source_id": "SL-QEMU-11_0_2",
                "url": "https://download.qemu.org/qemu-11.0.2.tar.xz",
                "bytes": 141_403_712,
                "sha256": "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5",
            },
            "patch": {
                "path": "tools/native-bootstrap/patches/qemu/0001-bootstrap-deterministic-machine-v1.patch",
                "sha256": "5d93880c7e91c390fa79ca81544702f493214b8950e7cce4af0d263fce5d140e",
            },
            "launcher": "BOOTSTRAP_LAUNCHER_ASM_V1",
            "source_root_sha256": "",
            "row_id": "",
        },
        {
            "ordinal": 1,
            "backend_id": "bochs-3.0",
            "version": "3.0",
            "execution_core": "interpreter",
            "hardware_acceleration": False,
            "source_archive": {
                "source_id": "SL-BOCHS-3_0",
                "url": "https://downloads.sourceforge.net/project/bochs/bochs/3.0/bochs-3.0.tar.gz",
                "bytes": 5_680_930,
                "sha256": "cb6f542b51f35a2cc9206b2a980db5602b7cd1b7cf2e4ed4f116acd5507781aa",
            },
            "patch": {
                "path": "tools/native-bootstrap/patches/bochs/0001-bootstrap-deterministic-machine-v1.patch",
                "sha256": "4a5d5b88dc944cb960723c4e963f65c9dc02466a157951ffcb254120a8959f33",
            },
            "launcher": "BOOTSTRAP_LAUNCHER_C_V1",
            "source_root_sha256": "",
            "row_id": "",
        },
    ]
    for row in rows:
        row["source_root_sha256"] = source_root(row)
        bind("tetra.release.vmm-backend-row.v1", row, "row_id")
    return bind(
        "tetra.release.vmm-backend-registry.v1",
        {
            "schema": "tetra.release.vmm-backend-registry.v1",
            "decision_id": DECISION,
            "generation": 1,
            "predecessor_registry_id": None,
            "append_only": True,
            "row_count": len(rows),
            "rows": rows,
            "registry_id": "",
        },
        "registry_id",
    )


def host_profile(root: Path) -> dict[str, Any]:
    old = json.loads(
        (
            root
            / RELEASE_ROOT
            / "heterogeneous-bootstrap-host-profile-intel.json"
        ).read_bytes()
    )
    return bind(
        "tetra.release.heterogeneous-bootstrap-host-profile.v2",
        {
            "schema": "tetra.release.heterogeneous-bootstrap-host-profile.v2",
            "profile_id": PROFILE,
            "decision_id": DECISION,
            "generation": 2,
            "architecture": "x86_64",
            "host_slots": ["HOST_0", "HOST_1"],
            "physical_ram_min": PHYSICAL_RAM_MIN,
            "required_cpu_features": ["long_mode", "sse2"],
            "reject_hypervisor_cpuid_bit": True,
            "tpm": old["tpm"],
            "iommu": "enabled",
            "isolation": old["isolation"],
            "machine": old["machine"],
            "campaign": old["campaign"],
            "capability_binding_keys": CAPABILITY_BINDING_KEYS,
            "cross_host_independence": {
                "cpu_identity": "may-match",
                "machine_id": "distinct",
                "tpm_ek": "distinct",
                "tpm_nonce_quote": "distinct",
                "lease": "distinct",
                "kernel_ancestry": "distinct",
                "harness_ancestry": "distinct",
                "vmm_source_root": "distinct",
                "storage": "distinct",
                "backing_root": "distinct",
            },
            "profile_sha256": "",
        },
        "profile_sha256",
    )


def _digest(label: str) -> str:
    return hashlib.sha256(label.encode()).hexdigest()


def test_observation(
    vendor: str, family: int, model: int, stepping: int, suffix: str
) -> dict[str, Any]:
    if len(vendor.encode("ascii")) != 12:
        raise ValueError("test CPUID vendor must be exactly 12 ASCII bytes")
    value = {
        "schema": "tetra.release.bootstrap-host-observation.v1",
        "observation_id": "",
        "captured_at": "2026-07-30T12:00:00Z",
        "host_lease_id": f"fixture-lease-{suffix}",
        "architecture": "x86_64",
        "cpu": {
            "vendor_raw_hex": vendor.encode("ascii").hex(),
            "family": family,
            "model": model,
            "stepping": stepping,
            "long_mode": True,
            "sse2": True,
            "hypervisor_cpuid_bit": False,
        },
        "physical_ram_bytes": PHYSICAL_RAM_MIN,
        "tpm": {
            "version": "2.0",
            "measured_boot": True,
            "cas_nonce_quote": True,
            "fresh_quote": True,
            "ek_sha256": _digest(f"{suffix}:tpm-ek"),
            "nonce_quote_sha256": _digest(f"{suffix}:tpm-quote"),
        },
        "iommu": "enabled",
        "measured_boot": {
            "kernel_sha256": _digest(f"{suffix}:kernel"),
            "kernel_config_sha256": _digest(f"{suffix}:kernel-config"),
            "kernel_recipe_sha256": _digest(f"{suffix}:kernel-recipe"),
            "kernel_builder_root_sha256": _digest(f"{suffix}:kernel-builder"),
            "boot_pcrs_sha256": _digest(f"{suffix}:pcrs"),
            "initramfs_sha256": _digest(f"{suffix}:initramfs"),
            "harness_source_sha256": _digest(f"{suffix}:harness-source"),
            "harness_executable_sha256": _digest(f"{suffix}:harness-executable"),
            "harness_builder_root_sha256": _digest(f"{suffix}:harness-builder"),
            "harness_implementation_sha256": _digest(
                f"{suffix}:harness-implementation"
            ),
            "syscall_trace": True,
            "signer_chain_sha256": _digest(f"{suffix}:signer-chain"),
        },
        "isolation": {
            "network_absent": True,
            "swap_absent": True,
            "zram_absent": True,
            "zswap_enabled": False,
            "overcommit_memory": 2,
            "overcommit_ratio": 100,
            "overcommit_kbytes": 0,
            "memory_max": MEMORY_MAX,
            "memory_high": MEMORY_HIGH,
            "memory_swap_max": 0,
            "memory_oom_group": True,
            "pids_max": 64,
            "zero_memory_events": True,
        },
        "identities": {
            "machine_id": f"fixture-machine-{suffix}",
            "storage_id": f"fixture-storage-{suffix}",
            "backing_root_id": f"fixture-backing-{suffix}",
        },
        "fixture": True,
    }
    return bind(
        "tetra.release.bootstrap-host-observation.v1",
        value,
        "observation_id",
    )


def validate_host_observation(value: dict[str, Any]) -> None:
    expected = {
        "schema",
        "observation_id",
        "captured_at",
        "host_lease_id",
        "architecture",
        "cpu",
        "physical_ram_bytes",
        "tpm",
        "iommu",
        "measured_boot",
        "isolation",
        "identities",
        "fixture",
    }
    if set(value) != expected:
        raise ValueError("HOST_OBSERVATION_FIELDS_INVALID")
    if (
        value["schema"] != "tetra.release.bootstrap-host-observation.v1"
        or value["architecture"] != "x86_64"
        or value["physical_ram_bytes"] < PHYSICAL_RAM_MIN
        or value["iommu"] != "enabled"
    ):
        raise ValueError("HOST_OBSERVATION_PLATFORM_INVALID")
    cpu = value["cpu"]
    if set(cpu) != {
        "vendor_raw_hex",
        "family",
        "model",
        "stepping",
        "long_mode",
        "sse2",
        "hypervisor_cpuid_bit",
    }:
        raise ValueError("HOST_OBSERVATION_CPU_FIELDS_INVALID")
    if (
        not re.fullmatch("[0-9a-f]{24}", cpu["vendor_raw_hex"])
        or not isinstance(cpu["family"], int)
        or not 0 <= cpu["family"] <= 0xFFFFFFFF
        or not isinstance(cpu["model"], int)
        or not 0 <= cpu["model"] <= 0xFFFFFFFF
        or not isinstance(cpu["stepping"], int)
        or not 0 <= cpu["stepping"] <= 255
        or cpu["long_mode"] is not True
        or cpu["sse2"] is not True
        or cpu["hypervisor_cpuid_bit"] is not False
    ):
        raise ValueError("HOST_OBSERVATION_CPU_INVALID")
    tpm = value["tpm"]
    if (
        set(tpm)
        != {
            "version",
            "measured_boot",
            "cas_nonce_quote",
            "fresh_quote",
            "ek_sha256",
            "nonce_quote_sha256",
        }
        or tpm["version"] != "2.0"
        or not all(
            tpm[name] is True
            for name in ("measured_boot", "cas_nonce_quote", "fresh_quote")
        )
    ):
        raise ValueError("HOST_OBSERVATION_TPM_INVALID")
    digests = [tpm["ek_sha256"], tpm["nonce_quote_sha256"]]
    boot = value["measured_boot"]
    expected_boot = {
        "kernel_sha256",
        "kernel_config_sha256",
        "kernel_recipe_sha256",
        "kernel_builder_root_sha256",
        "boot_pcrs_sha256",
        "initramfs_sha256",
        "harness_source_sha256",
        "harness_executable_sha256",
        "harness_builder_root_sha256",
        "harness_implementation_sha256",
        "syscall_trace",
        "signer_chain_sha256",
    }
    if set(boot) != expected_boot or boot["syscall_trace"] is not True:
        raise ValueError("HOST_OBSERVATION_MEASURED_BOOT_INVALID")
    digests.extend(
        value
        for name, value in boot.items()
        if name != "syscall_trace"
    )
    if not all(
        isinstance(item, str) and re.fullmatch("[0-9a-f]{64}", item)
        for item in digests
    ):
        raise ValueError("HOST_OBSERVATION_DIGEST_INVALID")
    if value["isolation"] != {
        "network_absent": True,
        "swap_absent": True,
        "zram_absent": True,
        "zswap_enabled": False,
        "overcommit_memory": 2,
        "overcommit_ratio": 100,
        "overcommit_kbytes": 0,
        "memory_max": MEMORY_MAX,
        "memory_high": MEMORY_HIGH,
        "memory_swap_max": 0,
        "memory_oom_group": True,
        "pids_max": 64,
        "zero_memory_events": True,
    }:
        raise ValueError("HOST_OBSERVATION_ISOLATION_INVALID")
    identities = value["identities"]
    if (
        set(identities) != {"machine_id", "storage_id", "backing_root_id"}
        or not all(isinstance(item, str) and item for item in identities.values())
        or not isinstance(value["host_lease_id"], str)
        or not value["host_lease_id"]
        or not isinstance(value["fixture"], bool)
    ):
        raise ValueError("HOST_OBSERVATION_IDENTITY_INVALID")
    if value["observation_id"] != identity(
        "tetra.release.bootstrap-host-observation.v1",
        value,
        "observation_id",
    ):
        raise ValueError("HOST_OBSERVATION_SELF_DIGEST_INVALID")


def render(root: Path) -> dict[Path, bytes]:
    schemas = (
        host_observation_schema(),
        host_profile_schema(),
        backend_registry_schema(),
        pair_selection_schema(),
        feasibility_schema(),
    )
    outputs = {
        SCHEMA_ROOT / name: canonical(value) + b"\n"
        for name, value in zip(NAMES, schemas, strict=True)
    }
    outputs[
        RELEASE_ROOT / "bootstrap-vmm-backend-registry.v1.json"
    ] = canonical(backend_registry()) + b"\n"
    outputs[
        RELEASE_ROOT / "dynamic-heterogeneous-bootstrap-host-profile.v2.json"
    ] = canonical(host_profile(root)) + b"\n"
    return outputs


def write_outputs(root: Path, outputs: dict[Path, bytes], check: bool) -> None:
    stale = []
    for relative, raw in outputs.items():
        target = root / relative
        if check:
            if not target.exists() or target.read_bytes() != raw:
                stale.append(relative.as_posix())
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        temporary = target.with_name(target.name + ".tmp")
        temporary.write_bytes(raw)
        os.replace(temporary, target)
    if stale:
        raise SystemExit(
            "stale Native V17 dynamic host outputs: " + ", ".join(stale)
        )


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    parser.add_argument("--root", type=Path, default=ROOT)
    args = parser.parse_args()
    outputs = render(args.root)
    write_outputs(args.root, outputs, args.check)
    for path, raw in outputs.items():
        print(path, len(raw))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
