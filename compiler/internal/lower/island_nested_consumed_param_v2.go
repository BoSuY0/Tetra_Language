package lower

import (
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// canonicalGuardedParamEntryV2 is a checked layout witness, not release
// authority. The entry and call validators must still prove its physical
// discriminators and the transferred capability before lowering can use it.
type canonicalGuardedParamEntryV2 struct {
	paramIndex       int
	rootName         string
	rootType         string
	rootDescriptorID string
	leafPath         string
	leafOffset       int
	lanePath         string
	guards           []semantics.OwnedReleaseGuardV2
}

// The first guarded consumed-parameter form has no source-level access to its
// payload. It either returns a scalar or throws an enum constant from a
// separate Bool-parameter branch. The checked release plan must account for
// every leaf; the physical entry, cleanup and caller proofs run after this
// gate and may still refuse lowering.
func canonicalGuardedConsumedParamBodyV2(
	checked semantics.CheckedFunc, bindings map[string]canonicalReleaseBinding,
	types map[string]*semantics.TypeInfo,
) bool {
	if checked.Decl == nil || len(bindings) == 0 {
		return false
	}
	rootName, rootType, rootDescriptor := "", "", ""
	seen := map[string]bool{}
	for _, binding := range bindings {
		entry := binding.guardedParam
		if !binding.entry || binding.composite || entry == nil ||
			binding.binding.ID == "" || seen[binding.binding.ID] ||
			len(entry.guards) == 0 ||
			(binding.storage != canonicalReleaseStorageIsland &&
				binding.storage != canonicalReleaseStorageAllocation) {
			return false
		}
		seen[binding.binding.ID] = true
		if rootName == "" {
			rootName, rootType, rootDescriptor = entry.rootName,
				entry.rootType, entry.rootDescriptorID
		}
		if entry.rootName != rootName || entry.rootType != rootType ||
			entry.rootDescriptorID != rootDescriptor ||
			entry.rootName == "" || entry.rootDescriptorID == "" {
			return false
		}
	}
	if rootName == "" {
		return false
	}
	stmts := checked.Decl.Body
	if len(stmts) == 1 {
		if ret, ok := stmts[0].(*frontend.ReturnStmt); ok {
			_, scalar := ret.Value.(*frontend.NumberExpr)
			return scalar
		}
		return false
	}
	if len(stmts) != 2 || checked.ThrowsType == "" {
		return false
	}
	branch, ok := stmts[0].(*frontend.IfStmt)
	if !ok || len(branch.Else) != 0 || len(branch.Then) != 1 {
		return false
	}
	cond, ok := branch.Cond.(*frontend.IdentExpr)
	if !ok || cond.Name == rootName {
		return false
	}
	boolParam := false
	for _, param := range checked.Decl.Params {
		boolParam = boolParam || param.Name == cond.Name &&
			checked.Locals[param.Name].TypeName == "bool"
	}
	if !boolParam {
		return false
	}
	throw, ok := branch.Then[0].(*frontend.ThrowStmt)
	if !ok {
		return false
	}
	constant, ok := throw.Value.(*frontend.FieldAccessExpr)
	if !ok || constant.EnumType != checked.ThrowsType ||
		constant.Field == "" {
		return false
	}
	base, ok := constant.Base.(*frontend.IdentExpr)
	if !ok || base.Name != checked.ThrowsType {
		return false
	}
	throwType := types[checked.ThrowsType]
	if throwType == nil || throwType.Kind != semantics.TypeEnum {
		return false
	}
	variant, found := throwType.CaseMap[constant.Field]
	if !found || variant.Ordinal != constant.EnumOrdinal ||
		len(variant.PayloadTypes) != 0 {
		return false
	}
	ret, ok := stmts[1].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	_, scalar := ret.Value.(*frontend.NumberExpr)
	return scalar
}

// A guarded Island parameter needs the canonical entry, transfer and cleanup
// proofs. Legacy lowering has none of them. Keep that route closed even while
// the canonical entry itself is waiting for its physical proof.
func refuseNoncanonicalGuardedConsumedParamsV2(
	checked *semantics.CheckedProgram, opt Options,
) error {
	if checked == nil || opt.CanonicalReleaseLowering {
		return nil
	}
	for _, fn := range checked.Funcs {
		if fn.Decl == nil {
			continue
		}
		for _, param := range fn.Decl.Params {
			if param.Ownership != "consume" {
				continue
			}
			typeName := param.Type.Name
			if local, found := fn.Locals[param.Name]; found {
				typeName = local.TypeName
			}
			leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
				typeName, checked.Types,
			)
			if !supported {
				continue
			}
			for _, leaf := range leaves {
				if leaf.TypeName == "island" && len(leaf.Guards) != 0 {
					return canonicalReleaseUnsupported(
						fn.Name, "guarded consumed parameter requires canonical entry and cleanup proof",
					)
				}
			}
		}
	}
	return nil
}

