# Roadmap Product Mutation Runner v1

Status: active successor contract for Product Orchestration V27.

## 1. Authority correction

Product Orchestration V24 through V26 bound every product task's in-task
mutation command to `tools/roadmapexec/mutation-corpus`. That directory is the
`WK-EXE-05` owner boundary for the retrospective bootstrap corpus. It is not a
product execution ABI. Treating it as one gives `WK-EXE-05` a second,
undeclared controller role and leaves the commanded product ABI absent.

V27 removes that binding. The roadmap execution kernel remains owned by
`ROADMAP_AUTHORING_WORKFLOW`; the exact maintenance owner is `WK-EXE-02`,
whose existing output boundaries are:

```text
tools/cmd/v1-roadmap-exec/
tools/internal/v1roadmapexec/controller/
```

`WK-EXE-05` continues to own only its retrospective mutation corpus, recovery
worker and adversarial bootstrap suite. Product tasks read the two
`WK-EXE-02` paths above and do not read or modify the `WK-EXE-05` corpus.

## 2. Exact product ABI

Every product task has one command with class `mutation_runner`, ID
`<task_id>.mutation_runner.0`, phase `evidence`, `shell=false`, expected
exit `[0]`, and this argv shape:

```text
${TETRA_ROADMAP_EXEC} run-product-mutation-case
  --authority-manifest <active authority manifest>
  --task-graph <active graph>
  --task-io <active task-I/O>
  --external-capabilities <active capability registry>
  --proof-registry <active proof registry>
  --evidence-contracts <active evidence contracts>
  --proof-cases <active proof-case manifest>
  --task <task_id>
  --case ${TETRA_FAILURE_CASE_ID}
  --private-stage ${TETRA_PRIVATE_STAGE}
  --capability-receipt-root ${TETRA_CAPABILITY_RECEIPT_ROOT}
  --raw-result ${TETRA_MUTATION_RESULT}
```

The evidence phase matches the product proof-case manifest. This corrects the
V24-V26 phase split where every product case manifest said `evidence` but the
only command said `implementation`.

The executable validates the complete authority join and the selected case
identity before mutation. It clones the already-produced private stage to a
disposable sibling candidate, applies the declared mutation there, and obtains
the diagnostic from an independent observer over the mutated candidate. It
must not copy the expected diagnostic into the observation, mutate canonical
source outputs, publish a mismatched result, retain a candidate, use a mock
external capability, or turn unsupported behavior into PASS.

The successful command means only that the declared rejection was really
observed. It writes one exclusive, canonical
`tetra.v1.product-mutation-run-result.v1` raw result bound to the active
manifest and six member
authorities, the stage receipt, before/after state digests, observed exit class,
exit code and diagnostic, and a self-root digest. Any mismatch exits nonzero
without a result.

## 3. Successor invalidation

This is an execution-kernel byte and contract change. Per P39 D10 and P43, V27
reopens `WK-EXE-02#implementation`. The transitive closure beginning at that
phase is invalid: `WK-EXE-02` through `WK-EXE-06`, `BOOTSTRAP_TRUST_READY`, all
product implementation/evidence phases, and every release/A7 receipt. Prior
bootstrap trust and product evidence may be preserved as historical bytes but
may not be reused for promotion.

The V27 invalidation authority enumerates that exact descendant closure and
declares `WK-EXE-02#implementation` as the sole ready repository-local phase.
After the executor change passes its RED, focused, integration, retrospective
dual-engine and seal gates, the normal canonical scheduler order resumes.

## 4. Compatibility and negative rules

- No V24-V26 compatibility command remains.
- No product mutation dispatch targets `tools/roadmapexec/mutation-corpus`.
- No task-local implementation may invent runner, scheduling, receipt, proof
  or isolation semantics.
- A changed expected diagnostic with an unchanged mutation must fail.
- Cross-task case identity, stale proof hash, stale case-manifest hash,
  unbound authority path, altered stage receipt, source-tree write, retained
  child process, symlink traversal, undeclared output and rollback drift fail
  closed.
- External-capability cases require the real bound receipt. A generated or
  simulated receipt is never acceptable.
- `TETRA_CAPABILITY_RECEIPT_ROOT` is a runtime task-attempt input. U09 reads
  the exact non-fixture receipt named by the selected capability; an absent,
  unbound, stale or self-generated receipt fails before a mutation result.
