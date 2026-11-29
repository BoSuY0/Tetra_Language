//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/testallplan"
)

const rosterFixtureAssertion = "internal/number/testdata/value.txt"
const rosterFixtureTest = "internal/number/n_test.go"

func goRosterFixture(t *testing.T) (string, fullContract, testallplan.Plan, testallplan.GoRoster) {
	t.Helper()
	root := t.TempDir()
	quickGit(t, root, "init", "-q", "--object-format=sha1")
	writeAcceptFile(t, root, "go.mod", "module example.test/quick\n\ngo 1.26.0\n")
	writeAcceptFile(t, root, "go.work", "go 1.26.0\nuse .\n")
	writeAcceptFile(t, root, "internal/number/n.go", "package number\nfunc Value() int { return 2 }\n")
	writeAcceptFile(t, root, "internal/number/z.go", "package number\nconst extra = 1\n")
	writeAcceptFile(t, root, rosterFixtureTest, `package number
import "testing"
func TestNumber(t *testing.T) { if Value() <= 0 { t.Fatal("value") } }
`)
	writeAcceptFile(t, root, "internal/unrelated/unrelated.go", "package unrelated\n")
	writeAcceptFile(t, root, rosterFixtureAssertion, "42\n")
	approved := quickCommit(t, root, "")
	tree, manifest, err := fullCommitTree(t.Context(), root, approved)
	if err != nil {
		t.Fatal(err)
	}
	writeAcceptFile(t, root, "internal/number/n.go",
		"package number\nfunc Value() int { return 42 }\n")
	head := quickCommit(t, root, approved)
	headTree, candidate, err := fullCommitTree(t.Context(), root, head)
	if err != nil {
		t.Fatal(err)
	}
	entries := rosterTreeIndex(candidate.Entries)
	pin := func(name string) testallplan.GoRosterInput {
		return testallplan.GoRosterInput{
			Revision: testallplan.Revision{Path: name, OID: entries[name].OID},
			Mode:     entries[name].Mode,
		}
	}
	roster := testallplan.GoRoster{
		Schema: testallplan.GoRosterSchema, Protocol: testallplan.GoRosterProtocol,
		Coverage: testallplan.GoRosterActive, Profile: testallplan.FullProfile,
		Platform: testallplan.FullPlatform, Tree: headTree, ApprovedTree: tree,
		Patterns:    []string{"./...", "./compiler/...", "./cli/...", "./tools/..."},
		Environment: canonicalGoRosterEnv(),
		Assertions:  []testallplan.GoRosterInput{pin(rosterFixtureAssertion)},
		Packages: []testallplan.GoRosterPackage{
			{ImportPath: "example.test/quick/internal/number", Directory: "internal/number",
				Files: []testallplan.GoRosterInput{
					pin("internal/number/n.go"), pin("internal/number/z.go"), pin(rosterFixtureTest),
				},
				Cases: []testallplan.GoRosterCase{{Name: "TestNumber", Assertion: rosterFixtureTest}}},
			{ImportPath: "example.test/quick/internal/unrelated", Directory: "internal/unrelated",
				Files: []testallplan.GoRosterInput{pin("internal/unrelated/unrelated.go")},
				Cases: []testallplan.GoRosterCase{}},
		},
	}
	contract := fullContract{ApprovedTree: tree, treeEntries: manifest.Entries}
	plan := testallplan.Plan{
		Identity: testallplan.Identity{CandidateTree: headTree, Profile: roster.Profile},
		Platform: roster.Platform,
	}
	return root, contract, plan, roster
}

func writeGoRosterFixture(t *testing.T, roster testallplan.GoRoster) (string, string) {
	t.Helper()
	raw, err := json.Marshal(roster)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "roster.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return file, fmt.Sprintf("%x", sha256.Sum256(raw))
}

func TestApprovedGoRosterOnlyResolvesApprovedCoverage(t *testing.T) {
	root, contract, plan, roster := goRosterFixture(t)
	for _, coverage := range []string{testallplan.GoRosterSubset, testallplan.GoRosterActive} {
		t.Run(coverage, func(t *testing.T) {
			roster.Coverage = coverage
			file, digest := writeGoRosterFixture(t, roster)
			inventory := testallplan.NestedInventory{
				Unresolved: []string{testallplan.GoRosterTopLevelGap, "other profile children"},
			}
			if err := addApprovedGoRoster(t.Context(), root, file, digest, contract,
				plan, &inventory); err != nil {
				t.Fatal(err)
			}
			family := inventory.Families[0]
			if family.SnapshotSHA256 != digest || family.Coverage != coverage ||
				len(family.Required) != 3 || family.Required[0].ResultMode != testallplan.GoPackageTerminal ||
				family.Required[1].ResultMode != testallplan.ResultRun ||
				family.Required[1].ID != "./internal/number/TestNumber" ||
				family.Required[1].Assertion != rosterFixtureTest ||
				family.Required[2].ResultMode != testallplan.ResultBuild {
				t.Fatalf("wrong expected family: %+v", family)
			}
			want := testallplan.GoRosterTopLevelGap
			if coverage == testallplan.GoRosterActive {
				want = testallplan.GoRosterDynamicGap
			}
			if len(inventory.Unresolved) != 2 || inventory.Unresolved[0] != want {
				t.Fatalf("coverage overclaimed: %+v", inventory.Unresolved)
			}
			if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := readApprovedGoRoster(file, digest); err == nil ||
				!strings.Contains(err.Error(), "independently expected digest") {
				t.Fatalf("modified snapshot accepted: %v", err)
			}
		})
	}
}

