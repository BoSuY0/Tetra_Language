package semantics

import (
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/islandkernel"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	semanticsdeclarations "tetra_language/compiler/internal/semantics/declarations"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
	semanticsfunctiontypes "tetra_language/compiler/internal/semantics/functiontypes"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
	semanticspolicy "tetra_language/compiler/internal/semantics/policy"
	semanticsresources "tetra_language/compiler/internal/semantics/resources"
	semanticsstatements "tetra_language/compiler/internal/semantics/statements"
	semanticsworld "tetra_language/compiler/internal/semantics/world"
	"tetra_language/compiler/internal/t4iface"
)

// ---- checker.go ----

// TODO(Phase 2): Replace this Surface renderer export exception with the
// standard C ABI and the same signature checks as other C exports.
func compilerOwnedSurfaceLaneRawExportV1(
	moduleName string,
	fn *frontend.FuncDecl,
	paramTypes []string,
	paramSlots int,
	returnType string,
	returnSlots int,
	effects []string,
) (bool, error) {
	if moduleName != "lib.core.surface_renderer" || fn == nil {
		return false, nil
	}
	switch fn.ExportName {
	case "tetra_surface_raster_tile_v1",
		"tetra_surface_effect_tile_v1",
		"tetra_surface_composite_tile_v1":
		// Continue below. These are the only raw external Surface lane entries.
	default:
		return false, nil
	}

	wantParamTypes := []string{"i32", "ptr", "i32", "i32", "ptr"}
	wantEffects := []string{"capability", "mem"}
	exact := paramSlots == 5 &&
		reflect.DeepEqual(paramTypes, wantParamTypes) &&
		returnType == "i32" &&
		returnSlots == 1 &&
		!fn.Async &&
		!fn.HasThrows &&
		fn.ReturnOwnership == "" &&
		reflect.DeepEqual(effects, wantEffects)
	if exact {
		for _, param := range fn.Params {
			if param.Ownership != "" {
				exact = false
				break
			}
		}
	}
	if !exact {
		return false, fmt.Errorf(
			("compiler-owned Surface lane raw export must use the exact five-slot " +
				"signature (i32, ptr, i32, i32, ptr) -> i32 uses capability, mem"),
		)
	}
	return true, nil
}

func Check(prog *frontend.Program) (*CheckedProgram, error) {
	if prog == nil {
		return nil, fmt.Errorf("no program provided")
	}
	file := &frontend.FileAST{
		Module:     "",
		Capsules:   prog.Capsules,
		Enums:      prog.Enums,
		Structs:    prog.Structs,
		States:     prog.States,
		Views:      prog.Views,
		Actors:     prog.Actors,
		Protocols:  prog.Protocols,
		Extensions: prog.Extensions,
		Impls:      prog.Impls,
		Funcs:      prog.Funcs,
		Tests:      prog.Tests,
	}
	world := &module.World{
		EntryModule: "",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"": file},
	}
	return CheckWorldOpt(world, CheckOptions{RequireMain: true})
}

type CheckOptions struct {
	RequireMain                 bool
	EnableILP32NativeScalars    bool
	TargetTriple                string
	CanonicalAggregateReleaseV1 bool
	// ExplicitMemoryRuntimeV2 is true only when the build explicitly selected
	// the V2 memory runtime, never for the auto memory-runtime route. It is
	// copied into every CheckedFunc and admits the PLIR conditional consume
	// join release. Together with CanonicalAggregateReleaseV1 it also enables
	// the aggregate collection rules (aggregate_collection_field_v1.go) and
	// the collection defer replay; every other canonical rule keys off
	// CanonicalAggregateReleaseV1 alone.
	ExplicitMemoryRuntimeV2      bool
	PlanCollectionFieldResultsV1 bool

	// Source construction records these frames for the final check-time guard.
	fixedArrayFramesV8 map[string]bool

	globalOwnedFramesV10 map[*frontend.FuncDecl]*globalOwnedFrameV10

	// String array source proof must have a checked record release contract.
	ownedStringArrayFramesV10 map[string]bool

	// Eager String expression staging still needs a checked frame release contract.
	ownedStringExpressionFramesV10 map[string]bool

	// A staged throwing sum must retain the ordinary frame release contract.
	throwingHeapSumFramesV12 map[string]bool

	// CachedFunctions are accepted only from a caller that has verified the
	// exact function AST and every public dependency contract unchanged. They
	// skip body analysis while declarations, whole-world topology and final app
	// conventions are still checked from the current source world.
	CachedFunctions map[string]CheckedFunc
	CachedFuncSigs  map[string]FuncSig
}

func CheckWorld(world *module.World) (*CheckedProgram, error) {
	return CheckWorldOpt(world, CheckOptions{RequireMain: true})
}

func CheckWorldOpt(world *module.World, opt CheckOptions) (*CheckedProgram, error) {
	if world == nil || len(world.Files) == 0 {
		return nil, fmt.Errorf("no functions found")
	}
	var collectionFieldScope collectionFieldScopeV1
	if opt.PlanCollectionFieldResultsV1 && opt.RequireMain &&
		opt.CanonicalAggregateReleaseV1 && opt.ExplicitMemoryRuntimeV2 &&
		len(opt.CachedFunctions) == 0 {
		collectionFieldScope = collectionFieldSourceScopeV1(world)
	}
	if prepared, err := prepareClosureEnvironmentsV7(world, opt); err != nil {
		return nil, err
	} else {
		world = prepared
	}
	if err := monomorphizeGenerics(world); err != nil {
		return nil, err
	}
	clearMatchPayloadExhaustivenessMarkers(world)
	if err := normalizeExtensionMethodNames(world); err != nil {
		return nil, err
	}
	if prepared, err := prepareOwnedStringFixedArraysV10(world, &opt); err != nil {
		return nil, err
	} else {
		world = prepared
	}

	types := baseTypes()
	if err := installOwnedStringAggregateV7(types, opt); err != nil {
		return nil, err
	}
	installSurfaceTextOpaqueTypesV1(world, types)
	if opt.EnableILP32NativeScalars {
		addILP32NativeScalarTypes(types)
	}
	if err := setScalarLayouts(types, opt); err != nil {
		return nil, err
	}
	if err := validateInstalledActorStaticABIV1(types); err != nil {
		return nil, err
	}

	type structContext struct {
		module  string
		imports map[string]string
		public  bool
		decl    *frontend.StructDecl
	}
	type enumContext struct {
		module  string
		imports map[string]string
		public  bool
		decl    *frontend.EnumDecl
	}
	type protocolContext struct {
		module  string
		imports map[string]string
		public  bool
		decl    *frontend.ProtocolDecl
	}
	type actorContext struct {
		module  string
		imports map[string]string
		decl    *frontend.ActorDecl
	}

	structs := make(map[string]structContext)
	enums := make(map[string]enumContext)
	protocols := make(map[string]protocolContext)
	actors := make([]actorContext, 0)
	actorStateFieldsByMethod := make(map[string]map[string]ActorStateField)
	// Whole aggregate drops resolved while checking a body, keyed by function.
	// The assembly loop below hands them to the checked function so lowering
	// can close every allocation the aggregate still owns.
	aggregateDropOwnersByFunc := make(map[string]map[*frontend.DropStmt][]string)
	stringConcatExprsByFuncV12 := make(map[string]map[*frontend.BinaryExpr]bool)
	islandCollectionStoresByFuncV12 := make(map[string]map[*frontend.AssignStmt]bool)
	islandCollectionTakesByFuncV12 := make(map[string]map[*frontend.IndexExpr]bool)
	sumPayloadFactsByFuncV3 := make(map[string]*sumPayloadMoveFactsV3)
	consumeArgTemporariesByFuncV2 := make(map[string]map[frontend.Expr]ConsumeArgTemporaryV2)
	borrowArgTemporariesByFuncV2 := make(map[string]map[frontend.Expr]BorrowArgTemporaryV2)
	inoutOwnedSlicesByFuncV2 := make(map[string]map[int]bool)
	sendTypedOwnedByFuncV2 := make(map[string]semanticsmodel.SendTypedOwnedCallsV2)
	actorStateDescriptorsByMethod := make(map[string]*ActorStateDescriptorV1)
	var exportPrivacyOrder exportPrivacyCallABIOrderV1
	checked := CheckedProgram{
		MainIndex:          -1,
		Types:              types,
		FuncSigs:           make(map[string]FuncSig),
		GlobalsByModule:    make(map[string]map[string]GlobalInfo),
		GlobalDataByModule: make(map[string][][]byte),
	}
	capsulePermissionsByModule := collectCapsulePermissionsByModule(world)
	exportedSymbols := make(map[string]string)

	seenImpls := map[string]frontend.Position{}
	for _, file := range world.Files {
		module := file.Module
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		if err := validateCapsuleDecls(file); err != nil {
			return nil, err
		}
		for _, en := range file.Enums {
			fullName := qualifyName(module, en.Name)
			if isReservedTypeName(en.Name) {
				return nil, fmt.Errorf(
					"%s: reserved type name '%s'",
					frontend.FormatPos(en.At),
					en.Name,
				)
			}
			if _, exists := enums[fullName]; exists {
				return nil, fmt.Errorf("duplicate enum '%s'", fullName)
			}
			if _, exists := structs[fullName]; exists {
				return nil, fmt.Errorf("duplicate type '%s'", fullName)
			}
			enums[fullName] = enumContext{
				module:  module,
				imports: imports,
				public:  declarationIsPublic(file, en.Public),
				decl:    en,
			}
			checked.Enums = append(
				checked.Enums,
				CheckedEnum{Name: fullName, Module: module, Decl: en},
			)
		}
		for _, st := range file.Structs {
			fullName := qualifyName(module, st.Name)
			if isReservedTypeName(st.Name) {
				return nil, fmt.Errorf(
					"%s: reserved type name '%s'",
					frontend.FormatPos(st.At),
					st.Name,
				)
			}
			if _, exists := structs[fullName]; exists {
				return nil, fmt.Errorf("duplicate struct '%s'", fullName)
			}
			if _, exists := enums[fullName]; exists {
				return nil, fmt.Errorf("duplicate type '%s'", fullName)
			}
			structs[fullName] = structContext{
				module:  module,
				imports: imports,
				public:  declarationIsPublic(file, st.Public),
				decl:    st,
			}
			checked.Structs = append(
				checked.Structs,
				CheckedStruct{Name: fullName, Module: module, Decl: st},
			)
		}
		for _, st := range file.States {
			fullName := qualifyName(module, st.Name)
			if isReservedTypeName(st.Name) {
				return nil, fmt.Errorf(
					"%s: reserved type name '%s'",
					frontend.FormatPos(st.At),
					st.Name,
				)
			}
			if _, exists := structs[fullName]; exists {
				return nil, fmt.Errorf("duplicate state '%s'", fullName)
			}
			if _, exists := enums[fullName]; exists {
				return nil, fmt.Errorf("duplicate type '%s'", fullName)
			}
			synth := stateAsStructDecl(st)
			synth.Public = declarationIsPublic(file, st.Public)
			structs[fullName] = structContext{
				module:  module,
				imports: imports,
				public:  synth.Public,
				decl:    synth,
			}
			checked.UIStates = append(
				checked.UIStates,
				CheckedUIState{Name: fullName, Module: module, Decl: st},
			)
		}
		for _, proto := range file.Protocols {
			fullName := qualifyName(module, proto.Name)
			if isReservedTypeName(proto.Name) {
				return nil, fmt.Errorf(
					"%s: reserved type name '%s'",
					frontend.FormatPos(proto.At),
					proto.Name,
				)
			}
			if _, exists := protocols[fullName]; exists {
				return nil, fmt.Errorf("duplicate protocol '%s'", fullName)
			}
			protocols[fullName] = protocolContext{
				module:  module,
				imports: imports,
				public:  declarationIsPublic(file, proto.Public),
				decl:    proto,
			}
			checked.Protocols = append(
				checked.Protocols,
				CheckedProtocol{Name: fullName, Module: module, Decl: proto},
			)
		}
		for _, actor := range file.Actors {
			if actor == nil {
				continue
			}
			actors = append(
				actors,
				actorContext{module: module, imports: imports, decl: actor},
			)
			fields := make(map[string]ActorStateField, len(actor.Fields))
			for _, method := range actor.Methods {
				methodName := checkedFuncFullName(module, method)
				actorStateFieldsByMethod[methodName] = fields
			}
		}
	}

	for name, ctx := range enums {
		if repr := ctx.decl.Repr; repr != "" &&
			uint64(len(ctx.decl.Cases)-1) > ScalarKind(repr, types).MaxInteger() {
			return nil, fmt.Errorf("%s: enum '%s' has too many cases for repr(%s)",
				frontend.FormatPos(ctx.decl.At), name, repr)
		}
		caseMap := make(map[string]EnumCaseInfo, len(ctx.decl.Cases))
		cases := make([]EnumCaseInfo, 0, len(ctx.decl.Cases))
		for i, c := range ctx.decl.Cases {
			if _, exists := caseMap[c.Name]; exists {
				return nil, fmt.Errorf(
					"%s: duplicate enum case '%s'",
					frontend.FormatPos(c.At),
					c.Name,
				)
			}
			info := EnumCaseInfo{Name: c.Name, Ordinal: int32(i), SlotCount: 0}
			caseMap[c.Name] = info
			cases = append(cases, info)
		}
		types[name] = &TypeInfo{
			Name:      name,
			Kind:      TypeEnum,
			Repr:      ctx.decl.Repr,
			Public:    ctx.public,
			SlotCount: 1,
			EnumCases: cases,
			CaseMap:   caseMap,
		}
	}

	state := make(map[string]int)
	enumCollectionLayoutsCompleteV8 := false
	pendingEnumCollectionsV8 := map[string]bool{}
	var buildType func(name string) (*TypeInfo, error)
	buildType = func(name string) (*TypeInfo, error) {
		if err := refuseOwnedStringArrayV7(name, types); err != nil {
			return nil, err
		}
		if info, ok := types[name]; ok {
			if opt.CanonicalAggregateReleaseV1 &&
				info.CollectionValue == nil &&
				(info.Kind == TypeSlice || info.Kind == TypeArray || info.Kind == TypeStruct) {
				layout, err := collectionElementLayoutV1(name, types)
				if err == nil {
					info.CollectionValue = layout
				}
			}
			return info, nil
		}
		if info, ok := installRawPointerType(name, types); ok {
			return info, nil
		}
		if elem, ok := optionalElemName(name); ok {
			elemInfo, err := buildType(elem)
			if err != nil {
				return nil, err
			}
			if rawOwner, ok := memoryRawContainedOwnerTypeV1(
				elem,
				types,
				map[string]bool{},
			); ok {
				return nil, fmt.Errorf(
					("raw Memory owner '%s' cannot be wrapped in optional type '%s'; " +
						"raw.FreeResult.rejected is the only owner-return sum"),
					rawOwner,
					name,
				)
			}
			info := &TypeInfo{
				Name:      name,
				Kind:      TypeOptional,
				Public:    true,
				SlotCount: elemInfo.SlotCount + 1,
				ElemType:  elem,
			}
			types[name] = info
			return info, nil
		}
		if info, pending := pendingCollectionEnumHeaderV8(
			name, types, opt, enumCollectionLayoutsCompleteV8, pendingEnumCollectionsV8,
		); pending {
			return info, nil
		}
		if info, handled, err := buildCollectionTypeV7(name, types, opt, buildType); handled {
			return info, err
		}
		if elem, ok := sliceElemName(name); ok {
			if elem == "" {
				return nil, fmt.Errorf("invalid slice type '%s'", name)
			}
			if isArrayTypeName(elem) && !opt.CanonicalAggregateReleaseV1 {
				return nil, fmt.Errorf("array element types are not supported yet")
			}
			elemInfo, err := buildType(elem)
			if err != nil {
				return nil, err
			}
			wideScalarV12 := collectionWideScalarElementV12(
				elemInfo,
				opt.ExplicitMemoryRuntimeV2,
			)
			if !isSupportedCollectionElemTypeV1(
				elemInfo,
				types,
				opt.CanonicalAggregateReleaseV1,
			) && !wideScalarV12 {
				return nil, fmt.Errorf("slice element type '%s' is not supported", elem)
			}
			info := makeSliceTypeInfo(name, elem)
			if opt.CanonicalAggregateReleaseV1 {
				if wideScalarV12 {
					info.CollectionElement = collectionWideScalarElementLayoutV12()
				} else {
					layout, err := collectionElementLayoutV1(elem, types)
					if err != nil {
						return nil, err
					}
					info.CollectionElement = layout
				}
			}
			types[name] = info
			if opt.CanonicalAggregateReleaseV1 {
				valueLayout, err := collectionElementLayoutV1(name, types)
				if err != nil {
					return nil, err
				}
				info.CollectionValue = valueLayout
			}
			return info, nil
		}
		if n, elem, ok := parseArrayTypeName(name); ok {
			if n <= 0 {
				return nil, fmt.Errorf("array size must be positive constant")
			}
			elemInfo, err := buildType(elem)
			if err != nil {
				return nil, err
			}
			if !isSupportedCollectionElemTypeV1(
				elemInfo,
				types,
				opt.CanonicalAggregateReleaseV1,
			) {
				return nil, fmt.Errorf("array element type '%s' is not supported", elem)
			}
			info := makeArrayTypeInfo(name, elem, n)
			if opt.CanonicalAggregateReleaseV1 {
				layout, err := collectionElementLayoutV1(elem, types)
				if err != nil {
					return nil, err
				}
				info.CollectionElement = layout
			}
			types[name] = info
			return info, nil
		}
		if isArrayTypeName(name) {
			return nil, fmt.Errorf("invalid array type '%s'", name)
		}
		if info, handled, err := ensureBuiltinActorTaskTypeInfoV1(
			name,
			types,
			buildType,
		); handled {
			return info, err
		}
		if isTargetLayoutOnlyScalar(name) {
			return nil, targetLayoutOnlyScalarError(name)
		}
		ctx, ok := structs[name]
		if !ok {
			return nil, fmt.Errorf("unknown type '%s'", name)
		}
		switch state[name] {
		case 1:
			return nil, fmt.Errorf(
				"%s: recursive struct '%s'",
				frontend.FormatPos(ctx.decl.At),
				name,
			)
		case 2:
			if info, ok := types[name]; ok {
				return info, nil
			}
		}
		state[name] = 1

		fieldMap := make(map[string]FieldInfo)
		var fields []FieldInfo
		slotCount := 0
		for i := range ctx.decl.Fields {
			field := &ctx.decl.Fields[i]
			if _, exists := fieldMap[field.Name]; exists {
				return nil, fmt.Errorf(
					"%s: duplicate field '%s'",
					frontend.FormatPos(field.At),
					field.Name,
				)
			}
			resolved, err := resolveTypeName(&field.Type, ctx.module, ctx.imports)
			if err != nil {
				return nil, err
			}
			field.Type.Name = resolved
			fieldType, err := buildType(resolved)
			if err != nil {
				return nil, err
			}
			if err := ensureTypeVisible(resolved, fieldType, ctx.module, field.At); err != nil {
				return nil, err
			}
			if surfaceType, ok := surfaceEphemeralValueType(resolved, types); ok &&
				!surfaceAggregateFieldStorageAllowed(name, field.Name, resolved) {
				return nil, lifetimeDiagnosticf(
					field.At,
					("surface value '%s' cannot be stored in struct field '%s'; " +
						"keep Surface Frame/Event/DrawContext values local to the " +
						"active Surface turn"),
					surfaceType,
					field.Name,
				)
			}
			if rawOwner, ok := memoryRawContainedOwnerTypeV1(
				resolved,
				types,
				map[string]bool{},
			); ok {
				return nil, ownershipDiagnosticf(
					field.At,
					("raw Memory owner '%s' cannot be stored in source-defined " +
						"struct field '%s'; keep it as a direct local owner"),
					rawOwner,
					field.Name,
				)
			}
			functionParamTypes := []string(nil)
			functionParamOwnership := []string(nil)
			functionReturnType := ""
			functionReturnOwnership := ""
			functionThrowsType := ""
			functionEffects := []string(nil)
			if field.Type.Kind == frontend.TypeRefFunction {
				functionParamTypes,
					functionReturnType,
					functionEffects,
					err = functionTypeRefSignatureAndEffects(

					field.Type,

					ctx.module,

					ctx.imports,
				)
				if err != nil {
					return nil, err
				}
				functionParamOwnership = functionTypeRefParamOwnership(field.Type)
				functionReturnOwnership = functionTypeRefReturnOwnership(field.Type)
				functionThrowsType, err = functionTypeRefThrowsType(
					field.Type,
					ctx.module,
					ctx.imports,
				)
				if err != nil {
					return nil, err
				}
			}
			info := FieldInfo{
				Name:                    field.Name,
				TypeName:                resolved,
				Offset:                  slotCount,
				SlotCount:               fieldType.SlotCount,
				UserAssignable:          true,
				FunctionTypeValue:       field.Type.Kind == frontend.TypeRefFunction,
				FunctionTypeRef:         field.Type,
				FunctionParamTypes:      functionParamTypes,
				FunctionParamOwnership:  functionParamOwnership,
				FunctionReturnType:      functionReturnType,
				FunctionReturnOwnership: functionReturnOwnership,
				FunctionThrowsType:      functionThrowsType,
				FunctionEffects:         functionEffects,
			}
			fieldMap[field.Name] = info
			fields = append(fields, info)
			slotCount += fieldType.SlotCount
		}

		info := &TypeInfo{
			Name:      name,
			Kind:      TypeStruct,
			Public:    ctx.public,
			Repr:      structReprOrDefault(ctx.decl.Repr),
			Fields:    fields,
			FieldMap:  fieldMap,
			SlotCount: slotCount,
		}
		types[name] = info
		if ctx.decl.Union {
			info.Kind = TypeUnion
			layout, err := LayoutOf(name, types)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", frontend.FormatPos(ctx.decl.At), err)
			}
			if layout.Size > 4096 {
				return nil, fmt.Errorf("%s: union requires more than 4096 bytes",
					frontend.FormatPos(ctx.decl.At))
			}
			for _, field := range fields {
				if _, err := UnionLanes(field.TypeName, types); err != nil {
					return nil, fmt.Errorf("%s: %w", frontend.FormatPos(ctx.decl.At), err)
				}
			}
			info.SlotCount = layout.Size
			state[name] = 2
			return info, nil
		}
		if info.Repr != frontend.StructReprDefault && info.Repr != frontend.StructReprC {
			if _, err := LayoutOf(name, types); err != nil {
				return nil, fmt.Errorf("%s: %w", frontend.FormatPos(ctx.decl.At), err)
			}
		}
		if opt.CanonicalAggregateReleaseV1 {
			layout, err := collectionElementLayoutV1(name, types)
			if err == nil {
				info.CollectionValue = layout
			}
		}
		state[name] = 2
		return info, nil
	}

	for name := range structs {
		if _, err := buildType(name); err != nil {
			return nil, err
		}
	}
	processActorState := func() error {
		for _, ctx := range actors {
			actorName := qualifyName(ctx.module, ctx.decl.Name)
			slot := 0
			for i := range ctx.decl.Fields {
				field := &ctx.decl.Fields[i]
				resolved, err := resolveTypeName(&field.Type, ctx.module, ctx.imports)
				if err != nil {
					return err
				}
				field.Type.Name = resolved
				fieldType, err := buildType(resolved)
				if err != nil {
					return fmt.Errorf(
						"%s: actor '%s' state field '%s': %v",
						frontend.FormatPos(field.At),
						displayTypeName(actorName, ctx.module),
						field.Name,
						err,
					)
				}
				if err := ensureTypeVisible(resolved, fieldType, ctx.module, field.At); err != nil {
					return err
				}
				if _, err := semanticsmodel.BuildActorSendableRegistryV1(
					types,
					[]semanticsmodel.ActorSendableRootV1{{
						Path: "$." + field.Name, TypeName: resolved,
					}},
					"release-pool:sha256:"+strings.Repeat("0", 64),
					nil,
				); err != nil {
					return fmt.Errorf(
						("%s: %v; actor state field '%s' type '%s' is not supported; " +
							"legacy Actor declarations require an inline compile-time " +
							"SendableV1 state value"),
						frontend.FormatPos(field.At),
						err,
						field.Name,
						resolved,
					)
				}
				fieldSlots := fieldType.SlotCount
				if fieldSlots <= 0 {
					fieldSlots = 1
				}
				if slot > MaxActorStateBytesV1/8-fieldSlots {
					return fmt.Errorf(
						"%s: actor '%s' state exceeds the %d-byte descriptor bound",
						frontend.FormatPos(field.At),
						displayTypeName(actorName, ctx.module),
						MaxActorStateBytesV1,
					)
				}
				if field.Init == nil {
					return fmt.Errorf(
						"%s: actor state field '%s' requires a compile-time constant initializer",
						frontend.FormatPos(field.At),
						field.Name,
					)
				}
				var initSlots []int32
				if isSupportedActorStateScalarType(resolved) {
					initType, initValue, ok := evaluateActorStateInitializer(field.Init)
					if !ok {
						return fmt.Errorf(
							"%s: actor state field '%s' initializer must be a compile-time constant Int/Bool expression",
							frontend.FormatPos(field.At),
							field.Name,
						)
					}
					if !typesCompatible(resolved, initType) {
						return fmt.Errorf(
							"%s: actor state field '%s' type mismatch: expected '%s', got '%s'",
							frontend.FormatPos(field.At),
							field.Name,
							resolved,
							initType,
						)
					}
					initSlots = []int32{initValue}
				} else {
					var ok bool
					initSlots, ok = evaluateTypedActorStateInitializerV2(
						field.Init,
						resolved,
						types,
					)
					if !ok || len(initSlots) != fieldSlots {
						return fmt.Errorf(
							("%s: actor state field '%s' initializer must be a complete " +
								"bounded compile-time value of '%s'"),
							frontend.FormatPos(field.At),
							field.Name,
							resolved,
						)
					}
				}
				initValue := int32(0)
				if len(initSlots) > 0 {
					initValue = initSlots[0]
				}
				stateField := ActorStateField{
					Name:      field.Name,
					Slot:      slot,
					Slots:     fieldSlots,
					TypeName:  resolved,
					Mutable:   field.Mutable,
					Const:     field.Const,
					Init:      initValue,
					InitSlots: append([]int32(nil), initSlots...),
				}
				for _, method := range ctx.decl.Methods {
					methodName := checkedFuncFullName(ctx.module, method)
					if fields, ok := actorStateFieldsByMethod[methodName]; ok {
						fields[field.Name] = stateField
					}
				}
				slot += fieldSlots
			}
			var descriptorFields map[string]ActorStateField
			if len(ctx.decl.Methods) > 0 {
				descriptorFields = actorStateFieldsByMethod[checkedFuncFullName(
					ctx.module,
					ctx.decl.Methods[0],
				)]
			}
			descriptor, err := buildActorStateDescriptorV1(actorName, descriptorFields, types)
			if err != nil {
				return err
			}
			for _, method := range ctx.decl.Methods {
				methodName := checkedFuncFullName(ctx.module, method)
				descriptorCopy := descriptor
				actorStateDescriptorsByMethod[methodName] = &descriptorCopy
			}
		}
		return nil
	}

	enumPayloadEdges := map[string]map[string]frontend.Position{}
	enumModules := map[string]string{}
	for name, ctx := range enums {
		info := types[name]
		if info == nil || info.Kind != TypeEnum {
			return nil, fmt.Errorf("internal error: enum '%s' has no type info", name)
		}
		enumModules[name] = ctx.module
		if _, ok := enumPayloadEdges[name]; !ok {
			enumPayloadEdges[name] = map[string]frontend.Position{}
		}
		maxPayloadSlots := 0
		for i := range ctx.decl.Cases {
			declCase := &ctx.decl.Cases[i]
			caseInfo := info.EnumCases[i]
			caseInfo.PayloadTypes = caseInfo.PayloadTypes[:0]
			caseInfo.PayloadSlots = caseInfo.PayloadSlots[:0]
			caseInfo.PayloadFunctionTypes = caseInfo.PayloadFunctionTypes[:0]
			caseInfo.PayloadFunctionRefs = caseInfo.PayloadFunctionRefs[:0]
			caseInfo.PayloadFunctionParams = caseInfo.PayloadFunctionParams[:0]
			caseInfo.PayloadFunctionOwns = caseInfo.PayloadFunctionOwns[:0]
			caseInfo.PayloadFunctionReturns = caseInfo.PayloadFunctionReturns[:0]
			caseInfo.PayloadFunctionReturnOwns = caseInfo.PayloadFunctionReturnOwns[:0]
			caseInfo.PayloadFunctionThrows = caseInfo.PayloadFunctionThrows[:0]
			caseInfo.PayloadFunctionEffects = caseInfo.PayloadFunctionEffects[:0]
			totalPayloadSlots := 0
			for j := range declCase.Payload {
				payload := &declCase.Payload[j]
				functionTypeValue := payload.Kind == frontend.TypeRefFunction
				functionParamTypes := []string(nil)
				functionParamOwnership := []string(nil)
				functionReturnType := ""
				functionReturnOwnership := ""
				functionThrowsType := ""
				functionEffects := []string(nil)
				if functionTypeValue {
					var err error
					functionParamTypes,
						functionReturnType,
						functionEffects,
						err = functionTypeRefSignatureAndEffects(

						*payload,

						ctx.module,

						ctx.imports,
					)
					if err != nil {
						return nil, err
					}
					functionParamOwnership = functionTypeRefParamOwnership(*payload)
					functionReturnOwnership = functionTypeRefReturnOwnership(*payload)
					functionThrowsType, err = functionTypeRefThrowsType(
						*payload,
						ctx.module,
						ctx.imports,
					)
					if err != nil {
						return nil, err
					}
				}
				resolved, err := resolveTypeName(payload, ctx.module, ctx.imports)
				if err != nil {
					return nil, err
				}
				if resolved == name {
					return nil, fmt.Errorf(
						"%s: recursive enum payload '%s'",
						frontend.FormatPos(payload.At),
						displayTypeName(name, ctx.module),
					)
				}
				payload.Name = resolved
				payloadInfo, err := buildType(resolved)
				if err != nil {
					return nil, fmt.Errorf(
						"%s: enum '%s' case '%s': %v",
						frontend.FormatPos(payload.At),
						displayTypeName(name, ctx.module),
						declCase.Name,
						err,
					)
				}
				if err := ensureTypeVisible(resolved, payloadInfo, ctx.module, payload.At); err != nil {
					return nil, err
				}
				if surfaceType, ok := surfaceEphemeralValueType(resolved, types); ok {
					return nil, lifetimeDiagnosticf(
						payload.At,
						("surface value '%s' cannot be stored in enum payload '%s'; " +
							"keep Surface Frame/Event/DrawContext values local to the " +
							"active Surface turn"),
						surfaceType,
						declCase.Name,
					)
				}
				if rawOwner, ok := memoryRawContainedOwnerTypeV1(
					resolved,
					types,
					map[string]bool{},
				); ok {
					return nil, ownershipDiagnosticf(
						payload.At,
						("raw Memory owner '%s' cannot be stored in source-defined " +
							"enum payload '%s'; raw.FreeResult.rejected is the only " +
							"owner-return sum"),
						rawOwner,
						declCase.Name,
					)
				}
				if payloadInfo.Kind == TypeEnum {
					enumPayloadEdges[name][resolved] = payload.At
				}
				caseInfo.PayloadTypes = append(caseInfo.PayloadTypes, resolved)
				caseInfo.PayloadSlots = append(
					caseInfo.PayloadSlots,
					payloadInfo.SlotCount,
				)
				caseInfo.PayloadFunctionTypes = append(
					caseInfo.PayloadFunctionTypes,
					functionTypeValue,
				)
				caseInfo.PayloadFunctionRefs = append(
					caseInfo.PayloadFunctionRefs,
					*payload,
				)
				caseInfo.PayloadFunctionParams = append(
					caseInfo.PayloadFunctionParams,
					functionParamTypes,
				)
				caseInfo.PayloadFunctionOwns = append(
					caseInfo.PayloadFunctionOwns,
					functionParamOwnership,
				)
				caseInfo.PayloadFunctionReturns = append(
					caseInfo.PayloadFunctionReturns,
					functionReturnType,
				)
				caseInfo.PayloadFunctionReturnOwns = append(
					caseInfo.PayloadFunctionReturnOwns,
					functionReturnOwnership,
				)
				caseInfo.PayloadFunctionThrows = append(
					caseInfo.PayloadFunctionThrows,
					functionThrowsType,
				)
				caseInfo.PayloadFunctionEffects = append(
					caseInfo.PayloadFunctionEffects,
					functionEffects,
				)
				totalPayloadSlots += payloadInfo.SlotCount
			}
			caseInfo.SlotCount = totalPayloadSlots
			info.EnumCases[i] = caseInfo
			info.CaseMap[caseInfo.Name] = caseInfo
			if totalPayloadSlots > maxPayloadSlots {
				maxPayloadSlots = totalPayloadSlots
			}
		}
		info.SlotCount = 1 + maxPayloadSlots
	}
	if err := validateEnumPayloadCycles(enumPayloadEdges, enumModules); err != nil {
		return nil, err
	}
	if err := refreshCompositeSlotLayouts(types); err != nil {
		return nil, err
	}
	enumCollectionLayoutsCompleteV8 = true
	if err := completeCollectionEnumHeadersV8(types, opt, pendingEnumCollectionsV8); err != nil {
		return nil, err
	}
	if err := processActorState(); err != nil {
		return nil, err
	}

	for name, ctx := range protocols {
		seenReqs := map[string]frontend.Position{}
		for i := range ctx.decl.Requirements {
			req := &ctx.decl.Requirements[i]
			if first, exists := seenReqs[req.Name]; exists {
				return nil, fmt.Errorf(
					"%s: duplicate protocol requirement '%s' (first at %s)",
					frontend.FormatPos(req.At),
					req.Name,
					frontend.FormatPos(first),
				)
			}
			seenReqs[req.Name] = req.At
			reqEffects, err := normalizeEffects(req.Uses, req.At)
			if err != nil {
				return nil, fmt.Errorf(
					"%s: protocol '%s' requirement '%s': %v",
					frontend.FormatPos(req.At),
					name,
					req.Name,
					err,
				)
			}
			req.Uses = reqEffects
			reqTypeParams := make(map[string]struct{}, len(req.TypeParams))
			for _, tp := range req.TypeParams {
				reqTypeParams[tp] = struct{}{}
			}
			retName, retIsGeneric, err := resolveProtocolRequirementTypeRef(
				&req.ReturnType,
				ctx.module,
				ctx.imports,
				reqTypeParams,
			)
			if err != nil {
				return nil, fmt.Errorf(
					"%s: protocol '%s' requirement '%s': %v",
					frontend.FormatPos(req.ReturnType.At),
					name,
					req.Name,
					err,
				)
			}
			req.ReturnType.Name = retName
			if !retIsGeneric {
				retInfo, err := buildType(retName)
				if err != nil {
					return nil, fmt.Errorf(
						"%s: protocol '%s' requirement '%s': %v",
						frontend.FormatPos(req.At),
						name,
						req.Name,
						err,
					)
				}
				if err := ensureTypeVisible(retName, retInfo, ctx.module, req.At); err != nil {
					return nil, err
				}
			}
			if req.HasThrows {
				throwName, throwIsGeneric, err := resolveProtocolRequirementTypeRef(
					&req.Throws,
					ctx.module,
					ctx.imports,
					reqTypeParams,
				)
				if err != nil {
					return nil, fmt.Errorf(
						"%s: protocol '%s' requirement '%s': %v",
						frontend.FormatPos(req.Throws.At),
						name,
						req.Name,
						err,
					)
				}
				req.Throws.Name = throwName
				if !throwIsGeneric {
					throwInfo, err := buildType(throwName)
					if err != nil {
						return nil, fmt.Errorf(
							"%s: protocol '%s' requirement '%s': %v",
							frontend.FormatPos(req.At),
							name,
							req.Name,
							err,
						)
					}
					if err := ensureTypeVisible(throwName, throwInfo, ctx.module, req.Throws.At); err != nil {
						return nil, err
					}
				}
			}
			for j := range req.Params {
				param := &req.Params[j]
				resolved, paramIsGeneric, err := resolveProtocolRequirementTypeRef(
					&param.Type,
					ctx.module,
					ctx.imports,
					reqTypeParams,
				)
				if err != nil {
					return nil, fmt.Errorf(
						"%s: protocol '%s' requirement '%s': %v",
						frontend.FormatPos(param.At),
						name,
						req.Name,
						err,
					)
				}
				param.Type.Name = resolved
				if !paramIsGeneric {
					paramInfo, err := buildType(resolved)
					if err != nil {
						return nil, fmt.Errorf(
							"%s: protocol '%s' requirement '%s': %v",
							frontend.FormatPos(param.At),
							name,
							req.Name,
							err,
						)
					}
					if err := ensureTypeVisible(resolved, paramInfo, ctx.module, param.At); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	builtinSigs, err := builtinFuncSigs(types)
	if err != nil {
		return nil, err
	}
	if opt.CanonicalAggregateReleaseV1 {
		for name, info := range types {
			if info == nil || info.Kind != TypeSlice || !ownedAllocationSliceType(name) {
				continue
			}
			layout, layoutErr := collectionElementLayoutV1(name, types)
			if layoutErr != nil {
				return nil, layoutErr
			}
			info.CollectionValue = layout
		}
	}

	world, err = prepareThrowingHeapSumFramesV12(world, types, &opt)
	if err != nil {
		return nil, err
	}
	world, err = prepareOwnedStringThrowingBirthsV8(world, types, &opt)
	if err != nil {
		return nil, err
	}
	world, err = prepareGlobalOwnedProcessRootsV7(world, types, &opt, buildType, builtinSigs)
	if err != nil {
		return nil, err
	}

	if err := collectWorldGlobals(
		world,
		&checked,
		types,
		opt.CanonicalAggregateReleaseV1,
	); err != nil {
		return nil, err
	}

	if err := addImportedFunctionTypedGlobalAliases(world, checked.GlobalsByModule); err != nil {
		return nil, err
	}

	interfaceContracts, err := decodeSemanticInterfaceContracts(world)
	if err != nil {
		return nil, err
	}
	if err := mergeSemanticInterfaceReleaseContracts(
		&checked,
		interfaceContracts,
	); err != nil {
		return nil, err
	}

	for _, file := range world.Files {
		module := file.Module
		surfaceTextIntrinsicModuleV1 := frontend.IsVerifiedSurfaceTextIntrinsicModuleV1(file)
		interfaceModule := world.InterfaceModules[module]
		interfaceContractSet := interfaceContracts[module]
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		for _, fn := range file.Funcs {
			if err := validateIslandPrivateDeclarationV2(fn); err != nil {
				return nil, err
			}
			if fn.Name == "deinit" || strings.HasSuffix(fn.Name, ".deinit") {
				return nil, fmt.Errorf(
					("%s: user-defined 'deinit' is reserved and unsupported " +
						"in Memory Closure v2"),
					frontend.FormatPos(fn.Pos),
				)
			}
			fullName := checkedFuncFullName(module, fn)
			if fn.ExportName != "" {
				if fn.ExportName == "core" ||
					strings.HasPrefix(fn.ExportName, "core.") {
					return nil, fmt.Errorf(
						"%s: @export name must not use the 'core.' namespace",
						frontend.FormatPos(fn.Pos),
					)
				}
				if strings.HasPrefix(fn.ExportName, "__tetra_") &&
					!strings.HasPrefix(module, "__") {
					return nil, fmt.Errorf(
						"%s: @export name '%s' is reserved for internal runtime modules",
						frontend.FormatPos(fn.Pos),
						fn.ExportName,
					)
				}
				if other, exists := exportedSymbols[fn.ExportName]; exists {
					return nil, fmt.Errorf(
						"%s: duplicate @export name '%s' (already used by '%s')",
						frontend.FormatPos(fn.Pos),
						fn.ExportName,
						other,
					)
				}
				exportedSymbols[fn.ExportName] = fullName
			}
			if _, exists := builtinSigs[fullName]; exists {
				return nil, fmt.Errorf(
					"%s: cannot redefine builtin '%s'",
					frontend.FormatPos(fn.Pos),
					fullName,
				)
			}
			if _, exists := checked.FuncSigs[fullName]; exists {
				return nil, fmt.Errorf("duplicate function '%s'", fullName)
			}
			if err := validateSemanticClauses(fn); err != nil {
				return nil, err
			}
			if err := validateFunctionParamNames(fn); err != nil {
				return nil, err
			}
			if len(fn.TypeParams) > 0 {
				if err := validateGenericFuncDecl(
					fn,
					module,
					imports,
					collectGenericProtocolInfos(world),
					types,
				); err != nil {
					return nil, err
				}
				if fn.ExportName != "" {
					return nil, fmt.Errorf(
						"%s: generic function '%s' cannot be exported; export a concrete monomorphic wrapper",
						frontend.FormatPos(fn.Pos),
						fn.Name,
					)
				}
				effects, err := normalizeEffects(fn.Uses, fn.Pos)
				if err != nil {
					return nil, err
				}
				genericParamTypes := make(map[string]string, len(fn.Params))
				for _, param := range fn.Params {
					genericParamTypes[param.Name] = genericTypeName(param.Type)
				}
				returnType := genericTypeName(fn.ReturnType)
				throwsType := ""
				if fn.HasThrows {
					throwsType = genericTypeName(fn.Throws)
				}
				if err := validateExportedOpaqueABISignature(
					module,
					fn,
					genericParamTypes,
					returnType,
					types,
				); err != nil {
					return nil, err
				}
				if err := validateFunctionPolicyClauses(
					fn,
					effects,
					genericParamTypes,
					returnType,
					throwsType,
					types,
				); err != nil {
					return nil, err
				}
				if err := validateExportedConsentTokenABISignature(
					module,
					fn,
					genericParamTypes,
					returnType,
					types,
				); err != nil {
					return nil, err
				}
				if err := exportPrivacyOrder.validateSignature(
					fn,
					fn.ExportName != "",
					effects,
				); err != nil {
					return nil, err
				}
				policy, err := parseFunctionClausePolicy(fn)
				if err != nil {
					return nil, err
				}
				if err := bindConsentTokenMoveOwnershipV1(fn, policy); err != nil {
					return nil, err
				}
				sig, err := buildGenericFuncSig(fullName, funcSigSpec{
					Generic:              true,
					GenericArity:         len(fn.TypeParams),
					Public:               declarationIsPublic(file, fn.Public),
					ReleaseContractLocal: !interfaceModule,
					HasNoAlloc:           policy.hasNoAlloc,
					HasNoBlock:           policy.hasNoBlock,
					HasRealtime:          policy.hasRealtime,
					HasBudget:            policy.hasBudget,
					Budget:               policy.budget,
					ParamNames:           genericParamNames(fn.Params),
					ParamTypes:           genericParamTypeNames(fn.Params),
					ParamFunctionTypes:   genericParamFunctionKinds(fn.Params),
					ParamFunctionParams: genericParamFunctionParamTypes(
						fn.Params,
					),
					ParamFunctionOwnership: genericParamFunctionOwnership(
						fn.Params,
					),
					ParamFunctionReturns: genericParamFunctionReturnTypes(
						fn.Params,
					),
					ParamFunctionReturnOwnership: genericParamFunctionReturnOwnership(
						fn.Params,
					),
					ParamFunctionThrows: genericParamFunctionThrowsTypes(
						fn.Params,
					),
					ParamFunctionEffects: genericParamFunctionEffectTypes(
						fn.Params,
					),
					ParamOwnership:      genericParamOwnership(fn.Params),
					ParamSlots:          0,
					ReturnType:          returnType,
					ReturnOwnership:     fn.ReturnOwnership,
					ThrowsType:          throwsType,
					Async:               fn.Async,
					ReturnSlots:         0,
					ReturnRegionParam:   regionNone,
					ReturnResourceParam: regionNone,
					ReturnResourcePath:  "",
					Effects:             effects,
				}, types)
				if err != nil {
					return nil, err
				}
				if !interfaceModule {
					switch {
					case functionNeedsCleanupFrameReleaseQuarantine(
						fn,
						sig,
						checked.FuncSigs,
						types,
						module,
						imports,
						opt.CanonicalAggregateReleaseV1,
					):
						sig.ReleaseLifecycleUnsupported =
							ReleaseLifecycleUnsupportedCleanupFrameV1
					case functionNeedsControlFlowReleaseQuarantine(
						fn,
						sig,
						checked.FuncSigs,
						types,
						module,
						imports,
						opt.CanonicalAggregateReleaseV1,
						opt.ExplicitMemoryRuntimeV2,
					):
						sig.ReleaseLifecycleUnsupported =
							ReleaseLifecycleUnsupportedControlFlowV1
					}
					if ownedAllocationSliceType(sig.ReturnType) &&
						semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
						genericOwnedAllocationSliceReturnProven(fn, sig.ReturnType) {
						derived, err := deriveSemanticOwnedAllocationSliceDescriptor(
							sig.ReturnType,
						)
						if err != nil {
							return nil, fmt.Errorf(
								"prove generic owned allocation return for %s: %w",
								fullName,
								err,
							)
						}
						sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(
							derived.Root,
						)
					}
				}
				if interfaceModule {
					sig, err = applySemanticInterfaceContractOrLegacyPolicy(
						fn,
						fullName,
						sig,
						interfaceContractSet,
					)
					if err != nil {
						return nil, err
					}
				}
				if err := validateMemoryRawFunctionStorageV1(fn.Pos, fullName, sig, types); err != nil {
					return nil, err
				}
				if err := validateConsentTokenFunctionStorageV1(
					fn.Pos,
					fullName,
					sig,
					types,
					fn.ExportName != "",
				); err != nil {
					return nil, err
				}
				checked.FuncSigs[fullName] = sig
				continue
			}
			retName, err := resolveTypeName(&fn.ReturnType, module, imports)
			if err != nil {
				return nil, err
			}
			returnFunctionType := fn.ReturnType.Kind == frontend.TypeRefFunction
			returnFunctionParams := []string(nil)
			returnFunctionParamOwnership := []string(nil)
			returnFunctionReturn := ""
			returnFunctionReturnOwnership := ""
			returnFunctionThrows := ""
			returnFunctionEffects := []string(nil)
			if returnFunctionType {
				returnFunctionParams,
					returnFunctionReturn,
					returnFunctionEffects,
					err = functionTypeRefSignatureAndEffects(

					fn.ReturnType,

					module,

					imports,
				)
				if err != nil {
					return nil, err
				}
				returnFunctionParamOwnership = functionTypeRefParamOwnership(
					fn.ReturnType,
				)
				returnFunctionReturnOwnership = functionTypeRefReturnOwnership(
					fn.ReturnType,
				)
				returnFunctionThrows, err = functionTypeRefThrowsType(
					fn.ReturnType,
					module,
					imports,
				)
				if err != nil {
					return nil, err
				}
			}
			fn.ReturnType.Name = retName
			retInfo, err := buildType(retName)
			if err != nil {
				return nil, err
			}
			if err := ensureTypeVisible(retName, retInfo, module, fn.ReturnType.At); err != nil {
				return nil, err
			}
			throwsType := ""
			returnSlots := retInfo.SlotCount
			if fn.HasThrows {
				resolvedThrows, err := resolveTypeName(&fn.Throws, module, imports)
				if err != nil {
					return nil, err
				}
				fn.Throws.Name = resolvedThrows
				throwInfo, err := buildType(resolvedThrows)
				if err != nil {
					return nil, err
				}
				if err := ensureTypeVisible(resolvedThrows, throwInfo, module, fn.Throws.At); err != nil {
					return nil, err
				}
				throwsType = resolvedThrows
				returnSlots = throwingReturnSlots(
					retInfo.SlotCount,
					throwInfo.SlotCount,
				)
			}
			effects, err := normalizeEffects(fn.Uses, fn.Pos)
			if err != nil {
				return nil, err
			}
			paramTypes := make([]string, 0, len(fn.Params))
			paramNames := make([]string, 0, len(fn.Params))
			paramOwnership := make([]string, 0, len(fn.Params))
			paramSlots := 0
			for i := range fn.Params {
				param := &fn.Params[i]
				resolved, err := resolveTypeName(&param.Type, module, imports)
				if err != nil {
					return nil, err
				}
				param.Type.Name = resolved
				info, err := buildType(resolved)
				if err != nil {
					return nil, err
				}
				if err := ensureTypeVisible(resolved, info, module, param.At); err != nil {
					return nil, err
				}
				paramNames = append(paramNames, param.Name)
				paramTypes = append(paramTypes, resolved)
				paramOwnership = append(paramOwnership, param.Ownership)
				paramSlots += info.SlotCount
			}
			paramTypeByName := make(map[string]string, len(paramNames))
			for i, name := range paramNames {
				paramTypeByName[name] = paramTypes[i]
			}
			if err := validateExportedOpaqueABISignature(
				module,
				fn,
				paramTypeByName,
				retName,
				types,
			); err != nil {
				return nil, err
			}
			if err := validateFunctionPolicyClauses(
				fn,
				effects,
				paramTypeByName,
				retName,
				throwsType,
				types,
			); err != nil {
				return nil, err
			}
			compilerOwnedSurfaceLaneRawExport, err :=
				compilerOwnedSurfaceLaneRawExportV1(
					module,
					fn,
					paramTypes,
					paramSlots,
					retName,
					returnSlots,
					effects,
				)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", frontend.FormatPos(fn.Pos), err)
			}
			if err := exportPrivacyOrder.validateSignature(
				fn,
				fn.ExportName != "" && !compilerOwnedSurfaceLaneRawExport,
				effects,
			); err != nil {
				return nil, err
			}
			policy, err := parseFunctionClausePolicy(fn)
			if err != nil {
				return nil, err
			}
			if err := bindConsentTokenMoveOwnershipV1(fn, policy); err != nil {
				return nil, err
			}
			for i := range fn.Params {
				paramOwnership[i] = fn.Params[i].Ownership
			}
			sig, err := buildDeclaredFuncSig(fullName, funcSigSpec{
				Public:                       declarationIsPublic(file, fn.Public),
				HasNoAlloc:                   policy.hasNoAlloc,
				HasNoBlock:                   policy.hasNoBlock,
				HasRealtime:                  policy.hasRealtime,
				HasBudget:                    policy.hasBudget,
				Budget:                       policy.budget,
				ParamNames:                   paramNames,
				ParamTypes:                   paramTypes,
				ParamFunctionTypes:           paramFunctionKinds(fn.Params),
				ParamFunctionParams:          paramFunctionParamTypes(fn.Params),
				ParamFunctionOwnership:       paramFunctionOwnership(fn.Params),
				ParamFunctionReturns:         paramFunctionReturnTypes(fn.Params),
				ParamFunctionReturnOwnership: paramFunctionReturnOwnership(fn.Params),
				ParamFunctionThrows: paramFunctionThrowsTypes(
					fn.Params,
					module,
					imports,
				),
				ParamFunctionEffects:          paramFunctionEffectTypes(fn.Params),
				ParamOwnership:                paramOwnership,
				ParamSlots:                    paramSlots,
				ReturnType:                    retName,
				ReturnOwnership:               fn.ReturnOwnership,
				ReturnFunctionType:            returnFunctionType,
				ReturnFunctionParams:          returnFunctionParams,
				ReturnFunctionParamOwnership:  returnFunctionParamOwnership,
				ReturnFunctionReturn:          returnFunctionReturn,
				ReturnFunctionReturnOwnership: returnFunctionReturnOwnership,
				ReturnFunctionThrows:          returnFunctionThrows,
				ReturnFunctionEffects:         returnFunctionEffects,
				ThrowsType:                    throwsType,
				Async:                         fn.Async,
				ReturnSlots:                   returnSlots,
				ReturnRegionParam:             regionNone,
				ReturnResourceParam: initialReturnResourceParam(
					retName,
					types,
				),
				ReturnResourcePath: "",
				ActorStateDescriptor: cloneActorStateDescriptorV1(
					actorStateDescriptorsByMethod[fullName],
				),
				Effects: effects,
			}, types)
			if err != nil {
				return nil, err
			}
			if (sig.Generic || len(fn.TypeParams) != 0) &&
				genericFunctionNeedsAggregateReleaseQuarantine(
					fn,
					types,
					module,
					imports,
				) {
				sig.ReleaseLifecycleUnsupported =
					ReleaseLifecycleUnsupportedAggregateTransferV1
			}
			sig.ReleaseContractLocal = !interfaceModule
			if interfaceModule {
				sig, err = applySemanticInterfaceContractOrLegacyPolicy(
					fn,
					fullName,
					sig,
					interfaceContractSet,
				)
				if err != nil {
					return nil, err
				}
			}
			if err := validateMemoryRawFunctionStorageV1(fn.Pos, fullName, sig, types); err != nil {
				return nil, err
			}
			if err := validateConsentTokenFunctionStorageV1(
				fn.Pos,
				fullName,
				sig,
				types,
				fn.ExportName != "",
			); err != nil {
				return nil, err
			}
			if surfaceTextIntrinsicModuleV1 {
				if err := semanticsmodel.BindFuncSigSurfaceTextIntrinsicV1(
					fullName,
					fn.SurfaceTextIntrinsic,
					&sig,
					types,
				); err != nil {
					return nil, fmt.Errorf("%s: %w", frontend.FormatPos(fn.Pos), err)
				}
			}
			checked.FuncSigs[fullName] = sig
		}
	}

	if err := addPublicImportFunctionAliases(world, checked.FuncSigs); err != nil {
		return nil, err
	}
	if err := relocateSemanticInterfaceContractSymbols(
		world,
		checked.FuncSigs,
		interfaceContracts,
	); err != nil {
		return nil, err
	}
	if err := seedAggregateReleaseQuarantine(
		world.Files,
		world.InterfaceModules,
		checked.FuncSigs,
		types,
		opt.CanonicalAggregateReleaseV1,
	); err != nil {
		return nil, err
	}
	instantiatedEnumCollectionSingletonsV12, err :=
		collectInstantiatedEnumCollectionSingletonsV12(world, checked.FuncSigs, types)
	if err != nil {
		return nil, err
	}

	for _, file := range world.Files {
		module := file.Module
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		for _, impl := range file.Impls {
			typeName, err := resolveTypeName(&impl.Type, module, imports)
			if err != nil {
				return nil, err
			}
			protoName, err := resolveTypeName(&impl.Protocol, module, imports)
			if err != nil {
				return nil, err
			}
			impl.Type.Name = typeName
			impl.Protocol.Name = protoName
			if _, ok := types[typeName]; !ok {
				return nil, fmt.Errorf(
					"%s: impl target type '%s' is not defined",
					frontend.FormatPos(impl.Type.At),
					typeName,
				)
			}
			typeInfo := types[typeName]
			if err := ensureTypeVisible(typeName, typeInfo, module, impl.Type.At); err != nil {
				return nil, err
			}
			implKey := typeName + "->" + protoName
			if first, exists := seenImpls[implKey]; exists {
				return nil, fmt.Errorf(
					"%s: duplicate impl conformance '%s: %s' (first at %s)",
					frontend.FormatPos(impl.At),
					typeName,
					protoName,
					frontend.FormatPos(first),
				)
			}
			seenImpls[implKey] = impl.At
			proto, ok := protocols[protoName]
			if !ok {
				if _, isType := types[protoName]; isType {
					return nil, fmt.Errorf(
						"%s: impl protocol '%s' must name a protocol, got non-protocol type '%s'",
						frontend.FormatPos(impl.Protocol.At),
						displayTypeName(protoName, module),
						displayTypeName(protoName, module),
					)
				}
				return nil, fmt.Errorf(
					"%s: protocol '%s' is not defined",
					frontend.FormatPos(impl.Protocol.At),
					protoName,
				)
			}
			if !symbolBelongsToModule(protoName, module) && !proto.public {
				return nil, fmt.Errorf(
					"%s: private protocol '%s' is not visible from module '%s'",
					frontend.FormatPos(impl.Protocol.At),
					protoName,
					module,
				)
			}
			for _, req := range proto.decl.Requirements {
				methodName := typeName + "." + req.Name
				method, methodModule, methodImports, err := findFuncDecl(
					world,
					methodName,
				)
				if err != nil {
					return nil, err
				}
				if method == nil {
					return nil, fmt.Errorf(
						"%s: type '%s' is missing protocol requirement '%s'",
						frontend.FormatPos(impl.At),
						typeName,
						req.Name,
					)
				}
				if err := compareProtocolRequirement(
					typeName,
					protoName,
					req,
					method,
					methodModule,
					methodImports,
				); err != nil {
					return nil, err
				}
			}
		}
	}

	for name, sig := range builtinSigs {
		sig.Public = true
		checked.FuncSigs[name] = sig
	}
	if err := checkUIDecls(world, &checked, types); err != nil {
		return nil, err
	}

	if len(checked.FuncSigs) == 0 {
		return nil, fmt.Errorf("no functions found")
	}
	for name, cached := range opt.CachedFuncSigs {
		if _, ok := opt.CachedFunctions[name]; ok {
			checked.FuncSigs[name] = cached
		}
	}
	if err := bindInitialFunctionPrivacySummariesV1(checked.FuncSigs); err != nil {
		return nil, err
	}

	analysisFiles := worldFilesImportsFirst(world)
	// Every convergence check below digests each function's contract again. One
	// memo for the whole check computes a digest only for a signature that
	// differs from the last one digested under that name, and the digests of
	// the builtins come from the earlier checks of this process.
	builtinContractDigests, _ := builtinFuncSigShares()
	contractDigests := semanticsmodel.NewFunctionContractDigestMemoSharing(
		builtinContractDigests,
	)
	interproceduralPlan, interproceduralFuncs, err := buildSemanticInterproceduralPlan(
		world,
		analysisFiles,
		checked.FuncSigs,
		types,
		checked.GlobalsByModule,
		opt.CachedFunctions,
		contractDigests,
	)
	if err != nil {
		return nil, err
	}
	collectionFieldCandidate := ""
	if len(collectionFieldScope.structs) != 0 {
		collectionFieldCandidate = collectionFieldReturnCandidateV1(
			world.EntryModule, interproceduralFuncs, checked.FuncSigs, types,
			collectionFieldScope,
		)
	}
	if err := seedOwnedAllocationSliceReturnGreatestFixedPoint(
		checked.FuncSigs,
		types,
		interproceduralFuncs,
		opt.CanonicalAggregateReleaseV1,
	); err != nil {
		return nil, err
	}
	seedGlobalOwnedWritebackFactsV10(world, opt, &checked)
	if err := seedAggregateConsumeSinkParamFixedPointV1(
		checked.FuncSigs,
		types,
		interproceduralFuncs,
		opt.CanonicalAggregateReleaseV1,
	); err != nil {
		return nil, err
	}
	callSnapshots := make(map[string]map[*frontend.CallExpr]semanticCallSnapshotV1)
	for name, context := range interproceduralFuncs {
		if context.fn != nil && !context.interfaceModule {
			callSnapshots[name] = captureSemanticCallSnapshotsV1(context.fn.Body)
		}
	}
	functionReturnSecretTaint := make(map[string]bool)
	functionParamSecretTaint := make(map[string]map[string]bool)
	interproceduralNames := make([]string, 0, len(interproceduralFuncs))
	for _, scc := range interproceduralPlan.SCCs {
		interproceduralNames = append(interproceduralNames, scc...)
	}
	sort.Strings(interproceduralNames)
	maxGlobalTaintIterations := len(interproceduralPlan.SCCs) + 1
	if maxGlobalTaintIterations < 1 {
		maxGlobalTaintIterations = 1
	}
	globalTaintConverged := false
	for globalIter := 0; globalIter < maxGlobalTaintIterations; globalIter++ {
		beforeGlobalDigests, err := semanticInterproceduralDigestVector(
			interproceduralNames,
			checked.FuncSigs,
			contractDigests,
		)
		if err != nil {
			return nil, err
		}
		beforeGlobalSideDigest := semanticInterproceduralSideDigest(
			functionReturnSecretTaint,
			functionParamSecretTaint,
		)
		for _, scc := range interproceduralPlan.SCCs {
			for iter := 0; iter < semanticsflow.MaxInterproceduralSCCIterations; iter++ {
				beforeDigests, err := semanticInterproceduralDigestVector(
					scc,
					checked.FuncSigs,
					contractDigests,
				)
				if err != nil {
					return nil, err
				}
				beforeSideDigest := semanticInterproceduralSideDigest(
					functionReturnSecretTaint,
					functionParamSecretTaint,
				)
				for _, fullName := range scc {
					ctx, ok := interproceduralFuncs[fullName]
					if !ok {
						continue
					}
					fn := ctx.fn
					restoreSemanticCallSnapshotsV1(callSnapshots[fullName])
					module := ctx.module
					interfaceModule := ctx.interfaceModule
					imports := ctx.imports
					globals := ctx.globals
					if interfaceModule {
						if interfaceContracts[module].hasBlock {
							continue
						}
						sig := checked.FuncSigs[fullName]
						updated, err := applyInterfaceFunctionReturnMetadata(
							&sig,
							fn,
							globals,
							checked.FuncSigs,
							types,
							module,
							imports,
						)
						if err != nil {
							return nil, err
						}
						if updated {
							checked.FuncSigs[fullName] = sig
						}
						continue
					}
					if len(fn.TypeParams) > 0 {
						continue
					}
					if fn.SurfaceTextIntrinsic != "" {
						continue
					}
					if len(fn.Body) == 0 {
						return nil, fmt.Errorf("function '%s' must have a body", fullName)
					}

					locals := make(map[string]LocalInfo)
					scopeInfo := newScopeInfo()
					slotIndex := 0
					for _, param := range fn.Params {
						if _, exists := locals[param.Name]; exists {
							return nil, fmt.Errorf(
								"%s: duplicate local '%s'",
								frontend.FormatPos(param.At),
								param.Name,
							)
						}
						paramTypeName, err := resolveTypeName(&param.Type, module, imports)
						if err != nil {
							return nil, err
						}
						param.Type.Name = paramTypeName
						info, err := buildType(paramTypeName)
						if err != nil {
							return nil, err
						}
						functionTypeValue := param.Type.Kind == frontend.TypeRefFunction
						functionParamTypes := []string(nil)
						functionParamOwnership := []string(nil)
						functionReturnType := ""
						functionReturnOwnership := ""
						functionThrowsType := ""
						functionEffects := []string(nil)
						if functionTypeValue {
							functionParamTypes,
								functionReturnType,
								functionEffects,
								err = functionTypeRefSignatureAndEffects(

								param.Type,

								module,

								imports,
							)
							if err != nil {
								return nil, err
							}
							functionParamOwnership = functionTypeRefParamOwnership(
								param.Type,
							)
							functionReturnOwnership = functionTypeRefReturnOwnership(
								param.Type,
							)
							functionThrowsType, err = functionTypeRefThrowsType(
								param.Type,
								module,
								imports,
							)
							if err != nil {
								return nil, err
							}
						}
						locals[param.Name] = LocalInfo{
							Base:              slotIndex,
							SlotCount:         info.SlotCount,
							TypeName:          paramTypeName,
							Mutable:           param.Ownership == "inout",
							FunctionTypeValue: functionTypeValue,
							FunctionParamName: functionParamNameForParam(
								param.Name,
								functionTypeValue,
							),
							FunctionParamTypes:      functionParamTypes,
							FunctionParamOwnership:  functionParamOwnership,
							FunctionReturnType:      functionReturnType,
							FunctionReturnOwnership: functionReturnOwnership,
							FunctionThrowsType:      functionThrowsType,
							FunctionEffects:         functionEffects,
							FunctionFields: functionFieldsForStructParameter(
								param.Name,
								paramTypeName,
								types,
							),
							EnumPayloadFunctions: enumPayloadFunctionsForEnumParameter(
								param.Name,
								paramTypeName,
								types,
							),
							EnumPayloadFields: enumPayloadFieldsForStructParameter(
								param.Name,
								paramTypeName,
								types,
							),
						}
						scopeInfo.localScopes[param.Name] = regionNone
						slotIndex += info.SlotCount
					}
					if fields, ok := actorStateFieldsByMethod[fullName]; ok {
						if err := injectActorStateLocals(fields, locals, scopeInfo); err != nil {
							return nil, err
						}
					}
					if err := prepareCollectionOptionalLocalTypesV4(
						fn, types, module, imports, opt, scopeInfo,
					); err != nil {
						return nil, err
					}
					if err := collectLocals(
						fn.Body,
						locals,
						&slotIndex,
						checked.FuncSigs,
						types,
						module,
						imports,
						scopeInfo,
						globals,
					); err != nil {
						return nil, err
					}
					if err := validateMemoryRawAsyncLocalsV1(
						fn.Pos,
						fullName,
						checked.FuncSigs[fullName],
						locals,
						types,
					); err != nil {
						return nil, err
					}
					if err := validateConsentTokenAsyncLocalsV1(
						fn.Pos,
						fullName,
						checked.FuncSigs[fullName],
						locals,
						types,
					); err != nil {
						return nil, err
					}
					if !stmtListEndsWithReturnTyped(
						fn.Body,
						locals,
						globals,
						checked.FuncSigs,
						types,
						module,
						imports,
					) {
						if checked.FuncSigs[fullName].ReturnType == "void" {
							fn.Body = append(fn.Body, &frontend.ReturnStmt{
								At: fn.Pos, Value: &frontend.UnitExpr{At: fn.Pos},
							})
						} else {
							if err := reportStmtListMatchPayloadDiagnostics(fn.Body, module); err != nil {
								return nil, err
							}
							return nil, fmt.Errorf(
								"function '%s' must end with return",
								fullName,
							)
						}
					}
					if err := reportStmtListMatchPayloadDiagnostics(fn.Body, module); err != nil {
						return nil, err
					}
					state := newRegionState(scopeInfo)
					state.canonicalAggregateReleaseV1 = opt.CanonicalAggregateReleaseV1
					state.explicitMemoryRuntimeV2 = opt.CanonicalAggregateReleaseV1 &&
						opt.ExplicitMemoryRuntimeV2
					state.instantiatedEnumCollectionSingletonsV12 =
						instantiatedEnumCollectionSingletonsV12
					state.inoutReleaseParams = fn.Params
					state.borrowArgFactsV2 = newBorrowArgFactsV2(fn, state.explicitMemoryRuntimeV2)
					if fields, ok := actorStateFieldsByMethod[fullName]; ok {
						state.actorStateFields = fields
					}
					initParamRegions(fn.Params, state, types)
					sig := checked.FuncSigs[fullName]
					state.ownedSliceAlternativeReturnV12 = newOwnedSliceAlternativeReturnV12(
						fn,
						sig,
						state.explicitMemoryRuntimeV2,
					)
					initOwnedAllocationSliceParams(fn.Params, state, types)
					state.ownedStringRecursionV16 = newOwnedStringRecursionV16(
						fn, fullName, sig, state.explicitMemoryRuntimeV2,
					)
					state.ownedStringMatchLetV16 = state.explicitMemoryRuntimeV2 &&
						ownedStringMatchLetResultV17(sig, types)
					inoutOwnedSlicesByFuncV2[fullName], err = checkProcessRootInoutReassignV10(
						fn, sig, checked.FuncSigs, types, module, imports, state, opt, locals)
					if err != nil {
						return nil, err
					}
					state.throwType = sig.ThrowsType
					state.async = sig.Async
					effects := newEffectContext(
						fullName,
						sig.Effects,
						fn.Uses,
						strings.HasPrefix(module, "__"),
					)
					effects.capsulePerms = capsulePermissionsByModule[module]
					borrowedParams := make(map[string]struct{})
					inoutParams := make(map[string]struct{})
					for _, param := range fn.Params {
						if param.Ownership == "borrow" {
							borrowedParams[param.Name] = struct{}{}
						} else if param.Ownership == "inout" {
							inoutParams[param.Name] = struct{}{}
						}
					}
					policy, err := parseFunctionClausePolicy(fn)
					if err != nil {
						return nil, err
					}
					analysis := newFunctionAnalysisState(
						fn,
						policy,
						fullName,
						functionReturnSecretTaint,
						functionParamSecretTaint,
						types,
					)
					// This is a source-shape candidate, not release admission. The
					// checked loop body and predecessor-indexed PLIR row still have
					// independent obligations after this semantic fixed point.
					if opt.CanonicalAggregateReleaseV1 {
						// The literal loop still needs the predecessor and physical proofs.
						candidate, found := precheckedLoopCurrentOwnerCandidateV1(
							CheckedFunc{
								CanonicalAggregateReleaseV1: true,
								ExplicitMemoryRuntimeV2:     opt.ExplicitMemoryRuntimeV2,
								Decl:                        fn, Module: module, Imports: imports,
								ReturnType: sig.ReturnType, ThrowsType: sig.ThrowsType,
								Async: sig.Async,
							}, types,
						)
						if found {
							analysis.loopCurrentOwnerCandidateV1 = &candidate
						}
					}
					if err := rejectOwnedSliceBranchAggregateEscapeV2(
						fn, sig, types, module, imports, state,
					); err != nil {
						return nil, err
					}
					if err := rejectOwnedSliceTryLiteralV2(
						fn, checked.FuncSigs, types, module, imports, state,
					); err != nil {
						return nil, err
					}
					if err := validateAggregateCollectionBoundaryV1(
						fn,
						sig,
						types,
						module,
						state,
						fullName == collectionFieldCandidate,
					); err != nil {
						return nil, err
					}
					if err := prepareIslandCollectionTransportV12(
						fn, locals, types, state,
					); err != nil {
						return nil, err
					}
					if err := validateCollectionOwnershipV1(
						fn,
						locals,
						globals,
						checked.FuncSigs,
						types,
						module,
						imports,
						state,
					); err != nil {
						return nil, err
					}
					if err := rejectStalePayloadReplacementV4(
						fn.Body, locals, globals, checked.FuncSigs, types, module, imports, state,
					); err != nil {
						return nil, err
					}
					if err := checkStmts(
						fn.Body,
						locals,
						globals,
						checked.FuncSigs,
						types,
						module,
						imports,
						sig.ReturnType,
						borrowedParams,
						inoutParams,
						state,
						effects,
						analysis,
					); err != nil {
						return nil, err
					}
					if err := validateHeapEnumFrameMovesV10c(fn, locals, types, state); err != nil {
						return nil, err
					}
					if err := validateSendTypedOwnedAdmissionV2(fn, analysis); err != nil {
						return nil, err
					}
					if err := refuseOwnedOptionalStructReturnV3(fn, sig, types, state); err != nil {
						return nil, err
					}
					refinedSumReturnV3 := checkedOwnedSumReturnContractV3(fn, sig, state)
					refinedSumReturnV3 = checkedOwnedSliceReturnProjectionV2(
						refinedSumReturnV3, state)
					refinedSumReturnV3 = projectIslandViewAggregateReturnV10(
						fn, refinedSumReturnV3, types, state)
					if refinedSumReturnV3.ReturnOwnership != sig.ReturnOwnership {
						sig = refinedSumReturnV3
						checked.FuncSigs[fullName] = sig
					}
					if len(state.aggregateDropOwners) != 0 {
						aggregateDropOwnersByFunc[fullName] =
							state.aggregateDropOwners
					}
					stringConcatExprsByFuncV12[fullName] = state.stringConcatExprsV12
					islandCollectionStoresByFuncV12[fullName] = state.islandCollectionStoresV12
					islandCollectionTakesByFuncV12[fullName] = state.islandCollectionTakesV12
					sumPayloadFactsByFuncV3[fullName] = state.sumPayloadMovesV3
					consumeArgTemporariesByFuncV2[fullName] = state.consumeArgTemporariesV2
					sendTypedOwnedByFuncV2[fullName] = analysis.sendTypedOwnedCallsV2
					if state.borrowArgFactsV2 != nil {
						borrowArgTemporariesByFuncV2[fullName] = state.borrowArgFactsV2.owners
					}
					if ownedAllocationSliceType(sig.ReturnType) &&
						sig.ReturnOwnership != "borrow" &&
						state.ownedSliceReturnSet && !state.ownedSliceReturn {
						return nil, ownershipDiagnosticf(
							fn.ReturnType.At,
							("borrowed slice return requires '-> borrow %s' or " +
								"'.copy()'"),
							sig.ReturnType,
						)
					}
					// Clearing the aggregate transfer marker comes before the
					// whole-function quarantines below, so a function that also
					// branches or needs a cleanup frame still picks up the
					// marker those checks raise.
					// Only the canonical lane asks the release dataflow; the
					// default lane keeps its legacy carve-outs and markers.
					if err := bindOwnedStringReturnContractV7(
						&checked, fullName, &sig, analysis, types,
					); err != nil {
						return nil, err
					}
					canonicalDataflow := opt.CanonicalAggregateReleaseV1 &&
						functionCanUseReleaseDataflowV1(
							fn, sig, checked.FuncSigs, types, module, imports, true,
							opt.ExplicitMemoryRuntimeV2,
						)
					// The v13 enum-field proof replaces the generic aggregate
					// dataflow scan for its three exact explicit-v2 shapes.
					enumFieldTransferV13 := opt.CanonicalAggregateReleaseV1 &&
						opt.ExplicitMemoryRuntimeV2 && enumFieldAggregateTransferV13(
						fn, sig, checked.FuncSigs, types, module, imports,
						interproceduralFuncs,
					)
					canonicalDataflow = canonicalDataflow || enumFieldTransferV13
					// The V14 optional `none` catch proof reads the binding
					// as the call's own result on explicit v2.
					canonicalDataflow = canonicalDataflow ||
						opt.CanonicalAggregateReleaseV1 && opt.ExplicitMemoryRuntimeV2 &&
							throwingOptionalCatchTransferV14(
								fn, sig, checked.FuncSigs, types, module, imports,
							)
					if sig.ReleaseLifecycleUnsupported ==
						ReleaseLifecycleUnsupportedAggregateTransferV1 && canonicalDataflow {
						sig.ReleaseLifecycleUnsupported = ""
						checked.FuncSigs[fullName] = sig
					}
					if analysis.releaseLifecycleUnsupported ==
						ReleaseLifecycleUnsupportedAggregateTransferV1 &&
						(canonicalDataflow ||
							functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
								fn, sig, types, module, imports,
							) || !opt.CanonicalAggregateReleaseV1 &&
							legacyAggregateTransferProofV1(
								fn, sig, checked.FuncSigs, types, module, imports,
							)) {
						analysis.releaseLifecycleUnsupported = ""
					}
					if opt.CanonicalAggregateReleaseV1 && !enumFieldTransferV13 &&
						functionNeedsAggregateDataflowQuarantineV1(
							fn, checked.FuncSigs, types, module, imports, true,
							opt.ExplicitMemoryRuntimeV2,
						) {
						markReleaseLifecycleAggregateTransfer(analysis)
					}
					if functionNeedsCleanupFrameReleaseQuarantine(
						fn,
						sig,
						checked.FuncSigs,
						types,
						module,
						imports,
						opt.CanonicalAggregateReleaseV1,
					) {
						markReleaseLifecycleCleanupFrame(analysis)
					}
					if functionNeedsControlFlowReleaseQuarantine(
						fn,
						sig,
						checked.FuncSigs,
						types,
						module,
						imports,
						opt.CanonicalAggregateReleaseV1,
						opt.ExplicitMemoryRuntimeV2,
					) {
						markReleaseLifecycleControlFlow(analysis)
					}
					if analysis.releaseLifecycleUnsupported != "" &&
						sig.ReleaseLifecycleUnsupported == "" {
						sig.ReleaseLifecycleUnsupported =
							analysis.releaseLifecycleUnsupported
						checked.FuncSigs[fullName] = sig
					}
					if ownedAllocationValueTypeV1(
						sig.ReturnType, opt.CanonicalAggregateReleaseV1,
					) && sig.ReturnOwnership != "borrow" {
						var returnRelease *releasecontract.ReleaseDescriptorRefV1
						if state.ownedSliceReturnSet && state.ownedSliceReturn {
							derived, err := deriveSemanticOwnedAllocationSliceDescriptor(
								sig.ReturnType,
							)
							if err != nil {
								return nil, err
							}
							returnRelease = cloneSemanticReleaseRef(derived.Root)
						}
						if !reflect.DeepEqual(
							sig.ReturnReleaseDescriptor,
							returnRelease,
						) {
							sig.ReturnReleaseDescriptor = returnRelease
							checked.FuncSigs[fullName] = sig
						}
					}
					newInoutSliceOwnerSummary := inoutSliceOwnerSummaryForState(
						fn.Params,
						types,
						state,
					)
					if state.canonicalAggregateReleaseV1 {
						newInoutSliceOwnerSummary = mergeInoutReleaseExitsV1(
							newInoutSliceOwnerSummary, state.inoutReleaseExits,
						)
						state.refineInoutReleaseSummaryV1(newInoutSliceOwnerSummary)
					}
					if !reflect.DeepEqual(
						sig.InoutSliceOwnerSummary,
						newInoutSliceOwnerSummary,
					) {
						sig.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
							newInoutSliceOwnerSummary,
						)
						checked.FuncSigs[fullName] = sig
					}
					newReturnParam := regionNone
					newReturnRegionSummary := ReturnRegionSummary(nil)
					if len(state.returnRegionSummary) > 0 {
						newReturnRegionSummary = cloneReturnRegionSummary(
							state.returnRegionSummary,
						)
						commonParam := regionNone
						for _, paramIndex := range newReturnRegionSummary {
							if commonParam == regionNone {
								commonParam = paramIndex
								continue
							}
							if commonParam != paramIndex {
								commonParam = regionUnknown
								break
							}
						}
						if commonParam >= 0 {
							newReturnParam = commonParam
						}
					} else if state.returnRegionSet && state.returnRegion < regionNone {
						idx, ok := state.paramRegionIndex[state.returnRegion]
						if !ok {
							return nil, fmt.Errorf(
								"%s: return region does not match parameter",
								frontend.FormatPos(fn.Pos),
							)
						}
						newReturnParam = idx
					}
					if sig.ReturnRegionParam != newReturnParam ||
						!returnRegionSummariesEqual(
							sig.ReturnRegionSummary,
							newReturnRegionSummary,
						) {
						sig.ReturnRegionParam = newReturnParam
						sig.ReturnRegionSummary = newReturnRegionSummary
						checked.FuncSigs[fullName] = sig
					}
					newReturnOwnerSummary := cloneReturnResourceSummary(
						state.returnOwnerSummary,
					)
					newReturnOwnerSummary = refineAggregateBorrowReturnPathsV2(
						fn, sig, newReturnOwnerSummary, locals, checked.FuncSigs, types,
						module, imports, state.explicitMemoryRuntimeV2,
					)
					newReturnOwnerSummary = projectIslandViewAggregateOwnerSummaryV10(
						fn, sig, newReturnOwnerSummary, types, state)
					if !returnResourceSummariesEqual(
						sig.ReturnOwnerSummary,
						newReturnOwnerSummary,
					) {
						sig.ReturnOwnerSummary = newReturnOwnerSummary
						checked.FuncSigs[fullName] = sig
					}
					newReturnResourceParam := regionNone
					newReturnResourcePath := ""
					newReturnResourceSummary := ReturnResourceSummary(nil)
					if typeContainsResourceHandle(sig.ReturnType, types) &&
						state.returnResourceSet {
						newReturnResourceParam = state.returnResourceParam
						newReturnResourcePath = state.returnResourcePath
						newReturnResourceSummary = cloneReturnResourceSummary(
							state.returnResourceSummary,
						)
					} else if typeContainsResourceHandle(sig.ReturnType, types) && state.returnResourceUnknown {
						newReturnResourceParam = regionUnknown
					}
					if sig.ReturnResourceParam != newReturnResourceParam ||
						sig.ReturnResourcePath != newReturnResourcePath ||
						!returnResourceSummariesEqual(
							sig.ReturnResourceSummary,
							newReturnResourceSummary,
						) {
						sig.ReturnResourceParam = newReturnResourceParam
						sig.ReturnResourcePath = newReturnResourcePath
						sig.ReturnResourceSummary = newReturnResourceSummary
						checked.FuncSigs[fullName] = sig
					}
					if err := validateIslandBorrowedAggregateBodyV10(fn, sig, locals, types, state); err != nil {
						return nil, err
					}
					newThrowResourceSummary := ReturnResourceSummary(nil)
					if typeContainsResourceHandle(sig.ThrowsType, types) &&
						len(state.throwResourceSummary) > 0 {
						newThrowResourceSummary = cloneReturnResourceSummary(
							state.throwResourceSummary,
						)
					}
					if !returnResourceSummariesEqual(
						sig.ThrowResourceSummary,
						newThrowResourceSummary,
					) {
						sig.ThrowResourceSummary = newThrowResourceSummary
						checked.FuncSigs[fullName] = sig
					}
					if sig.TouchesMutableGlobals != analysis.touchesMutableGlobals {
						sig.TouchesMutableGlobals = analysis.touchesMutableGlobals
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionSymbol != analysis.returnFunctionSymbol {
						sig.ReturnFunctionSymbol = analysis.returnFunctionSymbol
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionParamName != analysis.returnFunctionParamName {
						sig.ReturnFunctionParamName = analysis.returnFunctionParamName
						checked.FuncSigs[fullName] = sig
					}
					if !closureCapturesEqual(
						sig.ReturnFunctionCaptures,
						analysis.returnFunctionCaptures,
					) {
						sig.ReturnFunctionCaptures = append(
							[]frontend.ClosureCapture(nil),
							analysis.returnFunctionCaptures...)
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionEscapeKind != analysis.returnFunctionEscapeKind {
						sig.ReturnFunctionEscapeKind = analysis.returnFunctionEscapeKind
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionHandleValue != analysis.returnFunctionHandleValue {
						sig.ReturnFunctionHandleValue = analysis.returnFunctionHandleValue
						checked.FuncSigs[fullName] = sig
					}
					desiredReturnSlots := sig.ReturnSlots
					if sig.ReturnFunctionHandleValue {
						desiredReturnSlots = CallableHandleSlotCount
					}
					if sig.ReturnSlots != desiredReturnSlots {
						sig.ReturnSlots = desiredReturnSlots
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionTouchesMutableGlobals != analysis.returnFunctionTouchesMutableGlobals {
						sig.ReturnFunctionTouchesMutableGlobals = analysis.returnFunctionTouchesMutableGlobals
						checked.FuncSigs[fullName] = sig
					}
					if !functionFieldMapsEqual(
						sig.ReturnFunctionFields,
						analysis.returnFunctionFields,
					) {
						sig.ReturnFunctionFields = cloneFunctionFieldMap(
							analysis.returnFunctionFields,
						)
						checked.FuncSigs[fullName] = sig
					}
					if !functionFieldMapsEqual(
						sig.ReturnEnumPayloadFunctions,
						analysis.returnEnumPayloadFunctions,
					) {
						sig.ReturnEnumPayloadFunctions = cloneFunctionFieldMap(
							analysis.returnEnumPayloadFunctions,
						)
						checked.FuncSigs[fullName] = sig
					}
					if !functionFieldMapsEqual(
						sig.ReturnEnumPayloadFields,
						analysis.returnEnumPayloadFields,
					) {
						sig.ReturnEnumPayloadFields = cloneFunctionFieldMap(
							analysis.returnEnumPayloadFields,
						)
						checked.FuncSigs[fullName] = sig
					}
					privacySummary, err := deriveAnalyzedFunctionPrivacySummaryV1(
						fullName,
						sig,
						analysis,
					)
					if err != nil {
						return nil, err
					}
					if sig.Privacy == nil || !reflect.DeepEqual(*sig.Privacy, privacySummary) {
						sig.Privacy = &privacySummary
						checked.FuncSigs[fullName] = sig
					}
					if functionReturnSecretTaint[fullName] != analysis.returnSecretTaint {
						functionReturnSecretTaint[fullName] = analysis.returnSecretTaint
					}
				}
				afterDigests, err := semanticInterproceduralDigestVector(
					scc,
					checked.FuncSigs,
					contractDigests,
				)
				if err != nil {
					return nil, err
				}
				afterSideDigest := semanticInterproceduralSideDigest(
					functionReturnSecretTaint,
					functionParamSecretTaint,
				)
				if reflect.DeepEqual(beforeDigests, afterDigests) &&
					beforeSideDigest == afterSideDigest {
					break
				}
				if iter == semanticsflow.MaxInterproceduralSCCIterations-1 {
					return nil, fmt.Errorf(
						"interprocedural semantic contract fixed point did not converge for SCC %s",
						strings.Join(scc, ","),
					)
				}
			}
		}
		afterGlobalDigests, err := semanticInterproceduralDigestVector(
			interproceduralNames,
			checked.FuncSigs,
			contractDigests,
		)
		if err != nil {
			return nil, err
		}
		afterGlobalSideDigest := semanticInterproceduralSideDigest(
			functionReturnSecretTaint,
			functionParamSecretTaint,
		)
		if reflect.DeepEqual(beforeGlobalDigests, afterGlobalDigests) &&
			beforeGlobalSideDigest == afterGlobalSideDigest {
			globalTaintConverged = true
			break
		}
		if globalIter == maxGlobalTaintIterations-1 {
			return nil, fmt.Errorf(
				"global privacy/effects fixed point did not converge after %d iterations",
				maxGlobalTaintIterations,
			)
		}
	}
	if !globalTaintConverged {
		return nil, fmt.Errorf("global privacy/effects fixed point did not converge")
	}
	for name, sig := range checked.FuncSigs {
		if typeContainsResourceHandle(sig.ReturnType, types) &&
			sig.ReturnResourceParam == regionUnknown &&
			len(sig.ReturnResourceSummary) == 0 {
			return nil, fmt.Errorf(
				"resource return provenance could not be inferred for function '%s'",
				name,
			)
		}
	}
	for _, file := range analysisFiles {
		module := file.Module
		if world.InterfaceModules[module] {
			continue
		}
		for _, fn := range file.Funcs {
			if len(fn.TypeParams) > 0 {
				continue
			}
			fullName := checkedFuncFullName(module, fn)
			paramTypeByName := make(map[string]string, len(fn.Params))
			for _, param := range fn.Params {
				paramTypeByName[param.Name] = param.Type.Name
			}
			if err := validateExportedConsentTokenABISignature(
				module,
				fn,
				paramTypeByName,
				fn.ReturnType.Name,
				types,
			); err != nil {
				return nil, err
			}
			sig := checked.FuncSigs[fullName]
			if err := validateExportedThrowingABISignature(module, fn, sig.ThrowsType); err != nil {
				return nil, err
			}
		}
	}
	if err := exportPrivacyOrder.finish(); err != nil {
		return nil, err
	}
	if err := validateBudgetContexts(world, checked.FuncSigs); err != nil {
		return nil, err
	}

	for _, file := range analysisFiles {
		module := file.Module
		interfaceModule := world.InterfaceModules[module]
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		globals := checked.GlobalsByModule[module]
		for _, fn := range file.Funcs {
			fullName := checkedFuncFullName(module, fn)
			if interfaceModule {
				continue
			}
			if len(fn.TypeParams) > 0 {
				continue
			}
			if fn.Name == "main" {
				if module != world.EntryModule {
					return nil, fmt.Errorf(
						"%s: main must be in entry module",
						frontend.FormatPos(fn.Pos),
					)
				}
				if len(fn.Params) != 0 {
					return nil, fmt.Errorf(
						"%s: main must not have parameters",
						frontend.FormatPos(fn.Pos),
					)
				}
				if checked.FuncSigs[fullName].ReturnType != "i32" {
					return nil, fmt.Errorf(
						"%s: main must return i32",
						frontend.FormatPos(fn.Pos),
					)
				}
				if checked.FuncSigs[fullName].ThrowsType != "" {
					return nil, fmt.Errorf(
						"%s: main must not throw",
						frontend.FormatPos(fn.Pos),
					)
				}
				if checked.FuncSigs[fullName].Async {
					return nil, fmt.Errorf(
						"%s: main must not be async",
						frontend.FormatPos(fn.Pos),
					)
				}
				checked.MainIndex = len(checked.Funcs)
				checked.MainName = fullName
			}
			if cached, ok := opt.CachedFunctions[fullName]; ok {
				checked.Funcs = append(checked.Funcs, cached)
				continue
			}
			locals := make(map[string]LocalInfo)
			scopeInfo := newScopeInfo()
			slotIndex := 0
			for _, param := range fn.Params {
				if _, exists := locals[param.Name]; exists {
					return nil, fmt.Errorf(
						"%s: duplicate local '%s'",
						frontend.FormatPos(param.At),
						param.Name,
					)
				}
				paramTypeName, err := resolveTypeName(&param.Type, module, imports)
				if err != nil {
					return nil, err
				}
				param.Type.Name = paramTypeName
				info, err := buildType(paramTypeName)
				if err != nil {
					return nil, err
				}
				functionTypeValue := param.Type.Kind == frontend.TypeRefFunction
				functionParamTypes := []string(nil)
				functionParamOwnership := []string(nil)
				functionReturnType := ""
				functionReturnOwnership := ""
				functionThrowsType := ""
				functionEffects := []string(nil)
				if functionTypeValue {
					functionParamTypes,
						functionReturnType,
						functionEffects,
						err = functionTypeRefSignatureAndEffects(

						param.Type,

						module,

						imports,
					)
					if err != nil {
						return nil, err
					}
					functionParamOwnership = functionTypeRefParamOwnership(param.Type)
					functionReturnOwnership = functionTypeRefReturnOwnership(param.Type)
					functionThrowsType, err = functionTypeRefThrowsType(
						param.Type,
						module,
						imports,
					)
					if err != nil {
						return nil, err
					}
				}
				locals[param.Name] = LocalInfo{
					Base:                    slotIndex,
					SlotCount:               info.SlotCount,
					TypeName:                paramTypeName,
					Mutable:                 false,
					FunctionTypeValue:       functionTypeValue,
					FunctionParamTypes:      functionParamTypes,
					FunctionParamOwnership:  functionParamOwnership,
					FunctionReturnType:      functionReturnType,
					FunctionReturnOwnership: functionReturnOwnership,
					FunctionThrowsType:      functionThrowsType,
					FunctionEffects:         functionEffects,
					FunctionFields: functionFieldsForStructParameter(
						param.Name,
						paramTypeName,
						types,
					),
					EnumPayloadFunctions: enumPayloadFunctionsForEnumParameter(
						param.Name,
						paramTypeName,
						types,
					),
					EnumPayloadFields: enumPayloadFieldsForStructParameter(
						param.Name,
						paramTypeName,
						types,
					),
				}
				scopeInfo.localScopes[param.Name] = regionNone
				slotIndex += info.SlotCount
			}
			if fields, ok := actorStateFieldsByMethod[fullName]; ok {
				if err := injectActorStateLocals(fields, locals, scopeInfo); err != nil {
					return nil, err
				}
			}
			if err := prepareCollectionOptionalLocalTypesV4(
				fn, types, module, imports, opt, scopeInfo,
			); err != nil {
				return nil, err
			}
			if err := collectLocals(
				fn.Body,
				locals,
				&slotIndex,
				checked.FuncSigs,
				types,
				module,
				imports,
				scopeInfo,
				globals,
			); err != nil {
				return nil, err
			}
			sig := checked.FuncSigs[fullName]
			localSlots := slotIndex
			materializeConsumeArgTemporaryLocalsV2(consumeArgTemporariesByFuncV2[fullName],
				locals, &localSlots, types)
			materializeBorrowArgTemporaryLocalsV2(borrowArgTemporariesByFuncV2[fullName],
				locals, &localSlots, types)
			materializeSendTypedOwnedLocalsV2(sendTypedOwnedByFuncV2[fullName], locals, &localSlots, types)
			if sig.ThrowsType != "" {
				throwInfo, err := ensureTypeInfo(sig.ThrowsType, types)
				if err != nil {
					return nil, err
				}
				localSlots += throwingScratchSlots(throwInfo.SlotCount)
			}
			var actorState map[string]ActorStateField
			if fields, ok := actorStateFieldsByMethod[fullName]; ok {
				actorState = make(map[string]ActorStateField, len(fields))
				for name, value := range fields {
					actorState[name] = value
				}
			}
			checked.Funcs = append(checked.Funcs, CheckedFunc{
				CanonicalAggregateReleaseV1: opt.CanonicalAggregateReleaseV1,
				ExplicitMemoryRuntimeV2:     opt.ExplicitMemoryRuntimeV2,
				Name:                        fullName,
				Module:                      module,
				Decl:                        fn,
				Imports:                     cloneStringMap(imports),
				Locals:                      locals,
				ActorState:                  actorState,
				LocalSlots:                  localSlots,
				ParamSlots:                  sig.ParamSlots,
				ReturnType:                  sig.ReturnType,
				ReturnOwnership:             sig.ReturnOwnership,
				ThrowsType:                  sig.ThrowsType,
				Async:                       sig.Async,
				ReturnSlots:                 sig.ReturnSlots,
				Effects:                     append([]string(nil), sig.Effects...),
				TouchesMutableGlobals:       sig.TouchesMutableGlobals,
				ActorStateDescriptor: cloneActorStateDescriptorV1(
					actorStateDescriptorsByMethod[fullName],
				),
				AggregateDropOwners: aggregateDropOwnersByFunc[fullName],

				SumPayloadMatchMovesV3: sumMatchPayloadMovesV3(sumPayloadFactsByFuncV3[fullName]),
				SumPayloadIfLetMovesV3: sumIfLetPayloadMovesV3(sumPayloadFactsByFuncV3[fullName]),

				ConsumeArgTemporariesV2: consumeArgTemporariesByFuncV2[fullName],
				BorrowArgTemporariesV2:  borrowArgTemporariesByFuncV2[fullName],
				InoutOwnedSlicesV2:      inoutOwnedSlicesByFuncV2[fullName],
				SendTypedOwnedV2:        sendTypedOwnedByFuncV2[fullName],

				GlobalOwnedRootsV10:      globalOwnedRootsFactV10(opt, fn),
				GlobalOwnedWritebacksV10: globalOwnedWritebacksFactV10(opt, fn),

				StringConcatExprsV12:      stringConcatExprsByFuncV12[fullName],
				IslandCollectionStoresV12: islandCollectionStoresByFuncV12[fullName],
				IslandCollectionTakesV12:  islandCollectionTakesByFuncV12[fullName],
			})
		}
	}

	if err := validateStaticSurfaceAppConvention(&checked, world.EntryModule); err != nil {
		return nil, err
	}

	if checked.MainIndex == -1 {
		if opt.RequireMain {
			return nil, fmt.Errorf("missing main")
		}
	}
	markPublicSyntheticCallableTargets(world, checked.FuncSigs)
	if err := validateNoActorTaskLegacyMixV1(checked.FuncSigs); err != nil {
		return nil, err
	}
	if collectionFieldCandidate != "" {
		sig := checked.FuncSigs[collectionFieldCandidate]
		contract, err := DeriveCollectionFieldResultContractV1(sig.ReturnType, checked.Types)
		if err != nil {
			return nil, err
		}
		sig.ReturnReleaseDescriptor = contract.ResultRelease.Root
		checked.FuncSigs[collectionFieldCandidate] = sig
		if err := mergeSemanticReleaseDescriptors(
			&checked, contract.ResultRelease.Pool.Descriptors,
		); err != nil {
			return nil, err
		}
	}
	if err := populateSemanticReleaseContracts(&checked); err != nil {
		return nil, err
	}
	if err := bindInoutGuardedEnumDescriptorsV13(&checked); err != nil {
		return nil, err
	}
	if err := validateConsumeArgTemporaryContractsV2(&checked); err != nil {
		return nil, err
	}
	if err := validateAsyncOwnedSuspensionBoundaryV2(&checked); err != nil {
		return nil, err
	}
	if err := validateGlobalOwnedProcessRootContractsV7(&checked); err != nil {
		return nil, err
	}
	if err := validateGlobalOwnedWritebackSourcesV10(&checked); err != nil {
		return nil, err
	}
	if err := validateFixedArrayContractsV8(&checked, opt.fixedArrayFramesV8); err != nil {
		return nil, err
	}
	if err := validateOwnedStringArrayContractsV10(
		&checked, opt.ownedStringArrayFramesV10,
	); err != nil {
		return nil, err
	}
	if err := validateOwnedStringExpressionContractsV10(
		&checked, opt.ownedStringExpressionFramesV10,
	); err != nil {
		return nil, err
	}
	if err := validateThrowingHeapSumFrameContractsV12(
		&checked, opt.throwingHeapSumFramesV12,
	); err != nil {
		return nil, err
	}
	if err := populateSurfaceTextPrivacyTemplatesV1(&checked); err != nil {
		return nil, err
	}
	if opt.CanonicalAggregateReleaseV1 && opt.ExplicitMemoryRuntimeV2 {
		if err := validateNominalOptionalCollectionScopesV4(&checked); err != nil {
			return nil, err
		}
	}

	for name := range types {
		elem, _, ok := RawPointerElement(name)
		for ok {
			if _, err := buildType(elem); err != nil {
				return nil, fmt.Errorf("invalid pointee of '%s': %w", name, err)
			}
			elem, _, ok = RawPointerElement(elem)
		}
	}
	return &checked, nil
}

// ---- checker_abi_secret_protocol.go ----

func validateExportedConsentTokenABISignature(
	_ string,
	fn *frontend.FuncDecl,
	paramTypes map[string]string,
	returnType string,
	types map[string]*TypeInfo,
) error {
	if fn == nil || fn.ExportName == "" {
		return nil
	}
	for _, param := range fn.Params {
		paramType := paramTypes[param.Name]
		if isForgeableConsentTokenType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque move-only consent token '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if exposure, ok := exportedConsentTokenABIExposureForType(paramType, types); ok {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose %s '%s' through parameter '%s' type '%s'",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
				param.Name,
				paramType,
			)
		}
	}
	if isForgeableConsentTokenType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque move-only consent token '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if exposure, ok := exportedConsentTokenABIExposureForType(returnType, types); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose %s '%s' through return type '%s'",
			fn.Name,
			exposure.Kind,
			exposure.TypeName,
			returnType,
		)
	}
	return nil
}

func validateExportedThrowingABISignature(
	_ string,
	fn *frontend.FuncDecl,
	throwsType string,
) error {
	if fn == nil || fn.ExportName == "" || strings.TrimSpace(throwsType) == "" {
		return nil
	}
	return effectDiagnosticf(
		fn.Throws.At,
		("exported function '%s' cannot throw typed error '%s'; " +
			"export a non-throwing wrapper with an explicit result type"),
		fn.Name,
		throwsType,
	)
}

func exportedConsentTokenABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	return exportedConsentTokenABIExposureForTypeVisiting(
		strings.TrimSpace(typeName),
		types,
		map[string]bool{},
	)
}

func exportedConsentTokenABIExposureForTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	if isForgeableConsentTokenType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque move-only consent token",
			TypeName: typeName,
		}, true
	}
	if elem, ok := optionalElemName(typeName); ok {
		return exportedConsentTokenABIExposureForTypeVisiting(elem, types, visiting)
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return exportedConsentTokenABIExposureForTypeVisiting(elem, types, visiting)
	}
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if exposure, ok := exportedConsentTokenABIExposureForTypeVisiting(
				field.TypeName,
				types,
				visiting,
			); ok {
				return exposure, true
			}
		}
	case TypeEnum:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if exposure, ok := exportedConsentTokenABIExposureForTypeVisiting(
					payload,
					types,
					visiting,
				); ok {
					return exposure, true
				}
			}
		}
	case TypeArray, TypeOptional:
		return exportedConsentTokenABIExposureForTypeVisiting(
			info.ElemType,
			types,
			visiting,
		)
	}
	return exportedOpaqueABIExposure{}, false
}

func isInternalRuntimeABIExport(module string, fn *frontend.FuncDecl) bool {
	if fn == nil || !strings.HasPrefix(fn.ExportName, "__tetra_") {
		return false
	}
	return module == "__rt" || strings.HasPrefix(module, "__rt.")
}

type exportedOpaqueABIExposure struct {
	Kind     string
	TypeName string
}

func exportedOpaqueABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
	allowRuntimeHandles bool,
) (exportedOpaqueABIExposure, bool) {
	return exportedOpaqueABIExposureForTypeVisiting(
		strings.TrimSpace(typeName),
		types,
		allowRuntimeHandles,
		map[string]bool{},
	)
}

func exportedDefaultStructABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	return exportedDefaultStructABIExposureForTypeVisiting(
		strings.TrimSpace(typeName),
		types,
		map[string]bool{},
	)
}

func exportedDefaultStructABIExposureForTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	if elem, ok := optionalElemName(typeName); ok {
		return exportedDefaultStructABIExposureForTypeVisiting(elem, types, visiting)
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return exportedDefaultStructABIExposureForTypeVisiting(elem, types, visiting)
	}
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStruct:
		if info.Repr != frontend.StructReprC {
			return exportedOpaqueABIExposure{
				Kind:     "default-layout struct",
				TypeName: info.Name,
			}, true
		}
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if exposure, ok := exportedDefaultStructABIExposureForTypeVisiting(
				field.TypeName,
				types,
				visiting,
			); ok {
				return exposure, true
			}
		}
	case TypeArray, TypeOptional:
		return exportedDefaultStructABIExposureForTypeVisiting(
			info.ElemType,
			types,
			visiting,
		)
	}
	return exportedOpaqueABIExposure{}, false
}

func exportedOpaqueABIExposureForTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	allowRuntimeHandles bool,
	visiting map[string]bool,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	if isMemoryRawReleaseType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque raw Memory owner",
			TypeName: typeName,
		}, true
	}
	if isOpaqueCapabilityTokenType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque capability token",
			TypeName: typeName,
		}, true
	}
	if isOpaqueIslandHandleType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque island handle",
			TypeName: typeName,
		}, true
	}
	if isFunctionTypedABIValueType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "function-typed value",
			TypeName: typeName,
		}, true
	}
	if exposure, ok := exportedRawViewABIExposureForType(typeName, types); ok {
		return exposure, true
	}
	if !allowRuntimeHandles {
		if exposure, ok := exportedBoolABIExposureForType(typeName, types); ok {
			return exposure, true
		}
	}
	if !allowRuntimeHandles && isOpaqueRuntimeHandleType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque runtime handle",
			TypeName: typeName,
		}, true
	}
	if elem, ok := optionalElemName(typeName); ok {
		if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
			elem,
			types,
			allowRuntimeHandles,
			visiting,
		); ok {
			return exposure, true
		}
		return exportedOpaqueABIExposure{
			Kind:     "forgeable optional presence tag",
			TypeName: typeName,
		}, true
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return exportedOpaqueABIExposureForTypeVisiting(
			elem,
			types,
			allowRuntimeHandles,
			visiting,
		)
	}
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
				field.TypeName,
				types,
				allowRuntimeHandles,
				visiting,
			); ok {
				return exposure, true
			}
		}
	case TypeEnum:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
					payload,
					types,
					allowRuntimeHandles,
					visiting,
				); ok {
					return exposure, true
				}
			}
		}
		return exportedOpaqueABIExposure{
			Kind:     "forgeable enum discriminant",
			TypeName: info.Name,
		}, true
	case TypeArray:
		return exportedOpaqueABIExposureForTypeVisiting(
			info.ElemType,
			types,
			allowRuntimeHandles,
			visiting,
		)
	case TypeOptional:
		if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
			info.ElemType,
			types,
			allowRuntimeHandles,
			visiting,
		); ok {
			return exposure, true
		}
		return exportedOpaqueABIExposure{
			Kind:     "forgeable optional presence tag",
			TypeName: info.Name,
		}, true
	}
	return exportedOpaqueABIExposure{}, false
}

func isOpaqueIslandHandleType(typeName string) bool {
	return strings.TrimSpace(typeName) == "island"
}

func isForgeableConsentTokenType(typeName string) bool {
	return strings.TrimSpace(typeName) == "consent.token"
}

func isFunctionTypedABIValueType(typeName string) bool {
	return strings.TrimSpace(typeName) == "fnptr"
}

func exportedBoolABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	info, ok := types[typeName]
	if !ok || info.Kind != TypeBool {
		return exportedOpaqueABIExposure{}, false
	}
	return exportedOpaqueABIExposure{
		Kind:     "unnormalized bool",
		TypeName: info.Name,
	}, true
}

func exportedRawViewABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStr:
		return exportedOpaqueABIExposure{
			Kind:     "raw string view",
			TypeName: info.Name,
		}, true
	case TypeSlice:
		return exportedOpaqueABIExposure{
			Kind:     "raw slice view",
			TypeName: info.Name,
		}, true
	case TypeArray:
		return exportedOpaqueABIExposure{
			Kind:     "raw fixed-array view",
			TypeName: info.Name,
		}, true
	default:
		return exportedOpaqueABIExposure{}, false
	}
}

func isOpaqueCapabilityTokenType(typeName string) bool {
	switch strings.TrimSpace(typeName) {
	case "cap.io", "cap.mem":
		return true
	default:
		return false
	}
}

func isOpaqueRuntimeHandleType(typeName string) bool {
	switch strings.TrimSpace(typeName) {
	case "actor", "task.group", "task.i32":
		return true
	default:
		return false
	}
}

func firstForbiddenEffect(have map[string]struct{}, forbidden []string) string {
	return semanticspolicy.FirstForbiddenEffect(have, forbidden)
}

func typeUsesSecret(typeName string, types map[string]*TypeInfo) bool {
	return typeUsesSecretVisited(
		strings.TrimSpace(typeName),
		types,
		map[string]struct{}{},
	)
}

func functionDeclSignatureUsesSecret(
	fn *frontend.FuncDecl,
	types map[string]*TypeInfo,
) bool {
	if fn == nil {
		return false
	}
	if typeRefUsesSecret(fn.ReturnType, types) {
		return true
	}
	if fn.HasThrows && typeRefUsesSecret(fn.Throws, types) {
		return true
	}
	for _, param := range fn.Params {
		if typeRefUsesSecret(param.Type, types) {
			return true
		}
	}
	return false
}

func typeRefUsesSecret(ref frontend.TypeRef, types map[string]*TypeInfo) bool {
	return typeRefUsesSecretVisited(ref, types, map[string]struct{}{})
}

func typeRefUsesSecretVisited(
	ref frontend.TypeRef,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	switch ref.Kind {
	case frontend.TypeRefFunction:
		for _, param := range ref.Params {
			if typeRefUsesSecretVisited(param, types, visiting) {
				return true
			}
		}
		if ref.Return != nil && typeRefUsesSecretVisited(*ref.Return, types, visiting) {
			return true
		}
		return ref.Throws != nil &&
			typeRefUsesSecretVisited(*ref.Throws, types, visiting)
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		if ref.Elem != nil {
			return typeRefUsesSecretVisited(*ref.Elem, types, visiting)
		}
	}
	return typeUsesSecretVisited(strings.TrimSpace(ref.Name), types, visiting)
}

func functionSignatureUsesSecretVisited(
	paramTypes []string,
	returnType string,
	throwsType string,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	for _, paramType := range paramTypes {
		if typeUsesSecretVisited(paramType, types, visiting) {
			return true
		}
	}
	return typeUsesSecretVisited(returnType, types, visiting) ||
		typeUsesSecretVisited(throwsType, types, visiting)
}

func functionTypedFieldUsesSecret(
	field FieldInfo,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	return field.FunctionTypeValue &&
		functionSignatureUsesSecretVisited(
			field.FunctionParamTypes,
			field.FunctionReturnType,
			field.FunctionThrowsType,
			types,
			visiting,
		)
}

func enumPayloadFunctionUsesSecret(
	enumCase EnumCaseInfo,
	index int,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	if index < 0 || index >= len(enumCase.PayloadFunctionTypes) ||
		!enumCase.PayloadFunctionTypes[index] {
		return false
	}
	return functionSignatureUsesSecretVisited(
		functionPayloadParamsAt(enumCase, index),
		functionPayloadReturnAt(enumCase, index),
		functionPayloadThrowsAt(enumCase, index),
		types,
		visiting,
	)
}

func functionPayloadParamsAt(enumCase EnumCaseInfo, index int) []string {
	if index >= 0 && index < len(enumCase.PayloadFunctionParams) {
		return enumCase.PayloadFunctionParams[index]
	}
	return nil
}

func functionPayloadReturnAt(enumCase EnumCaseInfo, index int) string {
	if index >= 0 && index < len(enumCase.PayloadFunctionReturns) {
		return enumCase.PayloadFunctionReturns[index]
	}
	return ""
}

func functionPayloadThrowsAt(enumCase EnumCaseInfo, index int) string {
	if index >= 0 && index < len(enumCase.PayloadFunctionThrows) {
		return enumCase.PayloadFunctionThrows[index]
	}
	return ""
}

func exprSecretTainted(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) (bool, error) {
	if expr == nil {
		return false, nil
	}
	if typeUsesSecret(exprType, types) {
		return true, nil
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if analysis.localSecretTainted(e.Name) {
			return true, nil
		}
		if g, ok := globals[e.Name]; ok {
			return typeUsesSecret(g.TypeName, types), nil
		}
		return false, nil
	case *frontend.ClosureExpr:
		for _, capture := range e.Captures {
			if analysis.localSecretTainted(capture.Name) {
				return true, nil
			}
			if local, ok := locals[capture.Name]; ok && typeUsesSecret(local.TypeName, types) {
				return true, nil
			}
		}
		if len(e.Captures) == 0 && e.Decl != nil {
			for name := range collectClosureCaptures(e.Decl, locals) {
				if analysis.localSecretTainted(name) {
					return true, nil
				}
				if local, ok := locals[name]; ok && typeUsesSecret(local.TypeName, types) {
					return true, nil
				}
			}
		}
		return false, nil
	case *frontend.FieldAccessExpr:
		baseType := ""
		if targetInfo, _, err := ResolveFieldAccessType(e, locals, globals, types); err == nil {
			baseType = targetInfo.TypeName
		}
		return exprSecretTainted(
			e.Base,
			baseType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
	case *frontend.IndexExpr:
		baseTainted, err := exprSecretTainted(
			e.Base,
			"",
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || baseTainted {
			return baseTainted, err
		}
		return exprSecretTainted(e.Index, "", locals, globals, funcs, types, module, imports, analysis)
	case *frontend.CallExpr:
		if e.Name == "core.secret_seal_i32" || e.Name == "secret_seal_i32" ||
			e.Name == "core.secret_unseal_i32" || e.Name == "secret_unseal_i32" {
			return true, nil
		}
		if local, ok := locals[e.Name]; ok && local.FunctionTypeValue && analysis.localSecretTainted(
			e.Name,
		) {
			return true, nil
		}
		if enumType, _, ok, err := resolveEnumCaseConstructorCall(
			e,
			types,
			module,
			imports,
		); ok || err != nil {
			if err != nil {
				return false, err
			}
			if typeUsesSecret(enumType, types) {
				return true, nil
			}
			for _, arg := range e.Args {
				tainted, err := exprSecretTainted(
					arg,
					"",
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil || tainted {
					return tainted, err
				}
			}
			return false, nil
		}
		if info, ok := types[exprType]; ok && info.Kind == TypeStruct && e.Name == exprType {
			for _, arg := range e.Args {
				tainted, err := exprSecretTainted(
					arg,
					"",
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil || tainted {
					return tainted, err
				}
			}
			return false, nil
		}
		resolved := e.Name
		if builtin, ok := ResolveBuiltinAlias(resolved); ok {
			resolved = builtin
		} else if local, ok := locals[e.Name]; ok && local.FunctionTypeValue && local.FunctionValue != "" {
			resolved = local.FunctionValue
		} else if global, ok := globals[e.Name]; ok && global.FunctionTypeValue &&
			!global.Mutable && global.FunctionValue != "" {
			resolved = global.FunctionValue
		} else if field, ok, fieldErr := resolveFunctionFieldCall(e.Name, locals); fieldErr != nil {
			return false, fieldErr
		} else if ok && field.FunctionValue != "" {
			resolved = field.FunctionValue
		} else if direct, resolveErr := resolveCheckedCallName(
			e.Name,
			funcs,
			module,
			imports,
			e.At,
		); resolveErr == nil {
			resolved = direct
		}
		crossModuleCall := privacyCallCrossesModuleV1(resolved, imports)
		taintedArgIndexes := make([]int, 0, len(e.Args))
		argTainted := make([]bool, len(e.Args))
		argPrivacySources := make([]map[int]struct{}, len(e.Args))
		argPrivacyValues := make([]privacyStaticValueV1, len(e.Args))
		for idx, arg := range e.Args {
			tainted, err := exprSecretTainted(
				arg,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return false, err
			}
			if tainted {
				taintedArgIndexes = append(taintedArgIndexes, idx)
				argTainted[idx] = true
			}
			sources, err := exprPrivacyParameterSourcesV1(
				arg,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return false, err
			}
			argPrivacySources[idx] = sources
			value, err := exprPrivacyStaticValueV1(
				arg,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return false, err
			}
			argPrivacyValues[idx] = value
		}
		observableArgIndexes := observablePrivacyArgumentIndexesV1(resolved)
		for _, idx := range observableArgIndexes {
			if idx < 0 || idx >= len(argPrivacyValues) {
				continue
			}
			if err := analysis.recordObservablePrivacyEffectV1(
				argPrivacySources[idx],
				argPrivacyValues[idx],
			); err != nil {
				return false, err
			}
		}
		if len(taintedArgIndexes) > 0 {
			if actorMailboxSendHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(
					e.At,
					"secret-tainted value cannot be sent through actor mailbox",
				)
			}
			if rawMemoryStoreHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(
					e.At,
					"secret-tainted value cannot be stored through raw memory",
				)
			}
			if runtimeTimeControlHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(e.At, "secret-tainted value cannot control runtime time")
			}
			if mmioWriteHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(e.At, "secret-tainted value cannot be written through MMIO")
			}
			if strings.HasPrefix(resolved, "core.") {
				return true, nil
			}
			sig, ok := funcs[resolved]
			if analysis != nil {
				for _, idx := range taintedArgIndexes {
					if ok && idx >= 0 && idx < len(sig.ParamNames) {
						analysis.markFunctionParamSecretTaint(resolved, sig.ParamNames[idx])
					}
				}
			}
		}
		if len(observableArgIndexes) > 0 && analysis.underSecretControl() {
			return false, privacyDiagnosticf(
				e.At,
				"secret-controlled value cannot select observable core effect '%s'",
				resolved,
			)
		}
		summary, unknown, err := resolvePrivacyCallSummaryV1(
			e,
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if unknown {
			var sources map[int]struct{}
			for _, argSources := range argPrivacySources {
				sources = mergePrivacyParameterSourceSetsV1(sources, argSources)
			}
			if err := analysis.recordObservablePrivacyEffectV1(
				sources,
				unknownDispatchPrivacyStaticValueV1(),
			); err != nil {
				return false, err
			}
			if len(taintedArgIndexes) > 0 && (summary == nil || crossModuleCall) {
				return false, privacyDiagnosticf(
					e.At,
					"secret-tainted value cannot be passed through unknown callback target '%s'",
					e.Name,
				)
			}
			return false, nil
		}
		if summary != nil {
			if summary.HasObservableEffects {
				effectSources := map[int]struct{}(nil)
				effectValue := privacyStaticValueFromContractV1(summary.ObservableEffects)
				effectTainted := false
				for _, source := range summary.ObservableEffects.ParameterSources {
					if source < 0 || source >= len(argPrivacyValues) {
						continue
					}
					effectSources = mergePrivacyParameterSourceSetsV1(
						effectSources,
						argPrivacySources[source],
					)
					effectValue, err = joinPrivacyStaticValuesV1(
						effectValue,
						argPrivacyValues[source],
					)
					if err != nil {
						return false, err
					}
					effectTainted = effectTainted || argTainted[source]
				}
				if crossModuleCall && (effectTainted || analysis.underSecretControl()) {
					return false, privacyDiagnosticf(
						e.At,
						"secret-tainted value cannot reach observable effect through call '%s'",
						e.Name,
					)
				}
				if err := analysis.recordObservablePrivacyEffectV1(
					effectSources,
					effectValue,
				); err != nil {
					return false, err
				}
			}
			if summary.Result.Class == semanticsmodel.PrivacyClassSecretV1 ||
				(summary.Result.Class == semanticsmodel.PrivacyClassCredentialV1 &&
					summary.Result.Provenance != semanticsmodel.PrivacyUnknownDispatchProvenanceV1) {
				return true, nil
			}
			for _, source := range summary.Result.ParameterSources {
				if source >= 0 && source < len(argTainted) && argTainted[source] {
					return true, nil
				}
			}
		}
		if analysis !=
			nil &&
			analysis.funcReturnSecretTaint !=
				nil &&
			analysis.funcReturnSecretTaint[resolved] {
			return true, nil
		}
		return false, nil
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			tainted, err := exprSecretTainted(
				field.Value,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil || tainted {
				return tainted, err
			}
		}
		return false, nil
	case *frontend.UnaryExpr:
		return exprSecretTainted(e.X, "", locals, globals, funcs, types, module, imports, analysis)
	case *frontend.BinaryExpr:
		left, err := exprSecretTainted(
			e.Left,
			"",
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || left {
			return left, err
		}
		return exprSecretTainted(e.Right, "", locals, globals, funcs, types, module, imports, analysis)
	case *frontend.TryExpr:
		return exprSecretTainted(e.X, exprType, locals, globals, funcs, types, module, imports, analysis)
	case *frontend.AwaitExpr:
		return exprSecretTainted(e.X, exprType, locals, globals, funcs, types, module, imports, analysis)
	case *frontend.MatchExpr:
		scrutTainted, err := exprSecretTainted(
			e.Value,
			"",
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || scrutTainted {
			return scrutTainted, err
		}
		for _, c := range e.Cases {
			if c.Guard != nil {
				guardTainted, err := exprSecretTainted(
					c.Guard,
					"",
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil || guardTainted {
					return guardTainted, err
				}
			}
			tainted, err := exprSecretTainted(
				c.Value,
				exprType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil || tainted {
				return tainted, err
			}
		}
	case *frontend.CatchExpr:
		callTainted, err := exprSecretTainted(
			e.Call,
			exprType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || callTainted {
			return callTainted, err
		}
		for _, c := range e.Cases {
			tainted, err := exprSecretTainted(
				c.Value,
				exprType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil || tainted {
				return tainted, err
			}
		}
	}
	return false, nil
}

func bindInitialFunctionPrivacySummariesV1(funcs map[string]FuncSig) error {
	// The summaries of the builtins come from the earlier checks of this process.
	_, builtinSummaries := builtinFuncSigShares()
	names := make([]string, 0, len(funcs))
	for name := range funcs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sig := funcs[name]
		if sig.Privacy != nil {
			if err := semanticsmodel.ValidateFunctionPrivacySummaryV1(
				*sig.Privacy,
				len(sig.ParamTypes),
			); err != nil {
				return fmt.Errorf("%s privacy summary: %w", name, err)
			}
			continue
		}
		summary, err := builtinSummaries.Canonical(name, sig)
		if err != nil {
			return fmt.Errorf("%s privacy summary: %w", name, err)
		}
		sig.Privacy = &summary
		funcs[name] = sig
	}
	return nil
}

func deriveAnalyzedFunctionPrivacySummaryV1(
	name string,
	sig FuncSig,
	analysis *functionAnalysisState,
) (semanticsmodel.FunctionPrivacySummaryV1, error) {
	if analysis == nil {
		return semanticsmodel.CanonicalFunctionPrivacySummaryV1(name, sig)
	}
	var summary semanticsmodel.FunctionPrivacySummaryV1
	if sig.Privacy != nil {
		summary = *sig.Privacy
		summary.Parameters = append(
			[]semanticsmodel.PrivacyValueContractV1(nil),
			sig.Privacy.Parameters...,
		)
		summary.Result.Flags = append([]string(nil), sig.Privacy.Result.Flags...)
		summary.Result.ParameterSources = append(
			[]int(nil),
			sig.Privacy.Result.ParameterSources...,
		)
		summary.Throws.Flags = append([]string(nil), sig.Privacy.Throws.Flags...)
		summary.Throws.ParameterSources = append(
			[]int(nil),
			sig.Privacy.Throws.ParameterSources...,
		)
		summary.ObservableEffects.Flags = append(
			[]string(nil),
			sig.Privacy.ObservableEffects.Flags...,
		)
		summary.ObservableEffects.ParameterSources = append(
			[]int(nil),
			sig.Privacy.ObservableEffects.ParameterSources...,
		)
	}
	resultSources := mergePrivacyParameterSourceSlicesV1(
		summary.Result.ParameterSources,
		privacyParameterSourceSliceV1(analysis.returnPrivacyParameterSources),
	)
	throwSources := mergePrivacyParameterSourceSlicesV1(
		summary.Throws.ParameterSources,
		privacyParameterSourceSliceV1(analysis.throwPrivacyParameterSources),
	)
	observableSources := mergePrivacyParameterSourceSlicesV1(
		summary.ObservableEffects.ParameterSources,
		privacyParameterSourceSliceV1(analysis.observablePrivacyParameterSources),
	)
	summary.Result.ParameterSources = resultSources
	summary.Throws.ParameterSources = throwSources
	summary.ObservableEffects.ParameterSources = observableSources
	if analysis.returnPrivacyValueSet {
		summary.Result.Class = maxPrivacyClassNameV1(
			summary.Result.Class,
			analysis.returnPrivacyValue.Class,
		)
		if analysis.returnPrivacyValue.PurposeMask != "" {
			mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
				summary.Result.PurposeMask,
				analysis.returnPrivacyValue.PurposeMask,
			)
			if err != nil {
				return semanticsmodel.FunctionPrivacySummaryV1{}, err
			}
			summary.Result.PurposeMask = mask
		}
		summary.Result.Flags = append(
			summary.Result.Flags,
			analysis.returnPrivacyValue.Flags...,
		)
		if analysis.returnPrivacyValue.UnknownDispatch {
			summary.Result.Class = semanticsmodel.PrivacyClassCredentialV1
			summary.Result.PurposeMask = semanticsmodel.PrivacyNoPurposesV1
			summary.Result.Provenance = semanticsmodel.PrivacyUnknownDispatchProvenanceV1
			summary.Result.ParameterSources = []int{}
			summary.Result.Flags = append(summary.Result.Flags, "DYNAMIC")
		}
	}
	if analysis.throwPrivacyValueSet {
		summary.Throws.Class = maxPrivacyClassNameV1(
			summary.Throws.Class,
			analysis.throwPrivacyValue.Class,
		)
		if analysis.throwPrivacyValue.PurposeMask != "" {
			mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
				summary.Throws.PurposeMask,
				analysis.throwPrivacyValue.PurposeMask,
			)
			if err != nil {
				return semanticsmodel.FunctionPrivacySummaryV1{}, err
			}
			summary.Throws.PurposeMask = mask
		}
		summary.Throws.Flags = append(
			summary.Throws.Flags,
			analysis.throwPrivacyValue.Flags...,
		)
		if analysis.throwPrivacyValue.UnknownDispatch {
			summary.Throws.Class = semanticsmodel.PrivacyClassCredentialV1
			summary.Throws.PurposeMask = semanticsmodel.PrivacyNoPurposesV1
			summary.Throws.Provenance = semanticsmodel.PrivacyUnknownDispatchProvenanceV1
			summary.Throws.ParameterSources = []int{}
			summary.Throws.Flags = append(summary.Throws.Flags, "DYNAMIC")
		}
	}
	if analysis.observablePrivacyValueSet {
		summary.HasObservableEffects = true
		summary.ObservableEffects.Class = maxPrivacyClassNameV1(
			summary.ObservableEffects.Class,
			analysis.observablePrivacyValue.Class,
		)
		if analysis.observablePrivacyValue.PurposeMask != "" {
			mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
				summary.ObservableEffects.PurposeMask,
				analysis.observablePrivacyValue.PurposeMask,
			)
			if err != nil {
				return semanticsmodel.FunctionPrivacySummaryV1{}, err
			}
			summary.ObservableEffects.PurposeMask = mask
		}
		summary.ObservableEffects.Flags = append(
			summary.ObservableEffects.Flags,
			analysis.observablePrivacyValue.Flags...,
		)
	}
	if analysis.returnSecretTaint && len(resultSources) == 0 {
		summary.Result.Class = maxPrivacyClassNameV1(
			summary.Result.Class,
			semanticsmodel.PrivacyClassSecretV1,
		)
	}
	if analysis.throwSecretTaint && len(throwSources) == 0 {
		summary.Throws.Class = maxPrivacyClassNameV1(
			summary.Throws.Class,
			semanticsmodel.PrivacyClassSecretV1,
		)
	}
	if analysis.returnPrivacyImplicit {
		summary.Result.Flags = append(summary.Result.Flags, "IMPLICIT_FLOW")
	}
	if analysis.throwPrivacyImplicit {
		summary.Throws.Flags = append(summary.Throws.Flags, "IMPLICIT_FLOW")
	}
	if analysis.privacyUnknownDispatch {
		summary.UnknownDispatch = true
	}
	sig.Privacy = &summary
	return semanticsmodel.CanonicalFunctionPrivacySummaryV1(name, sig)
}

func mergePrivacyParameterSourceSlicesV1(sets ...[]int) []int {
	merged := make(map[int]struct{})
	for _, sources := range sets {
		for _, source := range sources {
			merged[source] = struct{}{}
		}
	}
	return privacyParameterSourceSliceV1(merged)
}

func maxPrivacyClassNameV1(left, right string) string {
	rank := func(class string) int {
		switch class {
		case semanticsmodel.PrivacyClassPublicV1:
			return 0
		case semanticsmodel.PrivacyClassInternalV1:
			return 1
		case semanticsmodel.PrivacyClassSensitiveV1:
			return 2
		case semanticsmodel.PrivacyClassSecretV1:
			return 3
		case semanticsmodel.PrivacyClassCredentialV1:
			return 4
		default:
			return -1
		}
	}
	if rank(right) > rank(left) {
		return right
	}
	return left
}

type privacyStaticValueV1 struct {
	Class           string
	PurposeMask     string
	Flags           []string
	UnknownDispatch bool
}

func privacyStaticValueForTypeV1(typeName string) privacyStaticValueV1 {
	class := semanticsmodel.PrivacyClassPublicV1
	if strings.Contains(strings.ToLower(strings.TrimSpace(typeName)), "secret.") {
		class = semanticsmodel.PrivacyClassSecretV1
	}
	return privacyStaticValueV1{
		Class:       class,
		PurposeMask: semanticsmodel.PrivacyAllProductionPurposesV1,
	}
}

func privacyStaticValueFromContractV1(
	value semanticsmodel.PrivacyValueContractV1,
) privacyStaticValueV1 {
	return privacyStaticValueV1{
		Class:           value.Class,
		PurposeMask:     value.PurposeMask,
		Flags:           append([]string(nil), value.Flags...),
		UnknownDispatch: value.Provenance == semanticsmodel.PrivacyUnknownDispatchProvenanceV1,
	}
}

func unknownDispatchPrivacyStaticValueV1() privacyStaticValueV1 {
	return privacyStaticValueV1{
		Class:           semanticsmodel.PrivacyClassCredentialV1,
		PurposeMask:     semanticsmodel.PrivacyNoPurposesV1,
		Flags:           []string{"DYNAMIC"},
		UnknownDispatch: true,
	}
}

func joinPrivacyStaticValuesV1(
	values ...privacyStaticValueV1,
) (privacyStaticValueV1, error) {
	out := privacyStaticValueForTypeV1("")
	flags := make(map[string]struct{})
	for _, value := range values {
		if value.Class == "" {
			value.Class = semanticsmodel.PrivacyClassPublicV1
		}
		if value.PurposeMask == "" {
			value.PurposeMask = semanticsmodel.PrivacyAllProductionPurposesV1
		}
		out.Class = maxPrivacyClassNameV1(out.Class, value.Class)
		mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
			out.PurposeMask,
			value.PurposeMask,
		)
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		out.PurposeMask = mask
		out.UnknownDispatch = out.UnknownDispatch || value.UnknownDispatch
		for _, flag := range value.Flags {
			flags[flag] = struct{}{}
		}
	}
	out.Flags = make([]string, 0, len(flags))
	for flag := range flags {
		out.Flags = append(out.Flags, flag)
	}
	sort.Strings(out.Flags)
	return out, nil
}

func withPrivacyStaticFlagV1(value privacyStaticValueV1, flag string) privacyStaticValueV1 {
	for _, existing := range value.Flags {
		if existing == flag {
			return value
		}
	}
	value.Flags = append(value.Flags, flag)
	sort.Strings(value.Flags)
	return value
}

func resolvePrivacyCallSummaryV1(
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) (*semanticsmodel.FunctionPrivacySummaryV1, bool, error) {
	if call == nil {
		return nil, false, nil
	}
	resolveSig := func(symbol string) (*semanticsmodel.FunctionPrivacySummaryV1, bool) {
		sig, ok := funcs[symbol]
		if !ok || sig.Privacy == nil {
			return nil, true
		}
		summary := *sig.Privacy
		return &summary, summary.UnknownDispatch
	}
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		if local.FunctionValue == "" {
			return nil, true, nil
		}
		summary, unknown := resolveSig(local.FunctionValue)
		return summary, unknown, nil
	}
	if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		if global.Mutable || global.FunctionValue == "" {
			return nil, true, nil
		}
		summary, unknown := resolveSig(global.FunctionValue)
		return summary, unknown, nil
	}
	if field, ok, err := resolveFunctionFieldCall(call.Name, locals); err != nil {
		return nil, false, err
	} else if ok {
		if field.FunctionValue == "" {
			return nil, true, nil
		}
		summary, unknown := resolveSig(field.FunctionValue)
		return summary, unknown, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return nil, false, nil
	}
	if strings.HasPrefix(resolved, "core.") {
		return nil, false, nil
	}
	summary, unknown := resolveSig(resolved)
	return summary, unknown, nil
}

func exprPrivacyStaticValueV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) (privacyStaticValueV1, error) {
	if expr == nil {
		return privacyStaticValueForTypeV1(exprType), nil
	}
	recurse := func(value frontend.Expr, valueType string) (privacyStaticValueV1, error) {
		return exprPrivacyStaticValueV1(
			value,
			valueType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
	}
	joinExprs := func(values []frontend.Expr) (privacyStaticValueV1, error) {
		out := privacyStaticValueForTypeV1(exprType)
		for _, value := range values {
			item, err := recurse(value, "")
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			out, err = joinPrivacyStaticValuesV1(out, item)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
		}
		return out, nil
	}

	switch value := expr.(type) {
	case *frontend.IdentExpr:
		if analysis != nil {
			if stored, ok := analysis.privacyValues[value.Name]; ok {
				return stored, nil
			}
		}
		if local, ok := locals[value.Name]; ok {
			return privacyStaticValueForTypeV1(local.TypeName), nil
		}
		if global, ok := globals[value.Name]; ok {
			return privacyStaticValueForTypeV1(global.TypeName), nil
		}
		return privacyStaticValueForTypeV1(exprType), nil
	case *frontend.ClosureExpr:
		var out privacyStaticValueV1
		set := false
		captures := value.Captures
		if len(captures) == 0 && value.Decl != nil {
			for name := range collectClosureCaptures(value.Decl, locals) {
				capture, err := recurse(&frontend.IdentExpr{Name: name}, "")
				if err != nil {
					return privacyStaticValueV1{}, err
				}
				if !set {
					out, set = capture, true
				} else {
					out, err = joinPrivacyStaticValuesV1(out, capture)
					if err != nil {
						return privacyStaticValueV1{}, err
					}
				}
			}
		} else {
			for _, capture := range captures {
				item, err := recurse(&frontend.IdentExpr{Name: capture.Name}, "")
				if err != nil {
					return privacyStaticValueV1{}, err
				}
				if !set {
					out, set = item, true
				} else {
					out, err = joinPrivacyStaticValuesV1(out, item)
					if err != nil {
						return privacyStaticValueV1{}, err
					}
				}
			}
		}
		if set {
			return out, nil
		}
		return privacyStaticValueForTypeV1(exprType), nil
	case *frontend.FieldAccessExpr:
		return recurse(value.Base, "")
	case *frontend.IndexExpr:
		base, err := recurse(value.Base, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		index, err := recurse(value.Index, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		out, err := joinPrivacyStaticValuesV1(base, index)
		return withPrivacyStaticFlagV1(out, "IMPLICIT_FLOW"), err
	case *frontend.CallExpr:
		args := make([]privacyStaticValueV1, len(value.Args))
		for index, arg := range value.Args {
			item, err := recurse(arg, "")
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			args[index] = item
		}
		if value.Name == "core.consent_token" || value.Name == "consent_token" {
			return privacyStaticValueForTypeV1(exprType), nil
		}
		if value.Name == "core.secret_seal_i32" || value.Name == "secret_seal_i32" ||
			value.Name == "core.secret_unseal_i32" || value.Name == "secret_unseal_i32" {
			out := privacyStaticValueForTypeV1("")
			out.Class = semanticsmodel.PrivacyClassSecretV1
			if len(args) > 0 {
				var err error
				out, err = joinPrivacyStaticValuesV1(out, args[0])
				if err != nil {
					return privacyStaticValueV1{}, err
				}
			}
			return out, nil
		}
		if _, _, ok, err := resolveEnumCaseConstructorCall(
			value,
			types,
			module,
			imports,
		); ok || err != nil {
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			return joinPrivacyStaticValuesV1(args...)
		}
		if info, ok := types[exprType]; ok && info.Kind == TypeStruct && value.Name == exprType {
			return joinPrivacyStaticValuesV1(args...)
		}
		summary, unknown, err := resolvePrivacyCallSummaryV1(
			value,
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		if unknown {
			return unknownDispatchPrivacyStaticValueV1(), nil
		}
		if summary == nil {
			return joinPrivacyStaticValuesV1(args...)
		}
		out := privacyStaticValueFromContractV1(summary.Result)
		for _, source := range summary.Result.ParameterSources {
			if source >= 0 && source < len(args) {
				out, err = joinPrivacyStaticValuesV1(out, args[source])
				if err != nil {
					return privacyStaticValueV1{}, err
				}
			}
		}
		return out, nil
	case *frontend.StructLitExpr:
		values := make([]frontend.Expr, 0, len(value.Fields))
		for _, field := range value.Fields {
			values = append(values, field.Value)
		}
		return joinExprs(values)
	case *frontend.UnaryExpr:
		return recurse(value.X, exprType)
	case *frontend.BinaryExpr:
		left, err := recurse(value.Left, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		right, err := recurse(value.Right, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		return joinPrivacyStaticValuesV1(left, right)
	case *frontend.TryExpr:
		return recurse(value.X, exprType)
	case *frontend.AwaitExpr:
		return recurse(value.X, exprType)
	case *frontend.MatchExpr:
		out, err := recurse(value.Value, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		for _, matchCase := range value.Cases {
			if matchCase.Guard != nil {
				guard, err := recurse(matchCase.Guard, "")
				if err != nil {
					return privacyStaticValueV1{}, err
				}
				out, err = joinPrivacyStaticValuesV1(out, guard)
				if err != nil {
					return privacyStaticValueV1{}, err
				}
			}
			item, err := recurse(matchCase.Value, exprType)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			out, err = joinPrivacyStaticValuesV1(out, item)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
		}
		return withPrivacyStaticFlagV1(out, "IMPLICIT_FLOW"), nil
	case *frontend.CatchExpr:
		out, err := recurse(value.Call, exprType)
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		for _, catchCase := range value.Cases {
			item, err := recurse(catchCase.Value, exprType)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			out, err = joinPrivacyStaticValuesV1(out, item)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
		}
		return out, nil
	default:
		return privacyStaticValueForTypeV1(exprType), nil
	}
}

func exprPrivacyParameterSourcesV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) (map[int]struct{}, error) {
	if expr == nil || analysis == nil {
		return nil, nil
	}
	recurse := func(value frontend.Expr, valueType string) (map[int]struct{}, error) {
		return exprPrivacyParameterSourcesV1(
			value,
			valueType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
	}
	mergeExprs := func(values []frontend.Expr) (map[int]struct{}, error) {
		var out map[int]struct{}
		for _, value := range values {
			sources, err := recurse(value, "")
			if err != nil {
				return nil, err
			}
			out = mergePrivacyParameterSourceSetsV1(out, sources)
		}
		return out, nil
	}

	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return analysis.localPrivacyParameterSourcesV1(value.Name), nil
	case *frontend.ClosureExpr:
		var out map[int]struct{}
		captures := value.Captures
		if len(captures) == 0 && value.Decl != nil {
			for name := range collectClosureCaptures(value.Decl, locals) {
				out = mergePrivacyParameterSourceSetsV1(
					out,
					analysis.localPrivacyParameterSourcesV1(name),
				)
			}
			return out, nil
		}
		for _, capture := range captures {
			out = mergePrivacyParameterSourceSetsV1(
				out,
				analysis.localPrivacyParameterSourcesV1(capture.Name),
			)
		}
		return out, nil
	case *frontend.FieldAccessExpr:
		return recurse(value.Base, "")
	case *frontend.IndexExpr:
		base, err := recurse(value.Base, "")
		if err != nil {
			return nil, err
		}
		index, err := recurse(value.Index, "")
		return mergePrivacyParameterSourceSetsV1(base, index), err
	case *frontend.CallExpr:
		argSources := make([]map[int]struct{}, len(value.Args))
		var all map[int]struct{}
		for index, arg := range value.Args {
			sources, err := recurse(arg, "")
			if err != nil {
				return nil, err
			}
			argSources[index] = sources
			all = mergePrivacyParameterSourceSetsV1(all, sources)
		}
		if value.Name == "core.consent_token" || value.Name == "consent_token" {
			return nil, nil
		}
		if value.Name == "core.secret_seal_i32" || value.Name == "secret_seal_i32" ||
			value.Name == "core.secret_unseal_i32" || value.Name == "secret_unseal_i32" {
			if len(argSources) == 0 {
				return nil, nil
			}
			return clonePrivacyParameterSourceSetV1(argSources[0]), nil
		}
		if _, _, ok, err := resolveEnumCaseConstructorCall(
			value,
			types,
			module,
			imports,
		); ok || err != nil {
			return all, err
		}
		if info, ok := types[exprType]; ok && info.Kind == TypeStruct && value.Name == exprType {
			return all, nil
		}
		summary, unknown, err := resolvePrivacyCallSummaryV1(
			value,
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		if unknown {
			return nil, nil
		}
		if summary == nil {
			return all, nil
		}
		var out map[int]struct{}
		for _, source := range summary.Result.ParameterSources {
			if source >= 0 && source < len(argSources) {
				out = mergePrivacyParameterSourceSetsV1(out, argSources[source])
			}
		}
		return out, nil
	case *frontend.StructLitExpr:
		values := make([]frontend.Expr, 0, len(value.Fields))
		for _, field := range value.Fields {
			values = append(values, field.Value)
		}
		return mergeExprs(values)
	case *frontend.UnaryExpr:
		return recurse(value.X, "")
	case *frontend.BinaryExpr:
		left, err := recurse(value.Left, "")
		if err != nil {
			return nil, err
		}
		right, err := recurse(value.Right, "")
		return mergePrivacyParameterSourceSetsV1(left, right), err
	case *frontend.TryExpr:
		return recurse(value.X, exprType)
	case *frontend.AwaitExpr:
		return recurse(value.X, exprType)
	case *frontend.MatchExpr:
		out, err := recurse(value.Value, "")
		if err != nil {
			return nil, err
		}
		for _, matchCase := range value.Cases {
			if matchCase.Guard != nil {
				guard, err := recurse(matchCase.Guard, "")
				if err != nil {
					return nil, err
				}
				out = mergePrivacyParameterSourceSetsV1(out, guard)
			}
			caseSources, err := recurse(matchCase.Value, exprType)
			if err != nil {
				return nil, err
			}
			out = mergePrivacyParameterSourceSetsV1(out, caseSources)
		}
		return out, nil
	case *frontend.CatchExpr:
		out, err := recurse(value.Call, exprType)
		if err != nil {
			return nil, err
		}
		for _, catchCase := range value.Cases {
			caseSources, err := recurse(catchCase.Value, exprType)
			if err != nil {
				return nil, err
			}
			out = mergePrivacyParameterSourceSetsV1(out, caseSources)
		}
		return out, nil
	default:
		return nil, nil
	}
}

func recordObservablePrivacyExprV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) error {
	if analysis == nil {
		return nil
	}
	sources, err := exprPrivacyParameterSourcesV1(
		expr,
		exprType,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	value, err := exprPrivacyStaticValueV1(
		expr,
		exprType,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	return analysis.recordObservablePrivacyEffectV1(sources, value)
}

func actorMailboxSendHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	for _, idx := range taintedArgIndexes {
		switch resolved {
		case "core.send", "core.send_typed":
			if idx == 1 {
				return true
			}
		case "core.send_msg":
			if idx == 1 || idx == 2 {
				return true
			}
		}
	}
	return false
}

func rawMemoryStoreHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	switch resolved {
	case "core.store_i32", "core.store_u8", "core.store_ptr":
	default:
		return false
	}
	for _, idx := range taintedArgIndexes {
		if idx == 1 {
			return true
		}
	}
	return false
}

func runtimeTimeControlHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	switch resolved {
	case "core.sleep_ms", "core.sleep_until":
	default:
		return false
	}
	for _, idx := range taintedArgIndexes {
		if idx == 0 {
			return true
		}
	}
	return false
}

func mmioWriteHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	if resolved != "core.mmio_write_i32" {
		return false
	}
	for _, idx := range taintedArgIndexes {
		if idx == 1 {
			return true
		}
	}
	return false
}

func observablePrivacyArgumentIndexesV1(resolved string) []int {
	switch resolved {
	case "core.send", "core.send_typed":
		return []int{1}
	case "core.send_msg":
		return []int{1, 2}
	case "core.store_i32", "core.store_u8", "core.store_ptr":
		return []int{1}
	case "core.sleep_ms", "core.sleep_until":
		return []int{0}
	case "core.mmio_write_i32":
		return []int{1}
	default:
		return nil
	}
}

func privacyCallCrossesModuleV1(resolved string, imports map[string]string) bool {
	for _, importedModule := range imports {
		if resolved == importedModule || strings.HasPrefix(resolved, importedModule+".") {
			return true
		}
	}
	return false
}

func bindPatternSecretTaintLocals(
	pattern frontend.Expr,
	fallbackName string,
	tainted bool,
	privacySources map[int]struct{},
	privacyValue privacyStaticValueV1,
	analysis *functionAnalysisState,
) {
	if analysis == nil {
		return
	}
	if fallbackName != "" {
		analysis.setLocalSecretTaint(fallbackName, tainted)
		analysis.setLocalPrivacyParameterSourcesV1(fallbackName, privacySources)
		analysis.setLocalPrivacyValueV1(fallbackName, privacyValue)
	}
	switch p := pattern.(type) {
	case *frontend.IdentExpr:
		analysis.setLocalSecretTaint(p.Name, tainted)
		analysis.setLocalPrivacyParameterSourcesV1(p.Name, privacySources)
		analysis.setLocalPrivacyValueV1(p.Name, privacyValue)
	case *frontend.SomePatternExpr:
		analysis.setLocalSecretTaint(p.Name, tainted)
		analysis.setLocalPrivacyParameterSourcesV1(p.Name, privacySources)
		analysis.setLocalPrivacyValueV1(p.Name, privacyValue)
	case *frontend.EnumCasePatternExpr:
		for _, binding := range p.Bindings {
			analysis.setLocalSecretTaint(binding, tainted)
			analysis.setLocalPrivacyParameterSourcesV1(binding, privacySources)
			analysis.setLocalPrivacyValueV1(binding, privacyValue)
		}
	}
}

func typeUsesSecretVisited(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	if typeName == "" {
		return false
	}
	if strings.HasPrefix(typeName, "secret.") {
		return true
	}
	if _, seen := visiting[typeName]; seen {
		return false
	}
	visiting[typeName] = struct{}{}
	defer delete(visiting, typeName)

	if info, ok := types[typeName]; ok {
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				if functionTypedFieldUsesSecret(field, types, visiting) ||
					typeUsesSecretVisited(field.TypeName, types, visiting) {
					return true
				}
			}
		case TypeEnum:
			for _, enumCase := range info.EnumCases {
				for index, payloadType := range enumCase.PayloadTypes {
					if enumPayloadFunctionUsesSecret(
						enumCase,
						index,
						types,
						visiting,
					) ||
						typeUsesSecretVisited(payloadType, types, visiting) {
						return true
					}
				}
			}
		case TypeArray, TypeOptional, TypeSlice:
			return typeUsesSecretVisited(info.ElemType, types, visiting)
		}
	}
	if strings.HasSuffix(typeName, "?") {
		return typeUsesSecretVisited(strings.TrimSuffix(typeName, "?"), types, visiting)
	}
	if strings.HasPrefix(typeName, "[]") {
		return typeUsesSecretVisited(
			ungroupCollectionElementNameV4(strings.TrimPrefix(typeName, "[]")),
			types,
			visiting,
		)
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return typeUsesSecretVisited(elem, types, visiting)
	}
	return false
}

func findFuncDecl(
	world *module.World,
	name string,
) (*frontend.FuncDecl, string, map[string]string, error) {
	for _, file := range world.Files {
		for _, fn := range file.Funcs {
			if qualifyName(file.Module, fn.Name) == name || fn.Name == name {
				imports, err := collectImportAliases(file)
				if err != nil {
					return nil, "", nil, err
				}
				return fn, file.Module, imports, nil
			}
		}
	}
	return nil, "", nil, nil
}

func compareProtocolRequirement(
	typeName, protoName string,
	req frontend.FuncSigDecl,
	method *frontend.FuncDecl,
	methodModule string,
	methodImports map[string]string,
) error {
	if len(req.TypeParams) != len(method.TypeParams) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': generic parameter count differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	typeParamMap := make(map[string]string, len(req.TypeParams))
	for i := range req.TypeParams {
		typeParamMap[req.TypeParams[i]] = method.TypeParams[i]
	}
	methodTypeParams := make(map[string]struct{}, len(method.TypeParams))
	for _, name := range method.TypeParams {
		methodTypeParams[name] = struct{}{}
	}
	methodParamTypes := make([]frontend.TypeRef, len(method.Params))
	for i := range method.Params {
		normalized, err := normalizeProtocolComparisonTypeRef(
			method.Params[i].Type,
			methodModule,
			methodImports,
			methodTypeParams,
		)
		if err != nil {
			return fmt.Errorf(
				"%s: method '%s' does not match protocol '%s' requirement '%s': parameter %d type differs: %v",
				frontend.FormatPos(method.Params[i].At),
				method.Name,
				protoName,
				req.Name,
				i+1,
				err,
			)
		}
		methodParamTypes[i] = normalized
	}
	methodReturnType, err := normalizeProtocolComparisonTypeRef(
		method.ReturnType,
		methodModule,
		methodImports,
		methodTypeParams,
	)
	if err != nil {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': return type differs: %v",
			frontend.FormatPos(method.ReturnType.At),
			method.Name,
			protoName,
			req.Name,
			err,
		)
	}
	methodThrows := method.Throws
	if method.HasThrows {
		normalized, err := normalizeProtocolComparisonTypeRef(
			method.Throws,
			methodModule,
			methodImports,
			methodTypeParams,
		)
		if err != nil {
			return fmt.Errorf(
				"%s: method '%s' does not match protocol '%s' requirement '%s': throws type differs: %v",
				frontend.FormatPos(method.Throws.At),
				method.Name,
				protoName,
				req.Name,
				err,
			)
		}
		methodThrows = normalized
	}
	if len(req.Params) != len(method.Params) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': parameter count differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if len(req.Params) == 0 {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': missing self parameter",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if req.Params[0].Name != "self" {
		return fmt.Errorf(
			"%s: protocol '%s' requirement '%s': first parameter must be 'self'",
			frontend.FormatPos(req.Params[0].At),
			protoName,
			req.Name,
		)
	}
	if method.Params[0].Name != "self" {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': first parameter must be 'self'",
			frontend.FormatPos(method.Params[0].At),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if genericTypeName(req.Params[0].Type) != typeName {
		return fmt.Errorf(
			"%s: protocol '%s' requirement '%s': self parameter type must be '%s'",
			frontend.FormatPos(req.Params[0].At),
			protoName,
			req.Name,
			typeName,
		)
	}
	if genericTypeName(methodParamTypes[0]) != typeName {
		return fmt.Errorf(
			("%s: method '%s' does not match protocol '%s' requirement " +
				"'%s': self parameter type must be '%s'"),
			frontend.FormatPos(method.Params[0].At),
			method.Name,
			protoName,
			req.Name,
			typeName,
		)
	}
	for i := range req.Params {
		if req.Params[i].Ownership != method.Params[i].Ownership {
			return fmt.Errorf(
				("%s: method '%s' does not match protocol '%s' requirement " +
					"'%s': parameter %d ownership differs: expected '%s', got " +
					"'%s'"),
				frontend.FormatPos(method.Params[i].At),
				method.Name,
				protoName,
				req.Name,
				i+1,
				ownershipDisplay(req.Params[i].Ownership),
				ownershipDisplay(method.Params[i].Ownership),
			)
		}
		if !protocolTypeRefsEquivalent(
			req.Params[i].Type,
			methodParamTypes[i],
			typeParamMap,
		) {
			return fmt.Errorf(
				"%s: method '%s' does not match protocol '%s' requirement '%s': parameter %d type differs",
				frontend.FormatPos(method.Params[i].At),
				method.Name,
				protoName,
				req.Name,
				i+1,
			)
		}
	}
	if !protocolTypeRefsEquivalent(req.ReturnType, methodReturnType, typeParamMap) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': return type differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if req.Async != method.Async {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': async marker differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if req.HasThrows != method.HasThrows ||
		!protocolTypeRefsEquivalent(req.Throws, methodThrows, typeParamMap) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': throws type differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	reqEffects, err := normalizeEffects(req.Uses, req.At)
	if err != nil {
		return fmt.Errorf(
			"%s: protocol '%s' requirement '%s': %v",
			frontend.FormatPos(req.At),
			protoName,
			req.Name,
			err,
		)
	}
	methodEffects, err := normalizeEffects(method.Uses, method.Pos)
	if err != nil {
		return err
	}
	missing := missingRequiredEffects(reqEffects, methodEffects)
	if len(missing) > 0 {
		return fmt.Errorf(
			("%s: method '%s' for type '%s' does not match protocol '%s' " +
				"requirement '%s': missing required effects %s"),
			frontend.FormatPos(method.Pos),
			method.Name,
			typeName,
			protoName,
			req.Name,
			strings.Join(missing, ", "),
		)
	}
	return nil
}

func normalizeProtocolComparisonTypeRef(
	ref frontend.TypeRef,
	module string,
	imports map[string]string,
	typeParams map[string]struct{},
) (frontend.TypeRef, error) {
	normalized := ref
	name, _, err := resolveProtocolRequirementTypeRef(
		&normalized,
		module,
		imports,
		typeParams,
	)
	if err != nil {
		return normalized, err
	}
	normalized.Name = name
	return normalized, nil
}

func protocolTypeRefsEquivalent(
	req frontend.TypeRef,
	method frontend.TypeRef,
	typeParamMap map[string]string,
) bool {
	if req.Kind != method.Kind {
		return false
	}
	switch req.Kind {
	case frontend.TypeRefNamed:
		reqName := genericTypeName(req)
		methodName := genericTypeName(method)
		if mapped, ok := typeParamMap[reqName]; ok {
			return mapped == methodName
		}
		if len(req.TypeArgs) != len(method.TypeArgs) {
			return false
		}
		if req.Name != method.Name {
			return false
		}
		for i := range req.TypeArgs {
			if !protocolTypeRefsEquivalent(
				req.TypeArgs[i],
				method.TypeArgs[i],
				typeParamMap,
			) {
				return false
			}
		}
		return true
	case frontend.TypeRefSlice, frontend.TypeRefOptional:
		if req.Elem == nil || method.Elem == nil {
			return req.Elem == nil && method.Elem == nil
		}
		return protocolTypeRefsEquivalent(*req.Elem, *method.Elem, typeParamMap)
	case frontend.TypeRefArray:
		if req.Len != method.Len {
			return false
		}
		if req.Elem == nil || method.Elem == nil {
			return req.Elem == nil && method.Elem == nil
		}
		return protocolTypeRefsEquivalent(*req.Elem, *method.Elem, typeParamMap)
	case frontend.TypeRefFunction:
		if len(req.Params) != len(method.Params) {
			return false
		}
		for i := range req.Params {
			if ownershipAt(
				req.ParamOwnership,
				i,
			) != ownershipAt(
				method.ParamOwnership,
				i,
			) {
				return false
			}
		}
		for i := range req.Params {
			if !protocolTypeRefsEquivalent(
				req.Params[i],
				method.Params[i],
				typeParamMap,
			) {
				return false
			}
		}
		if req.Return == nil || method.Return == nil {
			return req.Return == nil && method.Return == nil
		}
		if !protocolTypeRefsEquivalent(*req.Return, *method.Return, typeParamMap) {
			return false
		}
		reqEffects, err := normalizeEffects(req.Uses, req.At)
		if err != nil {
			return false
		}
		methodEffects, err := normalizeEffects(method.Uses, method.At)
		if err != nil {
			return false
		}
		return len(missingRequiredEffects(reqEffects, methodEffects)) == 0 &&
			len(missingRequiredEffects(methodEffects, reqEffects)) == 0
	default:
		return genericTypeName(req) == genericTypeName(method)
	}
}

func missingRequiredEffects(required []string, declared []string) []string {
	if len(required) == 0 {
		return nil
	}
	have := make(map[string]struct{}, len(declared))
	for _, effect := range declared {
		have[effect] = struct{}{}
	}
	var missing []string
	for _, effect := range required {
		if _, ok := have[effect]; ok {
			continue
		}
		missing = append(missing, effect)
	}
	return missing
}

func resolveProtocolRequirementTypeRef(
	ref *frontend.TypeRef,
	module string,
	imports map[string]string,
	typeParams map[string]struct{},
) (string, bool, error) {
	if ref == nil {
		return "", false, fmt.Errorf("missing type")
	}
	switch ref.Kind {
	case frontend.TypeRefNamed:
		if ref.Name == "" {
			return "", false, fmt.Errorf("missing type name")
		}
		if _, ok := typeParams[ref.Name]; ok {
			if len(ref.TypeArgs) > 0 {
				return "", false, fmt.Errorf(
					"generic type parameter '%s' cannot have type arguments",
					ref.Name,
				)
			}
			return ref.Name, true, nil
		}
		for i := range ref.TypeArgs {
			argName, _, err := resolveProtocolRequirementTypeRef(
				&ref.TypeArgs[i],
				module,
				imports,
				typeParams,
			)
			if err != nil {
				return "", false, err
			}
			ref.TypeArgs[i].Name = argName
		}
		resolved, err := resolveTypeName(ref, module, imports)
		if err != nil {
			return "", false, err
		}
		ref.Name = resolved
		return resolved, false, nil
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		if ref.Elem == nil {
			return "", false, fmt.Errorf("missing element type")
		}
		elemName, elemGeneric, err := resolveProtocolRequirementTypeRef(
			ref.Elem,
			module,
			imports,
			typeParams,
		)
		if err != nil {
			return "", false, err
		}
		ref.Elem.Name = elemName
		if elemGeneric {
			return genericTypeName(*ref), true, nil
		}
		resolved, err := resolveTypeName(ref, module, imports)
		if err != nil {
			return "", false, err
		}
		return resolved, false, nil
	case frontend.TypeRefFunction:
		anyGeneric := false
		for i := range ref.Params {
			paramName, paramGeneric, err := resolveProtocolRequirementTypeRef(
				&ref.Params[i],
				module,
				imports,
				typeParams,
			)
			if err != nil {
				return "", false, err
			}
			ref.Params[i].Name = paramName
			anyGeneric = anyGeneric || paramGeneric
		}
		if ref.Return == nil {
			return "", false, fmt.Errorf("missing function return type")
		}
		retName, retGeneric, err := resolveProtocolRequirementTypeRef(
			ref.Return,
			module,
			imports,
			typeParams,
		)
		if err != nil {
			return "", false, err
		}
		ref.Return.Name = retName
		if _, err := normalizeEffects(ref.Uses, ref.At); err != nil {
			return "", false, err
		}
		anyGeneric = anyGeneric || retGeneric
		if anyGeneric {
			return genericTypeName(*ref), true, nil
		}
		return "ptr", false, nil
	default:
		return "", false, fmt.Errorf(
			"unsupported type reference in protocol requirement",
		)
	}
}

func validateGenericTypeRef(ref frontend.TypeRef, params map[string]struct{}) error {
	switch ref.Kind {
	case frontend.TypeRefNamed:
		if ref.Name == "" {
			return fmt.Errorf("missing type name")
		}
		if _, ok := params[ref.Name]; ok {
			return nil
		}
		if _, ok := canonicalBuiltinType(ref.Name); ok {
			return nil
		}
		if strings.Contains(ref.Name, ".") {
			return nil
		}
		return nil
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		if ref.Elem == nil {
			return fmt.Errorf("%s: missing element type", frontend.FormatPos(ref.At))
		}
		return validateGenericTypeRef(*ref.Elem, params)
	case frontend.TypeRefFunction:
		for _, param := range ref.Params {
			if err := validateGenericTypeRef(param, params); err != nil {
				return err
			}
		}
		if ref.Return == nil {
			return fmt.Errorf(
				"%s: missing function return type",
				frontend.FormatPos(ref.At),
			)
		}
		if _, err := normalizeEffects(ref.Uses, ref.At); err != nil {
			return err
		}
		return validateGenericTypeRef(*ref.Return, params)
	default:
		return fmt.Errorf(
			"%s: unsupported generic type reference kind %d",
			frontend.FormatPos(ref.At),
			ref.Kind,
		)
	}
}

func genericParamTypeNames(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, genericTypeName(param.Type))
	}
	return out
}

func genericParamNames(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, param.Name)
	}
	return out
}

func genericParamOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, param.Ownership)
	}
	return out
}

func genericParamFunctionKinds(params []frontend.ParamDecl) []bool {
	out := make([]bool, 0, len(params))
	for _, param := range params {
		out = append(out, param.Type.Kind == frontend.TypeRefFunction)
	}
	return out
}

func genericParamFunctionParamTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		row := make([]string, 0, len(param.Type.Params))
		for _, p := range param.Type.Params {
			row = append(row, formatGenericTypeRef(p))
		}
		out = append(out, row)
	}
	return out
}

func genericParamFunctionOwnership(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		out = append(out, functionTypeRefParamOwnership(param.Type))
	}
	return out
}

func genericParamFunctionReturnTypes(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction || param.Type.Return == nil {
			out = append(out, "")
			continue
		}
		out = append(out, formatGenericTypeRef(*param.Type.Return))
	}
	return out
}

func genericParamFunctionThrowsTypes(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction || param.Type.Throws == nil {
			out = append(out, "")
			continue
		}
		out = append(out, formatGenericTypeRef(*param.Type.Throws))
	}
	return out
}

func genericParamFunctionEffectTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		effects, err := normalizeEffects(param.Type.Uses, param.Type.At)
		if err != nil {
			out = append(out, nil)
			continue
		}
		out = append(out, effects)
	}
	return out
}

func paramFunctionKinds(params []frontend.ParamDecl) []bool {
	out := make([]bool, 0, len(params))
	for _, param := range params {
		out = append(out, param.Type.Kind == frontend.TypeRefFunction)
	}
	return out
}

func genericParamFunctionReturnOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, "")
			continue
		}
		out = append(out, functionTypeRefReturnOwnership(param.Type))
	}
	return out
}

func paramFunctionParamTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		row := make([]string, 0, len(param.Type.Params))
		for _, p := range param.Type.Params {
			row = append(row, p.Name)
		}
		out = append(out, row)
	}
	return out
}

func paramFunctionOwnership(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		out = append(out, functionTypeRefParamOwnership(param.Type))
	}
	return out
}

func paramFunctionReturnTypes(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction || param.Type.Return == nil {
			out = append(out, "")
			continue
		}
		out = append(out, param.Type.Return.Name)
	}
	return out
}

func paramFunctionReturnOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, "")
			continue
		}
		out = append(out, functionTypeRefReturnOwnership(param.Type))
	}
	return out
}

func paramFunctionThrowsTypes(
	params []frontend.ParamDecl,
	module string,
	imports map[string]string,
) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		throwsType, err := functionTypeRefThrowsType(param.Type, module, imports)
		if err != nil {
			out = append(out, "")
			continue
		}
		out = append(out, throwsType)
	}
	return out
}

func paramFunctionEffectTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		effects, err := normalizeEffects(param.Type.Uses, param.Type.At)
		if err != nil {
			out = append(out, nil)
			continue
		}
		out = append(out, effects)
	}
	return out
}

func throwingReturnSlots(successSlots, errorSlots int) int {
	if successSlots == 1 && errorSlots == 1 {
		// Preserve the compact v0.5 layout for existing single-slot typed errors.
		return 2
	}
	return successSlots + errorSlots + 1
}

func throwingScratchSlots(errorSlots int) int {
	if errorSlots <= 0 {
		return 0
	}
	return errorSlots
}

func formatGenericTypeRef(ref frontend.TypeRef) string {
	switch ref.Kind {
	case frontend.TypeRefSlice:
		if ref.Elem == nil {
			return "[]?"
		}
		return "[]" + formatGenericTypeRef(*ref.Elem)
	case frontend.TypeRefArray:
		if ref.Elem == nil {
			return fmt.Sprintf("[%d]?", ref.Len)
		}
		return fmt.Sprintf("[%d]%s", ref.Len, formatGenericTypeRef(*ref.Elem))
	case frontend.TypeRefOptional:
		if ref.Elem == nil {
			return "?"
		}
		return formatGenericTypeRef(*ref.Elem) + "?"
	case frontend.TypeRefFunction:
		parts := make([]string, 0, len(ref.Params))
		for i, param := range ref.Params {
			formatted := formatGenericTypeRef(param)
			if i < len(ref.ParamOwnership) && ref.ParamOwnership[i] != "" {
				formatted = ref.ParamOwnership[i] + " " + formatted
			}
			parts = append(parts, formatted)
		}
		ret := "?"
		if ref.Return != nil {
			ret = formatGenericTypeRef(*ref.Return)
		}
		out := "fn(" + strings.Join(parts, ", ") + ") -> " + ret
		if ref.Throws != nil {
			out += " throws " + formatGenericTypeRef(*ref.Throws)
		}
		if len(ref.Uses) > 0 {
			out += " uses " + strings.Join(ref.Uses, ", ")
		}
		return out
	default:
		if len(ref.TypeArgs) > 0 {
			args := make([]string, 0, len(ref.TypeArgs))
			for _, arg := range ref.TypeArgs {
				args = append(args, formatGenericTypeRef(arg))
			}
			return ref.Name + "<" + strings.Join(args, ", ") + ">"
		}
		return ref.Name
	}
}

// ---- checker_analysis_flow.go ----

type functionAnalysisState struct {
	ownedStringReturnsV7 ownedStringReturnFactsV7

	touchesMutableGlobals               bool
	returnFunctionSymbol                string
	returnFunctionParamName             string
	returnFunctionCaptures              []frontend.ClosureCapture
	returnFunctionTouchesMutableGlobals bool
	returnFunctionEscapeKind            CallableEscapeKind
	returnFunctionHandleValue           bool
	returnFunctionFields                map[string]FunctionFieldInfo
	returnEnumPayloadFunctions          map[string]FunctionFieldInfo
	returnEnumPayloadFields             map[string]FunctionFieldInfo
	borrowedReturnOwner                 string
	secretTaint                         map[string]bool
	privacyParameterSources             map[string]map[int]struct{}
	privacyValues                       map[string]privacyStaticValueV1
	returnPrivacyParameterSources       map[int]struct{}
	throwPrivacyParameterSources        map[int]struct{}
	observablePrivacyParameterSources   map[int]struct{}
	privacyControlSources               map[int]struct{}
	privacyControlValue                 privacyStaticValueV1
	returnPrivacyValue                  privacyStaticValueV1
	throwPrivacyValue                   privacyStaticValueV1
	observablePrivacyValue              privacyStaticValueV1
	returnPrivacyValueSet               bool
	throwPrivacyValueSet                bool
	observablePrivacyValueSet           bool
	privacyUnknownDispatch              bool
	returnPrivacyImplicit               bool
	throwPrivacyImplicit                bool
	surfaceFramePixels                  map[string]string
	currentFuncName                     string
	funcReturnSecretTaint               map[string]bool
	funcParamSecretTaint                map[string]map[string]bool
	discoveredParamTaint                bool
	allowSecretReturn                   bool
	rejectSecretReturn                  bool
	exportedFuncName                    string
	returnSecretTaint                   bool
	throwSecretTaint                    bool
	secretControlDepth                  int
	privacyControlDepth                 int
	surfacePresentedFrames              map[string]frontend.Position
	surfaceFrameOwners                  map[string]string
	surfaceHandleOwners                 map[string]string
	releaseLifecycleUnsupported         string
	loopCurrentOwnerCandidateV1         *LoopCurrentOwnerCandidateV1
	sendTypedOwnedCallsV2               semanticsmodel.SendTypedOwnedCallsV2
}

func newFunctionAnalysisState(
	fn *frontend.FuncDecl,
	policy functionClausePolicy,
	fullName string,
	returnSecretTaint map[string]bool,
	paramSecretTaint map[string]map[string]bool,
	types map[string]*TypeInfo,
) *functionAnalysisState {
	analysis := &functionAnalysisState{
		secretTaint:                       make(map[string]bool),
		privacyParameterSources:           make(map[string]map[int]struct{}),
		privacyValues:                     make(map[string]privacyStaticValueV1),
		returnPrivacyParameterSources:     make(map[int]struct{}),
		throwPrivacyParameterSources:      make(map[int]struct{}),
		observablePrivacyParameterSources: make(map[int]struct{}),
		currentFuncName:                   fullName,
		funcReturnSecretTaint:             returnSecretTaint,
		funcParamSecretTaint:              paramSecretTaint,
		allowSecretReturn:                 policy.hasPrivacy,
		rejectSecretReturn:                fn.ExportName != "",
		exportedFuncName:                  fn.Name,
	}
	for index, param := range fn.Params {
		analysis.privacyParameterSources[param.Name] = map[int]struct{}{index: {}}
		analysis.privacyValues[param.Name] = privacyStaticValueForTypeV1(param.Type.Name)
		if typeUsesSecret(param.Type.Name, types) {
			analysis.secretTaint[param.Name] = true
		}
	}
	if inbound := paramSecretTaint[fullName]; len(inbound) > 0 {
		for name, tainted := range inbound {
			if tainted {
				analysis.secretTaint[name] = true
			}
		}
	}
	return analysis
}

func recordReturnFunctionCaptures(
	analysis *functionAnalysisState,
	captures []frontend.ClosureCapture,
) {
	if analysis == nil || len(captures) == 0 ||
		len(analysis.returnFunctionCaptures) > 0 {
		return
	}
	analysis.returnFunctionCaptures = append(
		[]frontend.ClosureCapture(nil),
		captures...)
}

func recordReturnFunctionTargetMutableGlobalUse(
	analysis *functionAnalysisState,
	sig FuncSig,
) {
	if analysis != nil && sig.TouchesMutableGlobals {
		analysis.returnFunctionTouchesMutableGlobals = true
	}
}

func applyInterfaceFunctionReturnMetadata(
	sig *FuncSig,
	fn *frontend.FuncDecl,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	if sig == nil || fn == nil {
		return false, nil
	}
	changed := false
	for _, stmt := range fn.Body {
		if throwStmt, ok := stmt.(*frontend.ThrowStmt); ok {
			if typeContainsResourceHandle(sig.ThrowsType, types) {
				state := newRegionState(nil)
				initParamRegions(fn.Params, state, types)
				summary, unknown, err := returnResourceSummaryForExpr(
					throwStmt.Value,
					sig.ThrowsType,
					funcs,
					types,
					module,
					imports,
					state,
				)
				if err != nil {
					return false, err
				}
				if !unknown &&
					!returnResourceSummariesEqual(sig.ThrowResourceSummary, summary) {
					sig.ThrowResourceSummary = cloneReturnResourceSummary(summary)
					changed = true
				}
			}
			continue
		}
		if sig.ReturnFunctionType {
			nestedChanged, err := applyInterfaceFunctionReturnParamMetadataFromNestedStmt(
				sig,
				stmt,
				types,
				module,
				imports,
			)
			if err != nil {
				return false, err
			}
			if nestedChanged {
				changed = true
			}
		}
		ret, ok := stmt.(*frontend.ReturnStmt)
		if !ok {
			continue
		}
		if typeContainsResourceHandle(sig.ThrowsType, types) {
			if tryExpr, ok := ret.Value.(*frontend.TryExpr); ok {
				if call, ok := tryExpr.X.(*frontend.CallExpr); ok {
					resolved := call.Name
					calleeSig, ok := funcs[resolved]
					if !ok {
						var err error
						resolved, err = resolveKnownCallName(
							call.Name,
							funcs,
							module,
							imports,
							call.At,
						)
						if err != nil {
							return false, err
						}
						calleeSig, ok = funcs[resolved]
					}
					if ok && calleeSig.ThrowsType != "" {
						state := newRegionState(nil)
						initParamRegions(fn.Params, state, types)
						if err := recordTryCallThrowResourceSummary(
							call,
							calleeSig,
							funcs,
							types,
							module,
							imports,
							state,
						); err != nil {
							return false, err
						}
						if len(state.throwResourceSummary) > 0 &&
							!returnResourceSummariesEqual(
								sig.ThrowResourceSummary,
								state.throwResourceSummary,
							) {
							sig.ThrowResourceSummary = cloneReturnResourceSummary(
								state.throwResourceSummary,
							)
							changed = true
						}
					}
				}
			}
		}
		if typeContainsResourceHandle(sig.ReturnType, types) {
			state := newRegionState(nil)
			initParamRegions(fn.Params, state, types)
			summary, unknown, err := returnResourceSummaryForExpr(
				ret.Value,
				sig.ReturnType,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err != nil {
				return false, err
			}
			newReturnResourceParam := regionNone
			newReturnResourcePath := ""
			newReturnResourceSummary := ReturnResourceSummary(nil)
			if unknown {
				newReturnResourceParam = regionUnknown
			} else if len(summary) > 0 {
				newReturnResourceSummary = cloneReturnResourceSummary(summary)
				if provenances := summary[""]; len(provenances) == 1 {
					newReturnResourceParam = provenances[0].ParamIndex
					newReturnResourcePath = provenances[0].ParamPath
				}
			}
			if sig.ReturnResourceParam != newReturnResourceParam ||
				sig.ReturnResourcePath != newReturnResourcePath ||
				!returnResourceSummariesEqual(
					sig.ReturnResourceSummary,
					newReturnResourceSummary,
				) {
				sig.ReturnResourceParam = newReturnResourceParam
				sig.ReturnResourcePath = newReturnResourcePath
				sig.ReturnResourceSummary = newReturnResourceSummary
				changed = true
			}
		}
		if typeMayContainRegion(sig.ReturnType, types) &&
			!typeContainsResourceHandle(sig.ReturnType, types) {
			summary, err := returnRegionSummaryForInterfaceExpr(
				ret.Value,
				sig.ReturnType,
				sig.Effects,
				fn,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return false, err
			}
			newReturnRegionParam := regionNone
			if len(summary) > 0 {
				commonParam := regionNone
				for _, paramIndex := range summary {
					if commonParam == regionNone {
						commonParam = paramIndex
						continue
					}
					if commonParam != paramIndex {
						commonParam = regionUnknown
						break
					}
				}
				if commonParam >= 0 {
					newReturnRegionParam = commonParam
				}
			}
			if sig.ReturnRegionParam != newReturnRegionParam ||
				!returnRegionSummariesEqual(sig.ReturnRegionSummary, summary) {
				sig.ReturnRegionParam = newReturnRegionParam
				sig.ReturnRegionSummary = cloneReturnRegionSummary(summary)
				changed = true
			}
		}
		if sig.ReturnFunctionType {
			if closure, ok := ret.Value.(*frontend.ClosureExpr); ok {
				locals, err := interfaceFunctionReturnStubLocals(
					fn.Body,
					ret,
					types,
					module,
					imports,
				)
				if err != nil {
					return false, err
				}
				if err := configureClosureCaptures(
					closure,
					locals,
					funcs,
					types,
					module,
					callableBoundaryReturn,
					true,
					"interface function-typed return",
				); err != nil {
					return false, err
				}
				if len(closure.Captures) > 0 {
					target := closureFunctionValueName(closure, funcs, module)
					if sig.ReturnFunctionSymbol != target {
						sig.ReturnFunctionSymbol = target
						changed = true
					}
					if !closureCapturesEqual(
						sig.ReturnFunctionCaptures,
						closure.Captures,
					) {
						sig.ReturnFunctionCaptures = append(
							[]frontend.ClosureCapture(nil),
							closure.Captures...)
						changed = true
					}
					captureSlots, err := functionCaptureSlotCount(
						closure.Captures,
						types,
					)
					if err != nil {
						return false, err
					}
					escapeKind := CallableEscapeKind("")
					handleValue := false
					if captureSlots > FnPtrEnvSlotCount {
						contract, _ := closureCallableContract(closure, funcs, module)
						escapeKind, handleValue, err = requireCallableContractForOversizedCaptures(
							closure.At,
							target,
							closure.Captures,
							contract,
							types,
						)
						if err != nil {
							return false, err
						}
					}
					if sig.ReturnFunctionEscapeKind != escapeKind {
						sig.ReturnFunctionEscapeKind = escapeKind
						changed = true
					}
					if sig.ReturnFunctionHandleValue != handleValue {
						sig.ReturnFunctionHandleValue = handleValue
						changed = true
					}
					desiredReturnSlots := sig.ReturnSlots
					if handleValue {
						desiredReturnSlots = CallableHandleSlotCount
					}
					if sig.ReturnSlots != desiredReturnSlots {
						sig.ReturnSlots = desiredReturnSlots
						changed = true
					}
				}
				continue
			}
			if id, ok := ret.Value.(*frontend.IdentExpr); ok {
				for i, name := range sig.ParamNames {
					if name != id.Name || i >= len(sig.ParamFunctionTypes) ||
						!sig.ParamFunctionTypes[i] {
						continue
					}
					if sig.ReturnFunctionParamName != name {
						sig.ReturnFunctionParamName = name
						changed = true
					}
				}
				continue
			}
			fieldPath := callbackArgumentName(ret.Value)
			if fieldPath != "" {
				for _, name := range sig.ParamNames {
					if fieldPath == name || !ownershipPathPrefix(name, fieldPath) {
						continue
					}
					if sig.ReturnFunctionParamName != fieldPath {
						sig.ReturnFunctionParamName = fieldPath
						changed = true
					}
				}
			}
		}
		returnFields, err := functionFieldsFromReturnedStructExpr(
			sig.ReturnType,
			ret.Value,
			nil,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if !functionFieldMapsEqual(sig.ReturnFunctionFields, returnFields) {
			sig.ReturnFunctionFields = cloneFunctionFieldMap(returnFields)
			changed = true
		}
		returnPayloadFields, err := enumPayloadFieldsFromReturnedStructExpr(
			sig.ReturnType,
			ret.Value,
			nil,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if !functionFieldMapsEqual(sig.ReturnEnumPayloadFields, returnPayloadFields) {
			sig.ReturnEnumPayloadFields = cloneFunctionFieldMap(returnPayloadFields)
			changed = true
		}
		returnPayloads, err := enumPayloadFunctionsFromReturnedEnumExpr(
			sig.ReturnType,
			ret.Value,
			nil,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if !functionFieldMapsEqual(sig.ReturnEnumPayloadFunctions, returnPayloads) {
			sig.ReturnEnumPayloadFunctions = cloneFunctionFieldMap(returnPayloads)
			changed = true
		}
	}
	return changed, nil
}

func returnRegionSummaryForInterfaceExpr(
	expr frontend.Expr,
	returnType string,
	effectNames []string,
	fn *frontend.FuncDecl,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (ReturnRegionSummary, error) {
	if expr == nil || fn == nil || !typeMayContainRegion(returnType, types) {
		return nil, nil
	}
	state := newRegionState(nil)
	initParamRegions(fn.Params, state, types)
	locals, err := interfaceParamRegionLocals(fn.Params, types, module, imports)
	if err != nil {
		return nil, err
	}
	effects := newEffectContext(
		module+"."+fn.Name,
		effectNames,
		fn.Uses,
		strings.HasPrefix(module, "__"),
	)
	tname, regionID, err := checkExprWithEffects(
		expr,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		nil,
	)
	if err != nil {
		return nil, err
	}
	if !typesCompatibleWithNullPtr(returnType, tname, expr) {
		if reason := scalarTypeMismatchReasonV1(returnType, tname); reason != "" {
			return nil, fmt.Errorf("%s: %s", frontend.FormatPos(expr.Pos()), reason)
		}
		return nil, fmt.Errorf(
			"%s: type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(expr.Pos()),
			returnType,
			tname,
		)
	}
	tree := regionTreeForExpr(returnType, expr, regionID, types, state)
	if len(tree) == 0 {
		return nil, nil
	}
	if err := state.recordReturnRegionSummary(tree, expr.Pos()); err != nil {
		return nil, err
	}
	return cloneReturnRegionSummary(state.returnRegionSummary), nil
}

func interfaceParamRegionLocals(
	params []frontend.ParamDecl,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]LocalInfo, error) {
	locals := make(map[string]LocalInfo, len(params))
	slotIndex := 0
	for _, param := range params {
		paramTypeName, err := resolveTypeName(&param.Type, module, imports)
		if err != nil {
			return nil, err
		}
		info, err := ensureTypeInfo(paramTypeName, types)
		if err != nil {
			return nil, err
		}
		locals[param.Name] = LocalInfo{
			Base:      slotIndex,
			SlotCount: info.SlotCount,
			TypeName:  paramTypeName,
			Mutable:   param.Ownership == "inout",
		}
		slotIndex += info.SlotCount
	}
	return locals, nil
}

func applyInterfaceFunctionReturnParamMetadataFromNestedStmt(
	sig *FuncSig,
	stmt frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	match, ok := stmt.(*frontend.MatchStmt)
	if !ok {
		return false, nil
	}
	payloadBindings, err := interfaceMatchFunctionPayloadBindings(
		*sig,
		match,
		types,
		module,
		imports,
	)
	if err != nil {
		return false, err
	}
	changed := false
	for _, c := range match.Cases {
		for _, caseStmt := range c.Body {
			ret, ok := caseStmt.(*frontend.ReturnStmt)
			if !ok {
				continue
			}
			paramRef := interfaceFunctionReturnParamRef(
				*sig,
				ret.Value,
				payloadBindings,
			)
			if paramRef == "" || sig.ReturnFunctionParamName == paramRef {
				continue
			}
			sig.ReturnFunctionParamName = paramRef
			changed = true
		}
	}
	return changed, nil
}

func interfaceFunctionReturnParamRef(
	sig FuncSig,
	expr frontend.Expr,
	payloadBindings map[string]string,
) string {
	if id, ok := expr.(*frontend.IdentExpr); ok {
		if payloadRef := payloadBindings[id.Name]; payloadRef != "" {
			return payloadRef
		}
		for i, name := range sig.ParamNames {
			if name == id.Name && i < len(sig.ParamFunctionTypes) &&
				sig.ParamFunctionTypes[i] {
				return name
			}
		}
	}
	fieldPath := callbackArgumentName(expr)
	if fieldPath == "" {
		return ""
	}
	for _, name := range sig.ParamNames {
		if fieldPath != name && ownershipPathPrefix(name, fieldPath) {
			return fieldPath
		}
	}
	return ""
}

func interfaceMatchFunctionPayloadBindings(
	sig FuncSig,
	match *frontend.MatchStmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]string, error) {
	id, ok := match.Value.(*frontend.IdentExpr)
	if !ok {
		return nil, nil
	}
	paramIndex := -1
	for i, name := range sig.ParamNames {
		if name == id.Name {
			paramIndex = i
			break
		}
	}
	if paramIndex < 0 || paramIndex >= len(sig.ParamTypes) {
		return nil, nil
	}
	scrutType := sig.ParamTypes[paramIndex]
	bindings := map[string]string{}
	for _, c := range match.Cases {
		enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr)
		if !ok {
			continue
		}
		caseType, caseInfo, found, err := resolveEnumCasePattern(
			enumPat,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		if !found || caseType != scrutType {
			continue
		}
		for i, binding := range enumPat.Bindings {
			if i >= len(caseInfo.PayloadFunctionTypes) ||
				!caseInfo.PayloadFunctionTypes[i] {
				continue
			}
			bindings[binding] = id.Name + "#" + enumPayloadFunctionKey(
				caseInfo.Ordinal,
				i,
			)
		}
	}
	return bindings, nil
}

func interfaceFunctionReturnStubLocals(
	body []frontend.Stmt,
	stop *frontend.ReturnStmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]LocalInfo, error) {
	locals := map[string]LocalInfo{}
	slot := 0
	for _, stmt := range body {
		if stmt == stop {
			break
		}
		let, ok := stmt.(*frontend.LetStmt)
		if !ok {
			continue
		}
		typeName, err := resolveTypeName(&let.Type, module, imports)
		if err != nil {
			return nil, err
		}
		info, ok := types[typeName]
		if !ok {
			return nil, fmt.Errorf(
				"%s: unknown type '%s'",
				frontend.FormatPos(let.At),
				typeName,
			)
		}
		locals[let.Name] = LocalInfo{
			Base:      slot,
			SlotCount: info.SlotCount,
			TypeName:  typeName,
			Mutable:   let.Mutable,
			Const:     let.Const,
		}
		slot += info.SlotCount
	}
	return locals, nil
}

func (analysis *functionAnalysisState) localSecretTainted(name string) bool {
	return analysis != nil && analysis.secretTaint != nil && analysis.secretTaint[name]
}

func (analysis *functionAnalysisState) setLocalSecretTaint(name string, tainted bool) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.secretTaint == nil {
		analysis.secretTaint = make(map[string]bool)
	}
	if tainted {
		analysis.secretTaint[name] = true
		return
	}
	delete(analysis.secretTaint, name)
}

func (analysis *functionAnalysisState) localPrivacyParameterSourcesV1(
	name string,
) map[int]struct{} {
	if analysis == nil || analysis.privacyParameterSources == nil {
		return nil
	}
	return clonePrivacyParameterSourceSetV1(analysis.privacyParameterSources[name])
}

func (analysis *functionAnalysisState) addLocalPrivacyParameterSourcesV1(
	name string,
	sources map[int]struct{},
) {
	if analysis == nil || name == "" || len(sources) == 0 {
		return
	}
	if analysis.privacyParameterSources == nil {
		analysis.privacyParameterSources = make(map[string]map[int]struct{})
	}
	merged := analysis.privacyParameterSources[name]
	if merged == nil {
		merged = make(map[int]struct{}, len(sources))
		analysis.privacyParameterSources[name] = merged
	}
	for source := range sources {
		merged[source] = struct{}{}
	}
}

func (analysis *functionAnalysisState) setLocalPrivacyParameterSourcesV1(
	name string,
	sources map[int]struct{},
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.privacyParameterSources == nil {
		analysis.privacyParameterSources = make(map[string]map[int]struct{})
	}
	analysis.privacyParameterSources[name] = mergePrivacyParameterSourceSetsV1(
		analysis.privacyParameterSources[name],
		sources,
	)
}

func (analysis *functionAnalysisState) setLocalPrivacyValueV1(
	name string,
	value privacyStaticValueV1,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.privacyValues == nil {
		analysis.privacyValues = make(map[string]privacyStaticValueV1)
	}
	if existing, ok := analysis.privacyValues[name]; ok {
		joined, err := joinPrivacyStaticValuesV1(existing, value)
		if err != nil {
			analysis.privacyValues[name] = unknownDispatchPrivacyStaticValueV1()
			return
		}
		value = joined
	}
	analysis.privacyValues[name] = value
}

func (analysis *functionAnalysisState) recordReturnPrivacyValueV1(
	value privacyStaticValueV1,
) error {
	if analysis == nil {
		return nil
	}
	if !analysis.returnPrivacyValueSet {
		analysis.returnPrivacyValue = value
		analysis.returnPrivacyValueSet = true
		return nil
	}
	joined, err := joinPrivacyStaticValuesV1(analysis.returnPrivacyValue, value)
	if err != nil {
		return err
	}
	analysis.returnPrivacyValue = joined
	return nil
}

func (analysis *functionAnalysisState) recordThrowPrivacyValueV1(
	value privacyStaticValueV1,
) error {
	if analysis == nil {
		return nil
	}
	if !analysis.throwPrivacyValueSet {
		analysis.throwPrivacyValue = value
		analysis.throwPrivacyValueSet = true
		return nil
	}
	joined, err := joinPrivacyStaticValuesV1(analysis.throwPrivacyValue, value)
	if err != nil {
		return err
	}
	analysis.throwPrivacyValue = joined
	return nil
}

func (analysis *functionAnalysisState) recordObservablePrivacyEffectV1(
	sources map[int]struct{},
	value privacyStaticValueV1,
) error {
	if analysis == nil {
		return nil
	}
	if analysis.observablePrivacyParameterSources == nil {
		analysis.observablePrivacyParameterSources = make(map[int]struct{})
	}
	if analysis.underPrivacyControlV1() {
		sources = mergePrivacyParameterSourceSetsV1(
			sources,
			analysis.privacyControlSources,
		)
		joined, err := joinPrivacyStaticValuesV1(value, analysis.privacyControlValue)
		if err != nil {
			return err
		}
		value = withPrivacyStaticFlagV1(joined, "IMPLICIT_FLOW")
	}
	for source := range sources {
		analysis.observablePrivacyParameterSources[source] = struct{}{}
	}
	if !analysis.observablePrivacyValueSet {
		analysis.observablePrivacyValue = value
		analysis.observablePrivacyValueSet = true
	} else {
		joined, err := joinPrivacyStaticValuesV1(analysis.observablePrivacyValue, value)
		if err != nil {
			return err
		}
		analysis.observablePrivacyValue = joined
	}
	if value.UnknownDispatch {
		analysis.privacyUnknownDispatch = true
	}
	return nil
}

func (analysis *functionAnalysisState) recordReturnPrivacySourcesV1(
	sources map[int]struct{},
	implicit bool,
) {
	if analysis == nil {
		return
	}
	for source := range sources {
		analysis.returnPrivacyParameterSources[source] = struct{}{}
	}
	if implicit {
		analysis.returnPrivacyImplicit = true
		for source := range analysis.privacyControlSources {
			analysis.returnPrivacyParameterSources[source] = struct{}{}
		}
	}
}

func (analysis *functionAnalysisState) recordThrowPrivacySourcesV1(
	sources map[int]struct{},
	implicit bool,
) {
	if analysis == nil {
		return
	}
	for source := range sources {
		analysis.throwPrivacyParameterSources[source] = struct{}{}
	}
	if implicit {
		analysis.throwPrivacyImplicit = true
		for source := range analysis.privacyControlSources {
			analysis.throwPrivacyParameterSources[source] = struct{}{}
		}
	}
}

func clonePrivacyParameterSourceSetV1(
	sources map[int]struct{},
) map[int]struct{} {
	if len(sources) == 0 {
		return nil
	}
	out := make(map[int]struct{}, len(sources))
	for source := range sources {
		out[source] = struct{}{}
	}
	return out
}

func mergePrivacyParameterSourceSetsV1(
	sets ...map[int]struct{},
) map[int]struct{} {
	var out map[int]struct{}
	for _, sources := range sets {
		for source := range sources {
			if out == nil {
				out = make(map[int]struct{})
			}
			out[source] = struct{}{}
		}
	}
	return out
}

func privacyParameterSourceSliceV1(sources map[int]struct{}) []int {
	out := make([]int, 0, len(sources))
	for source := range sources {
		out = append(out, source)
	}
	sort.Ints(out)
	return out
}

func (analysis *functionAnalysisState) localSurfaceFramePixels(name string) bool {
	_, ok := analysis.localSurfaceFramePixelsSource(name)
	return ok
}

func (analysis *functionAnalysisState) localSurfaceFramePixelsSource(
	name string,
) (string, bool) {
	if analysis == nil || analysis.surfaceFramePixels == nil {
		return "", false
	}
	source, ok := analysis.surfaceFramePixels[name]
	return source, ok
}

func (analysis *functionAnalysisState) setLocalSurfaceFramePixelsSource(
	name string,
	frameName string,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfaceFramePixels == nil {
		analysis.surfaceFramePixels = make(map[string]string)
	}
	if frameName != "" {
		analysis.surfaceFramePixels[name] = frameName
		return
	}
	delete(analysis.surfaceFramePixels, name)
}

func bindLocalSurfaceFramePixelsSource(
	locals map[string]LocalInfo,
	analysis *functionAnalysisState,
	name string,
	frameName string,
) {
	if analysis != nil {
		analysis.setLocalSurfaceFramePixelsSource(name, frameName)
	}
	if info, ok := locals[name]; ok {
		info.SurfaceFramePixelsSource = frameName
		locals[name] = info
	}
}

func (analysis *functionAnalysisState) markSurfaceFramePresented(
	name string,
	pos frontend.Position,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfacePresentedFrames == nil {
		analysis.surfacePresentedFrames = make(map[string]frontend.Position)
	}
	analysis.surfacePresentedFrames[name] = pos
}

func (analysis *functionAnalysisState) clearSurfaceFramePresented(name string) {
	if analysis == nil || name == "" {
		return
	}
	delete(analysis.surfacePresentedFrames, name)
}

func (analysis *functionAnalysisState) localSurfaceFrameOwner(
	name string,
) (string, bool) {
	if analysis == nil || analysis.surfaceFrameOwners == nil {
		return "", false
	}
	owner, ok := analysis.surfaceFrameOwners[name]
	return owner, ok
}

func (analysis *functionAnalysisState) setLocalSurfaceFrameOwner(
	name string,
	owner string,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfaceFrameOwners == nil {
		analysis.surfaceFrameOwners = make(map[string]string)
	}
	if owner != "" {
		analysis.surfaceFrameOwners[name] = owner
		return
	}
	delete(analysis.surfaceFrameOwners, name)
}

func (analysis *functionAnalysisState) localSurfaceHandleOwner(
	name string,
) (string, bool) {
	if analysis == nil || analysis.surfaceHandleOwners == nil {
		return "", false
	}
	owner, ok := analysis.surfaceHandleOwners[name]
	return owner, ok
}

func (analysis *functionAnalysisState) setLocalSurfaceHandleOwner(
	name string,
	owner string,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfaceHandleOwners == nil {
		analysis.surfaceHandleOwners = make(map[string]string)
	}
	if owner != "" {
		analysis.surfaceHandleOwners[name] = owner
		return
	}
	delete(analysis.surfaceHandleOwners, name)
}

func (analysis *functionAnalysisState) checkSurfaceFramePixelsUsable(
	name string,
	pos frontend.Position,
) error {
	frameName, ok := analysis.localSurfaceFramePixelsSource(name)
	if !ok || frameName == "" || analysis.surfacePresentedFrames == nil {
		return nil
	}
	if _, presented := analysis.surfacePresentedFrames[frameName]; !presented {
		return nil
	}
	return lifetimeDiagnosticf(
		pos,
		("surface frame pixels alias '%s' cannot be used after frame " +
			"'%s' was presented; keep Frame.pixels local to the active " +
			"Surface frame"),
		name,
		frameName,
	)
}

func (analysis *functionAnalysisState) underSecretControl() bool {
	return analysis != nil && analysis.secretControlDepth > 0
}

func (analysis *functionAnalysisState) underPrivacyControlV1() bool {
	return analysis != nil && analysis.privacyControlDepth > 0
}

func (analysis *functionAnalysisState) withSecretControl(
	tainted bool,
	fn func() error,
) error {
	return analysis.withSecretControlSourcesV1(
		tainted,
		nil,
		privacyStaticValueForTypeV1(""),
		fn,
	)
}

func (analysis *functionAnalysisState) withSecretControlSourcesV1(
	tainted bool,
	sources map[int]struct{},
	value privacyStaticValueV1,
	fn func() error,
) error {
	privacyControlled := value.Class != "" &&
		value.Class != semanticsmodel.PrivacyClassPublicV1
	privacyControlled = privacyControlled || len(sources) > 0 || value.UnknownDispatch
	if analysis == nil || (!tainted && !privacyControlled) {
		return fn()
	}
	savedSources := clonePrivacyParameterSourceSetV1(analysis.privacyControlSources)
	savedValue := analysis.privacyControlValue
	analysis.privacyControlSources = mergePrivacyParameterSourceSetsV1(
		analysis.privacyControlSources,
		sources,
	)
	joined, err := joinPrivacyStaticValuesV1(analysis.privacyControlValue, value)
	if err != nil {
		return err
	}
	analysis.privacyControlValue = withPrivacyStaticFlagV1(joined, "IMPLICIT_FLOW")
	analysis.privacyControlDepth++
	if tainted {
		analysis.secretControlDepth++
	}
	defer func() {
		analysis.privacyControlDepth--
		if tainted {
			analysis.secretControlDepth--
		}
		analysis.privacyControlSources = savedSources
		analysis.privacyControlValue = savedValue
	}()
	return fn()
}

func (analysis *functionAnalysisState) markFunctionParamSecretTaint(
	funcName, paramName string,
) {
	if analysis == nil || funcName == "" || paramName == "" ||
		analysis.funcParamSecretTaint == nil {
		return
	}
	params := analysis.funcParamSecretTaint[funcName]
	if params == nil {
		params = make(map[string]bool)
		analysis.funcParamSecretTaint[funcName] = params
	}
	if !params[paramName] {
		params[paramName] = true
		analysis.discoveredParamTaint = true
	}
}

func (analysis *functionAnalysisState) copySecretTaint() map[string]bool {
	if analysis == nil || len(analysis.secretTaint) == 0 {
		return make(map[string]bool)
	}
	out := make(map[string]bool, len(analysis.secretTaint))
	for name, tainted := range analysis.secretTaint {
		if tainted {
			out[name] = true
		}
	}
	return out
}

func (analysis *functionAnalysisState) restoreSecretTaint(snapshot map[string]bool) {
	if analysis == nil {
		return
	}
	analysis.secretTaint = copySecretTaintMap(snapshot)
}

func copySecretTaintMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return make(map[string]bool)
	}
	dst := make(map[string]bool, len(src))
	for name, tainted := range src {
		if tainted {
			dst[name] = true
		}
	}
	return dst
}

func mergeSecretTaintMaps(a, b map[string]bool) map[string]bool {
	merged := copySecretTaintMap(a)
	for name, tainted := range b {
		if tainted {
			merged[name] = true
		}
	}
	return merged
}

func validateDeferBodyControl(stmts []frontend.Stmt, loopDepth int) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.ReturnStmt:
			return fmt.Errorf("%s: return is not allowed in defer", frontend.FormatPos(s.At))
		case *frontend.ThrowStmt:
			return fmt.Errorf("%s: throw is not allowed in defer", frontend.FormatPos(s.At))
		case *frontend.DeferStmt:
			return fmt.Errorf("%s: nested defer is not allowed in defer", frontend.FormatPos(s.At))
		case *frontend.BreakStmt:
			if loopDepth == 0 {
				return fmt.Errorf(("%s: break is not allowed in defer outside a cleanup-local " +
					"loop"), frontend.FormatPos(s.At))
			}
		case *frontend.ContinueStmt:
			if loopDepth == 0 {
				return fmt.Errorf(("%s: continue is not allowed in defer outside a " +
					"cleanup-local loop"), frontend.FormatPos(s.At))
			}
		case *frontend.IfStmt:
			if err := validateDeferBodyControl(s.Then, loopDepth); err != nil {
				return err
			}
			if err := validateDeferBodyControl(s.Else, loopDepth); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := validateDeferBodyControl(s.Then, loopDepth); err != nil {
				return err
			}
			if err := validateDeferBodyControl(s.Else, loopDepth); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth+1); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth+1); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			for _, c := range s.Cases {
				if err := validateDeferBodyControl(c.Body, loopDepth); err != nil {
					return err
				}
			}
		case *frontend.IslandStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth); err != nil {
				return err
			}
		case *frontend.UnsafeStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth); err != nil {
				return err
			}
		}
	}
	return nil
}

type deferredResourceFinalizer struct {
	ownerPath string
	pos       frontend.Position
}

func deferredResourceFinalizers(stmts []frontend.Stmt) []deferredResourceFinalizer {
	var finalizers []deferredResourceFinalizer
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.DropStmt:
			ownerPath := s.OwnerPath
			if ownerPath == "" {
				ownerPath, _ = resourcePathForExpr(s.Value)
			}
			finalizers = append(finalizers, deferredResourceFinalizer{
				ownerPath: ownerPath,
				pos:       s.At,
			})
		case *frontend.FreeStmt:
			finalizers = append(finalizers, deferredResourceFinalizer{
				ownerPath: s.OwnerPath,
				pos:       s.At,
			})
		}
	}
	return finalizers
}

func checkDeferBody(
	body []frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	returnType string,
	borrowedParams map[string]struct{},
	inoutParams map[string]struct{},
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	savedRegionVars := copyRegionVars(state.regionVars)
	savedUnknownVars := copyBoolMap(state.unknownVars)
	savedUnknownConflicts := copyRegionConflictMap(state.unknownConflicts)
	savedReachable := state.reachable
	savedConsumedVars := copyConsumedVars(state.consumedVars)
	savedMaybeConsumedVars := copyOwnershipJoinConflicts(state.maybeConsumedVars)
	savedOwnershipAliases := copyStringMap(state.ownershipAliases)
	savedBorrowedPtrAliases := copyStringMap(state.borrowedPtrAliases)
	savedOwnedRegionSliceOwners := copyStringMap(state.ownedRegionSliceOwners)
	savedOwnedAllocationSlices := copyBoolMap(state.ownedAllocationSlices)
	savedAwaitInvalidatedBorrow := copyPositionByIntMap(state.awaitInvalidatedBorrow)
	savedConsumedResources := copyConsumedResources(state.consumedResources)
	savedResourceVars := copyResourceVars(state.resourceVars)
	savedUnknownResources := copyUnknownResources(state.unknownResources)
	savedFinalizedResources := copyFinalizedResources(state.finalizedResources)
	savedSecretTaint := analysis.copySecretTaint()
	savedNextResourceID := state.nextResourceID
	savedReturnRegion := state.returnRegion
	savedReturnRegionSet := state.returnRegionSet
	savedReturnRegionSummary := cloneReturnRegionSummary(state.returnRegionSummary)
	savedReturnOwnerSummary := cloneReturnResourceSummary(state.returnOwnerSummary)
	savedLoopDepth := state.loopDepth
	savedUnsafeDepth := state.unsafeDepth
	savedAllowThrowDepth := state.allowThrowDepth
	savedAllowThrowCall := state.allowThrowCall
	savedAllowCatchDepth := state.allowCatchDepth
	savedAllowCatchCall := state.allowCatchCall
	savedAllowAwaitDepth := state.allowAwaitDepth
	savedAllowAwaitCall := state.allowAwaitCall
	defer func() {
		state.regionVars = savedRegionVars
		state.unknownVars = savedUnknownVars
		state.unknownConflicts = savedUnknownConflicts
		state.reachable = savedReachable
		state.consumedVars = savedConsumedVars
		state.maybeConsumedVars = savedMaybeConsumedVars
		state.ownershipAliases = savedOwnershipAliases
		state.borrowedPtrAliases = savedBorrowedPtrAliases
		state.ownedRegionSliceOwners = savedOwnedRegionSliceOwners
		state.ownedAllocationSlices = savedOwnedAllocationSlices
		state.awaitInvalidatedBorrow = savedAwaitInvalidatedBorrow
		state.consumedResources = savedConsumedResources
		state.resourceVars = savedResourceVars
		state.unknownResources = savedUnknownResources
		state.finalizedResources = savedFinalizedResources
		analysis.restoreSecretTaint(savedSecretTaint)
		state.nextResourceID = savedNextResourceID
		state.returnRegion = savedReturnRegion
		state.returnRegionSet = savedReturnRegionSet
		state.returnRegionSummary = savedReturnRegionSummary
		state.returnOwnerSummary = savedReturnOwnerSummary
		state.loopDepth = savedLoopDepth
		state.unsafeDepth = savedUnsafeDepth
		state.allowThrowDepth = savedAllowThrowDepth
		state.allowThrowCall = savedAllowThrowCall
		state.allowCatchDepth = savedAllowCatchDepth
		state.allowCatchCall = savedAllowCatchCall
		state.allowAwaitDepth = savedAllowAwaitDepth
		state.allowAwaitCall = savedAllowAwaitCall
	}()
	state.loopDepth = 0
	return checkStmts(
		body,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		returnType,
		borrowedParams,
		inoutParams,
		state,
		effects,
		analysis,
	)
}

func copyBoolMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return make(map[string]bool)
	}
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return make(map[string]string)
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyRegionConflictMap(src map[string]regionConflict) map[string]regionConflict {
	if len(src) == 0 {
		return make(map[string]regionConflict)
	}
	dst := make(map[string]regionConflict, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyConsumedVars(src map[string]frontend.Position) map[string]frontend.Position {
	if len(src) == 0 {
		return make(map[string]frontend.Position)
	}
	dst := make(map[string]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyOwnershipJoinConflicts(
	src map[string]ownershipJoinConflict,
) map[string]ownershipJoinConflict {
	if len(src) == 0 {
		return make(map[string]ownershipJoinConflict)
	}
	dst := make(map[string]ownershipJoinConflict, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyConsumedResources(src map[int]frontend.Position) map[int]frontend.Position {
	if len(src) == 0 {
		return make(map[int]frontend.Position)
	}
	dst := make(map[int]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyPositionByIntMap(src map[int]frontend.Position) map[int]frontend.Position {
	if len(src) == 0 {
		return make(map[int]frontend.Position)
	}
	dst := make(map[int]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyPositionByStringMap(
	src map[string]frontend.Position,
) map[string]frontend.Position {
	if len(src) == 0 {
		return make(map[string]frontend.Position)
	}
	dst := make(map[string]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyResourceVars(src map[string]int) map[string]int {
	if len(src) == 0 {
		return make(map[string]int)
	}
	dst := make(map[string]int, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyUnknownResources(src map[int]bool) map[int]bool {
	if len(src) == 0 {
		return make(map[int]bool)
	}
	dst := make(map[int]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyFinalizedResources(
	src map[int]resourceFinalization,
) map[int]resourceFinalization {
	if len(src) == 0 {
		return make(map[int]resourceFinalization)
	}
	dst := make(map[int]resourceFinalization, len(src))
	for k, v := range src {
		dst[k] = copyResourceFinalization(v)
	}
	return dst
}

func copyResourceFinalization(src resourceFinalization) resourceFinalization {
	dst := src
	if len(src.states) > 0 {
		dst.states = make(map[string]frontend.Position, len(src.states))
		for state, pos := range src.states {
			dst.states[state] = pos
		}
	}
	return dst
}

func ownershipJoinConflictPosition(conflict ownershipJoinConflict) frontend.Position {
	switch {
	case conflict.leftConsumed && conflict.rightConsumed:
		return earliestPosition(conflict.leftPos, conflict.rightPos)
	case conflict.leftConsumed:
		return conflict.leftPos
	case conflict.rightConsumed:
		return conflict.rightPos
	default:
		return frontend.Position{}
	}
}

func earliestPosition(a, b frontend.Position) frontend.Position {
	if a.Line == 0 {
		return b
	}
	if b.Line == 0 {
		return a
	}
	if a.Line < b.Line || (a.Line == b.Line && a.Col <= b.Col) {
		return a
	}
	return b
}

func earliestFinalization(a, b resourceFinalization) resourceFinalization {
	if earliestPosition(a.pos, b.pos) == a.pos {
		return a
	}
	return b
}

// ---- checker_declarations.go ----

func validateCapsuleDecls(file *frontend.FileAST) error {
	return semanticsdeclarations.ValidateCapsuleDecls(file)
}

func validateEnumPayloadCycles(
	edges map[string]map[string]frontend.Position,
	enumModules map[string]string,
) error {
	const (
		enumVisitNew = iota
		enumVisitActive
		enumVisitDone
	)
	visitState := map[string]int{}
	var dfs func(string) error
	dfs = func(name string) error {
		visitState[name] = enumVisitActive
		for target, at := range edges[name] {
			if _, ok := enumModules[target]; !ok {
				continue
			}
			switch visitState[target] {
			case enumVisitActive:
				moduleName := enumModules[name]
				if tgt, ok := enumModules[target]; ok {
					moduleName = tgt
				}
				return fmt.Errorf(
					"%s: recursive enum payload '%s'",
					frontend.FormatPos(at),
					displayTypeName(target, moduleName),
				)
			case enumVisitDone:
				continue
			default:
				if err := dfs(target); err != nil {
					return err
				}
			}
		}
		visitState[name] = enumVisitDone
		return nil
	}
	for name := range edges {
		if visitState[name] == enumVisitNew {
			if err := dfs(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func refreshCompositeSlotLayouts(types map[string]*TypeInfo) error {
	if len(types) == 0 {
		return nil
	}
	maxPasses := len(types) + 1
	for pass := 0; pass < maxPasses; pass++ {
		changed := false
		for _, info := range types {
			if info == nil {
				continue
			}
			switch info.Kind {
			case TypeOptional:
				elemInfo, ok := types[info.ElemType]
				if !ok {
					continue
				}
				slotCount := elemInfo.SlotCount + 1
				if info.SlotCount != slotCount {
					info.SlotCount = slotCount
					changed = true
				}
			case TypeStruct:
				if len(info.Fields) == 0 {
					continue
				}
				offset := 0
				fieldMap := make(map[string]FieldInfo, len(info.Fields))
				fields := make([]FieldInfo, len(info.Fields))
				for i, field := range info.Fields {
					slotCount := field.SlotCount
					if fieldInfo, ok := types[field.TypeName]; ok {
						slotCount = fieldInfo.SlotCount
					}
					if slotCount <= 0 {
						slotCount = 1
					}
					field.Offset = offset
					field.SlotCount = slotCount
					fields[i] = field
					fieldMap[field.Name] = field
					offset += slotCount
				}
				if info.SlotCount != offset || !fieldLayoutsEqual(info.Fields, fields) {
					info.SlotCount = offset
					info.Fields = fields
					info.FieldMap = fieldMap
					changed = true
				}
			case TypeEnum:
				maxPayloadSlots := 0
				for i, caseInfo := range info.EnumCases {
					totalPayloadSlots := 0
					for j, payloadType := range caseInfo.PayloadTypes {
						slotCount := 1
						if payloadInfo, ok := types[payloadType]; ok {
							slotCount = payloadInfo.SlotCount
						}
						if slotCount <= 0 {
							slotCount = 1
						}
						if j < len(caseInfo.PayloadSlots) &&
							caseInfo.PayloadSlots[j] != slotCount {
							caseInfo.PayloadSlots[j] = slotCount
							changed = true
						}
						totalPayloadSlots += slotCount
					}
					if caseInfo.SlotCount != totalPayloadSlots {
						caseInfo.SlotCount = totalPayloadSlots
						changed = true
					}
					info.EnumCases[i] = caseInfo
					info.CaseMap[caseInfo.Name] = caseInfo
					if totalPayloadSlots > maxPayloadSlots {
						maxPayloadSlots = totalPayloadSlots
					}
				}
				slotCount := 1 + maxPayloadSlots
				if info.Name == rawFreeResultTypeName {
					slotCount = 6
				}
				if info.SlotCount != slotCount {
					info.SlotCount = slotCount
					changed = true
				}
			}
		}
		if !changed {
			return nil
		}
	}
	return fmt.Errorf("recursive composite type layout is not supported")
}

func structReprOrDefault(repr string) string {
	if repr == "" {
		return frontend.StructReprDefault
	}
	return repr
}

func fieldLayoutsEqual(a, b []FieldInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func collectCapsulePermissionsByModule(
	world *module.World,
) map[string]map[string]struct{} {
	out := map[string]map[string]struct{}{}
	if world == nil {
		return out
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		moduleName := file.Module
		if _, ok := out[moduleName]; !ok {
			out[moduleName] = map[string]struct{}{}
		}
		for _, capsule := range file.Capsules {
			if capsule == nil {
				continue
			}
			for _, entry := range capsule.Entries {
				if granted, ok := capsulePermissionEntry(entry); ok && granted {
					out[moduleName][capsulePermissionFromEntryKey(entry.Key)] = struct{}{}
				}
			}
		}
	}
	return out
}

func capsulePermissionEntry(entry frontend.CapsuleEntryDecl) (bool, bool) {
	switch entry.Key {
	case "permissions.io", "permissions.mem":
		b, ok := entry.Value.(*frontend.BoolLitExpr)
		if !ok {
			return false, true
		}
		return b.Value, true
	default:
		return false, false
	}
}

func capsulePermissionFromEntryKey(key string) string {
	switch key {
	case "permissions.io":
		return "capsule.io"
	case "permissions.mem":
		return "capsule.mem"
	default:
		return ""
	}
}

func isCapsuleMetadataLiteral(expr frontend.Expr) bool {
	return semanticsdeclarations.IsCapsuleMetadataLiteral(expr)
}

func isCapsuleMetadataKey(key string) bool {
	return semanticsdeclarations.IsCapsuleMetadataKey(key)
}

func isCapsuleKeySegment(seg string) bool {
	return semanticsdeclarations.IsCapsuleKeySegment(seg)
}

func stmtListEndsWithReturn(stmts []frontend.Stmt) bool {
	return semanticsstatements.ListEndsWithReturn(stmts)
}

func injectActorStateLocals(
	fields map[string]ActorStateField,
	locals map[string]LocalInfo,
	scopes *scopeInfo,
) error {
	for name, field := range fields {
		if _, exists := locals[name]; exists {
			return fmt.Errorf("duplicate local '%s'", name)
		}
		locals[name] = LocalInfo{
			Base:                -1,
			SlotCount:           field.Slots,
			TypeName:            field.TypeName,
			Mutable:             field.Mutable,
			Const:               field.Const,
			ActorField:          true,
			ActorFieldSlot:      field.Slot,
			ActorFieldInit:      field.Init,
			ActorFieldInitSlots: append([]int32(nil), field.InitSlots...),
		}
		if scopes != nil && scopes.localScopes != nil {
			scopes.localScopes[name] = regionNone
		}
	}
	return nil
}

func normalizeExtensionMethodNames(world *module.World) error {
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for _, fn := range file.Funcs {
			if fn.ExtensionOf == "" {
				continue
			}
			targetRef := frontend.TypeRef{
				At:   fn.Pos,
				Kind: frontend.TypeRefNamed,
				Name: fn.ExtensionOf,
			}
			resolvedTarget, err := resolveTypeName(&targetRef, file.Module, imports)
			if err != nil {
				return err
			}
			methodName := extensionMethodNamePart(fn.Name)
			if methodName == "" {
				return fmt.Errorf(
					"%s: invalid extension method name '%s'",
					frontend.FormatPos(fn.Pos),
					fn.Name,
				)
			}
			fn.ExtensionOf = resolvedTarget
			fn.Name = resolvedTarget + "." + methodName
		}
	}
	return nil
}

func extensionMethodNamePart(name string) string {
	if idx := strings.LastIndex(name, "."); idx >= 0 && idx+1 < len(name) {
		return name[idx+1:]
	}
	return name
}

func checkedFuncFullName(module string, fn *frontend.FuncDecl) string {
	return semanticsworld.CheckedFuncFullName(module, fn)
}

type semanticInterfaceContractSet struct {
	hasBlock           bool
	releaseABI         string
	releaseDescriptors []releasecontract.ReleaseDescriptorV1
	functions          map[string]semanticsmodel.FunctionContractV1
}

func decodeSemanticInterfaceContracts(
	world *module.World,
) (map[string]semanticInterfaceContractSet, error) {
	out := map[string]semanticInterfaceContractSet{}
	if world == nil {
		return out, nil
	}
	for _, file := range world.Files {
		if file == nil || !world.InterfaceModules[file.Module] {
			continue
		}
		report, err := t4iface.DecodeInterfaceContractBlock(file.Src)
		if err != nil {
			if errors.Is(err, t4iface.ErrContractBlockMissing) {
				return nil, fmt.Errorf(
					("%s: missing function-contract block with matching v4 " +
						"release ABI; regenerate the .t4i interface"),
					file.Path,
				)
			}
			return nil, fmt.Errorf("%s: %w", file.Path, err)
		}
		if err := t4iface.ValidateInterfaceContractBlock(report, file.Module); err != nil {
			return nil, fmt.Errorf("%s: %w", file.Path, err)
		}
		set := semanticInterfaceContractSet{
			hasBlock:   true,
			releaseABI: report.ReleaseABI,
			functions: make(
				map[string]semanticsmodel.FunctionContractV1,
				len(report.Functions),
			),
		}
		if report.ReleaseDescriptorPool != nil {
			set.releaseDescriptors = append(
				[]releasecontract.ReleaseDescriptorV1(nil),
				report.ReleaseDescriptorPool.Descriptors...,
			)
		}
		for _, fn := range report.Functions {
			set.functions[fn.Name] = fn.Contract
		}
		out[file.Module] = set
	}
	return out, nil
}

func applySemanticInterfaceContractOrLegacyPolicy(
	fn *frontend.FuncDecl,
	fullName string,
	sig FuncSig,
	set semanticInterfaceContractSet,
) (FuncSig, error) {
	var empty FuncSig
	if fn != nil && fn.Synthetic {
		return sig, nil
	}
	if set.hasBlock {
		contract, ok := set.functions[fullName]
		if !ok {
			if base, found := semanticInterfaceGenericBaseContract(
				fullName,
				set,
			); found {
				return applySemanticInterfaceGenericReleaseContract(sig, base), nil
			}
			return empty, fmt.Errorf(
				"interface function %q missing function-contract block entry",
				fullName,
			)
		}
		applied, err := semanticsmodel.ApplyFunctionContractV1ToFuncSig(
			fullName,
			sig,
			contract,
		)
		if err != nil {
			return empty, fmt.Errorf(
				"interface function %q contract: %w",
				fullName,
				err,
			)
		}
		return applied, nil
	}
	return empty, fmt.Errorf(
		"interface function %q has no matching v4 function contract",
		fullName,
	)
}

func semanticInterfaceContractExists(
	set semanticInterfaceContractSet,
	fullName string,
) bool {
	if !set.hasBlock {
		return false
	}
	_, ok := set.functions[fullName]
	return ok
}

func semanticInterfaceGenericBaseContract(
	fullName string,
	set semanticInterfaceContractSet,
) (semanticsmodel.FunctionContractV1, bool) {
	idx := strings.Index(fullName, "__T_")
	if idx <= 0 {
		return semanticsmodel.FunctionContractV1{}, false
	}
	base := fullName[:idx]
	contract, ok := set.functions[base]
	return contract, ok && contract.Generic
}

func applySemanticInterfaceGenericReleaseContract(
	sig FuncSig,
	contract semanticsmodel.FunctionContractV1,
) FuncSig {
	sig.ReleaseContractLocal = false
	sig.ReleaseLifecycleUnsupported = contract.ReleaseLifecycleUnsupported
	sig.ParamReleaseDescriptors = make(
		[]*releasecontract.ReleaseDescriptorRefV1,
		len(sig.ParamTypes),
	)
	for index := range sig.ParamReleaseDescriptors {
		if index >= len(contract.Params) {
			break
		}
		param := contract.Params[index]
		if !ownedAllocationValueTypeV1(sig.ParamTypes[index], true) ||
			param.Type != sig.ParamTypes[index] ||
			semanticNormalizeOwnership(param.Ownership) != "consume" ||
			semanticNormalizeOwnership(
				semanticStringAt(sig.ParamOwnership, index),
			) != "consume" {
			continue
		}
		ref := param.ReleaseDescriptor
		if ref != nil && ref.Kind == releasecontract.DescriptorRefConcrete {
			sig.ParamReleaseDescriptors[index] = cloneSemanticReleaseRef(ref)
		}
	}
	if ownedAllocationValueTypeV1(sig.ReturnType, true) &&
		contract.Result.Type == sig.ReturnType &&
		semanticNormalizeOwnership(contract.Result.Ownership) != "borrow" &&
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" {
		ref := contract.Result.ReleaseDescriptor
		if ref != nil &&
			ref.Kind == releasecontract.DescriptorRefConcrete {
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(ref)
		}
	}
	return sig
}

func relocateSemanticInterfaceContractSymbols(
	world *module.World,
	funcs map[string]FuncSig,
	contracts map[string]semanticInterfaceContractSet,
) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil || !world.InterfaceModules[file.Module] {
			continue
		}
		set := contracts[file.Module]
		if !set.hasBlock {
			continue
		}
		relocations := semanticInterfaceSyntheticRelocations(file.Module, funcs, set)
		if len(relocations) > 0 {
			for _, replacement := range relocations {
				sig := funcs[replacement]
				sig.Public = true
				funcs[replacement] = sig
			}
			for name, sig := range funcs {
				if !symbolBelongsToModule(name, file.Module) {
					continue
				}
				if relocateFuncSigCallableSymbols(&sig, relocations) {
					funcs[name] = sig
				}
			}
		}
		for _, sig := range funcs {
			markFuncSigSyntheticCallableTargetsPublic(sig, funcs, file.Module)
		}
	}
	return nil
}

func semanticInterfaceSyntheticRelocations(
	moduleName string,
	funcs map[string]FuncSig,
	set semanticInterfaceContractSet,
) map[string]string {
	out := map[string]string{}
	if len(set.functions) == 0 {
		return out
	}
	for sourceName, contract := range set.functions {
		if !semanticInterfaceSyntheticFunctionName(moduleName, sourceName) {
			continue
		}
		if _, ok := funcs[sourceName]; ok {
			continue
		}
		actualName, ok := findSemanticInterfaceSyntheticMatch(
			moduleName,
			funcs,
			set,
			sourceName,
			contract,
		)
		if ok {
			out[sourceName] = actualName
		}
	}
	return out
}

func findSemanticInterfaceSyntheticMatch(
	moduleName string,
	funcs map[string]FuncSig,
	set semanticInterfaceContractSet,
	sourceName string,
	contract semanticsmodel.FunctionContractV1,
) (string, bool) {
	matches := []string(nil)
	for name, sig := range funcs {
		if name == sourceName ||
			!semanticInterfaceSyntheticFunctionName(moduleName, name) {
			continue
		}
		if _, hasContract := set.functions[name]; hasContract {
			continue
		}
		if semanticInterfaceFuncSigMatchesContractShape(sig, contract) {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return "", false
	}
	return matches[0], true
}

func semanticInterfaceSyntheticFunctionName(moduleName, name string) bool {
	prefix := "__closure_"
	if moduleName != "" {
		prefix = moduleName + "." + prefix
	}
	return strings.HasPrefix(name, prefix)
}

func semanticInterfaceFuncSigMatchesContractShape(
	sig FuncSig,
	contract semanticsmodel.FunctionContractV1,
) bool {
	if sig.Generic != contract.Generic ||
		sig.GenericArity != contract.GenericArity ||
		sig.ReturnType != contract.Result.Type ||
		semanticNormalizeOwnership(sig.ReturnOwnership) !=
			semanticNormalizeOwnership(contract.Result.Ownership) ||
		sig.Async != contract.Async ||
		!stringSlicesEqual(
			semanticSortedEffectsCopy(sig.Effects),
			semanticSortedEffectsCopy(contract.Effects),
		) {
		return false
	}
	throwsType := ""
	if contract.Throws != nil {
		throwsType = contract.Throws.Type
	}
	if sig.ThrowsType != throwsType ||
		len(sig.ParamTypes) == 0 && len(contract.Params) > 0 ||
		len(sig.ParamTypes) > len(contract.Params) {
		return false
	}
	for i := range sig.ParamTypes {
		param := contract.Params[i]
		if semanticStringAt(sig.ParamNames, i) != param.Name ||
			sig.ParamTypes[i] != param.Type ||
			semanticNormalizeOwnership(semanticStringAt(sig.ParamOwnership, i)) !=
				semanticNormalizeOwnership(param.Ownership) {
			return false
		}
	}
	return true
}

func semanticNormalizeOwnership(ownership string) string {
	if ownership == "owned" {
		return ""
	}
	return ownership
}

func semanticSortedEffectsCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func semanticStringAt(in []string, i int) string {
	if i < 0 || i >= len(in) {
		return ""
	}
	return in[i]
}

func relocateFuncSigCallableSymbols(sig *FuncSig, relocations map[string]string) bool {
	if sig == nil {
		return false
	}
	changed := false
	if replacement := relocations[sig.ReturnFunctionSymbol]; replacement != "" {
		sig.ReturnFunctionSymbol = replacement
		changed = true
	}
	if relocateFunctionFieldInfoMap(sig.ReturnFunctionFields, relocations) {
		changed = true
	}
	if relocateFunctionFieldInfoMap(sig.ReturnEnumPayloadFunctions, relocations) {
		changed = true
	}
	if relocateFunctionFieldInfoMap(sig.ReturnEnumPayloadFields, relocations) {
		changed = true
	}
	return changed
}

func relocateFunctionFieldInfoMap(
	fields map[string]FunctionFieldInfo,
	relocations map[string]string,
) bool {
	changed := false
	for key, field := range fields {
		if replacement := relocations[field.FunctionValue]; replacement != "" {
			field.FunctionValue = replacement
			fields[key] = field
			changed = true
		}
	}
	return changed
}

func markFuncSigSyntheticCallableTargetsPublic(
	sig FuncSig,
	funcs map[string]FuncSig,
	moduleName string,
) {
	markSyntheticCallableTargetPublic(sig.ReturnFunctionSymbol, funcs, moduleName)
	markFunctionFieldMapSyntheticTargetsPublic(
		sig.ReturnFunctionFields,
		funcs,
		moduleName,
	)
	markFunctionFieldMapSyntheticTargetsPublic(
		sig.ReturnEnumPayloadFunctions,
		funcs,
		moduleName,
	)
	markFunctionFieldMapSyntheticTargetsPublic(
		sig.ReturnEnumPayloadFields,
		funcs,
		moduleName,
	)
}

func markFunctionFieldMapSyntheticTargetsPublic(
	fields map[string]FunctionFieldInfo,
	funcs map[string]FuncSig,
	moduleName string,
) {
	for _, field := range fields {
		markSyntheticCallableTargetPublic(field.FunctionValue, funcs, moduleName)
	}
}

func markSyntheticCallableTargetPublic(
	name string,
	funcs map[string]FuncSig,
	moduleName string,
) {
	if !semanticInterfaceSyntheticFunctionName(moduleName, name) {
		return
	}
	sig, ok := funcs[name]
	if !ok {
		return
	}
	sig.Public = true
	funcs[name] = sig
}

func markPublicSyntheticCallableTargets(
	world *module.World,
	funcs map[string]FuncSig,
) {
	if world == nil || len(funcs) == 0 {
		return
	}
	for iteration := 0; iteration < len(funcs); iteration++ {
		before := 0
		for _, sig := range funcs {
			if sig.Public {
				before++
			}
		}
		for _, file := range world.Files {
			if file == nil {
				continue
			}
			for _, sig := range funcs {
				if sig.Public {
					markFuncSigSyntheticCallableTargetsPublic(
						sig,
						funcs,
						file.Module,
					)
				}
			}
		}
		after := 0
		for _, sig := range funcs {
			if sig.Public {
				after++
			}
		}
		if after == before {
			return
		}
	}
}

type semanticInterproceduralFunction struct {
	fn              *frontend.FuncDecl
	module          string
	interfaceModule bool
	imports         map[string]string
	globals         map[string]GlobalInfo
}

type semanticCallSnapshotV1 struct {
	name      string
	args      []frontend.Expr
	argLabels []string
}

func captureSemanticCallSnapshotsV1(
	stmts []frontend.Stmt,
) map[*frontend.CallExpr]semanticCallSnapshotV1 {
	out := make(map[*frontend.CallExpr]semanticCallSnapshotV1)
	visited := make(map[uintptr]struct{})
	var walk func(reflect.Value)
	walk = func(value reflect.Value) {
		if !value.IsValid() {
			return
		}
		switch value.Kind() {
		case reflect.Interface:
			if !value.IsNil() {
				walk(value.Elem())
			}
		case reflect.Pointer:
			if value.IsNil() {
				return
			}
			pointer := value.Pointer()
			if _, ok := visited[pointer]; ok {
				return
			}
			visited[pointer] = struct{}{}
			if value.Type() == reflect.TypeOf((*frontend.CallExpr)(nil)) {
				call := value.Interface().(*frontend.CallExpr)
				out[call] = semanticCallSnapshotV1{
					name:      call.Name,
					args:      append([]frontend.Expr(nil), call.Args...),
					argLabels: append([]string(nil), call.ArgLabels...),
				}
			}
			walk(value.Elem())
		case reflect.Struct:
			for index := 0; index < value.NumField(); index++ {
				field := value.Field(index)
				if field.CanInterface() {
					walk(field)
				}
			}
		case reflect.Slice, reflect.Array:
			for index := 0; index < value.Len(); index++ {
				walk(value.Index(index))
			}
		}
	}
	walk(reflect.ValueOf(stmts))
	return out
}

func restoreSemanticCallSnapshotsV1(
	snapshots map[*frontend.CallExpr]semanticCallSnapshotV1,
) {
	for call, snapshot := range snapshots {
		call.Name = snapshot.name
		call.Args = append([]frontend.Expr(nil), snapshot.args...)
		call.ArgLabels = append([]string(nil), snapshot.argLabels...)
	}
}

func seedOwnedAllocationSliceReturnGreatestFixedPoint(
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	contexts map[string]semanticInterproceduralFunction,
	canonical bool,
) error {
	aggregateRoots := map[string]*releasecontract.ReleaseDescriptorRefV1{}
	if canonical {
		var err error
		aggregateRoots, _, err = deriveSemanticAggregateDescriptorsV1(types, true)
		if err != nil {
			return fmt.Errorf("seed aggregate return descriptors: %w", err)
		}
	}
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		context := contexts[name]
		if context.interfaceModule || context.fn == nil ||
			len(context.fn.Body) == 0 {
			continue
		}
		sig, ok := funcs[name]
		if !ok || !sig.ReleaseContractLocal ||
			semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
			sig.ReturnReleaseDescriptor != nil {
			continue
		}
		descriptorType := sig.ReturnType
		if !ownedAllocationSliceType(descriptorType) {
			if canonical {
				if _, supported := OwnedReleaseSumLeavesV2(descriptorType, types); !supported ||
					aggregateRoots[descriptorType] == nil {
					continue
				}
				sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(
					aggregateRoots[descriptorType],
				)
				funcs[name] = sig
				continue
			}
			// The canonical lane gives an aggregate return its composite
			// descriptor; the single-field escape descriptor is the default
			// lane's.
			fieldType, escapes := aggregateEscapeReturnFieldTypeV1(
				context.fn,
				sig,
				funcs,
				types,
				context.module,
				context.imports,
			)
			if !escapes {
				continue
			}
			descriptorType = fieldType
		}
		derived, err := deriveSemanticOwnedAllocationSliceDescriptor(
			descriptorType,
		)
		if err != nil {
			return fmt.Errorf(
				"seed owned allocation return for %s: %w",
				name,
				err,
			)
		}
		sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
		funcs[name] = sig
	}
	return nil
}

// seedAggregateConsumeSinkParamFixedPointV1 gives a `consume` aggregate
// parameter the release descriptor that makes its allocation releasable, and
// lifts the signature quarantine off the frame in the same breath.
//
// Both halves are one decision on purpose. The quarantine is seeded on the
// signature alone, before any body is read, and the descriptor is what PLIR
// reads to mint the binding the frame's exits retire. A frame cleared without
// a descriptor would reach lowering with an empty owner list and leak; a
// descriptor without the clearance would advertise a claim on a function the
// build refuses. Deciding both here, from one call to the proof, keeps them
// from ever disagreeing.
//
// The marker is cleared under both names the quarantine seeder wrote it to --
// the qualified one and the bare one -- because a caller may resolve either.
func seedAggregateConsumeSinkParamFixedPointV1(
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	contexts map[string]semanticInterproceduralFunction,
	canonical bool,
) error {
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		context := contexts[name]
		if context.interfaceModule || context.fn == nil ||
			len(context.fn.Body) == 0 {
			continue
		}
		sig, ok := funcs[name]
		if canonical || !ok || !sig.ReleaseContractLocal {
			continue
		}
		index, fieldType, sinks := aggregateConsumeSinkFieldTypeV1(
			context.fn,
			sig,
			funcs,
			types,
			context.module,
			context.imports,
		)
		if !sinks || index >= len(sig.ParamTypes) ||
			semanticReleaseRefAt(sig.ParamReleaseDescriptors, index) != nil {
			continue
		}
		derived, err := deriveSemanticOwnedAllocationSliceDescriptor(fieldType)
		if err != nil {
			return fmt.Errorf(
				"seed aggregate consume sink for %s: %w",
				name,
				err,
			)
		}
		for _, alias := range []string{name, context.fn.Name} {
			aliased, found := funcs[alias]
			if !found || aliased.ReturnType != sig.ReturnType ||
				len(aliased.ParamTypes) != len(sig.ParamTypes) {
				continue
			}
			roots := cloneSemanticReleaseRefs(
				aliased.ParamReleaseDescriptors,
				len(aliased.ParamTypes),
			)
			roots[index] = cloneSemanticReleaseRef(derived.Root)
			aliased.ParamReleaseDescriptors = roots
			if aliased.ReleaseLifecycleUnsupported ==
				ReleaseLifecycleUnsupportedAggregateTransferV1 {
				aliased.ReleaseLifecycleUnsupported = ""
			}
			funcs[alias] = aliased
		}
	}
	return nil
}

// semanticReleaseRefAt reads one release root out of a parameter list that may
// be shorter than the signature it belongs to.
func semanticReleaseRefAt(
	refs []*releasecontract.ReleaseDescriptorRefV1,
	index int,
) *releasecontract.ReleaseDescriptorRefV1 {
	if index < 0 || index >= len(refs) {
		return nil
	}
	return refs[index]
}

func buildSemanticInterproceduralPlan(
	world *module.World,
	analysisFiles []*frontend.FileAST,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globalsByModule map[string]map[string]GlobalInfo,
	cachedFunctions map[string]CheckedFunc,
	contractDigests *semanticsmodel.FunctionContractDigestMemo,
) (semanticsflow.InterproceduralResult, map[string]semanticInterproceduralFunction, error) {
	contexts := make(map[string]semanticInterproceduralFunction)
	nodes := make([]semanticsflow.InterproceduralNode, 0, len(funcs))
	seen := map[string]bool{}
	closureScheduleAfter := map[string][]string{}
	analysisOrder := map[string]int{}
	for _, file := range analysisFiles {
		if file == nil {
			continue
		}
		moduleName := file.Module
		imports, err := collectImportAliases(file)
		if err != nil {
			return semanticsflow.InterproceduralResult{}, nil, err
		}
		interfaceModule := world != nil && world.InterfaceModules[moduleName]
		globals := globalsByModule[moduleName]
		for _, fn := range file.Funcs {
			fullName := checkedFuncFullName(moduleName, fn)
			if _, cached := cachedFunctions[fullName]; cached {
				continue
			}
			sig, ok := funcs[fullName]
			if !ok {
				continue
			}
			if sig.Generic || len(fn.TypeParams) > 0 {
				continue
			}
			directCalls, err := collectSemanticInterproceduralDirectCalls(
				fn.Body,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				fullName,
				closureScheduleAfter,
			)
			if err != nil {
				return semanticsflow.InterproceduralResult{}, nil, err
			}
			bodyKind := semanticsflow.InterproceduralBodySource
			if interfaceModule {
				bodyKind = semanticsflow.InterproceduralBodyInterface
			}
			contexts[fullName] = semanticInterproceduralFunction{
				fn:              fn,
				module:          moduleName,
				interfaceModule: interfaceModule,
				imports:         imports,
				globals:         globals,
			}
			analysisOrder[fullName] = len(analysisOrder)
			nodes = append(nodes, semanticsflow.InterproceduralNode{
				Name:     fullName,
				BodyKind: bodyKind,
				ExplicitContract: semanticFuncSigHasExplicitInterproceduralContract(
					sig,
				) ||
					!interfaceModule,
				Signature:   sig,
				DirectCalls: directCalls,
				ScheduleAfter: sortedUniqueSemanticStrings(
					closureScheduleAfter[fullName],
				),
				NeedsReturnRegion: sig.ReturnOwnership == "borrow" ||
					typeMayContainRegion(sig.ReturnType, types),
				NeedsReturnResource: typeContainsResourceHandle(sig.ReturnType, types),
				NeedsThrowResource:  typeContainsResourceHandle(sig.ThrowsType, types),
			})
			seen[fullName] = true
		}
	}
	names := make([]string, 0, len(funcs))
	for name := range funcs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if seen[name] {
			continue
		}
		sig := funcs[name]
		if sig.Generic {
			continue
		}
		nodes = append(nodes, semanticsflow.InterproceduralNode{
			Name:             name,
			BodyKind:         semanticsflow.InterproceduralBodyExternal,
			ExplicitContract: true,
			Signature:        sig,
		})
	}
	result, err := semanticsflow.ComputeInterproceduralFixedPoint(
		nodes,
		semanticsflow.InterproceduralOptions{
			MaxSCCIterations: semanticsflow.MaxInterproceduralSCCIterations,
			ContractDigests:  contractDigests,
		},
	)
	if err != nil {
		return semanticsflow.InterproceduralResult{}, nil, err
	}
	result.SCCs = reorderSemanticInterproceduralSCCMembers(result.SCCs, analysisOrder)
	return result, contexts, nil
}

func semanticFuncSigHasExplicitInterproceduralContract(sig FuncSig) bool {
	return sig.ReleaseLifecycleUnsupported != "" ||
		sig.ReturnRegionParam != regionNone ||
		len(sig.ReturnRegionSummary) > 0 ||
		len(sig.ReturnOwnerSummary) > 0 ||
		sig.ReturnResourceParam != regionNone ||
		sig.ReturnResourcePath != "" ||
		len(sig.ReturnResourceSummary) > 0 ||
		len(sig.ThrowResourceSummary) > 0 ||
		sig.ReturnFunctionSymbol != "" ||
		sig.ReturnFunctionParamName != "" ||
		len(sig.ReturnFunctionCaptures) > 0 ||
		sig.ReturnFunctionTouchesMutableGlobals ||
		sig.ReturnFunctionEscapeKind != "" ||
		sig.ReturnFunctionHandleValue ||
		len(sig.ReturnFunctionFields) > 0 ||
		len(sig.ReturnEnumPayloadFunctions) > 0 ||
		len(sig.ReturnEnumPayloadFields) > 0 ||
		sig.TouchesMutableGlobals
}

func semanticInterproceduralDigestVector(
	names []string,
	funcs map[string]FuncSig,
	digests *semanticsmodel.FunctionContractDigestMemo,
) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, name := range names {
		sig, ok := funcs[name]
		if !ok {
			continue
		}
		digest, err := digests.Digest(
			name,
			semanticInterproceduralDigestSig(sig),
		)
		if err != nil {
			return nil, err
		}
		out = append(out, digest)
	}
	return out, nil
}

func semanticInterproceduralSideDigest(
	returnSecretTaint map[string]bool,
	paramSecretTaint map[string]map[string]bool,
) string {
	var b strings.Builder
	returnNames := make([]string, 0, len(returnSecretTaint))
	for name := range returnSecretTaint {
		returnNames = append(returnNames, name)
	}
	sort.Strings(returnNames)
	for _, name := range returnNames {
		b.WriteString("return:")
		b.WriteString(name)
		if returnSecretTaint[name] {
			b.WriteString("=1\n")
		} else {
			b.WriteString("=0\n")
		}
	}
	paramNames := make([]string, 0, len(paramSecretTaint))
	for name := range paramSecretTaint {
		paramNames = append(paramNames, name)
	}
	sort.Strings(paramNames)
	for _, name := range paramNames {
		params := paramSecretTaint[name]
		paramKeys := make([]string, 0, len(params))
		for param := range params {
			paramKeys = append(paramKeys, param)
		}
		sort.Strings(paramKeys)
		for _, param := range paramKeys {
			b.WriteString("param:")
			b.WriteString(name)
			b.WriteString(":")
			b.WriteString(param)
			if params[param] {
				b.WriteString("=1\n")
			} else {
				b.WriteString("=0\n")
			}
		}
	}
	return b.String()
}

func reorderSemanticInterproceduralSCCMembers(
	sccs [][]string,
	analysisOrder map[string]int,
) [][]string {
	out := make([][]string, len(sccs))
	for i, scc := range sccs {
		out[i] = append([]string(nil), scc...)
		sort.SliceStable(out[i], func(a, b int) bool {
			leftOrder, leftOK := analysisOrder[out[i][a]]
			rightOrder, rightOK := analysisOrder[out[i][b]]
			if leftOK && rightOK && leftOrder != rightOrder {
				return leftOrder < rightOrder
			}
			if leftOK != rightOK {
				return leftOK
			}
			return out[i][a] < out[i][b]
		})
	}
	return out
}

func semanticInterproceduralDigestSig(sig FuncSig) FuncSig {
	out := semanticsmodel.CloneFuncSig(sig)
	paramCount := len(out.ParamTypes)
	out.ParamNames = padStringContractVector(out.ParamNames, paramCount)
	out.ParamOwnership = padStringContractVector(out.ParamOwnership, paramCount)
	out.ParamFunctionTypes = padBoolContractVector(out.ParamFunctionTypes, paramCount)
	out.ParamFunctionParams = padStringSliceContractVector(
		out.ParamFunctionParams,
		paramCount,
	)
	out.ParamFunctionOwnership = padStringSliceContractVector(
		out.ParamFunctionOwnership,
		paramCount,
	)
	out.ParamFunctionReturns = padStringContractVector(
		out.ParamFunctionReturns,
		paramCount,
	)
	out.ParamFunctionReturnOwnership = padStringContractVector(
		out.ParamFunctionReturnOwnership,
		paramCount,
	)
	out.ParamFunctionThrows = padStringContractVector(
		out.ParamFunctionThrows,
		paramCount,
	)
	out.ParamFunctionEffects = padStringSliceContractVector(
		out.ParamFunctionEffects,
		paramCount,
	)
	return out
}

func padStringContractVector(in []string, n int) []string {
	if len(in) == 0 || len(in) == n {
		return in
	}
	if len(in) > n {
		return append([]string(nil), in[:n]...)
	}
	out := make([]string, n)
	copy(out, in)
	return out
}

func padBoolContractVector(in []bool, n int) []bool {
	if len(in) == 0 || len(in) == n {
		return in
	}
	if len(in) > n {
		return append([]bool(nil), in[:n]...)
	}
	out := make([]bool, n)
	copy(out, in)
	return out
}

func padStringSliceContractVector(in [][]string, n int) [][]string {
	if len(in) == 0 || len(in) == n {
		return in
	}
	if len(in) > n {
		out := make([][]string, n)
		for i := range out {
			out[i] = append([]string(nil), in[i]...)
		}
		return out
	}
	out := make([][]string, n)
	for i := range in {
		out[i] = append([]string(nil), in[i]...)
	}
	return out
}

func sortedUniqueSemanticStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	n := 0
	for _, value := range out {
		if value == "" {
			continue
		}
		if n > 0 && out[n-1] == value {
			continue
		}
		out[n] = value
		n++
	}
	return out[:n]
}

func collectSemanticInterproceduralDirectCalls(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) ([]string, error) {
	calls := map[string]struct{}{}
	for _, stmt := range stmts {
		if err := collectSemanticInterproceduralCallsFromStmt(
			stmt,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err != nil {
			return nil, err
		}
	}
	out := make([]string, 0, len(calls))
	for name := range calls {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

func collectSemanticInterproceduralCallsFromStmt(
	stmt frontend.Stmt,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) error {
	switch s := stmt.(type) {
	case *frontend.PrintStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ReturnStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ThrowStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.DeferStmt:
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.LetStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.AssignStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Target,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromExpr(
			s.CompoundValue,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IfStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Cond,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromStmts(
			s.Then,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Else,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IfLetStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Pattern,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromStmts(
			s.Then,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Else,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.WhileStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Cond,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ForRangeStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Start,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.End,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Iterable,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.MatchStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		for _, matchCase := range s.Cases {
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Pattern,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Guard,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromStmts(
				matchCase.Body,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.FreeStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.DropStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.UnsafeStmt:
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IslandStmt:
		if err := collectSemanticInterproceduralCallsFromExpr(
			s.Size,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromStmts(
			s.Body,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ExprStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Expr,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.ExpectStmt:
		return collectSemanticInterproceduralCallsFromExpr(
			s.Cond,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	}
	return nil
}

func collectSemanticInterproceduralCallsFromStmts(
	stmts []frontend.Stmt,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) error {
	for _, stmt := range stmts {
		if err := collectSemanticInterproceduralCallsFromStmt(
			stmt,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err != nil {
			return err
		}
	}
	return nil
}

func collectSemanticInterproceduralCallsFromExpr(
	expr frontend.Expr,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
	ownerName string,
	closureScheduleAfter map[string][]string,
) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.BinaryExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Left,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromExpr(
			e.Right,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.UnaryExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.X,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.TryExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.X,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.AwaitExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.X,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.CallExpr:
		if global, ok := globals[e.Name]; ok && global.FunctionTypeValue && global.FunctionValue != "" {
			calls[global.FunctionValue] = struct{}{}
		}
		_, _, enumConstructor, err := resolveEnumCaseConstructorCall(
			e,
			types,
			moduleName,
			imports,
		)
		if err != nil {
			return err
		}
		resolved := ""
		var callSig FuncSig
		hasCallSig := false
		if !enumConstructor {
			resolved, err = resolveKnownCallName(e.Name, funcs, moduleName, imports, e.At)
			if err != nil {
				return err
			}
			callSig, hasCallSig = funcs[resolved]
			if hasCallSig {
				calls[resolved] = struct{}{}
			}
			collectSemanticInterproceduralBuiltinTarget(
				resolved,
				e,
				calls,
				funcs,
				moduleName,
				imports,
			)
		}
		for i, arg := range e.Args {
			if hasCallSig &&
				i < len(callSig.ParamFunctionTypes) &&
				callSig.ParamFunctionTypes[i] {
				collectSemanticInterproceduralCallableTarget(
					arg,
					calls,
					funcs,
					globals,
					moduleName,
					imports,
				)
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				arg,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		target := closureFunctionValueName(e, funcs, moduleName)
		if target != "" && target != ownerName {
			if _, ok := funcs[target]; ok {
				closureScheduleAfter[target] = append(closureScheduleAfter[target], ownerName)
				closureScheduleAfter[ownerName] = append(closureScheduleAfter[ownerName], target)
			}
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := collectSemanticInterproceduralCallsFromExpr(
				field.Value,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.FieldAccessExpr:
		return collectSemanticInterproceduralCallsFromExpr(
			e.Base,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.IndexExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Base,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		return collectSemanticInterproceduralCallsFromExpr(
			e.Index,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		)
	case *frontend.MatchExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Value,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		for _, matchCase := range e.Cases {
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Pattern,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Guard,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				matchCase.Value,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	case *frontend.CatchExpr:
		if err := collectSemanticInterproceduralCallsFromExpr(
			e.Call,
			calls,
			funcs,
			types,
			globals,
			moduleName,
			imports,
			ownerName,
			closureScheduleAfter,
		); err !=
			nil {
			return err
		}
		for _, catchCase := range e.Cases {
			if err := collectSemanticInterproceduralCallsFromExpr(
				catchCase.Pattern,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				catchCase.Guard,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
			if err := collectSemanticInterproceduralCallsFromExpr(
				catchCase.Value,
				calls,
				funcs,
				types,
				globals,
				moduleName,
				imports,
				ownerName,
				closureScheduleAfter,
			); err !=
				nil {
				return err
			}
		}
	}
	return nil
}

func collectSemanticInterproceduralBuiltinTarget(
	resolved string,
	call *frontend.CallExpr,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	moduleName string,
	imports map[string]string,
) {
	if call == nil {
		return
	}
	targetArg := -1
	switch resolved {
	case "core.spawn", "core.task_spawn_i32", "core.task_spawn_i32_typed":
		targetArg = 0
	case "core.task_spawn_group_i32", "core.task_spawn_group_i32_typed":
		targetArg = 1
	}
	if targetArg < 0 || targetArg >= len(call.Args) {
		return
	}
	lit, ok := call.Args[targetArg].(*frontend.StringLitExpr)
	if !ok || len(lit.Value) == 0 {
		return
	}
	target, err := resolveKnownCallName(
		string(lit.Value),
		funcs,
		moduleName,
		imports,
		call.At,
	)
	if err != nil {
		return
	}
	if sig, ok := funcs[target]; ok && !sig.Generic {
		calls[target] = struct{}{}
	}
}

func collectSemanticInterproceduralCallableTarget(
	expr frontend.Expr,
	calls map[string]struct{},
	funcs map[string]FuncSig,
	globals map[string]GlobalInfo,
	moduleName string,
	imports map[string]string,
) {
	switch v := expr.(type) {
	case *frontend.ClosureExpr:
		target := closureFunctionValueName(v, funcs, moduleName)
		if target != "" {
			if _, ok := funcs[target]; ok {
				calls[target] = struct{}{}
			}
		}
	case *frontend.IdentExpr:
		if global, ok := globals[v.Name]; ok && global.FunctionValue != "" {
			calls[global.FunctionValue] = struct{}{}
			return
		}
		resolved, err := resolveCheckedCallName(v.Name, funcs, moduleName, imports, v.At)
		if err != nil {
			return
		}
		if sig, ok := funcs[resolved]; ok && !sig.Generic {
			calls[resolved] = struct{}{}
		}
	case *frontend.FieldAccessExpr:
		if global, _, ok, err := resolveFunctionTypedGlobalFieldAccess(v, globals, funcs); err == nil &&
			ok &&
			global.FunctionValue != "" {
			calls[global.FunctionValue] = struct{}{}
			return
		}
		if target, ok := resolveImportedFunctionFieldAccess(v, funcs, moduleName, imports); ok {
			calls[target] = struct{}{}
		}
	}
}

func validateFunctionParamNames(fn *frontend.FuncDecl) error {
	seen := make(map[string]struct{}, len(fn.Params))
	for _, param := range fn.Params {
		if param.Name == "" {
			return fmt.Errorf(
				"%s: parameter name required",
				frontend.FormatPos(param.At),
			)
		}
		if _, exists := seen[param.Name]; exists {
			return fmt.Errorf(
				"%s: duplicate parameter '%s'",
				frontend.FormatPos(param.At),
				param.Name,
			)
		}
		seen[param.Name] = struct{}{}
	}
	return nil
}

func addPublicImportFunctionAliases(
	world *module.World,
	funcs map[string]FuncSig,
) error {
	for _, file := range world.Files {
		for _, imp := range file.Imports {
			if !imp.Public || len(imp.Items) == 0 {
				continue
			}
			for _, item := range imp.Items {
				target := qualifyName(imp.Path, item)
				sig, ok := funcs[target]
				if !ok {
					continue
				}
				if err := ensureFuncVisible(target, sig, file.Module, imp.At); err != nil {
					return err
				}
				alias := qualifyName(file.Module, item)
				if _, exists := funcs[alias]; exists && alias != target {
					return fmt.Errorf(
						"%s: re-export '%s' conflicts with function '%s'",
						frontend.FormatPos(imp.At),
						item,
						alias,
					)
				}
				sig.Public = true
				funcs[alias] = sig
			}
		}
	}
	return nil
}

func addImportedFunctionTypedGlobalAliases(
	world *module.World,
	globalsByModule map[string]map[string]GlobalInfo,
) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		globals := globalsByModule[file.Module]
		if globals == nil {
			globals = make(map[string]GlobalInfo)
			globalsByModule[file.Module] = globals
		}
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for alias, target := range imports {
			if symbol, isSymbol := importSymbolTarget(target); isSymbol {
				dot := strings.LastIndex(symbol, ".")
				if dot < 0 || dot == 0 || dot == len(symbol)-1 {
					continue
				}
				moduleName := symbol[:dot]
				globalName := symbol[dot+1:]
				global, ok := globalsByModule[moduleName][globalName]
				if !ok || !global.Public || !global.FunctionTypeValue ||
					global.FunctionValue == "" {
					continue
				}
				if global.Mutable {
					global.FunctionValue = ""
				}
				globals[alias] = global
				globals[symbol] = global
				continue
			}
			importedGlobals := globalsByModule[target]
			for name, global := range importedGlobals {
				if !global.Public || !global.FunctionTypeValue ||
					global.FunctionValue == "" {
					continue
				}
				if global.Mutable {
					global.FunctionValue = ""
				}
				globals[alias+"."+name] = global
				globals[target+"."+name] = global
			}
		}
	}
	return nil
}

func initialReturnResourceParam(returnType string, types map[string]*TypeInfo) int {
	if typeContainsResourceHandle(returnType, types) {
		return regionUnknown
	}
	return regionNone
}

func cloneReturnRegionSummary(in ReturnRegionSummary) ReturnRegionSummary {
	return semanticsflow.CloneReturnRegionSummary(in)
}

func returnRegionSummariesEqual(a, b ReturnRegionSummary) bool {
	return semanticsflow.ReturnRegionSummariesEqual(a, b)
}

func cloneReturnResourceSummary(in ReturnResourceSummary) ReturnResourceSummary {
	return semanticsflow.CloneReturnResourceSummary(in)
}

func returnResourceSummariesEqual(a, b ReturnResourceSummary) bool {
	return semanticsflow.ReturnResourceSummariesEqual(a, b)
}

func inoutSliceOwnerSummaryForState(
	params []frontend.ParamDecl,
	types map[string]*TypeInfo,
	state *regionState,
) map[int]ReturnResourceSummary {
	out := map[int]ReturnResourceSummary{}
	if state == nil {
		return out
	}
	for paramIndex, param := range params {
		if param.Ownership != "inout" {
			continue
		}
		leaves := ownedRegionSliceLeafPaths(
			param.Type.Name,
			types,
			"",
			map[string]bool{},
		)
		if len(leaves) == 0 {
			continue
		}
		summary := ReturnResourceSummary{}
		for _, leaf := range leaves {
			owner, found := state.ownedRegionSliceOwner(
				joinResourcePath(param.Name, leaf),
			)
			provenance := ResourceProvenance{ParamIndex: regionNone}
			if found && owner != "" {
				if sourceIndex, sourcePath, ok :=
					state.ownedRegionSliceOwnerParamSource(owner); ok {
					provenance = ResourceProvenance{
						ParamIndex: sourceIndex,
						ParamPath:  sourcePath,
					}
				} else {
					provenance.ParamIndex = regionUnknown
				}
			}
			summary[leaf] = []ResourceProvenance{provenance}
		}
		out[paramIndex] = summary
	}
	return out
}

func cloneInoutSliceOwnerSummary(
	in map[int]ReturnResourceSummary,
) map[int]ReturnResourceSummary {
	if len(in) == 0 {
		return map[int]ReturnResourceSummary{}
	}
	out := make(map[int]ReturnResourceSummary, len(in))
	for paramIndex, summary := range in {
		out[paramIndex] = cloneReturnResourceSummary(summary)
	}
	return out
}

func stmtListEndsWithReturnTyped(
	stmts []frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if len(stmts) == 0 {
		return false
	}
	return stmtEndsWithReturnTyped(
		stmts[len(stmts)-1],
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
}

func stmtEndsWithReturnTyped(
	stmt frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	switch s := stmt.(type) {
	case *frontend.ReturnStmt, *frontend.ThrowStmt:
		return true
	case *frontend.IfStmt:
		return len(s.Then) > 0 && len(s.Else) > 0 &&
			stmtListEndsWithReturnTyped(s.Then, locals, globals, funcs, types, module, imports) &&
			stmtListEndsWithReturnTyped(s.Else, locals, globals, funcs, types, module, imports)
	case *frontend.IfLetStmt:
		return len(s.Then) > 0 && len(s.Else) > 0 &&
			stmtListEndsWithReturnTyped(s.Then, locals, globals, funcs, types, module, imports) &&
			stmtListEndsWithReturnTyped(s.Else, locals, globals, funcs, types, module, imports)
	case *frontend.MatchStmt:
		for _, c := range s.Cases {
			if !stmtListEndsWithReturnTyped(c.Body, locals, globals, funcs, types, module, imports) {
				return false
			}
		}
		if matchHasDefault(s) || matchHasCompleteOptionalPatterns(s) {
			return true
		}
		return matchHasCompleteEnumPatterns(s, locals, globals, funcs, types, module, imports)
	case *frontend.UnsafeStmt:
		return stmtListEndsWithReturnTyped(s.Body, locals, globals, funcs, types, module, imports)
	default:
		return false
	}
}

// matchHasDefault, matchHasCompleteOptionalPatterns and
// matchExprHasCompleteOptionalPatterns delegate to the arm-based helpers in
// match_closedness_v1.go so the exhaustiveness the checker enforces and the
// closedness the release proofs read are one answer. Two transcriptions of
// the same rule could drift, and a drift here would let the PLIR builder
// draw a fall-through edge the checker had already ruled out, or withhold
// one it had not.
func matchHasDefault(s *frontend.MatchStmt) bool {
	return matchArmsHaveDefaultV1(matchStatementArmsV1(s))
}

func matchHasCompleteOptionalPatterns(s *frontend.MatchStmt) bool {
	return matchArmsCoverOptionalV1(matchStatementArmsV1(s))
}

func matchHasCompleteEnumPatterns(
	s *frontend.MatchStmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	scrutType, err := inferExprTypeForDecl(
		s.Value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return false
	}
	info, ok := types[scrutType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range s.Cases {
		c := &s.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			caseType, caseName, ok := bareEnumPatternTypeAndCase(pat, module, imports)
			if !ok || caseType != scrutType {
				return false
			}
			caseInfo, ok := info.CaseMap[caseName]
			if !ok || len(caseInfo.PayloadTypes) != 0 {
				return false
			}
			pat.EnumType = scrutType
			pat.EnumOrdinal = caseInfo.Ordinal
			seen[caseName] = struct{}{}
		case *frontend.EnumCasePatternExpr:
			caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
			if err != nil || !found || caseType != scrutType {
				return false
			}
			if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
				return false
			}
			seen[pat.CaseName] = struct{}{}
		default:
			return false
		}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func matchExprHasCompleteOptionalPatterns(e *frontend.MatchExpr) bool {
	return matchArmsCoverOptionalV1(matchExpressionArmsV1(e))
}

func matchExprHasCompleteEnumPatterns(
	e *frontend.MatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	scrutType, err := inferExprTypeForDecl(
		e.Value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return false
	}
	info, ok := types[scrutType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range e.Cases {
		c := &e.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			caseType, caseName, ok := bareEnumPatternTypeAndCase(pat, module, imports)
			if !ok || caseType != scrutType {
				return false
			}
			caseInfo, ok := info.CaseMap[caseName]
			if !ok || len(caseInfo.PayloadTypes) != 0 {
				return false
			}
			pat.EnumType = scrutType
			pat.EnumOrdinal = caseInfo.Ordinal
			seen[caseName] = struct{}{}
		case *frontend.EnumCasePatternExpr:
			caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
			if err != nil || !found || caseType != scrutType {
				return false
			}
			if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
				return false
			}
			seen[pat.CaseName] = struct{}{}
		default:
			return false
		}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func inferMatchExprType(
	e *frontend.MatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	scrutType, err := inferExprTypeForDecl(
		e.Value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return "", err
	}
	resultType := ""
	for _, c := range e.Cases {
		armLocals := cloneLocalMap(locals)
		if !c.Default {
			if err := bindMatchPatternLocalsForInference(
				c.Pattern,
				scrutType,
				armLocals,
				types,
				module,
				imports,
			); err != nil {
				return "", err
			}
		}
		armType, err := inferExprTypeForDecl(
			c.Value,
			armLocals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return "", err
		}
		if resultType == "" {
			resultType = armType
			continue
		}
		if !typesCompatibleWithNullPtr(resultType, armType, c.Value) {
			return "", fmt.Errorf(
				"match expression case type mismatch: expected '%s', got '%s'",
				resultType,
				armType,
			)
		}
	}
	if resultType == "" {
		return "", fmt.Errorf("match expression requires at least one case")
	}
	e.ResultType = resultType
	return resultType, nil
}

func inferCatchExprType(
	e *frontend.CatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	call, ok := e.Call.(*frontend.CallExpr)
	if !ok {
		return "", fmt.Errorf("catch expects a throwing function call")
	}
	if builtin, ok := ResolveBuiltinAlias(call.Name); ok &&
		(builtin == "core.task_join_i32_typed" || builtin == "core.task_join_group_i32_typed") {
		if len(call.TypeArgs) != 1 {
			return "", fmt.Errorf(
				"task_join_i32_typed expects one explicit error type argument",
			)
		}
		errorType, err := resolveTypeName(&call.TypeArgs[0], module, imports)
		if err != nil {
			return "", err
		}
		if err := validateTypedTaskErrorType(errorType, types, call.TypeArgs[0].At); err != nil {
			return "", err
		}
		call.TypeArgs[0].Name = errorType
		e.ErrorType = errorType
		e.ResultType = "i32"
		for _, c := range e.Cases {
			armLocals := cloneLocalMap(locals)
			if !c.Default {
				if err := bindMatchPatternLocalsForInference(
					c.Pattern,
					errorType,
					armLocals,
					types,
					module,
					imports,
				); err != nil {
					return "", err
				}
			}
			armType, err := inferExprTypeForDecl(
				c.Value,
				armLocals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return "", err
			}
			if !typesCompatibleWithNullPtr("i32", armType, c.Value) {
				return "", fmt.Errorf(
					"catch expression case type mismatch: expected 'i32', got '%s'",
					armType,
				)
			}
		}
		return "i32", nil
	}
	sig, err := resolveCallSigForInference(call, funcs, module, imports)
	if err != nil {
		return "", err
	}
	if sig.ThrowsType == "" {
		return "", fmt.Errorf("catch expects a throwing function call")
	}
	e.ErrorType = sig.ThrowsType
	e.ResultType = sig.ReturnType
	for _, c := range e.Cases {
		armLocals := cloneLocalMap(locals)
		if !c.Default {
			if err := bindMatchPatternLocalsForInference(
				c.Pattern,
				sig.ThrowsType,
				armLocals,
				types,
				module,
				imports,
			); err != nil {
				return "", err
			}
		}
		armType, err := inferCatchArmTypeV12(
			c.Value, sig.ReturnType, armLocals, globals, funcs, types, module, imports,
		)
		if err != nil {
			return "", err
		}
		if !typesCompatibleWithNullPtr(sig.ReturnType, armType, c.Value) {
			return "", fmt.Errorf(
				"catch expression case type mismatch: expected '%s', got '%s'",
				sig.ReturnType,
				armType,
			)
		}
	}
	return sig.ReturnType, nil
}

func resolveCallSigForInference(
	call *frontend.CallExpr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) (FuncSig, error) {
	var zero FuncSig
	resolved := ""
	if builtin, ok := ResolveBuiltinAlias(call.Name); ok {
		resolved = builtin
	} else if _, ok := funcs[call.Name]; ok {
		resolved = call.Name
	} else {
		name, err := resolveKnownCallName(call.Name, funcs, module, imports, call.At)
		if err != nil {
			return zero, err
		}
		resolved = name
	}
	sig, ok := funcs[resolved]
	if !ok {
		return zero, fmt.Errorf("unknown function '%s'", resolved)
	}
	if sig.Generic {
		return zero, fmt.Errorf(
			"generic function '%s' could not be monomorphized; use inferable value arguments",
			call.Name,
		)
	}
	return sig, nil
}

func catchPatternType(
	pattern frontend.Expr,
	errorType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, error) {
	info, ok := types[errorType]
	if !ok {
		return "", fmt.Errorf("unknown type '%s'", errorType)
	}
	switch pat := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return "", fmt.Errorf(
				"%s: some pattern requires optional catch value",
				frontend.FormatPos(pat.At),
			)
		}
		return optionalSomePatternType, nil
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
		if err != nil {
			return "", err
		}
		if !found {
			return "", fmt.Errorf(
				"%s: unknown enum pattern '%s.%s'",
				frontend.FormatPos(pat.At),
				pat.TypeName,
				pat.CaseName,
			)
		}
		if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
			return "", err
		}
		return caseType, nil
	default:
		patType, _, err := checkExprWithEffects(
			pattern,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		return patType, err
	}
}

func catchExprHasCompleteOptionalPatterns(
	e *frontend.CatchExpr,
	errorType string,
	types map[string]*TypeInfo,
) bool {
	info, ok := types[errorType]
	if !ok || info.Kind != TypeOptional {
		return false
	}
	seenSome := false
	seenNone := false
	for _, c := range e.Cases {
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		if _, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
			seenSome = true
			continue
		}
		if _, ok := c.Pattern.(*frontend.NoneLitExpr); ok {
			seenNone = true
			continue
		}
		return false
	}
	return seenSome && seenNone
}

func catchExprHasCompleteEnumPatterns(
	e *frontend.CatchExpr,
	errorType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	info, ok := types[errorType]
	if !ok || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range e.Cases {
		c := &e.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			caseType, caseName, ok := bareEnumPatternTypeAndCase(pat, module, imports)
			if !ok || caseType != errorType {
				return false
			}
			caseInfo, ok := info.CaseMap[caseName]
			if !ok || len(caseInfo.PayloadTypes) != 0 {
				return false
			}
			pat.EnumType = errorType
			pat.EnumOrdinal = caseInfo.Ordinal
			seen[caseName] = struct{}{}
		case *frontend.EnumCasePatternExpr:
			caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
			if err != nil || !found || caseType != errorType {
				return false
			}
			if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
				return false
			}
			seen[pat.CaseName] = struct{}{}
		default:
			return false
		}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func cloneLocalMap(locals map[string]LocalInfo) map[string]LocalInfo {
	out := make(map[string]LocalInfo, len(locals))
	for name, info := range locals {
		out[name] = info
	}
	return out
}

func bindMatchPatternLocalsForInference(
	pattern frontend.Expr,
	scrutType string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	info, ok := types[scrutType]
	if !ok {
		return fmt.Errorf("unknown type '%s'", scrutType)
	}
	switch pat := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return fmt.Errorf("%s: some pattern requires optional match value", frontend.FormatPos(pat.At))
		}
		elemInfo, err := ensureTypeInfo(info.ElemType, types)
		if err != nil {
			return err
		}
		locals[pat.Name] = LocalInfo{SlotCount: elemInfo.SlotCount, TypeName: info.ElemType}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return fmt.Errorf("%s: enum pattern type mismatch", frontend.FormatPos(pat.At))
		}
		if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
			return err
		}
		for i, binding := range pat.Bindings {
			locals[binding] = LocalInfo{
				SlotCount: caseInfo.PayloadSlots[i],
				TypeName:  caseInfo.PayloadTypes[i],
			}
		}
	}
	return nil
}

func validateEnumCasePatternPayload(
	pattern *frontend.EnumCasePatternExpr,
	caseType string,
	caseInfo EnumCaseInfo,
	module string,
) error {
	want := len(caseInfo.PayloadTypes)
	got := len(pattern.Bindings)
	if got > 0 && !pattern.HasPayload {
		pattern.HasPayload = true
	}
	if want == 0 {
		if pattern.HasPayload {
			return fmt.Errorf(
				"%s: enum case '%s.%s' has no payload; use '%s.%s'",
				frontend.FormatPos(pattern.At),
				displayTypeName(caseType, module),
				pattern.CaseName,
				displayTypeName(caseType, module),
				pattern.CaseName,
			)
		}
		if got != 0 {
			return fmt.Errorf(
				"%s: enum case '%s.%s' pattern expects 0 binding(s), got %d",
				frontend.FormatPos(pattern.At),
				displayTypeName(caseType, module),
				pattern.CaseName,
				got,
			)
		}
		return nil
	}
	if !pattern.HasPayload {
		return fmt.Errorf(
			"%s: enum case '%s.%s' carries %d payload value(s); use '%s.%s(%s)'",
			frontend.FormatPos(pattern.At),
			displayTypeName(caseType, module),
			pattern.CaseName,
			want,
			displayTypeName(caseType, module),
			pattern.CaseName,
			placeholderBindingList(want),
		)
	}
	if got != want {
		return fmt.Errorf(
			"%s: enum case '%s.%s' pattern expects %d binding(s), got %d",
			frontend.FormatPos(pattern.At),
			displayTypeName(caseType, module),
			pattern.CaseName,
			want,
			got,
		)
	}
	return nil
}

func placeholderBindingList(n int) string {
	if n <= 0 {
		return ""
	}
	bindings := make([]string, n)
	for i := range bindings {
		bindings[i] = fmt.Sprintf("value%d", i+1)
	}
	return strings.Join(bindings, ", ")
}

func stmtEndsWithReturn(stmt frontend.Stmt) bool {
	return semanticsstatements.EndsWithReturn(stmt)
}

// ---- checker_entry_helpers.go ----

func worldFilesImportsFirst(world *module.World) []*frontend.FileAST {
	if world == nil || len(world.Files) == 0 {
		return nil
	}
	if len(world.ByModule) == 0 {
		return append([]*frontend.FileAST(nil), world.Files...)
	}
	out := make([]*frontend.FileAST, 0, len(world.Files))
	seen := map[string]bool{}
	var visit func(*frontend.FileAST)
	visit = func(file *frontend.FileAST) {
		if file == nil {
			return
		}
		key := file.Module
		if key == "" {
			key = file.Path
		}
		if seen[key] {
			return
		}
		seen[key] = true
		for _, imp := range file.Imports {
			visit(world.ByModule[imp.Path])
		}
		out = append(out, file)
	}
	for _, file := range world.Files {
		visit(file)
	}
	return out
}

func clearMatchPayloadExhaustivenessMarkers(world *module.World) {
	if world == nil {
		return
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		for _, fn := range file.Funcs {
			clearStmtListMatchPayloadMarkers(fn.Body)
		}
		for _, test := range file.Tests {
			clearStmtListMatchPayloadMarkers(test.Body)
		}
	}
}

func clearStmtListMatchPayloadMarkers(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.IfStmt:
			clearStmtListMatchPayloadMarkers(s.Then)
			clearStmtListMatchPayloadMarkers(s.Else)
		case *frontend.IfLetStmt:
			clearStmtListMatchPayloadMarkers(s.Then)
			clearStmtListMatchPayloadMarkers(s.Else)
		case *frontend.WhileStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		case *frontend.ForRangeStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		case *frontend.MatchStmt:
			for i := range s.Cases {
				s.Cases[i].RequiresPayload = false
				s.Cases[i].PayloadArity = 0
				clearStmtListMatchPayloadMarkers(s.Cases[i].Body)
			}
		case *frontend.UnsafeStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		case *frontend.DeferStmt:
			clearStmtListMatchPayloadMarkers(s.Body)
		}
		clearExprMatchPayloadMarkers(stmtExpr(stmt))
	}
}

func stmtExpr(stmt frontend.Stmt) frontend.Expr {
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		return s.Value
	case *frontend.AssignStmt:
		return s.Value
	case *frontend.ExprStmt:
		return s.Expr
	case *frontend.ReturnStmt:
		return s.Value
	case *frontend.ThrowStmt:
		return s.Value
	case *frontend.PrintStmt:
		return s.Value
	case *frontend.FreeStmt:
		return s.Value
	case *frontend.DropStmt:
		return s.Value
	}
	return nil
}

func reportStmtListMatchPayloadDiagnostics(stmts []frontend.Stmt, module string) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.IfStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Then, module); err != nil {
				return err
			}
			if err := reportStmtListMatchPayloadDiagnostics(s.Else, module); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Then, module); err != nil {
				return err
			}
			if err := reportStmtListMatchPayloadDiagnostics(s.Else, module); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			for i := range s.Cases {
				c := &s.Cases[i]
				if c.RequiresPayload {
					return payloadRequiredDiagnostic(c.At, c.Pattern, c.PayloadArity, module)
				}
				if err := reportStmtListMatchPayloadDiagnostics(c.Body, module); err != nil {
					return err
				}
			}
		case *frontend.UnsafeStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		case *frontend.DeferStmt:
			if err := reportStmtListMatchPayloadDiagnostics(s.Body, module); err != nil {
				return err
			}
		}
		if err := reportExprMatchPayloadDiagnostics(stmtExpr(stmt), module); err != nil {
			return err
		}
	}
	return nil
}

func reportExprMatchPayloadDiagnostics(expr frontend.Expr, module string) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		for i := range e.Cases {
			c := &e.Cases[i]
			if c.RequiresPayload {
				return payloadRequiredDiagnostic(c.At, c.Pattern, c.PayloadArity, module)
			}
			if err := reportExprMatchPayloadDiagnostics(c.Guard, module); err != nil {
				return err
			}
			if err := reportExprMatchPayloadDiagnostics(c.Value, module); err != nil {
				return err
			}
		}
		return reportExprMatchPayloadDiagnostics(e.Value, module)
	case *frontend.CatchExpr:
		for i := range e.Cases {
			c := &e.Cases[i]
			if c.RequiresPayload {
				return payloadRequiredDiagnostic(c.At, c.Pattern, c.PayloadArity, module)
			}
			if err := reportExprMatchPayloadDiagnostics(c.Guard, module); err != nil {
				return err
			}
			if err := reportExprMatchPayloadDiagnostics(c.Value, module); err != nil {
				return err
			}
		}
		return reportExprMatchPayloadDiagnostics(e.Call, module)
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			if err := reportExprMatchPayloadDiagnostics(arg, module); err != nil {
				return err
			}
		}
	case *frontend.UnaryExpr:
		return reportExprMatchPayloadDiagnostics(e.X, module)
	case *frontend.BinaryExpr:
		if err := reportExprMatchPayloadDiagnostics(e.Left, module); err != nil {
			return err
		}
		return reportExprMatchPayloadDiagnostics(e.Right, module)
	case *frontend.FieldAccessExpr:
		return reportExprMatchPayloadDiagnostics(e.Base, module)
	case *frontend.IndexExpr:
		if err := reportExprMatchPayloadDiagnostics(e.Base, module); err != nil {
			return err
		}
		return reportExprMatchPayloadDiagnostics(e.Index, module)
	case *frontend.TryExpr:
		return reportExprMatchPayloadDiagnostics(e.X, module)
	case *frontend.AwaitExpr:
		return reportExprMatchPayloadDiagnostics(e.X, module)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := reportExprMatchPayloadDiagnostics(field.Value, module); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			return reportStmtListMatchPayloadDiagnostics(e.Decl.Body, module)
		}
	}
	return nil
}

func payloadRequiredDiagnostic(
	pos frontend.Position,
	pattern frontend.Expr,
	arity int,
	module string,
) error {
	if field, ok := pattern.(*frontend.FieldAccessExpr); ok {
		if arity <= 0 {
			arity = 1
		}
		return fmt.Errorf(
			"%s: enum case '%s.%s' carries %d payload value(s); use '%s.%s(%s)'",
			frontend.FormatPos(pos),
			displayTypeName(field.EnumType, module),
			field.Field,
			arity,
			displayTypeName(field.EnumType, module),
			field.Field,
			placeholderBindingList(arity),
		)
	}
	return fmt.Errorf(
		"%s: enum payload pattern requires destructuring",
		frontend.FormatPos(pos),
	)
}

func clearExprMatchPayloadMarkers(expr frontend.Expr) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		for i := range e.Cases {
			e.Cases[i].RequiresPayload = false
			e.Cases[i].PayloadArity = 0
			clearExprMatchPayloadMarkers(e.Cases[i].Guard)
			clearExprMatchPayloadMarkers(e.Cases[i].Value)
		}
		clearExprMatchPayloadMarkers(e.Value)
	case *frontend.CatchExpr:
		for i := range e.Cases {
			e.Cases[i].RequiresPayload = false
			e.Cases[i].PayloadArity = 0
			clearExprMatchPayloadMarkers(e.Cases[i].Guard)
			clearExprMatchPayloadMarkers(e.Cases[i].Value)
		}
		clearExprMatchPayloadMarkers(e.Call)
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			clearExprMatchPayloadMarkers(arg)
		}
	case *frontend.UnaryExpr:
		clearExprMatchPayloadMarkers(e.X)
	case *frontend.BinaryExpr:
		clearExprMatchPayloadMarkers(e.Left)
		clearExprMatchPayloadMarkers(e.Right)
	case *frontend.FieldAccessExpr:
		clearExprMatchPayloadMarkers(e.Base)
	case *frontend.IndexExpr:
		clearExprMatchPayloadMarkers(e.Base)
		clearExprMatchPayloadMarkers(e.Index)
	case *frontend.TryExpr:
		clearExprMatchPayloadMarkers(e.X)
	case *frontend.AwaitExpr:
		clearExprMatchPayloadMarkers(e.X)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			clearExprMatchPayloadMarkers(field.Value)
		}
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			clearStmtListMatchPayloadMarkers(e.Decl.Body)
		}
	}
}

func fileUsesExplicitPublic(file *frontend.FileAST) bool {
	if file == nil {
		return false
	}
	for _, imp := range file.Imports {
		if imp.Public {
			return true
		}
	}
	for _, en := range file.Enums {
		if en.Public {
			return true
		}
	}
	for _, st := range file.Structs {
		if st.Public {
			return true
		}
	}
	for _, st := range file.States {
		if st.Public {
			return true
		}
	}
	for _, view := range file.Views {
		if view.Public {
			return true
		}
	}
	for _, proto := range file.Protocols {
		if proto.Public {
			return true
		}
	}
	for _, glob := range file.Globals {
		if glob.Public {
			return true
		}
	}
	for _, fn := range file.Funcs {
		if fn.Public {
			return true
		}
	}
	return false
}

func declarationIsPublic(file *frontend.FileAST, public bool) bool {
	if !fileUsesExplicitPublic(file) {
		return true
	}
	return public
}

type globalConstValue struct {
	TypeName string
	I32      int32
	Bool     bool
}

func inferGlobalConstExprType(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (string, bool) {
	if _, ok := evalGlobalConstBool(expr, values); ok {
		return "bool", true
	}
	if _, ok := evalGlobalConstI32(expr, values); ok {
		return "i32", true
	}
	return "", false
}

func validateGlobalConstExpr(
	expr frontend.Expr,
	values map[string]globalConstValue,
) error {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if _, ok := values[e.Name]; !ok {
			return fmt.Errorf(
				"%s: unknown constant '%s' in global const expression",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
	case *frontend.UnaryExpr:
		if err := validateGlobalConstExpr(e.X, values); err != nil {
			return err
		}
		if _, ok, overflow := evalGlobalConstI32Wide(e, values); ok && overflow {
			return fmt.Errorf("%s: overflow in global const expression", frontend.FormatPos(e.At))
		}
	case *frontend.BinaryExpr:
		if err := validateGlobalConstExpr(e.Left, values); err != nil {
			return err
		}
		if err := validateGlobalConstExpr(e.Right, values); err != nil {
			return err
		}
		switch e.Op {
		case frontend.TokenSlash, frontend.TokenPercent:
			right, ok := evalGlobalConstI32(e.Right, values)
			if ok && right == 0 {
				if e.Op == frontend.TokenSlash {
					return fmt.Errorf("%s: division by zero in global const expression", frontend.FormatPos(e.At))
				}
				return fmt.Errorf("%s: modulo by zero in global const expression", frontend.FormatPos(e.At))
			}
		}
		if _, ok, overflow := evalGlobalConstI32Wide(e, values); ok && overflow {
			return fmt.Errorf("%s: overflow in global const expression", frontend.FormatPos(e.At))
		}
	}
	return nil
}

func evalGlobalConstI32(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (int32, bool) {
	v, ok, overflow := evalGlobalConstI32Wide(expr, values)
	if !ok || overflow {
		return 0, false
	}
	return int32(v), true
}

func evalGlobalConstI32Wide(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (int64, bool, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		if e.Literal.Suffix != frontend.IntegerLiteralSuffixNone {
			return 0, false, false
		}
		if e.Literal.MagnitudeU64 > uint64(maxConstI32) {
			return 0, true, true
		}
		return int64(e.Literal.MagnitudeU64), true, false
	case *frontend.IdentExpr:
		v, ok := values[e.Name]
		if !ok || !isGlobalIntLikeType(v.TypeName) {
			return 0, false, false
		}
		return int64(v.I32), true, false
	case *frontend.UnaryExpr:
		if e.Op != frontend.TokenMinus {
			return 0, false, false
		}
		if literal, ok := e.X.(*frontend.NumberExpr); ok &&
			literal.Literal.Suffix == frontend.IntegerLiteralSuffixNone &&
			literal.Literal.MagnitudeU64 == uint64(maxConstI32)+1 {
			return minConstI32, true, false
		}
		v, ok, overflow := evalGlobalConstI32Wide(e.X, values)
		if !ok || overflow {
			return 0, ok, overflow
		}
		return checkedConstI32(-v)
	case *frontend.BinaryExpr:
		left, ok, overflow := evalGlobalConstI32Wide(e.Left, values)
		if !ok || overflow {
			return 0, ok, overflow
		}
		right, ok, overflow := evalGlobalConstI32Wide(e.Right, values)
		if !ok || overflow {
			return 0, ok, overflow
		}
		switch e.Op {
		case frontend.TokenPlus:
			return checkedConstI32(left + right)
		case frontend.TokenMinus:
			return checkedConstI32(left - right)
		case frontend.TokenStar:
			return checkedConstI32(left * right)
		case frontend.TokenSlash:
			if right == 0 {
				return 0, false, false
			}
			return checkedConstI32(left / right)
		case frontend.TokenPercent:
			if right == 0 {
				return 0, false, false
			}
			return checkedConstI32(left % right)
		default:
			return 0, false, false
		}
	default:
		return 0, false, false
	}
}

func isSupportedGlobalScalarType(name string) bool {
	switch name {
	case "i32",
		"bool",
		"ptr",
		"fnptr",
		"str",
		"u8",
		"u16",
		"c_int",
		"c_uint",
		"task.error":
		return true
	default:
		return isSupportedSliceGlobalType(name) ||
			isSupportedOptionalPtrGlobalType(name) ||
			isSupportedOptionalSliceGlobalType(name)
	}
}

func isSupportedGlobalType(
	name string,
	types map[string]*TypeInfo,
	canonical bool,
) bool {
	if isSupportedGlobalScalarType(name) {
		return true
	}
	if isSupportedOptionalAggregateGlobalType(name, types) {
		return true
	}
	return isSupportedZeroedAggregateGlobalType(
		name,
		types,
		map[string]bool{},
		canonical,
	)
}

func isSupportedOptionalAggregateGlobalType(
	name string,
	types map[string]*TypeInfo,
) bool {
	elem, ok := optionalElemName(name)
	if !ok {
		return false
	}
	if isSupportedGlobalScalarType(elem) {
		return false
	}
	return isSupportedZeroedAggregateGlobalType(elem, types, map[string]bool{}, false)
}

func isSupportedZeroedAggregateGlobalType(
	name string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
	canonical bool,
) bool {
	if _, elem, ok := parseArrayTypeName(name); ok {
		return isSupportedGlobalScalarType(elem) || canonical &&
			isSupportedZeroedAggregateGlobalType(elem, types, visiting, true)
	}
	if visiting[name] {
		return false
	}
	info, ok := types[name]
	if !ok {
		return false
	}
	visiting[name] = true
	defer delete(visiting, name)
	switch info.Kind {
	case TypeArray:
		return isSupportedGlobalScalarType(info.ElemType) || canonical &&
			isSupportedZeroedAggregateGlobalType(info.ElemType, types, visiting, true)
	case TypeSlice:
		return canonical && ownedAllocationSliceType(info.Name)
	case TypeStruct:
		for _, field := range info.Fields {
			if field.FunctionTypeValue {
				return false
			}
			if isSupportedGlobalScalarType(field.TypeName) {
				continue
			}
			if !isSupportedZeroedAggregateGlobalType(
				field.TypeName,
				types,
				visiting,
				canonical,
			) {
				return false
			}
		}
		return true
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for i, payloadType := range enumCase.PayloadTypes {
				if i < len(enumCase.PayloadFunctionTypes) &&
					enumCase.PayloadFunctionTypes[i] {
					return false
				}
				if isSupportedGlobalScalarType(payloadType) {
					continue
				}
				if !isSupportedZeroedAggregateGlobalType(
					payloadType,
					types,
					visiting,
					canonical,
				) {
					return false
				}
			}
		}
		return true
	default:
		return false
	}
}

func collectGlobalArrayBackings(
	typeName string,
	offset int,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) []GlobalArrayBackingInfo {
	info, ok := types[typeName]
	if !ok || info == nil {
		return nil
	}
	switch info.Kind {
	case TypeArray:
		return []GlobalArrayBackingInfo{{
			HeaderOffset: offset,
			ElemType:     info.ElemType,
			Len:          info.ArrayLen,
		}}
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		var out []GlobalArrayBackingInfo
		for _, field := range info.Fields {
			out = append(
				out,
				collectGlobalArrayBackings(
					field.TypeName,
					offset+field.Offset,
					types,
					visiting,
				)...)
		}
		return out
	default:
		return nil
	}
}

func isSupportedOptionalSliceGlobalType(name string) bool {
	elem, ok := optionalElemName(name)
	if !ok {
		return false
	}
	sliceElem, ok := sliceElemName(elem)
	if !ok {
		return false
	}
	return isSupportedGlobalSliceElemType(sliceElem)
}

func isSupportedOptionalPtrGlobalType(name string) bool {
	elem, ok := optionalElemName(name)
	return ok && elem == "ptr"
}

func isSupportedSliceGlobalType(name string) bool {
	sliceElem, ok := sliceElemName(name)
	if !ok {
		return false
	}
	return isSupportedGlobalSliceElemType(sliceElem)
}

func isSupportedGlobalSliceElemType(sliceElem string) bool {
	switch sliceElem {
	case "i32", "u8", "u16", "c_int", "c_uint", "bool",
		"usize", "isize", "size_t", "ssize_t", "native_int", "native_uint", "c_long", "c_ulong":
		return true
	default:
		return false
	}
}

func isGlobalIntLikeType(name string) bool {
	switch name {
	case "i32", "u8", "u16", "c_int", "c_uint", "task.error",
		"usize", "isize", "size_t", "ssize_t", "native_int", "native_uint", "c_long", "c_ulong":
		return true
	default:
		return false
	}
}

func validateGlobalIntLikeRange(
	typeName, globalName, kind string,
	pos frontend.Position,
	v int32,
) error {
	switch typeName {
	case "u8":
		if v < 0 || v > 255 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be within 0..255 for type u8",
				frontend.FormatPos(pos),
				kind,
				globalName,
			)
		}
	case "u16":
		if v < 0 || v > 65535 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be within 0..65535 for type u16",
				frontend.FormatPos(pos),
				kind,
				globalName,
			)
		}
	case "c_uint":
		if v < 0 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be non-negative for type c_uint",
				frontend.FormatPos(pos),
				kind,
				globalName,
			)
		}
	case "usize", "size_t", "native_uint", "c_ulong":
		if v < 0 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be non-negative for type %s",
				frontend.FormatPos(pos),
				kind,
				globalName,
				typeName,
			)
		}
	}
	return nil
}

func evalGlobalConstBool(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (bool, bool) {
	switch e := expr.(type) {
	case *frontend.BoolLitExpr:
		return e.Value, true
	case *frontend.IdentExpr:
		v, ok := values[e.Name]
		if !ok || v.TypeName != "bool" {
			return false, false
		}
		return v.Bool, true
	case *frontend.UnaryExpr:
		if e.Op != frontend.TokenBang {
			return false, false
		}
		v, ok := evalGlobalConstBool(e.X, values)
		if !ok {
			return false, false
		}
		return !v, true
	case *frontend.BinaryExpr:
		switch e.Op {
		case frontend.TokenAmpAmp:
			left, ok := evalGlobalConstBool(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstBool(e.Right, values)
			if !ok {
				return false, false
			}
			return left && right, true
		case frontend.TokenPipePipe:
			left, ok := evalGlobalConstBool(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstBool(e.Right, values)
			if !ok {
				return false, false
			}
			return left || right, true
		case frontend.TokenEqEq, frontend.TokenBangEq:
			if left, ok := evalGlobalConstI32(e.Left, values); ok {
				right, ok := evalGlobalConstI32(e.Right, values)
				if !ok {
					return false, false
				}
				if e.Op == frontend.TokenEqEq {
					return left == right, true
				}
				return left != right, true
			}
			left, ok := evalGlobalConstBool(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstBool(e.Right, values)
			if !ok {
				return false, false
			}
			if e.Op == frontend.TokenEqEq {
				return left == right, true
			}
			return left != right, true
		case frontend.TokenLess, frontend.TokenLessEq, frontend.TokenGreater, frontend.TokenGreaterEq:
			left, ok := evalGlobalConstI32(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstI32(e.Right, values)
			if !ok {
				return false, false
			}
			switch e.Op {
			case frontend.TokenLess:
				return left < right, true
			case frontend.TokenLessEq:
				return left <= right, true
			case frontend.TokenGreater:
				return left > right, true
			case frontend.TokenGreaterEq:
				return left >= right, true
			}
		}
	}
	return false, false
}

func evaluateActorStateInitializer(expr frontend.Expr) (string, int32, bool) {
	if v, ok := evalGlobalConstI32(expr, nil); ok {
		return "i32", v, true
	}
	if v, ok := evalGlobalConstBool(expr, nil); ok {
		if v {
			return "bool", 1, true
		}
		return "bool", 0, true
	}
	return "", 0, false
}

func evaluateTypedActorStateInitializerV2(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
) ([]int32, bool) {
	info := types[typeName]
	if info == nil || expr == nil {
		return nil, false
	}
	if isSupportedActorStateScalarType(typeName) {
		initType, value, ok := evaluateActorStateInitializer(expr)
		if !ok || !typesCompatible(typeName, initType) {
			return nil, false
		}
		return []int32{value}, true
	}
	switch info.Kind {
	case TypeStruct:
		literal, ok := expr.(*frontend.StructLitExpr)
		if !ok {
			return nil, false
		}
		literalName := literal.Type.Name
		if literalName != typeName &&
			!strings.HasSuffix(typeName, "."+literalName) &&
			!strings.HasSuffix(literalName, "."+typeName) {
			return nil, false
		}
		values := make(map[string]frontend.Expr, len(literal.Fields))
		for _, field := range literal.Fields {
			if _, duplicate := values[field.Name]; duplicate {
				return nil, false
			}
			values[field.Name] = field.Value
		}
		if len(values) != len(info.Fields) {
			return nil, false
		}
		out := make([]int32, 0, info.SlotCount)
		for _, field := range info.Fields {
			value, exists := values[field.Name]
			if !exists {
				return nil, false
			}
			slots, ok := evaluateTypedActorStateInitializerV2(
				value,
				field.TypeName,
				types,
			)
			if !ok || len(slots) != field.SlotCount {
				return nil, false
			}
			out = append(out, slots...)
		}
		return out, true
	case TypeOptional:
		out := make([]int32, info.SlotCount)
		if _, none := expr.(*frontend.NoneLitExpr); none {
			return out, true
		}
		payload, ok := evaluateTypedActorStateInitializerV2(
			expr,
			info.ElemType,
			types,
		)
		if !ok || len(payload)+1 > len(out) {
			return nil, false
		}
		out[0] = 1
		copy(out[1:], payload)
		return out, true
	case TypeEnum:
		caseName := ""
		arguments := []frontend.Expr(nil)
		switch value := expr.(type) {
		case *frontend.FieldAccessExpr:
			caseName = value.Field
		case *frontend.CallExpr:
			parts := strings.Split(value.Name, ".")
			if len(parts) < 2 {
				return nil, false
			}
			caseName = parts[len(parts)-1]
			arguments = value.Args
		default:
			return nil, false
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok || len(arguments) != len(caseInfo.PayloadTypes) {
			return nil, false
		}
		out := make([]int32, info.SlotCount)
		out[0] = caseInfo.Ordinal
		offset := 1
		for index, payloadType := range caseInfo.PayloadTypes {
			payload, ok := evaluateTypedActorStateInitializerV2(
				arguments[index],
				payloadType,
				types,
			)
			if !ok || offset+len(payload) > len(out) {
				return nil, false
			}
			copy(out[offset:], payload)
			offset += len(payload)
		}
		return out, true
	default:
		return nil, false
	}
}

// ---- checker_function_types_a.go ----

func resolveCheckedCallName(
	name string,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	pos frontend.Position,
) (string, error) {
	if builtin, ok := ResolveBuiltinAlias(name); ok {
		return builtin, nil
	}
	return resolveKnownCallName(name, funcs, module, imports, pos)
}

func paramDeclOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, param.Ownership)
	}
	return out
}

func validateFunctionTypeNamedSymbolBinding(
	name string,
	declared frontend.TypeRef,
	init *frontend.IdentExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	allowCapturedAlias bool,
	genericErrorOverride ...func(frontend.Position, string, string) error,
) (string, error) {
	genericError := unsupportedGenericFunctionTypedLocalInitializerError
	if len(genericErrorOverride) > 0 && genericErrorOverride[0] != nil {
		genericError = genericErrorOverride[0]
	}
	if declared.Kind != frontend.TypeRefFunction {
		return "", nil
	}
	if init == nil {
		return "", unsupportedFunctionTypedLocalInitializerSourceError(
			declared.At,
			name,
		)
	}
	if localInfo, ok := locals[init.Name]; ok {
		if !localInfo.FunctionTypeValue && localInfo.FunctionValue != "" {
			return validateFunctionTypeClosurePointerBinding(
				name,
				declared,
				init,
				localInfo,
				funcs,
				types,
				module,
				imports,
				genericError,
			)
		}
		if len(localInfo.FunctionCaptures) > 0 {
			if !allowCapturedAlias {
				return "", unsupportedFunctionTypedCaptureAliasError(
					init.At,
					name,
					init.Name,
				)
			}
			captureSlots, err := functionCaptureSlotCount(
				localInfo.FunctionCaptures,
				types,
			)
			if err != nil {
				return "", err
			}
			if captureSlots < 1 {
				return "", unsupportedFunctionTypedStorageCaptureError(
					init.At,
					name,
					captureSlots,
				)
			}
			if captureSlots > FnPtrEnvSlotCount {
				if _, _, err := requireCallableContractForOversizedCaptures(
					init.At,
					name,
					localInfo.FunctionCaptures,
					localInfo.CallableContract,
					types,
				); err != nil {
					return "", err
				}
			}
			if !localInfo.FunctionTypeValue {
				return "", unsupportedFunctionTypedCaptureAliasError(
					init.At,
					name,
					init.Name,
				)
			}
		}
		if !localInfo.FunctionTypeValue {
			return "", unsupportedFunctionTypedLocalInitializerSourceError(
				init.At,
				name,
			)
		}
		if localInfo.FunctionValue == "" {
			validationSig, err := buildInterfaceFuncSig(name, funcSigSpec{
				ParamTypes: append(
					[]string(nil),
					localInfo.FunctionParamTypes...),
				ParamOwnership: append(
					[]string(nil),
					localInfo.FunctionParamOwnership...),
				ReturnType:          localInfo.FunctionReturnType,
				ReturnOwnership:     localInfo.FunctionReturnOwnership,
				ThrowsType:          localInfo.FunctionThrowsType,
				ReturnRegionParam:   regionNone,
				ReturnResourceParam: regionNone,
				Effects: append(
					[]string(nil),
					localInfo.FunctionEffects...),
			}, types)
			if err != nil {
				return "", err
			}
			if err := validateFunctionTypeSymbolSignature(
				name,
				declared,
				validationSig,
				module,
				imports,
				init.At,
			); err != nil {
				return "", err
			}
			return "", nil
		}
		sig, ok := funcs[localInfo.FunctionValue]
		if !ok {
			return "", fmt.Errorf(
				"%s: unknown function symbol '%s'",
				frontend.FormatPos(init.At),
				localInfo.FunctionValue,
			)
		}
		if localInfo.GenericFunctionValue || sig.Generic {
			return "", genericError(init.At, init.Name, name)
		}
		if sig.ThrowsType != "" && localInfo.FunctionReturnType != "" &&
			declared.Throws == nil {
			return "", unsupportedThrowingFunctionTypedLocalInitializerError(
				init.At,
				init.Name,
				name,
			)
		}
		validationSig := sig
		if localInfo.FunctionReturnType != "" {
			explicitSlots, err := functionParamSlotCount(
				localInfo.FunctionParamTypes,
				types,
			)
			if err != nil {
				return "", err
			}
			hiddenSlots := sig.ParamSlots - explicitSlots
			if hiddenSlots < 0 ||
				(hiddenSlots > FnPtrEnvSlotCount && !localInfo.FunctionHandleValue) {
				return "", unsupportedFunctionTypedCaptureAliasError(
					init.At,
					name,
					init.Name,
				)
			}
			if hiddenSlots > 0 && !allowCapturedAlias {
				return "", unsupportedFunctionTypedCaptureAliasError(
					init.At,
					name,
					init.Name,
				)
			}
			validationSig.ParamTypes = append(
				[]string(nil),
				localInfo.FunctionParamTypes...)
			validationSig.ParamOwnership = append(
				[]string(nil),
				localInfo.FunctionParamOwnership...)
			validationSig.ReturnType = localInfo.FunctionReturnType
			validationSig.ReturnOwnership = localInfo.FunctionReturnOwnership
		}
		if err := validateFunctionTypeSymbolSignature(
			name,
			declared,
			validationSig,
			module,
			imports,
			init.At,
		); err != nil {
			return "", err
		}
		if localInfo.Mutable {
			return "", nil
		}
		return localInfo.FunctionValue, nil
	}
	if globalInfo, ok := globals[init.Name]; ok {
		if !globalInfo.FunctionTypeValue || globalInfo.FunctionValue == "" {
			return "", unsupportedFunctionTypedLocalInitializerSourceError(
				init.At,
				name,
			)
		}
		sig, ok := funcs[globalInfo.FunctionValue]
		if !ok {
			return "", fmt.Errorf(
				"%s: unknown function symbol '%s'",
				frontend.FormatPos(init.At),
				globalInfo.FunctionValue,
			)
		}
		if sig.Generic {
			return "", genericError(init.At, init.Name, name)
		}
		if sig.ThrowsType != "" && declared.Throws == nil {
			return "", unsupportedThrowingFunctionTypedLocalInitializerError(
				init.At,
				init.Name,
				name,
			)
		}
		if err := validateFunctionTypeSymbolSignature(
			name,
			declared,
			sig,
			module,
			imports,
			init.At,
		); err != nil {
			return "", err
		}
		if globalInfo.Mutable {
			return "", nil
		}
		return globalInfo.FunctionValue, nil
	}
	resolved, err := resolveCheckedCallName(init.Name, funcs, module, imports, init.At)
	if err != nil {
		return "", unsupportedFunctionTypedLocalInitializerSourceError(init.At, name)
	}
	sig, ok := funcs[resolved]
	if !ok {
		return "", unsupportedFunctionTypedLocalInitializerSourceError(init.At, name)
	}
	if err := ensureFuncVisible(resolved, sig, module, init.At); err != nil {
		return "", err
	}
	if sig.Generic {
		return "", genericError(init.At, init.Name, name)
	}
	if sig.ThrowsType != "" && declared.Throws == nil {
		return "", unsupportedThrowingFunctionTypedLocalInitializerError(
			init.At,
			init.Name,
			name,
		)
	}
	if err := validateFunctionTypeSymbolSignature(
		name,
		declared,
		sig,
		module,
		imports,
		init.At,
	); err != nil {
		return "", err
	}
	return resolved, nil
}

func validateFunctionTypeClosurePointerBinding(
	name string,
	declared frontend.TypeRef,
	init *frontend.IdentExpr,
	localInfo LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	genericError func(frontend.Position, string, string) error,
) (string, error) {
	if genericError == nil {
		genericError = unsupportedGenericFunctionTypedLocalInitializerError
	}
	sig, ok := funcs[localInfo.FunctionValue]
	if !ok {
		return "", fmt.Errorf(
			"%s: unknown function symbol '%s'",
			frontend.FormatPos(init.At),
			localInfo.FunctionValue,
		)
	}
	if localInfo.GenericFunctionValue || sig.Generic {
		return "", genericError(init.At, init.Name, name)
	}
	if sig.ThrowsType != "" {
		return "", unsupportedThrowingFunctionTypedLocalInitializerError(
			init.At,
			init.Name,
			name,
		)
	}
	visibleSig := sig
	if len(localInfo.FunctionCaptures) > 0 {
		captureSlots, err := functionCaptureSlotCount(localInfo.FunctionCaptures, types)
		if err != nil {
			return "", err
		}
		if captureSlots < 1 {
			return "", unsupportedFunctionTypedStorageCaptureError(
				init.At,
				name,
				captureSlots,
			)
		}
		if captureSlots > FnPtrEnvSlotCount {
			if _, _, err := requireCallableContractForOversizedCaptures(
				init.At,
				name,
				localInfo.FunctionCaptures,
				localInfo.CallableContract,
				types,
			); err != nil {
				return "", err
			}
		}
		paramTypes, returnType, _, err := functionTypeRefSignatureAndEffects(
			declared,
			module,
			imports,
		)
		if err != nil {
			return "", err
		}
		explicitSlots, err := functionParamSlotCount(paramTypes, types)
		if err != nil {
			return "", err
		}
		if sig.ParamSlots-explicitSlots != captureSlots {
			return "", unsupportedFunctionTypedCaptureAliasError(
				init.At,
				name,
				init.Name,
			)
		}
		visibleSig.ParamTypes = paramTypes
		visibleSig.ParamOwnership = functionTypeRefParamOwnership(declared)
		visibleSig.ParamSlots = explicitSlots
		visibleSig.ReturnType = returnType
	}
	if err := validateFunctionTypeSymbolSignature(
		name,
		declared,
		visibleSig,
		module,
		imports,
		init.At,
	); err != nil {
		return "", err
	}
	return localInfo.FunctionValue, nil
}

func validateFunctionTypeClosurePointerAssignment(
	targetName string,
	targetInfo LocalInfo,
	init *frontend.IdentExpr,
	sourceInfo LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	boundary callableEscapeBoundary,
) (string, error) {
	sig, ok := funcs[sourceInfo.FunctionValue]
	if !ok {
		return "", fmt.Errorf(
			"%s: unknown function symbol '%s'",
			frontend.FormatPos(init.At),
			sourceInfo.FunctionValue,
		)
	}
	if sourceInfo.GenericFunctionValue || sig.Generic {
		return "", unsupportedGenericFunctionTypedAssignmentError(
			init.At,
			init.Name,
			targetName,
		)
	}
	if sig.ThrowsType != "" {
		return "", unsupportedThrowingFunctionTypedAssignmentError(
			init.At,
			init.Name,
			targetName,
		)
	}
	visibleSig := sig
	if len(sourceInfo.FunctionCaptures) > 0 {
		captureSlots, err := functionCaptureSlotCount(
			sourceInfo.FunctionCaptures,
			types,
		)
		if err != nil {
			return "", err
		}
		if captureSlots < 1 {
			return "", unsupportedFunctionTypedStorageCaptureError(
				init.At,
				targetName,
				captureSlots,
			)
		}
		if captureSlots > FnPtrEnvSlotCount {
			if _, _, err := requireCallableContractForOversizedCaptures(
				init.At,
				targetName,
				sourceInfo.FunctionCaptures,
				sourceInfo.CallableContract,
				types,
			); err != nil {
				return "", err
			}
		}
		explicitSlots, err := functionParamSlotCount(
			targetInfo.FunctionParamTypes,
			types,
		)
		if err != nil {
			return "", err
		}
		if sig.ParamSlots-explicitSlots != captureSlots {
			return "", unsupportedFunctionTypedCaptureAliasError(
				init.At,
				targetName,
				init.Name,
			)
		}
		visibleSig.ParamTypes = append([]string(nil), targetInfo.FunctionParamTypes...)
		visibleSig.ParamOwnership = append(
			[]string(nil),
			targetInfo.FunctionParamOwnership...)
		visibleSig.ParamSlots = explicitSlots
		visibleSig.ReturnType = targetInfo.FunctionReturnType
		visibleSig.ReturnOwnership = targetInfo.FunctionReturnOwnership
	}
	if err := validateFunctionInfoAssignable(targetName, targetInfo, visibleSig, init.At); err != nil {
		return "", err
	}
	return sourceInfo.FunctionValue, nil
}

func validateFunctionTypedAssignmentValue(
	targetName string,
	targetInfo LocalInfo,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	pos frontend.Position,
	allowCapturedLocalStorage bool,
	boundary callableEscapeBoundary,
) error {
	switch v := value.(type) {
	case *frontend.ClosureExpr:
		if err := validateFunctionTypedClosureAssignment(
			targetName,
			targetInfo,
			v,
			locals,
			funcs,
			types,
			module,
			imports,
			boundary,
			pos,
		); err != nil {
			return err
		}
		if allowCapturedLocalStorage && len(v.Captures) > 0 {
			captureSlots, err := functionCaptureSlotCount(v.Captures, types)
			if err != nil {
				return err
			}
			if captureSlots > FnPtrEnvSlotCount {
				contract, _ := closureCallableContract(v, funcs, module)
				if _, _, err := requireCallableContractForOversizedCaptures(
					v.At,
					targetName,
					v.Captures,
					contract,
					types,
				); err != nil {
					return err
				}
				return nil
			}
		}
		if !allowCapturedLocalStorage && len(v.Captures) > 0 {
			return unsupportedGlobalFunctionCaptureStorageError(v.At, targetName)
		}
		return nil
	case *frontend.CallExpr:
		return validateFunctionTypedReturnCallAssignment(
			targetName,
			targetInfo,
			v,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			allowCapturedLocalStorage,
		)
	case *frontend.FieldAccessExpr:
		fieldInfo, ok, err := resolveFunctionFieldArgument(v, locals)
		if err != nil {
			return err
		}
		if ok && !allowCapturedLocalStorage && (len(
			fieldInfo.FunctionCaptures,
		) > 0 || len(
			fieldInfo.FunctionEscapeCaptures,
		) > 0) {
			return unsupportedGlobalFunctionCaptureStorageError(v.At, targetName)
		}
		if ok &&
			!allowCapturedLocalStorage &&
			fieldInfo.FunctionValue ==
				"" &&
			functionFieldInfoHasTargetSet(

				fieldInfo,
			) {
			if fieldInfo.FunctionParamName != "" {
				return unsupportedGlobalFunctionParameterStorageError(
					v.At,
					targetName,
					fieldInfo.FunctionParamName,
				)
			}
			return unsupportedGlobalFunctionCaptureStorageError(v.At, targetName)
		}
		if ok && fieldInfo.FunctionValue == "" && functionFieldInfoHasTargetSet(
			fieldInfo,
		) && allowCapturedLocalStorage {
			fieldSig, err := functionFieldInfoSig(fieldInfo)
			if err != nil {
				return err
			}
			return validateFunctionInfoAssignable(
				targetName,
				targetInfo,
				fieldSig,
				v.At,
			)
		}
		if !ok || fieldInfo.FunctionValue == "" {
			if _, globalSig, globalOK, err := resolveFunctionTypedGlobalFieldAccess(
				v,
				globals,
				funcs,
			); err != nil {
				return err
			} else if globalOK {
				return validateFunctionInfoAssignable(targetName, targetInfo, globalSig, v.At)
			}
			return unsupportedFunctionTypedAssignmentSourceError(v.At, targetName)
		}
		fieldSig, err := functionFieldInfoSig(fieldInfo)
		if err != nil {
			return err
		}
		return validateFunctionInfoAssignable(targetName, targetInfo, fieldSig, v.At)
	}
	id, ok := value.(*frontend.IdentExpr)
	if !ok {
		return unsupportedFunctionTypedAssignmentSourceError(value.Pos(), targetName)
	}
	if sourceInfo, ok := locals[id.Name]; ok {
		if !allowCapturedLocalStorage &&
			(len(sourceInfo.FunctionCaptures) > 0 || len(sourceInfo.FunctionEscapeCaptures) > 0) {
			return unsupportedGlobalFunctionCaptureStorageError(id.At, targetName)
		}
		if !allowCapturedLocalStorage && sourceInfo.FunctionTypeValue &&
			sourceInfo.FunctionValue == "" {
			paramName := sourceInfo.FunctionParamName
			if paramName == "" {
				paramName = id.Name
			}
			return unsupportedGlobalFunctionParameterStorageError(
				id.At,
				targetName,
				paramName,
			)
		}
		if !sourceInfo.FunctionTypeValue && sourceInfo.FunctionValue != "" {
			if _, err := validateFunctionTypeClosurePointerAssignment(
				targetName,
				targetInfo,
				id,
				sourceInfo,
				funcs,
				types,
				boundary,
			); err != nil {
				return err
			}
			return nil
		}
		if sourceInfo.FunctionTypeValue && sourceInfo.FunctionValue == "" &&
			allowCapturedLocalStorage {
			sourceSig, err := buildInterfaceFuncSig(targetName, funcSigSpec{
				ParamTypes: append(
					[]string(nil),
					sourceInfo.FunctionParamTypes...),
				ParamOwnership: append(
					[]string(nil),
					sourceInfo.FunctionParamOwnership...),
				ReturnType:          sourceInfo.FunctionReturnType,
				ReturnOwnership:     sourceInfo.FunctionReturnOwnership,
				ThrowsType:          sourceInfo.FunctionThrowsType,
				ReturnRegionParam:   regionNone,
				ReturnResourceParam: regionNone,
				Effects: append(
					[]string(nil),
					sourceInfo.FunctionEffects...),
			}, types)
			if err != nil {
				return err
			}
			return validateFunctionInfoAssignable(
				targetName,
				targetInfo,
				sourceSig,
				id.At,
			)
		}
		if !sourceInfo.FunctionTypeValue || sourceInfo.FunctionValue == "" {
			return unsupportedFunctionTypedAssignmentSourceError(id.At, targetName)
		}
		sourceSig, err := buildInterfaceFuncSig(targetName, funcSigSpec{
			ParamTypes: append(
				[]string(nil),
				sourceInfo.FunctionParamTypes...),
			ParamOwnership: append(
				[]string(nil),
				sourceInfo.FunctionParamOwnership...),
			ReturnType:          sourceInfo.FunctionReturnType,
			ReturnOwnership:     sourceInfo.FunctionReturnOwnership,
			ThrowsType:          sourceInfo.FunctionThrowsType,
			ReturnRegionParam:   regionNone,
			ReturnResourceParam: regionNone,
			Effects:             append([]string(nil), sourceInfo.FunctionEffects...),
		}, types)
		if err != nil {
			return err
		}
		return validateFunctionInfoAssignable(targetName, targetInfo, sourceSig, id.At)
	}
	if globalInfo, ok := globals[id.Name]; ok {
		if !globalInfo.FunctionTypeValue || globalInfo.FunctionValue == "" {
			return unsupportedFunctionTypedAssignmentSourceError(id.At, targetName)
		}
		sig, ok := funcs[globalInfo.FunctionValue]
		if !ok {
			return fmt.Errorf(
				"%s: unknown function symbol '%s'",
				frontend.FormatPos(id.At),
				globalInfo.FunctionValue,
			)
		}
		if sig.Generic {
			return unsupportedGenericFunctionTypedAssignmentError(
				pos,
				id.Name,
				targetName,
			)
		}
		return validateFunctionInfoAssignable(targetName, targetInfo, sig, id.At)
	}
	resolved, err := resolveCheckedCallName(id.Name, funcs, module, imports, id.At)
	if err != nil {
		return unsupportedFunctionTypedAssignmentSourceError(id.At, targetName)
	}
	sig, ok := funcs[resolved]
	if !ok {
		return unsupportedFunctionTypedAssignmentSourceError(id.At, targetName)
	}
	if err := ensureFuncVisible(resolved, sig, module, id.At); err != nil {
		return err
	}
	if sig.Generic {
		return unsupportedGenericFunctionTypedAssignmentError(pos, id.Name, targetName)
	}
	if err := validateFunctionInfoAssignable(targetName, targetInfo, sig, id.At); err != nil {
		return err
	}
	id.Name = resolved
	return nil
}

func allowCapturedGlobalFunctionSnapshot(
	value frontend.Expr,
	locals map[string]LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	state *regionState,
) (bool, error) {
	if closure, ok := value.(*frontend.ClosureExpr); ok {
		if err := rejectMutableGlobalFunctionCaptures(closure.Captures, locals); err != nil {
			return false, err
		}
		if err := rejectBorrowedFunctionCaptures(closure.Captures, state); err != nil {
			return false, err
		}
		contract, _ := closureCallableContract(closure, funcs, module)
		if _, _, err := requireCallableContractForOversizedCaptures(
			closure.At,
			callbackArgumentName(value),
			closure.Captures,
			contract,
			types,
		); err != nil {
			return false, err
		}
		return true, nil
	}
	if field, ok := value.(*frontend.FieldAccessExpr); ok {
		fieldInfo, found, err := resolveFunctionFieldArgument(field, locals)
		if err != nil || !found {
			return false, err
		}
		return allowFunctionFieldGlobalSnapshot(
			fieldInfo,
			value.Pos(),
			locals,
			types,
			state,
		)
	}
	id, ok := value.(*frontend.IdentExpr)
	if !ok {
		return false, nil
	}
	source, ok := locals[id.Name]
	if !ok {
		return false, nil
	}
	if source.FunctionParamName != "" || source.FunctionValue == "" {
		return false, nil
	}
	if !source.FunctionTypeValue &&
		len(source.FunctionCaptures) > 0 &&
		len(source.FunctionEscapeCaptures) == 0 {
		if err := rejectMutableGlobalFunctionCaptures(source.FunctionCaptures, locals); err != nil {
			return false, err
		}
		if err := rejectBorrowedFunctionCaptures(source.FunctionCaptures, state); err != nil {
			return false, err
		}
		captureSlots, err := functionCaptureSlotCount(source.FunctionCaptures, types)
		if err != nil {
			return false, err
		}
		if captureSlots < 1 {
			return false, nil
		}
		if captureSlots > FnPtrEnvSlotCount {
			if _, _, err := requireCallableContractForOversizedCaptures(
				id.At,
				id.Name,
				source.FunctionCaptures,
				source.CallableContract,
				types,
			); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	if source.FunctionTypeValue &&
		source.FunctionDirectSnapshotAlias &&
		len(source.FunctionCaptures) > 0 &&
		len(source.FunctionEscapeCaptures) == 0 {
		if err := rejectMutableGlobalFunctionCaptures(source.FunctionCaptures, locals); err != nil {
			return false, err
		}
		if err := rejectBorrowedFunctionCaptures(source.FunctionCaptures, state); err != nil {
			return false, err
		}
		captureSlots, err := functionCaptureSlotCount(source.FunctionCaptures, types)
		if err != nil {
			return false, err
		}
		if captureSlots < 1 {
			return false, nil
		}
		if captureSlots > FnPtrEnvSlotCount {
			if _, _, err := requireCallableContractForOversizedCaptures(
				id.At,
				id.Name,
				source.FunctionCaptures,
				source.CallableContract,
				types,
			); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	if source.FunctionTypeValue &&
		source.FunctionReturnSnapshotAlias &&
		len(source.FunctionCaptures) == 0 &&
		len(source.FunctionEscapeCaptures) > 0 {
		if err := rejectMutableGlobalFunctionCaptures(source.FunctionEscapeCaptures, locals); err != nil {
			return false, err
		}
		if err := rejectBorrowedFunctionCaptures(source.FunctionEscapeCaptures, state); err != nil {
			return false, err
		}
		captureSlots, err := functionCaptureSlotCount(
			source.FunctionEscapeCaptures,
			types,
		)
		if err != nil {
			return false, err
		}
		if captureSlots < 1 {
			return false, nil
		}
		if captureSlots > FnPtrEnvSlotCount {
			if _, _, err := requireCallableContractForOversizedCaptures(
				id.At,
				id.Name,
				source.FunctionEscapeCaptures,
				source.CallableContract,
				types,
			); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	return false, nil
}

func rejectBorrowedFunctionCaptures(
	captures []frontend.ClosureCapture,
	state *regionState,
) error {
	if state == nil {
		return nil
	}
	for _, capture := range captures {
		for path, regionID := range state.regionVars {
			if path != capture.Name && !ownershipPathPrefix(capture.Name, path) {
				continue
			}
			if _, borrowed := state.borrowedParamOwner(regionID); !borrowed {
				continue
			}
			name := path
			if name == "" {
				name = capture.Name
			}
			return lifetimeDiagnosticf(
				capture.At,
				"borrowed local '%s' cannot escape via function capture",
				name,
			)
		}
	}
	return nil
}

func rejectMutableGlobalFunctionCaptures(
	captures []frontend.ClosureCapture,
	locals map[string]LocalInfo,
) error {
	for _, capture := range captures {
		if capture.Mutable {
			return unsupportedGlobalFunctionMutableCaptureStorageError(
				capture.At,
				capture.Name,
			)
		}
		if local, ok := locals[capture.Name]; ok && local.Mutable {
			return unsupportedGlobalFunctionMutableCaptureStorageError(
				capture.At,
				capture.Name,
			)
		}
	}
	return nil
}

func allowFunctionFieldGlobalSnapshot(
	info FunctionFieldInfo,
	pos frontend.Position,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) (bool, error) {
	if info.FunctionParamName != "" || info.FunctionValue == "" {
		return false, nil
	}
	captures := info.FunctionEscapeCaptures
	if !info.FunctionReturnSnapshotAlias && info.FunctionDirectSnapshotAlias {
		captures = info.FunctionCaptures
	}
	if !info.FunctionReturnSnapshotAlias && !info.FunctionDirectSnapshotAlias {
		return false, nil
	}
	if len(captures) == 0 {
		return false, nil
	}
	if info.FunctionReturnSnapshotAlias && len(info.FunctionCaptures) != 0 {
		return false, nil
	}
	if !info.FunctionReturnSnapshotAlias && len(info.FunctionEscapeCaptures) != 0 {
		return false, nil
	}
	if err := rejectMutableGlobalFunctionCaptures(captures, locals); err != nil {
		return false, err
	}
	if err := rejectBorrowedFunctionCaptures(captures, state); err != nil {
		return false, err
	}
	captureSlots, err := functionCaptureSlotCount(captures, types)
	if err != nil {
		return false, err
	}
	if captureSlots < 1 {
		return false, nil
	}
	if captureSlots > FnPtrEnvSlotCount {
		if _, _, err := requireCallableContractForOversizedCaptures(
			pos,
			callbackArgumentName(&frontend.IdentExpr{At: pos, Name: info.FunctionValue}),
			captures,
			info.CallableContract,
			types,
		); err != nil {
			return false, err
		}
	}
	return true, nil
}

func unsupportedGlobalFunctionCaptureStorageError(
	pos frontend.Position,
	targetName string,
) error {
	return lifetimeDiagnosticf(
		pos,
		("captured function value cannot be stored in global " +
			"function-typed value '%s'; global escape requires a direct " +
			"fnptr snapshot with known captures and bounded environment " +
			"slots"),
		targetName,
	)
}

func unsupportedGlobalFunctionMutableCaptureStorageError(
	pos frontend.Position,
	captureName string,
) error {
	return lifetimeDiagnosticf(
		pos,
		("global-escaped function value captures mutable local '%s'; " +
			"mutable by-reference captures require a proven lifetime and " +
			"synchronization model"),
		captureName,
	)
}

func unsupportedGlobalFunctionParameterStorageError(
	pos frontend.Position,
	targetName, paramName string,
) error {
	return lifetimeDiagnosticf(
		pos,
		("function-typed parameter '%s' cannot be stored in global " +
			"function-typed value '%s'; global escape requires a direct " +
			"fnptr snapshot with known captures and bounded environment " +
			"slots"),
		paramName,
		targetName,
	)
}

func functionParamNameForParam(name string, functionTypeValue bool) string {
	if functionTypeValue {
		return name
	}
	return ""
}

func functionAssignmentMetadata(
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) (string, []frontend.ClosureCapture, []frontend.ClosureCapture, string) {
	switch v := value.(type) {
	case *frontend.ClosureExpr:
		return closureFunctionValueName(
				v,
				funcs,
				module,
			), append(
				[]frontend.ClosureCapture(nil),
				v.Captures...,
			), nil, ""
	case *frontend.CallExpr:
		if callSig, ok := funcs[v.Name]; ok {
			return callSig.ReturnFunctionSymbol, nil, append(
				[]frontend.ClosureCapture(nil),
				callSig.ReturnFunctionCaptures...,
			), callSig.ReturnFunctionParamName
		}
	case *frontend.FieldAccessExpr:
		if fieldInfo, ok, err := resolveFunctionFieldArgument(v, locals); err == nil && ok {
			return fieldInfo.FunctionValue, append(
					[]frontend.ClosureCapture(nil),
					fieldInfo.FunctionCaptures...,
				), append(
					[]frontend.ClosureCapture(nil),
					fieldInfo.FunctionEscapeCaptures...,
				), fieldInfo.FunctionParamName
		}
		if globalInfo, _, ok, err := resolveFunctionTypedGlobalFieldAccess(
			v,
			globals,
			funcs,
		); err == nil && ok {
			return globalInfo.FunctionValue, nil, nil, ""
		}
	case *frontend.IdentExpr:
		if sourceInfo, ok := locals[v.Name]; ok {
			paramName := sourceInfo.FunctionParamName
			if paramName == "" && sourceInfo.FunctionTypeValue && sourceInfo.FunctionValue == "" {
				paramName = v.Name
			}
			return sourceInfo.FunctionValue, append(
					[]frontend.ClosureCapture(nil),
					sourceInfo.FunctionCaptures...,
				), append(
					[]frontend.ClosureCapture(nil),
					sourceInfo.FunctionEscapeCaptures...,
				), paramName
		}
		if globalInfo, ok := globals[v.Name]; ok {
			return globalInfo.FunctionValue, nil, nil, ""
		}
		if resolved, err := resolveCheckedCallName(v.Name, funcs, module, imports, v.At); err == nil {
			return resolved, nil, nil, ""
		}
	}
	return "", nil, nil, ""
}

func functionDirectSnapshotAliasForExpr(
	value frontend.Expr,
	locals map[string]LocalInfo,
) bool {
	switch v := value.(type) {
	case *frontend.ClosureExpr:
		return len(v.Captures) > 0
	case *frontend.IdentExpr:
		source, ok := locals[v.Name]
		return ok && source.FunctionDirectSnapshotAlias
	case *frontend.FieldAccessExpr:
		fieldInfo, ok, err := resolveFunctionFieldArgument(v, locals)
		return err == nil && ok && fieldInfo.FunctionDirectSnapshotAlias
	default:
		return false
	}
}

func functionSymbolTouchesMutableGlobals(name string, funcs map[string]FuncSig) bool {
	if name == "" {
		return false
	}
	if sig, ok := funcs[name]; ok {
		return sig.TouchesMutableGlobals
	}
	return false
}

func functionFieldInfoTouchesMutableGlobals(
	info FunctionFieldInfo,
	funcs map[string]FuncSig,
) bool {
	return info.FunctionTouchesMutableGlobals ||
		functionSymbolTouchesMutableGlobals(info.FunctionValue, funcs)
}

func functionAssignmentValueTouchesMutableGlobals(
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	switch v := value.(type) {
	case *frontend.ClosureExpr:
		return functionSymbolTouchesMutableGlobals(closureFunctionValueName(v, funcs, module), funcs), nil
	case *frontend.CallExpr:
		if resolved, err := resolveCheckedCallName(v.Name, funcs, module, imports, v.At); err == nil {
			v.Name = resolved
		}
		callSig, ok := funcs[v.Name]
		if !ok || !callSig.ReturnFunctionType {
			return false, nil
		}
		if callSig.ReturnFunctionTouchesMutableGlobals || functionSymbolTouchesMutableGlobals(
			callSig.ReturnFunctionSymbol,
			funcs,
		) {
			return true, nil
		}
		if callSig.ReturnFunctionParamName == "" {
			return false, nil
		}
		returnInfo, found, err := functionTypedReturnParamRefMetadata(
			callSig,
			callSig.ReturnFunctionParamName,
			v,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil || !found {
			return false, err
		}
		return functionFieldInfoTouchesMutableGlobals(returnInfo, funcs), nil
	case *frontend.FieldAccessExpr:
		if fieldInfo, ok, err := resolveFunctionFieldArgument(v, locals); err != nil {
			return false, err
		} else if ok {
			return functionFieldInfoTouchesMutableGlobals(fieldInfo, funcs), nil
		}
		if globalInfo, _, ok, err := resolveFunctionTypedGlobalFieldAccess(
			v,
			globals,
			funcs,
		); err != nil {
			return false, err
		} else if ok {
			return functionSymbolTouchesMutableGlobals(globalInfo.FunctionValue, funcs), nil
		}
	case *frontend.IdentExpr:
		if sourceInfo, ok := locals[v.Name]; ok {
			return sourceInfo.FunctionTouchesMutableGlobals || functionSymbolTouchesMutableGlobals(
				sourceInfo.FunctionValue,
				funcs,
			), nil
		}
		if globalInfo, ok := globals[v.Name]; ok {
			return functionSymbolTouchesMutableGlobals(globalInfo.FunctionValue, funcs), nil
		}
		if resolved, err := resolveCheckedCallName(v.Name, funcs, module, imports, v.At); err == nil {
			return functionSymbolTouchesMutableGlobals(resolved, funcs), nil
		}
	}
	return false, nil
}

func functionAssignmentMetadataWithReturnParamRefs(
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, []frontend.ClosureCapture, []frontend.ClosureCapture, string, error) {
	functionValue, captures, escapeCaptures, functionParamName := functionAssignmentMetadata(
		value,
		locals,
		globals,
		funcs,
		module,
		imports,
	)
	call, ok := value.(*frontend.CallExpr)
	if !ok {
		return functionValue, captures, escapeCaptures, functionParamName, nil
	}
	if resolved, err := resolveCheckedCallName(
		call.Name,
		funcs,
		module,
		imports,
		call.At,
	); err == nil {
		call.Name = resolved
	}
	callSig, ok := funcs[call.Name]
	if !ok || callSig.ReturnFunctionParamName == "" {
		if ok && callSig.ReturnFunctionType && callSig.ReturnFunctionSymbol == "" {
			fallbackValue,
				fallbackCaptures,
				fallbackEscapeCaptures,
				fallbackParamName,
				err := functionTypedReturnUnknownParamCaptureMetadata(

				callSig,

				call,

				locals,

				globals,

				funcs,

				types,

				module,

				imports,
			)
			if err != nil {
				return functionValue, captures, escapeCaptures, functionParamName, err
			}
			if len(fallbackCaptures) > 0 || len(fallbackEscapeCaptures) > 0 {
				if fallbackValue != "" {
					functionValue = fallbackValue
				}
				captures = append([]frontend.ClosureCapture(nil), fallbackCaptures...)
				escapeCaptures = append(escapeCaptures, fallbackEscapeCaptures...)
				functionParamName = fallbackParamName
			}
		}
		return functionValue, captures, escapeCaptures, functionParamName, nil
	}
	returnInfo, found, err := functionTypedReturnParamRefMetadata(
		callSig,
		callSig.ReturnFunctionParamName,
		call,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil || !found {
		return functionValue, captures, escapeCaptures, functionParamName, err
	}
	if returnInfo.FunctionValue != "" {
		functionValue = returnInfo.FunctionValue
	}
	functionParamName = returnInfo.FunctionParamName
	captures = append([]frontend.ClosureCapture(nil), returnInfo.FunctionCaptures...)
	escapeCaptures = append(escapeCaptures, returnInfo.FunctionEscapeCaptures...)
	return functionValue, captures, escapeCaptures, functionParamName, nil
}

func functionTypedReturnUnknownParamCaptureMetadata(
	callSig FuncSig,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, []frontend.ClosureCapture, []frontend.ClosureCapture, string, error) {
	functionValue := ""
	var captures []frontend.ClosureCapture
	var escapeCaptures []frontend.ClosureCapture
	functionParamName := ""
	for i, functionParam := range callSig.ParamFunctionTypes {
		if !functionParam || i >= len(call.Args) {
			continue
		}
		argCaptures, argEscapeCaptures, err := functionTypedCallArgumentCaptureMetadata(
			callSig,
			i,
			call.Args[i],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return "", nil, nil, "", err
		}
		if len(argCaptures) == 0 && len(argEscapeCaptures) == 0 {
			continue
		}
		argValue, _, _, argParamName := functionAssignmentMetadata(
			call.Args[i],
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if functionValue == "" {
			functionValue = argValue
		}
		if functionParamName == "" {
			functionParamName = argParamName
		}
		captures = append(captures, argCaptures...)
		escapeCaptures = append(escapeCaptures, argEscapeCaptures...)
	}
	return functionValue, captures, escapeCaptures, functionParamName, nil
}

func updateFunctionTypedLocalAssignmentMetadata(
	name string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	localInfo, ok := locals[name]
	if !ok {
		return nil
	}
	functionValue,
		captures,
		escapeCaptures,
		functionParamName,
		err := functionAssignmentMetadataWithReturnParamRefs(

		value,

		locals,

		globals,

		funcs,

		types,

		module,

		imports,
	)
	if err != nil {
		return err
	}
	escapeKind, handleValue, err := functionAssignmentEscapeMetadata(
		value,
		locals,
		funcs,
		types,
		module,
		imports,
		callableBoundaryLocal,
	)
	if err != nil {
		return err
	}
	callableContract, err := functionAssignmentCallableContract(
		value,
		locals,
		funcs,
		module,
		imports,
	)
	if err != nil {
		return err
	}
	touchesMutableGlobals, err := functionAssignmentValueTouchesMutableGlobals(
		value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return err
	}
	localInfo.FunctionValue = functionValue
	localInfo.FunctionParamName = functionParamName
	localInfo.FunctionCaptures = captures
	localInfo.FunctionEscapeCaptures = escapeCaptures
	localInfo.FunctionTouchesMutableGlobals = touchesMutableGlobals
	localInfo.FunctionReturnSnapshotAlias = isFunctionReturnSnapshotAlias(
		value,
		funcs,
		captures,
		escapeCaptures,
		functionParamName,
	)
	localInfo.FunctionDirectSnapshotAlias = functionDirectSnapshotAliasForExpr(
		value,
		locals,
	)
	localInfo.FunctionEscapeKind = escapeKind
	localInfo.FunctionHandleValue = handleValue
	localInfo.CallableContract = cloneCallableContract(callableContract)
	locals[name] = localInfo
	return nil
}

func functionAssignmentEscapeMetadata(
	value frontend.Expr,
	locals map[string]LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	boundary callableEscapeBoundary,
) (CallableEscapeKind, bool, error) {
	switch v := value.(type) {
	case *frontend.ClosureExpr:
		if len(v.Captures) == 0 {
			return "", false, nil
		}
		captureSlots, err := functionCaptureSlotCount(v.Captures, types)
		if err != nil {
			return "", false, err
		}
		if captureSlots > FnPtrEnvSlotCount {
			contract, _ := closureCallableContract(v, funcs, module)
			return requireCallableContractForOversizedCaptures(
				v.At,
				callbackArgumentName(v),
				v.Captures,
				contract,
				types,
			)
		}
	case *frontend.IdentExpr:
		if source, ok := locals[v.Name]; ok {
			return source.FunctionEscapeKind, source.FunctionHandleValue, nil
		}
	case *frontend.FieldAccessExpr:
		fieldInfo, ok, err := resolveFunctionFieldArgument(v, locals)
		if err != nil {
			return "", false, err
		}
		if ok {
			return fieldInfo.FunctionEscapeKind, fieldInfo.FunctionHandleValue, nil
		}
	case *frontend.CallExpr:
		resolved, err := resolveCheckedCallName(v.Name, funcs, module, imports, v.At)
		if err != nil {
			return "", false, nil
		}
		if callSig, ok := funcs[resolved]; ok && callSig.ReturnFunctionHandleValue {
			return callSig.ReturnFunctionEscapeKind, callSig.ReturnFunctionHandleValue, nil
		}
	}
	return "", false, nil
}

func functionAssignmentCallableContract(
	value frontend.Expr,
	locals map[string]LocalInfo,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) (*CallableValueContractV1, error) {
	switch v := value.(type) {
	case *frontend.ClosureExpr:
		contract, _ := closureCallableContract(v, funcs, module)
		return cloneCallableContract(contract), nil
	case *frontend.IdentExpr:
		if source, ok := locals[v.Name]; ok {
			return cloneCallableContract(source.CallableContract), nil
		}
	case *frontend.FieldAccessExpr:
		fieldInfo, ok, err := resolveFunctionFieldArgument(v, locals)
		if err != nil || !ok {
			return nil, err
		}
		return cloneCallableContract(fieldInfo.CallableContract), nil
	case *frontend.CallExpr:
		resolved, err := resolveCheckedCallName(v.Name, funcs, module, imports, v.At)
		if err != nil {
			return nil, nil
		}
		callSig, ok := funcs[resolved]
		if !ok || !callSig.ReturnFunctionType {
			return nil, nil
		}
		contract, err := ProjectFunctionContractV1(resolved, callSig)
		if err != nil {
			return nil, err
		}
		return cloneCallableContract(contract.Result.Callable), nil
	}
	return nil, nil
}

func isFunctionReturnSnapshotAlias(
	value frontend.Expr,
	funcs map[string]FuncSig,
	captures []frontend.ClosureCapture,
	escapeCaptures []frontend.ClosureCapture,
	functionParamName string,
) bool {
	call, ok := value.(*frontend.CallExpr)
	if !ok {
		return false
	}
	callSig, ok := funcs[call.Name]
	return ok &&
		callSig.ReturnFunctionType &&
		callSig.ReturnFunctionParamName == "" &&
		len(captures) == 0 &&
		len(escapeCaptures) > 0 &&
		functionParamName == ""
}

func updateFunctionTypedFieldAssignmentMetadata(
	targetName string,
	targetInfo LocalInfo,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	parts := strings.Split(targetName, ".")
	if len(parts) < 2 {
		return nil
	}
	base := parts[0]
	fieldPath := strings.Join(parts[1:], ".")
	localInfo, ok := locals[base]
	if !ok {
		return nil
	}
	if localInfo.FunctionFields == nil {
		localInfo.FunctionFields = map[string]FunctionFieldInfo{}
	}
	functionValue,
		captures,
		escapeCaptures,
		functionParamName,
		err := functionAssignmentMetadataWithReturnParamRefs(

		value,

		locals,

		globals,

		funcs,

		types,

		module,

		imports,
	)
	if err != nil {
		return err
	}
	escapeKind, handleValue, err := functionAssignmentEscapeMetadata(
		value,
		locals,
		funcs,
		types,
		module,
		imports,
		callableBoundaryStructField,
	)
	if err != nil {
		return err
	}
	callableContract, err := functionAssignmentCallableContract(
		value,
		locals,
		funcs,
		module,
		imports,
	)
	if err != nil {
		return err
	}
	touchesMutableGlobals, err := functionAssignmentValueTouchesMutableGlobals(
		value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return err
	}
	localInfo.FunctionFields[fieldPath] = FunctionFieldInfo{
		FunctionValue:                 functionValue,
		FunctionParamName:             functionParamName,
		FunctionCaptures:              captures,
		FunctionEscapeCaptures:        escapeCaptures,
		FunctionTouchesMutableGlobals: touchesMutableGlobals,
		FunctionReturnSnapshotAlias: isFunctionReturnSnapshotAlias(
			value,
			funcs,
			captures,
			escapeCaptures,
			functionParamName,
		),
		FunctionDirectSnapshotAlias: functionDirectSnapshotAliasForExpr(value, locals),
		FunctionEscapeKind:          escapeKind,
		FunctionHandleValue:         handleValue,
		FunctionParamTypes: append(
			[]string(nil),
			targetInfo.FunctionParamTypes...),
		FunctionParamOwnership: append(
			[]string(nil),
			targetInfo.FunctionParamOwnership...),
		FunctionReturnType:      targetInfo.FunctionReturnType,
		FunctionReturnOwnership: targetInfo.FunctionReturnOwnership,
		FunctionThrowsType:      targetInfo.FunctionThrowsType,
		FunctionEffects: append(
			[]string(nil),
			targetInfo.FunctionEffects...),
		CallableContract: cloneCallableContract(callableContract),
	}
	locals[base] = localInfo
	return nil
}

func updateFunctionTypedStructFieldAssignmentMetadata(
	target frontend.Expr,
	targetType string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	base, fields, _, ok := splitFieldPath(target)
	if !ok || len(fields) == 0 {
		return nil
	}
	localInfo, ok := locals[base]
	if !ok || !localInfo.Mutable {
		return nil
	}
	fieldsForValue, err := functionFieldsFromReturnedStructExpr(
		targetType,
		value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return err
	}
	prefix := strings.Join(fields, ".")
	prefixWithDot := prefix + "."
	hadExisting := false
	for fieldName := range localInfo.FunctionFields {
		if fieldName == prefix || strings.HasPrefix(fieldName, prefixWithDot) {
			hadExisting = true
			break
		}
	}
	if len(fieldsForValue) == 0 && !hadExisting {
		return nil
	}
	updated := cloneFunctionFieldMap(localInfo.FunctionFields)
	if updated == nil {
		updated = map[string]FunctionFieldInfo{}
	}
	for fieldName := range updated {
		if fieldName == prefix || strings.HasPrefix(fieldName, prefixWithDot) {
			delete(updated, fieldName)
		}
	}
	for fieldName, fieldInfo := range fieldsForValue {
		updated[prefixWithDot+fieldName] = cloneFunctionFieldInfo(fieldInfo)
	}
	localInfo.FunctionFields = updated
	locals[base] = localInfo
	return nil
}

func updateEnumPayloadStructFieldAssignmentMetadata(
	target frontend.Expr,
	targetType string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	base, fields, _, ok := splitFieldPath(target)
	if !ok || len(fields) == 0 {
		return nil
	}
	localInfo, ok := locals[base]
	if !ok || !localInfo.Mutable {
		return nil
	}
	info, ok := types[targetType]
	if !ok {
		return nil
	}
	prefix := strings.Join(fields, ".")
	updates := map[string]FunctionFieldInfo{}
	switch info.Kind {
	case TypeEnum:
		payloads, err := enumPayloadFunctionsFromConstructor(
			info,
			value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if len(payloads) == 0 {
			payloads = enumPayloadFunctionsFromAlias(value, locals)
		}
		if len(payloads) == 0 {
			var err error
			payloads, err = enumPayloadFunctionsFromReturnCall(
				value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				targetType,
			)
			if err != nil {
				return err
			}
		}
		for payloadKey, payload := range payloads {
			updates[enumPayloadFieldKey(prefix, payloadKey)] = cloneFunctionFieldInfo(
				payload,
			)
		}
	case TypeStruct:
		fieldsForValue, err := enumPayloadFieldsFromReturnedStructExpr(
			targetType,
			value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		for fieldName, fieldInfo := range fieldsForValue {
			updates[prefix+"."+fieldName] = cloneFunctionFieldInfo(fieldInfo)
		}
	default:
		return nil
	}
	hadExisting := false
	for fieldName := range localInfo.EnumPayloadFields {
		if enumPayloadFieldMatchesPrefix(fieldName, prefix) {
			hadExisting = true
			break
		}
	}
	if len(updates) == 0 && !hadExisting {
		return nil
	}
	updated := cloneFunctionFieldMap(localInfo.EnumPayloadFields)
	if updated == nil {
		updated = map[string]FunctionFieldInfo{}
	}
	for fieldName := range updated {
		if enumPayloadFieldMatchesPrefix(fieldName, prefix) {
			delete(updated, fieldName)
		}
	}
	for fieldName, fieldInfo := range updates {
		updated[fieldName] = cloneFunctionFieldInfo(fieldInfo)
	}
	localInfo.EnumPayloadFields = updated
	locals[base] = localInfo
	return nil
}

func validateFunctionTypedClosureAssignment(
	targetName string,
	targetInfo LocalInfo,
	closure *frontend.ClosureExpr,
	locals map[string]LocalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	boundary callableEscapeBoundary,
	pos frontend.Position,
	contextOverride ...string,
) error {
	context := "function-typed assignment"
	if len(contextOverride) > 0 && contextOverride[0] != "" {
		context = contextOverride[0]
	}
	targetPhrase := functionTypedClosureAssignmentTargetPhrase(context, targetName)
	if closure == nil || closure.Decl == nil {
		return fmt.Errorf(
			"%s: %s must use a closure literal with a body",
			frontend.FormatPos(pos),
			targetPhrase,
		)
	}
	if len(closure.Decl.TypeParams) > 0 {
		return fmt.Errorf(
			"%s: generic closure literals are not supported for %s in this MVP",
			frontend.FormatPos(closure.At),
			targetPhrase,
		)
	}
	explicitParams := explicitClosureParams(closure)
	if len(explicitParams) != len(targetInfo.FunctionParamTypes) {
		return fmt.Errorf(
			"%s: %s parameter count mismatch: expected %d, got %d",
			frontend.FormatPos(closure.At),
			targetPhrase,
			len(targetInfo.FunctionParamTypes),
			len(explicitParams),
		)
	}
	paramTypes := make([]string, 0, len(explicitParams))
	for _, param := range explicitParams {
		typeName, err := resolveTypeName(&param.Type, module, imports)
		if err != nil {
			return err
		}
		paramTypes = append(paramTypes, typeName)
	}
	returnType, err := resolveTypeName(&closure.Decl.ReturnType, module, imports)
	if err != nil {
		return err
	}
	throwsType := ""
	if closure.Decl.HasThrows {
		throwsType, err = resolveTypeName(&closure.Decl.Throws, module, imports)
		if err != nil {
			return err
		}
	}
	closureEffects, err := normalizeEffects(closure.Decl.Uses, closure.Decl.Pos)
	if err != nil {
		return err
	}
	closureSig, err := buildInterfaceFuncSig(targetName, funcSigSpec{
		ParamTypes:          paramTypes,
		ParamOwnership:      paramDeclOwnership(explicitParams),
		ReturnType:          returnType,
		ReturnOwnership:     closure.Decl.ReturnOwnership,
		ThrowsType:          throwsType,
		ReturnRegionParam:   regionNone,
		ReturnResourceParam: regionNone,
		Effects:             closureEffects,
	}, types)
	if err != nil {
		return err
	}
	if err := validateFunctionInfoAssignableWithContext(
		targetName,
		targetInfo,
		closureSig,
		closure.At,
		context,
	); err != nil {
		return err
	}
	return configureClosureCaptures(
		closure,
		locals,
		funcs,
		types,
		module,
		boundary,
		true,
		functionTypedClosureCaptureBoundaryPhrase(context, targetName),
	)
}

func functionTypedClosureAssignmentTargetPhrase(context, targetName string) string {
	if context == "" || context == "function-typed assignment" {
		return fmt.Sprintf("function-typed assignment to '%s'", targetName)
	}
	return fmt.Sprintf("%s '%s'", context, targetName)
}

// ---- checker_function_types_b.go ----

func functionTypedClosureCaptureBoundaryPhrase(context, targetName string) string {
	if context == "callback argument" {
		return fmt.Sprintf("callback argument '%s'", targetName)
	}
	if targetName == "return" {
		return "function-typed return 'closure literal'"
	}
	if context == "" || context == "function-typed assignment" {
		return fmt.Sprintf("function-typed storage '%s'", targetName)
	}
	return fmt.Sprintf("%s '%s'", context, targetName)
}

func validateFunctionTypedReturnCallAssignment(
	targetName string,
	targetInfo LocalInfo,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	allowCapturedLocalStorage bool,
) error {
	resolvedCall, err := resolveCheckedCallName(
		call.Name,
		funcs,
		module,
		imports,
		call.At,
	)
	if err != nil {
		return unsupportedFunctionTypedAssignmentReturnCallSourceError(
			call.At,
			targetName,
			call.Name,
		)
	}
	call.Name = resolvedCall
	callSig, ok := funcs[resolvedCall]
	if !ok || !callSig.ReturnFunctionType {
		return unsupportedFunctionTypedAssignmentReturnCallSourceError(
			call.At,
			targetName,
			call.Name,
		)
	}
	if callSig.ReturnFunctionSymbol != "" {
		targetSig, ok := funcs[callSig.ReturnFunctionSymbol]
		if !ok {
			return fmt.Errorf(
				"%s: unknown returned function symbol '%s'",
				frontend.FormatPos(call.At),
				callSig.ReturnFunctionSymbol,
			)
		}
		if targetSig.Generic {
			return unsupportedGenericFunctionTypedAssignmentError(
				call.At,
				callSig.ReturnFunctionSymbol,
				targetName,
			)
		}
	}
	if !allowCapturedLocalStorage && len(callSig.ReturnFunctionCaptures) > 0 {
		if err := rejectMutableGlobalFunctionCaptures(callSig.ReturnFunctionCaptures, nil); err != nil {
			return err
		}
		captureSlots, err := functionCaptureSlotCount(
			callSig.ReturnFunctionCaptures,
			types,
		)
		if err != nil {
			return err
		}
		if captureSlots < 1 || captureSlots > FnPtrEnvSlotCount {
			return unsupportedFunctionTypedStorageCaptureError(
				call.At,
				targetName,
				captureSlots,
			)
		}
	}
	if !allowCapturedLocalStorage && callSig.ReturnFunctionParamName != "" {
		returnInfo, found, err := functionTypedReturnParamRefMetadata(
			callSig,
			callSig.ReturnFunctionParamName,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil || !found {
			return err
		}
		if returnInfo.FunctionParamName != "" {
			return unsupportedGlobalFunctionParameterStorageError(
				call.At,
				targetName,
				returnInfo.FunctionParamName,
			)
		}
		if len(returnInfo.FunctionCaptures) > 0 ||
			len(returnInfo.FunctionEscapeCaptures) > 0 {
			return unsupportedGlobalFunctionCaptureStorageError(call.At, targetName)
		}
		if returnInfo.FunctionValue == "" &&
			strings.Contains(callSig.ReturnFunctionParamName, "#") {
			return unsupportedGlobalFunctionParameterStorageError(
				call.At,
				targetName,
				callSig.ReturnFunctionParamName,
			)
		}
	}
	if !allowCapturedLocalStorage && callSig.ReturnFunctionSymbol == "" &&
		callSig.ReturnFunctionParamName == "" {
		for i, functionParam := range callSig.ParamFunctionTypes {
			if !functionParam || i >= len(call.Args) {
				continue
			}
			captured, err := functionTypedCallArgumentHasCaptures(
				callSig,
				i,
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if captured {
				return unsupportedGlobalFunctionCaptureStorageError(call.At, targetName)
			}
		}
	}
	returnedSig, err := buildInterfaceFuncSig(targetName, funcSigSpec{
		ParamTypes: append([]string(nil), callSig.ReturnFunctionParams...),
		ParamOwnership: append(
			[]string(nil),
			callSig.ReturnFunctionParamOwnership...),
		ReturnType:          callSig.ReturnFunctionReturn,
		ReturnOwnership:     callSig.ReturnFunctionReturnOwnership,
		ThrowsType:          callSig.ReturnFunctionThrows,
		ReturnRegionParam:   regionNone,
		ReturnResourceParam: regionNone,
		Effects:             append([]string(nil), callSig.ReturnFunctionEffects...),
	}, types)
	if err != nil {
		return err
	}
	return validateFunctionInfoAssignable(targetName, targetInfo, returnedSig, call.At)
}

func functionTypedCallArgumentHasCaptures(
	callSig FuncSig,
	index int,
	arg frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	captures, escapeCaptures, err := functionTypedCallArgumentCaptureMetadata(
		callSig,
		index,
		arg,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return false, err
	}
	return len(captures) > 0 || len(escapeCaptures) > 0, nil
}

func functionTypedReturnParamRefHasCaptures(
	callSig FuncSig,
	paramRef string,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	captures, escapeCaptures, err := functionTypedReturnParamRefCaptureMetadata(
		callSig,
		paramRef,
		call,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return false, err
	}
	return len(captures) > 0 || len(escapeCaptures) > 0, nil
}

func functionTypedReturnParamRefCaptureMetadata(
	callSig FuncSig,
	paramRef string,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]frontend.ClosureCapture, []frontend.ClosureCapture, error) {
	info, ok, err := functionTypedReturnParamRefMetadata(
		callSig,
		paramRef,
		call,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil || !ok {
		return nil, nil, err
	}
	return append(
			[]frontend.ClosureCapture(nil),
			info.FunctionCaptures...), append(
			[]frontend.ClosureCapture(nil),
			info.FunctionEscapeCaptures...), nil
}

func functionTypedReturnParamRefMetadata(
	callSig FuncSig,
	paramRef string,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (FunctionFieldInfo, bool, error) {
	if paramRef == "" {
		return FunctionFieldInfo{}, false, nil
	}
	for i, name := range callSig.ParamNames {
		if i >= len(call.Args) {
			continue
		}
		if name == paramRef {
			captures, escapeCaptures, err := functionTypedCallArgumentCaptureMetadata(
				callSig,
				i,
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return FunctionFieldInfo{}, false, err
			}
			functionValue, _, _, functionParamName := functionAssignmentMetadata(
				call.Args[i],
				locals,
				globals,
				funcs,
				module,
				imports,
			)
			if functionValue == "" {
				metadataValue, _, _, metadataParamName, err := functionAssignmentMetadataWithReturnParamRefs(
					call.Args[i],
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				)
				if err != nil {
					return FunctionFieldInfo{}, false, err
				}
				functionValue = metadataValue
				if functionParamName == "" {
					functionParamName = metadataParamName
				}
			}
			touchesMutableGlobals, err := functionAssignmentValueTouchesMutableGlobals(
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return FunctionFieldInfo{}, false, err
			}
			return FunctionFieldInfo{
				FunctionValue:                 functionValue,
				FunctionParamName:             functionParamName,
				FunctionCaptures:              captures,
				FunctionEscapeCaptures:        escapeCaptures,
				FunctionTouchesMutableGlobals: touchesMutableGlobals,
			}, true, nil
		}
		payloadPrefix := name + "#"
		if strings.HasPrefix(paramRef, payloadPrefix) {
			payloadKey := strings.TrimPrefix(paramRef, payloadPrefix)
			payloadInfo, ok, err := functionEnumPayloadInfoFromCallArgument(
				payloadKey,
				callSig,
				i,
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return FunctionFieldInfo{}, false, err
			}
			if !ok {
				return FunctionFieldInfo{}, false, nil
			}
			return payloadInfo, true, nil
		}
		prefix := name + "."
		if !strings.HasPrefix(paramRef, prefix) {
			continue
		}
		fieldPath := strings.TrimPrefix(paramRef, prefix)
		fieldInfo, ok, err := functionFieldInfoFromCallArgument(
			fieldPath,
			callSig,
			i,
			call.Args[i],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return FunctionFieldInfo{}, false, err
		}
		if !ok {
			return FunctionFieldInfo{}, false, nil
		}
		return fieldInfo, true, nil
	}
	return FunctionFieldInfo{}, false, nil
}

func functionFieldInfoFromCallArgument(
	fieldPath string,
	callSig FuncSig,
	index int,
	arg frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (FunctionFieldInfo, bool, error) {
	fields := functionFieldsFromStructAlias(arg, locals)
	if len(fields) == 0 && index >= 0 && index < len(callSig.ParamTypes) {
		if info, ok := types[callSig.ParamTypes[index]]; ok && info.Kind == TypeStruct {
			var err error
			fields, err = functionFieldsFromStructLiteral(
				"<argument>",
				info,
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return FunctionFieldInfo{}, false, err
			}
		}
	}
	if len(fields) == 0 && index >= 0 && index < len(callSig.ParamTypes) {
		var err error
		fields, err = functionFieldsFromReturnCall(
			arg,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			callSig.ParamTypes[index],
		)
		if err != nil {
			return FunctionFieldInfo{}, false, err
		}
	}
	if len(fields) == 0 {
		return FunctionFieldInfo{}, false, nil
	}
	fieldInfo, ok := fields[fieldPath]
	if !ok {
		return FunctionFieldInfo{}, false, nil
	}
	return fieldInfo, true, nil
}

func functionEnumPayloadInfoFromCallArgument(
	payloadKey string,
	callSig FuncSig,
	index int,
	arg frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (FunctionFieldInfo, bool, error) {
	payloads := enumPayloadFunctionsFromAlias(arg, locals)
	if len(payloads) == 0 && index >= 0 && index < len(callSig.ParamTypes) {
		info, ok := types[callSig.ParamTypes[index]]
		if ok && info.Kind == TypeEnum {
			var err error
			payloads, err = enumPayloadFunctionsFromConstructor(
				info,
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return FunctionFieldInfo{}, false, err
			}
		}
	}
	if len(payloads) == 0 && index >= 0 && index < len(callSig.ParamTypes) {
		var err error
		payloads, err = enumPayloadFunctionsFromReturnCall(
			arg,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			callSig.ParamTypes[index],
		)
		if err != nil {
			return FunctionFieldInfo{}, false, err
		}
	}
	if len(payloads) == 0 {
		return FunctionFieldInfo{}, false, nil
	}
	payloadInfo, ok := payloads[payloadKey]
	if !ok {
		return FunctionFieldInfo{}, false, nil
	}
	return payloadInfo, true, nil
}

func functionTypedCallArgumentCaptureMetadata(
	callSig FuncSig,
	index int,
	arg frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]frontend.ClosureCapture, []frontend.ClosureCapture, error) {
	if closure, ok := arg.(*frontend.ClosureExpr); ok {
		paramInfo := functionParamLocalInfo(callSig, index)
		if err := validateFunctionTypedClosureAssignment(
			"closure literal",
			paramInfo,
			closure,
			locals,
			funcs,
			types,
			module,
			imports,
			callableBoundaryCallback,
			closure.At,
			"callback argument",
		); err != nil {
			return nil, nil, err
		}
	}
	if call, ok := arg.(*frontend.CallExpr); ok {
		if resolved, err := resolveCheckedCallName(
			call.Name,
			funcs,
			module,
			imports,
			call.At,
		); err == nil {
			call.Name = resolved
		}
	}
	_, captures, escapeCaptures, _, err := functionAssignmentMetadataWithReturnParamRefs(
		arg,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return nil, nil, err
	}
	return captures, escapeCaptures, nil
}

func validateFunctionInfoAssignable(
	targetName string,
	targetInfo LocalInfo,
	sig FuncSig,
	pos frontend.Position,
) error {
	return validateFunctionInfoAssignableWithContext(
		targetName,
		targetInfo,
		sig,
		pos,
		"function-typed assignment",
	)
}

func validateFunctionInfoAssignableWithContext(
	targetName string,
	targetInfo LocalInfo,
	sig FuncSig,
	pos frontend.Position,
	context string,
) error {
	if len(targetInfo.FunctionParamTypes) != len(sig.ParamTypes) {
		if context == "function-typed assignment" {
			return fmt.Errorf(
				"%s: function-typed assignment to '%s' parameter count mismatch: expected %d, got %d",
				frontend.FormatPos(pos),
				targetName,
				len(targetInfo.FunctionParamTypes),
				len(sig.ParamTypes),
			)
		}
		return fmt.Errorf(
			"%s: %s '%s' parameter count mismatch: expected %d, got %d",
			frontend.FormatPos(pos),
			context,
			targetName,
			len(targetInfo.FunctionParamTypes),
			len(sig.ParamTypes),
		)
	}
	if err := validateFunctionTypeParamOwnership(
		targetInfo.FunctionParamOwnership,
		sig.ParamOwnership,
		len(targetInfo.FunctionParamTypes),
		pos,
		context,
		targetName,
	); err != nil {
		return err
	}
	for i := range targetInfo.FunctionParamTypes {
		if targetInfo.FunctionParamTypes[i] != sig.ParamTypes[i] {
			if context == "function-typed assignment" {
				return fmt.Errorf(
					"%s: function-typed assignment to '%s' parameter %d type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(pos),
					targetName,
					i+1,
					targetInfo.FunctionParamTypes[i],
					sig.ParamTypes[i],
				)
			}
			return fmt.Errorf(
				"%s: %s '%s' parameter %d type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				context,
				targetName,
				i+1,
				targetInfo.FunctionParamTypes[i],
				sig.ParamTypes[i],
			)
		}
	}
	if targetInfo.FunctionReturnType != sig.ReturnType {
		if context == "function-typed assignment" {
			return fmt.Errorf(
				"%s: function-typed assignment to '%s' return type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				targetName,
				targetInfo.FunctionReturnType,
				sig.ReturnType,
			)
		}
		return fmt.Errorf(
			"%s: %s '%s' return type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			context,
			targetName,
			targetInfo.FunctionReturnType,
			sig.ReturnType,
		)
	}
	if targetInfo.FunctionReturnOwnership != sig.ReturnOwnership {
		if context == "function-typed assignment" {
			return fmt.Errorf(
				"%s: function-typed assignment to '%s' return ownership mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				targetName,
				ownershipDisplay(targetInfo.FunctionReturnOwnership),
				ownershipDisplay(sig.ReturnOwnership),
			)
		}
		return fmt.Errorf(
			"%s: %s '%s' return ownership mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			context,
			targetName,
			ownershipDisplay(targetInfo.FunctionReturnOwnership),
			ownershipDisplay(sig.ReturnOwnership),
		)
	}
	if targetInfo.FunctionThrowsType != sig.ThrowsType {
		if context == "function-typed assignment" {
			return fmt.Errorf(
				"%s: function-typed assignment to '%s' throws type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				targetName,
				targetInfo.FunctionThrowsType,
				sig.ThrowsType,
			)
		}
		return fmt.Errorf(
			"%s: %s '%s' throws type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			context,
			targetName,
			targetInfo.FunctionThrowsType,
			sig.ThrowsType,
		)
	}
	return validateFunctionTypeCallableEffects(
		targetInfo.FunctionEffects,
		sig.Effects,
		pos,
		context,
		targetName,
	)
}

func validateFunctionTypeCallableEffects(
	declaredEffects []string,
	targetEffects []string,
	pos frontend.Position,
	context, rawName string,
) error {
	missing := missingRequiredEffects(targetEffects, declaredEffects)
	if len(missing) > 0 {
		return fmt.Errorf(
			"%s: %s '%s' requires effects %s but function type does not declare them",
			frontend.FormatPos(pos),
			context,
			rawName,
			strings.Join(missing, ", "),
		)
	}
	return nil
}

func validateFunctionTypeParamOwnership(
	expected []string,
	actual []string,
	count int,
	pos frontend.Position,
	context, rawName string,
) error {
	for i := 0; i < count; i++ {
		want := ownershipAt(expected, i)
		got := ownershipAt(actual, i)
		if want != got {
			return ownershipDiagnosticf(
				pos,
				"%s '%s' parameter %d ownership mismatch: expected '%s', got '%s'",
				context,
				rawName,
				i+1,
				ownershipDisplay(want),
				ownershipDisplay(got),
			)
		}
	}
	return nil
}

func ownershipAt(ownership []string, index int) string {
	if index < 0 || index >= len(ownership) {
		return ""
	}
	return ownership[index]
}

func ownershipDisplay(ownership string) string {
	if ownership == "" {
		return "owned"
	}
	return ownership
}

func validateFunctionTypeSymbolSignature(
	localName string,
	declared frontend.TypeRef,
	sig FuncSig,
	module string,
	imports map[string]string,
	pos frontend.Position,
) error {
	if len(declared.Params) != len(sig.ParamTypes) {
		return fmt.Errorf(
			"%s: function-typed local '%s' parameter count mismatch: expected %d, got %d",
			frontend.FormatPos(pos),
			localName,
			len(declared.Params),
			len(sig.ParamTypes),
		)
	}
	if err := validateFunctionTypeParamOwnership(
		functionTypeRefParamOwnership(declared),
		sig.ParamOwnership,
		len(declared.Params),
		pos,
		"function-typed local",
		localName,
	); err != nil {
		return err
	}
	for i := range declared.Params {
		want, err := resolveTypeName(&declared.Params[i], module, imports)
		if err != nil {
			return err
		}
		got := sig.ParamTypes[i]
		if want != got {
			return fmt.Errorf(
				"%s: function-typed local '%s' parameter %d type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				localName,
				i+1,
				want,
				got,
			)
		}
	}
	if declared.Return == nil {
		return fmt.Errorf(
			"%s: missing function return type",
			frontend.FormatPos(declared.At),
		)
	}
	wantRet, err := resolveTypeName(declared.Return, module, imports)
	if err != nil {
		return err
	}
	if wantRet != sig.ReturnType {
		return fmt.Errorf(
			"%s: function-typed local '%s' return type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			localName,
			wantRet,
			sig.ReturnType,
		)
	}
	if declared.ReturnOwnership != sig.ReturnOwnership {
		return fmt.Errorf(
			"%s: function-typed local '%s' return ownership mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			localName,
			ownershipDisplay(declared.ReturnOwnership),
			ownershipDisplay(sig.ReturnOwnership),
		)
	}
	wantThrows := ""
	if declared.Throws != nil {
		wantThrows, err = resolveTypeName(declared.Throws, module, imports)
		if err != nil {
			return err
		}
	}
	if wantThrows != sig.ThrowsType {
		return fmt.Errorf(
			"%s: function-typed local '%s' throws type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			localName,
			wantThrows,
			sig.ThrowsType,
		)
	}
	declaredEffects, err := functionTypeRefEffects(declared, declared.At)
	if err != nil {
		return err
	}
	if err := validateFunctionTypeCallableEffects(
		declaredEffects,
		sig.Effects,
		pos,
		"function-typed local",
		localName,
	); err != nil {
		return err
	}
	return nil
}

func validateReturnedFunctionSignature(
	callerSig FuncSig,
	returnedSig FuncSig,
	pos frontend.Position,
	rawName string,
) error {
	if !callerSig.ReturnFunctionType {
		return nil
	}
	if len(callerSig.ReturnFunctionParams) != len(returnedSig.ParamTypes) {
		return fmt.Errorf(
			"%s: returned function symbol '%s' has incompatible parameter count: expected %d, got %d",
			frontend.FormatPos(pos),
			rawName,
			len(callerSig.ReturnFunctionParams),
			len(returnedSig.ParamTypes),
		)
	}
	if err := validateFunctionTypeParamOwnership(
		callerSig.ReturnFunctionParamOwnership,
		returnedSig.ParamOwnership,
		len(callerSig.ReturnFunctionParams),
		pos,
		"returned function symbol",
		rawName,
	); err != nil {
		return err
	}
	for i := range callerSig.ReturnFunctionParams {
		if callerSig.ReturnFunctionParams[i] != returnedSig.ParamTypes[i] {
			return fmt.Errorf(
				"%s: returned function symbol '%s' parameter %d type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				rawName,
				i+1,
				callerSig.ReturnFunctionParams[i],
				returnedSig.ParamTypes[i],
			)
		}
	}
	if callerSig.ReturnFunctionReturn != returnedSig.ReturnType {
		return fmt.Errorf(
			"%s: returned function symbol '%s' return type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			rawName,
			callerSig.ReturnFunctionReturn,
			returnedSig.ReturnType,
		)
	}
	if callerSig.ReturnFunctionReturnOwnership != returnedSig.ReturnOwnership {
		return fmt.Errorf(
			"%s: returned function symbol '%s' return ownership mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			rawName,
			ownershipDisplay(callerSig.ReturnFunctionReturnOwnership),
			ownershipDisplay(returnedSig.ReturnOwnership),
		)
	}
	if callerSig.ReturnFunctionThrows != returnedSig.ThrowsType {
		return fmt.Errorf(
			"%s: returned function symbol '%s' throws type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			rawName,
			callerSig.ReturnFunctionThrows,
			returnedSig.ThrowsType,
		)
	}
	if err := validateFunctionTypeCallableEffects(
		callerSig.ReturnFunctionEffects,
		returnedSig.Effects,
		pos,
		"returned function symbol",
		rawName,
	); err != nil {
		return err
	}
	return nil
}

func functionTypeRefSignature(
	ref frontend.TypeRef,
	module string,
	imports map[string]string,
) ([]string, string, error) {
	if ref.Kind != frontend.TypeRefFunction {
		return nil, "", nil
	}
	paramTypes := make([]string, 0, len(ref.Params))
	for i := range ref.Params {
		tname, err := resolveTypeName(&ref.Params[i], module, imports)
		if err != nil {
			return nil, "", err
		}
		paramTypes = append(paramTypes, tname)
	}
	if ref.Return == nil {
		return nil, "", fmt.Errorf(
			"%s: missing function return type",
			frontend.FormatPos(ref.At),
		)
	}
	retType, err := resolveTypeName(ref.Return, module, imports)
	if err != nil {
		return nil, "", err
	}
	return paramTypes, retType, nil
}

func functionTypeRefParamOwnership(ref frontend.TypeRef) []string {
	return semanticsfunctiontypes.ParamOwnership(ref)
}

func functionTypeRefReturnOwnership(ref frontend.TypeRef) string {
	return semanticsfunctiontypes.ReturnOwnership(ref)
}

func functionTypeRefEffects(
	ref frontend.TypeRef,
	pos frontend.Position,
) ([]string, error) {
	return semanticsfunctiontypes.Effects(ref, pos, effectDiagnosticf)
}

func functionTypeRefSignatureAndEffects(
	ref frontend.TypeRef,
	module string,
	imports map[string]string,
) ([]string, string, []string, error) {
	params, ret, err := functionTypeRefSignature(ref, module, imports)
	if err != nil {
		return nil, "", nil, err
	}
	effects, err := functionTypeRefEffects(ref, ref.At)
	if err != nil {
		return nil, "", nil, err
	}
	return params, ret, effects, nil
}

func functionTypeRefThrowsType(
	ref frontend.TypeRef,
	module string,
	imports map[string]string,
) (string, error) {
	if ref.Kind != frontend.TypeRefFunction || ref.Throws == nil {
		return "", nil
	}
	return resolveTypeName(ref.Throws, module, imports)
}

func cloneBoolMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return make(map[string]bool)
	}
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func borrowedPtrOwnerFromExpr(
	expr frontend.Expr,
	state *regionState,
	borrowedParams map[string]struct{},
) (string, bool) {
	id, ok := expr.(*frontend.IdentExpr)
	if ok {
		if _, borrowed := borrowedParams[id.Name]; borrowed {
			return id.Name, true
		}
		if owner, borrowed := state.borrowedPtrAliasOwner(id.Name); borrowed {
			return owner, true
		}
	}
	if path, ok := resourcePathForExpr(expr); ok {
		if owner, borrowed := state.borrowedPtrAliasOwnerInTree(path); borrowed {
			return owner, true
		}
	}
	if field, ok := expr.(*frontend.FieldAccessExpr); ok {
		if owner, borrowed := borrowedPtrOwnerFromExpr(field.Base, state, borrowedParams); borrowed {
			return owner, true
		}
	}
	if index, ok := expr.(*frontend.IndexExpr); ok {
		if owner, borrowed := borrowedPtrOwnerFromExpr(index.Base, state, borrowedParams); borrowed {
			return owner, true
		}
		if source, ok := resourcePathForExpr(index.Base); ok {
			if owner, borrowed := state.borrowedPtrAliasOwnerInTree(source); borrowed {
				return owner, true
			}
		}
	}
	return "", false
}

func bindBorrowedPtrAliasFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	borrowedParams map[string]struct{},
) {
	if state == nil || name == "" {
		return
	}
	state.clearBorrowedPtrAliasTree(name)
	awaitAt, awaited := awaitSuspensionPositionForExpr(expr)
	if typeName == "ptr" {
		if owner, borrowed := borrowedPtrOwnerFromExpr(expr, state, borrowedParams); borrowed {
			state.bindBorrowedPtrAlias(name, owner)
			if awaited {
				state.recordAwaitInvalidatedPath(name, awaitAt)
			}
		}
		return
	}
	if owner, borrowed := borrowedPtrOwnerFromExpr(expr, state, borrowedParams); borrowed {
		if typeMayContainPtr(typeName, types) {
			state.bindBorrowedPtrAlias(name, owner)
			if awaited {
				state.recordAwaitInvalidatedPath(name, awaitAt)
			}
		}
	}
	if !typeMayContainPtr(typeName, types) {
		return
	}
	if info, ok := types[typeName]; ok && info.Kind == TypeOptional {
		bindBorrowedPtrAliasFromExpr(
			resourceElementPath(name),
			info.ElemType,
			expr,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			borrowedParams,
		)
		return
	}
	if sourcePath, ok := resourcePathForExpr(expr); ok {
		for path, owner := range state.borrowedPtrAliases {
			suffix, ok := resourcePathRelativeTo(path, sourcePath)
			if owner == "" || !ok || suffix == "" {
				continue
			}
			path := joinResourcePath(name, suffix)
			state.bindBorrowedPtrAlias(path, owner)
			if awaited {
				state.recordAwaitInvalidatedPath(path, awaitAt)
			}
		}
		return
	}
	info, ok := types[typeName]
	if !ok {
		return
	}
	if info.Kind == TypeEnum {
		call, ok := expr.(*frontend.CallExpr)
		if !ok {
			return
		}
		enumType, caseInfo, found, err := resolveEnumCaseConstructorCall(
			call,
			types,
			module,
			imports,
		)
		if err != nil || !found || enumType != typeName {
			return
		}
		for i, arg := range call.Args {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			bindBorrowedPtrAliasFromExpr(
				resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				borrowedParams,
			)
		}
		return
	}
	if info.Kind != TypeStruct {
		return
	}
	fieldTypes := make(map[string]string, len(info.Fields))
	for _, field := range info.Fields {
		fieldTypes[field.Name] = field.TypeName
	}
	lit, ok := expr.(*frontend.StructLitExpr)
	if lit != nil {
		for _, field := range lit.Fields {
			fieldType, ok := fieldTypes[field.Name]
			if !ok {
				continue
			}
			bindBorrowedPtrAliasFromExpr(
				joinResourcePath(name, field.Name),
				fieldType,
				field.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				borrowedParams,
			)
		}
		return
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 || len(call.ArgLabels) != len(call.Args) {
		return
	}
	for i, arg := range call.Args {
		label := call.ArgLabels[i]
		if label == "" {
			return
		}
		fieldType, ok := fieldTypes[label]
		if !ok {
			continue
		}
		bindBorrowedPtrAliasFromExpr(
			joinResourcePath(name, label),
			fieldType,
			arg,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			borrowedParams,
		)
	}
}

func compoundIndexTargetHasSideEffects(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.IndexExpr:
		return exprMayHaveRuntimeSideEffects(e.Base) || exprMayHaveRuntimeSideEffects(e.Index)
	case *frontend.FieldAccessExpr:
		return compoundIndexTargetHasSideEffects(e.Base)
	default:
		return false
	}
}

func exprMayHaveRuntimeSideEffects(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case nil:
		return false
	case *frontend.CallExpr, *frontend.TryExpr, *frontend.AwaitExpr, *frontend.CatchExpr:
		return true
	case *frontend.FieldAccessExpr:
		return exprMayHaveRuntimeSideEffects(e.Base)
	case *frontend.IndexExpr:
		return exprMayHaveRuntimeSideEffects(e.Base) || exprMayHaveRuntimeSideEffects(e.Index)
	case *frontend.UnaryExpr:
		return exprMayHaveRuntimeSideEffects(e.X)
	case *frontend.BinaryExpr:
		return exprMayHaveRuntimeSideEffects(e.Left) || exprMayHaveRuntimeSideEffects(e.Right)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if exprMayHaveRuntimeSideEffects(field.Value) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		if exprMayHaveRuntimeSideEffects(e.Value) {
			return true
		}
		for _, c := range e.Cases {
			if exprMayHaveRuntimeSideEffects(
				c.Pattern,
			) || exprMayHaveRuntimeSideEffects(
				c.Guard,
			) || exprMayHaveRuntimeSideEffects(
				c.Value,
			) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func checkBorrowedReturnContract(
	expr frontend.Expr,
	returnType string,
	callerSig FuncSig,
	callerSigOK bool,
	borrowedParams map[string]struct{},
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
	pos frontend.Position,
) error {
	if callerSigOK && callerSig.ReturnOwnership == "borrow" {
		borrowedName, borrowed, err := borrowedOwnerFromExpr(
			expr,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return err
		}
		if !borrowed {
			if err := rejectBorrowedCollectionReturnV1(
				expr,
				borrowed,
				returnType,
				locals,
				types,
				module,
				state,
				pos,
			); err != nil {
				return err
			}
			return checkBorrowReturnParameterSourceV2(expr, returnType, borrowedName, borrowed,
				borrowedParams, locals, globals, funcs, types, module, imports, state, pos)
		}
		if err := checkBorrowReturnParameterSourceV2(expr, returnType, borrowedName, borrowed,
			borrowedParams, locals, globals, funcs, types, module, imports, state, pos); err != nil {
			return err
		}
		if borrowedName == "<borrow>" {
			kind, _ := borrowedReturnTypeLabels(returnType, types)
			return lifetimeDiagnosticf(
				pos,
				"borrowed %s return requires caller-visible borrow source",
				kind,
			)
		}
		if borrowedReturnOwnerIsCallerDerivedV2(borrowedName, borrowedParams, state) {
			if decision := islandkernel.CanBorrow(
				islandKernelSemanticBorrowRequest(
					borrowedName,
				),
			); decision.Decision !=
				islandkernel.Accept {
				return lifetimeDiagnosticf(
					pos,
					"borrowed return owner '%s' rejected by island kernel (%s)",
					borrowedName,
					decision.Reason.Code,
				)
			}
			if err := rejectBorrowedCollectionReturnV1(
				expr,
				borrowed,
				returnType,
				locals,
				types,
				module,
				state,
				pos,
			); err != nil {
				return err
			}
			if err := recordBorrowedReturnOwner(analysis, borrowedName, pos); err != nil {
				return err
			}
			return nil
		}
		kind, _ := borrowedReturnTypeLabels(returnType, types)
		return lifetimeDiagnosticf(
			pos,
			"borrowed %s return derives from local owner '%s'",
			kind,
			borrowedName,
		)
	}
	if err := checkBorrowedAggregateEscape(
		expr,
		returnType,
		"escape through owned return",
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		analysis,
		pos,
	); err != nil {
		return err
	}
	return checkBorrowedEscape(
		expr,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		analysis,
		func(borrowedName string) error {
			if decision := islandkernel.CanBorrow(
				islandKernelSemanticBorrowRequest(
					borrowedName,
				),
			); decision.Decision !=
				islandkernel.Accept {
				return lifetimeDiagnosticf(
					pos,
					"borrowed local '%s' cannot escape via return (%s)",
					borrowedName,
					decision.Reason.Code,
				)
			}
			decision := islandkernel.CanReturn(islandkernel.EscapeRequest{
				Ref: islandKernelSemanticBorrowRef(borrowedName),
			})
			if decision.Decision == islandkernel.Accept {
				return nil
			}
			kind, display, directView := borrowedReturnDirectViewLabels(
				returnType,
				types,
			)
			if directView {
				return lifetimeDiagnosticf(
					pos,
					"borrowed %s return requires '-> borrow %s' or '.copy()' (%s)",
					kind,
					display,
					decision.Reason.Code,
				)
			}
			return lifetimeDiagnosticf(
				pos,
				"borrowed local '%s' cannot escape via return (%s)",
				borrowedName,
				decision.Reason.Code,
			)
		},
	)
}

func borrowedReturnOwnerIsParameterDerived(
	owner string,
	borrowedParams map[string]struct{},
) bool {
	if owner == "" {
		return false
	}
	for param := range borrowedParams {
		if owner == param || ownershipPathPrefix(param, owner) {
			return true
		}
	}
	return false
}

func islandKernelSemanticBorrowRequest(owner string) islandkernel.BorrowRequest {
	ref := islandKernelSemanticBorrowRef(owner)
	return islandkernel.BorrowRequest{
		Ref: ref,
		Token: islandkernel.Token{
			IslandID: ref.IslandID,
			Epoch:    ref.Epoch,
			OwnerID:  ref.OwnerID,
		},
	}
}

func islandKernelSemanticBorrowRef(owner string) islandkernel.MemoryRef {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		owner = "<unknown-borrow>"
	}
	return islandkernel.MemoryRef{
		BaseID:      owner,
		IslandID:    "semantic-borrow:" + owner,
		Epoch:       1,
		OwnerID:     owner,
		Provenance:  islandkernel.ProvenanceBorrowedView,
		UnsafeClass: islandkernel.UnsafeSafe,
	}
}

func recordBorrowedReturnOwner(
	analysis *functionAnalysisState,
	owner string,
	_ frontend.Position,
) error {
	if analysis == nil || owner == "" {
		return nil
	}
	if analysis.borrowedReturnOwner == "" {
		analysis.borrowedReturnOwner = owner
	}
	return nil
}

func checkBorrowedAggregateEscape(
	expr frontend.Expr,
	typeName string,
	context string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
	pos frontend.Position,
) error {
	if explicitCopyResultExpr(expr) {
		return nil
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	switch info.Kind {
	case TypeStruct:
		for _, field := range structFieldExprs(expr, info) {
			if err := checkBorrowedAggregateFieldEscape(
				info.Name,
				field.name,
				field.typeName,
				field.value,
				context,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
				pos,
			); err != nil {
				return err
			}
		}
	case TypeEnum:
		if call, ok := expr.(*frontend.CallExpr); ok {
			_, caseInfo, found, err := resolveEnumCaseConstructorCall(
				call,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if !found {
				return nil
			}
			for i, arg := range call.Args {
				if i >= len(caseInfo.PayloadTypes) {
					break
				}
				label := fmt.Sprintf(
					"%s.%s[%d]",
					displayTypeName(typeName, module),
					caseInfo.Name,
					i+1,
				)
				if err := checkBorrowedAggregateFieldEscape(
					displayTypeName(typeName, module),
					label,
					caseInfo.PayloadTypes[i],
					arg,
					context,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					pos,
				); err != nil {
					return err
				}
			}
		}
	case TypeOptional:
		if call, ok := expr.(*frontend.CallExpr); ok {
			for _, arg := range call.Args {
				if err := checkBorrowedAggregateFieldEscape(
					displayTypeName(typeName, module),
					"$elem",
					info.ElemType,
					arg,
					context,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					pos,
				); err != nil {
					return err
				}
			}
		} else if borrowedEscapeShouldInspect(info.ElemType, types) {
			if err := checkBorrowedAggregateFieldEscape(
				displayTypeName(typeName, module),
				"$elem",
				info.ElemType,
				expr,
				context,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
				pos,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkBorrowedAggregateFieldEscape(
	aggregateName string,
	fieldName string,
	fieldType string,
	value frontend.Expr,
	context string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
	pos frontend.Position,
) error {
	if !borrowedEscapeShouldInspect(fieldType, types) {
		return nil
	}
	kind, _, directView := borrowedReturnDirectViewLabels(fieldType, types)
	if directView {
		if _, borrowed, err := borrowedOwnerFromExpr(
			value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		); err != nil {
			return err
		} else if borrowed {
			return lifetimeDiagnosticf(pos, ("aggregate '%s' contains borrowed %s field '%s' that cannot " +
				"%s"), displayTypeName(aggregateName, module), kind, fieldName, context)
		}
	}
	return checkBorrowedAggregateEscape(
		value,
		fieldType,
		context,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		analysis,
		pos,
	)
}

type structFieldExpr struct {
	name     string
	typeName string
	value    frontend.Expr
}

func structFieldExprs(expr frontend.Expr, info *TypeInfo) []structFieldExpr {
	if info == nil || info.Kind != TypeStruct || expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		out := make([]structFieldExpr, 0, len(e.Fields))
		for _, field := range e.Fields {
			fieldInfo, ok := info.FieldMap[field.Name]
			if !ok {
				continue
			}
			out = append(
				out,
				structFieldExpr{name: field.Name, typeName: fieldInfo.TypeName, value: field.Value},
			)
		}
		return out
	case *frontend.CallExpr:
		out := make([]structFieldExpr, 0, len(e.Args))
		if len(e.ArgLabels) == len(e.Args) {
			for i, arg := range e.Args {
				label := e.ArgLabels[i]
				if label == "" {
					continue
				}
				fieldInfo, ok := info.FieldMap[label]
				if !ok {
					continue
				}
				out = append(out, structFieldExpr{name: label, typeName: fieldInfo.TypeName, value: arg})
			}
			return out
		}
		for i, arg := range e.Args {
			if i >= len(info.Fields) {
				break
			}
			field := info.Fields[i]
			out = append(out, structFieldExpr{name: field.Name, typeName: field.TypeName, value: arg})
		}
		return out
	}
	return nil
}

func borrowedReturnTypeLabels(
	typeName string,
	types map[string]*TypeInfo,
) (kind string, display string) {
	kind, display, _ = borrowedReturnDirectViewLabels(typeName, types)
	return kind, display
}

func borrowedReturnDirectViewLabels(
	typeName string,
	types map[string]*TypeInfo,
) (kind string, display string, directView bool) {
	if info, ok := types[typeName]; ok {
		switch info.Kind {
		case TypeStr:
			return "String", "String", true
		case TypeSlice:
			return "slice", typeName, true
		}
	}
	if typeName == "str" || typeName == "String" {
		return "String", "String", true
	}
	return "value", typeName, false
}

// ---- checker_locals.go ----

func matchPatternCompatible(
	scrutType, patternType string,
	types map[string]*TypeInfo,
) bool {
	if scrutType == patternType {
		return true
	}
	if patternType == optionalSomePatternType {
		if scrutInfo, ok := types[scrutType]; ok && scrutInfo.Kind == TypeOptional {
			return true
		}
	}
	if patternType == "none" {
		if scrutInfo, ok := types[scrutType]; ok && scrutInfo.Kind == TypeOptional {
			return true
		}
	}
	if isInt32Like(scrutType) && isInt32Like(patternType) {
		return true
	}
	scrutInfo, scrutOK := types[scrutType]
	patternInfo, patternOK := types[patternType]
	if scrutOK && patternOK &&
		(scrutInfo.Kind == TypeEnum || patternInfo.Kind == TypeEnum) {
		return false
	}
	return false
}

func validateIfLetPattern(
	pattern frontend.Expr,
	valueType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	valueInfo, ok := types[valueType]
	if !ok {
		return fmt.Errorf("unknown type '%s'", valueType)
	}
	patType := ""
	if some, ok := pattern.(*frontend.SomePatternExpr); ok {
		if valueInfo.Kind != TypeOptional {
			return fmt.Errorf(
				"%s: some pattern requires optional match value",
				frontend.FormatPos(some.At),
			)
		}
		patType = optionalSomePatternType
	} else if enumPat, ok := pattern.(*frontend.EnumCasePatternExpr); ok {
		caseType, caseInfo, found, err := resolveEnumCasePattern(enumPat, types, module, imports)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf(
				"%s: unknown enum pattern '%s.%s'",
				frontend.FormatPos(enumPat.At),
				enumPat.TypeName,
				enumPat.CaseName,
			)
		}
		if err := validateEnumCasePatternPayload(enumPat, caseType, caseInfo, module); err != nil {
			return err
		}
		patType = caseType
	} else {
		var err error
		patType, _, err = checkExprWithEffects(
			pattern,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return err
		}
	}
	if valueInfo.Kind == TypeOptional && patType != "none" &&
		patType != optionalSomePatternType {
		return fmt.Errorf(
			"%s: optional if let supports only 'none', 'some(name)', and '_' patterns",
			frontend.FormatPos(pattern.Pos()),
		)
	}
	if !matchPatternCompatible(valueType, patType, types) {
		return fmt.Errorf(
			"%s: if let pattern type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pattern.Pos()),
			valueType,
			patType,
		)
	}
	return nil
}

const optionalSomePatternType = "__optional_some_pattern"

func matchPatternKey(pattern frontend.Expr, patternType string) string {
	switch p := pattern.(type) {
	case *frontend.NumberExpr:
		identity := p.Literal.SemanticIdentity()
		return fmt.Sprintf("integer:%d:%s", identity.MagnitudeU64, identity.Suffix.String())
	case *frontend.NoneLitExpr:
		return "optional:none"
	case *frontend.SomePatternExpr:
		return "optional:some"
	case *frontend.EnumCasePatternExpr:
		if p.EnumType != "" {
			return "enum:" + p.EnumType + "." + p.CaseName
		}
		return "enum:" + p.TypeName + "." + p.CaseName
	case *frontend.FieldAccessExpr:
		if p.EnumType != "" {
			return "enum:" + p.EnumType + "." + p.Field
		}
		return patternType + ":" + p.Field
	default:
		return ""
	}
}

func uniqueHiddenLocal(
	prefix string,
	pos frontend.Position,
	locals map[string]LocalInfo,
) string {
	base := fmt.Sprintf("%s_%d_%d", prefix, pos.Line, pos.Col)
	name := base
	for i := 1; ; i++ {
		if _, exists := locals[name]; !exists {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, i)
	}
}

func collectScopedLocal(
	name string,
	info LocalInfo,
	pos frontend.Position,
	locals map[string]LocalInfo,
	slotIndex *int,
	scopes *scopeInfo,
) error {
	if existing, exists := locals[name]; exists {
		if scopes == nil {
			return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(pos), name)
		}
		currentScope := scopes.currentScopeID()
		existingScope := scopes.localScopes[name]
		if currentScope == regionNone || existingScope == regionNone ||
			currentScope == existingScope ||
			!localInfosShareScopedStorage(existing, info) {
			return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(pos), name)
		}
		ids := scopes.localScopeSets[name]
		if ids == nil {
			ids = make(map[int]struct{}, 2)
			scopes.localScopeSets[name] = ids
		}
		ids[existingScope] = struct{}{}
		ids[currentScope] = struct{}{}
		scopes.localScopes[name] = currentScope
		return nil
	}
	locals[name] = info
	if scopes != nil {
		scopes.localScopes[name] = scopes.currentScopeID()
	}
	*slotIndex += info.SlotCount
	return nil
}

func localInfosShareScopedStorage(left, right LocalInfo) bool {
	return left.SlotCount == right.SlotCount &&
		left.TypeName == right.TypeName &&
		left.FunctionTypeValue == right.FunctionTypeValue &&
		left.FunctionReturnType == right.FunctionReturnType &&
		left.FunctionReturnOwnership == right.FunctionReturnOwnership &&
		strings.Join(
			left.FunctionParamTypes,
			"\x00",
		) == strings.Join(
			right.FunctionParamTypes,
			"\x00",
		)
}

func collectionElementType(
	typeName string,
	types map[string]*TypeInfo,
) (string, error) {
	info, err := ensureTypeInfo(typeName, types)
	if err != nil {
		return "", err
	}
	switch info.Kind {
	case TypeStr:
		return "u8", nil
	case TypeSlice:
		return info.ElemType, nil
	case TypeArray:
		return info.ElemType, nil
	default:
		return "", fmt.Errorf(
			"for collection requires array, slice, or string, got '%s'",
			typeName,
		)
	}
}

func collectExprLocals(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	slotIndex *int,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	scopes *scopeInfo,
	globals map[string]GlobalInfo,
) error {
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if err := collectExprLocals(
			e.Value,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		scrutType, err := inferExprTypeForDecl(e.Value, locals, globals, funcs, types, module, imports)
		if err != nil {
			return fmt.Errorf("%s: cannot infer match value type: %v", frontend.FormatPos(e.At), err)
		}
		scrutInfo, err := ensureTypeInfo(scrutType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		if scrutInfo.SlotCount != 1 && scrutInfo.Kind != TypeOptional && scrutInfo.Kind != TypeEnum {
			return fmt.Errorf("%s: match value must be single-slot", frontend.FormatPos(e.At))
		}
		resultType, err := inferMatchExprType(e, locals, globals, funcs, types, module, imports)
		if err != nil {
			return fmt.Errorf("%s: cannot infer match expression type: %v", frontend.FormatPos(e.At), err)
		}
		resultInfo, err := ensureTypeInfo(resultType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		e.ScrutineeLocal = uniqueHiddenLocal("__match_expr_value", e.At, locals)
		locals[e.ScrutineeLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: scrutInfo.SlotCount,
			TypeName:  scrutType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ScrutineeLocal] = scopes.currentScopeID()
		}
		*slotIndex += scrutInfo.SlotCount
		e.ResultLocal = uniqueHiddenLocal("__match_expr_result", e.At, locals)
		e.ResultType = resultType
		locals[e.ResultLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: resultInfo.SlotCount,
			TypeName:  resultType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ResultLocal] = scopes.currentScopeID()
		}
		*slotIndex += resultInfo.SlotCount
		caseScopeIDs := make([]int, len(e.Cases))
		for i, c := range e.Cases {
			if scopes != nil {
				caseScopeIDs[i] = scopes.enterScope()
			} else {
				caseScopeIDs[i] = regionNone
			}
			if !c.Default {
				if err := collectPatternLocals(
					c.Pattern,
					scrutType,
					locals,
					slotIndex,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if c.Guard != nil {
				if err := collectExprLocals(
					c.Guard,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if err := collectExprLocals(
				c.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
		}
		if scopes != nil {
			scopes.matchExprScopes[e] = caseScopeIDs
		}
	case *frontend.CatchExpr:
		if err := collectExprLocals(
			e.Call,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		resultType, err := inferCatchExprType(e, locals, globals, funcs, types, module, imports)
		if err != nil {
			return fmt.Errorf("%s: cannot infer catch expression type: %v", frontend.FormatPos(e.At), err)
		}
		resultInfo, err := ensureTypeInfo(resultType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		errorInfo, err := ensureTypeInfo(e.ErrorType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		e.ErrorLocal = uniqueHiddenLocal("__catch_error", e.At, locals)
		locals[e.ErrorLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: errorInfo.SlotCount,
			TypeName:  e.ErrorType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ErrorLocal] = scopes.currentScopeID()
		}
		*slotIndex += errorInfo.SlotCount
		if !throwingOwnedStringCatchMarkerV12(e.ResultLocal) {
			e.ResultLocal = uniqueHiddenLocal("__catch_result", e.At, locals)
		} else if _, duplicate := locals[e.ResultLocal]; duplicate {
			return fmt.Errorf(
				"%s: duplicate compiler-owned catch result anchor",
				frontend.FormatPos(e.At),
			)
		}
		e.ResultType = resultType
		locals[e.ResultLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: resultInfo.SlotCount,
			TypeName:  resultType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ResultLocal] = scopes.currentScopeID()
		}
		*slotIndex += resultInfo.SlotCount
		caseScopeIDs := make([]int, len(e.Cases))
		for i, c := range e.Cases {
			if scopes != nil {
				caseScopeIDs[i] = scopes.enterScope()
			} else {
				caseScopeIDs[i] = regionNone
			}
			if !c.Default {
				if err := collectPatternLocals(
					c.Pattern,
					e.ErrorType,
					locals,
					slotIndex,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if c.Guard != nil {
				if err := collectExprLocals(
					c.Guard,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if err := collectExprLocals(
				c.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
		}
		if scopes != nil {
			scopes.catchExprScopes[e] = caseScopeIDs
		}
	case *frontend.UnaryExpr:
		return collectExprLocals(e.X, locals, slotIndex, funcs, types, module, imports, scopes, globals)
	case *frontend.BinaryExpr:
		if err := collectExprLocals(
			e.Left,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		return collectExprLocals(
			e.Right,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		)
	case *frontend.CallExpr:
		if enumType, caseInfo, ok, err := resolveEnumCaseConstructorCall(
			e,
			types,
			module,
			imports,
		); err != nil {
			return err
		} else if ok {
			for i, arg := range e.Args {
				if i >= len(caseInfo.PayloadFunctionTypes) || !caseInfo.PayloadFunctionTypes[i] {
					continue
				}
				if closure, ok := arg.(*frontend.ClosureExpr); ok {
					label := fmt.Sprintf("%s.%s[%d]", displayTypeName(enumType, module), caseInfo.Name, i+1)
					if err := configureClosureCaptures(
						closure,
						locals,
						funcs,
						types,
						module,
						callableBoundaryEnumPayload,
						true,
						functionTypedClosureCaptureBoundaryPhrase("function-typed assignment", label),
					); err != nil {
						return err
					}
				}
			}
		}
		if len(e.ArgLabels) == len(e.Args) {
			allLabeled := len(e.Args) > 0
			byLabel := make(map[string]frontend.Expr, len(e.Args))
			for i, label := range e.ArgLabels {
				if label == "" {
					allLabeled = false
					break
				}
				byLabel[label] = e.Args[i]
			}
			if allLabeled {
				typeRef := frontend.TypeRef{At: e.At, Kind: frontend.TypeRefNamed, Name: e.Name}
				if typeName, err := resolveTypeName(&typeRef, module, imports); err == nil {
					if info, ok := types[typeName]; ok && info.Kind == TypeStruct {
						for _, field := range info.Fields {
							if !field.FunctionTypeValue {
								continue
							}
							arg, ok := byLabel[field.Name]
							if !ok {
								continue
							}
							if closure, ok := arg.(*frontend.ClosureExpr); ok {
								label := fmt.Sprintf("%s.%s", displayTypeName(typeName, module), field.Name)
								if err := configureClosureCaptures(
									closure,
									locals,
									funcs,
									types,
									module,
									callableBoundaryStructField,
									true,
									functionTypedClosureCaptureBoundaryPhrase("function-typed assignment", label),
								); err != nil {
									return err
								}
							}
						}
					}
				}
			}
		}
		for _, arg := range e.Args {
			if err := collectExprLocals(
				arg,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		}
	case *frontend.StructLitExpr:
		typeName, err := resolveTypeName(&e.Type, module, imports)
		if err != nil {
			return err
		}
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct {
			fieldsByName := map[string]FieldInfo{}
			for _, field := range info.Fields {
				fieldsByName[field.Name] = field
			}
			for _, field := range e.Fields {
				fieldInfo, ok := fieldsByName[field.Name]
				if !ok || !fieldInfo.FunctionTypeValue {
					continue
				}
				if closure, ok := field.Value.(*frontend.ClosureExpr); ok {
					label := fmt.Sprintf("%s.%s", displayTypeName(typeName, module), fieldInfo.Name)
					if err := configureClosureCaptures(
						closure,
						locals,
						funcs,
						types,
						module,
						callableBoundaryStructField,
						true,
						functionTypedClosureCaptureBoundaryPhrase("function-typed assignment", label),
					); err != nil {
						return err
					}
				}
			}
		}
		for _, field := range e.Fields {
			if err := collectExprLocals(
				field.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		}
	case *frontend.FieldAccessExpr:
		if e.Base != nil {
			return collectExprLocals(
				e.Base,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			)
		}
	case *frontend.IndexExpr:
		if err := collectExprLocals(
			e.Base,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		return collectExprLocals(
			e.Index,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		)
	case *frontend.TryExpr:
		return collectExprLocals(e.X, locals, slotIndex, funcs, types, module, imports, scopes, globals)
	case *frontend.AwaitExpr:
		return collectExprLocals(e.X, locals, slotIndex, funcs, types, module, imports, scopes, globals)
	}
	return nil
}

func collectPatternLocals(
	pattern frontend.Expr,
	scrutType string,
	locals map[string]LocalInfo,
	slotIndex *int,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	scopes *scopeInfo,
	globals map[string]GlobalInfo,
) error {
	info, err := ensureTypeInfo(scrutType, types)
	if err != nil {
		return err
	}
	switch pat := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return fmt.Errorf("%s: some pattern requires optional match value", frontend.FormatPos(pat.At))
		}
		if _, exists := globals[pat.Name]; exists {
			return fmt.Errorf(
				"%s: local '%s' conflicts with global '%s'",
				frontend.FormatPos(pat.At),
				pat.Name,
				pat.Name,
			)
		}
		elemInfo, err := ensureTypeInfo(info.ElemType, types)
		if err != nil {
			return err
		}
		if err := collectScopedLocal(
			pat.Name,
			LocalInfo{
				Base:      *slotIndex,
				SlotCount: elemInfo.SlotCount,
				TypeName:  info.ElemType,
				Mutable:   false,
			},
			pat.At,
			locals,
			slotIndex,
			scopes,
		); err != nil {
			return err
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return fmt.Errorf("%s: enum pattern type mismatch", frontend.FormatPos(pat.At))
		}
		if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
			return err
		}
		for i, binding := range pat.Bindings {
			if _, exists := globals[binding]; exists {
				return fmt.Errorf(
					"%s: local '%s' conflicts with global '%s'",
					frontend.FormatPos(pat.At),
					binding,
					binding,
				)
			}
			localInfo := LocalInfo{
				Base:      *slotIndex,
				SlotCount: caseInfo.PayloadSlots[i],
				TypeName:  caseInfo.PayloadTypes[i],
				Mutable:   false,
			}
			if i < len(caseInfo.PayloadFunctionTypes) && caseInfo.PayloadFunctionTypes[i] {
				localInfo = functionLocalInfoForEnumPayload(caseInfo, i, FunctionFieldInfo{})
				localInfo.Base = *slotIndex
				localInfo.SlotCount = caseInfo.PayloadSlots[i]
				localInfo.TypeName = caseInfo.PayloadTypes[i]
			}
			if err := collectScopedLocal(binding, localInfo, pat.At, locals, slotIndex, scopes); err != nil {
				return err
			}
		}
	}
	return nil
}

func collectLocals(
	stmts []frontend.Stmt,
	locals map[string]LocalInfo,
	slotIndex *int,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	scopes *scopeInfo,
	globals map[string]GlobalInfo,
) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			if _, exists := globals[s.Name]; exists {
				return fmt.Errorf(
					"%s: local '%s' conflicts with global '%s'",
					frontend.FormatPos(s.At),
					s.Name,
					s.Name,
				)
			}
			if _, exists := locals[s.Name]; exists {
				return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(s.At), s.Name)
			}
			resolved := ""
			if s.Type.Kind == frontend.TypeRefNamed && s.Type.Name == "" {
				inferred, err := inferExprTypeForDecl(s.Value, locals, globals, funcs, types, module, imports)
				if err != nil {
					return fmt.Errorf("%s: cannot infer type for '%s': %v", frontend.FormatPos(s.At), s.Name, err)
				}
				resolved = inferred
				s.Type = frontend.TypeRef{At: s.At, Kind: frontend.TypeRefNamed, Name: inferred}
			} else {
				var err error
				resolved, err = resolveTypeName(&s.Type, module, imports)
				if err != nil {
					return err
				}
				s.Type.Name = resolved
			}
			info, err := ensureTypeInfo(resolved, types)
			if err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			if IsNominalOptionalCollectionV4(info) && s != scopes.nominalOptionalRootV4 {
				return ownershipDiagnosticf(s.At, nominalOptionalScopeDiagnosticV4)
			}
			functionValue := ""
			genericFunctionValue := false
			var functionCaptures []frontend.ClosureCapture
			var functionEscapeCaptures []frontend.ClosureCapture
			functionTouchesMutableGlobals := false
			functionReturnSnapshotAlias := false
			functionDirectSnapshotAlias := false
			functionEscapeKind := CallableEscapeKind("")
			functionHandleValue := false
			var callableContract *CallableValueContractV1
			functionParamName := ""
			functionTypeValue := s.Type.Kind == frontend.TypeRefFunction
			functionParamTypes := []string(nil)
			functionParamOwnership := []string(nil)
			functionReturnType := ""
			functionReturnOwnership := ""
			functionThrowsType := ""
			functionEffects := []string(nil)
			if functionTypeValue {
				functionParamTypes,
					functionReturnType,
					functionEffects,
					err = functionTypeRefSignatureAndEffects(

					s.Type,

					module,

					imports,
				)
				if err != nil {
					return err
				}
				functionParamOwnership = functionTypeRefParamOwnership(s.Type)
				functionReturnOwnership = functionTypeRefReturnOwnership(s.Type)
				functionThrowsType, err = functionTypeRefThrowsType(s.Type, module, imports)
				if err != nil {
					return err
				}
			}
			functionFields, err := functionFieldsFromStructLiteral(
				s.Name,
				info,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if len(functionFields) == 0 {
				functionFields = functionFieldsFromStructAlias(s.Value, locals)
			}
			if len(functionFields) == 0 {
				functionFields, err = functionFieldsFromReturnCall(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					resolved,
				)
				if err != nil {
					return err
				}
			}
			if len(functionFields) == 0 {
				functionFields = declaredFunctionFieldsForStructType(resolved, types)
			}
			enumPayloadFields, err := enumPayloadFieldsFromStructLiteral(
				info,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if len(enumPayloadFields) == 0 {
				enumPayloadFields = enumPayloadFieldsFromStructAlias(s.Value, locals)
			}
			if len(enumPayloadFields) == 0 {
				enumPayloadFields, err = enumPayloadFieldsFromReturnCall(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					resolved,
				)
				if err != nil {
					return err
				}
			}
			enumPayloadFunctions, err := enumPayloadFunctionsFromConstructor(
				info,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if len(enumPayloadFunctions) == 0 {
				enumPayloadFunctions = enumPayloadFunctionsFromAlias(s.Value, locals)
			}
			if len(enumPayloadFunctions) == 0 {
				enumPayloadFunctions, err = enumPayloadFunctionsFromReturnCall(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					resolved,
				)
				if err != nil {
					return err
				}
			}
			if s.Mutable {
				enumPayloadFunctions = nil
			}
			if closure, ok := s.Value.(*frontend.ClosureExpr); ok {
				if functionTypeValue {
					if err := validateFunctionTypeLiteralBinding(
						s.Name,
						s.Type,
						closure,
						locals,
						module,
						imports,
					); err != nil {
						return err
					}
				}
				captureBoundary := ""
				if functionTypeValue {
					captureBoundary = functionTypedClosureCaptureBoundaryPhrase(
						"function-typed assignment",
						s.Name,
					)
				}
				if err := configureClosureCaptures(
					closure,
					locals,
					funcs,
					types,
					module,
					callableBoundaryLocal,
					functionTypeValue,
					captureBoundary,
				); err != nil {
					return err
				}
				callableContract, _ = closureCallableContract(closure, funcs, module)
				if functionTypeValue && len(closure.Captures) > 0 {
					captureSlots, err := functionCaptureSlotCount(closure.Captures, types)
					if err != nil {
						return err
					}
					if captureSlots > FnPtrEnvSlotCount {
						escapeKind, handleValue, err := requireCallableContractForOversizedCaptures(
							closure.At,
							s.Name,
							closure.Captures,
							callableContract,
							types,
						)
						if err != nil {
							return err
						}
						functionEscapeKind = escapeKind
						functionHandleValue = handleValue
					}
				}
				functionValue = qualifyName(module, closure.Name)
				genericFunctionValue = len(closure.Decl.TypeParams) > 0
				functionCaptures = append([]frontend.ClosureCapture(nil), closure.Captures...)
				functionDirectSnapshotAlias = len(closure.Captures) > 0
			} else if functionTypeValue {
				switch init := s.Value.(type) {
				case *frontend.IdentExpr:
					resolved, err := validateFunctionTypeNamedSymbolBinding(
						s.Name,
						s.Type,
						init,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						true,
					)
					if err != nil {
						return err
					}
					functionValue = resolved
					if source, ok := locals[init.Name]; ok {
						if source.FunctionParamName != "" {
							functionParamName = source.FunctionParamName
						} else if source.FunctionTypeValue && source.FunctionValue == "" {
							functionParamName = init.Name
						}
						if len(source.FunctionCaptures) > 0 || len(source.FunctionEscapeCaptures) > 0 {
							functionCaptures = append([]frontend.ClosureCapture(nil), source.FunctionCaptures...)
							functionEscapeCaptures = append(
								[]frontend.ClosureCapture(nil),
								source.FunctionEscapeCaptures...,
							)
						}
						functionDirectSnapshotAlias = source.FunctionDirectSnapshotAlias
						functionEscapeKind = source.FunctionEscapeKind
						functionHandleValue = source.FunctionHandleValue
						callableContract = cloneCallableContract(source.CallableContract)
						if len(functionCaptures) > 0 && !functionHandleValue {
							captureSlots, err := functionCaptureSlotCount(functionCaptures, types)
							if err != nil {
								return err
							}
							if captureSlots > FnPtrEnvSlotCount {
								escapeKind, handleValue, err := requireCallableContractForOversizedCaptures(
									init.At,
									s.Name,
									functionCaptures,
									callableContract,
									types,
								)
								if err != nil {
									return err
								}
								functionEscapeKind = escapeKind
								functionHandleValue = handleValue
							}
						}
					}
				case *frontend.FieldAccessExpr:
					fieldInfo, ok, err := resolveFunctionFieldArgument(init, locals)
					if err != nil {
						return err
					}
					if ok && fieldInfo.FunctionValue == "" && functionFieldInfoHasTargetSet(fieldInfo) {
						targetInfo := LocalInfo{
							FunctionTypeValue:       true,
							FunctionParamTypes:      append([]string(nil), functionParamTypes...),
							FunctionParamOwnership:  append([]string(nil), functionParamOwnership...),
							FunctionReturnType:      functionReturnType,
							FunctionReturnOwnership: functionReturnOwnership,
							FunctionThrowsType:      functionThrowsType,
							FunctionEffects:         append([]string(nil), functionEffects...),
						}
						fieldSig, err := functionFieldInfoSig(fieldInfo)
						if err != nil {
							return err
						}
						if err := validateFunctionInfoAssignable(
							s.Name,
							targetInfo,
							fieldSig,
							init.At,
						); err != nil {
							return err
						}
						functionParamName = fieldInfo.FunctionParamName
						functionCaptures = append([]frontend.ClosureCapture(nil), fieldInfo.FunctionCaptures...)
						functionEscapeCaptures = append(
							[]frontend.ClosureCapture(nil),
							fieldInfo.FunctionEscapeCaptures...,
						)
						functionDirectSnapshotAlias = fieldInfo.FunctionDirectSnapshotAlias
						callableContract = cloneCallableContract(fieldInfo.CallableContract)
						break
					}
					if !ok || fieldInfo.FunctionValue == "" {
						if globalInfo, globalSig, globalOK, err := resolveFunctionTypedGlobalFieldAccess(
							init,
							globals,
							funcs,
						); err != nil {
							return err
						} else if globalOK {
							if globalSig.Generic {
								return unsupportedGenericFunctionTypedLocalInitializerError(
									init.At,
									callbackArgumentName(init),
									s.Name,
								)
							}
							if err := validateFunctionTypeSymbolSignature(
								s.Name,
								s.Type,
								globalSig,
								module,
								imports,
								init.At,
							); err != nil {
								return err
							}
							functionValue = globalInfo.FunctionValue
							break
						}
						return unsupportedFunctionTypedLocalInitializerSourceError(init.At, s.Name)
					}
					targetSig, ok := funcs[fieldInfo.FunctionValue]
					if !ok {
						return fmt.Errorf(
							"%s: unknown function symbol '%s'",
							frontend.FormatPos(init.At),
							fieldInfo.FunctionValue,
						)
					}
					if targetSig.Generic {
						return unsupportedGenericFunctionTypedLocalInitializerError(
							init.At,
							callbackArgumentName(init),
							s.Name,
						)
					}
					fieldSig, err := functionFieldInfoSig(fieldInfo)
					if err != nil {
						return err
					}
					if err := validateFunctionTypeSymbolSignature(
						s.Name,
						s.Type,
						fieldSig,
						module,
						imports,
						init.At,
					); err != nil {
						return err
					}
					functionValue = fieldInfo.FunctionValue
					functionParamName = fieldInfo.FunctionParamName
					functionCaptures = append([]frontend.ClosureCapture(nil), fieldInfo.FunctionCaptures...)
					functionEscapeCaptures = append(
						[]frontend.ClosureCapture(nil),
						fieldInfo.FunctionEscapeCaptures...,
					)
					functionDirectSnapshotAlias = fieldInfo.FunctionDirectSnapshotAlias
					functionEscapeKind = fieldInfo.FunctionEscapeKind
					functionHandleValue = fieldInfo.FunctionHandleValue
					callableContract = cloneCallableContract(fieldInfo.CallableContract)
				case *frontend.CallExpr:
					resolved, err := validateFunctionTypeReturnCallBinding(
						s.Name,
						s.Type,
						init,
						funcs,
						module,
						imports,
					)
					if err != nil {
						return err
					}
					functionValue = resolved
					metadataValue,
						metadataCaptures,
						metadataEscapeCaptures,
						metadataParamName,
						err := functionAssignmentMetadataWithReturnParamRefs(

						init,

						locals,

						globals,

						funcs,

						types,

						module,

						imports,
					)
					if err != nil {
						return err
					}
					if metadataValue != "" {
						functionValue = metadataValue
					}
					functionParamName = metadataParamName
					functionCaptures = append([]frontend.ClosureCapture(nil), metadataCaptures...)
					functionEscapeCaptures = append([]frontend.ClosureCapture(nil), metadataEscapeCaptures...)
					functionReturnSnapshotAlias = isFunctionReturnSnapshotAlias(
						init,
						funcs,
						metadataCaptures,
						metadataEscapeCaptures,
						metadataParamName,
					)
					functionDirectSnapshotAlias = false
					if callSig, ok := funcs[init.Name]; ok && callSig.ReturnFunctionHandleValue {
						functionEscapeKind = callSig.ReturnFunctionEscapeKind
						functionHandleValue = callSig.ReturnFunctionHandleValue
					}
					callableContract, err = functionAssignmentCallableContract(
						init,
						locals,
						funcs,
						module,
						imports,
					)
					if err != nil {
						return err
					}
				default:
					return unsupportedFunctionTypedLocalInitializerSourceError(s.At, s.Name)
				}
				functionTouchesMutableGlobals, err = functionAssignmentValueTouchesMutableGlobals(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				)
				if err != nil {
					return err
				}
			}
			localSlotCount := info.SlotCount
			if functionTypeValue && functionHandleValue {
				localSlotCount = CallableHandleSlotCount
			}
			surfaceFramePixelsSource := ""
			if source, ok := surfaceFramePixelsSourceExpr(s.Value, locals, globals, types, nil); ok {
				surfaceFramePixelsSource = source
			}
			locals[s.Name] = LocalInfo{
				Base:                          *slotIndex,
				SlotCount:                     localSlotCount,
				TypeName:                      resolved,
				Mutable:                       s.Mutable,
				Const:                         s.Const,
				FunctionValue:                 functionValue,
				FunctionParamName:             functionParamName,
				GenericFunctionValue:          genericFunctionValue,
				FunctionCaptures:              functionCaptures,
				FunctionEscapeCaptures:        functionEscapeCaptures,
				FunctionTouchesMutableGlobals: functionTouchesMutableGlobals,
				FunctionReturnSnapshotAlias:   functionReturnSnapshotAlias,
				FunctionDirectSnapshotAlias:   functionDirectSnapshotAlias,
				FunctionEscapeKind:            functionEscapeKind,
				FunctionHandleValue:           functionHandleValue,
				FunctionTypeValue:             functionTypeValue,
				FunctionParamTypes:            functionParamTypes,
				FunctionParamOwnership:        functionParamOwnership,
				FunctionReturnType:            functionReturnType,
				FunctionReturnOwnership:       functionReturnOwnership,
				FunctionThrowsType:            functionThrowsType,
				FunctionEffects:               functionEffects,
				FunctionFields:                functionFields,
				EnumPayloadFunctions:          enumPayloadFunctions,
				EnumPayloadFields:             enumPayloadFields,
				CallableContract:              cloneCallableContract(callableContract),
				SurfaceFramePixelsSource:      surfaceFramePixelsSource,
			}
			if scopes != nil {
				scopes.localScopes[s.Name] = scopes.currentScopeID()
			}
			*slotIndex += localSlotCount
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.IslandStmt:
			if _, exists := globals[s.Name]; exists {
				return fmt.Errorf(
					"%s: local '%s' conflicts with global '%s'",
					frontend.FormatPos(s.At),
					s.Name,
					s.Name,
				)
			}
			if _, exists := locals[s.Name]; exists {
				return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(s.At), s.Name)
			}
			islandInfo, err := ensureTypeInfo("island", types)
			if err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			scopeID := regionNone
			if scopes != nil {
				scopeID = scopes.enterScope()
				scopes.localScopes[s.Name] = scopeID
				scopes.islandScopes[s.Name] = scopeID
			}
			locals[s.Name] = LocalInfo{
				Base:      *slotIndex,
				SlotCount: islandInfo.SlotCount,
				TypeName:  "island",
				Mutable:   false,
			}
			*slotIndex += islandInfo.SlotCount
			if err := collectLocals(
				s.Body,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
		case *frontend.IfStmt:
			if err := collectExprLocals(
				s.Cond,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			thenScopeID := regionNone
			elseScopeID := regionNone
			if scopes != nil {
				thenScopeID = scopes.enterScope()
			}
			if err := collectLocals(
				s.Then,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
			if len(s.Else) > 0 {
				if scopes != nil {
					elseScopeID = scopes.enterScope()
				}
				if err := collectLocals(
					s.Else,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
				if scopes != nil {
					scopes.exitScope()
				}
			}
			if scopes != nil {
				scopes.ifScopes[s] = branchScopeInfo{thenID: thenScopeID, elseID: elseScopeID}
			}
		case *frontend.IfLetStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			valueType, err := inferExprTypeForDecl(s.Value, locals, globals, funcs, types, module, imports)
			if err != nil {
				return fmt.Errorf("%s: cannot infer if-let value type: %v", frontend.FormatPos(s.At), err)
			}
			valueInfo, err := ensureTypeInfo(valueType, types)
			if err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			if s.Pattern == nil && valueInfo.Kind != TypeOptional {
				return fmt.Errorf(
					"%s: if let requires optional value, got '%s'",
					frontend.FormatPos(s.At),
					valueType,
				)
			}
			if s.Pattern != nil && valueInfo.Kind != TypeOptional && valueInfo.Kind != TypeEnum {
				return fmt.Errorf(
					"%s: if let pattern requires optional or enum value, got '%s'",
					frontend.FormatPos(s.At),
					valueType,
				)
			}
			if s.Pattern == nil {
				if _, exists := globals[s.Name]; exists {
					return fmt.Errorf(
						"%s: local '%s' conflicts with global '%s'",
						frontend.FormatPos(s.At),
						s.Name,
						s.Name,
					)
				}
			}
			elemInfo, err := ensureTypeInfo(valueInfo.ElemType, types)
			if s.Pattern == nil && err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			s.ValueLocal = uniqueHiddenLocal("__iflet_value", s.At, locals)
			locals[s.ValueLocal] = LocalInfo{
				Base:      *slotIndex,
				SlotCount: valueInfo.SlotCount,
				TypeName:  valueType,
				Mutable:   false,
			}
			if scopes != nil {
				scopes.localScopes[s.ValueLocal] = scopes.currentScopeID()
			}
			*slotIndex += valueInfo.SlotCount
			thenScopeID := regionNone
			elseScopeID := regionNone
			if scopes != nil {
				thenScopeID = scopes.enterScope()
			}
			if s.Pattern == nil {
				if err := collectScopedLocal(s.Name, LocalInfo{
					Base:      *slotIndex,
					SlotCount: elemInfo.SlotCount,
					TypeName:  valueInfo.ElemType,
					Mutable:   false,
				}, s.At, locals, slotIndex, scopes); err != nil {
					return err
				}
			} else if err := collectPatternLocals(
				s.Pattern,
				valueType,
				locals,
				slotIndex,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if err := collectLocals(
				s.Then,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
			if len(s.Else) > 0 {
				if scopes != nil {
					elseScopeID = scopes.enterScope()
				}
				if err := collectLocals(
					s.Else,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
				if scopes != nil {
					scopes.exitScope()
				}
			}
			if scopes != nil {
				scopes.ifLetScopes[s] = branchScopeInfo{thenID: thenScopeID, elseID: elseScopeID}
			}
		case *frontend.WhileStmt:
			if err := collectExprLocals(
				s.Cond,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			scopeID := regionNone
			if scopes != nil {
				scopeID = scopes.enterScope()
			}
			if err := collectLocals(
				s.Body,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
				scopes.whileScopes[s] = scopeID
			}
		case *frontend.ForRangeStmt:
			if s.Iterable != nil {
				if err := collectExprLocals(
					s.Iterable,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			} else {
				if err := collectExprLocals(
					s.Start,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
				if err := collectExprLocals(
					s.End,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			scopeID := regionNone
			if scopes != nil {
				scopeID = scopes.enterScope()
			}
			if _, exists := globals[s.Name]; exists {
				return fmt.Errorf(
					"%s: local '%s' conflicts with global '%s'",
					frontend.FormatPos(s.At),
					s.Name,
					s.Name,
				)
			}
			if _, exists := locals[s.Name]; exists {
				return fmt.Errorf("%s: duplicate local '%s'", frontend.FormatPos(s.At), s.Name)
			}
			loopType := "i32"
			var iterableInfo *TypeInfo
			if s.Iterable != nil {
				iterType, err := inferExprTypeForDecl(
					s.Iterable,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				)
				if err != nil {
					return fmt.Errorf("%s: cannot infer for collection type: %v", frontend.FormatPos(s.At), err)
				}
				elemType, err := collectionElementType(iterType, types)
				if err != nil {
					return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
				}
				iterableInfo, err = ensureTypeInfo(iterType, types)
				if err != nil {
					return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
				}
				loopType = elemType
			}
			info, err := ensureTypeInfo(loopType, types)
			if err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			locals[s.Name] = LocalInfo{
				Base:      *slotIndex,
				SlotCount: info.SlotCount,
				TypeName:  loopType,
				Mutable:   false,
			}
			if scopes != nil {
				scopes.localScopes[s.Name] = scopes.currentScopeID()
			}
			*slotIndex += info.SlotCount
			if s.Iterable != nil {
				s.IterableLocal = uniqueHiddenLocal("__for_iter", s.At, locals)
				locals[s.IterableLocal] = LocalInfo{
					Base:      *slotIndex,
					SlotCount: iterableInfo.SlotCount,
					TypeName:  iterableInfo.Name,
					Mutable:   false,
				}
				if scopes != nil {
					scopes.localScopes[s.IterableLocal] = scopes.currentScopeID()
				}
				*slotIndex += iterableInfo.SlotCount
				s.IndexLocal = uniqueHiddenLocal("__for_index", s.At, locals)
				indexInfo := types["i32"]
				locals[s.IndexLocal] = LocalInfo{
					Base:      *slotIndex,
					SlotCount: indexInfo.SlotCount,
					TypeName:  "i32",
					Mutable:   false,
				}
				if scopes != nil {
					scopes.localScopes[s.IndexLocal] = scopes.currentScopeID()
				}
				*slotIndex += indexInfo.SlotCount
			}
			s.EndLocal = uniqueHiddenLocal("__for_end", s.At, locals)
			locals[s.EndLocal] = LocalInfo{
				Base:      *slotIndex,
				SlotCount: 1,
				TypeName:  "i32",
				Mutable:   false,
			}
			if scopes != nil {
				scopes.localScopes[s.EndLocal] = scopes.currentScopeID()
			}
			*slotIndex += info.SlotCount
			if err := collectLocals(
				s.Body,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
				scopes.forScopes[s] = scopeID
			}
		case *frontend.MatchStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			scrutType, err := inferExprTypeForDecl(s.Value, locals, globals, funcs, types, module, imports)
			if err != nil {
				return fmt.Errorf("%s: cannot infer match value type: %v", frontend.FormatPos(s.At), err)
			}
			info, err := ensureTypeInfo(scrutType, types)
			if err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			if info.SlotCount != 1 && info.Kind != TypeOptional && info.Kind != TypeEnum {
				return fmt.Errorf("%s: match value must be single-slot", frontend.FormatPos(s.At))
			}
			s.ScrutineeLocal = uniqueHiddenLocal("__match_value", s.At, locals)
			locals[s.ScrutineeLocal] = LocalInfo{
				Base:      *slotIndex,
				SlotCount: info.SlotCount,
				TypeName:  scrutType,
				Mutable:   false,
			}
			if scopes != nil {
				scopes.localScopes[s.ScrutineeLocal] = scopes.currentScopeID()
			}
			*slotIndex += info.SlotCount
			caseScopeIDs := make([]int, len(s.Cases))
			scrutineeFunctionPayloads, err := enumPayloadFunctionValuesForMatchExpr(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				scrutType,
			)
			if err != nil {
				return err
			}
			for i, c := range s.Cases {
				if scopes != nil {
					caseScopeIDs[i] = scopes.enterScope()
				} else {
					caseScopeIDs[i] = regionNone
				}
				if some, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
					if info.Kind != TypeOptional {
						return fmt.Errorf(
							"%s: some pattern requires optional match value",
							frontend.FormatPos(some.At),
						)
					}
					if _, exists := globals[some.Name]; exists {
						return fmt.Errorf(
							"%s: local '%s' conflicts with global '%s'",
							frontend.FormatPos(some.At),
							some.Name,
							some.Name,
						)
					}
					elemInfo, err := ensureTypeInfo(info.ElemType, types)
					if err != nil {
						return fmt.Errorf("%s: %v", frontend.FormatPos(some.At), err)
					}
					if err := collectScopedLocal(some.Name, LocalInfo{
						Base:      *slotIndex,
						SlotCount: elemInfo.SlotCount,
						TypeName:  info.ElemType,
						Mutable:   false,
					}, some.At, locals, slotIndex, scopes); err != nil {
						return err
					}
				}
				if enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr); ok {
					caseType, caseInfo, found, err := resolveEnumCasePattern(enumPat, types, module, imports)
					if err != nil {
						return err
					}
					if !found || caseType != scrutType {
						return fmt.Errorf("%s: enum pattern type mismatch", frontend.FormatPos(enumPat.At))
					}
					if err := validateEnumCasePatternPayload(enumPat, caseType, caseInfo, module); err != nil {
						return err
					}
					for j, binding := range enumPat.Bindings {
						if _, exists := globals[binding]; exists {
							return fmt.Errorf(
								"%s: local '%s' conflicts with global '%s'",
								frontend.FormatPos(enumPat.At),
								binding,
								binding,
							)
						}
						slots := 1
						if j < len(caseInfo.PayloadSlots) {
							slots = caseInfo.PayloadSlots[j]
						}
						localInfo := LocalInfo{
							Base:      *slotIndex,
							SlotCount: slots,
							TypeName:  caseInfo.PayloadTypes[j],
							Mutable:   false,
						}
						if j < len(caseInfo.PayloadFunctionTypes) && caseInfo.PayloadFunctionTypes[j] {
							localInfo = functionLocalInfoForEnumPayload(caseInfo, j, FunctionFieldInfo{})
							localInfo.Base = *slotIndex
							localInfo.SlotCount = slots
							localInfo.TypeName = caseInfo.PayloadTypes[j]
						}
						if err := collectScopedLocal(
							binding,
							localInfo,
							enumPat.At,
							locals,
							slotIndex,
							scopes,
						); err != nil {
							return err
						}
					}
					if err := bindEnumPatternFunctionPayloadLocals(
						enumPat,
						scrutineeFunctionPayloads,
						locals,
						types,
						module,
						imports,
					); err != nil {
						return err
					}
				}
				if c.Guard != nil {
					if err := collectExprLocals(
						c.Guard,
						locals,
						slotIndex,
						funcs,
						types,
						module,
						imports,
						scopes,
						globals,
					); err != nil {
						return err
					}
				}
				if err := collectLocals(
					c.Body,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
				if scopes != nil {
					scopes.exitScope()
				}
			}
			if scopes != nil {
				scopes.matchCaseScopes[s] = caseScopeIDs
			}
		case *frontend.UnsafeStmt:
			scopeID := regionNone
			if scopes != nil {
				scopeID = scopes.enterScope()
			}
			if err := collectLocals(
				s.Body,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
				scopes.unsafeScopes[s] = scopeID
			}
		case *frontend.DeferStmt:
			scopeID := regionNone
			if scopes != nil {
				scopeID = scopes.enterScope()
			}
			if err := collectLocals(
				s.Body,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
				scopes.deferScopes[s] = scopeID
			}
		case *frontend.ExprStmt:
			if err := collectExprLocals(
				s.Expr,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.ReturnStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.PrintStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.FreeStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		case *frontend.AssignStmt:
			if err := rejectRepresentationMetadataExprAssignment(
				s.Target,
				locals,
				globals,
				types,
			); err != nil {
				return err
			}
			if err := collectExprLocals(
				s.Target,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if err := collectExprLocals(
				s.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if local, exists := locals[id.Name]; exists && local.Mutable {
					if local.FunctionTypeValue {
						if _, ok := s.Value.(*frontend.ClosureExpr); ok {
							_ = updateFunctionTypedLocalAssignmentMetadata(
								id.Name,
								s.Value,
								locals,
								globals,
								funcs,
								types,
								module,
								imports,
							)
							local = locals[id.Name]
						}
					}
					info, infoOK := types[local.TypeName]
					if infoOK && info.Kind == TypeEnum {
						payloads, err := enumPayloadFunctionsFromConstructor(
							info,
							s.Value,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
						)
						if err != nil {
							return err
						}
						if len(payloads) == 0 {
							payloads = enumPayloadFunctionsFromAlias(s.Value, locals)
						}
						if len(payloads) == 0 {
							payloads, err = enumPayloadFunctionsFromReturnCall(
								s.Value,
								locals,
								globals,
								funcs,
								types,
								module,
								imports,
								local.TypeName,
							)
							if err != nil {
								return err
							}
						}
						local.EnumPayloadFunctions = payloads
						locals[id.Name] = local
					}
					if infoOK && info.Kind == TypeStruct {
						payloadFields, err := enumPayloadFieldsFromReturnedStructExpr(
							local.TypeName,
							s.Value,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
						)
						if err != nil {
							return err
						}
						if len(payloadFields) > 0 || len(local.EnumPayloadFields) > 0 {
							local.EnumPayloadFields = cloneFunctionFieldMap(payloadFields)
							locals[id.Name] = local
						}
					}
				}
			} else {
				if targetName, fieldInfo, ok, err := functionFieldLocalInfoFromExpr(
					s.Target,
					locals,
					types,
				); err != nil {
					return err
				} else if ok {
					if _, closure := s.Value.(*frontend.ClosureExpr); closure {
						_ = updateFunctionTypedFieldAssignmentMetadata(
							targetName,
							fieldInfo,
							s.Value,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
						)
					}
				}
				targetType, err := inferExprTypeForDecl(
					s.Target,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				)
				if err != nil {
					return err
				}
				if info, ok := types[targetType]; ok && (info.Kind == TypeEnum || info.Kind == TypeStruct) {
					if err := updateEnumPayloadStructFieldAssignmentMetadata(
						s.Target,
						targetType,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// ---- checker_policy.go ----

func validateGenericFuncDecl(
	fn *frontend.FuncDecl,
	module string,
	imports map[string]string,
	protocolInfos map[string]genericProtocolInfo,
	types map[string]*TypeInfo,
) error {
	if len(fn.TypeParams) == 0 {
		return nil
	}
	params := map[string]struct{}{}
	for _, name := range fn.TypeParams {
		params[name] = struct{}{}
	}
	boundParams := map[string]struct{}{}
	for _, bound := range fn.TypeParamBounds {
		if _, ok := params[bound.Name]; !ok {
			return fmt.Errorf(
				"%s: generic bound references unknown type parameter '%s'",
				frontend.FormatPos(bound.At),
				bound.Name,
			)
		}
		boundParams[bound.Name] = struct{}{}
		if bound.Bound.Kind != frontend.TypeRefNamed || len(bound.Bound.TypeArgs) > 0 {
			return fmt.Errorf(
				"%s: generic bound for '%s' must name a protocol",
				frontend.FormatPos(bound.Bound.At),
				bound.Name,
			)
		}
		boundRef := bound.Bound
		resolved, err := resolveTypeName(&boundRef, module, imports)
		if err != nil {
			return err
		}
		proto, ok := protocolInfos[resolved]
		if !ok {
			if _, isType := types[resolved]; isType {
				return fmt.Errorf(
					"%s: generic bound '%s' for '%s' must name a protocol, got non-protocol type '%s'",
					frontend.FormatPos(bound.Bound.At),
					displayTypeName(resolved, module),
					bound.Name,
					displayTypeName(resolved, module),
				)
			}
			return fmt.Errorf(
				"%s: unknown protocol bound '%s' for generic parameter '%s'",
				frontend.FormatPos(bound.Bound.At),
				displayTypeName(resolved, module),
				bound.Name,
			)
		}
		if !symbolBelongsToModule(resolved, module) && !proto.public {
			return fmt.Errorf(
				"%s: private protocol '%s' is not visible from module '%s'",
				frontend.FormatPos(bound.Bound.At),
				resolved,
				module,
			)
		}
	}
	if err := validateGenericTypeRef(fn.ReturnType, params); err != nil {
		return fmt.Errorf("%s: %v", frontend.FormatPos(fn.ReturnType.At), err)
	}
	if fn.HasThrows {
		if err := validateGenericTypeRef(fn.Throws, params); err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(fn.Throws.At), err)
		}
	}
	for _, param := range fn.Params {
		if err := validateGenericTypeRef(param.Type, params); err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(param.At), err)
		}
	}
	if err := validateGenericBoundRequirementCalls(fn.Body, boundParams); err != nil {
		return err
	}
	return nil
}

func validateGenericBoundRequirementCalls(
	stmts []frontend.Stmt,
	boundParams map[string]struct{},
) error {
	if len(boundParams) == 0 {
		return nil
	}
	return walkGenericBoundRequirementCallsInStmts(stmts, boundParams)
}

func walkGenericBoundRequirementCallsInStmts(
	stmts []frontend.Stmt,
	boundParams map[string]struct{},
) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.ReturnStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.DeferStmt:
			if err := walkGenericBoundRequirementCallsInStmts(s.Body, boundParams); err != nil {
				return err
			}
		case *frontend.PrintStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.ExpectStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Cond, boundParams); err != nil {
				return err
			}
		case *frontend.FreeStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.LetStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.AssignStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Target, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
		case *frontend.IfStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Cond, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Then, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Else, boundParams); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Pattern, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Then, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Else, boundParams); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Cond, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Body, boundParams); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Start, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(s.End, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(s.Iterable, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Body, boundParams); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Value, boundParams); err != nil {
				return err
			}
			for i := range s.Cases {
				if err := walkGenericBoundRequirementCallsInExpr(s.Cases[i].Pattern, boundParams); err != nil {
					return err
				}
				if err := walkGenericBoundRequirementCallsInExpr(s.Cases[i].Guard, boundParams); err != nil {
					return err
				}
				if err := walkGenericBoundRequirementCallsInStmts(s.Cases[i].Body, boundParams); err != nil {
					return err
				}
			}
		case *frontend.UnsafeStmt:
			if err := walkGenericBoundRequirementCallsInStmts(s.Body, boundParams); err != nil {
				return err
			}
		case *frontend.IslandStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Size, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInStmts(s.Body, boundParams); err != nil {
				return err
			}
		case *frontend.ExprStmt:
			if err := walkGenericBoundRequirementCallsInExpr(s.Expr, boundParams); err != nil {
				return err
			}
		}
	}
	return nil
}

func walkGenericBoundRequirementCallsInExpr(
	expr frontend.Expr,
	boundParams map[string]struct{},
) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		if parts := strings.Split(e.Name, "."); len(parts) == 2 {
			if _, ok := boundParams[parts[0]]; ok {
				return fmt.Errorf(("%s: calling protocol requirement '%s' through generic bound " +
					"'%s' is not supported in this MVP; specialize the operation " +
					"outside the generic"), frontend.FormatPos(e.At), parts[1], parts[0])
			}
		}
		for _, arg := range e.Args {
			if err := walkGenericBoundRequirementCallsInExpr(arg, boundParams); err != nil {
				return err
			}
		}
	case *frontend.MatchExpr:
		if err := walkGenericBoundRequirementCallsInExpr(e.Value, boundParams); err != nil {
			return err
		}
		for i := range e.Cases {
			if err := walkGenericBoundRequirementCallsInExpr(e.Cases[i].Pattern, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(e.Cases[i].Guard, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(e.Cases[i].Value, boundParams); err != nil {
				return err
			}
		}
	case *frontend.CatchExpr:
		if err := walkGenericBoundRequirementCallsInExpr(e.Call, boundParams); err != nil {
			return err
		}
		for i := range e.Cases {
			if err := walkGenericBoundRequirementCallsInExpr(e.Cases[i].Pattern, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(e.Cases[i].Guard, boundParams); err != nil {
				return err
			}
			if err := walkGenericBoundRequirementCallsInExpr(e.Cases[i].Value, boundParams); err != nil {
				return err
			}
		}
	case *frontend.UnaryExpr:
		return walkGenericBoundRequirementCallsInExpr(e.X, boundParams)
	case *frontend.BinaryExpr:
		if err := walkGenericBoundRequirementCallsInExpr(e.Left, boundParams); err != nil {
			return err
		}
		return walkGenericBoundRequirementCallsInExpr(e.Right, boundParams)
	case *frontend.FieldAccessExpr:
		return walkGenericBoundRequirementCallsInExpr(e.Base, boundParams)
	case *frontend.IndexExpr:
		if err := walkGenericBoundRequirementCallsInExpr(e.Base, boundParams); err != nil {
			return err
		}
		return walkGenericBoundRequirementCallsInExpr(e.Index, boundParams)
	case *frontend.TryExpr:
		return walkGenericBoundRequirementCallsInExpr(e.X, boundParams)
	case *frontend.AwaitExpr:
		return walkGenericBoundRequirementCallsInExpr(e.X, boundParams)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := walkGenericBoundRequirementCallsInExpr(field.Value, boundParams); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			return walkGenericBoundRequirementCallsInStmts(e.Decl.Body, boundParams)
		}
	}
	return nil
}

func validateSemanticClauses(fn *frontend.FuncDecl) error {
	return semanticspolicy.ValidateSemanticClauses(
		fn,
		constI32,
		privacyDiagnosticf,
		budgetDiagnosticf,
	)
}

func validateBudgetContexts(world *module.World, funcs map[string]FuncSig) error {
	if world == nil {
		return nil
	}
	for _, file := range world.Files {
		if file == nil || world.InterfaceModules[file.Module] {
			continue
		}
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for _, fn := range file.Funcs {
			if fn == nil || len(fn.TypeParams) > 0 {
				continue
			}
			callerName := checkedFuncFullName(file.Module, fn)
			callerSig, ok := funcs[callerName]
			if !ok {
				continue
			}
			if err := validateBudgetContextsInStmts(
				fn.Body,
				callerName,
				callerSig,
				funcs,
				file.Module,
				imports,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBudgetContextsInStmts(
	stmts []frontend.Stmt,
	callerName string,
	callerSig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.AssignStmt:
			if err := validateBudgetContextsInExpr(
				s.Target,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ExprStmt:
			if err := validateBudgetContextsInExpr(
				s.Expr,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ReturnStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.PrintStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ExpectStmt:
			if err := validateBudgetContextsInExpr(
				s.Cond,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.FreeStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.IfStmt:
			if err := validateBudgetContextsInExpr(
				s.Cond,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Then,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Else,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Then,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Else,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := validateBudgetContextsInExpr(
				s.Cond,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if s.Iterable != nil {
				if err := validateBudgetContextsInExpr(
					s.Iterable,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
			} else {
				if err := validateBudgetContextsInExpr(
					s.Start,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
				if err := validateBudgetContextsInExpr(
					s.End,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
			}
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			if err := validateBudgetContextsInExpr(
				s.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			for _, c := range s.Cases {
				if !c.Default {
					if err := validateBudgetContextsInExpr(
						c.Pattern,
						callerName,
						callerSig,
						funcs,
						module,
						imports,
					); err != nil {
						return err
					}
				}
				if err := validateBudgetContextsInExpr(
					c.Guard,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
				if err := validateBudgetContextsInStmts(
					c.Body,
					callerName,
					callerSig,
					funcs,
					module,
					imports,
				); err != nil {
					return err
				}
			}
		case *frontend.UnsafeStmt:
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.DeferStmt:
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		case *frontend.IslandStmt:
			if err := validateBudgetContextsInExpr(
				s.Size,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInStmts(
				s.Body,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBudgetContextsInExpr(
	expr frontend.Expr,
	callerName string,
	callerSig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		resolved := e.Name
		if builtin, ok := ResolveBuiltinAlias(resolved); ok {
			resolved = builtin
		}
		if err := validateBudgetSpawnContext(
			e,
			resolved,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		if targetSig, ok := funcs[resolved]; ok {
			if err := validateBudgetContextEdge(
				e.At,
				callerName,
				callerSig,
				"call to '"+resolved+"'",
				targetSig,
			); err != nil {
				return err
			}
		}
		for _, arg := range e.Args {
			if err := validateBudgetContextsInExpr(
				arg,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.FieldAccessExpr:
		return validateBudgetContextsInExpr(e.Base, callerName, callerSig, funcs, module, imports)
	case *frontend.IndexExpr:
		if err := validateBudgetContextsInExpr(
			e.Base,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		return validateBudgetContextsInExpr(e.Index, callerName, callerSig, funcs, module, imports)
	case *frontend.BinaryExpr:
		if err := validateBudgetContextsInExpr(
			e.Left,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		return validateBudgetContextsInExpr(e.Right, callerName, callerSig, funcs, module, imports)
	case *frontend.UnaryExpr:
		return validateBudgetContextsInExpr(e.X, callerName, callerSig, funcs, module, imports)
	case *frontend.TryExpr:
		return validateBudgetContextsInExpr(e.X, callerName, callerSig, funcs, module, imports)
	case *frontend.AwaitExpr:
		return validateBudgetContextsInExpr(e.X, callerName, callerSig, funcs, module, imports)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := validateBudgetContextsInExpr(
				field.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.MatchExpr:
		if err := validateBudgetContextsInExpr(
			e.Value,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		for _, c := range e.Cases {
			if err := validateBudgetContextsInExpr(
				c.Pattern,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Guard,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.CatchExpr:
		if err := validateBudgetContextsInExpr(
			e.Call,
			callerName,
			callerSig,
			funcs,
			module,
			imports,
		); err != nil {
			return err
		}
		for _, c := range e.Cases {
			if err := validateBudgetContextsInExpr(
				c.Pattern,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Guard,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := validateBudgetContextsInExpr(
				c.Value,
				callerName,
				callerSig,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		// Closure declarations are validated as synthetic functions in file.Funcs.
		// Re-validating here under the outer caller budget creates false positives
		// for closures that declare their own budget context.
		return nil
	}
	return nil
}

func validateBudgetSpawnContext(
	call *frontend.CallExpr,
	resolved string,
	callerName string,
	callerSig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	workerArg := -1
	contextName := ""
	switch resolved {
	case "core.spawn":
		workerArg = 0
		contextName = "spawn target"
	case "core.spawn_remote":
		workerArg = 1
		contextName = "spawn_remote target"
	case "core.task_spawn_i32", "core.task_spawn_i32_typed":
		workerArg = 0
		contextName = strings.TrimPrefix(resolved, "core.") + " target"
	case "core.task_spawn_group_i32", "core.task_spawn_group_i32_typed":
		workerArg = 1
		contextName = strings.TrimPrefix(resolved, "core.") + " target"
	}
	if workerArg < 0 || workerArg >= len(call.Args) {
		return nil
	}
	lit, ok := call.Args[workerArg].(*frontend.StringLitExpr)
	if !ok || len(lit.Value) == 0 {
		return nil
	}
	target, err := resolveKnownCallName(
		string(lit.Value),
		funcs,
		module,
		imports,
		call.At,
	)
	if err != nil {
		return err
	}
	targetSig, ok := funcs[target]
	if !ok {
		return nil
	}
	return validateBudgetContextEdge(
		call.At,
		callerName,
		callerSig,
		contextName+" '"+target+"'",
		targetSig,
	)
}

func validateBudgetContextEdge(
	pos frontend.Position,
	callerName string,
	callerSig FuncSig,
	context string,
	targetSig FuncSig,
) error {
	if !targetSig.HasBudget {
		return nil
	}
	required := targetSig.Budget
	if !callerSig.HasBudget {
		return budgetDiagnosticf(
			pos,
			"budget context for %s requires caller '%s' to declare budget at least %d",
			context,
			callerName,
			required,
		)
	}
	if callerSig.Budget < required {
		return budgetDiagnosticf(
			pos,
			"budget context for %s requires caller budget at least %d, got %d",
			context,
			required,
			callerSig.Budget,
		)
	}
	return nil
}

type functionClausePolicy struct {
	hasNoAlloc   bool
	hasNoBlock   bool
	hasRealtime  bool
	hasBudget    bool
	budget       int32
	hasPrivacy   bool
	consentParam string
}

func parseFunctionClausePolicy(fn *frontend.FuncDecl) (functionClausePolicy, error) {
	policy, err := semanticspolicy.ParseFunctionClausePolicy(
		fn,
		constI32,
		privacyDiagnosticf,
	)
	if err != nil {
		return functionClausePolicy{}, err
	}
	return functionClausePolicy{
		hasNoAlloc:   policy.HasNoAlloc,
		hasNoBlock:   policy.HasNoBlock,
		hasRealtime:  policy.HasRealtime,
		hasBudget:    policy.HasBudget,
		budget:       policy.Budget,
		hasPrivacy:   policy.HasPrivacy,
		consentParam: policy.ConsentParam,
	}, nil
}

func bindConsentTokenMoveOwnershipV1(
	fn *frontend.FuncDecl,
	policy functionClausePolicy,
) error {
	if fn == nil || policy.consentParam == "" {
		return nil
	}
	for i := range fn.Params {
		param := &fn.Params[i]
		if param.Name != policy.consentParam {
			continue
		}
		if param.Type.Name != "consent.token" {
			return privacyDiagnosticf(
				param.At,
				"semantic clause 'consent' parameter '%s' must have type consent.token",
				param.Name,
			)
		}
		switch param.Ownership {
		case "", "consume":
			param.Ownership = "consume"
			return nil
		default:
			return privacyDiagnosticf(
				param.At,
				("consent token parameter '%s' is move-only and must use consume " +
					"ownership"),
				param.Name,
			)
		}
	}
	return privacyDiagnosticf(
		fn.Pos,
		"semantic clause 'consent' references unknown parameter '%s'",
		policy.consentParam,
	)
}

func validateFunctionPolicyClauses(
	fn *frontend.FuncDecl,
	effects []string,
	paramTypes map[string]string,
	returnType string,
	throwsType string,
	types map[string]*TypeInfo,
) error {
	policy, err := parseFunctionClausePolicy(fn)
	if err != nil {
		return err
	}
	declaredEffects := effectSet(effects)
	hasEffect := func(name string) bool {
		_, ok := declaredEffects[name]
		return ok
	}

	if hasEffect("budget") && !policy.hasBudget {
		return budgetDiagnosticf(
			fn.Pos,
			"uses effect 'budget' requires semantic clause 'budget'",
		)
	}
	if policy.hasBudget && !hasEffect("budget") {
		return budgetDiagnosticf(
			fn.Pos,
			"semantic clause 'budget' requires function '%s' to declare uses effect 'budget'",
			fn.Name,
		)
	}
	if policy.hasNoAlloc && hasEffect("alloc") {
		return effectDiagnosticf(
			fn.Pos,
			"semantic clause 'noalloc' conflicts with declared effect 'alloc'",
		)
	}
	if policy.hasNoBlock {
		if blocked := firstForbiddenEffect(
			declaredEffects,
			[]string{"actors", "control", "io", "link", "mmio", "runtime"},
		); blocked != "" {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'noblock' conflicts with declared effect '%s'",
				blocked,
			)
		}
	}
	if policy.hasRealtime {
		if !policy.hasNoAlloc {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'realtime' requires semantic clause 'noalloc'",
			)
		}
		if !policy.hasNoBlock {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'realtime' requires semantic clause 'noblock'",
			)
		}
		if blocked := firstForbiddenEffect(
			declaredEffects,
			[]string{"actors", "alloc", "control", "io", "link", "mmio", "runtime"},
		); blocked != "" {
			return effectDiagnosticf(
				fn.Pos,
				"semantic clause 'realtime' conflicts with declared effect '%s'",
				blocked,
			)
		}
	}
	if policy.hasPrivacy && !hasEffect("privacy") {
		return privacyDiagnosticf(
			fn.Pos,
			"semantic clause 'privacy' requires function '%s' to declare uses effect 'privacy'",
			fn.Name,
		)
	}
	if hasEffect("privacy") && !policy.hasPrivacy {
		return privacyDiagnosticf(
			fn.Pos,
			"uses effect 'privacy' requires semantic clause 'privacy'",
		)
	}

	signatureHasSecret := typeUsesSecret(returnType, types) ||
		typeUsesSecret(throwsType, types)
	for _, paramType := range paramTypes {
		if typeUsesSecret(paramType, types) {
			signatureHasSecret = true
		}
	}
	if functionDeclSignatureUsesSecret(fn, types) {
		signatureHasSecret = true
	}
	if signatureHasSecret && !policy.hasPrivacy {
		return privacyDiagnosticf(
			fn.Pos,
			"secret types in function signature require semantic clause 'privacy'",
		)
	}
	if signatureHasSecret && policy.consentParam == "" {
		return privacyDiagnosticf(
			fn.Pos,
			"secret types in function signature require semantic clause consent(<token>)",
		)
	}
	if policy.consentParam != "" {
		if !policy.hasPrivacy {
			return privacyDiagnosticf(
				fn.Pos,
				"semantic clause 'consent' requires semantic clause 'privacy'",
			)
		}
		paramType, ok := paramTypes[policy.consentParam]
		if !ok {
			return privacyDiagnosticf(
				fn.Pos,
				"semantic clause 'consent' references unknown parameter '%s'",
				policy.consentParam,
			)
		}
		if paramType != "consent.token" {
			return privacyDiagnosticf(
				fn.Pos,
				"semantic clause 'consent' parameter '%s' must have type consent.token",
				policy.consentParam,
			)
		}
	}
	return nil
}

func validateExportedOpaqueABISignature(
	module string,
	fn *frontend.FuncDecl,
	paramTypes map[string]string,
	returnType string,
	types map[string]*TypeInfo,
) error {
	if fn == nil || fn.ExportName == "" {
		return nil
	}
	allowRuntimeHandles := isInternalRuntimeABIExport(module, fn)
	for _, param := range fn.Params {
		paramType := paramTypes[param.Name]
		if param.Ownership != "" {
			return effectDiagnosticf(
				param.At,
				("exported function '%s' cannot expose ownership marker '%s' " +
					"on parameter '%s'; export a plain FFI-safe wrapper"),
				fn.Name,
				param.Ownership,
				param.Name,
			)
		}
		if isOpaqueCapabilityTokenType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque capability token '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if isOpaqueIslandHandleType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque island handle '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if isFunctionTypedABIValueType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose function-typed value '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if !allowRuntimeHandles {
			if exposure, ok := exportedBoolABIExposureForType(paramType, types); ok {
				return effectDiagnosticf(
					param.At,
					"exported function '%s' cannot expose %s '%s' in parameter '%s'",
					fn.Name,
					exposure.Kind,
					exposure.TypeName,
					param.Name,
				)
			}
		}
		if exposure, ok := exportedRawViewABIExposureForType(paramType, types); ok {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose %s '%s' in parameter '%s'",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
				param.Name,
			)
		}
		if !allowRuntimeHandles && isOpaqueRuntimeHandleType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque runtime handle '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if exposure, ok := exportedOpaqueABIExposureForType(paramType, types, allowRuntimeHandles); ok {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose %s '%s' through parameter '%s' type '%s'",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
				param.Name,
				paramType,
			)
		}
	}
	if isOpaqueCapabilityTokenType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque capability token '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if isOpaqueIslandHandleType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque island handle '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if isFunctionTypedABIValueType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose function-typed value '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if !allowRuntimeHandles {
		if exposure, ok := exportedBoolABIExposureForType(returnType, types); ok {
			return effectDiagnosticf(
				fn.ReturnType.At,
				"exported function '%s' cannot expose %s '%s' in return type",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
			)
		}
	}
	if exposure, ok := exportedRawViewABIExposureForType(returnType, types); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose %s '%s' in return type",
			fn.Name,
			exposure.Kind,
			exposure.TypeName,
		)
	}
	if !allowRuntimeHandles && isOpaqueRuntimeHandleType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque runtime handle '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if exposure, ok := exportedOpaqueABIExposureForType(returnType, types, allowRuntimeHandles); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose %s '%s' through return type '%s'",
			fn.Name,
			exposure.Kind,
			exposure.TypeName,
			returnType,
		)
	}
	for _, param := range fn.Params {
		paramType := paramTypes[param.Name]
		if exposure, ok := exportedDefaultStructABIExposureForType(paramType, types); ok {
			return effectDiagnosticf(
				param.At,
				("exported function '%s' parameter '%s' type '%s' requires " +
					"explicit repr(C); default Tetra layout is compiler-owned " +
					"and has no public ABI"),
				fn.Name,
				param.Name,
				exposure.TypeName,
			)
		}
	}
	if exposure, ok := exportedDefaultStructABIExposureForType(returnType, types); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			("exported function '%s' return type '%s' requires explicit " +
				"repr(C); default Tetra layout is compiler-owned and has no " +
				"public ABI"),
			fn.Name,
			exposure.TypeName,
		)
	}
	return nil
}

// ---- checker_resource_sources.go ----

func resourceSourceForCallProvenance(
	args []frontend.Expr,
	sig FuncSig,
	provenance ResourceProvenance,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	pos frontend.Position,
) (resourceSourceResult, error) {
	if provenance.ParamIndex < 0 || provenance.ParamIndex >= len(args) ||
		provenance.ParamIndex >= len(sig.ParamTypes) {
		return resourceSourceResult{}, fmt.Errorf(
			"%s: invalid resource signature",
			frontend.FormatPos(pos),
		)
	}
	if provenance.ParamPath == "" {
		return resourceSourceForExpr(
			args[provenance.ParamIndex],
			funcs,
			module,
			imports,
			state,
		)
	}
	return resourceSourceForExprLeaf(
		args[provenance.ParamIndex],
		sig.ParamTypes[provenance.ParamIndex],
		provenance.ParamPath,
		funcs,
		types,
		module,
		imports,
		state,
	)
}

func resourceSourceForExpr(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	if expr == nil || state == nil {
		return resourceSourceResult{}, nil
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return resourceSourceForPath(e.Name, state), nil
	case *frontend.FieldAccessExpr:
		path, ok := resourcePathForExpr(e)
		if !ok {
			return resourceSourceResult{}, nil
		}
		return resourceSourceForPath(path, state), nil
	case *frontend.TryExpr:
		return resourceSourceForExpr(e.X, funcs, module, imports, state)
	case *frontend.AwaitExpr:
		return resourceSourceForExpr(e.X, funcs, module, imports, state)
	case *frontend.CallExpr:
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return resourceSourceResult{}, err
		}
		sig, ok := funcs[resolved]
		if !ok || sig.ReturnResourceParam < 0 {
			if ok && sig.ReturnResourceParam == regionUnknown {
				return resourceSourceResult{unknown: true}, nil
			}
			return resourceSourceResult{}, nil
		}
		if sig.ReturnResourceParam >= len(e.Args) {
			return resourceSourceResult{}, fmt.Errorf(
				"%s: invalid resource signature for '%s'",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		if sig.ReturnResourcePath != "" {
			argPath, ok := resourcePathForExpr(e.Args[sig.ReturnResourceParam])
			if !ok {
				return resourceSourceResult{unknown: true}, nil
			}
			source := resourceSourceForPath(joinResourcePath(argPath, sig.ReturnResourcePath), state)
			if !source.known && !source.unknown {
				return resourceSourceResult{unknown: true}, nil
			}
			return source, nil
		}
		return resourceSourceForExpr(e.Args[sig.ReturnResourceParam], funcs, module, imports, state)
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			source := resourceSourceForPath(e.ResultLocal, state)
			if source.known || source.unknown {
				return source, nil
			}
		}
		var merged resourceSourceResult
		set := false
		for _, c := range e.Cases {
			source, err := resourceSourceForExpr(c.Value, funcs, module, imports, state)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.CatchExpr:
		merged, err := resourceSourceForExpr(e.Call, funcs, module, imports, state)
		if err != nil {
			return resourceSourceResult{}, err
		}
		set := true
		caseScopes := state.catchExprScopes[e]
		for i, c := range e.Cases {
			caseScopeID := regionNone
			if i < len(caseScopes) {
				caseScopeID = caseScopes[i]
			}
			if caseScopeID == regionNone {
				caseScopeID = patternBindingScopeID(c.Pattern, state)
			}
			var source resourceSourceResult
			err := withActiveScope(state, caseScopeID, func() error {
				var err error
				source, err = resourceSourceForExpr(c.Value, funcs, module, imports, state)
				return err
			})
			if err != nil {
				return resourceSourceResult{}, err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	default:
		return resourceSourceResult{}, nil
	}
}

func mergeResourceSourceResults(a, b resourceSourceResult) resourceSourceResult {
	if a.ambiguous || b.ambiguous {
		return resourceSourceResult{ambiguous: true}
	}
	if a.unknown || b.unknown {
		return resourceSourceResult{unknown: true}
	}
	if !a.known && !b.known {
		return resourceSourceResult{}
	}
	if a.known && b.known && a.name == b.name {
		return a
	}
	return resourceSourceResult{ambiguous: true}
}

// ---- checker_resource_tracking.go ----

type flowSnapshot struct {
	reachable              bool
	consumedVars           map[string]frontend.Position
	maybeConsumedVars      map[string]ownershipJoinConflict
	ownershipAliases       map[string]string
	borrowedPtrAliases     map[string]string
	ownedRegionSliceOwners map[string]string
	ownedAllocationSlices  map[string]bool
	unknownVars            map[string]bool
	unknownConflicts       map[string]regionConflict
	awaitInvalidatedBorrow map[int]frontend.Position
	awaitInvalidatedPath   map[string]frontend.Position
	consumedResources      map[int]frontend.Position
	resourceVars           map[string]int
	unknownResources       map[int]bool
	finalizedResources     map[int]resourceFinalization
	deferCaptureFrames     []map[string]frontend.Position
}

type loopFlowExit struct {
	label string
	vars  map[string]int
	flow  flowSnapshot
	taint map[string]bool
}

type loopFlowFrame struct {
	breaks    []loopFlowExit
	continues []loopFlowExit
}

func snapshotFlow(state *regionState) flowSnapshot {
	return flowSnapshot{
		reachable:              state.reachable,
		consumedVars:           copyConsumedVars(state.consumedVars),
		maybeConsumedVars:      copyOwnershipJoinConflicts(state.maybeConsumedVars),
		ownershipAliases:       copyStringMap(state.ownershipAliases),
		borrowedPtrAliases:     copyStringMap(state.borrowedPtrAliases),
		ownedRegionSliceOwners: copyStringMap(state.ownedRegionSliceOwners),
		ownedAllocationSlices:  copyBoolMap(state.ownedAllocationSlices),
		unknownVars:            copyBoolMap(state.unknownVars),
		unknownConflicts:       copyRegionConflictMap(state.unknownConflicts),
		awaitInvalidatedBorrow: copyPositionByIntMap(state.awaitInvalidatedBorrow),
		awaitInvalidatedPath:   copyPositionByStringMap(state.awaitInvalidatedPath),
		consumedResources:      copyConsumedResources(state.consumedResources),
		resourceVars:           copyResourceVars(state.resourceVars),
		unknownResources:       copyUnknownResources(state.unknownResources),
		finalizedResources:     copyFinalizedResources(state.finalizedResources),
		deferCaptureFrames:     copyDeferCaptureFrames(state.deferCaptureFrames),
	}
}

func restoreFlow(state *regionState, snap flowSnapshot) {
	state.reachable = snap.reachable
	state.consumedVars = copyConsumedVars(snap.consumedVars)
	state.maybeConsumedVars = copyOwnershipJoinConflicts(snap.maybeConsumedVars)
	state.ownershipAliases = copyStringMap(snap.ownershipAliases)
	state.borrowedPtrAliases = copyStringMap(snap.borrowedPtrAliases)
	state.ownedRegionSliceOwners = copyStringMap(snap.ownedRegionSliceOwners)
	state.ownedAllocationSlices = copyBoolMap(snap.ownedAllocationSlices)
	state.unknownVars = copyBoolMap(snap.unknownVars)
	state.unknownConflicts = copyRegionConflictMap(snap.unknownConflicts)
	state.awaitInvalidatedBorrow = copyPositionByIntMap(snap.awaitInvalidatedBorrow)
	state.awaitInvalidatedPath = copyPositionByStringMap(snap.awaitInvalidatedPath)
	state.consumedResources = copyConsumedResources(snap.consumedResources)
	state.resourceVars = copyResourceVars(snap.resourceVars)
	state.unknownResources = copyUnknownResources(snap.unknownResources)
	state.finalizedResources = copyFinalizedResources(snap.finalizedResources)
	state.deferCaptureFrames = copyDeferCaptureFrames(snap.deferCaptureFrames)
}

func mergeFlow(state *regionState, a, b flowSnapshot) {
	mergeFlowWithLabels(state, a, b, "left", "right")
}

func mergeFlowWithLabels(
	state *regionState,
	a, b flowSnapshot,
	leftLabel, rightLabel string,
) {
	joined := semanticsflow.JoinWithLabels(
		canonicalFlowStateFromSnapshot(state, nil, a),
		canonicalFlowStateFromSnapshot(state, nil, b),
		leftLabel,
		rightLabel,
		flowJoinOptions(state),
	)
	restoreFlow(state, flowSnapshotFromCanonical(joined))
}

func canonicalFlowStateFromSnapshot(
	state *regionState,
	vars map[string]int,
	snap flowSnapshot,
) semanticsflow.FlowState {
	flow := semanticsflow.NewReachableState()
	flow.Reachable = snap.reachable
	flow.Availability = canonicalAvailabilityMap(snap)
	flow.OwnershipAliases = copyStringMap(snap.ownershipAliases)
	flow.BorrowedPointerOwners = copyStringMap(snap.borrowedPtrAliases)
	flow.RegionBindings = canonicalRegionBindings(vars)
	flow.RegionConflicts = canonicalRegionConflicts(snap.unknownConflicts)
	flow.ResourceIdentities = canonicalResourceIdentities(state, snap)
	flow.ResourceAvailability = canonicalResourceAvailability(snap.consumedResources)
	flow.ResourceFinalization = canonicalResourceFinalizations(snap.finalizedResources)
	flow.OwnedRegionSliceOwners = copyStringMap(snap.ownedRegionSliceOwners)
	flow.OwnedAllocationSlices = copyBoolMap(snap.ownedAllocationSlices)
	flow.AwaitInvalidatedBorrows = copyPositionByIntMap(snap.awaitInvalidatedBorrow)
	flow.AwaitInvalidatedPaths = copyPositionByStringMap(snap.awaitInvalidatedPath)
	flow.PendingDeferCaptures = copyDeferCaptureFrames(snap.deferCaptureFrames)
	return flow
}

func restoreCanonicalFlowState(state *regionState, flow semanticsflow.FlowState) {
	if state == nil {
		return
	}
	snap := flowSnapshotFromCanonical(flow)
	restoreFlow(state, snap)
	state.regionVars = regionVarsFromCanonical(flow.RegionBindings)
	state.unknownVars = unknownVarsFromCanonical(flow.RegionBindings)
	state.unknownConflicts = regionConflictsFromCanonical(flow.RegionConflicts)
	restoreResourceProvenanceFromCanonical(state, flow.ResourceIdentities)
}

func flowSnapshotFromCanonical(flow semanticsflow.FlowState) flowSnapshot {
	consumed, maybe := consumedVarsFromCanonical(flow.Availability)
	return flowSnapshot{
		reachable:              flow.Reachable,
		consumedVars:           consumed,
		maybeConsumedVars:      maybe,
		ownershipAliases:       copyStringMap(flow.OwnershipAliases),
		borrowedPtrAliases:     copyStringMap(flow.BorrowedPointerOwners),
		ownedRegionSliceOwners: copyStringMap(flow.OwnedRegionSliceOwners),
		ownedAllocationSlices:  copyBoolMap(flow.OwnedAllocationSlices),
		unknownVars:            unknownVarsFromCanonical(flow.RegionBindings),
		unknownConflicts:       regionConflictsFromCanonical(flow.RegionConflicts),
		awaitInvalidatedBorrow: copyPositionByIntMap(flow.AwaitInvalidatedBorrows),
		awaitInvalidatedPath:   copyPositionByStringMap(flow.AwaitInvalidatedPaths),
		consumedResources: consumedResourcesFromCanonical(
			flow.ResourceAvailability,
		),
		resourceVars:     resourceVarsFromCanonical(flow.ResourceIdentities),
		unknownResources: unknownResourcesFromCanonical(flow.ResourceIdentities),
		finalizedResources: resourceFinalizationsFromCanonical(
			flow.ResourceFinalization,
		),
		deferCaptureFrames: copyDeferCaptureFrames(flow.PendingDeferCaptures),
	}
}

func flowJoinOptions(state *regionState) semanticsflow.JoinOptions {
	return semanticsflow.JoinOptions{
		AllocateResourceID: func(merge semanticsflow.ResourceMerge) int {
			if state == nil {
				return 0
			}
			return state.allocateResourceID()
		},
	}
}

func canonicalAvailabilityMap(snap flowSnapshot) map[string]semanticsflow.Availability {
	out := map[string]semanticsflow.Availability{}
	names := make(map[string]struct{})
	for name := range snap.consumedVars {
		names[name] = struct{}{}
	}
	for name := range snap.maybeConsumedVars {
		names[name] = struct{}{}
	}
	for name := range names {
		if conflict, ok := snap.maybeConsumedVars[name]; ok {
			out[name] = semanticsflow.Availability{
				Kind:          semanticsflow.AvailabilityMaybeConsumed,
				Pos:           ownershipJoinConflictPosition(conflict),
				LeftLabel:     conflict.leftLabel,
				LeftConsumed:  conflict.leftConsumed,
				LeftPos:       conflict.leftPos,
				RightLabel:    conflict.rightLabel,
				RightConsumed: conflict.rightConsumed,
				RightPos:      conflict.rightPos,
			}
			continue
		}
		out[name] = semanticsflow.Availability{
			Kind: semanticsflow.AvailabilityConsumed,
			Pos:  snap.consumedVars[name],
		}
	}
	return out
}

func consumedVarsFromCanonical(
	availability map[string]semanticsflow.Availability,
) (map[string]frontend.Position, map[string]ownershipJoinConflict) {
	consumed := make(map[string]frontend.Position)
	maybe := make(map[string]ownershipJoinConflict)
	for name, state := range availability {
		switch state.Kind {
		case semanticsflow.AvailabilityConsumed:
			consumed[name] = state.Pos
		case semanticsflow.AvailabilityMaybeConsumed:
			pos := state.Pos
			if pos.Line == 0 {
				pos = earliestPosition(state.LeftPos, state.RightPos)
			}
			consumed[name] = pos
			maybe[name] = ownershipJoinConflict{
				leftLabel:     state.LeftLabel,
				leftConsumed:  state.LeftConsumed,
				leftPos:       state.LeftPos,
				rightLabel:    state.RightLabel,
				rightConsumed: state.RightConsumed,
				rightPos:      state.RightPos,
			}
		}
	}
	return consumed, maybe
}

func canonicalRegionBindings(
	vars map[string]int,
) map[string]semanticsflow.RegionBinding {
	out := map[string]semanticsflow.RegionBinding{}
	for name, regionID := range vars {
		switch regionID {
		case regionNone:
			continue
		case regionUnknown:
			out[name] = semanticsflow.RegionBinding{Kind: semanticsflow.RegionUnknown}
		default:
			out[name] = semanticsflow.RegionBinding{
				Kind:     semanticsflow.RegionExact,
				RegionID: regionID,
			}
		}
	}
	return out
}

func regionVarsFromCanonical(
	bindings map[string]semanticsflow.RegionBinding,
) map[string]int {
	out := make(map[string]int)
	for name, binding := range bindings {
		switch binding.Kind {
		case semanticsflow.RegionExact:
			out[name] = binding.RegionID
		case semanticsflow.RegionUnknown:
			out[name] = regionUnknown
		}
	}
	return out
}

func unknownVarsFromCanonical(
	bindings map[string]semanticsflow.RegionBinding,
) map[string]bool {
	out := make(map[string]bool)
	for name, binding := range bindings {
		if binding.Kind == semanticsflow.RegionUnknown {
			out[name] = true
		}
	}
	return out
}

func canonicalRegionConflicts(
	conflicts map[string]regionConflict,
) map[string]semanticsflow.RegionConflict {
	out := map[string]semanticsflow.RegionConflict{}
	for name, conflict := range conflicts {
		out[name] = semanticsflow.RegionConflict{
			LeftLabel:   conflict.leftLabel,
			LeftKind:    canonicalRegionKind(conflict.leftRegion),
			LeftRegion:  conflict.leftRegion,
			RightLabel:  conflict.rightLabel,
			RightKind:   canonicalRegionKind(conflict.rightRegion),
			RightRegion: conflict.rightRegion,
		}
	}
	return out
}

func regionConflictsFromCanonical(
	conflicts map[string]semanticsflow.RegionConflict,
) map[string]regionConflict {
	out := map[string]regionConflict{}
	for name, conflict := range conflicts {
		out[name] = regionConflict{
			leftLabel: conflict.LeftLabel,
			leftRegion: regionIDFromCanonicalConflict(
				conflict.LeftKind,
				conflict.LeftRegion,
			),
			rightLabel: conflict.RightLabel,
			rightRegion: regionIDFromCanonicalConflict(
				conflict.RightKind,
				conflict.RightRegion,
			),
		}
	}
	return out
}

func canonicalRegionKind(regionID int) semanticsflow.RegionBindingKind {
	switch regionID {
	case regionNone:
		return semanticsflow.RegionNone
	case regionUnknown:
		return semanticsflow.RegionUnknown
	default:
		return semanticsflow.RegionExact
	}
}

func regionIDFromCanonicalConflict(
	kind semanticsflow.RegionBindingKind,
	regionID int,
) int {
	switch kind {
	case semanticsflow.RegionExact:
		return regionID
	case semanticsflow.RegionUnknown:
		return regionUnknown
	default:
		return regionNone
	}
}

func canonicalResourceIdentities(
	state *regionState,
	snap flowSnapshot,
) map[string]semanticsflow.ResourceIdentity {
	out := map[string]semanticsflow.ResourceIdentity{}
	for name, id := range snap.resourceVars {
		identity := semanticsflow.ResourceIdentity{
			ID:      id,
			Unknown: snap.unknownResources[id],
		}
		if state != nil {
			if index, ok := state.resourceParamIndex[id]; ok {
				identity.HasParam = true
				identity.ParamIndex = index
				identity.ParamPath = state.resourceParamPath[id]
			}
		}
		out[name] = identity
	}
	return out
}

func resourceVarsFromCanonical(
	identities map[string]semanticsflow.ResourceIdentity,
) map[string]int {
	out := make(map[string]int)
	for name, identity := range identities {
		if identity.ID != 0 {
			out[name] = identity.ID
		}
	}
	return out
}

func unknownResourcesFromCanonical(
	identities map[string]semanticsflow.ResourceIdentity,
) map[int]bool {
	out := make(map[int]bool)
	for _, identity := range identities {
		if identity.ID != 0 && identity.Unknown {
			out[identity.ID] = true
		}
	}
	return out
}

func restoreResourceProvenanceFromCanonical(
	state *regionState,
	identities map[string]semanticsflow.ResourceIdentity,
) {
	if state == nil {
		return
	}
	for _, identity := range identities {
		if identity.ID == 0 || !identity.HasParam {
			continue
		}
		state.resourceParamIndex[identity.ID] = identity.ParamIndex
		state.resourceParamPath[identity.ID] = identity.ParamPath
	}
}

func canonicalResourceAvailability(
	consumed map[int]frontend.Position,
) map[int]semanticsflow.Availability {
	out := map[int]semanticsflow.Availability{}
	for id, pos := range consumed {
		out[id] = semanticsflow.Availability{
			Kind: semanticsflow.AvailabilityConsumed,
			Pos:  pos,
		}
	}
	return out
}

func consumedResourcesFromCanonical(
	availability map[int]semanticsflow.Availability,
) map[int]frontend.Position {
	out := make(map[int]frontend.Position)
	for id, state := range availability {
		switch state.Kind {
		case semanticsflow.AvailabilityConsumed:
			out[id] = state.Pos
		case semanticsflow.AvailabilityMaybeConsumed:
			out[id] = state.Pos
		}
	}
	return out
}

func canonicalResourceFinalizations(
	finalized map[int]resourceFinalization,
) map[int]semanticsflow.ResourceFinalization {
	out := map[int]semanticsflow.ResourceFinalization{}
	for id, final := range finalized {
		kind := semanticsflow.FinalizationExact
		if final.maybe {
			kind = semanticsflow.FinalizationMaybe
		}
		out[id] = semanticsflow.ResourceFinalization{
			Kind:           kind,
			State:          final.state,
			Pos:            final.pos,
			MayBeAvailable: final.mayBeAvailable,
			States:         copyPositionMap(final.states),
		}
	}
	return out
}

func resourceFinalizationsFromCanonical(
	finalized map[int]semanticsflow.ResourceFinalization,
) map[int]resourceFinalization {
	out := make(map[int]resourceFinalization)
	for id, final := range finalized {
		if final.Kind == semanticsflow.FinalizationLive {
			continue
		}
		out[id] = resourceFinalization{
			state:          final.State,
			pos:            final.Pos,
			maybe:          final.Kind == semanticsflow.FinalizationMaybe,
			mayBeAvailable: final.MayBeAvailable,
			states:         copyPositionMap(final.States),
		}
	}
	return out
}

func copyPositionMap(src map[string]frontend.Position) map[string]frontend.Position {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]frontend.Position, len(src))
	for key, pos := range src {
		dst[key] = pos
	}
	return dst
}

func copyDeferCaptureFrames(
	src []map[string]frontend.Position,
) []map[string]frontend.Position {
	if len(src) == 0 {
		return nil
	}
	dst := make([]map[string]frontend.Position, len(src))
	for i := range src {
		dst[i] = copyDeferCaptureFrame(src[i])
	}
	return dst
}

func copyDeferCaptureFrame(
	src map[string]frontend.Position,
) map[string]frontend.Position {
	dst := make(map[string]frontend.Position, len(src))
	for key, pos := range src {
		dst[key] = pos
	}
	return dst
}

func pushLoopFlowFrame(state *regionState) {
	if state == nil {
		return
	}
	state.loopFlowFrames = append(state.loopFlowFrames, loopFlowFrame{})
}

func popLoopFlowFrame(state *regionState) loopFlowFrame {
	if state == nil || len(state.loopFlowFrames) == 0 {
		return loopFlowFrame{}
	}
	frame := state.loopFlowFrames[len(state.loopFlowFrames)-1]
	state.loopFlowFrames = state.loopFlowFrames[:len(state.loopFlowFrames)-1]
	return frame
}

func recordLoopFlowExit(
	state *regionState,
	label string,
	analysis *functionAnalysisState,
) {
	if state == nil || len(state.loopFlowFrames) == 0 {
		return
	}
	exit := loopFlowExit{
		label: label,
		vars:  copyRegionVars(state.regionVars),
		flow:  snapshotFlow(state),
	}
	if analysis != nil {
		exit.taint = analysis.copySecretTaint()
	}
	frame := &state.loopFlowFrames[len(state.loopFlowFrames)-1]
	if label == "break" {
		frame.breaks = append(frame.breaks, exit)
		return
	}
	frame.continues = append(frame.continues, exit)
}

func clearInactiveLocalFlowExits(state *regionState, exits []loopFlowExit) {
	if state == nil {
		return
	}
	for i := range exits {
		clearInactiveLocalFlowExit(state, &exits[i])
	}
}

func clearInactiveLocalFlowExit(state *regionState, exit *loopFlowExit) {
	if state == nil || exit == nil {
		return
	}
	trimInactiveDeferCaptureFrames(state, &exit.flow)
	for name := range state.localScopes {
		if state.localNameActive(name) {
			continue
		}
		clearLocalFlowSnapshotTree(name, exit.vars, &exit.flow)
	}
}

func trimInactiveDeferCaptureFrames(state *regionState, flow *flowSnapshot) {
	if state == nil || flow == nil {
		return
	}
	active := len(state.deferCaptureFrames)
	if len(flow.deferCaptureFrames) <= active {
		return
	}
	flow.deferCaptureFrames = copyDeferCaptureFrames(flow.deferCaptureFrames[:active])
}

func clearLocalFlowSnapshotTree(name string, vars map[string]int, flow *flowSnapshot) {
	if name == "" || flow == nil {
		return
	}
	for path := range vars {
		if scopedLocalPath(name, path) {
			delete(vars, path)
		}
	}
	for path := range flow.consumedVars {
		if scopedLocalPath(name, path) {
			delete(flow.consumedVars, path)
		}
	}
	for path := range flow.maybeConsumedVars {
		if scopedLocalPath(name, path) {
			delete(flow.maybeConsumedVars, path)
		}
	}
	for path := range flow.unknownVars {
		if scopedLocalPath(name, path) {
			delete(flow.unknownVars, path)
		}
	}
	for path := range flow.unknownConflicts {
		if scopedLocalPath(name, path) {
			delete(flow.unknownConflicts, path)
		}
	}
	for path, source := range flow.ownershipAliases {
		if scopedLocalPath(name, path) || scopedLocalPath(name, source) {
			delete(flow.ownershipAliases, path)
		}
	}
	for path, owner := range flow.borrowedPtrAliases {
		if scopedLocalPath(name, path) || scopedLocalPath(name, owner) {
			delete(flow.borrowedPtrAliases, path)
		}
	}
	for path, owner := range flow.ownedRegionSliceOwners {
		if scopedLocalPath(name, path) || scopedLocalPath(name, owner) {
			delete(flow.ownedRegionSliceOwners, path)
		}
	}
	for path := range flow.ownedAllocationSlices {
		if scopedLocalPath(name, path) {
			delete(flow.ownedAllocationSlices, path)
		}
	}
	removedResourceIDs := map[int]struct{}{}
	for path, id := range flow.resourceVars {
		if scopedLocalPath(name, path) {
			if id != 0 {
				removedResourceIDs[id] = struct{}{}
			}
			delete(flow.resourceVars, path)
		}
	}
	pruneFlowSnapshotResourceIDs(flow, removedResourceIDs)
}

func pruneFlowSnapshotResourceIDs(flow *flowSnapshot, ids map[int]struct{}) {
	if flow == nil || len(ids) == 0 {
		return
	}
	for id := range ids {
		if flowSnapshotResourceIDReferenced(flow, id) {
			continue
		}
		delete(flow.consumedResources, id)
		delete(flow.unknownResources, id)
		delete(flow.finalizedResources, id)
	}
}

func flowSnapshotResourceIDReferenced(flow *flowSnapshot, id int) bool {
	if flow == nil || id == 0 {
		return false
	}
	for _, resourceID := range flow.resourceVars {
		if resourceID == id {
			return true
		}
	}
	for _, owner := range flow.ownedRegionSliceOwners {
		if ownerID, ok := ownedRegionSliceResourceID(owner); ok && ownerID == id {
			return true
		}
	}
	return false
}

func mergeLoopFlowExits(
	state *regionState,
	analysis *functionAnalysisState,
	exits []loopFlowExit,
) {
	if len(exits) == 0 {
		return
	}
	mergedVars := copyRegionVars(exits[0].vars)
	mergedFlow := exits[0].flow
	mergedTaint := cloneBoolMap(exits[0].taint)
	labels := []string{exits[0].label}
	for _, exit := range exits[1:] {
		leftLabel := strings.Join(labels, "/")
		mergeControlFlowWithLabels(
			state,
			analysis,
			mergedVars,
			mergedFlow,
			mergedTaint,
			exit.vars,
			exit.flow,
			exit.taint,
			leftLabel,
			exit.label,
		)
		mergedVars = copyRegionVars(state.regionVars)
		mergedFlow = snapshotFlow(state)
		if analysis != nil {
			mergedTaint = analysis.copySecretTaint()
		}
		labels = append(labels, exit.label)
	}
	state.regionVars = mergedVars
	restoreFlow(state, mergedFlow)
	if analysis != nil {
		analysis.restoreSecretTaint(mergedTaint)
	}
}

func canonicalLoopFlowExits(
	state *regionState,
	exits []loopFlowExit,
) semanticsflow.FlowState {
	if len(exits) == 0 {
		return semanticsflow.FlowState{Reachable: false}
	}
	merged := canonicalFlowStateFromSnapshot(state, exits[0].vars, exits[0].flow)
	merged.SecretTaint = cloneBoolMap(exits[0].taint)
	if len(exits) == 1 {
		return labelSingleLoopExitAvailability(merged, exits[0].label)
	}
	labels := []string{exits[0].label}
	for _, exit := range exits[1:] {
		right := canonicalFlowStateFromSnapshot(state, exit.vars, exit.flow)
		right.SecretTaint = cloneBoolMap(exit.taint)
		merged = semanticsflow.JoinWithLabels(
			merged,
			right,
			strings.Join(labels, "/"),
			exit.label,
			flowJoinOptions(state),
		)
		labels = append(labels, exit.label)
	}
	return merged
}

func labelSingleLoopExitAvailability(
	state semanticsflow.FlowState,
	label string,
) semanticsflow.FlowState {
	if label == "" {
		return state
	}
	for name, availability := range state.Availability {
		if availability.Kind != semanticsflow.AvailabilityConsumed {
			continue
		}
		state.Availability[name] = semanticsflow.Availability{
			Kind:          semanticsflow.AvailabilityMaybeConsumed,
			Pos:           availability.Pos,
			LeftLabel:     "",
			LeftConsumed:  false,
			RightLabel:    label,
			RightConsumed: true,
			RightPos:      availability.Pos,
		}
	}
	return state
}

func mergeControlFlowWithLabels(
	state *regionState,
	analysis *functionAnalysisState,
	leftVars map[string]int,
	leftFlow flowSnapshot,
	leftTaint map[string]bool,
	rightVars map[string]int,
	rightFlow flowSnapshot,
	rightTaint map[string]bool,
	leftLabel string,
	rightLabel string,
) {
	switch {
	case !leftFlow.reachable && !rightFlow.reachable:
		state.regionVars = copyRegionVars(leftVars)
		restoreFlow(state, leftFlow)
		state.reachable = false
		analysis.restoreSecretTaint(mergeSecretTaintMaps(leftTaint, rightTaint))
	case !leftFlow.reachable:
		state.regionVars = copyRegionVars(rightVars)
		restoreFlow(state, rightFlow)
		analysis.restoreSecretTaint(rightTaint)
	case !rightFlow.reachable:
		state.regionVars = copyRegionVars(leftVars)
		restoreFlow(state, leftFlow)
		analysis.restoreSecretTaint(leftTaint)
	default:
		joined := semanticsflow.JoinWithLabels(
			canonicalFlowStateFromSnapshot(state, leftVars, leftFlow),
			canonicalFlowStateFromSnapshot(state, rightVars, rightFlow),
			leftLabel,
			rightLabel,
			flowJoinOptions(state),
		)
		restoreCanonicalFlowState(state, joined)
		analysis.restoreSecretTaint(mergeSecretTaintMaps(leftTaint, rightTaint))
		recordMergeConflicts(state, leftVars, rightVars, leftLabel, rightLabel)
	}
}

func mergeExpressionFlowWithLabels(
	state *regionState,
	leftVars map[string]int,
	leftFlow flowSnapshot,
	rightVars map[string]int,
	rightFlow flowSnapshot,
	leftLabel string,
	rightLabel string,
) (map[string]int, flowSnapshot) {
	joined := semanticsflow.JoinWithLabels(
		canonicalFlowStateFromSnapshot(state, leftVars, leftFlow),
		canonicalFlowStateFromSnapshot(state, rightVars, rightFlow),
		leftLabel,
		rightLabel,
		flowJoinOptions(state),
	)
	restoreCanonicalFlowState(state, joined)
	recordMergeConflicts(state, leftVars, rightVars, leftLabel, rightLabel)
	return copyRegionVars(state.regionVars), snapshotFlow(state)
}

type resourceSourceResult struct {
	name      string
	known     bool
	ambiguous bool
	unknown   bool
}

func bindResourceFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if !isResourceHandleType(typeName) {
		state.bindResource(name, "", false)
		return nil
	}
	if typeName == surfaceSurfaceTypeName {
		if owner, ok := surfaceConstructedHandleOwnerPathExpr(expr); ok {
			if _, exists := state.resourceID(owner); exists {
				state.bindResource(name, owner, true)
				return nil
			}
		}
	}
	source, err := resourceSourceForExpr(expr, funcs, module, imports, state)
	if err != nil {
		return err
	}
	if source.ambiguous {
		return ownershipDiagnosticf(
			expr.Pos(),
			"resource expression mixes resource provenance",
		)
	}
	if source.unknown {
		state.bindUnknownResource(name)
		return nil
	}
	sourceName := ""
	if source.known {
		sourceName = source.name
		if _, consumed := state.consumedAt(sourceName); consumed {
			state.bindTransferredResource(name, sourceName)
			return nil
		}
	}
	state.bindResource(name, sourceName, true)
	return nil
}

func bindResourceTreeFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || name == "" {
		return nil
	}
	if handled, err := bindIslandCollectionTakeV12(name, expr, state); handled {
		return err
	}
	state.clearResourceTree(name)
	if !typeContainsResourceHandle(typeName, types) {
		state.bindResource(name, "", false)
		return nil
	}
	if isResourceHandleType(typeName) {
		return bindResourceFromExpr(name, typeName, expr, funcs, module, imports, state)
	}
	if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil) {
		if value, ok := expr.(*frontend.FieldAccessExpr); ok && value.EnumType == typeName {
			info := types[typeName]
			if info != nil && info.Kind == TypeEnum {
				variant, found := info.CaseMap[value.Field]
				if found && variant.Ordinal == value.EnumOrdinal && len(variant.PayloadTypes) == 0 {
					// A checked payloadless case creates no resource provenance.
					return nil
				}
			}
		}
	}
	if info, ok := types[typeName]; ok && info.Kind == TypeOptional {
		if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(info.ElemType, types, nil) {
			if _, none := expr.(*frontend.NoneLitExpr); none {
				return nil
			}
			inject := false
			switch value := expr.(type) {
			case *frontend.StructLitExpr:
				inject = true // The checked optional coercion proved the payload type.
			case *frontend.CallExpr:
				resolved, err := resolveCheckedCallName(value.Name, funcs, module, imports, value.At)
				if err != nil {
					return err
				}
				inject = funcs[resolved].ReturnType == info.ElemType
				if !inject {
					enumType, _, found, err := resolveEnumCaseConstructorCall(
						value, types, module, imports)
					if err != nil {
						return err
					}
					inject = found && enumType == info.ElemType
				}
			}
			if inject {
				return bindResourceTreeFromExpr(resourceElementPath(name), info.ElemType,
					expr, funcs, types, module, imports, state)
			}
		}
		if sourcePrefix, ok := resourcePathForExpr(expr); ok &&
			resourceTreeHasPath(sourcePrefix, info.ElemType, types, state) {
			copyResourceTreeFromPath(
				resourceElementPath(name),
				sourcePrefix,
				info.ElemType,
				types,
				state,
			)
			return nil
		}
	}
	if sourcePrefix, ok := resourcePathForExpr(expr); ok {
		copyResourceTreeFromPath(name, sourcePrefix, typeName, types, state)
		return nil
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return bindResourceTreeFromExpr(name, typeName, e.X, funcs, types, module, imports, state)
	case *frontend.AwaitExpr:
		return bindResourceTreeFromExpr(name, typeName, e.X, funcs, types, module, imports, state)
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			copyResourceTreeFromPath(name, e.ResultLocal, typeName, types, state)
			return nil
		}
	case *frontend.StructLitExpr:
		info, ok := types[typeName]
		if !ok || info.Kind != TypeStruct {
			markResourceTreeUnknown(name, typeName, types, state)
			return nil
		}
		byName := make(map[string]frontend.Expr, len(e.Fields))
		for _, field := range e.Fields {
			byName[field.Name] = field.Value
		}
		for _, field := range info.Fields {
			value := byName[field.Name]
			if value == nil {
				continue
			}
			if err := bindResourceTreeFromExpr(
				resourceFieldPath(name, field.Name),
				field.TypeName,
				value,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
		return nil
	case *frontend.CallExpr:
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct && e.Name == typeName {
			for i, field := range info.Fields {
				if i >= len(e.Args) {
					break
				}
				if err := bindResourceTreeFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					e.Args[i],
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return err
		}
		if resolved == "core.recv_typed" || isFreshSystemReceiveResourceReturn(resolved) ||
			resolved == "core.memrt_allocator" || resolved == "core.allocate_raw" {
			bindFreshResourceTree(name, typeName, types, state)
			return nil
		}
		enumType, caseInfo, ok, err := resolveEnumCaseConstructorCall(e, types, module, imports)
		if err != nil {
			return err
		}
		if ok && enumType == typeName {
			for i, arg := range e.Args {
				if i >= len(caseInfo.PayloadTypes) {
					break
				}
				if err := bindResourceTreeFromExpr(
					resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
					caseInfo.PayloadTypes[i],
					arg,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		sig, ok := funcs[resolved]
		if !ok {
			return nil
		}
		if handled, err := bindResourceTreeFromCallSummary(
			name,
			typeName,
			e,
			sig,
			funcs,
			types,
			module,
			imports,
			state,
		); handled || err != nil {
			return err
		}
	}
	markResourceTreeUnknown(name, typeName, types, state)
	return nil
}

func bindOwnedRegionSliceOwnerFromExpr(
	name string,
	typeName string,
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || name == "" {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				e.ResultLocal,
				typeName,
				types,
				state,
			)
			return nil
		}
	case *frontend.CatchExpr:
		if e.ResultLocal != "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				e.ResultLocal,
				typeName,
				types,
				state,
			)
			return nil
		}
	case *frontend.TryExpr:
		return bindOwnedRegionSliceOwnerFromExpr(
			name,
			typeName,
			e.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	case *frontend.AwaitExpr:
		return bindOwnedRegionSliceOwnerFromExpr(
			name,
			typeName,
			e.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		handled, err := bindOwnedRegionSliceTreeFromCallSummary(
			name,
			typeName,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if handled || err != nil {
			return err
		}
		owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
			call,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if handled {
			if unknown || len(owners) > 1 {
				return ownershipDiagnosticf(
					call.At,
					("function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
				)
			}
			state.clearOwnedRegionSliceOwnerTree(name)
			if len(owners) == 1 {
				for _, leaf := range ownedRegionSliceLeafPaths(
					typeName,
					types,
					"",
					map[string]bool{},
				) {
					state.bindOwnedRegionSliceOwner(
						joinResourcePath(name, leaf),
						owners[0],
					)
				}
			}
			return nil
		}
	}
	info, ok := types[typeName]
	if !ok {
		state.clearOwnedRegionSliceOwnerTree(name)
		return nil
	}
	switch info.Kind {
	case TypeSlice:
		owner, err := ownedRegionSliceOwnerForBindingExpr(
			expr,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if owner == "" {
			state.clearOwnedRegionSliceOwnerTree(name)
			return nil
		}
		state.bindOwnedRegionSliceOwner(name, owner)
		return nil
	case TypeStruct:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				sourcePrefix,
				typeName,
				types,
				state,
			)
			return nil
		}
		if lit, ok := expr.(*frontend.StructLitExpr); ok {
			byName := make(map[string]frontend.Expr, len(lit.Fields))
			for _, field := range lit.Fields {
				byName[field.Name] = field.Value
			}
			for _, field := range info.Fields {
				value := byName[field.Name]
				if value == nil {
					continue
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		if call, ok := expr.(*frontend.CallExpr); ok && call.Name == typeName {
			for i, field := range info.Fields {
				if i >= len(call.Args) {
					break
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					resourceFieldPath(name, field.Name),
					field.TypeName,
					call.Args[i],
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
		}
	case TypeEnum:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			copyOwnedRegionSliceOwnerTreeFromPath(
				name,
				sourcePrefix,
				typeName,
				types,
				state,
			)
			return nil
		}
		call, ok := expr.(*frontend.CallExpr)
		if !ok {
			return nil
		}
		enumType, caseInfo, found, err := resolveEnumCaseConstructorCall(
			call,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if !found || enumType != typeName {
			return nil
		}
		for i, arg := range call.Args {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			if err := bindOwnedRegionSliceOwnerFromExpr(
				resourceEnumPayloadPath(name, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
	case TypeOptional:
		state.clearOwnedRegionSliceOwnerTree(name)
		if sourcePrefix, ok := resourcePathForExpr(expr); ok {
			sourceElem := resourceElementPath(sourcePrefix)
			if _, nested := state.ownedRegionSliceOwners[sourceElem]; nested {
				copyOwnedRegionSliceOwnerTreeFromPath(
					name,
					sourcePrefix,
					typeName,
					types,
					state,
				)
				return nil
			}
			return bindOwnedRegionSliceOwnerFromExpr(
				resourceElementPath(name),
				info.ElemType,
				expr,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			)
		}
		return bindOwnedRegionSliceOwnerFromExpr(
			resourceElementPath(name),
			info.ElemType,
			expr,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
	default:
		state.clearOwnedRegionSliceOwnerTree(name)
	}
	return nil
}

func bindOwnedRegionSliceTreeFromCallSummary(
	dst string,
	typeName string,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	if call == nil || state == nil {
		return false, nil
	}
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		return false, nil
	}
	if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		return false, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return false, nil
	}
	sig, ok := funcs[resolved]
	if !ok || sig.ReturnType != typeName || sig.ReturnOwnership != "borrow" {
		return false, nil
	}
	if len(sig.ReturnOwnerSummary) > 0 {
		state.clearOwnedRegionSliceOwnerTree(dst)
		leaves := make([]string, 0, len(sig.ReturnOwnerSummary))
		for leaf := range sig.ReturnOwnerSummary {
			leaves = append(leaves, leaf)
		}
		sort.Strings(leaves)
		for _, leaf := range leaves {
			owners := []string{}
			unknown := false
			for _, provenance := range sig.ReturnOwnerSummary[leaf] {
				switch provenance.ParamIndex {
				case SummaryParamNone:
					continue
				case SummaryParamUnknown:
					unknown = true
					continue
				}
				if provenance.ParamIndex < 0 ||
					provenance.ParamIndex >= len(call.Args) {
					unknown = true
					continue
				}
				arg := call.Args[provenance.ParamIndex]
				owner := ""
				if provenance.ParamPath != "" {
					if path, ok := resourcePathForExpr(arg); ok {
						owner, _ = state.ownedRegionSliceOwner(
							joinResourcePath(path, provenance.ParamPath),
						)
					}
				} else {
					owner = ownedRegionSliceOwnerForExprWithCalls(
						arg,
						state,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					)
				}
				if owner == "" &&
					provenance.ParamIndex < len(sig.ParamTypes) &&
					resourceSummaryPathNamesHandle(
						sig.ParamTypes[provenance.ParamIndex],
						provenance.ParamPath,
						types,
					) {
					if path, ok := resourcePathForExpr(arg); ok {
						owner = joinResourcePath(path, provenance.ParamPath)
					}
				}
				if owner == "" {
					continue
				}
				duplicate := false
				for _, existing := range owners {
					if state.resourcePathsAlias(existing, owner) {
						duplicate = true
						break
					}
				}
				if !duplicate {
					owners = append(owners, owner)
				}
			}
			owner := ""
			if unknown || len(owners) > 1 {
				owner = semanticsflow.AmbiguousOwnedRegionSliceOwner
			} else if len(owners) == 1 {
				owner = owners[0]
			}
			if owner != "" {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
			}
		}
		return true, nil
	}
	summary := make(ReturnRegionSummary, len(sig.ReturnRegionSummary)+1)
	for leaf, paramIndex := range sig.ReturnRegionSummary {
		summary[leaf] = paramIndex
	}
	if len(summary) == 0 && sig.ReturnRegionParam >= 0 {
		summary[""] = sig.ReturnRegionParam
	}
	if len(summary) == 0 {
		return false, nil
	}
	state.clearOwnedRegionSliceOwnerTree(dst)
	leaves := make([]string, 0, len(summary))
	for leaf := range summary {
		leaves = append(leaves, leaf)
	}
	sort.Strings(leaves)
	for _, leaf := range leaves {
		paramIndex := summary[leaf]
		if paramIndex < 0 || paramIndex >= len(call.Args) {
			continue
		}
		owner := ownedRegionSliceOwnerForExprWithCalls(
			call.Args[paramIndex],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if owner == "" && paramIndex < len(sig.ParamTypes) {
			owner = aggregateOwnedRegionSliceOwnerForExpr(
				call.Args[paramIndex],
				sig.ParamTypes[paramIndex],
				types,
				state,
			)
		}
		if owner != "" {
			dstLeaves := []string{leaf}
			if leaf == "" {
				dstLeaves = regionLeafPaths(typeName, types, "")
				if len(dstLeaves) == 0 {
					dstLeaves = []string{""}
				}
			}
			for _, dstLeaf := range dstLeaves {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, dstLeaf), owner)
			}
		}
	}
	return true, nil
}

func resourceSummaryPathNamesHandle(
	typeName string,
	path string,
	types map[string]*TypeInfo,
) bool {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		if leaf == path {
			return true
		}
	}
	return false
}

func aggregateOwnedRegionSliceOwnerForExpr(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) string {
	path, ok := resourcePathForExpr(expr)
	if !ok || state == nil {
		return ""
	}
	owners := []string{}
	for _, leaf := range regionLeafPaths(typeName, types, "") {
		owner, found := state.ownedRegionSliceOwner(joinResourcePath(path, leaf))
		if !found || owner == "" {
			continue
		}
		duplicate := false
		for _, existing := range owners {
			if state.resourcePathsAlias(existing, owner) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			owners = append(owners, owner)
		}
	}
	if len(owners) == 1 {
		return owners[0]
	}
	if len(owners) > 1 {
		return semanticsflow.AmbiguousOwnedRegionSliceOwner
	}
	return ""
}

func copyOwnedRegionSliceOwnerTreeFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil || dst == "" || src == "" {
		return
	}
	for _, leaf := range regionLeafPaths(typeName, types, "") {
		srcLeaf := joinResourcePath(src, leaf)
		if owner, ok := state.ownedRegionSliceOwner(srcLeaf); ok {
			state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
		}
	}
}

func ownedRegionSliceOwnerForExpr(expr frontend.Expr, state *regionState) string {
	return ownedRegionSliceOwnerForExprWithCalls(
		expr,
		state,
		nil,
		nil,
		nil,
		nil,
		"",
		nil,
	)
}

func ownedRegionSliceOwnerForBindingExpr(
	expr frontend.Expr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	call, ok := expr.(*frontend.CallExpr)
	if ok {
		owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
			call,
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if handled {
			if unknown || len(owners) > 1 {
				return "", ownershipDiagnosticf(
					call.At,
					("function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
				)
			}
			if len(owners) == 1 {
				return owners[0], nil
			}
			return "", nil
		}
	}
	return ownedRegionSliceOwnerForExprWithCalls(
		expr,
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	), nil
}

func functionTypedBorrowedSliceOwnerCandidates(
	call *frontend.CallExpr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]string, bool, bool) {
	if call == nil {
		return nil, false, false
	}
	returnOwnership := ""
	paramOwnership := []string(nil)
	paramTypes := []string(nil)
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		returnOwnership = local.FunctionReturnOwnership
		paramOwnership = local.FunctionParamOwnership
		paramTypes = local.FunctionParamTypes
	} else if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		returnOwnership = global.FunctionReturnOwnership
		paramOwnership = global.FunctionParamOwnership
		paramTypes = global.FunctionParamTypes
	} else {
		return nil, false, false
	}
	if returnOwnership != "borrow" {
		return nil, true, false
	}
	owners := make([]string, 0, len(paramOwnership))
	unknown := false
	for index, ownership := range paramOwnership {
		if ownership != "borrow" || index >= len(call.Args) {
			continue
		}
		owner := ownedRegionSliceOwnerForExprWithCalls(
			call.Args[index],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if owner == "" && index < len(paramTypes) {
			owner = aggregateOwnedRegionSliceOwnerForExpr(
				call.Args[index],
				paramTypes[index],
				types,
				state,
			)
		}
		if owner == "" {
			continue
		}
		if owner == semanticsflow.AmbiguousOwnedRegionSliceOwner {
			unknown = true
			continue
		}
		duplicate := false
		for _, existing := range owners {
			if state.resourcePathsAlias(existing, owner) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			owners = append(owners, owner)
		}
	}
	sort.Strings(owners)
	return owners, true, unknown
}

func ownedRegionSliceOwnerForExprWithCalls(
	expr frontend.Expr,
	state *regionState,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) string {
	if state == nil || expr == nil || isExplicitCopyExpr(expr) {
		return ""
	}
	if path, ok := resourcePathForExpr(expr); ok {
		if owner, found := state.ownedRegionSliceOwner(path); found {
			return owner
		}
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	name := call.Name
	if target, ok := ResolveBuiltinAlias(name); ok {
		name = target
	}
	if strings.HasPrefix(name, "core.slice_window_") ||
		strings.HasPrefix(name, "core.slice_prefix_") ||
		strings.HasPrefix(name, "core.slice_suffix_") ||
		strings.HasPrefix(name, "core.slice_borrow_") {
		return ownedRegionSliceOwnerForExprWithCalls(
			call.Args[0],
			state,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
	}
	switch name {
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
		if owner, ok := resourcePathForExpr(call.Args[0]); ok {
			return owner
		}
	}
	if owners, handled, unknown := functionTypedBorrowedSliceOwnerCandidates(
		call,
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	); handled {
		if unknown || len(owners) > 1 {
			return semanticsflow.AmbiguousOwnedRegionSliceOwner
		}
		if len(owners) == 1 {
			return owners[0]
		}
		return ""
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		resolved = name
	}
	sig, ok := funcs[resolved]
	if !ok {
		sig, ok = funcs[name]
	}
	if !ok {
		return ""
	}
	paramIndex := sig.ReturnRegionParam
	if summaryIndex, found := sig.ReturnRegionSummary[""]; found {
		paramIndex = summaryIndex
	}
	if paramIndex < 0 || paramIndex >= len(call.Args) {
		return ""
	}
	return ownedRegionSliceOwnerForExprWithCalls(
		call.Args[paramIndex],
		state,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
}

func bindResourceTreeFromCallSummary(
	name string,
	typeName string,
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (bool, error) {
	if len(sig.ReturnResourceSummary) == 0 {
		return freshIslandAggregateResultV2(name, typeName, sig, types, state), nil
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		dstLeaf := joinResourcePath(name, leaf)
		provenances := sig.ReturnResourceSummary[leaf]
		if len(provenances) == 0 {
			state.bindResource(dstLeaf, "", true)
			continue
		}
		if len(provenances) > 1 {
			state.bindUnknownResource(dstLeaf)
			continue
		}
		source, err := resourceSourceForCallProvenance(
			call.Args,
			sig,
			provenances[0],
			funcs,
			types,
			module,
			imports,
			state,
			call.At,
		)
		if err != nil {
			return true, err
		}
		if source.ambiguous || source.unknown || !source.known {
			state.bindUnknownResource(dstLeaf)
			continue
		}
		if _, consumed := state.consumedAt(source.name); consumed {
			state.bindTransferredResource(dstLeaf, source.name)
			continue
		}
		state.bindResource(dstLeaf, source.name, true)
	}
	return true, nil
}

func isFreshSystemReceiveResourceReturn(resolved string) bool {
	switch resolved {
	case "core.actor_recv_system",
		"core.actor_recv_system_poll",
		"core.actor_recv_system_until",
		"lib.core.actors.recv_system",
		"lib.core.actors.poll_system",
		"lib.core.actors.recv_system_until":
		return true
	default:
		return false
	}
}

func bindResourceTreeFromPathOrUnknown(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if !typeContainsResourceHandle(typeName, types) {
		state.bindResource(dst, "", false)
		return
	}
	copyResourceTreeFromPath(dst, src, typeName, types, state)
}

func bindPatternResourceLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" ||
		!typeContainsResourceHandle(scrutType, types) {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		bindResourceTreeFromPathOrUnknown(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return nil
		}
		bindResourceTreeFromPathOrUnknown(
			p.Name,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			bindResourceTreeFromPathOrUnknown(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternOwnershipAliases(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		source := resourceElementPath(scrutineePath)
		state.bindOwnershipAlias(fallbackName, source)
		bindPatternOwnedAllocationAuthorityV1(
			fallbackName, info.ElemType, scrutineePath+".value", scrutineePath, types, state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			source := resourceElementPath(scrutineePath)
			state.bindOwnershipAlias(p.Name, source)
			bindPatternOwnedAllocationAuthorityV1(
				p.Name, info.ElemType, scrutineePath+".value", scrutineePath, types, state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			source := resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i)
			state.bindOwnershipAlias(binding, source)
			releaseSource := fmt.Sprintf("%s.%s.%d", scrutineePath, caseInfo.Name, i)
			bindPatternOwnedAllocationAuthorityV1(
				binding,
				caseInfo.PayloadTypes[i],
				releaseSource,
				scrutineePath,
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternOwnedAllocationAuthorityV1(
	binding string,
	typeName string,
	releaseSource string,
	scrutineePath string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if binding == "" || releaseSource == "" || state == nil ||
		!state.canonicalAggregateReleaseV1 {
		return
	}
	rootOwnsGuardedSum := state.ownedAllocationSlices[scrutineePath]
	if state.explicitMemoryRuntimeV2 {
		// A binder is a fresh scoped name: authority an earlier arm or match
		// gave the same spelling must not reach this one.
		delete(state.ownedAllocationSlices, binding)
		clearOwnedAllocationSliceFieldsV1(binding, state)
	}
	// On an explicit V2 build a sum local built with a statically known case
	// owns that case's leaves under their release paths. The binder names the
	// same allocation, so it takes the authority to move or drop it.
	leafOwned := func(path string) bool {
		return state.explicitMemoryRuntimeV2 && state.ownedAllocationSlices[path]
	}
	if ownedAllocationSliceType(typeName) {
		if rootOwnsGuardedSum || leafOwned(releaseSource) {
			state.ownedAllocationSlices[binding] = true
		}
		return
	}
	leaves, supported := OwnedAllocationLeavesV1(typeName, types)
	if !supported {
		return
	}
	for _, leaf := range leaves {
		if rootOwnsGuardedSum || leafOwned(joinResourcePath(releaseSource, leaf.Path)) {
			state.ownedAllocationSlices[joinResourcePath(binding, leaf.Path)] = true
		}
	}
}

// sumPayloadBinderOwnsV1 reports whether path is a match or if-let binder that
// holds owned allocation authority over an enum payload or an optional value
// on an explicit V2 build. Its ownership alias names the payload slot of the
// scrutinee, which has no storage spelling of its own.
func sumPayloadBinderOwnsV1(path string, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || !state.ownedAllocationSlices[path] {
		return false
	}
	source, ok := state.ownershipAliasSource(path)
	if !ok || source == "" {
		return false
	}
	parts := strings.Split(source, ".")
	last := parts[len(parts)-1]
	if last == "$elem" {
		return len(parts) > 1
	}
	return len(parts) > 2 && strings.HasPrefix(last, "payload") &&
		strings.HasPrefix(parts[len(parts)-2], "$case")
}

func bindPatternBorrowedPtrAliases(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyBorrowedPtrAliasesFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			copyBorrowedPtrAliasesFromPath(
				p.Name,
				resourceElementPath(scrutineePath),
				info.ElemType,
				types,
				state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			copyBorrowedPtrAliasesFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func copyBorrowedPtrAliasesFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil || dst == "" || src == "" || !typeMayContainPtr(typeName, types) {
		return
	}
	state.clearBorrowedPtrAliasTree(dst)
	for _, leaf := range ptrLeafPaths(typeName, types, "") {
		srcLeaf := joinResourcePath(src, leaf)
		if owner, borrowed := state.borrowedPtrAliasOwner(srcLeaf); borrowed {
			state.bindBorrowedPtrAlias(joinResourcePath(dst, leaf), owner)
		}
	}
}

func bindPatternOwnedRegionSliceLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyOwnedRegionSliceOwnerTreeFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			copyOwnedRegionSliceOwnerTreeFromPath(
				p.Name,
				resourceElementPath(scrutineePath),
				info.ElemType,
				types,
				state,
			)
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(
			p,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for index, binding := range p.Bindings {
			if index >= len(caseInfo.PayloadTypes) {
				break
			}
			copyOwnedRegionSliceOwnerTreeFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, index),
				caseInfo.PayloadTypes[index],
				types,
				state,
			)
		}
	}
	return nil
}

func bindPatternRegionLocals(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || scrutineePath == "" || !typeMayContainRegion(scrutType, types) {
		return nil
	}
	info, ok := types[scrutType]
	if !ok {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != TypeOptional {
			return nil
		}
		copyRegionTreeFromPath(
			fallbackName,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
		return nil
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return nil
		}
		copyRegionTreeFromPath(
			p.Name,
			resourceElementPath(scrutineePath),
			info.ElemType,
			types,
			state,
		)
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(p, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return nil
		}
		for i, binding := range p.Bindings {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			copyRegionTreeFromPath(
				binding,
				resourceEnumPayloadPath(scrutineePath, caseInfo.Ordinal, i),
				caseInfo.PayloadTypes[i],
				types,
				state,
			)
		}
	}
	return nil
}

func copyResourceTreeFromPath(
	dst string,
	src string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	knownSum := false
	if stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil) {
		_, knownSum = OwnedReleaseSumLeavesV2(typeName, types)
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		dstLeaf := joinResourcePath(dst, leaf)
		srcLeaf := joinResourcePath(src, leaf)
		if id, ok := state.resourceID(srcLeaf); ok && !state.resourceUnknown(srcLeaf) {
			if _, consumed := state.consumedAt(srcLeaf); consumed {
				state.bindTransferredResource(dstLeaf, srcLeaf)
				continue
			}
			state.resourceVars[dstLeaf] = id
			continue
		}
		if _, exists := state.resourceID(srcLeaf); !exists && knownSum {
			// Checked local constructors omit inactive payloads. Preserve that
			// absence across a whole-sum copy; unknown payloads retain their IDs.
			continue
		}
		state.bindUnknownResource(dstLeaf)
	}
}

func resourceTreeHasPath(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || prefix == "" {
		return false
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		if _, ok := state.resourceID(joinResourcePath(prefix, leaf)); ok {
			return true
		}
	}
	return false
}

func markResourceTreeUnknown(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		state.bindUnknownResource(joinResourcePath(prefix, leaf))
	}
}

func bindFreshResourceTree(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) {
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		state.bindResource(joinResourcePath(prefix, leaf), "", true)
	}
}

func resourceLeafPaths(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
) []string {
	return resourceLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func ptrLeafPaths(typeName string, types map[string]*TypeInfo, prefix string) []string {
	return ptrLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func resourceLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == surfaceFrameTypeName {
		return nil
	}
	if isResourceHandleType(typeName) {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	var out []string
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			out = append(
				out,
				resourceLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...)
		}
	case TypeEnum:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					resourceLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			resourceLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...)
	}
	return out
}

func ptrLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == "ptr" {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return nil
	}
	var out []string
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			out = append(
				out,
				ptrLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...)
		}
	case TypeEnum:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					ptrLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			ptrLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...)
	}
	return out
}

func resourcePathForExpr(expr frontend.Expr) (string, bool) {
	return semanticsresources.PathForExpr(expr)
}

func resourceFieldPath(prefix string, field string) string {
	return semanticsresources.FieldPath(prefix, field)
}

func resourceEnumPayloadPath(prefix string, ordinal int32, index int) string {
	return semanticsresources.EnumPayloadPath(prefix, ordinal, index)
}

func resourceElementPath(prefix string) string {
	return semanticsresources.Path(prefix).Element().String()
}

func joinResourcePath(prefix string, leaf string) string {
	return semanticsresources.JoinPath(
		semanticsresources.Path(prefix),
		semanticsresources.Path(leaf),
	).String()
}

func resourcePathContains(prefix string, path string) bool {
	prefixPath := semanticsresources.Path(prefix)
	pathPath := semanticsresources.Path(path)
	return prefixPath == pathPath || prefixPath.IsAncestorOf(pathPath)
}

func resourcePathRelativeTo(path string, prefix string) (string, bool) {
	relative, ok := semanticsresources.Path(path).
		RelativeTo(semanticsresources.Path(prefix))
	return relative.String(), ok
}

func resourceSourceForPath(path string, state *regionState) resourceSourceResult {
	if state == nil || path == "" {
		return resourceSourceResult{}
	}
	if _, ok := state.resourceID(path); !ok {
		return resourceSourceResult{}
	}
	if state.resourceUnknown(path) {
		return resourceSourceResult{unknown: true}
	}
	return resourceSourceResult{name: path, known: true}
}

func returnResourceSummaryForExpr(
	expr frontend.Expr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (ReturnResourceSummary, bool, error) {
	if state == nil || !typeContainsResourceHandle(typeName, types) {
		return nil, false, nil
	}
	summary := ReturnResourceSummary{}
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
			return nil, false, err
		}
		if source.ambiguous {
			return nil, false, ownershipDiagnosticf(
				expr.Pos(),
				"resource expression mixes resource provenance",
			)
		}
		if source.unknown {
			return nil, true, nil
		}
		if !source.known {
			continue
		}
		paramIndex, paramPath, ok := state.resourceParamOwner(source.name)
		if !ok {
			continue
		}
		summary[leaf] = appendResourceProvenance(summary[leaf], ResourceProvenance{
			ParamIndex: paramIndex,
			ParamPath:  paramPath,
		})
	}
	if len(summary) == 0 {
		return nil, false, nil
	}
	return summary, false, nil
}

func appendResourceProvenance(
	in []ResourceProvenance,
	provenance ResourceProvenance,
) []ResourceProvenance {
	for _, existing := range in {
		if existing == provenance {
			return in
		}
	}
	return append(in, provenance)
}

func bindCatchErrorResourceSummary(
	errorLocal string,
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || errorLocal == "" || call == nil ||
		len(sig.ThrowResourceSummary) == 0 {
		return nil
	}
	state.clearResourceTree(errorLocal)
	for leaf, provenances := range sig.ThrowResourceSummary {
		var merged resourceSourceResult
		set := false
		for _, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				call.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				call.At,
			)
			if err != nil {
				return err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		dst := joinResourcePath(errorLocal, leaf)
		if !set || merged.unknown {
			state.bindUnknownResource(dst)
			continue
		}
		if merged.ambiguous {
			return ownershipDiagnosticf(
				call.At,
				"resource expression mixes resource provenance",
			)
		}
		if !merged.known {
			continue
		}
		if _, consumed := state.consumedAt(merged.name); consumed {
			state.bindTransferredResource(dst, merged.name)
			continue
		}
		state.bindResource(dst, merged.name, true)
	}
	return nil
}

func recordTryCallThrowResourceSummary(
	call *frontend.CallExpr,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if state == nil || call == nil || len(sig.ThrowResourceSummary) == 0 ||
		!typeContainsResourceHandle(sig.ThrowsType, types) {
		return nil
	}
	summary := ReturnResourceSummary{}
	for leaf, provenances := range sig.ThrowResourceSummary {
		for _, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				call.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				call.At,
			)
			if err != nil {
				return err
			}
			if source.ambiguous {
				return ownershipDiagnosticf(
					call.At,
					"resource expression mixes resource provenance",
				)
			}
			if source.unknown || !source.known {
				continue
			}
			paramIndex, paramPath, ok := state.resourceParamOwner(source.name)
			if !ok {
				continue
			}
			summary[leaf] = appendResourceProvenance(summary[leaf], ResourceProvenance{
				ParamIndex: paramIndex,
				ParamPath:  paramPath,
			})
		}
	}
	if len(summary) == 0 {
		return nil
	}
	return state.recordThrowResourceSummary(summary, call.At)
}

func resourceSourceForExprLeaf(
	expr frontend.Expr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	if islandEmptyCaseV2(expr, typeName, types) {
		return resourceSourceResult{}, nil
	}
	if leaf == "" {
		return resourceSourceForExpr(expr, funcs, module, imports, state)
	}
	if sourcePrefix, ok := resourcePathForExpr(expr); ok {
		source := resourceSourceForPath(joinResourcePath(sourcePrefix, leaf), state)
		if !source.known && !source.unknown {
			if wrapped, handled, err := resourceSourceForOptionalWrappedLeaf(
				expr,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			); handled ||
				err != nil {
				return wrapped, err
			}
			if stateCanonicalReleaseV1(state) && islandSumResourceLeafV2(typeName, leaf, types) {
				return resourceSourceResult{}, nil
			}
			return resourceSourceResult{unknown: true}, nil
		}
		return source, nil
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return resourceSourceForExprLeaf(e.X, typeName, leaf, funcs, types, module, imports, state)
	case *frontend.AwaitExpr:
		return resourceSourceForExprLeaf(e.X, typeName, leaf, funcs, types, module, imports, state)
	case *frontend.StructLitExpr:
		return resourceSourceForStructFieldLeaf(
			e.Fields,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
	case *frontend.CallExpr:
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct && e.Name == typeName {
			fields := make([]frontend.StructFieldInit, 0, len(info.Fields))
			for i, field := range info.Fields {
				if i >= len(e.Args) {
					break
				}
				fields = append(fields, frontend.StructFieldInit{Name: field.Name, Value: e.Args[i]})
			}
			return resourceSourceForStructFieldLeaf(
				fields,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			)
		}
		if source, handled, err := resourceSourceForEnumConstructorLeaf(
			e,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		); handled || err != nil {
			return source, err
		}
		resolved, err := resolveCheckedCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			return resourceSourceResult{}, err
		}
		sig, ok := funcs[resolved]
		if !ok {
			return resourceSourceResult{}, nil
		}
		if sig.ReturnResourceParam == regionUnknown && len(sig.ReturnResourceSummary) == 0 {
			return resourceSourceResult{unknown: true}, nil
		}
		provenances := sig.ReturnResourceSummary[leaf]
		if len(provenances) == 0 {
			return resourceSourceResult{}, nil
		}
		var merged resourceSourceResult
		for i, provenance := range provenances {
			source, err := resourceSourceForCallProvenance(
				e.Args,
				sig,
				provenance,
				funcs,
				types,
				module,
				imports,
				state,
				e.At,
			)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if i == 0 {
				merged = source
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.MatchExpr:
		var merged resourceSourceResult
		set := false
		for _, c := range e.Cases {
			source, err := resourceSourceForExprLeaf(
				c.Value,
				typeName,
				leaf,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err != nil {
				return resourceSourceResult{}, err
			}
			if !set {
				merged = source
				set = true
				continue
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	case *frontend.CatchExpr:
		merged, err := resourceSourceForExprLeaf(
			e.Call,
			typeName,
			leaf,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return resourceSourceResult{}, err
		}
		caseScopes := state.catchExprScopes[e]
		for i, c := range e.Cases {
			caseScopeID := regionNone
			if i < len(caseScopes) {
				caseScopeID = caseScopes[i]
			}
			if caseScopeID == regionNone {
				caseScopeID = patternBindingScopeID(c.Pattern, state)
			}
			var source resourceSourceResult
			err := withActiveScope(state, caseScopeID, func() error {
				var err error
				source, err = resourceSourceForExprLeaf(
					c.Value,
					typeName,
					leaf,
					funcs,
					types,
					module,
					imports,
					state,
				)
				return err
			})
			if err != nil {
				return resourceSourceResult{}, err
			}
			merged = mergeResourceSourceResults(merged, source)
		}
		return merged, nil
	default:
		return resourceSourceResult{}, nil
	}
}

func resourceSourceForOptionalWrappedLeaf(
	expr frontend.Expr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, bool, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeOptional {
		return resourceSourceResult{}, false, nil
	}
	tail, ok := resourceLeafTail(leaf, "$elem")
	if !ok {
		return resourceSourceResult{}, false, nil
	}
	source, err := resourceSourceForExprLeaf(
		expr,
		info.ElemType,
		tail,
		funcs,
		types,
		module,
		imports,
		state,
	)
	if err != nil {
		return resourceSourceResult{}, true, err
	}
	if source.known || source.unknown || source.ambiguous {
		return source, true, nil
	}
	return resourceSourceResult{}, false, nil
}

func resourceSourceForStructFieldLeaf(
	fields []frontend.StructFieldInit,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeStruct {
		return resourceSourceResult{}, nil
	}
	byName := make(map[string]frontend.Expr, len(fields))
	for _, field := range fields {
		byName[field.Name] = field.Value
	}
	for _, field := range info.Fields {
		tail, ok := resourceLeafTail(leaf, field.Name)
		if !ok {
			continue
		}
		value := byName[field.Name]
		if value == nil {
			return resourceSourceResult{}, nil
		}
		return resourceSourceForExprLeaf(
			value,
			field.TypeName,
			tail,
			funcs,
			types,
			module,
			imports,
			state,
		)
	}
	return resourceSourceResult{}, nil
}

func resourceSourceForEnumConstructorLeaf(
	call *frontend.CallExpr,
	typeName string,
	leaf string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (resourceSourceResult, bool, error) {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		return resourceSourceResult{}, false, nil
	}
	caseType, caseInfo, found, err := resolveEnumCaseConstructorCall(
		call,
		types,
		module,
		imports,
	)
	if err != nil {
		return resourceSourceResult{}, true, err
	}
	if !found || caseType != typeName {
		return resourceSourceResult{}, false, nil
	}
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(call.Args) {
			break
		}
		tail, ok := resourceLeafTail(
			leaf,
			resourceEnumPayloadPath("", caseInfo.Ordinal, i),
		)
		if !ok {
			continue
		}
		source, err := resourceSourceForExprLeaf(
			call.Args[i],
			payloadType,
			tail,
			funcs,
			types,
			module,
			imports,
			state,
		)
		return source, true, err
	}
	return resourceSourceResult{}, true, nil
}

func resourceLeafTail(leaf string, head string) (string, bool) {
	return semanticsresources.LeafTail(leaf, head)
}

// ---- checker_stmt_return.go ----

func checkReturnStmt(
	s *frontend.ReturnStmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	returnType string,
	borrowedParams map[string]struct{},
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	tname := ""
	regionID := regionNone
	handledFunctionReturn := false
	callerSig, callerSigOK := currentCallerSignature(effects, funcs)
	if closure, ok := s.Value.(*frontend.ClosureExpr); ok {
		if !callerSigOK || !callerSig.ReturnFunctionType {
			return unsupportedFunctionValueEscapeError(
				s.At,
				callbackArgumentName(s.Value),
			)
		}
		targetInfo := functionReturnLocalInfo(callerSig)
		if err := validateFunctionTypedClosureAssignment(
			"return",
			targetInfo,
			closure,
			locals,
			funcs,
			types,
			module,
			imports,
			callableBoundaryReturn,
			closure.At,
		); err != nil {
			return err
		}
		closureSymbol := closure.Name
		if _, ok := funcs[closureSymbol]; !ok && module != "" {
			qualified := qualifyName(module, closure.Name)
			if _, ok := funcs[qualified]; ok {
				closureSymbol = qualified
				closure.Name = qualified
			}
		}
		targetSig, ok := funcs[closureSymbol]
		if !ok {
			return fmt.Errorf(
				"%s: unknown function symbol '%s'",
				frontend.FormatPos(s.At),
				closureSymbol,
			)
		}
		validationSig := targetSig
		if len(closure.Captures) > 0 {
			captureSlots, err := functionCaptureSlotCount(closure.Captures, types)
			if err != nil {
				return err
			}
			if captureSlots < 1 || captureSlots > FnPtrEnvSlotCount {
				if captureSlots < 1 {
					return unsupportedFunctionTypedReturnCaptureError(
						s.At,
						"closure literal",
						captureSlots,
					)
				}
				contract, _ := closureCallableContract(closure, funcs, module)
				escapeKind, handleValue, err := requireCallableContractForOversizedCaptures(
					closure.At,
					"return",
					closure.Captures,
					contract,
					types,
				)
				if err != nil {
					return err
				}
				if analysis != nil {
					analysis.returnFunctionEscapeKind = escapeKind
					analysis.returnFunctionHandleValue = handleValue
				}
			}
			validationSig.ParamTypes = append(
				[]string(nil),
				callerSig.ReturnFunctionParams...)
			validationSig.ParamOwnership = append(
				[]string(nil),
				callerSig.ReturnFunctionParamOwnership...)
		}
		if err := validateReturnedFunctionSignature(
			callerSig,
			validationSig,
			s.At,
			callbackArgumentName(s.Value),
		); err != nil {
			return err
		}
		if analysis != nil {
			if analysis.returnFunctionSymbol == "" {
				analysis.returnFunctionSymbol = closureSymbol
			}
			recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
			recordReturnFunctionCaptures(analysis, closure.Captures)
		}
		tname = returnType
		regionID = regionNone
		handledFunctionReturn = true
	}
	if id, ok := s.Value.(*frontend.IdentExpr); ok {
		if localInfo, exists := locals[id.Name]; exists && localInfo.FunctionTypeValue {
			if !callerSigOK || !callerSig.ReturnFunctionType {
				return unsupportedFunctionValueEscapeError(s.At, id.Name)
			}
			if localInfo.FunctionValue == "" {
				validationSig, err := buildInterfaceFuncSig(id.Name, funcSigSpec{
					ParamTypes: append(
						[]string(nil),
						localInfo.FunctionParamTypes...),
					ParamOwnership: append(
						[]string(nil),
						localInfo.FunctionParamOwnership...),
					ReturnType:          localInfo.FunctionReturnType,
					ReturnOwnership:     localInfo.FunctionReturnOwnership,
					ThrowsType:          localInfo.FunctionThrowsType,
					ReturnRegionParam:   regionNone,
					ReturnResourceParam: regionNone,
					Effects: append(
						[]string(nil),
						localInfo.FunctionEffects...),
				}, types)
				if err != nil {
					return err
				}
				if err := validateReturnedFunctionSignature(
					callerSig,
					validationSig,
					s.At,
					id.Name,
				); err != nil {
					return err
				}
				if analysis != nil {
					analysis.returnFunctionParamName = localInfo.FunctionParamName
					if analysis.returnFunctionParamName == "" {
						analysis.returnFunctionParamName = id.Name
					}
					if localInfo.FunctionTouchesMutableGlobals {
						analysis.returnFunctionTouchesMutableGlobals = true
					}
				}
				tname = localInfo.TypeName
				regionID = regionNone
				handledFunctionReturn = true
			} else {
				if localInfo.GenericFunctionValue {
					return unsupportedGenericFunctionTypedReturnError(s.At, id.Name)
				}
				targetSig, ok := funcs[localInfo.FunctionValue]
				if !ok {
					return fmt.Errorf(
						"%s: unknown function symbol '%s'",
						frontend.FormatPos(s.At),
						localInfo.FunctionValue,
					)
				}
				if targetSig.Generic {
					return unsupportedGenericFunctionTypedReturnError(s.At, id.Name)
				}
				validationSig := targetSig
				if localInfo.FunctionReturnType != "" {
					explicitSlots, err := functionParamSlotCount(localInfo.FunctionParamTypes, types)
					if err != nil {
						return err
					}
					hiddenSlots := targetSig.ParamSlots - explicitSlots
					if hiddenSlots < 0 || (hiddenSlots > FnPtrEnvSlotCount && !localInfo.FunctionHandleValue) {
						return unsupportedFunctionTypedReturnCaptureError(s.At, id.Name, hiddenSlots)
					}
					if hiddenSlots > FnPtrEnvSlotCount && analysis != nil {
						analysis.returnFunctionEscapeKind = localInfo.FunctionEscapeKind
						analysis.returnFunctionHandleValue = localInfo.FunctionHandleValue
					}
					validationSig.ParamTypes = append([]string(nil), localInfo.FunctionParamTypes...)
					validationSig.ParamOwnership = append([]string(nil), localInfo.FunctionParamOwnership...)
					validationSig.ParamSlots = explicitSlots
					validationSig.ReturnType = localInfo.FunctionReturnType
					validationSig.ReturnOwnership = localInfo.FunctionReturnOwnership
					validationSig.ThrowsType = localInfo.FunctionThrowsType
					validationSig.Effects = append([]string(nil), localInfo.FunctionEffects...)
				}
				if err := validateReturnedFunctionSignature(
					callerSig,
					validationSig,
					s.At,
					id.Name,
				); err != nil {
					return err
				}
				if analysis != nil {
					if analysis.returnFunctionSymbol == "" {
						analysis.returnFunctionSymbol = localInfo.FunctionValue
					}
					if localInfo.FunctionTouchesMutableGlobals {
						analysis.returnFunctionTouchesMutableGlobals = true
					}
					recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
					recordReturnFunctionCaptures(analysis, localInfo.FunctionCaptures)
					recordReturnFunctionCaptures(analysis, localInfo.FunctionEscapeCaptures)
				}
				tname = localInfo.TypeName
				regionID = regionNone
				handledFunctionReturn = true
			}
		} else if localInfo, exists := locals[id.Name]; exists && localInfo.FunctionValue != "" {
			if !callerSigOK || !callerSig.ReturnFunctionType {
				return unsupportedFunctionValueEscapeError(s.At, id.Name)
			}
			if localInfo.GenericFunctionValue {
				return unsupportedGenericFunctionTypedReturnError(s.At, id.Name)
			}
			targetSig, ok := funcs[localInfo.FunctionValue]
			if !ok {
				return fmt.Errorf(
					"%s: unknown function symbol '%s'",
					frontend.FormatPos(s.At),
					localInfo.FunctionValue,
				)
			}
			if targetSig.Generic {
				return unsupportedGenericFunctionTypedReturnError(s.At, id.Name)
			}
			validationSig := targetSig
			if len(localInfo.FunctionCaptures) > 0 {
				captureSlots, err := functionCaptureSlotCount(localInfo.FunctionCaptures, types)
				if err != nil {
					return err
				}
				if captureSlots < 1 {
					return unsupportedFunctionTypedReturnCaptureError(s.At, id.Name, captureSlots)
				}
				if captureSlots > FnPtrEnvSlotCount {
					escapeKind, handleValue, err := requireCallableContractForOversizedCaptures(
						id.At,
						id.Name,
						localInfo.FunctionCaptures,
						localInfo.CallableContract,
						types,
					)
					if err != nil {
						return err
					}
					if analysis != nil {
						analysis.returnFunctionEscapeKind = escapeKind
						analysis.returnFunctionHandleValue = handleValue
					}
				}
				validationSig.ParamTypes = append([]string(nil), callerSig.ReturnFunctionParams...)
				validationSig.ParamOwnership = append([]string(nil), callerSig.ReturnFunctionParamOwnership...)
			}
			if err := validateReturnedFunctionSignature(
				callerSig,
				validationSig,
				s.At,
				id.Name,
			); err != nil {
				return err
			}
			if analysis != nil {
				if analysis.returnFunctionSymbol == "" {
					analysis.returnFunctionSymbol = localInfo.FunctionValue
				}
				if localInfo.FunctionTouchesMutableGlobals {
					analysis.returnFunctionTouchesMutableGlobals = true
				}
				recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
				recordReturnFunctionCaptures(analysis, localInfo.FunctionCaptures)
				recordReturnFunctionCaptures(analysis, localInfo.FunctionEscapeCaptures)
			}
			tname = returnType
			regionID = regionNone
			handledFunctionReturn = true
		} else if globalInfo, exists := globals[id.Name]; exists && globalInfo.FunctionTypeValue {
			if !callerSigOK || !callerSig.ReturnFunctionType {
				return unsupportedFunctionValueEscapeError(s.At, id.Name)
			}
			markMutableFunctionTypedGlobalSource(s.Value, globals, analysis)
			if globalInfo.FunctionValue == "" {
				if globalInfo.Mutable {
					return unsupportedImportedMutableFunctionTypedGlobalUseError(s.At, id.Name)
				}
				return unsupportedFunctionTypedGlobalTargetError(s.At, id.Name)
			}
			validationSig, err := buildInterfaceFuncSig(id.Name, funcSigSpec{
				ParamTypes:          append([]string(nil), globalInfo.FunctionParamTypes...),
				ParamOwnership:      append([]string(nil), globalInfo.FunctionParamOwnership...),
				ReturnType:          globalInfo.FunctionReturnType,
				ReturnOwnership:     globalInfo.FunctionReturnOwnership,
				ThrowsType:          globalInfo.FunctionThrowsType,
				ReturnRegionParam:   regionNone,
				ReturnResourceParam: regionNone,
				Effects:             append([]string(nil), globalInfo.FunctionEffects...),
			}, types)
			if err != nil {
				return err
			}
			if err := validateReturnedFunctionSignature(
				callerSig,
				validationSig,
				s.At,
				id.Name,
			); err != nil {
				return err
			}
			if analysis != nil && !globalInfo.Mutable && analysis.returnFunctionSymbol == "" {
				analysis.returnFunctionSymbol = globalInfo.FunctionValue
			}
			if analysis != nil && !globalInfo.Mutable {
				if targetSig, ok := funcs[globalInfo.FunctionValue]; ok {
					recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
				}
			}
			tname = globalInfo.TypeName
			regionID = regionNone
			handledFunctionReturn = true
		}
	}
	if !handledFunctionReturn {
		if id, ok := s.Value.(*frontend.IdentExpr); ok && callerSigOK &&
			callerSig.ReturnFunctionType {
			if _, exists := locals[id.Name]; exists {
				// Local function-typed values and local closure pointers are handled by
				// the local return path or by the normal expression checker.
			} else if _, exists := globals[id.Name]; exists {
				// Globals are ordinary values, not direct function symbols.
			} else {
				resolved, err := resolveCheckedCallName(id.Name, funcs, module, imports, id.At)
				if err == nil {
					targetSig, ok := funcs[resolved]
					if !ok {
						return fmt.Errorf("%s: unknown function symbol '%s'", frontend.FormatPos(s.At), resolved)
					}
					if err := ensureFuncVisible(resolved, targetSig, module, id.At); err != nil {
						return err
					}
					if targetSig.Generic {
						return unsupportedGenericFunctionTypedReturnError(s.At, id.Name)
					}
					if err := validateReturnedFunctionSignature(callerSig, targetSig, s.At, id.Name); err != nil {
						return err
					}
					if analysis != nil {
						if analysis.returnFunctionSymbol == "" {
							analysis.returnFunctionSymbol = resolved
						}
						recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
					}
					id.Name = resolved
					tname = returnType
					regionID = regionNone
					handledFunctionReturn = true
				}
			}
		}
	}
	if !handledFunctionReturn {
		if fieldInfo, ok, err := resolveFunctionFieldArgument(s.Value, locals); err != nil {
			return err
		} else if ok {
			if !callerSigOK || !callerSig.ReturnFunctionType {
				return unsupportedFunctionValueEscapeError(s.At, callbackArgumentName(s.Value))
			}
			if fieldInfo.FunctionValue == "" {
				if !functionFieldInfoHasTargetSet(fieldInfo) {
					return fmt.Errorf(("%s: returning function-typed value '%s' requires a " +
						"symbol-backed non-capturing function value in this MVP"), frontend.FormatPos(
						s.At,
					), callbackArgumentName(
						s.Value,
					))
				}
				fieldSig, err := functionFieldInfoSig(fieldInfo)
				if err != nil {
					return err
				}
				if err := validateReturnedFunctionSignature(
					callerSig,
					fieldSig,
					s.At,
					callbackArgumentName(s.Value),
				); err != nil {
					return err
				}
				if analysis != nil {
					analysis.returnFunctionParamName = fieldInfo.FunctionParamName
					if fieldInfo.FunctionTouchesMutableGlobals {
						analysis.returnFunctionTouchesMutableGlobals = true
					}
					recordReturnFunctionCaptures(analysis, fieldInfo.FunctionCaptures)
					recordReturnFunctionCaptures(analysis, fieldInfo.FunctionEscapeCaptures)
				}
				tname = returnType
				regionID = regionNone
				handledFunctionReturn = true
			} else {
				targetSig, ok := funcs[fieldInfo.FunctionValue]
				if !ok {
					return fmt.Errorf(
						"%s: unknown function symbol '%s'",
						frontend.FormatPos(s.At),
						fieldInfo.FunctionValue,
					)
				}
				if targetSig.Generic {
					return unsupportedGenericFunctionTypedReturnError(s.At, callbackArgumentName(s.Value))
				}
				validationSig := targetSig
				if fieldInfo.FunctionReturnType != "" {
					explicitSlots, err := functionParamSlotCount(fieldInfo.FunctionParamTypes, types)
					if err != nil {
						return err
					}
					hiddenSlots := targetSig.ParamSlots - explicitSlots
					if hiddenSlots < 0 || (hiddenSlots > FnPtrEnvSlotCount && !fieldInfo.FunctionHandleValue) {
						return unsupportedFunctionTypedReturnCaptureError(
							s.At,
							callbackArgumentName(s.Value),
							hiddenSlots,
						)
					}
					if hiddenSlots > FnPtrEnvSlotCount && analysis != nil {
						analysis.returnFunctionEscapeKind = fieldInfo.FunctionEscapeKind
						analysis.returnFunctionHandleValue = fieldInfo.FunctionHandleValue
					}
					validationSig.ParamTypes = append([]string(nil), fieldInfo.FunctionParamTypes...)
					validationSig.ParamOwnership = append([]string(nil), fieldInfo.FunctionParamOwnership...)
					validationSig.ParamSlots = explicitSlots
					validationSig.ReturnType = fieldInfo.FunctionReturnType
					validationSig.ReturnOwnership = fieldInfo.FunctionReturnOwnership
					validationSig.Effects = append([]string(nil), fieldInfo.FunctionEffects...)
				}
				if err := validateReturnedFunctionSignature(
					callerSig,
					validationSig,
					s.At,
					callbackArgumentName(s.Value),
				); err != nil {
					return err
				}
				if analysis != nil {
					if analysis.returnFunctionSymbol == "" {
						analysis.returnFunctionSymbol = fieldInfo.FunctionValue
					}
					if fieldInfo.FunctionTouchesMutableGlobals {
						analysis.returnFunctionTouchesMutableGlobals = true
					}
					recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
					recordReturnFunctionCaptures(analysis, fieldInfo.FunctionCaptures)
					recordReturnFunctionCaptures(analysis, fieldInfo.FunctionEscapeCaptures)
				}
				tname = returnType
				regionID = regionNone
				handledFunctionReturn = true
			}
		} else if fieldAccess, fieldOK := s.Value.(*frontend.FieldAccessExpr); fieldOK &&
			callerSigOK &&
			callerSig.ReturnFunctionType {
			if globalInfo, globalSig, globalOK, err := resolveFunctionTypedGlobalFieldAccess(
				fieldAccess,
				globals,
				funcs,
			); err != nil {
				return err
			} else if globalOK {
				if err := validateReturnedFunctionSignature(
					callerSig,
					globalSig,
					s.At,
					callbackArgumentName(s.Value),
				); err != nil {
					return err
				}
				if analysis != nil {
					if analysis.returnFunctionSymbol == "" {
						analysis.returnFunctionSymbol = globalInfo.FunctionValue
					}
					recordReturnFunctionTargetMutableGlobalUse(analysis, globalSig)
				}
				tname = returnType
				regionID = regionNone
				handledFunctionReturn = true
			} else if resolved, importedOK := resolveImportedFunctionFieldAccess(
				fieldAccess,
				funcs,
				module,
				imports,
			); importedOK {
				targetSig := funcs[resolved]
				if targetSig.Generic {
					return unsupportedGenericFunctionTypedReturnError(s.At, callbackArgumentName(s.Value))
				}
				if err := validateReturnedFunctionSignature(
					callerSig,
					targetSig,
					s.At,
					callbackArgumentName(s.Value),
				); err != nil {
					return err
				}
				if analysis != nil {
					if analysis.returnFunctionSymbol == "" {
						analysis.returnFunctionSymbol = resolved
					}
					recordReturnFunctionTargetMutableGlobalUse(analysis, targetSig)
				}
				tname = returnType
				regionID = regionNone
				handledFunctionReturn = true
			}
		}
	}
	if !handledFunctionReturn {
		var err error
		tname, regionID, err = checkExprWithEffects(
			s.Value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return err
		}
	}
	if callerSigOK && callerSig.ReturnFunctionType && !handledFunctionReturn {
		return unsupportedFunctionTypedReturnSourceError(s.At)
	}
	if err := checkWholeOwnershipValueAvailable(s.Value, types, module, imports, state); err != nil {
		return err
	}
	if err := recordOwnedStringReturnV7(
		s, returnType, funcs, types, module, imports, state, analysis,
	); err != nil {
		return err
	}
	if err := rejectMemoryRawRejectedOwnerTransferV1(s.Value, locals, state); err != nil {
		return err
	}
	if err := rejectCanonicalNestedOwnedStringV1(s.Value, funcs, module, imports, state); err != nil {
		return err
	}
	if returnType != "str" {
		if err := rejectCanonicalOwnedStringLeafV1(
			s.Value,
			tname,
			fmt.Sprintf("a '%s' return value", returnType),
			funcs,
			module,
			imports,
			state,
		); err != nil {
			return err
		}
	}
	if callerSigOK &&
		ownedAllocationValueTypeV1(returnType, state.canonicalAggregateReleaseV1) &&
		callerSig.ReturnOwnership != "borrow" {
		if err := rejectWholeSumPartialTransferV3(s.Value, state); err != nil {
			return err
		}
		mixedAuthority := state.recordOwnedAllocationSliceReturn(
			ownedAllocationSliceExprHasAuthority(
				s.Value,
				funcs,
				module,
				imports,
				state,
			),
		)
		if mixedAuthority {
			return ownershipDiagnosticf(
				s.At,
				("owned %s return mixes owned allocation and borrowed authority; " +
					"split the return contract or copy the borrowed branch"),
				ownedAllocationKindV1(returnType),
			)
		}
	}
	if surfaceType, ok := surfaceEphemeralValueType(returnType, types); ok &&
		!surfaceEphemeralReturnAllowed(analysis, surfaceType) {
		return lifetimeDiagnosticf(
			s.At,
			("surface value '%s' cannot escape via return; keep Surface " +
				"Frame/Event/DrawContext values local to the active Surface " +
				"turn"),
			surfaceType,
		)
	}
	if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
		return lifetimeDiagnosticf(
			s.At,
			("surface frame pixels cannot escape via return; keep " +
				"Frame.pixels local to the active Surface frame"),
		)
	}
	exactOwnedSliceReturn := callerSigOK &&
		ownedAllocationSliceType(returnType) &&
		callerSig.ReturnOwnership != "borrow"
	alternativeOwnedSliceReturn := exactOwnedSliceReturn &&
		state.allowsOwnedSliceAlternativeReturnV12(s.Value, returnType)
	ownedIslandReturn := tname == "island" && returnType == "island" &&
		(!callerSigOK || callerSig.ReturnOwnership != "borrow")
	ownedIslandCallResult := (!callerSigOK || callerSig.ReturnOwnership != "borrow") &&
		freshIslandOnlyCallResultV2(s.Value, returnType, funcs, types, module, imports, state)
	if ownedIslandReturn || ownedIslandCallResult {
		// These results carry only owned Island regions. Their expression
		// was checked above. Re-evaluation would consume arguments or a
		// reset predecessor twice; use the already checked result region.
		if owner, borrowed := borrowedOwnerForRegion(regionID, state); borrowed {
			return lifetimeDiagnosticf(s.At, "borrowed local '%s' cannot escape via return", owner)
		}
	} else if (typeMayContainRegion(tname, types) || typeMayContainPtr(tname, types)) &&
		!exactOwnedSliceReturn {
		if err := checkBorrowedReturnContract(
			s.Value,
			returnType,
			callerSig,
			callerSigOK,
			borrowedParams,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			s.At,
		); err != nil {
			return err
		}
	}
	if callerSigOK && callerSig.ReturnOwnership == "borrow" {
		ownerSummary, err := returnOwnerSummaryForExpr(
			s.Value,
			returnType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return err
		}
		state.recordReturnOwnerSummary(ownerSummary)
	}
	if typeMayContainRegion(returnType, types) {
		tree := regionTreeForExpr(returnType, s.Value, regionID, types, state)
		clearOwnedSumPayloadReturnRegionsV3(s.Value, exactOwnedSliceReturn, state, tree)
		if err := checkRegionTreeWithinScope(tree, regionNone, s.At, state); err != nil {
			return err
		}
		if state.canonicalAggregateReleaseV1 && callerSig.ReturnOwnership != "borrow" {
			removeOwnedIslandResultRegionsV2(tree, returnType, types)
		}
		if !typeContainsResourceHandle(returnType, types) && !alternativeOwnedSliceReturn {
			if err := state.recordReturnRegionSummary(tree, s.At); err != nil {
				return err
			}
		}
		regionID = commonRegionFromTree(tree)
		if id, ok := s.Value.(*frontend.IdentExpr); ok &&
			(!callerSigOK || callerSig.ReturnOwnership != "borrow") {
			if _, borrowed := borrowedParams[id.Name]; borrowed {
				return lifetimeDiagnosticf(
					s.At,
					"borrowed local '%s' cannot escape via return",
					id.Name,
				)
			}
		}
	}
	if tname == "ptr" {
		if borrowedName, borrowed := borrowedPtrOwnerFromExpr(s.Value, state, borrowedParams); borrowed {
			return lifetimeDiagnosticf(
				s.At,
				"borrowed local '%s' cannot escape via return",
				borrowedName,
			)
		}
	}
	resourceReturnType := tname
	if typeContainsResourceHandle(returnType, types) {
		resourceReturnType = returnType
	}
	if typeContainsResourceHandle(resourceReturnType, types) {
		summary, unknown, err := returnResourceSummaryForExpr(
			s.Value,
			resourceReturnType,
			funcs,
			types,
			module,
			imports,
			state,
		)
		if err != nil {
			return err
		}
		if ownedIslandReturn ||
			state.canonicalAggregateReleaseV1 && callerSig.ReturnOwnership != "borrow" {
			summary = islandOwnedReturnResourceSummaryV2(summary, callerSig, types)
		}
		if unknown {
			state.recordUnknownReturnResource()
		} else if err := state.recordReturnResourceSummary(summary, s.At); err != nil {
			return err
		}
	}
	if len(state.returnRegionSummary) == 0 {
		returnedRegion := regionID
		returnedRegion = ownedSumPayloadReturnRegionV3(
			s.Value, exactOwnedSliceReturn, state, returnedRegion,
		)
		if ownedIslandReturn {
			// Scope and borrowed-owner checks have already run. An affine
			// capability return transfers ownership, not a borrowed region.
			// Reset and pass-through branches may therefore share a result.
			returnedRegion = regionNone
		}
		if alternativeOwnedSliceReturn {
			returnedRegion = regionNone
		}
		if err := state.recordReturnRegion(returnedRegion, s.At); err != nil {
			return err
		}
	}
	secretTainted, err := exprSecretTainted(
		s.Value,
		tname,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	privacySources, err := exprPrivacyParameterSourcesV1(
		s.Value,
		tname,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	privacyValue, err := exprPrivacyStaticValueV1(
		s.Value,
		tname,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	if analysis.underSecretControl() {
		secretTainted = true
	}
	if analysis.underPrivacyControlV1() {
		privacySources = mergePrivacyParameterSourceSetsV1(
			privacySources,
			analysis.privacyControlSources,
		)
		privacyValue, err = joinPrivacyStaticValuesV1(
			privacyValue,
			analysis.privacyControlValue,
		)
		if err != nil {
			return err
		}
		privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
	}
	analysis.recordReturnPrivacySourcesV1(
		privacySources,
		analysis.underPrivacyControlV1(),
	)
	if err := analysis.recordReturnPrivacyValueV1(privacyValue); err != nil {
		return err
	}
	if secretTainted {
		analysis.returnSecretTaint = true
		if analysis.rejectSecretReturn {
			return privacyDiagnosticf(
				s.At,
				"secret-tainted value cannot be returned from @export function '%s'",
				analysis.exportedFuncName,
			)
		}
		if !analysis.allowSecretReturn {
			return privacyDiagnosticf(
				s.At,
				"secret-tainted value requires semantic clause 'privacy' before return",
			)
		}
	}
	if !typesCompatibleWithNullPtr(returnType, tname, s.Value) {
		if reason := scalarTypeMismatchReasonV1(returnType, tname); reason != "" {
			return fmt.Errorf("%s: %s", frontend.FormatPos(s.At), reason)
		}
		return fmt.Errorf(
			"%s: return type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(s.At),
			returnType,
			tname,
		)
	}
	markOwnedAllocationAggregateCoercion(
		returnType,
		tname,
		s.Value,
		regionID,
		funcs,
		types,
		module,
		imports,
		state,
		analysis,
	)
	if analysis != nil {
		returnFields, err := functionFieldsFromReturnedStructExpr(
			returnType,
			s.Value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if len(returnFields) > 0 || len(analysis.returnFunctionFields) > 0 {
			if len(analysis.returnFunctionFields) == 0 {
				analysis.returnFunctionFields = functionFieldReturnSnapshotMap(
					returnFields,
				)
			} else {
				for fieldName, field := range returnFields {
					mergeFunctionFieldInfoIntoMap(
						analysis.returnFunctionFields,
						fieldName,
						functionFieldInfoAsReturnSnapshot(field),
					)
				}
			}
		}
		returnPayloadFields, err := enumPayloadFieldsFromReturnedStructExpr(
			returnType,
			s.Value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if len(returnPayloadFields) > 0 || len(analysis.returnEnumPayloadFields) > 0 {
			if len(analysis.returnEnumPayloadFields) == 0 {
				analysis.returnEnumPayloadFields = functionFieldReturnSnapshotMap(
					returnPayloadFields,
				)
			} else {
				for fieldName, field := range returnPayloadFields {
					mergeFunctionFieldInfoIntoMap(
						analysis.returnEnumPayloadFields,
						fieldName,
						functionFieldInfoAsReturnSnapshot(field),
					)
				}
			}
		}
		returnPayloads, err := enumPayloadFunctionsFromReturnedEnumExpr(
			returnType,
			s.Value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return err
		}
		if len(returnPayloads) > 0 || len(analysis.returnEnumPayloadFunctions) > 0 {
			if len(analysis.returnEnumPayloadFunctions) == 0 {
				analysis.returnEnumPayloadFunctions = functionFieldReturnSnapshotMap(
					returnPayloads,
				)
			} else {
				for payloadKey, payload := range returnPayloads {
					mergeFunctionFieldInfoIntoMap(
						analysis.returnEnumPayloadFunctions,
						payloadKey,
						functionFieldInfoAsReturnSnapshot(payload),
					)
				}
			}
		}
	}
	state.reachable = false
	return nil
}

func returnOwnerSummaryForExpr(
	expr frontend.Expr,
	returnType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (ReturnResourceSummary, error) {
	if state == nil {
		return nil, nil
	}
	const probe = "\x00return_owner_probe"
	state.clearOwnedRegionSliceOwnerTree(probe)
	defer state.clearOwnedRegionSliceOwnerTree(probe)
	if err := bindOwnedRegionSliceOwnerFromExpr(
		probe,
		returnType,
		expr,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
	); err != nil {
		return nil, err
	}
	summary := ReturnResourceSummary{}
	for _, leaf := range ownedRegionSliceLeafPaths(
		returnType,
		types,
		"",
		map[string]bool{},
	) {
		owner, found := state.ownedRegionSliceOwner(joinResourcePath(probe, leaf))
		if !found || owner == "" {
			continue
		}
		provenance := ResourceProvenance{ParamIndex: SummaryParamUnknown}
		if paramIndex, paramPath, ok :=
			state.ownedRegionSliceOwnerParamSource(owner); ok {
			provenance = ResourceProvenance{
				ParamIndex: paramIndex,
				ParamPath:  paramPath,
			}
		}
		summary[leaf] = []ResourceProvenance{provenance}
	}
	if len(summary) == 0 {
		return nil, nil
	}
	return summary, nil
}

// ---- checker_stmts.go ----

func checkStmts(
	stmts []frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	returnType string,
	borrowedParams map[string]struct{},
	inoutParams map[string]struct{},
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	if err := rejectOwnedStringLoopSuccessorV7(stmts, locals, types, state); err != nil {
		return err
	}
	if state != nil {
		state.pushDeferCaptureFrame()
		defer state.popDeferCaptureFrame()
	}
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.PrintStmt:
			if err := effects.require(s.At, "io"); err != nil {
				return err
			}
			if err := rejectUnboundOwnedAllocationSliceRvalue(
				s.Value,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			tname, _, err := checkExprWithEffects(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			if !isPrintableType(tname, types) {
				return fmt.Errorf("%s: print expects str or []u8", frontend.FormatPos(s.At))
			}
			secretTainted, err := exprSecretTainted(
				s.Value,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if secretTainted {
				return privacyDiagnosticf(s.At, "secret-tainted value cannot be printed")
			}
			if err := recordObservablePrivacyExprV1(
				s.Value,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			); err != nil {
				return err
			}
		case *frontend.BreakStmt:
			if state.loopDepth == 0 {
				return fmt.Errorf("%s: break outside loop", frontend.FormatPos(s.At))
			}
			recordLoopFlowExit(state, "break", analysis)
			if err := state.checkPendingDeferCaptures(s.At); err != nil {
				return err
			}
			state.reachable = false
			return nil
		case *frontend.ContinueStmt:
			if state.loopDepth == 0 {
				return fmt.Errorf("%s: continue outside loop", frontend.FormatPos(s.At))
			}
			recordLoopFlowExit(state, "continue", analysis)
			if err := state.checkPendingDeferCaptures(s.At); err != nil {
				return err
			}
			state.reachable = false
			return nil
		case *frontend.FreeStmt:
			return ownershipDiagnosticf(
				s.At,
				"free(island) is no longer accepted; use drop(island)",
			)
		case *frontend.DropStmt:
			tname, _, err := checkExprWithEffects(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				if path, ok := resourcePathForExpr(s.Value); ok &&
					state.canonicalAggregateReleaseV1 &&
					state.ownedAllocationSlices[path] {
					if _, at, _, _, consumed := state.consumedPath(path); consumed {
						return ownershipDiagnosticf(
							s.At, "owned allocation '%s' is released twice "+
								"(cannot use consumed value '%s'; consumed at %s)",
							path, path, frontend.FormatPos(at),
						)
					}
				}
				return err
			}
			if tname != "island" && !isMemoryRawReleaseType(tname) {
				if !ownedAllocationValueTypeV1(tname, state.canonicalAggregateReleaseV1) {
					if handled, err := checkClosureAggregateDropV10(s, tname, types, state); handled {
						if err != nil {
							return err
						}
						break
					}
					if handled, err := checkOwnedStringGuardedDropV10(s, tname, types, state); handled {
						if err != nil {
							return err
						}
						break
					}
					if handled, err := checkInstantiatedOwnedAggregateParamDropV12(
						s, tname, funcs, types, state, analysis,
					); handled {
						if err != nil {
							return err
						}
						break
					}
					handled, err := checkWholeAggregateOwnedSliceDropV1(
						s,
						tname,
						types,
						state,
					)
					if err != nil {
						return err
					}
					if handled {
						break
					}
					return ownershipDiagnosticf(
						s.At,
						"drop expects an owned value, got '%s'",
						tname,
					)
				}
				if !ownedAllocationSliceExprHasAuthority(
					s.Value,
					funcs,
					module,
					imports,
					state,
				) {
					return ownershipDiagnosticf(
						s.At,
						"drop requires owned allocation authority, got '%s'",
						tname,
					)
				}
				if path, ok := resourcePathForExpr(s.Value); ok {
					// Lowering keys a release by the local that owns the
					// allocation. An aggregate field names the same allocation
					// through an alias, so report the canonical owner while
					// consuming the path the program actually wrote.
					s.OwnerPath = canonicalOwnedAllocationSliceOwnerV1(path, state)
					if sumPayloadBinderOwnsV1(path, state) {
						// A match or if-let binder that moved its payload out
						// is the name lowering knows the payload by.
						s.OwnerPath = path
					}
					markConsumedResourceValue(
						path,
						tname,
						types,
						state,
						s.Value.Pos(),
					)
				}
				break
			}
			source, err := resourceSourceForExpr(s.Value, funcs, module, imports, state)
			if err != nil {
				return err
			}
			if source.ambiguous {
				return ownershipDiagnosticf(
					s.Value.Pos(),
					"resource expression mixes resource provenance",
				)
			}
			if source.unknown {
				return ownershipDiagnosticf(
					s.Value.Pos(),
					"drop requires a value with known ownership provenance",
				)
			}
			if source.known {
				reportPath := source.name
				if path, ok := resourcePathForExpr(s.Value); ok {
					reportPath = path
				}
				if ownership, origin, fromParam := state.resourceParamOwnershipForPath(
					source.name,
				); fromParam && ownership != "consume" {
					if _, ok := resourcePathForExpr(s.Value); !ok {
						reportPath = origin
					}
					switch ownership {
					case "borrow":
						return ownershipDiagnosticf(
							s.Value.Pos(),
							"drop requires an owned value, but '%s' is borrowed",
							reportPath,
						)
					case "inout":
						return ownershipDiagnosticf(
							s.Value.Pos(),
							"drop requires an owned value, but '%s' is inout",
							reportPath,
						)
					default:
						return ownershipDiagnosticf(
							s.Value.Pos(),
							("drop requires explicit consume ownership for " +
								"parameter-derived value '%s'"),
							reportPath,
						)
					}
				}
				if deferredAt, pending := state.pendingDeferredDrop(source.name); pending {
					return ownershipDiagnosticf(
						s.Value.Pos(),
						("resource '%s' is already scheduled for drop by defer at %s"),
						reportPath,
						frontend.FormatPos(deferredAt),
					)
				}
				s.OwnerPath = state.preferredResourceOwnerPath(source.name)
				markConsumedResourceValue(
					source.name,
					tname,
					types,
					state,
					s.Value.Pos(),
				)
				state.markOwnedRegionSlicesConsumedByOwner(source.name, s.Value.Pos())
				state.markResourceFinalized(source.name, "dropped", s.Value.Pos())
				if err := state.checkPendingDeferCaptures(s.At); err != nil {
					return err
				}
			}
		case *frontend.ReturnStmt:
			if path, ok := resourcePathForExpr(s.Value); ok {
				if scheduledPath, deferredAt, pending := state.pendingDeferredDropForPath(
					path,
				); pending {
					return ownershipDiagnosticf(
						s.At,
						("cannot return '%s' because '%s' is scheduled for drop by " +
							"defer at %s"),
						path,
						scheduledPath,
						frontend.FormatPos(deferredAt),
					)
				}
			}
			if err := checkReturnStmt(
				s,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				returnType,
				borrowedParams,
				state,
				effects,
				analysis,
			); err != nil {
				return err
			}
			if state.canonicalAggregateReleaseV1 {
				state.inoutReleaseExits = mergeInoutReleaseExitsV1(
					state.inoutReleaseExits,
					inoutSliceOwnerSummaryForState(state.inoutReleaseParams, types, state),
				)
			}
		case *frontend.ThrowStmt:
			if state.throwType == "" {
				return fmt.Errorf("%s: throw is only allowed in throwing functions", frontend.FormatPos(s.At))
			}
			tname, throwRegion, err := checkExprWithEffects(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			if err := rejectMemoryRawRejectedOwnerTransferV1(s.Value, locals, state); err != nil {
				return err
			}
			if !typesCompatibleWithNullPtr(state.throwType, tname, s.Value) {
				return fmt.Errorf(
					"%s: throw type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(s.At),
					state.throwType,
					tname,
				)
			}
			markOwnedAllocationAggregateCoercion(
				state.throwType,
				tname,
				s.Value,
				throwRegion,
				funcs,
				types,
				module,
				imports,
				state,
				analysis,
			)
			if surfaceType, ok := surfaceEphemeralValueType(state.throwType, types); ok {
				return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via throw; keep Surface " +
					"Frame/Event/DrawContext values local to the active Surface " +
					"turn"), surfaceType)
			}
			if surfaceType, ok := surfaceEphemeralValueType(tname, types); ok {
				return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via throw; keep Surface " +
					"Frame/Event/DrawContext values local to the active Surface " +
					"turn"), surfaceType)
			}
			if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
				return lifetimeDiagnosticf(s.At, ("surface frame pixels cannot escape via throw; keep " +
					"Frame.pixels local to the active Surface frame"))
			}
			if typeMayContainRegion(
				tname,
				types,
			) || typeMayContainPtr(
				tname,
				types,
			) || typeMayContainRegion(
				state.throwType,
				types,
			) || typeMayContainPtr(
				state.throwType,
				types,
			) {
				if err := checkBorrowedEscape(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					func(borrowedName string) error {
						return lifetimeDiagnosticf(s.At, "borrowed local '%s' cannot escape via throw", borrowedName)
					},
				); err != nil {
					return err
				}
			}
			if typeMayContainRegion(tname, types) || typeMayContainRegion(state.throwType, types) {
				if err := checkRegionTreeWithinScope(
					regionTreeForExpr(tname, s.Value, regionNone, types, state),
					regionNone,
					s.At,
					state,
				); err != nil {
					return err
				}
			}
			if typeContainsResourceHandle(state.throwType, types) {
				summary, unknown, err := returnResourceSummaryForExpr(
					s.Value,
					state.throwType,
					funcs,
					types,
					module,
					imports,
					state,
				)
				if err != nil {
					return err
				}
				if !unknown {
					if err := state.recordThrowResourceSummary(summary, s.At); err != nil {
						return err
					}
				}
			}
			secretTainted, err := exprSecretTainted(
				s.Value,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			privacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			privacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if analysis.underPrivacyControlV1() {
				privacySources = mergePrivacyParameterSourceSetsV1(
					privacySources,
					analysis.privacyControlSources,
				)
				privacyValue, err = joinPrivacyStaticValuesV1(
					privacyValue,
					analysis.privacyControlValue,
				)
				if err != nil {
					return err
				}
				privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
			}
			analysis.recordThrowPrivacySourcesV1(
				privacySources,
				analysis.underPrivacyControlV1(),
			)
			if err := analysis.recordThrowPrivacyValueV1(privacyValue); err != nil {
				return err
			}
			if secretTainted {
				analysis.throwSecretTaint = true
				if analysis.rejectSecretReturn {
					return privacyDiagnosticf(s.At, (("secret-tainted value cannot be thrown from " +
						"@export function ") +
						"'%s'"), analysis.exportedFuncName)
				}
				if !analysis.allowSecretReturn {
					return privacyDiagnosticf(s.At, ("secret-tainted value requires semantic clause 'privacy' " +
						"before throw"))
				}
			}
			state.reachable = false
		case *frontend.DeferStmt:
			if err := validateDeferBodyControl(s.Body, 0); err != nil {
				return err
			}
			if err := rejectDeferredOwnedAllocationDrops(
				s.Body,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			scopeID := regionNone
			if state.deferScopes != nil {
				if scoped, ok := state.deferScopes[s]; ok {
					scopeID = scoped
				}
			}
			captures := collectDeferCaptures(s.Body, locals)
			finalizers := deferredResourceFinalizers(s.Body)
			if finalizer, closed := conditionalDeferredOwnedSliceFinalizerV1(
				s.Body, funcs, module, imports, state,
			); closed {
				finalizers = []deferredResourceFinalizer{finalizer}
			}
			finalizers = deferredReleaseFinalizersV2(s.Body, finalizers, funcs, module, imports, state)
			for _, finalizer := range finalizers {
				if deferredAt, pending := state.pendingDeferredDrop(
					finalizer.ownerPath,
				); pending {
					return ownershipDiagnosticf(
						finalizer.pos,
						("resource '%s' is already scheduled for drop by defer at %s"),
						finalizer.ownerPath,
						frontend.FormatPos(deferredAt),
					)
				}
			}
			if err := withActiveScope(state, scopeID, func() error {
				return checkDeferBody(
					s.Body,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					returnType,
					borrowedParams,
					inoutParams,
					state,
					effects,
					analysis,
				)
			}); err != nil {
				return err
			}
			for _, finalizer := range finalizers {
				if err := state.registerPendingDeferredDrop(
					finalizer.ownerPath,
					finalizer.pos,
				); err != nil {
					return err
				}
			}
			state.registerDeferCaptures(captures)
		case *frontend.IslandStmt:
			if err := effects.requireAll(s.At, []string{"alloc", "islands", "mem"}); err != nil {
				return err
			}
			sizeType, _, err := checkExprWithEffects(
				s.Size,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			if !isInt32Like(sizeType) {
				return fmt.Errorf("%s: island size must be i32/u8", frontend.FormatPos(s.At))
			}
			if err := state.enterIsland(s.Name); err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			if err := checkStmts(
				s.Body,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				returnType,
				borrowedParams,
				inoutParams,
				state,
				effects,
				analysis,
			); err != nil {
				state.exitIsland()
				return err
			}
			state.exitIsland()
		case *frontend.LetStmt:
			state.clearConsumed(s.Name)
			resolved, err := resolveTypeName(&s.Type, module, imports)
			if err != nil {
				return err
			}
			s.Type.Name = resolved
			if _, err := ensureTypeInfo(resolved, types); err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			valType := ""
			valRegion := regionNone
			handledFunctionSymbol := false
			if s.Type.Kind == frontend.TypeRefFunction {
				if _, ok := s.Value.(*frontend.ClosureExpr); ok {
					if info, exists := locals[s.Name]; exists && info.FunctionTypeValue {
						valType = resolved
						valRegion = regionNone
						handledFunctionSymbol = true
					}
				} else if id, ok := s.Value.(*frontend.IdentExpr); ok {
					if info, exists := locals[s.Name]; exists && info.FunctionTypeValue {
						if info.FunctionValue == "" {
							if sourceInfo, sourceExists := locals[id.Name]; !sourceExists ||
								!sourceInfo.FunctionTypeValue {
								return unsupportedFunctionTypedLocalInitializerSourceError(s.At, s.Name)
							}
						}
						valType = resolved
						valRegion = regionNone
						handledFunctionSymbol = true
					}
				} else if _, ok := s.Value.(*frontend.FieldAccessExpr); ok {
					if info, exists := locals[s.Name]; exists &&
						info.FunctionTypeValue &&
						info.FunctionValue !=
							"" {
						valType = resolved
						valRegion = regionNone
						handledFunctionSymbol = true
					}
				}
			}
			if err := rejectAggregateCollectionBirthMoveV1(s.Value, state); err != nil {
				return err
			}
			markAggregateCollectionBirthsV1(s.Name, resolved, s.Value, types, state)
			if !handledFunctionSymbol {
				var checkErr error
				valType, valRegion, checkErr = checkExprWithEffects(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				)
				if checkErr != nil {
					return checkErr
				}
			}
			if !typesCompatibleWithNullPtr(resolved, valType, s.Value) {
				if reason := scalarTypeMismatchReasonV1(resolved, valType); reason != "" {
					return fmt.Errorf("%s: %s", frontend.FormatPos(s.At), reason)
				}
				return fmt.Errorf(
					"%s: type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(s.At),
					resolved,
					valType,
				)
			}
			markOwnedAllocationAggregateCoercion(
				resolved,
				valType,
				s.Value,
				valRegion,
				funcs,
				types,
				module,
				imports,
				state,
				analysis,
			)
			if err := checkWholeOwnershipValueAvailable(s.Value, types, module, imports, state); err != nil {
				return err
			}
			if err := consumeOptionalCollectionLocalSourceV1(
				s.Value, resolved, locals, types, state,
			); err != nil {
				return err
			}
			secretTainted, err := exprSecretTainted(
				s.Value,
				valType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			if typeUsesSecret(resolved, types) {
				secretTainted = true
			}
			privacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				valType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			privacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				valType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if analysis.underPrivacyControlV1() {
				privacySources = mergePrivacyParameterSourceSetsV1(
					privacySources,
					analysis.privacyControlSources,
				)
				privacyValue, err = joinPrivacyStaticValuesV1(
					privacyValue,
					analysis.privacyControlValue,
				)
				if err != nil {
					return err
				}
				privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
			}
			analysis.setLocalSecretTaint(s.Name, secretTainted)
			analysis.setLocalPrivacyParameterSourcesV1(s.Name, privacySources)
			analysis.setLocalPrivacyValueV1(s.Name, privacyValue)
			if source, ok := surfaceFramePixelsSourceExpr(s.Value, locals, globals, types, analysis); ok {
				bindLocalSurfaceFramePixelsSource(locals, analysis, s.Name, source)
			} else {
				bindLocalSurfaceFramePixelsSource(locals, analysis, s.Name, "")
			}
			if owner, ok := surfaceHandleOwnerPathExprWithAnalysis(
				s.Value,
				locals,
				globals,
				types,
				analysis,
			); ok {
				analysis.setLocalSurfaceHandleOwner(s.Name, owner)
			} else {
				analysis.setLocalSurfaceHandleOwner(s.Name, "")
			}
			bindSurfaceFrameOwnerForLocal(s.Name, resolved, s.Value, analysis)
			if typeMayContainRegion(resolved, types) {
				scopeID := localScopeID(s.Name, state)
				if err := checkRegionTreeWithinScope(
					regionTreeForExpr(resolved, s.Value, valRegion, types, state),
					scopeID,
					s.At,
					state,
				); err != nil {
					return err
				}
				bindRegionTreeFromExpr(s.Name, resolved, s.Value, valRegion, types, state)
			}
			state.bindRegion(s.Name, valRegion)
			bindBorrowedPtrAliasFromExpr(
				s.Name,
				resolved,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				borrowedParams,
			)
			if err := transferMemoryRawOwnerLocalV1(
				s.Name,
				resolved,
				s.Value,
				types,
				locals,
				state,
			); err != nil {
				return err
			}
			if err := bindResourceTreeFromExpr(
				s.Name,
				resolved,
				s.Value,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := bindOwnedRegionSliceOwnerFromExpr(
				s.Name,
				resolved,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := rejectCanonicalNestedOwnedStringV1(
				s.Value, funcs, module, imports, state,
			); err != nil {
				return err
			}
			if resolved != "str" {
				if err := rejectCanonicalOwnedStringLeafV1(
					s.Value,
					valType,
					fmt.Sprintf("'%s' of type '%s'", s.Name, resolved),
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			bindOwnedAllocationSliceFromExpr(
				s.Name,
				resolved,
				valType,
				s.Value,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err := consumeConsentTokenMoveSourcesV1(
				s.Value,
				resolved,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.AssignStmt:
			if err := state.captureIslandCollectionStoreV12(
				s, funcs, module, imports,
			); err != nil {
				return err
			}
			if s.CompoundValue != nil && compoundIndexTargetHasSideEffects(s.Target) {
				return fmt.Errorf(("%s: compound index assignment target with side effects is " +
					"not supported; use an explicit temporary index"), frontend.FormatPos(s.At))
			}
			if idx, ok := s.Target.(*frontend.IndexExpr); ok {
				if err := rejectRepresentationMetadataExprAssignment(
					idx.Base,
					locals,
					globals,
					types,
				); err != nil {
					return err
				}
				indexType, _, err := checkExprWithEffects(
					idx.Index,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				)
				if err != nil {
					return err
				}
				if !isInt32Like(indexType) {
					return fmt.Errorf("%s: index must be i32/u8", frontend.FormatPos(idx.At))
				}
				if _, _, err := checkExprWithEffects(
					idx.Base,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				); err != nil {
					return err
				}
			}
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if err := state.checkAssignTargetNotConsumedV16(
					id.Name, s.Value, s.At, locals,
				); err != nil {
					return err
				}
				if g, ok := globals[id.Name]; ok {
					if !g.Mutable {
						if g.Const {
							return fmt.Errorf("%s: cannot assign to const '%s'", frontend.FormatPos(s.At), id.Name)
						}
						return fmt.Errorf("%s: cannot assign to val '%s'", frontend.FormatPos(s.At), id.Name)
					}
					if analysis != nil {
						analysis.touchesMutableGlobals = true
					}
					if g.FunctionTypeValue {
						targetInfo := LocalInfo{
							TypeName:                g.TypeName,
							SlotCount:               FnPtrSlotCount,
							FunctionTypeValue:       true,
							FunctionParamTypes:      append([]string(nil), g.FunctionParamTypes...),
							FunctionParamOwnership:  append([]string(nil), g.FunctionParamOwnership...),
							FunctionReturnType:      g.FunctionReturnType,
							FunctionReturnOwnership: g.FunctionReturnOwnership,
							FunctionThrowsType:      g.FunctionThrowsType,
							FunctionEffects:         append([]string(nil), g.FunctionEffects...),
						}
						allowCapturedGlobalSnapshot, err := allowCapturedGlobalFunctionSnapshot(
							s.Value,
							locals,
							funcs,
							types,
							module,
							state,
						)
						if err != nil {
							return err
						}
						if err := validateFunctionTypedAssignmentValue(
							id.Name,
							targetInfo,
							s.Value,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							s.At,
							allowCapturedGlobalSnapshot,
							callableBoundaryGlobal,
						); err != nil {
							return err
						}
						if err := recordObservablePrivacyExprV1(
							s.Value,
							g.TypeName,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							analysis,
						); err != nil {
							return err
						}
						continue
					}
					valType, _, err := checkExprWithEffects(
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
					)
					if err != nil {
						return err
					}
					if !typesCompatibleWithNullPtr(g.TypeName, valType, s.Value) {
						return fmt.Errorf(
							"%s: type mismatch: expected '%s', got '%s'",
							frontend.FormatPos(s.At),
							g.TypeName,
							valType,
						)
					}
					markOwnedAllocationAggregateCoercion(
						g.TypeName,
						valType,
						s.Value,
						regionNone,
						funcs,
						types,
						module,
						imports,
						state,
						analysis,
					)
					if ownedAllocationValueTypeV1(g.TypeName, state.canonicalAggregateReleaseV1) &&
						ownedAllocationSliceExprHasAuthority(
							s.Value,
							funcs,
							module,
							imports,
							state,
						) {
						return ownershipDiagnosticf(
							s.At,
							("owned slice global store to '%s' is unsupported until " +
								"global token sidecars and overwrite cleanup are available"),
							id.Name,
						)
					}
					if err := checkWholeOwnershipValueAvailable(
						s.Value,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if surfaceType, ok := surfaceEphemeralValueType(g.TypeName, types); ok {
						return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
							"assignment to ") +
							"'%s'; keep Surface Frame/Event/DrawContext values local to " +
							"the active Surface turn"), surfaceType, id.Name)
					}
					if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
						return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
							"assignment to ") +
							"'%s'; keep Surface Frame/Event/DrawContext values local to " +
							"the active Surface turn"), surfaceType, id.Name)
					}
					if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
						return lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via global " +
							"assignment to ") +
							"'%s'; keep Frame.pixels local to the active Surface frame"), id.Name)
					}
					if typeMayContainRegion(valType, types) || typeMayContainRegion(g.TypeName, types) ||
						typeMayContainPtr(valType, types) || typeMayContainPtr(g.TypeName, types) {
						if err := checkBorrowedAggregateEscape(
							s.Value,
							g.TypeName,
							"be stored in global",
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							s.At,
						); err != nil {
							return err
						}
						if err := checkBorrowedEscape(
							s.Value,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							func(borrowedName string) error {
								decision := islandkernel.CanStoreGlobal(islandkernel.EscapeRequest{
									Ref: islandKernelSemanticBorrowRef(borrowedName),
								})
								if decision.Decision == islandkernel.Accept {
									return nil
								}
								return lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
									"assignment to ") +
									"'%s' (%s)"), borrowedName, id.Name, decision.Reason.Code)
							},
						); err != nil {
							return err
						}
					}
					if valType == "ptr" {
						if borrowedName, borrowed := borrowedPtrOwnerFromExpr(
							s.Value,
							state,
							borrowedParams,
						); borrowed {
							return lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
								"assignment to ") +
								"'%s'"), borrowedName, id.Name)
						}
					}
					secretTainted, err := exprSecretTainted(
						s.Value,
						valType,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						analysis,
					)
					if err != nil {
						return err
					}
					if analysis.underSecretControl() {
						secretTainted = true
					}
					if secretTainted {
						return privacyDiagnosticf(
							s.At,
							"secret-tainted value cannot be stored in global '%s'",
							id.Name,
						)
					}
					if err := recordObservablePrivacyExprV1(
						s.Value,
						valType,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						analysis,
					); err != nil {
						return err
					}
					if ownedAllocationValueTypeV1(valType, state.canonicalAggregateReleaseV1) &&
						ownedAllocationSliceExprHasAuthority(
							s.Value,
							funcs,
							module,
							imports,
							state,
						) {
						if source, ok := resourcePathForExpr(s.Value); ok {
							markConsumedResourceValue(
								source,
								valType,
								types,
								state,
								s.Value.Pos(),
							)
							delete(state.ownedAllocationSlices, source)
						}
					}
					continue
				}
			}
			targetInfo, targetType, err := resolveAssignTarget(s.Target, locals, globals, types)
			if err != nil {
				return err
			}
			if targetInfo.Global && analysis != nil {
				analysis.touchesMutableGlobals = true
			}
			if !targetInfo.Global {
				if err := checkLocalScope(targetInfo.Name, state, s.At); err != nil {
					return err
				}
			}
			if !targetInfo.Mutable && !collectionEnumBorrowRestorePutV18(s, borrowedParams) {
				if targetInfo.Const {
					return fmt.Errorf("%s: cannot assign to const '%s'", frontend.FormatPos(s.At), targetInfo.Name)
				}
				return fmt.Errorf("%s: cannot assign to val '%s'", frontend.FormatPos(s.At), targetInfo.Name)
			}
			targetOwnershipPath := ""
			if path, ok := canonicalOwnershipAccessPath(s.Target); ok {
				if err := state.checkAssignableOwnershipPath(path, s.At); err != nil {
					return err
				}
				targetOwnershipPath = path
				if scheduledPath, deferredAt, pending := state.pendingDeferredDropForPath(
					path,
				); pending {
					return ownershipDiagnosticf(
						s.At,
						("cannot overwrite '%s' because it is scheduled for drop by " +
							"defer at %s"),
						scheduledPath,
						frontend.FormatPos(deferredAt),
					)
				}
			}
			handledFunctionAssignment := false
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if localInfo, exists := locals[id.Name]; exists && localInfo.FunctionTypeValue {
					markMutableFunctionTypedGlobalSource(s.Value, globals, analysis)
					if err := validateFunctionTypedAssignmentValue(
						id.Name,
						localInfo,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						s.At,
						true,
						callableBoundaryLocal,
					); err != nil {
						return err
					}
					if err := updateFunctionTypedLocalAssignmentMetadata(
						id.Name,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					}
					handledFunctionAssignment = true
				}
			} else if targetName, fieldInfo, ok, err := functionFieldLocalInfoFromExpr(
				s.Target,
				locals,
				types,
			); err != nil {
				return err
			} else if ok {
				markMutableFunctionTypedGlobalSource(s.Value, globals, analysis)
				if err := validateFunctionTypedAssignmentValue(
					targetName,
					fieldInfo,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					s.At,
					true,
					callableBoundaryStructField,
				); err != nil {
					return err
				}
				if err := updateFunctionTypedFieldAssignmentMetadata(
					targetName,
					fieldInfo,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
				handledFunctionAssignment = true
			}
			valType := targetType
			valRegion := regionNone
			if !handledFunctionAssignment {
				var err error
				valType, valRegion, err = checkExprWithEffects(
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				)
				if err != nil {
					return err
				}
			}
			if !typesCompatibleWithNullPtr(targetType, valType, s.Value) {
				if reason := scalarTypeMismatchReasonV1(targetType, valType); reason != "" {
					return fmt.Errorf("%s: %s", frontend.FormatPos(s.At), reason)
				}
				return fmt.Errorf(
					"%s: type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(s.At),
					targetType,
					valType,
				)
			}
			if err := rejectOwnedAllocationSliceBorrowOverwrite(
				targetOwnershipPath,
				targetType,
				valRegion,
				state,
				s.At,
			); err != nil {
				return err
			}
			if err := rejectAggregateCollectionScopeEscapeV1(
				targetInfo, targetType, s.Value, locals, funcs, types,
				module, imports, state, s.At,
			); err != nil {
				return err
			}
			if err := rejectAggregateCollectionBirthOverwriteV1(s.Target, state, s.At); err != nil {
				return err
			}
			if err := rejectAggregateCollectionBirthMoveV1(s.Value, state); err != nil {
				return err
			}
			if err := rejectCanonicalNestedOwnedStringV1(
				s.Value, funcs, module, imports, state,
			); err != nil {
				return err
			}
			if _, field := s.Target.(*frontend.FieldAccessExpr); field || targetType != "str" {
				if err := rejectCanonicalOwnedStringLeafV1(
					s.Value,
					valType,
					fmt.Sprintf("'%s'", targetOwnershipPath),
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			if targetType == "str" && state.canonicalAggregateReleaseV1 &&
				state.ownedAllocationSlices[targetOwnershipPath] &&
				!ownedAllocationSliceExprHasAuthority(s.Value, funcs, module, imports, state) {
				return ownershipDiagnosticf(
					s.At,
					("owned String '%s' can only be overwritten with another owned String; " +
						"use '.copy()'"),
					targetOwnershipPath,
				)
			}
			if ownedAllocationValueTypeV1(targetType, state.canonicalAggregateReleaseV1) &&
				state.ownedAllocationSlices[targetOwnershipPath] &&
				!ownedAllocationSliceAssignmentPreservesAllocation(
					targetOwnershipPath,
					s.Value,
					funcs,
					module,
					imports,
					state,
				) {
				state.markBorrowedSliceViewsConsumedByOwner(
					targetOwnershipPath,
					s.At,
				)
			}
			markOwnedAllocationAggregateCoercion(
				targetType,
				valType,
				s.Value,
				valRegion,
				funcs,
				types,
				module,
				imports,
				state,
				analysis,
			)
			if err := checkWholeOwnershipValueAvailable(s.Value, types, module, imports, state); err != nil {
				return err
			}
			if err := consumeOptionalCollectionLocalSourceV1(
				s.Value, targetType, locals, types, state,
			); err != nil {
				return err
			}
			invalidateReassignedHeapRootViewsV2(
				targetOwnershipPath, targetType, s.Value, s.At, types, state,
			)
			quarantinedOwnedSliceLocalField := false
			if _, field := s.Target.(*frontend.FieldAccessExpr); field {
				markOwnedAllocationAggregateFieldTransfer(
					valType,
					s.Value,
					valRegion,
					funcs,
					types,
					module,
					imports,
					state,
					analysis,
				)
			}
			if ownedAllocationValueTypeV1(targetType, state.canonicalAggregateReleaseV1) &&
				ownedAllocationSliceExprHasAuthority(
					s.Value,
					funcs,
					module,
					imports,
					state,
				) {
				targetPath, _ := canonicalOwnershipAccessPath(s.Target)
				if targetInfo.Global {
					return ownershipDiagnosticf(
						s.At,
						("owned %s global store to '%s' is unsupported until " +
							"global token sidecars and overwrite cleanup are available"),
						ownedAllocationKindV1(targetType),
						targetPath,
					)
				}
				if _, outParam := inoutParams[targetInfo.Name]; outParam &&
					!state.canonicalAggregateReleaseV1 {
					return ownershipDiagnosticf(
						s.At,
						("owned slice inout assignment to '%s' is unsupported until " +
							"inout token sidecars and overwrite cleanup are available"),
						targetPath,
					)
				}
				if _, field := s.Target.(*frontend.FieldAccessExpr); field {
					if targetInfo.ActorField {
						return ownershipDiagnosticf(
							s.At,
							("owned slice assignment to actor field '%s' is unsupported " +
								"until transactional actor release glue is available"),
							targetPath,
						)
					}
					// The default lane keeps the old field binding quarantined;
					// only the canonical dataflow retires the overwritten claim.
					if !state.canonicalAggregateReleaseV1 {
						quarantinedOwnedSliceLocalField = true
					} else if state.ownedAllocationSlices[targetPath] {
						markConsumedResourceValue(targetPath, targetType, types, state, s.At)
						state.bindOwnershipAlias(targetPath, "")
					}
				}
			}
			secretTainted := false
			if !handledFunctionAssignment {
				var err error
				secretTainted, err = exprSecretTainted(
					s.Value,
					valType,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil {
					return err
				}
			}
			privacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				valType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			privacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				valType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if analysis.underPrivacyControlV1() {
				privacySources = mergePrivacyParameterSourceSetsV1(
					privacySources,
					analysis.privacyControlSources,
				)
				privacyValue, err = joinPrivacyStaticValuesV1(
					privacyValue,
					analysis.privacyControlValue,
				)
				if err != nil {
					return err
				}
				privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
			}
			if secretTainted && targetInfo.ActorField {
				return privacyDiagnosticf(s.At, ("secret-tainted value cannot be stored in actor state field " +
					"'%s'"), targetInfo.Name)
			}
			if targetInfo.ActorField {
				if err := analysis.recordObservablePrivacyEffectV1(
					privacySources,
					privacyValue,
				); err != nil {
					return err
				}
			}
			if targetInfo.Global {
				if surfaceType, ok := surfaceEphemeralValueType(targetType, types); ok {
					return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
						"assignment to ") +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
					return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
						"assignment to ") +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
					return lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via global " +
						"assignment to ") +
						"'%s'; keep Frame.pixels local to the active Surface frame"), targetInfo.Name)
				}
				if typeMayContainRegion(valType, types) || typeMayContainRegion(targetType, types) ||
					typeMayContainPtr(valType, types) || typeMayContainPtr(targetType, types) {
					if err := checkBorrowedAggregateEscape(
						s.Value,
						targetType,
						"be stored in global",
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
						s.At,
					); err != nil {
						return err
					}
					if err := checkBorrowedEscape(
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
						func(borrowedName string) error {
							decision := islandkernel.CanStoreGlobal(islandkernel.EscapeRequest{
								Ref: islandKernelSemanticBorrowRef(borrowedName),
							})
							if decision.Decision == islandkernel.Accept {
								return nil
							}
							return lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
								"assignment to ") +
								"'%s' (%s)"), borrowedName, targetInfo.Name, decision.Reason.Code)
						},
					); err != nil {
						return err
					}
				}
				if secretTainted {
					return privacyDiagnosticf(
						s.At,
						"secret-tainted value cannot be stored in global '%s'",
						targetInfo.Name,
					)
				}
				if err := analysis.recordObservablePrivacyEffectV1(
					privacySources,
					privacyValue,
				); err != nil {
					return err
				}
				continue
			}
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				analysis.setLocalSecretTaint(id.Name, secretTainted || typeUsesSecret(targetType, types))
				analysis.setLocalPrivacyParameterSourcesV1(id.Name, privacySources)
				analysis.setLocalPrivacyValueV1(id.Name, privacyValue)
				if source, ok := surfaceFramePixelsSourceExpr(s.Value, locals, globals, types, analysis); ok {
					bindLocalSurfaceFramePixelsSource(locals, analysis, id.Name, source)
				} else {
					bindLocalSurfaceFramePixelsSource(locals, analysis, id.Name, "")
				}
				if owner, ok := surfaceHandleOwnerPathExprWithAnalysis(
					s.Value,
					locals,
					globals,
					types,
					analysis,
				); ok {
					analysis.setLocalSurfaceHandleOwner(id.Name, owner)
				} else {
					analysis.setLocalSurfaceHandleOwner(id.Name, "")
				}
				if targetType == surfaceFrameTypeName {
					analysis.clearSurfaceFramePresented(id.Name)
				}
				bindSurfaceFrameOwnerForLocal(id.Name, targetType, s.Value, analysis)
				if localInfo, exists := locals[id.Name]; exists && localInfo.Mutable {
					if fields, err := functionFieldsFromReturnedStructExpr(
						targetType,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					} else if len(fields) > 0 || len(localInfo.FunctionFields) > 0 {
						localInfo.FunctionFields = cloneFunctionFieldMap(fields)
						locals[id.Name] = localInfo
					}
					if payloadFields, err := enumPayloadFieldsFromReturnedStructExpr(
						targetType,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					} else if len(payloadFields) > 0 || len(localInfo.EnumPayloadFields) > 0 {
						localInfo.EnumPayloadFields = cloneFunctionFieldMap(payloadFields)
						locals[id.Name] = localInfo
					}
				}
			} else if info, ok := types[targetType]; ok && info.Kind == TypeStruct {
				if err := updateFunctionTypedStructFieldAssignmentMetadata(
					s.Target,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
				if err := updateEnumPayloadStructFieldAssignmentMetadata(
					s.Target,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
			} else if info, ok := types[targetType]; ok && info.Kind == TypeEnum {
				if err := updateEnumPayloadStructFieldAssignmentMetadata(
					s.Target,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
			} else if secretTainted {
				analysis.setLocalSecretTaint(targetInfo.Name, true)
				analysis.setLocalPrivacyValueV1(targetInfo.Name, privacyValue)
			}
			if _, outParam := inoutParams[targetInfo.Name]; outParam {
				if surfaceType, ok := surfaceEphemeralValueType(targetType, types); ok {
					return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via inout assignment to " +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
					return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via inout assignment to " +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
					return lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via inout " +
						"assignment to ") +
						"'%s'; keep Frame.pixels local to the active Surface frame"), targetInfo.Name)
				}
				if valRegion < regionNone || typeMayContainPtr(
					targetType,
					types,
				) || typeMayContainPtr(
					valType,
					types,
				) {
					if err := checkBorrowedInoutEscape(
						s.Value,
						targetInfo.Name,
						s.At,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
					); err != nil {
						return err
					}
				}
			}
			if _, ok := s.Target.(*frontend.IndexExpr); !ok {
				targetResourceName := targetInfo.Name
				if path, ok := resourcePathForExpr(s.Target); ok {
					targetResourceName = path
				}
				if targetType == surfaceFrameTypeName {
					analysis.clearSurfaceFramePresented(targetResourceName)
				}
				bindSurfaceFrameOwnerForLocal(targetResourceName, targetType, s.Value, analysis)
				if typeMayContainRegion(targetType, types) {
					scopeID := localScopeID(targetInfo.Name, state)
					if err := checkRegionTreeWithinScope(
						regionTreeForExpr(targetType, s.Value, valRegion, types, state),
						scopeID,
						s.At,
						state,
					); err != nil {
						return err
					}
					bindRegionTreeFromExpr(targetResourceName, targetType, s.Value, valRegion, types, state)
				}
				state.bindRegion(targetResourceName, valRegion)
				bindBorrowedPtrAliasFromExpr(
					targetResourceName,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					borrowedParams,
				)
				retireIslandReplacementViewsV2(s, targetResourceName, targetType, types, state)
				if err := transferMemoryRawOwnerLocalV1(
					targetResourceName,
					targetType,
					s.Value,
					types,
					locals,
					state,
				); err != nil {
					return err
				}
				if err := bindResourceTreeFromExpr(
					targetResourceName,
					targetType,
					s.Value,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					targetResourceName,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if !quarantinedOwnedSliceLocalField {
					if err := checkOwnedStringOptionalFieldRHSV10(
						targetResourceName, targetType, valType, s.Value, funcs, module, imports, state,
					); err != nil {
						return err
					}
					bindOwnedAllocationSliceFromExpr(
						targetResourceName,
						targetType,
						valType,
						s.Value,
						funcs,
						types,
						module,
						imports,
						state,
					)
				}
			}
			if targetOwnershipPath != "" {
				if !clearConsumedReassignedHeapRootV2(targetOwnershipPath, targetType, types, state) {
					state.clearConsumedTree(targetOwnershipPath)
				}
				state.recordInoutReleaseWriteV1(targetOwnershipPath, types)
			}
			if err := consumeConsentTokenMoveSourcesV1(
				s.Value,
				targetType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.IfStmt:
			condType, _, err := checkExprWithEffects(
				s.Cond,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			if !isConditionType(condType) {
				return fmt.Errorf("%s: condition must be bool or i32/u8", frontend.FormatPos(s.At))
			}
			condSecretTainted, err := exprSecretTainted(
				s.Cond,
				condType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			condPrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Cond,
				condType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			condPrivacyValue, err := exprPrivacyStaticValueV1(
				s.Cond,
				condType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			scopeIDs := branchScopeInfo{thenID: regionNone, elseID: regionNone}
			if scoped, ok := state.ifScopes[s]; ok {
				scopeIDs = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			thenReachable := true
			elseReachable := true
			if lit, ok := s.Cond.(*frontend.BoolLitExpr); ok {
				thenReachable = lit.Value
				elseReachable = !lit.Value
			}
			state.regionVars = copyRegionVars(before)
			restoreFlow(state, beforeFlow)
			analysis.restoreSecretTaint(beforeTaint)
			if err := withActiveScope(state, scopeIDs.thenID, func() error {
				return analysis.withSecretControlSourcesV1(
					condSecretTainted,
					condPrivacySources,
					condPrivacyValue,
					func() error {
						return checkStmts(
							s.Then,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							returnType,
							borrowedParams,
							inoutParams,
							state,
							effects,
							analysis,
						)
					})
			}); err != nil {
				return err
			}
			thenVars := copyRegionVars(state.regionVars)
			thenFlow := snapshotFlow(state)
			if !thenReachable {
				thenFlow.reachable = false
			}
			thenTaint := analysis.copySecretTaint()
			var elseVars map[string]int
			var elseFlow flowSnapshot
			var elseTaint map[string]bool
			if len(s.Else) > 0 {
				state.regionVars = copyRegionVars(before)
				restoreFlow(state, beforeFlow)
				analysis.restoreSecretTaint(beforeTaint)
				if err := withActiveScope(state, scopeIDs.elseID, func() error {
					return analysis.withSecretControlSourcesV1(
						condSecretTainted,
						condPrivacySources,
						condPrivacyValue,
						func() error {
							return checkStmts(
								s.Else,
								locals,
								globals,
								funcs,
								types,
								module,
								imports,
								returnType,
								borrowedParams,
								inoutParams,
								state,
								effects,
								analysis,
							)
						})
				}); err != nil {
					return err
				}
				elseVars = copyRegionVars(state.regionVars)
				elseFlow = snapshotFlow(state)
				if !elseReachable {
					elseFlow.reachable = false
				}
				elseTaint = analysis.copySecretTaint()
			} else {
				elseVars = before
				elseFlow = beforeFlow
				if !elseReachable {
					elseFlow.reachable = false
				}
				elseTaint = beforeTaint
			}
			mergeControlFlowWithLabels(
				state,
				analysis,
				thenVars,
				thenFlow,
				thenTaint,
				elseVars,
				elseFlow,
				elseTaint,
				"then",
				"else",
			)
			markUnknownRegions(state)
		case *frontend.IfLetStmt:
			valueType, valueRegion, err := checkExprWithEffects(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			valueSecretTainted, err := exprSecretTainted(
				s.Value,
				valueType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			valuePrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				valueType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			valuePrivacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				valueType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			valueInfo, valueInfoOK := types[valueType]
			if s.Pattern == nil {
				if _, ok := optionalElemName(valueType); !ok {
					return fmt.Errorf(
						"%s: if let requires optional value, got '%s'",
						frontend.FormatPos(s.At),
						valueType,
					)
				}
			} else if !valueInfoOK || (valueInfo.Kind != TypeOptional && valueInfo.Kind != TypeEnum) {
				return fmt.Errorf(
					"%s: if let pattern requires optional or enum value, got '%s'",
					frontend.FormatPos(s.At),
					valueType,
				)
			} else if err := validateIfLetPattern(
				s.Pattern,
				valueType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			); err != nil {
				return err
			}
			valueResourcePath := s.ValueLocal
			valueOwnershipPath := valueResourcePath
			if path, ok := resourcePathForExpr(s.Value); ok {
				valueOwnershipPath = path
			}
			if valueResourcePath != "" {
				if err := bindResourceTreeFromExpr(
					valueResourcePath,
					valueType,
					s.Value,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				bindRegionTreeFromExpr(valueResourcePath, valueType, s.Value, valueRegion, types, state)
				if err := bindOwnedRegionSliceOwnerFromExpr(
					valueResourcePath,
					valueType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			} else if path, ok := resourcePathForExpr(s.Value); ok {
				valueResourcePath = path
			}
			scopeIDs := branchScopeInfo{thenID: regionNone, elseID: regionNone}
			if scoped, ok := state.ifLetScopes[s]; ok {
				scopeIDs = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			analysis.setLocalSecretTaint(s.ValueLocal, valueSecretTainted)
			analysis.setLocalPrivacyParameterSourcesV1(s.ValueLocal, valuePrivacySources)
			analysis.setLocalPrivacyValueV1(s.ValueLocal, valuePrivacyValue)
			beforeTaint = mergeSecretTaintMaps(beforeTaint, analysis.copySecretTaint())
			state.regionVars = copyRegionVars(before)
			restoreFlow(state, beforeFlow)
			analysis.restoreSecretTaint(beforeTaint)
			if err := withActiveScope(state, scopeIDs.thenID, func() error {
				if err := bindPatternOwnershipAliases(
					s.Pattern,
					s.Name,
					valueOwnershipPath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternBorrowedPtrAliases(
					s.Pattern,
					s.Name,
					valueOwnershipPath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternResourceLocals(
					s.Pattern,
					s.Name,
					valueResourcePath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternOwnedRegionSliceLocals(
					s.Pattern,
					s.Name,
					valueResourcePath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternRegionLocals(
					s.Pattern,
					s.Name,
					valueResourcePath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				bindPatternSecretTaintLocals(
					s.Pattern,
					s.Name,
					valueSecretTainted,
					valuePrivacySources,
					valuePrivacyValue,
					analysis,
				)
				defer state.finishSumPayloadIfLetV3(s,
					state.beginSumPayloadArmV3(s.Pattern, s.Name, valueOwnershipPath, valueType, types))
				return analysis.withSecretControlSourcesV1(
					valueSecretTainted,
					valuePrivacySources,
					valuePrivacyValue,
					func() error {
						return checkStmts(
							s.Then,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							returnType,
							borrowedParams,
							inoutParams,
							state,
							effects,
							analysis,
						)
					})
			}); err != nil {
				return err
			}
			thenVars := copyRegionVars(state.regionVars)
			thenFlow := snapshotFlow(state)
			thenTaint := analysis.copySecretTaint()
			var elseVars map[string]int
			var elseFlow flowSnapshot
			var elseTaint map[string]bool
			if len(s.Else) > 0 {
				state.regionVars = copyRegionVars(before)
				restoreFlow(state, beforeFlow)
				analysis.restoreSecretTaint(beforeTaint)
				if err := withActiveScope(state, scopeIDs.elseID, func() error {
					return analysis.withSecretControlSourcesV1(
						valueSecretTainted,
						valuePrivacySources,
						valuePrivacyValue,
						func() error {
							return checkStmts(
								s.Else,
								locals,
								globals,
								funcs,
								types,
								module,
								imports,
								returnType,
								borrowedParams,
								inoutParams,
								state,
								effects,
								analysis,
							)
						})
				}); err != nil {
					return err
				}
				elseVars = copyRegionVars(state.regionVars)
				elseFlow = snapshotFlow(state)
				elseTaint = analysis.copySecretTaint()
			} else {
				elseVars = before
				elseFlow = beforeFlow
				elseTaint = beforeTaint
			}
			mergeControlFlowWithLabels(
				state,
				analysis,
				thenVars,
				thenFlow,
				thenTaint,
				elseVars,
				elseFlow,
				elseTaint,
				"then",
				"else",
			)
			markUnknownRegions(state)
		case *frontend.WhileStmt:
			condType, _, err := checkExprWithEffects(
				s.Cond,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			if !isConditionType(condType) {
				return fmt.Errorf("%s: condition must be bool or i32/u8", frontend.FormatPos(s.At))
			}
			condSecretTainted, err := exprSecretTainted(
				s.Cond,
				condType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			condPrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Cond,
				condType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			condPrivacyValue, err := exprPrivacyStaticValueV1(
				s.Cond,
				condType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			bodyScopeID := regionNone
			if scoped, ok := state.whileScopes[s]; ok {
				bodyScopeID = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			var loopFrame loopFlowFrame
			var bodyVars map[string]int
			var bodyFlow flowSnapshot
			var bodyTaint map[string]bool
			entryFlow := canonicalFlowStateFromSnapshot(state, before, beforeFlow)
			entryFlow.SecretTaint = cloneBoolMap(beforeTaint)
			loopCurrent := analysis.loopCurrentOwnerCandidateV1
			if loopCurrent != nil && loopCurrent.While != s {
				loopCurrent = nil
			}
			joinOptions := flowJoinOptions(state)
			entryResourceID, currentPhiID, lastBodyResourceID := 0, 0, 0
			unexpectedLoopMerge := false
			if loopCurrent != nil {
				entryIdentity, exact := loopCurrentLeafIdentityV1(
					entryFlow, loopCurrent.ResourceLeaf,
				)
				if !exact || entryIdentity.Unknown ||
					!loopCurrentNoRetiredResourceStateV1(entryFlow) {
					return ownershipDiagnosticf(s.At,
						"loop-current Island entry has an unproved resource alias or state")
				}
				entryResourceID = entryIdentity.ID
				currentPhiID = state.allocateResourceID()
				joinOptions.AllocateResourceID = func(merge semanticsflow.ResourceMerge) int {
					if merge.LeftID != entryResourceID ||
						merge.RightID != lastBodyResourceID ||
						merge.Left.Unknown || merge.Right.Unknown ||
						currentPhiID == entryResourceID {
						unexpectedLoopMerge = true
						return state.allocateResourceID()
					}
					return currentPhiID
				}
			}
			converged, _, err := semanticsflow.FixedPointLoop(
				entryFlow,
				func(header semanticsflow.FlowState) (semanticsflow.FlowState, error) {
					if loopCurrent != nil {
						identity, exact := loopCurrentLeafIdentityV1(
							header, loopCurrent.ResourceLeaf,
						)
						if !exact || !loopCurrentNoRetiredResourceStateV1(header) ||
							identity.ID != entryResourceID && identity.ID != currentPhiID ||
							identity.ID == entryResourceID && identity.Unknown ||
							identity.ID == currentPhiID && !identity.Unknown {
							return semanticsflow.FlowState{}, ownershipDiagnosticf(s.At,
								"loop-current Island header has an unproved current generation")
						}
					}
					restoreCanonicalFlowState(state, header)
					analysis.restoreSecretTaint(header.SecretTaint)
					state.loopDepth++
					pushLoopFlowFrame(state)
					if err := withActiveScope(state, bodyScopeID, func() error {
						return analysis.withSecretControlSourcesV1(
							condSecretTainted,
							condPrivacySources,
							condPrivacyValue,
							func() error {
								return checkStmts(
									s.Body,
									locals,
									globals,
									funcs,
									types,
									module,
									imports,
									returnType,
									borrowedParams,
									inoutParams,
									state,
									effects,
									analysis,
								)
							})
					}); err != nil {
						popLoopFlowFrame(state)
						state.loopDepth--
						return semanticsflow.FlowState{}, err
					}
					if loopCurrent != nil {
						if !checkedLoopCurrentConstructorsV1(*loopCurrent, types) {
							popLoopFlowFrame(state)
							state.loopDepth--
							return semanticsflow.FlowState{}, ownershipDiagnosticf(s.At,
								"loop-current Island constructors lack checked type and leaf origins")
						}
					}
					loopFrame = popLoopFlowFrame(state)
					state.loopDepth--
					clearInactiveLocalFlowExits(state, loopFrame.continues)
					clearInactiveLocalFlowExits(state, loopFrame.breaks)
					bodyVars = copyRegionVars(state.regionVars)
					bodyFlow = snapshotFlow(state)
					bodyTaint = analysis.copySecretTaint()
					backEdges := []loopFlowExit{}
					if bodyFlow.reachable {
						backEdges = append(
							backEdges,
							loopFlowExit{
								label: "body",
								vars:  bodyVars,
								flow:  bodyFlow,
								taint: bodyTaint,
							},
						)
					}
					backEdges = append(backEdges, loopFrame.continues...)
					bodyExit := canonicalLoopFlowExits(state, backEdges)
					if loopCurrent != nil {
						identity, exact := loopCurrentLeafIdentityV1(
							bodyExit, loopCurrent.ResourceLeaf,
						)
						if !exact || identity.Unknown ||
							identity.ID == entryResourceID || identity.ID == currentPhiID ||
							!loopCurrentNoRetiredResourceStateV1(bodyExit) ||
							len(loopFrame.breaks) != 0 || len(loopFrame.continues) != 0 ||
							!bodyFlow.reachable {
							return semanticsflow.FlowState{}, ownershipDiagnosticf(s.At,
								"loop-current Island backedge lacks one fresh unaliased generation")
						}
						lastBodyResourceID = identity.ID
					}
					return bodyExit, nil
				},
				checkedIslandLoopOptionsV2(loopCurrent, s, entryFlow, joinOptions, locals, types, state),
			)
			if unexpectedLoopMerge {
				return ownershipDiagnosticf(s.At,
					"loop-current Island fixed point merged a foreign resource")
			}
			if err != nil {
				if errors.Is(err, semanticsflow.ErrFlowFixedPointNonConvergence) {
					return fmt.Errorf("%s: flow fixed point did not converge", frontend.FormatPos(s.At))
				}
				return err
			}
			restoreCanonicalFlowState(state, converged)
			analysis.restoreSecretTaint(converged.SecretTaint)
			exits := []loopFlowExit{{
				label: "loop",
				vars:  copyRegionVars(state.regionVars),
				flow:  snapshotFlow(state),
				taint: cloneBoolMap(converged.SecretTaint),
			}}
			exits = append(exits, loopFrame.breaks...)
			mergeLoopFlowExits(state, analysis, exits)
			markUnknownRegions(state)
		case *frontend.ForRangeStmt:
			if s.Iterable != nil {
				if !state.canonicalAggregateReleaseV1 ||
					!ownedAllocationSliceExprHasAuthority(s.Iterable, funcs, module, imports, state) {
					if err := rejectUnboundOwnedAllocationSliceRvalue(
						s.Iterable, funcs, module, imports, state,
					); err != nil {
						return err
					}
				}
				iterType, _, err := checkExprWithEffects(
					s.Iterable,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				)
				if err != nil {
					return err
				}
				elemType, err := collectionElementType(iterType, types)
				if err != nil {
					return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
				}
				if loopInfo, ok := locals[s.Name]; ok && loopInfo.TypeName != elemType {
					return fmt.Errorf(("%s: for collection element type mismatch: local '%s' is %s, " +
						"iterable yields %s"), frontend.FormatPos(s.At), s.Name, loopInfo.TypeName, elemType)
				}
			} else {
				startType, _, err := checkExprWithEffects(
					s.Start,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				)
				if err != nil {
					return err
				}
				endType, _, err := checkExprWithEffects(
					s.End,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				)
				if err != nil {
					return err
				}
				if !isInt32Like(startType) || !isInt32Like(endType) {
					return fmt.Errorf("%s: for range bounds must be i32/u8", frontend.FormatPos(s.At))
				}
			}
			bodyScopeID := regionNone
			if scoped, ok := state.forScopes[s]; ok {
				bodyScopeID = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			var loopFrame loopFlowFrame
			var bodyVars map[string]int
			var bodyFlow flowSnapshot
			var bodyTaint map[string]bool
			entryFlow := canonicalFlowStateFromSnapshot(state, before, beforeFlow)
			entryFlow.SecretTaint = cloneBoolMap(beforeTaint)
			converged, _, err := semanticsflow.FixedPointLoop(
				entryFlow,
				func(header semanticsflow.FlowState) (semanticsflow.FlowState, error) {
					restoreCanonicalFlowState(state, header)
					analysis.restoreSecretTaint(header.SecretTaint)
					state.loopDepth++
					pushLoopFlowFrame(state)
					if err := withActiveScope(state, bodyScopeID, func() error {
						return checkStmts(
							s.Body,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							returnType,
							borrowedParams,
							inoutParams,
							state,
							effects,
							analysis,
						)
					}); err != nil {
						popLoopFlowFrame(state)
						state.loopDepth--
						return semanticsflow.FlowState{}, err
					}
					loopFrame = popLoopFlowFrame(state)
					state.loopDepth--
					clearInactiveLocalFlowExits(state, loopFrame.continues)
					clearInactiveLocalFlowExits(state, loopFrame.breaks)
					bodyVars = copyRegionVars(state.regionVars)
					bodyFlow = snapshotFlow(state)
					bodyTaint = analysis.copySecretTaint()
					backEdges := []loopFlowExit{}
					if bodyFlow.reachable {
						backEdges = append(
							backEdges,
							loopFlowExit{
								label: "body",
								vars:  bodyVars,
								flow:  bodyFlow,
								taint: bodyTaint,
							},
						)
					}
					backEdges = append(backEdges, loopFrame.continues...)
					return canonicalLoopFlowExits(state, backEdges), nil
				},
				semanticsflow.LoopOptions{
					MaxIterations: 32,
					JoinOptions:   flowJoinOptions(state),
				},
			)
			if err != nil {
				if errors.Is(err, semanticsflow.ErrFlowFixedPointNonConvergence) {
					return fmt.Errorf("%s: flow fixed point did not converge", frontend.FormatPos(s.At))
				}
				return err
			}
			restoreCanonicalFlowState(state, converged)
			analysis.restoreSecretTaint(converged.SecretTaint)
			exits := []loopFlowExit{{
				label: "loop",
				vars:  copyRegionVars(state.regionVars),
				flow:  snapshotFlow(state),
				taint: cloneBoolMap(converged.SecretTaint),
			}}
			exits = append(exits, loopFrame.breaks...)
			mergeLoopFlowExits(state, analysis, exits)
			markUnknownRegions(state)
		case *frontend.MatchStmt:
			scrutType, scrutRegion, err := checkExprWithEffects(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			scrutSecretTainted, err := exprSecretTainted(
				s.Value,
				scrutType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			scrutPrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				scrutType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			scrutPrivacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				scrutType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return err
			}
			scrutInfo, scrutInfoOK := types[scrutType]
			if !isInt32Like(scrutType) {
				info, ok := types[scrutType]
				if !ok || (info.Kind != TypeEnum && info.Kind != TypeOptional) {
					return fmt.Errorf("%s: match value must be enum or i32/u8", frontend.FormatPos(s.At))
				}
			}
			scrutineeResourcePath := s.ScrutineeLocal
			scrutineeOwnershipPath := scrutineeResourcePath
			if path, ok := resourcePathForExpr(s.Value); ok {
				scrutineeOwnershipPath = path
			}
			if scrutineeResourcePath != "" {
				if err := bindResourceTreeFromExpr(
					scrutineeResourcePath,
					scrutType,
					s.Value,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				bindRegionTreeFromExpr(scrutineeResourcePath, scrutType, s.Value, scrutRegion, types, state)
				if err := bindOwnedRegionSliceOwnerFromExpr(
					scrutineeResourcePath,
					scrutType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			} else if path, ok := resourcePathForExpr(s.Value); ok {
				scrutineeResourcePath = path
			}
			seenDefault := false
			seenPatterns := map[string]frontend.Position{}
			scrutineeFunctionPayloads, err := enumPayloadFunctionValuesForMatchExpr(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				scrutType,
			)
			if err != nil {
				return err
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			analysis.setLocalSecretTaint(s.ScrutineeLocal, scrutSecretTainted)
			analysis.setLocalPrivacyParameterSourcesV1(
				s.ScrutineeLocal,
				scrutPrivacySources,
			)
			analysis.setLocalPrivacyValueV1(s.ScrutineeLocal, scrutPrivacyValue)
			beforeTaint = mergeSecretTaintMaps(beforeTaint, analysis.copySecretTaint())
			merged := copyRegionVars(before)
			mergedFlow := beforeFlow
			mergedTaint := beforeTaint
			labels := []string{"fallthrough"}
			caseScopes := state.matchCaseScopes[s]
			for i, c := range s.Cases {
				if seenDefault {
					return fmt.Errorf("%s: match default must be last", frontend.FormatPos(c.At))
				}
				if c.Default {
					seenDefault = true
				} else {
					patType := ""
					if some, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
						if !scrutInfoOK || scrutInfo.Kind != TypeOptional {
							return fmt.Errorf(
								"%s: some pattern requires optional match value",
								frontend.FormatPos(some.At),
							)
						}
						patType = optionalSomePatternType
					} else if enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr); ok {
						caseType, caseInfo, found, err := resolveEnumCasePattern(enumPat, types, module, imports)
						if err != nil {
							return err
						}
						if !found {
							return fmt.Errorf(
								"%s: unknown enum pattern '%s.%s'",
								frontend.FormatPos(enumPat.At),
								enumPat.TypeName,
								enumPat.CaseName,
							)
						}
						if err := validateEnumCasePatternPayload(enumPat, caseType, caseInfo, module); err != nil {
							return err
						}
						patType = caseType
					} else {
						var err error
						patType, _, err = checkExprWithEffects(
							c.Pattern,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
						)
						if err != nil {
							return err
						}
					}
					if scrutInfoOK &&
						scrutInfo.Kind ==
							TypeOptional &&
						patType !=
							"none" &&
						patType !=
							optionalSomePatternType {
						return fmt.Errorf(("%s: optional match supports only 'none', 'some(name)', and " +
							"'_' patterns"), frontend.FormatPos(c.At))
					}
					if !matchPatternCompatible(scrutType, patType, types) {
						return fmt.Errorf(
							"%s: match pattern type mismatch: expected '%s', got '%s'",
							frontend.FormatPos(c.At),
							scrutType,
							patType,
						)
					}
					if c.Guard == nil {
						if key := matchPatternKey(c.Pattern, patType); key != "" {
							if first, exists := seenPatterns[key]; exists {
								return fmt.Errorf(
									"%s: duplicate match pattern (first at %s)",
									frontend.FormatPos(c.At),
									frontend.FormatPos(first),
								)
							}
							seenPatterns[key] = c.At
						}
					}
				}
				state.regionVars = copyRegionVars(before)
				restoreFlow(state, beforeFlow)
				analysis.restoreSecretTaint(beforeTaint)
				caseScopeID := regionNone
				if i < len(caseScopes) {
					caseScopeID = caseScopes[i]
				}
				if err := withActiveScope(state, caseScopeID, func() error {
					if err := bindEnumPatternFunctionPayloadLocals(
						c.Pattern,
						scrutineeFunctionPayloads,
						locals,
						types,
						module,
						imports,
					); err != nil {
						return err
					}
					if err := bindPatternOwnershipAliases(
						c.Pattern,
						"",
						scrutineeOwnershipPath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					defer state.finishSumPayloadMatchV3(&s.Cases[i],
						state.beginSumPayloadArmV3(c.Pattern, "", scrutineeOwnershipPath, scrutType, types))
					if err := bindPatternBorrowedPtrAliases(
						c.Pattern,
						"",
						scrutineeOwnershipPath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if err := bindPatternResourceLocals(
						c.Pattern,
						"",
						scrutineeResourcePath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if err := bindPatternOwnedRegionSliceLocals(
						c.Pattern,
						"",
						scrutineeResourcePath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if err := bindPatternRegionLocals(
						c.Pattern,
						"",
						scrutineeResourcePath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					bindPatternSecretTaintLocals(
						c.Pattern,
						"",
						scrutSecretTainted,
						scrutPrivacySources,
						scrutPrivacyValue,
						analysis,
					)
					caseControlSecretTainted := scrutSecretTainted
					caseControlPrivacySources := clonePrivacyParameterSourceSetV1(
						scrutPrivacySources,
					)
					caseControlPrivacyValue := scrutPrivacyValue
					if c.Guard != nil {
						guardType, _, err := checkExprWithEffects(
							c.Guard,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
						)
						if err != nil {
							return err
						}
						if guardType != "bool" {
							return fmt.Errorf("%s: match guard must be Bool", frontend.FormatPos(c.Guard.Pos()))
						}
						guardSecretTainted, err := exprSecretTainted(
							c.Guard,
							guardType,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							analysis,
						)
						if err != nil {
							return err
						}
						guardPrivacySources, err := exprPrivacyParameterSourcesV1(
							c.Guard,
							guardType,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							analysis,
						)
						if err != nil {
							return err
						}
						guardPrivacyValue, err := exprPrivacyStaticValueV1(
							c.Guard,
							guardType,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							analysis,
						)
						if err != nil {
							return err
						}
						caseControlSecretTainted = caseControlSecretTainted || guardSecretTainted
						caseControlPrivacySources = mergePrivacyParameterSourceSetsV1(
							caseControlPrivacySources,
							guardPrivacySources,
						)
						caseControlPrivacyValue, err = joinPrivacyStaticValuesV1(
							caseControlPrivacyValue,
							guardPrivacyValue,
						)
						if err != nil {
							return err
						}
					}
					return analysis.withSecretControlSourcesV1(
						caseControlSecretTainted,
						caseControlPrivacySources,
						caseControlPrivacyValue,
						func() error {
							return checkStmts(
								c.Body,
								locals,
								globals,
								funcs,
								types,
								module,
								imports,
								returnType,
								borrowedParams,
								inoutParams,
								state,
								effects,
								analysis,
							)
						})
				}); err != nil {
					return err
				}
				caseVars := copyRegionVars(state.regionVars)
				caseFlow := snapshotFlow(state)
				caseTaint := analysis.copySecretTaint()
				mergeControlFlowWithLabels(
					state,
					analysis,
					merged,
					mergedFlow,
					mergedTaint,
					caseVars,
					caseFlow,
					caseTaint,
					strings.Join(labels, "/"),
					fmt.Sprintf("case %d", i+1),
				)
				merged = copyRegionVars(state.regionVars)
				mergedFlow = snapshotFlow(state)
				mergedTaint = analysis.copySecretTaint()
				labels = append(labels, fmt.Sprintf("case %d", i+1))
			}
			if seenDefault {
				state.regionVars = merged
				restoreFlow(state, mergedFlow)
				analysis.restoreSecretTaint(mergedTaint)
			} else {
				mergeControlFlowWithLabels(
					state,
					analysis,
					before,
					beforeFlow,
					beforeTaint,
					merged,
					mergedFlow,
					mergedTaint,
					"before",
					"cases",
				)
			}
			markUnknownRegions(state)
		case *frontend.UnsafeStmt:
			scopeID := regionNone
			if scoped, ok := state.unsafeScopes[s]; ok {
				scopeID = scoped
			}
			state.enterUnsafe()
			if err := withActiveScope(state, scopeID, func() error {
				return checkStmts(
					s.Body,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					returnType,
					borrowedParams,
					inoutParams,
					state,
					effects,
					analysis,
				)
			}); err != nil {
				state.exitUnsafe()
				return err
			}
			state.exitUnsafe()
		case *frontend.ExprStmt:
			if err := rejectUnboundMemoryRawRvalueV1(
				s.Expr,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := rejectUnboundOwnedAllocationSliceRvalue(
				s.Expr,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := rejectDroppedOwnedStringAggregateResultV7(
				s.Expr,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			tname, _, err := checkExprWithEffects(
				s.Expr,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return err
			}
			if _, err := exprSecretTainted(
				s.Expr,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: unsupported statement", frontend.FormatPos(s.Pos()))
		}
		if err := state.checkPendingDeferCaptures(stmt.Pos()); err != nil {
			return err
		}
		if !state.reachable {
			return nil
		}
	}
	return nil
}

// ---- checker_world_globals.go ----

func collectWorldGlobals(
	world *module.World,
	checked *CheckedProgram,
	types map[string]*TypeInfo,
	canonical bool,
) error {
	for _, file := range world.Files {
		module := file.Module
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		if len(file.Globals) == 0 {
			continue
		}

		fnNames := make(map[string]struct{}, len(file.Funcs))
		for _, fn := range file.Funcs {
			fnNames[fn.Name] = struct{}{}
		}

		globals := make(map[string]GlobalInfo, len(file.Globals))
		constValues := make(map[string]globalConstValue, len(file.Globals))
		var dataBlobs [][]byte
		for _, glob := range file.Globals {
			if glob == nil {
				continue
			}
			if _, exists := globals[glob.Name]; exists {
				return fmt.Errorf(
					"%s: duplicate global '%s'",
					frontend.FormatPos(glob.At),
					glob.Name,
				)
			}
			if _, exists := fnNames[glob.Name]; exists {
				return fmt.Errorf(
					"%s: global '%s' conflicts with function '%s'",
					frontend.FormatPos(glob.At),
					glob.Name,
					glob.Name,
				)
			}

			resolved := ""
			functionTypeValue := glob.Type.Kind == frontend.TypeRefFunction
			functionParamTypes := []string(nil)
			functionParamOwnership := []string(nil)
			functionReturnType := ""
			functionReturnOwnership := ""
			functionThrowsType := ""
			functionEffects := []string(nil)
			if glob.Type.Name != "" || glob.Type.Elem != nil || functionTypeValue {
				var err error
				if functionTypeValue {
					functionParamTypes,
						functionReturnType,
						functionEffects,
						err = functionTypeRefSignatureAndEffects(

						glob.Type,

						module,

						imports,
					)
					if err != nil {
						return err
					}
					functionParamOwnership = functionTypeRefParamOwnership(glob.Type)
					functionReturnOwnership = functionTypeRefReturnOwnership(glob.Type)
					functionThrowsType, err = functionTypeRefThrowsType(
						glob.Type,
						module,
						imports,
					)
					if err != nil {
						return err
					}
				}
				resolved, err = resolveTypeName(&glob.Type, module, imports)
				if err != nil {
					return err
				}
			}
			if resolved == "" {
				if glob.Mutable {
					return fmt.Errorf(
						"%s: global var requires an explicit type annotation",
						frontend.FormatPos(glob.At),
					)
				}
				if glob.Init == nil {
					return fmt.Errorf(
						"%s: global val requires an initializer to infer its type",
						frontend.FormatPos(glob.At),
					)
				}
				if err := validateGlobalConstExpr(glob.Init, constValues); err != nil {
					return err
				}
				inferred, ok := inferGlobalConstExprType(glob.Init, constValues)
				if !ok {
					return fmt.Errorf(
						("%s: unsupported global val initializer (type inference " +
							"supports constant numeric/bool expressions)"),
						frontend.FormatPos(glob.At),
					)
				}
				resolved = inferred
			}
			glob.Type.Name = resolved
			if !isSupportedGlobalType(
				resolved,
				types,
				canonical,
			) {
				return fmt.Errorf(
					("%s: global '%s' has unsupported type '%s' (allowed: i32, " +
						"bool, ptr, str, u8, u16, task.error)"),
					frontend.FormatPos(glob.At),
					glob.Name,
					resolved,
				)
			}
			typeInfo, err := ensureTypeInfo(resolved, types)
			if err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(glob.At), err)
			}
			if surfaceType, ok := surfaceEphemeralValueType(resolved, types); ok {
				return lifetimeDiagnosticf(
					glob.At,
					("surface value '%s' cannot be stored in global '%s'; keep " +
						"Surface Frame/Event/DrawContext values local to the active " +
						"Surface turn"),
					surfaceType,
					glob.Name,
				)
			}
			functionValue := ""
			if functionTypeValue {
				switch init := glob.Init.(type) {
				case *frontend.IdentExpr:
					if _, ok := fnNames[init.Name]; !ok {
						return unsupportedFunctionTypedGlobalSameModuleInitializerError(init.At, glob.Name)
					}
					functionValue = qualifyName(module, init.Name)
				case *frontend.FieldAccessExpr:
					resolved, targetSig, ok, err := resolveImportedFunctionGlobalInitializer(
						init,
						world,
						module,
						imports,
						types,
					)
					if err != nil {
						return err
					}
					if !ok {
						return unsupportedFunctionTypedGlobalImportedInitializerError(init.At, glob.Name)
					}
					if targetSig.Generic {
						return unsupportedGenericFunctionTypedGlobalInitializerError(
							init.At,
							callbackArgumentName(init),
							glob.Name,
						)
					}
					if err := validateFunctionTypeSymbolSignature(
						glob.Name,
						glob.Type,
						targetSig,
						module,
						imports,
						init.At,
					); err != nil {
						return err
					}
					functionValue = resolved
				case *frontend.ClosureExpr:
					if err := validateFunctionTypeLiteralBinding(
						glob.Name,
						glob.Type,
						init,
						nil,
						module,
						imports,
					); err != nil {
						return err
					}
					functionValue = qualifyName(module, init.Name)
				default:
					return unsupportedFunctionTypedGlobalInitializerSourceError(glob.At, glob.Name)
				}
			}
			stringInit := []byte(nil)
			hasStringInit := false
			if resolved == "str" {
				if glob.Init == nil {
					kind := "val"
					if glob.Mutable {
						kind = "var"
					}
					return fmt.Errorf(
						"%s: global %s '%s' initializer must be a string literal",
						frontend.FormatPos(glob.At),
						kind,
						glob.Name,
					)
				}
				lit, ok := glob.Init.(*frontend.StringLitExpr)
				if !ok {
					kind := "val"
					if glob.Mutable {
						kind = "var"
					}
					return fmt.Errorf(
						"%s: global %s '%s' initializer must be a string literal",
						frontend.FormatPos(glob.Init.Pos()),
						kind,
						glob.Name,
					)
				}
				hasStringInit = true
				stringInit = append([]byte(nil), lit.Value...)
			}

			dataIndex := len(dataBlobs)
			arrayBackings := collectGlobalArrayBackings(
				resolved,
				0,
				types,
				map[string]bool{},
			)
			globals[glob.Name] = GlobalInfo{
				DataIndex:               dataIndex,
				TypeName:                resolved,
				Mutable:                 glob.Mutable,
				Const:                   glob.Const,
				Public:                  declarationIsPublic(file, glob.Public),
				FunctionValue:           functionValue,
				FunctionTypeValue:       functionTypeValue,
				FunctionParamTypes:      functionParamTypes,
				FunctionParamOwnership:  functionParamOwnership,
				FunctionReturnType:      functionReturnType,
				FunctionReturnOwnership: functionReturnOwnership,
				FunctionThrowsType:      functionThrowsType,
				FunctionEffects:         functionEffects,
				HasStringLiteralInit:    hasStringInit,
				StringLiteralInit:       stringInit,
				ArrayBackings:           arrayBackings,
			}

			slots := typeInfo.SlotCount
			if slots <= 0 {
				slots = 1
			}
			slotData := make([][]byte, slots)
			for i := 0; i < slots; i++ {
				slotData[i] = make([]byte, 8)
			}
			buf := slotData[0]
			if glob.Mutable {
				if glob.Init != nil {
					switch resolved {
					case "i32", "u8", "u16", "c_int", "c_uint", "task.error":
						if err := validateGlobalConstExpr(glob.Init, constValues); err != nil {
							return err
						}
						v, ok := evalGlobalConstI32(glob.Init, constValues)
						if !ok {
							return fmt.Errorf(
								"%s: global var '%s' initializer must be an i32 constant expression",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
							)
						}
						if err := validateGlobalIntLikeRange(
							resolved,
							glob.Name,
							"var",
							glob.Init.Pos(),
							v,
						); err != nil {
							return err
						}
						binary.LittleEndian.PutUint64(buf, uint64(int64(v)))
					case "bool":
						if err := validateGlobalConstExpr(glob.Init, constValues); err != nil {
							return err
						}
						v, ok := evalGlobalConstBool(glob.Init, constValues)
						if !ok {
							return fmt.Errorf(
								"%s: global var '%s' initializer must be a bool constant expression",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
							)
						}
						if v {
							binary.LittleEndian.PutUint64(buf, 1)
						} else {
							binary.LittleEndian.PutUint64(buf, 0)
						}
					case "ptr":
						if err := validateGlobalConstExpr(glob.Init, constValues); err != nil {
							return err
						}
						v, ok := evalGlobalConstI32(glob.Init, constValues)
						if !ok {
							return fmt.Errorf(
								"%s: global var '%s' initializer for type ptr must be a constant 0",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
							)
						}
						if v != 0 {
							return fmt.Errorf(
								"%s: global var '%s' of type ptr only supports initializer 0",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
							)
						}
						binary.LittleEndian.PutUint64(buf, 0)
					case "str":
						binary.LittleEndian.PutUint64(slotData[0], 0)
						binary.LittleEndian.PutUint64(
							slotData[1],
							uint64(len(stringInit)),
						)
					case "fnptr":
						// Function-typed mutable globals are lazily initialized by
						// lowering because function symbol addresses are not static
						// data constants.
					default:
						if isSupportedSliceGlobalType(resolved) {
							return fmt.Errorf(
								"%s: global var '%s' initializer for type %s must be omitted",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
								resolved,
							)
						}
						if isSupportedOptionalPtrGlobalType(resolved) {
							if _, ok := glob.Init.(*frontend.NoneLitExpr); ok {
								break
							}
							return fmt.Errorf(
								"%s: global var '%s' initializer for type %s must be none",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
								resolved,
							)
						}
						if isSupportedOptionalSliceGlobalType(resolved) {
							if glob.Init == nil {
								break
							}
							if _, ok := glob.Init.(*frontend.NoneLitExpr); ok {
								break
							}
							return fmt.Errorf(
								"%s: global var '%s' initializer for type %s must be none",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
								resolved,
							)
						}
						if isSupportedOptionalAggregateGlobalType(resolved, types) {
							if _, ok := glob.Init.(*frontend.NoneLitExpr); ok {
								break
							}
							return fmt.Errorf(
								"%s: global var '%s' initializer for type %s must be none",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
								resolved,
							)
						}
						if isSupportedZeroedAggregateGlobalType(
							resolved,
							types,
							map[string]bool{},
							canonical,
						) {
							return fmt.Errorf(
								"%s: global var '%s' initializer for type %s must be omitted",
								frontend.FormatPos(glob.Init.Pos()),
								glob.Name,
								resolved,
							)
						}
						return fmt.Errorf(
							"%s: unsupported global type '%s'",
							frontend.FormatPos(glob.At),
							resolved,
						)
					}
				}
				dataBlobs = append(dataBlobs, slotData...)
				continue
			}
			if glob.Init == nil {
				switch resolved {
				case "ptr":
					binary.LittleEndian.PutUint64(buf, 0)
				case "i32", "u8", "u16", "c_int", "c_uint", "task.error":
					binary.LittleEndian.PutUint64(buf, 0)
					constValues[glob.Name] = globalConstValue{
						TypeName: resolved,
						I32:      0,
					}
				case "bool":
					binary.LittleEndian.PutUint64(buf, 0)
					constValues[glob.Name] = globalConstValue{
						TypeName: "bool",
						Bool:     false,
					}
				case "str":
					binary.LittleEndian.PutUint64(slotData[0], 0)
					binary.LittleEndian.PutUint64(slotData[1], 0)
				default:
					if isSupportedSliceGlobalType(resolved) {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					if isSupportedOptionalPtrGlobalType(resolved) {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					if isSupportedOptionalSliceGlobalType(resolved) {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					if isSupportedOptionalAggregateGlobalType(resolved, types) {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					if isSupportedZeroedAggregateGlobalType(
						resolved,
						types,
						map[string]bool{},
						canonical,
					) {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					return fmt.Errorf(
						"%s: unsupported global type '%s'",
						frontend.FormatPos(glob.At),
						resolved,
					)
				}
				dataBlobs = append(dataBlobs, slotData...)
				continue
			}
			switch resolved {
			case "fnptr":
				// Function-typed globals carry symbol metadata in GlobalInfo; data
				// slots
				// stay zeroed because this MVP only permits immutable direct symbols.
			case "ptr":
				if !isNullPtrLiteral(glob.Init) {
					return fmt.Errorf(
						"%s: global val '%s' of type ptr only supports initializer 0",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
					)
				}
				binary.LittleEndian.PutUint64(buf, 0)
			case "i32", "u8", "u16", "c_int", "c_uint", "task.error":
				if err := validateGlobalConstExpr(glob.Init, constValues); err != nil {
					return err
				}
				v, ok := evalGlobalConstI32(glob.Init, constValues)
				if !ok {
					return fmt.Errorf(
						"%s: global val '%s' initializer must be an i32 constant expression",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
					)
				}
				if err := validateGlobalIntLikeRange(
					resolved,
					glob.Name,
					"val",
					glob.Init.Pos(),
					v,
				); err != nil {
					return err
				}
				binary.LittleEndian.PutUint64(buf, uint64(int64(v)))
				constValues[glob.Name] = globalConstValue{TypeName: resolved, I32: v}
			case "bool":
				if err := validateGlobalConstExpr(glob.Init, constValues); err != nil {
					return err
				}
				v, ok := evalGlobalConstBool(glob.Init, constValues)
				if !ok {
					return fmt.Errorf(
						"%s: global val '%s' initializer must be a bool constant expression",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
					)
				}
				if v {
					binary.LittleEndian.PutUint64(buf, 1)
				} else {
					binary.LittleEndian.PutUint64(buf, 0)
				}
				constValues[glob.Name] = globalConstValue{TypeName: "bool", Bool: v}
			case "str":
				binary.LittleEndian.PutUint64(slotData[0], 0)
				binary.LittleEndian.PutUint64(slotData[1], uint64(len(stringInit)))
			default:
				if isSupportedSliceGlobalType(resolved) {
					return fmt.Errorf(
						"%s: global val '%s' initializer for type %s must be omitted",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
						resolved,
					)
				}
				if isSupportedOptionalPtrGlobalType(resolved) {
					if _, ok := glob.Init.(*frontend.NoneLitExpr); ok {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					return fmt.Errorf(
						"%s: global val '%s' initializer for type %s must be none",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
						resolved,
					)
				}
				if isSupportedOptionalSliceGlobalType(resolved) {
					if _, ok := glob.Init.(*frontend.NoneLitExpr); ok {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					return fmt.Errorf(
						"%s: global val '%s' initializer for type %s must be none",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
						resolved,
					)
				}
				if isSupportedOptionalAggregateGlobalType(resolved, types) {
					if _, ok := glob.Init.(*frontend.NoneLitExpr); ok {
						dataBlobs = append(dataBlobs, slotData...)
						continue
					}
					return fmt.Errorf(
						"%s: global val '%s' initializer for type %s must be none",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
						resolved,
					)
				}
				if isSupportedZeroedAggregateGlobalType(
					resolved,
					types,
					map[string]bool{},
					canonical,
				) {
					return fmt.Errorf(
						"%s: global val '%s' initializer for type %s must be omitted",
						frontend.FormatPos(glob.Init.Pos()),
						glob.Name,
						resolved,
					)
				}
				return fmt.Errorf(
					"%s: unsupported global type '%s'",
					frontend.FormatPos(glob.At),
					resolved,
				)
			}
			dataBlobs = append(dataBlobs, slotData...)
		}

		checked.GlobalsByModule[module] = globals
		checked.GlobalDataByModule[module] = dataBlobs
	}
	return nil
}
