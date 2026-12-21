# Tetra case migration playbook

Use this with the [migration plan](native_migration.md) and the
[acceptance matrix](native_acceptance.md). W01–W14 are disjoint starting groups for the named Go
entries. They do not prescribe one Tetra file per Go file. A package can contain many different
kinds of work.

## Establish the denominators

The baseline on 2026-12-16 used the repository's [Verify selector][selector] over tracked and
nonignored Go test files. The selector uses Go syntax, build constraints, test signatures and
runnable examples. It excludes hidden, underscore-prefixed and testdata directories. It disables
cgo. Names below are package-relative test identities, not line matches.

[selector]: ../../tools/internal/verify/selector/selector.go

| Scope | Packages | Test | Fuzz | Named entries |
| --- | ---: | ---: | ---: | ---: |
| Compiler | 183 | 10,380 | 17 | 10,397 |
| CLI | 8 | 582 | 2 | 584 |
| Tools | 260 | 4,294 | 1 | 4,295 |
| Root internal | 10 | 164 | 4 | 168 |
| Benchmarks | 1 | 10 | 0 | 10 |
| Library | 1 | 3 | 0 | 3 |
| Linux amd64 | 463 | 15,433 | 24 | 15,457 |

These 15,457 entries are in 2,749 registering files. The selector also supplied 13,095 static
subtest hints. Do not add those hints to the parent total. Tables, generated data, setup
functions, targets and service profiles can change the number of real checks substantially.

| Build context | Named entries | Interpretation |
| --- | ---: | --- |
| Linux amd64 (LX) | 15,457 | Host source selection |
| Linux arm64 (LA) | 14,665 | File selection only |
| Darwin amd64 (DX) | 14,335 | File selection only |
| Darwin arm64 (DA) | 14,331 | File selection only |
| Windows amd64 (WX) | 14,333 | File selection only |
| Union | 15,458 | Unique package and top-level name |

The projections vary GOOS and GOARCH from the same Go 1.26.5 build context with `nodwarf5` and no
cgo. They retain host tool tags. No cross build or execution is implied. One entry occurs only in
the Windows projection: `TestWindowsPlatformProbeCompletesUnderSchedulerPressure` in [the platform
probe][win-probe]. Reconcile against actual compiler flags and observed job rosters before
claiming a host.

[win-probe]: ../../tools/internal/repocmd/platform-ui-runtime-smoke/platform_probe_windows_test.go

A separate syntax pass over the 2,857 available Go test files outside documentation and caches
matched all union entries. It found another 23 test declarations behind build tags, 20 benchmarks
and five `TestMain` hooks. The 23 include 13 compiler gate controls, two cgo cases, two Unicode
fact fixtures, one local atomic case and five diagnostic cases. Some are helper processes.
Classify their role before scheduling. Do not count setup hooks or benchmarks as ordinary tests.
Keep extra build contexts and future additions in the same reconciliation process.

### Recreate the inventory at each cut

1. Name the exact candidate and working files. Capture the four Go module graphs, tag sets,
   environment and platform. Hash the reference selector and its inputs. Do not assume a clean
   commit includes local additions.
2. Run the repository selector for each declared build context. Fail on a duplicate joined key.
   Preserve file plus digest even if the name did not change. Independently list tagged tests,
   benchmark functions, package hooks and executable fixtures.
3. Compare the selected names to the real built binary rosters for applicable jobs. Record
   toolchain, build-only exclusions, jobs that ran on real hosts and every discrepancy. A static
   projection is a discovery aid.
4. Expand parent tests into assertion obligations. For runtime-generated children, retain the
   generator, input set hash and child outcomes. Record duplicate child names, input order and
   parent failures before child registration. Preserve non-Go negative tests too.
5. Match the previous register by stable identity and digest. A rename is a proposed link.
   Invalidate affected reviews on input, helper, expectation, target or profile changes. Keep
   previously removed IDs until a reviewer closes them.
6. Update the candidate-relative inventory, mappings and gate plan together. Review added,
   removed, merged, split, retargeted and unchanged rows. Every new test needs a proposed owner
   and first applicable native lane.

## How to migrate one test

### Choose the observable behavior

| Kind | Native check | Evidence that is too weak |
| --- | --- | --- |
| Language/library | `test` plus explicit assertions | Compiles |
| Invalid input | Stage, code, path, location, reason | Nonzero exit |
| Formatter | Exact text, repeat and reparse | Contains a substring |
| CLI | Real process, argv, streams, status and files | Direct helper call |
| Internal compiler | Observable IR, tree or verified invariant | Executable returned zero |
| Code generation | Product structure and target execution | File exists |
| Runtime | Fresh process and known output or status | Simulated trace |
| Service | Real local peer, failure and cleanup | Generated report |
| Property/fuzz | Corpus, seed, invariant and reproduction | Did not crash once |
| Benchmark | Workload, result, limit and paired samples | One timing |
| Go-specific mechanism | Reviewed successor or retirement | Path no longer exists |

