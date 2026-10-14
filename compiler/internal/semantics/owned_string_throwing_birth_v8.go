package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// Stage a constructor's String leaves in source order on a private AST copy.
// Ordinary named-owner checking then proves each birth and move. Until the
// constructor commits, its earlier leaves stay separate frame owners, so a
// later throwing birth has an ordinary lexical cleanup edge for each one.
func prepareOwnedStringThrowingBirthsV8(
	world *module.World, types map[string]*TypeInfo, opt *CheckOptions,
) (*module.World, error) {
	if world == nil || !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	prepared, err := prepareOwnedStringExpressionsV10(world, types, opt)
	if err != nil {
		return nil, err
	}
	world = prepared
	result := *world
	result.Files = append([]*frontend.FileAST(nil), world.Files...)
	result.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		result.ByModule[name] = file
	}
	changed := false
	declarations := map[string]*frontend.FuncDecl{}
	producers := map[string]FuncSig{}
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		for _, fn := range file.Funcs {
			name := checkedFuncFullName(file.Module, fn)
			result, _ := resolveTypeName(&fn.ReturnType, file.Module, imports)
			throws, _ := resolveTypeName(&fn.Throws, file.Module, imports)
			producer, err := buildDeclaredFuncSig(name,
				funcSigSpec{
					ReturnType: result, ThrowsType: throws,
					ReturnRegionParam: regionNone, ReturnResourceParam: regionNone,
				}, types)
			if err != nil {
				return nil, err
			}
			declarations[name], producers[name] = fn, producer
		}
	}
	for i, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		copy := *file
		copy.Funcs = append([]*frontend.FuncDecl(nil), file.Funcs...)
		for j, fn := range file.Funcs {
			stage := ownedStringBirthStageV8{
				types: types, module: file.Module, imports: imports,
				declarations: declarations, producers: producers,
				locals: map[string]string{}, fieldRootsV10: map[string]bool{},
				fieldStageV10: !fn.Async && !fn.Closure,
			}
			body, err := stage.block(fn.Body)
			if err != nil {
				return nil, err
			}
			if stage.sequence == 0 {
				continue
			}
			if fn.Async || fn.Closure || fn.Public || fn.ExportName != "" ||
				len(fn.TypeParams) != 0 || fn.ExtensionOf != "" {
				return nil, ownershipDiagnosticf(fn.Pos,
					"nested throwing String birth requires a private synchronous constructor frame")
			}
			clone := *fn
			clone.Body = body
			copy.Funcs[j] = &clone
			changed = true
		}
		result.Files[i] = &copy
		result.ByModule[file.Module] = &copy
	}
	if !changed {
		return world, nil
	}
	opt.CachedFunctions, opt.CachedFuncSigs = nil, nil
	return &result, nil
}

type ownedStringBirthStageV8 struct {
	types         map[string]*TypeInfo
	module        string
	imports       map[string]string
	sequence      int
	declarations  map[string]*frontend.FuncDecl
	producers     map[string]FuncSig
	locals        map[string]string
	fieldRootsV10 map[string]bool
	fieldStageV10 bool
}

