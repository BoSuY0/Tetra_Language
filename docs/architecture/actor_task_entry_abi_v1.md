# Tetra Actor/Task Runtime Entry ABI v1

Status: `DECIDED`

Decision ID: `ADR-ACTOR-ENTRY-ABI-LINUX-X64-V1`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This versioned product contract freezes the complete Linux-x64 Actor/Task
runtime-entry ABI. It is normative for compiler lowering, runtime symbols,
TOBJ/linker closure, target notes and release evidence. It does not claim that
the implementation already exists.

Provenance is the immutable adjudication
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/ACTOR-ENTRY-ABI-ADJUDICATION.md`
at SHA-256
`332258262e09948199701e16ef4c3d12e5d2aec72568f94314eb9537c7018672`.
Independent swarm review is
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/ACTOR-ENTRY-ABI-INDEPENDENT-REVIEW.md`
at SHA-256
`daba266c3b1143c590440611f0388c662930139c6262fa10e8fcf28cd0297990`.
Those agent IDs are technical review evidence, not human signatures.

## 1. Outcome

Select a hybrid ABI:

1. every semantically distinct Actor/Task operation has a distinct external
   symbol;
2. every symbol receives the same fixed 128-byte invocation frame;
3. the frame redundantly identifies the operation, and that operation must equal
   the symbol's frozen operation code;
4. a linker-relocated read-only call-shape pointer and a 32-byte row digest must
   identify the same immutable 256-byte call-shape row; and
5. only ownership-crossing calls receive the exact two hidden Memory CallABI v3
   slots before the invocation pointer.

This is deliberately not the smallest patch. It combines link-time separation,
constant register pressure, redundant substitution detection, bounded parsing,
type/ownership digest binding and machine-checkable absent-field rules. It avoids
both a tag-only dispatcher and a family of variable direct-argument signatures.

The closed set is 21 symbols. It includes separate receive and receive-until
entries, four separate scope-open entries, a generated-only abnormal-unwind
entry, a generated-only Task destructor entry and a monotonic-clock entry.
instant_after_ms has no external symbol; its compiler lowering is frozen below.

## 2. Repository facts

The inspected repository snapshot was:

    HEAD=72d0c0f6646b8c0e08b45cac2852f735ffd28a09
    branch=main
    worktree=dirty

The dirty worktree includes user-owned modifications and the six pre-existing
deleted dumps/tetra_language_dump_20260707_160330Z_part_001.md through
part_006.md files. This packet did not restore, edit or stage any of them.

Graphify was used first for navigation. Every finding below was then checked in
the files themselves.

### 2.1 The source API has more semantic forms than the closed entry list

- docs/architecture/actor_language_api_v1.md:237-311 declares actor spawn,
  actor self, receive, receive-until, send, four different scope opens, scope
  cancel/finish/checkpoint, Task spawn/join/join-until/poll/cancel, current Task
  checkpoint, monotonic_now and instant_after_ms.
- The canonical source rows at lines 362-415 preserve those distinctions. They
  also preserve affine owner-return behavior, scope unwind, transfer bounds,
  entry ranges and checked Instant arithmetic.
- The closed entry list at lines 604-620 has only 15 symbols. It has one receive
  entry for two source forms, one scope-open entry for four source forms, no
  abnormal-unwind entry and no monotonic-clock entry.
- Lines 622-626 say generated CallABI rows freeze exact spans and that the raw
  result is RawCallStatusV1, but no exact argument layout or call-shape row is
  specified there.

The current closed list therefore cannot prove which optional fields are
present, cannot make root-versus-child or timed-versus-untimed substitution a
link-visible error, and cannot implement the frozen abnormal-unwind rule without
an unlisted call path.

### 2.2 Existing value layouts and raw statuses are usable

docs/architecture/actor_language_api_v1.md:482-534 already freezes:

- ActorRefV1, TaskScopeRefV1 and TaskHandleV1 as 16-byte, 8-aligned records;
- ActorEntryV1 and TaskEntryV1 as 8-byte records whose meaningful field is a
  u32 entry ID;
- InstantV1 as an opaque u64 monotonic timestamp;
- 40-byte ActorSpawn and TaskSpawn headers;
- a 24-byte Receive header and a 24-byte Send header;
- a 32-byte scope-open header;
- the authoritative 48-byte TaskAcquire header;
- a 16-byte scope-state header; and
- RawCallStatusV1 values OK=0, ABI_MISMATCH=1, CORRUPT=2,
  RESULT_TOO_SMALL=3 and INTERNAL=4.

P24's earlier 40-byte Task-await proposal is superseded by the current 48-byte
TaskAcquire header at actor_language_api_v1.md:529-533 and by P25. No new
40-byte Task-await layout may be reintroduced.

### 2.3 Memory CallABI v3 is frozen in prose but not implemented in callabi

docs/architecture/memory_language_api_v1.md:342-406 freezes:

    schema=tetra.call-abi.linux-x64.v3
    hidden binding=(domain_handle:u64, allocator_authority:u64)
    logical order=[sret if any], hidden pair, source values, owner tokens
    v2 or domain-only object=stale

It also requires Actor and Task entry trampolines to load the authenticated pair
from their authoritative execution context and forbids WorkerLocal, TLS byte
substitution, closure data and user integers as replacements.

compiler/internal/callabi/linux_x64.go:12-27 implements only v2. It currently
allows up to 65,536 direct physical 8-byte slots. That 524,288-byte bound applies
to a direct compiler CallABI frame, not to an indirect Actor value/result span
addressed by the fixed invocation frame. Its register/sret rules were exercised
by the focused tests, but no v3 two-slot injection exists yet.

compiler/internal/callabi/owner_token.go:17 and 130-135 independently bound a
canonical owner-token contract to 16,384 lanes. linux_x64.go:180-247 and
488-535 append those 8-byte token slots after value slots. Therefore an Actor
indirect span must represent value bytes and token count separately; treating
the 8 MiB source-value limit as a total physical-frame limit would reject valid
programs and silently narrow the frozen source semantics.

### 2.4 Runtime symbol enforcement is still legacy

compiler/internal/runtimeabi/runtimeabi.go:40-60 and 254 onward require and
describe the current MVP Actor runtime entries, not the typed v1 entry set. Its
tests prove the legacy table only. The typed v1 symbols are therefore a planned
contract, not an implemented compatibility surface.

### 2.5 Registry and object contracts do not bind the physical call shape

- docs/architecture/actor_runtime_v1.md:1005-1010 freezes a maximum 4,096-row
  program registry and binds entry kind, symbol, logical ABI and state/message
  or payload/error descriptor digests. It does not bind this runtime call's
  physical frame.
- docs/architecture/object_contract_digest_table_v1.md:217-233 has 30 closed
  contract kinds, requirement bits only through bit 15, and a structured-scope
  requirement. It has no Actor-entry-call-shape kind or requirement bit.
- The same document currently requires bits 16 through 63 to be zero. A new
  fail-closed requirement therefore requires a deliberate versioned object-table
  change rather than an undocumented bit.

### 2.6 Structured unwind needs an explicit generated path

docs/architecture/actor_language_api_v1.md:395 and 441-446, together with P25,
require abnormal
scope exit to install PARENT_UNWIND first, then cancel and drain. Reusing normal
scope_finish cannot distinguish normal completion from abnormal unwind without
an ambient mode, and passing a user-selectable cause would violate the frozen
cause authority. A separate generated-only symbol is required.

## 3. Hard constraints

The decision order is:

1. memory safety and correctness;
2. security and fail-closed behavior;
3. complete v1 Actor/Task semantics;
4. one owner for execution, TLS, state and lifecycle;
5. bounded resources and deterministic failure;
6. ABI compatibility and migration safety;
7. machine-checkable verification;
8. performance;
9. maintainability; and
10. implementation cost.

Additional hard constraints are:

