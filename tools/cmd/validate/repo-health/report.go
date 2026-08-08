package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/repohealth"
)

type fileRecord struct {
	Path           string                    `json:"path"`
	Class          repohealth.FileClass      `json:"class"`
	ClassReason    string                    `json:"class_reason"`
	Maintained     bool                      `json:"maintained"`
	Metrics        repohealth.FileMetrics    `json:"metrics"`
	Classification repohealth.Classification `json:"-"`
}

type classSummary struct {
	Files           int   `json:"files"`
	MaintainedFiles int   `json:"maintained_files"`
	Bytes           int64 `json:"bytes"`
	PhysicalLines   int   `json:"physical_lines"`
	OverLimitLines  int   `json:"over_limit_lines"`
}

type directorySummary struct {
	Path                string   `json:"path"`
	MaintainedFileCount int      `json:"maintained_file_count"`
	OverLimitBy         int      `json:"over_limit_by"`
	Files               []string `json:"files,omitempty"`
}

type repoHealthReport struct {
	Schema        string                      `json:"schema"`
	PolicyVersion string                      `json:"policy_version"`
	GitHead       string                      `json:"git_head"`
	OK            bool                        `json:"ok"`
	LineMax       int                         `json:"line_max"`
	Summary       map[string]int              `json:"summary"`
	Classes       map[string]classSummary     `json:"classes"`
	Top           map[string][]fileRecord     `json:"top"`
	TopFunctions  []repohealth.FunctionMetric `json:"top_functions"`
	Directories   []directorySummary          `json:"directories"`
	Unknown       []fileRecord                `json:"unknown"`
	Changed       []changedViolation          `json:"changed_violations,omitempty"`
}

type testCountsReport struct {
	Schema          string `json:"schema"`
	GitHead         string `json:"git_head"`
	GoFunctions     int    `json:"go_functions"`
	GoTestFunctions int    `json:"go_test_functions"`
	Mode            string `json:"mode"`
}

type repoHealthScan struct {
	Records   []fileRecord
	Functions []repohealth.FunctionMetric
	Classes   map[string]classSummary
	DirFiles  map[string][]string
	Unknown   []fileRecord
}

type repoHealthSummary struct {
	MaintainedFiles int
	OverLimitLines  int
	ManualIgnores   int
	GoTestFunctions int
}

func buildRepoHealthReport(cwd string, opts reportOptions) (repoHealthReport, error) {
	scan, err := scanRepoHealthFiles(cwd, opts)
	if err != nil {
		return repoHealthReport{}, err
	}
	directories := directorySummaries(scan.DirFiles, opts.DirectoryLimit)
	summary := summarizeRepoHealth(scan.Records, scan.Functions)

	var changedViolations []changedViolation
	if opts.ChangedFrom != "" {
		changedViolations, err = changedContentViolations(
			cwd,
			opts,
			scan.Records,
			scan.Functions,
			scan.DirFiles,
		)
		if err != nil {
			return repoHealthReport{}, err
		}
	}

	ok := true
	if opts.Strict && len(scan.Unknown) > 0 {
		ok = false
	}
	if len(changedViolations) > 0 {
		ok = false
	}

	return repoHealthReport{
		Schema:        reportSchema,
		PolicyVersion: policyVersion,
		GitHead:       gitHead(cwd),
		OK:            ok,
		LineMax:       opts.LineMax,
		Summary: map[string]int{
			"files_scanned":       len(scan.Records),
			"maintained_files":    summary.MaintainedFiles,
			"unknown_files":       len(scan.Unknown),
			"over_limit_lines":    summary.OverLimitLines,
			"manual_line_ignores": summary.ManualIgnores,
			"directory_overages":  countDirectoryOverages(directories),
			"go_functions":        len(scan.Functions),
			"go_test_functions":   summary.GoTestFunctions,
		},
		Classes:      scan.Classes,
		Top:          topRecords(scan.Records),
		TopFunctions: limitFunctions(scan.Functions, 50),
		Directories:  directories,
		Unknown:      scan.Unknown,
		Changed:      changedViolations,
	}, nil
}

func scanRepoHealthFiles(cwd string, opts reportOptions) (repoHealthScan, error) {
	files, err := repohealth.DiscoverFiles(cwd, repohealth.DiscoverConfig{
		Roots:       opts.Roots,
		ExcludeDirs: repohealth.StringSet(defaultExcludeDirs),
	})
	if err != nil {
		return repoHealthScan{}, err
	}

	var records []fileRecord
	var functions []repohealth.FunctionMetric
	classes := map[string]classSummary{}
	dirFiles := map[string][]string{}
	var unknown []fileRecord
	for _, file := range files {
		classification := repohealth.ClassifyPath(file.RelPath)
		metrics, err := metricsForFile(file.AbsPath, file.RelPath, opts.LineMax)
		if err != nil {
			return repoHealthScan{}, err
		}
		record := fileRecord{
			Path:           file.RelPath,
			Class:          classification.Class,
			ClassReason:    classification.Reason,
			Maintained:     classification.Maintained,
			Metrics:        metrics,
			Classification: classification,
		}
		records = append(records, record)
		if strings.EqualFold(filepath.Ext(file.RelPath), ".go") {
			fileFunctions, err := repohealth.GoFunctions(file.AbsPath, file.RelPath)
			if err != nil {
				return repoHealthScan{}, err
			}
			functions = append(functions, fileFunctions...)
		}
		classKey := string(record.Class)
		summary := classes[classKey]
		summary.Files++
		summary.Bytes += record.Metrics.Bytes
		summary.PhysicalLines += record.Metrics.PhysicalLines
		summary.OverLimitLines += record.Metrics.OverLimitLines
		if record.Maintained {
			summary.MaintainedFiles++
			dir := repohealth.NormalizeRelativePath(filepath.Dir(record.Path))
			dirFiles[dir] = append(dirFiles[dir], record.Path)
		}
		classes[classKey] = summary
		if record.Class == repohealth.ClassUnknown {
			unknown = append(unknown, record)
		}
	}
	sortRecords(records)
	sortRecords(unknown)
	sortFunctions(functions)

	return repoHealthScan{
		Records:   records,
		Functions: functions,
		Classes:   classes,
		DirFiles:  dirFiles,
		Unknown:   unknown,
	}, nil
}

