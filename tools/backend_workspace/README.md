# Native service workspace (Linux x64)

Use a private bundled compiler. Start `"$cc" lsp --stdio` and send full document changes
with increasing versions. To select an entry and declare its OpenSSL dependencies, include
this field in the initialize parameters (replace the URI with your absolute file URI):

```json
{"initializationOptions":{"entryUri":"file:///work/api/main.t4","libraries":["ssl","crypto"]}}
```

Open the entry first. Without an explicit entry the server tries an open `main.t4`,
then the requested file. Navigation follows the compiler's reachable import graph and
ordered parts, including closed dependencies and live versions. It does not scan other
executables for callers. Select a different entry to check its graph. Compile the actual
Capsule before running: editor overlays do not authorize package permissions or linked code.

Position columns use UTF-16. The editor retains up to 63 live buffers, 8 MiB of workspace
text and 8192 indexed references per edit request. Use a fresh identifier. Rename requires
an error-free graph and a second successful binding pass with all edits applied in memory.
It refuses to edit closed files outside the entry directory. If the client supports
`workspace.workspaceEdit.documentChanges`, the server includes open file versions.
The server checks queued cancellations before replying. A worker can still finish its
bounded check before the cancellation reply. Fixes cover missing `uses io`, assignment to
a local `let`, and unresolved sibling module qualifiers when the new import checks.

## Incremental builds

Use a separate, trusted local directory. The compiler creates its final component
with owner-only permissions. Run these commands from the checkout, with an absolute
path to a private bundled compiler and a fresh private work directory:

```sh
"$cc" check --incremental "$work/units" testdata/selfhost/sample_api/api/src/main.t4
"$cc" build --incremental "$work/units" -l ssl -l crypto \
    -o "$work/service" testdata/selfhost/sample_api/api/src/main.t4
```

Eligible Linux x64 file builds now use `.tetra-incremental/` in the trusted
working directory by default. Use `--no-incremental` for a clean build or check.
Single-file checks on this target require opt-in. The automatic check experiment
missed its latency gate. Use `check --incremental-auto` for the project cache
or `check --incremental DIR` for a separate, trusted private directory. A bare
check uses neither. Input reports, multi-input checks and unsupported targets
do not opt in. The editor accepts `--incremental DIR`, but it does not use the cache.
The default excludes debug and report builds, cross targets, bundled toolchains
and projects with unsupported inputs. Use a clean build for untrusted sources.
Do not share the cache or accept one from another checkout.
The owner-only directory holds eight build slots and eight check slots. A collision
replaces that slot after the normal identity checks. Each slot holds one generation
and a statistics file, each at most 16 MiB. At most 16 pending files of the same
size can exist. There is no directory sweep. The explicit directory option keeps
the existing per-entry names. Neither mode publishes partial files: writers use
exclusive creation, a nonblocking directory lock and atomic rename. The cache is
disposable after a crash. Normal outputs still use their durable publication path.
A busy writer skips publication. An unavailable project cache falls back to a
clean compile. Use `--incremental-profile` to see the reason.
The project and existing cache directory must belong to the current user and
allow that user to read, write and search them. Group or public write access
to the project disables automatic selection. The cache directory must be
private. A failed access check also disables selection on read-only mounts.
Permissions do not establish the provenance of downloaded code or caches.

For repeated edits, run an optional foreground compiler daemon from a trusted
project. Use the **same executable and working directory** in both terminals:

```sh
# Terminal 1
"$cc" cache-server

# Terminal 2
"$cc" check --incremental-daemon main.t4
"$cc" build --incremental-daemon -o "$work/app" main.t4
"$cc" cache-stop
```

No service is installed. The daemon stops after 30 seconds without requests.
Restart it after a crash or a compiler upgrade. A lock protects socket recovery.
Both peers check the user, group, executable, working directory, root and mount
namespace. The socket lives in the private project cache. Use a regular Linux x64
file build or check. The daemon accepts the target, output, import and library
options, optimization level and incremental profile. It never runs the program.
It serializes requests and forks a compiler worker for each one. The worker uses
the client's output streams and creation mask. It reads the live inputs, checks
locks, resolves imports and validates the current generation. The listener does
not retain request descriptors or symbol pointers between calls.

