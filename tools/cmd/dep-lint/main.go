package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/frontend/surfacebundle"
	"tetra_language/compiler/frontend/syntax"
)

const (
	compiler = "tetra_language/compiler/"
	maxLines = 2000
)

var versioned = regexp.MustCompile(`_v[0-9]+(_[[:alnum:]_]+)?\.go$`)

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/cmd/dep-lint (from the repository root)")
		os.Exit(2)
	}
	errors := check(".")
	for _, err := range errors {
		fmt.Fprintln(os.Stderr, err)
	}
	if len(errors) != 0 {
		os.Exit(1)
	}
	fmt.Println("dep-lint: compiler boundaries, source layout, and core library are valid")
}

func check(root string) []string {
	graph := map[string][]string{}
	var issues []string

	for _, dir := range []string{"compiler", "cli", "runtime", "lib/core"} {
		err := scan(filepath.Join(root, dir), func(path string) error {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "lib/core/") {
				if err := checkCore(path, rel); err != nil {
					issues = append(issues, err.Error())
				}
				return nil
			}
			if filepath.Ext(path) != ".go" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if versioned.MatchString(rel) {
				issues = append(issues, rel+": use a file name that describes its purpose")
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, src,
				parser.ImportsOnly|parser.ParseComments)
			if err != nil {
				return err
			}
			lines := strings.Count(string(src), "\n")
			if len(src) != 0 && src[len(src)-1] != '\n' {
				lines++
			}
			if lines > maxLines && !ast.IsGenerated(f) {
				issues = append(issues, fmt.Sprintf("%s: %d lines (maximum %d)",
					rel, lines, maxLines))
			}
			if strings.HasPrefix(rel, "compiler/") && !strings.HasSuffix(rel, "_test.go") {
				addImports(graph, "tetra_language/"+filepath.ToSlash(filepath.Dir(rel)), f)
			}
			return nil
		})
		if err != nil {
			issues = append(issues, err.Error())
		}
	}

	for _, limit := range [][2]string{{"frontend", "codegen"}, {"sema", "link"}} {
		for from := range graph {
			if !inside(from, compiler+limit[0]) {
				continue
			}
			if path := reaches(graph, from, compiler+limit[1]); path != nil {
				issues = append(issues, "compiler boundary: "+strings.Join(path, " -> "))
			}
		}
	}
	if err := checkEntryPoints(root); err != nil {
		issues = append(issues, err.Error())
	}
	slices.Sort(issues)
	return issues
}

func checkEntryPoints(root string) error {
	entry := filepath.Join(root, "cli", "cmd", "tetra")
	files, err := os.ReadDir(entry)
	if err != nil {
		return err
	}
	lines := 0
	for _, file := range files {
		if file.IsDir() {
			return fmt.Errorf("cli/cmd/tetra: subdirectory %s belongs with the commands", file.Name())
		}
		raw, err := os.ReadFile(filepath.Join(entry, file.Name()))
		if err != nil {
			return err
		}
		lines += strings.Count(string(raw), "\n")
	}
	if len(files) >= 5 || lines >= 200 {
		return fmt.Errorf("cli/cmd/tetra: require fewer than 5 files and 200 lines")
	}
	tools, err := os.ReadDir(filepath.Join(root, "tools", "cmd"))
	if err != nil {
		return err
	}
	if len(tools) >= 10 {
		return fmt.Errorf("tools/cmd: require fewer than 10 entries")
	}
	return nil
}

func scan(root string, visit func(string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") ||
				d.Name() == "testdata" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			return visit(path)
		}
		return nil
	})
}

func checkCore(path, rel string) error {
	switch filepath.Ext(path) {
	case ".t4", ".tetra":
	default:
		return nil
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	f, err := frontend.ParseFile(src, rel)
	if err != nil {
		return err
	}
	if surfacebundle.OwnsModule(f.Module) {
		return fmt.Errorf("%s: module %s belongs to tetra-surface", rel, f.Module)
	}
	for _, i := range f.Imports {
		if surfacebundle.OwnsModule(i.Path) || strings.Contains(i.Path, "tetra-surface") {
			return fmt.Errorf("%s: core cannot import %s", rel, i.Path)
		}
	}
	return nil
}

func addImports(graph map[string][]string, path string, file *ast.File) {
	for _, spec := range file.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err == nil && strings.HasPrefix(value, compiler) {
			graph[path] = append(graph[path], value)
		}
	}
}

func inside(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+"/")
}

func reaches(graph map[string][]string, from, target string) []string {
	queue := [][]string{{from}}
	seen := map[string]bool{from: true}
	for len(queue) != 0 {
		path := queue[0]
		queue = queue[1:]
		current := path[len(path)-1]
		for _, next := range graph[current] {
			if seen[next] {
				continue
			}
			step := append(slices.Clone(path), next)
			if inside(next, target) {
				return step
			}
			seen[next] = true
			queue = append(queue, step)
		}
	}
	return nil
}
