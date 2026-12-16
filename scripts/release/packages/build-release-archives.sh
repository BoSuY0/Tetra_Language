#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
cd "$repo_root"

version=""
out_dir=""

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/packages/build-release-archives.sh [--version vX.Y.Z] [--out DIR]

Builds the native linux-x64 compiler and matching sources from Git HEAD:
- tetra-<version>-linux-x64.tar.gz and its .sha256
- tetra-<version>-source.tar.gz and its .sha256
- install.sh
- checksums.txt
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      shift
      if [[ $# -eq 0 ]]; then
        echo "build-release-archives: --version requires a value" >&2
        exit 2
      fi
      version="$1"
      ;;
    --out)
      shift
      if [[ $# -eq 0 ]]; then
        echo "build-release-archives: --out requires a value" >&2
        exit 2
      fi
      out_dir="$1"
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "build-release-archives: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

valid_version() {
  [[ $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$ ]] || {
    echo "build-release-archives: version must look like vX.Y.Z, got $1" >&2
    exit 2
  }
}

if [[ -n "$version" ]]; then
  valid_version "$version"
fi
# Never mix a working-tree binary with a different revision's source archive.
revision="$(git rev-parse --verify HEAD)"
if ! git cat-file -e "$revision:tetra-compiler/seed/linux-x64.gz"; then
  echo "build-release-archives: HEAD does not contain the native compiler seed" >&2
  exit 1
fi
mkdir -p .cache
build_root="$(mktemp -d "$repo_root/.cache/release-packages-XXXXXXXX")"
cleanup() {
  if [[ $build_root == "$repo_root"/.cache/release-packages-???????? && ! -L $build_root ]]; then
    rm -rf -- "$build_root"
  fi
}
trap cleanup EXIT
source_root="$build_root/source"
mkdir "$source_root"
git archive --format=tar "$revision" \
  README.md LICENSE install.sh scripts/dev/{bootstrap,selfhost}.sh \
  scripts/tools/wasi_run_module.mjs \
  tetra-compiler lib runtime/selfhost cli/internal/cmd/{scaffold/templates,smoke.list} \
  compiler/codegen/{backend/wasm32_web,cpuraster} compiler/driver/feature_catalog.json \
  compiler/frontend/{formats/catalog.json,module/interpolation.t4} \
  packages/tetra-surface/{lib,objects,web} packages/tetra-ui/lib \
  examples/cli/smoke/basic/tooling_tests.tetra testdata/selfhost/recursive.t4 \
  ':(exclude)*.go' | tar -xf - -C "$source_root"
env -u TETRA_STAGE0 bash "$source_root/scripts/dev/bootstrap.sh" \
  --self-host -o "$build_root/tetra"
actual="$("$build_root/tetra" version)"
valid_version "$actual"
if [[ -n "$version" && "$version" != "$actual" ]]; then
  echo "build-release-archives: requested $version but HEAD builds $actual" >&2
  exit 1
fi
version="$actual"
if [[ -z "$out_dir" ]]; then
  out_dir="dist/releases/$version"
fi

target="linux-x64"
archive_name="tetra-${version}-${target}.tar.gz"
source_archive_name="tetra-${version}-source.tar.gz"
package_root_name="tetra-${version}-${target}"
package_root="$build_root/$package_root_name"

echo "Packaging Tetra $version for $target"
mkdir -p "$package_root/bin"
chmod 0755 "$package_root" "$package_root/bin"
install -m 0755 "$build_root/tetra" "$package_root/bin/tetra"
install -m 0755 "$build_root/tetra" "$package_root/bin/t"
install -m 0644 "$source_root/README.md" "$source_root/LICENSE" "$package_root/"

cat >"$package_root/MANIFEST.txt" <<EOF
Tetra Language $version
Target: $target
Contents:
- bin/tetra
- bin/t
- README.md
- LICENSE
EOF
chmod 0644 "$package_root/MANIFEST.txt"

git archive --format=tar.gz --prefix="tetra-${version}-source/" -o \
  "$build_root/$source_archive_name" "$revision"
(
  cd "$build_root"
  tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="UTC 2026-06-06" -czf \
    "$archive_name" "$package_root_name"
  sha256sum "$archive_name" >"${archive_name}.sha256"
  sha256sum "$source_archive_name" >"${source_archive_name}.sha256"
  sha256sum "$archive_name" "$source_archive_name" >checksums.txt
)
mkdir -p -- "$out_dir"
install -m 0755 -- "$source_root/install.sh" "$out_dir/install.sh"
install -m 0644 -- "$build_root/$archive_name"{,.sha256} \
  "$build_root/$source_archive_name"{,.sha256} "$build_root/checksums.txt" "$out_dir/"

echo "Archive: $out_dir/$archive_name"
echo "Source: $out_dir/$source_archive_name"
echo "Installer: $out_dir/install.sh"
echo "Checksum: $out_dir/checksums.txt"
