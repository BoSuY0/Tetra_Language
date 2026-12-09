# Memory production evidence authority successor v1

## Status

This decision is the V105 successor to the active V104 authority. V104 remains an
immutable replay input. The exact predecessor is
`docs/contracts/release/v1-authority-manifest.v104.json` with exact SHA-256
`64ee616fcbdc88037823a2376606d5e325496981c7ff44fc9a90292d994a626a`.

## Observed failures

The integrated Memory gate found three mismatches after the V104 baseline:

1. Raw owner borrows did not carry exact usable allocation bounds into PLIR.
2. Historical Island proof fixtures still emitted the retired memory report schema.
3. The Islands debug contract required a live overflow trap even when the compiler
   rejected physical Island binding with the exact `ISLANDV2001` diagnostic.

These failures made fresh Memory production evidence impossible. They did not prove a
Surface product claim.

## Successor behavior

V105 makes these changes:

- A constant raw owner allocation records its exact usable allocation size.
- PLIR emits allocation-base metadata for the owner borrow.
- Memory facts accept that metadata only through the verified root-bounds validator.
- Production smoke programs use the public raw owner API where the API can express the
  required lifetime.
- The isolated raw-slice static proof keeps one explicit compiler-internal allocation.
- Island proof fixtures emit canonical `tetra.memory-report.v2` reports.
- The overflow contract accepts either a live trap or the exact physical-binding gate.
- The gated form requires `ISLANDV2001`, target `linux-x64`, and the
  `cannot lower island_new` diagnostic.
- The CLI and all integrated validators use the same overflow contract.

V105 does not convert gated Island code generation into a live execution claim. It does
not convert the legacy Surface release scripts into Surface 2 evidence.

## Exact review bindings

The reviewed decisive sources have these exact SHA-256 values:

- `cli/internal/cmd/tetra_lsp_smoke.go`:
  `20159b6f8757b8b94764de70f17940c85f8d5adc044fe242ae469bf2a284a967`
- `compiler/ir/memoryfacts/fromplir/from_plir_unsafe.go`:
  `df2206a1d26f57bdc313e25d7275609bcc2b6b98131e3230fa0eab5978897fc0`
- `compiler/ir/plir/plir_memory.go`:
  `5b15d3d388f8aeff3b77a104874a87002d6ca676a9963af53364d14be63f3ac1`
- `scripts/release/post_v0_4/memory-island-proof-gate.sh`:
  `c6441b48ba8c6a04bc68be6fb987c7243b39ec1a90c479198f11e78af38d8af4`
- `scripts/release/post_v0_4/memory-production-linux-x64-smoke/helpers.sh`:
  `578244b968f8311c02a6450384fd04364d3f18346ee5ff7df2dbbae101d906e9`
- `tools/internal/repocmd/memory-production-smoke/sources.go`:
  `f049e800bc66eaeb291429327d2c04849d888a8a1528f4610cb3bb98994da749`
- `tools/internal/islandsdebugcontract/overflow.go`:
  `f5a6ea99ad89f7518246279f40dc54835189246cb3c82623024fea98a1e5126f`

The V105 source inventory binds the complete source delta from commit
`da2d97ab65bdcdfebb02961a8778d2ddf4561de7`.

## Invalidation

V105 invalidates the exact closure rooted at `V1-012#implementation`. The closure
contains 252 phases. `V1-012#implementation` is the next repository-local phase.
V1-011 remains reusable. Prior product evidence inside the invalidated closure does not.

## Authority boundary

V105 repairs repository-local implementation and evidence contracts. It does not
authorize external publication. A7, RC, final, release, capability, and publication
gates remain closed until their declared predecessors and external authorities pass.
