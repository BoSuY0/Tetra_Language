package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

func (f *canonicalReleaseFunction) prepareAggregateStageDropsV1(fn plir.Function) error {
	for _, op := range fn.Ops {
		drop := op.AggregateStageDrop
		if drop == nil {
			continue
		}
		old, oldOK := f.bindings[drop.PreviousBindingID]
		next, nextOK := f.bindings[drop.Stage.BindingID]
		releases := f.dropBySource[op.Source]
		if !oldOK || !nextOK || !old.composite || next.composite ||
			next.storage != canonicalReleaseStorageAllocation || len(releases) != 1 ||
			releases[0].BindingID != drop.Stage.BindingID || releases[0].ActionID != op.ID {
			return fmt.Errorf("lower: staged drop lacks its exact native token plan")
		}
		if f.stageDropsV1 == nil {
			f.stageDropsV1 = map[string]canonicalFieldRestoreV1{}
		}
		if f.stageDropsV1[op.Source].root != "" {
			return fmt.Errorf("lower: repeated staged drop source")
		}
		f.stageDropsV1[op.Source] = canonicalFieldRestoreV1{
			root: old.localName, leaf: drop.Stage.LeafPath, incoming: next.localName,
		}
	}
	return nil
}

func (l *lowerer) lowerAggregateStageDropV1(stmt *frontend.DropStmt) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	source := releaseSource(stmt.At)
	drop, planned := f.stageDropsV1[source]
	if !planned {
		return false, nil
	}
	path, valid := islandLocalPath(stmt.Value)
	root, tail, field := strings.Cut(path, ".")
	leaf := ""
	for _, part := range strings.Split(tail, ".") {
		leaf = releasecontract.AppendReleasePathSegmentV1(leaf, part)
	}
	if !valid || !field || stmt.OwnerPath != path || root != drop.root || leaf != drop.leaf {
		return true, fmt.Errorf("lower: staged drop differs from its checked field source")
	}
	ref, err := f.takeExplicitDrop(drop.incoming, stmt.At)
	if err != nil {
		return true, err
	}
	binding, tokenLocal, exists := f.bindingForRef(ref)
	if !exists || ref.PlanID == "" || ref.LeafPath != "" || binding.composite ||
		binding.localName != drop.incoming {
		return true, fmt.Errorf("lower: staged drop changes original allocation authority")
	}
	start := len(l.instrs)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: stmt.At})
	for _, kind := range []ir.IRInstrKind{ir.IRDropOwned, ir.IRReleaseAllocation} {
		l.emit(canonicalAllocationReleaseInstr(kind, ref, tokenLocal, stmt.At))
	}
	// Reuse the exact source-bound group proof used for aggregate field changes.
	for index := start; index < len(l.instrs); index++ {
		l.instrs[index].ReleaseInstallSource = source
	}
	if f.aggregateOverwriteGroupsV1 == nil {
		f.aggregateOverwriteGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.aggregateOverwriteGroupsV1[source]) != 0 {
		return true, fmt.Errorf("lower: repeated staged retirement group")
	}
	f.aggregateOverwriteGroupsV1[source] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return true, nil
}
