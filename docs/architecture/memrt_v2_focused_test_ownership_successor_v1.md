# memrt v2 focused-test ownership successor v1

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v52.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v53.json`.

## Reproduced defect

The exact V52 `V1-023A.tdd.1` command exits zero while both selected packages
report `[no tests to run]`. No test matching `MemoryRuntimeV2|Stale.*Memrt`
exists in either package, and V52 grants V1-023A only recursive read access to
those package trees. The gate therefore proves neither provider order nor
stale memrt object rejection.

## Successor decision

V53 assigns exactly two new test files to V1-023A:

- `compiler/internal/format/tobj/memory_runtime_v2_contract_test.go`;
- `compiler/internal/callabi/memory_runtime_v2_contract_test.go`.

The paths are implementation outputs of the existing V1-023A implementation
producer. No production file ownership changes. The focused command remains
byte-for-byte unchanged, so its selected tests must now exercise the intended
downstream contract surfaces.

V53 refreshes every versioned selector and recomputes the complete task,
proof, evidence-dispatch, catalog, registry, generation and manifest digest
closure. It invalidates exactly the transitive closure from
`V1-023A#implementation`, retains all completed predecessor implementations,
and keeps `V1-023A#implementation` as the sole repository-local ready phase.

No V52 artifact is edited or restamped. No compatibility test, production
ownership expansion, stale receipt, simulated capability or evidence
promotion is added.
