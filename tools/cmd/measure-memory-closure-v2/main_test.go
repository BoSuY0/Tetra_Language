package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

func TestFrozenMemoryProducerProfileIsNumericalAndNotPromotable(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"perf-profile-linux-x64.v1.json",
	)
	profile, _, err := campaignv1.LoadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Promotable || profile.Memory.ChurnRounds != 20 ||
		profile.Memory.OperationsPerRound != 1_000_000 ||
		profile.Memory.MixedOperationTotal != 10_000_000 {
		t.Fatalf("unexpected Memory profile: %+v", profile.Memory)
	}
}

func TestCgroupSnapshotAccountsEveryDescendantProcessAndMapping(t *testing.T) {
	cgroup := t.TempDir()
	proc := t.TempDir()
	mustWrite(t, filepath.Join(cgroup, "memory.current"), "1048576\n")
	mustWrite(t, filepath.Join(cgroup, "cgroup.procs"), "11\n")
	child := filepath.Join(cgroup, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(child, "cgroup.procs"), "12\n13\n11\n")
	for pid, mappings := range map[string]string{
		"11": "a\nb\n",
		"12": "a\nb\nc\n",
		"13": "a\n",
	} {
		dir := filepath.Join(proc, pid)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "task", pid), 0o755); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, filepath.Join(dir, "maps"), mappings)
		mustWrite(t, filepath.Join(dir, "smaps_rollup"), "Rss:                4 kB\n")
	}
	snapshot, err := readCgroupTreeSnapshot(cgroup, proc)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.MemoryCurrentBytes != 1048576 || snapshot.ProcessTreeRSSBytes != 3*4096 ||
		snapshot.MappingCount != 6 ||
		!reflect.DeepEqual(snapshot.ProcessIDs, []int{11, 12, 13}) ||
		!reflect.DeepEqual(snapshot.ThreadIDs, []int{11, 12, 13}) {
		t.Fatalf("whole-tree snapshot = %+v", snapshot)
	}
}

func TestCgroupSnapshotRejectsSinglePIDSubstitution(t *testing.T) {
	cgroup := t.TempDir()
	proc := t.TempDir()
	mustWrite(t, filepath.Join(cgroup, "memory.current"), "4096\n")
	mustWrite(t, filepath.Join(cgroup, "cgroup.procs"), "21\n22\n")
	dir := filepath.Join(proc, "21")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "task", "21"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "maps"), "a\n")
	mustWrite(t, filepath.Join(dir, "smaps_rollup"), "Rss:                4 kB\n")
	if _, err := readCgroupTreeSnapshot(cgroup, proc); err == nil ||
		!strings.Contains(err.Error(), "22") {
		t.Fatalf("missing process map was accepted: %v", err)
	}
}

func TestMemoryDriverIdleBaselineStartsAfterAllWorkersExist(t *testing.T) {
	observation := campaignv1.MemoryObservation{}
	snapshotCalls := 0
	readSnapshot := func() (cgroupSnapshot, error) {
		snapshotCalls++
		return cgroupSnapshot{
			ProcessTreeRSSBytes: 64 << 20,
			MappingCount:        128,
			ThreadIDs:           []int{101, 102, 103, 104},
		}, nil
	}
	for workerID := uint64(1); workerID <= 3; workerID++ {
		err := recordWorkerEvent(
			&observation,
			0,
			memoryEvent{WorkerTLSID: workerID, WorkerTID: int(100 + workerID)},
			readSnapshot,
		)
		if err != nil {
			t.Fatal(err)
		}
	}
	if snapshotCalls != 0 || observation.IdleRSSBytes != 0 {
		t.Fatalf("idle baseline captured before the fourth worker: %+v", observation)
	}
	err := recordWorkerEvent(
		&observation,
		0,
		memoryEvent{WorkerTLSID: 4, WorkerTID: 104},
		readSnapshot,
	)
	if err != nil {
		t.Fatal(err)
	}
	if snapshotCalls != 1 ||
		observation.IdleRSSBytes != 64<<20 ||
		observation.IdleMappingCount != 128 {
		t.Fatalf("initialized-worker idle baseline = %+v", observation)
	}
}

func TestMemoryDriverRejectsWorkerOutsideTheCgroupThreadSet(t *testing.T) {
	observation := campaignv1.MemoryObservation{}
	readSnapshot := func() (cgroupSnapshot, error) {
		return cgroupSnapshot{
			ProcessTreeRSSBytes: 64 << 20,
			MappingCount:        128,
			ThreadIDs:           []int{101, 102, 103},
		}, nil
	}
	for workerID := uint64(1); workerID <= 3; workerID++ {
		err := recordWorkerEvent(
			&observation,
			0,
			memoryEvent{WorkerTLSID: workerID, WorkerTID: int(100 + workerID)},
			readSnapshot,
		)
		if err != nil {
			t.Fatal(err)
		}
	}
	err := recordWorkerEvent(
		&observation,
		0,
		memoryEvent{WorkerTLSID: 4, WorkerTID: 104},
		readSnapshot,
	)
	if err == nil || !strings.Contains(err.Error(), "cgroup thread set") {
		t.Fatalf("out-of-cgroup worker was accepted: %v", err)
	}
}

func TestChecksumProtocolRejectsLogsAndMissingSemanticParity(t *testing.T) {
	checksum, err := parseChecksum([]byte(checksumPrefix + "abc\n"))
	if err != nil || checksum != "abc" {
		t.Fatalf("parseChecksum = %q, %v", checksum, err)
	}
	for _, raw := range [][]byte{
		[]byte("abc\n"),
		[]byte(checksumPrefix + "\n"),
		[]byte(checksumPrefix + "abc\nextra\n"),
	} {
		if _, err := parseChecksum(raw); err == nil {
			t.Fatalf("parseChecksum accepted %q", raw)
		}
	}
}

func TestRawProducerTypesContainNoVerdictOrWaiver(t *testing.T) {
	campaign := campaignv1.NewMemoryRedCampaign([]byte("profile"))
	raw, err := campaignv1.MarshalCanonical(campaign)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	collectJSONKeys(value, keys)
	for _, forbidden := range []string{
		"verdict", "waiver", "dispersion_waiver", "single_pid", "bump_baseline",
	} {
		if keys[forbidden] {
			t.Fatalf("raw producer contract contains forbidden field %q", forbidden)
		}
	}
}

func TestMeasurementPlanRejectsRelativeOrRetargetedExecutables(t *testing.T) {
	file := filepath.Join(t.TempDir(), "tool")
	mustWrite(t, file, "tool")
	digest, err := fileSHA256(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateCommandBinding(commandBinding{Path: file, SHA256: digest}); err != nil {
		t.Fatal(err)
	}
	if err := validateCommandBinding(commandBinding{Path: "tool", SHA256: digest}); err == nil {
		t.Fatal("relative command path was accepted")
	}
	retargeted := commandBinding{Path: file, SHA256: strings.Repeat("0", 64)}
	if err := validateCommandBinding(retargeted); err == nil {
		t.Fatal("retargeted command digest was accepted")
	}
}

func mustWrite(t *testing.T, path, value string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func collectJSONKeys(value any, keys map[string]bool) {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			keys[key] = true
			collectJSONKeys(child, keys)
		}
	case []any:
		for _, child := range value {
			collectJSONKeys(child, keys)
		}
	}
}