One build and one check generation survive client exit. Each has up to 16 MiB for its result
and 16 MiB of source, token and import data. A spare pair stages the next generation.
Successful workers replace the previous slot of that kind. Failed workers cannot promote
partial state. An unchanged result reads no source and keeps the tokens. Oversize documents
are scanned normally. An exact source match permits restoring a parsed token stream; the
first occurrence of each name is interned against the new graph. A repeated identifier can
refer back to that occurrence in the same exact document. The `repeated_names` counter
records those references. A different document always rebuilds its own identifiers. Import
hints must match the current path. Checks, generated code and links are never taken from an
older source. `storage=daemon` identifies the generation source, including an empty slot.
`sources_reused` and `imports_reused` count restored documents and import paths.

If the server refuses the request or is unavailable before admission, the client
tries the ordinary project cache. Once it passes its streams, a lost connection
is an error. Check the output before retrying. A worker checks for cancellation
between modules and before publication. Publication already in progress can finish.
Choose only one cache mode.

The cache holds complete results. After a successful build it stores the linked image and
the list of all inputs in one checksummed `.units` file per entry and command. A check stores
the list only. The next run compares every entry of the list and returns the stored result if
the command, the compiler, the target and all inputs are the same. This happens before a
source is read. After any change the compiler works as with `--no-incremental` and stores the
new result. It never reuses single functions, so an edit costs the same as a clean build plus
one write of the cache file.

An input is every file that the compiler opened for the result, whatever it is: a source, a
Capsule, a lock, an object, a runtime module or a library that only the linker reads. A name
that did not exist is an input too, because a file there would have been found first. So is a
directory whose names were listed. `runtime/input_log.t4` keeps this one list for builds,
checks, the daemon, test runners, test schedules, watchers, receipts and signed programs.
`runtime/files.t4` records an input when it opens it. Files that are no inputs, such as
outputs, caches and `/proc`, have their own functions there. The
[source rules](../source_rules/README.md) count every other call that opens a file.

An entry holds the device, inode, size, modification time and change time of the file before
it was read, and the SHA-256 of the bytes that were read. An equal state proves equal bytes,
because programs cannot set the change time. Then the comparison costs one system call. If
the state differs, or if the file changed less than two seconds before the build, the bytes
decide. A program that writes through a memory mapping can change bytes before the file system
updates the times. Close such writers before a build.

The compiler is identified by the device, inode, size and times of its executable. A copy
or a rebuilt compiler starts with a miss. The daemon also checks each client's live image.
An existing executable must pass the usual ownership and full content checks before reuse.
Capsule builds, debug and report builds, symbol searches, rename checks and live editor
diagnostics do not use the cache. Pass `--incremental-force` together with
`--incremental DIR` to compile again even if nothing changed. It rejects unsupported
configurations instead of bypassing the cache.

Inspect `.stats` after a successful build. The first line reports `path=unchanged` or the
reason for a new compilation: `miss=empty`, `miss=damaged`, `miss=context`, `miss=source` or
`miss=forced`. An unchanged entry receipt in the workspace tool does not update this file.

For a separate instrumented run, add `--incremental-profile` to `build` or `check`.
Standard error reports the result, bypasses, microseconds and byte totals. Parsing includes
input hashing.
Link time includes output validation and publication. Byte totals cover compiler, source,
cache and output payloads, including repeated digest inputs. They exclude filesystem
metadata and loader traffic. Omit this flag for performance measurements.

`interval` runs from profile option processing to the final report. Compare
it with the parent process's wall time to see startup, reporting and exit overhead.
`main_cpu` is the CPU time of the process.
`output` includes file checks and publication within `link_output`. `sync` counts
file and directory sync time. `file_sync`, `write`, `rename` and `dir_sync`
separate publication costs. `publish` includes `lock` within `cache_write`.
`main_queue` uses Linux scheduler accounting for runnable delay.
`tokens` and `discover` measure module tokenization and runtime dependency scanning.
For a server request, `admission` runs through descriptor transfer. `service_wait`
includes compilation and the final reply. The server records request validation
(`server_admit`), fork to worker entry (`server_fork`), then stream receipt and peer
revalidation (`server_streams`). `cache_kib` counts resident shared pages.
`worker_peak_kib` reports peak worker RSS and may overlap those pages.
Do not add overlapping times.

