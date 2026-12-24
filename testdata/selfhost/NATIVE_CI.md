# Native Linux x64 CI

Use a clean, trusted Linux x64 checkout with no previous compiler or caches.
Run as an ordinary user in an isolated environment. Disable external networking,
retain loopback and use private temporary storage. Supply only the dependencies below.
Omit bundled runtimes too, including the Python installation in the roadmap capsule.
Do not bind the host root or rely on PATH filtering for isolation.

From the repository root, stop at the first unexpected status:

```sh
work=$(mktemp -d ../native-ci-XXXXXXXX)
bash scripts/dev/bootstrap.sh --self-host -o "$PWD/t"
./t check --no-incremental examples/cli/contracts/main.t4
./t build --no-incremental -o "$work/contracts" examples/cli/contracts/main.t4
./t test --require-tests lib examples packages
./t run -O2 -I tetra-compiler -I . -I testdata/selfhost testdata/selfhost/native_ci.t4 \
    -- ./t "$work"
```

Keep the directory and both output streams when investigating a failure. The runner
creates a private child called `native`. Do not reuse a directory or run this on
untrusted code. The suites compile and run trusted examples, use loopback, generate
temporary test keys, and start short-lived child processes. They do not install a
service. Bootstrap refuses an existing output. On a digest mismatch, recover both seed
files from the same trusted revision. On any interrupted run, keep the old directory,
start from another clean path with empty caches and use a fresh work directory.
Do not promote a compiler built from a failed check.

No Go, Node or Python installation, package download, external network or Go result
cache is needed. The checkout may omit every Go source, module and workspace file.
Commands create their caches in the checkout, so it must be writable; a throwaway
overlay over a read-only tree is enough. The host must provide:

- Linux procfs, executable temporary storage and a writable /tmp for short socket names;
- nested user and mount namespaces, and kernel support for 32-bit x86 programs;
- Bash, coreutils, grep, gzip and the standard Unix text tools;
- a C toolchain: cc, clang, as, ar, ld, lld, objcopy and objdump;
- the native desktop, SQLite and TLS libraries with their linker names, and OpenSSL;
- a Vulkan driver that the loader finds, for example SwiftShader in
  /usr/share/vulkan/icd.d;
- curl, spirv-val, git and a D-Bus session: dbus-daemon, dbus-run-session, busctl and the
  AT-SPI service of at-spi2-core.

A missing tool fails its suite. No suite skips a check that it cannot run.
Studio requires /usr/lib/chromium/chromium with its resources and software Vulkan
driver, the Vulkan loader, fonts and dbus-daemon. It needs no GPU and no desktop session.
The test runs trusted local pages with Chromium's internal sandbox disabled. Keep an outer
namespace sandbox. No debugging port is opened. The desktop programs draw into a small
Wayland compositor in `studio_window.t4`, which also sends keys and owns the clipboard.
Use a local filesystem that permits executable files, locks,
rename and sync. Keep loopback available when isolating the network. The regular
bootstrap can build a bundled launcher from the verified seed without Go. Its
separate `--self-host-check` integration tests need additional host tools.

## Required results

The runner builds the [test core](../../tools/native_verify/README.md) with the compiler under
test and starts the groups `native-ci` and `source` without any earlier pass. The rows are in
[tests.entries](../../tools/native_verify/tests.entries). The core compares the ordered PASS
records and the names of all source tests with these rows. Abnormal termination, a timeout, a
missing or repeated record, an unexpected test name and an unfinished coverage review all fail
the gate. `scripts/dev/verify run group:core` tests the core itself with damaged tests. Look for
the final `PASS native Linux x64 CI` and exit status zero. An individual PASS line is
insufficient.

