#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/post_v0_4/memory-100-prod-stable-gate/helpers.sh

json_escape() {
  local value="$1"
  value="${value//\\/\\\\}"
  value="${value//\"/\\\"}"
  value="${value//$'\n'/\\n}"
  value="${value//$'\r'/\\r}"
  value="${value//$'\t'/\\t}"
  printf '%s' "$value"
}

memory100_helper_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$memory100_helper_dir/raw_allocation.sh"
source "$memory100_helper_dir/proof_runtime.sh"
source "$memory100_helper_dir/semantic_claims.sh"
source "$memory100_helper_dir/manifest.sh"
