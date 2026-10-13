# Joined reactor shadow reclaim candidate V2

Status: unapplied, unreviewed and untested draft. This successor is unselected.
It preserves every V1 contract, provider, registry, selector and P68 guard.
The user approved a separate exact-old-range MAP_FIXED_NOREPLACE successor
after authenticated join. That approval does not prove its producers, grant
activation, or change the frozen control-flow security profile.

## First slice and evidence boundary

This slice contains one document, pure runtimeabi content checks and pure
contract tests. It contains no native constructor, join issuer, syscall,
publisher, debit operation or authority conversion. Successful content
validation, matching copies, a model trace, hashes or a zero TID word cannot
authorize native work. Validation APIs include "Content" in their names.

The closed scope is the mandatory reactor: class REACTOR, WorkerShadow row 64,
PhysicalID 0, WorkerLocal 0 and FS 0, retained main owner PhysicalID 1.
CPU, blocking, main and Actor/Task shadow substitutions are outside this slice.
Do not invent CPU memrt TLS detach or its DETACHED CAS for the reactor.

The candidate's 256-byte observation is a retrospective comparison record.
It is not KernelThreadStartV1, a live ledger ABI or a pre-clone record claiming
to know the future child TID. Its opaque protected-ledger range is at least
320 bytes, 64-aligned and a multiple of 64 bytes. The first 256 bytes retain
the observation; the distinct aligned four-byte TID cells lie after that
prefix. The actual native layout and producer are not implemented here.

## Required future native origins

1. Issue a unique, nonzero, full-width attempt before RuntimeGlobal READY.
   Authenticate the real Memory root and retained owner. Retain root, owner,
   worker, activation, context and attempt generations independently. Reject
   wrap, reuse, high-word loss or substitution. The existing READY-gated
   normal-stack generation V2 probe remains unchanged and cannot issue this
   clone attempt.
2. Use the real Memory normal-stack producer and authentic charge receipts.
   Retain its exact mapping, full activation generation and private ownership.
   Reserve shadow usable and guard budget before clone. Normal charge already
   includes its guards; never charge those guards twice.
3. Arm protected clone state before the sole manifested clone3 site. Only
   proved never-armed or genuine negative-return clone can use abort cleanup.
   Zero is the child branch. Ambiguous or possibly started clone cannot use
   V1 pre-clone abort.
4. Before the first reachable CALL or READY, the actual child must execute
   and branch on RDSSP geometry, exact SHSTK STATUS, both expected EPERM
   mutation-lock probes, required r15/FS and its raw gettid result. Derive
   the old shadow base from the observed SSP and exact class size. Bind the
   complete start/row/generation tuple and publish ACTIVE_NO_TOKEN only after
   all checks. A Go observation validator or byte-identical V1 template does
   not prove those comparisons executed.
5. Resolve the protected old range into immutable numeric policy sources
   before READY. Every inherited ancestor must already admit the exact
   terminal-only exception. Install the common TSYNC successor while trees
   are identical, verify its zero result and each tree, then install/read back
   role children and acknowledgements before READY. A later child cannot
   widen an ancestor denial. Keep all other growth and clone sites closed.
   Bind mmap syscall 9 and munmap syscall 11 to their exact saved post-SYSCALL
   RIPs and all arguments. Opcode address alone is wrong. Classic BPF cannot
   read the lifecycle ledger: final-Code CFG, protected ownership and exact
   store/source proofs must prevent a pre-join or foreign-owner invocation.
   No hand-authored selected filter or runtime policy-DAG compiler is added.
6. Retain actual reactor descriptor, completion, pin and FD drain origins.
   Authenticate positive parent clone result, child gettid/READY publication,
   parent/child TID cells, immutable first-child source and all generations.
   Keep cells allocated and forbid non-kernel clear or reuse after arming.
   Perform the real bounded shared-futex acquire-join. Spurious wake, EINTR
   and EAGAIN only recheck; an already exited child need not sleep successfully.
   Missing READY, initial zero, copied observations and a wait boolean are
   insufficient. Keep the full same-image join/drain origin until terminal.
7. Claim one reservation attempt after authenticated join. Protect the exact
   old range and all competing address-space writers until matching release.
   Only the exact successful mmap result creates reservation ownership.
   Recheck that ownership, identity and phase immediately before munmap.
8. After reservation release, use a new authenticated tokenless terminal
   publisher. Do not create, read or restore a token in the old range. Scrub
   range, SSP, token and context payload; retain worker/physical identity and
   publish CLOSED last. Retain the old tuple in the evidence ledger. This
   does not change V1 ACTIVE_NO_TOKEN/CLOSING transitions or validate a live
   active row with a fabricated hardware SSP.
