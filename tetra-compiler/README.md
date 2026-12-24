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
Only then does it replace `./tetra` and `./t` with identical copies. A launcher that already has
these bytes stays as it is. A missing or corrupt seed stops the build. It never selects the old
launchers or Go as a fallback.

The compiler syncs every output, so files that live for seconds would still wear out an SSD. The
script therefore builds in `/dev/shm` and uses `.cache/` only without enough memory. Do the same
with programs of your own that you delete afterwards, and remove their directory at the end.

To rebuild from an existing trusted native compiler without changing the launchers:

```sh
work=$(mktemp -d /dev/shm/tetra-native-XXXXXXXX)
TETRA_STAGE0="$PWD/tetra" bash scripts/dev/bootstrap.sh --self-host -o "$work/tetra"
cmp ./tetra "$work/tetra"
rm -r "$work"
```

Compare binaries built from the same sources and assets, without optional UPX packing.
Use a new file in an existing directory for `--self-host -o`. The seed override must be
a trusted executable: ELF checks do not authenticate its origin.

The installed compiler verifies bundled assets on access. A plain `build tetra-compiler`
creates a compiler for use with the source tree. A standalone build needs the bundle.
For asset maintenance, the [Tetra generator](../tools/native_assets/README.md) checks the
catalogs and pins. The reference remains `python3 -B scripts/tools/selfhost_assets.py`.
After reviewing changed inputs, use `--emit library`, `--emit standard` or
`--emit toolchain` to print the corresponding index. Update the matching SHA-256 in
`frontend/providers.t4` or `runtime/bundle.t4`. Regenerate the toolchain index last.
Run the check again before rebuilding.

## Test the checkout

To run the Tetra tests with the installed compiler, use:

```sh
./t test --require-tests lib examples packages
```

This checks the standard library, examples and packages without Go. At the migration
baseline, these directories contain 48 tests in 24 modules. For machine-readable
results, add `--report=json` or `--report=toon` before the directory names.
With `--require-tests`, an empty selection returns status 2 after writing the report.
This applies to the entire selection, so a file with no matching tests is fine.
Without this flag an empty selection still succeeds. A test failure returns status 1.
Filtered reports keep each declaration's original file index, even if earlier cases did not run.

```sh
./t test --list --report=json --require-tests examples lib packages
./t test --jobs=4 --timings --test-cache --require-tests examples lib packages
```

`--list` checks the selected source files without generating or running test programs.
For retained sources use `--test-bundle` from the image root. This bounds automatic
manifest and provider discovery to the working tree. Local catalogs must match
the compiler pins. Missing catalogs can come from the bundled compiler.
With a target and no paths it lists the current directory, even outside a Capsule.
It does not probe target runners and rejects explicit target suites.
The `tetra.test.inventory.v1` report lists filenames, original indices, names and
`inputs_sha256` digests. Each digest covers the ordered module and fragment contents
loaded by the frontend, including transitive imports. A list is not a pass report.

For native mutation checks, use `test --list --report=json --test-graph --test-mutations FILE`.
Use the project-relative path from the unfiltered test graph. The
`tetra.test.mutations.v1` graph adds typed sites per compilation unit, with byte offsets
relative to that file, including when it is a module fragment. A unit with no such sites
has an empty array. For Linux x64 execution, `test --report=json --test-products` adds
`product_sha256` to each file summary. It hashes the test executable before running it.
The [test core](../tools/native_verify/README.md) uses these sites in `verify mutate`.

`--test-package` opts into shared runners for cache-eligible Linux x64 source
tests and benchmarks. It does not enable caching. Omit it to use file mode.
Inventory, graph and target suites do not accept it. For example:

```sh
./t test --test-package --timings --report=json --test-products packages
```

