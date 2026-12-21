# Native Tetra development and verification plan

**Decision:** keep the self-hosted compiler and its test engine. Fix two correctness defects
first. Move the six Verify Native actions into a Tetra tool. Replace the Go checks in measured
batches, then move the surrounding development, CI and release logic. Retire an old path only
after its replacement has demonstrated the same obligations, including failures.

**Status:** proposed work, 2026-12-16. No box below is an execution receipt. This is a delivery
plan for the verification part of [GOAL.md](../../GOAL.md), especially S0.3, S7.3, S7.5 and S9.3.
It does not change release policy or the
[compiler cutover record](../../tetra-compiler/MIGRATION.md).

- Start with [the first five changes](#first-five-changes). Continue through M00–M15 in order.
- Use the [case migration playbook](native_casebook.md) to divide the work into W01–W14. A wave is
  a group of related tests, not a second schedule.
- Use the [acceptance matrix](native_acceptance.md) for reproducible success and failure checks.
  The matrix IDs are stable. A changed test needs new evidence.
- Keep the editable register outside the build. It is a dated inventory for assigning work.
  Production gates must read reviewed project inputs and fresh evidence, never a spreadsheet.

## Delivery order

| Milestones | First usable result | What still depends on Go |
| --- | --- | --- |
| M00–M02 | Reliable discovery, safe listing and a frozen comparison | The independent gate |
| M03–M04 | One native run with an independently checked result | Other Verify actions |
| M05–M08 | Native history, experiments, scheduling and source CI | Compiler and tool tests |
| M09–M10 | Native compiler comparisons and case-by-case replacements | General Verify and CI |
| M11–M13 | Native bootstrap checks, developer tooling and CI | Remaining release paths |
| M14–M15 | Reproducible packages and a native recovery drill | No required dependency |

The first switch changes only source testing. The last switch removes the old recovery path.
Do not wait for the last switch to deliver the first usable native run.

## What becomes independent

| Boundary | Today | Required end state |
| --- | --- | --- |
| Test a package | Native compiler and source runner | Works with a single CLI outside Git |
| Verify a project | Go manages native runs | Tetra plans, runs, checks and replays them |
| Test the compiler | Go tests plus native fixtures | Tetra checks behavior and invariants |
| Develop the toolchain | Go, shell, Python and JS checks | Tetra owns required project logic |
| CI and release | Mixed runners and evidence readers | Tetra makes each project verdict |
| Recovery | Native seed and a Go reference path | Verified native seed and native recovery |

"Independent" means a clean, supported machine can rebuild, edit, test, diagnose, verify, package
and reinstall Tetra without Go tools, Go-built helpers, Go source, Go caches or a Go reference
service. The normal route must also stop requiring Python, Node or shell **for project logic**. A
wrapper that merely launches the old implementation does not qualify.

Keep explicit boundaries. A CI service may schedule jobs and store artifacts. Git may supply a
tree. The OS may provide processes, files and system libraries. A real WASM engine, C ABI peer,
debugger, database, display, QEMU guest or target host may be the thing under test. List each
exception, its purpose, version and applicable profiles. No exception may choose tests, approve a
skip, grade a result or decide promotion. Keep comparison implementations isolated. If a product
still requires a Go service, record the dependency and keep that profile open.

## Evidence behind the sequence

This baseline describes a working tree based on `defabda23b75943a89a85af4371a814c615621ba` with
local changes. It is **not** a release candidate. Recreate its inventories against the actual
migration candidate before accepting a single mapping.

| Population | Observed | What it does not establish |
| --- | ---: | --- |
| Source declarations in three roots | 48 in 24 files | Compiler or CI coverage |
| Named Go entries on Linux amd64 | 15,457 | Dynamic children, setups or actual runs |
| Unique names across five build contexts | 15,458 | A run on five hosts |
| Go packages with named entries | 463 | One replacement per package |
| Pinned compiler inputs | 6,135 | Execution of the extracted programs |
| Reviewed historical check/build differences | 730 | Permission for a new difference |
| Registered repository commands | 135 | That every command is still required |
| Test tier entries | 16 | All workflows, release jobs or tool actions |

The native source inventory is 8 under `examples`, 6 under `lib` and 34 under `packages`. An
examples-only command is a smoke test. The current CI source stage already requests all three.
Count declarations and validate identities, including original indices after filtering. Do not
hard-code 48 as the future requirement.

The working native candidate returned `tetra.test.inventory.v1` without a tool on PATH. The
installed launchers observed during the audit did not recognize `--list`. Record the actual
executable rather than relying on its name or reported version:

- Installed `tetra` and `t`: `f1ce3be8336cdc16ccaacf8938c4d4ee7c28be116a16f9002a61c807e0a5dc32`.
- Isolated candidate: `6be83c54221c27a8528fa443882c27779e6cc294aad6dd460dd526cc4ab33df0`.

These hashes identify observations only. A changed candidate must have a new manifest. Two audit
reproductions dictate the first fixes:

1. The parser accepted `test"compact":`. When that was the only test in a file, the byte prefilter
   could drop it. A second file with a passing test made the combined required run succeed. Adding
   the space exposed the failure. Nonempty output alone does not prove completeness.
2. In an empty non-Capsule directory, `test --list --target=linux-x64 --report=json` with no path
   terminated by signal 11. The target selector can infer an ABI suite before source listing
   initializes its inventory. This is a lead to trace, not a proven crash site.

At the initial audit, the live and frozen inventories had the same keys, but one file
hash differed by a final LF. That reconstruction no longer suffices after later source
changes. Use [the recovery recipe](native_casebook.md#recover-the-frozen-corpus) and the
exact historical inputs. Do not normalize, edit the example or change a pin to make
the comparison pass.

## Keep three responsibilities separate

1. **`tetra test`** owns parsing, compilation, filtering, isolation, running cases and emitting
   reports. It must work alone. Keep target suites, source tests, benchmarks and doctests
   distinct.
2. **`tetra verify`** is the proposed entry for the coordinator. Build it as a separate Tetra
   program from a small project, provisionally `tools/verify`. Let the CLI dispatch to the
   matching installed sibling. This keeps history, execution policies and test plans out of the
   compiler. A missing or incompatible sibling must give a diagnostic. Never search the current
   project for an executable by default.
3. **Independent expectations** come from a separately reviewed source inventory, fixture
   manifests, known answers, external target observations and invariant checks. The compiler under
   test may enumerate cases. It may not be the only source of what should have run. One report
   decoder can serve many gates without becoming its own independent oracle.

Keep `scripts/ci/verify native …` as a compatibility route during migration. Route that action
**before** the existing Go bootstrap only when M08 passes. Leave unrelated Go Verify actions
unchanged until their own gates pass. Names such as `tetra verify native run` below describe a
target interface, not commands already available.

### What the four existing paths do

1. The self-hosted CLI compiles Tetra test declarations, isolates each case and reports the
   outcome. Retain this engine and repair it in M01.
2. The [Go CLI test command](../../cli/internal/cmd/test_command.go) has a separate
   [package planner](../../cli/internal/cmd/test_package.go). It calls
   [PlanTestFile](../../compiler/driver/test_package.go) to turn declarations into callable code
   and has its own [execution helpers](../../cli/internal/cmd/test/execute.go). Use its behavior
   as a comparison for M07 and W02. Do not install a Go fallback inside the native CLI.
3. The Go tests of the compiler and tools call compiler APIs, inspect internal data, run programs
   and check scripts. They cannot be replaced by rerunning the 48 user-source tests. W02–W14 map
   these different obligations individually.
4. Verify coordinates work. Its native action already starts a Tetra compiler, but the Go
   coordinator owns snapshots, history and experiments. Separately,
   [the CI source stage](../../scripts/ci/test-all/core_checks.sh) invokes the Go declaration and
   report checker. Replacing either one alone leaves the other Go dependency.

### Current code to reuse

- [Native entry and file queue](../../tetra-compiler/driver/tests.t4),
  [suite selection](../../tetra-compiler/driver/target_matrix.t4),
  [case isolation](../../tetra-compiler/driver/tests.parts/case_host.t4),
  [IR suite](../../tetra-compiler/ir/suite.t4),
  [results](../../tetra-compiler/driver/results.t4) and
  [runner cache](../../tetra-compiler/driver/results.parts/test_cache.t4).
- [Verify launcher](../../scripts/ci/verify),
  [command dispatcher](../../tools/cmd/verify/main.go),
  [native actions](../../tools/internal/verify/native/command.go),
  [execution](../../tools/internal/verify/native/runner.go),
  [images](../../tools/internal/verify/native/images.go),
  [history](../../tools/internal/verify/native/history.go) and
  [experiments](../../tools/internal/verify/native/experiments.go).
- [Go report checks](../../tools/internal/verify/testreport/report.go),
  [independent source reader][source-reader],
  [test selection](../../tools/internal/verify/selector/selector.go) and
  [skip rules](../../tools/internal/verify/skips/skips.go).
- [Bootstrap](../../scripts/dev/bootstrap.sh),
  [full self-host suite](../../scripts/dev/selfhost.sh),
  [clean environment](../../scripts/tests/selfhost_clean.py),
  [differential replay](../../scripts/tests/selfhost_parity.py),
  [CI contracts](../../scripts/ci/README.md) and
  [release checklist](../checklists/v1_0_release_gate.md).

[source-reader]: ../../tools/internal/repocmd/validate-test-report/source.go

## First five changes

Make each change independently reviewable. The first two test failures must be demonstrated
against a pinned baseline before working on speed.

1. Freeze the current dirty-tree inputs and a matching compiler in private storage. Save source
   lists, expected failing cases and the historical input recipe. Do not replace `./t` or
   `./tetra`.
2. Add the two-file regression and its single-file variant. Replace the lossy prefilter. Verify
   both files appear exactly once and the intentionally false case fails.
3. Add the no-path listing regression. Split operation selection from target execution, then
   retest ordinary, implicit and explicit target suites.
4. Specify report validation with malformed, empty, filtered and omitted-case fixtures. Use the
   independent parser while building the Tetra reader. Validate JSON and TOON.
5. Build a small Tetra executable that can run one known case from a sealed input, detect one
   missing case and report one controlled failure with no Go process. Expand this path before
   adding convenience features.

## Milestones and gates

Each milestone has a responsible role, prerequisites, a minimum change set and an exit test.
Owners below are roles to assign, not named people. Use the prior accepted path until all checks
for the replacement pass. A hold blocks promotion, not investigation.

### M00 — Freeze a reproducible starting point

Owner: build and test maintainers. Requires: none. Checks: BASE.

- [ ] **M00.1 Identify inputs.** Record the commit, working changes, untracked inputs, submodules
      if any, tool versions, env allowlist, OS, architecture and content hashes. Include new
      native files and deleted paths. Exclude scratch, history, secrets and generated reports.
- [ ] **M00.2 Separate executables.** Keep installed, working, seed, reference and newly built
      compilers under distinct names. Bind each receipt to the executable digest. Probe the
      required flags before execution. Reject an incompatible version before parsing a report.
- [ ] **M00.3 Rebuild safely.** Use the documented native bootstrap with `--self-host -o` and a
      new output path. Capture stage identities, stage 2/3 equality and the matching direct
      rebuild. Preserve the previous seed and launchers. Run the full bootstrap checks before any
      future cutover.
- [ ] **M00.4 Capture the inventory.** Record source ID sets, per-root and per-target counts, Go
      build contexts, tagged tests, entry points, scripts, test tiers and every workflow caller.
      Compare paths as well as hashes. Establish which reference data is stable and which is live.
- [ ] **M00.5 Secure the baseline.** Verify the 6,681-file historical snapshot and the single-LF
      reconstruction. Preserve exact historical data outside disposable caches before editing
      embedded sources. Record retrieval rights and retention. Test restoration without the live
      checkout.
- [ ] **M00.6 Measure representative work.** Save a successful run, a deliberate failure, an empty
      filter, a time limit, an interrupted run, a cold build and a warm repeat. Keep raw exit,
      stdout, stderr and resource counters. A historical pass cannot fill a new blank.

Exit: another operator can identify and recreate both the current and historical inputs. If a
required file or stage is missing, label the run incomplete. Do not build a new reference from the
candidate's output.

### M01 — Fix source discovery and execution safety

Owner: compiler driver. Requires: M00. Checks: CORE.

- [ ] **M01.1 Reproduce compact syntax.** Add compact, spaced and mixed files to the existing
      self-host regression fixtures. Include test and benchmark lookalikes in comments, strings
      and identifiers. Verify individual files, directories and multiple roots.
- [ ] **M01.2 Use language tokens.** Replace the whitespace-only condition in `contains` with a
      conservative token scan or parser-backed selection. A fast path may overselect a file but
      must not omit a declaration. Let the parser diagnose malformed input. Separate tests and
      benchmarks.
- [ ] **M01.3 Resolve the operation first.** Define source listing, source execution, benchmark,
      doctest and target-suite modes before any probe. For list plus target with no path, choose
      source listing in the current directory. Reject explicitly conflicting suites with status 2.
      Preserve the existing default for a normal no-path target run.
- [ ] **M01.4 Trace the crash.** Capture the failing phase, call stack and initialized tables.
      Check entry into `matrix.run`, allocation in `start_cache` and index use in `inventory`.
      Prove the cause with a minimal failing test and a fixed trace. Never paper over a signal by
      printing an empty list.
- [ ] **M01.5 Prove isolation.** Keep one fresh child per case. Exercise assertion failure,
      signal, timeout, descendants, output pressure, launch failure and interruption. Close
      descriptors, drain both streams, reap children and preserve later cases. Keep partial
      results separate from success.
- [ ] **M01.6 Check boundaries.** Exercise the current 4,096 suite entries, 32,768 result slots
      and 4 MiB name storage at and past the limits. Count UTF-8 bytes. Refuse overflow before
      output or split into complete, independently identified shards. Never truncate the expected
      set.

Exit: no silently lost case and no fatal signal on the mode matrix. A deliberately failing case
stays visible at jobs 1 and 4. Retain the current scheduler and disable optional cache reuse while
diagnosing discrepancies.

### M02 — Define one report contract and independent expectations

Owner: test protocol maintainers. Requires: M01. Checks: SPEC.

- [ ] **M02.1 Define identity.** For source tests keep the normalized relative filename, original
      declaration ordinal and decoded name. Benchmarks consume ordinals. A rename or reorder
      requires an explicit mapping. Keep package, target, operation and input digest in the parent
      plan.
- [ ] **M02.2 Freeze examples.** Collect successful, failing and invalid inventories, JSON, TOON,
      text diagnostics and CLI statuses. Include identical names in different files, Unicode,
      escaping, multi-line labels and gaps. Pin expected data independently of the program being
      tested.
- [ ] **M02.3 Separate validity from verdict.** A well-formed failure report is valid diagnostic
      data. A pass requires a nonempty complete selection, coherent statuses and success for every
      required case. A stored report alone cannot prove freshness.
- [ ] **M02.4 Keep two observations.** Compare independently collected declarations to the CLI
      listing, then compare that exact selection to the run. For repository suites also compare a
      reviewed expected-ID set. A new or missing ID needs an explicit source change and review.
- [ ] **M02.5 Specify filtering.** Preserve the full native CLI syntax. During dual validation,
      accept the documented intersection or refuse unsupported patterns explicitly. Do not
      reinterpret the pattern as a substring. Bind the filter, flags, roots and target to the
      plan.
- [ ] **M02.6 Plan compatibility.** Keep `tetra.test.inventory.v1` and existing result fields
      stable. Put new provenance in a separate receipt. Specify reader limits, null policy,
      duplicate handling, required and optional fields, unsupported schema errors and a migration
      test for old records.
- [ ] **M02.7 Keep history stable.** Give each reviewed repository case a durable key separate
      from its filename, ordinal and display name. Bind that key to the exact declaration in each
      candidate. Preserve it across an approved move. Record splits and merges as explicit links;
      never transfer an earlier pass to changed code. For unregistered user projects, label
      inferred identities as local to the snapshot.

Exit: one approved set of positive and negative fixtures drives every reader. The independently
maintained negative set must catch a case omitted from **both** list and run.

### M03 — Provide the host operations the coordinator needs

Owner: core library and CLI. Requires: M02. Checks: HOST.

- [ ] **M03.1 Prove a small dependency graph.** Build a standalone Tetra executable using the
      installed core library. Compare compiler module, import and fragment counts with limits in
      `frontend/catalog.t4` and `sema/symbols.t4`. Measure actual reachable counts, not just
      source lines. Keep the tool outside the compiler's dependency graph.
- [ ] **M03.2 Audit the existing library.** Start with
      [processes](../../lib/core/process/process.tetra),
      [capture](../../lib/core/process/capture.tetra), [files](../../lib/core/fs/fs.tetra),
      [SHA-256](../../lib/core/crypto/sha256.tetra) and [JSON](../../lib/core/json/codec.tetra).
      Add only missing operations; expose reusable functions with documented ownership and error
      behavior.
- [ ] **M03.3 Supervise processes.** Pass argv without shell expansion. Support an exact working
      directory and environment, no inherited stdin, bounded simultaneous output capture,
      monotonic deadlines, process-group cancellation, child cleanup and separate exit and signal
      records. Test partial writes and inherited pipe handles.
- [ ] **M03.4 Control files.** Implement private output creation, stable path ordering, no-follow
      traversal, regular-file checks, file identity checks, hashing during copy, locks, atomic
      replacement and a defined recovery sequence. Keep untrusted outputs away from the receipt
      writer.
- [ ] **M03.5 Decode bounded input.** Support strict JSON and TOON, duplicate detection, checked
      numbers, valid UTF-8 and resource limits. Reuse the existing library or extract shared
      routines. The expected-case reader must not call the runner's lossy prefilter.
- [ ] **M03.6 Define ports.** Ship Linux x64 first. Specify unavailable operations on Linux arm64,
      macOS and Windows. Record what needs an OS adapter for process groups, file identity, pipes,
      locking and time. Reject unsupported capabilities before making a pass claim.

Exit: a standalone Tetra program launches a child, captures both streams, cancels a process tree
and publishes a complete private result. A failed primitive keeps its dependent action disabled.

### M04 — Move the full native run to Tetra

Owner: Verify Native. Requires: M03. Checks: RUN. Wave: W01.

- [ ] **M04.1 Implement the command boundary.** Preserve the six action names and their option
      scopes. Start with `run`, explicit compiler path, jobs 1–4, cache on/off and the current
      Linux x64 default. Validate argv before reserving resources. Separate machine output and
      diagnostics.
- [ ] **M04.2 Build a sealed input.** Start with the three source roots and reproduce current
      traversal. Extend the image to manifests, lockfiles, fragments, import resolutions, runtime
      assets, generated inputs, declared fixtures and environment values before claiming replay.
      Hash file roles as well as bytes. Refuse ambiguous paths and changes during copy.
- [ ] **M04.3 Implement independent selection.** Walk eligible source files from the sealed image.
      Read declarations with an independent token-aware reader or separately built parser. Check
      it against hand-authored cases and the current Go reader. Use an explicit, reviewed
      inventory for required repository suites. Report additions, deletions and renames
      separately.
- [ ] **M04.4 Plan before running.** Write a unique attempt and the exact expected case IDs and
      profile before launching the compiler. Store immutable source and compiler digests.
      Cross-check its list and input hashes. Reject discrepancies before execution. A caller
      cannot infer required work from the report.
- [ ] **M04.5 Execute and reconcile.** Run the sealed case set with `--require-tests` and JSON.
      Keep the current two-minute CLI invocation limit until an explicit profile changes it.
      Verify ordered IDs, target, totals, case outcomes, durations and process status. Recheck
      sealed sources and executable identity afterwards.
- [ ] **M04.6 Persist evidence.** Write an attempt directory first. Keep logs, raw inventory, raw
      report, observed hashes, timing and terminal reason. Commit the final receipt atomically. A
      failed run may have a complete failure receipt. A crash while verifying cannot create a
      success receipt.
- [ ] **M04.7 Exercise both implementations.** Map all 20 report-reader tests and four Verify
      Native entries. Port the run-related assertions now; reserve the history and experiment
      assertions for M05 and M06. Force the real compiler path for the conditional end-to-end
      test. Compare both readers on the same immutable fixtures and both runners on the same
      inputs.
- [ ] **M04.8 Build the dependency graph.** For each case, record its compilation unit, resolved
      imports and fragments, runtime, fixtures, generators and relevant configuration. Keep
      reverse edges from inputs to cases. Reconcile the graph with compiler observations and the
      independent image. On a cycle, preserve the compiler diagnostic. On missing information,
      mark selection unsafe and run the full applicable set.

Exit: one complete, independently checked native run works with no Go process. W01 run and report
checks pass, including rejection of an intentionally corrupt report. The old route is still
authoritative.

### M05 — Move recorded runs, selection and regression diagnosis

Owner: Verify history and selection. Requires: M04. Checks: STATE.

- [ ] **M05.1 Preserve history.** Read old records without modifying them. Use a distinct store
      for new records. Validate unique run IDs, timestamp ordering, file digests, source images
      and report links. Mark records without sufficient provenance as view-only. Never synthesize
      missing evidence.
- [ ] **M05.2 Implement repeat.** Accept 1–20 full attempts. Refuse affected selection with repeat
      above one. Store all attempts, including the first failure. Classify consistent passes,
      consistent failures, mixed outcomes and incomplete data separately. Mixing incomparable runs
      cannot establish instability.
- [ ] **M05.3 Implement affected selection.** Compare the effective dependency closure with the
      last compatible, complete, successful baseline. Select all tests in a changed file or
      package as required by the compilation unit. Force full work on new/deleted IDs, incomplete
      dependency data, changed configuration or a failed latest run. Log each inclusion and
      exclusion.
- [ ] **M05.4 Keep partial evidence partial.** Model a partial receipt as a delta with a parent
      ID. Reconstruct a complete view only if every reused entry has a valid proof. Do not make it
      the new full-run baseline by accident. No affected inputs returns status 1 and no pass;
      required profiles still run fresh.
- [ ] **M05.5 Implement repro.** Rehydrate the original image, same compiler, arguments, jobs,
      cache policy and environment. Report both the new verdict and whether outcomes match. A
      reproduced failure still exits 1. State any unrecorded timing, device, service or scheduling
      inputs.
- [ ] **M05.6 Implement bisect.** Search recorded snapshots for a common passing then failing
      identity. Verify endpoints, compiler, profile and order. Replay the apparent boundary and
      its neighbors. Stop on missing, inconsistent or mixed outcomes. Report a bounded interval
      rather than an unproven causal commit. Git search is a separate future feature.
- [ ] **M05.7 Bound retention.** Add an explicit storage budget, protected baseline and failure
      pins, references from deltas, an expiry preview and a recoverable maintenance action.
      Preserve old history by default. A missing dependency makes replay unavailable; it never
      permits silently using today's source.

Exit: replay and history agree on fixed runs; a shared dependency edit selects all dependants.
Compare every sampled affected run with a fresh full run. One missed failure disables affected
selection for that input class.

### M06 — Move experiments and performance diagnostics

Owner: test quality and performance. Requires: M05. Checks: LAB.

- [ ] **M06.1 Port mutation.** Start with booleans, equality and arithmetic outside tests and
      benchmarks. Preserve stable order and a budget of 1–100. Require a passing baseline. Modify
      only private copies. Distinguish killed, survived, invalid, timed out and infrastructure
      failures. A compile error is not a kill.
- [ ] **M06.2 Port property tests.** Preserve the standalone `invariant(value: Int) -> Bool`
      contract, signed seed, 1–256 inputs, bound 1–1,000,000,000 and boundary samples. Pin sample
      vectors. If the generator changes, retain replay by saved input and record its algorithm.
- [ ] **M06.3 Minimize a failure.** Confirm the first counterexample, shrink toward zero within a
      budget, recheck the reduced failure and save exact standalone source. Report a locally
      reduced example, never a universal minimum. A changing answer is an instability signal.
- [ ] **M06.4 Preserve fuzz work.** Separate deterministic seeds from timed exploration. Retain
      real target-specific `--fuzz` suites separately from the 24 Go fuzz entry points. Port each
      generator, invalid-input oracle, invariant and minimized regression into the relevant wave.
- [ ] **M06.5 Measure overhead.** Capture discovery, compile, wait, execution, wall time, CPU,
      peak RSS, cache eligibility and hits, bytes written and first useful failure. Record the
      target, machine, optimization, input size, noise and comparable baseline. Do not add
      overlapping worker times to wall time.
- [ ] **M06.6 Define regression policy.** Reuse existing limits and
      [stress procedures](fuzz_property_stress.md). Compare like-for-like paired samples. Preserve
      a failing sample and a control rerun. Without stable measurements, report an unknown trend
      rather than promoting a threshold.
- [ ] **M06.7 Mutate typed syntax.** Replace the compatibility token scan with mutations on Tetra
      syntax nodes. Bind each candidate to the file, node kind, source span, operator and input
      digest. Require a compatible type and change exactly one expression. Reparse and check the
      variant before executing it. Exclude tests, benchmarks and generated helpers. Keep invalid,
      duplicate and reviewed equivalent mutants separate from survivors.
- [ ] **M06.8 Extend generators by type.** Add numeric edges, valid Unicode strings, bounded
      collections and structures with constraints. Cap depth, bytes and samples separately. Derive
      each case's random stream from the seed, generator version and sample index so jobs 1 and 4
      generate identical inputs. Record rejected samples; exhaustion is not a pass.
- [ ] **M06.9 Save replayable counterexamples.** Reduce strings by code point, collections by
      ranges and elements, and structures by fields while preserving constraints and the original
      failure. Automatically retain both original and reduced inputs, the failure fingerprint,
      seed, generator, toolchain and a local replay command. Promote a minimized example to a
      permanent regression only after review.

Exit: each experiment works without Go. Known mutants and counterexamples reproduce. A survivor, a
zero-kill run, corrupted experiment data or a flaky outcome cannot become a pass.

### M07 — Improve scheduling, package compilation and caching

Owner: compiler driver and performance. Requires: M06. Checks: SPEED.

- [ ] **M07.1 Establish a benchmark.** Keep the 48-case baseline. Add a real multi-file package
      with more than 50 cases so a filter selects exactly 50. Include shared imports, fragments,
      distinct packages and a deliberately slow first file. Measure current jobs 1 and 4, cold and
      warm.
- [ ] **M07.2 Drain completed workers.** The file queue currently waits for the oldest slot.
      Refill the next free slot as soon as any file finishes. For single-file case batches, refill
      completed cases without waiting for the slowest. Preserve stable output order by original
      ID. Account for blocked output pipes.
- [ ] **M07.3 Share a budget.** Limit the whole process tree to four concurrent builds or compiler
      processes. Reserve a slot for a supervising compiler when applicable. Coordinate file and
      case parallelism, admission of heavy tests, process cleanup, memory and time. Do not
      multiply four outer jobs by four inner builds.
- [ ] **M07.4 Define compilation units.** Move from the current file-oriented driver toward one
      runner per compatible package under S7.3. Resolve module identity, Capsule roots, fragments,
      includes, visibility, target and options first. Preserve standalone files and per-file
      identities. Map duplicate test names in different files to different internal symbols.
- [ ] **M07.5 Preserve isolation.** Link helpers once where valid. Reset state through fresh case
      processes. Compare diagnostics, exit codes, captured bytes and declaration order against the
      file runner. If two files cannot form a package, keep explicit separate units with a reason.
- [ ] **M07.6 Partition the cache key.** Today the key includes all arguments and the working
      directory, and the lookup saves late compilation work. Prove which arguments affect
      generated bytes. Only then separate build inputs from report and scheduling options. Test
      moved directories and path-sensitive diagnostics before allowing relocation.
- [ ] **M07.7 Validate every cache hit.** Bind compiler, effective flags, target/ABI, runner
      layout, resolved inputs and relevant external files. Validate integrity, ownership,
      publication and concurrent writes. Rebuild on doubt. Keep profile, unsupported target or
      untracked link input paths uncached. Execute every selected case on a hit.
- [ ] **M07.8 Compare speed and correctness.** Keep separate measurements for scheduling, grouping
      and cache changes. Report raw samples and p50/p95. State whether the S7.3 goal of 50
      filtered tests under two seconds holds cold, warm, both or neither. Do not use a warm cache
      to claim a cold result.
- [ ] **M07.9 Schedule from measured cost.** Learn duration and peak memory by compatible package,
      target and execution profile. Start longer ready work early when it fits. Reserve capacity
      for high-memory cases, age waiting work and break ties by stable ID. Ignore stale or
      incomplete records. Fall back to a deterministic queue when history is absent. Measure time
      to first failure and time to completion.
- [ ] **M07.10 Bound the executable cache.** Define size, age and disk-space limits. On
      publication or startup, automatically evict only eligible, unused entries in the configured
      private cache. Protect pinned runs and open readers. Use a lock, recheck identity and record
      reclaimed bytes. Never prune history or an unrelated cache. On uncertainty, bypass caching
      and report why.

Exit: exact behavioral parity for the old and new units, verified process limits and a
reproducible timing report. A slow optimization stays off. A semantic mismatch restores file mode
and rejects the new cache namespace.

### M08 — Switch the source stage and Verify Native

Owner: CI and CLI maintainers. Requires: M07. Checks: CI. Wave: W01.

- [ ] **M08.1 Establish matching inputs.** Run the Go and Tetra coordinators against the same
      sealed source and compiler with separate caches and logs. Compare selected IDs, outcomes,
      skip reasons and exit classes for all six actions. Do not compare nondeterministic timestamp
      or wall-time strings.
- [ ] **M08.2 Test disagreement.** Use a synthetic omitted declaration, malformed report, failure,
      changed image and unsupported filter. Both paths should detect each violation of their
      shared contract. For corrected behavior, document the old defect and the required new
      answer. Never grant the old implementation a veto over an independently proven fix.
- [ ] **M08.3 Wire developer entry points.** Build a matching coordinator with the candidate. Test
      `tetra verify native …`, its short launcher and the existing script. Keep `tetra test`
      usable without it. Check missing, mismatched and unavailable tools outside the checkout.
- [ ] **M08.4 Switch one CI stage.** Change the source stage in
      [core checks](../../scripts/ci/test-all/core_checks.sh) and
      [Linux CI](../../.github/workflows/ci.yml). Preserve paths, telemetry, exact filters and
      failure propagation. Keep the old parser as a separate comparison job until the independent
      inventory survives the removal test.
- [ ] **M08.5 Update the execution contract.** Change the canonical plan, inventories, consumers,
      hashes, tests, docs and fixtures together. Cover quick, full and stabilization modes.
      Confirm one source stage per mode and no repeat of expensive unrelated gates.
- [ ] **M08.6 Prove independence.** Run the new source gate under observation without Go, its
      cached binaries or reference data available. Keep separate old and new receipts. Test
      switching the isolated trial back without changing the selected source set.
- [ ] **M08.7 Specify the public commands.** Keep one implementation per action. Add optional
      aliases for affected, repeated, mutation and property runs only after their routes pass.
      Document which commands need the coordinator, which remain standalone, how to select a
      profile, and where history lives. Do not advertise unimplemented flags. See the
      [routing proposal](native_casebook.md#proposed-cli-routing).

Exit: all six native actions and the source gate pass the comparison policy below. Only this scope
is now Tetra-owned. The broader Go verifier and compiler suites remain mandatory until their
specific replacements pass.

### M09 — Build the compiler test harness and portable corpus

Owner: compiler QA and language maintainers. Requires: M08. Checks: PAR.

- [ ] **M09.1 Separate fixture types.** Support parser-only, checker, diagnostic, build, product
      inspection, execution, internal invariant, multi-file project, service, fuzz and benchmark
      cases. Do not turn a negative program into a normally compiled `test` block.
- [ ] **M09.2 Define data, not shell.** Use typed fixture records with source, dependencies,
      flags, target, expected status, expected diagnostics, artifact checks, optional runtime
      oracle and resource limits. Invoke the compiler with argv. Reject unknown test kinds rather
      than running arbitrary text.
- [ ] **M09.3 Preserve historical inputs.** Convert the existing literal programs into exact
      standalone bytes with provenance and input closure. Retain sorted keys, original locations,
      file and manifest hashes and both verdict maps. Prove an offline replay after removing
      access to Go sources and the original local cache.
- [ ] **M09.4 Port differential comparison.** Implement the current check and build modes in
      Tetra. Preserve module paths, artifact checks, negative diagnostics, timeout handling,
      reviewed decisions and stale-decision detection. Compare the two implementations over all
      12,270 observations. Keep a live, growing corpus separate.
- [ ] **M09.5 Enable internal checks.** Build private test programs against the relevant Tetra
      compiler modules or expose narrowly scoped test-only observations. Check machine-readable
      facts, normalized trees or object sections. Keep these hooks out of release behavior and
      test the production path too.
- [ ] **M09.6 Prove sensitivity.** For each fixture kind, demonstrate an expected pass, an
      intentionally incorrect expectation and a controlled implementation or input fault caught by
      the new check. A crash cannot satisfy a diagnostic expectation. A report cannot demonstrate
      a runtime result.

Exit: replay covers both modes and every pinned ID with no missing, unexpected or stale decision.
At least one real fixture per kind demonstrably detects an error. Do not discard the original Go
or Python path on a count match.

### M10 — Migrate compiler and CLI checks by behavior

Owner: the maintainer of each compiler subsystem. Requires: M09. Checks: COMP. Waves: W02–W10.

- [ ] **M10.1 Run the pilot.** Use the worked mappings in the
      [casebook](native_casebook.md#pilot-batch). Start with the test command, parser, formatter,
      one rejection and one runtime case. Include a table-driven test and an internal assertion
      before estimating throughput.
- [ ] **M10.2 Move public behavior.** Finish CLI and frontend groups. Preserve exact option
      parsing, stdin, target resolution, diagnostics, project paths, source formats and machine
      output. Where behavior intentionally changed, require the new specification and a contrary
      test.
- [ ] **M10.3 Move semantic obligations.** Port types, effects, generics, callables, ownership,
      borrow rules, destruction, memory and rejection cases. Include negative pairs that
      distinguish intended errors from parser failures. Keep resource-intensive soaks in their
      existing profiles.
- [ ] **M10.4 Move internal proofs.** For IR, lowering, optimizer and data-flow work, identify the
      actual invariant. Check it on the native representation and with a downstream observation.
      Keep a blocked record when the corresponding fact is unavailable.
- [ ] **M10.5 Move machine and runtime work.** Build real objects and programs. Run on the
      applicable target or in QEMU. Retain ABI probes, actors, scheduler behavior, concurrency,
      failures, I/O, libraries and foreign peers. Do not replace a target run with a host
      simulator.
- [ ] **M10.6 Move integration and auxiliary packages.** Cover driver/cache transactions, command
      lifecycle, internal codecs, library helpers, benchmarking and package scripts. Keep behavior
      coupled to Go internals in the reference lane until a reviewed disposition exists.
- [ ] **M10.7 Close one batch at a time.** Review new and removed IDs, generated rows, subtests,
      target variants, skips and negative controls. Compare old and new on the same input. Update
      the gate, selector aliases and evidence consumers before removing an old dependency. Reopen
      mappings on source drift.

Exit: every applicable obligation in W02–W10 has a reviewed disposition and a fresh native result
where required. No acceptance depends on a Go helper hidden in fixtures. Tool-specific checks in
W11–W14 remain visible and required.

### M11 — Move bootstrap, fixtures and developer tools

Owner: self-host and developer tooling. Requires: M10. Checks: DEV. Waves: W10, W13.

- [ ] **M11.1 Break the bootstrap cycle.** Keep a minimal verified seed route that can build the
      compiler and the Tetra coordinator without invoking the latter first. Verify compressed and
      raw seed hashes, stage equality and the direct rebuild. Make recovery from the previous
      verified native stage explicit.
- [ ] **M11.2 Replace suite logic.** Inventory each branch of
      [selfhost.sh](../../scripts/dev/selfhost.sh), not just literal subprocess names. Expand
      loops, flag combinations, CROSS, WINE, negative checks and service lifetimes. Preserve
      stage-zero comparisons, timeouts, expected streams and user-visible failure text.
- [ ] **M11.3 Port host fixtures.** Migrate JS/Python fixture orchestration to Tetra in dependency
      order: compiler invocations, file comparison, CLI and test reports, formats, debugger,
      protocols and runtime services. Keep a JS engine only where JS or WASM execution is the
      actual target. Record setup, teardown and failure cleanup.
- [ ] **M11.4 Port generation.** Inventory host-side code generation, embedded assets, Unicode
      tables, runtime objects, command templates, manifests, docs, schema outputs and smoke lists.
      Produce two independent runs and compare bytes and semantic exports. Reject stale inputs. No
      new versioned roadmap validators.
- [ ] **M11.5 Move local developer checks.** Cover formatting, line limits, dependency boundaries,
      scope checks, test helpers, doctests, docs verification, LSP checks, benchmark drivers and
      graph consumers. Prove which external graph tools are optional. Replace a required
      Go-dependent extractor with a Tetra implementation or keep the gate open.
- [ ] **M11.6 Verify installed work.** Build a project outside Git. Run doctor, create a project,
      import core libraries, verify a locked dependency, format, check, build, execute, run tests,
      benchmark and exercise the language server. Repeat using a source archive without installed
      Go or a repository-local tool path.

Exit: the self-host developer route is independently operable. Required host-side Python/Node
logic has a tested Tetra equivalent. Preserve the temporary reference route only for checks still
awaiting formal retirement.

### M12 — Replace the rest of Verify

Owner: verification infrastructure. Requires: M11. Checks: FULL. Wave: W11.

- [ ] **M12.1 Map the dispatcher.** Account for every action in
      [the dispatcher](../../tools/cmd/verify/main.go). Preserve selectors by name, package, file,
      exact ID and recognized subtest. Reject unknown or ambiguous names. Map old selectors to
      equivalent obligations. Keep potentially dynamic children under their parent until observed.
- [ ] **M12.2 Preserve sealed work.** Cover writable scratch, immutable inputs, private slots,
      identity, contention, detached runs, observation, cancellation, failure retention and
      recovery. Port `run`, `show`, `images`, `watch` and `recover-slot`. Keep the caller-visible
      status classes, including detached and refused requests.
- [ ] **M12.3 Separate evidence types.** Port `rank`, `explain`, `coverage`, `memory`, `reuse` and
      recordings. Preserve current versus historical coverage, partial and unknown states. A
      cached executable, advisory ranking, a sealed proof, a replay and a fresh execution must
      remain distinct.
- [ ] **M12.4 Rebuild planning.** Port quick, named quick, full, nested inventory and
      observed-versus-required reconciliation. Carry candidate SHA, tree, attempt ID, exact plan
      bytes, artifacts and nested obligations through each consumer. Treat advisory work as
      advisory. Preserve the complete quick/full boundary.
- [ ] **M12.5 Port expensive profiles.** Preserve cold, fresh, light, full, live-only, memory,
      Unicode, optional maps and exact-cold admission separately. Keep unresolved exact
      requirements blocked. Preserve the single budget clock, quiet periods, worker limits and
      terminal accounting.
- [ ] **M12.6 Decide Go-only actions.** Map Go roster generation, reconciliation, build replay,
      restamping and commit acceptance to their actual evidence requirements. Replace applicable
      functions with native equivalents. Archive Go-only evidence interfaces only after consumers
      move. A receipt cannot authorize a Git action.
- [ ] **M12.7 Validate proof reuse.** Default to fresh execution for required migration runs.
      Reintroduce proof reuse only for a bound, deterministic, eligible contract. Rebuild the
      complete dependency proof after a format, compiler, target or policy change. Compare against
      a fresh control before permitting reuse.

Exit: each existing action has a tested native route or a reviewed removal with no live caller.
Exact-cold remains incomplete until its own requirements are resolved, regardless of ordinary full
results. Keep a named manual route to rerun without reuse.

### M13 — Switch project CI and repository validators

Owner: CI and repository tooling. Requires: M12. Checks: FLOW. Waves: W12–W14.

- [ ] **M13.1 Classify the commands.** Start with the
      [repository registry](../../tools/cmd/repo/main.go): 135 command names, 109 beginning with
      `validate-`. Trace actual callers, schemas, owners, fixtures, external effects and failure
      statuses. Combine common decoding and evidence checks without flattening domain rules.
- [ ] **M13.2 Replace preflight.** Port the checks in
      [preflight](../../scripts/ci/preflight-fast.sh), including fast behavior checks. Keep Go
      formatting and Go dependency checks active for maintained Go code. Retire them only when no
      corresponding files remain in the active product scope.
- [ ] **M13.3 Move the required Linux path.** Keep bootstrap, standalone smoke, targets, reports,
      all source roots, CLI and frontend behavior. Prove PR coverage before switching the job.
      Preserve the five-minute fast-job goal. Slow diagnostics belong in additional jobs, never as
      an unreviewed reduction in required checks.
- [ ] **M13.4 Move nightly and special jobs.** Preserve the heavy compiler, driver, memory,
      semantics, CLI and release checks. Map the seven workflows in the casebook. Retain JSON/TOON
      assurance, Actor claims, trust bootstrap, release archives, deep memory and native platform
      UI jobs as separate obligations.
- [ ] **M13.5 Replace language-specific diagnostics honestly.** Define measurements for Tetra code
      coverage, data races and dependency health. Compare the signals caught by the old checks
      with the new ones. Stress testing alone is not a race detector. Missing equivalent evidence
      is an explicit blocker or requires a reviewed change of requirement.
- [ ] **M13.6 Update all consumers.** Change [test tiers](../../scripts/ci/test-tiers.json),
      script digests, [full inventory](../../tools/internal/verify/full/inventory.go),
      [plan model](../../tools/internal/verify/testallplan/model.go), protected captures, summary
      readers, workflow tests and documentation in the same reviewed change.
- [ ] **M13.7 Reduce wrappers.** Keep CI YAML for triggers, host allocation and artifact
      transport. Make existing wrappers launch Tetra and propagate its exit code. Remove project
      decisions in embedded shell/Python blocks and avoid a second authoritative command list.
      Test wrapper failure and interruption.

Exit: the required new and old jobs agree on intended signals across the defined comparison
window. No mandatory Linux job needs setup-go, Go binaries or Go-driven validation. If external
host evidence is missing, that profile stays pending.

### M14 — Verify distribution, release and host coverage

Owner: release engineering and platform maintainers. Requires: M13. Checks: REL.

- [ ] **M14.1 Preserve release boundaries.** Use
      [the current dispatcher](../../scripts/release/gate.sh). Its default local Actor path,
      `--phase9` portfolio and `--external-evidence` are distinct. Keep preflight and the
      canonical suite separate where required. Do not use a historical release path as the entry
      point.
- [ ] **M14.2 Replace each remaining caller.** Trace the local Actor gate, portfolio helpers,
      release validators, benchmarks and external evidence scripts. Replace Go build, run and test
      calls. Source validation in the evidence path must bind the expected roots and target. Label
      an examples-only report as a subset.
- [ ] **M14.3 Package the toolchain.** Update the [archive builder][archives], source allowlist,
      installer, upgrade, rollback, checksums and package tests for a matching verifier.
      Distinguish a minimal compiler install from a development install. Keep both `tetra` and `t`
      working and show an explicit diagnostic in a minimal installation.
- [ ] **M14.4 Prove provenance.** Build from one clean revision, not a working binary mixed with
      different sources. Build archives twice. Compare bytes and contents. Verify the source
      archive rebuilds the candidate without Go. Test downgrade, interrupted install and restored
      launcher pairs in an isolated location.
- [ ] **M14.5 Exercise target profiles.** Cover Linux x64/arm64, macOS x64/arm64 and Windows x64
      archive jobs. Distinguish cross-build, product inspection, emulation and native host runs.
      Replace Go-built host CLIs with the actual native candidate before asserting platform
      independence.
- [ ] **M14.6 Recheck product claims.** Preserve all six installed projects, QEMU checks, WASI,
      LSP, required Actor observations, performance and regression outcomes in the checklist. Test
      the local path against its existing time limit. Keep long soaks and external production
      evidence separate.
- [ ] **M14.7 Protect release authority.** Use local, disposable fixtures for signing and
      publication tests. Keep production signoff, external evidence, real signing, publishing and
      deployment distinct and subject to separate authorization. A migration result is not an
      authorized release.

Exit: a restored development package runs the Tetra verification path outside Git on every claimed
host. Local acceptance is distinct from external signoff. Missing target evidence blocks only the
corresponding claim and any broader claim that depends on it.

[archives]: ../../scripts/release/packages/build-release-archives.sh

### M15 — Remove mandatory Go dependencies and prove recovery

Owner: toolchain and release owners. Requires: M14. Checks: END.

- [ ] **M15.1 Trace the full dependency graph.** Review required developer commands, executable
      paths, build steps, fixtures, generated assets, modules, subprocesses, service peers and CI
      jobs. Pair static inspection with measured process and input logs. A renamed compiled helper
      is still a dependency.
- [ ] **M15.2 Test clean independence.** Start without Go, its package caches, previously built
      helpers, Go sources or the legacy verifier. Remove project-logic Python/Node runtimes from
      this profile. Provision only the reviewed seed and the declared external targets. Run the
      complete required path in an isolated environment.
- [ ] **M15.3 Rebuild from the native result.** Bootstrap again from the produced compiler, then
      rebuild the coordinator, core library inputs and development archive. Compare like-for-like
      stage 2/3 binaries, generated assets and package contents. Repeat in another clean location
      with a cold cache.
- [ ] **M15.4 Remove one dependency at a time.** Verify no live imports, commands, jobs, generated
      inputs, selector mappings or recovery procedures require it. Retire wrappers first, then
      obsolete generators, tests, modules and pins. Preserve an independently accessible archive
      of historical evidence without any normal-path dependency.
- [ ] **M15.5 Exercise recovery.** Simulate a bad compiler, a mismatched verifier, lost cache,
      interrupted bootstrap and failed migration. Restore the last accepted native bundle and seed
      without Go. Run the known-answer suite and compare provenance. A rollback must not rewrite
      historical results.
- [ ] **M15.6 Close the ledger.** Reconcile every wave, tagged case, dynamic child, tool, workflow
      and target. Publish a local record of scope, required passes, approved retirements,
      remaining optional references and unavailable claims. Update setup, contribution and
      incident instructions. Remove transitional aliases only after consumers move.

Exit: two independently recreated clean runs pass the defined scope and the recovery drill works.
No active obligation is unmapped, blocked or covered only by a skip. If a Go reference is still
needed for an active check, report partial independence.

## Operating rules

### Comparison and rollback

Use this proposed minimum for each switch. A stricter existing contract wins.

1. **Baseline:** capture the old and new behavior on the exact same candidate, profile and
   dependencies. Use isolated writable directories. Record old defects rather than inheriting
   them.
2. **Compare:** require two independent clean starts and one changed-input run, plus the negative
   controls for the changed component. For a recurring job, also compare three consecutive
   applicable runs on distinct candidate trees. A repeated cached answer counts once at most. An
   unavailable job remains pending.
3. **Decide:** require no missed required failures, no unexplained outcome changes, no additional
   unapproved skips and no lost inputs. Document a deliberate difference with a fixture, owner,
   rationale and independent evidence. Require a reviewer other than the producer for a
   retirement.
4. **Switch:** change one entry point and its dependent consumers together. Keep the previous
   executable, configuration, plans and immutable results until the new route passes its first
   independent cold rerun and the rollback drill. Never silently fall back to Go on failure.
5. **Reverse:** on a missed case, inconclusive evidence, changed policy, resource regression or
   corrupt receipt, stop promotion. Return explicitly to the last accepted route, isolate evidence
   from the affected period, disable suspect caches and rerun from the first unreliable boundary.
   After M15, roll back to a native bundle only.

### Evidence required for each batch

- A manifest of source identities, hashes and new or deleted obligations; the affected test IDs,
  target, profile, compiler and tool digests; explicit expected outcomes and the reviewer.
- The exact argv, declared environment, start and terminal events, raw reports and diagnostic
  attachments. Keep time, RSS and cache state separate from correctness. Never record private
  credentials.
- A side-by-side result for the same input, an intentionally failing control and a decision on
  every difference. Include reproducer and rollback route. A failed infrastructure check cannot
  satisfy an expected compiler rejection.
- An inventory reconciliation: expected IDs minus observed IDs, unexpected IDs, duplicates, stale
  dispositions and invalid skips. Require all five sets to be empty before accepting the batch.
- The next consumer affected by the change: developer command, CI step, report reader, release job
  or recovery action. Exercise the consumer before deleting its input.

### Planning effort and prioritization

Do not derive a calendar from 15,458 names. Measure the pilot by work type: direct source case,
negative fixture, process workflow, internal invariant, target runtime, long campaign and retired
Go implementation detail. Record engineering time, reviewer time, machine time, wait for a host,
new shared capabilities and reopened mappings separately.

For each wave, estimate remaining work as the sum of remaining obligations per type times observed
median and upper-quartile effort. Add shared capability work once. Report machine and host
constraints separately. Re-estimate after the pilot and after each completed wave. Split batches
by one invariant and one reviewer boundary. Start with 5–15 parents or one complex integration
fixture, then adjust by review cost. No timing estimate should authorize dropping a test.

### Validation during implementation

Follow [project instructions](../../AGENTS.md). Start with focused tests and verify a nonzero
match. Use the project build and verification wrappers. Keep raw output in private logs and
preserve exit status. Run `bash scripts/ci/preflight-fast.sh` before a heavy gate. Use
`bash scripts/ci/test.sh` and the relevant `test-all.sh` mode only when the affected scope
requires them. Do not run the full suite for a plan edit. Keep the four-compiler cap and the
repeat cap. Existing local changes and partial runs are never a release receipt.
