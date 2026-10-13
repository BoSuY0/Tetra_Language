package semantics

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

// sendTypedOwnedClaimV2 is a checked sender claim, not a mailbox release
// descriptor. A blank path is a fresh allocation in the payload expression.
// Such an allocation must acquire a token before native admission can open.
type sendTypedOwnedClaimV2 struct {
	path     string
	typeName string
}

func validateSendTypedPayloadBoundaryV2(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	transferOwners map[string]bool,
	ownedV2 bool,
) error {
	if ownedV2 {
		return nil // checkSendTypedOwnedPayloadV2 supplied the exact claim proof.
	}
	return validateActorBoundaryPayloadExpr(
		expr, typeName, types, module, imports, state, transferOwners,
	)
}

func consumeSendTypedPayloadBoundaryV2(
	call *frontend.CallExpr,
	typeName string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	claims []sendTypedOwnedClaimV2,
	ownedV2 bool,
	analysis *functionAnalysisState,
) error {
	if ownedV2 {
		return consumeSendTypedOwnedPayloadV2(call, typeName, claims, types, state, analysis)
	}
	return consumeTypedActorTransferPayloads(
		call.Args[1], typeName, locals, types, module, imports, state,
	)
}

// checkSendTypedOwnedPayloadV2 checks the process-root successor separately
// from the predecessor's Island transfer rule. It does not consume anything:
// the caller must finish the borrowed-escape check before retiring the claims.
func checkSendTypedOwnedPayloadV2(
	call *frontend.CallExpr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) ([]sendTypedOwnedClaimV2, bool, error) {
	if state == nil || !state.explicitMemoryRuntimeV2 || call == nil || len(call.Args) != 2 {
		return nil, false, nil
	}
	owned, err := sendTypedOwnedRootLayoutV2(call.Args[1], typeName, types, state, module)
	if err != nil || !owned {
		return nil, owned, err
	}
	claims, err := sendTypedOwnedExprClaimsV2(
		call.Args[1], typeName, funcs, types, module, imports, state,
	)
	if err != nil {
		return nil, true, err
	}
	// One owner cannot occur twice in a message, including aliases in two
	// different struct fields. Resolve the whole claim set before consuming it.
	seen := make(map[string]bool)
	for _, claim := range claims {
		if claim.path == "" {
			continue
		}
		owner := canonicalOwnedAllocationSliceOwnerV1(claim.path, state)
		if seen[owner] {
			return nil, true, ownershipDiagnosticf(call.At,
				"send_typed payload duplicates owned source '%s'", owner)
		}
		seen[owner] = true
	}
	return claims, true, nil
}

