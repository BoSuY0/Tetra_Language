# Tetra architecture

The CLI loads source and project settings. The compiler driver resolves modules, checks
the program, builds intermediate code, and selects the target emitter and linker.

| Area | Work |
| --- | --- |
| [Driver](../../compiler/driver/) | Sessions, cache, build plans, and reports |
| [Frontend](../../compiler/frontend/) | Source syntax, files, imports, and formatting contracts |
| [Semantic checks](../../compiler/sema/) | Types, ownership, effects, protocols, and generics |
| [Intermediate code](../../compiler/ir/) | Lowering, representation, and object records |
| [Optimization](../../compiler/opt/) | Passes, layout, and optimization levels |
| [Code generation](../../compiler/codegen/) | Machine code, Wasm, and target calling conventions |
| [Linking](../../compiler/link/) | Object formats, symbol resolution, and executable outputs |
| [Compiler runtime](../../compiler/runtime/) | Runtime objects, ABI checks, and host integration |
| [Targets](../../compiler/target/) | Target names, platform settings, and support levels |

The [CLI entry point](../../cli/cmd/tetra/) delegates to [commands](../../cli/internal/cmd/).
The compiler package at the module root retains its Go API and delegates to the driver.
Go embeds the Tetra runtime from [runtime/selfhost](../../runtime/selfhost/).

The frontend has no dependency on code generation. Semantic checks have no dependency on
linking. The [core library](../../lib/core/) has no dependency on
[tetra-surface](../../packages/tetra-surface/). Run `go run ./tools/cmd/dep-lint` from the
repository root to check these rules.

Build the compiler with `bash scripts/dev/bootstrap.sh`. Run `bash scripts/ci/preflight-fast.sh`
and `./tetra smoke --target linux-x64 --run=true` before broader checks. The
[portfolio](../../examples/README.md) builds and runs the six Phase 9 reference projects.

The `v1.0.0` Git tag retains the retired roadmap files and release snapshots. Check out an
individual file from that tag if you need to compare earlier evidence.
