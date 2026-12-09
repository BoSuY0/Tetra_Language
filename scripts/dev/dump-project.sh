#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

release_artifact="tetra.release.v0_3_0.project-dump.v1"

if [[ "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  cat << 'USAGE'
Usage: bash scripts/dev/dump-project.sh [dump-project flags...]

Wrapper around:
  go run ./tools/cmd/repo dump-project

Whole-project cleaned chunked dump:
  bash scripts/dev/dump-project.sh --all --no-summary --clean-output-dir \
    --split-max-bytes 5242880 --out dumps/project_dump.md
USAGE
  exit 0
fi

go run ./tools/cmd/repo dump-project "$@"
echo "Artifact: $release_artifact"
