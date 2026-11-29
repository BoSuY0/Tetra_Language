# Throwing memory forms successor v12

## Predecessors and scope

This version extends `owned_string_aggregate_successor_v10.md`,
`../../plans/2026-10-14-guarded-heap-sum-frames-v10c.md`,
`../ownership_v1.md`, `memory_core_v2.md`, and
`../../contracts/memory/memrt-lifecycle-binding.v1.json`.

The construction requires the selected explicit V2 checker fact on linux-x64.
The approved default selector can select the same route. This version changes
no frontend field, value layout, provider ABI, release ABI, or allocation rule.
It adds no allocator or compiler performance work.

## Throwing heap sum frames

A private synchronous function can build a flat heap enum while a later payload
producer can throw. The compiler stages each owned leaf in source order as a
typed private local. Each local uses the ordinary owner checker and release
plan. The enum commits only after all leaves exist. If a later producer throws,
normal error-edge cleanup releases each earlier local exactly once.

A direct enum replacement also stages the complete new enum as a separate
owner. The old enum remains live until the new value succeeds. The commit then
uses the predecessor guarded-replacement proof to release the old payload and
transfer each new leaf.

The same leaf staging supports construction and replacement of an optional
flat struct with at least two direct owned String or heap-slice fields. For a
replacement, the compiler first creates separate leaf owners and then creates
a complete optional temporary. The old optional root remains live until this
temporary exists. The existing guarded replacement proof then retires the old
root and moves the complete new root.

One direct nested struct tree is also supported inside an enum constructor.
Every nested owner must be a direct String or heap-slice leaf. Every struct
must be constructed at the use site, with each field present exactly once.
Nested optional or enum owners retain the release boundary.

Each admitted producer is a checked local synchronous call with an exact owned
result. Its arguments are read-only. Its parameters are not consume or inout.
Its error contains no release, region, or pointer authority. Non-owner siblings
must be read-only. Ordinary descriptor, lifecycle, transfer, PLIR, and lowering
validation still apply after staging.

## Throwing owner rvalue anchors

A direct throwing String or heap-slice result can be passed to one private,
synchronous scalar consume call. The compiler gives the result a typed private
local before the consume call. The throwing call writes that local only on its
success edge. The consume call then receives the local's authority. A throw
creates no caller owner, and ordinary producer cleanup remains responsible for
any owner created inside the producer.

A direct catch expression can also initialize one owned String. The success
call and every exhaustive error arm must create a fresh String from read-only
arguments. The compiler's private catch result local is the shared owner slot.
Guards and borrowed or preexisting arm values remain refused.

## Throwing whole-root results

A direct `try` can now receive two guarded whole-root layout families. The
first is a flat enum whose nonempty variants contain at least two direct owner
leaves. The second is an optional value whose payload is one String or heap slice, or a
flat struct with at least two direct String or heap-slice fields. The producer
must be local, synchronous, non-generic, and free of owned inputs. Its
payloadless error must occupy one value slot.

The checked result descriptor remains the only whole-root authority. PLIR
requires one direct throwing call, one root birth, exact ancestry for every
possible leaf, and separate success and propagation edges. The linux-x64 call
ABI transports every result value slot and one authority token per leaf.
Lowering stores those slots only on the success edge. The error edge cannot
write the destination root or any destination token. Constructor returns and
optional injection reuse the source leaves' existing tokens; they mint none.

## Nested String reduction

The synchronous reduction for the async optional/generic String corpus shape
uses the v10 eager-expression proof. It combines a throwing `String?` result,
a throwing generic String result, and a generic `Box<String>` construction.
Each created String keeps its existing descriptor and lexical error cleanup.
The evidence also puts a direct throwing String producer inside `Box<String>`
after an earlier String birth, so its throw edge must clean the earlier owner.
This reduction gives no suspension-frame or async completion authority.

## Optional catch inference boundary

A bare `none` catch arm now receives the throwing call's optional result type
during semantic inference. This removes the earlier missing-type diagnostic.
Selected V2 still refuses the caught optional owner at the next exact boundary
because its success and absent arms do not yet share a proved owner slot.
Legacy fallback is also refused after inference. It cannot turn this semantic
fix into an untracked allocation path.

## Single-leaf release-bearing errors

One private synchronous error layout can carry release authority. The error
enum must have exactly one variant and one direct owned allocation-slice
payload. The producer must throw that exact constructor with one fresh checked
slice producer. Its parameters cannot carry release authority. A propagation
frame can use one compiler-staged direct `try` of that producer. A catch can
observe the payload through one exhaustive, unguarded arm that returns a
scalar. No admitted arm consumes or moves the payload.

The direct throw moves the payload's existing CallABI v3 error token to its
caller and does not drop it. Direct `try` propagation moves the same error
value and token unchanged. Its error edge releases only unrelated staged
owners that cannot escape. The catch success edge has no error owner. On the
failure edge, the catch holds the token while the arm reads a borrowed payload
view, then performs one Memory v2 drop-begin/drop-finish pair.

The matched arm and the defensive invalid-tag edge use two static cleanup
blocks for one logical drop plan. The blocks are mutually exclusive. Both use
the same caught payload local, captured error token, hidden Memory binding,
finalized allocation descriptor, inherited-token binding, and drop-plan
digest. A lowering validator reconstructs these identities from checked
source and the physical call result. It rejects another token, plan, local,
ABI digest, cleanup count, or edge layout.

The predecessor experiment used legacy `linux_mmap` cleanup. It passed the
payload pointer to `IRDropOwned` and `IRReleaseAllocation` without the physical
error token, so Memory v2 never completed that payload's release. The native
probe recorded two births, one release, one live owner, and `MEMRT2011`. The
token-aware cleanup records two births, two drop begins, two drop completions,
two releases, zero live owners, and exit 0.

Explicit catch-and-rethrow is not part of this proof. Multiple leaves, nested
or optional owners, String payloads, nonfresh payloads, extra variants,
guarded arms, and an owned catch result retain the catch-path owner-transport
refusal.

## Retained boundaries and evidence

Async, public, exported, generic-frame, closure, extension, nested optional or
enum owners remain refused. Release-bearing errors outside the exact
single-direct-slice form above remain refused. Effectful scalar siblings and
consume or inout producers remain refused. No refusal can fall through to an
unchecked release path.

Acceptance requires default and explicit V2 source builds. Native success and
throwing paths must show provider births equal drop begins, drop completions,
and releases, with zero live owners at exit. Fresh-process exact smaps at 1,000
and 2,000 iterations must remain below 1,600,000 KiB and must stay flat within
the recorded bound. The Wave 12 session report records the measured results.
