package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const (
	globalOwnedImageStringInputV12      = "image String literal"
	globalOwnedImageStringNoteV12       = "global owned image String inactive root v12"
	globalOwnedImageStringRebindNoteV12 = "global owned image String inactive rebind v12"
	globalOwnedRootPrefixV12            = "__tetra_global_root_v7_"
)

// An image String has a real pointer and length, but no allocator authority.
// Give the private process-root local one canonical binding whose physical
// token starts at zero. Image-literal replacement creates another inactive
// binding after it consumes the old one. A zero token skips physical release.
func (b *builder) walkGlobalOwnedImageStringLetV12(stmt *frontend.LetStmt) bool {
	if b == nil || stmt == nil || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || !b.fn.GlobalOwnedRootsV10[stmt.Name] ||
		!strings.HasPrefix(stmt.Name, globalOwnedRootPrefixV12) ||
		b.typeNameForValuePath(stmt.Name) != "str" {
		return false
	}
	if _, image := stmt.Value.(*frontend.StringLitExpr); !image {
		return false
	}
	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		b.setReleaseError("plir: global image String descriptor: %v", err)
		return true
	}
	descriptor, found := releaseDescriptorsInPool(b.releasePool)[descriptorID]
	if !found || descriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
		!descriptor.EarlyReleaseSafe || len(descriptor.Children) != 0 ||
		len(descriptor.Guards) != 0 {
		b.setReleaseError("plir: global image String lacks its exact allocation descriptor")
		return true
	}

	index := len(b.ops)
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At),
		Inputs: []string{globalOwnedImageStringInputV12}, Outputs: []string{stmt.Name},
		Note: globalOwnedImageStringNoteV12,
	})
	if !b.produceGlobalOwnedImageStringV12(index, stmt.Name, descriptorID) {
		return true
	}
	b.rememberLocalProofMetadata(stmt.Name, stmt.Value)
	b.rememberAliasMetadata(stmt.Name, stmt.Value)
	b.refreshOwnedStringStorageViewsV7(stmt.Name)
	b.defineGuardedViewLocalV3(stmt.Name, "let", sourceString(stmt.At), 0)
	return true
}

func (b *builder) produceGlobalOwnedImageStringV12(
	index int, root, descriptorID string,
) bool {
	if b == nil || index < 0 || index >= len(b.ops) || root == "" || descriptorID == "" {
		return false
	}
	op := b.ops[index]
	birth := op.ID + ":output:0"
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: valueID(ValueLocal, root), BirthID: birth,
		TypeName: "str", DescriptorID: descriptorID,
		Tokens: releaseInheritedTokenBindings(
			b.releasePool, descriptorID, "owner-token:"+birth,
		),
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, root, op)
	}
	if err == nil {
		err = b.registerReleaseBinding(final, root)
	}
	if err != nil {
		b.setReleaseError("plir: global image String root: %v", err)
		return false
	}
	if len(final.Tokens) != 1 || final.Tokens[0].LeafPath != "" ||
		final.Tokens[0].TokenOrdinal != 0 || len(final.DropFlags) != 0 {
		b.setReleaseError("plir: global image String root needs one unguarded token")
		return false
	}
	b.appendReleaseBirth(root, final.ID)
	b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: descriptorID,
	})
	return true
}

func (b *builder) hasGlobalOwnedImageStringRootV12(root string) bool {
	if b == nil || root == "" {
		return false
	}
	births := b.releaseBirthByOwner[root]
	if len(births) == 0 {
		return false
	}
	first, found := b.releaseBindingByID[births[0]]
	if !found {
		return false
	}
	for _, op := range b.ops {
		markedRoot, marked := GlobalOwnedImageStringOperationV12(op)
		if marked && op.Note == globalOwnedImageStringNoteV12 && markedRoot == root &&
			first.BirthID == op.ID+":output:0" {
			return true
		}
	}
	return false
}

func (b *builder) walkGlobalOwnedImageStringReplacementV12(
	stmt *frontend.AssignStmt,
) bool {
	if b == nil || stmt == nil || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	target, direct := stmt.Target.(*frontend.IdentExpr)
	_, image := stmt.Value.(*frontend.StringLitExpr)
	if !direct || !image || !b.fn.GlobalOwnedRootsV10[target.Name] ||
		!strings.HasPrefix(target.Name, globalOwnedRootPrefixV12) ||
		b.typeNameForValuePath(target.Name) != "str" ||
		!b.hasGlobalOwnedImageStringRootV12(target.Name) {
		return false
	}
	old, live := b.releaseBindingForValue(target.Name)
	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil || !live || old.TypeName != "str" || old.DescriptorID != descriptorID {
		b.setReleaseError("plir: global image String replacement lacks its incoming root")
		return true
	}
	drop, found := b.terminalReleaseUseForValue(
		target.Name, ReleaseUseDrop, descriptorID,
	)
	if !found {
		b.setReleaseError("plir: global image String replacement lost its old release")
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	index := len(b.ops)
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At),
		Inputs: []string{globalOwnedImageStringInputV12}, Outputs: []string{target.Name},
		Note: globalOwnedImageStringRebindNoteV12,
	})
	if !b.produceGlobalOwnedImageStringV12(index, target.Name, descriptorID) {
		return true
	}
	b.rememberLocalProofMetadata(target.Name, stmt.Value)
	b.rememberAliasMetadata(target.Name, stmt.Value)
	b.refreshOwnedStringStorageViewsV7(target.Name)
	b.invalidateActiveProofForLocal(target.Name)
	return true
}

