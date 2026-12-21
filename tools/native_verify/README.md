# Native source verification

This experimental Linux x64 runner checks the repository's source tests against
[the case registry](cases.json). The Go reference gates remain required.
Run from the repository root. Use a trusted compiler; this command executes test programs.
The runner needs glibc and the Linux x64 ELF interpreter. It needs no Go tools or shell.
Compiler launches also require procfs (including thread children), PID descriptors
and child subreaping. The coordinator captures both streams and allows 120 seconds
per compiler invocation. If the compiler exits and a descendant keeps a pipe open,
the deadline still applies. See [host controls](../../docs/testing/native_core.md).

```sh
work=$(mktemp -d "$PWD/.cache/native-check-XXXXXXXX")
bash scripts/dev/bootstrap.sh --self-host -o "$work/tetra"
env PATH='' "$work/tetra" build -I tetra-compiler -I . tools/native_verify/main.t4 -o "$work/verify"
env PATH='' "$work/verify" run --compiler "$work/tetra" --jobs 4
```

The compiler and source snapshot live in a new private directory under
`.cache/native-verify/`. Each run checks `examples`, `lib` and `packages` in byte order.
It copies Tetra files, JSON, Capsule manifests, workspaces and lockfiles. It skips hidden
directories and omits the known Surface import alias. It rejects other links and special files.
It scans declarations without calling the CLI prefilter, checks the compiler inventory,
then runs the selected cases. Each invocation has a 120-second limit and an empty PATH.
During capture the verifier checks the device, inode, size and metadata of each
enumerated input. A same-byte replacement can invalidate a capture. It also
checks the file set again before entering the image. The registry, manifest
and declared inputs must have ordinary directory parents, not symlinks.
Retry from a stable checkout if capture reports an identity change. Local
inode and timestamp checks do not enter portable image digests.

The snapshot is for reproducibility, not a sandbox for untrusted programs.

Registry rows contain a permanent key, the original zero-based declaration ordinal,
the relative filename and the decoded label. Benchmarks consume ordinals. Review changes
against the source. Keep the key on a move. Never generate expected rows from a test report.

- `--jobs 1` through `--jobs 4` select the worker limit. The default is one.
- `--repeat N` runs the full suite 1–20 times. Any failure keeps the overall result failed.
  The outcome is `pass`, `stable_fail` or `mixed`. A change in any case's exit code across
  trials gives `mixed`. This comparison ignores durations and other runs.
- `--cache` permits reuse of compiled images within the attempt. All selected tests still run.
- `--affected` requests one incremental run. Do not combine it with a repeat count above one.

The runner writes diagnostics to stderr and a final JSON receipt to stdout. The attempt
directory retains the plan, registry, input hashes, compiler, inventory, report and stderr.
Repeated runs keep each report in `trial-N/`. An attempt without a receipt or a checked
skip marker is incomplete. Before publication, the writer reopens the attempt
and image directories and reads back the staged artifacts, including empty
stderr files and earlier trials. If an artifact differs from the bytes it
wrote, it refuses to publish. These checks detect changes; they do not
prevent a process running as the same user from writing a file.

On a compiler signal or transport failure, look for `capture-error.json`
in the affected attempt or trial. It records the phase, capture and wait
status, signal, exit code, lengths and digests. `capture.stdout` and
`capture.stderr` contain only the bytes collected before the failure.
Never interpret them as a test result. A killed writer can leave only
staged files. Preserve them for diagnosis and retry in a new attempt.
Keep the entire directory for replay. Each attempt consumes storage until removed.

New runs require a bundled compiler with the following source test options:

```sh
env PATH='' "$work/tetra" test --list --report=json --test-graph --test-bundle \
  --require-tests examples lib packages
```

`--test-bundle` prevents the compiler from probing its installation ancestors for
runtime assets. Automatic Capsule and standard-library searches stop at the working
directory, even for a Capsule member resolved to an absolute path. Explicit source
roots still take precedence. The option does not sandbox file access.
`--test-graph` requires an unfiltered
JSON list. It returns one unit per file containing tests. Within each unit, module 1 is
the root. Import indices refer to that unit's modules. Files contain the primary source,
then fragments in compiler order. Paths are relative to the working directory. The graph
uses `@embedded` for inputs without a file path and `@external` for files outside the tree.

