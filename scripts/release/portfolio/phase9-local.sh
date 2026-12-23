#!/usr/bin/env bash
set -euo pipefail
umask 077
export LC_ALL=C

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd -- "$here/../../.." && pwd)
cd -- "$repo"

candidate=false
report=
while (( $# != 0 )); do
    case "$1" in
        --candidate) candidate=true; shift ;;
        --report-dir)
            [[ $# -ge 2 && -n $2 ]]
            report=$2
            shift 2 ;;
        *) printf 'Unknown Phase 9 option: %s\n' "$1" >&2; exit 2 ;;
    esac
done
[[ $(uname -sm) == 'Linux x86_64' ]] || {
    printf '%s\n' 'Phase 9 requires a Linux x86-64 host.' >&2
    exit 2
}
mkdir -p -- "$repo/.cache"
if [[ -z $report ]]; then
    report=$(mktemp -d "$repo/.cache/phase9-report.XXXXXXXX")
else
    mkdir -- "$report"
fi
report=$(realpath -- "$report")
install_parent=$(realpath -- "${TETRA_RELEASE_WORK_PARENT:-/var/tmp}")
case "$install_parent/" in
    "$repo/"*) echo 'Isolated install must be outside the checkout.' >&2; exit 2 ;;
esac
stage=$(mktemp -d "$install_parent/tetra-phase9.XXXXXXXX")
cleanup() { rm -rf -- "$stage"; }
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

export GOTOOLCHAIN=go1.26.5 GOTELEMETRY=off GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
export GOCACHE="${GOCACHE:-"$repo/.cache/ci-go-build"}" GOTMPDIR="$stage/go"
export XDG_CACHE_HOME="$stage/cache" TMPDIR="$stage/tmp"
mkdir -p -- "$GOCACHE" "$GOTMPDIR" "$XDG_CACHE_HOME" "$TMPDIR"

printf 'Source: %s\nCandidate: %s\n' "$(git rev-parse HEAD)" "$candidate" >"$report/result.txt"
version=$(sed -n 's/^const CompilerVersion = "\(v[0-9.]*\)"$/\1/p' \
    compiler/driver/version/version.go)
if [[ $version != v1.0.0 && $candidate != true ]]; then
    printf 'Phase 9 final gate requires v1.0.0. Current source: %s\n' "$version" >&2
    exit 1
fi
printf 'Compiler: %s\n' "$version" >>"$report/result.txt"

failures=0
run() {
    local name=$1 status=0
    shift
    "$@" >"$report/$name.log" 2>&1 || status=$?
    printf '%s: exit %s\n' "$name" "$status" | tee -a "$report/result.txt"
    if (( status != 0 )); then failures=$((failures + 1)); fi
    return "$status"
}

