set -euo pipefail

[[ "${1:-}" == run ]] || exit 0
if [[ "${2:-}" == */validate_residual_risks.go ]]; then
  exec "$real_go" "$@"
fi
[[ "${2:-}" == ./tools/cmd/repo ]] || exit 0
tool="$3"
shift 3
format=text
report_dir=""
out=""
root=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --format=*) format="${1#--format=}" ;;
    --format) format="$2"; shift ;;
    --report-dir) report_dir="$2"; shift ;;
    --out) out="$2"; shift ;;
    --root) root="$2"; shift ;;
  esac
  shift
done

case "$tool" in
  validate-release-state)
    [[ -n "$report_dir" ]] || exit 2
    if [[ "$mode" == summary || "$mode" == ci ]]; then
      summary="$report_dir/summary.json"
      status="$(sed -n 's/.*"status": "\([^"]*\)".*/\1/p' "$summary" | head -n 1)"
      step_count="$(sed -n 's/.*"step_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
      failed="$(sed -n 's/.*"failed_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
      if [[ "$format" == json ]]; then
        printf '{"status":"pass","last_gate_evidence":'
        printf '{"status":"%s","step_count":%s,"failed_count":%s}}\n' \
          "$status" "$step_count" "$failed"
      else
        printf 'status: pass\nlast gate evidence: %s (%s failed of %s steps, %s)\n' \
          "$status" "$failed" "$step_count" "$summary"
      fi
    elif [[ "$format" == json ]]; then
      printf '{"schema":"tetra.release-state.v1alpha1","status":"pass",'
      printf '"report_dir":"%s","security_review":{"status":"deferred"}}\n' "$report_dir"
    else
      printf 'status: pass\nreport_dir: %s\n' "$report_dir"
      printf 'security review evidence: deferred (%s/artifacts/security-review.md)\n' "$report_dir"
    fi
    ;;
  validate-artifact-hashes)
    [[ "$mode" != summary ]] || exit 0
    if [[ "$mode" == ci || "$mode" == final ]]; then
      count=0
      if [[ -f "$counter" ]]; then count="$(cat "$counter")"; fi
      count=$((count + 1))
      printf '%s\n' "$count" >"$counter"
      if [[ "$mode" == ci && "$count" -ge 3 ]]; then
        echo "forced CI final artifact-hashes failure" >&2
        exit 1
      elif [[ "$count" -ge 5 ]]; then
        echo "forced final artifact-hashes failure" >&2
        exit 1
      fi
    fi
    [[ -n "$out" ]] || exit 0
    mkdir -p "$(dirname "$out")"
    {
      printf '{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":['
      separator=""
      if [[ "$mode" != ci ]]; then
        while IFS= read -r file; do
          rel="${file#"$root"/}"
          rel="${rel#./}"
          [[ "$rel" != "$(basename "$out")" ]] || continue
          printf '%s{"path":"%s","sha256":"sha256:%064d","size":1}' "$separator" "$rel" 0
          separator=","
        done < <(find "$root" -type f | sort)
      fi
      printf ']}\n'
    } >"$out"
    ;;
esac
