package explain

import (
	"slices"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/maps"
)

func TestCoverageExplanationStates(t *testing.T) {
	const (
		file = "compiler/p.go"
		hit  = "./compiler/TestHit"
		miss = "./compiler/TestMiss"
	)
	source := maps.Sources{Digest: "current", Files: map[string]maps.SourceFile{
		file: {Functions: []maps.Function{{ID: file + ":0", Name: "Type.Run"},
			{ID: file + ":1", Name: "Other"}}},
		"compiler/q.go": {Functions: []maps.Function{{ID: "compiler/q.go:0", Name: "Other"}}},
	}}
	positive := CoverageRecord{Run: "new", Test: hit, SourceDigest: source.Digest,
		Observed: &maps.CoverageObservations{Files: map[string]bool{file: true},
			Functions: map[string]bool{file + ":0": true, file + ":1": false}}}
	legacy := CoverageRecord{Run: "legacy", Test: miss, SourceDigest: source.Digest}
	stale := positive
	stale.Run, stale.SourceDigest = "stale", "old"
	for _, tc := range []struct {
		name, subject, state string
		records              []CoverageRecord
		known, hits          int
	}{
		{"file", file, "known", []CoverageRecord{positive}, 1, 1},
		{"function", "Type.Run", "known", []CoverageRecord{positive}, 1, 1},
		{"file-qualified method", file + ":Run", "known", []CoverageRecord{positive}, 1, 1},
		{"empty", file + ":Other", "known", []CoverageRecord{positive}, 1, 0},
		{"partial", file, "partial", []CoverageRecord{stale, legacy, positive}, 1, 1},
		{"no records", file, "unknown", nil, 0, 0},
		{"legacy", file, "unknown", []CoverageRecord{legacy}, 0, 0},
		{"stale without named functions", "Type.Run", "unknown", []CoverageRecord{stale}, 0, 0},
		{"ambiguous", "Other", "unknown", []CoverageRecord{positive}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExplainCoverage(tc.subject, source, tc.records, nil,
				map[string]time.Duration{hit: 2 * time.Second})
			if err != nil || got.Coverage.State != tc.state || got.Coverage.Records != len(tc.records) ||
				got.Coverage.KnownRecords != tc.known || got.MapKnown != (tc.state == "known") ||
				len(got.Tests) != tc.hits {
				t.Fatalf("explanation=%+v coverage=%+v error=%v", got, got.Coverage, err)
			}
			if tc.hits == 1 {
				test := got.Tests[0]
				if test.ID != hit || !test.Mapped || !test.CostKnown || test.Seconds != 2 ||
					!slices.Equal(test.CoverageRuns, []string{"new"}) {
					t.Fatalf("test=%+v", test)
				}
			}
		})
	}
	got, err := ExplainCoverage("p.go", source, []CoverageRecord{positive},
		[]Miss{{Test: hit, ChangedFiles: []string{file}}}, nil)
	if err != nil || got.Subject != "p.go" || len(got.Tests) != 1 || got.Tests[0].MissRecords != 1 {
		t.Fatalf("file lookup lost miss history: %+v, %v", got, err)
	}
}
