# Broker worker stack geometry v1

Status: `DECIDED`

Authority ID: `TETRA-BROKER-WORKER-STACK-GEOMETRY-V1`

Decision ID: `P92-BROKER-WORKER-STACK-GEOMETRY-V1`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This document is the normative versioned worker-stack authority for the
Linux-x64 production Actor broker. The P92 ADR records adjudication history;
this file owns the implementable ABI. It is not a human signature, legal
approval, publication authorization or permission to use credentials.

The exact architecture-only binding envelope is:

```text
schema=tetra.security.broker-worker-stack-binding.v3
consumer=broker_worker_stack_geometry_v1
broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
broker_worker_stack_geometry_digest=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
native_thread_stack_geometry_projection_sha256=166778d5fb1c9806005294d793737cd98108723ec0b4d7ff6c1be5e5deac75f6
broker_arena_allocator_digest=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be
security_authority_graph_json_sha256=78e06c10073c744547744b934f8d81620deda49b64e72b857eb8c2a2d48b2843
claim_scope=ARCHITECTURE_ONLY
```

The graph row consumes the current P207 projection cascade. Its source-disjoint
replay freezes the remaining identities below without adding fields to the
binding-v3 ABI:

- graph schema SHA-256:
  `84006ec7c2dac91070e599a3c4c9434d480c31d1b45e161e3510db655e773332`;
- authority closure v2 SHA-256:
  `46e41395a17ea4d9cd3fb17f09d9665b71efd47eaf6c32574d6a0d8c6b2f85e6`;
- canonical graph-value SHA-256:
  `66e5839cd4f3697b851f72f451d746d3f359674b116467f18c6f4e55f122e9cd`;
- graph-contract projection SHA-256:
  `246dd92ab1785c99f16fc024f118277f9e09414f5c516c562bc7b2f9e52ba4cf`;
- P207 cascade-result SHA-256:
  `69f3d11f56ff8bf1f09f1894b10d6519cf5670fbfc36b70e55cf5f7e43342241`.

In the binding-v3 envelope, `broker_worker_stack_geometry_digest` binds the
role-specific canonical preimage in section 10, while
`native_thread_stack_geometry_projection_sha256` binds the common Broker/Host
geometry leaf. Neither topology counts, review IDs nor historical P75/P100
receipts are implementation authority.

## 1. Problem and selected design

Pinned glibc does not pass the requested `pthread_attr_setstacksize` value
unchanged to `clone3`. Its guard, static TLS, TCB and alignment arithmetic can
change `clone_args.stack_size`, which also changes the Linux-created shadow
stack. An observed size is not an ABI.

The selected design is one caller-owned reservation per fixed crypto worker,
plus a private static-link-only NPTL create/join ABI. The active normal stack
and kernel-created shadow stack are each exactly 2,097,152 bytes. Static TLS,
TCB, pad and external guards are separate, measured regions. Stock pthread
creation, stack caching, reuse and size tolerance are incompatible.

## 2. Hard constraints

1. `clone_args.stack_size` is exactly 2,097,152 for every broker worker.
2. The corresponding shadow mapping is exactly 2,097,152 bytes.
3. Static TLS and TCB bytes are outside the active normal-stack extent.
4. Both guards are fixed 65,536-byte `PROT_NONE` mappings.
5. The page pad is 0 through 4,095 bytes and has a sealed per-worker canary.
6. Exactly `C=max(1,min(4,affinity_count,quota_count))` workers are created.
7. Each ordinal is created once; create retry, reuse and partial unmap reject.
8. The child proves SSP, TLS, tuple and pad before its first direct CALL.
9. Worker cancellation, unwind, setjmp/longjmp and public pthread wrappers are
   absent from the selected reachable closure.
10. Only the reactor may join, scrub and request exact reservation unmap after
    kernel `CHILD_CLEARTID` proof.

## 3. Exact reservation geometry

Each reservation is low-to-high:

```text
65,536-byte PROT_NONE low guard
2,097,152-byte active clone stack extent
exact final-image TLS/TCB tail
0..4,095-byte canary page pad
65,536-byte PROT_NONE high guard
```

The reservation is anonymous, private, non-executable and has no
`MAP_GROWSDOWN`. Only the active extent, TLS/TCB tail and pad are read-write.
The exact formulas are:

```text
page_pad = round_up(2,097,152 + tls_tcb_tail,4,096)
           - (2,097,152 + tls_tcb_tail)
reservation_bytes = 65,536 + 2,097,152 + tls_tcb_tail
                    + page_pad + 65,536
1 <= tls_tcb_tail <= 65,536
0 <= page_pad <= 4,095
```

`tls_tcb_tail` is generated from the final pinned static image and the exact
glibc source patch. Runtime guessing and tolerated drift are forbidden.

## 4. Private static-link-only ABI

The pinned glibc patch exports only hidden symbols inside the broker image.
None is a Tetra SDK, libc or package ABI.

```c
struct tetra_nptl_geometry_v1 {
  uint64_t abi_size;
  uint64_t abi_version;
  uint64_t page_size;
  uint64_t active_bytes;
  uint64_t tls_static_bytes;
  uint64_t tls_alignment;
  uint64_t tcb_bytes;
  uint64_t tail_bytes;
};

struct tetra_nptl_worker_desc_v1 {
  uint32_t abi_size;
  uint32_t abi_version;
  uint32_t ordinal;
  uint32_t worker_count;
  uint64_t generation;
  uint64_t reservation_base;
  uint64_t reservation_bytes;
  uint64_t low_guard_base;
  uint64_t low_guard_bytes;
  uint64_t active_stack_base;
  uint64_t active_stack_bytes;
  uint64_t tls_tcb_tail_bytes;
  uint64_t page_pad_bytes;
  uint64_t high_guard_base;
  uint64_t high_guard_bytes;
  uint64_t start_routine;
  uint64_t start_arg;
  uint64_t entry_receipt_ptr;
  uint64_t entry_receipt_generation;
  uint8_t geometry_digest[32];
  uint8_t pad_canary_seed[32];
  uint8_t reserved_zero[24];
};

struct tetra_nptl_entry_receipt_v1 {
  uint32_t abi_size;
  uint32_t abi_version;
  uint32_t ordinal;
  uint32_t worker_count;
  uint64_t generation;
  uint64_t descriptor_ptr;
  uint64_t normal_base;
  uint64_t normal_extent;
  uint64_t entry_rsp;
  uint64_t shadow_base;
  uint64_t shadow_extent;
  uint64_t entry_ssp;
  uint64_t pthread_pd;
  uint64_t tls_self;
  uint64_t status_word;
  int64_t disable_shstk_rc;
  int64_t enable_wrss_rc;
  uint8_t geometry_digest[32];
  uint8_t reserved_zero[32];
  _Atomic uint64_t state;
};

struct tetra_broker_stack_unmap_authority_v1 {
  uint32_t abi_version;
  uint32_t struct_bytes;
  uint32_t ordinal;
  uint32_t worker_count;
  uint64_t generation;
  uint64_t reservation_base;
  uint64_t reservation_bytes;
  uint8_t join_receipt_sha256[32];
};

_Static_assert(sizeof(struct tetra_broker_stack_unmap_authority_v1) == 72,
               "unmap authority size");
_Static_assert(_Alignof(struct tetra_broker_stack_unmap_authority_v1) == 8,
               "unmap authority alignment");
_Static_assert(offsetof(struct tetra_broker_stack_unmap_authority_v1,
                        generation) == 16, "generation offset");
_Static_assert(offsetof(struct tetra_broker_stack_unmap_authority_v1,
                        reservation_base) == 24, "base offset");
_Static_assert(offsetof(struct tetra_broker_stack_unmap_authority_v1,
                        reservation_bytes) == 32, "length offset");
_Static_assert(offsetof(struct tetra_broker_stack_unmap_authority_v1,
                        join_receipt_sha256) == 40, "receipt offset");
```

The exact function ABI is:

```c
int __tetra_nptl_geometry_v1(
    uintptr_t page_aligned_stack_base,
    struct tetra_nptl_geometry_v1 *out);

int __tetra_pthread_create_exact_v1(
    pthread_t *out,
    const struct tetra_nptl_worker_desc_v1 *desc);

int __tetra_nptl_seal_workers_v1(uint32_t worker_count);

int __tetra_pthread_join_exact_v1(
    pthread_t thread,
    const struct tetra_nptl_worker_desc_v1 *desc,
    void **result);
```

The geometry struct is 64 bytes, descriptor is 224 bytes and entry receipt is
192 bytes. Every reserved field is zero. The descriptor table is read-only
before the first create. The receipt table is a separate writable mapping until
all rows publish PASS, then becomes read-only before the common seccomp seal.

The internal pthread attribute is exactly:

