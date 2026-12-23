#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

release_artifact="tetra.release.v1_0_0.bootstrap-binaries.v1"

usage() {
  cat << 'USAGE'
Usage: bash scripts/dev/bootstrap.sh [OPTION]

Build the Linux x86-64 Tetra compiler from the verified native seed and install
the same fixed point as ./tetra and ./t. No Go tools are used in this path.

--self-host -o FILE   Write a new native executable without changing either launcher.
--self-host-check     Verify a bootstrap without installing, then run the self-check tests
                      of the native test core.
--compact             Pack the verified compiler with UPX before installation.
                      Override UPX with TETRA_BOOTSTRAP_UPX.
TETRA_STAGE0 may name a trusted native Tetra executable instead of the bundled seed.

Reference and recovery only:
--go-seed -o FILE     Build the Go reference CLI at a new, separate path.
--reference-check FILE
                      Verify a bootstrap that starts with that Go reference CLI, then
                      run the same tests.
USAGE
}

self_check() {
  bash "$script_dir/selfhost.sh" "$@"
  exec bash "$script_dir/verify" run group:self-check
}

invalid() {
  usage >&2
  exit 2
}

# Each rename stays on the destination filesystem. Keep the old directory
# entries until both new launchers have passed byte-for-byte verification.
restore_or_clean() {
  local tool failed=0
  if (( replacing )); then
    for tool in tetra t; do
      if [[ $tool -ef $work/installed-$tool ]]; then
        if [[ -f $work/previous-$tool ]]; then
          mv -fT -- "$work/previous-$tool" "$tool" || failed=1
        else
          rm -f -- "$tool" || failed=1
        fi
      fi
    done
  fi
  if (( failed )); then
    echo "bootstrap: restore the previous launchers from $work" >&2
    return 1
  fi
  if [[ $work == "$repo_root"/.tetra-install-???????? && ! -L $work ]]; then
    rm -rf -- "$work"
  fi
}

check_launcher() {
  if [[ -L $1 || -e $1 && ! -f $1 ]]; then
    echo "bootstrap: refusing to replace a link or non-regular file: $1" >&2
    exit 2
  fi
}

install_native() {
  local tool upx product lock
  if [[ $1 == compact ]]; then
    if ! upx="$(command -v "${TETRA_BOOTSTRAP_UPX:-upx}")"; then
      echo "bootstrap: --compact requires UPX on PATH or in TETRA_BOOTSTRAP_UPX" >&2
      exit 2
    fi
  fi
  exec {lock}< "$repo_root"
  if ! flock -n "$lock"; then
    echo "bootstrap: another installation holds the project lock" >&2
    exit 1
  fi
  check_launcher tetra
  check_launcher t
  work="$(mktemp -d "$repo_root/.tetra-install-XXXXXXXX")"
  replacing=0
  trap restore_or_clean EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  product="$work/native"
  bash "$script_dir/selfhost.sh" -o "$product"
  if [[ $1 == compact ]]; then
    # Native ELF output already has no debug sections.
    "$upx" --best --lzma -q -o "$work/packed" "$product"
    "$upx" -tq "$work/packed"
    product="$work/packed"
    if (( $(wc -c < "$product") >= 25000000 )); then
      echo "bootstrap: compact CLI must be smaller than 25,000,000 bytes" >&2
      exit 1
    fi
    mkdir "$work/empty"
    timeout 30s env PATH="$work/empty" "$product" check -I . tetra-compiler
  fi
  for tool in tetra t; do
    check_launcher "$tool"
    if [[ -f $tool ]]; then
      ln -T -- "$tool" "$work/previous-$tool"
    fi
    install -m 0755 -- "$product" "$work/new-$tool"
    cmp "$product" "$work/new-$tool"
    ln -T -- "$work/new-$tool" "$work/installed-$tool"
  done
  replacing=1
  for tool in tetra t; do
    if [[ -f $work/previous-$tool ]]; then
      [[ ! -L $tool && $tool -ef $work/previous-$tool ]] || exit 1
      mv -fT -- "$work/new-$tool" "$tool"
    else
      ln -T -- "$work/new-$tool" "$tool"
    fi
    cmp "$product" "$tool"
  done
  replacing=0
  echo "Built: ./tetra ./t"
  echo "Artifact: $release_artifact"
}

if (( $# == 0 )); then
  install_native standard
  exit 0
fi

case "$1" in
  -h|--help)
    (( $# == 1 )) || invalid
    usage
    ;;
  --compact)
    (( $# == 1 )) || invalid
    install_native compact
    ;;
  --self-host-check)
    (( $# == 1 )) || invalid
    self_check
    ;;
  --self-host)
    [[ $# == 3 && $2 == -o && -n $3 ]] || invalid
    exec bash "$script_dir/selfhost.sh" -o "$3"
    ;;
  --go-seed)
    [[ $# == 3 && $2 == -o && -n $3 ]] || invalid
    exec bash "$script_dir/go-seed.sh" "$3"
    ;;
  --reference-check)
    [[ $# == 2 && -n $2 ]] || invalid
    self_check --reference "$2"
    ;;
  *)
    echo "bootstrap: unknown option $1" >&2
    invalid
    ;;
esac
