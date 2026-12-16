#!/usr/bin/env bash
set -euo pipefail
umask 077

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd -- "$here/../.." && pwd)
cd -- "$repo"

if [[ $# == 1 && $1 == --help ]]; then
    echo 'Usage: native-actor-platform-linux-x64-gate.sh [--local-release]'
    echo '       [--report-dir .cache/FRESH_DIR]'
    echo 'The default verdict still requires accepted production reports.'
    exit 0
fi
local_release=false
if [[ ${1:-} == --local-release ]]; then
    local_release=true
    shift
fi
if [[ $(uname -sm) != 'Linux x86_64' ]] ||
   { [[ $# != 0 || $local_release != true ]] &&
     [[ $# != 2 || $1 != --report-dir || $2 != .cache/* ]]; }; then
    echo 'Expected a fresh --report-dir under .cache/ and a Linux x86-64 host.' >&2
    exit 2
fi

version=$(sed -n 's/^const CompilerVersion = "\(v[0-9.]*\)"$/\1/p' \
    compiler/driver/version/version.go)
if [[ $local_release == true && $version != v1.0.0 ]]; then
    printf 'Local release needs v1.0.0. Current source: %s\n' "$version" >&2
    exit 1
fi

head=$(git rev-parse --verify HEAD)
tree=$(git rev-parse --verify 'HEAD^{tree}')
check_source() {
    [[ $(git rev-parse --verify HEAD) == "$head" &&
       -z $(git status --porcelain --untracked-files=all) ]]
}
if ! check_source; then
    echo 'The source checkout must be clean.' >&2
    exit 2
fi

source scripts/release/surface/report-dir-guard.sh
source "$here/fuzz-evidence.sh"
if [[ $# == 0 ]]; then
    mkdir -p -- .cache
    report_dir=$(mktemp -d .cache/release-v1.0.0.XXXXXXXX)
else
    report_dir=$2
fi
report=$(surface_release_require_fresh_report_dir "$report_dir" "$repo" 'actor platform:')
printf 'Report directory: %s\n' "$report"
work=$(mktemp -d "$repo/.cache/actor-platform.XXXXXXXX")
cleanup() { rm -rf -- "$work"; }
trap cleanup EXIT
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1 GOTELEMETRY=off
export GOCACHE="${GOCACHE:-"$repo/.cache/ci-go-build"}" GOTMPDIR="$work/go"
export CARGO_NET_OFFLINE=true CARGO_TARGET_DIR="$work/cargo"
mkdir -p -- "$GOCACHE" "$GOTMPDIR" "$report/logs"

manifest=docs/contracts/actors/actor-capability-manifest.v1.json
validate_manifest() {
    go run -p=2 ./tools/cmd/repo validate-actor-capabilities --manifest "$manifest" || return
    go_tests ./tools/internal/repocmd/validate-v1-profiles 1 TestActorCapabilityProfileBindings
}

checks="$report/checks.jsonl"
: >"$checks"
check() {
    local name=$1 rc=0
    shift
    (umask 022; "$@") >"$report/logs/$name.out" 2>"$report/logs/$name.err" || rc=$?
    jq -cn --arg id "$name" --argjson rc "$rc" \
        '{id:$id, exit_code:$rc, stdout:("logs/"+$id+".out"), stderr:("logs/"+$id+".err")}' \
        >>"$checks"
    printf '%s: exit %s\n' "$name" "$rc"
}

go_tests() {
    local package=$1 count=$2 tests= rc=0
    shift 2
    local options=()
    if [[ ${ACTOR_AUDIT_RACE:-0} == 1 ]]; then options+=(-race); fi
    local test
    for test; do tests+=${tests:+|}$test; done
    local result
    result=$(mktemp "$work/test.XXXXXXXX") || return
    go test -p=2 -json "${options[@]}" -count="$count" "$package" \
        -run "^($tests)$" >"$result" || rc=$?
    cat -- "$result" || return
    (( rc == 0 )) || return "$rc"
    for test; do
        jq -es --arg test "$test" --argjson count "$count" \
            '[.[] | select(.Test == $test and .Action == "pass")] | length == $count' \
            "$result" >/dev/null || {
            printf 'Expected %s passing runs of %s.\n' "$count" "$test" >&2
            return 1
        }
    done
}

run_fuzz() {
    local target=$1 rc=0
    go test -p=2 ./compiler/actorwire -run '^$' -fuzz "^$target$" -fuzztime=5s -parallel=2 \
        >"$work/$target.log" 2>&1 || rc=$?
    cat -- "$work/$target.log" || return
    (( rc == 0 )) || return "$rc"
    require_fuzz_mutations "$target" "$work/$target.log"
}

broker_tests() {
    local name=$1 rc=0
    shift
    cargo test --locked --offline --manifest-path compiler/runtime/actorbroker/Cargo.toml \
        "$@" >"$work/$name.log" 2>&1 || rc=$?
    cat -- "$work/$name.log" || return
    (( rc == 0 )) || return "$rc"
    grep -Eq '^test result: ok\. [1-9][0-9]* passed; 0 failed; 0 ignored;' "$work/$name.log"
}

broker_units() {
    local target
    for target in image_closure membership transport_security local_ipc; do
        broker_tests "$target" --test "$target" || return
    done
    broker_tests ring-boundaries --lib rings::tests
}

race_and_stress() {
    ACTOR_AUDIT_RACE=1 CGO_ENABLED=1 go_tests ./compiler/runtime/actorsrt 3 \
        TestActorCompositeNativeV1RaceHasOneWinner \
        TestTaskScopeAdmissionNativeV1Race \
        TestSchedulerStressV2MigrationTicketConservation \
        TestMailboxV2StressConservesCreditsAndOwners \
        TestWireIngressConcurrentCommitConservesCanonicalCredits || return
    go_tests ./compiler/runtime/buildruntime/execkernel 1 TestActorStateNativeV2RaceSingleDropper
}

phase9() {
    local status=0 row
    local args=()
    if [[ $version != v1.0.0 ]]; then args+=(--candidate); fi
    timeout --kill-after=5s 895s bash "$here/portfolio/phase9-local.sh" \
        "${args[@]}" --report-dir "$report/portfolio" || status=$?
    # A failed app check does not invalidate the verified compiler. Keep its
    # failure while running the independent Actor tests with that compiler.
    for row in "Source: $head" "Compiler: $version" 'clean-preflight: exit 0' 'bundles: exit 0' \
        'reproducibility: exit 0' 'install: exit 0'; do
        grep -Fx "$row" "$report/portfolio/result.txt" || return 1
    done
    tar -xzf "$report/portfolio/bundles/tetra-$version-linux-x64.tar.gz" -C "$work" || return
    ln -s -- "$work/tetra-$version-linux-x64/bin/tetra" "$work/tetra" || return
    (( status == 0 )) || return "$status"
    grep -Fx 'cluster: exit 0' "$report/portfolio/result.txt" || return
    grep -Fx 'studio: exit 0' "$report/portfolio/result.txt"
}

restart_tree() {
    local source=examples/actors/supervision/restart_tree.tetra
    "$work/tetra" build --target linux-x64 --runtime builtin --memory-runtime-v2 \
        --actor-workers 1 -o "$work/restart" "$source" || return
    cc -O2 -Wall -Wextra -Werror scripts/tests/fixtures/resume-evidence.c \
        -o "$work/resume-evidence" || return
    timeout --kill-after=2s 20s "$work/resume-evidence" "$work/restart" || return
    echo 'The compiled restart tree checked restart order, nested failure, and restart windows.'
}

fixture_parity() {
    local dir=benchmarks/actor_parity
    local profile=docs/contracts/benchmarks/actor-parity.v1.json
    go run -p=2 ./tools/cmd/repo measure-actor-parity --profile "$profile" --verify-only || return
    cc --version || return
    rustc --version || return
    "$work/tetra" version || return
    cc -std=c11 -O2 "$dir/c/actor_parity.c" -o "$work/parity-c" || return
    rustc --edition=2021 -C opt-level=2 "$dir/rust/src/main.rs" -o "$work/parity-rust" || return
    "$work/tetra" build --target linux-x64 --runtime builtin -O2 \
        -o "$work/parity-tetra" "$dir/tetra/main.tetra" || return
    jq -r '.output_protocol.prefix as $p | .workloads[] |
       "\($p) workload=\(.id) checksum_sha256=\(.output.checksum_sha256) " +
       "transcript_sha256=\(.output.transcript_sha256) events=\(.output.event_count)"' \
        "$profile" >"$work/parity.expected" || return
    local language
    for language in c rust tetra; do
        timeout --kill-after=2s 20s "$work/parity-$language" \
            >"$report/logs/parity-$language.out" || return
        cmp -- "$work/parity.expected" "$report/logs/parity-$language.out" || return
    done
}

check portfolio phase9
check restart-tree restart_tree
check native-soak python3 benchmarks/native/run_actor_soak.py "$work/tetra" "$report/native-soak"
check parity-fixtures fixture_parity
check native-workers go_tests ./cli/internal/cmd 1 \
    TestBuildCommandActorWorkersExecuteConcurrently TestBuildCommandActorStealsWhilePrimaryIsBusy
check native-lifecycle go_tests ./compiler/driver 1 \
    TestActorStatusEnumReadyAndExitedBuildAndRun TestActorWaitBlocksUntilTargetDoneBuildAndRun \
    TestActorMonitorDeliversExactIdentityAfterExitAndStop \
    TestActorLifecycleDoneActorDrainsPendingMailboxIntoMessagePoolBuildAndRun
check kernel-exit go_tests ./compiler/link/linker 1 \
    TestRuntimeObjectManifestV1KernelMemrtEntryExitsWholeProcess \
    TestRuntimeObjectManifestV1KernelMemrtPostRootRetryNative
check native-sender-generation go_tests ./compiler/tests/runtime 1 \
    TestActorMailboxPreservesSenderAcrossSlotReuse
check native-structured go_tests ./compiler/driver 1 \
    TestTaskCancellationCheckpointInheritedByNestedChildBuildAndRun \
    TestTaskGroupCancelWakesActorRecvUntilBeforeDeadlineBuildAndRun \
    TestTaskGroupCancelWakesJoinUntilBeforeDeadlineBuildAndRun \
    TestTaskDeadlineBuiltinSelfHostParityBuildAndRun
check native-host-and-text go_tests ./compiler/driver 1 \
    TestSurfaceHostV2CompilerOwnedRuntimeBuildsAndRunsLinuxX64 \
    TestSurfaceV2HarfBuzzShapesAndFreeTypeRastersPinnedFontLinuxX64
check native-wayland go_tests ./compiler/driver/buildnative 1 \
    TestSurfaceHostV2LinuxRealWaylandWindowLifecycle
check native-owned-send go_tests ./compiler/driver 1 \
    TestActorsTypedMessagesOwnedRegionSliceMoveBuildAndRun
check model-supervision go_tests ./compiler/runtime/actorsrt 1 \
    TestSupervisorOneForOneAndRestForOneRestartOrderV1 \
    TestSupervisorRejectsStaleDownAndRetiresNoRestartPolicyV1
check receiver-wire go_tests ./compiler/runtime/actorsrt 1 \
    TestActorWireMessageMailboxCommitCopiesInputOwnership \
    TestWireIngressRejectsAuthenticatedBindingMismatch \
    TestWireIngressCommitFailureRollsBackCanonicalMailboxCredits
check filesystem go_tests ./compiler/runtime/actorsrt 1 \
    TestFilesystemV1OpenPreadAndCloseLifecycle \
    TestFilesystemV1RejectsPathAndCapabilitySubstitutionBeforeScopeMutation \
    TestFilesystemV1CancellationCloseRaceAndSingleCompletion
check native-membership go_tests ./cli/internal/actornet 1 \
    TestNativeActorNodesSpawnExchangeAndObserveMembership \
    TestNativeActorNodeObservesBrokerReconnect \
    TestBrokerMonitorRouteRequiresLivePeerEpoch \
    TestBrokerRequiresMutualTLS TestBrokerBindsRegistrationToCertificate
check launcher go_tests ./cli/internal/actornet 1 \
    TestBrokerDeployPreflightFailurePreservesCurrent TestBrokerDrainWaitsForZeroResources \
    TestBrokerLauncherSeqpacketRequiresKernelCredentials
check broker-unit-tests broker_units
check remote-lifecycle timeout --kill-after=5s 120s \
    bash "$here/actor-remote-lifecycle-linux-x64-smoke.sh" \
    --report-dir "${report#"$repo/"}/remote-lifecycle"
check race-and-stress race_and_stress
check fuzz-frame run_fuzz FuzzActorFrameRoundTrip
check fuzz-reference run_fuzz FuzzActorRefIdentityRoundTrip
check claims go run -p=2 ./tools/cmd/repo validate-actor-claim-state --negative-fixtures
check manifest validate_manifest

if ! check_source; then
    echo 'The source tree changed during the audit. Results cannot bind to one commit.' >&2
    exit 2
fi

coverage="$report/capabilities.jsonl"
while IFS= read -r id; do
    if [[ -z $id ]]; then continue; fi
    IFS= read -r local_checks
    IFS= read -r remaining
    jq -cn --arg id "$id" --arg checks "$local_checks" --arg remaining "$remaining" \
        --slurpfile results "$checks" '
        ($checks | split(" ")) as $ids |
        {id:$id, checks:$ids, remaining:$remaining,
         local_status:(if all($ids[]; . as $id |
            any($results[]; .id == $id and .exit_code == 0)) then "PASS" else "FAIL" end)}' \
        >>"$coverage"
done <"$here/actor-platform-local-coverage.txt"

jq -n -f "$here/actor-platform-local-verdict.jq" \
    --arg head "$head" --arg tree "$tree" --arg version "$version" \
    --argjson elapsed "$SECONDS" \
    --slurpfile policy "$manifest" \
    --slurpfile rows "$coverage" --slurpfile checks "$checks" \
    --rawfile guard "$report/logs/claims.out" --rawfile soak "$report/logs/native-soak.out" \
    >"$report/actor-local-audit.json"
(cd -- "$report" && find . -type f ! -name audit-hashes.txt -print0 |
    sort -z | xargs -0 sha256sum -- >audit-hashes.txt)
printf 'Actor verdict and check results: %s/actor-local-audit.json\n' "$report"
check_source
if [[ $local_release == true ]]; then
    jq -er '.local_release | .decision | "Local v1.0.0 gate: \(.)"' "$report/actor-local-audit.json"
    jq -e '.local_release.promotion_eligible' "$report/actor-local-audit.json" >/dev/null
else
    jq -e '.promotion_eligible' "$report/actor-local-audit.json" >/dev/null
fi
