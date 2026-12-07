package semantics

import "tetra_language/compiler/internal/frontend"

// BareInoutOwnerType admits raw byte storage and flat heap-owned records.
// Layouts with guarded, nested or Island release state need a different proof.
func BareInoutOwnerType(name string, types map[string]*TypeInfo) bool {
	_, managed := CollectionRecordWidth(name, types)
	return name == "[]u8" || managed
}

// Admit a straight-line bare-slice replacement only when every RHS is a
// checked fresh non-throwing producer. Throwing writeback needs a transaction.
func checkInoutOwnedSliceReassignV2(fn *frontend.FuncDecl, sig FuncSig,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, explicit bool,
) (map[int]bool, error) {
	if !explicit {
		return nil, nil
	}
	var facts map[int]bool
	for index, param := range fn.Params {
		if param.Ownership != "inout" || index >= len(sig.ParamTypes) {
			continue
		}
		typeName := sig.ParamTypes[index]
		_, managed := CollectionRecordWidth(typeName, types)
		if (!ownedAllocationSliceType(typeName) && !managed) ||
			!inoutSliceWrittenV2(fn.Body, param.Name) {
			continue
		}
		refuse := func(reason string) (map[int]bool, error) {
			return nil, ownershipDiagnosticf(param.At,
				"owned slice inout reassignment to '%s' %s", param.Name, reason)
		}
		if sig.ThrowsType != "" {
			return refuse("requires success-only value/token writeback; " +
				"throwing transaction proof is unavailable")
		}
		if !BareInoutOwnerType(typeName, types) || sig.Async || sig.Generic ||
			!sig.ReleaseContractLocal || sig.ReturnOwnership == "borrow" ||
			semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) ||
			typeMayContainRegion(sig.ReturnType, types) || typeMayContainPtr(sig.ReturnType, types) {
			if !managed {
				return refuse("requires a synchronous local []u8 scalar-result frame")
			}
			return refuse("requires a synchronous local managed backing with a scalar result")
		}
		for other, ownership := range sig.ParamOwnership {
			if ownership == "consume" || other != index && ownership == "inout" {
				return refuse("requires one inout owner and no consumed parameters")
			}
			if other != index && (typeMayContainRegion(sig.ParamTypes[other], types) ||
				typeMayContainPtr(sig.ParamTypes[other], types) ||
				semanticTypeNeedsReleaseLifecycleV1(sig.ParamTypes[other], types)) {
				return refuse("requires scalar sibling parameters without borrowed owner aliases")
			}
		}
		if len(fn.Body) < 2 {
			return refuse("requires a straight-line fresh replacement followed by return")
		}
		for position, stmt := range fn.Body {
			if position == len(fn.Body)-1 {
				ret, terminal := stmt.(*frontend.ReturnStmt)
				if !terminal || !OwnedSliceBranchPlainReadV2(ret.Value) {
					return refuse("requires a read-only scalar return after replacement")
				}
				continue
			}
			assign, assignment := stmt.(*frontend.AssignStmt)
			if !assignment {
				return refuse("requires a straight-line fresh replacement followed by return")
			}
			target, direct := assign.Target.(*frontend.IdentExpr)
			if !direct || target.Name != param.Name || assign.CompoundValue != nil {
				return refuse("requires a checked direct fresh slice producer for every replacement")
			}
			fresh := false
			if managed {
				fresh = managedInoutProducer(assign.Value, param.Name, typeName, funcs,
					types, module, imports)
			} else {
				fresh = borrowArgProducerV2(assign.Value, typeName, funcs, types, module, imports)
			}
			if !fresh {
				return refuse("requires a checked direct fresh slice producer for every replacement")
			}
		}
		if facts == nil {
			facts = map[int]bool{}
		}
		facts[index] = true
	}
	return facts, nil
}

// Retain the exact managed writeback for PLIR. The generic aggregate scan
// cannot distinguish moving records into fresh storage from aliasing a backing.
func managedBackingReplacementProof(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	if fn == nil || fn.Closure {
		return false
	}
	if sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 {
		sig.ReleaseLifecycleUnsupported = ""
	}
	if !managedBackingScalarFrame(sig) {
		return false
	}
	index, movable, single := managedBackingParameters(sig, types)
	if !single || movable >= 0 {
		return false
	}
	if _, managed := CollectionRecordWidth(sig.ParamTypes[index], types); !managed {
		return false
	}
	facts, err := checkInoutOwnedSliceReassignV2(fn, sig, funcs, types, module, imports, true)
	return err == nil && facts[index]
}

