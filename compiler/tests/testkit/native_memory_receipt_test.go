package testkit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteBranchArmMemoryReceiptV1(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "receipt")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const attempt = "ordinary-fixture"
	sourceSHA256 := fmt.Sprintf("%x", sha256.Sum256([]byte("synthetic source")))
	var peak NativeResidentPeakV10c
	peak.RSS, peak.PSS, peak.AnonHuge, peak.Samples = 400, 300, 0, 4
	peak.Stdout, peak.Stderr = []byte{0x00, 0xff, '\n'}, []byte("stderr\r\n")
	peak.terminal = nativeExactTerminalV10c{
		exited: true, selectedPath: "/fixture/branch-arm-release-proof", filteredSameFile: true,
	}
	if err := WriteBranchArmMemoryReceiptV1(dir, attempt, sourceSHA256, 4_000_000, 64*1024,
		peak); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "branch-arm-memory-"+attempt+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got branchArmMemoryReceiptV1
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != "tetra.native-memory.branch-arm.v1" ||
		got.Case !=
			"./compiler/tests/memory/TestBranchArmOwnedAllocationDropReleasesUnderAnAddressSpaceCap" ||
		got.CallerAttemptID != attempt || got.GeneratedSourceSHA256 != sourceSHA256 ||
		got.ConfiguredRounds != 2_000_000 || got.ObservedSoakTier != "" || got.Observer !=
		"exact-smaps" ||
		got.ExecutedRounds != nil || got.ExecutedImageSHA256 != nil ||
		got.WaitedExitCode != 0 || got.ObservedExecFileMatch == nil || !*got.ObservedExecFileMatch ||
		got.SelectedSubjectName != "branch-arm-release-proof" ||
		got.SelectedPathSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(peak.terminal.selectedPath))) ||
		got.VirtualCapKiB != 4_000_000 || got.ResidentLimitKiB != 64*1024 ||
		got.PeakRSSKiB != peak.RSS || got.PeakPSSKiB != peak.PSS ||
		got.PeakAnonHugeKiB != peak.AnonHuge || got.Samples != peak.Samples ||
		!bytes.Equal(got.Stdout, peak.Stdout) || !bytes.Equal(got.Stderr, peak.Stderr) {
		t.Fatalf("receipt does not preserve the fixture observation: %s", raw)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("receipt does not have private permissions: %v, %v", info, err)
	}
	peak.Stdout = make([]byte, branchArmMemoryStreamLimitV1)
	if err := WriteBranchArmMemoryReceiptV1(dir, "over-cap", sourceSHA256, 4_000_000, 64*1024,
		peak); err == nil {
		t.Fatal("writer accepted streams over its combined bound")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("writer left unexpected output: %v, %v", entries, err)
	}
	t.Logf("synthetic fixture receipt: %s", raw)
}
