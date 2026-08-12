# Memory domain proof-registry identity successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v56.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v57.json`.

## Reproduced defect

V56 correctly bounds the registry consumed by `V1-023I.domain_validator.0`,
but gives that scoped registry the global
`tetra.v1.roadmap.proof-case-manifest.v56` identity. The frozen V1-000 domain
decoder accepts only `tetra.v1.roadmap.proof-cases.v*`. The exact command exits
23 with `TASK_DOMAIN_RULE_REJECTED: proof case registry identity is invalid`
before it evaluates the task row.

## Successor decision

V57 gives only the scoped domain registry the
`tetra.v1.roadmap.proof-cases.v57` identity required by the frozen decoder. The
complete mutation registry keeps the distinct
`tetra.v1.roadmap.proof-case-manifest.v57` identity. The scoped registry must
still contain exactly the V1-023I row from the complete registry.

V57 refreshes every versioned selector and dependent task, proof, evidence,
registry, generation and manifest digest. It invalidates exactly the
descendants of `V1-023I#evidence`. All verified implementations remain
reusable. V56 evidence does not.

No decoder is weakened. No mutation case is scoped away. No compatibility
fallback, evidence restamp, simulated validation, hidden provider, publication
or partial aggregate is added.
