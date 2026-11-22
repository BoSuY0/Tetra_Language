package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

const quickRunTestFile = "internal/number/n_test.go"
const quickRunTestSource = `package number
import "testing"
var expected = 2
func helper() int { return expected }
func TestZebra(t *testing.T) { if Value() != helper() { t.Fatal("zebra") } }
func TestAlpha(t *testing.T) { if Value() != helper() { t.Fatal("alpha") } }
func TestSentinel(t *testing.T) { t.Fatal("must not run") }
`

func quickRunRepo(t *testing.T) (string, string) {
	t.Helper()
	root, base := quickRepo(t)
	writeAcceptFile(t, root, "go.mod", "module tetra_language\n\ngo 1.26.0\n")
	writeAcceptFile(t, root, quickRunTestFile, quickRunTestSource)
	writeAcceptFile(t, root, "scripts/ci/verify-slot-manifest.json",
		`{"schema":"tetra.verify.slot-manifest.v1","scratch":[".cache"]}`)
	return root, quickCommit(t, root, base)
}

func TestQuickRunSelectsOnlyChangedBodies(t *testing.T) {
	root, base := quickRunRepo(t)
	raw := strings.NewReplacer(`"zebra"`, `"updated zebra"`, `"alpha"`, `"updated alpha"`).
		Replace(quickRunTestSource)
	writeAcceptFile(t, root, quickRunTestFile, raw)
	head := quickCommit(t, root, base)
	plan, tests, err := planQuickRun(t.Context(), root, base, "HEAD")
	if err != nil || plan.Head != head ||
		plan.HeadTree != quickGit(t, root, "rev-parse", "HEAD^{tree}") {
		t.Fatalf("exact plan: %+v, %v", plan, err)
	}
	want := []selector.Test{{Package: "./internal/number", Name: "TestAlpha", File: quickRunTestFile},
		{Package: "./internal/number", Name: "TestZebra", File: quickRunTestFile}}
	if !sameTests(tests, want) || len(tests) != 2 {
		t.Fatalf("tests: %+v", tests)
	}
	ids := []string{tests[0].ID(), tests[1].ID()}
	selected, m, err := selected(root, options{Selectors: ids})
	if err != nil || !sameTests(selected, tests) {
		t.Fatalf("named resolution: %+v, %v", selected, err)
	}
	jobs, err := makeJobs(selected, m)
	if err != nil || len(jobs) != 2 || jobs[0].pattern != "^(TestAlpha)$" ||
		jobs[1].pattern != "^(TestZebra)$" || jobs[0].packagePath != "./internal/number" ||
		jobs[1].packagePath != "./internal/number" {
		t.Fatalf("named jobs: %+v, %v", jobs, err)
	}
}

func TestQuickRunRefusesUnsupportedDiff(t *testing.T) {
	for _, tc := range []struct{ name, before, after, reason string }{
		{"helper", "return expected", "return 3", "outside existing test bodies"},
		{"setup", "var expected = 2", "var expected = 3", "outside existing test bodies"},
		{"import", `import "testing"`, `import ("testing"; "fmt")`, "outside existing test bodies"},
		{"signature", "TestAlpha(t *testing.T)", "TestAlpha(other *testing.T)",
			"outside existing test bodies"},
		{"rename test", "TestAlpha(", "TestRenamed(", "outside existing test bodies"},
		{"add test", "var expected = 2", "var expected = 2\nfunc TestNew(t *testing.T) {}",
			"outside existing test bodies"},
		{"delete test", "func TestSentinel(t *testing.T) { t.Fatal(\"must not run\") }", "",
			"outside existing test bodies"},
		{"reference", `"zebra"`, `"zebra"); TestZebra(t`, "ambiguous or referenced"},
		{"directive", `t.Fatal("zebra")`, "t.Fatal(\"zebra\")\n//line elsewhere.go:2\n", "Go directive"},
		{"invalid syntax", `t.Fatal("zebra")`, "}", "outside existing test bodies"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, base := quickRunRepo(t)
			writeAcceptFile(t, root, quickRunTestFile,
				strings.Replace(quickRunTestSource, tc.before, tc.after, 1))
			head := quickCommit(t, root, base)
			_, got, err := planQuickRun(t.Context(), root, base, head)
			if len(got) != 0 || err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("got %+v, %v; expected %q", got, err, tc.reason)
			}
		})
	}
	for _, name := range []string{
		"production", "added", "deleted", "renamed", "multiple", "duplicate", "testmain", "empty",
	} {
		t.Run(name, func(t *testing.T) {
			root, base := quickRunRepo(t)
			if name == "duplicate" || name == "testmain" {
				src := "package number_test\nimport \"testing\"\nfunc TestZebra(t *testing.T) {}\n"
				if name == "testmain" {
					src = "package number\nimport \"testing\"\nfunc TestMain(m *testing.M) {m.Run()}\n"
				}
				writeAcceptFile(t, root, "internal/number/z_test.go", src)
				base = quickCommit(t, root, base)
			}
			switch name {
			case "deleted", "renamed":
				if err := os.Remove(filepath.Join(root, quickRunTestFile)); err != nil {
					t.Fatal(err)
				}
				if name == "renamed" {
					writeAcceptFile(t, root, "internal/number/renamed_test.go", quickRunTestSource)
				}
			case "production", "multiple":
				writeAcceptFile(t, root, "internal/number/n.go",
					"package number\nfunc Value() int {return 0}\n")
			case "added":
				writeAcceptFile(t, root, "internal/number/added_test.go", "package number\n")
			}
			if name == "multiple" || name == "duplicate" || name == "testmain" {
				writeAcceptFile(t, root, quickRunTestFile,
					strings.Replace(quickRunTestSource, `"zebra"`, `"updated"`, 1))
			}
			head := quickCommit(t, root, base)
			_, got, err := planQuickRun(t.Context(), root, base, head)
			if len(got) != 0 || err == nil {
				t.Fatalf("unexpected plan: %+v, %v", got, err)
			}
		})
	}
}

