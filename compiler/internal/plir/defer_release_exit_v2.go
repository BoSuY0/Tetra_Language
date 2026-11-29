package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const deferredExitSnapshotPrefixV2 = "deferred exit snapshot v2:"

type deferredReleaseFrameV2 struct {
	bodies []*frontend.DeferStmt
	loop   *loopTargets
}

func (b *builder) beginDeferredReleaseFrameV2(loop *loopTargets) int {
	if !semantics.CheckedDeferredReleaseReplayV2(b.fn) {
		return -1
	}
	index := len(b.deferredReleaseFramesV2)
	b.deferredReleaseFramesV2 = append(b.deferredReleaseFramesV2, deferredReleaseFrameV2{loop: loop})
	return index
}

func (b *builder) endDeferredReleaseFrameV2(index int, terminated bool) {
	if index < 0 {
		return
	}
	if !terminated {
		b.replayDeferredReleaseFramesV2(index)
	}
	b.deferredReleaseFramesV2 = b.deferredReleaseFramesV2[:index]
}

func (b *builder) registerDeferredReleaseV2(stmt *frontend.DeferStmt) bool {
	if len(b.deferredReleaseFramesV2) == 0 ||
		!semantics.CheckedDeferredReleaseBodyV2(b.fn, stmt.Body, b.funcs, b.types) {
		return false
	}
	index := len(b.deferredReleaseFramesV2) - 1
	b.deferredReleaseFramesV2[index].bodies = append(b.deferredReleaseFramesV2[index].bodies, stmt)
	return true
}

func (b *builder) replayDeferredReleaseFramesV2(start int) {
	for index := len(b.deferredReleaseFramesV2) - 1; index >= start; index-- {
		bodies := b.deferredReleaseFramesV2[index].bodies
		for body := len(bodies) - 1; body >= 0; body-- {
			for _, stmt := range bodies[body].Body {
				before := len(b.ops)
				b.walkStmtInLoop(stmt, nil)
				for offset, op := range b.ops[before:] {
					for _, use := range op.ReleaseUses {
						if use.Role == ReleaseUseDrop || use.Role == ReleaseUseConsume {
							if b.deferredReleaseOpsV2 == nil {
								b.deferredReleaseOpsV2 = map[string]bool{}
							}
							b.deferredReleaseOpsV2[op.ID] = true
							b.ops[before+offset].DeferredReleaseReplayV2 = true
						}
					}
				}
			}
		}
	}
}

func (b *builder) replayDeferredReleaseExitV2(op *Operation) {
	if len(b.deferredReleaseFramesV2) == 0 {
		return
	}
	active := false
	for _, frame := range b.deferredReleaseFramesV2 {
		active = active || len(frame.bodies) != 0
	}
	if !active {
		return
	}
	// Lowering evaluates the exit expression before it executes any defer.
	// Preserve that ordering in the proof, including scalar owner-field reads.
	typeName := b.fn.ReturnType
	if op.Kind == OpThrow {
		typeName = b.fn.ThrowsType
	}
	readsOwner := false
	for _, binding := range b.releaseBindings {
		readsOwner = readsOwner || releaseDataflowInputReadsV1(binding.ValueID, op.Inputs)
	}
	if readsOwner && len(op.ReleaseUses) == 0 && len(op.Inputs) == 1 && op.Inputs[0] != "" {
		if !deferredExitScalarTypeV2(typeName, b.types) {
			b.releaseErr = fmt.Errorf("plir: deferred release exit requires a scalar snapshot")
			return
		}
		input := op.Inputs[0]
		staged := valueID(ValueLocal, fmt.Sprintf("$deferred_exit_v2_%d", len(b.ops)))
		stage := b.addOperation(Operation{
			Kind: OpAssign, Source: op.Source, Inputs: []string{input}, Outputs: []string{staged},
			Note: deferredExitSnapshotPrefixV2 + string(op.Kind),
		})
		b.addValue(Value{ID: staged, Kind: ValueLocal, Type: typeName,
			Lifetime: Lifetime{Birth: stage.ID, Owner: staged}})
		op.Inputs[0] = staged
	}
	b.replayDeferredReleaseFramesV2(0)
}