For each row read the parent, helpers, fixtures, environment checks, skip reasons, deferred
assertions, setup and cleanup. Record the bug a broken implementation would exhibit. If the old
test checks five independent facts, retain five obligations even when one new Tetra test covers
them. If it contains a table with no `t.Run`, give each row its own case identity.

### Record the mapping

Use reviewed data beside the native fixture, with a reader shared by the normal verifier. This is
the proposed record shape, not a second CI implementation. Attach receipts separately so a plan
cannot claim its own execution.

```text
legacy_id        ./compiler/tests/frontend/TestFormatSourceMalformedInputDiagnosticHasStableLocation
legacy_context   file digest + helper digests + build tags + target + subcase
obligations      rejects tab; code; severity; path; line; column; reason
native_ids       fmt.invalid_tab.location; fmt.invalid_tab.reason
input            tabbed.tetra, original bytes, no normalization
oracle           TETRA0001, error, tabbed.tetra:2:1, "tabs are not supported"
negative_control move tab to another line; expected position must no longer match
scope            formatter, supported profiles, actual compiler executable
decision         proposed mapping; evidence and reviewer still required
```

Represent one-to-many mappings with multiple obligation IDs, not a comma-separated identity in the
verifier. Many-to-one consolidation is allowed only if every old claim can be traced to a concrete
assertion, including its negative control. A helper shared by several tests must be considered
when deciding which reviews to reopen.

### State transitions

- **Unmapped:** a discovered name with no approved interpretation. A row starts here even if a
  similar native test exists.
- **Mapped:** a reviewer can trace each obligation, expected result and applicability rule to a
  Tetra fixture or explicit pending decision.
- **Comparing:** both implementations have been run against matching inputs. Keep the old gate
  required. Record raw differences and controls.
- **Verified:** all required native runs, negative controls and consumer comparisons have current
  evidence. A second person has reviewed any differences. No required lane is satisfied by a skip.
- **Retired:** a reviewed record proves the old mechanism has no applicable behavior left, or
  lists the surviving replacement assertions and all former callers. Preserve the old source
  identity. This is not a test pass.
- **Blocked:** a missing feature, host, unstable oracle or insufficient evidence prevents
  acceptance. Record the exact requirement to reopen the case. Resume at the last proven state,
  not automatically at Verified.

Track **mapping completeness**, **native execution** and **retirement** independently. Compute
coverage over applicable obligations, not original parents. The numerator contains only observed
current native passes, including a correctly observed expected rejection. The denominator excludes
only individually reviewed non-applicable obligations. An empty denominator means no claim. Record
blocked, missing and waived work separately.

## Pilot batch

Use these real examples to test the migration method before applying it to large directories.
These are proposed mappings. The listed expectations come from the legacy tests, not a claim that
the current native implementation satisfies each one.

1. **W01, source identities.** [Source reader fixtures][src-tests]:
   `TestSourceTestInventoryUsesCompilerDeclarations` checks hidden directories, manifests, roots,
   escaped names, ordering and identical names in two files. Retain those facts. In
   `TestSourceTestReportMatchesEveryDeclaration` drop a row while recomputing totals, replace an
   index by null and reorder names. Every corrupted result must fail.
2. **W01, actual orchestration.** [Native Verify fixtures][verify-tests]: `TestNativeEndToEnd`
   constructs one test importing `lib.value` and one independent test. Change only the imported
   value. The affected run must select the dependent case. Preserve the original failing exit,
   replay and regression interval. Verify the branch that formerly skipped without
   `TETRA_NATIVE_TEST_COMPILER` really ran.
3. **W02, CLI.** [Test command fixtures][cli-tests]: `TestTestCommandJSONReport` writes a test
   named `math` for 40 + 2. Check target, file, counts, success and duration aggregation. Add the
   two-block generated identifiers and original indices. Keep the empty-array compatibility case
   distinct from a required run.
4. **W02, target selection.** `TestTestCommandRunsDefaultTargetSuitesWithoutProject` enumerates
   expected target-specific operations. Retain a normal implicit run per applicable target. Pair
   it with the no-path listing regression. A list must not run an implicit ABI suite.