// A direct checked call may transfer one guarded aggregate root. Its source
// argument must be one immutable named local. The physical verifier checks
// the complete slot transport after lowering, including any ABI spill.
func (l *lowerer) guardedConsumedCallTransportV2(
	call *frontend.CallExpr, sig semantics.FuncSig,
	abi *linuxX64OwnerTokenLoweringABI,
) (ir.IRGuardedConsumeTransportV2, bool, error) {
	var result ir.IRGuardedConsumeTransportV2
	if l == nil || call == nil {
		return result, false, nil
	}
	if len(sig.ParamTypes) != len(sig.ParamOwnership) ||
		len(sig.ParamTypes) != len(sig.ParamReleaseDescriptors) ||
		len(sig.ParamTypes) != len(call.Args) {
		return result, false, nil
	}
	for index, typeName := range sig.ParamTypes {
		if sig.ParamOwnership[index] != "consume" {
			continue
		}
		leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(typeName, l.types)
		if !supported {
			continue
		}
		guardedIsland := false
		for _, leaf := range leaves {
			guardedIsland = guardedIsland || leaf.TypeName == "island" && len(leaf.Guards) > 0
		}
		if !guardedIsland {
			continue
		}
		rootType := l.types[typeName]
		if result.RootDescriptor != "" || l.canonicalRelease == nil ||
			rootType == nil || rootType.SlotCount <= 0 {
			return result, true, canonicalReleaseUnsupported(call.Name,
				"guarded consume needs one exact direct physical parameter")
		}
		if abi != nil {
			if abi.contract.Digest == "" || index >= len(abi.contract.ParamLayouts) ||
				abi.contract.ParamLayouts[index].InputValueSlots != rootType.SlotCount {
				return result, true, canonicalReleaseUnsupported(call.Name,
					"guarded consume physical CallABI layout")
			}
		} else {
			logicalSlots := 0
			for _, parameter := range sig.ParamTypes {
				info := l.types[parameter]
				if info == nil || info.SlotCount <= 0 {
					return result, true, canonicalReleaseUnsupported(call.Name,
						"guarded consume logical parameter layout")
				}
				logicalSlots += info.SlotCount
			}
			if logicalSlots != sig.ParamSlots {
				return result, true, canonicalReleaseUnsupported(call.Name,
					"guarded consume logical parameter slots")
			}
			for _, leaf := range leaves {
				if canonicalOwnedAllocationStorageType(leaf.TypeName) {
					return result, true, canonicalReleaseUnsupported(call.Name,
						"guarded consume heap leaf needs physical token ABI")
				}
			}
		}
		ident, named := call.Args[index].(*frontend.IdentExpr)
		local, found := l.locals[identNameV2(ident)]
		rootRef := sig.ParamReleaseDescriptors[index]
		if !named || !found || local.Mutable || local.ActorField ||
			local.TypeName != typeName || rootType == nil ||
			local.SlotCount != rootType.SlotCount || local.Base < 0 ||
			rootRef == nil || rootRef.Kind != releasecontract.DescriptorRefConcrete ||
			rootRef.DescriptorID == "" {
			return result, true, canonicalReleaseUnsupported(call.Name,
				"guarded consume source is not one checked immutable root")
		}
		if !l.guardedConsumedDirectSourceV2(call, ident.Name, typeName) {
			return result, true, canonicalReleaseUnsupported(call.Name,
				"guarded consume root has no direct checked construction")
		}
		argSlot := physicalSourceValueBaseSlot(abi)
		for prior := 0; prior < index; prior++ {
			if abi == nil {
				argSlot += l.types[sig.ParamTypes[prior]].SlotCount
			} else {
				argSlot += abi.contract.ParamLayouts[prior].InputValueSlots
			}
		}
		if argSlot < 0 || argSlot+rootType.SlotCount >
			physicalParamSlots(sig.ParamSlots, abi) {
			return result, true, canonicalReleaseUnsupported(call.Name,
				"guarded consume physical root range")
		}
		result = ir.IRGuardedConsumeTransportV2{
			ParamIndex: index, SourceRootName: ident.Name,
			SourceRootType: typeName, SourceRootLocal: local.Base,
			RootSlots: rootType.SlotCount, ArgRootSlot: argSlot,
			RootDescriptor: rootRef.DescriptorID,
		}
	}
	return result, result.RootDescriptor != "", nil
}

func identNameV2(ident *frontend.IdentExpr) string {
	if ident == nil {
		return ""
	}
	return ident.Name
}

