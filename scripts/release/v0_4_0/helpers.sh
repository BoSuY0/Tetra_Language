#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_4_0/helpers.sh

json_escape() {
  local s="${1-}"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  printf '%s' "$s"
}

write_blocked_summary() {
  local step_name="$1"
  local command="$2"
  local reason="$3"
  local duration_seconds="$4"
  local exit_code="$5"
  local log_rel="$6"
  local ended_at
  local step_md
  ended_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf -v step_md -- \
    '- `%s`: `fail` in %ss, exit `%s`, command `%s` ([%s](%s))' \
    "$step_name" \
    "$duration_seconds" \
    "$exit_code" \
    "$command" \
    "$log_rel" \
    "$log_rel"

  cat > "$report_dir/summary.md" << SUMMARY
# Tetra $release_version Release Gate Report

- status: \`blocked\`
- release_version: \`$release_version\`
- release_artifact: \`$release_artifact\`
- release_gate_command: \`$release_gate_command\`
- started_at: \`$started_at\`
- ended_at: \`$ended_at\`
- step_count: \`1\`
- failed_count: \`1\`
- report_dir: \`$report_dir\`

## Steps

$step_md

## Blocker

$reason
SUMMARY

  cat > "$report_dir/summary.json" << JSON
{
  "status": "blocked",
  "release_version": "$(json_escape "$release_version")",
  "release_artifact": "$(json_escape "$release_artifact")",
  "release_gate_command": "$(json_escape "$release_gate_command")",
  "started_at": "$(json_escape "$started_at")",
  "ended_at": "$(json_escape "$ended_at")",
  "step_count": 1,
  "failed_count": 1,
  "report_dir": "$(json_escape "$report_dir")",
  "steps": [
    {
      "name": "$(json_escape "$step_name")",
      "status": "fail",
      "duration_seconds": $duration_seconds,
      "exit_code": $exit_code,
      "command": "$(json_escape "$command")",
      "log": "$(json_escape "$log_rel")"
    }
  ]
}
JSON
}

validate_blocked_summary() {
  go run ./tools/cmd/repo validate-release-gate-summary \
    --summary "$report_dir/summary.json" \
    --report-dir "$report_dir" \
    --expected-version "$release_version" \
    --expected-artifact "$release_artifact" \
    --expected-command "$release_gate_command"
}

write_blocked_release_state() {
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=json \
    --report-dir "$report_dir" > "$report_dir/artifacts/release-state.json" || true
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=text \
    --report-dir "$report_dir" > "$report_dir/artifacts/release-state.txt" || true
}

write_blocked_readiness_blockers() {
  local log_rel="$1"
  local detail
  detail="$(cat "$report_dir/$log_rel" 2> /dev/null || true)"
  cat > "$report_dir/artifacts/readiness-blockers.json" << JSON
{
  "schema": "tetra.release.v0_4_0.readiness-blockers.v1",
  "release_version": "$(json_escape "$release_version")",
  "artifact": "readiness-blockers.json",
  "source_log": "$(json_escape "$log_rel")",
  "blockers": [
    {
      "id": "readiness-preflight",
      "status": "blocked",
      "summary": "v0.4.0 readiness preflight failed",
      "detail": "$(json_escape "$detail")"
    }
  ]
}
JSON
  go run ./tools/cmd/repo validate-v0-4-readiness-blockers \
    --artifact "$report_dir/artifacts/readiness-blockers.json" \
    --report-dir "$report_dir" \
    --expected-version "$release_version"
}

write_blocked_residual_risks() {
  local log_rel="$1"
  local readiness_summary
  readiness_summary="v0.4.0 readiness preflight failed; production release "
  readiness_summary+="evidence cannot be collected until manifest, feature, "
  readiness_summary+="target, and scope-decision blockers are resolved."
  cat > "$report_dir/artifacts/residual-risks.json" << JSON
{
  "schema": "tetra.release.residual-risks.v1",
  "release_version": "$(json_escape "$release_version")",
  "artifact": "residual-risks.json",
  "risks": [
    {
      "id": "v0.4.0-readiness-preflight",
      "severity": "critical",
      "owner": "release-owner",
      "status": "blocked",
      "summary": "$(json_escape "$readiness_summary")",
      "evidence": "$(json_escape "$log_rel")"
    }
  ]
}
JSON
  go run ./tools/cmd/repo validate-residual-risks \
    --artifact "$report_dir/artifacts/residual-risks.json" \
    --expected-version "$release_version"
}

write_blocked_artifact_hashes() {
  go run ./tools/cmd/repo validate-artifact-hashes \
    --write \
    --root "$report_dir" \
    --out "$report_dir/artifact-hashes.json"
  go run ./tools/cmd/repo validate-artifact-hashes \
    --manifest "$report_dir/artifact-hashes.json"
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
  local step_format
  local step_json_format

  step_format='- `%s`: `%s` in %ss, exit `%s`, command `%s` ([%s](%s))\n'
  step_json_format='{"name":"%s","status":"%s","duration_seconds":%s,'
  step_json_format+='"exit_code":%s,"command":"%s","log":"%s"}\n'

  printf -- "$step_format" \
    "$name" \
    "$status" \
    "$seconds" \
    "$exit_code" \
    "$command" \
    "$log_rel" \
    "$log_rel" >> "$steps_md"
  printf "$step_json_format" \
    "$(json_escape "$name")" \
    "$(json_escape "$status")" \
    "$seconds" \
    "$exit_code" \
    "$(json_escape "$command")" \
    "$(json_escape "$log_rel")" >> "$steps_jsonl"
}

record_known_step() {
  local name="$1"
  local status="$2"
  local seconds="$3"
  local exit_code="$4"
  local log_rel="$5"
  local command="$6"
  step_count=$((step_count + 1))
  if [[ "$status" == "fail" ]]; then
    failed_count=$((failed_count + 1))
  fi
  record_step "$name" "$status" "$seconds" "$exit_code" "$log_rel" "$command"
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

  start_s="$(date +%s)"
  if "$@" > "$log_path" 2>&1; then
    end_s="$(date +%s)"
    record_step "$name" "pass" "$((end_s - start_s))" 0 "$log_rel" "$command"
    printf 'release_v0_4_0_gate: pass: %s\n' "$name"
  else
    local rc="$?"
    end_s="$(date +%s)"
    record_step "$name" "fail" "$((end_s - start_s))" "$rc" "$log_rel" "$command"
    failed_count=$((failed_count + 1))
    printf 'release_v0_4_0_gate: fail: %s (exit %s)\n' "$name" "$rc" >&2
    tail -n 60 "$log_path" >&2 || true
  fi
}

write_final_summary() {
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
    cat "$steps_md"
  } > "$report_dir/summary.md"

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
    ' "$steps_jsonl"
    echo '  ]'
    echo "}"
  } > "$report_dir/summary.json"
}

validate_final_summary() {
  go run ./tools/cmd/repo validate-release-gate-summary \
    --summary "$report_dir/summary.json" \
    --report-dir "$report_dir" \
    --expected-version "$release_version" \
    --expected-artifact "$release_artifact" \
    --expected-command "$release_gate_command"
}

write_security_review_hash() {
  local review_path="$report_dir/artifacts/security-review.md"
  local detached_hash_path="$report_dir/artifacts/security-review.md.sha256"
  if [[ ! -f "$review_path" ]]; then
    echo "release_v0_4_0_gate: cannot hash missing security review: $review_path" >&2
    return 1
  fi
  if command -v sha256sum > /dev/null 2>&1; then
    sha256sum "$review_path" |
      awk '{print "sha256:" $1 "  artifacts/security-review.md"}' \
        > "$detached_hash_path"
  else
    shasum -a 256 "$review_path" |
      awk '{print "sha256:" $1 "  artifacts/security-review.md"}' \
        > "$detached_hash_path"
  fi
}

write_artifact_hashes() {
  go run ./tools/cmd/repo validate-artifact-hashes \
    --write \
    --root "$report_dir" \
    --out "$report_dir/artifact-hashes.json"
  go run ./tools/cmd/repo validate-artifact-hashes \
    --manifest "$report_dir/artifact-hashes.json"
}
