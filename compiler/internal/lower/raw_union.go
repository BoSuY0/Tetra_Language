package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) lowerUnionLiteral(
	e *frontend.StructLitExpr, info *semantics.TypeInfo,
) (int, error) {
	field := e.Fields[0]
	member := info.FieldMap[field.Name]
	slots, err := l.lowerExprAs(field.Value, member.TypeName)
	if err != nil {
		return 0, err
	}
	lanes, err := semantics.UnionLanes(member.TypeName, l.types)
	if err != nil {
		return 0, err
	}
	values := l.saveStorageValue(member.TypeName, slots, e.At)
	kinds := irScalarKindsForTypeV1(member.TypeName, l.types, make(map[string]bool))
	sources := make([]semantics.UnionLane, info.SlotCount)
	for _, lane := range lanes {
		for i := range lane.Width {
			sources[lane.Byte+i] = lane
		}
	}
	for i, lane := range sources {
		if lane.Width == 0 {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Pos: e.At})
			continue
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: values + lane.Slot, Pos: e.At})
		bits := scalar.U32
		if l.unionLaneUsesQword(lane, kinds) {
			bits = scalar.U64
		}
		shift := (i - lane.Byte) * 8
		if shift >= bits.Bits() {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Pos: e.At})
			continue
		}
		if shift != 0 {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(shift), Pos: e.At})
			l.emit(ir.ScalarInstruction(ir.ScalarShr, bits, scalar.I32, e.At))
		}
		l.emit(ir.ScalarInstruction(ir.ScalarCast, bits, scalar.U8, e.At))
	}
	return info.SlotCount, nil
}

func (l *lowerer) lowerUnionField(
	e *frontend.FieldAccessExpr, info *semantics.TypeInfo,
) (int, error) {
	member := info.FieldMap[e.Field]
	lanes, err := semantics.UnionLanes(member.TypeName, l.types)
	if err != nil {
		return 0, err
	}
	slots, err := l.lowerExpr(e.Base)
	if err != nil {
		return 0, err
	}
	bytes := l.saveStorageValue(info.Name, slots, e.At)
	kinds := irScalarKindsForTypeV1(member.TypeName, l.types, make(map[string]bool))
	for _, lane := range lanes {
		bits := scalar.U32
		if l.unionLaneUsesQword(lane, kinds) {
			bits = scalar.U64
		}
		for i := 0; i < lane.Width && i*8 < bits.Bits(); i++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: bytes + lane.Byte + i, Pos: e.At})
			if bits == scalar.U64 {
				l.emit(ir.IRInstr{Kind: ir.IRI64FromU32, Pos: e.At})
			}
			if i != 0 {
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i * 8), Pos: e.At})
				l.emit(ir.ScalarInstruction(ir.ScalarShl, bits, scalar.I32, e.At))
				l.emit(ir.ScalarInstruction(ir.ScalarOr, bits, scalar.Invalid, e.At))
			}
		}
		rep := semantics.ScalarKind(lane.Type, l.types)
		if rep == scalar.I8 || rep == scalar.I16 {
			l.emit(ir.ScalarInstruction(ir.ScalarCast, bits, rep, e.At))
		}
	}
	return member.SlotCount, nil
}

func (l *lowerer) unionLaneUsesQword(lane semantics.UnionLane, kinds []ir.IRScalarKindV1) bool {
	info := l.types[lane.Type]
	return kinds[lane.Slot] == ir.IRScalarI64V1 ||
		info != nil && info.Kind == semantics.TypePtr && info.ScalarBytes == 8
}
