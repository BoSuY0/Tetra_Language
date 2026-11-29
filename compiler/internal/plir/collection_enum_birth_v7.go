package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const collectionEnumBirthNoteV7 = "collection enum guarded birth v7:"

func CollectionEnumBirthV7(op Operation) bool {
	return collectionEnumBirthMarkedV7(&op)
}

// collectionEnumBirthMarkedV7 is CollectionEnumBirthV7 for an operation read
// in place.
func collectionEnumBirthMarkedV7(op *Operation) bool {
	return op.Kind == OpAssign && strings.HasPrefix(op.Note, collectionEnumBirthNoteV7)
}

func collectionEnumBirthAssignProofV7(
	fn Function, op Operation, bindings map[string]releasecontract.ReleaseBindingV1,
) bool {
	if op.CollectionEnumBirthV8 != nil {
		return collectionEnumBirthContinuityV8(fn, op, bindings)
	}
	if !fn.ExplicitMemoryRuntimeV2 || !CollectionEnumBirthV7(op) || len(op.Outputs) != 1 ||
		op.Outputs[0] == "" || strings.Contains(op.Outputs[0], ".") {
		return false
	}
	ordinal, err := strconv.Atoi(strings.TrimPrefix(op.Note, collectionEnumBirthNoteV7))
	if err != nil || ordinal < 0 || ordinal > 63 {
		return false
	}
	var target releasecontract.ReleaseBindingV1
	sources := map[string]releasecontract.ReleaseBindingV1{}
	for _, use := range op.ReleaseUses {
		binding := bindings[use.BindingID]
		switch use.Role {
		case ReleaseUseProduce:
			if target.ID != "" {
				return false
			}
			target = binding
		case ReleaseUseTransfer:
			kind, value, typed := strings.Cut(binding.ValueID, ":")
			prefix := op.Outputs[0] + "."
			if binding.ID == "" || !typed || kind != "local" && kind != "alloc_intent" ||
				!strings.HasPrefix(value, prefix) ||
				len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" ||
				len(binding.DropFlags) != 0 {
				return false
			}
			path := strings.TrimPrefix(value, prefix)
			if _, duplicate := sources[path]; duplicate {
				return false
			}
			sources[path] = binding
		default:
			return false
		}
	}
	if target.ID == "" || target.ValueID != valueID(ValueLocal, op.Outputs[0]) ||
		target.BirthID != op.ID+":output:0" || len(target.Tokens) == 0 || len(target.DropFlags) != 0 {
		return false
	}
	for _, token := range target.Tokens {
		if token.LeafPath == "" {
			return false
		}
		if source, active := sources[token.LeafPath]; active {
			if source.Tokens[0].Allocation != token.Allocation ||
				!releaseOperationValuesContain(source.ValueID, op.Inputs) {
				return false
			}
			delete(sources, token.LeafPath)
		} else if token.Allocation != (releasecontract.ReleaseAllocationRefV1{
			Kind: releasecontract.ReleaseAllocationInherited,
		}) {
			return false
		}
	}
	return len(sources) == 0
}

