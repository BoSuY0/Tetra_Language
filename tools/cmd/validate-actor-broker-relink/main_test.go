package main

import (
	"strings"
	"testing"
)

func TestSelectedELFClosureAcceptsStaticPIE(t *testing.T) {
	closure := validImageClosure()
	if err := validateImageClosure(closure); err != nil {
		t.Fatal(err)
	}
}

func TestSelectedELFClosureRejectsDynamicDependency(t *testing.T) {
	closure := validImageClosure()
	closure.DynamicTags = []string{"DT_NEEDED"}
	if err := validateImageClosure(closure); err == nil ||
		!strings.Contains(err.Error(), "dynamic") {
		t.Fatalf("dynamic dependency error = %v", err)
	}
}

func TestSelectedELFClosureRejectsUnprovedCodeMember(t *testing.T) {
	closure := validImageClosure()
	closure.SelectedObjects[0].SHSTK = false
	if err := validateImageClosure(closure); err == nil ||
		!strings.Contains(err.Error(), "SHSTK") {
		t.Fatalf("missing SHSTK error = %v", err)
	}
}

func TestSelectedELFRelinkMutationIsNoteOnly(t *testing.T) {
	baseline, mutation := validRelinkPair()
	if err := validateRelinkMutation(baseline, mutation); err != nil {
		t.Fatal(err)
	}
}

func TestSelectedELFRelinkRejectsExecutableChange(t *testing.T) {
	baseline, mutation := validRelinkPair()
	mutation.TextSHA256 = fakeDigest("f")
	if err := validateRelinkMutation(baseline, mutation); err == nil ||
		!strings.Contains(err.Error(), "executable") {
		t.Fatalf("escaped mutation error = %v", err)
	}
}

func TestSelectedELFRelinkRejectsPropertyNoteRepair(t *testing.T) {
	baseline, mutation := validRelinkPair()
	mutation.PropertyNoteSHA256 = fakeDigest("e")
	if err := validateRelinkMutation(baseline, mutation); err == nil ||
		!strings.Contains(err.Error(), "property") {
		t.Fatalf("property-note repair error = %v", err)
	}
}

func validImageClosure() imageClosure {
	return imageClosure{
		ELFType:     "ET_DYN",
		HasInterp:   false,
		DynamicTags: nil,
		SelectedObjects: []selectedObject{
			{
				Ordinal: 0,
				Name:    "raw_entry.o",
				SHA256:  fakeDigest("a"),
				Code:    true,
				SHSTK:   true,
			},
			{
				Ordinal: 1,
				Name:    "arena.o",
				SHA256:  fakeDigest("b"),
				Code:    true,
				SHSTK:   true,
			},
		},
		RelinkNote: "TETRA_RELINK_LIVENESS_V1=0",
		Status:     "PASS",
	}
}

func validRelinkPair() (relinkObservation, relinkObservation) {
	baseline := relinkObservation{
		CleanRoot:             "/clean/root-a",
		SourceSHA256:          fakeDigest("1"),
		ObjectSHA256:          fakeDigest("2"),
		NoteSHA256:            fakeDigest("3"),
		LinkMapRowSHA256:      fakeDigest("4"),
		ImageSHA256:           fakeDigest("5"),
		TextSHA256:            fakeDigest("6"),
		ExecutableRelocSHA256: fakeDigest("7"),
		RuntimeOutputSHA256:   fakeDigest("8"),
		PropertyNoteSHA256:    fakeDigest("9"),
		RelinkNote:            "TETRA_RELINK_LIVENESS_V1=0",
		PriorArtifactCount:    0,
		NamedSourceOpened:     true,
	}
	mutation := baseline
	mutation.CleanRoot = "/clean/root-b"
	mutation.SourceSHA256 = fakeDigest("a")
	mutation.ObjectSHA256 = fakeDigest("b")
	mutation.NoteSHA256 = fakeDigest("c")
	mutation.LinkMapRowSHA256 = fakeDigest("d")
	mutation.ImageSHA256 = fakeDigest("e")
	mutation.RelinkNote = "TETRA_RELINK_LIVENESS_V1=1"
	return baseline, mutation
}

func fakeDigest(value string) string {
	return strings.Repeat(value, 64)
}
