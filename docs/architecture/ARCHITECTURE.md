# Tetra architecture

The [native CLI](../../tetra-compiler/main.t4) loads source and project settings.
The [pipeline](../../tetra-compiler/build/pipeline.t4) resolves modules, checks the
program, builds intermediate code, and selects the target emitter and linker.

Each folder is a layer. A module may import its own layer and the ones below it in this table.
The test `compiler_layers` checks this with [the list of layers][layers].

| Layer | Work |
| --- | --- |
| [Commands](../../tetra-compiler/commands/) | Command line, formatter, LSP, tests and reports |
| [Build](../../tetra-compiler/build/) | Projects, packages, caches and the pipeline |
| [Code generation](../../tetra-compiler/codegen/) | Machine code and calling conventions |
| [Linking](../../tetra-compiler/link/) | Symbols, object formats, executables and Wasm |
| [Optimization](../../tetra-compiler/opt/) | Passes, allocation and layout |
| [Checks](../../tetra-compiler/check/) | Syntax, types, ownership, effects and lowering |
| [Base](../../tetra-compiler/base/) | Files, processes, text, formats and targets |

The [runtime](../../tetra-compiler/runtime/) holds the source that the compiler adds to user
programs. No layer may import it. It also holds the indexes of the embedded files.

[layers]: ../../tools/native_boundaries/layers.entries

On Linux x86-64, `bash scripts/dev/bootstrap.sh` verifies the Tetra seed and rebuilds
the compiler from source. It installs identical copies as `./tetra` and `./t` only after
the second and third stages match and pass the bootstrap checks. The standalone CLI
bundles the libraries, templates and providers in the
[toolchain index](../../tetra-compiler/runtime/toolchain.index). See the
[compiler guide](../../tetra-compiler/README.md) for the native test and rebuild commands.

## Repository checks

The compiler has no dependency on Go. The [core library](../../lib/core/) has no dependency on
[tetra-surface](../../packages/tetra-surface/).

Run `bash scripts/ci/preflight-fast.sh` before broader repository checks. To run the native
smoke tests, use `./tetra smoke --target linux-x64 --run=true`. The
[portfolio](../../examples/README.md) builds and runs the reference projects.
