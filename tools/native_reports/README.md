# Native repository report checks

The Linux x64 reader checks existing reports without running the compiler
or any project command. It does not execute the examples. Use a verified
native compiler and a fresh private directory. From the repository root:

```sh
"$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/tetra"
PATH='' "$compiler" smoke --list --target linux-x64 --format=json >"$work/linux.json"
PATH='' "$work/tetra" validate-smoke-list --report "$work/linux.json" \
    --examples-root examples --format=json
PATH='' "$compiler" smoke --list --target linux-x64 --format=toon >"$work/linux.toon"
PATH='' "$work/tetra" validate-smoke-list --report "$work/linux.toon" \
    --examples-root examples --format=toon
```

The reader accepts explicit JSON or TOON and defaults to automatic detection.
It checks required native, build-only, WASI and web names independently of
the producer. It checks uniqueness, case counts, exit codes, debug flags,
target groups, diagnostics and exclusions. With `--examples-root`, every
discovered Tetra example must be assigned or excluded. Symbolic links are
not traversed. Use a dedicated examples tree. Without a root, only the
report is checked. As in the reference, coverage is one-way: an entry in
the report does not establish that its source exists or has approved bytes.

## Differential fixture

Use the accepted CLI to capture `linux.json` and `linux.toon` as above and
`web.json` and `wasi.json` with targets `wasm32-web` and `wasm32-wasi`.
Keep the captures in a separate directory. The fixture pins all four files.
Do not replace the pins from a candidate. Run once beside each validator
named `./tetra`, in separate fresh directories. The native validator does
not need the reference validator. Pass absolute paths for `work` and `frozen`.

```sh
"$compiler" build -I tetra-compiler -I . testdata/selfhost/native_smoke_list.t4 \
    -o "$work/controls"
"$compiler" build -I tetra-compiler -I . testdata/selfhost/native_toon_report.t4 \
    -o "$work/limits"
PATH='' "$work/limits"
cd "$work"
PATH='' ./controls "$frozen" >verdicts.tsv
```

Expect six accepts and 29 refusals. Compare the verdicts and the raw
arguments, inputs, stdout and stderr in `evidence/`. The reader has shorter
diagnostics for malformed TOON and wrong JSON types. It rejects ambiguous
case variants of field names. The reference may bind both to one field.

The report decoder has a 1 MiB TOON input envelope, 16,385 lines and
columns, 32,768 nodes and 65,536 text spans. Its capacity failures are
distinct from TOON parse errors. The fuzz decoder retains its 16 KiB limit.
The JSON reader permits 64 MiB input with at most 2,097,152 tokens and a
32 MiB string pool. These are local bounds, not full reference admission.
Keep the existing CI command pending review.

## Check compiler CLI reports

Use `validate-doctor`, `validate-formats` or `validate-features` with
`--report PATH`. Each accepts JSON or TOON. For feature documentation checks,
run from the checkout or one of its subdirectories. For a single diagnostic,
use `validate-diagnostic --diagnostic PATH`. Filter by `--severity LEVEL`
(default `error`), `--code CODE`, `--contains TEXT` and `--require-position`.
The reader exits silently with 0 on success, 1 for a rejected report or 2
for incorrect usage.

For a live comparison, set `compiler` to an absolute path. Use two fresh
private directories under the checkout, with absolute paths `work` and
`checks`. Build from the checkout root:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/cli_gate.t4 -o "$work/gate"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_cli_reports.t4 \
    -o "$checks/test"
