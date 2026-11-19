# Linux full test-all contract planning

The opt-in `verify plan-full` command builds an expected contract for
`separate.test-all-full` on Linux x64. It reads named Git objects, not the
working tree, and starts no tests. A successful plan is not a test verdict.
It does not change any existing gate, CI workflow, runner, or release rule.

Choose an approved commit independently of the candidate and run the verifier
and summary checker from trusted builds. Retain the approved contract,
expected plan, and observation outside the candidate's writable workspace:

```sh
verify plan-full --approved "$approved_sha" --print-contract >expected-contract.json
contract_sha=$(sha256sum expected-contract.json | cut -d ' ' -f1)
verify plan-full --approved "$approved_sha" --head "$candidate_sha" \
  --attempt "$attempt_id" >expected-plan.json
```

Abort on a nonzero exit; do not use the output file from a rejected invocation.
An unchanged test ID does not authorize a different fixture, oracle,
discovery rule, or adapter. Review meaningful revisions separately and select
the new approved commit explicitly. Do not copy the approved SHA from candidate
output. Full IDs are required, so mutable branch names are not accepted.

The versioned contract uses `scripts/ci/test-tiers.json` for the profile and
approved dispositions, validates its script pins against Git objects, and
checks the existing full step IDs against the approved wrapper. It pins the
selected Go test sources, example and test fixture inputs, runner and validator
sources, and workspace module files by Git path, file mode, and object ID.
The native pending entries must match the canonical Go gate. The 249 verify
skip rules in the initial input are retained as verify policy, not treated as
passes in test-all. The two compatibility-optional report checks still owe
their existing terminal steps.

The v2 plan binds the candidate commit and tree, profile, Linux host platform,
exact wrapper step IDs, contract digest, and attempt ID. Supply it to the
existing SWO-41 checker along with its independently retained observation:

```sh
validate-test-all-summary --summary "$report_dir/summary.json" \
  --shadow-plan expected-plan.json --shadow-contract-sha256 "$contract_sha" \
  --shadow-observation retained-observation.json
```

The observation must bind the exact bytes emitted in `expected-plan.json`. A
legacy plan cannot satisfy an explicitly pinned contract. Existing v1 callers
can continue using the legacy check without the contract flag. The same
required failure precedence and artifact checks apply. In particular the host
smoke needs runtime evidence, while the five cross-target smoke steps owe
build evidence for their named targets.

## Scope

This slice checks the 38 wrapper obligations and the six existing smoke
report modes. The Go source inventory is a conservative Git-source check, not
an independent `go list` or subtest inventory. Nested Go, rejection, and
smoke-case terminal rosters are not checked individually by this planner.
Their existing runners and validators still own those checks. Selected
fixture and implementation pins are not an exhaustive dependency closure.

Quick, stabilization, the merge and cold verify profiles, the canonical
standalone CI job, the platform UI/runtime matrix, nightly, and release are
outside v2. They retain their existing entrypoints and checks. A profile needs
its own independently approved inputs and evidence boundaries before it can
use this contract. A digest binds bytes, not the identity or authority of
whoever selected the commits, built the verifier, or observed execution.
