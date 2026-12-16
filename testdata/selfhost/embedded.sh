#!/usr/bin/env bash
# Only run repository-owned firmware. Semihosting permits host I/O from a guest.
set -euo pipefail
compiler=$1
work=$2
source_dir=testdata/selfhost
qemu32=${TETRA_QEMU_RV32:-qemu-system-riscv32}
qemu64=${TETRA_QEMU_RV64:-qemu-system-riscv64}
user64=${TETRA_QEMU_LINUX_RV64:-qemu-riscv64}
arm64=${TETRA_QEMU_LINUX_ARM64:-qemu-aarch64}
cortex=${TETRA_QEMU_CORTEX:-qemu-system-aarch64}
for emulator in "$qemu32" "$qemu64" "$user64" "$cortex" "$arm64"; do
  if ! command -v "$emulator" >/dev/null; then
    echo "Missing QEMU executable: $emulator" >&2
    exit 1
  fi
done

build() {
  local target=$1 name=$2
  shift 2
  image="$work/$target-$name"
  timeout 20s env PATH="$work/empty" "$compiler" build --target "$target" \
    "$source_dir/$name.t4" -I . "$@" -o "$image"
  readelf -lW "$image" >"$work/segments"
  if grep -Eq 'INTERP|DYNAMIC|RWE' "$work/segments"; then
    echo "Expected separate static code and data segments: $target" >&2
    exit 1
  fi
}

linux() {
  local name=$1 expected=$2
  build linux-riscv64 "$name"
  timeout 8s "$user64" "$image" >"$work/program.out"
  test "$(cat "$work/program.out")" = "$expected"
}

linux integers ''
linux recursive 'native recursion'
linux firmware 'embedded arithmetic passed'
linux iteration ''
linux islands ''
linux columns ''
linux storage ''
linux fixed_width ''
linux callback ''
echo 'Passed: RV64 Linux, wide integer math, recursion, records, loops and island storage.'

for sample in target desktop portable_values spans callback outcomes integers iteration \
    recursive islands dynamic_islands columns storage closures fixed_width heap_nested \
    heap_iteration copy_into callable_globals nested_try vectors frame_views; do
  build linux-arm64 "$sample" -O3
  timeout 8s "$arm64" "$image" >"$work/program.out"
  case "$sample" in
    target) grep -Fxq linux-arm64 "$work/program.out" ;;
    desktop) grep -Fxq 'desktop storage passed' "$work/program.out" ;;
  esac
done
for sample in malformed_enum frame_view_bounds; do
  build linux-arm64 "$sample"
  status=0
  timeout 8s "$arm64" "$image" || status=$?
  test "$status" == 70
done
for sample in platforms/shared_cli.t4 numerics/scalar_arithmetic.tetra stdlib/math_real.tetra; do
  image="$work/arm64-${sample##*/}"
  timeout 20s env PATH="$work/empty" "$compiler" build --target linux-arm64 \
    -O3 -I . "examples/cli/$sample" -o "$image"
  timeout 8s "$arm64" "$image" >"$work/program.out"
  if [[ $sample == platforms/* ]]; then
    grep -Fxq 'Tetra cross-platform CLI OK' "$work/program.out"
  fi
done
echo 'Passed: ARM64 Linux, storage, callbacks, islands, scalar and floating-point operations.'

board() {
  local target=$1 name=$2 expected=$3
  shift 3
  build "$target" "$name" --freestanding --allocator=none --semihosting
  timeout -k 2s 8s "$@" -nodefaults -display none -serial stdio \
    -semihosting-config enable=on,target=native -kernel "$image" >"$work/guest.out" 2>&1
  grep -Fxq "$expected" "$work/guest.out"
}

virt() {
  local target=$1 emulator=$2
  local args=("$emulator" -M virt -bios none -m 128M)
  board "$target" firmware 'embedded arithmetic passed' "${args[@]}"
  board "$target" virt_uart 'RISC-V virt UART passed' "${args[@]}"
  echo "Passed: $target, no heap, machine CSR reads and UART."
}

virt riscv32-freestanding "$qemu32"
virt riscv64-freestanding "$qemu64"
board thumbv7em-freestanding firmware 'embedded arithmetic passed' "$cortex" -M mps2-an386
board thumbv7em-freestanding mps2_uart 'Cortex-M4 UART passed' "$cortex" -M mps2-an386
echo 'Passed: Cortex-M4, reset vector, no heap and UART.'

# A firmware binary must never depend implicitly on the debug host.
if "$compiler" build --target thumbv7em-freestanding --freestanding \
  "$source_dir/recursive.t4" -o "$work/no-debug" >"$work/diagnostic" 2>&1; then
  echo "Expected the build to reject an unbound print operation" >&2
  exit 1
fi
test ! -e "$work/no-debug"
grep -Fq 'print requires --semihosting' "$work/diagnostic"