```text
stack_address=active_stack_base
stack_bytes=2,097,152+tls_tcb_tail_bytes
guard_bytes=0
```

The patched calculation must produce
`stacktop-active_stack_base=2,097,152`. Including page pad is fatal.

## 5. Geometry derivation and create seal

`__tetra_nptl_geometry_v1` uses the pinned `TLS_TCB_AT_TP` formula and source
constants. It enumerates the closed candidate interval implied by the TLS
alignment and selects the numerically smallest tail that produces the exact
active extent. It rejects zero candidates, overflow, page size other than
4,096, TLS alignment above 4,096 or tail above 65,536.

The exact-create path validates every descriptor byte, mapping boundary,
permission, formula and digest. It carries the descriptor through private NPTL
functions to the pre-clone assertion. No ambient global descriptor or public
`pthread_attr_t` recovers identity.

`TETRA_REQUIRE_EXACT_WORKER_STACK_V1` makes public `pthread_create` return
`EPERM` without allocating. One private 4,096-byte state page stores expected
worker count and a four-bit created mask. Each ordinal CASes its bit once and
never clears it. Any create failure is terminal; retry is forbidden.

After every PASS receipt, `__tetra_nptl_seal_workers_v1(C)` requires mask
`(1<<C)-1`, closes private create and makes the state page read-only. The broker
verifies that mapping before the common no-thread seccomp successor.

## 6. Exact clone and call-free child

The patch provides hidden assembly `__tetra_clone3_exact_v1`:

```c
long __tetra_clone3_exact_v1(
    const struct clone_args *args,
    size_t args_size,
    struct pthread *pd,
    const struct tetra_nptl_worker_desc_v1 *desc);

__attribute__((noreturn,visibility("hidden")))
void __tetra_start_thread_exact_v1(
    struct pthread *pd,
    const struct tetra_nptl_worker_desc_v1 *desc);
```

Before syscall 435, RDI points to the exact 88-byte `clone_args`, RSI is 88,
RDX is copied to R8, RCX is copied to R9 and RAX is 435. R8/R9 survive into the
child. The child requires RAX zero, exact R8/R9 and
`RSP=active_stack_base+2,097,152`, aligned to 16 bytes.

The call-free child sequence verifies descriptor, pad canary, RSP, RDSSP,
normal/shadow disjointness, FS/TLS self identity, SHSTK status and locked
mutation probes. It writes all 192 receipt bytes and release-publishes PASS.
Only then does it execute one direct local rel32 CALL to
`__tetra_start_thread_exact_v1`. Failure raw-writes one bounded diagnostic and
calls `exit_group(70)`. An impossible return executes `UD2`.

Between clone child return and the fixed CALL, selected bytes contain no CALL,
RET, indirect branch, PLT/GOT edge, relocation, TLS helper, stack write or RSP
adjustment. The independent decoder recomputes the rel32 target and proves PASS
dominates it.

The descriptor start routine is the hidden fixed
`__tetra_broker_worker_thunk_v1`; start argument is the immutable
ordinal/generation row. The first thunk instruction requires
`SSP=shadow_end-16`, matching the two fixed direct CALLs. Any different call
depth, indirect target or compiler-added edge rejects the image.

## 7. Cancellation-free start and join

`TETRA_NO_PTHREAD_CANCELLATION=1` removes the selected setjmp/cancellation
branch. Exact start validates the tuple, registers the robust list by raw
syscall, keeps catchable asynchronous signals blocked, disables rseq and calls
the fixed worker thunk directly. After a null normal return, it runs bounded
TLS/TSD cleanup, scrubs worker secret scratch, publishes EXITING and calls raw
`SYS_exit(0)`.

Kernel `CLONE_CHILD_CLEARTID` writes EXITED zero and wakes the join futex.
`__tetra_pthread_join_exact_v1` acquire-observes that kernel zero, validates a
null result, removes the NPTL user-stack row and frees dynamic DTV metadata
only. It never unmaps, resizes or scrubs the caller-owned reservation.

Public pthread join, timed/try join, detached state, pthread exit,
cancellation, setxid, returning signal handlers and worker-final-process state
are absent and reject in selected-symbol closure.

## 8. Pad canary and stack-clash closure

Raw entry obtains one 32-byte nonce with exact bounded `getrandom`. Main derives
each pad seed as SHA-256 over nonce, geometry digest, ordinal and
`tetra.pad.v1`, then zeroes the nonce before descriptor sealing. Pad bytes
repeat the 32-byte seed.

