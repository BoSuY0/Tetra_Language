package compiler

import (
	"slices"
	"strings"
	"sync"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
	semanticsworld "tetra_language/compiler/internal/semantics/world"
)

// autoIslandClosedSourceProductEligibleV2 is a parsed-source classifier only.
// It does not prove ownership, emitted objects, provider identity, or final
// relocations. A selected caller must run the canonical V2 semantic check and
// all later source, object, and linker checks without a Legacy fallback.
func autoIslandClosedSourceProductEligibleV2(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
) bool {
	if opt.MemoryRuntimePolicy != MemoryRuntimeAuto || opt.MemoryRuntimeV2 {
		return false
	}
	return closedIslandSourceProductEligibleV2(world, opt, requireMain, target)
}

// This walk proves only the closed source and effect vocabulary. The route
// wrappers must separately authenticate their different policy identities.
func closedIslandSourceProductEligibleV2(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
) bool {
	if target != "linux-x64" || opt.Emit != EmitExe || !requireMain ||
		opt.InterfaceOnly || opt.OwnedAllocDropLowering ||
		opt.PhysicalOwnerTokenABI || opt.InheritedMemoryCallABIV3 ||
		opt.Runtime != RuntimeAuto || opt.RuntimeObjectPath != "" ||
		opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		opt.SurfaceHostRequired || opt.SurfaceInspectorEnabled ||
		opt.EmitRuntimeHeapTelemetry || len(opt.LinkObjectPaths) != 0 ||
		world == nil || len(world.Files) == 0 ||
		len(world.ByModule) != len(world.Files) ||
		len(world.InterfaceModules) != 0 || len(world.InterfaceHashes) != 0 {
		return false
	}
	if len(world.Files) > 1 &&
		(world.EntryModule == "" || world.Files[0] == nil ||
			world.Files[0].Module != world.EntryModule) {
		return false
	}
	if world.EntryModule != "" &&
		(world.Files[0] == nil || world.Files[0].Module != world.EntryModule) {
		return false
	}
	builtins, ok := autoIslandCanonicalBuiltinsV2()
	if !ok {
		return false
	}
	product := autoIslandSourceProductV2{
		funcs:        make(map[string]bool),
		structs:      make(map[string]bool),
		enums:        make(map[string]map[string]bool),
		constructors: make(map[string]bool),
		imports:      make(map[string]map[string]string, len(world.Files)),
		builtins:     builtins,
	}
	seen := make(map[string]bool, len(world.Files))
	for _, file := range world.Files {
		if file == nil || seen[file.Module] || world.ByModule[file.Module] != file ||
			file.InterfaceHash != "" ||
			(file.Module == "" && len(world.Files) != 1) ||
			(file.Module != "" && autoIslandReservedNameV2(file.Module)) ||
			len(file.Actors) != 0 || len(file.Capsules) != 0 ||
			len(file.States) != 0 || len(file.Views) != 0 ||
			len(file.Protocols) != 0 || len(file.Extensions) != 0 ||
			len(file.Impls) != 0 || len(file.Globals) != 0 ||
			len(file.Tests) != 0 {
			return false
		}
		seen[file.Module] = true
		imports, err := semanticsworld.CollectImportAliases(file)
		if err != nil || imports["core"] != "" || imports["__method"] != "" {
			return false
		}
		for alias := range imports {
			if autoIslandReservedNameV2(alias) {
				return false
			}
		}
		for _, imp := range file.Imports {
			if imp.Path == "" || autoIslandReservedNameV2(imp.Path) ||
				world.ByModule[imp.Path] == nil ||
				world.InterfaceModules[imp.Path] {
				return false
			}
		}
		product.imports[file.Module] = imports
		for _, decl := range file.Structs {
			if decl == nil || strings.Contains(decl.Name, ".") ||
				autoIslandReservedNameV2(decl.Name) ||
				decl.Repr == frontend.StructReprC || len(decl.TypeParams) != 0 {
				return false
			}
			name := semanticsworld.QualifyName(file.Module, decl.Name)
			if product.typeKnown(name) || product.funcs[name] {
				return false
			}
			product.structs[name] = true
			product.constructors[name] = true
		}
		for _, decl := range file.Enums {
			if decl == nil || strings.Contains(decl.Name, ".") ||
				autoIslandReservedNameV2(decl.Name) {
				return false
			}
			name := semanticsworld.QualifyName(file.Module, decl.Name)
			if product.typeKnown(name) || product.funcs[name] {
				return false
			}
			cases := make(map[string]bool, len(decl.Cases))
			for _, enumCase := range decl.Cases {
				if autoIslandReservedNameV2(enumCase.Name) || cases[enumCase.Name] {
					return false
				}
				cases[enumCase.Name] = true
				product.constructors[name+"."+enumCase.Name] = true
			}
			product.enums[name] = cases
		}
		for _, fn := range file.Funcs {
			if fn == nil || strings.Contains(fn.Name, ".") ||
				autoIslandReservedNameV2(fn.Name) ||
				fn.Async || fn.Synthetic || fn.Closure || fn.ExportName != "" ||
				fn.SurfaceTextIntrinsic != "" || fn.ExtensionOf != "" ||
				len(fn.TypeParams) != 0 || len(fn.TypeParamBounds) != 0 ||
				len(fn.Body) == 0 {
				return false
			}
			if _, builtin := semantics.ResolveBuiltinAlias(fn.Name); builtin {
				return false
			}
			name := semanticsworld.QualifyName(file.Module, fn.Name)
			if product.funcs[name] || product.typeKnown(name) {
				return false
			}
			product.funcs[name] = true
		}
	}
	entry := world.Files[0]
	if entry == nil || !product.funcs[semanticsworld.QualifyName(entry.Module, "main")] {
		return false
	}
	for _, file := range world.Files {
		for _, decl := range file.Structs {
			for _, field := range decl.Fields {
				if autoIslandReservedNameV2(field.Name) ||
					!product.typeEligible(field.Type, file.Module) {
					return false
				}
			}
		}
		for _, decl := range file.Enums {
			for _, enumCase := range decl.Cases {
				for _, payload := range enumCase.Payload {
					if !product.typeEligible(payload, file.Module) {
						return false
					}
				}
			}
		}
		for _, fn := range file.Funcs {
			if !product.functionEligible(fn, file.Module) {
				return false
			}
		}
	}
	return product.sawIsland
}