5. **W03, internal representation.** [Shader syntax fixtures][shader-tests]:
   `TestShaderSyntaxStageAndParameterAttributes` requires compute stage, workgroup 8/4/1, global
   ID builtin, binding set 2 and slot 3, and a compile-time conditional. Validate every fact. A
   successful build alone is insufficient. If the native representation differs, expose equivalent
   observations.
6. **W03, table without subtest names.** `TestShaderSyntaxRejectsInvalidAttributes` contains four
   cases: unknown stage, duplicate stage, workgroup without compute, and an attribute on a global.
   Preserve four expected reasons. Demonstrate that substituting one reason for another fails.
7. **W03, diagnostics.** [Formatter fixtures][fmt-tests]: check the exact tab diagnostic in the
   mapping above. Keep `TestFormatSourceUnterminatedBlockCommentDiagnosticHasLocation` separate:
   expected file `main.tetra`, line 2, column 14. A different parser failure must not count.
8. **W08, phase matters.** [Resource finalization][task-tests]:
   `TestTaskHandleFinalizationRejectsDoubleJoin` must fail in checking because the task is already
   joined. Pair it with a valid single join. A runtime crash or missing import does not prove the
   check.
9. **W08, runtime.** [Actor reference fixture][actor-tests]: `TestActorRefLocalRoundTripRuntime`
   builds and executes on a supported amd64 host. The product must exit 7. The surrounding
   verifier must return success for that expected exit, not report the product's 7 as its own
   exit.
10. **W08, a potential blocker.** [Build-cache fixture][cache-tests]: `TestBuildCacheReuse` checks
    two modules compiled, then two module hits, then only `engine.render` rebuilt after an
    implementation change. A test-runner executable cache hit is different. Require native
    module-level evidence or an explicit design decision. Do not credit the existing runner cache.

[src-tests]: ../../tools/internal/repocmd/validate-test-report/source_test.go
[verify-tests]: ../../tools/internal/verify/native/native_test.go
[cli-tests]: ../../cli/internal/cmd/test_command_test.go
[shader-tests]: ../../compiler/frontend/syntax/shader_test.go
[fmt-tests]: ../../compiler/tests/frontend/format_test.go
[task-tests]: ../../compiler/tests/runtime/resource_finalization_test.go
[actor-tests]: ../../compiler/tests/runtime/selfhost_runtime_poc_test.go
[cache-tests]: ../../compiler/tests/runtime/cache_test.go

## Wave ledger

Counts are top-level names. A zero in Fuzz does not mean the package has no generated or stress
tests. W12 contains the only additional name in the five-context union.

| Wave | Scope | Packages | LX | LX fuzz | Union |
| --- | --- | ---: | ---: | ---: | ---: |
| W01 | Verify Native and source reports | 2 | 24 | 0 | 24 |
| W02 | CLI | 8 | 584 | 2 | 584 |
| W03 | Frontend | 6 | 296 | 6 | 296 |
| W04 | Semantics and callables | 25 | 2,182 | 0 | 2,182 |
| W05 | Ownership, memory and safety | 7 | 1,105 | 0 | 1,105 |
| W06 | IR, lowering and optimization | 37 | 2,245 | 0 | 2,245 |
| W07 | Code generation, targets and linking | 31 | 838 | 1 | 838 |
| W08 | Runtime, ABI, actors and library cases | 48 | 2,260 | 8 | 2,260 |
| W09 | Driver, compiler tools, testkit and fuzz | 29 | 1,471 | 2 | 1,471 |
| W10 | Internal packages, benchmarks and library | 12 | 181 | 4 | 181 |
| W11 | Remaining Verify, sharding and summary | 28 | 960 | 0 | 960 |
| W12 | Other repository commands and validators | 155 | 1,953 | 1 | 1,954 |
| W13 | Other tools and generators | 55 | 667 | 0 | 667 |
| W14 | Script and workflow tests | 20 | 691 | 0 | 691 |
| Total | Disjoint package assignment | 463 | 15,457 | 24 | 15,458 |

### W01 — Native control path

Move `tools/internal/verify/native` and `tools/internal/repocmd/validate-test-report` first.
Include the shared report package even without named tests there. Split by inventory, decoder,
binding, recorded run, selection and experiments. Compare the same raw data through both readers.
A decoder accepting a structurally valid failure must not turn that failure into an approved run.

### W02 — CLI and configuration

Map all of `cli`. Start with test and bench, then project and workspace resolution,
check/build/run, diagnostics and output formats. Continue through package management, docs,
inspect, templates, LSP, service clients and target probes. Record status, raw stdout/stderr,
files, current directory, environment, host and timeout. Exercise argument order, missing files,
malformed inputs and interrupt handling. Preserve CLI help and aliases where public.

