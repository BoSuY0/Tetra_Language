//go:build linux

package main

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

type proofLeaseFixture struct{ image slot.Image }

func (l proofLeaseFixture) Path() string                        { return "/fixture" }
func (l proofLeaseFixture) Image() slot.Image                   { return l.image }
func (l proofLeaseFixture) Release(context.Context, bool) error { return nil }

func TestFullProofBinderStaysShadowAndBindsAnchor(t *testing.T) {
	const name = "./compiler/example/TestOne"
	lease := proofLeaseFixture{image: slot.Image{Digest: "new", GitTree: "tree", Sealed: true,
		Level: slot.Full}}
	anchor := verifyfull.Anchor{Proof: proof.Anchor{ID: "1", Image: "old", Finished: true, Cold: true,
		Tests: map[string]proof.AnchorTest{name: {Status: "passed"}}},
		Receipt: ledger.Receipt{Image: "old", EnvironmentDigest: "environment"}}
	binder := fullProofBinder{}
	bound, err := binder.Bind(context.Background(), lease, anchor, []string{name}, "environment")
	if err != nil {
		t.Fatal(err)
	}
	if bound.Image() != "new" || bound.AnchorImage() != "old" || bound.AnchorID() != "1" {
		t.Fatal("image or anchor binding differs")
	}
	if _, known := bound.Native(name); known {
		t.Fatal("unknown native classification was accepted")
	}
	if _, complete := bound.Changes(); complete {
		t.Fatal("unknown change inventory was accepted")
	}
	for _, leg := range []string{"merge.go", "cold.sharded"} {
		decision, id, err := bound.Decide(context.Background(), leg, name)
		if err != nil || id != "1" || decision.Enforced || decision.WouldSkip {
			t.Fatalf("leg=%s decision=%+v err=%v", leg, decision, err)
		}
	}
	if _, err := binder.Bind(
		context.Background(), lease, anchor, []string{name}, "other"); err == nil {
		t.Fatal("changed environment was accepted")
	}
}

func TestChangedManifestPathsIncludesExactChanges(t *testing.T) {
	entry := func(path, mode, oid string) verifyfull.TreeEntry {
		return verifyfull.TreeEntry{Path: []byte(path), Mode: mode, OID: oid}
	}
	old := verifyfull.TreeManifest{Entries: []verifyfull.TreeEntry{
		entry("deleted", "100644", "a"), entry("modified", "100644", "b"),
		entry("mode", "100644", "c"), entry("same", "100644", "d")}}
	current := verifyfull.TreeManifest{Entries: []verifyfull.TreeEntry{
		entry("added", "100644", "e"), entry("modified", "100644", "f"),
		entry("mode", "100755", "c"), entry("same", "100644", "d")}}
	if got, want := changedManifestPaths(old, current),
		[]string{"added", "deleted", "mode", "modified"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("changed paths=%v, want %v", got, want)
	}
}

func TestFullShadowDecisionsRunConcurrentlyAndCompare(t *testing.T) {
	const a, b = "./compiler/example/TestA", "./compiler/example/TestB"
	store, err := evidence.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	anchor := proof.Anchor{ID: "1", Image: "old", Finished: true, Cold: true,
		Tests: map[string]proof.AnchorTest{a: {Status: "passed"}, b: {Status: "passed"}}}
	facts := func(id string) proof.TestEvidence {
		inputs := maps.InputSet{Digest: "inputs", CompleteExceptDetached: true}
		old := proof.ImageEvidence{Image: "old", Sealed: true, BoundToImage: true,
			Environment: "env", BuildConfiguration: "build", NonCompiler: "packages", Inputs: inputs}
		now := old
		now.Image = "new"
		return proof.TestEvidence{Previous: proof.PreviousPass{TestID: id, RunID: "1",
			Fresh: true, Passed: true, ImageEvidence: old}, Current: now, Kind: "go",
			Class: "ordinary", ClassificationKnown: true, Native: true, NativeKnown: true,
			ProcessClassKnown: true, ProcessScanImage: "new"}
	}
	digest := evidence.Digest([]byte("pass"))
	bound := &fullBoundProofs{anchor: anchor, anchorID: "1", image: "new", anchorImage: "old",
		paths: []string{"compiler/example/example.go"}, changesComplete: true,
		evidence: map[string]proof.TestEvidence{a: facts(a), b: facts(b)},
		passes:   map[string]evidence.Pass{a: {OutputDigest: digest}, b: {OutputDigest: digest}},
		store:    store, run: "fixture", seen: map[string]map[string]bool{},
		replayed: map[string]*fullReplayCall{}}
	started := make(chan string, 2)
	release := make(chan struct{})
	var calls atomic.Int32
	bound.consult = func(_ context.Context, id string, _ evidence.Pass,
		_ proof.TestEvidence) (*proof.VerdictOutcome, string) {
		calls.Add(1)
		started <- id
		<-release
		raw := fmt.Sprintf(`{"schema":"tetra.test.build-replay.v1","mode":"replay",`+
			`"tests":[{"test":%q,"inside_record":true,"reason":"",`+
			`"entries":[{"index":0,"entry":"BuildFileWithStatsOpt",`+
			`"status":"equal","unrecordable":false,"reason":""}]}]}`, id)
		replay, readErr := proof.ReadReplay(strings.NewReader(raw))
		if readErr != nil {
			return nil, readErr.Error()
		}
		return &proof.VerdictOutcome{Candidate: true, Replay: replay}, "fixture equal"
	}
	var workers sync.WaitGroup
	decisions := make([]proof.Decision, 3)
	errs := make([]error, 3)
	for i, task := range []struct{ leg, id string }{{"one", a}, {"two", a}, {"one", b}} {
		workers.Add(1)
		go func(i int, leg, id string) {
			defer workers.Done()
			decisions[i], _, errs[i] = bound.Decide(context.Background(), leg, id)
		}(i, task.leg, task.id)
	}
	first, second := <-started, <-started
	close(release)
	workers.Wait()
	if first == second || calls.Load() != 2 {
		t.Fatalf("concurrent replays=%q,%q calls=%d", first, second, calls.Load())
	}
	for i, decision := range decisions {
		if errs[i] != nil || !decision.WouldSkip || decision.Enforced {
			t.Fatalf("decision=%+v error=%v", decision, errs[i])
		}
	}
	compared, err := bound.FinishShadow(map[string][]ledger.Result{
		"one": {{ID: a, Status: "passed"}, {ID: b, Status: "failed"}},
		"two": {{ID: a, Status: "passed"}},
	})
	if err != nil || len(compared) != 3 {
		t.Fatalf("comparisons=%+v error=%v", compared, err)
	}
	for _, result := range compared {
		for _, decision := range result.Decisions {
			if decision.Rule == proof.EqualOutput && (!decision.Observed ||
				decision.Difference != (result.Test == b)) {
				t.Fatalf("comparison=%+v", result)
			}
		}
	}
}