func (l *lowerer) guardedConsumedDirectSourceV2(
	call *frontend.CallExpr, rootName, rootType string,
) bool {
	if l == nil || l.canonicalRelease == nil || call == nil {
		return false
	}
	if l.guardedConsumedMixedSourceV2(call, rootName, rootType) {
		return true // The exact explicit-v2 mixed frame keeps every inactive leaf unbound.
	}
	if l.guardedConsumedNamedNestedSourceV12(call, rootName, rootType) {
		return true
	}
	stmts := l.canonicalRelease.sourceBody
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return false
		}
		stmts = unsafe.Body
	}
	if len(stmts) < 2 || len(stmts) > 3 {
		return false
	}
	let, ok := stmts[0].(*frontend.LetStmt)
	if !ok || let.Name != rootName || let.Type.Name != rootType ||
		let.Mutable || let.Const {
		return false
	}
	last, ok := stmts[len(stmts)-1].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	if len(stmts) == 2 {
		if last.Value != call {
			tried, ok := last.Value.(*frontend.TryExpr)
			if !ok || tried.X != call {
				return false
			}
		}
	} else {
		result, ok := stmts[1].(*frontend.LetStmt)
		if !ok || result.Mutable || result.Const {
			return false
		}
		tried, ok := result.Value.(*frontend.TryExpr)
		if ok {
			if tried.X != call {
				return false
			}
		} else {
			// The explicit lane also permits one scalar let followed by its
			// direct return. It still consumes the immutable root at this call.
			explicit := false
			if l.canonicalRelease.sourceCheckedProgramV1 != nil {
				for _, fn := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
					if fn.Name == l.canonicalRelease.name {
						explicit = fn.ExplicitMemoryRuntimeV2
					}
				}
			}
			sig, found := l.funcs[call.Name]
			if !explicit || !found || result.Value != call || result.Type.Name != "i32" ||
				sig.ReturnType != "i32" || sig.ReturnReleaseDescriptor != nil ||
				sig.ThrowsType != "" || sig.Async {
				return false
			}
		}
		returned, ok := last.Value.(*frontend.IdentExpr)
		if !ok || returned.Name != result.Name {
			return false
		}
	}
	return semantics.IslandConsumedDirectConstructionV2(let.Value, rootType, l.types)
}

func sameGuardedConsumeTransportV2(
	a, b ir.IRGuardedConsumeTransportV2,
) bool {
	return a.CallIndex == b.CallIndex && a.ParamIndex == b.ParamIndex &&
		a.SourceRootName == b.SourceRootName &&
		a.SourceRootType == b.SourceRootType &&
		a.SourceRootLocal == b.SourceRootLocal &&
		a.SourceLoadIndex == b.SourceLoadIndex &&
		a.RootSlots == b.RootSlots && a.ArgRootSlot == b.ArgRootSlot &&
		a.RootDescriptor == b.RootDescriptor && slices.Equal(a.Tokens, b.Tokens)
}

// The lowerer inserts verified Island token initializers at the function
// prefix after emitting calls. Re-anchor only the exact previously recorded
// call and root loads; a nonuniform or ambiguous insertion stays refused.
func (f *canonicalReleaseFunction) rebaseGuardedCallTransportsV2(fn *ir.IRFunc) error {
	if f == nil || fn == nil || len(f.guardedCallTransports) == 0 {
		return nil
	}
	shifted := make(map[int]ir.IRGuardedConsumeTransportV2,
		len(f.guardedCallTransports))
	for oldIndex, want := range f.guardedCallTransports {
		matched := -1
		for index, instr := range fn.Instrs {
			if !instr.HasGuardedConsumeTransportV2 ||
				!sameGuardedConsumeTransportV2(instr.GuardedConsumeTransportV2, want) {
				continue
			}
			if matched >= 0 || instr.Kind != ir.IRCall {
				return canonicalReleaseUnsupported(f.name,
					"guarded call transport rebase is ambiguous")
			}
			matched = index
		}
		if matched < 0 || oldIndex != want.CallIndex || matched < oldIndex {
			return canonicalReleaseUnsupported(f.name,
				"guarded call transport source moved")
		}
		delta := matched - oldIndex
		want.CallIndex = matched
		want.SourceLoadIndex += delta
		if want.SourceLoadIndex < 0 ||
			want.SourceLoadIndex+want.RootSlots > matched {
			return canonicalReleaseUnsupported(f.name,
				"guarded call transport root loads moved")
		}
		for slot := 0; slot < want.RootSlots; slot++ {
			load := fn.Instrs[want.SourceLoadIndex+slot]
			if load.Kind != ir.IRLoadLocal ||
				load.Local != want.SourceRootLocal+slot {
				return canonicalReleaseUnsupported(f.name,
					"guarded call transport root loads changed")
			}
		}
		published := want
		published.Tokens = append([]ir.IRGuardedConsumeTokenV2(nil), want.Tokens...)
		fn.Instrs[matched].GuardedConsumeTransportV2 = published
		if !ir.VerifyGuardedConsumeTransportV2(*fn, matched, want) ||
			shifted[matched].RootDescriptor != "" {
			return canonicalReleaseUnsupported(f.name,
				"guarded call physical transport changed")
		}
		shifted[matched] = want
	}
	f.guardedCallTransports = shifted
	return nil
}

