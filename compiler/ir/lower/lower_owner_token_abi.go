package lower

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/physicalabi"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

type linuxX64OwnerTokenLoweringABI struct {
	contract callabi.LinuxX64CallABIV3
}

func backendImplicitSRetSlots(abi *linuxX64OwnerTokenLoweringABI) int {
	if abi != nil && abi.contract.SRetFrame != nil {
		return 1
	}
	return 0
}

func physicalParamSlots(logical int, abi *linuxX64OwnerTokenLoweringABI) int {
	if abi == nil {
		return logical
	}
	return abi.contract.PhysicalParamSlots - backendImplicitSRetSlots(abi)
}

func physicalSourceValueBaseSlot(abi *linuxX64OwnerTokenLoweringABI) int {
	if abi == nil {
		return 0
	}
	return abi.contract.SourceValueBaseSlot - backendImplicitSRetSlots(abi)
}

func physicalMetadataLocalSlot(
	abi *linuxX64OwnerTokenLoweringABI,
	physicalSlot int,
) int {
	if abi == nil || physicalSlot < 0 {
		return physicalSlot
	}
	return physicalSlot - backendImplicitSRetSlots(abi)
}

func physicalCallABIDigest(abi *linuxX64OwnerTokenLoweringABI) string {
	if abi == nil {
		return ""
	}
	return abi.contract.Digest
}

func logicalCallABIDigest(abi *linuxX64OwnerTokenLoweringABI) string {
	if abi == nil {
		return ""
	}
	return abi.contract.LogicalDigest
}

func deriveLinuxX64OwnerTokenLoweringABI(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	target string,
	enabled bool,
) (*linuxX64OwnerTokenLoweringABI, error) {
	return deriveOwnerTokenABI(name, sig, types, descriptors, target, enabled, false)
}

func deriveProgramCallABI(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	target string,
	enabled bool,
	functions map[string]semantics.FuncSig,
) (*linuxX64OwnerTokenLoweringABI, error) {
	// This adapter is selected only by programs that link the browser engine host.
	// The backend separately checks the concrete import and memory call metadata.
	var webMemory bool
	if target == "wasm32-web" {
		bridge := functions["lib.platform.web.host.tetra_surface_web"]
		webMemory = bridge.Extern == "tetra_surface_web" &&
			bridge.ParamSlots == 6 && bridge.ReturnSlots == 1 && !bridge.Variadic
	}
	return deriveOwnerTokenABI(name, sig, types, descriptors, target, enabled, webMemory)
}

