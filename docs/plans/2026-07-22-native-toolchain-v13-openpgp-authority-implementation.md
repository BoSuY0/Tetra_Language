# Native Toolchain V13 OpenPGP authority implementation plan

**Goal:** make the frozen static acquisition plan constructible without
weakening Debian threshold verification or non-Debian upstream signatures.

**Context:** Native V12 requires a Debian-only fd 5 to authorize unrelated
upstream release signatures.  The real libdrm counterexample proves that no
V12 recipe can satisfy the rule.

## Task 1 — Freeze the bounded V13 authority

- **Files:** add `docs/architecture/native_toolchain_capsule_v13.md`; update
  `docs/architecture/ARCHITECTURE_FREEZE.md` and
  `docs/release/v1_0/technical_decision_ledger.md`.
- **Approach:** inherit V12; replace only the non-Debian double-keyring rule;
  freeze four missing fingerprint-addressed key objects and preserve GNU/Rust
  official key objects.
- **Verification:** successor test checks immutable V12 bytes, exact parent
  digest, exact key identities and active freeze pointer.
- **Done when:** one active V13 authority exists and V12 remains byte-identical.

## Task 2 — Migrate mechanical consumers

- **Files:** active command registry, row 2 producer, row 14 verifier, their
  tests, Product Orchestration V13 renderer/validator/generated contracts.
- **Approach:** advance only decision/generation identities; in row 2 verify
  non-Debian OpenPGP signatures under the exact pinned source-row key object,
  while `OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1` still requires byte equality
  with fd 5.
- **Verification:** focused Go tests, registry tests, V13 renderer replay,
  roadmap validator and mutation tests.
- **Done when:** stale V12 consumers reject and all active V13 consumers agree.

## Task 3 — Materialize complete static authority instances

- **Files:** `docs/release/v1_0/native-bootstrap-acquisition-plan.v1.json`,
  `docs/release/v1_0/native-bootstrap-recipe.v3.json`, the patch set, phase
  matrices and Rust repair corpus required by the active recipe.
- **Approach:** emit all 47 V3/V13 literal rows in frozen order, exactly three
  derivation rules, complete high-level build phases, eight phase-P cells,
  complete Rust/Go chains and five lanes.  Compute every nested RFC 8785 ID.
- **Verification:** JSON Schema, row 2 parser, independent row 14 replay and
  negative identity/key mutations.
- **Done when:** the complete static plan parses and replays without source
  capture or promotion claims.

## Task 4 — Continue G0 command sources

- **Files:** registry rows 1 and 6 through 12 and their declared source paths.
- **Approach:** implement each fd-only command in registry order with RED tests,
  strict input schemas, bounded outputs and fail-closed publication.
- **Verification:** focused/race/vet, registry binding replay and Graphify
  refresh after each integrated batch.
- **Done when:** all fifteen registered source paths have real implementations;
  evidence remains `STATIC_EXPECTATION` until real G0 bindings exist.