### W03 — Frontend

Map `compiler/frontend` and `compiler/tests/frontend`. Work from lexer tokens and comments to
parsing, formatting, diagnostics and recovery. Separate positive trees, negative syntax and
idempotence. Preserve legacy syntax where supported and explicitly record intentional rejections.
Retain six parser/lexer fuzz targets, seeds and multi-error behavior. Include mixed line endings
and UTF-8 position semantics.

### W04 — Semantics and callables

Map `compiler/sema`, `compiler/tests/semantics` and `compiler/tests/callables`. Divide by name
resolution, visibility, data types, traits, generics, overloads, function identity, effects, UI
and cross-module checks. Generate a valid neighbor for each rejection. Check selected overloads,
type information and imported declarations. Keep direct semantic facts separate from downstream
effects.

### W05 — Ownership, safety and memory

Map `compiler/tests/ownership`, `compiler/tests/safety` and `compiler/tests/memory`. Preserve
branch, loop, return, error and destructor paths. Test aliases, partial moves, capture, transfer
and invalid reuse. Check exact resource releases, allocation bounds, sample counters, cap controls
and leak behavior. Run in matched environments. A short light soak cannot replace a required full
campaign.

### W06 — IR, lowering and optimization

Map `compiler/ir`, `compiler/opt` and `compiler/tests/lowering`. Split on actual representations
and pass boundaries. Keep separate validation of source/IR mapping, control flow, ownership facts,
allocation plans, ABI representation, serialization and invalid IR refusal. Normalize only
unstable identifiers, preserving equality, ordering and reachability. Compare runtime behavior at
the required optimization levels. Retain checked cost or memory constraints.

### W07 — Product generation and linking

Map `compiler/codegen`, `compiler/link`, `compiler/target` and tests for backend, FFI and
freestanding operation. Check object format, symbols, sections, relocations, calling conventions,
platform errors and linking against real peers. Ensure failed builds leave no accepted file. Keep
the linker's fuzz seeds. Record the actual execution host or emulator separately from the
requested build triple.

### W08 — Runtime, actors and core libraries

Map `compiler/runtime`, `compiler/runtimeobjecttrustgen`, `compiler/actorwire`, and tests for
runtime, runtime ABI and standard library. Split actors, memory, tasks, services, I/O, encodings,
graphics and scheduler work. Preserve peer failures, cleanup, real runtime selection and ABI
observations. Include the eight fuzz entry points. This group contains checker and build-cache
tests as well as runtime tests; classify each individually.

### W09 — Driver and compiler utilities

Map `compiler/driver`, `compiler/cmd`, `compiler/tests/testkit` and `compiler/tests/fuzz`. Start
with reusable harness helpers, module graph resolution, builds, generated files, diagnostics,
compile budget, artifact publication and replay. Preserve CLI subprocess behavior where the Go
test calls internal helpers. Include formatter idempotence and IR verification fuzz work. Do not
port the Go compiler's private layout as a language requirement.

### W10 — Cross-cutting library work

Map top-level `internal`, `benchmarks` and `lib`. Preserve strict JSON/TOON semantics, output
ordering, codec limits, trust inputs, Surface artifacts and workload correctness. Share
known-answer fixtures with M02 without generating expectations from the reader under test. Verify
the real workload before considering speed. Inventory launches from package-specific scripts
separately.

### W11 — Verify beyond the native action

Map `tools/cmd/verify`, remaining `tools/internal/verify`, `tools/internal/goshard` and
`tools/internal/repocmd/validate-test-all-summary`. Keep selectors, sealed slots, scheduling,
failed captures, nested evidence, coverage, reuse and cold execution distinct. Prove that dropped,
duplicated or foreign child outcomes fail reconciliation. Preserve refusals, including unresolved
exact admission.

### W12 — Repository commands and validators

Map the rest of `tools/internal/repocmd` and `tools/validators`. Group commands by the data and
verdict they own: report parsing, source inventories, diagnostics, release artifacts, UI and
actual target evidence. Replace common schema and file handling once. Recheck each command's
unique semantic conditions with an invalid but well-formed report. Include the Windows-only probe.

### W13 — Tooling and generators

Map the remaining `tools` packages except script tests. Inventory source generators, bootstrap
helpers, resource telemetry, reporting, runtime adapters and historical compatibility tools.
Verify generated byte stability, independent readers, missing input errors, interrupt cleanup and
version provenance. Separate retired Go plumbing from checks the native toolchain must retain.

### W14 — CI, script and release tests

