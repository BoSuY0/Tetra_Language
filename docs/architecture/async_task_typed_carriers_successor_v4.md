# Async Task typed-carrier successor v4

Version: 4, dated 2026-10-15. Status: `UNSELECTED_CONTRACT`.

This successor defines typed result carriers for route A. It does not select a runtime,
admit source, lift `ASYNCV2001` or `ASYNCV1001`, create a final-image permit, or change a
frozen predecessor. Allocator and compiler performance work are outside its scope.

## 1. Authority and exact predecessor clauses

The direct predecessors are unchanged:

- `async_native_admission_lifetime_successor_v3.md`: **Exact admitted continuation**,
  **Frame ownership transaction**, **Claim and terminal paths**, **Borrow lifetime proof**,
  **Compiler and runtime integration**, and **Required evidence**.
- `task_owned_result_native_source_successor_v3.md`: **Source and result identities**,
  **Protected leaf convention**, **Immutable native candidate**, **Handoff, finalization,
  join and teardown**, and **Admission and acceptance**.

Their frozen predecessors and applicable exact clauses are also unchanged:

- `async_owned_suspension_successor_v2.md`: **Ownership at suspension**, **Completion,
  failure and cancellation**, **Borrow proof**, **Current implementation boundary**, and
  **Required native acceptance**.
- `task_owned_result_successor_v2.md`: **First carrier**, **Entry and ownership proofs**,
  **Publication and teardown**, **Native owner-route proof boundary**, and **Required
  acceptance before source admission**.
- `memory_language_api_v1.md` sections 4 **Safe ownership and destruction**, 7 **Hidden
  Memory CallABI v3**, 8 **Provider terminology and authority lifecycle**, and 9
  **Ownership, lifecycle and concurrency**.
- `actor_task_program_registry_v1.md` section 3 **Source eligibility and semantic inputs**
  and section 9 **Digest contracts**.
- `actor_language_api_v1.md` sections 6 **Ownership and semantic rules**, 7
  **Sendability and remote ownership**, 8 **Frozen Linux-x64 physical ABI**, 10
  **Task-result transfer state**, 11 **Compatibility and migration**, and 12 **Negative
  tests and evidence**.
- `actor_task_entry_abi_v1.md` sections 6.2 **Linux-x64 function signatures**, 6.3
  **ActorTaskRuntimeCallV1**, 6.4 **ActorTaskCallShapeV1**, 6.5 **Immutable shape-table
  envelope**, 6.6 **Exact operation presence table**, 7 **Pointer, absent-field and span
  rules**, 8 **Validation and ownership linearization**, and 11 **Scope and Task-specific
  semantics**.
- `actor_task_program_dispatch_v1.md`: **Logical identity and specialized entry leaves**,
  **Exact execution-context authentication**, **Sole trusted caller and trampoline
  contract**, **Linker-only built-in provider permit**, **Provider edge manifests and
  startup bootstrap**, and **Full byte-bound leaf directory**.
- `actor_task_program_dispatch_v2.md`: **Successor integration boundary**, **Query proof**,
  **Exact physical ABI v1**, **Provider-bound dispatch plan v3**, and **Fail-closed linker
  prerequisite**.
- `actor_runtime_v1.md` sections 6 **ActorSlot and lifecycle**, 15 **Shutdown and stuck
  I/O**, 16 **Required negative evidence**, and 17 **Evidence and invalidation**.
- `actor_runtime_integrated_v1.md` sections 6 **Canonical terminal-inventory entry**, 7
  **Six independent terminal-group contracts**, 8 **Runtime-handle terminal receipt**, 10
  **Lifecycle, ownership and evidence ordering**, and 17 **Evidence gates**.
- `execution_kernel_v1.md` sections 5-7, sections 8.7-8.8 for `WorkerBindingV1` and
  `WorkerLocalV1`, section 10 **Memory ordering and parking**, and section 11
  **Lifecycle**.
- `runtime_object_trust_manifest_v1.md` sections 7 **Selected trust model**, 8
  **Ownership and lifecycle**, 11 **Manifest digest and immutable trust root**, 21
  **Positive evidence gates**, and 22 **Invalidation and change control**.
- `runtime_object_trust_native_origin_successor_v2.md`: **Source ownership and root**,
  **Finite native-origin sites**, **Witness and live authority boundary**, and **Refusal
  and required evidence**.
