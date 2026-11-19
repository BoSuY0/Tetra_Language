# Deep test evidence: Memory and Unicode

At reviewed commit `faeb3bf6a75616a18ed89e172aeae12d2de6b3df`,
none of the three deep test profiles has a retained source that binds
its exact child results and protocol observations to its planned attempt.
The existing runner checks are useful, but a read-only adapter cannot
recover facts they never kept or join files that were never bound.
This is a source audit; no Memory soak or Unicode conformance test ran.

## Expected roster and revision

[SWO-57's inventory builder](../../tools/cmd/verify/nested_contract.go)
reads the approved Git tree, resolves the declared input objects, and
hashes each compact family JSON with `revision_sha256` empty. The freeze is
`1b53c152cb408e61b9a5f2845a83d723532e592c` (portable model
`19eb0c22185422b43ea0a91c96be38cfa5931a10`).
`verify nested-inventory` can list these profiles independently;
`plan-full --nested` and the nested wrapper producer and comparator
support the Linux full-wrapper profile, not a deep-profile attempt.

Both Memory families take the same 36 `run` IDs for `linux-x64` from the
[`cold.sharded-historical-soaks` leg](../../scripts/ci/test-tiers.json).
Twelve are top-level test names and 24 are subtest paths; matching a
parent is not sufficient to cover its required descendants. The ordered,
LF-terminated ID list has SHA-256
`420a991b7200435a1246395cfafa2b1528c9e0ff2f5a5442d868b888164f8931`
at the historical approved commit, the generator freeze, and the reviewed
commit. The profiles differ in protocol and environment:

| Family/profile | Protocol | `TETRA_MEMORY_SOAK_TIER` |
| --- | --- | --- |
| `cold.sharded-historical-soaks` | `light-200k-vmhwm.v1` | `light` |
| `historical-exact-memory` | `historical-exact-2m-smaps.v1` | empty |

`short` is 200,000 rounds with the exact observer; it is neither profile.
The Memory pins cover the tier and CI README, `compiler/tests/memory`,
`compiler/internal/testkit`, and `tools/internal/goshard/memory_exact.go`.
They don't close over all compiler, binary and runner inputs.

`unicode17-release-conformance` uses `unicode-17.0.0-full-corpus.v1`
on `linux-x64`. It requires `TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1` and
empty `TETRA_BIDI_CASE_START` and `TETRA_BIDI_CASE_END`. Under
`./compiler/tests/semantics/` it requires two `run` parents:

- `TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime`
- `TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime`

Each parent's `failure-status` is a rejection terminal. Bidi also requires
its children `removed-scalar-level` and `visual-order`. LineBreak requires
`terminal-boundary`, `wrong-fixture`, `oversized`, `malformed-row`,
`truncated` and `trailing` under its `failure-status`. That is ten
rejection terminals total. Dynamic batches and other release gates are
explicitly unresolved, not extra credits from a parent pass. The pins
cover the tier and CI README, the three Unicode conformance, runner and
fixture Go test files, and the two compressed Unicode 17 corpora. They do
not explicitly pin the four embedded `.t4` inputs or the compiled checker.

The historical approved SHA is `ebeb98afa1ce716c9d2d590e4a51a3829a8717a2`.
The reviewed commit has identical objects for all the other listed Memory
and Unicode pins, but both shared pins changed:

- `scripts/ci/test-tiers.json`: from `3f1eb8ef593d2629a6f6ca3087a36fb252a81e67`
  to `db9fa9756be76832cdd471beff7432230c294483`.
- `scripts/ci/README.md`: from `55c3daf25a9374b71d21cad446b2760e9fab2040`
  to `742de5833d42ef44836ff03436f6821401228130`.

`requireNestedRevisions` compares object IDs, not roster equality. Listing
a new expected roster from the reviewed commit is not reapproval or
evidence that those versions ran.

## What the current runners retain

**Historical exact Memory.**
[`runTieredSoakRSSV19`](../../compiler/tests/memory/soak_parameters_v19_test.go)
logs the selected tier, rounds and observer. The
[exact native observer](../../compiler/internal/testkit/native_exact_rss_v10c_linux_amd64.go)
checks native exit zero, at least two samples and positive RSS. It logs
smaps Rss, Pss, AnonHugePages and sample count, not a separately bound
native terminal.
The [standalone sharder](../../tools/cmd/go-shard/main.go) can enable
`--exact-memory-slots`.
[Its check](../../tools/internal/goshard/memory_exact.go) requires one
historical 2,000,000-round marker, one exact smaps line with a positive
sample count, and a Go pass for each planned name. It does not compare
sample counts to independently approved per-leaf counts.

[The sharder](../../tools/internal/goshard/runner.go) writes `tests.json`
(listed names from built test binaries) and `results.json` (named outcomes
and optional exact sample counts). Only
[`shards/*.jsonl`](../../tools/internal/goshard/execute.go) retains
the `test2json` stream with original output. The sharder checks duplicate
terminals and requires explicit Go terminal output for pass and skip:
`test2json` can synthesize a pass. Failed scope accounting, including
disallowed swap, can turn passes into `not_measured` in the summary.
Neither file's path nor a shared test name binds it to the SWO-57 attempt,
family, effective shard command, or tested inputs. There is no per-test
OS exit in the sharder result. The older local exact-full assembly at
`bf6f01e5f8f196de4400c356bd611cd0e8d764e5` is not in this source ancestry.

**Light Memory.** The
[light observer](../../compiler/internal/testkit/native_light_soak_v19_linux_amd64.go)
checks the marked loop boundary, zero live allocations/bytes, a positive
`VmHWM` within the cap, and a genuine native exit zero with the required
output. Its Go log records counters, `VmHWM` and native exit; it is not
an exact smaps trace.
[`verify full --cold`](../../scripts/ci/README.md#verify)
uses the light tier. [Its sharded leg](../../tools/internal/verify/full/legs.go)
checks named case outcomes under its own skip/proof rules and doesn't
enable `ExactMemorySlots`. It
reads scratch `results.json`, projects status/detail/duration into
`full.json` and `receipt.json`, and writes reconstructed
action/package/test events to the run's `results.jsonl`. The latter is
not the shard stream: it has no original marker, measurement, native
status or explicit Go terminal output. The receipt can normalize
`not_measured` to failure, while the reconstructed event retains that
action. Missing projection after an executor failure is not a terminal.

[The full runner](../../tools/internal/verify/full/machine.go) binds its
run, sealed image/tree and shared environment digest. It doesn't
digest and join the slot-local shard streams and effective shard inputs
to exact SWO-57 attempt/family identities. Slot scratch can retain raw
files; retention is not a receipt reference. Optional `--maps` runs a
separate mapping phase; it cannot recover the first attempt's data.
[The ledger reader](../../tools/internal/verify/ledger/ledger.go)
checks the journal, result actions and full run ID. It uses the last
terminal for each ID and can explain a parent failure by a descendant.
It does not validate an attempt-bound shard stream or a native exit.

**Unicode.** The
[exhaustive tests](../../compiler/tests/semantics/surface_text_unicode_conformance_test.go)
load 91,707 Bidi and 19,338 LineBreak rows. With the prescribed settings,
the
[checker harness](../../compiler/tests/semantics/surface_text_unicode_conformance_runner_test.go)
uses 4,096-row batches: 23 Bidi and 5 LineBreak, named with inclusive bounds.
These are source-derived expectations, not a discovered active roster.
A Bidi range override narrows the run and omits the whole-file rejection
group when it excludes part of the corpus. Default approved skips, sample
ranges and fixture-parser tests are not whole-file evidence.

The harness sends a length-framed stdin to the compiled checker. It
locally asserts native exit 42 with the exact `P` status and row count
for a good frame, or exit 1 with the exact `F` row/check status for a
rejected frame, and empty stderr in both cases. Each `failure-status`
body also runs inline controls at rows 41 and 255 that have no individual
Go terminal ID. Matches return silently: neither raw Go JSON nor the
normalized receipt reports the checker identity, actual frame, stdout,
stderr and observed native exit for each call. A passing Go rejection
subtest cannot be translated into a witnessed native exit 1.

**Other receipt paths.**
[Interactive `verify run --fresh`](../../tools/cmd/verify/owner.go)
bypasses proof reuse. It defaults an absent Memory tier to light and
preserves an explicit empty value; the environment policy allows the
Unicode switches. [Its execution path](../../tools/cmd/verify/execute.go)
keeps Go JSON from `go test -json -count=1` for selected invocations,
including descendant events, and separately logs job exit. A parent
receipt row can stand in for passing or failing descendants. The quick receipt's
image and environment digest aren't a deep plan/family pin or a
per-invocation binary/input closure. An ordinary sealed quick capture
doesn't record a Git tree. Neither `--fresh` nor a named selector
makes it a deep-profile receipt.
[The canonical Go wrapper capture](../../tools/cmd/validate-test-all-summary/capture_go.go)
requires ordinary unsharded argv and the default Unicode and Memory
switches (including an empty Memory tier). It handles its own
top-level Go roster, leaves sharding unresolved, and doesn't qualify
either light or exhaustive Unicode. A historical marker in that Go
stream isn't a bound 36-leaf exact profile.

## Smallest missing interface

A producer must bind the stream at execution time to an independently
pinned plan/attempt, candidate tree, family revision and target. It must
retain length/digest references for the raw events and for the actual
command, effective environment, compiled subjects/checkers and relevant
source and fixture inputs. Then a reader can reconcile exact child IDs
and explicit terminals and reject duplicate or conflicting observations.
Keep failure, skip, not measured and not observed distinct; none can substitute for a pass.
Never borrow exit codes from enclosing commands.

For Memory, bind each named terminal to that leaf's exact or light
protocol observations and the execution scope's swap disposition;
keep the existing counters, units and sample count without translating
light into exact. For Unicode, retain the actual checker/frame
association, fixture revisions, batch bounds/row counts, native exit
and status bytes for each positive and negative call, including the
inline controls. The independently approved plan must still resolve
the expected dynamic coverage and relevant runtime revisions. A
digest taken later cannot prove which bytes a process actually used.
No existing receipt supplies this join, so there is no inactive reader
to enable and no new qualified result.
