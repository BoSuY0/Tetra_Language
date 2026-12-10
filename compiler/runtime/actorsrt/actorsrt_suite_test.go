package actorsrt

import (
	"bytes"
	"testing"
)

func TestLinuxActorSchedulerDisablesHugePagesBeforePublishingTables(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main"})
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatal("missing Linux Actor runtime entry")
	}
	mmap := bytes.Index(entry, []byte{0xb8, 9, 0, 0, 0, 0x0f, 0x05})
	advice := bytes.Index(entry, []byte{
		0x48, 0x89, 0xc7, // mov rdi, rax: unpublished mapping
		0xba, 15, 0, 0, 0, // mov edx, MADV_NOHUGEPAGE
		0xb8, 28, 0, 0, 0, 0x0f, 0x05, // madvise
	})
	publish := bytes.Index(entry, []byte{0x49, 0x89, 0xc7}) // mov r15, rax
	if mmap < 0 || advice <= mmap || publish <= advice {
		t.Fatalf("scheduler startup order: mmap=%d advice=%d publish=%d", mmap, advice, publish)
	}
}

func TestLinuxActorSchedulerSwitchPivotsShadowStack(t *testing.T) {
	object, err := BuildLinuxX64([]string{"main"})
	if err != nil {
		t.Fatal(err)
	}
	start := -1
	end := len(object.Code)
	for _, symbol := range object.Symbols {
		if symbol.Name == "__tetra_switch_to" {
			start = int(symbol.Offset)
		}
	}
	if start < 0 {
		t.Fatal("linux Actor runtime is missing __tetra_switch_to")
	}
	for _, symbol := range object.Symbols {
		offset := int(symbol.Offset)
		if offset > start && offset < end {
			end = offset
		}
	}
	switchCode := object.Code[start:end]
	pivot := []byte{
		0xf3, 0x0f, 0x01, 0x2a, // RSTORSSP [rdx]
		0xf3, 0x0f, 0x01, 0xea, // SAVEPREVSSP
	}
	if bytes.Count(switchCode, pivot) != 1 {
		t.Fatal("linux Actor scheduler switch lacks one exact shadow-stack pivot")
	}
	if !bytes.Contains(switchCode, []byte{0xf3, 0x48, 0x0f, 0x1e, 0xc8}) {
		t.Fatal("linux Actor scheduler switch does not save the outgoing SSP")
	}
	if bytes.Contains(switchCode, []byte{0x41, 0x57}) ||
		bytes.Contains(switchCode, []byte{0x41, 0x5f}) {
		t.Fatal("linux Actor scheduler switch stores unauthenticated r15")
	}
}

func TestLinuxOrdinaryDynamicActorRuntimeIsExplicitCETNonclaim(t *testing.T) {
	object, err := BuildLinuxX64OrdinaryDynamic([]string{"main"})
	if err != nil {
		t.Fatal(err)
	}
	pivot := []byte{
		0xf3, 0x0f, 0x01, 0x2a, // RSTORSSP [rdx]
		0xf3, 0x0f, 0x01, 0xea, // SAVEPREVSSP
	}
	if bytes.Contains(object.Code, pivot) {
		t.Fatal("ordinary dynamic Actor runtime emitted a production CET pivot")
	}
	if object.RequirementProfile != nil {
		t.Fatalf("ordinary dynamic Actor runtime acquired requirements: %#v", object.RequirementProfile)
	}
}
