#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

if [[ $# -gt 1 || ${1:-} == -* ]]; then
  cat << 'USAGE'
Usage: bash scripts/dev/reseed.sh [COMPILER]

Bring the library indexes, their pins and the bundled seed in line with the sources. Run it after
a change in lib/ or in a file that the compiler embeds, then run scripts/dev/bootstrap.sh.
COMPILER builds the first stage. The default is ./tetra. A file changes only if its bytes do.
USAGE
  exit 2
fi
compiler="$(realpath -- "${1:-./tetra}")"

runtime=tetra-compiler/runtime
providers=tetra-compiler/frontend/providers.t4
catalog=tetra-compiler/frontend/catalog.t4
bundle=$runtime/bundle.t4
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

# repin FILE TEXT DIGEST: replace the digest that follows the only place of TEXT.
repin() {
  local file="$1" text="$2" sum="$3"
  if [[ "$(grep -cE "$text\"[0-9a-f]{64}\"" "$file")" != 1 ]]; then
    echo "reseed: expected one pin after '$text' in $file" >&2
    exit 1
  fi
  sed -E "s/($text\")[0-9a-f]{64}\"/\\1$sum\"/" "$file" > "$work/pinned"
  put "$work/pinned" "$file"
}

index() {
  python3 -B scripts/tools/selfhost_assets.py --emit "$1" > "$work/index"
  test -s "$work/index"
  put "$work/index" "$runtime/$1.index"
}

# Every other pin stands beside its host.verified(FILE, PIN). A name holds the nearest text above.
awk '
  function text(value) {
    if (value ~ /^"/) return substr(value, 2, length(value) - 2)
    return (value in words) ? words[value] : ""
  }
  match($0, /let [a-z0-9_]+ = "[^"]*"$/) {
    split(substr($0, RSTART + 4), part, " = ")
    words[part[1]] = substr(part[2], 2, length(part[2]) - 2)
    line[part[1]] = NR
  }
  match($0, /host\.verified\(.*\)$/) {
    split(substr($0, RSTART + 14, RLENGTH - 15), part, ", ")
    if (part[2] != "stats_pin") print line[part[2]], text(part[1])
  }
' "$catalog" > "$work/verified"
cp -- "$catalog" "$work/catalog"
while read -r at file; do
  if [[ -z $at || ! -f $file ]]; then
    echo "reseed: a verified file or its pin was not found in $catalog: $at $file" >&2
    exit 1
  fi
  sed -i -E "${at}s/\"[0-9a-f]{64}\"/\"$(digest "$file")\"/" "$work/catalog"
done < "$work/verified"
put "$work/catalog" "$catalog"
repin "$catalog" 'let heap_pin = ' "$(digest $runtime/heap.t4)"
repin "$catalog" 'let actor_pin = ' "$(digest $runtime/actors.t4)"
repin "$catalog" 'var stats_pin = ' "$(digest $runtime/telemetry.t4)"
repin "$catalog" '        stats_pin = ' "$(digest $runtime/holders.t4)"
index library
repin "$providers" 'let pin = ' "$(digest $runtime/library.index)"
index standard
repin "$providers" 'let extra = ' "$(digest $runtime/standard.index)"
index toolchain
repin "$bundle" 'const PIN: String = ' "$(digest $runtime/toolchain.index)"
python3 -B scripts/tools/selfhost_assets.py

# The third stage must equal the second one.
for stage in 0 1 2; do
  env -i PATH= TMPDIR="$work" "$compiler" build --no-incremental -I . -o "$work/stage$stage" \
    tetra-compiler
  compiler="$work/stage$stage"
done
cmp "$work/stage1" "$work/stage2"
gzip -n -9 -c "$work/stage2" > "$work/seed.gz"
printf '%s  linux-x64.gz\n%s  linux-x64\n' "$(digest "$work/seed.gz")" \
  "$(digest "$work/stage2")" > "$work/sums"
put "$work/seed.gz" "$seed.gz"
put "$work/sums" "$seed.sha256"
echo "Seed, indexes and pins match the sources."
