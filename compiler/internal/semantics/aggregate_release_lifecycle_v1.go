package semantics

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

// A final fallthrough state omits returning arms. Preserve their outgoing
// authority alternatives in the same authenticated per-leaf summary.
func mergeInoutReleaseExitsV1(
	left, right map[int]ReturnResourceSummary,
) map[int]ReturnResourceSummary {
	out := cloneInoutSliceOwnerSummary(left)
	for index, summary := range right {
		if out[index] == nil {
			out[index] = ReturnResourceSummary{}
		}
		for path, sources := range summary {
			for _, source := range sources {
				found := false
				for _, prior := range out[index][path] {
					found = found || prior == source
				}
				if !found {
					out[index][path] = append(out[index][path], source)
				}
			}
			sort.Slice(out[index][path], func(i, j int) bool {
				a, b := out[index][path][i], out[index][path][j]
				return a.ParamIndex < b.ParamIndex ||
					a.ParamIndex == b.ParamIndex && a.ParamPath < b.ParamPath
			})
		}
	}
	return out
}

func (state *regionState) recordInoutReleaseWriteV1(path string, types map[string]*TypeInfo) {
	if !state.canonicalAggregateReleaseV1 || path == "" {
		return
	}
	summary := inoutSliceOwnerSummaryForState(state.inoutReleaseParams, types, state)
	for index, leaves := range summary {
		root := state.inoutReleaseParams[index].Name
		for leaf := range leaves {
			full := joinResourcePath(root, leaf)
			if full != path && !strings.HasPrefix(full, path+".") {
				delete(leaves, leaf)
			}
		}
	}
	state.inoutReleaseWrites = mergeInoutReleaseExitsV1(state.inoutReleaseWrites, summary)
}

// A forwarded inout argument inherits the callee's owned writeback. The
// callee's fresh or consumed claim leaves this frame through the same leaf,
// so the caller's summary records it as a fresh claim of its own.
func (state *regionState) recordForwardedInoutReleaseV1(dst string, sig FuncSig, index int) {
	if !state.canonicalAggregateReleaseV1 || !InoutOwnedReleaseWritebackV1(sig, index) {
		return
	}
	for caller, param := range state.inoutReleaseParams {
		if param.Ownership != "inout" ||
			dst != param.Name && !strings.HasPrefix(dst, param.Name+".") {
			continue
		}
		prefix := strings.TrimPrefix(strings.TrimPrefix(dst, param.Name), ".")
		for leaf, sources := range sig.InoutSliceOwnerSummary[index] {
			fresh := false
			for _, source := range sources {
				fresh = fresh || source.ParamIndex != index || source.ParamPath != leaf
			}
			if !fresh {
				continue
			}
			write := ReturnResourceSummary{
				joinResourcePath(prefix, leaf): {{ParamIndex: regionNone}},
			}
			state.inoutReleaseWrites = mergeInoutReleaseExitsV1(
				state.inoutReleaseWrites, map[int]ReturnResourceSummary{caller: write},
			)
		}
	}
}

func (state *regionState) refineInoutReleaseSummaryV1(summary map[int]ReturnResourceSummary) {
	for index, leaves := range state.inoutReleaseWrites {
		for path, writes := range leaves {
			owned, unknown := false, false
			for _, source := range writes {
				consumed := source.ParamIndex >= 0 && source.ParamIndex < len(state.inoutReleaseParams) &&
					state.inoutReleaseParams[source.ParamIndex].Ownership == "consume"
				owned = owned || source.ParamIndex == regionNone || consumed
				unknown = unknown || source.ParamIndex == regionUnknown
			}
			if !owned || unknown {
				continue
			}
			// Include the unchanged incoming claim. A branch join can erase
			// region provenance, but cannot add a source absent from every write.
			incoming := map[int]ReturnResourceSummary{
				index: {path: {{ParamIndex: index, ParamPath: path}}},
			}
			joined := mergeInoutReleaseExitsV1(incoming,
				map[int]ReturnResourceSummary{index: {path: writes}})
			summary[index][path] = joined[index][path]
		}
	}
}

