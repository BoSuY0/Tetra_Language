# Dynamic x86-64 bootstrap hosts implementation plan

> Execute with `executing-plans`, `test-driven-development`,
> `verification-before-completion` and the existing Todium workflow. Do not
> modify Native V16 or Product V18 bytes.

## Acceptance

1. Native V17 accepts every qualifying physical x86-64 observation without a
   CPU vendor/family/model whitelist.
2. Dynamic selection accepts independent same-vendor hosts, rejects every
   aliasing boundary and assigns registered independent backends
   deterministically.
3. V2 qualification preserves the deterministic guest, two-seed, resource,
   rate, wall-time, cache and destruction gates.
4. Product V19 replaces the V1 host capability only for V1-000H/V1-000B,
   regenerates every dependent authority and advances the active pointer only
   after full staged validation.
5. V16 and V18 remain byte-identical, and no live external evidence is
   synthesized.

## Task 1: Establish RED and publish Native V17

1. Add successor tests for immutable V16 bytes and the Native V17 decision,
   architecture authority, schemas and backend registry.
2. Add schema cases for Intel i9-14900HX, arbitrary Intel/AMD and unknown
   valid vendor bytes; reject non-x86-64, virtual CPUs, missing features and
   malformed observations.
3. Run the focused successor suite and capture RED.
4. Add the five closed schemas, initial registry, V17 renderer and
   architecture authority.
5. Validate every generated instance and rerun the successor suite to GREEN.

## Task 2: Implement deterministic selection

1. Add Go tests for exact-two input handling, digest sorting, same-vendor
   acceptance, deterministic backend assignment, registry binding and
   selection self-digest.
2. Add negative tests for machine, TPM EK/quote, lease, kernel/harness
   ancestry, storage, backing-root, backend-source and capability mutations.
3. Run the focused Go tests and capture RED.
4. Implement the shared strict V2 contract package and
   `select-dynamic-bootstrap-host-pair`.
5. Run focused tests, race and vet.

## Task 3: Refactor qualification

1. Add qualification tests for both slots and seeds, legacy-alias rejection,
   capability/selection/observation substitution, rate/resource limits,
   output/cache destruction and independent transcript decoding.
2. Run the focused tests and capture RED.
3. Replace static profile resolution with validated V2 selection and
   observation loading.
4. Preserve the deterministic x86-64-v2 guest and every existing execution
   limit.
5. Run focused tests, race and vet.

## Task 4: Publish Product V19

1. Add a successor test for exact V18 predecessor digest, immutable V18
   bytes, cardinality, acyclicity, V2 capability wiring, command bindings,
   mutation selectors and atomic publication.
2. Run it and capture RED.
3. Implement the V19 renderer and standalone validator.
4. Generate V19 graph, task-I/O, proof modules/cases, invalidation DAG,
   external-capability registry, evidence-contract registry and manifest.
5. Validate the private stage before replacing the active pointer.

## Task 5: Recompute and close

1. Recompute invalidation/readiness without reusing V1-000H/B/000 receipts.
2. Record the truthful external wait for genuine V2 leases and observations.
3. Run focused and full affected Go tests, race, vet, Native V17/Product V19
   Python suites, the V19 standalone validator and `git diff --check`.
4. Run `graphify update .`.
5. Record Todium evidence/checkpoints and create scoped Lore commits for the
   verified Native V17 and Product V19 stages.