- no second scheduler or thread pool;
- no Actor execution on two workers;
- no ambient or optional operation mode;
- no nullable source TaskScope, Task, ActorEntry or TaskEntry;
- no foreign producer dereference of a suspended Tetra stack;
- no ownership mutation before complete ABI validation;
- no legacy adapter for a stale physical signature;
- no result returned partly in registers and partly through a span;
- no dynamic allocation while validating an invocation frame;
- no concrete program-table digest inside a language-wide static digest; and
- no circular digest edge.

## 4. Alternatives

### A. One direct symbol plus a mode/tag and variant arguments

One receive symbol would inspect a timed flag. One scope-open symbol would
inspect root/child and timed flags.

Advantages: few symbols and a small immediate patch.

Rejected because the mode becomes the sole semantic authority, invalid field
combinations multiply, a flipped tag can reinterpret a parent or deadline, and
link-time symbol checking cannot distinguish the source operations.

### B. Distinct symbols with operation-specific direct SysV arguments

Each source form would have its own symbol and direct scalar/span arguments.

Advantages: strong link-time distinction and minimal dispatch work.

Rejected because generic value and owner-token slot counts make the signatures
variable, hidden Memory v3 slots shift register/stack placement, large results
reintroduce sret variants, and generated/runtime validators would have to prove
many different calling sequences. This design is fast but unnecessarily fragile
at the highest-risk ABI boundary.

### C. One dispatcher symbol with one fixed invocation frame

Every operation would use a single dispatcher and an operation tag.

Advantages: one parser, constant register pressure, bounded validation and a
straightforward fuzzer.

Rejected because a single tag remains the only operation authority, all
operation attack surface shares one public entry, and a tag substitution can
select another valid union arm before semantic ownership checks.

### D. Distinct symbols plus one fixed invocation frame

Every semantic form has a distinct symbol. Every symbol parses the same fixed
frame and requires the redundant operation value and immutable shape row to
match itself.

Selected because it combines the strongest properties of B and C. The costs are
two cache lines per invocation, a larger symbol set and one linker-generated
shape table. Those costs are bounded and lower priority than correctness.

## 5. Weighted decision matrix

Scores are 1 (poor) through 5 (best). The total is out of 500.

| Criterion | Weight | A | B | C | D |
| --- | ---: | ---: | ---: | ---: | ---: |
| Memory safety/correctness | 25 | 2 | 4 | 4 | 5 |
| Security/fail closed | 18 | 2 | 4 | 3 | 5 |
| Complete v1 semantics | 13 | 3 | 5 | 4 | 5 |
| Single owner/lifecycle | 10 | 3 | 4 | 4 | 5 |
| Bounded deterministic behavior | 8 | 3 | 3 | 5 | 5 |
| ABI/migration safety | 7 | 3 | 3 | 4 | 4 |
| Machine-checkable proof | 7 | 2 | 3 | 5 | 5 |
| Performance | 6 | 4 | 5 | 3 | 4 |
| Maintainability | 4 | 3 | 3 | 4 | 4 |
| Implementation cost | 2 | 4 | 3 | 3 | 2 |
| Weighted total | 100 | 258 | 391 | 389 | 477 |
| Normalized | 100 | 51.6 | 78.2 | 77.8 | 95.4 |

## 6. Selected static contract

### 6.1 Closed symbols and operation codes

The symbol-to-operation mapping is immutable:

| Code | Symbol | Source/generated form |
| ---: | --- | --- |
| 1 | __tetra_actor_spawn_typed_v1 | actor_spawn |
| 2 | __tetra_actor_self_typed_v1 | actor_self |
| 3 | __tetra_actor_receive_typed_v1 | receive_typed |
| 4 | __tetra_actor_receive_typed_until_v1 | receive_typed_until |
| 5 | __tetra_actor_send_typed_v1 | send_typed |
| 6 | __tetra_task_scope_open_root_v1 | task_scope_open |
| 7 | __tetra_task_scope_open_root_until_v1 | task_scope_open_until |
| 8 | __tetra_task_scope_open_child_v1 | task_scope_open_child |
| 9 | __tetra_task_scope_open_child_until_v1 | task_scope_open_child_until |
| 10 | __tetra_task_scope_cancel_v1 | task_scope_cancel |
| 11 | __tetra_task_scope_checkpoint_v1 | task_scope_checkpoint |
| 12 | __tetra_task_scope_finish_v1 | task_scope_finish |
| 13 | __tetra_task_scope_unwind_v1 | generated abnormal scope exit |
| 14 | __tetra_task_spawn_payload_scoped_v1 | task_spawn_with_payload |
| 15 | __tetra_task_join_scoped_v1 | task_join |
| 16 | __tetra_task_join_until_scoped_v1 | task_join_until |
| 17 | __tetra_task_poll_scoped_v1 | task_poll |
| 18 | __tetra_task_cancel_scoped_v1 | task_cancel |
| 19 | __tetra_task_checkpoint_current_v1 | task_checkpoint |
| 20 | __tetra_task_drop_scoped_v1 | generated explicit Task destructor |
| 21 | __tetra_monotonic_now_v1 | monotonic_now |

Codes zero and 22 through 65,535 are invalid for v1. The runtime does not export
aliases for the old single scope-open symbol or the misleading
__tetra_task_checkpoint_scoped_v1 name.

The compiler lowers instant_after_ms without another runtime symbol:

1. if delay is negative, return none and do not call the clock;
2. zero-extend the nonnegative i32 to u64;
3. checked-multiply by 1,000,000;
4. call __tetra_monotonic_now_v1;
5. checked-add the duration to the returned u64;
6. return none on either arithmetic overflow; otherwise return the opaque
   InstantV1.

Zero delay is valid. It produces the current monotonic Instant subject only to
the checked addition.

### 6.2 Linux-x64 function signatures

All entries use the System V AMD64 ABI and return one u32 RawCallStatusV1 in
EAX. The implementation zeroes the upper 32 bits of RAX. There is no sret
pointer and no source value is returned in registers.

For a caller-memory operation:

    uint32_t symbol(
        uint64_t domain_handle,          // RDI
        uint64_t allocator_authority,    // RSI
        const ActorTaskRuntimeCallV1 *call // RDX
    );

For every other operation:

    uint32_t symbol(
        const ActorTaskRuntimeCallV1 *call // RDI
    );

The callee obeys SysV callee-saved register rules, returns with DF clear and
observes 16-byte stack alignment. The frame itself is read-only. Result bytes
are written only through result_ptr.

The exact caller-memory operations are:

- actor_spawn;
- receive_typed and receive_typed_until;
- send_typed;
- task_spawn_with_payload; and
- task_join, task_join_until, task_poll and task_cancel.

These calls move or may return a source-owned S, M, P or E allocation closure
across a MemoryDomain boundary. Both hidden values must be nonzero and equal the
authenticated current execution binding.

Every other operation receives no hidden Memory slots. Scope finish, scope
unwind and Task drop may release Task-owned storage internally, but they resolve
the exact stored Task/Scope domain-authority pairs. Passing the caller's pair
there would add authority that the operation neither needs nor may substitute.

For Main, the authenticated caller pair is the process binding from
__tetra_memory_init_v2. For Actor or Task execution, it is the exact current
ActorSlot pair. A WorkerLocal default, a stale ActorSlot generation, either
value alone, a user integer, a closure field or ambient TLS bytes are invalid.

### 6.3 ActorTaskRuntimeCallV1

The invocation frame is little-endian, exactly 128 bytes and aligned to 16:

| Offset | Field | Type | Rule |
| ---: | --- | --- | --- |
| 0 | abi_version | u16 | exactly 1 |
| 2 | struct_bytes | u16 | exactly 128 |
| 4 | operation | u16 | exact code for called symbol |
| 6 | flags | u16 | exactly zero |
| 8 | value_frame_ptr | u64 | input span pointer or zero |
| 16 | value_frame_bytes | u64 | exact derived total or zero |
| 24 | call_shape_ptr | u64 | exact immutable row address |
| 32 | result_ptr | u64 | output span pointer or zero |
| 40 | result_capacity | u64 | exact derived total or zero |
| 48 | primary_ref | u8[16] | exact primary handle or all zero |
| 64 | secondary_ref | u8[16] | exact secondary handle or all zero |
| 80 | deadline_ns | u64 | exact Instant bits or zero |
| 88 | entry_id | u32 | exact entry or zero |
| 92 | reserved_zero | u32 | exactly zero |
| 96 | call_shape_digest | u8[32] | exact pointed-row digest |

No field is a tagged union. The external symbol and immutable row determine
which fields are required. flags cannot acquire a mode meaning in v1.

### 6.4 ActorTaskCallShapeV1

Each distinct monomorphized logical call shape has one immutable little-endian
256-byte, 64-aligned row:

| Offset | Field | Type |
| ---: | --- | --- |
| 0 | row_version | u16, exactly 1 |
| 2 | row_bytes | u16, exactly 256 |
| 4 | operation | u16 |
| 6 | entry_kind | u16 |
| 8 | input_value_bytes | u32 |
| 12 | input_token_count | u16 |
| 14 | reserved_zero0 | u16, exactly zero |
| 16 | result_value_bytes | u32 |
| 20 | result_token_count | u16 |
| 22 | result_align | u8 |
| 23 | reserved_zero1 | u8, exactly zero |
| 24 | row_flags | u32 |
| 28 | reserved_zero2 | u32, exactly zero |
| 32 | source_signature_digest | u8[32] |
| 64 | input_layout_digest | u8[32] |
| 96 | input_owner_token_digest | u8[32] |
| 128 | result_layout_digest | u8[32] |
| 160 | result_owner_token_digest | u8[32] |
| 192 | entry_abi_contract_digest | u8[32] |
| 224 | row_digest | u8[32] |

entry_kind is NONE=0, ACTOR=1 or TASK=2. Other values are invalid.

input_value_bytes and result_value_bytes cover only the canonical value region,
including its internal padding and any frozen outer result envelope. Each owner
token is one 8-byte CallABI slot and all tokens form a canonical suffix after
the value region. The exact physical totals are derived with checked arithmetic:

    input_value_bytes = checked_u32(input_value_slot_count * 8)
    input_token_bytes = u64(input_token_count) * 8
    input_frame_bytes = u64(input_value_bytes) + input_token_bytes
    result_value_bytes = checked_u32(result_value_slot_count * 8)
    result_token_bytes = u64(result_token_count) * 8
    result_bytes = u64(result_value_bytes) + result_token_bytes

The compiler rejects slot multiplication overflow or u32 narrowing before row
emission. Runtime validation requires each value-byte count to be divisible by
eight and equal the canonical slot count authenticated by its layout digest.
A present zero-sized type has zero value slots and remains present by its HAS
bit and nonzero layout digest. Thus a token suffix always begins on a CallABI
slot boundary and no row may encode one, seven or nine value bytes.

Both token counts are at most OwnerTokenLaneLimitV1 = 16,384. The counts and
canonical lane order must exactly match their owner-token digest preimages; a
callee never infers either count by scanning frame bytes. The derived input
total is at most 8,519,680 bytes. The derived result total is at most 8,519,728
bytes. Any multiplication, addition or narrowing mismatch is ABI_MISMATCH.

row_flags are:

    bit 0 HAS_INPUT_FRAME
    bit 1 HAS_RESULT_FRAME
    bit 2 CALLER_MEMORY_BINDING
    bit 3 ENTRY_REQUIRED
    bit 4 PRIMARY_REQUIRED
    bit 5 SECONDARY_REQUIRED
    bit 6 DEADLINE_REQUIRED
    bit 7 RESULTLESS
    bits 8..31 zero

HAS_RESULT_FRAME and RESULTLESS are exact complements. The row must use the
operation's exact flag word; it cannot merely use a subset.

HAS_INPUT_FRAME and HAS_RESULT_FRAME denote logical components, not a nonzero
physical byte count. A present zero-sized type therefore keeps its HAS bit and
nonzero layout digest. For an absent input, input_value_bytes,
input_token_count and both input digests are zero. For an absent result,
result_value_bytes, result_token_count and both result digests are zero, while
result_align is exactly 1. For a present side, its layout digest is nonzero even
when its value size is zero. Its owner-token digest is zero exactly when its
token count is zero and is nonzero exactly when its token count is nonzero.

source_signature_digest is the compiler's canonical monomorphized logical
signature, including generic types, ownership modes, effects, result/error
types and the hidden-memory decision. This prevents two physically identical
phantom types from being silently interchanged.

Layout digests consume the canonical physical type-layout and release-descriptor
preimages. Owner-token digests consume the canonical
tetra.owner-token-abi.v1 preimage. The zero/nonzero rules above are canonical;
zero is never accepted as a substitute for a present value-layout or nonempty
owner-token contract.

input_layout_digest and result_layout_digest consume only their leaf value,
outer-result-header, ReleaseDescriptor and owner-token layout preimages. They
never consume the final Actor physical envelope, Actor runtime digest, concrete
shape-table digest or target-note digest.

entry_abi_contract_digest is the static Actor/Task entry ABI digest. That static
digest consumes:

- the Actor source API digest;
- a separate Actor value/status-layout ABI digest;
- Memory CallABI v3 digest;
- this frame and row schema;
- the complete symbol/operation table;
- the operation presence table; and
- RawCallStatus handling.

It excludes concrete program rows and concrete call-shape rows. Therefore rows
may embed it without a digest cycle.

The row digest is:

    SHA-256(
        UTF8("tetra.actor-task-call-shape.v1\0")
        || bytes[0..223]
    )

### 6.5 Immutable shape-table envelope

The compiler emits each locally unique shape as an exact 256-byte, 64-aligned
RData symbol named:

    __tetra_actor_call_shape_v1_d<64-lowercase-hex-row-digest>

The prefix is compiler-reserved; a source/user definition is forbidden. The
symbol offset must be a multiple of 64, its complete 256-byte extent must be
inside object RData and its name digest must equal bytes 224 through 255.

Each call site uses existing TOBJ v8 RelocRDataDisp32 kind 7, with that exact
symbol name and addend zero, to emit a RIP-relative LEA. Generated code stores
the resolved row address into call_shape_ptr. No new relocation kind or
writable fixup table is introduced.

The linker deduplicates rows by full byte equality and sorts them
lexicographically by row_digest. Duplicate reserved shape names across objects
are the only duplicate-RData-symbol exception: identical 256-byte rows coalesce;
a differing full preimage is a hard collision error.

The emitted read-only table starts with ActorTaskCallShapeTableHeaderV1, exactly
64 bytes and aligned to 64:

| Offset | Field | Type | Rule |
| ---: | --- | --- | --- |
| 0 | magic | u8[8] | ASCII TACSHV1 followed by NUL |
| 8 | version | u16 | 1 |
| 10 | header_bytes | u16 | 64 |
| 12 | row_bytes | u16 | 256 |
| 14 | reserved_zero0 | u16 | 0 |
| 16 | row_count | u32 | 1 through 65,535 |
| 20 | reserved_zero1 | u32 | 0 |
| 24 | table_digest | u8[32] | formula below |
| 56 | reserved_zero2 | u8[8] | all zero |

The header is followed immediately by row_count rows. table_digest is:

    SHA-256(
        UTF8("tetra.actor-task-call-shape-table.v1\0")
        || LE32(row_count)
        || row[0].row_digest
        || ...
        || row[row_count-1].row_digest
    )

The table and its reserved base symbol
__tetra_actor_call_shape_table_v1 exist if and only if requirement bit 16 is
present. With bit 16 absent, the header, rows, reserved row symbols and their
relocations are all absent. An empty table is not emitted.