// InoutOwnedReleaseWritebackV1 identifies output authority held by the callee:
// its incoming field, a fresh allocation, or a consumed argument. A borrowed
// alias from another argument cannot become an independent cleanup claim.
func InoutOwnedReleaseWritebackV1(sig FuncSig, index int) bool {
	if semanticStringAt(sig.ParamOwnership, index) != "inout" {
		return false
	}
	allocates := false
	for _, effect := range sig.Effects {
		allocates = allocates || effect == "alloc"
	}
	fresh := false
	for path, sources := range sig.InoutSliceOwnerSummary[index] {
		for _, source := range sources {
			if source.ParamIndex == SummaryParamNone {
				fresh = fresh || allocates
			} else if source.ParamIndex == index && source.ParamPath == path {
				continue
			} else if semanticStringAt(sig.ParamOwnership, source.ParamIndex) == "consume" {
				fresh = true
			} else {
				return false
			}
		}
	}
	if fresh {
		return true
	}
	if !managedBackingLocalFrame(sig) ||
		index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil ||
		sig.ParamReleaseDescriptors[index].Kind != releasecontract.DescriptorRefConcrete {
		return false
	}
	name := semanticStringAt(sig.ParamTypes, index)
	if strings.HasPrefix(name, "[]") && bareManagedBackingIdentity(sig, index) {
		return managedBackingScalar(sig.ReturnType)
	}
	path := managedBackingIdentityPath(sig, index)
	if path == "" {
		return false
	}
	if managedBackingScalar(sig.ReturnType) {
		return true
	}
	payload, optional := optionalElemName(sig.ReturnType)
	if !optional {
		return false
	}
	// Only a certified backing of this exact element type can share a
	// writeback with an optional owned result. A paired backing must also
	// carry its unchanged packed directory in a separate lane.
	field := FieldInfo{Name: path, TypeName: "[]" + payload}
	hasDescriptor := func(fields ...FieldInfo) bool {
		backing, err := deriveBackingCarrierRelease(name, fields...)
		return err == nil && backing.Root != nil &&
			backing.Root.DescriptorID == sig.ParamReleaseDescriptors[index].DescriptorID
	}
	if sig.ManagedBackingDirectory != "" {
		directory := FieldInfo{Name: sig.ManagedBackingDirectory, TypeName: "[]i32"}
		// Field declaration order controls cleanup order.
		return hasDescriptor(field, directory) || hasDescriptor(directory, field)
	}
	return hasDescriptor(field)
}

// OwnedAllocationLeafV1 names storage relative to a checked aggregate root.
type OwnedAllocationLeafV1 struct {
	Path     string
	TypeName string
	Offset   int
}

// OwnedAllocationLeavesV1 enumerates unguarded struct leaves in declaration order.
// Guarded carriers retain their existing boundary until their tag edges are proved.
func OwnedAllocationLeavesV1(
	typeName string, types map[string]*TypeInfo,
) ([]OwnedAllocationLeafV1, bool) {
	if stringAggregateContainsV7(typeName, types) {
		return ownedStringUnguardedLeavesV7(typeName, types)
	}
	var leaves []OwnedAllocationLeafV1
	active := map[string]bool{}
	var walk func(string, string, int) bool
	walk = func(name, path string, offset int) bool {
		if ownedAllocationSliceType(name) {
			leaves = append(leaves, OwnedAllocationLeafV1{path, name, offset})
			return true
		}
		if !typeContainsOwnedAllocationSlice(name, types, nil) {
			return name != "island" && !isMemoryRawReleaseType(name)
		}
		info := types[name]
		if info == nil || info.Kind != TypeStruct || active[name] {
			return false
		}
		active[name] = true
		defer delete(active, name)
		for _, field := range info.Fields {
			child := field.Name
			if path != "" {
				child = path + "." + child
			}
			if !walk(field.TypeName, child, offset+field.Offset) {
				return false
			}
		}
		return true
	}
	ok := walk(typeName, "", 0)
	return leaves, ok
}

// OwnedAllocationSumLeafV1 is a leaf that only one case of a sum value holds.
// Case is the enum case name, or "some" for an optional's value.
type OwnedAllocationSumLeafV1 struct {
	OwnedAllocationLeafV1
	Case string
}

// OwnedAllocationSumLeavesV1 enumerates the owned leaves of an enum or an
// optional whose payloads are owned slices or unguarded structs of them.
// Paths follow the release descriptor: "<case>.<index>" for an enum payload
// and "value" for an optional. A nested sum is not supported.
func OwnedAllocationSumLeavesV1(
	typeName string, types map[string]*TypeInfo,
) ([]OwnedAllocationSumLeafV1, bool) {
	return ownedAllocationSumLeavesV1(typeName, types)
}

