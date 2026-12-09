# External CI Review: full-platform-ui-runtime at 0c5ddf8

## Summary

Exact-SHA external CI split the result into one closed target-host item and one
separate fan-in blocker.

- Branch: `stabilize/memory-core-v2-rc`
- Exact HEAD: `0c5ddf8d1c3f8a8a9b7eca30178e0743d9fff9f6`
- Workflow run: <https://github.com/BoSuY0/Tetra_Language/actions/runs/28681838158>
- Windows target-host job: `85066731927`, success
- macOS target-host job: success
- Fan-in job: `full-platform-ui-runtime-gate-linux`, `85066891452`, failure
- Release approval: unchanged, `false`
- Release security review: unchanged, `pending_final_rc`
- P77: not started

## D-005 closure evidence

D-005 can move to `closed_external_ci_target_host_green`.

- Run id: `28681838158`
- Job id: `85066731927`
- Artifact name:
  `tetra-full-platform-ui-runtime-0c5ddf8d1c3f8a8a9b7eca30178e0743d9fff9f6-windows-x64`
- Artifact id: `8074283591`
- Artifact digest:
  `sha256:95576e9ff36479625c1802b255db5ce9ca2e31dc22c25d5c3d013305356c7ec8`
- Exact SHA:
  `0c5ddf8d1c3f8a8a9b7eca30178e0743d9fff9f6`
- Report path:
  `reports/stabilization/memory-core-v2-rc/external-ci/28681838158/`
  `windows-x64/windows-ui-runtime.json`
- Report fields:
  `schema=tetra.ui.platform-runtime.v1`, `status=pass`,
  `version=v0.4.0`, `target=windows-x64`, `host=windows-x64`

Validation command:

```sh
go run ./tools/cmd/repo validate-windows-ui-runtime \
  --report \
    reports/stabilization/memory-core-v2-rc/external-ci/28681838158/windows-x64/\
windows-ui-runtime.json \
  --expected-git-head 0c5ddf8d1c3f8a8a9b7eca30178e0743d9fff9f6 \
  --expected-version "$(go run ./cli/cmd/tetra version)"
```

Validation result:
`reports/stabilization/memory-core-v2-rc/external-ci/28681838158/`
`windows-x64-validation.exit-code` = `0`.

This closes only the Windows target-host external-CI requirement. It does not
make the full-platform fan-in green.

## Fan-in failure

The full-platform fan-in failed separately:

- Failing job: `full-platform-ui-runtime-gate-linux`
- Failing job id: `85066891452`
- Failing step: `Full-platform UI runtime gate`
- Step command:
  `bash scripts/release/full_platform/ui-runtime-gate.sh`
  `--report-dir reports/full-platform-ui-runtime`
- First failing gate subcommand:
  `go test ./compiler/... ./cli/... ./tools/... -count=1`
- Gate report:
  `status=fail`, `failed_steps=["baseline-tests:1"]`

First visible failure:

```text
--- FAIL: TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun (0.03s)
    compiler_suite_test.go:2725: build:
    /tmp/TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAn150089962/001/
    main.tetra:11:5:
    flow fixed point did not converge
--- FAIL: TestMicroserviceExamplesAndBugLedger (0.47s)
    compiler_suite_test.go:6877: build:
    /home/runner/work/Tetra_Language/Tetra_Language/examples/services/microservices/parallel/task_core/
    parallel_task_pool_service.tetra:17:5:
    flow fixed point did not converge
```

## D-006 signature

The fan-in failure does not match D-006. D-006 is the required test-name
membership issue in `scripts/ci/test-all.sh` / `tools/scriptstest/test_all`,
with `missing required ... test` output caused by a pipefail/SIGPIPE-sensitive
membership pipeline. Run 28681838158 instead fails first in
`tetra_language/compiler` with flow fixed-point convergence errors.

D-006 therefore remains open because the exact-SHA fan-in is not green, not
because this run reproduced the D-006 membership bug.

## D-007 candidate

Create D-007 candidate:

- Title:
  `Full-platform fan-in baseline compiler flow fixed point does not converge`
- Package:
  `tetra_language/compiler`
- First failing test:
  `TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun`
- Source fixture:
  generated inline Tetra source in `compiler/driver/compiler_suite_test.go:2704`
- Secondary fixture:
  `examples/services/microservices/parallel/task_core/parallel_task_pool_service.tetra:17`
- Classification:
  `pre_existing_on_base`
- Owner:
  compiler / flow-semantics owner

Local HEAD focused command:

```sh
go test -buildvcs=false ./compiler \
  -run \
    "^(TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun|"\
"TestMicroserviceExamplesAndBugLedger)$" \
  -count=1 -v
```

Result:
`reports/stabilization/memory-core-v2-rc/external-ci/28681838158/`
`local-focused-compiler-flow.exit-code` = `1`.

Temporary base comparison worktree used during triage:
`/home/tetra/Desktop/Projects/Tetra_Language-memory-core-v2-rc-base-2a395b2c`

The worktree was removed after the comparison logs were captured.

Base SHA:
`2a395b2c2221b6069cbd15c9892055d9dda30e40`

Same focused command on base:
`reports/stabilization/memory-core-v2-rc/external-ci/28681838158/`
`base-focused-compiler-flow.exit-code` = `1`.

The first failing test reproduces on base with the same
`flow fixed point did not converge` diagnostic, so the fan-in failure is not a
regression introduced by `0c5ddf8d1c3f8a8a9b7eca30178e0743d9fff9f6`.

## RC decision

- D-005: closed as `closed_external_ci_target_host_green`.
- D-006: remains open / `resolved_pending_external_ci`; exact-SHA fan-in is
  not green.
- D-007: candidate open high; blocks full-platform fan-in green.
- Open high remains greater than zero.
- Do not rerun final-pre-RC gate from this packet.
- Do not mark release approved.
- Keep `release_security_review_status=pending_final_rc`.
