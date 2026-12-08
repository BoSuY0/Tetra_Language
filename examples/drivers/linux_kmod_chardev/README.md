# Linux ring buffer module

The sources now live in [tetra-linux-drv](../../portfolio/tetra-linux-drv/module).

The Tetra code owns the ring indices, byte transfers, and device command
checks. The C shim registers the character device, serializes access, and
copies data across the Linux userspace boundary.

Run the driver smoke test against a matched x86-64 Linux kernel image and
prepared kbuild tree. The smoke test loads the module in QEMU. Do not test
it by loading it into the host kernel.

Kbuild runs the Tetra compiler with the x86-64 kernel code model, no stack
red zone, and no floating-point or vector instructions. If the kernel uses
`CONFIG_MITIGATION_RETHUNK`, Kbuild also selects `--kernel-return-thunk` so
function returns jump to the thunk supplied by that kernel.

The device is `/dev/tetra_ring`. An empty read returns zero. A write to
a full ring returns `EAGAIN`. The `_IOR('T', 1, __u32)` command reports the
number of bytes waiting to be read.