Map `tools/scriptstest`. Turn script-string assertions into behavioral checks of the real Tetra
orchestration wherever possible. Preserve any genuinely public script interface and schema checks.
Cover failure propagation, path freshness, nested consumers, profile selection, workflow inputs
and release summaries. Require deliberate partial and stale reports. A renamed script with the
same text is not parity.

## Recover the frozen corpus

The [compiler ledger][ledger] pins historical source bytes. The [current replay][replay]
reconstructs an inventory from Git paths and checks its digest **before** applying a filter or
compiling. Passing a narrower filter does not bypass this check.

[ledger]: ../../tetra-compiler/MIGRATION.md#frozen-differential-corpus
[replay]: ../../scripts/tests/selfhost_parity.py

For a local recovery, first [verify and restore the pinned package][recovery].
The [later inventory comparison][drift] found additional changes. Do not apply
the initial audit's LF-only reconstruction to the current tree.

[recovery]: ../../tools/native_baseline/README.md#restore
[drift]: native_progress.md#m005--historical-package-and-offline-recovery-on-linux-x64

### Initial audit

The original manifest digest matched the compiler ledger. All 6,681 original file hashes matched
that manifest. The saved historical cases produced the pinned corpus hash. That live inventory had
the same ordered 6,135 keys. Exactly one record differed: [the AI control example][ai]. The frozen
file was the example plus one byte, LF (`0a`), at the end. Replacing just that input hash in
memory after checking the actual bytes reproduced the original inventory exactly.

[ai]: ../../examples/apps/ai_control/main.t4

| Identity | SHA-256 |
| --- | --- |
| Historical manifest | `877e61c48e5695a658b01ac1defd4f1e4eae80d2ce839361ea3b7fbb1ba3525f` |
| Historical corpus | `37677889c899551044c43b845d6b50d95b0f5f8f44bc3814b11c8555e851f091` |
| Live corpus | `b582e85e6be981b4d2c7b75e3bce680dfe8b695e0b4c5cbb9a0a6f1b562b9019` |
| Frozen example | `1c74f59f14cf4b2624bca6c129d4bbad05784f0c0f4276e64e46d9ddead9ffed` |
| Live example | `f6e3cb0f16f791e6e640645c1c9cebae7960aa7e86f0a5797a041a85edb50fcd` |

Both Go verdict maps and six legacy entry manifests verified against the pins. The decision reader
resolved 37 groups for 642 distinct inputs. They imply 444 check differences and 286 build
differences, hence 730 differing observations, not 730 distinct inputs. This was a
**static reconciliation**. The compiler was not rerun over the corpus for this plan.

### Recovery and conversion procedure

1. Read the evidence root named in the compiler ledger. Verify `original.sha256`, every referenced
   file and the fingerprint of the parsed `cases.json`. Reject an incomplete or changed set.
   Preserve it in a durable, reviewed local store before touching the Go tests.
2. If the original source is not available, only for the exact live example digest above,
   reconstruct the single final LF in an isolated image. Verify the frozen file digest, ordered
   inventory, both maps and all imports and assets. If any bound input differs, stop. Matching an
   inventory alone does not reconstruct the full runtime environment.
3. Do not use the local cache as the final source of truth. Export the 5,234 distinct literal
   programs as normalized bytes exactly as the reference extracts them. Include their historical
   path, line, module-derived filename, full digest and original short key. Reject short-key
   collisions. Do not execute arbitrary extracted programs.
4. Bind the 901 file or Capsule entries to actual file bytes and the full dependency closure. For
   a Capsule entry, store its manifest, entry selection, modules and supporting inputs; a
   directory name or a manifest hash alone is insufficient. Preserve the original six legacy
   target overrides.
5. Reproduce the original sorted inventory serialization. Store historical metadata separately
   from logical identity for future cases. Never reorder old ordinals, regenerate expected
   decisions from the new compiler, or silently approve a new corpus. Future cases go into a
   separate reviewed set.
6. Build a Tetra reader for the portable corpus. Compare every key, byte digest, target, verdict
   and decision to the historical source before using the reader to judge a compiler. Test a
   changed source byte, reordered key, missing legacy override and an obsolete review.
7. Run `check INPUT` and `build -O3 -o FRESH_PATH INPUT` independently. Keep the original
   working-root semantics, module layout, empty executable search path and per-case scratch.
   Preserve the current 45-second case limit unless a separately reviewed profile changes it. Use
   a maximum of four compiler processes across the entire comparison.
8. For a successful build inspect the actual product, architecture and expected entry. For a
   failed build reject any leftover accepted artifact. Keep process failures, timeouts and absent
   diagnostics separate from intentional language rejection. Only execute curated runtime cases
   with reviewed inputs and real target facilities.
