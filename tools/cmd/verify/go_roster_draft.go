package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"go/token"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/testallplan"
)

func draftGoRoster(root string, args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("draft-go-roster", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	approved := flags.String("approved", "", "independently selected trusted commit ID")
	dir := flags.String("package", "", "one literal workspace package directory")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 ||
		!fullObjectID.MatchString(*approved) || !draftGoPackageDir(*dir) {
		fmt.Fprintln(diagnostic, "draft-go-roster requires --approved SHA and one --package DIRECTORY")
		return 4
	}
	ctx := context.Background()
	roster, err := collectDraftGoRoster(ctx, root, *approved, *dir)
	if err != nil {
		fmt.Fprintln(diagnostic, "Go roster draft unavailable:", err)
		return 2
	}
	raw, err := json.MarshalIndent(roster, "", "  ")
	if err == nil {
		raw = append(raw, '\n')
		_, err = out.Write(raw)
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "write Go roster draft:", err)
		return 2
	}
	fmt.Fprintf(diagnostic, "proposal sha256: %x (not approval)\n", sha256.Sum256(raw))
	return 0
}

func draftGoPackageDir(dir string) bool {
	if !rosterPath(dir) || dir == "." || strings.Contains(dir, "...") {
		return false
	}
	for _, part := range strings.Split(dir, "/") {
		if strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") ||
			part == "testdata" || part == "vendor" {
			return false
		}
	}
	return true
}

func collectDraftGoRoster(
	ctx context.Context, root, approved, dir string,
) (testallplan.GoRoster, error) {
	roster := testallplan.GoRoster{}
	profileEnv := canonicalGoRosterEnv()
	if runtime.GOOS != profileEnv["GOOS"] || runtime.GOARCH != profileEnv["GOARCH"] {
		return roster, fmt.Errorf("listing needs a native Linux amd64 host")
	}
	contract, err := readFullContract(ctx, root, approved)
	if err != nil {
		return roster, err
	}
	tree := contract.ApprovedTree
	entries := rosterTreeIndex(contract.treeEntries)
	modules, err := readRosterModules(ctx, root, tree)
	if err != nil {
		return roster, err
	}
	importPath := rosterImportPath(dir, entries, modules)
	if importPath == "" {
		return roster, fmt.Errorf("package %q is not in the selected workspace", dir)
	}
	mod := dir
	for mod != "." && modules[mod] == "" {
		mod = path.Dir(mod)
	}
	pattern := "./..."
	if mod != "." {
		pattern = "./" + mod + "/..."
	}
	if dir == mod || !slices.Contains(canonicalGoRosterPatterns(), pattern) {
		return roster, fmt.Errorf("draft scope requires a non-root canonical package")
	}
	cache, err := filepath.Abs(filepath.Join(root, ".cache"))
	if err != nil {
		return roster, err
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return roster, err
	}
	scratch, err := os.MkdirTemp(cache, "draft-go-roster-")
	if err != nil {
		return roster, err
	}
	defer os.RemoveAll(scratch)
	image := filepath.Join(scratch, "source")
	if err := stageDraftGoSource(ctx, root, image, dir, entries, modules); err != nil {
		return roster, err
	}
	env := maps.Clone(profileEnv)
	for _, name := range []string{"PATH", "HOME", "GOPATH", "GOMODCACHE"} {
		if value, ok := os.LookupEnv(name); ok {
			env[name] = value
		}
	}
	env["GOPROXY"], env["GOTELEMETRY"] = "off", "off"
	for name, subdir := range map[string]string{"GOCACHE": "build", "GOTMPDIR": "tmp"} {
		env[name] = filepath.Join(scratch, subdir)
		if err := os.Mkdir(env[name], 0o700); err != nil {
			return roster, err
		}
	}
	env["TMPDIR"] = env["GOTMPDIR"]
	jobEnv := envWith(nil, env)
	goEnv, err := runDraftGo(ctx, image, jobEnv, "go", "env", "GOVERSION", "GOWORK")
	if err != nil {
		return roster, err
	}
	if strings.TrimSpace(string(goEnv)) != profileEnv["GOTOOLCHAIN"]+"\n"+
		filepath.Join(image, "go.work") {
		return roster, fmt.Errorf("local Go toolchain or selected workspace does not match the draft")
	}
	pkg, err := listDraftGoPackage(ctx, image, dir, importPath, jobEnv, entries)
	if err != nil {
		return roster, err
	}
	return testallplan.GoRoster{
		Schema: testallplan.GoRosterSchema, Protocol: testallplan.GoRosterProtocol,
		Coverage: testallplan.GoRosterSubset, ApprovedTree: tree, Tree: tree,
		Profile: contract.Profile, Platform: contract.Platform, Environment: profileEnv,
		Patterns: canonicalGoRosterPatterns(), Assertions: []testallplan.GoRosterInput{},
		Packages: []testallplan.GoRosterPackage{pkg},
	}, nil
}

