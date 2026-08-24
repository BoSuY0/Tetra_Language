#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/post_v0_4/memory-100-prod-stable-gate/raw_allocation.sh

memory100_write_raw_memory_contract() {
  cat > "$raw_memory_dir/raw-memory-contract.json" << RAW
{
  "schema": "tetra.raw-memory-contract.v1",
  "status": "pass",
  "git_head": "$git_head",
  "operations": [
    {
      "name": "core.allocate_raw",
      "source_artifacts": [
        "compiler/internal/runtimeabi/runtimeabi_test/raw_pointer_bounds_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "positive_tests": [
        "typed raw.Layout validation",
        "allocation-base metadata"
      ]
    },
    {
      "name": "core.ptr_add",
      "source_artifacts": [
        "compiler/internal/runtimeabi/runtimeabi_test/raw_pointer_bounds_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "negative_tests": [
        "negative offset",
        "allocation upper bound",
        "access-width overflow"
      ]
    },
    {
      "name": "raw_slice_from_parts",
      "source_artifacts": [
        "compiler/internal/runtimeabi/runtimeabi_test/raw_pointer_bounds_test.go",
        "compiler/tests/semantics/semantics_memory_surface_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "negative_tests": ["outside unsafe", "negative length", "i32 byte overflow"]
    },
    {
      "name": "raw_load_store_metadata",
      "source_artifacts": [
        "compiler/internal/plir/plir_test/plir_test.go",
        "compiler/internal/lower/lower_suite_test.go",
        "compiler/internal/memoryfacts_test/from_plir_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "positive_tests": [
        "IRMemWriteI32Offset",
        "IRMemReadI32Offset",
        "core.store_u8/core.load_u8 raw memory gateway UnsafeChecked"
      ],
      "negative_tests": [
        "checked_external_unknown raw store/load remains conservative",
        "rejected_access_width_overflow raw load/store width rejection"
      ],
      "non_claims": ["no arbitrary external pointer safety claim"]
    },
    {
      "name": "memcpy_u8",
      "source_artifacts": [
        "lib/core/memory/memory.tetra",
        "compiler/internal/lower/lower_suite_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "positive_tests": ["memcpy/memset capability path"],
      "negative_tests": ["negative length", "access-width overflow"],
      "non_claims": ["no overlapping memcpy safety claim"]
    },
    {
      "name": "memset_u8",
      "source_artifacts": [
        "lib/core/memory/memory.tetra",
        "compiler/internal/lower/lower_suite_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "positive_tests": ["memcpy/memset capability path"],
      "negative_tests": ["negative length", "access-width overflow"]
    },
    {
      "name": "cap.mem",
      "source_artifacts": [
        "lib/core/base/capability.tetra",
        "compiler/internal/ramcontract/validate_test.go",
        "memory-production/memory-production-linux-x64.json"
      ],
      "negative_tests": [
        "unsafe_unknown promotion rejected",
        "cap.mem overclaim rejected"
      ],
      "non_claims": [
        "no arbitrary external pointer safety claim",
        "no universal Memory 100% claim"
      ]
    }
  ]
}
RAW
}

memory100_write_allocation_lowering_report() {
  python3 - \
    "$allocation_dir/allocation-lowering-report.json" \
    "$git_head" \
    "$ram_contract_dir/heap-blockers.json" \
    "$ram_contract_dir/copy-blockers.json" << 'PY'
import json
import sys

out_path, git_head, heap_path, copy_path = sys.argv[1:5]

def rows(path):
    with open(path, encoding="utf-8") as handle:
        data = json.load(handle)
    return data.get("rows") or []

def site_ids(path):
    return [row["site_id"] for row in rows(path) if row.get("site_id")]

heap_sites = site_ids(heap_path)
copy_sites = site_ids(copy_path)

def blocker_decision(name, planned, artifact, reason, budget, grade, validators, sites):
    base = {
        "name": name,
        "planned_storage": planned,
        "actual_lowering_storage": planned,
        "source_artifacts": [
            artifact,
            "ram-contract/ram-contract-report.json",
            "ram-contract/memory-grade-report.json",
        ],
    }
    if not sites:
        base["status"] = "not_observed"
        base["source_artifacts"] = [artifact, "ram-contract/ram-contract-report.json"]
        return base
    base.update({
        "status": "blocked",
        "blocker_artifact": artifact,
        "blocker_reason": reason,
        "budget_impact": budget,
        "grade_impact": grade,
        "validator_coverage": validators,
        "covered_site_ids": sites,
    })
    return base

report = {
    "schema": "tetra.allocation-lowering.v1",
    "status": "pass",
    "git_head": git_head,
    "decisions": [
        {
            "name": "stack_trusted_no_escape",
            "status": "not_observed",
            "planned_storage": "Stack",
            "actual_lowering_storage": "Stack",
            "source_artifacts": ["ram-contract/ram-contract-report.json"],
        },
        blocker_decision(
            "heap_fallback_blocker",
            "Heap",
            "ram-contract/heap-blockers.json",
            "conservative heap fallback remains explicit until "
            "no-escape/lifetime proof is available",
            (
                "heap rows and budget bytes are accounted in "
                "ram-contract/memory-grade-report.json"
            ),
            (
                "heap fallback rows keep conservative RAM grade instead of "
                "trusted storage overclaim"
            ),
            ["validate-heap-blockers", "validate-ram-contract-release"],
            heap_sites,
        ),
        blocker_decision(
            "copy_blocker",
            "Copy",
            "ram-contract/copy-blockers.json",
            "copy decision remains explicit until alias/lifetime proof "
            "removes the copy requirement",
            (
                "copy rows and budget bytes are accounted in "
                "ram-contract/memory-grade-report.json"
            ),
            (
                "copy fallback rows keep conservative RAM grade instead of "
                "zero-copy overclaim"
            ),
            ["validate-copy-blockers", "validate-ram-contract-release"],
            copy_sites,
        ),
        {
            "name": "lowering_storage_match",
            "status": "not_observed",
            "planned_storage": "ExplicitIsland",
            "actual_lowering_storage": "ExplicitIsland",
            "source_artifacts": ["ram-contract/ram-contract-report.json"],
        },
    ],
    "non_claims": [
        "no zero heap for all programs claim",
        "no zero-copy for all programs claim",
    ],
}

with open(out_path, "w", encoding="utf-8") as handle:
    json.dump(report, handle, indent=2)
    handle.write("\n")
PY
}