| Suite | Behavior checked |
| --- | --- |
| native_smoke | Asset indexes and pins, 140 live smoke results, copied CLI and heap routes |
| native_rebuild | Both seed digests, exact seed rebuild, identical stages 2, 3 and CLI |
| native_contracts | CLI status, lock repair, text and JSON errors, target rows and isolation |
| native_reports | Doctor, Markdown, HTML, format errors, interfaces and release hashes |
| native_lifetimes | 206 complete CLI diagnostics, storage guards and slice writeback |
| native_semantics | 418 complete direct helper cases, including 363 required rejections |
| native_projects | 457 compiled ELF executions, 159 complete rejection cases and controls |
| native_public | Wasm and x32, reproducible UI packages, option errors and budget limits |
| native_studio | First frame, pixels, input, resize and page host in Chromium, desktop window |
| native_fixtures | Current paths for the legacy Capsule matrix, lock digest and NeedMap |
| native_products | Web sidecars and hashes, native events, traps, Surface and PE images |
| native_examples | Kernels, bounded actor tasks, islands, services and runtime traps |
| native_sources | Flow grammar, formatting, Surface migration, interfaces and linked objects |
| backend_blocks | Clustered known effects and paired identity |
| backend_incremental | Body, import, layout, async, cancellation and language-server edits |
| backend_default_cache | Bare builds, isolation, slot collisions and fallback |
| backend_project_cache | Explicit automatic builds and independent clean output |
| backend_check_cache | Check identity, transitive edits, recovery, permissions and writers |
| backend_output | Output durability, metadata, short writes and races |
| backend_relink | Image replacement, flags, effects, ownership and runtime inputs |
| backend_session | Client exits, edits, invalidation, peer checks, crashes and idle shutdown |
| backend_workspace | Data files, decoder edits, focused tests and invalidation |
| backend_packages | Private registry on loopback, offline locks, patching and rollback |
| backend_editor | Live stdio, denied and canceled edits, closed workspace files, an API handler |
| backend_mesh | Local service graph, negotiation, mutual TLS and revocation |
| backend_controls | Signals, resource misuse, heap and allocation profiles |
| native_numbers | 705 elementary function and 151 decimal results at -O0 and -O3 |
| native_unicode | Official bidi, line-break and grapheme rows in compiled programs |
| native_toon | Strict TOON v3.3 input and output of the pinned upstream fixtures |
| native_obligations | Exact inputs, commands and observations of ported public tests |
| native_actor_net | Packets, authenticated brokers, routing and reconnection of nodes |
| native_services | TLS 1.3 peers, an HTTP session and an HTTPS service |
| native_reference | Recorded public actions and assertions of the legacy tests |
| native_corpus | 6,093 three-way checks, 183 extra JSON cases and 6,093 clean builds |
| native_coverage | Versioned source, outcome, assertion location and native evidence checks |

The workspace and package suites use a verified, byte-identical compiler copy in
the private directory. This isolates the compiler from undeclared library roots.
The source and asset tests use the checkout directly.