func deriveOwnerTokenABI(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	target string,
	enabled bool,
	webMemory bool,
) (*linuxX64OwnerTokenLoweringABI, error) {
	requiresMemDomain := functionRequiresMemoryDomain(sig)
	requiresPrivacyContext := functionRequiresPrivacyContext(sig)
	requiresOwnerTokenAdapter := enabled && functionRequiresOwnerTokenAdapter(sig)
	// The Web linker defines memory 0 in each instance. No argument selects a domain.
	implicitDomain := !requiresOwnerTokenAdapter &&
		(webMemory || target == "linux-x86" || target == "linux-x32")
	if target != "" && target != "linux-x64" &&
		(requiresMemDomain || requiresPrivacyContext || requiresOwnerTokenAdapter) &&
		(requiresPrivacyContext || !implicitDomain) {
		if !requiresPrivacyContext {
			return nil, fmt.Errorf(
				("lower: target %q has no physical adapter for hidden Memory or " +
					"owner-token CallABI v3"),
				target,
			)
		}
		return nil, fmt.Errorf(
			("lower: target %q has no physical adapter for hidden Memory, privacy, or " +
				"owner-token CallABI v3"),
			target,
		)
	}
	if target != "linux-x64" ||
		(!enabled && !requiresMemDomain && !requiresPrivacyContext) {
		return nil, nil
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(
		name,
		sig,
		types,
		descriptors,
		enabled,
	)
	if err != nil {
		return nil, err
	}
	if abi == nil {
		return nil, nil
	}
	return &linuxX64OwnerTokenLoweringABI{contract: *abi}, nil
}

func functionRequiresPrivacyContext(sig semantics.FuncSig) bool {
	for _, effect := range sig.Effects {
		if effect == "privacy" {
			return true
		}
	}
	return false
}

func functionRequiresMemoryDomain(sig semantics.FuncSig) bool {
	for _, effect := range sig.Effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

func functionRequiresOwnerTokenAdapter(sig semantics.FuncSig) bool {
	for _, descriptor := range sig.ParamReleaseDescriptors {
		if descriptor != nil {
			return true
		}
	}
	return sig.ReturnReleaseDescriptor != nil && sig.ReturnOwnership != "borrow" ||
		sig.ThrowReleaseDescriptor != nil
}

func shiftCheckedFuncLocalsForCallABIV3(
	fn semantics.CheckedFunc,
	abi *linuxX64OwnerTokenLoweringABI,
	releaseFn *canonicalReleaseFunction,
) semantics.CheckedFunc {
	if abi == nil {
		return fn
	}
	totalHidden := physicalParamSlots(fn.ParamSlots, abi) - fn.ParamSlots
	sourceShift := physicalSourceValueBaseSlot(abi)
	if totalHidden <= 0 && sourceShift <= 0 {
		return fn
	}
	locals := make(map[string]semantics.LocalInfo, len(fn.Locals))
	for name, local := range fn.Locals {
		if local.Base < fn.ParamSlots {
			local.Base += sourceShift
		} else {
			local.Base += totalHidden
		}
		locals[name] = local
	}
	fn.Locals = locals
	fn.LocalSlots += totalHidden
	releaseFn.shiftValueLocalsForCallABIV3(
		fn.ParamSlots,
		totalHidden,
		sourceShift,
	)
	return fn
}

func (l *lowerer) emitMemoryCallABIV3Binding(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil || !abi.contract.RequiresMemDomain {
		return nil
	}
	if l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 {
		return fmt.Errorf(
			"%s: CallABI v3 call %q has no authenticated caller memory binding",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	l.emit(ir.IRInstr{
		Kind:  ir.IRLoadLocal,
		Local: l.memoryDomainLocal,
		Pos:   call.At,
	})
	l.emit(ir.IRInstr{
		Kind:  ir.IRLoadLocal,
		Local: l.allocatorAuthorityLocal,
		Pos:   call.At,
	})
	return nil
}

func (l *lowerer) emitMemoryRawPointerBoundsCallABIV3(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
	args []frontend.Expr,
) error {
	if abi == nil || len(abi.contract.RawPointerBounds) == 0 {
		return nil
	}
	for _, bounds := range abi.contract.RawPointerBounds {
		if bounds.ParamIndex < 0 || bounds.ParamIndex >= len(args) {
			return fmt.Errorf(
				("%s: CallABI v3 call %q cannot transport exact raw pointer " +
					"bounds for hidden parameter %d"),
				frontend.FormatPos(call.At),
				call.Name,
				bounds.ParamIndex,
			)
		}
		binding, ok := l.memoryRawBorrowForExprSlot(
			args[bounds.ParamIndex],
			bounds.ValueSlot,
		)
		if !ok || binding.BaseLocal < 0 || binding.UsableLocal < 0 {
			return fmt.Errorf(
				("%s: CallABI v3 call %q cannot resolve exact raw pointer " +
					"bounds for parameter %d value slot %d"),
				frontend.FormatPos(call.At),
				call.Name,
				bounds.ParamIndex,
				bounds.ValueSlot,
			)
		}
		l.emit(ir.IRInstr{
			Kind:  ir.IRLoadLocal,
			Local: binding.BaseLocal,
			Pos:   call.At,
		})
		l.emit(ir.IRInstr{
			Kind:  ir.IRLoadLocal,
			Local: binding.UsableLocal,
			Pos:   call.At,
		})
	}
	return nil
}

func (l *lowerer) emitPrivacyCallABIV3Context(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil || !abi.contract.RequiresPrivacyContext {
		return nil
	}
	if l.privacyContextBaseLocal < 0 {
		return fmt.Errorf(
			"%s: CallABI v3 call %q has no authenticated caller privacy context",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	for slot := 0; slot < callabi.LinuxX64PrivacyContextSlotCountV3; slot++ {
		l.emit(ir.IRInstr{
			Kind:  ir.IRLoadLocal,
			Local: l.privacyContextBaseLocal + slot,
			Pos:   call.At,
		})
	}
	return nil
}

func (l *lowerer) installLinuxX64ParamRawPointerBounds(
	fn semantics.CheckedFunc,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil {
		return nil
	}
	sourceBase := physicalSourceValueBaseSlot(abi)
	for _, bounds := range abi.contract.RawPointerBounds {
		if bounds.ParamIndex < 0 || bounds.ParamIndex >= len(fn.Decl.Params) {
			return fmt.Errorf(
				"lower: function %q raw pointer bounds parameter index is invalid",
				fn.Name,
			)
		}
		param := fn.Decl.Params[bounds.ParamIndex]
		info, ok := fn.Locals[param.Name]
		if !ok || bounds.ValueSlot < 0 || bounds.ValueSlot >= info.SlotCount {
			return fmt.Errorf(
				("lower: function %q raw pointer bounds parameter %q value " +
					"slot %d is invalid"),
				fn.Name,
				param.Name,
				bounds.ValueSlot,
			)
		}
		baseLocal := physicalMetadataLocalSlot(abi, bounds.BaseSlot)
		usableLocal := physicalMetadataLocalSlot(abi, bounds.UsableSlot)
		if baseLocal < callabi.LinuxX64MemoryBindingSlotCountV3 ||
			usableLocal != baseLocal+1 || usableLocal >= sourceBase {
			return fmt.Errorf(
				"lower: function %q raw pointer bounds prefix is invalid",
				fn.Name,
			)
		}
		l.memoryRawBorrowLocals[info.Base+bounds.ValueSlot] = memoryRawBorrowBindingV1{
			BaseLocal:   baseLocal,
			UsableLocal: usableLocal,
		}
	}
	return nil
}

func (l *lowerer) memoryRawBorrowForExprSlot(
	expr frontend.Expr,
	valueSlot int,
) (memoryRawBorrowBindingV1, bool) {
	if valueSlot < 0 {
		return memoryRawBorrowBindingV1{}, false
	}
	if valueSlot == 0 {
		if binding, ok := l.memoryRawBorrowForExpr(expr); ok {
			return binding, true
		}
	}
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		info, ok := l.locals[value.Name]
		if !ok || valueSlot >= info.SlotCount {
			return memoryRawBorrowBindingV1{}, false
		}
		binding, ok := l.memoryRawBorrowLocals[info.Base+valueSlot]
		return binding, ok
	case *frontend.FieldAccessExpr:
		target, err := l.resolveLValue(value)
		if err != nil || valueSlot >= target.SlotCount {
			return memoryRawBorrowBindingV1{}, false
		}
		binding, ok := l.memoryRawBorrowLocals[target.Base+valueSlot]
		return binding, ok
	case *frontend.StructLitExpr:
		info := l.types[value.Type.Name]
		if info == nil || info.Kind != semantics.TypeStruct {
			return memoryRawBorrowBindingV1{}, false
		}
		for _, field := range value.Fields {
			fieldInfo, ok := info.FieldMap[field.Name]
			if !ok || valueSlot < fieldInfo.Offset ||
				valueSlot >= fieldInfo.Offset+fieldInfo.SlotCount {
				continue
			}
			return l.memoryRawBorrowForExprSlot(
				field.Value,
				valueSlot-fieldInfo.Offset,
			)
		}
	case *frontend.CallExpr:
		typeName, caseInfo, ok := l.resolveEnumCaseConstructor(value)
		if !ok || l.types[typeName] == nil {
			return memoryRawBorrowBindingV1{}, false
		}
		offset := 1
		for index, arg := range value.Args {
			if index >= len(caseInfo.PayloadSlots) {
				return memoryRawBorrowBindingV1{}, false
			}
			slots := caseInfo.PayloadSlots[index]
			if valueSlot >= offset && valueSlot < offset+slots {
				return l.memoryRawBorrowForExprSlot(arg, valueSlot-offset)
			}
			offset += slots
		}
	case *frontend.MatchExpr:
		info, ok := l.locals[value.ResultLocal]
		if !ok || valueSlot >= info.SlotCount {
			return memoryRawBorrowBindingV1{}, false
		}
		binding, ok := l.memoryRawBorrowLocals[info.Base+valueSlot]
		return binding, ok
	}
	return memoryRawBorrowBindingV1{}, false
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
	for _, token := range abi.contract.ParamTokenSlots {
		if token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 &&
			token.Lane.Site != callabi.OwnerTokenLaneSiteInoutV1 {
			return fmt.Errorf(
				"lower: function %q inout owner-token transport is not yet supported",
				fn.Name,
			)
		}
		if token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 {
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
		name := fn.Decl.Params[index].Name
		if token.Lane.LeafPath != "" {
			name += "." + strings.ReplaceAll(token.Lane.LeafPath, "/", ".")
		}
		l.islandSliceOwnerTokens[name] =
			physicalMetadataLocalSlot(abi, token.Slot)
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
	entryByParam := make(map[int][]canonicalReleaseBinding)
	for _, binding := range f.bindings {
		if !binding.entry {
			continue
		}
		index := checkedParamIndexByName(fn, binding.localName)
		if index < 0 {
			return canonicalReleaseUnsupported(
				f.name,
				"entry metadata parameter binding",
			)
		}
		entryByParam[index] = append(entryByParam[index], binding)
	}
	type laneKey struct {
		param int
		kind  callabi.OwnerTokenLaneKindV1
		path  string
		word  uint32
	}
	lanes := make(map[laneKey]int, len(abi.contract.ParamTokenSlots))
	for _, slot := range abi.contract.ParamTokenSlots {
		lane := slot.Lane
		if lane.Site != callabi.OwnerTokenLaneSiteParamV1 &&
			lane.Site != callabi.OwnerTokenLaneSiteInoutV1 {
			return canonicalReleaseUnsupported(
				f.name,
				"inout entry metadata transport",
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
		lanes[key] = physicalMetadataLocalSlot(abi, slot.Slot)
	}
	used := make(map[laneKey]struct{}, len(lanes))
	paramIndexes := make([]int, 0, len(entryByParam))
	for paramIndex := range entryByParam {
		paramIndexes = append(paramIndexes, paramIndex)
	}
	sort.Ints(paramIndexes)
	for _, paramIndex := range paramIndexes {
		for _, binding := range entryByParam[paramIndex] {
			for _, token := range binding.binding.Tokens {
				key := laneKey{
					param: paramIndex,
					kind:  callabi.OwnerTokenLaneAuthorityV1,
					path:  token.LeafPath,
				}
				if _, suffix, found := strings.Cut(binding.localName, "."); found &&
					!binding.composite {
					if binding.guardedParam != nil {
						key.path = binding.guardedParam.lanePath
					} else {
						key.path = strings.ReplaceAll(suffix, ".", "/")
					}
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
	}
	for key, local := range lanes {
		if _, found := used[key]; found || key.param < 0 || key.param >= len(fn.Decl.Params) {
			continue
		}
		param := fn.Decl.Params[key.param]
		if param.Ownership == "consume" ||
			key.kind != callabi.OwnerTokenLaneAuthorityV1 {
			continue
		}
		name := param.Name
		if key.path != "" {
			name += "." + strings.ReplaceAll(key.path, "/", ".")
		}
		l.islandSliceOwnerTokens[name] = local
		used[key] = struct{}{}
	}
	if len(used) != len(lanes) {
		return canonicalReleaseUnsupported(
			f.name,
			"unbound physical entry metadata lane",
		)
	}
	for id, binding := range f.bindings {
		if !binding.composite || !binding.entry {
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

// checkedParamIndexByName finds the parameter a release binding sits on.
//
// The name is usually a parameter's own. It is a field path -- `box.bytes` --
// when the parameter is a consumed aggregate: the claim sits on one field
// inside it, so the release plan binds the field, while the owner token that
// carries the claim still arrives in the aggregate's own entry lane. Cutting
// at the first `.` is what maps one to the other; a name with no `.` is
// unchanged by it.
func checkedParamIndexByName(fn semantics.CheckedFunc, name string) int {
	if fn.Decl == nil {
		return -1
	}
	root, _, inside := strings.Cut(name, ".")
	if inside && root != "" {
		name = root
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
	for _, token := range abi.contract.ParamTokenSlots {
		index := token.Lane.ParamIndex
		if (token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 &&
			token.Lane.Site != callabi.OwnerTokenLaneSiteInoutV1) ||
			token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			index < 0 || index >= len(call.Args) {
			return fmt.Errorf(
				"%s: unsupported physical owner-token input for %q",
				frontend.FormatPos(call.At),
				call.Name,
			)
		}
		sig := l.funcs[call.Name]
		if token.Lane.Site == callabi.OwnerTokenLaneSiteInoutV1 && index < len(sig.ParamTypes) &&
			semantics.InoutOwnedReleaseWritebackV1(sig, index) {
			typeName := sig.ParamTypes[index]
			path := ""
			directory := false
			if field, carrier := semantics.ManagedBackingInoutField(sig, index, l.types); carrier {
				typeName, path = field.TypeName, field.Name
				if sig.ManagedBackingDirectory != "" && token.Lane.LeafPath == sig.ManagedBackingDirectory {
					typeName, path = "[]i32", sig.ManagedBackingDirectory
					directory = true
				}
			}
			if _, managed := semantics.CollectionRecordWidth(typeName, l.types); managed || directory {
				if token.Lane.LeafPath != path {
					return lowerUnsupportedError(call.At, "managed inout token has the wrong field")
				}
				local, err := l.managedInoutCallToken(call, index, path, typeName)
				if err != nil {
					return err
				}
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
				continue
			}
		}
		local, ok := l.aggregateLeafOwnerTokenV1(call.Args[index], token.Lane.LeafPath)
		if !ok && index < len(sig.ParamTypes) {
			var zero bool
			local, ok, zero = l.erasedClosureCallTokenV8(
				call.Args[index], sig.ParamTypes[index], token.Lane.LeafPath)
			if ok && zero {
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
				continue
			}
		}
		if !ok {
			local, ok = l.consumedAggregateFieldOwnerTokenV1(call.Args[index])
		}
		if !ok {
			sig, known := l.funcs[call.Name]
			if known && index < len(sig.ParamTypes) &&
				index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "consume" &&
				l.nestedConsumedParamInactiveTokenV2(call, call.Args[index],
					sig.ParamTypes[index], token.Lane.LeafPath) {
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
				continue
			}
		}
		if !ok {
			sig, known := l.funcs[call.Name]
			if known && index < len(sig.ParamOwnership) &&
				sig.ParamOwnership[index] != "consume" {
				// Non-consuming arguments can carry views. No release claim
				// is created for a zero metadata token in the receiving frame.
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
				continue
			}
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

// An identity-only inout call can leave a legacy view token under this name.
// A managed writeback must pass the current checked release binding instead.
func (l *lowerer) managedInoutCallToken(
	call *frontend.CallExpr, index int, field string, typeName string,
) (int, error) {
	f := l.canonicalRelease
	root, direct := islandLocalPath(call.Args[index])
	if f != nil && direct {
		path := joinIslandSlicePath(root, field)
		descriptor, err := semantics.OwnedAllocationDescriptorIDV1(typeName)
		if err != nil {
			return 0, err
		}
		local := -1
		for _, plan := range f.consumeBySource[releaseSource(call.At)] {
			binding, token, found := f.bindingForRef(releasePlanIRRef(plan))
			if !found || binding.localName != path || binding.local < 0 ||
				binding.slots != 2 || binding.storage != canonicalReleaseStorageAllocation ||
				binding.binding.TypeName != typeName || binding.binding.DescriptorID != descriptor ||
				f.operations[plan.ActionID].Kind != plir.OpCall {
				continue
			}
			if local >= 0 {
				return 0, canonicalReleaseUnsupported(f.name, "ambiguous managed inout call token")
			}
			local = token
		}
		if local >= 0 {
			l.islandSliceOwnerTokens[path] = local
			return local, nil
		}
	}
	return 0, lowerUnsupportedError(call.At, "managed inout call has no exact owner token")
}

// consumedAggregateFieldOwnerTokenV1 finds the owner token a consumed
// aggregate argument carries.
//
// The argument names the struct; the token was registered under the field
// inside it, because that is where the allocation lives and what the release
// plan bound. One owned field is the whole shape the consume sink admits, so
// exactly one registration under `box.` is an answer here -- none means this
// argument carries no claim, and more than one means a shape no proof on
// either side has spoken for.
func (l *lowerer) consumedAggregateFieldOwnerTokenV1(
	expr frontend.Expr,
) (int, bool) {
	path, named := islandLocalPath(expr)
	if !named || path == "" {
		return 0, false
	}
	return l.canonicalRelease.ownerTokenLocalForAggregateFieldV1(path)
}

func (l *lowerer) captureLinuxX64CallResultOwnerToken(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	return l.captureLinuxX64CallResultOwnerTokenTo(call, abi, 0, false)
}

func (l *lowerer) normalizeLinuxX64ThrowCallResultV3(
	call *frontend.CallExpr,
	sig semantics.FuncSig,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil || !abi.contract.Throws {
		return nil
	}
	successSlots, errorSlots, compact, err := throwingLayout(
		sig.ReturnType,
		sig.ThrowsType,
		l.types,
	)
	if err != nil {
		return err
	}
	if abi.contract.InoutValueSlots != 0 ||
		abi.contract.ResultSlotCount != len(abi.contract.ResultSlots) ||
		abi.contract.ResultSlotCount == 0 ||
		abi.contract.StatusSlot != abi.contract.ResultSlotCount-1 {
		return fmt.Errorf(
			"%s: noncanonical throwing CallABI v3 result layout for %q",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	physicalBase := l.allocScratchSlots(abi.contract.ResultSlotCount)
	for index := abi.contract.ResultSlotCount - 1; index >= 0; index-- {
		l.emit(ir.IRInstr{
			Kind:  ir.IRStoreLocal,
			Local: physicalBase + index,
			Pos:   call.At,
		})
	}
	resultValues := make([]int, 0, successSlots)
	errorValues := make([]int, 0, errorSlots)
	resultTokens := make([]int, 0, 1)
	resultLeafTokens := make(map[string]int)
	errorTokens := make([]int, 0, 1)
	statusLocal := -1
	for index, slot := range abi.contract.ResultSlots {
		if slot.Slot != index {
			return fmt.Errorf(
				"%s: noncanonical throwing CallABI v3 slot numbering for %q",
				frontend.FormatPos(call.At),
				call.Name,
			)
		}
		local := physicalBase + index
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			resultValues = append(resultValues, local)
		case callabi.LinuxX64SlotResultTokenV2:
			resultTokens = append(resultTokens, local)
			if slot.Token == nil {
				return fmt.Errorf(
					"%s: throwing CallABI v3 result token has no leaf identity for %q",
					frontend.FormatPos(call.At), call.Name,
				)
			}
			path := strings.ReplaceAll(slot.Token.LeafPath, "/", ".")
			if _, exists := resultLeafTokens[path]; exists {
				return fmt.Errorf(
					"%s: duplicate throwing result token leaf for %q",
					frontend.FormatPos(call.At), call.Name,
				)
			}
			resultLeafTokens[path] = local
		case callabi.LinuxX64SlotErrorValueV2:
			errorValues = append(errorValues, local)
		case callabi.LinuxX64SlotErrorTokenV2:
			errorTokens = append(errorTokens, local)
		case callabi.LinuxX64SlotStatusV2:
			if statusLocal >= 0 || index != abi.contract.StatusSlot {
				return fmt.Errorf(
					"%s: throwing CallABI v3 status is not last for %q",
					frontend.FormatPos(call.At),
					call.Name,
				)
			}
			statusLocal = local
		default:
			return fmt.Errorf(
				"%s: unsupported throwing CallABI v3 slot %q for %q",
				frontend.FormatPos(call.At),
				slot.Kind,
				call.Name,
			)
		}
	}
	if len(resultValues) != successSlots || len(errorValues) != errorSlots ||
		len(errorTokens) > 1 || statusLocal < 0 {
		return fmt.Errorf(
			"%s: throwing CallABI v3 value/token shape mismatch for %q",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	if len(resultTokens) == 1 {
		l.callResultOwnerTokens[call] = resultTokens[0]
	}
	_, hasRootResultToken := resultLeafTokens[""]
	if len(resultTokens) > 1 && hasRootResultToken {
		return fmt.Errorf(
			"%s: throwing aggregate result mixes root and leaf authority for %q",
			frontend.FormatPos(call.At), call.Name,
		)
	}
	if len(resultTokens) > 1 || (len(resultTokens) == 1 && !hasRootResultToken) {
		if l.callResultLeafOwnerTokens == nil {
			l.callResultLeafOwnerTokens = make(map[*frontend.CallExpr]map[string]int)
		}
		l.callResultLeafOwnerTokens[call] = resultLeafTokens
	}
	if len(errorTokens) == 1 {
		l.callErrorOwnerTokens[call] = errorTokens[0]
	}
	if !compact {
		for _, local := range resultValues {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
		}
		for _, local := range errorValues {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: call.At})
		return nil
	}
	if successSlots != 1 || errorSlots != 1 || sig.ReturnSlots != 2 {
		return fmt.Errorf(
			"%s: invalid compact throwing source layout for %q",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	selectedLocal := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: errorValues[0], Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: selectedLocal, Pos: call.At})
	successLabel := l.newLabel()
	selectedLabel := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: successLabel, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: selectedLabel, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: successLabel, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultValues[0], Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: selectedLocal, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: selectedLabel, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: selectedLocal, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: call.At})
	return nil
}

func (l *lowerer) captureLinuxX64CallResultOwnerTokenTo(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
	tokenLocal int,
	hasTokenLocal bool,
) error {
	if handled, err := l.captureAggregateCallTokensV1(call, abi); handled {
		if err != nil {
			return err
		}
		capturedLocal, captured := l.callResultOwnerTokens[call]
		if hasTokenLocal && captured && capturedLocal != tokenLocal {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: capturedLocal, Pos: call.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: call.At})
			l.callResultOwnerTokens[call] = tokenLocal
		}
		return nil
	}
	if capturedLocal, captured := l.callResultOwnerTokens[call]; captured {
		if hasTokenLocal && capturedLocal != tokenLocal {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: capturedLocal, Pos: call.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: call.At})
			l.callResultOwnerTokens[call] = tokenLocal
		}
		return nil
	}
	if leaves := l.callResultLeafOwnerTokens[call]; len(leaves) > 1 {
		if hasTokenLocal {
			sourceLocal, err := l.throwingResultLeafForTokenLocalV3(
				call, tokenLocal, leaves,
			)
			if err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceLocal, Pos: call.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: call.At})
		}
		return nil
	}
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
	for _, slot := range abi.contract.ResultSlots {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 {
			resultTokens++
		}
	}
	if resultTokens == 0 {
		return nil
	}
	if resultTokens != 1 || len(abi.contract.ResultSlots) == 0 ||
		abi.contract.ResultSlots[len(abi.contract.ResultSlots)-1].Kind !=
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

func (l *lowerer) throwingResultLeafForTokenLocalV3(
	call *frontend.CallExpr, tokenLocal int, leaves map[string]int,
) (int, error) {
	if l.canonicalRelease == nil {
		return 0, fmt.Errorf(
			"%s: aggregate result has no canonical release binding",
			frontend.FormatPos(call.At),
		)
	}
	source := releaseSource(call.At)
	paths := make([]string, 0, len(leaves))
	for path := range leaves {
		if path != "" {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	produced := canonicalProduceLeafBindingsV1(l.canonicalRelease, source, paths)
	matchedLocal := -1
	for _, path := range paths {
		binding, ok := produced[path]
		if !ok || l.canonicalRelease.tokenLocals[binding.tokenValueID] != tokenLocal {
			continue
		}
		local := leaves[path]
		if matchedLocal >= 0 && matchedLocal != local {
			return 0, fmt.Errorf(
				"%s: aggregate result release leaf is ambiguous",
				frontend.FormatPos(call.At),
			)
		}
		matchedLocal = local
	}
	if matchedLocal < 0 {
		return 0, fmt.Errorf(
			"%s: aggregate result release leaf is missing",
			frontend.FormatPos(call.At),
		)
	}
	return matchedLocal, nil
}

func (l *lowerer) emitLinuxX64ReturnOwnerToken(
	expr frontend.Expr,
	pos frontend.Position,
	transferTokenLocal int,
	hasTransferToken bool,
) error {
	if handled, err := l.emitAliasedAggregateReturnTokensV12(expr, pos); handled {
		return err
	}
	if handled, err := l.emitAggregateReturnTokensV1(expr, pos); handled {
		return err
	}
	if l.physicalOwnerTokenABI == nil {
		return nil
	}
	resultTokens := 0
	for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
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
	local, ok := 0, false
	if expr != nil {
		local, ok = l.islandSliceOwnerTokenForExpr(expr)
	}
	if hasTransferToken {
		if ok && local != transferTokenLocal {
			return fmt.Errorf(
				"%s: physical and canonical return owner tokens disagree",
				frontend.FormatPos(pos),
			)
		}
		local = transferTokenLocal
		ok = true
	}
	if !ok {
		return fmt.Errorf(
			"%s: cannot resolve physical owner token for returned value",
			frontend.FormatPos(pos),
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: pos})
	return nil
}

func (l *lowerer) hasLinuxX64PhysicalThrowLayoutV3() bool {
	return l != nil && l.physicalOwnerTokenABI != nil &&
		l.physicalOwnerTokenABI.contract.Throws
}

func (l *lowerer) physicalThrowTokenCountV3(
	kind callabi.LinuxX64ReturnSlotKindV2,
) int {
	if !l.hasLinuxX64PhysicalThrowLayoutV3() {
		return 0
	}
	count := 0
	for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
		if slot.Kind == kind {
			count++
		}
	}
	return count
}

func (l *lowerer) emitLinuxX64ThrowOwnerTokenV3(
	kind callabi.LinuxX64ReturnSlotKindV2,
	expr frontend.Expr,
	pos frontend.Position,
	transferTokenLocal int,
	hasTransferToken bool,
) (int, bool, error) {
	count := l.physicalThrowTokenCountV3(kind)
	if count == 0 {
		return 0, false, nil
	}
	if count != 1 {
		return 0, false, fmt.Errorf(
			"%s: multiple physical %s lanes are not yet supported",
			frontend.FormatPos(pos),
			kind,
		)
	}
	local, ok := 0, false
	if expr != nil {
		local, ok = l.islandSliceOwnerTokenForExpr(expr)
	}
	if hasTransferToken {
		if ok && local != transferTokenLocal {
			return 0, false, fmt.Errorf(
				"%s: physical and canonical throw owner tokens disagree",
				frontend.FormatPos(pos),
			)
		}
		local = transferTokenLocal
		ok = true
	}
	if !ok {
		return 0, false, fmt.Errorf(
			"%s: cannot resolve physical owner token for %s",
			frontend.FormatPos(pos),
			kind,
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: pos})
	return local, true, nil
}

func (l *lowerer) emitLinuxX64ThrowSuccessLayoutV3(
	expr frontend.Expr,
	pos frontend.Position,
	transferTokenLocal int,
	hasTransferToken bool,
) (int, bool, error) {
	if !l.hasLinuxX64PhysicalThrowLayoutV3() {
		if !l.throwCompact {
			l.emitZeroSlots(l.throwErrorSlots, pos)
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		return transferTokenLocal, hasTransferToken, nil
	}
	abi := l.physicalOwnerTokenABI.contract
	if abi.ResultValueSlots != l.throwSuccessSlots ||
		abi.ErrorValueSlots != l.throwErrorSlots || abi.InoutValueSlots != 0 ||
		abi.StatusSlot != abi.ResultSlotCount-1 {
		return 0, false, fmt.Errorf(
			"%s: physical throwing result layout is not canonical",
			frontend.FormatPos(pos),
		)
	}
	if handled, err := l.emitAggregateExitTokensV1(
		expr, pos, callabi.LinuxX64SlotResultTokenV2,
	); handled {
		if err != nil {
			return 0, false, err
		}
		l.emitZeroSlots(l.throwErrorSlots, pos)
		l.emitZeroSlots(l.physicalThrowTokenCountV3(callabi.LinuxX64SlotErrorTokenV2), pos)
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		return transferTokenLocal, hasTransferToken, nil
	}
	tokenLocal, hasToken, err := l.emitLinuxX64ThrowOwnerTokenV3(
		callabi.LinuxX64SlotResultTokenV2,
		expr,
		pos,
		transferTokenLocal,
		hasTransferToken,
	)
	if err != nil {
		return 0, false, err
	}
	l.emitZeroSlots(l.throwErrorSlots, pos)
	l.emitZeroSlots(l.physicalThrowTokenCountV3(callabi.LinuxX64SlotErrorTokenV2), pos)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	return tokenLocal, hasToken, nil
}

func (l *lowerer) emitLinuxX64ThrowErrorPrefixV3(pos frontend.Position) error {
	if !l.hasLinuxX64PhysicalThrowLayoutV3() {
		if !l.throwCompact {
			l.emitZeroSlots(l.throwSuccessSlots, pos)
		}
		return nil
	}
	abi := l.physicalOwnerTokenABI.contract
	if abi.ResultValueSlots != l.throwSuccessSlots ||
		abi.ErrorValueSlots != l.throwErrorSlots || abi.InoutValueSlots != 0 ||
		abi.StatusSlot != abi.ResultSlotCount-1 {
		return fmt.Errorf(
			"%s: physical throwing error layout is not canonical",
			frontend.FormatPos(pos),
		)
	}
	l.emitZeroSlots(l.throwSuccessSlots, pos)
	l.emitZeroSlots(l.physicalThrowTokenCountV3(callabi.LinuxX64SlotResultTokenV2), pos)
	return nil
}

func (l *lowerer) emitLinuxX64ThrowErrorSuffixV3(
	expr frontend.Expr,
	pos frontend.Position,
	transferTokenLocal int,
	hasTransferToken bool,
) (int, bool, error) {
	if !l.hasLinuxX64PhysicalThrowLayoutV3() {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
		return transferTokenLocal, hasTransferToken, nil
	}
	tokenLocal, hasToken, err := l.emitLinuxX64ThrowOwnerTokenV3(
		callabi.LinuxX64SlotErrorTokenV2,
		expr,
		pos,
		transferTokenLocal,
		hasTransferToken,
	)
	if err != nil {
		return 0, false, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
	return tokenLocal, hasToken, nil
}
