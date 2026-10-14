package semantics

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// The source proof keeps length checking separate from the private record
// representation. Only a closed source world can construct this representation;
// an interface, raw export, or callback cannot supply unproved array storage.
func prepareOwnedStringFixedArraysV10(
	world *module.World, opt *CheckOptions,
) (*module.World, error) {
	if !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	proof := stringFixedArrayProofV10{
		functions: map[string]*frontend.FuncDecl{}, returns: map[string]string{},
		params: map[string][]string{}, fields: map[string]map[string]string{},
		globals: map[string]string{}, signatures: map[string]FuncSig{},
		frames: map[string]bool{},
	}
	selected := false
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		resolve := func(ref frontend.TypeRef) string {
			name, _ := resolveTypeName(&ref, file.Module, imports)
			return name
		}
		for _, decl := range file.Structs {
			name := qualifiedName(file.Module, decl.Name)
			proof.fields[name] = map[string]string{}
			for _, field := range decl.Fields {
				proof.fields[name][field.Name] = resolve(field.Type)
			}
		}
		for _, fn := range file.Funcs {
			name := checkedFuncFullName(file.Module, fn)
			proof.functions[name], proof.returns[name] = fn, resolve(fn.ReturnType)
			sig, err := buildDeclaredFuncSig(name, funcSigSpec{
				ReturnType:        proof.returns[name],
				ReturnRegionParam: regionNone, ReturnResourceParam: regionNone,
			}, nil)
			if err != nil {
				return nil, err
			}
			proof.signatures[name] = sig
			for _, param := range fn.Params {
				proof.params[name] = append(proof.params[name], resolve(param.Type))
			}
		}
		for _, global := range file.Globals {
			proof.globals[qualifiedName(file.Module, global.Name)] = resolve(global.Type)
		}
		_, err = cloneStringArrayNodesV10(file, func(ref frontend.TypeRef) (frontend.TypeRef, error) {
			if ref.Kind == frontend.TypeRefArray && ref.Elem != nil && resolve(*ref.Elem) == "str" {
				selected = true
				if ref.Len <= 0 {
					return ref, stringArrayErrorV10(ref.At, "length must be a positive constant")
				}
			}
			if ref.Kind == frontend.TypeRefFunction && stringArrayRefV10(ref, resolve) {
				return ref, stringArrayErrorV10(ref.At,
					"callback transport requires an authenticated fixed-length release ABI")
			}
			if ref.Kind != frontend.TypeRefArray && ref.Kind != frontend.TypeRefNamed &&
				stringArrayRefV10(ref, resolve) {
				return ref, stringArrayErrorV10(ref.At,
					"nested or guarded array storage requires a fixed-length element proof")
			}
			for _, arg := range ref.TypeArgs {
				if stringArrayRefV10(arg, resolve) {
					return ref, stringArrayErrorV10(ref.At,
						"generic array transport requires a fixed-length instantiation proof")
				}
			}
			return ref, nil
		})
		if err != nil {
			return nil, err
		}
	}
	if !selected {
		return world, nil
	}
	if !opt.RequireMain {
		return nil, stringArrayErrorV10(frontend.Position{},
			"record transport requires a closed executable source world")
	}
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		proof.module, proof.imports = file.Module, imports
		_, err = cloneStringArrayNodesV10(file, func(ref frontend.TypeRef) (frontend.TypeRef, error) {
			if ref.Kind == frontend.TypeRefFunction || ref.Kind == frontend.TypeRefOptional {
				for _, child := range ref.Params {
					name, _ := resolveTypeName(&child, file.Module, imports)
					if proof.contains(name, map[string]bool{}) {
						return ref, stringArrayErrorV10(ref.At,
							"callback or guarded array carrier requires a fixed-length ABI proof")
					}
				}
				for _, child := range []*frontend.TypeRef{ref.Elem, ref.Return} {
					if child == nil {
						continue
					}
					name, _ := resolveTypeName(child, file.Module, imports)
					if proof.contains(name, map[string]bool{}) {
						return ref, stringArrayErrorV10(ref.At,
							"callback or guarded array carrier requires a fixed-length ABI proof")
					}
				}
			}
			return ref, nil
		})
		if err != nil {
			return nil, err
		}
		for _, decl := range []any{file.Enums, file.Actors, file.States, file.Views,
			file.Protocols, file.Extensions, file.Impls, file.Tests} {
			_, err := cloneStringArrayNodesV10(decl,
				func(ref frontend.TypeRef) (frontend.TypeRef, error) {
					name, _ := resolveTypeName(&ref, file.Module, imports)
					if proof.contains(name, map[string]bool{}) {
						return ref, stringArrayErrorV10(ref.At,
							"this declaration requires a separate fixed-length storage proof")
					}
					return ref, nil
				})
			if err != nil {
				return nil, err
			}
		}
		if file.InterfaceHash != "" || world.InterfaceModules[file.Module] {
			for _, fn := range file.Funcs {
				if proof.functionArray(checkedFuncFullName(file.Module, fn)) {
					return nil, stringArrayErrorV10(fn.Pos,
						"interface storage cannot prove fixed-length String records")
				}
			}
		}
		for _, global := range file.Globals {
			name := proof.globals[qualifiedName(file.Module, global.Name)]
			if stringArrayTypeV10(name) {
				if file.Module != world.EntryModule {
					return nil, stringArrayErrorV10(global.At,
						"non-entry global requires a cross-module process-root release proof")
				}
				if global.Init == nil {
					return nil, stringArrayErrorV10(global.At,
						"runtime records require an exact initializer; image storage stays separate")
				}
			}
			if err := proof.expression(global.Init, nil); err != nil {
				return nil, err
			}
			if err := proof.expected(global.Init, name, nil); err != nil {
				return nil, err
			}
		}
		for _, fn := range file.Funcs {
			name := checkedFuncFullName(file.Module, fn)
			proof.frame = name
			proof.frames[name] = proof.functionArray(name)
			if fn.ExportName != "" && proof.functionArray(name) {
				return nil, stringArrayErrorV10(fn.Pos,
					"raw export requires an authenticated fixed-length release ABI")
			}
			locals := map[string]string{}
			for i, param := range fn.Params {
				locals[param.Name] = proof.params[name][i]
			}
			if err := proof.block(fn.Body, locals, proof.returns[name]); err != nil {
				return nil, err
			}
			if proof.frames[name] && (fn.Async || fn.Closure) {
				return nil, stringArrayErrorV10(fn.Pos,
					"suspension or closure storage requires a fixed-length frame proof")
			}
		}
	}
	result := *world
	result.Files = append([]*frontend.FileAST(nil), world.Files...)
	result.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		result.ByModule[name] = file
	}
	for i, file := range world.Files {
		imports, _ := collectImportAliases(file)
		copy, err := cloneStringArrayNodesV10(file, func(ref frontend.TypeRef) (frontend.TypeRef, error) {
			if ref.Kind == frontend.TypeRefArray && ref.Elem != nil {
				name, _ := resolveTypeName(ref.Elem, file.Module, imports)
				if name == "str" {
					ref.Kind, ref.Len = frontend.TypeRefSlice, 0
				}
			}
			return ref, nil
		})
		if err != nil {
			return nil, err
		}
		result.Files[i] = copy.(*frontend.FileAST)
		proof.module, proof.imports = file.Module, imports
		for _, fn := range result.Files[i].Funcs {
			body, err := rewriteGlobalNodesV7(fn.Body, proof.recordConstructor)
			if err != nil {
				return nil, err
			}
			fn.Body = body.([]frontend.Stmt)
		}
		for _, global := range result.Files[i].Globals {
			value, err := rewriteGlobalNodesV7(global.Init, proof.recordConstructor)
			if err != nil {
				return nil, err
			}
			if value != nil {
				global.Init = value.(frontend.Expr)
			}
		}
		result.ByModule[file.Module] = result.Files[i]
	}
	opt.CachedFunctions, opt.CachedFuncSigs = nil, nil
	opt.ownedStringArrayFramesV10 = proof.frames
	return &result, nil
}