Clean and incremental builds can preserve a matching executable. The compiler
checks the ownership stamp against all bytes, compares the intended digest,
checks permissions and file identity, and syncs the file and its directory.
This does not reuse any compilation work. Changed outputs still use an exclusive
temporary file, file sync, atomic rename and directory sync before success.

## Reusing checks across entries

From the checkout, choose a workspace of local source packages and a separate private
cache directory. For example:

```sh
"$cc" build -O2 -I tetra-compiler -I . -o "$work/check" tools/backend_workspace/check.t4
"$work/check" "$cc" "$PWD/testdata/selfhost/sample_api" \
    "$work/check-cache" api/src/main.t4 api/src/front.t4
```

Each changed entry runs an ordinary native check. Its `check --check-inputs` receipt starts
with `tetra-inputs-v2` and a NUL byte. The list of inputs follows, in the form of
`runtime/input_log.t4`. No receipt on a failed check. The driver compares every entry of the
list and refuses a file outside its inventory. It also verifies compiler and checker
contents, target, flags, workspace membership, modes, interfaces, locks, package store and
runtime files. The inputs cover private implementations, exported signatures, effects and
generic bodies. New files and metadata changes conservatively recheck every entry. An edit
to an existing source rechecks every entry that read it. No cached executable or test result
substitutes for an execution.

Use an owner-only cache on a trusted local filesystem. Never import proofs from other
machines. A checksum detects accidental changes; a same-user writer is inside the trust
boundary. Rename publishes a complete flushed file. Ignore leftover `.pending-*` files.
Removing the cache is safe. Do not edit inputs during a check. Use a bounded directory
with regular files, no symlinks, no parent Capsule or external source roots, and at most
16384 directory entries. The driver accepts bundled resources and this checkout's standard
and runtime trees. Use ordinary `check` for other layouts.

## Reproduce

```sh
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/units-test" testdata/selfhost/backend_incremental.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/cache-test" testdata/selfhost/backend_project_cache.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/workspace-test" testdata/selfhost/backend_workspace.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/packages-test" testdata/selfhost/backend_packages.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/editor-test" testdata/selfhost/backend_editor.t4
env -i PATH='' "$work/units-test" "$cc" "$work"
env -i PATH='' "$work/cache-test" "$cc" "$work"
env -i PATH='' "$work/editor-test" "$cc" "$work"
env -i PATH='' "$work/workspace-test" "$cc" "$work" "$work/check"
env -i PATH='' "$work/packages-test" "$cc" "$work" "$work/check"
```

The interactive test uses three live stdio sessions. It applies the returned edits, checks
cancellation and diagnostics, runs the renamed graph and serves /health from the rebuilt
[sample service](../../testdata/selfhost/sample_api/README.md). It requires OpenSSL.

The workspace fixture creates eight synthetic clients plus the sample API and front. Cold means an
empty check cache; neither the OS page cache nor the machine is reset. Each measured edit
changes one existing leaf. Each focused test must actually run. The package fixture serves
signed versions of two example packages on a temporary GET-only
loopback endpoint. It signs only test archives with a disposable key, closes the endpoint,
then executes both locks offline. A test-only revision function distinguishes the two
package versions. The clean and incremental programs must both return 10, 10, 11 and 10
across selection, repetition, update and rollback. Numeric loopback downloads use native
Tetra sockets. This does not change unrelated remote HTTPS publishing or Git commands.
Fetched native build steps are prohibited. Dependencies
such as OpenSSL belong in the host's explicit `-l ssl -l crypto` link command.

For the paired build benchmark, set `baseline` to a separate checkout of `839ec7b45`.
Use a fresh, absolute, mode-0700 `work` directory. Build both compilers privately:

