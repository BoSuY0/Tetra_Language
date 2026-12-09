#!/usr/bin/env bash
set -euo pipefail

# Fixed assurance budgets: pr:2s, nightly:5m, release:30s.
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
  pr) fuzztime="2s" ;;
  nightly) fuzztime="5m" ;;
  release) fuzztime="30s" ;;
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

run_step "strict-json-tests" go test ./internal/strictjson -count=1
run_step "toon-tests" go test ./internal/toon -count=1
run_step "json-runtime-tests" go test ./compiler/runtime/jsonrt -count=1
run_step "integration-tests" go test ./internal/outputformat ./tools/internal/reportdecode -count=1
run_step "fuzz-strict-json" go test ./internal/strictjson -run '^$' \
  -fuzz=FuzzStrictJSONValidate "-fuzztime=$fuzztime" -parallel=1
run_step "fuzz-json-view" go test ./compiler/runtime/jsonrt -run '^$' \
  -fuzz=FuzzParseValueView "-fuzztime=$fuzztime" -parallel=1
run_step "fuzz-toon-decode" go test ./internal/toon -run '^$' \
  -fuzz=FuzzConvertTOONToJSON "-fuzztime=$fuzztime" -parallel=1
run_step "fuzz-toon-ordered" go test ./internal/toon -run '^$' \
  -fuzz=FuzzOrderedJSONParser "-fuzztime=$fuzztime" -parallel=1
run_step "fuzz-json-string" go test ./compiler/runtime/jsonrt -run '^$' \
  -fuzz=FuzzAppendStringProducesValidJSON "-fuzztime=$fuzztime" -parallel=1

head_sha="${ASSURANCE_GIT_HEAD:-$(git rev-parse HEAD)}"
source_name="${ASSURANCE_SOURCE:-local}"
github_run_id="${GITHUB_RUN_ID:-}"
if ! go run ./tools/cmd/repo validate-toon-v33-conformance \
  --write-live \
  --report "$report" \
  --results "$results" \
  --current-git-head "$head_sha" \
  --source "$source_name" \
  --profile "$profile" \
  --github-run-id "$github_run_id"; then
  failed=$((failed + 1))
fi

{
  echo "# JSON/TOON Assurance"
  echo
  echo "- profile: \`$profile\`"
  echo "- repository_head: \`$head_sha\`"
  echo "- fuzztime: \`$fuzztime\`"
  echo "- result: \`$([[ "$failed" -eq 0 ]] && echo pass || echo fail)\`"
  echo "- evidence: \`report.json\`"
} > "$summary"

if [[ "$failed" -ne 0 ]]; then
  echo "JSON/TOON assurance failed ($failed failing gates); artifacts: $out_dir" >&2
  exit 1
fi
echo "OK JSON/TOON assurance: $report"
