package plir

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

// A constructor-built sum owns its active leaves rather than a root binding.
// A consume call must hand over those exact claims; the callee receives the
// guarded sum descriptor and the same physical leaf tokens.
func (b *builder) consumeOwnedSumArgumentLeavesV3(
	opIndex int, arg frontend.Expr, typeName, descriptorID string,
) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	root := exprPath(arg)
	if root == "" || strings.Contains(root, ".") {
		return false
	}
	if _, bound := b.releaseBindingForValue(root); bound {
		return false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(typeName, b.types)
	if !supported || len(leaves) == 0 {
		return false
	}
	liveLeaves := 0
	for _, leaf := range leaves {
		if _, live := b.releaseBindingForValue(root + "." + leaf.Path); live {
			liveLeaves++
		}
	}
	if liveLeaves == 0 {
		return false // No local birth can prove a transfer of this sum.
	}
	for _, leaf := range leaves {
		path := root + "." + leaf.Path
		binding, live := b.releaseBindingForValue(path)
		if !live {
			if b.requiredReleaseDescriptorForValue(path) != "" {
				b.setReleaseError("plir: sum consume %s has a retired leaf %s", root, leaf.Path)
				return true
			}
			continue // An inactive variant has no local allocation birth.
		}
		releasePath, exactPath := b.checkedSumReleasePathV3(descriptorID, leaf.Path)
		leafDescriptor := ""
		if exactPath {
			leafDescriptor = b.releaseDescriptorLeafIDV1(descriptorID, releasePath)
		}
		if leafDescriptor == "" || binding.DescriptorID != leafDescriptor {
			b.setReleaseError("plir: sum consume %s lacks exact descriptor for %s", root, leaf.Path)
			return true
		}
		use, live := b.terminalReleaseUseForValue(path, ReleaseUseConsume, leafDescriptor)
		if !live {
			b.setReleaseError("plir: sum consume %s lacks live leaf %s", root, leaf.Path)
			return true
		}
		b.carryConsumedAggregateFieldV1(opIndex, root, path, "", use)
		b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, use)
	}
	return true
}

// Checked paths join child names with dots. Descriptor paths instead join
// complete, escaped child segments with slashes; an enum child such as
// "held.0" is one segment. Replay that ancestry before the exact ID lookup.
func (b *builder) checkedSumReleasePathV3(rootID, checkedPath string) (string, bool) {
	if b == nil || rootID == "" || checkedPath == "" {
		return "", false
	}
	descriptors := releaseDescriptorsInPool(b.releasePool)
	active := map[string]bool{}
	result, matches := "", 0
	var walk func(string, string, string) bool
	walk = func(id, checkedBase, releaseBase string) bool {
		descriptor, found := descriptors[id]
		if !found || id == "" || descriptor.ID != id || active[id] {
			return false
		}
		active[id] = true
		defer delete(active, id)
		for _, child := range descriptor.Children {
			path := child.Path
			if checkedBase != "" {
				path = checkedBase + "." + path
			}
			if path != checkedPath && !strings.HasPrefix(checkedPath, path+".") {
				continue
			}
			if child.DescriptorID == "" || child.TypeParamIndex != nil || child.Repeat != nil {
				return false
			}
			releasePath := releasecontract.AppendReleasePathSegmentV1(releaseBase, child.Path)
			if path == checkedPath {
				matches++
				result = releasePath
			} else if !walk(child.DescriptorID, path, releasePath) {
				return false
			}
		}
		return true
	}
	if !walk(rootID, "", "") || matches != 1 {
		return "", false
	}
	return result, true
}

func (b *builder) bindCheckedSumPayloadArmV3(fact *model.OwnedSumPayloadArmV3) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || fact == nil {
		return
	}
	var names []string
	for name := range fact.BinderLeaves {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		b.bindAggregateReleaseAliasV1(name, fact.BinderLeaves[name])
		if _, bound := b.releaseBindingForValue(name); !bound {
			b.bindCheckedSingleOptionalPayloadV3(name, fact)
		}
	}
}

func (b *builder) bindCheckedSingleOptionalPayloadV3(
	name string, fact *model.OwnedSumPayloadArmV3,
) {
	source, proved := semantics.CheckedSingleOptionalPayloadConsumeV3(b.fn, b.funcs, b.types)
	if !proved || name != source.Binder || fact != b.fn.SumPayloadIfLetMovesV3[source.Branch] {
		return
	}
	binding, live := b.releaseBindingForValue(source.Root)
	if !live || binding.ValueID != valueID(ValueParam, source.Root) ||
		binding.BirthID != "entry:param:"+source.Root || binding.TypeName != source.RootType ||
		binding.DescriptorID != source.RootDescriptor || len(binding.Tokens) != 1 ||
		binding.Tokens[0].LeafPath != "value" || len(binding.DropFlags) != 0 ||
		b.releaseDescriptorLeafIDV1(binding.DescriptorID, "value") != source.LeafDescriptor {
		return
	}
	b.releaseBindingByValue[name] = binding.ID
	b.releaseLeafByValue[name] = "value"
	b.releaseExpectedByValue[name] = source.LeafDescriptor
	b.addValue(Value{
		ID: valueID(ValueView, name), Kind: ValueView, Type: source.LeafType,
		Region: "fn:" + b.fn.Name, Lifetime: Lifetime{Owner: binding.ValueID},
		Borrow: BorrowImm, Escape: EscapeNoEscape,
		Provenance: Provenance{Kind: ProvenanceStack, Root: binding.ValueID + ".value"},
	})
}

func (b *builder) attachCheckedSumPayloadReturnInputV3(
	op *Operation, input string, binding releasecontract.ReleaseBindingV1,
) {
	if b == nil || op == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return
	}
	info := b.types[binding.TypeName]
	if info == nil || info.Kind != semantics.TypeEnum && info.Kind != semantics.TypeOptional {
		return
	}
	view, found := b.values[valueID(ValueView, input)]
	if found && view.Lifetime.Owner == binding.ValueID &&
		strings.HasPrefix(view.Provenance.Root, binding.ValueID+".") {
		// This arm returns the root's one active owner, not a borrowed
		// payload view. The checker refused a partial multi-owner root.
		// Physical lowering must still prove the returned leaf token.
		op.Inputs = []string{binding.ValueID}
	}
}