cp "$compiler" "$work/compiler"
cp "$work/reader" "$checks/reader"
cd "$work"
PATH='' ./gate >calls.tsv 2>gate.err
cd "$checks"
PATH='' ./test "$work/evidence" >verdicts.tsv 2>controls.err
```

Expect 24 calls, including two unsupported targets and four source errors.
The separate controls require ten accepts and 44 refusals. To compare with
the reference, use fresh directories, identical executables except for the
reader, and the original absolute evidence path for both control runs.
Compare the TSV files and the arguments and streams in `evidence/` and
`controls/`. Report differences in error text separately.

This covers part of the CI report checks. The reader limits integer values
to its native range. It requires canonical field names for format roles,
rejects links and refuses ambiguous or empty options such as `--severity=`.
The reference permits that flag to disable the severity comparison.

## Check a standalone test report

Use `validate-test-report --report FILE` for JSON or TOON output from a
complete, unfiltered `tetra test` run. Exit 0 means that the report is
consistent. A consistent report can contain failed tests. This command
checks file order, contiguous per-file indices, unique names and generated
functions, outcomes, counts and signed 64-bit millisecond durations. It
checks both file and report sums and rejects overflow.

This mode has no independent source inventory. Never use it to prove that
the intended selection ran. It refuses source options. For a sealed source
comparison, use [the coordinator](../native_verify/README.md).

Build as for the CLI comparison, using new directories. From `work`, run:

```sh
PATH='' ./gate test-reports >calls.tsv 2>gate.err
cd "$checks"
PATH='' ./test "$work/evidence" test-reports >verdicts.tsv 2>controls.err
```

The gate runs the CI sample in both report formats and checks each report.
Keep both reports. Use these same files, including their durations, for
both readers. The controls require six accepts and 25 refusals. They test
failed test details, per-file name reuse, wrong totals in TOON, missing
fields, index gaps, ordering, maximum duration and overflow.

## Check smoke results

Use `smoke-report-to-checklist --validate-only --report FILE` with
optional `--format=auto|json|toon`. This command checks report structure,
not the success of a CI job. It accepts consistent failures and legacy
reports with no counts, as the reference does. It refuses partial counts.
It never writes a checklist. Keep the old editing command for that use.

For the live gate, use a private directory under the source checkout.
The compiler needs its source tree, including examples. Set `compiler`
to a verified native binary. Use fresh absolute paths for both directories.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/cli_gate.t4 -o "$work/gate"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_cli_reports.t4 \
    -o "$checks/test"
cp "$compiler" "$work/compiler"
cp cli/internal/cmd/smoke.list "$work/"
cp "$work/reader" "$checks/"
cd "$work"
PATH='' ./gate smoke >calls.tsv 2>gate.err
cd "$checks"
PATH='' ./test "$work/evidence" smoke >verdicts.tsv 2>controls.err
```

Expect 12 calls: four compiler runs and two checks per run, one for JSON
and one for TOON. The gate checks the actual ordered names, sources and exit
codes against a separately pinned catalog. It requires all 70 Linux
programs to build, then all 70 to run with island debugging. Only the
overflow case supplies live trap evidence. It checks both WebAssembly
build profiles, including unsupported cases. It verifies product paths
and header bytes and records SHA-256 for each module. This does not
execute or fully validate WebAssembly bytecode.

The controls expect 14 accepts and 47 refusals. Run the same controls in
another directory with the reference as `./reader` and exactly the same
captured bytes. Preserve both stdout and stderr; compare verdicts, inputs
and arguments before reviewing differences in diagnostics.

## Check the targets report

The Linux x64 reader accepts `validate-targets --report FILE` for JSON
or TOON. Install [manifest-policy.json](manifest-policy.json) beside it.
For the live check use `gate targets`. It replaces the reference's implicit
Git lookup and Go invocation with two explicit calls to `./compiler`.
The reader never starts a compiler. The compiler probes the kernel and
optional web and WASI runners. A missing runner must have a valid reason.

Use a verified compiler and two new private directories, `work` (including
an empty `.cache` for probe scratch) and `checks`. Use absolute paths.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/cli_gate.t4 -o "$work/gate"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_cli_reports.t4 \
    -o "$checks/test"
cp "$compiler" "$work/compiler"
cp tools/native_reports/manifest-policy.json "$work/"
cp "$work/reader" "$work/manifest-policy.json" "$checks/"
cd "$work"
PATH='' ./gate targets >calls.tsv 2>gate.err
cd "$checks"
PATH='' ./test "$work/evidence" targets >verdicts.tsv 2>controls.err
```

Expect four live calls, then 17 accepts and 68 refusals. For comparison,
repeat only the controls beside the reference executable as `./reader`
on the same retained reports. Compare input and argument bytes, verdicts
and stdout. Inspect the error messages separately.

The report checks all 12 platform identities, their listing order,
execution modes, Linux promotion artifacts, syscall registers, memory
claims and UI evidence. The CLI contract checks the types of optional
widths, not their exact values. Artifact lists permit extras. The release
manifest has different rules. Acceptance alone does not prove that the
named artifacts exist or that a different target host passed its tests.

## Validate a release manifest

Install [manifest-policy.json](manifest-policy.json) beside the reader.
The reader checks the policy digest before using any rules. Missing or
changed policy, or incorrect arguments, give exit 2. A malformed or
inconsistent manifest gives exit 1. Success gives exit 0 with no output.
From the checkout root, using a fresh private directory:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
cp tools/native_reports/manifest-policy.json "$work/"
PATH='' "$work/reader" validate-manifest --manifest docs/generated/manifest.json
PATH='' "$work/reader" validate-manifest --manifest "$frozen/manifest.toon" --format=toon
```

