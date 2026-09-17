package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// The names below are compiler-owned. They are part of the frozen Memory v1
// source prelude, even though the parser does not expose an opaque/affine
// declaration form.
const (
	memoryRawLayoutType         = "raw.Layout"
	memoryRawAllocatorType      = "raw.Allocator"
	memoryRawAllocationType     = "raw.Allocation"
	memoryRawAllocateErrorType  = "raw.AllocateError"
	memoryRawFreeErrorType      = "raw.FreeError"
	memoryRawFreeResultType     = "raw.FreeResult"
	memoryRawAllocatorIntrinsic = "core.memrt_allocator"
	memoryRawAllocateIntrinsic  = "core.allocate_raw"
	memoryRawBorrowIntrinsic    = "core.borrow_raw"
	memoryRawFreeIntrinsic      = "core.free_raw"
)

const (
	memoryRawKindLayout     = "layout"
	memoryRawKindAllocator  = "allocator"
	memoryRawKindAllocation = "allocation"
	memoryRawKindAllocError = "allocate_error"
	memoryRawKindFreeError  = "free_error"
	memoryRawKindFreeResult = "free_result"
)

var memoryRawPreludeTypes = map[string]struct{}{
	memoryRawLayoutType:        {},
	memoryRawAllocatorType:     {},
	memoryRawAllocationType:    {},
	memoryRawAllocateErrorType: {},
	memoryRawFreeErrorType:     {},
	memoryRawFreeResultType:    {},
}

var memoryRawPreludeIntrinsics = map[string]struct{}{
	memoryRawAllocatorIntrinsic: {},
	memoryRawAllocateIntrinsic:  {},
	memoryRawBorrowIntrinsic:    {},
	memoryRawFreeIntrinsic:      {},
}

// addMemoryRawPreludeTypes installs the source-level shape of Memory v1. The
// physical packing of these values is owned by runtimeabi/callabi; these
// semantic SlotCount values describe source ownership and pattern paths.
func addMemoryRawPreludeTypes(types map[string]*TypeInfo) {
	layout := makeStructTypeInfo(memoryRawLayoutType, []FieldInfo{
		{Name: "bytes", TypeName: "i32"},
		{Name: "alignment", TypeName: "i32"},
	})
	layout.Repr = frontend.StructReprC
	layout.MemoryRawKind = memoryRawKindLayout
	layout.MemoryRawPhysicalSlots = 2
	layout.UserConstructible = true
	layout.UserAssignable = true
	layout.ActorSendable = true
	types[memoryRawLayoutType] = layout

	allocator := &TypeInfo{
		Name:                   memoryRawAllocatorType,
		Kind:                   TypeStruct,
		Public:                 true,
		Repr:                   frontend.StructReprC,
		SlotCount:              2,
		RuntimeOwned:           true,
		UserConstructible:      false,
		UserAssignable:         false,
		ActorSendable:          false,
		MemoryRawKind:          memoryRawKindAllocator,
		MemoryRawPhysicalSlots: 2,
	}
	// The allocator is opaque. An empty field map is intentional: field
	// selection and struct construction must fail closed.
	allocator.Fields = nil
	allocator.FieldMap = nil
	types[memoryRawAllocatorType] = allocator

	allocation := &TypeInfo{
		Name:                   memoryRawAllocationType,
		Kind:                   TypeStruct,
		Public:                 true,
		Repr:                   frontend.StructReprC,
		SlotCount:              5,
		RuntimeOwned:           true,
		UserConstructible:      false,
		UserAssignable:         false,
		ActorSendable:          false,
		MemoryRawKind:          memoryRawKindAllocation,
		MemoryRawPhysicalSlots: 5,
	}
	allocation.Fields = nil
	allocation.FieldMap = nil
	types[memoryRawAllocationType] = allocation

	types[memoryRawAllocateErrorType] = memoryRawEnumTypeInfo(
		memoryRawAllocateErrorType,
		memoryRawKindAllocError,
		[]EnumCaseInfo{
			{Name: "invalid_layout", Ordinal: 0},
			{Name: "resource_exhausted", Ordinal: 1},
			{
				Name:         "os_error",
				Ordinal:      2,
				PayloadTypes: []string{"i32"},
				PayloadSlots: []int{1},
				SlotCount:    1,
			},
		},
	)
	types[memoryRawFreeErrorType] = memoryRawEnumTypeInfo(
		memoryRawFreeErrorType,
		memoryRawKindFreeError,
		[]EnumCaseInfo{{Name: "capability_denied", Ordinal: 0}},
	)
	freeResult := memoryRawEnumTypeInfo(
		memoryRawFreeResultType,
		memoryRawKindFreeResult,
		[]EnumCaseInfo{
			{Name: "freed", Ordinal: 0},
			{
				Name:         "rejected",
				Ordinal:      1,
				PayloadTypes: []string{memoryRawAllocationType, memoryRawFreeErrorType},
				PayloadSlots: []int{5, 1},
				SlotCount:    6,
			},
		},
	)
	// The source model has a tag slot plus payload slots. The physical v1
	// result packs its tag/error pair into one qword; retain that fact as
	// metadata for the ABI owner without changing source ownership paths.
	freeResult.MemoryRawPhysicalSlots = 6
	freeResult.ActorSendable = false
	types[memoryRawFreeResultType] = freeResult
}