func (l *lowerer) guardedConsumedCallTokensV2(
	call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI,
	transport *ir.IRGuardedConsumeTransportV2,
) error {
	if call == nil {
		return canonicalReleaseUnsupported("", "guarded consume token transport")
	}
	if l == nil || l.canonicalRelease == nil ||
		transport == nil || transport.RootDescriptor == "" {
		return canonicalReleaseUnsupported(call.Name, "guarded consume token transport")
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
		transport.SourceRootType, l.types,
	)
	if !supported {
		return canonicalReleaseUnsupported(call.Name, "guarded consume token layout")
	}
	if abi == nil {
		for _, leaf := range leaves {
			if canonicalOwnedAllocationStorageType(leaf.TypeName) {
				return canonicalReleaseUnsupported(call.Name,
					"guarded consume heap token has no physical lane")
			}
		}
		return nil
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(l.releaseDescriptors))
	for _, descriptor := range l.releaseDescriptors {
		descriptors[descriptor.ID] = descriptor
	}
	used := map[int]bool{}
	for _, leaf := range leaves {
		if !canonicalOwnedAllocationStorageType(leaf.TypeName) {
			continue
		}
		lanePath, _, _, matched := canonicalGuardedParamDescriptorPathV2(
			transport.RootDescriptor, leaf.Path, descriptors,
		)
		if !matched {
			return canonicalReleaseUnsupported(call.Name, "guarded consume heap leaf path")
		}
		var slot int
		matches := 0
		for _, token := range abi.contract.ParamTokenSlots {
			if token.Lane.ParamIndex != transport.ParamIndex ||
				token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 ||
				token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
				token.Lane.LeafPath != lanePath {
				continue
			}
			slot = physicalMetadataLocalSlot(abi, token.Slot)
			matches++
		}
		if matches != 1 || slot < 0 || used[slot] {
			return canonicalReleaseUnsupported(call.Name, "guarded consume heap token lane")
		}
		used[slot] = true
		local, found := l.aggregateLeafOwnerTokenV1(
			call.Args[transport.ParamIndex], lanePath,
		)
		if !found {
			if !l.nestedConsumedParamInactiveTokenV2(call,
				call.Args[transport.ParamIndex], transport.SourceRootType, lanePath) {
				return canonicalReleaseUnsupported(call.Name,
					"guarded consume inactive heap token is not checked")
			}
			transport.Tokens = append(transport.Tokens, ir.IRGuardedConsumeTokenV2{
				Slot: slot, Zero: true,
			})
			continue
		}
		bindingID := ""
		for id, binding := range l.canonicalRelease.bindings {
			if binding.localName != transport.SourceRootName+"."+leaf.Path ||
				binding.storage != canonicalReleaseStorageAllocation ||
				binding.tokenValueID == "" ||
				l.canonicalRelease.tokenLocals[binding.tokenValueID] != local {
				continue
			}
			for _, release := range l.canonicalRelease.expected {
				if release.BindingID == id && release.Role == plir.ReleaseUseConsume &&
					release.ActionSource == releaseSource(call.At) {
					if bindingID != "" {
						return canonicalReleaseUnsupported(call.Name,
							"guarded consume duplicate heap claim")
					}
					bindingID = id
				}
			}
		}
		if bindingID == "" {
			return canonicalReleaseUnsupported(call.Name,
				"guarded consume heap token lacks exact consume claim")
		}
		transport.Tokens = append(transport.Tokens, ir.IRGuardedConsumeTokenV2{
			Slot: slot, SourceLocal: local, BindingID: bindingID,
		})
	}
	return nil
}

