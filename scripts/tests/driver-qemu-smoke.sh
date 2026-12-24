#!/usr/bin/env bash
set -euo pipefail
umask 077
export LC_ALL=C

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd -- "$here/../.." && pwd)
fixtures=$here/fixtures
compiler=${TETRA_DRIVER_COMPILER:-"$repo/tetra"}
qemu=${TETRA_DRIVER_QEMU:-qemu-system-x86_64}
qemu_arm64=${TETRA_DRIVER_QEMU_ARM64:-qemu-system-aarch64}
examples=${TETRA_DRIVER_EXAMPLES:-"$repo/examples"}
os_project=$examples/os/tetra-os-mini
driver_project=$examples/drivers/tetra-linux-drv
if [[ -n ${TETRA_DRIVER_PORTFOLIO:-} ]]; then
    os_project=$TETRA_DRIVER_PORTFOLIO/tetra-os-mini
    driver_project=$TETRA_DRIVER_PORTFOLIO/tetra-linux-drv
fi
work_base=${TETRA_DRIVER_WORK_BASE:-"${TMPDIR:-$repo/.cache}"}
mode=all
case "${1:-}" in
    "") ;;
    --bare-only) mode=bare ;;
    --linux-only) mode=linux ;;
    -h|--help)
        printf '%s\n' 'Usage: bash scripts/tests/driver-qemu-smoke.sh [--bare-only | --linux-only]'
        exit 0 ;;
    *) printf 'Unknown driver smoke option: %s\n' "$1" >&2; exit 2 ;;
