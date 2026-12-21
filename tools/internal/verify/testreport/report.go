// Package testreport checks the same evidence for CI and local Verify runs.
package testreport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

type Result struct {
	Name         string `json:"name"`
	Filename     string `json:"filename"`
	Index        *int   `json:"index"`
	FunctionName string `json:"function_name"`
	ExitCode     *int   `json:"exit_code"`
	Passed       bool   `json:"passed"`
	DurationMS   int64  `json:"duration_ms"`
	Error        string `json:"error,omitempty"`
}

type FileReport struct {
	Filename   string `json:"filename"`
	Total      int    `json:"total"`
	Passed     int    `json:"passed"`
	Failed     int    `json:"failed"`
	DurationMS int64  `json:"duration_ms"`
}

type Envelope struct {
	Total      int             `json:"total"`
	Passed     int             `json:"passed"`
	Failed     int             `json:"failed"`
	Target     string          `json:"target,omitempty"`
	DurationMS int64           `json:"duration_ms"`
	FilesRaw   json.RawMessage `json:"files"`
	ResultsRaw json.RawMessage `json:"results"`
	Files      []FileReport    `json:"-"`
	Results    []Result        `json:"-"`
}

// Validate decodes nested arrays and recomputes all counts. Callers that
// allow gaps must also check every original index against their inventory.
func (report *Envelope) Validate(sourceBound bool) error {
	if err := unmarshalArray(report.FilesRaw, "files", &report.Files); err != nil {
		return err
	}
	if err := unmarshalArray(report.ResultsRaw, "results", &report.Results); err != nil {
		return err
	}
	return validateTestReportCounts(*report, sourceBound)
}

func unmarshalArray[T any](raw json.RawMessage, field string, out *[]T) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return fmt.Errorf("%s must be an array", field)
	}
	if bytes.Equal(trimmed, []byte("null")) || trimmed[0] != '[' {
		return fmt.Errorf("%s must be an array, not null", field)
	}
	if err := strictjson.Decode(trimmed, out, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	return nil
}

func validateTestReportCounts(report Envelope, sourceBound bool) error {
	if report.DurationMS < 0 {
		return fmt.Errorf("report has negative duration %d", report.DurationMS)
	}
	total := len(report.Results)
	if total == 0 {
		return fmt.Errorf("empty test report: no results")
	}
	passed := 0
	durationMS := int64(0)
	byFile := map[string]*FileReport{}
	indicesByFile := map[string]map[int]bool{}
	seenResults := map[string]bool{}
	seenFunctions := map[string]bool{}
	var prevFile string
	var prevIndex int
	for _, result := range report.Results {
		if err := validateTestResult(result); err != nil {
			return err
		}
		index := *result.Index
		if result.Filename < prevFile || result.Filename == prevFile && index < prevIndex {
			return fmt.Errorf(
				"results must be sorted by filename then index for deterministic evidence output",
			)
		}
		prevFile, prevIndex = result.Filename, index
		resultKey := result.Filename + "\x00" + result.Name
		if seenResults[resultKey] {
			return fmt.Errorf(
				"duplicate test result %q in %s",
				result.Name,
				result.Filename,
			)
		}
		seenResults[resultKey] = true
		// Generated names are local to a source file.
		functionKey := result.Filename + "\x00" + result.FunctionName
		if seenFunctions[functionKey] {
			return fmt.Errorf("duplicate test function %s", result.FunctionName)
		}
		seenFunctions[functionKey] = true
		if indicesByFile[result.Filename] == nil {
			indicesByFile[result.Filename] = map[int]bool{}
		}
		if indicesByFile[result.Filename][index] {
			return fmt.Errorf(
				"duplicate test index %d in %s",
				index,
				result.Filename,
			)
		}
		indicesByFile[result.Filename][index] = true
		if result.Passed {
			passed++
		}
		durationMS += result.DurationMS
		file := byFile[result.Filename]
		if file == nil {
			file = &FileReport{Filename: result.Filename}
			byFile[result.Filename] = file
		}
		file.Total++
		file.DurationMS += result.DurationMS
		if result.Passed {
			file.Passed++
		} else {
			file.Failed++
		}
	}
	failed := total - passed
	if report.Total != total || report.Passed != passed || report.Failed != failed {
		return fmt.Errorf(
			("report counts mismatch: got total=%d passed=%d failed=%d, " +
				"computed total=%d passed=%d failed=%d"),
			report.Total,
			report.Passed,
			report.Failed,
			total,
			passed,
			failed,
		)
	}
	if report.DurationMS != durationMS {
		return fmt.Errorf(
			"report duration mismatch: got %d, computed %d",
			report.DurationMS,
			durationMS,
		)
	}

	filenames := make([]string, 0, len(byFile))
	for filename := range byFile {
		filenames = append(filenames, filename)
	}
	sort.Strings(filenames)
	if len(report.Files) != len(filenames) {
		return fmt.Errorf(
			"file report count mismatch: got %d, computed %d",
			len(report.Files),
			len(filenames),
		)
	}
	for i, filename := range filenames {
		got := report.Files[i]
		if err := validateFileReport(got); err != nil {
			return err
		}
		want := *byFile[filename]
		if got != want {
			return fmt.Errorf(
				"file report mismatch for %s: got %+v, computed %+v",
				filename,
				got,
				want,
			)
		}
		// A source inventory checks exact original ordinals, including gaps
		// from benchmarks or tests excluded by the requested filter.
		if sourceBound {
			continue
		}
		for index := 0; index < got.Total; index++ {
			if !indicesByFile[filename][index] {
				return fmt.Errorf(
					"file report %s missing test index %d",
					filename,
					index,
				)
			}
		}
	}
	return nil
}

func validateFileReport(file FileReport) error {
	if file.Filename == "" {
		return fmt.Errorf("file report missing filename")
	}
	if file.Total < 0 || file.Passed < 0 || file.Failed < 0 {
		return fmt.Errorf("file report %s has negative count", file.Filename)
	}
	if file.DurationMS < 0 {
		return fmt.Errorf(
			"file report %s has negative duration %d",
			file.Filename,
			file.DurationMS,
		)
	}
	return nil
}

func validateTestResult(result Result) error {
	if result.Name == "" {
		return fmt.Errorf("test result missing name")
	}
	if result.Filename == "" {
		return fmt.Errorf("test result %q missing filename", result.Name)
	}
	if result.Index == nil || result.ExitCode == nil {
		return fmt.Errorf("test result %q missing index or exit_code", result.Name)
	}
	if *result.Index < 0 {
		return fmt.Errorf(
			"test result %q has negative index %d",
			result.Name,
			*result.Index,
		)
	}
	if result.FunctionName == "" {
		return fmt.Errorf("test result %q missing function_name", result.Name)
	}
	if !strings.HasPrefix(result.FunctionName, "__tetra_test_") {
		return fmt.Errorf(
			"test result %q function_name must use __tetra_test_ prefix",
			result.Name,
		)
	}
	if result.Passed && *result.ExitCode != 0 {
		return fmt.Errorf(
			"test result %q passed result has non-zero exit code %d",
			result.Name,
			*result.ExitCode,
		)
	}
	if !result.Passed && *result.ExitCode == 0 && result.Error == "" {
		return fmt.Errorf(
			"test result %q failed result must include a non-zero exit code or error",
			result.Name,
		)
	}
	if result.DurationMS < 0 {
		return fmt.Errorf(
			"test result %q has negative duration %d",
			result.Name,
			result.DurationMS,
		)
	}
	return nil
}
