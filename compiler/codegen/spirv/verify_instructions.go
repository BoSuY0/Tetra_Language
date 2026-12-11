package spirv

import "fmt"

func (v *verifier) declaration(op uint16, a []uint32) error {
	bad := fmt.Errorf("invalid type, constant, or global operands")
	want := 1
	switch op {
	case opTypeInt, opTypeVector, opTypeMatrix, opTypePointer, opConstant, opVariable:
		want = 3
	case opTypeFloat, opTypeSampledImage, opTypeRuntimeArray, opTypeFunction,
		opConstantTrue, opConstantFalse, opConstantNull:
		want = 2
	case opTypeImage:
		want = 8
	case opTypeStruct:
		want = len(a)
	case opConstantComposite:
		want = 5
	}
	if len(a) == 0 || len(a) != want {
		return bad
	}
	switch op {
	case opConstantTrue, opConstantFalse, opConstant, opConstantComposite, opConstantNull:
		v.require(a[0], typeID)
		if op == opConstantComposite {
			v.useValues(a[2:])
		}
		return v.define(a[1], valueID)
	case opVariable:
		if !validClass(a[2]) {
			return bad
		}
		v.require(a[0], typeID)
		return v.define(a[1], globalID)
	case opTypeInt:
		if a[1] != 32 || a[2] > 1 {
			return bad
		}
	case opTypeFloat:
		if a[1] != 32 {
			return bad
		}
	case opTypeVector, opTypeMatrix:
		if a[2] < 2 || a[2] > 4 {
			return bad
		}
		v.require(a[1], typeID)
	case opTypeSampledImage, opTypeRuntimeArray, opTypeFunction, opTypeImage:
		v.require(a[1], typeID)
	case opTypePointer:
		if !validClass(a[1]) {
			return bad
		}
		v.require(a[2], typeID)
	case opTypeStruct:
		if len(a) < 2 {
			return bad
		}
		for _, id := range a[1:] {
			v.require(id, typeID)
		}
	}
	return v.define(a[0], typeID)
}

func validClass(class uint32) bool {
	switch class {
	case classUniform, classUniformConstant, classStorageBuffer, classInput, classOutput,
		classPushConstant:
		return true
	default:
		return false
	}
}

func (v *verifier) function(op uint16, a []uint32) error {
	bad := fmt.Errorf("invalid function structure or operands")
	switch op {
	case opFunction:
		if len(a) != 4 || v.fn != 0 || a[2] != 0 {
			return bad
		}
		v.fn = a[1]
		v.require(a[0], typeID)
		v.require(a[3], typeID)
		return v.define(a[1], functionID)
	case opLabel:
		if len(a) != 1 || v.fn == 0 || v.open && !v.terminated {
			return bad
		}
		v.open, v.terminated, v.phi = true, false, true
		return v.define(a[0], labelID)
	case opFunctionEnd:
		if len(a) != 0 || !v.terminated {
			return bad
		}
		v.ended = true
		return nil
	}
	if !v.open || v.terminated || v.merge && op != opBranchConditional {
		return bad
	}
	if op != opPhi {
		v.phi = false
	}
	switch op {
	case opSelectionMerge:
		if len(a) != 2 || a[1] != 0 {
			return bad
		}
		v.merge = true
		v.require(a[0], labelID)
		return nil
	case opBranchConditional:
		if len(a) != 3 || !v.merge {
			return bad
		}
		v.merge, v.terminated = false, true
		v.require(a[0], valueID)
		v.require(a[1], labelID)
		v.require(a[2], labelID)
		return nil
	case opBranch:
		if len(a) != 1 {
			return bad
		}
		v.terminated = true
		v.require(a[0], labelID)
		return nil
	case opReturn, opUnreachable:
		if len(a) != 0 {
			return bad
		}
		v.terminated = true
		return nil
	case opStore:
		if len(a) != 2 {
			return bad
		}
		v.useValues(a)
		return nil
	}
	if err := v.resultRefs(op, a); err != nil {
		return err
	}
	v.require(a[0], typeID)
	return v.define(a[1], valueID)
}

func (v *verifier) useValues(ids []uint32) {
	for _, id := range ids {
		v.require(id, valueID)
	}
}

func (v *verifier) resultRefs(op uint16, a []uint32) error {
	want := resultArity(op)
	if want >= 1 && len(a) == 2+want {
		v.useValues(a[2:])
		v.fwidth = v.fwidth || op == opFwidthFine
		return nil
	}
	switch op {
	case opExtInst:
		if len(a) >= 5 && len(a)-4 == extArity(a[3]) {
			v.require(a[2], importID)
			v.useValues(a[4:])
			return nil
		}
	case opAccessChain, opCompositeConstruct:
		if len(a) >= 4 && len(a) <= 6 {
			v.useValues(a[2:])
			return nil
		}
	case opArrayLength, opCompositeExtract:
		if len(a) == 4 {
			v.require(a[2], valueID)
			return nil
		}
	case opImageSampleExplicitLOD:
		if len(a) == 6 && a[4] == imageOperandsLOD {
			v.useValues(a[2:4])
			v.require(a[5], valueID)
			return nil
		}
	case opPhi:
		if v.phi && len(a) == 6 && a[3] != a[5] {
			v.require(a[2], valueID)
			v.require(a[3], labelID)
			v.require(a[4], valueID)
			v.require(a[5], labelID)
			return nil
		}
	}
	return fmt.Errorf("unknown instruction or invalid result operands")
}

func resultArity(op uint16) int {
	switch op {
	case opLoad, opConvertFToU, opConvertFToS, opConvertSToF, opConvertUToF,
		opBitcast, opSNegate, opFNegate, opLogicalNot, opFwidthFine:
		return 1
	case opSampledImage, opIAdd, opFAdd, opISub, opFSub, opIMul, opFMul,
		opUDiv, opSDiv, opFDiv, opUMod, opSRem, opVectorTimesMatrix, opMatrixTimesVector,
		opMatrixTimesMatrix, opDot, opLogicalEqual, opLogicalNotEqual, opLogicalOr,
		opLogicalAnd, opIEqual, opINotEqual, opUGreaterThan, opSGreaterThan,
		opUGreaterEqual, opSGreaterEqual, opULessThan, opSLessThan, opULessEqual,
		opSLessEqual, opFOrdEqual, opFUnordNotEqual, opFOrdLessThan, opFOrdGreaterThan,
		opFOrdLessEqual, opFOrdGreaterEqual:
		return 2
	case opSelect:
		return 3
	default:
		return -1
	}
}

func extArity(op uint32) int {
	switch op {
	case glslFAbs, glslSin, glslCos, glslExp, glslSqrt, glslLength, glslNormalize:
		return 1
	case glslPow, glslFMin, glslUMin, glslSMin, glslFMax, glslUMax, glslSMax:
		return 2
	case glslFClamp, glslUClamp, glslSClamp, glslFMix, glslSmoothStep:
		return 3
	default:
		return -1
	}
}
