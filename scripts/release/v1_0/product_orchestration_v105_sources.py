#!/usr/bin/env python3
"""Exact source delta bound by the V105 authority successor."""

PREDECESSOR_SOURCE_COMMIT = "da2d97ab65bdcdfebb02961a8778d2ddf4561de7"

SOURCE_PATHS = (
    "cli/cmd/tetra/tetra_lsp_smoke.go",
    "cli/cmd/tetra/tetra_suite_test.go",
    "compiler/internal/memoryfacts/fromplir/from_plir_unsafe.go",
    "compiler/internal/memoryfacts_test/from_plir_boundaries_test.go",
    "compiler/internal/plir/plir.go",
    "compiler/internal/plir/plir_memory.go",
    "compiler/internal/plir/plir_test/plir_raw_test.go",
    "docs/architecture/memory_production_evidence_successor_v1.md",
    "docs/contracts/release/v1-authority-manifest.v104.json",
    "docs/contracts/release/v1-line-length-exact-fixtures.v1.json",
    "scripts/release/post_v0_4/memory-100-prod-stable-gate/raw_allocation.sh",
    "scripts/release/post_v0_4/memory-island-proof-gate.sh",
    "scripts/release/post_v0_4/memory-islands-surface-production-gate.sh",
    "scripts/release/post_v0_4/memory-production-linux-x64-smoke.sh",
    "scripts/release/post_v0_4/memory-production-linux-x64-smoke/helpers.sh",
    "scripts/release/v1_0/product_orchestration_v105.py",
    "scripts/release/v1_0/product_orchestration_v105_sources.py",
    "scripts/release/v1_0/validate-v1-roadmap-v105.py",
    "tools/cmd/memory-production-smoke/main.go",
    "tools/cmd/memory-production-smoke/main_test.go",
    "tools/cmd/memory-production-smoke/report.go",
    "tools/cmd/memory-production-smoke/sources.go",
    "tools/cmd/memory-production-smoke/validation.go",
    "tools/cmd/smoke-report-to-checklist/main.go",
    "tools/cmd/validate-memory-100-prod-stable/integrated_validation.go",
    "tools/cmd/validate-memory-islands-surface-production/main.go",
    "tools/cmd/validate/line-length/exact_fixture_authority.go",
    "tools/internal/islandsdebugcontract/overflow.go",
    "tools/internal/islandsdebugcontract/overflow_test.go",
    "tools/internal/memory100validate/integrated_validation.go",
    "tools/scriptstest/release_v10/authority_block_registry_test.go",
    "tools/scriptstest/release_v10/product_orchestration_v105_memory_production_evidence_successor_test.py",
)
