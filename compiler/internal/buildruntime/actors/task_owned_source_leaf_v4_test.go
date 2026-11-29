package actors

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	_ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestTaskOwnedSourceLeafV4ReplaysPostValidatorSuccessor(t *testing.T) {
	checked := taskSourceCheckedFixtureV3(t, "    return core.make_u8(3)\n")
	v3, err := BuildTaskOwnedSourceLeafV3(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	v4, err := BuildTaskOwnedSourceLeafV4(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	if err := v4.VerifyReplayV4(checked); err != nil {
		t.Fatal(err)
	}
	v3Object, err := v3.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	v4Object, err := v4.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	registryBytes := actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	if !bytes.Equal(v3Object.RData[:registryBytes], v4Object.RData[:registryBytes]) ||
		v3Object.Symbols[0] != v4Object.Symbols[0] {
		t.Fatal("v4 changed the P61 row or protected entry identity")
	}
	if bytes.Equal(v3Object.Code, v4Object.Code) ||
		v4.PredecessorManifestDigestV4() != v3.RelocationManifestDigestV3() ||
		v4.ActivationDigestV4() != actorprogramrt.PostValidatorActivationProofDigestV4() {
		t.Fatal("v4 did not bind its exact v3 predecessor and post-validator helper")
	}
	stateRelocations := 0
	for _, relocation := range v4Object.Relocs {
		if relocation.Kind == tobj.RelocDataDisp32 &&
			relocation.Name == runtimeabi.TaskOwnerNativeStateSymbolV3 {
			stateRelocations++
			if int(relocation.At)+4 > len(v4Object.Code) ||
				binary.LittleEndian.Uint32(v4Object.Code[relocation.At:]) != 0 {
				t.Fatal("v4 validator proof displacement is not virgin")
			}
		}
	}
	if stateRelocations != 1 {
		t.Fatalf("v4 has %d validator-proof state relocations", stateRelocations)
	}
	copyObject, err := v4.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	copyObject.Code[0] ^= 1
	copyRelocations := v4.EdgesV4()
	copyRelocations[0].At++
	again, err := v4.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	if again.Code[0] != 0x4c || v4.EdgesV4()[0] == copyRelocations[0] {
		t.Fatal("v4 artifact getters expose mutable constructor state")
	}
}

func TestTaskOwnedSourceLeafV4RejectsReplaySubstitution(t *testing.T) {
	checked := taskSourceCheckedFixtureV3(t, "    return core.make_u8(3)\n")
	leaf, err := BuildTaskOwnedSourceLeafV4(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	other := taskSourceCheckedFixtureV3(t, "    return core.make_u8(4)\n")
	if leaf.VerifyReplayV4(other) == nil {
		t.Fatal("v4 accepted a same-signature source substitution")
	}
	for _, mutate := range []func(*TaskOwnedSourceLeafV4){
		func(candidate *TaskOwnedSourceLeafV4) { candidate.predecessorManifest[0] ^= 1 },
		func(candidate *TaskOwnedSourceLeafV4) { candidate.activationDigest[0] ^= 1 },
		func(candidate *TaskOwnedSourceLeafV4) { candidate.manifest[0] ^= 1 },
		func(candidate *TaskOwnedSourceLeafV4) { candidate.wire[len(candidate.wire)-1] ^= 1 },
	} {
		candidate, buildErr := BuildTaskOwnedSourceLeafV4(checked, "worker")
		if buildErr != nil {
			t.Fatal(buildErr)
		}
		mutate(candidate)
		if candidate.VerifyReplayV4(checked) == nil {
			t.Fatal("v4 accepted a replay-state substitution")
		}
	}
}
