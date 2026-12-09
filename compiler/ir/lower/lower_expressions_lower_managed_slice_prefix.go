package lower

import (
	"tetra_language/compiler/actorwire"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerManagedSlicePrefix(call *frontend.CallExpr) (int, error) {
	if len(call.Args) != 2 {
		return 0, lowerUnsupportedError(call.At, "managed slice prefix expects a slice and count")
	}
	name := call.ResolvedType
	if _, managed := semantics.CollectionRecordWidth(name, l.types); !managed {
		return 0, lowerUnsupportedError(call.At, "unsupported slice prefix type '%s'", name)
	}
	args := []struct {
		name  string
		slots int
	}{{name, 2}, {"i32", 1}}
	for i, arg := range call.Args {
		slots, err := l.lowerExprAs(arg, args[i].name)
		if err != nil {
			return 0, err
		}
		if slots != args[i].slots {
			return 0, lowerUnsupportedError(arg.Pos(), "managed slice prefix operand size mismatch")
		}
	}
	// Prefix views keep the original address, so no record-size shift is needed.
	l.emit(ir.IRInstr{Kind: ir.IRSlicePrefix, Pos: call.At})
	return 2, nil
}

// The wire has 32-bit value slots. A type with references or with an
// invariant not described by the wire stays in the local mailbox lane.
func (l *lowerer) typedActorWirePayload(info *semantics.TypeInfo) bool {
	for _, variant := range info.EnumCases {
		for _, name := range variant.PayloadTypes {
			payload := l.types[name]
			if payload == nil || payload.Opaque {
				return false
			}
			switch payload.Kind {
			case semantics.TypeI32, semantics.TypeU32, semantics.TypeI8, semantics.TypeU8,
				semantics.TypeI16, semantics.TypeU16, semantics.TypeBool, semantics.TypeF32:
			default:
				return false
			}
		}
	}
	return true
}

func (l *lowerer) branchIfRemoteActor(high, remoteLabel int, at frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: high, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: actorwire.LocalActorRefHigh, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: remoteLabel, Pos: at})
}
