# Tetra Actor/Task Program Dispatch v1

Status: `DECIDED`

Decision ID: `P68-ACTOR-TASK-PROGRAM-DISPATCH-V1`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This is an autonomous technical decision. It is not a human approval,
signature, legal determination or release-publication authorization.

## Problem

P61 freezes one immutable 128/448 Actor/Task program registry, but its final
Code mapping is not a byte-exact contract. A linker can emit all correct P61
rows and still swap two direct leaves, omit a Task leaf, add an unregistered
leaf, choose an unbounded linear chain or route an Actor ID to Task Code. The
P59 note would continue to authenticate only the unchanged RData.

P61 also leaves these producer boundaries incomplete:

- complete TOBJ v8 metadata for program Code and RData candidates;
- fixed candidate extents and overlap rejection;
- dense lookup order before ownership mutation;
- the kind-31 to concrete-shape to candidate dependency;
- requirement-bit closure through cache and LTO;
- collision-preimage resident-memory limits; and
- final Code evidence that an independent consumer can reproduce.

P68 must close every boundary without adding a second runtime scheduler,
mutable function table, source-order fallback or user-selected policy.

## Current observed state

- P61 rows bind a Code-symbol digest, logical ABI, concrete call-shape row,
  kind 31, Actor source ABI and Memory CallABI v3.
- P61 uses final IDs `0x1000..0x1fff`, at most 4,096 rows, and fixed 448-byte
  input candidates.
- P59 originally bound P61 count and digest into a 192-byte v1 target note;
  this decision replaces that join record with the byte-exact 224-byte
  `ActorProgramTargetNoteV2` below.
- TOBJ v8 specifies `CODE=1`, `RDATA=2`, SymbolV8 digest flags and kind-7
  RData `disp32` relocation semantics.
- Requirement bits 16 and 17 mean `ACTOR_ENTRY_ABI` and
  `ACTOR_RUNTIME_INTEGRATED`.
- The current baseline implementation is TOBJ v7, Code/Data-only and uses an
  FNV-1a source-order linear Actor dispatch chain.
- The independent P61 red team accepts the 128/448 row layout but rejects the
  complete dispatch design until an exact successor is integrated.

The observed implementation is evidence of the migration gap. It is not an
alternative architecture.

## Hard constraints

The adjudication order is binding:

1. memory safety and correctness;
2. security and fail-closed behavior;
3. complete Actor and Task v1 semantics;
4. one owner for IDs, Code mapping, state and lifecycle;
5. bounded resources and deterministic failure;
6. exact ABI compatibility and explicit migration;
7. machine-checkable proof;
8. performance;
9. maintainability; and
10. implementation cost.

Additional hard constraints are:

- two kind-authoritative entry symbols, not one caller-supplied kind tag;
- no indirect call, indirect jump, jump table, function pointer, PLT, IFUNC,
  JIT, `dlopen`, FNV, probing or runtime registration in program dispatch;
- one direct near-`JE rel32` tail edge from one node to the exact specialized
  entry leaf per
  final row;
- no ownership, slot, span, payload or mailbox mutation before authentication;
- exact checked arithmetic before every registry slice;
- final immutable Code and RData validation before Actor/Task exposure;
- no digest self-cycle; every final address-dependent Code digest is strictly
  downstream of frozen placement and strictly upstream of directory/plan/note
  consumers; and
- no compatibility adapter for stale objects, notes, IDs or reports.

## Affected modules and contracts

- `docs/architecture/actor_task_program_dispatch_v1.md`.
- `docs/architecture/actor_task_program_registry_v1.md`.
- `docs/architecture/actor_task_entry_abi_v1.md`.
- `docs/architecture/actor_runtime_v1.md`.
- `docs/architecture/actor_structured_scope_v1.md`.
- `docs/architecture/object_contract_digest_table_v1.md`.
- `docs/architecture/memory_language_api_v1.md`.
- P59 target-note contract, superseded by `ActorProgramTargetNoteV2`.
- P61 compiler candidate and final registry production.
- TOBJ v8, cache, LTO, compiler specialized leaves, linker Code/RData and ELF
  writer.
- startup authentication, native runtime tests and release evidence.

## Dispatch alternatives and weighted decision matrix

Scores are 1 through 5. Weights are correctness 30, security 15, complete
semantics 12, ownership 10, boundedness 10, ABI risk 8, proof 8,
performance 4 and maintainability 3. Maximum is 500.

| Alternative | C | S | Sem | Own | B | ABI | Proof | Perf | M | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Prose plus evidence-only inspection | 1 | 1 | 1 | 2 | 2 | 5 | 1 | 3 | 2 | 163 |
| Dense indirect function-pointer table | 3 | 2 | 4 | 3 | 5 | 4 | 3 | 5 | 4 | 336 |
| Perfect-hash indirect jump table | 3 | 2 | 4 | 3 | 4 | 3 | 3 | 5 | 2 | 316 |
| Linear direct-rel32 chain | 4 | 4 | 4 | 4 | 3 | 5 | 4 | 1 | 3 | 383 |
| Balanced direct-rel32 tail trees plus proof | 5 | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | **493** |

The last alternative is selected. It is not the smallest implementation. It
wins because it removes writable or address-bearing dispatch authority,
separates Actor from Task authority, bounds lookup to 13 comparisons and lets
both startup and release evidence reconstruct the final mapping.

## Proof-binding alternatives

| Alternative | Correctness | ABI churn | Runtime proof | Cycle safety | Result |
| --- | ---: | ---: | ---: | ---: | --- |
| Evidence envelope only | 2 | 5 | 1 | 5 | `REJECTED` |
| New field inside the P61 header | 5 | 1 | 5 | 4 | `REJECTED` |
| 64-byte proof plus provider-bound plan v2 and note v2 | 5 | 4 | 5 | 5 | `SELECTED` |

Evidence alone cannot protect runtime startup. A P61 header field would shift
the frozen 128-byte layout. The selected proof keeps every P61 header and row
offset, digest domain and empty-registry vector unchanged. The independently
provider-bound P68 plan v2 is joined with P61 only by proof and target note v2.

## Selected design

### Separate kind authority

The linker emits exactly these reserved hidden functions:

```text
i32 __tetra_actor_program_dispatch_v1(u32 entry_id)
i32 __tetra_task_program_dispatch_v1(u32 entry_id)
```

`entry_id` is in EDI. The Actor function returns source `Int` bits in EAX.
The Task function returns `TaskProgramLeafStatusV1`, whose only returning value
is `READY=0`, in EAX. Both zero the high 32 bits of RAX.

There is no `expected_kind` parameter. Selecting the symbol selects the kind.
A one-symbol tagged dispatcher is rejected because a substituted tag would
become a second kind authority.

The matching compiler-generated program leaves are:

```text
i32 __tetra_actor_program_leaf_v1_l<logical-digest-hex>(void)
i32 __tetra_task_program_leaf_v1_l<logical-digest-hex>(void)
```

Actor leaves return the source `Int`. Task leaves fully materialize either the
normal `Int` candidate or thrown `E` candidate, then return only `READY=0`.
No source or native unwind may cross a leaf or dispatcher boundary.

### Closed CallABI derivation

No P68 callable may inherit an implementation-selected signature. The closed
role set has exactly ten members. For each role, its CallABI digest is SHA-256
of these exact bytes in order:

```text
UTF8("tetra.actor-task.program-dispatch-callabi-role.linux-x64.v2\0")
|| common_preimage_with_final_LF
|| role_block_with_final_LF
```

`common_preimage_with_final_LF` is the exact UTF-8 block below, excluding the
fences. It has LF endings and includes its final LF:

<!-- P68-DIGEST callabi-common START -->
```text
schema=tetra.actor-task.program-dispatch-callabi.linux-x64.v2
target=linux-x64-sysv-lp64
endian=little
role_count=10
entry_rsp_mod16=8
call_site_rsp_mod16=0
callee_saved=RBX,RBP,R12,R13,R14,R15,RSP
volatile=RAX,RCX,RDX,RSI,RDI,R8,R9,R10,R11,XMM0_to_XMM15,FLAGS
red_zone=not_authority
unwind=forbidden
df=clear_on_return_or_noreturn
r15=authenticated_current_WorkerLocal_or_coordinator_profile
hidden_memory=none_means_no_hidden_source_Memory_argument
authority=each_role_block_defines_its_complete_runtime_authority
```
<!-- P68-DIGEST callabi-common END -->

The common-block SHA-256, which is a reproduction check and not a role ABI,
is `615d44ac2de3e74ae87cb473913047d622d915153b336662d7aff80ecd1b94c4`.

The ten exact role blocks are concatenated independently with the common block.
The order below is also the closed role-number order used by evidence.

<!-- P68-DIGEST callabi-roles START -->
```text
role=ACTOR_LEAF
symbol=__tetra_actor_program_leaf_v1_l<64-lowercase-hex-logical-digest>
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
row=first_instruction_LEA_R11_exact_row_before_other_use_or_call
memory=load_and_authenticate_current_ActorSlot_pair_in_leaf
return=EAX_source_Int_bits,RAX_high_zero
failure=direct_P68_fatal_noreturn

role=TASK_LEAF
symbol=__tetra_task_program_leaf_v1_l<64-lowercase-hex-logical-digest>
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
row=first_instruction_LEA_R11_exact_row_before_other_use_or_call
memory=load_and_authenticate_current_Task_ActorSlot_pair_in_leaf
return=EAX_READY0,RAX_high_zero,complete_candidate_already_materialized
failure=direct_P68_fatal_noreturn

role=ACTOR_DISPATCH
symbol=__tetra_actor_program_dispatch_v1
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
input=ACTOR_VALIDATOR_authenticated_context_only
preserve=R10,R11_until_selected_leaf
return=EAX_source_Int_bits,RAX_high_zero
failure=tree_to_P68_fatal_noreturn

role=TASK_DISPATCH
symbol=__tetra_task_program_dispatch_v1
args=EDI_entry_id,R10_exact_ActorSlot,R11_exact_P61_row,R15_WorkerLocal
input=TASK_VALIDATOR_authenticated_context_only
preserve=R10,R11_until_selected_leaf
return=EAX_READY0,RAX_high_zero
failure=tree_to_P68_fatal_noreturn

role=ACTOR_VALIDATOR
symbol=__tetra_actor_program_validate_v1
args=none,R15_exact_current_WorkerLocal
authority=sealed_P68RuntimeLocatorV1_only
return=EAX_entry_id_high_zero,R10_exact_ActorSlot,R11_exact_P61_row
side_effect=exclusive_dispatch_count_0_to_1_after_full_revalidation
failure=direct_P68_fatal_noreturn

role=TASK_VALIDATOR
symbol=__tetra_task_program_validate_v1
args=none,R15_exact_current_WorkerLocal
authority=sealed_P68RuntimeLocatorV1_only
return=EAX_entry_id_high_zero,R10_exact_ActorSlot,R11_exact_P61_row
side_effect=exclusive_dispatch_count_0_to_1_after_full_revalidation
failure=direct_P68_fatal_noreturn

role=FATAL
symbol=__tetra_actor_task_program_dispatch_corrupt_v1
args=none,R15_only_for_evidence_classification
hidden_memory=none
return=noreturn
effect=one_raw_write_fd2_exact38_then_raw_exit_group70
failure=exit_group70_is_unconditional

role=ACTOR_TRAMPOLINE
symbol=__tetra_actor_program_entry_trampoline_v1
args=none,R15_exact_current_WorkerLocal
code=exact_22_byte_trampoline_v2
return=EAX_source_Int_bits,RAX_high_zero
failure=validator_or_dispatch_P68_fatal_noreturn

role=TASK_TRAMPOLINE
symbol=__tetra_task_program_entry_trampoline_v1
args=none,R15_exact_current_WorkerLocal
code=exact_22_byte_trampoline_v2
return=EAX_READY0,RAX_high_zero
failure=validator_or_dispatch_P68_fatal_noreturn

role=STARTUP_VERIFIER
symbol=__tetra_actor_task_program_startup_verify_v1
args=none,R15_exact_LIFECYCLE_COORDINATOR_WorkerLocal
authority=RTM_v1_authenticated_coordinator_R15_and_three_manifest_capabilities
provenance=P68BuiltinObjectPermitV1
return=EAX0,RAX_high_zero
side_effect=sole_locator_fill_hash_seal_rehash_before_Actor_admission
failure=direct_P68_fatal_noreturn
```
<!-- P68-DIGEST callabi-roles END -->

