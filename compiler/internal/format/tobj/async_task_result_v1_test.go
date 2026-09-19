package tobj

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestAsyncIRBindsExactTaskResultContractIntoTOBJv10(t *testing.T) {
	profile, err := DeriveObjectRequirementsV1("linux-x64", []ir.IRFunc{{
		Name: "app.async",
		Instrs: []ir.IRInstr{{
			Kind:            ir.IRCall,
			RequirementUses: ir.IRRequirementTaskResultV1,
		}},
	}})
	if err != nil {
		t.Fatalf("derive async requirement profile: %v", err)
	}
	if !profile.HasRequirement(ObjectRequirementTaskResultV1) ||
		!profile.HasRow(ObjectContractTaskResultHeaderV1) {
		t.Fatalf("async requirement profile omitted Task-result identity: %#v", profile)
	}
	const want = "sha256:591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa"
	found := false
	for _, row := range profile.Rows {
		if row.Kind == ObjectContractTaskResultHeaderV1 {
			found = true
			if got := FormatContractDigest(row.Digest); got != want {
				t.Fatalf("Task-result TOBJ row = %q, want %q", got, want)
			}
		}
	}
	if !found {
		t.Fatal("Task-result TOBJ row is absent")
	}

	object := &Object{
		Target: "linux-x64", Module: "app.async", RequirementProfile: &profile,
		Code:    []byte{0xc3},
		Symbols: []Symbol{{Name: "app.async", Section: SymbolSectionCodeV1}},
	}
	wire, err := MarshalObject(object)
	if err != nil {
		t.Fatalf("marshal TOBJ v10: %v", err)
	}
	parsed, err := ParseObject(wire)
	if err != nil {
		t.Fatalf("parse TOBJ v10: %v", err)
	}
	if parsed.WireVersion() != 10 || parsed.RequirementProfile == nil ||
		!parsed.RequirementProfile.HasRequirement(ObjectRequirementTaskResultV1) {
		t.Fatalf("TOBJ v10 round trip lost Task-result identity: %#v", parsed)
	}

	for name, mutate := range map[string]func(*ObjectRequirementProfileV1){
		"missing row": func(value *ObjectRequirementProfileV1) {
			for index, row := range value.Rows {
				if row.Kind == ObjectContractTaskResultHeaderV1 {
					value.Rows = append(value.Rows[:index:index], value.Rows[index+1:]...)
					return
				}
			}
		},
		"tampered row": func(value *ObjectRequirementProfileV1) {
			for index := range value.Rows {
				if value.Rows[index].Kind == ObjectContractTaskResultHeaderV1 {
					value.Rows[index].Digest[0] ^= 0xff
					return
				}
			}
		},
		"missing bit": func(value *ObjectRequirementProfileV1) {
			value.Requirements &^= ObjectRequirementTaskResultV1
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := CloneObjectRequirementProfileV1(profile)
			mutate(&bad)
			if err := ValidateObjectRequirementProfileV1(bad); err == nil {
				t.Fatalf("accepted %s Task-result contract profile", name)
			}
		})
	}

	stale := *object
	stale.Version = 7
	if _, err := MarshalObject(&stale); err == nil ||
		!strings.Contains(err.Error(), StaleObjectRebuildRequiredDiagnosticV1) {
		t.Fatalf("TOBJ v7 error = %v, want stable rebuild diagnostic", err)
	}
}
