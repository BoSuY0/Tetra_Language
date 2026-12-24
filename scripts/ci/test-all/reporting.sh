#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

start_shadow_capture() {
  shadow_capture_tool=""
  shadow_capture_audit=""
  shadow_capture_nested=""
  shadow_capture_owner_args=()
  shadow_capture_owner_go_originals=0
  local plan="${TETRA_TEST_ALL_CAPTURE_PLAN:-}"
  local plan_pin="${TETRA_TEST_ALL_CAPTURE_PLAN_SHA256:-}"
  local contract_pin="${TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256:-}"
  local audit="${TETRA_TEST_ALL_CAPTURE_AUDIT:-}"
  local audit_pin="${TETRA_TEST_ALL_CAPTURE_AUDIT_SHA256:-}"
  if [[ -n "${TETRA_TEST_ALL_CAPTURE_OWNER_ROOT:-}" ]]; then
    shadow_capture_owner_args=(
      --owner-root "$TETRA_TEST_ALL_CAPTURE_OWNER_ROOT"
      --plan "$plan" --plan-sha256 "$plan_pin" --contract-sha256 "$contract_pin"
      --candidate-sha "${TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_SHA:-}"
      --candidate-tree "${TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_TREE:-}"
      --attempt-id "${TETRA_TEST_ALL_CAPTURE_OWNER_ATTEMPT_ID:-}"
      --target "${TETRA_TEST_ALL_CAPTURE_OWNER_TARGET:-}"
    )
    if [[ "${TETRA_TEST_ALL_CAPTURE_OWNER_CANONICAL_GO_ORIGINALS:-}" == 1 ]]; then
      shadow_capture_owner_go_originals=1
      shadow_capture_owner_args+=(--canonical-go-originals)
    fi
  fi
  unset TETRA_TEST_ALL_CAPTURE_OWNER_ROOT TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_SHA \
    TETRA_TEST_ALL_CAPTURE_OWNER_CANDIDATE_TREE TETRA_TEST_ALL_CAPTURE_OWNER_ATTEMPT_ID \
    TETRA_TEST_ALL_CAPTURE_OWNER_TARGET TETRA_TEST_ALL_CAPTURE_OWNER_CANONICAL_GO_ORIGINALS
  if [[ -z "$plan$plan_pin$contract_pin$audit$audit_pin" ]]; then
    return 0
  fi
  unset TETRA_TEST_ALL_CAPTURE_PLAN TETRA_TEST_ALL_CAPTURE_PLAN_SHA256 \
    TETRA_TEST_ALL_CAPTURE_CONTRACT_SHA256 TETRA_TEST_ALL_CAPTURE_AUDIT \
    TETRA_TEST_ALL_CAPTURE_AUDIT_SHA256
  shadow_capture_audit="$audit"
  shadow_capture_tool="$tmp_dir/observe-test-all"
  if ! go build -o "$tmp_dir/repo" ./tools/cmd/repo ||
    ! printf '#!/usr/bin/env bash\nexec %q validate-test-all-summary "$@"\n' \
      "$tmp_dir/repo" > "$shadow_capture_tool" ||
    ! chmod 0700 "$shadow_capture_tool" ||
    ! "$shadow_capture_tool" capture-test-all start "$report_dir" "$mode" \
      "$plan" "$plan_pin" "$contract_pin" "$audit" "$audit_pin"; then
    echo "cannot start opted-in test-all capture" >&2
    exit 2
  fi
  if "$shadow_capture_tool" capture-test-all nested-enabled "$report_dir"; then
    shadow_capture_nested=1
  fi
}

capture_test_all_observation() {
  if [[ "$1" == finish && -n "$shadow_capture_nested" ]]; then
    local -x TETRA_TEST_ALL_NESTED_SCRATCH="$tmp_dir"
    if [[ "$shadow_capture_owner_go_originals" == 1 ]]; then
      local -x TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS=1
    fi
  fi
  if [[ -n "$shadow_capture_tool" ]] &&
    ! "$shadow_capture_tool" capture-test-all "$1" "$report_dir" "${@:2}"; then
    echo "warning: test-all capture incomplete; preserving the original step result" >&2
  fi
}