func (s *ownedStringBirthStageV8) block(stmts []frontend.Stmt) ([]frontend.Stmt, error) {
	out := make([]frontend.Stmt, 0, len(stmts))
	for _, stmt := range stmts {
		var prefix []frontend.Stmt
		var err error
		staged := stmt
		switch v := stmt.(type) {
		case *frontend.LetStmt:
			clone := *v
			name, _ := resolveTypeName(&v.Type, s.module, s.imports)
			s.locals[v.Name] = name
			_, s.fieldRootsV10[v.Name] = v.Value.(*frontend.StructLitExpr)
			if name == "str?" && s.tryReturnsBareStringV10(v.Value) {
				clone.Value, err = s.leaf(v.Value, "str", &prefix)
			} else {
				clone.Value, prefix, err = s.constructor(v.Value)
			}
			staged = &clone
		case *frontend.ReturnStmt:
			clone := *v
			clone.Value, prefix, err = s.constructor(v.Value)
			staged = &clone
		case *frontend.AssignStmt:
			clone := *v
			if s.guardedFieldBirthV10(v) {
				clone.Value, err = s.named(v.Value, "str", &prefix)
			} else {
				clone.Value, prefix, err = s.constructor(v.Value)
			}
			if err == nil && len(prefix) != 0 {
				// Give assembly and overwrite distinct statement identities.
				// Each new leaf moves once at assembly and once at commit.
				name := s.constructorType(clone.Value)
				if s.guardedFieldBirthV10(v) {
					name = "str"
				} else if name == "" || v.CompoundValue != nil || v.Op != 0 {
					return nil, ownershipDiagnosticf(v.At,
						"nested throwing String overwrite requires a direct aggregate assignment")
				}
				if name != "str" {
					clone.Value, err = s.named(clone.Value, name, &prefix)
				}
			}
			staged = &clone
		case *frontend.IfStmt:
			clone := *v
			clone.Then, err = s.block(v.Then)
			if err == nil {
				clone.Else, err = s.block(v.Else)
			}
			staged = &clone
		case *frontend.IfLetStmt:
			clone := *v
			clone.Then, err = s.block(v.Then)
			if err == nil {
				clone.Else, err = s.block(v.Else)
			}
			staged = &clone
		case *frontend.WhileStmt:
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.ForRangeStmt:
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.UnsafeStmt:
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.IslandStmt:
			clone := *v
			clone.Body, err = s.block(v.Body)
			staged = &clone
		case *frontend.MatchStmt:
			clone := *v
			clone.Cases = append([]frontend.MatchCase(nil), v.Cases...)
			for i, arm := range v.Cases {
				clone.Cases[i].Body, err = s.block(arm.Body)
				if err != nil {
					break
				}
			}
			staged = &clone
		}
		if err != nil {
			return nil, err
		}
		out = append(out, prefix...)
		out = append(out, staged)
	}
	return out, nil
}