type stringFixedArrayProofV10 struct {
	module     string
	imports    map[string]string
	functions  map[string]*frontend.FuncDecl
	returns    map[string]string
	params     map[string][]string
	fields     map[string]map[string]string
	globals    map[string]string
	signatures map[string]FuncSig
	frames     map[string]bool
	frame      string
}

func stringArrayErrorV10(at frontend.Position, text string) error {
	return ownershipDiagnosticf(at, "fixed owned String array V10: %s", text)
}

func stringArrayTypeV10(name string) bool {
	_, elem, array := parseArrayTypeName(name)
	return array && elem == "str"
}

func stringArrayRefV10(ref frontend.TypeRef, resolve func(frontend.TypeRef) string) bool {
	if stringArrayTypeV10(resolve(ref)) {
		return true
	}
	if ref.Elem != nil && stringArrayRefV10(*ref.Elem, resolve) ||
		ref.Return != nil && stringArrayRefV10(*ref.Return, resolve) {
		return true
	}
	for _, child := range append(append([]frontend.TypeRef(nil), ref.Params...), ref.TypeArgs...) {
		if stringArrayRefV10(child, resolve) {
			return true
		}
	}
	return false
}

func (p *stringFixedArrayProofV10) functionArray(name string) bool {
	if p.contains(p.returns[name], map[string]bool{}) {
		return true
	}
	for _, param := range p.params[name] {
		if p.contains(param, map[string]bool{}) {
			return true
		}
	}
	return false
}

