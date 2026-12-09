//go:build linux

package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"tetra_language/internal/strictjson"
)

const (
	branchArmMemorySchema = "tetra.native-memory.branch-arm.v1"
	branchArmMemoryCase   = "./compiler/tests/memory/" +
		"TestBranchArmOwnedAllocationDropReleasesUnderAnAddressSpaceCap"
	branchArmMemorySubject      = "branch-arm-release-proof"
	branchArmMemoryObserver     = "exact-smaps"
	branchArmMemoryReceiptLimit = 96 << 10
	branchArmMemoryStreamLimit  = 64 << 10
)

type branchArmMemoryExpectation struct {
	Scope         branchArmMemoryScope
	ReceiptSize   int64
	ReceiptSHA256 string
}

type branchArmMemoryScope struct {
	Case, CallerAttemptID, ObservedSoakTier, Observer string
	ConfiguredRounds                                  int
	GeneratedSourceSHA256, SelectedSubjectName        string
	SelectedPathSHA256                                string
}

type branchArmMemoryOriginalV1 struct {
	Schema                string  `json:"schema"`
	Case                  string  `json:"case"`
	CallerAttemptID       string  `json:"caller_attempt_id"`
	ObservedSoakTier      string  `json:"observed_soak_tier"`
	Observer              string  `json:"observer"`
	ConfiguredRounds      int     `json:"configured_rounds"`
	ExecutedRounds        *int    `json:"executed_rounds"`
	GeneratedSourceSHA256 string  `json:"generated_source_sha256"`
	SelectedSubjectName   string  `json:"selected_subject_name"`
	SelectedPathSHA256    string  `json:"selected_path_sha256"`
	ObservedExecFileMatch *bool   `json:"observed_exec_file_match"`
	ExecutedImageSHA256   *string `json:"executed_image_sha256"`
	WaitedExitCode        int     `json:"waited_exit_code"`
	VirtualCapKiB         int64   `json:"virtual_cap_kib"`
	ResidentLimitKiB      int64   `json:"resident_limit_kib"`
	Samples               int     `json:"samples"`
	PeakRSSKiB            int64   `json:"peak_rss_kib"`
	PeakPSSKiB            int64   `json:"peak_pss_kib"`
	PeakAnonHugeKiB       int64   `json:"peak_anon_huge_kib"`
	Stdout                []byte  `json:"stdout_base64"`
	Stderr                []byte  `json:"stderr_base64"`
}

type branchArmMemoryObservation struct {
	Status                   string
	Scope                    branchArmMemoryScope
	ReceiptSize              int64
	ReceiptSHA256            string
	ObservedExecFileMatch    *bool
	WaitedExitCode, Samples  int
	VirtualCapKiB            int64
	ResidentLimitKiB         int64
	PeakRSSKiB, PeakPSSKiB   int64
	PeakAnonHugeKiB          int64
	StdoutBytes, StderrBytes int
	Unavailable              []string
}