type autoIslandSourceProductV2 struct {
	funcs        map[string]bool
	structs      map[string]bool
	enums        map[string]map[string]bool
	constructors map[string]bool
	imports      map[string]map[string]string
	builtins     map[string]bool
	sawIsland    bool
}

func autoIslandReservedNameV2(name string) bool {
	if name == "" {
		return true
	}
	for _, part := range strings.Split(name, ".") {
		if part == "" || part == "core" || part == "__method" ||
			strings.HasPrefix(part, "__tetra_") {
			return true
		}
	}
	return false
}

func (p *autoIslandSourceProductV2) typeKnown(name string) bool {
	return p.structs[name] || p.enums[name] != nil
}

func (p *autoIslandSourceProductV2) resolveKnown(
	name, module string,
	known func(string) bool,
	pos frontend.Position,
) (string, bool) {
	resolved, err := semanticsworld.ResolveKnownCallName(
		name, known, module, p.imports[module], pos,
	)
	return resolved, err == nil && known(resolved)
}

func (p *autoIslandSourceProductV2) typeEligible(ref frontend.TypeRef, module string) bool {
	switch ref.Kind {
	case frontend.TypeRefSlice, frontend.TypeRefOptional, frontend.TypeRefArray:
		return ref.Name == "" && ref.Elem != nil && len(ref.TypeArgs) == 0 &&
			len(ref.Params) == 0 && ref.Return == nil && ref.Throws == nil &&
			len(ref.Uses) == 0 &&
			(ref.Kind != frontend.TypeRefArray || ref.Len > 0) &&
			p.typeEligible(*ref.Elem, module)
	case frontend.TypeRefNamed:
		if len(ref.TypeArgs) != 0 || ref.Name == "" || ref.Elem != nil ||
			len(ref.Params) != 0 || ref.Return != nil || ref.Throws != nil ||
			len(ref.Uses) != 0 || ref.Len != 0 {
			return false
		}
		switch ref.Name {
		case "Int", "i32", "Int64", "i64", "UInt32", "u32",
			"UInt8", "Byte", "u8", "UInt16", "u16",
			"Bool", "bool", "String", "str", "island":
			return true
		}
		_, ok := p.resolveKnown(ref.Name, module, p.typeKnown, ref.At)
		return ok
	default:
		// Function values, raw pointers, Actor/Task types, and new type forms
		// have no closed source-product proof here.
		return false
	}
}

