# Build and test Tetra drivers

Run the driver tests on a Linux x86-64 host:

```bash
bash scripts/tests/driver-qemu-smoke.sh
```

The bare-metal test boots x86-64 and AArch64 guests. It checks serial output and requires
both guests to finish the slab allocation check. On x86-64 the boot object installs the
interrupt table before the kernel enables IRQs. The handler acknowledges the PIC and writes
one byte to the interrupt flag. On AArch64 the kernel sends and acknowledges a software
interrupt through the GIC. That path tests the controller through MMIO.

Use `--freestanding --no-red-zone --no-sse` for x86-64. Pass the boot object with
`--link-obj` and the linker script with `--linker-script`. Use `@interrupt` with
`noalloc` and `noblock` for an x86-64 handler. Keep work out of the handler and
initialize shared state before enabling interrupts.

The Linux test uses a disposable guest. Point `TETRA_DRIVER_KDIR` to a prepared kernel
build tree and `TETRA_DRIVER_KERNEL` to its matching image. The kernel must accept unsigned test
modules. The test passes the Tetra object from `--emit obj --code-model=kernel` to kbuild.
Linux owns the adapter for kernel registration and copies across the userspace boundary.
The guest loads the module, checks ring reads, writes and ioctl results, then unloads it.
The userspace Tetra program exercises ioctl, memory mapping, eventfd, and epoll.
The test never loads a module on the host.

Use `--bare-only` or `--linux-only` to run one part. Set `TETRA_DRIVER_KEEP_LOGS=1`
to retain guest logs. See the [freestanding specification](../spec/freestanding.md)
for the build flags and hardware access rules.
