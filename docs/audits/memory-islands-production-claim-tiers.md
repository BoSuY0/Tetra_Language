# Memory + IslandKernel Production Claim Tiers

Status: P17 claim-discipline source for the active memory/islands production
goal.

## Validator-Backed Tier

The supported production claim is validator-backed release evidence for
Linux-x64. The release evidence is grounded by
`tetra.memory.release-manifest.v1`, `tetra.island.proof.v1`,
`tetra.memory.leak-soak.v1`, `tetra.memory.runtime-latency.v1`, Tier 1 memory
fuzz oracle reports, target reports, and `artifact-hashes.json`.

`validate-island-proof evidence` checks the IslandKernel proof report, the
standalone memory report, sanitizer rows, and typed proof artifact hashes.
`validate-memory-production` then requires those artifacts through the release
manifest and same-run report directory before a Linux-x64 memory/island release
evidence set is accepted.

## Model-Only Tier

IslandKernel decisions remain model-only IslandKernel decisions until compiler
integration, lowering, sanitizer, proof-artifact validation, and final audit
evidence promote a narrower row. A docs or release note sentence must not turn
the model into a broader supported compiler surface without validator-backed
release evidence.

## Nonclaims

The current tier is not a full formal proof. It makes no target parity claim,
no cross-target memory production claim, no arbitrary unsafe external pointer safety claim,
no runtime-wide memory safety claim for arbitrary external memory, no global
leak impossibility claim, and no official benchmark result claim.
