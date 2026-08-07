# Tetra Actor/Task Program Registry v1

Status: `DECIDED`

Decision ID: `P61-ACTOR-TASK-PROGRAM-REGISTRY-V1`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This versioned product contract freezes the general linux-x64 Actor/Task
program registry. It is normative for compiler lowering, TOBJ v8, linker RData,
runtime startup, P68 dispatch, P74/D24 projection, supervisor-factory
cross-checks, target note v2, cache/LTO identity and release evidence. It does
not claim that the
implementation already exists.

Provenance is the autonomous decision
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/
P61-actor-task-program-registry-v1.md` at SHA-256
`9783bd05ebccb6167156c5b294db0307b53f3784bb91e128d17a44ab481caf64`.
Primary architecture review is
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/
P61-actor-program-registry-architecture.md` at SHA-256
`b4c2151a3f744508fd619b76f35113c4a37920881a656d019e8a1796e4437758`.
Those agent artifacts are technical evidence, not human signatures.

The V1-085 evidence-registry boundary in section 19.1 consumes autonomous
terminal decision `TD-008C-ACTOR-TERMINAL-PROOF-V1` from
`P181-actor-terminal-successor.md`, SHA-256
`5f4781834d0973840c51516dc9322c038efb7390636f020de4a2b0bf8ce3d6d6`.
Its reviewer agent IDs are internal technical evidence, not human signatures.

## 1. Outcome

Every Actor-enabled final image has one immutable
`ActorTaskProgramRegistryV1`. It contains one 128-byte header followed by zero
through 4,096 exact 448-byte rows. Actor and Task rows share one bounded ID
namespace. The linker alone assigns final IDs and emits final bytes. The later
deterministic integration owner joins its unchanged registry digest/count with
P68 provider-bound plan v2, kind 31, kind 32, call shapes and capability union in
`ActorProgramTargetNoteV2`.

The registry directly authenticates:

- Actor-versus-Task entry kind;
- exact Code-symbol identity;
- exact monomorphized logical ABI;
- state/payload and message/error descriptors;
- Task result descriptor and transfer plan;
- Actor Sendable-schema registry;
- exact Actor-spawn or Task-spawn call-shape row;
- object kind 31 `ACTOR_ENTRY_ABI`;
- Actor source API; and
- Memory CallABI v3.

It stores no function pointer, mutable registration state, source-order ID,
truncated hash, factory row, remote row, kind-32 digest, capability-union digest
or target-note digest.

## 2. Terminology and namespaces

`ActorTaskEntryIDV1` is the final general program-entry ID type. Its numeric
range is `0x1000..0x1fff`.

The physical source values remain:

```text
ActorEntryV1 = entry_id:u32@0, reserved_zero:u32@4
TaskEntryV1  = entry_id:u32@0, reserved_zero:u32@4
```

They are both eight bytes aligned to eight but remain distinct source types.
The row kind prevents cross-use.

These are separate typed namespaces even when a numeric value is equal:

- `ActorTaskEntryIDV1`;
- `SupervisorFactoryIDV1`; and
- `RemoteActorEntryIDV1`.

Numeric equality never authorizes type or registry substitution.

The term **general program registry** in Actor contracts means only
`ActorTaskProgramRegistryV1`. **Factory registry** means only
`SupervisorFactoryRegistryV1`. **Remote-entry registry** means the concrete D24
projection. **Kernel program-dispatch registry** means the Execution Kernel's
lane/domain registry. These terms are not aliases.

## 3. Source eligibility and semantic inputs

An Actor candidate is one named, zero-capture monomorphized
`ActorEntry<S,M>`. Its source function has the exact compiler-owned Actor-entry
logical signature, consumes `S`, fixes `M`, returns `Int` and carries the
declared Actor effects. An integer, closure, dynamic string, capturing function
or unbound generic cannot construct it.

A Task candidate is one named, zero-capture monomorphized
`TaskEntry<P,E>`. Its source function consumes `P`, returns `Int`, throws `E`
and carries its exact compiler-owned logical signature. The same forbidden
source forms apply.

Before a candidate exists, the compiler has produced exact canonical inputs:

- fully qualified TOBJ Code-symbol bytes;
- TOBJ Code-symbol contract and call-ABI digests;
- logical entry ABI digest;
- state/message or payload/error ReleaseDescriptor digests;
- generated `TaskResult<E>` descriptor and result transfer plan for Task;
- generated Sendable-schema registry for Actor message type `M`;
- exact operation-1 or operation-14 call-shape row;
- Actor source-API digest;
- Memory CallABI v3 digest; and
- object kind-31 Actor/Task entry-ABI digest.

Every present semantic input has a nonzero canonical digest, including a
zero-sized type, `Never`, an empty transfer plan and an empty Sendable schema.
Zero never means derive, ignore or accept a default.

## 4. Target and final symbol

This v1 registry is only for target ID 1:

