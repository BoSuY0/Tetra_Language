package command

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler"
)

type sourceSelection struct {
	root   string
	target string
	roots  []string
}

type sourceTest struct {
	file  string
	index int
	name  string
}

// declaredSourceTests uses the AST order that the native test runner uses.
// Only the two shipped source trees are in scope. Parser fixtures and reports
// are not source tests, and symlinks fail instead of silently changing scope.
func declaredSourceTests(root string, roots []string) ([]sourceTest, error) {
	var files []string
	seen := make(map[string]bool)
	for _, scope := range roots {
		if scope != "examples" && scope != "lib" {
			return nil, fmt.Errorf("unsupported source-test root %q", scope)
		}
		if seen[scope] {
			return nil, fmt.Errorf("duplicate source-test root %q", scope)
		}
		seen[scope] = true
		entry := filepath.Join(root, scope)
		info, err := os.Lstat(entry)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("source-test root is not an ordinary directory: %s", scope)
		}
		err = filepath.WalkDir(entry, func(path string, item fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if item.IsDir() {
				if path != entry && strings.HasPrefix(item.Name(), ".") {
					return fs.SkipDir
				}
				return nil
			}
			if item.Name() == compiler.CapsuleFileName || item.Name() == compiler.LegacyCapsuleFileName {
				return nil
			}
			if item.Type()&fs.ModeSymlink != 0 {
				return fmt.Errorf("source-test tree contains a symlink: %s", path)
			}
			if compiler.IsSourceFile(path) {
				if !item.Type().IsRegular() {
					return fmt.Errorf("source-test input is not an ordinary file: %s", path)
				}
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	var declarations []sourceTest
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		ast, err := compiler.ParseFile(raw, rel)
		if err != nil {
			return nil, fmt.Errorf("parse source-test input %s: %w", rel, err)
		}
		for index, declaration := range ast.Tests {
			declarations = append(declarations, sourceTest{rel, index, declaration.Name})
		}
	}
	return declarations, nil
}

// validateSourceTests checks identity and success in one declared positive
// source profile. The caller supplies fresh stdout from a trusted native run.
// An independent old report with the same names cannot prove source freshness.
func validateSourceTests(selection sourceSelection, report testReportEnvelope) error {
	if selection.target == "" || report.Target != selection.target {
		return fmt.Errorf("source-test target = %q, want %q", report.Target, selection.target)
	}
	declarations, err := declaredSourceTests(selection.root, selection.roots)
	if err != nil {
		return err
	}
	if len(declarations) == 0 || len(report.Results) != len(declarations) {
		return fmt.Errorf("source-test results = %d, want %d nonempty AST declarations",
			len(report.Results), len(declarations))
	}
	for index, want := range declarations {
		row := report.Results[index]
		got := sourceTest{row.Filename, row.Index, row.Name}
		if got != want {
			return fmt.Errorf("source-test result %d = %+v, want %+v", index+1, got, want)
		}
		if !row.Passed || row.ExitCode != 0 || row.Error != "" {
			return fmt.Errorf("source test %q in %s did not pass", row.Name, row.Filename)
		}
	}
	return nil
}