func (s *ownedStringBirthStageV8) tryReturnsBareStringV10(expr frontend.Expr) bool {
	tried, direct := expr.(*frontend.TryExpr)
	if !direct {
		return false
	}
	expr = tried.X
	if awaited, direct := expr.(*frontend.AwaitExpr); direct {
		expr = awaited.X
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	name, _ := resolveCheckedCallName(call.Name, s.producers, s.module, s.imports, call.At)
	return s.producers[name].ReturnType == "str"
}

func (s *ownedStringBirthStageV8) guardedFieldBirthV10(stmt *frontend.AssignStmt) bool {
	path, field := resourcePathForExpr(stmt.Target)
	root, _, nested := strings.Cut(path, ".")
	if !s.fieldStageV10 || !field || !nested || !s.fieldRootsV10[root] ||
		ownedStringStoragePathTypeV10(s.locals[root], path, s.types) != "str?" ||
		stmt.CompoundValue != nil || stmt.Op != 0 {
		return false
	}
	_, call := stmt.Value.(*frontend.CallExpr)
	_, tried := stmt.Value.(*frontend.TryExpr)
	return call || tried
}

func (s *ownedStringBirthStageV8) constructor(
	expr frontend.Expr,
) (frontend.Expr, []frontend.Stmt, error) {
	if !ownedStringTryInConstructorV8(expr) {
		return expr, nil, nil
	}
	var prefix []frontend.Stmt
	value, err := s.value(expr, &prefix)
	return value, prefix, err
}

func ownedStringTryInConstructorV8(expr frontend.Expr) bool {
	switch v := expr.(type) {
	case *frontend.StructLitExpr:
		for _, field := range v.Fields {
			if ownedStringDirectTryV8(field.Value) || ownedStringTryInConstructorV8(field.Value) {
				return true
			}
		}
	case *frontend.CallExpr:
		for _, arg := range v.Args {
			if ownedStringDirectTryV8(arg) || ownedStringTryInConstructorV8(arg) {
				return true
			}
		}
	}
	return false
}

func ownedStringDirectTryV8(expr frontend.Expr) bool {
	_, tried := expr.(*frontend.TryExpr)
	return tried
}

func (s *ownedStringBirthStageV8) value(
	expr frontend.Expr, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	switch v := expr.(type) {
	case *frontend.StructLitExpr:
		name, err := resolveTypeName(&v.Type, s.module, s.imports)
		info := s.types[name]
		if err != nil || info == nil || info.Kind != TypeStruct ||
			!stringAggregateContainsV7(name, s.types) {
			return expr, nil
		}
		clone := *v
		clone.Fields = append([]frontend.StructFieldInit(nil), v.Fields...)
		for i, field := range v.Fields {
			declared, found := info.FieldMap[field.Name]
			if !found {
				return expr, nil // The ordinary field checker reports the exact error.
			}
			value, err := s.leaf(field.Value, declared.TypeName, prefix)
			if err != nil {
				return nil, err
			}
			clone.Fields[i].Value = value
		}
		return &clone, nil
	case *frontend.CallExpr:
		name, variant, found, err := resolveEnumCaseConstructorCall(
			v, s.types, s.module, s.imports,
		)
		if err != nil || !found || !stringAggregateContainsV7(name, s.types) ||
			len(v.Args) != len(variant.PayloadTypes) {
			return expr, nil
		}
		clone := *v
		clone.Args = append([]frontend.Expr(nil), v.Args...)
		for i, arg := range v.Args {
			value, err := s.leaf(arg, variant.PayloadTypes[i], prefix)
			if err != nil {
				return nil, err
			}
			clone.Args[i] = value
		}
		return &clone, nil
	}
	return expr, nil
}

func (s *ownedStringBirthStageV8) leaf(
	expr frontend.Expr, name string, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	if stringAggregateContainsV7(name, s.types) && name != "str" {
		if ownedStringTryInConstructorV8(expr) {
			return s.value(expr, prefix)
		}
	} else if name != "str" && (!ownedStringPlainReadV8(expr) ||
		semanticTypeNeedsReleaseLifecycleV1(name, s.types)) {
		return nil, ownershipDiagnosticf(expr.Pos(),
			"nested throwing String constructor requires String leaves "+
				"and read-only scalar siblings")
	}
	if name == "str" && ownedStringNestedControlFlowV7(expr) {
		tried, direct := expr.(*frontend.TryExpr)
		if !direct {
			return nil, ownershipDiagnosticf(expr.Pos(),
				"nested throwing String birth requires a direct try producer")
		}
		call, direct := tried.X.(*frontend.CallExpr)
		if !direct || !ownedStringArgumentsReadV8(call) {
			return nil, ownershipDiagnosticf(expr.Pos(),
				"nested throwing String birth requires a direct try with read-only arguments")
		}
		if !s.producer(call) {
			return nil, ownershipDiagnosticf(expr.Pos(),
				"nested throwing String birth requires a local synchronous String producer "+
					"with read-only parameters and an error without release authority")
		}
	}
	return s.named(expr, name, prefix)
}

func (s *ownedStringBirthStageV8) constructorType(expr frontend.Expr) string {
	switch v := expr.(type) {
	case *frontend.StructLitExpr:
		name, _ := resolveTypeName(&v.Type, s.module, s.imports)
		return name
	case *frontend.CallExpr:
		name, _, found, err := resolveEnumCaseConstructorCall(v, s.types, s.module, s.imports)
		if found && err == nil {
			return name
		}
	}
	return ""
}

func (s *ownedStringBirthStageV8) named(
	expr frontend.Expr, name string, prefix *[]frontend.Stmt,
) (frontend.Expr, error) {
	s.sequence++
	temporary := fmt.Sprintf("$string_birth_v8_%d_%d_%d",
		expr.Pos().Line, expr.Pos().Col, s.sequence)
	ref := typeRefFromGenericTypeName(expr.Pos(), name)
	*prefix = append(*prefix, &frontend.LetStmt{
		At: expr.Pos(), Name: temporary, Type: ref, Value: expr,
	})
	return &frontend.IdentExpr{At: expr.Pos(), Name: temporary}, nil
}

func (s *ownedStringBirthStageV8) producer(call *frontend.CallExpr) bool {
	name, err := resolveCheckedCallName(call.Name, s.producers, s.module, s.imports, call.At)
	decl := s.declarations[name]
	if err != nil || decl == nil || !decl.HasThrows || decl.Async || decl.Closure ||
		decl.ReturnOwnership == "borrow" || len(decl.TypeParams) != 0 ||
		s.producers[name].ReturnType != "str" {
		return false
	}
	for _, param := range decl.Params {
		if param.Ownership == "consume" || param.Ownership == "inout" {
			return false
		}
	}
	errorType := s.producers[name].ThrowsType
	return errorType != "" && !semanticTypeNeedsReleaseLifecycleV1(errorType, s.types) &&
		!typeMayContainRegion(errorType, s.types) && !typeMayContainPtr(errorType, s.types)
}
