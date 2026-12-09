# Fuzz, Property, And Stress Suite

This is the short release-candidate robustness suite. It is intentionally small
enough for normal CI while leaving long fuzzing to nightly/release-candidate
runs.

## Normal Suite

```sh
go test ./compiler/... ./cli/... ./tools/... -run 'Fuzz|Property|Stress' -count=1
```

Coverage:

- lexer/parser seed fuzzing in `compiler/frontend/syntax`
- formatter idempotence fuzzing in `compiler/tests/fuzz`
- parser/checker/lowerer/IR verifier pipeline fuzzing in `compiler/tests/fuzz`
- linker object fuzzing in `compiler/link/linker/linkcore`
- HTTP request-line parsing fuzzing in `compiler/runtime/httprt`
- JSON string escaping fuzzing in `compiler/runtime/jsonrt`
- strict RFC 8259 preflight and typed decoding in `internal/strictjson`
- `ParseValueView` differential semantics in `compiler/runtime/jsonrt`
- TOON v3.3 decoding and ordered JSON parsing in `internal/toon`
- PostgreSQL wire-frame parsing fuzzing in `compiler/runtime/pgrt`
- manifest parser fuzz and negative property checks in `tools/internal/repocmd/validate-manifest`
- Eco capsule parser fuzzing in `cli/cmd/tetra`
- bounded actor/task stress examples in `compiler`

Memory Production Core v1 has a narrower oracle-backed Tier 1 smoke:

```sh
GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-mpc15-short go run ./tools/cmd/repo memory-fuzz-short \
  --tier=1 --report-dir reports/memory-fuzz-short/mpc15
go run ./tools/cmd/repo validate-memory-fuzz-oracle --report \
  reports/memory-fuzz-short/mpc15/memory-fuzz-oracle.json
```

That report uses `tetra.memory-fuzz.oracle.v1` and classifies checker reject
expected, runtime trap expected, compiled output equals interpreter/reference
expected, compiler crash is bug, miscompile is bug, unsafe_unknown optimized as
safe is bug, and report validation failure is bug.

`MEM-FUZZ-012` uses the same oracle schema as deterministic release evidence
for the v0-v11 Memory Ideal chain:

```sh
GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-v12-fuzz-oracle go run \
  ./tools/internal/repocmd/memory-fuzz-short --tier=1 --report-dir reports/memory-fuzz-short/v12
GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-v12-fuzz-validate go run \
  ./tools/internal/repocmd/validate-memory-fuzz-oracle --report \
  reports/memory-fuzz-short/v12/memory-fuzz-oracle.json
```

The v12 report must include `MEM-FUZZ-001` through `MEM-FUZZ-005`, deterministic
slice coverage rows for `v0` through `v11`, required compiler-crash and
miscompile reducer/reproducer artifact kinds, blocking cases for unsafe
promotion, missing bounds proof id, trusted storage under escape, and report
validation failure, plus Tier 2/Tier 3 seed, triage, minimized-repro, and
release-classification policy rows.

## Nightly Fuzz Commands

Run the one-command wrapper for agent and CI reproducibility:

```sh
bash scripts/dev/fuzz-nightly.sh --out-dir reports/fuzz-nightly
bash scripts/dev/fuzz-nightly.sh --short --out-dir reports/fuzz-nightly-smoke
```

The wrapper writes one log per surface under `logs/`, records `summary.md`,
creates `unstable-seeds.md`, and uses Go's package-local crasher archive path:
`<package>/testdata/fuzz/<FuzzName>/`.

The wrapper executes each fuzz command through fixed argv entries, not a
shell-assembled command string. Treat `--fuzztime` as untrusted input: it is
passed only as the literal `-fuzztime=<duration>` argument, and printable command
summaries are evidence strings, not shell input.

## Triage Protocol

Every crash, hang, timeout, or flaky seed must be triaged before a release
candidate can use the fuzz run as evidence:

- copy stable Go fuzz crashers from `<package>/testdata/fuzz/<FuzzName>/` into
  the smallest deterministic regression test that fails without fuzz mode;
- record unstable or non-deterministic seeds in `unstable-seeds.md` with package,
  fuzz target, seed/crasher path, owner, status, and next command;
- rerun the exact package with `go test <package> -run '^$' -fuzz=<FuzzName>
  -fuzztime=<duration>` to confirm the seed still reproduces before filing a
  release blocker;
