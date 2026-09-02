package linux_x86

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

const (
	scalarI64DivHelperV1 = "__tetra_compiler_i64_div_v1"
	scalarI64RemHelperV1 = "__tetra_compiler_i64_rem_v1"
)

func scalarI64HelpersNeededV1(funcs []ir.IRFunc) (needDiv bool, needRem bool) {
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			switch instr.Kind {
			case ir.IRDivI64:
				needDiv = true
			case ir.IRModI64:
				needRem = true
			}
		}
	}
	return needDiv, needRem
}

func scalarTrapNeededV1(funcs []ir.IRFunc) bool {
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			switch instr.Kind {
			case ir.IRDivI32, ir.IRModI32, ir.IRDivU32, ir.IRModU32,
				ir.IRDivI64, ir.IRModI64:
				return true
			}
		}
	}
	return false
}

func emitI64DivRemHelperV1(
	e *emitter,
	remainder bool,
	callPatches *[]callPatch,
	dataPatches *[]dataPatch,
	returnedDiagnosticDataIndex int,
) error {
	const (
		lhsLo     = int32(-4)
		lhsHi     = int32(-8)
		rhsLo     = int32(-12)
		rhsHi     = int32(-16)
		quotLo    = int32(-20)
		quotHi    = int32(-24)
		remLo     = int32(-28)
		remHi     = int32(-32)
		signQuot  = int32(-36)
		signRem   = int32(-40)
		loopCount = int32(-44)
		savedEbx  = int32(-48)
	)

	e.pushEbp()
	e.movEbpEsp()
	e.subEspImm32(48)
	e.movMemEbpDispEbx(savedEbx)

	// The caller invokes this helper directly over the evaluation stack. At
	// entry the most recently pushed rhs high word is nearest the return
	// address, followed by rhs low, lhs high and lhs low.
	e.movEaxFromEbpDisp(20)
	e.movMemEbpDispEax(lhsLo)
	e.movEaxFromEbpDisp(16)
	e.movMemEbpDispEax(lhsHi)
	e.movEaxFromEbpDisp(12)
	e.movMemEbpDispEax(rhsLo)
	e.movEaxFromEbpDisp(8)
	e.movMemEbpDispEax(rhsHi)

	// A zero divisor is always routed through the frozen language trap.
	e.movEaxFromEbpDisp(rhsLo)
	e.movEdxFromEbpDisp(rhsHi)
	e.orEaxEdx()
	nonzero := e.jnzRel32()
	if dataPatches == nil || returnedDiagnosticDataIndex < 0 {
		return fmt.Errorf("x86 scalar trap helper: missing returned-diagnostic data")
	}
	emitScalarTrapCallV1(
		e,
		callPatches,
		dataPatches,
		returnedDiagnosticDataIndex,
	)
	if err := e.patchRel32(nonzero, len(e.buf)); err != nil {
		return err
	}

	// Signed MIN / -1 is defined rather than delegated to idiv.
	e.movEaxFromEbpDisp(lhsLo)
	e.cmpEaxImm32(0)
	notMinimum := []int{e.jnzRel32()}
	e.movEdxFromEbpDisp(lhsHi)
	e.cmpEdxImm32(0x80000000)
	notMinimum = append(notMinimum, e.jnzRel32())
	e.movEaxFromEbpDisp(rhsLo)
	e.cmpEaxImm32(0xffffffff)
	notMinimum = append(notMinimum, e.jnzRel32())
	e.movEdxFromEbpDisp(rhsHi)
	e.cmpEdxImm32(0xffffffff)
	notMinimum = append(notMinimum, e.jnzRel32())
	if remainder {
		e.xorEaxEax()
		e.xorEdxEdx()
	} else {
		e.xorEaxEax()
		e.movEdxImm32(0x80000000)
	}
	emitScalarHelperReturnV1(e, savedEbx)
	normalAt := len(e.buf)
	for _, branch := range notMinimum {
		if err := e.patchRel32(branch, normalAt); err != nil {
			return err
		}
	}

	// Record result signs, then convert both operands to unsigned magnitudes.
	e.movEaxFromEbpDisp(lhsHi)
	e.shrEaxImm8(31)
	e.movMemEbpDispEax(signRem)
	e.movEaxFromEbpDisp(rhsHi)
	e.shrEaxImm8(31)
	e.movEcxFromEbpDisp(signRem)
	e.xorEaxEcx()
	e.movMemEbpDispEax(signQuot)

	e.movEaxFromEbpDisp(signRem)
	e.testEaxEax()
	lhsMagnitudeReady := e.jzRel32()
	emitNegatePairV1(e, lhsLo, lhsHi)
	if err := e.patchRel32(lhsMagnitudeReady, len(e.buf)); err != nil {
		return err
	}
	e.movEaxFromEbpDisp(rhsHi)
	e.testEaxEax()
	rhsMagnitudeReady := e.jgeRel32()
	emitNegatePairV1(e, rhsLo, rhsHi)
	if err := e.patchRel32(rhsMagnitudeReady, len(e.buf)); err != nil {
		return err
	}

	for _, slot := range []int32{quotLo, quotHi, remLo, remHi} {
		e.movMemEbpDispImm32(slot, 0)
	}
	e.movMemEbpDispImm32(loopCount, 64)

	loopAt := len(e.buf)
	// remainder = (remainder << 1) | dividend.bit63
	e.movEaxFromEbpDisp(remLo)
	e.movEdxFromEbpDisp(remHi)
	e.shlEaxImm8(1)
	e.rclEdxImm8(1)
	e.movEcxFromEbpDisp(lhsHi)
	e.testEcxEcx()
	noDividendBit := e.jgeRel32()
	e.orEaxImm8(1)
	if err := e.patchRel32(noDividendBit, len(e.buf)); err != nil {
		return err
	}
	e.movMemEbpDispEax(remLo)
	e.movMemEbpDispEdx(remHi)

	// dividend <<= 1
	e.movEaxFromEbpDisp(lhsLo)
	e.movEdxFromEbpDisp(lhsHi)
	e.shlEaxImm8(1)
	e.rclEdxImm8(1)
	e.movMemEbpDispEax(lhsLo)
	e.movMemEbpDispEdx(lhsHi)

	// quotient <<= 1
	e.movEaxFromEbpDisp(quotLo)
	e.movEdxFromEbpDisp(quotHi)
	e.shlEaxImm8(1)
	e.rclEdxImm8(1)
	e.movMemEbpDispEax(quotLo)
	e.movMemEbpDispEdx(quotHi)

	// If remainder >= divisor, subtract and set the quotient low bit.
	e.movEdxFromEbpDisp(remHi)
	e.movEbxFromEbpDisp(rhsHi)
	e.cmpEdxEbx()
	highGreater := e.jaRel32()
	skipSubtract := []int{e.jbRel32()}
	e.movEaxFromEbpDisp(remLo)
	e.movEcxFromEbpDisp(rhsLo)
	e.cmpEaxEcx()
	skipSubtract = append(skipSubtract, e.jbRel32())
	subtractAt := len(e.buf)
	if err := e.patchRel32(highGreater, subtractAt); err != nil {
		return err
	}
	e.movEaxFromEbpDisp(remLo)
	e.movEcxFromEbpDisp(rhsLo)
	e.movEdxFromEbpDisp(remHi)
	e.movEbxFromEbpDisp(rhsHi)
	e.subEaxEcx()
	e.sbbEdxEbx()
	e.movMemEbpDispEax(remLo)
	e.movMemEbpDispEdx(remHi)
	e.movEaxFromEbpDisp(quotLo)
	e.orEaxImm8(1)
	e.movMemEbpDispEax(quotLo)
	skipAt := len(e.buf)
	for _, branch := range skipSubtract {
		if err := e.patchRel32(branch, skipAt); err != nil {
			return err
		}
	}

	e.decMemEbpDisp(loopCount)
	loopAgain := e.jnzRel32()
	if err := e.patchRel32(loopAgain, loopAt); err != nil {
		return err
	}

	e.movEaxFromEbpDisp(signQuot)
	e.testEaxEax()
	quotientSignReady := e.jzRel32()
	emitNegatePairV1(e, quotLo, quotHi)
	if err := e.patchRel32(quotientSignReady, len(e.buf)); err != nil {
		return err
	}
	e.movEaxFromEbpDisp(signRem)
	e.testEaxEax()
	remainderSignReady := e.jzRel32()
	emitNegatePairV1(e, remLo, remHi)
	if err := e.patchRel32(remainderSignReady, len(e.buf)); err != nil {
		return err
	}

	if remainder {
		e.movEaxFromEbpDisp(remLo)
		e.movEdxFromEbpDisp(remHi)
	} else {
		e.movEaxFromEbpDisp(quotLo)
		e.movEdxFromEbpDisp(quotHi)
	}
	emitScalarHelperReturnV1(e, savedEbx)
	return nil
}

func emitNegatePairV1(e *emitter, low int32, high int32) {
	e.movEaxFromEbpDisp(low)
	e.movEdxFromEbpDisp(high)
	e.negEax()
	e.adcEdxImm8(0)
	e.negEdx()
	e.movMemEbpDispEax(low)
	e.movMemEbpDispEdx(high)
}

func emitScalarHelperReturnV1(e *emitter, savedEbx int32) {
	e.movEbxFromEbpDisp(savedEbx)
	e.leave()
	e.ret()
}
