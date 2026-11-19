package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"tetra_language/internal/strictjson"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/testallplan"
)

func reconcileGoRoster(root string, args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("reconcile-go-roster", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	approved := flags.String("approved", "", "independently chosen approved commit")
	head := flags.String("head", "", "exact candidate commit")
	enum := flags.String("enumeration", "", "independently retained package expansions")
	pin := flags.String("enumeration-sha256", "", "independently expected enumeration digest")
	draft := flags.String("draft", "", "assembled known-subset Go roster")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 ||
		!fullObjectID.MatchString(*approved) || !fullObjectID.MatchString(*head) ||
		*enum == "" || !goRosterDigest.MatchString(*pin) || *draft == "" {
		fmt.Fprintln(diagnostic, "reconcile-go-roster requires --approved SHA --head SHA"+
			" --enumeration FILE --enumeration-sha256 SHA --draft FILE")
		return 4
	}
	ctx := context.Background()
	packages, buildOnly, err := checkGoRosterFiles(ctx, root, *approved, *head, *enum, *pin, *draft)
	if err != nil {
		fmt.Fprintln(diagnostic, "Go roster reconciliation incomplete:", err)
		return 2
	}
	_, err = fmt.Fprintf(out,
		"Matched %d packages (%d build-only) and their active Go files; draft only, not approval.\n",
		packages, buildOnly)
	if err != nil {
		fmt.Fprintln(diagnostic, "write Go roster reconciliation:", err)
		return 2
	}
	return 0
}

func checkGoRosterFiles(
	ctx context.Context, root, approved, head, enumPath, pin, draftPath string,
) (int, int, error) {
	var enumeration testallplan.GoRosterEnumeration
	if err := readPinnedGoRosterJSON(enumPath, pin, "Go enumeration", &enumeration); err != nil {
		return 0, 0, err
	}
	var draft testallplan.GoRoster
	info, err := os.Lstat(draftPath)
	if err != nil || !info.Mode().IsRegular() {
		return 0, 0, fmt.Errorf("Go roster draft is missing or is not a regular file")
	}
	if err := strictjson.DecodeFile(draftPath, &draft, strictjson.DefaultLimits()); err != nil {
		return 0, 0, err
	}
	contract, err := readFullContract(ctx, root, approved)
	if err != nil {
		return 0, 0, err
	}
	if head != approved {
		tree, _, err := fullCommitTree(ctx, root, head)
		if err != nil {
			return 0, 0, err
		}
		if tree != contract.ApprovedTree {
			return 0, 0, fmt.Errorf("reconciliation requires the exact approved tree")
		}
	}
	return checkGoRosterUniverse(ctx, root, contract, enumeration, draft)
}

func goEnumerationPatterns(script []byte) ([]string, error) {
	env := canonicalGoRosterEnv()
	export := fmt.Sprintf("export GOTOOLCHAIN=%s GOEXPERIMENT=%s CGO_ENABLED=%s GOAMD64=%s",
		env["GOTOOLCHAIN"], env["GOEXPERIMENT"], env["CGO_ENABLED"], env["GOAMD64"])
	const branch = "\ncase \"$mode\" in\n  canonical)\n"
	const guard = "\n    if [[ \"${TETRA_GO_SHARDS:-0}\" != \"1\" ]]; then\n"
	before, body, ok := strings.Cut(string(script), branch)
	if !ok || !slices.Contains(strings.Split(before, "\n"), export) {
		return nil, fmt.Errorf("unsupported approved canonical Go policy")
	}
	body, _, ok = strings.Cut("\n"+body, "\n    ;;")
	if !ok || strings.Count(body, guard) != 1 {
		return nil, fmt.Errorf("unsupported approved canonical Go policy")
	}
	_, command, _ := strings.Cut(body, guard)
	line, rest, ok := strings.Cut(command, "\n")
	args := strings.Fields(line)
	patterns := canonicalGoRosterPatterns()
	end := 2 + len(patterns)
	if !ok || !strings.HasPrefix(rest, "    else\n") || len(args) < end ||
		!slices.Equal(args[:2], []string{"go", "test"}) ||
		!slices.Equal(args[2:end], patterns) ||
		!slices.Equal(args[end:], []string{"-p=4", "-count=1", "-timeout=45m"}) {
		return nil, fmt.Errorf("unsupported approved canonical Go patterns or arguments")
	}
	return args[2:end], nil
}

func checkGoRosterUniverse(
	ctx context.Context, root string, contract fullContract,
	enumeration testallplan.GoRosterEnumeration, draft testallplan.GoRoster,
) (int, int, error) {
	tree := contract.ApprovedTree
	if enumeration.Schema != testallplan.GoRosterEnumerationSchema ||
		enumeration.ApprovedTree != tree || enumeration.Tree != tree ||
		enumeration.Profile != contract.Profile || enumeration.Platform != contract.Platform ||
		!maps.Equal(enumeration.Environment, canonicalGoRosterEnv()) {
		return 0, 0, fmt.Errorf("Go enumeration does not bind the approved tree and variant")
	}
	if enumeration.Unresolved == nil || len(enumeration.Unresolved) != 0 {
		return 0, 0, fmt.Errorf("Go enumeration discovery is unresolved")
	}
	if draft.Coverage != testallplan.GoRosterSubset {
		return 0, 0, fmt.Errorf("reconciliation accepts only a known-subset draft")
	}
	script, err := gitRead(ctx, root, nil, "show", tree+":"+fullRepoGate)
	if err != nil {
		return 0, 0, err
	}
	patterns, err := goEnumerationPatterns(script)
	if err != nil {
		return 0, 0, err
	}
	entries := rosterTreeIndex(contract.treeEntries)
	modules, err := readRosterModules(ctx, root, tree)
	if err != nil {
		return 0, 0, err
	}
	modulePatterns := make(map[string]string, len(patterns))
	for _, pattern := range patterns {
		dir := "."
		if pattern != "./..." {
			dir = strings.TrimSuffix(strings.TrimPrefix(pattern, "./"), "/...")
		}
		modulePatterns[dir] = pattern
	}
	if err := checkGoEnumerationLayout(ctx, root, modules, modulePatterns, entries); err != nil {
		return 0, 0, err
	}
	universe, err := goEnumerationUniverse(enumeration.Expansions, entries, modules, modulePatterns)
	if err != nil {
		return 0, 0, err
	}
	plan := testallplan.Plan{
		Identity: testallplan.Identity{CandidateTree: tree, Profile: contract.Profile},
		Platform: contract.Platform,
	}
	if _, err := goRosterFamilyInputs(ctx, root, draft, contract, plan); err != nil {
		return 0, 0, err
	}
	buildOnly := 0
	for _, pkg := range draft.Packages {
		fact, ok := universe[pkg.ImportPath]
		if !ok || fact.dir != pkg.Directory {
			return 0, 0, fmt.Errorf("extra or conflicting draft package %q", pkg.ImportPath)
		}
		files, err := enumerationSourcePins(pkg.Directory, pkg.Files, entries)
		if err != nil {
			return 0, 0, err
		}
		if !maps.Equal(files, fact.files) {
			return 0, 0, fmt.Errorf("active Go files differ for %q", pkg.ImportPath)
		}
		if !slices.ContainsFunc(pkg.Files, func(f testallplan.GoRosterInput) bool {
			return strings.HasSuffix(f.Path, "_test.go")
		}) {
			buildOnly++
		}
		delete(universe, pkg.ImportPath)
	}
	if len(universe) != 0 {
		return 0, 0, fmt.Errorf("draft omits %d enumerated packages, including %q",
			len(universe), slices.Sorted(maps.Keys(universe))[0])
	}
	return len(draft.Packages), buildOnly, nil
}

func checkGoEnumerationLayout(
	ctx context.Context, root string, modules, patterns map[string]string,
	entries map[string]verifyfull.TreeEntry,
) error {
	if len(modules) != len(patterns) {
		return fmt.Errorf("unsupported Go workspace module layout")
	}
	moduleNames := map[string]bool{}
	for dir, module := range modules {
		if patterns[dir] == "" || moduleNames[module] {
			return fmt.Errorf("unsupported Go workspace module %q at %q", module, dir)
		}
		moduleNames[module] = true
	}
	for name, entry := range entries {
		if entry.Mode != "100644" && entry.Mode != "100755" ||
			strings.HasSuffix("/"+name, "/vendor/modules.txt") ||
			(path.Base(name) == "go.work" && name != "go.work") ||
			(path.Base(name) == "go.mod" && modules[path.Dir(name)] == "") {
			return fmt.Errorf("unsupported Go enumeration layout at %q", name)
		}
		if name != "go.work" && path.Base(name) != "go.mod" {
			continue
		}
		raw, err := gitRead(ctx, root, nil, "cat-file", "blob", entry.OID)
		if err != nil {
			return err
		}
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
		for _, replace := range replacements {
			target := replace.New
			if target.Version == "" && (path.IsAbs(target.Path) ||
				modules[path.Join(path.Dir(name), target.Path)] == "") {
				return fmt.Errorf("unsupported local Go replacement in %q", name)
			}
		}
	}
	return nil
}

type goEnumerationFact struct {
	dir   string
	files map[string]testallplan.GoRosterInput
}

func goEnumerationUniverse(
	expansions []testallplan.GoPatternExpansion, entries map[string]verifyfull.TreeEntry,
	modules, patterns map[string]string,
) (map[string]goEnumerationFact, error) {
	universe := map[string]goEnumerationFact{}
	owner := map[string]string{}
	memberships := map[string]map[string]bool{}
	expected := slices.Collect(maps.Values(patterns))
	for _, expansion := range expansions {
		pattern := expansion.Pattern
		if !slices.Contains(expected, pattern) || memberships[pattern] != nil {
			return nil, fmt.Errorf("unknown or duplicate Go pattern expansion %q", pattern)
		}
		if expansion.Errors == nil || len(expansion.Errors) != 0 || len(expansion.Packages) == 0 {
			return nil, fmt.Errorf("incomplete Go discovery for %q", pattern)
		}
		listed := make(map[string]bool, len(expansion.Packages))
		memberships[pattern] = listed
		for _, pkg := range expansion.Packages {
			dir, name := pkg.Directory, pkg.ImportPath
			if (dir != "." && !draftGoPackageDir(dir)) || listed[name] || name == "" ||
				rosterImportPath(dir, entries, modules) != name {
				return nil, fmt.Errorf("invalid or duplicate enumerated package %q at %q", name, dir)
			}
			mod := dir
			for mod != "." && modules[mod] == "" {
				mod = path.Dir(mod)
			}
			if pattern != patterns["."] && pattern != patterns[mod] {
				return nil, fmt.Errorf("package %q is outside pattern %q", name, pattern)
			}
			files, err := enumerationSourcePins(dir, pkg.Files, entries)
			if err != nil {
				return nil, err
			}
			if old, ok := universe[name]; ok && (old.dir != dir || !maps.Equal(old.files, files)) {
				return nil, fmt.Errorf("conflicting Go pattern facts for %q", name)
			}
			listed[name] = true
			owner[name] = patterns[mod]
			universe[name] = goEnumerationFact{dir: dir, files: files}
		}
	}
	if len(memberships) != len(patterns) {
		return nil, fmt.Errorf("Go enumeration requires all four canonical pattern expansions")
	}
	for _, name := range slices.Sorted(maps.Keys(owner)) {
		if !memberships[owner[name]][name] {
			return nil, fmt.Errorf("package %q is missing from its owning expansion %q",
				name, owner[name])
		}
	}
	return universe, nil
}

func enumerationSourcePins(
	dir string, inputs []testallplan.GoRosterInput, entries map[string]verifyfull.TreeEntry,
) (map[string]testallplan.GoRosterInput, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("missing active Go sources for %q", dir)
	}
	pins := make(map[string]testallplan.GoRosterInput, len(inputs))
	for _, input := range inputs {
		name := input.Path
		base := path.Base(name)
		entry, ok := entries[name]
		if !rosterPath(name) || path.Dir(name) != dir || !strings.HasSuffix(name, ".go") ||
			strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") ||
			!ok || input.OID != entry.OID || input.Mode != entry.Mode {
			return nil, fmt.Errorf("invalid active Go source revision %q for %q", name, dir)
		}
		if _, exists := pins[name]; exists {
			return nil, fmt.Errorf("duplicate active Go source %q", name)
		}
		pins[name] = input
	}
	return pins, nil
}
