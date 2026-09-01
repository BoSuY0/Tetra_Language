package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

func TestFrozenProfileLoadsAndForbidsPromotion(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"perf-profile-linux-x64.v1.json",
	)
	profile, _, err := campaignv1.LoadProfile(path)
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	if profile.Promotable || profile.Calibration.SampleCount != 10 ||
		profile.Environment.ProcessAccounting != campaignv1.ProcessAccountingWholeCgroupV2 {
		t.Fatalf("unexpected frozen profile: %+v", profile)
	}
}

func TestParseCPUSetRequiresExplicitFiniteCPUs(t *testing.T) {
	got, err := parseCPUSet("8,2-4,6")
	if err != nil {
		t.Fatal(err)
	}
	want := []uint32{2, 3, 4, 6, 8}
	if len(got) != len(want) {
		t.Fatalf("parseCPUSet = %v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("parseCPUSet = %v, want %v", got, want)
		}
	}
	for _, invalid := range []string{"", "4-2", "a", "1-"} {
		if _, err := parseCPUSet(invalid); err == nil {
			t.Fatalf("parseCPUSet accepted %q", invalid)
		}
	}
}

func TestPerformanceCPUIsolationRequiresTheFullSelectedSet(t *testing.T) {
	selected := []uint32{2, 4, 6, 8}
	if !hasCPUIsolation(selected, selected, "", nil) {
		t.Fatal("kernel-isolated CPU set was rejected")
	}
	if !hasCPUIsolation(selected, nil, "isolated", selected) {
		t.Fatal("isolated cgroup partition was rejected")
	}
	if hasCPUIsolation(selected, []uint32{2, 4, 6}, "", nil) {
		t.Fatal("partial kernel isolation was accepted")
	}
	if hasCPUIsolation(selected, nil, "member", selected) {
		t.Fatal("non-isolated cgroup partition was accepted")
	}
}

func TestMemoryCalibrationWarmupTouchesEveryConfiguredPage(t *testing.T) {
	buffer := make([]byte, 16)
	_ = touchMemoryPages(buffer, 4, 1)
	for index, value := range buffer {
		if index%4 == 0 {
			if value == 0 {
				t.Fatalf("page %d was not touched", index/4)
			}
		} else if value != 0 {
			t.Fatalf("non-page byte %d changed", index)
		}
	}
}

func TestCalibrationWorkloadsProduceRawIntegerSamplesOnly(t *testing.T) {
	cpu, memory, err := runCalibrationWorkloads(3, 4096, 1, 16384, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if len(cpu) != 3 || len(memory) != 3 {
		t.Fatalf("sample counts = %d/%d", len(cpu), len(memory))
	}
	for _, samples := range [][]uint64{cpu, memory} {
		for _, sample := range samples {
			if sample == 0 {
				t.Fatal("calibration emitted a zero sample")
			}
		}
	}
}

func TestCalibrationArtifactHasNoVerdictAndWriteIsExclusive(t *testing.T) {
	artifact := campaignv1.CalibrationArtifact{
		Schema:        "tetra.performance.calibration.v1",
		ProfileSHA256: strings.Repeat("a", 64),
		Observation: campaignv1.CalibrationObservation{
			Phase: "pre", CPUSamplesNS: []uint64{1}, MemorySamplesNS: []uint64{1},
		},
	}
	raw, err := campaignv1.MarshalCanonical(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "verdict") || strings.Contains(string(raw), "waiver") {
		t.Fatalf("producer artifact contains forbidden authority: %s", raw)
	}
	decoded, err := campaignv1.DecodeCalibrationArtifact(raw)
	if err != nil || decoded.Observation.Phase != "pre" {
		t.Fatalf("DecodeCalibrationArtifact = %+v, %v", decoded, err)
	}
	path := filepath.Join(t.TempDir(), "calibration.json")
	if err := writeExclusive(path, raw); err != nil {
		t.Fatal(err)
	}
	if err := writeExclusive(path, raw); err == nil || !os.IsExist(err) {
		t.Fatalf("writeExclusive second write = %v, want exists", err)
	}
}
