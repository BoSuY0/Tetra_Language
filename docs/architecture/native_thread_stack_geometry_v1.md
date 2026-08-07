# Native thread stack geometry v1

Status: `DECIDED`.

Decision ID: `ADR-NATIVE-THREAD-STACK-GEOMETRY-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

This is the common exact-geometry leaf for native Broker workers and Surface
Host auxiliary threads. Role-specific counts, clone plans, private symbols and
join policies remain in their consuming contracts.

## 1. Problem and observed state

The earlier security graph pointed Surface at the complete Broker P92
projection. That projection freezes at most four Broker workers and private
Broker NPTL symbols, while Surface has up to 63 auxiliary threads. Reusing it
would make a Broker-specific policy the owner of unrelated Host lifecycle.

Pinned glibc also does not preserve a requested pthread stack size as the exact
`clone3.stack_size`; static TLS, TCB, guards and alignment can change it.

## 2. Alternatives

| Design | Score / 1000 | Result |
| --- | ---: | --- |
| reuse complete Broker P92 projection | 542 | rejected |
| tolerate observed pthread geometry | 401 | rejected |
| common exact leaf plus role-specific plans | 974 | selected |
| duplicate Broker and Host geometry ABIs | 788 | rejected |

The selected split has one physical geometry truth and independent role
ownership. It avoids both tolerances and a false shared lifecycle.

## 3. Exact geometry

Every instantiated reservation is low-to-high:

```text
65,536-byte PROT_NONE low guard
2,097,152-byte active clone stack extent
exact final-image TLS/TCB tail
0..4,095-byte canary page pad
65,536-byte PROT_NONE high guard
```

The Linux-created user shadow-stack extent is exactly 2,097,152 bytes. It is a
separate kernel mapping, not part of the normal reservation.

```text
page_pad = round_up(2,097,152 + tls_tcb_tail,4,096)
           - (2,097,152 + tls_tcb_tail)
reservation_bytes = 65,536 + 2,097,152 + tls_tcb_tail
                    + page_pad + 65,536
1 <= tls_tcb_tail <= 65,536
0 <= page_pad <= 4,095
```

The reservation is anonymous, private, non-executable and not
`MAP_GROWSDOWN`. Guards remain `PROT_NONE`; active, TLS/TCB and pad regions are
read-write until their role-specific seal. No stack cache or reservation reuse
exists.

## 4. `NativeThreadStackGeometryV1`

The record is exactly 256 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETNATSTKGEOMV1\0` |
| 16 | 4 | record bytes, 256 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | page bytes, 4096 |
| 28 | 4 | flags, 31 |
| 32 | 8 | active stack bytes, 2,097,152 |
| 40 | 8 | shadow-stack bytes, 2,097,152 |
| 48 | 8 | low-guard bytes, 65,536 |
| 56 | 8 | high-guard bytes, 65,536 |
| 64 | 8 | final-image static TLS bytes |
| 72 | 8 | TLS alignment, 1..4,096 |
| 80 | 8 | final-image TCB bytes |
| 88 | 8 | exact TLS/TCB tail bytes, 1..65,536 |
| 96 | 8 | page-pad bytes, 0..4,095 |
| 104 | 8 | exact reservation bytes |
| 112 | 8 | nonwrapping geometry generation |
| 120 | 4 | role: Broker worker 1, Host auxiliary 2 |
| 124 | 4 | role-local ordinal |
| 128 | 32 | final image-closure digest |
| 160 | 32 | pinned glibc source-and-patch digest |
| 192 | 32 | self SHA-256, zero while hashing |
| 224 | 32 | zero |

Flags are `CALLER_OWNED`, `DUAL_GUARD`, `TLS_TCB_SEPARATE`,
`KERNEL_SHADOW_EXACT` and `NO_STACK_CACHE`.

Role one permits ordinals 0..3 only through the Broker worker-count formula.
Role two permits ordinals 0..62 only through `HostClonePlanV1`. The common ABI
does not choose a count.

## 5. Ownership, lifecycle and memory ordering

`V1-041S` owns the shared ABI and pinned glibc derivation. `V1-069C` owns
Broker reservation/count/create/join. `V1-050` owns Host plan, prewarm and
thread registry.

The role owner allocates one reservation, fills one record, validates the
formula and changes the record page to R--/NX before the corresponding clone.
The raw child validates RSP, SSP, TLS self, record digest and guards before its
first direct CALL. Publication is release; the parent consumes with acquire.

A role owner reclaims only after its own terminal join and reader proof. It
scrubs active/TLS/pad bytes before one exact unmap. Geometry generation and
ordinal are never reused.

## 6. Failure and resource behavior

An image-derived tail, alignment, mapping, permission, extent or digest
mismatch fails before clone. A post-clone child mismatch exits group 70 before
application code or READY. Partial unmap, cache, tolerance, retry and public
pthread stack-size inference are forbidden.

The common contract allocates no global table and sets no process-wide thread
count. Each consumer preallocates its own bounded records and reservations.

## 7. Negative tests

Tests reject active/shadow/guard drift, tail or pad ±1, page size other than
4096, TLS alignment above 4096, role/count crossover, reused generation,
Broker private symbol in the common projection, Host count in Broker policy,
writable alias after seal, stack cache, legacy clone, missing `CLONE_UNTRACED`,
first CALL before child proof, partial unmap and tolerance-based acceptance.

## 8. Provenance and compatibility

Pinned glibc maintenance commit:
`1c9988e52540c844928c6d93ff45305adc2c24a0`.

Normalized glibc archive SHA-256:
`667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525`.

Linux 6.18.38 source SHA-256:
`ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045`.

A geometry, role enum, layout, formula, source, patch, toolchain, mapping,
probe or verifier change requires a versioned successor and invalidates both
Broker and Host descendants. The predecessor Broker-only projection remains a
role-specific authority and is not an adapter for this common leaf.

## 9. Normative projection

<!-- BEGIN NATIVE_THREAD_STACK_GEOMETRY_V1 -->
```text
schema=tetra.security.native-thread-stack-geometry.v1
decision=ADR-NATIVE-THREAD-STACK-GEOMETRY-V1
implementation_owner=V1-041S
target=linux-x64
page_bytes=4096
active_stack_bytes=2097152
shadow_stack_bytes=2097152
low_guard_bytes=65536
high_guard_bytes=65536
tls_tcb_tail=FINAL_IMAGE_EXACT_1_TO_65536
page_pad=FORMULA_EXACT_0_TO_4095
reservation=LOW_GUARD_ACTIVE_TLS_TCB_PAD_HIGH_GUARD
mapping=ANONYMOUS_PRIVATE_NONEXEC_NO_GROWSDOWN
record=NativeThreadStackGeometryV1_EXACT256
roles=BROKER_WORKER_1,HOST_AUXILIARY_2
role_count_policy=CONSUMER_OWNED
stack_cache=FORBIDDEN
reuse=FORBIDDEN
tolerance=FORBIDDEN
```
<!-- END NATIVE_THREAD_STACK_GEOMETRY_V1 -->

The projection is exact inner UTF-8/LF bytes with one final LF. Any change
invalidates both consuming authorities.