func (p *autoIslandSourceProductV2) functionEligible(fn *frontend.FuncDecl, module string) bool {
	if !p.typeEligible(fn.ReturnType, module) ||
		(fn.HasThrows && !p.typeEligible(fn.Throws, module)) {
		return false
	}
	for _, param := range fn.Params {
		if autoIslandReservedNameV2(param.Name) ||
			!p.typeEligible(param.Type, module) {
			return false
		}
	}
	for _, effect := range fn.Uses {
		switch effect {
		case "alloc", "islands", "mem", "budget":
		default:
			return false
		}
	}
	for _, clause := range fn.SemanticClauses {
		value, ok := clause.Value.(*frontend.NumberExpr)
		if clause.Name != "budget" || !ok ||
			value.Literal.MagnitudeU64 == 0 {
			return false
		}
	}
	bound := make(map[string]bool)
	for _, param := range fn.Params {
		bound[param.Name] = true
	}
	if !autoIslandCollectBindingsV2(fn.Body, bound) {
		return false
	}
	return p.stmtsEligible(fn.Body, module, bound)
}

func autoIslandCollectBindingsV2(stmts []frontend.Stmt, bound map[string]bool) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			bound[value.Name] = true
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
		case *frontend.IfLetStmt:
			bound[value.Name] = true
			if !autoIslandCollectPatternBindingsV2(value.Pattern, bound) ||
				!autoIslandCollectExprBindingsV2(value.Value, bound) ||
				!autoIslandCollectBindingsV2(value.Then, bound) ||
				!autoIslandCollectBindingsV2(value.Else, bound) {
				return false
			}
		case *frontend.ForRangeStmt:
			bound[value.Name] = true
			if !autoIslandCollectExprBindingsV2(value.Start, bound) ||
				!autoIslandCollectExprBindingsV2(value.End, bound) ||
				!autoIslandCollectExprBindingsV2(value.Iterable, bound) ||
				!autoIslandCollectBindingsV2(value.Body, bound) {
				return false
			}
		case *frontend.IslandStmt:
			bound[value.Name] = true
			if !autoIslandCollectExprBindingsV2(value.Size, bound) ||
				!autoIslandCollectBindingsV2(value.Body, bound) {
				return false
			}
		case *frontend.MatchStmt:
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
			for _, arm := range value.Cases {
				if !autoIslandCollectPatternBindingsV2(arm.Pattern, bound) ||
					!autoIslandCollectExprBindingsV2(arm.Guard, bound) ||
					!autoIslandCollectBindingsV2(arm.Body, bound) {
					return false
				}
			}
		case *frontend.DeferStmt:
			if !autoIslandCollectBindingsV2(value.Body, bound) {
				return false
			}
		case *frontend.UnsafeStmt:
			if !autoIslandCollectBindingsV2(value.Body, bound) {
				return false
			}
		case *frontend.IfStmt:
			if !autoIslandCollectExprBindingsV2(value.Cond, bound) ||
				!autoIslandCollectBindingsV2(value.Then, bound) ||
				!autoIslandCollectBindingsV2(value.Else, bound) {
				return false
			}
		case *frontend.WhileStmt:
			if !autoIslandCollectExprBindingsV2(value.Cond, bound) ||
				!autoIslandCollectBindingsV2(value.Body, bound) {
				return false
			}
		case *frontend.AssignStmt:
			if !autoIslandCollectExprBindingsV2(value.Target, bound) ||
				!autoIslandCollectExprBindingsV2(value.Value, bound) ||
				!autoIslandCollectExprBindingsV2(value.CompoundValue, bound) {
				return false
			}
		case *frontend.PrintStmt:
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
		case *frontend.ReturnStmt:
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
		case *frontend.ThrowStmt:
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
		case *frontend.FreeStmt:
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
		case *frontend.DropStmt:
			if !autoIslandCollectExprBindingsV2(value.Value, bound) {
				return false
			}
		case *frontend.ExprStmt:
			if !autoIslandCollectExprBindingsV2(value.Expr, bound) {
				return false
			}
		case *frontend.ExpectStmt:
			if !autoIslandCollectExprBindingsV2(value.Cond, bound) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
		default:
			return false
		}
	}
	return true
}

