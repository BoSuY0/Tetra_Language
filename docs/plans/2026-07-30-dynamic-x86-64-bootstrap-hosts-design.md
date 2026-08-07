# Dynamic x86-64 bootstrap hosts design

## Status

Approved on 2026-07-30. Native Toolchain V16 and Product Orchestration V18
remain byte-immutable. This design is implemented only by Native V17 and
Product V19 successors.

## Problem

The active bootstrap-host capability accepts only one Intel N100/QEMU host and
one AMD Zen 4/Bochs host. CPU vendor and model are not the security boundary:
the required boundary is two independent, physical, measured x86-64 hosts
which satisfy the existing resource, isolation, TPM, IOMMU and deterministic
qualification gates.

## Direct solution

Publish `CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2` with profile
`dynamic-x86_64-bootstrap-host-pair-v2`.

- Accept any physical `x86_64` CPU with long mode and SSE2.
- Record raw CPUID vendor bytes and family/model/stepping without a whitelist.
- Reject the CPUID hypervisor bit.
- Retain TPM 2.0, fresh nonce quote, measured boot, IOMMU, 16 GiB RAM,
  isolation, rate, output, memory and wall-time requirements.
- Require two independent physical hosts, but allow equal CPU vendor, family
  and model.
- Assign `HOST_0` and `HOST_1` by ascending SHA-256 of their canonical
  observations.
- Assign two distinct source-independent VMM backends by stable ordinal from a
  versioned append-only registry.

The initial registry contains QEMU TCG 11.0.2 and Bochs 3.0 with their existing
pinned source and patch identities. Adding or replacing a backend requires a
registry successor.

## Runtime authorities

Native V17 adds closed Draft 2020-12 schemas for:

1. a runtime physical-host observation;
2. the selected heterogeneous host profile v2;
3. the versioned VMM backend registry;
4. the deterministic two-host selection;
5. the bootstrap feasibility receipt v2.

An observation binds architecture, raw CPUID vendor bytes,
family/model/stepping, long-mode and SSE2 feature results, hypervisor bit,
physical RAM, TPM EK and nonce quote, IOMMU, measured boot, machine/kernel,
harness, storage, backing-root and lease identities. Every observation and
selection is self-digested.

The capability receipt binds generic
`host_0_*`/`host_1_*` observation and quote digests, the backend-registry
digest, independence-proof digest and lease-pair digest. V1 Intel/AMD binding
names are historical and invalid on the active V2 path.

## Independence

Selection rejects equal observations or any shared machine ID, TPM EK, TPM
quote, lease ID, kernel ancestry, harness ancestry, storage identity or
backing-root identity. Backend rows must be registered, have distinct stable
ordinals and bind distinct source roots.

## Qualification

The selector interface is:

```text
select-dynamic-bootstrap-host-pair \
  --host-observation <path> \
  --host-observation <path> \
  --backend-registry <path> \
  --capability-receipt <path> \
  --out <path>
```

Exactly two observations are accepted.

The active qualification interface consumes
`--selection`, `--slot HOST_0|HOST_1` and `--seed a|b`. Legacy
`intel-qemu`/`amd-bochs` aliases are rejected. Each selected host runs both
seeds against the deterministic x86-64-v2 guest without cache transfer. The
existing `2^44` instruction cap, 4,525,000 instructions/s floor, 45-day cell
limit, 8 GiB guest limit, 64 GiB output limit and destruction checks remain.

## Product successor

Product V19 mechanically regenerates the graph, task-I/O, proof modules,
proof cases, invalidation DAG, external-capability registry,
evidence-contract registry and active manifest over the exact V18 pointer.
Only V1-000H and V1-000B move from host capability V1 to V2. Their command
bindings and mutation selectors consume the selection, slot and seed
interfaces.

V19 publication is transactional: render to a private stage, validate the
whole generation and replace the active pointer last. V18 bytes and digests
must remain unchanged.

## Evidence boundary

The design makes the current physical Intel i9-14900HX CPU eligible, but does
not turn one machine into a two-host pair. No host observation, lease,
capability receipt, qualification receipt or downstream roadmap evidence may
be fabricated. After V19 publication, readiness is recomputed and the
roadmap remains at a truthful external wait until two genuine V2 observations
and leases exist.
