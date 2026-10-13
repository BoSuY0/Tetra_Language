package semantics

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const (
	MemoryLanguageSourceAPISchemaV1   = "tetra.memory.language.source-api.v1"
	MemoryLanguageSourceAPIDigestV1   = "adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634"
	MemoryLanguagePhysicalABISchemaV1 = "tetra.memory.language.physical-abi.v1"
	MemoryLanguagePhysicalABIDigestV1 = "ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867"
)

const MemoryLanguageSourceAPIPreimageV1 = "schema=tetra.memory.language.source-api.v1\n" +
	"scalar_source_sha256=c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e\n" +
	"statement|drop|consume_before_cleanup|returns_void\n" +
	"drop_glue|nothrow|noalloc|noblock|reverse_initialized_leaf_order|at_most_once\n" +
	"drop_glue|raw_Allocation=drop_begin_four_args_then_scrub_full_usable_then_drop_finish_four_args\n" +
	"drop_glue|implicit_CFG_exit_is_trusted_no_cap_cleanup|zero_local_record_after_finish\n" +
	"record|raw.Layout|bytes:Int|alignment:Int\n" +
	"opaque|raw.Allocator|affine|local_only|noncompare|nonserialize|not_SendableV1\n" +
	"opaque|raw.Allocation|move_only|single_owner|local_process|local_domain\n" +
	"opaque|raw.Allocation|noncompare|nonserialize|not_SendableV1\n" +
	"enum|raw.AllocateError|invalid_layout|resource_exhausted|os_error(detail_Int)\n" +
	"enum|raw.FreeError|capability_denied\n" +
	"enum|raw.FreeResult|freed|rejected(raw.Allocation,raw.FreeError)\n" +
	"func|core.memrt_allocator|mem:cap.mem|raw.Allocator|uses_mem|nothrow|no_runtime_call\n" +
	"func|core.allocate_raw|raw.Layout|borrow_raw.Allocator|mem:cap.mem|raw.Allocation\n" +
	"func|core.allocate_raw|throws_raw.AllocateError|uses_mem\n" +
	"func|core.borrow_raw|borrow_raw.Allocation|ptr|lexical_borrow_only|no_runtime_call\n" +
	"func|core.free_raw|consume_raw.Allocation|mem:cap.mem|raw.FreeResult|uses_mem\n" +
	"layout_rule|bytes_positive_Int|alignment_positive_power_of_two_1_to_16\n" +
	"allocator_rule|exact_hidden_binding_copy|cannot_select_domain|drop_zeroizes_only\n" +
	"allocator_storage_forbidden|global|Actor|Task|closure|coroutine|async|FFI|external\n" +
	"allocation_storage_forbidden|global|Actor_or_Task_payload_or_state|closure|coroutine|async|FFI|external\n" +
	"allocate_rule|provider_is_sole_writer_of_zeroed_out40\n" +
	"allocate_rule|provider_zeroes_full_usable_bytes_before_owner_publication\n" +
	"free_rule|capability_reject_pre_provider_returns_exact_live_owner\n" +
	"free_rule|rejected_owner_returns_only_to_same_call_frame|cannot_escape_or_transfer\n" +
	"free_rule|accepted_delegates_to_exact_raw_Allocation_drop_glue\n" +
	"free_rule|provider_begin_is_commit|post_begin_failure=fatal_exit_group_70\n" +
	"adoption_rule|foreign_or_interior_pointer_to_owner=forbidden\n" +
	"transfer_rule|Region_or_Island_typed_protocol_only|raw_Allocation_has_no_cross_owner_transfer\n"

func ValidateMemoryLanguageSourceAPIContractV1() error {
	digest := sha256.Sum256([]byte(MemoryLanguageSourceAPIPreimageV1))
	if hex.EncodeToString(digest[:]) != MemoryLanguageSourceAPIDigestV1 {
		return fmt.Errorf(
			"Memory language source API digest mismatch: got %x, want %s",
			digest,
			MemoryLanguageSourceAPIDigestV1,
		)
	}
	return nil
}

const (
	rawLayoutTypeName        = "raw.Layout"
	rawAllocatorTypeName     = "raw.Allocator"
	rawAllocationTypeName    = "raw.Allocation"
	rawAllocateErrorTypeName = "raw.AllocateError"
	rawFreeErrorTypeName     = "raw.FreeError"
	rawFreeResultTypeName    = "raw.FreeResult"
)

