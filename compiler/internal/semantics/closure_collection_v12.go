package semantics

import (
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const (
	closureStorageSignatureKeyV12 = "__v12_closure_storage_signature:"
	closureEnumKeyV12             = "__v12_closure_enum:"
)

func closureCarrierTypeV12(name string) bool {
	base := name[strings.LastIndex(name, ".")+1:]
	return strings.HasPrefix(base, closureNamespaceV7+"erased_")
}

func (c *closureContextV7) markClosureStorageSignatureV12(ref frontend.TypeRef) {
	if c == nil || c.program == nil || c.program.erased == nil {
		return
	}
	key, err := c.erasedKeyV8(ref)
	if err == nil && c.erasedGroupV8(ref) != nil {
		c.program.erased.fieldsUsed[closureStorageSignatureKeyV12+key] = true
	}
}

func (c *closureContextV7) closureStorageSignatureUsedV12(ref frontend.TypeRef) bool {
	if c == nil || c.program == nil || c.program.erased == nil {
		return false
	}
	key, err := c.erasedKeyV8(ref)
	return err == nil && c.program.erased.fieldsUsed[closureStorageSignatureKeyV12+key]
}

func (c *closureContextV7) closureEnumDeclV12(
	ref frontend.TypeRef,
) (string, *frontend.EnumDecl) {
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil {
		return "", nil
	}
	for _, file := range c.program.world.Files {
		for _, decl := range file.Enums {
			if qualifyName(file.Module, decl.Name) == name {
				return name, decl
			}
		}
	}
	return "", nil
}

func (c *closureContextV7) closureEnumCaseV12(
	call *frontend.CallExpr,
) (string, *frontend.EnumDecl, *frontend.EnumCaseDecl) {
	if call == nil || len(call.TypeArgs) != 0 {
		return "", nil, nil
	}
	dot := strings.LastIndex(call.Name, ".")
	if dot < 1 || dot == len(call.Name)-1 {
		return "", nil, nil
	}
	name, decl := c.closureEnumDeclV12(frontend.TypeRef{At: call.At, Name: call.Name[:dot]})
	if decl == nil {
		return "", nil, nil
	}
	for i := range decl.Cases {
		if decl.Cases[i].Name == call.Name[dot+1:] {
			return name, decl, &decl.Cases[i]
		}
	}
	return "", nil, nil
}

func (c *closureContextV7) closureEnumConstructorCallV12(
	call *frontend.CallExpr, args map[int]*closureEnvironmentV7,
) (bool, error) {
	name, _, variant := c.closureEnumCaseV12(call)
	if variant == nil || len(variant.Payload) != len(call.Args) {
		return false, nil
	}
	selected := false
	for i, signature := range variant.Payload {
		expected := c.erasedGroupV8(signature)
		actual := args[i]
		if expected == nil && actual == nil {
			continue
		}
		if expected == nil {
			return true, lifetimeDiagnosticf(call.Args[i].Pos(),
				"managed closure cannot enter a non-function enum payload")
		}
		selected = true
		if actual == nil {
			value, env, handled, err := c.erasedNamedFunctionV8(call.Args[i], signature)
			if err != nil {
				return true, err
			}
			if handled {
				call.Args[i], actual = value, env
			}
		}
		if !closureSameEnvironmentV8(actual, expected.env) || actual.borrowedResources {
			return true, lifetimeDiagnosticf(call.Args[i].Pos(),
				"closure enum payload requires a proved owned signature carrier without borrowed captures")
		}
		if err := c.consumeArgument(call.Args[i], "consume", call.At); err != nil {
			return true, err
		}
		if id, named := call.Args[i].(*frontend.IdentExpr); named {
			local := c.locals[id.Name]
			if local.borrowed {
				return true, ownershipDiagnosticf(call.Args[i].Pos(),
					"closure enum payload cannot consume a borrowed function value")
			}
			local.unavailable = true
			c.locals[id.Name] = local
		}
		c.markClosureStorageSignatureV12(signature)
	}
	if !selected {
		return false, nil
	}
	c.program.erased.fieldsUsed[closureEnumKeyV12+name] = true
	c.managed = true
	return true, nil
}

func (c *closureContextV7) closureCollectionElementV12(
	expr frontend.Expr,
) (frontend.TypeRef, *closureErasedGroupV8, bool) {
	index, indexed := expr.(*frontend.IndexExpr)
	if !indexed {
		return frontend.TypeRef{}, nil, false
	}
	base := c.inferType(index.Base)
	if (base.Kind != frontend.TypeRefSlice && base.Kind != frontend.TypeRefArray) || base.Elem == nil {
		return frontend.TypeRef{}, nil, false
	}
	ref := *base.Elem
	if ref.Kind != frontend.TypeRefFunction {
		return frontend.TypeRef{}, nil, false
	}
	group := c.erasedGroupV8(ref)
	return ref, group, group != nil
}

func (c *closureContextV7) closureCollectionValueV12(
	expr frontend.Expr,
) (*closureEnvironmentV7, bool, error) {
	index, indexed := expr.(*frontend.IndexExpr)
	ref, group, selected := c.closureCollectionElementV12(expr)
	if !indexed || !selected {
		return nil, false, nil
	}
	if env, err := c.expression(index.Base); err != nil {
		return nil, true, err
	} else if env != nil {
		return nil, true, lifetimeDiagnosticf(index.Base.Pos(),
			"closure collection indexing requires an ordinary collection root")
	}
	if env, err := c.expression(index.Index); err != nil {
		return nil, true, err
	} else if env != nil {
		return nil, true, lifetimeDiagnosticf(index.Index.Pos(),
			"closure collection indexing requires an ordinary scalar index")
	}
	c.markClosureStorageSignatureV12(ref)
	c.managed = true
	return group.env, true, nil
}

func (c *closureContextV7) closureCollectionAssignV12(
	stmt *frontend.AssignStmt,
) (bool, error) {
	index, indexed := stmt.Target.(*frontend.IndexExpr)
	ref, group, selected := c.closureCollectionElementV12(stmt.Target)
	if indexed && !selected && ref.Kind == frontend.TypeRefFunction {
		if blocked := c.closureGroupAnyV12(ref); blocked != nil && blocked.env.islandCapture {
			env, err := c.expression(stmt.Value)
			if err != nil {
				return true, err
			}
			if c.closureEnvironmentContainsIslandV12(env) {
				return true, lifetimeDiagnosticf(stmt.Value.Pos(),
					"closure collection storage with an Island capture requires an "+
						"Island element release proof")
			}
		}
	}
	if !indexed || !selected {
		return false, nil
	}
	if env, err := c.expression(index.Base); err != nil {
		return true, err
	} else if env != nil {
		return true, lifetimeDiagnosticf(index.Base.Pos(),
			"closure collection put requires an ordinary collection root")
	}
	if env, err := c.expression(index.Index); err != nil {
		return true, err
	} else if env != nil {
		return true, lifetimeDiagnosticf(index.Index.Pos(),
			"closure collection put requires an ordinary scalar index")
	}
	var env *closureEnvironmentV7
	var err error
	if _, inline := stmt.Value.(*frontend.ClosureExpr); inline {
		return true, lifetimeDiagnosticf(stmt.Value.Pos(),
			"closure collection put requires a named owned function value")
	}
	if value, adapted, handled, adaptErr := c.erasedNamedFunctionV8(stmt.Value, ref); handled {
		stmt.Value, env, err = value, adapted, adaptErr
	} else {
		env, err = c.expression(stmt.Value)
	}
	if err != nil {
		return true, err
	}
	if !closureSameEnvironmentV8(env, group.env) || env.borrowedResources {
		return true, lifetimeDiagnosticf(stmt.Value.Pos(),
			"closure collection put requires a proved owned signature carrier without borrowed captures")
	}
	if c.closureEnvironmentContainsIslandV12(env) {
		return true, lifetimeDiagnosticf(stmt.Value.Pos(),
			"closure collection storage with an Island capture requires an Island element release proof")
	}
	id, named := stmt.Value.(*frontend.IdentExpr)
	if !named {
		return true, lifetimeDiagnosticf(stmt.Value.Pos(),
			"closure collection put requires a named owned function value")
	}
	local := c.locals[id.Name]
	if local.borrowed {
		return true, ownershipDiagnosticf(stmt.Value.Pos(),
			"closure collection put cannot consume a borrowed function value")
	}
	if err := c.consumeArgument(stmt.Value, "consume", stmt.At); err != nil {
		return true, err
	}
	local = c.locals[id.Name]
	local.unavailable = true
	c.locals[id.Name] = local
	c.markClosureStorageSignatureV12(ref)
	c.managed = true
	return true, nil
}

func (c *closureContextV7) closureMatchExprV12(
	match *frontend.MatchExpr,
) (*closureEnvironmentV7, bool, error) {
	if match == nil {
		return nil, false, nil
	}
	ref := c.inferType(match.Value)
	name, decl := c.closureEnumDeclV12(ref)
	if decl == nil {
		return nil, false, nil
	}
	byCase := map[string]*frontend.EnumCaseDecl{}
	selected := false
	for i := range decl.Cases {
		byCase[decl.Cases[i].Name] = &decl.Cases[i]
		for _, payload := range decl.Cases[i].Payload {
			selected = selected || c.erasedGroupV8(payload) != nil
		}
	}
	if !selected {
		return nil, false, nil
	}
	if env, err := c.expression(match.Value); err != nil {
		return nil, true, err
	} else if env != nil {
		return nil, true, lifetimeDiagnosticf(match.Value.Pos(),
			"closure enum match requires a whole enum root")
	}
	for i := range match.Cases {
		arm := &match.Cases[i]
		branch := c.branch()
		if pattern, ok := arm.Pattern.(*frontend.EnumCasePatternExpr); ok {
			variant := byCase[pattern.CaseName]
			if variant != nil && len(pattern.Bindings) == len(variant.Payload) {
				for index, binding := range pattern.Bindings {
					payload := variant.Payload[index]
					local := closureLocalV7{typ: payload, borrowed: true}
					if group := branch.erasedGroupV8(payload); group != nil {
						local.env = group.env
						branch.markClosureStorageSignatureV12(payload)
					}
					branch.locals[binding] = local
				}
			}
		}
		if arm.Guard != nil {
			if env, err := branch.expression(arm.Guard); err != nil {
				return nil, true, err
			} else if env != nil {
				return nil, true, lifetimeDiagnosticf(arm.Guard.Pos(),
					"closure enum match guard cannot produce a function value")
			}
		}
		env, err := branch.expression(arm.Value)
		if err != nil {
			return nil, true, err
		}
		if env != nil {
			return nil, true, lifetimeDiagnosticf(arm.Value.Pos(),
				"closure-valued match results require a whole-result carrier proof")
		}
		if err := c.merge(branch); err != nil {
			return nil, true, err
		}
	}
	c.program.erased.fieldsUsed[closureEnumKeyV12+name] = true
	c.managed = true
	return nil, true, nil
}

func (c *closureContextV7) normalizeClosureStorageRefV12(
	ref frontend.TypeRef, storageRoot bool,
) frontend.TypeRef {
	if ref.Kind == frontend.TypeRefFunction {
		if storageRoot && c.closureStorageSignatureUsedV12(ref) {
			if group := c.erasedGroupV8(ref); group != nil {
				return closureEnvironmentRefV8(group.env, ref.At)
			}
		}
		return ref
	}
	switch ref.Kind {
	case frontend.TypeRefSlice, frontend.TypeRefArray:
		if ref.Elem != nil {
			elem := c.normalizeClosureStorageRefV12(*ref.Elem, true)
			ref.Elem = &elem
		}
	case frontend.TypeRefNamed:
		for i := range ref.TypeArgs {
			ref.TypeArgs[i] = c.normalizeClosureStorageRefV12(ref.TypeArgs[i], true)
		}
	}
	return ref
}

func (p *closureProgramV7) normalizeClosureStorageV12() error {
	if p == nil || p.erased == nil {
		return nil
	}
	for _, file := range p.world.Files {
		c := &closureContextV7{program: p, file: file}
		for _, decl := range file.Structs {
			for i := range decl.Fields {
				if decl.Fields[i].Type.Kind != frontend.TypeRefFunction {
					decl.Fields[i].Type = c.normalizeClosureStorageRefV12(decl.Fields[i].Type, false)
				}
			}
		}
		for _, decl := range file.Enums {
			name := qualifyName(file.Module, decl.Name)
			if !p.erased.fieldsUsed[closureEnumKeyV12+name] {
				continue
			}
			for caseIndex := range decl.Cases {
				for payloadIndex := range decl.Cases[caseIndex].Payload {
					decl.Cases[caseIndex].Payload[payloadIndex] = c.normalizeClosureStorageRefV12(
						decl.Cases[caseIndex].Payload[payloadIndex], true)
				}
			}
		}
		for _, fn := range file.Funcs {
			var normalizeExpr func(frontend.Expr) (frontend.Expr, error)
			normalizeExpr = func(expr frontend.Expr) (frontend.Expr, error) {
				switch value := expr.(type) {
				case *frontend.CallExpr:
					for i := range value.TypeArgs {
						value.TypeArgs[i] = c.normalizeClosureStorageRefV12(value.TypeArgs[i], true)
					}
				case *frontend.StructLitExpr:
					value.Type = c.normalizeClosureStorageRefV12(value.Type, false)
				}
				return expr, visitClosureExprsV7(reflect.ValueOf(expr), normalizeExpr)
			}
			var walk func([]frontend.Stmt) error
			walk = func(body []frontend.Stmt) error {
				for _, raw := range body {
					if let, ok := raw.(*frontend.LetStmt); ok {
						let.Type = c.normalizeClosureStorageRefV12(let.Type, false)
					}
					if err := visitClosureExprsV7(reflect.ValueOf(raw), normalizeExpr); err != nil {
						return err
					}
				}
				return nil
			}
			if err := walk(fn.Body); err != nil {
				return err
			}
		}
	}
	p.normalizeClosureCollectionSignaturesV16()
	p.splitClosureRecordPutsV14()
	return nil
}

func (c *closureContextV7) selectedClosureStorageV12(
	ref frontend.TypeRef, storageRoot bool,
) bool {
	return c.selectedClosureStorageRefV12(ref, storageRoot, map[string]bool{})
}

func (c *closureContextV7) selectedClosureStorageRefV12(
	ref frontend.TypeRef, storageRoot bool, active map[string]bool,
) bool {
	if ref.Kind == frontend.TypeRefFunction {
		return storageRoot && c.closureStorageSignatureUsedV12(ref)
	}
	switch ref.Kind {
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		return ref.Elem != nil && c.selectedClosureStorageRefV12(*ref.Elem, true, active)
	case frontend.TypeRefNamed:
		for _, arg := range ref.TypeArgs {
			if c.selectedClosureStorageRefV12(arg, true, active) {
				return true
			}
		}
		name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
		if err != nil || active[name] {
			return false
		}
		active[name] = true
		defer delete(active, name)
		for _, field := range c.erasedStructFieldsV8(ref) {
			if c.selectedClosureStorageRefV12(field, true, active) {
				return true
			}
		}
		_, decl := c.closureEnumDeclV12(ref)
		if decl != nil {
			for _, variant := range decl.Cases {
				for _, payload := range variant.Payload {
					if c.selectedClosureStorageRefV12(payload, true, active) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (p *closureProgramV7) refuseClosureStorageBoundariesV12() error {
	for _, file := range p.world.Files {
		c := &closureContextV7{program: p, file: file}
		for _, global := range file.Globals {
			if c.selectedClosureStorageV12(global.Type, true) {
				return lifetimeDiagnosticf(global.At,
					"global closure collection storage requires a process-root carrier release proof")
			}
		}
		for _, fn := range file.Funcs {
			if c.selectedClosureStorageV12(fn.ReturnType, false) &&
				!c.closureWholeResultCarrierV14(fn.ReturnType) &&
				(fn.ReturnOwnership != "" || !c.closureCollectionTransportRootV16(fn.ReturnType)) {
				return lifetimeDiagnosticf(fn.Pos,
					"returning closure collection storage requires a whole-result carrier proof")
			}
			for _, param := range fn.Params {
				if c.selectedClosureStorageV12(param.Type, false) &&
					!c.closureCollectionTransportParamV16(param) {
					return lifetimeDiagnosticf(param.At,
						"closure collection parameters require a checked whole-root transport proof")
				}
			}
		}
	}
	return nil
}

func (c *closureContextV7) closureCollectionElementProofV12(ref frontend.TypeRef) bool {
	if ref.Kind == frontend.TypeRefFunction {
		return c.closureStorageSignatureUsedV12(ref) && c.erasedGroupV8(ref) != nil
	}
	return c.closureStorageUsedV10(ref, map[string]bool{}) &&
		c.closureStorageLayoutV10(ref, map[string]bool{})
}
