# Bare-metal UART and PIT driver

The sources now live in [tetra-os-mini](../../portfolio/tetra-os-mini).

Run the headless bare-metal test after bootstrapping the compiler:

```sh
bash scripts/tests/driver-qemu-smoke.sh --bare-only
```

GRUB loads the Multiboot2 image into QEMU. The assembly entry sets up the
stack, GDT, page tables, and interrupt table. Tetra programs the 16550 UART,
PIC, and PIT. The interrupt handler checks the saved code segment and sends
an end-of-interrupt signal. The main routine prints a second marker after
the handler returns. It then uses QEMU's debug-exit device to stop the guest.
The command also checks the ARM64 UART and interrupt controller.
