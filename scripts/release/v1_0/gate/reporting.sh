#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v1_0/gate/reporting.sh

normalize_relative_dash_leading_path() {
  local path="$1"
  if [[ "$path" == -* ]]; then
    printf './%s' "$path"
  else
    printf '%s' "$path"
  fi
}

check_report_dir_fresh() {
  if [[ -L "$report_dir" && -d "$report_dir" ]]; then
    echo "release/v1_0/gate: refusing to use symlink report path: $report_dir" >&2
    echo "release/v1_0/gate: choose a fresh --report-dir directory" >&2
    exit 2
  fi
  if [[ (-e "$report_dir" || -L "$report_dir") && ! -d "$report_dir" ]]; then
    echo "release/v1_0/gate: refusing to use non-directory report path: $report_dir" >&2
    echo "release/v1_0/gate: choose a fresh --report-dir directory" >&2
    exit 2
  fi
  if [[ ! -d "$report_dir" ]]; then
    return 0
  fi
  local first_entry
  local find_report_dir="$report_dir"
  if [[ "$find_report_dir" == -* ]]; then
    find_report_dir="./$find_report_dir"
  fi
  first_entry="$(find -H "$find_report_dir" -mindepth 1 -print -quit)"
  if [[ -n "$first_entry" ]]; then
    echo "release/v1_0/gate: refusing to reuse non-empty report directory: $report_dir" >&2
    echo "release/v1_0/gate: choose a fresh --report-dir so stale reports cannot be reused" >&2
    exit 2
  fi
}

cleanup_gate_tmp() {
  rm -rf "$tmp_dir"
}

json_escape() {
  local s="${1-}"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  printf '%s' "$s"
}

slugify() {
  printf '%s' "$1" \
    | tr '[:upper:]' '[:lower:]' \
    | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//'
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
    "$name" \
    "$status" \
    "$seconds" \
    "$exit_code" \
    "$command" \
    "$log_rel" \
    "$log_rel" >> "$tmp_dir/steps.md"
  {
    printf '{"name":"%s",' "$(json_escape "$name")"
    printf '"status":"%s",' "$(json_escape "$status")"
    printf '"duration_seconds":%s,' "$seconds"
    printf '"exit_code":%s,' "$exit_code"
    printf '"command":"%s",' "$(json_escape "$command")"
    printf '"log":"%s"}\n' "$(json_escape "$log_rel")"
  } >> "$tmp_dir/steps.jsonl"
}

run_step() {
  local name="$1"
  shift
  step_count=$((step_count + 1))

  local id
  local slug
  local log_rel
  local log_path
  local command
  local start_s
  local end_s

  id="$(printf '%02d' "$step_count")"
  slug="$(slugify "$name")"
  log_rel="logs/${id}-${slug}.log"
  log_path="$report_dir/$log_rel"
  command="$*"

  printf '== [%s] %s ==\n' "$id" "$name"
  start_s="$(date +%s)"

  if "$@" > "$log_path" 2>&1; then
    end_s="$(date +%s)"
    record_step "$name" "pass" "$((end_s - start_s))" 0 "$log_rel" "$command"
    printf '   pass (%ss)\n' "$((end_s - start_s))"
  else
    local rc="$?"
    end_s="$(date +%s)"
    record_step "$name" "fail" "$((end_s - start_s))" "$rc" "$log_rel" "$command"
    failed_count=$((failed_count + 1))
    printf '   fail (%ss), exit %s\n' "$((end_s - start_s))" "$rc" >&2
    tail -n 60 "$log_path" >&2 || true
  fi
}

write_summary() {
  local status="$1"
  local ended_at
  ended_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

  {
    echo "# Tetra $release_version Release Gate Report"
    echo
    echo "- status: \`$status\`"
    echo "- release_version: \`$release_version\`"
    echo "- release_artifact: \`$release_artifact\`"
    echo "- release_gate_command: \`$release_gate_command\`"
    echo "- started_at: \`$started_at\`"
    echo "- ended_at: \`$ended_at\`"
    echo "- step_count: \`$step_count\`"
    echo "- failed_count: \`$failed_count\`"
    echo "- report_dir: \`$report_dir\`"
    echo
    echo "## Steps"
    echo
    cat "$tmp_dir/steps.md"
  } > "$summary_md"

  {
    echo "{"
    printf '  "status": "%s",\n' "$(json_escape "$status")"
    printf '  "release_version": "%s",\n' "$(json_escape "$release_version")"
    printf '  "release_artifact": "%s",\n' "$(json_escape "$release_artifact")"
    printf '  "release_gate_command": "%s",\n' "$(json_escape "$release_gate_command")"
    printf '  "started_at": "%s",\n' "$(json_escape "$started_at")"
    printf '  "ended_at": "%s",\n' "$(json_escape "$ended_at")"
    printf '  "step_count": %s,\n' "$step_count"
    printf '  "failed_count": %s,\n' "$failed_count"
    printf '  "report_dir": "%s",\n' "$(json_escape "$report_dir")"
    echo '  "steps": ['
    awk '
      NR > 1 { printf ",\n" }
      { printf "    %s", $0 }
      END { if (NR > 0) printf "\n" }
    ' "$tmp_dir/steps.jsonl"
    echo '  ]'
    echo "}"
  } > "$summary_json"
}
