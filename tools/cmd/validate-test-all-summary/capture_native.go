//go:build linux

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const nativeAwaitingValidation = "report bytes observed; suites-only validation not yet confirmed"

type nativeConfirmations struct {
	captureIdentity
	Digests map[string]string `json:"digests"`
}

func nativeCaptureChild(
	family testallplan.ChildFamily, triple, suite string,
) (testallplan.Child, bool) {
	id := "native/linux-" + triple + "/" + suite
	for _, child := range family.Required {
		if child.ID == id {
			return child, true
		}
	}
	return testallplan.Child{}, false
}

func captureNativeTerminal(report string, state captureState, triple, suite, path, exit string,
) error {
	family := nestedFamily(state, nestedNativeFamily)
	child, ok := nativeCaptureChild(family, triple, suite)
	code, err := strconv.Atoi(exit)
	if !ok || err != nil || code < 0 || code > 255 || path != nativeCapturePath(child.Artifact) {
		return errors.New("native terminal does not match its planned command or file")
	}
	dir := filepath.Join(report, captureDir)
	record := newNestedRecord(state, family, child)
	if code == 126 || code == 127 {
		record.Reason = "could not establish that the native suite executable started"
		return captureWrite(dir, nestedRecordFile(child), record)
	}
	record.ExitCode = &code
	record.Reason = "native report missing, invalid, or for a different target"
	if code != 0 {
		record.Status, record.Reason = "fail", "native suite command returned nonzero"
	}
	var raw bytes.Buffer
	sum, err := readShadowFile(path, &raw)
	if err == nil {
		class := nativeReportOutcome(raw.Bytes(), child.Target)
		if class != "" {
			if err := writeNestedBytes(dir, child.Artifact, raw.Bytes()); err == nil {
				record.Artifact = nestedArtifactRef(child.Artifact, sum)
			}
			switch {
			case code != 0:
			case class == "fail":
				record.Status, record.Reason = "fail", "native report contains a failing result"
			case record.Artifact != nil:
				record.Reason = nativeAwaitingValidation
			default:
				record.Reason = "observed native bytes could not be retained"
			}
		}
	}
	return captureWrite(dir, nestedRecordFile(child), record)
}

func nativeReportOutcome(raw []byte, target string) string {
	var report struct {
		Target string `json:"target"`
		Total  *int   `json:"total"`
		Passed *int   `json:"passed"`
		Failed *int   `json:"failed"`
		Files  []struct {
			Filename string `json:"filename"`
		} `json:"files"`
		Results []struct {
			Name     string `json:"name"`
			Filename string `json:"filename"`
			Passed   *bool  `json:"passed"`
			ExitCode *int   `json:"exit_code"`
		} `json:"results"`
	}
	if strictjson.DecodeExtensible(raw, &report, strictjson.DefaultLimits()) != nil ||
		report.Target != target || report.Total == nil || report.Passed == nil || report.Failed == nil ||
		*report.Total <= 0 || len(report.Results) != *report.Total || len(report.Files) == 0 {
		return ""
	}
	files := make(map[string]bool)
	for _, file := range report.Files {
		if strings.TrimSpace(file.Filename) == "" {
			return ""
		}
		files[file.Filename] = true
	}
	passed := 0
	for _, result := range report.Results {
		if strings.TrimSpace(result.Name) == "" || !files[result.Filename] ||
			result.Passed == nil || result.ExitCode == nil || (*result.Passed && *result.ExitCode != 0) {
			return ""
		}
		if *result.Passed {
			passed++
		}
	}
	if passed != *report.Passed || *report.Total-passed != *report.Failed {
		return ""
	}
	if *report.Failed != 0 {
		return "fail"
	}
	return "pass"
}

func confirmNativeReports(report string, state captureState, sourceDir string) error {
	if sourceDir != filepath.Dir(nativeCapturePath("placeholder.json")) {
		return errors.New("invalid native validator report directory")
	}
	family := nestedFamily(state, nestedNativeFamily)
	dir := filepath.Join(report, captureDir)
	confirmed := nativeConfirmations{captureIdentity: state.identity(), Digests: map[string]string{}}
	for _, child := range family.Required {
		row, ok := readNestedRecord(dir, state, family, child)
		if !ok || row.Artifact == nil || row.Status != "incomplete" ||
			row.Reason != nativeAwaitingValidation || row.ExitCode == nil || *row.ExitCode != 0 {
			continue
		}
		sum, err := readShadowFile(filepath.Join(sourceDir, child.Artifact), io.Discard)
		if err == nil && sum == row.Artifact.SHA256 {
			confirmed.Digests[child.ID] = sum
		}
	}
	return captureWrite(dir, "nested-native-validation.json", confirmed)
}

func nativeCapturePath(name string) string {
	return filepath.Join(os.Getenv("TETRA_TEST_ALL_NESTED_SCRATCH"), "linux-native", name)
}

func nestedArtifactRef(name, sum string) *nestedArtifact {
	return &nestedArtifact{Path: filepath.ToSlash(filepath.Join(captureDir, nestedArtifacts, name)),
		SHA256: sum}
}

func nestedArtifactDir(dir string) (string, error) {
	path := filepath.Join(dir, nestedArtifacts)
	if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		return "", errors.New("nested artifact directory is unavailable")
	}
	return path, nil
}

func writeNestedBytes(dir, name string, raw []byte) error {
	artifactDir, err := nestedArtifactDir(dir)
	if err != nil {
		return err
	}
	return captureWriteFile(artifactDir, name, func(file *os.File) error {
		_, err := file.Write(raw)
		return err
	})
}
