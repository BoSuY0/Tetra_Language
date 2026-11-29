package main

import (
	"path/filepath"
	"strings"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/explain"
	"tetra_language/tools/internal/verify/maps"
)

func explainRecordedCoverage(root, subject string, misses []explain.Miss,
	costs map[string]time.Duration) (explain.Explanation, error) {
	store, err := evidence.NewStore(root)
	if err != nil {
		return explain.Explanation{}, err
	}
	history, err := store.CoverageHistory()
	if err != nil {
		return explain.Explanation{}, err
	}
	records, err := readCoverageObservations(root)
	if err != nil {
		return explain.Explanation{}, err
	}
	for _, record := range history {
		records = append(records, explain.CoverageRecord{Run: record.Run, Test: record.Test,
			SourceDigest: record.SourceDigest, Observed: record.Observed})
	}
	var sources maps.Sources
	if len(records) > 0 {
		// Keep misses and proof decisions available if the source tree is broken.
		sources, _ = maps.SourceTree(root, "compiler")
	}
	query := subject
	if filepath.IsAbs(query) {
		if rel, err := filepath.Rel(root, query); err == nil && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			query = rel
		}
	} else if strings.HasPrefix(query, "./") {
		query = filepath.Clean(query)
	}
	result, err := explain.ExplainCoverage(filepath.ToSlash(query), sources, records, misses, costs)
	result.Subject = subject
	return result, err
}
