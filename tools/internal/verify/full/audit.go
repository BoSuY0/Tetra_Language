package full

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	mathrand "math/rand"
	"sort"
)

// ReachWeights supplies relative audit weights. Unknown or invalid weights use 1.
type ReachWeights interface {
	Weight(testID string) (float64, bool)
}

// AuditCandidate is a test already proven unchanged against the cold anchor.
// Unknown durations use the whole audit budget.
type AuditCandidate struct {
	TestID          string
	Rule            string
	EstimateSeconds float64
}

// AuditSample records the random seed and the tests selected after proof decisions.
type AuditSample struct {
	Seed             uint64
	Tests            []AuditCandidate
	EstimatedSeconds float64
}

// DrawAuditSample selects a weighted random sample without replacement.
// The caller must enforce the actual wall deadline and refuse incomplete audits.
func DrawAuditSample(candidates []AuditCandidate, weights ReachWeights,
	budgetSeconds float64,
) (AuditSample, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return AuditSample{}, fmt.Errorf("audit random seed: %w", err)
	}
	return drawAuditSample(candidates, weights, budgetSeconds, binary.LittleEndian.Uint64(raw[:]))
}

func drawAuditSample(candidates []AuditCandidate, weights ReachWeights,
	budget float64, seed uint64,
) (AuditSample, error) {
	result := AuditSample{Seed: seed, Tests: []AuditCandidate{}}
	if budget <= 0 || math.IsNaN(budget) || math.IsInf(budget, 0) {
		return result, fmt.Errorf("audit budget must be finite and positive")
	}
	type choice struct {
		candidate AuditCandidate
		duration  float64
		priority  float64
	}
	rng := mathrand.New(mathrand.NewSource(int64(seed)))
	seen := make(map[string]bool, len(candidates))
	choices := make([]choice, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.TestID == "" || candidate.Rule == "" || seen[candidate.TestID] {
			return result, fmt.Errorf("audit candidate has an empty or duplicate test or rule")
		}
		seen[candidate.TestID] = true
		duration := candidate.EstimateSeconds
		if duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
			duration = budget
		}
		weight := 1.0
		if weights != nil {
			if value, ok := weights.Weight(candidate.TestID); ok && value > 0 &&
				!math.IsNaN(value) && !math.IsInf(value, 0) {
				weight = value
			}
		}
		choices = append(choices, choice{candidate: candidate, duration: duration,
			priority: -math.Log1p(-rng.Float64()) / weight})
	}
	sort.SliceStable(choices, func(i, j int) bool {
		return choices[i].priority < choices[j].priority
	})
	for _, choice := range choices {
		if result.EstimatedSeconds+choice.duration <= budget {
			result.Tests = append(result.Tests, choice.candidate)
			result.EstimatedSeconds += choice.duration
		}
	}
	if len(candidates) > 0 && len(result.Tests) == 0 {
		return result, fmt.Errorf("no proven test fits the audit budget; proofs cannot be accepted")
	}
	return result, nil
}
