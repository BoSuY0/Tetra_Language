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
./tetra materialize examples/cli/todex_portable/app.tdx --target wasm32-web -o web.wasm
```

Native and WASI materialization write shader sidecars to `<output>.render/`.
Select `--render spirv` for Vulkan, `--render cpu` for a host C compiler, or
`--render none` to omit the shaders. Browser materialization includes WGSL in
the Wasm module and writes the standard JavaScript loader. The example does
not call the shader.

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
all four targets. It runs ARM64 under QEMU when installed, WASI under Wasmtime
or Node, and the Web module under Node.

TSIR accepts 32- and 64-bit scalar values, closed scalar generic instances,
literal stdout, and pure RenderIR. It supports bounded buffers on Linux x64
and WebAssembly. These include borrowed text, read-only windows, and owned
slices with 1-, 2-, or 4-byte elements. TSIR rejects raw pointer operations,
foreign calls, target guards, and unsupported capabilities. A Capsule can
grant `surface` for typed window and input operations. Linux runs that grant
only for local signers without `--sandbox on`. Foreign-signer execution and
adaptive profiling currently require Linux x64.

For an interactive window, use `core.surface_wait_frame(request)` between
frames. Pass three i32 words: command 4, the window handle, and the native
timeout in milliseconds. On the web this yields to the next animation frame
through JS Promise Integration. A nonblocking packet exchange does not wait.
See the [window example](../../../compiler/driver/materialize/testdata/surface_window/main.t4).
The example opens a window, checks its geometry, waits, and closes it.
It does not use the Studio renderer.

To run the same signed window in Linux and Chromium, set
`TETRA_SURFACE_TEST_CLI` to the absolute path of the bootstrapped CLI and
run `TestSurfaceWindowTodexRoundTrip` in the `wasm32_web` test package.
The test requires a display, a Vulkan driver, Chromium, and Node.

The Capsule points to `main.t4src` because the current source formatter
does not preserve shader annotations.
