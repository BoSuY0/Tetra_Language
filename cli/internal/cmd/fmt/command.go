package fmtcmd

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"tetra_language/cli/internal/cmd/diagnostic"
	"tetra_language/compiler"
	"tetra_language/compiler/frontend/syntax"
)

func Run(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "check whether files are formatted")
	write := fs.Bool("write", false, "rewrite files in place")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !diagnostic.ValidateMode(stderr, *diagnostics) {
		return 2
	}
	if *check && *write {
		diagnostic.Validation(
			stderr,
			*diagnostics,
			"fmt accepts only one of --check or --write",
		)
		return 2
	}
	paths := fs.Args()
	if len(paths) == 0 {
		diagnostic.Validation(stderr, *diagnostics, "fmt requires at least one path")
		return 2
	}
	files, err := SourceFiles(paths)
	if err != nil {
		diagnostic.Write(stderr, *diagnostics, err)
		return 1
	}
	if !*check && !*write && len(files) != 1 {
		diagnostic.Validation(stderr, *diagnostics, "fmt stdout mode accepts exactly one file")
		return 2
	}
	dirty := false
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			diagnostic.Write(stderr, *diagnostics, err)
			return 1
		}
		formatted, err := FormatSource(raw, path)
		if err != nil {
			diagnostic.Write(stderr, *diagnostics, err)
			return 1
		}
		if *check {
			if string(raw) != string(formatted) {
				dirty = true
				if *diagnostics == "json" || *diagnostics == "toon" {
					line, column := firstFormatterDiffPosition(raw, formatted)
					diagnostic.Object(stderr, *diagnostics, compiler.Diagnostic{
						Code:     compiler.DiagnosticCodeFormatterCheck,
						Message:  "not formatted",
						File:     path,
						Line:     line,
						Column:   column,
						Severity: "error",
						Hint:     "Run tetra fmt --write to update the file.",
					})
				} else {
					fmt.Fprintf(stderr, "%s: not formatted\n", path)
				}
			}
			continue
		}
		if *write {
			if string(raw) != string(formatted) {
				if err := os.WriteFile(path, formatted, 0o644); err != nil {
					diagnostic.Write(stderr, *diagnostics, err)
					return 1
				}
			}
			continue
		}
		fmt.Fprint(stdout, string(formatted))
	}
	if dirty {
		return 1
	}
	return 0
}

func FormatSource(src []byte, filename string) ([]byte, error) {
	return frontend.FormatWithErgonomics(src, filename, compiler.FormatSource)
}

func firstFormatterDiffPosition(raw []byte, formatted []byte) (int, int) {
	line := 1
	column := 1
	limit := len(raw)
	if len(formatted) < limit {
		limit = len(formatted)
	}
	for i := 0; i < limit; i++ {
		if raw[i] != formatted[i] {
			return line, column
		}
		if raw[i] == '\n' {
			line++
			column = 1
			continue
		}
		column++
	}
	return line, column
}

// ---- source_files.go ----

func SourceFiles(paths []string) ([]string, error) {
	seen := map[string]struct{}{}
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if IsSourceFile(path) {
				if _, ok := seen[path]; !ok {
					seen[path] = struct{}{}
					files = append(files, path)
				}
			}
			continue
		}
		err = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && p != path {
					return filepath.SkipDir
				}
				return nil
			}
			if IsSourceFile(p) {
				if _, ok := seen[p]; !ok {
					seen[p] = struct{}{}
					files = append(files, p)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func IsSourceFile(path string) bool {
	if !compiler.IsSourceFile(path) {
		return false
	}
	base := filepath.Base(path)
	return base != compiler.CapsuleFileName && base != compiler.LegacyCapsuleFileName
}