seal_closed_capture_for_owner() {
  if [[ "${#shadow_capture_owner_args[@]}" -eq 0 ]]; then
    return 0
  fi
  local closed_report
  if [[ -z "$shadow_capture_tool" ]] ||
    ! closed_report="$(realpath -- "$report_dir")" ||
    ! "$shadow_capture_tool" capture-test-all seal-originals \
      --closed-report "$closed_report" "${shadow_capture_owner_args[@]}" >&2; then
    printf 'warning: test-all owner handoff unavailable; preserving the original test result\n' >&2
  fi
}

run_captured_audit() {
  "$shadow_capture_tool" capture-test-all audit "$report_dir" \
    "$shadow_capture_audit" "$tmp_dir"
}

normalize_release_report_dir() {
  if [[ "$mode" != "full" && "$mode" != "stabilization" ]]; then
    return
  fi
  local resolved_report_dir
  resolved_report_dir="$(realpath -m -- "$report_dir")"
  case "$resolved_report_dir" in
    "$repo_root"/*)
      report_dir="${resolved_report_dir#"$repo_root"/}"
      ;;
    *)
      echo "full report directory must be inside the repository: $report_dir" >&2
      echo "choose a fresh repository-relative --report-dir" >&2
      exit 2
      ;;
  esac
}

check_report_dir_fresh() {
  local find_report_dir="$report_dir"
  if [[ "$find_report_dir" == -* ]]; then
    find_report_dir="./$find_report_dir"
  fi

  if [[ -L "$find_report_dir" ]]; then
    if [[ -d "$find_report_dir" ]]; then
      local symlink_entry
      symlink_entry="$(find -H -- "$find_report_dir" -mindepth 1 -print -quit)"
      if [[ -n "$symlink_entry" ]]; then
        echo "refusing to reuse non-empty report directory: $report_dir" >&2
        echo "choose a fresh --report-dir so stale reports cannot be reused" >&2
        exit 2
      fi
    fi
    echo "refusing to use symlink report directory: $report_dir" >&2
    echo "choose a real fresh --report-dir so reports cannot escape the selected directory" >&2
    exit 2
  fi

  if [[ (-e "$find_report_dir" || -L "$find_report_dir") && ! -d "$find_report_dir" ]]; then
    echo "refusing to use non-directory report path: $report_dir" >&2
    echo "choose a fresh --report-dir directory" >&2
    exit 2
  fi
  if [[ ! -d "$find_report_dir" ]]; then
    return 0
  fi
  local first_entry
  first_entry="$(find -H -- "$find_report_dir" -mindepth 1 -print -quit)"
  if [[ -n "$first_entry" ]]; then
    echo "refusing to reuse non-empty report directory: $report_dir" >&2
    echo "choose a fresh --report-dir so stale reports cannot be reused" >&2
    exit 2
  fi
}
json_escape() {
  local s="${1-}"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  printf '%s' "$s"
}

wants_toon_summary() {
  [[ "$report_format" == "toon" || "$report_format" == "both" ]]
}

write_summary() {
  local status="$1"
  local ended_at
  ended_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

  {
    echo "# Tetra $release_version Test Report"
    echo
    echo "- mode: \`$mode\`"
    echo "- status: \`$status\`"
    echo "- started_at: \`$started_at\`"
    echo "- ended_at: \`$ended_at\`"
    echo "- step_count: \`$step_count\`"
    echo "- failed_count: \`$failed_count\`"
    echo "- release_version: \`$release_version\`"
    echo "- release_artifact: \`$release_artifact\`"
    echo
    echo "## Steps"
    echo
    cat -- "$tmp_dir/steps.md"
  } >"$summary_md"

  {
    echo "{"
    printf '  "mode": "%s",\n' "$(json_escape "$mode")"
    printf '  "status": "%s",\n' "$(json_escape "$status")"
    printf '  "started_at": "%s",\n' "$(json_escape "$started_at")"
    printf '  "ended_at": "%s",\n' "$(json_escape "$ended_at")"
    printf '  "step_count": %s,\n' "$step_count"
    printf '  "failed_count": %s,\n' "$failed_count"
    printf '  "release_version": "%s",\n' "$(json_escape "$release_version")"
    printf '  "release_artifact": "%s",\n' "$(json_escape "$release_artifact")"
    echo '  "steps": ['
    awk '
      NR > 1 { printf ",\n" }
      { printf "    %s", $0 }
      END { if (NR > 0) printf "\n" }
    ' "$tmp_dir/steps.jsonl"
    echo '  ]'
    echo "}"
  } >"$summary_json"

  capture_test_all_observation finish
  if wants_toon_summary; then
    go run ./tools/cmd/json-to-toon --in "$summary_json" --out "$summary_toon"
  fi
  seal_closed_capture_for_owner || true
}

validate_summary() {
  local failures=0
  go run ./tools/cmd/repo validate-test-all-summary --summary "$summary_json" --report-dir \
    "$report_dir" --format=json || failures=1
  if wants_toon_summary; then
    go run ./tools/cmd/repo validate-test-all-summary --summary "$summary_toon" --report-dir \
      "$report_dir" --format=toon || failures=1
  fi
  return "$failures"
}

validate_summary_best_effort() {
  if ! validate_summary; then
    printf 'warning: summary validation failed; preserving original test failure\n' >&2
  fi
}

record_step() {
  local name="$1"
  local status="$2"
  local seconds="$3"
  local exit_code="$4"
  local log_rel="$5"
  local command="$6"

  printf -- \
    '- `%s`: `%s` in %ss, exit `%s`, command `%s` ([%s](%s))\n' \
    "$name" "$status" "$seconds" "$exit_code" "$command" \
    "$log_rel" "$log_rel" >>"$tmp_dir/steps.md"
  printf \
    '{"name":"%s","status":"%s","duration_seconds":%s,"exit_code":%s,"command":"%s","log":"%s"}\n' \
    "$(json_escape "$name")" \
    "$(json_escape "$status")" \
    "$seconds" \
    "$exit_code" \
    "$(json_escape "$command")" \
    "$(json_escape "$log_rel")" >>"$tmp_dir/steps.jsonl"
  capture_test_all_observation terminal "$name" "$exit_code" "$log_rel"
}

slugify() {
  printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//'
}

run_step() {
  local name="$1"
  shift
  step_count=$((step_count + 1))

  local step_id
  local slug
  local log_rel
  local log_path
  local command
  step_id="$(printf '%02d' "$step_count")"
  slug="$(slugify "$name")"
  log_rel="logs/${step_id}-${slug}.log"
  log_path="$report_dir/$log_rel"
  command="$*"
  if [[ "$step_count" -eq 1 ]]; then
    go_stage_log="$log_path"
  fi
  if [[ "$name" == "repo test script" ]]; then
    local -x TETRA_CI_GO_JSON=1
    if [[ -n "$shadow_capture_nested" ]]; then
      local -x TETRA_TEST_ALL_NESTED_TOOL="$shadow_capture_tool"
      local -x TETRA_TEST_ALL_NESTED_REPORT="$report_dir"
      local -x TETRA_TEST_ALL_NESTED_SCRATCH="$tmp_dir"
    else
      # Captured runs select fresh tests in test.sh itself.
      local -x TETRA_TEST_FRESH=1
      if [[ -z "$shadow_capture_tool" && -z "${TETRA_CI_NATIVE_CLI:-}" ]]; then
        local -x TETRA_TEST_ALL_SHARED_CLI_READY="$tmp_dir/shared-cli-ready"
      fi
    fi
  fi

  if [[ "$json_only" != true ]]; then
    printf '== [%s] %s ==\n' "$step_id" "$name"
  fi
  local start_s
  local end_s
  start_s="$(date +%s)"

  # As a condition, a step would run on after a failed command. The subshell stops there.
  local exit_code
  set +e
  (
    set -e
    "$@"
  ) >"$log_path" 2>&1
  exit_code="$?"
  set -e
  end_s="$(date +%s)"
  if [[ "$exit_code" -eq 0 ]]; then
    record_step "$name" "pass" "$((end_s - start_s))" 0 "$log_rel" "$command"
    if [[ "$json_only" != true ]]; then
      printf '   pass (%ss)\n' "$((end_s - start_s))"
    fi
  else
    record_step "$name" "fail" "$((end_s - start_s))" "$exit_code" "$log_rel" "$command"
    failed_count=$((failed_count + 1))
    if [[ "$json_only" != true ]]; then
      printf '   fail (%ss). Last log lines:\n' "$((end_s - start_s))" >&2
      tail -n 80 "$log_path" >&2 || true
    fi
    if [[ "$keep_going" != true ]]; then
      exit_failed_step
    fi
  fi
}

exit_failed_step() {
  write_summary "fail"
  validate_summary_best_effort
  if [[ "$json_only" == true ]]; then
    cat -- "$summary_json"
  else
    printf '\nFull report: %s\n' "$summary_md" >&2
  fi
  exit 1
}
