package opt

import (
	"fmt"
	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/model"
)

const inlineSmallPureMaxBodyInstrs = 8

type inlineSmallPureState struct {
	decisions []PassDecision
}

type inlineCandidate struct {
	fn         ir.IRFunc
	ok         bool
	reason     string
	bodyInstrs int
}

func InlineSmallPurePass() Pass {
	state := &inlineSmallPureState{}
	return Pass{
		Name:                      "inline-small-pure",
		InputKind:                 IRKindStack,
		OutputKind:                IRKindStack,
		InputVerifier:             VerifierLowerVerifyProgram,
		OutputVerifier:            VerifierLowerVerifyProgram,
		RequiredFacts:             []Fact{FactIRVerified},
		PreservedFacts:            []Fact{FactBoundsProofs},
		InvalidatedFacts:          []Fact{FactLiveness},
		PreservedProofKinds:       []memoryfacts.ProofKind{memoryfacts.ProofBounds},
		ProofRule:                 ProofRulePreserveBoundsInvalidateLiveness,
		ValidationStrategy:        ValidationTranslation,
		TranslationValidationHook: TranslationHookValidateTranslation,
		ReportOutput:              "inline-small-pure.opt.json",
		ReportRows:                RequiredP17ReportRows(),
		NegativeTestMarker:        NegativeTestPassContractV1,
		ProfileInputPolicy:        ProfileInputUnused,
		Run:                       state.run,
		Decisions:                 state.reportDecisions,
	}
}

func (s *inlineSmallPureState) run(ctx *PassContext) error {
	prog := ctxProgram(ctx)
	if prog == nil {
		return fmt.Errorf("inline-small-pure: missing IR program")
	}
	s.decisions = nil
	funcs := make(map[string]ir.IRFunc, len(prog.Funcs))
	candidates := make(map[string]inlineCandidate, len(prog.Funcs))
	protected := make(map[string]bool, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		retained, err := sealedOwnedFunctionProtectedV1(ctx, fn.Name)
		if err != nil {
			return fmt.Errorf("inline-small-pure: %w", err)
		}
		protected[fn.Name] = retained
		funcs[fn.Name] = fn
		candidate := analyzeInlineCandidate(fn)
		if retained {
			candidate.ok = false
			candidate.reason = "guarded_consume_view_v3"
			if ctx.loopCurrentOwnerV1 != nil {
				candidate.reason = "loop_current_owner_v1"
			}
		}
		candidates[fn.Name] = candidate
	}
	promoteInlineWrapperCandidates(funcs, candidates)
	for name, retained := range protected {
		if !retained {
			continue
		}
		candidate := candidates[name]
		candidate.ok = false
		candidate.reason = "guarded_consume_view_v3"
		if ctx.loopCurrentOwnerV1 != nil {
			candidate.reason = "loop_current_owner_v1"
		}
		candidates[name] = candidate
	}
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		if protected[fn.Name] {
			reason := "guarded_consume_view_v3"
			if ctx.loopCurrentOwnerV1 != nil {
				reason = "loop_current_owner_v1"
			}
			s.decisions = append(s.decisions, PassDecision{
				Action: "not_inlined", Caller: fn.Name, Site: 0,
				Reason: reason,
			})
			continue
		}
		localSlots := fn.LocalSlots
		localKinds := fn.LocalScalarKinds[:len(fn.LocalScalarKinds):len(fn.LocalScalarKinds)]
		// Each round rewrites the call sites of the body the round before left,
		// until a round finds none. A round reads its body and writes another
		// one, and it starts that one at the first site it rewrites.
		instrs := fn.Instrs
		for {
			var next []ir.IRInstr
			changed := false
			for site := range instrs {
				replacement, ok := s.rewriteInlineCall(
					fn.Name,
					&instrs[site],
					site,
					funcs,
					candidates,
					&localSlots,
					&localKinds,
				)
				if ok {
					if !changed {
						next = make([]ir.IRInstr, site, len(instrs))
						copy(next, instrs[:site])
						changed = true
					}
					next = append(next, replacement...)
					continue
				}
				if changed {
					next = append(next, instrs[site])
				}
			}
			if !changed {
				break
			}
			instrs = next
		}
		fn.LocalSlots = localSlots
		fn.LocalScalarKinds = localKinds
		// The function gets a body of its own, of exactly its length, whether
		// or not a site was rewritten: funcs and the caller of the pass may
		// still hold the body it had.
		fn.Instrs = make([]ir.IRInstr, len(instrs))
		copy(fn.Instrs, instrs)
	}
	return nil
}