The default format is `auto`. Use `--format=json` to force JSON. The
validator checks the version, format order if present, supported and
build-only target sequences, memory evidence, builtin safety, runtime
symbols and feature claims. Unlike `validate-features`, manifest validation
checks documentation references without reading a checkout. Unlike
`validate-formats`, it accepts older manifests without a format registry.
The 512-byte fuzz campaign does not substitute for this command.

The policy is release data. The feature statuses, phrases, documents,
memory qualifiers and runtime symbol sets come from the independent
[reference checks](../internal/repocmd/validate-manifest/main.go). The
target order comes from the [release registry](../../compiler/target/target.go).
Only the properties compared there are pinned to the independently verified
manifest. Two long fields (`unsupported_reason` and `runner_probe_command`)
use the SHA-256 of their decoded UTF-8 bytes. Review a changed contract
before updating these data or their digest. Do not derive either from
the manifest being checked.

Use the [fixture writer](manifest_fixture.t4) to reproduce both files
without Go. Set `frozen` to a new absolute directory path. The writer
checks the canonical JSON input, restores the declaration order and checks
the resulting TOON against the [two independent digests](manifest_pins.t4)
before creating a directory. The generic converter preserves input order
instead. It cannot reproduce the original structured output byte for byte.
This is fixture recovery, not generation of a new compiler registry.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/manifest_fixture.t4 \
    -o "$work/fixture"
PATH='' "$work/fixture" docs/generated/manifest.json "$frozen"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_cli_reports.t4 \
    -o "$work/test"
cd "$work"
PATH='' ./test "$frozen" manifest >verdicts.tsv 2>controls.err
```

Expect nine accepts and 62 refusals. For differential controls, run the
same test executable in a separate directory with the reference command
as `./reader`. Compare all input and argument bytes,
statuses and stdout. Inspect stderr differences separately. These checks
do not generate release metadata or establish the runtime capabilities
of a target host.

## Generate the builtin inventory

[The generator](manifest_builtins.t4) writes the canonical JSON array to
stdout. It uses [public declarations](builtins.parts/declarations.t4) and
the compiler's [atomic order rules](../../tetra-compiler/ir/atomic.t4).
No manifest is read during generation. Use a fresh, private `work`
directory and the absolute path to the frozen fixture directory:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/manifest_builtins.t4 \
    -o "$work/reader"
PATH='' "$work/reader" >"$work/builtins.json"
PATH='' "$work/reader" --check "$frozen/manifest.json"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_cli_reports.t4 \
    -o "$work/test"
cd "$work"
PATH='' ./test "$frozen" builtins >verdicts.tsv 2>controls.err
```

Expect two accepts and 13 refusals. The check compares the exact bytes of
the `builtins` array in strict JSON. It does not check other sections or
replace `validate-manifest`. For a registry change, review the signature,
effects, alias and safety rule against the language and compiler before
updating declarations. Never use the emitted array to update expectations.

## Generate and verify a release manifest

[The generator](gen_manifest.t4) takes the feature and file format catalogs
in that order. It checks the compiler pins and joins prose fragments.
It uses the Tetra compiler's version, target order, layouts and capability
tables, the builtin inventory above and the release ABI declarations.
The x86 and x32 descriptions record historical release checks. They do
not describe this host. No target executes during generation.

The default and `--format=json` write canonical JSON to stdout.
`--format=toon` writes TOON to stdout. For `--format=both`, supply a
**new directory** as the last argument. Use the output only on exit 0.
The tool never overwrites the checked-in release manifest. It does not
implement the legacy command's `-o` path handling.

Run from the checkout root. Set `compiler` to the absolute path to the
self-hosted Tetra compiler and `work` to a fresh private directory.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/gen_manifest.t4 \
    -o "$work/gen"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/manifest_builtins.t4 \
    -o "$work/inventory"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/manifest_fixture.t4 \
    -o "$work/fixture"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/cli_gate.t4 -o "$work/gate"
