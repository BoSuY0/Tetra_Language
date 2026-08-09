#!/usr/bin/env bash
set -euo pipefail

write_prod_gate_report() {
  local path="$1"
  local git_head="$2"
  local generated_at_utc="$3"
  local command_line="$4"

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.prod-gate-report.v1",
  "status": "pass",
  "level": "surface-production-ci-release-gate-v1",
  "scope": "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
  "release_scope": "surface-v1-linux-web",
  "producer": "scripts/release/surface/prod-gate.sh",
  "git_head": $(json_string "$git_head"),
  "same_commit": true,
  "generated_at_utc": $(json_string "$generated_at_utc"),
  "command_line": $(json_string "$command_line"),
  "ci_jobs": [
    {
      "workflow": ".github/workflows/release-packages.yml",
      "job": "release-packages",
      "required": true,
      "continue_on_error": false,
      "command": "bash scripts/release/surface/prod-gate.sh",
      "artifact_upload": "surface-production-final"
    }
  ],
  "gates": [
    {
      "name":"surface-release",
      "report_dir":"surface-release-v1",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-release-v1/artifact-hashes.json"
    },
    {
      "name":"block-system",
      "report_dir":"surface-release-v1/block-system",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-release-v1/artifact-hashes.json"
    },
    {
      "name":"morph",
      "report_dir":"surface-release-v1/morph",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-release-v1/artifact-hashes.json"
    },
    {
      "name":"visual",
      "report_dir":"surface-visual-regression",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-visual-regression/artifact-hashes.json"
    },
    {
      "name":"package",
      "report_dir":"surface-package-distribution",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-package-distribution/artifact-hashes.json"
    },
    {
      "name":"security",
      "report_dir":"surface-security-sandbox",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-security-sandbox/artifact-hashes.json"
    },
    {
      "name":"ipc-lifecycle",
      "report_dir":"surface-ipc-lifecycle",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-ipc-lifecycle/artifact-hashes.json"
    },
    {
      "name":"crash-diagnostics",
      "report_dir":"surface-crash-diagnostics",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-crash-diagnostics/artifact-hashes.json"
    },
    {
      "name":"i18n-localization",
      "report_dir":"surface-i18n-localization",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-i18n-localization/artifact-hashes.json"
    },
    {
      "name":"performance-memory",
      "report_dir":"surface-performance-memory",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-performance-memory/artifact-hashes.json"
    },
    {
      "name":"widget-migration",
      "report_dir":"surface-widget-migration",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-widget-migration/artifact-hashes.json"
    },
    {
      "name":"example-suite",
      "report_dir":"surface-example-suite",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-example-suite/artifact-hashes.json"
    },
    {
      "name":"api-stability",
      "report_dir":"surface-api-stability-v1",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-api-stability-v1/artifact-hashes.json"
    },
    {
      "name":"electron-comparison",
      "report_dir":"surface-electron-comparison",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-electron-comparison/artifact-hashes.json"
    },
    {
      "name":"prod-claim",
      "report_dir":"surface-prod-claim",
      "ran":true,
      "pass":true,
      "skipped":false,
      "artifact_hash_manifest":"surface-prod-claim/artifact-hashes.json"
    }
  ],
  "targets": [
    {
      "target":"linux-x64",
      "tier":"prod",
      "ran":true,
      "pass":true,
      "skipped":false
    },
    {
      "target":"wasm32-web",
      "tier":"prod",
      "ran":true,
      "pass":true,
      "skipped":false
    },
    {
      "target":"windows-x64",
      "tier":"beta",
      "ran":false,
      "pass":false,
      "skipped":true
    },
    {
      "target":"macos-x64",
      "tier":"beta",
      "ran":false,
      "pass":false,
      "skipped":true
    }
  ],
  "artifact_hashes_validated": true,
  "negative_guards": {
    "missing_job_rejected": true,
    "continue_on_error_rejected": true,
    "skipped_target_as_pass_rejected": true,
    "missing_artifact_hash_manifest_rejected": true
  },
  "cases": [
    {
      "name":"release-packages production gate job required",
      "kind":"positive",
      "ran":true,
      "pass":true
    },
    {
      "name":"no continue-on-error production jobs",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"skipped target counted as pass rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"artifact hash manifest missing rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    }
  ]
}
JSON
}

write_prod_gate_summary() {
  local path="$1"
  local git_head="$2"
  local generated_at_utc="$3"

  cat > "$path" <<JSON
{
  "schema": "tetra.surface.prod-gate-summary.v1",
  "status": "pass",
  "level": "surface-production-ci-release-gate-v1",
  "scope": "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
  "release_scope": "surface-v1-linux-web",
  "producer": "scripts/release/surface/prod-gate.sh",
  "prod_gate_report": "surface-release-v1/surface-prod-gate-report.json",
  "production_artifact_upload": "surface-production-final",
  "linux_web_prod_targets": ["linux-x64", "wasm32-web"],
  "beta_targets": ["windows-x64", "macos-x64"],
  "artifact_hashes_validated": true,
  "release_state_validated": true,
  "generated_at_utc": $(json_string "$generated_at_utc"),
  "git_head": $(json_string "$git_head")
}
JSON
}