// sendTypedOwnedRootLayoutV2 proves only layouts covered by the root contract.
// Owning collections retain s01's frame-boundary refusal. An Island or an
// Island-backed slice has no process-root heap claim in this successor.
func sendTypedOwnedRootLayoutV2(
	value frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
	module string,
) (bool, error) {
	if err := rejectAggregateCollectionConsumerV1(
		value, typeName, "core.send_typed/recv_typed owned payload", types, module, state,
	); err != nil {
		return true, err
	}
	var walk func(string, string, map[string]bool) (bool, error)
	walk = func(name, path string, active map[string]bool) (bool, error) {
		if name == "island" {
			return true, ownershipDiagnosticf(value.Pos(),
				"send_typed/recv_typed cannot prove process-root ownership for Island payload '%s'", path)
		}
		info := types[name]
		if info == nil || active[name] {
			return true, ownershipDiagnosticf(value.Pos(),
				"send_typed/recv_typed has no supported owned payload layout for '%s'", name)
		}
		switch info.Kind {
		case TypeSlice:
			if !ownedAllocationSliceType(name) {
				return true, ownershipDiagnosticf(value.Pos(),
					"send_typed/recv_typed has no supported owned slice release descriptor for '%s'", path)
			}
			return true, nil
		case TypeStr:
			return true, ownershipDiagnosticf(value.Pos(),
				"send_typed/recv_typed owned String payload '%s' has no approved aggregate release contract",
				path,
			)
		case TypeStruct, TypeEnum:
			active[name] = true
			defer delete(active, name)
			owned := false
			if info.Kind == TypeStruct {
				for _, field := range info.Fields {
					has, err := walk(field.TypeName, joinResourcePath(path, field.Name), active)
					if err != nil {
						return true, err
					}
					owned = owned || has
				}
			} else {
				for _, variant := range info.EnumCases {
					for index, payload := range variant.PayloadTypes {
						has, err := walk(payload,
							fmt.Sprintf("%s.%s.%d", path, variant.Name, index), active)
						if err != nil {
							return true, err
						}
						owned = owned || has
					}
				}
			}
			return owned, nil
		default:
			return false, nil
		}
	}
	owned, err := walk(typeName, displayTypeName(typeName, module), map[string]bool{})
	if err != nil || !owned {
		return owned, err
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported || len(leaves) == 0 {
		return true, ownershipDiagnosticf(value.Pos(),
			"send_typed/recv_typed has no supported process-root owned release descriptor for '%s'",
			typeName,
		)
	}
	for _, leaf := range leaves {
		if !ownedAllocationSliceType(leaf.TypeName) ||
			len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" {
			return true, ownershipDiagnosticf(value.Pos(),
				"send_typed/recv_typed owned payload requires unsupported nested release guards for '%s'",
				leaf.Path,
			)
		}
	}
	return true, nil
}

func sendTypedOwnedExprClaimsV2(
	expr frontend.Expr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) ([]sendTypedOwnedClaimV2, error) {
	info := types[typeName]
	if info == nil {
		return nil, ownershipDiagnosticf(expr.Pos(), "send_typed payload type '%s' is unknown", typeName)
	}
	if info.Kind == TypeSlice {
		if !ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state) {
			if owner := ownedRegionSliceOwnerForExpr(expr, state); owner != "" {
				return nil, ownershipDiagnosticf(expr.Pos(),
					"send_typed requires process-root payload ownership; "+
						"Island-backed source '%s' is out of scope", owner,
				)
			}
			return nil, ownershipDiagnosticf(expr.Pos(),
				"cannot send borrowed view across actor boundary; use .copy() "+
					"(send_typed requires an exact owned source claim)",
			)
		}
		path, _ := resourcePathForExpr(expr)
		return []sendTypedOwnedClaimV2{{path: path, typeName: typeName}}, nil
	}
	var claims []sendTypedOwnedClaimV2
	appendExpr := func(value frontend.Expr, name string) error {
		nested, err := sendTypedOwnedExprClaimsV2(value, name, funcs, types, module, imports, state)
		claims = append(claims, nested...)
		return err
	}
	switch info.Kind {
	case TypeStruct:
		if _, named := resourcePathForExpr(expr); named {
			for _, field := range info.Fields {
				value := &frontend.FieldAccessExpr{At: expr.Pos(), Base: expr, Field: field.Name}
				if err := appendExpr(value, field.TypeName); err != nil {
					return nil, err
				}
			}
			return claims, nil
		}
		fields := structFieldExprs(expr, info)
		if len(fields) != len(info.Fields) {
			return nil, ownershipDiagnosticf(expr.Pos(),
				"send_typed owned struct payload requires exact field source claims")
		}
		for _, field := range fields {
			if err := appendExpr(field.value, field.typeName); err != nil {
				return nil, err
			}
		}
	case TypeEnum:
		if call, ok := expr.(*frontend.CallExpr); ok {
			name, variant, found, err := resolveEnumCaseConstructorCall(call, types, module, imports)
			if err != nil {
				return nil, err
			}
			if found && name == typeName {
				for index, arg := range call.Args {
					if err := appendExpr(arg, variant.PayloadTypes[index]); err != nil {
						return nil, err
					}
				}
				return claims, nil
			}
		}
		path, named := resourcePathForExpr(expr)
		if !named {
			return nil, ownershipDiagnosticf(expr.Pos(),
				"send_typed owned enum payload requires a named owner or exact constructor source claims")
		}
		if state.ownedAllocationSlices[path] {
			return []sendTypedOwnedClaimV2{{path: path, typeName: typeName}}, nil
		}
		leaves, _ := OwnedReleaseSumLeavesV2(typeName, types)
		activeCase := ""
		for _, leaf := range leaves {
			if state.ownedAllocationSlices[joinResourcePath(path, leaf.Path)] {
				if activeCase != "" && activeCase != leaf.Case {
					return nil, ownershipDiagnosticf(expr.Pos(),
						"send_typed enum payload has no single exact active-case owner proof")
				}
				activeCase = leaf.Case
			}
		}
		if activeCase == "" {
			return nil, ownershipDiagnosticf(expr.Pos(),
				"send_typed enum payload has no exact owned source claim; "+
					"borrowed payloads cannot cross the actor boundary",
			)
		}
		for _, leaf := range leaves {
			if leaf.Case != activeCase {
				continue
			}
			leafPath := joinResourcePath(path, leaf.Path)
			if !state.ownedAllocationSlices[leafPath] {
				return nil, ownershipDiagnosticf(expr.Pos(),
					"send_typed payload field '%s' has no exact owned source claim", leafPath)
			}
			claims = append(claims, sendTypedOwnedClaimV2{path: leafPath, typeName: leaf.TypeName})
		}
	}
	return claims, nil
}

