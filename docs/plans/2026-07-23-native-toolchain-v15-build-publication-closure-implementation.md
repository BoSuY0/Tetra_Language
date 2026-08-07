# Native Toolchain V15 build/publication closure implementation plan

**Goal:** close the two remaining current-byte Native V14 implementability
counterexamples without fabricating source-built artifacts or publication
evidence.

**Execution:** use the existing single-agent Todium workflow, TDD, isolated
integration worktree, Lore commits, and stable-snapshot verification.

## Task 1 — freeze the successor boundary

- **Files:** V15 design, V15 architecture successor, technical decision ledger.
- **Approach:** bind the exact V14 parent digest, preserve its source/transport
  choices, and name only the executable-recipe and P339 publication surfaces
  as V15 replacements.
- **Verification:** parent SHA-256 and successor tests.
- **Done when:** V14 bytes are unchanged and V15 precedence is unambiguous.

## Task 2 — materialize the P339 schema family

- **Files:** new release schemas, V15 static renderer, release_v10 tests.
- **Approach:** render closed Draft 2020-12 schemas and identity metadata for
  descriptor capability, attempt index, WAL payloads, outcome, steps, receipt,
  archive binding, and terminal summary.
- **Verification:** first observe missing-schema RED; then renderer `--check`,
  Draft 2020-12 schema checks, identity/closed-union tests.
- **Done when:** every P339 type is resolvable from the release schema root and
  rejects the negative shape fixtures.

## Task 3 — implement the descriptor/WAL transaction core

- **Files:** `tools/internal/nativepublication`, focused Go tests.
- **Approach:** implement canonical identities, descriptor-only statx,
  capability checks, attempt ID/index grammar, WAL transitions, reconciliation
  truth table, unnamed-object append, and crash-cut injection.
- **Verification:** package tests, race, vet, and syscall negative tests.
- **Done when:** all state-machine and durability primitives pass independently
  without a candidate publication.

## Task 4 — implement command row 7

- **Files:** `tools/cmd/publish-a8-product-binding`, command tests.
- **Approach:** bind exact argv/FDs, validate all sealed JSON inputs, perform
  preflight, serialize writers, recover old attempts, classify equal/conflict
  or create, make the receipt durable, export it to FD 14, and archive.
- **Verification:** focused command tests including every P339 crash family,
  two-restart convergence, 32 writers, equal replay, unequal conflict, and
  no accepting artifact on negatives.
- **Done when:** row 7 directly implements P339 and uses no ambient path,
  compatibility shim, mock publication, or external write.

## Task 5 — advance the active registry and orchestration

- **Files:** V15 registry renderer, active registry, Product Orchestration V15
  renderer/validator/tests, active authority pointer.
- **Approach:** correct row-7 roles, include every new schema/source consumer,
  mechanically rerender all invalidated native task projections over V14.
- **Verification:** registry identity, orchestration check/validator, roadmap
  structural counts, release_v10 discovery.
- **Done when:** no active consumer references an absent or predecessor ABI.

## Task 6 — close the executable recipe contract

- **Files:** versioned recipe/command-reference schemas, V15 static renderer,
  row-1 derivation/execution code, focused tests.
- **Approach:** represent only source-lock members, G0 command bindings, and
  prior command outputs; materialize and rehash concrete bindings at runtime.
  Encode the complete Phase-C, Rust, Go, lane, and test topology without
  guessed future digests or ambient tools.
- **Verification:** zero-command RED, unresolved-reference negatives, DAG
  closure, exact I/O use, single-job execution, rollback, and stable derivation
  from two equal source locks.
- **Done when:** the static object is nonempty and constructible, row 1 no
  longer accepts a placeholder graph, and positive execution is gated only by
  the canonical external capture/host capabilities.

## Task 7 — integration and handoff

- **Files:** workflow GOAL/PLAN prose through `apply_patch`; Todium state only
  through the CLI.
- **Approach:** run focused and broad affected checks, refresh Graphify, verify
  the protected overlay, create Lore commits, and record revision-checked
  events/checkpoints without restamping stale historical evidence.
- **Verification:** full listed stable-snapshot commands and Todium doctor.
- **Done when:** all locally implementable Native V15 work is integrated and
  the next action is either the first real external capability replay or an
  exact proved repository/host blocker.
