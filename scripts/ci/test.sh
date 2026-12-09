#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

# Runtime object trust accepts only compilers built by one Go distribution with
# fixed settings (compiler/runtime/runtimeobjecttrust/embedded_standalone_static.go):
# go1.26.5 with nodwarf5, without cgo, for amd64 v1. Any other toolchain fails
# with RTM1011. GOTOOLCHAIN runs go1.26.5 even when the go on PATH is another
# version, and downloads it once when the module cache lacks it. The formatting
# gate uses gofmt from that same distribution.
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
# In git worktrees (.git is a file), Go VCS stamping can fail with exit status 128.
if [[ -f "$repo_root/.git" && " ${GOFLAGS:-} " != *" -buildvcs="* ]]; then
  export GOFLAGS="${GOFLAGS:+${GOFLAGS} }-buildvcs=false"
fi
# Match the exact file modes expected by packaging tests.
umask 022

release_version="${TETRA_TEST_RELEASE_VERSION:-}"
if [[ -z "$release_version" ]]; then
  if [[ -x ./tetra ]]; then
    release_version="$(./tetra version)"
  else
    release_version="v0.4.0"
  fi
fi
release_slug="${release_version#v}"
release_slug="${release_slug//./_}"
release_artifact="${TETRA_TEST_RELEASE_ARTIFACT:-tetra.release.v${release_slug}.go-test-suite.v1}"

usage() {
  cat <<'USAGE'
Usage: bash scripts/ci/test.sh [--fresh] [--frontend-focused | --knowledge-graph-focused]

Runs the canonical Go test suite with go1.26.5, GOEXPERIMENT=nodwarf5,
CGO_ENABLED=0 and GOAMD64=v1, the toolchain that runtime object trust accepts:
- gofmt -l formatting gate for tracked and untracked Go files
- line-length validator for maintained source, scripts, docs, and CI files
- knowledge-graph entrypoint regression tests
- Go tests for the root, compiler, CLI, and tools modules, sharded by default
- TETRA_GO_SHARDS=0 selects the unsharded Go tests
- standalone runs can reuse the last Go shard results when inputs match
- --fresh runs the tests without the Go result cache and updates saved results
- TETRA_TEST_FRESH=1 also runs the tests without the Go result cache
- use --fresh after changing a live service or an ignored test input
- the cgo refusal tests of ./compiler/tests/memory, with CGO_ENABLED=1
- Linux native target evidence: the x86/x64/x32 ABI, atomic and fuzz suites
  checked against the release validator's required result list

Focused targets:
- --knowledge-graph-focused:
  - formatting and line-length gates
  - knowledge-graph and Todium Scope Engine integration tests
  - knowledge-graph known-answer baseline
  - focused test-script contract test
  - no broad compiler, CLI, or tools Go test suite
- --frontend-focused:
  - go test ./compiler/frontend/syntax ./compiler/driver -run 'Lex|Parser|Flow|Diagnostic|Stabilization'
    -count=1 -timeout=45m
  - go test ./compiler/codegen/backend/wasm32_web -count=1 -timeout=45m
USAGE
}

mode="canonical"
fresh="${TETRA_TEST_FRESH:-0}"
while [[ $# -gt 0 ]]; do
  case "$1" in
    -h | --help)
      usage
      exit 0
      ;;
    --fresh)
      fresh=1
      ;;
    --frontend-focused)
      [[ "$mode" == canonical ]] || { echo "test.sh: select one focused target" >&2; exit 2; }
      mode="frontend-focused"
      ;;
    --knowledge-graph-focused)
      [[ "$mode" == canonical ]] || { echo "test.sh: select one focused target" >&2; exit 2; }
      mode="knowledge-graph-focused"
      ;;
    *)
      echo "test.sh: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

if [[ "$fresh" != 0 && "$fresh" != 1 ]]; then
  echo "test.sh: TETRA_TEST_FRESH must be 0 or 1" >&2
  exit 2
fi

go_output=()
if [[ "${TETRA_CI_GO_JSON:-0}" == 1 ]]; then
  go_output+=(-json)
fi
shared_cli_ready="${TETRA_TEST_ALL_SHARED_CLI_READY:-}"
unset TETRA_CI_GO_JSON TETRA_TEST_ALL_SHARED_CLI_READY

