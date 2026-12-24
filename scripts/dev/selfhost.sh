#!/usr/bin/env bash
set -euo pipefail
# Verify a clean bootstrap from Tetra source. Never use a partial compiler as a fallback.
# The compiler that this script writes has its tests in the test core: see
# `bash scripts/dev/verify run group:self-check`.

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo"
args=("$@")
output=
launchers=
reference_seed=
case "$#:${1:-}" in
  0:) ;;
  2:-o)
    output=$2
    if [[ -z $output || -e $output || -L $output || ! -d $(dirname -- "$output") ]]; then
      echo "Expected a new output file in an existing directory: $output" >&2
      exit 2
    fi
    ;;
  2:--launchers)
    # For bootstrap.sh: write DIR/native, or nothing if both launchers have these bytes.
    [[ -d $2 ]] || exit 2
    launchers=$2
    ;;
  2:--reference)
    [[ -n $2 ]] || exit 2
    reference_seed=$2
    ;;
  *)
    echo "Usage: bash scripts/dev/selfhost.sh [-o NEW_FILE | --reference GO_CLI]" >&2
    exit 2
    ;;
esac
if [[ $(uname -sm) != 'Linux x86_64' ]]; then
  echo "The native compiler host is Linux x86-64." >&2
  exit 2
fi

umask 077

# The stages live for seconds, but the compiler syncs each output. Keep them in memory if this
# directory has room for them. Without room, the same steps run below .cache on the disk.
memory="${TETRA_BOOTSTRAP_RAM:-/dev/shm}"
if [[ $memory == off || -n $reference_seed ]]; then
  memory=
fi
room() { # room MIB: is this much free in the directory, and 1 GiB in the whole memory?
  local name value free=0
  { read -r _ && read -r _ _ _ free _; } < <(LC_ALL=C df -Pk -- "$memory" 2> /dev/null) || return 1
  [[ $free =~ ^[0-9]+$ ]] && (( free >= $1 * 1024 )) || return 1
  while read -r name value _; do
    [[ $name != MemAvailable: ]] || (( value >= 1048576 )) || return 1
  done < /proc/meminfo
}

# Every live directory holds a lock. The kernel drops it when all its processes end, so the
# next run can remove what a killed one left.
open_work() {
  local old
  for old in "$1"/tetra-bootstrap.????????/lock; do
    if [[ -O $old && ! -L ${old%/lock} ]]; then
      (flock -n 9 && rm -rf -- "${old%/lock}") 9< "$old" || true
    fi
  done
  work="$(mktemp -d "$1/tetra-bootstrap.XXXXXXXX")" || return 1
  exec {lock}> "$work/lock.new"
  flock "$lock"
  mv -- "$work/lock.new" "$work/lock"
  : > "$work/probe"
  chmod 700 "$work/probe"
}

