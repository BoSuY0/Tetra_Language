#!/usr/bin/env bash
set -euo pipefail
# Explicit reference/recovery operation only. Never update the production launchers.

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
cd "$repo_root"
if [[ $# != 1 || -z $1 || $1 == */ ]]; then
  echo "Usage: bash scripts/dev/bootstrap.sh --go-seed -o NEW_FILE" >&2
  exit 2
fi

build_reference() {
  local output=$1 parent
  parent="$(cd "$(dirname -- "$output")" && pwd -P)"
  output="$parent/$(basename -- "$output")"
  if [[ -e $output || -L $output ||
        $output == "$repo_root/tetra" || $output == "$repo_root/t" ]]; then
    echo "bootstrap: choose a new reference path outside the two launchers" >&2
    exit 2
  fi

  # Keep the standalone runtime trust manifest's original build settings.
  export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
  umask 077
  mkdir -p -- .cache
  work="$(mktemp -d "$repo_root/.cache/reference-bootstrap-XXXXXXXX")"
  temporary=
  cleanup_reference() {
    if [[ -n $temporary ]]; then
      rm -f -- "$temporary"
    fi
    if [[ $work == "$repo_root"/.cache/reference-bootstrap-???????? && ! -L $work ]]; then
      rm -rf -- "$work"
    fi
  }
  trap cleanup_reference EXIT
  mkdir "$work"/{go,gotmp}
  export GOCACHE="$work/go" GOTMPDIR="$work/gotmp"
  temporary="$(mktemp -- "$parent/.tetra-reference-XXXXXXXX")"
  go build -buildvcs=false -o "$temporary" ./cli/cmd/tetra
  chmod 700 "$temporary"
  ln -T -- "$temporary" "$output"
  echo "Built Go reference: $output"
}

build_reference "$1"
