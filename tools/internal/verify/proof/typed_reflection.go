package proof

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
)

func reflectionReadMethod(name string) bool {
	switch name {
	case "IsValid", "IsNil", "IsZero", "Kind", "Len", "Cap", "Bool", "Int", "Uint",
		"Float", "Complex", "String", "Bytes", "CanInterface", "CanAddr", "CanSet",
		"NumField", "NumMethod", "Elem", "Field", "FieldByName", "Index", "MapIndex",
		"MapKeys", "Interface", "Type", "Name", "PkgPath", "Size", "Align", "Bits", "Pointer":
		return true
	}
	return false
}

// Follow only local, single-assignment reflect values. A parameter, mutation,
// escape, or value from an unknown call does not establish provenance.
func (s *TypedProcessClassifier) safeReflectionReceiver(
	info *types.Info, expr ast.Expr, parents map[ast.Node]ast.Node, seen map[types.Object]bool,
) bool {
	switch expr := expr.(type) {
	case *ast.ParenExpr:
		return s.safeReflectionReceiver(info, expr.X, parents, seen)
	case *ast.CallExpr:
		selector, ok := expr.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := info.Uses[selector.Sel].(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" {
			return false
		}
		if fn.Name() == "ValueOf" || fn.Name() == "TypeOf" {
			if len(expr.Args) != 1 {
				return false
			}
			reads, known := s.reflectionType(info.TypeOf(expr.Args[0]))
			return known && !reads
		}
		return reflectionReadMethod(fn.Name()) &&
			s.safeReflectionReceiver(info, selector.X, parents, seen)
	case *ast.Ident:
		object, ok := info.Uses[expr].(*types.Var)
		if !ok || seen[object] {
			return false
		}
		seen[object] = true
		if s.safeLocalReflectionValue(info, expr, object, parents) {
			return true
		}
		var init ast.Expr
		for node := range parents {
			id, ok := node.(*ast.Ident)
			if !ok {
				continue
			}
			if info.Defs[id] == object {
				switch definition := parents[id].(type) {
				case *ast.AssignStmt:
					if len(definition.Lhs) == 1 && len(definition.Rhs) == 1 {
						init = definition.Rhs[0]
					}
				case *ast.ValueSpec:
					if len(definition.Names) == 1 && len(definition.Values) == 1 {
						init = definition.Values[0]
					}
				}
			}
			if info.Uses[id] == object {
				selector, ok := parents[id].(*ast.SelectorExpr)
				if !ok || selector.X != id || !reflectionReadMethod(selector.Sel.Name) {
					return false
				}
			}
		}
		return init != nil && s.safeReflectionReceiver(info, init, parents, seen)
	}
	return false
}

type reflectionSummary struct {
	reads bool
	known bool
}

func (s *TypedProcessClassifier) reflectionType(t types.Type) (bool, bool) {
	if t == nil {
		return false, false
	}
	name := types.TypeString(t, func(pkg *types.Package) string { return pkg.Path() })
	if summary, ok := s.reflection[name]; ok {
		return summary.reads, summary.known
	}
	reads, known := walkReflectionType(t, map[types.Type]bool{}, s.reflectionInterface)
	s.reflection[name] = reflectionSummary{reads, known}
	return reads, known
}

// An interface is closed when an internal unexported method seals it, or no
// external source in the closure declares its chosen method name.
func (s *TypedProcessClassifier) reflectionInterface(
	t types.Type, seen map[types.Type]bool,
) (bool, bool) {
	iface, ok := t.Underlying().(*types.Interface)
	if !ok {
		return false, false
	}
	iface.Complete()
	var anchor *types.Func
	sealed := false
	for i := 0; i < iface.NumMethods(); i++ {
		method := iface.Method(i)
		if !method.Exported() && method.Pkg() != nil &&
			strings.HasPrefix(method.Pkg().Path(), "tetra_language/") &&
			strings.Contains(method.Pkg().Path(), "/internal/") {
			anchor, sealed = method, true
			break
		}
	}
	if !sealed {
		if s.externalProjectImports() || !s.indexExternalMethodNames() {
			return false, false
		}
		for i := 0; i < iface.NumMethods(); i++ {
			method := iface.Method(i)
			if !s.externalNames[method.Name()] {
				anchor = method
				break
			}
		}
	}
	if anchor == nil {
		return false, false
	}
	s.indexMethods()
	if s.methodErr != nil {
		return false, false
	}
	var candidates []types.Type
	for _, source := range s.methods[anchor.Name()] {
		if sealed && plainImport(source.meta.ImportPath) != anchor.Pkg().Path() {
			continue
		}
		pkg, err := s.check(source.meta)
		if err != nil {
			return false, false
		}
		fn := pkg.functions[source.key]
		if fn == nil {
			return false, false
		}
		object, ok := pkg.info.Defs[fn.Name].(*types.Func)
		if !ok {
			return false, false
		}
		receiver := object.Type().(*types.Signature).Recv().Type()
		candidates = append(candidates, receiver)
		if _, pointer := receiver.(*types.Pointer); !pointer {
			candidates = append(candidates, types.NewPointer(receiver))
		}
	}
	// An embedding can promote even an unexported interface method. Check the
	// fields of those types too, including unnamed struct literals.
	for _, meta := range s.embedding {
		pkg, err := s.check(meta)
		if err != nil {
			return false, false
		}
		for _, structure := range pkg.structs {
			t := pkg.info.TypeOf(structure)
			if t == nil {
				return false, false
			}
			candidates = append(candidates, t, types.NewPointer(t))
		}
	}
	reads, known, count := false, true, 0
	for _, candidate := range candidates {
		if !mayImplement(candidate, iface) {
			continue
		}
		count++
		fieldReads, fieldKnown := walkReflectionType(candidate, seen, s.reflectionInterface)
		reads, known = reads || fieldReads, known && fieldKnown
	}
	return reads, known && !reads && count != 0
}

