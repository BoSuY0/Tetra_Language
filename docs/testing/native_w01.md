# W01 source verification evidence

Status: **comparing**, Linux x64 only. These are proposed obligation links, not
retirement decisions. No second reviewer has approved them. Keep the Go gates.
See the [casebook](native_casebook.md#w01--native-control-path) and
[local evidence](native_progress.md#w01-source-stage-and-report-readers-on-linux-x64).

## Report validation

Legacy package: `tools/internal/repocmd/validate-test-report`. Common helpers:
[Go envelope](../../tools/internal/verify/testreport/report.go),
[decoder](../../tools/internal/reportdecode/reportdecode.go) and
[source reader](../../tools/internal/repocmd/validate-test-report/source.go).
Native checks use [the same verdict code](../../tools/native_verify/main.parts/report.t4)
as execution and replay. The [inspection reader](../../tools/native_verify/main.parts/reader.t4)
does not infer acceptance from structural validity.

For the [15 legacy structural tests][main], prefix each name below with
`TestValidateTestReport`. File labels name concrete cases in the
[hand-authored Tetra controls][reports]. The native reader must reject malformed
data with status 2. The Go reader uses 1. A valid failure is inspectable in both.

| Legacy suffix | Native input | Required observation |
| --- | --- | --- |
| AcceptsValidReport | failure.json | One pass and one failure, valid, not verified |
| AcceptsTOONReport | ordinary.toon | Valid TOON; truncated.toon must fail |
| AcceptsOptionalTargetIdentity | target.json | Optional linux-x32 accepted offline |
| RejectsNullArrays | null.json | Null is not an empty list |
| RejectsUnknownFields | unknown.json | Extra root field refused |
| RejectsCountMismatch | count.json | Totals recomputed |
| RejectsPassedResultWithNonZeroExit | bad-pass.json | Contradictory pass refused |
| RejectsFailedResultWithoutFailureDetail | silent.json | Silent failure refused |
| RejectsDuplicateResultNameInFile | name.json | A label cannot repeat in a file |
| RejectsNegativeDurations | negative.json | Negative case duration refused |
| RejectsDuplicateIndexInFile | index.json | Repeated index refused |
| RejectsMissingSyntheticFunction | symbol.json | Plain function name refused |
| RejectsNonSequentialIndex | gap.json | Unbound ordinal gap refused |
| RejectsUnsortedResultOrder | unsorted.toon | Reversed file order refused |
| RejectsEmptySelection | empty.json | Empty arrays cannot prove execution |

Additional controls: escaped duplicate keys, invalid UTF-8, trailing data, integer
overflow, missing ordinal, duplicate function, and incorrect duration at file and
report levels. These exercise the native result, not the wording of Go diagnostics.
The native source verdict checks the full generated symbol and requires both a
nonzero exit and an error on failure. The Go structural validator checks the prefix
and allows either failure detail. These rules are not interchangeable.

### Source-bound obligations

The five [source tests][source] also depend on compiler parsing and discovery.
The candidate scans every eligible file, verifies the reviewed registry, then
checks inventory and results. It is a token reader, not a complete syntax parser.

- `TestSourceTestInventoryUsesCompilerDeclarations` → `report_sources`,
  `mirror_controls`, `shared_names`. Exclude hidden directories, manifests,
  out-of-root files, comment text and string literals. Keep escaped multiline
  Unicode names and equal labels in different files. The candidate has fixed
  roots; the reference also accepts subsets and different root orders.
- `TestSourceTestInventoryRefusesSymlinksAndMalformedSources` → `changed_sources`.
  Reject an alias and a registered label with a missing body. The clean
  positive controls precede both edits.
- `TestSourceTestReportMatchesEveryDeclaration` → `source_controls`,
  `shared_names`, `changed_sources`. Compare two file-local instances of
  the same function. Reject omission even with matching shortened list and
  counts, null index or exit, duplicate, reorder, wrong path, wrong target,
  pass with error, pass with nonzero exit, and stale name after source rename.
  A complete failed suite returns 1, never approval.
- `TestSourceSelectionOriginalOrdinals` → `source_controls`, `mirror_controls`.
  Require indices 2 and 3 after a filtered test and benchmark. Reject the
  same sparse report in unbound and full mode. Reject unsupported, malformed,
  benchmark-only and unmatched filters. The checkout comparison also requires
  noncontiguous indices 2 and 4 in both formats. The legacy synthetic fixture
  uses renumbered symbol suffixes, which are not valid native entry points.
- `TestSourceRunRejectsDriftAndStaleOutput` → [gate_checks][gate]. Match the
  successful raw report and its receipt, preserve a later real failure and
  withhold output on a stale pass paired with exit 1. Detect addition, content
  edit and removal from the live source set during sealed execution. Verify
  that an unregistered declaration prevents a new result. The native command
  uses its own fixed profile rather than the Go wrapper's six arguments.

## Verify Native

Legacy package: [tools/internal/verify/native][native]. The four parent
tests have Tetra controls. Their differences still require independent review.

- `TestAffectedFiles`: [affected controls][selection] exercise the offline
  reader with valid, empty, duplicate and reversed lists and an empty hash.
  A live edit selects only the second file and retains its ordinal after a
  benchmark. Removing its declaration forces a full run. The
  [Tetra lineage probe][lineage] also covers the [Node reference][affected]:
  changes to shared fragments through two import paths, two generations of
  partial results, two replays, tampering with a rehashed decision, lost
  parent evidence and full fallbacks. It compares every skipped or partial
  selection to a full run in a separate store. Neither the selected keys
  nor the expected exit codes come from the candidate.
- `TestNativeClassification`: [mixed trials and bisection][history] refuse
  inconsistent boundaries. [Instability controls][instability] check both
  pass/fail orders, a partial observation, profile changes, a changed module
  and corrupt lineage. Compare the Go `flaky:` lines to native history rows,
  not to a native run receipt. Native runs do not scan older runs to display
  warnings. The native signature also binds the registry key and includes
  the whole image for opaque tests.
- `TestNativeExperiments`: [experiment controls][experiments] preserve the
  legacy unchecked print fixture as a missing-effect diagnostic. A pure
  string binding in its place keeps the decoy tokens and the line 4 mutation.
  Check comparison offset 36 on line 2, repeat seed 5 with 20 draws and bound
  60, then shrink −80 and 80 to −7 and 7. Generator streams differ after
  the common boundary inputs. See also [mutation][mutate] and
  [properties][property] for invalid and unstable outcomes.
- `TestNativeEndToEnd`: [workflow][workflow] runs all six actions in one
  private store. It checks a repeated baseline, unchanged selection, one
  killed mutant, dependent-only selection, failure, passing and failing
  replays, interval probes, history, shrinking from 99 to 7 and refusal of
  a changed retained image. Tetra retains skips and replays separately.
  The Go side lists only original executions. Match attempts by role and
  compare ordered test identities, statuses and verdicts after that mapping.
  See [local comparisons](native_progress.md#w01-history-and-six-actions-on-linux-x64).

## Reproduction

Build the coordinator and a bundled compiler as in [the runner guide][guide].
Build `testdata/selfhost/native_history.t4` with the same include paths. For each
scenario create a new private empty working directory and place the coordinator
there as `./verify`. Use absolute paths to the harness and compiler.

```sh
env -C "$fixture" PATH='' "$work/native-history" "$work/tetra" reports
env -C "$other" PATH='' "$work/native-history" "$work/tetra" gate
env -C "$timed" PATH='' "$work/native-history" "$work/tetra" timed-gate
env -C "$third" PATH='' "$work/native-history" "$work/tetra" instability
env -C "$fourth" PATH='' "$work/native-history" "$work/tetra" workflow
env -C "$fifth" PATH='' "$work/native-history" "$work/tetra" affected
env -C "$sixth" PATH='' "$work/native-history" "$work/tetra" experiments
env -C "$seventh" PATH='' "$work/native-history" "$work/tetra" lineage
```

The eight normal scenarios need no reference binary. The timed gate checks
that the receipt binds the compiler diagnostics, including on a failing test.
It also checks replay, history, invalid measurements and the boundary between
timed runs and affected selection. For differential report testing
only, place the matching Go `tools/cmd/repo` executable as `./reference` in another
fresh directory containing `./verify`. Run `compare-reports` there instead of
`reports`. Capture both streams. The log identifies both exit codes and raw
diagnostics for each row. The last source controls deliberately change the fixture
and leave a symlink. Recreate it for another run.

### Installed launcher comparison

The [Linux trial](../../tools/native_launch/README.md) drives all six actions through a
direct coordinator, two compiler names and a compatibility executable. It adds a
direct rollback and an independent report check to the workflow below. It does
not switch the checkout script or change the required CI plan.

### Compare six actions and return to the previous coordinator

For these two optional scenarios only, put the matching Go **Verify** command
from `tools/cmd/verify` at `./reference`, not the report validator. Each
directory must be new, private (0700), and contain only that executable and
`./verify`. The ordinary `workflow` scenario does not use the reference.

```sh
env -C "$pair" PATH='' "$work/native-history" "$work/tetra" compare-workflow
env -C "$cached" PATH='' "$work/native-history" "$work/tetra" compare-cached
```

The [comparison driver](../../testdata/selfhost/native_history.parts/comparison.t4)
uses two jobs without cache or four with cache for the source runs. Other
actions retain their own defaults. The reference runs under `prior/`.
Both working directories receive read-only copies. The driver checks their
hashes before and after every action. It also checks the three input files
in both retained images against the live copies,
the compiler digest, ordered inventories, every selected trial and each outcome.
It checks the mutation site, saved counterexample, replay and boundary identities
and each store's own history. It then runs the prior coordinator on the failing
input again and checks that native history is unchanged.

Retain stdout and stderr, `commands/` and both private stores. Command numbers
in stderr identify raw streams and give capture status, signal and exit code.
The last two controls deliberately damage the first good image in each store.
Both replays must refuse it. Do not use these tests in a real history store.
These scenarios compare implementations; they cannot serve as Go-free gates.

[main]: ../../tools/internal/repocmd/validate-test-report/main_test.go
[source]: ../../tools/internal/repocmd/validate-test-report/source_test.go
[native]: ../../tools/internal/verify/native/native_test.go
[reports]: ../../testdata/selfhost/native_history.parts/reports.t4
[gate]: ../../testdata/selfhost/native_history.parts/gate.t4
[history]: ../../testdata/selfhost/native_history.t4
[instability]: ../../testdata/selfhost/native_history.parts/instability.t4
[workflow]: ../../testdata/selfhost/native_history.parts/workflow.t4
[selection]: ../../testdata/selfhost/native_history.parts/affected.t4
[lineage]: ../../testdata/selfhost/native_history.parts/lineage.t4
[experiments]: ../../testdata/selfhost/native_history.parts/experiments.t4
[affected]: ../../testdata/selfhost/native_affected.mjs
[mutate]: ../../testdata/selfhost/native_history.parts/mutate.t4
[property]: ../../testdata/selfhost/native_history.parts/property.t4
[guide]: ../../tools/native_verify/README.md#compare-the-source-stage
