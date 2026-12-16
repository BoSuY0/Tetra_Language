#!/usr/bin/env bash
set -euo pipefail

# Source from a Linux release smoke script after setting repo_root.
# Build from this checkout. Neither the installed compiler nor an old
# report directory proves that these sources can generate the evidence.
if [[ -n "${TETRA_CMD:-}" ]]; then
  if [[ -x $TETRA_CMD && -f $TETRA_CMD ]]; then
    tetra_cmd=("$TETRA_CMD")
  else
    read -r -a tetra_cmd <<<"$TETRA_CMD"
  fi
else
  mkdir -p -- "$repo_root/.cache"
  native_work=$(mktemp -d "$repo_root/.cache/linux-evidence-XXXXXXXX")
  cleanup_native() {
    rm -f -- "$native_work/tetra"
    rmdir -- "$native_work"
  }
  trap cleanup_native EXIT
  bash "$repo_root/scripts/dev/bootstrap.sh" --self-host -o "$native_work/tetra"
  tetra_cmd=("$native_work/tetra")
fi
