# v1 Scope Freeze Decisions: Backend, Stdlib, UI

Date: 2026-04-26

This document closes historical backend, stdlib, and UI implementation items by
explicit v1 scope-freeze decisions now summarized by `docs/spec/v1_scope.md`.

It records scope decisions only.

## Decision Labels

- `implemented-now`: completed now in this v1 closure pass.
- `defer post-v1`: intentionally out of v1 scope; revisit in post-v1 planning.
- `block behind prerequisite`: do not start implementation until prerequisites
  are complete, then re-evaluate status.

## Classification Summary

- `implemented-now`: none.
- `defer post-v1`: stdlib promotions (`collections` through `crypto`), UI syntax
  spec authoring.
- `block behind prerequisite`: backend debug/release coverage, WASM
  implementation/smokes, and UI implementation/backends/smokes.

## TODO 12 (Backends/ABI) Unresolved Items

- **Item:** Add debug info support.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** Target-specific debug-info contract is finalized for native + WASM backend
    outputs and covered by backend tests.
  - **Intended future gate command(s):** `go test ./compiler/... -run
    'Target|WASM|ABI|Object|Link|Cache|Deterministic'`; `bash scripts/release/v1_0/gate.sh`

- **Item:** Add release optimization coverage.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** Release-profile codegen/runtime expectations are specified and exercised
    with deterministic regression coverage.
  - **Intended future gate command(s):** `bash scripts/ci/test-all.sh --full`; `bash
    scripts/release/v1_0/gate.sh`

- **Item:** Implement `wasm32-wasi` target parsing as supported only after backend exists.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** `wasm32-wasi` backend path emits real artifacts and target metadata
    validation no longer treats the target as planned-placeholder state.
  - **Intended future gate command(s):** `./tetra targets --format=json`; `./tetra smoke --target
    wasm32-wasi --run=false`; `bash scripts/release/v1_0/gate.sh`

- **Item:** Implement `wasm32-wasi` codegen/object/link/run path.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** WASI codegen + packaging + runner integration are complete for the
    architecture contract in `docs/backend/wasm_architecture.md`.
  - **Intended future gate command(s):** `./tetra smoke --target wasm32-wasi --run=false`; `./tetra
    smoke --target wasm32-wasi --run=true`; `bash scripts/release/v1_0/gate.sh`

- **Item:** Implement `wasm32-web` codegen/package path.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** `wasm32-web` module + deterministic loader output exist and follow the
    `tetra_web_v1` import contract.
  - **Intended future gate command(s):** `./tetra smoke --target wasm32-web --run=false`; `bash
    scripts/release/v1_0/gate.sh`

- **Item:** Add smoke coverage for both WASM targets.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** Both WASM targets are implemented and release harness can execute required
    WASI/web smoke checks.
  - **Intended future gate command(s):** `./tetra smoke --target wasm32-wasi --run=false`; `./tetra
    smoke --target wasm32-web --run=false`; `./tetra smoke --target wasm32-wasi --run=true`; `bash
    scripts/release/v1_0/gate.sh`

## TODO 13 (Stdlib) Unresolved Items

- **Item:** Promote stable stdlib modules: `collections`, `strings`, `slices`, `math`, `IO`,
  `filesystem`, `networking`, `async`, `sync`, `testing`, `serialization`, `time`, `crypto
  interfaces`.
  - **Decision:** `defer post-v1`
  - **Prerequisite(s):** Post-v1 module-promotion slices are approved and each promoted module lands
    with stable API docs/doctests/examples/effects metadata and API-diff metadata in `lib/core`.
  - **Intended future gate command(s):** `./tetra fmt --check lib`; `go run ./tools/cmd/gen-docs lib
    > reports/stdlib-api-docs.md`; `go run ./tools/cmd/validate-api-docs --docs
    reports/stdlib-api-docs.md`; `go run ./tools/cmd/gen-manifest -o reports/manifest.json`; `go run
    ./tools/cmd/validate-manifest --manifest reports/manifest.json`; `go run ./tools/cmd/verify-docs
    --manifest docs/generated/manifest.json`; `bash scripts/release/v1_0/gate.sh`

## TODO 15 (UI) Unresolved Items

- **Item:** Write a UI syntax/spec document before implementation.
  - **Decision:** `defer post-v1`
  - **Prerequisite(s):** Post-v1 UI language design slice is approved with parser + semantics
    sign-off and release-check expectations.
  - **Intended future gate command(s):** `go run ./tools/cmd/verify-docs --manifest
    docs/generated/manifest.json`; `bash scripts/release/v1_0/gate.sh`

- **Item:** Implement `view`, `state`, binding, events, commands, typed style, accessibility
  metadata.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** UI syntax spec is accepted and UI type/effect/diagnostics contracts are
    finalized.
  - **Intended future gate command(s):** `bash scripts/ci/test-all.sh --full`; `bash
    scripts/release/v1_0/gate.sh`

- **Item:** Add web backend through `wasm32-web`.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** `wasm32-web` backend path from TODO 12 is real and UI runtime/web bindings
    are defined.
  - **Intended future gate command(s):** `./tetra smoke --target wasm32-web --run=false`; `bash
    scripts/release/v1_0/gate.sh`

- **Item:** Add native shell backend.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** Native shell ABI/runtime contract and host-shell harness are finalized for
    mandatory host targets.
  - **Intended future gate command(s):** `bash scripts/ci/test-all.sh --full`; `bash
    scripts/release/v1_0/gate.sh`

- **Item:** Add web UI smoke app.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** UI web backend exists and browser-automation smoke harness is wired into
    the release gate.
  - **Intended future gate command(s):** `bash scripts/release/v1_0/gate.sh`

- **Item:** Add native shell UI smoke app.
  - **Decision:** `block behind prerequisite`
  - **Prerequisite(s):** Native shell backend exists and native shell smoke harness is wired into
    the release gate.
  - **Intended future gate command(s):** `bash scripts/release/v1_0/gate.sh`
