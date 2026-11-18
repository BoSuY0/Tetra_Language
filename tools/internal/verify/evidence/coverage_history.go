package evidence

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/maps"
)

// HistoricalCoverage is a read-only view of one stored coverage observation.
// It does not expose the conservative reachability map used by proofs.
type HistoricalCoverage struct {
	Run, Test, SourceDigest string
	Observed                *maps.CoverageObservations
}

// CoverageHistory binds each coverage file to its stored passing baseline.
// Unreadable, invalid, and legacy records contribute no observed counts.
func (s *Store) CoverageHistory() ([]HistoricalCoverage, error) {
	dir := filepath.Join(s.dir, "coverage")
	if err := s.outputPath(filepath.Join(dir, "record")); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var records []HistoricalCoverage
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || !isDigest(strings.TrimSuffix(name, ".json")) {
			continue
		}
		var record HistoricalCoverage
		var pass Pass
		if err := s.readPath(filepath.Join(s.dir, "pass", name), &pass); err == nil &&
			validatePass(pass) == nil && pass.Inputs.Complete &&
			filepath.Base(s.filename("pass", pass.RunID, pass.Binding.Test.ID())) == name {
			var reach maps.Reachability
			if err := s.readPath(filepath.Join(dir, name), &reach); err == nil &&
				validCoverageBinding(reach, pass.RunID, pass.Binding.Test.ID(),
					pass.Binding.ImageDigest, reach.SourceDigest) {
				record = HistoricalCoverage{Run: pass.RunID, Test: reach.TestID,
					SourceDigest: reach.SourceDigest, Observed: reach.Observed}
			}
		}
		records = append(records, record)
	}
	return records, nil
}