Version 2 and 3 receipts bind two additional files:

- `graph.json` retains the compiler output. The runner checks file digests against the
  snapshot and rebuilds each inventory fingerprint. A mismatch or external file stops the run.
- `dependencies.json` indexes source paths by dependent registry keys. `shared` lists
  configuration and data inputs for the entire suite. `always` lists cases with embedded
  inputs, explicit effects or unsafe code that cannot be excluded from a later run.

Missing lexical edges, cycles or incomplete fragment sets prevent a claim of graph
completeness. If the compiler accepts the sources but the graph is incomplete, all cases
run. History rebuilds the reverse index from the retained graph
and sources. Version 1 replays keep their original compiler options and lack graph evidence.

## Declare runtime inputs

When a source test needs files beyond automatic discovery, add
`tools/native_verify/inputs.json` beside the registry. For example:

```json
{
  "schema": "tetra.verify.inputs.v1",
  "files": [
    ["examples/assets/map.bin", "asset"],
    ["lib/tables.t4", "generated"],
    ["testdata/bad syntax.t4", "fixture"],
    ["testdata/make_tables.t4", "generator"]
  ]
}
```

Use the four roles above. Each row names one regular file relative to the checkout.
Use unique paths in UTF-8 byte order, under `examples/`, `lib/`, `packages/` or
`testdata/`. Do not use links, hidden components, backslashes or relative steps.
The document limit is 1 MiB, with 1–4,096 rows. Listed files must fit 64 MiB each
and 256 MiB together. A missing or unreadable file stops the run.

The coordinator copies the manifest and the files at their original paths.
Files under `testdata/` do not add source declarations. A role cannot hide a source
test under the other three roots. Generate outputs before starting verification.
An ordinary run records generator bytes without executing them. Declare all
needed inputs, including version files.
Mutation trials copy the files but cannot target a declared input.

Every declaration applies to all cases. An addition, removal, role change, manifest
edit or content change forces a full affected run. `dependencies.json` version 2
includes `declared` rows with paths, roles, lengths and SHA-256 hashes. It also
records the manifest and row digests. History rebuilds them from the retained
image. Without a manifest the original version 1 index and source framing apply.

### Check a standalone generator

For a trusted Tetra generator that writes a single file to stdout, declare
exactly one `generator` and one `generated` file. Start with a complete
passing original run and its attempt path. Use the same compiler and a
trusted copy of the generator at its declared path:

```sh
env PATH='' "$work/verify" check-generated "$attempt" --compiler "$work/tetra" \
  --generator testdata/make_tables.t4
```

The verifier checks both caller-supplied files against the retained image.
It runs `./compiler run main.t4` twice in separate private directories.
Each starts with the compiler and generator only. The environment has an
empty PATH, C locale and UTC time zone. Each run has a 120-second deadline.
Both must exit zero with empty stderr and reproduce the recorded output
exactly (up to 4 MiB). The verifier never updates the expected file.
Use only standalone programs without external inputs. This is not a sandbox.

The receipt in `.cache/native-generation/` links the source receipt,
compiler, manifest, generator and generated bytes. Keep both attempts.
This comparison does not rerun source tests, change their verdict or
attest to a later working copy. A failed comparison has no success receipt.
Neither profile captures undeclared reads, services or device state.

For one or more outputs with declared assets or fixtures, use the separate
Linux x64 [isolated generator driver](../native_generation/README.md).
It checks the original receipt through this coordinator before and after
two isolated runs. It can also restore missing files to a new directory
and check a pinned production against a fresh source run. The standalone
command above does not mount those inputs.

The isolated bootstrap stages the manifest if present. Admit any additional files
in its explicit input list before requiring them in that profile.

## Affected runs

Use a fresh full run for required gates. For local iteration, keep the compiler, jobs and
cache policy fixed:

```sh
env PATH='' "$work/verify" run --compiler "$work/tetra" --jobs 4 --affected
```

The runner always lists all cases and checks their graph. It compares each compilation unit
with the last verified passing run. A repeated full run qualifies only if all trials passed.
If the last execution failed, was a replay, used another
profile, or lacks usable evidence, the runner executes the full suite. A changed registry,
shared input, source path set or oversized argument list also forces a full run.

