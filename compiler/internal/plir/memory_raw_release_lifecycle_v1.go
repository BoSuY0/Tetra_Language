package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const (
	memoryRawReleaseLifecycleAuthorityV1 = "memory.raw.release-lifecycle-authority.v1"
	memoryRawFreeResultSameFrameMatchV1  = "memory.raw.free-result.same-frame-match.v1"
)

var memoryRawReleaseGuardNotesV1 = map[string]struct{}{
	"raw.Layout.bytes positive Int before provider mutation":                                 {},
	"raw.Layout.alignment positive power-of-two no greater than 16 before provider mutation": {},
	"raw.Layout checked u64/u32 physical widening before provider mutation":                  {},
}

// ReleaseLifecycleIsClosedMemoryRawV1 reports whether a non-linear PLIR
// lifecycle carries the semantic authority marker and stays inside the exact
// synchronous raw Memory boundary opened by V1-023I.
func ReleaseLifecycleIsClosedMemoryRawV1(fn Function) bool {
	return verifyClosedMemoryRawReleaseLifecycleV1(fn) == nil
}

func verifyClosedMemoryRawReleaseLifecycleV1(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || fn.ReleaseUnsupported != nil ||
		fn.Summary == nil || fn.Summary.Async ||
		fn.Summary.ReleaseLifecycleUnsupported != "" {
		return fmt.Errorf("plir verifier: %s lacks a closed raw Memory summary", fn.Name)
	}
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		if !memoryRawReleaseTypeV1(binding.TypeName) {
			return fmt.Errorf(
				"plir verifier: %s raw Memory lifecycle contains binding type %q",
				fn.Name,
				binding.TypeName,
			)
		}
		bindings[binding.ID] = binding
	}

	authorityMarkers := 0
	matchMarkers := 0
	produceCounts := make(map[string]int, len(bindings))
	terminalSources := make(map[string][]string, len(bindings))
	for _, op := range fn.Ops {
		switch op.Kind {
		case OpControlFlowBoundary:
			switch op.Note {
			case memoryRawReleaseLifecycleAuthorityV1:
				authorityMarkers++
			case memoryRawFreeResultSameFrameMatchV1:
				matchMarkers++
			case "if-let CFG is not materialized",
				"match CFG is not materialized",
				"range-loop CFG is not materialized",
				"match expression CFG is not materialized",
				"catch expression CFG is not materialized":
				// These exact frontend boundaries are independently constrained by
				// the semantic raw-lifecycle predicate.
			default:
				return fmt.Errorf(
					"plir verifier: %s raw Memory lifecycle has boundary %q",
					fn.Name,
					op.Note,
				)
			}
		case OpGuard:
			if _, ok := memoryRawReleaseGuardNotesV1[op.Note]; !ok &&
				!memoryRawCFGGuardV1(fn, op) {
				return fmt.Errorf(
					"plir verifier: %s raw Memory lifecycle has guard %q",
					fn.Name,
					op.Note,
				)
			}
		case OpForSlice:
			if !memoryRawCFGLoopV1(fn, op) {
				return fmt.Errorf(
					"plir verifier: %s raw Memory lifecycle has unbound loop %q",
					fn.Name,
					op.ID,
				)
			}
		}
		if op.Kind == OpRelease && len(op.ReleaseUses) == 0 {
			return fmt.Errorf(
				"plir verifier: %s raw Memory release operation %s is unbound",
				fn.Name,
				op.ID,
			)
		}
		for _, use := range op.ReleaseUses {
			binding, ok := bindings[use.BindingID]
			if !ok || !memoryRawReleaseTypeV1(binding.TypeName) {
				return fmt.Errorf(
					"plir verifier: %s raw Memory use names a foreign binding %q",
					fn.Name,
					use.BindingID,
				)
			}
			if !memoryRawReleaseOperationRoleV1(op, use, binding.TypeName) {
				return fmt.Errorf(
					"plir verifier: %s raw Memory use %q has an invalid operation role",
					fn.Name,
					use.BindingID,
				)
			}
			if use.Role == ReleaseUseProduce {
				produceCounts[use.BindingID]++
			} else {
				terminalSources[use.BindingID] = append(
					terminalSources[use.BindingID],
					"op:"+op.ID,
				)
			}
		}
	}
	if authorityMarkers != 1 || matchMarkers > 1 {
		return fmt.Errorf(
			"plir verifier: %s raw Memory authority/match markers = %d/%d",
			fn.Name,
			authorityMarkers,
			matchMarkers,
		)
	}
	if matchMarkers == 1 && !functionHasRawFreeResultBindingV1(fn) {
		return fmt.Errorf("plir verifier: %s raw Memory match has no owner-return binding", fn.Name)
	}

	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == "" {
			if action.Kind == cleanupKindDefer &&
				action.ReleaseDescriptorID == "" && len(action.GuardIDs) == 0 {
				continue
			}
			return fmt.Errorf(
				"plir verifier: %s raw Memory cleanup %q is not release-bound",
				fn.Name,
				action.Source,
			)
		}
		binding, ok := bindings[action.ReleaseBindingID]
		if !ok || !memoryRawReleaseTypeV1(binding.TypeName) {
			return fmt.Errorf(
				"plir verifier: %s raw Memory cleanup names foreign binding %q",
				fn.Name,
				action.ReleaseBindingID,
			)
		}
		terminalSources[action.ReleaseBindingID] = append(
			terminalSources[action.ReleaseBindingID],
			"cleanup:"+action.Source,
		)
	}

	for _, binding := range fn.ReleaseBindings {
		entry := strings.HasPrefix(binding.BirthID, "entry:param:")
		wantProduce := 1
		if entry {
			wantProduce = 0
		}
		if produceCounts[binding.ID] != wantProduce {
			return fmt.Errorf(
				"plir verifier: %s raw Memory binding %q produce count = %d, want %d",
				fn.Name,
				binding.ID,
				produceCounts[binding.ID],
				wantProduce,
			)
		}
		sources := terminalSources[binding.ID]
		if len(sources) == 0 {
			return fmt.Errorf(
				"plir verifier: %s raw Memory binding %q has no terminal path",
				fn.Name,
				binding.ID,
			)
		}
		if !memoryRawTerminalSourcesValidV1(sources) {
			return fmt.Errorf(
				"plir verifier: %s raw Memory binding %q has invalid terminals",
				fn.Name,
				binding.ID,
			)
		}
	}
	return nil
}

