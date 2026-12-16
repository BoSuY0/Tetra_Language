#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "run" ]]; then
  shift
  [[ "${1:-}" == "./tools/cmd/repo" ]] || exit 2
  shift
  tool="${1:-}"
  shift || true
  case "$tool" in
    gen-manifest)
      out=""
      while [[ $# -gt 0 ]]; do
        case "$1" in
          -o)
            out="$2"
            shift 2
            ;;
          *)
            shift
            ;;
        esac
      done
      mkdir -p "$(dirname "$out")"
      printf '{}\n' >"$out"
      ;;
    gen-docs)
      printf '# API Docs\n'
      ;;
    validate-release-state)
      format="text"
      report_dir=""
      while [[ $# -gt 0 ]]; do
        case "$1" in
          --format=*)
            format="${1#--format=}"
            shift
            ;;
          --format)
            format="$2"
            shift 2
            ;;
          --report-dir)
            report_dir="$2"
            shift 2
            ;;
          *)
            shift
            ;;
        esac
      done
      summary="$report_dir/summary.json"
      if [[ ! -s "$summary" ]]; then
        echo "validate-release-state: missing current summary $summary" >&2
        exit 1
      fi
      status="$(sed -n 's/.*"status": "\([^"]*\)".*/\1/p' "$summary" | head -n 1)"
      step_count="$(sed -n 's/.*"step_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
      failed_count="$(sed -n 's/.*"failed_count": \([0-9][0-9]*\).*/\1/p' "$summary" | head -n 1)"
      if [[ "$format" == "json" ]]; then
        printf '{"schema":"tetra.release-state.v1alpha1","status":"pass",'
        printf '"last_gate_evidence":{"status":"%s","step_count":%s,"failed_count":%s}}\n' \
          "$status" "$step_count" "$failed_count"
      else
        printf 'status: pass\nlast gate evidence: %s (%s failed of %s steps)\n' \
          "$status" "$failed_count" "$step_count"
      fi
      ;;
    validate-artifact-hashes)
      out=""
      root=""
      while [[ $# -gt 0 ]]; do
        case "$1" in
          --root)
            root="$2"
            shift 2
            ;;
          --out)
            out="$2"
            shift 2
            ;;
          *)
            shift
            ;;
        esac
      done
      if [[ -n "$out" ]]; then
        if [[ -z "$root" ]]; then
          root="$(dirname "$out")"
        fi
        mkdir -p "$(dirname "$out")"
        {
          printf '{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":['
          first="true"
          while IFS= read -r file; do
            rel="${file#"$root"/}"
            if [[ "$rel" == "artifact-hashes.json" ]]; then
              continue
            fi
            if [[ "$first" == "true" ]]; then
              first="false"
            else
              printf ','
            fi
            size="$(wc -c <"$file" | tr -d ' ')"
            digest="$(sha256sum <"$file")"
            printf '{"path":"%s","sha256":"sha256:%s","size":%s}' "$rel" "${digest%% *}" "$size"
          done < <(find "$root" -type f | sort)
          printf ']}\n'
        } >"$out"
      fi
      ;;
  esac
fi
exit 0
