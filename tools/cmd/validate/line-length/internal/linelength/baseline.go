package linelength

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"tetra_language/internal/strictjson"

	"tetra_language/tools/internal/repohealth"
)

const (
	BaselineSchema        = "tetra.line-length-baseline.v1"
	compactBaselineSchema = "tetra.repo-health-baseline.v2"
	baselinePolicyVersion = "2026-06-19"
)

type BaselineFile struct {
	Schema        string                `json:"schema"`
	Max           int                   `json:"max,omitempty"`
	Allowances    []BaselineAllowance   `json:"allowances,omitempty"`
	PolicyVersion string                `json:"policy_version,omitempty"`
	BaseSHA       string                `json:"base_sha,omitempty"`
	Rules         *compactBaselineRules `json:"rules,omitempty"`
}

type BaselineAllowance struct {
	Path     string `json:"path"`
	LineHash string `json:"line_hash"`
	Length   int    `json:"length"`
	Reason   string `json:"reason"`
}

type compactBaselineRules struct {
	LineLength compactLineLengthBaseline `json:"line_length"`
}

type compactLineLengthBaseline struct {
	Max     int                    `json:"max,omitempty"`
	Entries []compactBaselineEntry `json:"entries"`
}

type compactBaselineEntry struct {
	Class              string   `json:"class"`
	ContentFingerprint string   `json:"content_fingerprint"`
	Occurrences        int      `json:"occurrences"`
	PathHints          []string `json:"path_hints,omitempty"`
}

type baselineFingerprintChange struct {
	Fingerprint    string
	PreviousCount  int
	CandidateCount int
	PreviousPaths  []string
	CandidatePaths []string
}

type baselineUpdateDelta struct {
	PreviousAllowances  int
	CandidateAllowances int
	Added               []baselineFingerprintChange
	Removed             []baselineFingerprintChange
	Moved               []baselineFingerprintChange
}

type baselineFingerprintSummary struct {
	occurrences int
	paths       map[string]bool
}

func violationsAboveBaseline(
	violations []lineViolation,
	baseline *BaselineFile,
) []lineViolation {
	if baseline == nil {
		return violations
	}
	if baseline.Schema == compactBaselineSchema {
		return violationsAboveCompactBaseline(violations, baseline)
	}
	allowed := map[string]bool{}
	for _, allowance := range baseline.Allowances {
		allowed[baselineKey(allowance.Path, allowance.LineHash)] = true
	}
	var out []lineViolation
	for _, violation := range violations {
		if !allowed[baselineKey(violation.Path, violation.LineHash)] {
			out = append(out, violation)
		}
	}
	return out
}

func violationsAboveCompactBaseline(
	violations []lineViolation,
	baseline *BaselineFile,
) []lineViolation {
	allowed := compactBaselineCounts(baseline)
	var out []lineViolation
	for _, violation := range violations {
		if allowed[violation.LineHash] > 0 {
			allowed[violation.LineHash]--
			continue
		}
		out = append(out, violation)
	}
	return out
}

func buildBaseline(
	cfg lineConfig,
	violations []lineViolation,
	schemaVersion string,
) BaselineFile {
	if schemaVersion == "v2" {
		return buildCompactBaseline(cfg, violations)
	}
	allowances := make([]BaselineAllowance, 0, len(violations))
	for _, violation := range violations {
		allowances = append(allowances, BaselineAllowance{
			Path:     violation.Path,
			LineHash: violation.LineHash,
			Length:   violation.Length,
			Reason:   "existing debt",
		})
	}
	sort.Slice(allowances, func(i, j int) bool {
		if allowances[i].Path != allowances[j].Path {
			return allowances[i].Path < allowances[j].Path
		}
		return allowances[i].LineHash < allowances[j].LineHash
	})
	return BaselineFile{
		Schema:     BaselineSchema,
		Max:        cfg.Max,
		Allowances: allowances,
	}
}

type compactBaselineAccumulator struct {
	classes     map[string]bool
	occurrences int
	pathHints   map[string]bool
}

type compactBaselineItem struct {
	path        string
	fingerprint string
}