// The producer may move records from the incoming backing. It cannot replace
// that backing or leak it as the result. The assignment retires it after the call.
func managedInoutProducer(expr frontend.Expr, owner, typeName string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string,
) bool {
	return managedBackingProducer(expr, owner, typeName, false, funcs, types, module, imports)
}

func managedBackingProducer(expr frontend.Expr, owner, typeName string, borrowBacking bool,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string,
) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || !sig.ReleaseContractLocal || sig.Extern != "" ||
		sig.Async || sig.Generic || sig.ThrowsType != "" || sig.TouchesMutableGlobals ||
		sig.ReleaseLifecycleUnsupported != "" || sig.ReturnType != typeName ||
		sig.ReturnOwnership == "borrow" || sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnRegionParam != SummaryParamNone || sig.ReturnResourceParam != SummaryParamNone ||
		len(call.Args) != len(sig.ParamTypes) {
		return false
	}
	for _, index := range sig.ReturnRegionSummary {
		if index != SummaryParamNone {
			return false
		}
	}
	summaries := []ReturnResourceSummary{sig.ReturnOwnerSummary, sig.ReturnResourceSummary}
	for _, summary := range summaries {
		for _, sources := range summary {
			for _, source := range sources {
				if source.ParamIndex != SummaryParamNone {
					return false
				}
			}
		}
	}
	seenOwner := false
	for index, typ := range sig.ParamTypes {
		switch semanticStringAt(sig.ParamOwnership, index) {
		case "consume":
			return false
		case "inout":
			leaves := sig.InoutSliceOwnerSummary[index]
			if !managedRingPathIs(call.Args[index], owner) || seenOwner ||
				typ != typeName || len(leaves) != 1 ||
				len(leaves[""]) != 1 || leaves[""][0] != (ResourceProvenance{ParamIndex: index}) {
				return false
			}
			seenOwner = true
			continue
		case "borrow":
			if borrowBacking && !seenOwner && typ == typeName &&
				managedRingPathIs(call.Args[index], owner) {
				seenOwner = true
				continue
			}
		}
		if typeMayContainRegion(typ, types) || typeMayContainPtr(typ, types) ||
			semanticTypeNeedsReleaseLifecycleV1(typ, types) {
			return false
		}
	}
	return true
}

func inoutSliceWrittenV2(body []frontend.Stmt, name string) bool {
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.AssignStmt:
			if target, direct := value.Target.(*frontend.IdentExpr); direct && target.Name == name {
				return true
			}
		case *frontend.IfStmt:
			if inoutSliceWrittenV2(value.Then, name) || inoutSliceWrittenV2(value.Else, name) {
				return true
			}
		case *frontend.IfLetStmt:
			if inoutSliceWrittenV2(value.Then, name) || inoutSliceWrittenV2(value.Else, name) {
				return true
			}
		case *frontend.WhileStmt:
			if inoutSliceWrittenV2(value.Body, name) {
				return true
			}
		case *frontend.ForRangeStmt:
			if inoutSliceWrittenV2(value.Body, name) {
				return true
			}
		case *frontend.MatchStmt:
			for _, arm := range value.Cases {
				if inoutSliceWrittenV2(arm.Body, name) {
					return true
				}
			}
		case *frontend.UnsafeStmt:
			if inoutSliceWrittenV2(value.Body, name) {
				return true
			}
		}
	}
	return false
}

func InoutBareOwnedSliceReleaseV2(program *CheckedProgram, name string, index int) bool {
	for i := range program.Funcs {
		fn := &program.Funcs[i]
		if fn.Name == name {
			sig := program.FuncSigs[name]
			return fn.ExplicitMemoryRuntimeV2 && fn.InoutOwnedSlicesV2[index] &&
				BareInoutOwnerType(semanticStringAt(sig.ParamTypes, index), program.Types) &&
				InoutOwnedReleaseWritebackV1(sig, index)
		}
	}
	return false
}