func verifyCollectionEnumBirthSitesV7(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	bindings := map[string]releasecontract.ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for position := range fn.Ops {
		if !collectionEnumBirthMarkedV7(&fn.Ops[position]) {
			continue
		}
		op := fn.Ops[position]
		if !collectionEnumBirthAssignProofV7(fn, op, bindings) {
			return fmt.Errorf("plir verifier: %s enum birth lacks exact token continuity at %s",
				fn.Name, op.ID)
		}
		var root releasecontract.ReleaseBindingV1
		sources := map[string]releasecontract.ReleaseBindingV1{}
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				root = bindings[use.BindingID]
			} else {
				source := bindings[use.BindingID]
				_, value, _ := strings.Cut(source.ValueID, ":")
				sources[strings.TrimPrefix(value, op.Outputs[0]+".")] = source
			}
		}
		if op.CollectionEnumBirthV8 != nil {
			sources = map[string]releasecontract.ReleaseBindingV1{}
			for _, payload := range op.CollectionEnumBirthV8.Payloads {
				sources[payload.LeafPath] = bindings[payload.BindingID]
			}
		}
		descriptor := descriptors[root.DescriptorID]
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
			return fmt.Errorf("plir verifier: enum collection birth is not a guarded enum")
		}
		ordinal, _ := strconv.Atoi(strings.TrimPrefix(op.Note, collectionEnumBirthNoteV7))
		if op.CollectionEnumBirthV8 != nil && op.CollectionEnumBirthV8.ActiveLeavesV12 != nil {
			if err := verifyCollectionEnumNestedBirthV12(
				fn, op, root, sources, descriptors,
			); err != nil {
				return err
			}
			continue
		}
		leaves := map[string]bool{}
		var walk func(string, string, int32) error
		walk = func(id, path string, guard int32) error {
			current := descriptors[id]
			if current.Action.Kind == releasecontract.ReleaseActionChildren {
				for _, child := range current.Children {
					nested := guard
					for _, condition := range child.Guards {
						if condition.Kind != releasecontract.ReleaseGuardEnumTagEq || nested >= 0 ||
							condition.ExpectedOrdinal == nil {
							return fmt.Errorf("unsupported enum birth guard")
						}
						nested = *condition.ExpectedOrdinal
					}
					name := child.Path
					if path != "" {
						name = path + "." + name
					}
					if err := walk(child.DescriptorID, name, nested); err != nil {
						return err
					}
				}
				return nil
			}
			if current.Action.Kind != releasecontract.ReleaseActionAllocation {
				return fmt.Errorf("enum collection birth leaf lacks flat allocation authority")
			}
			if guard < 0 {
				return fmt.Errorf("enum birth leaf lacks its root guard")
			}
			leaves[path] = true
			source, active := sources[path]
			if active != (guard == int32(ordinal)) || active && source.DescriptorID != id {
				return fmt.Errorf("enum birth payload differs from its case guard")
			}
			return nil
		}
		if err := walk(root.DescriptorID, "", -1); err != nil {
			return err
		}
		if len(leaves) != len(root.Tokens) {
			return fmt.Errorf("enum birth omits an owned case")
		}
		for _, token := range root.Tokens {
			if !leaves[strings.ReplaceAll(token.LeafPath, "/", ".")] {
				return fmt.Errorf("enum birth token has no guarded leaf")
			}
		}
	}
	return nil
}

func (b *builder) collectionEnumPutSourceV7(name string, body []frontend.Stmt) bool {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.AssignStmt:
			index, indexed := stmt.Target.(*frontend.IndexExpr)
			if indexed && exprPath(stmt.Value) == name {
				_, layout, found := b.collectionIndexLayoutV1(index)
				if found && layout.EnumV7 != nil {
					return true
				}
			}
		case *frontend.WhileStmt:
			if b.collectionEnumPutSourceV7(name, stmt.Body) {
				return true
			}
		case *frontend.IfStmt:
			if b.collectionEnumPutSourceV7(name, stmt.Then) ||
				b.collectionEnumPutSourceV7(name, stmt.Else) {
				return true
			}
		}
	}
	return false
}

