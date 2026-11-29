package semantics

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const closureNamespaceV7 = "__v7_closure_"

func closureImportsV7(file *frontend.FileAST) map[string]string {
	imports := make(map[string]string, len(file.Imports))
	for _, imp := range file.Imports {
		alias := imp.Alias
		if alias == "" {
			alias = imp.Path[strings.LastIndex(imp.Path, ".")+1:]
		}
		imports[alias] = imp.Path
	}
	return imports
}

type closureEnvironmentV7 struct {
	file              *frontend.FileAST
	typeName          string
	invoke            string
	signature         frontend.TypeRef
	captures          []frontend.ClosureCapture
	borrowed          []*closureSourceV7
	owned             bool
	borrowedResources bool
	islandCapture     bool
}

type closureSourceV7 struct {
	name string
}

type closureLocalV7 struct {
	typ          frontend.TypeRef
	mutable      bool
	env          *closureEnvironmentV7
	unavailable  bool
	owned        bool
	borrowed     bool
	ended        bool
	endReason    string
	borrowResult bool
	source       *closureSourceV7
	roots        []*closureSourceV7
}

type closureContextV7 struct {
	program     *closureProgramV7
	file        *frontend.FileAST
	fn          *frontend.FuncDecl
	result      frontend.TypeRef
	locals      map[string]closureLocalV7
	returnEnv   *closureEnvironmentV7
	managed     bool
	loopRoots   map[*closureSourceV7]bool
	loopEnvs    map[*closureEnvironmentV7]bool
	remainingV8 []frontend.Stmt
}

type closureProgramV7 struct {
	world               *module.World
	functions           map[string]*frontend.FuncDecl
	files               map[*frontend.FuncDecl]*frontend.FileAST
	explicitPublic      map[*frontend.FileAST]bool
	states              map[*frontend.FuncDecl]int
	results             map[*frontend.FuncDecl]*closureEnvironmentV7
	generated           map[*frontend.FileAST][]*frontend.FuncDecl
	removed             map[*frontend.FuncDecl]bool
	templateUsed        map[*frontend.FuncDecl]bool
	templateSpecialized map[*frontend.FuncDecl]bool
	specializations     map[string]*frontend.FuncDecl
	converted           int
	erased              *closureErasedV8
}

// prepareClosureEnvironmentsV7 constructs ordinary, checked owner aggregates.
// Earlier guards remain intact: only a proved closed source target receives the
// successor representation. The normal pipeline derives all release/call ABIs.
func prepareClosureEnvironmentsV7(world *module.World, opt CheckOptions) (*module.World, error) {
	if !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	p := &closureProgramV7{world: cloneClosureWorldV7(world),
		functions: map[string]*frontend.FuncDecl{}, files: map[*frontend.FuncDecl]*frontend.FileAST{},
		states: map[*frontend.FuncDecl]int{}, results: map[*frontend.FuncDecl]*closureEnvironmentV7{},
		generated: map[*frontend.FileAST][]*frontend.FuncDecl{}, removed: map[*frontend.FuncDecl]bool{},
		templateUsed: map[*frontend.FuncDecl]bool{}, templateSpecialized: map[*frontend.FuncDecl]bool{},
		specializations: map[string]*frontend.FuncDecl{}, explicitPublic: map[*frontend.FileAST]bool{}}
	for _, file := range p.world.Files {
		p.explicitPublic[file] = fileUsesExplicitPublic(file)
		if err := rejectClosureInternalReferencesV8(file); err != nil {
			return nil, err
		}
		for _, decl := range file.Enums {
			if strings.HasPrefix(decl.Name, closureNamespaceV7) {
				return nil, lifetimeDiagnosticf(decl.At, "the managed closure namespace is reserved")
			}
		}
		for _, decl := range file.Structs {
			if strings.HasPrefix(decl.Name, closureNamespaceV7) {
				return nil, lifetimeDiagnosticf(decl.At, "the managed closure namespace is reserved")
			}
		}
		for _, fn := range file.Funcs {
			if strings.HasPrefix(fn.Name, closureNamespaceV7) {
				return nil, lifetimeDiagnosticf(fn.Pos, "the managed closure namespace is reserved")
			}
			p.functions[qualifyName(file.Module, fn.Name)] = fn
			p.files[fn] = file
		}
	}
	p.discoverErasedClosuresV8()
	for _, file := range p.world.Files {
		for _, fn := range file.Funcs {
			context := &closureContextV7{program: p, file: file}
			if !fn.Closure && (!closureFunctionTemplateV7(fn) || len(context.erasedParametersV8(fn)) != 0) {
				if _, err := p.function(file, fn, nil); err != nil {
					return nil, err
				}
			}
		}
	}
	if p.converted == 0 {
		return world, nil
	}
	if err := p.finishErasedClosuresV8(); err != nil {
		return nil, err
	}
	for _, file := range p.world.Files {
		var funcs []*frontend.FuncDecl
		for _, fn := range file.Funcs {
			if p.removed[fn] || (p.templateSpecialized[fn] && !p.templateUsed[fn]) {
				continue
			}
			funcs = append(funcs, fn)
		}
		file.Funcs = append(funcs, p.generated[file]...)
		if !p.explicitPublic[file] {
			preserveClosureSourceVisibilityV9(file)
		}
	}
	return p.world, nil
}

func closureFunctionTemplateV7(fn *frontend.FuncDecl) bool {
	for _, param := range fn.Params {
		if param.Type.Kind == frontend.TypeRefFunction {
			return true
		}
	}
	return false
}

