# P42 — Workflow execution-kernel preflight

Status: `REVIEW_COMPLETE`

Reviewer agent: `/root/workflow_kernel_preflight`

Integration authority: `/root`, using the reviewer's structured final memo.
This file is a finding record, not a human signature or approval.

## Reviewed snapshot

| Source | SHA-256 |
| --- | --- |
| P39 adjudication | `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa` |
| renderer | `c5d1abbcbda3ccb0233acac5219afecc7f4eb743dc6e966549dfdcbc9d12fa8b` |
| validator | `a4d58de15d4601764b5e126c3a7f0ab76daf5cea822538869a8c24f104a00243` |
| editable graph | `1f3986943e130aa127150b835a063531fe6b98a5c195cd371b3e4bbc76629d41` |
| renderer tests | `a8c5111aba6967673782d4124106cede8435cf2e932ca3b4a64a6c07da068333` |
| canonical graph | `efef09d47dcf012decd6e5b7c07c74a7c27c17e542c0f286a9a1df64935678ee` |
| authority manifest | `ffd4f40cb2fd20e0b8426c4b2ea1c118ef88f9da10c1b184b954e6f99cd02b2d` |

The snapshot predates the direct 120-task editable-graph migration and P40/P41.

## P0 findings and disposition

### P42-01 — Plan-authority self-reference

P39 hashes outputs 01–13 into the plan authority while output 03 embeds that
same digest. Direct final-byte hashing is circular.

Disposition: `ACCEPTED`, closed by
`decisions/P40-plan-authority-cycle-v1.md`. Only the top-level derived field in
output 03 is projected out; output 14 remains excluded.

### P42-02 — Undefined full-range JSON unsigned-64 ABI

P39 combines RFC 8785 with unsigned-64 generation, round, size and monotonic
fields but did not specify a cross-language-safe JSON representation.

Disposition: `ACCEPTED`, closed by
`decisions/P41-jcs-uint64-encoding-v1.md`. JCS uses canonical checked decimal
strings; binary framing remains `u64be`.

### P42-03 — Prior-generation recursion

`renderer_source_inventory_sha256` must exclude all fourteen generated outputs,
not only the pointer. Otherwise a new generation depends on prior generated
bytes.

Disposition: `ACCEPTED`. The renderer input inventory must exclude the complete
ordered output set plus transaction control objects.

### P42-04 — Registry-derived value contamination

Output 01 is safe only when its schema is closed and contains static IDs rather
than plan, generation, content-root, pointer or runtime-receipt values.

Disposition: `ACCEPTED`. Output 01 is the only authority-set locator and has no
derived plan field.

### P42-05 — Journal/context reverse edge

The valid order is outputs, journal core, context, report, then envelope. Any
output that embeds a context, report or envelope digest recreates a cycle.

Disposition: `ACCEPTED`. All output schemas forbid reverse control digests.

## Required bootstrap lane

The exact ordered packets are:

1. `WK-EXE-01`: schemas, models, canonical framing and plan-root projection.
2. `WK-EXE-02`: controller, Git bundle/import, scheduler, runner and recovery.
3. `WK-EXE-03`: capture producer, independent engines and generic seal.
4. `WK-EXE-04`: descriptor broker, semantic proxy and revocation.
5. `WK-EXE-05`: mutation, crash, process and isolation suites.
6. `WK-EXE-06`: capsule, provenance, trust bundle and freeze receipt.

Engine A and Engine B may be developed in parallel after `WK-EXE-01` but their
packet acceptance consumes the integrated `WK-EXE-02` interface.

## Exact implementation roots

```text
tools/cmd/v1-roadmap-exec/
tools/internal/v1roadmapexec/
tools/roadmapexec/engine-b/
tools/roadmapexec/capsule/
tools/scriptstest/release_v10/roadmap_execution_kernel_test.py
docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json
docs/contracts/release/v1-roadmap-bootstrap-trust-bundle.v1.schema.json
docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json
```

Generated verification root:

```text
.workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/
```

## Fourteen-output authoring transaction

The transaction order is fixed:

1. authority registry;
2. proof modules;
3. invalidation DAG;
4. external capabilities;
5. canonical task graph;
6. workflow task I/O;
7. canonical task I/O;
8. evidence contracts;
9. workflow coverage map;
10. canonical coverage;
11. human coverage matrix;
12. human dependency DAG;
13. master roadmap;
14. generation pointer.

The fault suite has 45 exception checkpoints, 29 real precommit-death
checkpoints and one separate post-pointer-death case.

## Renderer changes required

- use a typed fourteen-path ordered set;
- render registry, proof modules and invalidation DAG;
- require direct 120 tasks and 238 hard edges;
- derive authority membership only from output 01;
- compute the P40 projected plan root;
- use a copied validation root with distinct `stage`, `validation`, `control`
  and `backup` children;
- copy backups to new inodes rather than hardlinking live files;
- use journal core, context, report and envelope without a digest cycle;
- call the staged validator through inherited descriptors;
- publish output 14 last and recover only all-old or all-new state.

## Validator changes required

- replace live global `ROOT` reads with descriptor-relative `RepoView` reads;
- accept only `--root-fd`, `--context-fd`, `--report-fd`, `--all` in authority
  mode;
- load closed versioned schemas;
- validate direct counts 120, 238 and 3;
- derive the authority set from output 01;
- recompute P40 projection and P41 unsigned-64 values independently;
- avoid ambient Git and obtain captured HEAD from sealed context;
- validate the complete copied-root inventory twice;
- emit a content-addressed report only through the supplied report descriptor.

## Mandatory negative classes

- duplicate JSON key or Go/Python canonicalization divergence;
- illegal opcode, enum, generation tag or unsigned-64 encoding;
- source `.git` write, state skip, fifth concurrent task or quota overflow;
- symlink, mount or hardlink escape and surviving descendant or writable FD;
- candidate cross-write into raw, verdict or seal roots;
- engine provenance alias, divergent verdict or seal-side task predicate;
- secret in environment, argument or file and stale capability descriptor;
- direct candidate socket, redirect escape or response overflow;
- every one of the 45 transaction exception checkpoints;
- report reuse after producer, schema, ABI, runtime or plan invalidation.

## Repository convention conflicts

- current task commands use source-owned Git worktrees and must use a private
  bundle/import repository instead;
- current renderer uses ambient executables and hardlink backups;
- current validator reads the live repository and ambient Git;
- current authority sets are duplicated constants rather than registry-derived;
- no RFC 8785 implementation currently exists;
- nested command identities under `tools/cmd/v1-roadmap-exec/` are a deliberate
  exception required to keep controller, engines, capture and seal identities
  distinct.

## Host capability nonclaim

The reviewed host exposes btrfs and cgroup v2, but the project-quota query was
not permitted. A positive project-quota dispatch was therefore not verified by
this packet. The contract requires deterministic capability failure and
forbids a weaker fallback. This packet does not claim that WK-EXE-01 through 06
have been implemented or that a product task has run.

## Result

P39 is implementable only after P40, P41, source-inventory exclusion, closed
registry fields and the journal/context ordering are applied. No finding is
left as a technical choice for the user.
