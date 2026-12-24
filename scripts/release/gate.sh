#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/gate.sh [--report-dir .cache/DIR]
       bash scripts/release/gate.sh --phase9 [--candidate] [--report-dir DIR]
       bash scripts/release/gate.sh --external-evidence [--report-dir DIR]

The default requires a clean Linux x86-64 v1.0.0 checkout. It checks the
installed portfolio and all local Actor capabilities in under 15 minutes.
--phase9 runs just the installed portfolio checks.
--external-evidence runs the complete suite and the reviewed sign-off workflow.
USAGE
}

case "${1:-}" in
  --phase9)
    shift
    exec timeout --kill-after=5s 895s bash "$script_dir/portfolio/phase9-local.sh" "$@"
    ;;
  --external-evidence) shift ;;
  -h | --help) usage; exit 0 ;;
  *)
    exec timeout --kill-after=5s 895s bash \
      "$script_dir/native-actor-platform-linux-x64-gate.sh" --local-release "$@"
    ;;
esac

version=v1.0.0
report=.cache/release-evidence-$(date -u +%Y%m%d-%H%M%S)
if [[ ${1:-} == --report-dir && -n ${2:-} ]]; then
  report=$2
  shift 2
fi
if [[ $# != 0 ]]; then
  usage >&2
  exit 2
fi
[[ $report != -* ]] || report=./$report
if [[ -L $report || -e $report ]] && [[ ! -d $report || -L $report || -n $(ls -A -- "$report") ]]
then
  echo "release gate: the report directory must be new or empty: $report" >&2
  exit 2
fi
artifacts=$report/artifacts
mkdir -p -- "$report/logs" "$artifacts"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
started=$(date -u +%Y-%m-%dT%H:%M:%SZ)
failed=0
: >"$work/steps.jsonl"

run_step() {
  local name=$1 id slug log start code=0
  shift
  id=$(printf '%02d' "$(($(wc -l <"$work/steps.jsonl") + 1))")
  slug=$(tr '[:upper:]' '[:lower:]' <<<"$name" | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//')
  log=logs/$id-$slug.log
  printf '== [%s] %s ==\n' "$id" "$name"
  start=$SECONDS
  # A step runs in its own shell, so that a failed command inside a function ends the step.
  set +e
  (set -e; "$@") >"$report/$log" 2>&1
  code=$?
  set -e
  jq -cn --arg name "$name" --arg command "$*" --arg log "$log" --argjson code "$code" \
    --argjson seconds "$((SECONDS - start))" \
    '{name: $name, status: (if $code == 0 then "pass" else "fail" end),
      duration_seconds: $seconds, exit_code: $code, command: $command, log: $log}' \
    >>"$work/steps.jsonl"
  if ((code)); then
    failed=$((failed + 1))
    printf '   fail (%ss), exit %s\n' "$((SECONDS - start))" "$code" >&2
    tail -n 60 -- "$report/$log" >&2
  else
    printf '   pass (%ss)\n' "$((SECONDS - start))"
  fi
}

finish() {
  local status=pass
  ((failed == 0)) || status=blocked
  jq -s --arg status "$status" --arg version "$version" --arg started "$started" \
    --arg ended "$(date -u +%Y-%m-%dT%H:%M:%SZ)" --arg commit "$(git rev-parse HEAD)" \
    '{schema: "tetra.release.gate-report.v2", status: $status, release_version: $version,
      commit: $commit, started_at: $started, ended_at: $ended, step_count: length,
      failed_count: (map(select(.exit_code != 0)) | length), steps: .}' \
    "$work/steps.jsonl" >"$report/summary.json"
  jq -r '"# Tetra \(.release_version) release gate\n",
    "- status: `\(.status)`", "- commit: `\(.commit)`", "- started_at: `\(.started_at)`",
    "- ended_at: `\(.ended_at)`", "- failed: `\(.failed_count)` of `\(.step_count)`",
    "\n## Steps\n",
    (.steps[] | "- `\(.name)`: `\(.status)` in \(.duration_seconds)s ([log](\(.log)))")' \
    "$report/summary.json" >"$report/summary.md"
  (cd -- "$report" && find . -type f ! -name artifact-hashes.txt -print0 | sort -z |
    xargs -0 sha256sum -- >artifact-hashes.txt)
  printf 'release gate: %s, summary: %s\n' "$status" "$report/summary.md"
  [[ $status == pass ]]
}

check_version() {
  [[ $(./tetra version) == "$version" && $(./t version) == "$version" ]]
}

generated_state() {
  git status --porcelain --untracked-files=no -- docs/generated docs/baselines
  git diff --binary -- docs/generated docs/baselines
}

check_generated() {
  generated_state >"$work/generated.after"
  diff -u -- "$work/generated.before" "$work/generated.after"
}

check_targets() {
  ./tetra targets --format=json >"$artifacts/targets.json"
  jq -e '(.supported | index("linux-x64")) and (.targets | length > 0) and
    (.targets | map(.triple) | length == (unique | length))' "$artifacts/targets.json"
}

check_doctor() {
  ./tetra doctor --format=json >"$artifacts/doctor.json"
  jq -e '.status == "pass" and all(.checks[]; .status == "pass")' "$artifacts/doctor.json"
}

check_examples() {
  ./tetra test --report=json examples >"$artifacts/tetra-test-report.json"
  jq -e '.total > 0 and .failed == 0 and .passed == .total' "$artifacts/tetra-test-report.json"
}

check_smoke_list() {
  local source
  ./tetra smoke --list --format=json >"$artifacts/smoke-list.json"
  jq -e '.total > 0 and (.cases | length) == .total' "$artifacts/smoke-list.json"
  while IFS= read -r source; do
    [[ -f $source ]] || { echo "missing smoke source: $source" >&2; return 1; }
  done < <(jq -r '.cases[].src_path' "$artifacts/smoke-list.json")
}

check_smoke() {
  local target=$1 run=$2 file=$artifacts/$1-smoke-run-$2.json
  ./tetra smoke --target "$target" "--run=$run" --report "$file"
  jq -e --arg target "$target" --argjson run "$run" \
    '.target == $target and .total > 0 and .failed == 0 and .passed == .total and
     (.cases | length) == .total and all(.cases[]; .pass and .ran == $run)' "$file"
}

check_signoff() {
  local signoff=${TETRA_SECURITY_REVIEW_SIGNOFF:-}
  if [[ -z $signoff ]]; then
    echo 'Set TETRA_SECURITY_REVIEW_SIGNOFF to the reviewed sign-off. Create one with' >&2
    echo 'bash scripts/release/security-review.sh --write-template FILE' >&2
    return 1
  fi
  [[ $signoff != -* ]] || signoff=./$signoff
  bash scripts/release/security-review.sh --signoff "$signoff"
  cp -- "$signoff" "$artifacts/security-review.md"
  (cd -- "$report" && sha256sum artifacts/security-review.md >artifacts/security-review.md.sha256)
}

check_handoff() {
  local code=0
  grep -En 'TODO|TBD|<[-A-Za-z0-9_ ./:]+>' docs/release/v1_0/v1_0_final_handoff.md \
    "$artifacts/security-review.md" || code=$?
  [[ $code == 1 ]]
}

generated_state >"$work/generated.before"
run_step 'bootstrap' bash scripts/dev/bootstrap.sh
run_step 'version' check_version
if ((failed)); then
  finish
  exit 1
fi
run_step 'complete test suite' bash scripts/dev/verify full
run_step 'targets' check_targets
run_step 'doctor' check_doctor
run_step 'example tests' check_examples
run_step 'smoke list' check_smoke_list
run_step 'smoke linux-x64' check_smoke linux-x64 true
for target in macos-x64 windows-x64 wasm32-wasi wasm32-web; do
  run_step "build-only smoke $target" check_smoke "$target" false
done
run_step 'WASI runner' bash scripts/release/wasi-smoke.sh --report "$artifacts/wasi-smoke.json"
run_step 'web runtime in a browser' bash scripts/release/web-smoke.sh \
  --report "$artifacts/web-ui-smoke.json"
run_step 'security review sign-off' check_signoff
run_step 'handoff placeholders' check_handoff
run_step 'API difference' bash scripts/release/api-diff.sh --report-dir "$artifacts/api-diff" \
  --baseline docs/baselines/api-diff-baseline.v1alpha1.json --enforce no-change
run_step 'binary size' bash scripts/release/binary-size.sh \
  --report "$artifacts/binary-size-thresholds.json"
run_step 'reproducible build' bash scripts/release/reproducible-build.sh \
  --report "$artifacts/reproducible-build.json"
run_step 'generated files unchanged' check_generated
finish
