# Guarded heap sum frame successor v10c

## Predecessors and scope

This extends `2026-10-13-guarded-enum-collections-v8.md` in this directory,
`../spec/ownership_v1.md`, `../spec/memory/memory_core_v2.md`, and
`../contracts/memory/memrt-lifecycle-binding.v1.json`.
String leaves keep `../spec/memory/owned_string_aggregate_successor_v10.md`.
Default selection keeps
`../architecture/memory_runtime_default_selection_successor_v1.md`.

The construction requires the selected explicit V2 checker fact on linux-x64.
The approved default selector can select the same complete V2 route. A forced
legacy build keeps its predecessor. There is no new frontend field, provider
ABI, value slot, allocation rule, or allocator performance change.

## Consumed sum entry and whole forwarding

A synchronous nonthrowing consume parameter can hold a heap enum or optional.
The checked parameter descriptor must name the exact whole sum. Every possible
leaf has its own existing allocation token lane. Descriptor leaf paths identify
those lanes; their release order need not equal source declaration order.
Each physical discriminator remains in the source value layout. Guarded cleanup
uses that discriminator before reading or releasing its payload.

A whole direct call can transfer the sum to that consume parameter. Its source
argument, resolved callee, parameter position, type, descriptor, PLIR entry,
physical ABI digests and every final token load must agree. A representative
consume annotation does not prove the other lanes. Inactive variants transport
zero tokens and create no allocation. Payload-only calls retain their separate
predecessor proofs.

A single whole-value return from a consumed parameter forwards the same value
words and leaf tokens. The source return and physical result ABI must match the
whole entry descriptor. Validation checks each actual returned word and token.
It does not split one token into several claims or mint a replacement owner.
Suspension, throwing transport and partial-root moves keep their other proofs.

## Mixed frame literals

A mixed String and heap-slice literal keeps independent claims in its fields.
Its assembly marker merely describes storage that the existing claims already
occupy. Each field must have the exact allocation descriptor and one flat token.
Assembly neither consumes that field claim nor invents another one. The frame
release walk still closes each active leaf once. Borrowed payloads gain no claim.

## Guarded enum replacement

A mutable local enum with conditional constructor replacement can use a whole
root generation. Its initial value and replacements are direct case constructors.
Each flat heap or owned String leaf has one root enum guard. The collection claim proof
is reused for case assembly, without creating a collection or backing allocation.
An empty case creates a zero-token guarded claim, not a physical owner.

Before replacing a frame, a private typed local evaluates and owns its new case.
Ordinary checking verifies the active leaves' actual owned authority. The old
frame stays intact during that birth. Replacement then releases the old guarded
payload, transfers every new leaf token, and publishes the new value and tag.
Source-bound validation preserves this exact instruction sequence. Removing a
guard, changing its tag, substituting a token, or writing a different header is
refused. The ordinary descriptor, move, release and dataflow checks still run.

At a branch join, every reaching arm must retain the same named whole frame,
type and descriptor, with no partial-root drop flags. Different static births
can then represent its current storage. All generations share each physical
leaf token slot. Cleanup names the latest static generation and guards its
actual current tag. A path with an empty case releases no payload. A path that
has transferred the whole root does not satisfy the retained-frame proof.

Saved views retain their old owner identity. Replacement cannot revive them.
The predecessor D2 checks still refuse a later read after that owner is retired.

## Boundaries and acceptance

Producer, borrowed, named-move and straight-line roots retain their predecessor
construction and outcomes. The new slot proof does not replace their existing
proofs with new refusals. The selected constructor frames keep check-time refusals
for borrowed active payloads, partial payload moves, whole frame returns and
explicit frame drops. It does not replace the parameter forwarding proof above.
Nested sum frame guards, Island leaves, recursive collection leaves,
throwing frames and closure frames do not enter this flat frame construction.
They retain their separate predecessor proofs or refusals.

The Wave 10c report records source-compiled default and explicit V2 results for
the five leaking fallback shapes and the optional consume family. Acceptance
uses provider release counters, zero live owners, the 1,600,000 KiB cap, and exact
fresh-process smaps at 1,000, 2,000, 4,000 and 8,000 iterations. This document is
a bounded compiler construction, not a claim that all memory forms are complete.
