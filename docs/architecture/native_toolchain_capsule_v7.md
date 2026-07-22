# Native Toolchain Capsule V7 — DecisionId scalar repair

## Authority

- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V7`.
- Parent: `docs/architecture/native_toolchain_capsule_v6.md`.
- Parent SHA-256: `1928ddf48802f3022de69bb98ad4a7543a1b4fc87b400fb83940c27af459e0cb`.
- Record kind: bounded common-scalar successor.

This record overrides only the erroneous JSON Schema projection of the
`DecisionId` scalar and the mechanical generation identities that consume the
active decision token. All V3 semantics retained by V4, V5, and V6 remain
normative unless this record explicitly overrides them.

## Reproducible contradiction

V3 section 9.1 defines `DecisionId` as 1 through 96 ASCII letters, digits,
hyphens, or underscores. Active V6 instances therefore contain
`TD-010F-A8-PRODUCT-CAPSULE-V6`. The 21 active Native schemas with a
`decision_id` property instead require the Sha256 pattern
`^[0-9a-f]{64}$`. The active command registry and every V6 failure receipt are
thus invalid under their own declared schemas.

DecisionId is a token, not an object identity digest. Substituting a hash in
one producer would fracture the common ABI and contradict frozen instances.

## Selected repair

The exact `DecisionId` JSON Schema projection is:

```json
{"type":"string","pattern":"^[A-Za-z0-9_-]{1,96}$"}
```

The 21 active Native schemas changed by this successor are exactly:

1. `a8-product-publication-claim.v1.schema.json`
2. `a8-product-publication-generation.v1.schema.json`
3. `a8-product-publication-pointer.v1.schema.json`
4. `a8-product-publication-transaction.v1.schema.json`
5. `architecture-decision-binding.v1.schema.json`
6. `capture-receipt.v1.schema.json`
7. `failure-receipt.v1.schema.json`
8. `native-bootstrap-acquire.v1.schema.json`
9. `native-bootstrap-capsule.v2.schema.json`
10. `native-bootstrap-recipe.v2.schema.json`
11. `native-bootstrap-source-lock.v2.schema.json`
12. `native-build-receipt.v2.schema.json`
13. `native-command-source-registry.v1.schema.json`
14. `native-mutation-registry.v1.schema.json`
15. `native-patch-set.v1.schema.json`
16. `phase-p-matrix.v3.schema.json`
17. `qualification.v2.schema.json`
18. `rust-metadata-receipt.v1.schema.json`
19. `schema-validation-set.v1.schema.json`
20. `source-digest-set.v1.schema.json`
21. `toolchain-lock.v2.schema.json`

The literal active value is `TD-010F-A8-PRODUCT-CAPSULE-V7`. The boundary
vectors are: one ASCII alphanumeric character accepts; 96 allowed characters
accept; empty, 97 characters, dot, slash, whitespace, non-ASCII, and every
lowercase-hex digest used as an attempted semantic substitution reject when
they do not name the exact active decision.

## Preserved ABI

V7 preserves byte-for-byte:

- the complete V6 document and every earlier Native authority;
- all 90 schema URIs, object domains, ID keys, and closed field layouts;
- `RUST_1_97_1_SOURCE_V2`, exact archive counts, collision pairs, root row,
  contextual symlink semantics, limits, and stage0 identity;
- all fourteen executable/source pairs, fd maps, and argv rows;
- row 13's source-disjoint historical invocation;
- capability waits, `STATIC_EXPECTATION`, and every publication nonclaim.

Only the 21 property constraints, the active outer decision token, and
identities mechanically containing changed bytes or that token may change.

## Invalidation and evidence boundary

The V6 authority and Product Orchestration V6 remain immutable predecessor
provenance. V7 invalidates their active Native authority pointer, schema-byte
bindings, outer registry identity, implemented producer decision constants,
and downstream generated authority roots. No historical evidence is
restamped. V7 remains `STATIC_EXPECTATION` until all fourteen real command
sources and G0 bindings exist.

This repair proves schema constructibility only. It makes no source-capture,
compiler-build, host-pair, G0, acceptance, product, publication, release, or
external-capability claim.
