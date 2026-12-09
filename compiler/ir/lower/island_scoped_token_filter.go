package lower

// islandScopedSliceTokenV12 separates borrowed Island-view tokens from heap
// allocation tokens. Both use the shared token-local table, but only a path
// with an Island owner can be cleared before an Island capability is freed.
func (l *lowerer) islandScopedSliceTokenV12(path string, tokenLocal int) bool {
	if l == nil || tokenLocal < 0 {
		return false
	}
	owner, found := l.islandSliceLocals[path]
	return found && owner != ""
}
