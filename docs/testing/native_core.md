# Source runner controls on Linux x64

[The probe](../../testdata/selfhost/native_core.t4) exercises the compiler CLI
directly. It does not ask the compiler or the verification coordinator to
generate its expected case list. It creates failing sources only under a
fresh private `core/` directory and refuses to reuse it.

## Run

Use an absolute path to a trusted, bundled Linux x64 compiler. Run these
commands from the repository root. Keep a fresh directory per invocation.
Do not run these fixtures in a directory containing unrelated projects.

```sh
set -eu
mkdir -p .cache
work=$(mktemp -d "$PWD/.cache/native-core-XXXXXXXX")
env PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_core.t4 \
  -o "$work/probe"
cp "$compiler" "$work/tetra"
mkdir -p "$work/testdata/selfhost" "$work/examples/cli/smoke/basic"
cp testdata/selfhost/isolation.t4src "$work/testdata/selfhost/"
cp examples/cli/smoke/basic/tooling_tests.tetra "$work/examples/cli/smoke/basic/"
cp -R lib "$work/lib"
(cd "$work" && env PATH='' ./probe native)
```

- `native` runs 85 commands with no Node, browser, shell or Go subprocess.
  It needs Linux procfs, glibc and the x64 loader. This is the lane included
  in [offline self-host validation](../../scripts/tests/selfhost_clean.py).
- `wasm` runs only the six WebAssembly execution commands. Node is the
  compiler's WASI runtime and Chromium is its web runtime. Both are required.
  Neither acts as the assertion driver.
- `all` runs all 91 commands in one tree. A missing runtime is a failure.
  Use this lane for comparison with [tests.mjs](../../testdata/selfhost/tests.mjs).
  That reference remains active pending the broader migration review.

The probe checks exit status, capture and wait errors, process signal and both
streams. It records each call under `core/logs/N` with a start file, stdout,
stderr and exit file. Start files contain cwd, executable and literal words.
The probe never expands a shell command. The exit columns are capture status,
wait status, signal and exit code. `environment` records the compiler digest
and the child environment. The invalid stress control adds one override in its
start file. Streams can contain binary data, including a child PID and NULs.
The probe must itself exit zero with the expected invocation count.

## Capsule scopes

Use `scopes` to compare project ownership, grants, address normalization,
lock synchronization and metadata with [capsule_scopes.mjs](
../../testdata/selfhost/capsule_scopes.mjs). Build the probe as above. Set
`seed` to the original raw compiler and `scratch` to a private absolute
directory outside any checkout or project. The seed requires the providers
from its own revision. Keep them separate from the bundled candidate.

```sh
dir=$(mktemp -d "$scratch/scopes-XXXXXXXX")
mkdir -p "$dir/reference" "$dir/testdata/selfhost/resolver" "$dir/testdata/selfhost/scoped"
cp "$compiler" "$dir/tetra"
cp "$seed" "$dir/reference/seed"
cp testdata/selfhost/resolver/main.t4 "$dir/testdata/selfhost/resolver/"
cp testdata/selfhost/scoped/main.t4 "$dir/testdata/selfhost/scoped/"
git archive --format=tar -o "$dir/providers.tar" fa82e37fb6f6a58db3ab1f3f64e8d28dc3ee8398 -- \
  lib/core/net/resolver.tetra lib/core/net/socket.tetra lib/core/wire.tetra lib/sys/linux.t4 \
  tetra-compiler/runtime/standard.index tetra-compiler/runtime/library.index
tar -xf "$dir/providers.tar" -C "$dir/reference"
env -C "$dir" PATH='' "$work/probe" scopes
```

Git and tar only stage the inputs. The [native probe](
../../testdata/selfhost/native_core.parts/scopes.t4) checks the seed and provider
digests before the first call. It requires 40 manifest revisions and 128
compiler calls, including 107 expected refusals. It never runs the resolver.
Keep the logs and the original Node comparison until independent review.

## Structured diagnostic comparison

Use the same probe as for the formatter. In a fresh directory containing
the compiler as `./tetra`, run `PATH='' "$probe" diagnostics`. No source
fixture needs to be staged. The [eleven checks](
../../testdata/selfhost/native_core.parts/diagnostics.t4) distinguish an
unknown function from an unknown value, check a missing `io` declaration
and reject invalid actor members before and after a method. They cover
structured positions, JSON and TOON messages, ordinary text and valid
neighbors. Keep the first failure and use a new directory for a rerun.

## Separate formatter comparison

Use `format` in a new directory. It is independent of the source runner
matrix above, including `all`. Build the probe as above. Stage the bundled
candidate as `tetra` and the verified, decompressed
[Linux x64 seed](../../tools/native_bootstrap/README.md) as `seed`.
For example, with absolute paths to the three binaries:

```sh
dir=$(mktemp -d "$PWD/.cache/format-XXXXXXXX")
cp "$compiler" "$dir/tetra"
cp "$seed" "$dir/seed"
mkdir -p "$dir/testdata/selfhost"
cp testdata/selfhost/invalid_thread.t4 testdata/selfhost/invalid_raw_escape.t4 \
  "$dir/testdata/selfhost/"
env -C "$dir" PATH='' "$probe" format
```