func (s *inlineSmallPureState) reportDecisions() []PassDecision {
	return append([]PassDecision(nil), s.decisions...)
}

func (s *inlineSmallPureState) rewriteInlineCall(
	caller string,
	instr *ir.IRInstr,
	site int,
	funcs map[string]ir.IRFunc,
	candidates map[string]inlineCandidate,
	localSlots *int,
	localKinds *[]ir.IRScalarKindV1,
) ([]ir.IRInstr, bool) {
	if instr.Kind != ir.IRCall || instr.CABI != nil {
		return nil, false
	}
	if instr.HasAsyncSuspendPoint {
		s.notInlined(caller, instr.Name, site, "async_suspend_point")
		return nil, false
	}
	if instr.HasReleaseAuthorityV1() {
		s.notInlined(caller, instr.Name, site, "release_authority")
		return nil, false
	}
	target, ok := funcs[instr.Name]
	if !ok {
		s.notInlined(caller, instr.Name, site, "external_or_runtime")
		return nil, false
	}
	if caller == instr.Name {
		s.notInlined(caller, instr.Name, site, "recursive")
		return nil, false
	}
	candidate := candidates[target.Name]
	if !candidate.ok {
		s.notInlined(caller, instr.Name, site, candidate.reason)
		return nil, false
	}
	if instr.ArgSlots != target.ParamSlots || instr.RetSlots != target.ReturnSlots {
		s.notInlined(caller, instr.Name, site, "signature_mismatch")
		return nil, false
	}
	base := *localSlots
	*localSlots += target.LocalSlots
	if len(*localKinds) != 0 || len(target.LocalScalarKinds) != 0 ||
		len(target.ParamScalarKinds) != 0 {
		*localKinds = append(*localKinds, make([]ir.IRScalarKindV1, *localSlots-len(*localKinds))...)
		copy((*localKinds)[base:], target.ParamScalarKinds)
		copy((*localKinds)[base:], target.LocalScalarKinds)
	}
	replacement := make([]ir.IRInstr, 0, target.ParamSlots+len(target.Instrs)-1)
	for p := target.ParamSlots - 1; p >= 0; p-- {
		replacement = append(
			replacement,
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + p, Pos: instr.Pos},
		)
	}
	for _, calleeInstr := range target.Instrs[:len(target.Instrs)-1] {
		replacement = append(replacement, remapInlineLocal(calleeInstr, base))
	}
	s.inlined(caller, instr.Name, site, candidate.reason)
	return replacement, true
}

func (s *inlineSmallPureState) inlined(
	caller string,
	callee string,
	site int,
	reason string,
) {
	s.decisions = append(s.decisions, PassDecision{
		Action: "inlined",
		Caller: caller,
		Callee: callee,
		Site:   site,
		Reason: reason,
	})
}

func (s *inlineSmallPureState) notInlined(
	caller string,
	callee string,
	site int,
	reason string,
) {
	s.decisions = append(s.decisions, PassDecision{
		Action: "not_inlined",
		Caller: caller,
		Callee: callee,
		Site:   site,
		Reason: reason,
	})
}

func analyzeInlineCandidate(fn ir.IRFunc) inlineCandidate {
	candidate := inlineCandidate{fn: fn}
	if fn.Driver.Inline == "never" || fn.Driver.Naked || fn.Driver.Interrupt {
		candidate.reason = "inline_attribute"
		return candidate
	}
	if inlineFunctionHasReleaseAuthorityV1(fn) {
		candidate.reason = "release_authority"
		return candidate
	}
	if fn.Policy.HasBudget || fn.Policy.HasConsent {
		candidate.reason = "unsupported_effect"
		return candidate
	}
	if fn.ReturnSlots != 1 {
		candidate.reason = "unsupported_return_slots"
		return candidate
	}
	if len(fn.Instrs) == 0 || fn.Instrs[len(fn.Instrs)-1].Kind != ir.IRReturn {
		candidate.reason = "control_flow"
		return candidate
	}
	if fn.Driver.Inline != "always" && len(fn.Instrs)-1 > inlineSmallPureMaxBodyInstrs {
		candidate.reason = "not_small"
		return candidate
	}
	candidate.bodyInstrs = len(fn.Instrs) - 1
	for _, instr := range fn.Instrs[:len(fn.Instrs)-1] {
		if inlineInstrTouchesProof(instr) {
			candidate.reason = "proof_sensitive"
			return candidate
		}
		if inlinePureScalar(&instr) {
			continue
		}
		switch instr.Kind {
		case ir.IRCall:
			candidate.reason = "callee_contains_call"
			return candidate
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero:
			candidate.reason = "control_flow"
			return candidate
		default:
			candidate.reason = "unsupported_effect"
			return candidate
		}
	}
	candidate.ok = true
	candidate.reason = "small_pure"
	return candidate
}

