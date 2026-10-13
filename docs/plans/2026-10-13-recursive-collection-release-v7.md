# Recursive collection release, explicit V2 successor

## Predecessors and scope

This document extends `docs/architecture/memory_language_api_v1.md`, section 4,
and `docs/plans/2026-07-09-memory-closure-v2-design.md`, the aggregate ownership
and compiler memory contract sections. It also extends the collection element
transport implemented for grouped optional elements in Wave 4.

The successor runs only when linux-x64 explicitly selects
`--memory-runtime-v2`. The default lane and existing type spelling do not change.
No frontend AST field, raw API, public release descriptor or runtime token
format changes.

## Recursive backing owners

A collection record keeps the existing value words and one token/live pair
per owned leaf. Each leaf that owns a collection also carries a checked,
finite element walk in compiler metadata. The walk is derived from the
checked type. It cannot authorize an allocation or a transfer by itself.

Nesting is limited to eight collection owners along a path. Cycles are
refused. A struct can contain several collection fields. Each field uses
its own token and child walk. String, Island, callable and sum combinations
without the required transport proof retain a check-time refusal.

Release starts the child backing owner's existing release operation, walks
its initialized element leaves in reverse order, then finishes that backing
owner. Child frames are distinct. Empty slots have zero token/live metadata
and do not produce owners. A partial outer collection can be cleaned on a
throw path. This does not permit a partial aggregate to escape.

A source proof follows initialized slots through a unique local take and
restore. A slot key must be literal or a checked stable symbolic index.
Unknown slot contents cannot be read. Borrowed header copies, header
replacement, field extraction and other unproved positions retain a precise
check-time refusal. The previous hole and alias checks also run.

## Enum collection elements

An enum retains its tag in value slot zero. A separate filled word
distinguishes an uninitialized collection slot from case zero. Each case
names only its active payload words. Each owned leaf has a case ordinal
and its own token/live pair. Payload words can overlap between cases;
token/live words cannot overlap.

This admission supports up to 64 cases, 1,024 value words and one owned leaf
across all cases. That owner must be a flat heap slice under one root enum
guard. Multiple-owner enum source transport remains refused. Nested sums, enum
collections inside recursive collections, String and Island leaves retain
their refusals until they have their own complete transport proof.

A direct enum case local supplies one guarded whole-value claim. An owned
payload must come from a checked zero-parameter owned producer. Direct
intrinsic births and named-owner moves require a source-aware allocation
lifetime rebind and remain refused. Inactive
leaves have zero tokens. A put first checks the source tag and the stored
tag, retires only active old leaves, copies only active value words, and
moves only active tokens. It then marks the record filled. No inactive
payload word is read or released. Empty cases allocate no payload.

The first enum source surface is local construction, named-local put,
overwrite and backing teardown. Enum element observations and takes retain
a check-time refusal until their guarded source claims are proved. An enum
collection's owning function must be straight-line code. Branch and loop
lifetime joins retain a refusal. A caller can repeat that function. C05 uses
only the admitted surface.

## Validation

PLIR validates token continuity and each case guard against the existing
release descriptor construction. Lowering binds the physical tag, active
word mask, token locations and child walk to checked source and release
plans. Emitted proof copies are independent of mutable IR. Changed or
missing guards, source branches, descriptors, walks or tokens are refused.

Generated cleanup remains exactly once, `nothrow`, `noalloc` and `noblock`.
There is no new release authority and no default-lane admission.
