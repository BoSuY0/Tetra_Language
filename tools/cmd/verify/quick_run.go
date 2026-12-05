package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

const quickRunClass = "advisory-quick"
const quickRunUnchecked = "quick profile core, broad Go, and all full, historical exact, " +
	"Unicode, CI and release checks remain outstanding"

type quickRunBinding struct {
	Head, Tree   string
	Tests        []selector.Test
	ObserveNamed bool `json:"observe_named,omitempty"`
}

type quickRunResult struct {
	Schema         string          `json:"schema"`
	Advisory       bool            `json:"advisory"`
	Status         string          `json:"status"`
	Base           string          `json:"base,omitempty"`
	Head           string          `json:"head,omitempty"`
	BaseTree       string          `json:"base_tree,omitempty"`
	HeadTree       string          `json:"head_tree,omitempty"`
	ContractSHA256 string          `json:"contract_sha256,omitempty"`
	Core           []quickUnit     `json:"mandatory_core_outstanding,omitempty"`
	Broad          string          `json:"retained_broad_check"`
	Unchecked      string          `json:"unchecked"`
	Planned        []string        `json:"planned_tests"`
	Run            string          `json:"run,omitempty"`
	Results        []ledger.Result `json:"results"`
	Reasons        []string        `json:"reasons,omitempty"`
}

