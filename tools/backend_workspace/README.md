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

Omit the option for an independent clean compile. The compiler resolves imports,
validates locks and scans the selected sources. It stores validated scalar bodies and
typed IR by module in a checksummed `.units` generation per entry and command.
It reads and hashes the running compiler on every incremental invocation. On eligible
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
and resolved paths. Other implementations conservatively invalidate importers.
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
    -o "$work/workspace-test" testdata/selfhost/backend_workspace.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost \
    -o "$work/packages-test" testdata/selfhost/backend_packages.t4
"$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/editor-test" testdata/selfhost/backend_editor.t4
env -i PATH='' "$work/units-test" "$cc" "$work"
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

For structural edits, use the bundled compiler from `4128e3132` as `$work/base`.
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
against a disposable database. The final shared layout case measures broad
invalidation separately. To measure the old compiler before making changes, build
`backend_before.t4` instead and supply two distinct paths to the same baseline bytes.
That driver checks parity and reports timing misses without requiring the new counters.

On the [recorded Linux host](../../docs/plans/2026-12-19-tetra-backend.md#native-acceptance),
the 52,097-line fixture had 51,424 synthetic lines. Over 20 leaf edits, p95 was 1155.125 ms
to a checked result and 29.156 ms for the focused test alone. On the edited module, each
build checked two bodies and reused 1600. Full hashing made a warm build of this small
client slower than a clean compile. The driver also rebuilds the real generated adapters
and runs both versions of a decoder before and after changing the allowed copies from
four to five.
