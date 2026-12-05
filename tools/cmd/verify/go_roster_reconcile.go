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
	const seed = "\n    python3 -B scripts/ci/authority_lock_seed.py"
	const guard = "\n    if [[ \"${TETRA_GO_SHARDS:-0}\" != \"1\" ]]; then\n"
	const dispatch = `      if [[ -n "$nested_tool" ]] &&
        "$nested_tool" capture-test-all nested-go-enabled "$nested_report"; then
        run_observed_canonical_go
      else
`
	before, body, ok := strings.Cut(string(script), branch)
	if !ok || !slices.Contains(strings.Split(before, "\n"), export) {
		return nil, fmt.Errorf("unsupported approved canonical Go policy")
	}
	body, _, ok = strings.Cut("\n"+body, "\n    ;;")
	if !ok || strings.Count(body, guard) != 1 {
		return nil, fmt.Errorf("unsupported approved canonical Go policy")
	}
	command, ok := strings.CutPrefix(strings.TrimPrefix(body, seed), guard)
	if !ok {
		return nil, fmt.Errorf("unsupported approved unsharded Go guard")
	}
	command, observed := strings.CutPrefix(command, dispatch)
	patterns := canonicalGoRosterPatterns()
	const optionalJSON = `
go_output=()
if [[ "${TETRA_CI_GO_JSON:-0}" == 1 ]]; then
  go_output+=(-json)
fi
`
	if observed && strings.HasPrefix(command, "        go test \"${go_output[@]}\" ") {
		patternLine := strings.Join(patterns, " ")
		flags := `-p=4 "${test_count[@]}" -timeout=45m`
		fallback := "        go test \"${go_output[@]}\" " + patternLine + " \\\n" +
			"          " + flags + "\n"
		rest, valid := strings.CutPrefix(command, fallback)
		if !valid || strings.Count(before, optionalJSON) != 1 {
			return nil, fmt.Errorf("unsupported approved Go JSON fallback")
		}
		command = "        go test " + patternLine + " " + flags + "\n" + rest
	}
	line, rest, ok := strings.Cut(command, "\n")
	args := strings.Fields(line)
	end := 2 + len(patterns)
	closing := "    else\n"
	if observed {
		closing = "      fi\n" + closing
	}
	freshFlags := []string{"-p=4", "-count=1", "-timeout=45m"}
	if !ok || !strings.HasPrefix(rest, closing) || len(args) < end ||
		!slices.Equal(args[:2], []string{"go", "test"}) ||
		!slices.Equal(args[2:end], patterns) {
		return nil, fmt.Errorf("unsupported approved canonical Go patterns or arguments")
	}
	if !slices.Equal(args[end:], freshFlags) && (!observed ||
		!slices.Equal(args[end:], []string{"-p=4", `"${test_count[@]}"`, "-timeout=45m"}) ||
		strings.Count(before, capturedGoFreshPolicy) != 1) {
		return nil, fmt.Errorf("unsupported approved canonical Go cache policy")
	}
	if observed && !matchesObservedGoPolicy(before, patterns, freshFlags) {
		return nil, fmt.Errorf("unsupported approved observed Go capture policy")
	}
	return args[2:end], nil
}

const capturedGoFreshPolicy = `
if [[ -n "$nested_tool" ]]; then
  fresh=1
else
  TETRA_GO_SHARDS="${TETRA_GO_SHARDS:-1}"
fi
test_count=()
if [[ "$fresh" == 1 ]]; then
  test_count+=(-count=1)
fi
`

func matchesObservedGoPolicy(before string, patterns, flags []string) bool {
	const handoff = `
nested_tool="${TETRA_TEST_ALL_NESTED_TOOL:-}"
nested_report="${TETRA_TEST_ALL_NESTED_REPORT:-}"
nested_scratch="${TETRA_TEST_ALL_NESTED_SCRATCH:-}"
unset TETRA_TEST_ALL_NESTED_TOOL TETRA_TEST_ALL_NESTED_REPORT TETRA_TEST_ALL_NESTED_SCRATCH
if [[ -n "$nested_tool$nested_report$nested_scratch" ]] &&
  [[ ! -x "$nested_tool" || ! -d "$nested_report/shadow-capture" ||
     "$nested_scratch" != /* || ! -d "$nested_scratch" ]]; then
  echo "test.sh: incomplete nested producer handoff" >&2
  exit 2
fi

observe_nested() {
  if ! TETRA_TEST_ALL_NESTED_SCRATCH="$nested_scratch" \
    "$nested_tool" capture-test-all "$1" "$nested_report" "${@:2}"; then
    echo "warning: nested test-all capture incomplete; preserving command result" >&2
  fi
}
`
	const declaration = "\nrun_observed_canonical_go() {\n"
	prefix, helper, ok := strings.Cut(before, declaration)
	if !ok || strings.Count(before, declaration) != 1 || strings.Count(prefix, handoff) != 1 {
		return false
	}
	const observedBody = `  local sink="$nested_scratch/canonical-go"
  local fd code=0
  if ! mkdir -- "$sink" || ! exec {fd}>"$sink/stdout.jsonl"; then
    observe_nested nested-go-unresolved sink-unavailable
    %s
    return
  fi
  local argv=(go test -json %s
    %s)
  if go env -json GOOS GOARCH GOVERSION GOTOOLCHAIN GOAMD64 CGO_ENABLED GOEXPERIMENT \
    GOFLAGS GOENV GOWORK >"$sink/environment.tmp"; then
    mv -- "$sink/environment.tmp" "$sink/environment.json" || true
  fi
  "${argv[@]}" >&"$fd" || code=$?
  exec {fd}>&-
  observe_nested nested-go "$code" "${argv[@]}"
  if [[ "$code" -ne 0 ]]; then
    printf 'canonical Go invocation exited %%s; see canonical-go-observation.json\n' "$code" >&2
  fi
  return "$code"
}
`
	patternLine, flagLine := strings.Join(patterns, " "), strings.Join(flags, " ")
	fallback := "go test " + patternLine + " " + flagLine
	return strings.HasPrefix(helper, fmt.Sprintf(observedBody, fallback, patternLine, flagLine))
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
	if err := checkGoEnumerationLayout(
		ctx, root, modules, modulePatterns, entries, false,
	); err != nil {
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
	entries map[string]verifyfull.TreeEntry, dependencyProvision bool,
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
			targetDir := path.Join(path.Dir(name), target.Path)
			if target.Version == "" && (path.IsAbs(target.Path) ||
				modules[targetDir] == "") {
				return fmt.Errorf("unsupported local Go replacement in %q", name)
			}
			if dependencyProvision && (target.Version != "" || replace.Old.Version != "" ||
				replace.Old.Path != modules[targetDir]) {
				return fmt.Errorf("dependency provision does not support this Go replacement in %q", name)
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
