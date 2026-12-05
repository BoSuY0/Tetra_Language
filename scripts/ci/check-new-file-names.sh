#!/usr/bin/env bash
set -euo pipefail

case $# in
  0) diff_args=(--cached HEAD) ;;
  2)
    base="$(git rev-parse --verify --end-of-options "$1^{tree}")"
    head="$(git rev-parse --verify --end-of-options "$2^{tree}")"
    diff_args=("$base" "$head")
    ;;
  *)
    echo "Usage: bash scripts/ci/check-new-file-names.sh [base head]" >&2
    exit 2
    ;;
esac

versioned_go='_v[0-9]+(_[[:alnum:]_]+)?[.]go$'
roadmap='^(validate-.*-roadmap-v|product_orchestration_v)[0-9].*[.]py$'
git diff --no-renames --diff-filter=A --name-only -z "${diff_args[@]}" -- | (
  failed=0
  while IFS= read -r -d '' path; do
    name="${path##*/}"
    if [[ "$name" =~ $versioned_go || "$name" =~ $roadmap ]]; then
      printf 'Use an existing file or an unversioned name: %q\n' "$path" >&2
      failed=1
    fi
  done
  exit "$failed"
)
