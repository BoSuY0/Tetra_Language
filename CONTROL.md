# Retired Feature Cleanup Control

## Status Contract

status_file: `PLAN.md`
attempt_log: `ATTEMPTS.md`
durable_notes: `NOTES.md`
check_control_before: destructive_change, scope_expansion

## Scope

allowed_files:
- `GOAL.md`
- `PLAN.md`
- `ATTEMPTS.md`
- `NOTES.md`
- `CONTROL.md`
- release gate scripts and CI step labels that advertise the removed feature
- docs/checklists/generated summaries that advertise the removed feature

protected_files:
- unrelated package implementation
- unrelated `MemoryFactGraph` and graph algorithms not branded as the removed
  feature

## Latest Human Nudge

Remove the retired graph-branded feature completely from the assigned worktree.