// A generic external type can have methods instantiated with project types,
// even when its own package does not import the project. Index method names
// and interface methods, including those promoted through embedding.
func (s *TypedProcessClassifier) indexExternalMethodNames() bool {
	if s.externalNames != nil {
		return s.externalErr == nil
	}
	s.externalNames = map[string]bool{}
	for _, pkg := range s.packages {
		if strings.HasPrefix(pkg.ImportPath, "tetra_language/") {
			continue
		}
		files := append(append([]string(nil), pkg.GoFiles...), pkg.CgoFiles...)
		if len(files) == 0 {
			s.externalErr = fmt.Errorf("external method sources are unavailable")
			return false
		}
		for _, name := range files {
			if !filepath.IsLocal(name) || !filepath.IsAbs(pkg.Dir) {
				s.externalErr = fmt.Errorf("external method source path is unknown")
				return false
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, name), nil,
				parser.SkipObjectResolution)
			if err != nil {
				s.externalErr = err
				return false
			}
			ast.Inspect(file, func(node ast.Node) bool {
				switch value := node.(type) {
				case *ast.FuncDecl:
					if value.Recv != nil {
						s.externalNames[value.Name.Name] = true
					}
				case *ast.InterfaceType:
					for _, field := range value.Methods.List {
						for _, id := range field.Names {
							s.externalNames[id.Name] = true
						}
					}
				}
				return true
			})
		}
	}
	return true
}

func (s *TypedProcessClassifier) externalProjectImports() bool {
	for _, pkg := range s.packages {
		if pkg.Standard || strings.HasPrefix(pkg.ImportPath, "tetra_language/") {
			continue
		}
		for _, path := range pkg.Imports {
			if strings.HasPrefix(path, "tetra_language/") {
				return true
			}
		}
	}
	return false
}

func projectTypeInSignature(t types.Type) bool {
	sig, ok := t.(*types.Signature)
	if !ok {
		return false
	}
	var contains func(types.Type, map[types.Type]bool) bool
	contains = func(t types.Type, seen map[types.Type]bool) bool {
		t = types.Unalias(t)
		if seen[t] {
			return false
		}
		seen[t] = true
		switch value := t.(type) {
		case *types.Named:
			return value.Obj().Pkg() != nil &&
				strings.HasPrefix(value.Obj().Pkg().Path(), "tetra_language/")
		case *types.Pointer:
			return contains(value.Elem(), seen)
		case *types.Slice:
			return contains(value.Elem(), seen)
		case *types.Array:
			return contains(value.Elem(), seen)
		case *types.Map:
			return contains(value.Key(), seen) || contains(value.Elem(), seen)
		case *types.Chan:
			return contains(value.Elem(), seen)
		}
		return false
	}
	for _, tuple := range []*types.Tuple{sig.Params(), sig.Results()} {
		for i := 0; i < tuple.Len(); i++ {
			if contains(tuple.At(i).Type(), map[types.Type]bool{}) {
				return true
			}
		}
	}
	return false
}

// Distinct go/types importers can represent the same named type separately.
// A signature match is an over-approximation and can only add candidates.
func mayImplement(candidate types.Type, iface *types.Interface) bool {
	if types.Implements(candidate, iface) {
		return true
	}
	set := types.NewMethodSet(candidate)
	for i := 0; i < iface.NumMethods(); i++ {
		want := iface.Method(i)
		found := false
		for j := 0; j < set.Len(); j++ {
			got := set.At(j).Obj()
			if got.Name() != want.Name() || !want.Exported() &&
				(got.Pkg() == nil || want.Pkg() == nil || got.Pkg().Path() != want.Pkg().Path()) {
				continue
			}
			if methodSignature(got.Type()) == methodSignature(want.Type()) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
