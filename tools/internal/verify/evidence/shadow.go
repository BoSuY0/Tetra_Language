package evidence

import (
	"errors"
	"math"
	"reflect"

	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
)

// Shadow stores all decisions for one named test before the fresh run starts.
type Shadow struct {
	Schema         string           `json:"schema"`
	RunID          string           `json:"run_id"`
	TestID         string           `json:"test_id"`
	PreviousOutput string           `json:"previous_output_sha256"`
	Decisions      []proof.Decision `json:"decisions"`
}

type FreshResult struct {
	Completed    bool    `json:"completed"`
	Passed       bool    `json:"passed"`
	OutputDigest string  `json:"output_sha256"`
	Seconds      float64 `json:"seconds"`
}

type ShadowComparison struct {
	Schema         string           `json:"schema"`
	RunID          string           `json:"run_id"`
	TestID         string           `json:"test_id"`
	PreviousOutput string           `json:"previous_output_sha256,omitempty"`
	Fresh          FreshResult      `json:"fresh"`
	Decisions      []proof.Decision `json:"decisions"`
}

// WriteShadow persists the candidate and non-candidate decisions before execution.
// Enforced or already observed decisions cannot be recorded as shadow decisions.
func (s *Store) WriteShadow(shadow Shadow) error {
	if err := validateShadow(shadow); err != nil {
		return err
	}
	return s.write("shadow", shadow.RunID, shadow.TestID, shadow)
}

func validateShadow(shadow Shadow) error {
	if shadow.Schema != "tetra.verify.shadow.v1" || shadow.RunID == "" ||
		!maps.CanonicalTestID(shadow.TestID) || len(shadow.Decisions) == 0 ||
		(shadow.PreviousOutput != "" && !isDigest(shadow.PreviousOutput)) {
		return errors.New("invalid shadow record")
	}
	seen := make(map[proof.Rule]bool)
	for _, decision := range shadow.Decisions {
		if decision.Test != shadow.TestID || !knownRule(decision.Rule) || seen[decision.Rule] ||
			decision.Enforced || decision.Observed || decision.Difference ||
			(decision.WouldSkip && !isDigest(shadow.PreviousOutput)) {
			return errors.New("invalid or duplicate shadow decision")
		}
		seen[decision.Rule] = true
	}
	return nil
}

func knownRule(rule proof.Rule) bool {
	return rule == proof.ExactRepeat || rule == proof.Unreached || rule == proof.EqualOutput
}

// CompareShadow records one fresh result against the previously stored decisions.
// An interrupted run remains unmeasured. Output digests are diagnostic only.
func (s *Store) CompareShadow(runID, testID string, fresh FreshResult) (ShadowComparison, error) {
	var shadow Shadow
	if err := s.read("shadow", runID, testID, &shadow); err != nil {
		return ShadowComparison{}, err
	}
	comparison, err := buildComparison(shadow, runID, testID, fresh)
	if err != nil {
		return ShadowComparison{}, err
	}
	if err := s.write("comparison", runID, testID, comparison); err != nil {
		return ShadowComparison{}, err
	}
	return comparison, nil
}

// ReadComparison verifies the persisted result against its original decisions.
func (s *Store) ReadComparison(runID, testID string) (ShadowComparison, error) {
	var shadow Shadow
	var stored ShadowComparison
	if err := s.read("shadow", runID, testID, &shadow); err != nil {
		return ShadowComparison{}, err
	}
	if err := s.read("comparison", runID, testID, &stored); err != nil {
		return ShadowComparison{}, err
	}
	if stored.PreviousOutput == "" {
		// The first v1 records stored the baseline in the accompanying shadow.
		stored.PreviousOutput = shadow.PreviousOutput
	}
	expected, err := buildComparison(shadow, runID, testID, stored.Fresh)
	if err != nil || !reflect.DeepEqual(stored, expected) {
		return ShadowComparison{}, errors.New("shadow comparison does not match its decisions")
	}
	return stored, nil
}