func autoIslandCollectPatternBindingsV2(pattern frontend.Expr, bound map[string]bool) bool {
	switch value := pattern.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.StringLitExpr:
		return true
	case *frontend.IdentExpr:
		bound[value.Name] = true
		return true
	case *frontend.SomePatternExpr:
		bound[value.Name] = true
		return true
	case *frontend.EnumCasePatternExpr:
		for _, name := range value.Bindings {
			bound[name] = true
		}
		return true
	case *frontend.FieldAccessExpr:
		_, ok := value.Base.(*frontend.IdentExpr)
		return ok
	default:
		return false
	}
}

func autoIslandCollectExprBindingsV2(expr frontend.Expr, bound map[string]bool) bool {
	switch value := expr.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.IdentExpr, *frontend.StringLitExpr:
		return true
	case *frontend.BinaryExpr:
		return autoIslandCollectExprBindingsV2(value.Left, bound) &&
			autoIslandCollectExprBindingsV2(value.Right, bound)
	case *frontend.UnaryExpr:
		return autoIslandCollectExprBindingsV2(value.X, bound)
	case *frontend.TryExpr:
		return autoIslandCollectExprBindingsV2(value.X, bound)
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			if !autoIslandCollectExprBindingsV2(arg, bound) {
				return false
			}
		}
		return true
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !autoIslandCollectExprBindingsV2(field.Value, bound) {
				return false
			}
		}
		return true
	case *frontend.FieldAccessExpr:
		return autoIslandCollectExprBindingsV2(value.Base, bound)
	case *frontend.IndexExpr:
		return autoIslandCollectExprBindingsV2(value.Base, bound) &&
			autoIslandCollectExprBindingsV2(value.Index, bound)
	case *frontend.MatchExpr:
		if !autoIslandCollectExprBindingsV2(value.Value, bound) {
			return false
		}
		for _, arm := range value.Cases {
			if !autoIslandCollectPatternBindingsV2(arm.Pattern, bound) ||
				!autoIslandCollectExprBindingsV2(arm.Guard, bound) ||
				!autoIslandCollectExprBindingsV2(arm.Value, bound) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		bound[value.ErrorLocal] = true
		if !autoIslandCollectExprBindingsV2(value.Call, bound) {
			return false
		}
		for _, arm := range value.Cases {
			if !autoIslandCollectPatternBindingsV2(arm.Pattern, bound) ||
				!autoIslandCollectExprBindingsV2(arm.Guard, bound) ||
				!autoIslandCollectExprBindingsV2(arm.Value, bound) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (p *autoIslandSourceProductV2) stmtsEligible(
	stmts []frontend.Stmt, module string, bound map[string]bool,
) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.ReturnStmt:
			if !p.exprEligible(value.Value, module, bound) {
				return false
			}
		case *frontend.ThrowStmt:
			if !p.exprEligible(value.Value, module, bound) {
				return false
			}
		case *frontend.DeferStmt:
			if !p.stmtsEligible(value.Body, module, bound) {
				return false
			}
		case *frontend.LetStmt:
			hasType := value.Type.Kind != frontend.TypeRefNamed ||
				value.Type.Name != "" || len(value.Type.TypeArgs) != 0
			if autoIslandReservedNameV2(value.Name) ||
				(hasType && !p.typeEligible(value.Type, module)) ||
				!p.exprEligible(value.Value, module, bound) {
				return false
			}
		case *frontend.AssignStmt:
			if !p.exprEligible(value.Target, module, bound) ||
				!p.exprEligible(value.Value, module, bound) ||
				!p.exprEligible(value.CompoundValue, module, bound) {
				return false
			}
		case *frontend.IfStmt:
			if !p.exprEligible(value.Cond, module, bound) ||
				!p.stmtsEligible(value.Then, module, bound) ||
				!p.stmtsEligible(value.Else, module, bound) {
				return false
			}
		case *frontend.IfLetStmt:
			if autoIslandReservedNameV2(value.Name) ||
				!p.patternEligible(value.Pattern, module, bound) ||
				!p.exprEligible(value.Value, module, bound) ||
				!p.stmtsEligible(value.Then, module, bound) ||
				!p.stmtsEligible(value.Else, module, bound) {
				return false
			}
		case *frontend.WhileStmt:
			if !p.exprEligible(value.Cond, module, bound) ||
				!p.stmtsEligible(value.Body, module, bound) {
				return false
			}
		case *frontend.ForRangeStmt:
			if autoIslandReservedNameV2(value.Name) ||
				!p.exprEligible(value.Start, module, bound) ||
				!p.exprEligible(value.End, module, bound) ||
				!p.exprEligible(value.Iterable, module, bound) ||
				!p.stmtsEligible(value.Body, module, bound) {
				return false
			}
		case *frontend.MatchStmt:
			if !p.exprEligible(value.Value, module, bound) {
				return false
			}
			for _, arm := range value.Cases {
				if !p.patternEligible(arm.Pattern, module, bound) ||
					!p.exprEligible(arm.Guard, module, bound) ||
					!p.stmtsEligible(arm.Body, module, bound) {
					return false
				}
			}
		case *frontend.FreeStmt:
			if !p.exprEligible(value.Value, module, bound) {
				return false
			}
		case *frontend.DropStmt:
			if !p.exprEligible(value.Value, module, bound) {
				return false
			}
		case *frontend.UnsafeStmt:
			// Unsafe syntax is not a product capability. Scan every child.
			if !p.stmtsEligible(value.Body, module, bound) {
				return false
			}
		case *frontend.IslandStmt:
			if autoIslandReservedNameV2(value.Name) ||
				!p.exprEligible(value.Size, module, bound) ||
				!p.stmtsEligible(value.Body, module, bound) {
				return false
			}
			p.sawIsland = true
		case *frontend.ExprStmt:
			if !p.exprEligible(value.Expr, module, bound) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
		case *frontend.PrintStmt, *frontend.ExpectStmt:
			// Printing and test/runtime I/O are not in this product.
			return false
		default:
			return false
		}
	}
	return true
}

