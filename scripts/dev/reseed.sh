#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

usage() {
  cat << 'USAGE'
Usage: bash scripts/dev/reseed.sh [--renew-seed] [COMPILER]

Bring the indexes and the pins of all embedded files in line with the sources. Run it after a
change in lib/ or in a file that the compiler embeds, then run scripts/dev/bootstrap.sh.
A file changes only if its bytes do.

The seed stays as long as it builds the sources, however old it is. Otherwise COMPILER builds a new
one from them. --renew-seed asks for a new seed. COMPILER is an installed compiler, ./tetra by
default.
USAGE
  exit 2
}
renew=
if [[ ${1:-} == --renew-seed ]]; then
  renew=1
  shift
fi
[[ $# -le 1 && ${1:-} != -* ]] || usage
compiler="${1:-./tetra}"

seed=tetra-compiler/seed/linux-x64

# The stages are built in memory. The disk is the fallback.
work=
free="$(df -Pm /dev/shm 2> /dev/null | awk 'NR == 2 { print $4 }')"
if ((${free:-0} >= 256)); then
  work="$(mktemp -d /dev/shm/tetra-reseed.XXXXXXXX)" || work=
fi
if [[ -z $work ]]; then
  mkdir -p .cache
  work="$(mktemp -d "$repo_root/.cache/tetra-reseed.XXXXXXXX")"
fi
cleanup() {
  rm -rf -- "$work"
}
trap cleanup EXIT

digest() {
  sha256sum < "$1" | cut -d' ' -f1
}

put() {
  local new="$1" old="$2"
  if cmp -s "$new" "$old"; then
    return
  fi
  cp -- "$new" "$old.new$$"
  chmod --reference="$old" "$old.new$$"
  mv -fT -- "$old.new$$" "$old"
}

# Both compilers may be older than the sources. They get only their library, so they add their own
# runtime to the first stage. A copy keeps them from finding the checkout above themselves.
cp -- "$compiler" "$work/compiler"
mkdir "$work/roots"
ln -s "$repo_root/lib" "$work/roots/lib"
build() { # build COMPILER ROOT OUTPUT SOURCE [OPTION]
  env -i PATH= TMPDIR="$work" "$work/$1" build --no-incremental -I tetra-compiler -I "$2" \
    -o "$work/$3" "$4" "${@:5}"
}

# The tool finds every embedded file and every pin by itself: there is no second list here.
build compiler "$work/roots" assets tools/native_assets/main.t4
"$work/assets" renew
"$work/assets" > "$work/log"

# The stored seed has to build the compiler and the programs that scripts build with it.
if [[ -z $renew ]]; then
  gzip -dc "$seed.gz" > "$work/seed" 2> /dev/null || true
  if ! printf '%s  linux-x64.gz\n%s  linux-x64\n' "$(digest "$seed.gz")" "$(digest "$work/seed")" |
    cmp -s - "$seed.sha256"; then
    echo "reseed: the seed is damaged; restore it from Git or renew it with --renew-seed" >&2
    exit 1
  fi
  chmod 700 "$work/seed"
  for source in tetra-compiler tools/native_verify/main.t4; do
    if ! build seed "$work/roots" probe "$source" > "$work/log" 2>&1; then
      echo "The seed does not build $source:"
      head -n 3 "$work/log"
      renew=1
      break
    fi
    rm -f "$work/probe"
  done
fi
if [[ -z $renew ]]; then
  echo "Indexes and pins match the sources. The seed builds them and stays."
  exit 0
fi

# The new seed is the installed compiler of these sources. The third stage must equal it.
build compiler "$work/roots" stage1 tetra-compiler
build stage1 . stage2 tetra-compiler --bundle-toolchain
build stage2 . stage3 tetra-compiler --bundle-toolchain
cmp "$work/stage2" "$work/stage3"
# A test core that this compiler refuses too has an error of its own.
build stage2 "$work/roots" probe tools/native_verify/main.t4
gzip -n -9 -c "$work/stage2" > "$work/seed.gz"
printf '%s  linux-x64.gz\n%s  linux-x64\n' "$(digest "$work/seed.gz")" \
  "$(digest "$work/stage2")" > "$work/sums"
put "$work/seed.gz" "$seed.gz"
put "$work/sums" "$seed.sha256"
echo "Indexes and pins match the sources. The seed is new: compare it with an older one, see"
echo "bash scripts/dev/bootstrap.sh --second-seed."
