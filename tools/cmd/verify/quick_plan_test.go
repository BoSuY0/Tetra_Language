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
)

func quickRepo(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	quickGit(t, root, "init", "-q", "--object-format=sha1")
	quickGit(t, root, "symbolic-ref", "HEAD", "refs/heads/quick")
	const script = "test quick profile\n"
	files := map[string]string{
		".gitignore":           "ignored.go\n",
		"go.mod":               "module example.test/quick\n\ngo 1.26.0\n",
		"internal/number/n.go": "package number\nfunc Value() int { return 2 }\n",
		"internal/number/z.go": "package number\nconst extra = 1\n",
		"internal/number/n_test.go": `package number
import "testing"
func TestNumber(t *testing.T) { if Value() < 0 { t.Fatal(Value()) } }
`,
		"internal/direct/direct.go": `package direct
import "example.test/quick/internal/number"
func Value() int { return number.Value() }
`,
		"internal/indirect/indirect.go": `package indirect
import "example.test/quick/internal/direct"
var Value = direct.Value()
`,
		"internal/check/check.go": "package check\n",
		"internal/check/check_test.go": `package check_test
import (
	"testing"
	"example.test/quick/internal/number"
)
func TestCheck(t *testing.T) { if number.Value() == 0 { t.Fatal("value") } }
`,
		"internal/unrelated/unrelated.go": "package unrelated\n",
		"scripts/ci/test-all.sh":          script,
		"scripts/ci/test-tiers.json": fmt.Sprintf(`{
			"schema":"tetra.verify.test-tiers.v1","state":"complete",
			"quick_script":"scripts/ci/test-all.sh","quick_script_sha256":%q,
			"legs":[
				{"id":"separate.test-all-quick","kind":"command","class":"separate",
					"owner":"scripts/ci/test-all.sh","cases":["go test all packages","bootstrap"]},
				{"id":"cold.sharded-historical-soaks","kind":"sharded","patterns":["./..."]}
			]}`, fmt.Sprintf("%x", sha256.Sum256([]byte(script)))),
		"scripts/ci/test-durations.json": `{"schema":"tetra.test.durations.v1","packages":{
			"example.test/quick/internal/number":{"TestNumber":1.25,"TestNumber/child":2}
		}}`,
	}
	for path, body := range files {
		writeAcceptFile(t, root, path, body)
	}
	return root, quickCommit(t, root, "")
}

func quickGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	raw, err := gitRead(t.Context(), root, nil, args...)
	if err != nil {
		t.Fatalf("fixture git %v: %v", args, err)
	}
	return strings.TrimSpace(string(raw))
}

func quickCommit(t *testing.T, root, parent string) string {
	t.Helper()
	quickGit(t, root, "add", "--all")
	header := "tree " + quickGit(t, root, "write-tree") + "\n"
	if parent != "" {
		header += "parent " + parent + "\n"
	}
	const stamp = "fixture <fixture@example.test> 1700000000 +0000\n"
	body := header + "author " + stamp + "committer " + stamp + "\nquick plan fixture\n"
	id := writeAcceptObject(t, root, "commit", []byte(body))
	quickGit(t, root, "update-ref", "HEAD", id)
	return id
}

func TestQuickPlanExactTreeCoreAndConsumers(t *testing.T) {
	root, base := quickRepo(t)
	writeAcceptFile(t, root, "internal/number/n.go", "package number\nfunc Value() int { return 3 }\n")
	writeAcceptFile(t, root, "internal/number/z.go", "package number\nconst extra = 2\n")
	head := quickCommit(t, root, base)
	args := []string{"--base", base, "--head=HEAD"}
	var first, second, diag bytes.Buffer
	if rc := planQuick(root, args, &first, &diag); rc != 0 {
		t.Fatalf("plan exit %d: %s", rc, &diag)
	}
	rc := planQuick(root, args, &second, &diag)
	if rc != 0 || !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatalf("plan was not stable: %d\n%s\n%s", rc, &first, &second)
	}
	var p quickPlan
	if err := json.Unmarshal(first.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if !p.Advisory || p.Disposition != "targeted" || p.Base != base || p.Head != head ||
		p.BaseTree != quickGit(t, root, "rev-parse", base+"^{tree}") ||
		p.HeadTree != quickGit(t, root, "rev-parse", head+"^{tree}") {
		t.Fatalf("missing exact tree or targeted disposition: %s", &first)
	}
	if len(p.ContractSHA256) != 64 || p.RetainedCheck != quickProfile+"/"+quickBroadCheck ||
		len(p.Core) != 1 || p.Core[0].ID != quickProfile+"/bootstrap" ||
		p.Core[0].Estimate != "unknown" {
		t.Fatalf("quick contract: %+v", p)
	}
	var ids []string
	for _, unit := range p.Affected {
		ids = append(ids, unit.ID)
		if unit.ID == "./internal/number" {
			want := []string{"changed internal/number/n.go", "changed internal/number/z.go"}
			if !slices.Equal(unit.Reasons, want) || unit.Estimate != "partial_history_not_wall" ||
				unit.RecordedTestSeconds == nil || *unit.RecordedTestSeconds != 1.25 {
				t.Fatalf("direct package reasons/history: %+v", unit)
			}
		} else if len(unit.Reasons) != 2 || !strings.HasPrefix(unit.Reasons[0], "depends on ") ||
			unit.Estimate != "unknown" || unit.RecordedTestSeconds != nil {
			t.Fatalf("consumer reasons/history: %+v", unit)
		}
	}
	want := []string{
		"./internal/check", "./internal/direct", "./internal/indirect", "./internal/number",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("package IDs %v, want %v", ids, want)
	}
	t.Logf("representative narrow plan:\n%s", &first)
}