- `memory_runtime_default_selection_successor_v1.md`: **Policy** and **Observable
  compatibility and acceptance**.

The v3 `TaskSourceCandidateV3`, its 128-byte content, its 136-byte reserve, and its owned
`[]u8` route stay byte-identical. This document adds a distinct ABI-v4 candidate. It does
not reinterpret an ABI-v3 field. The separate
`task_owned_result_native_source_successor_v4.md` only corrects post-validator activation.

## 2. Canonical source slots and carrier sidecars

This contract applies to linux-x64 SysV. A carrier has alignment 8. Its source span uses
8-byte CallABI slots. Unused high bits and inactive bytes are zero.

- An `i32`, `u32`, `Bool`, `u16`, `u8`, or enum tag occupies one slot. Its value is in the
  low source-width bits. The remaining bits are zero. `Int` is signed i32.
- A slice or `String` view has `pointer:u64` followed by `length:u64`. Length is in
  `0..INT32_MAX`; its high 32 bits are zero.
- A struct concatenates fields in declaration order. `Box<T>` adds no header.
- A monomorphized generic substitutes its exact type before layout. It adds no runtime tag.
- An enum has its ordinal in slot zero, followed by the largest case payload. Payload fields
  use declaration order. Inactive payload slots are zero.
- An optional has its payload first and its final slot is `none=0` or `some=1`. A `none`
  payload and every sidecar for it are zero.

After the source span, the carrier appends three sidecar groups:

1. one `allocation_token:u64` for each possible owned allocation leaf;
2. one 24-byte `ViewProofV4` for each possible view leaf; then
3. one 24-byte `AffineProofV4` for each possible legacy affine leaf.

Leaf paths use depth-first declaration order. Enum cases use ordinal order. Optional payload
paths precede the optional tag. Each sidecar group preserves that path order. An inactive
sum path has a zero sidecar. Active owned tokens are nonzero.

If `S`, `O`, `V`, and `A` are source slots, owned leaves, view leaves, and affine leaves:

```text
carrier_bytes = 8*S + 8*O + 24*V + 24*A
carrier_align = 8
```

`ViewProofV4` is exact:

| Offset | Field |
| ---: | --- |
| 0 | kind u32: static=1, parent-retained=2 |
| 4 | reserved u32 = 0 |
| 8 | lease handle u64; zero only for static |
| 16 | lease generation u64; zero only for static |

`AffineProofV4` is exact:

| Offset | Field |
| ---: | --- |
| 0 | kind u32: legacy-task-i32=1, actor=2, legacy-task-group=3 |
| 4 | reserved u32 = 0 |
| 8 | carrier claim u64, nonzero |
| 16 | carrier claim generation u64, nonzero and nonwrapping |

The affine claim identifies a move obligation. It is not a Task generation, Actor generation,
allocation token, lease, or source-visible handle. Copying a source handle cannot copy it.

The exact 64-byte immutable lease row is:

| Offset | Field |
| ---: | --- |
| 0 | kind u32: static=1, parent-retained=2 |
| 4 | reserved u32 = 0 |
| 8 | lease handle u64 |
| 16 | lease generation u64 |
| 24 | parent owner handle u64 |
| 32 | parent owner generation u64 |
| 40 | source allocation token u64 |
| 48 | source pointer u64 |
| 56 | source logical bytes u64 |

A static row has zero lease, parent, and token fields. Its pointer range must be inside the
exact immutable static mapping. A parent-retained row has nonzero identity fields. Its pointer
range and token must match one initialized parent owner. A lease is a lifetime obligation,
not an allocation owner or allocation birth.

The carrier-layout identity binds the monomorphized type digest, source-slot offsets, every
sum discriminator, all sidecar offsets, leaf paths and guards, release descriptors, lease
operations, affine drop operations, size, and alignment. A type name or slot count alone is
not a carrier identity.

## 3. Typed candidate and publication

`TaskTypedSourceCandidateV4` has a fixed 208-byte header and 8-byte alignment:

| Offset | Field |
| ---: | --- |
| 0 | ABI u32 = 4 |
| 4 | header bytes u32 = 208 |
| 8 | outcome u32: success=1, source_failed=2, construction_failed=3, cancelled=4 |
| 12 | reserved u32 = 0 |
| 16 | owner handle u64, ActorSlot ordinal plus one |
| 24 | complete nonzero Task generation u64 |
| 32 | result descriptor digest, 32 bytes |
| 64 | checked error descriptor digest, 32 bytes; zero only when nonthrowing |
| 96 | exact transfer-plan digest, 32 bytes |
| 128 | active carrier-layout digest, 32 bytes |
| 160 | active carrier offset u32 |
| 164 | active carrier bytes u32 |
| 168 | transfer-row offset u32 |
| 172 | transfer-row count u32 |
| 176 | lease-row offset u32 |
| 180 | lease-row count u32 |
| 184 | total candidate bytes u64 |
| 192 | typed detail u64 |
| 200 | reserved u64 = 0 |

For `success` and `source_failed`, the active carrier starts at 208. Transfer rows follow the
carrier and lease rows follow the transfer rows. Each transfer row is the frozen 48-byte
`TaskResultTransferEntryV1`. Counts are at most 256. Checked addition and multiplication must
prove all spans ordered, aligned, in capacity, nonoverlapping, and within Task result limits.

Active transfer rows contain only active owned leaves, in carrier leaf order. Each row's token
equals its carrier sidecar. Pointer, source domain, authority, logical bytes, and flags must
match the exact whole allocation. Interior and envelope flags are zero. Active lease rows
contain only active view leaves, in carrier leaf order, and match each `ViewProofV4`.

On success, the active digest is the result carrier digest and detail is zero. On
`source_failed`, it is the error carrier digest and detail is zero. On construction failure or
cancellation, all active digests, offsets, bytes, and row counts are zero, total bytes is 208,
and detail is the checked packed Memory status or closed cancellation cause. The outcome is
written last. The candidate is immutable after handoff and is not public completion authority.

The scheduler validates the candidate and converts it to the frozen public Task result. The
public span contains the same carrier bytes. Allocation transfer rows remain the frozen rows.
Lease ownership and affine claims move with the carrier; a join does not create replacements.
BUSY or budget refusal leaves the Task, candidate, owners, leases, and claims byte-identical.

## 4. Scalar, optional, Box, generic, and typed-error carriers

The exact set-6 scalar layouts are:

| Carrier | Size | Fields |
| --- | ---: | --- |
| `Int` or a no-payload error enum | 8 | scalar or ordinal at 0 |
| `Int?` | 16 | payload at 0; optional tag at 8 |
| `Box<Int>` | 8 | `value` at 0 |
| `Box<Int?>` or monomorphized `T=Int?` | 16 | payload 0; optional tag 8 |
| monomorphized `T=Int` | 8 | substituted `Int` at 0 |

These carriers have no allocation token, lease, or affine claim. Constructing a scalar is not
an allocation birth. The active Task candidate owns only its envelope and frame obligations.

A throwing function uses `source_failed`, never a scalar status substituted for `E`. Its active
span has the checked `E` layout and descriptor. `try await` moves that exact carrier to the
catch or propagation path. Success contains no error carrier. Failure contains no success
carrier. Cancellation contains neither.

Before publication, unwind destroys constructed fields in reverse order. After publication,
the Task result owns the active scalar or error carrier until committed transfer or drop. An
unobserved scalar needs no payload release, but its result envelope and frame still release.
The same rules apply to scalar fields inside optional, Box, struct, enum, and generic layouts.

Typed errors that contain owned, view, or affine leaves use the corresponding sidecars and
terminal rules below. A package cannot use those error shapes before that leaf family has its
own native acceptance.

## 5. Owned and borrowed collection carriers

The direct owned slice carrier is 24 bytes, alignment 8: pointer at 0, length at 8, and the
same allocation token at 16. This reaffirms the v3 owned `[]u8` carrier and applies the same
layout to owned `[]i32` and owned `[]u16`. Logical bytes are `length`, `4*length`, and
`2*length`,
respectively, with checked arithmetic.

The plan's exact wrapped collection layouts are:

| Carrier | Size | Fields |
| --- | ---: | --- |
| `[]i32?` | 32 | pointer 0, length 8, tag 16, token 24 |
| `Box<[]i32>` or any one-field owned slice struct | 24 | pointer 0, length 8, token 16 |
| generic `T=[]i32` | 24 | pointer 0, length 8, token 16 |
| `SliceRoute` | 32 | ordinal 0, payload pointer 8, length 16, token 24 |
| borrowed `[]bool` | 40 | pointer 0, length 8, `ViewProofV4` at 16 |

