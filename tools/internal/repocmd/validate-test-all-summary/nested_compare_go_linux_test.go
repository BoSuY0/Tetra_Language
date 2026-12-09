//go:build linux

package command

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestCanonicalGoComparisonRequiresExactReceipt(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*canonicalGoReceipt)
		bound  bool
	}{
		{"matching projected rows", nil, true},
		{"foreign attempt", func(r *canonicalGoReceipt) { r.AttemptID = "other" }, false},
		{"foreign tree", func(r *canonicalGoReceipt) {
			r.CandidateTree = strings.Repeat("d", 40)
		}, false},
		{"foreign plan", func(r *canonicalGoReceipt) { r.PlanSHA = strings.Repeat("d", 64) }, false},
		{"other profile", func(r *canonicalGoReceipt) { r.Profile = "separate.test-all-quick" }, false},
		{"foreign revision", func(r *canonicalGoReceipt) {
			r.FamilyRevision = strings.Repeat("d", 64)
		}, false},
		{"unknown schema", func(r *canonicalGoReceipt) { r.Schema = "foreign" }, false},
		{"wrong invocation", func(r *canonicalGoReceipt) { r.Argv[3] = "./compiler" }, true},
		{"wrong count", func(r *canonicalGoReceipt) { r.Argv[8] = "-count=2" }, true},
		{"wrong effective version", func(r *canonicalGoReceipt) {
			r.Environment["GOVERSION"] = "go1"
		}, true},
		{"wrong workspace", func(r *canonicalGoReceipt) { r.Environment["GOWORK"] = "/other" }, true},
		{"extra observed environment", func(r *canonicalGoReceipt) { r.Environment["OTHER"] = "" }, true},
		{"environment mismatch", func(r *canonicalGoReceipt) { r.Unmatched = []string{"GOFLAGS"} }, true},
		{"missing process exit", func(r *canonicalGoReceipt) { r.Exit = nil }, true},
		{"not started", func(r *canonicalGoReceipt) { *r.Exit = 127 }, true},
		{"nonzero with pass", func(r *canonicalGoReceipt) { *r.Exit = 2 }, true},
		{"invalid hash", func(r *canonicalGoReceipt) { r.RawSHA256 = "not-a-digest" }, true},
		{"partial stream with pass", func(r *canonicalGoReceipt) {
			r.StreamComplete, r.Reason = false, "stream-incomplete"
		}, true},
		{"duplicate invocation with pass", func(r *canonicalGoReceipt) {
			r.Reason = "duplicate-invocation"
		}, true},
		{"duplicate row", func(r *canonicalGoReceipt) {
			r.Terminals = append(r.Terminals, r.Terminals[1])
		}, true},
		{"unknown row", func(r *canonicalGoReceipt) { r.Terminals[1].ID += "/foreign" }, true},
		{"partial projection", func(r *canonicalGoReceipt) { r.Terminals = r.Terminals[:1] }, true},
		{"other family", func(r *canonicalGoReceipt) { r.Terminals[1].FamilyID = nestedCGOFamily }, true},
		{"other package", func(r *canonicalGoReceipt) { r.Terminals[1].Package += "/foreign" }, true},
		{"other test", func(r *canonicalGoReceipt) { r.Terminals[1].Test += "/subtest" }, true},
		{"other target", func(r *canonicalGoReceipt) { r.Terminals[1].Target = "linux-x86" }, true},
		{"other result mode", func(r *canonicalGoReceipt) { r.Terminals[1].ResultMode = "build" }, true},
		{"cache marker", func(r *canonicalGoReceipt) { r.Terminals[1].Reason = "cached-package" }, true},
		{"package-only pass", func(r *canonicalGoReceipt) {
			r.Terminals[1].Status, r.Terminals[1].Action = "incomplete", ""
		}, true},
		{"skipped leaf", func(r *canonicalGoReceipt) {
			r.Terminals[1].Status, r.Terminals[1].Action = "incomplete", "skip"
		}, true},
		{"fail conflicts with zero", func(r *canonicalGoReceipt) {
			r.Terminals[1].Status, r.Terminals[1].Action = "fail", "fail"
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, receipt := canonicalGoComparisonFixture(t, testallplan.GoRosterSubset)
			if tc.change != nil {
				tc.change(receipt)
			}
			root := writeCanonicalGoComparisonFixture(t, plan, receipt)
			got := compareNestedCapture(root, plan)
			if got.CanonicalGo == nil || got.CanonicalGo.Bound != tc.bound ||
				got.CanonicalGo.SnapshotSHA256 != plan.Nested.Families[0].SnapshotSHA256 ||
				got.LocalStatus != "incomplete" || got.ProtectedStatus != "incomplete" ||
				!slices.Contains(got.Gaps, "canonical.go covers only a known subset") {
				t.Fatalf("wrong attempt or local verdict: %+v", got)
			}
			want := "incomplete"
			if tc.change == nil {
				want = "reported-pass"
			}
			assertCanonicalGoComparisonStatuses(t, got, want, want)
		})
	}
}