9. Compare both observed modes per input. An accepted-to-rejected change must include the reviewed
   diagnostic where required. If a reviewed divergence disappears, reopen that decision; do not
   silently count it as compatible. Require zero unexplained or stale differences.
10. Remove access to both Go test files and the original evidence cache. Repeat the Tetra-only
    comparison. Restore one intentionally damaged case from the native archive, recheck the hashes
    and rerun it. Only then can a source file supplying frozen literals be considered for
    retirement.

## Source, result and receipt contracts

### Selection semantics

- A repository run selects `examples`, `lib` and `packages` using a declared target and a
  normalized root list. A standalone user project can select its own sources. Do not apply a
  repository-only root allowlist to general CLI projects.
- Keep `.t4` and `.tetra`. Handle fragments explicitly; skip hidden directories, manifests as test
  files and the known Surface engine import alias under the current repository policy. Manifests
  and aliases may still affect resolution and must be bound as inputs. Reject unexpected symbolic
  links or duplicate roots.
- Determine expected cases **before** filtering from declarations, reviewed repository IDs and
  fixture manifests. Apply exactly the agreed pattern syntax. Keep gaps caused by benchmarks or
  filters. A case named `same` in a second file is distinct. Preserve path, ordinal and decoded
  label; reject duplicate same-file identities.
- For ordinary empty use, keep CLI compatibility: empty arrays with no cases can return 0. With
  `--require-tests` an empty selection returns 2. A no-change affected result returns 1 and
  creates no pass. None of these is a successful mandatory run.
- Keep the distinction between source-bound and structure-only reports. An unbound reader expects
  contiguous per-file ordinals. A source-bound reader compares to the expected original indices
  even when sparse. Reject empty mandatory reports in both cases.

### Receipt lifecycle

A **plan** is the immutable expected work for one attempt. An **observation** records what
actually ran. A **receipt** records the comparison. A **proof** is a separately checked reason
that a specific result can be reused. No artifact can supply its own expected digest after it has
been written.

| Record | Required content |
| --- | --- |
| Candidate | Commit and tree if available, overlay, input manifest, compiler and tool digests |
| Plan | Profile, roots, filters, explicit cases, target, flags, dependencies, budgets |
| Attempt | Unique ID, plan hash, working image, start, resource policy and cache namespace |
| Observation | Executable, arguments, terminal state, output hashes and resource samples |
| Result | Case ID, outcome, duration, diagnostic, target and linked observed artifact |
| Receipt | Exact plan and observed IDs, differences, terminal reason and artifact digests |
| Reuse | Original run, proof inputs, scope, expiry and verified invalidation checks |
| Review | Old and new obligations, reviewer, decision, evidence and reopening conditions |

Use consistent framing and sort order for digests. Bind relative filenames, lengths, bytes and
roles. Include resolved compiler, core library, runtime, modules, imports, package lock, fixtures,
external link inputs, generator versions and relevant flags. For service-dependent cases, either
capture the required state and a faithful replay recipe or mark them fresh-only. Unknown data
dependencies force full execution.

Keep a pending attempt separate from completed receipts. Write final files into the same private
filesystem, verify their hashes and publish a terminal marker only after full validation. On
restart, identify unfinished work explicitly. Do not reuse it or let its failure conceal earlier
evidence.

### Command compatibility

| Existing surface | Proposed native outcome |
| --- | --- |
| `tetra test` | Retain the public CLI, including optional empty runs |
| `verify native run` | Exact selection, optional runner cache, affected or full repeats |
| `verify native history` | Stable local records, declared legacy limits, mixed outcomes |
| `verify native repro` | Rehydrate, compare outcomes, retain a reproduced failure as a failure |
| `verify native bisect` | First confirmed transition among comparable saved runs |
| `verify native mutate` | Private, bounded token changes and classified results |
| `verify native property` | Seeded integer samples and a standalone failing reproducer |
| `run`, `show`, `watch` | Named and detached work, receipts, failure views and observation |
| `images`, `recover-slot` | Retained image lifecycle, contention and explicit recovery |
| `repro`, `bisect` | General Verify history, distinct from the six native actions |
| `rank`, `reuse`, `explain` | Advisory ranking, measured proof reuse and evidence lookup |
| `coverage`, `memory` | Target-aware observations, samples and resource limits |
| `plan-quick`, `plan-quick-named` | Advisory plans, never sufficient for promotion |
| `plan-full`, `nested-inventory` | Required work and nested expectations before execution |
| `run-quick`, `full` | Execute the declared profile with a complete terminal result |
| Unicode reconciliation | Keep line-break and bidi row identities and rejection controls |
| Go roster actions | Keep reference enumeration until the final Go consumer retires |
| `restamp`, `accept-commit` | Verify provenance; no implicit change of Git state |

