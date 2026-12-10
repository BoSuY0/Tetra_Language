package ssa

import "tetra_language/compiler/ir/ssair"

// Once a check succeeds, the same immutable SSA index is still in range for
// the same length. Keep both memory operations and the first possible trap.
func reuseIndexChecks(fn *ssair.NativeFunction) {
	body := &fn.Source.Body
	if body.Policy.HasBudget || body.Policy.HasConsent || body.RequiresPrivacyContext {
		return
	}
	for i := range fn.Blocks {
		block := &fn.Blocks[i]
		var checked map[[3]ssair.NativeValue]int
		for j := range block.Instructions {
			op := &block.Instructions[j]
			key, hasCheck := fn.CheckedIndexOperands(op)
			if !hasCheck {
				continue
			}
			if first := checked[key]; first != 0 {
				op.IndexCheckedBy = first
				fn.Changed = true
				continue
			}
			if checked == nil {
				checked = make(map[[3]ssair.NativeValue]int)
			}
			checked[key] = j + 1
		}
	}
}