// Bind the checked relative layout only after the physical CallABI has moved
// parameter locals. An entry leaf can share storage with another enum arm,
// but only if their exact physical predicates exclude one another.
func (f *canonicalReleaseFunction) bindNestedConsumedParamEntriesV2(l *lowerer) error {
	if f == nil || l == nil {
		return nil
	}
	type span struct {
		id               string
		root, start, end int
		guards           []ir.IRIslandResultGuardV2
	}
	var guarded []span
	for id, binding := range f.bindings {
		entry := binding.guardedParam
		if entry == nil {
			continue
		}
		root, found := l.locals[entry.rootName]
		if !found || root.TypeName != entry.rootType ||
			root.Base < 0 || root.SlotCount <= 0 ||
			entry.leafOffset < 0 || entry.leafOffset+binding.slots > root.SlotCount ||
			binding.local != root.Base+entry.leafOffset ||
			binding.binding.DescriptorID == "" ||
			entry.rootDescriptorID == "" {
			return canonicalReleaseUnsupported(f.name, "guarded parameter physical root or leaf")
		}
		physical := make([]canonicalReleaseLeafGuard, 0, len(entry.guards))
		irGuards := make([]ir.IRIslandResultGuardV2, 0, len(entry.guards))
		seen := map[int]bool{}
		for _, guard := range entry.guards {
			if guard.Offset < 0 || guard.Offset >= root.SlotCount ||
				seen[guard.Offset] || root.Base+guard.Offset == binding.local {
				return canonicalReleaseUnsupported(f.name, "guarded parameter physical discriminator")
			}
			seen[guard.Offset] = true
			physical = append(physical, canonicalReleaseLeafGuard{
				kind: guard.Kind, valueLocal: root.Base + guard.Offset,
				expectedOrdinal: guard.ExpectedOrdinal,
			})
			irGuards = append(irGuards, ir.IRIslandResultGuardV2{
				Slot: guard.Offset, Kind: ir.IRIslandResultGuardKindV2(guard.Kind),
				ExpectedOrdinal: guard.ExpectedOrdinal,
			})
		}
		if len(irGuards) == 0 {
			return canonicalReleaseUnsupported(f.name, "guarded parameter predicate order")
		}
		for _, guard := range irGuards {
			if guard.Kind != ir.IRIslandResultOptionalPresentV2 &&
				guard.Kind != ir.IRIslandResultEnumTagEqV2 {
				return canonicalReleaseUnsupported(f.name, "guarded parameter predicate kind")
			}
		}
		binding.guardedRootLocal = root.Base
		binding.guardedIRGuards = irGuards
		switch binding.storage {
		case canonicalReleaseStorageIsland:
			binding.islandGuards = physical
		case canonicalReleaseStorageAllocation:
			binding.heapResultGuards = physical
			binding.heapResultRoot = root.Base
		default:
			return canonicalReleaseUnsupported(f.name, "guarded parameter release action")
		}
		f.bindings[id] = binding
		guarded = append(guarded, span{
			id: id, root: root.Base, start: binding.local,
			end: binding.local + binding.slots, guards: irGuards,
		})
	}
	for i, a := range guarded {
		for _, b := range guarded[i+1:] {
			if a.start >= b.end || b.start >= a.end {
				continue
			}
			if a.root != b.root ||
				!ir.IslandResultGuardsDisjointV2(a.guards, b.guards) {
				return canonicalReleaseUnsupported(f.name, "guarded parameter shared slot predicates")
			}
		}
	}
	for _, guardedLeaf := range guarded {
		for _, binding := range f.bindings {
			if !binding.entry || binding.guardedParam != nil {
				continue
			}
			if len(binding.leaves) != 0 {
				for _, leaf := range binding.leaves {
					if guardedLeaf.start < leaf.local+leaf.slots &&
						leaf.local < guardedLeaf.end {
						return canonicalReleaseUnsupported(f.name, "guarded and unguarded parameter storage overlap")
					}
				}
				continue
			}
			if guardedLeaf.start < binding.local+binding.slots &&
				binding.local < guardedLeaf.end {
				return canonicalReleaseUnsupported(f.name, "guarded and unguarded parameter storage overlap")
			}
		}
	}
	return nil
}