// GlobalOwnedImageStringOperationV12 identifies the structural PLIR marker.
// Source-backed lowering supplies the separate checked global-root proof.
func GlobalOwnedImageStringOperationV12(op Operation) (string, bool) {
	return globalOwnedImageStringRootV12(&op)
}

// globalOwnedImageStringRootV12 is GlobalOwnedImageStringOperationV12 for an
// operation read in place.
func globalOwnedImageStringRootV12(op *Operation) (string, bool) {
	if op.Kind != OpAssign ||
		(op.Note != globalOwnedImageStringNoteV12 &&
			op.Note != globalOwnedImageStringRebindNoteV12) ||
		len(op.Inputs) != 1 || op.Inputs[0] != globalOwnedImageStringInputV12 ||
		len(op.Outputs) != 1 ||
		!strings.HasPrefix(op.Outputs[0], globalOwnedRootPrefixV12) {
		return "", false
	}
	return op.Outputs[0], true
}

// GlobalOwnedImageStringReplacementV12 distinguishes an inactive successor
// birth from the compiler-created entry birth.
func GlobalOwnedImageStringReplacementV12(op Operation) bool {
	_, marked := GlobalOwnedImageStringOperationV12(op)
	return marked && op.Note == globalOwnedImageStringRebindNoteV12
}

func globalOwnedImageStringAssignProofV12(
	fn Function, op Operation, bindings map[string]releasecontract.ReleaseBindingV1,
) bool {
	root, marked := GlobalOwnedImageStringOperationV12(op)
	if !marked || !fn.ExplicitMemoryRuntimeV2 || op.Source == "" {
		return false
	}
	var use ReleaseUseV1
	if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseProduce {
		return false
	}
	use = op.ReleaseUses[0]
	binding, found := bindings[use.BindingID]
	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1("str")
	return err == nil && found && use.DescriptorID == descriptorID &&
		len(use.GuardIDs) == 0 && binding.ID == use.BindingID &&
		binding.FunctionID == fn.Name && binding.ValueID == valueID(ValueLocal, root) &&
		binding.BirthID == op.ID+":output:0" && binding.TypeName == "str" &&
		binding.DescriptorID == descriptorID && len(binding.Tokens) == 1 &&
		binding.Tokens[0].LeafPath == "" && binding.Tokens[0].TokenOrdinal == 0 &&
		binding.Tokens[0].Allocation == (releasecontract.ReleaseAllocationRefV1{
			Kind: releasecontract.ReleaseAllocationInherited,
		}) && len(binding.DropFlags) == 0
}

// ops and bindings index fn.Ops and fn.ReleaseBindings by ID; the release
// contract verifier builds both once per function and shares them.
func verifyGlobalOwnedImageStringSitesV12(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	ops operationIndex,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	var replacements map[string]Operation
	for position := range fn.Ops {
		if _, marked := globalOwnedImageStringRootV12(&fn.Ops[position]); !marked {
			continue
		}
		op := fn.Ops[position]
		if !globalOwnedImageStringAssignProofV12(fn, op, bindings) {
			return fmt.Errorf(
				"plir verifier: %s invalid global image String root at %s", fn.Name, op.ID,
			)
		}
		binding := bindings[op.ReleaseUses[0].BindingID]
		descriptor, found := descriptors[binding.DescriptorID]
		if !found || descriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
			!descriptor.EarlyReleaseSafe || len(descriptor.Children) != 0 ||
			len(descriptor.Guards) != 0 {
			return fmt.Errorf(
				"plir verifier: %s global image String root changed its descriptor", fn.Name,
			)
		}
		if GlobalOwnedImageStringReplacementV12(op) {
			if replacements == nil {
				replacements = map[string]Operation{}
			}
			replacements[op.ID] = op
		}
	}
	if len(replacements) == 0 {
		// The checks below only look at replacements.
		return nil
	}
	locations := map[string]int{}
	for _, block := range fn.Blocks {
		for index, id := range block.Ops {
			op, replacement := replacements[id]
			if !replacement {
				continue
			}
			locations[id]++
			if index == 0 {
				return fmt.Errorf(
					"plir verifier: %s global image String replacement lacks old release",
					fn.Name,
				)
			}
			previous := ops.at(block.Ops[index-1])
			target := bindings[op.ReleaseUses[0].BindingID]
			if previous.Kind != OpRelease || previous.Source != op.Source ||
				previous.Note != "owned overwrite drops previous value after RHS evaluation" ||
				len(previous.Inputs) != 1 || len(previous.Outputs) != 0 ||
				len(previous.ReleaseUses) != 1 ||
				previous.ReleaseUses[0].Role != ReleaseUseDrop {
				return fmt.Errorf(
					"plir verifier: %s global image String replacement lacks exact old release",
					fn.Name,
				)
			}
			old, found := bindings[previous.ReleaseUses[0].BindingID]
			if !found || old.ID == target.ID || old.ValueID != target.ValueID ||
				old.TypeName != "str" || old.DescriptorID != target.DescriptorID ||
				previous.Inputs[0] != old.ValueID ||
				previous.ReleaseUses[0].DescriptorID != target.DescriptorID {
				return fmt.Errorf(
					"plir verifier: %s global image String replacement changed its old root",
					fn.Name,
				)
			}
		}
	}
	for id := range replacements {
		if locations[id] != 1 {
			return fmt.Errorf(
				"plir verifier: %s global image String replacement has no exact block site",
				fn.Name,
			)
		}
	}
	return nil
}