The child checks every pad byte before its first CALL. A worker checks before
dequeue, after processing, before result publication and at terminal join. A
mismatch exits group 70 without publishing output.

All selected glibc and AWS-LC C/C++ Code uses
`-fstack-clash-protection`. Dynamic alloca, VLA, alternate stacks, fibers and
native generators are unreachable. Rust frames crossing a page have decoded
page-touch probes. A frame above 65,536 bytes or an unprobed frame above 4,096
bytes rejects. Every handwritten assembly member has a static stack-delta and
probe manifest.

## 9. Shutdown tuple and lifecycle

The reactor is the sole reservation owner. After admission closes and rings
drain, it joins each worker through the hidden exact ABI, verifies kernel-zero,
receipt, TLS, queue, SSP and pad state, then scrubs active/tail/pad bytes.

For each reservation it builds one immutable
`BrokerStackUnmapAuthorityV1` tuple:

```text
abi_version:u32=1
struct_bytes:u32=72
ordinal:u32
worker_count:u32
generation:u64=1
reservation_base:u64
reservation_bytes:u64
join_receipt_sha256:u8[32]
```

The tuple is exactly 72 bytes, eight-aligned and little-endian, with no padding
or reserved byte. The field ranges are 0..3, 4..7, 8..11, 12..15, 16..23,
24..31, 32..39 and 40..71. Its generation and receipt are authenticated by
the reactor before one manifested raw munmap call. Workers cannot unmap. A
failed join/tuple proof retains mappings for process exit. A 64-, 71- or
73-byte object, padding, partial/repeated/early use or non-reactor unmap is
fatal before the syscall.

## 10. Canonical stack-authority preimage

The following UTF-8 bytes, including the final LF and no CR, are the only
canonical stack-authority preimage:

```text
schema=tetra.broker.worker-stack-geometry.v1
authority=TETRA-BROKER-WORKER-STACK-GEOMETRY-V1
decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
target=linux-x64
endian=little
page_size=4096
active_stack_bytes=2097152
shadow_stack_bytes=2097152
low_guard_bytes=65536
high_guard_bytes=65536
tls_tcb_tail_min=1
tls_tcb_tail_max=65536
page_pad_min=0
page_pad_max=4095
worker_count_formula=max(1,min(4,affinity_count,quota_count))
geometry|size=64|align=8|version=1
geometry|0|abi_size|u64=64
geometry|8|abi_version|u64=1
geometry|16|page_size|u64=4096
geometry|24|active_bytes|u64=2097152
geometry|32|tls_static_bytes|u64
geometry|40|tls_alignment|u64|max=4096
geometry|48|tcb_bytes|u64
geometry|56|tail_bytes|u64|max=65536
worker_desc|size=224|align=8|version=1
worker_desc|0|abi_size|u32=224
worker_desc|4|abi_version|u32=1
worker_desc|8|ordinal|u32
worker_desc|12|worker_count|u32=1..4
worker_desc|16|generation|u64=1
worker_desc|24|reservation_base|u64
worker_desc|32|reservation_bytes|u64
worker_desc|40|low_guard_base|u64
worker_desc|48|low_guard_bytes|u64=65536
worker_desc|56|active_stack_base|u64
worker_desc|64|active_stack_bytes|u64=2097152
worker_desc|72|tls_tcb_tail_bytes|u64=1..65536
worker_desc|80|page_pad_bytes|u64=0..4095
worker_desc|88|high_guard_base|u64
worker_desc|96|high_guard_bytes|u64=65536
worker_desc|104|start_routine|u64=fixed_hidden_thunk
worker_desc|112|start_arg|u64=immutable_worker_row
worker_desc|120|entry_receipt_ptr|u64
worker_desc|128|entry_receipt_generation|u64=1
worker_desc|136|geometry_digest|u8[32]
worker_desc|168|pad_canary_seed|u8[32]
worker_desc|200|reserved_zero|u8[24]=0
entry_receipt|size=192|align=8|version=1
entry_receipt|0|abi_size|u32=192
entry_receipt|4|abi_version|u32=1
entry_receipt|8|ordinal|u32
entry_receipt|12|worker_count|u32=1..4
entry_receipt|16|generation|u64=1
entry_receipt|24|descriptor_ptr|u64
entry_receipt|32|normal_base|u64
entry_receipt|40|normal_extent|u64=2097152
entry_receipt|48|entry_rsp|u64=normal_end
entry_receipt|56|shadow_base|u64
entry_receipt|64|shadow_extent|u64=2097152
entry_receipt|72|entry_ssp|u64=shadow_end
entry_receipt|80|pthread_pd|u64
entry_receipt|88|tls_self|u64
entry_receipt|96|status_word|u64=1
entry_receipt|104|disable_shstk_rc|i64=-1_EPERM
entry_receipt|112|enable_wrss_rc|i64=-1_EPERM
entry_receipt|120|geometry_digest|u8[32]
entry_receipt|152|reserved_zero|u8[32]=0
entry_receipt|184|state|atomic_u64=EMPTY0_PASS1
private_symbols=geometry,create_exact,seal_workers,join_exact,clone3_exact,start_exact
public_pthread_create=EPERM
public_pthread_join=unreachable
pthread_attribute=active_base,active_plus_tail,guard_zero
created_mask=one_page,four_bits,monotonic,sealed_read_only
clone3|nr=435|args_size=88|stack_size=2097152|legacy_fallback=false
child|rsp=active_end|ssp=shadow_end|first_call=direct_rel32_start_exact
child|pass_dominates_first_call=true|failure=raw_exit_group_70
thunk|entry_ssp=shadow_end_minus_16|call_depth=2
lifecycle|cancellation=false|setjmp=false|unwind=false|detached=false
join|kernel_cleartid_zero=acquire|required_result=null|mapping_retained=true
pad|seed=sha256_boot_nonce_geometry_ordinal_domain|check_each_boundary=true
stack_clash|c_flag=-fstack-clash-protection|rust_decoded_probes=true
stack_clash|max_frame=65536|max_unprobed_frame=4096|dynamic_rsp=false
unmap_tuple|size=72|align=8|version=1
unmap_tuple|0|abi_version|u32=1
unmap_tuple|4|struct_bytes|u32=72
unmap_tuple|8|ordinal|u32
unmap_tuple|12|worker_count|u32
unmap_tuple|16|generation|u64=1
unmap_tuple|24|reservation_base|u64
unmap_tuple|32|reservation_bytes|u64
unmap_tuple|40|join_receipt_sha256|u8[32]
unmap_tuple|padding=none|reserved=none|endian=little
unmap|owner=reactor|when=post_join_scrub|count=one|partial=false
invalidation=source,patch,toolchain,tls_layout,abi,selected_code,image,validator
```