// The only permitted payload read in this slice is the release operand after
// both physical discriminator branches. Parameter storage and its token lane
// are immutable until that terminal action. This intentionally rejects
// forwarding and payload inspection without a separate read proof.
func (f *canonicalReleaseFunction) guardedConsumedParamCleanupPhysicalV2(
	fn ir.IRFunc, dropIndex int, binding canonicalReleaseBinding,
) bool {
	viewAllowed := map[int]bool{}
	if f != nil && f.guardedView != nil {
		if binding.binding.ID == f.guardedView.bindingID {
			return f.guardedConsumedViewPhysicalV2(fn, dropIndex, binding)
		}
		if binding.binding.ID != f.guardedView.heapBindingID ||
			binding.storage != canonicalReleaseStorageAllocation {
			return false
		}
		island, found := f.bindings[f.guardedView.bindingID]
		if !found {
			return false
		}
		viewDrop, ownerCopy := -1, -1
		for index, instr := range fn.Instrs {
			if instr.Kind == ir.IRDropOwned &&
				instr.ReleasePlan.PlanID == f.guardedView.viewDropPlanID {
				if viewDrop >= 0 {
					return false
				}
				viewDrop = index
			}
			if index+1 < len(fn.Instrs) && instr.Kind == ir.IRLoadLocal &&
				instr.Local == island.local && fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
				fn.Instrs[index+1].Local == f.guardedView.ownerLocal {
				if ownerCopy >= 0 {
					return false
				}
				ownerCopy = index
			}
		}
		if viewDrop < 0 || ownerCopy < 0 ||
			!f.guardedConsumedViewPhysicalV2(fn, viewDrop, island) {
			return false
		}
		viewAllowed[ownerCopy], viewAllowed[ownerCopy+7], viewAllowed[viewDrop-1] = true, true, true
	}
	entry := binding.guardedParam
	if f == nil || entry == nil || !binding.entry ||
		dropIndex <= 0 || dropIndex+2 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex].Kind != ir.IRDropOwned ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree &&
			fn.Instrs[dropIndex+1].Kind != ir.IRReleaseAllocation ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		fn.Instrs[dropIndex-1].Kind != ir.IRLoadLocal ||
		fn.Instrs[dropIndex-1].Local != binding.local ||
		!canonicalReleaseLeafGuardedAtV1(fn, dropIndex,
			canonicalReleaseLeaf{guards: binding.guardedIRPhysicalGuardsV2()}) {
		return false
	}
	root := f.types[entry.rootType]
	if root == nil || root.SlotCount <= 0 ||
		binding.guardedRootLocal < 0 ||
		binding.guardedRootLocal+root.SlotCount > fn.ParamSlots {
		return false
	}
	tokenLocal := -1
	if binding.storage == canonicalReleaseStorageAllocation {
		var found bool
		tokenLocal, found = f.tokenLocals[binding.tokenValueID]
		if !found || tokenLocal < 0 || tokenLocal >= fn.ParamSlots ||
			tokenLocal >= fn.LocalSlots ||
			tokenLocal >= binding.guardedRootLocal &&
				tokenLocal < binding.guardedRootLocal+root.SlotCount {
			return false
		}
	}
	for index, instr := range fn.Instrs {
		if tokenLocal >= 0 && instr.Local == tokenLocal &&
			(instr.Kind == ir.IRStoreLocal || instr.Kind == ir.IRLocalAddr) {
			return false
		}
		if instr.Local < binding.guardedRootLocal ||
			instr.Local >= binding.guardedRootLocal+root.SlotCount {
			continue
		}
		switch instr.Kind {
		case ir.IRStoreLocal, ir.IRLocalAddr:
			return false
		case ir.IRLoadLocal:
			if viewAllowed[index] {
				continue
			}
			// A different arm may reuse the same payload slot. It still needs
			// its own checked terminal plan and disjoint physical predicates.
			if instr.Local < binding.guardedRootLocal+entry.leafOffset ||
				instr.Local >= binding.guardedRootLocal+entry.leafOffset+binding.slots {
				continue
			}
			if index+1 >= len(fn.Instrs) ||
				fn.Instrs[index+1].Kind != ir.IRDropOwned ||
				fn.Instrs[index+1].ReleasePlan.BindingID == "" {
				return false
			}
			owner, found := f.bindings[fn.Instrs[index+1].ReleasePlan.BindingID]
			if !found || owner.guardedParam == nil ||
				owner.guardedRootLocal != binding.guardedRootLocal ||
				owner.local != instr.Local ||
				!canonicalReleaseLeafGuardedAtV1(fn, index+1,
					canonicalReleaseLeaf{guards: owner.guardedIRPhysicalGuardsV2()}) {
				return false
			}
		}
	}
	return true
}

func (binding canonicalReleaseBinding) guardedIRPhysicalGuardsV2() []canonicalReleaseLeafGuard {
	if binding.storage == canonicalReleaseStorageIsland {
		return binding.islandGuards
	}
	return binding.heapResultGuards
}

