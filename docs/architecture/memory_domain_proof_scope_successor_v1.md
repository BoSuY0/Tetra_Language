# Memory domain proof-scope authority successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v55.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v56.json`.

## Reproduced defect

V55 binds `V1-023I.domain_validator.0` to the complete 58,181,088-byte
product proof-case registry. The frozen V1-000 validator applies the default
16,777,216-byte canonical JSON ceiling before it selects the V1-023I row. The
exact command therefore exits 23 with `TASK_DOMAIN_RULE_REJECTED` before any
domain claim is evaluated.

The complete registry is valid mutation authority and remains required by
`V1-023I.mutation_runner.0`. Changing the frozen V1-000 validator would
invalidate every consumer of that shared product tool.

## Successor decision

V56 adds one authority-generated proof-case registry that contains exactly the
active V1-023I manifest. It binds only `V1-023I.domain_validator.0` to that
bounded registry. The mutation runner remains bound to the complete V56
registry. The scoped row must be byte-equivalent as JSON data to the V1-023I
row in the complete registry, including task semantic hash, proof contract
case count, manifest root, selectors and all expanded cases.

V56 refreshes every versioned selector and dependent task, proof, evidence,
catalog, registry, generation and manifest digest. It invalidates exactly the
descendants of `V1-023I#evidence`. The verified V1-023I implementation and all
predecessor implementation receipts remain reusable. V55 evidence does not.

No validator limit is weakened. No proof case is omitted from mutation
execution. No compatibility fallback, evidence restamp, simulated validation,
hidden provider, publication, Kernel activation or partial aggregate is added.
