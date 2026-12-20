# Native service workspace (Linux x64)

Use a private bundled compiler. Start `"$cc" lsp --stdio --incremental "$work/editor"`
and send full document changes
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

## Incremental units

Use a separate, trusted local directory. The compiler creates its final component
with owner-only permissions. Run these commands from the checkout, with an absolute
path to a private bundled compiler and a fresh private work directory:

```sh
"$cc" check --incremental "$work/units" examples/services/tetra-api/main.t4
"$cc" build --incremental "$work/units" -l ssl -l crypto \
    -o "$work/service" examples/services/tetra-api/main.t4
```

Caching is opt-in. Use `--no-incremental` for an independent clean build or check.
In a trusted project, `--incremental-auto` selects `.tetra-incremental/` in the
working directory. Do not share it or accept a cache from another checkout.
The owner-only directory holds 16 slots. An entry maps to one slot. A collision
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
Both peers check the user, executable and working directory. The socket lives in
the private project cache. The server keeps one build and one check generation,
plus a staging buffer (16 MiB each). A canceled transfer cannot publish partial
state. Clients still read the inputs, verify the generation and run compilation.
The daemon never runs application code. `storage=daemon` identifies the source
of the generation, including an empty slot; inspect the unit counters for reuse.
If the server is unavailable, the client tries the ordinary project cache.
Choose only one cache mode. LSP clients can continue using their own directory.

The compiler resolves imports,
validates locks and scans the selected sources. It stores validated scalar bodies and
typed IR by module in a checksummed `.units` generation per entry and command.
Standalone clients hash the running compiler on every incremental invocation.
The daemon hashes its running image once and checks each client's live image. On eligible
builds a supervised worker overlaps this read with parsing. The bundled x64 compiler
uses its existing hardware SHA-256 implementation for the pinned standard module
when supported. A different module or unsupported CPU uses the portable implementation.

The current eligibility rules cover concrete pure functions with Int or Bool arguments,
scalar locals, arithmetic, branches, scalar calls and direct string literal returns.
The compiler remaps branch and join targets, return producers, literal and operator
tokens and local declarations. It rebuilds call edges. The module directory matches
functions by ordinal within an identical interface. A new declaration or import in
another branch can move a symbol without invalidating this module. The x64 cache
keeps unlinked scalar fragments and their local branches and direct calls. It
resolves the calls against current labels and rebuilds single-exit unwind records.
A changed body excludes its old code. Dependent interface keys include imported declarations,
generic and explicit inline bodies, layouts, effects, parameter modes, ordered parts
and resolved paths. A second key identifies changes confined to plain record
fields. A matching key alone never authorizes replay. Local integer expressions
without external lookups can survive such edits. Direct size, alignment and
offset queries on scalar records must also match the exact selected record and
field types. For one such operand in otherwise local scalar arithmetic, the
compiler can recheck the query against the new declarations, including access
permissions, then regenerate the function's code. `layout_rechecked` counts
these functions within `checked`, never as fully reused bodies. More complex
uses require the full transitive layout and ABI.
When a layout invalidates every candidate, the compiler emits all the code
again (`rebuild=all-layout`). It can recheck a folded operand even after several
local bindings. It retains the checked expression for later edits, skips saving
machine fragments on that path and can still publish the new link.

Stackful async functions can reuse checked scalar bodies, including tasks-only
workers and direct awaits. The compiler rebinds scheduler calls and restores the
exit hook. It can also reuse generated packet adapters for scalar workers with
more than four arguments. The counters `async_reused` and `adapters_reused` are
subsets of `ir_reused`. The frame, await sequence, callee signatures and scheduler
mode must match. Transfers, borrowed captures, scoped cancellation and cleanup
outside this subset still go through normal checks and lowering.
Unit replay runs whole-program analysis. Pass `--incremental-force` together with
`--incremental DIR` to require this path for tests. It rejects unsupported configurations.
Debug and report builds, symbol searches and rename checks do not use the link cache.

Standalone Linux x64 builds can also save the linked image with its resolved source
layout and the offsets of eligible operands. The compiler checks all source bytes,
the command, the compiler and the selected runtime providers. For a closed source
graph with no external contracts or late providers, it can reuse the declaration checks
after tokenization (`declarations=reused`). It can return the image
unchanged or rebind operands of checked, concrete, pure functions. Eligible edits are
same-width decimal Int literals in simple returns or arithmetic and unescaped printable
ASCII in direct string returns. The token boundaries, IR producer and encoding must
agree. The compiler changes the in-memory copy only. It verifies that the entire
updated source matches before using the result.

For a single early return of the form `if local >= 30:` with a literal return arm,
the compiler can change the signed Int comparison and its decimal operand together.
It validates the surrounding source and module layout, rebuilds that typed predicate
and links the checked branches at their recorded targets. Loops, indexing, changed
instruction widths and multiple edits fall back to ordinary units. Capsule builds
and live editor diagnostics still use unit checks.
An existing executable must pass the usual ownership and full content checks before reuse.

Inspect `.stats` after a successful build. The first line reports a miss (empty, damaged
or changed context), unit replay, an unchanged link or a relink. `checked` counts checked
bodies; `ir_reused` counts replayed bodies on the unit path and typed bodies with rebound
operands on a relink. `codegen` and `code_reused` count emitted and restored reachable
functions. A rebound function is excluded from the latter. On `path=guards units=blocks`,
these counters count only predicate blocks. They exclude surrounding image bytes.
On unit replay, `recheck` reports a new or invalidated transitive interface, changed
bodies or bindings, and uncached bodies. This last category includes unsupported
types, effects and storage limits. An unchanged entry receipt in the workspace tool
does not update these counters.

