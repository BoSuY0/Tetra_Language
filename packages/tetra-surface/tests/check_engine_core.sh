#!/usr/bin/env bash
set -euo pipefail
umask 077

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd -P)"
cd "$root"
case "${1:-all}" in
    all|demo|test|unicode|wasi-check) mode="${1:-all}" ;;
    *) printf 'Usage: %s [all|demo|test|unicode|wasi-check]\n' "$0" >&2; exit 2 ;;
esac
if [[ ! -x ./tetra ]]; then
    printf 'Bootstrap first with bash scripts/dev/bootstrap.sh.\n' >&2
    exit 2
fi

# The native Surface capsule carries platform dependencies. Stage the pure modules and
# the original demo/test sources in an independent module root with no capsule.
base="${TMPDIR:-$root/.cache}"
mkdir -p "$base"
stage="$(mktemp -d "$base/engine-check-XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT
mkdir -p "$stage/lib" "$stage/examples/apps" "$stage/tests" "$stage/tmp"
ln -s "$root/packages/tetra-surface/lib/engine" "$stage/lib/engine"
ln -s "$root/examples/apps/engine_core_demo.t4" "$stage/examples/apps/engine_core_demo.t4"
export TMPDIR="$stage/tmp"

if [[ "$mode" == all || "$mode" == test ]]; then
    for path in "$root"/packages/tetra-surface/tests/engine_*_test.t4; do
        ln -s "$path" "$stage/tests/$(basename "$path")"
    done
    ./tetra test --target linux-x64 --jobs 1 "$stage/tests"/*.t4
fi
if [[ "$mode" == all || "$mode" == demo ]]; then
    ./tetra build --target linux-x64 --allocator=global -o "$stage/demo" \
        "$stage/examples/apps/engine_core_demo.t4"
    "$stage/demo"
fi
if [[ "$mode" == all || "$mode" == unicode ]]; then
    ./tetra build -I tetra-compiler -I . -o "$stage/tables" tools/native_unicode/main.t4
    "$stage/tables" --emit corpus >"$stage/tests/engine_grapheme_corpus.t4"
    ./tetra build --target linux-x64 --allocator=global -o "$stage/unicode" \
        "$stage/tests/engine_grapheme_corpus.t4"
    "$stage/unicode"
fi
if [[ "$mode" == all || "$mode" == wasi-check ]]; then
    ./tetra build --target wasm32-wasi --interface-only "$stage/examples/apps/engine_core_demo.t4"
fi