The driver groups adjacent selected files in path order. A primary and matching
`.parts` files share a runner. Separate modules can share one when they are
direct `tests/NAME.t4` members of the same Capsule with `source "."`, start
with `module tests.NAME`, have the same single `import NAME as ALIAS` and use
only simple tests, benchmarks and private functions. Each module keeps its own
namespace. Modules with parts, initializers, attributes or more complex headers
stay separate. The planner limits each such group to 32 modules of at most
64 KiB each. It also splits groups above 4,096 potential cases.

With `--timings`, the driver reports source counts, compatible runs, additional
modules sharing a runner and capacity splits. Cache counters count runners.
If a group fails compilation before execution, the driver reports the fallback
and retries its files separately. It never retries a running test. Per-file
indices, output order and fresh processes are the same in both modes.

`--jobs` is an upper bound of 1–4. For a single file the CLI compiles directly
and runs separate cases in parallel. For multiple files it schedules at most two
file workers, each running its own cases serially. When a worker finishes, the next
file or case can start before earlier jobs finish. Reports and captured streams
stay in source order. If delayed output reaches 16 MiB, the supervisor admits
only work needed to drain the backlog. It keeps reading active pipes.

On Linux x64 the source test driver reserves four compiler slots across the tree.
The supervisor and file workers leave room for one nested compiler command.
A nested command can compile one file directly. If it also needs a compiler worker
(for example, a nested multi-file run), use `--jobs=1` on the outer test command.
If no worker slot is available the nested command fails before scheduling its files.
Target and dependency builds use at most three workers plus their supervisor.

The budget uses one inherited sealed descriptor in the range 48–51. Keep that descriptor
open across nested launches. The [process library](../docs/spec/standard_library/stdlib.md)
coordinates launches of the same compiler before exec. A copied native compiler checks
the budget on entry. This is cooperative admission, not an OS limit on arbitrary programs.

`--timings` writes nanoseconds, worker count, cache hits and cache-eligible runner
count to stderr. Eligibility describes the build inputs even when caching is off.
For a failed case, `first_failure_ns` measures time from discovery start until the
first failure diagnostic is sent. Parallel file workers buffer diagnostics until the
parent replays them. Compilation and execution are sums across workers. Parent wait
overlaps both, so do not add these to wall time.

`--test-cache` opts into the private `tetra/test-runners` directory under the user
cache. It reuses Linux x64 programs after frontend checks, never results. The key
includes compiler bytes, target, build arguments, working directory, ordered source
paths and test ordinals, resolved input paths, import edges and source contents. Changing
`--jobs`, `--timeout`, `--report`, `--format`, `--nocapture`, `--timings`,
`--require-tests`, `--test-schedule` or `--test-products` alone does not invalidate a runner.
Changing the filter still does. Each case starts in a fresh process, even on a hit.
If a runner is damaged, the compiler rebuilds it. Cache refusals go to stderr.
Other targets, external link inputs and profile builds bypass this cache.
These source options do not apply to target suites such as `--abi`.

### Measured scheduling

For cache-eligible Linux x64 source tests and benchmarks, run the same command twice:

```sh
./t test --test-schedule --timings --jobs=4 --require-tests examples lib packages
```

The first run uses source order. With matching history, the next run starts longer
units first. With one unit, it schedules individual cases instead. Source index breaks
ties. After two smaller jobs pass a waiting job at the head, the scheduler reserves
space for it. After four bypasses the earliest pending source takes priority.
Only dispatch order changes. Omit `--test-schedule` to restore the default queue.
Runner reuse needs the separate `--test-cache` option.

The default admission budget is 2097152 KiB (`TETRA_TEST_MEMORY_KIB`). Without
measurements, allow 716800 KiB per unit or 65536 KiB per case. A positive
`TETRA_TEST_RESERVE_KIB` replaces these defaults and sets a minimum for each job.
A request larger than the budget stops the command before dispatch. The budget covers
estimates for active jobs. Linux reports the largest individual peak resident set
among a worker and its reaped children. This does not bound total physical memory.