| Role | CallABI SHA-256 |
| --- | --- |
| `ACTOR_LEAF` | `2e1fa2dffb0ec48a55400d4b5723dce4f5134bbd6d77242b5d78b60d6097c1ef` |
| `TASK_LEAF` | `c62898152c10d4e20805a31d85076d75c805d24b840ef03a1047c071c2dfd602` |
| `ACTOR_DISPATCH` | `b4eb0fc08d504505f15b285ba56eb54a0c20b8f7e86c9bd2cf1de92ee26553d6` |
| `TASK_DISPATCH` | `cd34d9d176e479d68950f2b0b4de15e83cd2fa97b13634ee899ebce8b1d16f4d` |
| `ACTOR_VALIDATOR` | `a9d8476e06cf8f30a9290a9c72db76fc86c90b78d6f77d7679606257860ff972` |
| `TASK_VALIDATOR` | `8d30cada4af8cddb9ba6d16dc29b32796164c8ce386f02f285b47c824365d669` |
| `FATAL` | `534a4321995cd02b307747b499d78d062be8f1b033e0516676f3ebbc375b1d17` |
| `ACTOR_TRAMPOLINE` | `0b99ad4734e25a5620cad044431f0968bbc9e004eab60e29ad4ae3566ab796be` |
| `TASK_TRAMPOLINE` | `ba86abc7cb09df8e7404957eaf14d515ec2143b08585056023201a2160916ecd` |
| `STARTUP_VERIFIER` | `2332f1f75fa0fbcd451e52133de55ac26f01deae1a1d044621fba6ef8846a89d` |

P61 has no serialized Code-symbol leaf CallABI field. Actor deterministically
derives the `ACTOR_LEAF` constant and Task derives `TASK_LEAF`; that value enters the full
retained SymbolV8 preimage and therefore `entry_symbol_digest`. Dispatcher,
validator, fatal, trampoline and startup-verifier digests are constants in the
provider directory and P68 evidence envelope. A role-block change is an ABI
change even when registers do not change.

The specialized entry leaf receives no hidden Memory slots from the dispatcher.
It is compiled directly from the named source IR, authenticates `r15`, `r11`,
`EDI` and the current slot, then loads the exact current slot pair before any
source operation requiring Memory CallABI v3. It is the program body; there is
no unbound entry-leaf-to-body call. If the source function is also ordinarily
callable, the compiler emits a distinct ordinary symbol and physical ABI.

### Logical identity and specialized entry leaves

`entry_logical_abi_digest` is the raw 32-byte SHA-256 from
`ProjectFunctionContractV1` using schema
`tetra.semantic.function-contract.v2`. Its canonical JSON includes the fully
qualified monomorphized name, generic substitutions, parameter ownership,
result, throws, effects, policy and mutable-global flag. The stored string
prefix `sha256:` is removed only when converting to the 32 raw bytes.

Two same-signature functions with different canonical names therefore have
different logical digests. A signature-only digest rejects.

The specialized leaf is the compiler-owned program-entry body for this source
identity. It is generated directly from checked source IR and:

1. begins with the exact final-row reference instruction frozen below;
2. authenticates the current execution context and its exact P61 row;
3. loads the current ActorSlot Memory domain-authority pair;
4. executes the named monomorphized source semantics under FunctionContract
   plus Memory CallABI v3 without another program-body symbol;
5. returns Actor `Int`, or constructs the complete Task candidate and returns
   Task `READY=0`; and
6. converts no invariant failure into a source value.

Its reserved name is the sole P61 `entry_symbol_digest` Code identity. An
ordinary callable lowering of the same source, recursive call target, closure
or function pointer uses a distinct non-entry symbol and cannot target this
leaf.

### Checked dense lookup

The external typed operation validates the complete eight-byte opaque entry in
this exact order before creating or mutating an Actor/Task object:

```text
require high_u32(raw) == 0
id = low_u32(raw)
require id >= 0x1000
index = u64(id) - 0x1000
require index < u64(header.row_count)
row_offset = checked_add_u64(128, checked_mul_u64(index, 448))
row_end = checked_add_u64(row_offset, 448)
require row_end <= authenticated_registry_extent
row = registry_bytes[row_offset:row_end]
require row.entry_id == id
require row.entry_kind == expected_kind
require row.spawn_operation == (expected_kind == ACTOR ? 1 : 14)
require startup authenticated row, registry, directory, proof, Code and target_note_v2
```

A forged external value returns raw `ABI_MISMATCH` with no mutation. The
private dispatcher repeats the u32 range, checked offset, row ID, row kind and
operation checks. Contradiction after startup authentication is fatal
`exit_group(70)` and never returns a user `Int` or Task status.

### Exact execution-context authentication

The kind validator is the only entry authenticator. It returns the authenticated
program ID in `EAX` with high `RAX` zero, the exact range-proven `ActorSlot` in
`R10` and the exact final P61 row in `R11`. The trampoline, dispatcher and
comparison tree preserve `R10` and `R11`. The selected leaf's mandatory first
instruction re-establishes `R11` from its own row relocation and then requires
integer `WorkerLocalV1.current_actor == R10`. No leaf receives a privileged
locator capability or trusts an ambient pointer.

The validator performs these checks in order, with checked integer arithmetic
before every dereference:

1. require `r15` nonzero and 64-aligned, `%fs:32 == r15 ==
   WorkerLocalV1.self`, and the complete READY Kernel CPU `WorkerBindingV1`
   identity;
2. acquire-load `WorkerLocalV1.current_actor`, authenticate the sealed locator,
   require its Actor mapping extent exactly 3,670,016 bytes, and prove the
   pointer as an integer in `[actor_mapping_base,
   actor_mapping_base+3,670,016)` without canonical-address, subtraction,
   multiplication or addition overflow;
3. require `delta%896==0`, `ordinal=delta/896 < 4096`, and exact reconstructed
   address `actor_mapping_base+ordinal*896 == current_actor`; only composite
   offset zero is accepted, never another aligned field, adjacent record, heap
   object or alias;
4. derive `ticket=ticket_mapping_base+ordinal*192`, require `ordinal` below the
   locator's activation count, and authenticate the exact Kernel ticket-layout
   and activation-descriptor digests before reading the row;
5. acquire-load the ticket control word and require exact
   `ACTIVATION/CLAIMED`, the locator's ticket-map generation, the full nonzero
   slot generation, owner-generation equality and exact full-slot identity;
6. authenticate the ticket row's complete descriptor digest and required zero
   tail, then require its descriptor pointer, ticket handle/generation,
   ActorSlot `ready_ticket`, descriptor slot ordinal and descriptor embedded
   ActorSlot identity to agree exactly;
7. require the descriptor's preclaim-to-RUNNING activation generation equal
   the ActorSlot lifecycle generation and the ticket owner generation; require
   RUNNING, this physical CPU worker ID and a nonzero 48-bit generation;
8. require kind-exact ActorSlot flags (`0` for Actor, exactly `TASK=1` for
   Task), descriptor `program_entry_id`, ActorSlot offset-216
   `program_entry_id` and P61 `entry_id` equal in `0x1000..0x1fff`, and
   ActivationDescriptor offset-52 program identity equal that same ID;
9. require ActorRef, slot ordinal, full slot generation, entry kind, spawn
   operation and P61 row identity to agree across ticket, descriptor, ActorSlot
   and selected row;
10. require ActorSlot `actor_type_digest` equal the selected P61 `row_digest`
    and the row's logical, descriptor, shape, kind-31, source and Memory
    digests equal the generated constants;
11. validate the nonzero ActorSlot domain-authority pair as one ACTIVE typed
    owner binding for this full slot generation and kind; and
12. immediately before any state, payload or candidate access, reacquire the
    ticket control word, `current_actor`, exact reconstructed address, complete
    slot generation, lifecycle generation and P61 row, rejecting any change.

The leaf repeats steps 2-3 and the terminal generation/lifecycle/row checks
against carried `R10`, performs its leading `LEA` before any other access or
call, and only then accesses program state. P75's scheduler wrapper separately
authenticates its SHSTK sidecar/token before it CALLs the P68 trampoline; that
sidecar is not a P68 locator field or program-identity authority. A
`WorkerLocal.default_domain`, `%fs:24`, user integer, closure field, stale slot
generation, restart counter or either half of the Memory pair is a forbidden
substitute.

### Sealed P68 runtime locator

Runtime Code never discovers Actor mappings by scanning RuntimeGlobal,
ActorSlot rows, VMAs, `.symtab` or TLS. The linker emits one page-aligned,
zero-filled 4,096-byte NOBITS symbol:

```text
__tetra_actor_p68_runtime_locator_v1
```

Only logical bytes 0..767 are fields. Bytes 720..767 and page bytes 768..4095
are required zero. The complete logical `P68RuntimeLocatorV1` is 768 bytes and
aligned to 64:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | `abi_version:u32=1` |
| 4 | 4 | `locator_bytes:u32=768` |
| 8 | 4 | `target_id:u32=1` |
| 12 | 4 | `flags:u32=0` |
| 16 | 8 | `actor_mapping_base:u64` |
| 24 | 8 | `actor_mapping_bytes:u64=3670016` |
| 32 | 4 | `actor_row_bytes:u32=896` |
| 36 | 4 | `actor_row_count:u32=4096` |
| 40 | 8 | `actor_mapping_generation:u64` |
| 48 | 32 | kind-13 composite-layout digest |
| 80 | 32 | kind-32 integrated-runtime digest |
| 112 | 8 | `directory_control_generation:u64` |
| 120 | 8 | `actor_entry_control_generation:u64` |
| 128 | 32 | typed-owner-directory layout digest |
| 160 | 8 | `ticket_arena_base:u64` |
| 168 | 8 | `ticket_arena_bytes:u64=1572864` |
| 176 | 4 | `ticket_row_bytes:u32=192` |
| 180 | 4 | `ticket_row_count:u32=8192` |
| 184 | 4 | `activation_ticket_count:u32=4096` |
| 188 | 4 | `reserved_zero0:u32=0` |
| 192 | 32 | Kernel-ticket-layout digest |
| 224 | 32 | activation-descriptor digest |
| 256 | 32 | Execution-Kernel combined digest |
| 288 | 8 | `program_registry_base:u64` |
| 296 | 8 | `program_registry_bytes:u64` |
| 304 | 32 | P61 registry digest |
| 336 | 8 | `provider_directory_base:u64` |
| 344 | 8 | `provider_directory_bytes:u64=1280` |
| 352 | 32 | provider-directory digest |
| 384 | 8 | `leaf_directory_base:u64` |
| 392 | 8 | `leaf_directory_bytes:u64` |
| 400 | 32 | leaf-directory digest |
| 432 | 8 | `dispatch_proof_base:u64` |
| 440 | 8 | `dispatch_proof_bytes:u64=64` |
| 448 | 32 | SHA-256 of exact 64-byte proof |
| 480 | 8 | `target_note_v2_base:u64` |
| 488 | 8 | `target_note_v2_bytes:u64=224` |
| 496 | 32 | target-note-v2 digest |
| 528 | 32 | provider-bound plan-v2 digest |
| 560 | 32 | final capability-union digest |
| 592 | 32 | final call-shape-table digest |
| 624 | 32 | exact kind-31 digest |
| 656 | 32 | exact kind-32 digest |
| 688 | 32 | locator content digest, self-zeroed |
| 720 | 48 | `reserved_zero1[48]` |

The locator-layout digest is SHA-256 of these exact LF-terminated UTF-8 bytes:

<!-- P68-DIGEST locator-layout START -->
```text
schema=tetra.actor.p68-runtime-locator-layout.v1
target=linux-x64
P68RuntimeLocatorV1|size=768|align=64|page_extent=4096|tail_zero=3376
0|abi_version|u32=1
4|locator_bytes|u32=768
8|target_id|u32=1
12|flags|u32=0
16|actor_mapping_base|u64_page_aligned_nonzero
24|actor_mapping_bytes|u64=3670016
32|actor_row_bytes|u32=896
36|actor_row_count|u32=4096
40|actor_mapping_generation|u64_nonzero_nonwrapping
48|composite_layout_digest|bytes32_exact_kind13
80|integrated_runtime_digest|bytes32_exact_kind32
112|directory_control_generation|u64_nonzero_nonwrapping
120|actor_entry_control_generation|u64_nonzero_nonwrapping
128|typed_owner_directory_layout_digest|bytes32_nonzero
160|ticket_arena_base|u64_page_aligned_nonzero
168|ticket_arena_bytes|u64=1572864
176|ticket_row_bytes|u32=192
180|ticket_row_count|u32=8192
184|activation_ticket_count|u32=4096
188|reserved_zero0|u32=0
192|ticket_layout_digest|bytes32_nonzero
224|activation_descriptor_digest|bytes32_nonzero
256|execution_kernel_combined_digest|bytes32_nonzero
288|program_registry_base|u64_aligned64_nonzero
296|program_registry_bytes|u64=128_plus_row_count_times448
304|program_registry_digest|bytes32_exact_P61
336|provider_directory_base|u64_aligned64_nonzero
344|provider_directory_bytes|u64=1280
352|provider_directory_digest|bytes32_nonzero
384|leaf_directory_base|u64_aligned64_nonzero
392|leaf_directory_bytes|u64=128_plus_row_count_times192
400|leaf_directory_digest|bytes32_nonzero
432|dispatch_proof_base|u64_aligned64_nonzero
440|dispatch_proof_bytes|u64=64
448|dispatch_proof_digest|bytes32_sha256_exact64
480|target_note_v2_base|u64_aligned64_nonzero
488|target_note_v2_bytes|u64=224
496|target_note_v2_digest|bytes32_nonzero
528|provider_bound_plan_v2_digest|bytes32_nonzero
560|capability_union_digest|bytes32_nonzero
592|call_shape_table_digest|bytes32_nonzero
624|actor_entry_abi_digest|bytes32_exact_kind31
656|actor_runtime_integrated_digest|bytes32_exact_kind32
688|locator_digest|bytes32_self_zero
720|reserved_zero1|bytes48_zero
content_domain|tetra.actor-task-program-runtime-locator.linux-x64.v1_NUL
lifecycle|startup_verifier_fill_hash_mprotect_R_NX_rehash_before_admission
lifetime|never_reopen_rebind_or_unmap_before_process_exit
authority|startup_verifier_three_manifest_capabilities_and_validators_read_only
```
<!-- P68-DIGEST locator-layout END -->

Its SHA-256 is
`fc58e0019067302de0c547106bf114b3995fe23a9aebda5ca00ec34873c7db1a`.

The content digest at 688 is:

```text
SHA256(
  UTF8("tetra.actor-task-program-runtime-locator.linux-x64.v1\0")
  || exact_locator_bytes_0_through_767_with_688_through_719_zero
)
```

The `STARTUP_VERIFIER` is the sole authenticator and writer. It owns exactly
three nonserialized `P68PermitCapabilityLeaV1` sites, patched from the
post-LTO permit manifest: Memory process-root base, Kernel ticket-arena base
and locator base. It authenticates the Memory root, typed-owner directory
control and exact entry 0 Actor mapping; authenticates the 8,192-by-192 Kernel
ticket arena; authenticates every RData input named in its provider-edge
manifest; writes the locator once; hashes it with bytes 688..719 zero; writes
the digest; makes the entire page `R--/NX`; proves no writable alias; rehashes
the logical record and every required-zero byte through page offset 4095; and
only then returns success to the lifecycle coordinator.

The coordinator may publish Actor admission only after that success. The page
is never reopened, rebound or unmapped before process exit. Shutdown does not
use its continued mapping as live Actor authority; retaining it prevents a
stale pointer or address-reuse ABA.

Each kind validator has one ordinary provider-manifest-bound PC-relative
read-only reference to the sealed locator symbol. This reference is not one of
the three privileged startup capability sites and cannot write, reseal or
replace the record. A validator first recomputes the stored locator digest and
proves the page tail zero before it dereferences any contained base.

A RuntimeGlobal pointer, WorkerLocal extension, TLS byte, ActorSlot offset 152,
symbol-table lookup, `/proc` scan, caller pointer, second locator, writable
alias or one mapping without its paired generation and digest is fatal before
pointer access.

### Durable program identity and entry discriminator

ActorSlot offset 216 is `program_entry_id:u32`; it is in
`0x1000..0x1fff` while live and bytes 220..231 are zero. Construction writes
the ID and `actor_type_digest=row_digest` before publication. They are
immutable for the complete ActorSlot generation and are cleared only by the
exclusive terminal owner before reuse. `ActorActivationDescriptorV1` offset 52
is the same `program_entry_id`. TURN, CLEANUP, SYSTEM and pre-entry terminal
consumers authenticate descriptor ID, slot ID, P61 row ID, row digest, kind and
operation before ownership mutation. Resume still performs this cross-check
even though it does not dispatch.

The exact RUNNING owner selects one of two modes:

```text
FRESH_INCARNATION_ENTRY_PENDING:
  context_rsp=0
  context_generation=0
  dispatch_count=0
RESUME_OR_MIGRATION:
  context_rsp!=0
  context_generation!=0
  checked_add_u48(context_generation,1)==current_RUNNING_activation_generation
  dispatch_count=1
```

Every fresh incarnation, including a supervised replacement, starts with
`dispatch_count=0` and both context fields zero. The kind validator is the sole
writer that changes `dispatch_count` and performs one exact atomic 0-to-1
transition after complete identity validation. A second entry attempt fails
before source access. `restart_count` remains the supervision diagnostic and
bounded-replacement ordinal; it is not P68 dispatch authority and is never
used to arm or validate entry.

A committed supervised replacement may be constructed only after the old
incarnation is CLOSED, all cleanup and monitor close are complete and its name
is UNBOUND. Its constructor may copy the checked replacement ordinal to
`restart_count`, but it writes a fresh nonzero ActorSlot generation,
`dispatch_count=0`, both context fields zero and the immutable program ID/row
identity before publication. It never mutates or rearms the old live slot.

A normal handoff from RUNNING
generation `g` authenticates the saved RSP, frame, stack map and resume RIP,
then release-publishes `context_generation=g` before RUNNING becomes SCHEDULED.
The next claim is `SCHEDULED(g)->RUNNING(g+1)`; resume requires nonzero `g`, no
48-bit wrap and exact `context_generation+1 == current generation` before any
restore. It also requires `dispatch_count=1`. The sole RUNNING owner consumes
or overwrites the saved context; the next handoff records its current
generation. Resume never calls a P68 trampoline, validator or dispatcher.
Every other combination, skipped generation, cross-slot frame or overflow is
fatal. Cleanup/terminal redirect owns a separate no-resume path and must
invalidate both context fields before release. No same-incarnation restart
mutation or entry rearm exists.

Reverse digest lookup, a hidden-register ID, ticket-only identity, stack-PC
inference and redispatch on resume are rejected.

### Sole trusted caller and trampoline contract

Exactly two linker-reserved runtime entry trampolines may call a dispatcher:

```text
__tetra_actor_program_entry_trampoline_v1
__tetra_task_program_entry_trampoline_v1
```

Each is 16-aligned and exactly 22 bytes. Both use this byte grammar:

```text
offset 0:  fc                   cld
offset 1:  48 83 ec 08          sub rsp,8
offset 5:  e8 <validator:rel32> call kind validator
offset 10: 89 c7                mov edi,eax
offset 12: e8 <dispatcher:rel32> call kind dispatcher
offset 17: 48 83 c4 08          add rsp,8
offset 21: c3                   ret
```

The validator call displacement begins at 6 and ends at 10. The dispatcher
call displacement begins at 13 and ends at 17. Both are exact
`RelocCallRel32`, addend zero. Across the two trampolines there are exactly four
permit-origin CallRel32 edges: Actor validator, Actor dispatcher, Task
validator and Task dispatcher. The two trampolines are the only dispatcher
callers. A direct scheduler-to-dispatcher call, another trampoline, a tail
entry, an indirect edge, PLT, IFUNC, veneer, thunk, import, export or alias
rejects.

The exact LF-terminated common trampoline-v2 contract block is:

<!-- P68-DIGEST trampoline-common START -->
```text
schema=tetra.actor-task.program-entry-trampoline-contract.linux-x64.v2
target=linux-x64-sysv-lp64
slot_program_entry_id=u32_at216_range0x1000_to0x1fff
descriptor_program_entry_id=u32_at52_equal_slot_and_P61_row
entry_mode=context_rsp0_context_generation0_dispatch_count0
validator=authenticate_then_exclusive_dispatch_count0_to1
resume=context_fields_nonzero_dispatch_count1_no_P68_call
restart_count=supervision_diagnostic_not_P68_authority
trampoline_bytes=22
validator_call=opcode5_displacement6_end10_RelocCallRel32_addend0
dispatcher_call=opcode12_displacement13_end17_RelocCallRel32_addend0
gnu_property_x86_feature_1_and=2
shadow_depth=wrapper_CALL_trampoline_CALL_validator_RET_CALL_dispatcher_JE_leaf_RET_RET
resume=JMP_authenticated_saved_RIP_no_dispatch
pivot=no_CALL_or_RET_crosses_RSTORSSP_SAVEPREVSSP
```
<!-- P68-DIGEST trampoline-common END -->

Its SHA-256 is
`4a158c9f22064a8efee6ab7eb654096d3eb5bd3630f53c3d78ef21eee46852be`.
Role contract digest uses domain
`tetra.actor-task.program-entry-trampoline-contract-role.v2\0`, then the
common bytes, then one LF-terminated role row:

<!-- P68-DIGEST trampoline-roles START -->
```text
role=ACTOR|validator=__tetra_actor_program_validate_v1
dispatcher=__tetra_actor_program_dispatch_v1|kind=1|slot_flags=0

role=TASK|validator=__tetra_task_program_validate_v1
dispatcher=__tetra_task_program_dispatch_v1|kind=2|slot_flags=1
```
<!-- P68-DIGEST trampoline-roles END -->

The Actor result is
`fa73e9a37b63c8e722fe01eb0c7b8bdde8a3d10ae8578d856b91d7fa2649f91d`;
the Task result is
`c087b7cc73bf91e2b161bd0b3509075c371790560c40bb98ccb52ad7c6743334`.
Each result is its exact SymbolV8 ContractDigest; its CallABIDigest is the
corresponding trampoline role digest above. Each trampoline has one defining
start/end pair, the exact two call edges and no other outgoing call.

Exactly two generated caller-manifest rows authorize entry to the trampolines.
They are the kind-matched integrated-runtime scheduler first-entry origins.
Each row binds one complete source Code SymbolV8, final relocated source slice,
semantic site ordinal and one `RelocCallRel32` with addend zero. Actual source
offsets are deterministic linker outputs and future generated evidence; the
architecture does not invent placeholder offsets. An ordinary, duplicate,
second-site, indirect, tail, interior, resume or cross-kind caller rejects.

### Linker-only built-in provider permit

RTM v1 remains a closed two-role contract. It authenticates its existing
`LIFECYCLE_COORDINATOR` and Memory freeze provider only. It does not authorize
P68 providers, and P68 does not add an RTM role.

Ordinary TOBJ inputs cannot define any P68 built-in provider. After ordinary
object validation, requirement closure and complete LTO, the linker creates
one linear, nonserializable `P68BuiltinObjectPermitV1`. The permit admits
exactly one in-memory TOBJ-v8-derived unit with exactly six roles in this order:

1. `ACTOR_TRAMPOLINE`;
2. `TASK_TRAMPOLINE`;
3. `ACTOR_VALIDATOR`;
4. `TASK_VALIDATOR`;
5. `FATAL`; and
6. `STARTUP_VERIFIER`.

The permit can never enter a file, cache, plugin, archive, IPC channel or
ordinary input collection. It is consumed once by final P68 provider
construction and then erased. Duplicate permits, a seventh role, an ordinary
provider, a reserved-name definition or any pre-LTO construction rejects.

The permit contract digest is SHA-256 of this exact LF-terminated block:

<!-- P68-DIGEST builtin-permit START -->
```text
schema=tetra.actor-task.p68-builtin-object-permit.linux-x64.v1
target=linux-x64-sysv-lp64
creation=after_ordinary_object_validation_requirement_closure_and_complete_LTO
serialization=forbidden
lifetime=single_link_transaction_consume_once_then_erase
unit_count=1
role_count=6
role1=ACTOR_TRAMPOLINE
role2=TASK_TRAMPOLINE
role3=ACTOR_VALIDATOR
role4=TASK_VALIDATOR
role5=FATAL
role6=STARTUP_VERIFIER
input=toolchain_embedded_preinjection_object_section_SymbolV8_relocation_digests
output=one_in_memory_TOBJv8_derived_trusted_unit
ordinary_provider=reject
duplicate_provider=reject
reserved_name_substitution=reject
terminal_sentinel=one_unowned_0xCC_after_last_Code_end_marker
```
<!-- P68-DIGEST builtin-permit END -->

Its SHA-256 is
`2f093923fc33e4d1b41a6517733b3c437e063d5f5920292150ba3e3f036fed38`.

This permit is chosen over three rejected alternatives: extending RTM v1,
accepting an ordinary serialized trusted object, and synthesizing anonymous
unbound linker Code. The weighted provider-provenance comparison is:

| Alternative | Correct | Security | Owner | Proof | Migration | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Extend RTM v1 with six roles | 4 | 4 | 2 | 4 | 1 | 315 |
| Serialized privileged TOBJ | 3 | 1 | 2 | 3 | 3 | 226 |
| Anonymous linker Code | 2 | 2 | 3 | 1 | 4 | 210 |
| Post-LTO linear permit | 5 | 5 | 5 | 5 | 4 | **488** |

Weights are correctness 30, security 25, single ownership 15, machine proof 20
and migration 10. The selected permit does not widen RTM, exposes no privileged
input channel and still binds complete final provider bytes.

### Byte-bound provider directory

The linker places the six owned provider slices, in permit-role order, in one
final `.text.tetra.actor.program-providers.v1` `SHT_PROGBITS` section aligned
to 16 inside the sole `R-X` `PT_LOAD`. Hidden local
`__tetra_actor_task_program_providers_v1_start` and
`__tetra_actor_task_program_providers_v1_end` markers delimit the section and
are release-evidence cross-checks, never runtime symbol-table
authority. Inter-slice padding is the exact minimum `0x90` sequence required
for 16-byte alignment; no sentinel is copied. The section has no writable
alias, dynamic relocation, PLT, IFUNC, veneer or thunk.

The linker emits one immutable 64-aligned provider directory at reserved hidden
symbol:

```text
__tetra_actor_task_program_provider_directory_v1
```

It is in `.rodata.tetra.actor.program-provider-directory.v1`, wholly in the
sole `R--` load segment and has no writable alias. It is the sole runtime and
release binding for the six built-in providers. Symbol-table inspection,
relocation count, permit existence or a producer verdict cannot substitute.

`P68ProviderDirectoryHeaderV1` is exactly 128 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TATPVD2` plus NUL |
| 8 | 4 | `abi_version:u32=1` |
| 12 | 4 | `header_bytes:u32=128` |
| 16 | 4 | `row_bytes:u32=192` |
| 20 | 4 | `row_count:u32=6` |
| 24 | 4 | `target_id:u32=1` |
| 28 | 4 | `flags:u32=0` |
| 32 | 8 | `provider_code_bytes:u64` |
| 40 | 32 | `directory_digest[32]` |
| 72 | 32 | `builtin_permit_contract_digest[32]` |
| 104 | 24 | `reserved_zero[24]` |

Each `P68ProviderDirectoryRowV1` is exactly 192 bytes. Rows are sorted in the
six-role permit order:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 2 | `role:u16` — closed values 1..6 |
| 2 | 2 | `entry_kind:u16` — Actor 1, Task 2 or common 0 |
| 4 | 2 | `spawn_operation:u16` — Actor 1, Task 14 or common 0 |
| 6 | 2 | `flags:u16=0` |
| 8 | 8 | final provider-Code offset |
| 16 | 4 | owned `code_bytes:u32` |
| 20 | 4 | `code_alignment:u32=16` |
| 24 | 32 | exact SymbolV8 identity digest |
| 56 | 32 | exact role CallABI digest |
| 88 | 32 | complete pre-injection unit digest |
| 120 | 32 | exact final relocated owned-Code SHA-256 |
| 152 | 32 | complete provider-edge-manifest digest |
| 184 | 4 | exact `edge_count:u32` |
| 188 | 4 | `reserved_zero:u32=0` |

Every Code offset is relative to the provider-section start. The first is zero.
Every next offset is the checked previous
`align_up_16(offset+code_bytes)`. Each slice is nonempty and at most 65,536
bytes; aggregate aligned provider Code is at most 393,216 bytes. All padding is
exact `0x90` and excluded from the owned-Code digest. Slices do not overlap or
alias. The same complete pre-injection unit digest occurs in all six rows and
must match the once-consumed permit unit. Any unequal repeated value rejects.

The startup verifier derives the provider-section base without `.symtab`: from
its current authenticated entry PC it subtracts the startup-verifier row's
checked Code offset plus the exact in-slice entry offset, then requires its own
start and every decoded provider boundary to agree with all six rows. Overflow,
an interior current PC, a second possible base or an extent outside the sole
`R-X` mapping is fatal before any provider is trusted.

The SymbolV8 identity digest is:

```text
SHA256(
  UTF8("tetra.tobj.symbol-v8.identity.v1\0")
  || LE32(canonical_symbol_v8_preimage_bytes)
  || complete_canonical_symbol_v8_preimage
)
```

The preimage includes name, section, offset, signature fields, contract digest
and CallABI digest exactly as the TOBJ-v8 wire record encodes them.

Let `H0` be the header with bytes 40..71 zero and `P` the six rows. The
directory digest is

```text
SHA256(
  UTF8("tetra.actor-task-program-provider-directory.byte-bound.linux-x64.v1\0")
  || H0 || P
)
```

The total extent is exactly `128 + 6*192 = 1,280` bytes. The directory-layout
digest is SHA-256 of this exact LF-terminated block:

<!-- P68-DIGEST provider-directory-layout START -->
```text
schema=tetra.actor-task.p68-provider-directory-layout.linux-x64.v1
target=linux-x64-sysv-lp64
header=P68ProviderDirectoryHeaderV1|size128|align64
header=magic_TATPVD2_NUL|version1|row_bytes192|row_count6|target1|flags0
header=provider_code_bytes_u64|digest_self_zero32|permit_contract32|reserved24
row=P68ProviderDirectoryRowV1|size192|align8
row=role_u16|entry_kind_u16|spawn_operation_u16|flags_u16_zero
row=code_offset_u64|code_bytes_u32_1_to65536|code_alignment_u32_16
row=symbol_v8_identity32|callabi32|preinjection_unit32|final_code32
row=edge_manifest32|edge_count_u32|reserved_zero_u32
order=ActorTrampoline,TaskTrampoline,ActorValidator,TaskValidator,Fatal,StartupVerifier
extent=128_plus_6_times_192_equals_1280
directory_domain=tetra.actor-task-program-provider-directory.byte-bound.linux-x64.v1_NUL
```
<!-- P68-DIGEST provider-directory-layout END -->

Its SHA-256 is
`15366b1923d739bc269c1f464e098b630924cb3ab60cfe86a140f27cb946a1ce`.

### Provider edge manifests and startup bootstrap

Each provider row binds one canonical edge manifest. Its rows are exactly 192
bytes and sorted by direction, semantic site ordinal, source identity and
source offset:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 2 | `direction:u16` — INCOMING=1, OUTGOING=2 |
| 2 | 2 | `edge_kind:u16` — closed values 1..4 |
| 4 | 4 | `semantic_site_ordinal:u32` |
| 8 | 4 | `source_opcode_offset:u32` |
| 12 | 4 | `source_displacement_offset:u32` |
| 16 | 4 | `source_instruction_end:u32` |
| 20 | 4 | `flags:u32=0` |
| 24 | 8 | `addend:i64` |
| 32 | 32 | source SymbolV8 identity digest |
| 64 | 32 | source CallABI digest or zero for RData-only source |
| 96 | 32 | complete final source-Code SHA-256 |
| 128 | 32 | target SymbolV8 or capability identity digest |
| 160 | 32 | target CallABI digest or zero for data/capability target |

Edge kinds are `CALL_REL32=1`, `JMP_REL32=2`, `LEA_RDATA_DISP32=3` and
`PERMIT_CAPABILITY_LEA=4`. The manifest digest is:

```text
SHA256(
  UTF8("tetra.actor-task-program-provider-edge-manifest.linux-x64.v1\0")
  || LE32(edge_count)
  || exact_sorted_edge_rows
)
```

The two trampoline manifests each contain exactly one incoming generated
scheduler caller row and exactly two outgoing calls at the frozen trampoline
offsets. These four outgoing rows are the exact permit-origin CallRel32 set.
The dispatcher targets are kind-matched. The two scheduler rows are the exact
trampoline caller set and bind complete generated source slices.

The startup-verifier manifest contains exactly one incoming pre-admission row
from the already RTM-v1-authenticated `LIFECYCLE_COORDINATOR` Code identity.
It binds that caller's exact CallRel32 offset and addend zero without extending
RTM. It also contains exact outgoing PC-relative sites for:

- P61 registry;
- provider directory;
- leaf directory;
- 64-byte dispatch proof;
- `ActorProgramTargetNoteV2`;
- final call-shape table;
- final capability union; and
- the three permit capabilities for Memory root, Kernel ticket arena and
  locator base.

The actual layout-dependent displacements are generated after final placement,
recorded in the edge rows and independently redecoded. `.symtab` is never
runtime authority. The startup verifier authenticates its own final provider
row through the once-consumed permit and then authenticates the complete
directory before using any directory value as runtime authority.

The linux-x64 v1 runtime image has exact
`GNU_PROPERTY_X86_FEATURE_1_AND=2`: `IBT=0`, `SHSTK=1`. Every selected input
object and archive member that contributes executable bytes independently
passes the P75 exact-property validator; the final output note alone is not
proof. `-z shstk` may synthesize the final note but cannot waive a missing
input property, and `cet-report=error` is forbidden because it would also
require the deliberately disabled IBT bit. A specialized leaf starts with its
required P61-row `LEA`, not `ENDBR64`; no indirect leaf branch exists.

The exact initial-entry shadow depth is balanced: the scheduler wrapper CALLs
its role trampoline; the trampoline CALLs and returns from the validator; the
trampoline then CALLs the dispatcher; the dispatcher uses direct `JE rel32` to
the selected leaf; the leaf RET consumes the dispatcher CALL; and the
trampoline RET consumes the scheduler-wrapper CALL. Failure exits without
returning. Resume JMPs the authenticated saved RIP and never enters P68. No RET
crosses an `RSTORSSP`/`SAVEPREVSSP` pivot. P75 owns hardware STATUS/LOCK,
mapping, seccomp and trace evidence; P68 owns this exact reachable graph.

The fatal role consumes the Execution Kernel corruption rule without a
logging policy of its own. It submits the exact ASCII bytes
`tetra: actor/task dispatch corruption\n` — exactly 38 bytes without NUL — by
one and only one raw `write(2,line,38)` syscall. It ignores every return or
error without EINTR or partial retry, then immediately invokes raw
`exit_group(70)`. It allocates nothing, formats nothing, acquires no lock,
calls no callback and attempts no rollback.

### Exact tree construction

The linker synthesizes one final ELF `SHT_PROGBITS` output section named
`.text.tetra.actor.program-dispatch.v1`. It has
`SHF_ALLOC|SHF_EXECINSTR`, alignment 16, resides wholly in the sole `R-X`
`PT_LOAD` segment and has no writable alias. It contains, in this order:

1. the Actor dispatcher slice;
2. zero through 15 bytes `0x90` to align the next start to 16;
3. the Task dispatcher slice; and
4. zero through 15 bytes `0x90` to align the section end to 16.

The exact start/end symbols are:

| Slice | Start symbol | One-past end symbol |
| --- | --- | --- |
| Actor | `__tetra_actor_program_dispatch_v1` | `__tetra_actor_program_dispatch_v1_end` |
| Task | `__tetra_task_program_dispatch_v1` | `__tetra_task_program_dispatch_v1_end` |

Starts are `STB_LOCAL/STT_FUNC/STV_HIDDEN`, 16-aligned and have the exact
role CallABI digest above. Ends are
`STB_LOCAL/STT_NOTYPE/STV_HIDDEN`, point exactly one byte past their slice and
have no signature or digest metadata. All four symbols are in this section.
The names are linker-reserved; an object definition, import, export, alias or
ordinary relocation naming any of them rejects before Code selection.

No padding exists between a start and its end. Only the two outside-slice
padding regions above exist, and every padding byte is exactly `0x90`.

For each kind, sort its final rows by unsigned `entry_id`. Use half-open index
intervals and this sole pivot rule:

```text
Build(lo, hi):
    if lo == hi: target the one shared kind failure block
    pivot = lo + floor((hi - lo) / 2)
    emit Node(rows[pivot])
    emit Build(lo, pivot)
    emit Build(pivot + 1, hi)
