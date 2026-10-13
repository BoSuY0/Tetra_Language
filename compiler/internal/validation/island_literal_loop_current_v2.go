package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// Only the State-final caller supplies provenFunction. This selection repeats
// the complete source, predecessor, release-reference and physical proof.
// A partial row falls through to the unchanged lifetime refusals.
func provenLiteralIslandLoopLifetimeV2(
	plan *allocplan.Plan, actual, summary *ir.IRProgram, fn ir.IRFunc, provenFunction string) bool {
	if provenFunction == "" || fn.Name != provenFunction || !fn.ExplicitMemoryRuntimeV2 ||
		plan ==
			nil || len(plan.LoopCurrentOwnerPhisV1) != 1 || len(plan.LoopCurrentOwnerPhysicalV1) != 1 {
		return false
	}
	logical, physical := plan.LoopCurrentOwnerPhisV1[0], plan.LoopCurrentOwnerPhysicalV1[0]
	if logical.Source.FunctionID != fn.Name || logical.Source.LiteralV2 == nil ||
		physical.Function != fn.Name || physical.LiteralV2 == nil {
		return false
	}
	if err := literalIslandLoopPhysicalIdentityV2(physical, fn); err != nil {
		return false
	}
	if err := verifyLiteralIslandLoopFinalPolicyV2(plan, actual, summary); err != nil {
		return false
	}
	return verifyLoopCurrentOwnerPhysicalCandidateV1(plan, actual, summary) == nil
}

func verifyLiteralIslandLoopFinalPolicyV2(
	plan *allocplan.Plan, actual, summary *ir.IRProgram) error {
	if plan == nil ||
		len(plan.LoopCurrentOwnerPhisV1) != 1 || plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2 == nil {
		return nil
	}
	if len(
		plan.LoopCurrentOwnerPhysicalV1) != 1 || plan.LoopCurrentOwnerPhysicalV1[0].LiteralV2 == nil {
		return fmt.
			Errorf("allocation lowering validation: literal Island loop lacks exact physical extension")
	}
	row := plan.LoopCurrentOwnerPhysicalV1[0]
	for _, program := range []*ir.IRProgram{actual, summary} {
		if program == nil {
			return fmt.Errorf("allocation lowering validation: literal Island loop lacks final program")
		}
		matches := 0
		for _, fn := range program.Funcs {
			if fn.Name == row.Function {
				matches++
				if err := literalIslandLoopPhysicalIdentityV2(row, fn); err != nil {
					return err
				}
			}
		}
		if matches != 1 {
			return fmt.
				Errorf("allocation lowering validation: literal Island loop final identity is not unique")
		}
	}
	return nil
}

func literalIslandLoopPhysicalIdentityV2(
	row allocplan.LoopCurrentOwnerPhysicalV1, fn ir.IRFunc) error {
	if row.LiteralV2 ==
		nil || !fn.ExplicitMemoryRuntimeV2 || !fn.NativeIslandCapabilityV2 || fn.Name != row.Function ||
		fn.ParamSlots !=
			2 || fn.ReturnSlots != 1 || fn.SourceValueBaseLocal != 2 || fn.MemoryDomainLocal != 0 ||
		fn.AllocatorAuthorityLocal != 1 || !fn.RequiresMemDomain || !fn.RequiresCallABIDigest ||
		fn.CallABIDigest == "" || fn.LogicalCallABIDigest == "" || len(fn.OwnedParams) != 0 {
		return fmt.Errorf("literal Island loop: missing explicit Memory-bound identity")
	}
	wire, err := json.Marshal(fn)
	digest, digestErr := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil ||
		digestErr != nil || !bytes.Equal(wire, row.PreOptIRFuncWire) || digest != row.PreOptIRFuncDigest {
		return fmt.Errorf("literal Island loop: complete function identity differs")
	}
	return nil
}

