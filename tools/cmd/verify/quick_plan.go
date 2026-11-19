package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	verifyfull "tetra_language/tools/internal/verify/full"
)

const quickProfile = "separate.test-all-quick"
const quickBroadCheck = "go test all packages"

type quickPlan struct {
	Schema         string      `json:"schema"`
	Advisory       bool        `json:"advisory"`
	Disposition    string      `json:"disposition"`
	Platform       string      `json:"platform"`
	Profile        string      `json:"profile"`
	Base           string      `json:"base,omitempty"`
	Head           string      `json:"head,omitempty"`
	BaseTree       string      `json:"base_tree,omitempty"`
	HeadTree       string      `json:"head_tree,omitempty"`
	ContractSHA256 string      `json:"contract_sha256,omitempty"`
	RetainedCheck  string      `json:"retained_broad_check,omitempty"`
	Core           []quickUnit `json:"mandatory_core"`
	Affected       []quickUnit `json:"affected_packages"`
	BroaderReasons []string    `json:"broader_reasons"`
}

type quickUnit struct {
	ID                  string   `json:"id"`
	Reasons             []string `json:"reasons"`
	Estimate            string   `json:"estimate"`
	RecordedTestSeconds *float64 `json:"recorded_top_level_test_seconds,omitempty"`
}

