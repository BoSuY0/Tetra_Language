package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/cli/internal/cmd/lsp"
	"tetra_language/compiler"
)

func runLSP(args []string, stdout, stderr io.Writer) int {
	return lsp.Run(args, os.Stdin, stdout, stderr, resolveLSPWorkspace)
}

type projectEditorWorkspace struct {
	ctx   context.Context
	roots []string
}

func resolveLSPWorkspace(
	ctx context.Context, roots []string, overlay map[string][]byte,
) lsp.WorkspaceSources {
	view := projectEditorWorkspace{ctx: ctx, roots: roots}
	sources := map[string]compiler.LSPEditorFile{}
	projects := map[string]compiler.WorldOptions{}
	for path, content := range overlay {
		sources[path] = compiler.LSPEditorFile{Path: path, Source: content,
			ReadOnly: lspCachedPackage(path)}
	}
	rootSet := map[string]bool{}
	for _, root := range view.roots {
		rootSet[root] = true
	}
	for path := range overlay {
		if view.ctx.Err() != nil {
			return lsp.WorkspaceSources{}
		}
		if !filepath.IsAbs(path) {
			continue
		}
		if _, root, found, _ := findProjectCapsule(filepath.Dir(path)); found {
			rootSet[root] = true
		} else if len(view.roots) == 0 {
			rootSet[filepath.Dir(path)] = true
		}
	}
	for root := range rootSet {
		view.addWorkspace(root, projects, sources, overlay)
	}
	paths := make([]string, 0, len(sources))
	for path := range sources {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	files := make([]compiler.LSPEditorFile, 0, len(paths))
	for _, path := range paths {
		files = append(files, sources[path])
	}

	options := make(map[string]compiler.WorldOptions, len(overlay))
	for path := range overlay {
		options[path] = view.worldFor(path, projects)
	}
	return lsp.WorkspaceSources{Files: files, Options: options}
}

func (view *projectEditorWorkspace) addWorkspace(
	root string,
	projects map[string]compiler.WorldOptions,
	sources map[string]compiler.LSPEditorFile,
	overlay map[string][]byte,
) {
	if view.ctx.Err() != nil {
		return
	}
	if ws, err := loadWorkspace(root); err == nil {
		for _, member := range ws.Members {
			view.addProject(filepath.Join(ws.Root, filepath.FromSlash(member)), projects, sources, overlay)
		}
	}
	view.addProject(root, projects, sources, overlay)
}

func (view *projectEditorWorkspace) addProject(
	root string,
	projects map[string]compiler.WorldOptions,
	sources map[string]compiler.LSPEditorFile,
	overlay map[string][]byte,
) {
	if _, found := projects[root]; found || view.ctx.Err() != nil {
		return
	}
	manifest, err := readProjectPackage(root)
	if err != nil {
		view.indexRoot(root, false, sources, overlay)
		projects[root] = compiler.WorldOptions{}
		return
	}
	rootOpt := compiler.WorldOptions{Root: root, SourceRoots: projectSourceRoots(manifest)}
	packages, _, _, err := resolveProjectPackages(view.ctx, root, manifest, false, true)
	if err == nil {
		roots, _, err := walkProjectDependencyGraph(root, manifest,
			map[string]int{root: projectDependencyVisiting}, []string{root}, packages)
		if err == nil {
			rootOpt.DependencyRoots = roots
			for _, dep := range roots {
				readOnly := !view.editable(dep.Root)
				for _, source := range dep.SourceRoots {
					view.indexRoot(filepath.Join(dep.Root, source), readOnly, sources, overlay)
				}
			}
		}
	}
	rootOpt.DependencyRoots, _ = appendProjectStdlibDependencyRoot(root, rootOpt.DependencyRoots)
	projects[root] = rootOpt
	for _, source := range rootOpt.SourceRoots {
		view.indexRoot(filepath.Join(root, source), false, sources, overlay)
	}
}

func (view *projectEditorWorkspace) editable(path string) bool {
	if lspCachedPackage(path) {
		return false
	}
	if len(view.roots) == 0 {
		return true
	}
	for _, root := range view.roots {
		if lspPathInside(root, path) {
			return true
		}
	}
	return false
}

func lspCachedPackage(path string) bool {
	return strings.Contains(filepath.ToSlash(path), "/.tetra_cache/")
}

func lspPathInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (view *projectEditorWorkspace) indexRoot(
	root string, readOnly bool, src map[string]compiler.LSPEditorFile, overlay map[string][]byte,
) {
	_ = filepath.WalkDir(root, func(path string, ent os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if view.ctx.Err() != nil || len(src) >= 8192 {
			return filepath.SkipAll
		}
		if ent.IsDir() && path != root && (strings.HasPrefix(ent.Name(), ".") ||
			ent.Name() == "node_modules" || ent.Name() == "vendor") {
			return filepath.SkipDir
		}
		if !ent.Type().IsRegular() || (!isCLIManagedSourceFile(path) &&
			filepath.Ext(path) != compiler.T4InterfaceExtension) {
			return nil
		}
		locked := readOnly || !view.editable(path)
		if buffer, found := overlay[path]; found {
			src[path] = compiler.LSPEditorFile{Path: path, Source: buffer, ReadOnly: locked}
			return nil
		}
		if _, exists := src[path]; !exists {
			info, err := ent.Info()
			if err != nil || info.Size() > 1<<20 {
				return nil
			}
			if raw, err := os.ReadFile(path); err == nil {
				src[path] = compiler.LSPEditorFile{Path: path, Source: raw, ReadOnly: locked}
			}
		}
		return nil
	})
}

func (view *projectEditorWorkspace) worldFor(
	path string, projects map[string]compiler.WorldOptions,
) compiler.WorldOptions {
	var best string
	for root := range projects {
		if len(root) > len(best) && lspPathInside(root, path) {
			best = root
		}
	}
	if best != "" {
		opt := projects[best]
		if !isCLIManagedSourceFile(path) {
			return compiler.WorldOptions{}
		}
		if opt.Root != "" {
			return opt
		}
	}
	roots, _ := appendProjectStdlibDependencyRoot(filepath.Dir(path), nil)
	return compiler.WorldOptions{DependencyRoots: roots}
}
