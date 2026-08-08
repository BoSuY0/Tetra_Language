# Retired Feature Cleanup Notes

- Graphify MCP search did not expose a first-class node for the retired feature.
  The actionable evidence is concrete repo text and file names.
- Existing package/archive/vault workflows are not automatically part of the
  retired feature. Remove the removed claim and labels, not the package system.
- Old tracker references to excluded persistence work and absent packages are
  removed from the active goal state in this branch.
