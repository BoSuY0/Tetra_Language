//go:build linux

package full

import (
	"context"
	"fmt"
	"strings"

	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
)

// fixtureBinder supplies synthetic, explicitly controlled replay attestations.
// It exercises the real engine; it is not evidence about production replay.
type fixtureBinder struct {
	paths []string
	calls int
}

type fixtureBound struct {
	image, anchorID, anchorImage string
	paths                        []string
	engine                       *proof.Engine
}

func (b *fixtureBinder) Bind(_ context.Context, lease SlotLease, anchor Anchor,
	names []string, _ string,
) (BoundProofs, error) {
	b.calls++
	scan, err := proof.ReadProcessScan(strings.NewReader(
		`{"schema":"tetra.test.process-behavior-scan.v1","entries":[]}`))
	if err != nil {
		return nil, err
	}
	evidence := make(map[string]proof.TestEvidence)
	for _, id := range names {
		replay, err := proof.ReadReplay(strings.NewReader(fmt.Sprintf(
			`{"schema":"tetra.test.build-replay.v1","mode":"replay","tests":[`+
				`{"test":%q,"inside_record":true,"reason":"","entries":[`+
				`{"index":0,"entry":"BuildFileWithStatsOpt","status":"equal",`+
				`"unrecordable":false,"reason":""}]}]}`, id)))
		if err != nil {
			return nil, err
		}
		old := proof.ImageEvidence{Image: anchor.Proof.Image, Sealed: true, BoundToImage: true,
			Environment: "fixture", BuildConfiguration: "fixture", NonCompiler: "fixture",
			Inputs: maps.InputSet{Digest: "fixture", Complete: true}}
		now := old
		now.Image = lease.Image().Digest
		evidence[id] = proof.TestEvidence{Previous: proof.PreviousPass{TestID: id,
			RunID: anchor.Proof.ID, Fresh: true, Passed: true, ImageEvidence: old}, Current: now,
			Replay: replay, Kind: "go", Class: "ordinary", ClassificationKnown: true,
			Deterministic: true, Native: true, NativeKnown: true, ProcessClassKnown: true,
			ProcessScan: scan, ProcessScanImage: now.Image}
	}
	engine, err := proof.New(proof.Config{Named: names, Mode: "full", LastCold: anchor.Proof,
		Evidence: evidence, ChangedPaths: b.paths, ChangesComplete: true,
		Enforce: map[proof.Rule]bool{proof.EqualOutput: true}})
	if err != nil {
		return nil, err
	}
	return fixtureBound{image: lease.Image().Digest, anchorID: anchor.Proof.ID,
		anchorImage: anchor.Proof.Image, paths: b.paths, engine: engine}, nil
}

func (b fixtureBound) Image() string              { return b.image }
func (b fixtureBound) AnchorID() string           { return b.anchorID }
func (b fixtureBound) AnchorImage() string        { return b.anchorImage }
func (b fixtureBound) Changes() ([]string, bool)  { return b.paths, true }
func (b fixtureBound) Native(string) (bool, bool) { return true, true }
func (b fixtureBound) Decide(ctx context.Context, _, id string) (proof.Decision, string, error) {
	if _, err := b.engine.Skip(ctx, id); err != nil {
		return proof.Decision{}, b.anchorID, err
	}
	for _, decision := range b.engine.Decisions() {
		if decision.Test == id && decision.Enforced {
			return decision, b.anchorID, nil
		}
	}
	return proof.Decision{}, b.anchorID, nil
}
