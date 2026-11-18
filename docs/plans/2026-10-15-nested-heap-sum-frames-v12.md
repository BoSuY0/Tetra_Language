# Nested heap sum frame successor v12

## Predecessors and scope

This extends `2026-10-14-guarded-heap-sum-frames-v10c.md` in this directory.
The ownership and release contracts remain `../spec/ownership_v1.md`,
`../spec/memory/memory_core_v2.md`, and
`../contracts/memory/memrt-lifecycle-binding.v1.json`.
Default route selection remains
`../architecture/memory_runtime_default_selection_successor_v1.md`.

This construction applies only to the selected linux-x64 V2 route, whether
selection is automatic or explicit. It adds no frontend field, provider ABI,
allocation rule, or allocator performance work.

## Exact nested constructor proof

A mutable heap enum frame can contain an enum inside an enum case. Every
allocation leaf must have the root enum guard and each required nested enum or
optional guard. The root guard has the root tag slot. Each nested guard has a
concrete nonroot path and a valid slot offset. Island leaves use the separate,
narrow proof below.

A frame replacement must resolve to an immutable direct constructor tree.
The tree can contain direct enum cases and direct struct literals. A named
intermediate must have one immutable declaration, no later assignment, and no
constructor cycle. Calls, mutable intermediates, borrowed leaves, duplicate
owner authority, and reused consumed sources are refused during checking.

The checker resolves each active leaf to one live owned allocation claim. It
retires each whole named source once, then binds the same claims to the final
frame paths. The staged replacement keeps the v10c order: create and check the
new frame, release the old guarded payload, transfer the new claims, and publish
the new words and tags.

## Recursive collection leaves

A frame leaf can be an owned collection whose element is an enum. The element
descriptor must have only enum-tag guards and supported owned leaves. This
successor requires the element to contain another guarded enum or an owned
collection. A flat collection of enums remains on its predecessor path.

The same direct-constructor proof follows named collection and enum sources.
Collection element insertion consumes its exact active payload authority.
Moving a staged frame preserves the collection-source state and retires the
staged source. Unknown indices, aliases without a stable local root, and
post-consume reads keep their existing refusals.

## Optional and whole-sum transport

An optional constructor contributes no owner when it is empty. A present
constructor adds its checked element under the `.value` path. A same-type
immutable optional source can transfer its whole source claim. Each active
heap leaf must replay its complete enum and optional guard chain.

The mixed local-frame admission is limited to a synchronous, nonthrowing,
nonclosure direct struct constructor. It must contain an optional allocation
or String leaf and a bare allocation leaf. Its PLIR alias and physical call ABI
must identify one existing allocation token for the exact constructor leaf.
This proof does not create a token.

A consumed guarded sum can cross a direct call when all active leaves are
heap, String, or owned-collection leaves and none is an Island. An unchanged
forwarder must have one consumed parameter, the same return type, and one
statement that returns that parameter. The existing concrete release
descriptor is copied to the result. Calls, branches, projections, unwind paths,
and new owner authority do not enter the forward proof.

## Named nested Island transport

The Island extension admits one immutable inner enum birth, one immutable
outer enum birth from that named inner source, and one immediate direct call
that consumes the outer value. The callee has one consumed parameter, returns
the scalar zero, has no effects, and has exactly one Island leaf guarded by two
enum tags. Async, throwing, closure, mutable, inline-root, and extra-statement
shapes are outside this proof.

PLIR verifies the Island birth, both aggregate constructions, source identity,
the assignment, and the call in one ordered block. The allocation plan retains
a digested mapping from the callee leaf to the exact caller Island binding.
Final validation replays that binding, its descriptor, and its consume release
action. Automatic selection uses this named proof only for the exact shape;
the existing explicit V2 entry proof remains unchanged.

## PLIR and lowering evidence

A nested collection-enum birth records the sorted paths of its active leaves.
The PLIR verifier matches that set to the payload sources, descriptor leaves,
root case, and token paths. A root case ordinal alone cannot prove an inner
enum case. Lowering recomputes the active paths from the checked source tree and
rejects a changed PLIR fact before it emits token transfers.

The source-bound v10c replacement validator still checks the final tag, value
words, token lanes, release sequence, and publication order. This successor
does not create authority from its syntax or from a PLIR annotation.

## Boundaries and acceptance

This successor is limited to synchronous, nonthrowing, nonclosure functions.
Island support is limited to the named nested scalar-consume shape above. A
struct that combines an Island owner with a heap enum frame still refuses
aggregate transfer. A mutable enum that holds an Island and is overwritten in
place has the same refusal. Producer calls and other births that are not exact
immutable constructor trees also remain outside this proof. Throwing frames
and closure frames retain their separate proofs or exact refusals.

Acceptance covers nested guarded frames, frame collections whose enum elements
hold collections, and frame collections whose enum elements hold nested enums.
It also covers the three exact optional, consumed, and forward matrix shapes
and the named nested Island scalar-consume shape.
Each form runs in fresh processes at 1,000 and 2,000 iterations for default and
explicit V2 selection. Provider traces must have equal births, releases, drop
starts, and drop completions, with zero live owners at exit. Exact smaps RSS must
stay below 1,600,000 KiB and must not grow by more than 512 KiB between runs.
Candidate-built default rows keep identical build and native exit, stdout, and
stderr results. New default admissions are allowed by the predecessor rule.
