# Remote Entry Executable Closure v1

Status: `DECIDED`

Decision ID: `P74-REMOTE-ENTRY-EXECUTABLE-CLOSURE-V1`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This is the normative compiler, cache, LTO, linker, remote-registry and
receiver contract for D24 `executable_digest`. It specifies implementation
work; it is not evidence that the current compiler implements the contract and
is not a human approval.

## 1. Outcome and authority separation

The 32 raw D24 bytes are the SHA-256 root of one address-independent canonical
post-typecheck semantic closure. Production occurs after resolution, type
checking, generic monomorphization, ownership/release/effect analysis, closed
target-set construction, generated semantic adapters and runtime-contract
selection, but before optimization, LTO, machine code, layout or P68 hashing.

Three authorities remain separate:

- P61 identifies the logical Actor/Task program registry;
- P68 authenticates exact local dispatch and relocated executable bytes; and
- P74 identifies the reachable language/runtime semantics of one remote entry.

No digest substitutes another. P74 does not claim backend correctness;
translation validation must connect its frozen semantic graph to P68 bytes.

## 2. Canonical primitives

All unsigned integers are big-endian. `i32` and `i64` are two's-complement
big-endian. `bool` is one byte, exactly 0 or 1. `digest` is 32 raw nonzero
bytes. `bytes` is `BE32(length) || exact bytes`. Every count and length is
checked in u64 before allocation or slicing; an unrecognized enum, reserved
value, trailing byte or count/extent mismatch rejects.

An identifier is 1..65,535 exact 7-bit ASCII bytes matching
`[A-Za-z_][A-Za-z0-9_]*`. These exact reserved words reject in every symbol-key
identifier position:

```text
actor as async await break capsule case catch closure const continue defer drop
else enum expect extension false fn for free fun func if impl import in let
match module none print property protocol pub return state struct test throw
throws trait true try unsafe uses val var view while
```

There is no Unicode normalization, locale transform, case folding,
punctuation escape, dotted/bracketed generated name or source-path component.
Source spelling is decoded once into `SymbolKeyV1`; no textual qualified symbol
is a P74 identity.

`SymbolKeyV1` is the only symbol identity and has these exact bytes:

```text
module_component_count:u16                 # 1..256
for each source-order module component:
  component_byte_count:u16                 # 1..65535
  component_ascii_bytes
symbol_kind:u8
base_identifier_byte_count:u16             # 1..65535
base_identifier_ascii_bytes
suffix_count:u8                            # 0..2
suffixes in the only legal order below
```

`symbol_kind` is `FUNCTION=1`, `TYPE=2`, `GLOBAL=3`, `CONSTANT=4`,
`RUNTIME_OPERATION=5` or `GENERATED_HELPER=6`. Suffix rows are:

| Tag | Exact row after `tag:u8` |
| ---: | --- |
| 1 method | `owner_TypeKeyV1_digest:raw32; method_identifier:u16+ASCII` |
| 2 monomorphization | `argument_count:u16; normalized_TypeKeyV1_digest:raw32[argument_count]` |
| 3 generated helper | `stable_role:u16; parent_full_key_digest:raw32; ordinal:u32` |

A method row is first and occurs at most once. A monomorphization row is last,
occurs at most once and has 1..255 arguments in declared generic-parameter
order. A generated-helper row is the sole suffix and requires symbol kind 6;
symbol kind 6 requires it. Other kinds forbid tag 3. Every digest is nonzero.
The retained parent full key accompanies every tag-3 node and must reproduce
`parent_full_key_digest`; unequal retained bytes at an equal digest are fatal.
Total `SymbolKeyV1` bytes are at most 262,144. Empty components, a reserved
word, wrong suffix order/count, textual `::`, `.`, `[`, `]`, `$`, `#`, `<` or
`>` in any identity, and a backend-created display name reject.

`TypeKeyV1` is semantic, never physical. Transparent aliases expand before
keying. Nominal types retain their `SymbolKeyV1`; their fields/variants are in
the type semantic node and are not recursively inlined into the key. Type-key
kinds are:

| Kind | Encoding after `kind:u8` |
| ---: | --- |
| 1 scalar | `u8`: `I32=1`, `U32=2`, `I64=3`, `BOOL=4`, `UNIT=5`, `UTF8=6` |
| 2 nominal | `SymbolKeyV1:bytes`; `BE16(arg_count)`; one type ref per arg |
| 3 generic parameter | owner `SymbolKeyV1:bytes`; `BE16(parameter_index)` |
| 4 slice | one type ref |
| 5 array | `BE32(length)`; one type ref |
| 6 optional | one type ref |
| 7 callable | exact `CallableTypeKeyV1` below |

`CallableTypeKeyV1` is `BE16(param_count)`, then for every parameter
`type_ref:u32 || ownership:u8`, followed by `result_type_ref:u32`, result
ownership, `has_throws:u8`, optional `throws_type_ref:u32`, and `effect_bits:u32`.
Ownership and effects use section 4 enums. Counts and refs must exist.

Each closure has one retained type table. The producer first freezes all
reachable expanded type expressions, deduplicates only byte-equal complete
constructor preimages, sorts those full preimages lexicographically and assigns
`type_ref:u32` as the zero-based sort rank. A structural constructor preimage
recursively contains child constructor preimages; a nominal/generic reference
is atomic, so this phase cannot recurse through a nominal declaration. It then
serializes each row as `type_ref:u32 || kind:u8 || flags:u8=0 ||
reserved:u16=0 || exact kind body`, where child types are refs. The semantic
descriptor for nominal records/enums preserves declaration-order fields/tags
and uses refs. Recursive rows therefore form an explicit type graph; no
recursive inline expansion is permitted. Type SCCs use the same full-key,
internal-edge and external-full-preimage algorithm as section 12 with domain
`tetra.actor.remote-type-scc.v1\0`. A row's `TypeKeyV1` digest is the SHA-256 of
domain `tetra.actor.remote-type-key.v1\0`, its exact row full preimage and its
type-SCC digest. Same digest/different retained preimage is fatal.

The type-SCC preimage is exact, not an analogy left to the implementer:

```text
UTF8("tetra.actor.remote-type-scc.v1\0") || BE32(1) || BE32(target_id=1)
|| scc_identity_minimum_full_type_preimage:bytes || BE32 member_count
for each member sorted by full type preimage:
  BE32 member_ordinal || full_type_preimage:bytes
BE64 internal_edge_count
for each sorted internal edge:
  BE32 source_member || BE32 field_ordinal || BE32 target_member
BE64 external_edge_count
for each sorted external edge:
  BE32 source_member || BE32 field_ordinal || target_full_preimage:bytes
  || target_scc_identity:bytes || target_scc_digest32
```

Type edges sort by source member, field ordinal and complete target preimage.
Scalar rows have both edge counts zero. `type_scc_digest` hashes the complete
preimage above.

Type nesting is at most 64 before a nominal recursion edge; one closure has at
most 65,535 type rows; one type row is at most 262,144 bytes and the complete
type table at most 67,108,864 decoded bytes within the global decoded cap.
Float, NaN, vector, `u64`, atomics and any unlisted type kind are
remote-ineligible for v1.

`ContractStringV1` is `BE32(byte_count) || exact UTF-8 bytes`. Empty is legal.
No normalization, case folding or spelling rewrite occurs. Invalid UTF-8 and
more than 262,144 bytes reject before hashing.

`SummaryPathV1` is one `ContractStringV1`. Empty denotes the root. A nonempty
path must not start or end with `.`, contain `..`, or contain ASCII space.
This is exactly `validateSummaryPath`; P74 does not invent field/index syntax.
Map keys such as `0:0` and `1:0` are valid exact strings. The encoder sorts map
rows by the complete encoded key bytes. Duplicate encoded keys reject.

## 3. Closed semantic HIR

The complete v1 opcode, immediate, effect, ownership and successor-label table
is the exact UTF-8 file
`docs/contracts/actors/remote-semantic-ir-opcodes.v1.json`, SHA-256
`9a7dafd7d89316bf71e1bbc6f371b819753172e76b7821aa8ebfa47d04d0bf23`.
It contains exactly codes 1..64 with no gap; code 4 is an explicit rejecting
nonclaim and no float immediate/type/constant exists. The file also freezes
every immediate byte grammar, operator ID, pattern grammar, successor label,
evaluation order, ownership set and effect floor.
Adding, removing, renumbering or changing any row is a schema successor.

The exact fail-closed program for each immediate, compound, pattern, child,
operand, result, ownership, effect and remote-disposition token is
`docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json`, SHA-256
`0f1189c7a58bccc4dba19cfa34a9f3fbc3effee3b9317a2df44b0513ab35f386`.
Its closed JSON Schema is
`docs/contracts/actors/remote-semantic-ir-validator-programs.v1.schema.json`,
SHA-256
`ccdcec5c14bd0c3b3b0d1e35cd852cac13361f09eaccb628351950b59cd9fb14`.
The schema recursively closes program categories, instruction and expression
shapes, frontend rows and templates. VM, EnvironmentV1, selector and binary
metadata are exact `const` values. Unknown fields are not extension points.