func TestQuickPlanTestOnlyChange(t *testing.T) {
	root, base := quickRepo(t)
	writeAcceptFile(t, root, "internal/number/n_test.go", "package number\n// modified test input\n")
	head := quickCommit(t, root, base)
	p := buildQuickPlan(t.Context(), root, base, head)
	if p.Disposition != "targeted" || len(p.Affected) != 1 || p.Affected[0].ID != "./internal/number" {
		t.Fatalf("test-only change selected other packages or missed its own: %+v", p)
	}
}

func TestQuickPlanConservativeInputs(t *testing.T) {
	for _, tc := range []struct {
		name, path, before, after, reason string
	}{
		{"renamed", "internal/number/n.go", "package number\n", "", "deleted or renamed"},
		{"fixture", "internal/number/testdata/input", "a\n", "b\n", "sensitive input"},
		{"generated", "internal/number/n.go", "// Code generated by test. DO NOT EDIT.\npackage number\n",
			"package number\n", "sensitive input"},
		{"runtime", "compiler/internal/netrt/a.go", "package netrt\n",
			"package netrt\n// edit", "sensitive input"},
		{"oracle", "internal/number/oracle.go", "package number\n",
			"package number\n// edit", "sensitive input"},
		{"gate", "scripts/ci/test-all.sh", "", "changed gate\n", "sensitive input"},
		{"toolchain", "go.mod", "", "module example.test/quick\n\ngo 1.27.0\n", "sensitive input"},
		{"inactive", "internal/number/a_windows.go", "package number\n",
			"package number\n// changed", "no active workspace package"},
		{"incomplete relation", "internal/number/n.go", "", `package number
import _ "example.test/quick/internal/missing"
func Value() int { return 2 }
`, "metadata or candidate checkout is incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, base := quickRepo(t)
			if tc.before != "" {
				writeAcceptFile(t, root, tc.path, tc.before)
				base = quickCommit(t, root, base)
			}
			if tc.after == "" {
				want := filepath.Join(root, "internal/number/renamed.go")
				if err := os.Rename(filepath.Join(root, tc.path), want); err != nil {
					t.Fatal(err)
				}
			} else {
				writeAcceptFile(t, root, tc.path, tc.after)
			}
			head := quickCommit(t, root, base)
			p := buildQuickPlan(t.Context(), root, base, head)
			if p.Disposition != "broader_required" ||
				!strings.Contains(strings.Join(p.BroaderReasons, "; "), tc.reason) {
				t.Fatalf("unsafe narrow plan: %+v", p)
			}
		})
	}
}

func TestQuickPlanNeedsCleanBoundInputs(t *testing.T) {
	root, base := quickRepo(t)
	writeAcceptFile(t, root, "internal/number/n.go", "package number\nfunc Value() int { return 4 }\n")
	head := quickCommit(t, root, base)
	assert := func(base, head, want string) {
		t.Helper()
		p := buildQuickPlan(t.Context(), root, base, head)
		if p.Disposition != "broader_required" ||
			!strings.Contains(strings.Join(p.BroaderReasons, "; "), want) {
			t.Fatalf("unsafe narrow plan: %+v; want %q", p, want)
		}
	}
	assert("unknown-ref", head, "cannot resolve base")
	assert(head, base, "not a verified ancestor")
	assert(base, base, "clean checked-out HEAD")
	quickGit(t, root, "update-index", "--assume-unchanged", "internal/direct/direct.go")
	assert(base, head, "hidden or unsupported index entries")
	quickGit(t, root, "update-index", "--no-assume-unchanged", "internal/direct/direct.go")
	writeAcceptFile(t, root, "internal/number/ignored.go", "package number\n")
	assert(base, head, "metadata or candidate checkout is incomplete")
	if err := os.Remove(filepath.Join(root, "internal/number/ignored.go")); err != nil {
		t.Fatal(err)
	}
	writeAcceptFile(t, root, "internal/number/n.go", "package number\n")
	assert(base, head, "clean checked-out HEAD")
}