// OwnedReleaseSumLeavesV2 includes Island capabilities without assigning them
// heap allocation tokens. Each leaf retains its outer case and physical slot.
func OwnedReleaseSumLeavesV2(
	typeName string, types map[string]*TypeInfo,
) ([]OwnedAllocationSumLeafV1, bool) {
	info := types[typeName]
	if info == nil || info.Kind != TypeEnum && info.Kind != TypeOptional {
		return nil, false
	}
	guarded, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported || len(guarded) == 0 {
		return nil, false
	}
	leaves := make([]OwnedAllocationSumLeafV1, 0, len(guarded))
	for _, leaf := range guarded {
		if len(leaf.Guards) == 0 || leaf.Guards[0].Path != "" {
			return nil, false
		}
		caseName := "some"
		if info.Kind == TypeEnum {
			caseName, _, _ = strings.Cut(leaf.Path, ".")
		}
		leaves = append(leaves, OwnedAllocationSumLeafV1{
			OwnedAllocationLeafV1: leaf.OwnedAllocationLeafV1, Case: caseName,
		})
	}
	return leaves, true
}

func ownedAllocationSumLeavesV1(
	typeName string, types map[string]*TypeInfo,
) ([]OwnedAllocationSumLeafV1, bool) {
	if stringAggregateContainsV7(typeName, types) {
		return ownedStringSumLeavesV7(typeName, types)
	}
	contains := func(name string) bool {
		return typeContainsOwnedAllocationSlice(name, types, nil)
	}
	info := types[typeName]
	if info == nil || !contains(typeName) {
		return nil, false
	}
	var leaves []OwnedAllocationSumLeafV1
	add := func(caseName, path, payload string, offset int) bool {
		if ownedAllocationSliceType(payload) {
			leaves = append(leaves, OwnedAllocationSumLeafV1{
				OwnedAllocationLeafV1{path, payload, offset}, caseName,
			})
			return true
		}
		if !contains(payload) {
			return payload != "island" && !isMemoryRawReleaseType(payload)
		}
		if payloadInfo := types[payload]; payloadInfo == nil || payloadInfo.Kind != TypeStruct {
			return false
		}
		nested, ok := OwnedAllocationLeavesV1(payload, types)
		for _, leaf := range nested {
			leaves = append(leaves, OwnedAllocationSumLeafV1{
				OwnedAllocationLeafV1{path + "." + leaf.Path, leaf.TypeName, offset + leaf.Offset},
				caseName,
			})
		}
		return ok
	}
	switch info.Kind {
	case TypeEnum:
		for _, variant := range info.EnumCases {
			offset := 1
			for i, payload := range variant.PayloadTypes {
				if i >= len(variant.PayloadSlots) ||
					!add(variant.Name, fmt.Sprintf("%s.%d", variant.Name, i), payload, offset) {
					return nil, false
				}
				offset += variant.PayloadSlots[i]
			}
		}
	case TypeOptional:
		if !add("some", "value", info.ElemType, 0) {
			return nil, false
		}
	default:
		return nil, false
	}
	return leaves, true
}

// ownedSumPayloadV1 is one payload of a built sum value that holds owned
// leaves, with the expression that supplies it.
type ownedSumPayloadV1 struct {
	path, typeName string
	value          frontend.Expr
}

// ownedAllocationSumPayloadsV1 lists the payloads with owned leaves that the
// sum value expr builds. An enum case constructor builds its case's payloads,
// an optional built from a value of its element type builds its value, and
// none builds nothing. Any other expression, such as a call returning the
// sum, is not statically known.
func ownedAllocationSumPayloadsV1(
	typeName string, valueType string, expr frontend.Expr, types map[string]*TypeInfo,
) ([]ownedSumPayloadV1, bool) {
	if _, ok := OwnedReleaseSumLeavesV2(typeName, types); !ok {
		return nil, false
	}
	info := types[typeName]
	var payloads []ownedSumPayloadV1
	add := func(path, payloadType string, value frontend.Expr) {
		if typeContainsOwnedAllocationSlice(payloadType, types, nil) {
			payloads = append(payloads, ownedSumPayloadV1{path, payloadType, value})
		}
	}
	if info.Kind == TypeOptional {
		if _, none := expr.(*frontend.NoneLitExpr); none {
			return nil, true
		}
		if valueType != info.ElemType {
			return nil, false
		}
		add("value", info.ElemType, expr)
		return payloads, true
	}
	if access, ok := expr.(*frontend.FieldAccessExpr); ok && access.EnumType == typeName {
		return nil, true
	}
	call, isCall := expr.(*frontend.CallExpr)
	caseInfo, found := enumCaseForConstructorV1(call, info)
	if !isCall || !found || len(call.Args) != len(caseInfo.PayloadTypes) {
		return nil, false
	}
	for i, payloadType := range caseInfo.PayloadTypes {
		add(fmt.Sprintf("%s.%d", caseInfo.Name, i), payloadType, call.Args[i])
	}
	return payloads, true
}

