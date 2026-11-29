package full

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
	"tetra_language/tools/internal/verify/proof"
)

type fixedBinder struct{ bound fixedBound }

type unusedBinder struct{ called bool }

func (b *unusedBinder) Bind(
	context.Context, SlotLease, Anchor, []string, string,
) (BoundProofs, error) {
	b.called = true
	return nil, nil
}

func (b fixedBinder) Bind(
	context.Context, SlotLease, Anchor, []string, string,
) (BoundProofs, error) {
	return b.bound, nil
}

func TestProofFlagsRejectOverlay(t *testing.T) {
	for _, tc := range []struct {
		flags string
		clear bool
	}{
		{"", true}, {"-p=1", true}, {"-p=2", true}, {"-p=3", true}, {"-p=4", true},
		{"-p=0", false}, {"-p=5", false}, {"-overlay=/external.json", false},
		{"-p=1 -tags=custom", false},
	} {
		t.Run(tc.flags, func(t *testing.T) {
			executor := auditExecutor(func(_ context.Context,
				job verifyexec.Job,
			) (verifyexec.Outcome, error) {
				_, err := job.Stdout.Write([]byte(tc.flags))
				return verifyexec.Outcome{}, err
			})
			clear, err := proofFlagsClear(context.Background(), executor, "run", "/image", nil)
			if err != nil || clear != tc.clear {
				t.Fatalf("clear=%t err=%v", clear, err)
			}
		})
	}
}

func TestProofCGODiscoveryUsesItsOwnEnvironment(t *testing.T) {
	leg := inventoryLeg{ID: "merge.cgo-refusals", Kind: "go", Cases: []string{"TestOne"},
		CommandLines: []string{"CGO_ENABLED=1 go test -json ./compiler ./compiler/tests/memory \\",
			"  -run <cgo-pattern> -count=1 -timeout=10m"}}
	patterns := cgoDiscoveryPatterns(leg)
	if len(patterns) != 2 || patterns[0] != "./compiler" || patterns[1] != "./compiler/tests/memory" {
		t.Fatalf("cgo discovery patterns=%v", patterns)
	}
	env := cgoDiscoveryEnvironment([]string{"CGO_ENABLED=0", "GOPROXY=off"})
	if strings.Join(env, " ") != "GOPROXY=off CGO_ENABLED=1" {
		t.Fatalf("cgo discovery environment=%v", env)
	}
	if len(proofPatterns(leg)) != 0 {
		t.Fatal("cgo leg can use a proof without a C toolchain attestation")
	}
}

