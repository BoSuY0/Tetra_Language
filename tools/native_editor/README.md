# Installed editor protocol checks

This Linux x64 comparison runs a trusted installed compiler over real pipes.
It covers [the live LSP fixture](../../testdata/selfhost/lsp.mjs) and the
build and execution of the resulting edit in the self-host script. The
reference route remains required. The tool does not start an editor UI.

From the source root, use a private directory and a compiler with a digest
from an independent build record. Use a new output directory each time.

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_editor/main.t4 -o "$work/editor"
env PATH='' "$work/editor" run "$compiler" "$approved" "$work/session"
env PATH='' "$work/editor" protocol "$compiler" "$approved" "$work/protocol"
env PATH='' "$work/editor" edits "$compiler" "$approved" "$work/edits"
```

The harness checks the compiler and three fixtures before launch. Each
execution gets a new bwrap namespace, empty PATH directory, private procfs
and no network access to other machines. The server sees only the installed
compiler, a Tetra pipe writer, its input, one fixture, libc and the loader
besides system devices. Neither the checkout nor any verifier is mounted.
Only compilation gets a writable output mount. This requires Linux user
namespaces and a quiescent, trusted host. It is not a sandbox for hostile code.

Each server must finish within 12 seconds. The pipe writer propagates the
server exit code. It treats a signal, short write or failed wait as failure.
Compilation and program execution each get 30 seconds. Keep the full output
directory. It contains the request frames, replies, diagnostics, NUL-delimited
arguments, environment, edits and product. Each exit row gives the time limit
in milliseconds, capture status, wait status, signal and code. A completed
comparison publishes `evidence.sha256` even on differences. Check the exit
code and comparison report. Paths without a leading slash are relative to
the output directory.

The two sessions check ordered responses independently of the LSP framing
reader. The first covers recovery from bad JSON, bounds, quick fixes, stale
changes, UTF-16 columns, navigation, closing a document and a core import.
The second uses [the shared transcript](../../cli/internal/cmd/testdata/lsp/full_session.jsonl).
The fixture is ASCII. Its quick fix must be an insertion inside the document.
The original program must fail for the missing effect without leaving a
product. The edited program must build, print exactly `x` and exit 42.

The separate protocol check exercises numeric and string error IDs, an
escaped unknown method, notifications, shutdown before initialization,
empty results for unknown documents and errors for malformed parameters.
It requests a definition before opening, while open, after closing and
after reopening. Closing an unknown URI cannot make it a closed document.
The third session opens the same source under two URIs. Closing one twice
and sending a late change must not affect the other. Definition must return
`null` for a never-opened URI and error `-32602` for each closed URI. Reopening
one buffer with a moved declaration must return the new location and leave
the other URI closed. The inspector accepts the original 16 replies. Four
child processes must reject one wrong answer each, with valid framing and IDs.

The edits check runs the three Unicode comment cases from the pinned
sessions. For each header, the driver applies the reported insertion at
the UTF-16 position. The resulting document must equal the source in the
second request stream byte for byte. After the edit the server must return
no diagnostics or further quick fixes. The native diagnostic code differs
from the reference. Full comparison continues to report it.

To diagnose captured replies without invoking a compiler:

```sh
env PATH='' "$work/editor" inspect live "$work/session/live.out"
env PATH='' "$work/editor" inspect shared "$work/session/shared.out"
env PATH='' "$work/editor" inspect lifetime "$work/protocol/lifetime.out"
env PATH='' "$work/editor" inspect distinct "$work/protocol/distinct.out"
```

These commands check structure and meaning only. They cannot prove execution.
On separate copies, change the character column 17 to 18 in the second
document, change TETRA2001 to TETRA2002 or remove the final response byte.
Each must fail. Do not refresh pins or expected fields from candidate output.

## Frozen CLI sessions

```sh
env PATH='' "$work/editor" compare "$compiler" "$approved" "$work/comparison"
```

This runs each of 36 sessions in a separate process. The pinned
[archive](stdio.sessions) contains both directions from the Go tests.
It requires no reference executable. Each `@` line names a test and session.
A `?` line starts a request or notification. An `!` line starts a reply or
publication. Join subsequent `+` lines without the marker or newline. The
body length in bytes determines the original Content-Length header.

`observations.tsv` gives the case, one-based frame ordinal, result and
first differing JSON path when available. Order matters for frames and
arrays. Objects compare by unique decoded keys. String escapes and JSON
spacing may differ. Numbers retain their original spelling. Missing and
extra frames fail. All reference processes exited zero with empty stderr.
A server exit of one counts as a difference and permits the next session
to run. Other nonzero exits, signals, stderr or malformed output stop the
comparison. Check `comparison.txt`, individual exit rows and raw streams.
The comparison is intentionally stricter than individual Go assertions.
Replaying a second session does not prove that applying a candidate edit
produced its input. Keep the separate live check.

For maintainers who have the original, private Go captures:

```sh
env PATH='' "$work/editor" pack "$raw" "$work/reference.sessions"
env PATH='' "$work/editor" audit "$work/reference.sessions" "$raw"
```

The input tree has one directory per test invocation with files named
`input` and `output`. Replace slashes in subtest names by two underscores
and append a dot and the session number, starting at one. Packing requires
the original digest and a new output file. Audit checks request bytes
and response values against the pinned archive without running the server.

## Repository transcript validator

The comparison implementation of `validate-lsp-stdio` reads a captured
response stream or an interleaved stream of requests and responses.
It does not need the checkout, Go, a server, or any pinned test files.

```sh
env PATH='' "$work/editor" validate-lsp-stdio --transcript "$work/session/shared.out"
```

A valid transcript exits zero without output. Invalid input exits one
with a diagnostic. Missing arguments exit two. The frame limit here is
4 MiB, independent of the installed server. The native reader bounds
the whole transcript at 16 MiB. It requires unique keys, correlates
numeric and string IDs separately and requires all ten response types.
It checks diagnostics after changes and the editor-specific result shapes.
Validation alone cannot establish that the server produced the transcript.

To compare against the private command fixtures, point `cases` at the
original captures, one directory per Go test with `input` and `output`:

```sh
env PATH='' "$work/editor" check-validator "$cases" "$work/validation"
```

The parent verifies a digest over the sorted names and both byte hashes.
Each case launches a fresh Tetra process with an empty environment. The
parent compares status, stdout and stderr. It accounts for the extra
status line printed by the Go launcher on rejection. The last two cases
exercise the frame size limit and decoding a normal exit notification.

Do not switch CI on these results. Native checks are stricter on unknown
response IDs, repeated IDs, null diagnostics and non-null shutdown results.
Go accepts a wider set of header spellings and has no aggregate file cap.

## File analysis validator

The separate smoke validator checks the structure of JSON or TOON reports,
diagnostic severities and positions, duplicate symbols and hovers, and the
symbol name and position for each hover.

```sh
env PATH='' "$compiler" lsp --stdio-smoke examples/cli/flow/flow_hello.tetra >"$work/flow.json"
env PATH='' "$work/editor" validate-lsp-smoke --report "$work/flow.json"
env PATH='' "$work/editor" check-smoke "$smoke_cases" "$work/smoke-check"
```

Use `--format=toon` on both commands for explicit TOON. The validator
defaults to auto detection. The comparison checks the digest of the
[schema](../internal/reportverify/schemas/lsp-smoke.json) and the private
captures. It uses the same layout as the transcript cases, with two
underscores for the slash in each subtest name. The validator implements
these schema rules directly. It does not interpret arbitrary schemas.
The native reader currently limits JSON to 4 MiB and TOON input to
16 KiB. The reference accepts reports up to 64 MiB. Keep the reference
route until limits and format compatibility have been reviewed.
