# Linux trace-isolation runtime authority successor v1

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v46.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v47.json`.

## Reproduced defects

The V46 `V1-041V` implementation text requires the A8-pinned QEMU machine,
but its decision list omits `TD-010F-A8-PRODUCT-CAPSULE-V17`, its task-I/O
contract contains no QEMU executable or capability receipt binding, and its
evidence commands require no external capability. An ambient
`qemu-system-x86_64` could therefore satisfy the command shape without proving
the selected QEMU 11.0.2 TCG source, patch, source root, executable digest, or
lease.

V46 also requires the production config to compile out perf, uprobes and core
dumps while its aggregate prose says every forbidden external operation
returns `EPERM`. A compiled-out syscall or filesystem surface returns its
kernel absence outcome (`ENOSYS` or `ENOENT`); inventing an `EPERM` observation
would be simulated evidence. Enabled protected-target hooks still return exact
`EPERM` before every authorization fast path.

## Successor decision

V47 adds evidence capability `CAP-A8-QEMU-11-0-2-TCG-V1`. Its receipt binds:

- decision `TD-010F-A8-PRODUCT-CAPSULE-V17`;
- source `SL-QEMU-11_0_2`, version `11.0.2`, 141403712 bytes and SHA-256
  `3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5`;
- backend registry row
  `2deef43adb22a507185611cb879d47ad9226165308238333720b083edc2eb5b4`;
- deterministic-machine patch SHA-256
  `5d93880c7e91c390fa79ca81544702f493214b8950e7cce4af0d263fce5d140e`;
- source-root, executable, machine profile, TCG-only, network-absence, lease,
  and attempt identities.

`V1-041V.integration.0` receives the capability receipt and absolute QEMU
executable through typed environment bindings. The boot producer must hash the
opened executable, verify every receipt binding and use `-accel tcg` with all
guest networking absent. A version banner, PATH lookup, KVM acceleration,
fixture receipt, or unbound executable rejects.

The runtime outcome set is closed:

- every compiled enabled protected-target denial is exactly `EPERM` and leaves
  the target alive;
- isolated outgoing trace or dumpability attempts return `EPERM` and kill only
  the caller group;
- surfaces compiled out by the pinned config are exactly
  `ABSENT_BY_PINNED_CONFIG` with the specified `ENOSYS` or `ENOENT` observation;
- absence is not converted into success, skipped coverage, or an emulated
  `EPERM` result; and
- QEMU runtime proof remains explicitly nonpromotable as product-hardware
  qualification.

## Invalidation

The repair changes the V1-041V implementation contract and therefore
invalidates exactly `V1-041V#implementation` and its transitive descendants.
Bootstrap trust and completed V1-041T, V1-061 and V1-076A implementations
remain reusable. No historical report is restamped, no compatibility launcher
is added, and no external capability is simulated.