func TestProofCGOLegIsDiscoveredButRunsFresh(t *testing.T) {
	opts, _, _, slots, _ := machineFixture(t)
	root := slots.lease.path
	if err := os.MkdirAll(filepath.Join(root, "sample"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sample", "sample_test.go"),
		[]byte("package sample\nfunc TestPass() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := "./sample/TestPass"
	anchor := anchorBody{Number: 1, Receipt: ledger.Receipt{Image: "old-image"},
		Tests: map[string]proof.AnchorTest{id: {Status: "passed"}},
		Legs: []legResult{{ID: "merge.cgo-refusals",
			Tests: []ledger.Result{{ID: id, Status: "passed"}}}}}
	bound := fixedBound{image: "image-1", anchorID: "1", anchorImage: "old-image",
		decisionAnchor: "1", complete: true, nativeKnown: true, enforced: true}
	opts.Proofs = fixedBinder{bound}
	leg := inventoryLeg{ID: "merge.cgo-refusals", Kind: "go", Class: "merge", CPUSeconds: 10,
		WallSeconds: 10, Cases: []string{"TestPass"}, CommandLines: []string{
			"CGO_ENABLED=1 go test -json ./sample -run <cgo-pattern> -count=1 -timeout=1m"}}
	executor := &fakeExecutor{}
	plans, audit, err := planProofs(context.Background(), opts, executor, "run", slots.lease,
		anchor, tierInventory{Legs: []inventoryLeg{leg}}, []string{"CGO_ENABLED=0"},
		AuditStore{Dir: filepath.Join(opts.Root, "audit")})
	if err != nil || len(plans[leg.ID].packages) != 1 || len(plans[leg.ID].omitted) != 0 ||
		len(audit) != 0 {
		t.Fatalf("plans=%+v audit=%+v err=%v", plans, audit, err)
	}
	if len(executor.jobs) != 1 || strings.Join(executor.jobs[0].Env, " ") != "CGO_ENABLED=1" {
		t.Fatalf("discovery jobs=%+v", executor.jobs)
	}
}

func TestProofsNeedFreshMapCollector(t *testing.T) {
	opts, plan, raw, _, maps := machineFixture(t)
	opts.EnvironmentDigest = testEnvironmentDigest
	executor := &fakeExecutor{}
	if code, err := runPlan(context.Background(), opts,
		verify.Services{Executor: executor}, plan, raw); code != 0 || err != nil {
		t.Fatalf("cold: code=%d err=%v", code, err)
	}
	binder := &unusedBinder{}
	opts.Cold, opts.Proofs = false, binder
	if code, err := runPlan(context.Background(), opts,
		verify.Services{Executor: executor}, plan, raw); code != 0 || err != nil {
		t.Fatalf("fresh fallback: code=%d err=%v", code, err)
	}
	if binder.called || maps.called != 2 {
		t.Fatalf("unsupported map collector accepted proofs: binder=%t maps=%d",
			binder.called, maps.called)
	}
}

type fixedBound struct {
	image, anchorID, anchorImage, decisionAnchor string
	paths                                        []string
	complete, native, nativeKnown, enforced      bool
}

func (b fixedBound) Image() string              { return b.image }
func (b fixedBound) AnchorID() string           { return b.anchorID }
func (b fixedBound) AnchorImage() string        { return b.anchorImage }
func (b fixedBound) Changes() ([]string, bool)  { return b.paths, b.complete }
func (b fixedBound) Native(string) (bool, bool) { return b.native, b.nativeKnown }
func (b fixedBound) Decide(_ context.Context, _, id string) (proof.Decision, string, error) {
	return proof.Decision{Test: id, Rule: proof.EqualOutput, WouldSkip: true,
		Enforced: b.enforced}, b.decisionAnchor, nil
}

func TestBoundProofsFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*fixedBound)
		want   int
		bad    bool
	}{
		{"matching enforced proof", func(*fixedBound) {}, 1, false},
		{"wrong image", func(b *fixedBound) { b.image = "other" }, 0, true},
		{"wrong anchor", func(b *fixedBound) { b.anchorID = "2" }, 0, true},
		{"wrong anchor image", func(b *fixedBound) { b.anchorImage = "other" }, 0, true},
		{"decision names another anchor", func(b *fixedBound) { b.decisionAnchor = "2" }, 0, false},
		{"shadow only", func(b *fixedBound) { b.enforced = false }, 0, false},
		{"unknown native classification", func(b *fixedBound) { b.nativeKnown = false }, 0, false},
		{"unknown native changes", func(b *fixedBound) { b.complete = false }, 0, false},
		{"native testkit change", func(b *fixedBound) {
			b.paths = []string{"compiler/testkit/a.go"}
		}, 0, false},
		{"non-native testkit change", func(b *fixedBound) {
			b.native = false
			b.paths = []string{"compiler/testkit/a.go"}
		}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, _, _, slots, _ := machineFixture(t)
			root := slots.lease.path
			if err := os.MkdirAll(filepath.Join(root, "sample"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "sample", "sample_test.go"), []byte(
				"package sample\nfunc TestPass() {}\nfunc TestNew() {}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			b := fixedBound{image: "image-1", anchorID: "1", anchorImage: "old-image",
				decisionAnchor: "1", complete: true, native: true, nativeKnown: true, enforced: true}
			tc.change(&b)
			opts.Proofs = fixedBinder{b}
			leg := inventoryLeg{ID: "go", Kind: "go", Class: "merge", CPUSeconds: 10,
				WallSeconds: 10, CommandLines: []string{"go test -json ./sample -count=1"}}
			id := "./sample/TestPass"
			anchor := anchorBody{Number: 1, Receipt: ledger.Receipt{Image: "old-image"},
				Tests:      map[string]proof.AnchorTest{id: {Status: "passed"}},
				MapResults: []MapResult{{Test: id, Complete: true}},
				Legs:       []legResult{{ID: "go", Tests: []ledger.Result{{ID: id, Status: "passed"}}}}}
			plans, audit, err := planProofs(context.Background(), opts, &fakeExecutor{}, "run",
				slots.lease, anchor, tierInventory{Legs: []inventoryLeg{leg}}, nil,
				AuditStore{Dir: filepath.Join(opts.Root, "audit")})
			if (err != nil) != tc.bad || (!tc.bad && (len(plans["go"].omitted) != tc.want ||
				len(audit) != tc.want)) {
				t.Fatalf("plans=%+v audit=%+v err=%v", plans, audit, err)
			}
			if _, ok := plans["go"].omitted["./sample/TestNew"]; ok {
				t.Fatal("unanchored test was omitted")
			}
		})
	}
}

