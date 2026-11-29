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

// Recorder output is private, but marshaling and formatting can run project code.
func (s *TypedProcessClassifier) ledgerCallbacks(
	pkg *typedPackage, call *ast.CallExpr, key string,
) ([]reachedMethod, error) {
	var methods []reachedMethod
	var value ast.Expr
	switch key {
	case "Build.Finish":
		value = call.Args[0]
		if !nilLiteral(pkg.info, call.Args[1]) {
			t := pkg.info.TypeOf(call.Args[1])
			if t == nil {
				return nil, fmt.Errorf("ledger error callback type is unknown")
			}
			if _, ok := types.Unalias(t).Underlying().(*types.Interface); ok {
				if !s.externalErrorCallbacksAbsent() {
					return nil, fmt.Errorf("external error callbacks are unresolved")
				}
				found, err := s.interfaceMethods(t, "Error")
				if err != nil {
					return nil, err
				}
				methods = append(methods, found...)
			} else {
				found, err := s.ledgerTypeMethods(pkg, t, "Error")
				if err != nil {
					return nil, err
				}
				methods = append(methods, found...)
			}
		}
	case "Build.RecordValue":
		value = call.Args[1]
	case "CaptureIR":
		value = call.Args[1]
	case "BeginBuild":
		if len(call.Args) != 5 {
			return nil, fmt.Errorf("ledger build arguments are unknown")
		}
		value = call.Args[3]
	case "BeginNamedBuild":
		if len(call.Args) != 5 {
			return nil, fmt.Errorf("ledger named build arguments are unknown")
		}
		value = call.Args[4]
	case "Build.Refuse", "Unrecordable", "Enabled", "AcquireIncrementalSession",
		"RegisterIncrementalSession":
		return nil, nil
	default:
		return nil, fmt.Errorf("ledger callback boundary is unknown")
	}
	if nilLiteral(pkg.info, value) {
		return methods, nil
	}
	found, err := s.ledgerMarshalMethods(pkg, pkg.info.TypeOf(value), map[types.Type]bool{})
	if err != nil {
		return nil, err
	}
	methods = append(methods, found...)
	// Finish and BeginBuild format a JSON error. A marshaler may return a
	// project error whose Error method has its own observable behavior.
	if len(found) > 0 && (key == "Build.Finish" || key == "BeginBuild" || key == "BeginNamedBuild") {
		if !s.externalErrorCallbacksAbsent() {
			return nil, fmt.Errorf("external serialization errors are unresolved")
		}
		errors, err := s.interfaceMethods(types.Universe.Lookup("error").Type(), "Error")
		if err != nil {
			return nil, err
		}
		methods = append(methods, errors...)
	}
	return methods, nil
}

func (s *TypedProcessClassifier) ledgerMarshalMethods(
	pkg *typedPackage, t types.Type, seen map[types.Type]bool,
) ([]reachedMethod, error) {
	if t == nil {
		return nil, fmt.Errorf("ledger value type is unknown")
	}
	t = types.Unalias(t)
	if seen[t] {
		return nil, nil
	}
	seen[t] = true
	var methods []reachedMethod
	for _, name := range []string{"MarshalJSON", "MarshalText"} {
		found, err := s.ledgerTypeMethods(pkg, t, name)
		if err != nil {
			return nil, err
		}
		methods = append(methods, found...)
	}
	var children []types.Type
	switch value := t.Underlying().(type) {
	case *types.Basic:
	case *types.Pointer:
		children = append(children, value.Elem())
	case *types.Slice:
		children = append(children, value.Elem())
	case *types.Array:
		children = append(children, value.Elem())
	case *types.Map:
		children = append(children, value.Key(), value.Elem())
	case *types.Struct:
		for i := 0; i < value.NumFields(); i++ {
			children = append(children, value.Field(i).Type())
		}
	default:
		return nil, fmt.Errorf("ledger value has an unresolved dynamic type")
	}
	for _, child := range children {
		found, err := s.ledgerMarshalMethods(pkg, child, seen)
		if err != nil {
			return nil, err
		}
		methods = append(methods, found...)
	}
	return methods, nil
}

func (s *TypedProcessClassifier) ledgerTypeMethods(
	pkg *typedPackage, t types.Type, name string,
) ([]reachedMethod, error) {
	var methods []reachedMethod
	variants := []types.Type{t}
	if _, ok := t.(*types.Pointer); !ok {
		variants = append(variants, types.NewPointer(t))
	}
	seen := map[*types.Func]bool{}
	for _, variant := range variants {
		object, _, _ := types.LookupFieldOrMethod(variant, true, nil, name)
		fn, ok := object.(*types.Func)
		if !ok || fn.Pkg() == nil || seen[fn] {
			continue
		}
		if !strings.HasPrefix(fn.Pkg().Path(), "tetra_language/") {
			if !s.packages[fn.Pkg().Path()].Standard {
				return nil, fmt.Errorf("external ledger callback %s is unresolved", name)
			}
			continue
		}
		seen[fn] = true
		source, err := s.sourcePackage(pkg, fn.Pkg().Path())
		if err != nil {
			return nil, err
		}
		decl := source.functions[typedFunctionKey(fn)]
		if decl == nil {
			return nil, fmt.Errorf("ledger callback %s is unavailable", name)
		}
		methods = append(methods, reachedMethod{source, decl})
	}
	return methods, nil
}

// Nonstandard dependency errors can invoke project callbacks through fields.
// Until those methods are scanned, do not assume that such an error is inert.
func (s *TypedProcessClassifier) externalErrorCallbacksAbsent() bool {
	if s.externalErrors != 0 {
		return s.externalErrors == 1
	}
	s.externalErrors = 2
	for _, pkg := range s.packages {
		if pkg.Standard || strings.HasPrefix(pkg.ImportPath, "tetra_language/") {
			continue
		}
		files := append(append([]string(nil), pkg.GoFiles...), pkg.CgoFiles...)
		if len(files) == 0 || !filepath.IsAbs(pkg.Dir) {
			return false
		}
		for _, name := range files {
			if !filepath.IsLocal(name) {
				return false
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, name), nil,
				parser.SkipObjectResolution)
			if err != nil {
				return false
			}
			found := false
			ast.Inspect(file, func(node ast.Node) bool {
				switch value := node.(type) {
				case *ast.FuncDecl:
					found = found || value.Recv != nil && value.Name.Name == "Error"
				case *ast.InterfaceType:
					for _, field := range value.Methods.List {
						for _, id := range field.Names {
							found = found || id.Name == "Error"
						}
					}
				}
				return !found
			})
			if found {
				return false
			}
		}
	}
	s.externalErrors = 1
	return true
}