func (p *autoIslandSourceProductV2) patternEligible(
	pattern frontend.Expr, module string, bound map[string]bool,
) bool {
	switch value := pattern.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.StringLitExpr:
		return true
	case *frontend.IdentExpr:
		return !autoIslandReservedNameV2(value.Name)
	case *frontend.SomePatternExpr:
		return !autoIslandReservedNameV2(value.Name)
	case *frontend.EnumCasePatternExpr:
		root := value.TypeName
		if dot := strings.IndexByte(root, '.'); dot >= 0 {
			root = root[:dot]
		}
		if bound[value.TypeName] || bound[root] {
			return false
		}
		name, ok := p.resolveKnown(value.TypeName, module, p.typeKnown, value.At)
		if !ok || p.enums[name] == nil || !p.enums[name][value.CaseName] {
			return false
		}
		for _, binding := range value.Bindings {
			if autoIslandReservedNameV2(binding) {
				return false
			}
		}
		return true
	case *frontend.FieldAccessExpr:
		return p.enumCaseFieldEligible(value, module, bound)
	default:
		return false
	}
}

func (p *autoIslandSourceProductV2) enumCaseFieldEligible(
	field *frontend.FieldAccessExpr, module string, bound map[string]bool,
) bool {
	owner, ok := field.Base.(*frontend.IdentExpr)
	if !ok || bound[owner.Name] {
		return false
	}
	name, known := p.resolveKnown(owner.Name, module, p.typeKnown, owner.At)
	return known && p.enums[name] != nil && p.enums[name][field.Field]
}