func consumeSendTypedOwnedPayloadV2(
	call *frontend.CallExpr,
	typeName string,
	claims []sendTypedOwnedClaimV2,
	types map[string]*TypeInfo,
	state *regionState,
	analysis *functionAnalysisState,
) error {
	for _, claim := range claims {
		if claim.path == "" {
			continue
		}
		owner := canonicalOwnedAllocationSliceOwnerV1(claim.path, state)
		markConsumedResourceValue(owner, claim.typeName, types, state, call.At)
		markConsumedResourceValue(claim.path, claim.typeName, types, state, call.At)
		// Retire the binding even when send returns a failure status. The
		// successor delegates failure release to the native mailbox boundary.
		delete(state.ownedAllocationSlices, claim.path)
		delete(state.ownedAllocationSlices, owner)
		clearOwnedAllocationSliceFieldsV1(claim.path, state)
	}
	if path, named := resourcePathForExpr(call.Args[1]); named {
		state.markConsumed(path, call.At)
	}
	recordSendTypedOwnedCallV2(analysis, call, typeName, "send_typed owned payload", claims)
	return state.checkPendingDeferCaptures(call.At)
}

func checkSendTypedOwnedReceiveV2(
	call *frontend.CallExpr,
	typeName string,
	types map[string]*TypeInfo,
	module string,
	state *regionState,
	analysis *functionAnalysisState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return nil
	}
	owned, err := sendTypedOwnedRootLayoutV2(call, typeName, types, state, module)
	if err != nil {
		return err
	}
	if owned {
		recordSendTypedOwnedCallV2(analysis, call, typeName, "recv_typed owned birth", nil)
	}
	return nil
}

