#!/usr/bin/env python3
"""Exact source delta bound by the V104 authority successor."""

PREDECESSOR_SOURCE_COMMIT = "56a2332494d71c15dae2b1cfeb30f9e74cab0bb6"

SOURCE_PATHS = (
    "cli/cmd/tetra/tetra_suite_test.go",
    "compiler/internal/format/elf/elf.go",
    "compiler/internal/format/elf/elf_dynamic.go",
    "compiler/internal/format/elf/elf_test.go",
    "compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
    "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
    "compiler/internal/testkit/run_binary_linux.go",
    "compiler/internal/testkit/run_binary_linux_test.go",
    "docs/architecture/native_executable_publication_successor_v1.md",
    "docs/contracts/release/v1-authority-manifest.v103.json",
    "docs/contracts/release/v1-line-length-exact-fixtures.v1.json",
    "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
    "scripts/ci/test-all.sh",
    "scripts/ci/test-all/blocker_gates.sh",
    "scripts/release/v1_0/product_orchestration_v104.py",
    "scripts/release/v1_0/product_orchestration_v104_sources.py",
    "scripts/release/v1_0/validate-v1-roadmap-v104.py",
    "tools/cmd/validate/line-length/exact_fixture_authority.go",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v103_memory_callabi_successor_test.py"
    ),
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v104_native_executable_publication_successor_test.py"
    ),
    "tools/scriptstest/test_all/test_all_fixtures_test.go",
    "tools/scriptstest/test_all/test_all_hermetic_env_test.go",
    "tools/scriptstest/test_all/test_all_release_gates_test.go",
    "tools/scriptstest/test_all/test_all_test.go",
)
