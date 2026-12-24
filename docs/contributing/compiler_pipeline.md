# Compiler Pipeline Map

Status: contributor guide for navigating the current compiler/tooling layout.

This document is descriptive, not a language specification. Public behavior is
defined by the specs under `docs/spec/` and by release gates.

## Pipeline

All paths are below `tetra-compiler/`.

- **CLI dispatch:** `main.t4`, `driver/cli.t4` and `driver/command_flags.t4` parse the flags. The
  other modules of `driver/` implement the commands, projects and workspaces.
- **Source formats:** see `docs/spec/standard_library/t4_formats.md` for `.t4`, `.tetra`, `.t4i`
  and `.tobj`.
- **Frontend:** `frontend/` lexes and parses the sources, loads modules, imports and `.t4i`
  interfaces, and writes the frontend diagnostics.
- **Semantics:** `sema/` checks types, effects, capabilities, ownership, generics, protocols,
  actors and tasks.
- **IR:** `ir/` lowers checked programs, and `opt/` optimizes the result.
- **Backends:** `codegen/` emits x86, ARM, RISC-V, WebAssembly and shader code.
- **Objects and images:** `link/` reads and writes objects, links them and emits executables.
- **Runtime parts of the compiler:** `runtime/` holds files, digests, processes and the embedded
  toolchain.

A module may have a directory `NAME.parts/`. Its files belong to the same module.

## Hotspot Guidance

- Keep behavior-changing work in small focused slices with tests first.
- Large same-package splits are acceptable when they are mechanical and verified
  by focused package tests.
- Avoid changing IR emission order unless the corresponding verifier, backend,
  and smoke tests are updated together.
- Do not promote planned features by editing docs alone; update implementation,
  tests, feature registry, manifest, and release evidence in the same branch
  state.

## Useful Verification Commands

```sh
bash scripts/dev/verify run documentation
git diff --check
```