// This proof derives the physical edges from the actual instructions. It
// then executes entry, two distinct body traversals, and each terminal edge.
// A backedge has one live root, zero scratch capabilities and no owner alias.
// Thus every further traversal has the same ownership invariant.
func proveLiteralIslandLoopPhysicalV2(
	plan *allocplan.Plan, logical allocplan.LoopCurrentOwnerPhiPlanV1,
	row allocplan.LoopCurrentOwnerPhysicalV1, fn ir.IRFunc, control loopCurrentControlV1) error {
	source, p := logical.Source, row.LiteralV2
	if source.LiteralV2 == nil || p == nil ||
		!fn.ExplicitMemoryRuntimeV2 || source.FunctionID != fn.Name || len(control.backedges) != 1 {
		return fmt.Errorf("literal Island loop: missing exact source or single backedge")
	}
	if err := literalIslandLoopPhysicalIdentityV2(row, fn); err != nil {
		return err
	}
	wantRefs, err := allocplan.
		LiteralIslandLoopReleaseReferencesV2(literalIslandLoopFunctionPlanV2(plan, fn.Name), source)
	if err != nil {
		return err
	}
	if p.EntryRef != wantRefs.
		EntryRef || p.ExitRef != wantRefs.ExitRef || !reflect.DeepEqual(p.Sites, wantRefs.Sites) {
		return fmt.Errorf("literal Island loop: physical references differ from checked plan")
	}
	if err := verifyLiteralIslandLoopReleaseOrderV2(fn, p); err != nil {
		return err
	}
	labels, err := ownedLabelMap(fn)
	if err != nil {
		return err
	}
	header, headerOK := labels[p.HeaderLabel]
	after, afterOK := labels[p.AfterLabel]
	if !headerOK || !afterOK || header <= 0 || after <= header || after >= len(fn.Instrs) {
		return fmt.Errorf("literal Island loop: header or after edge differs")
	}
	falseJump, backedge := header+4, after-1
	if fn.Instrs[falseJump].Kind != ir.IRJmpIfZero || fn.Instrs[falseJump].Label != p.AfterLabel ||
		fn.Instrs[backedge].Kind != ir.IRJmp || fn.Instrs[backedge].Label != p.HeaderLabel ||
		control.backedges[0] != (loopCurrentBackedgeV1{from: backedge, to: header}) ||
		!literalIslandLoopPredsV2(control.predecessors[header], []int{header - 1, backedge}) ||
		!literalIslandLoopPredsV2(control.predecessors[after], []int{falseJump}) ||
		control.stackHeight[header] !=
			0 || control.stackHeight[after] != 0 || control.stackHeight[falseJump+1] != 0 {
		return fmt.Errorf("literal Island loop: predecessor-indexed physical edges differ")
	}
	if fn.Instrs[header+1].Kind != ir.IRLoadLocal || fn.Instrs[header+1].Local != row.IndexLocal ||
		fn.Instrs[header+2].Kind != ir.IRConstI32 || fn.Instrs[header+2].Imm != source.LiteralV2.Limit ||
		fn.Instrs[header+3].Kind != ir.IRCmpLtI32 {
		return fmt.Errorf("literal Island loop: literal limit or condition differs")
	}
	for _, reached := range control.reachable {
		if !reached {
			return fmt.Errorf("literal Island loop: unproved unreachable instruction")
		}
	}
	entry := loopCurrentSymbolicStateV1{
		locals: make([]loopCurrentValueV1, fn.LocalSlots), freed: map[string]bool{}}
	if err :=
		runLiteralIslandLoopSymbolicV2(fn, &entry, row, source, 0, falseJump, "entry"); err != nil {
		return err
	}
	if err := checkLiteralIslandLoopHeaderV2(entry, row, source, "entry", 0, false); err != nil {
		return err
	}
	zero := entry.clone()
	if err :=
		runLiteralIslandLoopSymbolicV2(fn, &zero, row, source, after, len(fn.Instrs)-1, ""); err != nil {
		return err
	}
	if err := checkLoopCurrentTerminalV1(zero, "entry"); err != nil {
		return err
	}
	current := entry
	for iteration := 1; iteration <= 2; iteration++ {
		if err :=
			runLiteralIslandLoopSymbolicV2(fn, &current, row, source, header, falseJump, ""); err != nil {
			return err
		}
		prefix := fmt.Sprintf("body-%d", iteration)
		if err := runLiteralIslandLoopSymbolicV2(
			fn, &current, row, source, falseJump+1, backedge, prefix); err != nil {
			return err
		}
		last := fmt.Sprintf("%s-site-%d", prefix, len(p.Sites)-1)
		if err :=
			checkLiteralIslandLoopHeaderV2(current, row, source, last, int32(iteration), true); err != nil {
			return err
		}
		terminal := current.clone()
		if err :=
			runLiteralIslandLoopSymbolicV2(fn, &terminal, row, source, header, falseJump, ""); err != nil {
			return err
		}
		if err := runLiteralIslandLoopSymbolicV2(
			fn, &terminal, row, source, after, len(fn.Instrs)-1, ""); err != nil {
			return err
		}
		if err := checkLoopCurrentTerminalV1(terminal, last); err != nil {
			return err
		}
	}
	return nil
}

