package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func worldFilesImportsFirst(world *module.World) []*frontend.FileAST {
	if world == nil || len(world.Files) == 0 {
		return nil
	}
	if len(world.ByModule) == 0 {
		return append([]*frontend.FileAST(nil), world.Files...)
	}
	out := make([]*frontend.FileAST, 0, len(world.Files))
	seen := map[string]bool{}
	var visit func(*frontend.FileAST)
	visit = func(file *frontend.FileAST) {
		if file == nil {
			return
		}
		key := file.Module
		if key == "" {
			key = file.Path
		}
		if seen[key] {
			return
		}
		seen[key] = true
		for _, imp := range file.Imports {
			visit(world.ByModule[imp.Path])
		}
		out = append(out, file)
	}
	for _, file := range world.Files {
		visit(file)
	}
	return out
}