func (p *stringFixedArrayProofV10) contains(name string, active map[string]bool) bool {
	if stringArrayTypeV10(name) {
		return true
	}
	if active[name] {
		return false
	}
	active[name] = true
	defer delete(active, name)
	if elem, optional := optionalElemName(name); optional {
		return p.contains(elem, active)
	}
	if elem, slice := sliceElemName(name); slice {
		return p.contains(elem, active)
	}
	for _, field := range p.fields[name] {
		if p.contains(field, active) {
			return true
		}
	}
	return false
}

func (p *stringFixedArrayProofV10) constructor(call *frontend.CallExpr) string {
	ref := frontend.TypeRef{At: call.At, Kind: frontend.TypeRefNamed, Name: call.Name}
	name, _ := resolveTypeName(&ref, p.module, p.imports)
	if p.fields[name] != nil {
		return name
	}
	return ""
}

// The parser cannot recognize an imported source struct before loading its
// declaration. Materialize that exact named constructor on the private copy,
// so the ordinary aggregate-field checker proves its collection owner moves.
func (p *stringFixedArrayProofV10) recordConstructor(node any) (any, error) {
	call, direct := node.(*frontend.CallExpr)
	if !direct {
		return node, nil
	}
	name := p.constructor(call)
	if !p.contains(name, map[string]bool{}) {
		return node, nil
	}
	if len(call.ArgLabels) != len(call.Args) || len(call.TypeArgs) != 0 {
		return nil, stringArrayErrorV10(call.At,
			"array aggregate construction requires exact named source fields")
	}
	literal := &frontend.StructLitExpr{
		At: call.At, Type: typeRefFromGenericTypeName(call.At, name),
	}
	for i, arg := range call.Args {
		literal.Fields = append(literal.Fields, frontend.StructFieldInit{
			At: arg.Pos(), Name: call.ArgLabels[i], Value: arg,
		})
	}
	return literal, nil
}

func (p *stringFixedArrayProofV10) callee(call *frontend.CallExpr) string {
	name, _ := resolveCheckedCallName(call.Name, p.signatures, p.module, p.imports, call.At)
	return name
}

func (p *stringFixedArrayProofV10) typeOf(expr frontend.Expr, locals map[string]string) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		if name := locals[value.Name]; name != "" {
			return name
		}
		return p.globals[qualifiedName(p.module, value.Name)]
	case *frontend.FieldAccessExpr:
		return p.fields[p.typeOf(value.Base, locals)][value.Field]
	case *frontend.IndexExpr:
		base := p.typeOf(value.Base, locals)
		if _, elem, array := parseArrayTypeName(base); array {
			return elem
		}
		elem, _ := sliceElemName(base)
		return elem
	case *frontend.CallExpr:
		if collectionNewBuiltinV1(value.Name) && len(value.TypeArgs) == 1 {
			elem, _ := resolveTypeName(&value.TypeArgs[0], p.module, p.imports)
			return "[]" + elem
		}
		if name := p.constructor(value); name != "" {
			return name
		}
		return p.returns[p.callee(value)]
	case *frontend.TryExpr:
		return p.typeOf(value.X, locals)
	case *frontend.AwaitExpr:
		return p.typeOf(value.X, locals)
	case *frontend.CatchExpr:
		return p.typeOf(value.Call, locals)
	case *frontend.MatchExpr:
		for _, arm := range value.Cases {
			if name := p.typeOf(arm.Value, locals); name != "" {
				return name
			}
		}
	case *frontend.StructLitExpr:
		name, _ := resolveTypeName(&value.Type, p.module, p.imports)
		return name
	}
	return ""
}

func (p *stringFixedArrayProofV10) expected(
	expr frontend.Expr, expected string, locals map[string]string,
) error {
	actual := p.typeOf(expr, locals)
	if stringArrayTypeV10(expected) {
		if actual == expected {
			return nil
		}
		length, _, _ := parseArrayTypeName(expected)
		if call, direct := expr.(*frontend.CallExpr); direct {
			array := globalFixedArrayV8{
				ref: typeRefFromGenericTypeName(call.At, expected), elem: "str",
			}
			if _, err := fixedArrayBirthV8(array, call, call.At, p.module, p.imports); err == nil {
				return nil
			}
		}
		at := frontend.Position{}
		if expr != nil {
			at = expr.Pos()
		}
		return stringArrayErrorV10(at, fmt.Sprintf(
			"expected exact [%d]String source or collection_new<String>(%d) with exact length",
			length, length))
	}
	if stringArrayTypeV10(actual) {
		return stringArrayErrorV10(expr.Pos(),
			"array transport requires the same source length and element type")
	}
	return nil
}

