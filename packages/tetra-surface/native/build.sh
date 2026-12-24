#!/usr/bin/env bash
# Rebuild a native object of the Surface package from its recipe:
#   build.sh host|vulkan|fonts|text|web [--check]
# --check compares the result with the checked-in file and changes nothing.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
native=packages/tetra-surface/native
recipe="$native/recipes/${1:?usage: build.sh host|vulkan|fonts|text|web [--check]}.recipe"
shift
[[ -f "$recipe" ]] || { echo "unknown recipe: $recipe" >&2; exit 2; }
work=$(mktemp -d "${TMPDIR:-/dev/shm}/tetra-native-XXXXXXXX")
trap 'rm -rf "$work"' EXIT
./tetra build -I tetra-compiler -I . -I "$native/build" -o "$work/build" "$native/build/main.t4"
mkdir "$work/out"
"$work/build" "$recipe" "$@" "work=$work/out" \
    "cache=${TETRA_SURFACE2_SOURCES:-${XDG_CACHE_HOME:-$HOME/.cache}/tetra-surface2-sources}" \
    "sysroot=${TETRA_SURFACE2_WASI_SYSROOT:-/usr/share/wasi-sysroot}"