func summarizeRepoHealth(
	records []fileRecord,
	functions []repohealth.FunctionMetric,
) repoHealthSummary {
	summary := repoHealthSummary{}
	for _, record := range records {
		if !record.Maintained {
			continue
		}
		summary.MaintainedFiles++
		summary.OverLimitLines += record.Metrics.OverLimitLines
		summary.ManualIgnores += record.Metrics.ManualIgnores
	}
	for _, fn := range functions {
		if fn.IsTest {
			summary.GoTestFunctions++
		}
	}
	return summary
}

func metricsForFile(absPath string, relPath string, lineMax int) (repohealth.FileMetrics, error) {
	if repohealth.IsTextLikePath(relPath) {
		return repohealth.MeasureTextFile(absPath, lineMax)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return repohealth.FileMetrics{}, err
	}
	return repohealth.FileMetrics{Bytes: info.Size()}, nil
}

func directorySummaries(
	filesByDir map[string][]string,
	limit int,
) []directorySummary {
	var out []directorySummary
	for dir, files := range filesByDir {
		sort.Strings(files)
		out = append(out, directorySummary{
			Path:                dir,
			MaintainedFileCount: len(files),
			OverLimitBy:         maxInt(0, len(files)-limit),
			Files:               files,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MaintainedFileCount != out[j].MaintainedFileCount {
			return out[i].MaintainedFileCount > out[j].MaintainedFileCount
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func topRecords(records []fileRecord) map[string][]fileRecord {
	maintained := filterRecords(records, func(record fileRecord) bool {
		return record.Maintained
	})
	largest := append([]fileRecord(nil), maintained...)
	sort.Slice(largest, func(i, j int) bool {
		if largest[i].Metrics.PhysicalLines != largest[j].Metrics.PhysicalLines {
			return largest[i].Metrics.PhysicalLines > largest[j].Metrics.PhysicalLines
		}
		return largest[i].Path < largest[j].Path
	})

	lineOffenders := filterRecords(maintained, func(record fileRecord) bool {
		return record.Metrics.OverLimitLines > 0
	})
	sort.Slice(lineOffenders, func(i, j int) bool {
		if lineOffenders[i].Metrics.OverLimitLines != lineOffenders[j].Metrics.OverLimitLines {
			return lineOffenders[i].Metrics.OverLimitLines > lineOffenders[j].Metrics.OverLimitLines
		}
		return lineOffenders[i].Path < lineOffenders[j].Path
	})
	return map[string][]fileRecord{
		"largest_maintained_files": limitRecords(largest, 50),
		"line_length_offenders":    limitRecords(lineOffenders, 50),
	}
}

func buildTestCountsReport(report repoHealthReport) testCountsReport {
	return testCountsReport{
		Schema:          "tetra.repo-health.test-counts.v1",
		GitHead:         report.GitHead,
		GoFunctions:     report.Summary["go_functions"],
		GoTestFunctions: report.Summary["go_test_functions"],
		Mode:            "go_ast_function_scan",
	}
}

func sortRecords(records []fileRecord) {
	sort.Slice(records, func(i, j int) bool {
		return records[i].Path < records[j].Path
	})
}

func sortFunctions(functions []repohealth.FunctionMetric) {
	sort.Slice(functions, func(i, j int) bool {
		if functions[i].Span != functions[j].Span {
			return functions[i].Span > functions[j].Span
		}
		if functions[i].Path != functions[j].Path {
			return functions[i].Path < functions[j].Path
		}
		return functions[i].StartLine < functions[j].StartLine
	})
}

func filterRecords(records []fileRecord, keep func(fileRecord) bool) []fileRecord {
	var out []fileRecord
	for _, record := range records {
		if keep(record) {
			out = append(out, record)
		}
	}
	return out
}

func limitRecords(records []fileRecord, limit int) []fileRecord {
	if len(records) <= limit {
		return records
	}
	return records[:limit]
}

func limitFunctions(
	functions []repohealth.FunctionMetric,
	limit int,
) []repohealth.FunctionMetric {
	if len(functions) <= limit {
		return functions
	}
	return functions[:limit]
}

func sortedClassNames(classes map[string]classSummary) []string {
	var names []string
	for name := range classes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func countDirectoryOverages(directories []directorySummary) int {
	count := 0
	for _, directory := range directories {
		if directory.OverLimitBy > 0 {
			count++
		}
	}
	return count
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
