package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// These facts refer to the private copied declarations, never to source names
// alone. Only the process-root construction can install them in CheckOptions.
type globalOwnedFrameV10 struct {
	roots      map[string]bool
	writebacks map[int]bool
}

func globalOwnedWritebackTypeV10(name string, types map[string]*TypeInfo) bool {
	leaves, supported := OwnedAllocationLeavesV1(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName != "str" && !ownedAllocationSliceType(leaf.TypeName) {
			return false
		}
	}
	return true
}

func recordGlobalOwnedFrameV10(opt *CheckOptions, fn *frontend.FuncDecl,
	roots []globalProcessRootV7, required map[int]bool,
) {
	if len(required) == 0 {
		return
	}
	if opt.globalOwnedFramesV10 == nil {
		opt.globalOwnedFramesV10 = map[*frontend.FuncDecl]*globalOwnedFrameV10{}
	}
	facts := &globalOwnedFrameV10{roots: map[string]bool{}, writebacks: map[int]bool{}}
	for index, root := range roots {
		if required[index] {
			facts.roots[root.local] = true
		}
	}
	for index, param := range fn.Params {
		if facts.roots[param.Name] && param.Ownership == "inout" {
			facts.writebacks[index] = true
		}
	}
	opt.globalOwnedFramesV10[fn] = facts
}

func globalOwnedRootsFactV10(opt CheckOptions, fn *frontend.FuncDecl) map[string]bool {
	if frame := opt.globalOwnedFramesV10[fn]; frame != nil && opt.ExplicitMemoryRuntimeV2 {
		return frame.roots
	}
	return nil
}

func globalOwnedWritebacksFactV10(opt CheckOptions, fn *frontend.FuncDecl) map[int]bool {
	if frame := opt.globalOwnedFramesV10[fn]; frame != nil && opt.ExplicitMemoryRuntimeV2 {
		return frame.writebacks
	}
	return nil
}

func checkProcessRootInoutReassignV10(fn *frontend.FuncDecl, sig FuncSig,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState, opt CheckOptions,
	locals map[string]LocalInfo,
) (map[int]bool, error) {
	state.globalOwnedFrameV10 = opt.globalOwnedFramesV10[fn]
	if err := checkGlobalWritebackAliasesV10(fn, sig, locals, funcs, types,
		module, imports, state); err != nil {
		return nil, err
	}
	copy := *fn
	copy.Params = append([]frontend.ParamDecl(nil), fn.Params...)
	if state.explicitMemoryRuntimeV2 && state.globalOwnedFrameV10 != nil {
		for index := range state.globalOwnedFrameV10.writebacks {
			if !globalOwnedRootWrittenV12(fn.Body, fn.Params[index].Name,
				sig.ParamTypes[index], types) {
				continue // Forwarded replacements use the checked callee summary.
			}
			if !globalOwnedWritebackTypeV10(sig.ParamTypes[index], types) {
				return nil, globalRootErrorV7(fn.Params[index].At,
					"replacement type '%s' requires unguarded allocation leaves",
					sig.ParamTypes[index])
			}
			if err := checkGlobalReplacementSourcesV10(fn.Body, fn.Params[index].Name,
				sig.ParamTypes[index], funcs, types, module, imports, false); err != nil {
				return nil, err
			}
			// The ordinary narrow validator still checks every source inout
			// parameter. This private parameter has the stronger root proof.
			copy.Params[index].Ownership = "borrow"
		}
	}
	facts, err := checkInoutOwnedSliceReassignV2(&copy, sig, funcs, types, module,
		imports, state.explicitMemoryRuntimeV2)
	if err != nil {
		return nil, err
	}
	if index, proved := forwardManagedBackingInout(&copy, sig, funcs, types, module,
		imports, state, locals); proved {
		if facts == nil {
			facts = map[int]bool{}
		}
		facts[index] = true
	}
	return facts, nil
}

func checkGlobalReplacementSourcesV10(body []frontend.Stmt, root, typeName string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, requireDescriptor bool,
) error {
	_, err := rewriteGlobalNodesV7(body, func(node any) (any, error) {
		assign, assignment := node.(*frontend.AssignStmt)
		if !assignment {
			return node, nil
		}
		replacementType, target := globalOwnedReplacementTargetTypeV12(
			assign.Target, root, typeName, types,
		)
		if !target {
			return node, nil
		}
		if assign.CompoundValue != nil ||
			!globalFreshProducerV10(assign.Value, replacementType, funcs, types,
				module, imports, requireDescriptor) {
			return nil, globalRootErrorV7(assign.At,
				"replacement of '%s' requires a checked fresh local producer of '%s'",
				root, replacementType)
		}
		return node, nil
	})
	return err
}

func globalFreshProducerV10(expr frontend.Expr, typeName string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, requireDescriptor bool,
) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || len(call.TypeArgs) != 0 || len(call.ArgLabels) != 0 {
		return false
	}
	for _, arg := range call.Args {
		_, image := arg.(*frontend.StringLitExpr)
		if !image && !OwnedSliceBranchPlainReadV2(arg) {
			return false
		}
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || !sig.ReleaseContractLocal || sig.Async || sig.Generic ||
		sig.ThrowsType != "" || sig.ReturnType != typeName || sig.ReturnOwnership == "borrow" ||
		requireDescriptor && sig.ReturnReleaseDescriptor == nil ||
		sig.ReleaseLifecycleUnsupported != "" {
		return false
	}
	for index, ownership := range sig.ParamOwnership {
		borrowedCopy := ownership == "borrow" &&
			(sig.ParamTypes[index] == "str" || ownedAllocationSliceType(sig.ParamTypes[index]))
		memoryInput := typeMayContainRegion(sig.ParamTypes[index], types) ||
			typeMayContainPtr(sig.ParamTypes[index], types) || sig.ParamTypes[index] == "str"
		if ownership == "inout" || ownership == "consume" || !borrowedCopy && memoryInput {
			return false
		}
	}
	leaves, supported := OwnedAllocationLeavesV1(typeName, types)
	if !supported {
		return false
	}
	for _, leaf := range leaves {
		if OwnedAllocationReturnMayAliasV1(sig, leaf, types) {
			return false
		}
	}
	return len(leaves) != 0
}