The formal contract is a bounded, non-Turing-complete typed tree VM with:

- 21 instructions, 5 expression forms and 15 typed apply functions;
- 145 dense rule programs and 32 immutable EnvironmentV1 query views;
- no jumps, recursion, callbacks, dynamic dispatch or map iteration;
- at most 32 expression levels, 64 instructions per program, 65,535 vector
  iterations per instruction and 1,048,576 steps per HIR node; and
- exact static types, invariant vectors, checked integer arithmetic and no
  implicit numeric or digest conversion.

The evaluation order is canonical immediate parse, immediate validation,
postorder child validation, operand, result, ownership and effect validation,
remote-outcome join, then byte-identical re-encoding. Failure at any step is
`INVALID`; no later stage observes a partly accepted node. Exact joins discard
`TYPE.NEVER`, accept an empty join as `TYPE.NEVER`, and otherwise require every
remaining type and ownership byte sequence to be equal.

EnvironmentV1 is sealed and digest-bound before the first program. Producer
and validator derive every row independently from the same retained tables.
Missing, duplicate or noncanonical rows reject. `BOUND_CALLABLE_BY_NODE` uses
the retained full node key and opcode-specific canonical immediate to select a
function, closed target set or runtime contract. It never accepts a
producer-supplied result or ownership claim. A closed indirect set is accepted
only when every member has equal result, ownership and effect semantics.

The canonical decoder exposes typed paths, not ambiguous field aliases. It
zero-extends encoded `u8`/`u16` counts to `u32`, maps Boolean `value` to
`IMM.bool_value`, UTF-8 `value` to `IMM.utf8_bytes`, and Integer `value_bytes`
to `IMM.value_bytes`. All seven integer constraints consume the same retained
bytes. Allocation size and alignment remain runtime values: the validator
requires a bound resource contract that checks nonzero power-of-two alignment
before allocation and guarantees no effect on invalid alignment. It does not
pretend a dynamic child is a compile-time constant.

One HIR operation is encoded exactly once as:

```text
opcode:u16
result_type_digest:raw32
effect_bits:u32
ownership_mode:u8
immediate_kind:u8
immediate_bytes:bytes
child_count:u32
children[child_count]
```

`child_count` appears once. `immediate_kind` is the exact closed layout selected
by that opcode; `immediate_bytes` must parse to all and only that layout. It is
never an opaque byte string. The opcode row fixes ownership modes and child
evaluation order. Actual effect bits equal the bitwise union of the opcode
floor, every child and every bound function/runtime contract; extra bits reject
as well as missing bits. Control successor metadata is
`BE16(label) || BE32(ordinal)` using the closed label
table. Binary operands are left then right; calls are callee then arguments in
source semantic order; match/catch arms retain source semantic order; aggregate
fields use declared order. Backend blocks, SSA IDs, register names, branch
offsets, source positions and optimizer order never appear.

Local binders are deterministic de-Bruijn indices assigned by lexical
declaration order after desugaring. The frontend boundary contains exactly the
19 current `Stmt` types and 18 current `Expr` types. The formal contract binds
all 37 struct field layouts with shape digest
`7827efe1bd199840111bfc6e7ae45eef2489aebf8a4d35e95dd05646bd3f4775`
and source digest
`e60dc33703882579bd01db22144b9e1bf5ef84bec56fda857f33080c6c6464ea`.
Any new, removed or changed concrete type or field requires a schema successor.

The 37 projection rows dispatch to exactly 68 frontend programs. Each program
has one exclusive selector case and one `F74P` binary template. Raw AST shape
selects optional values, `LetStmt` flags, range-vs-iterable form and
short-circuit tokens. Four occurrence-keyed side tables independently select
binding, lvalue, call and aggregate classes. Their rows are sorted, framed and
bound by one selector-environment digest; absent, duplicate or ambiguous rows
are invalid. Source spelling, path, span and map order cannot select a case.

`F74P` stores `program_sha256:raw32` immediately after `program_id`. Its
preimage is the UTF-8 domain
`tetra.actor.remote-frontend-program.v1\0` followed by the complete program
object serialized as JSON with lexicographically sorted keys, comma/colon
separators, no whitespace, UTF-8 strings and integer-only numeric values. The
decoder compares both every projected field and this digest. Consequently,
changes to `evaluation`, `cleanup.algorithm`, `invariants`, `token`, selector,
child roles, immediate bindings, cleanup mode or capability codec reject even
when the remaining decoded template fields are unchanged.

`let` and `val` deliberately normalize to immutable
`MUTABLE0_CONST0`; lexical spelling is not semantic. `var` selects
`MUTABLE1_CONST0`; `const` selects `MUTABLE0_CONST1`; both flags true is
invalid. Simple and compound assignment cover local, global, field and index
lvalues. A compound form must match the parser-produced binary expression,
capture the base/index once, and reuse the same capture IDs for read and write.
Short-circuit `and`/`or` use explicit conditional templates.

Implicit cleanup is not accepted from a compiler-provided list. The validator
derives opcode 63 actions from the canonical owner-leaf and control-stack
projection in descending scope depth, initialization ordinal and leaf path.
Only initialized owned leaves participate; moved, released and uninitialized
leaves do not. Return, throw, try propagation, break, continue and island exit
bind exact cleanup targets and release each eligible leaf once.

The canonical structural replay is
`scripts/release/v1_0/validate-remote-semantic-contracts.py`. It independently
applies the exact closed Draft 2020-12 schema through the source-digest-pinned
offline engine, consumes all fourteen opcode fields, checks static types, query
keys, AST fields, selector closure, full template equality and artifact framing,
and executes 72 typed single-fault mutations. The corpus includes every wrong
JSON type for all fourteen opcode fields, exact u32 effect-bit and nine-category
registry closure. It captures the exact causal path
set twice through no-follow descriptors and reports only
`STRUCTURAL_BASELINE_NONPROMOTABLE`. This is architecture-byte evidence, not a
claim that production semantic interpreters already exist. Implementation must
build both the Go product interpreter and the separately coded Python release
interpreter, execute every required positive and negative vector, and compare
full outcomes before any P74 implementation evidence can pass.

The structural CLI uses exit 1 plus one typed `P74Reject` line for contract
rejection and exit 2 plus one `INTERNAL_HARNESS:<type>` line for an unexpected
fault. Neither path emits a traceback or partial JSON result.

## 4. FunctionContractV2Binary

The input is the exact result of `ProjectFunctionContractV1` from one frozen,
post-typecheck `FuncSig`. Despite the Go type name, its required schema is
`tetra.semantic.function-contract.v2`. The projector output is validated before
encoding. Its derived `Digest` is excluded from the semantic bytes and is
recomputed from the same snapshot as compatibility evidence.

This section is total and injective over every validated canonical projector
output within the limits below. It does not parse current type, symbol, name,
map-key or path strings as `SymbolKeyV1` or `TypeKeyV1`. It retains their exact
UTF-8 bytes and binds semantic references separately. Invalid UTF-8 is
deterministically remote-ineligible before any P74 hash is emitted.

### 4.1 Binary algebra and enums

`S` is `ContractStringV1`; `B` is one byte 0 or 1; `I32` is signed big-endian.
`V(T)` is `BE32(count)` followed by T rows. `O(T)` is `B(present)` followed by
T iff present. `M(K,T)` is `BE32(count)` and rows `K || T`, sorted by the full
encoded K bytes. Duplicate K bytes reject. A zero count is the sole encoding of
both nil and empty projector slices/maps because the projector normalizes that
distinction away.

Ownership is `OWNED=0`, `BORROW=1`, `INOUT=2`, `CONSUME=3`; the source empty
marker projects to OWNED. Escape is `EMPTY=0`, `LOCAL_SNAPSHOT=1`, `HEAP=2`,
`GLOBAL=3`, `THREAD=4`. Release-lifecycle unsupported is `EMPTY=0`,
`CONTROL_FLOW=1`, `AGGREGATE_TRANSFER=2`, `CLEANUP_FRAME=3`.

Effects are one `U32BE` mask: `actors=bit0`, `alloc=bit1`, `budget=bit2`,
`capability=bit3`, `capsule.io=bit4`, `capsule.mem=bit5`, `control=bit6`,
`io=bit7`, `islands=bit8`, `link=bit9`, `mem=bit10`, `mmio=bit11`,
`privacy=bit12`, `runtime=bit13`, `surface=bit14`. Bits 15..31 reject.
The mask equals the exact validated, duplicate-free projected effect set.

`ReleaseRef` is either `CONCRETE=1 || digest:raw32` or
`TYPE_PARAMETER=2 || type_parameter_index:i32`. A concrete source value must
be exactly `release:sha256:` plus 64 lowercase hexadecimal digits. The prefix
is constant and raw32 is therefore injective. A type-parameter index is
nonnegative and below `GenericArity`; all other pointer/field combinations
reject.

