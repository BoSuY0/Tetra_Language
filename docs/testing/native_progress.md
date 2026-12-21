# Native migration evidence

This log tracks local observations against [acceptance](native_acceptance.md).
It does not authorize a switch. Keep the Go gates and the existing launchers.
The 48 source declarations are separate from the 15,458 named Go obligations in
[the casebook](native_casebook.md). Neither count measures completed ports.

## Linux x64 source coordinator, 2026-12-17

Working tree based on `defabda23b75943a89a85af4371a814c615621ba` with local changes.
No independent reviewer or retirement decision. Local evidence is not a portable baseline.

| Input | SHA-256 |
| --- | --- |
| Compiler | `2facaf65622d073acf5af4c8bac19f290ba0a5de40804659d1b5df384d1977d6` |
| Coordinator | `17de3e74a85ac83fb2ae78bef8165ff51618aaa86aae06bfb7a9d921e794fd94` |
| Registry | `c8b6cc5ebc7b27d31fbe464c88b4b391efe905448b625116d812fb218fcd6f87` |
| Sources | `afc342226f0dd7947a2dbe9a6c11521c5a6b94cbd470744e633822e7d940dcbd` |

Local logs: `.cache/native-history-rpwZ2i4K/`. Attempts below are under
`.cache/native-verify/`. See [runner usage](../../tools/native_verify/README.md).

- STATE-01: `real5-0.log` read five verified and two view-only attempts. `real5-1.log`
  read Go record `20261216T130945.517530776Z` with matching image as view-only.
  The reader does not grant a verdict to records that lack a checked execution plan.
- STATE-02/03/10: `run --compiler PATH --jobs 4 --repeat 20 --cache` with empty PATH
  produced attempt `1797459521193874673-339309`. Replaying it with the same compiler
  produced `1797459558397897287-341295`. Each of the 40 reports matched all 48 ordered
  identities and the recorded report hash. No failures or changed outcomes.
  See `twenty.log`, `repro20.log` and `check20.log`. This is one input, not 40 cold runs.
- STATE-01/02/03/10/11 controls: [isolated fixtures](../../testdata/selfhost/native_verify.mjs)
  passed (`selftest3.log`, exit 0). These exercise invalid counts, incomplete attempts,
  stable failures, mixed trials, matching failure replay, changed input bytes, bad plans,
  inconsistent outcomes, unknown schemas, altered reports and broken replay comparisons.
  A mixed sequence reproduced exactly still returned 1.
- RUN-10: [isolated bootstrap](../../scripts/tests/selfhost_clean.py) passed 70 invocations
  without Go, including coordinator build, run, replay and history (`clean.log`).
  The host still uses Python to arrange this test. Fast preflight passed (`preflight.log`).

Earlier local evidence under `.cache/native-implementation-AQ8ZMmNi/`: `go-final.log`
contains 24 passing W01 reference tests, including the end-to-end test. `frozen-full.log`
records check and build on 6,135 frozen cases per mode with 730 reviewed differences
across both modes. This does not establish equivalence of the two report readers or
replace compiler obligations.

## Linux x64 dependency capture, 2026-12-17

Local logs: `.cache/native-deps-SsIYfXmt/`. Same working tree base, new compiler and
coordinator. See [graph capture and replay](../../tools/native_verify/README.md).

| Input | SHA-256 |
| --- | --- |
| Compiler | `a350c87bc2dce187f28e899e44ddd8453a6c16524e27cd79422b2881f5531866` |
| Coordinator | `3a312c3bf1e8a6c70ce380890775ce0bd3964dccfc8f9bf9ae9e52b929ac5de1` |
| Sources | `a56d47b43d2b39ebb4dc184bcd8083a92852f6af65778de709977cd88d1904ef` |
| Graph | `c85c060a3bc033d81839ed8c1e2ec5af70cac8b1b2a650f9eadc75de42d84148` |
| Reverse index | `9896712659fb4bfc53a1583943291289954dafdba89af3b0bd07b40e6b59cb87` |

- RUN-11: attempt `1797460718433312696-380039` and replay `1797460739737407762-380581`
  used the same registry as above, four workers, two trials, cache enabled and an empty PATH.
  All 48 cases passed in each trial. Both graphs and indexes matched. An independent read
  recomputed all 24 unit fingerprints, file hashes and reverse edges for 44 source paths.
  The index also lists 31 shared inputs and 22 cases that must not be excluded. See
  `run2.log`, `replay2.log` and `history2.log`.
- RUN-11/12 controls: `selftest4.log` (exit 0) covers direct and indirect imports of a
  shared fragment, an unrelated test, an unused file, a JSON fixture, lock and workspace.
  Editing the fragment caused exactly the two dependent cases to fail. A removed edge
  with a recomputed graph hash failed verification. Missing modules and a circular import
  retained their diagnostics. These are full runs, not evidence of subset execution.
- RUN-10: `clean5.log` records 70 Go-free invocations, matching second and third stages,
  and a complete graph verified after replay. The ordinary source test fixtures
  (`tests5.log`) and preflight passed. `legacy-native.log` verified the earlier 20-trial
  replay, without assigning it graph evidence. `go-history.log` read the old Go store.
- Frozen reference: `parity5.log` repeats check and build on 6,135 cases per mode
  against `reports/outputs/native-reference-z_6gf9gf`. All 730 differences matched
  reviewed entries; none were stale or unresolved.

## Linux x64 affected runs, 2026-12-17

Local logs: `.cache/native-affected-UKylGhD9/`. This batch adds
[`run --affected`](../../tools/native_verify/README.md#affected-runs) to the coordinator.
The standard library now accepts a runtime file path as a single process argument.
The standard library and toolchain indexes include the updated source digest.

| Input | SHA-256 |
| --- | --- |
| Compiler | `526fa6e0b2b23c02f9f7b6648510fa56bad761e2a713581db6060b19f3c87e39` |
| Coordinator | `3bb329abf01c76ccd56861325e7de712f04e9fb71c2d2cfe906f7be4161150b6` |
| Sources | `2a133c94e74f8b1cc271024beaeda53522a9e177062282fb24fef179334ba367` |
| Selection | `f9c0613cb87ca579e9b4e169c7a1208e167e7966bd044745580b3d6c56407c5a` |

- STATE-02/05–09: [selection fixtures](../../testdata/selfhost/native_affected.mjs)
  passed (`affected3.log`). Every sampled subset was compared to a fresh full execution
  in a different store. A changed fragment selected the direct and transitive files,
  retaining ordinals 0 and 2. An unrelated source edit produced no test receipt and
  status 1. Registry, path set, lock, JSON, jobs and cache changes forced full runs.
- STATE-09/10: two successive subsets retained a chain to the full run. A changed
  decision with a new checksum, corrupt report and missing parent input each invalidated
  a derived result. A reproduced failing subset kept status 1. A failed latest run or
  unavailable proof forced a full run.
- Repository checks: `1797462132858386925-452136` ran 48 cases with four jobs and no cache.
  `1797462140856021631-452791` ran 22 cases with opaque inputs and reused evidence for
  26 unchanged cases. Replay `1797462157280325215-454743` remained partial. Both subsets
  matched the full run by path, original ordinal, label and exit code (`compare.log`).
  See `full.log`, `subset.log`, `recheck.log` and `replay-history.log`.
- RUN-10: `clean.log` records 72 Go-free invocations including affected execution and
  parent verification. Preflight passed. No caller switched or full-run gate relaxed.
- The existing coordinator fixtures passed on rerun (`selftest2.log`, exit 0) after the
  first invocation ended with status 143 and no diagnostic. The frozen comparison
  (`parity.log`) checked 6,135 cases in each mode. All 730 differences matched the
  reviewed entries. None were stale or unresolved.

## Linux x64 regression search and retention, 2026-12-17

Local logs: `.cache/native-interval-lTvelra1/`. Same compiler as the affected-run batch.
The [Tetra controls](../../testdata/selfhost/native_history.t4) create private stores.
No user history was moved. See [usage](../../tools/native_verify/README.md).

| Input | SHA-256 |
| --- | --- |
| Coordinator | `34ec6015dc29899f314030ddb55a4aa9e28c243e0a779b5e35517f777ea39861` |
| Control program | `45c6a1336e9b3384335788bec3e4cd508bec0a6a88d0957445f8ea00c91f1f1f` |

- STATE-04/12: four observations located the transition from a full pass to a failing
  delta. All four replay receipts were present. The case retained its original ordinal
  of 2 after a benchmark. Reversed endpoints, two passes, a pass after failure, different
  jobs or cache settings, a missing receipt and mixed trials were refused. See
  `testhistory7.log` (exit 0 after an earlier interruption with status 143).
  Unlike the Go search, the coordinator refuses an intervening execution that lacks the
  selected case. Neither a replay nor an inferred result supplies a new observation.
- STATE-04/10/12: changing only an external marker caused a pass then failure with equal
  source, inventory and graph digests (`external1.log`, `external2.log`). Search refused
  attribution with status 2 (`external-bisect.log`). Replay of the pass returned 1 and
  reported changed outcomes (`external-replay.log`). A graph does not seal external state.
- STATE-13: `testhistory6.log` covers pins, an infeasible budget, stale approval, two
  recoverable moves and restoration. Even after archiving a delta, a new plan protected
  its parent. A search across the archived interval stopped. Restored records, a pinned
  pass and a failure were checked through history. `lock-controls.log` records conflicts
  with held locks and six invalid budgets.
- STATE-13 recovery: simulated an interruption by moving just the first of two candidates
  in a fixture. The stale token was refused, a fresh preview selected only the second,
  and restoring the first reproduced the entire original plan (`interrupted.log`).
- Read-only preview: `live-preview.log` listed 15 active records. An independent reader
  reproduced the plan digest and total of 276,261,501 bytes (`live-check.log`). The budget
  applies only to logical file bytes in the active store. Archiving does not reclaim disk.
- STATE-05/07: `testhistory8.log` and `limits-check.log` independently isolate the two
  argument limits. The changed paths numbered 113 at 14,905 bytes and 112 at 15,077 bytes.
  Both ran all 116 fixture cases. The longer selection found the intentional failure.
- Existing coordinator and affected-selection controls passed (`selftest1.log`,
  `affected1.log`). Fast preflight passed (`preflight2.log`).
- RUN-10: the isolated bootstrap passed 76 Go-free invocations (`clean2.log`), including
  all three scenarios with empty PATH. Python still arranges the outer sandbox.

## Linux x64 integer properties and mutation, 2026-12-17

Local logs: `.cache/native-property-iqGIPoOz/`. Same compiler as the affected-run batch.
Native controls include [properties](../../testdata/selfhost/native_history.parts/property.t4)
and [mutation](../../testdata/selfhost/native_history.parts/mutate.t4). Both use the
[standalone coordinator](../../tools/native_verify/README.md) with an empty PATH.

| Input | SHA-256 |
| --- | --- |
| Coordinator | `f6677b143bf28f45889a6eb4c59d20045f61ec25a58687d7771deeff6a2f787f` |
| Control program | `5fa805af193d2aef0b348f2793a7dfeb39cf9e8021d1cd45352f2946400c1730` |
| Go reference | `0d65a8eb5207eb8197d9d24c1b444ceca8479da1863b236613a1d489f74bc6db` |

- LAB-01–04: the mutation control preserved a failing baseline and graded no variants.
  With a passing baseline it checked exact byte edits, ordered operators, limits 1 and 100,
  rejection of 0 and 101, and exclusion of strings, comments, tests and benchmarks.
  Two expression changes were killed. Separate fixtures produced a survivor, a constant
  overflow, a per-case timeout, exit 23 and a nonrepeating failure. A changed baseline
  report prevented publication even after two apparent kills. See `testhistory14.log`.
- LAB-05–07/14/16, integer inputs: `testhistory15.log` includes independent fixed vectors,
  jobs 1 and 4, both signed seed limits, one indexed sample, 256 inputs and a bound of
  one billion. The runner confirmed 99 → 7 and −1,000,000,000 → −7. It retained zero
  without extra reduction probes. A nonmonotonic fixture stopped after three probes.
  An unstable predicate, bad signature, unrelated test, changed plan and edited reduced
  source were refused. Replay still found 7 after the live predicate was replaced.
- `tetra.int.sha256.v1` shares the first five boundaries with Go, not the random stream.
  Trial results are not interchangeable for later samples. The mutation operator version
  uses tokens inside production declarations. This is not typed expression mutation.
- W01 exploratory comparison: four focused Go tests ran, including the compiler-dependent
  end-to-end test (`reference-tests.log`). The first comparison found a real difference:
  after a repeated full pass, Tetra reran unchanged cases and returned 0; Go skipped with
  status 1. Tetra now accepts this parent only after checking every trial. Changing the
  second report invalidated a dependent delta (`testhistory16.log`). An affected request
  still cannot itself repeat more than once.
- `paired2.log` and `paired-03c0n0x3/` retain separate outputs for ten paired calls covering
  run, history, repro, bisect, mutate and property. All exit classes agreed. The three
  recorded source revisions had identical source bytes and inventory fingerprints across
  both runners (`paired-digests.log`). Both selected only the dependent case after a
  library edit, reproduced the failure, located the same transition, killed one boolean
  mutation and saved byte-identical tests for 7. These are two-case fixture observations,
  not the required comparison window or proof of source-gate equivalence.
- RUN-10: the isolated bootstrap passed 78 Go-free invocations including all five native
  scenarios with no shell, Node or Go in the execution environment (`clean2.log`).
  Python and shell still arrange the outer workflow. Fast preflight passed (`preflight2.log`).
- The existing coordinator and affected-selection controls passed with the updated
  baseline rule (`selftest1.log` and `affected1.log`, both exit 0).

## Linux x64 typed properties, 2026-12-17

Local logs: `.cache/native-typed-TcIiLwpZ/`. The compiler is unchanged. The
[typed controls](../../testdata/selfhost/native_history.parts/typed.t4) use the
[native property runner](../../tools/native_verify/README.md#check-typed-properties).

| Input | SHA-256 |
| --- | --- |
| Coordinator | `2dc4909095fe93eb8c7f264d5c2a14ac9679165c40c6911d8d91990ddb77731f` |
| Control program | `93584959581843f2cfb628a9a9b3e3f3c1d2120407ac26155e86a4ccfb9eb01f` |

- LAB-13: `testhistory21.log` covers signed 32-bit boundaries, Unicode strings,
  booleans, integer slices and nested local records. Constraints rejected two draws
  before the runner accepted four samples. Two separate exhausted runs logged six
  constraint rejections and eight size rejections, respectively. Neither published a
  receipt. Excess depth, an invalid failure code and a missing return marker were refused.
- LAB-14: jobs 1 and 4 agreed on the same inputs. Selecting index 8 alone reproduced
  `[25,76,52]`. An independent calculation of 256 Unicode samples at the minimum signed
  64-bit seed agreed with both runs (`independent.log`, `text1job.out`, `text4jobs.out`).
- LAB-15: the reducer retained one 🧪 scalar, reduced the minimum signed integer to −8
  and reduced four 17s to one 7. An empty slice failed with a different class and did
  not replace the original failure. A nested record kept its required nonempty slice
  and boolean field while reducing its count to 7, string to empty and slice to `[0]`.
- LAB-16: replay reproduced the nested failure after the live predicate changed.
  Damaged input evidence prevented replay. The standalone reduced test failed once
  with exit 34 (class 2, `standalone.json`). The new runner also replayed the previous
  coordinator's integer receipt from −99 to −8 (`old.out`, `old-replay.out`).
- RUN-10: the isolated workflow passed 79 Go-free invocations, including the new
  typed controls (`clean.log`). Python and shell still arrange the outer workflow.
  Fast preflight passed (`preflight.log`). These checks do not establish W01 parity.

## Linux x64 typed mutation, 2026-12-17

Local logs: `.cache/native-mutators-KSnTPBED/`. The
[expression collector](../../tetra-compiler/frontend/mutations.t4) and the
[mutation coordinator](../../tools/native_verify/README.md#check-test-sensitivity-to-source-changes)
supersede the declaration-token operator version in the earlier experiment.

| Input | SHA-256 |
| --- | --- |
| Compiler | `738bb86572684686e7e7df3ce05260b7bdc2ec4fec8086c9d3d9a66fdc557789` |
| Coordinator | `2411038d9727eac3244f76cd6349a2cae12e0e479915ca013aebd461ca487938` |
| Control program | `6c1b0ee7885bf20372c4ad9454cff30c0719d7bb1e0e94602f893f339e3755d7` |

- LAB-01–04/11: [native controls](../../testdata/selfhost/native_history.parts/mutate.t4)
  passed (`testhistory5.log`). Two production expressions yielded exactly two variants.
  A typed string equality was eligible, but concatenation, an adjacent unary minus in
  multiplication, a generated source, tests and benchmarks were not. A single boolean
  site in a shared fragment failed both dependent cases twice at jobs 4. Six incompatible,
  duplicate or empty flag combinations returned 2 (`flags0.log` through `flags5.log`).
- LAB-12: changing a constant array size to zero produced a type error and no execution
  report. Two different zero-operand edits produced the same runners. The first was a
  survivor, the second a duplicate. A fixture review of the identity 1 + 0 = 1 − 0
  classified only the first as reviewed equivalent. Both experiments returned 1.
  Changing the source invalidated that review. This is a control, not a real waiver.
- W01: `real1.log` records attempt `.cache/native-mutation/1797468040375046309-743134`.
  The two baseline trials passed all 48 registered tests. Changing −42 to 0 + 42
  failed only S002 in both variant runs. Independent checks of the source edit, ordered
  results, report hashes and product hashes found exactly one changed runner among 24
  (`verify-products.py`, `independent.log`). The pinned Go reference used the same
  compiler and 1,057 identical Tetra files. It selected the same edit and recorded one
  kill (`reference-real.log`). Go selects dependent tests; Tetra reruns the full suite.
  Their configuration capture and environment policies still differ.
- The earlier two-case comparison passed for all six actions on the new compiler and
  coordinator (`paired.log`; raw files in `.cache/native-property-iqGIPoOz/paired-tt3t667w/`).
  These samples do not establish the required comparison window.
- Frozen comparison: 6,135 cases per mode against `reports/outputs/native-reference-z_6gf9gf`.
  All 730 reviewed differences matched. None were stale or unresolved (`parity.log`).
  The isolated workflow rebuilt byte-identical stages and passed 79 Go-free invocations
  (`clean.log`). Shell and Python still arrange the workflow. Fast preflight passed.
  The coordinator regression suite also exited 0 (`graph-regression.log`), including
  ordinary graph, inventory, report, history and affected-selection controls.

## Linux x64 paired measurements, 2026-12-17

Local logs: `.cache/native-perf-bvUFMvJB/`. The [performance command][perf-command]
compares two compilers on one input image. Its local policy is diagnostic. This
batch compares the same compiler against itself except in the two deliberate controls.

[perf-command]: ../../tools/native_verify/README.md#measure-source-test-performance

| Input | SHA-256 |
| --- | --- |
| Compiler | `f0bd7540f02e0ef780b19e38fb23e348ded6fb27fa41ca04503fe97d1cab5296` |
| Coordinator | `a2a8dbed24d11fc8d6847cb5033aa340fe7f6a81305ea3c30442bb526a830e21` |
| Control program | `916f736d7dc807244c92b77492f42822b418ef6885301a6534f565b267cddc0f` |
| Delayed compiler | `5f60653e439a2371d7958791e3f7bcf7089ef02d4a5bdbde9ee6c796731cd1a2` |

- LAB-09: the unmodified private rebuild matched the compiler above. A second private
  build waited 150 ms before executing cases in each file worker. Three uncached
  pairs at jobs 2 selected two cases out of three. Median elapsed time rose from
  6.9 ms to 156.8 ms. The coordinator detected a slowdown and returned 1
  (`slowcheck.out`). With the previous batch's compiler as reference, cache eligibility
  was absent. The coordinator returned 2, retained `incomplete.json`, reported unknown
  trends and did not issue a receipt (`missing.out`).
- LAB-10: the delayed workers accumulated more than 300 ms of execution in under
  157 ms elapsed. The parent waited over 140 ms. These counters overlap. An independent
  check of the registry, raw reports, stderr counters, hashes, process records, sample
  counts and elapsed-time percentiles covered 80 timed executions across seven profiles
  (`check_samples.py`, `independent.log`).
- The [failure control](../../testdata/selfhost/native_history.parts/performance.t4)
  preserved a first failure and two later successes, with a gap in the original file
  indices. It measured the first failure diagnostic for all 12 samples. No speed claim
  was made. Invalid pair counts, patterns and empty selections left no attempt.
  See `testhistory1.log` and `history-test-HgjwOS47/`.

### M07.1 and SPEED-11 baseline

The [calendar fixture](../../testdata/selfhost/performance) has five test files,
two packages, a shared library fragment and an 80 ms delay in the first file.
All 55 unfiltered cases passed (`fixture3.log`). The prefix `calendar` selected exactly
50 registered cases. The separate checkout suite selected all 48 cases. Host:
Intel Core i9-14900HX, CPUs 0–31, 40,756,432 KiB RAM, Linux 7.3.0-4-cachyos, default
optimization. Times below are candidate-only observer elapsed milliseconds (p50 / p95).

| Workload | Jobs | Pairs | Cold | Warm | Sample log |
| --- | ---: | ---: | ---: | ---: | --- |
| Filtered 50 | 1 | 4 | 553 / 601 | 542 / 623 | `bench1.out` |
| Filtered 50 | 4 | 4 | 533 / 541 | 537 / 552 | `bench4.out` |
| Checkout 48 | 1 | 3 | 800 / 809 | 756 / 759 | `suite1.out` |
| Checkout 48 | 4 | 3 | 617 / 624 | 592 / 594 | `suite4.out` |

The S7.3 two-second target held for every filtered execution, cold and warm. These
small samples do not prove a speedup or a general host threshold. Cold refers only to
the runner cache. Warm runs hit all five or all 24 runners. Attempt paths are relative
to the private `fixture/` copy for the benchmark and the checkout for the source suite.
Fast preflight passed. The isolated workflow rebuilt identical stages and passed 80
Go-free invocations, including the failure control (`clean.log`).
The frozen comparison ran 6,135 cases per mode against
`reports/outputs/native-reference-z_6gf9gf`. All 730 reviewed differences matched.
None were stale or unresolved (`parity.log`).

### M07.2 and M07.6–8: worker refill and Linux runner identity

Local evidence: `.cache/native-scheduler-wdBjWHrj/`. Both native builds reproduced
their own bytes on a second build with an empty PATH. SHA-256:

| Compiler | Digest |
| --- | --- |
| Prior | `f0bd7540f02e0ef780b19e38fb23e348ded6fb27fa41ca04503fe97d1cab5296` |
| Scheduler | `02e83606aa7db61c190e5e889f1209965b0dca4309248b3c0ccd46f81e6522f1` |
| Scheduler and cache | `5d1ee836529e9aa939feeec6d33aea23eec3aa994faa073d9671f3d048ab6911` |

- SPEED-01/02: the [event control](../../testdata/selfhost/native_history.parts/scheduling.t4)
  ran seven cases as seven files, then as one file. The fifth job wrote B between
  the first job's A and C with four workers. Serial execution produced ACB.
  Both layouts kept the failure in position six, emitted the last case and preserved
  the ordered names, indices, statuses and diagnostics. The prior compiler failed
  the file control (`scheduleold.log`); the combined build passed (`schedule4.log`).
- Output pressure: `pressure.py` ran 18 cases with a delayed first job, 15 writers
  above the per-stream limit, a signal and a final success. Both timeout settings
  gave byte-identical stderr at jobs 1 and 4, over 30 MiB each with 30 truncation
  markers. The short deadline produced status 124 only for the first job.
  See `pressure4.log` and `pressure4/`. The existing self-host test driver also
  passed, including its descendant, output, selection and capacity checks (`tests4.log`).
- Calendar inventory, graph, captured text, filtered JSON with executable hashes,
  TOON and a filter with index gaps matched between jobs 1 and 4, excluding only
  duration fields (`orders.py`, `orders4b.log`).
- SPEED-06–08: before changing keys, seven fresh compilations with different
  execution and reporting options produced seven keys and one 904-byte image
  (`products1.log`). The new key produced one key and the same bytes (`products4.log`).
  Changed selection, optimization and working directory missed. The
  [native control](../../testdata/selfhost/native_history.parts/runners.t4)
  compared independent cold products, checked a warm hit and changed a runtime
  input from pass to fail and back without recompiling. The scheduler-only build
  missed the expected reuse (`runnersold.log`); the combined build passed (`runners4.log`).
- SPEED-09: two concurrent clients returned identical products. A partial image
  and a one-byte entry produced distinct reasons and valid replacements. A
  nonprivate entry was bypassed without changing its mode. A simulated leftover
  temporary file was untouched (`race4.log`, `race4/`). A separate file-size limit
  interrupted publication after 910 of 968 bytes. The failed run had no report.
  The next invocation rebuilt the expected runner and the third reused it. The
  partial file stayed unchanged (`interrupt.py`, `interrupt4b.log`).

The scheduling comparison used the prior compiler as reference and the scheduler-only
build as candidate. Four jobs, same filtered 50-case calendar fixture, same host as
above. Observer elapsed time in milliseconds, p50 / p95. Raw attempts are under
`fixture/` at the relative paths recorded in each log.

| Runner cache | Pairs | Reference | Candidate | Log |
| --- | ---: | ---: | ---: | --- |
| Disabled | 5 | 103 / 113 | 98 / 112 | `direct4.out` |
| Cold | 4 | 537 / 563 | 524 / 533 | `bench4.out` |
| Warm | 4 | 536 / 548 | 520 / 673 | `bench4.out` |

All 26 samples passed. Warm executions hit all five runners. The two-second target
held cold and warm. Elapsed trends were inconclusive, and the warm p95 rose.
These observations do not establish a speedup or a memory limit.

In a separate comparison (`cache4.out`), the scheduler-only build was the reference
and the combined build was the candidate. Four pairs per phase, same host and selection:

| Runner cache | Reference p50 / p95 (ms) | Candidate p50 / p95 (ms) |
| --- | ---: | ---: |
| Cold | 521 / 527 | 529 / 540 |
| Warm | 518 / 530 | 523 / 535 |

All 16 executions passed. Neither elapsed trend was conclusive. The candidate's
warm peak RSS median increased from 18,792 to 18,812 KiB. No regression waiver.

Fast preflight passed. The combined compiler passed 82 isolated Go-free invocations,
including 26 without a source checkout (`clean.log`). Frozen check and build each ran
6,135 cases. All 730 differences matched the review set, with no stale or unresolved
entries (`parity.log`, same reference directory as M07.1).

### M07.3: compiler admission in Linux x64 source tests

Local logs: `.cache/native-budget-QBXAlb9c/`. Native compiler SHA-256:
`ad43e4dacb6d35bb230a7d5c5bb0c8562c504eb88df04b62709d4549ed10f2ed`.
The source test driver reserves one supervisor, at most two simultaneous file workers
and a shared nested compiler allocation. A single file compiles in the CLI process.
The [admission code](../../lib/core/process/admission.tetra) uses a sealed descriptor
and a process lock. The launch path matches the compiler's device and inode, including
through a symlink. The compiler checks again before dispatch. The lock survives exec
but not a fork. Killing the holder frees the allocation.

- SPEED-03: [the native fixture](../../testdata/selfhost/native_history.parts/budget.t4)
  launches two competing files and a survivor, an over-budget request, a permitted
  serial multi-file request, and four simultaneous cases that build and execute four
  distinct products. The [probe](../../testdata/selfhost/compiler_budget.t4src)
  checks immediate contention, a 40 ms capture deadline, SIGKILL, orphan reaping,
  reuse and exact child output. All ten outer cases passed.
- A first process-tree sample saw five compiler images during a nested run
  (`observe7.log`). Removing the redundant single-file supervisor fork reduced
  the observed peak to four. The final observer sampled the tree from procfs at
  1 ms intervals and compared executable identities. Three occupied candidate
  descriptors still allowed a run. Four occupied descriptors caused an explicit
  refusal with no report (`observe9.log`, `observed-prn8t0b5/`).
- The Web test server and browser are runtime helpers, not compiler workers.
  The original host regression was reproduced in `tests8.log` and the same driver
  passed after separating these roles (`tests9.log`). The scheduling and runner
  controls passed again (`schedule9.log`, `runners9.log`).
- Fast preflight and catalog checks passed. The frozen comparison ran 6,135 checks
  and 6,135 builds. All 730 differences matched the prior review, with no stale
  or unresolved entries (`parity9.log`). This build passed the 83-invocation
  isolated workflow (`clean9.log`).

This is a cooperative budget. Sampling cannot exclude a short fork-to-exec window.
Raw exec of a different compiler image cannot be gated by inode before launch.
An unrelated binary, a closed ticket or a launcher that discards inherited descriptors
is outside this proof. Do not infer a machine-wide cap, an RSS bound or complete
coverage of every CLI command from these controls.

### M04 and M07: retained Capsule inputs and timing comparison

Same local evidence directory. Final compiler SHA-256 for this comparison:
`107baacd7975e3235dbb4371aae79715cbf31499c895fc997be2b4211aab59c0`.

The attempted comparison with the prior scheduler exposed a source isolation bug.
The old reference failed with `unexpected compiler asset digest` when run below
the current checkout (`paired2.err`). The retained baseline alone failed on the
packages, passed on examples and passed unchanged inside an isolated filesystem
(`inv1.log` through `inv3.log`, `isolatedold.log`). The failed comparison has no
valid performance result.

Capsule resolution had made the member path absolute. The automatic provider search
could then ascend beyond the image into the checkout. The
[native control](../../testdata/selfhost/native_history.parts/image.t4) reproduced
this with foreign catalogs above a scratch project (`imageold.log`). The corrected
compiler accepts both the member and standalone source, ignores the foreign Capsule,
rejects a module that exists only outside the image and still rejects a bad local
catalog (`image11.log`). This limits implicit lookup, not explicit user paths.

The paired comparison ran in a separate mount namespace, exposing the two compilers,
the verifier, the fixture, procfs, devices and the Linux loader and libc. The reference
was the prior scheduler and cache build. Two jobs avoid overcommitting the older
supervisor. A separate four-job control used the new compiler on both sides. Each
run selected 50 calendar tests and used four pairs per phase. Logs and attempts:
`box2.out` and `new4.out`, under `fixture/` for the relative attempt paths.

| Comparison | Cold p50 / p95 (ms) | Warm p50 / p95 (ms) |
| --- | ---: | ---: |
| Prior, two jobs | 512 / 527 | 522 / 543 |
| New, two jobs | 529 / 541 | 523 / 530 |
| New, four-job control (candidate side) | 522 / 528 | 526 / 554 |

All 32 executions passed. No measured outcome changed. Warm samples hit all five
runners. The two-second target held in both phases. Neither paired elapsed trend
was conclusive. The four-job control used two file workers. The final process-tree
observation again peaked at four (`observe10.log`, `observed-q6vgx_tc/`).

Fast preflight passed. A clean bootstrap produced identical second and third stages
and passed 84 Go-free invocations, including 26 without the source checkout
(`clean10.log`). Both frozen modes processed 6,135 cases against
`reports/outputs/native-reference-z_6gf9gf`. All 730 differences matched the
reviewed set, none stale or unresolved (`parity10.log`).

### M07.4–5 and M07.8: opt-in compilation units on Linux x64

Private evidence: `.cache/native-units-fvCSjxMt/`. The compiler and its own
rebuild both have SHA-256
`4fa4a1aed6e07ae79601c3465f286b39e4066f917aa9adc27dd1ed81ad6f8243`.
The performance coordinator has SHA-256
`878f23865adee7edf95e8df10ee0c4597c59e5b762802390d6f9dc7a62a796a3`.
Removed two unused imports in the documentation driver to stay within the seed
compiler's import limit. The accepted file runner remains the default.

- SPEED-04/05: the [module](../../testdata/selfhost/native_history.parts/units.t4)
  and [Capsule](../../testdata/selfhost/native_history.parts/packages.t4) controls
  passed (`units9.log`). Two selected fragments and their primary shared one
  product. Two independent test modules shared one product in a Capsule. Another
  project with identical names stayed separate. Tests checked duplicate labels,
  private helpers, state reset, a benchmark gap, partial inputs, output order,
  deliberate runtime failure followed by success, cold and warm cache counts,
  duplicate rejection and a 4,097-declaration capacity split. Listing refuses
  the execution-only option.
- An initial negative control exposed different captured output before a compiler
  error (`units6.log`). The supervisor now retries a rejected group in file mode
  only before execution starts. The serial control preserved the earlier case's
  byte and the unknown-helper diagnostic. No runtime failure triggered a retry.
  The existing Node driver checks also passed (`tests8.log`).
- The v3 runner key binds the ordered source paths at selector boundaries and
  each original ordinal. Reports retain per-file products and identities. Only
  [the documented shapes](../../tetra-compiler/README.md) opt in. Discovery,
  mutation, history and required verification still use file mode.

SPEED-11: the same compiler ran on both sides of
[paired trials](../../tools/native_verify/README.md#measure-source-test-performance)
with `--prefix calendar --pairs 4 --cache --candidate-units 3`. Each trial
ran exactly 50 of 55 tests. Raw logs: `units1n3.out`, `units4n3.out` and their
`.err` files. Resolve the attempt paths under `fixture/`.

| Jobs | Runners | Cold p50 / p95 (ms) | Warm p50 / p95 (ms) |
| ---: | --- | ---: | ---: |
| 1 | Five files | 580 / 611 | 566 / 601 |
| 1 | Three units | 555 / 571 | 549 / 556 |
| 4 | Five files | 533 / 537 | 522 / 543 |
| 4 | Three units | 532 / 539 | 517 / 527 |

All 32 runs passed, with identical outcomes and all expected warm hits. Both
phases met two seconds. The elapsed trends were inconclusive. Grouped median
peak RSS rose 40–44 KiB. A deliberately incorrect four-unit expectation gave
exit 2 and incomplete evidence despite matching outcomes (`wrong.out`).
This does not justify a default change. General imports, larger projects,
memory pressure and cancellation still need independent comparisons.

Fast preflight passed. Both frozen modes processed 6,135 cases against
`reports/outputs/native-reference-z_6gf9gf`. All 730 differences matched the
reviewed set, none stale or unresolved (`parity8.log`).
Isolated bootstrap passed 85 Go-free invocations, including 26 without the
source checkout. The second and third stages matched the compiler hash above
(`clean8.log`). This is one host, not the M15 recovery matrix.

### M07.10: bounded private runner cache on Linux x64

Private evidence: `.cache/native-eviction-qeTEgGmh/`. The compiler and its direct
self-rebuild both have SHA-256
`0969d5980b4c951a6e85d8cc487e9dbb8573026ad4f4658bfcbc62e50465f2b3`.
The coordinator has SHA-256
`e683768da502e8dbb62190ff2ac19a0bc20f65426f1c53fc35e6b345b68f3c0d`.

- [Publication limits](../../tetra-compiler/README.md#runner-cache-limits)
  apply only to the private runner cache. A bounded directory lock covers reads
  and publication. An expired mutable image cannot be a hit. Cleanup orders
  entries by modification time and key, verifies the key-bound checksum and
  checks device, inode, times, size and mode again. Removal requires an exclusive
  file lease. On filesystems without leases, protected images may prevent new
  publications. Reclaimed bytes are logical lengths, not free disk blocks.
- SPEED-15: the [native control](../../testdata/selfhost/native_history.parts/eviction.t4)
  held an ordinary file open without a lock and pinned a second runner read-only.
  Only the expired third image was removed. A later size limit selected the oldest
  eligible image. Each removal reported 424 bytes. The copied image under a
  different key, unrelated temporary file, open reader, pin and protected attempt
  survived. A symlink prevented cleanup. Invalid and impossible limits and a
  held directory lock caused uncached execution (`eviction6.log`).
- SPEED-16: a child-only file size limit stopped publication after cleanup.
  The test case still passed and no partial runner was visible. Two clients then
  requested the missing key and the following invocation hit a complete runner.
  A reserve above available space prevented publication. These are real short
  writes and a reserve refusal, not a power-loss test or an exhausted filesystem.
  The pre-existing Node corruption and recovery checks passed (`tests6.log`).
- In `fixture/`, paired file-mode trials against the prior M07.4 compiler at four
  jobs ran 50 selected tests each (`cache6.out`, `cache6.err`). All 16 outcomes
  agreed. Cold candidate p50/p95: 522/536 ms. Warm: 515/555 ms with five hits.
  Elapsed trends were inconclusive. Warm median peak RSS increased by 148 KiB.

Fast preflight passed. Frozen check and build each covered 6,135 cases, with
730 reviewed differences across modes, none stale or unresolved (`parity6.log`).
Isolated bootstrap matched the compiler digest and passed 86 Go-free invocations,
including 26 without the source checkout (`clean6.log`). Other hosts, hard
cancellation during cleanup and large-cache pressure remain unproven.

### M07.9 and M07.8: measured scheduling on Linux x64

Private evidence: `.cache/native-cost-bhWKZn76/`. The compiler and its direct
self-rebuild both have SHA-256
`b2ef39f86ded6fb6d8cfb01a8433019851421a91b2ea2edb83c76de1e2e28101`.
The coordinator has SHA-256
`7217d7bbff76cc6393e6ec33ed489ffd072c877a439ba017d376a5be9f73944e`.

- SPEED-13: the [native control](../../testdata/selfhost/native_history.parts/costs.t4)
  exercised eight file units and eight cases within one file. Both started in source
  order without history and read measured history on repeat. Controlled predictions
  moved ID 7 first. Captures stayed in order, including failure C and all five later
  cases. A truncated profile with a valid checksum and a changed imported module
  each restored source order. Two timeouts returned case status 124 and published
  no predictions (`costs6.log`).
- SPEED-14: synthetic requests of 600000, 950000 and 250000 KiB exercised backfill,
  ties, reservation and aging. Each trace stayed within 1000000 KiB. A budget of
  500000 KiB refused the run with exit 2 before dispatch. This checks estimated
  reservations, not physical memory pressure or an OS limit.
- [Paired comparison](../../tools/native_verify/README.md#measure-source-test-performance):
  same binary on both sides, four pairs, `--prefix calendar --cache --candidate-schedule`.
  Raw trials are under each receipt's attempt path relative to `fixture/`. The verifier
  required source order with no cold estimates and matched each warm prediction to its
  own cold duration and peak. All 32 trials selected the same 50 tests, agreed on
  outcomes and had complete counters. Each cold run had zero hits and each warm run five.

The initial checkout comparison (`suite4.out`, compiler SHA-256
`a3ffe5badc8bb92ac6721c4db3d970932bf7a6b40c0ff68f725e193a6c528a91`)
failed the slowdown check. Median scheduled discovery took 241 ms. The revised
driver scans all files for declarations but hashes only the ordered units and
their dependencies. The same comparison now measures 63 ms for discovery.
The checkout run used three pairs, 48 selected tests and 24 warm hits per trial.
All 12 outcomes agreed. Attempt paths in `suite6.out` are relative to the checkout.

Observer elapsed milliseconds (p50 / p95), rounded:

| Jobs | Phase | Default | Scheduled | Receipt |
| ---: | --- | ---: | ---: | --- |
| 1 | Cold | 572 / 622 | 571 / 578 | `sched6j1.out` |
| 1 | Warm | 542 / 589 | 564 / 590 | `sched6j1.out` |
| 4 | Cold | 524 / 528 | 542 / 572 | `sched6j4.out` |
| 4 | Warm | 527 / 536 | 536 / 759 | `sched6j4.out` |
| 4 | Cold | 691 / 693 | 716 / 843 | `suite6.out` |
| 4 | Warm | 679 / 737 | 677 / 681 | `suite6.out` |

Every filtered candidate run met the two-second goal, cold and warm. The final
elapsed and peak RSS trends were inconclusive.
[Measured scheduling](../../tetra-compiler/README.md#measured-scheduling) stays opt-in.

Fast preflight and source driver controls passed (`preflight6.log`, `tests6.log`).
Frozen check and build each covered 6,135 cases against
`reports/outputs/native-reference-z_6gf9gf`. All 730 differences matched the
reviewed set, none stale or unresolved (`parity6.log`). The isolated bootstrap
matched the candidate digest and passed 87 Go-free invocations, including 26
without the source checkout (`clean6.log`). Python still arranges this check.

### W01 source stage and report readers on Linux x64

Local evidence: `.cache/native-reports-JCodOrbr/`. The
[obligation map](native_w01.md) covers the twenty report parents and identifies
remaining work for four Verify Native parents. These links have no independent
sign-off. The Go source stage is still required. No CI or launcher switch.

| Input | SHA-256 |
| --- | --- |
| Compiler | `b2ef39f86ded6fb6d8cfb01a8433019851421a91b2ea2edb83c76de1e2e28101` |
| Coordinator | `6a932151222ebd5acadce67360b765856e09c4d2bd10c5172d893a9b236b9c06` |
| Go reference | `95a6b88eeb88c76a044ecaf78adec1299995533585105427c3521767efc53469` |
| Native harness | `d0368115a2a23cf490a44b33d906e865359dbeff55f696cc3b26c661a3d37a10` |
| Registry | `c8b6cc5ebc7b27d31fbe464c88b4b391efe905448b625116d812fb218fcd6f87` |
| Source image | `9165ab48ab8798cf1d31a4613b3003406745dc79c889c9eedd8fc992ade1a3d0` |
| Changed image | `ad50868412f59de9bfc4a5611b219d7aa1c7818cb8275fdb75a6dfb51c025d2a` |

- SPEC-01–10, M04.7: `go8.log` records 24 named reference passes and zero
  skips, with `TETRA_NATIVE_TEST_COMPILER` set. The [Tetra fixture][w01-controls]
  exercised 60 paired reader calls (`pair9.err`, `pair-EmGLX7LZ/`). Both accepted
  11 inputs and rejected 45 invalid inputs. Both detected the complete source
  failure. The three remaining comparisons were deliberate disagreements. Go
  sees only the report, so it accepted a good report paired with an unknown list
  schema or a wrong list ordinal. It also accepted a stale symbol with the
  expected prefix. Tetra rejected all three. The independent declaration and
  symbol checks must survive any switch. The role of a malformed input is
  distinct from an observed failure even where Go returns 1 for both.
- The checkout exercise retained original indices 2 and 4 for S024 and S026.
  Both readers accepted the same filtered JSON and TOON bytes and the full
  48-case TOON suite (`listgaps8.*`, `rungaps8.*`, `listall8.toon`, `runall8.toon`).
- RUN, CI-05: [the source gate][w01-gate] reused full execution, required a
  complete graph and an independently re-read receipt, then emitted the report
  by digest. `gate9.err` records a real failure, a stale passing report with exit
  1, live file addition, edit and removal, and an unregistered test. Only the
  valid pass and valid failure emitted reports. The paired omission fixture
  removed key E from both list and run with corrected totals. Both readers
  refused the shortened report and the candidate named E.
- M08 comparison lane: `stage-sorted8.log` and `stage-sorted-verify8/` retain
  two independent clean starts at one job, a changed-input run and a four-job
  run. The local Python observer `stage-audit.py` copied 1,075 inputs and the
  same compiler into separate private trees. It recomputed the byte-sorted
  manifests, compared ordered IDs, functions, statuses and errors, and sent
  **each** raw report to both readers. The three unchanged runs passed 48/48
  on both sides. Changing only −42 to −41 in the CLI example failed only S002
  on both sides. All other tests still ran. Per-command `.meta` files contain
  argv, environment, times, binary hash, status and stream hashes. This is a
  component comparison, not three distinct recurring CI candidates.

Fast preflight, existing history and affected controls passed
(`preflight9.log`, `native_verify8.log`, `native_affected8.log`). The isolated
bootstrap matched the pinned compiler and passed 90 Go-free invocations. These
included the 48-case source gate, both Tetra scenarios, and 26 invocations
without the source checkout (`clean9.log`). Python still stages this check.
`identity9.log` records input, implementation, binary and evidence digests.

[w01-controls]: ../../testdata/selfhost/native_history.parts/reports.t4
[w01-gate]: ../../tools/native_verify/main.parts/source_gate.t4

### W01 history and six actions on Linux x64

Local evidence: `.cache/native-observations-uRagQZsx/`. See the
[four parent tests and their controls](native_w01.md#verify-native).
This is a component comparison. No launcher, CI stage or accepted route changed.

| Input | SHA-256 |
| --- | --- |
| Compiler | `b2ef39f86ded6fb6d8cfb01a8433019851421a91b2ea2edb83c76de1e2e28101` |
| Alternate compiler | `0969d5980b4c951a6e85d8cc487e9dbb8573026ad4f4658bfcbc62e50465f2b3` |
| Coordinator | `3287c72c2444798752ea49b19c08ef8610e977eab21c47aa939577052b5dca83` |
| Go Verify | `0d65a8eb5207eb8197d9d24c1b444ceca8479da1863b236613a1d489f74bc6db` |
| Tetra harness | `d4477626dd49b0b858a6b0703ea984a96ae68abc87e7fd35553bd62ddb5c4c99` |
| Paired logs manifest | `1871325aad1e666b2a7ab6a5b4ac1da2b692278d78ec3f5b75d0eb2fb7edc770` |
| Local identity log | `f9ff98dcd62aea61ef2a5407e8d747f2399a78113b4fa68fac2e5974f32800d5` |

- STATE-03/04: [history comparison][w01-instability] uses verified case observations,
  not inherited passes. `inst6.err` records both pass/fail orders with unchanged
  captured inputs and an external marker. A partial failure supplied the first
  failing witness. Neither jobs, cache policy nor changed module content crossed
  the signature boundary. Corrupting the second trial also invalidated its delta.
  Changing both plan and receipt to an unsupported target invalidated that attempt.
  History continued with status 2 and no false witnesses. A single-attempt query
  never credits another run. Replays are comparisons to their parents, not new samples.
- STATE-05/08/10/11/12: `aff7.err` records four inventory refusals and the
  registry-change fallback. `flow5.err` records the six actions in one private
  Tetra store, including separate skips, replays and interval probes. A change to
  the retained source prevented replay. `exp9.err` covers the unchecked legacy
  input, typed mutation positions, deterministic sampling and both shrink signs.
  These are focused probes. The common fixture setup was consolidated for harness 9.
- CI-01, M08.1: `compare.py` ran 18 command pairs in each of three fresh two-case
  fixtures. The runs used jobs 2 without cache (`paired3.log`, `paired-cx1__cp4/`),
  jobs 4 with cache (`paired4.log`, `paired-b6pwnrtx/`) and jobs 1 without cache
  (`paired5.log`, `paired-h86lms2o/`). Each side had its own working tree and store.
  The observer checked source bytes before and after each command. The individual
  JSON files retain input digests, compiler, executable, arguments, environment,
  directory, times and status beside raw streams. `audit6.log` hashes these files.
  The earlier `paired2.log` stopped when the observer tried to write a read-only
  fixture. The reruns changed only private, single-link test copies for this control.
- The 54 pairs agreed on exit classes. Every executed run matched ordered inventory
  rows including input hashes, selected cases, trial outcomes and target. Both sides
  skipped two unchanged requests, selected the dependent case after a module edit,
  reproduced pass and failure, and bounded the same transition. Both killed one
  mutant and saved byte-identical counterexamples after shrinking 99 to 7. A second
  compiler did not create a false instability. Both histories flagged the same test
  after a matching-profile failure. Both rejected attribution and a damaged replay.
- Differences: Go also prints warnings on run. Tetra reports instability in history.
  The coordinator verifies retained graph and registry evidence and preserves separate
  records for skips and replays. Compiler subprocess environments, cache layouts and
  generator streams are not interchangeable. The observer is a private Python audit
  aid, not a required driver. These runs do not establish recurring CI parity.

All four Go reference tests ran without skips, including the compiler-dependent
test (`go6.log`). The existing Node history control passed (`native_verify6.log`,
empty stdout and stderr). Fast preflight passed (`preflight9.log`).
The isolated bootstrap matched the pinned compiler and passed 94 Go-free
invocations (`clean9.log`), including all four W01 controls and 26 invocations
without the source checkout. Python still arranges isolation. `identity9.log`
binds the local harness, coordinator, reference package, executables and logs.

[w01-instability]: ../../tools/native_verify/main.parts/instability.t4

### M04.2, M04.8 and STATE-07: declared runtime files on Linux x64

Local evidence: `.cache/native-assets-4f73UZUw/`. The [input contract][input-guide]
is optional. There is no change to the checked-in source roster. The independent
compiler, environment and service requirements still apply.

| Input | SHA-256 |
| --- | --- |
| Compiler | `b2ef39f86ded6fb6d8cfb01a8433019851421a91b2ea2edb83c76de1e2e28101` |
| Coordinator | `3df1de5135d81dcdc736258eb90ffe18416e4d21f7d29647dffdcd337c6b84f3` |
| Native harness | `2d9b8121d70f457d1117dec789c57d3d8833901b41019a0fd0fb178131d9afcf` |
| Declared vector | `ab1073da8d42a4bce07d782f5f73d5a37fe4cb91b3f8061c89fcfc8f1cb70dd8` |
| Independent audit | `819bb01bf46a6b3ef92e1c47e3003f1e510c84b7d90fdeeb22df1ac36d52132a` |

- [The Tetra fixture][input-controls] used a binary with a space in its name and
  a NUL byte, an already captured JSON file, malformed Tetra outside discovery,
  a generator marker and a generated module. Adding a manifest, changing only a
  role, editing the marker or module and dropping a declaration each selected
  the full suite. Unchanged inputs skipped with status 1. A mutation ran against
  copied assets. A declared module could not become a mutation target.
- RUN-05: the program read byte A from the sealed image. Changing A to B ran
  all three cases and failed the consumer. Both replays used the original bytes.
  Changing the retained A to C invalidated history and replay. A program which
  moved its own asset passed 3/3 but produced no receipt. Malformed, repeated,
  ambiguous, missing and linked inputs were refused (`asset3.err`).
- `vector.py` calculated the expected digest from independent bytes. `audit.py`
  reconstructed ten intact manifests and checked the damaged original, replay
  images, unchanged marker and interrupted publication in `asset-h85DvI0E/`.
  See `audit3.log`. The declaration digest binds little-endian
  32-bit fields: row count, then each byte-counted path, byte-counted role,
  file size and 64 ASCII digest bytes. The source manifest appends a zero path
  length, `tetra.verify.inputs.v1`, manifest digest and declaration digest.
- STATE-01/10: the prior coordinator and the new one emitted identical history
  for four pre-change records copied from the W01 affected scenario
  (`legacyRef.out`, `legacyNew.out`). Replaying the partial receipt without
  the original working tree selected one case and matched (`legacyReplay.out`).
- Existing history and affected checks and fast preflight passed
  (`native_verify4.log`, `native_affected4.log`, `preflight4.log`).
  The isolated bootstrap matched the pinned compiler and passed 95 Go-free
  invocations, including the runtime fixture and 26 without the source tree
  (`clean4.log`). Python still stages this check.

[input-guide]: ../../tools/native_verify/README.md#declare-runtime-inputs
[input-controls]: ../../testdata/selfhost/native_history.parts/assets.t4

### M00.5 — Historical package and offline recovery on Linux x64

Local logs: `.cache/native-assets-4f73UZUw/`. The [native tool][baseline-tool]
preserved the original snapshot, inventory and compiler ledger in
`.tetra/native-baselines/20261214.t4pack` (81,595,307 bytes). The file is
owner-readable in a private directory, outside the cache and ignored by Git.
Keep it until independent review, migration and rollback are complete. No
external copy, publication, grant to another operator or retention guarantee
on another host is implied.

| Input | SHA-256 |
| --- | --- |
| Historical package | `d6b8429808ff424361351ee36669c082add73d4d04dac6b06bdc28acd58c2d59` |
| Serialized inventory | `1814956677fe39d4acb3b9fd4b1e7852d5e5504e79a9441ab7c992400588b0ec` |
| Compiler ledger | `478b92e319c688647f1bf119483c98ae9c4865d841e4906152db3bc90ec8e159` |
| Native tool | `8a16c2d48fa92663861bb2e676dcc9a3b755cfc5226d151c4dd487a951fd1f35` |
| Native controls | `4cfc278af09891fa739eb4724c09c4e597cec4daa0f87cd3990b7839ecbb5ba8` |
| Restored parity log | `8eb383150f77b6300add396eddc14d9bdbae417ae2688153e042827acb22ea92` |
| Local identity log | `dda35348a406cf42b0e3298c502b2c49774305115b2ddcbcae48a51a5aef6ab4` |

- BASE-05/07: before packaging, `oracle.py` checked all 6,681 files, recreated
  the 6,135 ordered cases, checked both maps, six target overrides, 37 review
  groups and 642 reviewed keys, then calculated the independent package digest.
  The native reader checks exact bytes, not the semantics of the decisions.
- In separate network-isolated mount namespaces, the static Tetra executable
  verified the package, restored it into an empty directory, then repacked
  the recovered tree without the initial package. No checkout, prior evidence
  cache, Git, language toolchain or shell was mounted. The repacked bytes
  matched exactly (`verify2box.out`, `restore2.out`, `repack2.out`). Outside
  isolation the Python reference repeated the inventory and map checks on the
  restored data. `oracle.log` and `restore-oracle.log` matched byte for byte.
- BASE-04: [Tetra controls][baseline-controls] refused a missing manifest,
  bad header or length, modified manifest, swapped JSON entries, altered
  ledger, changed original file, existing destination and absent archive.
  They rechecked the intact digest (`negative3.err`, `negative3.out`).
  The controls need libc for process capture. The first isolated launch
  lacked the loader; the successful run mounted it and libc explicitly.
- Fast preflight passed (`preflight-base.log`). The reference replay used
  `--frozen` on the restored directory, the pinned bundled compiler above,
  four jobs, both modes and `--reviewed`. The 6,135 checks and 6,135 builds
  produced the expected 444 and 286 differences, zero stale and zero
  unresolved decisions (`restored-parity.log`). This still uses the Python
  runner and original Go test files as data. It does not establish M09 parity.
- BASE-02 evidence of live drift at HEAD `defabda23b75943a89a85af4371a814c615621ba`
  plus working changes: `drift.log` records 6,138 live keys. The native history
  harness and two performance Capsules (payroll and roster) are additions.
  No key disappeared. The AI control example still differs by exactly one
  final LF, but `examples/cli/stdlib/process.tetra` also differs. Adding
  just the LF in memory no longer reproduces the historical corpus.
  No working example or expectation was changed.

[baseline-tool]: ../../tools/native_baseline/README.md
[baseline-controls]: ../../tools/native_baseline/controls/main.t4

### M00.5 and M09.3–4 pilot — portable replay on Linux x64

Local logs: `.cache/native-parity-ls40Fv8s/`. This comparison does not
switch callers or waive M08. [Export][baseline-tool] retains the original
package and creates `.tetra/native-baselines/20261214.t4corpus` (33,249,751
bytes). Keep both private files. Only the original can recover Go sources.
The [native reader][parity-tool] checks both the file and the meaning of the
historical index before starting any compiler.

| Input or evidence | SHA-256 |
| --- | --- |
| Portable projection | `223a67d5007b44113824a985d8cb9a9a936deab4f4e9b67de46ed0694baf78f3` |
| Case index | `e8000fb312f093c5f1f88cd2df40db1603dd307619d4afaaa8ea3c3a4be071ef` |
| Export tool | `5967f205598fe604b87f8b5e13bf4132597cd0010001df221ae65b22100eca65` |
| Comparison tool | `4f2af3106bd52c59ab84721767e5a457212615814d1f0b639c7de78de92ce68b` |
| Bundled compiler | `b2ef39f86ded6fb6d8cfb01a8433019851421a91b2ea2edb83c76de1e2e28101` |
| Host list with digests | `28c81575730077e6f1f81bb2a7bd48677fc9356f0c15e2ae002c53edc4a893c8` |
| Control diagnostics | `c14803122de105d6600d9f2fb7e8f0e64d1727af44066d9dd2fa3eeea649dca1` |
| Ordered results | `0074cac27505a07eef70ea2d466e860faa53719151130c45e539545727761e67` |

- PAR-01–04/06: before the Tetra export, `oracle.py` checked the original
  manifest and the reference inventory from the restored files. It computed
  the projection and a TSV index from the Python reference, independent of
  candidate results. `index13.out` matched `oracle.tsv` byte for byte. This
  includes 5,234 normalized programs, 901 file or Capsule cases, six legacy
  overrides, both ordered maps, 37 groups, 642 reviewed keys and the original
  reasons. The live drift above remains separate. All 2,266 retained files
  form a conservative input set, not a minimal dependency graph.
- The first isolated full run (`full10`) failed 356 observations. The
  historical providers differed from the compiler's own pinned resources.
  System libraries and binutils were missing. The runner now verifies the
  compiler trailer and restores its providers next to the executable,
  separately from the original source tree. No historical source was patched.
  The isolation profile mounts the loader, libraries, assembler, linker and
  objdump read-only (`host.log`); an empty PATH alone is insufficient.
- PAR-03/07–09: [negative controls][parity-controls] refused seven altered
  copies and an unknown key. They distinguished a wrong diagnostic, silent
  rejection, invalid host input, missing product, leftover product, invalid
  ELF and Wasm, stale review, unexpected difference, abnormal exit, signal
  and actual 45-second timeout (`ctl2.err`, `ctl2.out`). After changing the
  AI control Capsule entry in a copy, a clean export restored the original
  bytes, including the final LF. Both modes accepted ordinal 4982 in isolation
  (`recovered13.out`). This case does not establish runtime behavior.
- PAR-05/10: fast preflight passed. The isolated four-worker replay had
  procfs, devices, the above host inputs, private output, candidate, reader
  and portable file. It had no checkout, original cache, Go sources, shell,
  Git, Go, Python or Node. Both `full12` and `full13` finished with identical
  ordered results. The latter used the retained portable file and the
  stricter host diagnostic classifier. It checked 6,135 keys twice, with 444
  reviewed check differences and 286 reviewed build differences. No stale or
  unexplained difference remained. These are compiler cases, not source tests.
- Outside isolation, `compare.py` checked every key, verdict, group and
  required reason against the earlier successful reference replay, plus
  normalized source bytes, supporting files and all successful products
  with the original validator (`compare13.log`). The native Wasm checker
  accepts a limited typed subset. No program was instantiated. Keep the
  original reference: this is one Linux host, not an independent sign-off
  or a proof of all compiler, runtime or CLI obligations.

[parity-tool]: ../../tools/native_parity/README.md
[parity-controls]: ../../tools/native_parity/controls/main.t4

### M09.5–6 and M10.1 pilot — compiler observations on Linux x64

Private logs: `.cache/native-pilot-R7a8IIWt/` at the same HEAD plus working
changes. The [driver and probe][pilot] exercise ten parents from W02, W03
and W08. The 215 native facts include controls and extra observations.
They are not 215 legacy tests or 215 retirement decisions. The pilot does
not bypass M08, complete the fixture matrix or change required callers.

| Artifact | SHA-256 |
| --- | --- |
| Bundled compiler | `83dcf411fa033fd3d215cf6bce2d46dbcb7eb2f86b468320de03fa982f4d8638` |
| Driver | `ceb854e229c9f27008de681314b2ede4b20afa20acfda0c355d13a315ac95914` |
| Private probe | `5c458c474ee8bdad9f5ae0a6f863828aaba26bb25927a276def0cb871775e2e0` |
| Native observations | `906161697f7673afc41983111e2093edbe217340ae0645b3d6b7c375ae06c7a5` |
| Legacy comparison | `a76cd67afa1a61bf27fcacbade710932a32663ae160cc5809285ef7f39a6bd2d` |
| Frozen results | `9f0e507be11cc8633662ba31c09505813ce2cc8e1712e918655a2be2019d3122` |

The previous seed and the resulting compiler built identical compiler
images (`compiler1`, `compiler2`). This is a fixed point on one host, not
two independent cold recoveries. In a new isolated replay with the previous
portable corpus and host list, all 12,270 ordered observations matched the
prior run. Only the compiler digest line changed. The 444 check and 286
build differences remain reviewed (`results/full/results.tsv`).

**Pilot ledger.** Use the [fact table][pilot-map] together with the raw
streams in `trial5/evidence` (native) and `trial6/evidence` (comparison).
Both runs had an empty executable search path, no checkout or Go sources
and no shell, Git, Python, Node or Go executable. The comparison failed
on four facts. Do not substitute the passing native table for that result.

1. Source identities and report damage: keep the [W01 mapping][pilot-w01]
   and its limitations. No new W01 comparison is claimed here.
2. Affected history, repro and regression: prior six-action W01 evidence
   remains separate. Host and profile coverage is still open.
3. W02 reports: checked counts, target, file, names, generated IDs,
   indices, exits, positive durations and their sums. The compatibility
   case required empty arrays. It was not a required source run.
4. W02 implicit targets: x64 matched. Both x86 and x32 include two extra
   named operations (island free and actor state). Both native suites
   passed 39/39. The original summary requires 37/37. Each no-path
   listing returned zero inventory entries without running a suite.
   Separately the Go x32 run failed its descriptor sequence assertion
   in `compiler/driver/abisuite/runtime_smoke.go` (36/37). Preserve this
   result for instruction-level review. Do not infer x32 host execution.
5. W03 internal shader facts: the old compiler rejected the exact Go input
   at the implicit return. The parser now accepts workgroup-first and
   stage-first attributes and implicit compute void. The probe checked
   all three dimensions, stage, builtin, binding, set and slot. Toggling
   compute changed the graph store count without a runtime selection.
   The emitted RenderIR independently matched. Different valid slots and
   sizes remained compilable but failed the original fact expectations.
6. W03 invalid attributes: all four rows reject in the parser and the
   public check path with distinct syntax diagnostics. Removing the
   duplicate-stage row failed before running any cases (`omitted.err`).
7. W03 formatter: preserved code, severity, file, location and reason.
   Moving the tab changed just the expected line. The unterminated
   comment reported 2:14. The reconciliation controls removed and then
   changed each fact individually, including each reason (PAR-11).
8. W08 resources: single join passed. Double join failed in checking
   with TETRA2101 and the resource name, previously omitted. The private
   branch journal dropped an unreachable join, preserved a reachable
   join and distinguished a close from a join (COMP-05/06).
9. W08 actor: the tagged native fixture produced 7 twice. The zero
   control did not satisfy the oracle. The original source produced
   zero instead of 7 at default optimization and O3. The high word 1
   conflicts with the native local ABI tag 0x10000000. Keep this mapping
   blocked pending a compatibility decision. No runtime guard was relaxed.
10. W08 module cache: Go passed. Native cold, repeat and changed-module
    compiled and hit sets remain unobserved (COMP-09). The runner cache
    cannot discharge this obligation.

The source audit matched 13 original files. Changing the exit assertion
of a private copy of the CLI helper reopened the mapping (`stale.err`).
The named Verify run exceeded its default estimate and a larger budget
found no safe slot. No slot was recovered or reset. A direct, uncached
Go run with private caches executed 11 parents, ten passing and one
failing, without skips (`direct1.out`). It is not a sealed Verify proof.

[pilot]: ../../tools/native_pilot/README.md
[pilot-map]: ../../tools/native_pilot/facts.tsv
[pilot-w01]: native_w01.md

## Linux x64 bootstrap comparison (M00.3, DEV-01/02)

The [Tetra driver](../../tools/native_bootstrap/README.md) is an independent
experiment. M08–M10 remain open. No bootstrap or CI caller has switched.
Evidence root: `.cache/native-rebuild-C4V3FMQr/`. Retain the original launchers
(`f1ce3be8336cdc16ccaacf8938c4d4ee7c28be116a16f9002a61c807e0a5dc32`).

- The first driver compiled directly from the verified raw seed in each of
  two private Linux namespaces. The initial raw seed was decoded externally
  after checking the compressed pin. The driver repeated both hash checks
  and decompression in Tetra. No existing compiler, coordinator, Git checkout,
  SDK, shell, assembler or linker was mounted during the rebuild. The host
  supplied the Linux loader, libc, procfs and device nodes. PATH was empty
  of commands. See `seedA`, `seedB`, `coldA` and `coldB` streams.
- A and B each used 864 files. The sorted source manifest digest was
  `276f96de5339e426c78bc25a487b9a5b1896d7f082b3583a1b0e01ac7e10fb26`.
  The retained Bash route ran separately with its host tools on those
  inputs plus the two wrapper scripts. All three stage digests matched
  (`reference.out` and the two private `stages.sha256` files). Both direct
  rebuilds and both launchers matched stage two byte for byte:
  `83dcf411fa033fd3d215cf6bce2d46dbcb7eb2f86b468320de03fa982f4d8638`.
  The coordinator digest was
  `3df1de5135d81dcdc736258eb90ffe18416e4d21f7d29647dffdcd337c6b84f3`.
- Damaged gzip, changed pin file, wrong prior digest and destination
  collision refused publication. A private third-stage build without the
  bundle remained a native ELF but failed the equality check (`third.err`).
  Changed recursion output failed after compilation (`wrongresult.err`).
  None produced a new release. The first pair remained usable.
- With the gzip damaged, explicit recovery from the first approved compiler
  reproduced the entire release, including the next driver and coordinator.
  All three release manifests hashed to
  `1620aba4e84fd5dc6af44cf5d94b037ce0271a99569ee0a9a3fe9586a75031fb`.
  The [native probe](../../testdata/selfhost/native_bootstrap.t4) passed
  six controls (`checks.out`). Uncached `run` on A and recovered
  `source-gate` passed the 48 source tests outside Git (`source.out`,
  `restored.out`). The existing Python fixture copied those inputs before
  the isolated executions. These are not compiler or infrastructure totals.
- The shared ELF and provider reader passed historical key `003a05469e64`
  in both modes and rejected an unbundled compiler before replay
  (`one.out`, `missing.err`). This focused check is not a new corpus sweep.

Still required: independent review, the full bootstrap suite, changed-tree
comparison windows, non-Linux host evidence and the later release and
recovery gates. The output directory is private; no global install was tested.

## M01 and DEV-04 — source runner comparison on Linux x64

Local evidence: `.cache/native-core-PPoblCAj/`. See the
[probe, modes and recovery procedure](native_core.md). No launcher or
accepted reference was replaced. The compiler is the same fixed point as
the bootstrap comparison above. The probe built identically in the checkout
and in an isolated source tree:
`ab3453deffe8aedb9fca5910ae8a15190cdb76164fc5b269a46d47a9ef5804c9`.

### Historical inputs and crash diagnosis

The original isolated compiler was recovered from
`.cache/native-implementation-AQ8ZMmNi/baseline`. The matching
`sources.tar` digest was
`77b19ae3cac2250a047d8f06478fa4c495b5432fe36ca8a856c528f51eb21d4e`.
Its compiler and library sources plus the exact providers from that
compiler rebuilt the original bytes. The retained copy outside the cache
passed 792 checks. With only that copy as input, the offline rebuild again
matched `6be83c54221c27a8528fa443882c27779e6cc294aad6dd460dd526cc4ab33df0`.

- CORE-01/02: the recovered compiler passed only the spaced case. On the
  same compact and spaced files the current compiler found both, failed
  the compact assertion and returned 1 (`pair-before` and `pair-after`).
- CORE-04: the unmodified recovered binary crashed on call 1. Capture and
  wait succeeded but signal 11 and code -1 were recorded in
  `native5-baseline/core/logs/1.exit`. The control failed without accepting
  a source report. The installed CLI instead refused the flag (`installed.err`).
- The old executable has no symbol table. GDB recorded a byte read at
  address 0x1644 (`fault.out`). An instrumented private rebuild in the
  same cwd reproduced that address (`tracegdb.out`, `tracegdb.err`).
  The source trace was `tests.prepare → target_matrix.run → selection`
  (implicit ABI), then `target_probe.open → results.start_checks`, then
  `results.finish → inventory → json.quoted(fingerprint(...))`.
  The target suite populated 14 records, bypassing source cache setup.
  The first row had interned path ID 89 for `tetra:x64-abi`. The hash
  table was null. The four-byte column header plus 89 times 64 bytes
  gave address 5700, exactly the fault address. The ID is cwd-dependent.
  This was not failure to allocate the target results table.
- The existing fixed path bypassed the matrix, allocated the source hash
  table and listed zero rows (`trace2.err`, `trace2.out`). The ordinary
  uninstrumented compiler returned 0 or 2 as requested, with the same
  empty inventory. No trace instrumentation entered the checkout sources.

### Native probe and comparison

The retained [Node fixture](../../testdata/selfhost/tests.mjs) SHA-256 was
`8f663d81fd5f963628e48101263e3b8092567f78ae989a8dfab90c3a8029e154`.
It passed both unobserved and with an external recorder. The first attempt
omitted the Linux source module; supplying the staged library resolved the
failure. For the final comparison both fixtures used this library, the same
compiler and the same target runtimes. No bytes were taken from a candidate
report to define the expected results.

- `all5`: 91 CLI calls, including all 72 reference calls. The first comparison
  found 11 argument differences. The final mapping in `compare2.out` found
  zero differences in ordered arguments, exit outcomes and normalized streams.
  Raw captures: `node-calls/` and `all5/core/logs/`. The one-off observer and
  comparison script are evidence tools only. The comparison maps fixture
  paths and ignores measured durations, the variable length of timeout
  output and the PID value after validating it. Private environment paths
  and capture deadlines differ. This is not an exact environment replay.
- CORE-09–14: the additional controls include jobs 1–4, interruption of
  a case leader with an inherited pipe, a concurrent survivor, a later
  case and a compile failure beside an admitted worker. Both descendants
  were absent from procfs after collection. Each stream retained 1 MiB and
  reported truncation. All ordered IDs matched below and at capacity.
  Suite entry 4,097, aggregate entry 32,769 and UTF-8 byte 4,194,305 each
  refused the inventory before printing any rows.
- `wasm5`: six execution calls passed with Node and Chromium as external
  runtimes. Without those runtimes the probe failed on call 1
  (`wasm5-missing`). The offline harness now builds the probe and requires
  the other 85 calls without either runtime. The integrated clean run
  passed 97 outer commands (`clean.log`). After aligning boundary names
  and flag order with the reference, the final probe passed the focused
  isolated build and 85 calls again (`focus.out`), not another full run.

Still open: interrupting the outer supervisor, launch and collection fault
injection, full host-operation coverage and the broader self-host branches.
Keep the Node reference and Python clean-room setup pending comparison and
review. These command totals do not contribute to the source case count.

## Linux x64 supervisor and host controls (M01, M03)

Private evidence: `.cache/native-stop-X7T9zUo0/`. See
[the isolated controls](native_core.md#supervisor-faults-and-process-capture).

- CORE-12/14: the previous fixed point
  `83dcf411fa033fd3d215cf6bce2d46dbcb7eb2f86b468320de03fa982f4d8638`
  left live descendants after interrupting the outer supervisor and on
  descriptor exhaustion. See `baseline-inline.err`, `baseline-files.err`,
  `ref-launch.err` and `baseline-launch.err` (the last forced a poll failure).
  The killed worker also failed its control in `baseline-worker.err`.
  The new compiler takes ownership before admission, waits for specific
  file workers and collects adopted children before exit. All seven
  supervisor controls passed, including separate failures of file launch
  and file collection. Captures: `focused2/project/<mode>/cases/`.
- The staged compiler
  `20be0527aedff40507d0b914a5438babda01a671ac6d51652b83e4711ed2fada`
  matched its rebuild and the instrumented build. All 91 source runner
  controls passed (`all2.out`, `all2/core/logs/`). The six WebAssembly
  executions used Node and Chromium. No installed launcher was changed.
- HOST-01: the compiler used 501 of 511 modules, 11 of 4,096 fragments
  and **all 4,095 imports** (`graph-compiler2.out`). The first build
  exceeded the import limit. Removing four unused driver imports made
  room for supervision without changing compiler limits. Any additional
  import needs space in both the bootstrap compiler and the candidate.
  The independent CLI smoke graph contained only its root and zero imports.
  Failed compilation produced a diagnostic and no graph.
- The final verifier used 48 modules, 44 fragments and 187 imports
  (`graph-hostverify2.out`). Its measured and ordinary builds both produced
  `ba0edba8a5afb73f09c27ead88ed311f557f07b7b5a0ec69da0118d5e4d75222`.
  The host adapter is outside the compiler's reachable graph.
- HOST-02–04: the plain group capture control left an orphan alive after a
  successful leader exit and a 500 ms timeout (`prior_capture.t4`,
  `hostrun0.err`). The compiler launch paths in both native tools now
  collect adopted children too. The new path passed the nested group and
  hung leader controls with distinct exit and signal records. It also
  passed literal argv, filtered environment, cwd, stdin and simultaneous
  capture at capacity and rejected one excess byte. The scope rejected
  a pre-existing child without consuming its exit (`hostrun2.out`,
  `focused3.log`). The public group capture function remains unchanged.
- The pinned raw seed built the driver, which built `A/`. Its generated
  driver built `B/` from source. Recovery used the second driver, the
  first compiler and its exact digest. The two releases and `recovered/`
  matched on both launchers, the coordinator, bootstrap and release
  manifest (manifest SHA-256
  `13126057500e35b9f29d2b99500b768131ff4f2bc3450ea403f49de138979b46`).
  `bootA.log`, `bootB.log` and `recover.log` identify separate retained
  input copies and logs. This local comparison does not prove clean
  recovery on another host or replace a distribution gate.
- HOST-07: [the independent bounds probe](native_core.md#report-boundaries-and-hash-vectors)
  passed six SHA-256 vectors with both the one-shot and streaming API.
  The eight JSON and TOON controls exercised the 4 MiB input boundary
  and invalid UTF-8 (`limits2.out`, `limits2/`). No structural inspection
  granted a source pass. These results do not cover all schema limits.
- The integrated offline harness passed 112 outer invocations, including
  26 from the bare compiler (`clean3.log`). It used Python to prepare
  namespaces and Bash for the existing bootstrap comparison. The 91 CLI
  controls and separate bounds probe are not additional registry cases.

Remaining: uncatchable loss of the outermost supervisor, dynamic inputs,
same-user receipt isolation, interrupted publication, full OS capability
refusal and non-Linux adapters. No Go reference gate has been retired.

## Linux x64 capture, publication and skip proofs (M03–M05)

Local evidence: `.cache/native-publication-LFySG43h/`. No reference switch.
The previous verifier was
`ba0edba8a5afb73f09c27ead88ed311f557f07b7b5a0ec69da0118d5e4d75222`.
The [handoff and publication fixtures](../../testdata/selfhost/native_history.parts/publication.t4)
exposed three false acceptances:

- HOST-05: after enumeration and the first file read, a same-byte replacement
  of the last lockfile still earned a pass (`prior-handoff/`). The new walker
  checks file identity at discovery, before and after reading, and at a
  second traversal before leaving the checkout. The control now fails
  before copying the replacement or launching inventory. A fresh run on the
  stable replacement passes (`fix-handoff.err`).
- RUN-05/06: appending one byte to the staged plan during execution left
  a passing receipt (`prior-publication/`). The new writer checks staged
  artifacts against its private digests before publication. Nine controls
  changed the plan, registry, input manifest, inventory, inventory stderr,
  graph, dependency index, selection and an earlier trial. Each had three
  passing cases but no successful publication (`fix-publication.err`).
- STATE-01/08: the previous reader called a skip with an empty graph
  unchanged (`old-skip.out`). The new reader reports invalid for those same
  v1 bytes (`fixed-v1.out`) and unchanged for a valid v1 control
  (`healthy-v1.out`). New v2 skip markers bind four additional digests.
  History validates the plan, inventory, graph, image and full reuse chain.
  An invalid skip blocks reuse of earlier passes (`fix-skips.err`).

[Interruption tests](../../testdata/selfhost/native_history.parts/interrupt.t4)
exercise an already occupied staging name, a killed writer and publication
in a new transaction. A competing writer cannot overwrite the complete winner.
In `fin-interrupt/`, three killed coordinators left incomplete attempts
after planning, during execution and after report creation. The next affected
run used a full selection. The signal control preserved six stdout bytes,
eleven stderr bytes, their digests and signal 15 in a capture failure record.
No failure prefix was parsed as a report. These are fail-closed checks,
not a same-user sandbox or power-loss testing.

### W01 affected selection and recovery

The [lineage probe](../../testdata/selfhost/native_history.parts/lineage.t4)
ports the transitive Node scenario without using Node to prepare, launch
or grade cases. It uses fixed expected rows and two independent stores.
The first refusal for duplicate `--affected` was an unrelated missing-value
diagnostic. Duplicate `--affected` and `--cache` now name the repeated flag
before creating a verification store.

The Linux x64 compiler digest is
`0cc4e9c8a6c7316572da3b264db3dffc09cd39b6bd7ff0f35cc991c20863cbe7`.
Two staged builds matched on both launchers, verifier, bootstrap and manifest
before the duplicate-option diagnostic change. The integrated clean run
passed 118 outer invocations at that point (`clean.log`, verifier
`6eef70caf0e22e2f01a14e1fb66ec647e77b5a2a4d37d4614100aa64280aba12`).
The later native bootstrap (`boot7.log`) reproduced the same compiler
and built the revised verifier
`143e87a153b431959d854902e8602dac744e38ac65c39c86bab4c2dae1446451`.

The retained Node driver (`node.out`) and Tetra run (`try7-lineage.out`)
used that same compiler and verifier. Both exercised 17 selections,
two replays and six fresh full runs. The local comparison (`compare.py`,
`paired.out`) verified each report and selection digest against its own
receipt or skip marker. It compared the 25 paired observations by role,
including the exact compiler, registry, source, inventory, graph and
dependency hashes, profiles, ordered keys, reasons, ordinals, names,
function names and per-case exit codes. It mapped attempt IDs to positions
and excluded timings. The paired failure was 1, 0, 1 for the selected
cases. This checks the two drivers against the same verifier; it is not
an independent Go verifier comparison or a promotion window.

The final lineage probe uses the reference's 45-second per-command timeout.
The clean sandbox staged 1,769 non-executable inputs. It separately passed
12 focused invocations covering the final builds, reachable graphs, lineage,
skip proofs, report readers, instability and declared inputs (`focus.log`).
This was not another entire clean run. The compiler still reached 4,095
imports. The verifier used 48 modules, 46 fragments and 187 imports.
The final Tetra and Node comparisons produced the same normalized records
(`paired_final.out` SHA-256
`54604ac5422144db7541ae3cadad550961b99d56ce9ec5352f5f54cb53ace1af`).
See `lineage_identity7-6.log` for the input and binary identities. The
original self-host script still invokes Node pending review. These scenarios
are verifier obligations, separate from the 48 registered source cases.

## M06.4 / LAB-08 and W03, W09: frontend checks on Linux x64

Private evidence: `.cache/native-front-puF4FzP4/`. The
[native frontend driver](../../tools/native_frontend/README.md) links the
production modules. Neither a source test count nor a Verify proof changes.
The driver SHA-256 is
`514df36dcb0c2fd55d16f26fab7c6b63c691eaf031e1d707971dc30bc66dee37`.
The reference packages ran with fresh Go caches, module downloads disabled
and named tests only. The native lanes ran in isolated filesystems without
Git, Go, Node or shell executables. They had procfs, libc, the loader and
private writable storage.

- W03 `compiler/frontend/syntax.FuzzLexer`: 12 registrations, no on-disk
  regressions. The native invariant reached EOF on nine and located three
  lexical errors. This compares termination, not identical token languages.
- W09 `compiler/tests/fuzz.FuzzFormatSourceIdempotent`: four registrations
  plus a6f92f521222550c, b30b51ae0aa4bb8a and de8e366ada9dcad3. Six
  successful reformats and one original incomplete-body diagnostic. The
  initial comparison failed at indices 4–6. The corrected formatter matched
  all seven reference decisions and the successful bytes. Both seed runs
  and the comparison retained the exact inputs (`reference.out`, `corpus.out`,
  `corpus.err`, `lexer-final`, `format-final`, `compare-final`). The separate
  Go registration extraction used little-endian 32-bit lengths. The native
  audit also rejects changed test files and unexpected regression entries.
- W03 `compiler/tests/frontend`: `TestFormatSourceIdempotencePropertySuite`
  (six fixtures), `TestFormatSourceUsesParserSupportedStringEscapes`,
  `TestFormatSourcePropertySuiteCoversMalformedCommentsAndInput` (three)
  and `TestFormatSourceEscapesUnsupportedControlBytesAsHex` passed in Go
  and Tetra (`refprops.out`, `props-final`). Five additional native controls
  cover elided delimiters, blank lines, comments and literal spellings.
  The full repository parse/format/parse property remains separate.
- Timed byte mutations v1: lexer 1,500 ms, 2,943 completed, 2,313 distinct
  inputs, 1,411 rejections; formatter 6,000 ms, 4,976 completed, 4,247
  distinct inputs, 1,952 rejections. No generated input equaled a seed
  of that target. `readback.out` reconciled the traces, lengths, raw bytes,
  phase transitions, hashes, decisions and second passes. These budgets
  do not establish coverage-guided or long-duration equivalence.
- Formatter mutations 91 and 175 exposed lost comment termination and a
  trailing blank after an elided delimiter (`expf2`, `expf3`). The formatter
  now rejects a header left without a body at EOF. Valid neighboring
  controls still emit a terminated comment and no spurious blank. Ordinal
  91 and replay of its original bytes gave identical raw observations;
  175 regenerated the original input. Ordinary strings now escape unsupported
  control bytes as hex. The write path checks the transformation byte by
  byte. Raw strings stay verbatim. The CLI wrote and rechecked a control
  fixture and passed the main, ownership and color formatter smoke checks.
- The driver refused zero budget, ordinal overflow, source drift, oversized
  replay and an existing output directory. A disposable altered worker
  produced a missing response, timeout, signal, unexpected error, wrong
  payload, wrong input hash and changed second pass. All seven failed
  without a completion record. No altered worker was used as the oracle.

### Formatter CLI and recovery

The [separate format lane](native_core.md#separate-formatter-comparison)
ports `testdata/selfhost/format.mjs`
(`bb8da735a1951efce579529590022c1d76298481bc4eea3f783c698031ac1afb`)
with `cli.mjs`
(`8b367623c104ba07aec06b200b7b9a67f5fa570d30f2e49a27f3f32342c2bf8c`).
Both used the pinned raw seed and the same bundled candidate. The unmodified
Node check passed. Capturing the reference separately exposed a missing
second stdout call in the first native port. The final sequence matched
83 commands, all exits, stdout, stderr and 72 single-file inputs
(`node-trace`, `core-83/core/logs`, `diff83.out`). Only compiler paths
and temporary directory names were normalized. Input bytes were not
normalized. The native probe refused a different seed and a swapped fixture.
The original 85-command native source lane also passed (`core85`). The clean
stager includes the new fragments. The full clean suite was not repeated.

After fast preflight, the native bootstrap and recovery from the prior
`0cc4e9c8…` compiler with empty PATH produced the same manifest
(`boot.log`, `restore.log`). Both launchers matched the direct build
`67a3954411c2e0ac58aa64b40593e66693376dcc81b2c1e43b6979cd52a9fa8f`.
The installed launchers stayed unchanged. This is local recovery evidence,
not an independent host, release review or authorization to switch callers.

## M06.4 / W09 lowering and W06 stack verification on Linux x64

Local evidence: `.cache/native-lowering-uAna0QQg/`. The
[frontend driver](../../tools/native_frontend/README.md) has SHA-256
`cb652cd8a9eed999f84a91c99da8393fb62cd3f3d48a3975d160acb11028d343`
under both the previous and rebuilt compilers. Isolated native campaigns
used fresh directories and an empty PATH with no Go, Git, Node, Python or
shell. Only the separate product comparison needs the bundled compiler.

### FuzzLoweringPipelineVerifiesIR

- Reference: `compiler/tests/fuzz/fuzz_pipeline_test.go`, SHA-256
  `5ebb5c39eb7a578e0ae8c522f99c1137680dad584b1757f6e6d2ce7ca948a3d4`.
  All four registrations passed in Go and Tetra (`ref-go.out`, `seeds`).
  Ordered registration digest:
  `9411ee3a96a41001d54af3a1a6ccd4f2d51e7b043b6a929f54d88c976263cff4`.
  They exercise addition twice, a branch and a loop, but no call.
- The temporary reference harness (`reference.go`, `reference.out`) used
  the Go generator and ran parsing, checking, lowering and IR verification
  for every distinct source. Addition, maximum and a function call each
  have 4,096 inputs. The range loop has 512. The native
  [generator](../../tools/native_frontend/main.parts/lowering.t4)
  produced the same 12,800 ordered pairs of input bytes and source bytes.
  `cases.bin` matched `sweep/evidence/programs.bin` byte for byte, SHA-256
  `28d02e5f91489578164d976e6bdd9b4294997e2ce79effafdd2ebc7605444881`.
  The driver checks this digest before dispatch and after observation.
  `sweep/evidence/streams.bin` SHA-256:
  `7e31403d3319466eb20564a4ddc30dadc5d6bfa4184cce1e0cc30311f74c1b18`.
- The [worker](../../tools/native_frontend/main.parts/compile.t4)
  uses production module registration, declaration, body checking, stack
  verification and SSA construction. The
  [parent](../../tools/native_frontend/main.parts/graph.t4) checks the
  observed graph and interprets it against independent arithmetic.
  The [encoder](../../tools/native_frontend/main.parts/product.t4)
  reconstructed the exact compiler TSIR for 12 fixed cases (`products`).
  This checks serialization of the observed graph, not machine execution.
- The two-second `timed` run checked 2,266 distinct sources across all
  four templates. `case3` and `replay3` had identical raw worker streams.
  The deterministic schedule does not reproduce Go coverage guidance.
  A separate readback checked framing, status, hashes and products
  (`readback.out`). Disposable faults in syntax, slots, values, framing,
  graph operands, arithmetic, TSIR and expected diagnostics all failed
  without completion records. Missing compiler and invalid sweep requests
  also failed.

### Internal controls and compiler changes

All nine `TestVerifyFuncRejects*` parents in
`compiler/ir/lower/verify_test.go` passed (`go-ir.out`). The
[paired fixtures](../../tools/native_frontend/main.parts/controls.t4)
use their name suffixes plus three native cases. They test corresponding
invariants, not identical label numbers, ABI fields or diagnostic text
across compilers. Before the fix, pairs 7, 9, 10 and 11 accepted malformed
IR (`before-raw.out`): an unreachable unknown tag, a missing call argument,
an opcode truncated to an immediate and a missing binary operand.

The [emitter](../../tetra-compiler/ir/code.t4) rejects unknown tags before
byte conversion and preserves zero for patch sites. The
[stack verifier](../../tetra-compiler/opt/stack.t4) checks input counts
before crediting results and rejects negative call arity. Now all 12
positive cases pass. All 12 negative cases name the fixture, exit 1 and
emit the expected diagnostic without a signal or capture error (`controls`).
These are local M09–M10 comparisons. M08 and independent review remain open.

### Regression and recovery checks

The 12 lexer seeds, seven formatter seeds, formatter comparison, 16
properties and the 85-command source and 83-command formatter lanes
passed. Native formatting and fast preflight passed. With empty PATH,
bootstrap from the seed and recovery using the previous `67a39544…`
compiler matched the direct build (`bootstrap.log`, `restore.log`):

- Both launchers: `1a0f8765c4b93160b6ded1c79c95f6d3f54bdfedd61b5f571890a64883f442ca`.
- Verifier: `143e87a153b431959d854902e8602dac744e38ac65c39c86bab4c2dae1446451`.
- Manifest: `19525211ac511cfbfaafa12538a251164672e2bcc24851ffa250f0b9bc129b4b`.

Installed launchers and required callers did not change. This does not
establish independent clean builds, complete CI coverage or release parity.

## M06.4 / LAB-08 and W03: comment masking and lexer tables on Linux x64

Evidence: `.cache/native-comments-OYPtGuOr/`. The [frontend checks](
../../tools/native_frontend/README.md#comments-and-lexer-comparisons)
use the compiler's [mask](../../tetra-compiler/frontend/comments.t4)
and [scanner](../../tetra-compiler/frontend/quoted.t4). The production
lexer, interpolation scanner and formatter now use one bounded comment
scanner. The mask retains line endings, byte positions and original
input. It skips literal boundaries without applying strict escape rules.

The isolated driver built by both compilers has SHA-256
`1c19b9589112c30943dfbcabc2be9025b1840d71b39fb2dadbf51583c29b1679`.
The native runs used fresh private directories without Go, Git, Node,
Python or shell executables. The Go reference ran separately. The audit
checked twelve source digests, five archived files, regression directories
and ordered inputs (`candidate-audit.out`, `audit-box.out`).

### FuzzSourceCommentMask

- The Go parent and both mask table tests passed (`reference-tests.out`).
  `reference.go` used the registered vectors and table inputs from
  `compiler/frontend/syntax/source_comments_test.go` and called the Go
  mask directly. Six registrations, SHA-256
  `a92d157a7da775a2b9f85570dc2332e649049d7320d1622bd74f0b3f1b83d759`.
  No on-disk regressions were present for this target.
- `seed-final` and `compare-final` matched the complete reference streams
  (`seeds.bin`, `compare.bin`), including all input bytes, spans, masks,
  diagnostics and second passes. Of 29 comparison inputs, 22 masked
  successfully, four had open blocks and three contained invalid UTF-8.
  The [fixed checks](../../tools/native_frontend/main.parts/comment_cases.t4)
  pin the independent stream digests. The two diagnostic cases cover
  masking only, not strict parsing or file recovery.
- In four seconds `timed-final` dispatched 2,765 mutations (1,974 distinct).
  The Go readback matched all 4,526 responses, including the 1,761 second
  passes, 544 UTF-8 errors and 460 open blocks (`differential.out`,
  `readback.out`). Raw stream SHA-256:
  `40d857373af688ff6b1013e74aa2e795358d21f41a504602ee2ac951b61c8678`.
  Cases 2 and 4 reproduced the same streams from the saved inputs
  (`case2`, `replay2`, `case4`, `replay4`). This is deterministic
  byte mutation, not coverage-guided exploration.

### Lexer comparison and open differences

The 14 Go lexer parents passed. A temporary overlay (`record_test.go`,
`overlay.json`) recorded the Go lexer directly without changing the
checked-in tests. See `go-lexer.out` and the [index mapping](
../../tools/native_frontend/README.md#comments-and-lexer-comparisons).
The 115 ordered inputs include 108 rows from 13 parents and seven
additional controls. All 24,850 token records and three rejection offsets
matched after the documented kind mapping. `tokens.bin` matched
`token-final/evidence/streams.bin`, SHA-256
`3a4d2fb47b4f2309080c9b0d751f77891342a469906c88ee80cb90d5d8d2e417`.
This verifies native words and spellings, not parser keyword semantics.

Case 110 exposed a real mismatch. Inside interpolation the previous
lexer mistook the last letter of an identifier ending in r for a raw
string prefix. It rejected the input (`prior110`). The corrected lexer
checks the preceding byte and matches Go (`fixed110`, `token-final`).

The separate `TestLexArchivedFuzzCrashers` contract requires termination.
All five files terminated (`archive-final`). Two acceptance decisions
differ: Go rejects the literal backslash in `invalid_utf8.tetra` while
the native lexer emits punctuation. Only the native lexer rejects the
indentation tab in `mixed_whitespace.tetra`. These remain review items.
Do not count this run as matching lexical acceptance or retire the tests.

### Sensitivity and regression checks

All twelve deliberate failures exited unsuccessfully without completion
records. Disposable workers changed masked or surrounding bytes, omitted
or altered spans, changed a second pass, fabricated rejection, changed
diagnostic identity or moved a token (`bad-A` through `bad-H`,
`bad-tokens`). Oversize replay, a changed Go reference and an added
regression also failed (`bad-limit`, `bad-source`, `bad-inventory`).

Lexer, formatter and lowering seeds passed, as did formatter comparisons,
16 formatter properties, 24 IR controls, 12 TSIR products and the full
12,800-program sweep. The rebuilt compiler passed 85 source commands
and 83 formatter commands (`core85`, `core83-fixed`; the first formatter
setup lacked execute permission on the private raw seed). Native format
checks and fast preflight passed. Bootstrap and recovery with empty PATH
from the seed and the prior `1a0f8765…` compiler produced identical
release manifests (`bootstrap.log`, `recover.log`):

- Launchers: `ae3cc87cfff9dc15be6e0dd0b01b12f93a9512495649b2d52dd8097a260daf27`.
- Verifier: `4781335cb4e0f7ae5258efd1efa7b2966770190da09bb42758a7bc31870ea5aa`.
- Manifest: `3eabde3122e02f6760b396b2b83e27d045cfa464f9361bb6e2c1760b30de0912`.

Installed launchers and required gates are unchanged. This is local
comparison evidence, not independent review or a clean release gate.

## Flow syntax and recovery

M06.4 / LAB-08 and W03, Linux x64. Evidence: `.cache/native-flow-rIqqWvEr/`.
The [driver](../../tools/native_frontend/README.md#flow-syntax-and-recovery) now exercises
the [bounded syntax parser](../../tetra-compiler/frontend/flow_syntax.t4). It uses the
production lexer and comment mask, without import loading, type checking or execution.
The syntax tree covers a subset of Flow and brace forms. This parser does not replace
the compiler's build path. The driver runs strict file, standalone and recovering modes,
checks repeatability and caller ownership, and rejects a surviving partial declaration.
The standalone mode rejects module, import, global and capsule declarations.

### Frozen cases

The independent Go reference used the pinned syntax package and a private test overlay
(`record_test.go`, `reference-tests.out`, `ref.out`, `props-ref2.out`, `fullref.out`).
The Go fuzz parents and focused diagnostic tests passed. Native campaigns ran in fresh
private directories without Go, Git, Python, Node or shell executables. The checkout
audit verified 23 source digests and the regression and seed inventories (`audit10.out`).
All seven native `syntax.bin` streams below matched the Go projections byte for byte.

| Go parent or table | Native run prefix | Cases | Strict file rejections |
| --- | --- | ---: | ---: |
| FuzzParser | flow10-seeds-parser | 27 | 10 |
| FuzzFlowFileDiagnostics | flow10-seeds-diagnostics | 14 | 7 |
| FuzzFlowValidPrograms | flow10-seeds-valid | 2 | 0 |
| FuzzFlowIndependentErrors | flow10-seeds-errors | 7 | 7 |
| Flow and comment properties | flow10-properties-diagnostics | 33 | 22 |
| Valid reduced domain | flow10-sweep-valid | 256 | 0 |
| Error-pair reduced domain | flow10-sweep-errors | 784 | 784 |

The 50 registrations include shared inputs. They are separate from the source test gate.
Property indices 0–3 preserve raw files, 4–7 check incomplete bodies and clauses,
8–11 check encoding, order and recovery boundaries, 12–18 cover dedents and EOF,
19–24 cover expect statements, 25–27 cover comments, 28–31 cover capsules and globals.
Index 32 adds an import-only program restriction. The sweeps also check generated
declarations, nested body positions, surviving functions and both independent errors
against [separate expected values](../../tools/native_frontend/main.parts/flow_oracle.t4).

### Original mutation differences (flow10)

Go generated both ordered input streams independently. On the first 8192 mutations of
each target, every input, strict file decision and standalone decision matched
(`parser-only-flow10`, `diagnostics-only-flow10`). Both full comparisons exited 1
without a completion file (`parser-flow10`, `diagnostics-flow10`). Their observations
matched the corresponding decision runs. Classify each difference once, in order:
recovered file presence, projected tree, then diagnostics (`diff-flow10.out`,
`split-flow10.out`, `parser.projected`, `diagnostics.projected`).

| Target | Exact | File presence differs | Tree differs | Diagnostics only |
| --- | ---: | ---: | ---: | ---: |
| parser | 6169 | 95 | 24 | 1904 |
| diagnostics | 5984 | 27 | 22 | 2159 |

For example, `case parser 3` inserts a brace declaration after a match arm header.
Both parsers reject it. Go reports an unexpected colon at 9:22. The native parser
reported missing indentation at 9:1. The next comparison retains these hashes.
The projection does not test every expression or type field.

The timed campaigns (`*-timed10`, `readback10.out`) completed 1801 valid and 1829
error vectors with identical projections, including repeats. Of 3378 parser and
3377 diagnostic mutations, 837 and 911 projections differed respectively. These
overlap the fixed comparisons. Ordinal 3 and exact replay matched for all four targets.

### Controls and rebuilds

Earlier disposable workers failed for changed ownership, nondeterminism, diagnostic
order or loss, invalid subtrees, different mode results and contradictory headers.
Changed generated results, malformed vectors, an excessive line count, an invalid
sweep target and a flipped decision byte failed too. None of the 15 `bad-*` runs
published completion. The 128-LF boundary passed.

Lexer, comment, formatter and lowering checks passed (`reg10-*`), including 24 IR
controls, 12 TSIR products and 12800 generated programs. Native formatting and fast
preflight passed. Empty-PATH bootstrap and recovery with the prior compiler produced
identical manifests (`bootstrap10.log`, `recover10.log`). Both compilers built the same
driver. Installed launchers and required callers did not change.

- Driver: `4298ab7b392f55882c76c957c6d83feae8963d2fb718fbedb2d79b17905d8b3a`.
- Manifest: `3eabde3122e02f6760b396b2b83e27d045cfa464f9361bb6e2c1760b30de0912`.

## Flow comparison and recovery limits

M06.4 / LAB-08 and W03, Linux x64. Evidence: `.cache/native-recovery-9SKT1Ywz/`.
The [native syntax parser](../../tetra-compiler/frontend/flow_syntax.t4) now checks layout
before parsing the document. Splitting at presumed declaration boundaries had hidden
errors on the next header. It also changed which declarations survived recovery.
The [layout pass](../../tetra-compiler/frontend/flow_syntax.parts/layout.t4) uses the
original indentation, masked text and byte positions. The [recovery pass](
../../tetra-compiler/frontend/flow_syntax.parts/recovery.t4) removes a complete span
and retries. It records planned features separately and sorts errors by source position.

Syntax preview now separates compound assignment tokens without changing how the build
parser consumes them. The syntax parser checks lookahead errors, names, type forms,
range chains, statement boundaries and match arms. The [comparison writer](
../../tools/native_frontend/main.parts/flow_result.t4) preserves native tree order and
groups complete subtrees by the same categories as the Go reference. This is a
projection, not complete language coverage or expression tree equivalence.

### Same inputs and extended checks

The Go fuzz parents and focused property tests passed (`reference.out`). An independent
test overlay (`record_test.go`, `final-oracle.out`, `bound24.out`) generated the cases
and called Parse, ParseFile and ParseFileDiagnostics. Both original 8192-case projections
matched the previous Go files byte for byte. The driver still requires the original
digests before it checks the extended streams. The audit now pins 27 Go sources.

| Target | Original differences | Additional differences before fixes | Final exact matches |
| --- | ---: | ---: | ---: |
| parser | 2023 | 5 | 16384 |
| diagnostics | 2208 | 1 | 16384 |

The second window exposed chained calls and ranges, declaration order, raw pointer
qualifiers and match expressions. After those fixes, both isolated `compare` runs
passed. Direct byte comparisons also matched the independent input, decision and
projection streams (`parser-flowR8`, `diagnostics-flowR8`, `*.complete`, `*.full-decisions`).
Full projection SHA-256:

- Parser: `075f113c88c1219453e35be20f2ea47c87fb69a7655b6535acee5a10b91e19d2`.
- Diagnostics: `507be1937040b9a1837953c252133b74f524dcb79b70afe1cba1701fb4502420`.

All 50 registrations, 33 diagnostic properties and 1040 generated cases matched again.
The [24 additional parser cases](../../tools/native_frontend/main.parts/flow_boundaries.t4)
include both ends of the document, lookahead precedence, declaration loss, multiline
names and repeated errors. Rebuilding the complete token stream for thousands of
incomplete declarations exceeded the 3000 ms worker timeout (`probe-long`, `trial-mixed`).
The parser now reuses unaffected tokens only where deleting the span preserves layout.
Both replays passed at the original limit. All 24 projections matched Go, including
the 5461-line sequence and the mixed syntax case (`bound8`, `boundary.bin`).

The timed runs used 2000 ms for each generator and 3000 ms per raw mutation target.
Go read back every observation: 1716 valid, 1587 error, 3257 parser and 3222 diagnostic
cases with zero differences (`*-final`, `final-readback.out`). They overlap fixed inputs.
Exact replay matched all four, including ordinals 10802 and 11820 on the raw targets.
Disposable drivers changed a projection in the property table, the first mutation or
mutation 8193. All three failed at the expected check. An unsupported sweep also failed.
No `bad-*` run published completion.

### Regression checks

Native format checks, preflight and the lexer, comment, formatter and lowering regressions
passed. The compiler passed the 85-command source and 83-command formatter probes. The
native verifier ran all 48 source cases with four jobs and no cache. Its independent
`check` command passed and history returned verified (`source.out`, `checked.out`, `hist.out`,
`.cache/native-verify/1797508086321277615-2679031`).

Bootstrap from the pinned seed and recovery from the previous compiler with empty PATH
produced identical manifests (`bootstrap.log`, `recover.log`). Both compilers produced
the same final driver. The installed launchers and required callers are unchanged.

- Driver: `602ace95a914eb8c21a4c86dacfedd61a99cce45449ff3e1d26ff6443943b641`.
- Launchers: `2c64049a183994fe944b6e7afcd9ab3a7518f5a6e2dfba38e12b9689b201bb62`.
- Verifier: `9262da99a12fd938ac20e75b70f44219f89a02ae7a5a99ff74afaa94a4177963`.
- Manifest: `59bd6dc0ed60d7bdb843184a7e3d2ee9736b97bc5149d483d9f5205c8b1c02d4`.

## M06.4 / LAB-08 and W07: portable object linking

Linux x64 evidence: `.cache/native-link-o6aaYlPw/`. The
[private driver](../../tools/native_frontend/README.md#portable-x64-linking)
now covers a ninth Go fuzz entry point. The accepted toolchain and callers
are unchanged. The new [linker](../../tetra-compiler/link/objects.parts/portable.t4)
handles ordinary x64 code, anonymous writable data and deferred Windows imports.
It shares the compiler's TOBJ reader. It does not consume runtime providers.

### Reference and comparison

The [Go generator](../../compiler/link/linker/linkcore/linkcore_fuzz_test.go)
omits the profile. Even current wire version 10 returns the legacy v9 rebuild
diagnostic. Go permits any error here. Passing the three seeds alone therefore
does not demonstrate successful linking.

The private Go overlay preserved the generator and asserted this exact first
failure. It then applied the [fixture helper](../../compiler/link/linker/linkcore/linkcore_test.go)
and verified deep equality of both complete Go results before and after explicit
portable ISA annotation. It recorded the ordered wire bytes and the observable
subset of each result. The native worker projects the missing table at the header
boundary and must successfully link the paired v10 objects. The
[parent](../../tools/native_frontend/main.parts/link_oracle.t4) checks every byte
using fixed-size slots independently of the linker's placement and patch logic.
The raw stale object has no valid wire encoding.

Local references: `reference-original.go`, `record_test.go` (extension), `overlay.json`,
`go-ref2.out` and `go-expanded.out`. The Go runs passed, including all three seed
children and the 50-trial call test. The Tetra runs used a fresh private mount,
an empty search path and no Go tool. All five positive projections below matched
the corresponding Go file byte for byte. Counts overlap; they are not unique tests.

| Directory | Reference | Successful links | Expected refusals |
| --- | --- | ---: | ---: |
| seeds-link | ref0.bin | 3 | 0 |
| compare-link | ref1.bin | 1024 | 0 |
| properties-link | ref2.bin | 55 | 21 |
| explore-link-4000 | ref3.bin | 2385 | 0 |
| case-link-65535 | ref4.bin | 1 | 0 |

The [fixed hashes](../../tools/native_frontend/main.parts/link_cases.t4) cover
the first three rows. Exploration dispatched for 4000 ms and ended after
4000985656 ns. Its projection hash was
`09fb794fe9210726436435a543eb4d9a768299e443b7e792ade4df0fb292ff8b`.
The extra Go comparison used the observed count, not candidate answers.
The last input and ordinal 65535 replayed exactly (`last`, `replay`).
Refusals are separate from the positive pins: the parent checks exact stderr,
exit and empty stdout, retaining both streams. They include stricter native
controls. They are not a claim of parity for every Go diagnostic.

### Sensitivity and recovery

- `badEntry` and `badRet` replayed the two signature refusals. The private
  `damaged` driver produced a wrong reason, false success, changed entry and
  empty result. All four failed, as did an eight-byte input, selector 76, zero
  duration and ordinal 65536. None produced a completion file.
- `object.out` records the existing Python reference check for both directions
  of the T4I/TOBJ boundary with the raw seed and rebuilt compiler. This is a
  regression check, not a port of that script or a Windows execution claim.
  Absolute relocations, other sections, runtime trust, full target coverage,
  real peers and independent review remain open.
- The raw seed first rejected one extra import. Reusing the lexer's UTF-8
  check kept the bootstrap within its import limit. `bootstrap2.log` and
  `recover.log` show identical releases from the pinned seed and prior compiler.
  The rebuilt compilers also produced identical drivers. The driver audit
  checked 33 Go source pins, registrations and the regression inventory.
- Native formatting, fast preflight, previous target seeds, lexer, comments,
  formatter, diagnostics and stack controls passed. Native core and formatter
  probes passed 85 and 83 invocations. Separately, the uncached four-job run
  passed all 48 source tests. Report check passed and history returned verified
  for `.cache/native-verify/1797509440181991238-2801760`.

SHA-256:

- Driver: `251f11594d96afe4347fcc379ca43b341d6e378e245cecec1f8690b623d2ea05`.
- Launchers: `474b77386c05b9f5b8cfa7ba1f76415e9b1eaf352a4cb227e855f3002e776ae3`.
- Verifier: `ca6333e74e348f75906180ba59c8752625ee4cb0e38f6b511dfb29ac5da7a86d`.
- Manifest: `13413a92924d0e22bf86d486863461315734a4405fedbf8f711e00558f5aab83`.

## W08 actor wire

M06.4 / LAB-08, Linux x64. Local evidence: `.cache/native-actors-vupk8Q7x/`.
The [driver](../../tools/native_frontend/README.md#actor-frames-and-references)
now runs two of the eight W08 fuzz targets. The Go test binary ran all 11
ordinary [actorwire](../../compiler/actorwire) tests, both fuzz parents and
their seed children. The private observation overlay added one test and a
subsequent comparison of the timed prefixes (`reference.out`, `extension.out`).
The existing Go files are unchanged. The Tetra source audit pins all four,
the Python relay and both endpoint sources.

### Original obligations

The following stems identify the original Go tests. Numeric rows are zero-based
[fixture IDs](../../tools/native_frontend/main.parts/actor_inputs.t4). The
[workers](../../tools/native_frontend/main.parts/actor_worker.t4) also check
the broker's packet path or identity constructors. The
[parent](../../tools/native_frontend/main.parts/actor_oracle.t4) independently
checks fields, all error classes and canonical output, including the cases
where the Go fuzz harness simply returned.

| Parent after Test or Fuzz | Native case | Required observation |
| --- | --- | --- |
| ActorFrameRoundTrip | seeds frame | Empty, kinds 1–11, prefix, zero tail, ABI width |
| ActorRefIdentityRoundTrip | seeds identity | Raw 0, local, remote, unchanged uint64 |
| EncodeDecodeRoundTripSendTypedFrame | frame 0 | Every header and payload field |
| TypedMessageTagDerivesStableTypeBase | identity worker | RemoteMsg base and ordinal 7 |
| DecodeMalformedRejectsBadHeaderAndInvalidSlotLimit | frame 2–5 | Four distinct failures |
| DecodeForActorRuntimeABIV2RejectsOldWireFrame | frame 1 | One slot accepts, two reject |
| EncodeLimitRejectsFramesOutsideProtocolBounds | frame 6–7 | Too many slots, source 128 |
| MonitorFrameRoundTripAndAdmission | frame 8–18 | Three valid kinds, eight invalid rows |
| RemoteActorHandleEncoding | identity worker | Classification, parts, nodes 0 and 128 |
| ActorRefV2LocalRoundTripCarriesSlotAndGeneration | identity 0 | Local slot and generation |
| ActorRefV2RemoteRoundTripCarriesNodeEpochSlotAndGeneration | identity 1 | All remote fields |
| ActorRefV2RejectsForgedLegacyAndZeroGenerationHandles | identity 2–4 | Version and counters |
| ActorRefV2RejectsStaleGenerationAndNodeEpoch | identity 0–1 | Current and stale results |

### Comparisons

Each run used a fresh private mount, empty search directory and separate
worker processes. Both timed campaigns used a 3000 ms dispatch budget.
Counts overlap across commands. Refusals below are expected codec outcomes.

| Directory | Observations | Refusals | Independent bytes |
| --- | ---: | ---: | --- |
| seeds-frame | 12 | 1 | frame0.go |
| properties-frame | 23 | 14 | frame1.expected, two differences from frame1.go |
| compare-frame | 1024 | 768 | frame2.go |
| explore-frame-3000 | 3254 | 2442 | frame-ext1.go.bin |
| seeds-identity | 3 | 1 | identity0.go |
| properties-identity | 12 | 8 | identity1.go |
| compare-identity | 1024 | 617 | identity2.go |
| explore-identity-3000 | 3451 | 2066 | identity-ext1.go.bin |

The original [Go decoder](../../compiler/actorwire/frame.go) validates monitor
down records before copying payload words into the frame. For rejection tag 7
it sees zero instead of reason 1 or 2. The Go encoder and existing Tetra broker
accept both. The Go overlay recorded the original result unchanged in `frame1.go`
and independently checked the two frames with the encoder in `frame1.expected`.
Only rows 19 and 20 differ. This discrepancy needs review before replacement.
The original result hash is
`670824f839fbf4a4c408d40d7a1693608573c98d5857b4df31507de499837c91`.
The candidate matched the encoder-based pin
`444954c1a434ec6437be1ffc58df1e234172be958fba72d15171a4a1c8eb7926`.
Both exact inputs replayed successfully through the packet path.

The timed inputs included 3241 distinct frames and 3451 distinct identities.
The overlay generated them separately by ordinal. Native observations matched
all input and result bytes, as did ordinal 65535. The two final campaign
inputs and both maximum ordinals replayed with identical worker streams.
Private mutations that accepted a refusal, changed padding or lost a stale
generation failed. Replay rejected 7- and 9-byte identity files and a
16385-byte frame. A 16384-byte frame retained the first record in the buffer
decoder and failed exact packet admission as required. See `checks.out`.

### Distributed actor relay

[actor_packets.t4](../../testdata/selfhost/actor_packets.t4) ports the local
[Python relay](../../testdata/selfhost/actor_packets.py). The Tetra probe ran
the real sender and receiver at O3 with default and two-worker scheduling.
Both exits were zero and the twelve expected packets arrived without extras.
The original Python check passed on the same four binaries. A private copy
added observation writes only. The 33 event rows matched exactly in both
modes (`ref-trace.out`, `ref-trace-parallel.out`, `relay-serial.out`,
`relay-parallel.out`). The shared event hash is
`54abad5df35ef4a76ec124129b5d4461aaf5908b94e912a811e5a9c49e73144a`.
Swapped roles and a wrong typed tag failed before completion. The probe
supervises descendants, checks peer shutdown and closes the two transports.
This does not cover the separate authenticated broker and reconnect suite.

### Recovery and limits

The pinned seed and previous compiler produced identical releases and probe
binaries (`bootstrap-formatted.log`, `recover-formatted.log`). Native formatting,
fast preflight, the nine earlier seed sets, the linker comparison and properties,
and stack controls passed. A separate four-job uncached run passed all 48
source tests. Report verification passed and history marked
`.cache/native-verify/1797510522223879483-2844104` verified.

- Compiler: `a4656d2db4927d75a71f4787484b1b5b91cd82a9671372020a65ebad661a7e20`.
- Manifest: `f617d7cc540a5e45eefa61e591b57b4a8e15ac7637328b26222ddf7261fba743`.
- Driver: `1e91ffa1aa778cb5e649df13325ea875903c9bcf7f29e4b9df5855b4c1ef884c`.
- Relay: `63406aea4e3388320377767470c9e3989cde274ae29f38772c4a9fd67feff792`.

The case mapping and local observations are candidates for independent
review. They do not change required Go, Python or CI callers. The other
six W08 fuzz targets, scheduler work, service failures and other hosts remain open.

## W08: HTML and JSON

Local Linux x64 evidence: `.cache/native-encoding-PgNb0Ocq/`.
The [native driver](../../tools/native_frontend/README.md#html-and-json)
covers three more of the eight W08 fuzz entry points. These checks run
separately from the source registry.

### Inputs and comparisons

The [HTML](../../compiler/runtime/htmlrt/html_test.go),
[JSON string](../../compiler/runtime/jsonrt/json_test.go) and
[JSON view](../../compiler/runtime/jsonrt/view_test.go) packages passed
17 ordinary tests, three fuzz parents and their 14 registrations (`go.out`).
Private test overlays read the real runtime functions. They did not change
the packages or generate expectations from native output.

- `reference.go` SHA-256:
  `d82d876fdc7113e0fd0393e58835d43da9ade36de3e38ee699366dcce287247b`.
- `full.go` SHA-256:
  `6599cc4ea2928b2ca48f7e8b1d82f454a92653fe6bf4bb88d4c48d3d47e67ec4`.
  Use `extended-json-view.expected` from `extended2.out` for the 35 view
  properties. It supersedes the initial table: a quoting error converted
  literal Unicode escapes to invalid hex escapes. The independent
  `encoding/json.Valid` control caught this (`extended.out`).

| Go fuzz target | Seeds | Properties | Fixed mutations | Timed | Timed refusals |
| --- | ---: | ---: | ---: | ---: | ---: |
| FuzzAppendEscapedRemovesRawHTMLSpecials | 4 | 6 | 1,024 | 3,274 | 0 |
| FuzzAppendStringProducesValidJSON | 5 | 9 | 1,024 | 3,134 | 0 |
| FuzzParseValueView | 5 | 35 | 1,024 | 3,312 | 2,266 |

Each native run had a fresh directory, isolated namespaces, no checkout,
an empty executable search path and only the executable, loader, libc,
procfs and device mounts. Replays added a single read-only sample.
Each timed run requested three seconds. `compare.py` checked the exact
input and projection bytes against the Go tables, including the timed
prefix of 8,192 generated rows per target (`comparisons.out`). The 701
fixed view rejections agreed. Ordinal 65,535, its replay and a 16,384-byte
boundary input per target also matched. No comparison relies on equal
timing or equal rejection totals alone.

### Ordinary obligations and controls

- HTML checks all named escapes, UTF-8 and a byte-exact sorted fortunes
  response. The benchmark keeps its original numeric apostrophe.
- JSON strings check all control bytes, malformed UTF-8 repair, round trips,
  message and world payloads. The strict writer still refuses malformed
  input and an undersized destination remains unchanged.
- Views check borrowed and region addresses, mixed storage, Unicode pairs,
  duplicate keys after decoding, six configured limits, error resets,
  deterministic generic values, unsupported kinds, invalid number lexemes
  and all nine differential rows. The 1,001 repeated region decodes check
  address reuse. They do not independently measure heap allocation or
  establish equivalence to Go region IDs and error identity.
- Three private worker changes returned unescaped HTML, a different valid
  JSON string or a false storage count. All stopped without `complete`.
  Ordinal 65,536 also failed. The other eleven seed campaigns passed.
- The native compiler ran `json_wire`, `data` and all nine stdin vectors
  from `TestNativeJSONStream` (`streams.out`). An invocation without its
  required mode byte returned 11. The benchmark server linked with the
  documented cc, SSL and crypto options (`server-cc`); no live service ran.

### Build and recovery

The previous bootstrap driver refused the changed toolchain index.
The pinned raw seed built a new driver. An early direct build saw the old
asset index in a parent directory and correctly failed its digest check.
Keeping the backup under `before/` removed that search-path collision.
With the new driver, the pinned seed and previous local compiler produced
identical compiler, bootstrap, coordinator, manifest and probe binaries
(`bootstrap-final2.log`, `recover.log`). Native formatting, asset validation,
source audit and fast preflight passed.

- Compiler: `d99e8fde52dd78505bbaa209a7efb66fe1101d51fb8c1e7252c0513b03b0053b`.
- Manifest: `e25189e8e9d6b90027ddfb2dc9cc13423e257bc399a638ffe3d8b8ed2ae1abe0`.
- Driver: `a0ecaa54b23ebf406824663591e4c05d1ca3c9a76e1e0f4d2b85fa896d7a8218`.
- Separate source attempt `.cache/native-verify/1797511684010232249-2880439`
  passed 48/48 without caching. Report and history checks verified receipt
  `2fd1fdad9b29832a913b60478f6c689578bc8e511b1fe7a204d8b3c3d6378acd`.

The HTTP request, PostgreSQL frame and memory lifecycle fuzz targets
remain open in W08. No reference caller was retired.

## W08: HTTP and PostgreSQL

Linux x64 evidence: `.cache/native-wire-JdfUukzP/`. The
[native campaigns](../../tools/native_frontend/README.md#http-and-postgresql)
cover two more runtime fuzz entry points. The memory lifecycle target remains
open in W08. These observations do not retire Go or replace a live service check.

### Independent reference and reproduction

The focused Go run (`go.out`) passed 11 ordinary parents and both fuzz parents.
`reference_test.go` used the real `httprt.ParseRequest` and `pgrt.ReadFrame`
before the native comparison. SHA-256:
`3759fc74c9574c04111cc12cc52006ac50ec370852bd6ff348e59319d0bcf6ba`.
The reference output hash is
`4586b4496a9a81d5dba95d582d0d11c2a05616ddbcd78f577c9a1176cee8a881`.
The Tetra audit pins eight additional Go files and both registration lists.

| Go target | Seeds | Properties | Fixed mutations | Timed | Timed refusals |
| --- | ---: | ---: | ---: | ---: | ---: |
| FuzzHTTPParseRequest | 5 | 36 | 1,024 | 3,757 | 2,096 |
| FuzzReadFrameDoesNotPanic | 5 | 15 | 1,024 | 4,403 | 3,175 |

Use the `current-*` directories and `current-comparisons.out`. The driver ran
in fresh namespaces with no checkout or network peer, a cleared environment,
an empty search path, procfs, devices, loader and libc. Each timed campaign
requested four seconds. The comparator checked byte-for-byte input and result
pairs for each fixed set and the corresponding prefix of 8,192 Go rows.
Ordinal 65,535, its read-only replay and a 16,384-byte sample also matched for
both targets. Rejections include incomplete input. Corrupting consumed bytes
in either protocol, changing the server outcome or asking for ordinal 65,536
failed without a completion marker.

### HTTP decisions

The [test adapter](../../tools/native_frontend/main.parts/http_request.t4)
preserves the Go framing contract. The [server](../../lib/core/http/message.tetra)
keeps its separate production policy. An independent pass over the raw worker
streams checked input and response digests, all framing and every row of
`http.tsv` (`current-classes.out`). The fixed comparison ledger SHA-256 is
`b598c898631a57ffe4e70f848c17c5c0fe88b90432b50a75dc4e091bd31184ad`.

- Of the 1,024 fixed mutations, 48 completed only under the server parser:
  16 crossed Go's head-size bound and 32 crossed its field-count bound.
  Another 138 completed only under the reference: the server reported
  73 invalid and 65 unsupported. The timed run recorded 175 server-only
  and 497 reference-only completions. The reports retain these differences.
- Seed 2 lacks Host. Property rows 6 and 26 only establish chunked heads.
  Row 33 has a connection token list. The server sees close; the reference
  compares the entire field. Neither result was substituted for the other.
- The five ordinary `TestParseRequest*` cases in `http1_test.go` include
  explicit limits, raw query extraction and consuming both pipelined requests.
  Rows 14–29 cover the ordinary side of the framing tests. The repeated
  borrowed-span test also observes mutation through the original buffer.
  Region identity, allocation counts, a second view implementation, router
  dispatch and response ordering remain separate obligations.

### PostgreSQL boundaries and recovery

The [client](../../lib/core/postgres/client.tetra) shares the unsigned length
check between its TLS and buffered paths. The oracle independently checks
consumption at header and payload EOF, short reads, type and exact bytes.
`TestReadFrameRejectsMalformedLengths` uses a separate eight-byte limit.
The HTTP message and loopback session fixtures ran. PostgreSQL TLS, pool and
HTTPS/JSON server fixtures linked with SSL and crypto but did not run.

The pinned seed and the previous native compiler reproduced identical
compiler, coordinator, bootstrap, release manifest and driver bytes. Native
formatting, asset validation, source audit and fast preflight passed. The
preceding 14 seed campaigns plus HTML and JSON comparison and property
tables passed before adding the separate HTTP decision log.

- Compiler: `b9cb061bd3c54967ba8a599db0111c45993210ec0dbcd951c4c4756c6fb66c96`.
- Manifest: `8d066ec93861cb689e272be9b87a58e5e94ce032383b8e150fc51eff6393dbbc`.
- Driver: `cb1103a5fb562f3a9edd423420c5a13f234081053f79ef0a063c866c217210d7`.
- Separate source attempt `.cache/native-verify/1797512478770075499-2923153`
  passed 48/48 without cache. Report and history verified receipt
  `3c01540e7b06897ecd9a8866cfe10880844f40430a4e9e7c935b9cb429541a32`.

## W08: allocator lifecycle

Linux x64 evidence: `.cache/native-lifecycle-zO1za84z/`. The
[allocator campaign](../../tools/native_frontend/README.md#allocator-lifecycle)
adds the last of the eight W08 fuzz entry points. This is a bounded comparison.
It does not close the runtime wave, prove coverage or retire the reference.

### Reference

`go.out` records the two original seeds and four tests of classes, request
validation, layouts and status words. The native audit checks the registration,
regression directory and four reference files. The independent reference test
called `NewMemoryAllocatorV2`, `InitV2`, `AllocateV2`, both drop operations and
`DomainSnapshotV2`. It checked live blocks, logical bytes and zero operation
pins after each step and at completion. SHA-256:

- `reference_test.go`: `91d0b92830c0608788551c47adac16fe9a77b813e0c2fef045c97015f7ac2990`.
- `reference.out`: `d730f55c55b71abcd34ad44752c6de33ef0d1a957a6eb8232458d6eb0c4e2cdb`.

### Observations

The driver and a separate native v2 worker ran in a private mount namespace
with procfs, libc, the loader and an empty executable search path. Neither the
checkout nor a Go helper was mounted. Each call uses the runtime's actual
process binding. The adapter fills the output with nonzero words before allocation.
The worker checks addresses and tokens without recording their values.
Both the caller's model and the Go tables check the projection.

- `seeds`, `properties`, `compare`, `last` and `max` produced byte-identical
  tables to Go for the two seeds, 31 boundary cases, 1,024 generated inputs,
  ordinal 65,535 and a 16,384-byte input. The fixed comparison had 19,823
  successful allocations, 10,161 refusals, 4,716 stack pops and 15,107 final drops.
- `timed` ran 2,393 observations in a 5,200 ms admission window. All 1,076,707
  bytes matched the corresponding complete rows in the 8,192-row Go prefix.
  Table SHA-256: `f5c33c29ddb22ce3eb26c7b2e7d898d6d7e458a83b69649ac42c8d41f72422e1`.
  The recovered worker replayed the last ordinal with identical raw streams.
- The control object returned a complete frame but refused every request.
  The parent rejected it. A private worker with one leaked 17-byte allocation
  returned a complete frame and then exited 70 with `MEMRT2011`. Neither wrote
  a completion marker. Changed control bytes, wrong worker digest and 16,385-byte
  replay also failed. The changed control emitted no adapter bytes.
- Native intermediate counters are derived from confirmed operations. The
  runtime itself verifies final live and logical counters at shutdown. Root
  operation pins are not separately observable through these three ownership
  imports. Keep the Go snapshot assertion pending independent disposition.

### Build and regressions

Preflight passed. With empty PATH, the prior bootstrap built and recovered
matching releases. Both compilers produced identical driver, bridge, adapter,
control and worker binaries. SHA-256:

- Release manifest: `8d066ec93861cb689e272be9b87a58e5e94ce032383b8e150fc51eff6393dbbc`.
- Driver: `23954cc0de003b94731aa68e91818e8f4579352b166a53de21495bcd84e76148`.
- Adapter: `b3598582c95f6e9084cab3aad3f31acd10a55ab3838330c6b93c595da2aba12d`.
- Worker: `48b853ab7849542989733bbcacbfc480ad522da0fe0442bdf649274214fc2589`.
- Refusal worker: `fd4c6365706a5b07291f5ea6b5f914bf719ec238b860c586629e1dc6725c53b1`.

All 16 preceding seed campaigns passed. The separate uncached source attempt
`.cache/native-verify/1797513512039768594-2983805` passed 48/48. Report and
history verified receipt
`6dd946e6d51c5de935ac2394402108bd67c69539b62d9f14cdf23e3b8c08cede`.

## W10: strict JSON

Linux x64 evidence: `.cache/native-strict-DCZBeRHD/`. The
[native campaigns](../../tools/native_frontend/README.md#strict-json)
exercise both strict JSON fuzz registrations. These are separate from the
runtime JSON view checks. Go remains the reference for the internal package.

### Independent reference

`go.out` records four scan tests, both fuzz parents, their 16 seeds and
`regression-valid`. The scan tests include the 30,000 and 5,000 round loops.
The private reference used byte-identical copies of the four audited Go sources.
It checked the exact Go errors against the original token walk for each of the
six profiles. It compared `DecodeExtensible` with `encoding/json` for accepted
documents. Expected typed values come from `json.Unmarshal`. The serialized
tables preserve the input bytes, decoded UTF-8, sorted keys and all binary64 bits.

- `baseline/reference_test.go`: `b8346db4620d419e53d55de69f48e522e399eadd2e188a2843049e8132238fa8`.
- `gold.out`: `1453588847be6a2b0bc72ac90d99483e2289d72c3ad3af88468bde07cd4f1ec2`.

### Native comparisons

Each worker ran from a private mount namespace with no source tree or Go tools.
The scanner checks unescaped keys and raw lengths. The fallback checks decoded
keys and lengths. An independent iterative parser in the parent checks both
decisions. The worker converts decimal numbers with the library. The parent
uses the formatter's integer arithmetic to compare the original lexeme to the
exact rounding boundaries, including ties, overflow and signed underflow.

- `strict-json`: seven seeds, 88 properties and 1,024 comparison rows matched
  Go byte for byte. Controls cover the first byte past 1 MiB, the decoded string,
  collection and value limits, a decoded regression, and a nonzero digit more
  than 800 decimal places beyond a rounding tie.
- `json-scan`: nine seeds, 71 properties and 1,024 comparison rows matched.
  The deepest complete input is 8,192 nested empty arrays. The 400-byte
  profile distinguishes direct fast scanning from the byte check in validation.
- Both 4,500 ms explorations matched complete rows of independent 4,096-input
  prefixes. Strict decode: 1,621 rows, including 28 overflows. Scan: 1,702 rows,
  including 92 default-profile documents accepted only after fallback.
  Each ordinal 65,535 matched its Go table and replayed with identical raw
  streams under the recovered build.
- Timed strict table: `863963e333611eeb5f034a69920aded49b22b44e846a9342d315f1a7dcc41feb`.
- Timed scan table: `5490219c22d6a3e28047ed857e61293e8248cb53b2936289fd8e698694a29af6`.

Private workers with an inverted scan decision or a one-bit change to a typed
number failed on the first affected input. Neither campaign wrote a completion
marker. The audit refused a new regression. Replay refused 1,048,578 bytes.
Preflight and the preceding 17 seed campaigns passed. The shared JSON view
also passed 35 properties, 1,024 comparisons and 1,091 timed observations.

### Reproduction and limits

The previous bootstrap built `current` and recovered `restored` with empty PATH.
The manifests and both rebuilt campaign drivers matched byte for byte.

- Release manifest: `8d066ec93861cb689e272be9b87a58e5e94ce032383b8e150fc51eff6393dbbc`.
- Driver: `a6d2df5f1375aae915915725347a7b8d40d1df64f1410daa1391d293e0af931e`.
- Separate uncached source attempt `.cache/native-verify/1797514569072644144-3028442`:
  48/48 passed. Report and history verified receipt
  `fe4679acd27d26d94ec4ce126f7ab794996021a1674c829e8257941cd0a322bb`.

Native scan comparisons cover acceptance decisions within 16 KiB, not Go error
strings, arbitrary streams or the Go randomized test loops. The typed campaign
exercises the original 1 MiB validation budget. Keep the original callers pending
review of these limits, diagnostic parity and package coverage.

## W10: ordered JSON and TOON v3.3 encoding

Linux x64 evidence: `.cache/native-ordered-UoG3YxMK/`. The
[ordered campaign](../../tools/native_frontend/README.md#ordered-json-and-toon-encoding)
adds `FuzzOrderedJSONParser` and checks both compact JSON and TOON. It keeps the
existing CLI report path. The general decoder and `FuzzConvertTOONToJSON` remain
open. No Go caller was replaced.

### Reference and cases

`go.out` records the two original fuzz parents, both on-disk regressions and
nine named tests, including all four upstream fixture groups. The independent
reference used the audited Go sources to parse ordered JSON, serialize it,
check validity and convert the original bytes to default TOON. SHA-256:

- `baseline/reference_test.go`: `5055f6a6c344a4bc74735c44368a69c488dacf7f54e3d78d8153257aa9fdce87`.
- `reference.out`: `e532a55e48ba9283007cbf09662a8704b49d375653d21c92e0918ac7dc58ad37`.

The native audit checked all nine pinned v3.3 encode fixture files. It compared
118 default and 35 option results to their original expected strings, including
tab and pipe separators, indentation, collisions and bounded key folding.
This is independent of the generated fuzz tables. The audit rejected a changed
expected string. A private build forced to use comma for every fixture failed
on the first tab-delimited array.

### Isolated observations

With an empty executable search path and no checkout or Go tools mounted,
the five seeds, 67 properties, 1,024 comparison rows and ordinal 65,535 matched
their complete reference tables byte for byte. The properties include the
original number-order regression, depth 255–258, invalid Unicode, a 16,382-digit
exponent and a 15,714-byte input with a 3,989,829-byte framed response.

The 5,000 ms exploration completed 1,767 rows, including 846 acceptances.
All 1,664,496 bytes matched the corresponding complete rows in the independent
4,096-input prefix. Table SHA-256:
`fe23c62efb8665e6c1fc15c31552c7e56dbf560af663fedadf73b5f70a79799c`.
The recovered driver replayed the last ordinal with identical raw streams.
Private workers that changed a numeric digit or a key failed at the first
affected seed and wrote no completion marker.

The parser retains member order separately from the duplicate-key index.
The parent validates decimal normalization without using the worker's renderer.
Arbitrary TOON observations check framing and UTF-8. Bytewise TOON parity is
established only for the compared inputs. The worker accepts at most 16 KiB,
not the Go package's full 64 MiB input range. Larger profiles, decoder options,
error details, host normalization and the remaining package tests need coverage.

### Builds and regressions

Preflight passed. The previous native bootstrap built and recovered identical
release manifests with empty PATH. Both compilers produced identical campaign
drivers, allocator adapters and allocator workers. SHA-256:

- Compiler: `b9857e7f4372e260e4c8133570223c4c0cf5904c31fcc5d3fdb8dd45e8371d1a`.
- Bootstrap: `f656676d7eb8776526bfb950cb32b2ac35f84999d9f9a1e3fdcbc14e1188fdba`.
- Manifest: `87853a60acad11257d9a038864288fa21d46744317ebc8b2a23d6a27b8c501a7`.
- Driver: `818f9dbe9d1244fbcf73ff38d9ed4755771056f52ee6d0d25a0fa6630b23936c`.
- Memory worker: `997dba153e62cc62b6a1ea1db53fce03d79a809b48b57a7b9bbeb09a133f649e`.

All 19 previous seed campaigns passed. Both strict JSON targets and HTTP
also passed the property and comparison tables. The separate uncached source
attempt `.cache/native-verify/1797515370270592448-3058463` passed 48/48.
The report and history verified receipt
`63891c2fb50b91d712c7c5b2b64530cd68c0997c99659366e87eb3a5eee9c974`.
On a private copy of the source image, the old and new CLI TOON inventories
were identical. The offline validator accepted the new TOON inventory and
48-case report.

## W10 / M06: TOON v3.3 decoding on Linux x64

The [TOON campaign](../../tools/native_frontend/README.md#toon-decoding-and-conversion)
exercises `FuzzConvertTOONToJSON`. This brings bounded coverage to 21 of 24
registered Go fuzz targets, including all four W10 targets. It does not
retire the reference suite. Local comparison data: `.cache/native-toon-LPN3T7nj/`.

### Independent expectations

The focused Go decoder, fixture, limit and fuzz checks passed, including
the on-disk root array and the separate 18-case options test. The private
Go reference used the original decoder with depth 32 and array and key
limits of 1,024. It checked successful conversions with `json.Valid` and
the default Go encoder. Each row contains a length-prefixed input and
response. A refusal includes the original error code. A success includes
the exact ordered JSON and re-encoded TOON. SHA-256:

- `baseline/reference_test.go`: `02118073699de786c147a54e8c186580e9b8465d78e8af29d6d9c59e166dc1a5`.
- `codes.out`: `61b329c1ddab7daef3175c71f55c049cf1933980e8ab7180468437800f0adf28`.
- `final-audit.out`: `ac8d1aa8e4dab96f6611a5ebd2dfe1b7746347aa42b0da331b2fe8a6285696e9`.

The native audit checked all 236 cases from 13 pinned decode files:
218 default-group cases and 18 explicit indent or path cases. The total
includes 38 expected refusals. The independent JSON walker checked the
other values against their fixture expectations. All 153 encode cases and
34 additional limit and mode checks passed. A modified fixture failed its pin.

### Isolated comparisons

The native processes ran without a checkout or Go tools. The five seeds,
85 properties, 1,024 comparison rows and ordinal 65,535 matched their
independent reference bytes. The properties include the original root-array
regression, key and depth limits, a 16 KiB scalar and a 1,024-row table.
The five-second campaign completed 1,787 rows with 925 refusals. All
139,528 bytes matched the corresponding rows of the 8,192-input Go table.
The timed table SHA-256 was
`59f597daf8307aee26218478fc9d4261bbaeb143daefdc4236e610970465a28b`.
The private evidence check reconciled every raw stream, trace, decision,
input and payload digest with its receipt. The recovered driver replayed
ordinal 65,535 with identical streams. Workers that returned the wrong
error code or malformed JSON failed without publishing completion.

The [decoder](../../tetra-compiler/driver/toon_decode.t4) is bounded to
16 KiB inputs. The worker stops on workspace exhaustion, including more
than 1 MiB of expanded JSON or 8,192 JSON values. General 64 MiB profiles,
unlimited options, full diagnostic locations and messages, host normalization
and remaining package obligations are open. Arbitrary replay alone does not
establish equivalence.

### Builds and regressions

Preflight passed. Build and recovery with empty PATH produced identical
release manifests and driver binaries. The compiler and manifest digests
were unchanged from the ordered JSON run. The driver SHA-256 was
`0db78bfb4993c240123907e568fe014f67e957772a804fbd3b1b490ca07aa445`.
All 20 earlier seed campaigns passed. Both strict targets and ordered
JSON also passed their properties and 1,024-row comparisons.
The separate uncached source run `.cache/native-verify/1797516405716542307-3095605`
passed 48/48. Report validation and history verified receipt
`91c6274832bc4ee36d8e071fd5a0ac1060b87d3161daa2d59894e6c1bb53fb10`.

## W02 / M06: Capsule parsing and scope checks on Linux x64

The [Capsule campaign](../../tools/native_frontend/README.md#capsule-parsing)
brings bounded comparisons to 22 of 24 registered Go fuzz targets. The
[scope probe](native_core.md#capsule-scopes) runs separately from fuzzing
and the 48 source tests. Neither comparison retires the reference.
Local evidence: `.cache/native-capsule-Nf42aYt7/`.

### Independent expectations

The original `FuzzParseCapsuleDoesNotPanic` passed all four seeds. A private
Go test overlay called the CLI's original `parseCapsule` on a fresh file for
each input. It checked the path and schema and recorded diagnostics and the
decision or sorted contents of all 13 field groups. The native audit checked
78 Go pins and refused a changed registration. SHA-256:

- Go overlay: `a50fb0fa330a81993f4b3cbcff0824a7943639b08faa04b56c5b6a6e99898ab9`.
- Reference log: `4a34cf90568f86a5300b2fcc341e19e9c4d488791b63fd90826abbe82372d062`.
- Audit: `877455e1ddaa2ab3c7f1e4fc4eb9f2a8f5e8f2accf16f1b3d0a48c91d61fe3eb`.
- Seed inventory: `c2185ab4573be3b342a0ca3cdd51957132a96e53df91caad3ce3819743c3c567`.

The native parser now handles literal names, quoted fields and malformed
UTF-8 in quoted text, dependency shorthand, service pins and native lists.
It rejects duplicate permission declarations after effects. The fetched
package check accepted a plain project and refused both empty and nonempty
native library declarations. Parsing does not authorize native build steps.

### Isolated comparisons

All four seed rows, 101 properties, 1,024 comparison rows and ordinal
65,535 matched the Go projections. The recovered driver replayed the last
ordinal with identical streams. Five seconds of exploration completed
3,139 rows (903 accepted, 2,236 refused). All matched the corresponding
rows in the independent 4,096-input table, SHA-256
`4eba31b432dced5a557387dd69763ff70d6dab92fb45a5486199fa01bbee1fce`.
The native 3,139-row prefix had SHA-256
`52a15ceecf9ca3638e667a08d02c9bb1a36e4c2be45a635c78ef1180559c94cf`.
Eight initial differences involving literal quotes or invalid UTF-8 now
have fixed regression inputs. The private verifier checked file bytes,
streams, status, projections and receipt digests. Workers that reported
a read failure or changed the projected name failed without completion.

Of 12 separate probes, four still differ. Go accepts an empty ID suffix,
parent-relative source or entry paths and repeated entry fields. Native
`controls capsule` checked the four stricter refusals. These differences
need review. The bounded comparison does not cover arbitrary diagnostics,
all manifest versions or execution of dependency and service graphs.

### Project scopes

The original Node suite passed. A separate call trace matched the isolated
native run on 128 commands, including 107 refusals. The comparison checked
arguments, status, signal, stdout and stderr with scratch roots normalized,
and 28 final files including the parsed lock. It did not establish identical
environments. The probe recorded 40 manifest revisions. It checks ownership,
symlinks, transitive permissions, normalized addresses, resolver checks and
metadata without network access.

The raw seed needs its own catalog. Missing or current catalogs failed at
call 119 in the initial setup. The probe now verifies the seed and six
provider inputs from `fa82e37fb6f6a58db3ab1f3f64e8d28dc3ee8398` before
starting. Substituting the current standard index then failed at call zero.
Seed SHA-256: `d17f68695f72613b940b9185b79fee0b4ddc2807b06aef759c44d48f1e936975`.

### Builds and regressions

The initial build hit the seed's import limit. Removing four unused imports
kept the limit intact. Preflight passed. Build and recovery with empty PATH
produced identical manifests, compilers, campaign drivers and probes. SHA-256:

- Compiler: `1604493eed0f5f1a0861402e8f0c0dc2b39fd0709a21fe6958bcddaca22cafa5`.
- Bootstrap: `f656676d7eb8776526bfb950cb32b2ac35f84999d9f9a1e3fdcbc14e1188fdba`.
- Manifest: `7b59c31c2cc2e0850547d7212a449d854c856e5803039722f2ed7d699ad42a95`.
- Driver: `9a13323e273fcbe4f7d0b7fbb77b994256c2aa08917630d7bbf3ff35c0d288e4`.
- Scope probe: `dc701cd1e55ea9fb609fae5d699458c1a844dfb363e268a2305b48b4a318fa73`.

All 21 earlier seed campaigns, 83 formatter calls, 85 native core calls
and the history checks passed. Uncached source attempt
`.cache/native-verify/1797517791205197203-3206654` passed 48/48.
Report validation and history verified receipt
`37ba6275e5bac0b04fed59f8471ff5f27ed1d7b8773e2aebd508c5b85fa7fba4`.

## W02 / M06: broker certificate metadata on Linux x64

The [offline campaign](../../tools/native_frontend/README.md#broker-certificate-metadata)
brings the bounded count to 23/24. Evidence: `.cache/native-parity-1217m6/`.
The original Go test passed all four seeds. The private overlay
`broker/reference_test.go` independently generated inputs and called
`clientNodeID` and `verifyPeer` without a chain. SHA-256:

- Overlay: `a0680d876588e9def52d19937b3067a141cd739064176dc4fd1fe8e922316a3a`.
- Driver: `995686f823e12460d7d91f5448114b57f6545350aa703b9b637196b51b99eec9`.
- Unit worker: `82de0dd5e0c61f8fc054ddffccc89b724c8431d3ec305ba59088bbbf1d7b0fc9`.
- Audit: `99b343b9e6644c436250bc06f4692833663aed314aee3d78afaff54da07617e2`.

With empty PATH, the four seeds, 272 properties, 1,024 comparisons and
ordinal 65,535 matched. Five seconds produced 2,282 rows, 1,583 refused.
`check.py broker` verified the raw streams, hashes, statuses and exact
prefix of the independent 8,192-row table. Native prefix SHA-256:
`e1e5ada08a1c53d51a7c0c15b8c5087e3cdfe4766cefb3fff5607168dd323251`.
An incorrect worker digest and a worker returning a nonzero peer ID both
failed. The worker uses the original identity reader on in-memory X.509
metadata and tests the empty-chain guard separately. It does not establish
transport, multi-name, chain or revocation parity.

## W12 / M06: bounded manifest validation on Linux x64

The [manifest campaign](../../tools/native_frontend/README.md#manifest-shape)
brings the bounded count to 24/24. Evidence: `.cache/native-parity-1217m6/`.
The original four seeds, three negative properties and size control passed
offline. The independent overlay called the original size guard and
`validateManifest`, retaining raw diagnostics and inputs in `manifest/*.tsv`.
It generated all table digests before the corresponding native runs. SHA-256:

- Overlay: `3ecd21522e7713d65686368075393c5ebaec214187ac9b6c825b0440298e7deb`.
- Driver: `9083ff127ed35b3153207fbffdd5b9e1a6d956a061b97dec02e2094744652b3a`.
- Audit: `8dc3760d815a03c4756077e359fe0e8eba224d501c9c96e59cbc81cd332f8c5c`.
- Go exploration: `537bf273632faa66ee79934ee45c03ffc75843c9a8db6fc9183fbf62b6685565`.

The first five-second run matched 1,727 rows but failed coverage: the
first missing-version mutation was ordinal 2,820. The revised generator
includes explicit version and complete target shapes. The final worker
matched four seeds, 40 properties (39 refusals and one 513-byte skip),
1,024 comparisons and ordinal 65,535. Five seconds reached all 16 stages
in 1,684 rows without skips. `check.py manifest` verified the traces,
streams, statuses and exact prefix of 8,192 Go rows. Prefix SHA-256:
`e35a161eb1ca6a29c03c7c56f20b69af35081c8ba70f34210acb0b0acdcb41fe`.

A 511-byte mutant failed on the 512-byte property. Neither it nor the
incomplete exploration produced a completion marker. The final driver
audited 24 registrations and replayed the broker, allocator and Capsule
seeds with empty PATH. The broker and allocator share the sealed worker
loader. No production validator changed. The bounded reader checks shape
through the first target, groups format failures and stops at inventory.
It does not verify the release schema or establish full diagnostic parity.

## M05 / STATE-04, 06–07, 10 and 12: tied endpoints and runtime assets

Linux x64 evidence: `.cache/native-parity-1217m6/`. The earlier coordinator
replayed four observations despite a fifth directory tied with the first
endpoint but ordered before it by PID (`bisect0/run.err`). It could similarly
miss an archive entry tied with an endpoint. The coordinator now uses
timestamps alone for chronological comparisons, including proof links and
baseline selection. It still uses complete IDs for identity and listing.

- `bisect1` refused ties outside both ends, in the active store and archive,
  before accepting the original four observations and confirming the boundary.
  The missing, reversed, nonmonotonic, mixed, incompatible and damaged history
  controls passed. No existing user records were changed.
- In `assets2`, jobs 1 without cache and jobs 4 with cache each ran the
  three-case fixture. The initial expectation of a skip was incorrect:
  native file reads are opaque. With identical bytes the two cases sharing
  that file ran and only the independent case was reused. Changing the middle
  byte of the asset selected all three and failed only ordinal 2. Fresh full
  runs matched the selected results, compiler, source, registry, inventory,
  graph and dependency digests. Restoring the live file before search did not
  hide the failure. All four replay receipts were retained in each profile.
- Empty PATH, same compiler as the Capsule comparison. SHA-256:
  prior verifier `ecb9e3558615cf5c110ca79f80123ce5788758b7d0670a74649b74b567800051`,
  revised verifier `444cca9c8ff67bb6417d141e8f2ddbe283c7afece67307147b2d5dc9c3706dca`,
  interval harness `0ff9e63ef720e76c8b732cbac914224574a49833039188015d8892d6aac9b3a4`,
  asset harness `9eb433ee20873d87cc89858aa7797bb73e0b0adefab9025d8e835f63a99a18e0`.
  These results cover one declared asset. They do not seal arbitrary file reads.

## BASE-06: selector projections

At `defabda23b75943a89a85af4371a814c615621ba` plus working changes,
the repository selector and independent syntax walk agreed on the
[casebook](native_casebook.md) populations. Local tables, context tags,
quoted subtest hints, reference overlay and independent checker are in
`.tetra/native-baselines/20261217-roster/`. This private copy is outside
the cache. Logs and controls: `.cache/native-parity-1217m6/roster/`.

The reference used Go 1.26.5, nodwarf5 and no cgo. It changed GOOS and
GOARCH only, retaining host tool tags. In LX, LA, DX, DA and WX order
the counts were 15,457, 14,665, 14,335, 14,331 and 14,333. The union
has 15,458 unique IDs in 463 packages, including the Windows-only platform
probe. LX has 2,749 registering files and 13,095 separate subtest hints.
The syntax pass also located 23 tagged tests, 20 benchmarks and five
setup hooks. These 48 declarations are outside the union.

The [Tetra reader](../../tools/native_baseline/README.md#reconcile-the-five-selector-projections)
matched all 15,506 independent rows with empty PATH, both with and without
checking the original 2,857 source files. Removing, duplicating or relocating
the Windows-only case failed with empty stdout. SHA-256:

- Selector and workspace input list:
  `8f49b56f079c318b24ba26dc1b6cb46c365c8f793e4a52061e53cb13625a2f05`.
- Reference overlay: `78bd8f829dbd7f23c8847ff2dd99accf6740e2da03b1221641750f231c582d50`.
- Independent checker: `53e58c5b10a88cb0e9ad1c4aaed5001f6a13723448b2637b4ae9a6d0bd05d737`.
- Native reader: `42d846521bf8ae7109d90d5637355e1becf03ac7b4987b0debed080eee298cc9`.
- Register: `6f2720b8a3a92a25a01405298856516e6e5e9aac826c8d7ae93b7b668e976d01`.

These are projections, not binary rosters or evidence of host execution.
The reader checks the existing register, not additions or subtest hints.
The capture still needs Go. No reference has been retired.

## M04.2: reproduce one declared generated input on Linux x64

The [opt-in check](../../tools/native_verify/README.md#check-a-standalone-generator)
uses a caller-supplied compiler and standalone Tetra source. It matches both
against a complete passing image. Neither a history read nor an ordinary
run launches a recorded generator. This checks reproducibility, not who
created the file. Only use trusted programs. The private directories do
not isolate access to the host.

Evidence under `.cache/native-parity-1217m6/gen-final/`, empty PATH:

- Source `1797520718636606388-3393567`, generation `1797520722102586223-3393626`.
  Both clean runs exited zero with empty stderr and matched the frozen
  56 bytes. SHA-256:
  generator `64ad6c77c862d2f8849faff247115c3e6bbdd89e769a340933ea96409771561c`,
  output `4165324b81b7efe13cbe7cd2bf9c70fa344289fe5523471d9ee7babda5d2dfd8`,
  receipt `997fa337a2b2388f19aa8d93bed912c3806b83eabfae9d2de05d1a1050a7a512`.
- Refused a different path, changed generator bytes, two generators, stale
  output that still passed its own test, and correct output followed by exit 7.
  Neither failed execution published a receipt. The initial image recheck
  duplicated source index entries. Reusing the verified index fixed it.
- Harness `7c268a8611006114c8322a1781a321f74715a195d585addff0e05046d64975c4`,
  verifier `a1480dcfeda65f7ddd27aa98b003e4cb0a5c4104797b413da36dce77a9471f37`.
  The source gate and separate asset profiles also passed (`gate-final`
  and `profiles-final`). All 18 profile receipts matched their reports.
  These are focused scenarios, not a run of the full clean suite.

## DEV-01/02 and W01: rebuild after the generation change

`preflight-final.log` passed. From `.cache/native-parity-1217m6/`,
use the bootstrap in `C` to build `D`, then the one in `D` to build `E`.
Use the bootstrap in `E` to recover `F` from `D/t` with the digest below.
All three ran from the checkout with empty PATH into separate new directories.
The logs are `D.log`, `E.log` and `F.log`. All five files matched by SHA-256:

- `tetra` and `t`: `1604493eed0f5f1a0861402e8f0c0dc2b39fd0709a21fe6958bcddaca22cafa5`
- `verify`: `a1480dcfeda65f7ddd27aa98b003e4cb0a5c4104797b413da36dce77a9471f37`
- `bootstrap`: `f656676d7eb8776526bfb950cb32b2ac35f84999d9f9a1e3fdcbc14e1188fdba`
- `release.sha256`: `248001d4334e4fb631cd7bce906a1838cb5bdfe977bc77a3d933ce5fa7779948`

With the recovered pair, `source-gate` passed 48/48 with four jobs and
no cache. Its stdout matched the saved report exactly. Both `check-source`
and `history` passed on `.cache/native-verify/1797521005046053281-3399484`
(logs in `verifier/`). Receipt SHA-256:
`7b1c995f0ca986afe2c95e29f957359ba5b18a48602f432c1170492addfb7ca9`.
These chained local builds do not prove independent clean-host recovery.

## W03 / M09–M10: generated Flow children and COMP-10 controls

Linux x64 evidence: `.cache/native-parity-1217m6/flow/`. No required caller changed.
The [register check](../../tools/native_baseline/README.md#reconcile-the-five-selector-projections)
matched all 15,506 rows with live source checks. Three submitted ledgers removed
one zero-mask row each: TestCompilerGateCLIEntry, BenchmarkBuildCopyBlockerReport
or the test-build-replay TestMain. Each failed with empty stdout. The 15,458
projected parents alone cannot detect these omissions. Reader SHA-256:
`92fe53c330ebc2f812e08d2d9708b667b9be7f8dd98b58f9ea69452239dddbb0`.

The [Flow parent](../../tools/native_pilot/README.md#generated-flow-children)
has no Linux x64 selector hints. Its Go run registered and passed three
children in order (`go.log`). The [generator and helper](
../../compiler/tests/frontend/format_test.go#L1742) hash to
`d0c7ebd9b1dbd3c18704c8e056dd765fbc0eb3a62c3bb5467f4a551efca977e1`
as one file. The pinned specification hash is
`69a9fc56ea13884d36d4144a5dff5cbf27e05716f582f86437301d1e1bde4df8`.
The expected rows came from those snippets and Go results before the native run.

- Initially, all three strict parses failed despite successful formatting
  (`compare/`). The bounded parser now handles method declarations,
  implementations, ownership markers, throwing functions, optional bindings,
  catch arms and single-return closures. It is separate from the build parser.
- The final [driver](../../tools/native_pilot/flow/main.t4) passed all three
  inputs with empty PATH. All formatted bytes matched the inputs and reparsed.
  The eleven faulty inputs failed for the expected reasons and positions
  (`go-negative.log`, `compare4/run.err`). Removing child 2 failed before
  executing any example (`missing/`). SHA-256:
  driver `17aad4a6ebb051f0ca61434d2b9dc0338f3e55fc19673a4dbf87e8ea0b33d469`,
  result `c2a0ff837f0954203511267ff1548b0a6b8305e25f05b0ba52c6ec278ea56d53`.
- The first syntax projections omitted Vec2.draw and a synthetic closure.
  Go includes both in file.Funcs. After the correction, all three replay
  files matched the independent Go frames exactly (`snippet1.bin` through
  `snippet3.bin` versus `final/s1` through `final/s3`). This check covers
  the reference projection, not complete expression trees.
- In `final/`, the frontend driver
  `16d42dc52554dc2df31656cf34c88cdae6884e0801b8c90173bc8d7f64e7bd45`
  passed the audit, 50 seeds, 57 properties and 1,040 generated cases.
  The two 16,384-case comparisons matched the full projection hashes under
  [Flow comparison and recovery limits](#flow-comparison-and-recovery-limits).
  Formatting and preflight passed. Bootstrap from the updated source snapshot
  produced the same four binaries and manifest as F (`../G.log`).

This maps one generated parent. It does not enumerate all generated children,
prove execution of other parents or authorize any retirement.

## W01 / M08.1: six actions and fixture rollback (CI-01/08)

Linux x64 evidence: `.cache/native-parity-1217m6/w01/`. The
[Tetra comparison](native_w01.md#compare-six-actions-and-return-to-the-previous-coordinator)
drives both coordinators directly. Only the optional comparisons use Go.
The compiler and coordinator match G. SHA-256:

- Go Verify: `08560fd5ec9306574743dc75604c5c19f10a4be87ad30a2d72f40199311a1f81`.
- Driver: `a4f224517ec990f85661a06f506ac1d4270af4518ad377ce492f533b66f3b65b`.
- Two jobs without cache, `trial4/run.err`:
  `a1bdca199479fc614df6efc03c11be48eb82abf69dbb02abae8e4bc1e390a2be`.
- Four jobs with cache, `trial5/run.err`:
  `0df5af73fb39df509494b2e14d71ab78d8e03cd9af9822102bbf61de6b1b4c43`.

Each comparison recorded 26 invocations, separate working directories and
stores, and identical read-only fixture bytes before and after each command.
The original comparison confused the registry total with the selected count.
The corrected check requires both. Runs matched the expected two repeated
passes, unchanged refusal, dependent-only pass and dependent failure. Both
coordinators killed the line 3 boolean change, reproduced pass and failure,
bounded the transition at the same input and shrank 99 to the same bytes for 7.
History checks kept native skips and probes separate from original observations.

Returning to Go on the final input preserved both IDs and the failing exit.
The two native history streams before and after rollback matched byte for byte.
Each damaged-image replay returned 2 and no stdout. In `drift/`, two passing
baselines had identical inventories but jobs 1 versus 2. The driver rejected
the comparison with no success output. All four Go tests ran without skips
(`go.log`). The native-only `workflow` passed without a reference in `normal/`.

These are fixture comparisons, not a launcher or CI switch. The Go reference
still sets its own child PATH. No claim of isolated Go-free CI follows.

## M07 / SPEED-15–16: runner count pressure

Linux x64 evidence: `.cache/native-parity-1217m6/pressure/`. The
[pressure fixture](../../testdata/selfhost/native_history.parts/eviction.t4)
uses a new private directory. It creates one real runner and 8,192 empty
read-only entries with distinct valid key shapes. It never fills the disk
or treats a placeholder as a passing test.

- At 8,193 entries, publication stopped before any eviction. Moving a single
  placeholder outside the key space restored the supported count. An open
  reader protected the only eligible runner. Closing it allowed publication
  after exactly one removal of 424 logical bytes.
- A cache hit, a reserve above free space and a second hit all ran the selected
  test. All 8,191 remaining placeholders retained their permissions and size.
  The unrelated file remained. The ordinary eviction scenario also passed,
  including short publication and racing writers.
- The clean input list now includes the W01 comparison module. The Python
  staging step copied 1,798 non-executable files. The harness built from those
  files with empty PATH. This does not exercise the full clean suite.
  Driver SHA-256: `42aa803682b0d9e90cb18fbb78ae627d807ce46300d7b82fbb92d51401061862`.
  Pressure log: `b1b5fdd3e8e1a643348535caa2f9272caa802f7417d27e107bb94ea70ec59cbe`.
  Eviction log: `32a5e79b33598072499397b881504c250a54c92d920f01824502b3677d60057c`.

## DEV-01/02, END-01/03/06 pilot: independent input copies on Linux x64

Evidence: `.cache/native-parity-1217m6/{coldA,coldB,rescue}/`. Fast preflight
passed (`pressure/preflight.log`). Each cold root started with separate
copies of 892 files from G's `source.sha256`, checked against the live tree.
No Go files, old compiler, coordinator or build cache were copied. The
[first driver procedure](../../tools/native_bootstrap/README.md#first-driver)
used Python for file staging, SHA-256 checks and initial gzip decoding.
Both seeds built their own driver with empty PATH. Each driver independently
rechecked and decoded its seed. Each run had fresh cache and temporary paths.

- Input manifest: `8401d28dad8bd8db4a16d57e46123c80f893f774031e0d3a5a1dd226d0421b4b`.
- Seed-built drivers: `4ceeba54b718b6528ae3929244b9b5fc42d9f7414ad303fb37330904645efab7`.
- Both `stages.sha256`: `5aa262fa281a726bbd7d0e046021674f1139e19854cd0e941478050d964414be`.
- Recovery omitted both seed inputs. With B's bootstrap a truncated 1 MiB
  copy of A's compiler failed its approved digest before publication
  (`damaged.log`). Using the same destination and correct prior binary
  succeeded (`recover.log`). The second, third and direct compiler images
  matched across all three builds, as did the five release files from G.
  The recovered compiler passed `doctor` using its bundled standard library.

Each release ran `source-gate --compiler ../release/tetra --jobs 4` in its
own `suite/` with no test cache. Input copies came from `pressure/stage`.
All 48 cases passed in each run. Ordered files, indices, names, function
names, statuses, registry, inventory, sources, graph and dependency hashes
matched the prior working-tree observation. Raw stdout matched each retained
report and its receipt hash. The recovered history reader returned verified.

- A: `1797523258976545399-3512533`,
  `ed2039c617341ae1091d8db76386479d8af07f4c4bfc36b5a23b9a8a4bf1b066`.
- B: `1797523269362021191-3512788`,
  `00588630932cc8db438fea688ccea1dcb8d71bb22052bb16dc50a39e52eed28b`.
- Recovery: `1797523280608344433-3513091`,
  `1760f9ee164b9eaff77010e5f8fe161184bde4069de6a983b09f93f049294394`.

These are separate builds on one host. They did not hide the parent checkout
or absolute host tools. They do not prove full verification, installed-package
recovery, independent process tracing or a second host.

## DEV-01/02/04, END-01/03/04/06: isolated Tetra build and recovery comparison

Linux x64, 2026-12-17. [Reproduction](../../tools/native_bootstrap/README.md#isolated-comparison).
Evidence: `.cache/native-proof-1217iso/`, `run1.log`, `proof/proof.sha256` and
`.native-bootstrap-1797523780134535122-3522733/`. The raw seed above built the
Tetra proof driver. Its two isolated copies matched that driver byte for byte.
The baseline came from G and source receipt `1797521005046053281-3399484`,
not from the candidate. Fast preflight passed. The driver rejected an unrelated
JSON document as a baseline without creating a destination (`bad.log`).

- The driver prepared read-only inputs and ran each command through bwrap
  with private namespaces, empty PATH directory and fresh temporary state.
  No checkout, Go tools, prebuilt coordinator, shell or Python was mounted.
  Without libc, the seed reported `missing system library for dynamic executable`
  and produced no driver. With libc both seed builds and bootstrap runs passed.
- Source manifest: `e156b5a016d190a68dcd274dd9d66a7ff2ad5de8c6f023ece09be722207d6e0e`.
  Both cold stage manifests:
  `4c7720d99a35c0743b5c75918d8eff24b2ad7ad0847cbc3cdfae98e17f87f93c`.
- Recovery had no seed or prior cache. A truncated prior failed its digest
  before publication. B's bootstrap and A's intact compiler reproduced all
  four binaries and the release manifest from both builds. Manifest SHA-256:
  `b4f84f0d0e17512fa559ea9a5c1e80efcd1938e723b6570d308bb83591c7baaa`.
  Compiler and verifier still match G. The changed bootstrap now hashes to
  `74b1d791a231cb9f6a8edc64ef688796af04d8e21ec28d0d9de036a52ecc3408`.
- Separate isolated source gates passed 48/48 each, matching prior registry,
  inventory, source, graph and dependency hashes. Receipts under
  `{first,second,recovery}-suite/.cache/native-verify/`:
  `1797523827674890515-4`, `1797523834089229663-4`, `1797523840464138532-4`.
  Proof SHA-256: `180f9d01fc443038771211439791ba5310d9370748752c7ec9e98e5a63412171`.
  A separate Python readback checked the 22 local hashes and release bytes
  (`compare.log`). It did not prepare inputs or drive any proof step.

This supersedes the parent-filesystem limitation for these paths only. It
does not trace every process, simulate an unreadable cache, restore a shipping
package, run full verification or cover another host. No caller changed.

## W10/13/14, DEV-04/08/09: minimal installed pair on Linux x64

The [installed probe](../../tools/native_bootstrap/README.md#minimal-installation)
ports the 26 bare compiler invocations in `scripts/tests/selfhost_clean.py`
and adds eight controls. The driver reads the recovered pair above. No
verifier, Git directory, shell or other project tool enters the namespace.
Evidence: `.cache/native-proof-1217iso/bare.log` and
`.native-bootstrap-1797524210634755322-3530630/` under that parent.

- Both doctor modes, feature count, actor state and all ABI rows passed:
  Linux x64 14, WASI 5, Web 5. Web atomic stress returned 2 as unsupported.
- The locked app passed sync, check, run, test, direct build and execution.
  The package round trip preserved the manifest and main source bytes.
  Studio produced Web and text modules. Linking without desktop providers
  failed with no app. With 15 named providers it produced a Linux ELF.
  Both SPIR-V and C shader outputs passed their respective content checks.
- The bundled math import passed three benchmark iterations. Formatting,
  documentation and LSP file analysis passed. A failing doctest left no
  document. Payload and index corruption each failed features and doctor.
  The original doctor then passed. A missing launcher and an existing
  proof destination failed separately (`absent.log`, `collision.log`).
- `bare/installed.sha256`:
  `68bd8abf27660c0dba5623a6dd6c89bf14a16d0b71244bf42db7a442d4e4a228`.
  Independent local readback verified 156 entries, including streams and
  statuses of all 34 calls (`bare-compare.log`). Format check passed.

Scope: one host, a local app lock and file analysis. Live editor exchanges,
dependency resolution, missing development tool diagnostics and the restored
distribution still need separate evidence. The Python reference remains.

## Recheck after adding the installed profile

The driver and its source closure changed. Fast preflight passed again
(`preflight2.log`). The same raw seed and baseline ran `prove` again:
`.cache/native-proof-1217iso/run2.log`,
`.native-bootstrap-1797524276969796697-3532890/`, `proof2/proof.sha256`.
The proof now also binds every outer command's argv, streams and exit row.
Both controls refused publication. All three source runs passed 48/48.

- Source manifest: `40a2c76c5b7bca8ba7c9913f20d8e8631df928d80fddc32d3f4d252cd00fe9bf`.
- Cold stage manifests: `86d7e880dc4bdadd22a9174cd40bb78ca87cce7e96bbf56d6f9e8b6bfd67c48a`.
- All three releases: `e5848b26e4c4646d00767c3e9c121a1108357e99cf8b97109f2c07d3b9033167`.
  The launchers and verifier still match G. Only the bootstrap changed:
  `f799b95284d6245a1c310786bf14f88fffc66e73ce7067139c163b4d504cbdac`.
- Proof: `f619ea05695da7e16da0ad2c3770817dfa1333cdf97e84d04a0e288f850f0d83`.
  Attempts: `1797524322898825136-4`, `1797524328948641647-4`,
  `1797524334925451897-4`, respectively.

## M09, PAR-04–06/10: isolated replay and provider precedence

Linux x64, 2026-12-17.
[Tetra replay](../../tools/native_parity/README.md#isolated-linux-x64-replay).
Local logs under `.cache/native-proof-1217iso/{parity,provider}/`. The new
supervisor checks the profile before interpreting paths and compares the
52 host files before and after the run. The historical host list above is
unchanged. The expected header and rows were pinned **before** replay from
the earlier M09.5–6 table (`9f0e507b…`), excluding only the two separately
checked identity lines. No source, verdict, review or product rule changed.

- `parity/two` selected 003a05469e64, both modes, one reviewed check.
  An unknown key and an unrelated profile failed with no success record.
  A single-key replay could not publish a full receipt.
- The first full replay of G failed five observations (`parity/full`).
  Ordinal 5654 failed check. Ordinals 5980 and 5981 failed both modes.
  All five reported a provider content mismatch for `lib.core.json.codec`.
  The historical source ancestor supplied `ed7cac43…` before the compiler's
  own `4fc2c646…` even though the installed provider had already been selected.
- The compiler now searches explicit roots, then its own files, then
  implicit source ancestors for compiler assets. Ordinary application
  imports are unchanged. The new `native_history COMPILER providers` scenario
  uses a compiler with its standard library on disk and a fresh working
  directory. The old compiler failed. The new one ran the installed module
  and still refused the incompatible retained provider with `--test-bundle`
  (`provider/{prior,current}.log`). Existing image controls passed too.
- With the same parity executable, corpus, host list and four-worker limit,
  the corrected compiler passed both modes for all 6,135 inputs. The index
  matched `e8000fb3…`. Only the compiler line differed from the prior
  12,270 observations. All 444 check and 286 build differences remained
  reviewed. No extracted product ran. `provider/full/replay/results.tsv`:
  `d63e6b4e57bcb582c9ae7eb1df12e49748bca543773659461cd05d0db582225d`.
- Format and fast preflight passed. The separate accepted native seed route
  (`provider/reference.log`, `bootstrap.sh --self-host -o`) produced identical
  second and third stages and matched the G-built compiler byte for byte.
  That reference supplies the new compiler identity in the bootstrap profile:
  `ef2f98e83886b3f56817fd8f02458a82b81420ff5d43285113a74a994821e6f6`.
  G independently rebuilt the unchanged verifier. No suite pin changed.
  Earlier proof directories retain their own `baseline.json` and snapshots.

## DEV and END recheck with the corrected compiler

Evidence: `.cache/native-proof-1217iso/provider/`. The first proof refused
the stale dependency index even though 48 tests passed (`proof.log`).
The prior `dependencies.json` from `1797521005046053281-3399484` matched
`b82a3b24…`. It contains G's compiler digest exactly once. Replacing only
that field in memory with the separate accepted bootstrap digest produced
`e10a57626afb934da26457f3a4f9d7c3ab240f26947ee7e88008ba68a13844ba`.
No candidate report supplied the expectation. Registry, inventory, sources
and graph remained unchanged. The revised profile rejected the old pair
for installation (`refused.log`), without creating a destination.

- `proof2.log`, `.native-bootstrap-1797525133351522723-3581501/`: two
  independent isolated builds and seedless recovery passed. Both cold
  stage manifests: `07f1bfa2b06c813bc10899dff73a9fde7d194f20ae1c82ebb75d41d09cebb0f0`.
  Source gates passed 48/48 in `1797525179207346796-4`,
  `1797525185798492038-4` and `1797525192114984691-4`.
  Proof SHA-256: `38699adce8a98e51bfe0811a1f18cedeb2b2f75e77dc1a9bcc6c1b28cf12307c`.
- `bare.log`, `.native-bootstrap-1797525209730119930-3584540/`: the recovered
  pair passed the 34 installed calls, including the seven expected failures.
  Manifest SHA-256: `f7e1f00d1197092b3f9d4fc2aeace11bbf8030571d5d1ef21c94cb3885635b9e`.
- `from-g.log`: a separate local recovery used the **previous** G compiler
  and its previously recorded digest. No seed was copied. All four sets of
  launchers, verifier, bootstrap and manifest matched byte for byte.
  Release manifest: `7de8b68fe036f0d2dea8c2f2dbedca0d2aabad72030b70a2970bbd09055ddefb`.
  This last recovery used empty PATH, without namespace isolation.

## W02/13, M10–11: installed editor sessions and compiled quick fix

Linux x64, 2026-12-17. [Native editor driver](../../tools/native_editor/README.md).
Local evidence: `.cache/native-editor-1217a/`. The Tetra host replaces the
logic of `testdata/selfhost/lsp.mjs` for this comparison, including the
following compile and run in `scripts/dev/selfhost.sh`. No caller switched.

- The previous G and corrected recovered compiler ran separately in
  `prior/` and `test3/`. Both used the same 20 live frames and the 13
  pinned requests from `cli/internal/cmd/testdata/lsp/full_session.jsonl`.
  The reader checked all 17 and 12 replies respectively. This included
  malformed JSON recovery, UTF-16 after an emoji, stale edits and diagnostics,
  name resolution, formatting, rename and code actions. The editor saw no
  checkout, Go, Node, Python, shell or verifier. Both sides of the pipe,
  arguments, statuses and byte identities remain in the evidence roots.
- The unedited source failed at 4:5 with no product. Applying the server's
  insertion yielded an executable that printed one byte, x, and exited 42.
  G separately confirmed both CLI results (`ref-before.err`, `old.out`).
  The two runs matched on request and reply bytes, corrected source, product
  and execution output. Independent readback checked all local manifest
  entries and all 13 shared messages (`readback.log`).
- TOON over stdio, a short body and excessive lengths failed. A one-byte
  diagnostic change, wrong UTF-16 column and truncated last reply failed
  inspection (`code.log`, `column.log`, `truncated.log`). The unchanged
  transcript passed structure checks only. Formatting and fast preflight passed.
- Driver: `f809b703a64ba1ee7ef78adfd8ea432e2792f5a27b4b83dffa6d028e78a7fd9d`.
  Corrected run manifest:
  `02dd932ead2f56b05869d0b429f2faba3d3d0b05882d6fff7d89b57eb98f360b`.

The separate Go reference selection `^(TestLSPStdio.*|TestReadLSPMessage.*)$`
passed 31 top-level tests (`go.log`). That is not a count of ports.
The shared Go test expects hover text `const answer: i32`. The native
server returns the source declaration with `Int` and an initializer. Its
frame limit is 1 MiB versus Go's 16 MiB. Keep both differences open for
review. The native JS fixture expectation requires the declaration prefix.

## W02, M10: frozen editor CLI comparison

Linux x64, 2026-12-17. [Reproduction and format](../../tools/native_editor/README.md).
The comparison **failed** on both native compilers. No caller changed.

- The offline reference run selected `^TestLSPStdio` in `./cli/internal/cmd`.
  All 29 top-level tests passed. One TOON case takes a separate CLI route.
  For the other 28, a test-only overlay associated input buffers with test
  names. It copied each input before the original Go call and stdout after,
  required zero status and empty stderr and kept all existing assertions.
  The overlay, mapping and 36 original pairs are under
  `.tetra/native-baselines/20261217-editor/`. Log: `.cache/native-editor-1217a/capture.log`.
- Sorted session names, input hashes and output hashes, each LF-terminated:
  `5b6f4e7f9bcfb898de90dcede74069915adfa630fd7ca03ae12409c132fcafdc`.
  Independent projection before native packing and the Tetra archive agreed:
  `91171dd42bb5ba247a002b0a8380110afeef7e950321c3751d33f456ec52b5dc`.
  The archive contains 192 input and 156 output frames. Native audit passed
  all pairs. Readback checked that both streams reconstruct byte for byte.
- Evidence: `.cache/native-editor-1217a/projection/`. The native driver
  `459a6fd1798e098806a5dd8e719fb1a645f201b78b9495a39966c5e07261145d`
  ran all sessions with empty PATH. Prior G and the recovered compiler
  agreed on all output bytes and statuses. Both matched 61 reference
  responses and differed on 95. None missing or extra. The invalid-version
  and unknown-method cases also exited one instead of zero. Both comparisons
  returned one. Independent readback confirmed all 228 manifest entries
  per comparison and all response classifications (`readback.log`).
  G manifest: `01d488c28c99513ec61187f650a5ffa42fb6ccd645bd57d6b1b1e71f873109e4`.
  Recovered: `34d6a281477429279c200327300b7a27f188f751f908707142b24b74330f3a2b`.
- The first difference was inside capabilities in 34 replies and the
  diagnostic publication version in 21. Other differences include diagnostic
  codes and messages, result shapes, errors and hover text. These counts
  compare entire responses, not the number of failed Go assertions. The
  second requests for edited sources replay frozen input. They do not prove
  that the candidate transformed each original source correctly.
- Duplicate escaped keys, a changed result and missing and extra frames
  failed audit. Reordered keys and equivalent escapes still matched.
  A truncated archive and packing altered captures failed. See `mutated.log`,
  `broken.log`, `wrong.log` and `good.log`. The live edit, formatting and
  fast preflight passed. Keep all original gates pending review.

## W02: request correlation and document lifetime

Linux x64, 2026-12-17. Evidence: `.cache/native-editor-1217a/protocol/`.
The new protocol check failed on the previous compiler (`old.log`).
The direct bundled build `a487cb2c…` passed 4 envelope and 19 lifetime
responses (`fixed.log`), both existing sessions and compiled edit
(`live.log`) and formatting. The new lifetime check distinguishes a URI
that was never open from a request after closing an open document.
Definition returns null before open and error -32602 after close. Reopening
restores lookup. A close without open cannot create a closed entry.
History uses a bounded table of 65,536 distinct closed names and the
compiler string pool. Exhaustion stops the server rather than evicting a name.

The frozen comparison now matched 74 of 156 replies and all 36 statuses.
Thirteen responses changed from different to matching. No match regressed.
Both invalid-version ID types, pre-initialization errors and shutdown,
invalid rename and six queries on never-opened documents now match.
The other 82 differences still fail comparison. Malformed position now
reports invalid params, without reproducing a Go struct name in the message.
See `comparison/observations.tsv`, `comparison.log` and raw streams.

## W02: apply Unicode comment fixes and recheck the installed build

Linux x64, 2026-12-17. Evidence: `.cache/native-editor-1217a/edits/`.
The diagnosed call and its declaring header can both select a missing
effect fix. The compiler supplies the insertion offset. The editor still
rejects stale diagnostics and ranges outside both sites.

- The old server failed the new `edits` check with an empty action array.
  The new one passed all three header forms. The driver applied each
  candidate insertion. All resulting source bytes matched the subsequent
  frozen documents including their Unicode comments. Each second session
  returned no diagnostics and no further action. See `old.log`, `current.log`
  and the six streams under `current/`. The diagnostic code on the original
  source still differs: native TETRA2001 versus reference TETRA2103.
- The original live, shared and new protocol sessions passed. Independent
  readback checked the four evidence manifests (`readback.log`). Only the
  three action replies went from different to matching. The full comparison
  returned one: 77 matched, 79 different, none missing or extra, all 36 exit
  codes correct. See `comparison/observations.tsv`. Manifest digest:
  `f4824fede95aebe80f4c7b6d72eedf011162595c6493d34068e4107cc0c75a0c`.
- Format and fast preflight passed. The separate bundled seed reference
  (`reference.log`, `bootstrap.sh --self-host -o`) agreed at stages two
  and three and matched the direct build byte for byte. Reference digest:
  `8ec16a90b11f568c998c7f9772856f282b8d2821e5772fe6d9e45814bae395fe`.
  Replacing just the compiler field in the original G dependency index
  (`b82a3b24…`) reproduced both the previous pin and the new reference
  pin `af4534a4…`. No other source gate expectation changed. The revised
  profile rejected the old installed pair without a destination.
- `proof.log`, `.native-bootstrap-1797526929061240303-3655034/`: two cold
  builds and seedless recovery produced identical releases. All three
  48-case gates passed: `1797526980143695955-4`, `1797526987110657084-4`,
  `1797526994058654710-4`. Both refusal controls passed. Release manifest:
  `5cc1112ae9d748f137f6c44c0b6d7870a6ae4a1dc15310d619d1b84e7bbbb38f`.
  Proof: `5cbc804787eae74c776e8e1d2728b3d92b9c3451db56550ca90880425f1a3013`.
- `bare.log`, `.native-bootstrap-1797527014205499992-3657325/`: the recovered
  launchers passed the 34 installed checks. Installed manifest:
  `ed77d599b0aa03027773b31b310d0a6e7f39beead3c924dc3acbfaf5b6f6292d`.
  Both manifests passed separate readback of their local entries. These
  are limited Linux x64 checks, not full verification or distribution proof.
- `full.log`: the isolated four-worker replay of the recovered compiler
  passed all 12,270 observations. The same 444 check and 286 build differences
  remained reviewed. Readback against `d63e6b4e…` found only the changed
  compiler identity. `full/replay/results.tsv`:
  `a6589ad8397ab579a8f35b8eedf142ae7182e24620e0cc83b8489032aabe68ba`.

## W12 / FLOW-02: validate-lsp-stdio

Linux x64, 2026-12-17. [Native command](../../tools/native_editor/README.md).
Logs: `.cache/native-editor-1217a/validator/`. No CI route changed.

- The original positive test failed before it reached validation: `go run .`
  targeted a library package (`before.log`). The test now calls the registered
  command used by `scripts/ci/test-all/smoke_docs_checks.sh`. The same focused
  case passed (`after.log`). No assertion or validator changed on the Go side.
- All 20 reference tests passed with a capture-only overlay (`capture.log`).
  Original cases: `.tetra/native-baselines/20261217-validator/`. The ordered
  test names, input hashes and output hashes, each LF-terminated, gave
  `43ca13ca8a2cf77af32f9d56cfc4205ed716390185ff9b8ebe07d8f070b16e43`.
- The recovered compiler built the Tetra driver. Native validation accepted
  four captures and rejected 14 with matching diagnostics, accounting for
  the launcher status line. Both parser controls passed. See `final/replay.log`.
  Readback checked all 114 entries in `final/replay/evidence.sha256`:
  `17f73813b9afc28dabb000666e868f2f13e55a833553098ba3f3daf5dfab3120`.
- The live shared session passed. A blank hover, removed definition capability
  and duplicate key failed for the intended reasons. Missing arguments exited
  two. The archive audit still passed 156 responses. Format and fast preflight
  passed. This comparison does not cover arbitrary transcripts. Review the
  native file bound and stricter checks listed in the driver documentation.

## W12 / FLOW-02: validate-lsp-smoke

Linux x64, 2026-12-17. [File analysis check](../../tools/native_editor/README.md).
Evidence: `.cache/native-editor-1217a/smoke/`. The reference selection
passed with a capture-only overlay. All 14 calls, including the three
unknown-item subtests, are under `.tetra/native-baselines/20261217-smoke/`.
The ordered capture digest is
`dde328495e8f57057871a81b8debe32ba2b1538cd6275facef99f995af7e8425`.

- The native command accepted the two valid analyses and matched all
  12 refusal diagnostics. The check pins the schema and shares the process
  runner and strict JSON checks with the transcript comparison. Readback
  verified 85 entries in `replay/evidence.sha256`:
  `48ca681fceb5ca83ae6767273d1c2d59e2888485c4598e44fa12e4293b907720`.
- The recovered compiler generated `flow.json` and `flow.toon` from the
  actual CI input. Both passed auto detection. Moving only the main hover
  column from six to seven failed for a missing matching symbol. Forcing JSON
  on TOON failed. See `column.log` and `forced.log`.
- Rechecked the transcript fixtures with the shared reader. All verdicts
  and parser controls passed. Readback verified 114 entries in
  `stdio/evidence.sha256`. The live sessions, compiled fix and validation
  of the shared server response passed. Formatting and fast preflight passed.
- The native driver is
  `539d0daf7746cd9a6d1a3f020ea2bdcd890aef3fbb9f0c3dc608dc0c21dac207`.
  This does not demonstrate the Go reader's full size range or generic
  schema validation. Neither repository command has switched callers.

## W13 / M11.4 and DEV-06: compiler asset generation

Linux x64, 2026-12-17. [Commands and controls](../../tools/native_assets/README.md).
Evidence: `.cache/native-assets-1217b/`. No installed file or caller changed.

- Before the new implementation, `scripts/tools/selfhost_assets.py`
  (`824a3864e2cc6b14b899199fa1e04470aa2ddc234b0bd0c1cb948a8efb3b2d5d`)
  verified the checked-in pins. Its three emit modes matched the installed
  indexes. The Tetra check and emits matched the reference byte for byte
  (`reference/`, `native/`, `readback.log`). The library index has 56
  files, the standard index 161, and the toolchain index 306 entries.
- The recovered compiler and the pinned raw seed independently built
  the generator. The seed used `--memory-runtime-v2`. Their different
  executables are bound separately. The recovered build:
  `758766745ab02d8ea991a782aeca489fe346b820e068ea2323927bce6588a535`.
  Seed build: `77ea039954b8ada023dea2f6149ea0009150266b59580220d7c5b9fa71dfa0c1`.
- `.tetra/native-baselines/20261217-assets-{first,second}/` each contain
  313 source inputs with separate inodes, no prior indexes and no Git tree.
  Each input matched the original bytes. Both manifests hash to
  `09c8176d0a7d89cc49c9e5f3e7da0ca6030adff14c8be827ce79b6d05d86d693`.
  Both clean generations passed verification against the checkout.
  The three indexes and template digest matched. Substituting the other
  generator failed verification. Reusing a destination failed.
- The isolated fixture repeated both paths under bwrap with just the
  seven input subtrees, generator, loader and libc besides system devices.
  The stale template, web input, runtime fragment, portable fragment,
  second primary and stale owner all failed before publication. Changing
  a non-sibling fragment kept output bytes identical but changed the input
  manifest. Verification rejected it (`orphan.log`). See `control-cold/`
  and `bundle/generator/`. Fixture proof for the recovered path:
  `1e0ac93a1b9784c8cf7d0f3c9e3966fa0b93328d8f3a2d1cfbcc3c957932adb1`.
- Verified the 898 entries of the previous compiler source image
  (`8f94bb73…`). Mounted each isolated generation over the original three
  indexes in separate compiler runs. Both reproduced the whole approved
  bundled compiler `8ec16a90…`. Wrong toolchain and library indexes failed
  with distinct diagnostics and no product. Proofs in `bundle/{first,second}/`:
  `9cebec45d91e34f2935188a52911c6bca2e77064efbbb3d7d0caccd4419571a0`
  and `18dc1b61459f09ea72e709a7058f94e2867aba6679eaa06bc8f22e21b2204ee1`.
  Independent readback checked the local entries. Format and fast preflight passed.

This covers index construction, not production of the indexed objects,
Unicode tables or smoke list. Directory discovery is stricter than the
Python reference for special files and does not apply user ignore rules.
The evidence requires a quiescent source tree. It is not a general rule
for dynamic generator dependencies or an independent retirement review.

## W10, W13 / M11.4 and DEV-06: Unicode 17 generation

Linux x64, 2026-12-17. [Commands and controls](../../tools/native_unicode/README.md).
Logs: `.cache/native-unicode-1217c/`. Inputs, generated outputs and consumers:
`.tetra/native-baselines/20261217-unicode/`. The reference routes are unchanged.

- Before implementing the candidate, all five tests of `./tools/unicodegen`
  passed offline, including regeneration against the installed Surface table.
  The reference Python driver reproduced the engine table and emitted the
  corpus (`reference/`, `go.log`). Reference program digests in `readback.log`.
- The Tetra tool checks ten source digests and the decoded hashes, headers
  and counts of 91,707 bidi and 19,338 line-break rows. It checks merged
  grapheme ranges, XX at U+1F8FF and ID at U+1FFFD. Full output comparison
  covers the nine Surface lookups, including bracket pairs and kinds.
- Recovered compiler and raw seed built different generator executables
  (`08cc7779…`, `67fb8a96…`). Each ran with empty PATH on its own 12-file
  input copy without old products. The independent readback checked
  separate inodes and identical bytes against all original inputs and
  three reference outputs. Default check, both generations and cross-check
  returned manifest `11398b5d82f672d50bacdd9f00d63d3cf0ef099b5ecf357ba689ee3f2b34810a`.
- Mixed the first table with the second engine corpus. Both traversal
  directions passed 766/766. The Surface consumer checked every byte
  position for the same 766 rows, including continuation bytes (empty
  output, exit 42). Installed and regenerated Surface builds were identical.
  The first compile needed the repository include root for core imports.
  The first engine mutation resolved the unchanged sibling module and
  produced the original binary. Moving the unchanged test under the
  changed module root exposed the mutation: CR class 0 instead of 1
  failed both consumers, exit 1 (`negative-engine2.log`, `negative-surface.log`,
  Surface record `F000001000001`). Changed property input and swapped gzip
  failed before publication. Existing output and stale engine bytes failed.
  Native format check and fast preflight passed (`fmt.log`, `preflight.log`).

The compressed fixture checks do not execute bidi or line-break conformance.
The Surface loop does not replace the unrolled Go compiler stress case.
No caller switch, host admission or independent retirement review is implied.

## W12–W13 / FLOW-02 and DEV-06: smoke list generation and validation

Linux x64, 2026-12-17. [Reproduction](../../tools/native_reports/README.md).
Evidence: `.cache/native-smokelist-1217d/` and
`.tetra/native-baselines/20261217-smokelist/`. No CI caller changed.

- The accepted CLI (`f1ce3be8…`) and both native stage copies (`8ec16a90…`)
  produced identical Linux lists. Each private tree had separate inodes for
  all 814 examples, the smoke catalog and the wire root marker. Input roster
  SHA-256: `db53dbf1c54d0148da4bf67eb2e67b1be30a466e465614cd900038b8c78d20c6`.
  All 70 cases and 744 exclusions matched. JSON (133,314 bytes):
  `40b9702aa834d323fd552c779cb9665c4f796017a90a4a8f166be4feac86db1c`.
  TOON (89,342 bytes):
  `18f598c503a3868068b2f1dfd001ce790c7bf510ed61d58227c010a60503c214`.
  Both readers validated both formats against full inventories. A new
  example invalidated the old list. Regeneration added only its exclusion.
- The 15 Go validator tests passed. The native fixture used four pinned
  reference outputs. Identical inputs, arguments, stdout and exit codes
  for 35/35 controls, including WASI and web. The final duplicate exclusion
  uses two excluded paths; the preliminary one also hit the active set.
  Verdict SHA-256:
  `3ab4f97b5abb16f1283d97667023e3fb61ae3a6d13950580fe7078ce3de71d98`.
  Stderr matched 33/35. Native errors lack the TOON position or the Go
  struct type for a wrong field type. See `final/compare.log` and
  `final/{go,native}/evidence/`. Validator digest:
  `afd4ddec8bcfbca73573b12f1253ffbafe1f260f6b29b16efee5f1c56285bdb9`.
- The initial TOON reader stopped at 16 KiB. The separate bounded report
  entry now accepts the real report. Overlong input, line and column
  exhaustion, malformed input and recovery passed (`limits.log`).
  The original decoder audit passed 218 default cases, 18 option cases
  and 34 extra controls. Five seeds, 85 properties and 1,024 comparisons
  passed after the shared changes. The frontend and validator executables
  were unchanged by formatting. Native format checks and fast preflight
  passed (`final/fmt.log`, `final/preflight.log`).

Only list generation and coverage are claimed. These runs do not execute
the listed examples or prove host support. Review error differences, field
aliases, resource limits and the wider command matrix before replacement.

## DEV-01/02: cold comparison after the TOON reader change

Linux x64, 2026-12-17. [Procedure](../../tools/native_bootstrap/README.md#isolated-comparison).
Evidence: `.cache/native-smokelist-1217d/bootstrap/`, `run.log`,
`.native-bootstrap-1797530183274502669-3857620/` and `proof/proof.sha256`.

- Only the three TOON decoder files changed in the 898-input bootstrap
  manifest since the editor proof. New source manifest:
  `3fcfc74e390337c06f4318819ba33f27fe2c6309e42bcaee3f6cfa515b23f46a`.
- The pinned raw seed built the proof driver. Two isolated cold builds
  without Go produced stage manifest
  `a3126570664a14c1080ee700c007a73a2bd4147707ed351477996f724c7ac738`.
  Missing libc and the damaged prior compiler failed as required.
  Recovery without the seed matched all four files and the release manifest
  `5cc1112ae9d748f137f6c44c0b6d7870a6ae4a1dc15310d619d1b84e7bbbb38f`.
  The compiler and verifier matched the unchanged independent profile.
- All three isolated source gates passed 48/48, receipts
  `1797530233857235342-4`, `1797530240587162466-4` and
  `1797530247171057957-4`. Readback checked all 62 local entries, source
  bytes and release equality (`readback.log`). Proof digest:
  `ff3ffcf4b338687771eb898f740795a381b30500f8908939d4daa745a2e61d70`.

The source gate excludes the standalone report and generator tools.
This comparison does not establish full Verify, CI or distribution parity.

## W13–W14 / DEV-03: direct self-host samples

Linux x64, 2026-12-17. [Procedure](../../tools/native_bootstrap/README.md#direct-self-host-samples).
Evidence: `.cache/native-samples-1217e/`, `check.log`, `check/samples.sha256`
and `.native-bootstrap-1797530455656590013-3863881/`.

- Before the port, expanded the optimized and smoke lists from
  `scripts/dev/selfhost.sh` (SHA-256
  `8bf82d4fdb37931e5bc636e1b5c60fa6db86222599e09f86041e65ee6357014a`).
  Retained the fixture hashes and expected statuses in `reference.tsv`.
  The 42 rows, including the isolation test, hello, single-worker actor,
  intervals and frame views, match `samples.tsv` byte for byte:
  `926b3e1751d62ca742b6a7aef5ff7dee9b7e6e65cfe57446ca9798e88e40e77b`.
- The raw seed built the Tetra driver. The recovered compiler passed
  69 isolated launches: 27 builds, their executions, 14 optimized runs
  and one deliberate failing test command. Independent readback verified
  all 348 local evidence hashes and checked command arguments, flags,
  exits and the exact isolation transcript. Result digest:
  `cda5a8c75cbad2fe275027b5dbfb81affeabfc47670622590ce41e2fb70868b4`.
  The altered generic source and a seed substituted for the approved
  compiler both failed without publication. Format passed; rebuilding
  after formatting gave identical driver bytes (`readback.log`).
- Fast preflight passed. Under `final/`, the seed driver repeated the
  isolated proof with the new sample command in the bootstrap image
  (`.native-bootstrap-1797530583682280674-3867966/`). Both cold stage
  manifests: `2830b3fc2c7b45ac1ab613d5314a6535a9190d3df32fa0ba81f52c59a4321eaa`.
  The recovered release matched both cold builds, including the new
  bootstrap `56bee5fdfb7e6b41389fe7659c7458386ef550aac027c4be260418f62a7232d3`.
  All three source suites passed 48/48. Proof:
  `bdd8911ac2b96e4033451361f2141967a6116d58062adafdff15b9b602148cc4`.
- The recovered bootstrap repeated all 69 launches using the recovered
  compiler (`.native-bootstrap-1797530666697316209-3869807/`). All
  statuses, streams and programs matched the seed-built driver's run.
  Only the private root varied in the argument vectors. `final/compare.log`
  verifies 62 proof and 348 sample entries. Recovered sample result:
  `9ee922b0a4d9e53474d26beec14c55215c22af2dffa52ed3782ff5290c03ab7a`.

This is a comparison with the expanded reference source and expected
streams, not a trace of the entire shell suite. Other branches, services,
cross targets and launcher cutover remain open.

## M10.5/7, M11 and M12.5: whole-file Unicode runtime comparison

Linux x64, 2026-12-17. [Driver and commands](../../tools/native_unicode/README.md).
Raw calls: `.tetra/native-baselines/20261217-conformance/{reference,native}/`.
Logs: `.cache/native-conformance-1217f/`. The reference ran first with
`TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1`, empty bidi range selectors, facts
attempt `original`, one test worker and no result cache. See `go.log`.
The three parents are in `./compiler/tests/semantics`:

| Parent | Native observations |
| --- | --- |
| TestUnicodeFixtureRejectsMalformedExpectations | Six bidi and four line-break refusals |
| TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime | 91,707 rows, four rejections |
| TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime | 19,338 rows, eight rejections |

The recovered compiler `8ec16a90…` built the driver and both checkers.
Driver SHA-256: `da15839255b89a8412e2e43b3b2c04f87e2d5b83ead10068e3df782f6adbfda8`.
Run and readback: `429b2e01eec93fc9372c9340cedf5ac1dce30b8cfe42ff492a157a22d903a24c`.
See `native.log`, `readback.log` and `native/evidence.sha256`. The driver
used an empty PATH. Each isolated compilation had only the bundled
compiler and the pinned checker source as project inputs. Each checker
received one frame. Raw evidence includes argv, streams, limits, exits,
frame bytes, generated sources, executables and the two call maps.

- `reference.log`: the Tetra reader reproduced all 40 Go records byte for
  byte from the official inputs and the two reference checker identities.
- `final-diff.log`: both TSV maps matched. All 40 filenames and all fields
  except the measured checker identity matched, including scope, frame,
  control, exit and status. The two executable hashes differ by compiler.
  Do not normalize those identities or treat one as proof of the other.
- `missing.log` and `short.log`: removing the final line-break batch
  (16384–19337) from a copy or retaining only 4,096 bytes failed on its
  exact filename. `wrong-seal.log`: a prior run's digest failed readback.
  All three exited 1. Formatting and fast preflight passed (`fmt2.log`,
  `preflight.log`).

This is ordinary whole-file runtime evidence. It does not cover partial
range selection, other hosts, the native cap controls, reviewed admission,
the shared budget or exact cold reconciliation (FULL-13). Keep the Go route.

## M04.2/8: isolated multi-input generation

Linux x64, 2026-12-17. [Reproduction and controls](../../tools/native_generation/README.md).
The separate comparison driver checks the existing v2 dependency index
through the pinned native history reader. No source coordinator, bootstrap
profile, input schema or required caller changed. Logs and fixtures are under
`.tetra/native-baselines/20261217-generator/`; build and audit logs are in
`.cache/native-gen-1217g/`.

- `source2.log`: original attempt `1797531910241284000-3908497` passed
  one source test. Both history reads matched its receipt digest
  `bf8e6a489d7a591830fee9ea220a01faa9024726540796e8d05b849eb70c1b52`.
  Driver: `fa4af9698697a7e62cea47232ec1ffde811cf46a0a49a1ee27305e4283c4d87c`.
- `clean/`: two separate namespaces read one asset and one fixture.
  The generator could not open the expected product or an undeclared file,
  write an input or create a sibling. The initial probe expected a single
  error for a write to a 0400 file. The final probe distinguishes permission
  denial from a read-only mount by also requiring EROFS on exclusive creation.
  Each run exited zero with empty stderr and reproduced the same 56 bytes
  as the standalone control. SHA-256 of `clean/generation.json`:
  `2b0e6ec5d734eaf780444c41bbd54de3b3d99061cbe523d8c5bb4c0ccc42d7e4`.
- `wrong-role.err` and `changed.err`: an incorrect generator path and
  a changed second input failed before generation. With the changed input,
  a new source run passed but the generator exited 7 (`rejected/`).
  An equivalent but byte-different product also passed its source test.
  The generator exited zero; comparison exited 1 (`stale/`).
  `audit.log` checked all four missing success receipts, the retained
  input set, both streams, history agreement and artifact hashes.
  Formatting and fast preflight passed (`fmt.log`, `preflight.log`).
  This is local reproduction, not original provenance.

## M05 / STATE-07–08: change only a declared data role

Same private fixture and reader as the isolated generation comparison.
Restoring the output selected the full case (`restored.log`). The driver
refused that otherwise passing v3 affected receipt as an original v2
source receipt (`affected.err`). An unchanged request returned 1, selected
zero, kept the restored parent and wrote no success receipt (`unchanged.log`).

Changing only the role of `testdata/second` from fixture to asset selected
the full case again with reason `configuration_or_paths_changed`. All four
declared file hashes stayed unchanged. Both affected runs matched their
own full runs on compiler, source, registry, inventory, graph, dependencies,
report and exit. See `source2.log`, `role.log`, `role-full.log` and
`.cache/native-gen-1217g/roles.log`. The working fixture was restored.
This covers Linux x64, one job, no cache and one generated consumer.

## W05 / M10 and M12.5: freeze the memory soak sources and resolve profiles

Linux x64, 2026-12-17. The [Tetra reader](../../tools/native_memory/soak/main.t4)
compares the exact sample roster with the ordered historical leg in
`scripts/ci/test-tiers.json`. It binds the two inventories, all 36 templates
and three rendered source maps to independent SHA-256 pins. Each map hashes
the ordered case ID, a tab, the file SHA-256 in lowercase hex and LF.

- Reference: `.tetra/native-baselines/20261217-soak/`. A Go overlay added
  capture to the original rendering and light observer calls without
  bypassing compilation, observation or the low address-space tests.
  An initial suffix association was ambiguous. Matching the longest
  rendered part fixed it. The complete rerun passed all 36 light leaves
  and both named cap controls, with one worker and one soak slot. Every
  boundary reported zero live allocations and zero live bytes. See
  `.cache/native-soak-1217h/reference2.log`. The original renderer checked
  the frozen light inputs again and independently emitted short and full
  sources (`render.log`), alongside the four source and tier tests.
- `plan-check.log`: byte comparison matched all 108 files and every ID.
  Absent and empty direct tier values resolved to light with distinct
  recorded inputs. Ordinary cold forced light over a caller's full tier.
  Invalid direct tier, a changed branch constant and exact cold with four
  unresolved requirements all exited 2. Neither failed staging created
  an output directory. Planning driver SHA-256:
  `c168be3b7562f83a9429c781effe29ca2ae8672fe0a61f4d9631a670099d3bb6`.

The 240,001,304 samples are historical full expectations. Staging records
no measured counters and supplies no pass for FULL-11 or FULL-13.

## W05 / M10.5 and FULL-11: live light memory comparison

Linux x64, 2026-12-17. [Commands and failure semantics](../../tools/native_memory/README.md).
The new Tetra observer ran the same 36 light programs through both paths.
The historical address-space assertion **failed on all 36 native builds**.
No required consumer changed. The reference remains authoritative.

Inputs and raw evidence: `.tetra/native-baselines/20261217-soak/`.
Logs: `.cache/native-soak-compare-1217i/`. The additional Go test in
`binaries.json` used the original `buildBlockLocalSource` on each frozen
light source. The ordered executable map from `binaries.log` has SHA-256
`9a51e35f3233b861a28b58e92fdeebc342d88588a1c2443ab1c887a1c7c9c1fa`.
The recovery compiler `8ec16a90…` built the native subjects with explicit
v2 memory. Both runs used the final driver
`8cc823fbf7e330edc147c360f1ec0d246d50b8355c93adb61760e898d63444bc`,
empty PATH and the ordinary cold profile over an incoming full setting.
Plans, case IDs, generated bytes and the enforced limits were identical.

| Observation | Go-compiled subjects | Tetra-compiled subjects |
| --- | ---: | ---: |
| 200,000-round boundary and exit checks | 36/36 | 36/36 |
| Live allocations and logical bytes at each marker | 0, 0 | 0, 0 |
| VmHWM range (KiB), limit 1,792 | 296–312 | 120–136 |
| VmPeak range (KiB), limit 1,500,000 | 1,120,348–1,120,540 | 13,144–13,220 |
| Nonzero exit under 1,000,000 KiB | 36/36 | 0/36 |

The Go provider reserves a 512 MiB page map and at least 512 MiB for
span blocks. See `linux_x64_page_map.go`, `linux_x64_allocate.go` and
`span_free_index.go` under `compiler/runtime/buildruntime/memrt/`.
The standalone provider uses guarded mappings, a 4 MiB authority arena
and an 8 MiB worker arena. It does not need the two large reservations.
The observer reads back both kernel limits before exec. The reference
subjects exited 2 with an out-of-memory diagnostic under the tight cap.
Native programs completed with exit 0. A supplementary 12,288 KiB limit
gave exit 70 on all 36 native subjects. It does not replace the original
control or count toward a pass. A disposition requires independent review.

- The first native probe stopped at the first tight success. The final
  driver retains that failure and runs every leaf. The initial root
  check assumed guard pages. It now authenticates the reference data
  mapping as well as the standalone root. Both use the same provider
  and layout digests from the independent Go test.
- Both named cap failures ran on each path. The setup control refused
  overflow before launch. A terminal smaps RSS of 1,624 KiB sufficed to
  reject a 1 KiB bound. This is not an exact peak or a full sample trace.
- `accepted/reference.sha256` (exit 0):
  `9c02942a5d5a0b741787c8d6f90875c0674f6f2dd525404a02e8b491ca1515fe`.
  `live/failed.sha256` (exit 1):
  `6b2feb05435e2759838120c59a0dc5e37a919667b6e0a9dc7ae13f9daabe2d35`.
  `audit.log` checked inventories, hashes, per-case outputs and refusals.
  No native success manifest exists. A substituted executable failed
  before any launch. A full-tier request refused before creating output.
  Formatting and fast preflight passed. Short and full execution, exact
  sampling and exact-cold admission remain open.

## W09 / M10.6: Linux x64 resident totals and repeated reads

2026-12-17. [Offline check](../../tools/native_memory/README.md#check-resident-samples).
Evidence: `.tetra/native-baselines/20261217-smaps/` and `.cache/native-smaps-1217j/`.
The capture-only overlay ran `TestNativeSmapsResidentTotalsV10c` and
`TestNativeResidentReaderV10cRefreshesSamples` in `./compiler/tests/testkit`.
Both passed. Before building the candidate, the reference rows in
`reference.log` gave SHA-256
`47ba72b847503b956b171ccef80fb0f242e3f4e9d2e9eece9a8d7b37f6a0cbba`.

- The recovered compiler built `final/tetra` with empty PATH. All 27 parser
  rows (10 accepted, 17 rejected) and three refresh rows matched the
  original names, inputs, verdicts and totals. See `final.tsv` and `audit.log`.
  The comparison also checked EOF, a closed reader and a malformed rollup
  alongside a valid fallback. Only a missing rollup permits fallback.
- A private copy changed the grown sample from 4096 to 4097 KiB. Only
  that row differed. The comparison exited 1 (`control.tsv`, `control.err`).
  The driver checks complete records, without the Go layout shortcut.
  Layout-specific tests and exact peak sampling remain separate obligations.

## W05 / FULL-11: compare live resident totals at the low-limit stop

Linux x64, 2026-12-17. The updated observer in the same smaps evidence root:
`b312326339190dd8d09cf8bb75933690c8dddb2af182a1c215e2903c56eadbfb`.
Formatting and fast preflight passed. The low-limit control compared Rss
and AnonHugePages with the per-mapping sum at the same terminal stop.
It rejected the 1 KiB limit at 1,620 KiB on the reference run and
1,624 KiB on the native run. Pss is rounded per mapping, so the comparison
does not require its sum to equal the aggregate. This is still a lower bound.

- `accepted/reference.sha256`, 375 entries, exit 0:
  `41c57505717075ad031372a8693411c24fe9fad12cf98115fb50733c0b99525c`.
- `native/failed.sha256`, 664 entries, exit 1:
  `7109383b11a40ed809a1c1c891cef2898c2a0c742b67767ba4cbec049442a125`.
- `live-audit.log` checked local hashes, host pin continuity, both plans
  and every subject hash against the previous comparison. All 36 ordinary
  light results on each path still passed. All 36 native tight controls
  still failed. The supplemental 12 MiB cap gave exit 70 on every native
  program. No native success manifest or admission change.

## W09 / M10.6: repeated rollup layout checks

Linux x64, 2026-12-17. [Reader and controls](../../tools/native_memory/README.md).
Evidence: `.tetra/native-baselines/20261217-rollup/` and `.cache/native-rollup-1217k/`.
The capture-only Go overlay ran both original testkit tests:
`TestNativeRollupReadsCurrentValuesAndRejectsChangedLayout` and
`TestNativeRollupLayoutOnlyLearnsSingleKernelRecords`. Both passed.
The ordered 19-row block from `reference.log` had SHA-256
`4585e18db05d3b79e81d96fa00c43a81929149952a185626082b73c27cdd39d6`
before the native implementation.

- The recovered compiler built the reader without PATH tools. All 19 rows
  matched the reference inputs, rejection flags, reuse decisions and totals.
  The 30 earlier rows were byte-identical. Combined `final.tsv`:
  `f7a2a6c9b025fcc51af399cc688fc97ab1865ec54cb5e518a4d491e09b4435ef`.
- The reader copied only labels, selectors and the mapping header. Tests
  cleared the input buffer, changed values, moved the mapping, grew the
  record and checked that a late invalid label left no partial layout.
  The reader still requires EOF, including on a matching record.
- A private copy seeded the second case with the moved mapping. Only its
  reuse flag changed. The check exited 1 with `rollup comparison differs`.
  See `control.tsv`, `control.err` and `audit.log`. Formatting passed.

## W05 / FULL-11: repeat the terminal read around the mapping sum

Linux x64, 2026-12-17. The same rollup evidence directory retains observer
`b010f4ae421073ef24c58e9e1b8de454b50b7bcf8100226e963f7c40865f153c`.
Fast preflight passed. The low-limit control read the same descriptor
again after parsing all mappings into the shared buffer. Both paths
rejected the 1 KiB limit at 1,612 KiB. This checks repeatability at one
stop, not the number of exact checkpoints or the peak over the run.

- `accepted/reference.sha256`, exit 0:
  `fbd7b13db979e75421075d2ef92f119566512848c95783977822c0be79ded196`.
- `native/failed.sha256`, exit 1:
  `36dfe5f54c417cc67c233b41be070cd3466e28895efde6461ea3bfba8389eba5`.
- `live-audit.log` verified 375 and 664 entries against local files or
  previous host pins. Plans and subject hashes matched the last comparison.
  Every light boundary passed. All 36 historical tight controls still
  failed for the native subjects. No success marker or route change.

## W09 / M10.6: branch-arm receipt producer and independent W12 readback

Linux x64, 2026-12-17. [Synthetic checks](../../tools/native_memory/README.md).
Evidence: `.tetra/native-baselines/20261217-receipt/` and `.cache/native-receipt-1217m/`.
The original `TestWriteBranchArmMemoryReceiptV1` and an additive capture
test passed. Before the Tetra build, the Go writer produced three fixtures
and the expectation files were bound to those bytes. See `reference.log`.

- The recovered compiler built the native comparison with empty PATH:
  `2c78cbc60c841da63d354c714a27fd58d88d9b0d3e7bd99277c094aa6fe11063`.
  The first directory enumeration failed despite the three files matching
  on disk. The final check reopens the directory, compares its identity
  and verifies all three names and types. No staging file remained.
- `final.tsv` and `audit.log`: all bytes and permissions matched. The
  ordinary binary streams, empty streams with an over-limit peak, and
  exactly 65,536 combined bytes with 64-bit counters matched. A missing
  stream, one excess byte, invalid bindings, incomplete waits, wrong
  limits and a shared directory failed. A duplicate attempt did not
  replace the original. Reusing the comparison directory exited 1.
  The native format check and fast preflight passed.
- The Go `validate-test-all-summary read-branch-arm-memory` reader
  returned identical observations for both producers, including all
  eight unavailable facts. Substituting a valid receipt of another
  size exited 2 with no observation. See `readback.log`. The result
  `bytes_verified` is not a test verdict. This does not port the reader,
  admit an exact run or connect the writer to the light observer.

## W12 / M12: read-branch-arm-memory in Tetra

Linux x64, 2026-12-17. [Reproduction](../../tools/native_memory/README.md#read-a-pinned-original).
Evidence: `.tetra/native-baselines/20261217-readback/`, `.cache/native-readback-1217n/`
and the three original reports from the preceding W09 comparison.
The recovered compiler built the standalone command. Driver SHA-256:
`b1ab5f8cc6bb518776adc3d2c8f4b90e1b6c1894c97a7640e133175fed4e9e4a`.

- The comparison used empty PATH and separate expectation pins. It matched
  all three reference reports byte for byte, including the over-limit
  observation and maximum signed 64-bit sample count. The checked-in
  example uses the same ordinary expectation with line breaks. Only the
  expectation digest changed in its report.
- The capture-only test called the original Go command with 11 refusals
  and help. Each native refusal exited 2 with identical stderr and no
  report. Help matched and exited 0. Cases covered invented executed
  rounds, same-size replacement, one sample, extra and duplicate fields,
  trailing whitespace, mode 0644, false file match, invalid base64, wrong
  expectation pin and a repeated argument. See `reference.log` and
  `audit.log`. Combined stream digest in the audit order:
  `4e63a32920f0a42c6441fcc754613483e5c0c53337ba5073517da07ccc8387d1`.
- The documented substitution exited 2 with a size diagnostic and no
  stdout. Native formatting and fast preflight passed. Review path and
  malformed-encoding differences before changing any caller. This verifies
  original bytes and scope only. It is not a port of the whole test-all validator.

## W05 / FULL-11: independent short and full executable maps

Linux x64, 2026-12-17. Evidence: `.tetra/native-baselines/20261217-peak/`
and `.cache/native-peak-1217p/`. The additive Go test `TestPeakExecutables`
used `buildBlockLocalSource` on the earlier 36 short and 36 full sources.
Ordered source digests reproduced the previous pins. For the ordered
case ID, tab, executable SHA-256 and LF, the new reference pins are:

- Short: `9f4e7e2224bf9c4b5b66da28b62a08179edc0cdfd0009654877e3db89294216b`.
- Full: `bb4a382147fab00394cd3077fc522d98adbd469939bf2e850f15757955683fc7`.

The original Go observer measured 600,037 short and 6,000,037 full
samples for the branch-arm case. The full result already differs by
one from the 6,000,036 historical pin. See `reference-short.log` and
`reference-full.log`. Neither the inventory nor the observer was changed.
The source and product digests are in `products.log`. These counts
apply to one leaf, not all 36. They do not admit the exact cold plan.

## W05 / FULL-11–12: compare live peaks on identical executables

Linux x64, 2026-12-17. Same evidence directories as above. The recovery
compiler built the [standalone driver](../../tools/native_memory/README.md)
with SHA-256 `c0bb986d6ab03cd5680a2a5a85aed6597e40cf0c1522317a7f0ab9931c79081b`.
With empty PATH, direct selection ran **one of 36** cases per tier:
`./compiler/tests/memory/TestBranchArmOwnedAllocationDropReleasesUnderAnAddressSpaceCap`.
Each pair used the same executable SHA-256. Both observers counted the
same samples. Peak RSS varied between launches. All peaks are in KiB.

| Tier and compiler | Samples per observer | Go RSS | Tetra RSS | Tight exit | Driver exit |
| --- | ---: | ---: | ---: | ---: | ---: |
| Short, Go | 600,037 | 368 | 368 | 2 | 0 |
| Short, Tetra | 400,021 | 140 | 152 | 0 | 1 |
| Full, Go | 6,000,037 | 372 | 360 | 2 | 1 |
| Full, Tetra | 4,000,021 | 152 | 144 | 0 | 1 |

- The reference observer is the original testkit function called by
  `TestPeakObservation`. See `reference-{short,full}.log` and
  `native-{short,full}.log`. The Tetra observer follows its own single
  child. It checks the file, reads back both limits at the first exec
  stop and retains syscall entries. Omitted returns need matching
  syscall and register proof. Threaded workloads remain out of scope.
- The first 64 MiB transient control failed before the exec stop when
  the cap applied to the parent image. Applying it at the verified stop
  matches the Go fixture. The plain and protected 4 MiB discard controls
  both showed resident peaks above 4 MiB and terminal samples below it.
  See `transient.log` and `audit.log`. The two runtimes differ.
- `full-go` stopped with status 143 and no manifest. A new attempt,
  `full-go2`, and `full-native` both failed the strict historical count
  check from `tools/internal/verify/full/exact.go`. The 6,000,036 pin
  remains unchanged. Both Tetra builds also failed the original tight
  control. Both exited 70 under the additional 12,288 KiB cap.
- `audit.py full-go2 full-native short-go short-native` checked each
  partial manifest, source bytes, executable identity, observer counts,
  controls and receipt fields. The private full observations used the
  same source and selected path. Neither asserts executed rounds or an
  image digest. The SHA-256 values for reference and native receipts are
  `1065111ec138fd67584a3d2bb9ecc9a7de80343aa4f6631e227981c55ebeb4e1` and
  `587a7b7106eba2c29a5988b83741183704d26fddb0e856cc0e3abd41b6dbbbbc`.
  Short wrote neither. No selected run published a complete manifest.
- An unknown selection and a wrong-tier executable map exited 2.
  Exact cold still refused before output with four unresolved areas.
  Ordinary cold forced light over full. `light-audit.log` verified
  unchanged plans, all 36 executable identities per lane, zero live
  counts and bytes, both refusal controls and all 36 native tight
  failures. Reference exited 0 and native exited 1. Manifest SHA-256:
  `e22646d1f45424387046254de320902ea2b2c39a526146d399b4d50bf6feb61c` and
  `1ef9a3b7f718b3303dbac3e51079701ca29da3531e9c0f07ec0f363568e9443b`.
  Formatting and fast preflight passed. No required caller changed.

## W09 / M10.6: light status fields and incomplete workloads

Linux x64, 2026-12-17. [Checks](../../tools/native_memory/README.md).
Evidence: `.tetra/native-baselines/20261217-light/` and
`.cache/native-light-1217q/`. The original Go testkit checks
`TestNativeLightSoakVmHWMParserV19` and `TestNativeLightSoakRejectsIncompleteV19`
passed all eight children. See `reference.log`. Before building, the six
parser rows from the Go table gave this SHA-256 for group, name, validity,
value and input hash, separated by tabs and terminated by LF:
`11536b82bcd1cc45b390c5a7e67285013f85d7750c655b43d03b8869f3bb58a9`.

- The recovered compiler built the sample check and soak driver:
  `2edc77f7eae8288369faf154a2ff06d0a0aa926b1c7d1e7386c0375c7fe68bfc` and
  `13c83f91081856572a5b197e4f9452867f4138da8af8d33709fd622638304e4e`.
  With empty PATH, `status.tsv` matched all 55 rows across three pins.
  Reporting a parsed zero as invalid changed just the zero row and
  exited 1. A live run still needs positive measurements. The native
  reader rejects duplicate fields and values above 2,147,483,647 KiB.
  Its stricter syntax and range are not a general Go parser replacement.
- A selected light reference run passed. Before any light workload, a
  zero exit without the boundary and a fork attempt each produced exit
  2 with empty stdout and a distinct required diagnostic. The fixture
  runs in the same private namespace as an ordinary subject.
- Formatting and fast preflight passed. The two ordinary cold runs
  used the same light plans and 36 executable hashes per lane as the
  peak comparison. All boundary checks passed. The original tight
  control still failed for every native program. See `audit.log` for
  both new refusals, 383 reference entries and 672 native entries.
  The reference manifest (exit 0) and failure manifest (exit 1) have SHA-256
  `73b1215a17a219ad41b6224a7a17a7430eb5d43ebd65c53ae63ad2cfc3bb9acf` and
  `a1e8eb8bebec191337d4e55cbe2ff27c09ceb84588644ed02df6c50d0ede8fe4`.
  No short or full result is attributed to this new binary.

## W07 / M09.2, M09.6 and COMP-07: real C peers

Linux x64, 2026-12-17.
[Driver and reproduction](../../tools/native_pilot/README.md#c-abi-comparisons-on-linux-x64).
Evidence: `.tetra/native-baselines/20261217-ffi/` and `.cache/native-ffi-1217r/`.
The reference passed all eight named children of four parents in
`./compiler/tests/ffi` without skips. See `reference.log` and `libraries.log`.
An additive capture test called the original `recordRoundTripSources`.
Before the native generator was written, the Tetra source (47,465 bytes)
and C client (41,952 bytes) had these respective SHA-256 values:
`4b935f56556ab6f48702d02c2feba7d0eae693b64cd4332df0c9d8fe7423399f` and
`64ef7f9f75da17f2e55fc56f12f0d9fe2f5b000cc10c9aace18b3e3b80aeb1a5`.

The recovery compiler `8ec16a90…` built the final driver:
`64b25338078d854c2b981bafe9d6fba858a29277a14f7961aa09f65df90d24f6`.
`audit3.log` checked both generated inputs, six existing files and four
parent or helper files. The separate `portable/` directory contained no
Go source or Git metadata. It was not a sealed namespace. Tetra and the
clients had empty PATH. System tools used `/usr/bin`: GCC 16.2.1 for the
C peers, Clang 23.1.4 for Win64 variadics, GNU objcopy 2.47 to convert
COFF to ELF. Tetra validated and corrected PC-relative addends and
rejected a damaged copy. Win64 here means a calling convention on
Linux, not Windows host evidence.

- `TestSystemCABIRecordRoundTrips`: on both ABIs the C client checked
  every byte of all 64 record sizes. Changing the last marker caused
  exit 64. Each linked object had 64 PC-relative relocations.
- `TestSystemCABIValuesAndVariadics`: scalar and record promotions,
  nine floating-point arguments and pointer writes ran on both ABIs.
  Changing the first argument caused exit 81. Six relocations per object.
- `TestNativeLibrariesLinkWithCC`: both library forms linked to the
  original C client. Changing the last packed byte expectation gave exit 3.
- `TestCInteropLibraryCallbacksBothWays`: static and shared clients
  exercised both callback directions and the pointer update. Changing
  the expected weight after the update gave exit 4.

The original eight cases ran at the default setting. Explicit `-O0`
and `-O3` added 16 native trials. All 24 originals exited 0 and their
24 controls matched. The wrong compiler pin and changed C input each
failed before creating output. In a private driver, changing expected
81 to 82 failed exactly the six variadic rows with identical link inputs.
Both runs retained all 129 process records. The local `verify.py`
comparison checked argv, streams, statuses, exact fixture bytes, corrected
objects, case coverage and all 674 entries per manifest. See `verify.log`.

- `portable/result/evidence.sha256` (exit 0):
  `40957b68724e0da0012406d963c07d360592ad8ed580dccac62253c237642b8f`.
- `portable/contrary/failed.sha256` (exit 1):
  `e2e27372608548cb6c86e2e5ce1d49627257b3d403db417b291a5a0329929b13`.
- Native formatting and fast preflight passed. No required caller
  changed. These comparisons still need independent review.

## W07 / M09.5–6, PAR-08 and M10.5: C boundary products

Linux x64, 2026-12-17. [Commands](../../tools/native_pilot/README.md#c-boundary-products).
Raw evidence: `.tetra/native-baselines/20261217-artifacts/` and
`.cache/native-artifacts-1217s/`. The original four parents passed all
eight named children and the formatter case in `reference.log`. Before
the native comparison, `TestCaptureFFIProducts` called the reference
compiler on the same fixture and retained its outputs in `reference/`.
Source and formatted bytes both have SHA-256
`78b823ed8ffe8b77d1ab798343f799d1cffe73a85d6c06f9054beb758b22a48d`.

The recovery compiler `8ec16a90…` built driver
`ca0979e819559098aedd8a56e0bc60fac45481f51a9a8315ad95f94166a47607`.
The source audit checked the added `c_ffi_test.go` pin. The product run
used an empty PATH and a private directory with just this driver and
the boundary source. It took the pinned bundled compiler as input.

- `TestFormatCInterop`: the first rerun failed because an extensionless
  path was not a source file. Both passes on Tetra filenames matched the
  Go bytes. Changing the alias or function pointer failed the syntax check.
- `TestNativeObjectFormats`: both producers' ELF, COFF and Mach-O objects
  passed the section, relocation and defined export checks. ELF also
  required all eight named sections and global, default-visible binding.
- `TestBuildCInteropBoundaries`: checked all three release entry points.
  The Linux product exited 0. Windows and macOS were build-only.
- `TestLinuxExecutableDefaultsToPIE`: default ET_DYN and explicit
  `--no-pie` ET_EXEC both exited 0. The default and release images
  matched byte for byte in Tetra. Separate argv and runs are recorded.

The read-only inspector accepted all nine native files. It rejected
three Go Linux images, even though the original tests passed. Their
three headers are all PT_LOAD. The existing native reader also requires
PT_GNU_STACK without execute permission. The native images have this
header with flags 6. Keep the stricter check and review this difference.
Neither inspector result counts as execution. See `reference.tsv`.

The damaged set changed the ELF section name, COFF relocation count,
Mach-O export, Linux entry, PE machine and Darwin type, then swapped
the two PIE products. Inspection rejected all eight, retained the
unchanged formatter row and exited 1. See `negative.tsv` and `verify.log`.
The live run checked short inputs, wrong targets and altered symbol
or entry fields in memory. The audit verified 13 launches, all 64
manifest entries and the previous 24 C peer rows and 129 exit records.

- `final/result/evidence.sha256`:
  `2fbf2b527553006e23ec04caa1f32c9e8332e7c95b0f486d424fdaa13cc25851`.
- `peers/evidence.sha256`:
  `0706488d4a6a952aab01c683a08e3d8c73212d7e25bf4ae66774a435e7ac69b9`.
- Native formatting and fast preflight passed. The reference lane
  remains required. System linker and cache checks are still separate.

## W07 / M09.5–6 and M10.5–6: system linking and release reuse

Linux x64, 2026-12-17. The [system mode](../../tools/native_pilot/README.md)
covers the five remaining parents in `./compiler/tests/ffi` for comparison.
All five reference tests and three linker subtests passed without skips.
Evidence: `.tetra/native-baselines/20261217-syslink/` and
`.cache/native-syslink-1217t/`. See `reference.log` and `final-check.log`.

The source audit rejected an incorrect second fallback in the generated
module. The corrected inputs matched all three original literals and all
six fixture files. The compiler pin is unchanged from the C boundary run.
Bubblewrap 0.13.1 ran each build and program with private scratch and no
network. The host supplied GCC 16.2.1, binutils 2.47, LLD 23.1.4 and
SQLite 3.54.0. Read-only access to /usr is not proof of a Go-free host.

The driver exited 1. Of 27 observations, 16 passed, five failed and six
remain blocked. No successful manifest was written.

- The formatter preserved `as free` twice. Without the sample file the
  program exited 11. With the file, math and SQLite callbacks it exited 0.
- The cc object, ld.lld archive and ld script products ran successfully.
  Only the script product of the two inspected contained `.probe` byte 3f.
  Changing the C global from 11 to 12 produced exit 3.
- The runtime object and malformed library requests failed without output
  products. Their messages lacked `authenticated` and `invalid library name`.
  Explicit `--linker internal -l m` exited 0 without a diagnostic and wrote
  `internal.exe`. The driver retained it without execution. The extra
  `-l probe` control failed with the expected reason and no product.
- The three linked images lacked ISA sidecars. Their internal opaque
  classification remains unverified. The shared-module release sequence
  returned 11, 22 and 22. The compiler's miss, miss and hit are unobserved.
  Neither absence of files nor program exits establish those six facts.

Readback verified all 153 entries and 32 launch records in `live/`.
`live/failed.sha256`:
`1e277ce9de1fcb877ee3bc2c1be81202031fd942bd7df45170a22d0acd0f2c0c`.
Both previous observation tables and all 142 exit records still matched.
The C peer paths and shared client binaries differ across directories.
Formatting and fast preflight passed. Keep the reference tests required.

## W07 / PAR-07, DEV-01 and END-03: reject incompatible linker inputs

Linux x64, 2026-12-17. Evidence under the previous run's `corrected/`
and `.cache/native-syslink-1217t/`. Keep the original failure above.

The Go rule in `compiler/driver/buildapi/native_link.go` excludes **all**
libraries with an explicit internal linker. The Tetra parser previously
excluded only custom ones. It now rejects the explicit conflict before
emission, while automatic selection still builds with `-l m`. The system
linker now identifies authenticated runtime inputs and rejects invalid
library names, including leading dot or dash. The two additional controls
exited 1 without a product. See `leading-dot.log` and `leading-dash.log`.

The same ABI driver, fixtures and arguments now pass all 12 refusal facts.
All five failed rows changed to passing. The other 22 rows did not change.
System mode **still exits 1**: 21 passed, six blocked. CPU receipts require
a verified CPU tier and internal linking. The development workflow report
uses the build step to label a warm build. Neither provides the missing
system-link facts. The reference tests remain required.

- `system/failed.sha256` (152 entries, 32 launches):
  `1879a3a54ae39521a10ee761a24eef8cb479b7d3fa65125f28b39e185945e6b1`.
  Both other FFI observation tables and all 142 exit records matched
  the earlier compiler. See `compare-ffi.log`.
- Format and fast preflight passed. The accepted native seed route
  (`bootstrap.sh --self-host -o`, `compiler-reference.log`) produced
  identical stages two and three. The direct bundled build matched:
  `747ffb0f3d80ce06669a08a0af12ba90fb99af05e17a52196fd38bab25df3d97`.
  Substituting only that reference identity in the original G dependency
  index (`b82a3b24…`) after reproducing the previous pin gave
  `97b612a7d1e71c9ec47cc7b4fa0126311f5c4c0155b7e8bc6e7d13757ed60f2f`.
  No case, graph or verifier pin changed. The new profile refused the
  prior installed pair without publishing a destination. Historical
  generation and memory comparisons still use their original compiler.
- `proof.log`, `.native-bootstrap-1797539340262528896-4148090/`: two
  clean builds and seedless recovery matched. All 48 source tests passed
  in each run. The missing libc and truncated compiler controls passed.
  Release: `accecbd95bde4db074b088354c5d47de3bf1ad559ff43c984184bff7c3a0ec06`.
  Proof: `9b471138fdca6904dc77c414698ab56976c096a725d7b02b0a4bb5c1b91da265`.
- `bare.log`, `.native-bootstrap-1797539449167512986-4150544/`: 34 installed
  checks passed. The recovered compiler also passed the 4 envelope and
  19 lifetime replies. Definition returned null before open, -32602
  after close and the original location after reopening. Independent
  readback verified the local manifest entries and raw lifetime frames.
  See `check.py` and `corrected-check.log`.
- `full.log`: four-worker isolated replay matched all 12,270 observations.
  Only the compiler digest changed from `a6589ad8…`. The 444 check and
  286 build differences remain reviewed. `full/replay/results.tsv`:
  `56f81586589295908a8ec33813bc3875b0fb9f03d91e291fec05e4e8345551fc`.
  This is not the full repository gate or a cross-host recovery claim.

## M04.2/8, W01 and DEV-06: restore multiple products before a fresh test

Linux x64, 2026-12-17. [Driver, fixture and commands](../../tools/native_generation/README.md).
Evidence: `.tetra/native-baselines/20261217-generation/`. Build, format,
fast preflight and independent audit logs: `.cache/native-generation-1217u/`.
The recovered compiler `747ffb0f…` built the isolated driver:
`8135ecf8e25fc951994d846f72e9b5523eb33a28db98eda53c44bef954499cf0`.
The coordinator and its v2 dependency format did not change.

- `source2.log`: the original attempt `1797539987071840309-4179563`
  passed one test of both imported modules. The two modules, an empty
  file and a path containing a space came from independent fixtures.
  The first generator failed to compile because the local array lacked
  an initializer. The corrected fixture uses static arrays.
- With the four disposable copies removed, `restore` reproduced all
  four under `production/products/` without writing the original paths.
  Two isolated runs read only the designated project inputs and emitted
  identical 201-byte streams. Both matched the pre-existing declarations.
  The driver used the declared paths and lengths for every frame.
  Production pin, recorded before copying the files back:
  `453c5db745822928e5e341f3a9d65b412b64db53ce7ad26907d1fe8a8c120799`.
- `proof/`: `prove` checked the pinned production and the live inputs,
  then independently generated both streams again. It launched a fresh
  source run, `1797540167670792240-4184113`, and checked it via history.
  Both complete passes had identical source, compiler, registry, inventory,
  dependency and graph identities. The proof includes both receipt hashes.
  SHA-256: `1ae086c74a69a9140e7445b466c91408e7f316a309f8b2b90d36f726466f104d`.
- `current/` matched all four products without a fresh test claim.
  `single/` repeated the old `8ec16a90…` comparison against attempt
  `1797531910241284000-3908497`. Every v1 field except the launch
  artifact digest matched. The driver and destination paths changed.
- `audit.py` and `readback.log`: all eight controls lacked a success
  receipt. A bad pin, damaged second stream or altered stored product
  failed before generation. A duplicate path, missing final frame or
  wrong last byte failed after a zero generator exit without restoration.
  A live test failure and an equivalent passing test with changed source
  both prevented a proof. Formatting and fast preflight passed.

This records a new local production and subsequent test of the same
bytes. It cannot identify the original producer of historical bytes or
authenticate a reviewer. The source run is outside the generator namespaces.
No required caller or retirement decision changed.

## W02 / W13, M11.5 and M13.2: CLI arguments and changed-file formatting

Linux x64, 2026-12-17. [Native actions](../../tools/native_preflight/README.md).
Raw evidence: `.tetra/native-baselines/20261217-preflight/`. Logs:
`.cache/native-preflight-1217v/`. All five reference parents passed without
skips (`go.log`). The script and four CLI test file pins matched. The
native driver was built from the same sources as the corrected compiler:
`8fca09f15de0c9dfbe6dadb7f38fa0d7e8b9e0e284675006534206abf8b740ff`.

- `old/`: the previous compiler required a Capsule for the exact
  `run --release -g -- alpha --literal "two words"` case. It failed even
  with the reference empty main function (`try.err`). The Go resolver
  chooses main.t4, then main.tetra, for an omitted loose source. The Tetra
  command normalizer now does so before appending guest arguments. It
  leaves explicit operands and discovered Capsules to project resolution.
- `trial2/`: 14 launches passed. A private parser probe saw release
  variant 2 and debug 1. Removing each flag independently cleared the
  corresponding value. The compiled application returned the three
  reference lines exactly. An empty argument survived. The bundled
  compiler preferred main.t4 over main.tetra, named the missing main,
  rejected a directory without a manifest and a broken Capsule, and
  ran the declared entry instead of a competing main. The explicit
  legacy run left no app. The original default build produced an ELF
  program that exited zero. A wrong compiler pin created no destination.
  CLI evidence: `ca0eb3fa90ac2132916fe6257c7690317c37ee47289dc16f92bfefb00fb89cd7`.
- `format/`: the six changed sources under lib and examples passed.
  `bad-format/`: plain porcelain collapsed the new directory; requesting
  all untracked paths exposed a seventh file with a space in its name.
  Both formatters rejected it with the same diagnostic. `batch/` selected
  66 paths. The first batch failed and the second passed. The action failed
  without a success manifest. The 60 disposable inputs are in `format-inputs/`.
  Format evidence: `3af9d07cfd3333df8d2f21725b028ee868ac474e2c52f3ad8d1f2ffbc0bab01a`.

The accepted fast gate passed. Its separate clean-tree control exited 1
on this dirty checkout. Both native actions used an empty PATH. Formatting
needs Git. Neither result proves the absence of Go on the host. Go checks,
line limits, clean-tree policy and remaining preflight work stay required.

## DEV-01 / END-03: recovery after the default input fix

Same paths as above. The independent seed bootstrap (`reference.log`)
matched the direct build and both final stages:
`2d750f02ea2aa66681e6a4d2f0f9333c7272af5510e983b31d1b0603015b0981`.
Replacing only the compiler field in the checked G dependency index
(`b82a3b24…`) reproduced the prior pin and gave the new reference pin
`65b65dc74623e110512e5ffb97506f2cd98ce6c260dd5df484ddd8dcd16ed58f`.
The previous installed pair was refused before publication.

- `proof.log`, `.native-bootstrap-1797541175235330959-32524/`: two clean
  builds and seedless recovery produced identical releases. All three
  source gates passed 48 tests each. Both refusal controls passed.
  Release: `d021f229cbe2ef1b3bba90ec9227078af66aff60d970763ca48e8d5a5b7ab60f`.
  Proof: `7b143a2a9233e39a52c2323f1ba96b378a3f95587f1dc9019442cb38e16274f3`.
- `bare.log`, `.native-bootstrap-1797541293112338313-38085/`: the recovered
  pair passed 34 installed checks. See `review.py` and `readback.log` for
  the independent readback of local evidence and source test totals.
- `full.log`: isolated replay matched all 12,270 observations. Only the
  compiler field changed from `56f81586…`. The 444 check and 286 build
  differences remain reviewed. `full/replay/results.tsv`:
  `6e4eb5d710a4a38e953584e995446ac3b696ba5b696f7cacc982d1a93bc5dd34`.
- `generated/`: the recovered compiler reproduced the four original
  outputs and both 201-byte streams. The previous profile still compared
  its original attempt. The new proof linked `1797541474585833800-61649`
  to the fresh passing attempt `1797541508428100029-62403`. Proof:
  `e9b0ac48a9a6476af01d7056217aba8fb1b54f44f3b1e1221038f45841b2a328`.

## W02 / DEV-03 and DEV-04: self-host command flags

Linux x64, 2026-12-17. [Reproduction](../../tools/native_preflight/README.md).
Evidence: `.tetra/native-baselines/20261217-flags/`. Logs and independent
readback: `.cache/native-flags-1217w/`. Tool `dev2`:
`7c51ec5d01b5320d8ebb35a2a8bbc4672fdfd33ab95d373257d0b0532f659f15`.

The first run below this checkout failed at seed call 5 with
`unexpected compiler asset digest` (`live.log`). As with the Capsule
scope probe, the seed embeds the previous standard index pin. The new
driver stages the exact index from `fa82e37fb` beside the raw seed,
plus the library index and eight providers from the verified bundle.
The seed independently enforces its pins. No compiler or catalog changed.

`live2/` passed 23 seed and 40 bundled calls from the pinned JS fixture.
Two extra calls built and exercised a Tetra PATH decoy. The reference
audit and source formatting passed. `review.py live2 dev2` checked 421
hashes, fixture bytes against JS literals, both argument lists, working
directories, environments, exit records and streams. Manifest:
`916009cd538facced848b7458e48444cbf8e02cfb417312597160386b16284dc`.
Substituting the current index or the bundled compiler for the seed failed
before call one. A disposable driver expecting the decoy result failed at
call 64. None published a success manifest. This is a source comparison,
not an observed Node trace. The seed PATH was empty. No caller changed.

## W02 / FLOW-08: isolate both CLI actions

Same evidence roots. Empty PATH alone missed a dependency. In `isolated/`,
the raw seed lacked its heap at call 5. Adding the heap exposed its parts
(`isolated2/`), then the fault runtime (`isolated3/`). `isolated4/` passed
after staging all 24 inputs. Their ordered digest rows are pinned from
`fa82e37fb:tetra-compiler/runtime/toolchain.index`, independent of the
candidate. The stale index control exited 1 in the child and parent with
no seed launch, second action or success manifest (`stale/`).

The first byte comparison found different Todex signers and signatures
in the two fresh caches. The Tetra action now authenticates each file,
rejects its truncated form and compares the complete payload across stages.
The original containers remain in the private results. Do not export caches.

- `dev7`: `2f6b3bc2c3c4aa74e061240266f186c64faee28920802f99627bedbb9bbbef76`.
  `isolated5/`: 65 command launches and 14 CLI launches passed in separate
  namespaces without the checkout, Git, shell, Go, Node or old helpers.
  Parent: `baa75dc018ecdc1d7d1592719ee1841cd3306db7344afea502dbe85967cdb740`.
  Flags: `2693550a6270433272e596a16bf9faeef3d91374d2e06491ba279f8b11c2d84b`.
  CLI: `d6de6fc9e4519f5cef0646c06aae85443cd12c8a4bbbfb359c39d4a0230a87d8`.
- `review.py isolated5/flags/results dev7 isolated` (`compare3.log`):
  all 65 launch records matched `live2/` after root substitution. Executables
  matched byte for byte. Independent Ed25519 verification accepted all four
  containers with different public keys and one payload:
  `1d23d4868717b14ea16d3b7a0fc4e71160a9e6cc74be89ae9a4cdfda848b92b4`.
- The separate changed-file action with `dev6` passed six files in one
  batch (`format.log`). Driver source formatting and the accepted fast
  preflight passed (`preflight.log`). This is partial FLOW-08 evidence only.
  No claim about the complete required profiles.

## W07 / M10.5 and DEV-03: desktop format checks on Linux x64

Same evidence roots. [Reproduction](../../tools/native_preflight/README.md).
`desktop/` failed at the first shared build because the explicit `-I .`
needed the HTTP request-line module in the private tree. The action now
stages that pinned file without changing the original search flags.

- `dev9`: `1ef9a72398f19ad0da99b96dbdc8315e41bc5f7a5e4e4c9d766bfee8e9f544a4`.
  `desktop2/`: 24 launches passed. The four original desktop profiles
  produced 12 distinct images. LLVM read the COFF headers, imports and
  sections and the Mach-O bindings. The Tetra reader checked layout,
  permissions and 68 page hashes. All target labels were present.
  Evidence: `5c15051cb54bdf6fe6d324ecfff640f92dbcd8609a77e0332d6929652dad4f18`.
- `desktop.py` independently verified 140 hashes, argument and exit
  records, 16 raw PE sections, Mach-O commands and the page hashes
  (`desktop-check.log`). The Tetra controls rejected a synthetic writable
  executable section, wrong CPU, truncated file and altered entry-page
  byte. Restoring the byte restored acceptance on all eight Mach-O files.
  Replacing the first source stopped before any launch (`stale-src.log`).
  Neither failed run published a manifest.
- The expanded reference audit, formatting and accepted fast preflight
  passed (`audit9.log`, `fmt9.log`, `preflight9.log`). After sharing the
  input staging helper, `isolated9/` passed both actions again. Independent
  readback matched all 65 normalized launches and executables (`compare9.log`).
  Parent: `bbef6e8f8ddccd845d0dd60cfc28be02fc8c1c2ed6bbdfd91a4637cc1859f5d9`.

This compares the pinned script assertions, not an observed Node trace.
These are cross builds, not Windows or macOS execution. The original script
stays required.

## W12 / M11.5 and M13.2: line-length migration check

Linux x64, 2026-12-17. Evidence: `.tetra/native-baselines/20261217-lines/`,
`.cache/native-lines-1217x/`. The legacy Go entry handles fast preflight
and the CI ratchet. The changed-content path uses a different package,
including a different root list. The native migration action does not
accept that mode or strict authority flags. No callers changed.

- 16 focused Go reference tests passed without skips. The first native
  run matched the passing ratchet report, but without the baseline it
  missed 43 violations. All were URLs. The Go registry initializer replaces
  the original regex and also changes the table of approved exceptions.
  The new URL matcher requires the actual prose or table form.
- The private Go test overlay exported the initialized 24 file and 39
  block exceptions and the sorted input hashes. It also ran the narrow
  URL test (`export.log`). Frozen catalog:
  `d1b1fcfcf9c8698ad136bca8cfdeac57b9e9ec1ce48546ae7a85bb67ba2d4100`.
- `lines2`: `fa250e74827f1e8bc3df36ef6295eebea3f4e603d956de70f0cac23b7b053e87`.
  All eight non-doc roots plus docs/testing, docs/architecture and docs/spec:
  the same 7,452 files and hashes in `go.nul`, `first2.nul` and `debt2.nul`:
  `cd6dc15a350bbe812f879efd725c01d87352f88ead07f4c85d0b36b0e11aad14`.
  With 5,857 baseline rows both passed with 33 manual ignores. JSON:
  `9bc51dedc0375e0a46fe730fd6db32d4950c1552aee08e8c5af47ec2cc5b5cd5`.
  Without the baseline both failed with the same 5,419 ordered violations,
  including paths, lines, lengths and hashes. JSON:
  `d4e771ff4d84f5bafd45e8f57cb4c8a24b611cf70b6dc2704ea30afcc62319fb`.
  These are scoped comparisons before adding this receipt, not evidence
  for an unrestricted documentation scan. The reference audit and source
  formatting passed.

### DEV-07 and FLOW-02: line-length failure controls

Same paths. `lines4`:
`ed22f0cc1fcd4719dd360bfb256d164d718c8926694f69d0b2ee71f1fc7f88f5`.
The native controls create two private nine-root trees and run the compiled
validator with empty PATH. One baseline entry admits two identical lines
in the same file, including CRLF and a missing final newline. A copy in a
different path fails. The clean tree has three manual ignores. The changed
tree has ten new violations across all nine roots, including an escaped
duplicate JSON key, numeric overflow, a URL assignment and a malformed
checksum. Neither a different baseline schema nor an escaped duplicate
schema key can approve it. Missing ratchet input is a usage error.

The first comparison found two diagnostic differences (`go-controls.log`).
After the fix, all five codes and both raw streams matched Go on the same
trees (`controls2/`, `go-controls2.log`). The private overlay calls the
original entry directly. Its updated source hash is
`7ce925c99bf7113f963f41f7480ea6c0f9e8483b93e307ef035586b38d71a58d`.

### W12 / FLOW-02: compare CI baseline updates

Same paths. [Reproduction](../../tools/native_lines/README.md).
The separate update mode checks both v1 and compact v2. It rejects growth
of the total, not individual fingerprint increases. It aggregates repeated
fingerprints and sorts distinct path hints. The unchanged checked-in
baseline matched Go at 5,857 previous and candidate rows (`same.log`,
`go-same.log`). Equal-total replacement, moves, growth, shrinkage, zero
occurrences and an unknown field are covered by the expanded controls.

The initial depth control rejected a JSON document accepted by Go
(`limits/pass.err`, `go-edge.log`). Value depth 256 can contain an empty
object or array but not a further child. The native classifier now checks
that boundary without modifying source bytes. A missing comma before
an empty array remains invalid. Both malformed documents count toward
the twelve violations in `limits2/debt.err`.

- `lines8`: `11bb5922b2964f60ee631e3a0d4580362a3f421969a8c30a26163a26dc81b463`.
  Audit, formatting and ten supervised controls passed. The overlay
  matched all 10 codes and 20 streams on the same default-root fixtures.
  `go-limits2.log`: `1d194453fe3fe9fe76155578aef02c4dc075bf5cc96d70ab66124d965313cffa`.
  Overlay test: `c30153aa4df08019e8a965a19b0bfaa7fb6a4982e94f80cc5007ecda6f2fc4a4`.
- No automatic CI revision selection or one-time bootstrap exemption was
  ported. Strict authority, changed-content, full coverage and required
  workflow evidence remain open. Empty PATH is not filesystem isolation.
- Final scoped comparison before this receipt (`final/check.log`): `lines8`
  and the reference selected the same 7,453 files with identical hashes.
  Inventory: `6bd41ea89c4cd341d6fb3e234b52899dd29f8ed33fdc95bfe163639930170291`.
  The catalog matched the initialized export. Both JSON hashes above held:
  exit 0 with the baseline and exit 1 with all 5,419 violations without it.
  Fast preflight passed (`preflight.log`); the working tree is not clean.

## W02 / M10.2: definition across independent document lifetimes

Linux x64, 2026-12-17. [Commands](../../tools/native_editor/README.md).
Artifacts: `.tetra/native-baselines/20261217-lifetime/`.
Logs: `.cache/native-lifetime-1217z/`. The recovered compiler `2d750f02…`
built `editor2`: `05431a8d9bde9f4e1f974988ec169210b011f17f6691faabec08c34b98f60791`.

- The original 4 envelope and 19 lifetime replies passed. All 16 additional
  replies passed in an isolated process. With two identical buffers and a
  third never-opened URI, closing one twice and a late change left it closed.
  Definition returned -32602 for each closed document and null for the third.
  Reopening one moved its definition from line 2 to 1 (zero-based) and did
  not reset the other. The native server and contract needed no change.
- The inspector accepted the unchanged stream and rejected four wrong
  answers: error for unknown, null after close, reset of the other document
  and stale location. Independent readback confirmed exactly one changed
  frame per control, the same IDs and valid byte lengths. Before and after
  adding controls, all three server inputs, outputs and exit records matched.
  `protocol2/evidence.sha256`:
  `9671a88debf29134cff692840dc69d0f74b7cf1b0c65a0760dc6dee98da295ec`.
- The two existing live sessions passed (17 and 12 replies). The edited
  program exited 42. `session/evidence.sha256`:
  `da8cd80958af465c3cb16a4bf71e5d3b2b55979feeaecfa6f85ee727cd2432d8`.
  See `readback.log` for local manifest checks. The legacy Go server deletes
  the URI on close and returns null on a missing definition lookup. Preserve
  that reference separately. The self-hosted policy follows the CLI contract
  and `testdata/selfhost/lsp.mjs`. No comparison was reclassified.
- Source formatting and fast preflight passed (`format.log`, `preflight.log`).

## DEV-07 / W12: core imports and compiler boundaries

Linux x64, 2026-12-17. [Commands](../../tools/native_boundaries/README.md).
Private binaries, overlay and fixtures: `.tetra/native-baselines/20261217-boundaries/`.
Logs and inventories: `.cache/native-boundaries-1217q/`. Recovered `2d750f02…`
built `check2`: `020f7cad7bb392c514a8454e3ba37c65c15fcf87a2c0285d8edacfed1b006cc8`.

- Both named dep-lint tests and native controls passed (`reference.log`,
  `controls2.log`). A cyclic fixture with an unrelated prefix passed. The
  rejected tree exited 1 with both the Surface module and import errors.
  See `fixture/`, `cycle.out` and `negative.err`.
- All 100 core sources passed the original checkCore. Path, original
  SHA-256, module and ordered imports matched the Tetra inventory exactly.
  `core.tsv`: `7fe71cb134120665ba25e46dd59c2c7d82eed3f93819357be8c93ab5dd0a8984`.
- The original Go parser rejected 26 of 543 Tetra compiler files. The
  full-file comparison still fails (`export.log`); all 517 successful
  rows matched. A separate header-only comparison masked comments and
  parsed the original module and import lines with Go. All 543 rows
  matched the Tetra lexer. This does not resolve any full-file failure.
  `headers.tsv`: `d996da1e42b2bc815c3375a93daf97e08193b52c0a3d0411d517e9c6f0b7ade1`.
- **Compiler boundary check failed.** Applying the existing limits to the
  self-hosted graph found four frontend modules reaching codegen and 30
  sema modules reaching link. Eleven paths are direct, including
  `frontend.expression -> codegen.sha256` and `sema.physical -> link.image`.
  The original Go breadth-first search on the same headers gave identical
  sorted diagnostics. `compiler2.err`:
  `fa2f561f6486aa55bb48db93eaea4ad7b08f29e0b777c1614caa5abea5503f4f`.
  See `headers.log` and `readback.log` for overlay identities and counts.
  The current preflight checks the Go compiler graph. Its success cannot
  approve these paths. No caller, policy or exception changed.
- Formatting and fast preflight passed (`format.log`, `preflight.log`).

## DEV-07 / W07 and W12: separate compiler layers

Linux x64, 2026-12-18. [Commands](../../tools/native_boundaries/README.md).
Artifacts: `.tetra/native-baselines/20261218-layers/`. Logs and inventories:
`.cache/native-layers-1218a/`. No boundary, exclusion or caller changed.

- The previous graph and every listed source digest matched before edits.
  Shared byte and JSON writers now live in runtime. The link modules
  re-export their public names, so all consumers share one cursor and
  one writer state. The first build hit the seed import limit. Removing
  five unused imports fixed it without changing any limit. The output-only
  build matched the previous compiler and eliminated all 30 sema paths.
  `output.err` still reports the four frontend paths.
- Inline assembly and the ABI share the same address encoder. Only the
  x64 backend expands the private allocator template, after checking the
  process heap and stack delta. An application calling the intrinsic
  directly still failed with the same JSON diagnostic and no product
  (`forbidden.err`, `forbidden-old.err`).
- Both the original checker and the new one agreed with a separate Go
  header reader on all 545 files, hashes, module names and ordered imports.
  The reader now handles multiline public imports. The same breadth-first
  search reported zero forbidden paths. All three inventories:
  `3a2ca3f645778930fe70ff2fa97b947b3e424f35f0d4bb66fda6fe1b3451a2bd`.
  Header overlay: `9502cc0f6977b1abb8aa4c50fda9275299178a20302e578b3f87e41977bbb5cf`.
  This comparison covers imports, not the full-file parser differences.
- `check controls` and the separate output and operand client passed.
  `negative/` reinstated both rules, one through a public import. The
  checker exited 1 and named both paths (`negative.err`). Format and fast
  preflight passed. The Go code and pinned source cases were unchanged.
- The accepted native seed bootstrap (`reference.log`), the direct build
  and a self-rebuild matched:
  `e6df8be85ce26cf5f21aa66a32a8a06afd7b2afe2ce8ff5adcbb0ba3d2004a28`.
  The prior compiler reproduced the pinned verifier. Only the compiler
  field of the original G dependency index (`b82a3b24…`) changed after
  reproducing the previous profile pin. New reference dependency digest:
  `86ac4c3cfaef286092839548a000f8074fc6e6684a80c7d027be08b84d28f8b2`.

### DEV-01/02/08 and END-03: recover after the dependency split

Same paths. [Bootstrap](../../tools/native_bootstrap/README.md#isolated-comparison)
and [replay](../../tools/native_parity/README.md#isolated-linux-x64-replay).
The verified raw seed rebuilt the prior driver byte for byte. The old
installed pair failed the new profile before publication (`refused.log`).
The profile preflight passed.

- `proof.log`, `.native-bootstrap-1797545473436689307-164005/`: two clean
  builds and a seedless recovery matched the accepted compiler. The
  missing libc and damaged compiler controls passed. Three fresh source
  gates each passed 48 tests. Release manifest:
  `7a04ea926246328ebe2e524ff3ee67d53b465e7e0b17c326ff2f37bbeae7c58e`.
  Proof: `44941047f7725d1f9376e0e23b1260e468d485a45d47d6502e5bdacc34030792`.
- `bare.log`, `.native-bootstrap-1797545555903483855-166393/`: 34 installed
  checks passed. Independent local manifest readback verified 62 proof
  and 156 installed entries (`readback.log`). Installed manifest:
  `44c827fa18a963c72dc4a6e62f9352e855de0937e2f469217e8130eb58c4889e`.
- `full.log`: isolated four-worker replay matched all 12,270 observations.
  Only the compiler line changed from `6e4eb5d7…`. All 444 historical check
  and 286 build differences retained the original dispositions.
  `full/replay/results.tsv`:
  `57a52bac20c78b69a17de3a4aba0e57802467f4cbba8dde2cdaeb50737630e59`.
  This proves neither execution of extracted products nor another host.

## W02 / M10.2: definition after the compiler layer split

Linux x64, 2026-12-18. Same paths as above. [Commands](../../tools/native_editor/README.md).
The accepted compiler `e6df8be8…` rebuilt the previous editor driver byte for byte.
No change to the server, CLI contract or test expectations was necessary.

- `editor-protocol.log`: 4 envelope, 19 lifetime and 16 distinct-document replies.
  A definition request returned null before opening and -32602 after closing.
  Reopening reset that URI only. One unchanged control passed; four changed replies
  failed. `protocol/evidence.sha256`:
  `dd29455790c6d4ef42d2d1a845ed6f5f51878c96fb19923c03477f2ec8094392`.
- `editor-session.log`: 17 and 12 replies passed. The edited product exited 42.
  `session/evidence.sha256`:
  `871607201672b9e75aaf11e18f846d8928085c1751c45405e93803eead7c4cdd`.
  All five server inputs and both output streams matched the prior captures.
  Local readback verified 46 and 50 entries, excluding the three host paths
  per manifest (`assembly-readback.log`). The Go reference remains separate.

## W07 / COMP-07: inline and global assembly

Linux x64, 2026-12-18.
[Commands](../../tools/native_preflight/README.md#inline-and-global-assembly).
Artifacts: `.tetra/native-baselines/20261218-layers/`. Logs: `.cache/native-layers-1218a/`.
The same accepted compiler and raw seed as above used the original seed index.
The audit pinned `assembly.mjs` and its 46 source records separately.

- `asm.log`: the first reader required an addend after every relocation.
  ELF32 REL ends at the symbol, unlike ELF64 RELA. Both now pass. The
  freestanding builds also overwrite the object at its original path.
  Source readback found six missing final LFs in the first export. Restoring
  the LF added by the rejection helper changed no expected diagnostics.
  The last readback checked both module endings (`assembly-source3.log`).
- `dev4`: `3253dc034680bbb484e124be0a5f62d2420eca4f110ce67adc544ab006b160cc`.
  `asm4.log`: 142 launches, including 28 x64 executions, 10 direct Linux i386
  executions and both C clients. All 14 reordered builds matched byte for
  byte. All 36 refusals matched their reason and left no product. Four
  relocation checks passed. The build-only freestanding entry points
  matched `_start`: x64 0x2011a0, i386 0x4010fd.
- `asm-negative4.log`: replacing the fixture with a single case gave exit 1
  before any launch or success manifest. `assembly-readback4.log` verified
  all 995 entries, including arguments, environments, streams and statuses.
  `asm4/evidence.sha256`:
  `9400733ec10baa2c29fa4e3db765ff20cb858715a597b96fa6b425bf6286d533`.
- Before the fixture-only correction, shared seed staging and command
  capture passed 65 command and 14 CLI calls under namespaces (`isolated/`,
  `dev3-isolated.log`). The assembly action runs outside those namespaces.
  The audit, formatting and fast preflight passed (`assembly-preflight.log`).
  No Node trace, emulator comparison, other host or caller switch is claimed.

## W07 / M10.5 and DEV-03: small, kernel and large code models

Linux x64, 2026-12-18. Same paths and compiler.
[Commands](../../tools/native_preflight/README.md#freestanding-code-models).
No change to the self-host gate. No kernel module loaded.

- `dev6`: `0ac6bc3c782eb226c29270a76c573b0657044968d77d0c221ff1cab61c3cad33`.
  The source audit passed. The three staged sources and two generated
  files matched the original inputs. No seed comparison applies here:
  `code_models.mjs` invokes only the bundled stage.
- `models2.log`: 32 launches. All six Tetra objects passed the relocation
  and disassembly checks. Both kernel objects used the return thunk.
  The ring had five local function bodies. All three linked C clients
  exited zero. The large image placed code at 0x100000000 and data at
  0x120000000. The separate kernel image entry was 0xffffffff80000000.
  All five incorrect option sets failed for the expected reason without
  a product. Reader controls rejected a return, vector register, wrong
  relocation and global symbol where a local body was required.
- `models-negative.log`: changing the Tetra API source failed before any
  launch or success manifest. `model-readback.log` verified 211 entries.
  All 32 argument lists and streams matched before and after adding
  specific diagnostic and loaded-address checks. `models2/evidence.sha256`:
  `a4a84519892fcaaf6e01cea652cfefbe97ae8023e93594613af4c0f8414dcd4e`.
- Shared fixture staging passed all 24 desktop launches (`dev6-desktop.log`,
  140 entries). This remains build-only evidence for the desktop targets.
  Format and fast preflight passed (`model-fmt4.log`, `models-preflight.log`).
  Host tool isolation, original Node process traces and independent
  retirement review remain open.

## W02 / M06: Capsule policy differences at the CLI boundary

Linux x64, 2026-12-18. Same paths and compiler.
[Commands](../../tools/native_preflight/README.md#capsule-policy-through-the-cli).
The audit now pins the Go parser and both native control files. No parser,
contract, fuzz result or required caller changed. The new `capsule` action
also runs as the third child of the local `isolated` comparison.

| Input | Go parser observation | Installed native CLI | Reason to retain the refusal |
| --- | --- | --- | --- |
| ID `tetra://` | Accepts prefix alone | Invalid ID, line 2 | No package identity |
| `source ../outside` | Drops root | Invalid path, line 4 | Avoid silent fallback |
| `entry ../main.t4` | Keeps entry | Invalid path, line 4 | Keep entry in the project |
| Two entry fields | Keeps last | Duplicate, line 5 | Avoid overriding the selected program |

The Go observations come from the original parser comparison, not Go CLI
execution. See [manifest.go](../../cli/internal/cmd/capsule/manifest.go) and
[capsule.t4](../../tetra-compiler/driver/capsule.t4). The CLI maintainer and
an independent reviewer still need to decide each disposition. Keep the
four rows out of matching counts.

- `dev7`: `20ba3b45ff4d4f301d6990adf755e1c8e27a924777885c2b1d1400f249093184`.
  Direct and isolated runs each passed 16 calls. All four inputs matched
  the parser controls byte for byte. Project information, implicit check
  and build failed with the exact diagnostic despite existing alternatives.
  No refusal left a lock or product. The valid project selected the same
  second entry and its executable exited 42.
- `capsule-readback.log`: all 121 entries in each Capsule manifest verified.
  Normalizing only the scratch root gave identical arguments, environments,
  directories, streams and exit records. Executables matched. The previous
  65 command and 14 CLI argument lists, streams and terminal statuses were
  unchanged. `isolated7/evidence.sha256`:
  `d47e93a36a3042a77dbe11642f629be06b44055db65de2d6b94ddcc19969e36a`.
  Nested `capsule/results/evidence.sha256`:
  `051082e5efb9b8a8c4b6a4382a3b27d5a2a01bcc3e3af8b7987c0bdf2d732637`.
- The reference audit, formatting and fast preflight passed
  (`dev7-audit.log`, `capsule-fmt2.log`, `capsule-preflight.log`).

## W01 / M08.1–3, M08.6: installed native routing and rollback trial

Linux x64, 2026-12-18. [Commands](../../tools/native_launch/README.md).
Private tools and stores: `.tetra/native-baselines/20261218-routes/`.
Logs: `.cache/native-routes-1218b/`. The previous recovery supplied
compiler `e6df8be8…` and coordinator `a1480dcf…` without rebuilding either.
No existing launcher, reference gate, bootstrap package or CI route changed.

- Launcher: `02811248226eca5f45c9a6e029fafd08b8bfeb123ed84e707aed17a1c3801d17`.
  Workflow: `6742acc6661b2f6fe0d31d9114f08a247b4d242f331b58b83917fba05eab32ce`.
  Driver: `74e0b2f36bd41db7af3a0fced716a88e25e2bb8f45c43199a1e8442393668444`.
  `trial.log`: 15 isolated calls. The compiler still ran its standalone
  test with the coordinator missing or mismatched. A valid decoy in the
  project and on PATH did not repair the missing installation. A mismatched
  compiler, general Verify, overrides, duplicate flags, incompatible modes
  and an unsupported filter all refused without creating a store.
- `trial/{direct,installed,alias,wrapper}/commands/`: 13 captured commands
  each, two workers without cache. All four exercised the six actions.
  The registry, input hashes, selection, outcomes and failure boundary
  agreed. The direct rollback read identical history then replayed the
  failing input into a new record. Damage to the original image yielded
  exit 2 and no stdout. No Go program entered these namespaces.
- `trial/evidence.sha256`:
  `0d464e79e0038ed68cb62a6258004f9087ba7be1e24eb80fa3ee3182fcf65234`.
  The first reader expected v3 for full runs. The record contract uses v2
  for full graph runs and v3 for affected runs. The corrected checker
  `a3cbeabbbbe44d174ef83286ee599deab920a06f4e88aabd5a28f9070c9452ac`
  verified 510 entries, 52 requests and all 32 reports (`check2.log`).
  It accepted a genuine failing report and rejected an omitted row,
  swapped outcomes and a changed manifest pin. See `readback.log` for
  the separate local comparison and unchanged 65, 14 and 16 CLI calls.
- The original six-action [pair procedure](native_w01.md#reproduction)
  ran again against the pinned Go reference `08560fd5…` with this compiler.
  Each profile matched 13 reference and 13 native calls including rollback.
  Two jobs, no cache (`pair.err`):
  `5da55a2ea41d079e9346cc7d056e7b1017faaa5b11a7880d6e46ca71d0900259`.
  Four jobs with cache (`cached.err`):
  `2b01b463b4e58327d94829014195b1939670e7f15d003f6ec77809019068c0d3`.
  These reference runs are separate from the installed trials.
- Fast preflight passed before and after the trials (`preflight2.log`).
  The installation needs a trusted, quiescent directory.
  The compatibility executable exercises
  the proposed argument shape, not the existing repository script.
  Promotion still needs independent review, installed package rollback,
  production entry point comparisons and CI profile evidence.

## W01 / M08.2, M08.6: isolated installed source suite

Linux x64, 2026-12-18.
[Reproduction](../../tools/native_launch/README.md#compare-the-sealed-source-suite).
Same logs and private tools as above. Driver `dev2`:
`ed984290b1f8567e85e1049e844e64134ac45dcce5bc374cd0ecb35f2f76d437`.
Proof: `20261218-layers/.native-bootstrap-1797545473436689307-164005`.

- `wrong1.log`: changing the launcher pin refused before any child launch.
  Format and fast preflight passed (`format2.log`, `preflight3.log`).
- `suite1.log`: six separate namespaces. The first used the original
  source manifest and a private registry minus only S048. The installed
  command identified `engine_text_test.t4`, exited 2 with empty stdout
  and issued neither report nor receipt. This tests a registry omission,
  not a missing row in a successful CI report.
- Direct source gate, three installation names and direct rollback each
  passed 48 ordered cases across 24 files, four jobs, no cache. All five
  agreed with the approved compiler, inputs, registry, inventory, graph
  and dependency pins. Every stored report matched its own receipt. No
  checkout, reference executable or previous report was mounted.
- `suite-readback.log` checked 82 paths and all 240 identities and
  outcomes. `suite1/evidence.sha256`:
  `cf961987019092445103184a1838f9c3794c0694b4f38b79b66cc024b07c5829`.
  The CI profiles, wrapper script and independent review remain open.

## W01 / M08.4–6: source-only CI comparison before any switch

Linux x64, 2026-12-18.
[Commands](../../tools/native_preflight/README.md#source-only-ci-comparisons).
Same proof, private root and log directory as above. `dev3` and formatted
`dev4` both hash to `111cd66dbbd638534fd34888b1c963318c09b6ba56e8daca14ac9112b28e98b3`.
Updated audit, wrong reference pin refusal, format and fast preflight passed
(`audit3.log`, `wrongref.log`, `format4.log`, `preflight4.log`).

- Native `ci1` ran first. The separate dynamic Go reference could not
  load `libresolv.so.2` in the namespace (`ref1.log`). No mount was added.
  Static reference `c367a5c7e89cdd8f56e8acca6b2cfc032f786cdc3b25205f42df004fdb4c13b0`
  passed in `ref2`. Both temporary Go cache pairs were removed.
- Each lane made seven calls. Four ran the source stage exactly once
  per profile: quick, full, stabilization (one job) and Linux (four).
  The raw JSON objects matched except for durations: 24 file summaries,
  48 results per run. Both full and stabilization readers accepted their
  saved report without the compiler. No reference ran in a native namespace.
- Both full controls removed only S048 and recomputed the top and file
  totals and durations. The reference refused 47 instead of 48 with
  status 1. The native reader named the missing case and exited 2.
  This is a difference in failure status, not a passing comparison of
  exit classes. The Linux reference emitted compiler timings. The
  approved source gate emitted an attempt path only. Do not switch CI.
- `ci-readback.log` checked both manifests, commands, statuses and reports.
  Native (80 rows): `fd72778632e722e7d66fc34551c2f1cec6076d244d1eaa675a7bc9ae55289d1e`.
  Reference (48): `60e3efb7bdcfcf0d3d3dcfcfc9dd56cd485c8b3d59f1520ea1cb9b61e7450d63`.
  No full test-all, nested capture or production workflow ran.

## W01 / M08.4: Linux source timings on the measured test execution

Linux x64, 2026-12-18. [Commands](../../tools/native_preflight/README.md#linux-timing-trial).
Same private roots. `dev5`:
`c9a6da4cf2feaf5acfd268e9a1e2fd8724ca92bb279bdc15c6e41837800943de`.

- `badtime.log`: a partial proof with a changed first source failed on
  that file before launch. In-process controls refused a truncated timing
  row, extra output and a width of five. Fast preflight passed.
- `timed1.log`: list, graph, one timed test execution and two reader
  calls, each isolated. All 1,075 source pins matched before and after.
  The coordinator rejected the 47-case control, then accepted the real
  report. No Go executable or reference data entered these namespaces.
- `timed-readback.log` verified 36 paths. All 48 results and file summaries
  matched the prior Linux reference except durations. `timed1.err` matched
  the compiler stderr byte for byte (two file workers, no hits).
  `timed1/evidence.sha256`:
  `6d576ea9d1b5cd3befbf1dd9bb3eb3e887dade70e4e1cfabfabad28474ac5e3b`.
  This separate trial does not add telemetry to the approved coordinator.
  Switching still requires the full source-gate contract and CI evidence.

## W01 / M08.1, M08.4: native readback of source-stage comparisons

Linux x64, 2026-12-18.
[Comparison commands](../../tools/native_launch/README.md).
Same private root and logs. Tetra reader `check3`:
`9a601547f4356f78b18adb78fed4663cd627e81658a9e03ea7a713db996d4af9`.

- `check3-ci.log` verified the three pinned manifests above in order
  `ref2/dev4`, `ci1/dev4`, `timed1/dev5` (trial name and sibling driver).
  No compilation or execution of a test, coordinator or reference was
  needed. All 164 paths matched. After duration checks, the nine full
  reports agreed byte for byte except the 73 duration numbers.
  Normalized SHA-256:
  `0193e7fe18ea0dbf0560bd5e611677e3b43f1685152ce3a845ebfb27be846e1c`.
  Three refused inputs agreed separately, excluding 72 durations:
  `03faa50b43496aa4c456e5f89aa246d5a40b9744c4757b48a4d81c7aba8a8337`.
- In a private copy of the manifest prefix, substituting the short
  report for `quick.out` failed on that file (`check3-short.log`).
  The original workflow reader still verified 510 entries, 52 commands
  and 32 reports on the original trial (`check3-workflow.log`).
  These are local observations, not independent sign-off.
- CI-06 partial: `dev5 audit` refused a private tree with a changed
  `scripts/ci/test-all.sh` on that exact path (`stale-plan.log`) and
  accepted the checkout (`audit5.log`). No nested capture was tested.
  Formatting, whitespace checks and fast preflight passed
  (`format6.log`, `preflight6.log`). The candidate is still uncommitted.

## W01 / M08.4: capture timings inside the full source gate

Linux x64, 2026-12-18. [Contract](../../tools/native_verify/README.md#compare-the-source-stage).
Private tools: `.tetra/native-baselines/20261218-gate/`. Logs:
`.cache/native-gate-1218t/`. The old coordinator refused `--timings` with
exit 2 (`old-timed.err`). The new option requests timing only for the
actual execution. It keeps the inventory, graph, publication, historical
and live-input checks. The old invocation still uses v2.

- Prior compiler G (`1604493e…`) separately rebuilt the old coordinator
  exactly, then built the changed coordinator as `reference/verify2`
  before the candidate build (`g-pair.log`). The independent build pin is
  `636232f102ac16b3758df8a62f0c0ae305d2f4cbaa6650b1fe3e3e347c15fb17`.
  The recovered compiler built identical bytes in `controls2/verify`.
- Build [the harness](../../testdata/selfhost/native_history.t4) with
  `build -I tetra-compiler -I .`. Run `history3 COMPILER timed-gate` in
  an empty private directory with that coordinator as `./verify`.
  `history3`: `c2340dcaa40cd7619c3fd03723f51c82b38f11580610e7ca73c3397c83251f68`.
  The initial fixture expected timings before the failure diagnostic.
  The compiler emits the failure first. The corrected test requires
  both, the first-failure counter and exact stderr linkage.
- `paired.out` and `paired.err`: timed pass and real failure, fresh
  measured replay, untimed affected profile refusal to reuse, duplicate
  and unsupported flags. Five exit-zero fake compiler controls lost
  their verdict for missing, incomplete, repeated, ambiguous or impossible
  counters. Altering stderr invalidated the original and replay history
  and blocked reproduction. Restoring the exact bytes restored both.
  This is a fixture check, not a new CI or installation approval.

### DEV-01/02 and END-03: cold builds and recovery of the timed verifier

Same directories. Only `verify_sha256` changed in the Linux trial profile.
G's separate build above supplied that value. No suite or compiler
expectation changed. [Reproduction](../../tools/native_bootstrap/README.md).
The raw-seed driver from `20261218-layers` matched both fresh drivers.
The old coordinator failed the new installation check before the first
source launch (`refused.log`). The current reference audit passed.

- `preflight.log` passed. `proof.err` names the isolated evidence root
  `.native-bootstrap-1797549530054606797-283106`. Both independent cold
  builds and seedless recovery matched all five products, including G's
  verifier. Missing libc and truncated input were refused. Release manifest:
  `e592e69ca6596b89ecb2498e3ee91864a416e323bba794d8797e602d7d8fb0d0`.
- `proof-readback.log`: verified the 62 local entries of the 65-row proof
  and all three source receipts, each 48/48 with the same graph and
  dependencies. The driver measured the three host facilities itself.
  `proof/proof.sha256` matched stdout:
  `b4340456488ea4fb9ae8853f5044ca4995065b40b3cb78ccf9f0b385bc3f6247`.
  The proof tests the default, untimed gate. It does not prove the
  complete compiler or repository suite, or recovery on another host.

### CI-04/05/07: Linux timings from the same verified invocation

Same private root. [Commands](../../tools/native_preflight/README.md#source-only-ci-comparisons).
The recovered pair was copied to `build/compiler` and `build/coordinator`.
Use the proof above, the prior static reference (`c367a5c7…`) and the
[native reader](../../tools/native_launch/README.md) with these pins:

- Driver: `eb3fff14f018963ab15c1547c8b1ffda32252d74f6231068230cb004c1ec5ac5`.
  Reader: `a3074d2fbb84fe512329bbe7af0c056e9198b1c766d2381464c28a1d228dd1d5`.
- `ref`: `3fef3d65e33faeec937bf595329acf502624750c8841c8ea511baa1efab5f24c`.
  `ci`: `3fb58a111f3313130ef565c4151c390c7f7cf33f235ccf61a06e82b5f2105cd1`.
  `timed`: `76e7fcbe5be96b7802dd637bea04e2b0c57a126d5a4606d26d287a1bace05706`.
- `preflight2.log` and `fmt2.log` passed. `ci.log`, `timed.out` and `ref.log`
  record 7, 5 and 7 isolated launches respectively. Linux gate
  `1797549754694423792-4` bound its 48-case report and exact timing stream
  in the same v4 receipt. All three Linux runs used two file workers
  within four jobs, 24 eligible files and no hits. The three serial
  modes used v2 with one job. No extra execution supplied the gate times.
- `check-ci.log`: 165 entries, nine full reports and three refused
  reports. Both normalized hashes match the preceding comparison.
  The prior Linux telemetry gap is resolved for the isolated trial.
  The malformed report still gives native exit 2 versus reference 1.
  No script or required workflow was switched.

### W01 / CI-02/03/08: installed actions and default gate rollback

Same root, logs and recovered compiler. No production caller changed.

- [Installed trial](../../tools/native_launch/README.md): `routes.log`
  recorded 15 isolated invocations with `history3` and launcher
  `c01287a11fd1b64f3fe8dc03ec0cfcffc9a7e7c03f038409a2d70c0e9084678d`.
  `check-routes.log`: all 510 entries, 52 commands and 32 reports passed
  the readback for all six actions. `routes/evidence.sha256`:
  `fb66dc26b93ca7a5f863f6dda881b4425d558d56991688303225a6f7a7218666`.
  The separate performance scenario retained the workload failure in
  cold, warm and scheduled samples (`performance.out`, `performance.err`).
- The first old/new default gate fixtures selected identical cases but
  had different failing input hashes. Only the temporary `lib/report.json`
  differed: it contained durations from the previous pass. The fixture
  now exercises the real failure before adding the stale-report control.
  Use [both scenarios](native_w01.md#reproduction) with `history4`:
  `9151b57b70d521e4287a68033a15e8e476d60fe09d12bd078fa11a1e53ee9578`.
- `gate2` (recovered verifier) and `rollback2` (old verifier rebuilt by G)
  ran in separate stores with the same compiler and four jobs. Their
  passing inputs matched `d847849b…`; failing inputs matched `2e637b66…`.
  `rollback2-readback.log` checked compiler, inputs, registry, inventory,
  graph and dependencies, both verdicts, exact stderr and reports
  excluding durations. Only the case at index 2 failed. The stale,
  drift and omission controls still refused. `timed-controls.out`
  confirmed the timing scenario with the shared input constants.
- `history4` passed [both matched comparisons](native_w01.md#reproduction)
  against the pinned Go reference `08560fd5…`. Each exercised all six
  actions with 13 reference and 13 native invocations. No capture errors
  or signals occurred. Both damaged-image replays exited 2 in each profile.
  Two jobs, uncached (`pair.err`):
  `22aae9513ddcc1e8911e48a28aec08077fd41ec2e07074fad8a0a6ea56ebf2f7`.
  Four jobs with cache (`cached.err`):
  `8deb83117af6cf65ff8feff2e8cdeddcef7def11eab9615d8f548caea51a381a`.
  Formatting and fast preflight passed (`fmt4.log`, `preflight3.log`).

### M04.2/8, DEV-06: generation with the recovered pair

Linux x64, 2026-12-18. [Bundle and controls](../../tools/native_generation/README.md).
Root: `.tetra/native-baselines/20261218-gate/`. Build and audit logs:
`.cache/native-gate-1218t/`. PATH was empty for builds and fixture runs.

- The previous driver rejected the recovered verifier before history
  (`generation/rejected.err`, exit 2). The new driver binds the reader
  to the measured compiler before launch. Its SHA-256 is
  `900e4b9104db6bee273449f5c205fc5776b143a0446fb1fdc3a296b8ca06300e`.
- `generation/compare` used the recovered pair and source attempt
  `1797550700545092137-311600`. `historical/compare` used the retained
  `747ffb0f…` and `a1480dcf…` pair on `1797550705807785006-311724`.
  Both passed the one-test bundle. Both crossed pairs exited 2 before
  history (`mixed.err` in each directory). Neither sealed a comparison.
- In `generation/`, restore reproduced four absent files without writing
  their live paths. `gen-pin.log` compared the originals before copying
  any products back. Production SHA-256:
  `df79618d21743288d07b901dcd161592c53518af5a0cedbf27019097f5d81da3`.
  A changed pin failed before generation (`wrong-pin.err`, exit 2).
  With the correct pin, proof ran a fresh passing source test,
  `1797550821184728787-314414`. Proof SHA-256:
  `1d4bcdd36dda7cc880876c1074b6437434e9adcaf669cf4ba02f8e4cba71f8b7`.
- `gen-readback.log` checked both tool hashes, all eight 201-byte
  streams, restored bytes and matching source, registry, compiler,
  inventory, graph and dependency identities. Format and fast preflight
  passed (`gen-fmt.log`, `preflight4.log`). This proves local production
  from the v2 fixture, not historical authorship or other profiles.

### W11 / CI-06 and FULL-08: offline nested capture controls

Linux x64, 2026-12-18. [Reproduction](../../tools/native_reports/README.md#audit-nested-captures).
Root: `.tetra/native-baselines/20261218-gate/nested/`. Logs: `.cache/native-gate-1218t/`.
The recovered compiler built the reader and controls with empty PATH.
No command described in a capture ran. No stored summary supplied a verdict.

- `run2/reader`: `286c141739e57a88e74a000d75ec5820cf4f7adb1d45e44d3401b5a9e5a410cc`.
  The synthetic input state has SHA-256
  `bd8c1b545aaf5cc3aed17dd65eb27bee7333411860db5a33beabe88d6896c305`.
  The reader checked nine native reports and four cgo event pairs in reverse
  order. It bound the validation and invocation to that attempt. The fixture
  retains the state, observations, artifacts and both streams for each trial.
- `run2/verdicts.tsv`: one accept, 16 refusals. SHA-256:
  `f89924c06d9c947f47b3145d8662afe08de1136931bf052d6834e95362158094`.
  Missing observation or validation, wrong state pin, foreign attempt, dropped,
  repeated, substituted or skipped child, duplicate key, case alias, claimed
  leaf exit, extra test, mixed snapshot owners, changed bytes, nonzero exit
  and wrong event all returned 1 with the expected reason.
- `nested-readback.log` checked the separate streams, identity set and artifact
  hashes. The shared reader also repeated the 35 pinned smoke controls.
  `smoke/verdicts.tsv` matched the retained reference digest `3ab4f97b…`.
  Formatting and fast preflight passed (`nested-fmt2.log`, `preflight5.log`).

This covers two families under an independently supplied capture-state pin.
It does not prove plan generation, original capture ownership, other families,
or real CI execution. The synthetic state cannot satisfy full acceptance.

### W11 / CI-06: stale family revision with an updated state pin

Same root, Linux x64, 2026-12-18. The reader now reconstructs both
`ChildFamily.Digest` encodings with an empty revision field. The fixture
supplies independently calculated values and a different JSON key order.

- `run3/reader`: `49e22cf457ee12c674d9da0cb911f4063ebcef535daa4d531c86c021ae94a7d3`.
  `run3/verdicts.tsv`: one accept and 17 refusals. SHA-256:
  `9b5a71bb0d1943e33e3fde25de738ad2fff4c4e1a058ddb057455dfbc53a5c92`.
- `nested-revisions.log` verified the 1,293-byte and 759-byte encodings.
  A changed script object ID and a recomputed outer state pin left only
  the native family revision stale. The reader rejected it before checking
  the observations. The 35 smoke verdicts remained byte-identical.
  Formatting passed. This checks the recorded input identities, not Git custody.

### W11 / CI-06 and FULL-08: matched comparison of the two nested families

Same root, Linux x64, 2026-12-18. [Reproduction](../../tools/native_reports/README.md).
The fixture now records the 38 full step IDs and the corresponding obligations.
The first fixture used the working-directory sentinel for a durable write.
Opening a real directory descriptor fixed the failed parent sync.

- `run6` had no reference binary. `compare6` added the historical static
  repository tool `c367a5c7…`. Both used the same reader as `run3` and controls
  `e783bad8c0388d6d8bdb9d8b1d729b991451d72bf12ddc7475474cc03a4bc1dd`.
  Each lane ran with empty PATH. The plan and contract were written before
  the first trial. The reference accepted both family revision digests.
- Plan: `3bfe958d9d5acc26f564c52e9791e4d3273f0ec7fe556185cf91b4a775c6143e`.
  Contract: `c7c7464e4bef07661f1f3aee7ef54f83c68a884f5f74cf4f44210c73f29eb774`.
  Verdicts: `703b27eaae6422481e87579d213a7d1f65675dbcf8418cc84745c713c48a51a5`.
  `nested-compare6.log` matched all 382 shared files, including the reports,
  arguments recorded in the receipts, and both native output streams.
- Only the good fixture produced 13 passing reference children without gaps.
  Both readers refused completeness for all 17 controls. Wrong pin used each
  reader's own pin. Missing observation, stale family and foreign attempt had
  no bound reference rows. Dropping, duplicating or substituting a native
  child left only the four cgo passes. A skipped cgo child left 12 passes.
  The reference always exited 2; both local and protected status remained
  incomplete on every returned comparison. Native exit 0/1 applies only to
  the subset. The native reader does not issue per-child credit.
- `nested-final-fmt.log` and `preflight6.log` passed. No real host capture,
  protected evidence, complete full execution or caller switch is claimed.

### W11 / CI-06 and FULL-07/08: bind the original plan and contract

Linux x64, 2026-12-18. [Commands](../../tools/native_reports/README.md#audit-nested-captures).
Private root: `.tetra/native-baselines/20261218-plans/`. Logs:
`.cache/native-plans-1218a/`. Recovered compiler `e6df8be8…`, empty PATH.

- With a recomputed state pin the old subset reader accepted the stored plan
  without `tetra test sources` (`first/dropped`, `before.log`). The new reader
  refused the same bytes and named the missing step (`after.log`). The original
  good capture passed with the retained plan and contract (`original.log`).
- `native/reader`: `0bd90ad7a4d450719babab739649c0bbd4f6a92144980de52c4f4d09fe09197f`.
  `native/controls`: `93d4c454191c60e516a651cb335c1fb81be2f545feab9812ca58019ed337de57`.
  The native lane ran without the reference. The separate `compare/` lane
  also ran the retained `c367a5c7…` Go reader. `readback.log` matched 654 shared
  files byte for byte. The original v3 plan and contract still matched `run6`.
  Verdicts: `9adcfc66cce67b88c1bb262c324a7f605288d80e7d2bc992076b0576b3ccd6b5`.
- One complete subset and 29 refusals. The 12 new cases changed the attempt,
  unresolved inventory, mode, step membership or order, plan or contract bytes,
  contract link, approved tree, source disposition, Web artifact or pending checks.
  The two changed capture identities yielded zero reference passes. The other
  ten failed reference admission. All 29 failed native checks with specific
  diagnostics. Only the good case had all 13 local reference children passing.
  Format and fast preflight passed (`fmt2.log`, `preflight.log`).

The reader checks all 38 obligations before accepting nested evidence. It has
not established execution of those steps, source custody or provider ownership.
The bound mode currently refuses additional families, including canonical Go.

### W11 / FULL-07 and FLOW-02/03: shadow summaries in three modes

Linux x64, 2026-12-18.
[Commands](../../tools/native_reports/README.md#check-test-all-shadow-evidence).
Same root and logs as above. Synthetic controls used the retained 38-step
contract, the pinned quick tier and the 12 stabilization additions. The
native reader shares the ordered obligations with the nested reader.

- Native-only `shadow2/` used reader
  `8e9823a64276707f7a0fe2480f92a03d90b90d311b4ebdce4837033576ebaaec`.
  Only `oracle2/` contained the reference reader `c367a5c7…`. Both used
  controls `6f1eadac508dd4ed6c6e17dfda30161f43f78b582c0f7e7d2d94f7c1a7981f23`.
  Empty PATH. No command in the test-all data was executed.
- `shadow-readback.log`: 1,001 matching files. All 29 exits, arguments,
  inputs and stdout matched. Verdict SHA-256:
  `f24cfdf7ef8c36368e24d6ef0191dee1a393c0e714b7f82300166fbc222bff7d`.
  Quick JSON and TOON each bound 18 steps and 20 artifacts. Full JSON
  bound 38 and 45; stabilization bound 50 and 57. Readback independently
  recomputed the plan and every artifact digest for the four passes.
- Two exit-1 trials retained the exact failing step and diagnostic. The
  observation alone preserved exit 23 from the required source command.
  The first failed summary row preserved the host smoke exit 17. The
  other 23 trials exited 2 with the expected reason, including incomplete
  plans, a quick list offered as full, changed identities, logs, digests,
  invalid dates, reversed fractional times, missing artifacts and a
  build/run substitution in each direction. Nineteen diagnostic strings
  differed; no diagnostic parity or production switch is claimed.
- The shared reader repeated 30 nested controls and 35 smoke list controls.
  Their verdicts matched the preceding digests (`nested2/`, `smoke2/`).
  Formatting and fast preflight passed (`fmt-shadow2.log`, `preflight-shadow.log`).

This covers offline v1/v2 shadow decisions, not unbound local validation,
failure diagnostic JSON, protected capture or actual execution of the three tiers.

### W11 / FLOW-02: retain the first required failure in JSON

Linux x64, 2026-12-18. Same root and logs.
[Commands](../../tools/native_reports/README.md#check-test-all-shadow-evidence).

- `shadow3/reader`: `429542de5744ab8c8b63dfce3abd9249803ed8271b205958439d1551adccf432`.
  `shadow3/controls`: `f7bf927de9d02571c057dcac1a9c621a76302031f7c7d0a42511ac6cd8584b00`.
  `oracle3/` ran the static reference separately. The final 39 verdicts matched:
  `6790bcc15ff6e4eb68b2581e58a3f66005797ea3a39f09f7c165988014097408`.
  Five passes, ten required failures and 24 incomplete results.
- `diag-readback.log`: 1,499 matching files, the same 19 differences in error
  wording and no other differences. All eight failure JSON documents matched
  byte for byte. Each retained the macOS build step and exit 23. A later
  failure at exit 9 did not replace it. Readback independently checked every
  bound file digest. Missing, stale, malformed or conflicting evidence did
  not receive credit. A pass and a foreign attempt produced no JSON.
- In `shadow3/`, repeat the `diag-complete/args` command with stdout opened
  read-only (`1<controls.err`). Exit 1 survived the failed diagnostic write.
  `../write-failure.err` records the output error and original failure.
  The 30 nested and 35 smoke controls retained their exact verdicts
  (`nested3/`, `smoke3/`). Format and fast preflight passed
  (`fmt-diag.log`, `preflight-diag.log`).

No production caller changed. Unbound summary validation, actual tier execution,
protected capture and independent review remain open.

### W11 / FLOW-02: validate local test-all reports without a plan

Linux x64, 2026-12-18.
[Commands](../../tools/native_reports/README.md#check-a-local-test-all-summary).
Evidence: `.tetra/native-baselines/20261218-local/`; logs: `.cache/native-local-1218a/`.

- The previous reader rejected the unbound quick report with exit 2
  (`before.log`). The new reader accepted those same bytes silently (`after.log`).
  The native compiler from `20261218-gate/build/` built both tools with an empty PATH.
  Reader: `619281c25342a1f146bcfe99c15d7e85eaa5482ce6c6ed08fe2605e517e2659d`.
  Controls: `3b4cca811308db6cf7a850712ac7abf43572c87bb9e6132ddc9a295194034361`.
- `native/` and `oracle/` used the preceding pinned tiers, contract and static
  reference. The 74 verdicts matched byte for byte:
  `f630a61aa2667b740615d55aa420987118a7761c22232ee37dadaaee475f5240`.
  `readback.log` records 2,593 identical files. Only stderr differed:
  26 local and 19 shadow diagnostics. All 39 previous shadow verdicts held.
- Nine local reports passed validation, including both quick package
  variants, full and stabilization TOON, and a partial failed run. The same
  exit-17 summary failed shadow acceptance. Only local validation accepted
  the host report as the Linux build report. Internal whitespace broke
  that match. There were 22 invalid reports and four incomplete shadow
  requests. No partial shadow request fell back to local validation.
- The nested and smoke list controls reproduced the previous 30 and 35
  verdicts respectively. Formatting and fast preflight passed
  (`fmt.log`, `preflight.log`).

These are offline synthetic reports. No tier ran and no caller changed.
Review the stricter local log paths, parser limits and diagnostic differences
before replacing the reference.

### W13 / HOST-07: convert local reports to TOON

Linux x64, 2026-12-18. [Commands](../../tools/native_reports/README.md#convert-local-json-to-toon).
Evidence below `20261218-local/conversion/` in the preceding root. Same log directory.

- Both original Go tests ran and passed (`converter-tests.log`). The CLI
  reference used Go 1.26.5 with CGO off, `nodwarf5`, `-trimpath` and
  `-buildvcs=false`. Native compilation and both control runs used an empty PATH.
  Reference: `2d30112fb79f6b967b6e3790b5ecfc71bd1d613d16fd61cb4ec83d19ad5fae4a`.
  Native: `8cab27c892681dfba3c0b523e3feb1dfcaa4d32606987123184e70fcf260d069`.
  Controls: `59e1e64b9fab9ea216d731773c48a46b2a00229c635f803043cf7b8c4468c1e0`.
- `native2/` and `oracle2/` agreed on eight exits, including missing input,
  invalid JSON, duplicate decoded keys, blocked parents and preservation of
  the last output after rejection. Common verdicts:
  `003ead68ae63dba687a1c03aaf3064b631d56628930789ec80bbab833d463365`.
  All five error messages differed. Four additional native controls checked
  the last accepted and first rejected byte and number lengths. Read-only
  stdout failed with exit 1 (`native2/write-failure.err`).
- The literal CI example produced identical 558-byte TOON through files
  and stdin/stdout (`native/`, `oracle/`). Each reader accepted the other
  converter's output with the original three log names and contents.
  The synthetic 50-step stabilization report also converted identically:
  `f56101d69278f8a3f5f68e8cf5efe350dc0e3af8a353dcd9417562c235c7a3dd`.
  Native revalidation succeeded. See `conversion-readback.log`.
- Formatting and fast preflight passed (`fmt-conversion3.log`,
  `preflight-conversion.log`). The two task-specific Go caches were removed.

This does not establish general large-input parity, interruption cleanup
or compatibility of all filesystem modes. No CI route changed.

### W01 / RUN-09, CI-05: compare source exit classes on identical bytes

Linux x64, 2026-12-18. Evidence: `.tetra/native-baselines/20261218-local/status/`.
Same log directory. Offline readback only. No new source execution.

- From the previous `20261218-gate/` proof, copy the 1,075 named suite
  files into a fresh directory. Check each path and SHA-256 against
  `suite.inputs` before and after copying (`status-stage.log`). Use the
  approved `ci/cases.json` at `tools/native_verify/cases.json` and the
  inventory from full attempt `1797549739282863158-4`. Use the full report
  and `short.json` from the same `ci/full/` directory.
- For the third report copy the full report, change only S048 to
  `passed: false`, exit 17, error `synthetic failure`. Adjust passed/failed
  to 3/1 for the last file and 47/1 overall. Reversing the changes reproduced
  the complete original JSON object (`status-readback.log`). SHA-256:
  `b55d2d8544fbaa175048cdb87086438a512fcdaf9e6d7ca58b271a63fc08b868`.
- With PATH empty, run each report through both readers from that directory:

```sh
PATH='' "$coordinator" check-source inventory.json "$report"
PATH='' "$reference" validate-test-report --report="$report" \
    --source-roots=examples,lib,packages --source-target=linux-x64
```

The approved coordinator (`636232f1…`) and reference (`c367a5c7…`) both
returned 0 for all passes and 1 for the synthetic failure. Only the reference
printed a test failure. With the last result omitted and totals adjusted,
the coordinator returned 2 and named S048. The reference returned 1 and
reported 47 of 48 declarations. All stdout streams were empty. See
`exits.tsv` and the paired streams. This isolates a refusal from a test
failure. It does not approve an exit policy or switch any caller.

### W12 / FLOW-02: restore the doctor reference fixture

Linux x64, 2026-12-18. Logs: `.cache/native-reports-1218b/`. From the checkout
with private Go cache and scratch directories, Go 1.26.5, CGO off and `nodwarf5`:

```sh
go test -p 4 -v -count=1 -run '^Test(Validate|Parse)' \
    ./tools/internal/repocmd/validate-{diagnostic,doctor,features,formats}
```

`reference-tests.log`: 36 passes and three doctor failures. The shared positive
fixture named `compiler/selfhostrt/actors_win64.tetra`. The current runtime,
doctor and unchanged validator require `runtime/selfhost/actors_win64.tetra`.
The corrected fixture uses that file. A separate negative test restores the
stale spelling and requires rejection for the missing Win64 check.
`reference-tests2.log`: all 40 passed, including JSON, TOON and the missing
macOS scheduler adapter control. No reference implementation or frozen
snapshot changed.

### W02–W04 / COMP-02: preserve positioned CI diagnostics

Linux x64, 2026-12-18. Evidence root for this and the next two entries:
`.tetra/native-baselines/20261218-reports/`. Logs: `.cache/native-reports-1218b/`.
The prior `20261218-gate/build/compiler` (e6df8be8…) failed the new live check
at `invalid-diagnostic.check` and the separate probe at call 2. See
`native/gate.err` and `before/results.err`. The original cases reported an
unknown identifier, a generic missing effect and an expected constant.
The CI checks require an unknown function, the function using undeclared
`io`, and the allowed actor members. No expected phrase changed.

The compiler now distinguishes unresolved same-unit calls from values
and names the function and effect for the structured `io` error. It reports
the actor member restriction on both sides of a method. Run the
[diagnostic and formatter probes](native_core.md#structured-diagnostic-comparison)
with `cold/tetra`. Results: `diagnostics/results.log` 11 and `format/results.log`
83 passed. The [editor checks](../../tools/native_editor/README.md) also
passed with this compiler and the direct build hash. See `protocol/`,
`session/`, `edits/`: 46, 50 and 46 relative evidence entries respectively
matched the preceding run, excluding three host paths per run. This includes
definition before open, after close and after reopening.

### W12 / FLOW-02, FLOW-04: CLI report checks in Tetra

Run the [live comparison](../../tools/native_reports/README.md#check-compiler-cli-reports)
with `candidate/compiler`. The Tetra reader checks diagnostic severity, code,
text and location; doctor status and platform checks; feature identities,
states and documentation; and ordered format roles. It handles JSON and TOON.
`candidate/` and `oracle/` differ in reader only: Tetra a9f4aa7d… versus
`20261218-local/oracle/reference` c367a5c7…. The recovered compiler rebuilt
the same reader as the previous compiler. No Go helper ran on the Tetra side.

- Both `calls.tsv` files hash to
  `b531d498a317c7013b2ea853163271caabcde44c4ff0119a3a1bff61ad22ea5f`.
  All 76 evidence files matched. The four invalid sources match the CI
  heredocs byte for byte. Exit counts: 18 successes, four source errors,
  two usage errors. Captured stream digests checked.
- `negative/` and `ref-negative/` used the same `candidate/evidence`. Both
  `verdicts.tsv` files hash to
  `fce1a66456809505142adfc455e29d8fbc0220421e0075b2a0780167e92f04cb`.
  Ten accepts and 44 refusals matched. Of 216 files, 27 stderr messages
  differed. This establishes verdicts for these cases only.
- After the shared reader changes, `shadow/`, `nested/` and `smoke/` matched
  the previous 74, 30 and 35 verdicts. See `readback.log`. Bounds, flag
  handling, links and noncanonical fields still need review. This is a
  subset of the CI steps. No required caller changed.

### M11.1 / DEV-01: rebuild and recover the diagnostic change

After `preflight-fast.sh` passed, use the previous bootstrap (56bee5fd…)
from `20261218-gate/.native-bootstrap-1797549530054606797-283106/first/release`.
Set `p` to the evidence root, `old` to the prior compiler above, and `driver`
to that bootstrap. From the source root, with fresh destinations:

```sh
PATH='' "$old" build --bundle-toolchain -I . tetra-compiler -o "$p/candidate/compiler"
PATH='' "$driver" build "$p/cold"
PATH='' "$driver" build "$p/cold2"
PATH='' "$driver" recover "$p/recovered" "$old" \
    e6df8be85ce26cf5f21aa66a32a8a06afd7b2afe2ce8ff5adcbb0ba3d2004a28
```

`stages.log`: each build copied 901 source files. Recovery copied 899,
omitting just the seed archive and its checksum. Stage 2, stage 3 and
direct rebuilds in all three runs matched the separate compiler:
`0de3df11e61b6d052e3e7b73124d239628000fdcf00fef00e2fdb6ee688efb4f`.
The three release manifests and their four products matched. Manifest:
`9df9c9886bbb1e2aafac21e2b970418c7ac8ef188eefb521ba9af9f62dcba81f`.

Copy the 1,075 files under `examples`, `lib`, `packages` and `tools` from
`20261218-local/status` into a fresh `next/`. From there run:

```sh
PATH='' ../recovered/./verify source-gate --compiler ../recovered/tetra \
    --jobs 4 --timings >report.json 2>gate.err
```

Attempt `1797554870119611796-427256`: 48 passes, 24 groups, two workers,
no hits. Checked the v4 report, compiler and timing digests. After checking
and removing durations, case identities and outcomes matched the prior
report. These local builds do not replace the isolated proof or full gate.

### DEV-01/02, END-03, PAR-05/06: isolated diagnostic build and replay

Linux x64, same evidence and logs. The separate accepted build
`TETRA_STAGE0='' bash scripts/dev/bootstrap.sh --self-host -o "$p/reference"`
verified the bundled seed. Stages 2 and 3 matched the direct build above.
For `trial.json`, first verified the previous dependency digest (86ac4c3c…)
on `20261218-gate/ci/full/.cache/native-verify/1797549739282863158-4/dependencies.json`.
Replacing only its unique compiler field with the reference digest gave
`43a24900fad90cd630ef09744c3172d1dffc4e535c8a183bf598969d13c0174b`.
All other profile fields were fixed before running the proof.

- `preflight2.log` passed. The [installed check](../../tools/native_bootstrap/README.md)
  rejected a missing alias and separately the intact prior release under the
  new profile (`refused.log`, `stale.log`). Neither published a destination.
- `prove "$p/proof" "$p/trial.json"` with the previous driver and empty PATH:
  `.native-bootstrap-1797555244879239091-436007`. Two independent cold builds
  and recovery without either seed input matched all four products and the
  manifest above. Missing libc and truncated compiler controls passed.
  `proof/proof.sha256`:
  `50486f14426fc910f94dec3fc0b1273d3f784a8ccae522aef14380875f48f28d`.
- `installed "$p/bare" "$p/recovered" "$p/trial.json"`:
  `.native-bootstrap-1797555323811968610-438120`. All 34 invocations passed.
  `bare/installed.sha256`:
  `84002f918d55837484b7c428b8a113e1ff9d88d8a65820e6134afeeb5ed7f97c`.
  Readback verified both manifests against stdout, 62 and 156 local entries,
  and three uncached receipts with 48 passes each (`isolated.log`).
- [Isolated replay](../../tools/native_parity/README.md#isolated-linux-x64-replay)
  used `20261218-layers/parity`, `20261214.t4corpus`, `recovered/tetra`
  and the pinned Linux profile. All 6,135 checks and 6,135 builds matched
  the previous rows. Only the compiler digest line changed. The original
  444 check and 286 build differences retained their dispositions.
  `full/replay/results.tsv`:
  `73bc68bfcaf0bca0c9153f499a3714d507e716d56b26e31911f34fb4fc9740d3`.
  This does not test the extracted programs or establish another host.

### M04.2/8 and DEV-06: retain both compiler identities for generation

Same root. Only the Linux trial profile and trial consumers moved to the
independent reference above. The profile matches the pre-proof `trial.json`
byte for byte (e775650d…). The installed tools and CI commands did not move.
The generation driver retains the prior timed compiler and its exact reader
as a historical pair. It does not select a reader from the source receipt.

Repeat the [single-output comparison](../../tools/native_generation/README.md)
with `generator` (1bec7441…) and the timed reader (636232f1…):

- `generation/` with the new compiler: attempt `1797555511055746551-454927`.
  `result/generation.json`:
  `105c25c840364220beb5d36c25f56afa4e61db098fbaf9080e2b9ee03b77ec98`.
- `prior/` with e6df8be8…: attempt `1797555516532582097-455034`.
  `result/generation.json`:
  `c1af7bc2db4e75a6b262964f830746415154c7a5c7e03cac16913de7ef9dd0cb`.
- Both source tests passed. Readback checked both executable identities,
  receipt and dependency hashes. All four outputs matched the checked-in
  `value.t4.in`. With a1480dcf… as reader, each compiler gave exit 2 and
  `missing or changed input: verify` before history. See the two
  `-wrong/run.err` controls. No historical product was regenerated in place.

### W01 / CI-02/03/08: installed routes for the diagnostic build

Same paths. [Installed comparisons](../../tools/native_launch/README.md)
with the isolated proof above, recovered compiler and coordinator, and
`20261218-gate/build/workflow` (c2340dca…). The separate reference build
compiled the trial tools. `audit.log`, `fmt-pins.log` and `preflight3.log`
passed before the installed comparisons.

- Launcher: `c6363267f9dc5408c572cd06b462b18382238381fda826826a1527301e50315f`.
  Driver: `64bc120189673e4cbbf9409a02a473dbba81ca72762515e50f984043f6aefda6`.
  Reader: `83f507ebb318f819769bfb8b9b9fa9766a6a353d9b9d4cda61077d5fd967b8c0`.
- `routes/evidence.sha256`:
  `871507b7f3d3d203eaa345b887bc58068330fae2d82ed25b28a4cf1a5e386ddb`.
  Eleven controls and four workflows passed. The separate reader checked
  510 entries, 52 commands and 32 reports (`check-routes.log`).
- `suite/evidence.sha256`:
  `12ef21a6f80521e468c9b980b76e5fa9322494a26c611b0ee847c1b27c923786`.
  The missing S048 control returned 2 without a receipt. Direct, installed,
  alias, compatibility wrapper and direct rollback each passed the same
  48 cases in separate stores. No production installer or caller changed.

### W01 / CI-01/04/05/07/08: source stages and six actions after diagnostics

Same proof, trial tools and paths. Run the
[three source comparisons](../../tools/native_preflight/README.md#source-only-ci-comparisons)
with the same compiler, coordinator and sealed source image. Only the
reference lane uses `ref/repo` (c367a5c7…). Evidence manifest digests:

- `reference-ci`: `01485ab748ae4b29a1e624621d5557628e2694c93785a8b4a6a915c489fd7f21`.
- `native-ci`: `0fd980d1eec661e449440bfa970f1f224c625f4167d36733d6be4168cba5c81a`.
- `timed`: `701ee9f6a7b04a0203d3693781af9fdcbbb664d7d1f7699637409c91cad9c55a`.

The [comparison reader](../../tools/native_launch/README.md) verified 165 entries,
nine complete reports and three refusals. See `check-ci.log`. The timing
trial used two workers, 24 eligible files and no hits. The omitted result
remains a refusal with exit 2 in Tetra and 1 in Go. No exit rule changed.

The [six-action comparisons](
native_w01.md#compare-six-actions-and-return-to-the-previous-coordinator)
used the retained `20261218-gate/history4`, Go Verify (08560fd5…) only in
the comparison, and the recovered pair. Use separate fresh directories.

- Two jobs without cache, `pair.err`:
  `9d0716a486757e6d6c08e671badf06d803735d135b426e4ea0e25161b9a9ce52`.
- Four jobs with cache, `cached.err`:
  `57bd998590ae51120ef2a6d64d50dffcda696506f468733bce81cf97b4916165`.

Each passed with 13 invocations per side and no capture errors or signals.
The rollback intentionally repeats the failure only on the old route and
checks that Tetra history is unchanged. Both damaged-image replays exited 2.
These comparisons cover the source stages, not the complete CI jobs.

### W01/W12 / FLOW-02: standalone JSON and TOON test reports

Same Linux root. The [standalone reader](
../../tools/native_reports/README.md#check-a-standalone-test-report)
implements the unbound `--report` branch of `validate-test-report`. It checks
file order and per-file names, functions and indices, pass and failure
details, counts and durations. A valid failed test is valid evidence here.
Source-bound options are refused. Only the coordinator can establish the
independent inventory match on the Tetra side.

- `test-report/`: live JSON and TOON from the CI sample, verified against
  the original heredoc. The four launches passed. Checked both stream
  hashes per call. `calls.tsv`:
  `0eb72d56a87aaed25e4feb8ff287b95b61a3ef488a9137b6a181ceba7117a670`.
- `test-native2/` and `test-reference2/` used those exact bytes with
  readers 4be21770… and c367a5c7…. Both accepted six and refused 25.
  `verdicts.tsv`:
  `28ac51284e476a9aae854850add25d514f3a28155f34231c1c76485dbb9c9c0d`.
  Of 124 files, only 25 stderr diagnostics differed. All input hashes
  matched. The maximum signed 64-bit duration passed. An excessive field
  and an excessive sum failed, as did a TOON count mismatch.
- `cli-next/` and `negative-next/` reproduced all 24 calls and 54 controls
  after dispatch changes. All 76 and 216 evidence files respectively
  matched the preceding Tetra runs. General reader bounds still apply.

### W12 / FLOW-02: complete release manifest reader on Linux x64

2026-12-18. [Reproduction](../../tools/native_reports/README.md#validate-a-release-manifest).
Root: `.tetra/native-baselines/20261218-manifest/`. Logs: `.cache/manifest-gzze7anc/`.
The previous verified compiler (0de3df11…) built the reader and controls.
The separate reference (c367a5c7…) generated both fixtures before the port.
`generated/manifest.json` matched the tracked file byte for byte. The input
digests are pinned [separately](../../tools/native_reports/manifest_pins.t4).

- The one-time data migration took static rules from the original validator
  (df8cfc9e…), including 23 required statuses, 13 conditional Surface rows
  and both memory claim lists. Checked the ten ABI groups against the
  release data and the twelve target names against the independent Go
  registry (30f89c98…). The policy projects the checked target fields,
  not a digest test of the candidate. Policy:
  `1f7b3f5b64fb5e2359a9b4811b17260563e1468fb08e6b96286b1e2ad33406fd`.
- The first build exceeded the 128 MiB static limit. Indexing only the
  pinned feature rules kept the limit intact. Final reader:
  `da8387519d360e81c0385c2148fcad8e7a65b9e079a053abd02ee88fa587534d`.
  The missing and altered policy controls exited 2 before validation.
- `oracle/` and `native2/`: identical 71 verdicts and input hashes, nine
  accepts and 62 refusals. `verdicts.tsv`:
  `e7b45a4c6acda410f0e42720f38f71ae691d929a9f9f6e6e375034ccf2549777`.
  Of 284 files per run, 60 stderr messages differed. The controls include
  supported-only targets, absent versus null formats, unordered ABI sets,
  false memory claims, scoped disclaimers and incorrect Surface evidence.
- `live/`, `cli/` and `tests/` reproduced the prior 24 calls, 54 CLI
  controls and 31 standalone report controls. All 76, 216 and 124 files
  matched respectively. The generic Tetra TOON converter produced a
  different field order from the structured generator. Both validators
  accepted that representation. Do not substitute it for the frozen TOON.
  Source formatting passed. The existing CI commands remain required.

### W12–W13 / DEV-04/06: reproduce both manifest fixtures without Go

Same evidence root. The 27 original tests selected with
`go test -p 4 -v -count=1 -run '^Test(Validate|GeneratedManifest|ManifestSurface)'`
in `./tools/internal/repocmd/validate-manifest` passed offline in a separate
reference run. See `reference-tests.log`. Fast preflight passed.

The [fixture writer](../../tools/native_reports/manifest_fixture.t4) uses the
original field order for each release record, including optional fields.
It neither invokes the reference nor reads its TOON. The previous recovered
and second cold compilers built identical writers:
`0435a71f3ada5814d4a65efda44b9613d48d61f32d2bb57b18dd3c966c18029c`.
The two independent destinations `recreated/` and `portable/pair/` matched
both original files. Input and output SHA-256:

- JSON: `c66aa958414a32e3d9f1784cde68a783e251d792c350d3cf9b989648f37e665d`.
- TOON: `4cdcdfdb138328c4dbd392d2b233c08eafdca225521e570b041a3c944f444a83`.

In `portable/`, with PATH empty, the stale version and even a valid reorder
of ABI symbols failed before creating a destination. Reusing the existing
destination failed without changing either file. The control executable
(2c22dc9d…) ran from the recreated pair. Its 71 verdicts matched the oracle
and all 284 files matched the earlier native run. The original contracts
remain fixed. Producing a fresh manifest from compiler registries is a
separate obligation; this fixture does not satisfy `gen-manifest`.

### W04 / W12: generate the public builtin inventory in Tetra

2026-12-18, same Linux x64 evidence root and logs as the fixture writer.
[Reproduction](../../tools/native_reports/README.md#generate-the-builtin-inventory).
The one-time mechanical port read the 253 declarations in
`compiler/sema/semantics/semantics_core.go` (0223f52b…), not a release
snapshot. It resolved type and builtin constants in `memory_language_api`,
`scoped_channel`, `scoped_thread`, `collection_swap` and runtime ABI
`surface_exchange`. The visibility and effects tables in `manifest.go`
(32e8e050…) exclude six internal signatures and supply 119 short aliases.
The safety source was `semantics_core_atomic_builtin_value_type.go` (5d6ec21b…).

- The recovered and second cold compilers produced the same executable
  (`inventory1/reader`, `inventory2/reader` and the formatted `inventory-final`):
  `18504b61388bbf67f3d9b1f0d1c094c5ad1051101fa12f9c02e7d5cda7f85073`.
  The generator expanded 235 atomic signatures via the Tetra IR order
  check. With PATH empty and no input, the 482 entries in
  `inventory2/builtins.json` matched all 70,287 bytes of the independent
  release section. SHA-256:
  `0ff4a8595c778568f3591d76027fbc708bd5fecc0bba3803e5797f47a94473e1`.
- The original and recovered fixtures gave identical verdicts and 60 files
  per run. Two accepts and 13 refusals include invalid load/store orders,
  omitted fences, missing capability, wrong aliases and unsafe policy.
  `verdicts.tsv`: `40e46b895c99ec63d5195447ba6558691b9efd665df3ef0ddae68cdc2797229e`.
  The shared harness repeated the 71 manifest checks in `inventory-recheck/`
  with all 284 files identical to `native2/`. The 54 CLI and 31 test report
  controls also matched, including all 216 and 124 files respectively
  (`cli-recheck/`, `tests-recheck/`).
- Nine independent tests passed in `./compiler/sema/semantics`, selected
  by `^TestManifest(Validation|DescribeBuiltins|DriftProof)`. See
  `builtin-reference-tests.log`. Tetra formatting and fast preflight passed
  (`inventory-fmt4.log`, `preflight3.log`). The inventory
  covers the public manifest, not compiler ownership or lowering rules.
  The other release sections and the full generator remain separate.

### W12–W13 / DEV-06, FLOW-02: full manifest generation from registries

2026-12-18, Linux x64.
[Commands](../../tools/native_reports/README.md#generate-and-verify-a-release-manifest).
Same evidence root. This batch replaces the inventory-only limitation above
for local generation. No CI caller changed. The generator uses two explicit
catalogs and a new directory for both formats, not the legacy `-o` interface.

- Source review: `compiler/driver/manifest.go` (7ff73335…),
  `compiler/runtime/runtimeabi/runtimeabi.go` (3aef8340…) and
  `compiler/target/target.go` (30f89c98…). Ported ABI declarations, typed
  joins for slots 2–8 and the two registry-specific x86/x32 descriptions.
  The latter describe historical compiler checks, not new host evidence.
  Target layout and capability emission use the native compiler directly.
  Feature and format catalogs matched the compiler pins (a753d847…,
  21dac82b…). No input manifest, Go source or validation policy is needed
  by the generator. The fixture writer still requires both pinned digests.
- `stage1/` and `stage2/` used the recovered and second cold compilers
  respectively for the generator and inventory. Their binaries matched.
  Switched both stdout paths to stream writes because durable file writes
  require fsync and cannot be used on a pipe. Final executable SHA-256:
  - Generator: `dd53b7940b247940d84a27aaabb7e079b7fe545335ced00c17927ee59bd1699a`.
  - Inventory: `c2547f458622570d78ce79ba832915aaf1b93200eba9193eb5b572685e66952e`.
  - Shared rendering fixture: `552f18115cc52d0e3f842b367b928d235bc37eff344370eba8200dd373d27b14`.
- Both 15-call runs matched all 49 evidence files. Verified each stream
  digest and all generated and recovered bytes against the original JSON
  and TOON above. Six expected failures: bad format and missing destination
  exited 2; changed features, changed formats, reused directory and wrong
  recovery input exited 1. No signal or capture error.
  `calls.tsv`: `235745bf2ba7af57cc019c7a072876b1b1a111e39feacfb811b81a190599f013`.
- `controls-final/` repeated all 15 inventory decisions and 60 files.
  `live-final/` and `tests-final/` reproduced all 24 and four calls and
  all 76 and 13 evidence files. Five original driver tests selected by
  `^TestManifest(RuntimeABI|Includes|Builtins)` passed offline
  (`generator-reference-tests.log`). Native formatting passed (`final-format.log`).
  Fast preflight passed (`preflight4.log`). Independent review and the full
  CI comparison are still required.

### W12 / FLOW-02: targets report, live generation and refusals

2026-12-18, Linux x64. [Commands](../../tools/native_reports/README.md#check-the-targets-report).
Evidence: `.tetra/native-baselines/20261218-targets/`. Logs: `.cache/native-targets-jg3cb5xf/`.
Compared `validate-targets/main.go` (7e616343…) and its 24 tests with
`test-all/core_checks.sh`, `toon-format-check.sh` and release callers.
The new report path uses the pinned policy (1f7b3f5b…) for the fixed target
sequence, memory tiers, syscall and promotion data. CLI-specific identity,
run and evidence rules are independent of the producer. A live gate replaces
the no-report command behavior; the reader requires a report path.

- The recovered compiler (0de3df11…) generated both `inputs/` reports
  before the port. JSON and TOON matched the later `live/evidence/` files
  byte for byte. The host reported Linux x64 and x86, node-wasi and Chromium
  available. These runtime probes are separate from the reader.
- `ref/reader` (c367a5c7…) and `native/reader`
  (`b3f9793a8c86f9368847beceec3010841aa7fca740a1d2a56cbedaae53b60525`)
  agreed on 85 decisions: 17 accepts and 68 refusals. Compared all 340
  files per side. Only the 68 error messages differed. Checked every
  retained input digest and JSON syntax. Tests include x32 syscall
  numbering, ordered registers, missing ABI evidence, foreign host support,
  runner alternatives, optional layout bounds and freestanding claims.
  `verdicts.tsv`: `d19ede1e5b9eac096ac04c56c074e1d56d2353c78417f8bd56dcbebadffdc1d4`.
- `live/gate targets`: four successful calls with empty child environments.
  Verified both stream hashes for each call. `live/calls.tsv`:
  `8c06d045b9a5443f4c527cfe966f06cb8e8042a03817ea977b28a4a96d1cdee6`.
  In `failed/` a substituted reader in the compiler slot exited 2. The
  gate returned 1 after one call and kept stderr. Missing and altered
  policies exited 2 on the same valid input.
- The updated CLI, test and manifest stages reproduced 24, four and 15
  calls. The three control runs reproduced 54, 31 and 71 decisions.
  Compared all six TSVs and all 762 associated files to the previous
  manifest batch. The 24 reference tests passed offline (`target-go.log`).
  Native formatting and fast preflight passed. No host or CI switch.

### W02 / W12: correct the static-only island evidence

2026-12-18, Linux x64. Root: `.tetra/native-baselines/20261218-smoke-results/`.
Logs: `.cache/native-targets-jg3cb5xf/`. From `input/` run the old compiler
(0de3df11…) and the new one with fresh report names:

```sh
PATH='' "$compiler" smoke --target linux-x64 --run=true --islands-debug \
    --report live.json --report-format=both
PATH='' "$reference" smoke-report-to-checklist --validate-only --report live.json --format=json
PATH='' "$reference" smoke-report-to-checklist --validate-only --report live.toon --format=toon
```

- The original 70 cases passed, but the independent reader (c367a5c7…)
  rejected `debug.json`: the double-free reason did not state that coverage
  was static only. Changed just the reason the compiler emits for the four
  static checks. Both formats passed the same reference after the change.
  Compared both JSON reports after removing timestamps and the temporary
  parent directories of output paths. Only four reason strings changed.
  All 70 programs ran, including the overflow trap with actual exit 70.
  No live double-free, use-after-free, stale-epoch or wrong-island bypass
  was tested. The old report remains a negative control.
- Fast preflight passed. Repeated the DEV-01 procedure above using driver
  56bee5fd… and the previous compiler pin 0de3df11… for recovery.
  `cold1.log`, `cold2.log`, `recover.log` name three separate snapshots.
  Verified stages 2 and 3 and direct builds against the independent build
  `gate/compiler`: `1975fcb0c710b9ba7da1642287162b73b58eb2058862a918b45f905fd011eb02`.
  All four products matched their identical release manifests:
  `67842688cdfd5d7443f960efb614b041b4c03fa030ad1d8005241024d8b51fd1`.
  These are local builds. Do not transfer the previous isolated proof,
  recorded profiles or corpus receipts to this compiler.

### W12 / FLOW-02/04: smoke results and live evidence

Same root and logs. [Commands](../../tools/native_reports/README.md#check-smoke-results).
Compared the reference command (2772057d…), overflow policy (b522e398…),
TOON checks and smoke documentation checks. The native command supports
`--validate-only`. It checks consistent failed runs and legacy reports
without totals. The separate live gate requires success. Checklist edits
and CI still use the original route.

- `gate/gate` (f3e62a18…) ran 12 commands with empty environments. Both
  formats matched the catalog (fabb1253…) in order, source and exit code.
  Linux built 70 cases without execution, then ran 70 with island debugging.
  The web and WASI builds produced 12 and 10 modules respectively and
  three expected diagnostics each. Checked paths, headers and hashes,
  not WebAssembly execution. Read back eight reports and both streams
  per command. `gate/calls.tsv`:
  `1a7559ed31a8d3e09c49282ab9431e7ae08375a9bc3a315f549bbcb6a904022f`.
  With 0de3df11… instead, the same gate failed on call five, as required:
  `old/gate.err` reported the missing static-only explanation.
- `test` (dbdb71fb…) used identical inputs in `ref/` and `native/`.
  The two readers (c367a5c7… and a5c3fb82…) agreed on 14 accepts and
  47 refusals. Of 244 files per side only 47 diagnostic texts differed.
  Controls cover all five island rows, actual traps, gated unavailability
  and attempts to claim runtime coverage for a static check. Both verdicts:
  `7ec15705f41b7843d3283b30b793eb896c1f8be2268d510f9cd6f9bb85a66ffa`.
- The shared list and integer checks reproduced all 35 list and 85 target
  decisions. Compared 143 and 340 files to the earlier native runs. Only
  target fraction, overflow and underflow diagnostics changed. The 30
  focused reference tests passed offline (`smoke-go.log`). Native format
  and fast preflight passed (`smoke-format2.log`, `preflight-smoke.log`).

### DEV-01 / M09 / W02: isolated smoke build, replay and editor

Same paths. [Bootstrap procedure](../../tools/native_bootstrap/README.md).
Used the prior recovered driver in `20261218-reports/recovered/`.
The separate `bootstrap.sh --self-host -o` build (`reference.log`) matched
1975fcb0…. Before proof, verified the prior dependency index (43a24900…)
and substituted only that reference compiler identity. The new index
(1b72f744…) and compiler were the only changes to `trial.json`:
`bd701062cd6cdfe0a66229bd4512e54fbad99262ae0efa290ea4235a9f069b4a`.

- `prove`: two cold seed builds and recovery in independent namespaces.
  The three uncached source runs passed 48 cases each. Checked each
  receipt against the report and dependency index. `proof/proof.sha256`:
  `adc3daf0de73b9c6351ad32ad2caa67b8ab25d9d95f9a313bb92ea470c296432`.
- `installed`: 34 calls. The prior compiler failed with exit 1 without
  publishing `stale/`. `bare/installed.sha256`:
  `52563855f2b54df9fbb68bbcc061cbc5e6503161cefebdff9f88a39678fe8b2c`.
  `samples`: 69 calls. `samples/samples.sha256`:
  `fd62579a4b7cfc3ac472d01d55fa01fb56407d856a88c1152504183d7ac9e0ee`.
  Verified all three manifests against the logs and rehashed 62, 156
  and 348 local entries. Private roots are in `proof.log`, `installed.log`
  and `samples.log`.
- [Isolated replay](../../tools/native_parity/README.md#isolated-linux-x64-replay):
  same `20261218-layers/parity`, `20261214.t4corpus` and Linux profile.
  Only the compiler line differed from the previous 73bc68bf… result.
  All 6,135 checks and 6,135 builds retained their outcomes, including
  the 444 check and 286 build differences. No product execution claimed.
  `full/replay/results.tsv`:
  `ff8ea66b4e34bb30ddf505c8b92f3d634733ed133c4e1e83cf6795b9d769995f`.
- [Editor](../../tools/native_editor/README.md) (05431a8d…) against
  `recovered/tetra`: 39 protocol replies, four refused mutations and
  one accepted original. Read back the lifetime and distinct responses.
  Definition returned null before open, -32602 after close and the new
  location after reopening. Both live sessions passed (17 and 12 replies);
  the edited program exited 42. Evidence under `lsp/`:
  `protocol/evidence.sha256`:
  `b80b36fb589188486c8b9e7b3de6fa9fdb44ce75cb5fcbe82f15340db75f0688`.
  `session/evidence.sha256`:
  `1bcae5a83e7ef78cf350e1362242c3ee4457c59c94b566f3679b393a47c241b9`.

### M04.2/8 and DEV-06: generation after the smoke correction

Same root. The Linux trial profile now matches the independently derived
`trial.json` above byte for byte. Updated the launcher and source trial
pins together. The generation driver retains the diagnostic compiler as
a historical pair with 636232f1…, independently of the current profile.
No production installation, script or CI caller changed.

- [Single-output fixture](../../tools/native_generation/README.md) with
  `generator` (46c801e1…). Both source runs passed one test. Verified
  compiler, reader, source receipt, input manifest, generator, dependency
  and artifact hashes. Both runs per compiler emitted the original
  `value.t4.in` bytes. Digests of `result/generation.json`:
- `generation/` (1975fcb0…), attempt `1797560030773408407-603456`:
  `1d2a54abe6dcb647c1f1e6b21436e2485a53b3490d7ebdbe56576ce1987e246e`.
- `prior/` (0de3df11…), attempt `1797560036296608703-603562`:
  `21af63fed3716f18b46bbd4d7e4e6971be2565951c8f81af67ed65db8535b12d`.
- With the older reader (a1480dcf…) both `-wrong/` runs refused before
  history with exit 2 and `missing or changed input: verify`. The trial
  audit and formatter passed (`profile-audit.log`, `profile-format.log`).

## Open gates

- M00–M04: reconcile the full baseline, isolation and host checks. Review W01 differences
  and syntax coverage. Verify historical generator provenance and additional generator profiles.
  Dynamic effects, services and undeclared inputs still need full work.
- M05: compare other target profiles, dynamic inputs and service state. Affected results
  remain local evidence, not a required gate.
- M06: review the 24 comparisons, Capsule policy differences, bounded Flow grammar, coverage and
  reduction of new failures independently before retiring any reference.
  Performance observations apply to Linux x64 source tests only. Typed mutation is
  limited to supported scalar sites from checked units. Local reviews are not authenticated.
- M07–M08: extend admission, grouping and scheduling to more profiles and launchers. Check
  hard cancellation during cleanup, external inputs and physical memory pressure. Expand
  the W01 comparisons to required profiles, distinct CI candidates, live nested capture
  and installed package rollback before changing callers. Resolve the reader exit
  difference and verify telemetry in the actual CI environment.
- M09–M15: finish all fixture kinds and sensitivity controls, internal checks,
  obligation mapping, remaining host tools, CI, distribution and recovery.
  Resolve the 36 historical tight-cap differences above without masking failures.
  Retirement requires independent review, cold comparisons and rollback.
  No final gate on an uncommitted candidate.