The [formatter lane](../../testdata/selfhost/native_core.parts/format.t4)
checks the three fixed input hashes before the first command. It runs 83
commands from [format.mjs](../../testdata/selfhost/format.mjs). It exercises
stdout, flags, nested traversal, file identity, modes, symlinks and hard
links, interface commands, [diagnostic positions and messages](
../../testdata/selfhost/native_core.parts/format_errors.t4), invalid UTF-8,
and [write, check and run behavior](
../../testdata/selfhost/native_core.parts/format_write.t4). It runs only
authored programs. The host must support links and executable temporary files.
The probe uses 8 seconds and PATH only for direct negative calls, 24 seconds
for the other calls. It saves each regular single-file input as `N.input`
before invocation, without following the link control. Compare those bytes,
commands, exits and both streams with the reference. Normalize only the
temporary directory names and compiler paths. Do not switch the self-host
script on the strength of one comparison.

For the independent seed, property and timed checks see the
[native frontend driver](../../tools/native_frontend/README.md).

## Coverage and limits

- CORE-01–06: [discovery](../../testdata/selfhost/native_core.parts/discovery.t4)
  checks empty and required inventories, suite conflicts, compact declarations,
  CRLF, comments, raw strings, malformed and duplicate names, Capsule selection,
  reversed paths and duplicate roots. A passing neighbor cannot mask the failure.
- CORE-07–09: [selection](../../testdata/selfhost/native_core.parts/selection.t4)
  and [suites](../../testdata/selfhost/native_core.parts/suites.t4) exercise
  jobs 1–4, filter gaps, implicit and explicit suites, unsupported suites,
  WebAssembly ABI checks and 140 distinct target assertions. Documentation
  examples use opposing verdicts to expose accidental test or benchmark runs.
  Cross-target assertions are not proof of execution on those hosts.
- CORE-10–12 and CORE-14: [lifecycle](../../testdata/selfhost/native_core.parts/lifecycle.t4)
  checks a timeout and subsequent pass, a signal, two full output buffers,
  truncation, child collection after normal and interrupted exits, a concurrent
  survivor, a later case and a compile error beside an admitted worker. This
  covers a signalled case leader, not interruption of the outer supervisor.
- CORE-13: [limits](../../testdata/selfhost/native_core.parts/limits.t4)
  checks every ordered text ID, not just line counts. It varies the suite,
  result and name-byte limits independently. Overflow requires status 1, a
  matching diagnostic and zero bytes of inventory.
- [Fragment controls](../../testdata/selfhost/native_core.parts/parts.t4)
  check cache hits, corruption, repair, source invalidation, output routing,
  TOON, and both successful and deliberately failing benchmark iterations.

These are compiler and host assertions, separate from the 48 registered
source tests. Never add the generated fixtures to that registry.

## Supervisor faults and process capture

Run `python3 -B scripts/tests/selfhost_clean.py` for isolated Linux checks.
The Python harness supplies temporary directories, a private PID namespace,
procfs, glibc and the ELF loader. The checks run in Tetra with no Go SDK,
shell or external test runner inside the namespace.

- [Cancellation](../../testdata/selfhost/native_cancel.t4) requires a new
  working directory with `./tetra` and `lib/` for each invocation. Use a
  separate PID namespace per call. A broken supervisor can leave live
  descendants. The probe writes ready records and captures in `cases/`.
  It waits for two live cases and a forked descendant before injection.
  `inline` sends SIGINT and `files` sends SIGTERM to the supervisor alone.
  `worker` kills a verified direct file worker through a PID descriptor.
  `launch` and `collect` lower the supervisor's descriptor limit while
  cases run. `file-launch` and `file-collect` do so at the file level.
  The latter has no third file so the next poll fails before another launch.
  Expect the original termination signal or a specific failure diagnostic,
  no JSON, no later case, no remaining owned PID and a live unrelated child.
- [Host capture](../../testdata/selfhost/native_capture.t4) starts itself
  with literal argv and one environment entry. It checks closed stdin,
  the inherited working directory, simultaneous 1 MiB streams, one extra
  byte, a hung child and a descendant in its own group holding open pipes.
  The last two time out with different leader exit records.

The Linux supervisor needs child subreaping, procfs, waitid, signal and PID
descriptors. It takes ownership only in a single-threaded process with no
pre-existing children. An uncatchable signal to the outermost supervisor
still needs another owner. This does not provide filesystem isolation.

## Host dependencies and unsupported profiles

Only Linux x64 execution is covered here. Keep other profiles disabled
until they have equivalent adapters and negative controls. A successful
cross-build cannot establish host support.

- [Process commands](../../lib/core/process/process.tetra) own their argv
  and environment buffers. Callers close them after use. The verifier
  enters the private image directory before starting a command. The child
  inherits that directory. There is no general per-command cwd option.
- [Capture](../../lib/core/process/capture.tetra) owns the pipes and the
  direct child through wait. The caller owns both output buffers. Its
  monotonic deadline covers admission and pipe draining. Check I/O status
  before interpreting the separate signal and exit code. Do not accept
  partial output after errors. A process group alone cannot reap a
  descendant that moved to another group. The [tool adapter](
  ../../tetra-compiler/runtime/supervised_capture.t4) takes sole ownership
  of descendants for each command and fails closed on cleanup failure.