The allocator births each owned backing allocation. Suspension, the candidate, the published
result, and the caller successively own the same token. Each committed edge is a move, not a
birth. The final owner releases it once. Even an empty owned slice needs its exact allocation
and token. A forged zero-byte allocation or replacement token is forbidden.

P5's borrowed `[]u8` input uses the same parent lease row in its retained frame. It is not a
borrowed result, creates no allocation owner, and adds no token to the owned result carrier.

A borrowed `[]bool` has no allocation token or transfer row. The producer obtains an exact
parent lease before publication. Join moves the same lease. The last carrier holder releases
the lease; only the parent owner can later release its allocation. Failure, cancellation,
unobserved result, and unwind release a held lease after excluding all readers.

Optional and enum guards control which tokens or leases are live. Refusal before committed
child invocation leaves argument ownership with the caller. After committed invocation, the
child owns consumed arguments and either moves an active result/error leaf or releases it.

## 6. String-view carriers

`String` is a view here. Its direct, generic, and one-field Box carriers are 40 bytes:
pointer at 0, length at 8, and `ViewProofV4` at 16. `String?` is 48 bytes: pointer at 0,
length at 8, optional tag at 16, and `ViewProofV4` at 24. Throwing forms use the same success
layout and the separate typed-error outcome.

Static String views use kind 1 and no lease birth. Parent-retained views use kind 2. The
producer births one checked lease, and each transfer moves that lease without creating another.
The parent frame and dependency chain remain retained until every reader and lease ends.

No String carrier creates, copies, or transfers allocation ownership. An owned String cannot
be relabeled as this view. A caller local, raw pointer, nearby stack frame, or matching bytes is
not a lifetime proof. Nested `try await` must release the selected error or view lease on every
unwind path before releasing the retained parent and then the frame.

## 7. Legacy affine handle carriers

The source spans remain their legacy layouts:

| Type | Source size | Exact source fields |
| --- | ---: | --- |
| `task.i32` | 16 | low-u32 legacy task handle at 0; low-i32 spawn error at 8 |
| `actor` | 16 | actor slot/route word at 0; actor generation u64 at 8 |
| `task.group` | 8 | low-u32 one-based legacy group handle at 0 |

High bits are zero. A live `task.i32` has a nonzero handle and zero spawn error. The `actor`
word uses actor slot in low 32 bits and route index in high 32 bits. `task.group` has no full
TaskScope generation. None of these types is the full-generation, scope-subordinate `Task`.

One `AffineProofV4` follows each possible affine leaf. Thus direct `task.i32` and `actor`
carriers are 40 bytes, and direct `task.group` is 32 bytes. Optional carriers are 48, 48, and
40 bytes. A one-field Box or generic instance has the same size as its direct carrier. A
one-case payload enum adds one tag slot, for 48, 48, and 40 bytes.

The originating legacy spawn, actor, or group operation births the resource right. Creating
an async carrier moves that right and installs one carrier claim; it does not birth another
resource. Success moves the same source bits and claim. Failure or cancellation invokes the
exact legacy drop descriptor after readers stop. An actor drop consumes the local affine right
without stopping the actor. A task drop cancels and drains its legacy task. A group drop
cancels, drains, and closes the group. P8 must supply those exact terminal paths; a full-v1
Task, TaskScope, or typed Actor adapter cannot substitute.

An unobserved result is dropped by the retained Task owner. Caller unwind after transfer drops
the caller's claim. A committed move clears the source claim first. Duplicate moves, copied
claims, stale legacy rows, kind substitution, or a second drop are fatal ownership faults.

## 8. Common terminal ordering

One authenticated claim selects resume, success, `source_failed`, cancellation, or destroy.
The winner excludes readers before any payload, lease, affine, or frame release.

1. Cancellation before candidate publication cleans child arguments, leases, affine rights,
   other frame entries, and the frame. It publishes no result carrier.
2. If cancellation wins after candidate commit but before public publication, it drops the
   active carrier in reverse guarded order, then publishes `cancelled`.
3. Once success or `source_failed` is public, later cancellation cannot relabel it. The result
   stays producer-owned until join or Task/scope drop.
4. Once join commits, cancellation and producer teardown cannot release moved owners, leases,
   errors, or affine rights. Caller cleanup has sole authority.
