//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

const enumerationFixturePolicy = `#!/bin/bash
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
native-validator \
  --pending "x86 island free executable smoke"
case "$mode" in
  canonical)
    if [[ "${TETRA_GO_SHARDS:-0}" != "1" ]]; then
      go test ./... ./compiler/... ./cli/... ./tools/... -p=4 -count=1 -timeout=45m
    else
      false
    fi
    ;;
esac
`

func enumerationFixture(t *testing.T) (
	string, string, testallplan.GoRosterEnumeration, testallplan.GoRoster, testallplan.GoRosterInput,
) {
	t.Helper()
	root, parent := fullContractRepo(t)
	oldScript, err := os.ReadFile(filepath.Join(root, fullRepoGate))
	if err != nil {
		t.Fatal(err)
	}
	oldTier, err := os.ReadFile(filepath.Join(root, fullTierSource))
	if err != nil {
		t.Fatal(err)
	}
	tier := strings.Replace(string(oldTier), fmt.Sprintf("%x", sha256.Sum256(oldScript)),
		fmt.Sprintf("%x", sha256.Sum256([]byte(enumerationFixturePolicy))), 1)
	writeAcceptFile(t, root, fullTierSource, tier)
	writeAcceptFile(t, root, fullRepoGate, enumerationFixturePolicy)
	writeAcceptFile(t, root, "go.work", "go 1.26.0\nuse (\n.\n./compiler\n./cli\n./tools\n)\n")
	for _, mod := range []string{".", "compiler", "cli", "tools"} {
		module := "example.test/root"
		if mod != "." {
			module = "example.test/" + mod
		}
		writeAcceptFile(t, root, filepath.Join(mod, "go.mod"), "module "+module+"\ngo 1.26.0\n")
	}
	for name, body := range map[string]string{
		"root.go":                  "package root\n",
		"lib/arithmetic_test.go":   "package lib\nimport \"testing\"\nfunc TestResult(t *testing.T) {}\n",
		"compiler/core/a.go":       "package core\n",
		"compiler/core/b.go":       "package core\n",
		"compiler/other/other.go":  "//go:build windows\n\npackage other\n",
		"cli/cmd/tetra/main.go":    "package main\nfunc main() {}\n",
		"tools/utility.go":         "package tools\n",
		"tools/utility_windows.go": "package tools\n",
	} {
		writeAcceptFile(t, root, name, body)
	}
	approved := quickCommit(t, root, parent)
	tree, manifest, err := fullCommitTree(t.Context(), root, approved)
	if err != nil {
		t.Fatal(err)
	}
	index := rosterTreeIndex(manifest.Entries)
	pin := func(file string) testallplan.GoRosterInput {
		return testallplan.GoRosterInput{
			Revision: testallplan.Revision{Path: file, OID: index[file].OID}, Mode: index[file].Mode,
		}
	}
	pkg := func(dir, name string, files ...string) testallplan.GoEnumeratedPackage {
		selection := testallplan.GoEnumeratedPackage{Directory: dir, ImportPath: name}
		for _, file := range files {
			selection.Files = append(selection.Files, pin(file))
		}
		return selection
	}
	rootPkg := pkg(".", "example.test/root", "root.go")
	libPkg := pkg("lib", "example.test/root/lib", "lib/arithmetic.go", "lib/arithmetic_test.go")
	compPkg := pkg("compiler/core", "example.test/compiler/core",
		"compiler/core/a.go", "compiler/core/b.go")
	cliPkg := pkg("cli/cmd/tetra", "example.test/cli/cmd/tetra", "cli/cmd/tetra/main.go")
	toolsPkg := pkg("tools", "example.test/tools", "tools/utility.go")
	enumeration := testallplan.GoRosterEnumeration{
		Schema: testallplan.GoRosterEnumerationSchema, ApprovedTree: tree, Tree: tree,
		Profile: testallplan.FullProfile, Platform: testallplan.FullPlatform,
		Environment: canonicalGoRosterEnv(), Unresolved: []string{},
		Expansions: []testallplan.GoPatternExpansion{
			{Pattern: "./...", Errors: []string{}, Packages: []testallplan.GoEnumeratedPackage{
				rootPkg, libPkg, compPkg,
			}},
			{Pattern: "./compiler/...", Errors: []string{},
				Packages: []testallplan.GoEnumeratedPackage{compPkg}},
			{Pattern: "./cli/...", Errors: []string{},
				Packages: []testallplan.GoEnumeratedPackage{cliPkg}},
			{Pattern: "./tools/...", Errors: []string{},
				Packages: []testallplan.GoEnumeratedPackage{toolsPkg}},
		},
	}
	draft := testallplan.GoRoster{
		Schema: testallplan.GoRosterSchema, Protocol: testallplan.GoRosterProtocol,
		Coverage: testallplan.GoRosterSubset, ApprovedTree: tree, Tree: tree,
		Profile: testallplan.FullProfile, Platform: testallplan.FullPlatform,
		Patterns: canonicalGoRosterPatterns(), Environment: canonicalGoRosterEnv(),
		Assertions: []testallplan.GoRosterInput{},
	}
	for _, p := range []testallplan.GoEnumeratedPackage{rootPkg, libPkg, compPkg, cliPkg, toolsPkg} {
		item := testallplan.GoRosterPackage{
			Directory: p.Directory, ImportPath: p.ImportPath,
			Files: p.Files, Cases: []testallplan.GoRosterCase{},
		}
		if p.Directory == "lib" {
			item.Cases = []testallplan.GoRosterCase{
				{Name: "TestResult", Assertion: "lib/arithmetic_test.go"},
			}
		}
		draft.Packages = append(draft.Packages, item)
	}
	return root, approved, enumeration, draft, pin("compiler/other/other.go")
}

