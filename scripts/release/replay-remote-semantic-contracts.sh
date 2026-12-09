#!/usr/bin/env bash
set -euo pipefail

root=""
out=""
while (($#)); do
  case "$1" in
    --root)
      root="${2:?missing --root value}"
      shift 2
      ;;
    --out)
      out="${2:?missing --out value}"
      shift 2
      ;;
    *)
      printf 'unknown argument: %s\n' "$1" >&2
      exit 2
      ;;
  esac
done

if [[ -z "$root" || -z "$out" ]]; then
  printf 'usage: %s --root ROOT --out OUT\n' "$0" >&2
  exit 2
fi

exec go run -buildvcs=false ./tools/cmd/repo p74-dual-conformance \
  --root "$root" \
  --out "$out"