Stack authority SHA-256:
`53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9`.

The digest never includes this prose, its own digest, a final image or report.
Outer image and evidence roots bind this digest and current document bytes.

## 11. Evidence and negative examples

V1-069C produces the geometry record, mapping/permission rows, private ABI
layouts, ptrace-captured clone arguments, entry receipts, decoded call-free CFG,
frame/probe manifest, join receipts and exact unmap tuples. V1-074 consumes the
same-image record. V1-084H repeats it on both CET_SS machines.

Negative evidence covers requested-size substitution, tail ±1, wrong alignment,
guard drift, public pthread use, duplicate ordinal, create after seal, wrong
clone size, legacy clone, pad mutation, first CALL before PASS, indirect target,
wrong R8/R9, stack touch before CALL, SSP depth drift, reachable cancellation,
missing stack probe, 64/71/73-byte unmap tuples, non-reactor unmap, partial
unmap and repeated tuple use.

Any producer verdict without independently parsed bytes is non-evidence.

## 12. Compatibility, provenance and change control

The compatible boundary is the exact authority ID, canonical digest, pinned
glibc maintenance commit, Rust toolchain, private ABI, selected Code closure and
same-image evidence. The old `pthread_attr_setstacksize` contract is stale and
has no adapter.

Provenance inputs:

- P92 ADR pre-promotion SHA-256:
  `9cd51ef006c18b1f9e2342067843dbe7e468028c4fbc603f1550b6fb4335521b`;
- glibc maintenance commit:
  `1c9988e52540c844928c6d93ff45305adc2c24a0`;
- normalized glibc archive:
  `667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525`;
- Linux 6.18.38 source:
  `ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045`;
- P96 independent review:
  `c44a02001c3dd6453982e65ac96f93b44ab31d22219be624e75b672b254b6bde`.

Changing geometry, field offset, symbol, source, patch, toolchain, stack probe,
join, unmap or validator requires a versioned successor, new negative corpus,
two internal independent reviews and full V1-069C/V1-074/V1-084H descendant
invalidation. Historical reports remain archived but cannot be promoted.