// Locals are predeclared for type checking. An immutable binding in this
// block cannot hold an alias before its initializer runs.
func collectFutureBackingLocals(
	body []frontend.Stmt, locals map[string]LocalInfo, types map[string]*TypeInfo,
) map[string]*frontend.LetStmt {
	var future map[string]*frontend.LetStmt
	for _, stmt := range body {
		bind, direct := stmt.(*frontend.LetStmt)
		if !direct || bind.Mutable {
			continue
		}
		local := locals[bind.Name]
		if local.ActorField || !typeMayContainRegion(local.TypeName, types) {
			continue
		}
		if future == nil {
			future = make(map[string]*frontend.LetStmt)
		}
		future[bind.Name] = bind
	}
	return future
}

func rejectBareOwnedSliceInoutArgumentV2(arg frontend.Expr, index int, sig FuncSig,
	locals map[string]LocalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 ||
		!InoutOwnedReleaseWritebackV1(sig, index) {
		return nil
	}
	typeName := semanticStringAt(sig.ParamTypes, index)
	field, carrier := ManagedBackingInoutField(sig, index, types)
	_, managed := CollectionRecordWidth(typeName, types)
	var root, owner string
	var proved bool
	if managed || carrier {
		root, owner, proved = managedBackingArgumentPath(
			arg, typeName, field, carrier, locals, types, state,
		)
	} else if typeName == "[]u8" {
		root = exprNameForInoutV2(arg)
		local, found := locals[root]
		proved = root != "" && found && !local.ActorField &&
			ownedAllocationSliceExprHasAuthority(arg, funcs, module, imports, state)
		owner = root
	} else {
		return nil
	}
	if err := requireDisjointSliceOwnerV2(arg, root, owner, proved, managed || carrier,
		locals, types, state); err != nil {
		return err
	}
	if carrier && sig.ManagedBackingDirectory != "" {
		directory := joinResourcePath(root, sig.ManagedBackingDirectory)
		return requireDisjointSliceOwnerV2(arg, root, directory, proved, true, locals, types, state)
	}
	return nil
}

func requireDisjointSliceOwnerV2(arg frontend.Expr, root, owner string, proved, managed bool,
	locals map[string]LocalInfo, types map[string]*TypeInfo, state *regionState,
) error {
	if !proved {
		return ownershipDiagnosticf(arg.Pos(),
			"owned slice inout writeback requires a named local owner; "+
				"borrowed and global storage remain unsupported")
	}
	owner = canonicalOwnedAllocationSliceOwnerV1(owner, state)
	for name, info := range locals {
		if name == root {
			continue
		}
		if managed {
			if !state.localNameActive(name) || state.futureBackingLocals[name] != nil {
				continue
			}
			// A consumed name cannot keep a readable view. A live owned sibling
			// must have its own checked claim and a different canonical owner.
			_, consumed := state.consumedVars[name]
			if consumed || state.ownedAllocationSlices[name] &&
				canonicalOwnedAllocationSliceOwnerV1(name, state) != owner &&
				(ownedAllocationSliceType(info.TypeName) || BareInoutOwnerType(info.TypeName, types) ||
					info.TypeName == "str") {
				continue
			}
			if !info.ActorField {
				if disjointIncomingBacking(name, info.TypeName, owner, types, state) ||
					disjointBackingBorrowParameter(name, info.TypeName, owner, types, state) ||
					disjointManagedRecord(name, info.TypeName, owner, types, state) ||
					disjointManagedOptional(name, info.TypeName, owner, types, state) {
					continue
				}
				fields := ManagedBackingFields(info.TypeName, types)
				disjoint := len(fields) != 0
				for _, field := range fields {
					path := joinResourcePath(name, field.Name)
					disjoint = disjoint && state.aggregateCollectionBirthPathsV1[path] &&
						canonicalOwnedAllocationSliceOwnerV1(path, state) == path &&
						!state.resourcePathsAlias(path, owner)
				}
				if disjoint {
					continue
				}
			}
		} else if ownedAllocationSliceType(info.TypeName) && state.ownedAllocationSlices[name] {
			continue
		}
		if typeMayContainRegion(info.TypeName, types) || typeMayContainPtr(info.TypeName, types) ||
			typeContainsOwnedAllocationSlice(info.TypeName, types, nil) {
			return ownershipDiagnosticf(arg.Pos(),
				("owned slice inout writeback requires a caller frame without borrowed or " +
					"unproven memory aliases; local '%s' has no disjoint-owner proof"), name)
		}
	}
	return nil
}

