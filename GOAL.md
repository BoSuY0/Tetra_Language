# Retired Feature Cleanup Goal

<goal>
Remove the retired graph-branded feature from this worktree.

Completion means the repository no longer tracks, documents, advertises, or
gates that retired feature. Existing package, lock, vault, seed, needmap,
publish, and materialization workflows remain in scope only where they do not
preserve the removed feature claim.
</goal>

<context>
- Active worktree:
  `/home/tetra/.codex/worktrees/Tetra_Language/main-agent-2-20260608-111537`
- Graphify MCP did not find a first-class node for the retired feature; concrete
  file inspection is authoritative for removal.
- The prior tracker state was stale and referenced an excluded persistence item
  plus absent packages. Those old references are not part of the current goal
  state.
</context>

<constraints>
- Keep communication in Ukrainian.
- Use Graphify MCP first for codebase navigation, then verify with concrete
  file inspection.
- Do not delete unrelated package functionality unless it preserves the removed
  feature claim or gate label.
- Use persistent Go caches under `.cache/` or `$HOME/.cache`; never use
  `/tmp` for `GOCACHE`.
</constraints>

<done_when>
The goal is complete only when all are true:

- Name-residue searches over tracked repo content find no removed-feature text
  or labels.
- File paths no longer contain removed-feature artifact names.
- Release gate labels describe dependency/package/vault checks without
  advertising the removed feature.
- Historical docs/checklists no longer list the removed feature as supported or
  completed.
- Relevant tests/checks for changed scripts, docs, and generated summaries pass
  or any pre-existing unrelated failure is recorded with evidence.
- `graphify update .` has been run after code/script changes.
</done_when>

<workflow>
1. Inspect Graphify MCP and concrete repo references.
2. Remove retired feature wording, labels, and artifact names.
3. Preserve unrelated package workflows.
4. Verify with no-residue searches and focused tests.
5. Run `graphify update .` after edits.
6. Call `update_goal complete` only after the completion audit proves every
   `done_when` item.
</workflow>

## Progress

- 2026-06-08: Active goal confirmed for
  `codex/main-agent-2-20260608-111537`. Graphify MCP did not find a real node
  for the retired feature; file inspection found residue in old trackers,
  v0.5/v0.6 release labels, CI test-all step naming, generated v1.0 summaries,
  and historical docs/checklists. Bridge: remove those residues, then verify
  with searches, focused tests, and Graphify refresh.
- 2026-06-08: Cleanup completed in the assigned worktree. Evidence: content and
  path residue searches returned no matches; `bash -n` passed for changed
  release/CI scripts; focused `tools/scriptstest` coverage passed; docs
  verification and manifest validation passed; JSON summary/link checks for the
  renamed generated log passed; `git diff --check` passed; `graphify update .`
  rebuilt `15998` nodes, `39660` edges, and `561` communities. One broad
  historical summary validator remains not representative for this change
  because the existing v1.0 summary lacks a separate full safety step.