Version 3 receipts bind `selection.json`. It lists each key and decision: `full` for a full
run, `changed` for a changed unit, `opaque` for inputs that require execution even when their
hashes match, and `reuse` for an unchanged unit backed by a parent proof. If no case needs
execution, the runner writes `skipped.json`, returns 1 and issues no receipt. The skip does
not replace the last execution. A suite with opaque cases still runs those cases.

New `tetra.verify.skipped.v2` markers also bind the plan, inventory, graph and
dependency index. History and baseline selection verify the retained image and
recompute every reuse decision against the parent. Earlier v1 markers lack
these four digests. The reader validates their retained artifacts and the same
dependency proof without upgrading or rewriting them. A conflicting report or
a broken proof invalidates the marker and forces a full run on the next request.

For a partial receipt, `total` is the inventory size and `selected` is the number executed.
Only executed cases appear in the report and its verdict. Keep the parent attempts: history
and replay verify each selection back to a full pass. A broken link invalidates the partial
result. An affected run following an invalid result runs the full suite.

## History and replay

Use the exact `attempt` path from the receipt:

```sh
env PATH='' "$work/verify" history
env PATH='' "$work/verify" history "$attempt"
env PATH='' "$work/verify" history --legacy
env PATH='' "$work/verify" repro "$attempt" --compiler "$work/tetra"
env PATH='' "$work/verify" check "$attempt/cases.json" "$attempt/inventory.json" \
  "$attempt/report.json"
```

History reads the local store without running its programs or rewriting records. It emits
one JSON object per attempt in ID order. A `verified` record has a checked plan, receipt,
retained inputs, inventory and reports. Check its `exit_code` for the test result.
A checked subset is `partial`, a skipped request is `unchanged`, and an interrupted attempt
is `incomplete`. An `invalid` entry causes history to return 2
after inspecting the remaining entries. Otherwise history returns 0, even for an empty store.
Early receipts and records from the Go store (`--legacy`) are `view_only`, never proof.
For Go records, `image_checked` says whether the original source image was available and
matched its digest.

Use `history` to find a test that both passed and failed. For each checked attempt
with a complete graph, `observed` counts executed cases once each, regardless of
trial count. `compared` counts those with earlier comparable observations. The
`flaky` list gives the registry key, zero-based registry row, signature and first
passing and failing attempts in ID order. A mixed repeat can supply both witnesses.
Different nonzero exit codes alone do not establish a pass/fail change.

The signature binds test identity, compiler, Linux x64 profile, jobs, cache policy,
source paths, shared configuration and resolved unit inputs. Opaque tests also bind
the full source image. A match cannot rule out changes in external state. The scan
uses at most 131,072 distinct signatures. A failed scan is not complete evidence.

`comparison` is `history` for this scan. With `history "$attempt"` it is `attempt`:
only trials in that attempt can contribute. Replays (`replay`) and missing or
incomplete graphs (`incomplete_graph`) do not supply witnesses. Neither do reused
cases or unverified records. A historical change does not alter the run verdict.

Replay uses the retained sources and requires a matching caller-supplied compiler. It runs
all recorded trials with the original jobs and cache policy and publishes a separate receipt.
Keep the original attempts for checking replay links. For a new run, `outcomes_changed`
indicates a mixed outcome. For a replay it compares each case to its corresponding recorded
trial. A reproduced failure still exits 1. Timing, scheduling, devices and external services
are not restored.

Use `history "$attempt"` for a partial report. The offline `check` command requires every
case in its registry. For repeated full runs, pass a `trial-N/report.json` file to `check`.
The offline reader accepts JSON or files ending in `.toon`. It verifies structure and
outcomes, not freshness. Each document must fit 4 MiB and 65,536 JSON tokens.
A valid passing report returns 0. A valid failed report returns 1. Invalid evidence returns 2.
An operational failure can also exit nonzero without a receipt.

## Compare the source stage

The experimental `source-gate` runs the full Linux x64 repository suite once.
It takes `--compiler PATH`, optional `--jobs 1..4` and optional `--timings`.
It does not switch CI.

```sh
env PATH='' "$work/verify" source-gate --compiler "$work/tetra" >"$work/report.json"
```

