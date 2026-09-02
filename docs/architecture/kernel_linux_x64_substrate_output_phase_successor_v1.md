# Kernel linux-x64 substrate output-phase successor v1

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v48.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v49.json`.

## Reproduced defect

The V48 `V1-041S.implementation_producer.0` command declares
`docs/contracts/runtime/kernel-linux-x64-substrate.v1.json` as one of its
outputs, but the matching writable task-I/O and local-output-catalog rows make
the file available only in the evidence phase. The live product controller
therefore rejects the sole ready phase before staging with
`implementation output edge ... lacks a task-owned writable path`.

The path is a normative substrate contract authored together with the startup,
clone3, shadow-context and thread-start implementation. It is not the generated
runtime evidence envelope at
`reports/v1_0/kernel/kernel-linux-x64-substrate.json`.

## Successor decision

V49 changes only the normative contract row from evidence availability and
consumption to implementation availability and consumption in task-I/O and
from evidence to implementation in the local output catalog. Ownership stays
with `V1-041S`; the implementation producer edge stays unchanged. The runtime
report and its producer remain evidence-only.

V49 refreshes every versioned proof selector and recomputes the complete
task-semantic, proof, evidence-dispatch, catalog, registry, generation and
manifest digest closure. It invalidates exactly the transitive closure from
`V1-041S#implementation`, retains completed predecessor implementations, and
keeps `V1-041S#implementation` as the sole repository-local ready phase.

No V48 artifact is edited or restamped. No compatibility producer, substitute
contract, stale receipt, simulated capability or evidence promotion is added.