func installMemoryLanguageTypesV1(types map[string]*TypeInfo) {
	layout := makeStructTypeInfo(rawLayoutTypeName, []FieldInfo{
		{Name: "bytes", TypeName: "i32"},
		{Name: "alignment", TypeName: "i32"},
	})
	layout.Repr = frontend.StructReprC
	layout.CompilerOwned = true
	layout.UserConstructible = true
	layout.UserAssignable = true
	types[rawLayoutTypeName] = layout

	types[rawAllocatorTypeName] = &TypeInfo{
		Name:              rawAllocatorTypeName,
		Kind:              TypeOpaque,
		Public:            true,
		SlotCount:         2,
		RuntimeOwned:      true,
		UserConstructible: false,
		UserAssignable:    false,
		ActorSendable:     false,
		Opaque:            true,
		CompilerOwned:     true,
		Affine:            true,
	}
	types[rawAllocationTypeName] = &TypeInfo{
		Name:              rawAllocationTypeName,
		Kind:              TypeOpaque,
		Public:            true,
		SlotCount:         5,
		RuntimeOwned:      true,
		UserConstructible: false,
		UserAssignable:    false,
		ActorSendable:     false,
		Opaque:            true,
		CompilerOwned:     true,
		Affine:            true,
	}

	types[rawAllocateErrorTypeName] = makeMemoryEnumTypeInfoV1(
		rawAllocateErrorTypeName,
		[]memoryEnumCaseV1{
			{name: "invalid_layout"},
			{name: "resource_exhausted"},
			{name: "os_error", payloads: []string{"i32"}},
		},
		types,
	)
	types[rawFreeErrorTypeName] = makeMemoryEnumTypeInfoV1(
		rawFreeErrorTypeName,
		[]memoryEnumCaseV1{{name: "capability_denied"}},
		types,
	)
	freeResult := makeMemoryEnumTypeInfoV1(
		rawFreeResultTypeName,
		[]memoryEnumCaseV1{
			{name: "freed"},
			{name: "rejected", payloads: []string{rawAllocationTypeName, rawFreeErrorTypeName}},
		},
		types,
	)
	// The physical v1 representation packs the tag and FreeError code into one
	// eight-byte slot, followed by the five-slot MemoryRawAllocationV1 record.
	// This compiler-owned sum cannot be constructed by source, so the packed
	// result is introduced only by core.free_raw and destructured by its frozen
	// layout contract.
	freeResult.SlotCount = 6
	freeResult.RuntimeOwned = true
	freeResult.UserConstructible = false
	freeResult.UserAssignable = false
	freeResult.OwnerReturnSum = true
	types[rawFreeResultTypeName] = freeResult
}

type memoryEnumCaseV1 struct {
	name     string
	payloads []string
}

func makeMemoryEnumTypeInfoV1(
	name string,
	cases []memoryEnumCaseV1,
	types map[string]*TypeInfo,
) *TypeInfo {
	caseInfos := make([]EnumCaseInfo, 0, len(cases))
	caseMap := make(map[string]EnumCaseInfo, len(cases))
	maxPayloadSlots := 0
	for ordinal, spec := range cases {
		entry := EnumCaseInfo{
			Name:         spec.name,
			Ordinal:      int32(ordinal),
			PayloadTypes: append([]string(nil), spec.payloads...),
		}
		for _, payload := range spec.payloads {
			payloadInfo := types[payload]
			if payloadInfo == nil {
				panic("Memory language enum payload type is not installed: " + payload)
			}
			entry.PayloadSlots = append(entry.PayloadSlots, payloadInfo.SlotCount)
			entry.SlotCount += payloadInfo.SlotCount
		}
		if entry.SlotCount > maxPayloadSlots {
			maxPayloadSlots = entry.SlotCount
		}
		caseInfos = append(caseInfos, entry)
		caseMap[entry.Name] = entry
	}
	return &TypeInfo{
		Name:              name,
		Kind:              TypeEnum,
		Public:            true,
		SlotCount:         1 + maxPayloadSlots,
		EnumCases:         caseInfos,
		CaseMap:           caseMap,
		UserConstructible: true,
		UserAssignable:    true,
		ActorSendable:     false,
		CompilerOwned:     true,
	}
}

