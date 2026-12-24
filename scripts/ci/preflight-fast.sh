#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

require_clean=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --require-clean)
      require_clean=1
      ;;
    -h | --help)
      cat <<'USAGE'
Usage: bash scripts/ci/preflight-fast.sh [--require-clean]

Fast checks to run before a complete test run:
- line length of the sources and fixed versions in the workflows (tools/source_rules)
- ./tetra fmt --check on changed .t4/.tetra files under lib/ and examples/
- optional clean working-tree check (--require-clean)
USAGE
      exit 0
      ;;
    *)
      echo "preflight-fast.sh: unknown option $1" >&2
      exit 2
      ;;
  esac
  shift
done

if [[ ! -x tetra ]]; then
  echo "preflight-fast: ./tetra is missing; run scripts/dev/bootstrap.sh" >&2
  exit 1
fi

# 1. Source rules
tmp_parent=/dev/shm
if [[ ! -d $tmp_parent || ! -w $tmp_parent ]]; then
  tmp_parent="$repo_root/.cache"
  mkdir -p -- "$tmp_parent"
fi
tmp_dir="$(mktemp -d "$tmp_parent/tetra-ci-preflight-XXXXXXXX")"
trap 'rm -rf -- "$tmp_dir"' EXIT
./tetra build --no-incremental -I tetra-compiler -I . -o "$tmp_dir/source_rules" \
  tools/source_rules/main.t4 > /dev/null
"$tmp_dir/source_rules" tools/source_rules/rules.entries

# 2. Tetra source formatting for changed lib/examples files
mapfile -d '' changed_tetra < <(
  git status --porcelain -z -- lib examples |
    awk -v RS='\0' '{
      p = substr($0, 4)
      if (p ~ /\.(t4|tetra)$/) printf "%s\0", p
    }'
)
existing_tetra=()
for f in "${changed_tetra[@]}"; do
  [[ -f "$f" ]] && existing_tetra+=("$f")
done
if (( ${#existing_tetra[@]} > 0 )); then
  ./tetra fmt --check "${existing_tetra[@]}"
fi

# 3. Clean worktree reminder / enforcement
dirty="$(git status --porcelain)"
if [[ -n "$dirty" ]]; then
  if [[ "$require_clean" == 1 ]]; then
    echo "preflight-fast: working tree is not clean (commit before final gate)" >&2
    exit 1
  fi
  echo "preflight-fast: note: working tree has uncommitted changes (commit before final gate)"
fi

echo "preflight-fast: OK"
