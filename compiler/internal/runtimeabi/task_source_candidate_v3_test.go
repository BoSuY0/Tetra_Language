package runtimeabi

import "testing"

func TestTaskSourceCandidateV3RecoverableStatusIsClosed(t *testing.T) {
	for _, tc := range []struct {
		code   MemoryRuntimeV2StatusCode
		detail uint32
		valid  bool
	}{
		{MemoryRuntimeV2StatusResourceExhausted, 0, true},
		{MemoryRuntimeV2StatusBudgetExceeded, 0, true},
		{MemoryRuntimeV2StatusOSError, 12, true},
		{MemoryRuntimeV2StatusOSError, 0, false},
		{MemoryRuntimeV2StatusOSError, 1 << 31, false},
		{MemoryRuntimeV2StatusResourceExhausted, 1, false},
		{MemoryRuntimeV2StatusBudgetExceeded, 1, false},
		{MemoryRuntimeV2StatusOK, 0, false},
		{MemoryRuntimeV2StatusStaleHandle, 0, false},
		{MemoryRuntimeV2StatusDomainMismatch, 0, false},
		{MemoryRuntimeV2StatusBusy, 0, false},
		{MemoryRuntimeV2StatusCode(99), 0, false},
	} {
		err := ValidateTaskSourceBuildFailureV3(PackMemoryRuntimeV2Status(tc.code, tc.detail))
		if (err == nil) != tc.valid {
			t.Fatalf("code=%d detail=%d: %v", tc.code, tc.detail, err)
		}
	}
	if TaskSourceCandidateBytesV3 != 128 || TaskSourceCandidateVersionV3 != 3 ||
		TaskSourceCandidateLayoutDigestV3() == ([32]byte{}) {
		t.Fatal("candidate identity is absent")
	}
}