func (p *closureProgramV7) function(file *frontend.FileAST, fn *frontend.FuncDecl,
	params map[int]*closureEnvironmentV7) (*closureEnvironmentV7, error) {
	if p.states[fn] == 2 {
		return p.results[fn], nil
	}
	if p.states[fn] == 1 {
		if fn.ReturnType.Kind == frontend.TypeRefFunction ||
			strings.HasPrefix(fn.ReturnType.Name[strings.LastIndex(fn.ReturnType.Name, ".")+1:],
				closureNamespaceV7+"erased_") {
			return nil, lifetimeDiagnosticf(fn.Pos, "recursive managed closure factories are unsupported")
		}
		return nil, nil
	}
	p.states[fn] = 1
	c := &closureContextV7{program: p, file: file, fn: fn, result: fn.ReturnType,
		locals: map[string]closureLocalV7{}}
	if params == nil {
		params = c.erasedParametersV8(fn)
	}
	closureDefaultBorrowErasedParamsV18(fn, params)
	for i, param := range fn.Params {
		local := closureLocalV7{typ: param.Type, mutable: param.Ownership == "inout",
			env: params[i], owned: param.Ownership == "consume"}
		if closureResourceTypeV7(param.Type) || c.closureManagedCaptureV12(param.Type) {
			local.borrowed = param.Ownership == "borrow" || param.Ownership == "inout"
			local.source = &closureSourceV7{name: param.Name}
			local.roots = []*closureSourceV7{local.source}
		}
		if local.env != nil {
			if param.Ownership != "borrow" && param.Ownership != "consume" {
				return nil, lifetimeDiagnosticf(param.At,
					"managed closure parameter '%s' requires explicit borrow or consume", param.Name)
			}
			local.borrowed = param.Ownership == "borrow"
			local.source = &closureSourceV7{name: param.Name}
			local.roots = []*closureSourceV7{local.source}
			fn.Params[i].Type = closureEnvironmentRefV8(local.env, param.At)
		} else if c.erasedStorageTypeV8(param.Type) {
			local.borrowed = param.Ownership == "borrow" || param.Ownership == "inout"
			local.source = &closureSourceV7{name: param.Name}
			local.roots = []*closureSourceV7{local.source}
		}
		c.locals[param.Name] = local
		c.managed = c.managed || local.env != nil
	}
	staged, err := c.normalizeClosureObservationsV12(fn.Body)
	if err != nil {
		return nil, err
	}
	fn.Body = staged
	if err := c.statements(fn.Body); err != nil {
		return nil, err
	}
	if c.managed {
		if statement := unsupportedClosureStatementV7(fn.Body); statement != nil {
			return nil, lifetimeDiagnosticf(statement.Pos(),
				"managed closure lifetime proof is unsupported with statement %T", statement)
		}
		for i, env := range params {
			if group := c.erasedGroupV8(env.signature); group != nil &&
				fn.Params[i].Ownership == "consume" &&
				!ErasedClosureReadOnlyBodyV8(fn.Body, fn.Params[i].Name, closureEnvironmentInvokeV8(env)) {
				return nil, lifetimeDiagnosticf(fn.Params[i].At,
					"consuming an erased closure requires immutable capture storage "+
						"and proved borrowing invocation")
			}
		}
	}
	p.states[fn] = 2
	p.results[fn] = c.returnEnv
	return c.returnEnv, nil
}

func (c *closureContextV7) branch() *closureContextV7 {
	copy := *c
	copy.locals = make(map[string]closureLocalV7, len(c.locals))
	for name, value := range c.locals {
		copy.locals[name] = value
	}
	return &copy
}

func (c *closureContextV7) merge(branch *closureContextV7) error {
	c.managed = c.managed || branch.managed
	for name, local := range c.locals {
		local.unavailable = local.unavailable || branch.locals[name].unavailable
		if branch.locals[name].ended {
			local.ended, local.endReason = true, branch.locals[name].endReason
		}
		c.locals[name] = local
	}
	if branch.returnEnv != nil {
		if c.returnEnv != nil && !closureSameEnvironmentV8(c.returnEnv, branch.returnEnv) {
			return lifetimeDiagnosticf(c.fn.Pos, "mixed-target managed closure returns are unsupported")
		}
		c.returnEnv = branch.returnEnv
	}
	return nil
}