// A missing heap token is zero only when the checked direct caller proves
// this exact descriptor leaf inactive. A local of unknown origin must still
// provide its authenticated physical token lane.
func (l *lowerer) nestedConsumedParamInactiveTokenV2(
	call *frontend.CallExpr, arg frontend.Expr, rootType, lanePath string,
) bool {
	if l == nil || l.canonicalRelease == nil || call == nil {
		return false
	}
	name, named := arg.(*frontend.IdentExpr)
	if !named || name.Name == "" {
		return false
	}
	info := l.types[rootType]
	if info == nil || info.Kind != semantics.TypeOptional && info.Kind != semantics.TypeEnum {
		return false
	}
	path := strings.ReplaceAll(lanePath, "/", ".")
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(rootType, l.types)
	if !supported {
		return false
	}
	var leaf semantics.OwnedGuardedReleaseLeafV2
	matches := 0
	for _, candidate := range leaves {
		if candidate.Path == path && canonicalOwnedAllocationStorageType(candidate.TypeName) &&
			semantics.IslandConsumedGuardChainV2(rootType, candidate, l.types) {
			leaf, matches = candidate, matches+1
		}
	}
	if matches != 1 {
		return false
	}
	stmts := l.canonicalRelease.sourceBody
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return false
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 2 && len(stmts) != 3 {
		return false
	}
	let, letOK := stmts[0].(*frontend.LetStmt)
	ret, retOK := stmts[len(stmts)-1].(*frontend.ReturnStmt)
	if !letOK || !retOK || let.Name != name.Name ||
		let.Type.Name != rootType || let.Mutable || let.Const {
		return false
	}
	if len(stmts) == 2 {
		if ret.Value != call {
			return false
		}
	} else {
		result, ok := stmts[1].(*frontend.LetStmt)
		if !ok || result.Mutable || result.Const || result.Type.Name != "i32" {
			return false
		}
		tried, ok := result.Value.(*frontend.TryExpr)
		if !ok || tried.X != call {
			return false
		}
		returned, ok := ret.Value.(*frontend.IdentExpr)
		if !ok || returned.Name != result.Name ||
			!l.guardedConsumedDirectSourceV2(call, name.Name, rootType) {
			return false
		}
	}
	return semantics.IslandConsumedLeafInactiveV2(let.Value, rootType, leaf.Path, l.types)
}