`Provenance` is `parameter_index:i32 || SummaryPathV1`. Ordinary result,
owner and throws summaries require `0 <= parameter_index < ParamCount`.
An inout source additionally permits exactly `-1` for none and `-2` for
unknown; either sentinel requires an empty path. A region-summary value is
`parameter_index:i32` and must be nonnegative and in range. An inout destination
is `parameter_index:i32`, must be in range and must name an INOUT parameter.

### 4.2 Nested records

The exact field order is normative; parentheses name record types only:

```text
CallableType = V(S ParamTypes) || V(Ownership ParamOwnership)
             || S ReturnType || Ownership ReturnOwnership
             || S ThrowsType || EffectMask
Capture = S Name || S Type || B Mutable
Field = CallableType || S Symbol || S ParamName
      || V(Capture Captures) || V(Capture EscapeCaptures)
      || B TouchesMutableGlobals || B ReturnSnapshotAlias
      || B DirectSnapshotAlias || Escape || B HandleValue
CallableValue = CallableType || S Symbol || S ParamName
              || V(Capture Captures) || V(Capture EscapeCaptures)
              || B TouchesMutableGlobals || Escape || B HandleValue
              || M(S,Field) Fields || M(S,Field) EnumPayloadFunctions
              || M(S,Field) EnumPayloadFields
Param = S Name || S Type || Ownership || O(CallableType)
      || O(ReleaseRef)
ResourceSummary = M(S SummaryPath,V(Provenance))
Result = S Type || Ownership || O(CallableValue)
       || B RegionUnknown || M(S SummaryPath,I32) RegionSummary
       || B ResourceUnknown || ResourceSummary ResourceSummaryValue
       || ResourceSummary OwnerSummary
       || O(ReleaseRef)
Throws = S Type || ResourceSummary || O(ReleaseRef)
Policy = B NoAlloc || B NoBlock || B Realtime || B HasBudget || I32 Budget
```

Projected vector order is retained for parameters and captures. Effects use
the closed mask. Every summary's provenance vector is sorted by its complete
encoded bytes and is duplicate-free. The three field maps accept exact current
keys, including `0:0` and `1:0`; a key must be nonempty and satisfy the current
validator, but it is not reinterpreted as an identifier.

All nested strings are present, including empty names, symbols, parameter
names, throws types and paths. Pointer absence is distinct from presence with
empty nested strings. `ParamOwnership` in `CallableType` is either empty or has
exactly the parameter count. An empty return ownership projects to OWNED.

### 4.3 Top-level record and semantic bindings

The exact `FunctionContractV2Binary` bytes are:

```text
S Schema || S Name || B Generic || I32 GenericArity || B Public
V(Param Params) || Result || O(Throws) || B Async || EffectMask
Policy || B TouchesMutableGlobals || ReleaseLifecycleUnsupportedEnum
M(I32 destination,ResourceSummary) InoutSliceOwnerSummary
```

`Schema` must equal `tetra.semantic.function-contract.v2`. Generic arity is
zero iff non-generic and is 1..65,535 iff generic. `HasBudget=0`
requires Budget zero. Release-lifecycle text is exactly empty or one of the
three current source constants, and encodes through the enum in validation.
Every current projected field except the derived Digest appears exactly once.

Artifact tag 4, `FUNCTION_CONTRACT_TYPE_BINDINGS`, contains one row for every type
or symbol-bearing string occurrence in section 3. A row is:

```text
function_contract_ordinal:u32 || occurrence_path:S || source_text:S
binding_kind:u8 || target_bytes:bytes
```

Binding kinds are `ABSENT=0`, `TYPE_REF=1`, `SYMBOL_KEY=2` and
`OWNER_NODE_KEY=3`. ABSENT requires empty source and target. TYPE_REF maps the
exact source occurrence to the resolved same-snapshot `type_ref:u32`; it never
parses the text. SYMBOL_KEY and OWNER_NODE_KEY retain exact canonical key bytes.
The top-level Name has exactly one OWNER_NODE_KEY row equal to the owning
function node key. Every callable Symbol has either ABSENT or SYMBOL_KEY.
Every Type, ParamTypes, ReturnType, ThrowsType and capture Type occurrence has
exactly one ABSENT or TYPE_REF row. Occurrence paths are generated from the
closed field order and numeric vector/map ordinals, then sorted bytewise.

This binding is the total current-type-to-`TypeKeyV1` projection: resolved
semantic type objects, not type spelling, produce refs. A nonempty type without
one same-snapshot resolved object rejects as remote-ineligible. Missing,
duplicate, out-of-range or text-mismatched bindings reject.

The function-contract digest is:

```text
SHA256(UTF8("tetra.actor.remote-function-contract.v2\0")
       || FunctionContractV2Binary
       || exact sorted binding rows for this contract)
```

Limits are 65,535 parameters/captures/map rows per collection, 262,144 bytes
per string or binding row, 8,388,608 per FunctionContractV2Binary and
67,108,864 decoded bytes for all contracts and bindings. Overflow or cap breach
rejects before allocation. Tests must cover
empty strings/root paths, signed `-1`/`-2`, concrete release IDs, `0:0`/`1:0`,
all escape values, pointer presence, re-encode equality and unequal-input
injectivity.

## 5. Semantic-profile components

The following eight exact LF-terminated blocks are the only profile
components. Hash bytes inside each fence, including the final LF.

### 5.1 HIR schema component

```text
schema=tetra.actor.remote-hir-schema-component.v1
opcode_sha256=9a7dafd7d89316bf71e1bbc6f371b819753172e76b7821aa8ebfa47d04d0bf23
operation_record=machine_contract_record_encoding
evaluation_order=opcode_row_exact
local_identity=de_Bruijn_after_frozen_desugaring
unknown_or_noncanonical=reject
```

### 5.2 Function-contract component

```text
schema=tetra.actor.remote-function-contract-component.v1
source_schema=tetra.semantic.function-contract.v2
source_sha256=0b190fa6754061ab72820a04d16ece04c25bc62cba3a25ae0bfb8a7d78f835ab
projection=FunctionContractV2Binary_and_exact_bindings
legacy_digest=evidence_only_excluded_from_root
ownership=OWNED0_BORROW1_INOUT2_CONSUME3
escape=EMPTY0_LOCAL_SNAPSHOT1_HEAP2_GLOBAL3_THREAD4
release=CONCRETE1_raw32_or_TYPE_PARAMETER2_i32
maps=full_encoded_key_sort_duplicate_reject
types=resolved_same_snapshot_bindings
```

### 5.3 Type and constant component

```text
schema=tetra.actor.remote-type-constant-component.v1
scalar_source_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e
type_kinds=SCALAR1_NOMINAL2_GENERIC_PARAMETER3_SLICE4_ARRAY5_OPTIONAL6_CALLABLE7
type_graph=transparent_alias_expand_nominal_retain_recursive_refs_and_type_SCC
constant_kinds=INTEGER1_BOOLEAN2_UTF8_3_UNIT4_TYPE5_AGGREGATE6
integer=TypeKey_digest_width_u16_exact_fixed_width_twos_complement_BE_bytes
aggregate=type_digest_count_u32_child_digests_declared_order
float_NaN_vector_u64_atomic=remote_ineligible
```

### 5.4 Ownership and release component

```text
schema=tetra.actor.remote-ownership-release-component.v1
memory_source_sha256=adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634
release_source_sha256=82075e96fc96a26f1dab88f3dd479f4eaf03f1d2a0784c4bcdf071b7ef65d2e0
ownership=OWNED0_BORROW1_INOUT2_CONSUME3
release_reference=CONCRETE1_or_TYPE_PARAMETER2
release_actions=BORROW1_COPY2_MOVE3_DROP4_FREE5
implicit_cleanup=opcode63_reverse_initialized_leaf_order_exactly_once
domain_transfer=typed_contract_edge_required_no_raw_pointer_authority
```

### 5.5 Effects, throws and async component

```text
schema=tetra.actor.remote-effects-throws-async-component.v1
effect_table_sha256=9a7dafd7d89316bf71e1bbc6f371b819753172e76b7821aa8ebfa47d04d0bf23
effects=exact_union_no_missing_or_extra_bits
effect_bits_0_7=actors_alloc_budget_capability_capsule_io_capsule_mem_control_io
effect_bits_8_14=islands_link_mem_mmio_privacy_runtime_surface
throws=THROW36_TRY37_CATCH38_ordered_handler_metadata_edge15
async=AWAIT40_SUSPEND41_edge16_resume_cancel_frame_layout
defer=DEFER39_cleanup_opcode63_reverse_initialized_leaf_order
open_world_async_or_exception_target=remote_ineligible
```

### 5.6 Actor-language component

```text
schema=tetra.actor.remote-actor-language-component.v1
actor_source_sha256=fef7f0078340c658d53312ce1fbc96fe48bfb09e9e1fc390f6ca85d04cf41301
entry=named_zero_capture_ActorEntry_RemoteSpawnSafeV1_only
actor_ops_48_50=SPAWN_LOCAL_SPAWN_REMOTE_SEND
actor_ops_51_53=TASK_SPAWN_TASK_AWAIT_SUPERVISION
identity=P61_logical_row_distinct_from_P68_bytes_and_P74_semantics
delivery=runtime_edges_and_D24_config_capability_digests
surface_host_and_process_local_handles=remote_ineligible
```