9. Release the exact separately owned guarded normal mapping only after join.
   After both physical releases and all receipts pass, debit each charge once.
   Retain charges and failure evidence on partial success. A failed attempt
   cannot retry, issue success receipts/groups or later become successful.
10. Whole-mapping terminal proof still needs all 69 WorkerShadow rows and
    8,192 bytes, used CLOSED identities, inactive FREE rows, zero payload/tail,
    frozen content and the later single-unmap/charge/group transaction.
    This one-row record proves none of that, nor the six Actor/Task terminals.

## Wire and geometry

All integers are little-endian. The first four uint32 values are ABI 2,
byte extent 256, class 2 and row 64. They are followed by these uint64 values
in the stated order:

1. RootGeneration, OwnerGeneration, WorkerGeneration, ActivationGeneration,
   ContextGeneration, AttemptGeneration.
2. OwnerPhysicalID, ChildPhysicalID, OwnerTID, ChildTID.
3. ParentTIDCell, ChildTIDCell.
4. NormalMappingBase, NormalMappingExtent, NormalUsableBase, NormalUsableExtent.
5. OldShadowBase, OldShadowExtent, ShadowRowsBase, ShadowRowsExtent.
6. LedgerBase, LedgerExtent, InitialSSP, ProcessDomain, AllocatorAuthority.
7. MmapPostSyscallRIP, MunmapPostSyscallRIP.
8. Three zero reserved uint64 words at offsets 232, 240 and 248.

Generations are independent nonzero uint64 values. Content checks preserve
all bits and do not advance counters; future native issuers must prevent wrap.
Owner and child TIDs are distinct positive signed-32-bit values. The exact
Memory pair is the existing process-root domain and allocator authority.
Numerical equality to that pair is not authentic Memory initialization.

Normal usable and shadow extents are each 262,144 bytes. Normal mapping is
270,336 bytes with one 4 KiB guard on each side. Initial SSP is the exact
shadow end. Shadow base is page-aligned and at least 4 GiB. WorkerShadow
metadata is 8,192 bytes, page-aligned. Normal mapping, old shadow, metadata and
ledger ranges cannot overlap or overflow. Site addresses are distinct,
nonzero and outside those writable ranges; this does not prove executable
mapping permissions or actual final-Code origin. Guard-gap and all other-row
nonalias proof remain mandatory in the native producer.

The exact reservation observation is:
syscall=9, RIP=MmapPostSyscallRIP, address=OldShadowBase, length=262144,
protection=0, flags=0x100022, fd=all-ones uint64, offset=0.
Its result must equal OldShadowBase exactly. EEXIST, ENOMEM, any other error
or another returned address fails closed. Do not unmap a guessed or unknown
range, retry or use MAP_FIXED. Release is syscall=11 at its distinct saved
post-SYSCALL RIP, the same base/extent and result zero. A bare successful
munmap does not establish reservation ownership.

The probe excludes the kernel shadow guard gap and both normal guards.
Per-reactor arithmetic is 524,288 usable + 8,192 normal guards + 4,096 shadow
guard = 536,576 virtual bytes, excluding separately governed metadata.
These are contract quantities, not an observed allocation or debit.

## Trace shape and failure

The pure trace checker accepts only a complete success, abort or failure
shape. It never reads live memory or interprets a supplied phase as an
observation. Success orders:

pre-READY issuance -> normal prepared -> shadow budget reserved -> clone
armed -> child started -> first-child checks -> filters sealed -> READY ->
real drain -> authenticated join -> reservation claim -> reservation held ->
reservation released -> shadow row closed -> normal released -> receipts
checked -> debit -> closed.

An abort branch is allowed before arming, or after the separate genuine
negative-clone phase. It must then record cleanup receipts before abort debit
and final ABORTED. A started child cannot take that branch. FAILED is a sink.
No skip, replay, unknown phase, early debit, retry or terminal continuation
passes. Once debit is recorded, only its terminal publication is allowed.
This checks one submitted trace; only a future protected one-shot producer
can prevent cross-call replay or establish that any phase actually occurred.

## Validation and later work

The proposed tests use only values, byte arrays and slices. They test wire
strictness, geometry/alias refusal, full-width identity equality, exact syscall
tuples, trace order and sinks, tokenless row content and preserved V1 refusal.
No test creates a mapping, file, provider, executable or native process.

This draft has not been applied, compiled, formatted, tested or independently
reviewed. Next apply only after the current source-bound pipeline ends and
root grants exclusive application. Then review these three exact files before
any separately granted focused tests. Native execkernel, memrt and trustedunits
producers belong to later disjoint slices. Native source/origin verification,
current-source provider and executing-image evidence, byte-bound patched
kernel, two CET machines and the negative pre-CET machine remain open.
