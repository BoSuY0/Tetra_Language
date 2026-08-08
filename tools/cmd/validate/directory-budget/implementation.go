package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/tools/internal/repohealth"
)

const (
	baselineSchema = "tetra.directory-budget.v1"
	dateLayout     = "2006-01-02"
)

type scanConfig struct {
	Limit        int
	Roots        []string
	Extensions   map[string]bool
	DocsMarkdown bool
	ExcludeDirs  map[string]bool
	ExcludePaths []string
}

type baselineFile struct {
	Schema     string                       `json:"schema"`
	Limit      int                          `json:"limit"`
	Roots      []string                     `json:"roots"`
	Extensions []string                     `json:"extensions"`
	Allowances map[string]baselineAllowance `json:"allowances"`
}

type baselineAllowance struct {
	Count         int    `json:"count"`
	Owner         string `json:"owner"`
	Reason        string `json:"reason"`
	Added         string `json:"added"`
	ReviewAfter   string `json:"review_after,omitempty"`
	Expires       string `json:"expires,omitempty"`
	ExitCondition string `json:"exit_condition"`
}

type directoryCount struct {
	Path  string
	Count int
	Files []string
}

type violation struct {
	directoryCount
	Allowed int
}

func scanDirectories(cwd string, cfg scanConfig) ([]directoryCount, error) {
	filesByDir := map[string][]string{}
	files, err := repohealth.DiscoverFiles(cwd, repohealth.DiscoverConfig{
		Roots:        cfg.Roots,
		ExcludeDirs:  cfg.ExcludeDirs,
		ExcludePaths: cfg.ExcludePaths,
		IncludeFile: func(path string, rel string) (bool, error) {
			return isActiveFile(path, rel, cfg), nil
		},
	})
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		dir := repohealth.NormalizeRelativePath(filepath.Dir(file.RelPath))
		filesByDir[dir] = append(filesByDir[dir], file.RelPath)
	}

	counts := make([]directoryCount, 0, len(filesByDir))
	for dir, files := range filesByDir {
		sort.Strings(files)
		counts = append(counts, directoryCount{
			Path:  dir,
			Count: len(files),
			Files: files,
		})
	}
	sortDirectoryCounts(counts)
	return counts, nil
}

func isActiveFile(path string, rel string, cfg scanConfig) bool {
	ext := strings.ToLower(filepath.Ext(rel))
	if cfg.Extensions[ext] {
		if ext == ".go" && repohealth.HasOptInBuildTag(path) {
			return false
		}
		return true
	}
	return cfg.DocsMarkdown && ext == ".md" && (rel == "docs" || strings.HasPrefix(rel, "docs/"))
}

func sortDirectoryCounts(counts []directoryCount) {
	sort.Slice(counts, func(i, j int) bool {
		if counts[i].Count != counts[j].Count {
			return counts[i].Count > counts[j].Count
		}
		return counts[i].Path < counts[j].Path
	})
}

func findViolations(limit int, counts []directoryCount, baseline *baselineFile) []violation {
	var violations []violation
	for _, count := range counts {
		allowed := limit
		if baseline != nil {
			if baselineAllowance := baseline.Allowances[count.Path]; baselineAllowance.Count > allowed {
				allowed = baselineAllowance.Count
			}
		}
		if count.Count > allowed {
			violations = append(violations, violation{
				directoryCount: count,
				Allowed:        allowed,
			})
		}
	}
	return violations
}

func buildBaseline(cfg scanConfig, counts []directoryCount) baselineFile {
	allowances := map[string]baselineAllowance{}
	for _, count := range counts {
		if count.Count > cfg.Limit {
			allowances[count.Path] = generatedAllowance(count.Count)
		}
	}
	return baselineFile{
		Schema:     baselineSchema,
		Limit:      cfg.Limit,
		Roots:      append([]string(nil), cfg.Roots...),
		Extensions: activeExtensions(cfg),
		Allowances: allowances,
	}
}

func activeExtensions(cfg scanConfig) []string {
	var extensions []string
	for ext := range cfg.Extensions {
		extensions = append(extensions, ext)
	}
	if cfg.DocsMarkdown {
		extensions = append(extensions, "docs:.md")
	}
	sort.Strings(extensions)
	return extensions
}

