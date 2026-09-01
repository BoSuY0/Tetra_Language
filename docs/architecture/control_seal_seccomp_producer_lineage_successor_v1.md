# Control-seal seccomp producer-lineage successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v68.json`
- SHA-256: `035374c7f19700e3f5df579ad2244f50f94eba1367f6bc5dd637eea359077701`

## Observed contradiction

V68 repairs the executable seccomp evidence sequence, but its authored
`V1-042S` implementation text retains one superseded V67 sentence. That
sentence assigns the raw production receipt and object directory to
`V1-042S.tdd.4`, the resolved policies to `V1-042S.tdd.5`, and the final
receipt to `V1-042S.tdd.6`.

The later V68 sentence and the machine task-I/O contract instead assign:

1. the symbolic receipt and object directory to `V1-042S.tdd.4`;
2. the three resolved policies to `V1-042S.tdd.5`;
3. the real pinned-kernel production receipt to `V1-042S.tdd.6`; and
4. the independently validated final receipt to `V1-042S.tdd.7`.

Both prose assignments are normative. They cannot be true in one transaction.
Selecting the executable task-I/O contract while retaining the obsolete prose
would silently weaken the authored contract.

## Successor repair

V69 removes only the superseded producer-binding sentence. It retains the
complete V68 finalization clause, commands, paths, output ownership, negative
contract, proof claims, evidence requirements, and invalidation source.

V69 adds this document as one exact read-only `V1-042S` architecture input.
It recomputes the input mutation family, all selector and proof identities,
evidence proof bindings, dependent registries, generation closure, and active
manifest. The task has one coherent producer lineage:

- `tdd.4`: symbolic compilation;
- `tdd.5`: final-ELF resolution;
- `tdd.6`: pinned-kernel production finalization; and
- `tdd.7`: independent final verification.

## Negative contract

The authority rejects a reintroduced obsolete assignment, an omitted successor
input, a partial proof projection, a changed evidence command, receipt
aliasing, receipt overwrite, hidden input, simulated kernel evidence, or a
producer-verdict restamp.

## Invalidation and continuation

The repair source remains `V1-042S#implementation`. V69 invalidates exactly
that phase and its transitive descendants. It preserves all completed
implementation outside the closure and immutable V68 predecessor bytes. The
next canonical phase remains `V1-042S#implementation`.