- when a normal test flakes outside fuzz mode, rerun only the failing package
  with `go test <package> -run '<ExactTestName>' -count=3` before broad reruns;
- when the exact rerun passes all three attempts, keep the issue open as
  `flaky-unreproduced` with the original log path, rerun command, owner, and
  next observation window;
- when any exact rerun fails, reduce the failure to a deterministic regression
  test or mark the release candidate blocked with the failing command and log;
- mark a release candidate blocked if an unstable seed lacks either a
  deterministic regression test or an explicit owner and rerun command.

The underlying package commands are run one at a time so crashers are attributed
to the right surface:

```sh
go test ./compiler/frontend/syntax -run '^$' -fuzz=FuzzLexer -fuzztime=10m
go test ./compiler/frontend/syntax -run '^$' -fuzz=FuzzParser -fuzztime=10m
go test ./compiler/tests/fuzz -run '^$' -fuzz=FuzzFormatSourceIdempotent -fuzztime=10m
go test ./compiler/tests/fuzz -run '^$' -fuzz=FuzzLoweringPipelineVerifiesIR -fuzztime=10m
go test ./compiler/link/linker/linkcore -run '^$' -fuzz=. -fuzztime=10m
go test ./compiler/link/linker/linkcore -run '^$' -fuzz=FuzzLinkX64ObjectsDoesNotPanic \
  -fuzztime=10m
go test ./compiler/runtime/httprt -run '^$' -fuzz=FuzzHTTPParseRequest -fuzztime=10m
go test ./compiler/runtime/jsonrt -run '^$' -fuzz=FuzzAppendStringProducesValidJSON -fuzztime=10m
go test ./internal/strictjson -run '^$' -fuzz=FuzzStrictJSONValidate -fuzztime=10m -parallel=1
go test ./compiler/runtime/jsonrt -run '^$' -fuzz=FuzzParseValueView -fuzztime=10m -parallel=1
go test ./internal/toon -run '^$' -fuzz=FuzzConvertTOONToJSON -fuzztime=10m -parallel=1
go test ./internal/toon -run '^$' -fuzz=FuzzOrderedJSONParser -fuzztime=10m -parallel=1
go test ./compiler/runtime/pgrt -run '^$' -fuzz=FuzzReadFrameDoesNotPanic -fuzztime=10m
go test ./tools/internal/repocmd/validate-manifest -run '^$' -fuzz=. -fuzztime=10m
go test ./cli/cmd/tetra -run '^$' -fuzz=FuzzParseCapsuleDoesNotPanic -fuzztime=10m
```

Crashers must be committed as deterministic regression tests before a release
candidate is promoted.

## JSON/TOON Assurance Profiles

The focused assurance runner is shared by local verification, pull requests,
nightly GitHub Actions, and release tags:

```sh
bash scripts/ci/json-toon-assurance.sh --profile pr --out-dir reports/json-toon-pr
bash scripts/ci/json-toon-assurance.sh --profile nightly --out-dir reports/json-toon-nightly
bash scripts/ci/json-toon-assurance.sh --profile release --out-dir reports/json-toon-release
```

The profiles use `2s`, `5m`, and `30s` per required fuzz target respectively.
Each run writes exact commands and logs plus a validated `report.json` bound to
the current Git commit. A report containing a failed, skipped, duplicated, or
missing target is retained for diagnostics but is not valid release evidence.

## Short Verification

```sh
bash scripts/dev/fuzz-nightly.sh --short --fuzztime 2s --out-dir reports/fuzz-nightly-smoke
```

For short verification, review `reports/fuzz-nightly-smoke/unstable-seeds.md`
even when all commands pass. An empty table means no unstable seeds were
observed in that run; it is not reusable evidence for a later branch state.

## Deterministic Rerun Evidence

Every fuzz, property, stress, or flaky-test triage note must include:

```text
original_command:
original_log:
package:
test_or_fuzz_target:
seed_or_case:
exact_rerun_command:
exact_rerun_result:
deterministic_regression_test:
owner:
status:
```

The `exact_rerun_result` field must state `failed reproducibly`, `passed 3/3
exact reruns`, or `blocked before rerun` with the blocking reason. Do not close a
release-candidate robustness row with only a broad suite rerun.
