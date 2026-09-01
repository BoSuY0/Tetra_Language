# Linux trace-isolation runtime harness successor v1

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v47.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v48.json`.

## Reproduced defects

V47 makes `V1-041V` consume only
`reports/v1_0/security/trace-isolation-build.json`. The task has no read edge
for the kernel or initramfs that its evidence command must boot. The V1-041T
initramfs contains one protected role-1 boot sentinel that prints
`TETRA_TRACE_BOOT_READY` and pauses forever; it contains no controller, roles
2 through 6, external sampler, denial corpus, receipt producer, or shutdown
protocol. Treating that sentinel boot as the required runtime campaign would
be simulated evidence.

V47 also asks the capability receipt to bind `machine_profile_sha256` without
freezing the bytes whose digest is authoritative. An issuer and verifier can
therefore agree on an arbitrary profile while still satisfying the field
shape.

## Successor decision

V48 adds exact V1-041T evidence inputs for the kernel image and base initramfs,
plus the implementation config and the evidence-produced ToolchainLockV2 used
to build the runtime overlay. V1-041V never changes or restamps a V1-041T
artifact. It appends a deterministic `newc` archive containing only the
V1-041V-owned guest controller and six role fixtures to the exact V1-041T
initramfs bytes. The kernel command line selects `rdinit=/runtime/init`, so the
V1-041T `/init` sentinel stays present and immutable while the runtime campaign
uses the versioned V1-041V controller. The raw manifest binds the base,
overlay, combined-initramfs, controller, role and compiler/toolchain digests.

The capability profile is exactly the following 347 UTF-8 bytes, including
the final LF:

<!-- BEGIN QEMU_TRACE_RUNTIME_PROFILE_V1 -->
```text
schema=tetra.security.qemu-trace-runtime-profile.v1
backend_id=qemu-tcg-11.0.2
machine=q35
accel=tcg,thread=single
cpu=max
smp=1
memory=512M
defaults=NONE
display=NONE
monitor=NONE
serial=STDIO
network=ABSENT
reboot=DENY
shutdown=HOST_TIMEOUT_OR_GUEST_POWEROFF
base_initramfs=EXACT_V1_041T_PREFIX
overlay=V1_041V_RUNTIME_CPIO
rdinit=/runtime/init
```
<!-- END QEMU_TRACE_RUNTIME_PROFILE_V1 -->

Profile SHA-256:
`612796d195d76b25f6921e38edbd3240e98da123dfa77f367e5798e197ddfe69`.

The external capability receipt profile is exactly
`a8-qemu-11.0.2-tcg-trace-isolation-v1`. Its binding object is closed to the
15 V47 fields and `machine_profile_sha256` must equal the digest above. The
opened QEMU executable must still match the lease digest, the exact backend
row, source, patch, TCG-only and network-absent authority.

## Invalidation

The missing inputs and unfrozen machine profile change the V1-041V
implementation contract. V48 invalidates exactly `V1-041V#implementation` and
its transitive descendants. It retains bootstrap trust and the completed
V1-041T, V1-061 and V1-076A implementations. No V1-041T artifact is edited,
no compatibility launcher is introduced, and no fixture or sentinel boot can
be promoted as external runtime evidence.
