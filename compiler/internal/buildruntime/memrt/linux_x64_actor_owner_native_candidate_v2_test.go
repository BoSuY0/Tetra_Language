package memrt

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64ActorOwnerNativeCandidateV2ActualSuccessorLiteral(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64ActorOwnerNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinuxX64ActorOwnerNativeCandidateV2(identity, bindings, object); err != nil {
		t.Fatal(err)
	}
	integrated, _ := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	parent, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok || parent == integrated.SuccessorDigest {
		t.Fatal("distinct integrated successor absent")
	}
	if len(object.Symbols) != 3 {
		t.Fatal("owner operation set differs")
	}
	for _, test := range []struct {
		name   string
		params int
	}{
		{ActorRuntimeNativeDomainOpenSymbolV2, 8},
		{ActorTaskNativeTypedOwnerBindSymbolV2, 2},
		{ActorRuntimeNativeDomainCloseSymbolV2, 5},
	} {
		body := actorNativeSymbolCodeForTestV2(t, object, test.name)
		for word := 0; word < 4; word++ {
			literal := make([]byte, 10)
			literal[0], literal[1] = 0x48, 0xba // actual emitted mov rdx,imm64
			binary.LittleEndian.PutUint64(
				literal[2:],
				binary.LittleEndian.Uint64(integrated.SuccessorDigest[word*8:]),
			)
			if !bytes.Contains(body, literal) {
				t.Fatalf("successor literal word absent: %s/%d", test.name, word)
			}
		}
	}
	wantReturns := map[string]bool{
		"__rtm_actor_runtime_domain_open_return_v3":   false,
		"__rtm_actor_task_typed_owner_bind_return_v3": false,
		"__rtm_actor_runtime_domain_close_return_v3":  false,
	}
	bridge, descriptor, root := false, false, false
	for _, reloc := range object.Relocs {
		if _, present := wantReturns[reloc.Name]; present {
			wantReturns[reloc.Name] = true
		}
		bridge = bridge || reloc.Name == ActorRuntimeNativeBridgeSourceSymbolV2
		descriptor = descriptor || reloc.Name == ActorTaskNativeBindDescriptorSymbolV2
		root = root || reloc.Name == runtimeabi.MemoryActorChildRootSlotV1Symbol
	}
	for name, present := range wantReturns {
		if !present {
			t.Fatalf("actual bootstrap CALL return absent: %s", name)
		}
	}
	if !bridge || !descriptor || !root {
		t.Fatal("fixed source/provider origins absent")
	}
}

func TestLinuxX64ActorOwnerNativeCandidateV2RejectsOriginAndRollbackSubstitution(t *testing.T) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	original, err := BuildLinuxX64ActorOwnerNativeCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{
			"parent-call",
			func(o *tobj.Object) { o.Relocs[0].Name = "__rtm_actor_runtime_domain_open_return_v2" },
		},
		{"unowned-descriptor", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == ActorTaskNativeBindDescriptorSymbolV2 {
					o.Relocs[index].Name = ActorRuntimeNativeBridgeSourceSymbolV2
					return
				}
			}
			t.Fatal("descriptor origin absent")
		}},
		{"unowned-source", func(o *tobj.Object) {
			for index := range o.Relocs {
				if o.Relocs[index].Name == ActorRuntimeNativeBridgeSourceSymbolV2 {
					o.Relocs[index].Addend = 8
					return
				}
			}
			t.Fatal("bridge origin absent")
		}},
		{"close-generation-body", func(o *tobj.Object) {
			start := o.Symbols[2].Offset
			o.Code[start] ^= 1
		}},
		{"close-abi", func(o *tobj.Object) { o.Symbols[2].ParamSlots = 1 }},
		{"binder-digest", func(o *tobj.Object) { o.Symbols[1].ContractDigest[0] ^= 1 }},
		{"lifecycle-authority", func(o *tobj.Object) { o.BSSAlign = 64 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := actorNativeCopyObjectForTestV2(t, original)
			test.mutate(candidate)
			if err := ValidateLinuxX64ActorOwnerNativeCandidateV2(
				identity,
				bindings,
				candidate,
			); err == nil {
				t.Fatal("substituted native owner constructor accepted")
			}
		})
	}
	if _, err := BuildLinuxX64ActorOwnerNativeCandidateV2(nil, bindings); err == nil {
		t.Fatal("owner constructor accepted missing successor identity")
	}
	if err := ValidateLinuxX64ActorOwnerNativeCandidateV2(identity, bindings, nil); err == nil {
		t.Fatal("owner validator accepted absent bytes")
	}
}
