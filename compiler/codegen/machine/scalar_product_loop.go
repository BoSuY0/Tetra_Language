package machine

import (
	"fmt"
	"tetra_language/compiler/ir/model"
)

type ScalarIntProductLoopPlan struct {
	Function     Function
	ParamLocal   int
	IndexLocal   int
	ProductLocal int
	StartLabel   int
	EndLabel     int
}

func ScalarIntProductLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntProductLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntProductLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarIntProductLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	indexLocal, productLocal := m.initialize(0), m.initialize(1)
	startLabel, endLabel := m.indexedHeader(indexLocal, 0)
	m.load(productLocal, indexLocal)
	m.constant(1)
	m.take(ir.IRAddI32)
	m.take(ir.IRMulI32)
	m.store(productLocal)
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.load(productLocal)
	if !m.returns() || step != 1 {
		return ScalarIntProductLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntProductLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, productLocal, "product"); err != nil {
		return ScalarIntProductLoopPlan{}, true, err
	}
	if indexLocal == productLocal || indexLocal == 0 || productLocal == 0 {
		return ScalarIntProductLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	one := VReg("t1")
	factor := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-product-loop",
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
						Defs: []VReg{local(productLocal)},
						Imm:  1,
						Note: "loop product = 1",
					},
					{Op: OpMov, Defs: []VReg{one}, Imm: 1, Note: "one"},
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
						Op:   OpAdd,
						Defs: []VReg{factor},
						Uses: []VReg{local(indexLocal), one},
						Note: "index + 1",
					},
					{
						Op:   OpMul,
						Defs: []VReg{local(productLocal)},
						Uses: []VReg{local(productLocal), factor},
						Note: "product *= index + 1",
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
					{Op: OpReturn, Uses: []VReg{local(productLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntProductLoopPlan{}, true, err
	}
	return ScalarIntProductLoopPlan{
		Function:     out,
		ParamLocal:   0,
		IndexLocal:   indexLocal,
		ProductLocal: productLocal,
		StartLabel:   startLabel,
		EndLabel:     endLabel,
	}, true, nil
}
