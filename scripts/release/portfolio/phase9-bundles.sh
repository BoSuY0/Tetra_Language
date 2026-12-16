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
version=$(sed -n 's/^const CompilerVersion = "\(v[0-9.]*\)"$/\1/p' \
    compiler/driver/version/version.go)
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
export SOURCE_DATE_EPOCH
SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)

mkdir -p -- "$repo/.cache"
work=$(mktemp -d "$repo/.cache/phase9-bundles.XXXXXXXX")
cleanup() { rm -rf -- "$work"; }
trap cleanup EXIT
export GOTOOLCHAIN=go1.26.5 GOTELEMETRY=off GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
export GOCACHE="${GOCACHE:-"$repo/.cache/ci-go-build"}" GOTMPDIR="$work/go" TMPDIR="$work"
mkdir -p -- "$GOCACHE" "$GOTMPDIR"

build() {
    local os=$1 arch=$2 target=$3 format=$4 expected=$5
    local name=tetra-$version-$target dir ext= description
    dir=$work/$name
    if [[ $os == windows ]]; then
        ext=.exe
    fi
    mkdir -p -- "$dir/bin"
    if [[ $target == linux-x64 ]]; then
        env -u TETRA_STAGE0 bash scripts/dev/bootstrap.sh --self-host -o "$dir/bin/tetra"
        [[ $("$dir/bin/tetra" version) == "$version" ]]
        cmp "$dir/bin/tetra" ./tetra
        cmp "$dir/bin/tetra" ./t
    else
        # Preserve cross-host reference tests. These are not release packages.
        GOOS=$os GOARCH=$arch go build -p=4 -trimpath -buildvcs=false -ldflags='-s -w' \
            -o "$dir/bin/tetra$ext" ./cli/cmd/tetra
    fi
    install -m 0755 -- "$dir/bin/tetra$ext" "$dir/bin/t$ext"
    install -m 0644 -- LICENSE README.md "$dir/"
    printf 'Tetra %s\nTarget: %s\nSource: %s\n' \
        "$version" "$target" "$(git rev-parse HEAD)" >"$dir/MANIFEST.txt"
    description=$(file -b "$dir/bin/tetra$ext")
    if [[ $description != *"$expected"* ]]; then
        printf 'Invalid binary for %s: %s\n' "$target" "$description" >&2
        return 1
    fi
    if [[ $os == windows && $description != *x86-64* ]]; then
        printf 'Invalid Windows architecture: %s\n' "$description" >&2
        return 1
    fi
    if [[ $os == linux && $description != 'ELF 64-bit LSB '* ]]; then
        printf 'Invalid Linux binary format: %s\n' "$description" >&2
        return 1
    fi
    # Archive modes and times must not depend on the caller's umask or clock.
    chmod 0755 "$dir" "$dir/bin"
    chmod 0644 "$dir/MANIFEST.txt"
    if [[ $format == zip ]]; then
        (
            cd -- "$work"
            find "$name" -exec touch -hd "@$SOURCE_DATE_EPOCH" {} +
            find "$name" -print | sort | zip -q -X "$out/$name.zip" -@
        )
        unzip -tq "$out/$name.zip"
        cmp "$dir/bin/tetra.exe" <(unzip -p "$out/$name.zip" "$name/bin/tetra.exe")
        cmp "$dir/bin/t.exe" <(unzip -p "$out/$name.zip" "$name/bin/t.exe")
    else
        tar --directory="$work" --sort=name --owner=0 --group=0 --numeric-owner \
            --mtime="@$SOURCE_DATE_EPOCH" -cf - "$name" | gzip -n >"$out/$name.tar.gz"
        cmp "$dir/bin/tetra" <(tar -xOzf "$out/$name.tar.gz" "$name/bin/tetra")
        cmp "$dir/bin/t" <(tar -xOzf "$out/$name.tar.gz" "$name/bin/t")
    fi
    printf '%s: %s\n' "$target" "$description"
}

build linux amd64 linux-x64 tar 'x86-64'
host_out=$out
out=$host_out/reference
mkdir "$out"
build linux arm64 linux-arm64 tar 'ARM aarch64'
build darwin arm64 macos-arm64 tar 'Mach-O 64-bit arm64'
build darwin amd64 macos-x64 tar 'Mach-O 64-bit x86_64'
build windows amd64 windows-x64 zip 'PE32+ executable'
out=$host_out

install -m 0755 -- install.sh "$out/install.sh"
# Surface is a separate capsule. Keep its tracked sources and native files together.
git archive --format=tar HEAD packages/tetra-surface |
    gzip -n >"$out/tetra-surface-$version.tar.gz"
(
    cd -- "$out"
    sha256sum -- tetra-*.tar.gz reference/tetra-*.tar.gz reference/tetra-*.zip >checksums.txt
    sha256sum -c -- checksums.txt
)
printf '%s\n' 'macOS and Windows native execution: external CI required.'