The private user cache under `tetra/test-schedules` holds up to 256 profiles of
at most 4 MiB each. The driver checks the compiler, arguments, working directory,
target, grouping and source inputs. Missing, incomplete or stale measurements
(including those older than seven days) restore source order. A timeout or signal
prevents publication. Duration averages the previous estimate and latest sample.
Memory uses the greater of the latest peak and 75% of the previous estimate.
With `--timings`, stderr shows history status and up to 128 dispatches with predicted
and observed costs and the total reserved at each start.

### Runner cache limits

The private directory is `$XDG_CACHE_HOME/tetra/test-runners` or
`$HOME/.cache/tetra/test-runners`. Set these decimal values on the test command:

| Variable | Default | Meaning |
| --- | ---: | --- |
| `TETRA_TEST_CACHE_BYTES` | 536870912 | Maximum total logical runner bytes, including pins |
| `TETRA_TEST_CACHE_AGE_SECONDS` | 2592000 | Lifetime since publication, independent of hits |
| `TETRA_TEST_CACHE_RESERVE_BYTES` | 67108864 | Minimum free space to leave after publication |

The byte budget and lifetime must be positive. The reserve may be zero.
Invalid limits disable caching for the command. To run entirely without the cache,
omit `--test-cache`. Set a runner's mode to `0400` to pin it and `0600` to unpin it.
Pinned images must still pass the checksum check. Expired unpinned images never run.

Before publishing, the worker checks free space, removes eligible expired images,
then removes the oldest eligible images until the new one fits. At most 8,192
entries can be managed. The worker verifies each victim's name, bytes, identity
and permissions under a directory lock. It requires an exclusive file lease, so
an open reader protects the file. If safe cleanup cannot make room, the worker runs
without publishing. Cleanup reports the count and logical bytes removed on stderr.
The cache never needs a history archive or a test result to rebuild a runner.

See [Verify native runs](../scripts/ci/README.md#verify-native-runs) for local history,
incremental selection and experiments.

## Verify the bootstrap

Verify a compiler change without replacing either launcher:

```sh
bash scripts/dev/bootstrap.sh --self-host-check
```

The command rebuilds the compiler from the seed, compares stage 2 with stage 3 and then runs the
tests of `group:self-check` in the [test core](../tools/native_verify/README.md). After a small
change name the tests that matter instead, or let the core select them:

```sh
bash scripts/dev/verify run samples formats
bash scripts/dev/verify run --affected
```

Run as a normal user. The tests are Tetra programs and case books. They need no Go, Node.js or
Python. A test that compares with another tool names it in `tools/native_verify/tests.entries`:
OpenSSL, jq, Git, clang, LLVM, GDB, Chromium, bubblewrap (with user namespaces), the OpenSSH SFTP
client, socat, QEMU for x86-64 and AArch64, and `node` as the WASI runtime of `tetra run`. The
core reports a test as `not run` and names the reason when the host has no such tool. This also
holds for Wine (`wine`), the RISC-V boards (`riscv_boards`), and the user emulators of QEMU
(`linux_riscv64`, `linux_arm64`). The books `firmware`, `riscv_boards` and other programs with
`--semihosting` give their guest access to host I/O, so run only trusted sources that way.

For the frozen compatibility audit and the isolated no-Go rebuild, use:

```sh
python3 -B scripts/tests/selfhost_parity.py ./tetra --frozen "$SNAPSHOT" --reviewed --jobs 3
python3 -B scripts/tests/selfhost_clean.py
```

The first command checks both verdict maps against [the migration record](MIGRATION.md).
Set `SNAPSHOT` to the retained directory containing `original.sha256` and `original/`.
The command checks the manifest against the ledger, verifies each file and compiles in a
private copy. Extra files are ignored. Without `--frozen`, the live checkout must match the
corpus fingerprint. The audit reads Go test sources but never runs Go. It checks Linux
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
work=$(mktemp -d /dev/shm/tetra-native-XXXXXXXX)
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
"$work/tetra" run --target wasm32-web testdata/selfhost/spans.t4
```

The last command starts the program in Chromium without a window.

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
