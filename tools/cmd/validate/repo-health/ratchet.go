package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/repohealth"
)

type changedViolation struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Name     string `json:"name,omitempty"`
	Previous int    `json:"previous,omitempty"`
	Current  int    `json:"current"`
	Limit    int    `json:"limit"`
	Metric   string `json:"metric"`
	Reason   string `json:"reason"`
}

func changedContentViolations(
	cwd string,
	opts reportOptions,
	records []fileRecord,
	functions []repohealth.FunctionMetric,
	dirFiles map[string][]string,
) ([]changedViolation, error) {
	changedByPath, err := changedLinesByPath(cwd, opts)
	if err != nil {
		return nil, err
	}
	recordsByPath := indexRecordsByPath(records)

	violations, err := fileChangedViolations(cwd, opts, changedByPath, recordsByPath)
	if err != nil {
		return nil, err
	}
	directoryViolations, err := directoryChangedViolations(
		cwd,
		opts,
		changedByPath,
		recordsByPath,
		dirFiles,
	)
	if err != nil {
		return nil, err
	}
	functionViolations, err := functionChangedViolations(cwd, opts, changedByPath, functions)
	if err != nil {
		return nil, err
	}

	violations = append(violations, directoryViolations...)
	violations = append(violations, functionViolations...)
	sortChangedViolations(violations)
	return violations, nil
}

func changedLinesByPath(
	cwd string,
	opts reportOptions,
) (map[string]map[int]bool, error) {
	changedLines, err := repohealth.ChangedLines(cwd, opts.ChangedFrom, opts.Roots)
	if err != nil {
		return nil, err
	}
	changedByPath := map[string]map[int]bool{}
	for _, changedLine := range changedLines {
		rel := repohealth.NormalizeRelativePath(changedLine.Path)
		if changedByPath[rel] == nil {
			changedByPath[rel] = map[int]bool{}
		}
		changedByPath[rel][changedLine.Line] = true
	}
	return changedByPath, nil
}

func indexRecordsByPath(records []fileRecord) map[string]fileRecord {
	recordsByPath := map[string]fileRecord{}
	for _, record := range records {
		recordsByPath[record.Path] = record
	}
	return recordsByPath
}

func fileChangedViolations(
	cwd string,
	opts reportOptions,
	changedByPath map[string]map[int]bool,
	recordsByPath map[string]fileRecord,
) ([]changedViolation, error) {
	var violations []changedViolation
	for path := range changedByPath {
		record, ok := recordsByPath[path]
		if !ok || !record.Maintained {
			continue
		}
		limit, metric, ok := fileHardCeiling(record.Path)
		if !ok {
			continue
		}
		current := fileCeilingMetric(record.Metrics, metric)
		previous, exists, err := previousFileMetrics(cwd, opts.ChangedFrom, record.Path, opts.LineMax)
		if err != nil {
			return nil, err
		}
		if !exists {
			if current > limit {
				violations = append(violations, changedViolation{
					Path:    record.Path,
					Kind:    "file",
					Current: current,
					Limit:   limit,
					Metric:  metric,
					Reason:  "new file exceeds hard ceiling",
				})
			}
			continue
		}
		previousValue := fileCeilingMetric(previous, metric)
		if current > previousValue && current > limit {
			violations = append(violations, changedViolation{
				Path:     record.Path,
				Kind:     "file",
				Previous: previousValue,
				Current:  current,
				Limit:    limit,
				Metric:   metric,
				Reason:   "file size watermark increased above hard ceiling",
			})
		}
	}
	return violations, nil
}

func directoryChangedViolations(
	cwd string,
	opts reportOptions,
	changedByPath map[string]map[int]bool,
	recordsByPath map[string]fileRecord,
	dirFiles map[string][]string,
) ([]changedViolation, error) {
	previousDirCounts, err := previousDirectoryCounts(cwd, opts.ChangedFrom, opts.Roots)
	if err != nil {
		return nil, err
	}
	var violations []changedViolation
	changedDirs := map[string]bool{}
	for path := range changedByPath {
		if record, ok := recordsByPath[path]; ok && record.Maintained {
			changedDirs[repohealth.NormalizeRelativePath(filepath.Dir(path))] = true
		}
	}
	for dir := range changedDirs {
		current := len(dirFiles[dir])
		previous := previousDirCounts[dir]
		if current > previous && current > opts.DirectoryLimit {
			violations = append(violations, changedViolation{
				Path:     dir,
				Kind:     "directory",
				Previous: previous,
				Current:  current,
				Limit:    opts.DirectoryLimit,
				Metric:   "maintained_files",
				Reason:   "directory file count increased above limit",
			})
		}
	}
	return violations, nil
}

