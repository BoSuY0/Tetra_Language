package machine

import (
	"fmt"
	"tetra_language/compiler/ir/model"
)

type ScalarIntAffineLoopPlan struct {
	Function   Function
	ParamLocal int
	IndexLocal int
	TotalLocal int
	Scale      int32
	Bias       int32
	StartLabel int
	EndLabel   int
}

func ScalarIntAffineLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntAffineLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntAffineLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntAffineLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	indexLocal, totalLocal := m.initialize(0), m.initialize(0)
	startLabel, endLabel := m.indexedHeader(indexLocal, 0)
	m.load(totalLocal, indexLocal)
	scale := m.take(ir.IRConstI32).Imm
	m.take(ir.IRMulI32)
	bias := m.take(ir.IRConstI32).Imm
	m.take(ir.IRAddI32)
	m.take(ir.IRAddI32)
	m.store(totalLocal)
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.load(totalLocal)
	if !m.returns() || step != 1 ||
		!validScalarAffineConstant(scale) || !validScalarAffineConstant(bias) {
		return ScalarIntAffineLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntAffineLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarIntAffineLoopPlan{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return ScalarIntAffineLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	scaleReg := VReg("t1")
	biasReg := VReg("t2")
	scaled := VReg("t3")
	affine := VReg("t4")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-affine-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "loop index = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(totalLocal)},
						Imm:  0,
						Note: "loop total = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{scaleReg},
						Imm:  int64(scale),
						Note: "affine scale",
					},
					{
						Op:   OpMov,
						Defs: []VReg{biasReg},
						Imm:  int64(bias),
						Note: "affine bias",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpMul,
						Defs: []VReg{scaled},
						Uses: []VReg{local(indexLocal), scaleReg},
						Note: "index * scale",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{affine},
						Uses: []VReg{scaled, biasReg},
						Note: "index * scale + bias",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), affine},
						Note: "total += index * scale + bias",
					},
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(totalLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntAffineLoopPlan{}, true, err
	}
	return ScalarIntAffineLoopPlan{
		Function:   out,
		ParamLocal: 0,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		Scale:      scale,
		Bias:       bias,
		StartLabel: startLabel,
		EndLabel:   endLabel,
	}, true, nil
}

func validScalarAffineConstant(value int32) bool {
	return value >= 1 && value <= 127
}

// ScalarIntCallLoopFunctionFromStackIR describes the bounded example in the
// legacy optimizer report. Native code generation uses the executable SSA CFG.
func ScalarIntCallLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	callABI := SysVCallABIInfo()
	if fn.ReturnSlots != 1 {
		return Function{}, false, nil
	}
	if !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return Function{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	indexLocal, totalLocal := m.initialize(0), m.initialize(0)
	startLabel, endLabel := m.indexedHeader(indexLocal, 0)
	m.load(totalLocal, indexLocal)
	call := m.take(ir.IRCall)
	m.take(ir.IRAddI32)
	m.store(totalLocal)
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.load(totalLocal)
	if !m.returns() || step != 1 || call.Name == "" || call.ArgSlots != 1 || call.RetSlots != 1 ||
		callABI.MaxArgSlots < int(call.ArgSlots) || callABI.MaxRetSlots < int(call.RetSlots) {
		return Function{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return Function{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return Function{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return Function{}, false, nil
	}
	loc := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	index, total, bound := loc(indexLocal), loc(totalLocal), loc(0)
	cmp, result := VReg("cmp"), VReg("call_result")
	loop, exit := scalarLoopLabelName(startLabel), scalarLoopLabelName(endLabel)
	out := Function{
		Name: fn.Name, Target: "scalar-int-call-loop", Params: []VReg{bound},
		Blocks: []Block{
			{Name: "entry", Successors: []string{loop}, Instrs: []Instr{
				{Op: OpMov, Defs: []VReg{index}},
				{Op: OpMov, Defs: []VReg{total}},
				{Op: OpBranch, Target: loop},
			}},
			{Name: loop, Successors: []string{exit, loop}, Instrs: []Instr{
				{Op: OpCmp, Defs: []VReg{cmp}, Uses: []VReg{index, bound}},
				{Op: OpBranchIf, Uses: []VReg{cmp}, Target: exit, Note: "if_zero"},
				{Op: OpCall, Defs: []VReg{result}, Uses: []VReg{index}, Call: call.Name,
					ABI: callABI.Name, Clobbers: callABI.Clobbers},
				{Op: OpAdd, Defs: []VReg{total}, Uses: []VReg{total, result}},
				{Op: OpInc, Defs: []VReg{index}, Uses: []VReg{index}},
				{Op: OpBranch, Target: loop},
			}},
			{Name: exit, Instrs: []Instr{{Op: OpReturn, Uses: []VReg{total}}}},
		},
	}
	return out, true, VerifyFunction(out)
}