func memoryRawCFGGuardV1(fn Function, op Operation) bool {
	if op.Block == "" || op.Source == "" || len(op.ReleaseUses) != 0 {
		return false
	}
	for _, block := range fn.Blocks {
		if block.ID == op.Block {
			return len(block.Succs) == 2
		}
	}
	return false
}

func memoryRawCFGLoopV1(fn Function, op Operation) bool {
	if op.Block == "" || op.Source == "" || len(op.ReleaseUses) != 0 {
		return false
	}
	for _, block := range fn.Blocks {
		if block.ID != op.Block {
			continue
		}
		if len(block.Succs) != 2 {
			return false
		}
		for _, opID := range block.Ops {
			if opID == op.ID {
				return true
			}
		}
		return false
	}
	return false
}

func memoryRawReleaseOperationRoleV1(
	op Operation,
	use ReleaseUseV1,
	typeName string,
) bool {
	switch use.Role {
	case ReleaseUseProduce:
		switch typeName {
		case "raw.Allocator":
			return op.Kind == OpCall && op.CallTarget == "core.memrt_allocator" ||
				op.Kind == OpAssign
		case "raw.Allocation":
			return op.Kind == OpCall && op.CallTarget == "core.allocate_raw" ||
				op.Kind == OpAssign
		case "raw.FreeResult":
			return op.Kind == OpCall && op.CallTarget == "core.free_raw"
		}
	case ReleaseUseConsume:
		return op.Kind == OpCall && op.CallTarget == "core.free_raw" &&
			typeName == "raw.Allocation"
	case ReleaseUseTransfer:
		return op.Kind == OpReturn || op.Kind == OpThrow || op.Kind == OpAssign
	case ReleaseUseDrop:
		return op.Kind == OpRelease
	}
	return false
}

func memoryRawTerminalSourcesValidV1(sources []string) bool {
	seen := map[string]struct{}{}
	for _, source := range sources {
		if _, duplicate := seen[source]; duplicate {
			return false
		}
		seen[source] = struct{}{}
		if strings.HasPrefix(source, "op:") {
			continue
		}
		if !strings.HasPrefix(source, "cleanup:") {
			return false
		}
		cleanupSource := strings.TrimPrefix(source, "cleanup:")
		valid := false
		for _, edge := range []string{
			"return@",
			"throw@",
			"try_error@",
			"block@",
			"break@",
			"continue@",
		} {
			if strings.HasPrefix(cleanupSource, edge) {
				valid = true
				break
			}
		}
		if !valid {
			return false
		}
	}
	return len(sources) != 0
}

func memoryRawReleaseTypeV1(typeName string) bool {
	switch typeName {
	case "raw.Allocator", "raw.Allocation", "raw.FreeResult":
		return true
	default:
		return false
	}
}

