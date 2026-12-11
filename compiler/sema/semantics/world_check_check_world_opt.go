package semantics

import (
	"fmt"
	"slices"
	"strings"
	"tetra_language/compiler/frontend/module"
	frontend "tetra_language/compiler/frontend/syntax"
	semanticsmodel "tetra_language/compiler/sema/semantics/model"
	ctarget "tetra_language/compiler/target"
)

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
	scopes, err := checkCapsuleDeclarations(world, activeWorld)
	if err != nil {
		return nil, err
	}
	world, renderModule, err := partitionShaders(activeWorld, opt)
	if err != nil {
		return nil, err
	}
	freestanding := opt.TargetTriple == "x86_64-freestanding" ||
		opt.TargetTriple == "i386-freestanding" || opt.TargetTriple == "aarch64-freestanding"
	for _, file := range world.Files {
		if err := opt.cancellation(); err != nil {
			return nil, err
		}
		if file.Interpolation.Line != 0 && !opt.ExplicitMemoryRuntimeV2 {
			return nil, fmt.Errorf("%s: string interpolation requires --memory-runtime-v2",
				frontend.FormatPos(file.Interpolation))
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
	installIntRange(types)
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
		RenderIR:           renderModule,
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
		if strings.HasPrefix(name, "secret.") && !strings.HasSuffix(name, "?") {
			return installSecret(name, types, buildType)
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
		if info, handled, err := installVector(name, types); handled {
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
			if opt.ExplicitMemoryRuntimeV2 && elemInfo.Kind == TypeOpaque &&
				elemInfo.SlotCount == 1 && FutureResultName(elem) != "" {
				info := makeFutureArrayType(name, elem, n)
				types[name] = info
				return info, nil
			}
			if info, ok, err := installScalarRecordArray(name, elem, n, types); ok {
				return info, err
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
			if err := bindWhere(fn, &sig, types); err != nil {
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
			if sig.ReleaseContractLocal && slices.Contains(sig.Effects, "islands") {
				sig.HasScopedIsland = StmtsContainScopedIsland(fn.Body)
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

	return checkWorldFunctionBodies(
		scopes,
		actorStateDescriptorsByMethod,
		actorStateFieldsByMethod,
		aggregateDropOwnersByFunc,
		borrowArgTemporariesByFuncV2,
		buildType,
		cOperationsByFunc,
		capsulePermissionsByModule,
		&checked,
		collectionFieldScope,
		consumeArgTemporariesByFuncV2,
		err,
		exportPrivacyOrder,
		futureWaitTypesByFunc,
		inoutOwnedSlicesByFuncV2,
		instantiatedEnumCollectionSingletonsV12,
		interfaceContracts,
		islandCollectionStoresByFuncV12,
		islandCollectionTakesByFuncV12,
		opt,
		sendTypedOwnedByFuncV2,
		stringConcatExprsByFuncV12,
		sumPayloadFactsByFuncV3,
		types,
		world,
	)
}
