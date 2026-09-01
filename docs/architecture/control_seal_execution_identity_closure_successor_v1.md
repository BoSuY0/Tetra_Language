# Control-seal execution-identity closure successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v73.json`
- SHA-256: `933faa5ef7a984b51eaf89c802f2bf55aef94bb89a49a71f34d0da0ee13ec000`

## Observed contradiction

V73 C7 gives the capture producer and independent validator only descriptors.
It forbids a pathname and inferred repository state. L4, Y2 and V3 still
require one attempt binding, one execution generation, one clean source-tree
identity and one head-commit identity. Y2 also requires the capture-producer
executable binding. V3 requires the independent-validator executable binding.

C7 does not carry these values. It also does not bind the executable that runs
the capture producer or the executable that runs the validator. The controller
has a bound ELF on fd 7, but C7 does not require the running controller image to
match that ELF. A product implementation under C7 would have to invent these
identities, trust self-reported values, or discover a repository or pathname.
All three alternatives violate the descriptor-only and provenance contracts.

## C8 identity boundary

`docs/contracts/release/control-seal-capture-contract.v8.schema.json` retains
the complete C7 runtime-input, trace-authority and raw-output protocols. It
changes only the schema identity, the two executable names, and these required
fields:

- `attempt_binding_sha256`
- `execution_generation_id`
- `head_commit`
- `source_tree_sha256`
- `dirty`, with the exact value `false`
- `capture_producer_binding_sha256`
- `validator_executable_binding_sha256`
- `execution_identity_closure_profile`

The profile is `ControlSealExecutionIdentityClosureV1`. The C8 bytes are one
canonical JSON value with no trailing bytes. Their exact SHA-256 is the capture
contract identity used by the retained protocol.

The producer and validator each receive their current executable object on fd
19. The launcher copies the exact executable bytes to a sealable regular
object, verifies its digest and size, applies `F_SEAL_GROW`, `F_SEAL_SHRINK`,
`F_SEAL_WRITE` and `F_SEAL_SEAL`, and rebinds it read-only. It uses
`execveat(fd19, "", ..., AT_EMPTY_PATH)` and preserves the same read-only fd 19
after the exec. The producer and validator accept no other executable source.

## Runtime executable checks

The capture producer hashes the exact bytes of its current executable. The
result must equal `capture_producer_binding_sha256`. The controller hashes the
exact bytes of its current executable. The result must equal
`controller_elf_sha256`. The independent validator hashes the exact bytes of
its current executable. The result must equal
`validator_executable_binding_sha256`.

Each check uses the executable object that the process runs. A command name,
path, package version, build label, self-reported digest, or repository file is
not an executable identity. No compatibility fallback is permitted.

## Identity projection

L4 must copy the C8 attempt binding, execution generation, head commit,
source-tree digest and `dirty=false`. Y2 must copy the same fields and the C8
capture-producer binding. V3 must copy the same fields and the C8 validator
binding. Each equality is exact. A changed value at any stage fails the
attempt.

L4 remains at v4. C8 does not change the retained bootstrap-capability table,
delegated-proc-fd table, trace record, or L4 field meaning. L4 continues to
reference the immutable C6 definitions. C8 requires byte-identical copies of
those retained definitions.

The active chain is `C8->L4->S3->X3->Y2->V3`.

## Negative contract

Reject a missing, zero, malformed, changed or unequal attempt binding,
execution generation, head commit, source-tree digest, capture-producer
binding or validator binding. Reject `dirty=true`. Reject a producer,
controller or validator whose exact current executable bytes do not match the
applicable C8 digest. Reject an L4, Y2 or V3 projection mismatch. Reject a
pathname, repository discovery, self-reported executable identity, hidden
provider value or compatibility fallback. Reject a missing, unsealed, writable
or substituted fd 19, or a process launched from a different object.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V74 invalidates exactly that
phase and its transitive phase descendants. It preserves completed work outside
that closure and immutable V73. The next canonical phase remains
`V1-042S#implementation`.