func TestFullEnforcedReplayAndFallback(t *testing.T) {
	const id = "./compiler/example/TestA"
	for _, tc := range []struct {
		name, status string
		failed       bool
		disabled     bool
		wantSkip     bool
	}{
		{"equal", "equal", false, false, true},
		{"changed output", "changed", false, false, false},
		{"replay failure", "", true, false, false},
		{"disabled", "equal", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := evidence.NewStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			anchor := proof.Anchor{ID: "1", Image: "old", Cold: true, Finished: true,
				Tests: map[string]proof.AnchorTest{id: {Status: "passed"}}}
			inputs := maps.InputSet{Digest: "inputs", CompleteExceptDetached: true}
			old := proof.ImageEvidence{Image: "old", Sealed: true, BoundToImage: true,
				Environment: "env", BuildConfiguration: "build", NonCompiler: "packages", Inputs: inputs}
			now := old
			now.Image = "new"
			facts := proof.TestEvidence{Previous: proof.PreviousPass{TestID: id, RunID: "1",
				Fresh: true, Passed: true, ImageEvidence: old}, Current: now, Kind: "go",
				Class: "ordinary", ClassificationKnown: true, Native: true, NativeKnown: true,
				ProcessClassKnown: true, ProcessScanImage: "new"}
			pass := evidence.Pass{OutputDigest: evidence.Digest([]byte("pass")), Inputs: inputs,
				Observation: maps.Observation{CompleteExceptDetached: true,
					DetachedChildren: []maps.DetachedChild{{Path: "/native"}}}}
			bound := &fullBoundProofs{anchor: anchor, anchorID: "1", image: "new", anchorImage: "old",
				paths: []string{"compiler/example.go"}, changesComplete: true,
				evidence: map[string]proof.TestEvidence{id: facts}, passes: map[string]evidence.Pass{id: pass},
				store: store, run: "fixture", seen: map[string]map[string]bool{},
				replayed: map[string]*fullReplayCall{}, enforce: map[proof.Rule]bool{proof.EqualOutput: true},
				disabled: map[proof.Rule]bool{proof.EqualOutput: tc.disabled}}
			if native, known := bound.Native(id); !native || !known {
				t.Fatalf("partial pass native=%t known=%t", native, known)
			}
			bound.consult = func(context.Context, string, evidence.Pass,
				proof.TestEvidence) (*proof.VerdictOutcome, string) {
				if tc.failed {
					return nil, "replay failed"
				}
				raw := fmt.Sprintf(`{"schema":"tetra.test.build-replay.v1","mode":"replay",`+
					`"tests":[{"test":%q,"inside_record":true,"reason":"",`+
					`"entries":[{"index":0,"entry":"BuildFileWithStatsOpt",`+
					`"status":%q,"unrecordable":false,"reason":""}]}]}`, id, tc.status)
				replay, err := proof.ReadReplay(strings.NewReader(raw))
				if err != nil {
					t.Fatal(err)
				}
				return &proof.VerdictOutcome{Candidate: true, Replay: replay}, "replay complete"
			}
			decision, _, err := bound.Decide(context.Background(), "go", id)
			if err != nil || decision.Enforced != tc.wantSkip {
				t.Fatalf("decision=%+v err=%v", decision, err)
			}
			result := ledger.Result{ID: id, Status: "passed"}
			if tc.wantSkip {
				result.Status, result.Proof = "skipped", string(proof.EqualOutput)
			}
			comparisons, err := bound.FinishShadow(map[string][]ledger.Result{"go": {result}})
			if err != nil || (tc.wantSkip && len(comparisons) != 0) ||
				(!tc.wantSkip && len(comparisons) != 1) {
				t.Fatalf("comparisons=%+v err=%v", comparisons, err)
			}
		})
	}
}