```sh
(cd "$baseline" && bash scripts/dev/bootstrap.sh --self-host -o "$work/base")
bash scripts/dev/bootstrap.sh --self-host -o "$work/candidate"
cc="$work/candidate"
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/relink-test" testdata/selfhost/backend_relink.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/bench" testdata/selfhost/backend_builds.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/service-test" testdata/selfhost/backend_build_service.t4
env -i PATH='' "$work/relink-test" "$cc" "$work" "$work/base"
env -i PATH='' "$work/bench" "$work/base" "$work" "$cc" "$baseline"
env -i PATH='' "$work/service-test" "$cc" "$work/builds"
```

The benchmark's last argument fixes the API's library inputs for both compilers. Its `api`
and `handler` cases build the sample service without its Capsules, because Capsule builds
bypass the cache. To check
the application against the new standard library, also run the workspace and editor
tests above. The benchmark uses the ordinary compiler optimization default for every
timed build. It prints each sample before computing the gate. See
[the Linux x64 results](../../docs/plans/b10-incremental-linux-x64.md) for the column
definitions, noise rule, coverage and measurements.

For the SSD comparison, use the prior bundled compiler from `dce162aca` as
`$work/base`. Use the same local library overlay on both sides if testing local changes.
Run from the candidate checkout. Use the same library directory for both compilers.

```sh
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/changes-test" testdata/selfhost/backend_changes.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/handler-test" testdata/selfhost/backend_handler.t4
env -i PATH='' "$work/changes-test" "$work/base" "$work" "$cc" "$PWD"
env -i PATH='' "$work/handler-test" "$cc" "$work/changes"
```

The driver alternates calls, local bindings and branches. The service case changes
a guard on the size of an event. The separate handler test runs the images of both
revisions and requires their different responses.
The suspend case changes code around direct awaits.
The layout and fanout cases change a shared record.

Keep sources, work directories, outputs and TMPDIR on the same SSD. Run the drivers
once idle and once with `testdata/selfhost/backend_contention.t4` built like the
other drivers. Pin that worker to one shared core. Pass the compiler and a fresh
private directory, wait for `pressure/ready`, then create `pressure/stop` there
after the runs. It overwrites and syncs 16 KiB at most 40 times per second for
at most ten minutes. The compiler under test must support `--no-incremental`.
For alternating edit-to-check and focused test pairs, build
`testdata/selfhost/backend_check_pairs.t4` like the other drivers. Pass the baseline
compiler, private directory, workspace checker and candidate compiler in that order.

### Paired acceptance

Build `backend_ssd.t4` and the estimator self-test `backend_blocks.t4` like
`backend_builds.t4`. Run the latter with no arguments. Run the former once per
case and condition, in a new private parent. For example:

```sh
taskset -c 0,2,4,6,8,10,12,14 env -i PATH='' TMPDIR="$work/tmp" \
    "$work/ssd" "$cc" "$work/parent" "$cc" "$PWD" opt suspend
```

Use `client`, `api`, `small`, `medium`, `large`, `body`, `handler`, `branch512`,
`branch1536`, `branch4096`, `suspend` and `layout`. Score `fanout` separately.
Use `aa` with two copies of the same executable before comparing modes.
Both control lanes use `--no-incremental`. With a temporary default-on compiler
use `default` for bare builds versus `--no-incremental`. Use `opt` for explicit
caching versus the same clean option. Use `daemon` for a separate comparison
with standalone caching. Append `-load` to the mode under the bounded worker
above. The suffix selects the order seed; it does not start the worker.
Use `order`, `phases` and `rpc` for separate instrumented probes of the control,
standalone and daemon paths. `smoke-bare` and `smoke-opt` do not produce scores.

For checks, use `small` and `large`. Use `null` for two uncached copies and
`check` for bare checks versus `--no-incremental` only with a default-on candidate.
`check-opt` measures explicit caching on an opt-in compiler. `smoke-check` and
`check-phases` are separate non-scoring probes.
The driver compares stdout and diagnostics and requires a hit before the edit and a miss after it.
A missing generation or a clean fallback cannot produce a passing pair.

