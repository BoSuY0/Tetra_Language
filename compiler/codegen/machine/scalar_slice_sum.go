package machine

import (
	"fmt"
	"strings"
	"tetra_language/compiler/ir/model"
)

type ScalarI32SliceSumLoopPlan struct {
	Function   Function
	BaseLocal  int
	LenLocal   int
	IndexLocal int
	TotalLocal int
	Step       int32
	StartLabel int
	EndLabel   int
	ProofID    string
}

func ScalarI32SliceSumLoopFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarI32SliceSumLoopPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarI32SliceSumLoopPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarI32SliceSumLoopPlan, bool, error) {
	sourceBase, validCallABI := logicalSourceLocalBaseForCallABIV3(fn)
	if fn.ReturnSlots != 1 || !validCallABI ||
		!hasLogicalParamSlotsForCallABIV3(fn, 2) || fn.LocalSlots < sourceBase+4 {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	totalLocal, indexLocal := m.initialize(0), m.initialize(0)
	startLabel, endLabel := m.indexedHeader(indexLocal, sourceBase+1)
	m.load(totalLocal, sourceBase, sourceBase+1, indexLocal)
	proof := m.take(ir.IRIndexLoadI32Unchecked).ProofID
	m.take(ir.IRAddI32)
	m.store(totalLocal)
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.load(totalLocal)
	if !m.returns() || !validScalarLoopStep(step) || !strings.HasPrefix(proof, "proof:while:") {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, totalLocal, "total"); err != nil {
		return ScalarI32SliceSumLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarI32SliceSumLoopPlan{}, true, err
	}
	if totalLocal == indexLocal || totalLocal < fn.ParamSlots ||
		indexLocal < fn.ParamSlots {
		return ScalarI32SliceSumLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg(fmt.Sprintf("local%d", slot)) }
	cmp := VReg("t0")
	elem := VReg("t1")
	stepReg := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	entryInstrs := []Instr{
		{Op: OpMov, Defs: []VReg{local(totalLocal)}, Imm: 0, Note: "total = 0"},
		{Op: OpMov, Defs: []VReg{local(indexLocal)}, Imm: 0, Note: "index = 0"},
	}
	if step != 1 {
		entryInstrs = append(
			entryInstrs,
			Instr{
				Op:   OpMov,
				Defs: []VReg{stepReg},
				Imm:  int64(step),
				Note: "loop step",
			},
		)
	}
	entryInstrs = append(entryInstrs, Instr{Op: OpBranch, Target: loopName})
	advanceInstr := Instr{
		Op:   OpInc,
		Defs: []VReg{local(indexLocal)},
		Uses: []VReg{local(indexLocal)},
		Note: "index++",
	}
	if step != 1 {
		advanceInstr = Instr{
			Op:   OpAdd,
			Defs: []VReg{local(indexLocal)},
			Uses: []VReg{local(indexLocal), stepReg},
			Note: "index += step",
		}
	}
	out := Function{
		Name:   fn.Name,
		Target: "scalar-i32-slice-sum",
		Params: []VReg{local(sourceBase), local(sourceBase + 1)},
		Blocks: []Block{
			{
				Name:       "entry",
				Instrs:     entryInstrs,
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpCmp,
						Defs: []VReg{cmp},
						Uses: []VReg{local(indexLocal), local(sourceBase + 1)},
						Note: "index < len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: exitName,
						Note:   "if_zero",
					},
					{
						Op:   OpIndexLoad,
						Defs: []VReg{elem},
						Uses: []VReg{
							local(sourceBase),
							local(sourceBase + 1),
							local(indexLocal),
						},
						Note: proof,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(totalLocal)},
						Uses: []VReg{local(totalLocal), elem},
						Note: "total += xs[index]",
					},
					advanceInstr,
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
		return ScalarI32SliceSumLoopPlan{}, true, err
	}
	return ScalarI32SliceSumLoopPlan{
		Function:   out,
		BaseLocal:  sourceBase,
		LenLocal:   sourceBase + 1,
		IndexLocal: indexLocal,
		TotalLocal: totalLocal,
		Step:       step,
		StartLabel: startLabel,
		EndLabel:   endLabel,
		ProofID:    proof,
	}, true, nil
}
