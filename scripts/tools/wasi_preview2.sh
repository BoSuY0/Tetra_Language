#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 3 ]]; then
  echo 'Usage: bash scripts/tools/wasi_preview2.sh CORE.wasm COMMAND_ADAPTER.wasm OUTPUT.wasm' >&2
  exit 2
fi

core="$1"
adapter="$2"
output="$3"
if [[ ! -f "$core" || ! -f "$adapter" || -e "$output" ]]; then
  echo 'Supply a core module, a Preview 1 command adapter, and a new output path.' >&2
  exit 2
fi

wasm-tools component new "$core" --adapt "wasi_snapshot_preview1=$adapter" -o "$output"
wasm-tools validate "$output"
