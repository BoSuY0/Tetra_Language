# RTM native-origin binding successor v2

## Status and scope

`NativeOriginBindingContractV2` defines a separate, unselected transformation
for the fixed Actor/Task Memory native candidate v3. It does not change RTM v1,
select a runtime, or permit native admission. The selected/public RTM v1 bytes,
APIs, manifests, field grants, and denial paths remain unchanged.

RTM v1 permits only its declared ordinary relocations and privileged sites
after authentication. Its trusted Code cannot acquire an extra native-origin
patch under v1. This successor makes the finite additional transformation
explicit. An RTM-v1-schema manifest is component data in the successor root;
it is not sufficient successor authority.

The transformation binds actual same-image Code and Data origins needed by
the retained native entry, Coordinator witness, Memory receiver guards, and
Kernel/source calls. It grants no new lifecycle field, syscall, physical-thread
role, terminal receipt, native immutable seal, or callback route.

## Fixed contract digest

The contract digest is SHA-256 of the following exact UTF-8 bytes. Each line
ends with LF, including the last line. There is no BOM, CR, or trailing space.
The preimage is 845 bytes. Its digest is
`6ae06ffe9e5656df432392d5a2933949d89bfc3214b4f95a4eacdfbefeb5f2f5`.

```text
schema=tetra.runtime-object.native-origin-binding.successor.v2
target=linux-x64
transform_version=2
selection=unselected
v1=preserved-component-not-successor-authority
inputs=fixed-replayed-constructors-only
origin_table=finite-constructor-owned-no-caller-rows
patch_kinds=movabs-u64,lea-riprel-i32,call-rel32-i32
target_kinds=actual-entry-call-continuation,source-call-continuation,source-code-symbol,source-data-symbol
placeholders=zero
patches=once-private-output
overlap=forbidden-with-origin-ordinary-and-rtm-sites
arithmetic=checked-full-u64-and-signed-i32
call_origin=recorded-e8-and-exact-decoded-final-target
source_identity=full-wire-sections-table-declaration-sites-and-closure
final_code=all-changes-audited-all-other-bytes-identical
roles=unchanged
syscalls=unchanged
rw_data=not-native-sealed
missing_proof=refuse
admission=absent
```

The constructor-derived site inventory and source identities have separate
digests. They are not part of the fixed contract-digest preimage. The opaque
successor root binds both those digests and this contract digest before any
role permit or native-origin binding can be used.

## Source ownership and root

The root constructor accepts only the opaque canonical native candidate and
its checked repository source root. It regenerates the full source closure and
every fixed native constructor. It accepts no caller manifest, trusted unit,
site list, target map, frame, generation, file descriptor, or provenance flag.

The root binds, in canonical order:

- the contract schema, target, transform version, and fixed contract digest;
- the exact four-role RTM component manifest, declarations, sites, and unit
  wire/section/table/ordinary-relocation identities;
- the original full Memory input used for the existing exclusion and public
  requirements, distinct from the actual successor provider;
- the authentic source-object wires and the separate unbound placement wires;
- the exact approved successor identity and child-binding catalogs;
- the complete finite native-origin site and target inventory;
- the actual producer/linker source closure and pinned Go distribution identity.

Every detached accessor must first reject producer replay or root drift. Root
verification regenerates and compares these values. A digest supplied by
a caller, a symbol spelling, a module/role label, or a byte-identical ordinary
TOBJ cannot issue origin authority. Detached copies remain ordinary source
views. No copy contains a permit or an admission capability.

The actual Memory producer remains the provider role. Only its authentic
Memory fragment sites can retain the existing provider-only class12 access.
The witness remains the Coordinator role and reads protected authority fields
through exact existing class3 tuples. The authentic ordinary Kernel constructor
continues to own RuntimeGlobal and retained-main Data. The provider cannot
duplicate that Data or declare a nonlocal object as `LOCAL_SAME_UNIT`.

All existing RTM field, target, section, profile, and role restrictions still
apply. Moving bytes into a unit does not grant them a new semantic role or a
new syscall permission. Missing protected authority remains a refusal.

## Finite native-origin sites

`NativeOriginLocationV3` identifies one of the four canonical trusted role
slots or one fixed ordinary object index. It does not identify an arbitrary
symbol namespace. Each location is bound to its exact constructor and wire.