func TestCanonicalGoComparisonRetainsOnlyBoundFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*canonicalGoReceipt)
		want   string
	}{
		{"unrelated package row lost", func(r *canonicalGoReceipt) { r.Terminals = r.Terminals[1:] },
			"reported-fail"},
		{"unrelated package row malformed", func(r *canonicalGoReceipt) {
			r.Terminals[0].Package = "other"
		}, "reported-fail"},
		{"duplicate invocation preserves first failure", func(r *canonicalGoReceipt) {
			r.Reason = "duplicate-invocation"
		}, "reported-fail"},
		{"conflicting duplicate failure row", func(r *canonicalGoReceipt) {
			r.Terminals = append(r.Terminals, r.Terminals[1])
		}, "incomplete"},
		{"row lacks actual fail action", func(r *canonicalGoReceipt) { r.Terminals[1].Action = "" },
			"incomplete"},
		{"foreign failure attempt", func(r *canonicalGoReceipt) { r.AttemptID = "stale" },
			"incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, receipt := canonicalGoComparisonFixture(t, testallplan.GoRosterActive)
			receipt.StreamComplete, receipt.Reason, *receipt.Exit = false, "stream-incomplete", 19
			receipt.Terminals[0].Status = "incomplete"
			receipt.Terminals[1].Status, receipt.Terminals[1].Action = "fail", "fail"
			tc.change(receipt)
			root := writeCanonicalGoComparisonFixture(t, plan, receipt)
			got := compareNestedCapture(root, plan)
			assertCanonicalGoComparisonStatuses(t, got, "incomplete", tc.want)
			if got.CanonicalGo == nil || got.ProtectedStatus != "incomplete" ||
				!slices.Contains(got.Gaps, testallplan.GoRosterDynamicGap) {
				t.Fatalf("active-top-level promoted dynamic applicability: %+v", got)
			}
			if tc.want == "reported-fail" && (got.LocalStatus != "fail" ||
				got.CanonicalGo.ExitCode == nil || *got.CanonicalGo.ExitCode != 19 ||
				got.CanonicalGo.ReportedStreamComplete == nil || *got.CanonicalGo.ReportedStreamComplete) {
				t.Fatalf("bound failure or separate invocation exit lost: %+v", got)
			}
			if tc.want != "reported-fail" && got.LocalStatus != "incomplete" {
				t.Fatalf("invocation exit alone invented a child failure: %+v", got)
			}
		})
	}
}

func TestCanonicalGoComparisonRefusesForeignReportRoot(t *testing.T) {
	plan, receipt := canonicalGoComparisonFixture(t, testallplan.GoRosterSubset)
	root := writeCanonicalGoComparisonFixture(t, plan, receipt)
	assertUnbound := func(target string) {
		t.Helper()
		got := compareNestedCapture(target, plan)
		if got.CanonicalGo == nil || got.CanonicalGo.Bound {
			t.Fatalf("symlink evidence qualified: %+v", got)
		}
		assertCanonicalGoComparisonStatuses(t, got, "incomplete", "incomplete")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	assertUnbound(alias)
	path := filepath.Join(root, captureDir, canonicalGoObservation)
	if err := os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".original", path); err != nil {
		t.Fatal(err)
	}
	assertUnbound(root)
}

func canonicalGoComparisonFixture(
	t *testing.T, coverage string,
) (captureState, *canonicalGoReceipt) {
	t.Helper()
	family := testallplan.ChildFamily{
		ID: testallplan.GoRosterFamily, ParentStep: "repo test script",
		Protocol: testallplan.GoRosterProtocol, Environment: canonicalGoEnv,
		Coverage: coverage, SnapshotSHA256: strings.Repeat("c", 64),
		Required: []testallplan.Child{
			{ID: "go-package/" + goFixturePkg, ResultMode: testallplan.GoPackageTerminal,
				Target: testallplan.FullPlatform},
			{ID: goFixtureCase, ResultMode: testallplan.ResultRun, Target: testallplan.FullPlatform},
			{ID: "go-package/tetra_language/no-tests", ResultMode: testallplan.ResultBuild,
				Target: testallplan.FullPlatform},
		},
	}
	var err error
	family.RevisionSHA256, err = family.Digest()
	if err != nil {
		t.Fatal(err)
	}
	expected := captureState{
		Plan: testallplan.Plan{
			Schema: testallplan.SchemaV3, Platform: testallplan.FullPlatform,
			Identity: testallplan.Identity{AttemptID: "current", CandidateSHA: strings.Repeat("a", 40),
				CandidateTree: strings.Repeat("b", 40), Profile: testallplan.FullProfile, Mode: "full"},
		},
		PlanSHA: strings.Repeat("c", 64),
		Nested: &testallplan.NestedInventory{
			Families:   []testallplan.ChildFamily{family},
			Unresolved: []string{testallplan.GoRosterDynamicGap},
		},
	}
	receipt, _ := canonicalGoRoster(expected)
	receipt.Argv, receipt.Environment = slices.Clone(canonicalGoArgv), maps.Clone(canonicalGoEnv)
	receipt.Environment["GOVERSION"] = "go1.26.5"
	receipt.Exit, receipt.StreamComplete, receipt.RawSHA256 = new(int), true, strings.Repeat("e", 64)
	for i := range receipt.Terminals {
		receipt.Terminals[i].Status, receipt.Terminals[i].Action = "pass", "pass"
	}
	return expected, receipt
}

func writeCanonicalGoComparisonFixture(
	t *testing.T, plan captureState, receipt *canonicalGoReceipt,
) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, captureDir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := captureWrite(dir, "plan.json", plan); err != nil {
		t.Fatal(err)
	}
	if err := captureWrite(dir, canonicalGoObservation, receipt); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertCanonicalGoComparisonStatuses(t *testing.T, got nestedComparison, pkg, leaf string) {
	t.Helper()
	if len(got.Children) != 3 || got.Children[0].Status != pkg ||
		got.Children[1].Status != leaf || got.Children[2].Status != "incomplete" {
		t.Fatalf("wrong canonical Go terminals: %+v", got.Children)
	}
	for _, child := range got.Children {
		if child.ExitCode != nil || child.FamilyID != testallplan.GoRosterFamily {
			t.Fatalf("wrong family or invented child exit: %+v", child)
		}
	}
}
