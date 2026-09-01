package x64_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

func TestIntelFeatureProofRejectsMutationOutsideBackendPackage(t *testing.T) {
	profile, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1 << 19,
		Leaf1EDX:     1 << 26,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}

	mutated := profile.CodegenTargetFeatures()
	mutated.Features = append(mutated.Features, x64.TargetFeatureAVX2)
	opt := x64.CodegenOptions{RegisterWidthBits: 64, TargetFeatures: mutated}
	if _, err := opt.EffectiveTargetFeatures(); err == nil ||
		!strings.Contains(err.Error(), "validated Intel profile") {
		t.Fatalf("mutated Intel feature proof error = %v", err)
	}

	profile.TargetFeatures = mutated
	profile.ISATier = x64.IntelISATierAVX2
	if _, err := x64.NewIntelCodegenPolicy(profile, x64.IntelISATierAVX2); err == nil {
		t.Fatal("mutated Intel profile enabled AVX2 codegen")
	}
}

func TestIntelFullProfileProofRejectsIdentityAndEvidenceMutation(t *testing.T) {
	profile, err := x64.ResolveIntelTargetProfile(x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*x64.IntelTargetProfile)
	}{
		{name: "vendor", mutate: func(p *x64.IntelTargetProfile) { p.VendorID = "ForgedVendor" }},
		{name: "family", mutate: func(p *x64.IntelTargetProfile) { p.Family++ }},
		{name: "model", mutate: func(p *x64.IntelTargetProfile) { p.Model++ }},
		{name: "stepping", mutate: func(p *x64.IntelTargetProfile) { p.Stepping++ }},
		{name: "max basic leaf", mutate: func(p *x64.IntelTargetProfile) { p.MaxBasicLeaf++ }},
		{name: "AVX state", mutate: func(p *x64.IntelTargetProfile) { p.AVXStateEnabled = false }},
		{name: "AVX2 hardware", mutate: func(p *x64.IntelTargetProfile) { p.HardwareHasAVX2 = false }},
		{name: "AVX-512 state", mutate: func(p *x64.IntelTargetProfile) { p.AVX512StateEnabled = true }},
		{name: "AVX-512F hardware", mutate: func(p *x64.IntelTargetProfile) {
			p.HardwareHasAVX512F = true
		}},
		{name: "ISA tier", mutate: func(p *x64.IntelTargetProfile) { p.ISATier = x64.IntelISATierSSE41 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mutated := profile
			tc.mutate(&mutated)
			if _, err := mutated.SupportsISATier(x64.IntelISATierAVX2); err == nil ||
				!strings.Contains(err.Error(), "full-profile proof") {
				t.Fatalf("mutated profile validation error = %v", err)
			}
			if _, err := x64.NewIntelCodegenPolicy(
				mutated,
				x64.IntelISATierAVX2,
			); err == nil || !strings.Contains(err.Error(), "full-profile proof") {
				t.Fatalf("mutated profile policy error = %v", err)
			}
		})
	}
}

func TestSerializedIntelProfileRequiresSnapshotRevalidation(t *testing.T) {
	snapshot := x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	}
	profile, err := x64.ResolveIntelTargetProfile(snapshot)
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}

	profileJSON, err := json.Marshal(profile)
	if err != nil {
		t.Fatalf("json.Marshal(profile): %v", err)
	}
	var decodedProfile x64.IntelTargetProfile
	if err := json.Unmarshal(profileJSON, &decodedProfile); err != nil {
		t.Fatalf("json.Unmarshal(profile): %v", err)
	}
	if _, err := x64.NewIntelCodegenPolicy(
		decodedProfile,
		x64.IntelISATierAVX2,
	); err == nil {
		t.Fatal("serialized derived profile retained trusted codegen provenance")
	}

	snapshotJSON, err := x64.MarshalIntelCPUIDSnapshot(snapshot)
	if err != nil {
		t.Fatalf("MarshalIntelCPUIDSnapshot: %v", err)
	}
	decodedSnapshot, err := x64.ParseIntelCPUIDSnapshot(snapshotJSON)
	if err != nil {
		t.Fatalf("ParseIntelCPUIDSnapshot: %v", err)
	}
	revalidated, err := x64.ResolveIntelTargetProfile(decodedSnapshot)
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(decoded snapshot): %v", err)
	}
	if _, err := x64.NewIntelCodegenPolicy(
		revalidated,
		x64.IntelISATierAVX2,
	); err != nil {
		t.Fatalf("NewIntelCodegenPolicy(revalidated snapshot): %v", err)
	}
}