`NativeOriginSiteV3` is a constructor-derived record with these fields:

```text
Source
InstructionOffset
PatchOffset
PatchKind
InstructionTemplate
TargetKind
Target
TargetSymbol
TargetAddend
EntryContinuation
ContinuationCallOffset
Callee
CalleeSymbol
```

The private inventory producer constructs every record from an actual emitted
instruction, ordinary relocation, or dedicated zero-default gate. A caller
cannot append or alter the table. Returned descriptor copies are not permits.
The inventory is finite, canonical, and replay-equal. There is no generic
absolute-address target, raw authority address, or fallback name lookup.

Patch kinds are closed:

| ID | Kind | Field |
| ---: | --- | --- |
| 1 | `movabs-u64` | the exact eight-byte immediate of a recorded MOVABS |
| 2 | `lea-riprel-i32` | the exact four-byte displacement of a recorded RIP LEA |
| 3 | `call-rel32-i32` | the exact four-byte displacement of a recorded E8 |

The exact opcode, register encoding, instruction length, and zero field are in
`InstructionTemplate`. Each template must equal the constructor bytes before
binding. The field must be wholly inside that single instruction. The field
must not overlap another native-origin field, an ordinary relocation, or an
RTM privileged site. A nonzero, duplicate, missing, extra, moved, or partially
overlapping field refuses the transformation.

Target kinds are also closed:

| ID | Kind | Required origin |
| ---: | --- | --- |
| 1 | actual-entry call continuation | the recorded CALL in the genuine retained entry |
| 2 | source call continuation | the recorded CALL in an exact canonical source object |
| 3 | source Code symbol | an exact constructor-owned Code symbol |
| 4 | source Data symbol | an exact constructor-owned Data symbol and extent |

For a Code or Data target, its object, section, symbol, offset, extent, contract,
and CallABI where applicable must agree with the authenticated source. There
is no import, weak alias, callback, GOT/PLT, user-main, or duplicate target.
Unused record fields must be canonical zero/empty values.

For a source-call continuation, `ContinuationCallOffset` is the constructor's
E8 displacement offset. The continuation is exactly that offset plus four.
The exact expected callee is recorded separately. Both the original source
instruction and the decoded final CALL must reach that exact callee. A label
after an unrelated CALL is not sufficient origin.

Actual-entry continuations use only this closed enum:

| ID | Entry CALL |
| ---: | --- |
| 1 | real Coordinator enter |
| 2 | native Actor bridge |
| 3 | retained-main capture |
| 4 | six-child initializer |
| 5 | retained-main child binder |

Only the linker-owned actual emitter can resolve that enum. It derives each
offset from source construction, never from a byte search or a caller list.
It verifies the final E8 opcode, displacement, continuation, and exact callee.

## Genuine main attach and entry phases

Enter1, Bridge2 and Capture3 run before main attach. Capture authenticates the
actual inherited FS value against frame24, frame40 remains zero, R15 remains
zero, and the canonical main binding is RESERVED1. Its existing preattach
witness getter remains a separate, exactly gated entry.

The candidate's source constructor redirects the predecessor's recorded
Actor denial to capture, then jumps to that denial's exact fallthrough. This
runs the unchanged genuine `CURRENT_MAIN` worker attach. The existing source
installs R15 as its canonical main WorkerLocal, stores the returned TLS base
in frame40, reads back FS, and publishes binding1->2->3->4. It does not inject
an ACTIVE word, FS value, worker count, or generation.

At the predecessor's exact recorded Kernel-init instruction, the successor
constructor replaces E8 with E9 and derives its private target by construction.
This source change is neither an ordinary V1 relocation nor a late native-
origin patch. It creates no CALL return that could be discarded while SHSTK
is enabled. The final adapter must exclude this field from external Kernel-
init binding, authenticate the new source bytes, decode both phase edges,
and compare every other predecessor byte.

Children4 and Bind5 run after this real attach and before Kernel init or READY.
The retained frame is 1152 bytes, aligned to64. The process pair is at0/8,
prior FS at24, real TLS at40, main PID at48 and RuntimeGlobal at568. The
bootstrap binding/local/Global pointers at128/136/144 must equal their exact
source-owned addresses. An attached consumer first authenticates its saved
RIP, E8 target and stack-derived frame. Before pointer reads, it proves the
exact final Kernel Global Data origin. It derives binding and local addresses
from the fixed RuntimeGlobal arena offsets, not from caller pointers.

