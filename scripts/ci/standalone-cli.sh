#!/usr/bin/env bash
set -euo pipefail

if (( $# > 2 )); then
  echo "Usage: bash scripts/ci/standalone-cli.sh [tetra-binary] [new-work-directory]" >&2
  exit 2
fi

binary="$(realpath -- "${1:-./tetra}")"
if [[ ! -x "$binary" ]]; then
  echo "standalone CLI test needs a built tetra executable: $binary" >&2
  exit 1
fi

if (( $# == 2 )); then
  mkdir -m 700 -- "$2"
  work="$2"
else
  work="$(mktemp -d "${RUNNER_TEMP:-/var/tmp}/tetra-standalone.XXXXXXXX")"
  cleanup_work() {
    rm -rf -- "$work"
  }
  trap cleanup_work EXIT
fi
work="$(realpath -- "$work")"
cd "$work"
if git rev-parse --git-dir >/dev/null 2>&1; then
  echo "standalone CLI test must run outside Git" >&2
  exit 1
fi

cp -- "$binary" ./tetra
export XDG_CACHE_HOME="$work/cache"
./tetra doctor

cat > main.t4 <<'TETRA'
module main
import lib.core.math as math

func main() -> Int:
    return math.clamp_i32(90, 1, 37)
TETRA

expect_math_result() {
  local code=0
  "$1" || code=$?
  if [[ "$code" != 37 ]]; then
    echo "$1: expected 37 from lib.core.math, got $code" >&2
    exit 1
  fi
}

./tetra build --target linux-x64 -o ./loose-math main.t4
expect_math_result ./loose-math

mkdir -p project/src
cp main.t4 project/src/main.t4
cat > project/Capsule.t4 <<'TETRA'
capsule Standalone:
    id "tetra://standalone"
    version "0.1.0"
    entry "src/main.t4"
    sources:
        src
    targets:
        linux-x64
TETRA

./tetra doctor project
./tetra build --target linux-x64 -o ./project-math project
expect_math_result ./project-math
echo "Standalone CLI: loose and capsule programs returned 37"
