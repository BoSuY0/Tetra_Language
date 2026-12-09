#!/usr/bin/env bash
set -euo pipefail

readonly capability_id=CAP-A8-QEMU-11-0-2-TCG-V1
readonly capability_profile=a8-qemu-11.0.2-tcg-trace-isolation-v1
readonly machine_profile_sha256=612796d195d76b25f6921e38edbd3240e98da123dfa77f367e5798e197ddfe69
readonly kernel_relative=reports/v1_0/security/bzImage-tetra-trace-v1
readonly initramfs_relative=reports/v1_0/security/trace-isolation-initramfs.v1.cpio
readonly toolchain_relative=docs/release/v1_0/toolchain-lock.v2.json
readonly role_source_relative=tools/scriptstest/release_v10/testdata/trace_isolation_runtime/trace_isolation_role.c
readonly guest_source_relative=tools/scriptstest/release_v10/testdata/trace_isolation_runtime/trace_isolation_guest.go
readonly verifier_package=./tools/internal/repocmd/verify-trace-isolation-runtime

fail() {
  printf 'boot-trace-isolation-kernel: %s\n' "$*" >&2
  exit 23
}

usage() {
  printf '%s\n' \
    'usage: boot-trace-isolation-kernel.sh --qemu ABSOLUTE-QEMU --capability-receipt ABSOLUTE-RECEIPT --network deny --build-receipt TRACE-BUILD.json --fresh-boots 2 --out ABSOLUTE-RAW-ROOT' >&2
  exit 64
}

