package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// lowerIslandConstantRemainderV2 keeps a proved nonzero constant remainder
// inside canonical Island source Code. The generic x64 remainder emitter calls
// the scalar trap provider even for a literal divisor of two. That non-Memory
// provider is deliberately forbidden by the closed Island source observer.
func (l *lowerer) lowerIslandConstantRemainderV2(
	expr *frontend.BinaryExpr, typeName string,
) (int, bool, error) {
	if expr == nil || expr.Op != frontend.TokenPercent || typeName != "i32" ||
		!l.canonicalIslandConstantRemainderV2() {
		return 0, false, nil
	}
	// Prove only a positive Int literal. Do not skip evaluation of a call,
	// mutable local, or an arithmetic expression that can itself trap. Other
	// scalar widths keep their existing independent validation and refusal.
	right, literal := expr.Right.(*frontend.NumberExpr)
	if !literal {
		return 0, false, nil
	}
	divisor, exact := right.Int32Value()
	if !exact || divisor <= 0 {
		return 0, false, nil
	}

	width, err := l.lowerExpr(expr.Left)
	if err != nil {
		return 0, true, err
	}
	if width != 1 {
		return 0, true, lowerUnsupportedError(expr.At, "Island remainder operand is not scalar")
	}
	original, remainder, result := l.localSlots, l.localSlots+1, l.localSlots+2
	l.localSlots += 3
	emit := func(kind ir.IRInstrKind) {
		l.emit(ir.IRInstr{Kind: kind, Pos: expr.At})
	}
	load := func(local int) {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: expr.At})
	}
	store := func(local int) {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local, Pos: expr.At})
	}
	value := func(bits uint64) {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(bits), Pos: expr.At})
	}
	label := func(kind ir.IRInstrKind, target int) {
		l.emit(ir.IRInstr{Kind: kind, Label: target, Pos: expr.At})
	}
	store(original)
	alreadyNegative, normalized := l.newLabel(), l.newLabel()
	load(original)
	value(0)
	emit(ir.IRCmpGtI32)
	label(ir.IRJmpIfZero, alreadyNegative)
	load(original)
	emit(ir.IRNegI32)
	store(remainder)
	label(ir.IRJmp, normalized)
	label(ir.IRLabel, alreadyNegative)
	load(original)
	store(remainder)
	label(ir.IRLabel, normalized)

	// Signed reduction uses a nonpositive magnitude, so MIN_INT never needs
	// a positive representation. Each selected subtraction remains in [MIN, 0].
	// Descending powers of two times divisor produce exactly the magnitude
	// remainder in at most the scalar bit width, with no division or helper call.
	const limit = uint64(1) << 31
	magnitude := uint64(divisor)
	multiple := magnitude
	for multiple <= limit/2 {
		multiple *= 2
	}
	for ; multiple >= magnitude; multiple /= 2 {
		next := l.newLabel()
		bits := uint64(0) - multiple
		load(remainder)
		value(bits)
		emit(ir.IRCmpLeI32)
		label(ir.IRJmpIfZero, next)
		load(remainder)
		value(bits)
		emit(ir.IRSubI32)
		store(remainder)
		label(ir.IRLabel, next)
	}
	keepNegative, done := l.newLabel(), l.newLabel()
	load(original)
	value(0)
	emit(ir.IRCmpGtI32)
	label(ir.IRJmpIfZero, keepNegative)
	load(remainder)
	emit(ir.IRNegI32)
	store(result)
	label(ir.IRJmp, done)
	label(ir.IRLabel, keepNegative)
	load(remainder)
	store(result)
	label(ir.IRLabel, done)
	load(result)
	return 1, true, nil
}

func (l *lowerer) canonicalIslandConstantRemainderV2() bool {
	if l == nil || l.physicalOwnerTokenABI == nil || l.canonicalRelease == nil ||
		l.canonicalRelease.sourceCheckedProgramV1 == nil {
		return false
	}
	// Native authority also exists on Auto. Only the current function's checked
	// explicit selector admits this successor emission (decision D-02a).
	explicit := false
	for _, checked := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
		if checked.Name == l.canonicalRelease.name {
			explicit = islandExplicitMemoryRuntimeV2(checked)
			break
		}
	}
	if !explicit {
		return false
	}
	// An ordinary heap-only V2 product does not take this Island path.
	for _, descriptor := range l.canonicalRelease.sourceCheckedProgramV1.ReleaseDescriptors {
		if descriptor.Layout.Kind == releasecontract.ReleaseLayoutIsland {
			return true
		}
	}
	return false
}

func islandExplicitMemoryRuntimeV2(checked semantics.CheckedFunc) bool {
	return checked.ExplicitMemoryRuntimeV2
}

// Match IRFunc's omitempty wire exactly. A false selector retains the previous
// default-lane digest; a true selector becomes part of the lowering evidence.
func writeIslandExplicitMemoryRuntimeV2DigestV2(encoder *jsonDigestEncoder, fn ir.IRFunc) error {
	if !fn.ExplicitMemoryRuntimeV2 {
		return nil
	}
	return encoder.writePart(`,"ExplicitMemoryRuntimeV2":true`)
}