// enumCaseForConstructorV1 resolves a checked enum case constructor call of
// the enum info describes.
func enumCaseForConstructorV1(call *frontend.CallExpr, info *TypeInfo) (EnumCaseInfo, bool) {
	if call == nil || info == nil || info.Kind != TypeEnum || call.ResolvedType != info.Name {
		return EnumCaseInfo{}, false
	}
	name := call.Name
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		name = name[dot+1:]
	}
	caseInfo, ok := info.CaseMap[name]
	return caseInfo, ok
}

func semanticAggregateOwnershipTreeV1(
	name string, types map[string]*TypeInfo, active map[string]bool,
	includeIslands bool,
) (releasederive.OwnershipTree, error) {
	if tree, stringLeaf := ownedStringOwnershipTreeV7(name, types); stringLeaf {
		return tree, nil
	}
	if includeIslands && name == "island" {
		return releasederive.OwnershipTree{
			Kind: releasederive.NodeOwnedIsland, ShapeKey: "core.Island.v1", EarlyReleaseSafe: true,
		}, nil
	}
	if ownedAllocationSliceType(name) || includeIslands && ownedCollectionReleaseV7(name, types) {
		return semanticOwnedAllocationReleaseTreeV1(name), nil
	}
	if !typeContainsOwnedAllocationSlice(name, types, nil) &&
		(!includeIslands || !typeContainsIslandReleaseV2(name, types, nil)) {
		return releasederive.OwnershipTree{Kind: releasederive.NodeNoCleanup}, nil
	}
	info := types[name]
	if info == nil || active[name] {
		return releasederive.OwnershipTree{}, fmt.Errorf("cyclic owned aggregate %q", name)
	}
	active[name] = true
	defer delete(active, name)
	tree := releasederive.OwnershipTree{
		ShapeKey: semanticOwnedAggregateReleaseShapeV1(name), EarlyReleaseSafe: true,
	}
	add := func(path, child string, guards []releasecontract.ReleaseGuardV1) error {
		node, err := semanticAggregateOwnershipTreeV1(child, types, active, includeIslands)
		if err != nil {
			return err
		}
		tree.Children = append(tree.Children, releasederive.OwnershipChild{
			Path: path, Tree: node, Guards: guards,
		})
		return nil
	}
	switch info.Kind {
	case TypeStruct:
		tree.Kind = releasederive.NodeStruct
		for _, field := range info.Fields {
			if err := add(field.Name, field.TypeName, nil); err != nil {
				return tree, err
			}
		}
	case TypeOptional:
		tree.Kind = releasederive.NodeOptional
		err := add("value", info.ElemType, []releasecontract.ReleaseGuardV1{{
			ID: name + ".present", Kind: releasecontract.ReleaseGuardOptionalPresent,
			ValuePath: "value",
		}})
		return tree, err
	case TypeArray:
		tree.Kind = releasederive.NodeArray
		tree.ArrayLength = uint32(info.ArrayLen)
		err := add("element", info.ElemType, nil)
		return tree, err
	case TypeEnum:
		tree.Kind = releasederive.NodeEnum
		for _, variant := range info.EnumCases {
			if len(variant.PayloadTypes) == 0 {
				tree.Children = append(tree.Children, releasederive.OwnershipChild{
					Path: variant.Name,
					Tree: releasederive.OwnershipTree{Kind: releasederive.NodeNoCleanup},
				})
			}
			for i, payload := range variant.PayloadTypes {
				ordinal := variant.Ordinal
				err := add(fmt.Sprintf("%s.%d", variant.Name, i), payload,
					[]releasecontract.ReleaseGuardV1{{
						ID: name + "." + variant.Name, Kind: releasecontract.ReleaseGuardEnumTagEq,
						ValuePath: "tag", ExpectedOrdinal: &ordinal,
					}})
				if err != nil {
					return tree, err
				}
			}
		}
	default:
		return tree, fmt.Errorf("unsupported owned aggregate %q", name)
	}
	return tree, nil
}

func semanticOwnedAggregateReleaseShapeV1(name string) string {
	return "tetra.owned-aggregate." + name + ".v1"
}

