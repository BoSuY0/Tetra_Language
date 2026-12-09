#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_3_0/gate/checks.sh

check_release_version() {
  local version
  version="$(./tetra version 2> /dev/null || true)"
  if [[ "$version" != "$release_version" ]]; then
    echo "expected ./tetra version to be $release_version, got '${version:-<missing>}'" >&2
    return 1
  fi
}
check_short_alias_version() {
  local version
  local short_version
  version="$(./tetra version 2> /dev/null || true)"
  short_version="$(./t version 2> /dev/null || true)"
  if [[ "$short_version" != "$version" ]]; then
    echo "expected ./t version to match ./tetra version ($version)," \
      "got '${short_version:-<missing>}'" >&2
    return 1
  fi
}
check_go_test_packages() {
  env \
    -u TETRA_SECURITY_REVIEW_SIGNOFF \
    -u TETRA_RELEASE_GATE_CI_ALLOW_MISSING_SECURITY_SIGNOFF \
    -u TETRA_MACOS_RUNTIME_SMOKE_REPORT \
    -u TETRA_WINDOWS_RUNTIME_SMOKE_REPORT \
    -u TETRA_RESIDUAL_RISKS_JSON \
    TETRA_MEMORY_SOAK_TIER=full \
    go test ./compiler/... ./cli/... ./tools/... -count=1
}
check_release_state() {
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=json \
    --report-dir "$report_dir" > "$artifacts_dir/release-state.json"
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=text \
    --report-dir "$report_dir" > "$artifacts_dir/release-state.txt"
}
check_artifact_hash_manifest() {
  go run ./tools/cmd/repo validate-artifact-hashes \
    --write \
    --root "$report_dir" \
    --out "$report_dir/artifact-hashes.json"
  canonicalize_artifact_hash_manifest "$report_dir/artifact-hashes.json"
  go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"
}
resolve_python() {
  if command -v python3 > /dev/null 2>&1; then
    command -v python3
    return 0
  fi
  if command -v python > /dev/null 2>&1; then
    command -v python
    return 0
  fi
  echo "release_v0_3_0_gate: artifact hash canonicalization requires python3 or python" >&2
  return 1
}
canonicalize_artifact_hash_manifest() {
  local manifest_path="$1"
  if [[ ! -f "$manifest_path" ]]; then
    return 0
  fi

  local python_bin
  if ! python_bin="$(resolve_python)"; then
    return 1
  fi

  "$python_bin" - "$manifest_path" << 'PY'
import json
import os
import sys

manifest_path = sys.argv[1]
with open(manifest_path, "r", encoding="utf-8") as fh:
    manifest = json.load(fh)

artifacts = manifest.get("artifacts", [])
manifest["artifacts"] = [
    artifact for artifact in artifacts
    if artifact.get("path") not in {
        "artifacts/security-review.md",
        "artifacts/security-review.md.sha256",
    }
]

tmp_path = manifest_path + ".tmp"
with open(tmp_path, "w", encoding="utf-8") as fh:
    json.dump(manifest, fh, indent=2)
    fh.write("\n")
os.replace(tmp_path, manifest_path)
PY
}
check_short_fuzz_summary() {
  go run ./tools/cmd/repo validate-fuzz-summary --report-dir "$artifacts_dir/fuzz-short"
}
check_unstable_seed_triage() {
  local seed_log="$artifacts_dir/fuzz-short/unstable-seeds.md"
  if [[ ! -f "$seed_log" ]]; then
    echo "release_v0_3_0_gate: unstable-seeds.md triage blocked: missing $seed_log" >&2
    return 1
  fi

  awk '
    function trim(s) {
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", s)
      return s
    }
    BEGIN {
      header_seen = 0
      separator_seen = 0
      data_row = 0
      failed = 0
    }
    $0 == "| package | fuzz target | seed/crasher path | status | owner | next command |" {
      header_seen = 1
      next
    }
    header_seen && $0 == "| --- | --- | --- | --- | --- | --- |" {
      separator_seen = 1
      next
    }
    separator_seen && /^[[:space:]]*$/ {
      next
    }
    separator_seen && /^\|/ {
      data_row++
      n = split($0, cells, /\|/)
      if (n != 8) {
        printf "release_v0_3_0_gate: unstable-seeds.md triage " \
          "data row %d malformed table row\n", data_row > "/dev/stderr"
        failed = 1
        next
      }
      package_name = trim(cells[2])
      fuzz_target = trim(cells[3])
      seed_path = trim(cells[4])
      status = trim(cells[5])
      owner = trim(cells[6])
      next_command = trim(cells[7])
      seed_label = seed_path
      if (seed_label == "") {
        seed_label = package_name "/" fuzz_target
      }
      if (status == "") {
        printf "release_v0_3_0_gate: unstable-seeds.md triage " \
          "data row %d missing status for seed %s\n", data_row, seed_label \
          > "/dev/stderr"
        failed = 1
      }
      if (owner == "") {
        printf "release_v0_3_0_gate: unstable-seeds.md triage " \
          "data row %d missing owner for seed %s\n", data_row, seed_label \
          > "/dev/stderr"
        failed = 1
      }
      if (next_command == "") {
        printf "release_v0_3_0_gate: unstable-seeds.md triage " \
          "data row %d missing next command for seed %s\n", data_row, seed_label \
          > "/dev/stderr"
        failed = 1
      }
      next
    }
    END {
      if (!header_seen) {
        print "release_v0_3_0_gate: unstable-seeds.md triage blocked: " \
          "missing triage table header" > "/dev/stderr"
        failed = 1
      }
      if (!separator_seen) {
        print "release_v0_3_0_gate: unstable-seeds.md triage blocked: " \
          "missing triage table separator" > "/dev/stderr"
        failed = 1
      }
      exit failed
    }
  ' "$seed_log"
}
