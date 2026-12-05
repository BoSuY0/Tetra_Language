#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

# shellcheck source=scripts/ci/test-all/reporting.sh
source "$script_dir/test-all/reporting.sh"
# shellcheck source=scripts/ci/test-all/core_checks.sh
source "$script_dir/test-all/core_checks.sh"
# shellcheck source=scripts/ci/test-all/blocker_gates.sh
source "$script_dir/test-all/blocker_gates.sh"
# shellcheck source=scripts/ci/test-all/smoke_docs_checks.sh
source "$script_dir/test-all/smoke_docs_checks.sh"
# shellcheck source=scripts/ci/test-all/tooling_checks.sh
source "$script_dir/test-all/tooling_checks.sh"

run_ci_tool() {
  local package="$1"
  shift
  local bin="$tool_dir/${package##*/}"
  if [[ ! -x "$bin" ]]; then
    go build -buildvcs=false -o "$bin" "$package" || return 1
  fi
  "$bin" "$@"
}
