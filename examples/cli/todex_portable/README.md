# Portable Todex example

The signed [app.tdx](app.tdx) contains one program, its stdout permission, a
verified literal borrow, and the `green` shader. Its SHA-256 is:

```text
48c177ad51ce1b877ec407994dee602bdf42ba2db0c907fc3e5cb797195d8e4f
```

From the repository root, materialize the fixture without using its source:

```sh
./tetra materialize examples/cli/todex_portable/app.tdx --target linux-x64 -O1 -o app
./tetra materialize examples/cli/todex_portable/app.tdx --target linux-arm64 -o app-arm64
./tetra materialize examples/cli/todex_portable/app.tdx --target wasm32-wasi -o app.wasm
```

Materialization writes shader sidecars to `<output>.render/`. Select `--render
spirv` for Vulkan, `--render cpu` for a host C compiler, or `--render none` for
the executable only. The host code in this example does not call the shader.

To run the fixture, pin its example signer. The permission card displays the
signed `allow: io` grant. Linux x64 applies a syscall filter before entry.

```sh
signer=9354477f6c12fb8bf5ca55cf0ce15d09d7adb2a58519a01be86c047243a00832
./tetra run examples/cli/todex_portable/app.tdx --trust-signer "$signer"
```

Build with your own local development key to use adaptive optimization:

```sh
./tetra build --emit todex -o local.tdx examples/cli/todex_portable
./tetra run local.tdx --adaptive-opt
./tetra run local.tdx
./tetra run --watch examples/cli/todex_portable
```

Build uses a private Ed25519 seed in the user cache by default. To supply a
different identity, use `--sign-key` with a private file that contains a raw
32-byte seed. The same checked program and seed produce identical bytes.

On Linux x64, the first adaptive run collects counters at `-O1`. After the
program returns, a separate compiler process publishes an `-O3` artifact
tuned to the host CPU. A later run uses the new artifact from the cache.
Watch mode rechecks the source and relinks changed native functions. It reuses
objects for unchanged functions.

Run `python3 examples/cli/todex_portable/verify.py` after bootstrapping
`./tetra`. The test uses a private cache and checks one signed bundle across
all three targets. It runs ARM64 under QEMU when installed, and WASI under
Wasmtime or Node when installed.

The initial TSIR profile accepts fixed-width 32-bit scalar host code, closed
scalar generic instances, literal stdout, and pure RenderIR. It rejects
allocation, pointer operations, foreign calls, target guards, and unsupported
capabilities. Foreign-signer execution and adaptive profiling currently
require Linux x64.

The Capsule points to `main.t4src` because the current source formatter
does not preserve shader annotations.