```text
architecture = x86-64
OS = Linux
ABI = SysV LP64
endianness = little
```

Every multibyte scalar is little-endian. Every digest field is 32 raw bytes,
never ASCII hexadecimal.

The linker emits exactly one final 64-aligned RData symbol:

```text
__tetra_actor_task_program_registry_v1
```

Its exact extent is header plus rows. It has no trailer. The name is reserved;
a user or ordinary object definition rejects. Final ELF RData is `R--` with no
writable alias. PE, Mach-O, Wasm and every non-linux-x64 target reject this v1
registry rather than adapting it.

## 5. Header ABI

`ActorTaskProgramRegistryHeaderV1` is exactly 128 bytes and aligned to 64.

| Offset | Bytes | Field | Exact rule |
| ---: | ---: | --- | --- |
| 0 | 8 | `magic` | ASCII `TATPRV1` followed by NUL |
| 8 | 4 | `abi_version` | `u32 = 1` |
| 12 | 4 | `header_bytes` | `u32 = 128` |
| 16 | 4 | `row_bytes` | `u32 = 448` |
| 20 | 4 | `row_count` | `u32`, 0 through 4,096 |
| 24 | 4 | `actor_row_count` | `u32`, at most `row_count` |
| 28 | 4 | `task_row_count` | `u32`, at most `row_count` |
| 32 | 4 | `target_id` | `u32 = 1` |
| 36 | 4 | `flags` | `u32 = 0` |
| 40 | 8 | `rows_bytes` | checked `u64 = row_count * 448` |
| 48 | 32 | `registry_digest` | exact section 9 formula |
| 80 | 32 | `actor_entry_abi_digest` | exact kind-31 digest |
| 112 | 16 | `reserved_zero` | all zero |

Exact count and extent rules are:

```text
actor_row_count + task_row_count == row_count
rows_bytes == checked_u64(row_count) * 448
registry_extent_bytes == checked_u64(128) + rows_bytes
```

Rows begin immediately at registry offset 128. There is no inter-row padding.
The maximum rows extent is 1,835,008 bytes. The maximum complete extent is
1,835,136 bytes.

## 6. Row ABI

`ActorTaskProgramRegistryRowV1` is exactly 448 bytes and aligned to 64.

| Offset | Bytes | Field | Exact rule |
| ---: | ---: | --- | --- |
| 0 | 4 | `entry_id` | dense final ID |
| 4 | 2 | `row_version` | `u16 = 1` |
| 6 | 2 | `entry_kind` | Actor 1 or Task 2 |
| 8 | 4 | `row_bytes` | `u32 = 448` |
| 12 | 2 | `spawn_operation` | Actor 1; Task 14 |
| 14 | 2 | `reserved_zero0` | zero |
| 16 | 4 | `binding_mask` | exact section 7 value |
| 20 | 4 | `entry_symbol_section` | TOBJ `CODE=1` |
| 24 | 4 | `flags` | zero |
| 28 | 4 | `reserved_zero1` | zero |
| 32 | 32 | `entry_symbol_digest` | exact section 8 identity |
| 64 | 32 | `entry_logical_abi_digest` | exact monomorphized ABI |
| 96 | 32 | `state_or_payload_descriptor_digest` | kind-specific |
| 128 | 32 | `message_or_error_descriptor_digest` | kind-specific |
| 160 | 32 | `task_result_descriptor_digest` | zero for Actor |
| 192 | 32 | `task_result_transfer_plan_digest` | zero for Actor |
| 224 | 32 | `actor_sendable_registry_digest` | zero for Task |
| 256 | 32 | `spawn_call_shape_row_digest` | operation 1 or 14 row |
| 288 | 32 | `actor_entry_abi_digest` | exact kind 31 |
| 320 | 32 | `actor_source_api_digest` | exact source API |
| 352 | 32 | `memory_callabi_v3_digest` | exact CallABI v3 |
| 384 | 32 | `program_key_digest` | ID-independent key |
| 416 | 32 | `row_digest` | assigned-ID-dependent row |

Offsets cover `[0,448)` without implicit padding. All 448 bytes enter the final
registry digest.

## 7. Closed enums and kind-specific fields

The closed entry-kind enum is:

```text
ACTOR = 1
TASK  = 2
```

Every other value rejects. There is no none, factory, remote or extension row
kind in v1.

The binding-mask bits are:

```text
bit 0 STATE_OR_PAYLOAD_DESCRIPTOR
bit 1 MESSAGE_OR_ERROR_DESCRIPTOR
bit 2 TASK_RESULT_DESCRIPTOR
bit 3 TASK_RESULT_TRANSFER_PLAN
bit 4 ACTOR_SENDABLE_REGISTRY
bits 5..31 zero
```

The exact masks are:

```text
Actor = 0x00000013
Task  = 0x0000000f
```

The mask is redundant integrity data, not a feature negotiation field.