```

The physical emission order is node, complete left subtree, then complete right
subtree. One shared failure block follows the last node. There is no padding
inside a dispatcher slice.

Each 23-byte node is exactly:

```text
81 ff <id:LE32>       cmp edi, imm32
0f 84 <leaf:rel32>    je exact specialized entry leaf
0f 82 <left:rel32>   jb left_root_or_failure
e9 <right:rel32>     jmp right_root_or_failure
```

Equality is a direct near tail branch, not a call stub. The entry leaf receives
the dispatcher's original SysV entry stack (`RSP mod 16 = 8`) and its `ret`
returns directly to the trampoline instruction after its dispatcher CALL. This
preserves exact hardware shadow depth: the leaf RET consumes that CALL and the
later trampoline RET consumes the scheduler-wrapper CALL. It introduces no
extra return address, indirect target or cross-pivot RET.

The 11-byte shared noreturn failure block is exactly:

```text
48 83 ec 08          sub rsp, 8
e8 <fatal:rel32>     call __tetra_actor_task_program_dispatch_corrupt_v1
0f 0b                ud2 if the noreturn contract is violated
```

Every rel32 is signed little-endian displacement from the following
instruction and is range-checked. A veneer, PLT entry or thunk rejects.

There is no dispatcher prefix, validator call or root jump. The trusted
trampoline has already performed the validator CALL, placed its returned ID in
`EDI`, and CALLed the exact kind dispatcher. A nonempty dispatcher therefore
starts with its root node at offset zero; an empty dispatcher starts with its
failure block at offset zero. The complete comparison tree preserves `R10` and
`R11`.

For `n` rows a kind slice is exactly `11 + 23*n` bytes. If `A+T=N`, the exact
section byte count is:

```text
align_up_16(11 + 23*A) + align_up_16(11 + 23*T)
```

It is 32 bytes for zero rows and at most 94,256 bytes for `N <= 4,096`; the
maximum occurs at a 1/4,095 split. The unpadded slice sum is `22 + 23*N`, at
most 94,230 bytes. A successful or failed search uses at most 13 ID comparisons
for at most 4,096 combined rows.

### Specialized-leaf row prefix

Every generated leaf starts at 16-byte alignment with exactly:

```text
4c 8d 1d <row:rel32>  lea r11, [rip + exact final P61 row]
```

The displacement field has one `RelocRDataDisp32=7` candidate relocation with
addend zero. It resolves through P61 candidate rebinding. R11 is volatile and
unspecified at leaf entry. This instruction establishes the exact row before
any register use, memory access or call.

### Full byte-bound leaf directory

Prefix-only proof is insufficient because an equality edge could target an
aligned matching instruction inside a leaf. Metadata-only boundaries are also
insufficient because they do not bind relocated executable bytes. The linker
therefore emits exactly one immutable, 64-aligned RData symbol:

```text
__tetra_actor_task_program_leaf_directory_v1
```

It is in `.rodata.tetra.actor.program-leaf-directory.v1`, wholly inside the
sole `R--` `PT_LOAD`, has no writable alias and is located through a
linker-resolved PC-relative runtime reference rather than `.symtab`. The
trusted startup verifier contains exactly one hidden local marker
`__tetra_actor_task_program_leaf_directory_locator_v1` at an exact seven-byte
`48 8d 05 <disp32>` instruction. Its displacement at marker offset 3 has one
`RelocRDataDisp32=7`, addend zero, to the directory symbol. RAX from that
instruction is consumed immediately as the directory base. An ordinary
definition, import, alias, second relocation or address escape rejects. The
site and complete verifier Code digest are authenticated by the provider
directory and its edge manifest before use.

`ActorTaskProgramLeafDirectoryHeaderV1` is 128 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TATPLD1` plus NUL |
| 8 | 4 | `abi_version:u32=1` |
| 12 | 4 | `header_bytes:u32=128` |
| 16 | 4 | `row_bytes:u32=192` |
| 20 | 4 | `row_count:u32` |
| 24 | 4 | `actor_row_count:u32` |
| 28 | 4 | `task_row_count:u32` |
| 32 | 8 | `leaf_section_bytes:u64` |
| 40 | 4 | `target_id:u32=1` |
| 44 | 4 | `flags:u32=0` |
| 48 | 32 | `directory_digest[32]` |
| 80 | 48 | `reserved_zero[48]` |

`ActorTaskProgramLeafDirectoryRowV1` is 192 bytes. Rows are sorted by global
unsigned `entry_id`, not by kind:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | `entry_id:u32` |
| 4 | 2 | `entry_kind:u16` |
| 6 | 2 | `spawn_operation:u16` |
| 8 | 8 | `leaf_offset:u64` relative to leaf-section start |
| 16 | 4 | `leaf_bytes:u32` |
| 20 | 4 | `aligned_leaf_bytes:u32` |
| 24 | 4 | `flags:u32=0` |
| 28 | 4 | `reserved_zero0:u32=0` |
| 32 | 32 | exact P61 `row_digest` |
| 64 | 32 | exact P61 `entry_symbol_digest` |
| 96 | 32 | exact kind-derived leaf CallABI digest |
| 128 | 32 | SHA-256 of exact final relocated owned leaf bytes |
| 160 | 32 | `leaf_relocation_manifest_digest[32]` |

The header count equals P61 count; Actor and Task counts match; row ID, kind,
operation and both P61 digests equal the same final row. `leaf_bytes` is in
7..65,536, `aligned_leaf_bytes=align_up_16(leaf_bytes)`, first offset is zero,
and every next offset is the checked previous offset plus aligned bytes. The
header extent equals the checked sum. Padding is excluded from the leaf hash
but every padding byte is exactly `0x90`.

The relocation-manifest digest covers the ordered retained post-LTO
cross-symbol control/address relocations of that leaf. Each canonical row binds
source offset, width, relocation kind, signed addend, exact target SymbolV8
identity, final target section offset and target CallABI. The mandatory
first-row LEA relocation is present. Intra-leaf raw branches are excluded and
separately decoded. The manifest domain is
`tetra.actor-task-program-leaf-relocation-manifest.linux-x64.v1\0`; its
preimage is `LE32(relocation_count)` followed by ascending-source-offset rows:

```text
source_offset:u32
width:u16
relocation_kind:u16
addend:i64
target_section:u32
target_symbol_section_offset:u64
target_symbol_identity_sha256[32]
target_call_abi_sha256[32]
```

Rows are exactly 92 bytes with no padding. Duplicate source intervals,
overlap, an offset outside the owned leaf, unrecognized kind or target metadata
mismatch rejects. Zero retained relocations is impossible because every leaf
has its mandatory row LEA.

`target_section` is the canonical final TOBJ v8 section enum, never an ELF
section-table ordinal: `CODE=1`, `RDATA=2`, `DATA=3`. The
`target_symbol_section_offset` is the exact final offset of the addressed byte
within that canonical section. The 32-byte identity field is:

```text
SHA256(
  UTF8("tetra.actor-task-program-leaf-relocation-target.v1\0")
  || LE32(target_section)
  || LE64(target_symbol_section_offset)
  || LE32(original_target_symbol_name_bytes)
  || original_target_symbol_name_utf8
  || LE32(original_symbol_v8_canonical_preimage_bytes)
  || original_symbol_v8_canonical_preimage
)
```

The original symbol name is the exact retained UTF-8 byte string, 1..65,535
bytes. The original canonical SymbolV8 preimage is its complete TOBJ v8 wire
preimage, including the length-prefixed name and every conditional field, not
a stored digest or selected fields; it is at most 65,617 bytes. It is streamed
through the fixed scratch buffer. Equal identity digests with unequal complete
original-and-resolved tuples fail closed. For a `CODE=1` target,
`target_call_abi_sha256` is the exact nonzero SymbolV8 CallABI digest. For
`RDATA=2` or `DATA=3` it is all zero. The mandatory leading kind-7 `LEA` row
retains the original P61 candidate symbol name and complete candidate SymbolV8
preimage while `RDATA=2` and `target_symbol_section_offset` bind its exact
rebound final-row byte. Its CallABI field is all zero. Every ordinary
relocation likewise retains its original post-LTO target SymbolV8 identity and
binds the final resolved target tuple. Any other section encoding, zero Code
CallABI, nonzero data CallABI, erased candidate identity or unresolved target
rejects before leaf hashing.

Let `D0` be the exact header with bytes 48..79 zero and `L` be the row
concatenation. The directory digest is:

```text
SHA256(
  UTF8("tetra.actor-task-program-leaf-directory.byte-bound.linux-x64.v1\0")
  || D0 || L
)
```

The empty directory digest, independently reproduced with Python hashlib and
Perl Digest::SHA, is
`39a5013298da070199591a1fc4b6b5ecd32df8c242b160f70c848a1f5f82f71b`.
The maximum directory extent is 786,560 bytes.

### Deterministic leaf placement and reachability

The linker emits selected specialized leaves into one final
`.text.tetra.actor.program-leaves.v1` `SHT_PROGBITS` section immediately
after the dispatch section in the same `R-X` `PT_LOAD`, with exact file-offset
and virtual-address adjacency and no intervening byte. It is 16-aligned,
`SHF_ALLOC|SHF_EXECINSTR`, has no writable alias and orders leaves by
ascending final `entry_id`, independent of object order.

Local hidden `STT_NOTYPE` symbols
`__tetra_actor_task_program_leaves_v1_start` and
`__tetra_actor_task_program_leaves_v1_end` delimit the exact section. The
start equals the first leaf when `N>0`; for `N=0` both symbols are equal and
the section extent is zero. Input objects may not name either symbol.

Startup obtains no leaf pointer from a symbol table or new address authority.
It decodes the exact Actor and Task trampoline `CallRel32` targets as the two
dispatcher starts, checks their order against authenticated row counts and the
exact slice/padding formula, and derives the checked padded dispatch end as the
leaf-section start. The leaf-section end is that start plus the directory
header's checked `leaf_section_bytes`. For `N=0`, start equals end. Startup
requires the complete range in the sole executable nonwritable mapping. Release
evidence additionally cross-checks the reserved start/end symbols and ELF
section metadata. Thus the two trampoline dispatcher calls remain the complete
dispatcher address authority.

Each leaf starts 16-aligned. Its owned nonempty slice is at most 65,536
bytes; exact `0x90` padding after its end aligns the next leaf and is outside
the owned slice. The section extent is the sum of
`aligned_leaf_bytes` and is at most 268,435,456 bytes. Therefore every
leaf lies before byte 268,529,712 from the Actor dispatcher start, well
inside positive signed-rel32 reach. The linker still range-checks each equality
edge; overflow fails instead of changing placement or growing a veneer.

The specialized leaf is the source-IR entry specialization. It has no
entry-leaf-to-body edge. If the same source is ordinarily callable, recursion,
address-taking or a closure uses a distinct ordinary symbol and ABI that is
never a dispatcher target.

### Acyclic production order