Use a fresh output path. The first diagnostic of a started run names the attempt.
The gate pins the live inputs, uses the same execution path as `run`, and checks
the resulting receipt in a separate process. It requires a complete dependency
graph, checks the live compiler, registry and source manifest again, then reads
back the report by digest. Stdout contains those exact bytes. Exit 0 means every
case passed; 1 with a report means a test failed. A missing report is never a
test verdict. A changed checkout can invalidate the gate even when the retained
execution still describes its original image.

For Linux CI use `source-gate --compiler PATH --jobs 4 --timings` in a
separate store. This measures the test execution, never listing or graph
capture. A valid run has one final compiler timing line. The timed plan
and receipt use `tetra.verify.native.v4`, with one uncached execution.
The receipt binds all of `report.stderr` as `report_stderr_sha256`.
The gate emits those exact bytes after the attempt ID. Failure diagnostics
can precede the timing line. A missing or contradictory measurement cannot
produce a timed receipt. History validates the counters and digest. Repro
repeats the measured execution, including the original worker limit.
Untimed affected runs cannot reuse the timed profile. Older coordinators
do not recognize v4; use a fresh directory for rollback.

Two offline commands serve different purposes:

- `check-source LIST REPORT [--run PATTERN]` checks **both** documents against
  the current `tools/native_verify/cases.json` and declarations in `examples`,
  `lib` and `packages`. Pass a filtered list when supplying a filtered report.
  Both retain the original ordinals, including gaps. The comparison subset permits
  literal UTF-8, `^`, `$`, grouping and `|`, up to 1024 bytes. It rejects escapes,
  character classes, wildcards and repetition. A required empty selection fails.
  This command uses the same exit classes as `check`.
- `inspect-report REPORT` checks legacy structure without sources or an inventory.
  Target is optional. Each file needs consecutive indices starting at zero.
  This command returns 0 for structurally valid data, **including test failures**.
  Inspect `test_failure` in the JSON summary. `source_verified` is always false.

Neither offline command proves that a report is fresh. For each input, use a
`.toon` suffix for TOON and JSON otherwise. Arrays must be present and non-null.
The readers require explicit counts, durations and statuses. Numeric fields must
be unsigned decimal integers at most 2147483647; exit codes must fit one byte.
A failing source result needs a nonzero exit and a nonempty error. Passing rows
must omit the error. Use canonical field names with no duplicates or extra fields.

## Find a recorded regression

Use the attempt paths of two original executions in the same local store, oldest first:

```sh
env PATH='' "$work/verify" bisect "$good" "$bad" --compiler "$work/tetra"
```

The coordinator chooses the first case in the later registry that passed at the earlier
endpoint and failed at the later one. The key, file, original ordinal and label must match.
It checks every recorded point for that case before it searches. Compiler, jobs and cache
policy must agree. Different trial counts are allowed only with stable outcomes. A subset
counts only if it executed the case. Skips and matching replays add no observations.

The command replays both endpoints, search probes, the boundary and its immediate neighbors.
It writes new replay receipts. On success, `tetra.verify.interval.v1` lists the last pass,
first failure and the probe receipts. This bounds a transition in saved observations;
it does not identify a causal commit. Missing proofs, archived points, equal timestamps,
mixed trials, a later pass after failure or a replay mismatch stop the search with status 2.
This includes an active or archived attempt tied with either endpoint, even if its
process ID sorts outside the requested interval. Process IDs order listings only.
Parent links require strictly increasing timestamps. An affected run cannot select
between two latest executions at the same time.

## Manage local history

The coordinator never expires evidence automatically. Set a byte budget for the **active**
store. Preview the plan before using its `plan_sha256` to approve the exact set of moves:

```sh
env PATH='' "$work/verify" retention pin "$attempt"
env PATH='' "$work/verify" retention --budget 1000000000
env PATH='' "$work/verify" retention --budget 1000000000 --apply "$plan_sha256"
env PATH='' "$work/verify" retention restore "$archived_attempt"
env PATH='' "$work/verify" retention unpin "$attempt"
```