func TestApprovedGoRosterRejectsDrift(t *testing.T) {
	root, contract, plan, original := goRosterFixture(t)
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		mutate           func(*testallplan.GoRoster)
	}{
		{"wrong tree", "does not bind", func(r *testallplan.GoRoster) { r.Tree = r.ApprovedTree }},
		{"light variant", "does not bind", func(r *testallplan.GoRoster) {
			r.Environment[soakSwitch] = "light"
		}},
		{"exhaustive variant", "does not bind", func(r *testallplan.GoRoster) {
			r.Environment[unicodeSwitch] = "1"
		}},
		{"missing assertion", "unknown or missing assertion input", func(r *testallplan.GoRoster) {
			r.Packages[0].Cases[0].Assertion = ""
		}},
		{"unknown input", "unknown or missing Go roster assertion", func(r *testallplan.GoRoster) {
			r.Assertions[0].Path = "internal/number/testdata/unknown"
		}},
		{"duplicate input", "duplicate Go roster input", func(r *testallplan.GoRoster) {
			r.Assertions = append(r.Assertions, r.Assertions[0])
		}},
		{"changed assertion", "changed Go roster assertion revision", func(r *testallplan.GoRoster) {
			r.Assertions[0].OID = strings.Repeat("a", 40)
		}},
		{"unknown declaration", "unknown Go roster declaration", func(r *testallplan.GoRoster) {
			r.Packages[0].Cases[0].Name = "TestMadeUp"
		}},
		{"duplicate case", "duplicate Go roster test", func(r *testallplan.GoRoster) {
			r.Packages[0].Cases = append(r.Packages[0].Cases, r.Packages[0].Cases[0])
		}},
		{"wrong module", "unknown Go roster package", func(r *testallplan.GoRoster) {
			r.Packages[0].ImportPath = "outside.test/number"
		}},
		{"unapproved skip", "no known approved condition", func(r *testallplan.GoRoster) {
			r.Packages[0].Cases[0].SkipReason = "not applicable"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var roster testallplan.GoRoster
			if err := json.Unmarshal(raw, &roster); err != nil {
				t.Fatal(err)
			}
			tc.mutate(&roster)
			_, err := buildGoRosterFamily(t.Context(), root, roster, strings.Repeat("d", 64), contract, plan)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("expected %q; got %v", tc.diagnostic, err)
			}
		})
	}
	t.Run("candidate cannot replace approved assertion", func(t *testing.T) {
		root, contract, plan, roster := goRosterFixture(t)
		parent := quickGit(t, root, "rev-parse", "HEAD")
		writeAcceptFile(t, root, rosterFixtureTest,
			"package number\nimport \"testing\"\nfunc TestNumber(t *testing.T) {}\n")
		head := quickCommit(t, root, parent)
		tree, manifest, err := fullCommitTree(t.Context(), root, head)
		if err != nil {
			t.Fatal(err)
		}
		roster.Tree, plan.CandidateTree = tree, tree
		entry := rosterTreeIndex(manifest.Entries)[rosterFixtureTest]
		roster.Packages[0].Files[2].OID = entry.OID
		_, err = buildGoRosterFamily(t.Context(), root, roster, strings.Repeat("d", 64),
			contract, plan)
		if err == nil || !strings.Contains(err.Error(), "changed Go roster assertion revision") {
			t.Fatalf("same case ID hid a substituted assertion: %v", err)
		}
	})
}

func TestApprovedGoRosterRequiresTrustedPinAndObservedSkipCondition(t *testing.T) {
	root, _, plan, _ := goRosterFixture(t)
	for _, options := range [][]string{
		{"--go-roster", "untrusted.json"},
		{"--nested", "--go-roster", "untrusted.json"},
		{"--nested", "--go-roster-sha256", strings.Repeat("e", 64)},
	} {
		var out, diagnostic bytes.Buffer
		args := append([]string{"--head", plan.CandidateTree}, options...)
		if rc := planFull(root, args, &out, &diagnostic); rc != 4 || out.Len() != 0 ||
			!strings.Contains(diagnostic.String(), "both Go roster arguments") {
			t.Fatalf("unbound options: %d %s", rc, &diagnostic)
		}
	}
	tc := testallplan.GoRosterCase{Name: "TestNumber", SkipReason: "opt-in"}
	rule := skips.Entry{
		Package: "./internal/number", Test: tc.Name, Reason: tc.SkipReason,
		When: skips.Condition{Kind: "env_not_value", Names: []string{unicodeSwitch}, Value: "1"},
	}
	env := canonicalGoRosterEnv()
	if !approvedRosterSkip([]skips.Entry{rule}, rule.Package, tc, env) {
		t.Fatal("known approved default condition refused")
	}
	env[unicodeSwitch] = "1"
	if approvedRosterSkip([]skips.Entry{rule}, rule.Package, tc, env) {
		t.Fatal("default skip allowed under exhaustive variant")
	}
	delete(env, unicodeSwitch)
	if approvedRosterSkip([]skips.Entry{rule}, rule.Package, tc, env) {
		t.Fatal("unknown condition was treated as absent")
	}
}
