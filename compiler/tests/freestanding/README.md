# Freestanding compiler tests

These tests use the public compiler API. They check symbol placement, the
formatter, interrupt diagnostics, and kernel relocations.
The [backend target test](../backend/freestanding_test.go) checks ELF types.

Run [the driver smoke test](../../../scripts/tests/driver-qemu-smoke.sh) for
the runtime checks in bare-metal and Linux QEMU guests.