The existing native action returns 0 on success, 1 on a negative outcome, 2 on invalid input or
infrastructure errors. Keep the distinct general named-run statuses: 0 passed, 1 failed, 2
incomplete or infrastructure failure, 3 running detached and 4 refused. The receipt must
distinguish failure from no change even where the shell status is the same.

### Proposed CLI routing

These are proposed names. Keep dispatch in the CLI and execution policy in the coordinator.
Enable each route only when its milestone passes. Do not create a second set of history files.

| Future user entry | Route and conditions | Earliest switch |
| --- | --- | --- |
| `tetra test`, `tetra test --list` | Standalone source engine | M01 |
| `tetra test --affected` | Native run using the last compatible baseline | M08 |
| `tetra test --repeat=10` | Native run with ten complete attempts | M08 |
| `tetra test --mutation FILE` | Native mutate with an explicit source and budget | M08 |
| `tetra test --property FILE` | Native property with seed and generator limits | M08 |
| `tetra verify native ACTION` | Six compatibility actions, with existing options | M08 |
| `tetra verify performance` | Paired measurements against an identified baseline | M08 |
| `tetra verify compiler` | Compiler fixture plan and reviewed comparisons | M10 |
| `tetra verify quick` | Named quick profile, with its scope in the result | M12 |
| `tetra verify full` | Full required plan, never an advisory shortcut | M12 |
| `tetra verify history` | Read both run stores, show the originating scope | M12 |
| `tetra verify repro RUN_ID` | Dispatch by unambiguous record type and ID | M12 |
| `tetra verify bisect GOOD BAD` | Compare compatible records of the same type | M12 |

Use one canonical request for each route: action, project root, explicit compiler identity, paths,
target, filter, profile, cache policy, worker limit, timeout and any experiment parameters. Reject
duplicate or incompatible modes before creating a run. Resolve aliases once. Record the submitted
command and canonical request. A verifier-dependent option must never degrade to plain
`tetra test`.

The first affected-run alias is limited to the declared repository source scope. Outside it,
require an explicit project input plan and complete dependency information. Never guess by
searching the caller's filesystem. Do not join native and general history records on a
coincidental numeric ID.

## Preserve the real CI and release obligations

### Skip rules and host evidence

The [tier file](../../scripts/ci/test-tiers.json) lists 262 rules, not 262 skipped executions. Of
these, 241 use exact reason text and 21 explicitly use a prefix. A valid match requires the exact
package and child path, the approved reason and an independently observed condition. Several rules
can describe different valid conditions for the same ID.

| Static Linux join | Rules | Action |
| --- | ---: | --- |
| Exact parent name | 161 | Verify reason and actual condition |
| Parent known, child requested | 46 | Capture the child identity on an applicable host |
| Parent name exists in a different package | 37 | Review a possible move; never auto-remap |
| No known parent name | 18 | Investigate tags, removed work and outdated policy |

Review all 55 other-package or unmatched rules before carrying them forward. Do not mark them as
proven stale. Confirm both named live-only requirements in actual live execution. A required host
that is missing makes the host claim incomplete. A valid skip is evidence of the rule firing, not
a pass on that host.

### Test tier migration

Use [test.sh](../../scripts/ci/test.sh) and [test-all.sh](../../scripts/ci/test-all.sh) as the
current entry points. Preserve the hash-bound scripts, the execution model, captures and summary
reconciliation as one contract. For each of the following 16 entries, carry its expected outputs,
validator, time budget, prerequisites and refusal conditions into the candidate plan.

| Entries in the existing tier file | Replacement obligation |
| --- | --- |
| `merge.gofmt` | Keep only for maintained Go; use Tetra formatting for Tetra |
| `merge.line-length` | Same limit, file scope, baseline and newly introduced violations |
| `merge.knowledge-graph-regressions` | Exercise equivalent index and query behavior |
| `merge.todium-scope` | Preserve the project boundary test and failure examples |
| `merge.knowledge-graph-baseline` | Validate current inputs, tool identity and baseline |
| `merge.cgo-refusals` | Preserve the actual refusal and absence of partial products |
| `merge.linux-native-build` | Independent candidate, correct identity and host |
| `merge.linux-native-targets` | Required targets and machine-readable target data |
| `merge.linux-native-reports` | Exact required report roster, targets and outcomes |
| `merge.linux-native-validator` | Independent validation of those same artifacts |
| `cold.sharded-historical-soaks` | Exact roster, test leaves, resources and no double count |
| `cold.cache-free-compiler` | Fresh build of the appropriate compiler, no earlier cache |
| `cold.function-maps` | Explicit optional observation, never a substitute for execution |
| `cold.live-only` | Each named live task once, with actual observed completion |
| `separate.test-all-quick` | Separate quick profile, complete expected steps |
| `separate.test-all-full` | Separate full profile and mandatory linked child receipts |