func generatedAllowance(count int) baselineAllowance {
	now := time.Now().UTC()
	return baselineAllowance{
		Count:         count,
		Owner:         "repo-health",
		Reason:        "generated-directory-budget-baseline",
		Added:         now.Format(dateLayout),
		ReviewAfter:   now.AddDate(0, 3, 0).Format(dateLayout),
		ExitCondition: "split directory below the configured file limit",
	}
}

func (allowance *baselineAllowance) UnmarshalJSON(raw []byte) error {
	var legacyCount int
	if err := json.Unmarshal(raw, &legacyCount); err == nil {
		*allowance = legacyAllowance(legacyCount)
		return nil
	}
	type structuredAllowance baselineAllowance
	var structured structuredAllowance
	if err := json.Unmarshal(raw, &structured); err != nil {
		return err
	}
	*allowance = baselineAllowance(structured)
	return nil
}

func legacyAllowance(count int) baselineAllowance {
	return baselineAllowance{
		Count:         count,
		Owner:         "legacy",
		Reason:        "legacy-numeric-directory-budget-allowance",
		Added:         "1970-01-01",
		ReviewAfter:   "2999-01-01",
		ExitCondition: "replace numeric allowance with structured metadata",
	}
}

func readBaseline(path string) (baselineFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return baselineFile{}, fmt.Errorf("read baseline: %w", err)
	}
	var baseline baselineFile
	if err := json.Unmarshal(raw, &baseline); err != nil {
		return baselineFile{}, fmt.Errorf("parse baseline: %w", err)
	}
	if baseline.Schema != baselineSchema {
		return baselineFile{}, fmt.Errorf(
			"baseline schema = %q, want %q",
			baseline.Schema,
			baselineSchema,
		)
	}
	if baseline.Allowances == nil {
		baseline.Allowances = map[string]baselineAllowance{}
	}
	for path, allowance := range baseline.Allowances {
		if err := validateAllowance(path, allowance); err != nil {
			return baselineFile{}, fmt.Errorf("baseline allowance %q: %w", path, err)
		}
	}
	return baseline, nil
}

func validateAllowance(path string, allowance baselineAllowance) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("missing path")
	}
	if allowance.Count < 1 {
		return fmt.Errorf("count must be positive")
	}
	if strings.TrimSpace(allowance.Owner) == "" {
		return fmt.Errorf("missing owner")
	}
	if strings.TrimSpace(allowance.Reason) == "" {
		return fmt.Errorf("missing reason")
	}
	if strings.TrimSpace(allowance.Added) == "" {
		return fmt.Errorf("missing added")
	}
	if problem := dateProblem("added", allowance.Added, false); problem != "" {
		return fmt.Errorf("%s", problem)
	}
	if strings.TrimSpace(allowance.ExitCondition) == "" {
		return fmt.Errorf("missing exit_condition")
	}
	dateValue := allowance.Expires
	dateKind := "expires"
	if dateValue == "" {
		dateValue = allowance.ReviewAfter
		dateKind = "review_after"
	}
	if dateValue == "" {
		return fmt.Errorf("missing expires or review_after")
	}
	if problem := dateProblem(dateKind, dateValue, true); problem != "" {
		return fmt.Errorf("%s", problem)
	}
	return nil
}

func dateProblem(kind, value string, rejectPast bool) string {
	date, err := time.Parse(dateLayout, value)
	if err != nil {
		return fmt.Sprintf("invalid %s date %q", kind, value)
	}
	if rejectPast {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		if date.Before(today) {
			return fmt.Sprintf("expired %s date %s", kind, value)
		}
	}
	return ""
}

func writeBaseline(path string, baseline baselineFile) error {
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

func printViolations(w io.Writer, violations []violation, usingBaseline bool) {
	if usingBaseline {
		fmt.Fprintln(w, "directory budget violations above baseline:")
	} else {
		fmt.Fprintln(w, "directory budget violations:")
	}
	for _, violation := range violations {
		fmt.Fprintf(
			w,
			"- %s: %d active files (allowed %d)\n",
			violation.Path,
			violation.Count,
			violation.Allowed,
		)
		for _, file := range violation.Files {
			fmt.Fprintf(w, "  - %s\n", file)
		}
	}
}