The attached predicate requires raw FS=frame40!=0, FS:self0=TLS, workerId16=1,
domain24=frame0, and local32=R15=canonical mainLocal. Binding must have schema1,
bytes192, state4, kind1, physicalId1, actual KernelHandle, TLS40=frame40,
local56=mainLocal and domain64=frame0. MainLocal must have its exact self0,
Global8, binding16, physicalId24 and domain88. Allocator and route checks are
opaque equalities to FS:8 and FS:368. Kernel consumers must not decode or copy
the Memory TLS control at56. The unchanged Memory service authenticates its
own ACTIVE state and complete generations. The Coordinator's existing class3
fields revalidate the full live RTM tuple. Kernel Global state0 remains COLD.

The attached binder uses a distinct zero-default witness getter gate. It
cannot use the preattach capture gate. The Deadline-owner getter has its own
attached184-byte stack contract. Both use the authentic attached predicate
and recheck the live tuple and publication. A partially bound gate cannot
cross these phases. Reactor child preCALL FS/R15-zero checks stay separate
from the attached parent predicate.

Retained capture publishes2. After genuine child initialization, the parent
finalizes source06, publishes mark06 and performs the sole Memory commit.
Only then can the mapping-reader bind consume child mappings, while the
retained phase is still2. After the coordinator returns, retained bind can
publish4. No six-child mapping borrow occurs before commit.

The candidate uses the existing entry emitter's sysExit parameter231 at both
of its existing exit sites; fatal status remains70. Selected callers continue
to pass60 and their bytes remain unchanged. The candidate audits both exact
syscall sites and preserves an unconditional pre-admission failure fence.
Process-wide exit prevents possible clone siblings from continuing. It proves
no join, drain, safe unmap, Memory detach, shutdown success or cleanup receipt.
The inherited Kernel READY, user main and shutdown path remain unreachable.

## Two-stage private transformation

The stages use independent private buffers and one-use states.

The candidate-only `linker/actornative` sibling imports the concrete canonical
bundle and root. The parent linker and linkcore do not import that sibling,
buildruntime, or runtimeobjecttrustgen. This keeps the existing Memory tests
and producer dependency direction unchanged. The parent exposes only a noarg
opaque actual-entry source with replayed detached facts. Those facts grant no
final authority.

The lower ordinary placement helper accepts only ordinary object/profile data,
the compiler-pinned original full Memory input, and an inert reservation size.
It excludes that full Memory body and reserves exactly its 18 public names.
It does not accept a trusted unit, manifest, gate, map, or role permit. Its
successful output is still untrusted, provisional placement data. It cannot
be consumed by a selected V1 plan. The sibling must reconstruct every input
from the concrete root and compare complete placement, unresolved references,
zero fields and output bytes. All unrelated duplicates and unresolved symbols
remain errors. Private-root loads refuse until a separate finite authentic
constructor transform is reviewed.

1. Verify the opaque root by replay and compare every source identity.
2. Create the sibling-owned private successor invocation. Consume each exact
   same-profile provider/Coordinator permit once. Use the existing complete
   `VerifyPreinjectionV1` component verifier after the sole producer-alias
   break. The component verifier alone does not issue a successor permit.
3. Place the two exact trusted units once. Resolve only their remaining legal
   RTM component ordinary relocations and existing privileged fields.
4. Keep every additional native-origin field zero. This provisional/unbound
   stage has no final-origin or admission capability. Detached views cannot
   become a selected or admitted runtime.
5. The linker-owned adapter emits the actual retained native entry. The real
   predecessor emitter constructs its 1,152-byte, 64-aligned frame, native
   CPU/SHSTK checks, PID/TID/FS observations, lifecycle enter, and owner bootstrap.
6. Replay the finite site table and exact placement. Bind every native-origin
   field once in the private final output, using only the recorded source and
   entry positions.
7. Independently decode every patched instruction and its exact final target.
   Check all changed bytes against the permitted transformations. Require all
   other Code/RData/Data bytes to equal their expected pre-runtime images.
8. Authenticate the complete final Code after every binding. Close the private
   successor state only after the complete audit succeeds.

A missing field or any failed stage revokes the attempt. It cannot be retried
with the same permit, placement, or partially transformed output. A copied
record or boolean cannot reopen the state.

