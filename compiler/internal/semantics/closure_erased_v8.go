package semantics

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// The erased ABI is a closed-world tagged environment. The tag selects both
// invocation and the existing authenticated enum release descriptor. No raw
// destructor address or unchecked indirect call enters the memory pipeline.
type closureErasedV8 struct {
	groups     map[string]*closureErasedGroupV8
	fields     map[string]map[string]frontend.TypeRef
	fieldsUsed map[string]bool
	params     map[*frontend.FuncDecl]map[int]*closureEnvironmentV7
}

type closureErasedGroupV8 struct {
	env     *closureEnvironmentV7
	decl    *frontend.EnumDecl
	targets []*frontend.FuncDecl
	padding []int
	blocked bool
}

// closureReservedNameV8 reports whether a dot-separated part of the name
// starts with the closure namespace. The namespace holds no dot, so a part
// starts with it exactly when the name does or when it follows a dot.
func closureReservedNameV8(name string) bool {
	return strings.HasPrefix(name, closureNamespaceV7) ||
		strings.Contains(name, "."+closureNamespaceV7)
}

func rejectClosureInternalReferencesV8(file *frontend.FileAST) error {
	seen := map[uintptr]bool{}
	var walk func(reflect.Value) error
	walk = func(value reflect.Value) error {
		if !value.IsValid() {
			return nil
		}
		if (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) && value.IsNil() {
			return nil
		}
		if value.CanInterface() {
			var name string
			var at frontend.Position
			switch node := value.Interface().(type) {
			case frontend.TypeRef:
				name, at = node.Name, node.At
			case *frontend.IdentExpr:
				name, at = node.Name, node.At
			case *frontend.CallExpr:
				name, at = node.Name, node.At
			case *frontend.LetStmt:
				name, at = node.Name, node.At
			}
			if closureReservedNameV8(name) {
				return lifetimeDiagnosticf(at, "the managed closure namespace is reserved for compiler proofs")
			}
		}
		switch value.Kind() {
		case reflect.Pointer:
			if value.IsNil() || seen[value.Pointer()] {
				return nil
			}
			seen[value.Pointer()] = true
			return walk(value.Elem())
		case reflect.Interface:
			if !value.IsNil() {
				return walk(value.Elem())
			}
		case reflect.Struct:
			for i := 0; i < value.NumField(); i++ {
				if err := walk(value.Field(i)); err != nil {
					return err
				}
			}
		case reflect.Slice:
			for i := 0; i < value.Len(); i++ {
				if err := walk(value.Index(i)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(reflect.ValueOf(file))
}

func (p *closureProgramV7) discoverErasedClosuresV8() {
	p.erased = &closureErasedV8{groups: map[string]*closureErasedGroupV8{},
		fields:     map[string]map[string]frontend.TypeRef{},
		fieldsUsed: map[string]bool{},
		params:     map[*frontend.FuncDecl]map[int]*closureEnvironmentV7{}}
	for _, file := range p.world.Files {
		for _, decl := range file.Structs {
			fields := map[string]frontend.TypeRef{}
			for _, field := range decl.Fields {
				fields[field.Name] = field.Type
			}
			p.erased.fields[qualifyName(file.Module, decl.Name)] = fields
		}
	}
	for _, file := range p.world.Files {
		for _, fn := range file.Funcs {
			if fn.Closure {
				continue
			}
			c := &closureContextV7{program: p, file: file, fn: fn, result: fn.ReturnType,
				locals: map[string]closureLocalV7{}}
			for _, param := range fn.Params {
				c.locals[param.Name] = closureLocalV7{typ: param.Type, owned: param.Ownership == "consume"}
			}
			c.discoverErasedStatementsV8(fn.Body)
		}
	}
	p.discoverClosureCollectionSignaturesV14()
}

func (c *closureContextV7) discoverErasedStatementsV8(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			c.discoverErasedExpressionV8(s.Value, s.Type)
			typ := s.Type
			if typ.Name == "" && typ.Kind == frontend.TypeRefNamed {
				typ = c.inferType(s.Value)
			}
			c.locals[s.Name] = closureLocalV7{typ: typ, owned: c.ownedSource(s.Value, typ)}
		case *frontend.ReturnStmt:
			c.discoverErasedExpressionV8(s.Value, c.result)
		case *frontend.IfStmt:
			c.branch().discoverErasedStatementsV8(s.Then)
			c.branch().discoverErasedStatementsV8(s.Else)
		case *frontend.WhileStmt:
			c.branch().discoverErasedStatementsV8(s.Body)
		case *frontend.ForRangeStmt:
			c.branch().discoverErasedStatementsV8(s.Body)
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				c.branch().discoverErasedStatementsV8(arm.Body)
			}
		case *frontend.UnsafeStmt:
			c.branch().discoverErasedStatementsV8(s.Body)
		}
	}
}

func (c *closureContextV7) discoverErasedExpressionV8(
	expr frontend.Expr, signature frontend.TypeRef,
) {
	if value, ok := expr.(*frontend.StructLitExpr); ok {
		for _, field := range value.Fields {
			c.discoverErasedExpressionV8(field.Value, c.erasedStructFieldsV8(value.Type)[field.Name])
		}
		return
	}
	closure, ok := expr.(*frontend.ClosureExpr)
	if !ok || signature.Kind != frontend.TypeRefFunction || closure.Decl == nil {
		return
	}
	managed := c.needsEnvironment(closure) || closureSignatureNeedsReleaseV7(signature) ||
		(signature.ReturnOwnership == "borrow" && signature.Return != nil &&
			closureResourceTypeV7(*signature.Return))
	if !managed {
		return
	}
	key, err := c.erasedKeyV8(signature)
	if err != nil {
		return // The normal signature check retains its precise diagnostic.
	}
	group := c.program.erased.groups[key]
	if group == nil {
		name := fmt.Sprintf("%serased_%x", closureNamespaceV7, sha256.Sum256([]byte(key)))
		name = name[:len(closureNamespaceV7)+7+24]
		group = &closureErasedGroupV8{
			env: &closureEnvironmentV7{file: c.file, typeName: name,
				invoke: name + "_dispatch", signature: signature},
			decl: &frontend.EnumDecl{At: closure.At, Name: name, Public: true},
		}
		c.program.erased.groups[key] = group
		placeholder := &frontend.FuncDecl{Name: group.env.invoke,
			ReturnType: *signature.Return, ReturnOwnership: signature.ReturnOwnership,
			Public: true, Synthetic: true,
		}
		c.program.functions[closureEnvironmentInvokeV8(group.env)] = placeholder
		c.program.files[placeholder] = c.file
	}
	// A mixed owned/borrowed erased carrier needs per-instance field authority.
	// Keep the proved closed-target representation for this entire signature.
	for name := range c.capturePositions(closure) {
		local := c.locals[name]
		managedResource := c.closureManagedCaptureV12(local.typ)
		islandCapture := c.closureCaptureContainsIslandV12(local.typ, map[string]bool{})
		group.env.islandCapture = group.env.islandCapture || islandCapture
		group.blocked = group.blocked || islandCapture
		if managedResource && !local.owned {
			group.blocked = true
		}
		group.env.owned = group.env.owned || managedResource && local.owned
	}
	c.blockNestedClosureGroupsV12(closure, group)
}

func (c *closureContextV7) erasedKeyV8(ref frontend.TypeRef) (string, error) {
	params, result, effects, err := functionTypeRefSignatureAndEffects(
		ref, c.file.Module, closureImportsV7(c.file))
	if err != nil {
		return "", err
	}
	throws, err := functionTypeRefThrowsType(ref, c.file.Module, closureImportsV7(c.file))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%q/%q/%q/%q/%q/%q", params, result, effects, throws,
		functionTypeRefParamOwnership(ref), ref.ReturnOwnership), nil
}