func literalIslandLoopFunctionPlanV2(plan *allocplan.Plan, name string) allocplan.FunctionPlan {
	for _, fn := range plan.Functions {
		if fn.Name == name {
			return fn
		}
	}
	return allocplan.FunctionPlan{}
}
func literalIslandLoopPredsV2(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[int]bool{}
	for _, n := range got {
		if seen[n] {
			return false
		}
		seen[n] = true
	}
	for _, n := range want {
		if !seen[n] {
			return false
		}
	}
	return true
}

func runLiteralIslandLoopSymbolicV2(fn ir.IRFunc, state *loopCurrentSymbolicStateV1, row allocplan.
	LoopCurrentOwnerPhysicalV1,
	source plir.LoopCurrentOwnerPhiV1, start, end int, birthPrefix string) error {
	p := row.LiteralV2
	for index := start; index <= end; index++ {
		instr := fn.Instrs[index]
		bad := func(reason string) error {
			return fmt.Errorf("literal Island loop: %s instruction %d: %s", fn.Name, index, reason)
		}
		switch instr.Kind {
		case ir.IRConstI32:
			state.stack = append(state.stack, loopCurrentI32ValueV1(instr.Imm))
		case ir.IRLoadLocal:
			if instr.Local < 0 || instr.Local >= len(state.locals) {
				return bad("local outside function")
			}
			v := state.locals[instr.Local]
			if v.kind == loopCurrentOwnerV1 && state.freed[v.owner] {
				return bad("read after owner release")
			}
			state.stack = append(state.stack, v)
		case ir.IRStoreLocal:
			v, err := state.pop()
			if err != nil {
				return err
			}
			if instr.Local < 0 || instr.Local >= len(state.locals) {
				return bad("store outside function")
			}
			state.locals[instr.Local] = v
		case ir.IRIslandNew:
			if !instr.
				RequiresMemDomain || instr.MemoryDomainLocal != 0 || instr.AllocatorAuthorityLocal != 1 {
				return bad("birth lost exact Memory binding")
			}
			size, err := state.pop()
			if err != nil {
				return err
			}
			owner, want := "entry", source.InitialBytes
			if instr.ReleasePlan != p.EntryRef {
				matched := false
				for site, refs := range p.Sites {
					if instr.ReleasePlan == refs.Fresh {
						owner = fmt.Sprintf("%s-site-%d", birthPrefix, site)
						want = source.LiteralV2.Transitions[site].FreshBytes
						matched = birthPrefix != ""
					}
				}
				if !matched {
					return bad("birth has no checked site")
				}
			}
			if _, born := state.freed[owner]; born || size != loopCurrentI32ValueV1(want) {
				return bad("duplicate birth or wrong capacity")
			}
			state.freed[owner] = false
			state.stack = append(state.stack, loopCurrentValueV1{kind: loopCurrentOwnerV1, owner: owner})
		case ir.IRCmpLtI32, ir.IRCmpEqI32, ir.IRAddI32:
			right, err := state.pop()
			if err != nil {
				return err
			}
			left, err := state.pop()
			if err != nil {
				return err
			}
			if left.kind != loopCurrentI32V1 || right.kind != loopCurrentI32V1 {
				return bad("unknown scalar or owner arithmetic")
			}
			n := int32(0)
			if instr.Kind == ir.IRAddI32 {
				n = left.number + right.number
			} else if instr.Kind == ir.IRCmpEqI32 &&
				left.number == right.number || instr.Kind == ir.IRCmpLtI32 && left.number < right.number {
				n = 1
			}
			state.stack = append(state.stack, loopCurrentI32ValueV1(n))
		case ir.IRJmpIfZero:
			v, err := state.pop()
			if err != nil {
				return err
			}
			if instr.Label != p.AfterLabel && v != loopCurrentI32ValueV1(1) {
				return bad("reachable old-owner release bypass")
			}
		case ir.IRDropOwned:
			if len(state.stack) == 0 {
				return bad("drop stack underflow")
			}
			v := state.stack[len(state.stack)-1]
			if v.kind != loopCurrentOwnerV1 || state.freed[v.owner] {
				return bad("drop lacks one live capability")
			}
			if index+1 > end || fn.Instrs[index+
				1].Kind != ir.IRIslandFree || fn.Instrs[index+1].ReleasePlan != instr.ReleasePlan ||
				!literalIslandLoopDropRefV2(p, instr.ReleasePlan) {
				return bad("drop/free pair differs from checked release")
			}
		case ir.IRIslandFree:
			v, err := state.pop()
			if err != nil {
				return err
			}
			if v.kind != loopCurrentOwnerV1 || state.freed[v.owner] {
				return bad("duplicate release or wrong capability")
			}
			if index == 0 || fn.
				Instrs[index-1].Kind != ir.IRDropOwned || fn.Instrs[index-1].ReleasePlan != instr.ReleasePlan {
				return bad("free has no exact adjacent drop")
			}
			state.freed[v.owner] = true
		case ir.IRLabel, ir.IRJmp:
		case ir.IRReturn:
			if len(state.stack) != 1 || state.stack[0] != loopCurrentI32ValueV1(0) {
				return bad("terminal result carries an owner or changed scalar")
			}
		default:
			return bad("instruction outside closed literal-loop grammar")
		}
	}
	return nil
}