func readBranchArmMemoryOriginal(
	path string, expected branchArmMemoryExpectation,
) (branchArmMemoryObservation, error) {
	empty := branchArmMemoryObservation{}
	scope := expected.Scope
	name := filepath.Base(path)
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !retainedOriginalFilename(name) ||
		expected.ReceiptSize <= 0 || expected.ReceiptSize > branchArmMemoryReceiptLimit ||
		!protectedSHA256(expected.ReceiptSHA256) || scope.Case != branchArmMemoryCase ||
		!shadowAttemptID.MatchString(scope.CallerAttemptID) || scope.ObservedSoakTier != "" ||
		scope.Observer != branchArmMemoryObserver || scope.ConfiguredRounds != 2_000_000 ||
		scope.SelectedSubjectName != branchArmMemorySubject ||
		!protectedSHA256(scope.GeneratedSourceSHA256) || !protectedSHA256(scope.SelectedPathSHA256) {
		return empty, errors.New("explicit private receipt path or independent Memory scope is invalid")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return empty, errors.New("private Memory receipt directory unavailable")
	}
	defer root.Close()
	if !privateRetainedDirectory(root) {
		return empty, errors.New("Memory receipt directory is not private")
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return empty, errors.New("private Memory receipt unavailable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 ||
		info.Size() != expected.ReceiptSize {
		return empty, errors.New("Memory receipt is not a private regular file of the pinned size")
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Geteuid()) {
		return empty, errors.New("Memory receipt is not owned by the local reader")
	}
	raw, err := io.ReadAll(io.LimitReader(file, expected.ReceiptSize+1))
	if err != nil || int64(len(raw)) != expected.ReceiptSize ||
		providerWitnessDigest(raw) != expected.ReceiptSHA256 {
		return empty, errors.New("Memory receipt bytes do not match the independent pin")
	}

	var receipt branchArmMemoryOriginalV1
	limits := strictjson.Limits{
		MaxInputBytes: branchArmMemoryReceiptLimit, MaxStringBytes: branchArmMemoryReceiptLimit,
		MaxDepth: 2, MaxObjectKeys: 24, MaxArrayItems: 1, MaxValues: 25,
	}
	if strictjson.Decode(raw, &receipt, limits) != nil {
		return empty, errors.New("Memory receipt is not the supported exact wire shape")
	}
	canonical, err := json.Marshal(receipt)
	if err != nil || !bytes.Equal(append(canonical, '\n'), raw) {
		return empty, errors.New("Memory receipt is not the exact producer encoding")
	}
	got := branchArmMemoryScope{
		Case: receipt.Case, CallerAttemptID: receipt.CallerAttemptID,
		ObservedSoakTier: receipt.ObservedSoakTier, Observer: receipt.Observer,
		ConfiguredRounds: receipt.ConfiguredRounds, GeneratedSourceSHA256: receipt.GeneratedSourceSHA256,
		SelectedSubjectName: receipt.SelectedSubjectName, SelectedPathSHA256: receipt.SelectedPathSHA256,
	}
	if receipt.Schema != branchArmMemorySchema || got != scope ||
		receipt.ExecutedRounds != nil || receipt.ExecutedImageSHA256 != nil ||
		receipt.ObservedExecFileMatch != nil && !*receipt.ObservedExecFileMatch ||
		receipt.WaitedExitCode != 0 || receipt.VirtualCapKiB != 4_000_000 ||
		receipt.ResidentLimitKiB != 64*1024 || receipt.Samples < 2 ||
		receipt.PeakRSSKiB <= 0 || receipt.PeakPSSKiB < 0 || receipt.PeakAnonHugeKiB < 0 ||
		receipt.Stdout == nil || receipt.Stderr == nil ||
		len(receipt.Stdout)+len(receipt.Stderr) > branchArmMemoryStreamLimit {
		return empty, errors.New("Memory receipt observation does not match the supported scope")
	}
	return branchArmMemoryObservation{
		Status: "bytes_verified", Scope: got,
		ReceiptSize: int64(len(raw)), ReceiptSHA256: expected.ReceiptSHA256,
		ObservedExecFileMatch: receipt.ObservedExecFileMatch,
		WaitedExitCode:        receipt.WaitedExitCode, Samples: receipt.Samples,
		VirtualCapKiB: receipt.VirtualCapKiB, ResidentLimitKiB: receipt.ResidentLimitKiB,
		PeakRSSKiB: receipt.PeakRSSKiB, PeakPSSKiB: receipt.PeakPSSKiB,
		PeakAnonHugeKiB: receipt.PeakAnonHugeKiB,
		StdoutBytes:     len(receipt.Stdout), StderrBytes: len(receipt.Stderr),
		Unavailable: []string{"actual rounds", "executed image", "independent plan",
			"applicability", "origin", "custody", "parent verdict"},
	}, nil
}