The production DAG is exact. The compiler first freezes eligible source
contracts, P61 candidates and generated P68 Code objects with terminal
sentinels. After ordinary LTO, the linker creates and consumes the linear
six-role permit. It then freezes final P61 IDs/rows, all RData/Code extents and
addresses, dispatch/leaf/provider placement and every typed edge target. It
resolves retained provider, caller and leaf relocations; synthesizes and patches
the two trees; removes unowned sentinels from final output; canonicalizes every
edge/relocation manifest; freezes all Code; and hashes complete owned provider,
caller and leaf slices. It emits the six-row provider directory and the leaf
directory, hashes both, constructs provider-bound plan v2, emits the 64-byte
proof and joins the unchanged P61 registry plus the plan into TargetNoteV2.
Only after those immutable objects and the final union/shape/kind inputs freeze
may startup fill and seal the locator. Final ELF publication precedes runtime
locator filling.

No Code byte, section address, typed edge target, manifest row or directory
byte may change after its corresponding hash. A leaf displacement consumes the
fixed registry-row address, not registry-digest contents. Provider and leaf
directories consume final Code bytes; plan v2 consumes only their digests and
tree encodings; TargetNoteV2 consumes plan v2; locator consumes final object
addresses/digests. None feeds backward into Code, P61 rows or directory layout.
No backedge exists.

No leaf byte, literal, relocation addend or layout input may consume the leaf
hash, relocation-manifest digest, directory digest, plan digest, target note,
final ELF digest or any transitive downstream value. Violation is a detected
digest-cycle error before Code publication.

### Relocation ownership and exact counts

P68 has two non-interchangeable relocation classes:

1. Each compiler-generated specialized-leaf object carries exactly one
   ordinary TOBJ v8
   `RelocRDataDisp32=7` record for the four displacement bytes of its leading
   `lea r11,[rip+row]`. P61 candidate rebinding resolves it to that leaf's
   final row. There are exactly `N` such input-object records, at most 4,096.
2. The final trees do not originate as TOBJ relocation records. After final
   Code placement, the sole linker owner builds a private patch-site vector,
   range-checks every signed displacement and erases the vector before ELF
   publication. For `N` total rows it contains exactly `3*N+2` sites: three
   branches per node and one fatal call per kind. The maximum is 12,290.

Among the linker-internal sites, exactly two have opcode `E8`, both fatal
calls. Exactly `3*N` are fixed near `Jcc/JMP` sites; `N` equality `JE` sites
target specialized leaves directly. The four permit-origin typed
`RelocCallRel32` records from the two trampolines to validators and dispatchers,
the two scheduler caller records into the trampolines, and the single
lifecycle-coordinator caller record into the startup verifier are separate
from the private tree patch-site count.

The startup verifier has exactly seven ordinary typed PC-relative RData sites:
P61 registry, provider directory, leaf directory, proof, TargetNoteV2,
capability union and call-shape table. Its three linker-manifest-patched LEA
capabilities for Memory process root, Kernel ticket arena and locator page are
not serializable TOBJ relocations. The two validators each have one ordinary
sealed-locator RData site. With the `N` leaf-row sites, the exact serializable
P68 RData inventory is therefore `N+9`. No relocation or patched capability is
an alternative dispatcher, caller, locator or leaf address authority.

Every cross-symbol control edge and address use must be a typed retained TOBJ
relocation. Every raw PC-relative branch without a relocation must stay inside
the same owned leaf and target a decoded instruction boundary after the
mandatory `LEA`. No ordinary relocation, address-taking, import, export or
alias may name a specialized leaf or end marker. The only final external
incoming edges are the exact N linker-owned dispatcher equality branches.
Link and release evidence inventory both the retained relocation graph and
decoded raw branches; an untyped edge or interior target rejects.

Authenticated dynamic resume RIPs at compiler-declared safe points are not
static edges and remain permitted under the execution-context contract. Source
indirect calls are permitted only after existing target-set and CallABI
authentication and can never target specialized leaves. ICF, tail merging,
fallthrough, cross-leaf outlining and executable/file-offset aliases reject.
Only a distinct typed helper may be outlined. Candidate deduplication requires
normalized Code, ordered relocations and complete SymbolV8 equality.

No dispatch-tree patch survives as an ELF dynamic relocation. No
`SHT_REL/SHT_RELA` entry, GOT/PLT slot, dynamic symbol, veneer, thunk or
relaxation may target, originate inside or redirect either dispatcher slice.

### Golden disassembler vectors

All offsets below are decimal bytes relative to the named slice start unless a
section offset is stated. Opcode offsets, not displacement-field offsets, are
listed. A node at `O` has leaf-tail `JE` at `O+6`, `JB` at `O+12` and `JMP` at
`O+18`. A failure at `F` has `sub rsp,8` at `F` and fatal `E8` at `F+4`.

| Rows `(A,T)` | Actor layout | Task section start/layout | Section bytes |
| --- | --- | --- | ---: |
| `(0,0)` | failure 0, end 11, pad 5 | 16; failure 0, end 11, pad 5 | 32 |
| `(1,0)` | node 0, failure 23, end 34, pad 14 | 48; empty end 11, pad 5 | 64 |
| `(1,1)` | node 0, failure 23, end 34, pad 14 | 48; same local layout, pad 14 | 96 |
| `(2,0)` | nodes 0/23, failure 46, end 57, pad 7 | 64; empty end 11, pad 5 | 80 |
| `(4096,0)` | root 0, failure 94208, end 94219, pad 5 | 94224; empty end 11, pad 5 | 94240 |
| `(1,4095)` | n0/f23/e34/p14 | 48; n0/f94185/e94196/p12 | 94256 |

In the compact final row, `n/f/e/p` means node, failure, end and padding
offset/count respectively.

Golden specialized leaves are exactly ten owned bytes followed by six `0x90`
alignment
bytes: the mandatory seven-byte row `LEA`, `31 c0` (`xor eax,eax`) and `c3`
(`ret`). This is a test fixture, not permission to omit production context
authentication. It gives these exact section-relative leaf targets:

| Rows `(A,T)` | Leaf targets in ascending global ID order |
| --- | --- |
| `(0,0)` | none; leaf start=end=32 |
| `(1,0)` | 64 |
| `(1,1)` | 96, 112 |
| `(2,0)` | 80, 96 |
| `(4096,0)` | `94240 + 16*i`, `i=0..4095` |
| `(1,4095)` | `94256 + 16*i`, `i=0..4095` |

For `(1,0)`, Actor ID `0x1000` has `JE@6 -> 64` with displacement 52 and
`JB/JMP->23`. For `(2,0)`, root ID `0x1001` at 0 has `JE@6 -> 96`, left node
23 and `JMP->46`. The left ID `0x1000` has `JE@29 -> 80` and targets failure
46 on both non-equal branches.

For `(4096,0)`, the Actor root is ID `0x1800`, there are 4,096 nodes,
4,096 direct leaf targets, one failure and at most 13 ID comparisons.

The mixed `(1,4095)` fixture F-first explicitly assigns Actor `0x1000` and
Task `0x1001..0x1fff`; its Task root is `0x1800`. Fixture F-middle assigns
Actor `0x1800` and every other ID to Task; its Task root is `0x17ff`, and the
Actor equality targets leaf offset `94256 + 16*2048`. Fixture F-last assigns
Actor `0x1fff` and Task `0x1000..0x1ffe`; its Task root is `0x17ff`. Counts
alone never determine mixed-kind roots.

Both 4,096-row vectors
have exactly 12,290 linker-internal rel32 sites, 4,096 leaf-row RData
relocations and a 172,034-byte canonical two-tree proof encoding.

The golden consumer asserts every byte, offset, target, count, symbol boundary,
padding byte and section flag. It additionally proves the final ELF has zero
dynamic relocations, PLT entries or thunks associated with the dispatcher
slices.

### Complete SymbolV8 metadata

The generated callable Code symbol has:

```text
section = CODE(1)
offset mod 16 = 0
HasSignature = true
ParamSlots = 0
ReturnSlots = 1
HasContractDigest = true
ContractDigest = entry_logical_abi_digest
HasCallABIDigest = true
CallABIDigest = exact kind-specific P68 leaf ABI digest
```

Its paired `<leaf-name>_end` Code marker has no signature, zero slots and both
digest flags false. The owned slice is `[leaf.offset, end.offset)`, is nonempty,
is at most 65,536 bytes and contains no other SymbolV8 start of any binding.
The marker points at the object's one terminal unowned `0xCC` sentinel, so
`end.offset < Code_len` remains true. The exact end marker metadata and
sentinel are validated before placement. The sentinel has no SymbolV8 record,
relocation or incoming edge, is outside every owned slice, and is never copied
into the final leaf section. Program leaf slices do not overlap. The first
seven bytes are the row-reference prefix.

Every generated TOBJ-v8 object that contains any P68 Code follows the same
terminal-sentinel rule: exactly one unowned byte `0xCC` follows the last Code
end marker; no bytes follow it. This includes the single post-LTO permitted
six-provider unit and both generated scheduler-caller objects. Missing,
changed, duplicated, symbolized, relocated, referenced or copied sentinels
reject. The ordinary TOBJ-v8 rule that Code symbol offsets are strictly inside
the selected section is unchanged; the sentinel closes that wire-format
boundary without becoming executable authority.

The P61 RData input candidate has:

```text
section = RDATA(2)
offset mod 64 = 0
owned bytes = [offset, checked_add(offset, 448))
HasSignature = false
ParamSlots = 0
ReturnSlots = 0
HasContractDigest = true
ContractDigest = dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3
HasCallABIDigest = false
```

The complete slice lies inside object RData. No symbol starts inside it and no
candidate slice aliases or overlaps it. Full SymbolV8 metadata participates in
duplicate equality, collision checks, cache identity and LTO identity.
The `dd55...` digest is the SHA-256 of the complete canonical P61
program-registry contract block. It authenticates the input candidate's
contract family; it is not a final-registry or P68 plan digest.

### Requirement and dependency closure

Emitting either the RData candidate or its kind-7 relocation sets requirement
bits 16 and 17 before object write. The least fixed point contains exactly one
kind-31 row and one kind-32 row, plus every other row required by that object's
typed IR. LTO ORs requirement words before elimination and retains causal rows
when it removes a candidate or call site.

The mandatory construction edge is:

```text
kind 31
  -> exact concrete operation-1 or operation-14 shape row
  -> concrete shape-row digest
  -> complete P61 compiler input candidate
  -> linker dedupe, key order, IDs and final rows
  -> unchanged P61 registry digest
final rows + retained TOBJ + final relocated leaf Code
  -> provider/caller/leaf edge and relocation manifests
  -> six-row provider directory + leaf directory
  -> provider-bound P68 dispatch plan v2
P61 registry + P68 plan v2 + kind31 + kind32 + call shape + capability union
  -> ActorProgramTargetNoteV2
```

Kind 32 and D24/capability-union lanes prepare on their own predecessors.
They join only in target note v2. D24 and supervisor/factory semantic
projections consume the unchanged P61 registry identity, never Code layout.
No D24, kind-32, union, note, proof or final address feeds a program row.

### Canonical plan and proof record

For each final row, derive the CallABI constant from kind: Actor uses the exact
`ACTOR_LEAF` role digest above and Task uses the exact `TASK_LEAF` role digest.
No P61 row field stores this value.
The linker rederives `entry_symbol_digest` from the deterministic leaf name,
logical digest, complete SymbolV8 preimage and that constant. Then:

```text
case_digest = SHA256(
  UTF8("tetra.actor-task-program-dispatch-case.v1\0")
  || LE32(entry_id)
  || LE16(entry_kind)
  || LE16(spawn_operation)
  || entry_symbol_digest[32]
  || kind_derived_leaf_call_abi_digest[32]
  || row_digest[32]
)
```

Encode each kind tree recursively without padding:

```text
empty = 0x00
node  = 0x01 || LE32(entry_id) || LE16(entry_kind) || LE16(0)
        || case_digest[32] || left_encoding || right_encoding
```

The canonical plan digest is:

```text
plan_digest = SHA256(
  UTF8("tetra.actor-task-program-dispatch-plan.provider-bound.linux-x64.v2\0")
  || provider_directory_digest[32]
  || leaf_directory_digest[32]
  || LE32(actor_row_count) || actor_tree_encoding
  || LE32(task_row_count) || task_tree_encoding
)
```