func (c *closureContextV7) erasedGroupV8(ref frontend.TypeRef) *closureErasedGroupV8 {
	if c.program.erased == nil || ref.Kind != frontend.TypeRefFunction {
		return nil
	}
	key, err := c.erasedKeyV8(ref)
	if err != nil {
		return nil
	}
	group := c.program.erased.groups[key]
	if group != nil && !group.blocked {
		return group
	}
	return nil
}

func closureEnvironmentRefV8(env *closureEnvironmentV7, at frontend.Position) frontend.TypeRef {
	return frontend.TypeRef{At: at, Name: qualifyName(env.file.Module, env.typeName)}
}

func closureEnvironmentInvokeV8(env *closureEnvironmentV7) string {
	return qualifyName(env.file.Module, env.invoke)
}

func closureSameEnvironmentV8(a, b *closureEnvironmentV7) bool {
	return a == b || (a != nil && b != nil && a.file.Module == b.file.Module &&
		a.typeName == b.typeName)
}

// Convert the concrete capture fields to one variant in the erased carrier.
// Capture parameters of the exact target are all borrowed; only the carrier
// owns the payload. Existing call and release validators authenticate both.
func (c *closureContextV7) eraseClosureV8(
	value *frontend.StructLitExpr, env *closureEnvironmentV7, invoke *frontend.FuncDecl,
) (frontend.Expr, *closureEnvironmentV7, bool) {
	group := c.erasedGroupV8(env.signature)
	if group == nil || env.borrowedResources {
		return value, env, false
	}
	variant := env.typeName
	// The predecessor IR authenticates incoming owners by their storage slot.
	// Give each variant a disjoint capture window; inactive cases retain their
	// tag guards. This preserves that validator instead of merging overlapped
	// union owner slots. Sixteen supported captures occupy at most 32 slots.
	padding := 0
	if len(env.captures) != 0 {
		padding = 32 * len(group.targets)
	}
	payload := make([]frontend.TypeRef, padding+len(env.captures))
	args := make([]frontend.Expr, padding+len(env.captures))
	for i := 0; i < padding; i++ {
		payload[i] = frontend.TypeRef{At: value.At, Name: "i32"}
		args[i] = &frontend.NumberExpr{At: value.At, Literal: frontend.IntegerLiteralV1{BaseU8: 10}}
	}
	params := make([]frontend.ParamDecl, len(env.captures))
	for i, capture := range env.captures {
		payload[padding+i], args[padding+i] = capture.Type, value.Fields[i].Value
		mode := ""
		if c.closureManagedCaptureV12(capture.Type) {
			mode = "borrow"
		}
		params[i] = frontend.ParamDecl{
			At: capture.At, Name: capture.Name, Type: capture.Type, Ownership: mode,
		}
	}
	invoke.Params = append(params, invoke.Params[1:]...)
	invoke.Body = invoke.Body[len(env.captures):]
	invoke.Public = true
	group.decl.Cases = append(group.decl.Cases, frontend.EnumCaseDecl{
		At: value.At, Name: variant, Payload: payload, HasPayload: len(payload) != 0})
	group.targets = append(group.targets, invoke)
	group.padding = append(group.padding, padding)
	if len(args) == 0 {
		return &frontend.FieldAccessExpr{At: value.At,
			Base: &frontend.IdentExpr{At: value.At,
				Name: qualifyName(group.env.file.Module, group.env.typeName)}, Field: variant}, group.env, true
	}
	return &frontend.CallExpr{At: value.At,
		Name: qualifyName(group.env.file.Module, group.env.typeName) + "." + variant,
		Args: args,
	}, group.env, true
}

