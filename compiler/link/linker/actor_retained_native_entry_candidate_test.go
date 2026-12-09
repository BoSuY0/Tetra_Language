package linker

import "testing"

func TestActorRetainedNativeEntrySourceV3ReplaysAndBreaksViewAliases(t *testing.T) {
	source, err := BuildActorRetainedNativeEntrySourceV3()
	if err != nil {
		t.Fatal(err)
	}
	facts, err := source.FactsV3()
	if err != nil {
		t.Fatal(err)
	}
	if facts.FrameBytes != 1152 || facts.FrameAlignment != 64 || facts.EnterCallAt <= 0 ||
		facts.CaptureCallAt <= facts.PreflightAt || facts.AdmissionDenyAt+4 != len(facts.Code) ||
		facts.KernelInitCallAt != -1 || facts.OriginalKernelInitAt != facts.PostAttachEdgeAt ||
		facts.AttachAt != facts.OriginalDenyAt+4 || facts.ChildrenCallAt <= facts.PostAttachAt {
		t.Fatal("actual entry source geometry absent")
	}
	facts.Code[0] ^= 1
	facts.CaptureCallAt++
	if err := source.VerifyV3(); err != nil {
		t.Fatal("detached source view aliases owner", err)
	}
	source.entry.code[0] ^= 1
	if err := source.VerifyV3(); err == nil {
		t.Fatal("changed source owner accepted")
	}
	if _, err := source.FactsV3(); err == nil {
		t.Fatal("changed source yielded facts")
	}
}

func TestActorRetainedNativeEntrySourceV3NilRefuses(t *testing.T) {
	var source *ActorRetainedNativeEntrySourceV3
	if source.VerifyV3() == nil {
		t.Fatal("nil source accepted")
	}
	if _, err := source.FactsV3(); err == nil {
		t.Fatal("nil source yielded facts")
	}
}
