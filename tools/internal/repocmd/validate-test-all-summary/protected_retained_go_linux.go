//go:build linux

package command

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const retainedIndexV2Schema = "tetra.test-all.original-index.v2"

type retainedCanonicalGo struct {
	Observation retainedOriginalRef `json:"observation"`
	Stream      retainedOriginalRef `json:"stream"`
}

func (g retainedCanonicalGo) valid() bool {
	return validRetainedGoRef(g.Observation, captureDir+"/"+canonicalGoObservation) &&
		validRetainedGoRef(g.Stream, captureDir+"/"+canonicalGoOriginalStream)
}

func validRetainedGoRef(ref retainedOriginalRef, name string) bool {
	if ref == (retainedOriginalRef{Name: name, Missing: "canonical-go-original-not-delivered"}) {
		return true
	}
	return ref.Name == name && validRetainedGoStoredRef(ref)
}

func validRetainedGoStoredRef(ref retainedOriginalRef) bool {
	switch ref.Missing {
	case "", "stored-original-missing", "stored-original-unreadable", "stored-digest-mismatch":
		return ref.valid()
	default:
		return false
	}
}

func retainedNamedGoArtifact(id string) string {
	return captureDir + "/canonical-go-terminals/" + providerWitnessDigest([]byte(canonicalGoFamily+
		"\x00"+id)) + ".jsonl"
}

func validRetainedNamedGo(row retainedIndexUnit) bool {
	if row.ExitCode != nil || row.Log != nil || row.Smoke != nil {
		return false
	}
	if row.Action == "" {
		return !row.Conflict && row.Terminal == (retainedOriginalRef{
			Missing: "canonical-go-named-terminal-unavailable"})
	}
	return (row.Action == "pass" || row.Action == "fail") &&
		row.Terminal.Name == retainedNamedGoArtifact(row.ID) && validRetainedGoStoredRef(row.Terminal) &&
		row.Conflict == (row.Terminal.Missing == "stored-digest-mismatch")
}

func joinRetainedGo(ctx context.Context, root *os.Root, plan testallplan.NestedPlan, pin string,
	index retainedCanonicalGo, rows map[protectedV3Key]retainedIndexUnit, witness protectedV3Witness,
	readLine func(retainedOriginalRef) ([]byte, bool), result *protectedV3JoinedOriginals,
) {
	readShared := func(ref retainedOriginalRef) []byte {
		if ref.StoredAs == "" || ctx.Err() != nil {
			return nil
		}
		raw, err := readBoundedRetainedOriginal(root, ref.StoredAs, int64(
			strictjson.DefaultLimits().MaxInputBytes))
		if err != nil || providerWitnessDigest(raw) != ref.SHA256 {
			return nil
		}
		return raw
	}
	observation, stream := readShared(index.Observation), readShared(index.Stream)
	if len(observation) == 0 || len(stream) == 0 {
		result.gaps = append(result.gaps, "v2 canonical Go shared observation or stream is unavailable")
		return
	}
	named, err := replayRetainedGo(plan, pin, observation, stream)
	if err != nil {
		result.gaps = append(result.gaps, err.Error())
		return
	}
	join := func(fact protectedV3Fact) bool {
		row := rows[fact.Key]
		line := named[row.ID]
		if row.Action != "" && row.Action == fact.Action && row.ResultMode == testallplan.ResultRun &&
			fact.Mode == row.ResultMode && fact.Target == row.Target && fact.Exit == nil && !row.Conflict &&
			row.Terminal.Name == fact.Artifact && row.Terminal.SHA256 == fact.ArtifactSHA256 && len(
			line) != 0 {
			if original, ok := readLine(row.Terminal); ok && bytes.Equal(original, line) {
				result.artifacts[fact.Artifact] = original
				return true
			}
		}
		result.gaps = append(result.gaps, fmt.Sprintf("named Go fact %q has no exact indexed original",
			fact.Key.ID))
		return false
	}
	for i, fact := range witness.Facts {
		if fact.Key.FamilyID == canonicalGoFamily && fact.Mode == testallplan.ResultRun {
			result.facts[i] = join(fact)
		}
	}
	if f := witness.RetainedFailure; f != nil && f.Key.FamilyID == canonicalGoFamily && f.Mode ==
		testallplan.ResultRun {
		result.standaloneNamedFailure = join(*f)
	}
}

func replayRetainedGo(plan testallplan.NestedPlan, pin string, observation, stream []byte) (
	map[string][]byte, error) {
	expected, _ := canonicalGoRoster(captureState{Plan: plan.Plan, PlanSHA: pin,
		Nested: &plan.NestedInventory})
	var observed canonicalGoReceipt
	environment := maps.Clone(canonicalGoEnv)
	environment["GOVERSION"] = "go1.26.5"
	if expected == nil || strictjson.Decode(observation, &observed, strictjson.DefaultLimits()) !=
		nil ||
		!sameCanonicalGoStage(*expected, observed) || !slices.Equal(observed.Argv, canonicalGoArgv) ||
		len(observed.Unmatched) != 0 || !maps.Equal(observed.Environment, environment) ||
		!nestedCommandExit(observed.Exit) {
		return nil, fmt.Errorf("v2 canonical Go observation does not bind the pinned watched invocation")
	}
	if *observed.Exit != 0 {
		expected.Reason = "invocation-failed"
	}
	facts, sum, complete := scanCanonicalGoStream(bytes.NewReader(stream))
	if observed.Reason != expected.Reason || !observed.StreamComplete || !complete || sum !=
		observed.RawSHA256 {
		return nil, fmt.Errorf(
			"v2 canonical Go stream does not match the complete invocation observation")
	}
	applyCanonicalGoFacts(expected, facts)
	finalizeCanonicalGoRows(expected)
	if !slices.Equal(expected.Terminals, observed.Terminals) {
		return nil, fmt.Errorf("v2 canonical Go observation disagrees with replayed terminal rows")
	}
	named := make(map[string][]byte)
	for _, row := range expected.Terminals {
		if row.Test == "" || (row.Status != "pass" && row.Status != "fail") {
			continue
		}
		pkg := facts[row.Package]
		if pkg == nil {
			continue
		}
		fact := pkg.tests[row.Test]
		if fact == nil || !fact.complete() || fact.action != row.Status || fact.offset < 0 ||
			fact.length < 1 || fact.offset > int64(len(stream))-int64(fact.length) {
			continue
		}
		line := stream[fact.offset : fact.offset+int64(fact.length)]
		if line[len(line)-1] == '\n' && bytes.Count(line, []byte{'\n'}) == 1 &&
			(fact.offset == 0 || stream[fact.offset-1] == '\n') {
			named[row.ID] = line
		}
	}
	return named, nil
}
