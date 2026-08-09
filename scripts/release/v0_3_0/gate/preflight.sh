#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_3_0/gate/preflight.sh

check_report_dir_fresh() {
  if [[ (-e "$report_dir" || -L "$report_dir") && ! -d "$report_dir" ]]; then
    echo "release_v0_3_0_gate: refusing to use non-directory report path: $report_dir" >&2
    echo "release_v0_3_0_gate: choose a fresh --report-dir directory" >&2
    exit 2
  fi
  if [[ ! -d "$report_dir" ]]; then
    return 0
  fi
  local first_entry
  local find_report_dir="$report_dir"
  if [[ "$find_report_dir" == -* ]]; then
    find_report_dir="./$find_report_dir"
  fi
  first_entry="$(find -H "$find_report_dir" -mindepth 1 -print -quit)"
  if [[ -n "$first_entry" ]]; then
    echo "release_v0_3_0_gate: refusing to reuse non-empty report directory: $report_dir" >&2
    echo "release_v0_3_0_gate: choose a fresh --report-dir so stale reports cannot be reused" >&2
    exit 2
  fi
}

check_tag_ready_clean_worktree() {
  local status
  if ! status="$(git status --porcelain --untracked-files=all 2>&1)"; then
    echo "release_v0_3_0_gate: tag-ready clean worktree check failed" >&2
    printf '%s\n' "$status" >&2
    return 1
  fi
  if [[ -n "$status" ]]; then
    echo "release_v0_3_0_gate: blocked: tag-ready clean worktree required (--require-clean)" >&2
    echo "release_v0_3_0_gate: git status --porcelain --untracked-files=all" \
      "reported dirty state:" >&2
    printf '%s\n' "$status" >&2
    return 1
  fi
}