esac
if (( $# > 1 )); then
    printf '%s\n' 'Select at most one driver smoke mode.' >&2
    exit 2
fi

need() {
    command -v "$1" >/dev/null || {
        printf 'Driver smoke requires %s.\n' "$1" >&2
        exit 2
    }
}

cd -- "$repo"
need "$qemu"
need timeout
if [[ ! -x $compiler ]]; then
    printf '%s\n' 'Run bash scripts/dev/bootstrap.sh before the driver smoke test.' >&2
    exit 2
fi
compiler=$(realpath -- "$compiler")
mkdir -p -- "$work_base"
work_base=$(realpath -- "$work_base")
work=$(mktemp -d "$work_base/driver-qemu.XXXXXXXX")
export TMPDIR="$work" XDG_CACHE_HOME="$work/xdg-cache"
cleanup() {
    if [[ ${TETRA_DRIVER_KEEP_LOGS:-0} == 1 ]]; then
        printf 'Driver smoke logs: %s\n' "$work"
    else
        rm -rf -- "$work"
    fi
}
trap cleanup EXIT

log_failure() {
    printf 'Driver smoke failed: %s\n' "$1" >&2
    tail -80 -- "$2" >&2
    exit 1
}

select_firmware() {
    ovmf_code=${TETRA_DRIVER_OVMF_CODE:-}
    ovmf_vars=${TETRA_DRIVER_OVMF_VARS:-}
    if [[ -z $ovmf_code && -z $ovmf_vars ]]; then
        local pair
        local firmware_pairs=(
            '/usr/share/edk2/x64/OVMF_CODE.4m.fd /usr/share/edk2/x64/OVMF_VARS.4m.fd'
            '/usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_VARS_4M.fd'
            '/usr/share/edk2/ovmf/OVMF_CODE.fd /usr/share/edk2/ovmf/OVMF_VARS.fd'
        )
        for pair in "${firmware_pairs[@]}"; do
            read -r ovmf_code ovmf_vars <<< "$pair"
            if [[ -r $ovmf_code && -r $ovmf_vars ]]; then
                return
            fi
        done
    fi
    if [[ ! -r $ovmf_code || ! -r $ovmf_vars ]]; then
        printf '%s\n' 'Set TETRA_DRIVER_OVMF_CODE and TETRA_DRIVER_OVMF_VARS.' >&2
        exit 2
    fi
}

baremetal() {
    need as
    need grub-file
    need grub-mkstandalone
    need mformat
    need mmd
    need mcopy
    select_firmware
    local example=$os_project/x86_64
    local status=0 log=$work/baremetal.log
    as --64 -o "$work/boot.o" "$example/boot.S"
    "$compiler" build --target x86_64-freestanding --link-obj "$work/boot.o" \
        --freestanding --no-red-zone --no-sse --linker-script "$example/kernel.ld" \
        -o "$work/kernel.elf" "$example/kernel.t4"
    grub-file --is-x86-multiboot2 "$work/kernel.elf"
    grub-mkstandalone -O x86_64-efi --locales='' --fonts='' -o "$work/bootx64.efi" \
        "boot/grub/grub.cfg=$fixtures/driver-grub.cfg" "kernel.elf=$work/kernel.elf"
    mformat -i "$work/efi.img" -C -T 131072 -F ::
    mmd -i "$work/efi.img" ::/EFI ::/EFI/BOOT
    mcopy -i "$work/efi.img" "$work/bootx64.efi" ::/EFI/BOOT/BOOTX64.EFI
    cp -- "$ovmf_vars" "$work/vars.fd"
    timeout 40s "$qemu" -machine q35,accel=tcg -m 256 -nic none \
        -serial stdio -display none -monitor none -no-reboot \
        -device isa-debug-exit,iobase=0xf4,iosize=4 \
        -drive "if=pflash,format=raw,readonly=on,file=${ovmf_code//,/,,}" \
        -drive "if=pflash,format=raw,file=${work//,/,,}/vars.fd" \
        -drive "if=virtio,format=raw,readonly=on,file=${work//,/,,}/efi.img" \
        >"$log" 2>&1 || status=$?
    # isa-debug-exit reports (value << 1) | 1. The driver writes zero on success.
    if [[ $status != 1 ]] || ! grep -Fq 'Tetra UART ready' "$log" ||
        ! grep -Fq 'Tetra slab passed' "$log" ||
        ! grep -Fq 'Tetra PIT interrupt returned' "$log"; then
        log_failure "Multiboot2 guest (QEMU status $status)" "$log"
    fi
    printf '%s\n' 'Passed: Multiboot2, 16550 UART, PIT interrupt, and QEMU exit.'
}

baremetal_arm64() {
    need "$qemu_arm64"
    local log=$work/baremetal-arm64.log status=0
    "$compiler" build --target aarch64-freestanding --freestanding \
        -o "$work/kernel-arm64.elf" "$os_project/aarch64/kernel.t4"
    timeout 30s "$qemu_arm64" -M virt,gic-version=2 -cpu cortex-a57 \
        -display none -monitor none -serial stdio -nic none -no-reboot \
        -kernel "$work/kernel-arm64.elf" >"$log" 2>&1 || status=$?
    if [[ $status != 0 ]] || ! grep -Fq 'Tetra slab passed' "$log" ||
        ! grep -Fq 'Tetra ARM64 PL011 and GIC IRQ returned' "$log"; then
        log_failure "ARM64 guest (QEMU status $status)" "$log"
    fi
    printf '%s\n' 'Passed: ARM64 PL011 UART and GIC interrupt in QEMU.'
}

copy_guest_kmod() {
    local kmod=$1 root=$2 dep
    install -D -m 0755 -- "$kmod" "$root/bin/kmod"
    readelf -W -l "$kmod" >"$work/kmod-elf.txt"
    if grep -Fq 'INTERP' "$work/kmod-elf.txt"; then
        need ldd
        ldd "$kmod" >"$work/kmod-ldd.txt"
        if grep -Fq 'not found' "$work/kmod-ldd.txt"; then
            log_failure 'unresolved kmod dependency' "$work/kmod-ldd.txt"
        fi
        awk '$2 == "=>" && $3 ~ /^\// {print $3} $1 ~ /^\// {print $1}' \
            "$work/kmod-ldd.txt" >"$work/kmod-libraries.txt"
        while IFS= read -r dep; do
            install -D -m 0755 -- "$dep" "$root$dep"
        done <"$work/kmod-libraries.txt"
    fi
}

declare -A copied_modules=()
copy_guest_module() {
    local release=$1 root=$2 name=$3 path deps dep
    [[ $name =~ ^[a-zA-Z0-9_]+$ ]]
    if [[ ${copied_modules[$name]:-} == 1 ]]; then return; fi
    path=$(modinfo -k "$release" -F filename "$name")
    copied_modules[$name]=1
    if [[ $path == '(builtin)' ]]; then return; fi
    deps=$(modinfo -k "$release" -F depends "$name")
    local -a list=()
    IFS=, read -r -a list <<<"$deps"
    for dep in "${list[@]}"; do copy_guest_module "$release" "$root" "${dep//-/_}"; done
    case "$path" in
        *.ko) install -m 0644 -- "$path" "$root/module-$name.ko" ;;
        *.ko.zst) zstd -q -dc -- "$path" >"$root/module-$name.ko" ;;
        *.ko.xz) xz -dc -- "$path" >"$root/module-$name.ko" ;;
        *.ko.gz) gzip -dc -- "$path" >"$root/module-$name.ko" ;;
        *) printf 'Unsupported guest module path: %s\n' "$path" >&2; return 1 ;;
    esac
    printf '/module-%s.ko\n' "$name" >>"$root/modules.list"
}