// bindSendTypedOwnedReceiveV2 records one runtime-selected enum root authority.
// It does not claim that every variant is live. Match/drop rules must continue
// to use the enum discriminant and their existing owned-root checks.
func bindSendTypedOwnedReceiveV2(
	target string,
	typeName string,
	expr frontend.Expr,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call.Name != "core.recv_typed" ||
		len(call.TypeArgs) != 1 || call.TypeArgs[0].Name != typeName {
		return false
	}
	leaves, supported := OwnedReleaseSumLeavesV2(typeName, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	state.ownedAllocationSlices[target] = true
	return true
}

func recordSendTypedOwnedCallV2(analysis *functionAnalysisState, call *frontend.CallExpr,
	typeName, kind string, claims []sendTypedOwnedClaimV2,
) {
	if analysis == nil {
		return
	}
	if analysis.sendTypedOwnedCallsV2 == nil {
		analysis.sendTypedOwnedCallsV2 = make(model.SendTypedOwnedCallsV2)
	}
	fact := model.SendTypedOwnedV2{Kind: kind, TypeName: typeName}
	if len(call.Args) == 2 {
		fact.PayloadOwner, _ = resourcePathForExpr(call.Args[1])
		if fact.PayloadOwner == "" {
			fact.PayloadOwner = fmt.Sprintf("$send_typed_v2_%d_%d", call.At.Line, call.At.Col)
			fact.Temporary = true
		}
	}
	for _, claim := range claims {
		fact.Claims = append(fact.Claims, model.SendTypedOwnedClaimV2{
			Path: claim.path, TypeName: claim.typeName,
		})
	}
	analysis.sendTypedOwnedCallsV2[call] = fact
}

func materializeSendTypedOwnedLocalsV2(facts model.SendTypedOwnedCallsV2,
	locals map[string]LocalInfo, next *int, types map[string]*TypeInfo,
) {
	var names []string
	byName := map[string]string{}
	for _, fact := range facts {
		if fact.Temporary {
			names = append(names, fact.PayloadOwner)
			byName[fact.PayloadOwner] = fact.TypeName
		}
	}
	sort.Strings(names)
	for _, name := range names {
		info := types[byName[name]]
		if info == nil {
			continue // Descriptor validation refuses an unknown type.
		}
		locals[name] = LocalInfo{Base: *next, SlotCount: info.SlotCount, TypeName: byName[name]}
		*next += info.SlotCount
	}
}

func bindSendTypedOwnedDescriptorsV2(checked *CheckedProgram,
	roots map[string]*releasecontract.ReleaseDescriptorRefV1,
) error {
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		for call, fact := range fn.SendTypedOwnedV2 {
			ref := roots[fact.TypeName]
			if !fn.ExplicitMemoryRuntimeV2 || ref == nil ||
				ref.Kind != releasecontract.DescriptorRefConcrete || ref.DescriptorID == "" {
				return ownershipDiagnosticf(call.At, "typed mailbox owner lacks an exact release descriptor")
			}
			fact.DescriptorID = ref.DescriptorID
			fn.SendTypedOwnedV2[call] = fact
		}
	}
	return nil
}

// This is only the scanner's materialization boundary. Checked facts, PLIR
// bindings and native admission have independent ownership obligations.
func (s *releaseDataflowBoundaryV1) sendTypedOwnedDataflowV2(call *frontend.CallExpr) (bool, bool) {
	if call.Name != "core.send_typed" {
		return false, false
	}
	if !s.explicitDeferredReleaseV2 || len(call.Args) != 2 {
		return true, false
	}
	path, named := resourcePathForExpr(call.Args[1])
	typeName := s.pathTypeV1(path, s.localTypes)
	if !named {
		constructor, direct := call.Args[1].(*frontend.CallExpr)
		if !direct {
			return true, false
		}
		var found bool
		var err error
		typeName, _, found, err = resolveEnumCaseConstructorCall(
			constructor, s.types, s.module, s.imports,
		)
		if err != nil || !found {
			return true, false
		}
	}
	info := s.types[typeName]
	if info == nil || info.Kind != TypeEnum {
		return true, false
	}
	if typeContainsOwnedAllocationSlice(typeName, s.types, nil) {
		leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, s.types)
		if !supported || len(leaves) == 0 {
			return true, false
		}
		for _, leaf := range leaves {
			if !ownedAllocationSliceType(leaf.TypeName) ||
				len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" {
				return true, false
			}
		}
	}
	return true, s.expression(call.Args[0]) && s.expression(call.Args[1])
}

