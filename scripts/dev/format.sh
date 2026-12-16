#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

usage() {
  cat << 'USAGE'
Usage: bash scripts/dev/format.sh [--check] PATH...
       bash scripts/dev/format.sh --go-reference

Format the selected Tetra files or directories. Use --check to report changes without writing.
Only --go-reference formats tracked and untracked Go files in the repository with gofmt -w.
USAGE
}

mode=--write
case "${1:-}" in
  -h | --help) usage; exit 0 ;;
  --go-reference) mode=reference; shift ;;
  --check) mode=--check; shift ;;
esac

if [[ $mode != reference ]]; then
  if (( $# == 0 )); then
    usage >&2
    exit 2
  fi
  exec "$repo_root/tetra" fmt "$mode" "$@"
fi

if (( $# != 0 )); then
  usage >&2
  exit 2
fi
cd "$repo_root"
if git rev-parse --is-inside-work-tree > /dev/null 2>&1; then
  git ls-files -z --cached --others --exclude-standard '*.go' | xargs -0 gofmt -w
else
  find . -name '*.go' -not -path './.gocache/*' -not -path './.cache/*' -print0 | xargs -0 gofmt -w
fi

echo "OK"