func literalIslandLoopDropRefV2(
	p *allocplan.LiteralIslandLoopPhysicalV2, ref ir.IRReleasePlanRefV1) bool {
	if ref == p.ExitRef {
		return true
	}
	for _, site := range p.Sites {
		if ref == site.Old {
			return true
		}
	}
	return false
}

func verifyLiteralIslandLoopReleaseOrderV2(
	fn ir.IRFunc, p *allocplan.LiteralIslandLoopPhysicalV2) error {
	births, drops, moves := 0, 0, 0
	bad := func() error {
		return fmt.Errorf("literal Island loop: ordered birth/drop/transfer references differ")
	}
	for i, instr := range fn.Instrs {
		if instr.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) || instr.HasOwnerToken {
			return bad()
		}
		switch instr.Kind {
		case ir.IRIslandNew:
			want := p.EntryRef
			if births > 0 {
				if births > len(p.Sites) {
					return bad()
				}
				want = p.Sites[births-1].Fresh
			}
			if instr.ReleasePlan != want {
				return bad()
			}
			births++
		case ir.IRDropOwned:
			want := p.ExitRef
			if drops < len(p.Sites) {
				want = p.Sites[drops].Old
			} else if drops != len(p.Sites) {
				return bad()
			}
			if instr.
				ReleasePlan != want || i+1 >= len(fn.Instrs) || fn.Instrs[i+1].Kind != ir.IRIslandFree ||
				fn.Instrs[i+1].ReleasePlan != want || instr.LayoutID != "layout:island:v1" ||
				instr.OwnershipDomain !=
					ir.IROwnershipDomainIsland || instr.ReleaseKind != ir.IRReleaseKindIslandMappingV1 {
				return bad()
			}
			drops++
		case ir.IRIslandFree:
			if i ==
				0 || fn.Instrs[i-1].Kind != ir.IRDropOwned || instr.ReleasePlan != fn.Instrs[i-1].ReleasePlan ||
				instr.LayoutID !=
					fn.Instrs[i-1].LayoutID || instr.OwnershipDomain != fn.Instrs[i-1].OwnershipDomain ||
				instr.ReleaseKind != fn.Instrs[i-1].ReleaseKind {
				return bad()
			}
		default:
			if instr.ReleasePlan != (ir.IRReleasePlanRefV1{}) {
				return bad()
			}
		}
		if instr.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{}) {
			if moves >= len(p.Sites) ||
				instr.Kind != ir.IRLoadLocal || instr.ReleaseTransferPlan != p.Sites[moves].Transfer ||
				i+1 >= len(fn.Instrs) || fn.Instrs[i+
				1].Kind != ir.IRStoreLocal || fn.Instrs[i+1].ReleaseProducePlan != p.Sites[moves].Target {
				return bad()
			}
			moves++
		}
		if instr.ReleaseProducePlan != (ir.IRReleasePlanRefV1{}) &&
			(i == 0 || fn.Instrs[i-1].ReleaseTransferPlan == (ir.IRReleasePlanRefV1{})) {
			return bad()
		}
	}
	if births != 1+len(p.Sites) || drops != 1+len(p.Sites) || moves != len(p.Sites) {
		return bad()
	}
	return nil
}