func canonicalNestedConsumedParamEntryV2(
	checked semantics.CheckedFunc,
	fn plir.Function,
	binding releasecontract.ReleaseBindingV1,
	types map[string]*semantics.TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (canonicalGuardedParamEntryV2, bool, error) {
	if !strings.HasPrefix(binding.BirthID, "entry:param:") ||
		!strings.HasPrefix(binding.ValueID, "param:") {
		return canonicalGuardedParamEntryV2{}, false, nil
	}
	name := strings.TrimPrefix(binding.ValueID, "param:")
	root, path, nested := strings.Cut(name, ".")
	if !nested || root == "" || path == "" {
		return canonicalGuardedParamEntryV2{}, false, nil
	}
	rootLocal, exists := checked.Locals[root]
	if !exists {
		return canonicalGuardedParamEntryV2{}, false, nil
	}
	info := types[rootLocal.TypeName]
	if info == nil || info.Kind != semantics.TypeOptional && info.Kind != semantics.TypeEnum {
		return canonicalGuardedParamEntryV2{}, false, nil
	}
	refusal := func(reason string) (canonicalGuardedParamEntryV2, bool, error) {
		return canonicalGuardedParamEntryV2{}, true, fmt.Errorf(
			"lower: guarded parameter %q %s", name, reason,
		)
	}
	if checked.Decl == nil || fn.Summary == nil || fn.Summary.Generic || fn.Summary.Async ||
		len(fn.Summary.ParamNames) != len(fn.Summary.ParamTypes) ||
		len(fn.Summary.ParamOwnership) != len(fn.Summary.ParamTypes) ||
		len(fn.Summary.ParamReleaseDescriptors) != len(fn.Summary.ParamTypes) {
		return refusal("has no exact closed signature")
	}
	paramIndex := -1
	for i, param := range checked.Decl.Params {
		if param.Name == root {
			if paramIndex >= 0 {
				return refusal("has duplicate root parameter")
			}
			paramIndex = i
		}
	}
	if paramIndex < 0 || paramIndex >= len(fn.Summary.ParamTypes) ||
		fn.Summary.ParamNames[paramIndex] != root ||
		fn.Summary.ParamTypes[paramIndex] != rootLocal.TypeName ||
		fn.Summary.ParamOwnership[paramIndex] != "consume" ||
		checked.Decl.Params[paramIndex].Ownership != "consume" {
		return refusal("does not name one consumed checked root")
	}
	rootRef := fn.Summary.ParamReleaseDescriptors[paramIndex]
	if rootRef == nil || rootRef.Kind != releasecontract.DescriptorRefConcrete ||
		rootRef.DescriptorID == "" {
		return refusal("has no concrete root descriptor")
	}
	checkedLeaves, supported := semantics.OwnedReleaseGuardedLeavesV2(rootLocal.TypeName, types)
	if !supported {
		return refusal("has no checked guarded layout")
	}
	var leaf semantics.OwnedGuardedReleaseLeafV2
	matches := 0
	hasNestedIsland := false
	for _, candidate := range checkedLeaves {
		hasNestedIsland = hasNestedIsland ||
			candidate.TypeName == "island" && len(candidate.Guards) > 0
		if candidate.Path == path && candidate.TypeName == binding.TypeName {
			leaf = candidate
			matches++
		}
	}
	if !hasNestedIsland || matches != 1 || len(leaf.Guards) == 0 ||
		binding.BirthID != "entry:param:"+name {
		return refusal("does not match one nested guarded leaf")
	}
	if checked.ExplicitMemoryRuntimeV2 {
		if !semantics.IslandConsumedGuardChainV2(rootLocal.TypeName, leaf, types) {
			return refusal("does not have the checked sum guard and payload chain")
		}
	} else {
		if !canonicalNamedNestedIslandParamEntryV12(
			checked, fn, binding, root, rootLocal.TypeName,
			rootRef.DescriptorID, leaf, types, descriptors,
		) {
			// Preserve the pre-v2 refusal boundary on the auto route.
			if len(leaf.Guards) != 2 {
				return refusal("does not match one nested guarded leaf")
			}
			if leaf.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
				leaf.Guards[0].Path != "" ||
				leaf.Guards[1].Kind != releasecontract.ReleaseGuardEnumTagEq ||
				leaf.Guards[1].Path != "value" {
				return refusal("does not have the checked optional and enum guard chain")
			}
		}
	}
	lanePath, descriptorGuards, leafID, matched := canonicalGuardedParamDescriptorPathV2(
		rootRef.DescriptorID, path, descriptors,
	)
	if !matched || leafID != binding.DescriptorID ||
		len(descriptorGuards) != len(leaf.Guards) {
		return refusal("does not match the root descriptor leaf")
	}
	for i, guard := range descriptorGuards {
		if guard.Kind != leaf.Guards[i].Kind ||
			guard.Kind == releasecontract.ReleaseGuardEnumTagEq &&
				(guard.ValuePath != "tag" || guard.ExpectedOrdinal == nil ||
					*guard.ExpectedOrdinal != leaf.Guards[i].ExpectedOrdinal) ||
			guard.Kind == releasecontract.ReleaseGuardOptionalPresent &&
				(guard.ValuePath != "value" || guard.ExpectedOrdinal != nil) {
			return refusal("has a changed ancestor guard")
		}
	}
	return canonicalGuardedParamEntryV2{
		paramIndex: paramIndex, rootName: root, rootType: rootLocal.TypeName,
		rootDescriptorID: rootRef.DescriptorID, leafPath: path,
		leafOffset: leaf.Offset, lanePath: lanePath,
		guards: append([]semantics.OwnedReleaseGuardV2(nil), leaf.Guards...),
	}, true, nil
}

// A descriptor child path can contain a dot (for example "held.1"). Match
// each child as a complete segment before constructing the CallABI lane path.
func canonicalGuardedParamDescriptorPathV2(
	rootID, leafPath string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (string, []releasecontract.ReleaseGuardV1, string, bool) {
	active := map[string]bool{}
	var walk func(
		string,
		string,
		string,
		[]releasecontract.ReleaseGuardV1,
	) (string, []releasecontract.ReleaseGuardV1, string, bool)
	walk = func(id, remaining, lane string, guards []releasecontract.ReleaseGuardV1) (
		string, []releasecontract.ReleaseGuardV1, string, bool,
	) {
		descriptor, found := descriptors[id]
		if !found || active[id] || descriptor.ID != id {
			return "", nil, "", false
		}
		active[id] = true
		defer delete(active, id)
		guards = append(append([]releasecontract.ReleaseGuardV1(nil), guards...), descriptor.Guards...)
		if remaining == "" {
			if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation ||
				descriptor.Action.Kind == releasecontract.ReleaseActionIsland {
				return lane, guards, id, true
			}
			return "", nil, "", false
		}
		matches := 0
		var foundLane, foundID string
		var foundGuards []releasecontract.ReleaseGuardV1
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil || child.Repeat != nil || child.Path == "" {
				continue
			}
			rest := ""
			if remaining != child.Path {
				var ok bool
				rest, ok = strings.CutPrefix(remaining, child.Path+".")
				if !ok {
					continue
				}
			}
			childLane := releasecontract.AppendReleasePathSegmentV1(lane, child.Path)
			childGuards := append(append([]releasecontract.ReleaseGuardV1(nil), guards...), child.Guards...)
			candidateLane, candidateGuards, candidateID, ok := walk(
				child.DescriptorID, rest, childLane, childGuards,
			)
			if ok {
				matches++
				foundLane, foundGuards, foundID = candidateLane, candidateGuards, candidateID
			}
		}
		return foundLane, foundGuards, foundID, matches == 1
	}
	return walk(rootID, leafPath, "", nil)
}
