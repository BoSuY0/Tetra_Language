#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/dev/fuzz-nightly/reporting.sh
# Reporting and inventory helpers for scripts/dev/fuzz-nightly.sh.

json_escape() {
  local s="${1-}"
  local LC_ALL=C
  local out=""
  local c
  local escaped
  local i
  for ((i = 0; i < ${#s}; i++)); do
    c="${s:i:1}"
    case "$c" in
      $'\\') out+="\\\\" ;;
      $'"') out+="\\\"" ;;
      $'\b') out+="\\b" ;;
      $'\f') out+="\\f" ;;
      $'\n') out+="\\n" ;;
      $'\r') out+="\\r" ;;
      $'\t') out+="\\t" ;;
      *)
        if [[ "$c" < $' ' ]]; then
          printf -v escaped "\\u%04x" "'$c"
          out+="$escaped"
        else
          out+="$c"
        fi
        ;;
    esac
  done
  printf "%s" "$out"
}

record_step_json() {
  local name="$1"
  local status="$2"
  local seconds="$3"
  local exit_code="$4"
  local command="$5"
  local log_rel="$6"

  printf '{"name":"%s","status":"%s","duration_seconds":%s,"exit_code":%s,"command":"%s","log":"%s"}\n' \
    "$(json_escape "$name")" \
    "$(json_escape "$status")" \
    "$seconds" \
    "$exit_code" \
    "$(json_escape "$command")" \
    "$(json_escape "$log_rel")" >> "$tmp_dir/steps.jsonl"
}

fuzz_inventory_roots=(
  "cli/cmd/tetra/testdata/fuzz"
  "compiler/frontend/syntax/testdata/fuzz"
  "compiler/runtime/httprt/testdata/fuzz"
  "compiler/runtime/jsonrt/testdata/fuzz"
  "compiler/link/linker/linkcore/testdata/fuzz"
  "compiler/runtime/pgrt/testdata/fuzz"
  "compiler/tests/fuzz/testdata/fuzz"
  "tools/internal/repocmd/validate-manifest/testdata/fuzz"
)

count_fuzz_file() {
  local file="$1"
  local base="${file##*/}"

  if [[ "$base" == .* || "$base" == *~ ]]; then
    return 1
  fi
  return 0
}

write_crasher_inventory_json() {
  local roots_count=0
  local existing_roots_count=0
  local targets_count=0
  local corpus_files_count=0
  local crasher_files_count=0
  local total_files_count=0
  local root

  : > "$tmp_dir/inventory-roots.jsonl"

  for root in "${fuzz_inventory_roots[@]}"; do
    roots_count=$((roots_count + 1))
    local root_exists=false
    local root_targets=0
    local root_corpus_files=0
    local root_crasher_files=0
    local root_total_files=0
    local target

    if [[ -d "$root" ]]; then
      root_exists=true
      existing_roots_count=$((existing_roots_count + 1))
      while IFS= read -r target; do
        root_targets=$((root_targets + 1))
        targets_count=$((targets_count + 1))
        local file
        while IFS= read -r file; do
          if ! count_fuzz_file "$file"; then
            continue
          fi
          root_total_files=$((root_total_files + 1))
          total_files_count=$((total_files_count + 1))
          if [[ "$file" == */crashers/* || "${file##*/}" == crasher* ]]; then
            root_crasher_files=$((root_crasher_files + 1))
            crasher_files_count=$((crasher_files_count + 1))
          else
            root_corpus_files=$((root_corpus_files + 1))
            corpus_files_count=$((corpus_files_count + 1))
          fi
        done < <(find -H "$target" -type f -print | LC_ALL=C sort)
      done < <(find -H "$root" -mindepth 1 -maxdepth 1 -type d -print | LC_ALL=C sort)
    fi

    printf '{"root":"%s","exists":%s,"targets":%s,"corpus_files":%s,"crasher_files":%s,"total_files":%s}\n' \
      "$(json_escape "$root")" \
      "$root_exists" \
      "$root_targets" \
      "$root_corpus_files" \
      "$root_crasher_files" \
      "$root_total_files" >> "$tmp_dir/inventory-roots.jsonl"
  done

  {
    echo "{"
    echo '  "schema_version": 1,'
    echo '  "kind": "go-testdata-fuzz-inventory",'
    echo '  "scanned_roots": ['
    awk 'NR > 1 { printf ",\n" } { printf "    %s", $0 } END { if (NR > 0) printf "\n" }' "$tmp_dir/inventory-roots.jsonl"
    echo '  ],'
    echo '  "counts": {'
    printf '    "roots": %s,\n' "$roots_count"
    printf '    "existing_roots": %s,\n' "$existing_roots_count"
    printf '    "targets": %s,\n' "$targets_count"
    printf '    "corpus_files": %s,\n' "$corpus_files_count"
    printf '    "crasher_files": %s,\n' "$crasher_files_count"
    printf '    "total_files": %s\n' "$total_files_count"
    echo '  }'
    echo "}"
  } > "$crasher_inventory"
}

write_summary_json() {
  local status="$1"
  local exit_code="$2"
  local ended_at
  local ended_s
  ended_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  ended_s="$(date +%s)"

  {
    echo "{"
    printf '  "mode": "%s",\n' "$([[ "$short" == true ]] && echo short || echo nightly)"
    printf '  "status": "%s",\n' "$(json_escape "$status")"
    printf '  "exit_code": %s,\n' "$exit_code"
    printf '  "duration_seconds": %s,\n' "$((ended_s - started_s))"
    printf '  "started_at": "%s",\n' "$(json_escape "$started_at")"
    printf '  "ended_at": "%s",\n' "$(json_escape "$ended_at")"
    printf '  "fuzztime": "%s",\n' "$(json_escape "$fuzztime")"
    printf '  "step_count": %s,\n' "$step_count"
    printf '  "failed_count": %s,\n' "$failed_count"
    echo '  "artifacts": {'
    printf '    "summary_md": "%s",\n' "$(json_escape "$summary")"
    printf '    "summary_json": "%s",\n' "$(json_escape "$summary_json")"
    printf '    "crasher_inventory_json": "%s",\n' "$(json_escape "$crasher_inventory")"
    printf '    "logs_dir": "%s",\n' "$(json_escape "$logs_dir")"
    printf '    "unstable_seed_log": "%s",\n' "$(json_escape "$unstable_seeds")"
    printf '    "crasher_archive_path": "%s"\n' "$(json_escape "<package>/testdata/fuzz/<FuzzName>/")"
    echo '  },'
    echo '  "steps": ['
    awk 'NR > 1 { printf ",\n" } { printf "    %s", $0 } END { if (NR > 0) printf "\n" }' "$tmp_dir/steps.jsonl"
    echo '  ]'
    echo "}"
  } > "$summary_json"
}
