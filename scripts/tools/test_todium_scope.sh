#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repo_root="$(cd "$script_dir/../.." && pwd -P)"
binary="${TODIUM_SP_BIN:-${HOME}/.codex/bin/todium-sp}"

if [[ -L "$binary" || ! -f "$binary" || ! -x "$binary" ]]; then
  echo "FAIL Todium-SP runtime is not installed at $binary" >&2
  exit 1
fi

set +e
output="$("$binary" --root "$repo_root" scope read \
  --task-kind analysis --query "Todium Scope Engine integration" 2>&1)"
status=$?
set -e
if [[ $status -ne 0 && $status -ne 1 ]]; then
  printf '%s\n' "$output" >&2
  exit "$status"
fi

grep -Fqx 'schema: todium-result/v1' <<<"$output"
grep -Eq '^[[:space:]]*network: NONE$' <<<"$output"
echo "OK Todium Scope Engine contract"
