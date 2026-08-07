# Native Toolchain V4 Rust archive profile implementation plan

**Goal:** Replace the impossible V3 terminal-Rust archive bound with a
versioned, exact, bounded V4 profile and resume the Native G0 command chain.
**Context:** The pinned Rust 1.97.1 archive has 323,914 entries; V3
`LARGE_SOURCE_V1` permits only 262,144.
**Execution:** Continue the existing single-agent `executing-plans` workflow;
subagents remain prohibited by the implementation prompt and repository
instructions.

## Task 1 — Freeze the counterexample and V4 authority

**Goal:** Make the architecture reopen reproducible and publish one bounded
successor decision without changing V3 bytes.

**Files:**

- inspect `docs/architecture/native_toolchain_capsule_v3.md`;
- add `docs/architecture/native_toolchain_capsule_v4.md`;
- modify `docs/architecture/ARCHITECTURE_FREEZE.md`;
- modify `docs/release/v1_0/technical_decision_ledger.md`;
- add a focused successor test under
  `tools/scriptstest/release_v10/` after confirming the existing V3 successor
  test conventions.

**Approach:** Encode the pinned archive size, digest, 323,914-entry type
inventory, three-alternative adjudication, selected
`RUST_1_97_1_SOURCE_V1` bounds, exact overridden argv/schema constraints,
unchanged V3 surfaces, invalidation set, and nonclaims. Verify V3 digest before
and after.

**Verification:** Focused Python successor test, SHA-256 replay, JSON/schema
parsing for every structured row, `git diff --check`.

**Done when:** V4 is the sole active Native Toolchain authority, V3 remains
byte-identical, and the counterexample plus chosen bounded repair are
machine-checked.

## Task 2 — Product Orchestration V4 mechanical successor

**Goal:** Move every generated consumer to the V4 authority without
restamping Product Orchestration V3.

**Files:**

- inspect `scripts/release/v1_0/product_orchestration_v3.py` and its test;
- add `scripts/release/v1_0/product_orchestration_v4.py`;
- add `scripts/release/v1_0/validate-v1-roadmap-v4.py`;
- add `tools/scriptstest/release_v10/product_orchestration_v4_successor_test.py`;
- add the V4 dependency projection and generated V4 contract/manifest files
  using the exact version progression established by the V2→V3 generator;
- preserve every V3 output byte.

**Approach:** Derive from the active V3 manifest as immutable predecessor,
preserve all 140 product and six bootstrap IDs and 286 phase nodes, replace
only native authority/profile/affected output content, recompute content and
source rows, and publish `v1-authority-manifest.v4.json` last.

**Verification:** V2 and V3 replay checks, V4 focused test, V4 validator,
manifest/content digest replay, zero phase cycles, exact identity counts.

**Done when:** V4 generation is current and reproducible while V2/V3 remain
immutable replay inputs.

## Task 3 — Migrate Native schemas, registry, and existing commands

**Goal:** Make the static G0 ABI consistently name V4 and the exact terminal
Rust profile before adding the extractor.

**Files:**

- modify `docs/contracts/release/rust-extracted-tree.v1.schema.json`;
- modify other Native 90-schema comments/constraints only where the V4
  successor explicitly invalidates them;
- modify `docs/release/v1_0/native-command-source-registry.v1.json`;
- modify `tools/cmd/bind-rust-stage0/main.go` and tests;
- modify `tools/cmd/capture-rust-bootstrap-metadata/main.go` and tests;
- modify `tools/scriptstest/release_v10/native_toolchain_v3_schema_closure_test.py`,
  renaming or successor-extending it only after checking all callers.

**Approach:** Close extracted-tree entry count and rows to 323,914, change row
4 argv to `RUST_1_97_1_SOURCE_V1`, recompute affected command/registry IDs,
change accepting/failure decision IDs to V4, and make metadata reject any
nonexact tree cardinality/counters. Preserve `STATIC_EXPECTATION`, null G0
producer/authority/source set, and zero evidence.

**Verification:** RED mutation tests for 262,144 and 323,913 rows; registry
expansion replay; schema closure; race/vet for rows 0 and 3.

**Done when:** No active local ABI still claims V3 or `LARGE_SOURCE_V1` for the
terminal Rust extraction path.

## Task 4 — Implement command row 4 Go extractor

