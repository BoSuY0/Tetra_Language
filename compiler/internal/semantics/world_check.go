package semantics

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
	ctarget "tetra_language/compiler/target"
)

func Check(prog *frontend.Program) (*CheckedProgram, error) {
	if prog == nil {
		return nil, fmt.Errorf("no program provided")
	}
	file := &frontend.FileAST{
		Module:       "",
		Capsules:     prog.Capsules,
		Enums:        prog.Enums,
		Structs:      prog.Structs,
		States:       prog.States,
		Views:        prog.Views,
		Actors:       prog.Actors,
		Protocols:    prog.Protocols,
		TypeAliases:  prog.TypeAliases,
		TargetGuards: prog.TargetGuards,
		Extensions:   prog.Extensions,
		Impls:        prog.Impls,
		Funcs:        prog.Funcs,
		Tests:        prog.Tests,
	}
	world := &module.World{
		EntryModule: "",
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{"": file},
	}
	return CheckWorldOpt(world, CheckOptions{RequireMain: true})
}

type CheckOptions struct {
	Context                     context.Context `json:"-"`
	RequireMain                 bool
	EnableILP32NativeScalars    bool
	TargetTriple                string
	CanonicalAggregateReleaseV1 bool
	StackfulAwait               bool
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
	if err := opt.cancellation(); err != nil {
		return nil, err
	}
	if world == nil || len(world.Files) == 0 {
		return nil, fmt.Errorf("no functions found")
	}
	activeWorld, err := selectTargetDeclarations(world, opt)
	if err != nil {
		return nil, err
	}
	world = activeWorld
	freestanding := opt.TargetTriple == "x86_64-freestanding" ||
		opt.TargetTriple == "i386-freestanding" || opt.TargetTriple == "aarch64-freestanding"
	for _, file := range world.Files {
		if err := opt.cancellation(); err != nil {
			return nil, err
		}
		if len(file.GlobalAssembly) != 0 && !freestanding {
			return nil, fmt.Errorf("%s: global_asm requires a freestanding x86 target", file.Path)
		}
		if err := checkDriverDeclarations(file, opt.TargetTriple, freestanding); err != nil {
			return nil, err
		}
	}
	if err := prepareTypeAliases(world); err != nil {
		return nil, err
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
	protocols := map[string]protocolContext{
		dropProtocolName: {public: true, decl: builtinDropProtocol()},
	}
	actors := make([]actorContext, 0)
	actorStateFieldsByMethod := make(map[string]map[string]ActorStateField)
	// Whole aggregate drops resolved while checking a body, keyed by function.
	// The assembly loop below hands them to the checked function so lowering
	// can close every allocation the aggregate still owns.
	aggregateDropOwnersByFunc := make(map[string]map[*frontend.DropStmt][]string)
	futureWaitTypesByFunc := make(map[string]map[*frontend.AwaitExpr]string)
	cOperationsByFunc := make(map[string]map[*frontend.CallExpr]COperation)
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

	for name, proto := range protocols {
		installDynamicProtocol(name, proto.module, proto.public, types)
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
		if info, ok := installCFunctionType(name, types); ok {
			return info, nil
		}
		if info, handled, err := installTuple(name, types, buildType); handled {
			return info, err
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
		explicitFields := false
		for _, field := range ctx.decl.Fields {
			explicitFields = explicitFields || field.Public
		}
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
				Private:                 explicitFields && !field.Public,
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
			reqTypeParams["Self"] = struct{}{}
			for _, assoc := range ctx.decl.AssociatedTypes {
				reqTypeParams["Self."+assoc.Name] = struct{}{}
			}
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

	if err := addImportedGlobalAliases(world, &checked); err != nil {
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
					false,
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
			if fn.Extern != "" {
				if err := validateExternSignature(fn, paramTypes, retName, types); err != nil {
					return nil, err
				}
				if !slices.Contains(effects, "link") {
					effects = append(effects, "link")
				}
			}
			if err := validateExportedOpaqueABISignature(
				module,
				fn,
				paramTypeByName,
				retName,
				types,
				ctarget.HasNativeCABI(opt.TargetTriple),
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
			for i := range fn.Params {
				paramOwnership[i] = fn.Params[i].Ownership
			}
			sig, err := buildDeclaredFuncSig(fullName, funcSigSpec{
				Extern:                       fn.Extern,
				Variadic:                     fn.Variadic,
				ExportSymbol:                 fn.ExportName,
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
			bindings, err := protocolImplSubstitution(proto.decl, impl, typeName, module, imports)
			if err != nil {
				return nil, err
			}
			for _, name := range bindings {
				if _, err := buildType(name); err != nil {
					return nil, fmt.Errorf("associated type in impl '%s: %s': %w", typeName, protoName, err)
				}
			}
			for _, req := range proto.decl.Requirements {
				req = specializeProtocolRequirement(req, bindings)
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
			if protoName == dropProtocolName {
				dropMethod := typeName + ".drop"
				sig := checked.FuncSigs[dropMethod]
				if len(sig.Effects) != 0 || sig.ReturnOwnership != "" {
					return nil, fmt.Errorf("%s: Drop must have no effects", frontend.FormatPos(impl.At))
				}
				typeInfo.DropMethod = dropMethod
			}
			dynamic := types[dynamicTypePrefix+protoName].Dynamic
			dynamic.Implementations = append(dynamic.Implementations, typeName)
		}
	}
	for name, proto := range protocols {
		if err := bindDynamicMethods(
			types[dynamicTypePrefix+name], proto.decl, proto.imports, checked.FuncSigs, types, buildType,
		); err != nil {
			return nil, err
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
			if err := opt.cancellation(); err != nil {
				return nil, err
			}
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
					if fn.SurfaceTextIntrinsic != "" || fn.Extern != "" {
						continue
					}
					if len(fn.Body) == 0 {
						return nil, fmt.Errorf("function '%s' must have a body", fullName)
					}

					locals := make(map[string]LocalInfo)
					scopeInfo := newScopeInfo()
					scopeInfo.returnType = checked.FuncSigs[fullName].ReturnType
					scopeInfo.throwType = checked.FuncSigs[fullName].ThrowsType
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
					managedResult, managedResultRoot := managedBackingConstructorCandidate(
						fn, sig, checked.FuncSigs, types, locals, module, imports,
						state.explicitMemoryRuntimeV2,
					)
					if err := validateAggregateCollectionBoundaryV1(
						fn,
						sig,
						types,
						module,
						state,
						fullName == collectionFieldCandidate || managedResultRoot != "",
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
					if len(state.futureWaitTypes) != 0 {
						futureWaitTypesByFunc[fullName] = state.futureWaitTypes
					}
					stringConcatExprsByFuncV12[fullName] = state.stringConcatExprsV12
					islandCollectionStoresByFuncV12[fullName] = state.islandCollectionStoresV12
					islandCollectionTakesByFuncV12[fullName] = state.islandCollectionTakesV12
					sumPayloadFactsByFuncV3[fullName] = state.sumPayloadMovesV3
					consumeArgTemporariesByFuncV2[fullName] = state.consumeArgTemporariesV2
					sendTypedOwnedByFuncV2[fullName] = analysis.sendTypedOwnedCallsV2
					cOperationsByFunc[fullName] = analysis.cOperations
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
					directoryFrame := state.managedBackingDirectory != ""
					canonicalDataflow := managedResultRoot != "" || directoryFrame ||
						opt.CanonicalAggregateReleaseV1 && functionCanUseReleaseDataflowV1(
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
					unsupported := sig.ReleaseLifecycleUnsupported
					if unsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 &&
						canonicalDataflow || unsupported == ReleaseLifecycleUnsupportedControlFlowV1 &&
						directoryFrame {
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
						managedResultRoot == "" && !directoryFrame &&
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
					if !directoryFrame && functionNeedsControlFlowReleaseQuarantine(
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
					if managedResultRoot != "" {
						for _, field := range managedResult {
							path := joinResourcePath(managedResultRoot, field.Name)
							if !state.aggregateCollectionBirthPathsV1[path] ||
								sig.ReleaseLifecycleUnsupported != "" {
								return nil, ownershipDiagnosticf(fn.ReturnType.At,
									"constructor has no checked backing result at '%s'", path)
							}
						}
						release, err := deriveBackingCarrierRelease(sig.ReturnType, managedResult...)
						if err != nil {
							return nil, err
						}
						sig.ReturnReleaseDescriptor = release.Root
						checked.FuncSigs[fullName] = sig
						if err := mergeSemanticReleaseDescriptors(
							&checked, release.Pool.Descriptors,
						); err != nil {
							return nil, err
						}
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
					if state.managedBackingInoutPath != "" {
						err := bindManagedBackingIdentity(
							&checked, &sig, fn, inoutOwnedSlicesByFuncV2[fullName],
							state.managedBackingDirectory,
						)
						if err != nil {
							return nil, err
						}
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
			if interfaceModule || fn.Extern != "" {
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
				if checked.FuncSigs[fullName].Async && !runtimeabi.HasNativeActorAsync(opt.TargetTriple) {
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
			scopeInfo.returnType = checked.FuncSigs[fullName].ReturnType
			scopeInfo.throwType = checked.FuncSigs[fullName].ThrowsType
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
				COperations:                 cOperationsByFunc[fullName],
				ActorStateDescriptor: cloneActorStateDescriptorV1(
					actorStateDescriptorsByMethod[fullName],
				),
				AggregateDropOwners: aggregateDropOwnersByFunc[fullName],
				FutureWaitTypes:     futureWaitTypesByFunc[fullName],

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
	if err := validateAsyncOwnedSuspensionBoundaryV2(&checked, opt.StackfulAwait); err != nil {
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

func (opt CheckOptions) cancellation() error {
	if opt.Context != nil {
		return opt.Context.Err()
	}
	return nil
}