cp tools/native_reports/manifest-policy.json "$work/"
cp compiler/driver/feature_catalog.json "$work/features"
cp compiler/frontend/formats/catalog.json "$work/formats"
cd "$work"
PATH='' ./gate manifest >calls.tsv 2>gate.err
```

The gate captures 15 calls with an empty child environment. It checks
stdout against the independent release digests, validates both generated
files and recovers the pair from JSON. It refuses two edited catalogs,
an unknown format, a missing or reused destination and an unrelated
recovery input. Keep `calls.tsv`, `gate.err`, `evidence/`, `pair/` and
`recovered/`. The generator receives neither the baseline nor the policy.
For a generation-only run in another directory:

```sh
PATH='' ./gen features formats --format=both new-release
```

## Audit nested captures

For a **private, quiescent** copy of a Linux full capture, use:

```sh
PATH='' "$work/reader" audit-nested "$report/shadow-capture" "$state_sha256" \
    "$plan" "$plan_sha256" "$contract" "$contract_sha256"
```

Supply the SHA-256 of the exact `shadow-capture/plan.json` bytes retained
independently at capture setup. This differs from the `plan_sha256` field,
which identifies the original plan. Do not derive the trusted pin from
the directory under inspection. The reader never runs recorded commands
or opens the recorded process descriptors.

Keep the original v3 plan and approved contract with their own independent
pins. Supply all four trailing arguments to bind both files. The reader
checks the exact bytes, candidate, tree, attempt, 38 ordered step IDs,
dispositions, result modes, target and artifact names. The embedded inventory
must match the original including unresolved entries. Only whitespace
outside strings may differ. This form refuses unsupported families.
Omitting all four arguments performs only a state and child audit. That
form checks the full step list but cannot verify the independent contract.

The audit recomputes both family revisions from their ordered inputs,
environment and required children. It checks the two families emitted
by the nested observation writer:

- Nine Linux suite reports must have passing results, matching targets,
  zero exits and a matching suites-only confirmation. The reader binds the
  validator arguments to ten distinct snapshots with one owner, including
  the targets metadata. It checks the retained bytes against the digests.
- Four cgo refusals need the exact package, test, environment and paired
  run/pass events. Only the group invocation may report a command exit.

Exit 0 means the two sets of records are consistent. Exit 1 means the
audit failed. Exit 2 indicates incorrect argument count. The audit does
not establish the approved Git tree, generate the full plan, validate
the authenticity of the producer, or authorize any skip. It does not
cover other inventory families, replace protected capture, or issue a
full test verdict. Use the existing consumer for those obligations.

To exercise the reader with synthetic records, use a new private directory:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_nested.t4 \
    -o "$work/controls"
cd "$work"
PATH='' ./controls >verdicts.tsv 2>controls.err
```

Expect one complete subset and 29 refusals. Each row records the directory,
exit and supplied state pin. The fixture preserves all inputs and both
streams. It lists all 38 steps but supplies synthetic child observations
only for the two families. It never executes those steps. Cases that change
the original plan or contract retain their own copies under the case directory.

For a differential run, use a separate fresh directory with the same
`reader` and `controls`. Put the historical static Go repository tool
there as `reference`. The [fixture](../../testdata/selfhost/native_nested.parts/contract.t4)
pins its digest.
Run `PATH='' ./controls --compare >verdicts.tsv 2>controls.err` there.
The extra command reads the same capture via `compare-nested` and uses
the separately retained `plan-v3.json` and `contract.json`. The wrong-pin
control changes each reader's own input pin. Keep each `reference.json`
and `reference.err`. Compare the 13 ordered child identities and outcomes,
not the command exits: the historical consumer returns 2 even with all
13 local passes. Neither reader establishes a full or protected pass.

## Convert local JSON to TOON

Build the standalone converter with the native compiler. Use the file
options below or omit either option to use stdin or stdout respectively.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/json_to_toon.t4 \
    -o "$work/converter"
PATH='' "$work/converter" --in "$report/summary.json" --out "$report/summary.toon"
```

The converter preserves object order and appends one LF. It rejects duplicate
keys, more than 1 MiB of input, more than 8,192 values, nesting beyond 256
or a number over 16,384 bytes. Conversion finishes before output creation.
New directories and files are private. Replacement requires a regular,
single-link, non-executable file with owner write permission and no special
mode bits. Use a private report tree. The accepted converter remains in CI.

To reproduce, use a new `work` with a sibling directory `ci`. Copy the literal
JSON from the test-all section of `scripts/ci/toon-format-check.sh`:

```sh
sed -n '151,186p' scripts/ci/toon-format-check.sh >"$work/../ci/summary.json"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_conversion.t4 \
    -o "$work/controls"