func (p *closureProgramV7) finishErasedClosuresV8() error {
	if p.erased == nil {
		return nil
	}
	if err := p.refuseUnprovedClosureStorageV10(); err != nil {
		return err
	}
	if err := p.refuseClosureStorageBoundariesV12(); err != nil {
		return err
	}
	p.normalizeClosureFieldsV10()
	if err := p.normalizeClosureStorageV12(); err != nil {
		return err
	}
	keys := make([]string, 0, len(p.erased.groups))
	for key := range p.erased.groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group := p.erased.groups[key]
		if group.blocked || len(group.targets) == 0 {
			continue
		}
		file, env := group.env.file, group.env
		file.Enums = append(file.Enums, group.decl)
		at := group.decl.At
		invoke := &frontend.FuncDecl{Pos: at, Name: env.invoke, Public: true, Synthetic: true,
			ReturnType: *env.signature.Return, ReturnOwnership: env.signature.ReturnOwnership,
			Uses: append([]string(nil), env.signature.Uses...)}
		if env.signature.Throws != nil {
			invoke.HasThrows = true
			invoke.Throws = *env.signature.Throws
		}
		invoke.Params = []frontend.ParamDecl{{At: at, Name: "__v7_closure_environment",
			Type: closureEnvironmentRefV8(env, at), Ownership: "borrow"}}
		for i, typ := range env.signature.Params {
			mode := ""
			if i < len(env.signature.ParamOwnership) {
				mode = env.signature.ParamOwnership[i]
			}
			invoke.Params = append(invoke.Params, frontend.ParamDecl{At: at,
				Name: fmt.Sprintf("__v8_argument_%d", i), Type: typ, Ownership: mode})
		}
		match := &frontend.MatchStmt{At: at,
			Value: &frontend.IdentExpr{At: at, Name: "__v7_closure_environment"}}
		for i, variant := range group.decl.Cases {
			pattern := &frontend.EnumCasePatternExpr{At: at,
				TypeName: group.decl.Name, CaseName: variant.Name, HasPayload: variant.HasPayload}
			call := &frontend.CallExpr{At: at,
				Name: qualifyName(p.files[group.targets[i]].Module, group.targets[i].Name)}
			for j := range variant.Payload {
				name := fmt.Sprintf("__v8_capture_%d_%d", i, j)
				pattern.Bindings = append(pattern.Bindings, name)
				if j >= group.padding[i] {
					call.Args = append(call.Args, &frontend.IdentExpr{At: at, Name: name})
				}
			}
			for _, param := range invoke.Params[1:] {
				call.Args = append(call.Args, &frontend.IdentExpr{At: at, Name: param.Name})
			}
			match.Cases = append(match.Cases, frontend.MatchCase{At: at,
				Pattern: pattern, Body: []frontend.Stmt{&frontend.ReturnStmt{At: at, Value: call}}})
		}
		invoke.Body = []frontend.Stmt{match}
		p.generated[file] = append(p.generated[file], invoke)
	}
	return nil
}