### 7.1 Actor row

An Actor row requires:

- kind 1;
- spawn operation 1;
- mask `0x13`;
- nonzero state and message ReleaseDescriptor digests;
- zero Task-result descriptor and transfer-plan digests;
- nonzero generated Sendable-schema-registry digest for `M`;
- the exact operation-1 call-shape row with entry kind Actor; and
- nonzero symbol, logical, kind-31, source-API and CallABI digests.

### 7.2 Task row

A Task row requires:

- kind 2;
- spawn operation 14;
- mask `0x0f`;
- nonzero payload and error ReleaseDescriptor digests;
- nonzero generated `TaskResult<E>` descriptor digest;
- nonzero generated Task-result transfer-plan digest;
- zero Actor Sendable-schema-registry digest;
- the exact operation-14 call-shape row with entry kind Task; and
- nonzero symbol, logical, kind-31, source-API and CallABI digests.

## 8. Code-symbol identity

The final row stores no address. `entry_symbol_digest` is:

```text
SHA256(
  UTF8("tetra.actor-task-entry-symbol.v1\0")
  || LE16(entry_kind)
  || LE16(spawn_operation)
  || LE32(symbol_name_bytes)
  || exact_symbol_name_UTF8
  || entry_logical_abi_digest[32]
  || code_symbol_call_abi_digest[32]
)
```

`exact_symbol_name_UTF8` is the fully qualified TOBJ linker symbol byte string.
It is 1 through 65,535 bytes, valid UTF-8 and contains no NUL. Bytes are used
without normalization, case folding or locale transformation.

The matching TOBJ v8 symbol:

- occurs exactly once in the final Code namespace;
- has section `CODE=1`;
- has `HasContractDigest=true` and exact
  `ContractDigest=entry_logical_abi_digest`;
- has `HasCallABIDigest=true` and the exact call-ABI digest in the preimage; and
- has the compiler-frozen Actor or Task program-entry physical call shape.

The linker retains the full symbol preimage through publication. Equal symbol
digest with a different full preimage is a deterministic collision error.
Matching only spelling, only logical digest or only an offset is forbidden.

## 9. Digest contracts

### 9.1 Program key

The ID-independent key is:

```text
program_key_digest = SHA256(
  UTF8("tetra.actor-task-program-key.v1\0")
  || exact_row_bytes_4_through_383
)
```

The 380 bytes include row version, kind, operation, mask, symbol section,
flags/reserved values and all eleven upstream digest fields. They exclude final
ID, the key field and row digest.

### 9.2 Final row digest

After ID assignment:

```text
row_digest = SHA256(
  UTF8("tetra.actor-task-program-row.v1\0")
  || exact_final_row_bytes_0_through_415
)
```

It binds the final ID and program key without hashing itself.

### 9.3 Final registry digest

Let `H0` be the exact final header with bytes 48 through 79 replaced by zero.
Let `R` be exact final rows concatenated in ascending ID order.

```text
registry_digest = SHA256(
  UTF8("tetra.actor-task-program-registry.v1\0")
  || H0
  || R
)
```

The linker writes the result into header bytes 48 through 79 only after the
complete preimage is checked. An independent reader zeroes those bytes and
recomputes the value. The digest covers header versions, target, counts,
kind 31, rows and every reserved byte. There is no self-cycle.

### 9.4 Canonical empty registry

For zero rows, header counts and `rows_bytes` are zero and kind 31 is:

```text
3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6
```

The exact registry digest is:

```text
9887dce5f06ba94671500bb9b39c85691169e40c8a3dc5c744dad767e960c7b3
```

It was independently reproduced from the exact 128 bytes with Python hashlib
and Perl Digest::SHA. A successor kind-31 contract necessarily changes the
empty digest and invalidates all consumers.

## 10. Compiler input row

The compiler emits one 448-byte `ActorTaskProgramInputRowV1` for each locally
referenced unique entry. It has the final-row layout with exactly:

```text
entry_id = 0
row_digest = 32 zero bytes
```

Every other field is final, including `program_key_digest`. These two provisional
values are legal only in the compiler-input schema. A final parser rejects them.

The compiler-reserved candidate symbol is:

```text
__tetra_actor_task_program_input_v1_k<64-lowercase-hex-program-key-digest>
```

It is an exact 448-byte, 64-aligned RDATA symbol. The name suffix must equal the
embedded key. A source definition, wrong extent, wrong alignment or name/key
mismatch rejects.

Duplicate candidate symbols are the only duplicate-name exception for this
prefix. They coalesce only when all 448 bytes and retained symbol preimages are
identical. A difference is a collision error.

## 11. Relocation and opaque entry construction

Each generated use of a program entry emits TOBJ v8
`RelocRDataDisp32=7` to the exact candidate symbol with addend zero. The linker
rebinds that symbol to its final row before relocation.

Generated code constructs the eight-byte opaque value by:

