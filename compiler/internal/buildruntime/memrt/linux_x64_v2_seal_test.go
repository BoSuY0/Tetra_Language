package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64SealConstantsMatchLeaves(t *testing.T) {
	// The terminal tuple is pinned by the control-seal receipt row.
	if linuxX64MemoryLifecycleControlSealed != 0x1000c ||
		linuxX64MemoryLifecycleStateSealed != 12 {
		t.Fatalf("SEALED_NONE1 = %#x", linuxX64MemoryLifecycleControlSealed)
	}
	states := lifecycleLeafLineForTest(t, "authority_state")
	for _, want := range []string{
		"ROOT_GONE9", "EXTERNAL_TEARDOWN10", "EVIDENCE11", "SEALED12",
	} {
		if !strings.Contains(states, "|"+want) {
			t.Fatalf("authority_state leaf row lacks %s: %q", want, states)
		}
	}
	receipt := lifecycleLeafLineForTest(t, "control_seal_receipt")
	if !strings.Contains(receipt, "terminal_control_u64_exact_0x000000000001000c_SEALED_NONE1@24") ||
		!strings.Contains(receipt, "control_page_extent_u64_4096@40") {
		t.Fatalf("control_seal_receipt leaf row = %q", receipt)
	}
	profile := lifecycleLeafLineForTest(t, "control_seal_profile")
	if !strings.Contains(profile, "ordinary_or_standalone_explicit_DISABLED_sink_no_write") {
		t.Fatalf("control_seal_profile leaf row = %q", profile)
	}
	postRoot := lifecycleLeafLineForTest(t, "post_root")
	for _, want := range []string{
		"release_full_control_CAS_to_EXTERNAL_TEARDOWN_COORDINATOR1_before_any_external_progress" +
			"_or_syscall_even_entry_count0",
		"release_full_control_CAS_to_EVIDENCE_EVIDENCE1",
		"verify_two_identical_snapshots_then_release_full_control_CAS_to_SEALED_NONE1",
		"mprotect_whole_control_page_PROT_READ_once_then_rehash_control4096_evidence4096" +
			"_plan_extent528384",
		"DISABLED_profile_no_write",
	} {
		if !strings.Contains(postRoot, want) {
			t.Fatalf("post_root leaf row lacks %q", want)
		}
	}
	if linuxX64MemoryEvidenceSequenceComplete != linuxX64MemoryEvidenceSequenceFrozen+2 ||
		linuxX64MemoryEvidenceSequenceComplete%2 != 0 {
		t.Fatalf("COMPLETE sequence = %d", linuxX64MemoryEvidenceSequenceComplete)
	}
	// Return address plus six pushes plus the frame keep rsp 16-byte aligned;
	// every digest slot and the progress record fit in the frame.
	if (8+6*8+sealFrameBytes)%16 != 0 ||
		sealFrameProgress+linuxX64MemoryExternalProgressBytes > sealFrameBytes ||
		sealFrameDigestC+32 > sealFrameProgress || sealFrameProgress > 127 {
		t.Fatalf("seal frame = %d bytes", sealFrameBytes)
	}
	if linuxX64MemoryLifecycleControlPageBytes != 4096 ||
		linuxX64MemoryLifecycleEvidencePageBytes != 4096 ||
		linuxX64MemoryLifecyclePlanPageBytes != 528384 {
		t.Fatal("sealed extents diverged from the post_root row")
	}
}

func TestLinuxX64SealCoordinatorIsInFullObject(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	found := false
	for _, symbol := range full.Symbols {
		if symbol.Name != linuxX64MemorySealCoordinatorSymbol {
			continue
		}
		found = true
		if !symbol.HasSignature || symbol.ReturnSlots != 1 || symbol.ParamSlots != 0 {
			t.Fatalf("seal coordinator symbol = %+v", symbol)
		}
	}
	if !found {
		t.Fatal("seal coordinator symbol is not exported by the full object")
	}
	message := runtimeabi.MemoryRuntimeV2LifecycleSealFatalMessage
	if !strings.Contains(string(full.Code), message) {
		t.Fatal("seal coordinator does not carry the MEMRT2014 diagnostic")
	}
}