func checkLiteralIslandLoopHeaderV2(
	state loopCurrentSymbolicStateV1, row allocplan.LoopCurrentOwnerPhysicalV1,
	source plir.LoopCurrentOwnerPhiV1, current string, counter int32, scratchZero bool) error {
	p := row.LiteralV2
	w, capOffset := 1, 0
	if source.RootType != "island" {
		w, capOffset = 3, 1
	}
	if len(state.stack) != 0 || state.locals[row.IndexLocal] != loopCurrentI32ValueV1(counter) ||
		state.locals[p.RootBase+capOffset] !=
			(loopCurrentValueV1{kind: loopCurrentOwnerV1, owner: current}) || state.freed[current] {
		return fmt.Errorf("literal Island loop: root, induction or live-current invariant differs")
	}
	if w == 3 && (state.locals[p.RootBase] != loopCurrentI32ValueV1(
		source.HeldOrdinal) || state.locals[p.RootBase+2] != loopCurrentI32ValueV1(1)) {
		return fmt.Errorf("literal Island loop: ordered root guards differ")
	}
	if scratchZero {
		for _, base := range p.ScratchBases {
			for slot := 0; slot < w; slot++ {
				if state.locals[base+slot] != loopCurrentI32ValueV1(0) {
					return fmt.Errorf("literal Island loop: scratch capability or guard reaches backedge")
				}
			}
		}
	}
	for local, v := range state.locals {
		if v.kind == loopCurrentOwnerV1 && local != p.RootBase+capOffset {
			return fmt.Errorf("literal Island loop: owner alias reaches local %d", local)
		}
	}
	for owner, freed := range state.freed {
		if owner != current && !freed {
			return fmt.Errorf("literal Island loop: displaced incarnation %s survives backedge", owner)
		}
	}
	return nil
}
