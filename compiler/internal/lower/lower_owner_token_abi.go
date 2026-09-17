package lower

import (
	"fmt"
	"slices"
	"sort"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type linuxX64OwnerTokenLoweringABI struct {
	contract callabi.LinuxX64CallABIV2
	// V3 keeps its own digest and layout. Never synthesize a V2 contract for it.
	inheritedMemory *callabi.LinuxX64CallABIV3
}

func physicalParamSlots(logical int, abi *linuxX64OwnerTokenLoweringABI) int {
	if abi == nil {
		return logical
	}
	if abi.inheritedMemory != nil {
		return abi.inheritedMemory.PhysicalParamSlots - abi.implicitSRetSlotsV2()
	}
	return abi.contract.PhysicalParamSlots - abi.implicitSRetSlotsV2()
}

func (abi *linuxX64OwnerTokenLoweringABI) implicitSRetSlotsV2() int {
	if abi != nil && abi.inheritedMemory != nil &&
		abi.inheritedMemory.Transport == callabi.LinuxX64ReturnSRetFrameV2 {
		return 1
	}
	if abi != nil && abi.inheritedMemory == nil &&
		abi.contract.Transport == callabi.LinuxX64ReturnSRetFrameV2 {
		return 1
	}
	return 0
}

func physicalCallABIDigest(abi *linuxX64OwnerTokenLoweringABI) string {
	if abi == nil {
		return ""
	}
	if abi.inheritedMemory != nil {
		return abi.inheritedMemory.Digest
	}
	return abi.contract.Digest
}

func physicalResultSlots(logical int, abi *linuxX64OwnerTokenLoweringABI) int {
	if abi == nil {
		return logical
	}
	if abi.inheritedMemory != nil {
		return abi.inheritedMemory.ResultSlotCount
	}
	return abi.contract.ResultSlotCount
}

func (abi *linuxX64OwnerTokenLoweringABI) hasInheritedMemoryBinding() bool {
	return abi != nil && abi.inheritedMemory != nil
}

func (abi *linuxX64OwnerTokenLoweringABI) paramTokenSlots() []callabi.LinuxX64ParamTokenSlotV2 {
	if abi.inheritedMemory != nil {
		return abi.inheritedMemory.ParamTokenSlots
	}
	return abi.contract.ParamTokenSlots
}

func (abi *linuxX64OwnerTokenLoweringABI) resultSlots() []callabi.LinuxX64ReturnSlotV2 {
	if abi.inheritedMemory != nil {
		return abi.inheritedMemory.ResultSlots
	}
	return abi.contract.ResultSlots
}

func (abi *linuxX64OwnerTokenLoweringABI) inoutValueSlots() int {
	if abi.inheritedMemory != nil {
		return abi.inheritedMemory.InoutValueSlots
	}
	return abi.contract.InoutValueSlots
}

func (abi *linuxX64OwnerTokenLoweringABI) validate() error {
	if abi.inheritedMemory != nil {
		return callabi.ValidateLinuxX64CallABIV3(*abi.inheritedMemory)
	}
	return callabi.ValidateLinuxX64CallABIV2(abi.contract)
}

func deriveLinuxX64OwnerTokenLoweringABI(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	target string,
	enabled bool,
) (*linuxX64OwnerTokenLoweringABI, error) {
	if target != "linux-x64" || !enabled {
		return nil, nil
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionWithReleaseDescriptors(
		name,
		sig,
		types,
		descriptors,
	)
	if err != nil {
		return nil, err
	}
	if abi == nil {
		return nil, nil
	}
	if abi.Transport != callabi.LinuxX64ReturnRegistersV2 &&
		abi.Transport != callabi.LinuxX64ReturnSRetFrameV2 {
		return nil, fmt.Errorf(
			"lower: function %q owner-token ABI requires unsupported sret transport",
			name,
		)
	}
	return &linuxX64OwnerTokenLoweringABI{contract: *abi}, nil
}

func deriveLinuxX64MemoryLoweringABI(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	target string,
	ownerTokensEnabled bool,
	inheritedMemoryEnabled bool,
) (*linuxX64OwnerTokenLoweringABI, error) {
	if inheritedMemoryEnabled && slices.Contains(sig.Effects, "mem") {
		if err := physicalabi.ValidateInheritedMemorySourceSignatureV3(name, sig, types); err != nil {
			return nil, fmt.Errorf("lower: %w", err)
		}
		if target != "linux-x64" {
			return nil, fmt.Errorf(
				"lower: function %q inherited memory CallABI v3 requires linux-x64",
				name,
			)
		}
		abi, err := physicalabi.DeriveLinuxX64CheckedFunctionV3(
			name,
			sig,
			types,
			descriptors,
			physicalabi.LinuxX64TetraFunctionV3,
		)
		if err != nil {
			return nil, err
		}
		if abi == nil || !abi.UsesMemory || abi.MemoryBinding == nil {
			return nil, fmt.Errorf(
				"lower: function %q inherited memory CallABI v3 binding is missing",
				name,
			)
		}
		return &linuxX64OwnerTokenLoweringABI{inheritedMemory: abi}, nil
	}
	return deriveLinuxX64OwnerTokenLoweringABI(
		name, sig, types, descriptors, target, ownerTokensEnabled,
	)
}

func shiftCheckedFuncLocalsForHiddenOwnerTokens(
	fn semantics.CheckedFunc,
	hidden int,
) semantics.CheckedFunc {
	if hidden <= 0 {
		return fn
	}
	locals := make(map[string]semantics.LocalInfo, len(fn.Locals))
	for name, local := range fn.Locals {
		if local.Base >= fn.ParamSlots {
			local.Base += hidden
		}
		locals[name] = local
	}
	fn.Locals = locals
	fn.LocalSlots += hidden
	return fn
}

func shiftCheckedFuncLocalsForInheritedMemoryBinding(
	fn semantics.CheckedFunc,
	ownerTokenSlots int,
) semantics.CheckedFunc {
	const hidden = callabi.LinuxX64MemoryBindingSlotCountV3
	locals := make(map[string]semantics.LocalInfo, len(fn.Locals))
	for name, local := range fn.Locals {
		if local.Base >= fn.ParamSlots {
			local.Base += ownerTokenSlots
		}
		// V3 places the binding before source values. Unlike the v2 token lanes,
		// its two slots precede source parameter locals as well as body locals.
		local.Base += hidden
		locals[name] = local
	}
	fn.Locals = locals
	fn.LocalSlots += hidden + ownerTokenSlots
	return fn
}

func (l *lowerer) installLinuxX64ParamOwnerTokens(
	fn semantics.CheckedFunc,
	abi *linuxX64OwnerTokenLoweringABI,
	releaseFn *canonicalReleaseFunction,
) error {
	if abi == nil {
		return nil
	}
	if releaseFn != nil {
		return releaseFn.installLinuxX64EntryMetadataLocals(fn, abi, l)
	}
	for _, token := range abi.paramTokenSlots() {
		if token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 {
			return fmt.Errorf(
				"lower: function %q inout owner-token transport is not yet supported",
				fn.Name,
			)
		}
		if token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			token.Lane.LeafPath != "" {
			return fmt.Errorf(
				("lower: function %q composite owner-token/drop-state " +
					"transport is not yet materialized"),
				fn.Name,
			)
		}
		index := token.Lane.ParamIndex
		if index < 0 || index >= len(fn.Decl.Params) {
			return fmt.Errorf("lower: function %q owner-token parameter index is invalid", fn.Name)
		}
		l.islandSliceOwnerTokens[fn.Decl.Params[index].Name] = token.Slot - abi.implicitSRetSlotsV2()
	}
	return nil
}

func (f *canonicalReleaseFunction) installLinuxX64EntryMetadataLocals(
	fn semantics.CheckedFunc,
	abi *linuxX64OwnerTokenLoweringABI,
	l *lowerer,
) error {
	if f == nil || abi == nil || l == nil {
		return fmt.Errorf("lower: missing canonical entry metadata context")
	}
	entryByParam := make(map[int]canonicalReleaseBinding)
	for id, binding := range f.bindings {
		if !binding.entry {
			continue
		}
		if abi.hasInheritedMemoryBinding() && binding.composite {
			local, ok := fn.Locals[binding.localName]
			if !ok || local.Base != binding.local+callabi.LinuxX64MemoryBindingSlotCountV3 ||
				local.TypeName != binding.binding.TypeName || local.SlotCount != binding.slots {
				return canonicalReleaseUnsupported(f.name, "shifted composite entry storage")
			}
			binding.local = local.Base
			f.bindings[id] = binding
		}
		index := checkedParamIndexByName(fn, binding.localName)
		if index < 0 {
			return canonicalReleaseUnsupported(
				f.name,
				"entry metadata parameter binding",
			)
		}
		if _, duplicate := entryByParam[index]; duplicate {
			return canonicalReleaseUnsupported(
				f.name,
				"duplicate entry metadata parameter binding",
			)
		}
		entryByParam[index] = binding
	}
	type laneKey struct {
		param int
		kind  callabi.OwnerTokenLaneKindV1
		path  string
		word  uint32
	}
	lanes := make(map[laneKey]int, len(abi.paramTokenSlots()))
	for _, slot := range abi.paramTokenSlots() {
		lane := slot.Lane
		if fn.Decl == nil || lane.ParamIndex < 0 || lane.ParamIndex >= len(fn.Decl.Params) {
			return canonicalReleaseUnsupported(f.name, "entry metadata parameter index")
		}
		expectedSite := callabi.OwnerTokenLaneSiteParamV1
		if fn.Decl.Params[lane.ParamIndex].Ownership == "inout" {
			expectedSite = callabi.OwnerTokenLaneSiteInoutV1
		}
		if lane.Site != expectedSite {
			return canonicalReleaseUnsupported(
				f.name,
				"entry metadata site differs from parameter ownership",
			)
		}
		key := laneKey{
			param: lane.ParamIndex,
			kind:  lane.Kind,
			path:  lane.LeafPath,
			word:  lane.StateWord,
		}
		if _, duplicate := lanes[key]; duplicate {
			return fmt.Errorf("lower: duplicate physical entry metadata lane %#v", key)
		}
		lanes[key] = slot.Slot - abi.implicitSRetSlotsV2()
	}
	used := make(map[laneKey]struct{}, len(lanes))
	paramIndexes := make([]int, 0, len(entryByParam))
	for paramIndex := range entryByParam {
		paramIndexes = append(paramIndexes, paramIndex)
	}
	sort.Ints(paramIndexes)
	for _, paramIndex := range paramIndexes {
		binding := entryByParam[paramIndex]
		for _, token := range binding.binding.Tokens {
			key := laneKey{
				param: paramIndex,
				kind:  callabi.OwnerTokenLaneAuthorityV1,
				path:  token.LeafPath,
			}
			local, ok := lanes[key]
			if !ok {
				return canonicalReleaseUnsupported(
					f.name,
					"missing physical leaf authority lane",
				)
			}
			f.tokenLocals[token.TokenValueID] = local
			used[key] = struct{}{}
		}
		statesByWord := map[uint32]string{}
		for _, flag := range binding.binding.DropFlags {
			if flag.Mode != releasecontract.ReleaseDropFlagBitset {
				continue
			}
			if previous := statesByWord[flag.WordIndex]; previous != "" &&
				previous != flag.StateValueID {
				return canonicalReleaseUnsupported(
					f.name,
					"ambiguous physical drop-state word",
				)
			}
			statesByWord[flag.WordIndex] = flag.StateValueID
		}
		for word, stateValueID := range statesByWord {
			key := laneKey{
				param: paramIndex,
				kind:  callabi.OwnerTokenLaneDropStateV1,
				word:  word,
			}
			local, ok := lanes[key]
			if !ok {
				return canonicalReleaseUnsupported(
					f.name,
					"missing physical drop-state lane",
				)
			}
			f.dropStateLocals[stateValueID] = local
			used[key] = struct{}{}
		}
		if len(binding.binding.Tokens) == 1 &&
			binding.binding.Tokens[0].LeafPath == "" {
			l.islandSliceOwnerTokens[binding.localName] =
				f.tokenLocals[binding.binding.Tokens[0].TokenValueID]
		}
	}
	if len(used) != len(lanes) {
		return canonicalReleaseUnsupported(
			f.name,
			"unbound physical entry metadata lane",
		)
	}
	for id, binding := range f.bindings {
		if !binding.entry || !binding.composite {
			continue
		}
		leaves, err := resolveCanonicalStructReleaseLeaves(
			binding.binding,
			binding.local,
			f.types,
			f.descriptors,
			f.tokenLocals,
			f.dropStateLocals,
		)
		if err != nil {
			return fmt.Errorf(
				"lower: canonical release lowering %s resolve composite: %w",
				f.name,
				err,
			)
		}
		binding.leaves = leaves
		f.bindings[id] = binding
	}
	return nil
}

func checkedParamIndexByName(fn semantics.CheckedFunc, name string) int {
	if fn.Decl == nil {
		return -1
	}
	for index, param := range fn.Decl.Params {
		if param.Name == name {
			return index
		}
	}
	return -1
}

func (l *lowerer) emitLinuxX64CallOwnerTokens(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil {
		return nil
	}
	if handled, err := l.emitCanonicalCompositeCallMetadataV1(call, abi); handled || err != nil {
		return err
	}
	for _, token := range abi.paramTokenSlots() {
		index := token.Lane.ParamIndex
		if token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 ||
			token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			token.Lane.LeafPath != "" ||
			index < 0 || index >= len(call.Args) {
			return fmt.Errorf(
				"%s: unsupported physical owner-token input for %q",
				frontend.FormatPos(call.At),
				call.Name,
			)
		}
		local, ok := l.islandSliceOwnerTokenForExpr(call.Args[index])
		if !ok {
			return fmt.Errorf(
				"%s: cannot resolve physical owner token for argument %d of %q",
				frontend.FormatPos(call.Args[index].Pos()),
				index,
				call.Name,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
	}
	return nil
}

func (l *lowerer) captureLinuxX64CallResultOwnerToken(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	return l.captureLinuxX64CallResultOwnerTokenTo(call, abi, 0, false)
}

func (l *lowerer) captureLinuxX64CallResultOwnerTokenTo(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
	tokenLocal int,
	hasTokenLocal bool,
) error {
	if abi == nil {
		if hasTokenLocal {
			return fmt.Errorf(
				"%s: canonical owned result requires physical owner-token ABI",
				frontend.FormatPos(call.At),
			)
		}
		return nil
	}
	resultTokens := 0
	for _, slot := range abi.resultSlots() {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 {
			resultTokens++
		}
	}
	if resultTokens == 0 {
		return nil
	}
	if resultTokens != 1 || len(abi.resultSlots()) == 0 ||
		abi.resultSlots()[len(abi.resultSlots())-1].Kind !=
			callabi.LinuxX64SlotResultTokenV2 {
		return fmt.Errorf(
			"%s: unsupported physical owner-token result layout for %q",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	local := tokenLocal
	if !hasTokenLocal {
		local = l.allocScratchSlots(1)
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local, Pos: call.At})
	l.callResultOwnerTokens[call] = local
	return nil
}

func (l *lowerer) emitLinuxX64ReturnOwnerToken(
	expr frontend.Expr,
	pos frontend.Position,
) error {
	if l.physicalOwnerTokenABI == nil {
		return nil
	}
	resultTokens := 0
	for _, slot := range l.physicalOwnerTokenABI.resultSlots() {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 {
			resultTokens++
		}
	}
	if resultTokens == 0 {
		return nil
	}
	if resultTokens != 1 {
		return fmt.Errorf(
			"%s: multiple owner-token results are not yet supported",
			frontend.FormatPos(pos),
		)
	}
	local, ok := l.islandSliceOwnerTokenForExpr(expr)
	if !ok {
		return fmt.Errorf(
			"%s: cannot resolve physical owner token for returned value",
			frontend.FormatPos(pos),
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: pos})
	return nil
}