func memoryRawEnumTypeInfo(name, kind string, cases []EnumCaseInfo) *TypeInfo {
	caseMap := make(map[string]EnumCaseInfo, len(cases))
	maxPayloadSlots := 0
	for i := range cases {
		if cases[i].SlotCount == 0 && len(cases[i].PayloadSlots) > 0 {
			total := 0
			for _, slots := range cases[i].PayloadSlots {
				if slots > 0 {
					total += slots
				}
			}
			cases[i].SlotCount = total
		}
		if cases[i].SlotCount > maxPayloadSlots {
			maxPayloadSlots = cases[i].SlotCount
		}
		caseMap[cases[i].Name] = cases[i]
	}
	return &TypeInfo{
		Name:              name,
		Kind:              TypeEnum,
		Public:            true,
		SlotCount:         1 + maxPayloadSlots,
		EnumCases:         cases,
		CaseMap:           caseMap,
		MemoryRawKind:     kind,
		ActorSendable:     true,
		UserConstructible: true,
		UserAssignable:    true,
	}
}

func addMemoryRawBuiltinSpecs(specs map[string]funcSigSpec) {
	specs[memoryRawAllocatorIntrinsic] = funcSigSpec{
		Public:          true,
		ParamNames:      []string{"mem"},
		ParamTypes:      []string{"cap.mem"},
		ParamSlots:      1,
		ReturnType:      memoryRawAllocatorType,
		ReturnSlots:     2,
		ReturnOwnership: "owned",
	}
	specs[memoryRawAllocateIntrinsic] = funcSigSpec{
		Public:          true,
		ParamNames:      []string{"layout", "allocator", "mem"},
		ParamTypes:      []string{memoryRawLayoutType, memoryRawAllocatorType, "cap.mem"},
		ParamOwnership:  []string{"", "borrow", ""},
		ParamSlots:      5,
		ReturnType:      memoryRawAllocationType,
		ReturnSlots:     5,
		ReturnOwnership: "owned",
		ThrowsType:      memoryRawAllocateErrorType,
	}
	specs[memoryRawBorrowIntrinsic] = funcSigSpec{
		Public:         true,
		ParamNames:     []string{"allocation"},
		ParamTypes:     []string{memoryRawAllocationType},
		ParamOwnership: []string{"borrow"},
		ParamSlots:     5,
		ReturnType:     "ptr",
		ReturnSlots:    1,
	}
	specs[memoryRawFreeIntrinsic] = funcSigSpec{
		Public:          true,
		ParamNames:      []string{"allocation", "mem"},
		ParamTypes:      []string{memoryRawAllocationType, "cap.mem"},
		ParamOwnership:  []string{"consume", ""},
		ParamSlots:      6,
		ReturnType:      memoryRawFreeResultType,
		ReturnSlots:     7,
		ReturnOwnership: "owned",
		ReturnResourceSummary: ReturnResourceSummary{
			resourceEnumPayloadPath("", 1, 0): {{ParamIndex: 0, ParamPath: ""}},
		},
	}
}

func isMemoryRawAffineType(name string) bool {
	return name == memoryRawAllocatorType || name == memoryRawAllocationType
}

func isMemoryRawOpaqueOrContaining(typeName string, types map[string]*TypeInfo) bool {
	return memoryRawOpaqueOrContaining(typeName, types, map[string]bool{})
}

