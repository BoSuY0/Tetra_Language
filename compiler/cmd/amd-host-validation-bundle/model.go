package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"tetra_language/internal/strictjson"
)

const (
	reportSchemaV1           = "tetra.amd_host_validation.v1"
	reportSourceLiveCPUID    = "live_cpuid"
	reportSourceSnapshotFile = "snapshot_file"
	amdVendorID              = "AuthenticAMD"
	maxSnapshotBytes         = 16 << 10
)

type AMDSnapshot struct {
	VendorID        string `json:"vendor_id"`
	BrandString     string `json:"brand_string"`
	MaxBasicLeaf    uint32 `json:"max_basic_leaf"`
	MaxExtendedLeaf uint32 `json:"max_extended_leaf"`
	Leaf1EAX        uint32 `json:"leaf_1_eax"`
	Leaf1ECX        uint32 `json:"leaf_1_ecx"`
	Leaf1EDX        uint32 `json:"leaf_1_edx"`
	Leaf7EBX        uint32 `json:"leaf_7_ebx"`
	Leaf7ECX        uint32 `json:"leaf_7_ecx"`
	Leaf7EDX        uint32 `json:"leaf_7_edx"`
	Extended1ECX    uint32 `json:"extended_1_ecx"`
	Extended1EDX    uint32 `json:"extended_1_edx"`
	XCR0            uint64 `json:"xcr0"`
}

type AMDHostDerived struct {
	Family             uint32 `json:"family"`
	Model              uint32 `json:"model"`
	Stepping           uint32 `json:"stepping"`
	LongMode           bool   `json:"long_mode"`
	SSE2               bool   `json:"sse2"`
	SSE41              bool   `json:"sse4_1"`
	XSAVE              bool   `json:"xsave"`
	OSXSAVE            bool   `json:"osxsave"`
	HardwareAVX        bool   `json:"hardware_avx"`
	AVXStateEnabled    bool   `json:"avx_state_enabled"`
	HardwareAVX2       bool   `json:"hardware_avx2"`
	HardwareAVX512F    bool   `json:"hardware_avx512f"`
	AVX512StateEnabled bool   `json:"avx512_state_enabled"`
	HypervisorCPUIDBit bool   `json:"hypervisor_cpuid_bit"`
	TestTier           string `json:"test_tier"`
}

type AMDHostReport struct {
	SchemaVersion      string         `json:"schema_version"`
	CapturedAtUTC      string         `json:"captured_at_utc"`
	Source             string         `json:"source"`
	SnapshotSHA256     string         `json:"snapshot_sha256"`
	Snapshot           AMDSnapshot    `json:"snapshot"`
	Derived            AMDHostDerived `json:"derived"`
	ExecutionAuthority bool           `json:"execution_authority"`
}

func marshalSnapshot(snapshot AMDSnapshot) ([]byte, error) {
	return json.Marshal(snapshot)
}

func snapshotSHA256(snapshot AMDSnapshot) (string, error) {
	raw, err := marshalSnapshot(snapshot)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func parseSnapshot(raw []byte) (AMDSnapshot, error) {
	if len(raw) == 0 || len(raw) > maxSnapshotBytes {
		return AMDSnapshot{}, fmt.Errorf(
			"snapshot size %d is outside 1..%d bytes",
			len(raw),
			maxSnapshotBytes,
		)
	}
	var snapshot AMDSnapshot
	limits := strictjson.Limits{
		MaxInputBytes:  maxSnapshotBytes,
		MaxDepth:       2,
		MaxArrayItems:  1,
		MaxObjectKeys:  16,
		MaxValues:      32,
		MaxStringBytes: 128,
	}
	if err := strictjson.Decode(raw, &snapshot, limits); err != nil {
		return AMDSnapshot{}, fmt.Errorf("parse AMD snapshot: %w", err)
	}
	return snapshot, nil
}

func marshalReport(report AMDHostReport) ([]byte, error) {
	if report.SchemaVersion != reportSchemaV1 {
		return nil, fmt.Errorf("report schema is %q", report.SchemaVersion)
	}
	if report.Source != reportSourceLiveCPUID &&
		report.Source != reportSourceSnapshotFile {
		return nil, fmt.Errorf("report source is %q", report.Source)
	}
	if report.ExecutionAuthority {
		return nil, fmt.Errorf("AMD validation report cannot grant execution authority")
	}
	digest, err := snapshotSHA256(report.Snapshot)
	if err != nil {
		return nil, err
	}
	if digest != report.SnapshotSHA256 {
		return nil, fmt.Errorf("report snapshot digest does not match snapshot")
	}
	derived, err := validateAMDSnapshot(report.Snapshot)
	if err != nil {
		return nil, err
	}
	if derived != report.Derived {
		return nil, fmt.Errorf("report derived fields do not match snapshot")
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}