func (s *releaseDataflowBoundaryV1) recvTypedOwnedStatementV2(
	statement frontend.Stmt,
) (bool, bool) {
	let, named := statement.(*frontend.LetStmt)
	if !named || !s.explicitDeferredReleaseV2 {
		return false, false
	}
	call, direct := let.Value.(*frontend.CallExpr)
	if !direct || call.Name != "core.recv_typed" || len(call.TypeArgs) != 1 {
		return false, false
	}
	name, err := resolveTypeName(&call.TypeArgs[0], s.module, s.imports)
	if err != nil {
		return true, false
	}
	info := s.types[name]
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, s.types)
	if info == nil || info.Kind != TypeEnum || info.SlotCount < 2 || info.SlotCount > 9 ||
		!supported || len(leaves) == 0 {
		return false, false // Scalar/default receives keep the predecessor boundary.
	}
	for _, leaf := range leaves {
		if !ownedAllocationSliceType(leaf.TypeName) ||
			len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" {
			return true, false
		}
	}
	s.locals[let.Name] = true
	s.localTypes[let.Name] = name
	s.owners[let.Name] = true
	return true, true // PLIR retains the full runtime-selected discriminant guard.
}

// validateSendTypedOwnedAdmissionV2 admits only the layouts covered by the
// native process-root protocol. Run it after body checking so sender ownership
// errors keep their exact source diagnostic. Receive requires direct named
// storage; an owner-free variant needs a separate materialization proof.
func validateSendTypedOwnedAdmissionV2(
	fn *frontend.FuncDecl, analysis *functionAnalysisState,
) error {
	if analysis == nil || len(analysis.sendTypedOwnedCallsV2) == 0 {
		return nil
	}
	calls := make([]*frontend.CallExpr, 0, len(analysis.sendTypedOwnedCallsV2))
	for call := range analysis.sendTypedOwnedCallsV2 {
		calls = append(calls, call)
	}
	sort.Slice(calls, func(i, j int) bool {
		if calls[i].At.Line != calls[j].At.Line {
			return calls[i].At.Line < calls[j].At.Line
		}
		return calls[i].At.Col < calls[j].At.Col
	})
	boundReceives := map[*frontend.CallExpr]string{}
	var walk func([]frontend.Stmt)
	walk = func(statements []frontend.Stmt) {
		for _, statement := range statements {
			switch node := statement.(type) {
			case *frontend.LetStmt:
				if call, ok := node.Value.(*frontend.CallExpr); ok && node.Name != "" && node.Name != "_" {
					boundReceives[call] = node.Name
				}
			case *frontend.IfStmt:
				walk(node.Then)
				walk(node.Else)
			case *frontend.IfLetStmt:
				walk(node.Then)
				walk(node.Else)
			case *frontend.WhileStmt:
				walk(node.Body)
			case *frontend.ForRangeStmt:
				walk(node.Body)
			case *frontend.MatchStmt:
				for _, arm := range node.Cases {
					walk(arm.Body)
				}
			case *frontend.UnsafeStmt:
				walk(node.Body)
			case *frontend.IslandStmt:
				walk(node.Body)
			}
		}
	}
	walk(fn.Body)
	for _, call := range calls {
		fact := analysis.sendTypedOwnedCallsV2[call]
		switch fact.Kind {
		case "send_typed owned payload":
			if len(fact.Claims) == 0 {
				return ownershipDiagnosticf(call.At,
					"send_typed owner-free variant has no verified terminal owner materialization")
			}
		case "recv_typed owned birth":
			fact.PayloadOwner = boundReceives[call]
			if fact.PayloadOwner == "" {
				return ownershipDiagnosticf(call.At,
					"recv_typed owned birth requires a direct named let binding")
			}
			analysis.sendTypedOwnedCallsV2[call] = fact
		default:
			return ownershipDiagnosticf(call.At, "typed mailbox has no checked process-root ownership proof")
		}
	}
	return nil
}
