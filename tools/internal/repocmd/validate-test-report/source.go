package command

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/compiler"
)

type sourceSelection struct {
	root   string
	target string
	roots  []string
	filter string
	jobs   int
}

type sourceTest struct {
	file  string
	index int
	name  string
}

// Match driver.sources: fragments have their own paths, hidden directories
// and capsule manifests do not contribute test declarations.
func sourceFiles(root string, roots []string) ([]string, error) {
	var files []string
	seen := make(map[string]bool)
	for _, scope := range roots {
		if scope != "examples" && scope != "lib" && scope != "packages" {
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
			if item.Type()&fs.ModeSymlink != 0 {
				// This import alias points at a tree already visited under packages.
				alias := filepath.Join(root, "packages/tetra-ui/surface-engine/lib/engine")
				if path == alias {
					dest, err := os.Readlink(path)
					if err == nil && dest == "../../../tetra-surface/lib/engine" {
						return nil
					}
				}
				return fmt.Errorf("source-test tree contains a symlink: %s", path)
			}
			if item.Name() == compiler.CapsuleFileName || item.Name() == "Capsule.tetra" {
				return nil
			}
			if strings.HasSuffix(path, ".t4") || strings.HasSuffix(path, ".tetra") {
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
	return files, nil
}

type sourceInventory struct {
	target string
	tests  []sourceTest
	hashes map[string][sha256.Size]byte
}

func (s sourceSelection) inventory() (*sourceInventory, error) {
	if s.target == "" || len(s.roots) == 0 {
		return nil, fmt.Errorf("source checks require --source-target and --source-roots")
	}
	// Restrict verification to the shared subset of the byte and rune matchers.
	if len(s.filter) > 1024 || strings.ContainsAny(s.filter, "\\[]{}?*+.") {
		return nil, fmt.Errorf("unsupported source filter: use literals, anchors, groups and |")
	}
	match, err := regexp.Compile(s.filter)
	if err != nil {
		return nil, fmt.Errorf("invalid source filter: %w", err)
	}
	files, err := sourceFiles(s.root, s.roots)
	if err != nil {
		return nil, err
	}
	inv := &sourceInventory{target: s.target, hashes: make(map[string][sha256.Size]byte)}
	for _, path := range files {
		rel, err := filepath.Rel(s.root, path)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		inv.hashes[rel] = sha256.Sum256(raw)
		ast, err := compiler.ParseFile(raw, rel)
		if err != nil {
			return nil, fmt.Errorf("parse source-test input %s: %w", rel, err)
		}
		names := make(map[string]bool)
		for index, declaration := range ast.Tests {
			if declaration.Benchmark {
				continue
			}
			name := declaration.Name
			if names[name] {
				return nil, fmt.Errorf("duplicate test %q in %s", name, rel)
			}
			names[name] = true
			if match.MatchString(name) {
				inv.tests = append(inv.tests, sourceTest{rel, index, name})
			}
		}
	}
	if len(inv.tests) == 0 {
		return nil, fmt.Errorf("no source tests matched the required selection")
	}
	return inv, nil
}

// Run only after planning. Validate this invocation's stdout, never a previous report.
func (s sourceSelection) run(binary string, inv *sourceInventory) ([]byte, error) {
	args := []string{"test", "--require-tests", "--report=json", "--target=" + s.target}
	if s.jobs > 1 {
		args = append(args, fmt.Sprintf("--jobs=%d", s.jobs), "--timings")
	}
	if s.filter != "" {
		args = append(args, "--run="+s.filter)
	}
	cmd := exec.Command(binary, append(args, s.roots...)...)
	cmd.Dir = s.root
	cmd.Stderr = os.Stderr
	raw, err := cmd.Output()
	if err != nil {
		return raw, fmt.Errorf("native source tests: %w", err)
	}
	after, err := s.inventory()
	if err != nil {
		return raw, err
	}
	if !maps.Equal(inv.hashes, after.hashes) {
		return raw, fmt.Errorf("source files changed during the test run")
	}
	return raw, validateTestReport(raw, inv)
}

func (inv *sourceInventory) validate(report testReportEnvelope) error {
	if report.Target != inv.target {
		return fmt.Errorf("source-test target = %q, want %q", report.Target, inv.target)
	}
	declarations := inv.tests
	if len(declarations) == 0 || len(report.Results) != len(declarations) {
		return fmt.Errorf("source-test results = %d, want %d nonempty AST declarations",
			len(report.Results), len(declarations))
	}
	for index, want := range declarations {
		row := report.Results[index]
		got := sourceTest{row.Filename, *row.Index, row.Name}
		if got != want {
			return fmt.Errorf("source-test result %d = %+v, want %+v", index+1, got, want)
		}
		if !row.Passed || row.Error != "" {
			return fmt.Errorf("source test %q in %s did not pass", row.Name, row.Filename)
		}
	}
	return nil
}