For a separate instrumented run, add `--incremental-profile` to `build` or `check`.
Standard error reports counters, bypasses, microseconds and byte totals. Parsing includes
input hashing; analysis includes unit replay. Parallel compiler hashing can overlap parsing.
Link time includes output validation and publication. Byte totals cover compiler, source,
cache and output payloads, including repeated digest inputs. They exclude filesystem
metadata and loader traffic. Omit this flag for performance measurements.

`interval` runs from profile option processing to the final report. Compare
it with the parent process's wall time to see startup, reporting and exit overhead.
`main_cpu` and `worker_cpu` are process CPU times. `worker_start` measures launch
to entry and `worker_wait` measures the exposed wait for the identity worker.
`output` includes file checks and publication within `link_output`. `sync` counts
file and directory sync time. `file_sync`, `write`, `rename` and `dir_sync`
separate publication costs. `publish` includes `lock` within `cache_write`.
`main_queue` and `worker_queue` use Linux scheduler accounting for runnable delay.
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
"$work/check" "$cc" examples/services/tetra-api \
    "$work/check-cache" main.t4 front.t4
```

Each changed entry runs a native incremental check. Its `check --check-inputs` receipt
starts with `tetra-inputs-v1`, followed by absolute source names and hex SHA-256 values
in compiler read order. NUL terminates each field; an empty name ends the list. No receipt
on a failed check. The driver also verifies compiler and checker contents, target, flags,
workspace membership, modes, interfaces, locks, package store, generator inputs and runtime
files. Source hashes cover private implementations, exported signatures, effects and
generic bodies. Keep generators in the workspace and regenerate adapters on schema changes.
New files and metadata changes conservatively recheck every entry. An edit to an existing
source rechecks every entry that read it. The driver passes the inventory identity
through `--incremental-context`. That option can invalidate units but cannot grant
permissions. No cached executable or test result substitutes for an execution.

Use an owner-only cache on a trusted local filesystem. Never import proofs from other
machines. A checksum detects accidental changes; a same-user writer is inside the trust
boundary. Rename publishes a complete flushed file. Ignore leftover `.pending-*` files.
Removing the cache is safe. Do not edit inputs during a check. Use a bounded directory
with regular files, no symlinks, no parent Capsule or external source roots, and at most
16384 directory entries. The driver accepts bundled resources and this checkout's standard
and runtime trees. Use ordinary `check` for other layouts.

## Reproduce

```sh
"$cc" build -O2 -I tetra-compiler -I . -o "$work/gen" tools/backend_adapters/main.t4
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
env -i PATH='' "$work/workspace-test" "$cc" "$work" "$work/check" "$work/gen"
env -i PATH='' "$work/packages-test" "$cc" "$work" "$work/check"
```

The interactive test uses three live stdio sessions with a private incremental
directory. It applies the returned edits, checks cancellation and diagnostics, runs
the renamed graph and serves /health from the rebuilt API. It requires the same
local PostgreSQL and OpenSSL tools as the
[workflow tests](../../examples/services/integrations/README.md).

The workspace fixture creates eight synthetic clients plus the API and front. Cold means an
empty check cache; neither the OS page cache nor the machine is reset. Each measured edit
changes one existing leaf. Each focused test must actually run. The package fixture serves
signed versions of the optional jobwire and jobpolicy packages on a temporary GET-only
loopback endpoint. It signs only test archives with a disposable key, closes the endpoint,
then executes both locks offline. A test-only revision function distinguishes the two
package versions. The clean and incremental programs must both return 10, 10, 11 and 10
across selection, replay, update and rollback. Numeric loopback downloads use native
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
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/service-test" testdata/selfhost/backend_build_service.t4
env -i PATH='' "$work/relink-test" "$cc" "$work" "$work/base"
env -i PATH='' "$work/bench" "$work/base" "$work" "$cc" "$baseline"
env -i PATH='' "$work/service-test" "$cc" "$work/builds"
```

The benchmark's last argument fixes the API's library inputs for both compilers. To check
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
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/handler-test" testdata/selfhost/backend_handler.t4
env -i PATH='' "$work/changes-test" "$work/base" "$work" "$cc" "$PWD"
env -i PATH='' "$work/handler-test" "$cc" "$work/changes"
```

The driver alternates calls, local bindings and branches. The service case changes
the jobs handler's cursor test. The separate handler test checks both responses
against a disposable database. The suspend case changes code around direct awaits.
The layout case must preserve 128 siblings per group. Only the final fanout
case measures a full layout rebuild outside the localized gates.

Keep sources, work directories, outputs and TMPDIR on the same SSD. Run the drivers
once idle and once with `testdata/selfhost/backend_contention.t4` built like the
other drivers. Pin that worker to one shared core. Pass the compiler and a fresh
private directory, wait for `pressure/ready`, then create `pressure/stop` there
after the runs. It overwrites and syncs 16 KiB at most 40 times per second for
at most ten minutes. The compiler under test must support `--no-incremental`.
For alternating edit-to-check and focused test pairs, build
`testdata/selfhost/backend_check_pairs.t4` like the other drivers. Pass the baseline
compiler, private directory, workspace checker and candidate compiler in that order.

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
Use `backend_default_cache.t4` for that candidate and `backend_project_cache.t4`
for the opt-in compiler, with the same arguments as the cache test above.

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
to a checked result and 29.156 ms for the focused test alone. On the edited module, each
build checked two bodies and reused 1600. Full hashing made a warm build of this small
client slower than a clean compile. The driver also rebuilds the real generated adapters
and runs both versions of a decoder before and after changing the allowed copies from
four to five.