func (p *stringFixedArrayProofV10) expression(expr frontend.Expr, locals map[string]string) error {
	_, err := rewriteGlobalNodesV7(expr, func(node any) (any, error) {
		if expr, ok := node.(frontend.Expr); ok &&
			p.contains(p.typeOf(expr, locals), map[string]bool{}) {
			p.frames[p.frame] = true
		}
		switch value := node.(type) {
		case *frontend.IdentExpr:
			name := p.callee(&frontend.CallExpr{At: value.At, Name: value.Name})
			if p.functionArray(name) {
				return nil, stringArrayErrorV10(value.At,
					"callback transport requires an authenticated fixed-length release ABI")
			}
		case *frontend.CallExpr:
			if name := p.constructor(value); name != "" {
				for i, arg := range value.Args {
					if i >= len(value.ArgLabels) {
						return nil, stringArrayErrorV10(value.At,
							"array aggregate construction requires exact named fields")
					}
					if err := p.expected(arg, p.fields[name][value.ArgLabels[i]], locals); err != nil {
						return nil, err
					}
				}
				return node, nil
			}
			name := p.callee(value)
			decl := p.functions[name]
			for i, arg := range value.Args {
				index := fixedArrayParamIndexV8(value, decl, i)
				if index >= 0 {
					if err := p.expected(arg, p.params[name][index], locals); err != nil {
						return nil, err
					}
				} else if stringArrayTypeV10(p.typeOf(arg, locals)) {
					return nil, stringArrayErrorV10(arg.Pos(),
						"array argument requires a checked source function with the exact type")
				}
			}
		case *frontend.StructLitExpr:
			name := p.typeOf(value, locals)
			for _, field := range value.Fields {
				if err := p.expected(field.Value, p.fields[name][field.Name], locals); err != nil {
					return nil, err
				}
			}
		case *frontend.FieldAccessExpr:
			if value.Field == "ptr" && stringArrayTypeV10(p.typeOf(value.Base, locals)) {
				return nil, stringArrayErrorV10(value.At,
					"raw pointer exposure cannot carry fixed-length record authority")
			}
		case *frontend.CatchExpr, *frontend.MatchExpr:
			if p.contains(p.typeOf(node.(frontend.Expr), locals), map[string]bool{}) {
				return nil, stringArrayErrorV10(node.(frontend.Expr).Pos(),
					"branch-born array requires a fixed-length join proof")
			}
		case *frontend.BinaryExpr:
			if stringArrayTypeV10(p.typeOf(value.Left, locals)) ||
				stringArrayTypeV10(p.typeOf(value.Right, locals)) {
				return nil, stringArrayErrorV10(value.At,
					"array header operators require a fixed-length value proof")
			}
		case *frontend.ClosureExpr:
			if value.Decl != nil {
				_, err := rewriteGlobalNodesV7(value.Decl.Body, func(child any) (any, error) {
					if expr, ok := child.(frontend.Expr); ok &&
						p.contains(p.typeOf(expr, locals), map[string]bool{}) {
						return nil, stringArrayErrorV10(value.At,
							"closure capture requires a fixed-length frame proof")
					}
					return child, nil
				})
				if err != nil {
					return nil, err
				}
			}
		}
		return node, nil
	})
	return err
}

