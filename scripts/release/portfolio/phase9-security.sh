#!/usr/bin/env bash
set -euo pipefail
umask 077

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../../.." && pwd)
cd -- "$repo"
if [[ $# != 1 ]]; then
    echo 'Usage: bash scripts/release/portfolio/phase9-security.sh FRESH_REPORT_DIRECTORY' >&2
    exit 2
fi
mkdir -- "$1"
report=$(realpath -- "$1")
mkdir -p -- "$repo/.cache"
work=$(mktemp -d "$repo/.cache/phase9-security.XXXXXXXX")
cleanup() { rm -rf -- "$work"; }
trap cleanup EXIT
export TMPDIR="$work"
compiler="$repo/tetra"
programs=$work
if [[ -n ${TETRA_PHASE9_COMPILER:-} ]]; then
    compiler=$(realpath -- "$TETRA_PHASE9_COMPILER")
    programs=$(realpath -- "${TETRA_PHASE9_WORK_DIR:?Missing installed fixture directory}")
    if [[ $compiler == "$repo/"* || $programs == "$repo" || $programs == "$repo/"* ||
          ! -x $compiler || ! -d $programs ]]; then
        echo 'The installed compiler and native fixtures must be outside the checkout.' >&2
        exit 2
    fi
    export TMPDIR="$programs"
fi

build() {
    local program=$1
    shift
    "$compiler" build "$@" -I tetra-compiler -I . -I testdata/selfhost \
        -o "$programs/$program" "testdata/selfhost/$program.t4"
}

# Mutual TLS, certificate identity, launcher credentials and the packet socket of a node.
build native_actor_net -l ssl -l crypto
"$compiler" build -l ssl -l crypto -I tetra-compiler -I . \
    -o "$programs/actor-net-program" tools/actor_net/main.t4
mkdir -m 700 -- "$programs/actor-net"
"$programs/native_actor_net" "$compiler" "$programs/actor-net" "$programs/actor-net-program" \
    >"$report/actor-net.log" 2>&1
grep -Fx 'PASS actor packets, broker identity, routing and reconnection' "$report/actor-net.log"

# The privacy book of the test core with one compiler as its own reference.
build check_book
build broker_object
mkdir -m 700 -- "$programs/privacy"
"$programs/check_book" "$compiler" "$programs/privacy" testdata/selfhost/checks/privacy.case \
    seed="$compiler" broker="$programs/broker_object" >"$report/privacy.log" 2>&1
echo 'Privacy book passed.'
