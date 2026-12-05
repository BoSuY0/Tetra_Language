package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) emitRichPattern(
	pattern frontend.Expr, value semantics.LocalInfo, fail int,
) error {
	at := pattern.Pos()
	info := l.types[value.TypeName]
	switch p := pattern.(type) {
	case *frontend.IdentExpr:
		if p.Name == "_" {
			return nil
		}
		binding, ok := l.locals[p.Name]
		if !ok {
			return fmt.Errorf("%s: missing pattern binding '%s'", frontend.FormatPos(at), p.Name)
		}
		l.loadStoredSlots(value.Base, value.SlotCount, at)
		for slot := binding.SlotCount - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.Base + slot, Pos: at})
		}
	case *frontend.NoneLitExpr:
		l.patternCompareConstant(value.Base+value.SlotCount-1, 0, fail, at)
	case *frontend.SomePatternExpr:
		l.patternCompareConstant(value.Base+value.SlotCount-1, 1, fail, at)
		elem := l.patternPayload(value, 0, info.ElemType, at)
		return l.emitRichPattern(&frontend.IdentExpr{At: at, Name: p.Name}, elem, fail)
	case *frontend.FieldAccessExpr:
		l.patternCompareConstant(value.Base, p.EnumOrdinal, fail, at)
	case *frontend.EnumCasePatternExpr:
		items := make([]frontend.Expr, len(p.Bindings))
		for index, name := range p.Bindings {
			items[index] = &frontend.IdentExpr{At: at, Name: name}
		}
		return l.emitPayloadPattern(items, value, info.CaseMap[p.CaseName], fail, at)
	case *frontend.StringLitExpr:
		l.patternCompareConstant(value.Base+1, int32(len(p.Value)), fail, at)
		for index, c := range p.Value {
			l.loadRawLane(value.Base, index, 1, false, at)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(c), Pos: at})
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: at})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fail, Pos: at})
		}
	case *frontend.CallExpr:
		return l.emitCompoundPattern(p, value, fail)
	default:
		return l.compareRichScalar(pattern, value, ir.ScalarEq, fail)
	}
	return nil
}

func (l *lowerer) emitCompoundPattern(
	p *frontend.CallExpr, value semantics.LocalInfo, fail int,
) error {
	info := l.types[value.TypeName]
	switch p.Name {
	case frontend.OrPatternCall:
		done := l.newLabel()
		for index, item := range p.Args {
			if index == len(p.Args)-1 {
				if err := l.emitRichPattern(item, value, fail); err != nil {
					return err
				}
				break
			}
			next := l.newLabel()
			if err := l.emitRichPattern(item, value, next); err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: done, Pos: p.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: next, Pos: p.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: done, Pos: p.At})
	case frontend.UntilPatternCall, frontend.ThroughPatternCall:
		if err := l.compareRichScalar(p.Args[0], value, ir.ScalarGe, fail); err != nil {
			return err
		}
		op := ir.ScalarLt
		if p.Name == frontend.ThroughPatternCall {
			op = ir.ScalarLe
		}
		return l.compareRichScalar(p.Args[1], value, op, fail)
	case frontend.SomePatternCall:
		l.patternCompareConstant(value.Base+value.SlotCount-1, 1, fail, p.At)
		elem := l.patternPayload(value, 0, info.ElemType, p.At)
		return l.emitRichPattern(p.Args[0], elem, fail)
	case frontend.TuplePatternCall:
		for index, item := range p.Args {
			field := info.Fields[index]
			part := l.patternPayload(value, field.Offset, field.TypeName, p.At)
			if err := l.emitRichPattern(item, part, fail); err != nil {
				return err
			}
		}
	default:
		if name, ok := strings.CutPrefix(p.Name, frontend.EnumPatternPrefix); ok {
			return l.emitPayloadPattern(p.Args, value, info.CaseMap[name], fail, p.At)
		}
		return fmt.Errorf("%s: unsupported pattern '%s'", frontend.FormatPos(p.At), p.Name)
	}
	return nil
}

func (l *lowerer) emitPayloadPattern(
	items []frontend.Expr, value semantics.LocalInfo, variant semantics.EnumCaseInfo,
	fail int, at frontend.Position,
) error {
	l.patternCompareConstant(value.Base, variant.Ordinal, fail, at)
	offset := 1
	for index, item := range items {
		part := l.patternPayload(value, offset, variant.PayloadTypes[index], at)
		if err := l.emitRichPattern(item, part, fail); err != nil {
			return err
		}
		offset += variant.PayloadSlots[index]
	}
	return nil
}

func (l *lowerer) patternPayload(
	parent semantics.LocalInfo, offset int, name string, at frontend.Position,
) semantics.LocalInfo {
	value := semantics.LocalInfo{
		Base: parent.Base + offset, SlotCount: l.types[name].SlotCount, TypeName: name,
	}
	carrier := irScalarKindsForTypeV1(parent.TypeName, l.types, make(map[string]bool))
	want := irScalarKindsForTypeV1(name, l.types, make(map[string]bool))
	for slot, kind := range want {
		if carrier[offset+slot] == kind {
			continue
		}
		for index, target := range want {
			l.loadStoredSlots(value.Base+index, 1, at)
			l.reshapeStorageCarrier(carrier[offset+index], target, at)
		}
		value.Base = l.saveStorageValue(name, value.SlotCount, at)
		break
	}
	return value
}

func (l *lowerer) compareRichScalar(
	expr frontend.Expr, value semantics.LocalInfo, op ir.ScalarOp, fail int,
) error {
	at := expr.Pos()
	l.loadStoredSlots(value.Base, 1, at)
	if slots, err := l.lowerExprAs(expr, value.TypeName); err != nil {
		return err
	} else if slots != 1 {
		return fmt.Errorf("%s: pattern literal requires one slot", frontend.FormatPos(at))
	}
	rep := semantics.ScalarKind(value.TypeName, l.types)
	if rep == scalar.Invalid {
		rep = scalar.I32
	}
	l.emit(ir.ScalarInstruction(op, rep, scalar.Invalid, at))
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fail, Pos: at})
	return nil
}

func (l *lowerer) patternCompareConstant(base int, ordinal int32, fail int, at frontend.Position) {
	l.loadStoredSlots(base, 1, at)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: ordinal, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fail, Pos: at})
}
