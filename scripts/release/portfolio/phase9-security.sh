#!/usr/bin/env bash
set -euo pipefail
umask 077

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../../.." && pwd)
cd -- "$repo"
source scripts/release/fuzz-evidence.sh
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
export GOTOOLCHAIN=go1.26.5 GOTELEMETRY=off GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
export GOCACHE="${GOCACHE:-"$repo/.cache/ci-go-build"}" GOTMPDIR="$work/go"
export TMPDIR="$work"
mkdir -p -- "$GOCACHE" "$GOTMPDIR"
if [[ -n ${TETRA_PHASE9_COMPILER:-} ]]; then
    compiler=$(realpath -- "$TETRA_PHASE9_COMPILER")
    fixture_root=$(realpath -- "${TETRA_PHASE9_WORK_DIR:?Missing installed fixture directory}")
    if [[ $compiler == "$repo/"* || $fixture_root == "$repo" || $fixture_root == "$repo/"* ||
          ! -x $compiler || ! -d $fixture_root ]]; then
        echo 'The installed compiler and native fixtures must be outside the checkout.' >&2
        exit 2
    fi
    export TETRA_PHASE9_COMPILER="$compiler" TMPDIR="$fixture_root"
fi

require_passes() {
    local log=$1 name
    shift
    for name; do
        jq -se --arg test "$name" \
            'any(.[]; .Action == "pass" and .Test == $test)' "$log" >/dev/null
    done
}

check() {
    local id=$1 package=$2 name pattern= separator=
    shift 2
    for name; do
        pattern+="$separator$name"
        separator='|'
    done
    env -u TETRA_TEST_ACTOR_INHERITED_SOCKET_PROBE go test -p=2 -count=1 -json "$package" \
        -run "^($pattern)$" >"$report/$id.jsonl" 2>&1
    require_passes "$report/$id.jsonl" "$@"
    printf '%s passed: %s\n' "$id" "$*"
}

fuzz() {
    local label=$1 package=$2 target=$3 duration=${4:-5s}
    go test -p=2 "$package" -run '^$' -fuzz "^$target$" -fuzztime="$duration" -parallel=2 \
        >"$report/fuzz-$label.log" 2>&1
    require_fuzz_mutations "$target" "$report/fuzz-$label.log"
    printf 'Fuzz %s passed: %s\n' "$label" "$target"
}

check SEC-001 ./cli/internal/actornet \
    TestBrokerRequiresMutualTLS TestBrokerBindsRegistrationToCertificate
check SEC-002 ./tools/internal/surfacehost TestProtocolRejectsPayloadLengthAboveLimit
# Keep the white-box provider probe on the reference backend. An installed compiler
# must reject application code that declares the private provider ABI.
(unset TETRA_PHASE9_COMPILER
 check SEC-003 ./compiler/tests/safety TestLinuxX64PrivacyRuntimeConsumesBrokerGrantOnce)
if [[ -n ${TETRA_PHASE9_COMPILER:-} ]]; then
    # The book of the test core with one compiler as its own reference.
    for program in check_book broker_object; do
        "$compiler" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
            -o "$fixture_root/$program" "testdata/selfhost/$program.t4"
    done
    mkdir -m 700 -- "$fixture_root/privacy"
    "$fixture_root/check_book" "$compiler" "$fixture_root/privacy" \
        testdata/selfhost/checks/privacy.case seed="$compiler" \
        broker="$fixture_root/broker_object" >"$report/SEC-003-native.log" 2>&1
fi
check SEC-004-surface ./tools/internal/surfacehost \
    TestSurfaceHostSocketRequiresPacketRecordsAndMatchingPeer
check SEC-004-actor ./cli/internal/actornet TestBrokerLauncherSeqpacketRequiresKernelCredentials
native_actor=TestNativeActorNodeAttachesThroughVerifiedPacketSocket
check SEC-004-native ./cli/internal/actornet "$native_actor"
require_passes "$report/SEC-004-native.jsonl" \
    "$native_actor/missing_descriptor" "$native_actor/stream_descriptor" \
    "$native_actor/oversized_record" "$native_actor/peer_is_not_runtime_parent"
fuzz parser ./compiler/frontend/syntax FuzzParser
fuzz semantics ./compiler/tests/fuzz FuzzLoweringPipelineVerifiesIR
fuzz http ./compiler/runtime/httprt FuzzHTTPParseRequest
fuzz json ./compiler/runtime/jsonrt FuzzParseValueView
# Allow time to replay the accumulated certificate corpus before mutation.
fuzz broker ./cli/internal/actornet FuzzBrokerCertificateNodeID 20s
fuzz allocator ./compiler/runtime/runtimeabi FuzzMemoryAllocationLifecycle
go run -p=2 ./tools/cmd/repo memory-fuzz-short --tier 1 --report-dir "$report/allocator" \
    --git-head "$(git rev-parse HEAD)" >"$report/allocator-oracle.log" 2>&1
go run -p=2 ./tools/cmd/repo validate-memory-fuzz-oracle \
    --report "$report/allocator/memory-fuzz-oracle.json" --artifact-dir "$report/allocator" \
    --current-git-head "$(git rev-parse HEAD)" >>"$report/allocator-oracle.log" 2>&1
printf '%s\n' 'Allocator oracle validated.'
