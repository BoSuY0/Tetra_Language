package buildplan

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestEffectiveWorkerCount(t *testing.T) {
	tests := []struct {
		name      string
		requested int
		maxJobs   int
		fallback  int
		want      int
	}{
		{name: "uses requested jobs", requested: 2, maxJobs: 5, fallback: 8, want: 2},
		{
			name:      "defaults from fallback",
			requested: 0,
			maxJobs:   5,
			fallback:  8,
			want:      5,
		},
		{name: "floors fallback", requested: 0, maxJobs: 5, fallback: 0, want: 1},
		{
			name:      "caps requested at pending jobs",
			requested: 8,
			maxJobs:   3,
			fallback:  8,
			want:      3,
		},
		{
			name:      "zero pending jobs stays zero",
			requested: 8,
			maxJobs:   0,
			fallback:  8,
			want:      0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EffectiveWorkerCount(tt.requested, tt.maxJobs, tt.fallback)
			if got != tt.want {
				t.Fatalf(
					"EffectiveWorkerCount(%d, %d, %d) = %d, want %d",
					tt.requested,
					tt.maxJobs,
					tt.fallback,
					got,
					tt.want,
				)
			}
		})
	}
}

func TestEffectiveWorkerDecisionHonorsMemoryBudget(t *testing.T) {
	decision := EffectiveWorkerDecision(
		4,
		6,
		8,
		128*1024*1024,
		256*1024*1024,
	)
	if decision.Count != 1 {
		t.Fatalf("Count = %d, want 1; reason=%s", decision.Count, decision.Reason)
	}
	if decision.Reason == "" {
		t.Fatalf("Reason is empty")
	}
}

func TestEffectiveWorkerDecisionKeepsRequestedWhenBudgetAllows(t *testing.T) {
	decision := EffectiveWorkerDecision(
		3,
		6,
		8,
		1024*1024*1024,
		256*1024*1024,
	)
	if decision.Count != 3 {
		t.Fatalf("Count = %d, want 3; reason=%s", decision.Count, decision.Reason)
	}
}

func TestApplyModuleObjectMetadata(t *testing.T) {
	var srcHash [32]byte
	srcHash[0] = 0x11
	var depHash [32]byte
	depHash[0] = 0x22
	profile, err := tobj.DeriveObjectRequirementsV1("linux-x64", nil)
	if err != nil {
		t.Fatalf("derive requirement profile: %v", err)
	}

	obj := &tobj.Object{}
	if err := ApplyModuleObjectMetadata(obj, ModuleObjectMetadata{
		Target:               "linux-x64",
		Module:               "app.main",
		CompilerVersion:      "test-version",
		PublicAPIHash:        "api-hash",
		MemoryPlanSchema:     tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:     "memory-plan:sha256:abc",
		MemoryLoweringSchema: tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest: "lowering:sha256:def",
		RequirementProfile:   &profile,
		SrcHash:              srcHash,
		WorldSigHash:         depHash,
	}); err != nil {
		t.Fatalf("ApplyModuleObjectMetadata: %v", err)
	}

	if obj.Target != "linux-x64" || obj.Module != "app.main" {
		t.Fatalf("identity = (%q, %q), want linux-x64/app.main", obj.Target, obj.Module)
	}
	if obj.CompilerVersion != "test-version" || obj.PublicAPIHash != "api-hash" {
		t.Fatalf(
			"metadata = (%q, %q), want test-version/api-hash",
			obj.CompilerVersion,
			obj.PublicAPIHash,
		)
	}
	if obj.MemoryPlanSchema != tobj.MemoryPlanSchemaV2 ||
		obj.MemoryPlanDigest != "memory-plan:sha256:abc" ||
		obj.MemoryLoweringSchema != tobj.MemoryLoweringSchemaV2 ||
		obj.MemoryLoweringDigest != "lowering:sha256:def" {
		t.Fatalf("memory metadata was not applied: %#v", obj)
	}
	if obj.SrcHash != srcHash || obj.WorldSigHash != depHash {
		t.Fatalf("hash metadata was not applied")
	}
	if obj.RequirementProfile == nil ||
		obj.RequirementProfile.Schema != tobj.ObjectRequirementProfileSchemaV1 {
		t.Fatalf("typed requirement profile was not applied: %#v", obj.RequirementProfile)
	}
	profile.Rows[0].Kind = 0
	if obj.RequirementProfile.Rows[0].Kind == 0 {
		t.Fatal("typed requirement profile rows alias caller-owned storage")
	}
}

func TestApplyModuleObjectMetadataRejectsMissingOrTamperedRequirements(t *testing.T) {
	valid, err := tobj.DeriveObjectRequirementsV1("linux-x64", nil)
	if err != nil {
		t.Fatalf("derive requirement profile: %v", err)
	}
	tampered := tobj.CloneObjectRequirementProfileV1(valid)
	tampered.Rows = tampered.Rows[:len(tampered.Rows)-1]
	windows := tobj.CloneObjectRequirementProfileV1(valid)
	windows.Target = "windows-x64"

	for _, tc := range []struct {
		name    string
		obj     *tobj.Object
		profile *tobj.ObjectRequirementProfileV1
		want    string
	}{
		{name: "missing object", obj: nil, profile: &valid, want: "missing object"},
		{name: "missing profile", obj: &tobj.Object{}, want: "missing typed object requirement profile"},
		{name: "tampered rows", obj: &tobj.Object{}, profile: &tampered, want: "digest-row identity set"},
		{name: "target mismatch", obj: &tobj.Object{}, profile: &windows, want: "does not matc" +
			"h object target"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ApplyModuleObjectMetadata(tc.obj, ModuleObjectMetadata{
				Target:             "linux-x64",
				RequirementProfile: tc.profile,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ApplyModuleObjectMetadata error = %v, want %q", err, tc.want)
			}
			if tc.obj != nil && tc.obj.Target != "" {
				t.Fatalf("metadata mutated before validation failure: %#v", tc.obj)
			}
		})
	}
}