qemu=
capability_receipt=
network_policy=
build_receipt=
fresh_boots=
output_root=
seen_qemu=false
seen_capability=false
seen_network=false
seen_build=false
seen_boots=false
seen_output=false
while [[ $# -gt 0 ]]; do
  case $1 in
    --qemu)
      [[ $# -ge 2 && ${seen_qemu} == false ]] || usage
      qemu=$2; seen_qemu=true; shift 2
      ;;
    --capability-receipt)
      [[ $# -ge 2 && ${seen_capability} == false ]] || usage
      capability_receipt=$2; seen_capability=true; shift 2
      ;;
    --network)
      [[ $# -ge 2 && ${seen_network} == false ]] || usage
      network_policy=$2; seen_network=true; shift 2
      ;;
    --build-receipt)
      [[ $# -ge 2 && ${seen_build} == false ]] || usage
      build_receipt=$2; seen_build=true; shift 2
      ;;
    --fresh-boots)
      [[ $# -ge 2 && ${seen_boots} == false ]] || usage
      fresh_boots=$2; seen_boots=true; shift 2
      ;;
    --out)
      [[ $# -ge 2 && ${seen_output} == false ]] || usage
      output_root=$2; seen_output=true; shift 2
      ;;
    *) usage ;;
  esac
done

[[ ${seen_qemu} == true && ${seen_capability} == true && ${seen_network} == true && ${seen_build} == true && ${seen_boots} == true && ${seen_output} == true ]] || usage
[[ ${network_policy} == deny ]] || fail '--network must be exactly deny'
[[ ${fresh_boots} == 2 ]] || fail '--fresh-boots must be exactly 2'
[[ ${qemu} == /* && ${capability_receipt} == /* && ${output_root} == /* ]] || fail 'QEMU, capability receipt and output root must be absolute paths'

script_path=${BASH_SOURCE[0]}
script_dir=${script_path%/*}
[[ ${script_dir} != "${script_path}" ]] || script_dir=.
cd -- "${script_dir}/../.."
readonly repository_root=${PWD}

if [[ ${build_receipt} != /* ]]; then
  build_receipt=${repository_root}/${build_receipt}
fi
[[ -f ${qemu} && -x ${qemu} ]] || fail 'QEMU is not an executable regular file'
[[ -f ${capability_receipt} ]] || fail 'capability receipt is not a regular file'
[[ -f ${build_receipt} ]] || fail 'V1-041T build receipt is unavailable'
[[ -f ${repository_root}/${kernel_relative} && -f ${repository_root}/${initramfs_relative} ]] || fail 'V1-041T evidence images are unavailable'
[[ ! -e ${output_root} ]] || fail 'raw output root already exists'
output_parent=${output_root%/*}
[[ ${output_parent} != "${output_root}" && -d ${output_parent} ]] || fail 'raw output parent is unavailable'

exec {qemu_fd}<"${qemu}"
readonly qemu_fd
readonly qemu_fd_path=/proc/${BASHPID}/fd/${qemu_fd}
[[ -r ${qemu_fd_path} ]] || fail 'opened QEMU descriptor is unavailable'
opened_qemu_sha256=$(sha256sum -- "${qemu_fd_path}")
opened_qemu_sha256=${opened_qemu_sha256%% *}

/usr/bin/python3 -I -S - "${capability_receipt}" "${opened_qemu_sha256}" "${capability_id}" "${capability_profile}" "${machine_profile_sha256}" <<'PY'
import hashlib
import json
import sys

path, opened, capability_id, profile, machine_profile = sys.argv[1:]
with open(path, "rb") as stream:
    raw = stream.read()
value = json.loads(raw)
if not isinstance(value, dict) or value.get("capability_id") != capability_id:
    raise SystemExit("capability identity mismatch")
if value.get("profile") != profile or value.get("fixture") is not False:
    raise SystemExit("capability profile or fixture state mismatch")
binding = value.get("binding")
if not isinstance(binding, dict) or binding.get("qemu_executable_sha256") != opened:
    raise SystemExit("opened QEMU digest mismatch")
if binding.get("machine_profile_sha256") != machine_profile:
    raise SystemExit("machine profile digest mismatch")
if binding.get("tcg_only") != "true" or binding.get("network_absent") != "true":
    raise SystemExit("TCG/network binding mismatch")
PY

readonly runtime_cache=${TETRA_TRACE_RUNTIME_CACHE_ROOT:-${repository_root}/.cache/trace-isolation-runtime}
mkdir -p -- "${runtime_cache}"
runtime_cache=$(cd -- "${runtime_cache}" && pwd -P)
run_root=$(mktemp -d "${runtime_cache}/run.XXXXXXXX")
readonly run_root
publish_stage=$(mktemp -d "${output_parent}/.trace-isolation-runtime.XXXXXXXX")
readonly publish_stage
run_succeeded=false
published=false
cleanup() {
  local status=$?
  if [[ ${run_succeeded} == true && ${run_root} == "${runtime_cache}"/run.* ]]; then
    chmod -R u+w -- "${run_root}" 2>/dev/null || true
    rm -rf -- "${run_root}"
  elif [[ ${status} -ne 0 ]]; then
    printf 'boot-trace-isolation-kernel: preserved failed run at %s\n' "${run_root}" >&2
    if [[ ${published} == false && -d ${publish_stage} ]]; then
      printf 'boot-trace-isolation-kernel: preserved failed raw stage at %s\n' "${publish_stage}" >&2
    fi
  fi
  exit "${status}"
}
trap cleanup EXIT

toolchain_lock=${repository_root}/${toolchain_relative}
[[ -f ${toolchain_lock} ]] || fail 'evidence-produced ToolchainLockV2 is unavailable'
expected_lock_sha=$(/usr/bin/python3 -I -S - "${build_receipt}" <<'PY'
import json
import sys
with open(sys.argv[1], "rb") as stream:
    value = json.load(stream)
lock = value.get("toolchain_lock")
if not isinstance(lock, dict) or lock.get("path") != "docs/release/v1_0/toolchain-lock.v2.json" or lock.get("lane_kind") != "LINUX_TRACE_KERNEL_NATIVE":
    raise SystemExit("build receipt toolchain binding mismatch")
print(lock["sha256"])
PY
)
actual_lock_sha=$(sha256sum -- "${toolchain_lock}")
actual_lock_sha=${actual_lock_sha%% *}
[[ ${actual_lock_sha} == "${expected_lock_sha}" ]] || fail 'ToolchainLockV2 digest differs from build receipt'
bash tools/bootstrap/v1-toolchain.sh --verify-lock "${toolchain_lock}" \
  --schema docs/schemas/release/toolchain-lock.v2.schema.json --expected-lanes 5 >/dev/null

lane_environment_file=${run_root}/lane-environment.nul
/usr/bin/python3 -I -S - "${toolchain_lock}" >"${lane_environment_file}" <<'PY'
import json
import re
import sys
with open(sys.argv[1], "rb") as stream:
    lock = json.load(stream)
lanes = [row for row in lock["lanes"] if row["lane_kind"] == "LINUX_TRACE_KERNEL_NATIVE"]
if len(lanes) != 1:
    raise SystemExit("LINUX_TRACE_KERNEL_NATIVE lane is absent or ambiguous")
seen = set()
for row in lanes[0]["environment"]:
    name, value = row["name"], row["value"]
    if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", name) or name in seen or "\0" in value:
        raise SystemExit("invalid locked environment")
    seen.add(name)
    sys.stdout.buffer.write(name.encode("ascii") + b"\0" + value.encode("utf-8") + b"\0")
if "PATH" not in seen:
    raise SystemExit("locked PATH is absent")
PY

lane_environment=()
lane_path=
while IFS= read -r -d '' name && IFS= read -r -d '' value; do
  lane_environment+=("${name}=${value}")
  [[ ${name} == PATH ]] && lane_path=${value}
done <"${lane_environment_file}"
[[ -n ${lane_path} ]] || fail 'locked PATH is empty'

resolve_lane_tool() {
  local tool=$1 directory candidate match= count=0
  local parts=()
  IFS=: read -r -a parts <<<"${lane_path}"
  for directory in "${parts[@]}"; do
    [[ ${directory} == /* && -n ${directory} ]] || fail 'locked PATH contains a non-absolute element'
    candidate=${directory}/${tool}
    if [[ -f ${candidate} && -x ${candidate} ]]; then match=${candidate}; ((count += 1)); fi
  done
  [[ ${count} -eq 1 ]] || fail "locked tool ${tool} resolves ${count} times"
  printf '%s\n' "${match}"
}

lane_go=$(resolve_lane_tool go)
lane_gcc=$(resolve_lane_tool gcc)
lane_cpio=$(resolve_lane_tool cpio)
lane_find=$(resolve_lane_tool find)
lane_sort=$(resolve_lane_tool sort)
lane_touch=$(resolve_lane_tool touch)
lane_cmp=$(resolve_lane_tool cmp)
lane_cp=$(resolve_lane_tool cp)
lane_cat=$(resolve_lane_tool cat)
lane_chmod=$(resolve_lane_tool chmod)
lane_timeout=$(resolve_lane_tool timeout)
bwrap=$(command -v bwrap || true)
[[ ${bwrap} == /* && -x ${bwrap} ]] || fail 'bubblewrap network-denied launcher is unavailable'

readonly go_cache=${repository_root}/.cache/go-build-v1-041v-evidence
mkdir -p -- "${go_cache}"
verifier_binary=${run_root}/verify-trace-isolation-runtime
env -i "${lane_environment[@]}" CGO_ENABLED=0 GOCACHE="${go_cache}" \
  "${lane_go}" build -buildvcs=false -trimpath -ldflags=-buildid= \
  -o "${verifier_binary}" "${verifier_package}"

build_overlay() {
  local ordinal=$1 build_root=${run_root}/overlay-${ordinal} image_root
  image_root=${build_root}/root
  mkdir -p -- "${image_root}/runtime"
  env -i "${lane_environment[@]}" CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOCACHE="${go_cache}" \
    "${lane_go}" build -buildvcs=false -trimpath -ldflags=-buildid= \
    -o "${image_root}/runtime/init" "${repository_root}/${guest_source_relative}"
  local role
  for role in 1 2 3 4 5 6; do
    env -i "${lane_environment[@]}" LC_ALL=C SOURCE_DATE_EPOCH=0 \
      "${lane_gcc}" -Wall -Wextra -Werror -nostdlib -static-pie -fPIE -fno-ident -fno-stack-protector \
      -frandom-seed="tetra-trace-role-${role}" \
      -Wl,--build-id=none,-z,noexecstack,-e,_start \
      -DTETRA_TRACE_ROLE="${role}" "${repository_root}/${role_source_relative}" \
      -o "${image_root}/runtime/role-${role}"
  done
  "${lane_chmod}" 0755 "${image_root}" "${image_root}/runtime"
  "${lane_chmod}" 0555 "${image_root}/runtime/"*
  "${lane_touch}" -h -d @0 "${image_root}" "${image_root}/runtime" "${image_root}/runtime/"*
  (
    cd -- "${image_root}"
    "${lane_find}" . -print0 | "${lane_sort}" -z | \
      "${lane_cpio}" --null --create --format=newc --owner=0:0 --reproducible \
        >"${build_root}/runtime-overlay.cpio"
  )
}

build_overlay 1
build_overlay 2
"${lane_cmp}" "${run_root}/overlay-1/runtime-overlay.cpio" "${run_root}/overlay-2/runtime-overlay.cpio"
"${lane_cp}" -- "${run_root}/overlay-1/runtime-overlay.cpio" "${publish_stage}/runtime-overlay.cpio"
"${lane_cp}" -- "${repository_root}/${initramfs_relative}" "${publish_stage}/runtime-initramfs.cpio"
"${lane_cat}" "${publish_stage}/runtime-overlay.cpio" >>"${publish_stage}/runtime-initramfs.cpio"
"${lane_cp}" -- "${capability_receipt}" "${publish_stage}/capability-receipt.json"
"${lane_cp}" -- "${build_receipt}" "${publish_stage}/trace-isolation-build.json"
"${lane_cp}" -- "${verifier_binary}" "${publish_stage}/verify-trace-isolation-runtime"
"${lane_chmod}" 0500 "${publish_stage}/verify-trace-isolation-runtime"
"${lane_chmod}" 0600 "${publish_stage}/runtime-overlay.cpio" "${publish_stage}/runtime-initramfs.cpio" \
  "${publish_stage}/capability-receipt.json" "${publish_stage}/trace-isolation-build.json"

start_authority=${run_root}/authority-at-start.json
"${publish_stage}/verify-trace-isolation-runtime" --prepare-authority \
  --repo "${repository_root}" --qemu "${qemu}" --qemu-opened "${qemu_fd_path}" \
  --capability-receipt "${publish_stage}/capability-receipt.json" \
  --build-receipt "${publish_stage}/trace-isolation-build.json" \
  --runtime-overlay "${publish_stage}/runtime-overlay.cpio" \
  --combined-initramfs "${publish_stage}/runtime-initramfs.cpio" \
  --verifier "${publish_stage}/verify-trace-isolation-runtime" \
  --out "${start_authority}"

qemu_version=$("${qemu_fd_path}" --version | sed -n '1p')
[[ ${qemu_version} == 'QEMU emulator version 11.0.2'* ]] || fail 'opened QEMU version is not 11.0.2'

authority_environment=${run_root}/authority-environment.nul
/usr/bin/python3 -I -S - "${start_authority}" "${qemu}" >"${authority_environment}" <<'PY'
import json
import sys
with open(sys.argv[1], "rb") as stream:
    value = json.load(stream)
rows = {
    "capability_receipt_sha256": value["capability_receipt"]["sha256"],
    "capability_attempt_hex": value["capability_attempt_id"].encode("utf-8").hex(),
    "qemu_path_hex": sys.argv[2].encode("utf-8").hex(),
    "qemu_executable_sha256": value["qemu"]["sha256"],
    "machine_profile_sha256": value["machine_profile_sha256"],
    "build_receipt_sha256": value["build_receipt"]["sha256"],
    "build_input_digest": value["build_input_digest"],
    "kernel_sha256": value["kernel"]["sha256"],
    "config_sha256": value["config"]["sha256"],
    "base_initramfs_sha256": value["base_initramfs"]["sha256"],
    "runtime_overlay_sha256": value["runtime_overlay"]["sha256"],
    "combined_initramfs_sha256": value["combined_initramfs"]["sha256"],
}
for key, item in rows.items():
    sys.stdout.buffer.write(key.encode("ascii") + b"\0" + item.encode("ascii") + b"\0")
PY
declare -A authority_values=()
while IFS= read -r -d '' name && IFS= read -r -d '' value; do authority_values["${name}"]=${value}; done <"${authority_environment}"

for boot_ordinal in 1 2; do
  append_line="console=ttyS0 panic=-1 rdinit=/runtime/init tetra.boot_ordinal=${boot_ordinal}"
  for name in capability_receipt_sha256 capability_attempt_hex qemu_path_hex qemu_executable_sha256 machine_profile_sha256 build_receipt_sha256 build_input_digest kernel_sha256 config_sha256 base_initramfs_sha256 runtime_overlay_sha256 combined_initramfs_sha256; do
    append_line+=" tetra.${name}=${authority_values[${name}]}"
  done
  serial_path=${publish_stage}/boot-${boot_ordinal}.serial
  "${lane_timeout}" --signal=KILL 300 \
    "${bwrap}" --unshare-net --die-with-parent --new-session --clearenv \
      --ro-bind / / --ro-bind "${qemu_fd_path}" "${qemu}" \
      --dir /tetra-runtime --ro-bind "${publish_stage}" /tetra-runtime --dev /dev --proc /proc \
      --setenv LC_ALL C --setenv TZ UTC --chdir "${repository_root}" -- \
      "${qemu}" -no-user-config -nodefaults -machine q35 \
      -accel tcg,thread=single -cpu max -smp 1 -m 512M \
      -display none -monitor none -serial stdio -nic none -no-reboot \
      -kernel "${kernel_relative}" \
      -initrd /tetra-runtime/runtime-initramfs.cpio -append "${append_line}" \
      >"${serial_path}" 2>&1
  "${publish_stage}/verify-trace-isolation-runtime" --extract-serial \
    --serial "${serial_path}" --out "${publish_stage}/boot-${boot_ordinal}.json"
done

# Rebuild the authority only after both boots. This proves that the exclusive
# capability lease remained valid for the whole campaign, not only at launch.
"${publish_stage}/verify-trace-isolation-runtime" --prepare-authority \
  --repo "${repository_root}" --qemu "${qemu}" --qemu-opened "${qemu_fd_path}" \
  --capability-receipt "${publish_stage}/capability-receipt.json" \
  --build-receipt "${publish_stage}/trace-isolation-build.json" \
  --runtime-overlay "${publish_stage}/runtime-overlay.cpio" \
  --combined-initramfs "${publish_stage}/runtime-initramfs.cpio" \
  --verifier "${publish_stage}/verify-trace-isolation-runtime" \
  --out "${publish_stage}/authority.json"

"${publish_stage}/verify-trace-isolation-runtime" --raw "${publish_stage}" --independent
"${lane_chmod}" 0400 "${publish_stage}/"*.json "${publish_stage}/"*.serial "${publish_stage}/"*.cpio
"${lane_chmod}" 0500 "${publish_stage}/verify-trace-isolation-runtime"
"${lane_chmod}" 0500 "${publish_stage}"
"${publish_stage}/verify-trace-isolation-runtime" --publish-stage "${publish_stage}" --out "${output_root}"
published=true
run_succeeded=true
printf 'TETRA_TRACE_ISOLATION_RUNTIME_CAPTURED %s\n' "${output_root}"
