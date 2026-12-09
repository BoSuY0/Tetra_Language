//go:build linux

package command

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const nativeAwaitingValidation = "report bytes observed; suites-only validation not yet confirmed"
const nativeLaunchBinaryLimit = 64 << 20

type nativeLaunch struct {
	Status     string                  `json:"status"`
	Reason     string                  `json:"reason,omitempty"`
	Argv       []string                `json:"argv,omitempty"`
	Executable *nativeLaunchExecutable `json:"executable,omitempty"`
}

type nativeLaunchExecutable struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Observation string `json:"observation"`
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

func captureNativeTerminal(
	report string, state captureState, triple, suite, path, exit string, launch []string,
) error {
	family := nestedFamily(state, nestedNativeFamily)
	child, ok := nativeCaptureChild(family, triple, suite)
	code, err := strconv.Atoi(exit)
	if !ok || err != nil || code < 0 || code > 255 || path != nativeCapturePath(child.Artifact) {
		return errors.New("native terminal does not match its planned command or file")
	}
	if len(launch) != 0 && (child.ID != "native/linux-x64/abi" ||
		child.Target != "linux-x64" || child.ResultMode != testallplan.ChildNativeReport) {
		return errors.New("native launch receipt does not match the planned linux-x64 ABI command")
	}
	dir := filepath.Join(report, captureDir)
	record := newNestedRecord(state, family, child)
	if len(launch) != 0 {
		record.NativeLaunch = &nativeLaunch{
			Status: "unavailable", Reason: "no supported native suite report and wait status",
		}
	}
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
		if err := writeNestedBytes(dir, child.Artifact, raw.Bytes()); err == nil {
			record.NativePayload = nestedArtifactRef(child.Artifact, sum)
		}
		class := nativeReportOutcome(raw.Bytes(), child.Target)
		if class != "" {
			record.Artifact = record.NativePayload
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
	if record.NativeLaunch != nil && record.Artifact != nil {
		record.NativeLaunch = observeNativeABILaunch(launch)
	}
	return captureWrite(dir, nestedRecordFile(child), record)
}

func observeNativeABILaunch(launch []string) *nativeLaunch {
	result := &nativeLaunch{Status: "unavailable", Reason: "unrecognized x64 ABI launch arguments"}
	if len(launch) != 7 || (launch[0] != "--launch-fd" && launch[0] != "--launch-unavailable") ||
		!slices.Equal(launch[2:], []string{"test", "--target", "x64", "--abi", "--report=json"}) {
		return result
	}
	result.Argv = launch[1:]
	result.Reason = "opened executable identity unavailable"
	path := result.Argv[0]
	if launch[0] != "--launch-fd" || !filepath.IsAbs(path) {
		return result
	}
	file := os.NewFile(3, "observed-native-executable")
	if file == nil {
		return result
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() <= 0 ||
		before.Size() > nativeLaunchBinaryLimit {
		return result
	}
	current, err := os.Stat(path)
	if err != nil || !os.SameFile(before, current) {
		return result
	}
	hash := sha256.New()
	count, err := io.Copy(hash, io.LimitReader(file, nativeLaunchBinaryLimit+1))
	if err != nil || count != before.Size() {
		return result
	}
	after, err := file.Stat()
	current, pathErr := os.Stat(path)
	if err != nil || pathErr != nil || !os.SameFile(before, after) ||
		!os.SameFile(after, current) || after.Size() != count ||
		after.ModTime() != before.ModTime() || current.Size() != count ||
		current.ModTime() != after.ModTime() {
		return result
	}
	result.Status, result.Reason = "observed", ""
	result.Executable = &nativeLaunchExecutable{
		Path: path, Size: count, SHA256: fmt.Sprintf("%x", hash.Sum(nil)),
		Observation: "opened-before-launch-hashed-after-wait",
	}
	return result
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