func isMemoryRawOwnerType(typeName string) bool {
	return typeName == rawAllocatorTypeName || typeName == rawAllocationTypeName
}

func isMemoryRawReleaseType(typeName string) bool {
	return isMemoryRawOwnerType(typeName) || typeName == rawFreeResultTypeName
}

func validateMemoryRawFunctionStorageV1(
	pos frontend.Position,
	name string,
	sig FuncSig,
	types map[string]*TypeInfo,
) error {
	if name != "core.free_raw" {
		for index, typeName := range sig.ParamTypes {
			if typeName != rawFreeResultTypeName {
				continue
			}
			return ownershipDiagnosticf(
				pos,
				("raw.FreeResult may only be handled in the direct core.free_raw " +
					"call frame; function '%s' parameter %d would transfer it"),
				name,
				index+1,
			)
		}
		if sig.ReturnType == rawFreeResultTypeName || sig.ThrowsType == rawFreeResultTypeName {
			return ownershipDiagnosticf(
				pos,
				("raw.FreeResult may only be handled in the direct core.free_raw " +
					"call frame; function '%s' cannot return or throw it"),
				name,
			)
		}
	}
	if !sig.Async {
		return nil
	}
	typeNames := append([]string(nil), sig.ParamTypes...)
	typeNames = append(typeNames, sig.ReturnType, sig.ThrowsType)
	for _, typeName := range typeNames {
		if rawOwner, ok := memoryRawContainedOwnerTypeV1(
			typeName,
			types,
			map[string]bool{},
		); ok {
			return ownershipDiagnosticf(
				pos,
				"raw Memory owner '%s' cannot be stored in async function '%s'",
				rawOwner,
				name,
			)
		}
	}
	return nil
}

func validateMemoryRawAsyncLocalsV1(
	pos frontend.Position,
	name string,
	sig FuncSig,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
) error {
	if !sig.Async {
		return nil
	}
	names := make([]string, 0, len(locals))
	for localName := range locals {
		names = append(names, localName)
	}
	sort.Strings(names)
	for _, localName := range names {
		local := locals[localName]
		if rawOwner, ok := memoryRawContainedOwnerTypeV1(
			local.TypeName,
			types,
			map[string]bool{},
		); ok {
			return ownershipDiagnosticf(
				pos,
				"raw Memory owner '%s' cannot be stored in async function '%s'",
				rawOwner,
				name,
			)
		}
	}
	return nil
}

func rejectUnboundMemoryRawRvalueV1(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	call := memoryRawRvalueCallV1(expr)
	if call == nil {
		return nil
	}
	resolved, err := resolveKnownCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return err
	}
	sig, ok := funcs[resolved]
	if !ok || !isMemoryRawReleaseType(sig.ReturnType) {
		return nil
	}
	if sig.ReturnType == rawFreeResultTypeName {
		return ownershipDiagnosticf(
			call.At,
			("raw.FreeResult rvalue requires a same-frame ownership target; " +
				"bind, match, or drop the result"),
		)
	}
	return ownershipDiagnosticf(
		call.At,
		("raw Memory owner rvalue requires an ownership target; bind, return, " +
			"consume, or drop the value directly"),
	)
}

func memoryRawRvalueCallV1(expr frontend.Expr) *frontend.CallExpr {
	switch value := expr.(type) {
	case *frontend.CallExpr:
		return value
	case *frontend.TryExpr:
		return memoryRawRvalueCallV1(value.X)
	case *frontend.AwaitExpr:
		return memoryRawRvalueCallV1(value.X)
	default:
		return nil
	}
}

const memoryRawRejectedOwnerPathSuffixV1 = ".$case1.payload0"

func rejectMemoryRawRejectedOwnerTransferV1(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	state *regionState,
) error {
	if !memoryRawRejectedOwnerExprV1(expr, locals, state) {
		return nil
	}
	return ownershipDiagnosticf(
		expr.Pos(),
		("raw.FreeResult.rejected owner cannot escape or transfer from the " +
			"core.free_raw call frame"),
	)
}

