#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repo_root="$(cd "$script_dir/../../.." && pwd -P)"
fixture=""
report_dir=""

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/surface/cpu-render-gate.sh \
  --fixture examples/apps/surface_prod_project_dashboard.tetra \
  --report-dir DIR

Runs the V1-044 persistent CPU Surface worker gate. The report directory must
be absent or empty and must not be a symbolic link. The gate records raw
stdout, stderr, exit codes, commands, UTC times, and exact input digests.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --fixture)
      if [[ $# -lt 2 ]]; then
        echo "error: --fixture requires a value" >&2
        usage >&2
        exit 2
      fi
      fixture="$2"
      shift 2
      ;;
    --report-dir)
      if [[ $# -lt 2 ]]; then
        echo "error: --report-dir requires a value" >&2
        usage >&2
        exit 2
      fi
      report_dir="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$fixture" || -z "$report_dir" ]]; then
  echo "error: --fixture and --report-dir are required" >&2
  usage >&2
  exit 2
fi

cd "$repo_root"
canonical_fixture="$repo_root/examples/apps/surface_prod_project_dashboard.tetra"
if [[ -L "$fixture" || ! -f "$fixture" ]]; then
  echo "error: fixture must be a regular non-symlink file" >&2
  exit 2
fi
fixture="$(realpath "$fixture")"
if [[ "$fixture" != "$canonical_fixture" ]]; then
  echo "error: fixture must be examples/apps/surface_prod_project_dashboard.tetra" >&2
  exit 2
fi

if [[ -L "$report_dir" ]]; then
  echo "error: report directory must not be a symbolic link" >&2
  exit 2
fi
if [[ -e "$report_dir" && ! -d "$report_dir" ]]; then
  echo "error: report path exists and is not a directory" >&2
  exit 2
fi
if [[ -d "$report_dir" ]] && [[ -n "$(find "$report_dir" -mindepth 1 -maxdepth 1 -print -quit)" ]]; then
  echo "error: report directory must be fresh and empty" >&2
  exit 2
fi
mkdir -p "$report_dir"
report_dir="$(cd "$report_dir" && pwd -P)"

cache_root="${GOCACHE:-$repo_root/.cache/v1-044-cpu-render-gate/go-build}"
tmp_root="${GOTMPDIR:-$repo_root/.cache/v1-044-cpu-render-gate/go-tmp}"
cache_root="$(realpath -m "$cache_root")"
tmp_root="$(realpath -m "$tmp_root")"
case "$cache_root" in
  "$repo_root/.cache"/*) ;;
  *)
    echo "error: GOCACHE must be below $repo_root/.cache" >&2
    exit 2
    ;;
esac
case "$tmp_root" in
  "$repo_root/.cache"/*) ;;
  *)
    echo "error: GOTMPDIR must be below $repo_root/.cache" >&2
    exit 2
    ;;
esac
mkdir -p "$cache_root" "$tmp_root"
export GOCACHE="$cache_root"
export GOTMPDIR="$tmp_root"

if [[ ! -x ./tetra ]]; then
  echo "error: ./tetra is absent; run scripts/dev/bootstrap.sh first" >&2
  exit 2
fi

sha256sum "$fixture" >"$report_dir/fixture.sha256"
git rev-parse HEAD >"$report_dir/git-head.txt"
printf '%s\n' "$GOCACHE" >"$report_dir/go-cache.txt"
printf '%s\n' "$GOTMPDIR" >"$report_dir/go-tmp.txt"

run_command() {
  local id="$1"
  shift
  local command_file="$report_dir/${id}.command.txt"
  local stdout_file="$report_dir/${id}.stdout"
  local stderr_file="$report_dir/${id}.stderr"
  local exit_file="$report_dir/${id}.exit-code"
  local started_file="$report_dir/${id}.started-utc"
  local finished_file="$report_dir/${id}.finished-utc"
  printf '%q ' "$@" >"$command_file"
  printf '\n' >>"$command_file"
  date -u +'%Y-%m-%dT%H:%M:%SZ' >"$started_file"
  set +e
  "$@" >"$stdout_file" 2>"$stderr_file"
  local exit_code=$?
  set -e
  date -u +'%Y-%m-%dT%H:%M:%SZ' >"$finished_file"
  printf '%s\n' "$exit_code" >"$exit_file"
  if [[ "$exit_code" -ne 0 ]]; then
    echo "error: command $id failed with exit code $exit_code" >&2
    return "$exit_code"
  fi
}

status="pass"
failed_command=""
if ! run_command go-compiler-persistent go test -buildvcs=false \
  ./compiler -run SurfacePersistentKernel -count=1; then
  status="fail"
  failed_command="go-compiler-persistent"
elif ! run_command go-native-persistent go test -buildvcs=false \
  ./compiler/runtime/buildruntime/execkernel \
  -run 'SurfacePersistent|SurfaceDispatch' -count=1; then
  status="fail"
  failed_command="go-native-persistent"
elif ! run_command go-persistent-focused go test -buildvcs=false \
  ./compiler/sema/surfaceplan -run 'Persistent|Scratch' -count=1; then
  status="fail"
  failed_command="go-persistent-focused"
elif ! run_command fixture-syntax-check ./tetra fmt --check "$fixture"; then
  status="fail"
  failed_command="fixture-syntax-check"
fi

python3 - "$report_dir/summary.json" "$status" "$failed_command" \
  "$fixture" "$(cut -d' ' -f1 "$report_dir/fixture.sha256")" \
  "$(cat "$report_dir/git-head.txt")" <<'PY'
import json
import pathlib
import sys

out, status, failed, fixture, fixture_sha256, head = sys.argv[1:]
document = {
    "schema": "tetra.surface.cpu-render-gate.v1",
    "status": status,
    "failed_command": failed or None,
    "fixture": fixture,
    "fixture_sha256": fixture_sha256,
    "git_head": head,
    "commands": [
        "go-compiler-persistent",
        "go-native-persistent",
        "go-persistent-focused",
        "fixture-syntax-check",
    ],
}
pathlib.Path(out).write_text(
    json.dumps(document, sort_keys=True, separators=(",", ":")) + "\n",
    encoding="utf-8",
)
PY

if [[ "$status" != "pass" ]]; then
  exit 1
fi

echo "Surface persistent CPU worker report: $report_dir"
