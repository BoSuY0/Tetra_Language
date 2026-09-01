# Island runtime authority successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v58.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v59.json`.

## Reproduced defect

V58 selects `V1-024#implementation`, but its task text still requires the
superseded 64-byte `IslandOwnerSlotV1` with a runtime `live_borrows` field.
The active `TD-004-I` contract replaces that design with the 128-byte
`IslandOwnerSlotV2`, an affine ordinal/u48-epoch capability and one bounded
`operation_gate`. The V58 task also omits `TD-004-I` and its canonical
architecture file from the declared implementation inputs.

Implementing the V58 row would violate the active Island layout digest
`aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993`
and the Memory typed-owner resolver already frozen by V1-023A and V1-023B.

## Successor decision

V59 binds `V1-024` to `TD-004-I` and
`docs/architecture/island_runtime_v1.md`. It replaces only the stale authored
Island-owner paragraph with the exact V2 layout, capability, gate, lifecycle,
provider, reset, drop and transfer boundary. Existing V1-024 output ownership
and command ownership remain unchanged.

V59 refreshes every versioned selector and dependent task, proof, evidence,
registry, generation and manifest digest. It invalidates exactly from
`V1-024#implementation`, preserves completed predecessors and keeps that phase
as the next canonical local phase.

No V1 compatibility row, second owner registry, runtime borrow counter,
pointer-token adapter, fabricated evidence or external publication is added.