1. loading the final row address;
2. loading `entry_id:u32` from row offset zero; and
3. clearing the upper `reserved_zero:u32`.

There is no program-ID relocation, writable fixup table or runtime registration.
The final dispatch mapping uses verified direct Code leaves. No row contains a
function pointer.

## 12. Deterministic linker algorithm

The linker performs this exact order before section selection or relocation:

1. validate object-contract rows and fixed-point requirement closure;
2. require exact Actor source API, Memory CallABI v3 and kind 31;
3. parse every candidate and retain exact bytes 4 through 383;
4. retain exact symbol-name and Code-symbol call-ABI preimages;
5. recompute every candidate key and Code-symbol identity;
6. validate all descriptors, Task plans and Actor Sendable registries;
7. require the exact matching operation-1 or operation-14 call-shape row;
8. reject equal digest with different retained full preimage;
9. deduplicate byte-identical candidates;
10. reject one canonical Code symbol attached to divergent candidates;
11. sort unique candidates by unsigned key-digest bytes;
12. reject more than 4,096 unique candidates;
13. assign ordinal `i` the ID `0x1000+i`;
14. compute final row digests and Actor/Task counts;
15. emit rows in ascending ID order;
16. construct, digest and independently reparse the final header and rows;
17. rebind candidate symbols to final row offsets;
18. resolve RData relocations;
19. hand final rows to P68 leaf/directory/plan production; and
20. hand unchanged registry/count to the deterministic owner that joins P68
    plan, kind 32 and capability union into target note v2.

There is no source-order or secondary tie-breaker. Equal key digest with a
different preimage fails rather than being reordered.

Final IDs are dense over `[0x1000, 0x1000+row_count)`. They are stable under
source, declaration, module and object-input reorder for an unchanged unique key
set. Adding or removing a key may renumber later ordinals. IDs are link-image-
local and must not be persisted as cross-build identity.

## 13. Cross-validation rules

Before finalization, the linker proves:

1. Header and every row carry the sole final kind-31 digest.
2. Every source-API and CallABI field equals the inputs consumed by kind 31.
3. Each exact call-shape row exists once in the final table.
4. Call-shape operation, kind, layouts, owner-token identities and kind 31 match.
5. Actor operation is 1; Task operation is 14.
6. Descriptor digests correspond to the same source types as the logical ABI.
7. Task result and transfer plan correspond to the same `TaskResult<E>`.
8. Actor Sendable registry corresponds to the same message type `M`.
9. Code symbol, logical contract and call ABI match the symbol identity.
10. Candidate name, key, extent, alignment and bytes agree.
11. Target-note registry count and digest equal the independent final parse.

No cross-check is inferred from a common source spelling. Equality is exact
canonical bytes or raw digest equality with retained full-preimage checks.

## 14. Ownership, lifecycle and memory ordering

The compiler owns eligibility, monomorphization, upstream semantic producers,
candidate bytes and relocation sites. It never assigns final IDs.

One linker owner owns cross-object collision checks, deduplication, ordering,
ID assignment, final bytes, digest calculation and candidate rebinding. A later
deterministic integration owner alone writes target-note-v2 fields. Parallel
parsing may publish a candidate only after complete local validation.
Finalization is serialized.

The loader publishes complete immutable RData before runtime startup. Startup
independently reparses header and rows, recomputes the digest and compares
target note v2 before registry, slot or Task-scope exposure.

Runtime never inserts, removes or patches a row. Registry lifetime equals image
lifetime. It needs no atomics, locks, hazard pointers, ABA protection, allocator
charge or shutdown reclamation. Existing Actor/Task lifecycle ordering remains
the only runtime ownership authority.

## 15. Digest DAG and namespace joins

The canonical direction is:

```text
Actor source API + Memory CallABI v3 + entry/value schemas
    -> kind 31 ACTOR_ENTRY_ABI
    -> exact concrete operation-1 or operation-14 call-shape row

kind 31 + exact call-shape row + entry logical ABI + descriptors
    + Code symbol metadata
    -> complete compiler program input candidate
    -> final general program row

final general rows
    -> ActorTaskProgramRegistryV1

static Actor/Task runtime contracts excluding D24 and final program bytes
    -> kind 32 ACTOR_RUNTIME_INTEGRATED

kind 32 + selected static object-contract rows, including kind 24 when present
    -> final capability union

final rows + retained objects + relocated specialized leaves and providers
    -> P68 provider/leaf directories and provider-bound dispatch plan v2

kind 31 + kind 32 + call-shape table + unchanged general registry
    + P68 provider-bound plan v2 + final union
    -> ActorProgramTargetNoteV2
```

The program row contains no kind 32, D24, factory, capability-union or target-
note digest. Kind 31 is a hard predecessor of the exact operation-specific
shape row, and that final row is a hard predecessor of the complete P61 input
candidate. There is no independently promotable shape candidate or partially
serialized program candidate. Kind 32, P68 plan v2 and the capability union
remain independent only after their own predecessors and join at the
deterministic TargetNoteV2 record.

