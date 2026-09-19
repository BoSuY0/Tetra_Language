package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestZen4FixtureResolvesAVX512F(t *testing.T) {
	snapshot := loadFixture(t)
	derived, err := validateAMDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("validateAMDSnapshot: %v", err)
	}
	if derived.Family != 25 || derived.Model != 97 || derived.Stepping != 2 {
		t.Fatalf(
			"decoded AMD signature = family %d model %d stepping %d",
			derived.Family,
			derived.Model,
			derived.Stepping,
		)
	}
	if derived.TestTier != "amd_avx512f" || !derived.AVX512StateEnabled {
		t.Fatalf("derived AMD tier = %#v", derived)
	}
}

func TestAMDValidationRejectsIntelVendor(t *testing.T) {
	snapshot := loadFixture(t)
	snapshot.VendorID = "GenuineIntel"
	if _, err := validateAMDSnapshot(snapshot); err == nil ||
		!strings.Contains(err.Error(), "AuthenticAMD") {
		t.Fatalf("Intel vendor error = %v", err)
	}
}

func TestAMDValidationRejectsUnsafeXCR0Evidence(t *testing.T) {
	for name, mutate := range map[string]func(*AMDSnapshot){
		"missing x87": func(snapshot *AMDSnapshot) {
			snapshot.XCR0 &^= xcr0X87State
		},
		"partial AVX-512": func(snapshot *AMDSnapshot) {
			snapshot.XCR0 &^= xcr0Hi16ZMMState
		},
		"AVX2 without AVX": func(snapshot *AMDSnapshot) {
			snapshot.Leaf1ECX &^= cpuidLeaf1AVX
			snapshot.XCR0 = xcr0X87State
		},
	} {
		t.Run(name, func(t *testing.T) {
			snapshot := loadFixture(t)
			mutate(&snapshot)
			if _, err := validateAMDSnapshot(snapshot); err == nil {
				t.Fatalf("unsafe snapshot was accepted: %#v", snapshot)
			}
		})
	}
}

func TestSnapshotDigestCoversRawCPUIDDrift(t *testing.T) {
	snapshot := loadFixture(t)
	first, err := snapshotSHA256(snapshot)
	if err != nil {
		t.Fatalf("snapshotSHA256: %v", err)
	}
	snapshot.Leaf7ECX ^= 1 << 10
	second, err := snapshotSHA256(snapshot)
	if err != nil {
		t.Fatalf("snapshotSHA256 mutated: %v", err)
	}
	if first == second {
		t.Fatal("snapshot digest ignored raw CPUID drift")
	}
}

func TestReportIsNonAuthoritativeAndPrivate(t *testing.T) {
	snapshot := loadFixture(t)
	derived, err := validateAMDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("validateAMDSnapshot: %v", err)
	}
	digest, err := snapshotSHA256(snapshot)
	if err != nil {
		t.Fatalf("snapshotSHA256: %v", err)
	}
	report := AMDHostReport{
		SchemaVersion:      reportSchemaV1,
		CapturedAtUTC:      time.Unix(0, 0).UTC().Format(time.RFC3339Nano),
		Source:             reportSourceSnapshotFile,
		SnapshotSHA256:     digest,
		Snapshot:           snapshot,
		Derived:            derived,
		ExecutionAuthority: false,
	}
	raw, err := marshalReport(report)
	if err != nil {
		t.Fatalf("marshalReport: %v", err)
	}
	path := filepath.Join(t.TempDir(), "amd-report.json")
	if err := writePrivateAtomic(path, raw); err != nil {
		t.Fatalf("writePrivateAtomic: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat report: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("report mode = %o, want 600", info.Mode().Perm())
	}
	if !strings.Contains(string(raw), `"execution_authority": false`) {
		t.Fatalf("report does not preserve non-authority boundary: %s", raw)
	}
}

func TestSnapshotParserRejectsUnknownAndTrailingData(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "amd-zen4-valid.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	unknown := strings.Replace(string(raw), `"xcr0": 231`, `"future": 1, "xcr0": 231`, 1)
	if _, err := parseSnapshot([]byte(unknown)); err == nil {
		t.Fatal("snapshot parser accepted unknown field")
	}
	if _, err := parseSnapshot(append(raw, []byte(`{"vendor_id":"AuthenticAMD"}`)...)); err == nil {
		t.Fatal("snapshot parser accepted trailing JSON")
	}
}

func loadFixture(t *testing.T) AMDSnapshot {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "amd-zen4-valid.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	snapshot, err := parseSnapshot(raw)
	if err != nil {
		t.Fatalf("parseSnapshot: %v", err)
	}
	return snapshot
}
