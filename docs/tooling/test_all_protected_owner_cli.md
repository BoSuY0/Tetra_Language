# Opt-in protected owner comparison

On Linux, an authorized owner can run a trusted build of the existing validator:

```sh
validate-test-all-summary compare-protected --policy-root /protected/policy --policy-sha256 <approved-sha256>
```

The SHA-256 must come through an independent protected channel and match the exact
raw `policy.json` bytes. Do not get the pin, approved configuration, verifier, or
trusted root from the candidate or from the evidence delivery. This command
checks the binding to the supplied policy; it cannot establish that the policy
or the operator is authorized. The operator must provide the trusted binary,
private candidate-insulated storage and process, offline execution, and trust
root selection and rotation. The command does not create that isolation.

## Policy and files

Supply a private, owner-controlled policy directory containing these exact files:

- `policy.json`, schema `tetra.test-all.protected-owner-policy.v1`.
- `current-plan.json`, `current-contract.json`, `candidate-plan.json`, and
  `candidate-contract.json`: unchanged approved plan and contract bytes.
- `gh` and `trusted_root.jsonl`: exact independently pinned SWO-62
  GitHub CLI v2.102.1 and trusted root bytes.

The top-level policy has `schema`, `verifier`, `current` and `candidate`.
`verifier` contains `executable_sha256`, `trusted_root_sha256` and
`scratch_root`. Each named arm provides:

- `owner_root`: Absolute canonical path of the separately scoped evidence owner directory.
- `identity`: All [protected witness identity fields][identity-fields], including the exact
  repository, run, job, attempt, tested commit, tree, base, observer revision,
  target, profile, mode, and plan, contract, and environment pins.
- `projection`: The approved v3.v2 projection: `kind` and exactly the applicable
  `head_sha` and `merge_sha`.
- `start_ms`, `cutoff_ms`: Approved observation window in Unix milliseconds.
- `observer`: `source_repository_uri`, `source_ref`, `source_sha`, `source_workflow_uri`,
  `source_workflow_sha`, `signer_workflow_uri`, `signer_workflow_sha`.
- `custodian`: The same source and workflow fields for the separately pinned custody
  authority, plus `repository_id`, `run_id`, `run_attempt`, `start_ms`, and `cutoff_ms`
  for its attestation. SWO-300 requires a different signing repository from the observer's.
- `scope`: `approved_commit`, `approved_tree`, `complete`, and `units`, the independently
  reviewed per-unit policy array. Each object contains `id`, `input_sha256`,
  `invocation_sha256`, `applicability_sha256`, and, when applicable, `family_id` and
  `exception_sha256`.

[identity-fields]: ../../tools/internal/repocmd/validate-test-all-summary/protected_wire.go

The policy, scratch, current owner, and candidate owner directories must be
disjoint, canonical absolute directories of mode 0700 owned by the invoking
user. Under each owner root, the pinned attempt directory holds the original
`plan.json`, `final-index.json`, content-addressed originals and these four
delivery files:

| Name | Retained bytes |
| --- | --- |
| `witness.json` | The protected observer's existing v3.v2 witness. |
| `bundle.json` | The standard attestation bundle for that witness. |
| `custody.json` | The existing independent SWO-300 job custody statement. |
| `custody.bundle.json` | The standard attestation bundle for that custody statement. |

A name or filesystem permission never substitutes for the signature or custody
checks. Witness and custody inputs are bounded and the original index and
artifacts are read through the existing protected reader. The offline verifier
only stages its input copies in the separately scoped scratch directory.

## Output

The command emits one JSON observation with schema
`tetra.test-all.protected-owner-comparison.v1` and the exact matched policy
SHA-256 when available. Exit 1 means a verified failure; exit 2 means the
observation is incomplete or the command could not produce it. There is no
passing admission exit for this v1 owner input. A fixture result or matched
policy digest grants no publishing permission and does not change CI defaults.

Pass proof here is limited to the existing validator for approved wrapper
smoke reports. Other wrapper logs have no command-level semantic validator and
remain gaps. Nested originals and exception-condition evidence are unavailable
in the v1 index. An independently verified nonzero terminal can remain FAIL
even if its artifact or the peer's evidence is unavailable; diagnostic-only
failures contribute no paired outcomes or timing.