The table is emitted as read-only program data and validated once before the
first Actor/Task entry. Every reserved input shape symbol is rebound to its
coalesced row in this table before RelocRDataDisp32 is applied. The frame also
carries the row digest, so a pointer relocation, stale cache entry or table
substitution cannot silently select another valid row.

The table allocation is exact, not a 65,535-row preallocation. Its hard maximum
is 16,776,960 bytes of rows plus the 64-byte header. Exceeding 65,535 unique rows
is a deterministic link error.

### 6.6 Exact operation presence table

The abbreviations are:

- ASR<S>: ActorSpawnResult physical layout;
- RR<M>: ReceiveResult physical layout;
- SR<M>: SendResult physical layout;
- SOR: 32-byte TaskScopeOpen result;
- SSR: 16-byte TaskScope state result;
- TSR<P,E>: TaskPayloadSpawnResult physical layout;
- TAR<E>: authoritative 48-byte TaskAcquire envelope plus its typed result; and
- none: zero pointer, zero byte count and zero related digests.

| Op | Input | Primary | Secondary | Deadline | Entry | Result | Memory |
| ---: | --- | --- | --- | --- | --- | --- | --- |
| 1 | S | none | none | none | Actor | ASR<S> | yes |
| 2 | none | none | none | none | none | ActorRefV1 | no |
| 3 | none | none | none | none | none | RR<M> | yes |
| 4 | none | none | none | required | none | RR<M> | yes |
| 5 | M | ActorRefV1 | none | none | none | SR<M> | yes |
| 6 | none | none | none | none | none | SOR | no |
| 7 | none | none | none | required | none | SOR | no |
| 8 | none | TaskScopeRefV1 | none | none | none | SOR | no |
| 9 | none | TaskScopeRefV1 | none | required | none | SOR | no |
| 10 | none | TaskScopeRefV1 | none | none | none | SSR | no |
| 11 | none | TaskScopeRefV1 | none | none | none | SSR | no |
| 12 | none | TaskScopeRefV1 | none | none | none | SSR | no |
| 13 | none | TaskScopeRefV1 | none | none | none | none | no |
| 14 | P | TaskScopeRefV1 | none | none | Task | TSR<P,E> | yes |
| 15 | none | TaskScopeRefV1 | TaskHandleV1 | none | none | TAR<E> | yes |
| 16 | none | TaskScopeRefV1 | TaskHandleV1 | required | none | TAR<E> | yes |
| 17 | none | TaskScopeRefV1 | TaskHandleV1 | none | none | TAR<E> | yes |
| 18 | none | TaskScopeRefV1 | TaskHandleV1 | none | none | TAR<E> | yes |
| 19 | none | none | none | none | none | SSR | no |
| 20 | none | TaskScopeRefV1 | TaskHandleV1 | none | none | none | no |
| 21 | none | none | none | none | none | InstantV1 | no |

Operation 2 and operations 3-4 are legal only in the exact current Actor entry.
Operation 19 is legal only in a current Task entry. Reactor, blocking-file,
network, unmanaged and foreign threads cannot call any entry.

entry_id is zero except for operations 1 and 14. For those operations it is in
0x1000 through 0x1fff and the program-registry row must have the required kind,
symbol, logical signature and S/M or P/E descriptor digests. A valid-range but
wrong-kind entry is ABI_MISMATCH, not a source-level invalid status.

The current Actor/Task/target registry descriptor digest must match the shape
row before input ownership is touched. For ActorRef liveness after a valid
protocol match, an exited or stale target remains a source SendStatus with raw
OK. A physical type/protocol mismatch is ABI_MISMATCH.

## 7. Pointer, absent-field and span rules

Validation is exact:

1. call is nonzero and 16-aligned.
2. abi_version, struct_bytes, symbol operation, flags and reserved_zero match.
3. call_shape_ptr is nonzero, 64-aligned, lies after the 64-byte header, and its
   full 256-byte extent lies inside the validated immutable table.
4. call_shape_ptr minus (table_base plus 64) is exactly divisible by 256.
5. pointed row_digest equals call_shape_digest in constant time.
6. the row operation and exact row_flags match the symbol.
7. each value-byte count is a multiple of eight and exactly equals the checked
   canonical value-slot count multiplied by eight.
8. input_value_bytes is at most 8,388,608 and result_value_bytes is at most
   8,388,656.
9. each token count is at most 16,384; its multiplication by eight and addition
   to the corresponding value bytes are checked before either total is used.
10. the derived input total is at most 8,519,680 and the derived result total is
   at most 8,519,728.
11. result_align is a power of two from 1 through 16.
12. every pointer-plus-length computation is checked for u64 wrap before any
   pointed-to byte is read.

If HAS_INPUT_FRAME is clear, value_frame_ptr and value_frame_bytes are both
zero. If set, the pointer is nonzero and 16-aligned, and the byte count equals
the checked derived input_frame_bytes exactly. The value region occupies the
first input_value_bytes; exactly input_token_count canonical 8-byte slots follow
without a gap or tail.

If HAS_RESULT_FRAME is clear, result_ptr and result_capacity are both zero. If
set, result_ptr is nonzero and aligned to max(16, result_align). Capacity smaller
than the checked derived result_bytes returns RESULT_TOO_SMALL. Capacity larger
than that total returns ABI_MISMATCH. The value region occupies the first
result_value_bytes; exactly result_token_count canonical 8-byte slots follow.
Exact capacity is required so no unchecked output tail is mistaken for part of
the result.

Input and output spans do not overlap each other or the 128-byte invocation
frame. They also do not wrap. Output never aliases an input merely because a
failure returns that source value; the runtime reads and validates the input,
then writes the returned owner into the separate result frame.

primary_ref and secondary_ref are all-zero only when absent. A required
ActorRef, TaskScopeRef or TaskHandle must be a complete nonzero, structurally
valid 16-byte record. A partially zero record is invalid. There is no nullable
source scope or Task path.

deadline_ns is zero for every untimed symbol. A timed symbol accepts every u64,
including zero. On a timed symbol, zero means the already-expired monotonic
Instant zero; it never means absence. The separate symbols are what represent
presence.

The input frame contains the canonical declared physical source value slots
followed by the canonical owner-token slots. It contains no sret pointer and no
hidden Memory pair. All bytes not assigned by the referenced layout are zero.

The 8,388,608-byte Actor-state, Task-payload and Task-result limits cover the
complete canonical indirect value region, including internal value padding and
headers. They do not consume or reduce the independent owner-token lane budget.
The exact canonical owner-token suffix is limited separately to 16,384 slots,
or 131,072 bytes. The operation-specific row must be tighter:

- actor_spawn input value is at most 8,388,608; its result value is at most 48
  plus 8,388,608 = 8,388,656 bytes;
- send input value is at most 65,536; Receive and Send result values are at most
  the 32-byte aligned outer envelope plus 65,536 = 65,568 bytes;
- Task spawn input value is at most 8,388,608; its result value is at most
  8,388,656 bytes;
- TaskAcquire contains a 48-byte outer envelope plus a complete TaskResult frame
  whose frozen 8,388,608-byte cap includes its 32-byte inner header, so its
  result value is at most 8,388,656 bytes; and
- every fixed result has exactly its frozen 8-, 16-, 32- or 48-byte value size.

The row's exact value bytes plus exact token suffix, not either uniform ceiling,
determine each physical call span. Thus an 8,388,608-byte value with one token
is valid at 8,388,616 physical bytes, and the same value with 16,384 tokens is
valid at the 8,519,680-byte input ceiling.

## 8. Validation and ownership linearization

Every callee follows this order:

1. authenticate the current Kernel execution owner and, when required, the two
   hidden Memory values before dereferencing call;
2. copy the 128-byte call frame into owner-private storage;
3. validate frame, shape table, row, digests, operation and span arithmetic;
4. validate handle generations, entry/registry rows, typed descriptors and
   source owner-token metadata without changing ownership;
5. verify result capacity and reserve every bounded runtime resource needed to
   complete or roll back the operation; this is the final raw-status failure
   point;
