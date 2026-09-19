#!/usr/bin/env bash
set -euo pipefail

script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
compiler_dir="$(CDPATH= cd -- "${script_dir}/../.." && pwd)"
repo_root="$(CDPATH= cd -- "${compiler_dir}/.." && pwd)"
go_cache="${repo_root}/.cache/amd-host-validation-go-build"
go_tmp="${repo_root}/.cache/amd-host-validation-go-tmp"

mkdir -p "${go_cache}" "${go_tmp}"

if [[ "${1:-}" == "--test" ]]; then
  shift
  cd "${compiler_dir}"
  exec env GOCACHE="${go_cache}" GOTMPDIR="${go_tmp}" \
    go test ./cmd/amd-host-validation-bundle -count=1 "$@"
fi

cd "${compiler_dir}"
exec env GOCACHE="${go_cache}" GOTMPDIR="${go_tmp}" \
  go run ./cmd/amd-host-validation-bundle "$@"