This graph has zero cycles.

### 15.1 Supervisor factory

Factory and general program IDs are distinct types. A supervisor factory naming
`ActorEntry<S,M>` must match exactly one Actor row by:

```text
entry_logical_abi_digest
state_descriptor_digest
message_descriptor_digest
```

Factory key/ID does not feed the general row. General ID/digest does not feed
the factory key. This linker cross-check creates no digest backedge.

### 15.2 D24 remote-entry projection

Static kind 24 does not consume concrete program rows. The general registry does
not consume D24, remote serializer, executable or transport identity.

The concrete D24 remote registry is a downstream filtered projection of Actor
rows after P74 semantic-closure production. Each remote row reuses the exact
general `entry_id` and binds:

```text
actor_task_program_row_digest
actor_task_program_registry_digest
remote_entry_executable_closure_digest
```

The existing ambiguous remote-row token named
`remote_entry_registry_digest_32` is replaced by
`actor_task_program_registry_digest_32`. The enclosing remote-registry digest is
computed after finalized remote rows and is never stored in its own row
preimage. A fixed-point or self-hash is forbidden.

`remote_entry_executable_closure_digest` is P74 address-independent semantic
identity. It is not P68 plan/leaf identity. `RemoteActorEntry` remains a
distinct type. Numeric equality cannot convert a local Actor entry into a
remotely admissible one.

### 15.3 Capability union and target note

The capability union contains static object-contract rows, not concrete general
program rows. The general registry does not consume the union. The final
integration owner joins P61 registry, P68 plan and union as separate target
note v2 fields. A union, kind-32, P68 or P74 digest inside a P61 row is invalid.

## 16. Failure and rollback behavior

### 16.1 Compile time

Reject before candidate emission:

- closure, dynamic string, integer or capturing entry construction;
- a generic entry not fully monomorphized;
- wrong Actor/Task signature, effects or ownership;
- missing or zero semantic producer digest; or
- malformed candidate symbol identity.

### 16.2 Link time

Reject before Code selection, RData merge or relocation:

- malformed candidate/header/row bytes;
- wrong kind, operation, mask, section, target, flag or reserved byte;
- missing, ambiguous, non-Code or wrong-contract entry symbol;
- digest collision with different full preimage;
- one symbol with divergent candidate semantics;
- missing or mismatched call-shape row;
- sparse, duplicate, descending or out-of-range final IDs;
- 4,097 unique candidates;
- key, row, count, extent or registry mismatch;
- stale kind-31, source-API or CallABI input;
- TOBJ v7, old cache/LTO bytes or a source-defined reserved symbol; or
- target-note digest/count mismatch.

Failure discards the disposable output. It does not retain a partial final
image or mutate canonical integration state.

### 16.3 Runtime

Startup mismatch exposes no registry, ActorSlot, Task scope, span, payload or
dispatch state. Immutable-image contradiction uses the selected fatal ABI-
corruption path and preserves evidence.

An unrecognized ID, wrong kind or stale row at a typed operation returns
`ABI_MISMATCH` without ownership mutation. If it contradicts authenticated
immutable startup state, it is fatal corruption.

There is no FNV, string, descriptor-only, factory, D24, dynamic-registration or
compatibility fallback.

## 17. Migration and compatibility

Implementation order is fixed:

1. implement TOBJ v8 RData and object-contract closure;
2. add exact compiler candidate serialization and tests;
3. add linker full-preimage collection and assignment;
4. reuse `RelocRDataDisp32=7` for candidate-to-final-row rebinding;
5. replace every promotable FNV Actor/Task entry path;
6. add independent final writer/reader and golden vectors;
7. emit P68 leaf/directory/plan inputs and hand unchanged digest/count to the
   final 224-byte target-note-v2 join;
8. add supervisor-factory and P74/D24 projection cross-checks;
9. run native startup, dispatch and disassembly tests; and
10. replay cache, LTO, kind32, union, note, manifest and evidence digests.

Compatibility is exact equality of target, header/row schema, digest domains,
upstream contract digests and parsed final bytes. These are stale, incompatible
inputs with no production adapter:

- TOBJ v7;
- FNV or any truncated-hash entry ID;
- compiler-assigned final IDs;
- sparse/probed ID tables;
- descriptor-only or variable-length rows;
- Kernel, factory or D24 registry substitution;
- the old 128-byte Actor program note;
- an old empty-registry digest; and
- cached or reported bytes from a different key set.

## 18. Negative tests

Required writer/reader vectors cover zero, one Actor, one Task, mixed Actor/Task,
three rows and 4,096 rows. Both implementations must produce the same exact
bytes and digests independently.

Required negative tests include:

- mutate every header scalar, reserved byte and row field independently;
- wrong magic, version, target, sizes, counts, extent, trailer or endian;
- wrong, zero, stale or kind-forbidden digest;
- Actor operation 14, Task operation 1 or any other operation;
- Actor mask other than `0x13` and Task mask other than `0x0f`;
- Actor Task fields or Task Actor-Sendable field nonzero;
- missing Actor state/message/Sendable inputs;
- missing Task payload/error/result/transfer inputs;
- zero-sized types, `Never` and empty canonical plan/schema positive vectors;
- source, declaration, module and object-input reorder determinism;
- byte-identical candidate deduplication;
- key-digest collision with different bytes 4 through 383;
- symbol-digest collision with different full symbol preimage;
- one Code symbol with divergent semantic candidates;
- missing, duplicate, RDATA, DATA or wrong-contract entry symbol;
- malformed UTF-8, NUL, empty or overlong symbol name;
- candidate name/key, alignment and extent mismatch;
- missing or mismatched concrete call-shape row;
- ID gap, duplicate, descent, `0x0fff`, `0x2000` and row 4,097;
- kind-7 relocation not rebound to the final row;
- nonzero opaque upper u32;
- function pointer or FNV constant in final dispatch;
- factory numeric-ID substitution or ambiguous Actor match;
- D24 independently assigned ID or stale general row/registry digest;
- kind 32, D24, factory or union digest inside a program row;
- stale target note, cache, LTO object, manifest or evidence; and
- any failure occurring after forbidden slot/span/payload mutation.

## 19. Evidence contract

The implementation produces:

- `docs/contracts/actors/actor-task-program-registry.v1.json`;
- independent zero/one/mixed/max writer and reader vectors;
- final ELF RData and symbol-map evidence;
- dispatch disassembly evidence; and
- one `tetra.actor-task-program-registry-evidence.v1` component inside
  `reports/v1_0/actors/actor-runtime-v2.json`.

The evidence component records:

- clean source commit and tree identity;
- this contract and generator source digests;
- exact kind-31, source-API and CallABI digests;
- retained program-key and symbol-preimage digests;
- Actor, Task and total counts;
- exact header and row output digests;
- final registry, P68 plan and target-note-v2 digests;
- TOBJ, compiler, linker, runtime and toolchain identities;
- exact commands, exits and raw-output digests;
- FNV-removal scan result;
- negative-fixture inventory and results; and
- explicit nonclaims for non-linux-x64 targets.

An independent consumer reparses bytes and recomputes all values without
reading the producer verdict. Dirty source, missing vectors, changed inputs or a
different inspected image makes the report promotion-ineligible.

Any change to producer, schema, ABI, descriptor, kind 31, source API, CallABI,
call shape, TOBJ, linker, dispatch, D24 projection, factory cross-check,
capability union, target note or toolchain invalidates this report and every
transitive consumer. Historical reports remain archived but are not current
approval.

### 19.1 V1-085 report-registry boundary

The V1-085 release-evidence report registry is distinct from the 4,096-row
Actor/Task program-entry registry specified by this document. It has exactly
fifteen ordered rows and no fourteen-row compatibility or hidden support
registry:

1. `actor-broker-deployment.json`;
2. `actor-cluster-membership.json`;
3. `actor-distributed-runtime-v2.json`;
4. `actor-mailbox-memory.json`;
5. `actor-runtime-integrated.json`;
6. `actor-scheduler-linux-x64.json`;
7. `actor-structured-concurrency.json`;
8. `actor-supervision.json`;
9. `actor-terminal-proof.json`;
10. `actor-transport-security.json`;
11. `benchmark-rust-c-parity.json`;
12. `flagship-native-app.json`;
13. `linux-x64-cet-product-closure.json`;
14. `surface-native-host.json`; and
15. `surface-text-filesystem-app.json`.

Row 9 has role `IMPLEMENTATION_PRODUCER_REQUIRED` and evidence class
`DEVELOPMENT_NONPROMOTABLE`. V1-068T may populate it from real required-handle
`0x15` execution and synthetic `0x1f` boundary fixtures, but neither is
promotion evidence. It becomes green only when V1-078, V1-080 and V1-084H
replay matching real `0x1f` outcomes from the exact implementation, schemas and
producer generation. V1-078 is the first real `0x1f` software-promotion owner
and must directly consume D24, Surface, filesystem, broker, security, static-
Actor and terminal-Actor inputs. V1-086 consumes all fifteen artifact hashes
and readiness states. Reordering, omission, a duplicate row, a hidden registry
or report reuse after a producer/schema/ABI/runtime dependency change rejects
before manifest publication.

## 20. Canonical contract preimage

The canonical contract preimage is the exact UTF-8 bytes inside the following
fenced block, excluding fences, with LF endings and the final LF included.