func memoryRawOpaqueOrContaining(
	typeName string,
	types map[string]*TypeInfo,
	seen map[string]bool,
) bool {
	if typeName == "" || seen[typeName] {
		return false
	}
	seen[typeName] = true
	info := types[typeName]
	if info == nil {
		return false
	}
	if isMemoryRawAffineType(typeName) {
		return true
	}
	switch info.Kind {
	case TypeOptional, TypeArray, TypeSlice:
		return memoryRawOpaqueOrContaining(info.ElemType, types, seen)
	case TypeStruct:
		for _, field := range info.Fields {
			if memoryRawOpaqueOrContaining(field.TypeName, types, seen) {
				return true
			}
		}
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payloadType := range enumCase.PayloadTypes {
				if memoryRawOpaqueOrContaining(payloadType, types, seen) {
					return true
				}
			}
		}
	}
	return false
}

func memoryRawFreeResultContainedInType(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	return memoryRawFreeResultContainedInTypeVisiting(
		typeName,
		types,
		map[string]bool{},
	)
}

func memoryRawFreeResultContainedInTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	seen map[string]bool,
) bool {
	if typeName == "" || seen[typeName] {
		return false
	}
	if typeName == memoryRawFreeResultType {
		return true
	}
	seen[typeName] = true
	defer delete(seen, typeName)
	info := types[typeName]
	if info == nil {
		return false
	}
	switch info.Kind {
	case TypeOptional, TypeArray, TypeSlice:
		return memoryRawFreeResultContainedInTypeVisiting(
			info.ElemType,
			types,
			seen,
		)
	case TypeStruct:
		for _, field := range info.Fields {
			if memoryRawFreeResultContainedInTypeVisiting(
				field.TypeName,
				types,
				seen,
			) {
				return true
			}
		}
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payloadType := range enumCase.PayloadTypes {
				if memoryRawFreeResultContainedInTypeVisiting(
					payloadType,
					types,
					seen,
				) {
					return true
				}
			}
		}
	}
	return false
}

func memoryRawExprKnownFreedResults(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	if typeName == memoryRawFreeResultType {
		if isMemoryRawFreedResultExpr(expr) {
			return true, nil
		}
		if call, ok := expr.(*frontend.CallExpr); ok {
			enumType, caseInfo, constructor, err := resolveEnumCaseConstructorCall(
				call,
				types,
				module,
				imports,
			)
			if err != nil {
				return false, err
			}
			return constructor && enumType == memoryRawFreeResultType &&
				caseInfo.Name == "freed", nil
		}
		return false, nil
	}
	info := types[typeName]
	if info == nil {
		return false, nil
	}
	switch info.Kind {
	case TypeStruct:
		fields := memoryRawStructFieldExprs(expr, typeName, info)
		found := false
		for _, field := range info.Fields {
			if !memoryRawFreeResultContainedInType(field.TypeName, types) {
				continue
			}
			value, ok := fields[field.Name]
			if !ok {
				return false, nil
			}
			found = true
			known, err := memoryRawExprKnownFreedResults(
				value,
				field.TypeName,
				types,
				module,
				imports,
			)
			if err != nil || !known {
				return false, err
			}
		}
		return found, nil
	case TypeOptional, TypeArray, TypeSlice:
		return memoryRawExprKnownFreedResults(
			expr,
			info.ElemType,
			types,
			module,
			imports,
		)
	}
	return false, nil
}

func memoryRawStructFieldExprs(
	expr frontend.Expr,
	typeName string,
	info *TypeInfo,
) map[string]frontend.Expr {
	fields := make(map[string]frontend.Expr)
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			fields[field.Name] = field.Value
		}
	case *frontend.CallExpr:
		if e.Name != typeName {
			return fields
		}
		for i, field := range info.Fields {
			if i < len(e.Args) {
				fields[field.Name] = e.Args[i]
			}
		}
	}
	return fields
}

func memoryRawRejectedOwnerInExpr(
	expr frontend.Expr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	knownFreed, err := memoryRawExprKnownFreedResults(
		expr,
		typeName,
		types,
		module,
		imports,
	)
	if err != nil {
		return false, err
	}
	if knownFreed {
		return false, nil
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		source, err := resourceSourceForExprLeaf(
			expr,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return false, err
		}
		if source.known && state.memoryRawRejectedOwner(source.name) {
			return true, nil
		}
		if memoryRawFreeResultContainedInType(typeName, types) &&
			(source.known || source.unknown || source.ambiguous) {
			return true, nil
		}
	}
	return false, nil
}

