# Native Tetra compiler

Run these commands from the repository root on Linux x86-64. The host needs Bash, GNU
coreutils, binutils, diffutils, gzip, grep and flock (util-linux). The default bootstrap,
application builds, test runner and compiler rebuilds work offline without Go.

## Build and rebuild

The same command builds a fresh checkout or rebuilds after editing the compiler:

```sh
bash scripts/dev/bootstrap.sh
./t doctor
./tetra check -I . tetra-compiler
./t test examples/cli/smoke/basic/tooling_tests.tetra
./tetra run -O3 -I . examples/cli/numerics/scalar_arithmetic.tetra
```

The script checks both SHA-256 values in `tetra-compiler/seed/linux-x64.sha256` before
running the unpacked Tetra compiler. It builds stage 1 from source. Stages 2 and 3 also
use `--bundle-toolchain` to include the standard library, templates and runtime providers.
The compiler processes have an empty `PATH`. The script checks the static ELF images,
compares stages 2 and 3 byte for byte, runs a compiled program and runs a native test.
Only then does it replace `./tetra` and `./t` with identical copies. A missing or corrupt
seed stops the build. It never selects the old launchers or Go as a fallback.

To rebuild from an existing trusted native compiler without changing the launchers:

```sh
mkdir -p .cache
work=$(mktemp -d "$PWD/.cache/native-XXXXXXXX")
TETRA_STAGE0="$PWD/tetra" bash scripts/dev/bootstrap.sh --self-host -o "$work/tetra"
cmp ./tetra "$work/tetra"
```

Compare binaries built from the same sources and assets, without optional UPX packing.
Use a new file in an existing directory for `--self-host -o`. The seed override must be
a trusted executable: ELF checks do not authenticate its origin.

The installed compiler verifies bundled assets on access. A plain `build tetra-compiler`
creates a compiler for use with the source tree. A standalone build needs the bundle.
For asset maintenance, `python3 -B scripts/tools/selfhost_assets.py` checks the catalogs
and pins. After reviewing changed inputs, use `--emit library`, `--emit standard` or
`--emit toolchain` to print the corresponding index. Update the matching SHA-256 in
`frontend/providers.t4` or `runtime/bundle.t4`. Regenerate the toolchain index last.
Run the check again before rebuilding.

## Test the checkout

To run the Tetra tests with the installed compiler, use:

```sh
./t test lib examples packages
```

This checks the standard library, examples and packages without Go. At the migration
baseline, these directories contain 48 tests in 24 modules. For machine-readable
results, add `--report=json` before the directory names.

## Verify the bootstrap

Use the full native suite to verify a compiler change without replacing either launcher:

```sh
bash scripts/dev/bootstrap.sh --self-host-check
```

Run as a normal user. The suite also needs Node.js, Python 3, Git, ripgrep, a C toolchain, GDB, LLVM
(`llvm-readobj` and `llvm-objdump`), OpenSSL, curl, bubblewrap (with user namespaces), the
OpenSSH SFTP client and server, socat, PostgreSQL server tools,
SQLite 3, libatomic and QEMU for x86-64 and AArch64. The suite starts local services and a local
database. It checks the PE and Mach-O formats without needing Windows or macOS.

For Windows execution under Wine and the additional QEMU guests:

```sh
TETRA_SELFHOST_CROSS=1 TETRA_SELFHOST_WINE=1 bash scripts/dev/bootstrap.sh --self-host-check
```

Set `TETRA_QEMU_RV32`, `TETRA_QEMU_RV64` and `TETRA_QEMU_LINUX_RV64` to override
`qemu-system-riscv32`, `qemu-system-riscv64` and `qemu-riscv64`. For the MPS2 AN386
board, `TETRA_QEMU_CORTEX` defaults to `qemu-system-aarch64`. Run only trusted fixtures
with `--semihosting`: those guests have access to host I/O.

For the frozen compatibility audit and the isolated no-Go rebuild, use:

```sh
python3 -B scripts/tests/selfhost_parity.py ./tetra --reviewed --jobs 3
python3 -B scripts/tests/selfhost_clean.py
```

