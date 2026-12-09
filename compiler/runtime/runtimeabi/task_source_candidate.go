package runtimeabi

import (
	"crypto/sha256"
	"fmt"
)

const (
	TaskSourceCandidateBytesV3        = 128
	TaskSourceCandidateVersionV3      = 3
	TaskSourceCandidateSuccessV3      = 1
	TaskSourceCandidateSourceFailedV3 = 2
	TaskSourceCandidateBuildFailedV3  = 3
	TaskSourceCandidateCancelledV3    = 4
)

// TaskSourceCandidateLayoutDigestV3 binds the private running-Task candidate.
// It is not the public transport envelope or a terminal publication permit.
func TaskSourceCandidateLayoutDigestV3() [32]byte {
	return sha256.Sum256([]byte("tetra.task.source-candidate.v3\n" +
		"bytes=128;reserve=136;version@0:u32=3;bytes@4:u32=128\n" +
		"outcome@8:u32;reserved@12:u32=0;owner-handle@16:u64;generation@24:u64\n" +
		"result-descriptor@32:bytes32;transfer-plan@64:bytes32\n" +
		"pointer@96:u64;length@104:u64;allocation-token@112:u64;detail@120:u64\n" +
		"outcomes=success1,source-failed2,construction-failed3,cancelled4\n" +
		"commit=outcome-last;public-completion=forbidden;tail@128:bytes8=zero\n"))
}

// ValidateTaskSourceBuildFailureV3 accepts only recoverable allocation failures.
// Every other raw status remains an invariant failure, never a source outcome.
func ValidateTaskSourceBuildFailureV3(word uint64) error {
	code, detail := UnpackMemoryRuntimeV2Status(word)
	switch code {
	case MemoryRuntimeV2StatusResourceExhausted, MemoryRuntimeV2StatusBudgetExceeded:
		if detail == 0 {
			return nil
		}
	case MemoryRuntimeV2StatusOSError:
		if detail != 0 && detail <= 1<<31-1 {
			return nil
		}
	}
	return fmt.Errorf("Task candidate: nonrecoverable allocation status %#x", word)
}
