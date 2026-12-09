#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_3_0/gate/reporting.sh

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
sha256_file() {
  local path="$1"
  if command -v sha256sum > /dev/null 2>&1; then
    sha256sum "$path" | awk '{print "sha256:" $1}'
    return
  fi
  shasum -a 256 "$path" | awk '{print "sha256:" $1}'
}
slugify() {
  printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//'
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

  local step_json_format
  step_json_format='{"name":"%s","status":"%s","duration_seconds":%s,'
  step_json_format+='"exit_code":%s,"command":"%s","log":"%s"}\n'
  printf "$step_json_format" \
    "$(json_escape "$name")" \
    "$(json_escape "$status")" \
    "$seconds" \
    "$exit_code" \
    "$(json_escape "$command")" \
    "$(json_escape "$log_rel")" >> "$tmp_dir/steps.jsonl"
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
record_failed_step() {
  local name="$1"
  local command="$2"
  local exit_code="$3"
  local message="$4"

  step_count=$((step_count + 1))

  local id
  local slug
  local log_rel
  local log_path

  id="$(printf '%02d' "$step_count")"
  slug="$(slugify "$name")"
  log_rel="logs/${id}-${slug}.log"
  log_path="$report_dir/$log_rel"

  {
    printf 'post-summary release gate failure\n'
    printf 'command: %s\n' "$command"
    printf 'exit_code: %s\n' "$exit_code"
    printf 'reason: %s\n' "$message"
  } > "$log_path"

  record_step "$name" "fail" 0 "$exit_code" "$log_rel" "$command"
  failed_count=$((failed_count + 1))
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
      NR > 1 {
        printf ",\n"
      }
      {
        printf "    %s", $0
      }
      END {
        if (NR > 0) {
          printf "\n"
        }
      }
    ' "$tmp_dir/steps.jsonl"
    echo '  ]'
    echo "}"
  } > "$summary_json"
}
validate_summary() {
  go run ./tools/cmd/repo validate-release-gate-summary \
    --summary "$summary_json" \
    --report-dir "$report_dir"
}
