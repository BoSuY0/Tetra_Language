package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// Arguments are evaluated in source order. Each temporary becomes live only
// after its expression succeeds. The final call uses the named owner.
func (b *builder) walkConsumeArgTemporariesV2(call *frontend.CallExpr) *frontend.CallExpr {
	depth := len(b.consumeArgPendingV2)
	defer func() { b.consumeArgPendingV2 = b.consumeArgPendingV2[:depth] }()
	var rewritten *frontend.CallExpr
	for index, arg := range call.Args {
		fact, temporary := b.fn.ConsumeArgTemporariesV2[arg]
		if !b.fn.ExplicitMemoryRuntimeV2 || !temporary ||
			fact.Call != call || fact.ArgIndex != index {
			b.walkExpr(arg, "")
			continue
		}
		b.walkExpr(arg, fact.Name)
		b.consumeArgPendingV2 = append(b.consumeArgPendingV2, fact.Name)
		if rewritten == nil {
			copy := *call
			copy.Args = append([]frontend.Expr(nil), call.Args...)
			rewritten = &copy
		}
		rewritten.Args[index] = &frontend.IdentExpr{At: arg.Pos(), Name: fact.Name}
	}
	if rewritten != nil {
		return rewritten
	}
	return call
}

func (b *builder) consumeArgTemporaryNamesV2(args []frontend.Expr) []string {
	if !b.fn.ExplicitMemoryRuntimeV2 || len(b.fn.ConsumeArgTemporariesV2) == 0 {
		return nil
	}
	names := make([]string, len(args))
	any := false
	for index, arg := range args {
		ident, direct := arg.(*frontend.IdentExpr)
		if !direct {
			continue
		}
		for _, fact := range b.fn.ConsumeArgTemporariesV2 {
			if fact.Name == ident.Name && strings.HasPrefix(fact.Name, "$consume_arg_v2_") {
				names[index], any = ident.Name, true
				break
			}
		}
	}
	if !any {
		return nil
	}
	return names
}

func verifyConsumeArgTemporaryCallsV2(prog *Program) error {
	functions := map[string]Function{}
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
	}
	for _, fn := range prog.Funcs {
		for position := range fn.Ops {
			if len(fn.Ops[position].ConsumeArgTemporariesV2) == 0 {
				continue
			}
			op := fn.Ops[position]
			callee, found := functions[op.CallTarget]
			if !found || op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
				callee.Summary == nil || callee.Summary.Async || callee.ReleaseUnsupported != nil ||
				len(op.ConsumeArgTemporariesV2) != len(callee.Summary.ParamTypes) {
				return fmt.Errorf("plir verifier: %s invalid consume argument temporary call",
					fn.Name)
			}
			seen := map[string]bool{}
			for index, name := range op.ConsumeArgTemporariesV2 {
				if name == "" {
					continue
				}
				if seen[name] || !strings.HasPrefix(name, "$consume_arg_v2_") ||
					index >= len(callee.Summary.ParamOwnership) ||
					callee.Summary.ParamOwnership[index] != "consume" ||
					!releaseOperationValuesContain("local:"+name, op.Inputs) {
					return fmt.Errorf("plir verifier: %s invalid consume argument temporary input",
						fn.Name)
				}
				seen[name] = true
				matched := false
				for _, value := range fn.Values {
					if value.ID == "local:"+name {
						matched = value.Type == callee.Summary.ParamTypes[index]
					}
				}
				if !matched {
					return fmt.Errorf("plir verifier: %s consume argument temporary type mismatch",
						fn.Name)
				}
			}
			if len(seen) == 0 {
				return fmt.Errorf("plir verifier: %s consume argument temporary call has no owners",
					fn.Name)
			}
		}
	}
	return nil
}

func (b *builder) consumeArgTemporaryTargetV2(target string) bool {
	for _, fact := range b.fn.ConsumeArgTemporariesV2 {
		if fact.Name == target && strings.HasPrefix(fact.Name, "$consume_arg_v2_") {
			return true
		}
	}
	return false
}