The first command checks both verdict maps against [the migration record](MIGRATION.md).
It needs the frozen inputs, including Go test sources, but never runs Go. It checks Linux
executable layouts and uses Node.js to validate the Wasm modules without running them. Omit
`--reviewed` to fail on any raw difference. The second requires Bubblewrap and local desktop
libraries. It rebuilds in a private filesystem and checks both launchers outside the checkout.

## Reference and recovery only

If no trusted native seed is available, use Go 1.26.5 and the reference sources. The first
command below builds a separate Go CLI. That CLI builds an unbundled native seed. Use the
seed to check the normal rebuild, then compare it with the full Go-seeded verification:

```sh
mkdir -p .cache
work=$(mktemp -d "$PWD/.cache/recovery-XXXXXXXX")
bash scripts/dev/bootstrap.sh --go-seed -o "$work/go-cli"
"$work/go-cli" build --memory-runtime-v2 -o "$work/stage1" tetra-compiler
TETRA_STAGE0="$work/stage1" bash scripts/dev/bootstrap.sh --self-host -o "$work/candidate"
sha256sum "$work/candidate"
bash scripts/dev/bootstrap.sh --reference-check "$work/go-cli"
```

The candidate hash must match both printed stage 2 and stage 3 hashes. None of these commands
installs the Go CLI. To install after verification, run
`TETRA_STAGE0="$work/candidate" bash scripts/dev/bootstrap.sh`. Restore a damaged repository
seed and its checksum file from a trusted copy before the next default rebuild.

## Try a native build

Builds can replace unchanged outputs they generated. Use a fresh directory for these examples.

```sh
mkdir -p .cache
work=$(mktemp -d "$PWD/.cache/native-XXXXXXXX")
bash scripts/dev/bootstrap.sh --self-host -o "$work/tetra"
"$work/tetra" check -I . tetra-compiler
"$work/tetra" prove examples/cli/contracts/main.t4
"$work/tetra" run testdata/selfhost/collections.t4 -I . -- Tetra
"$work/tetra" fmt --check tetra-compiler/main.t4
"$work/tetra" interface -o "$work/recursive.t4i" testdata/selfhost/recursive.t4
```

Use `-I .` to resolve repository libraries. `run` uses an in-memory Linux executable.
`fmt FILE` writes to stdout. To start the language server, use `lsp --stdio`.
For workspace navigation, rename, and optional incremental checks see
[the service workspace guide](../tools/backend_workspace/README.md).

## Native language coverage

The hosted x64 backend supports scalar floating point, optional defaults, ordered
named arguments, tuples, typed error propagation and scoped raw allocations. It also
supports integer ranges in matches, inclusive loops, guard bindings and lazy `??`.
Fields in record initializers can appear in any order. Expressions run in source order.
Generic functions, extensions and protocol implementations can constrain multiple type
parameters. Concrete implementations bind associated types by name.
The Linux test runner isolates each selected test in a child process. Check the number
of tests run when using a filter. The compiler emits direct Linux calls for synchronous
descriptor reads and writes without requiring the actor scheduler.

On Linux x64 the cooperative scheduler supports task groups, deadlines, cancellation
and scoped futures. Use `--deterministic-clock` for logical scheduler deadlines.
Real descriptor waits require the default monotonic clock. The compiler checks worker
arguments, results and access to shared mutable globals. There are at most 131072 jobs
between opening the first scope and closing the last. An expired ticket returns `unavailable`.

Native Linux threads copy scalar arguments and records made of scalars into the
worker stack. Scoped channels move messages through a bounded queue. The scope
waits for its workers before clearing the queue. Closing the scope invalidates its
channel tickets. The Linux linker accepts `-l atomic` for system atomics.

To exercise actual UI motion and geometry code without a window:

```sh
"$work/tetra" run -O3 -I . -I packages/tetra-surface -I packages/tetra-ui \
  testdata/selfhost/motion.t4
```

## Linux x64 applications

The native compiler can build Studio and Levels from their Capsule directories:

```sh
"$work/tetra" build examples/apps/tetra_studio -o "$work/studio"
"$work/tetra" build examples/apps/surface_levels -o "$work/levels"
bash packages/tetra-surface/tests/check_studio.sh --levels "$work/levels"
bash packages/tetra-surface/tests/check_studio.sh "$work/studio"
```

