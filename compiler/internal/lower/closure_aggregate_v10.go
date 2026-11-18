package lower

import (
	"reflect"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func erasedClosureConsumeParamV10(source *semantics.CheckedProgram, caller string,
	op plir.Operation, sig semantics.FuncSig, binding canonicalReleaseBinding,
) (int, bool) {
	if len(sig.ParamTypes) != len(sig.ParamOwnership) ||
		len(sig.ParamTypes) != len(sig.ParamReleaseDescriptors) {
		return -1, false
	}
	index, count := -1, 0
	var visit func(frontend.Expr) (frontend.Expr, error)
	visit = func(expr frontend.Expr) (frontend.Expr, error) {
		if call, direct := expr.(*frontend.CallExpr); direct &&
			call.Name == op.CallTarget && releaseSource(call.At) == op.Source &&
			len(call.Args) == len(sig.ParamTypes) {
			for i, arg := range call.Args {
				root, named := arg.(*frontend.IdentExpr)
				ref := sig.ParamReleaseDescriptors[i]
				if named && root.Name == binding.localName && sig.ParamOwnership[i] == "consume" &&
					sig.ParamTypes[i] == binding.binding.TypeName && ref != nil &&
					ref.Kind == releasecontract.DescriptorRefConcrete &&
					ref.DescriptorID == binding.binding.DescriptorID {
					index, count = i, count+1
				}
			}
		}
		return expr, visitErasedCallExpressionsV10(reflect.ValueOf(expr), visit)
	}
	for _, fn := range source.Funcs {
		if fn.Name == caller && fn.Decl != nil {
			_ = visitErasedCallExpressionsV10(reflect.ValueOf(fn.Decl.Body), visit)
		}
	}
	return index, count == 1
}

// Select expression interfaces without visiting the same call through its
// concrete pointer twice. Source calls have already been resolved by checking.
func visitErasedCallExpressionsV10(value reflect.Value,
	visit func(frontend.Expr) (frontend.Expr, error),
) error {
	if !value.IsValid() {
		return nil
	}
	if value.Kind() == reflect.Interface && !value.IsNil() {
		if expr, ok := value.Interface().(frontend.Expr); ok {
			_, err := visit(expr)
			return err
		}
		return visitErasedCallExpressionsV10(value.Elem(), visit)
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		return visitErasedCallExpressionsV10(value.Elem(), visit)
	}
	switch value.Kind() {
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if err := visitErasedCallExpressionsV10(value.Field(i), visit); err != nil {
				return err
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			if err := visitErasedCallExpressionsV10(value.Index(i), visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkedWholeErasedClosureConsumeV10(caller semantics.CheckedFunc,
	op plir.Operation, binding canonicalReleaseBinding, source *semantics.CheckedProgram,
	descriptors map[string]releasecontract.ReleaseDescriptorV1, programs ...*plir.Program,
) (string, bool) {
	if source == nil || !caller.ExplicitMemoryRuntimeV2 || !binding.composite ||
		len(binding.binding.DropFlags) != 0 || op.Kind != plir.OpCall ||
		op.CallDispatch != plir.CallDispatchDirect ||
		!strings.HasPrefix(binding.binding.TypeName[strings.LastIndex(binding.binding.TypeName, ".")+1:],
			"__v7_closure_erased_") {
		return "", false
	}
	sig, found := source.FuncSigs[op.CallTarget]
	index, exact := erasedClosureConsumeParamV10(source, caller.Name, op, sig, binding)
	if !found || !exact {
		return "", false
	}
	reads := false
	for _, input := range op.Inputs {
		reads = reads || input == binding.localName || input == binding.binding.ValueID
	}
	if !reads {
		return "", false
	}
	for _, checked := range source.Funcs {
		if checked.Name != op.CallTarget || checked.Decl == nil || index >= len(checked.Decl.Params) {
			continue
		}
		param := checked.Decl.Params[index].Name
		for _, program := range programs {
			if program == nil {
				continue
			}
			for _, fn := range program.Funcs {
				if fn.Name != checked.Name {
					continue
				}
				for _, entry := range fn.ReleaseBindings {
					if entry.ValueID != "param:"+param || entry.DescriptorID != binding.binding.DescriptorID {
						continue
					}
					proved := checkedErasedClosureConsumeEntryV8(
						checked, entry, descriptors[entry.DescriptorID], source)
					if proved &&
						len(entry.Tokens) == len(binding.binding.Tokens) && len(entry.Tokens) != 0 {
						return strings.ReplaceAll(entry.Tokens[0].LeafPath, "/", "."), true
					}
				}
			}
		}
	}
	return "", false
}

// A whole carrier call must transport every possible leaf, including zero
// tokens from inactive cases. The primary plan annotation is not sufficient.
// Check the complete physical ABI and the actual final token loads at the call.
func (f *canonicalReleaseFunction) erasedClosureWholeCallTokensV10(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) (bool, bool) {
	binding, bound := f.bindings[ref.BindingID]
	op := f.operations[ref.ActionID]
	if !bound || !binding.composite || f.sourceCheckedProgramV1 == nil ||
		!strings.HasPrefix(binding.binding.TypeName[strings.LastIndex(binding.binding.TypeName, ".")+1:],
			"__v7_closure_erased_") {
		return false, false
	}
	sig, found := f.sourceCheckedProgramV1.FuncSigs[op.CallTarget]
	paramIndex, exact := erasedClosureConsumeParamV10(
		f.sourceCheckedProgramV1, f.name, op, sig, binding)
	if !found || !exact {
		return false, false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(op.CallTarget, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || index < 0 || index >= len(fn.Instrs) {
		return true, false
	}
	call := fn.Instrs[index]
	tokens := abi.contract.ParamTokenSlots
	if call.Kind != ir.IRCall || call.Name != op.CallTarget ||
		call.CallABIDigest != abi.contract.Digest ||
		call.LogicalCallABIDigest != abi.contract.LogicalDigest ||
		call.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		index < len(tokens) {
		return true, false
	}
	seen := map[string]bool{}
	for i, token := range tokens {
		if token.Lane.ParamIndex != paramIndex {
			continue
		}
		path := strings.ReplaceAll(token.Lane.LeafPath, "/", ".")
		leaf, found := canonicalReleaseLeafForPath(binding.leaves, path)
		load := fn.Instrs[index-len(tokens)+i]
		if !found || seen[path] || token.Lane.ParamIndex != paramIndex ||
			load.Kind != ir.IRLoadLocal || load.Local != leaf.tokenLocal || leaf.tokenLocal < 0 {
			return true, false
		}
		seen[path] = true
	}
	return true, len(seen) == len(binding.leaves)
}

func (f *canonicalReleaseFunction) erasedClosureExtraTokenV10(
	plan allocplan.ReleasePlanV1, fallback int,
) int {
	binding := f.bindings[plan.BindingID]
	if plan.Role == plir.ReleaseUseConsume && binding.composite &&
		strings.Contains(binding.binding.TypeName, "__v7_closure_erased_") {
		if leaf, found := f.compositeConsumeLeafForRef(releasePlanIRRef(plan)); found {
			return leaf.tokenLocal
		}
	}
	return fallback
}

func (f *canonicalReleaseFunction) decorateErasedClosureExtraConsumeV10(
	instr *ir.IRInstr, ref ir.IRReleasePlanRefV1,
) {
	binding := f.bindings[ref.BindingID]
	if ref.Role == "consume" && binding.composite &&
		strings.Contains(binding.binding.TypeName, "__v7_closure_erased_") {
		if leaf, found := f.compositeConsumeLeafForRef(ref); found {
			instr.ReleaseLeafPath, instr.ReleaseLeafDescriptor = leaf.path, leaf.descriptorID
		}
	}
}

func (l *lowerer) emitClosureAggregateDropV10(stmt *frontend.DropStmt) (bool, error) {
	if l == nil || l.canonicalRelease == nil || !l.canonicalRelease.collectionOptionalExplicitV4() {
		return false, nil
	}
	root, named := islandLocalPath(stmt.Value)
	if !named || root == "" {
		return false, nil
	}
	typ, err := l.inferExprType(stmt.Value)
	if err != nil {
		return false, nil
	}
	if _, proved := semantics.ClosureAggregateLeavesV10(typ, l.types); !proved {
		return false, nil
	}
	// The authenticated PLIR drop already selected the exact whole-root
	// claims. A called field can be one composite binding; a local constructor
	// can retain scalar source bindings. Emit those complete plans once.
	return true, l.emitAggregateOverwriteDropsV1(stmt.At)
}

func (f *canonicalReleaseFunction) closureAggregateOverwriteDropsV10(
	owner string, pos frontend.Position, drops []allocplan.ReleasePlanV1,
) bool {
	if f == nil || !f.collectionOptionalExplicitV4() || len(drops) == 0 {
		return false
	}
	if _, proved := semantics.ClosureAggregateLeavesV10(
		f.collectionNestedPathTypeV7(owner), f.types); !proved {
		return false
	}
	for _, drop := range drops {
		operation, found := f.operations[drop.ActionID]
		expected, planned := f.expected[drop.ID]
		if !found || !planned || expected.Digest != drop.Digest ||
			operation.Kind != plir.OpRelease || operation.Source != releaseSource(pos) ||
			operation.Note != "closure aggregate overwrite retires the old root after RHS evaluation" {
			return false
		}
		matched := false
		for _, use := range operation.ReleaseUses {
			matched = matched || use.Role == plir.ReleaseUseDrop &&
				use.BindingID == drop.BindingID && use.DescriptorID == drop.DescriptorID
		}
		if !matched {
			return false
		}
	}
	return true
}

func (l *lowerer) erasedClosureInactiveResultV10(
	expr frontend.Expr, name, path string,
) bool {
	if l == nil || l.canonicalRelease == nil || !l.canonicalRelease.collectionOptionalExplicitV4() {
		return false
	}
	if _, proved := semantics.ClosureAggregateLeavesV10(name, l.types); proved {
		literal, direct := expr.(*frontend.StructLitExpr)
		field, rest, nested := strings.Cut(path, ".")
		if !direct || !nested {
			return false
		}
		for _, init := range literal.Fields {
			if init.Name == field {
				return l.erasedClosureInactiveResultV10(init.Value,
					l.types[name].FieldMap[field].TypeName, rest)
			}
		}
		return false
	}
	if !strings.HasPrefix(name[strings.LastIndex(name, ".")+1:], "__v7_closure_erased_") {
		return false
	}
	if l.erasedClosureInactiveTokenV8(expr, name, path) {
		return true
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(name, l.types)
	for _, leaf := range leaves {
		if !supported || leaf.Path != path || !canonicalOwnedAllocationStorageType(leaf.TypeName) {
			continue
		}
		switch value := expr.(type) {
		case *frontend.CallExpr:
			root, variant, found := l.resolveEnumCaseConstructor(value)
			return found && root == name && len(value.Args) == len(variant.PayloadTypes) &&
				variant.Name != leaf.Case
		case *frontend.FieldAccessExpr:
			variant, found := l.types[name].CaseMap[value.Field]
			return found && value.EnumType == name && variant.Ordinal == value.EnumOrdinal &&
				len(variant.PayloadTypes) == 0 && variant.Name != leaf.Case
		}
	}
	return false
}

func (l *lowerer) erasedClosureCompositeTokenV10(expr frontend.Expr, path string) (int, bool) {
	root, named := islandLocalPath(expr)
	if !named || path == "" || l == nil || l.canonicalRelease == nil ||
		!l.canonicalRelease.collectionOptionalExplicitV4() {
		return 0, false
	}
	typ, err := l.inferExprType(expr)
	if err != nil {
		return 0, false
	}
	_, aggregate := semantics.ClosureAggregateLeavesV10(typ, l.types)
	carrier := strings.HasPrefix(typ[strings.LastIndex(typ, ".")+1:], "__v7_closure_erased_")
	if !aggregate && !carrier {
		return 0, false
	}
	if aggregate {
		leaves, supported := semantics.ClosureAggregateLeavesV10(typ, l.types)
		for _, leaf := range leaves {
			if supported && leaf.Path == path {
				resource := joinIslandSlicePath(root, leaf.ResourcePath)
				if token, found := l.islandSliceOwnerTokens[resource]; found {
					return token, true
				}
			}
		}
	}
	for _, binding := range l.canonicalRelease.bindings {
		if binding.composite && binding.localName == root && binding.binding.TypeName == typ {
			if leaf, found := canonicalReleaseLeafForPath(binding.leaves, path); found &&
				leaf.tokenLocal >= 0 && leaf.tokenValueID != "" {
				local, known := l.canonicalRelease.tokenLocals[leaf.tokenValueID]
				if known && local == leaf.tokenLocal {
					return local, true
				}
			}
		}
	}
	if carrier {
		if local, found, zero := l.erasedClosureCallTokenV8(expr, typ, path); found && !zero {
			return local, true
		}
	}
	return 0, false
}

// Borrow summaries use resource paths ($caseN.payloadN), while authenticated
// release tokens use named enum cases. Translate only an exact generated
// carrier leaf. A missing token still reaches the predecessor refusal.
func (l *lowerer) erasedClosureBorrowTokenV10(source string) (int, bool) {
	if l == nil || l.canonicalRelease == nil || !l.canonicalRelease.collectionOptionalExplicitV4() {
		return 0, false
	}
	parts := strings.Split(source, ".")
	for i, part := range parts {
		if !strings.HasPrefix(part, "$case") || i == 0 || i+2 != len(parts) ||
			!strings.HasPrefix(parts[i+1], "payload") {
			continue
		}
		ordinal, err := strconv.Atoi(strings.TrimPrefix(part, "$case"))
		payload, payloadErr := strconv.Atoi(strings.TrimPrefix(parts[i+1], "payload"))
		if err != nil || payloadErr != nil || ordinal < 0 || payload < 0 {
			return 0, false
		}
		root := strings.Join(parts[:i], ".")
		expr := canonicalReleaseOwnerExprV1(root, frontend.Position{})
		typeName, err := l.inferExprType(expr)
		typ := l.types[typeName]
		if err != nil || typ == nil || typ.Kind != semantics.TypeEnum ||
			!strings.Contains(typeName, "__v7_closure_erased_") || ordinal >= len(typ.EnumCases) {
			return 0, false
		}
		variant := typ.EnumCases[ordinal]
		if variant.Ordinal != int32(ordinal) || payload >= len(variant.PayloadTypes) ||
			!canonicalOwnedAllocationStorageType(variant.PayloadTypes[payload]) {
			return 0, false
		}
		path := variant.Name + "." + strconv.Itoa(payload)
		if token, found := l.islandSliceOwnerTokens[root+"."+path]; found {
			return token, true
		}
		return l.erasedClosureCompositeTokenV10(expr, path)
	}
	return 0, false
}

func checkedClosureAggregateResultV10(checked semantics.CheckedFunc, prog plir.Function,
	binding releasecontract.ReleaseBindingV1, descriptor releasecontract.ReleaseDescriptorV1,
	source *semantics.CheckedProgram,
) bool {
	if source == nil || !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil ||
		checked.Async || binding.FunctionID != checked.Name ||
		descriptor.ID != binding.DescriptorID ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		return false
	}
	digest, err := releasecontract.ReleaseDescriptorDigestV1(descriptor)
	if err != nil || digest != descriptor.ID {
		return false
	}
	leaves, supported := semantics.ClosureAggregateLeavesV10(binding.TypeName, source.Types)
	if !supported || len(leaves) != len(binding.Tokens) {
		return false
	}
	paths := map[string]bool{}
	for _, leaf := range leaves {
		if !canonicalOwnedAllocationStorageType(leaf.TypeName) || paths[leaf.Path] {
			return false
		}
		paths[leaf.Path] = true
	}
	tokens := map[string]bool{}
	for _, token := range binding.Tokens {
		path := strings.ReplaceAll(token.LeafPath, "/", ".")
		if !paths[path] || token.TokenValueID == "" || tokens[token.TokenValueID] {
			return false
		}
		delete(paths, path)
		tokens[token.TokenValueID] = true
	}
	for _, op := range prog.Ops {
		if op.Kind != plir.OpCall || op.CallDispatch != plir.CallDispatchDirect ||
			len(op.Outputs) != 1 || op.Outputs[0] != binding.ValueID ||
			binding.BirthID != op.ID+":output:0" {
			continue
		}
		sig, found := source.FuncSigs[op.CallTarget]
		if !found || !sig.ReleaseContractLocal || sig.Async || sig.Generic ||
			sig.ThrowsType != "" || sig.ReturnOwnership == "borrow" ||
			sig.ReturnType != binding.TypeName || sig.ReturnReleaseDescriptor == nil ||
			sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
			sig.ReturnReleaseDescriptor.DescriptorID != descriptor.ID {
			return false
		}
		for _, use := range op.ReleaseUses {
			if use.Role == plir.ReleaseUseProduce && use.BindingID == binding.ID &&
				use.DescriptorID == descriptor.ID {
				return true
			}
		}
	}
	return false
}

// A generated carrier constructor supplies only its selected capture payload.
// Resolve that payload's existing physical claim, without inventing authority
// for another case. The ordinary exit-token validator checks the transfer.
func (l *lowerer) erasedClosureConstructorTokenV10(
	expr frontend.Expr, path string,
) (int, bool) {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || l == nil || l.canonicalRelease == nil ||
		l.canonicalRelease.sourceCheckedProgramV1 == nil {
		return 0, false
	}
	explicit := false
	for _, fn := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
		explicit = explicit || fn.Name == l.canonicalRelease.name && fn.ExplicitMemoryRuntimeV2
	}
	if !explicit {
		return 0, false
	}
	root, variant, found := l.resolveEnumCaseConstructor(call)
	if !found || !strings.HasPrefix(root[strings.LastIndex(root, ".")+1:],
		"__v7_closure_erased_") || len(call.Args) != len(variant.PayloadTypes) {
		return 0, false
	}
	caseName, payload, split := strings.Cut(path, ".")
	index, err := strconv.Atoi(payload)
	if !split || err != nil || caseName != variant.Name || index < 0 ||
		index >= len(call.Args) || index >= len(variant.PayloadSlots) ||
		variant.PayloadSlots[index] != 2 ||
		!canonicalOwnedAllocationStorageType(variant.PayloadTypes[index]) {
		return 0, false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(root, l.types)
	for _, leaf := range leaves {
		if supported && leaf.Path == path && leaf.TypeName == variant.PayloadTypes[index] {
			return l.aggregateLeafOwnerTokenV1(call.Args[index], "")
		}
	}
	return 0, false
}
