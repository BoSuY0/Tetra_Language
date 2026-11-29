package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"tetra_language/internal/strictjson"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/testallplan"
)

var (
	goRosterDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)
	goRosterName   = regexp.MustCompile(`^(Test[A-Z0-9_].*|Fuzz[A-Z0-9_].*|Example.*)$`)
)

func canonicalGoRosterEnv() map[string]string {
	return map[string]string{
		"GOOS": "linux", "GOARCH": "amd64", "GOTOOLCHAIN": "go1.26.5", "GOAMD64": "v1",
		"CGO_ENABLED": "0", "GOEXPERIMENT": "nodwarf5", "GOFLAGS": "", "GOENV": "off",
		"GOWORK": "auto", "TETRA_GO_SHARDS": "0", soakSwitch: "", unicodeSwitch: "",
		"TETRA_BIDI_CASE_START": "", "TETRA_BIDI_CASE_END": "",
	}
}

func canonicalGoRosterPatterns() []string {
	return []string{"./...", "./compiler/...", "./cli/...", "./tools/..."}
}

func addApprovedGoRoster(
	ctx context.Context, root, file, digest string, contract fullContract,
	plan testallplan.Plan, inventory *testallplan.NestedInventory,
) error {
	roster, err := readApprovedGoRoster(file, digest)
	if err != nil {
		return err
	}
	family, err := buildGoRosterFamily(ctx, root, roster, digest, contract, plan)
	if err != nil {
		return err
	}
	gap := slices.Index(inventory.Unresolved, testallplan.GoRosterTopLevelGap)
	if gap < 0 {
		return fmt.Errorf("approved Go roster requires the canonical full inventory")
	}
	if roster.Coverage == testallplan.GoRosterActive {
		inventory.Unresolved[gap] = testallplan.GoRosterDynamicGap
	}
	inventory.Families = append(inventory.Families, family)
	return nil
}

func readApprovedGoRoster(path, digest string) (testallplan.GoRoster, error) {
	var roster testallplan.GoRoster
	err := readPinnedGoRosterJSON(path, digest, "Go roster", &roster)
	return roster, err
}

func readPinnedGoRosterJSON(path, digest, subject string, dst any) error {
	if !goRosterDigest.MatchString(digest) {
		return fmt.Errorf("independently expected %s digest is required", subject)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("approved %s is missing or is not a regular file", subject)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	limits := strictjson.DefaultLimits()
	max := int64(limits.MaxInputBytes)
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > max || fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		return fmt.Errorf("%s does not match independently expected digest", subject)
	}
	return strictjson.Decode(raw, dst, limits)
}

func buildGoRosterFamily(
	ctx context.Context, root string, roster testallplan.GoRoster, digest string,
	contract fullContract, plan testallplan.Plan,
) (testallplan.ChildFamily, error) {
	if !goRosterDigest.MatchString(digest) {
		return testallplan.ChildFamily{},
			fmt.Errorf("Go roster does not bind the approved tree, variant and candidate")
	}
	family, err := goRosterFamilyInputs(ctx, root, roster, contract, plan)
	if err != nil {
		return family, err
	}
	family.SnapshotSHA256 = digest
	family.RevisionSHA256, err = family.Digest()
	return family, err
}

