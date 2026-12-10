package machine

import (
	"fmt"
	"tetra_language/compiler/ir/model"
)

type ScalarIntSumSquaresLoopPlan struct {
	Function   Function
	ParamLocal int
	IndexLocal int
	TotalLocal int
	StartLabel int
	EndLabel   int
}

func ScalarIntSumSquaresLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntSumSquaresLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntSumSquaresLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntSumSquaresLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	indexLocal, totalLocal := m.initialize(0), m.initialize(0)
	startLabel, endLabel := m.indexedHeader(indexLocal, 0)
	m.load(totalLocal, indexLocal, indexLocal)
	m.take(ir.IRMulI32)
	m.take(ir.IRAddI32)
	m.store(totalLocal)
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.load(totalLocal)
	if !m.returns() || step != 1 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntSumSquaresLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarIntSumSquaresLoopPlan{}, true, err
	}
	if indexLocal == totalLocal || indexLocal == 0 || totalLocal == 0 {
		return ScalarIntSumSquaresLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	square := VReg("t1")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-sum-squares-loop",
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
						Defs: []VReg{square},
						Uses: []VReg{local(indexLocal), local(indexLocal)},
						Note: "index * index",
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), square},
						Note: "total += index * index",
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
		return ScalarIntSumSquaresLoopPlan{}, true, err
	}
	return ScalarIntSumSquaresLoopPlan{
		Function:   out,
		ParamLocal: 0,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		StartLabel: startLabel,
		EndLabel:   endLabel,
	}, true, nil
}
