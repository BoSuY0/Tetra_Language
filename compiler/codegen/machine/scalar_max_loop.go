package machine

import (
	"fmt"
	"tetra_language/compiler/ir/model"
)

type ScalarIntMaxLoopPlan struct {
	Function   Function
	ParamLocal int
	MaxLocal   int
	IndexLocal int
	StartLabel int
	KeepLabel  int
	EndLabel   int
}

func ScalarIntMaxLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarIntMaxLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarIntMaxLoopPlanFromStackIR(fn ir.IRFunc) (ScalarIntMaxLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 1) || fn.LocalSlots < 3 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	maxLocal, indexLocal := m.initialize(0), m.initialize(0)
	startLabel, endLabel := m.indexedHeader(indexLocal, 0)
	m.load(indexLocal, maxLocal)
	m.take(ir.IRCmpGtI32)
	keepLabel := m.take(ir.IRJmpIfZero).Label
	m.load(indexLocal)
	m.store(maxLocal)
	m.bad = m.take(ir.IRLabel).Label != keepLabel || m.bad
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.load(maxLocal)
	if !m.returns() || keepLabel < 0 || step != 1 {
		return ScalarIntMaxLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, maxLocal, "max"); err != nil {
		return ScalarIntMaxLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarIntMaxLoopPlan{}, true, err
	}
	if maxLocal == indexLocal || maxLocal == 0 || indexLocal == 0 ||
		startLabel == keepLabel || keepLabel == endLabel {
		return ScalarIntMaxLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	loopCmp := VReg("t0")
	maxCmp := VReg("t1")
	loopName := scalarLoopLabelName(startLabel)
	keepName := scalarLoopLabelName(keepLabel)
	exitName := scalarLoopLabelName(endLabel)
	updateName := "update"
	out := Function{
		Name:   fn.Name,
		Target: "scalar-int-max-loop",
		Params: []VReg{local(0)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(maxLocal)},
						Imm:  0,
						Note: "loop max = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "loop index = 0",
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
						Defs: []VReg{loopCmp},
						Uses: []VReg{local(indexLocal), local(0)},
						Note: "index < n",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{loopCmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpCmp,
						Defs: []VReg{maxCmp},
						Uses: []VReg{local(indexLocal), local(maxLocal)},
						Note: "index > max",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{maxCmp},
						Target: keepName,
						Note:   "if_zero",
					},
					{Op: OpBranch, Target: updateName},
				},
				Successors: []string{exitName, keepName, updateName},
			},
			{
				Name: updateName,
				Instrs: []Instr{
					{
						Op:   OpMov,
						Defs: []VReg{local(maxLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "max = index",
					},
					{Op: OpBranch, Target: keepName},
				},
				Successors: []string{keepName},
			},
			{
				Name: keepName,
				Instrs: []Instr{
					{
						Op:   OpInc,
						Defs: []VReg{local(indexLocal)},
						Uses: []VReg{local(indexLocal)},
						Note: "index++",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{local(maxLocal)}},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarIntMaxLoopPlan{}, true, err
	}
	return ScalarIntMaxLoopPlan{
		Function:   out,
		ParamLocal: 0,
		MaxLocal:   maxLocal,
		IndexLocal: indexLocal,
		StartLabel: startLabel,
		KeepLabel:  keepLabel,
		EndLabel:   endLabel,
	}, true, nil
}
