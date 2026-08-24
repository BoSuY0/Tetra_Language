# Validation-only evidence receipt authority successor v1

## Status

This decision is the V106 successor to the active V105 authority. V105 remains an
immutable replay input. The exact predecessor is
`docs/contracts/release/v1-authority-manifest.v105.json` with exact SHA-256
`2bdd428e77e06a4d46beadca4a0d4243a11b391d16c10e85f3e56d163c0b8e3b`.

## Observed failure

The V1-012 implementation phase produced no task-owned implementation artifact. Its
evidence contract declared only the evidence envelope. The generic evidence producer
correctly rejected that circular contract because an envelope cannot prove itself.

The same envelope-only contract shape occurs in the invalidated V1-012 closure for
V1-012, V1-013, V1-082, V1-088, V1-111E, and V1-114E. Retained tasks stay unchanged.

## Successor behavior

V106 adds one task-owned validation receipt to each affected contract. The evidence
producer creates the receipt before it seals the evidence envelope. The receipt binds
the task, evidence artifact, clean source commit and tree, raw evidence root, evidence
contract digest, producer command, verdict, and explicit nonclaims. Its root uses a
versioned domain separator and canonical JSON.

The independent domain validator verifies the receipt schema identity, canonical
bytes, root, and all source and raw-evidence bindings. The seal verifier independently
rehashes the receipt and compares the domain verdict. The receipt proves only that the
declared validation-only command set passed. It does not claim an implementation
artifact.

The evidence envelope schema remains `tetra.release.evidence-envelope.v1`. V106 does
not weaken its requirement for at least one independently captured output.

## Invalidation

V106 invalidates the exact closure rooted at `V1-012#implementation`. The closure
contains 252 phases. `V1-012#implementation` is the next repository-local phase.
V1-011 and all earlier retained phases remain reusable. Prior product evidence inside
the invalidated closure does not.

## Authority boundary

V106 repairs repository-local evidence ownership and validation contracts. It does not
authorize external publication. A7, RC, final, release, capability, and publication
gates remain closed until their declared predecessors and external authorities pass.