The unbundled recovery seed must reproduce itself with the default allocator.
Only stage 1 uses `--memory-runtime-v2`. Never store stage 1 as the recovery seed:
its heap shutdown checks require the original process, and a child of
`surface golden` cannot finalize that heap. The native gate builds the ordinary
unbundled compiler with stage 3 and compares it byte for byte with the decoded seed.
See the [seed procedure](../../docs/plans/b10-incremental-linux-x64.md#bootstrap-seed).

## Structured input

Commands that read JSON or TOON refuse duplicate keys, invalid UTF-8 and a wrong number
type, also in fields that they do not use. The TOON decoder accepts strict v3.3 with
two-space indentation; `native_toon` runs every upstream fixture of that mode. Three forms
that the reference reads are refused: a bare quote inside a quoted string, a sign in an
array count and values on the line of a table header. Object keys match exactly, while the
reference also accepts another letter case.

## Coverage ledger

`coverage.entries` starts with `tetra.coverage.v1`. F/H identify source and SHA-256.
D is its declaration range. T names the parent; N adds a nested suffix. Both carry
three historical outcomes (combined, clean main, candidate; p/f/s/- for pass, fail,
skip or absent), followed by a proof ID or ?. A records line, byte column and call
for a potential assertion or helper. These sites are ordered within a declaration.
Nested results share the enclosing site's inventory. Sites are leads for review, not
proof that a dynamic assertion ran. Z counts declarations, children, sites, repeated
names and proof IDs. A name alone is never a key.

K retains the old classification: U unmapped, L literal only, I internal or API,
T tooling, S semantic, B lifetime, J diagnostic pair, O other. No classification
waives a test. S/P/L/O proof numbers index the semantic, project, lifetime and
ownership books respectively, starting at one. Named roles refer to `review.entries`
and its documented command cases. A question mark refers to the reference books below.
The suite checks uniqueness, declaration identity, book pins, suite procedure names and
the revision of each source file. It fails on a missing, stale or duplicate decision and
on any unresolved row. Never infer coverage from a matching literal, a passing historical
result or a label such as internal.

For maintenance only, use a read-only reference checkout, the archived test map and
three-run inventory, and the matching historical source tree for removed declarations.
Set MAP, INVENTORY and HISTORY to their absolute paths. Use a fresh private directory.

```sh
out=$(mktemp -d ../review-XXXXXXXX)
git ls-files -- '*_test.go' > "$out/files"
./t build -I . -I tetra-compiler -I testdata/selfhost -o "$out/index" \
    testdata/selfhost/native_inventory.t4
"$out/index" ./t "$out" "$MAP" "$INVENTORY" "$out/files" "$HISTORY" > "$out/coverage.entries"
```

Compare the ledger and `inventory/{projects,studio}.entries` in that directory to
the reviewed files. Reconcile every difference with source assertions and rerun the
affected suite before updating pins. The ordinary gate does not use these inputs
or execute the inventory generator.

## Reference books

`reference/index.entries` lists the shards with their tests, checks and SHA-256. A shard
holds the public behavior of the legacy tests as data. F/H name a test file and its
revision. `=` rows hold the inputs and `%` rows the reasons of that file. Below each test,
`!` rows are actions, `?` rows assertions and `&` rows expressions that later rows share.
Actions write files below a private directory, run the compiler or a finished program, and
read results. An assertion compares observations of this run with a constant, or with
each other. A changed observation fails the test. No book holds expected output that was
copied from the native compiler. Each test ends with its decisions:

- N: replayed. Notes (`~`) mark assertions about private Go values, which have no credit.
- W: one decision for the whole test, either a port (`ported: suite case`) or an exclusion
  (`reviewed: reason`). A port must name an existing case.
- E: the test only inspects a private Go value; the first note names its symbol and lines.
- L: the test has no assertion about an observation.

A test that never runs a native program or reads a repository file has no native evidence.
It needs a reviewed reason. `reference/differences.entries` is the reviewed table. A row
names a reference assertion, the native result and one proof: `!run` builds the accepted
program at -O0 and -O3 and compares both executions, `!refused` requires a refusal of the
same source, and `!none` marks a difference in wording or in a private report. `wording.entries`
pairs a fragment of a reference diagnostic with the native text of the same error. The
decisions behind these reasons are in [the migration record](../../tetra-compiler/MIGRATION.md).

`obligations.entries` holds the ports. The comment in `native_obligations.t4` defines its
rows. An `@` row names the covered reference test. `scheduler.object` is an object file of
the reference compiler (SHA-256 `73b98abeb397d17c4d4ff30998fa61e4ba843a6a4b5967938c6a3871e4e140d5`).
The native linker must accept it.

The books change only in maintenance. `reference_eval.t4` interprets legacy test source as
data. It never runs Go. It maps public helper calls to compiler commands and refuses to
continue on an unknown construct. Build the tools with the include flags of the runner:

```sh
books=testdata/selfhost/reference
"$out/reference_eval" ./t "$out/work" DIR "$out/raw/FILE.entries" FILE \
    $books/wording.entries - $books/differences.entries
"$out/reference_books" ./t "$out/pack" "$out/raw" "$out/reference"
```

Evaluate in a disposable overlay of the checkout, because commands leave caches there.
DIR is a package directory and FILE one of its test files; the raw name replaces each
slash of the path with an underscore. If the ledger lists a second revision of a file, put
the first eight digits of its digest before `.entries`. Read every FAIL, OPEN and VACANT
row of the output. Fix the compiler, port the test or review the difference before packing.

`reference_audit.t4` checks the exclusions against the reference sources. It follows each
excluded test through the helpers of its package. A test is a lead if it runs a command, starts
a program, names the command, calls the build API or holds a Tetra program. Each lead needs one
of two proofs:

- No import path leads from `cli/cmd/tetra` to its package, it does not reach the command or the
  build API, and its decision in the book is reviewed.
- A rule in `exclusions.entries` covers it. The rule names the native tests that show the public
  result, or states why there is no result. It can also name a symbol that no source below `cli/`
  may use, or quote the source that settles the question. The comment in the tool defines the rows.

A missing decision, an unused or repeated rule, an unknown native test, a changed quotation or a
used symbol fails the audit. Run it after packing. Tests of code that has left this repository
exist only in the history, so the audit reads the Go sources of the revision that holds every
reference test. Lay the same sources over the checkout to evaluate such a file. The books also
hold nine tests that exist only in the main revision of the ledger, so the audit reads their
packages from that revision:

```sh
go="$out/go"; old="$out/main"; mkdir "$go" "$old"
git archive 3796ca713 | tar -x -C "$go" --wildcards '*.go'
git archive 0d34d6733 tools/internal/repocmd/validate-doctor tools/internal/verify/native \
    tools/internal/repocmd/validate-test-report tools/scriptstest/workflows | tar -x -C "$old"
(cd "$go" && find . -name '*.go' -printf '%P\n') > "$out/files"
(cd "$old" && find tools -name '*.go') > "$out/main.files"
"$out/reference_audit" "$PWD" "$go" "$out/files" "$old" "$out/main.files"
```

`browser_host.entries` holds the contract scripts of the page host. The host is the script
that a Web build of a Surface program writes. `native_studio` runs each script in a real page,
and one copy with a wrong expectation must fail.

## Oracle and boundaries

`native.entries` contains Tetra inputs and provenance, not a reference executable.
Remove the trailing `|` and newline from each fragment to recover the sorted ASCII
JSON. The runner checks the digest before interpreting the entries. It uses the
frozen check and build bitmaps plus the explicit, reviewed decisions in
[the migration record](../../tetra-compiler/MIGRATION.md). It does not learn
expected results from the test compiler. There are 5,234 literals and 901 checkout
entries. The runner never executes arbitrary extracted programs. It checks failures
and inspects successful ELF or Wasm output. Bare and project-cache checks must
match the clean exit code, stdout and stderr. The 183 CLI diagnostic literals
also run with JSON in all three modes. A literal is evidence for that input only. It does not
reproduce a surrounding Go test's generated files or assertions. For example, a
missing companion module may trigger an import error before an ownership check.

The lifetime suite also reconstructs 79 complete CLI tests. Each case label names
the suffix of `TestCheckCommandJSONDiagnosticsFor`, followed by the optional table
row after `/`. The two pinned books have the following sources in `cli/internal/cmd`:

| Book | Test files | Tests | Cases |
| --- | --- | ---: | ---: |
| lifetime.entries | check_diagnostics_lifetime_{ptr,global_assignment,borrow}_test.go | 50 | 89 |
| ownership.entries | check_diagnostics_ownership_borrow_*_test.go | 29 | 117 |

In a book, `=` specifies the diagnostic number and file, `!` a required message
fragment and `@` the file slot for a complete source. Use the matching CLI test
as the oracle, including all companion files. Compare clean, bare, project and explicit directory
checks for exit status, empty stdout and identical structured stderr. Verify
severity, message, path and positive coordinates. The typed-task case requires
only severity and message in the reference (number zero in the book). Separate
negative tests require imported owned slice globals to fail even without a store.
A runnable test checks that self-assignment preserves an inout slice's backing.

`semantics.entries` preserves the full programs and expected substrings from
direct semantic assertions in the compiler driver and compiler tests. Each
record gives the test name, declaration location, helper, expected substring
and source. A line that starts with `-` includes the newline. A line that
starts with `+` does not. The last `|` is a delimiter. The test includes
the shared island factory where the source expression requires it.

`native_semantics` requires all 55 positive programs to check and all 363
negatives to fail for the stated reason. It compares exit status, stdout
and stderr across clean, bare, project and explicit directory checks. It does not run
the programs or claim to test Go lowering objects. Cache parity alone does
not satisfy a diagnostic assertion. For the three independent setup errors documented
in [n44c](../../tetra-compiler/MIGRATION.md), require the original program's exact earlier
error, the reference assertion on a valid setup and a passing control. The mixed pointer
and integer arms, forged task and invalid task error type remain negative inputs.
Additional controls check origin, ownership transfer and loop edges in all four modes.
Read the individual FAIL lines even if the cache parity counter is zero. Table-driven, generated and
multi-file reference cases need separate fixtures; there is no implicit
pass for those tests.

The consumer cases in `backend_incremental` cover reuse after an unused export,
a sibling signature edit, a transitive signature edit and an allocating producer
change. Force unit replay and require both IR and machine-code counters in the
unchanged caller. Compare clean and warm executable bytes and exit codes. A
shifted ordinal must still call the correct function. Private targets, arity,
effect, result type and producer errors must keep the same diagnostics.

The native tests use public compiler behavior. They do not claim equivalence to Go
AST or IR objects, Go package layout, replay internals, all release evidence,
other browsers, other GPU drivers or a remote deployment. The native compiler emits
PE for islands and can build the Surface example with its default allocator. The
old missing-adapter and allocator refusals belong to the reference implementation.
The current Island specification contains no executable example fences. The native
suite exercises the repository's runnable Island examples instead. Native formatting
checks token preservation on rewrite and idempotence, not Go AST equivalence.

Keep the [legacy CI](../../scripts/ci/README.md) and the separate bootstrap result
visible. This gate does not turn either of them into a pass.
