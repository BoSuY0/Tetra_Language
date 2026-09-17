package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A staged field still owns the original incoming binding. Dropping it retires
// that binding, while the old composite leaf remains uninitialized.
type AggregateStageDropV1 struct {
	PreviousBindingID string                  `json:"previous_binding_id"`
	Stage             AggregateRestoreStageV1 `json:"stage"`
}

func (b *builder) walkAggregateStageDropV1(stmt *frontend.DropStmt) bool {
	if b.funcs[b.fn.Name].ReleaseLifecycleUnsupported != "" {
		return false
	}
	root, tail, field := strings.Cut(exprPath(stmt.Value), ".")
	old, live := b.releaseBindingForValue(root)
	if !field || !live {
		return false
	}
	path := canonicalSourceFieldPathV1(tail)
	stage, exists := b.aggregateFieldStages[old.ID][path]
	if !exists {
		return false
	}
	next := b.releaseBindingByID[stage.BindingID]
	use, ok := b.terminalReleaseUseForValue(next.ValueID, ReleaseUseDrop, next.DescriptorID)
	if !ok {
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{next.ValueID},
		ReleaseUses:        []ReleaseUseV1{use},
		AggregateStageDrop: &AggregateStageDropV1{PreviousBindingID: old.ID, Stage: stage},
		Note:               "drop staged field through its exact original allocation binding",
	})
	delete(b.aggregateFieldStages[old.ID], path)
	if len(b.aggregateFieldStages[old.ID]) == 0 {
		delete(b.aggregateFieldStages, old.ID)
	}
	b.invalidateActiveProofForLocal(root)
	return true
}
