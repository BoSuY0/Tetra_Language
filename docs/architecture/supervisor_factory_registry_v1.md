# Tetra Supervisor Factory Registry v1

Status: `DECIDED`

Decision ID: `TD-005-SF`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document is the versioned child authority for the v1 supervisor factory
source form, immutable registry, direct dispatch, construction ownership and
readonly application image. It is subordinate to TD-005, TD-005-L and
TD-005-RS. It specifies implementation work; it is not evidence that the
compiler, linker or runtime already implements the contract.

## 1. Problem and current observed state

TD-005-RS packages as many as 65,536 immutable configuration bytes for a
restart factory, but its inspected factory initializer has type `() -> S`.
Consequently the bytes cannot deterministically affect the constructed state.
The same authority refers to a readonly program registry without defining the
registry layout, dispatch ABI, state-result ownership or exact rollback rule.

The inspected object and executable formats cannot make that claim true:

- TOBJ v7 has `Code` and one `Data` byte region but no readonly data region;
- `RelocDataDisp32` addresses that single data region;
- the Linux-x64 ELF writer emits one RX and one RW `PT_LOAD`;
- memrt intentionally places its mutable process root in `Data` and performs
  atomic lifecycle writes there.

Changing all existing `Data` to readonly would corrupt memrt. Keeping the
factory image writable would permit configuration, descriptor or registry
substitution after validation. A distinct object-format and linker region is
therefore required.

## 2. Provenance, source digests and review evidence