func buildCompactBaseline(cfg lineConfig, violations []lineViolation) BaselineFile {
	items := make([]compactBaselineItem, 0, len(violations))
	for _, violation := range violations {
		items = append(items, compactBaselineItem{
			path:        violation.Path,
			fingerprint: violation.LineHash,
		})
	}
	return buildCompactBaselineFromItems(cfg.Max, items)
}

func buildCompactBaselineFromAllowances(
	max int,
	allowances []BaselineAllowance,
) (BaselineFile, error) {
	items := make([]compactBaselineItem, 0, len(allowances))
	for i, allowance := range allowances {
		if allowance.LineHash == "" {
			return BaselineFile{}, fmt.Errorf("legacy baseline allowance %d missing line_hash", i)
		}
		items = append(items, compactBaselineItem{
			path:        allowance.Path,
			fingerprint: allowance.LineHash,
		})
	}
	return buildCompactBaselineFromItems(max, items), nil
}

func buildCompactBaselineFromItems(max int, items []compactBaselineItem) BaselineFile {
	byFingerprint := map[string]*compactBaselineAccumulator{}
	for _, item := range items {
		accumulator := byFingerprint[item.fingerprint]
		if accumulator == nil {
			accumulator = &compactBaselineAccumulator{
				classes:   map[string]bool{},
				pathHints: map[string]bool{},
			}
			byFingerprint[item.fingerprint] = accumulator
		}
		accumulator.classes[string(repohealth.ClassifyPath(item.path).Class)] = true
		accumulator.occurrences++
		if item.path != "" {
			accumulator.pathHints[item.path] = true
		}
	}

	fingerprints := make([]string, 0, len(byFingerprint))
	for fingerprint := range byFingerprint {
		fingerprints = append(fingerprints, fingerprint)
	}
	sort.Strings(fingerprints)

	entries := make([]compactBaselineEntry, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		accumulator := byFingerprint[fingerprint]
		var pathHints []string
		if accumulator.occurrences > 1 {
			pathHints = sortedMapKeys(accumulator.pathHints)
		}
		entries = append(entries, compactBaselineEntry{
			Class:              compactClass(accumulator.classes),
			ContentFingerprint: fingerprint,
			Occurrences:        accumulator.occurrences,
			PathHints:          pathHints,
		})
	}

	return BaselineFile{
		Schema:        compactBaselineSchema,
		PolicyVersion: baselinePolicyVersion,
		Rules: &compactBaselineRules{
			LineLength: compactLineLengthBaseline{
				Max:     max,
				Entries: entries,
			},
		},
	}
}

func convertLegacyBaseline(path string) (BaselineFile, error) {
	legacy, err := readBaseline(path)
	if err != nil {
		return BaselineFile{}, err
	}
	if legacy.Schema != BaselineSchema {
		return BaselineFile{}, fmt.Errorf(
			"convert baseline schema = %q, want %q",
			legacy.Schema,
			BaselineSchema,
		)
	}
	return buildCompactBaselineFromAllowances(legacy.Max, legacy.Allowances)
}

func readBaseline(path string) (BaselineFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return BaselineFile{}, fmt.Errorf("read baseline: %w", err)
	}
	var baseline BaselineFile
	if err := strictjson.Decode(raw, &baseline, strictjson.DefaultLimits()); err != nil {
		return BaselineFile{}, fmt.Errorf("parse baseline: %w", err)
	}
	switch baseline.Schema {
	case BaselineSchema:
		if baseline.Allowances == nil {
			baseline.Allowances = []BaselineAllowance{}
		}
	case compactBaselineSchema:
		if baseline.Rules == nil {
			baseline.Rules = &compactBaselineRules{}
		}
		if baseline.Rules.LineLength.Entries == nil {
			baseline.Rules.LineLength.Entries = []compactBaselineEntry{}
		}
		if err := validateCompactBaseline(baseline); err != nil {
			return BaselineFile{}, err
		}
	default:
		return BaselineFile{}, fmt.Errorf(
			"baseline schema = %q, want %q or %q",
			baseline.Schema,
			BaselineSchema,
			compactBaselineSchema,
		)
	}
	return baseline, nil
}