func goRosterFamilyInputs(
	ctx context.Context, root string, roster testallplan.GoRoster, contract fullContract,
	plan testallplan.Plan,
) (testallplan.ChildFamily, error) {
	family := testallplan.ChildFamily{}
	if roster.Schema != testallplan.GoRosterSchema ||
		roster.Protocol != testallplan.GoRosterProtocol ||
		roster.Profile != testallplan.FullProfile || roster.Platform != testallplan.FullPlatform ||
		roster.ApprovedTree != contract.ApprovedTree || roster.Tree != plan.CandidateTree ||
		roster.Profile != plan.Profile || roster.Platform != plan.Platform ||
		!maps.Equal(roster.Environment, canonicalGoRosterEnv()) ||
		!slices.Equal(roster.Patterns, canonicalGoRosterPatterns()) {
		return family, fmt.Errorf("Go roster does not bind the approved tree, variant and candidate")
	}
	if roster.Coverage != testallplan.GoRosterActive && roster.Coverage != testallplan.GoRosterSubset {
		return family, fmt.Errorf("unsupported Go roster coverage %q", roster.Coverage)
	}
	if len(roster.Packages) == 0 || roster.Assertions == nil {
		return family, fmt.Errorf("Go roster requires a nonempty package inventory and assertion list")
	}
	candidate := contract.treeEntries
	if plan.CandidateTree != contract.ApprovedTree {
		manifest, err := readRepositoryTree(ctx, root, plan.CandidateTree)
		if err != nil {
			return family, err
		}
		candidate = manifest.Entries
	}
	pins := map[string]testallplan.GoRosterInput{}
	before, after := rosterTreeIndex(contract.treeEntries), rosterTreeIndex(candidate)
	record := func(input testallplan.GoRosterInput, assertion bool) error {
		if !rosterPath(input.Path) || input.Path == "." ||
			(input.Mode != "100644" && input.Mode != "100755") || !fullObjectID.MatchString(input.OID) {
			return fmt.Errorf("invalid Go roster input %q", input.Path)
		}
		if _, ok := pins[input.Path]; ok {
			return fmt.Errorf("duplicate Go roster input %q", input.Path)
		}
		sources := []map[string]verifyfull.TreeEntry{after}
		if assertion {
			sources = append(sources, before)
		}
		for _, entries := range sources {
			entry, ok := entries[input.Path]
			if !ok {
				return fmt.Errorf("unknown or missing Go roster assertion input %q", input.Path)
			}
			if entry.OID != input.OID || entry.Mode != input.Mode {
				return fmt.Errorf("changed Go roster assertion revision %q", input.Path)
			}
		}
		pins[input.Path] = input
		family.Inputs = append(family.Inputs, input.Revision)
		return nil
	}
	for _, assertion := range roster.Assertions {
		if err := record(assertion, true); err != nil {
			return family, err
		}
	}
	modules, err := readRosterModules(ctx, root, contract.ApprovedTree)
	if err != nil {
		return family, err
	}
	dirs, imports := map[string]bool{}, map[string]bool{}
	for _, pkg := range roster.Packages {
		if !rosterPath(pkg.Directory) || dirs[pkg.Directory] || imports[pkg.ImportPath] ||
			pkg.Cases == nil || len(pkg.Files) == 0 {
			return family, fmt.Errorf("invalid or duplicate Go roster package %q", pkg.Directory)
		}
		want := rosterImportPath(pkg.Directory, before, modules)
		if want == "" || want != pkg.ImportPath {
			return family, fmt.Errorf("unknown Go roster package %q at %q", pkg.ImportPath, pkg.Directory)
		}
		dirs[pkg.Directory], imports[pkg.ImportPath] = true, true
		testFiles := make(map[string]bool)
		for _, input := range pkg.Files {
			if path.Dir(input.Path) != pkg.Directory || !strings.HasSuffix(input.Path, ".go") {
				return family, fmt.Errorf("Go roster file %q is outside package %q", input.Path, pkg.Directory)
			}
			isTest := strings.HasSuffix(input.Path, "_test.go")
			if err := record(input, isTest); err != nil {
				return family, err
			}
			if isTest {
				testFiles[input.Path] = true
			}
		}
		mode := testallplan.ResultBuild
		if len(testFiles) != 0 {
			mode = testallplan.GoPackageTerminal
		}
		family.Required = append(family.Required, testallplan.Child{
			ID: "go-package/" + pkg.ImportPath, ResultMode: mode, Target: roster.Platform,
		})
		children, err := rosterCases(ctx, root, roster, contract.VerifySkips, pkg, testFiles)
		if err != nil {
			return family, err
		}
		family.Required = append(family.Required, children...)
	}
	family.ID, family.ParentStep = testallplan.GoRosterFamily, "repo test script"
	family.Protocol, family.Environment = roster.Protocol, roster.Environment
	family.Coverage = roster.Coverage
	return family, nil
}