func buildComparison(shadow Shadow, runID, testID string,
	fresh FreshResult) (ShadowComparison, error) {
	if err := validateShadow(shadow); err != nil || shadow.RunID != runID ||
		shadow.TestID != testID || math.IsNaN(fresh.Seconds) || math.IsInf(fresh.Seconds, 0) ||
		fresh.Seconds < 0 || (!fresh.Completed && fresh.Passed) ||
		(fresh.OutputDigest != "" && !isDigest(fresh.OutputDigest)) {
		return ShadowComparison{}, errors.New("invalid fresh shadow result")
	}
	comparison := ShadowComparison{Schema: "tetra.verify.shadow-comparison.v1", RunID: runID,
		TestID: testID, PreviousOutput: shadow.PreviousOutput, Fresh: fresh, Decisions: shadow.Decisions}
	for i := range comparison.Decisions {
		decision := &comparison.Decisions[i]
		if !decision.WouldSkip || !fresh.Completed {
			continue
		}
		decision.Observed = true
		decision.Difference = !fresh.Passed
	}
	return comparison, nil
}

type RuleSummary struct {
	Rule         proof.Rule `json:"rule"`
	Decisions    int        `json:"decisions"`
	Candidates   int        `json:"candidates"`
	FreshRuns    int        `json:"fresh_runs"`
	Compared     int        `json:"compared"`
	Differences  int        `json:"differences"`
	SavedSeconds float64    `json:"projected_saved_seconds"`
}

// Summarize counts test/edit comparisons, not subtests or compiler entries.
func Summarize(comparisons []ShadowComparison) ([]RuleSummary, error) {
	rules := []proof.Rule{proof.ExactRepeat, proof.Unreached, proof.EqualOutput}
	index := make(map[proof.Rule]int, len(rules))
	result := make([]RuleSummary, len(rules))
	for i, rule := range rules {
		index[rule] = i
		result[i].Rule = rule
	}
	seen := make(map[string]bool)
	for _, comparison := range comparisons {
		key := comparison.RunID + "\x00" + comparison.TestID
		if comparison.Schema != "tetra.verify.shadow-comparison.v1" ||
			comparison.RunID == "" || !maps.CanonicalTestID(comparison.TestID) || seen[key] ||
			comparison.Fresh.Seconds < 0 || math.IsNaN(comparison.Fresh.Seconds) ||
			math.IsInf(comparison.Fresh.Seconds, 0) ||
			(!comparison.Fresh.Completed && comparison.Fresh.Passed) ||
			(comparison.Fresh.OutputDigest != "" && !isDigest(comparison.Fresh.OutputDigest)) ||
			(comparison.PreviousOutput != "" && !isDigest(comparison.PreviousOutput)) {
			return nil, errors.New("invalid or duplicate shadow comparison")
		}
		seen[key] = true
		seenRules := make(map[proof.Rule]bool)
		for _, decision := range comparison.Decisions {
			i, ok := index[decision.Rule]
			observed := decision.WouldSkip && comparison.Fresh.Completed
			difference := observed && !comparison.Fresh.Passed
			if !ok || seenRules[decision.Rule] || decision.Test != comparison.TestID ||
				decision.Enforced || decision.Observed != observed || decision.Difference != difference ||
				(decision.WouldSkip && !isDigest(comparison.PreviousOutput)) {
				return nil, errors.New("invalid compared decision")
			}
			seenRules[decision.Rule] = true
			summary := &result[i]
			summary.Decisions++
			if comparison.Fresh.Completed {
				summary.FreshRuns++
			}
			if !decision.WouldSkip {
				continue
			}
			summary.Candidates++
			if comparison.Fresh.Completed {
				summary.SavedSeconds += comparison.Fresh.Seconds
			}
			if decision.Observed {
				summary.Compared++
				if decision.Difference {
					summary.Differences++
				}
			}
		}
	}
	return result, nil
}