5. Unwind releases active sidecars in reverse leaf order, then ordinary retained entries, and
   the frame last. A release contradiction is fatal and retains evidence.

## 9. Corpus mapping and required evidence

All 22 plan roots were inspected. Sets 1-5 use the v3 scalar/frame route. Sets 18-22 need the
separate pointer and `inout` successors. This contract maps only these candidate sets:

| Set | Root package | Carrier authority |
| ---: | --- | --- |
| 6 | `compiler_async_optional_pack` | P4 scalar, optional, Box, generic, typed error |
| 7 | `compiler_async_slice_memory_pack` | P5 existing owned `[]u8` plus lease use |
| 8 | `compiler_async_slice_lane_memory_pack` | P6 wide owned slices and borrowed `[]bool` |
| 9 | `compiler_async_slice_shape_pack` | P6 optional, generic, struct, and enum slices |
| 10 | `compiler_async_string_memory_pack` | P7 direct, Box, throwing String views |
| 11 | `compiler_async_optional_generic_string_pack` | P7 optional and generic String views |
| 12 | `compiler_async_resource_pack` | P8 optional handles |
| 13 | `compiler_async_resource_wrapper_pack` | P8 Box and enum handles |
| 14 | `compiler_async_generic_resource_pack` | P8 generic handles |
| 15 | `compiler_async_throw_resource_pack` | P8 optional handles and typed errors |
| 16 | `compiler_async_throw_resource_wrapper_pack` | P8 wrappers, errors, unwind |
| 17 | `compiler_async_throw_generic_resource_pack` | P8 generics, errors, unwind |

No set unlocks from documentation. Each selected package must add checked-source and PLIR
mutation tests for every header, descriptor, offset, count, tag, inactive byte, token, lease,
claim, generation, and reserved field. It must reject wrong generic instances, field or case
order, token duplication, interior pointers, overflow, stale parents, early parent release,
static-range substitution, invented String ownership, copied affine claims, and legacy/full-v1
handle substitution.

Native tests must cover success, `source_failed`, cancellation before and after candidate
publication, resume/cancel races, unobserved results, parent and caller unwind, BUSY, budget
refusal, stale handles, and double claim/drop. They must execute compiled Tetra on the real
provider for 1,000 and 2,000 cycles. Exact-smaps RSS at 2,000 must be at most 512 KiB above
1,000 and below 1,600,000 KiB. Allocation and lease traces must balance, moves must not count
as births, all affine terminal claims must complete, and nothing may remain live at exit.

All six terminal groups and the consumed final-image permit must pass. Each named root must
match its planned exit, stdout, and stderr. Every program built by the comparison CLI must keep
identical default build and native observables. Negative evidence must retain `ASYNCV2001` and
`ASYNCV1001` for every carrier whose package or complete authority chain is absent.

## 10. Exact projection

The following UTF-8 lines, including the final LF and excluding the fences, are the exact
projection for this contract:

```text
schema=tetra.async-task.typed-carriers.successor.v4
version=4
date=2026-10-15
status=UNSELECTED_CONTRACT
target=linux-x64-sysv
carrier_align=8
source_slot_bytes=8
source_layout=struct_fields;enum_tag_first;optional_tag_last;generic_monomorphized
sidecars=owned_token_u64_then_view_proof24_then_affine_proof24
carrier_bytes=8*S+8*O+24*V+24*A
view_kinds=static1,parent_retained2
affine_kinds=legacy_task_i32_1,actor2,legacy_task_group3
lease_row_bytes=64
candidate_header_bytes=208
candidate_outcomes=success1,source_failed2,construction_failed3,cancelled4
candidate_commit=outcome_last
transfer_row_bytes=48
transfer_limit=256
logical_byte_limit=8388608
owned_slice=pointer_u64,length_u64,allocation_token_u64
borrowed_bool=pointer_u64,length_u64,view_proof24
string_view=pointer_u64,length_u64,view_proof24
legacy_task_i32=handle_low_u32,error_low_i32,affine_proof24
actor=slot_route_u64,generation_u64,affine_proof24
legacy_task_group=handle_low_u32,affine_proof24
publication=producer_owned_until_committed_move_or_drop
selection=none
```

Changing any projection line, field layout, discriminator, sidecar rule, terminal order, or
set mapping requires another successor. This document alone grants no selection, admission,
or final-image permit.
