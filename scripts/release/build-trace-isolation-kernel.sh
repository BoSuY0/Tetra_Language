#!/usr/bin/env bash
set -euo pipefail

readonly linux_source_sha256=ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045
readonly toolchain_lock_relative=docs/release/v1_0/toolchain-lock.v2.json
readonly toolchain_schema_relative=docs/schemas/release/toolchain-lock.v2.schema.json
readonly trace_patch_relative=runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch
readonly trace_fragment_relative=runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.fragment
readonly trace_config_relative=runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config
readonly trace_fixture_relative=tools/scriptstest/release_v10/testdata/trace_isolation/trace_isolation_init.c
readonly trace_verifier_package=./tools/internal/repocmd/verify-trace-isolation-build

fail() {
  printf 'build-trace-isolation-kernel: %s\n' "$*" >&2
  exit 23
}

usage() {
  printf '%s\n' \
    'usage: build-trace-isolation-kernel.sh --network deny --double-clean --source LINUX-6.18.38.tar.xz --out OUTPUT-PREFIX' >&2
  exit 64
}

require_network_denied_namespace() {
  local line interface
  local interface_count=0
  while IFS= read -r line; do
    [[ ${line} == *:* ]] || continue
    interface=${line%%:*}
    interface=${interface//[[:space:]]/}
    [[ ${interface} == lo ]] || fail "network namespace exposes interface ${interface}"
    ((interface_count += 1))
  done < /proc/net/dev
  [[ ${interface_count} -eq 1 ]] || fail 'network namespace does not contain exactly one loopback interface'
  while IFS= read -r line; do
    [[ ${line} == Iface* || -z ${line} ]] || fail 'network namespace exposes an IPv4 route'
  done < /proc/net/route
  while IFS= read -r line; do
    [[ -z ${line} ]] && continue
    interface=${line##* }
    interface=${interface//[[:space:]]/}
    [[ ${interface} == lo ]] || fail 'network namespace exposes a non-loopback IPv6 route'
  done < /proc/net/ipv6_route
}

internal_build() {
  [[ $# -eq 8 ]] || fail 'internal build argument mismatch'
  local source_archive=$2
  local repository_root=$3
  local clean_root=$4
  local result_root=$5
  local build_ordinal=$6
  local jobs=$7
  local make_shell=$8

  require_network_denied_namespace
  [[ ${build_ordinal} == 1 || ${build_ordinal} == 2 ]] || fail 'internal build ordinal mismatch'
  [[ ${jobs} == 16 ]] || fail 'internal job count mismatch'
  [[ ${make_shell} == /* && -x ${make_shell} ]] || fail 'internal build shell is not an absolute executable'
  [[ ! -e ${clean_root} && ! -e ${result_root} ]] || fail 'clean build root already exists'

  mkdir -p -- "${clean_root}" "${result_root}"
  tar -xJf "${source_archive}" -C "${clean_root}" --no-same-owner --no-same-permissions
  local source_root=${clean_root}/linux-6.18.38
  local object_root=${clean_root}/objects
  [[ -f ${source_root}/Makefile ]] || fail 'pinned archive lacks linux-6.18.38/Makefile'

  (
    cd -- "${source_root}"
    patch --batch --forward --fuzz=0 --no-backup-if-mismatch --dry-run -p1 \
      < "${repository_root}/${trace_patch_relative}"
    patch --batch --forward --fuzz=0 --no-backup-if-mismatch -p1 \
      < "${repository_root}/${trace_patch_relative}"
  )
  make -s -C "${source_root}" O="${object_root}" \
    SHELL="${make_shell}" CONFIG_SHELL="${make_shell}" x86_64_defconfig
  (
    cd -- "${source_root}"
    "${make_shell}" scripts/kconfig/merge_config.sh -m -r -O "${object_root}" \
      "${object_root}/.config" "${repository_root}/${trace_fragment_relative}"
  )
  make -s -C "${source_root}" O="${object_root}" \
    SHELL="${make_shell}" CONFIG_SHELL="${make_shell}" olddefconfig
  cmp "${object_root}/.config" "${repository_root}/${trace_config_relative}"
  make -s -C "${source_root}" O="${object_root}" -j"${jobs}" \
    SHELL="${make_shell}" CONFIG_SHELL="${make_shell}" bzImage

  [[ -s ${object_root}/arch/x86/boot/bzImage ]] || fail 'kernel build did not produce bzImage'
  [[ -z $(find "${object_root}" -type f -name '*.ko' -print -quit) ]] || fail 'module output is forbidden'
  grep -Fx 'CONFIG_EXTRA_FIRMWARE=""' "${object_root}/.config" >/dev/null || fail 'firmware closure is not empty'
  grep -Fx '# CONFIG_MODULES is not set' "${object_root}/.config" >/dev/null || fail 'module closure is enabled'

  local init_binary=${clean_root}/init
  local init_root=${clean_root}/initramfs-root
  gcc -nostdlib -static-pie -fPIE -fno-ident \
    -Wl,--build-id=none,-z,noexecstack,-e,_start \
    -I "${repository_root}/tools/scriptstest/release_v10/testdata/trace_isolation" \
    "${repository_root}/${trace_fixture_relative}" -o "${init_binary}"
  mkdir -p -- "${init_root}"
  cp -- "${init_binary}" "${init_root}/init"
  chmod 0755 "${init_root}/init"
  touch -h -d @0 "${init_root}" "${init_root}/init"
  (
    cd -- "${init_root}"
    find . -print0 | LC_ALL=C sort -z | \
      cpio --null --create --format=newc --owner=0:0 --reproducible \
        > "${result_root}/trace-isolation-initramfs.v1.cpio"
  )

  cp -- "${object_root}/arch/x86/boot/bzImage" "${result_root}/bzImage-tetra-trace-v1"
  cp -- "${object_root}/.config" "${result_root}/linux-6.18.38-tetra-v1.config"
  chmod 0644 "${result_root}/bzImage-tetra-trace-v1" \
    "${result_root}/linux-6.18.38-tetra-v1.config" \
    "${result_root}/trace-isolation-initramfs.v1.cpio"
}

if [[ ${1:-} == --internal-build ]]; then
  internal_build "$@"
  exit 0
fi

network_policy=
double_clean=false
source_archive=
output_prefix=
seen_network=false
seen_source=false
seen_output=false

while [[ $# -gt 0 ]]; do
  case $1 in
    --network)
      [[ $# -ge 2 && ${seen_network} == false ]] || usage
      network_policy=$2
      seen_network=true
      shift 2
      ;;
    --double-clean)
      [[ ${double_clean} == false ]] || usage
      double_clean=true
      shift
      ;;
    --source)
      [[ $# -ge 2 && ${seen_source} == false ]] || usage
      source_archive=$2
      seen_source=true
      shift 2
      ;;
    --out)
      [[ $# -ge 2 && ${seen_output} == false ]] || usage
      output_prefix=$2
      seen_output=true
      shift 2
      ;;
    *)
      usage
      ;;
  esac
done

[[ ${network_policy} == deny ]] || fail '--network must be exactly deny'
[[ ${double_clean} == true ]] || fail '--double-clean is required'
[[ -n ${source_archive} && -n ${output_prefix} ]] || usage

script_path=${BASH_SOURCE[0]}
script_dir=${script_path%/*}
[[ ${script_dir} != "${script_path}" ]] || script_dir=.
cd -- "${script_dir}/../.."
readonly repository_root=${PWD}
readonly script_absolute=${repository_root}/scripts/release/build-trace-isolation-kernel.sh

[[ -f ${source_archive} ]] || fail 'source archive is not a regular file'
source_directory=$(cd -- "$(dirname -- "${source_archive}")" && pwd -P)
source_archive=${source_directory}/$(basename -- "${source_archive}")
source_digest=$(sha256sum -- "${source_archive}")
source_digest=${source_digest%% *}
[[ ${source_digest} == "${linux_source_sha256}" ]] || fail 'source archive SHA-256 mismatch'

readonly toolchain_lock=${repository_root}/${toolchain_lock_relative}
readonly toolchain_schema=${repository_root}/${toolchain_schema_relative}
[[ -f ${toolchain_lock} ]] || fail 'canonical ToolchainLockV2 is unavailable'
bash tools/bootstrap/v1-toolchain.sh --verify-lock "${toolchain_lock}" \
  --schema "${toolchain_schema}" --expected-lanes 5 >/dev/null

cache_parent=${TETRA_TRACE_BUILD_CACHE_ROOT:-${repository_root}/.cache/trace-isolation-build}
mkdir -p -- "${cache_parent}"
cache_parent=$(cd -- "${cache_parent}" && pwd -P)
run_root=$(mktemp -d "${cache_parent}/run.XXXXXXXX")
readonly run_root
run_succeeded=false
publish_stage=
publish_lock=
published_output_prefix=
published_kernel_output=
published_initramfs_output=
bundle_published=false
kernel_published=false
initramfs_published=false
cleanup_run_root() {
  local status=$?
  if [[ ${status} -ne 0 ]]; then
    if [[ ${bundle_published} == true && -n ${published_output_prefix} ]]; then
      rm -rf -- "${published_output_prefix}"
    fi
    if [[ ${kernel_published} == true && -n ${published_kernel_output} ]]; then
      rm -f -- "${published_kernel_output}"
    fi
    if [[ ${initramfs_published} == true && -n ${published_initramfs_output} ]]; then
      rm -f -- "${published_initramfs_output}"
    fi
  fi
  if [[ -n ${publish_stage} && -d ${publish_stage} ]]; then
    rm -rf -- "${publish_stage}"
  fi
  if [[ -n ${publish_lock} && -d ${publish_lock} ]]; then
    rmdir -- "${publish_lock}" 2>/dev/null || true
  fi
  if [[ ${run_succeeded} == true && ${run_root} == "${cache_parent}"/run.* ]]; then
    chmod -R u+w -- "${run_root}" 2>/dev/null || true
    rm -rf -- "${run_root}"
  elif [[ ${status} -ne 0 ]]; then
    printf 'build-trace-isolation-kernel: preserved failed clean roots at %s\n' "${run_root}" >&2
  fi
  exit "${status}"
}
trap cleanup_run_root EXIT

lane_environment_file=${run_root}/lane-environment.nul
/usr/bin/python3 -I -S - "${toolchain_lock}" > "${lane_environment_file}" <<'PY'
import json
import re
import sys

path = sys.argv[1]
with open(path, "rb") as stream:
    lock = json.load(stream)
lanes = [row for row in lock["lanes"] if row["lane_kind"] == "LINUX_TRACE_KERNEL_NATIVE"]
if len(lanes) != 1:
    raise SystemExit("LINUX_TRACE_KERNEL_NATIVE lane is absent or ambiguous")
seen = set()
for row in lanes[0]["environment"]:
    name = row["name"]
    value = row["value"]
    if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", name) or name in seen or "\0" in value:
        raise SystemExit("invalid locked lane environment")
    seen.add(name)
    sys.stdout.buffer.write(name.encode("ascii") + b"\0" + value.encode("utf-8") + b"\0")
if "PATH" not in seen:
    raise SystemExit("locked lane PATH is absent")
PY

lane_environment_args=()
lane_path=
while IFS= read -r -d '' environment_name && IFS= read -r -d '' environment_value; do
  lane_environment_args+=(--setenv "${environment_name}" "${environment_value}")
  if [[ ${environment_name} == PATH ]]; then
    lane_path=${environment_value}
  fi
done < "${lane_environment_file}"
[[ -n ${lane_path} ]] || fail 'locked lane PATH is empty'

resolve_lane_tool() {
  local tool_name=$1
  local directory candidate
  local match=
  local match_count=0
  local path_parts=()
  IFS=: read -r -a path_parts <<< "${lane_path}"
  for directory in "${path_parts[@]}"; do
    [[ ${directory} == /* && -n ${directory} ]] || fail 'locked lane PATH contains a non-absolute element'
    candidate=${directory}/${tool_name}
    if [[ -f ${candidate} && -x ${candidate} ]]; then
      match=${candidate}
      ((match_count += 1))
    fi
  done
  [[ ${match_count} -eq 1 ]] || fail "locked lane tool ${tool_name} resolves ${match_count} times"
  printf '%s\n' "${match}"
}

lane_bash=$(resolve_lane_tool bash)
lane_chmod=$(resolve_lane_tool chmod)
lane_cmp=$(resolve_lane_tool cmp)
lane_cp=$(resolve_lane_tool cp)
lane_mkdir=$(resolve_lane_tool mkdir)
lane_mktemp=$(resolve_lane_tool mktemp)
lane_mv=$(resolve_lane_tool mv)
lane_sh=$(resolve_lane_tool sh)
for required_tool in tar patch make gcc cc find sort cpio grep touch rm; do
  resolve_lane_tool "${required_tool}" >/dev/null
done

bwrap_path=$(command -v bwrap || true)
[[ ${bwrap_path} == /* && -x ${bwrap_path} ]] || fail 'bubblewrap network namespace capability is unavailable'

sandbox_base=(
  "${bwrap_path}"
  --unshare-net
  --die-with-parent
  --new-session
  --clearenv
  --ro-bind / /
  --bind "${run_root}" "${run_root}"
  --dev /dev
  --proc /proc
  --tmpfs /tmp
  --chdir "${repository_root}"
)
sandbox_base+=("${lane_environment_args[@]}")
sandbox_base+=(
  --setenv KBUILD_BUILD_HOST tetra
  --setenv KBUILD_BUILD_TIMESTAMP '1970-01-01 00:00:00 +0000'
  --setenv KBUILD_BUILD_USER tetra
  --setenv KBUILD_BUILD_VERSION 1
  --setenv LC_ALL C
  --setenv SOURCE_DATE_EPOCH 0
  --setenv TZ UTC
)

for build_ordinal in 1 2; do
  "${sandbox_base[@]}" -- "${lane_bash}" "${script_absolute}" --internal-build \
    "${source_archive}" "${repository_root}" \
    "${run_root}/clean-${build_ordinal}" "${run_root}/result-${build_ordinal}" \
    "${build_ordinal}" 16 "${lane_sh}"
done

"${lane_cmp}" "${run_root}/result-1/linux-6.18.38-tetra-v1.config" \
  "${run_root}/result-2/linux-6.18.38-tetra-v1.config"
"${lane_cmp}" "${run_root}/result-1/bzImage-tetra-trace-v1" \
  "${run_root}/result-2/bzImage-tetra-trace-v1"
"${lane_cmp}" "${run_root}/result-1/trace-isolation-initramfs.v1.cpio" \
  "${run_root}/result-2/trace-isolation-initramfs.v1.cpio"

readonly trace_go_cache=${repository_root}/.cache/go-build-v1-041t-integration
mkdir -p -- "${trace_go_cache}"
readonly verifier_binary=${run_root}/verify-trace-isolation-build
CGO_ENABLED=0 GOCACHE="${trace_go_cache}" go build -buildvcs=false -trimpath \
  -o "${verifier_binary}" "${trace_verifier_package}"

run_locked_verifier() {
  [[ $# -ge 2 ]] || fail 'locked verifier argument mismatch'
  local verifier_cache=${run_root}/verifier-cache-$1
  shift
  "${lane_mkdir}" -p -- "${verifier_cache}"
  "${sandbox_base[@]}" --setenv XDG_CACHE_HOME "${verifier_cache}" -- \
    "${verifier_binary}" "$@"
}

run_locked_verifier elf-1 \
  --elf-property "${run_root}/clean-1/init" --expected-role 1 >/dev/null
run_locked_verifier elf-2 \
  --elf-property "${run_root}/clean-2/init" --expected-role 1 >/dev/null

publish_root=${run_root}/publish
raw_bundle=${publish_root}/trace-isolation-build
"${lane_mkdir}" -p -- "${raw_bundle}"
run_locked_verifier static-b \
  --source "${source_archive}" --patch "${repository_root}/${trace_patch_relative}" \
  --lock "${toolchain_lock}" --require-lock --static-only \
  --manifest-out "${raw_bundle}/trace-isolation-hook-manifest-b.v1.json" \
  > "${raw_bundle}/static-verification-b.v1.json"
run_locked_verifier static-a \
  --source "${source_archive}" --patch "${repository_root}/${trace_patch_relative}" \
  --lock "${toolchain_lock}" --require-lock --static-only \
  --manifest-out "${raw_bundle}/trace-isolation-hook-manifest.v1.json" \
  --build-receipt-out "${raw_bundle}/trace-isolation-build.v1.json" \
  --build-output-prefix "${output_prefix}" \
  --kernel-a "${run_root}/result-1/bzImage-tetra-trace-v1" \
  --kernel-b "${run_root}/result-2/bzImage-tetra-trace-v1" \
  --initramfs-a "${run_root}/result-1/trace-isolation-initramfs.v1.cpio" \
  --initramfs-b "${run_root}/result-2/trace-isolation-initramfs.v1.cpio" \
  --config-a "${run_root}/result-1/linux-6.18.38-tetra-v1.config" \
  --config-b "${run_root}/result-2/linux-6.18.38-tetra-v1.config" \
  --hook-manifest-a "${raw_bundle}/trace-isolation-hook-manifest.v1.json" \
  --hook-manifest-b "${raw_bundle}/trace-isolation-hook-manifest-b.v1.json" \
  > "${raw_bundle}/static-verification-a.v1.json"
"${lane_cmp}" "${raw_bundle}/static-verification-a.v1.json" \
  "${raw_bundle}/static-verification-b.v1.json"
"${lane_cmp}" "${raw_bundle}/trace-isolation-hook-manifest.v1.json" \
  "${raw_bundle}/trace-isolation-hook-manifest-b.v1.json"

output_parent=$(dirname -- "${output_prefix}")
output_name=$(basename -- "${output_prefix}")
[[ -n ${output_name} && ${output_name} != . && ${output_name} != .. && ${output_name} != / ]] || \
  fail 'evidence output prefix has no safe final component'
"${lane_mkdir}" -p -- "${output_parent}"
output_parent=$(cd -- "${output_parent}" && pwd -P)
published_output_prefix=${output_parent}/${output_name}
published_kernel_output=${output_parent}/bzImage-tetra-trace-v1
published_initramfs_output=${output_parent}/trace-isolation-initramfs.v1.cpio
[[ ${published_output_prefix} != "${published_kernel_output}" && \
  ${published_output_prefix} != "${published_initramfs_output}" ]] || \
  fail 'evidence output prefix collides with a sibling image output'
publish_lock=${output_parent}/.trace-isolation-output.lock
"${lane_mkdir}" -- "${publish_lock}" || fail 'evidence output publication is already locked'
[[ ! -e ${published_output_prefix} && ! -e ${published_kernel_output} && \
  ! -e ${published_initramfs_output} ]] || \
  fail 'one or more evidence outputs already exist'

publish_stage=$("${lane_mktemp}" -d "${output_parent}/.trace-isolation-publish.XXXXXXXX")
staged_bundle=${publish_stage}/${output_name}
staged_kernel=${publish_stage}/bzImage-tetra-trace-v1
staged_initramfs=${publish_stage}/trace-isolation-initramfs.v1.cpio
"${lane_cp}" -a -- "${raw_bundle}" "${staged_bundle}"
"${lane_cp}" -- "${run_root}/result-1/bzImage-tetra-trace-v1" "${staged_kernel}"
"${lane_cp}" -- "${run_root}/result-1/trace-isolation-initramfs.v1.cpio" "${staged_initramfs}"
"${lane_chmod}" 0644 "${staged_kernel}" "${staged_initramfs}"

"${lane_mv}" --no-clobber -- "${staged_kernel}" "${published_kernel_output}"
[[ ! -e ${staged_kernel} && -f ${published_kernel_output} ]] || \
  fail 'kernel evidence output appeared during publication'
kernel_published=true
"${lane_mv}" --no-clobber -- "${staged_initramfs}" "${published_initramfs_output}"
[[ ! -e ${staged_initramfs} && -f ${published_initramfs_output} ]] || \
  fail 'initramfs evidence output appeared during publication'
initramfs_published=true
"${lane_mv}" --no-clobber -- "${staged_bundle}" "${published_output_prefix}"
[[ ! -e ${staged_bundle} && -d ${published_output_prefix} ]] || \
  fail 'build receipt bundle appeared during publication'
bundle_published=true

run_succeeded=true
printf 'TRACE_ISOLATION_BUILD_PASS %s\n' "${output_prefix}"