cd "$work"
PATH='' ./converter <../ci/summary.json >ci.stdout 2>ci.stderr
PATH='' ./controls --bounds >verdicts.tsv 2>controls.err
```

The controls pin the CI input and its independently encoded TOON. In a
second fresh directory, repeat with the reference built from
`./tools/cmd/json-to-toon` as `converter`. Omit `--bounds` for the reference:
the last four cases exercise native limits only. Compare the first eight
verdicts, `ci.stdout`, `summary.toon`, `ordered.stdout` and the final
`nested/report/summary.toon`. The first three commands under test succeed;
five reject invalid inputs or paths. Compare diagnostic wording separately.

## Check a local test-all summary

Build this tool as `reader` using the command below. For a local report:

```sh
PATH='' "$work/reader" validate-test-all-summary --summary "$report/summary.json" \
    --report-dir "$report" --format=json
```

For TOON use `summary.toon` and `--format=toon`. Omit both optional flags
to detect the format and use the summary's parent directory. Exit 0 with
empty output means a valid report, **including a valid failed run**.
Exit 1 rejects the report. Argument errors exit 2.

Each row needs a unique name and a regular log directly under `logs/`
with its two-digit ordinal. The reader refuses nested log paths and links
at the log directory or file, even where the reference follows them.
A failed run may stop early. A local quick pass needs the package test or
compile step, diagnostic shape and host smoke steps. Full and stabilization
passes require the exact step set, canonical repository test command and
six smoke reports. Only local validation allows a Linux build report to
reuse the host run when the raw JSON values match, ignoring outer whitespace.
Do not use this check to grant execution credit.

## Check test-all shadow evidence

Use the same reader with an independently retained plan, observation and
quiescent report directory. For a contract-bound v2 full plan, supply the
independent lowercase SHA-256 of the original approved contract:

```sh
PATH='' "$work/reader" validate-test-all-summary \
    --summary "$report/summary.json" --report-dir "$report" \
    --shadow-plan "$plan" --shadow-observation "$observation" \
    --shadow-contract-sha256 "$contract_sha256"
```

For a v1 quick, full or stabilization plan, omit the contract argument.
The reader requires the complete profile, even in quick mode. Use
`summary.toon` for a TOON report. The optional `--format` must match the
filename or be `auto`. The observation binds the plan bytes and the
candidate, tree, attempt, mode and profile. The reader checks the summary,
every log and each required smoke artifact against the observation.
A runtime smoke report cannot replace a separate build report.

- Exit 0 and `SHADOW PASS` mean the supplied evidence agrees.
- Exit 1 preserves a retained required failure or the first required
  failure in the bound summary, even if later artifacts are missing.
- Exit 2 indicates incorrect arguments or incomplete evidence.

With `--shadow-failure-json`, a pass emits no text. An observed failure
writes `tetra.test-all.shadow-failure.v1` to stdout. The diagnostic retains
the first required step and exit. It binds the summary, log and relevant
smoke report separately. If evidence conflicts with the retained failure,
the affected reference stays unavailable. The diagnostic never includes
the recorded command as a reproduction. An incomplete attempt cannot
supply a failure diagnostic without an established required failure.

This comparison is offline. It does not authenticate the collector,
accept a v3 plan or establish actual execution. Keep the existing reader
for those routes. The native shadow reader
uses the JSON and TOON bounds above, checks canonical timestamps and
requires exact schema key spelling.

To reproduce the comparison, set `contract` to the unchanged
`contract.json` from the nested controls above. Use a new private directory
for each reader. Run from the checkout root:

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_reports/main.t4 -o "$work/reader"
PATH='' "$compiler" build -I tetra-compiler -I . testdata/selfhost/native_shadow.t4 \
    -o "$work/controls"
cp scripts/ci/test-tiers.json "$work/tiers.json"
cp "$contract" "$work/contract.json"
cd "$work"
PATH='' ./controls tiers.json contract.json >verdicts.tsv 2>controls.err
```

In the comparison directory use the same controls and data. Replace the
reader with the pinned static repository tool named `reference`. Append
`--reference` after `contract.json` on the last command. Compare the
verdicts, argument files, inputs and output streams. The fixture checks
the specific refusal reason for each reader. Expect five synthetic passes,
ten required failures and 24 incomplete results. The 35 additional
`local-` trials expect nine valid reports, 22 rejected reports and four
incomplete shadow requests. The fixture executes no commands from the summary.
