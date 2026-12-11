package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) rememberScopeDrop(name string, at frontend.Position) {
	local := l.locals[name]
	info := l.types[local.TypeName]
	if info == nil || info.DropMethod == "" {
		return
	}
	index := len(l.deferFrames) - 1
	entry := allocplan.ScopeDrop{Local: name, LiveSlot: l.allocScratchSlots(1)}
	frame := &l.deferFrames[index].releases
	frame.Drops = append(frame.Drops, entry)
	l.setScopeDropLive(entry, true, at)
}

func (l *lowerer) scopeDrop(name string) (allocplan.ScopeDrop, bool) {
	for frame := len(l.deferFrames) - 1; frame >= 0; frame-- {
		for _, entry := range l.deferFrames[frame].releases.Drops {
			if entry.Local == name {
				return entry, true
			}
		}
	}
	return allocplan.ScopeDrop{}, false
}

func (l *lowerer) setScopeDropLive(entry allocplan.ScopeDrop, live bool, at frontend.Position) {
	var value int32
	if live {
		value = 1
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: entry.LiveSlot, Pos: at})
}

func (l *lowerer) moveScopeDrop(expr frontend.Expr, at frontend.Position) {
	id, ok := expr.(*frontend.IdentExpr)
	if !ok {
		return
	}
	if entry, ok := l.scopeDrop(id.Name); ok {
		l.setScopeDropLive(entry, false, at)
	}
}

func (l *lowerer) emitScopeDrop(entry allocplan.ScopeDrop, at frontend.Position) error {
	skip := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: entry.LiveSlot, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skip, Pos: at})
	l.setScopeDropLive(entry, false, at)
	typ := l.locals[entry.Local].TypeName
	if l.types[typ].DropMethod == semantics.SecretDrop {
		if err := l.dropSecret(entry.Local, at); err != nil {
			return err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: at})
		return nil
	}
	call := &frontend.CallExpr{
		Name: l.types[typ].DropMethod, At: at,
		Args: []frontend.Expr{&frontend.IdentExpr{Name: entry.Local, At: at}},
	}
	if slots, err := l.lowerCallExpr(call); err != nil {
		return err
	} else if slots != 0 {
		return fmt.Errorf("%s: Drop method '%s' returned a value", frontend.FormatPos(at), call.Name)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: at})
	return nil
}

func (l *lowerer) replaceScopeDrop(
	target, value frontend.Expr, typeName string, slots int, at frontend.Position,
) error {
	id, ok := target.(*frontend.IdentExpr)
	if !ok {
		return nil
	}
	entry, ok := l.scopeDrop(id.Name)
	if !ok {
		return nil
	}
	l.moveScopeDrop(value, at)
	base := l.saveStorageValue(typeName, slots, at)
	if err := l.emitScopeDrop(entry, at); err != nil {
		return err
	}
	l.setScopeDropLive(entry, true, at)
	for slot := 0; slot < slots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: at})
	}
	return nil
}

// Park the ABI result before cleanup. A deferred block can contain branches;
// both WASM targets require an empty operand stack at their branch edges.
func (l *lowerer) emitResultDefers(at frontend.Position) error {
	if !strings.HasPrefix(l.target, "wasm32-") || !l.hasDeferredActions() || l.stackHeight == 0 {
		return l.emitDeferredFramesSince(0, at)
	}
	slots := l.stackHeight
	base := l.allocScratchSlots(slots)
	sig := l.funcs[l.functionName]
	kinds := irPhysicalReturnScalarKindsV3(sig, l.physicalOwnerTokenABI, l.abiReturnSlots, l.types)
	if l.storageScratchKinds == nil {
		l.storageScratchKinds = make(map[int]ir.IRScalarKindV1)
	}
	for slot := slots - 1; slot >= 0; slot-- {
		if slot < len(kinds) {
			l.storageScratchKinds[base+slot] = kinds[slot]
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: at})
	}
	if err := l.emitDeferredFramesSince(0, at); err != nil {
		return err
	}
	for slot := 0; slot < slots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: at})
	}
	return nil
}

func (l *lowerer) hasDeferredActions() bool {
	for _, frame := range l.deferFrames {
		if len(frame.bodies) != 0 || len(frame.releases.Drops) != 0 {
			return true
		}
	}
	return false
}