### 5.7 Memory-language component

```text
schema=tetra.actor.remote-memory-language-component.v1
memory_source_sha256=adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634
memory_callabi_v3_sha256=b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e
memory_ops=ALLOCATE42_RELEASE43_BORROW44_COPY45_MOVE46_ISLAND47
owner=domain_authority_pair_plus_release_descriptor_no_ambient_default
failure=recoverable_precommit_or_exact_runtime_fatal_contract
raw_pointer_island_external_handle=remote_ineligible
```

### 5.8 Runtime-contract component

```text
schema=tetra.actor.remote-runtime-contract-component.v1
contract_schema=tetra.actor.remote-runtime-semantic-contract.v1
determinism=PURE1_DETERMINISTIC_STATE2_CONFIG_BOUND3_EXTERNAL_INPUT4
configuration=NONE0_D24_RUNTIME_CONFIG1
operation_id=SymbolKeyV1_bytes
function_contract=FunctionContractV2Binary
fields=CallABI_state_memory_order_failure_resource_capability_privacy
reachable_registry=closed_sorted_full_rows_digest_only_row_forbidden
uncontracted_intrinsic_syscall_FFI_or_helper=remote_ineligible
```

The product validator reproduces all eight component hashes and then:

```text
semantic_profile_digest = SHA256(
  UTF8("tetra.actor.remote-executable-semantic-profile.v1\0")
  || BE32(1) || BE32(target_id=1) || BE32(flags=0)
  || hir_component_digest
  || function_component_digest
  || type_constant_component_digest
  || ownership_release_component_digest
  || effects_throws_async_component_digest
  || actor_language_component_digest
  || memory_language_component_digest
  || runtime_contract_component_digest
)
```

The exact component and profile digest values are listed in section 17 after
independent reproduction. A zero, missing, duplicate or reordered component
rejects. Tool binary/version and optimization flags are evidence/cache
namespace inputs, not semantic-profile inputs.

## 6. Node keys and generated roles

The full retained node key is:

```text
node_kind:u16
semantic_identity:bytes
```

Node kinds are function 1, closure 2, generated helper 3, immutable constant
4, mutable global 5, type/layout 6, ownership/release 7, serializer 8, runtime
contract 9 and closed target set 10. Identity bytes are respectively:

| Kind | Exact semantic identity |
| ---: | --- |
| 1, 5, 9 | `SymbolKeyV1:bytes` |
| 2 | parent full node key, HIR preorder site `u32`, closure ordinal `u16` |
| 3 | generated-helper `SymbolKeyV1:bytes` including tag-3 suffix |
| 4 | constant semantic bytes from section 7 |
| 6 | retained `TypeKeyV1` full preimage |
| 7 | owner full node key, HIR site `u32`, release-action ordinal `u16` |
| 8 | direction `u8`, retained TypeKey full preimage, schema digest `raw32` |
| 10 | callable TypeKey full preimage and all sorted member full node keys |

Every variable-width item is `BE32 length || bytes`. Full key bytes are at most
262,144 and synthetic ancestry depth at most 64.

Generated helper roles are `CLOSURE_ADAPTER=1`, `ASYNC_RESUME=2`,
`DEFER_CLEANUP=3`, `DROP_GLUE=4`, `SERIALIZER=5`, `DESERIALIZER=6`,
`ACTOR_ENTRY=7`, `TASK_ENTRY=8`, `SUPERVISION=9`, `TARGET_SET_ADAPTER=10`,
`GENERIC_BRIDGE=11`, `ERROR_ADAPTER=12`. The frontend enumerates trigger tuples
`(parent_full_key, role, triggering_HIR_preorder_child_ordinal_vector,
generic_TypeKey_full_preimage_vector, subrole)` and sorts the complete encoded
tuple. The vector is `BE16 depth` then `BE32` child ordinals; type arguments
remain in declared generic-parameter order. Ordinal is the tuple's zero-based
rank within `(parent,role)`; duplicate tuples reject. Backend creation order,
source offsets and anonymous generated strings are forbidden.

Keys are unique. Equal key digest with unequal full key or equal full key with
unequal payload is fatal producer corruption; there is no insertion-order
tie-breaker.

## 7. Node payloads and constants

For every node:

```text
node_payload_digest = SHA256(
  UTF8("tetra.actor.remote-executable-node-payload.v1\0")
  || semantic_profile_digest
  || full_node_key
  || normalized_function_contract_bytes:bytes
  || typed_semantic_hir_bytes:bytes
  || descriptor_or_constant_bytes:bytes
)
```

Empty fields are legal only for inapplicable node kinds. Descriptor bytes are:

1. function: empty; FunctionContractV2Binary and HIR are nonempty;
2. closure: `BE16(captures)`, declared-order rows
   `(BE32 binder,u8 ownership,bool mutable,u8 mode,u8 reserved0,BE16 field,
   BE16 reserved0,type_digest32)`, then environment-semantics digest;
3. helper: `BE16 role, BE16 flags0, BE32 ordinal, parent_key:bytes,
   output_contract_digest32`;
4. constant: constant encoding below;
5. global: `SymbolKeyV1:bytes,TypeKeyV1_digest32,u8 memory_order,u8 config_binding,
   BE16 flags0,initializer_digest32`;
6. type/layout: the exact descriptor below;
7. ownership/release: release-descriptor digest then ownership-plan digest;
8. serializer: `u8 direction,u8 unrecognized_field_policy,BE16 flags0,
   schema_digest32,type_digest32,contract_digest32,BE64 max_bytes`;
9. runtime contract: one exact `RuntimeSemanticContractV1`; and
10. target set: one exact `ClosedTargetSetV1` descriptor.

Capture mode is `IMMUTABLE_VALUE=1` or `MUTABLE_CELL=2`. Immutable captures
require mode 1; mutable captures require mode 2. The environment digest is:

```text
SHA256("tetra.actor.remote-environment-semantics.v1\0"
       || owner_full_node_key || exact declared-order capture rows)
```

It commits semantic capture shape only; offsets, padding and allocation layout
are P68 evidence. A helper output digest is the nonzero section-4 function
contract digest for that helper. Missing or unequal retained preimage rejects.

Global `config_binding` is `NONE=0` or `D24_RUNTIME_CONFIG=1`. With NONE, the
initializer digest is SHA-256 of domain
`tetra.actor.remote-global-initializer.v1\0` and exact typed initializer HIR.
With D24 binding, it is the exact nonzero D24 runtime-config semantic digest.
Any other enum, ambient configuration or zero digest rejects.

An ownership-plan digest is SHA-256 of domain
`tetra.actor.remote-ownership-plan.v1\0`, owner full key, ordered ownership HIR
sites, release refs, actions, drop flags and transfer edges. A release digest
is the raw32 suffix returned by `ReleaseDescriptorDigestV1` over its canonical
ID-excluded JSON payload. Its authority is
`compiler/internal/releasecontract/descriptor.go`; full canonical descriptor
bytes are retained. Equal digest with unequal retained bytes rejects.

Type semantic descriptor bytes are `BE16 kind` (`RECORD=1`, `ENUM=2`),
`BE16 parameter_count`, `BE32 flags=0`, parameter TypeKey digests in declared
generic order, then `BE32 declared_field_count` and rows `(BE32 ordinal,
name:u16+ASCII,TypeKey_digest32,u8 ownership,bool mutable,BE16 flags0)`, then
`BE32 variant_count` and rows `(BE32 ordinal,name:u16+ASCII,BE32 declared_tag,
BE16 payload_count,BE16 flags0,payload TypeKey digests)`. Field and variant
order is declaration order. Size, alignment, padding, calling class, field
offset and backend layout bytes are forbidden; P68 and `SemanticOriginV1`
authenticate physical implementation separately.

Constant kinds are integer 1, boolean 2, UTF-8 3, unit 4, type 5 and aggregate
6. Every constant starts `u8 kind,u8 flags0,BE16 bit_width,
TypeKey_digest32,canonical_value:bytes`. Integer is the exact fixed-width
two's-complement big-endian bits for I32/U32/I64 and its bit width is 32 or 64;
boolean is one byte; UTF-8 is valid exact bytes; unit is empty; type is one
retained TypeKey full preimage; aggregate is BE32 count and child constant full
preimages in declaration order. Float/NaN and digest-only child constants
reject.

## 8. Semantic edges

Every edge is:

```text
source_node_key:bytes
source_site_ordinal:u32
edge_kind:u16
edge_ordinal:u16
target_node_key:bytes
edge_metadata:bytes
```

Edges sort by the complete tuple; exact duplicates reject. Site ordinal is
canonical HIR preorder, not source position. The 16 closed kinds and metadata:

| Kind | Metadata bytes |
| ---: | --- |
| 1 direct call, 2 tail call | `BE16 argc,BE16 flags0,normalized_contract32,TypeKey32` |
| 3 indirect call | `BE16 argc,BE16 flags0,target_set32,callable_type32` |
| 4 target member | `BE16 member,BE16 flags0,callable_type32` |
| 5 closure body | `BE16 captures,BE16 flags0,environment_semantics32` |
| 6 closure environment | `BE16 capture,BE16 flags0,capture_type32` |
| 7 constant | `constant_digest32` |
| 8 global read, 9 write | `u8 memory_order,u8 flags0,BE16 zero,global_type32` |
| 10 type semantics | `TypeKey32,type_semantic_descriptor32` |
| 11 ownership/release | `u8 action,u8 flags0,BE16 zero,descriptor32` |
| 12 serializer | `u8 direction,u8 policy,BE16 zero,schema32,contract32` |
| 13 runtime contract | `BE16 invocation_role,BE16 flags0,contract32` |
| 14 generated helper | `BE16 role,BE16 flags0,BE32 ordinal` |
| 15 throw/catch | `BE16 handler,u8 disposition,u8 flags0,error_type32` |
| 16 async continuation | `BE32 resume,BE32 cancel,frame_semantic_type32` |

Memory order is PLAIN 0, RELAXED 1, ACQUIRE 2, RELEASE 3, ACQ_REL 4 or
SEQ_CST 5; reads permit 0/1/2/5, writes 0/1/3/5. Ownership action is BORROW 1,
COPY 2, MOVE 3, DROP 4 or FREE 5. Serializer direction is ENCODE 1 or DECODE 2;
field policy is REJECT 0 only. Throw disposition is PROPAGATE 1, HANDLE 2 or
CANCEL 3. Invocation roles are CALL 1, CLEANUP 2, SERIALIZE 3, DESERIALIZE 4,
ALLOCATE 5 and RELEASE 6.

No dangling key, digest-only target, untyped runtime edge or post-freeze edge
is permitted.

## 9. RuntimeSemanticContractV1

Every reachable intrinsic, syscall adapter, allocator, Actor operation or
compiler runtime helper is either a generated kind-3 HIR node or a kind-9
runtime contract. Exact contract bytes are:

```text
UTF8("tetra.actor.remote-runtime-semantic-contract.v1\0")
BE32 schema_version=1
BE32 target_id=1
BE16 determinism_class
BE16 configuration_binding
BE32 flags=0
operation_id:SymbolKeyV1_bytes
function_contract_v2_digest:raw32
call_abi_digest:raw32
state_and_memory_order_digest:raw32
failure_semantics_digest:raw32
resource_limit_digest:raw32
capability_semantics_digest:raw32
privacy_semantics_digest:raw32
```

Determinism is PURE 1, DETERMINISTIC_STATE 2, CONFIG_BOUND 3 or EXTERNAL_INPUT
4. Configuration is NONE 0 or D24_RUNTIME_CONFIG_DIGEST 1. PURE and
DETERMINISTIC_STATE require NONE; CONFIG_BOUND requires D24; EXTERNAL_INPUT
requires nonzero capability/privacy contracts and may use either. All seven
digests are nonzero and reproduce exact retained versioned canonical
preimages. The FunctionContractV2Binary preimage is retained in the
corresponding function/runtime node; its legacy JSON digest is evidence only.

The function digest is section 4. Each other digest is SHA-256 of its exact
domain, a NUL byte and the retained canonical row:

| Field | Domain before NUL | Required retained row |
| --- | --- | --- |
| call ABI | `tetra.actor.remote-call-abi.v1` | typed params/result/status |
| state/order | `tetra.actor.remote-state-order.v1` | state plus order enum |
| failure | `tetra.actor.remote-failure.v1` | closed result/trap behavior |
| resource | `tetra.actor.remote-resource-limit.v1` | every inclusive cap |
| capability | `tetra.actor.remote-capability.v1` | authority and scope |
| privacy | `tetra.actor.remote-privacy.v1` | data class and disclosure |

No digest-only row is valid. Producer and validator re-encode each retained
row and compare all 32 bytes. Any absent semantic dimension has an explicit
closed `NONE=0` row; it is never represented by a zero digest.

The per-build reachable runtime registry is one sorted full-row artifact:

```text
UTF8("tetra.actor.remote-runtime-semantic-registry.v1\0")
BE32 schema_version=1
BE32 target_id=1
BE32 row_count
for each lexicographically sorted full SymbolKeyV1:
  operation_id:SymbolKeyV1_bytes
  contract_bytes:bytes
  contract_digest:raw32
```

Row count is 0..65,535. Duplicate full keys, digest-only rows, extra unreachable rows
or a reachable operation without a row rejects. The source registry generator
must project the exact versioned scalar, Memory, Actor, wire, distribution,
island, stdlib-I/O/network and serializer canonical contracts; an operation
whose source contract lacks any required semantic field is remote-ineligible,
not implementation-defined. Surface Host handles, raw pointers, dynamic loads,
JIT, reflection and uncontracted FFI are remote-ineligible.

The generator's closed source inventory is below. `Section` means bytes after
the named heading's LF through, but excluding, the next heading of equal or
lower level. CR bytes reject; the retained section SHA-256 is stored with every
projected runtime row.

| Source ID | Versioned path | Section authority |
| --- | --- | --- |
| scalar | `docs/architecture/scalar_abi_v1.md` | `## 4.` |
| memory | `docs/architecture/memory_language_api_v1.md` | `## 4.` to `## 11.` |
| actor | `docs/architecture/actor_language_api_v1.md` | `## 4.` to `## 10.` |
| wire | `docs/architecture/actor_wire_v1.md` | `## 4.` to `## 6.` |
| distribution | `docs/architecture/actor_distribution_v1.md` | `## 8B.` to `## 18.` |
| island | `docs/architecture/island_runtime_v1.md` | `## 5.` to `## 11.` |
| release | `compiler/internal/releasecontract/descriptor.go` | whole LF file |

For a range, concatenate each selected complete section in file order with no
separator beyond its retained LF bytes. Stdlib I/O/network and serializer
operations must name one of these authorities plus their exact implementation
source path and whole-file SHA-256 in the retained row. A source outside the
inventory requires a P74 schema successor; an unversioned prose description
or line-number slice is not authority.

## 10. Closed indirect target sets

Every indirect call points to one kind-10 node. Descriptor bytes are:

```text
callable_type_digest:raw32
member_count:u16
flags:u16=0
for each member sorted by full node key:
  member_full_node_key:bytes
  member_normalized_function_contract:bytes
  member_callable_TypeKey_full_preimage:bytes
```

Member count is 1..65,535. The target-set digest is SHA-256 of domain
`tetra.actor.remote-executable-target-set.v1\0` followed by those bytes.

The target-set proof artifact is:

```text
UTF8("tetra.actor.remote-target-set-proof.v1\0")
BE32 schema_version=1
BE32 target_set_count
for each sorted target-set key:
  target_set_key:bytes
  target_set_descriptor:bytes
  witness_count:u32
  for each sorted witness:
    source_node_key:bytes
    source_site_ordinal:u32
    value_path:SummaryPathV1
    transfer_kind:u8 (CREATE1,PARAMETER2,RETURN3,CAPTURE4,FIELD5,ENUM6,GENERIC7)
    target_set_digest:raw32
```

Every callable value creation and propagation step has one witness; every
indirect call consumes the exact resulting finite, nonempty set. Parameter,
return, capture, field, enum-payload and global flows are included. A mutable
global or stateful function handle is eligible only when the validator derives
the complete conservative union over all reachable writes and state
transitions; otherwise the root is remote-ineligible. The proof contains no
supplied claim bit: the validator reconstructs dataflow from HIR and requires
byte equality plus normalized callable-contract compatibility for every
member. Open world, mutable registration without a closed union, sampling,
PGO/devirtualized targets, digest-only members and overflow make the entry
remote-ineligible.

## 11. Auxiliary module manifest and cache identity

The exact manifest bytes are:

```text
UTF8("tetra.actor.remote-module-dependency-manifest.v1\0")
BE32 schema_version=1
BE32 target_id=1
root_module_key:SymbolKeyV1_bytes
BE32 module_count
for each module sorted by full key:
  module_key:bytes
  public_semantic_digest:raw32
  BE32 resolved_import_count
  for each import sorted by imported module key:
    imported_module_key:bytes
    selected_api_digest:raw32
BE32 feature_count
for each sorted semantic feature: feature_key:bytes; feature_value_digest:raw32
```

Counts are at most 65,535; duplicate/cyclic imports are permitted only as
explicit rows and do not affect sort. Paths, timestamps, compiler version and
build directory are forbidden. This whole-project/module manifest, import
aliases and unrelated declarations are auxiliary evidence/cache inputs and are
excluded from node payloads, SCCs and roots. Only actually reachable semantic
nodes, type rows, target members and runtime/capability contracts enter a root;
cyclic semantic reachability is represented by the graph SCC, never file order.

The cache key binds closure schema, semantic profile, this manifest, reachable
runtime-registry digest and target-set proof digest. Cache namespace also binds
compiler/canonicalizer build identities, but those identities do not enter the
semantic root. A hit reparses the full canonical artifact, checks caps and
recomputes every digest. Digest-only cache entries reject.

## 12. SCC construction and root digest