The preview reports logical file bytes, projected size and a decision for each active
attempt. It selects the oldest eligible successes first. Pins, failures, changed replays,
the latest entry, the last successful full baseline and parents of active or archived
records stay active. Incomplete, view-only and skipped records cannot expire. A budget
below the protected size returns 1 without moving anything. Invalid records, a busy store
or a stale plan return 2. Concurrent runs take shared locks. Maintenance needs exclusive use.

Each move renames one complete directory to `.cache/native-verify-archive/` on the same
filesystem. This reduces the active history size but **does not free disk space**. After an
interruption, inspect both directories and preview again. Restore by original attempt path;
an existing destination is never replaced. Use `history "$attempt"` to verify the result.
The legacy Go store is outside this budget.

## Measure source test performance

Use two Linux x64 native compilers built for the same target. Use the same binary
twice for a control. From a registered source suite run:

```sh
env PATH='' "$work/verify" performance --baseline "$work/reference" \
  --compiler "$work/tetra" --pairs 4 --jobs 4 --cache
```

The coordinator copies both compilers into one private input tree. Each must produce
the same full inventory and resolved graph, checked against the registry and sources.
Preparation, evidence verification and publication are outside measured execution.
The plan records the verifier, compiler and input digests, machine, target, optimization
profile, selected keys and limits. Each timed process gets a 120-second deadline.

- `--pairs` accepts 3–10 pairs (default 4). Runs alternate reference-first and
  candidate-first. The last pair is the control rerun and counts in the distribution.
- `--jobs` is 1–4 (default 1). The two sides never run concurrently.
- `--candidate-units N` compares file mode against `--test-package` on the
  candidate only. Specify the expected number of nonempty candidate runners
  independently. Each trial must report the expected eligible runner count for
  its side. A mismatch makes the comparison incomplete. Use the same compiler
  on both sides to isolate grouping. Inventory and graph commands stay in file mode.
