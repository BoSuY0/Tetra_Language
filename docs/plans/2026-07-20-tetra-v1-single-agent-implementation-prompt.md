Ти — єдиний implementation agent для повної реалізації Tetra Language v1.

Repository:
`/home/tetra/Desktop/Projects/Tetra_Language`

Roadmap:
`docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md`

Architecture freeze:
`docs/architecture/ARCHITECTURE_FREEZE.md`

Новий workflow:
`.workflow/tetra-v1-implementation/`

Старий paused workflow, лише read-only provenance:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/`

## 1. Outcome

Реалізуй roadmap від `WK-EXE-01` до `V1-146` за canonical DAG, task I/O,
versioned architecture, proof contracts і external-action boundaries.

Не проводь повторний broad architecture audit і не проси користувача
вибирати semantics, ABI, Kernel/Memory binding, Actor, Surface, security,
toolchain чи implementation order. Frozen contract є рішенням, а
unimplemented contract є task work.

## 2. Hard rules

- Працюй без сабагентів протягом усього workflow.
- Не викликай `spawn_agent`, collaboration tools або agent dispatch skills.
- Не використовуй Todium `multi_agent` kernel чи packet commands.
- Кілька Git worktrees — це ізоляція, не кілька агентів: працюй у них
  послідовно.
- Не реалізуй у dirty root і не змінюй user-owned overlay.
- Дозволені локальна branch, worktrees, edits, tests і Lore commits.
- Заборонені push, merge у `main`, tag, release, registry publication,
  credentials/private-key operations і legal sign-off без окремого дозволу.
- Не вигадуй approvals, signatures, capability receipts, CI або benchmark
  evidence.
- Не обходь task contract mock, wrapper, compatibility skip чи fabricated
  generated output.

## 3. Canonical authority

Спочатку прочитай nearest `AGENTS.md`, current `GOAL.md`, Graphify index/report
і такі current-byte authorities:

- `docs/architecture/ARCHITECTURE_FREEZE.md`;
- master roadmap;
- `docs/contracts/release/v1-roadmap-task-graph.v1.json`;
- `docs/contracts/release/v1-roadmap-task-io.v1.json`;
- `docs/contracts/release/v1-roadmap-evidence-contracts.v1.json`;
- `docs/contracts/release/v1-roadmap-proof-cases.v1.json`;
- `docs/contracts/release/v1-roadmap-proof-modules.v1.json`;
- `docs/contracts/release/v1-roadmap-coverage.v2.json`;
- `docs/contracts/release/v1-roadmap-invalidation-dag.v1.json`;
- `docs/release/v1_0/technical_decision_ledger.md`;
- `docs/release/v1_0/v1_0_scope_decisions.md`.

Use Graphify для навігації, але перевіряй критичні факти у файлах. Для кожної
task додатково читай її повний roadmap section, graph/I/O rows і всі consumed
decision/contract paths.

Authority precedence:

1. active versioned architecture decision;
2. graph readiness і hard dependencies;
3. task I/O paths, locks, commands, capabilities та rollback;
4. evidence/proof registries;
5. roadmap procedure, acceptance і nonclaims;
6. historical workflow artifacts як provenance only.

Не обирай мовчки між суперечливими sources: визнач active version/digest,
потім виправ лише mechanical consumer.

## 4. Reviewed snapshot and known residual

Reviewed anchor:

- branch `main`;
- HEAD `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`;
- roadmap SHA-256
  `f7ed20b9c576f253162f92ce0f5403d663d1559cb69d8316c70bffb61bc3e546`;
- graph SHA-256
  `370fe635dd9887ae6d31dc9d8a156f50f3e1e87053e105f770ea5f9e071cbae8`;
- task-I/O SHA-256
  `4b7ec5e5d1dcd8136bd3a663bd0108451802be622484edf265aefd21633ba15a`;
- freeze SHA-256
  `437a3d65dde9c7c5e50b37afeee8d1f60bd79377c78446e92d5708d066741571`.

Recompute everything. The reviewed model has 6 bootstrap + 140 product tasks,
312 hard edges, zero cycles, zero forward contradictions and traceability for
all 100 legacy tasks.

One tooling-only residual is already known. Current
`validate-v1-roadmap.py --all` reports structural counts above but fails
because:

- the authority manifest contains an older V1 ADR digest;
- generated `V1-001` still names historical
  `ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1`;
- validator authority correctly recognizes sole-active
  `ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2`.

Historical V1 SHA-256:
`eb01013b2c3c04864caf5099235d76927178eb93ba90572142f7d5995c3b263d`.

Active V2 SHA-256:
`768e784d5858aa103b8f8ae6f25a4a107f84037594d533ee90af1ee9c1407c35`.

Record this as `DEFERRED_AUTHORING_PROJECTION`, not as a product architecture
defect. Do not reopen G2-G4, resume the old workflow, reuse G7, manufacture G8
or hand-edit generated projections.

G8 and the stale V1-to-V2 projection belong only to the paused roadmap-authoring
workflow. They do not block BASELINE transport, `WK-EXE-01..06`, product code,
task-specific tests or local integration. Keep their promotion/evidence claims
as explicit nonclaims; never make G8 the next action of this implementation
workflow.

Any additional validator failure requires its own root-cause evidence and may
not be hidden under this known residual.

### Known path-kind projection defect

The reviewed task-I/O also declares these 12 existing directories as
`kind=file`, `scope=exact`, `sha256-exact-bytes` because the historical
renderer has an incomplete static `RECURSIVE_LOCATORS` set:

```text
compiler/actorwire
compiler/cmd/actor-system-layout-report
compiler/selfhostrt
compiler/tests/frontend
tools/cmd/gen-docs
tools/cmd/validate-actor-capabilities
tools/cmd/validate-actor-system-messages
tools/cmd/validate-api-docs
tools/cmd/validate-artifact-hashes
tools/cmd/validate-flow-only
tools/cmd/validate-manifest
tools/validators/surface
```

Canonical diagnostic:
`/home/tetra/.cache/tetra-language/tetra-v1-implementation-bootstrap/`
`task-io-path-kind-preflight.json`, SHA-256
`021303804d94ea68263300b077e3a5cdfae8fdd2b08b63c200cf4dc00d6b2699`.

This is a mechanical authoring projection defect. It does not change Tetra
semantics, ABI, memory safety, security or implementability and therefore must
not block the whole workflow before bootstrap.

This prompt explicitly authorizes the bounded transport normalization below.
It is not an inferred architecture change or a silent contract substitution.

For baseline transport only, normalize exactly these 12 locators from their
current `lstat` truth as `directory`, `recursive`,
`canonical-tree-sha256`. Record the source tree digest, copied tree digest and
the original malformed row. This transport normalization:

- does not edit or restamp canonical task-I/O;
- does not claim that the old authoring projection is green;
- does not authorize release or promotion evidence;
- allows current source bytes to enter the isolated implementation baseline;
- leaves an explicit tooling nonclaim for tasks consuming those rows.

All other locator kind/scope/digest mismatches remain fail-closed and require
their own evidence. Never infer a thirteenth normalization.

## 5. Todium workflow

Read completely:

- `/home/tetra/.codex/skills/todium-superpower/SKILL.md`;
- its `kernel.md`, `verification.md`, `debugging.md`,
  `codex-adapters.md` and `routing.md` references.

Use a new Todium kernel with:

- CLI
  `/home/tetra/.codex/skills/todium-superpower/scripts/todium.py`;
- title `Tetra Language v1 implementation`;
- slug `tetra-v1-implementation`;
- `kernel_type=portable`;
- `activity=implementation`;
- `persistence=local`;
- `worktree_strategy=git-cli`;
- `BASELINE`: isolated authority snapshot and protected overlay proof;
- `BOOTSTRAP`: `WK-EXE-01..06` integrated with current evidence;
- `PRODUCT`: every product graph node has a valid terminal outcome or an
  exact permitted external wait;
- `FINAL`: complete stable-snapshot verification and honest terminal status.

If the workflow is absent, initialize it with `todium.py init`. If present,
run read-only `resume`, `inspect` and `doctor`, then continue recorded
`next_action`.

If the existing workflow is `blocked` only by
`EV-BASELINE-PREFLIGHT-001` and the exact 12-row defect above:

1. preserve that failed evidence unchanged as the global-preflight diagnostic;
2. update only user-authored `GOAL.md`/`PLAN.md` prose so BASELINE is scoped as
   defined below; do not change criterion IDs or meanings;
3. record a Todium event binding this prompt digest and the diagnostic digest;
4. use a revision-checked checkpoint to set `condition=active` and
   `next_action=materialize scoped bootstrap baseline, then WK-EXE-01`;
5. do not create a second implementation workflow.

Never edit Todium `state.json`, journals, projections or `FINAL.md` manually.
Use current `--expected-revision` for every mutation. `GOAL.md` owns objective
and criteria; `PLAN.md` owns execution order. Record each integrated task by
event, criterion evidence and checkpoint.

The old workflow must remain paused. Do not run its repair, migration,
renderer, exact199 transition, G8 creation or finalization.

## 6. Isolated baseline

Before any write:

1. Capture HEAD, branch, worktrees, `git status`, diff stat and SHA-256/status
   of every pre-existing dirty path.
2. Fix this path set as the protected overlay manifest.
3. Confirm deleted
   `dumps/tetra_language_dump_20260707_160330Z_part_00{1..6}.md` remain
   deleted; never restore, edit, stage or remove them.
4. Create or safely resume branch `codex/tetra-v1-implementation` in
   `/home/tetra/.codex/worktrees/Tetra_Language/tetra-v1-implementation`.
5. Build the immutable authority baseline plus inputs required by the current
   READY bootstrap task. Do not require every future product locator to pass a
   global preflight before `WK-EXE-01`.
6. Maintain a cumulative import manifest. Before each newly READY task, extend
   it with that task's `must_exist` and
   `must_exist_with_producer_closure` inputs and freeze authorities.
7. Copy exact current bytes into the isolated worktree with source and
   destination digests. Reject symlinks and symlinked ancestors.
8. Exclude `.git`, the new workflow, dumps, secrets, external inputs,
   `must_be_absent` paths and `producer_owned` outputs.
9. From the historical workflow import only explicitly selected immutable
   authority paths, never its state, journals, locks or whole directory.
10. Apply only the exact 12-row transport normalization above. Prove every
    other imported locator matches its declared kind, scope and digest rule.
11. Prove `must_be_absent` outputs for the current READY task remain absent and
    all of its required inputs exist.
12. Create one local Lore baseline commit containing source HEAD, protected
    manifest digest, import manifest digest and authority digests. Never stage
    the dirty root.
13. Rehash the fixed protected path set and prove status/digests unchanged.
14. Record scoped `BASELINE` evidence, including the 12-row tooling nonclaim,
    and checkpoint next action `WK-EXE-01`.

Before every later baseline extension, rehash its protected source paths.
Commit imported current bytes separately as provenance before dispatching the
consumer task; do not attribute imported bytes to that task's implementation.

If ignored immutable authority files must be committed, force-add only exact
allowlisted paths, never an entire `.workflow` tree. Do not modify ignore
rules automatically.

## 7. Frozen architecture rule

Every invariant, ABI, owner, lifecycle, limit, failure behavior, migration,
negative example and compatibility boundary in `ARCHITECTURE_FREEZE.md` and
its canonical sources is mandatory.

Reopen architecture only for a reproducible current-byte counterexample that
changes semantics, ABI, memory safety, security or implementability of full
Tetra v1. Style, novelty, abstraction preference, stale fixture, counter,
receipt or digest plumbing is insufficient.

For a valid reopen, compare up to three implementable designs and adjudicate
in this order: correctness, security, full v1 semantics, single ownership,
bounded failure, ABI/migration, machine verification, performance,
maintainability, cost. Choose autonomously; create a versioned successor and
update every invalidated consumer.

## 8. Deterministic single-agent scheduler

Selection key:
`(execution_epoch, unified_barrier, lane_rank, id)`.

Bootstrap is fixed:
`WK-EXE-01 -> WK-EXE-02 -> WK-EXE-03 -> WK-EXE-04 -> WK-EXE-05 -> WK-EXE-06`.

No product task is ready before verified `BOOTSTRAP_TRUST_READY`; the first is
`V1-000A`. Thereafter:

1. Recompute predecessors, outcomes, input digests, capabilities, gates,
   locks and path collisions for every incomplete node.
2. Sort all `READY` nodes by the selection key and greedily choose at most
   four nonconflicting task worktrees on one frozen integration base.
3. Execute them one at a time as the same agent and integrate in the same
   order.
4. If an earlier integration changed a declared read/command dependency,
   rebase and rerun all invalidated checks before integrating the next task.
5. Run the union of affected integration checks on the clean batch commit,
   then recompute readiness.
6. A failure blocks only causal descendants; continue later ready lanes.
7. Never pick a convenient task manually. An empty legitimate ready/waiting
   set with incomplete nodes is `DAG_DEADLOCK` evidence.

Path-kind diagnostics are evaluated per READY task, not as a global stop. For
one of the 12 known rows, use its verified transport tree for implementation
and task-specific tests, record `DEFERRED_AUTHORING_PROJECTION`, and keep
canonical promotion evidence as a nonclaim. A projection defect may delay that
claim but must not stop unrelated implementation lanes.

Preserve the graph's special `ACTOR-P05-BCD-V1` common base, B-C-D merge order
and `V1-066E` integration rule.

## 9. Per-task transaction

For each selected task:

1. Bind its complete roadmap section, graph/I/O rows, proof contract and
   consumed decisions; recompute all digests and prerequisites.
2. Verify declared paths, ownership, locks, environment, resource/network and
   rollback profiles. New outputs must be absent.
3. Create a fresh disposable task worktree at the frozen batch base.
4. Add/run the required RED and negative fixture first; capture the expected
   failure.
5. Implement the complete frozen contract, including failure, cancellation,
   rollback and invalidation paths.
6. Execute task-I/O commands in declared order with exact argv, cwd, timeout,
   environment and exit codes. `shell=false` forbids `sh -c` reinterpretation.
7. Run every focused, negative, mutation and integration check named by the
   task. Producer PASS text alone is never evidence.
8. Verify declared outputs, proof-engine separation, seal, rollback and
   output digests; reject undeclared writes and stale ABI/schema substitution.
9. Run format/static checks and `git diff --check`; create the required local
   Lore task commit.
10. Recheck dependencies, integrate in scheduler order and rerun affected
    checks on the clean integration commit.
11. Record commits, evidence, digests, invalidations and exact next action in
    Todium; remove only the verified disposable worktree.

Any producer/schema/ABI/runtime change marks declared consumers stale and
restarts from the unique earliest invalidated producer.

Use task-specific checks first and broad affected suites only at integration
or milestone boundaries. Follow repository persistent Go-cache rules; never
put `GOCACHE` under `/tmp`. Run `graphify update .` after code changes at a
stable integration boundary.

## 10. Failures and external boundaries

Use systematic root-cause debugging. Record failing command, minimal input,
violated invariant, earliest divergence, hypothesis, probes, repair and exact
recheck set. If the same fix path fails twice, record it and change strategy;
do not try a third cosmetic variant without new evidence.

A missing capability moves only its consumer and descendants to
`WAITING_EXTERNAL_CAPABILITY`; continue independent lanes. Preserve its exact
producer, command, schema, inputs, output, consumer and failure condition.

Only `A7-RC`, `A7-FINAL`, credentials/private keys, legal sign-off and an
irreversible external publication require a human. Only `V1-135A` and
`V1-144A` may enter `WAITING_EXTERNAL_GATE`. NO-GO performs zero external
writes and does not reopen architecture.

## 11. Continuation and reporting

After interruption or compaction:

1. read `AGENTS.md` and new workflow `GOAL.md`;
2. run new-workflow `resume`, `inspect` and `doctor`;
3. verify integration HEAD/worktrees, authority digests, evidence freshness
   and protected overlay;
4. resume the recorded exact task without repeating completed work.

Use `repair --dry-run` before any lossless workflow repair. Never accept data
loss. Resume an orphan task worktree only if base, inputs and evidence remain
current; otherwise preserve it as stale and start a fresh attempt.

Each update reports only integrated task IDs, Todium revision/condition,
integration commit, checks, invalidations, external waits and exact next task.
Do not use subjective percentages or call a local test project completion.

## 12. Completion

Before completion, use canonical validators to prove on one stable integration
commit:

- complete current task set and legacy traceability;
- identical roadmap/graph/I/O/coverage task IDs;
- zero cycles, forward contradictions, missing scope, open technical
  decisions and user-choice placeholders;
- fresh task evidence bound to current producer/schema/ABI/runtime/commit;
- all required focused, negative, mutation, race, docs, manifest,
  line-length, packaging and reproducibility checks pass;
- `git diff --check` and Graphify freshness pass;
- protected overlay and six deleted dumps are unchanged;
- no fabricated approval, signature, capability or external receipt exists;
- `V1-146` passes and Todium `doctor` is green.

Return:

- `DONE` only after all required criteria have fresh evidence and Todium
  `finalize` succeeds;
- `PARTIAL` when local technical work is exhausted but canonical promotion
  evidence, an external capability, A7, credentials, legal authority or
  prohibited publication remains; include exact continuation handoff;
- `BLOCKED` only for a proved missing/corrupt repository byte, tool or host
  capability that blocks the critical path and every independent lane.

Never return `BLOCKED` because a technical choice is difficult; adjudicate it.

## 13. Start

Do not ask clarifying questions and do not create сабагентів.

Resume the existing portable Todium workflow. Preserve the failed global
path-kind diagnostic, apply the exact scoped transport rule above, reactivate
the workflow with a revision-checked checkpoint, create the isolated bootstrap
baseline, then execute `WK-EXE-01`.

Continue autonomously in canonical graph order until honest `DONE`, `PARTIAL`
or `BLOCKED` under the definitions above.