func GlobalOwnedInoutReleaseV10(program *CheckedProgram, name string, index int) bool {
	for i := range program.Funcs {
		fn := &program.Funcs[i]
		if fn.Name == name {
			return fn.ExplicitMemoryRuntimeV2 && fn.CanonicalAggregateReleaseV1 &&
				fn.GlobalOwnedWritebacksV10[index] &&
				InoutOwnedReleaseWritebackV1(program.FuncSigs[name], index)
		}
	}
	return false
}

func checkProcessRootInoutArgumentV10(arg frontend.Expr, index int, sig FuncSig,
	locals map[string]LocalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) error {
	name := exprNameForInoutV2(arg)
	if state == nil || !state.explicitMemoryRuntimeV2 || state.globalOwnedFrameV10 == nil ||
		!state.globalOwnedFrameV10.roots[name] || !InoutOwnedReleaseWritebackV1(sig, index) {
		return rejectBareOwnedSliceInoutArgumentV2(arg, index, sig, locals,
			funcs, types, module, imports, state)
	}
	info, found := locals[name]
	if !found || info.ActorField || info.TypeName != sig.ParamTypes[index] ||
		!globalOwnedWritebackTypeV10(info.TypeName, types) {
		return globalRootErrorV7(arg.Pos(), "inout argument lacks exact process-root storage")
	}
	for local, info := range locals {
		if state.globalOwnedFrameV10.roots[local] ||
			ownedAllocationSliceType(info.TypeName) && state.ownedAllocationSlices[local] {
			continue
		}
		if info.TypeName == "str" || typeMayContainRegion(info.TypeName, types) ||
			typeMayContainPtr(info.TypeName, types) || globalTypeNeedsReleaseV7(info.TypeName, types) {
			return globalRootErrorV7(arg.Pos(),
				"inout writeback has no disjoint-owner proof for local '%s'", local)
		}
	}
	return nil
}

func seedGlobalOwnedWritebackFactsV10(world *module.World, opt CheckOptions,
	program *CheckedProgram,
) {
	if !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return
	}
	for _, file := range world.Files {
		for _, fn := range file.Funcs {
			if frame := opt.globalOwnedFramesV10[fn]; frame != nil {
				name := qualifyName(file.Module, fn.Name)
				sig := program.FuncSigs[name]
				sig.GlobalOwnedWritebacksV10 = frame.writebacks
				sig.GlobalOwnedRootsV10 = frame.roots
				program.FuncSigs[name] = sig
			}
		}
	}
}

func validateGlobalOwnedWritebackSourcesV10(program *CheckedProgram) error {
	for _, fn := range program.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 {
			continue
		}
		sig := program.FuncSigs[fn.Name]
		if fn.Name == program.MainName {
			if err := validateGlobalMainStringSourcesV10(fn, program); err != nil {
				return err
			}
		}
		for index := range fn.GlobalOwnedWritebacksV10 {
			if InoutOwnedReleaseWritebackV1(sig, index) &&
				globalOwnedWritebackTypeV10(sig.ParamTypes[index], program.Types) &&
				!globalOwnedWritebackLayoutV10(program, sig, index) {
				return globalRootErrorV7(fn.Decl.Pos,
					"whole-root writeback requires an allocation-only release descriptor")
			}
			if !globalOwnedRootWrittenV12(fn.Decl.Body, fn.Decl.Params[index].Name,
				sig.ParamTypes[index], program.Types) {
				continue
			}
			if err := checkGlobalReplacementSourcesV10(fn.Decl.Body, fn.Decl.Params[index].Name,
				sig.ParamTypes[index], program.FuncSigs, program.Types, fn.Module, fn.Imports,
				true); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateGlobalMainStringSourcesV10(fn CheckedFunc, program *CheckedProgram) error {
	_, err := rewriteGlobalNodesV7(fn.Decl.Body, func(node any) (any, error) {
		assign, assignment := node.(*frontend.AssignStmt)
		if !assignment {
			return node, nil
		}
		name := exprNameForInoutV2(assign.Target)
		if !fn.GlobalOwnedRootsV10[name] || fn.Locals[name].TypeName != "str" {
			return node, nil
		}
		call, direct := assign.Value.(*frontend.CallExpr)
		if !direct {
			return node, nil
		}
		callee, err := resolveCheckedCallName(call.Name, program.FuncSigs,
			fn.Module, fn.Imports, call.At)
		if err != nil || !program.FuncSigs[callee].ReleaseContractLocal {
			return node, nil // Existing intrinsic and literal rules remain in force.
		}
		if !globalFreshProducerV10(call, "str", program.FuncSigs, program.Types,
			fn.Module, fn.Imports, true) {
			return nil, globalRootErrorV7(assign.At,
				"String root replacement requires a checked fresh local producer")
		}
		return node, nil
	})
	return err
}
