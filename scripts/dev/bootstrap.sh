#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

# Match the build settings accepted by the standalone runtime trust manifest.
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1

release_artifact="tetra.release.v1_0_0.bootstrap-binaries.v1"

usage() {
  cat << 'USAGE'
Usage: bash scripts/dev/bootstrap.sh [--compact]

Builds local CLI binaries:
- ./tetra
- ./t

--compact  Strip debug data and pack the Linux x64 CLI with UPX.
           Set TETRA_BOOTSTRAP_UPX to use a local UPX executable.
USAGE
}

compact=0
if [[ $# -eq 1 ]]; then
  case "$1" in
    --compact)
      compact=1
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "bootstrap: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
elif [[ $# -gt 1 ]]; then
  usage >&2
  exit 2
fi

exe=""
case "$(go env GOOS)" in
  windows) exe=".exe" ;;
esac

if (( compact )); then
  if [[ "$(go env GOOS) $(go env GOARCH)" != "linux amd64" ]]; then
    echo "bootstrap: --compact requires Linux x64" >&2
    exit 2
  fi
  if ! upx="$(command -v "${TETRA_BOOTSTRAP_UPX:-upx}")"; then
    echo "bootstrap: --compact requires UPX on PATH or in TETRA_BOOTSTRAP_UPX" >&2
    exit 2
  fi
  if ! command -v strip >/dev/null; then
    echo "bootstrap: --compact requires strip on PATH" >&2
    exit 2
  fi
  mkdir -p -- .cache
  work="$(mktemp -d "$repo_root/.cache/compact-bootstrap-XXXXXXXX")"
  cleanup_compact() {
    rm -f -- "$work/raw" "$work/packed"
    rmdir -- "$work"
  }
  trap cleanup_compact EXIT
  # Strip after linking to keep the compiler's verified Go build settings intact.
  go build -buildvcs=false -o "$work/raw" ./cli/cmd/tetra
  strip --strip-debug -- "$work/raw"
  "$upx" --best --lzma -q -o "$work/packed" "$work/raw"
  "$upx" -tq "$work/packed"
  if (( $(wc -c < "$work/packed") >= 25000000 )); then
    echo "bootstrap: compact CLI must be smaller than 25,000,000 bytes" >&2
    exit 1
  fi
  mv -f -- "$work/packed" ./tetra
else
  go build -buildvcs=false -o "./tetra${exe}" ./cli/cmd/tetra
fi
cp "./tetra${exe}" "./t${exe}"
echo "Built: ./tetra${exe} ./t${exe}"
echo "Artifact: $release_artifact"