func stageDraftGoSource(
	ctx context.Context, root, image, dir string, entries map[string]verifyfull.TreeEntry,
	modules map[string]string,
) error {
	metadata := map[string]bool{"go.work": true, "go.work.sum": true}
	for mod := range modules {
		metadata[path.Join(mod, "go.mod")] = true
		metadata[path.Join(mod, "go.sum")] = true
		if _, exists := entries[path.Join(mod, "vendor/modules.txt")]; exists {
			return fmt.Errorf("scoped Go roster draft does not support a vendored workspace")
		}
	}
	for name, entry := range entries {
		if !metadata[name] && !strings.HasPrefix(name, dir+"/") {
			continue
		}
		if !rosterPath(name) || (entry.Mode != "100644" && entry.Mode != "100755") {
			return fmt.Errorf("nonregular or invalid scoped Go source %q", name)
		}
		raw, err := gitRead(ctx, root, nil, "cat-file", "blob", entry.OID)
		if err != nil {
			return err
		}
		if metadata[name] && (name == "go.work" || path.Base(name) == "go.mod") {
			var replacements []*modfile.Replace
			if name == "go.work" {
				work, err := modfile.ParseWork(name, raw, nil)
				if err != nil {
					return err
				}
				replacements = work.Replace
			} else {
				module, err := modfile.Parse(name, raw, nil)
				if err != nil {
					return err
				}
				replacements = module.Replace
			}
			for _, replacement := range replacements {
				target := replacement.New
				if target.Version == "" && (path.IsAbs(target.Path) ||
					!rosterPath(path.Join(path.Dir(name), target.Path))) {
					return fmt.Errorf("Go replacement in %q leaves the selected tree", name)
				}
			}
		}
		file := filepath.Join(image, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if entry.Mode == "100755" {
			mode = 0o700
		}
		if err := os.WriteFile(file, raw, mode); err != nil {
			return err
		}
	}
	return nil
}

func listDraftGoPackage(
	ctx context.Context, image, dir, importPath string, env []string,
	entries map[string]verifyfull.TreeEntry,
) (testallplan.GoRosterPackage, error) {
	pkg := testallplan.GoRosterPackage{
		Directory: dir, ImportPath: importPath, Cases: []testallplan.GoRosterCase{},
	}
	target := "./" + dir
	raw, err := runDraftGo(ctx, image, env, "go", "list", "-json", target)
	if err != nil {
		return pkg, err
	}
	var selected struct {
		Dir, ImportPath                              string
		GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
		Incomplete                                   bool
	}
	source := filepath.Join(image, dir)
	if err := strictjson.DecodeExtensible(raw, &selected, strictjson.DefaultLimits()); err != nil {
		return pkg, err
	}
	if selected.Dir != source || selected.ImportPath != importPath || selected.Incomplete ||
		len(selected.GoFiles) == 0 || len(selected.CgoFiles) != 0 {
		return pkg, fmt.Errorf("unexpected Go package metadata for %s", target)
	}
	seenFiles := map[string]bool{}
	assertions := map[string][]string{}
	for _, files := range [][]string{selected.GoFiles, selected.TestGoFiles, selected.XTestGoFiles} {
		for _, file := range files {
			name := path.Join(dir, file)
			entry, ok := entries[name]
			if path.Base(file) != file || !strings.HasSuffix(file, ".go") || !ok ||
				seenFiles[name] || (entry.Mode != "100644" && entry.Mode != "100755") {
				return pkg, fmt.Errorf("unexpected selected Go source %q", file)
			}
			seenFiles[name] = true
			pkg.Files = append(pkg.Files, testallplan.GoRosterInput{
				Revision: testallplan.Revision{Path: name, OID: entry.OID}, Mode: entry.Mode,
			})
			if strings.HasSuffix(file, "_test.go") {
				raw, err := os.ReadFile(filepath.Join(image, name))
				if err != nil {
					return pkg, err
				}
				names, err := rosterDeclarations(name, raw)
				if err != nil {
					return pkg, err
				}
				for declaration := range names {
					assertions[declaration] = append(assertions[declaration], name)
				}
			}
		}
	}
	slices.SortFunc(pkg.Files, func(a, b testallplan.GoRosterInput) int {
		return strings.Compare(a.Path, b.Path)
	})
	if len(selected.TestGoFiles)+len(selected.XTestGoFiles) == 0 {
		return pkg, nil
	}
	if len(assertions["TestMain"]) != 0 {
		return pkg, fmt.Errorf("scoped roster cannot establish list behavior with a custom TestMain")
	}
	binary := filepath.Join(filepath.Dir(image), "roster.test")
	if _, err := runDraftGo(ctx, image, env, "go", "test", "-c", "-p=1",
		"-buildvcs=false", "-o", binary, target); err != nil {
		return pkg, err
	}
	listed, err := runDraftGo(ctx, source, env, binary, "-test.list=.")
	if err != nil {
		return pkg, err
	}
	pkg.Cases, err = draftGoCases(listed, assertions)
	return pkg, err
}

func draftGoCases(
	listed []byte, assertions map[string][]string,
) ([]testallplan.GoRosterCase, error) {
	cases := []testallplan.GoRosterCase{}
	if len(listed) == 0 {
		return cases, nil
	}
	seen := map[string]bool{}
	for _, name := range strings.Split(strings.TrimSuffix(string(listed), "\n"), "\n") {
		files := assertions[name]
		if !token.IsIdentifier(name) || len(files) != 1 || seen[name] {
			return nil, fmt.Errorf("unexpected or ambiguous binary list entry %q", name)
		}
		seen[name] = true
		if strings.HasPrefix(name, "Benchmark") {
			continue
		}
		if !goRosterName.MatchString(name) {
			return nil, fmt.Errorf("unsupported listed Go name %q", name)
		}
		cases = append(cases, testallplan.GoRosterCase{Name: name, Assertion: files[0]})
	}
	slices.SortFunc(cases, func(a, b testallplan.GoRosterCase) int {
		return strings.Compare(a.Name, b.Name)
	})
	return cases, nil
}

func runDraftGo(ctx context.Context, dir string, env []string, argv ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	outcome, err := (verifyexec.Direct{}).Run(ctx, verifyexec.Job{
		Name: filepath.Base(argv[0]), Argv: argv, Dir: dir, Env: env, Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil || outcome.ExitCode != 0 || stderr.Len() != 0 {
		return nil, fmt.Errorf("%s failed (exit %d, error %v): %s", filepath.Base(argv[0]),
			outcome.ExitCode, err, strings.TrimSpace(stdout.String()+"\n"+stderr.String()))
	}
	return stdout.Bytes(), nil
}