linux_drivers() {
    need cc
    need make
    need cpio
    need readelf
    need kmod
    need modinfo
    local releases=/usr/lib/modules
    if [[ ! -d $releases ]]; then
        releases=/lib/modules
    fi
    local kdir=${TETRA_DRIVER_KDIR:-"$releases/$(uname -r)/build"}
    local image=${TETRA_DRIVER_KERNEL:-"${kdir%/build}/vmlinuz"}
    if [[ ! -f $kdir/Module.symvers || ! -r $image ]]; then
        printf '%s\n' 'Set TETRA_DRIVER_KDIR and TETRA_DRIVER_KERNEL to matched kernel files.' >&2
        exit 2
    fi
    kdir=$(realpath -- "$kdir")
    image=$(realpath -- "$image")
    local root=$work/root build=$work/module example=$driver_project/module
    local status=0 log=$work/linux.log
    mkdir -p -- "$root/dev" "$build"
    "$compiler" build --target linux-x64 -o "$root/linux-userspace-driver" \
        "$driver_project/main.t4"
    "$compiler" build --target linux-x64 -o "$root/linux-devices" \
        "$driver_project/devices.t4"
    readelf -W -l "$root/linux-userspace-driver" >"$work/userspace-elf.txt"
    if grep -Fq 'INTERP' "$work/userspace-elf.txt"; then
        log_failure 'userspace driver has a dynamic interpreter' "$work/userspace-elf.txt"
    fi
    cp -- "$example/Kbuild" "$example/ring.t4" "$example/shim.c" "$build/"
    # This disposable guest uses an unsigned test module.
    local -a kernel_toolchain=()
    if grep -qx 'CONFIG_CC_IS_CLANG=y' "$kdir/.config"; then
        need clang
        kernel_toolchain+=(LLVM=1)
    fi
    if ! make -C "$kdir" M="$build" TETRA="$compiler" -j2 "${kernel_toolchain[@]}" \
        CONFIG_MODULE_SIG_ALL= modules \
        >"$work/kbuild.log" 2>&1; then
        log_failure 'Linux kbuild' "$work/kbuild.log"
    fi
    install -m 0644 -- "$build/tetra_chrdev.ko" "$root/"
    local release
    release=$(<"$kdir/include/config/kernel.release")
    : >"$root/modules.list"
    copy_guest_module "$release" "$root" uio
    copy_guest_module "$release" "$root" vfio
    cc -static -O2 -Wall -Wextra -Werror "$fixtures/driver-guest-init.c" -o "$root/init"
    copy_guest_kmod "$(command -v kmod)" "$root"
    (cd -- "$root"; find . -print0 | cpio --quiet -0 -o -H newc) >"$work/initramfs.cpio"
    timeout 90s "$qemu" -machine pc,accel=tcg -cpu max -m 512 -nic none \
        -serial stdio -display none -monitor none -no-reboot -kernel "$image" \
        -initrd "$work/initramfs.cpio" -append 'console=ttyS0 quiet panic=-1 rdinit=/init' \
        >"$log" 2>&1 || status=$?
    if [[ $status != 0 ]] || ! grep -Fq 'TETRA LINUX DRIVER TEST PASSED' "$log"; then
        log_failure "Linux guest (QEMU status $status)" "$log"
    fi
    printf '%s\n' 'Passed: Linux ring I/O, UIO mmap, VFIO ioctl, epoll, and module load/unload.'
}

if [[ $mode != linux ]]; then
    baremetal
    baremetal_arm64
fi
if [[ $mode != bare ]]; then
    linux_drivers
fi
