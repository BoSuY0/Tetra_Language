package selector

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSelectMatchesFullIndexAfterEdits(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	write := func(path, data string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const common = "package p\nimport \"testing\"\nfunc TestBoth(t *testing.T) {}\n"
	write("a/one_test.go", common+`func TestNested(t *testing.T){t.Run("leaf",func(t *testing.T){})}`)
	write("a/b/two_test.go", common)
	write("tetra_language/names/three_test.go", common)
	write("a/ignored_test.go", "//go:build neverbuilt\n\n"+common)
	write("root_test.go", common)
	write(".gitignore", "ignored/\n")
	write("ignored/x_test.go", common)
	check := func(request ...string) {
		t.Helper()
		index, err := Index(root)
		if err != nil {
			t.Fatal(err)
		}
		want, wantErr := Resolve(index, request)
		got, gotErr := Select(root, request)
		if !reflect.DeepEqual(want, got) || !reflect.DeepEqual(wantErr, gotErr) {
			t.Fatalf("%v: got %v (%v); want %v (%v)", request, got, gotErr, want, wantErr)
		}
	}
	check("TestBoth")
	many := slices.Repeat([]string{"TestBoth", "TestNested/leaf"}, 6)
	check(append([]string{"a/one_test.go", "tetra_language/a/b"}, many...)...)
	check(append([]string{"TestMissingFirst", "TestMissingSecond"}, many...)...)
	check("./a/b/TestBoth", "TestNested/leaf")
	check("a/one_test.go", "tetra_language/a/b")
	check("./TestBoth")
	check("./tetra_language/names/TestBoth")
	check("TestMissing")
	write("a/b/two_test.go", strings.Replace(common, "TestBoth", "TestNew", 1))
	check("TestBoth", "TestNew")
	check("TestNested/missing")
	check(many...)
	var refusal *Refusal
	if _, err := Select(root, []string{"./a/b/TestBoth"}); !errors.As(err, &refusal) {
		t.Fatalf("stale test selected: %v", err)
	}

	// A byte match in a comment must still expose a candidate's parse error.
	write("b/malformed_test.go", "package b\n// TestBothSuffix\nfunc ( <\n")
	_, wantErr := Index(root)
	_, gotErr := Select(root, many)
	if wantErr == nil || !reflect.DeepEqual(wantErr, gotErr) {
		t.Fatalf("malformed candidate error: got %v, want %v", gotErr, wantErr)
	}
}

func TestBareNamePrefilterKeepsExactByteMatches(t *testing.T) {
	names := []string{"TestA", "TestAB", "TestOther/child", "TestName", "TestTestName", "Test界",
		"TestÅ", "TestAlpha", "TestBeta", "TestGamma", "TestDelta", "TestEpsilon"}
	dense := strings.Repeat("TestUnlisted", 300)
	for _, requests := range [][]string{names, append(slices.Clone(names), "Test")} {
		filter := newFileFilter(requests)
		for _, text := range []string{"", "Test", "Tes", "TestTestName", "TestABxyz", "//TestOther",
			`"xTestNameY"`, "Test界Suffix", "TestÅ", "aTestFoo", "Test\xff", dense, dense + "TestDelta"} {
			data := []byte(text)
			want := false
			for _, selector := range requests {
				name, _, _ := strings.Cut(selector, "/")
				want = want || bytes.Contains(data, []byte(name))
			}
			if got := filter.mentionsTest(data); got != want {
				t.Fatalf("filter(%q)=%t, want %t", text[:min(len(text), 80)], got, want)
			}
		}
	}
}

// Compare both search paths on the same checkout; exclude building the benchmark binary.
func BenchmarkNamedSelection(b *testing.B) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		b.Fatal(err)
	}
	request := []string{"TestCloneObjectKeepsNilAndEmptyApart"}
	for _, full := range []bool{true, false} {
		name := "requested"
		if full {
			name = "full-index"
		}
		b.Run(name, func(b *testing.B) {
			for range b.N {
				var tests []Test
				var err error
				if full {
					tests, err = Index(root)
					if err == nil {
						tests, err = Resolve(tests, request)
					}
				} else {
					tests, err = Select(root, request)
				}
				if err != nil || len(tests) != 1 || tests[0].Name != request[0] {
					b.Fatalf("unexpected selection: %v, %v", tests, err)
				}
			}
		})
	}
	b.Run("requested-twelve", func(b *testing.B) {
		requests := []string{
			"TestActorsPingPongBuildAndRun", "TestExampleHello", "TestIslandOverflowExampleV2",
			"TestTaskSmokeExampleBuildAndRun", "TestTestCommandRunsMicroserviceCapsuleSourceRootExample",
			"TestSmokeCommandBuildOnlyNativeTargetsMarkUnsupportedFilesystem",
			"TestSmokeCommandListsCasesAsTOON",
			"TestSmokeCommandWritesTOONReportMirror",
			"TestP23FuzzPropertyDifferentialReportCoversMasterPlanTargets",
			"TestValidateP23FuzzPropertyDifferentialRejectsFakeClaimsAndDrift",
			"TestSurfaceUITruthAuditWritesRequiredArtifacts",
			"TestVerifyRedirectDoesNotUnsealSource",
		}
		for range b.N {
			tests, err := Select(root, requests)
			if err != nil || len(tests) != len(requests) {
				b.Fatalf("unexpected selection: %v, %v", tests, err)
			}
		}
	})
}
