// Package maps records conservative input and source maps for named tests.
package maps

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Function struct {
	ID        string `json:"id"`
	Body      string `json:"body"`
	FirstLine int    `json:"first_line"`
	FirstCol  int    `json:"first_col"`
	LastLine  int    `json:"last_line"`
	LastCol   int    `json:"last_col,omitempty"`
	Name      string `json:"name,omitempty"`
}

type SourceFile struct {
	Outer     string     `json:"outer"`
	Functions []Function `json:"functions"`
}

type Sources struct {
	Files  map[string]SourceFile `json:"files"`
	Digest string                `json:"digest"`
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SourceTree reads every Go source file below dir, including inactive build-tag variants.
// The caller must separately bind all non-Go inputs and the toolchain to the image.
func SourceTree(root, dir string) (Sources, error) {
	if !safeRelative(dir) {
		return Sources{}, fmt.Errorf("invalid source directory %q", dir)
	}
	files := make(map[string]SourceFile)
	err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry,
		err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in source tree: %s", path)
		}
		if entry.IsDir() {
			if entry.Name() == ".cache" || entry.Name() == ".tetra_cache" || entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !safeRelative(rel) {
			return fmt.Errorf("invalid source path %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		file, err := sourceFile(rel, data)
		if err != nil {
			return err
		}
		files[rel] = file
		return nil
	})
	if err != nil {
		return Sources{}, err
	}
	if len(files) == 0 {
		return Sources{}, fmt.Errorf("source tree is empty")
	}
	keys := make([]string, 0, len(files))
	for path := range files {
		keys = append(keys, path)
	}
	sort.Strings(keys)
	var identity strings.Builder
	for _, path := range keys {
		file := files[path]
		fmt.Fprintf(&identity, "%q %s\n", path, file.Outer)
		for _, fn := range file.Functions {
			fmt.Fprintf(&identity, "%q %s\n", fn.ID, fn.Body)
		}
	}
	return Sources{Files: files, Digest: hash([]byte(identity.String()))}, nil
}

func sourceFile(path string, data []byte) (SourceFile, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, path, data, parser.ParseComments)
	if err != nil {
		return SourceFile{}, fmt.Errorf("parse %s: %w", path, err)
	}
	// Generated and test files, init, and directive-bearing bodies are never narrowed.
	if ast.IsGenerated(node) || strings.HasSuffix(path, "_test.go") ||
		strings.Contains(string(data), "//line ") || strings.Contains(string(data), "/*line ") {
		return SourceFile{Outer: hash(data)}, nil
	}
	var outside []byte
	var functions []Function
	end := 0
	for _, decl := range node.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name.Name == "init" {
			continue
		}
		start := fset.Position(fn.Body.Lbrace).Offset + 1
		stop := fset.Position(fn.Body.Rbrace).Offset
		body := data[start:stop]
		if strings.Contains(string(body), "//go:") || strings.Contains(string(body), "//line ") ||
			strings.Contains(string(body), "/*line ") {
			continue
		}
		outside = appendSegment(outside, data[end:start])
		end = stop
		first, last := fset.Position(fn.Body.Lbrace), fset.Position(fn.Body.Rbrace)
		functions = append(functions, Function{
			ID: path + ":" + strconv.Itoa(len(functions)), Body: hash(body),
			FirstLine: first.Line, FirstCol: first.Column, LastLine: last.Line, LastCol: last.Column,
			Name: functionName(fn),
		})
	}
	outside = appendSegment(outside, data[end:])
	return SourceFile{Outer: hash(outside), Functions: functions}, nil
}

func functionName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return fn.Name.Name
	}
	for typ := fn.Recv.List[0].Type; ; {
		switch x := typ.(type) {
		case *ast.Ident:
			return x.Name + "." + fn.Name.Name
		case *ast.StarExpr:
			typ = x.X
		case *ast.IndexExpr:
			typ = x.X
		case *ast.IndexListExpr:
			typ = x.X
		default:
			return ""
		}
	}
}

func appendSegment(dst, segment []byte) []byte {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(segment)))
	dst = append(dst, size[:]...)
	return append(dst, segment...)
}

// ChangedFunctions refuses additions, removals, or any change outside eligible bodies.
func ChangedFunctions(old, current Sources) ([]string, error) {
	if old.Digest == "" || current.Digest == "" || len(old.Files) == 0 ||
		len(old.Files) != len(current.Files) {
		return nil, fmt.Errorf("source inventory incomplete or changed")
	}
	var changed []string
	for path, before := range old.Files {
		after, ok := current.Files[path]
		if !ok || before.Outer == "" || before.Outer != after.Outer ||
			len(before.Functions) != len(after.Functions) {
			return nil, fmt.Errorf("non-function source changed: %s", path)
		}
		for i, oldFn := range before.Functions {
			newFn := after.Functions[i]
			if oldFn.ID == "" || oldFn.ID != newFn.ID || oldFn.Body == "" || newFn.Body == "" {
				return nil, fmt.Errorf("function inventory changed: %s", path)
			}
			if oldFn.Body != newFn.Body {
				changed = append(changed, oldFn.ID)
			}
		}
	}
	sort.Strings(changed)
	return changed, nil
}

func safeRelative(path string) bool {
	return path != "" && path != "." && !filepath.IsAbs(path) &&
		filepath.Clean(path) == path && path != ".." &&
		!strings.HasPrefix(path, ".."+string(filepath.Separator))
}
