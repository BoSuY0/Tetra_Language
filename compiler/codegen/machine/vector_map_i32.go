package machine

import ir "tetra_language/compiler/ir/model"

type ScalarI32MapAddConstLoopPlan struct {
	Function   Function
	BaseLocal  int
	LenLocal   int
	IndexLocal int
	TempLocal  int
	Addend     int32
	StartLabel int
	EndLabel   int
	ProofID    string
}

type VectorI32x4MapAddConstPlan struct {
	Function           Function
	ScalarPlan         ScalarI32MapAddConstLoopPlan
	LaneCount          int
	Addend             int32
	SafeUnaligned      bool
	TailHandling       string
	ScalarFallback     string
	NoAliasRequirement string
	ProofID            string
}

func ScalarI32MapAddConstFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := ScalarI32MapAddConstPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func ScalarI32MapAddConstPlanFromStackIR(
	fn ir.IRFunc,
) (ScalarI32MapAddConstLoopPlan, bool, error) {
	if fn.ReturnSlots != 1 || !hasLogicalParamSlotsForCallABIV3(fn, 2) || fn.LocalSlots < 4 {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	m := stackLoopMatch{rest: fn.Instrs}
	indexLocal := m.initialize(0)
	startLabel, endLabel := m.indexedHeader(indexLocal, 1)
	// The loop reads and writes the same slice at an index in [0, len).
	m.load(0, 1, indexLocal)
	proof := m.take(ir.IRIndexLoadI32Unchecked).ProofID
	addend := m.take(ir.IRConstI32).Imm
	m.take(ir.IRAddI32)
	tempLocal := m.take(ir.IRStoreLocal).Local
	m.load(0, 1, indexLocal, tempLocal)
	m.take(ir.IRIndexStoreI32)
	step := m.update(indexLocal, ir.IRAddI32)
	m.close(startLabel, endLabel)
	m.constant(0)
	if !m.returns() || step != 1 || proof == "" {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}
	if err := validateScalarLoopLocal(fn, indexLocal, "index"); err != nil {
		return ScalarI32MapAddConstLoopPlan{}, true, err
	}
	if err := validateScalarLoopLocal(fn, tempLocal, "temp"); err != nil {
		return ScalarI32MapAddConstLoopPlan{}, true, err
	}
	if indexLocal == tempLocal || indexLocal < fn.ParamSlots ||
		tempLocal < fn.ParamSlots {
		return ScalarI32MapAddConstLoopPlan{}, false, nil
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	cmp := VReg("t0")
	elem := VReg("t1")
	add := VReg("t2")
	loopName := scalarLoopLabelName(startLabel)
	exitName := scalarLoopLabelName(endLabel)
	out := Function{
		Name:   fn.Name,
		Target: "scalar-i32-map-add-const",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{Op: OpMov, Defs: []VReg{"zero"}, Imm: 0, Note: "return code = 0"},
					{
						Op:   OpMov,
						Defs: []VReg{local(indexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{
						Op:   OpMov,
						Defs: []VReg{add},
						Imm:  int64(addend),
						Note: "map addend",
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
						Uses: []VReg{local(indexLocal), local(1)},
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
						Uses: []VReg{local(0), local(1), local(indexLocal)},
						Note: proof,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(tempLocal)},
						Uses: []VReg{elem, add},
						Note: "xs[index] + addend",
					},
					{
						Op: OpIndexStore,
						Uses: []VReg{
							local(0),
							local(1),
							local(indexLocal),
							local(tempLocal),
						},
						Note: proof + "; store uses same range proof",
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
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return ScalarI32MapAddConstLoopPlan{}, true, err
	}
	return ScalarI32MapAddConstLoopPlan{
		Function:   out,
		BaseLocal:  0,
		LenLocal:   1,
		IndexLocal: indexLocal,
		TempLocal:  tempLocal,
		Addend:     addend,
		StartLabel: startLabel,
		EndLabel:   endLabel,
		ProofID:    proof,
	}, true, nil
}

func VectorI32x4MapAddConstFunctionFromStackIR(fn ir.IRFunc) (Function, bool, error) {
	plan, ok, err := VectorI32x4MapAddConstPlanFromStackIR(fn)
	return plan.Function, ok, err
}

func VectorI32x4MapAddConstPlanFromStackIR(
	fn ir.IRFunc,
) (VectorI32x4MapAddConstPlan, bool, error) {
	scalar, ok, err := ScalarI32MapAddConstPlanFromStackIR(fn)
	if err != nil || !ok {
		return VectorI32x4MapAddConstPlan{}, ok, err
	}

	local := func(slot int) VReg { return VReg("local" + itoa(slot)) }
	lane := VReg("vlane")
	cmp := VReg("vcmp")
	vadd := VReg("vadd")
	vchunk := VReg("vchunk")
	loopName := scalarLoopLabelName(scalar.StartLabel)
	tailName := "vector_tail"
	exitName := scalarLoopLabelName(scalar.EndLabel)
	proofNote := scalar.ProofID + ("; safe unaligned i32x4 map load/store; single mutable " +
		"slice in-place map")

	out := Function{
		Name:   fn.Name,
		Target: "vector-i32x4-map-add-const-plan",
		Params: []VReg{local(0), local(1)},
		Blocks: []Block{
			{
				Name: "entry",
				Instrs: []Instr{
					{Op: OpMov, Defs: []VReg{"zero"}, Imm: 0, Note: "return code = 0"},
					{
						Op:   OpMov,
						Defs: []VReg{local(scalar.IndexLocal)},
						Imm:  0,
						Note: "index = 0",
					},
					{Op: OpMov, Defs: []VReg{lane}, Imm: 4, Note: "i32x4 lane count"},
					{
						Op:   OpVectorSplatI32x4,
						Defs: []VReg{vadd},
						Imm:  int64(scalar.Addend),
						Note: "broadcast map addend",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName},
			},
			{
				Name: loopName,
				Instrs: []Instr{
					{
						Op:   OpVectorCanMapI32x4,
						Defs: []VReg{cmp},
						Uses: []VReg{local(1), local(scalar.IndexLocal)},
						Note: "index + 4 <= len",
					},
					{
						Op:     OpBranchIf,
						Uses:   []VReg{cmp},
						Target: tailName,
						Note:   "if fewer than four elements remain",
					},
					{
						Op:   OpVectorLoadI32x4Unaligned,
						Defs: []VReg{vchunk},
						Uses: []VReg{local(0), local(1), local(scalar.IndexLocal)},
						Note: proofNote,
					},
					{
						Op:   OpVectorAddI32x4,
						Defs: []VReg{vchunk},
						Uses: []VReg{vchunk, vadd},
						Note: "vector xs[index:index+4] += addend",
					},
					{
						Op: OpVectorStoreI32x4Unaligned,
						Uses: []VReg{
							local(0),
							local(1),
							local(scalar.IndexLocal),
							vchunk,
						},
						Note: proofNote,
					},
					{
						Op:   OpAdd,
						Defs: []VReg{local(scalar.IndexLocal)},
						Uses: []VReg{local(scalar.IndexLocal), lane},
						Note: "index += 4",
					},
					{Op: OpBranch, Target: loopName},
				},
				Successors: []string{loopName, tailName},
			},
			{
				Name: tailName,
				Instrs: []Instr{
					{
						Op: OpTailScalarI32Map,
						Uses: []VReg{
							local(0),
							local(1),
							local(scalar.IndexLocal),
							vadd,
						},
						Note: scalar.ProofID + "; scalar tail handles len % 4",
					},
					{Op: OpBranch, Target: exitName},
				},
				Successors: []string{exitName},
			},
			{
				Name: exitName,
				Instrs: []Instr{
					{Op: OpReturn, Uses: []VReg{"zero"}, Note: "returns 0"},
				},
			},
		},
	}
	if err := VerifyFunction(out); err != nil {
		return VectorI32x4MapAddConstPlan{}, true, err
	}
	return VectorI32x4MapAddConstPlan{
		Function:           out,
		ScalarPlan:         scalar,
		LaneCount:          4,
		Addend:             scalar.Addend,
		SafeUnaligned:      true,
		TailHandling:       "scalar_tail",
		ScalarFallback:     scalar.Function.Target,
		NoAliasRequirement: "not_required_single_mutable_slice_in_place",
		ProofID:            scalar.ProofID,
	}, true, nil
}