func (c *closureContextV7) erasedParametersV8(fn *frontend.FuncDecl) map[int]*closureEnvironmentV7 {
	if params, known := c.program.erased.params[fn]; known {
		return params
	}
	params := map[int]*closureEnvironmentV7{}
	if c.program.world.InterfaceModules[c.file.Module] || c.file.InterfaceHash != "" ||
		fn.SurfaceTextIntrinsic != "" {
		c.program.erased.params[fn] = params
		return params
	}
	for i, param := range fn.Params {
		if group := c.erasedGroupV8(param.Type); group != nil {
			params[i] = group.env
		}
	}
	c.program.erased.params[fn] = params
	return params
}

func (c *closureContextV7) closureSourceBoundaryV8(
	file *frontend.FileAST, fn *frontend.FuncDecl,
) bool {
	return !c.program.world.InterfaceModules[file.Module] && file.InterfaceHash == "" &&
		fn.SurfaceTextIntrinsic == ""
}

func (c *closureContextV7) erasedCallV8(fn *frontend.FuncDecl,
	call *frontend.CallExpr, args map[int]*closureEnvironmentV7) (bool, *closureEnvironmentV7, error) {
	file := c.program.files[fn]
	context := &closureContextV7{program: c.program, file: file}
	params := context.erasedParametersV8(fn)
	if len(params) == 0 {
		return false, nil, nil
	}
	if fn.Async || len(fn.TypeParams) != 0 || len(call.Args) != len(fn.Params) {
		return true, nil, lifetimeDiagnosticf(call.At,
			"erased closure calls require a synchronous nongeneric exact argument list")
	}
	for i, param := range fn.Params {
		if env := params[i]; env != nil {
			if !closureSameEnvironmentV8(env, args[i]) {
				return true, nil, lifetimeDiagnosticf(call.At,
					"erased closure argument '%s' needs a proved signature carrier", param.Name)
			}
			if param.Ownership != "borrow" && param.Ownership != "consume" {
				return true, nil, lifetimeDiagnosticf(call.At,
					"erased closure parameter '%s' requires explicit borrow or consume", param.Name)
			}
		} else if args[i] != nil {
			return true, nil, lifetimeDiagnosticf(call.At,
				"erased closure passed to a non-function parameter")
		}
		if err := c.consumeArgument(call.Args[i], param.Ownership, call.At); err != nil {
			return true, nil, err
		}
		if params[i] != nil && param.Ownership == "consume" {
			if id, ok := call.Args[i].(*frontend.IdentExpr); ok {
				local := c.locals[id.Name]
				local.unavailable = true
				c.locals[id.Name] = local
			}
		}
	}
	env, err := c.program.function(file, fn, params)
	return true, env, err
}