- `--candidate-schedule` enables
  [measured scheduling](../../tetra-compiler/README.md#measured-scheduling) on the candidate
  only. Use `--cache` and omit `--candidate-units`. The verifier
  requires a complete trace of up to 128 jobs at the default memory budget. Cold jobs
  must start in source order with no predictions. Each warm job must use the duration
  and peak memory recorded for its ID in that pair's cold trial. Both sides still
  execute the same selected cases. Use identical compilers to isolate scheduling.
- Without `--cache`, both sides run uncached. With it, each side in each pair starts
  with a new private runner cache. Repeat immediately in that cache. Cold means no
  runner hits, not a flushed OS page cache. Warm requires all selected runners to hit.
- `--prefix` selects names starting with a literal 1–128 byte prefix composed of ASCII
  letters, digits, spaces, hyphens and underscores. The coordinator selects expected
  keys independently. The compiler runs the corresponding anchored filter. Reports
  must contain exactly those cases with their original file indices.

For the 50-case benchmark, copy [the fixture](../../testdata/selfhost/performance)
to a fresh private directory and run the command there with `--prefix calendar`.
Use absolute tool paths. Repeat separately at jobs 1 and 4. To compare the five
file runners with three grouped runners, add `--candidate-units 3`. Five of 55 tests are
excluded. The first file waits 80 ms. Two packages share a calendar module and
fragment. For selections of exactly 50 out of more than 50 cases, each cache phase
reports whether **all** measured candidate invocations took less than two seconds.

Evidence lives in `.cache/native-performance/ATTEMPT/`. The plan, full inventory,
graph, dependencies, process status, stdout and stderr are bound by digest. Trial
numbers give execution order. The receipt groups samples by phase, pair and side.

| Counter | Scope |
| --- | --- |
| `elapsed_ns` | Observer clock around compiler spawn through output capture and reap. |
| `wall_ns` | Driver clock from discovery through file collection, before report formatting. |
| `discovery_ns` | Source enumeration and preselection. |
| `compile_ns`, `execute_ns` | Sums of worker preparation and case execution times. |
| `wait_ns` | Parent wait, overlapping worker time. Never sum these phases to infer wall time. |
| `first_failure_ns` | First failure diagnostic visible to the caller, absent on success. |
| `cpu_us` | User plus system CPU for the observer's reaped children. |
| `peak_rss_kib` | Largest child peak RSS, not the sum of concurrently resident pages. |
| `write_bytes` | Linux `wchar` delta including pipes and memory files, not physical disk I/O. |

For each metric use nearest-rank p50 and p95, observed ranges and the median paired
delta (candidate minus reference). Report an increase or decrease only when the two
ranges are disjoint and the gap exceeds the larger range width. Otherwise the trend
is unknown, except when all paired differences are zero. Noisy timing is not proof
of equivalence. Missing counters are null. Test failures invalidate timing claims.

Exit 0 means complete measurements without a detected elapsed-time slowdown. Exit 1
means a repeatable test failure or a detected slowdown. Changed outcomes, incomplete
cache observations or missing required counters return 2 and produce `incomplete.json`
instead of a receipt. Invalid profiles or damaged evidence stop publication. This is
a local diagnostic, not a release gate. Keep the raw failing samples and controls for
[triage](../../docs/testing/fuzz_property_stress.md#deterministic-rerun-evidence).

## Check an integer property

Write a standalone Tetra file with one `invariant(value: Int) -> Bool` function. Do not
include tests or benchmarks. The runner supplies the tests. For example:

```t4
func invariant(value: Int) -> Bool:
    return value < 7
```

```sh
env PATH='' "$work/verify" property --compiler "$work/tetra" --file sample.t4 \
  --seed 4 --cases 8 --bound 99
env PATH='' "$work/verify" property --compiler "$work/tetra" --replay "$attempt"
```

The first command fails at 99 and reduces the input to 7. Use the exact `attempt` path from
its JSON receipt for replay. The runner keeps `plan.json`, `predicate.t4`, the compiler and
every trial under `.cache/native-property/`. For a confirmed failure, `original/property.t4`
and `reduced/property.t4` are standalone tests. Each can also run with `tetra test`.

- `--cases` accepts 1–256 (default 32); `--bound` accepts 1–1,000,000,000 (default 1,000).
- `--seed` accepts a signed 64-bit decimal integer (default 1). JSON stores it as a string.
- `--index` runs one zero-based sample from the vector. `--jobs` accepts 1–4 (default 1).
- `--shrink-budget` allows 1–32 reduction probes (default 32), excluding confirmation.

Generator `tetra.int.sha256.v1` starts with 0, bound, negative bound, 1 and −1, truncated to
the requested count. It differs from Go's random stream after those samples. For each later
index, hash the ASCII text `tetra.int.sha256.v1:SEED:INDEX:RETRY` with SHA-256 using canonical
decimal numbers. Interpret the first four bytes as a big-endian unsigned integer. Reject the
incomplete final range of width `2 * bound + 1` before taking the remainder and subtracting
the bound. Retries start at 0 and stop before 64. Exhaustion cannot pass.

After confirming the first failing input, the runner probes toward zero and checks the
reduced example twice. This gives a local reduction, not a global minimum. Replay checks the
saved vector, predicate, compiler, trial files and receipt before rerunning the saved inputs
in fresh directories. A confirmed failure returns 1, including on replay. An inconsistent
outcome, bad input or damaged record returns 2 without a passing receipt. Dynamic external
state is not restored. These commands execute trusted code, not sandboxed code.

## Check typed properties

Add `--typed` for Unicode strings, integer slices, booleans, integers or nested local
structs. For example, save this predicate as `list.t4`:

```t4
func invariant(v: borrow []Int) -> Int:
    if v.len == 0:
        return -1
    if v[0] >= 7:
        return 8
    return 0
```

```sh
env PATH='' "$work/verify" property --compiler "$work/tetra" --typed --file list.t4 \
  --cases 3 --index 1 --bound 17 --max-length 4
env PATH='' "$work/verify" property --compiler "$work/tetra" --replay "$attempt"
```

This sample reduces `[17,17,17,17]` to `[7]`. An empty list violates the constraint.
Return −1 to reject a sample, 0 to pass or 1–63 to identify a failure. The reducer accepts
only the original failure class. For a single failure class, return `Bool` instead:
`true` passes and `false` means class 1. Generated tests return 32 plus the class for a
failure, or 96 for a rejected sample. A missing return marker, an unexpected status or
inconsistent answers invalidate the experiment.

Declare one parameter of type `Int`, `Bool`, `String`, `[]Int` or a local, non-generic
struct composed of these types and other such structs. Use `borrow` for strings, slices
and records with managed fields. The expanded type can have up to 32 nodes including
the root. These options apply only to `--typed`:

| Option | Default | Meaning |
| --- | --- | --- |
| `--bound full` | 1,000 | Use the full signed 32-bit domain instead of a symmetric bound. |
| `--max-depth` | 4 | 1–8 levels. A scalar has depth 1 and an integer slice has depth 2. |
| `--max-length` | 8 | 1–32 Unicode scalars per string or elements per slice. |
| `--max-bytes` | 1,024 | 1–4,096 bytes for the compact JSON value of one input. |
| `--attempts` | 4 | 1–8 draws per sample index, including the first draw. |

The first draws exercise empty values, boundaries and multibyte text. Later draws use
SHA-256 of `tetra.typed.sha256.v1:SEED:INDEX:DRAW:BLOCK`. All counters start at zero.
Read each block as eight big-endian unsigned 32-bit words and discard incomplete ranges
as in the integer generator. Rejected inputs only advance their own index. Changing
`--jobs` or selecting one index does not change that sample's stream.

The plan records the type and limits. Each trial directory retains `inputs.json`, the
generated test source, inventory, report and diagnostics. The generation log
(`generation.json`) records each draw's input digest and byte count, including size and
constraint rejections. If the generator cannot supply every requested sample, it returns
2 without publishing a receipt. The reducer removes whole Unicode scalars or contiguous
element ranges, simplifies individual numbers and resets fields or nested records.
The original and reduced examples remain separate. Use the same replay command for v1
and v2 receipts, without adding generator flags to the replay.

## Check test sensitivity to source changes

```sh
env PATH='' "$work/verify" mutate --compiler "$work/tetra" --file lib/value.t4 \
  --limit 10 --jobs 2
```

Use a registered suite and a production source under `examples`, `lib` or `packages`.
The candidate limit is 1–100 (default 10). An optional `--timeout-ms` sets the per-case
limit to 1–60,000 milliseconds. The default is the compiler's timeout.

Use a native compiler with `--test-mutations` and `--test-products`. The runner requires
two matching, passing baseline executions. The type checker supplies expression sites
from the actual test units. The runner checks these against the source bytes and
function or global declaration boundaries. Only a site present in a compiled unit is
eligible. It excludes tests, benchmarks, comments, quoted text, compiler helpers,
`.gen.t4` and `.gen.tetra` files and files starting with `// Code generated`.

In source order, change one boolean literal, scalar equality or numeric addition or
subtraction. For a compatible `Int` negation at an expression boundary, change `-x`
to `0 + x`. Do not change string concatenation or regroup adjacent operators. Recheck
each variant, including the new node and operand type in every affected unit, before
executing the full suite in a fresh copy. The runner never falls back to token scanning.

The plan in `.cache/native-mutation/ATTEMPT/plan.json` records half-open byte ranges,
node kinds, operand types, replacements and source hashes. The v2 receipt links each
grade to trials. A kill requires a repeated assertion failure in a changed compilation
unit. Two different edits producing the same ordered runner hashes and outcomes count
only once. A duplicate points to the earlier candidate's index. A match with the baseline
alone does not establish equivalence. A survivor, invalid variant, timeout, duplicate,
reviewed equivalent or zero kills keeps the experiment nonpassing. Infrastructure
errors and instability return 2.

To record a manual equivalence review, pass `--equivalents review.json`. Use a JSON
object with `schema` set to `tetra.verify.equivalents.v1`. Copy these seven fields from
the inspected plan: `file`, `source_sha256`, `sources_sha256`, `compiler_sha256`,
`registry_sha256`, `graph_sha256` and `products_sha256`. Add a nonempty `equivalents`
array. For each independently reviewed survivor, include:

- `index` and `variant_sha256` from the candidate;
- `products_sha256` from its receipt result;
- `reviewer` and `reason` explaining why the edit preserves behavior.

The coordinator retains the review and checks it against new executions. It rejects
stale, repeated or contradictory entries. The reviewer name is a local assertion;
this file provides neither authentication nor an automatic waiver.

Preserve all trial evidence. Each trial has its own input copy; the active history budget
does not cover experiments. Start with a small limit on large suites.