func planQuick(root string, args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("plan-quick", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	base := flags.String("base", "", "trusted comparison base ref")
	head := flags.String("head", "", "candidate ref checked out without local changes")
	if err := flags.Parse(args); err != nil || *base == "" || *head == "" || flags.NArg() != 0 {
		fmt.Fprintln(diagnostic, "usage: verify plan-quick --base REF --head REF")
		return 4
	}
	plan := buildQuickPlan(context.Background(), root, *base, *head)
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(plan); err != nil {
		fmt.Fprintln(diagnostic, "write quick plan:", err)
		return 2
	}
	return 0
}

func buildQuickPlan(ctx context.Context, root, base, head string) quickPlan {
	p := quickPlan{Schema: "tetra.verify.advisory-quick-plan.v1", Advisory: true,
		Disposition: "targeted", Platform: "linux/amd64 go1.26.5 cgo=off", Profile: quickProfile,
		Core: []quickUnit{}, Affected: []quickUnit{}, BroaderReasons: []string{}}
	patterns, paths, before, after, err := bindQuickCandidate(ctx, root, base, head, &p)
	if err != nil {
		p.Disposition = "broader_required"
		p.BroaderReasons = append(p.BroaderReasons, err.Error())
		return p
	}
	for _, path := range paths {
		if before[path].Mode == "" || after[path].Mode == "" {
			p.BroaderReasons = append(p.BroaderReasons, "added, deleted or renamed path: "+path)
			continue
		}
		if before[path].Mode != "100644" || after[path].Mode != "100644" ||
			!quickOrdinaryGo(path) || !quickSourceInput(ctx, root, before[path], after[path]) {
			p.BroaderReasons = append(p.BroaderReasons, "unsupported or sensitive input: "+path)
		}
	}
	if len(p.BroaderReasons) != 0 {
		p.Disposition = "broader_required"
		return p
	}
	if len(paths) == 0 {
		return p
	}
	graph, err := quickPackageGraph(ctx, root, patterns, after)
	if err != nil || !quickCleanCandidate(ctx, root, p.Head) {
		p.Disposition = "broader_required"
		p.BroaderReasons = append(p.BroaderReasons,
			"Go package/dependency metadata or candidate checkout is incomplete")
		return p
	}
	packages, owners := graph.packages, graph.owners
	reasons := make(map[string][]string)
	for _, path := range paths {
		owner := owners[path]
		if owner == "" {
			p.BroaderReasons = append(p.BroaderReasons, "no active workspace package for: "+path)
			continue
		}
		reasons[owner] = append(reasons[owner], "changed "+path)
		if !strings.HasSuffix(path, "_test.go") {
			for id, pkg := range packages {
				if id != owner && pkg.imports[packages[owner].importPath] {
					reasons[id] = append(reasons[id], "depends on "+owner+" ("+path+")")
				}
			}
		}
	}
	if len(p.BroaderReasons) != 0 {
		p.Disposition = "broader_required"
	}
	durations := quickDurations(ctx, root, p.Base)
	for id, why := range reasons {
		unit := quickUnit{ID: id, Reasons: why, Estimate: "unknown"}
		var names []string
		for name, d := range durations[packages[id].importPath] {
			if !strings.Contains(name, "/") && d >= 0 {
				names = append(names, name)
			}
		}
		if len(names) != 0 {
			sort.Strings(names)
			var total float64
			for _, name := range names {
				total += durations[packages[id].importPath][name]
			}
			if !math.IsInf(total, 0) {
				unit.Estimate, unit.RecordedTestSeconds = "partial_history_not_wall", &total
			}
		}
		p.Affected = append(p.Affected, unit)
	}
	sort.Slice(p.Affected, func(i, j int) bool { return p.Affected[i].ID < p.Affected[j].ID })
	return p
}

func quickCleanCandidate(ctx context.Context, root, head string) bool {
	actual, err := gitRead(ctx, root, nil, "rev-parse", "--verify", "HEAD^{commit}")
	status, statusErr := gitRead(ctx, root, nil, "status", "--porcelain=v1", "-z",
		"--untracked-files=all", "--ignore-submodules=none")
	return err == nil && strings.TrimSpace(string(actual)) == head &&
		statusErr == nil && len(status) == 0
}

func bindQuickCandidate(ctx context.Context, root, base, head string, p *quickPlan) (
	patterns, paths []string, before, after map[string]verifyfull.TreeEntry, err error,
) {
	refuse := func(reason string) ([]string, []string, map[string]verifyfull.TreeEntry,
		map[string]verifyfull.TreeEntry, error) {
		return nil, nil, nil, nil, fmt.Errorf("%s", reason)
	}
	read := func(args ...string) (string, error) {
		raw, err := gitRead(ctx, root, nil, args...)
		return strings.TrimSpace(string(raw)), err
	}
	resolve := func(ref, kind string) (string, error) {
		return read("rev-parse", "--verify", "--end-of-options", ref+"^{"+kind+"}")
	}
	if p.Base, err = resolve(base, "commit"); err != nil {
		return refuse("cannot resolve base commit")
	}
	if p.Head, err = resolve(head, "commit"); err != nil {
		return refuse("cannot resolve candidate commit")
	}
	if _, err := read("merge-base", "--is-ancestor", p.Base, p.Head); err != nil {
		return refuse("base is not a verified ancestor of the candidate")
	}
	if p.BaseTree, err = resolve(p.Base, "tree"); err != nil {
		return refuse("cannot resolve base tree")
	}
	if p.HeadTree, err = resolve(p.Head, "tree"); err != nil {
		return refuse("cannot resolve candidate tree")
	}
	core, patterns, digest, err := quickContract(ctx, root, p.Base)
	if err != nil {
		return refuse("base quick contract is missing, stale or incomplete")
	}
	p.Core, p.ContractSHA256, p.RetainedCheck = core, digest, quickProfile+"/"+quickBroadCheck
	if !quickCleanCandidate(ctx, root, p.Head) {
		return refuse("candidate must be the clean checked-out HEAD")
	}
	tracked, err := gitRead(ctx, root, nil, "ls-files", "-v", "-z")
	if err != nil {
		return refuse("cannot verify checkout index flags")
	}
	for _, row := range bytes.Split(bytes.TrimSuffix(tracked, []byte{0}), []byte{0}) {
		if !bytes.HasPrefix(row, []byte("H ")) {
			return refuse("checkout has hidden or unsupported index entries")
		}
	}
	old, err := readRepositoryTree(ctx, root, p.BaseTree)
	if err != nil {
		return refuse("base Git tree inventory is incomplete")
	}
	current, err := readRepositoryTree(ctx, root, p.HeadTree)
	if err != nil {
		return refuse("candidate Git tree inventory is incomplete")
	}
	before, after = make(map[string]verifyfull.TreeEntry), make(map[string]verifyfull.TreeEntry)
	for _, entry := range old.Entries {
		before[string(entry.Path)] = entry
	}
	for _, entry := range current.Entries {
		after[string(entry.Path)] = entry
	}
	return patterns, treeDifferences(old.Entries, current.Entries), before, after, nil
}

func quickContract(ctx context.Context, root, base string) ([]quickUnit, []string, string, error) {
	raw, err := gitRead(ctx, root, nil, "show", base+":scripts/ci/test-tiers.json")
	var manifest struct {
		Schema, State  string
		QuickScript    string `json:"quick_script"`
		QuickScriptSHA string `json:"quick_script_sha256"`
		Unresolved     []string
		Legs           []struct {
			ID, Kind, Class, Owner string
			Cases, Patterns        []string
		}
	}
	invalid := fmt.Errorf("invalid quick profile")
	if err != nil || decodeJSON(raw, &manifest) != nil || len(manifest.Unresolved) != 0 ||
		manifest.Schema != "tetra.verify.test-tiers.v1" || manifest.State != "complete" ||
		manifest.QuickScript != "scripts/ci/test-all.sh" {
		return nil, nil, "", invalid
	}
	script, err := gitRead(ctx, root, nil, "show", base+":"+manifest.QuickScript)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(script)) != manifest.QuickScriptSHA {
		return nil, nil, "", invalid
	}
	var core []quickUnit
	var patterns []string
	seen, profile, graph := make(map[string]bool), false, false
	for _, leg := range manifest.Legs {
		switch leg.ID {
		case quickProfile:
			if profile || leg.Kind != "command" || leg.Class != "separate" ||
				leg.Owner != manifest.QuickScript {
				return nil, nil, "", invalid
			}
			profile = true
			for _, check := range leg.Cases {
				if check == "" || seen[check] {
					return nil, nil, "", invalid
				}
				seen[check] = true
				if check != quickBroadCheck {
					core = append(core, quickUnit{ID: quickProfile + "/" + check, Estimate: "unknown",
						Reasons: []string{"declared quick profile core"}})
				}
			}
		case "cold.sharded-historical-soaks":
			if graph || leg.Kind != "sharded" {
				return nil, nil, "", invalid
			}
			graph, patterns = true, leg.Patterns
		}
	}
	if !seen[quickBroadCheck] || len(core) == 0 || len(patterns) == 0 {
		return nil, nil, "", invalid
	}
	for _, pattern := range patterns {
		if !strings.HasPrefix(pattern, "./") || filepath.Clean(pattern) == ".." ||
			strings.HasPrefix(filepath.Clean(pattern), "../") {
			return nil, nil, "", invalid
		}
	}
	return core, patterns, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func quickOrdinaryGo(path string) bool {
	area, _, _ := strings.Cut(path, "/")
	if !strings.HasSuffix(path, ".go") || !strings.Contains(path, "/") ||
		(area != "cli" && area != "compiler" && area != "internal" && area != "tools") ||
		strings.HasPrefix(path, "compiler/tests/") || strings.HasPrefix(path, "compiler/cmd/") {
		return false
	}
	path = strings.ToLower(path)
	for _, part := range strings.Split(filepath.Dir(path), "/") {
		if strings.HasSuffix(part, "abi") || strings.HasSuffix(part, "rt") {
			return false
		}
	}
	for _, word := range []string{
		"runtime", "oracle", "fixture", "generated", "golden", "testdata", "testkit",
		"bootstrap", "contract", "conformance", "memory", "release", "proof",
		"trust", "gate", "validat", "verify", "goshard",
	} {
		if strings.Contains(path, word) {
			return false
		}
	}
	return true
}

func quickSourceInput(ctx context.Context, root string, entries ...verifyfull.TreeEntry) bool {
	for _, entry := range entries {
		raw, err := gitRead(ctx, root, nil, "cat-file", "blob", entry.OID)
		if err != nil {
			return false
		}
		file, err := parser.ParseFile(token.NewFileSet(), string(entry.Path), raw,
			parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
		if err != nil || ast.IsGenerated(file) ||
			bytes.Contains(raw, []byte("//go:build")) ||
			bytes.Contains(raw, []byte("// +build")) ||
			bytes.Contains(raw, []byte("//go:generate")) ||
			bytes.Contains(raw, []byte("//go:embed")) ||
			bytes.Contains(raw, []byte("//go:linkname")) {
			return false
		}
		for _, imp := range file.Imports {
			if imp.Path.Value == `"C"` || imp.Path.Value == "`C`" {
				return false
			}
		}
	}
	return true
}

func quickDurations(ctx context.Context, root, base string) map[string]map[string]float64 {
	var data struct {
		Schema   string
		Packages map[string]map[string]float64
	}
	raw, err := gitRead(ctx, root, nil, "show", base+":scripts/ci/test-durations.json")
	if err != nil || decodeJSON(raw, &data) != nil || data.Schema != "tetra.test.durations.v1" {
		return nil
	}
	return data.Packages
}

type quickPackage struct {
	importPath, moduleDir string
	imports, testFiles    map[string]bool
}

type quickGoModule struct {
	Path, Dir, Version string
	Main               bool
	Replace            *quickGoModule
}

type quickGoPackage struct {
	ImportPath, Name, Dir, ForTest              string
	DepOnly, Incomplete, Standard               bool
	Module                                      *quickGoModule
	Deps, Imports, TestImports, XTestImports    []string
	GoFiles, TestGoFiles, XTestGoFiles          []string
	EmbedFiles, TestEmbedFiles, XTestEmbedFiles []string
	CgoFiles, CFiles, CXXFiles, MFiles, HFiles  []string
	FFiles, SFiles, SwigFiles, SwigCXXFiles     []string
	SysoFiles                                   []string
}

type quickGraph struct {
	packages map[string]quickPackage
	owners   map[string]string
	listed   map[string]quickGoPackage
}

func quickPackageGraph(ctx context.Context, root string, patterns []string,
	tree map[string]verifyfull.TreeEntry,
) (quickGraph, error) {
	const fields = "ImportPath,Name,Dir,ForTest,DepOnly,Incomplete,Module,Deps," +
		"GoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles," +
		"Standard,Imports,TestImports,XTestImports,CgoFiles,CFiles,CXXFiles,MFiles,HFiles," +
		"FFiles,SFiles,SwigFiles,SwigCXXFiles,SysoFiles"
	args := append([]string{"list", "-mod=readonly", "-deps", "-test", "-json=" + fields}, patterns...)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = root
	workspace := "off"
	if tree["go.work"].Mode != "" {
		if tree["go.work"].Mode != "100644" {
			return quickGraph{}, fmt.Errorf("workspace file is not a tracked regular file")
		}
		workspace = filepath.Join(root, "go.work")
	}
	cmd.Env = append(os.Environ(), "GOENV=off", "GOFLAGS=", "GOEXPERIMENT=nodwarf5",
		"GOWORK="+workspace, "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1", "CGO_ENABLED=0",
		"GOTOOLCHAIN=go1.26.5", "GOPROXY=off", "GOSUMDB=off", "GOTELEMETRY=off")
	raw, err := cmd.Output()
	if err != nil {
		var exited *exec.ExitError
		if errors.As(err, &exited) && len(exited.Stderr) != 0 {
			return quickGraph{}, fmt.Errorf("go list: %s", strings.TrimSpace(string(exited.Stderr)))
		}
		return quickGraph{}, err
	}
	rows, err := decodeJSONObjects[quickGoPackage](raw)
	if err != nil {
		return quickGraph{}, err
	}
	byImport := make(map[string]quickGoPackage)
	for _, row := range rows {
		if row.ImportPath == "" || row.Incomplete || byImport[row.ImportPath].ImportPath != "" {
			return quickGraph{}, fmt.Errorf("incomplete or duplicate Go package")
		}
		if row.Module != nil && row.Module.Replace != nil && row.Module.Replace.Version == "" {
			rel, ok := quickRelative(root, row.Module.Replace.Dir)
			if !ok || tree[filepath.Join(rel, "go.mod")].Mode != "100644" {
				return quickGraph{}, fmt.Errorf("local dependency is outside the candidate tree")
			}
		}
		byImport[row.ImportPath] = row
	}
	packages, owners := make(map[string]quickPackage), make(map[string]string)
	for _, row := range rows {
		if row.DepOnly || row.ForTest != "" || row.Module == nil || !row.Module.Main {
			continue
		}
		relative, ok := quickRelative(root, row.Dir)
		modRelative, okModule := quickRelative(row.Module.Dir, row.Dir)
		modDir, okRoot := quickRelative(root, row.Module.Dir)
		if !ok || !okModule || !okRoot || tree[filepath.Join(modDir, "go.mod")].Mode != "100644" {
			return quickGraph{}, fmt.Errorf("workspace package is outside the tracked modules")
		}
		importPath := row.Module.Path
		if modRelative != "." {
			importPath += "/" + modRelative
		}
		if row.Name == "main" && row.ImportPath == importPath+".test" {
			continue
		}
		if row.ImportPath != importPath {
			return quickGraph{}, fmt.Errorf("workspace package does not match its module path")
		}
		id := relative
		if id != "." {
			id = "./" + relative
		}
		pkg := quickPackage{importPath: importPath, moduleDir: modDir,
			imports: make(map[string]bool), testFiles: make(map[string]bool)}
		addDeps := func(deps []string) {
			for _, dep := range deps {
				name, _, _ := strings.Cut(dep, " [")
				pkg.imports[name] = true
			}
		}
		addDeps(row.Deps)
		if len(row.TestGoFiles)+len(row.XTestGoFiles) > 0 {
			test := byImport[importPath+".test"]
			if test.Name != "main" || test.Dir != row.Dir {
				return quickGraph{}, fmt.Errorf("workspace test dependency metadata is missing")
			}
			addDeps(test.Deps)
		}
		for _, name := range slices.Concat(row.TestGoFiles, row.XTestGoFiles) {
			pkg.testFiles[filepath.ToSlash(filepath.Join(relative, name))] = true
		}
		files := [][]string{row.GoFiles, row.TestGoFiles, row.XTestGoFiles, row.EmbedFiles,
			row.TestEmbedFiles, row.XTestEmbedFiles}
		for _, group := range files {
			for _, name := range group {
				path := filepath.ToSlash(filepath.Join(relative, name))
				entry := tree[path]
				if filepath.IsAbs(name) || (entry.Mode != "100644" && entry.Mode != "100755") {
					return quickGraph{}, fmt.Errorf("workspace input is not a tracked regular file")
				}
				if previous := owners[path]; previous != "" && previous != id {
					return quickGraph{}, fmt.Errorf("workspace input has multiple package owners")
				}
				owners[path] = id
			}
		}
		packages[id] = pkg
	}
	if len(packages) == 0 {
		return quickGraph{}, fmt.Errorf("no workspace packages")
	}
	return quickGraph{packages, owners, byImport}, nil
}

func quickRelative(root, path string) (string, bool) {
	relative, err := filepath.Rel(root, path)
	return filepath.ToSlash(relative), filepath.IsAbs(root) && filepath.IsAbs(path) && err == nil &&
		relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