func promoteInlineWrapperCandidates(
	funcs map[string]ir.IRFunc,
	candidates map[string]inlineCandidate,
) {
	for changed := true; changed; {
		changed = false
		for name, fn := range funcs {
			if candidates[name].ok {
				continue
			}
			candidate, ok := analyzeInlineWrapperCandidate(fn, candidates)
			if !ok {
				continue
			}
			candidates[name] = candidate
			changed = true
		}
	}
}

func analyzeInlineWrapperCandidate(
	fn ir.IRFunc,
	candidates map[string]inlineCandidate,
) (inlineCandidate, bool) {
	candidate := inlineCandidate{fn: fn}
	if fn.Driver.Inline == "never" || fn.Driver.Naked || fn.Driver.Interrupt {
		candidate.reason = "inline_attribute"
		return candidate, false
	}
	if inlineFunctionHasReleaseAuthorityV1(fn) {
		candidate.reason = "release_authority"
		return candidate, false
	}
	if fn.Policy.HasBudget || fn.Policy.HasConsent {
		candidate.reason = "unsupported_effect"
		return candidate, false
	}
	if fn.ReturnSlots != 1 {
		candidate.reason = "unsupported_return_slots"
		return candidate, false
	}
	if len(fn.Instrs) == 0 || fn.Instrs[len(fn.Instrs)-1].Kind != ir.IRReturn {
		candidate.reason = "control_flow"
		return candidate, false
	}
	bodyInstrs := 0
	hasInlineCall := false
	for _, instr := range fn.Instrs[:len(fn.Instrs)-1] {
		if inlineInstrTouchesProof(instr) {
			candidate.reason = "proof_sensitive"
			return candidate, false
		}
		if inlinePureScalar(&instr) {
			bodyInstrs++
			continue
		}
		switch instr.Kind {
		case ir.IRCall:
			if instr.HasAsyncSuspendPoint || instr.CABI != nil {
				candidate.reason = "async_suspend_point"
				return candidate, false
			}
			callee, ok := candidates[instr.Name]
			if !ok || !callee.ok {
				candidate.reason = "callee_contains_call"
				return candidate, false
			}
			bodyInstrs += callee.bodyInstrs
			hasInlineCall = true
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero:
			candidate.reason = "control_flow"
			return candidate, false
		default:
			candidate.reason = "unsupported_effect"
			return candidate, false
		}
	}
	if !hasInlineCall {
		return candidate, false
	}
	if bodyInstrs > inlineSmallPureMaxBodyInstrs {
		candidate.reason = "not_small"
		return candidate, false
	}
	candidate.ok = true
	candidate.reason = "small_pure_wrapper"
	candidate.bodyInstrs = bodyInstrs
	return candidate, true
}

// This allowlist excludes operations that can trap or use ambient state.
func inlinePureScalar(instr *ir.IRInstr) bool {
	switch instr.Kind {
	case ir.IRConstI32, ir.IRConstI64, ir.IRConstU32, ir.IRLoadLocal, ir.IRStoreLocal:
		return true
	case ir.IRScalar:
		info, err := ir.DecodeScalar(instr)
		return err == nil && info.Kind.Integer() && !info.CanTrap() &&
			(info.Op != ir.ScalarCast || info.Other.Integer())
	}
	info, ok := ir.LegacyIntegerOperation(instr.Kind)
	return ok && !info.CanTrap()
}

// Inlining scalar instructions cannot translate an affine release schedule.
// Include the terminal return, which can carry the only transfer annotation.
func inlineFunctionHasReleaseAuthorityV1(fn ir.IRFunc) bool {
	if len(fn.OwnedParams) != 0 {
		return true
	}
	for index := range fn.Instrs {
		if fn.Instrs[index].HasReleaseAuthorityV1() {
			return true
		}
	}
	return false
}

func inlineInstrTouchesProof(instr ir.IRInstr) bool {
	if instr.ProofID != "" {
		return true
	}
	switch instr.Kind {
	case ir.IRIndexLoadI32Unchecked,
		ir.IRIndexLoadU8Unchecked,
		ir.IRIndexLoadU16Unchecked:
		return true
	default:
		return false
	}
}

func remapInlineLocal(instr ir.IRInstr, base int) ir.IRInstr {
	switch instr.Kind {
	case ir.IRLoadLocal, ir.IRStoreLocal:
		instr.Local += base
	}
	return instr
}
