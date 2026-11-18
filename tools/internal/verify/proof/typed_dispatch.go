package proof

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

type methodSource struct {
	meta listedPackage
	key  string
}

type dispatchKey struct {
	receiver types.Type
	name     string
}

type reachedMethod struct {
	pkg *typedPackage
	fn  *ast.FuncDecl
}

type dispatchResult struct {
	methods []reachedMethod
	err     error
}

// indexMethods includes unexported receiver types, which export data can omit.
func (s *TypedProcessClassifier) indexMethods() {
	if s.methods != nil || s.methodErr != nil {
		return
	}
	s.methods = map[string][]methodSource{}
	var packages []listedPackage
	testVariants := map[string]bool{}
	for _, meta := range s.packages {
		if meta.ForTest != "" {
			testVariants[meta.Dir+"\x00"+meta.Name] = true
		}
	}
	for _, meta := range s.packages {
		if !strings.HasPrefix(meta.ImportPath, "tetra_language/") || len(meta.GoFiles) == 0 ||
			strings.HasSuffix(meta.ImportPath, ".test") ||
			meta.ForTest == "" && testVariants[meta.Dir+"\x00"+meta.Name] {
			continue
		}
		rel, err := filepath.Rel(s.root, meta.Dir)
		if err != nil || !filepath.IsLocal(rel) {
			s.methodErr = errors.New("project method source is outside the image")
			return
		}
		packages = append(packages, meta)
	}
	sort.Slice(packages, func(i, j int) bool {
		return packages[i].ImportPath < packages[j].ImportPath
	})
	for _, meta := range packages {
		embedded := false
		for _, name := range meta.GoFiles {
			if !filepath.IsLocal(name) {
				s.methodErr = errors.New("project method source path is not local")
				return
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(meta.Dir, name), nil, 0)
			if err != nil {
				s.methodErr = fmt.Errorf("project method source %s: %w", name, err)
				return
			}
			ast.Inspect(file, func(node ast.Node) bool {
				if structure, ok := node.(*ast.StructType); ok && hasEmbeddedField(structure) {
					embedded = true
				}
				return true
			})
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
					continue
				}
				receiver := receiverName(fn.Recv.List[0].Type)
				if receiver == "" {
					s.methodErr = fmt.Errorf("method receiver %s is unknown", fn.Name.Name)
					return
				}
				s.methods[fn.Name.Name] = append(s.methods[fn.Name.Name],
					methodSource{meta: meta, key: receiver + "." + fn.Name.Name})
			}
		}
		if embedded {
			s.embedding = append(s.embedding, meta)
		}
	}
}

func hasEmbeddedField(structure *ast.StructType) bool {
	for _, field := range structure.Fields.List {
		if len(field.Names) == 0 {
			return true
		}
	}
	return false
}

func receiverName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		return receiverName(expr.X)
	case *ast.IndexExpr:
		return receiverName(expr.X)
	case *ast.IndexListExpr:
		return receiverName(expr.X)
	case *ast.ParenExpr:
		return receiverName(expr.X)
	}
	return ""
}

// The signature fallback covers promoted methods and named types imported from
// distinct export-data instances. It may scan extra methods, but never skips one
// merely because a receiver is embedded in the type implementing the interface.
func (s *TypedProcessClassifier) interfaceMethods(
	receiver types.Type, name string,
) ([]reachedMethod, error) {
	key := dispatchKey{receiver, name}
	if cached, ok := s.dispatch[key]; ok {
		return cached.methods, cached.err
	}
	result := s.findInterfaceMethods(receiver, name)
	s.dispatch[key] = result
	return result.methods, result.err
}

func (s *TypedProcessClassifier) findInterfaceMethods(
	receiver types.Type, name string,
) dispatchResult {
	iface, ok := types.Unalias(receiver).Underlying().(*types.Interface)
	if !ok {
		return dispatchResult{err: errors.New("interface dispatch has no interface method set")}
	}
	iface.Complete()
	var requested *types.Func
	for i := 0; i < iface.NumMethods(); i++ {
		method := iface.Method(i)
		if method.Name() == name {
			requested = method
			break
		}
	}
	if requested == nil {
		return dispatchResult{err: fmt.Errorf("interface method %s is unavailable", name)}
	}
	s.indexMethods()
	if s.methodErr != nil {
		return dispatchResult{err: s.methodErr}
	}
	qualifier := func(pkg *types.Package) string { return pkg.Path() }
	want := methodSignature(requested.Type())
	result := dispatchResult{}
	for _, source := range s.methods[name] {
		pkg, err := s.check(source.meta)
		if err != nil {
			return dispatchResult{err: fmt.Errorf("interface method package %s: %w",
				source.meta.ImportPath, err)}
		}
		fn := pkg.functions[source.key]
		if fn == nil {
			return dispatchResult{err: fmt.Errorf("interface method %s is unavailable", source.key)}
		}
		object, ok := pkg.info.Defs[fn.Name].(*types.Func)
		if !ok {
			return dispatchResult{err: fmt.Errorf("interface method %s has no type", source.key)}
		}
		if !requested.Exported() && (requested.Pkg() == nil || object.Pkg() == nil ||
			requested.Pkg().Path() != object.Pkg().Path()) {
			continue
		}
		sig := object.Type().(*types.Signature)
		recv := sig.Recv().Type()
		implements := types.Implements(recv, iface)
		if _, pointer := recv.(*types.Pointer); !pointer {
			implements = implements || types.Implements(types.NewPointer(recv), iface)
		}
		if implements || methodSignature(sig) == want {
			result.methods = append(result.methods, reachedMethod{pkg, fn})
		}
	}
	if len(result.methods) == 0 && !s.standardInterface(receiver) {
		result.err = fmt.Errorf("interface dispatch %s on %s has no resolvable project method", name,
			types.TypeString(receiver, qualifier))
	}
	return result
}

// Parameter names do not affect method identity. Named types are rendered by
// import path because separate export-data importers create distinct objects.
func methodSignature(t types.Type) string {
	sig, ok := t.(*types.Signature)
	if !ok {
		return ""
	}
	qualifier := func(pkg *types.Package) string { return pkg.Path() }
	var out strings.Builder
	for _, tuple := range []*types.Tuple{sig.Params(), sig.Results()} {
		out.WriteByte('(')
		for i := 0; i < tuple.Len(); i++ {
			if i != 0 {
				out.WriteByte(',')
			}
			out.WriteString(types.TypeString(types.Unalias(tuple.At(i).Type()), qualifier))
		}
		out.WriteByte(')')
	}
	if sig.Variadic() {
		out.WriteString("...")
	}
	return out.String()
}

// A named standard-library interface without project implementers stays within
// the external library. Anonymous and project interfaces remain unresolved.
func (s *TypedProcessClassifier) standardInterface(receiver types.Type) bool {
	named, ok := types.Unalias(receiver).(*types.Named)
	if !ok {
		return false
	}
	object := named.Obj()
	if object.Pkg() == nil {
		return object.Name() == "error"
	}
	return s.packages[object.Pkg().Path()].Standard
}