func (b *builder) walkCollectionEnumLocalV7(stmt *frontend.LetStmt) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.releaseLifecycleQuarantinedV1() {
		return false
	}
	info := b.types[b.typeNameForValuePath(stmt.Name)]
	if info == nil || info.CollectionValue == nil || info.CollectionValue.EnumV7 == nil ||
		len(info.CollectionValue.EnumV7.Cases) == 0 ||
		(!b.collectionEnumPutSourceV7(stmt.Name, b.fn.Decl.Body) &&
			!semantics.HeapEnumFrameRootV10c(b.fn, stmt.Name, b.types)) {
		return false
	}
	layout := info.CollectionValue
	if b.collectionLeaflessClosureLayoutV15(info.Name, layout) {
		return false // A leafless closure value has no claim to transfer.
	}
	if _, take := stmt.Value.(*frontend.IndexExpr); take {
		return false
	}
	if _, move := stmt.Value.(*frontend.IdentExpr); move &&
		semantics.HeapEnumFrameRootV10c(b.fn, stmt.Name, b.types) {
		return false // The ordinary assignment transfers the existing whole claim.
	}
	id, err := semantics.CollectionEnumReleaseDescriptorV7(layout, b.types,
		releaseDescriptorsInPool(b.releasePool))
	if err != nil {
		b.setReleaseError("plir: enum collection local descriptor: %v", err)
		return true
	}
	var variant semantics.EnumCaseInfo
	var found bool
	switch value := stmt.Value.(type) {
	case *frontend.CallExpr:
		_, variant, found = plirEnumCaseConstructor(value, b.types)
	case *frontend.FieldAccessExpr:
		variant, found = info.CaseMap[value.Field]
	}
	if !found {
		// A checked owned producer uses the ordinary authenticated result
		// binding. This case-birth construction grants it no extra authority.
		if call, direct := stmt.Value.(*frontend.CallExpr); direct {
			sig, known := b.funcs[call.Name]
			if known && sig.ReturnReleaseDescriptor != nil && !sig.Async && sig.ThrowsType == "" &&
				sig.ReturnOwnership != "borrow" && sig.ReturnType == info.Name &&
				sig.ReturnReleaseDescriptor.DescriptorID == id {
				return false
			}
		}
		b.setReleaseError("plir: enum collection local has no checked case birth or owned producer")
		return true
	}
	// Separate the payload generation from the final sum storage. A later
	// read of the sum must not name an already-transferred payload generation.
	temporary := fmt.Sprintf("%s$overwrite%d", stmt.Name, b.opSeq)
	b.walkCollectionEnumPayloadsV8(stmt.Value, temporary, variant)
	var uses []ReleaseUseV1
	var inputs []string
	fact := &CollectionEnumBirthV8{}
	activeLeavesV12, nestedGuardsV12 := b.collectionEnumActiveLeavesV12(stmt, info, fact)
	if b.releaseErr != nil {
		return true
	}
	allocations := map[string]releasecontract.ReleaseAllocationRefV1{}
	for _, leaf := range layout.EnumV7.Leaves {
		active := leaf.Ordinal == variant.Ordinal
		if nestedGuardsV12 {
			active = activeLeavesV12[leaf.Path]
		}
		if !active {
			continue
		}
		path := temporary + "." + leaf.Path
		payload, live := b.releaseBindingForValue(path)
		leafID, err := semantics.OwnedAllocationDescriptorIDV1(leaf.TypeName)
		if !live || err != nil || payload.DescriptorID != leafID || len(payload.Tokens) != 1 {
			b.setReleaseError("plir: enum collection case lacks exact payload claim at %s", path)
			return true
		}
		use, live := b.terminalReleaseUseForValue(path, ReleaseUseTransfer, leafID)
		if !live {
			return true
		}
		uses, inputs = append(uses, use), append(inputs, payload.ValueID)
		fact.Payloads = append(fact.Payloads, CollectionEnumPayloadV8{
			LeafPath: leaf.Path, BindingID: payload.ID,
		})
		allocations[leaf.Path] = payload.Tokens[0].Allocation
	}
	if len(inputs) == 0 {
		inputs = []string{info.Name + "." + variant.Name}
	}
	op := b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At), Inputs: inputs,
		Outputs: []string{stmt.Name}, ReleaseUses: uses,
		Note:                  fmt.Sprintf("%s%d", collectionEnumBirthNoteV7, variant.Ordinal),
		CollectionEnumBirthV8: fact,
	})
	opIndex := len(b.ops) - 1
	birth := op.ID + ":output:0"
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: valueID(ValueLocal, stmt.Name), BirthID: birth, TypeName: info.Name, DescriptorID: id,
		Tokens: releaseInheritedTokenBindings(b.releasePool, id, birth),
	}
	for i := range binding.Tokens {
		path := strings.ReplaceAll(binding.Tokens[i].LeafPath, "/", ".")
		if allocation, active := allocations[path]; active {
			binding.Tokens[i].Allocation = allocation
		}
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, stmt.Name, op)
	}
	if err == nil {
		err = b.registerReleaseBinding(final, stmt.Name)
	}
	if err != nil {
		b.setReleaseError("plir: enum collection root claim: %v", err)
		return true
	}
	b.appendReleaseBirth(stmt.Name, final.ID)
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: id,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, id),
	})
	return true
}
