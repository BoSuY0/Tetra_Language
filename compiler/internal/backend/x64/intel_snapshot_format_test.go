package x64

import (
	"bytes"
	"strings"
	"testing"
)

func TestIntelCPUIDSnapshotFormatV1RoundTripsCanonicalEvidence(t *testing.T) {
	snapshot := testIntelCPUIDSnapshotFormatV1()
	raw, err := MarshalIntelCPUIDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot: %v", err)
	}
	if !bytes.Contains(
		raw,
		[]byte(`"schema_version":"tetra.intel_cpuid_snapshot.v1"`),
	) {
		t.Fatalf("Intel CPUID snapshot JSON lacks schema: %s", raw)
	}
	decoded, err := ParseIntelCPUIDSnapshot(raw)
	if err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot: %v", err)
	}
	if decoded != snapshot {
		t.Fatalf("decoded snapshot = %#v, want %#v", decoded, snapshot)
	}
	reencoded, err := MarshalIntelCPUIDSnapshot(decoded)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot(decoded): %v", err)
	}
	if !bytes.Equal(reencoded, raw) {
		t.Fatalf("snapshot encoding is not canonical:\nfirst:  %s\nsecond: %s", raw, reencoded)
	}
	profile, err := ResolveIntelTargetProfile(decoded)
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(decoded): %v", err)
	}
	if profile.ISATier != IntelISATierAVX2 {
		t.Fatalf("decoded snapshot tier = %q, want intel_avx2", profile.ISATier)
	}
}

func TestIntelCPUIDSnapshotFormatV1RoundTripsAVX512FEvidence(t *testing.T) {
	snapshot := IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806f8,
		Leaf1ECX: cpuidLeaf1SSE41 | cpuidLeaf1XSAVE |
			cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX: cpuidLeaf1SSE2,
		Leaf7EBX: cpuidLeaf7AVX2 | cpuidLeaf7AVX512F,
		XCR0:     xcr0AVX512State,
	}
	raw, err := MarshalIntelCPUIDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot(AVX-512F): %v", err)
	}
	decoded, err := ParseIntelCPUIDSnapshot(raw)
	if err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot(AVX-512F): %v", err)
	}
	if decoded != snapshot {
		t.Fatalf("decoded AVX-512F snapshot = %#v, want %#v", decoded, snapshot)
	}
	profile, err := ResolveIntelTargetProfile(decoded)
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(AVX-512F): %v", err)
	}
	if profile.ISATier != IntelISATierAVX512F {
		t.Fatalf("decoded snapshot tier = %q, want intel_avx512f", profile.ISATier)
	}
}

func TestIntelCPUIDSnapshotFormatV1RejectsUnsafeDrift(t *testing.T) {
	valid, err := MarshalIntelCPUIDSnapshot(testIntelCPUIDSnapshotFormatV1())
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot: %v", err)
	}
	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{
			name: "oversized document",
			raw:  bytes.Repeat([]byte(" "), MaxIntelCPUIDSnapshotDocumentBytes+1),
			want: "document size",
		},
		{
			name: "non-canonical whitespace",
			raw:  append([]byte(" "), valid...),
			want: "not canonical JSON",
		},
		{
			name: "wrong schema",
			raw: bytes.Replace(
				valid,
				[]byte(IntelCPUIDSnapshotSchemaV1),
				[]byte("tetra.intel_cpuid_snapshot.v2"),
				1,
			),
			want: "schema_version",
		},
		{
			name: "unknown document field",
			raw:  append([]byte(`{"unknown":true,`), valid[1:]...),
			want: "unknown field",
		},
		{
			name: "unknown snapshot field",
			raw: bytes.Replace(
				valid,
				[]byte(`"vendor_id"`),
				[]byte(`"unknown":true,"vendor_id"`),
				1,
			),
			want: "unknown field",
		},
		{
			name: "duplicate document field",
			raw: append(
				[]byte(`{"schema_version":"tetra.intel_cpuid_snapshot.v1",`),
				valid[1:]...,
			),
			want: "duplicate JSON field \"schema_version\"",
		},
		{
			name: "duplicate snapshot field",
			raw: bytes.Replace(
				valid,
				[]byte(`"vendor_id":"GenuineIntel"`),
				[]byte(`"vendor_id":"GenuineIntel","vendor_id":"GenuineIntel"`),
				1,
			),
			want: "duplicate JSON field \"vendor_id\"",
		},
		{
			name: "trailing value",
			raw:  append(append([]byte(nil), valid...), []byte(` {}`)...),
			want: "trailing JSON value",
		},
		{
			name: "leaf evidence beyond maximum leaf",
			raw: bytes.Replace(
				valid,
				[]byte(`"max_basic_leaf":7`),
				[]byte(`"max_basic_leaf":1`),
				1,
			),
			want: "leaf 7 evidence is present but the leaf is unavailable",
		},
		{
			name: "OSXSAVE without mandatory x87 XCR0 state",
			raw: bytes.Replace(
				valid,
				[]byte(`"xcr0":7`),
				[]byte(`"xcr0":6`),
				1,
			),
			want: "OSXSAVE evidence is present without mandatory x87 XCR0 state",
		},
		{
			name: "non Intel evidence",
			raw: bytes.Replace(
				valid,
				[]byte(IntelCPUIDVendorID),
				[]byte("OtherVendor"),
				1,
			),
			want: "unsupported CPU vendor",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseIntelCPUIDSnapshot(tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ParseIntelCPUIDSnapshot error = %v, want %q", err, tc.want)
			}
		})
	}

	invalid := testIntelCPUIDSnapshotFormatV1()
	invalid.Leaf1EDX = 0
	if _, err := MarshalIntelCPUIDSnapshot(invalid); err == nil ||
		!strings.Contains(err.Error(), "baseline feature sse2") {
		t.Fatalf("MarshalIntelCPUIDSnapshot invalid evidence error = %v", err)
	}
}

func testIntelCPUIDSnapshotFormatV1() IntelCPUIDSnapshot {
	return IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     cpuidLeaf1SSE41 | cpuidLeaf1XSAVE | cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX:     cpuidLeaf1SSE2,
		Leaf7EBX:     cpuidLeaf7AVX2,
		XCR0:         xcr0AVXState,
	}
}
