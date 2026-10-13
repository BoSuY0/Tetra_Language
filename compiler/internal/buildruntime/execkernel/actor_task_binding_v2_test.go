package execkernel

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

func TestActorTaskBindingV2ExplicitSelectionPreservesV1(t *testing.T) {
	program := actorTaskBindingProgramV2(t, true)
	legacy, err := SelectKernelMemrtBindingV1("linux-x64", []*tobj.Object{program}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, object := range legacy {
		for _, symbol := range object.Symbols {
			if symbol.Name == trustedunits.ActorRuntimeRootBootstrapSymbolV2 ||
				symbol.Name == trustedunits.ActorTaskOwnerBootstrapSymbolV2 ||
				symbol.Name == KernelTicketArenaBootstrapSymbolV2 {
				t.Fatal("default V1 selection included a successor producer")
			}
		}
	}
	selected, err := SelectKernelMemrtBindingActorTaskV2(
		"linux-x64", []*tobj.Object{program}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != len(legacy)+3 {
		t.Fatalf("successor object count = %d, want %d", len(selected), len(legacy)+3)
	}
	for index := range legacy {
		want, err := tobj.MarshalObject(legacy[index])
		if err != nil {
			t.Fatal(err)
		}
		got, err := tobj.MarshalObject(selected[index])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("V1 object %d changed under explicit successor selection", index)
		}
	}
	if err := ValidateKernelMemrtBindingActorTaskV2(selected); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []struct {
		name string
		edit func([]*tobj.Object)
	}{
		{"missing-stage", func(objects []*tobj.Object) { objects[len(objects)-3] = nil }},
		{"missing-actor", func(objects []*tobj.Object) { objects[len(objects)-2] = nil }},
		{"missing-ticket", func(objects []*tobj.Object) { objects[len(objects)-1] = nil }},
		{
			"duplicate-stage",
			func(objects []*tobj.Object) { objects[len(objects)-2] = objects[len(objects)-3] },
		},
		{"changed-ticket-extent", func(objects []*tobj.Object) {
			copyObject := *objects[len(objects)-1]
			copyObject.BSSBytes -= 4096
			objects[len(objects)-1] = &copyObject
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := append([]*tobj.Object(nil), selected...)
			mutation.edit(changed)
			if ValidateKernelMemrtBindingActorTaskV2(changed) == nil {
				t.Fatal("incomplete or substituted successor set was accepted")
			}
		})
	}
}

func TestActorTaskBindingV2RejectsAbsentOrdinaryActorRequirement(t *testing.T) {
	program := actorTaskBindingProgramV2(t, false)
	if _, err := SelectKernelMemrtBindingActorTaskV2(
		"linux-x64", []*tobj.Object{program}, nil,
	); err == nil {
		t.Fatal("selected Actor successor without an ordinary Actor requirement")
	}
	if _, err := SelectKernelMemrtBindingActorTaskV2(
		"other", []*tobj.Object{actorTaskBindingProgramV2(t, true)}, nil,
	); err == nil {
		t.Fatal("selected Actor successor for a non-Linux-x64 target")
	}
}

func actorTaskBindingProgramV2(t *testing.T, actor bool) *tobj.Object {
	t.Helper()
	requirements := tobj.ObjectRequirementKernelMemrtV1
	if actor {
		requirements |= tobj.ObjectRequirementOwnerActorTaskV1
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "actor-task-binding-v2-test-program",
		RequirementProfile: &profile,
		Code:               []byte{0xc3},
		Symbols: []tobj.Symbol{
			{Name: "actor_task_binding_v2_test_main", Section: tobj.SymbolSectionCodeV1},
		},
	}
}