func validateCompactBaseline(baseline BaselineFile) error {
	for i, entry := range baseline.Rules.LineLength.Entries {
		if entry.ContentFingerprint == "" {
			return fmt.Errorf("compact baseline entry %d missing content_fingerprint", i)
		}
		if entry.Occurrences < 1 {
			return fmt.Errorf("compact baseline entry %d has occurrences %d", i, entry.Occurrences)
		}
	}
	return nil
}

func writeBaseline(path string, baseline BaselineFile) error {
	raw, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func baselineKey(path, hash string) string {
	return path + "\x00" + hash
}

func baselineAllowanceCount(baseline *BaselineFile) int {
	if baseline == nil {
		return 0
	}
	if baseline.Schema == compactBaselineSchema {
		total := 0
		for _, count := range compactBaselineCounts(baseline) {
			total += count
		}
		return total
	}
	return len(baseline.Allowances)
}

func compactBaselineCounts(baseline *BaselineFile) map[string]int {
	counts := map[string]int{}
	if baseline == nil || baseline.Rules == nil {
		return counts
	}
	for _, entry := range baseline.Rules.LineLength.Entries {
		counts[entry.ContentFingerprint] += entry.Occurrences
	}
	return counts
}

func compareBaselineUpdate(previous, candidate *BaselineFile) baselineUpdateDelta {
	previousSummary := summarizeBaseline(previous)
	candidateSummary := summarizeBaseline(candidate)
	keys := map[string]bool{}
	for fingerprint := range previousSummary {
		keys[fingerprint] = true
	}
	for fingerprint := range candidateSummary {
		keys[fingerprint] = true
	}
	fingerprints := sortedMapKeys(keys)

	delta := baselineUpdateDelta{
		PreviousAllowances:  baselineAllowanceCount(previous),
		CandidateAllowances: baselineAllowanceCount(candidate),
	}
	for _, fingerprint := range fingerprints {
		previousEntry := previousSummary[fingerprint]
		candidateEntry := candidateSummary[fingerprint]
		change := baselineFingerprintChange{
			Fingerprint:    fingerprint,
			PreviousCount:  previousEntry.occurrences,
			CandidateCount: candidateEntry.occurrences,
			PreviousPaths:  sortedMapKeys(previousEntry.paths),
			CandidatePaths: sortedMapKeys(candidateEntry.paths),
		}
		switch {
		case candidateEntry.occurrences > previousEntry.occurrences:
			delta.Added = append(delta.Added, change)
		case candidateEntry.occurrences < previousEntry.occurrences:
			delta.Removed = append(delta.Removed, change)
		case candidateEntry.occurrences > 0 &&
			len(change.PreviousPaths) > 0 &&
			len(change.CandidatePaths) > 0 &&
			!sameStrings(change.PreviousPaths, change.CandidatePaths):
			delta.Moved = append(delta.Moved, change)
		}
	}
	return delta
}

func summarizeBaseline(baseline *BaselineFile) map[string]baselineFingerprintSummary {
	summary := map[string]baselineFingerprintSummary{}
	if baseline == nil {
		return summary
	}
	add := func(fingerprint, path string, occurrences int) {
		if fingerprint == "" || occurrences < 0 {
			return
		}
		entry := summary[fingerprint]
		if entry.paths == nil {
			entry.paths = map[string]bool{}
		}
		entry.occurrences += occurrences
		if path != "" {
			entry.paths[path] = true
		}
		summary[fingerprint] = entry
	}
	if baseline.Schema == compactBaselineSchema {
		if baseline.Rules == nil {
			return summary
		}
		for _, entry := range baseline.Rules.LineLength.Entries {
			if len(entry.PathHints) == 0 {
				add(entry.ContentFingerprint, "", entry.Occurrences)
				continue
			}
			for _, path := range entry.PathHints {
				add(entry.ContentFingerprint, path, 0)
			}
			add(entry.ContentFingerprint, "", entry.Occurrences)
		}
		return summary
	}
	for _, allowance := range baseline.Allowances {
		add(allowance.LineHash, allowance.Path, 1)
	}
	return summary
}

func compactClass(classes map[string]bool) string {
	keys := sortedMapKeys(classes)
	if len(keys) == 1 {
		return keys[0]
	}
	return "mixed"
}

func sortedMapKeys(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for value := range values {
		keys = append(keys, value)
	}
	sort.Strings(keys)
	return keys
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