The producer freezes all keys, payloads, edges, runtime rows and target sets,
then computes the union reachable from all at most 4,096 roots with one
iterative key-ordered multi-source worklist. It excludes supplied unreachable
nodes. It computes SCCs once with iterative Tarjan or Kosaraju; algorithm choice
cannot change bytes because members sort by full key and SCC identity is its
smallest member key.

The condensation DAG is hashed in reverse topological order using a
smallest-SCC-key priority queue. For one SCC:

```text
UTF8("tetra.actor.remote-executable-scc.v1\0")
BE32 schema_version=1
BE32 target_id=1
semantic_profile_digest:raw32
scc_identity_minimum_full_member_key:bytes
member_count:u32
for each sorted member:
  member_ordinal:u32
  full_node_key:bytes
  node_payload_bytes:bytes
  node_payload_digest:raw32
internal_edge_count:u64
for each sorted internal edge:
  source_member:u32
  source_site:u32
  edge_kind:u16
  edge_ordinal:u16
  target_member:u32
  edge_metadata:bytes
external_edge_count:u64
for each sorted external edge:
  source_member:u32
  source_site:u32
  edge_kind:u16
  edge_ordinal:u16
  full_target_key:bytes
  target_scc_identity_minimum_full_key:bytes
  target_scc_digest:raw32
  edge_metadata:bytes
```

`scc_digest` is SHA-256 of exact bytes. The condensation DAG is traversed in
reverse topological order with a priority queue ordered by the complete SCC
identity key, never a digest. Every external target must be a retained union SCC
whose full identity and preimage are rehashed; dangling or digest-only
descendants reject. A repeated key/digest with different retained bytes is
fatal producer corruption.

One root is:

```text
SHA256(
  UTF8("tetra.actor.remote-executable-closure.v1\0")
  || BE32(1)
  || semantic_profile_digest
  || root_full_node_key:bytes
  || root_scc_digest
)
```

P61 entry ID and per-root counts are absent. Full root key distinguishes roots
in one SCC. Recursive SCC digest already commits the complete reachable DAG;
per-root counts would require up to 4,096 repeated traversals or transitive
bitmaps. Producer and validator hash the union once and derive roots in
`O(root_count)`. Per-root traversal and closure bitmaps are forbidden.

### 12.1 Complete canonical binary artifact

The canonical artifact is one non-self-referential `T4RECLV1` byte string.
Its external SHA-256 and JSON receipt never occur inside it. The JSON file
`remote-entry-executable-closure.v1.schema.json` validates that receipt and
also carries the machine binary contract; the JSON is not the artifact.

The fixed 384-byte big-endian header is:

```text
0   ASCII8 "T4RECLV1"       8   U32 schema_version=1
12  U32 target_id=1         16  U32 header_bytes=384
20  U32 section_count=12    24  U32 flags=0
28  U32 reserved=0          32  U64 total_bytes
40  semantic_profile:raw32  72  opcode_contract_sha256:raw32
104 function_projection_sha256:raw32
136 closure_schema_sha256:raw32
168 section_directory_sha256:raw32
200 U64 type_count           208 U64 function_count
216 U64 node_count           224 U64 edge_count
232 U64 runtime_row_count    240 U64 target_set_count
248 U64 target_witness_count 256 U64 scc_count
264 U64 root_count           272 U64 decoded_semantic_bytes
280 U64 auxiliary_bytes      288 ZERO[96]
```

`opcode_contract_sha256` hashes the exact opcode JSON file.
`function_projection_sha256` hashes the exact section 5.2 fenced bytes,
including its final LF. `closure_schema_sha256` hashes the exact receipt/schema
JSON file. The semantic-profile field is the section-5 aggregate. None may be
zero or supplied without same-snapshot recomputation.

Exactly twelve 64-byte directory rows start at offset 384. Row ordinal is
zero-based and row tag is ordinal plus one:

```text
tag:u16 || flags_zero:u16 || ordinal:u32 || offset:u64
byte_count:u64 || record_count:u64 || payload_sha256:raw32
```

First payload offset is 1152. Sections are contiguous, nonoverlapping and
consume exactly `total_bytes`; gaps and trailing bytes reject. Every payload is
`record_count:u64` followed by exactly that many
`record_byte_count:u64 || record_bytes` rows. Its directory count equals the
leading count. The payload digest is SHA-256 of the complete payload.
The directory digest is SHA-256 of
`tetra.actor.remote-closure-section-directory.v1\0` followed by exact 768
directory bytes.

Closed tags and canonical row order are:

| Tag | Section | Record order |
| ---: | --- | --- |
| 1 | `PROFILE_COMPONENTS` | fixed component ordinal 1..8 |
| 2 | `TYPE_TABLE` | complete type preimage bytes |
| 3 | `FUNCTION_CONTRACT_TABLE` | owning full function key |
| 4 | `FUNCTION_CONTRACT_TYPE_BINDINGS` | contract, occurrence path |
| 5 | `NODE_TABLE` | full node key |
| 6 | `EDGE_TABLE` | complete edge tuple |
| 7 | `RUNTIME_REGISTRY` | full operation SymbolKey |
| 8 | `TARGET_SET_TABLE` | full target-set key |
| 9 | `TARGET_SET_PROOF` | target-set key, witness tuple |
| 10 | `SCC_TABLE` | minimum full member key |
| 11 | `ROOT_TABLE` | full root key |
| 12 | `AUXILIARY_MODULE_MANIFEST` | full module key |

Every variable field named `bytes` below is `BE32(byte_count)` followed by
exact bytes. The twelve record layouts are, in tag order:

```text
1  BE32 component_ordinal || component_digest32 || component_preimage:bytes
2  BE32 type_ref || type_key_full_preimage:bytes || type_descriptor:bytes
   || type_scc_identity:bytes || type_scc_digest32 || type_key_digest32
3  owner_full_node_key:bytes || function_contract_bytes:bytes
   || BE32 binding_count || function_contract_digest32
4  BE32 function_contract_ordinal || occurrence_path:ContractStringV1
   || source_text:ContractStringV1 || binding_kind:u8 || target:bytes
5  full_node_key:bytes || function_contract_bytes:bytes
   || typed_semantic_hir_bytes:bytes || descriptor_or_constant_bytes:bytes
   || node_payload_digest32
6  source_node_key:bytes || BE32 source_site || BE16 edge_kind
   || BE16 edge_ordinal || target_node_key:bytes || edge_metadata:bytes
7  operation_symbol_key:bytes || RuntimeSemanticContractV1:bytes
   || runtime_contract_digest32
8  target_set_full_node_key:bytes || target_set_descriptor:bytes
   || target_set_digest32
9  target_set_full_node_key:bytes || target_set_descriptor:bytes
   || BE32 witness_count || exact_concatenated_witness_rows:bytes
10 scc_identity_minimum_full_key:bytes || complete_scc_preimage:bytes
   || scc_digest32
11 root_full_node_key:bytes || root_scc_identity:bytes
   || root_scc_digest32 || root_digest32
12 complete_module_dependency_manifest:bytes
```

Tag-9 witness rows use the exact section-10 proof row order and field grammar;
the concatenated field has no inner count because `witness_count` is already
present and each row is self-delimiting. All records re-encode byte-identically.
An unknown field, unframed variable field, reserved/trailing byte, digest-only
substitution or equal digest with unequal retained preimage rejects before any
root is exposed.

Tags 1..11 commit semantic-root material. Tag 12 is cache/evidence material
and is excluded from node, SCC and root formulas. Header counts equal their
named section counts. `decoded_semantic_bytes` is the sum of payload byte
counts for tags 1..11; `auxiliary_bytes` is the tag-12 payload byte count.
All additions use checked u64 arithmetic before reading or allocation.

Each root record is exactly
`root_full_node_key:bytes || root_scc_identity:bytes || root_scc_digest:raw32 ||
root_digest:raw32`. Duplicate roots, unrelated roots, wrong order and equal
digest with unequal retained key reject. The zero-root artifact is
validator-only and cannot populate a D24 row.

An independent streaming parser validates header, directory, section hashes,
counts, order, full records and formulas before exposing a root. It re-encodes
all records and requires byte equality. Truncation, duplicate/missing/reordered
tag, overlap, digest/count mismatch, receipt self-hash attempt or trailing byte
rejects without a partial root.

## 13. Resource and spill contract

Hard inclusive caps are:

| Resource | Cap |
| --- | ---: |
| roots | 4,096 |
| total decoded bytes across HIR/types/contracts/keys/edges/proofs | 536,870,912 |
| HIR operations total / per function | 1,048,576 / 262,144 |
| HIR blocks per function / nesting depth | 65,535 / 64 |
| nodes / edges / SCCs | 1,048,576 / 4,194,304 / 1,048,576 |
| members in one SCC / external edges total | 1,048,576 / 4,194,304 |
| one node payload / FunctionContractV2Binary | 8,388,608 / 8,388,608 bytes |
| one SymbolKey / TypeKey row / edge metadata | 262,144 bytes each |
| type rows / complete type table | 65,535 / 67,108,864 bytes |
| entries in one map or vector / all map entries | 65,535 / 1,048,576 |
| target members / target witnesses / witness bytes | 65,535 / 4,194,304 / 134,217,728 |
| runtime rows / one runtime contract | 65,535 / 262,144 bytes |
| retained graph bytes / spill bytes | 536,870,912 / 536,870,912 |
| resident working set / streaming buffer | 33,554,432 / 65,536 bytes |

