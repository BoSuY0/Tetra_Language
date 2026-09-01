# Roadmap Product Mutation Selector Identity Successor v1

Status: active successor contract for Product Orchestration V44.

## 1. Reproduced authority defect

Product Orchestration V27 created each universal product mutation case from an
exact UTF-8 selector string. Its `selector_sha256` and the final component of
its `case_id` were the SHA-256 digest of that same string. V28 through V43
replaced versioned authority paths inside `selector_id` but retained the prior
digest and case-id suffix.

The immutable V43 predecessor therefore contains 2,946 stale cases across all
140 product tasks. There are eight affected selector strings. One hundred and
thirty-eight tasks contain 21 stale cases each; V1-000 and V1-002 contain 24
each. The exact WK-EXE-02 product runner validates the complete task case
manifest before selecting a case, so any stale row makes every case for that
task non-executable with `proof case identity is invalid`.

## 2. Ownership and repair boundary

V1-100 owns this versioned machine-authority successor. WK-EXE-02 remains the
sole owner of the product mutation execution ABI and its implementation paths:

```text
tools/cmd/v1-roadmap-exec/
tools/internal/v1roadmapexec/controller/
```

Those bytes already enforce the original fail-closed selector contract and do
not change in V44. WK-EXE-05 remains limited to the retrospective bootstrap
mutation corpus and is neither read nor modified by this repair.

After all V43-to-V44 authority locator replacements, V44 recomputes every case
`selector_sha256` from the exact current `selector_id` UTF-8 bytes. Every
universal case receives the same digest as the final component of `case_id`.
The case manifests are then sorted, checked for duplicate identities, and used
to recompute each expanded-case root, proof contract root, task-I/O and
evidence proof reference, evidence dispatch binding, registry, generation
closure, and active manifest digest.

## 3. Successor invalidation

The defect is confined to product evidence execution. V44 invalidates the
exact 140-node descendant closure from `V1-000A#evidence`, which is every
product evidence phase and no implementation phase. Bootstrap trust, the
WK-EXE-02 runner bytes, and completed product implementation bytes through
V1-041P remain reusable. With the V1-041P implementation receipt already
captured, the next repository-local phase is `V1-041T#implementation`.

No prior product evidence may be promoted under V44. Historical evidence may
remain as bytes only and must be recaptured against V44 before it can satisfy a
seal or release gate.

## 4. Closed negative rules

- A `selector_sha256` unequal to SHA-256 of the exact `selector_id` fails.
- A universal `case_id` whose final component differs from that digest fails.
- A duplicate case identity, task-prefix mismatch, orphan family selector, or
  changed case count fails.
- Accepting a V27-V43 stale digest, retaining a stale case-id suffix, trusting
  only one of the two fields, or bypassing complete-manifest validation is a
  forbidden compatibility fallback.
- No WK-EXE-05 mutation-corpus artifact can satisfy a product mutation case.
- No evidence is restamped. Every dependent digest is derived from the repaired
  case bytes and every evidence attempt uses the active V44 authority members.
