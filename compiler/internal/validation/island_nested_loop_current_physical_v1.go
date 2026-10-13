package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// verifyLoopCurrentOwnerPhysicalCandidateV1 is private and cannot lift the
// public final-output quarantine. It checks the complete pre-opt function
// identity before the independent dynamic-loop proof below can run.
func verifyLoopCurrentOwnerPhysicalCandidateV1(
	plan *allocplan.Plan, actual, summary *ir.IRProgram,
) error {
	if plan == nil || actual == nil || summary == nil ||
		len(plan.LoopCurrentOwnerPhisV1) != 1 ||
		len(plan.LoopCurrentOwnerPhysicalV1) != 1 ||
		plan.ReleaseABI != releasecontract.ReleaseABIV1 {
		return fmt.Errorf("loop current owner: missing canonical candidate inputs")
	}
	if err := allocplan.VerifyLowered(plan); err != nil {
		return fmt.Errorf("loop current owner: invalid lowered source: %w", err)
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhysicalRowsV1(plan); err != nil {
		return err
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(plan, actual); err != nil {
		return fmt.Errorf("loop current owner: actual source/IR grammar: %w", err)
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(plan, summary); err != nil {
		return fmt.Errorf("loop current owner: summary source/IR grammar: %w", err)
	}
	actualFuncs, err := loopCurrentUniqueFunctionsV1(actual)
	if err != nil {
		return err
	}
	summaryFuncs, err := loopCurrentUniqueFunctionsV1(summary)
	if err != nil {
		return err
	}
	if len(actualFuncs) != len(summaryFuncs) {
		return fmt.Errorf("loop current owner: actual and summary function sets differ")
	}
	for name, fn := range actualFuncs {
		summaryFn, found := summaryFuncs[name]
		if !found {
			return fmt.Errorf("loop current owner: summary omitted function %q", name)
		}
		actualWire, actualErr := json.Marshal(fn)
		summaryWire, summaryErr := json.Marshal(summaryFn)
		if actualErr != nil || summaryErr != nil ||
			!bytes.Equal(actualWire, summaryWire) {
			return fmt.Errorf("loop current owner: summary function %q differs", name)
		}
	}
	if actual.MainName != summary.MainName || actual.MainIndex != summary.MainIndex {
		return fmt.Errorf("loop current owner: actual and summary entry selectors differ")
	}
	seenPlan := make(map[string]bool, len(plan.Functions))
	for _, fn := range plan.Functions {
		if fn.Name == "" || seenPlan[fn.Name] {
			return fmt.Errorf("loop current owner: duplicate or empty plan function %q", fn.Name)
		}
		seenPlan[fn.Name] = true
	}
	for index, row := range plan.LoopCurrentOwnerPhysicalV1 {
		if index >= len(plan.LoopCurrentOwnerPhisV1) || !seenPlan[row.Function] {
			return fmt.Errorf("loop current owner: physical function lacks unique plan")
		}
		fn, found := actualFuncs[row.Function]
		summaryFn, summaryFound := summaryFuncs[row.Function]
		if !found || !summaryFound {
			return fmt.Errorf("loop current owner: missing actual or summary function %q", row.Function)
		}
		if err := loopCurrentPhysicalFunctionIdentityV1(row, fn); err != nil {
			return err
		}
		if err := loopCurrentPhysicalFunctionIdentityV1(row, summaryFn); err != nil {
			return fmt.Errorf("loop current owner: summary: %w", err)
		}
		control, err := loopCurrentControlForFuncV1(fn)
		if err != nil {
			return err
		}
		summaryControl, err := loopCurrentControlForFuncV1(summaryFn)
		if err != nil {
			return fmt.Errorf("loop current owner: summary: %w", err)
		}
		if err := proveLoopCurrentPhysicalFunctionV1(
			plan, plan.LoopCurrentOwnerPhisV1[index], row, fn, control,
		); err != nil {
			return err
		}
		if err := proveLoopCurrentPhysicalFunctionV1(
			plan, plan.LoopCurrentOwnerPhisV1[index], row, summaryFn,
			summaryControl,
		); err != nil {
			return fmt.Errorf("loop current owner: summary: %w", err)
		}
	}
	return nil
}

func loopCurrentUniqueFunctionsV1(program *ir.IRProgram) (map[string]ir.IRFunc, error) {
	result := make(map[string]ir.IRFunc, len(program.Funcs))
	for _, fn := range program.Funcs {
		if fn.Name == "" {
			return nil, fmt.Errorf("loop current owner: empty IR function name")
		}
		if _, exists := result[fn.Name]; exists {
			return nil, fmt.Errorf("loop current owner: duplicate IR function %q", fn.Name)
		}
		result[fn.Name] = fn
	}
	if program.MainName != "" {
		if program.MainIndex < 0 || program.MainIndex >= len(program.Funcs) ||
			program.Funcs[program.MainIndex].Name != program.MainName {
			return nil, fmt.Errorf("loop current owner: invalid IR main selector")
		}
	}
	return result, nil
}

func loopCurrentPhysicalFunctionIdentityV1(
	row allocplan.LoopCurrentOwnerPhysicalV1, fn ir.IRFunc,
) error {
	if row.LiteralV2 != nil {
		return literalIslandLoopPhysicalIdentityV2(row, fn)
	}
	if fn.Name != row.Function || !fn.NativeIslandCapabilityV2 ||
		!fn.RequiresMemDomain || !fn.RequiresCallABIDigest ||
		fn.CallABIDigest == "" || fn.LogicalCallABIDigest == "" ||
		fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 ||
		fn.SourceValueBaseLocal != 2 || fn.ParamSlots != 3 ||
		fn.ReturnSlots != 1 || len(fn.OwnedParams) != 0 ||
		len(fn.ParamScalarKinds) != 3 ||
		fn.ParamScalarKinds[0] != ir.IRScalarI64V1 ||
		fn.ParamScalarKinds[1] != ir.IRScalarI64V1 ||
		fn.ParamScalarKinds[2] != ir.IRScalarI32V1 ||
		len(fn.ReturnScalarKinds) != 1 ||
		fn.ReturnScalarKinds[0] != ir.IRScalarI32V1 ||
		fn.ParamSlots > fn.LocalSlots ||
		len(fn.LocalScalarKinds) != fn.LocalSlots ||
		fn.LocalScalarKinds[0] != fn.ParamScalarKinds[0] ||
		fn.LocalScalarKinds[1] != fn.ParamScalarKinds[1] ||
		fn.LocalScalarKinds[2] != fn.ParamScalarKinds[2] {
		return fmt.Errorf(
			"loop current owner: %s lacks native Memory-bound function identity",
			row.Function,
		)
	}
	for _, local := range []int{
		row.IndexLocal, row.LimitLocal,
		row.Root.Present, row.Root.Capability, row.Root.Tag,
		row.Scratch.Present, row.Scratch.Capability, row.Scratch.Tag,
	} {
		if local < 0 || local >= fn.LocalSlots ||
			local == fn.MemoryDomainLocal || local == fn.AllocatorAuthorityLocal {
			return fmt.Errorf("loop current owner: %s invalid or hidden physical slot", row.Function)
		}
	}
	if row.IndexLocal == row.LimitLocal ||
		!loopCurrentDistinctSlotsV1(row.Root, row.Scratch) {
		return fmt.Errorf("loop current owner: %s aliased physical slots", row.Function)
	}
	for _, triple := range []allocplan.LoopCurrentOwnerSlotTripleV1{row.Root, row.Scratch} {
		for offset, local := range []int{triple.Present, triple.Capability, triple.Tag} {
			if fn.LocalScalarKinds[local] != triple.Kinds[offset] {
				return fmt.Errorf("loop current owner: %s physical scalar kind changed", row.Function)
			}
		}
	}
	raw, err := json.Marshal(fn)
	if err != nil || !bytes.Equal(raw, row.PreOptIRFuncWire) {
		return fmt.Errorf("loop current owner: %s complete pre-opt function changed", row.Function)
	}
	digest, err := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil || digest != row.PreOptIRFuncDigest {
		return fmt.Errorf("loop current owner: %s pre-opt function digest changed", row.Function)
	}
	return nil
}

func loopCurrentDistinctSlotsV1(
	root, scratch allocplan.LoopCurrentOwnerSlotTripleV1,
) bool {
	seen := make(map[int]bool, 6)
	for _, local := range []int{
		root.Present, root.Capability, root.Tag,
		scratch.Present, scratch.Capability, scratch.Tag,
	} {
		if seen[local] {
			return false
		}
		seen[local] = true
	}
	return true
}

func proveLoopCurrentPhysicalFunctionV1(
	plan *allocplan.Plan, logical allocplan.LoopCurrentOwnerPhiPlanV1,
	row allocplan.LoopCurrentOwnerPhysicalV1, fn ir.IRFunc,
	control loopCurrentControlV1,
) error {
	if row.LiteralV2 != nil || logical.Source.LiteralV2 != nil {
		return proveLiteralIslandLoopPhysicalV2(plan, logical, row, fn, control)
	}
	source := logical.Source
	if source.FunctionID != fn.Name || source.Module != row.Module ||
		source.WhileSource != row.WhileSource || len(fn.Instrs) != 65 ||
		len(control.backedges) != 1 ||
		control.backedges[0] != (loopCurrentBackedgeV1{from: 51, to: 11}) {
		return fmt.Errorf(
			"loop current owner: %s physical loop is not the checked one-backedge shape",
			fn.Name,
		)
	}
	for _, reached := range control.reachable {
		if !reached {
			return fmt.Errorf("loop current owner: %s contains unproved unreachable IR", fn.Name)
		}
	}
	wantKinds := [...]ir.IRInstrKind{
		ir.IRConstI32, ir.IRConstI32, ir.IRStoreLocal, ir.IRLoadLocal,
		ir.IRIslandNew, ir.IRConstI32, ir.IRStoreLocal, ir.IRStoreLocal,
		ir.IRStoreLocal, ir.IRConstI32, ir.IRStoreLocal, ir.IRLabel,
		ir.IRLoadLocal, ir.IRLoadLocal, ir.IRCmpLtI32, ir.IRJmpIfZero,
		ir.IRConstI32, ir.IRConstI32, ir.IRStoreLocal, ir.IRLoadLocal,
		ir.IRIslandNew, ir.IRConstI32, ir.IRStoreLocal, ir.IRStoreLocal,
		ir.IRStoreLocal, ir.IRLoadLocal, ir.IRJmpIfZero, ir.IRLoadLocal,
		ir.IRConstI32, ir.IRCmpEqI32, ir.IRJmpIfZero, ir.IRLoadLocal,
		ir.IRDropOwned, ir.IRIslandFree, ir.IRLabel, ir.IRLoadLocal,
		ir.IRStoreLocal, ir.IRLoadLocal, ir.IRStoreLocal, ir.IRLoadLocal,
		ir.IRStoreLocal, ir.IRConstI32, ir.IRStoreLocal, ir.IRConstI32,
		ir.IRStoreLocal, ir.IRConstI32, ir.IRStoreLocal, ir.IRLoadLocal,
		ir.IRConstI32, ir.IRAddI32, ir.IRStoreLocal, ir.IRJmp,
		ir.IRLabel, ir.IRLoadLocal, ir.IRLoadLocal, ir.IRJmpIfZero,
		ir.IRLoadLocal, ir.IRConstI32, ir.IRCmpEqI32, ir.IRJmpIfZero,
		ir.IRLoadLocal, ir.IRDropOwned, ir.IRIslandFree, ir.IRLabel,
		ir.IRReturn,
	}
	if len(wantKinds) != len(fn.Instrs) {
		return fmt.Errorf("loop current owner: %s unsupported physical instruction count", fn.Name)
	}
	for index, want := range wantKinds {
		if fn.Instrs[index].Kind != want {
			return fmt.Errorf("loop current owner: %s changed physical opcode at %d", fn.Name, index)
		}
	}
	if row.Entry.ProducerIndex != 4 ||
		row.Entry.RootStoreIndices != [3]int{6, 7, 8} ||
		row.Loop.HeaderLabelIndex != 11 || row.Loop.ConditionStartIndex != 12 ||
		row.Loop.FalseJumpIndex != 15 || row.Loop.BodyStartIndex != 16 ||
		row.Loop.BodyProducerIndex != 20 ||
		row.Loop.ScratchStoreIndices != [3]int{22, 23, 24} ||
		row.Loop.GuardIndex != 25 || row.Loop.OldDropIndex != 32 ||
		row.Loop.OldFreeIndex != 33 || row.Loop.TransferLoadIndex != 35 ||
		row.Loop.ProduceStoreIndex != 36 ||
		row.Loop.RootGuardStoreIndices != [2]int{38, 40} ||
		row.Loop.ScratchZeroIndices != [3]int{42, 44, 46} ||
		row.Loop.LatchJumpIndex != 51 || row.Loop.AfterLabelIndex != 52 ||
		row.Exit.GuardIndex != 54 || row.Exit.DropIndex != 61 ||
		row.Exit.FreeIndex != 62 || row.Exit.ReturnIndex != 64 {
		return fmt.Errorf("loop current owner: %s physical row sites do not match decoded IR", fn.Name)
	}
	if err := proveLoopCurrentPhysicalEdgesV1(row, fn, control); err != nil {
		return err
	}
	cyclic, err := loopCurrentCyclicOwnerCensusV1(&ir.IRProgram{
		Funcs: []ir.IRFunc{fn},
	})
	if err != nil || len(cyclic) != 1 || cyclic[0].birth != 20 ||
		cyclic[0].backedge != (loopCurrentBackedgeV1{from: 51, to: 11}) {
		return fmt.Errorf("loop current owner: %s cyclic birth does not match checked body", fn.Name)
	}
	if err := proveLoopCurrentPhysicalValuesV1(row, source, fn); err != nil {
		return err
	}
	if err := proveLoopCurrentPhysicalFixedPointV1(row, source, fn); err != nil {
		return err
	}
	if err := proveLoopCurrentPhysicalReleasesV1(plan, logical, row, fn); err != nil {
		return err
	}
	return nil
}

func proveLoopCurrentPhysicalEdgesV1(
	row allocplan.LoopCurrentOwnerPhysicalV1, fn ir.IRFunc,
	control loopCurrentControlV1,
) error {
	instrs := fn.Instrs
	header := instrs[11].Label
	after := instrs[52].Label
	guardJoin := instrs[34].Label
	exitJoin := instrs[63].Label
	if header == after || header == guardJoin || header == exitJoin ||
		after == guardJoin || after == exitJoin || guardJoin == exitJoin ||
		row.Loop.HeaderLabel != header || row.Loop.AfterLabel != after ||
		instrs[15].Label != after || instrs[51].Label != header ||
		instrs[26].Label != guardJoin || instrs[30].Label != guardJoin ||
		instrs[55].Label != exitJoin || instrs[59].Label != exitJoin {
		return fmt.Errorf("loop current owner: %s changed loop, guard, or exit target", fn.Name)
	}
	for _, expected := range []struct {
		index        int
		predecessors []int
	}{
		{11, []int{10, 51}}, {16, []int{15}}, {34, []int{26, 30, 33}},
		{52, []int{15}}, {63, []int{55, 59, 62}},
	} {
		if len(control.predecessors[expected.index]) != len(expected.predecessors) {
			return fmt.Errorf("loop current owner: %s side entry at %d", fn.Name, expected.index)
		}
		for _, predecessor := range expected.predecessors {
			found := false
			for _, actual := range control.predecessors[expected.index] {
				if actual == predecessor {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("loop current owner: %s changed predecessor at %d", fn.Name, expected.index)
			}
		}
	}
	if control.stackHeight[11] != 0 || control.stackHeight[16] != 0 ||
		control.stackHeight[34] != 0 || control.stackHeight[52] != 0 ||
		control.stackHeight[63] != 1 {
		return fmt.Errorf("loop current owner: %s changed join stack", fn.Name)
	}
	return nil
}

func proveLoopCurrentPhysicalValuesV1(
	row allocplan.LoopCurrentOwnerPhysicalV1,
	source plir.LoopCurrentOwnerPhiV1, fn ir.IRFunc,
) error {
	instrs := fn.Instrs
	entrySize := instrs[2].Local
	bodySize := instrs[18].Local
	protected := map[int]bool{
		fn.MemoryDomainLocal: true, fn.AllocatorAuthorityLocal: true,
		row.LimitLocal: true, row.IndexLocal: true,
		row.Root.Present: true, row.Root.Capability: true, row.Root.Tag: true,
		row.Scratch.Present: true, row.Scratch.Capability: true,
		row.Scratch.Tag: true,
	}
	if entrySize < fn.ParamSlots || bodySize < fn.ParamSlots ||
		entrySize >= fn.LocalSlots || bodySize >= fn.LocalSlots ||
		entrySize == bodySize || protected[entrySize] || protected[bodySize] ||
		row.IndexLocal == row.LimitLocal ||
		row.Root.Kinds != [3]ir.IRScalarKindV1{
			ir.IRScalarI32V1, ir.IRScalarI32V1, ir.IRScalarI32V1,
		} || row.Scratch.Kinds != row.Root.Kinds ||
		fn.LocalScalarKinds[row.IndexLocal] != ir.IRScalarI32V1 ||
		fn.LocalScalarKinds[row.LimitLocal] != ir.IRScalarI32V1 {
		return fmt.Errorf("loop current owner: %s invalid owner, counter, or staging slots", fn.Name)
	}
	wantLocals := map[int]int{
		2: entrySize, 3: entrySize, 6: row.Root.Present,
		7: row.Root.Capability, 8: row.Root.Tag, 10: row.IndexLocal,
		12: row.IndexLocal, 13: row.LimitLocal, 18: bodySize,
		19: bodySize, 22: row.Scratch.Present,
		23: row.Scratch.Capability, 24: row.Scratch.Tag,
		25: row.Root.Present, 27: row.Root.Tag,
		31: row.Root.Capability, 35: row.Scratch.Capability,
		36: row.Root.Capability, 37: row.Scratch.Tag,
		38: row.Root.Tag, 39: row.Scratch.Present,
		40: row.Root.Present, 42: row.Scratch.Capability,
		44: row.Scratch.Tag, 46: row.Scratch.Present,
		47: row.IndexLocal, 50: row.IndexLocal,
		53: row.IndexLocal, 54: row.Root.Present,
		56: row.Root.Tag, 60: row.Root.Capability,
	}
	for index, want := range wantLocals {
		if instrs[index].Local != want {
			return fmt.Errorf("loop current owner: %s changed reaching local at %d", fn.Name, index)
		}
	}
	wantConstants := map[int]int32{
		0: source.HeldOrdinal, 1: source.InitialBytes,
		5: 1, 9: 0, 16: source.HeldOrdinal,
		17: source.Transition.FreshBytes, 21: 1,
		28: source.HeldOrdinal, 41: 0, 43: 0, 45: 0,
		48: 1, 57: source.HeldOrdinal,
	}
	for index, want := range wantConstants {
		if instrs[index].Imm != want {
			return fmt.Errorf("loop current owner: %s changed reaching scalar at %d", fn.Name, index)
		}
	}
	for _, anchor := range []struct {
		index int
		want  string
	}{
		{4, source.InitialProduceSource},
		{20, source.Transition.ProduceSource},
		{11, source.WhileSource},
		{32, source.Transition.AssignSource},
		{35, source.Transition.AssignSource},
		{36, source.Transition.AssignSource},
		{61, strings.TrimPrefix(source.ExitCleanupSource, "return@")},
	} {
		if got := frontend.FormatPos(instrs[anchor.index].Pos); got != anchor.want {
			return fmt.Errorf("loop current owner: %s physical source site %d = %q, want %q",
				fn.Name, anchor.index, got, anchor.want)
		}
	}
	for _, index := range []int{4, 20} {
		instr := instrs[index]
		if !instr.RequiresMemDomain ||
			instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
			instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal {
			return fmt.Errorf("loop current owner: %s constructor %d lost Memory binding", fn.Name, index)
		}
	}
	return nil
}

type loopCurrentValueKindV1 uint8

const (
	loopCurrentUnknownV1 loopCurrentValueKindV1 = iota
	loopCurrentI32V1
	loopCurrentOwnerV1
)

type loopCurrentValueV1 struct {
	kind   loopCurrentValueKindV1
	number int32
	owner  string
}

type loopCurrentSymbolicStateV1 struct {
	stack  []loopCurrentValueV1
	locals []loopCurrentValueV1
	freed  map[string]bool
}

func (state loopCurrentSymbolicStateV1) clone() loopCurrentSymbolicStateV1 {
	copy := loopCurrentSymbolicStateV1{
		stack:  append([]loopCurrentValueV1(nil), state.stack...),
		locals: append([]loopCurrentValueV1(nil), state.locals...),
		freed:  make(map[string]bool, len(state.freed)),
	}
	for name, freed := range state.freed {
		copy.freed[name] = freed
	}
	return copy
}

func (state *loopCurrentSymbolicStateV1) pop() (loopCurrentValueV1, error) {
	if len(state.stack) == 0 {
		return loopCurrentValueV1{}, fmt.Errorf("loop current owner: symbolic stack underflow")
	}
	last := len(state.stack) - 1
	value := state.stack[last]
	state.stack = state.stack[:last]
	return value, nil
}

func loopCurrentI32ValueV1(value int32) loopCurrentValueV1 {
	return loopCurrentValueV1{kind: loopCurrentI32V1, number: value}
}

// The fixed-point proof runs the real instruction stream twice with distinct
// body births. The second body's input has the same root/scratch invariant as
// the first, so the checked transfer is inductive for every finite iteration.
// The separately checked header false edge proves zero and terminal cleanup.
func proveLoopCurrentPhysicalFixedPointV1(
	row allocplan.LoopCurrentOwnerPhysicalV1,
	source plir.LoopCurrentOwnerPhiV1, fn ir.IRFunc,
) error {
	initial := loopCurrentSymbolicStateV1{
		locals: make([]loopCurrentValueV1, fn.LocalSlots),
		freed:  make(map[string]bool),
	}
	if err := runLoopCurrentSymbolicV1(fn, &initial, row, source, 0, 15,
		"entry", "entry"); err != nil {
		return err
	}
	if err := checkLoopCurrentHeaderInvariantV1(initial, row, source,
		"entry"); err != nil {
		return err
	}
	zero := initial.clone()
	if err := runLoopCurrentSymbolicV1(fn, &zero, row, source, 52, 64,
		"entry", ""); err != nil {
		return err
	}
	if err := checkLoopCurrentTerminalV1(zero, "entry"); err != nil {
		return err
	}
	first := initial.clone()
	if err := runLoopCurrentSymbolicV1(fn, &first, row, source, 16, 51,
		"entry", "body-1"); err != nil {
		return err
	}
	if err := checkLoopCurrentHeaderInvariantV1(first, row, source,
		"body-1"); err != nil || !first.freed["entry"] {
		return fmt.Errorf("loop current owner: %s first backedge retained its old owner", fn.Name)
	}
	second := first.clone()
	if err := runLoopCurrentSymbolicV1(fn, &second, row, source, 11, 15,
		"body-1", ""); err != nil {
		return err
	}
	if err := runLoopCurrentSymbolicV1(fn, &second, row, source, 16, 51,
		"body-1", "body-2"); err != nil {
		return err
	}
	if err := checkLoopCurrentHeaderInvariantV1(second, row, source,
		"body-2"); err != nil || !second.freed["body-1"] {
		return fmt.Errorf("loop current owner: %s repeated backedge retained its old owner", fn.Name)
	}
	terminal := second.clone()
	if err := runLoopCurrentSymbolicV1(fn, &terminal, row, source, 11, 15,
		"body-2", ""); err != nil {
		return err
	}
	if err := runLoopCurrentSymbolicV1(fn, &terminal, row, source, 52, 64,
		"body-2", ""); err != nil {
		return err
	}
	return checkLoopCurrentTerminalV1(terminal, "body-2")
}

func runLoopCurrentSymbolicV1(
	fn ir.IRFunc, state *loopCurrentSymbolicStateV1,
	row allocplan.LoopCurrentOwnerPhysicalV1,
	source plir.LoopCurrentOwnerPhiV1,
	start, end int, current, fresh string,
) error {
	for index := start; index <= end; index++ {
		instr := fn.Instrs[index]
		switch instr.Kind {
		case ir.IRConstI32:
			state.stack = append(state.stack, loopCurrentI32ValueV1(instr.Imm))
		case ir.IRLoadLocal:
			state.stack = append(state.stack, state.locals[instr.Local])
		case ir.IRStoreLocal:
			value, err := state.pop()
			if err != nil {
				return err
			}
			state.locals[instr.Local] = value
		case ir.IRIslandNew:
			size, err := state.pop()
			if err != nil {
				return err
			}
			want := source.InitialBytes
			owner := "entry"
			if index == 20 {
				want, owner = source.Transition.FreshBytes, fresh
			}
			_, alreadyBorn := state.freed[owner]
			if size != loopCurrentI32ValueV1(want) || owner == "" ||
				alreadyBorn {
				return fmt.Errorf("loop current owner: %s invalid dynamic birth at %d", fn.Name, index)
			}
			state.freed[owner] = false
			state.stack = append(state.stack, loopCurrentValueV1{
				kind: loopCurrentOwnerV1, owner: owner,
			})
		case ir.IRCmpLtI32:
			if _, err := state.pop(); err != nil {
				return err
			}
			if _, err := state.pop(); err != nil {
				return err
			}
			state.stack = append(state.stack, loopCurrentValueV1{
				kind: loopCurrentUnknownV1,
			})
		case ir.IRCmpEqI32:
			right, err := state.pop()
			if err != nil {
				return err
			}
			left, err := state.pop()
			if err != nil {
				return err
			}
			if left.kind != loopCurrentI32V1 || right.kind != loopCurrentI32V1 {
				return fmt.Errorf("loop current owner: %s unknown ownership guard", fn.Name)
			}
			equal := int32(0)
			if left.number == right.number {
				equal = 1
			}
			state.stack = append(state.stack, loopCurrentI32ValueV1(equal))
		case ir.IRJmpIfZero:
			condition, err := state.pop()
			if err != nil {
				return err
			}
			if index != 15 && condition != loopCurrentI32ValueV1(1) {
				return fmt.Errorf("loop current owner: %s reachable release bypass at %d", fn.Name, index)
			}
		case ir.IRDropOwned:
			if len(state.stack) == 0 ||
				state.stack[len(state.stack)-1] != (loopCurrentValueV1{
					kind: loopCurrentOwnerV1, owner: current,
				}) || state.freed[current] {
				return fmt.Errorf("loop current owner: %s wrong old owner drop at %d", fn.Name, index)
			}
		case ir.IRIslandFree:
			owner, err := state.pop()
			if err != nil {
				return err
			}
			if owner.kind != loopCurrentOwnerV1 || owner.owner != current ||
				state.freed[current] {
				return fmt.Errorf("loop current owner: %s wrong old owner free at %d", fn.Name, index)
			}
			state.freed[current] = true
		case ir.IRAddI32:
			right, err := state.pop()
			if err != nil {
				return err
			}
			left, err := state.pop()
			if err != nil {
				return err
			}
			if left.kind == loopCurrentI32V1 && right.kind == loopCurrentI32V1 {
				state.stack = append(state.stack, loopCurrentI32ValueV1(left.number+right.number))
			} else {
				state.stack = append(state.stack, loopCurrentValueV1{
					kind: loopCurrentUnknownV1,
				})
			}
		case ir.IRLabel, ir.IRJmp:
		case ir.IRReturn:
			if len(state.stack) != fn.ReturnSlots || fn.ReturnSlots != 1 ||
				state.stack[0].kind == loopCurrentOwnerV1 {
				return fmt.Errorf("loop current owner: %s return carries an owner", fn.Name)
			}
		default:
			return fmt.Errorf(
				"loop current owner: %s unsupported physical instruction at %d",
				fn.Name,
				index,
			)
		}
	}
	return nil
}

func checkLoopCurrentHeaderInvariantV1(
	state loopCurrentSymbolicStateV1,
	row allocplan.LoopCurrentOwnerPhysicalV1,
	source plir.LoopCurrentOwnerPhiV1, current string,
) error {
	if len(state.stack) != 0 ||
		state.locals[row.Root.Present] != loopCurrentI32ValueV1(1) ||
		state.locals[row.Root.Tag] != loopCurrentI32ValueV1(source.HeldOrdinal) ||
		state.locals[row.Root.Capability] != (loopCurrentValueV1{
			kind: loopCurrentOwnerV1, owner: current,
		}) || state.freed[current] {
		return fmt.Errorf("loop current owner: root/current header invariant changed")
	}
	for _, local := range []int{row.Scratch.Present, row.Scratch.Capability,
		row.Scratch.Tag} {
		value := state.locals[local]
		if current != "entry" && value != loopCurrentI32ValueV1(0) {
			return fmt.Errorf("loop current owner: scratch owner reaches the backedge")
		}
	}
	for local, value := range state.locals {
		if value.kind == loopCurrentOwnerV1 &&
			local != row.Root.Capability {
			return fmt.Errorf("loop current owner: owner alias reaches local %d", local)
		}
	}
	return nil
}

func checkLoopCurrentTerminalV1(
	state loopCurrentSymbolicStateV1, current string,
) error {
	if !state.freed[current] {
		return fmt.Errorf("loop current owner: final current owner was not freed")
	}
	for owner, freed := range state.freed {
		if !freed {
			return fmt.Errorf("loop current owner: incarnation %s survives exit", owner)
		}
	}
	return nil
}

func proveLoopCurrentPhysicalReleasesV1(
	plan *allocplan.Plan, logical allocplan.LoopCurrentOwnerPhiPlanV1,
	row allocplan.LoopCurrentOwnerPhysicalV1, fn ir.IRFunc,
) error {
	source := logical.Source
	entry, fresh, old, transfer, target, exit :=
		row.Entry.ProduceRef, row.Loop.FreshProduceRef,
		row.Loop.OldDropRef, row.Loop.TransferRef,
		row.Loop.TargetProduceRef, row.Exit.DropRef
	want := []struct {
		ref                   ir.IRReleasePlanRefV1
		role, binding, source string
	}{
		{entry, string(plir.ReleaseUseProduce), source.Incoming[0].BindingID,
			source.InitialProduceSource},
		{fresh, string(plir.ReleaseUseProduce), source.Transition.FreshBindingID,
			source.Transition.ProduceSource},
		{old, string(plir.ReleaseUseDrop), source.CurrentBindingID,
			source.Transition.AssignSource},
		{transfer, string(plir.ReleaseUseTransfer), source.Transition.FreshBindingID,
			source.Transition.AssignSource},
		{target, string(plir.ReleaseUseProduce), source.Transition.TargetBindingID,
			source.Transition.AssignSource},
		{exit, string(plir.ReleaseUseDrop), source.CurrentBindingID,
			source.ExitCleanupSource},
	}
	calls := newIslandCallLifetimesV2(plan, &ir.IRProgram{Funcs: []ir.IRFunc{fn}})
	for _, item := range want {
		if item.ref.Role != item.role || item.ref.BindingID != item.binding ||
			item.ref.ActionSource != item.source ||
			item.ref.DescriptorAction != string(releasecontract.ReleaseActionIsland) ||
			!calls.exactReleaseRef(fn.Name, item.ref) {
			return fmt.Errorf("loop current owner: %s release or source identity differs", fn.Name)
		}
	}
	if fn.Instrs[4].ReleasePlan != entry || fn.Instrs[20].ReleasePlan != fresh ||
		fn.Instrs[32].ReleasePlan != old || fn.Instrs[33].ReleasePlan != old ||
		fn.Instrs[35].ReleaseTransferPlan != transfer ||
		fn.Instrs[36].ReleaseProducePlan != target ||
		fn.Instrs[61].ReleasePlan != exit || fn.Instrs[62].ReleasePlan != exit {
		return fmt.Errorf("loop current owner: %s release instruction sites differ", fn.Name)
	}
	for index, instr := range fn.Instrs {
		allowDrop := index == 4 || index == 20 || index == 32 || index == 33 ||
			index == 61 || index == 62
		if (!allowDrop && instr.ReleasePlan != (ir.IRReleasePlanRefV1{})) ||
			(index != 35 && instr.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{})) ||
			(index != 36 && instr.ReleaseProducePlan != (ir.IRReleasePlanRefV1{})) ||
			instr.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) {
			return fmt.Errorf("loop current owner: %s unexpected release at %d", fn.Name, index)
		}
	}
	return nil
}

// loopCurrentControlV1 is rebuilt from instructions. A physical row's label
// and instruction indices are not used to construct these edges.
type loopCurrentControlV1 struct {
	successors   [][]int
	predecessors [][]int
	reachable    []bool
	stackHeight  []int
	backedges    []loopCurrentBackedgeV1
}

type loopCurrentBackedgeV1 struct {
	from, to int
}

func loopCurrentControlForFuncV1(fn ir.IRFunc) (loopCurrentControlV1, error) {
	control := loopCurrentControlV1{}
	count := len(fn.Instrs)
	if count == 0 {
		return control, fmt.Errorf("loop current owner: %s has no IR instructions", fn.Name)
	}
	labels, err := ownedLabelMap(fn)
	if err != nil {
		return control, err
	}
	control.successors = make([][]int, count)
	control.predecessors = make([][]int, count)
	control.reachable = make([]bool, count)
	control.stackHeight = make([]int, count)
	for index := range control.stackHeight {
		control.stackHeight[index] = -1
	}
	for index, instr := range fn.Instrs {
		add := func(target int) error {
			if target < 0 || target >= count {
				return fmt.Errorf("loop current owner: %s instruction %d has no successor", fn.Name, index)
			}
			for _, existing := range control.successors[index] {
				if existing == target {
					return nil
				}
			}
			control.successors[index] = append(control.successors[index], target)
			control.predecessors[target] = append(control.predecessors[target], index)
			return nil
		}
		switch instr.Kind {
		case ir.IRReturn:
		case ir.IRJmp, ir.IRJmpIfZero:
			target, found := labels[instr.Label]
			if !found {
				return loopCurrentControlV1{}, fmt.Errorf(
					"loop current owner: %s instruction %d has unknown label %d",
					fn.Name,
					index,
					instr.Label,
				)
			}
			if err := add(target); err != nil {
				return loopCurrentControlV1{}, err
			}
			if instr.Kind == ir.IRJmpIfZero {
				if err := add(index + 1); err != nil {
					return loopCurrentControlV1{}, err
				}
			}
		default:
			if index+1 < count {
				if err := add(index + 1); err != nil {
					return loopCurrentControlV1{}, err
				}
			}
		}
	}
	control.stackHeight[0] = 0
	work := []int{0}
	for len(work) != 0 {
		index := work[len(work)-1]
		work = work[:len(work)-1]
		control.reachable[index] = true
		instr := fn.Instrs[index]
		pop, push, known := validationStackEffect(instr)
		if !known || control.stackHeight[index] < pop {
			return loopCurrentControlV1{}, fmt.Errorf(
				"loop current owner: %s instruction %d has invalid stack effect",
				fn.Name,
				index,
			)
		}
		if instr.Kind != ir.IRReturn && len(control.successors[index]) == 0 {
			return loopCurrentControlV1{}, fmt.Errorf(
				"loop current owner: %s instruction %d falls off IR",
				fn.Name,
				index,
			)
		}
		nextHeight := control.stackHeight[index] - pop + push
		for _, target := range control.successors[index] {
			if control.stackHeight[target] >= 0 {
				if control.stackHeight[target] != nextHeight {
					return loopCurrentControlV1{}, fmt.Errorf(
						"loop current owner: %s instruction %d has inconsistent successor stack",
						fn.Name,
						index,
					)
				}
				continue
			}
			control.stackHeight[target] = nextHeight
			work = append(work, target)
		}
	}
	for index, successors := range control.successors {
		if !control.reachable[index] {
			continue
		}
		for _, target := range successors {
			if target <= index {
				control.backedges = append(control.backedges, loopCurrentBackedgeV1{from: index, to: target})
			}
		}
	}
	return control, nil
}

// loopCurrentCyclicBirthV1 is a refusal signal only. It does not establish
// source origin or authorize a row-free loop.
type loopCurrentCyclicBirthV1 struct {
	function string
	birth    int
	backedge loopCurrentBackedgeV1
}

type loopCurrentOriginStateV1 struct {
	index   int
	stack   []bool
	locals  []bool
	active  bool
	escaped bool
}

func (state loopCurrentOriginStateV1) key() string {
	var out strings.Builder
	fmt.Fprintf(&out, "%d/%t/%t/", state.index, state.active, state.escaped)
	for _, tagged := range state.stack {
		if tagged {
			out.WriteByte('1')
		} else {
			out.WriteByte('0')
		}
	}
	out.WriteByte('/')
	for _, tagged := range state.locals {
		if tagged {
			out.WriteByte('1')
		} else {
			out.WriteByte('0')
		}
	}
	return out.String()
}

func loopCurrentCyclicOwnerCensusV1(program *ir.IRProgram) ([]loopCurrentCyclicBirthV1, error) {
	if program == nil {
		return nil, fmt.Errorf("loop current owner: missing IR program")
	}
	var found []loopCurrentCyclicBirthV1
	for _, fn := range program.Funcs {
		control, err := loopCurrentControlForFuncV1(fn)
		if err != nil {
			return nil, err
		}
		for birth, instr := range fn.Instrs {
			if !control.reachable[birth] ||
				(instr.Kind != ir.IRIslandNew && instr.Kind != ir.IRIslandReset) {
				continue
			}
			for _, edge := range control.backedges {
				if birth < edge.to || birth > edge.from {
					continue
				}
				crosses, err := loopCurrentOriginCrossesEdgeV1(fn, control, birth, edge)
				if err != nil {
					return nil, err
				}
				if crosses {
					found = append(found, loopCurrentCyclicBirthV1{
						function: fn.Name, birth: birth, backedge: edge,
					})
				}
			}
		}
	}
	return found, nil
}

func loopCurrentOriginCrossesEdgeV1(
	fn ir.IRFunc, control loopCurrentControlV1, birth int, edge loopCurrentBackedgeV1,
) (bool, error) {
	start := loopCurrentOriginStateV1{
		index:  birth,
		stack:  make([]bool, control.stackHeight[birth]),
		locals: make([]bool, fn.LocalSlots),
	}
	work := []loopCurrentOriginStateV1{start}
	seen := make(map[string]bool)
	for len(work) != 0 {
		state := work[len(work)-1]
		work = work[:len(work)-1]
		key := state.key()
		if seen[key] {
			continue
		}
		seen[key] = true
		// This is a refusal census, not a fixed-point acceptance proof. An
		// unbounded state search must therefore refuse rather than guess.
		if len(seen) > 100000 {
			return false, fmt.Errorf("loop current owner: %s origin census did not converge", fn.Name)
		}
		next, err := stepLoopCurrentOriginV1(fn, state, birth)
		if err != nil {
			return false, err
		}
		for _, target := range control.successors[state.index] {
			if state.index == edge.from && target == edge.to {
				// Losing the final value without a Free leaks the incarnation.
				// It is still live across this edge even if no tagged alias
				// remains in a local or on the stack.
				// An unresolved global/raw/call transport can retain the
				// incarnation even when a distinct returned value is later
				// freed under the same coarse origin tag.
				if next.active || next.escaped {
					return true, nil
				}
				continue
			}
			// A different loop can contain this owner without creating it on
			// that loop's backedge. Continue until the selected birth edge.
			next.index = target
			work = append(work, next)
		}
	}
	return false, nil
}

func anyLoopCurrentOriginV1(values []bool) bool {
	for _, tagged := range values {
		if tagged {
			return true
		}
	}
	return false
}

func stepLoopCurrentOriginV1(
	fn ir.IRFunc, state loopCurrentOriginStateV1, birth int,
) (loopCurrentOriginStateV1, error) {
	instr := fn.Instrs[state.index]
	pop, push, known := validationStackEffect(instr)
	if !known || len(state.stack) < pop {
		return loopCurrentOriginStateV1{}, fmt.Errorf(
			"loop current owner: %s instruction %d has invalid origin stack",
			fn.Name,
			state.index,
		)
	}
	result := loopCurrentOriginStateV1{
		index:  state.index,
		stack:  append([]bool(nil), state.stack[:len(state.stack)-pop]...),
		locals: append([]bool(nil), state.locals...),
		active: state.active, escaped: state.escaped,
	}
	popped := state.stack[len(state.stack)-pop:]
	tagged := anyLoopCurrentOriginV1(popped)
	appendResult := func(origin bool) {
		for i := 0; i < push; i++ {
			result.stack = append(result.stack, origin)
		}
	}
	switch instr.Kind {
	case ir.IRIslandNew, ir.IRIslandReset:
		if instr.Kind == ir.IRIslandReset && tagged {
			result.active = false
		}
		if state.index == birth {
			result.active = true
			appendResult(true)
		} else {
			appendResult(false)
		}
	case ir.IRIslandFree:
		if tagged {
			result.active = false
		}
	case ir.IRStoreLocal:
		if instr.Local < 0 || instr.Local >= len(result.locals) {
			return loopCurrentOriginStateV1{}, fmt.Errorf(
				"loop current owner: %s instruction %d has invalid local",
				fn.Name,
				state.index,
			)
		}
		result.locals[instr.Local] = tagged
	case ir.IRLoadLocal, ir.IRLocalAddr:
		if instr.Local < 0 || instr.Local >= len(result.locals) {
			return loopCurrentOriginStateV1{}, fmt.Errorf(
				"loop current owner: %s instruction %d has invalid local",
				fn.Name,
				state.index,
			)
		}
		appendResult(result.locals[instr.Local])
	case ir.IRDropOwned:
		appendResult(tagged)
	case ir.IRStoreGlobal:
		if tagged {
			result.escaped = true
		}
	case ir.IRCall, ir.IRMemWritePtr, ir.IRMemWriteArchPtr:
		if tagged {
			result.escaped = true
		}
		appendResult(tagged)
	case ir.IRConstI32, ir.IRLoadGlobal, ir.IRSymAddr, ir.IRCapMem, ir.IRCapIO:
		appendResult(false)
	case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked,
		ir.IRIndexLoadU16Unchecked:
		appendResult(false)
	default:
		appendResult(tagged)
	}
	return result, nil
}
