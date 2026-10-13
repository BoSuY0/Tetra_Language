# Process-image lifetime and resource accounting successor V2

## Status and authority

This successor is unselected. It has no execution hookup.

The approved scope adds a separate process-image lifetime report, a fixed
resource policy and record, and genuine versioned native receiver/source
constructors. It does not change V1 RAM `Report`, `ValidateReport`,
`PlacementStatic`, `M2` or `NoEscape`. It does not convert an address return
or retained address into function NoEscape.

A report, digest, record, successful getter or shape check grants no runtime
permit. It does not prove writer exclusion, native RW sealing, join, drain,
no readers or reclaim authority. Those requirements remain separate.

## Accounting basis

The owner is `domain:process`. The span is actual constructor-owned image
NOBITS. Its static lifetime starts when the process image is loaded. It ends
only at process-image teardown. A normal-stack or Memory-child release must
never dynamically unmap this span or credit its bytes.

Logical bytes, physical bytes and zero tail are separate values. Count the
physical span once. Do not add the logical extent and tail as extra resources.
The reactor source owns logical 8423424 bytes, physical 8425472 bytes, a 2048-byte
zero tail and 4096-byte alignment.

Actual pointer flows remain explicit. The reactor returns its own BSS table
addresses and retains them in source Data offsets 96/104. Fixed consumers can keep these
addresses in registers or private scratch. These are real function escapes.
Their bounded process-image lifetime is the subject of this report.

## Separate report boundary

`ramcontract.ProcessImageLifetimeReportV2` is a descriptive shape. Its fixed
schema, target, source location and source index identify this separate report.
It can contain the exact physical/logical/tail geometry, final BSS offset and
virtual address, source and constructor identities, contract/policy identities,
final Code/ELF identities, and explicit finite use/lifetime proof digests and
flow records.

`ValidateProcessImageLifetimeReportShapeV2` checks canonical fields, arithmetic
and finite-flow syntax. It does not issue semantic validation. A caller-created
report, a digest or a detached shape cannot create a native root or an opaque
finalized candidate. No exported Validated flag, grade, NoEscape value, arbitrary
owner/domain or issuer field is part of this report.

Only the private concrete sibling finalizer can establish the semantic proof.
The specialized projection consumes that opaque finalized candidate. It cannot
accept a raw report or caller map as an alternative issuer. Its separate
`ProcessImageLifetimeReportV2()` accessor returns a detached report only after
the candidate verifies the exact source and final proof. V1 RAM output continues
to refuse while its own required function NoEscape proof is absent.

## Required semantic proof

Before the sibling can issue a report, it must verify all of the following:

- Recreate every input from the fixed authentic constructor. Bind whole source
  wire, sections, symbols, relocation/site tables and actual dependency closure.
- Break producer aliases before private placement. Bind the source location and
  reactor source wire to the actual captured BSS span.
- Check full canonical addresses, alignment, overflow and nonalias. Check the
  serialized ELF PT_LOAD/NOBITS geometry and every BSS relocation.
- Decode every final Code target. Audit all authorized changes and every
  unchanged byte. Bind the whole final Code and ELF digests.
- Enumerate every BSS address producer, consumer, return, source-Data retention,
  private-stack spill, read, write and indirect edge. Bind the inventory to the
  actual frozen source and final decoded Code.
- Check every actual syscall pointer argument, borrowed range and retained
  lifetime. Close every borrow before the static free boundary.
- Prove that the physical image span stays owned until process-image teardown.
  No dynamic unmap, release or fabricated credit can retire it.

An extra, unknown, indirect or unbound use causes refusal. A descriptive source
extent or section nonalias check alone is insufficient. A report does not
substitute for the independent child writer, parent reentry, no-borrow,
join/drain or native lifecycle proof.

## Fixed 192-byte resource record

The new record uses a distinct magic and version 4. All integers are little-endian
full u64 values. The source constructor places its own RData record at 64-byte
alignment. It accepts no caller row, address, digest, target list or policy.

| Offset | Bytes | Exact value or content |
| ---: | ---: | --- |
| 0 | 8 | magic `0x000034494d525441` |
| 8 | 8 | record version 4 |
| 16 | 8 | record extent 192 |
| 24 | 8 | ordinary source kind 2 |
| 32 | 8 | reactor ordinary index 11 |
| 40 | 8 | logical 8423424 |
| 48 | 8 | physical 8425472 |
| 56 | 8 | zero tail 2048 |
| 64 | 8 | image span alignment 4096 |
| 72 | 8 | image lifetime 1 |
| 80 | 32 | exact authentic reactor source-wire SHA-256 |
| 112 | 32 | approved NativeOrigin V2 contract digest |
| 144 | 32 | resource policy digest below |
| 176 | 16 | zero reserved bytes |

There is no M2, NoEscape, runtime permit, address or final-output hash field.
The policy digest binds the report contract transitively. The actual source SHA
must come from the genuine fixed constructor. The final sibling independently
compares the complete row to the source, BSS placement and canonical report proof.
No self-referential final hash or detached report is an issuer.