func (p *autoIslandSourceProductV2) exprEligible(
	expr frontend.Expr, module string, bound map[string]bool,
) bool {
	switch value := expr.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.StringLitExpr:
		return true
	case *frontend.IdentExpr:
		if bound[value.Name] {
			return true
		}
		// A function name used as a value can become an indirect call.
		if _, known := p.resolveKnown(value.Name, module,
			func(name string) bool { return p.funcs[name] }, value.At); known {
			return false
		}
		name, known := p.resolveKnown(value.Name, module,
			func(name string) bool { return p.constructors[name] }, value.At)
		if !known {
			return false
		}
		last := strings.LastIndexByte(name, '.')
		if last < 0 {
			return false
		}
		typeName, caseName := name[:last], name[last+1:]
		return p.enums[typeName] != nil && p.enums[typeName][caseName]
	case *frontend.BinaryExpr:
		return p.exprEligible(value.Left, module, bound) &&
			p.exprEligible(value.Right, module, bound)
	case *frontend.UnaryExpr:
		return p.exprEligible(value.X, module, bound)
	case *frontend.TryExpr:
		return p.exprEligible(value.X, module, bound)
	case *frontend.CallExpr:
		if len(value.TypeArgs) != 0 || value.Name == "" {
			return false
		}
		root := value.Name
		if dot := strings.IndexByte(root, '.'); dot >= 0 {
			root = root[:dot]
		}
		if bound[value.Name] || bound[root] {
			return false
		}
		name := value.Name
		if alias, ok := semantics.ResolveBuiltinAlias(name); ok {
			name = alias
		}
		if p.builtins[name] {
			if p.imports[module][root] != "" {
				return false
			}
			if strings.HasPrefix(name, "core.island_") {
				p.sawIsland = true
			}
		} else {
			known := func(name string) bool {
				return p.funcs[name] || p.constructors[name]
			}
			if _, ok := p.resolveKnown(value.Name, module, known, value.At); !ok {
				return false
			}
		}
		for _, arg := range value.Args {
			if !p.exprEligible(arg, module, bound) {
				return false
			}
		}
		return true
	case *frontend.StructLitExpr:
		if !p.typeEligible(value.Type, module) {
			return false
		}
		name, ok := p.resolveKnown(value.Type.Name, module,
			func(name string) bool { return p.structs[name] }, value.At)
		if !ok || !p.structs[name] {
			return false
		}
		for _, field := range value.Fields {
			if autoIslandReservedNameV2(field.Name) ||
				!p.exprEligible(field.Value, module, bound) {
				return false
			}
		}
		return true
	case *frontend.FieldAccessExpr:
		return p.enumCaseFieldEligible(value, module, bound) ||
			(value.Field != "" && p.exprEligible(value.Base, module, bound))
	case *frontend.IndexExpr:
		return p.exprEligible(value.Base, module, bound) &&
			p.exprEligible(value.Index, module, bound)
	case *frontend.MatchExpr:
		if !p.exprEligible(value.Value, module, bound) {
			return false
		}
		for _, arm := range value.Cases {
			if !p.patternEligible(arm.Pattern, module, bound) ||
				!p.exprEligible(arm.Guard, module, bound) ||
				!p.exprEligible(arm.Value, module, bound) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		if !p.exprEligible(value.Call, module, bound) {
			return false
		}
		for _, arm := range value.Cases {
			if !p.patternEligible(arm.Pattern, module, bound) ||
				!p.exprEligible(arm.Guard, module, bound) ||
				!p.exprEligible(arm.Value, module, bound) {
				return false
			}
		}
		return true
	default:
		// Await, closures, raw-address expressions and new syntax stay Legacy.
		return false
	}
}

type autoIslandBuiltinContractV2 struct {
	params  []string
	result  string
	effects []string
	unsafe  string
}

// autoIslandCanonicalBuiltinsV2 returns the builtins an automatic island
// product may call. The builtin manifest is fixed for the process, so the table
// is built once; callers only read it.
var autoIslandCanonicalBuiltinsV2 = sync.OnceValues(buildAutoIslandCanonicalBuiltinsV2)

func buildAutoIslandCanonicalBuiltinsV2() (map[string]bool, bool) {
	expected := map[string]autoIslandBuiltinContractV2{
		"core.island_new":   {[]string{"i32"}, "island", []string{"alloc", "islands", "mem"}, "always"},
		"core.island_reset": {[]string{"island"}, "island", []string{"islands", "mem"}, "always"},
	}
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		expected["core.island_make_"+element] = autoIslandBuiltinContractV2{
			[]string{"island", "i32"}, "[]" + element,
			[]string{"alloc", "islands", "mem"}, "conditional",
		}
		expected["core.make_"+element] = autoIslandBuiltinContractV2{
			[]string{"i32"}, "[]" + element,
			[]string{"alloc", "mem"}, "never",
		}
	}
	manifest, err := semantics.DescribeBuiltins()
	if err != nil {
		return nil, false
	}
	allowed := make(map[string]bool, len(expected))
	for _, entry := range manifest {
		contract, ok := expected[entry.Name]
		if !ok {
			continue
		}
		if !slices.Equal(entry.ParamTypes, contract.params) ||
			entry.ReturnType != contract.result ||
			!slices.Equal(entry.Effects, contract.effects) ||
			entry.UnsafePolicy != contract.unsafe {
			return nil, false
		}
		allowed[entry.Name] = true
	}
	return allowed, len(allowed) == len(expected)
}