Compile `backend_matrix.t4` with the same roots as the SSD driver. To run both
conditions use a new private directory and absolute tool paths:

```sh
taskset -c 0,2,4,6,8,10,12,14 env -i PATH='' TMPDIR="$work/tmp" \
    "$work/matrix" "$cc" "$work/parent" "$cc" "$work/ssd" "$work/contention" check
```

The matrix runs idle first. It starts the bounded worker on CPU 0 for each loaded
case, waits for readiness and requires a successful stop after the driver exits.
Inspect each trial log for the raw rows, proof, confidence bounds and decisions.
A completed run is not necessarily a performance pass.

The separate workspace check and focused-test run uses `focused` instead of `check`.
Pass the workspace checker instead of the second compiler, and `backend_check_pairs`
instead of the SSD driver. This runs the 20 real edit pairs with independent proof
directories. It does not replace the standalone 200-pair comparisons.

Collect 200 pairs per input state. Each block of four pairs balances the order
using two random permutations and their reversals. Each case logs the seed.
The standalone driver logs index, state (0 unchanged, 1 edited), revision, order
code, primary plain, second plain and warm microseconds. The primary plain runs
before warm for codes 0–2. Code modulo three gives the second plain's position.
The control omits the extra plain and repeats its right value in that column.

Each `gate` gives the case, state, percentile, two quantiles in microseconds,
ratio in parts per million, lower and upper one-sided 95% bounds, first-minus-second
median, ratios in each half, legacy gain and noise over all pairs and over the
first 20, and decision. Only standalone trials with a second plain measure legacy
noise. Resample 50 whole blocks with replacement 10,000 times, keeping lanes and
states together. Recompute the warm/plain ratios of matching nearest-rank
quantiles. An upper bound below 1,000,000 wins. A lower bound above 1,000,000
indicates a slowdown. Report all other results as inconclusive. Require all
48 wins both idle and loaded to change the default. Inspect the four decisions
and sample counts even if the process exits successfully.

### Legacy comparison

For a baseline with all three incremental flags, build `backend_ssd.t4` like
`backend_builds.t4`. Choose a fresh private parent for each invocation:

```sh
taskset -c 0,2,4,6,8,10,12,14 env -i PATH='' TMPDIR="$work/tmp" \
    "$work/ssd" "$work/base" "$work/parent" "$work/candidate" "$PWD" explicit builds
```

Run `builds` and `changes`. To keep the worker active for the whole measurement,
split `changes` into `service`, `branches` and `types` with a fresh worker for each.
The optional `tail` starts at branch4096 and includes `types`; do not count cases twice.
The exit code after a complete run is the number of missed gates. Check for 20
samples and four comparison lines per case. The fanout comparison is separate.

In `explicit` mode both compilers use private `--incremental DIR` lanes. Use
`bare` instead only to test a compiler with project caching enabled by default.
It compares a bare candidate build with a baseline using `--incremental-auto`.
Both modes use `--no-incremental` for the two clean repeats. The driver moves
each project cache into the same working directory outside the timed interval.
The actual compiler selects, validates and publishes that cache inside the timer.
Use `backend_default_cache.t4` for implicit selection and `backend_project_cache.t4`
for explicit automatic mode, with the same arguments as the cache test above.

Run `profile changes`, `profile branches` or `profile service` separately.
The trace columns are case, zero-based edit
(-1 for priming), compiler, lane, wall microseconds, child CPU microseconds
including descendants, and involuntary context switches. Lane 4 is clean and
lane 6 is edited. Profiled builds never contribute to acceptance.

To measure the old compiler before making changes, build
`backend_before.t4` instead and supply two distinct paths to the same baseline bytes.
That driver checks parity and reports timing misses without requiring the new counters.

On the [recorded Linux host](../../docs/plans/2026-12-19-tetra-backend.md#native-acceptance),
the 52,097-line fixture had 51,424 synthetic lines. Over 20 leaf edits, p95 was 1155.125 ms
to a checked result and 29.156 ms for the focused test alone. That compiler still reused
single functions, so these times are history. The driver also runs both
versions of a record decoder before and after changing the allowed copies from four to five.