All are checked with u64 arithmetic before allocation, append, multiplication,
file growth or slice. Counts are checked before reading their rows. Traversal
and SCC algorithms are iterative. `mmap` and whole-artifact buffering are
forbidden; the 8 MiB node bound fits the resident cap with validator state and
the 64 KiB streaming buffer.

One `RemoteClosureSpillOwner` owns the directory fd, spill fd and shutdown
state. It receives a trusted workspace dirfd opened with
`O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC`. It creates one child using
`mkdirat(parent,name,0700)` with no retry on `EEXIST`, opens it with
`O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC`, and compares parent `fstatat` identity to
the opened fd. Owner UID, mode 0700, stable device/inode and link count two are
required before spill creation. Workers never receive either fd.

Spill is exactly one unnamed regular file created by
`openat(private_dirfd,".",O_TMPFILE|O_RDWR|O_CLOEXEC,0600)`. Before and after
every growth, `fstat` requires `st_uid==geteuid()`, mode 0600, link count zero,
stable device/inode and bounded size. I/O is fd-relative; `linkat`, named
fallback, `mkstemp`, memfd and `/proc/self/fd` exposure are forbidden.
Length-framed records are `fdatasync`ed before readback and fully rehashed
through the exact 65,536-byte buffer. Unsupported O_TMPFILE, short I/O, sync
failure, metadata drift, replacement, overflow or cap breach rejects.

Shutdown atomically changes `ACTIVE` to `CLOSING`, refuses new spill work and
waits for the owner's checked reference count to reach zero. It then closes the
spill, verifies the parent entry still names the same empty directory, removes
it with `unlinkat(parent,name,AT_REMOVEDIR)`, closes `private_dirfd`, and enters
`CLOSED`. Every failure still closes owned fds and reports a failed build; it
never follows or removes a replacement. Wrong owner/mode, rename/replacement,
double close, worker fd use and teardown concurrent with growth are mandatory
negative tests.

Complexity is one `O(V+E)` union pass, deterministic sorting, one SCC hash pass
and `O(root_count)` root derivation. A root-count-times-graph budget is
forbidden.

Production enablement requires
`reports/actors/remote-closure-calibration-v1/report.json`. Its producer is:

```text
go run ./tools/releasev10/remote-closure-calibrate \
  --fixture testdata/remote-closure/max-v1.fixture \
  --output reports/actors/remote-closure-calibration-v1/report.json
```

The fixture declares every section count, 1,048,576 nodes, 4,194,304 edges,
4,096 roots, a 536,870,912-byte spill boundary and its own SHA-256. The closed
report schema is `tetra.actor.remote-closure-calibration.v1` and requires clean
commit, fixture digest, producer/validator/toolchain digests, host kernel/CPU,
all declared/observed counts, exact commands, exit codes, raw-log digest,
logical working-set peak, process `VmHWM`, spill peak and elapsed nanoseconds.

PASS requires byte-identical producer/validator roots, logical working set at
most 33,554,432 bytes, process `VmHWM` at most 100,663,296 bytes, spill at most
536,870,912 bytes and elapsed time at most 300 seconds on the pinned release
runner. A smaller fixture, missing metric or threshold override fails closed.
Changing fixture, environment class or threshold requires a versioned schema
successor and reruns all dependent evidence; a report edit cannot waive it.

## 14. Generated registry and receiver equality

The versioned registry contract file is
`docs/contracts/actors/generated-remote-actor-entry-registry.v1.json`.
It is a schema/production contract, not a project instance. Each project emits
an RFC 8785 canonical instance into its build artifact. The outer digest is
SHA-256 of `tetra.actor.generated-remote-entry-registry.v1\0` and exact JCS
bytes after all rows. It is external and never enters the instance or a row.

Each entry repeats the top-level P61 registry and semantic-profile digests.
The custom semantic validator requires exact equality, strictly increasing
IDs, `entry_count == len(entries)`, all maximums equal to the generated state
descriptor, and a recomputed D24 contract digest. It opens each referenced P74
artifact and also requires its header profile to equal the repeated profile.
JSON Schema shape validation alone is insufficient and cannot produce PASS.

The D24 row consumes `actor_task_program_registry_digest`, the unchanged P61
identity, not the enclosing remote registry digest. Its exact contract digest
is:

```text
SHA256(
  UTF8("tetra.actor.remote-entry.v1\0")
  || BE32(entry_id)
  || entry_logical_digest
  || state_schema_digest
  || state_serializer_digest
  || message_schema_digest
  || runtime_config_digest
  || capability_digest
  || executable_digest
  || actor_task_program_registry_digest
)
```

Source and destination authenticate their local row at the same ID and compare
all 32 executable bytes in constant time before decode reservation, state
decode, Actor allocation or ownership transfer. Absent/out-of-range/duplicate
ID, malformed/zero identity or a non-RemoteSpawnSafe row is `INVALID_ENTRY`.
One valid equal-ID row with any request contract, P61 registry, executable,
state/message/serializer, config or capability difference is
`SCHEMA_MISMATCH`. Source ownership remains unchanged. There is no negotiation,
downgrade or substitute entry.

`RemoteSpawnRequestHeaderV1` stays 320 bytes with executable digest at offset
256. P61 and P68 layouts stay independent.

## 15. SemanticOriginV1 translation certificate

Graph freeze precedes optimization. Every HIR operation, control successor,
effect obligation, call/target member, runtime-contract edge and cleanup action
gets one stable origin:

```text
origin_full_preimage =
  root_full_key:bytes || node_full_key:bytes || HIR_preorder_site:u32 ||
  obligation_kind:u16 || obligation_ordinal:u16
origin_id = SHA256("tetra.actor.semantic-origin.v1\0" || origin_full_preimage)
```

Obligation kinds are `OPERATION=1`, `CONTROL=2`, `EFFECT=3`, `DIRECT_CALL=4`,
`INDIRECT_MEMBER=5`, `RUNTIME_CONTRACT=6`, `OWNERSHIP=7`, `CLEANUP=8` and
`SERIALIZER=9`. Full preimages are retained and equal digest/unequal preimage is
fatal.

The compiler emits `RemoteEntrySemanticOriginCertificateV1` after final
relocation and P68 directory construction. Its exact header binds schema/target,
P74 root, semantic-profile digest, P61 registry digest, P68 plan/directory
digests, final ELF load-segment digest, producer binary digest and the counts
below. It has:

1. one sorted semantic row for every origin, containing the full preimage,
   normalized contract/effect/target obligation and zero or more machine-row
   ordinals;
2. one sorted machine row for every final executable Code range, direct-call
   edge, indirect-target equality edge, runtime call, relocation range and P68
   leaf row, containing section ID, checked offset/length, final-byte digest,
   complete origin-ID set and transformation-class ID; and
3. one sorted elimination row for a semantic origin proven unreachable or
   folded, containing its complete proof inputs and transformation class.

Origin sets sort by full preimage, not digest. Ranges may overlap only when
their exact origin sets and byte intervals describe an explicit inline/shared
lowering. Gaps, address-only rows, producer verdicts and a final executable
behavior without an origin are forbidden. The frozen transformation catalogue
is `DIRECT_LOWERING=1`, `INLINE=2`, `OUTLINE=3`, `CONSTANT_FOLD=4`,
`DEAD_UNREACHABLE=5`, `BLOCK_MERGE=6`, `CLOSED_DEVIRTUALIZE=7`,
`TAIL_CALL=8` and `STRENGTH_REDUCE_INTEGER=9`. Each catalogue row has an
independent validator rule for preserved value, control, effect, ownership,
failure and target semantics. Any other optimization makes that remote entry
ineligible; it never falls back to an unproved claim.

An independently built validator consumes final bytes, P68 full relocation and
leaf directories, all retained P74 preimages and the certificate. It proves
both directions: every semantic obligation is implemented or validly
eliminated, and every executable behavior/range is authorized by one or more
origins; it also proves direct/indirect targets and runtime contracts agree,
there is no additional side effect, and every transformation is in the frozen
catalogue. Discovery of a missing helper restarts semantic production;
post-hash patching rejects.

Its machine authority is the `x-tetra-certificate-binary-contract` object in
`docs/contracts/actors/remote-entry-implementation-binding.v1.schema.json`.
The certificate magic is `T4REORV1`; it has a 384-byte header, four 64-byte
directory rows and first payload offset 640. Sections are semantic obligations,
machine ranges/edges, elimination proofs and transformation-catalogue proofs.
They use the same u64 count plus u64-length row framing as T4RECLV1. Tags are
1..4 in order; offsets are contiguous; payload and directory digests recompute;
truncation, overlap, reorder, gap or trailing byte rejects.

