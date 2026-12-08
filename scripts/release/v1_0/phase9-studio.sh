#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 4 ]]; then
    echo 'Usage: bash phase9-studio.sh COMPILER APP_DIR SURFACE_DIR FRESH_REPORT_DIR' >&2
    exit 2
fi
compiler=$(realpath -- "$1")
app=$(realpath -- "$2")
surface=$(realpath -- "$3")
mkdir -- "$4"
work=$(realpath -- "$4")
(
    cd -- "$app"
    "$compiler" eco pack --project Capsule.t4 -o "$work/studio.tdx"
    "$compiler" build --target linux-x64 --allocator=arena -o "$work/studio"
)
(
    cd -- "$surface"
    "$compiler" build -o "$work/presenter"
)
"$work/studio" --once >"$work/frame.bin"
TETRA_SURFACE_HEADLESS=1 "$work/presenter" <"$work/frame.bin" >"$work/headless.log"
grep -Fx 'Tetra Surface headless commands OK' "$work/headless.log"
TETRA_SURFACE_HEADLESS=0 xvfb-run -a "$work/presenter" <"$work/frame.bin" >"$work/vulkan.log"
grep -Fx 'Tetra Surface Vulkan presentation OK' "$work/vulkan.log"
