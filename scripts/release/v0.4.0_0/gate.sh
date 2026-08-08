#!/usr/bin/env bash
set -euo pipefail

# Compatibility-Owner: release
# Compatibility-Reason: downstream automation still calls this stable alias
# Compatibility-Expires: 2026-12-31
# Canonical-Entrypoint: scripts/release/post_v0_4/wasm-ui-gui-production-gate.sh

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v0.4.0_0/gate.sh [--report-dir DIR]

Compatibility alias for the post-v0.4 WASM/UI/GUI production gate.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

exec bash "$repo_root/scripts/release/post_v0_4/wasm-ui-gui-production-gate.sh" "$@"