func memoryRawRejectedOwnerExprV1(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	state *regionState,
) bool {
	path, ok := resourcePathForExpr(expr)
	if !ok || path == "" || state == nil {
		return false
	}
	seen := map[string]bool{}
	for path != "" && !seen[path] {
		seen[path] = true
		if strings.HasSuffix(path, memoryRawRejectedOwnerPathSuffixV1) {
			root := strings.TrimSuffix(path, memoryRawRejectedOwnerPathSuffixV1)
			if local, exists := locals[root]; exists &&
				local.TypeName == rawFreeResultTypeName {
				return true
			}
		}
		source, alias := state.ownershipAliasSource(path)
		if !alias || source == path {
			break
		}
		path = source
	}
	return false
}

func transferMemoryRawOwnerLocalV1(
	target string,
	typeName string,
	expr frontend.Expr,
	types map[string]*TypeInfo,
	locals map[string]LocalInfo,
	state *regionState,
) error {
	if state == nil || target == "" {
		return nil
	}
	source, sourceKnown := resourcePathForExpr(expr)
	if typeName == rawFreeResultTypeName && sourceKnown && source != "" && source != target {
		if sourceLocal, ok := locals[source]; ok && sourceLocal.TypeName == rawFreeResultTypeName {
			return ownershipDiagnosticf(
				expr.Pos(),
				("raw.FreeResult cannot be transferred to another local; handle, " +
					"match, or drop it in the direct core.free_raw call frame"),
			)
		}
	}
	if !isMemoryRawOwnerType(typeName) {
		return nil
	}
	if err := rejectMemoryRawRejectedOwnerTransferV1(expr, locals, state); err != nil {
		return err
	}
	if !sourceKnown || source == "" || source == target {
		return nil
	}
	// Raw owners are affine values, not aliases. Consume the source before the
	// destination resource tree is rebound so bindResourceFromExpr installs a
	// distinct transferred identity while preserving parameter provenance.
	markConsumedResourceValue(source, typeName, types, state, expr.Pos())
	return nil
}

func memoryRawContainedOwnerTypeV1(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (string, bool) {
	typeName = strings.TrimSpace(typeName)
	if isMemoryRawReleaseType(typeName) {
		return typeName, true
	}
	if visiting[typeName] {
		return "", false
	}
	info := types[typeName]
	if info == nil {
		return "", false
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			if owner, ok := memoryRawContainedOwnerTypeV1(field.TypeName, types, visiting); ok {
				return owner, true
			}
		}
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if owner, ok := memoryRawContainedOwnerTypeV1(payload, types, visiting); ok {
					return owner, true
				}
			}
		}
	case TypeArray, TypeOptional, TypeSlice:
		return memoryRawContainedOwnerTypeV1(info.ElemType, types, visiting)
	}
	return "", false
}

// memoryRawViewConstructorV1 names the constructors that build a slice view
// over raw memory from a pointer, a length and the mem capability.
func memoryRawViewConstructorV1(name string) bool {
	switch name {
	case "core.raw_slice_u8_from_parts", "core.raw_slice_u16_from_parts",
		"core.raw_slice_i32_from_parts", "core.raw_slice_bool_from_parts":
		return true
	default:
		return false
	}
}

// memoryRawBorrowedViewOperandAllowedV1 lets a pointer borrowed from a live
// raw.Allocation reach a raw view constructor on the canonical lane. The view
// takes the pointer's borrow region, so it stays a borrow of the allocation:
// it cannot outlive, release or escape the owner. A pointer derived through
// ptr_add carries no region and stays refused.
func memoryRawBorrowedViewOperandAllowedV1(
	callName string,
	paramIndex int,
	borrowedOwner string,
	locals map[string]LocalInfo,
	state *regionState,
) bool {
	if !stateCanonicalReleaseV1(state) || paramIndex != 0 ||
		!memoryRawViewConstructorV1(callName) {
		return false
	}
	local, ok := locals[borrowedOwner]
	return ok && local.TypeName == rawAllocationTypeName
}

func memoryRawBorrowedPointerOperandAllowedV1(
	callName string,
	paramIndex int,
	borrowedOwner string,
	locals map[string]LocalInfo,
) bool {
	_, ok := locals[borrowedOwner]
	if !ok || paramIndex != 0 {
		return false
	}
	switch callName {
	case "core.ptr_add",
		"core.load_i32", "core.store_i32",
		"core.load_u8", "core.store_u8",
		"core.load_ptr", "core.store_ptr", "core.store_arch_ptr",
		"core.mmio_read_i32", "core.mmio_write_i32":
		return true
	default:
		return false
	}
}
