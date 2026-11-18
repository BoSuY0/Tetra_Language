package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// heapEnumConstructorReturnTokenV12 binds one active constructor-result leaf
// to the allocation token that the verified return view names. The semantic
// constructor proof fixes the leaf and source paths. The PLIR view must keep
// that exact source, and an existing scalar release binding must own it.
func (l *lowerer) heapEnumConstructorReturnTokenV12(
	expr frontend.Expr,
	path string,
) (int, bool) {
	if l == nil || expr == nil || l.canonicalRelease == nil || path == "" {
		return 0, false
	}
	f := l.canonicalRelease
	if f.sourceCheckedProgramV1 == nil {
		return 0, false
	}
	var checked *semantics.CheckedFunc
	for index := range f.sourceCheckedProgramV1.Funcs {
		candidate := &f.sourceCheckedProgramV1.Funcs[index]
		if candidate.Name != f.name {
			continue
		}
		if checked != nil {
			return 0, false
		}
		checked = candidate
	}
	if checked == nil || checked.Decl == nil || !checked.ExplicitMemoryRuntimeV2 ||
		checked.Async || checked.ThrowsType != "" || checked.ReturnType != l.returnType {
		return 0, false
	}
	path = strings.ReplaceAll(path, "/", ".")
	proof, exact := semantics.HeapEnumConstructorProofForV12(
		checked.Decl,
		l.returnType,
		expr,
		l.types,
		checked.Module,
		checked.Imports,
	)
	if !exact {
		return 0, false
	}
	var selected semantics.HeapEnumConstructorLeafV12
	matches := 0
	for _, leaf := range proof.Leaves {
		if leaf.Path == path {
			selected = leaf
			matches++
		}
	}
	if matches != 1 || selected.SourcePath == "" ||
		!canonicalOwnedAllocationStorageType(selected.TypeName) {
		return 0, false
	}
	_, token, exact := heapEnumConstructorLeafBindingV12(f, proof, selected)
	return token, exact
}

// heapEnumConstructorReturnMatchesV12 closes every physical token lane for an
// exact constructor return. It applies only when the constructor activates all
// owner leaves in the return layout. Constructors with inactive owner lanes
// stay outside this narrow proof.
func (f *canonicalReleaseFunction) heapEnumConstructorReturnMatchesV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
) (bool, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil || index < 0 ||
		index >= len(fn.Instrs) || fn.Name != f.name ||
		fn.Instrs[index].Kind != ir.IRReturn || ref.ActionSource == "" ||
		releaseSource(fn.Instrs[index].Pos) != ref.ActionSource {
		return false, false
	}
	checked, exact := heapEnumConstructorCheckedFunctionV12(f)
	if !exact || !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil ||
		checked.Async || checked.ThrowsType != "" {
		return false, false
	}
	// Struct results that carry managed closure carriers keep the closure
	// aggregate return proof; the heap-enum constructor proof never claims them.
	if _, closureAggregate := semantics.ClosureAggregateLeavesV10(
		checked.ReturnType, f.types,
	); closureAggregate {
		return false, false
	}
	ret, exact := heapEnumConstructorReturnAtV12(checked.Decl.Body, ref.ActionSource)
	if !exact {
		return false, false
	}
	proof, exact := semantics.HeapEnumConstructorProofForV12(
		checked.Decl,
		checked.ReturnType,
		ret.Value,
		f.types,
		checked.Module,
		checked.Imports,
	)
	if !exact || !heapEnumConstructorAllLeavesActiveV12(
		checked.ReturnType, f.types, proof,
	) {
		return false, false
	}
	if heapEnumConstructorClosureCarrierLeafV14(proof) {
		return false, false
	}

	// From this point the exact, all-active constructor shape is handled here.
	// A missing binding, alias, ABI lane, or stack origin is a failed proof.
	if ref.BindingID != binding.binding.ID ||
		ref.DescriptorID != binding.binding.DescriptorID {
		return true, false
	}
	sig, found := f.sourceCheckedProgramV1.FuncSigs[f.name]
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		f.name,
		sig,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	if !found || sig.ReturnType != checked.ReturnType || err != nil || abi == nil ||
		fn.ReturnSlots != abi.contract.ResultSlotCount {
		return true, false
	}

	seenPaths := make(map[string]bool, len(proof.Leaves))
	seenTokens := make(map[int]bool, len(proof.Leaves))
	currentBinding := false
	for _, slot := range abi.contract.ResultSlots {
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			continue
		case callabi.LinuxX64SlotResultTokenV2:
			if slot.Token == nil ||
				slot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
				slot.Token.ParamIndex != callabi.OwnerTokenNoParamV1 ||
				slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 {
				return true, false
			}
			path := strings.ReplaceAll(slot.Token.LeafPath, "/", ".")
			selected, matches := heapEnumConstructorProofLeafV12(proof, path)
			leafBinding, token, bound := heapEnumConstructorLeafBindingV12(
				f, proof, selected,
			)
			depth := fn.ReturnSlots - 1 - slot.Slot
			if matches != 1 || !bound || seenPaths[path] || seenTokens[token] ||
				!canonicalIslandInputSlotLocalV2(fn, index, token, depth) {
				return true, false
			}
			seenPaths[path] = true
			seenTokens[token] = true
			currentBinding = currentBinding ||
				leafBinding.binding.ID == binding.binding.ID
		default:
			return true, false
		}
	}
	return true, currentBinding && len(seenPaths) == len(proof.Leaves) &&
		len(seenPaths) != 0
}