func deferredExitScalarTypeV2(name string, _ map[string]*semantics.TypeInfo) bool {
	switch name {
	case "bool", "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64":
		return true
	default:
		return false
	}
}

func (b *builder) replayDeferredLoopTransferV2(loop *loopTargets) {
	if loop == nil {
		return
	}
	start := len(b.deferredReleaseFramesV2)
	for index := len(b.deferredReleaseFramesV2) - 1; index >= 0; index-- {
		if b.deferredReleaseFramesV2[index].loop != loop {
			break
		}
		start = index
	}
	b.replayDeferredReleaseFramesV2(start)
}

// A replayed explicit terminal replaces the implicit frame release at the
// same point. Match the exact binding and block; other obligations stay intact.
func (p *cleanupPlanBuilder) bindDeferredReleaseExitV2(start int, point releaseCleanupPointV1) {
	if p.builder == nil || len(p.builder.deferredReleaseOpsV2) == 0 {
		return
	}
	retired := map[string]bool{}
	for _, op := range p.builder.ops {
		if op.Block == point.block && p.builder.deferredReleaseOpsV2[op.ID] {
			for _, use := range op.ReleaseUses {
				if use.Role == ReleaseUseDrop || use.Role == ReleaseUseConsume {
					retired[use.BindingID] = true
				}
			}
		}
		if op.ID == point.after {
			break
		}
	}
	kept := p.actions[:start]
	for _, action := range p.actions[start:] {
		if !retired[action.ReleaseBindingID] {
			kept = append(kept, action)
		}
	}
	p.actions = kept
	for index := range p.actions {
		p.actions[index].Order = index
	}
}

func verifyDeferredReleaseExitSnapshotsV2(fn Function) error {
	// The value index is built for the first snapshot; most functions have
	// none.
	var values map[string]Value
	for stageIndex := range fn.Ops {
		if !strings.HasPrefix(fn.Ops[stageIndex].Note, deferredExitSnapshotPrefixV2) {
			continue
		}
		stage := fn.Ops[stageIndex]
		if stage.Kind != OpAssign || len(stage.Inputs) != 1 || len(stage.Outputs) != 1 ||
			len(stage.ReleaseUses) != 0 || !strings.HasPrefix(stage.Outputs[0], "local:$deferred_exit_v2_") {
			return fmt.Errorf("plir verifier: %s invalid deferred exit snapshot", fn.Name)
		}
		if values == nil {
			values = make(map[string]Value, len(fn.Values))
			for _, value := range fn.Values {
				values[value.ID] = value
			}
		}
		value, found := values[stage.Outputs[0]]
		if !found || value.Kind != ValueLocal || !deferredExitScalarTypeV2(value.Type, nil) ||
			value.Lifetime.Birth != stage.ID || value.Lifetime.Owner != value.ID {
			return fmt.Errorf("plir verifier: %s deferred exit snapshot lacks scalar storage", fn.Name)
		}
		uses := 0
		for index := range fn.Ops {
			op := &fn.Ops[index]
			if op.Block == stage.Block && op.Source == stage.Source &&
				index > stageIndex && (op.Kind == OpReturn || op.Kind == OpThrow) &&
				stage.Note == deferredExitSnapshotPrefixV2+string(op.Kind) &&
				len(op.Inputs) == 1 && op.Inputs[0] == stage.Outputs[0] {
				uses++
			}
		}
		if uses != 1 {
			return fmt.Errorf("plir verifier: %s orphan deferred exit snapshot", fn.Name)
		}
	}
	return nil
}

func hasDeferredReleaseReplayV2(fn Function) bool {
	for position := range fn.Ops {
		if fn.Ops[position].DeferredReleaseReplayV2 {
			return true
		}
	}
	return false
}

func verifyDeferredReleaseExitV2(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if err := verifyDeferredReleaseExitSnapshotsV2(fn); err != nil {
		return err
	}
	if hasDeferredReleaseReplayV2(fn) {
		return verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, descriptors)
	}
	return nil
}