nested_tool="${TETRA_TEST_ALL_NESTED_TOOL:-}"
nested_report="${TETRA_TEST_ALL_NESTED_REPORT:-}"
nested_scratch="${TETRA_TEST_ALL_NESTED_SCRATCH:-}"
unset TETRA_TEST_ALL_NESTED_TOOL TETRA_TEST_ALL_NESTED_REPORT TETRA_TEST_ALL_NESTED_SCRATCH
if [[ -n "$nested_tool$nested_report$nested_scratch" ]] &&
  [[ ! -x "$nested_tool" || ! -d "$nested_report/shadow-capture" ||
     "$nested_scratch" != /* || ! -d "$nested_scratch" ]]; then
  echo "test.sh: incomplete nested producer handoff" >&2
  exit 2
fi

observe_nested() {
  if ! TETRA_TEST_ALL_NESTED_SCRATCH="$nested_scratch" \
    "$nested_tool" capture-test-all "$1" "$nested_report" "${@:2}"; then
    echo "warning: nested test-all capture incomplete; preserving command result" >&2
  fi
}

# A captured run keeps its existing fresh, unsharded command by default.
if [[ -n "$nested_tool" ]]; then
  fresh=1
else
  TETRA_GO_SHARDS="${TETRA_GO_SHARDS:-1}"
fi
test_count=()
if [[ "$fresh" == 1 ]]; then
  test_count+=(-count=1)
fi

mkdir -p -- "$repo_root/.cache"
shm_avail_kb=0
if [[ -d /dev/shm && -w /dev/shm ]] && command -v df >/dev/null 2>&1; then
  shm_avail_kb="$(df -Pk /dev/shm 2>/dev/null | awk 'NR==2 {print $4}')"
fi
if [[ "${shm_avail_kb:-0}" -ge 2097152 && "${TETRA_CI_NO_SHM:-0}" != 1 ]]; then
  ci_tmp="$(mktemp -d "/dev/shm/tetra-ci-test-XXXXXXXX")"
  default_tmpdir="/dev/shm/tetra-ci-tmp-$(id -u)"
else
  ci_tmp="$(mktemp -d "$repo_root/.cache/ci-test-XXXXXXXX")"
  default_tmpdir="$repo_root/.cache/ci-tmp"
fi
cleanup_ci_tmp() {
  rm -rf -- "$ci_tmp"
}
trap cleanup_ci_tmp EXIT
caller_gocache="${GOCACHE:-}"
caller_gotmpdir="${GOTMPDIR:-}"
caller_tmpdir="${TMPDIR:-}"
export GOCACHE="${GOCACHE:-"$repo_root/.cache/ci-go-build"}"
export GOTMPDIR="${GOTMPDIR:-"$ci_tmp/go-tmp"}"
export TMPDIR="${TMPDIR:-"$default_tmpdir"}"
export GOTELEMETRY=off
mkdir -p -- "$GOCACHE" "$GOTMPDIR" "$TMPDIR"
if [[ -z "${GOCACHEPROG:-}" && -z "$caller_gocache" && "${TETRA_GOCACHEPROG:-1}" != 0 ]]; then
  if gocacheprog_bin="$(command -v tetra-gocacheprog 2>/dev/null)"; then
    export GOCACHEPROG="$gocacheprog_bin"
  elif [[ -x "${HOME:-}/.local/bin/tetra-gocacheprog" ]]; then
    export GOCACHEPROG="$HOME/.local/bin/tetra-gocacheprog"
  fi
fi

go_bin_dir="$(go env GOROOT)/bin"
export PATH="$go_bin_dir:$PATH"
gofmt_bin="$go_bin_dir/gofmt"

shard_scratch_dir() {
  local dir="$repo_root/.cache/ci-tmp/shard-builds"
  local runtime_dir="/run/user/$(id -u)"
  local mount_info="" available_kb=0
  # Bubblewrap replaces /dev, and verify treats /dev paths separately.
  if [[ "${TETRA_CI_NO_SHM:-0}" != 1 && -O "$runtime_dir" && -w "$runtime_dir" &&
        ! -L "$runtime_dir" ]] && command -v findmnt >/dev/null 2>&1; then
    mount_info="$(findmnt -nro FSTYPE,OPTIONS --target "$runtime_dir")" || mount_info=""
    if [[ "$mount_info" == "tmpfs "* && ",${mount_info#* }," != *,noexec,* ]]; then
      available_kb="$(df -Pk "$runtime_dir" | awk 'NR==2 {print $4}')" || available_kb=0
      if [[ "${available_kb:-0}" -ge 2097152 ]]; then
        dir="$runtime_dir/tetra-ci-shard-builds"
      fi
    fi
  fi
  mkdir -p -m 700 -- "$dir"
  if [[ -L "$dir" || ! -O "$dir" ]]; then
    echo "test.sh: shard scratch directory must be owned by the caller" >&2
    return 1
  fi
  printf '%s\n' "$dir"
}

format_inputs() {
  while IFS= read -r -d '' path; do
    # The object generators format these declarations before writing them.
    case "${path#./}" in
      compiler/driver/buildnative/surface_host_v2_linux_object_generated.go | \
      compiler/driver/buildnative/surface_v2_text_object_generated.go | \
      compiler/driver/buildnative/surface_v2_assets_object_generated.go | \
      compiler/driver/buildnative/surface_v2_vulkan_object_generated.go) continue ;;
    esac
    if [[ -f "$path" ]]; then
      printf '%s\0' "$path"
    fi
  done
}

if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  unformatted="$(
    git ls-files -z --cached --others --exclude-standard '*.go' |
      format_inputs |
      xargs -0 "$gofmt_bin" -l
  )"
else
  unformatted="$(
    find . \( -path './.gocache' -o -path './.cache' \) -prune -o -name '*.go' -print0 |
      format_inputs |
      xargs -0 "$gofmt_bin" -l
  )"
fi

if [[ -n "$unformatted" ]]; then
  echo "test.sh: Go files need formatting:" >&2
  printf '%s\n' "$unformatted" >&2
  echo "Run gofmt on the listed files before retrying." >&2
  exit 1
fi

go run -buildvcs=false ./tools/cmd/validate/line-length \
  --max 100 \
  --baseline tools/cmd/validate/line-length/baseline.json

# check_linux_native_evidence runs the ABI, atomic and fuzz suites for the three
# Linux native targets and hands the reports to the release validator. The
# validator is the only place that states how much evidence a target owes, and
# until now nothing outside a release rehearsal ever ran it: 23 checks per 32-bit
# target were deleted in one commit and stayed gone for a year because the suites
# themselves happily reported a shorter list. --suites-only skips the runner,
# brutal and artifact-hash evidence a real release still needs.
#
# Every --pending entry is evidence that is required but not yet buildable.
# Adding one is a promotion decision and belongs in a reviewed diff, not in a
# silently shorter suite. Removing one is what finishing the capability looks
# like.
check_linux_native_evidence() {
  local report_dir="$repo_root/.cache/ci-linux-native"
  local tetra_bin="${TETRA_CI_NATIVE_CLI:-}"
  if [[ -n "$tetra_bin" ]]; then
    if [[ "$tetra_bin" != /* ]]; then
      tetra_bin="$repo_root/$tetra_bin"
    fi
    if [[ ! -f "$tetra_bin" || ! -x "$tetra_bin" ]]; then
      echo "test.sh: TETRA_CI_NATIVE_CLI is not an executable file: $tetra_bin" >&2
      return 1
    fi
  fi
  if [[ -n "$nested_tool" ]]; then
    report_dir="$nested_scratch/linux-native"
    mkdir -- "$report_dir"
  else
    mkdir -p -- "$report_dir"
    report_dir="$(mktemp -d "$report_dir/run-XXXXXXXX")"
  fi

  if [[ -z "$tetra_bin" ]]; then
    tetra_bin="$report_dir/tetra"
    go build -buildvcs=false -o "$tetra_bin" ./cli/cmd/tetra
  fi

  "$tetra_bin" targets --format=json >"$report_dir/targets.json"
  if [[ -n "$nested_tool" ]]; then
    observe_nested nested-native-targets
  fi

  local target_args=()
  local triple
  for triple in x86 x64 x32; do
    run_linux_native_report "$tetra_bin" "$triple" abi "$report_dir/$triple-abi.json"
    run_linux_native_report "$tetra_bin" "$triple" atomic-stress "$report_dir/$triple-atomic.json"
    run_linux_native_report "$tetra_bin" "$triple" fuzz "$report_dir/$triple-fuzz.json"
    local suites="$report_dir/$triple-abi.json"
    suites="$suites:$report_dir/$triple-atomic.json"
    suites="$suites:$report_dir/$triple-fuzz.json"
    target_args+=(--target "linux-$triple:$suites")
  done

  if [[ -n "$nested_tool" ]]; then
    TETRA_TEST_ALL_NESTED_SCRATCH="$nested_scratch" \
      "$nested_tool" capture-test-all nested-native-validate "$nested_report"
    return
  fi
  go run -buildvcs=false ./tools/cmd/repo validate-linux-native-targets \
    --suites-only \
    --targets "$report_dir/targets.json" \
    "${target_args[@]}" \
    --pending "x86 island free executable smoke" \
    --pending "x86 actor-state self-host runtime smoke" \
    --pending "x32 island free executable smoke" \
    --pending "x32 actor-state self-host runtime smoke" || return "$?"
}

run_linux_native_report() {
  local terra="$1" triple="$2" suite="$3" report="$4"
  if [[ -z "$nested_tool" ]]; then
    "$terra" test --target "$triple" "--$suite" --report=json >"$report"
    return
  fi
  local fd code=0
  if ! exec {fd}>"$report"; then
    return 2
  fi
  if [[ "$triple" == x64 && "$suite" == abi ]]; then
    local -a argv=("$terra" test --target "$triple" "--$suite" --report=json)
    local executable_fd=
    if [[ "$terra" == /* && -f "$terra" ]] && { exec {executable_fd}<"$terra"; } 2>/dev/null &&
      [[ ! "$terra" -ef "/dev/fd/$executable_fd" ]]; then
      exec {executable_fd}<&-
      executable_fd=
    fi
    if [[ -n "$executable_fd" ]]; then
      "${argv[@]}" >&"$fd" {executable_fd}<&- || code=$?
      exec {fd}>&-
      observe_nested nested-native "$triple" "$suite" "$report" "$code" \
        --launch-fd "${argv[@]}" 3<&"$executable_fd" {executable_fd}<&-
      exec {executable_fd}<&-
    else
      "${argv[@]}" >&"$fd" || code=$?
      exec {fd}>&-
      observe_nested nested-native "$triple" "$suite" "$report" "$code" \
        --launch-unavailable "${argv[@]}"
    fi
    return "$code"
  fi
  "$terra" test --target "$triple" "--$suite" --report=json >&"$fd" || code=$?
  exec {fd}>&-
  observe_nested nested-native "$triple" "$suite" "$report" "$code"
  return "$code"
}

# check_cgo_refusal runs, with cgo on, the tests that prove a cgo build of the
# standalone static V2 runtime is refused before it writes an output. The main
# run builds without cgo. The memory package covers the typed cgo refusal
# matrix without building the compiler's root test package a second time.
check_cgo_refusal() {
  local tests='TestAutoIslandClosedSourceRouteV2Native'
  tests+='|TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal'
  tests+='|TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal'
  if [[ -n "$nested_tool" ]]; then
    local output="$nested_scratch/cgo-results.jsonl"
    local platform fd code=0
    local argv=(go test -json ./compiler/driver ./compiler/tests/memory
      -run "^(TestAutoIslandStandaloneRunsNatively|$tests)$" -count=1 -timeout=10m)
    platform="$(CGO_ENABLED=1 go env GOOS GOARCH CGO_ENABLED)" || platform=""
    if ! exec {fd}>"$output"; then
      return 2
    fi
    CGO_ENABLED=1 "${argv[@]}" >&"$fd" || code=$?
    exec {fd}>&-
    CGO_ENABLED=1 observe_nested nested-cgo "$output" "$platform" "$code" "${argv[@]}"
    if [[ "$code" -ne 0 ]]; then
      cat -- "$output" || true
    fi
    return "$code"
  fi
  CGO_ENABLED=1 go test ./compiler/tests/memory \
    -run "^($tests)$" \
    "${test_count[@]}" \
    -timeout=10m
}

run_observed_canonical_go() {
  local sink="$nested_scratch/canonical-go"
  local fd code=0
  if ! mkdir -- "$sink" || ! exec {fd}>"$sink/stdout.jsonl"; then
    observe_nested nested-go-unresolved sink-unavailable
    go test ./... ./compiler/... ./cli/... ./tools/... -p=4 -count=1 -timeout=45m
    return
  fi
  local argv=(go test -json ./... ./compiler/... ./cli/... ./tools/...
    -p=4 -count=1 -timeout=45m)
  if go env -json GOOS GOARCH GOVERSION GOTOOLCHAIN GOAMD64 CGO_ENABLED GOEXPERIMENT \
    GOFLAGS GOENV GOWORK >"$sink/environment.tmp"; then
    mv -- "$sink/environment.tmp" "$sink/environment.json" || true
  fi
  "${argv[@]}" >&"$fd" || code=$?
  exec {fd}>&-
  observe_nested nested-go "$code" "${argv[@]}"
  if [[ "$code" -ne 0 ]]; then
    printf 'canonical Go invocation exited %s; see canonical-go-observation.json\n' "$code" >&2
  fi
  return "$code"
}

PYTHONDONTWRITEBYTECODE=1 python3 -m unittest scripts.tools.test_knowledge_graph
bash scripts/tools/test_todium_scope.sh
PYTHONDONTWRITEBYTECODE=1 python3 tools/knowledge_graph/verify_baseline.py

case "$mode" in
  canonical)
    python3 -B scripts/ci/authority_lock_seed.py
    if [[ "${TETRA_GO_SHARDS:-0}" != "1" ]]; then
      if [[ -n "$nested_tool" ]] &&
        "$nested_tool" capture-test-all nested-go-enabled "$nested_report"; then
        run_observed_canonical_go
      else
        go test "${go_output[@]}" ./... ./compiler/... ./cli/... ./tools/... \
          -p=4 "${test_count[@]}" -timeout=45m
      fi
    else
      if [[ -n "$nested_tool" ]]; then
        observe_nested nested-go-unresolved sharded
      fi
      shard_bin="$repo_root/.cache/ci-bin/go-shard"
      mkdir -p -- "$(dirname "$shard_bin")"
      # Go caches compilation. Keep the published binary when its bytes match.
      go build -p=4 -buildvcs=false -o "$ci_tmp/go-shard-bin" ./tools/cmd/go-shard
      if ! cmp -s "$ci_tmp/go-shard-bin" "$shard_bin"; then
        mv -f -- "$ci_tmp/go-shard-bin" "$shard_bin"
      fi
      shard_flags=(--out "$ci_tmp/go-shard" --development --max-heavy=16 --max-slots=4
        --light-rss-mib=384 --test-parallel=4 --soak-scopes)
      shard_build_tmp="$GOTMPDIR"
      shard_test_tmp="$TMPDIR"
      if [[ -z "$nested_tool" ]]; then
        shard_flags+=(--result-cache "$repo_root/.cache/ci-go-shard-results")
        if [[ -z "$caller_gotmpdir" || -z "$caller_tmpdir" ]]; then
          # Only the parent stays fixed. Go and the tests create private work dirs.
          shard_scratch="$(shard_scratch_dir)"
          shard_build_tmp="${caller_gotmpdir:-$shard_scratch}"
          shard_test_tmp="${caller_tmpdir:-$shard_scratch}"
        fi
      fi
      if [[ "$fresh" == 0 ]]; then
        shard_flags+=(--cache-results)
      fi
      shard_args=("${shard_flags[@]}" ./... ./compiler/... ./cli/... ./tools/...)
      if [[ -z "$nested_tool" ]]; then
        # Interactive and scripted callers can have different shell depths.
        SHLVL=1 GOTMPDIR="$shard_build_tmp" TMPDIR="$shard_test_tmp" \
          "$shard_bin" "${shard_args[@]}"
      else
        "$shard_bin" "${shard_args[@]}"
      fi
    fi
    check_cgo_refusal
    cli_ready_dir="${shared_cli_ready%/*}"
    if [[ "${cli_ready_dir%/*}" == "$repo_root/.cache" &&
      "${cli_ready_dir##*/}" =~ ^test-all-[a-zA-Z0-9]{8}$ &&
      "$shared_cli_ready" == "$cli_ready_dir/shared-cli-ready" &&
      -d "$cli_ready_dir" && ! -L "$cli_ready_dir" && -O "$cli_ready_dir" &&
      -z "$nested_tool" && -z "${TETRA_CI_NATIVE_CLI:-}" ]]; then
      bash scripts/dev/bootstrap.sh
      export TETRA_CI_NATIVE_CLI="$repo_root/tetra"
      (umask 077; set -o noclobber; : >"$shared_cli_ready")
    fi
    check_linux_native_evidence
    ;;
  frontend-focused)
    go test ./compiler/frontend/syntax ./compiler/driver \
      -run 'Lex|Parser|Flow|Diagnostic|Stabilization' \
      -count=1 \
      -timeout=45m
    go test ./compiler/codegen/backend/wasm32_web -count=1 -timeout=45m
    ;;
  knowledge-graph-focused)
    go test ./tools/scriptstest/test_all \
      -run 'TestCanonicalTestScript.*FocusedTargets' \
      -count=1 \
      -timeout=5m
    ;;
esac

echo "OK"
echo "Artifact: $release_artifact"
