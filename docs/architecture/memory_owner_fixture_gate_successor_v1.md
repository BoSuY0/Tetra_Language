# Memory owner-fixture gate authority successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v54.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v55.json`.

## Reproduced defect

V54 requires `V1-023I.integration.0` to call the Memory Core v2 gate with the
exact `compiler/tests/fixtures/memory_owner_return_v1.tetra` fixture. The gate
rejects `--fixture` as an unknown option before any test executes. V54 also
binds that gate read-only, so V1-023I cannot repair the required integration
path under its active task-I/O contract.

## Successor decision

V55 assigns the existing gate and one exact RED/negative Go test to
`V1-023I#implementation`. The gate must validate the exact fixture path, build
it with MemoryRuntimeV2, execute it against the linked eighteen-symbol
provider, preserve raw stdout, stderr and exit status, and reject missing or
substituted fixture input. Accepting or ignoring the option is not proof.

V55 refreshes every versioned selector and dependent proof, evidence, catalog,
registry, generation and manifest digest. It invalidates exactly the
descendants of `V1-023I#implementation`. Completed predecessor implementation
receipts remain reusable. Product evidence descendants do not.

No compatibility fallback, hidden provider, simulated execution, stale report
restamp, Kernel activation or early evidence promotion is added.
