package semantics

import "tetra_language/compiler/internal/frontend"

// For an originally implicit-public module, generated declarations must not
// switch fileUsesExplicitPublic to explicit mode. Source flags stay unchanged.
// The caller proves the original mode and supplies only a private clone.
func preserveClosureSourceVisibilityV9(file *frontend.FileAST) {
	for _, decl := range file.Enums {
		decl.Public = false
	}
	for _, decl := range file.Structs {
		decl.Public = false
	}
	for _, decl := range file.Funcs {
		decl.Public = false
	}
}