func TestQuickRunRefusesUnboundCheckoutWithoutStarting(t *testing.T) {
	root, base := quickRunRepo(t)
	writeAcceptFile(t, root, quickRunTestFile,
		strings.Replace(quickRunTestSource, `"zebra"`, `"updated"`, 1))
	head := quickCommit(t, root, base)
	for _, tc := range []struct{ name, head string }{{"wrong head", base}, {"dirty", head}} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "dirty" {
				writeAcceptFile(t, root, "internal/number/n.go", "package number\n")
			}
			var out, diag bytes.Buffer
			code := runQuick(root, []string{"--base", base, "--head", tc.head}, time.Now(), &out, &diag)
			var result quickRunResult
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatalf("decode: %v\n%s\n%s", err, &out, &diag)
			}
			if code != 4 || result.Status != "broader_required" || result.Run != "" ||
				len(result.Planned) != 0 || len(result.Results) != 0 || len(result.Core) == 0 ||
				!strings.Contains(result.Broad, quickBroadCheck) ||
				!strings.Contains(result.Unchecked, "release") {
				t.Fatalf("refusal %d: %+v", code, result)
			}
			if _, err := os.Stat(filepath.Join(root, ".cache/verify")); !os.IsNotExist(err) {
				t.Fatalf("refusal created verifier state: %v", err)
			}
		})
	}
}

func TestQuickRunCaptureAndOutcomeRequireExactEvidence(t *testing.T) {
	tests := []selector.Test{{Package: "./internal/number", Name: "TestAlpha", File: quickRunTestFile},
		{Package: "./internal/number", Name: "TestZebra", File: quickRunTestFile}}
	binding := quickRunBinding{Head: "candidate", Tree: "candidate-tree", Tests: tests}
	image := slot.Image{GitTree: "candidate-tree", Digest: "image", Sealed: true, Level: slot.Full}
	cases := []struct {
		image slot.Image
		error string
	}{
		{image, "candidate commit"},
		{slot.Image{GitTree: "different", Digest: "image", Sealed: true, Level: slot.Full},
			"candidate Git tree"},
		{slot.Image{GitTree: image.GitTree, Digest: "image", Sealed: true, Level: slot.Quick},
			"candidate Git tree"},
		{slot.Image{GitTree: image.GitTree, Digest: "image", Level: slot.Full}, "candidate Git tree"},
	}
	root := t.TempDir()
	for _, tc := range cases {
		if _, err := binding.checkImage(t.Context(), root, tc.image); err == nil ||
			!strings.Contains(err.Error(), tc.error) {
			t.Fatalf("capture %+v: %v", tc.image, err)
		}
	}
	ok := []ledger.Result{{ID: tests[0].ID(), Status: "passed"}, {ID: tests[1].ID(), Status: "passed"}}
	if got := quickRunOutcome("passed", ok, tests); got != "passed" {
		t.Fatalf("exact pass: %s", got)
	}
	for _, tc := range []struct{ name, id, status, proof, overall, want string }{
		{"case fails", tests[1].ID(), "failed", "", "failed", "failed"},
		{"absent terminal", tests[1].ID(), "incomplete", "", "passed", "incomplete"},
		{"approved skip", tests[1].ID(), "approved-skip", "", "passed", "incomplete"},
		{"unapproved skip", tests[1].ID(), "skipped (no proof)", "", "passed", "incomplete"},
		{"proof", tests[1].ID(), "passed", "prior", "passed", "incomplete"},
		{"wrong ID", "./internal/number/TestSentinel", "passed", "", "passed", "incomplete"},
		{"duplicate ID", tests[0].ID(), "passed", "", "passed", "incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results := slices.Clone(ok)
			results[1] = ledger.Result{ID: tc.id, Status: tc.status, Proof: tc.proof}
			if got := quickRunOutcome(tc.overall, results, tests); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
	if got := quickRunOutcome("passed", nil, nil); got != "incomplete" {
		t.Fatalf("zero-match: %s", got)
	}
}
