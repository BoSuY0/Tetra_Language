#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

# Runtime object trust accepts only compilers built by one Go distribution with
# fixed settings (compiler/internal/runtimeobjecttrust/embedded_standalone_static_v2.go):
# go1.26.5 with nodwarf5, without cgo, for amd64 v1. Any other toolchain fails
# with RTM1011. GOTOOLCHAIN runs go1.26.5 even when the go on PATH is another
# version, and downloads it once when the module cache lacks it. The formatting
# gate uses gofmt from that same distribution.
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1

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
Usage: bash scripts/ci/test.sh [--frontend-focused | --knowledge-graph-focused]

Runs the canonical Go test suite with go1.26.5, GOEXPERIMENT=nodwarf5,
CGO_ENABLED=0 and GOAMD64=v1, the toolchain that runtime object trust accepts:
- gofmt -l formatting gate for tracked and untracked Go files
- line-length validator for maintained source, scripts, docs, and CI files
- knowledge-graph entrypoint regression tests
- go test ./... ./compiler/... ./cli/... ./tools/... -p=4 -count=1 -timeout=45m
- TETRA_GO_SHARDS=1 opts in to experimental sharded tests, under .cache/go-shard-*
- the cgo refusal tests of ./compiler and ./compiler/tests/memory, with
  CGO_ENABLED=1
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
  - go test ./compiler/internal/frontend ./compiler -run 'Lex|Parser|Flow|Diagnostic|Stabilization'
    -count=1 -timeout=45m
  - go test ./compiler/internal/backend/wasm32_web -count=1 -timeout=45m
USAGE
}

mode="canonical"
if [[ $# -gt 0 ]]; then
  case "$1" in
    -h | --help)
      usage
      exit 0
      ;;
    --frontend-focused)
      mode="frontend-focused"
      shift
      ;;
    --knowledge-graph-focused)
      mode="knowledge-graph-focused"
      shift
      ;;
    *)
      echo "test.sh: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
fi

if [[ $# -gt 0 ]]; then
  echo "test.sh: unexpected argument $1" >&2
  usage >&2
  exit 2
fi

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

gofmt_bin="$(go env GOROOT)/bin/gofmt"
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  unformatted="$(
    git ls-files -z --cached --others --exclude-standard '*.go' |
      while IFS= read -r -d '' path; do
        if [[ -f "$path" ]]; then
          printf '%s\0' "$path"
        fi
      done |
      xargs -0 "$gofmt_bin" -l
  )"
else
  unformatted="$(
    find . -name '*.go' \
      -not -path './.gocache/*' \
      -not -path './.cache/*' \
      -print0 |
      xargs -0 "$gofmt_bin" -l
  )"
fi

if [[ -n "$unformatted" ]]; then
  echo "test.sh: Go files need formatting:" >&2
  printf '%s\n' "$unformatted" >&2
  echo "Run gofmt on the listed files before retrying." >&2
  exit 1
fi

line_length_cache="$repo_root/.cache/go-build-line-length"
line_length_tmp="$repo_root/.cache/go-tmp-line-length"
if [[ "$mode" == canonical && -n "${GOCACHE:-}" && -n "${GOTMPDIR:-}" ]]; then
  line_length_cache="$GOCACHE"
  line_length_tmp="$GOTMPDIR"
else
  mkdir -p -- "$line_length_cache" "$line_length_tmp"
fi
GOTELEMETRY=off \
  GOCACHE="$line_length_cache" \
  GOTMPDIR="$line_length_tmp" \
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
    rm -rf "$report_dir"
    mkdir -p "$report_dir"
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
  go run -buildvcs=false ./tools/cmd/validate-linux-native-targets \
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
# run builds without cgo, so build tags leave two of these tests out and the
# other two take their no-cgo branch.
check_cgo_refusal() {
  local tests='^(TestAutoIslandStandaloneRunsNatively'
  tests+='|TestAutoIslandClosedSourceRouteV2Native'
  tests+='|TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal'
  tests+='|TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal)$'
  if [[ -n "$nested_tool" ]]; then
    local output="$nested_scratch/cgo-results.jsonl"
    local platform fd code=0
    local argv=(go test -json ./compiler ./compiler/tests/memory
      -run "$tests" -count=1 -timeout=10m)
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
  CGO_ENABLED=1 go test ./compiler ./compiler/tests/memory \
    -run "$tests" \
    -count=1 \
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
        go test ./... ./compiler/... ./cli/... ./tools/... -p=4 -count=1 -timeout=45m
      fi
    else
      if [[ -n "$nested_tool" ]]; then
        observe_nested nested-go-unresolved sharded
      fi
      mkdir -p "$repo_root/.cache"
      shard_out="$(mktemp -d "$repo_root/.cache/go-shard-XXXXXXXX")"
      cleanup_shard() { rm -rf -- "$shard_out"; }
      trap cleanup_shard EXIT
      go run ./tools/cmd/go-shard --out "$shard_out" ./... ./compiler/... ./cli/... ./tools/...
    fi
    check_cgo_refusal
    check_linux_native_evidence
    ;;
  frontend-focused)
    go test ./compiler/internal/frontend ./compiler \
      -run 'Lex|Parser|Flow|Diagnostic|Stabilization' \
      -count=1 \
      -timeout=45m
    go test ./compiler/internal/backend/wasm32_web -count=1 -timeout=45m
    ;;
  knowledge-graph-focused)
    GOTELEMETRY=off \
      GOCACHE="$repo_root/.cache/go-build-line-length" \
      GOTMPDIR="$repo_root/.cache/go-tmp-line-length" \
      go test ./tools/scriptstest/test_all \
      -run 'TestCanonicalTestScript.*FocusedTargets' \
      -count=1 \
      -timeout=5m
    ;;
esac

echo "OK"
echo "Artifact: $release_artifact"