- The general [filesystem API](../../lib/core/fs/fs.tetra) provides opens
  relative to a directory, reads, writes, sync and rename. The verifier
  uses [runtime files](../../tetra-compiler/runtime/files.t4) for no-follow
  opens, identity checks and exclusive installation. [Snapshot copying](
  ../../tools/native_verify/main.parts/image.t4) hashes the same bounded
  bytes it writes. [Store locks](../../tools/native_verify/main.parts/store.t4)
  allow concurrent readers but exclude maintenance. Same-user test programs
  still require a stronger boundary around the receipt writer.
- [Digests](../../tetra-compiler/runtime/digest.t4) use the core SHA-256
  implementation. [Documents](../../tetra-compiler/driver/document.t4)
  use the core JSON tokenizer and bounded token storage. TOON uses a
  [separate reader](../../tetra-compiler/driver/toon_reader.t4). Parsing
  alone does not establish unique fields, required keys or test identity.

Linux arm64 needs a verified syscall and data layout adapter, including
wait records, file identity and clocks. macOS needs process and pipe
monitoring, descendant containment, an identity and lock adapter, atomic
installation and a monotonic deadline source. Windows needs equivalent
job and process handles, pipe completion, file identity and link checks,
locks, atomic publication and a monotonic clock. Do not use the Linux
x64 syscall numbers on any of these hosts.

## Measure a compilation

Build [native_closure](../../testdata/selfhost/native_closure.t4) as for
`native_core` above, with output `"$work/closure"`. Run from the source root:

```sh
env PATH='' "$work/closure" build --bundle-toolchain -I . tetra-compiler \
  -o "$work/compiler" >"$work/compiler.json"
env PATH='' "$work/closure" build -I tetra-compiler -I . tools/native_verify/main.t4 \
  -o "$work/verify" >"$work/verify.json"
```

The probe uses the compiler pipeline for one check or build. Each successful
measurement lists the loaded modules in table order, with one-based import
targets and the number of extra source fragments. Compare both output binaries
with ordinary builds from the same inputs. The offline checks also verify that
the small CLI fixture loads just its root during ordinary test discovery.

## Report boundaries and hash vectors

Run this additional [Tetra probe](../../testdata/selfhost/native_bounds.t4)
in a fresh private directory. The two builds below use the same trusted
compiler and a new output directory. Run them from the repository root.

```sh
limits=$(mktemp -d "$PWD/.cache/native-bounds-XXXXXXXX")
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_verify/main.t4 \
  -o "$limits/verify"
env PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_bounds.t4 \
  -o "$limits/bounds"
(cd "$limits" && env PATH='' ./bounds)
```

The probe compares one-shot and streamed SHA-256 with six expected digests.
It writes eight reports (32 MiB total). Both formats include a label with
U+10FFFF. Each format has valid documents one byte below and exactly at the
4 MiB limit, a document one byte over and a truncated UTF-8 sequence in a
document at the limit. Inspection must never grant a source pass.

## Recover the original M01 failures

The local, ignored directory `.tetra/native-baselines/20261217-core`
holds 792 inputs as non-executable files. It is separate from the December
14 compiler corpus. It contains the original December 17 comparison binary,
the two reproducing sources and 789 compiler inputs. These came from the
pre-fix source archive and the 305 authenticated providers in that binary.
The identical rebuild is a check, not the source of the original executable.
Keep the directory private through review and rollback. No off-host copy
or other operator access is assumed.

Use a trusted checkout of this document to check the manifest pin first.
Use a new work directory, an empty working directory and a disposable copy
of the executable. Never install the old compiler. Disable core dumps in the
test environment. These commands deliberately reproduce a failing revision.

```sh
set -eu
frozen="$PWD/.tetra/native-baselines/20261217-core"
pin=2ddad4e5c9d7cf216797e8113e85fd9901098e179693d490ca33847b0bfeccd8
(cd "$frozen" && printf '%s  SHA256SUMS\n' "$pin" | sha256sum -c - &&
  sha256sum --quiet --strict -c SHA256SUMS)
work=$(mktemp -d "$PWD/.cache/core-recovery-XXXXXXXX")
mkdir "$work/empty"
cp "$frozen/baseline" "$work/old"
chmod 500 "$work/old"
(cd "$frozen" && env PATH='' "$work/old" build --bundle-toolchain -I . \
  tetra-compiler -o "$work/rebuilt")
cmp "$frozen/baseline" "$work/rebuilt"
(cd "$frozen" && env PATH='' "$work/old" test --report=json --require-tests repro)
ulimit -c 0
(cd "$work/empty" && env PATH='' "$work/old" test --list --target=linux-x64 --report=json)
```

The old run incorrectly reports only the passing neighbor. The old listing
terminates by signal 11. In the fixed compiler the run returns 1 with both
rows, and the listing returns 0 with an empty source inventory. With
`--require-tests`, the same empty inventory returns 2.
