# Tetra v1 Native Toolchain Capsule V17

Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V17`

Status: `DECIDED`

Parent: `docs/architecture/native_toolchain_capsule_v16.md`

Parent SHA-256: `b1d118c9783cccd132244b90458535e00b258e55db1b7828186146788a9080d8`

## Reproduced counterexample

The immutable V1 heterogeneous-host profile treats Intel N100 model 190 and
AMD Zen 4 family 25 model 97 as the only eligible physical hosts. That
whitelist rejects a physical Intel i9-14900HX and every otherwise qualifying
future x86-64 CPU even though vendor, family and model are not security
boundaries. It also assigns VMMs through CPU-branded aliases rather than a
versioned backend authority.

Removing the two-host boundary or replacing it with two observations from one
machine would destroy the independent bootstrap proof. V17 changes CPU
eligibility and backend assignment only; it does not weaken physical-host,
attestation, isolation, resource or ancestry independence.

## Selected design

V17 publishes capability `CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2` with profile
`dynamic-x86_64-bootstrap-host-pair-v2`.

An eligible observation must prove:

- architecture `x86_64`, CPUID long mode and SSE2;
- the CPUID hypervisor bit is false;
- at least 16 GiB physical RAM;
- TPM 2.0 measured boot with a fresh CAS-nonce quote;
- enabled IOMMU;
- the frozen network, swap, overcommit, cgroup memory and PID isolation;
- complete machine, kernel, harness, storage, backing-root and lease
  identities.

Raw 12-byte CPUID vendor bytes, family, model and stepping are recorded.
They are never whitelisted. The two hosts may have the same CPU vendor, family, and model.

## Closed authority surface

V17 adds these closed Draft 2020-12 contracts:

```text
bootstrap-host-observation.v1
heterogeneous-bootstrap-host-profile.v2
vmm-backend-registry.v1
dynamic-bootstrap-host-pair-selection.v1
bootstrap-vmm-feasibility.v2
```

Every observation has a self-digest in domain
`tetra.release.bootstrap-host-observation.v1`. It binds the physical platform,
CPUID result, RAM, TPM EK and quote, measured-boot digests, isolation state,
machine/storage/backing identities and host lease.

The initial append-only VMM registry has ordinal 0 QEMU TCG 11.0.2 and
ordinal 1 Bochs 3.0. Each row binds its exact source archive, deterministic
machine patch, launcher and independent source-root digest. A future backend
requires a registry successor; an ambient, unregistered or substituted VMM
is invalid.

## Deterministic pair selection

The selector accepts exactly two observations, the backend registry, one V2
capability receipt and an output path. It validates every input, hashes the
canonical observations, sorts them lexicographically by SHA-256 and assigns
`HOST_0` and `HOST_1`. Registered backend ordinals 0 and 1 are assigned in
that slot order.

Selection rejects equal observations and every equal:

- machine ID;
- TPM EK or nonce quote;
- host lease;
- kernel, kernel-config, kernel-recipe or kernel-builder ancestry;
- harness source, executable, builder or implementation ancestry;
- storage or backing-root identity.

The selection embeds the validated observations, profile, registry and
capability receipt. Its self-digest binds the observation order,
backend-registry digest, independence-proof digest and lease-pair digest.
Capability bindings use only generic `host_0_*`/`host_1_*` names.

## Qualification

The active qualification path accepts only a V2 selection, slot
`HOST_0|HOST_1` and seed `a|b`. Historical `intel-qemu` and `amd-bochs`
aliases fail closed.

Each selected host runs both seeds against
`TETRA_DETERMINISTIC_MACHINE_V1` with the x86-64-v2 guest. V17 retains:

- instruction cap `2^44`;
- integer rate floor 4,525,000 instructions/s;
- per-cell wall limit 45 days;
- 8 GiB guest and 64 GiB output limits;
- one job, no cross-cell cache transfer;
- independent transcript decoding;
- mandatory output and cache destruction.

## Invalidation and compatibility

Native V16 and every V1 profile byte remain immutable historical provenance.
Product Orchestration must advance from V18 to V19 before V17 becomes a
complete active product authority. V19 replaces the V1 host capability only
for V1-000H/V1-000B, regenerates their dependent proofs and invalidation
closure, and publishes its pointer last.

V17 does not supply either physical host lease, host observation, TPM quote,
capability receipt, qualification receipt, source capture, G0 binding,
compiler build, equality, review, publication, release, credential, signature
or legal evidence. One physical machine cannot satisfy the pair.
