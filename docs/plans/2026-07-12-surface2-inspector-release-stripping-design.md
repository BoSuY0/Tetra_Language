# Surface 2 Inspector Release Stripping Design

## Context and approved requirement

The approved W11 contract requires the live Inspector to exist in developer
builds and to be compile-time removable from release Linux/Web binaries. Runtime
visibility flags are insufficient because they retain code, strings, scene
metadata and initialization work.

## Observed compiler boundaries

- `BuildOptions.ReleaseOptimize` already selects a distinct build/cache tag.
- Lowering owns builtin expansion and can emit a literal IR constant without a
  runtime ABI import.
- Native codegen compiles modules independently; WASI/Web collect module IR
  before relocation.
- IR contains direct calls, symbol-address references and exact string targets
  used by runtime dispatch. These are the conservative executable reachability
  roots in addition to `main` and explicit exports.

## Considered approaches

1. **Runtime Inspector flag** — rejected: no compile-time removal and non-zero
   release RAM/CPU/string metadata.
2. **Separate duplicated Studio release source** — rejected: renderer/reducer
   drift and two delivery paths would undermine canonical evidence.
3. **Compiler build-feature constant plus release reachability** — selected.
   `core.surface_inspector_enabled()` lowers to `true` in normal/dev builds and
   `false` under `ReleaseOptimize`. Inspector-only calls sit behind this
   constant. After optimization, executable reachability filters functions per
   module before native or Wasm codegen.

## Reachability and safety

Roots are:

- the canonical main function;
- all explicit `@export` functions;
- functions reached through `IRCall`;
- functions whose address is taken through `IRSymAddr`;
- exact function names stored through `IRStrLit` for actor/runtime dispatch.

Filtering preserves source order and is executable-only. Object/library builds
retain public module surfaces. Validation and memory evidence run on the full
lowered program before codegen filtering, so release pruning cannot fabricate
proof by deleting a failing function.

## Studio integration

Inspector node drafting, source metadata, snapshot initialization, formatting
and timeline capture live in helper call graphs. Production view/runtime calls
those helpers only behind the compile-time feature. Release Linux and Web scans
must reject the panel text, source path, formatted field prefixes and timeline
payload.

## Semantic-schema boundary

Inspector open/selected-key state and devtool commands live in a separate
runtime-owned `StudioInspectorController`. The application `State/Action`
schema therefore contains only production semantics; release manifests report
the exact 14 state slots and 19 actions without post-build rewriting.

## Verification

- compile-time constant lowering in both modes;
- imported-module reachability and runtime-string roots;
- native dev marker present / native release marker absent;
- generated Studio release Linux and Web payload scans;
- normal dev Inspector pointer/value/timeline trace remains interactive.