There is no source-independent empty-plan constant because even an empty P61
registry binds the exact final relocated six-provider directory. The v1
`a67307...` empty vector is rejected historical evidence. A provider-dependent
empty v2 vector is a future generated contract: after provider Code freezes,
the linker and an independent release consumer must reconstruct identical plan
preimages from the provider directory, empty leaf directory and two `0x00`
tree encodings. This architecture document intentionally does not invent a
provider-independent placeholder digest.

The linker emits one immutable 64-byte, 64-aligned RData symbol:

```text
__tetra_actor_task_program_dispatch_proof_v1
```

Its bytes are exact:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 32 | `plan_digest` |
| 32 | 32 | unchanged P61 `registry_digest` |

The reserved versioned symbol is the schema discriminator. There is no magic,
flag, count, trailer or padding. Ordinary definitions, imports, aliases and
relocations to the symbol reject. Proof and directory are independently
located reserved RData objects. The proof does not redefine P61 identity.

### ActorProgramTargetNoteV2 join

P68 does not modify the P61 128/448 ABI or digest domain. The final join is one
new 224-byte, 64-aligned, immutable RData record at reserved symbol
`__tetra_actor_program_target_note_v2` in
`.note.tetra.actor.program.v2`:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | `abi_version:u32=2` |
| 4 | 4 | `note_bytes:u32=224` |
| 8 | 4 | `target_id:u32=1` |
| 12 | 4 | `flags:u32=0` |
| 16 | 32 | kind-31 Actor entry ABI digest |
| 48 | 32 | kind-32 integrated runtime digest |
| 80 | 32 | concrete call-shape table digest |
| 112 | 32 | unchanged P61 program-registry digest |
| 144 | 32 | P68 provider-bound plan-v2 digest |
| 176 | 32 | final capability-union digest |
| 208 | 4 | call-shape row count, 1..65,535 |
| 212 | 4 | program-registry row count, 0..4,096 |
| 216 | 8 | `reserved_zero[8]` |

The canonical note digest is SHA-256 of domain
`tetra.actor-program-target-note.linux-x64.v2\0` followed by the exact 224
bytes. It is not embedded. V1 symbol/section/record presence in a v2 image is
stale-object failure; there is no adapter. Startup cross-checks proof, note,
P61 registry, directory, plan, shape table and union before Actor admission.

This preserves the P61 empty registry digest
`9887dce5f06ba94671500bb9b39c85691169e40c8a3dc5c744dad767e960c7b3`
for the current kind-31 digest. Layout or Code changes alter P68 plan and note
v2 while leaving a semantically unchanged registry and D24 projection stable.

## Exact invariants

1. One Actor dispatcher and one Task dispatcher exist in Actor-enabled images.
2. Each dispatcher selects one kind without a caller-supplied kind argument.
3. Every final row has exactly one node and one direct near-`JE rel32` leaf
   target.
4. Every equality target is the exact specialized leaf whose first instruction
   references that same final row.
5. There is no unregistered, duplicate, missing or cross-kind leaf target.
6. The pivot and emission rules are identical across input permutations.
7. The combined comparison bound is 13; unpadded slices are at most 94,230
   bytes and the exact padded dispatch section is at most 94,256 bytes.
8. All ID, offset, end and rel32 arithmetic is checked before use.
9. Context, row, kind, operation and full generation validate before mutation.
10. Every leaf uses its ActorSlot Memory pair and no ambient substitute.
11. Task candidate bytes are complete before its leaf returns `READY=0`.
12. Actor `Int` and Task status high RAX bits are zero.
13. No unwind crosses the specialized leaf or dispatcher.
14. Registry, six-provider directory, leaf directory, proof, complete Code
    mapping and TargetNoteV2 authenticate before Actor admission.
15. The startup verifier alone fills, hashes, seals and rehashes the locator;
    the page is never reopened, rebound or unmapped before process exit.
16. Final Code is `R-X`; registry, directories and proof are `R--`; the locator
    page is `R--/NX` after sealing; no writable alias exists.
17. Runtime never registers, patches, reclaims or redirects a program leaf.

## Ownership and lifecycle

The compiler owns source eligibility, full FunctionContract production,
monomorphization, generated specialized-leaf and end-marker SymbolV8 records,
leaf-row relocation, candidate bytes and requirement bits. It assigns no final
ID.

The linker is the sole owner of cross-object collision checks, deduplication,
ordering, IDs, final rows, permit creation/consumption, all provider/dispatcher/
leaf placement, every rel32 displacement, both directories, proof bytes,
TargetNoteV2 and final ELF segment permissions. It preserves the unchanged P61
logical-registry identity.

The `STARTUP_VERIFIER` is the sole runtime startup-authentication owner. It
authenticates TargetNoteV2, P61 registry, provider/leaf directories, proof,
dispatcher extents and complete provider/leaf Code ranges; fills and hashes the
768-byte locator; `mprotect`s its whole 4,096-byte page `R--/NX`; proves no
writable alias; then rehashes the logical record and zero tail before the
Kernel coordinator may publish Actor/Task admission. No other role may write,
seal, reopen, rebind or unmap it. Runtime dispatch is read-only. Lifetime is
process-image lifetime.

Actor/Task lifecycle remains owned by the authenticated ActorSlot and Kernel
worker. P68 adds no scheduler, queue, worker identity, TLS identity, generation
source, Task finalizer or shutdown owner.

## Failure behavior

- Invalid source semantics fail before leaf or candidate emission.
- Malformed SymbolV8, overlap, stale digest or missing requirement fails before
  Code selection.
- A key, symbol or logical-digest collision with a different retained preimage
  fails the link with no secondary tie-breaker.
- More than 4,096 rows, a rel32 overflow, an oversized leaf or a proof-size
  mismatch fails before final ELF publication.
- A forged external opaque value returns `ABI_MISMATCH` before mutation.
- An authenticated immutable-image contradiction records evidence and invokes
  `exit_group(70)`; it never returns through a leaf.
- Failure deletes disposable output, closes and discards spill state and keeps
  canonical integration state unchanged.

There is no fallback to FNV, a linear chain, a pointer table, a PLT call,
descriptor-only matching or runtime registration.

## Concurrency and memory ordering

Object parsing may run in parallel into private results. A candidate becomes
visible to finalization only after its complete bytes, symbols, requirements,
digests, relocation and fixed extent validate. One linker owner serializes the
final ordering, tree emission, registry digest, proof and ELF publication.

Startup validation runs after loader publication of immutable segments and
before Actor/Task admission. Runtime context validation uses acquire loads of
WorkerBinding, WorkerLocal, lifecycle, slot generation and typed Memory owner
state. It revalidates the complete identity before the first mutable access.

No atomic resides in registry, proof or dispatch Code. Existing Actor/Task
release/acquire lifecycle transitions remain the only execution authority.

## Resource limits

- Combined Actor/Task rows: 0 through 4,096.
- Per-leaf owned Code slice: 7 through 65,536 bytes.
- Aggregate aligned leaf section: at most 268,435,456 bytes.
- Canonical unpadded dispatcher slices: at most 94,230 bytes.
- Exact padded dispatcher section: at most 94,256 bytes.
- Linker-internal dispatcher rel32 sites: exactly `3*N+2`, at most 12,290.
- Leaf-row TOBJ `RelocRDataDisp32` records: exactly `N`, at most 4,096.
- Non-leaf serializable P68 RData sites: exactly nine — seven startup-verifier
  sites and one sealed-locator site in each validator.
- Permit-origin trampoline `RelocCallRel32` records: exactly four; scheduler
  caller records: exactly two; coordinator-to-startup-verifier record: one.
- Provider directory: exactly 128-byte header plus six 192-byte rows, 1,280
  bytes total; aggregate aligned provider Code is at most 393,216 bytes.
- Leaf directory: exactly 128-byte header plus `N` 192-byte rows, at most
  786,560 bytes.
- P68 runtime locator: exactly 768 logical bytes in one 4,096-byte sealed page;
  bytes 720..767 and 768..4095 are required zero.
- Nonserializable manifest-patched startup capabilities: exactly three; they
  never enter a TOBJ, cache, plugin or input collection.
- Runtime program-dispatch allocation: zero.
- Startup nodes and equality leaf targets decoded: at most 4,096 each.
- Startup hashed complete leaf byte ranges: at most 4,096.
- Compiler/linker symbol name: 1 through 65,535 bytes.
- Linker P68 resident working set: at most 16,777,216 bytes.
- Linker collision spill: at most 536,870,912 bytes.
- Streaming scratch buffer: exactly 65,536 bytes and included in the resident
  cap.

The linker uses one transaction-owned unnamed regular file created exactly as
`openat(private_dirfd,".",O_TMPFILE|O_RDWR|O_CLOEXEC,0600)` in a mode-0700
private, same-filesystem directory. Immediately and after every growth it
requires `fstat` regular-file type, `st_uid==geteuid()`,
`(st_mode&0777)==0600`, `st_nlink==0`, stable `(st_dev,st_ino)` and bounded
`st_size<=536870912`. It performs fd-relative I/O only, never calls `linkat`,
and has no named-file fallback. It records canonical preimages by offset and
length and compares equal digests byte-for-byte through the fixed scratch
buffer. If spill bytes become retained evidence, it completes `fdatasync`
before readback and hashes that readback; otherwise no durability claim is
made. Unsupported `O_TMPFILE`, short I/O, sync failure, metadata drift or
either cap crossing is `RESOURCE_LIMIT` before finalization. Runtime never
reads the spill fd; every exit closes it.

## Migration path

1. Implement TOBJ v8 RData, SymbolV8 and fixed requirement closure.
2. Implement FunctionContract v2 raw-digest extraction and exact leaf names.
3. Emit Code leaf/end pairs, the mandatory row prefix and RData candidates.
4. Emit bits 16 and 17 before object write and preserve them through LTO.
5. Implement P61 candidate parsing, fixed slices and collision-spill bounds.
6. Produce kind 31, then concrete shape rows, then complete P61 candidates.
7. Assign P61 IDs and final rows in the frozen key order.
8. Generate the ten CallABI role digests, six-role post-LTO permit, provider
   unit, exact trampolines/validators/fatal/startup verifier and all typed edge
   manifests with terminal object sentinels.
9. Emit both exact dispatcher slices, deterministically place leaves and
   verify their byte grammar, shadow depth and rel32 window in-linker.
10. Resolve retained provider/caller/leaf relocations, hash final Code plus
    complete manifests, emit provider and leaf directories, construct
    provider-bound plan v2 and exact 64-byte proof.
11. Join unchanged P61 registry, P68 plan v2 and other frozen inputs into
    TargetNoteV2.
12. Emit final `R-X` Code and `R--` registry/directories/proof plus the writable
    pre-admission locator page, with no aliases.
13. Implement startup reparse, bounded Code reconstruction, exact locator fill,
    self-zero hash, whole-page `mprotect(R--)`, alias proof and post-seal rehash
    before admission.
14. Remove every promotable FNV, linear or source-order dispatch path.
15. Replay D24, factory, kind-32, union, cache, LTO and release evidence.

No later step may be used as evidence for an omitted predecessor.

## Compatibility

Compatibility requires exact equality of target, P61 bytes, P68 tree grammar,
all ten CallABI digests, permit contract, runtime-locator layout, provider and
leaf directory/proof schemas, complete provider/caller/leaf Code and edge/
relocation hashes, plan-v2 domain, TargetNoteV2 and final Code reconstruction.
The following are stale and have no adapter:

- TOBJ v7;
- any P61 registry domain or empty digest other than the unchanged P61 values;
- FNV, source-order, linear, perfect-hash or indirect dispatch;
- one dispatcher with a kind parameter;
- a leaf without the exact row-reference prefix;
- a P61 candidate with incomplete SymbolV8 metadata;
- a mutable/scanned/RuntimeGlobal-only locator, caller bytes authenticated only
  by call relocation, a leaf that trusts a sidecar instead of carried exact
  `R10`, or any selected Code input whose GNU property mask is not exactly 2;
- RTM widened beyond its frozen two roles, a serialized P68 permit/provider,
  fewer or more than six provider rows, a nine-role CallABI set, plan v1 or a
  provider-independent v2 empty digest;
- target note v1, or a v2 note with a mismatched registry or plan digest; and
- any cache or report produced before an invalidating input change.

