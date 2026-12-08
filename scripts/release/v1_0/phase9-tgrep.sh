#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 3 ]]; then
    echo 'Usage: bash scripts/release/v1_0/phase9-tgrep.sh COMPILER ENTRY FRESH_REPORT_DIR' >&2
    exit 2
fi
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../../.." && pwd)
compiler=$(realpath -- "$1")
entry=$(realpath -- "$2")
mkdir -- "$3"
work=$(realpath -- "$3")
mkdir -p "$work/tree/a" "$work/tree/b/nested"
printf 'There is a match here.\n' >"$work/tree/a/match"
printf 'This file is empty of results.\n' >"$work/tree/b/miss"
head -c 65535 /dev/zero >"$work/tree/b/nested/boundary"
printf 'match' >>"$work/tree/b/nested/boundary"
ln -s -- ../a "$work/tree/b/alias"
mkfifo "$work/tree/pipe"
printf '%s\n' "$work/tree/a/match" "$work/tree/b/nested/boundary" >"$work/expected.txt"

options=(--target linux-x64 --memory-runtime-v2 --runtime builtin
    --actor-workers 3 --actor-limit 3)
cc -O2 -Wall -Wextra -Werror "$repo/scripts/tests/fixtures/resume-evidence.c" -o "$work/run"
"$compiler" build "${options[@]}" -O2 -g -o "$work/tgrep" "$entry"
gdb -nx -q -batch -se "$work/tgrep" -s "$work/tgrep.debug" \
    -ex 'info line examples.portfolio.tgrep.main.search_blocks' >"$work/gdb.log" 2>&1
grep -Fq 'starts at address' "$work/gdb.log"
timeout -k 2s 20s "$work/run" "$work/tgrep" match "$work/tree" | sort >"$work/actual.txt"
diff -u "$work/expected.txt" "$work/actual.txt"
status=0
timeout -k 2s 20s "$work/run" "$work/tgrep" absent "$work/tree" >"$work/no-match.txt" ||
    status=$?
[[ $status == 1 && ! -s $work/no-match.txt ]]
status=0
timeout -k 2s 20s "$work/run" "$work/tgrep" "" "$work/tree" >"$work/usage.txt" 2>&1 ||
    status=$?
[[ $status == 2 ]]
grep -Fxq 'usage: tgrep PATTERN DIRECTORY' "$work/usage.txt"

"$compiler" build "${options[@]}" -O0 -o "$work/tgrep-baseline" "$entry"
head -c 8388608 /dev/zero >"$work/tree/a/throughput"
printf 'match' >>"$work/tree/a/throughput"
for binary in tgrep-baseline tgrep; do
    { time -p timeout -k 2s 20s "$work/run" "$work/$binary" match "$work/tree" \
        >"$work/$binary-matches.txt"; } 2>"$work/$binary-time.txt"
done
diff -u <(sort "$work/tgrep-baseline-matches.txt") <(sort "$work/tgrep-matches.txt")
printf '%s\n' 'tgrep search, cross-block match, exit statuses, and GDB source line passed.'