func TestGoRosterReconciliation(t *testing.T) {
	marshal := func(v any) []byte {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	root, approved, enumeration, draft, extra := enumerationFixture(t)
	enumerated, proposed := marshal(enumeration), marshal(draft)
	extraSource := testallplan.GoRosterInput{
		Revision: testallplan.Revision{
			Path: "tools/utility_windows.go",
			OID:  quickGit(t, root, "rev-parse", approved+":tools/utility_windows.go"),
		},
		Mode: "100644",
	}
	checker := func(
		t *testing.T, root, approved, head string, enum, draft []byte, digest string, code int,
		contains string,
	) {
		t.Helper()
		dir := t.TempDir()
		for name, raw := range map[string][]byte{"enum.json": enum, "draft.json": draft} {
			if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var out, diag bytes.Buffer
		got := reconcileGoRoster(root, []string{
			"--approved", approved, "--head", head, "--enumeration", filepath.Join(dir, "enum.json"),
			"--enumeration-sha256", digest, "--draft", filepath.Join(dir, "draft.json"),
		}, &out, &diag)
		if got != code || (code == 0 && !strings.Contains(out.String(), contains)) ||
			(code != 0 && (out.Len() != 0 || !strings.Contains(diag.String(), contains))) {
			t.Fatalf("exit %d, stdout %q, stderr %q; want %d and %q", got, &out, &diag, code, contains)
		}
	}
	digest := func(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
	t.Run("real policy and miniature match", func(t *testing.T) {
		script, err := os.ReadFile("../../../" + fullRepoGate)
		if err != nil {
			t.Fatal(err)
		}
		patterns, err := goEnumerationPatterns(script)
		if err != nil || !slices.Equal(patterns, canonicalGoRosterPatterns()) {
			t.Fatalf("could not read real canonical policy: %v %v", patterns, err)
		}
		changed := bytes.Replace(script,
			[]byte(`go test "${go_output[@]}" ./... ./compiler/... ./cli/...`),
			[]byte(`go test "${go_output[@]}" ./... ./cli/...`), 1)
		if bytes.Equal(changed, script) {
			t.Fatal("control did not change the fallback execution policy")
		}
		if _, err := goEnumerationPatterns(changed); err == nil {
			t.Fatal("changed execution policy accepted despite unchanged help text")
		}
		checker(t, root, approved, approved, enumerated, proposed, digest(enumerated), 0,
			"Matched 5 packages (4 build-only) and their active Go files; draft only, not approval.")
	})
	t.Run("unpinned or changed bytes", func(t *testing.T) {
		checker(t, root, approved, approved, enumerated, proposed, "", 4,
			"--enumeration-sha256")
		checker(t, root, approved, approved, append(bytes.Clone(enumerated), '\n'), proposed,
			digest(enumerated), 2, "does not match independently expected digest")
	})
	t.Run("pinned unknown field", func(t *testing.T) {
		raw := append([]byte(`{"coverage":"active-top-level",`), enumerated[1:]...)
		checker(t, root, approved, approved, raw, proposed, digest(raw), 2, "unknown field")
	})
	type E = testallplan.GoRosterEnumeration
	type D = testallplan.GoRoster
	for _, tc := range []struct {
		name, want string
		edit       func(*E, *D)
	}{
		{"missing expansion", "all four", func(e *E, d *D) { e.Expansions = e.Expansions[:3] }},
		{"duplicate expansion", "duplicate Go pattern", func(e *E, d *D) {
			e.Expansions[3] = e.Expansions[2]
		}},
		{"unknown expansion", "unknown or duplicate Go pattern", func(e *E, d *D) {
			e.Expansions[3].Pattern = "./tools"
		}},
		{"empty expansion", "incomplete Go discovery", func(e *E, d *D) {
			e.Expansions[1].Packages = nil
		}},
		{"missing error state", "incomplete Go discovery", func(e *E, d *D) {
			e.Expansions[1].Errors = nil
		}},
		{"discovery error", "incomplete Go discovery", func(e *E, d *D) {
			e.Expansions[1].Errors = []string{"go list incomplete"}
		}},
		{"unresolved collection", "discovery is unresolved", func(e *E, d *D) {
			e.Unresolved = []string{"module cache unavailable"}
		}},
		{"missing discovery state", "discovery is unresolved", func(e *E, d *D) {
			e.Unresolved = nil
		}},
		{"wrong environment", "does not bind", func(e *E, d *D) {
			e.Environment["GOTOOLCHAIN"] = "go1.27.0"
		}},
		{"wrong profile", "does not bind", func(e *E, d *D) { e.Profile = "light" }},
		{"wrong tree", "does not bind", func(e *E, d *D) { e.Tree = strings.Repeat("a", 40) }},
		{"wrong approved tree", "does not bind", func(e *E, d *D) {
			e.ApprovedTree = strings.Repeat("a", 40)
		}},
		{"overlap conflict", "conflicting Go pattern facts", func(e *E, d *D) {
			e.Expansions[1].Packages[0].Files = e.Expansions[1].Packages[0].Files[:1]
		}},
		{"wrong owner", "outside pattern", func(e *E, d *D) {
			e.Expansions[1].Packages[0] = e.Expansions[2].Packages[0]
		}},
		{"missing own membership", "missing from its owning expansion", func(e *E, d *D) {
			e.Expansions[1].Packages[0] = testallplan.GoEnumeratedPackage{
				Directory: "compiler/other", ImportPath: "example.test/compiler/other",
				Files: []testallplan.GoRosterInput{extra},
			}
		}},
		{"fake identity", "invalid or duplicate enumerated package", func(e *E, d *D) {
			e.Expansions[1].Packages[0].ImportPath = "outside.test/compiler"
		}},
		{"duplicate package", "invalid or duplicate enumerated package", func(e *E, d *D) {
			e.Expansions[1].Packages = append(e.Expansions[1].Packages, e.Expansions[1].Packages[0])
		}},
		{"repinned source", "invalid active Go source revision", func(e *E, d *D) {
			e.Expansions[1].Packages[0].Files[0].OID = strings.Repeat("a", 40)
		}},
		{"changed source mode", "invalid active Go source revision", func(e *E, d *D) {
			e.Expansions[1].Packages[0].Files[0].Mode = "100755"
		}},
		{"duplicate source", "duplicate active Go source", func(e *E, d *D) {
			p := &e.Expansions[1].Packages[0]
			p.Files = append(p.Files, p.Files[0])
		}},
		{"missing source set", "missing active Go sources", func(e *E, d *D) {
			e.Expansions[1].Packages[0].Files = nil
		}},
		{"missing build-only package", "draft omits", func(e *E, d *D) {
			d.Packages = d.Packages[:4]
		}},
		{"extra draft package", "extra or conflicting draft package", func(e *E, d *D) {
			d.Packages = append(d.Packages, testallplan.GoRosterPackage{
				Directory: "compiler/other", ImportPath: "example.test/compiler/other",
				Files: []testallplan.GoRosterInput{extra}, Cases: []testallplan.GoRosterCase{},
			})
		}},
		{"missing active test source", "active Go files differ", func(e *E, d *D) {
			d.Packages[1].Files = d.Packages[1].Files[:1]
			d.Packages[1].Cases = []testallplan.GoRosterCase{}
		}},
		{"extra active source", "active Go files differ", func(e *E, d *D) {
			d.Packages[4].Files = append(d.Packages[4].Files, extraSource)
		}},
		{"missing listing array", "invalid or duplicate Go roster package", func(e *E, d *D) {
			d.Packages[1].Cases = nil
		}},
		{"fake draft name", "unknown Go roster declaration", func(e *E, d *D) {
			d.Packages[1].Cases[0].Name = "TestUnlisted"
		}},
		{"draft promoted", "only a known-subset draft", func(e *E, d *D) {
			d.Coverage = testallplan.GoRosterActive
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var enum E
			var draft D
			if err := json.Unmarshal(enumerated, &enum); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(proposed, &draft); err != nil {
				t.Fatal(err)
			}
			tc.edit(&enum, &draft)
			bytes := marshal(enum)
			checker(t, root, approved, approved, bytes, marshal(draft), digest(bytes), 2, tc.want)
		})
	}
	t.Run("changed candidate compiler source", func(t *testing.T) {
		writeAcceptFile(t, root, "compiler/core/a.go", "package core\nconst altered = 1\n")
		candidate := quickCommit(t, root, approved)
		enum, draft := enumeration, draft
		changed := quickGit(t, root, "rev-parse", candidate+"^{tree}")
		enum.Tree, draft.Tree = changed, changed
		raw := marshal(enum)
		checker(t, root, approved, candidate, raw, marshal(draft), digest(raw), 2,
			"requires the exact approved tree")
	})
	t.Run("unsupported vendored layout", func(t *testing.T) {
		writeAcceptFile(t, root, "vendor/modules.txt", "fixture\n")
		newCommit := quickCommit(t, root, approved)
		tree := quickGit(t, root, "rev-parse", newCommit+"^{tree}")
		enum, draft := enumeration, draft
		enum.Tree, enum.ApprovedTree, draft.Tree, draft.ApprovedTree = tree, tree, tree, tree
		raw := marshal(enum)
		checker(t, root, newCommit, newCommit, raw, marshal(draft), digest(raw), 2,
			"unsupported Go enumeration layout")
	})
}