func (c *closureContextV7) statements(stmts []frontend.Stmt) error {
	outer := c.remainingV8
	defer func() { c.remainingV8 = outer }()
	for index, stmt := range stmts {
		c.remainingV8 = append(append([]frontend.Stmt(nil), stmts[index+1:]...), outer...)
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			var env *closureEnvironmentV7
			if closure, ok := s.Value.(*frontend.ClosureExpr); ok &&
				s.Type.Kind == frontend.TypeRefFunction {
				value, spec, err := c.closure(closure, s.Type)
				if err != nil {
					return err
				}
				s.Value, env = value, spec
			} else {
				var err error
				if value, spec, handled, adaptErr := c.erasedNamedFunctionV8(s.Value, s.Type); handled {
					s.Value, env, err = value, spec, adaptErr
				} else {
					env, err = c.expression(s.Value)
				}
				if err != nil {
					return err
				}
				if env != nil {
					if _, alias := s.Value.(*frontend.IdentExpr); alias {
						return lifetimeDiagnosticf(s.At,
							"managed closure aliases require an explicit consuming boundary")
					}
					if c.erasedFieldV8(s.Value) != nil {
						return lifetimeDiagnosticf(s.At,
							"closure fields can be borrowed for invocation; copying them requires whole-root transfer")
					}
					if s.Type.Kind != frontend.TypeRefFunction {
						return lifetimeDiagnosticf(s.At, "managed closure values require an explicit function type")
					}
					if err := c.compatible(s.Type, env.signature, s.At); err != nil {
						return err
					}
				}
			}
			typ := s.Type
			if env != nil {
				c.managed = true
				s.Type = closureEnvironmentRefV8(env, s.Type.At)
			} else if typ.Kind == frontend.TypeRefNamed && typ.Name == "" {
				typ = c.inferType(s.Value)
			}
			local := closureLocalV7{typ: typ, mutable: s.Mutable, env: env,
				owned: c.ownedSource(s.Value, typ)}
			if closureResourceTypeV7(typ) {
				local.source = &closureSourceV7{name: s.Name}
				if local.owned {
					local.roots = []*closureSourceV7{local.source}
				} else {
					if borrowed, roots, handled := c.closureDirectResourceViewV12(
						s.Value, typ, s.Mutable,
					); handled {
						local.borrowed, local.roots = borrowed, roots
					} else {
						local.borrowed, local.roots = c.borrowedSource(s.Value)
					}
					if !local.borrowed {
						local.roots = []*closureSourceV7{local.source}
					}
				}
			} else if c.closureManagedCaptureV12(typ) {
				local.source = &closureSourceV7{name: s.Name}
				local.roots = []*closureSourceV7{local.source}
			}
			if env != nil || c.erasedStorageTypeV8(typ) {
				local.source = &closureSourceV7{name: s.Name}
				local.roots = []*closureSourceV7{local.source}
			}
			local.borrowResult = local.borrowed && len(local.roots) != 0 &&
				c.closureBorrowResultExprV8(s.Value)
			c.locals[s.Name] = local
		case *frontend.ReturnStmt:
			var env *closureEnvironmentV7
			if closure, ok := s.Value.(*frontend.ClosureExpr); ok &&
				c.result.Kind == frontend.TypeRefFunction {
				if c.returnEnv != nil && c.erasedGroupV8(c.result) == nil {
					return lifetimeDiagnosticf(s.At,
						"mixed-target managed closure returns require an erased enum result authority proof")
				}
				value, spec, err := c.closure(closure, c.result)
				if err != nil {
					return err
				}
				s.Value, env = value, spec
			} else {
				var err error
				if value, spec, handled, adaptErr :=
					c.erasedNamedFunctionV8(s.Value, c.result); handled {
					s.Value, env, err = value, spec, adaptErr
				} else {
					env, err = c.expression(s.Value)
				}
				if err != nil {
					return err
				}
			}
			if env != nil {
				c.managed = true
				if c.erasedFieldV8(s.Value) != nil {
					return lifetimeDiagnosticf(s.At,
						"returning a closure field requires a whole-aggregate consuming transfer")
				}
				if len(env.borrowed) != 0 || c.fn.ReturnOwnership == "borrow" && env.owned {
					return lifetimeDiagnosticf(s.At,
						"borrowed function-value results need an environment-to-caller lifetime map")
				}
				if c.result.Kind != frontend.TypeRefFunction {
					return lifetimeDiagnosticf(s.At, "managed closure return requires a function-typed result")
				}
				if err := c.compatible(c.result, env.signature, s.At); err != nil {
					return err
				}
				if c.returnEnv != nil && !closureSameEnvironmentV8(c.returnEnv, env) {
					return lifetimeDiagnosticf(s.At, "mixed-target managed closure returns are unsupported")
				}
				c.returnEnv = env
				c.fn.ReturnType = closureEnvironmentRefV8(env, c.result.At)
			}
			if err := c.borrowedClosureResultReturnV8(s.Value, s.At); err != nil {
				return err
			}
			return nil
		case *frontend.DropStmt:
			if _, err := c.expression(s.Value); err != nil {
				return err
			}
			if id, ok := s.Value.(*frontend.IdentExpr); ok {
				local := c.locals[id.Name]
				if err := c.sourceRelease(local.roots, s.At); err != nil {
					return err
				}
				if local.env != nil {
					if local.env.owned && c.loopEnvs[local.env] &&
						(local.source == nil || c.loopRoots[local.source]) {
						return lifetimeDiagnosticf(s.At,
							"managed closure drop in a loop requires an environment born in that iteration")
					}
					if closureEnvironmentHasNoReleaseV7(local.env) {
						stmts[index] = &frontend.ExprStmt{At: s.At,
							Expr: &frontend.NumberExpr{At: s.At,
								Literal: frontend.IntegerLiteralV1{BaseU8: 10}}}
					}
					local.unavailable = true
				}
				local.ended, local.endReason = true, "drop"
				c.locals[id.Name] = local
			}
		case *frontend.AssignStmt:
			if handled, err := c.closureCollectionAssignV12(s); handled {
				if err != nil {
					return err
				}
				continue
			}
			if handled, err := c.closureFieldAssignV10(s); handled {
				if err != nil {
					return err
				}
				continue
			}
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if c.locals[id.Name].env != nil {
					return lifetimeDiagnosticf(s.At, "managed closure reassignment is unsupported")
				}
				if err := c.sourceRelease(c.locals[id.Name].roots, s.At); err != nil {
					return err
				}
				local := c.locals[id.Name]
				if local.source != nil {
					// Reassignment can end the storage referenced by earlier views.
					// Keep that source identity and refuse later captures of it.
					local.ended, local.endReason = true, "resource reassignment"
					c.locals[id.Name] = local
				}
			}
			if err := c.visitStatement(stmt); err != nil {
				return err
			}
			if c.closureBorrowResultExprV8(s.Value) {
				return lifetimeDiagnosticf(s.At,
					"borrowed closure result reassignment requires a new source generation proof")
			}
		case *frontend.IfStmt:
			if err := c.closureIfV10(s); err != nil {
				return err
			}
			if closureBlockReturnsV10(s.Then) && closureBlockReturnsV10(s.Else) {
				return nil
			}
		case *frontend.WhileStmt:
			branch := c.loopBranch()
			if _, err := branch.expression(s.Cond); err != nil {
				return err
			}
			if err := branch.statements(s.Body); err != nil {
				return err
			}
			if err := c.merge(branch); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			for _, expr := range []frontend.Expr{s.Start, s.End, s.Iterable} {
				if _, err := c.expression(expr); err != nil {
					return err
				}
			}
			branch := c.loopBranch()
			branch.locals[s.Name] = closureLocalV7{typ: frontend.TypeRef{Name: "i32"}}
			if err := branch.statements(s.Body); err != nil {
				return err
			}
			if err := c.merge(branch); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			if err := c.closureMatchStmtV12(s); err != nil {
				return err
			}
		case *frontend.UnsafeStmt:
			branch := c.branch()
			if err := branch.statements(s.Body); err != nil {
				return err
			}
			if err := c.merge(branch); err != nil {
				return err
			}
		default:
			if err := c.visitStatement(stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *closureContextV7) visitStatement(stmt frontend.Stmt) error {
	return visitClosureExprsV7(reflect.ValueOf(stmt), func(expr frontend.Expr) (frontend.Expr, error) {
		_, err := c.expression(expr)
		return expr, err
	})
}

func (c *closureContextV7) expression(expr frontend.Expr) (*closureEnvironmentV7, error) {
	if expr == nil {
		return nil, nil
	}
	if id, ok := expr.(*frontend.IdentExpr); ok {
		local := c.locals[id.Name]
		if local.unavailable {
			if local.env != nil {
				return nil, ownershipDiagnosticf(id.At, "managed closure '%s' was dropped or consumed", id.Name)
			}
			return nil, ownershipDiagnosticf(id.At,
				"capture '%s' was consumed by a managed closure", id.Name)
		}
		c.managed = c.managed || local.env != nil
		if local.borrowResult {
			if reason := c.sourceEnded(local.roots); reason != "" {
				return nil, lifetimeDiagnosticf(id.At,
					"closure result '%s' outlives its source after %s", id.Name, reason)
			}
		}
		return local.env, nil
	}
	if env := c.erasedFieldV8(expr); env != nil {
		field := expr.(*frontend.FieldAccessExpr)
		if _, err := c.expression(field.Base); err != nil {
			return nil, err
		}
		return env, nil
	}
	if env, handled, err := c.closureCollectionValueV12(expr); handled || err != nil {
		return env, err
	}
	if match, ok := expr.(*frontend.MatchExpr); ok {
		if env, handled, err := c.closureMatchExprV12(match); handled || err != nil {
			return env, err
		}
	}
	if handled, err := c.erasedStorageV8(expr); handled || err != nil {
		return nil, err
	}
	if closure, ok := expr.(*frontend.ClosureExpr); ok {
		if c.needsEnvironment(closure) {
			return nil, lifetimeDiagnosticf(closure.At,
				"managed closure literals must have a function-typed local binding or result")
		}
		return nil, nil
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		return c.call(call)
	}
	var nestedManaged bool
	err := visitClosureExprsV7(
		reflect.ValueOf(expr), func(child frontend.Expr) (frontend.Expr, error) {
			env, err := c.expression(child)
			nestedManaged = nestedManaged || env != nil
			return child, err
		})
	if err != nil {
		return nil, err
	}
	if nestedManaged {
		return nil, lifetimeDiagnosticf(expr.Pos(), "managed function values are opaque; "+
			"capture-field access and aggregate storage are unsupported")
	}
	return nil, nil
}

func (c *closureContextV7) localInfos() map[string]LocalInfo {
	locals := make(map[string]LocalInfo, len(c.locals))
	for name, value := range c.locals {
		ref := value.typ
		typeName, err := resolveTypeName(&ref, c.file.Module, closureImportsV7(c.file))
		if err == nil {
			locals[name] = LocalInfo{TypeName: typeName, Mutable: value.mutable}
		}
	}
	return locals
}

func (c *closureContextV7) needsEnvironment(closure *frontend.ClosureExpr) bool {
	if closure == nil || closure.Decl == nil {
		return false
	}
	for name := range c.capturePositions(closure) {
		typ := c.locals[name].typ
		if typ.Kind == frontend.TypeRefSlice || typ.Kind == frontend.TypeRefOptional ||
			typ.Kind == frontend.TypeRefFunction || typ.Name == "str" || typ.Name == "String" ||
			c.closureManagedCaptureV12(typ) {
			return true
		}
	}
	return len(c.capturePositions(closure)) > FnPtrEnvSlotCount
}

func (c *closureContextV7) capturePositions(
	closure *frontend.ClosureExpr,
) map[string]frontend.Position {
	analysis := *closure.Decl
	analysis.Params = append([]frontend.ParamDecl(nil), explicitClosureParams(closure)...)
	analysis.Body = cloneStmts(closure.Decl.Body, nil)
	var walk func(frontend.Expr) (frontend.Expr, error)
	walk = func(expr frontend.Expr) (frontend.Expr, error) {
		if call, ok := expr.(*frontend.CallExpr); ok {
			base := strings.SplitN(call.Name, ".", 2)[0]
			if _, local := c.locals[base]; local {
				call.Args = append(call.Args, &frontend.IdentExpr{At: call.At, Name: base})
			}
		}
		if _, nested := expr.(*frontend.ClosureExpr); nested {
			return expr, nil
		}
		return expr, visitClosureExprsV7(reflect.ValueOf(expr), walk)
	}
	_ = visitClosureExprsV7(reflect.ValueOf(analysis.Body), walk)
	return collectClosureCaptures(&analysis, c.localInfos())
}

func closureSignatureNeedsReleaseV7(signature frontend.TypeRef) bool {
	for i, ref := range signature.Params {
		ownership := ""
		if i < len(signature.ParamOwnership) {
			ownership = signature.ParamOwnership[i]
		}
		if ownership == "consume" && (ref.Kind == frontend.TypeRefSlice ||
			ref.Name == "str" || ref.Name == "String") {
			return true
		}
	}
	return signature.Return != nil && signature.ReturnOwnership != "borrow" &&
		(signature.Return.Kind == frontend.TypeRefSlice ||
			signature.Return.Name == "str" || signature.Return.Name == "String")
}

func closureEnvironmentHasNoReleaseV7(env *closureEnvironmentV7) bool {
	return !env.owned
}

func (c *closureContextV7) compatible(want, got frontend.TypeRef, pos frontend.Position) error {
	if want.Kind != frontend.TypeRefFunction || got.Kind != frontend.TypeRefFunction {
		return lifetimeDiagnosticf(pos, "managed closure requires an exact function-type signature")
	}
	w := substituteTypeRef(want, nil)
	g := substituteTypeRef(got, nil)
	w.At, g.At = frontend.Position{}, frontend.Position{}
	// Type positions are not ABI fields. Resolve the signature through the
	// existing function-type routines instead of comparing AST pointer identity.
	wParams, wRet, wEffects, err := functionTypeRefSignatureAndEffects(
		w, c.file.Module, closureImportsV7(c.file),
	)
	if err != nil {
		return err
	}
	gParams, gRet, gEffects, err := functionTypeRefSignatureAndEffects(
		g, c.file.Module, closureImportsV7(c.file),
	)
	if err != nil {
		return err
	}
	wt, err := functionTypeRefThrowsType(w, c.file.Module, closureImportsV7(c.file))
	if err != nil {
		return err
	}
	gt, err := functionTypeRefThrowsType(g, c.file.Module, closureImportsV7(c.file))
	if err != nil {
		return err
	}
	ownershipMatches := reflect.DeepEqual(
		functionTypeRefParamOwnership(w), functionTypeRefParamOwnership(g))
	if !reflect.DeepEqual(wParams, gParams) || wRet != gRet ||
		!reflect.DeepEqual(wEffects, gEffects) || wt != gt ||
		!ownershipMatches || w.ReturnOwnership != g.ReturnOwnership {
		return lifetimeDiagnosticf(pos, "managed closure function-type signature mismatch")
	}
	return nil
}

func (c *closureContextV7) closure(
	closure *frontend.ClosureExpr, signature frontend.TypeRef,
) (frontend.Expr, *closureEnvironmentV7, error) {
	if !c.needsEnvironment(closure) && !closureSignatureNeedsReleaseV7(signature) &&
		c.erasedGroupV8(signature) == nil {
		return closure, nil, nil
	}
	if c.fn.Async || len(c.fn.TypeParams) != 0 &&
		!c.throwingClosureFrameGenericTemplateV12(closure, signature) || closure.Decl.Async ||
		len(closure.Decl.TypeParams) != 0 || len(closure.Decl.SemanticClauses) != 0 {
		return nil, nil, lifetimeDiagnosticf(closure.At,
			"generic, async, or semantic-clause managed closures are unsupported")
	}
	if err := validateFunctionTypeLiteralBinding("closure", signature, closure,
		c.localInfos(), c.file.Module, closureImportsV7(c.file)); err != nil {
		return nil, nil, err
	}
	if signature.ReturnOwnership == "borrow" && signature.Return != nil &&
		!closureCaptureDataTypeV7(*signature.Return) {
		return nil, nil, lifetimeDiagnosticf(closure.At,
			"managed closure borrowed results require primitive slice or String lifetime roots; "+
				"aggregate, optional and nested result roots need a separate proof")
	}
	positions := c.capturePositions(closure)
	if len(positions) > 16 {
		return nil, nil, lifetimeDiagnosticf(closure.At, "managed closure capture count exceeds 16")
	}
	key := fmt.Sprintf("%s:%s:%s:%d:%d",
		c.file.Module, c.fn.Name, closure.Name, closure.At.Line, closure.At.Col)
	name := fmt.Sprintf("%s%x",
		closureNamespaceV7, sha256.Sum256([]byte(key)))[:len(closureNamespaceV7)+24]
	env := &closureEnvironmentV7{
		file: c.file, typeName: name, invoke: name + "_invoke", signature: signature,
	}
	decl := &frontend.StructDecl{
		At: closure.At, Name: name, Repr: frontend.StructReprDefault, Public: true,
	}
	value := &frontend.StructLitExpr{
		At: closure.At, Type: frontend.TypeRef{At: closure.At, Name: name},
	}
	nestedCaptures := map[string]*closureEnvironmentV7{}
	islandCaptures := map[string]bool{}
	for len(positions) != 0 {
		capture, at, _ := firstCapture(positions)
		delete(positions, capture)
		local := c.locals[capture]
		if local.unavailable {
			return nil, nil, ownershipDiagnosticf(at,
				"capture '%s' was already dropped or consumed", capture)
		}
		if reason := c.sourceEnded(local.roots); reason != "" {
			return nil, nil, lifetimeDiagnosticf(at,
				"capture '%s' has no source lifetime proof after %s", capture, reason)
		}
		captureType := local.typ
		managedResource := c.closureManagedCaptureV12(local.typ)
		env.islandCapture = env.islandCapture ||
			c.closureCaptureContainsIslandV12(local.typ, map[string]bool{})
		islandCaptures[capture] = local.typ.Kind == frontend.TypeRefNamed &&
			local.typ.Name == "island"
		ownedResource := false
		if local.env != nil {
			if local.typ.Kind != frontend.TypeRefFunction || !local.env.owned ||
				local.env.borrowedResources || local.borrowed {
				return nil, nil, lifetimeDiagnosticf(at,
					"nested closure capture '%s' requires a proved owned environment", capture)
			}
			if !closureNestedCaptureCallsOnlyV12(closure.Decl.Body, capture) {
				return nil, nil, lifetimeDiagnosticf(at,
					"nested closure capture '%s' supports direct borrowing calls only", capture)
			}
			captureType = closureEnvironmentRefV8(local.env, at)
			nestedCaptures[capture] = local.env
			env.islandCapture = env.islandCapture || local.env.islandCapture
			managedResource, ownedResource = true, true
		} else if local.typ.Kind == frontend.TypeRefFunction ||
			(!closureCaptureDataTypeV7(local.typ) && !managedResource) {
			return nil, nil, lifetimeDiagnosticf(at,
				"managed closure capture '%s' needs a supported data-value release descriptor", capture)
		}
		if managedResource {
			if !local.owned && !local.borrowed && !ownedResource {
				return nil, nil, lifetimeDiagnosticf(at,
					"managed closure capture '%s' needs a proved owned source or borrowed source", capture)
			}
			if (local.typ.Name == "island" || c.closureAggregateCaptureV12(local.typ)) &&
				!local.owned && local.env == nil {
				return nil, nil, lifetimeDiagnosticf(at,
					"managed closure capture '%s' requires a proved owned aggregate source", capture)
			}
			if local.owned || ownedResource {
				if c.loopRoots[local.source] {
					return nil, nil, lifetimeDiagnosticf(at,
						"owned capture '%s' in a loop requires a source born in that iteration", capture)
				}
				if err := c.sourceRelease(local.roots, at); err != nil {
					return nil, nil, err
				}
				env.owned = true
			} else {
				env.borrowed = append(env.borrowed, local.roots...)
				env.borrowedResources = true
			}
		}
		decl.Fields = append(decl.Fields, frontend.FieldDecl{At: at, Name: capture, Type: captureType})
		value.Fields = append(value.Fields, frontend.StructFieldInit{At: at, Name: capture,
			Value: &frontend.IdentExpr{At: at, Name: capture}})
		env.captures = append(env.captures,
			frontend.ClosureCapture{At: at, Name: capture, Type: captureType})
		if managedResource && (local.owned || ownedResource) {
			local.unavailable = true
			c.locals[capture] = local
		}
	}
	if err := c.closureCollectionCaptureGatesV18(closure, env.captures); err != nil {
		return nil, nil, err
	}
	if len(decl.Fields) == 0 {
		decl.Fields = []frontend.FieldDecl{{At: closure.At, Name: "tag",
			Type: frontend.TypeRef{At: closure.At, Name: "i32"}}}
		value.Fields = []frontend.StructFieldInit{{At: closure.At, Name: "tag",
			Value: &frontend.NumberExpr{At: closure.At,
				Literal: frontend.IntegerLiteralV1{BaseU8: 10}}}}
	}
	const receiver = "__v7_closure_environment"
	if _, collision := c.localInfos()[receiver]; collision {
		return nil, nil, lifetimeDiagnosticf(closure.At, "managed closure receiver name is reserved")
	}
	invoke := *closure.Decl
	invoke.Name, invoke.Closure, invoke.Synthetic, invoke.Public = env.invoke, false, true, true
	invoke.Uses = append([]string(nil), signature.Uses...)
	envParam := frontend.ParamDecl{At: closure.At, Name: receiver,
		Type: frontend.TypeRef{At: closure.At, Name: name}, Ownership: "borrow"}
	invoke.Params = append([]frontend.ParamDecl{envParam}, explicitClosureParams(closure)...)
	invoke.Body = cloneStmts(closure.Decl.Body, nil)
	if err := rewriteNestedClosureCallsV12(invoke.Body, receiver, nestedCaptures); err != nil {
		return nil, nil, err
	}
	if err := rewriteClosureCaptureFieldsV12(invoke.Body, receiver, islandCaptures); err != nil {
		return nil, nil, err
	}
	var aliases []frontend.Stmt
	for _, capture := range env.captures {
		if nestedCaptures[capture.Name] != nil || islandCaptures[capture.Name] {
			continue
		}
		aliases = append(aliases, &frontend.LetStmt{At: capture.At, Name: capture.Name,
			Type: capture.Type, Value: &frontend.FieldAccessExpr{At: capture.At,
				Base: &frontend.IdentExpr{At: capture.At, Name: receiver}, Field: capture.Name}})
	}
	invoke.Body = append(aliases, invoke.Body...)
	converted, carrier, erased := c.eraseClosureV8(value, env, &invoke)
	if !erased {
		c.file.Structs = append(c.file.Structs, decl)
	}
	c.program.generated[c.file] = append(c.program.generated[c.file], &invoke)
	c.program.functions[qualifyName(c.file.Module, invoke.Name)] = &invoke
	c.program.files[&invoke] = c.file
	c.program.removed[closure.Decl] = true
	c.program.converted++
	return converted, carrier, nil
}

func closureCaptureDataTypeV7(ref frontend.TypeRef) bool {
	if ref.Kind == frontend.TypeRefSlice {
		if ref.Elem == nil || ref.Elem.Kind != frontend.TypeRefNamed {
			return false
		}
		switch ref.Elem.Name {
		case "u8", "u16", "i32", "Int", "bool", "Bool":
			return true
		}
		return false
	}
	if ref.Kind != frontend.TypeRefNamed {
		return false
	}
	switch ref.Name {
	case "u8", "u16", "i32", "Int", "i64", "bool", "Bool", "str", "String":
		return true
	}
	return false
}

func closureResourceTypeV7(ref frontend.TypeRef) bool {
	return ref.Kind == frontend.TypeRefSlice || ref.Name == "str" || ref.Name == "String"
}

func (c *closureContextV7) sourceEnded(roots []*closureSourceV7) string {
	for _, root := range roots {
		for _, local := range c.locals {
			if local.source == root && local.ended {
				return fmt.Sprintf("%s of '%s'", local.endReason, root.name)
			}
			if local.source == root && local.unavailable {
				return fmt.Sprintf("consuming capture of '%s'", root.name)
			}
		}
	}
	return ""
}

func (c *closureContextV7) sourceRelease(roots []*closureSourceV7, at frontend.Position) error {
	if err := c.borrowedClosureResultReleaseV8(roots, at); err != nil {
		return err
	}
	for _, local := range c.locals {
		if local.env == nil || local.unavailable {
			continue
		}
		for _, borrowed := range local.env.borrowed {
			for _, root := range roots {
				if borrowed == root {
					return lifetimeDiagnosticf(at,
						"source '%s' is borrowed by a live managed closure; end the closure first", root.name)
				}
			}
		}
	}
	return nil
}

func (c *closureContextV7) borrowedSource(expr frontend.Expr) (bool, []*closureSourceV7) {
	if _, constant := expr.(*frontend.StringLitExpr); constant {
		return true, nil
	}
	if borrowed, roots := c.closureIslandViewSourceV12(expr); borrowed {
		return true, roots
	}
	if id, alias := expr.(*frontend.IdentExpr); alias {
		local := c.locals[id.Name]
		return local.borrowed, local.roots
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false, nil
	}
	for _, suffix := range []string{".prefix", ".suffix", ".slice", ".buf"} {
		if strings.HasSuffix(call.Name, suffix) {
			base := strings.TrimSuffix(call.Name, suffix)
			if local, found := c.locals[base]; found && closureResourceTypeV7(local.typ) {
				return true, local.roots
			}
			if base == "__method" && len(call.Args) != 0 {
				if id, ok := call.Args[0].(*frontend.IdentExpr); ok {
					return true, c.locals[id.Name].roots
				}
				return c.borrowedSource(call.Args[0])
			}
			return false, nil
		}
	}
	if fn := c.program.lookup(c.file, call.Name); fn != nil && fn.ReturnOwnership == "borrow" {
		var roots []*closureSourceV7
		for i, arg := range call.Args {
			if id, ok := arg.(*frontend.IdentExpr); ok {
				local := c.locals[id.Name]
				if local.env == nil || local.env.owned || local.env.borrowedResources {
					roots = append(roots, local.roots...)
				}
			} else if field, ok := arg.(*frontend.FieldAccessExpr); ok {
				if root, ok := closureRootLocalV10(field); ok {
					roots = append(roots, c.locals[root].roots...)
				} else {
					return false, nil
				}
			} else if borrowed, derived := c.borrowedSource(arg); borrowed {
				roots = append(roots, derived...)
			} else if i >= len(fn.Params) || closureResourceTypeV7(fn.Params[i].Type) {
				return false, nil
			}
		}
		return len(roots) != 0, roots
	}
	return false, nil
}

func (c *closureContextV7) inferType(expr frontend.Expr) frontend.TypeRef {
	if typ, proved := c.closureStorageTypeV10(expr); proved {
		return typ
	}
	if id, ok := expr.(*frontend.IdentExpr); ok {
		return c.locals[id.Name].typ
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		for _, elem := range []string{"u8", "u16", "i32", "bool"} {
			if call.Name == "make_"+elem || call.Name == "core.make_"+elem {
				return frontend.TypeRef{Kind: frontend.TypeRefSlice, Elem: &frontend.TypeRef{Name: elem}}
			}
		}
		if fn := c.program.lookup(c.file, call.Name); fn != nil {
			return fn.ReturnType
		}
	}
	if _, ok := expr.(*frontend.NumberExpr); ok {
		return frontend.TypeRef{Name: "i32"}
	}
	if _, ok := expr.(*frontend.StringLitExpr); ok {
		return frontend.TypeRef{Name: "str"}
	}
	return frontend.TypeRef{}
}

func (c *closureContextV7) ownedSource(expr frontend.Expr, typ frontend.TypeRef) bool {
	if owned, handled := c.closureOwnedSourceV12(expr, typ); handled {
		return owned
	}
	if c.closureCollectionBirthV18(expr, typ) {
		return true
	}
	if _, ok := expr.(*frontend.IdentExpr); ok {
		// A plain resource alias does not prove a fresh owner birth or transfer.
		return false
	}
	if typ.Kind != frontend.TypeRefSlice && typ.Name != "str" && typ.Name != "String" {
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	for _, suffix := range []string{".prefix", ".suffix", ".slice", ".buf"} {
		if strings.HasSuffix(call.Name, suffix) {
			return false
		}
	}
	if fn := c.program.lookup(c.file, call.Name); fn != nil {
		return fn.ReturnOwnership != "borrow"
	}
	for _, elem := range []string{"u8", "u16", "i32", "bool"} {
		if call.Name == "make_"+elem || call.Name == "core.make_"+elem {
			return true
		}
	}
	if call.Name == "__method.copy" {
		return true
	}
	if strings.HasSuffix(call.Name, ".copy") {
		base := strings.TrimSuffix(call.Name, ".copy")
		return closureResourceTypeV7(c.locals[base].typ)
	}
	return false
}

func (p *closureProgramV7) lookup(file *frontend.FileAST, name string) *frontend.FuncDecl {
	if fn := p.functions[qualifyName(file.Module, name)]; fn != nil {
		return fn
	}
	if fn := p.functions[name]; fn != nil && (file.Module == "" || strings.Contains(name, ".")) {
		return fn
	}
	if alias, member, qualified := strings.Cut(name, "."); qualified {
		if path, imported := closureImportsV7(file)[alias]; imported {
			return p.functions[qualifyName(path, member)]
		}
	}
	return nil
}

func (c *closureContextV7) call(call *frontend.CallExpr) (*closureEnvironmentV7, error) {
	if c.closureObservationDispatchV12(call) {
		c.managed = true
		return nil, nil
	}
	if borrowed, _ := c.closureIslandViewSourceV12(call); borrowed {
		return nil, nil
	}
	base := strings.SplitN(call.Name, ".", 2)[0]
	if local := c.locals[base]; local.borrowResult {
		if reason := c.sourceEnded(local.roots); reason != "" {
			return nil, lifetimeDiagnosticf(call.At,
				"closure result '%s' outlives its source after %s", base, reason)
		}
	}
	var receiver frontend.Expr
	var receiverEnv *closureEnvironmentV7
	if base != call.Name {
		field := closureFieldPathV10(call.At, call.Name)
		if env := c.erasedFieldV8(field); env != nil {
			receiver, receiverEnv = field, env
		}
	}
	if local := c.locals[base]; local.env != nil && call.Name != base {
		return nil, lifetimeDiagnosticf(call.At,
			"managed function values are opaque; capture-field method access is unsupported")
	}
	if local := c.locals[base]; local.unavailable && local.env == nil {
		return nil, ownershipDiagnosticf(call.At, "capture '%s' was consumed by a managed closure", base)
	}
	if local := c.locals[base]; local.source != nil && call.Name != base && receiverEnv == nil {
		method := strings.TrimPrefix(call.Name, base)
		switch method {
		case ".prefix", ".suffix", ".slice", ".copy", ".buf":
		default:
			if err := c.sourceRelease(local.roots, call.At); err != nil {
				return nil, err
			}
			local.ended, local.endReason = true, "a receiver call with an unproved ownership contract"
			c.locals[base] = local
		}
	}
	args := make(map[int]*closureEnvironmentV7)
	for i, arg := range call.Args {
		env, err := c.expression(arg)
		if err != nil {
			return nil, err
		}
		if env != nil {
			args[i] = env
		}
	}
	if handled, err := c.closureEnumConstructorCallV12(call, args); handled {
		return nil, err
	}
	if local := c.locals[call.Name]; local.env != nil || receiverEnv != nil {
		if receiverEnv != nil {
			local = c.locals[base]
			local.env = receiverEnv
		} else {
			receiver = &frontend.IdentExpr{At: call.At, Name: call.Name}
		}
		c.managed = true
		if local.unavailable {
			return nil, ownershipDiagnosticf(call.At,
				"managed closure '%s' was dropped or consumed", call.Name)
		}
		if len(call.TypeArgs) != 0 || len(call.Args) != len(local.env.signature.Params) {
			return nil, lifetimeDiagnosticf(call.At,
				"managed closure call argument count or type arguments do not match its function type")
		}
		if len(args) != 0 {
			return nil, lifetimeDiagnosticf(call.At,
				"managed closure arguments that are function values are unsupported")
		}
		if c.erasedGroupV8(local.env.signature) != nil && len(call.ArgLabels) != 0 {
			return nil, lifetimeDiagnosticf(call.At, "erased closure calls require positional arguments")
		}
		for i, mode := range local.env.signature.ParamOwnership {
			if i < len(call.Args) {
				if err := c.consumeArgument(call.Args[i], mode, call.At); err != nil {
					return nil, err
				}
			}
		}
		call.Args = append([]frontend.Expr{receiver}, call.Args...)
		if len(call.ArgLabels) != 0 {
			call.ArgLabels = append([]string{"__v7_closure_environment"}, call.ArgLabels...)
		}
		call.Name = closureEnvironmentInvokeV8(local.env)
		return nil, nil
	}
	fn := c.program.lookup(c.file, call.Name)
	if fn == nil {
		if len(args) != 0 {
			return nil, lifetimeDiagnosticf(call.At,
				"managed closure argument needs a proved local function-typed parameter")
		}
		// An unknown call has no source-level ownership proof. It cannot take
		// a source that is still borrowed by a managed closure.
		for _, arg := range call.Args {
			if id, ok := arg.(*frontend.IdentExpr); ok {
				local := c.locals[id.Name]
				if err := c.sourceRelease(local.roots, call.At); err != nil {
					return nil, err
				}
				if local.source != nil {
					local.ended, local.endReason = true, "a call with an unproved ownership contract"
					c.locals[id.Name] = local
				}
			}
		}
		return nil, nil
	}
	file := c.program.files[fn]
	public := fn.Public
	if explicit, known := c.program.explicitPublic[file]; known && !explicit {
		public = true
	}
	name := qualifyName(file.Module, fn.Name)
	visibility, err := buildDeclaredFuncSig(name, funcSigSpec{
		Public: public, ReturnRegionParam: regionNone, ReturnResourceParam: regionNone,
	}, nil)
	if err != nil {
		return nil, err
	}
	if err := ensureFuncVisible(name, visibility,
		c.file.Module, call.At); err != nil {
		return nil, err
	}
	if len(args) != 0 && !c.closureSourceBoundaryV8(file, fn) {
		return nil, lifetimeDiagnosticf(call.At,
			"managed closure boundary requires a checked source implementation; "+
				"interface and intrinsic callable ABIs are not erased")
	}
	closureDefaultBorrowErasedParamsV18(fn, args)
	if handled, env, err := c.erasedCallV8(fn, call, args); handled {
		return env, err
	}
	if len(args) == 0 {
		for i, arg := range call.Args {
			if i >= len(fn.Params) {
				break
			}
			if err := c.consumeArgument(arg, fn.Params[i].Ownership, call.At); err != nil {
				return nil, err
			}
		}
		if closureFunctionTemplateV7(fn) {
			c.program.templateUsed[fn] = true
			return nil, nil
		}
		env, err := c.program.function(file, fn, nil)
		return env, err
	}
	if fn.Async || len(fn.TypeParams) != 0 {
		return nil, lifetimeDiagnosticf(call.At,
			"async and generic managed closure arguments are unsupported")
	}
	if len(call.Args) != len(fn.Params) {
		return nil, lifetimeDiagnosticf(call.At, "managed closure callback argument count does not match")
	}
	key := qualifyName(file.Module, fn.Name)
	for i := range fn.Params {
		if err := c.consumeArgument(call.Args[i], fn.Params[i].Ownership, call.At); err != nil {
			return nil, err
		}
		if env := args[i]; env != nil {
			param := closureDefaultBorrowParamV18(fn, i)
			if param.Type.Kind != frontend.TypeRefFunction ||
				(param.Ownership != "borrow" && param.Ownership != "consume") {
				return nil, lifetimeDiagnosticf(call.At,
					"managed closure parameter '%s' requires an explicit borrow or consume function type",
					param.Name)
			}
			if param.Ownership == "consume" && env.borrowedResources {
				return nil, lifetimeDiagnosticf(call.At,
					"consuming a closure with borrowed resource captures needs a per-field call proof; use borrow")
			}
			if err := c.compatible(param.Type, env.signature, call.At); err != nil {
				return nil, err
			}
			key += fmt.Sprintf(":%d:%s", i, env.typeName)
			if param.Ownership == "consume" {
				if id, ok := call.Args[i].(*frontend.IdentExpr); ok {
					local := c.locals[id.Name]
					local.unavailable = true
					c.locals[id.Name] = local
				}
			}
		}
	}
	specialized := c.program.specializations[key]
	if specialized == nil {
		copyValue := cloneClosureASTValueV7(reflect.ValueOf(fn), map[uintptr]reflect.Value{})
		copy := copyValue.Interface().(*frontend.FuncDecl)
		copy.Name = fmt.Sprintf("%sspecial_%x", closureNamespaceV7, sha256.Sum256([]byte(key)))
		copy.Name = copy.Name[:len(closureNamespaceV7)+8+24]
		copy.Public, copy.Synthetic = true, true
		for i, env := range args {
			copy.Params[i].Type = closureEnvironmentRefV8(env, copy.Params[i].At)
			copy.Params[i].Ownership = closureDefaultBorrowParamV18(fn, i).Ownership
		}
		c.program.specializations[key] = copy
		c.program.generated[file] = append(c.program.generated[file], copy)
		c.program.templateSpecialized[fn] = true
		if _, err := c.program.function(file, copy, args); err != nil {
			return nil, err
		}
		specialized = copy
	}
	call.Name = qualifyName(file.Module, specialized.Name)
	return c.program.results[specialized], nil
}

func (c *closureContextV7) consumeArgument(
	arg frontend.Expr, mode string, at frontend.Position,
) error {
	if mode != "consume" && mode != "inout" {
		return nil
	}
	id, ok := arg.(*frontend.IdentExpr)
	if !ok {
		if c.erasedFieldV8(arg) != nil {
			return lifetimeDiagnosticf(at,
				"consuming a closure field requires a whole-aggregate consuming transfer")
		}
		return nil
	}
	local := c.locals[id.Name]
	if mode == "consume" && (c.managed || local.env != nil) && (c.loopRoots[local.source] ||
		(local.env != nil && local.env.owned && c.loopEnvs[local.env] && local.source == nil)) {
		return lifetimeDiagnosticf(at,
			"managed closure loop consumption requires a source born in that iteration")
	}
	if err := c.sourceRelease(local.roots, at); err != nil {
		return err
	}
	if mode == "consume" {
		local.ended, local.endReason = true, "consume"
		c.locals[id.Name] = local
	}
	return nil
}

func (c *closureContextV7) loopBranch() *closureContextV7 {
	branch := c.branch()
	branch.loopRoots = make(map[*closureSourceV7]bool)
	branch.loopEnvs = make(map[*closureEnvironmentV7]bool)
	for _, local := range c.locals {
		if local.source != nil {
			branch.loopRoots[local.source] = true
		}
		if local.env != nil {
			branch.loopEnvs[local.env] = true
		}
	}
	return branch
}

func unsupportedClosureStatementV7(stmts []frontend.Stmt) frontend.Stmt {
	for _, stmt := range stmts {
		var bodies [][]frontend.Stmt
		switch s := stmt.(type) {
		case *frontend.LetStmt, *frontend.ReturnStmt, *frontend.DropStmt,
			*frontend.AssignStmt, *frontend.ExprStmt, *frontend.PrintStmt,
			*frontend.ThrowStmt, *frontend.BreakStmt, *frontend.ContinueStmt:
		case *frontend.IfStmt:
			bodies = [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.WhileStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.ForRangeStmt:
			bodies = [][]frontend.Stmt{s.Body}
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				bodies = append(bodies, arm.Body)
			}
		case *frontend.UnsafeStmt:
			bodies = [][]frontend.Stmt{s.Body}
		default:
			return stmt
		}
		for _, body := range bodies {
			if unsupported := unsupportedClosureStatementV7(body); unsupported != nil {
				return unsupported
			}
		}
	}
	return nil
}
