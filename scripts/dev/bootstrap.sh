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
The stages are built in memory. TETRA_BOOTSTRAP_RAM names another tmpfs directory than
/dev/shm, or is off. Launchers that already have the right bytes are not written again.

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
    for tool in "${changed[@]}"; do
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
  changed=()
  trap restore_or_clean EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  product="$work/native"
  if [[ $1 == compact ]]; then
    bash "$script_dir/selfhost.sh" -o "$product"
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
  else
    bash "$script_dir/selfhost.sh" --launchers "$work"
  fi
  for tool in tetra t; do
    check_launcher "$tool"
    # Without a product both launchers have the right bytes.
    [[ -e $product ]] || break
    if [[ -x $tool ]] && cmp -s "$product" "$tool"; then
      continue
    fi
    changed+=("$tool")
    if [[ -f $tool ]]; then
      ln -T -- "$tool" "$work/previous-$tool"
    fi
    # The first launcher is the product itself, the other one a copy that shares its blocks.
    if (( ${#changed[@]} == 1 )); then
      chmod 755 "$product"
      ln -T -- "$product" "$work/new-$tool"
    else
      cp --reflink=auto -- "$product" "$work/new-$tool"
      chmod 755 "$work/new-$tool"
    fi
    cmp "$product" "$work/new-$tool"
    ln -T -- "$work/new-$tool" "$work/installed-$tool"
  done
  replacing=1
  for tool in "${changed[@]}"; do
    if [[ -f $work/previous-$tool ]]; then
      [[ ! -L $tool && $tool -ef $work/previous-$tool ]] || exit 1
      mv -fT -- "$work/new-$tool" "$tool"
    else
      ln -T -- "$work/new-$tool" "$tool"
    fi
    cmp "$product" "$tool"
  done
  replacing=0
  # The project lock is ours, so these belong to installations that were killed.
  for tool in .tetra-install-????????; do
    if [[ -O $tool && ! -L $tool && $repo_root/$tool != "$work" ]]; then
      rm -rf -- "$tool"
    fi
  done
  if (( ${#changed[@]} )); then
    echo "Built: ./tetra ./t"
  else
    echo "Unchanged: ./tetra ./t"
  fi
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
