//go:build linux && amd64

package testallcapture

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	nativeABIFamily  = "merge.linux-native-reports"
	nativeABIID      = "native/linux-x64/abi"
	nativeABIReceipt = "shadow-capture/nested-native-linux-x64-abi.json"
	nativeABIReport  = "shadow-capture/nested-artifacts/x64-abi.json"
)

type nativeABIOriginals struct {
	RevisionSHA256 string   `json:"family_revision_sha256"`
	Status         string   `json:"observed_status"`
	LaunchStatus   string   `json:"launch_status"`
	Report         original `json:"report"`
	Gaps           []string `json:"gaps"`
}

type retainedNativeABI struct {
	originals nativeABIOriginals
	terminal  original
	exit      *int
	conflict  bool
}

type nativeABIPayloadRef struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type nativeABIRecord struct {
	testallplan.Identity
	PlanSHA256 string               `json:"plan_sha256"`
	Family     string               `json:"family_id"`
	Revision   string               `json:"family_revision_sha256"`
	ID         string               `json:"id"`
	Mode       string               `json:"result_mode"`
	Target     string               `json:"target"`
	Status     string               `json:"status"`
	Exit       *int                 `json:"exit_code,omitempty"`
	Reason     string               `json:"reason,omitempty"`
	Env        map[string]string    `json:"environment"`
	Artifact   *nativeABIPayloadRef `json:"artifact,omitempty"`
	Payload    *nativeABIPayloadRef `json:"native_payload,omitempty"`
	Launch     *struct {
		Status     string   `json:"status"`
		Reason     string   `json:"reason,omitempty"`
		Argv       []string `json:"argv,omitempty"`
		Executable *struct {
			Path        string `json:"path"`
			Size        int64  `json:"size"`
			SHA256      string `json:"sha256"`
			Observation string `json:"observation"`
		} `json:"executable,omitempty"`
	} `json:"native_launch,omitempty"`
}

func newRetainedNativeABI(revision string) *retainedNativeABI {
	return &retainedNativeABI{
		terminal: original{Name: nativeABIReceipt, Missing: "native-abi-terminal-unavailable"},
		originals: nativeABIOriginals{RevisionSHA256: revision, Status: "unavailable",
			LaunchStatus: "unavailable",
			Report:       original{Name: nativeABIReport, Missing: "native-abi-report-unavailable"},
			Gaps: []string{"kernel-execution-unavailable", "complete-build-unavailable",
				"suites-only-validator-unbound"}},
	}
}

func (s *Sink) RecordNativeX64ABI(report *os.Root, outcome func([]byte, string) string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return os.ErrClosed
	}
	if s.final != nil {
		return ErrSealed
	}
	if s.nativeABI == nil || report == nil || outcome == nil {
		return errors.New("native x64 ABI original retention not selected or source unavailable")
	}
	fact := s.nativeABI
	if fact.terminal.StoredAs != "" {
		return ErrConflict
	}
	if info, err := report.Lstat("shadow-capture"); err != nil || !info.IsDir() {
		return errors.New("native x64 ABI capture directory unavailable")
	}
	raw, err := readOriginal(report, nativeABIReceipt)
	var record nativeABIRecord
	if err != nil || strictjson.Decode(raw, &record, strictjson.DefaultLimits()) != nil ||
		record.Identity != s.binding.Identity || record.PlanSHA256 != s.binding.PlanSHA256 ||
		record.Family != nativeABIFamily || record.Revision != fact.originals.RevisionSHA256 ||
		record.ID != nativeABIID || record.Mode != testallplan.ChildNativeReport ||
		record.Target != s.binding.Target || record.Env == nil || len(record.Env) != 0 ||
		(record.Status != "incomplete" && record.Status != "fail") ||
		(record.Exit == nil && record.Status == "fail") ||
		(record.Exit != nil && (*record.Exit < 0 || *record.Exit > 255 || *record.Exit == 126 ||
			*record.Exit == 127 || (*record.Exit != 0 && record.Status != "fail"))) {
		return errors.New("native x64 ABI terminal is unavailable or does not match the pinned attempt")
	}
	fact.exit, fact.terminal = record.Exit, retained(nativeABIReceipt, digest(raw))
	fact.originals.Status = "incomplete"
	if record.Exit != nil && *record.Exit != 0 {
		fact.originals.Status = "fail"
	}
	if err := s.install(fact.terminal.StoredAs, raw); err != nil {
		return err
	}
	if record.Exit == nil || record.Artifact == nil || record.Payload == nil ||
		*record.Artifact != *record.Payload || record.Artifact.Path != nativeABIReport ||
		!digestPattern.MatchString(record.Artifact.SHA256) {
		return errors.New("native x64 ABI terminal has no bound report")
	}
	fact.originals.Report.SHA256 = record.Artifact.SHA256
	if info, err := report.Lstat(filepath.Dir(nativeABIReport)); err != nil || !info.IsDir() {
		return errors.New("native x64 ABI report directory unavailable")
	}
	payload, err := readOriginal(report, nativeABIReport)
	if err != nil {
		return errors.New("native x64 ABI report bytes unavailable")
	}
	if digest(payload) != record.Artifact.SHA256 {
		fact.conflict = true
		fact.originals.Report.Missing = "native-abi-report-digest-mismatch"
		return ErrConflict
	}
	class := outcome(payload, record.Target)
	if (class != "pass" && class != "fail") ||
		(*record.Exit == 0 && (record.Status == "fail") != (class == "fail")) {
		fact.conflict = true
		fact.originals.Report.Missing = "native-abi-report-outcome-mismatch"
		return ErrConflict
	}
	if class == "fail" {
		fact.originals.Status = "fail"
	}
	fact.originals.Report = retained(nativeABIReport, record.Artifact.SHA256)
	if err := s.install(fact.originals.Report.StoredAs, payload); err != nil {
		return err
	}
	launch := record.Launch
	if launch != nil && launch.Status == "observed" && launch.Reason == "" &&
		len(launch.Argv) == 6 && slices.Equal(launch.Argv[1:], []string{"test", "--target", "x64",
		"--abi", "--report=json"}) &&
		launch.Executable != nil && filepath.IsAbs(launch.Argv[0]) && launch.Executable.Path ==
		launch.Argv[0] &&
		launch.Executable.Size > 0 && launch.Executable.Size <= 64<<20 && digestPattern.MatchString(
		launch.Executable.SHA256) &&
		launch.Executable.Observation == "opened-before-launch-hashed-after-wait" {
		fact.originals.LaunchStatus = "recorded-held-file"
	}
	return nil
}
