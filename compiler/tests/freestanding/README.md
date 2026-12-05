# Freestanding compiler tests

These tests use the public compiler API. They check freestanding ELF types,
symbol placement, the formatter, interrupt diagnostics, and kernel relocations.

Run [the driver smoke test](../../../scripts/tests/driver-qemu-smoke.sh) for
the runtime checks in bare-metal and Linux QEMU guests.