func (c *closureContextV7) erasedStructFieldsV8(ref frontend.TypeRef) map[string]frontend.TypeRef {
	name, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
	if err != nil || c.program.erased == nil {
		return nil
	}
	return c.program.erased.fields[name]
}

func (c *closureContextV7) erasedFieldV8(expr frontend.Expr) *closureEnvironmentV7 {
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok {
		return nil
	}
	ref := c.erasedStructFieldsV8(c.inferType(field.Base))[field.Field]
	if group := c.erasedGroupV8(ref); group != nil {
		c.markClosureStorageUsedV10(c.inferType(field.Base))
		return group.env
	}
	return nil
}

func (c *closureContextV7) erasedStorageV8(expr frontend.Expr) (bool, error) {
	value, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return false, nil
	}
	fields := c.erasedStructFieldsV8(value.Type)
	for _, field := range value.Fields {
		signature := fields[field.Name]
		if group := c.erasedGroupV8(signature); group != nil {
			if err := c.storeClosureFieldV10(value, field.Name, signature, group.env); err != nil {
				return true, err
			}
		} else if _, err := c.expression(field.Value); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (c *closureContextV7) erasedStorageTypeV8(ref frontend.TypeRef) bool {
	return c.closureStorageContainsV10(ref, map[string]bool{})
}

func (c *closureContextV7) erasedNamedFunctionV8(expr frontend.Expr,
	signature frontend.TypeRef) (frontend.Expr, *closureEnvironmentV7, bool, error) {
	if c.erasedGroupV8(signature) == nil {
		return expr, nil, false, nil
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || c.locals[id.Name].env != nil {
		return expr, nil, false, nil
	}
	fn := c.program.lookup(c.file, id.Name)
	if fn == nil {
		return expr, nil, false, nil
	}
	if fn.Async || len(fn.TypeParams) != 0 || len(fn.SemanticClauses) != 0 {
		return nil, nil, true, lifetimeDiagnosticf(id.At,
			"erased named function adapters require a synchronous nongeneric ordinary function")
	}
	decl := *fn
	decl.Name, decl.Pos, decl.Closure = id.Name+"_adapter", id.At, true
	call := &frontend.CallExpr{At: id.At, Name: qualifyName(c.program.files[fn].Module, fn.Name)}
	for _, param := range fn.Params {
		call.Args = append(call.Args, &frontend.IdentExpr{At: id.At, Name: param.Name})
	}
	decl.Body = []frontend.Stmt{&frontend.ReturnStmt{At: id.At, Value: call}}
	value, env, err := c.closure(
		&frontend.ClosureExpr{At: id.At, Name: decl.Name, Decl: &decl}, signature)
	return value, env, true, err
}

func closureUsedNameV8(stmts []frontend.Stmt, name string) bool {
	used := false
	var walk func(frontend.Expr) (frontend.Expr, error)
	walk = func(expr frontend.Expr) (frontend.Expr, error) {
		if id, ok := expr.(*frontend.IdentExpr); ok && id.Name == name {
			used = true
		}
		if call, ok := expr.(*frontend.CallExpr); ok && strings.SplitN(call.Name, ".", 2)[0] == name {
			used = true
		}
		if closure, ok := expr.(*frontend.ClosureExpr); ok && closure.Decl != nil {
			_ = visitClosureExprsV7(reflect.ValueOf(closure.Decl.Body), walk)
		}
		return expr, visitClosureExprsV7(reflect.ValueOf(expr), walk)
	}
	_ = visitClosureExprsV7(reflect.ValueOf(stmts), walk)
	return used
}

func (c *closureContextV7) closureBorrowResultExprV8(expr frontend.Expr) bool {
	if id, ok := expr.(*frontend.IdentExpr); ok {
		return c.locals[id.Name].borrowResult
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	if fn := c.program.lookup(c.file, call.Name); fn != nil &&
		strings.HasPrefix(fn.Name, closureNamespaceV7) && fn.ReturnOwnership == "borrow" {
		return true
	}
	if c.locals[strings.SplitN(call.Name, ".", 2)[0]].borrowResult {
		return true
	}
	for _, arg := range call.Args {
		if c.closureBorrowResultExprV8(arg) {
			return true
		}
	}
	return false
}

func (c *closureContextV7) borrowedClosureResultReleaseV8(roots []*closureSourceV7,
	at frontend.Position) error {
	for name, local := range c.locals {
		if !local.borrowResult || local.unavailable {
			continue
		}
		for _, borrowed := range local.roots {
			for _, root := range roots {
				if root == borrowed {
					if c.loopRoots[root] {
						return lifetimeDiagnosticf(at,
							"ending loop source '%s' of closure result '%s' requires an iteration lifetime proof",
							root.name, name)
					}
					if !closureUsedNameV8(c.remainingV8, name) {
						continue
					}
					return lifetimeDiagnosticf(at,
						"source '%s' is borrowed by live closure result '%s'", root.name, name)
				}
			}
		}
	}
	return nil
}

func (c *closureContextV7) borrowedClosureResultReturnV8(
	expr frontend.Expr, at frontend.Position,
) error {
	if c.fn.ReturnOwnership != "borrow" {
		return nil
	}
	borrowed, roots := c.borrowedSource(expr)
	if !borrowed {
		return nil // The canonical borrow-result proof rejects unknown sources.
	}
	for _, root := range roots {
		for _, local := range c.locals {
			if local.source == root && (local.env != nil || c.erasedStorageTypeV8(local.typ)) &&
				!local.borrowed {
				return lifetimeDiagnosticf(at,
					"borrowed closure result cannot outlive its frame-owned environment '%s'", root.name)
			}
		}
	}
	return nil
}

// ErasedClosureReadOnlyBodyV8 proves that the carrier's discriminant and
// capture storage are unchanged until its canonical whole-root release.
func ErasedClosureReadOnlyBodyV8(stmts []frontend.Stmt, root, dispatch string) bool {
	return erasedClosureReadOnlyValueV8(reflect.ValueOf(stmts), root, dispatch)
}

func erasedClosureReadOnlyValueV8(value reflect.Value, root, dispatch string) bool {
	if !value.IsValid() {
		return true
	}
	if value.CanInterface() {
		switch node := value.Interface().(type) {
		case *frontend.FuncDecl, *frontend.ClosureExpr, *frontend.DeferStmt:
			return false
		case *frontend.IdentExpr:
			return node.Name != root
		case *frontend.DropStmt:
			if id, ok := node.Value.(*frontend.IdentExpr); ok && id.Name == root {
				return true // Canonical lifecycle validation proves this terminal.
			}
		case *frontend.CallExpr:
			if node.Name == dispatch && len(node.Args) != 0 {
				if id, ok := node.Args[0].(*frontend.IdentExpr); ok && id.Name == root {
					return erasedClosureReadOnlyValueV8(reflect.ValueOf(node.Args[1:]), root, dispatch)
				}
			}
			if strings.SplitN(node.Name, ".", 2)[0] == root {
				return false
			}
		}
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		return value.IsNil() || erasedClosureReadOnlyValueV8(value.Elem(), root, dispatch)
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if !erasedClosureReadOnlyValueV8(value.Field(i), root, dispatch) {
				return false
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			if !erasedClosureReadOnlyValueV8(value.Index(i), root, dispatch) {
				return false
			}
		}
	}
	return true
}
