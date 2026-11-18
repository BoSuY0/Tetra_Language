package semantics

import (
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func closureRootLocalV10(expr frontend.Expr) (string, bool) {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return value.Name, true
	case *frontend.FieldAccessExpr:
		return closureRootLocalV10(value.Base)
	}
	return "", false
}

func closureFieldPathV10(at frontend.Position, name string) frontend.Expr {
	parts := strings.Split(name, ".")
	var expr frontend.Expr = &frontend.IdentExpr{At: at, Name: parts[0]}
	for _, field := range parts[1:] {
		expr = &frontend.FieldAccessExpr{At: at, Base: expr, Field: field}
	}
	return expr
}

func (c *closureContextV7) markClosureStorageUsedV10(ref frontend.TypeRef) {
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err == nil {
		c.program.erased.fieldsUsed[name] = true
	}
}

func (c *closureContextV7) closureStorageUsedV10(
	ref frontend.TypeRef, active map[string]bool,
) bool {
	if ref.Elem != nil {
		return c.closureStorageUsedV10(*ref.Elem, active)
	}
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil || active[name] {
		return false
	}
	if c.program.erased.fieldsUsed[name] {
		return true
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range c.erasedStructFieldsV8(ref) {
		if c.closureStorageUsedV10(field, active) {
			return true
		}
	}
	return false
}

func (c *closureContextV7) closureStorageLayoutV10(
	ref frontend.TypeRef, active map[string]bool,
) bool {
	if ref.Kind == frontend.TypeRefFunction {
		return c.erasedGroupV8(ref) != nil
	}
	if closureCaptureDataTypeV7(ref) {
		return true
	}
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil || active[name] {
		return false
	}
	fields := c.erasedStructFieldsV8(ref)
	if fields == nil {
		return false
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range fields {
		if !c.closureStorageLayoutV10(field, active) {
			return false
		}
	}
	return true
}

func (c *closureContextV7) closureStorageContainsV10(
	ref frontend.TypeRef, active map[string]bool,
) bool {
	if c.erasedGroupV8(ref) != nil {
		return true
	}
	if ref.Elem != nil {
		return c.closureStorageContainsV10(*ref.Elem, active)
	}
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil || active[name] {
		return false
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range c.erasedStructFieldsV8(ref) {
		if c.closureStorageContainsV10(field, active) {
			return true
		}
	}
	return false
}

func (p *closureProgramV7) refuseUnprovedClosureStorageV10() error {
	for _, file := range p.world.Files {
		c := &closureContextV7{program: p, file: file}
		for _, decl := range file.Structs {
			ref := frontend.TypeRef{Name: decl.Name}
			if c.closureStorageUsedV10(ref, map[string]bool{}) &&
				!c.closureStorageLayoutV10(ref, map[string]bool{}) {
				return lifetimeDiagnosticf(decl.At,
					"closure aggregate fields need proved signature carriers or supported data release layouts")
			}
		}
		for _, global := range file.Globals {
			if c.closureStorageUsedV10(global.Type, map[string]bool{}) {
				return lifetimeDiagnosticf(global.At,
					"global closure aggregate storage requires a process-root environment release proof")
			}
		}
		var check func(frontend.Expr) (frontend.Expr, error)
		check = func(expr frontend.Expr) (frontend.Expr, error) {
			if call, direct := expr.(*frontend.CallExpr); direct && collectionNewBuiltinV1(call.Name) {
				for _, ref := range call.TypeArgs {
					if c.erasedStorageTypeV8(ref) && !c.closureCollectionElementProofV12(ref) {
						return nil, lifetimeDiagnosticf(call.At,
							"closure fields in collections need guarded struct-field "+
								"element release and transfer layout")
					}
				}
			}
			return expr, visitClosureExprsV7(reflect.ValueOf(expr), check)
		}
		for _, fn := range file.Funcs {
			for _, param := range fn.Params {
				if param.Type.Kind == frontend.TypeRefFunction ||
					!c.closureStorageUsedV10(param.Type, map[string]bool{}) {
					continue
				}
				if param.Ownership == "consume" && !c.closureCollectionTransportParamV16(param) ||
					param.Ownership == "inout" {
					return lifetimeDiagnosticf(param.At,
						"closure aggregate consume or inout parameters need a guarded whole-root "+
							"entry proof; use borrow")
				}
				if unsupported := unsupportedClosureStatementV7(fn.Body); unsupported != nil {
					return lifetimeDiagnosticf(unsupported.Pos(),
						"managed closure aggregate lifetime proof is unsupported with statement %T", unsupported)
				}
			}
			if err := visitClosureExprsV7(reflect.ValueOf(fn.Body), check); err != nil {
				return err
			}
		}
	}
	return nil
}

func closureAggregateDataflowV10(name string, types map[string]*TypeInfo, explicit []bool) bool {
	if len(explicit) == 0 || !explicit[0] {
		return false
	}
	_, proved := ClosureAggregateLeavesV10(name, types)
	return proved
}

// This layout has a separate whole-root proof, binding and guarded drop ABI.
// The statement checker still verifies authority, consumed paths and borrows.
func closureAggregateGuardedDropV10(expr frontend.Expr, name string,
	types map[string]*TypeInfo, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return false
	}
	if _, named := expr.(*frontend.IdentExpr); !named {
		return false
	}
	_, proved := ClosureAggregateLeavesV10(name, types)
	return proved
}

// ClosureAggregateLeavesV10 retains every tag predicate. An unguarded leaf
// enumeration must never claim that a closure field has all its cases live.
func ClosureAggregateLeavesV10(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeStruct {
		return nil, false
	}
	seen := map[string]bool{}
	carrier := false
	var walk func(string) bool
	walk = func(name string) bool {
		info := types[name]
		if info == nil || seen[name] {
			return false
		}
		seen[name] = true
		defer delete(seen, name)
		switch info.Kind {
		case TypeEnum:
			if !strings.HasPrefix(name[strings.LastIndex(name, ".")+1:], "__v7_closure_erased_") {
				return false
			}
			carrier = true
			for _, variant := range info.EnumCases {
				for _, payload := range variant.PayloadTypes {
					if !walk(payload) {
						return false
					}
				}
			}
		case TypeStruct:
			for _, field := range info.Fields {
				if field.FunctionTypeValue || !walk(field.TypeName) {
					return false
				}
			}
		case TypeSlice:
			return ownedAllocationSliceType(name)
		case TypeStr:
			return ownedStringLeafV7(name, types)
		case TypeOptional, TypeArray:
			return false
		default:
			return !info.RuntimeOwned && !semanticTypeNeedsReleaseLifecycleV1(name, types)
		}
		return true
	}
	if !walk(name) || !carrier {
		return nil, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	return leaves, supported && len(leaves) != 0
}

func bindClosureAggregateV10(target, name, valueType string, expr frontend.Expr,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return false
	}
	leaves, supported := ClosureAggregateLeavesV10(name, types)
	if !supported {
		return false
	}
	if source, named := resourcePathForExpr(expr); named && valueType == name {
		if source == target {
			return true
		}
		owned := state.ownedAllocationSlices[source]
		clearOwnedAllocationSliceFieldsV1(target, state)
		delete(state.ownedAllocationSlices, target)
		for _, leaf := range leaves {
			from := joinResourcePath(source, leaf.Path)
			if state.ownedAllocationSlices[from] {
				state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
				delete(state.ownedAllocationSlices, from)
				owned = true
			}
		}
		if owned {
			state.ownedAllocationSlices[target] = true
			delete(state.ownedAllocationSlices, source)
			markConsumedResourceValue(source, name, types, state, expr.Pos())
		}
		return true
	}
	if call, direct := expr.(*frontend.CallExpr); direct {
		if sig, found := ownedAllocationSliceCallSig(call, funcs); found &&
			sig.ReturnType == name && sig.ReturnOwnership != "borrow" &&
			sig.ReleaseContractLocal && !sig.Async && !sig.Generic && sig.ThrowsType == "" {
			clearOwnedAllocationSliceFieldsV1(target, state)
			state.ownedAllocationSlices[target] = true
			for _, leaf := range leaves {
				state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
			}
			return true
		}
		return false
	}
	literal, direct := expr.(*frontend.StructLitExpr)
	if !direct {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	delete(state.ownedAllocationSlices, target)
	for _, init := range literal.Fields {
		field, found := types[name].FieldMap[init.Name]
		if !found {
			return false
		}
		path := joinResourcePath(target, init.Name)
		bindOwnedAllocationSliceFromExpr(path, field.TypeName, field.TypeName,
			init.Value, funcs, types, module, imports, state)
		// A returned carrier owns one runtime-selected arm. Expand that
		// authority marker to the descriptor's guarded leaves, never to an
		// unguarded release. Local constructors keep their exact active set.
		if state.ownedAllocationSlices[path] && types[field.TypeName].Kind == TypeEnum {
			for _, leaf := range leaves {
				if strings.HasPrefix(leaf.Path, init.Name+".") {
					state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
				}
			}
			delete(state.ownedAllocationSlices, path)
		}
	}
	state.ownedAllocationSlices[target] = true
	return true
}

func checkClosureAggregateDropV10(stmt *frontend.DropStmt, name string,
	types map[string]*TypeInfo, state *regionState,
) (bool, error) {
	if state == nil || !state.explicitMemoryRuntimeV2 || stmt == nil {
		return false, nil
	}
	leaves, supported := ClosureAggregateLeavesV10(name, types)
	if !supported {
		return false, nil
	}
	root, named := resourcePathForExpr(stmt.Value)
	if !named || root == "" {
		return true, ownershipDiagnosticf(stmt.At, "closure aggregate drop requires a stable owned root")
	}
	if err := state.checkNotConsumed(root, stmt.At); err != nil {
		return true, err
	}
	if !state.ownedAllocationSlices[root] {
		return true, ownershipDiagnosticf(stmt.At, "closure aggregate drop requires whole-root authority")
	}
	var owners []string
	for _, leaf := range leaves {
		path := joinResourcePath(root, leaf.Path)
		if err := state.checkNotConsumed(path, stmt.At); err != nil {
			return true, err
		}
		if state.ownedAllocationSlices[path] {
			owners = append(owners, canonicalOwnedAllocationSliceOwnerV1(path, state))
		}
	}
	markConsumedResourceValue(root, name, types, state, stmt.At)
	delete(state.ownedAllocationSlices, root)
	clearOwnedAllocationSliceFieldsV1(root, state)
	stmt.OwnerPath = root
	state.recordAggregateDropOwners(stmt, owners)
	return true, state.checkPendingDeferCaptures(stmt.At)
}

// Normalize only the compiler's private AST copy. The original field contract
// remains in erased.fields for source-signature and lifetime checks.
func (p *closureProgramV7) normalizeClosureFieldsV10() {
	for _, file := range p.world.Files {
		c := &closureContextV7{program: p, file: file}
		for _, decl := range file.Structs {
			if !p.erased.fieldsUsed[qualifyName(file.Module, decl.Name)] {
				continue
			}
			for i := range decl.Fields {
				field := &decl.Fields[i]
				if group := c.erasedGroupV8(field.Type); group != nil {
					field.Type = closureEnvironmentRefV8(group.env, field.At)
				}
			}
		}
	}
}

// An owned function value moves into its whole field. It cannot keep a second
// source alias. Borrowed captures retain their predecessor refusal.
func (c *closureContextV7) storeClosureFieldV10(value *frontend.StructLitExpr,
	name string, signature frontend.TypeRef, expected *closureEnvironmentV7,
) error {
	for i := range value.Fields {
		field := &value.Fields[i]
		if field.Name != name {
			continue
		}
		var env *closureEnvironmentV7
		var err error
		if literal, ok := field.Value.(*frontend.ClosureExpr); ok {
			field.Value, env, err = c.closure(literal, signature)
		} else if expr, adapted, handled, adaptErr :=
			c.erasedNamedFunctionV8(field.Value, signature); handled {
			field.Value, env, err = expr, adapted, adaptErr
		} else {
			env, err = c.expression(field.Value)
		}
		if err != nil {
			return err
		}
		if !closureSameEnvironmentV8(env, expected) || env.borrowedResources {
			return lifetimeDiagnosticf(field.At,
				"closure field requires a proved owned signature carrier without borrowed captures")
		}
		if id, named := field.Value.(*frontend.IdentExpr); named {
			local := c.locals[id.Name]
			if local.borrowed {
				return ownershipDiagnosticf(field.At, "closure field cannot consume a borrowed function value")
			}
			if err := c.consumeArgument(field.Value, "consume", field.At); err != nil {
				return err
			}
			local = c.locals[id.Name]
			local.unavailable = true
			c.locals[id.Name] = local
		} else if _, copied := field.Value.(*frontend.FieldAccessExpr); copied {
			return lifetimeDiagnosticf(field.At,
				"copying a closure field requires a whole-aggregate consuming transfer")
		}
		c.managed = true
		c.markClosureStorageUsedV10(value.Type)
		return nil
	}
	return nil
}

func (c *closureContextV7) closureStorageTypeV10(expr frontend.Expr) (frontend.TypeRef, bool) {
	switch value := expr.(type) {
	case *frontend.StructLitExpr:
		return value.Type, true
	case *frontend.FieldAccessExpr:
		return c.erasedStructFieldsV8(c.inferType(value.Base))[value.Field], true
	case *frontend.IndexExpr:
		base := c.inferType(value.Base)
		if base.Kind == frontend.TypeRefSlice && base.Elem != nil {
			return *base.Elem, true
		}
	}
	return frontend.TypeRef{}, false
}

func (c *closureContextV7) closureFieldAssignV10(stmt *frontend.AssignStmt) (bool, error) {
	field, selected := stmt.Target.(*frontend.FieldAccessExpr)
	if !selected {
		return false, nil
	}
	base, named := field.Base.(*frontend.IdentExpr)
	if !named {
		return false, nil
	}
	signature := c.erasedStructFieldsV8(c.locals[base.Name].typ)[field.Field]
	group := c.erasedGroupV8(signature)
	if group == nil {
		return false, nil
	}
	// Partial replacement needs a generation and guarded field cleanup proof.
	// Whole-struct replacement already evaluates the RHS before retiring owners.
	return true, lifetimeDiagnosticf(stmt.At,
		"closure field replacement requires whole-struct assignment with a new owned carrier")
}

// Prove only unconditional exits. Loop exits and throws keep conservative
// joins. A returned branch cannot invalidate the other branch's capture source.
func closureBlockReturnsV10(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.ReturnStmt:
			return true
		case *frontend.IfStmt:
			if closureBlockReturnsV10(s.Then) && closureBlockReturnsV10(s.Else) {
				return true
			}
		}
	}
	return false
}

func (c *closureContextV7) closureIfV10(stmt *frontend.IfStmt) error {
	if _, err := c.expression(stmt.Cond); err != nil {
		return err
	}
	entry := c.branch()
	for _, body := range [][]frontend.Stmt{stmt.Then, stmt.Else} {
		branch := entry.branch()
		if err := branch.statements(body); err != nil {
			return err
		}
		if closureBlockReturnsV10(body) {
			// merge() still authenticates the common return carrier and managed
			// control-flow restrictions, but no outgoing local reaches this join.
			branch.locals = c.locals
		}
		if err := c.merge(branch); err != nil {
			return err
		}
	}
	return nil
}