func TestLiveOnlyAndSkippedAnchorNeverBecomeProofSources(t *testing.T) {
	opts, _, _, slots, _ := machineFixture(t)
	root := slots.lease.path
	if err := os.MkdirAll(filepath.Join(root, "sample"), 0o700); err != nil {
		t.Fatal(err)
	}
	data := "package sample\nfunc TestLive() {}\nfunc TestSkipped() {}\nfunc TestOrdinary() {}\n"
	testFile := filepath.Join(root, "sample", "sample_test.go")
	if err := os.WriteFile(testFile, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	bound := fixedBound{image: "image-1", anchorID: "1", anchorImage: "old-image",
		decisionAnchor: "1", complete: true, nativeKnown: true, enforced: true}
	opts.Proofs = fixedBinder{bound}
	leg := inventoryLeg{ID: "go", Kind: "go", Class: "merge", CPUSeconds: 10,
		WallSeconds: 10, CommandLines: []string{"go test -json ./sample -count=1"}}
	anchor := anchorBody{Number: 1, Receipt: ledger.Receipt{Image: "old-image"},
		Tests: map[string]proof.AnchorTest{
			"./sample/TestLive":     {Status: "passed"},
			"./sample/TestSkipped":  {Status: "skipped"},
			"./sample/TestOrdinary": {Status: "passed"},
		}, Legs: []legResult{{ID: "go", Tests: []ledger.Result{
			{ID: "./sample/TestLive", Status: "passed"},
			{ID: "./sample/TestSkipped", Status: "passed"},
			{ID: "./sample/TestOrdinary", Status: "passed"},
		}}}}
	inventory := tierInventory{Legs: []inventoryLeg{leg}, LiveOnly: []liveonly.Entry{{
		Package: "./sample", Test: "TestLive", Reason: "fixture", Inputs: []string{"input"},
	}}}
	plans, audit, err := planProofs(context.Background(), opts, &fakeExecutor{}, "run",
		slots.lease, anchor, inventory, nil, AuditStore{Dir: filepath.Join(opts.Root, "audit")})
	if err != nil || len(plans["go"].omitted) != 1 || len(audit) != 1 ||
		audit[0].TestID != "./sample/TestOrdinary" {
		t.Fatalf("plans=%+v audit=%+v err=%v", plans, audit, err)
	}
}

func TestProofSkipIsExactAcrossPackages(t *testing.T) {
	for _, tc := range []struct {
		name       string
		packages   []goshard.DiscoveredPackage
		proven     []string
		wantOmit   int
		wantSkip   string
		wantNoExec bool
	}{
		{"mixed", []goshard.DiscoveredPackage{{ImportPath: "tetra_language/a",
			Tests: []string{"TestA", "TestAB"}}}, []string{"./a/TestA"}, 1, "-skip=^(TestA)$", false},
		{"collision", []goshard.DiscoveredPackage{{ImportPath: "tetra_language/a",
			Tests: []string{"TestA", "TestB"}}, {ImportPath: "tetra_language/b",
			Tests: []string{"TestA", "TestC"}}}, []string{"./a/TestA"}, 0, "", false},
		{"whole package", []goshard.DiscoveredPackage{{ImportPath: "tetra_language/a",
			Tests: []string{"TestA"}}}, []string{"./a/TestA"}, 1, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := legProofs{packages: tc.packages, omitted: map[string]ledger.Result{}}
			for _, id := range tc.proven {
				plan.omitted[id] = ledger.Result{ID: id, Status: "skipped", Proof: "proof"}
			}
			removeSkipCollisions(&plan)
			if len(plan.omitted) != tc.wantOmit {
				t.Fatalf("omitted=%v", plan.omitted)
			}
			leg := inventoryLeg{Kind: "go", CommandLines: []string{"go test -json ./... -count=1"}}
			command, _, err := goProofCommand(leg, plan)
			if err != nil || (command == "") != tc.wantNoExec || !strings.Contains(command, tc.wantSkip) {
				t.Fatalf("command=%q err=%v", command, err)
			}
		})
	}
}

