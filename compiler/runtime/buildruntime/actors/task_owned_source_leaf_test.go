package actors

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	_ "tetra_language/compiler/codegen/backend/x64decode/xarchdecoder"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/buildruntime/actorprogramrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func taskSourceCheckedFixtureV3(t *testing.T, body string) *semantics.CheckedProgram {
	t.Helper()
	source := "func worker() -> []u8\nuses alloc, mem:\n" + body +
		"\nfunc main() -> Int:\n    return 0\n"
	file, err := frontend.ParseFile([]byte(source), "task-source-leaf-v3.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestTaskOwnedSourceLeafV3CheckedSourceAndPhysicalCarrier(t *testing.T) {
	for _, length := range []int{1, 3, 257} {
		t.Run(fmt.Sprint(length), func(t *testing.T) {
			checked := taskSourceCheckedFixtureV3(t, fmt.Sprintf("    return core.make_u8(%d)\n", length))
			leaf, err := BuildTaskOwnedSourceLeafV3(checked, "worker")
			if err != nil {
				t.Fatal(err)
			}
			if err := leaf.VerifyReplayV3(checked); err != nil {
				t.Fatal(err)
			}
			object, err := leaf.ObjectV3()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(object.Code[:7], []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0}) {
				t.Fatal("protected leaf does not begin with exact row LEA")
			}
			if len(object.Symbols) != 1 || object.Symbols[0].ParamSlots != 0 ||
				object.Symbols[0].ReturnSlots != 1 || !object.Symbols[0].HasCallABIDigest ||
				!strings.HasPrefix(object.Symbols[0].Name, "__tetra_task_program_leaf_v2_l") {
				t.Fatal("ordinary worker ABI substituted for protected leaf")
			}
			want, _ := actorprogram.DispatchRoleCallABIDigestV3(actorprogram.DispatchRoleTaskLeafV3)
			if object.Symbols[0].CallABIDigest != want || leaf.workerABI == "" ||
				leaf.sourceDigest == ([32]byte{}) || leaf.plirDigest == ([32]byte{}) {
				t.Fatal("source/physical ABI proof is absent")
			}
			registry, err := actorprogram.ParseActorTaskProgramRegistryV1(object.RData[:576])
			if err != nil {
				t.Fatal(err)
			}
			if len(registry.Rows) != 1 ||
				binary.LittleEndian.Uint32(object.RData[128:]) != actorprogram.FirstEntryIDV1 {
				t.Fatal("P61 row identity changed")
			}
			edges := leaf.EdgesV3()
			if len(edges) != 2 || edges[0].Target != runtimeabi.MemoryRuntimeAllocateV2Symbol ||
				edges[1].Target != taskSourceFatalSymbolV3 {
				t.Fatalf("unbound ordinary-body or runtime edge: %+v", edges)
			}
			for _, edge := range edges {
				if edge.ContractDigest == ([32]byte{}) || edge.CallABIDigest == ([32]byte{}) ||
					edge.CodeDigest == ([32]byte{}) || edge.At == 0 {
					t.Fatal("exact outgoing target is absent")
				}
			}
			if len(object.Relocs) != 3 || object.Relocs[0] != (tobj.Reloc{
				Kind: tobj.RelocRDataDisp32, At: 3, Addend: actorprogram.HeaderBytesV1,
			}) || leaf.LocatorSiteV3().At == 0 || leaf.RelocationManifestDigestV3() == ([32]byte{}) {
				t.Fatal("complete fixup inventory is absent")
			}
			if leaf.resultABI.ResultWords != 3 || leaf.resultABI.EnvelopeBytes != 136 {
				t.Fatal("physical allocation token was lost")
			}
			object.Code[0] ^= 1
			edges[0].At++
			again, _ := leaf.ObjectV3()
			if again.Code[0] != 0x4c || leaf.EdgesV3()[0] == edges[0] {
				t.Fatal("artifact getters expose mutable constructor state")
			}
		})
	}
}

func TestTaskOwnedSourceLeafV3RefusesUnprovedSource(t *testing.T) {
	for _, tc := range []struct {
		name, body, diagnostic string
		mutate                 func(*semantics.CheckedProgram)
	}{
		{"zero", "    return core.make_u8(0)\n", "positive result length", nil},
		{"oversized", "    return core.make_u8(8388609)\n", "positive result length", nil},
		{"extra statement", "    let value: []u8 = core.make_u8(3)\n    return value\n",
			"one direct owned make_u8 return", nil},
		{"no selected v2", "    return core.make_u8(3)\n", "explicit", func(c *semantics.CheckedProgram) {
			c.Funcs[0].ExplicitMemoryRuntimeV2 = false
		}},
		{"signature substitution", "    return core.make_u8(3)\n", "signature changed",
			func(c *semantics.CheckedProgram) { c.Funcs[0].ReturnSlots++ }},
		{"duplicate source", "    return core.make_u8(3)\n", "duplicate",
			func(c *semantics.CheckedProgram) { c.Funcs = append(c.Funcs, c.Funcs[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked := taskSourceCheckedFixtureV3(t, tc.body)
			if tc.mutate != nil {
				tc.mutate(checked)
			}
			_, err := BuildTaskOwnedSourceLeafV3(checked, "worker")
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("unproved source was not refused precisely: %v", err)
			}
		})
	}
}

func TestTaskOwnedSourceLeafV3RejectsReplaySubstitution(t *testing.T) {
	one := taskSourceCheckedFixtureV3(t, "    return core.make_u8(3)\n")
	leaf, err := BuildTaskOwnedSourceLeafV3(one, "worker")
	if err != nil {
		t.Fatal(err)
	}
	other := taskSourceCheckedFixtureV3(t, "    return core.make_u8(4)\n")
	if err := leaf.VerifyReplayV3(other); err == nil {
		t.Fatal("same-signature source constant substitution accepted")
	}
	for _, mutate := range []func(*TaskOwnedSourceLeafV3){
		func(l *TaskOwnedSourceLeafV3) { l.edges[0].At++ },
		func(l *TaskOwnedSourceLeafV3) { l.locator.At++ },
		func(l *TaskOwnedSourceLeafV3) { l.wire[len(l.wire)-1] ^= 1 },
		func(l *TaskOwnedSourceLeafV3) { l.resultABI.ResultWords = 2 },
	} {
		candidate, err := BuildTaskOwnedSourceLeafV3(one, "worker")
		if err != nil {
			t.Fatal(err)
		}
		mutate(candidate)
		if candidate.VerifyReplayV3(one) == nil {
			t.Fatal("emission substitution accepted")
		}
	}
}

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