6. enter the no-fail response-commit region and zero the exact result span;
7. for a blocking operation, copy all required continuation metadata into the
   authenticated ActorSlot target, embedded `TaskJoinWaiterV1` component or
   coordinator owner-row target selected by the operation before publishing a
   wait;
8. perform the single ownership/state linearization;
9. publish the wait or completion with release ordering; and
10. write a complete result and return OK on the exact execution owner.

No raw non-OK return may:

- mutate runtime state;
- claim a message, Task result or scope;
- consume or rewrite an owner token;
- write any result byte; or
- retain an invocation/input/result pointer.

Once ownership or runtime state has linearized, the operation must complete with
a source-level outcome and raw OK. An invariant failure discovered after that
point is a deterministic fail-closed runtime abort; it is not returned as
INTERNAL after ownership has already moved.

No raw non-OK return is legal after step 6 begins. A CAS loss in steps 8-9
retries, yields to the already-selected complete source outcome or aborts with
exit_group(70) on an invariant fault; it never returns INTERNAL after output
zeroing.

Source resource pressure, mailbox pressure, stale target liveness, timeout,
cancellation and destination transfer pressure are encoded by the frozen source
sum and return raw OK. They are not raw ABI failures.

## 9. RawCallStatusV1 behavior

The exact meanings are:

- OK: one complete canonical source result was written, or the resultless
  generated operation completed.
- ABI_MISMATCH: frame/schema/symbol/shape/type/context/handle-structure,
  hidden-binding, reserved-field, oversize, over-capacity, overlap or stale
  object contract mismatch was detected before state mutation.
- CORRUPT: an immutable runtime table or pre-claim runtime invariant was found
  internally inconsistent.
- RESULT_TOO_SMALL: result_ptr is otherwise valid but result_capacity is less
  than the row's exact result_bytes.
- INTERNAL: a non-source runtime service failed before any state or ownership
  mutation. All ordinary bounded resource failures use source outcomes instead.

A required nonzero result with a null pointer is ABI_MISMATCH, not
RESULT_TOO_SMALL. A one-byte-short valid span is RESULT_TOO_SMALL. An oversized
span is ABI_MISMATCH.

Generated code accepts only raw OK. ABI_MISMATCH, CORRUPT, RESULT_TOO_SMALL,
INTERNAL or any integer outside 0 through 4 emits the stable symbol, operation
and raw-code diagnostic and invokes exit_group(70). It never treats a raw status
as a source enum tag.

## 10. Concurrency and memory ordering

- Only the authenticated current Kernel worker executes or resumes the call.
  There is no second Actor worker identity.
- ActorSlot generation, execution ownership and Memory binding are loaded with
  acquire semantics and validated as one context before the frame is trusted.
- The caller owns the frame and pointed-to spans. It does not mutate them during
  the call.
- A blocking callee snapshots the 128-byte frame and all continuation metadata
  before release-publishing its wait state.
- A foreign completion producer may update only its frozen Kernel binding or
  authenticated completion word/owner target. It never dereferences the
  invocation frame, embedded join payload, Tetra stack, input span or output
  span.
- The resumed exact owner performs an acquire load of the completion epoch
  before reading producer data and writing the result span.
- Ownership intake and completion use the Actor runtime's generation-checked
  CAS transitions. No path converts a failed CAS into a second claim.
- The table is immutable after startup validation. Rows require no runtime
  allocation or lock.
- A migrated/resumed Actor or Task reacquires and revalidates its exact
  domain-authority pair before a caller-memory operation.

These rules preserve the runtime's single-worker invariant and prevent a frame
pointer from becoming a foreign-thread capability.

## 11. Scope and Task-specific semantics

The four scope-open symbols eliminate all optional-mode ambiguity:

- root: no parent, no deadline;
- root-until: no parent, exact deadline;
- child: exact parent, no deadline;
- child-until: exact parent and exact deadline.

A root symbol with any parent bytes is ABI_MISMATCH. A child symbol with an
all-zero parent is ABI_MISMATCH. An untimed symbol with nonzero deadline bits is
ABI_MISMATCH. A timed symbol with deadline zero is valid and returns the frozen
deadline-elapsed source outcome when appropriate.

task_scope_finish is the normal consuming path. It closes admission, drains and
returns the 16-byte scope result.

task_scope_unwind is generated-only. It consumes the scope, installs
PARENT_UNWIND as its fixed cause if no prior cause won, then cancels and drains.
It takes no user-selectable cause and has no result span. It cannot be emitted
for a normal lexical exit.

task_drop_scoped is generated-only for an explicit affine Task destructor before
scope finish. It validates both the exact scope and Task generation, consumes
the Task and installs HANDLE_DROPPED only if no earlier cause won. The automatic
normal-scope cleanup path does not call this symbol and does not install
HANDLE_DROPPED.

Task join, timed join, poll and cancel all use the authoritative 48-byte
TaskAcquire result shape. COMPLETED owns the TaskResult and no Task. PENDING,
TIMED_OUT, WAIT_RESOURCE_EXHAUSTED or TRANSFER_BLOCKED owns the same full-
generation Task and no result. WAIT_RESOURCE_EXHAUSTED is the pre-ARMING
nonterminal timed-join generation-reserve failure: flags HAS_TASK only, detail
and transfer_failure zero. No result can own both. Only `task_join_until` may
return this outcome; blocking join, poll and cancel reject it as ABI corruption.

No entry trampoline may publish a Task result from RUNNING or SCHEDULED. A
natural Task return switches to the scheduler stack and lets only the target
trampoline publish TASK_FINALIZE_READY=11 with worker zero. A pre-execution
terminal redirect may publish the same READY state only after proving the Task
stack was never entered. Every public result operation waits for the exact
scope owner to claim READY as TASK_FINALIZING, complete owned-region
TASK_OWNED-to-TASK_FINALIZING and publish CLOSED last. Cancellation, deadline
and shutdown entries use the membership CAUSE_PUBLISHING lease, then the
existing monotone Task bit and owner wake. The target and pre-entry READY paths
write the bit and clear WorkerLocal authority before READY; READY is their final
Task/composite/candidate access, and pre-entry returns its ticket DORMANT before
the post-READY wake.

## 12. ABI and digest graph

The integration must split static Actor physical identity into acyclic layers:

1. Actor source API digest;
2. Actor value/status-layout ABI digest;
3. static Actor/Task entry ABI digest, consuming 1, 2 and Memory CallABI v3;
4. final Actor physical envelope digest, consuming 1 through 3;
5. concrete per-program call-shape table digest;
6. Actor runtime base digest, consuming the static Actor envelope plus Kernel
   and Memory contracts;
7. static kind-32 `ACTOR_RUNTIME_INTEGRATED` digest, consuming the runtime base,
   structured scope, relations, supervisor factory, kind-13 composite layout,
   kind-31 entry ABI, Task-result header and exact Kernel/Memory leaves, but no
   distribution or program-specific bytes; and
8. P61 immutable logical program-registry digest/count;
9. P68 provider-bound physical dispatch-plan-v2 digest, consuming its frozen
   provider/leaf directories and direct-tree encodings; and
10. generated `ActorProgramTargetNoteV2`, the sole join consuming kind 31,
    kind 32, concrete call-shape table, P61 registry, P68 plan v2 and final
    capability union.

The static entry and kind-32 digests do not consume concrete shape rows or the
concrete table digest. Each concrete row embeds the static entry digest. P61
logical identity never consumes P68 final Code/layout, and P68 physical
identity never redefines P61 rows; TargetNoteV2 is their only join. This
orientation has no cycle and keeps Runtime handle 3 program-independent.

The canonical kind-31 preimage below remains byte-for-byte frozen. Its
`target_note|...` row is a non-exhaustive static-dependency annotation, not a
wire-schema authority. The exact 224-byte TargetNoteV2 fields, including P68
plan v2 and capability union, are normatively frozen by
`actor_task_program_dispatch_v1.md`; changing this explanatory distinction
does not change the kind-31 digest.