work=
temporary=
stopped=
remove_work() {
  if [[ $work == */tetra-bootstrap.???????? && ! -L $work ]]; then
    rm -rf -- "$work"
  fi
}
cleanup() {
  local status=$? again=
  if [[ -n $temporary ]]; then
    rm -f -- "$temporary"
  fi
  if (( status != 0 )) && [[ -z $stopped && -n $memory && $work == "$memory"/* ]]; then
    room 64 || again=1
  fi
  remove_work
  if [[ -n $again ]]; then
    echo "bootstrap: no room left in $memory; starting again on the disk" >&2
    TETRA_BOOTSTRAP_RAM=off exec bash "$repo/scripts/dev/selfhost.sh" "${args[@]}"
  fi
}
trap cleanup EXIT
trap 'stopped=1; exit 130' INT
trap 'stopped=1; exit 143' TERM
mkdir -p "$repo/.cache"
# An execute bit has no effect on a file system that forbids programs.
if [[ -z $memory ]] || ! room 256 || ! open_work "$memory" || [[ ! -x $work/probe ]]; then
  remove_work
  open_work "$repo/.cache"
fi
mkdir "$work"/{tmp,cache,stage1,stage2,stage3,empty,units}
export TMPDIR="$work/tmp" XDG_CACHE_HOME="$work/cache"
stage0="$work/tetra-seed"
stage1="$work/stage1/tetra"
stage2="$work/stage2/tetra"
stage3="$work/stage3/tetra"

# Inspect the exact private copy that will run. Go may enter the reference
# lane explicitly, but never through an old ./tetra or a native seed override.
inspect_native() {
  LC_ALL=C readelf -WhlS -- "$1" > "$work/segments"
  if ! grep -Eq 'Machine: +Advanced Micro Devices X86-64' "$work/segments" ||
     ! grep -Eq 'Class: +ELF64' "$work/segments" ||
     ! grep -Eq 'LOAD .* R E ' "$work/segments" ||
     ! grep -Eq 'LOAD .* RW ' "$work/segments" ||
     grep -Eq 'INTERP|DYNAMIC|RWE|\.go\.buildinfo|\.gopclntab|\.note\.go\.' "$work/segments"; then
    echo "Expected a static native Linux x86-64 compiler with separate code and data." >&2
    exit 1
  fi
}

bundled_seed() {
  local assets="$repo/tetra-compiler/seed"
  local packed raw file
  {
    read -r packed file
    [[ $packed =~ ^[0-9a-f]{64}$ && $file == linux-x64.gz ]]
    read -r raw file
    [[ $raw =~ ^[0-9a-f]{64}$ && $file == linux-x64 ]]
  } < "$assets/linux-x64.sha256"
  cp -- "$assets/linux-x64.gz" "$work/linux-x64.gz"
  printf '%s  %s\n' "$packed" "$work/linux-x64.gz" | sha256sum -c --status - || {
    echo "bootstrap: compressed seed checksum mismatch" >&2
    exit 1
  }
  gzip -dc -- "$work/linux-x64.gz" > "$stage0"
  printf '%s  %s\n' "$raw" "$stage0" | sha256sum -c --status - || {
    echo "bootstrap: native seed checksum mismatch" >&2
    exit 1
  }
  chmod 700 "$stage0"
}

native() {
  timeout 30s env PATH="$work/empty" "$@"
}

unset TETRA_SELFHOST_SEED_TYPE
seed="${reference_seed:-${TETRA_STAGE0:-}}"
if [[ -n $seed ]]; then
  if [[ ! -f $seed || ! -x $seed ]]; then
    echo "Expected an executable compiler seed: $seed" >&2
    exit 2
  fi
  cp -- "$seed" "$stage0"
  chmod 700 "$stage0"
else
  bundled_seed
fi

if [[ -n $reference_seed ]]; then
  LC_ALL=C readelf -SW -- "$stage0" > "$work/reference-sections"
  if ! grep -Fq '.go.buildinfo' "$work/reference-sections"; then
    echo "Expected a Go CLI for --reference-check." >&2
    exit 2
  fi
  mkdir "$work"/{go,gotmp}
  export GOCACHE="$work/go" GOTMPDIR="$work/gotmp" GOMAXPROCS=4
  echo "Bootstrap: Go reference"
  "$stage0" build --memory-runtime-v2 -o "$stage1" tetra-compiler
else
  inspect_native "$stage0"
  export TETRA_SELFHOST_SEED_TYPE=native
  echo "Bootstrap: native Tetra"
  native "$stage0" build --memory-runtime-v2 -I . -o "$stage1" tetra-compiler
fi

# Neither Go nor a system assembler or linker may be on the child PATH.
inspect_native "$stage1"
native "$stage1" build --bundle-toolchain -I . tetra-compiler -o "$stage2"
inspect_native "$stage2"
native "$stage2" build --bundle-toolchain -I . tetra-compiler -o "$stage3"
cmp "$stage2" "$stage3"
sha256sum "$stage1" "$stage2" "$stage3"
native "$stage3" check -I . tetra-compiler
# A plain build of a file would keep its units in the checkout.
native "$stage2" build --incremental "$work/units" testdata/selfhost/recursive.t4 \
  -o "$work/recursive"
native "$work/recursive" > "$work/result"
grep -Fxq 'native recursion' "$work/result"
native "$stage2" test examples/cli/smoke/basic/tooling_tests.tetra > "$work/tests"
grep -Fxq 'PASS math' "$work/tests"
if [[ -n $launchers ]]; then
  if [[ -x tetra && -x t ]] && cmp -s "$stage2" tetra && cmp -s "$stage2" t; then
    exit 0
  fi
  output="$launchers/native"
fi
if [[ -n $output ]]; then
  # Stage the verified bytes on the destination filesystem. Link without replacement,
  # including when another process creates the output while we bootstrap.
  temporary="$(mktemp -- "$(dirname -- "$output")/.tetra-native-XXXXXXXX")"
  cp -- "$stage2" "$temporary"
  chmod 755 "$temporary"
  cmp "$stage2" "$temporary"
  ln -T -- "$temporary" "$output"
  echo "Built native compiler: $output"
  exit 0
fi
echo "Verified a native bootstrap: stage 2 and stage 3 are equal."
