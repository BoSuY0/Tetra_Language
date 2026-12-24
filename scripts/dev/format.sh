#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

usage() {
  cat << 'USAGE'
Usage: bash scripts/dev/format.sh [--check] PATH...

Format the selected Tetra files or directories. Use --check to report changes without writing.
USAGE
}

mode=--write
case "${1:-}" in
  -h | --help) usage; exit 0 ;;
  --check) mode=--check; shift ;;
esac

if (( $# == 0 )); then
  usage >&2
  exit 2
fi
exec "$repo_root/tetra" fmt "$mode" "$@"
