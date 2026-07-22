# Native Toolchain V7 DecisionId scalar design

## Counterexample

Native Toolchain V3 section 9.1 defines `DecisionId` as 1 through 96 ASCII
letters, digits, hyphens, or underscores. V6 consequently emits the literal
`TD-010F-A8-PRODUCT-CAPSULE-V6` in active registry and failure objects. The 21
active Native schemas that expose `decision_id` instead reuse `Sha256` and
require `^[0-9a-f]{64}$`. A V6 registry or row-4 failure receipt therefore
cannot validate against its declared schema.

## Alternatives

1. Hash the decision token inside producers. Rejected: this changes the common
   scalar and contradicts every frozen architecture instance.
2. Accept any nonempty string. Rejected: this removes the 96-byte ASCII bound.
3. Version the authority and correct only the 21 schemas to the exact
   `DecisionId` pattern `^[A-Za-z0-9_-]{1,96}$`.

Alternative 3 is selected. It is the minimum common-ABI repair and retains all
object-ID domains, schema URIs, row layouts, command argv, archive semantics,
external waits, and publication nonclaims.

## Migration

V6 remains immutable. V7 updates the active architecture pointer, the 21
schema properties, the outer Native decision generation, existing command
producer constants, static identities mechanically affected by the decision
token, and Product Orchestration authority bindings. It does not create G0
evidence or restamp any historical evidence.