Stabilization is a separate `test-all` mode even though it is not a seventeenth entry in this
file. Reconcile the independently retained plan and observation for each mode. The summary must
bind the exact candidate, tree, attempt, steps, artifact hashes and nested results. A successful
quick or advisory plan must never satisfy a full or stabilization requirement.

### Cold and memory profiles

- Keep the light and full memory forms separate. An absent environment variable, an explicitly
  empty value and a profile forcing `light` may select different work. Record the resolved form
  and observed counters, not just the caller's argument.
- The [exact cold candidate][exact] has 14 named parents, 36 leaves and 240,001,304 expected
  samples. Preserve both native cap controls, 91,707 bidi rows and 19,338 line-break rows. Record
  the time origin, bootstrap time, CPU and swap counters, compiler count, quiet periods and
  descendant cleanup. Historic samples are expectations, never fresh results.
- The exact profile lists four unresolved areas: Linux display/accessibility, x32 and broker
  requirements, real WebGPU and older Island dispositions, and the applicable product profile.
  Preserve refusal before admission. Do not relabel the ordinary cold path as exact. Keep the
  current single 300-second budget and the requirement for two comparable clean runs.
- Distinguish the three jobs of live evidence, sharded execution and optional recording. If a live
  requirement was already counted in a shard, reject the reconciliation until the duplication is
  explained and corrected.

[exact]: ../../scripts/ci/test-exact-cold.json

### Workflow routing

The seven definitions contain 33 declared jobs before matrix expansion. Job definitions are not
execution counts. Check every condition, host matrix, artifact dependency, failure policy and
branch trigger. Compare the behavior of a real interrupted or failed job with the replacement.

| Workflow | Jobs | Preserve |
| --- | ---: | --- |
| [ci][wf-ci] | 25 | Push/PR fast jobs, nightly package work, 22 manual jobs |
| [deep memory][wf-memory] | 1 | Triggers, full campaign and measured evidence |
| [platform UI][wf-ui] | 2 | Real Windows/macOS evidence and Linux reconciliation |
| [JSON and TOON][wf-json] | 2 | Distinct assurance profiles and replayable fixtures |
| [Actor claims][wf-actor] | 1 | Claim-specific pass and refusal behavior |
| [trust bootstrap][wf-trust] | 1 | Source-to-tool identity and negative cases |
| [release packages][wf-release] | 1 | Package builds, checksums, conditions and authority |

[wf-ci]: ../../.github/workflows/ci.yml
[wf-memory]: ../../.github/workflows/deep-memory.yml
[wf-ui]: ../../.github/workflows/full-platform-ui-runtime.yml
[wf-json]: ../../.github/workflows/json-toon-assurance.yml
[wf-actor]: ../../.github/workflows/actor-claims-regression.yml
[wf-trust]: ../../.github/workflows/v1-trust-bootstrap-ci.yml
[wf-release]: ../../.github/workflows/release-packages.yml

Identify direct and dynamic callers. The initial tool inventory includes 135 repository commands,
26 top-level Verify actions, 49 Go main-file candidates, 405 host-file candidates, 88 self-host
fixture scripts and seven workflows. These categories overlap by purpose. A fixture may be a
target program, and static discovery may miss generated commands. Reconcile with observed process
trees; never treat the sum as the number of tools to rewrite.

### Release evidence and final review

The [local checklist](../checklists/v1_0_release_gate.md) requires 24 local Actor checks and 14
capability rows, with 10,240 Actors observed for 300 seconds after warm-up. Keep the separate
six-project portfolio, two launcher names, QEMU x86-64 and AArch64, WASI, LSP, required
regressions, fuzz work and two reproducible archive builds. Preserve the local dispatcher limit of
895 seconds within the under-15-minute requirement. Do not attribute the same time limit to the
entire external campaign.

The local gate cannot prove independent multi-host performance, production Actor status, a native
Windows/macOS runtime, external review or publication. Carry a separate record for each. Require
the exact candidate, inputs, target host and matching receipt before changing any claim. This work
plan authorizes no external actions.
