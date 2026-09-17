package semantics

import (
	"crypto/sha256"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
)

// A constructor alias refers to the allocation at construction, not to future
// values stored under the source name. Retire those links before an overwrite.
// Retired names cannot be written by source code. Their consumed facts survive
// ordinary flow snapshots, branch joins and clearing the replacement's state.
func retireAllocationAliasesForOverwriteV1(
	target, typeName string, expr frontend.Expr, types map[string]*TypeInfo,
	state *regionState, pos frontend.Position,
) {
	if state == nil || target == "" {
		return
	}
	if source, ok := resourcePathForExpr(expr); ok &&
		state.canonicalResourcePath(source) == state.canonicalResourcePath(target) {
		return // Exact self-alias assignment does not replace the allocation.
	}
	var owners []string
	for _, leaf := range allocationLeafPaths(typeName, types, "", map[string]bool{}) {
		path := joinResourcePath(target, leaf)
		if ownedAllocationPathHasAuthority(path, state) {
			owners = append(owners, state.canonicalResourcePath(path))
		}
	}
	if len(owners) == 0 {
		return
	}
	aliases := make([]string, 0, len(state.ownershipAliases))
	for alias := range state.ownershipAliases {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	retired := map[string]string{}
	for _, alias := range aliases {
		if alias == target || ownershipPathPrefix(target, alias) {
			continue // The overwritten destination receives a new binding below.
		}
		source := state.canonicalResourcePath(alias)
		for _, owner := range owners {
			path := alias
			if ownershipPathPrefix(source, owner) {
				path += owner[len(source):]
			} else if source != owner && !ownershipPathPrefix(owner, source) {
				continue
			}
			identity := fmt.Sprintf("%s\x00%s\x00%s", owner, path, frontend.FormatPos(pos))
			retired[path] = fmt.Sprintf("$retiredAllocation.%x", sha256.Sum256([]byte(identity)))
		}
	}
	for path, identity := range retired {
		state.ownershipAliases[path] = identity
		state.markConsumedDirect(identity, pos)
		state.markConsumedDirect(path, pos)
		delete(state.ownedAllocationSlices, path)
	}
}
