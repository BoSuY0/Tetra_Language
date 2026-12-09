//go:build linux && amd64

package command

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

func retainOwnerCanonicalGo(report *os.Root, plan testallplan.NestedPlan, pin string,
	sink *testallcapture.Sink) error {
	expected, planned := canonicalGoRoster(captureState{Plan: plan.Plan, PlanSHA: pin,
		Nested: &plan.NestedInventory})
	if !planned {
		return nil
	}
	if expected == nil {
		return errors.New("planned canonical Go roster is unsupported")
	}
	receipt, err := readOwnerCaptureInput(report, testallcapture.CanonicalGoObservationName)
	var observed canonicalGoReceipt
	environment := maps.Clone(canonicalGoEnv)
	environment["GOVERSION"] = "go1.26.5"
	if err != nil || strictjson.Decode(receipt, &observed, strictjson.DefaultLimits()) != nil ||
		!sameCanonicalGoStage(*expected, observed) || !slices.Equal(observed.Argv, canonicalGoArgv) ||
		len(observed.Unmatched) != 0 || !maps.Equal(observed.Environment, environment) ||
		observed.Exit == nil || *observed.Exit < 0 || *observed.Exit > 255 ||
		*observed.Exit == 126 || *observed.Exit == 127 {
		return errors.New("no bound canonical Go invocation observation")
	}
	if *observed.Exit != 0 {
		expected.Reason = "invocation-failed"
	}
	if observed.Reason != expected.Reason || !observed.StreamComplete {
		return errors.New("canonical Go invocation did not establish a complete original stream")
	}
	raw, err := readOwnerCaptureInput(report, testallcapture.CanonicalGoStreamName)
	if err != nil {
		return errors.New("canonical Go raw stream was not retained in the closed spool")
	}
	facts, sum, complete := scanCanonicalGoStream(bytes.NewReader(raw))
	if !complete || sum != observed.RawSHA256 {
		return errors.New("canonical Go raw stream does not match the invocation observation")
	}
	applyCanonicalGoFacts(expected, facts)
	finalizeCanonicalGoRows(expected)
	if !slices.Equal(expected.Terminals, observed.Terminals) {
		return errors.New("canonical Go raw terminals do not match the invocation observation")
	}
	var spans []testallcapture.CanonicalGoSpan
	for _, row := range expected.Terminals {
		if row.Test == "" || (row.Status != "pass" && row.Status != "fail") {
			continue
		}
		pkg := facts[row.Package]
		if pkg == nil {
			continue
		}
		fact := pkg.tests[row.Test]
		if fact != nil && fact.complete() && fact.action == row.Status {
			spans = append(spans, testallcapture.CanonicalGoSpan{
				ID: row.ID, Action: fact.action, Offset: fact.offset, Length: fact.length,
			})
		}
	}
	if err := sink.RecordCanonicalGo(receipt, raw, spans); err != nil {
		return errors.New("canonical Go original retention failed")
	}
	return nil
}
