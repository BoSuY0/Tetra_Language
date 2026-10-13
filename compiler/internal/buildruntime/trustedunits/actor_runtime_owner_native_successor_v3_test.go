package trustedunits

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorRuntimeOwnerNativeSuccessorV3UnboundEntryAndRealOperations(t *testing.T) {
	identity, _ := actorNativeCatalogsForTestV3(t)
	object, err := BuildActorRuntimeOwnerNativeSuccessorV3(identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorRuntimeOwnerNativeSuccessorV3(identity, object); err != nil {
		t.Fatal(err)
	}
	gate, err := ActorRuntimeOwnerNativeEntryGateV3(identity)
	if err != nil {
		t.Fatal(err)
	}
	if gate.DisplacementOffset != gate.InstructionOffset+3 ||
		!bytes.Equal(
			object.Code[gate.InstructionOffset:gate.DisplacementOffset+4],
			[]byte{0x48, 0x8d, 0x15, 0, 0, 0, 0},
		) {
		t.Fatal("ordinary source constructor bound a retained entry origin")
	}
	for _, relocation := range object.Relocs {
		if relocation.At < gate.DisplacementOffset+4 && gate.DisplacementOffset < relocation.At+4 {
			t.Fatal("entry origin can be patched by an ordinary relocation")
		}
	}
	if len(object.Data) != 224 || !bytes.Equal(object.Data, make([]byte, 224)) ||
		object.BSSBytes != 0 {
		t.Fatal("source128 and owned descriptor96 must begin virgin")
	}
	byName := make(map[string]tobj.Symbol)
	for _, symbol := range object.Symbols {
		if _, duplicate := byName[symbol.Name]; duplicate {
			t.Fatal("native source symbol ambiguous")
		}
		byName[symbol.Name] = symbol
	}
	for _, edge := range []struct{ target, returned string }{
		{"__rtm_actor_runtime_domain_open_v3", "__rtm_actor_runtime_domain_open_return_v3"},
		{"__rtm_actor_task_typed_owner_bind_v3", "__rtm_actor_task_typed_owner_bind_return_v3"},
		{"__rtm_actor_runtime_domain_close_v3", "__rtm_actor_runtime_domain_close_return_v3"},
	} {
		var count int
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocCallRel32 && relocation.Name == edge.target {
				count++
				if relocation.At == 0 || object.Code[relocation.At-1] != 0xe8 ||
					byName[edge.returned].Offset != relocation.At+4 {
					t.Fatal("Memory operation origin is not the emitted E8 continuation")
				}
			}
		}
		if count != 1 {
			t.Fatal("native source lacks exactly one owned operation edge")
		}
	}
	root, _ := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	parent, _ := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if root.SuccessorDigest == parent {
		t.Fatal("successor Runtime identity collapsed to parent")
	}
	rootStart := byName[ActorRuntimeRootBootstrapSymbolV3].Offset
	rootEnd := byName[ActorTaskOwnerBootstrapSymbolV3].Offset
	rootCode := object.Code[rootStart:rootEnd]
	for word := 0; word < 4; word++ {
		literal := append([]byte{0x48, 0xb8}, root.SuccessorDigest[8*word:8*word+8]...)
		if !bytes.Contains(rootCode, literal) {
			t.Fatal("actual Runtime row constructor omits successor identity")
		}
	}
	// The actual composite mmap/census completes before it supplies its source
	// and descriptor to the genuine binder. The physical shape is unchanged.
	shape, _ := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	compositeStart := byName[ActorTaskOwnerBootstrapSymbolV3].Offset
	compositeEnd := byName["__rtm_actor_task_typed_owner_bind_return_v3"].Offset - 5
	composite := object.Code[compositeStart:compositeEnd]
	for word := 0; word < 4; word++ {
		literal := []byte{0x48, 0xb8}
		literal = binary.LittleEndian.AppendUint64(
			literal,
			binary.LittleEndian.Uint64(shape.LayoutDigest[8*word:]),
		)
		literal = append(literal, 0x48, 0x89, 0x83)
		literal = binary.LittleEndian.AppendUint32(literal, uint32(80+8*word))
		if !bytes.Contains(composite, literal) {
			t.Fatal("binder source physical layout is written too late")
		}
	}
}

func TestActorRuntimeOwnerNativeSuccessorV3RejectForgedEntryOrSource(t *testing.T) {
	identity, _ := actorNativeCatalogsForTestV3(t)
	object, err := BuildActorRuntimeOwnerNativeSuccessorV3(identity)
	if err != nil {
		t.Fatal(err)
	}
	gate, _ := ActorRuntimeOwnerNativeEntryGateV3(identity)
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"bound-entry", func(o *tobj.Object) { o.Code[gate.DisplacementOffset] = 1 }},
		{"ordinary-entry-relocation", func(o *tobj.Object) {
			o.Relocs = append(
				o.Relocs,
				tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: gate.DisplacementOffset, Name: "main"},
			)
		}},
		{"source-success", func(o *tobj.Object) { o.Data[0] = 2 }},
		{"supplied-arena", func(o *tobj.Object) { o.Data[32] = 64 }},
		{"supplied-generation", func(o *tobj.Object) { o.Data[40] = 1 }},
		{"supplied-descriptor", func(o *tobj.Object) { o.Data[128] = 2 }},
		{"substituted-call", func(o *tobj.Object) { o.Relocs[0].Name = "__caller_return" }},
		{"source-layout", func(o *tobj.Object) { o.Data[80] = 1 }},
		{"body", func(o *tobj.Object) { o.Code[len(o.Code)-1] ^= 1 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := actorNativeCloneForTestV3(t, object)
			mutation.edit(changed)
			if ValidateActorRuntimeOwnerNativeSuccessorV3(identity, changed) == nil {
				t.Fatal("caller-supplied root authority was admitted")
			}
		})
	}
}