For RIP-relative fields, use `target - (patch_address + 4)` with checked full
address arithmetic and a signed 32-bit result. For MOVABS, write the exact
checked full 64-bit target. Verify the decoded target after writing. No
truncation, unchecked addend, second `-4`, or already-patched field is allowed.

The final successor origin must bind the actual entry bytes, all placed source
extents, their final locations, every changed field, the final Code digest,
and this run's closed private root/permit state. An old V1 or P68 origin made
before the additional transformation is stale and cannot authenticate it.

## Ordinary Kernel NOBITS placement

Ordinary BSS remains the authentic Kernel constructor's NOBITS section. It is
not moved into a trusted provider, renamed Data, or a new native target kind.
The private lower ledger captures its actual `object.bssBase`, physical size,
alignment, complete relocation set and source wire during ordinary placement.

The separate candidate ELF layout preserves every V1 file-backed and protected
lifecycle-page offset. It carves ordinary BSS after the protected plan page.
Checked arithmetic, page alignment, complete interval bounds and unique
nonalias ownership are required. Each authentic unnamed `RelocBSSDisp32` LEA
must decode to its captured owner base plus its checked constructor addend.
All other bytes and all segment permissions stay unchanged.

The reactor owns 8,425,472 physical bytes at 4096 alignment. Its fixed logical
tables occupy 8,423,424 bytes. The full 2048-byte rounded tail is zero-owned.
The RW segment's file extent stops before protected NOBITS; its memory extent
includes the complete protected pages and ordinary owned BSS. The ELF load
zero-fill covers all gaps, source extents and rounded tails. A source-plan row
cannot substitute for the final Code, section, decoded-target and ELF audit.
The numeric candidate helper accepts only4096 alignment and complete page-
multiple owned sizes. Before any virtual-address sum, it bounds the full end
inside both the host integer range and the lower canonical x64 address range.

## Witness and live authority boundary

The Coordinator witness is the authentic 128-byte, 64-aligned own Data record.
Its publication is a runtime observation, not an immutable native seal. Its
incoming Code gates remain zero until the private successor transformation.

Enter must validate actual saved RIP, the preceding E8 target, actual retained
frame address/alignment, and its real operation before provider work. The live
getter must validate its exact recorded capture/bind CALL and actual native
stack geometry before witness/frame reads. It rechecks actual PID/TID and the
full protected control/root-generation/MainTID/KernelHandle values through
existing class3 sites, then rechecks ACTIVE and publication.

Kernel capture/bind must independently check their actual retained frame,
process pair, native observations, owned tuples, and live witness. The getter's
returned RW pointer can change after a read. Returning it does not exclude
concurrent mutation, aliases, or a later QUIESCING transition. The complete
native image must still prove writer ownership, race boundaries, consumer
revalidation, and all required terminal/physical-role conditions.

## Refusal and required evidence

Before commit, reactor FD creation can use only Kernel-owned Data/BSS, charged
stack, or entry-owned WorkerShadow. It cannot borrow a six-child Memory mapping.
The parent must finalize source06, publish mark06, and perform the sole commit
before the genuine mapping-reader bind. There is no inferred borrow exception.

The candidate retains an unconditional fatal fence before unproved Kernel
READY, user main and inherited shutdown. Its genuine Memory main attach does
not publish six-child admission or terminal success. Those require the actual
remaining runtime closure.

Every missing producer, role witness, origin gate, protected field, actual
reactor/FD/start authority, syscall phase/IP/argument proof, join/drain receipt,
or final target check remains a refusal. Constructor replay, preimage hashing,
and an isolated native guard fixture do not prove those conditions.

Before any execution or integration, independent review must verify source
ownership, table completeness, exact templates, role/permit state consumption,
buffer alias separation, arithmetic, final targets, all unchanged bytes,
whole-final-Code authentication, and preservation of selected V1 denial.
Focused tests must cover substitutions, detached-copy mutation, zero/missing
gates, moved/wrong E8 targets, overlap, overflow, reuse, partial transformation,
and stale-final-origin rejection. Genuine native positive evidence must use the
actual retained entry and issued lifecycle constructor; it cannot inject a
frame, ACTIVE word, generation, initialized FD, or provenance flag.

This contract permits only the explicit unselected successor work. It does not
permit selection, activation, publication, or a full native/admission claim.
