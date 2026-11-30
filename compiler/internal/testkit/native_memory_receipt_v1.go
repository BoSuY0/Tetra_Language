package testkit

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const branchArmMemoryStreamLimitV1 = 64 << 10

var branchArmMemoryAttemptV1 = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var branchArmMemoryDigestV1 = regexp.MustCompile(`^[a-f0-9]{64}$`)

type nativeExactTerminalV10c struct {
	exited, filteredSameFile bool
	exitCode                 int
	selectedPath             string
}

type branchArmMemoryReceiptV1 struct {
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

func WriteBranchArmMemoryReceiptV1(dir, attempt, sourceSHA256 string, virtualKiB, residentKiB int64,
	peak NativeResidentPeakV10c) error {
	if !filepath.IsAbs(dir) || !branchArmMemoryAttemptV1.MatchString(attempt) ||
		!branchArmMemoryDigestV1.MatchString(sourceSHA256) {
		return errors.New("invalid native Memory receipt destination or binding")
	}
	terminal := peak.terminal
	name := filepath.Base(terminal.selectedPath)
	if !terminal.exited || terminal.exitCode != 0 || name != "branch-arm-release-proof" ||
		virtualKiB != 4_000_000 || residentKiB != 64*1024 || peak.Samples < 2 || peak.RSS <= 0 ||
		peak.PSS < 0 || peak.AnonHuge < 0 || peak.Stdout == nil || peak.Stderr == nil {
		return errors.New("native Memory observation is incomplete or out of scope")
	}
	if len(peak.Stdout) > branchArmMemoryStreamLimitV1 ||
		len(peak.Stderr) > branchArmMemoryStreamLimitV1-len(peak.Stdout) {
		return errors.New("native Memory original streams exceed the receipt bound")
	}
	receipt := branchArmMemoryReceiptV1{
		Schema:          "tetra.native-memory.branch-arm.v1",
		Case:            "./compiler/tests/memory/TestBranchArmOwnedAllocationDropReleasesUnderAnAddressSpaceCap",
		CallerAttemptID: attempt, Observer: "exact-smaps", ConfiguredRounds: 2_000_000,
		GeneratedSourceSHA256: sourceSHA256,
		SelectedSubjectName:   name, WaitedExitCode: terminal.exitCode,
		SelectedPathSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(terminal.selectedPath))),
		VirtualCapKiB:      virtualKiB, ResidentLimitKiB: residentKiB, Samples: peak.Samples,
		PeakRSSKiB: peak.RSS, PeakPSSKiB: peak.PSS, PeakAnonHugeKiB: peak.AnonHuge,
		Stdout: peak.Stdout, Stderr: peak.Stderr,
	}
	if terminal.filteredSameFile {
		receipt.ObservedExecFileMatch = &terminal.filteredSameFile
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("native Memory receipt directory must be private")
	}
	staging := ".branch-arm-memory-" + rand.Text()
	file, err := root.OpenFile(staging, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer root.Remove(staging)
	encodeErr := json.NewEncoder(file).Encode(receipt)
	if err := errors.Join(encodeErr, file.Close()); err != nil {
		return err
	}
	return root.Link(staging, "branch-arm-memory-"+attempt+".json")
}
