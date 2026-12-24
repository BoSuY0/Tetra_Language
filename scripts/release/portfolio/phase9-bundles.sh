#!/usr/bin/env bash
set -euo pipefail
umask 077
export LC_ALL=C TZ=UTC

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../../.." && pwd)
cd -- "$repo"
if [[ $# != 1 ]]; then
    echo 'Usage: bash scripts/release/portfolio/phase9-bundles.sh FRESH_OUTPUT_DIRECTORY' >&2
    exit 2
fi
mkdir -- "$1"
out=$(realpath -- "$1")
version=$(sed -n 's/^    return "\(v[0-9.]*\)"$/\1/p' tetra-compiler/driver/output.t4)
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
export SOURCE_DATE_EPOCH
SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)

mkdir -p -- "$repo/.cache"
work=$(mktemp -d "$repo/.cache/phase9-bundles.XXXXXXXX")
cleanup() { rm -rf -- "$work"; }
trap cleanup EXIT
export TMPDIR="$work"

name=tetra-$version-linux-x64
dir=$work/$name
mkdir -p -- "$dir/bin"
env -u TETRA_STAGE0 bash scripts/dev/bootstrap.sh --self-host -o "$dir/bin/tetra"
[[ $("$dir/bin/tetra" version) == "$version" ]]
cmp "$dir/bin/tetra" ./tetra
cmp "$dir/bin/tetra" ./t
install -m 0755 -- "$dir/bin/tetra" "$dir/bin/t"
install -m 0644 -- LICENSE README.md "$dir/"
printf 'Tetra %s\nTarget: linux-x64\nSource: %s\n' \
    "$version" "$(git rev-parse HEAD)" >"$dir/MANIFEST.txt"
description=$(file -b "$dir/bin/tetra")
if [[ $description != 'ELF 64-bit LSB '*x86-64* ]]; then
    printf 'Invalid Linux binary: %s\n' "$description" >&2
    exit 1
fi
# Archive modes and times must not depend on the caller's umask or clock.
chmod 0755 "$dir" "$dir/bin"
chmod 0644 "$dir/MANIFEST.txt"
tar --directory="$work" --sort=name --owner=0 --group=0 --numeric-owner \
    --mtime="@$SOURCE_DATE_EPOCH" -cf - "$name" | gzip -n >"$out/$name.tar.gz"
cmp "$dir/bin/tetra" <(tar -xOzf "$out/$name.tar.gz" "$name/bin/tetra")
cmp "$dir/bin/t" <(tar -xOzf "$out/$name.tar.gz" "$name/bin/t")
printf 'linux-x64: %s\n' "$description"

install -m 0755 -- install.sh "$out/install.sh"
# Surface is a separate capsule. Keep its tracked sources and native files together.
git archive --format=tar HEAD packages/tetra-surface |
    gzip -n >"$out/tetra-surface-$version.tar.gz"
(
    cd -- "$out"
    sha256sum -- tetra-*.tar.gz >checksums.txt
    sha256sum -c -- checksums.txt
)
printf '%s\n' 'macOS and Windows native execution: external CI required.'