The root must list each local package, its exact version and its directory. The compiler
checks package identities, versions and root grants for C imports. Sibling `.parts/*.t4`
files are loaded in filename order and must declare the same module. Use `--emit render-ir`
to inspect shaders, `--emit spirv` for GPU code, and `--emit shader-c` or `--emit shader-obj`
for the CPU path. For example:

```sh
"$work/tetra" build --emit spirv --shader-entry=tint --shader-gpu \
  --shader-pixel-format=rgba8unorm -o "$work/tint.spv" testdata/selfhost/color.t4
```

The native linker verifies the SHA-256 of the existing Linux Surface object before
linking it. The object comes from the C platform provider; it is not a compiler or a
Go runtime. The resulting apps use the system Wayland, X11, font and graphics libraries.
The two nested Wayland checks above exercise real windows and enforce a separate RSS
limit. A successful bootstrap alone does not verify interactive rendering or that limit.

For the System V C ABI, native builds support passing and returning `repr(C)` records,
including mixed integer and floating-point fields, and direct function callbacks.

```sh
"$work/tetra" run -I . examples/cli/ffi/c_boundary.tetra
"$work/tetra" build -I . -l c -l m -l sqlite3 examples/cli/ffi/system_libraries.tetra \
  -o "$work/libraries"
"$work/libraries"
```

## Portable programs

Use `targets` for the release targets or `targets --experimental` to include the additional
RISC-V and Cortex-M targets. Check the target ABI and host requirements before execution.

```sh
"$work/tetra" build --emit render-ir -o "$work/color.json" testdata/selfhost/color.t4
"$work/tetra" build --emit todex -o "$work/app.tdx" testdata/selfhost/spans.t4
"$work/tetra" materialize "$work/app.tdx" --target linux-x64 -o "$work/app"
"$work/tetra" materialize "$work/app.tdx" --target wasm32-web -o "$work/app.wasm"
"$work/app"
node testdata/selfhost/web.mjs "$work/app.wasm" 'bounded buffers'
```

Use `--emit tsir` for the unsigned payload. The encoder supports scalar function
signatures, bounded buffers, read views, service units and shader units. It checks memory facts when
loading a signed Todex. Direct `run --trust-signer sha256:HEX FILE.tdx` requires a
signer fingerprint obtained independently of the file. A valid signature alone does
not establish trust. Build and run local development artifacts only.

## Services and history

Start the supervisor in the foreground. It selects the only service with no incoming calls.
To run separate processes over mutual TLS, replace `local` with `cluster`.

```sh
shop=examples/econet/shop_mesh
"$work/tetra" net up --workspace "$shop" --topology=local
```

From a second shell at the repository root, set `work` and `shop` to the same paths.
Run `"$work/tetra" net call --workspace "$shop" checkout 42 4` to get `28`.
Use `net status` or `net trace` with the same workspace for JSON health data or events.
From inside that workspace you can omit `--workspace`. `net deploy` replaces the managed
generation only after checking compatibility and probing the new services.

For a Capsule, use `eco commit --root DIR -m MESSAGE`, `eco log --root DIR`,
`eco branch --root DIR NAME` and `eco diff --root DIR BEFORE AFTER`. After resolving
both versions in the working tree, use `eco merge --root DIR --resolved NAME`.
Each write uses a fresh development identity by default. For a single-signer test
history, pass `--dev-seed-stdin` to each write with exactly 32 bytes from the same
disposable test seed. Never use a production key. Native `eco push`, `mirror` and
`pull` take `--root DIR --trust-signer sha256:HEX PACK`. Use the SHA-256 digest of the
expected signer's public key. `PACK` is a local file, an `https://` URL or an
`ssh://[user@]host/absolute/path` URL. HTTPS uses the system curl, checks certificates
and rejects redirects and URL credentials. SSH uses the system SFTP client in batch
mode and requires an already trusted host key. Push and mirror write the destination.
Pull verifies the objects, signatures and compatibility before moving the branch.

The native mesh compiles service sources directly. Use `build --emit todex` on the gateway
to package its service dependencies. For programs that require a privacy broker, supply
the trusted provider with `--runtime-object FILE`. Missing or invalid providers stop the build.
When finished, remove only the private directories you created for these examples.
