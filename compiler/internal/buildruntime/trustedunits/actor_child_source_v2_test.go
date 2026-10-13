package trustedunits

import (
	"encoding/hex"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorChildSourceV2KernelDigestRolesFailClosed(t *testing.T) {
	terminal, ok := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKernelScopeV1,
	)
	if !ok || terminal.Extent != 2_113_536 || terminal.Kind != 5 ||
		hex.EncodeToString(terminal.LayoutDigest[:]) !=
			"377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af" {
		t.Fatal("terminal rank-5 descriptor changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	var producer [32]byte
	var count int
	for _, row := range profile.Rows {
		if row.Kind == tobj.ObjectContractKernelCombinedV1 {
			producer, count = row.Digest, count+1
		}
	}
	if count != 1 || producer != runtimeabi.ExecutionKernelCombinedDigestBytesV1() ||
		producer == terminal.LayoutDigest {
		t.Fatal("current Kernel TOBJ and terminal digest roles are not distinct")
	}
	if _, err := actorKernelScopeContractV2(terminal, profile); err == nil ||
		!strings.Contains(err.Error(), "identity is unproved") {
		t.Fatalf("mismatched real producer was admitted: %v", err)
	}
	// Replacing the terminal's 377b... identity with the real 6051...
	// producer digest is not a solution. The source is independently fixed.
	substituted := terminal
	substituted.LayoutDigest = producer
	if _, err := actorKernelScopeContractV2(substituted, profile); err == nil ||
		!strings.Contains(err.Error(), "substituted") {
		t.Fatalf("other real digest substituted terminal identity: %v", err)
	}
	if object, err := BuildActorKernelScopeSourceObjectV2(); err == nil ||
		object != nil || !strings.Contains(err.Error(), "identity is unproved") {
		t.Fatalf("public kind-5 constructor did not fail closed: object=%v err=%v", object, err)
	}
}