func (p *stringFixedArrayProofV10) block(
	stmts []frontend.Stmt, incoming map[string]string, result string,
) error {
	locals := make(map[string]string, len(incoming))
	for name, typ := range incoming {
		locals[name] = typ
	}
	for _, stmt := range stmts {
		var value frontend.Expr
		var expected string
		var bodies [][]frontend.Stmt
		binding := ""
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			value = s.Value
			expected, _ = resolveTypeName(&s.Type, p.module, p.imports)
			if expected == "" {
				expected = p.typeOf(value, locals)
			}
			binding = s.Name
		case *frontend.AssignStmt:
			value, expected = s.Value, p.typeOf(s.Target, locals)
			if field, direct := s.Target.(*frontend.FieldAccessExpr); direct &&
				stringArrayTypeV10(p.typeOf(field.Base, locals)) {
				return stringArrayErrorV10(s.At, "fixed array headers are immutable")
			}
		case *frontend.ReturnStmt:
			value, expected = s.Value, result
		case *frontend.ExprStmt:
			value = s.Expr
		case *frontend.ThrowStmt:
			value = s.Value
			if stringArrayTypeV10(p.typeOf(value, locals)) {
				return stringArrayErrorV10(s.At, "owned array errors require an error release ABI")
			}
		case *frontend.PrintStmt:
			value = s.Value
		case *frontend.DropStmt:
			value = s.Value
			name := p.typeOf(value, locals)
			if !stringArrayTypeV10(name) && p.contains(name, map[string]bool{}) {
				return stringArrayErrorV10(s.At,
					"explicit aggregate array drop requires a collection-field release proof; "+
						"use frame cleanup")
			}
		case *frontend.DeferStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.IfStmt:
			value, bodies = s.Cond, [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.IfLetStmt:
			value, bodies = s.Value, [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.WhileStmt:
			value, bodies = s.Cond, [][]frontend.Stmt{s.Body}
		case *frontend.ForRangeStmt:
			value, bodies = s.Iterable, [][]frontend.Stmt{s.Body}
			for _, bound := range []frontend.Expr{s.Start, s.End} {
				if err := p.expression(bound, locals); err != nil {
					return err
				}
			}
		case *frontend.UnsafeStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.IslandStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.MatchStmt:
			value = s.Value
			for _, arm := range s.Cases {
				if err := p.expression(arm.Guard, locals); err != nil {
					return err
				}
				bodies = append(bodies, arm.Body)
			}
		}
		if err := p.expression(value, locals); err != nil {
			return err
		}
		if expected != "" {
			p.frames[p.frame] = p.frames[p.frame] || p.contains(expected, map[string]bool{})
			if err := p.expected(value, expected, locals); err != nil {
				return err
			}
		}
		if binding != "" {
			locals[binding] = expected
		}
		for _, body := range bodies {
			if err := p.block(body, locals, result); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateOwnedStringArrayContractsV10(
	program *CheckedProgram, frames map[string]bool,
) error {
	for _, fn := range program.Funcs {
		if !frames[fn.Name] || !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		if reason := program.FuncSigs[fn.Name].ReleaseLifecycleUnsupported; reason != "" {
			return stringArrayErrorV10(fn.Decl.Pos,
				"checked record release proof is unavailable: "+reason)
		}
	}
	return nil
}

// Copy declarations and type references as well as expressions. No frontend
// wire field is added or changed; the source file and its source bytes stay intact.
func cloneStringArrayNodesV10(
	input any, visit func(frontend.TypeRef) (frontend.TypeRef, error),
) (any, error) {
	refType := reflect.TypeOf(frontend.TypeRef{})
	var clone func(reflect.Value) (reflect.Value, error)
	clone = func(value reflect.Value) (reflect.Value, error) {
		if !value.IsValid() {
			return value, nil
		}
		switch value.Kind() {
		case reflect.Pointer, reflect.Interface:
			if value.IsNil() {
				return value, nil
			}
			child, err := clone(value.Elem())
			if err != nil {
				return reflect.Value{}, err
			}
			if value.Kind() == reflect.Interface {
				copy := reflect.New(value.Type()).Elem()
				copy.Set(child)
				return copy, nil
			}
			copy := reflect.New(value.Type().Elem())
			copy.Elem().Set(child)
			return copy, nil
		case reflect.Struct:
			copy := reflect.New(value.Type()).Elem()
			copy.Set(value)
			for i := 0; i < value.NumField(); i++ {
				if copy.Field(i).CanSet() {
					child, err := clone(value.Field(i))
					if err != nil {
						return reflect.Value{}, err
					}
					copy.Field(i).Set(child)
				}
			}
			if value.Type() == refType {
				ref, err := visit(copy.Interface().(frontend.TypeRef))
				return reflect.ValueOf(ref), err
			}
			return copy, nil
		case reflect.Slice:
			if value.IsNil() {
				return value, nil
			}
			copy := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
			for i := 0; i < value.Len(); i++ {
				child, err := clone(value.Index(i))
				if err != nil {
					return reflect.Value{}, err
				}
				copy.Index(i).Set(child)
			}
			return copy, nil
		default:
			return value, nil
		}
	}
	copy, err := clone(reflect.ValueOf(input))
	if err != nil {
		return nil, err
	}
	return copy.Interface(), nil
}

func qualifiedName(module, name string) string {
	if module == "" || strings.HasPrefix(name, module+".") {
		return name
	}
	return module + "." + name
}