func (b *builder) walkConsumeArgTemporaryTryV2(tried *frontend.TryExpr, target string) bool {
	if !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct {
		return false
	}
	argumentCall := false
	for _, arg := range call.Args {
		fact, argument := b.fn.ConsumeArgTemporariesV2[arg]
		argumentCall = argumentCall || argument && strings.HasPrefix(fact.Name, "$consume_arg_v2_")
	}
	if !argumentCall && !b.consumeArgTemporaryTargetV2(target) && len(b.consumeArgPendingV2) == 0 {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ThrowsType == "" || sig.Async || !sig.ReleaseContractLocal ||
		sig.ReleaseLifecycleUnsupported != "" {
		b.setReleaseError("plir: consume argument temporary try lacks a checked throwing call")
		return true
	}
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	op := b.ops[len(b.ops)-1]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect || op.CallNoUnwind ||
		op.CallTarget == "" || op.Block != b.current {
		b.setReleaseError("plir: consume argument temporary try lacks a direct call edge")
		return true
	}
	parent := b.current
	errorBlock := b.newBlock("try_error", tried.At, false)
	success := b.newBlock("try_success", tried.At, false)
	b.addEdge(parent, errorBlock)
	b.addEdge(parent, success)
	b.current = errorBlock
	terminal := b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(tried.At), Inputs: []string{"$try_error"},
	})
	seen := map[string]bool{}
	for index := len(b.consumeArgPendingV2) - 1; index >= 0; index-- {
		root := b.consumeArgPendingV2[index]
		var paths []string
		for path := range b.releaseBindingByValue {
			if path == root || strings.HasPrefix(path, root+".") {
				paths = append(paths, path)
			}
		}
		sort.Strings(paths)
		for _, path := range paths {
			binding, live := b.releaseBindingForValue(path)
			if !live || seen[binding.ID] {
				continue
			}
			seen[binding.ID] = true
			_, owner, _ := strings.Cut(binding.ValueID, ":")
			b.consumeArgErrorCleanupsV2 = append(b.consumeArgErrorCleanupsV2, CleanupAction{
				Kind: cleanupKindOwnedValue, OwnerPath: owner,
				Source:           "try_error@" + sourceString(tried.At),
				ReleaseBindingID: binding.ID, ReleaseDescriptorID: binding.DescriptorID,
				Block: errorBlock, AfterOp: terminal.ID,
			})
		}
	}
	b.current = success
	return true
}

func (b *builder) appendConsumeArgTemporaryCleanupV2(actions []CleanupAction) []CleanupAction {
	for _, action := range b.consumeArgErrorCleanupsV2 {
		alreadyPlanned := false
		for _, existing := range actions {
			if existing.ReleaseBindingID == action.ReleaseBindingID &&
				existing.ReleaseDescriptorID == action.ReleaseDescriptorID &&
				existing.Source == action.Source &&
				(existing.Block == "" || existing.Block == action.Block) &&
				(existing.AfterOp == "" || existing.AfterOp == action.AfterOp) {
				alreadyPlanned = true
				break
			}
		}
		if alreadyPlanned {
			continue // A moved literal field can retain its source binding.
		}
		action.Order = len(actions)
		actions = append(actions, action)
	}
	return actions
}

// This successor admits only consumed synthetic argument storage. Ordinary
// consumed locals retain the predecessor throwing-call restriction.
func verifiedConsumeArgTemporaryTryV2(fn Function, call Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if len(call.ConsumeArgTemporariesV2) == 0 || call.CallDispatch != CallDispatchDirect {
		return false
	}
	temporaries := map[string]bool{}
	for _, name := range call.ConsumeArgTemporariesV2 {
		if name != "" {
			if !strings.HasPrefix(name, "$consume_arg_v2_") ||
				!releaseOperationValuesContain("local:"+name, call.Inputs) {
				return false
			}
			temporaries[name] = true
		}
	}
	consumed := 0
	for _, use := range call.ReleaseUses {
		if use.Role != ReleaseUseConsume {
			continue
		}
		found := false
		for _, binding := range fn.ReleaseBindings {
			if binding.ID != use.BindingID || binding.DescriptorID != use.DescriptorID {
				continue
			}
			_, path, _ := strings.Cut(binding.ValueID, ":")
			root, _, _ := strings.Cut(path, ".")
			descriptor, known := descriptors[binding.DescriptorID]
			found = temporaries[root] && known && descriptor.EarlyReleaseSafe &&
				!strings.HasPrefix(binding.BirthID, "entry:param:")
		}
		if !found {
			return false
		}
		consumed++
	}
	return consumed > 0
}