func functionChangedViolations(
	cwd string,
	opts reportOptions,
	changedByPath map[string]map[int]bool,
	functions []repohealth.FunctionMetric,
) ([]changedViolation, error) {
	var violations []changedViolation
	for _, fn := range functions {
		changedLinesForFile := changedByPath[fn.Path]
		if len(changedLinesForFile) == 0 || !functionHasChangedLine(fn, changedLinesForFile) {
			continue
		}
		limit := 100
		if fn.IsTest {
			limit = 150
		}
		previousFunctions, exists, err := previousGoFunctions(cwd, opts.ChangedFrom, fn.Path)
		if err != nil {
			return nil, err
		}
		previous, existed := previousFunctions[fn.Name]
		switch {
		case (!exists || !existed) && fn.Span > limit:
			violations = append(violations, changedViolation{
				Path:    fn.Path,
				Kind:    "function",
				Name:    fn.Name,
				Current: fn.Span,
				Limit:   limit,
				Metric:  "span",
				Reason:  "function exceeds hard ceiling",
			})
		case existed && fn.Span > previous.Span && fn.Span > limit:
			violations = append(violations, changedViolation{
				Path:     fn.Path,
				Kind:     "function",
				Name:     fn.Name,
				Previous: previous.Span,
				Current:  fn.Span,
				Limit:    limit,
				Metric:   "span",
				Reason:   "function span watermark increased above hard ceiling",
			})
		}
	}
	return violations, nil
}

func previousDirectoryCounts(
	cwd string,
	fromRef string,
	roots []string,
) (map[string]int, error) {
	args := []string{"-C", cwd, "ls-tree", "-r", "--name-only", fromRef, "--"}
	args = append(args, roots...)
	raw, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", fromRef, err)
	}
	counts := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		rel := repohealth.NormalizeRelativePath(line)
		if repohealth.ClassifyPath(rel).Maintained {
			dir := repohealth.NormalizeRelativePath(filepath.Dir(rel))
			counts[dir]++
		}
	}
	return counts, nil
}

func previousGoFunctions(
	cwd string,
	fromRef string,
	relPath string,
) (map[string]repohealth.FunctionMetric, bool, error) {
	if !strings.EqualFold(filepath.Ext(relPath), ".go") {
		return map[string]repohealth.FunctionMetric{}, false, nil
	}
	spec := fromRef + ":" + relPath
	existsCmd := exec.Command("git", "-C", cwd, "cat-file", "-e", spec)
	if err := existsCmd.Run(); err != nil {
		return map[string]repohealth.FunctionMetric{}, false, nil
	}
	raw, err := exec.Command("git", "-C", cwd, "show", spec).Output()
	if err != nil {
		return nil, false, fmt.Errorf("git show %s: %w", spec, err)
	}
	functions, err := repohealth.GoFunctionsFromSource(raw, relPath)
	if err != nil {
		return nil, true, err
	}
	byName := map[string]repohealth.FunctionMetric{}
	for _, fn := range functions {
		byName[fn.Name] = fn
	}
	return byName, true, nil
}

func previousFileMetrics(
	cwd string,
	fromRef string,
	relPath string,
	lineMax int,
) (repohealth.FileMetrics, bool, error) {
	spec := fromRef + ":" + relPath
	existsCmd := exec.Command("git", "-C", cwd, "cat-file", "-e", spec)
	if err := existsCmd.Run(); err != nil {
		return repohealth.FileMetrics{}, false, nil
	}
	raw, err := exec.Command("git", "-C", cwd, "show", spec).Output()
	if err != nil {
		return repohealth.FileMetrics{}, false, fmt.Errorf("git show %s: %w", spec, err)
	}
	if repohealth.IsTextLikePath(relPath) {
		return repohealth.MeasureText(raw, lineMax), true, nil
	}
	return repohealth.FileMetrics{Bytes: int64(len(raw))}, true, nil
}

func fileHardCeiling(path string) (int, string, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	base := filepath.Base(path)
	switch ext {
	case ".go":
		if strings.HasSuffix(base, "_test.go") {
			return 800, "loc", true
		}
		return 700, "loc", true
	case ".sh", ".ps1":
		return 400, "physical_lines", true
	case ".tetra", ".t4":
		return 600, "physical_lines", true
	case ".md":
		return 800, "physical_lines", true
	case ".yml", ".yaml", ".json", ".toml":
		return 500, "physical_lines", true
	default:
		return 0, "", false
	}
}

func fileCeilingMetric(metrics repohealth.FileMetrics, metric string) int {
	if metric == "loc" {
		return metrics.ApproxSourceLOC
	}
	return metrics.PhysicalLines
}

func functionHasChangedLine(fn repohealth.FunctionMetric, changedLines map[int]bool) bool {
	for line := range changedLines {
		if line >= fn.StartLine && line <= fn.EndLine {
			return true
		}
	}
	return false
}

func sortChangedViolations(violations []changedViolation) {
	sort.Slice(violations, func(i, j int) bool {
		if violations[i].Path != violations[j].Path {
			return violations[i].Path < violations[j].Path
		}
		if violations[i].Kind != violations[j].Kind {
			return violations[i].Kind < violations[j].Kind
		}
		return violations[i].Name < violations[j].Name
	})
}

func gitHead(cwd string) string {
	cmd := exec.Command("git", "-C", cwd, "rev-parse", "HEAD")
	raw, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(raw))
}