The decision was produced on branch `main`, source commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`, tree
`300ee930075d23b3bb2ee1b5cfa7aeb5e2dfae9c`. The worktree was dirty. Existing
user-owned modifications and six deleted `dumps/*` files were not changed.

Inspected exact source bytes:

- `docs/architecture/actor_relations_supervision_v1.md`:
  `8c8a340297e17f4f5d2c860cab9e3159e5a8ab9ab9ffb65b7cd743882d1fa89c`;
- `docs/architecture/actor_runtime_v1.md`:
  `9299d077346270407d0666e9bc153680460cf1c586de4f3ba200fe2e1e6b29da`;
- `docs/architecture/memory_language_api_v1.md`:
  `e55bef51a2dca982698cf45b44af969565c5e4983dc31b11af73cfdf67801b50`;
- `docs/architecture/execution_kernel_memrt_binding_v1.md`:
  `4c21c4eca584caa3eea47e0884526148a5cbdde02db295c164d4577c9390f64e`;
- `docs/architecture/actor_language_api_v1.md`:
  `e1b3b0eb60490371499889dbdc4ae5bd03b2b60f6d823a70c1b041dd5fb499cb`;
- `compiler/internal/format/tobj/object.go`:
  `b159050fc5955ef638a0e7aeae7bef71f621468d802503fa0dcf41fc5b432317`;
- `compiler/internal/format/elf/elf.go`:
  `3f0fe228a55177449c80624add7534d76961890a1f8aed424862ce4521b9a8a6`;
- `compiler/internal/linker/linkcore/linkcore.go`:
  `7a7079a477f2c6452b7ba8f3dd88e33eeae4bd3225bb6ad1d7c420d42b370693`;
- `compiler/internal/buildruntime/memrt/linux_x64_v2.go`:
  `51af0a3bb51edcd418d04732f4e8adaebea4187079d8c96a99456061c4e85ddc`.

Independent exact-design reviewer agent ID is
`/root/factory_web_kernel_rebuttal`. Prior Actor feasibility and ownership
constraint review inputs are `/root/p15_feasibility_critic` and
`/root/p04_memory_tls_abi`. The adjudicator is `/root`. These are internal
swarm identities, not human signatures or publication approvals.

## 3. Hard constraints

1. A factory receives its exact compiler-packaged configuration as an
   immutable borrow and cannot obtain configuration from ambient state.
2. A returned Actor state is monomorphic, owned and valid after the factory
   returns; no configuration borrow escapes into it.
3. A factory cannot suspend, capture an environment or execute I/O, Actor,
   Surface, network, clock, random or unsafe-FFI effects.
4. Runtime dispatch validates the complete factory identity and uses only a
   compiler-generated direct call. No writable function pointer exists.
5. Registry rows, supervisor specs, configuration and referenced descriptors
   are physically readonly for the Linux-x64 v1 Actor runtime.
6. Mutable runtime state, including the memrt process root, remains RW.
7. Construction transfers exactly one owner or none. Every rollback either
   invokes the exact state release descriptor once or proves that no state was
   produced.
8. Counts, extents, alignment and additions are checked before address
   formation, allocation, construction or publication.
9. ABI mismatch, corruption or uncertain construction ownership fail-stops;
   only proven prepublication resource exhaustion is retryable.
10. All object, linker and runtime evidence is invalidated by a producer,
    layout, digest, descriptor or protection change.

## 4. Affected modules and contracts

Normative consumers include TD-005-RS source grammar and supervisor image,
TD-005-L borrow/ownership checking, compiler parsing/type checking/lowering,
TOBJ encoding, linkcore relocation, Linux ELF, PE and Mach-O writers, Actor
runtime construction, generated ReleaseDescriptor records, V1-068 evidence
and every release artifact containing the registry.

The intended implementation paths are existing compiler format/linker trees
and the V1-068 Actor source/runtime paths. Paths named by the roadmap but not
yet present remain `New`; this decision does not claim that they exist.

## 5. Alternatives and weighted decision matrix

Weights are memory safety/correctness 30, fail-closed security 20, single
ownership 15, bounded verification 15, compatibility 10, performance 5 and
implementation cost 5.

| Alternative | Correct | Secure | Owner | Verify | Compat | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Borrow-config factory, direct switch and RData | 30 | 20 | 15 | 15 | 8 | 5 | 3 | **96** |
| Zero-argument factory plus ambient config lookup | 12 | 7 | 4 | 5 | 9 | 4 | 4 | 45 |
| Function-pointer registry in writable data | 21 | 4 | 9 | 7 | 8 | 5 | 5 | 59 |
| Generic, async or capturing factory objects | 11 | 5 | 2 | 3 | 5 | 3 | 4 | 33 |

The first design is selected. Ambient lookup makes the packaged bytes
non-authoritative. A writable pointer table permits target substitution.
Generic, async or capturing factories introduce erased layout, suspension and
hidden lifetime owners that the restart protocol cannot validate.

## 6. Selected design: frozen source form and compiler rules

The TD-005-RS declaration grammar remains:

```text
ActorRestartFactoryDecl :=
  "actor_restart_factory" IDENT "<" TYPE "," TYPE ">" "="
  IDENT "," IDENT "," StaticBytesLiteral ";"
```

After ordinary name and type resolution, the first identifier must name one
top-level function with this exact monomorphic type:

```tetra
(config: borrow []UInt8) -> S
```

The second identifier remains the exact `ActorEntry<S,M>`. The factory
function has no type parameters of its own, is synchronous, non-throwing and
zero-capture. It cannot read mutable globals, environment, time or randomness,
cannot spawn or communicate with Actors, and cannot call I/O, network, Surface
or unsafe FFI. Only deterministic construction and the frozen memory/island
allocation effects are admitted.

The borrow exists only for the dynamic extent of the direct factory call. The
compiler rejects storage in `S`, a global, Task, closure, Actor message,
external resource or return side channel. If `S` needs configuration bytes,
the factory makes an owned copy charged to the provisional child domain.

`StaticBytesLiteral` remains at most 65,536 decoded bytes. Its digest is:

```text
SHA-256(
  UTF8("tetra.supervisor.packaged-config.v1\0") ||
  LE32(config_bytes) || config
)
```

Factory identity is deliberately two-stage so ID assignment is acyclic. The
compiler first emits this ID-independent key:

```text
factory_key_digest = SHA-256(
  UTF8("tetra.supervisor.factory-key.v1\0") ||
  initializer_logical_digest[32] || entry_logical_digest[32] ||
  state_descriptor_digest[32] || message_descriptor_digest[32] ||
  packaged_config_digest[32]
)
```

The linker retains the exact 160-byte concatenated key preimage, sorts unique
keys by unsigned `factory_key_digest` and assigns ordinal `i` the ID
`0x1000+i`. Identical preimages deduplicate to one registry row. Equal key
digests with different preimages are a deterministic collision link error;
neither source order nor a secondary tie-breaker is allowed. More than 4,096
unique preimages is a link error before image emission.

Only after assignment does the linker compute the final identity:

```text
factory_digest = SHA-256(
  UTF8("tetra.supervisor.factory.v1\0") ||
  LE32(factory_registry_id) || factory_key_digest[32]
)
```

Thus `factory_key_digest -> factory_registry_id -> factory_digest` is the sole
dependency direction. The final digest never feeds ID assignment, and a
compiler object cannot claim a final factory digest before link assignment.

## 7. TOBJ v8 readonly-data contract

TOBJ object version 8 adds `RData []byte` between `Code` and mutable `Data` in
the wire order. Lengths are u32 little-endian and checked against remaining
bytes before allocation. It also adds the sorted typed contract table and
section-tagged symbols frozen by
`docs/architecture/object_contract_digest_table_v1.md`. Version 8 adds:

```text
RelocRDataDisp32 = 7
```

`RelocDataDisp32=3` and `RelocDataAbs32=5` continue to target mutable `Data`.
`RelocRDataDisp32` is valid only in code and resolves a signed RIP-relative
32-bit displacement. Empty name selects same-object RData; the reserved
`__tetra_object_contract_digest_table_v1` name selects the linker-emitted
sealed union; any other name must resolve uniquely to an RDATA symbol. CODE,
DATA, overflow and user definition of the reserved symbol reject. Only a CODE
symbol may carry a callable signature.

Linkcore merges Code, RData and Data independently in input order. Code
contributions align to 16; RData and Data contributions align to 64; all
padding is zero and enters the section digest. It emits separate region
bases and relocation result classes. Supervisor registry headers, rows,
configuration, specs and state/message/release descriptors are RData. The
memrt process root and all lifecycle/control words remain Data.

Linux-x64 ELF uses base `0x400000`, page size 4,096 and exactly three load
descriptors. `text_file_offset=64+3*56=232`;
`rdata_file_offset=align_up(text_file_offset+text_bytes,4096)`; and
`data_file_offset=align_up(rdata_file_offset+rdata_bytes,4096)`. The load
classes are headers-plus-text RX, RData R-- and Data RW-, with no overlapping
virtual page and no writable alias. PE maps RData to `.rdata` and Data to
`.data`; Mach-O maps them to `__TEXT,__const` and `__DATA,__data`.

TOBJ v7 and any cached object with a different version fail with stable
rebuild-required diagnostics. V1 release linking performs no implicit v7-to-v8
conversion because v7 cannot prove whether bytes were intended mutable.

## 8. Registry and row ABI

`SupervisorFactoryRegistryHeaderV1` is 192 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `header_bytes:u32 = 192` |
| 8 | `row_bytes:u32 = 384` |
| 12 | `row_count:u32`, `0..4096` |
| 16 | `rows_rdata_offset:u64` |
| 24 | `rows_bytes:u64 = row_count*384` |
| 32 | `config_region_offset:u64` |
| 40 | `config_region_bytes:u64` |
| 48 | `registry_digest[32]` |
| 80 | `dispatch_logical_digest[32]` |
| 112 | `call_abi_digest[32]` |
| 144 | `object_format_digest[32]` |
| 176 | `reserved_zero[16]` |

`SupervisorFactoryRegistryRowV1` is 384 bytes aligned to 64:

| Offset | Field |
| ---: | --- |
| 0 | `factory_id:u32` |
| 4 | `flags:u32 = 0` |
| 8 | `config_rdata_offset:u64` |
| 16 | `config_bytes:u32` |
| 20 | `state_align:u32` |
| 24 | `state_bytes:u64` |
| 32 | `state_max_bytes:u64` |
| 40 | `state_descriptor_rdata_offset:u64` |
| 48 | `result_min_bytes:u64` |
| 56 | `reserved_zero_u64:u64` |
| 64 | `initializer_logical_digest[32]` |
| 96 | `entry_logical_digest[32]` |
| 128 | `state_descriptor_digest[32]` |
| 160 | `message_descriptor_digest[32]` |
| 192 | `packaged_config_digest[32]` |
| 224 | `factory_digest[32]` |
| 256 | `dispatch_case_digest[32]` |
| 288 | `call_abi_digest[32]` |
| 320 | `factory_key_digest[32]` |
| 352 | `reserved_zero[32]` |

Rows are strictly increasing by factory ID and IDs are unique.
`config_bytes<=65536`; `state_align` is a power of two in `1..16`;
`state_bytes<=state_max_bytes<=8388608`. Every checked extent lies wholly in
the same RData image. The maximum complete image is 270,008,512 bytes:
192 header bytes, 4,096 rows and 4,096 maximum configurations. Padding is
included in its checked extent and must be zero.

`result_min_bytes` is exactly 256. The row's key and final digest are
recomputed from the exact retained preimage and assigned ID. The
`dispatch_case_digest` is:

```text
init_leaf_digest = SHA-256(
  UTF8("tetra.supervisor.factory-init-leaf.v1\0") ||
  initializer_logical_digest[32] || state_descriptor_digest[32] ||
  call_abi_digest[32]
)
drop_leaf_digest = SHA-256(
  UTF8("tetra.supervisor.factory-drop-leaf.v1\0") ||
  state_descriptor_digest[32] || call_abi_digest[32]
)
dispatch_case_digest = SHA-256(
  UTF8("tetra.supervisor.factory-case.v1\0") ||
  LE32(factory_registry_id) || factory_digest[32] ||
  init_leaf_digest[32] || drop_leaf_digest[32]
)
```

It binds the compiler-generated init and reverse-drop leaves for that exact
monomorphic state descriptor. A row whose two generated leaves do not both
match this identity is a stale object and rejects at link time.

Rows are packed in ascending assigned ID. Their configurations are packed in
the same order into the config region, each start 64-aligned; inter-config and
final padding is zero. The row stores the exact absolute RData offset, while
the header stores the checked bounding region. A zero-byte config stores the
current aligned cursor and consumes no payload bytes. State descriptors remain
separate RData objects and their offsets must resolve to the exact digest-bound
descriptor extent.

`registry_digest` is:

```text
SHA-256(
  UTF8("tetra.supervisor.factory-registry-image.v1\0") ||
  header_bytes[0..191] with registry_digest[48..79] zero ||
  row_bytes[0..rows_bytes-1] ||
  config_region_bytes[0..config_region_bytes-1]
)
```

The header and every row `call_abi_digest` equal the frozen Memory hidden
CallABI v3 digest
`b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e`.
The loader recomputes the registry, switch, key, final, case, config, state and
object-format digests before any worker or supervisor exists. A disagreement
is a startup link/image failure; runtime never repairs or registers a row.

`SupervisorChildSpecV1` retains size 384. Offset 260, formerly reserved,
becomes `factory_registry_id:u32`. It is a valid factory ID when
`IS_SUPERVISOR` is clear and zero when `IS_SUPERVISOR` is set. The spec digest
preimage includes this field.

## 9. Direct-switch dispatch and result ABI

The runtime builds one exact `SupervisorFactoryInvocationV1`, 384 bytes aligned
to 64. INIT and DROP use the same layout so every construction identity and
Memory owner is checked by one parser:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 384` |
| 8 | `operation:u32`, INIT=1 or DROP=2 |
| 12 | `reserved_zero_u32:u32` |
| 16 | `factory_registry_id:u32` |
| 20 | `state_align:u32` |
| 24 | `call_sequence:u64` |
| 32 | `supervisor_ref:ActorRefV1` |
| 48 | `provisional_child_ref:ActorRefV1` |
| 64 | `child_binding:MemoryDomainBindingV1` |
| 80 | `config_rdata_ptr:u64` |
| 88 | `config_bytes:u64` |
| 96 | `result_ptr:u64` |
| 104 | `result_capacity:u64` |
| 112 | `owned_region_ptr:u64` |
| 120 | `owned_region_bytes:u64 = 256` |
| 128 | `root_allocation:MemoryRawAllocationV1` |
| 168 | `expected_factory_digest[32]` |
| 200 | `expected_config_digest[32]` |
| 232 | `expected_state_descriptor_digest[32]` |
| 264 | `expected_call_abi_digest[32]` |
| 296 | `invocation_digest[32]` |
| 328 | `reserved_zero[56]` |

`invocation_digest` is SHA-256 of
`UTF8("tetra.supervisor.factory-invocation.v1\0")` followed by the exact
384-byte descriptor with bytes 296..327 zero. INIT requires a 64-aligned
`result_ptr`, `result_capacity=256` and operation one. DROP requires both
result fields zero and operation two. For both operations the config pointer
is the exact checked RData address of the selected row, including the
one-past address for a zero-byte config; it is never an ambient or copied
configuration.

`owned_region_ptr` must equal the checked address of the
`ActorTaskOwnedRegionV1` Actor variant at composite record offset 640 for the
provisional Actor slot. The complete ActorRef, generation, 56-bit ownership
epoch, factory, sequence, descriptors, binding, allocation and owner digest
must match the copied invocation. A caller-supplied pointer is only a redundant
validated address and never authority. `root_allocation.domain_handle` and
`.allocator_authority` must
equal both `child_binding` and ActorSlot offsets 464/472. The allocation has a
nonzero exact base and token, usable bytes at least `max(1,state_bytes)`, and
an alignment power of two in 1..16. No TLS, `%fs` value, worker default,
caller-supplied alternate domain or compiler-appended allocation suffix is
accepted. Allocation bytes in the invocation and result are authenticated
echoes only: copying either record never transfers or duplicates the union's
drop authority.

The compiler emits exactly these hidden SysV symbols:

```c
u32 __tetra_supervisor_factory_dispatch_v1(
    const SupervisorFactoryInvocationV1 *invocation);
u32 __tetra_supervisor_factory_drop_v1(
    const SupervisorFactoryInvocationV1 *invocation);
```

The sole argument occupies RDI and EAX returns `RawCallStatusV1`. Each entry
copies exactly 384 bytes once into its own 64-aligned private scratch before
validation and never rereads caller descriptor bytes. It validates, in order,
the fixed header/reserved bytes and operation; invocation digest; complete
ActorRefs and active child binding; ID and immutable registry row; exact config
identity/extent/digest; state owner identity/control; root allocation;
factory/config/state/CallABI digests; result shape and non-overlap; and only
then enters generated dispatch. Descriptor, result, config, state owner and
root allocation extents must be pairwise non-overlapping. Every addition is
checked before address formation.

`RawCallStatusV1` remains OK=0, ABI_MISMATCH=1, CORRUPT=2,
RESULT_TOO_SMALL=3 and INTERNAL=4. A valid INIT, including a typed resource
outcome, and a completed DROP return OK. A fixed-layout/digest/operation
failure returns ABI_MISMATCH; INIT capacity below 256 returns RESULT_TOO_SMALL;
live owner/binding/state disagreement returns CORRUPT; and a generated leaf
postcondition disagreement returns INTERNAL. The sealed supervisor immediately
maps every non-OK value to `exit_group(70)`. No non-OK value is a source-level
failure or retry signal.

Both entry points use the same compiler-generated comparison topology over
the dense assigned IDs. For a half-open row interval `[lo,hi)`, empty emits
REJECT; otherwise `mid=lo+floor((hi-lo)/2)` is the pivot. Unsigned ID less
than the pivot recurses into `[lo,mid)`, greater recurses into `[mid+1,hi)`,
and equality emits one direct `rel32` call to the exact init or drop leaf.
REJECT returns ABI mismatch before any leaf. A jump table, computed branch,
indirect call, function pointer, writable dispatch record or runtime
registration API is forbidden.

The canonical logical tree uses `E = 0x00` and
`N(i,L,R) = 0x01 || LE32(id_i) || dispatch_case_digest_i || L || R`. Header
`dispatch_logical_digest` is SHA-256 of
`UTF8("tetra.supervisor.factory-switches.v1\0") || LE32(row_count) || tree`.
Golden shapes are `E` for zero rows; `N(0x1000,E,E)` for one;
`N(0x1001,N(0x1000,E,E),E)` for two; and
`N(0x1001,N(0x1000,E,E),N(0x1002,E,E))` for three. At 4,096 rows the root is
ID `0x1800` and a lookup performs at most 13 equality comparisons. Any input
object permutation yields identical rows, topology, code logical digests and
registry digest.

`SupervisorFactoryResultV1` is exactly 256 bytes aligned to 64 and is only a
supervisor-owned status record; it never owns `S`:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 256` |
| 8 | `outcome:u32` |
| 12 | `detail_code:u32` |
| 16 | `factory_registry_id:u32` |
| 20 | `state_align:u32` |
| 24 | `call_sequence:u64` |
| 32 | `state_bytes:u64` |
| 40 | `root_allocation:MemoryRawAllocationV1` |
| 80 | `reserved_zero[16]` |
| 96 | `factory_digest[32]` |
| 128 | `config_digest[32]` |
| 160 | `state_descriptor_digest[32]` |
| 192 | `call_abi_digest[32]` |
| 224 | `result_digest[32]` |

`result_digest` is SHA-256 of
`UTF8("tetra.supervisor.factory-result.v1\0")` plus the exact 256-byte result
with bytes 224..255 zero. Outcomes are SUCCESS=0 and RESOURCE_EXHAUSTED=1.
Detail is NONE=0 for SUCCESS and CONSTRUCTION_RESOURCE=1 for
RESOURCE_EXHAUSTED; no other outcome/detail pair is valid. Root allocation
failure occurs before INIT and therefore produces no result.
SUCCESS requires an exact echo of the invocation and an acquire-observed
ACTOR_INITIALIZED union owning the same allocation. RESOURCE_EXHAUSTED requires
the wrapper to have reverse-dropped every initialized field while leaving the
same ACTOR_INITIALIZING union and allocation owned by the supervisor's private
rollback path. The result echoes that non-transferring allocation record. An
unrecognized outcome/detail, partial echo, contradictory control or nonzero
reserved byte is corruption. The result buffer is scratch and is zeroized after
validation.

## 10. Ownership, lifecycle, concurrency and memory ordering

One sealed supervisor turn is the only construction coordinator. It increments
`SupervisorRuntimeV1.factory_call_sequence` from zero to one for the first
attempt and thereafter by one before any reservation. The counter is never
decremented or reused after rollback. An increment from `UINT64_MAX` enters
the supervisor's deterministic RESOURCE_LIMIT escalation before allocation;
wrapping to zero is forbidden.

The exact successful sequence is:

1. Reserve the provisional composite Actor/Task row, CAS its derived Actor
   union EMPTY to ACTOR_RESERVED, then reserve committed state charge, mailbox,
   monitor, optional name and the already-credited activation ticket. Open the
   child Memory domain/binding as the final pre-allocation reservation. Nothing
   is public.
2. Ask the frozen Memory full provider to allocate
   `max(1,state_bytes)` bytes at `state_align` with the exact child domain and
   allocator authority into a zeroed 40-byte `MemoryRawAllocationV1`.
3. Fill the union identity and allocation, compute its owner digest, and
   release-CAS ACTOR_RESERVED to ACTOR_ALLOCATED. Fill and digest INIT
   invocation and zero the 256-byte result scratch.
4. The direct init leaf full-word-CASes ACTOR_ALLOCATED to ACTOR_INITIALIZING
   and constructs `S` directly at `allocation.payload_ptr`. On success it
   release-CASes ACTOR_INITIALIZING to ACTOR_INITIALIZED and writes a SUCCESS
   result that echoes the allocation and digests. It does not move, copy or
   return ownership.
5. The supervisor validates the complete result and acquire-revalidates the
   union. It fills the private ActorSlot roots, then release-CASes
   ACTOR_INITIALIZED to ACTOR_OWNED. Only afterward may it publish monitor,
   name, activation
   ticket, live bitmap and ActorRef in the parent-defined order.

For a zero-sized `S`, allocation request and scrub size are one byte,
`state_bytes` remains zero, the initializer has no field writes, and the same
non-null root/token lifecycle applies. A null/singleton zero-state shortcut is
forbidden because it would destroy domain ownership and exactly-once drop
evidence.

Resource exhaustion while ACTOR_INITIALIZING causes the generated leaf to drop
its initialized prefix in strict reverse field order and write
RESOURCE_EXHAUSTED without transferring the allocation. The supervisor
acquire-validates the unchanged private union, CASes ACTOR_INITIALIZING to
ROLLING_BACK and must not call the generated DROP leaf again. It calls provider
`drop_begin`, scrubs `max(1,state_bytes)`, calls
`drop_finish`, clears the allocation and recomputes the digest. Because the
Actor was never published or migrated, raw reclamation and child-domain close
must both be local OK. It clears authority then domain, scrubs union bytes
8..255 and publishes EMPTY at the same epoch before reversing all remaining
reservations. Exhaustion before init uses ACTOR_ALLOCATED to ROLLING_BACK and
the same synchronous proof without a generated field-drop leaf.

A failure before child-domain open sees a zero pair and may return
ACTOR_RESERVED directly to EMPTY after scrubbing the private identity. A root
allocation failure after child-domain open has no allocation but a live pair;
the same supervisor must call `domain_close_v2` while RESERVED, require local
raw OK, clear authority before domain, scrub union bytes 8..255 and only then
publish EMPTY. BUSY, DOMAIN_NOT_EMPTY, STALE_HANDLE or any other status is fatal
with the private row retained. Publishing REQUESTED or handing this unpublished
rollback to a cleanup ticket is forbidden.

If construction reached ACTOR_INITIALIZED but publication cannot proceed, the
supervisor CASes it to ROLLING_BACK and supplies an operation-DROP descriptor
to the generated direct drop switch. That leaf runs the monomorphic reverse
drop; the supervisor performs the same synchronous provider/domain rollback,
clears private ActorSlot roots, scrubs union bytes 8..255 and publishes EMPTY.
Normal Actor cleanup instead CASes ACTOR_OWNED to DROPPING, runs the generated
drop, clears the allocation and roots, recomputes the digest and publishes
DOMAIN_CLOSE_REQUESTED for the unique cleanup worker. Physical close may retry
BUSY or DOMAIN_NOT_EMPTY before CLAIMED reaches EMPTY. A generated leaf is
no-throw, no-allocation, nonblocking and contains no indirect descriptor call.

The composite union control word is the only construction/drop/close ownership authority.
All identity bytes are written before release publication and acquired before
use. No result flag, stack local, config borrow, ReleaseDescriptor pointer or
ActorSlot root independently owns state. A trap, ABI mismatch, unrecognized result,
owner-digest mismatch, invalid transition, repeated drop or failure after
provider `drop_begin` invokes fail-stop status 70; it is never converted into
a restartable Actor failure. The immutable RData registry needs no runtime
lock, and the single supervisor turn forbids two calls for one provisional
child or sequence.

## 11. Failure behavior, exact invariants and resource limits

- Registry rows: 4,096.
- Configuration per row: 65,536 bytes.
- Complete registry image: 270,008,512 bytes.
- Factory result state: at most the child `max_state_bytes`, never above
  8,388,608 bytes.
- State alignment: a power of two at most 16.
- One 256-byte result scratch, one 384-byte copied invocation and one embedded
  256-byte owned-region Actor variant per provisional composite row.
- One construction/drop coordinator and one sequence value per supervisor
  turn; no retry reuses a sequence.
- No heap registry, dynamic row insertion, dispatch cache or retry queue.

Malformed source or object data is a compile/link failure. Runtime image or
digest mismatch is fail-stop before construction. Proven resource exhaustion
before publication follows TD-005-RS retry history. Registry/name invariant
failure, writable-image detection, uncertain ownership or repeated drop is
fatal corruption.

## 12. Migration and compatibility

The TOBJ v8 migration is atomic across all object producers and linkers. A
clean rebuild reclassifies immutable literals and descriptors into RData while
leaving runtime control state in Data. Stale v7 objects cannot be linked into a
v8 release image. The factory source migration changes every old `() -> S`
initializer to `(config: borrow []UInt8) -> S`; an empty configuration simply
ignores the zero-length borrow.

The old ID-from-final-digest rule, 4,096-byte state alignment, six-register
dispatch, 192-byte owner-bearing result and in-place state buffer are stale ABI
and receive no adapter. A clean rebuild emits the key-first registry, exact
384-byte invocation, 256-byte status result and derived composite owned region.
Objects or cached link products with any prior logical-tree or factory digest
fail before code selection.

TD-005-SF is the physical Linux-x64 Actor runtime contract. PE and Mach-O must
provide the equivalent readonly mapping named above before making the same
claim. Wasm linear memory does not provide an OS-enforced R-- region and
therefore cannot claim this supervisor runtime profile without a successor
decision and equivalent fail-closed isolation.

## 13. Negative tests

Required negatives include:

- generic, async, throwing, capturing or mutable-global factory;
- config borrow stored in state, Task, message, global or external resource;
- I/O, Actor, Surface, clock, random, network or unsafe factory effect;
- 4,097th unique row, duplicate/unsorted ID and ID outside
  `0x1000..0x1fff`;
- equal factory-key digest with different 160-byte preimage, final digest used
  to assign an ID, factory ID used in its own key and input-order-dependent ID;
- 65,537-byte config, 8,388,609-byte state, state alignment zero, non-power of
  two or 32, and `result_min_bytes` other than 256;
- every offset/addition wrap, overlap, nonzero padding and extent escape;
- short/misaligned invocation, wrong operation, post-copy mutation, bad
  self-zero digest and pairwise descriptor/config/result/owner/root overlap;
- factory ID/key/final-digest/config/state-descriptor/CallABI substitution;
- wrong union slot/ref/full generation/epoch, copied owner, altered allocation
  token, usable-byte underflow and child domain/authority substitution;
- indirect dispatch target, writable function pointer, jump table, computed
  call, missing direct init/drop case and tree not matching the frozen goldens;
- zero-row dispatch acceptance, unrecognized ID, 4,096-row root other than `0x1800`,
  lookup above 13 comparisons and input permutation changing emitted bytes;
- short, misaligned or overlapping 256-byte result; stale, zero, reused or
  wrapping sequence; SUCCESS without ACTOR_INITIALIZED and exhaustion outside
  ACTOR_INITIALIZING or ACTOR_ALLOCATED;
- zero-state null/singleton root, request other than one byte, field drop for a
  zero-field type and logical state size changed from zero;
- failure injected at every reservation, field construction, adoption and
  publication boundary, proving drop exactly once and reverse rollback;
- root-allocation failure before versus after child-domain open, direct EMPTY
  with a live pair, non-OK local close, and a second generated DROP after the
  RESOURCE_EXHAUSTED leaf already dropped its prefix;
- publication before ACTOR_OWNED, second construction for one provisional
  child, repeated `drop_begin`, function-pointer drop, recoverable post-begin
  failure and row reuse before `drop_finish`;
- attempted RData write and writable alias;
- RData relocation into Data, Data relocation into RData and displacement
  overflow;
- stale TOBJ v7 object, mixed object versions and cached pre-v8 link result;
- memrt root accidentally placed R-- or supervisor image accidentally placed
  RW;
- report reuse after source, format, linker, ABI, descriptor or runtime change.

## 14. Evidence gates

The compiler evidence records accepted/rejected source forms, borrow-escape
results, assigned IDs and exact source logical digests. Object/link evidence
records TOBJ version/section bytes, relocation classes, merged offsets and all
three load descriptors. Runtime evidence records validation order, direct-call
disassembly for both switches, row epoch/control transitions, exact provider
arguments, result transitions, injected rollback points and drop counts.

Golden artifacts contain registry outputs for zero, one, two, three and 4,096
rows; at least three input permutations; exact-duplicate deduplication; an
injected SHA collision fixture; tree preorders and logical digests; maximum
comparison count; a zero-sized state; and every INIT/DROP lifecycle edge. An
ABI layout probe asserts every invocation/result/owned-region offset, size and
alignment and compares generated bytes to the canonical preimage.

Linux evidence must inspect the final ELF and `/proc/self/maps`, then prove an
attempted registry/config write faults while the memrt root remains writable.
Disassembly must contain no indirect application call in the dispatcher.
Every artifact binds source commit/tree, dirty-state policy, this decision's
canonical digest, exact producer executable, target/toolchain, object/linker
schema, Actor parent digests, Memory physical/full-provider/domain-owner
digests and ReleaseDescriptor digest.

Any source, producer, command, object version, layout, relocation, segment
permission, registry ABI, call ABI, state descriptor, release descriptor,
runtime, validator or evidence schema change invalidates V1-068 output and all
transitive release consumers.

## 15. Canonical contract preimage

The canonical preimage is the exact UTF-8 bytes inside the following fenced
block, excluding fences, with LF endings and the final LF included.

```text
schema=tetra.supervisor.factory-registry.v1
status=DECIDED
decision=TD-005-SF
authority=user-delegated_autonomous_technical_adjudication_by_GPT-5.6_Sol_Ultra
actor_runtime_base_sha256=b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c
actor_entry_abi_sha256=3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6
actor_task_composite_layout_sha256=5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461
memory_value_physical_sha256=ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867
memory_callabi_sha256=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
memory_provider_full_sha256=c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698
memory_domain_binding_sha256=6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df
memory_domain_owner_layout_sha256=3fe03a53c2a723b5325b3a06b3ec963880cbd613974702bff9a159e406e8d42f
memory_allocator_authority_layout_sha256=c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273
memory_process_root_sha256=91990a71b1b9e50dcf6327ce5bd2e8372b8980236913d4b4af4cf0babc4ea54c
object_contract_registry_schema_sha256=19949f8745317b4f996512c92198aa2b98c4260d51a1e9991927869877de5607
dependency_boundary|factory_schema_excludes_integrated_runtime_relations_distribution_and_program_registry_values
source_factory|type=(borrow_slice_UInt8)_to_S|top_level|monomorphic|sync|nonthrowing|zero_capture
source_factory_forbidden|generic|async|capture|mutable_global|environment|clock|random|io|network|actors|surface|unsafe_ffi
source_config|immutable_borrow|dynamic_extent_call_only|max_bytes=65536|escape=reject|owned_copy_required_for_state
factory_key|sha256_domain=tetra.supervisor.factory-key.v1_NUL|preimage=initializer32,entry32,state_descriptor32,message_descriptor32,config32|preimage_bytes=160
factory_id|range=0x1000..0x1fff|max=4096|dedupe=identical_key_preimage|assignment=0x1000_plus_unsigned_key_digest_ordinal|digest_collision_different_preimage=link_error
factory_digest|sha256_domain=tetra.supervisor.factory.v1_NUL|preimage=LE32_factory_id,factory_key_digest32|dependency=key_to_id_to_final
tobj|version=8|wire=metadata_then_contract_table_then_Code_RData_Data_symbols_relocs|rdata_reloc_disp32=7|v7=rebuild_required
tobj_symbol|section=CODE1_or_RDATA2_or_DATA3|only_CODE_callable|reserved_union_user_definition_forbidden
link_regions|Code=RX_align16|RData=R--_align64|Data=RW-_align64|zero_padding_in_digest
elf_linux_x64|base=0x400000|page=4096|phdrs=3|text_offset=232|rdata=align_after_text|data=align_after_rdata|no_page_overlap_or_writable_alias
registry_header|size=192|align=64|abi=0:u32|header_bytes=4:u32|row_bytes=8:u32|row_count=12:u32|rows_offset=16:u64|rows_bytes=24:u64|config_offset=32:u64|config_bytes=40:u64|registry_digest=48:32|dispatch_digest=80:32|call_abi_digest=112:32|object_format_digest=144:32|reserved_zero=176:16
registry_row|size=384|align=64|factory_id=0:u32|flags=4:u32|config_offset=8:u64|config_bytes=16:u32|state_align=20:u32|state_bytes=24:u64|state_max=32:u64|state_descriptor_offset=40:u64|result_min_bytes=48:u64|reserved=56:u64|initializer_digest=64:32|entry_digest=96:32|state_descriptor_digest=128:32|message_descriptor_digest=160:32|config_digest=192:32|factory_digest=224:32|dispatch_case_digest=256:32|call_abi_digest=288:32|factory_key_digest=320:32|reserved_zero=352:32
registry_limits|rows=4096|config_per_row=65536|state_bytes=8388608|state_align=16|result_min_bytes=256|complete_image_bytes=270008512
registry_pack|rows=ascending_id|configs=ascending_id_each_start_align64|inter_config_and_final_padding=zero|zero_config=current_aligned_cursor_no_payload
registry_digest|sha256_domain=tetra.supervisor.factory-registry-image.v1_NUL|preimage=header192_registry_digest_zero,rows_exact,config_region_exact
registry_callabi|header_and_every_row=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
child_spec|size=384|factory_registry_id=260:u32|nested_supervisor_requires_zero|factory_requires_valid_id
factory_invocation|size=384|align=64|abi=0:u32|struct_bytes=4:u32|operation=8:u32|reserved=12:u32|factory_id=16:u32|state_align=20:u32|call_sequence=24:u64|supervisor_ref=32:16|child_ref=48:16|child_binding=64:16|config_ptr=80:u64|config_bytes=88:u64|result_ptr=96:u64|result_capacity=104:u64|owned_region_ptr=112:u64|owned_region_bytes=120:u64|root_allocation=128:40|factory_digest=168:32|config_digest=200:32|state_descriptor_digest=232:32|call_abi_digest=264:32|invocation_digest=296:32|reserved_zero=328:56
factory_invocation_operation|INIT=1|DROP=2|init_result=aligned256|drop_result_ptr_and_capacity=zero|descriptor_copy_once_before_validation=true
factory_invocation_digest|sha256_domain=tetra.supervisor.factory-invocation.v1_NUL|preimage=descriptor384_invocation_digest_zero
factory_result|size=256|align=64|abi=0:u32|struct_bytes=4:u32|outcome=8:u32|detail=12:u32|factory_id=16:u32|state_align=20:u32|call_sequence=24:u64|state_bytes=32:u64|root_allocation=40:40|reserved_zero=80:16|factory_digest=96:32|config_digest=128:32|state_descriptor_digest=160:32|call_abi_digest=192:32|result_digest=224:32
factory_result_digest|sha256_domain=tetra.supervisor.factory-result.v1_NUL|preimage=result256_result_digest_zero
factory_outcome|SUCCESS=0,NONE=0|RESOURCE_EXHAUSTED=1,CONSTRUCTION_RESOURCE=1|root_allocation_failure=no_result|result_is_scratch_never_owner=true|unrecognized_or_ambiguous=fail_stop_70
dispatch_symbol|init=__tetra_supervisor_factory_dispatch_v1|drop=__tetra_supervisor_factory_drop_v1|sysv_args=RDI_invocation_ptr|return=EAX_RawCallStatusV1
raw_call_status|OK=0|ABI_MISMATCH=1|CORRUPT=2|RESULT_TOO_SMALL=3|INTERNAL=4|non_OK=supervisor_exit_group_70|resource_outcome_returns_OK
dispatch_tree|interval=half_open|pivot=lo_plus_floor_half|less=left|greater=right|equal=direct_rel32_leaf|empty=REJECT|jump_table_computed_call_function_pointer=forbidden
dispatch_tree_encoding|E=00|N=01_LE32id_case32_left_right|digest_domain=tetra.supervisor.factory-switches.v1_NUL|max4096_comparisons=13|root4096=0x1800
dispatch_tree_golden|n0=E|n1=N1000EE|n2=N1001_N1000EE_E|n3=N1001_N1000EE_N1002EE|input_permutation=invariant
factory_zero_state|logical_bytes=0|provider_request=1|nonzero_owned_root=true|initialized_fields=0|scrub_bytes=1
ownership|composite_union_is_sole_owner|derived_record_plus640_only|provider_exact_binding|ACTOR_RESERVED_to_ACTOR_ALLOCATED_to_ACTOR_INITIALIZING_to_ACTOR_INITIALIZED_to_ACTOR_OWNED
ownership|prepublication_ACTOR_ALLOCATED_or_ACTOR_INITIALIZING_or_ACTOR_INITIALIZED_to_ROLLING_BACK_local_OK_domain_close_EMPTY
ownership|pre_domain_pair_zero_ACTOR_RESERVED_scrub_EMPTY|post_domain_no_allocation_ACTOR_RESERVED_close_local_OK_clear_pair_scrub_EMPTY
ownership|RESOURCE_EXHAUSTED_leaf_drops_initialized_prefix_once|supervisor_never_calls_DROP_again
ownership|published_ACTOR_OWNED_to_DROPPING_to_DOMAIN_CLOSE_REQUESTED_to_CLAIMED_to_EMPTY|drop_exactly_once|rollback_reverse
ordering|one_nonreused_sequence_per_supervisor_turn|copy_descriptor_once|owner_release_before_ActorRef_release|consumer_acquire_validates_full_identity
evidence|source_object_link_ELF_disassembly_maps_rollback_drop_negative_matrix|all_inputs_and_producers_digest_bound
change_control|successor_decision_new_digest_migration_negative_tests_two_independent_internal_reviews
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=87f488f2ddbe0a30906c3466c532146a6bed587d9bb8e85a0a3ed4a0a2e03a4b
payload_sha256=8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc
-->

The canonical preimage is 7,284 bytes. Its SHA-256 is
`8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc`.

## 16. Rejected alternatives, residual risks and change control

Rejected alternatives are the ambient zero-argument initializer, runtime
factory registration, writable or indirect dispatch, generic/async/capturing
factories, v7 heuristic conversion, writable supervisor images and rollback
after uncertain ownership. They violate correctness or fail-closed ownership
even if cheaper to implement.

The principal residual risk is the size of a maximally populated static image;
it is finite, link-time checked and never duplicated into a heap registry.
Large image startup/page-fault performance remains an evidence claim, not an
excuse to weaken the cap or protection. Other targets cannot claim equivalence
without their exact protection evidence.

Any normative change requires a versioned successor decision, a new canonical
digest, explicit compatibility and migration rules, the complete negative
matrix and two fresh independent internal reviews. No implementation task may
change the source type, layout, limit, dispatch, ownership or failure policy.
