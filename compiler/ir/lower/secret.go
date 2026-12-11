package lower

import (
	"fmt"
	"strings"

	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerSecret(e *frontend.CallExpr) (int, error) {
	payload := strings.TrimPrefix(e.ResolvedType, "secret.")
	offsets, err := semantics.SecretByteSlots(payload, l.types)
	if err != nil {
		return 0, err
	}
	var n int
	if e.Name == "declassify" {
		// The authenticated entry guard consumed the consent parameter.
		n, err = l.lowerExpr(e.Args[0])
	} else {
		n, err = l.lowerExprAs(e.Args[0], payload)
	}
	if err != nil || len(offsets) == 0 {
		return n, err
	}
	if n != l.types[payload].SlotCount {
		return 0, fmt.Errorf("secret payload width mismatch")
	}
	if _, ok := l.locals[semantics.SecretBufferName(e.At, offsets[0])]; !ok {
		if e.Name == "declassify" {
			// Direct print borrows only until the end of the statement.
			return n, nil
		}
		return 0, fmt.Errorf("secret storage missing")
	}
	base := l.saveStorageValue(payload, n, e.At)
	for _, offset := range offsets {
		owner, ok := l.locals[semantics.SecretBufferName(e.At, offset)]
		if !ok || owner.TypeName != "[]u8" {
			return 0, fmt.Errorf("secret byte owner missing")
		}
		src, dst := base+offset, owner.Base
		l.emitCopyLoop(src, src+1, dst, dst+1, ir.IRIndexLoadU8, ir.IRIndexStoreU8, "", e.At)
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dst, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: src, Pos: e.At})
	}
	l.loadStoredSlots(base, n, e.At)
	l.wipeSecretSlots(base, n, e.At)
	return n, nil
}

func (l *lowerer) wipeSecretSlots(base, n int, at frontend.Position) {
	for slot := base; slot < base+n; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: slot, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 8, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRZeroize, Pos: at})
	}
}

func (l *lowerer) dropSecret(name string, at frontend.Position) error {
	local := l.locals[name]
	payload := strings.TrimPrefix(local.TypeName, "secret.")
	offsets, err := semantics.SecretByteSlots(payload, l.types)
	if err != nil {
		return err
	}
	for _, offset := range offsets {
		ptr := local.Base + offset
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr + 1, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRZeroize, Pos: at})
	}
	l.wipeSecretSlots(local.Base, local.SlotCount, at)
	return nil
}
