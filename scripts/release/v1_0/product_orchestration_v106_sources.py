#!/usr/bin/env python3
"""Exact source delta bound by the V106 authority successor."""

PREDECESSOR_SOURCE_COMMIT = "80cb12f67fbac0a91086cf95b23bfd6cb47e2258"

SOURCE_PATHS = (
    "docs/architecture/validation_only_evidence_receipt_successor_v1.md",
    "docs/contracts/release/v1-authority-manifest.v105.json",
    "scripts/release/v1_0/product_orchestration_v106.py",
    "scripts/release/v1_0/product_orchestration_v106_sources.py",
    "scripts/release/v1_0/validate-v1-roadmap-v106.py",
    "tools/cmd/capture-task-evidence/main.go",
    "tools/cmd/capture-task-evidence/main_test.go",
    "tools/cmd/validate-task-domain/main.go",
    "tools/cmd/validate-task-domain/main_test.go",
    "tools/cmd/verify-evidence-seal/main.go",
    "tools/cmd/verify-evidence-seal/main_test.go",
    "tools/internal/validationreceipt/receipt.go",
    "tools/internal/validationreceipt/receipt_test.go",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v106_validation_only_evidence_"
        "receipt_successor_test.py"
    ),
)
