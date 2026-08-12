# Kernel-to-memrt binding authority successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v61.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v62.json`.

## Reproduced defects

V61 selects `V1-042#implementation`, but the task omits active decision
`TD-004-I` and `docs/architecture/island_runtime_v1.md`. Its authored text
still assigns the Island class 65,536 64-byte rows. The active Island contract
requires 65,536 128-byte rows, an 8,388,608-byte row extent, and an
8,392,704-byte dedicated mapping.

The same task requires the superseded 790,528-byte monolithic lifecycle
storage. `TD-003-RTM` instead requires two RData records and three page-disjoint
NOBITS objects: a 4,096-byte control page, a 4,096-byte evidence page, and a
528,384-byte PlanV5 extent. Their combined logical size is 527,168 bytes and
their combined page extent is 536,576 bytes.

All four V61 focused commands were replayed before mutation. Each exited zero
while every selected package reported `[no tests to run]`. The exact owned
V1-042 test files were absent, so this result is RED evidence and not a product
pass.

## Successor decision

V62 binds V1-042 to `TD-004-I` and the exact Island architecture input. It
replaces only the stale Island and lifecycle clauses with the current contracts
and adds an explicit negative rule against a zero-test focused or integration
gate. It keeps every existing V1-042 output and command owner unchanged.

V62 refreshes every versioned selector and dependent task, proof, evidence,
registry, generation, and manifest digest. It invalidates exactly from
`V1-042#implementation`, preserves accepted predecessors, and keeps that phase
as the next canonical local phase.

No compatibility alias, old owner-row shape, monolithic lifecycle fallback,
mock capability, evidence restamp, or external publication is added.
