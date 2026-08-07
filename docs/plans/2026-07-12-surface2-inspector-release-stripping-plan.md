# Surface 2 Inspector Release Stripping Implementation Plan

**Goal:** Remove Inspector executable code and scene metadata from release
Linux/Web artifacts while preserving the interactive devtool path.

**Execution:** Continue the approved Surface 2 goal solo in checkpointed
batches; subagents are forbidden by the user.

## Task 1 — Compile-time build feature

- **Files:** `compiler/internal/semantics/semantics_core.go`,
  `compiler/internal/lower/model/types.go`, lowerer implementation/tests.
- **Approach:** type-check `core.surface_inspector_enabled()` as a zero-argument
  Bool and lower it directly to `IRConstI32` from build options.
- **Verification:** focused lower tests for both dev and release constants.
- **Done when:** no runtime call/import represents the feature query.

## Task 2 — Executable reachability

- **Files:** compiler release tree-shake implementation and tests.
- **Approach:** compute conservative roots from main, exports, calls, symbol
  addresses and runtime string targets; preserve original order.
- **Verification:** unit graph plus imported-module native executable fixture.
- **Done when:** disabled Inspector marker is physically absent only in release.

## Task 3 — Native and Wasm codegen integration

- **Files:** native module worker and WASI/Web module collection paths.
- **Approach:** validate the complete program, then filter each module before
  executable codegen; do not filter object/library builds.
- **Verification:** generated Studio `--release` builds for Linux and Web.
- **Done when:** both binaries reject all Inspector payload markers.

## Task 4 — Studio helper isolation

- **Files:** Surface Studio template generator and template tests.
- **Approach:** isolate node/source/runtime snapshot work into Inspector-only
  helpers and place their calls behind the compile-time feature.
- **Verification:** normal Studio interaction trace plus release payload scans.
- **Done when:** dev Inspector still opens/selects/formats history while release
  contains none of its scene/source/timeline strings.

## Task 5 — Remove semantic schema residue

**Status:** completed.

- **Goal:** eliminate Inspector fields/cases from release `State/Action` schema.
- **Files:** generated Studio state/reducer/dispatcher/view contracts and schema
  assertions in `cli/cmd/tetra/tetra_suite_test.go`.
- **Approach:** move open/selected-key state and devtool commands to a
  runtime-owned `StudioInspectorController`; pass explicit devtool view inputs
  without altering semantic app state or persistence.
- **Verification:** release manifests have the production-only exact slot/action
  schema; dev pointer/value/timeline tests remain green.
- **Done when:** code, scene metadata and semantic manifests are all
  Inspector-free in release artifacts.
