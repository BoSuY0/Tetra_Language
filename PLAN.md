# Retired Feature Cleanup Plan

## Current Strategy

1. Verify concrete residues with repo searches.
2. Remove retired feature wording from active trackers, release labels,
   generated summaries, and historical docs.
3. Preserve normal package workflows that do not preserve the retired claim.
4. Verify with no-residue searches, focused Go/shell checks, `git diff --check`,
   and `graphify update .`.

## Checklist

| Item | Status | Evidence |
| --- | --- | --- |
| Graphify-first navigation | done | MCP search did not identify a real node for the removed feature |
| Concrete residue inventory | done | repo search found old tracker text, release labels, generated summaries, and historical docs |
| Remove retired wording | done | docs/scripts/tracker edits remove the retired labels |
| Rename generated artifact | done | generated log artifact renamed to dependency wording |
| Verification | done | no-residue search, focused tests/checks, `git diff --check`, `graphify update .` |

## Open Decisions

- None. The task is removal-only; no replacement subsystem should be introduced.