func heapEnumConstructorCheckedFunctionV12(
	f *canonicalReleaseFunction,
) (semantics.CheckedFunc, bool) {
	var checked semantics.CheckedFunc
	matches := 0
	for _, candidate := range f.sourceCheckedProgramV1.Funcs {
		if candidate.Name == f.name {
			checked, matches = candidate, matches+1
		}
	}
	return checked, matches == 1
}

func heapEnumConstructorReturnAtV12(
	stmts []frontend.Stmt,
	source string,
) (*frontend.ReturnStmt, bool) {
	var matched *frontend.ReturnStmt
	matches := 0
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.ReturnStmt:
				if releaseSource(stmt.At) == source {
					matched, matches = stmt, matches+1
				}
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.IfLetStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					walk(arm.Body)
				}
			}
		}
	}
	walk(stmts)
	return matched, matches == 1
}

func heapEnumConstructorAllLeavesActiveV12(
	typeName string,
	types map[string]*semantics.TypeInfo,
	proof semantics.HeapEnumConstructorProofV12,
) bool {
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported || len(leaves) == 0 || len(leaves) != len(proof.Leaves) {
		return false
	}
	seen := make(map[string]bool, len(proof.Leaves))
	for _, leaf := range proof.Leaves {
		path := strings.ReplaceAll(leaf.Path, "/", ".")
		if path == "" || leaf.SourcePath == "" || seen[path] ||
			!canonicalOwnedAllocationStorageType(leaf.TypeName) {
			return false
		}
		seen[path] = true
	}
	for _, leaf := range leaves {
		path := strings.ReplaceAll(leaf.Path, "/", ".")
		selected, matches := heapEnumConstructorProofLeafV12(proof, path)
		if matches != 1 || selected.TypeName != leaf.TypeName ||
			len(leaf.Guards) == 0 {
			return false
		}
	}
	return true
}

func heapEnumConstructorProofLeafV12(
	proof semantics.HeapEnumConstructorProofV12,
	path string,
) (semantics.HeapEnumConstructorLeafV12, int) {
	var selected semantics.HeapEnumConstructorLeafV12
	matches := 0
	for _, leaf := range proof.Leaves {
		if strings.ReplaceAll(leaf.Path, "/", ".") == path {
			selected, matches = leaf, matches+1
		}
	}
	return selected, matches
}

func heapEnumConstructorLeafBindingV12(
	f *canonicalReleaseFunction,
	proof semantics.HeapEnumConstructorProofV12,
	leaf semantics.HeapEnumConstructorLeafV12,
) (canonicalReleaseBinding, int, bool) {
	if f == nil || leaf.Path == "" || leaf.SourcePath == "" ||
		!canonicalOwnedAllocationStorageType(leaf.TypeName) {
		return canonicalReleaseBinding{}, 0, false
	}
	path := strings.ReplaceAll(leaf.Path, "/", ".")
	rooted := 0
	for _, source := range proof.Sources {
		if leaf.SourcePath == source.Path ||
			strings.HasPrefix(leaf.SourcePath, source.Path+".") {
			rooted++
		}
	}
	if rooted != 1 || f.aliases["$return."+path] != leaf.SourcePath {
		return canonicalReleaseBinding{}, 0, false
	}
	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1(leaf.TypeName)
	if err != nil {
		return canonicalReleaseBinding{}, 0, false
	}
	var selected canonicalReleaseBinding
	found, token := 0, 0
	for _, binding := range f.bindings {
		if binding.composite || binding.storage != canonicalReleaseStorageAllocation ||
			binding.localName != leaf.SourcePath || binding.local < 0 ||
			binding.slots != 2 || binding.binding.FunctionID != f.name ||
			binding.binding.TypeName != leaf.TypeName ||
			binding.binding.DescriptorID != descriptorID ||
			len(binding.binding.DropFlags) != 0 || len(binding.binding.Tokens) != 1 ||
			binding.binding.Tokens[0].LeafPath != "" ||
			binding.binding.Tokens[0].TokenValueID != binding.tokenValueID ||
			binding.tokenValueID == "" {
			continue
		}
		candidate, present := f.tokenLocals[binding.tokenValueID]
		if !present || candidate < 0 {
			return canonicalReleaseBinding{}, 0, false
		}
		selected = binding
		found++
		token = candidate
	}
	return selected, token, found == 1
}

// A constructor payload that is a generated erased closure carrier keeps the
// carrier's own capture transfer: its leaf source is the captured owner, not
// a scalar binding of the constructor, so this proof never claims it.
func heapEnumConstructorClosureCarrierLeafV14(proof semantics.HeapEnumConstructorProofV12) bool {
	for _, leaf := range proof.Leaves {
		if strings.Contains(leaf.Path, ".__v7_closure_") {
			return true
		}
	}
	return false
}