func TestProofDeferredSelectionPreservesSubtestCases(t *testing.T) {
	const pkg = "tetra_language/compiler/tests/memory"
	leg := inventoryLeg{Kind: "go", CommandLines: []string{
		"go test -json ./compiler/tests/memory -run <deferred-pattern> -count=1 -timeout=120m"},
		Cases: []string{"./compiler/tests/memory/TestOne/child", "./compiler/tests/memory/TestTwo"}}
	if len(proofPatterns(leg)) != 1 {
		t.Fatal("deferred Go command is not recognized")
	}
	packages := selectedProofPackages(leg, []goshard.DiscoveredPackage{{ImportPath: pkg,
		Tests: []string{"TestOne", "TestTwo", "TestOther"}}})
	if len(packages[0].Tests) != 2 {
		t.Fatalf("selected names=%v", packages[0].Tests)
	}
	plan := legProofs{packages: packages, omitted: map[string]ledger.Result{
		"./compiler/tests/memory/TestOne": {Status: "skipped"}}}
	command, omitted, err := goProofCommand(leg, plan)
	if err != nil || len(omitted) != 0 || !strings.Contains(command, "-skip=^(TestOne)$") ||
		!strings.Contains(command, "'^(TestOne|TestTwo)$'") {
		t.Fatalf("command=%q omitted=%v err=%v", command, omitted, err)
	}
	plan.omitted["./compiler/tests/memory/TestTwo"] = ledger.Result{Status: "skipped"}
	command, omitted, err = goProofCommand(leg, plan)
	if err != nil || command != "" || len(omitted) != 1 || omitted[0] != pkg {
		t.Fatalf("all omitted command=%q packages=%v err=%v", command, omitted, err)
	}
}

func TestProofIndexDoesNotGuessTestDirectories(t *testing.T) {
	for _, tc := range []struct {
		name, result, want string
		index              map[string]bool
		bad                bool
	}{
		{"directory", "./compiler/TestData/TestOne/child", "./compiler/TestData/TestOne",
			map[string]bool{"./compiler/TestData/TestOne": true}, false},
		{"ambiguous", "./compiler/TestData/TestOne", "",
			map[string]bool{"./compiler/TestData": true, "./compiler/TestData/TestOne": true}, true},
		{"unknown", "./compiler/TestData/TestOne", "", map[string]bool{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := indexedTopLevel(tc.result, tc.index)
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("top-level=%q err=%v", got, err)
			}
		})
	}
}
