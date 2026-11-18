package explain

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tetra_language/tools/internal/verify/maps"
)

// CoverageRecord is reporting-only history. A record without observations
// contributes no positive or negative answer.
type CoverageRecord struct {
	Run          string                     `json:"run"`
	Test         string                     `json:"test"`
	SourceDigest string                     `json:"source_digest"`
	Observed     *maps.CoverageObservations `json:"observed,omitempty"`
}

// CoverageReport describes only the records consulted, not all possible tests.
type CoverageReport struct {
	State        string `json:"state"`
	Records      int    `json:"records"`
	KnownRecords int    `json:"known_records"`
	Reason       string `json:"reason,omitempty"`
}

// ExplainCoverage uses only recorded positive counts to mark tests as mapped.
// Missing instrumentation, legacy proof maps, and stale sources stay unknown.
func ExplainCoverage(subject string, sources maps.Sources, records []CoverageRecord,
	misses []Miss, costs map[string]time.Duration) (Explanation, error) {
	report := CoverageReport{State: "unknown", Records: len(records)}
	result := Explanation{Subject: subject, Tests: []Test{}, Coverage: &report}
	if subject == "" {
		return result, errors.New("empty file or function")
	}
	byID := make(map[string]*Test)
	switch {
	case len(records) == 0:
		report.Reason = "no recorded coverage"
	case sources.Digest == "" || len(sources.Files) == 0:
		report.Reason = "current compiler source inventory is unavailable"
	default:
		query, reason := resolveSubject(sources, subject)
		report.Reason = reason
		if reason == "" {
			if query.file {
				result.Subject = query.key
			}
			for _, record := range records {
				if record.SourceDigest == "" || record.Observed == nil ||
					record.Run == "" || !maps.CanonicalTestID(record.Test) {
					continue
				}
				if record.SourceDigest != sources.Digest {
					if query.historicalHit(record.Observed) {
						test := coverageTest(byID, record.Test)
						test.HistoricalCoverageRuns = append(test.HistoricalCoverageRuns, record.Run)
					}
					continue
				}
				observed := record.Observed.Functions
				if query.file {
					observed = record.Observed.Files
				}
				hit, known := observed[query.key]
				if known {
					report.KnownRecords++
				}
				if hit {
					test := coverageTest(byID, record.Test)
					test.Mapped = true
					test.CoverageRuns = append(test.CoverageRuns, record.Run)
				}
			}
			switch {
			case report.KnownRecords == 0:
				report.Reason = "no usable observation for this subject and source inventory"
			case report.KnownRecords < report.Records:
				report.State = "partial"
				report.Reason = "some records cannot answer for this subject and source inventory"
			default:
				report.State = "known"
				result.MapKnown = true
			}
		}
	}
	for _, test := range byID {
		slices.Sort(test.CoverageRuns)
		test.CoverageRuns = slices.Compact(test.CoverageRuns)
		slices.Sort(test.HistoricalCoverageRuns)
		test.HistoricalCoverageRuns = slices.Compact(test.HistoricalCoverageRuns)
	}
	result = addHistory(result, byID, misses, costs)
	result.Subject = subject
	return result, nil
}

func coverageTest(byID map[string]*Test, id string) *Test {
	if byID[id] == nil {
		byID[id] = &Test{ID: id}
	}
	return byID[id]
}

type coverageSubject struct {
	key, stableName string
	file            bool
}

func (q coverageSubject) historicalHit(observed *maps.CoverageObservations) bool {
	if q.file {
		return observed.Files[q.key]
	}
	return q.stableName != "" && observed.NamedFunctions[q.stableName]
}

func resolveSubject(sources maps.Sources, subject string) (coverageSubject, string) {
	var result coverageSubject
	if _, ok := sources.Files[subject]; ok {
		return coverageSubject{key: subject, file: true}, ""
	}
	path, qualifier, qualified := strings.Cut(subject, ".go:")
	if qualified {
		path += ".go"
	} else if strings.HasSuffix(subject, ".go") {
		for candidate := range sources.Files {
			if filepath.Base(candidate) != subject {
				continue
			}
			if result.key != "" {
				return coverageSubject{}, "file name is ambiguous; use a repository-relative path"
			}
			result = coverageSubject{key: candidate, file: true}
		}
		if result.key != "" {
			return result, ""
		}
		return coverageSubject{}, "file is outside the compiler source inventory"
	}
	for candidate, source := range sources.Files {
		if qualified && candidate != path && filepath.Base(candidate) != path {
			continue
		}
		for _, fn := range source.Functions {
			name := subject
			if qualified {
				name = qualifier
			}
			if fn.ID != subject && !nameMatches(fn.Name, name) {
				continue
			}
			if result.key != "" {
				return coverageSubject{}, "function name is ambiguous; qualify it with its file or receiver"
			}
			result.key = fn.ID
			if fn.ID != subject {
				result.stableName = candidate + ":" + fn.Name
			}
		}
	}
	if result.key != "" {
		return result, ""
	}
	return coverageSubject{}, "function is outside the compiler source inventory"
}

func nameMatches(name, subject string) bool {
	return name != "" && (name == subject || strings.HasSuffix(name, "."+subject))
}