func deriveSemanticAggregateDescriptorsV1(
	types map[string]*TypeInfo,
	includeIslands bool,
) (map[string]*releasecontract.ReleaseDescriptorRefV1,
	[]releasecontract.ReleaseDescriptorV1, error) {
	roots := map[string]*releasecontract.ReleaseDescriptorRefV1{}
	var descriptors []releasecontract.ReleaseDescriptorV1
	var names []string
	for name := range types {
		if ownedStringLeafV7(name, types) {
			continue // The existing scalar String derivation owns this root.
		}
		if !ownedAllocationSliceType(name) && name != "island" &&
			(typeContainsOwnedAllocationSlice(name, types, nil) ||
				includeIslands && typeContainsIslandReleaseV2(name, types, nil)) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		tree, err := semanticAggregateOwnershipTreeV1(name, types, map[string]bool{}, includeIslands)
		if err != nil {
			return nil, nil, err
		}
		derived, err := releasederive.DeriveReleaseDescriptorV1(tree)
		if err != nil {
			return nil, nil, err
		}
		roots[name] = derived.Root
		descriptors = append(descriptors, derived.Pool.Descriptors...)
	}
	return roots, descriptors, nil
}

func aggregateParamCarriesReturnAuthorityV1(sig FuncSig, index int) bool {
	for _, param := range sig.ReturnRegionSummary {
		if param == index {
			return true
		}
	}
	for _, summary := range []ReturnResourceSummary{
		sig.ReturnOwnerSummary, sig.ReturnResourceSummary,
	} {
		for _, sources := range summary {
			for _, source := range sources {
				if source.ParamIndex == index {
					return true
				}
			}
		}
	}
	return false
}

// OwnedAllocationReturnSourceV1 resolves an existing semantic provenance
// summary to an exact leaf. It never assigns an arbitrary sibling field.
func OwnedAllocationReturnSourceV1(
	sig FuncSig, leaf OwnedAllocationLeafV1, types map[string]*TypeInfo,
) (ResourceProvenance, bool) {
	for _, summary := range []ReturnResourceSummary{
		sig.ReturnOwnerSummary, sig.ReturnResourceSummary,
	} {
		if sources := summary[leaf.Path]; len(sources) == 1 && sources[0].ParamIndex >= 0 {
			return sources[0], true
		}
	}
	index, found := sig.ReturnRegionSummary[leaf.Path]
	if !found || index < 0 || index >= len(sig.ParamTypes) {
		return ResourceProvenance{}, false
	}
	candidates, supported := OwnedAllocationLeavesV1(sig.ParamTypes[index], types)
	if !supported {
		return ResourceProvenance{}, false
	}
	var matching []OwnedAllocationLeafV1
	for _, candidate := range candidates {
		if candidate.TypeName == leaf.TypeName &&
			(candidate.Path == "" || candidate.Path == leaf.Path ||
				strings.HasSuffix(leaf.Path, "."+candidate.Path)) {
			matching = append(matching, candidate)
		}
	}
	if len(matching) != 1 {
		return ResourceProvenance{}, false
	}
	return ResourceProvenance{ParamIndex: index, ParamPath: matching[0].Path}, true
}

// A producer may mint a new claim only when the result cannot still belong
// to a non-consuming caller argument. A union of argument provenances needs
// a path-sensitive alias contract before it can be adopted safely.
func OwnedAllocationReturnMayAliasV1(
	sig FuncSig, leaf OwnedAllocationLeafV1, types map[string]*TypeInfo,
) bool {
	// Interfaces omit the local regionNone entries. An authenticated owned
	// result with no parameter provenance is a fresh result across that boundary.
	if !sig.ReleaseContractLocal && sig.ReturnReleaseDescriptor != nil &&
		sig.ReturnRegionParam < 0 && sig.ReturnResourceParam < 0 &&
		len(sig.ReturnRegionSummary) == 0 && len(sig.ReturnResourceSummary) == 0 &&
		len(sig.ReturnOwnerSummary) == 0 {
		return false
	}
	if OwnedStringProvenFreshReturnV16(sig, leaf) {
		return false
	}
	if source, exact := OwnedAllocationReturnSourceV1(sig, leaf, types); exact {
		return semanticStringAt(sig.ParamOwnership, source.ParamIndex) != "consume"
	}
	if region, found := sig.ReturnRegionSummary[leaf.Path]; found && region == regionNone {
		return false
	}
	for index, name := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if ownership == "consume" || ownership == "borrow" {
			continue
		}
		leaves, _ := OwnedAllocationLeavesV1(name, types)
		for _, candidate := range leaves {
			if candidate.TypeName == leaf.TypeName {
				return true
			}
		}
	}
	return false
}