run clean-preflight bash scripts/ci/preflight-fast.sh --require-clean
run bundles bash "$here/phase9-bundles.sh" "$report/bundles"
bundles="$report/bundles"
reproduce() {
    bash "$here/phase9-bundles.sh" "$stage/rebuilt-bundles" || return "$?"
    cmp -- "$bundles/checksums.txt" "$stage/rebuilt-bundles/checksums.txt" || return "$?"
    printf '%s\n' 'Archive SHA-256 checksums match a second build.'
}
run reproducibility reproduce
encoded=${bundles//%/%25}
encoded=${encoded// /%20}
encoded=${encoded//#/%23}
encoded=${encoded//\?/%3F}
bin="$stage/install/bin"
run install env -u GH_TOKEN -u GITHUB_TOKEN TETRA_INSTALL_DIR="$bin" TETRA_VERSION="$version" \
    TETRA_ARCHIVE_URL="file://$encoded/tetra-$version-linux-x64.tar.gz" \
    TETRA_CHECKSUM_URL="file://$encoded/checksums.txt" bash "$bundles/install.sh"
compiler="$bin/tetra"
installed_versions() {
    local long short
    long=$("$compiler" version) || return
    short=$("$bin/t" version) || return
    printf 'tetra version: %s\nt version: %s\n' "$long" "$short"
    [[ $long == "$version" && $short == "$version" ]]
}
run versions installed_versions
examples="$stage/work/examples"
mkdir -p -- "$examples"
tar -xzf "$bundles/tetra-surface-$version.tar.gz" -C "$stage/work"
for project in cli/tgrep actors/tetra-cluster drivers/tetra-linux-drv \
    os/tetra-os-mini apps/tetra-studio-native; do
    mkdir -p -- "$examples/${project%/*}"
    cp -a -- "examples/$project" "$examples/$project"
done
mkdir -p -- "$examples/cli/platforms"
install -m 0644 -- examples/cli/platforms/{shared_cli,wasi_commands}.t4 "$examples/cli/platforms/"

run tgrep bash "$here/phase9-tgrep.sh" "$compiler" "$examples/cli/tgrep/main.t4" \
    "$report/tgrep" || true
run cluster env TETRA_NATIVE_LINKER=1 timeout -k 3s 60s bash "$here/phase9-cluster.sh" "$compiler" \
    "$examples/actors/tetra-cluster/main.t4" "$report/cluster" || true
run drivers env TETRA_DRIVER_COMPILER="$compiler" TETRA_DRIVER_EXAMPLES="$examples" \
    TETRA_DRIVER_WORK_BASE="$stage/work" bash scripts/tests/driver-qemu-smoke.sh || true
run studio bash "$here/phase9-studio.sh" "$compiler" "$examples/apps/tetra-studio-native" \
    "$stage/work/packages/tetra-surface" "$report/studio" || true

run_api() (
    # A project of several packages without a database, built outside the checkout.
    local sample="$stage/work/sample_api/api/src"
    cp -a -- "$repo/testdata/selfhost/sample_api" "$stage/work/sample_api" || exit "$?"
    cd -- "$stage/work"
    "$compiler" build --target linux-x64 -l ssl -l crypto -O2 \
        -o ./sample-api "$sample/main.t4" || exit "$?"
    "$compiler" build --target linux-x64 --runtime builtin -O2 \
        -o ./sample-front "$sample/front.t4" || exit "$?"
    timeout -k 3s 75s bash "$here/phase9-api.sh" ./sample-api ./sample-front "$report/api"
)
run api run_api || true

wasi() (
    cd -- "$stage/work"
    "$compiler" build --target wasm32-wasi -o wasi-commands.wasm \
        examples/cli/platforms/wasi_commands.t4 || exit "$?"
    printf 'phase8-io\n' >input.txt
    node --no-warnings "$repo/scripts/tools/wasi_run_module.mjs" --dir "$PWD" \
        --env TETRA_WASI_SMOKE=known ./wasi-commands.wasm known-argument >"$report/wasi.out" ||
        exit "$?"
    grep -Fx 'Tetra WASI files, args, env and clock OK' "$report/wasi.out"
)
run wasi wasi || true

arm64() (
    local qemu=${TETRA_QEMU_AARCH64:-qemu-aarch64-static}
    local package="tetra-$version-linux-arm64"
    local arm="$stage/$package/bin"
    cd -- "$stage/work"
    tar -xzf "$bundles/reference/$package.tar.gz" -C "$stage" || exit "$?"
    [[ $(timeout 20s "$qemu" "$arm/tetra" version) == "$version" ]] || exit 1
    [[ $(timeout 20s "$qemu" "$arm/t" version) == "$version" ]] || exit 1
    timeout 60s "$qemu" "$arm/tetra" build --target linux-arm64 -o shared-cli-arm64 \
        examples/cli/platforms/shared_cli.t4 || exit "$?"
    timeout 20s "$qemu" ./shared-cli-arm64 >"$report/arm64.out" || exit "$?"
    grep -Fx 'Tetra cross-platform CLI OK' "$report/arm64.out"
)
run linux-arm64 arm64 || true

source "$repo/scripts/ci/test-all/smoke_docs_checks.sh"
run lsp check_lsp_stdio "$compiler" "$report/lsp-stdio.out" || true
run security env TETRA_PHASE9_COMPILER="$compiler" TETRA_PHASE9_WORK_DIR="$stage/work" \
    bash "$here/phase9-security.sh" "$report/security" || true
printf '%s\n' 'macOS and Windows native execution: external CI.' >>"$report/result.txt"
printf 'Elapsed: %s seconds\n' "$SECONDS" | tee -a "$report/result.txt"
printf 'Report: %s\n' "$report"
(( failures == 0 && SECONDS < 900 ))
