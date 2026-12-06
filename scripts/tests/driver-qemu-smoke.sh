#!/usr/bin/env bash
set -euo pipefail
umask 077
export LC_ALL=C

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd -- "$here/../.." && pwd)
fixtures=$here/fixtures
compiler=${TETRA_DRIVER_COMPILER:-"$repo/tetra"}
qemu=${TETRA_DRIVER_QEMU:-qemu-system-x86_64}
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
mkdir -p -- "$repo/.cache"
work=$(mktemp -d "$repo/.cache/driver-qemu.XXXXXXXX")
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
    local example=$repo/examples/drivers/baremetal_uart_irq
    local status=0 log=$work/baremetal.log
    as --64 -o "$work/boot.o" "$example/boot.S"
    "$compiler" build --target x86_64-freestanding --link-obj "$work/boot.o" \
        --linker-script "$example/kernel.ld" -o "$work/kernel.elf" "$example/kernel.t4"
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
        ! grep -Fq 'Tetra PIT interrupt returned' "$log"; then
        log_failure "Multiboot2 guest (QEMU status $status)" "$log"
    fi
    printf '%s\n' 'Passed: Multiboot2, 16550 UART, PIT interrupt, and QEMU exit.'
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

linux_drivers() {
    need cc
    need make
    need cpio
    need readelf
    need kmod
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
    local root=$work/root build=$work/module example=$repo/examples/drivers/linux_kmod_chardev
    local status=0 log=$work/linux.log
    mkdir -p -- "$root/dev" "$build"
    "$compiler" build --target linux-x64 -o "$root/linux-userspace-driver" \
        "$repo/examples/drivers/linux_userspace_dev/driver.t4"
    readelf -W -l "$root/linux-userspace-driver" >"$work/userspace-elf.txt"
    if grep -Fq 'INTERP' "$work/userspace-elf.txt"; then
        log_failure 'userspace driver has a dynamic interpreter' "$work/userspace-elf.txt"
    fi
    cp -- "$example/Kbuild" "$example/ring.t4" "$example/shim.c" "$build/"
    # This disposable guest uses an unsigned test module.
    if ! make -C "$kdir" M="$build" TETRA="$compiler" -j2 CONFIG_MODULE_SIG_ALL= modules \
        >"$work/kbuild.log" 2>&1; then
        log_failure 'Linux kbuild' "$work/kbuild.log"
    fi
    install -m 0644 -- "$build/tetra_chrdev.ko" "$root/"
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
    printf '%s\n' 'Passed: Linux ioctl, mmap, epoll, and module load, write, read, and unload.'
}

if [[ $mode != linux ]]; then
    baremetal
fi
if [[ $mode != bare ]]; then
    linux_drivers
fi
