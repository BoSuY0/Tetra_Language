#!/usr/bin/env bash
set -euo pipefail

profile=""
out_dir=""

usage() {
  echo "Usage: bash scripts/ci/json-toon-assurance.sh --profile pr|nightly|release --out-dir DIR"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --profile)
      [[ $# -ge 2 ]] || { usage >&2; exit 2; }
      profile="$2"
      shift 2
      ;;
    --out-dir)
      [[ $# -ge 2 ]] || { usage >&2; exit 2; }
      out_dir="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$profile" in
  pr | nightly | release) ;;
  *) echo "invalid assurance profile: $profile" >&2; usage >&2; exit 2 ;;
esac
[[ -n "$out_dir" ]] || { echo "--out-dir is required" >&2; exit 2; }

if [[ -L "$out_dir" || ( -e "$out_dir" && ! -d "$out_dir" ) ]]; then
  echo "assurance out-dir must be a real directory" >&2
  exit 2
fi
if [[ -d "$out_dir" ]] && [[ -n "$(find -H "$out_dir" -mindepth 1 -print -quit)" ]]; then
  echo "assurance out-dir must be fresh" >&2
  exit 2
fi

mkdir -p "$out_dir/logs"
results="$out_dir/results.jsonl"
report="$out_dir/report.json"
summary="$out_dir/summary.md"
: > "$results"

json_escape() {
  local value="${1-}"
  value=${value//\\/\\\\}
  value=${value//\"/\\\"}
  value=${value//$'\n'/\\n}
  value=${value//$'\r'/\\r}
  value=${value//$'\t'/\\t}
  printf '%s' "$value"
}

format_command() {
  local formatted=""
  local quoted
  local arg
  for arg in "$@"; do
    printf -v quoted '%q' "$arg"
    formatted+="${formatted:+ }$quoted"
  done
  printf '%s' "$formatted"
}

failed=0
run_step() {
  local name="$1"
  shift
  local log="logs/$name.log"
  local command
  local started ended code status
  command="$(format_command "$@")"
  started="$(date +%s%3N)"
  if "$@" > "$out_dir/$log" 2>&1; then
    code=0
    status="pass"
  else
    code=$?
    status="fail"
    failed=$((failed + 1))
  fi
  ended="$(date +%s%3N)"
  printf '{"name":"%s","command":"%s","status":"%s","log":"%s","exit_code":%d,"duration_ms":%d}\n' \
    "$(json_escape "$name")" \
    "$(json_escape "$command")" \
    "$status" \
    "$(json_escape "$log")" \
    "$code" \
    "$((ended - started))" >> "$results"
}

export TETRA_VERIFY_FREE_DISK_GIB="${TETRA_VERIFY_FREE_DISK_GIB:-3}"
run_step "toon-tests" bash scripts/dev/verify run native_toon native_numbers \
  --fresh --budget=900s
run_step "json-tests" bash scripts/dev/verify run native_obligations --fresh --budget=1800s

head_sha="${ASSURANCE_GIT_HEAD:-$(git rev-parse HEAD)}"
source_name="${ASSURANCE_SOURCE:-local}"
github_run_id="${GITHUB_RUN_ID:-}"
manifest=testdata/toon/v3.3.0/FIXTURES.sha256
status=pass
[[ "$failed" -eq 0 ]] || status=fail
jq -s --arg status "$status" --arg head "$head_sha" --arg source "$source_name" \
  --arg profile "$profile" --arg run "$github_run_id" --arg os "$(uname -s)" \
  --arg arch "$(uname -m)" --arg manifest "$(sha256sum "$manifest" | cut -d ' ' -f 1)" \
  '{schema: "tetra.json-toon-assurance.v1", status: $status, repo_head: $head, source: $source,
    profile: $profile, github_run_id: $run, runner_os: $os, runner_arch: $arch,
    fixtures_manifest_sha256: $manifest, results: .}' "$results" > "$report"

{
  echo "# JSON/TOON Assurance"
  echo
  echo "- profile: \`$profile\`"
  echo "- repository_head: \`$head_sha\`"
  echo "- result: \`$([[ "$failed" -eq 0 ]] && echo pass || echo fail)\`"
  echo "- evidence: \`report.json\`"
} > "$summary"

if [[ "$failed" -ne 0 ]]; then
  echo "JSON/TOON assurance failed ($failed failing gates); artifacts: $out_dir" >&2
  exit 1
fi
echo "OK JSON/TOON assurance: $report"