func markMemoryRawRejectedOwnerFromCall(
	name string,
	typeName string,
	call *frontend.CallExpr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || call == nil || typeName != memoryRawFreeResultType {
		return nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return err
	}
	if resolved != memoryRawFreeIntrinsic {
		return nil
	}
	path := joinResourcePath(
		name,
		resourceEnumPayloadPath("", 1, 0),
	)
	if _, ok := state.resourceID(path); ok {
		state.markMemoryRawRejectedOwner(path, call.At)
	}
	return nil
}

func memoryRawRejectedOwnerEscapeError(pos frontend.Position) error {
	return ownershipDiagnosticf(
		pos,
		("raw.FreeResult.rejected owner cannot escape or transfer from its " +
			"originating call frame"),
	)
}

func memoryRawABIExposureForType(typeName string, types map[string]*TypeInfo) (string, bool) {
	if !isMemoryRawOpaqueOrContaining(typeName, types) {
		return "", false
	}
	if isMemoryRawAffineType(typeName) {
		return typeName, true
	}
	info := types[typeName]
	if info == nil {
		return "", false
	}
	if info.Kind == TypeOptional || info.Kind == TypeArray || info.Kind == TypeSlice {
		return memoryRawABIExposureForType(info.ElemType, types)
	}
	for _, field := range info.Fields {
		if exposed, ok := memoryRawABIExposureForType(field.TypeName, types); ok {
			return exposed, true
		}
	}
	for _, enumCase := range info.EnumCases {
		for _, payloadType := range enumCase.PayloadTypes {
			if exposed, ok := memoryRawABIExposureForType(payloadType, types); ok {
				return exposed, true
			}
		}
	}
	return "", false
}

func memoryRawBorrowIntrinsicName(name string) bool {
	return name == memoryRawBorrowIntrinsic
}

func isMemoryRawFreedResultExpr(expr frontend.Expr) bool {
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok {
		return false
	}
	base, fields, _, ok := splitFieldPath(field)
	return ok && base == "raw" && len(fields) == 2 &&
		fields[0] == "FreeResult" && fields[1] == "freed"
}

func rejectMemoryRawLocalsAcrossAwait(
	pos frontend.Position,
	locals map[string]LocalInfo,
	state *regionState,
	types map[string]*TypeInfo,
) error {
	for name, info := range locals {
		if !isMemoryRawOpaqueOrContaining(info.TypeName, types) {
			continue
		}
		if state != nil {
			if _, consumed := state.consumedAt(name); consumed {
				continue
			}
		}
		return fmt.Errorf(
			"%s: opaque raw memory value '%s' cannot remain live across await",
			frontend.FormatPos(pos),
			name,
		)
	}
	return nil
}

// validateMemoryRawPreludeDeclarationsV1 reserves the frozen compiler-owned
// names. A user declaration cannot shadow or redefine the source prelude.
func validateMemoryRawPreludeDeclarationsV1(world *module.World) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		for _, decl := range file.Structs {
			if decl == nil {
				continue
			}
			if _, reserved := memoryRawPreludeTypes[qualifyName(file.Module, decl.Name)]; reserved {
				return fmt.Errorf(
					"MEMORY_RAW_V1: declaration %q is reserved by the frozen Memory v1 prelude",
					qualifyName(file.Module, decl.Name),
				)
			}
		}
		for _, decl := range file.Enums {
			if decl == nil {
				continue
			}
			if _, reserved := memoryRawPreludeTypes[qualifyName(file.Module, decl.Name)]; reserved {
				return fmt.Errorf(
					"MEMORY_RAW_V1: declaration %q is reserved by the frozen Memory v1 prelude",
					qualifyName(file.Module, decl.Name),
				)
			}
		}
		for _, decl := range file.Funcs {
			if decl == nil {
				continue
			}
			if _, reserved := memoryRawPreludeIntrinsics[qualifyName(file.Module, decl.Name)]; reserved {
				return fmt.Errorf(
					"MEMORY_RAW_V1: function %q is reserved by the frozen Memory v1 prelude",
					qualifyName(file.Module, decl.Name),
				)
			}
		}
	}
	return nil
}
