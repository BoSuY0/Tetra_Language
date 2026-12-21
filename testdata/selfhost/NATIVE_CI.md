# Native Linux x64 CI

In a clean checkout use the unpacked, bundled self-hosted compiler at `./t`.
If necessary, run `bash scripts/dev/bootstrap.sh --self-host -o ./t` first.
This setup command refuses to overwrite an existing file. Pass a new,
private directory outside the checkout. Run as an ordinary user. From the repository
root the complete native gate is one command:

```sh
./t run -O2 -I tetra-compiler -I . -I testdata/selfhost testdata/selfhost/native_ci.t4 \
    -- ./t "$(mktemp -d ../native-ci-XXXXXXXX)"
```

Keep the directory and both output streams when investigating a failure. The runner
creates a private child called `native`. Do not reuse a directory or run this on
untrusted code. The suites compile and run trusted examples, use loopback, generate
temporary test keys, and start short-lived child processes. They do not install a
service. This is a correctness gate. Performance measurements run separately.

No Go, Node or Python installation, package download, external network or Go result
cache is needed. The host must provide Linux procfs, executable temporary storage,
the native desktop and TLS libraries, gzip, binutils including objdump, OpenSSL and
PostgreSQL tools. Use a local filesystem that permits executable files, locks,
rename and sync. Keep loopback available when isolating the network. The regular
bootstrap can build a bundled launcher from the verified seed without Go. Its
separate `--self-host-check` integration tests need additional host tools.

## Required results

The entry point invokes `./t test --require-tests lib examples packages`. A failure,
no matches, a missing summary or fewer than the 48 baseline results fails the gate.
It also builds each of these 22 executables from source, with incremental compilation
disabled for suite builds. A missing input, abnormal termination, timeout, failure,
or missing or duplicate completion message fails the gate. Look for the final
`PASS native Linux x64 CI` and exit status zero. An individual PASS line is insufficient.

| Suite | Behavior checked |
| --- | --- |
| native_smoke | Asset indexes and pins, 140 live smoke results, copied CLI and heap routes |
| native_rebuild | Both seed digests, exact seed rebuild, identical stages 2, 3 and CLI |
| native_contracts | CLI status, lock repair, text and JSON errors, target rows and isolation |
| native_reports | Doctor, Markdown, HTML, format errors, interfaces and release hashes |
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
| backend_workspace | Generated files, handler edits, focused tests and invalidation |
| backend_packages | Private registry on loopback, offline locks, patching and rollback |
| backend_editor | Live stdio, denied and canceled edits and a real API handler |
| backend_mesh | Local service graph, negotiation, mutual TLS and revocation |
| backend_controls | Signals, resource misuse, heap and allocation profiles |
| native_corpus | 6,135 paired checks, 183 extra JSON pairs and 6,135 clean builds |

The workspace and package suites use a verified, byte-identical compiler copy in
the private directory. This isolates the compiler from undeclared library roots.
The source and asset tests use the checkout directly.

The unbundled recovery seed must reproduce itself with the default allocator.
Only stage 1 uses `--memory-runtime-v2`. Never store stage 1 as the recovery seed:
its heap shutdown checks require the original process, and a child of
`surface golden` cannot finalize that heap. The native gate builds the ordinary
unbundled compiler with stage 3 and compares it byte for byte with the decoded seed.
See the [seed procedure](../../docs/plans/b10-incremental-linux-x64.md#bootstrap-seed).

## Oracle and boundaries

`native.entries` contains Tetra inputs and provenance, not a reference executable.
Remove the trailing `|` and newline from each fragment to recover the sorted ASCII
JSON. The runner checks the digest before interpreting the entries. It uses the
frozen check and build bitmaps plus the explicit, reviewed decisions in
[the migration record](../../tetra-compiler/MIGRATION.md). It does not learn
expected results from the test compiler. There are 5,234 literals and 901 checkout
entries. The runner never executes arbitrary extracted programs. It checks failures
and inspects successful ELF or Wasm output. Every bare check must match the clean
exit code, stdout and stderr. The 183 CLI diagnostic literals also run with JSON
output in both modes. A literal is evidence for that input only. It does not
reproduce a surrounding Go test's generated files or assertions. For example, a
missing companion module may trigger an import error before an ownership check.

The native tests use public compiler behavior. They do not claim equivalence to Go
AST or IR objects, Go package layout, replay internals, release evidence, a browser,
GPU presentation, or a remote deployment. In particular the native compiler emits
PE for islands and can build the Surface example with its default allocator. The
old missing-adapter and allocator refusals belong to the reference implementation.
The current Island specification contains no executable example fences. The native
suite exercises the repository's runnable Island examples instead. Native formatting
checks token preservation on rewrite and idempotence, not Go AST equivalence.

Keep the [legacy CI](../../scripts/ci/README.md) and the separate bootstrap result
visible. This gate does not turn either of them into a pass.