func rosterCases(
	ctx context.Context, root string, roster testallplan.GoRoster, approved []skips.Entry,
	pkg testallplan.GoRosterPackage, testFiles map[string]bool,
) ([]testallplan.Child, error) {
	dir := pkg.Directory
	if dir != "." {
		dir = "./" + dir
	}
	seen := map[string]bool{}
	declarations := map[string]map[string]bool{}
	var children []testallplan.Child
	for _, tc := range pkg.Cases {
		if seen[tc.Name] || !token.IsIdentifier(tc.Name) || !goRosterName.MatchString(tc.Name) ||
			tc.Name == "TestMain" {
			return nil, fmt.Errorf("invalid or duplicate Go roster test %q in %q", tc.Name, dir)
		}
		seen[tc.Name] = true
		if !testFiles[tc.Assertion] {
			return nil, fmt.Errorf("unknown or missing assertion input for %s/%s", dir, tc.Name)
		}
		if _, ok := declarations[tc.Assertion]; !ok {
			raw, err := gitRead(ctx, root, nil, "show", roster.ApprovedTree+":"+tc.Assertion)
			if err != nil {
				return nil, err
			}
			names, err := rosterDeclarations(tc.Assertion, raw)
			if err != nil {
				return nil, err
			}
			declarations[tc.Assertion] = names
		}
		if !declarations[tc.Assertion][tc.Name] {
			return nil, fmt.Errorf("unknown Go roster declaration %s/%s", dir, tc.Name)
		}
		if tc.SkipReason != "" && !approvedRosterSkip(approved, dir, tc, roster.Environment) {
			return nil, fmt.Errorf("Go roster skip has no known approved condition for %s/%s", dir, tc.Name)
		}
		children = append(children, testallplan.Child{
			ID: dir + "/" + tc.Name, ResultMode: testallplan.ResultRun, Target: roster.Platform,
			Assertion: tc.Assertion, SkipReason: tc.SkipReason,
		})
	}
	return children, nil
}

func rosterDeclarations(name string, raw []byte) (map[string]bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool)
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
			names[fn.Name.Name] = true
		}
	}
	return names, nil
}

func approvedRosterSkip(
	approved []skips.Entry, pkg string, tc testallplan.GoRosterCase, env map[string]string,
) bool {
	for _, rule := range skips.Match(approved, pkg, tc.Name, tc.SkipReason) {
		switch rule.When.Kind {
		case "env_unset", "env_not_value":
			if slices.ContainsFunc(rule.When.Names, func(name string) bool {
				_, known := env[name]
				return !known
			}) {
				continue
			}
		case "host_os_not", "host_arch_not":
		default:
			continue
		}
		if ok, _ := skips.Evaluate(rule, env, skips.Host{OS: env["GOOS"], Arch: env["GOARCH"]}); ok {
			return true
		}
	}
	return false
}

func rosterPath(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00")
}

func rosterTreeIndex(entries []verifyfull.TreeEntry) map[string]verifyfull.TreeEntry {
	index := make(map[string]verifyfull.TreeEntry, len(entries))
	for _, entry := range entries {
		index[string(entry.Path)] = entry
	}
	return index
}

func readRosterModules(ctx context.Context, root, tree string) (map[string]string, error) {
	raw, err := gitRead(ctx, root, nil, "show", tree+":go.work")
	if err != nil {
		return nil, err
	}
	work, err := modfile.ParseWork("go.work", raw, nil)
	if err != nil {
		return nil, err
	}
	modules := map[string]string{}
	for _, use := range work.Use {
		dir := strings.TrimPrefix(use.Path, "./")
		if !rosterPath(dir) {
			return nil, fmt.Errorf("unknown Go workspace module directory %q", use.Path)
		}
		name := path.Join(dir, "go.mod")
		data, err := gitRead(ctx, root, nil, "show", tree+":"+name)
		if err != nil {
			return nil, err
		}
		module := modfile.ModulePath(data)
		if module == "" || modules[dir] != "" {
			return nil, fmt.Errorf("invalid or duplicate Go workspace module %q", dir)
		}
		modules[dir] = module
	}
	return modules, nil
}

func rosterImportPath(
	dir string, entries map[string]verifyfull.TreeEntry, modules map[string]string,
) string {
	for current := dir; ; current = path.Dir(current) {
		if _, ok := entries[path.Join(current, "go.mod")]; ok {
			module := modules[current]
			if module == "" || dir == current {
				return module
			}
			suffix := dir
			if current != "." {
				suffix = strings.TrimPrefix(dir, current+"/")
			}
			return module + "/" + suffix
		}
		if current == "." {
			return ""
		}
	}
}