func functionHasRawFreeResultBindingV1(fn Function) bool {
	for _, binding := range fn.ReleaseBindings {
		if binding.TypeName == "raw.FreeResult" {
			return true
		}
	}
	return false
}

func memoryRawFreeResultCleanupAliasV1(
	fn Function,
	action CleanupAction,
	bindings map[string]ReleaseBindingV1,
) bool {
	if fn.ReleaseUnsupported != nil || fn.Summary == nil || fn.Summary.Async ||
		fn.Summary.ReleaseLifecycleUnsupported != "" ||
		!strings.HasPrefix(action.Source, "return@") {
		return false
	}
	binding, ok := bindings[action.ReleaseBindingID]
	if !ok || binding.FunctionID != fn.Name || binding.TypeName != "raw.FreeResult" {
		return false
	}
	if len(action.GuardIDs) != 1 || action.GuardIDs[0] != "raw.FreeResult.rejected" {
		return false
	}
	authorityMarkers := 0
	matchMarkers := 0
	for _, op := range fn.Ops {
		if op.Kind != OpControlFlowBoundary {
			continue
		}
		switch op.Note {
		case memoryRawReleaseLifecycleAuthorityV1:
			authorityMarkers++
		case memoryRawFreeResultSameFrameMatchV1:
			matchMarkers++
		}
	}
	if authorityMarkers != 1 || matchMarkers != 1 {
		return false
	}
	wantValueID := valueID(ValueLocal, action.OwnerPath)
	for _, value := range fn.Values {
		if value.ID == wantValueID && value.Type == "raw.Allocation" &&
			value.Lifetime.Owner == action.OwnerPath {
			return true
		}
	}
	return false
}

func (b *builder) walkClosedMemoryRawFreeResultMatchV1(
	match *frontend.MatchStmt,
) bool {
	rootName, rejectedOwner, ok := b.closedMemoryRawFreeResultMatchShapeV1(match)
	if !ok {
		return false
	}
	b.addControlFlowBoundary(match.At, memoryRawFreeResultSameFrameMatchV1)
	b.walkExpr(match.Value, match.ScrutineeLocal)
	rootBinding, ok := b.releaseBindingForValue(rootName)
	if !ok || rootBinding.TypeName != "raw.FreeResult" {
		b.setReleaseError(
			"plir: function %s raw.FreeResult match root %q has no live binding",
			b.fn.Name,
			rootName,
		)
		return true
	}
	base := cloneReleaseValueBindingsV1(b.releaseBindingByValue)
	for _, matchCase := range match.Cases {
		b.releaseBindingByValue = cloneReleaseValueBindingsV1(base)
		if pattern, rejected := matchCase.Pattern.(*frontend.EnumCasePatternExpr); rejected &&
			pattern.CaseName == "rejected" {
			for _, alias := range []string{
				rejectedOwner,
				valueID(ValueLocal, rejectedOwner),
			} {
				b.releaseBindingByValue[alias] = rootBinding.ID
				b.releaseExpectedByValue[alias] = rootBinding.DescriptorID
			}
		}
		b.walkExpr(matchCase.Guard, "")
		b.walkBlock(matchCase.Body)
	}
	b.releaseBindingByValue = cloneReleaseValueBindingsV1(base)
	b.retireLiveReleaseBinding(rootBinding.ID)
	return true
}

func (b *builder) closedMemoryRawFreeResultMatchShapeV1(
	match *frontend.MatchStmt,
) (string, string, bool) {
	if b == nil || !b.closedMemoryRawReleaseV1 || match == nil ||
		len(match.Cases) != 2 {
		return "", "", false
	}
	root, ok := match.Value.(*frontend.IdentExpr)
	if !ok {
		return "", "", false
	}
	info, ok := b.fn.Locals[root.Name]
	if !ok || info.TypeName != "raw.FreeResult" {
		return "", "", false
	}
	seenFreed := false
	rejectedOwner := ""
	for _, matchCase := range match.Cases {
		if matchCase.Default || matchCase.Guard != nil {
			return "", "", false
		}
		switch pattern := matchCase.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			if pattern.Field != "freed" || seenFreed {
				return "", "", false
			}
			seenFreed = true
		case *frontend.EnumCasePatternExpr:
			if pattern.CaseName != "rejected" || len(pattern.Bindings) != 2 ||
				rejectedOwner != "" {
				return "", "", false
			}
			rejectedOwner = pattern.Bindings[0]
		default:
			return "", "", false
		}
	}
	return root.Name, rejectedOwner, seenFreed && rejectedOwner != ""
}

func cloneReleaseValueBindingsV1(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for value, binding := range in {
		out[value] = binding
	}
	return out
}
