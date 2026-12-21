# Installed Verify Native trial on Linux x64

This is a private M08 comparison. It does not replace the installed compiler,
the bootstrap package or the repository's [Verify script](../../scripts/ci/verify).
The trusted directory must stay unchanged for the entire invocation. Use
Linux procfs, glibc and the x64 loader. The trial driver also needs bwrap
with unprivileged namespaces. Do not use the trial for untrusted inputs.

## Build

Use a fresh private directory for `work`. Set `release` to the recovered
release from a verified [bootstrap proof](../native_bootstrap/README.md).
Check its two binary hashes against [pair.t4](pair.t4) and the reviewed
[profile](../native_bootstrap/linux-x64.json). Do not learn these pins from
an installation that you are trying to verify.

```sh
cp "$release/tetra" "$work/compiler"
cp "$release/verify" "$work/coordinator"
PATH='' "$work/compiler" build -I tetra-compiler -I . tools/native_launch/main.t4 -o "$work/tetra"
cp "$work/tetra" "$work/t"
cp "$work/tetra" "$work/verify"
PATH='' "$work/compiler" build -I tetra-compiler -I . tools/native_launch/check.t4 -o "$work/check"
PATH='' "$work/compiler" build -I tetra-compiler -I . tools/native_preflight/main.t4 -o "$work/dev"
PATH='' "$work/compiler" build -I tetra-compiler -I . testdata/selfhost/native_history.t4 \
    -o "$work/workflow"
```

The same launcher uses its real executable name, not the submitted argv[0].
It checks the compiler before dispatch and the coordinator for verification.
It executes the measured descriptor in place. There is no waiting launcher
process and no bootstrap or fallback. Ordinary compiler commands keep their
arguments and inherited environment. The coordinator still owns all options,
work selection, stores and exit codes. The supported trial routes are:

```sh
PATH='' "$work/tetra" verify native run --jobs 2
PATH='' "$work/t" verify native history
PATH='' "$work/verify" native history
```

Use a separate disposable project for those examples. A run needs a source
registry. The six actions are run, history, repro, bisect, mutate and property.
The launcher supplies the absolute sibling compiler path except for history.
An explicit compiler must have exactly that path. Do not use this launcher
for general Verify. No test convenience aliases are enabled. General Verify
stays at its existing entry point. The launcher supports command lines below
16 KiB including the inserted arguments and NUL terminators.

## Compare the routes

Supply independently recorded SHA-256 values for the trial launcher and
workflow harness. Use the SHA-256 of the approved compiler for `pin`.

```sh
PATH='' "$work/dev" routes "$launcher_sha" "$workflow_sha" "$work/compiler" "$pin" "$work/trial"
PATH='' "$work/check" "$work/trial" "$work/dev" "$manifest_sha"
```

Record the SHA-256 of `trial/evidence.sha256` at completion for `manifest_sha`.
Keep the driver at the original path. The checker is read-only. It does not
infer trust from a hash stored beside a mutable report.

The driver creates new namespaces and writable directories for 11 controls
and four complete [workflows](../../testdata/selfhost/native_history.parts/workflow.t4).
Only the controlled installation, loader, libc, procfs, devices, scratch and
the required fixture driver are visible. The missing-sibling control puts
a real coordinator in both the working directory and the PATH directory.
Missing or mismatched tools must give status 2 and installation guidance.
Both standalone test calls must run their one case. Invalid options must
leave no verification store.

The direct, long, short and compatibility names each exercise 13 commands
on the same inputs. Two calls bypass the launcher: read history without
changing it and reproduce the failure with a new attempt. The final control
damages only the private initial image. Its replay must refuse with status 2.
In each `commands` directory keep the NUL-delimited argv and environment,
working directory, source hashes, monotonic start time, both raw streams
and terminal row. Its columns are end time in ns, timeout in ms, capture
status, wait status, signal and exit code.

The readback compares the four routes against the original fixture identities,
including each of the 32 retained source reports. The two named fixtures
below must fail even though their aggregate counts look correct.

```sh
PATH='' "$work/check" failed-report tools/native_launch/fixtures/omitted.json
PATH='' "$work/check" failed-report tools/native_launch/fixtures/reversed.json
```

An authentic failing full report from command 5 must pass that inspection.
This validates the observation, not the underlying program. For the separate
rollback comparison with Go use [the matched pair procedure](../../docs/testing/native_w01.md).
Never use a real history store for either comparison.

## Compare the sealed source suite

Set `proof` to the parent of the approved bootstrap `suite/` directory.
Use the same compiler and launcher pins. The proof must contain the reviewed
`baseline.json`, `suite.inputs` and source image for this exact profile.

```sh
PATH='' "$work/dev" route-suite "$launcher_sha" "$proof" "$work/compiler" "$pin" "$work/suite1"
```

Each launch receives only one clean work directory, read-only source roots,
a registry, the pair and, where needed, one launcher name. A changed copy
of the registry omits S048. The command must identify its source file and
refuse without a report or receipt. The remaining calls use all 48 entries:
direct source gate, long name, alias, compatibility name and direct gate again.
The gate emits a report; each installed run emits its receipt. The driver
checks stdout byte for byte against the corresponding retained file. It
also verifies the compiler, source manifest, registry, graph, dependencies,
inventory, receipt profile, file groups and ordered test identities and results.
Keep the entire destination with its `evidence.sha256`. These are independent
stores. This is a rollback to direct Tetra dispatch, not a CI configuration change.

## Compare retained source stages without running the tools

Use the [source-only trials](../native_preflight/README.md#source-only-ci-comparisons).
Keep each evidence manifest's independently recorded SHA-256 and the corresponding
driver at its original path. Pass the reference, native and timed trials in order:

```sh
PATH='' "$work/check" source-ci \
    "$work/reference-ci" "$reference_driver" "$reference_manifest_sha" \
    "$work/native-ci" "$native_driver" "$native_manifest_sha" \
    "$work/timed" "$timed_driver" "$timed_manifest_sha"
```

The checker reads the three manifests and their 165 named files. It needs
neither the reference executable nor Go. It verifies the shared compiler,
profile, input, registry and facility pins, the native coordinator, terminal
statuses and both omission diagnostics. The Linux gate must bind its raw
timing stream and report to the same v4 receipt. The original drivers check case
identities against the registry. This additional reader checks files, passes,
duration sums and exact agreement across all nine reports, including the Linux
timing trial. It compares the three 47-result controls separately. It replaces
only the checked duration values with zero before hashing. Timing data stays in
the raw reports. A report with a missing case must not replace a full report.
This comparison preserves the two different refusal statuses; it does not
approve that difference or authorize a switch.