## Negative tests

Required tests include:

1. swap two valid equality leaf targets while leaving RData and note v2 intact;
2. retarget one equality edge to a same-CallABI leaf from another row;
3. remove, duplicate or add an equality leaf target;
4. route Actor to Task or Task to Actor;
5. use a single kind-tag dispatcher;
6. use a different even- or odd-interval pivot;
7. emit source-order or more than 13 comparisons;
8. emit a call/ret leaf stub, indirect call/jump, pointer table, PLT, IFUNC,
   veneer or thunk;
9. mutate one node opcode, immediate, branch or displacement;
10. use a short branch, padding byte or alternate emission order;
11. target a leaf whose first instruction references another row;
12. omit, duplicate or retarget the leaf's kind-7 relocation;
13. mutate every Code and RData SymbolV8 field independently;
14. overlap leaf or candidate slices or insert a symbol start inside;
15. pass nonzero opaque high u32, `0x0fff`, `0x2000` or row 4,097;
16. overflow row multiplication, addition, extent or rel32 arithmetic;
17. mismatch embedded row ID, kind, operation or row digest;
18. substitute slot kind, generation, lifecycle worker or Memory pair;
19. execute one Actor on two workers or with `%fs:32 != r15`;
20. restore a saved frame from the same Actor generation, a skipped generation,
   another slot or generation `0xffffffffffff`; publish one context field
   without the other; or apply the resume `+1` rule to cleanup/terminal redirect;
21. let Task return before complete candidate materialization;
22. propagate an unwind through a leaf or dispatcher;
23. remove requirement bit 16 or 17 before write or during LTO;
24. supply either bit with missing, duplicate or substituted kind rows;
25. serialize a candidate before its concrete shape-row digest exists;
26. use two same-signature functions with distinct canonical names;
27. inject equal key, symbol or logical digest with different preimages;
28. exhaust resident or spill caps and prove complete rollback;
29. mutate proof plan or registry half independently;
30. mutate the P61 registry domain or empty vector under P68;
31. reuse evidence after a Code, row, proof, note, input or tool change;
32. leave a dynamic relocation, GOT/PLT edge or unresolved patch in either
   dispatcher or leaf section;
33. place one leaf beyond byte 268,529,712 from the Actor dispatcher start;
34. enter a leaf or fatal target with non-SysV stack alignment;
35. omit SHSTK property bit 2 from a selected Code input or final image, set
   IBT bit 1, trust only a synthesized final note, add `ENDBR64` before the
   mandatory leaf `LEA`, unbalance CALL/RET depth or cross a pivot with RET;
36. mutate a relocation row's final section enum, target offset, original
   retained SymbolV8 preimage or Code/data CallABI zero rule;
37. remove, duplicate, retarget or address-escape any of the nine ordinary P68
   RData sites or serialize/substitute any of the three patched startup
   capabilities;
38. introduce a byte between dispatch and leaf sections or derive either
   dispatcher from an address source other than its exact trampoline call; and
39. mutate/rearm an old live incarnation, construct its replacement before
   CLOSED/cleanup/monitor-close/UNBOUND, reuse its slot generation or publish a
   replacement whose inherited ordinal, dispatch count or program identity
   differs from the committed supervisor replacement record;
40. substitute Actor/ticket base, extent, row bytes, map generation or any
   locator digest; alter locator bytes 688..719 during self-hashing; make any
   required-zero byte nonzero; skip whole-page sealing/rehash; create a writable
   alias; reopen, rebind or unmap the page before exit; or use RuntimeGlobal,
   TLS, a VMA scan or a second locator as authority;
41. mutate a pre- or post-relocation provider byte, hash only a call, swap one
   of the six role rows, change an edge-manifest tuple, add a seventh provider,
   omit `STARTUP_VERIFIER` or make an ordinary object define a reserved role;
42. enter a leaf with `current_actor != R10`, a wrong 896-byte ordinal, wrong
   192-byte ticket, non-ACTIVATION/CLAIMED control, stale owner/slot/activation
   generation, descriptor-tail corruption, mismatched ActorRef, offset-216
   ActorSlot ID or offset-52 ActivationDescriptor ID;
43. widen frozen two-role RTM v1, serialize/replay the post-LTO permit, construct
   it before complete LTO, consume it twice or admit it through an ordinary
   input/cache/plugin path;
44. omit, change, duplicate, symbolize, relocate, target or copy the terminal
   unowned `0xCC` sentinel from any generated P68 Code object;
45. use plan-v1 domain, omit the provider-directory digest from plan v2, reuse
   a v2 plan after provider-byte change or substitute a constant empty vector;
46. omit, duplicate or retarget any of the four permit-origin trampoline calls,
   two scheduler caller rows or one lifecycle-coordinator startup caller row;
47. retry a short/EINTR fatal write, issue two writes, change any of the exact
   38 diagnostic bytes, return after write failure or exit with a code other
   than 70; and
48. reuse P68 evidence after any producer, schema, ABI, runtime, toolchain,
   source-input or provider change, or promote evidence from a dirty worktree.

## Evidence gates

One clean-commit evidence component records:

- clean HEAD, branch and exact final ELF SHA-256;
- every input TOBJ SHA-256;
- P61 header/rows, unchanged registry digest and TargetNoteV2 bytes;
- sealed runtime-locator page/layout/content digest, six-row provider and leaf
  directory bytes, proof bytes and reconstructed provider-bound plan-v2
  encoding;
- every case digest and row-to-leaf equality `JE rel32` mapping;
- provider, trampoline, dispatcher and leaf-section start/end extents,
  pre-injection/final Code hashes, complete edge/relocation manifests and
  disassembly bytes;
- every leaf target, complete owned-byte digest, relocation manifest and
  resolved first-instruction row address;
- compiler, linker, runtime verifier, disassembler and consumer SHA-256;
- pinned toolchain, image and Action digests;
- segment/section flags, zero dynamic relocations and independent
  no-writable-alias/PLT/GOT/thunk evidence;
- selected-input/final GNU property mask exactly 2 and hardware shadow-depth
  trace for wrapper CALL, validator CALL/RET, dispatcher CALL, leaf RET and
  trampoline RET;
- link-order permutation results and all negative-fixture results; and
- exact commands, exit codes and raw-output digests.

An independent consumer reparses ELF, RData, locator, both directories, proof
and TargetNoteV2, disassembles every provider/caller and dispatcher slice,
follows each equality target, hashes every complete owned provider/caller/leaf
range, validates all edge and relocation manifests and
recomputes every digest. Producer verdict strings are never authority.

Any producer, FunctionContract, SymbolV8, requirement, kind 31, kind 32,
call-shape, P61 row, provider, caller, leaf, manifest, permit, locator,
directory, tree, proof, TargetNoteV2, linker, runtime verifier,
toolchain or input change invalidates this evidence and every transitive report.

## Rejected alternatives

- An indirect pointer table is rejected because it creates address-bearing
  mutable-alias and CFI attack surfaces.
- A perfect hash is rejected because it still needs indirect target selection
  or duplicated executable routing data and adds generator identity.
- A linear chain is rejected because its 4,096-comparison bound is avoidable.
- A per-row `sub/call/add/ret` stub is rejected because direct equality
  tail-branching preserves the specialized leaf's SysV entry stack, removes
  one redundant return edge and removes 14 bytes per row without weakening
  direct-target proof. Its exact remaining two-level CALL/RET chain is the
  selected SHSTK-compatible graph.
- Evidence-only binding is rejected because runtime cannot authenticate the
  mapping before admission.
- A P61 header field is rejected because it changes the frozen 128-byte layout.
- A single dispatcher is rejected because a kind tag becomes substitutable.
- Linker-selected pivots or compiler source order are rejected because they are
  not reproducible architecture.
- A sentinel Task/Actor error return is rejected because every i32 is a valid
  source Actor `Int`; invariant failure must not alias a program result.
- A runtime symbol table dependency is rejected because stripped production
  images must remain self-verifying.

## Residual risks and nonclaims

- SHA-256 collision impossibility is not claimed; full-preimage differences
  fail closed.
- Direct rel32 requires every selected leaf to be in signed 32-bit reach;
  an image outside that bound fails the link rather than growing a veneer.
- The contract does not claim implementation at baseline HEAD.
- Non-linux-x64 targets reject this ABI rather than adapt it.
- Startup disassembly proves the dispatch grammar and row mapping, not semantic
  correctness of arbitrary user code.

None of these risks delegates a technical choice to the user.

## Independent reviewer agent IDs

- `/root/actor_program_registry_architect`: primary P61 producer and ABI review.
- `/root/p61_registry_independent_redteam`: independent dispatch, DAG, evidence
  and adversarial review that found the P0 mapping gap.
- `/root/p65_program_dispatch_architect`: P68 decision materialization agent;
  initial author and not counted as an independent reviewer.
- `/root/p90_digest_cascade_third_repair`: P94 rearchitecture/integration author;
  not counted as an independent reviewer.
- `/root/p96_p75_fresh_security_review`: independent P75 dependency review
  that found the transitive P75/Kernel/P31 digest-cascade P0; not a P68 approval.
- `/root`: final integration and technical adjudication authority; this is an
  agent role, not a human signature.

## Provenance and source digests

Decision baseline is branch `main`, HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. Graphify report commit
`72d0c0f6` matched HEAD. The worktree was already dirty and included six
user-owned deleted `dumps/*` files. P68 did not restore or edit them.

Exact inspected SHA-256 values are:

- P61 decision:
  `9783bd05ebccb6167156c5b294db0307b53f3784bb91e128d17a44ab481caf64`.
- P61 independent red team:
  `6dd252c9dd0f3528a35ed49516d7f815c8641f9f597b6b18aa894f2c241cfe9d`.
- P61 primary architecture review:
  `b4c2151a3f744508fd619b76f35113c4a37920881a656d019e8a1796e4437758`.
- P59 decision:
  `07000d04b1f4021c3f7b08a9232ed0f99a7d03986e9e90eaa7ffd80b1b0886f3`.
- P61 product contract:
  `4e50c21439919f37c4afe8685fb837eb5b0fe25e9b2d01ec7d9f41f9de3f07a5`.
- Actor/Task entry ABI:
  `a59f69379201323178897ddfb36f148fdc0edb2cf5b2ec5c069dc36fad14685a`.
- Integrated Actor runtime:
  `e957fa0c2528ffb349eae82fe9afef794860d75d11acae4fa4d1b2ee02d88df8`.
- Actor runtime:
  `8019d25e8e5d64b0b852111c553a4ae78443b2f47cd67943484b988c563c43cf`.
- Memory language and CallABI:
  `6ca502f40fa4b8fadefb150ab83e7fff1fb074793e64dbd1c53fd64ef1482c6a`.
- FunctionContract producer:
  `0b190fa6754061ab72820a04d16ece04c25bc62cba3a25ae0bfb8a7d78f835ab`.
- Current FNV Actor dispatch source:
  `0397d1d1a8166a5d105f73fa3d1ea03f8c59cef43fb3cd8fbd9283618cd5bdd1`.
- Current TOBJ source:
  `b159050fc5955ef638a0e7aeae7bef71f621468d802503fa0dcf41fc5b432317`.
- Current linker source:
  `7a7079a477f2c6452b7ba8f3dd88e33eeae4bd3225bb6ad1d7c420d42b370693`.

The selected P75 dependency is the typed `SHSTK=1,IBT=0` contract. P96 found a
transitive P75/Kernel/P31 digest cascade after the earlier P92 handoff, so this
record deliberately does not freeze those moving full-file hashes. Their
repaired bytes must be rebound and independently reviewed before integrated
promotion; that evidence dependency does not reopen any P68 design choice.

Any authorized change to the source bytes above invalidates this snapshot and
requires re-review; it does not authorize a stale literal.

## Change-control rule

Any change to a symbol, signature, CallABI digest, leaf prefix, tree opcode,
pivot, emission order, comparison bound, proof byte, digest domain, context
predicate, candidate metadata, failure rule or resource cap requires a
successor decision, two independent internal reviews, complete golden and
negative vectors, a clean rebuild and full downstream digest replay.

Historical reports, generated templates and this decision's old SHA-256 are
not approval for changed bytes.
