#!/usr/bin/env bash
set -euo pipefail
umask 077

root="$(cd "$(dirname "$0")/../../.." && pwd -P)"
cd "$root"
mode=all
if (($#)); then
    mode="$1"
fi
case "$mode" in
    all|demo|test|ffi) ;;
    *) printf 'Usage: %s [all|demo|test|ffi]\n' "$0" >&2; exit 2 ;;
esac
if [[ ! -x ./tetra ]]; then
    printf 'Bootstrap first with bash scripts/dev/bootstrap.sh.\n' >&2
    exit 2
fi

base="${TMPDIR:-$root/.cache}"
mkdir -p "$base"
stage="$(mktemp -d "$base/tetra-ui-check-XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT
project="$stage/app"
mkdir -p "$project/examples/apps" "$project/tests" "$stage/tmp" "$stage/compiler"
export TMPDIR="$stage/tmp"
export TETRA_VERIFY_IMAGE_ROOT="$root" TETRA_VERIFY_CACHE_ROOT="$stage/compiler"

# Build the external demo as a consumer of the real Eco capsule.
cat >"$project/Capsule.t4" <<'CAPSULE'
manifest "tetra.capsule.v1"
capsule TetraUIIntegration:
    id "tetra://examples/tetragram-core-demo"
    version "0.1.0"
    entry "examples/apps/tetragram_core_demo.t4"
    target "linux-x64"
    permission "io"
    permission "link"
    allow:
        ffi.allow("tetra://packages/tetra-surface")
        ffi.allow("tetra://packages/tetra-ui")
    dependency "tetra://packages/tetra-ui" "0.1.0" "PACKAGES/tetra-ui"
CAPSULE
# A dependency path starts at the capsule that names it.
sed -i "s|PACKAGES|$(realpath --relative-to="$project" "$root/packages")|" "$project/Capsule.t4"
# The external demo is the consumer's entry, outside both dependency roots.
# Stage its bytes inside the consumer. Keep the package test links below.
cp "$root/examples/apps/tetragram_core_demo.t4" "$project/examples/apps/"

check() {
    local name="$1" status
    shift
    if "$@" >"$stage/$name.log" 2>&1; then
        cat "$stage/$name.log"
    else
        status=$?
        cat "$stage/$name.log" >&2
        return "$status"
    fi
}

if [[ "$mode" == all || "$mode" == test ]]; then
    ln -s "$root/packages/tetra-ui/tests/unit.t4" "$project/tests/"
    check unit-build ./tetra build --target linux-x64 --allocator=global \
        -o "$stage/unit" "$project/tests/unit.t4"
    check unit "$stage/unit"
    ln -s "$root/packages/tetra-ui/tests/studio_controls.t4" "$project/tests/"
    check studio-build ./tetra build -O2 --target linux-x64 --allocator=global \
        -o "$stage/studio-controls" "$project/tests/studio_controls.t4"
    check studio-controls "$stage/studio-controls"
    ln -s "$root/packages/tetra-ui/tests/tdlib_routing.t4" "$project/tests/"
    check routing-build ./tetra build --target linux-x64 --allocator=global \
        -o "$stage/routing" "$project/tests/tdlib_routing.t4"
    check routing "$stage/routing"
fi

if [[ "$mode" == all || "$mode" == demo ]]; then
    check demo-build ./tetra build --target linux-x64 --allocator=global -o "$stage/demo" "$project"
    check demo "$stage/demo"
fi

if [[ "$mode" == all || "$mode" == ffi ]]; then
    mkdir "$project/ffi"
    ln -s "$root/packages/tetra-ui/tests/ffi/probe.t4" "$project/ffi/probe.t4"
    check fixture cc -shared -fPIC -Wall -Wextra -Werror -o "$stage/libtdjson.so" \
        packages/tetra-ui/tests/ffi/fake_tdjson.c
    check ffi-build ./tetra build --target linux-x64 --allocator=arena --linker cc \
        -L "$stage" -l tdjson -o "$stage/ffi" "$project/ffi/probe.t4"
    check ffi env LD_LIBRARY_PATH="$stage" "$stage/ffi"
fi