// The caller lends the backing exclusively. An unchanged borrowed parameter
// can remain in scope during the checked edit.
func disjointBackingBorrowParameter(
	name, typeName, owner string, types map[string]*TypeInfo, state *regionState,
) bool {
	if !state.managedBackingScopedRead ||
		(state.managedBackingInoutPath != owner && state.managedBackingDirectory != owner) ||
		typeMayContainPtr(typeName, types) || typeContainsResourceHandle(typeName, types) {
		return false
	}
	leaves := ownedRegionSliceLeafPaths(typeName, types, "", map[string]bool{})
	for _, leaf := range leaves {
		path := joinResourcePath(name, leaf)
		source, found := state.ownedRegionSliceOwner(path)
		index, member, incoming := state.ownedRegionSliceOwnerParamSource(source)
		if !found || !incoming || member != leaf || index >= len(state.paramNames) ||
			state.paramNames[index] != name || state.paramOwnership[index] != "borrow" ||
			state.resourcePathsAlias(path, owner) {
			return false
		}
	}
	return len(leaves) != 0
}

// Moving records between backings leaves each backing's claim where it was.
// A named owned backing can be edited while an unchanged incoming slice is
// still in scope. This does not exempt a view of either backing.
func disjointIncomingBacking(
	name, typeName, owner string, types map[string]*TypeInfo, state *regionState,
) bool {
	if !state.ownedAllocationSlices[owner] || state.resourcePathsAlias(name, owner) {
		return false
	}
	if _, managed := CollectionRecordWidth(typeName, types); !managed {
		return false
	}
	source, found := state.ownedRegionSliceOwner(name)
	index, path, incoming := state.ownedRegionSliceOwnerParamSource(source)
	return found && incoming && path == "" && index < len(state.paramNames) &&
		state.paramNames[index] == name && state.paramOwnership[index] == "inout"
}

// An owned optional of a flat heap record contains no borrowed leaf. Its
// present arm must be independent of the backing before we can lend it again.
func disjointManagedOptional(
	root, typeName, owner string, types map[string]*TypeInfo, state *regionState,
) bool {
	info := types[typeName]
	if info == nil || info.Kind != TypeOptional || !state.ownedAllocationSlices[root] ||
		state.resourcePathsAlias(root, owner) ||
		canonicalOwnedAllocationSliceOwnerV1(root, state) == owner {
		return false
	}
	backing := "[]" + info.ElemType
	if _, managed := CollectionRecordWidth(backing, types); !managed {
		return false
	}
	for _, leaf := range types[backing].CollectionElement.OwnedLeaves {
		path := joinResourcePath(joinResourcePath(root, "value"), leaf.Path)
		if state.resourcePathsAlias(path, owner) ||
			canonicalOwnedAllocationSliceOwnerV1(path, state) == owner {
			return false
		}
	}
	return true
}

func disjointManagedRecord(
	root, typeName, owner string, types map[string]*TypeInfo, state *regionState,
) bool {
	if info := types[typeName]; info == nil || info.Kind != TypeStruct {
		return false
	}
	slice := "[]" + typeName
	if _, flat := CollectionRecordWidth(slice, types); !flat {
		return false
	}
	layout := types[slice].CollectionElement
	leaves, owned := OwnedAllocationLeavesV1(typeName, types)
	if !owned || len(leaves) != len(layout.OwnedLeaves) {
		return false
	}
	for i, leaf := range leaves {
		path := joinResourcePath(root, leaf.Path)
		if layout.OwnedLeaves[i].Path != leaf.Path ||
			layout.OwnedLeaves[i].TypeName != leaf.TypeName ||
			!state.ownedAllocationSlices[path] ||
			canonicalOwnedAllocationSliceOwnerV1(path, state) == owner ||
			state.resourcePathsAlias(path, owner) {
			return false
		}
	}
	return true
}

func exprNameForInoutV2(expr frontend.Expr) string {
	if ident, direct := expr.(*frontend.IdentExpr); direct {
		return ident.Name
	}
	return ""
}