The certificate digest is external:

```text
SHA256("tetra.actor.semantic-origin-certificate.v1\0"
       || exact complete T4REORV1 bytes)
```

It is never embedded in the certificate. Its 32-byte directory digest uses
domain `tetra.actor.semantic-origin-certificate-directory.v1\0`. Header bytes
bind entry ID, P74 root/profile, P61 registry, P68 plan/provider/leaf/target
digests, final ELF load-segment digest and producer binary digest.

One local `RemoteEntryImplementationBindingV1` evidence receipt joins the root
to this certificate digest, final P68 directory, P61 registry, toolchain/schema/
profile, closure artifact/receipt and final ELF. The binding schema requires
the compiler, canonicalizer and independently built validator digests, exact
source commit and clean producer/validator states. It is not transmitted in
D24 compatibility equality and
does not enter the semantic root: two nodes may implement the same semantics
with different proven machine bytes. Compiler/version/build flags are likewise
cache/evidence identities. A canonicalizer change that alters semantic bytes
bumps schema/profile. Independent compilers interoperate only on byte-identical
P74 artifacts and independently valid local translation certificates.

## 16. Negative tests and evidence

Mandatory tests cover changed constants/helpers/target members/runtime
contracts/ownership/serializer; open-world callbacks/reflection/JIT/dynamic
load/uncontracted FFI; self and mutual recursion; discovery/map/SCC
permutations; semantic order changes; stable roots across address/layout/PGO/
inlining/LTO; local spelling/path/debug/timestamp invariance; every count/byte/
spill/integer cap; hash collision with unequal retained bytes; stale/truncated
cache; post-freeze helper insertion; pre-decode receiver mismatch; P61 equality
with P74 inequality; and P74 equality with stale P68 bytes.

The implementation evidence suite must cover an empty validator-only union,
one node, self-cycle, two-node cycle, closed target set, 4,096 roots sharing one
SCC DAG and every maximum boundary. Both semantic interpreters reconstruct all
binary bytes, graph reachability, SCCs, roots, generated registry and receiver
result. Producer verdict strings are never authority.

The normative byte vectors are
`docs/contracts/actors/remote-semantic-ir-goldens.v1.json`, SHA-256
`2ae652a97cbdfd0924575dab87b07df6283f6025f61fbb5be188fd51113ef812`.
They include 64 immediate vectors, compound MATCH/recursive PatternV1 vectors,
14 complete SemanticHIR trees, 68 byte-exact `F74P` frontend templates and one
complete one-node/one-SCC/one-root 6,796-byte twelve-section artifact. The
artifact SHA-256 is
`31c69fa74e160d1b227527408a98e344589946097c8a39e5a469fbb5701b590a`.
The vector fixes every input, intermediate digest, section offset/count/hash,
root and external SHA-256.

`typed_vm_required_coverage` enumerates every instruction, expression, apply
function and EnvironmentV1 query that the two production interpreters must
execute positively and with a single-fault rejection. These rows are future
implementation requirements, not fabricated current PASS evidence. The
current canonical structural replay validates the contract bytes and its 35
own mutations; it does not satisfy production interpreter or calibration gates.

Evidence binds clean HEAD/branch, exact source and JSON-contract hashes,
producer/validator/toolchain/image digests, module manifest, semantic profile,
runtime registry, target-set proof, canonical artifact SHA, all root mappings,
translation proof, P61/P68/D24 digests, exact commands/exit codes/raw-output
digests and fault-injection results.

Any schema, opcode/profile component, FunctionContract, target-set producer,
runtime contract, release/ownership/serializer semantics, SCC encoder, cache,
translation validator, P61, P68 or D24 change invalidates affected evidence and
all transitive reports.

## 17. Provenance, causal generation and review

The semantic contract digests embedded in sections 3 and 5 are compatibility
preimages and remain normative only while their exact files retain those bytes.
Mutable planning-authority digests are deliberately not copied into this
document. Copying them previously left the P61 registry, Actor distribution,
validator and Go oracle claims stale while the prose still looked current.

Exact LF-fence reproduction of the semantic profile yields:

```text
hir=5d0da0f46d4f99164ea489aab0f889018f31b407dcff26dfbd0b6abced9c0941
function=a0dfaec4ebe21181c51b5d82def9352e8c0d47c2f8c8341be2a5106de89ff9b2
type_constant=18a027bb13da91231792e295d1b78eb2898a829f91dde6d61f98ddaaf29f6769
ownership_release=8796546424cdf4d4bb8c907e1748a38e86f9851be8cdcc37ed6c7d87bccc0fa7
effects_async=adf0765a5c84fababdda1481ad2f8bc750a517adb23bf02939380c95b5ec4165
actor=66a3e8c804591b14c12e9feac9aeda9181f6b68e6fc1f7a822e92ef1f82dc160
memory=c7211fecab398c3f6b7adf4b2680285f060691dafbb9e24b581ef57e075ca373
runtime=326be14eb9bfc161240792f8124783740f41a0135722d39b61e31b1a29e500c9
profile=5254a0b27c7ee2240594abbc603f811a596aabda4d5bcdccc9d7c1a1d3a4cc94
```

The complete current planning source boundary is the exact 49-row sorted path
set in
`docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json`. The current
validator opens each path relative to one retained root descriptor, rejects
symlinked components and non-regular or writable authorities, reads each file
once, parses and hashes the same retained bytes, repeats the complete capture,
and replays the retained descriptor and path identity. Its receipt digest uses
the domain `tetra.p74.structural-causal-set.v6\0`, path, raw SHA-256 and byte
count for every row. A digest printed by an earlier run has no authority after
any captured path changes.

The result-count ABI never overloads a field. It reports
`causal_base_file_count=49`, `causal_optional_join_file_count` as zero or one,
and `causal_captured_file_count=base+optional`. Therefore the absent-P31 result
is 49/0/49 and a bound-P31 result is 49/1/50.

The final architecture-generation join is the exact P31 handoff schema
`tetra.p31.actor-kernel-semantic-handoff.v3`. When that file exists, the P74
validator requires the persisted 19-row source authority, two equal complete
24-input captures, the exact producer/renderer/source-contract bytes, two
distinct independent review attestations, zero semantic P0/P1 findings and
`final_stable_claim=false`. The handoff is one exact five-line Markdown/JCS
document parsed only by the shared P74 authority API. The renderer retains the
same authenticated repository-identity lease and captured authority until its
final replay; no duplicated source tuple, parser or ambient Git command is an
authority. The v1 release profile first opens an in-root `.git` directory
with `O_NOFOLLOW` and retains that descriptor as Git's explicit `--git-dir`;
symlinked metadata, Git gitfiles, a copied root without Git metadata or an
absent commit object fail closed. Until the handoff exists, the result names
`ABSENT_PLANNED_NOT_IMPLEMENTED` and cannot be promoted.

Git inherits no ambient environment. The exact profile sets
`GIT_NO_LAZY_FETCH=1`, empty `GIT_ALLOW_PROTOCOL`,
`GIT_PROTOCOL_FROM_USER=0`, no replace objects, no prompt and no optional
locks. Command configuration freezes `protocol.allow=never`, an empty
credential helper, disabled fsmonitor, maintenance and automatic GC. Git starts
in a new session/process group. Timeout or output overflow sends `SIGKILL` to
that complete group and reaps its direct child before typed failure. An absent
local HEAD object cannot consult a promisor, invoke a helper, access a network
or mutate any `.git` file bytes.

The causal contract also freezes the receipt owner as
`OUTER_AUTHORITY_ONLY`. The uniquely framed receipt-placement JSON in P161 is
parsed structurally. A forbidden digest field or the decision's computed
whole-file digest inside that causal member rejects; textual spelling checks
alone are not evidence.

The schema implementation identity is pinned by
`remote-semantic-ir-schema-engine.v1.json`; only local JSON Pointer references
are legal and network or ambient catalog resolution is impossible. The exact
current result is `STRUCTURAL_BASELINE_NONPROMOTABLE`, not `PASS`. P108 remains
the independent rejection that defined this attack corpus. P157 is the
historical predecessor and P160 its independent rejection. P161 is the current
repair author and cannot independently accept its own bytes. P164's prereview,
digest `d65e9731350a942742659fa773cc85502676ef7a2ac536adae827b362b6d28f8`,
found the lazy-fetch, typed-data, count-ABI and self-cycle-test gaps repaired by
this profile. A fresh nonauthor review must bind the final causal-set and P31-v2
receipt before roadmap closeout.

## 18. Compatibility and change control

Only exact schema/profile v1 roots are compatible. An improvised/ad-hoc
executable digest, unspecified preimage, enclosing-registry self-hash,
source/module/ELF/P68 substitution, digest-only cache or cross-schema
best-effort comparison has no adapter.

Changing any primitive, enum, opcode, projection field, node/edge/descriptor
layout, generated role, runtime registry, target-set proof, SCC/root algorithm,
cap, receiver order or failure split requires a versioned successor decision,
two independent internal reviews, new golden/negative vectors and full
downstream replay. Historical reports and generated templates are never
approval for changed bytes.
