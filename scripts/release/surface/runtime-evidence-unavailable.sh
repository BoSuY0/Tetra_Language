#!/usr/bin/env bash
set -euo pipefail

if (( $# == 0 || $# % 6 != 0 )); then
  printf 'expected --mode MODE --source FILE --report FILE for each obligation\n' >&2
  exit 2
fi

while (( $# > 0 )); do
  if [[ "$1" != --mode || -z "$2" || "$3" != --source || -z "$4" ||
    "$5" != --report || -z "$6" ]]; then
    printf 'expected --mode MODE --source FILE --report FILE for each obligation\n' >&2
    exit 2
  fi
  printf 'blocked: no equivalent source-bound Surface 2 runtime producer for %s\n' "$2" >&2
  printf '  source: %s\n  required report: %s\n' "$4" "$6" >&2
  shift 6
done
exit 1