The predecessor version 3 row and its exact 75-byte static-M2 policy remain
available and unchanged. Its policy digest is
`3515d5754c7dcdcc06eac81ee48b67de23857c98c1d8da6776133dc7277d1a55`.
A version 3 receiver cannot silently consume this version 4 policy.

## Fixed native receiver and source split

Shared constants and exact preimages live in
`compiler/internal/runtimeabi/runtime_process_image_lifetime_report_successor_v2.go`.
The report module and shape validator do not depend on linker. Memory and the
resource source depend on runtimeabi; no higher-package import is required.

The genuine Memory process-image constructor changes only the resource-dependent
reclaim operation to
`__memrt_kernel_normal_stack_reclaim_clone_owner_process_image_candidate_v3`.
Its actual resource CALL targets
`__rtm_actor_runtime_process_image_resource_get_v4` and records the return
`__memrt_actor_runtime_process_image_resource_get_return_candidate_v3`.
The five other operations, ledger 256, output 64, root slot, source layouts and
full-generation predicates remain exact. The V2 constructor and complete old
wire remain unchanged. Both reader and reclaim BUSY fences remain.

The genuine reactor process-image constructor selects that one new reclaim
callee through its private closed emitter variant. It preserves the real
`__tetra_actor_reactor_stack_reclaim_return_v3`, Data 2112, BSS geometry and
all phase/syscall predicates. Its predecessor V3 wire remains exact. A linker
alias, copied/restamped body or post-auth target rewrite is forbidden.

The canonical bundle/root select the genuine new source, receiver and reactor
constructors. Ordinary indexes 0..15 and all four trusted roles remain fixed.
Maintenance 15 is unchanged. The 18 public Memory names, public domains, selected
registries, V1 transforms and P68 remain unchanged.

## Exact report-contract preimage

This block is UTF-8 with LF line endings and one final LF. It is
1315 bytes. Its SHA-256 is
`cac1a660dafcefd527740955fa4d4cb0755509dca69dc66c546929c5118fbf26`.

```text
schema=tetra.runtime-process-image.lifetime-report.successor.v2
target=linux-x64
selection=unselected
v1=Report,ValidateReport,Static,M2,NoEscape-preserved
owner=domain:process
allocation=actual-constructor-owned-image-NOBITS
extent=logical,physical,zero-tail-distinct-no-double-count
source=whole-fixed-constructor-wire,sections,symbols,relocations,sites-and-closure
placement=actual-final-owned-span,checked-canonical-u64,alignment-and-nonalias
final=whole-Code,whole-ELF,decoded-targets-and-all-unchanged-bytes-audited
pointer_flows=real-address-returns,source-Data-retention,finite-owned-consumers,private-stack-spills
uses=all-producers,consumers,returns,stores,reads,indirect-edges-and-syscall-pointer-borrows
borrow=actual-ABI-range-and-retained-lifetime-closed-before-static-free
lifetime=process-image-load-until-process-image-teardown
free=process-image-teardown-only
dynamic_credit=none
function_NoEscape=unclaimed-real-escapes-preserved
grade=none
shape=descriptive-not-semantic-proof
semantic_issuer=private-concrete-finalization-from-replayed-sources-and-final-output
unknown_use=refuse
runtime_permission=none
writer_exclusion=separate-unproved-by-report
join,drain,sealing,no_readers=separate-unproved-by-report
roles,syscalls,public_domains=unchanged
native_hookup=absent
reclaim_permission=absent
```

## Exact resource-policy preimage

This block is UTF-8 with LF line endings and one final LF. It is
911 bytes. Its SHA-256 is
`41ce3a5fa8fc7b39922de1eb127020a961b6e36a453aa4e480b93ef23813458f`.

```text
schema=tetra.runtime-process-image.resource-policy.successor.v2
report_contract=sha256:cac1a660dafcefd527740955fa4d4cb0755509dca69dc66c546929c5118fbf26
owner=domain:process
placement=owned-process-image-NOBITS
lifetime=process-image-load-to-process-image-teardown
function_escapes=declared-address-returns-and-source-Data-retention
function_NoEscape=unclaimed
grade=none
source=authentic-ordinary11-reactor-whole-wire
use_proof=private-final-source-closed-pointer-and-borrow-inventory
logical_bytes=8423424
physical_bytes=8425472
zero_tail_bytes=2048
alignment=4096
credit=none
record_magic=000034494d525441
record_version=4
record_bytes=192
record_digests=source-wire,native-origin-contract,resource-policy
native_origin_contract=sha256:6ae06ffe9e5656df432392d5a2933949d89bfc3214b4f95a4eacdfbefeb5f2f5
row=accounting-input-not-runtime-permit
missing_proof=refuse
native_hookup=absent
reclaim_permission=absent
```

## Validation and fences

Focused tests must retain old full wires and V1 RAM semantics. They must reject
wrong record/version/policy/source/placement, overlaps, extra or unknown flows,
Code/ELF/use drift, planned/unbound semantic reports and physical/logical/tail
double counting. Constructor tests are not emitted native execution proof.

This successor does not arm any getter, reader or reclaim path. Successful
report or constructor tests do not remove missing role, syscall/filter,
writer-exclusion, join/drain, no-reader, sealing, terminal or admission fences.
