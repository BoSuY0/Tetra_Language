#!/usr/bin/env bash
set -euo pipefail
umask 077
export LC_ALL=C TZ=UTC

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../../.." && pwd)
cd -- "$repo"
if [[ $# != 1 ]]; then
    echo 'Usage: bash scripts/release/v1_0/phase9-bundles.sh FRESH_OUTPUT_DIRECTORY' >&2
    exit 2
fi
mkdir -- "$1"
out=$(realpath -- "$1")
version=$(sed -n 's/^const CompilerVersion = "\(v[0-9.]*\)"$/\1/p' \
    compiler/internal/version/version.go)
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

# The Linux trust manifest binds the native sources by digest. Replace the
# Unix-only descriptor operations in the Windows build alone.
windows_overlay() {
    local prefix=compiler/internal/runtimeabi
    local target="$work/portable/$prefix"
    local source digest
    mkdir -p -- "$target"
    for source in "$prefix/kernel_reactor_v1.go" "$prefix/kernel_transient_fd_v1.go"; do
        digest=$(jq -er --arg path "$source" '.inputs[] | select(.path == $path) | .sha256' \
            docs/contracts/runtime/runtime-object-trust-manifest.v1.json)
        sha256sum --quiet -c <<<"${digest#sha256:}  $source"
        cp -- "$source" "$target/"
    done
    patch --batch --fuzz=0 --forward -s -p1 -d "$work/portable" \
        -i "$repo/scripts/release/v1_0/windows-runtime.patch"
    jq -n --arg original "$repo/$prefix" --arg overlay "$target" '{Replace: {
        ($original+"/kernel_reactor_v1.go"): ($overlay+"/kernel_reactor_v1.go"),
        ($original+"/kernel_transient_fd_v1.go"): ($overlay+"/kernel_transient_fd_v1.go")
    }}' >"$work/windows-overlay.json"
}

build() {
    local os=$1 arch=$2 target=$3 format=$4 expected=$5
    local name=tetra-$version-$target dir ext= description
    local -a options=()
    dir=$work/$name
    if [[ $os == windows ]]; then
        ext=.exe
        windows_overlay
        options+=(-overlay "$work/windows-overlay.json")
    fi
    mkdir -p -- "$dir/bin"
    GOOS=$os GOARCH=$arch go build -p=4 -trimpath -buildvcs=false -ldflags='-s -w' "${options[@]}" \
        -o "$dir/bin/tetra$ext" ./cli/cmd/tetra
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
build linux arm64 linux-arm64 tar 'ARM aarch64'
build darwin arm64 macos-arm64 tar 'Mach-O 64-bit arm64'
build darwin amd64 macos-x64 tar 'Mach-O 64-bit x86_64'
build windows amd64 windows-x64 zip 'PE32+ executable'

install -m 0755 -- install.sh "$out/install.sh"
# Surface is a separate capsule. Keep its tracked sources and native files together.
git archive --format=tar HEAD packages/tetra-surface |
    gzip -n >"$out/tetra-surface-$version.tar.gz"
(
    cd -- "$out"
    sha256sum -- tetra-*.tar.gz tetra-*.zip >checksums.txt
    sha256sum -c -- checksums.txt
)
printf '%s\n' 'macOS and Windows native execution: external CI required.'
