# Tetra architecture

The [native CLI](../../tetra-compiler/main.t4) loads source and project settings.
The [pipeline](../../tetra-compiler/driver/pipeline.t4) resolves modules, checks the
program, builds intermediate code, and selects the target emitter and linker.

| Area | Work |
| --- | --- |
| [Driver](../../tetra-compiler/driver/) | Commands, projects, tests, formatter, LSP, reports |
| [Frontend](../../tetra-compiler/frontend/) | Tokens, syntax, files, imports and expressions |
| [Semantic checks](../../tetra-compiler/sema/) | Types, ownership, effects and protocols |
| [Intermediate code](../../tetra-compiler/ir/) | Lowering, representation and cleanup |
| [Optimization](../../tetra-compiler/opt/) | Passes, allocation and layout |
| [Code generation](../../tetra-compiler/codegen/) | Machine code and calling conventions |
| [Linking](../../tetra-compiler/link/) | Symbols, object formats, executables and Wasm |
| [Runtime](../../tetra-compiler/runtime/) | Host services, target selection and runtime providers |

On Linux x86-64, `bash scripts/dev/bootstrap.sh` verifies the Tetra seed and rebuilds
the compiler from source. It installs identical copies as `./tetra` and `./t` only after
the second and third stages match and pass the bootstrap checks. The standalone CLI
bundles the libraries, templates and providers in the
[toolchain index](../../tetra-compiler/runtime/toolchain.index). See the
[compiler guide](../../tetra-compiler/README.md) for the native test and rebuild commands.

## Reference compiler and repository checks

The [Go CLI](../../cli/cmd/tetra/) and [Go compiler](../../compiler/) remain available for
comparison and recovery. The native build, test runner and rebuild do not call them.
The Go API delegates to the [reference driver](../../compiler/driver/). Go embeds the
Tetra runtime from [runtime/selfhost](../../runtime/selfhost/).

The Go frontend has no dependency on code generation. Its semantic checks have no dependency
on linking. The [core library](../../lib/core/) has no dependency on
[tetra-surface](../../packages/tetra-surface/). The Go check `go run ./tools/cmd/dep-lint`
verifies these rules.

Run `bash scripts/ci/preflight-fast.sh` before broader repository checks. This step needs Go.
To run the native smoke tests, use `./tetra smoke --target linux-x64 --run=true`. The
[portfolio](../../examples/README.md) builds and runs the six Phase 9 reference projects.

The `v1.0.0` Git tag retains the retired roadmap files and release snapshots. Check out an
individual file from that tag if you need to compare earlier evidence.
