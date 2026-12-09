package execkernel

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestKernelActorTurnV2ClosedConstructor(t *testing.T) {
	first, err := BuildKernelActorTurnCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildKernelActorTurnCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Code, second.Code) || first.PublishOffset != 0 ||
		first.ClaimOffset == 0 || first.ClaimOffset%16 != 0 ||
		first.ClaimOffset >= uint32(len(first.Code)) {
		t.Fatalf("turn Code is not deterministic or has unexpected entries: %+v", first)
	}
	if err := ValidateKernelActorTurnCodeV2(first); err != nil {
		t.Fatal(err)
	}
	// The only external transfer is the final JMP rel32 to the FATAL role.
	at := int(first.FatalRel32)
	if at != len(first.Code)-4 || first.Code[at-2] != 0xfc || first.Code[at-1] != 0xe9 ||
		binary.LittleEndian.Uint32(first.Code[at:]) != 0 {
		t.Fatalf("FATAL rel32 site is not the unresolved final JMP")
	}
	for _, mutation := range []struct {
		name string
		edit func(*KernelActorTurnCodeV2)
	}{
		{"code", func(c *KernelActorTurnCodeV2) { c.Code[c.ClaimOffset] ^= 1 }},
		{"truncated", func(c *KernelActorTurnCodeV2) { c.Code = c.Code[:len(c.Code)-1] }},
		{"publish", func(c *KernelActorTurnCodeV2) { c.PublishOffset = 16 }},
		{"claim", func(c *KernelActorTurnCodeV2) { c.ClaimOffset += 16 }},
		{"fatal", func(c *KernelActorTurnCodeV2) { c.FatalRel32-- }},
		{"patched", func(c *KernelActorTurnCodeV2) { c.Code[c.FatalRel32] = 1 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := first
			changed.Code = append([]byte(nil), first.Code...)
			mutation.edit(&changed)
			if ValidateKernelActorTurnCodeV2(changed) == nil {
				t.Fatal("substituted turn Code was accepted")
			}
		})
	}
}