### 12.1 Canonical static entry-ABI preimage

The following exact UTF-8 bytes include the final LF and no CR. This is the
kind-31 `ACTOR_ENTRY_ABI` value and the value stored in every concrete call-
shape row. Symbol names and all numeric limits are part of the digest; concrete
program rows and the concrete table digest are excluded.

```text
schema=tetra.actor-task.entry-abi.linux-x64.v1
target=linux-x64-sysv
endian=little
actor_source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_value_status_layout_sha256=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
memory_callabi_v3_sha256=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
raw_status|OK=0|ABI_MISMATCH=1|CORRUPT=2|RESULT_TOO_SMALL=3|INTERNAL=4
signature|caller_memory=domain_u64_RDI,authority_u64_RSI,call_ptr_RDX|return=EAX_u32_RAX_high_zero
signature|no_caller_memory=call_ptr_RDI|return=EAX_u32_RAX_high_zero
frame|ActorTaskRuntimeCallV1|size=128|align=16|readonly=true
frame|0|abi_version|u16=1
frame|2|struct_bytes|u16=128
frame|4|operation|u16_exact_symbol_code
frame|6|flags|u16=0
frame|8|value_frame_ptr|u64
frame|16|value_frame_bytes|u64
frame|24|call_shape_ptr|u64_RData_row
frame|32|result_ptr|u64
frame|40|result_capacity|u64_exact_or_too_small
frame|48|primary_ref|bytes16
frame|64|secondary_ref|bytes16
frame|80|deadline_ns|u64
frame|88|entry_id|u32
frame|92|reserved_zero|u32
frame|96|call_shape_digest|bytes32
shape|ActorTaskCallShapeV1|size=256|align=64|immutable_RData=true
shape|0|row_version|u16=1
shape|2|row_bytes|u16=256
shape|4|operation|u16
shape|6|entry_kind|u16_NONE0_ACTOR1_TASK2
shape|8|input_value_bytes|u32
shape|12|input_token_count|u16
shape|14|reserved_zero0|u16
shape|16|result_value_bytes|u32
shape|20|result_token_count|u16
shape|22|result_align|u8
shape|23|reserved_zero1|u8
shape|24|row_flags|u32
shape|28|reserved_zero2|u32
shape|32|source_signature_digest|bytes32
shape|64|input_layout_digest|bytes32
shape|96|input_owner_token_digest|bytes32
shape|128|result_layout_digest|bytes32
shape|160|result_owner_token_digest|bytes32
shape|192|entry_abi_contract_digest|bytes32_this_static_digest
shape|224|row_digest|bytes32_sha256_domain_and_bytes0_to223
shape_flag|HAS_INPUT_FRAME=1|HAS_RESULT_FRAME=2|CALLER_MEMORY_BINDING=4
shape_flag|ENTRY_REQUIRED=8|PRIMARY_REQUIRED=16|SECONDARY_REQUIRED=32
shape_flag|DEADLINE_REQUIRED=64|RESULTLESS=128|bits8_to31_zero
symbol|1|__tetra_actor_spawn_typed_v1|actor_spawn|memory=yes
symbol|2|__tetra_actor_self_typed_v1|actor_self|memory=no
symbol|3|__tetra_actor_receive_typed_v1|receive_typed|memory=yes
symbol|4|__tetra_actor_receive_typed_until_v1|receive_typed_until|memory=yes
symbol|5|__tetra_actor_send_typed_v1|send_typed|memory=yes
symbol|6|__tetra_task_scope_open_root_v1|task_scope_open|memory=no
symbol|7|__tetra_task_scope_open_root_until_v1|task_scope_open_until|memory=no
symbol|8|__tetra_task_scope_open_child_v1|task_scope_open_child|memory=no
symbol|9|__tetra_task_scope_open_child_until_v1|task_scope_open_child_until|memory=no
symbol|10|__tetra_task_scope_cancel_v1|task_scope_cancel|memory=no
symbol|11|__tetra_task_scope_checkpoint_v1|task_scope_checkpoint|memory=no
symbol|12|__tetra_task_scope_finish_v1|task_scope_finish|memory=no
symbol|13|__tetra_task_scope_unwind_v1|generated_scope_unwind|memory=no
symbol|14|__tetra_task_spawn_payload_scoped_v1|task_spawn_with_payload|memory=yes
symbol|15|__tetra_task_join_scoped_v1|task_join|memory=yes
symbol|16|__tetra_task_join_until_scoped_v1|task_join_until|memory=yes
symbol|17|__tetra_task_poll_scoped_v1|task_poll|memory=yes
symbol|18|__tetra_task_cancel_scoped_v1|task_cancel|memory=yes
symbol|19|__tetra_task_checkpoint_current_v1|task_checkpoint|memory=no
symbol|20|__tetra_task_drop_scoped_v1|generated_Task_drop|memory=no
symbol|21|__tetra_monotonic_now_v1|monotonic_now|memory=no
presence|1|input=S|primary=none|secondary=none|deadline=none|entry=ACTOR|result=ActorSpawnResult|memory=yes
presence|2|input=none|primary=none|secondary=none|deadline=none|entry=none|result=ActorRefV1|memory=no
presence|3|input=none|primary=none|secondary=none|deadline=none|entry=none|result=ReceiveResult|memory=yes
presence|4|input=none|primary=none|secondary=none|deadline=required|entry=none|result=ReceiveResult|memory=yes
presence|5|input=M|primary=ActorRefV1|secondary=none|deadline=none|entry=none|result=SendResult|memory=yes
presence|6|input=none|primary=none|secondary=none|deadline=none|entry=none|result=TaskScopeOpen|memory=no
presence|7|input=none|primary=none|secondary=none|deadline=required|entry=none|result=TaskScopeOpen|memory=no
presence|8|input=none|primary=TaskScopeRefV1|secondary=none|deadline=none|entry=none|result=TaskScopeOpen|memory=no
presence|9|input=none|primary=TaskScopeRefV1|secondary=none|deadline=required|entry=none|result=TaskScopeOpen|memory=no
presence|10|input=none|primary=TaskScopeRefV1|secondary=none|deadline=none|entry=none|result=TaskScopeState|memory=no
presence|11|input=none|primary=TaskScopeRefV1|secondary=none|deadline=none|entry=none|result=TaskScopeState|memory=no
presence|12|input=none|primary=TaskScopeRefV1|secondary=none|deadline=none|entry=none|result=TaskScopeState|memory=no
presence|13|input=none|primary=TaskScopeRefV1|secondary=none|deadline=none|entry=none|result=none|memory=no
presence|14|input=P|primary=TaskScopeRefV1|secondary=none|deadline=none|entry=TASK|result=TaskSpawnResult|memory=yes
presence|15|input=none|primary=TaskScopeRefV1|secondary=TaskHandleV1|deadline=none|entry=none|result=TaskAcquire|memory=yes
presence|16|input=none|primary=TaskScopeRefV1|secondary=TaskHandleV1|deadline=required|entry=none|result=TaskAcquire|memory=yes
presence|17|input=none|primary=TaskScopeRefV1|secondary=TaskHandleV1|deadline=none|entry=none|result=TaskAcquire|memory=yes
presence|18|input=none|primary=TaskScopeRefV1|secondary=TaskHandleV1|deadline=none|entry=none|result=TaskAcquire|memory=yes
presence|19|input=none|primary=none|secondary=none|deadline=none|entry=none|result=TaskScopeState|memory=no
presence|20|input=none|primary=TaskScopeRefV1|secondary=TaskHandleV1|deadline=none|entry=none|result=none|memory=no
presence|21|input=none|primary=none|secondary=none|deadline=none|entry=none|result=InstantV1|memory=no
limit|symbol_count=21|operation_codes=1_to21|shape_rows=1_to65535
limit|input_value_bytes=8388608|result_value_bytes=8388656|owner_tokens=16384
limit|input_total_bytes=8519680|result_total_bytes=8519728|result_align=1_to16_power_of_two
table|header_bytes=64|row_bytes=256|rows_lexicographic_row_digest|exact_allocation
table|row_digest=sha256_tetra.actor-task-call-shape.v1_NUL_plus_bytes0_to223
table|table_digest=sha256_tetra.actor-task-call-shape-table.v1_NUL_plus_count_and_row_digests
validation|authenticate_execution_and_hidden_pair_then_snapshot128_then_validate_without_mutation
validation|complete_resource_preflight_then_no_fail_commit|raw_non_OK_never_mutates_or_writes_result
ownership|one_current_Kernel_worker|foreign_producer_never_reads_Tetra_spans_or_join_payload
object_contract|kind31=ACTOR_ENTRY_ABI|requirement_bit16|kind32=ACTOR_RUNTIME_INTEGRATED|requirement_bit17
object_requirement|typed_Actor_Task_call_implies_bits16_and17|structured_scope_implies_bits16_and17_plus_kind26|bits18_to63_zero
target_note|bind_kind31_kind32_concrete_call_shape_table_digest_program_descriptor_registry_digest
digest_excludes|concrete_shape_rows|concrete_table_digest|program_registry|target_note
change_control|successor_decision_clean_rebuild_negative_tests_two_independent_internal_reviews
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=14d640a644cdc6c10aca247611e2b5723cf14d4a3238ff5770b93bc05590ee12
payload_sha256=e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e
-->

Canonical static Actor/Task entry-ABI SHA-256:
`e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e`.

The following downstream contracts change:

- Actor source and physical contract preimages;
- Actor runtime base and final integrated digests;
- structured-scope physical and integrated digests;
- Actor supervision/relations contracts that consume the runtime digest;
- Actor wire and distribution envelopes that embed Actor language identity;
- compiler logical ABI, .t4i, T4, TOBJ, PLIR, cache and LTO keys;
- linker contract merge and target-note identity;
- compiler/internal/runtimeabi required symbol/signature tables;
- program-registry validation;
- release decision/evidence ledgers; and
- every report whose producer, schema, ABI or runtime input includes one of
  those digests.

No prior Actor runtime, structured-scope, distribution, target, performance or
release report remains current after this change.

## 13. Object and linker migration

Add object contract kinds 31 and 32:

    ACTOR_ENTRY_ABI
    ACTOR_RUNTIME_INTEGRATED

Add requirement bits 16 and 17:

    REQUIRES_ACTOR_ENTRY_ABI
    REQUIRES_ACTOR_RUNTIME_INTEGRATED

Bits 18 through 63 remain zero in v1. Every object that contains a typed
Actor/Task runtime call emits bits 16 and 17 and exact kind-31 and kind-32 rows.
It also emits one reserved 256-byte RData symbol per locally unique concrete
shape. STRUCTURED_SCOPE implies both requirements plus kind 26.

The linker performs this order before section merge or code selection:

1. validate the object-contract table and requirement closure;
2. require exact Actor source, value, entry and Memory CallABI v3 digests;
3. validate the kind-31 static entry digest and every reserved concrete row;
4. deduplicate rows, sort them and rebind each reserved row symbol;
5. resolve the existing kind-7 call-shape relocations;
6. emit and digest the immutable table;
7. require the exact 21-symbol runtime capability set;
8. require kind 32, its complete static dependency closure and the immutable
   P61 program-registry digest/count;
9. require P68's exact six-provider directory, leaf directory, provider-bound
   plan-v2 digest and final capability union; and
10. emit the 224-byte TargetNoteV2 binding kind 31, kind 32, concrete
    call-shape table, unchanged P61 registry, P68 plan v2 and final union.

Stale v2, domain-only, old 15-entry, single-scope-open or direct-argument
objects reject before code selection. There is no thunk, default mode, inferred
deadline, inferred parent, symbol alias or compatibility adapter.

Because the typed v1 surface is not implemented in runtimeabi yet, this is a
pre-release migration, not a break of a shipped v1 contract.

## 14. Exact negative tests

### Symbol and shape substitution

- call every symbol with each of the other 20 operation codes;
- call every symbol with a row for another operation;
- valid table-row pointer plus another row's digest;
- valid digest plus another table-row pointer;
- same row digest with a different 224-byte preimage;
- null, header, one-past-table and 64-aligned non-row pointers;
- pointers at every nonzero offset inside an otherwise valid row;
- wrong entry_abi_contract_digest;
- wrong source signature with physically identical layout;
- Actor entry used where Task entry is required and conversely.

### receive and scope-open separation

- receive symbol with a nonzero deadline;
- receive-until with deadline zero, which must be accepted;
- all 16 root/child by timed/untimed field-presence combinations;
- root with parent injection;
- child with an all-zero or partially zero parent;
- untimed scope open with nonzero deadline;
- timed scope open with zero deadline, which must produce the source
  deadline-elapsed behavior rather than ABI_MISMATCH.

### Frame and span safety

- null, 8-aligned and unaligned call pointers;
- every abi_version, struct_bytes, flags and reserved-bit mutation;
- value pointer without bytes and bytes without pointer;
- result pointer without capacity and capacity without pointer;
- authenticated rows with input_value_bytes 1, 7 or 9 and one owner token;
- authenticated rows with result_value_bytes 1, 7 or 9 and one owner token;
- compile-time slot multiplication overflow and u32 narrowing before row emit;
- message input 65,536 and 65,537;
- Actor-state/Task-payload input value 8,388,608 and 8,388,609;
- maximum input value plus one owner token: total 8,388,616;
- maximum input value plus 16,384 owner tokens: total 8,519,680;
- 16,385 input owner tokens with an otherwise valid value;
- Receive/Send result 65,568 and 65,569;
- ActorSpawn/TaskSpawn/TaskAcquire result value 8,388,656 and 8,388,657;
- maximum outer result value plus one owner token: total 8,388,664;
- maximum outer result value plus 16,384 owner tokens: total 8,519,728;
- 16,385 result owner tokens with an otherwise valid result;
- digest/count disagreement for zero, one and maximum token counts;
- result one byte short, exact and one byte large;
- every invalid result alignment;
- pointer-plus-length wrap at each boundary;
- frame/input/output overlap in both directions;
- partial-zero primary and secondary handles;
- a nonzero absent handle or deadline;
- nonzero padding in input and result physical layouts.

### Hidden Memory and execution context

- only domain, only authority and both zero;
- correct domain with wrong authority and conversely;
- another Actor's current pair;
- prior ActorSlot generation;
- WorkerLocal default-domain substitution;
- raw TLS-byte substitution;
- call from reactor, blocking-file, network, unmanaged and foreign threads;
- Actor simultaneously presented as running on two workers;
- resume after migration without reacquiring the pair.

### Ownership and lifecycle

- raw ABI_MISMATCH, CORRUPT, RESULT_TOO_SMALL and INTERNAL leave input bytes,
  owner tokens, handles, queues and runtime state unchanged;
- source failure returns the byte-identical sole S, M or P owner;
- Task transfer pressure restores RESULT_READY and returns the same Task;
- timeout-versus-result claim at both linearization orders;
- scope normal finish never installs PARENT_UNWIND;
- scope unwind installs PARENT_UNWIND and does not expose a cause argument;
- explicit Task drop installs HANDLE_DROPPED only when first;
- automatic finish cleanup does not install HANDLE_DROPPED;
- producer completion never dereferences the suspended frame or stack;
- frame mutation race under a hostile native harness is detected by the
  owner-private snapshot discipline and never shared with a producer.

### Instant lowering

- delay=-2,147,483,648 and -1 return none without a clock call;
- delay=0 calls the clock and returns now;
- delay=2,147,483,647 uses checked zero-extension and multiplication;
- multiplication and addition overflow return none;
- no source integer cast can construct InstantV1.

### Object and evidence freshness

- missing bit 16 with a typed call;
- missing bit 17 or kind 32 with a typed call;
- bit 16 with no kind-31 static entry row;
- bit 17 with no kind-32 static integrated row;
- kind-31 row with no concrete reserved row for an emitted call;
- structured-scope bit without bit 16;
- stale v2/domain-only CallABI object;
- old single-scope-open object;
- missing or extra runtime symbol;
- a target note with stale kind31, kind32, concrete table, P61 registry, P68
  provider-bound plan-v2 or final-union digest;
- direct RUNNING/SCHEDULED to TASK_FINALIZING, READY with nonzero worker,
  wrong-owner READY claim, lifecycle FINALIZING before membership
  TERMINAL_PUBLISHING or public result construction before exact-owner
  finalization;
- candidate construction after READY, WorkerLocal/current_actor retained across
  READY, pre-entry wake before ticket DORMANT, missing CAUSE_PUBLISHING lease or
  a delayed cause-producer Task-bit write after event consumption;
- timed-join generation exhaustion encoded as transfer pressure, any
  WAIT_RESOURCE_EXHAUSTED TaskAcquire without same Task/flags1/zero detail and
  failure, that outcome from task_join/task_cancel/task_poll, a nonterminal
  external Task at `UINT64_MAX`, successor reuse at persistent
  `UINT64_MAX-1`, or transfer retry that rearms;
- reuse of an Actor report after any producer/schema/ABI/runtime digest change.

## 15. Verification gates

The integration is complete only when all of these are machine checked:

1. compiler CallABI v3 derives exactly two hidden slots only for normalized
   caller-memory calls and preserves the existing 65,536-slot bound;
2. golden tests freeze the 128-byte frame, 256-byte row, separate value-byte and
   token-count fields, derived total formulas and 64-byte table header;
3. generated symbol/signature tests freeze all 21 entries and reject aliases;
4. object-contract tests freeze kind 31, bit 16 and requirement closure;
5. linker tests prove stable lexicographic dedup, row-pointer rebinding and
   collision failure;
6. runtime entry tests execute every operation's exact presence matrix;
7. property/fuzz tests mutate every frame, row, span and reserved field;
8. concurrency tests prove foreign producers never dereference Tetra spans;
9. ownership tests prove no raw non-OK mutation and exactly one affine owner;
10. digest-DAG validation reports zero cycles and the intended invalidation
    cascade;
11. runtimeabi tests reject the legacy MVP/old typed signatures;
12. target-note/cache/LTO tests reject stale v2 and old entry contracts;
13. docs and manifest validators consume the regenerated literal digests;
14. git diff --check and the strict line-length validator pass; and
15. two independent swarm reviewers accept the integrated contract, followed by
    a separate Actor ABI red-team pass.

The integrating task computes every new literal SHA-256 from the exact canonical
preimage in the same change. A missing literal, hand-entered digest without a
replay command or digest mismatch is a hard failure.

Focused baseline evidence collected by this packet:

    GOCACHE=$HOME/.cache/tetra-language/go-build-actor-entry-abi \
      go test ./compiler/internal/callabi ./compiler/internal/runtimeabi/...

Result: PASS. The persistent cache was then cleaned with go clean -cache.
This proves only the inspected legacy baseline, not implementation of this
decision.

## 16. Rejected alternatives and forbidden shortcuts

Rejected:

- one receive symbol with a timed flag;
- one scope-open symbol with root/child/timed flags;
- a tag-only universal dispatcher;
- variable direct SysV signatures for generic values;
- sret plus RawCallStatus in a second return channel;
- null meaning an absent deadline or parent;
- deadline zero meaning absence;
- ambient current scope;
- a caller-selected unwind cause;
- caller Memory binding used to release another Task's storage;
- lookup by entry ID without a logical/type digest;
- a row pointer without a redundant row digest;
- a digest without full-preimage collision checking;
- a physical ABI digest that consumes its own concrete table;
- reuse of an old runtime symbol through a compatibility thunk; and
- treating raw statuses as source outcomes.

## 17. Compatibility boundary

The compatibility boundary is exact equality of:

- Actor source API digest;
- Actor value/status-layout ABI digest;
- static Actor/Task entry ABI digest;
- Memory CallABI v3 digest;
- object-contract schema/registry digest, bit closure and distinct final
  capability-union digest;
- program-registry digest;
- concrete call-shape table digest; and
- target runtime capability digest.

Any inequality is stale and rejects before code selection or runtime start.
There is no mixed-version execution.

## 18. Residual risks

1. The new shape table adds linker work and a worst-case 16,776,960-byte
   read-only program section. It is exact-sized and bounded; a later measured
   format compression would require a new digest and cannot silently change v1.
2. Two cache lines are copied per call. This is expected to be dominated by
   ownership transfer, mailbox and scheduler work, but performance evidence must
   measure send/receive and Task poll hot paths.
3. The compiler currently implements CallABI v2 only. v3 implementation is a
   hard predecessor to typed Actor lowering.
4. Product documents currently have a monolithic Actor physical digest.
   Integration must perform the acyclic digest split in one versioned change.
5. The current runtimeabi package is legacy. No end-to-end executable evidence
   exists until the typed symbol table and runtime calls are implemented.

None of these risks delegates a design choice to the implementation agent.

## 19. Independent review record

The design consumed independent prior Actor consistency challenges from
/root/actor_contract_consistency_review and the P24/P25 Actor adjudications.
Those artifacts did not review this exact entry-frame proposal, so this record
does not falsely claim that they signed it.

A direct adversarial review request was sent to
/root/actor_contract_consistency_review for:

- the caller-memory operation set;
- receive/scope-open separation;
- unwind/drop lifecycle;
- digest-cycle orientation; and
- raw non-OK ownership behavior.

The integrating coordinator records that agent's actual finding and at least one
additional independent final reviewer ID in the workflow review artifact. Agent
IDs are review evidence, not human names or signatures.

## 20. Source digests

Directly inspected file digests at adjudication:

- docs/architecture/actor_language_api_v1.md
  - 74952218f937fb27dc5c358b75f77c5126e539c565d625b998b6a95ada37db2a
- docs/architecture/actor_runtime_v1.md
  - f4ae1a29b909d80af6385bde38581d4c5542f9c1c6db24470b30428f4df973bc
- docs/architecture/memory_language_api_v1.md
  - a05f575d397a7136bfc3b6d0ed8d400dd64eafc47e964f215e01c4e8c3b749e3
- docs/architecture/object_contract_digest_table_v1.md
  - eeee91d45bf1db3cf6700a86280c22d98ef80ee37e68354b9dbc8f5e20116801
- compiler/internal/callabi/linux_x64.go
  - b0838c051f6842c7c4d9899898abd631e40b797018dd3fa7768f01aadfd7ea3b
- compiler/internal/callabi/owner_token.go
  - 843f8b604b064045e2ae255e538a4e90ddc801562ad47b6a14d09ea7adfa361e
- compiler/internal/callabi/callabi_test.go
  - 32e74a41fac54b5cc8e13c72daa65d13617eef2755d2328115221c22c3a652a4
- compiler/internal/runtimeabi/runtimeabi.go
  - 8a5f98ad19d73c58195a08fbfe9492da98a4c88cb8eb0451e67724c271b3eb61
- results/P24-actor-join-api-adjudication.md
  - 7d417824976e61aaf6465628ba2530a0db360c23f408b68c4d21d9f0e3288f7c
- results/P25-actor-runtime-final-rewrite-draft.md
  - 76f3402b8f9e97ca1f516525d431bd13c0f801ac617371efabf990d0a7ab893a

Canonical embedded contract digests checked:

- Actor source API:
  0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9.
- Memory CallABI v3:
  b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e.

## 21. Confidence

Confidence: 0.94 (high).

The remaining 0.06 reflects implementation and benchmark evidence that cannot
exist before the selected ABI is integrated. The semantic, ownership, failure,
layout, symbol, digest-order and migration decisions are closed.
