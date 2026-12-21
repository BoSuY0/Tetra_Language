# Acceptance matrix for native Tetra verification

These are **planned checks**, not results. Each section belongs to one
[milestone](native_migration.md#milestones-and-gates). Use the [casebook](native_casebook.md) for
populations, mapping and evidence requirements. Record every applicable variant separately, even
when several variants share an ID.

## Test discipline

- Run from an immutable candidate in a new private directory with distinct scratch, history,
  artifact and cache paths. Record the compiler, verifier and fixture digests before testing.
- Generate the expected set independently before launching the candidate. Keep the old
  implementation available only in the comparison lane. A corrected defect needs its own known
  answer.
- Capture raw stdout, stderr, process status or signal, terminal records, case IDs, reports and
  child cleanup. Save resource counters for performance profiles. Retain a minimal reproduction on
  failure.
- For every expected refusal assert the specific reason, absence of an approved receipt and
  absence of unintended work. A timeout, signal, wrong operation or unrelated diagnostic never
  counts as the expected refusal.
- For a controlled failure assert the exact failure and that a later independent case still ran,
  where the policy allows continuation. For a pass require the exact nonempty expected set. A
  skipped or missing observation cannot count as a successful variant.
- Each ID needs a result, candidate, profile, variant, artifact references, comparison and
  reviewer. Reopen on changed inputs. Hold the switch on any unexplained difference. No part of
  this matrix grants permission to modify a real installation or release.

## Reusable fixtures

Create these only in an implementation test's private workspace. Snippets illustrate the intended
exact bytes. Do not add intentionally failing cases to ordinary source roots.

### Two source files

`examples/a.t4` contains a compact, deliberately false test:

```text
test"compact":
    expect false
```

`packages/b.t4` contains a visible, passing test:

```text
test "visible":
    expect true
```

Test both paths explicitly and both containing roots. Keep a variant of `a.t4` with a space after
`test`. To compare parser acceptance in a command that needs an entry point, add a trivial `main`
to the separate parser fixture only.

### Dependency and selection

Use a test under `examples` that imports a function from `lib/value.t4`, a second test using that
function through an intermediate import, and a test under `packages` with no dependency on it. Add
an unused file and a declared data asset. Freeze the dependency graph before changing one input at
a time. Keep another file with declarations `first`, a benchmark, then `last`. Selecting only
`last` must keep ordinal 2.

### Parent and child outcomes

Provide a private helper with variants for a clean exit, assertion failure, expected nonzero
product result, timeout, termination by signal, output pressure and a grandchild that would
outlive its parent without cleanup. The helper writes event IDs, never its own pass verdict. Set
explicit execution and capture bounds. Use a deterministic clock fixture for unit tests and real
supervised processes for acceptance.

### Representative commands

These are future test recipes for a matching candidate, not instructions to run the installed
launcher. `CANDIDATE` is an absolute path, and the current directory is the isolated fixture root.
The two intentional failures must not be interpreted as failures of the test harness.

```sh
"$CANDIDATE" test --list --report=json --require-tests examples packages
"$CANDIDATE" test --jobs=1 --report=json --require-tests examples packages
"$CANDIDATE" test --jobs=4 --report=json --require-tests examples packages
"$CANDIDATE" test --list --target=linux-x64 --report=json
"$CANDIDATE" test --require-tests --run='^absent$' --report=json examples packages
```

For the two-file fixture, expect respectively: a two-entry list, a failed two-case run twice, a
source-only listing when both paths are discoverable from the current directory, and an
empty-required refusal. Repeat the fourth command in a separate empty non-Capsule directory. Check
stderr separately from machine output.

## M00 — BASE: reference integrity

- **BASE-01** Compare installed, isolated, seed and reference binaries, including flag probes.
  **Expect:** every result names the actual executable digest; an older binary cannot masquerade
  as the candidate.
- **BASE-02** Add a nonignored source and remove another in a disposable candidate. **Expect:**
  both changes appear in its manifest and invalidate prior applicability even when HEAD is
  unchanged.
- **BASE-03** Rebuild twice using new output paths. **Expect:** stage 2 equals stage 3 for each
  matched configuration; the direct rebuild agrees and the installed pair is unchanged.
- **BASE-04** Change a historical file byte, reorder a key and remove a manifest independently.
  **Expect:** each mismatch stops comparison before compilation and reports the affected input.
- **BASE-05** Recreate the historical inventory and both Go maps offline. **Expect:** 6,135
  ordered entries, six legacy overrides, matching digests and no missing original file.
- **BASE-06** Compare five projected rosters to the union and inspect tagged declarations.
  **Expect:** no duplicate package/name and no loss of the Windows-only case, setup hooks,
  benchmarks or tagged controls.
- **BASE-07** Remove access to disposable observation caches and restore the baseline. **Expect:**
  required input bytes and provenance can be reconstructed from the retained package; a missing
  dependency blocks use.

## M01 — CORE: source discovery, modes and isolation

- **CORE-01** List and run the compact case by itself with `--require-tests`. **Expect:** the list
  contains one original ID. The run fails with status 1 and names the assertion.
- **CORE-02** Run the two-file fixture with jobs 1 and 4 and reversed argument order. **Expect:**
  exactly two ordered IDs, one pass, one failure, status 1. Adding the space does not change
  membership.
- **CORE-03** Mix true declarations, comments, raw strings, identifiers, blank lines and CRLF.
  **Expect:** no false cases, no lost declaration and a precise diagnostic for malformed syntax.
- **CORE-04** List in an empty non-Capsule directory with explicit Linux x64 target and no path.
  **Expect:** source-only empty inventory, status 0 or status 2 with required tests. No suite,
  signal, target probe or runner.
- **CORE-05** Repeat the preceding list with a Capsule, an explicit file, a directory and a
  nonempty filter. **Expect:** the documented roots and filter alone determine selection; no test
  program executes.
- **CORE-06** Combine listing with each of ABI, atomic stress, fuzz, brutal and all-target modes.
  **Expect:** usage status 2 before side effects, no fabricated source list or successful suite
  report.
- **CORE-07** Run an ordinary no-path target command and explicit suites without listing.
  **Expect:** implicit selection remains compatible, supported suites actually execute and
  unsupported suites fail distinctly.
- **CORE-08** Include a benchmark between two tests and filter the second test. **Expect:** the
  run contains original ordinal 2. Test, bench and doctest selection do not leak across modes.
- **CORE-09** Run a state-changing case followed by a case reading initial state. **Expect:**
  fresh process state and deterministic order for jobs 1–4, with no duplicate execution.
- **CORE-10** Use assertion failure, signal and timeout followed by a passing case. **Expect:**
  distinct reasons and captured output, one terminal state per case, surviving pass and nonzero
  overall result.
- **CORE-11** Exceed capture capacity on both streams and test uncaptured mode. **Expect:** no
  deadlock, bounded buffers, explicit truncation when needed and valid machine output on its
  declared channel.
- **CORE-12** Interrupt a worker and its descendant while another worker starts. **Expect:** all
  owned processes and pipes are reclaimed, unfinished cases remain incomplete and an unrelated
  process is unaffected.
- **CORE-13** Exercise suite, aggregate result and UTF-8 name-byte limits below, at and above
  capacity. **Expect:** all valid cases retained; above-limit work fails explicitly or produces a
  complete reconciled shard set.
- **CORE-14** Cause a read, compile, launch or collection error in one file of a multi-file run.
  **Expect:** no successful combined receipt, no uncollected admitted worker and preserved
  diagnostic context.

## M02 — SPEC: contract fixtures

- **SPEC-01** List identical labels in two files and duplicate a label in one file. **Expect:**
  file-qualified identities remain distinct and the invalid same-file duplicate is refused.
- **SPEC-02** Select the last test, a noncontiguous subset and all cases. **Expect:** source-bound
  validation compares original ordinals; an unbound legacy reader retains its own contiguous-index
  rule.
- **SPEC-03** Run an unmatched pattern locally, with required tests, and in an acceptance job.
  **Expect:** optional local empty arrays stay compatible; required status is 2 and CI cannot
  grant a pass.
- **SPEC-04** Supply a malformed pattern and a pattern unsupported by the comparison reader.
  **Expect:** precise refusal, no silent broadening and no reinterpretation of the unsupported
  syntax.
- **SPEC-05** Drop one case from both CLI list and run while correcting aggregate counts.
  **Expect:** the independent expected set detects the omitted case and names it.
- **SPEC-06** Add, duplicate, reorder or rename a case, or change target and file casing.
  **Expect:** exact, ordered, target-bound reconciliation identifies every unexpected change.
- **SPEC-07** Feed null arrays, absent ordinals, duplicate keys, malformed UTF-8, overflow,
  trailing data and an unknown schema. **Expect:** strict, bounded decoding rejects each invalid
  fixture.
- **SPEC-08** Change counts, function identifiers, result durations or per-file sums. **Expect:**
  every inconsistent aggregate fails, even if the reported top-level total equals the expected
  count.
- **SPEC-09** Pair a passed case with an error, a nonzero exit or a failed child. **Expect:** the
  contradictory source verdict is rejected. A valid failed report remains inspectable and cannot
  approve work.
- **SPEC-10** Decode identical JSON and TOON cases with quotes, newlines and Unicode. **Expect:**
  the same typed identities and results. Truncated or excessive input cannot silently yield a
  partial record.
- **SPEC-11** Reuse a valid report with a different attempt, filter or compiler digest.
  **Expect:** a structural reader may describe it, but the current execution cannot claim it.
- **SPEC-12** Move, reorder, split and merge registered declarations. **Expect:** history follows
  only reviewed identity links. New snapshot coordinates are exact and changed code has no
  inherited pass.

## M03 — HOST: minimal Tetra host support

- **HOST-01** Compile the coordinator and compiler as separate projects. **Expect:** both fit
  measured module and import limits without linking the coordinator graph into normal test
  compilation.
- **HOST-02** Pass an empty argument, whitespace, punctuation, a Unicode path and a filtered
  environment. **Expect:** the child receives exact arguments, directory and allowed values with
  no shell interpretation.
- **HOST-03** Write beyond the pipe capacity on stdout and stderr simultaneously. **Expect:**
  concurrent draining, bounded memory, reliable truncation and no lost terminal event.
- **HOST-04** Hang the child, then hold an inherited pipe open in a descendant. **Expect:**
  monotonic deadlines stop the owned group, reclaim descendants and distinguish timeout from
  assertion failure.
- **HOST-05** Replace an input between enumeration and copy, or supply an unexpected link.
  **Expect:** the snapshot is refused. No file outside the declared roots becomes a trusted input.
- **HOST-06** Interrupt publication and run two writers against one destination. **Expect:** valid
  complete prior or new data, no partial success, deterministic busy or retry behavior and
  explicit recovery.
- **HOST-07** Use known SHA-256 vectors and boundary-sized UTF-8, JSON and TOON inputs.
  **Expect:** agreement with independently prepared vectors and safe rejection past the declared
  limits.
- **HOST-08** Remove a required OS capability. **Expect:** an explicit unsupported profile before
  any success claim. A host stub cannot satisfy an execution requirement.

## M04 — RUN: first native coordinator

- **RUN-01** Run the unchanged baseline across the three roots with fresh state. **Expect:**
  expected 8, 6 and 34 declarations under the pinned inputs. For a new candidate use its reviewed
  set instead.
- **RUN-02** Run subsets, nested roots, duplicate roots and a file outside the repository policy.
  **Expect:** exact selection, no duplicate coverage and a clear refusal for invalid repository
  inputs.
- **RUN-03** Vary hidden directories, manifests, fragments, the known Surface alias and an
  unexpected symlink. **Expect:** current scope is preserved and all resolution inputs are bound,
  including non-test manifests.
- **RUN-04** Have the CLI omit an independently expected declaration. **Expect:** stop at
  planning, no ordinary execution and a diagnostic that identifies the missing row.
- **RUN-05** Change an input, executable, dependency or lockfile during an attempt. **Expect:**
  execution sees only the sealed image or is refused; the receipt names the exact bytes used.
- **RUN-06** Bind a partial, stale or unrelated report to a passing process exit. **Expect:**
  rejection even when the top-level totals are internally consistent.
- **RUN-07** Stop execution during inventory, running and finalization. **Expect:** incomplete
  attempt records remain distinguishable; no successful marker is published.
- **RUN-08** Try zero and five jobs, an unknown action, duplicate invalid arguments and a missing
  compiler. **Expect:** actionable errors and no pass. Valid job bounds 1 and 4 work.
- **RUN-09** Compare Go and Tetra report readers on the W01 fixtures. **Expect:** identical
  required signals, explicit approved corrections only and recorded execution of the real
  end-to-end path.
- **RUN-10** Launch the new run path without Go or prebuilt Go helpers. **Expect:** real source
  execution, independent checking and readable evidence with no hidden Go invocation.
- **RUN-11** Create two import paths to a shared dependency, then edit a fragment. **Expect:** the
  graph records both paths, reverse selection contains every affected case exactly once and
  unrelated cases remain distinguishable.
- **RUN-12** Remove a graph edge, invalidate an import or add a cycle. **Expect:** incomplete data
  disables selective reuse. A real compilation error is diagnosed, not silently converted to zero
  tests.

## M05 — STATE: incremental runs, replay and attribution

- **STATE-01** Open earlier valid, incomplete, corrupt and unknown-version records. **Expect:**
  supported records remain readable without modification. Unverifiable records cannot supply a
  proof.
- **STATE-02** Run repeat counts 1, 20, 0 and 21, and affected with repeat 2. **Expect:** valid
  bounds run the exact count; unsupported combinations fail before work.
- **STATE-03** Observe pass/pass, fail/fail, pass/fail and a missing attempt. **Expect:** pass,
  stable fail, mixed and incomplete respectively. Any failed attempt keeps the aggregate
  nonpassing.
- **STATE-04** Change compiler, case digest, target, jobs or relevant cache policy between
  observations. **Expect:** results from incomparable contexts do not create a false instability
  classification.
- **STATE-05** Run affected selection with no baseline, changed IDs or a failed latest run.
  **Expect:** full selection with an explanatory reason.
- **STATE-06** Modify the shared dependency in the three-case fixture. **Expect:** both direct and
  transitive dependants run, with the independent case excluded only if its inputs are proven
  unchanged.
- **STATE-07** Modify an unrelated input, a declared runtime asset, a lockfile and an untracked
  dependency in turn. **Expect:** safe exclusion only for proven independence. Uncertainty forces
  full work.
- **STATE-08** Run affected selection on unchanged inputs. **Expect:** explicit no-change status
  1, no success receipt and no replacement of the full baseline.
- **STATE-09** Chain two partial results, then invalidate their parent proof. **Expect:** the
  derived view loses eligibility. No missing parent can silently become a full pass.
- **STATE-10** Reproduce a passing and a failing recorded case. **Expect:** same identity and
  outcomes. A faithfully reproduced failure says it matched but exits 1.
- **STATE-11** Reproduce with the wrong compiler, missing image or unavailable service.
  **Expect:** refuse or mark non-replayable with a specific missing input; never substitute
  current files.
- **STATE-12** Bisect a stable transition, reversed endpoints and nonmonotonic observations.
  **Expect:** only the stable transition yields a confirmed recorded interval. No unsupported
  Git-causality claim.
- **STATE-13** Fill a test store containing pinned runs and referenced deltas. **Expect:** quota
  handling protects required inputs, reports what can expire and never silently removes a needed
  parent.

## M06 — LAB: mutation, properties, fuzz and performance

- **LAB-01** Run mutation against a failing baseline. **Expect:** no mutant is graded. Preserve
  the original failure and keep source bytes unchanged.
- **LAB-02** Mix eligible operators with comments, strings, tests and benchmarks. **Expect:**
  deterministic candidate locations; only production tokens change, one per private copy.
- **LAB-03** Try budgets 1, 100, 0 and 101. **Expect:** valid limits never exceed their budget.
  Invalid limits fail before changes.
- **LAB-04** Include a killed, surviving, invalid and timed-out mutant. **Expect:** distinct
  classes. A survivor or zero killed mutants is nonpassing. A timeout is not credited as a kill.
- **LAB-05** Repeat the same property seed, count and bound; change each independently.
  **Expect:** vector equality for equal inputs, pinned boundaries, checked limits and a recorded
  algorithm identity.
- **LAB-06** Use `value < 7` and a symmetric case with failures at ±7. **Expect:** confirm and
  replay the reduced counterexample, preserving sign where applicable. Do not claim global
  minimality.
- **LAB-07** Use a nonmonotonic and an unstable predicate. **Expect:** bounded shrink work,
  revalidation of the saved failure and no claim of deterministic replay when it changes.
- **LAB-08** Replay seeds and separately run a budgeted exploration for each fuzz target.
  **Expect:** recorded generator, oracle, budget and actual activity. A seed-only run is not a
  completed campaign.
- **LAB-09** Compare a known workload with a slower controlled variant and one with missing
  counters. **Expect:** the known regression is visible and the missing observation is unknown,
  not zero.
- **LAB-10** Compare phase samples with independently measured total time. **Expect:** overlapping
  wait, compilation and execution are separate; no summation into a false critical path.
- **LAB-11** Use the same operator in a comment, string, test, benchmark and two production
  expressions. **Expect:** the syntax-based mutator selects only eligible expression nodes and
  each mutant has exactly one changed span.
- **LAB-12** Introduce a type-invalid change, a duplicate product and a manually proven equivalent
  change. **Expect:** no false kills and no automatic waiver for a survivor. Every classification
  retains its evidence.
- **LAB-13** Generate numeric boundaries, Unicode text, empty collections and nested constrained
  values. **Expect:** valid cases obey size, depth and type limits. An exhausted generator reports
  insufficient cases.
- **LAB-14** Generate the same samples at jobs 1 and 4, then replay one sample by index.
  **Expect:** the same version and seed give identical bytes independently of execution order.
- **LAB-15** Reduce a string, collection and structured input that fail for a known reason.
  **Expect:** reductions remain valid and reproduce the same failure. A new error does not count
  as a smaller counterexample.
- **LAB-16** Start a new process after a property failure and replay the saved example offline.
  **Expect:** original and reduced examples, metadata and failure identities are available without
  changing project sources.

## M07 — SPEED: scheduling and compilation units

- **SPEED-01** Put one slow first file before short files and run with four jobs. **Expect:** the
  next ready job starts when a slot frees, even while the first job is active.
- **SPEED-02** Mix slow and fast cases within one file. **Expect:** newly available capacity is
  reused, the result order stays deterministic and jobs 1 and 4 agree on IDs and outcomes.
- **SPEED-03** Nest compiler-using tests under parallel work. **Expect:** at most four concurrent
  compiler processes across the entire tree. Canceled work relinquishes slots.
- **SPEED-04** Compile two compatible files in one package plus a separate project with the same
  module label. **Expect:** one generated runner per compatible unit and no cross-project linking.
- **SPEED-05** Put the same test label and helper name in different files and compare package and
  file modes. **Expect:** no symbol collision, identity loss, shared-state leak or visibility
  change.
- **SPEED-06** Cold run, warm run and a repeat with a changed runtime input. **Expect:** a runner
  may be reused; every selected case still executes. A warm hit cannot hide a failing runtime
  result.
- **SPEED-07** Vary compiler bytes, target, flags, selection layout, transitive input and working
  directory. **Expect:** a miss whenever generated behavior can change. Any reused entry has
  explicit equivalence evidence.
- **SPEED-08** Change only reporting, jobs or time limits. **Expect:** stable behavior under both
  cache states. Reuse is allowed only after compilation equivalence is proven.
- **SPEED-09** Corrupt a cache entry or interrupt concurrent writers. **Expect:** bad or partial
  images never execute. A valid rebuild and a precise reason replace the unusable entry.
- **SPEED-10** Use an unsupported target, external link input or profiling mode. **Expect:**
  bypass reuse unless the complete input closure is tracked and explicitly supported.
- **SPEED-11** Select exactly 50 named tests from a larger real fixture. **Expect:** 50 observed
  successes and measured cold and warm distributions with hardware details. State the two-second
  goal separately for each.
- **SPEED-12** Compare old and new modes under skew, cancellation and memory pressure. **Expect:**
  no lost work or leaked child, no unapproved RSS regression and a justified default for each
  optimization.
- **SPEED-13** Supply known duration history, absent history and a stale profile. **Expect:**
  compatible predictions can affect priority but never eligibility. Missing history produces
  deterministic fallback order.
- **SPEED-14** Mix a large memory request with a stream of small ready jobs. **Expect:** no budget
  breach or starvation. An impossible request ends with an actionable refusal.
- **SPEED-15** Fill a private cache across its age and size limits while an entry is open.
  **Expect:** automatic cleanup reclaims eligible bytes only. Open, pinned and unrelated files
  remain intact.
- **SPEED-16** Interrupt cleanup during publication and rerun with low free space. **Expect:** no
  partial image executes. Cache bypass remains possible and history and receipts are unchanged.

## M08 — CI: first switch

- **CI-01** Compare the six actions on identical immutable inputs in distinct working directories.
  **Expect:** matching normalized selection, classification, outcomes, statuses and explained
  differences.
- **CI-02** Invoke the new coordinator through the long name, short alias and old native wrapper.
  **Expect:** one matching coordinator and no Go bootstrap. General Verify remains routed
  separately.
- **CI-03** Remove or mismatch the coordinator in a trial installation. **Expect:** standalone
  `tetra test` still works. Verification refuses with installation guidance rather than silently
  running a different program.
- **CI-04** Run the source stage in quick, full and stabilization. **Expect:** exactly one source
  stage in each, the expected roots, target, report path and propagated terminal status.
- **CI-05** Force a report omission while supplying plausible totals and a successful exit.
  **Expect:** the newly switched stage fails independently even when the comparison job is absent.
- **CI-06** Alter a script without updating the plan digest and try a missing nested capture.
  **Expect:** consumers reject both attempts; no stored summary grants a pass.
- **CI-07** Disable the Go path and observe the new source job from start to finish. **Expect:**
  all required work including selection and validation completes with no Go executable or cached
  helper.
- **CI-08** Exercise trial rollback and rerun the same fixture. **Expect:** previous selected IDs
  and failure semantics are preserved; histories are not mixed.
- **CI-09** Invoke every enabled convenience flag and its canonical command on the same input.
  **Expect:** matching plan, case IDs, limits, failures and output contract, with exactly one
  coordinator invocation.
- **CI-10** Combine incompatible experiment, target-suite and affected flags or omit a required
  input. **Expect:** refusal before work with guidance to the supported command. Normal local
  tests still run without a verifier.

## M09 — PAR: compiler harness and differential corpus

- **PAR-01** Compare historical snapshot, portable corpus and current inventory. **Expect:** exact
  historical pin from the preserved source. The live file variant remains separate, with the
  one-LF difference reported.
- **PAR-02** Round-trip all extracted programs and path entries. **Expect:** 5,234 source literals
  and 901 file/Capsule entries with matching key order, bytes, provenance and actual dependency
  closures.
- **PAR-03** Inject a colliding short key, moved source line or changed Capsule dependency.
  **Expect:** explicit conflict or stale input, not silent record replacement.
- **PAR-04** Verify the historical Go maps before compiling. **Expect:** check accepts 3,078 and
  rejects 3,057; build accepts 3,175 and rejects 2,960. Both map digests match.
- **PAR-05** Compare both modes over all 6,135 inputs. **Expect:** 12,270 fresh terminal
  observations, including distinct check/build outcomes. No automatic execution of extracted
  programs.
- **PAR-06** Verify the historical decision mapping. **Expect:** 37 groups cover 642 inputs and
  explain 444 check and 286 build differences in that baseline. Any new or stale decision requires
  review.
- **PAR-07** Substitute a wrong diagnostic, successful build without a product or rejection with
  leftover output. **Expect:** all three are rejected. Status alone is insufficient.
- **PAR-08** Present the wrong product format, target, entry or legacy override. **Expect:**
  precise product validation failure, no run claim and no accepted replacement binary.
- **PAR-09** Intentionally crash or time out an expected rejection. **Expect:** infrastructure or
  compiler failure, never a correctly rejected language fixture.
- **PAR-10** Hide the Go sources and original local cache. **Expect:** native replay independently
  restores and verifies all required bytes, maps, metadata and decisions.
- **PAR-11** Omit one assertion from a multi-fact internal check. **Expect:** the mapping review
  finds an uncovered obligation even when the program still returns the expected value.

## M10 — COMP: mapping quality and runtime coverage

- **COMP-01** Apply the ten pilot examples in the casebook. **Expect:** each requirement maps to
  an observable native check or a named blocker. No compiler behavior is inferred from similar
  test names.
- **COMP-02** Move the tab diagnostic by a line, then change the reason only. **Expect:** both
  corruptions fail independently. The original file, code, severity, position and message remain
  checked.
- **COMP-03** Change a shader binding or workgroup while keeping the source valid. **Expect:** the
  internal fact check detects the difference even if downstream execution succeeds.
- **COMP-04** Remove one of four invalid attribute rows from a table without named children.
  **Expect:** the row-level obligation is missing and the parent cannot close.
- **COMP-05** Pair a valid resource lifetime with a double join. **Expect:** the first is
  accepted; the second fails at the appropriate stage for the required reason, not for a missing
  import.
- **COMP-06** Alter one retained ownership, control-flow or release fact in a private fixture.
  **Expect:** the internal check fails and its downstream behavior is measured separately.
- **COMP-07** Compare optimized and unoptimized known-answer programs and real C ABI peers.
  **Expect:** correct result and observable ABI behavior on the claimed target. A build-only
  target is labeled accordingly.
- **COMP-08** Run the local actor-reference fixture with product exit 7. **Expect:** the outer
  test passes only for the expected product exit. An exit of zero is a mismatch.
- **COMP-09** Exercise the module build-cache example with only runner cache information
  available. **Expect:** the module-specific obligation stays blocked until the actual compilation
  facts are measured or formally superseded.
- **COMP-10** Remove a setup hook, generated child, benchmark or tagged control from the ledger.
  **Expect:** reconciliation fails despite unchanged default named counts.
- **COMP-11** Merge two legacy parents into one native check and split another across several
  cases. **Expect:** each original fact and negative control remains individually traceable
  without double counting.
- **COMP-12** Change an assertion helper after evidence review. **Expect:** affected mappings
  reopen. A renamed file or stale digest alone cannot inherit the previous verified status.

## M11 — DEV: developers and self-hosting

- **DEV-01** Rebuild from the verified native seed with neither a prior compiler nor a coordinator
  on PATH. **Expect:** the seed route produces the compiler and then the coordinator without a
  dependency cycle.
- **DEV-02** Supply a damaged seed or unequal second and third stages. **Expect:** stop before
  installing either launcher. The previous known-good pair remains usable.
- **DEV-03** Expand the existing self-host test loops and compare observed subprocesses to the
  replacement plan. **Expect:** each flag, negative variant, stage comparison and CROSS/WINE case
  is represented.
- **DEV-04** Remove Python and Node as host-side test drivers. **Expect:** project assertions
  still run in Tetra; any remaining interpreter executes a declared external target only.
- **DEV-05** Interrupt a service-backed test and fail a client command. **Expect:** private
  temporary state, explicit error propagation, clean teardown and no dependency on an unrelated
  service instance.
- **DEV-06** Generate assets, templates, Unicode data, smoke inputs and docs twice from a clean
  source. **Expect:** matching deterministic bytes and independently valid outputs. Stale inputs
  cannot reuse a previous approval.
- **DEV-07** Exercise formatter, line limits, dependency and graph checks with positive and
  failing fixtures. **Expect:** preserved scope and failure meaning. Stale required indexes block
  the check.
- **DEV-08** Install a development bundle outside Git. **Expect:** doctor, scaffold, core import,
  build, test, bench, doctest, package resolution and editor protocol operations work without
  checkout-relative assets.
- **DEV-09** Use a separate minimal installation with the verifier omitted. **Expect:** the
  compiler and normal user tests remain functional. Missing development tools are diagnosed
  explicitly.

## M12 — FULL: complete verification service

- **FULL-01** Select an exact test, known subtest, package, file, ambiguous name and unknown
  child. **Expect:** precise valid selections. Ambiguity and unproven children are refused or
  explicitly routed through the parent.
- **FULL-02** Exercise named success, failure, incomplete work, a detached request and a refusal.
  **Expect:** distinct statuses 0, 1, 2, 3 and 4 and correctly linked receipt views.
- **FULL-03** Expose a busy slot, an interrupted writer and a failed retained image. **Expect:**
  no double ownership. Recovery is explicit, keeps failure evidence and never admits an unfinished
  image.
- **FULL-04** Request fresh work when a proof and shared in-flight result exist. **Expect:** no
  proof skip or shared join. A fresh execution is independently observed.
- **FULL-05** Change a dependency, compiler, relevant environment, profile or proof rule.
  **Expect:** reuse is ineligible until revalidated and the receipt explains why.
- **FULL-06** Compare present, historical, partial and missing coverage. **Expect:** missing
  coverage does not mean a function has no tests; recorded hits do not prove every compiler
  subprocess ran.
- **FULL-07** Feed an advisory quick plan into full acceptance. **Expect:** refusal. The complete
  required profile must be determined independently before execution.
- **FULL-08** Drop, duplicate or replace a nested child and recompute parent totals. **Expect:**
  expected identities, child hashes and terminal events still expose the mismatch.
- **FULL-09** Try an approved skip, a wrong reason, a child with only parent approval and an
  absent environment condition. **Expect:** only a fully matched, observed rule applies; a skip
  cannot count as execution.
- **FULL-10** Count a live-only case twice or replace it with a stored result. **Expect:** fresh,
  exactly-once live evidence is required. The duplicate or stale result fails reconciliation.
- **FULL-11** Compare light, full and exact memory forms. **Expect:** precise leaf sets, work
  amounts, counters and limits. An explicit empty variable is not confused with absence.
- **FULL-12** Request exact cold with unresolved requirements or no reviewed host policy.
  **Expect:** refusal before execution. Ordinary cold success cannot unlock the exact mode.
- **FULL-13** On an admitted host exercise the exact plan and a short or missing Unicode row set.
  **Expect:** both control cases, all required rows, terminal counters and one budget clock. The
  incomplete control fails.
- **FULL-14** Reconcile top-level actions and current callers. **Expect:** each supported route
  has behavioral evidence. A retired Go-specific mechanism has no live consumer, including
  recovery.

## M13 — FLOW: CI and tooling switch

- **FLOW-01** Compare the repository registry with command fixtures and observed callers.
  **Expect:** every action has a destination, documented retirement or blocker. Names alone cannot
  imply parity.
- **FLOW-02** Exercise one well-formed but semantically wrong artifact per validator family.
  **Expect:** each replacement preserves the domain refusal, not just successful parsing.
- **FLOW-03** Compare every listed test tier and all three test-all modes to their observed plans.
  **Expect:** exact candidate, tree, profile, step, attempt and artifact bindings. No missing
  required child.
- **FLOW-04** Execute fast jobs and the full nightly profile with controlled failures. **Expect:**
  bootstrap, Linux smoke, CLI, frontend and heavy package obligations survive. Report fast-job
  time against the five-minute goal.
- **FLOW-05** Change a workflow trigger, host matrix or consumed artifact name in a private
  fixture. **Expect:** the affected job loses eligibility or the contract check fails. A skipped
  job cannot produce a pass.
- **FLOW-06** Compare all seven workflow definitions and expanded job variants. **Expect:** hosts,
  steps, conditions, outputs and failure propagation are covered. A manual-only job is not
  reported as a PR check.
- **FLOW-07** Substitute a simple stress pass for race detection or omit coverage inputs.
  **Expect:** missing equivalent evidence stays blocked. An approved removal requires a separate
  applicability decision.
- **FLOW-08** Run candidate preflight and all mandatory Linux profiles with Go tooling and old
  helpers absent. **Expect:** all required checks still execute and observations show no hidden Go
  dependency.
- **FLOW-09** Fail the Tetra coordinator under each retained wrapper. **Expect:** the wrapper
  propagates the precise failure or refusal and cannot approve via an earlier summary.

## M14 — REL: distribution and release evidence

- **REL-01** Run local, portfolio-only and external-evidence fixtures through their own plans.
  **Expect:** each produces only its own verdict. Local success alone does not satisfy a
  production claim.
- **REL-02** Supply an examples-only report to the full source requirement. **Expect:** explicit
  rejection. A smoke subset stays labeled as such even if every example passed.
- **REL-03** Build distribution archives twice from the same clean revision. **Expect:**
  deterministic content, matching checksums, correct aliases and a matching verifier for the
  development bundle.
- **REL-04** Rebuild from the source archive outside the original checkout. **Expect:** the
  archive contains every required project input, correctly selects its native seed and does not
  use Go.
- **REL-05** Interrupt a trial installation, mismatch the verifier and then restore the prior
  bundle. **Expect:** no mixed active pair, an explicit compatibility failure and a working
  rollback.
- **REL-06** Check all five archive targets and actual target-host requirements. **Expect:**
  cross-built artifacts, emulator runs and native executions are distinct. No Linux-only evidence
  proves a macOS or Windows runtime.
- **REL-07** Observe the local Actor gate and portfolio. **Expect:** the required checks,
  capability rows, soak, installed projects, QEMU profiles, WASI, LSP and regressions are current
  and correctly attributed.
- **REL-08** Measure the complete local path including startup and reconciliation. **Expect:** the
  existing gate deadline is enforced. No heavy work is moved outside its clock to claim the
  target.
- **REL-09** Supply missing signoff or an external artifact bound to another revision. **Expect:**
  the relevant claim remains unapproved without publishing, signing or changing a real release.

## M15 — END: independent rebuild and recovery

- **END-01** Start from a verified native seed and required source inputs only. **Expect:** the
  compiler, coordinator, fixtures, generators and package rebuild without Go tools, Go sources or
  cached Go products.
- **END-02** Inspect the actual process tree, executable provenance and input manifest for every
  required path. **Expect:** no hidden Go-built executable, old compiler service or host-side
  script deciding outcomes.
- **END-03** Repeat in a second clean location with fresh caches and no previous result store.
  **Expect:** reproducible artifacts, complete applicable outcomes and no dependency on the
  original checkout.
- **END-04** Remove a required external facility, then restore it. **Expect:** only applicable
  profiles stop with a specific reason. A stub or stored report cannot replace actual execution.
- **END-05** Reconcile all reviewed waves, tagged controls, hooks, tools and jobs after removing a
  legacy dependency. **Expect:** no orphaned caller, missing assertion, stale mapping or silently
  lowered threshold.
- **END-06** Simulate a bad new compiler and an unreadable cache in a disposable installation.
  **Expect:** native-only recovery from a prior accepted seed and bundle, known-answer cases and
  verified stage equality.
- **END-07** Present a clean Linux result with unresolved external profiles. **Expect:** the
  report names the proven scope, outstanding claims and precise missing evidence. It cannot
  declare full independence.
- **END-08** Audit final receipts with a second reviewer. **Expect:** every required obligation
  has current native evidence, all retirements have decisions, and no skipped, stale, partial or
  empty run supplied success.