```text
schema=tetra.actor-task.program-registry.linux-x64.v1
status=DECIDED
decision=P61-ACTOR-TASK-PROGRAM-REGISTRY-V1
authority=user-delegated_autonomous_technical_adjudication_by_GPT-5.6_Sol_Ultra
target|id=1|linux-x64-sysv-lp64|little_endian
final_symbol|__tetra_actor_task_program_registry_v1|RData|align64|immutable|one
namespace|ActorTaskEntryIDV1|shared_Actor_Task|range=0x1000..0x1fff|max=4096
type_namespace|ActorEntryV1|TaskEntryV1|RemoteActorEntryIDV1|SupervisorFactoryIDV1|distinct
header|ActorTaskProgramRegistryHeaderV1|size=128|align=64
header|0|magic|bytes8_TATPRV1_NUL
header|8|abi_version|u32=1
header|12|header_bytes|u32=128
header|16|row_bytes|u32=448
header|20|row_count|u32_0_to4096
header|24|actor_row_count|u32
header|28|task_row_count|u32
header|32|target_id|u32=1
header|36|flags|u32=0
header|40|rows_bytes|u64_checked_row_count_times448
header|48|registry_digest|bytes32
header|80|actor_entry_abi_digest|bytes32_kind31
header|112|reserved_zero|bytes16
header_invariant|actor_count_plus_task_count_equals_row_count
header_invariant|extent_equals128_plus_rows_bytes|max=1835136|no_trailer
row|ActorTaskProgramRegistryRowV1|size=448|align=64
row|0|entry_id|u32_dense_0x1000_plus_ordinal
row|4|row_version|u16=1
row|6|entry_kind|u16_ACTOR1_TASK2
row|8|row_bytes|u32=448
row|12|spawn_operation|u16_Actor1_Task14
row|14|reserved_zero0|u16=0
row|16|binding_mask|u32_Actor0x13_Task0x0f
row|20|entry_symbol_section|u32_CODE1
row|24|flags|u32=0
row|28|reserved_zero1|u32=0
row|32|entry_symbol_digest|bytes32
row|64|entry_logical_abi_digest|bytes32
row|96|state_or_payload_descriptor_digest|bytes32
row|128|message_or_error_descriptor_digest|bytes32
row|160|task_result_descriptor_digest|bytes32_Actor_zero
row|192|task_result_transfer_plan_digest|bytes32_Actor_zero
row|224|actor_sendable_registry_digest|bytes32_Task_zero
row|256|spawn_call_shape_row_digest|bytes32
row|288|actor_entry_abi_digest|bytes32_kind31
row|320|actor_source_api_digest|bytes32
row|352|memory_callabi_v3_digest|bytes32
row|384|program_key_digest|bytes32
row|416|row_digest|bytes32
mask|bit0_primary|bit1_secondary|bit2_TaskResult|bit3_TaskTransfer
mask|bit4_ActorSendable|bits5_to31_zero
Actor_row|required_nonzero=symbol,logical,state,message,sendable
Actor_row|required_nonzero=shape,kind31,source,callabi|Task_fields_zero
Task_row|required_nonzero=symbol,logical,payload,error,result,transfer
Task_row|required_nonzero=shape,kind31,source,callabi|Actor_sendable_zero
kind31|3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6
actor_source_api|0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
memory_callabi_v3|b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
entry_symbol_digest|sha256_domain=tetra.actor-task-entry-symbol.v1_NUL
entry_symbol_preimage|LE16_kind,LE16_operation,LE32_name_bytes
entry_symbol_preimage|name_utf8,logical32,code_callabi32
program_key_digest|sha256_domain=tetra.actor-task-program-key.v1_NUL|preimage=row_bytes4_to383
row_digest|sha256_domain=tetra.actor-task-program-row.v1_NUL|preimage=final_row_bytes0_to415
registry_digest|sha256_domain=tetra.actor-task-program-registry.v1_NUL
registry_digest_preimage|header128_digest_zero,rows_exact
empty_registry_digest|9887dce5f06ba94671500bb9b39c85691169e40c8a3dc5c744dad767e960c7b3
input_row|size448_align64|entry_id_zero|row_digest_zero|other_fields_final
input_symbol|__tetra_actor_task_program_input_v1_k_hexkey64|RDATA|align64|extent448
relocation|RelocRDataDisp32=7|candidate_symbol|addend0|linker_rebinds_final_row
assignment|dedupe_identical_full_preimage|sort_unsigned_key_digest|id=0x1000_plus_ordinal
collision|equal_digest_different_full_preimage=link_error|no_secondary_tiebreaker
ordering|final_rows_ascending_dense_id|source_module_object_reorder_invariant_for_same_key_set
ownership|compiler_candidates|linker_final_ID_rows_digest|integration_owner_target_note_v2|runtime_immutable_reader
DAG|kind31_and_shape_to_program_row_to_registry|P68_plan_parallel_kind32_union|target_note_v2_sole_join
DAG_forbidden|kind32,D24,factory,union,target_note_inside_program_row
factory|typed_namespace_distinct|crosscheck_exact_one_Actor_logical_state_message
D24|static_kind24_no_program_input|P74_projection_reuses_general_ID_row_digest_registry_digest
failure|compile_or_link_before_publication|runtime_before_slot_span_payload|no_fallback
compatibility|TOBJv7_FNV_target_note_v1_old_registry=rebuild_required_no_adapter
limits|rows4096|extent1835136|symbol_bytes65535|runtime_allocations0
evidence|independent_writer_reader|goldens_zero_one_mixed_max|same_commit_clean_image
change_control|successor_decision_two_internal_reviews_negative_vectors_full_digest_replay
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=c271f548d5a339c64c35f31f5afeedcc602a7a5c840f5b7d18f6e1b0fda01fc0
payload_sha256=dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3
-->

Canonical Actor/Task program-registry contract SHA-256:
`dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3`.

## 21. Provenance and source digests

Integration state is `PENDING_SHARED_DIGEST_CASCADE`. The source-file hashes
below are the immutable original adjudication capture, not current dependency
digests and not compatibility evidence. They remain historical provenance until
the coordinator completes the same-generation Actor/Kernel/Memory canonical
digest cascade and appends a separately labelled current capture. A consumer
must reject either set if its generation does not match the generated authority
registry and task-I/O transaction.

The inspected repository baseline was:

```text
HEAD=72d0c0f6646b8c0e08b45cac2852f735ffd28a09
branch=main
worktree=dirty
graphify_commit=72d0c0f6
```

The dirty tree included user-owned changes and six deleted `dumps/*` files.
This contract did not restore or overwrite them.

Exact source digests at adjudication capture are:

- `actor_runtime_v1.md`:
  `dfbd54404951ab6558a31252c532becaf02a7eed0ba0e338c08ab032c63a5ac4`.
- `actor_task_entry_abi_v1.md`:
  `8c4728e37192e9daad8c0b75ae81fe48a5d5e5045d9dd0de9ddd59594b2c6e3c`.
- `actor_language_api_v1.md`:
  `0f921d731e20a684523230ac1cb1919229cbe9eca847bdfad092753b0588c8a6`.
- `actor_structured_scope_v1.md`:
  `08f191251f63a5b45a55ae9b4b145698bac2c86e806de9b02616ae404a4b1255`.
- `actor_distribution_v1.md`:
  `13619b2068ced47a02e5f5039ad2ce33c0edc451d43cd86c6d8935c3b50ef6d7`.
- `actor_runtime_integrated_v1.md`:
  `384e660abaf5689ac6a5400a5c9f8f3055da72fdc6d44f40c73cbbb2bb38e251`.
- `supervisor_factory_registry_v1.md`:
  `177c83bd276ce81b56dd426cd577787097ef56ec916a920775722da1cb0d984a`.
- `object_contract_digest_table_v1.md`:
  `d2def68190a17e881c9fe7b021795df99dc3ce13f38c94e48cfa337d519bce80`.
- `execution_kernel_v1.md`:
  `6460f65c73309eb78c115164e20529e616d8a102b5b8f6bbd288f221d3726522`.
- `compiler/internal/format/tobj/object.go`:
  `b159050fc5955ef638a0e7aeae7bef71f621468d802503fa0dcf41fc5b432317`.
- `compiler/internal/linker/linkcore/linkcore.go`:
  `7a7079a477f2c6452b7ba8f3dd88e33eeae4bd3225bb6ad1d7c420d42b370693`.
- `compiler/internal/runtimeabi/runtimeabi.go`:
  `8a5f98ad19d73c58195a08fbfe9492da98a4c88cb8eb0451e67724c271b3eb61`.
- `compiler/internal/buildruntime/actors/actor_dispatch.go`:
  `0397d1d1a8166a5d105f73fa3d1ea03f8c59cef43fb3cd8fbd9283618cd5bdd1`.

Other authorized packets edited Actor and Kernel product files after the first
capture. Final integration re-reads affected blocks and refreshes provenance.
A changed digest invalidates stale evidence; it does not reopen this decision.

## 22. Change control and residual nonclaims

Any change to target, symbol, field order, size, alignment, enum, mask, digest
domain, ID assignment, ordering, collision policy, ownership, resource limit,
failure behavior, candidate/relocation rule, DAG direction or evidence producer
requires a successor decision, two independent internal reviewers, complete
golden and negative vectors, clean rebuild and full downstream digest replay.

Historical templates, reports and old contract digests are not approvals.
There is no in-place v1 extension bit or compatibility alias.

This contract does not claim:

- implementation at baseline HEAD;
- durable IDs across different program key sets;
- support on targets other than linux-x64;
- mathematical SHA-256 collision impossibility; or
- absorption of D24 transport, serializer, trust or runtime lifecycle policy.

These nonclaims do not delegate a technical choice to the user.
