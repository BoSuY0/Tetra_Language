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
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../../.." && pwd)
(
    cd -- "$app"
    "$compiler" eco pack --project Capsule.t4 -o "$work/studio.tdx"
    "$compiler" build --target linux-x64 --allocator=arena -o "$work/studio" .
)
(
    cd -- "$surface"
    "$compiler" build -o "$work/probe" .
    "$work/probe"
)
# Surface now links its host in-process. Keep the last standalone presenter as
# a test-only consumer of the installed compiler's frame stream.
fixture=9c526c93e22ff9cf8dc5ad2815c2443c5e03e5fc
git -C "$repo" archive "$fixture" packages/tetra-surface/native | tar -xf - -C "$work"
native="$work/packages/tetra-surface/native"
printf 'int main(void) { return tetra_canvas_serve(); }\n' |
    cc -O2 -x c -include "$native/canvas_present.c" - -lvulkan -lxcb -o "$work/presenter"
"$work/studio" --once >"$work/frame.bin"
"$compiler" run -I "$repo" "$repo/testdata/selfhost/studio_frame.t4" <"$work/frame.bin"
python3 "$surface/tests/check_canvas.py" "$work/presenter" --bounds "$work/frame.bin" \
    | tee "$work/headless.log"
status=0
(
    cd -- "$app"
    "$compiler" run --target linux-x64 --surface-host wayland main.t4
) >"$work/retired-sidecar.log" 2>&1 || status=$?
[[ $status == 2 ]]
grep -F 'Surface 1 sidecars were removed; use the Surface 2 host ABI' "$work/retired-sidecar.log"
TETRA_SURFACE_HEADLESS=0 xvfb-run -a "$work/presenter" <"$work/frame.bin" >"$work/vulkan.log"
grep -Fx 'Tetra Surface Vulkan presentation OK' "$work/vulkan.log"