**Goal:** Safely extract the exact Rust archive through fd-only transport and
emit the complete 323,914-row manifest.

**Files:**

- add `tools/cmd/derive-rust-source-tree/main.go`;
- add focused tests and minimal malicious archives under that package's
  `testdata/` only when binary fixtures are necessary;
- reuse the verified bounded RFC 8785 helper from
  `tools/internal/v1roadmapexec/canonical`.

**Approach:**

1. Parse the exact fd/argv profile and verify source-row/archive size/digest.
2. Implement a bounded xz/tar table pass supporting only the V4-approved
   USTAR/GNU-long-name/local-PAX surface.
3. Reject all forbidden entry types/metadata, path and collision attacks,
   limit violations, duplicates, and nonexact entry count before creating any
   output member.
4. Materialize directories and regular files descriptor-relative with
   `openat2` beneath fd 5; create admitted relative symlinks only after regular
   content is hashed and fsynced. Confirm the real archive contains no
   hardlink rows before deciding whether a hardlink creation arm is required.
5. Emit exact rows/counters/digests/stage0/IDs to fd 6; emit bounded failure to
   fd 7 and retain no accepting manifest on error.

**Verification:** Parser unit tests; traversal, absolute path, duplicate,
symlink escape, device/FIFO, malformed PAX, size/count overflow negatives;
race/vet; real pinned archive extraction with exact 323,914 inventory and
stage0 digest; descriptor-root escape checks.

**Done when:** The Go producer extracts the real archive and emits one
schema-valid manifest with no ambient paths or undeclared writes.

## Task 5 — Implement command row 13 independent Python replay

**Goal:** Supply the source-disjoint archive parser required by the frozen
independence gate.

**Files:**

- add `scripts/release/v1_0/verify-rust-source-tree-v1.py`;
- add focused Python tests under `tools/scriptstest/release_v10/`.

**Approach:** Use only Python standard-library xz/tar primitives in isolated
`-I -S` execution, read fds 3–7, independently derive the full row set and
identities, compare with candidate manifest, and write the exact report to fd
8. Do not share Go parser code, generated rows, or a digest-only comparison.

**Verification:** Mutate one row field at a time; test count/order/path/type/
stage0/aggregate/ID mismatches; replay the real archive and require equality
with row 4 output.

**Done when:** Both parsers independently agree on all 323,914 rows and every
containing identity.

## Task 6 — Resume remaining V1-000A command sources

**Goal:** Complete local rows 5 and 2 after the tree ABI is real, then bind all
remaining task-owned static objects.

**Files:**

- add `tools/cmd/derive-rust-vendored-closure/main.go` and tests;
- replace the existing historical
  `tools/cmd/capture-native-bootstrap-sources/main.go` profile only after
  preserving/porting any still-current callers;
- implement the remaining V1-000A static recipe, patch-set, repair-corpus and
  mutation objects named by Product Orchestration V4.

**Approach:** TDD each exact command transport. Row 5 reads only the extracted
tree fd and binds complete Cargo.lock/vendor/build-script/checksum/forbidden-
lookup closure. Row 2 remains the sole network owner and cannot emit accepted
site evidence without the typed external capability and leases.

**Verification:** Focused race/vet, offline Cargo closure negatives, local TLS
capture negatives, schema/registry replay, exact source closure hashes.

**Done when:** All V1-000A-owned command source bytes exist and pass local
checks; external capture remains an honest wait.

## Task 7 — G0 binding and downstream resume

**Goal:** Bind all fourteen actual command closures and resume the phase DAG
without fabricating runtime evidence.

**Files:** Use only the exact V4 output/command/evidence locators generated in
Task 2; investigate downstream row implementations before naming any new
support path.

**Approach:** Finish V1-000B/V1-000-owned command sources in registry order,
build through accepted A8 authoring Go/Python bindings, record actual source
and executable digests, run both command expanders and transport negatives,
then move the registry from `STATIC_EXPECTATION` to `G0_BOUND` only when all
14 rows and evidences are complete.

**Verification:** P339-S0/G0/G1 checks, all 83×2 mutation executions, schema
engines, command transports, no publication, clean integration verification,
Graphify update, Todium evidence/checkpoint.

**Done when:** Local G0 is complete and the scheduler can recompute the next
READY implementation node; capability-bound evidence phases remain waiting
until real receipts exist.