func runQuick(root string, args []string, started time.Time, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("run-quick", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	base := flags.String("base", "", "trusted comparison base ref")
	head := flags.String("head", "", "candidate ref checked out without local changes")
	observe := flags.Bool("observe-named", false,
		"retain a local observation for one ordinary named test")
	if err := flags.Parse(args); err != nil || *base == "" || *head == "" || flags.NArg() != 0 {
		fmt.Fprintln(diagnostic, "usage: verify run-quick --base REF --head REF [--observe-named]")
		return 4
	}
	plan, tests, err := planQuickRun(context.Background(), root, *base, *head)
	result := quickRunResult{Schema: "tetra.verify.advisory-quick-run.v1", Advisory: true,
		Status: "broader_required", Base: plan.Base, Head: plan.Head,
		BaseTree: plan.BaseTree, HeadTree: plan.HeadTree, ContractSHA256: plan.ContractSHA256,
		Core: plan.Core, Broad: quickProfile + "/" + quickBroadCheck, Unchecked: quickRunUnchecked,
		Planned: []string{}, Results: []ledger.Result{}}
	if err != nil {
		result.Reasons = []string{err.Error()}
	} else if !readyJobHome(root) {
		result.Status = "incomplete"
		result.Reasons = []string{"cannot prepare the named verifier environment"}
	} else {
		for _, test := range tests {
			result.Planned = append(result.Planned, test.ID())
		}
		binding := &quickRunBinding{Head: plan.Head, Tree: plan.HeadTree, Tests: tests,
			ObserveNamed: *observe}
		opts := options{
			Selectors: result.Planned, Budget: namedDefaultBudget, Fresh: true, QuickRun: binding,
		}
		code := startRun(root, opts, started, func(id string) { result.Run = id })
		result.Status = "incomplete"
		if code == 4 {
			result.Status = "broader_required"
			result.Reasons = []string{"the named verifier refused execution"}
		}
		if result.Run != "" {
			dir, _ := runDir(root, result.Run)
			receipt, err := ledger.ReadReceipt(dir)
			if err != nil || receipt.Run != result.Run || receipt.CheckClass != quickRunClass {
				result.Reasons = []string{"the advisory receipt is missing or invalid"}
			} else {
				result.Results = append(result.Results, receipt.Results...)
				result.Reasons = receipt.Warnings
				switch {
				case receipt.Status == "refused":
					result.Status = "broader_required"
				case receipt.Sealed && receipt.CaptureLevel == slot.Full && receipt.GitTree == binding.Tree:
					result.Status = quickRunOutcome(receipt.Status, receipt.Results, tests)
				}
			}
		} else if len(result.Reasons) == 0 {
			result.Reasons = []string{"the named verifier did not start"}
		}
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(diagnostic, "write advisory result:", err)
		return 2
	}
	if result.Status == "broader_required" {
		return 4
	}
	return ownerExitCode(result.Status)
}

var quickRunPackage = regexp.MustCompile(`^\./internal(?:/[A-Za-z0-9][A-Za-z0-9_.-]*)+$`)
var quickRunName = regexp.MustCompile(`^Test[A-Z0-9_][A-Za-z0-9_]*$`)

func planQuickRun(
	ctx context.Context, root, base, head string,
) (quickPlan, []selector.Test, error) {
	var p quickPlan
	patterns, paths, before, after, err := bindQuickCandidate(ctx, root, base, head, &p)
	if err != nil {
		return p, nil, err
	}
	fail := func(reason string) (quickPlan, []selector.Test, error) {
		return p, nil, fmt.Errorf("%s", reason)
	}
	if len(paths) != 1 {
		return fail("only body edits in one existing Go test file are supported")
	}
	path := paths[0]
	dir := filepath.ToSlash(filepath.Dir(path))
	pkg := "./" + dir
	scope, reviewed := quickModuleScopes[pkg]
	if !strings.HasSuffix(path, "_test.go") || !quickOrdinaryGo(path) ||
		(!reviewed && !quickRunPackage.MatchString(pkg)) || strings.Contains(pkg, "...") ||
		before[path].Mode != "100644" || after[path].Mode != "100644" ||
		!quickSourceInput(ctx, root, before[path], after[path]) {
		return fail("unsupported or sensitive test file: " + path)
	}
	if reviewed && !slices.Contains(patterns, pkg) &&
		!slices.Contains(patterns, "./"+scope.module+"/...") {
		return fail("package is outside the base test inventory: " + pkg)
	}
	old, err := gitRead(ctx, root, nil, "cat-file", "blob", before[path].OID)
	if err != nil {
		return p, nil, err
	}
	current, err := gitRead(ctx, root, nil, "cat-file", "blob", after[path].OID)
	if err != nil {
		return p, nil, err
	}
	oldOutside, oldBodies, err := quickTestBodies(path, old)
	if err != nil {
		return p, nil, err
	}
	newOutside, newBodies, err := quickTestBodies(path, current)
	if err != nil || !bytes.Equal(oldOutside, newOutside) || len(oldBodies) != len(newBodies) {
		return fail("imports, declarations, setup or other bytes outside existing test bodies changed")
	}
	var tests []selector.Test
	refs := map[string]int{}
	for _, name := range slices.Sorted(maps.Keys(newBodies)) {
		body := newBodies[name]
		previous, ok := oldBodies[name]
		if !ok {
			return fail("existing top-level test names changed")
		}
		if !bytes.Equal(previous, body) {
			for _, directive := range []string{"//go:", "//line ", "/*line "} {
				if bytes.Contains(body, []byte(directive)) || bytes.Contains(previous, []byte(directive)) {
					return fail("a changed test body contains a Go directive: " + name)
				}
			}
			tests = append(tests, selector.Test{Package: pkg, Name: name, File: path})
			refs[name] = 0
		}
	}
	if len(tests) == 0 {
		return fail("no changed top-level test bodies")
	}
	initial := make(map[string]int, len(refs))
	for name := range refs {
		initial[name] = 0
	}
	if !quickCountTestNames(path, old, initial) {
		return fail("the comparison file contains custom test setup or cannot be scanned")
	}
	for _, test := range tests {
		if initial[test.Name] != 1 {
			return fail("comparison test name is ambiguous or referenced: " + test.Name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(after)) {
		entry := after[name]
		if entry.Mode != "100644" && entry.Mode != "100755" {
			return fail("the candidate has non-regular Git inputs: " + name)
		}
		if filepath.Dir(name) != dir || !strings.HasSuffix(name, ".go") {
			continue
		}
		raw, err := gitRead(ctx, root, nil, "cat-file", "blob", entry.OID)
		if err != nil || !quickCountTestNames(name, raw, refs) {
			return fail("the package contains custom test setup or cannot be scanned: " + name)
		}
	}
	for _, test := range tests {
		if refs[test.Name] != 1 {
			return fail("candidate test name is ambiguous or referenced: " + test.Name)
		}
	}
	return p, tests, nil
}

func quickTestBodies(path string, raw []byte) ([]byte, map[string][]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, raw, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	var outside []byte
	last := 0
	bodies := map[string][]byte{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || fn.Name.Name == "TestMain" ||
			!quickRunName.MatchString(fn.Name.Name) {
			continue
		}
		if _, duplicate := bodies[fn.Name.Name]; duplicate {
			return nil, nil, fmt.Errorf("ambiguous declaration: %s", fn.Name.Name)
		}
		start, end := fset.PositionFor(fn.Body.Lbrace, false).Offset+1,
			fset.PositionFor(fn.Body.Rbrace, false).Offset
		bodies[fn.Name.Name] = raw[start:end]
		outside = append(outside, raw[last:start]...)
		last = end
	}
	return append(outside, raw[last:]...), bodies, nil
}

func quickCountTestNames(path string, raw []byte, counts map[string]int) bool {
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile(path, -1, len(raw)), raw, nil, 0)
	for {
		_, tok, text := s.Scan()
		if tok == token.EOF {
			return s.ErrorCount == 0
		}
		if tok == token.IDENT {
			if text == "TestMain" {
				return false
			}
			if _, ok := counts[text]; ok {
				counts[text]++
			}
		}
	}
}

func (b quickRunBinding) checkImage(ctx context.Context, root string, image slot.Image) (
	quickNamedCheckedInput, error) {
	var unavailable quickNamedCheckedInput
	if len(b.Tests) == 0 || image.RequireFull() != nil || image.GitTree != b.Tree {
		return unavailable, fmt.Errorf("sealed capture does not match the candidate Git tree")
	}
	head, err := gitRead(ctx, root, nil, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || strings.TrimSpace(string(head)) != b.Head {
		return unavailable, fmt.Errorf("sealed capture does not match the candidate commit")
	}
	extra, err := gitRead(ctx, root, nil, "ls-files", "--others", "--ignored",
		"--exclude-standard", "-z")
	if err != nil || len(extra) != 0 {
		return unavailable, fmt.Errorf(
			"sealed capture has unpinned ignored inputs or they could not be checked")
	}
	tree, err := readRepositoryTree(ctx, root, b.Tree)
	if err != nil {
		return unavailable, err
	}
	entries := make(map[string]verifyfull.TreeEntry, len(tree.Entries))
	for _, entry := range tree.Entries {
		entries[string(entry.Path)] = entry
	}
	id := b.Tests[0].Package
	graph, err := quickPackageGraph(ctx, root, []string{id}, entries)
	if err != nil {
		return unavailable, fmt.Errorf("sealed Go metadata does not verify the inputs: %w", err)
	}
	pkg := graph.packages[id]
	for _, test := range b.Tests {
		if test.Package != id || !pkg.testFiles[test.File] ||
			pkg.importPath != "tetra_language/"+strings.TrimPrefix(id, "./") {
			return unavailable, fmt.Errorf("changed test file is not active in the sealed package: %s",
				test.File)
		}
	}
	if scope, ok := quickModuleScopes[id]; ok {
		if err := scope.verify(root, pkg, graph.listed, entries); err != nil {
			return unavailable, err
		}
	}
	checked := b.checkedNamedInput(root, image, entries[b.Tests[0].File])
	return checked.withWorkspace(image, entries["go.work"]), nil
}

type preparedNamedWorkspace struct {
	value   string
	size    int64
	regular bool
}

func prepareNamedWorkspace(root string) preparedNamedWorkspace {
	work := filepath.Join(root, "go.work")
	info, err := os.Lstat(work)
	if os.IsNotExist(err) {
		work = "off"
	}
	prepared := preparedNamedWorkspace{value: work}
	if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 == 0 {
		prepared.size, prepared.regular = info.Size(), true
	}
	return prepared
}

func namedJobEnvironment(req spec, s *reservedSlot) ([]string, preparedNamedWorkspace) {
	env := jobEnvironment(req.Root, s.number)
	if req.Options.QuickRun == nil {
		return env, preparedNamedWorkspace{}
	}
	workspace := prepareNamedWorkspace(s.path)
	return envWith(env, map[string]string{"GOWORK": workspace.value, "GOOS": "linux",
		"GOARCH": "amd64", "GO111MODULE": "on", "GOFLAGS": "-mod=readonly"}), workspace
}

func quickRunOutcome(status string, results []ledger.Result, tests []selector.Test) string {
	if (status != "passed" && status != "failed") || len(tests) == 0 || len(results) != len(tests) {
		return "incomplete"
	}
	want := make(map[string]bool, len(tests))
	for _, t := range tests {
		want[t.ID()] = true
	}
	failed := false
	for _, r := range results {
		if !want[r.ID] || r.Proof != "" || (r.Status != "passed" && r.Status != "failed") {
			return "incomplete"
		}
		delete(want, r.ID)
		failed = failed || r.Status == "failed"
	}
	if len(want) != 0 || failed != (status == "failed") {
		return "incomplete"
	}
	return status
}
