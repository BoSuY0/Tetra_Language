package actors

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func TestBuildActorDispatchReacquiresProcessBindingForMemoryMainV3(t *testing.T) {
	checked := &semantics.CheckedProgram{
		MainName: "main",
		FuncSigs: map[string]semantics.FuncSig{
			"main": {
				ReturnType:          "Int",
				ReturnSlots:         1,
				ReturnRegionParam:   -1,
				ReturnResourceParam: -1,
				Effects:             []string{"mem"},
			},
		},
		Types: map[string]*semantics.TypeInfo{
			"Int": {SlotCount: 1},
		},
	}
	dispatch, err := BuildActorDispatchFunc([]string{"main"}, checked)
	if err != nil {
		t.Fatalf("BuildActorDispatchFunc: %v", err)
	}
	for index, instruction := range dispatch.Instrs {
		if instruction.Kind != ir.IRCall || instruction.Name != "main" {
			continue
		}
		if !instruction.RequiresMemDomain ||
			!instruction.ReacquiresProcessRootMemoryBinding ||
			instruction.ArgSlots != 2 || instruction.RetSlots != 1 ||
			instruction.MemoryDomainLocal != -1 ||
			instruction.AllocatorAuthorityLocal != -1 ||
			instruction.CallABIDigest == "" ||
			instruction.LogicalCallABIDigest == "" || index < 2 ||
			dispatch.Instrs[index-2].Kind != ir.IRConstI64 ||
			dispatch.Instrs[index-2].Imm64 !=
				runtimeabi.MemoryProcessRootDomainHandleV2 ||
			dispatch.Instrs[index-1].Kind != ir.IRConstI64 ||
			dispatch.Instrs[index-1].Imm64 !=
				runtimeabi.MemoryProcessRootAllocatorAuthorityV1 {
			t.Fatalf("memory main dispatch = %#v", dispatch.Instrs)
		}
		return
	}
	t.Fatalf("dispatch has no main call: %#v", dispatch.Instrs)
}

func TestBuildActorDispatchRejectsProcessBindingForMemoryTaskEntryV3(t *testing.T) {
	checked := &semantics.CheckedProgram{
		MainName: "main",
		FuncSigs: map[string]semantics.FuncSig{
			"main": {
				ReturnType: "Int", ReturnSlots: 1, ReturnRegionParam: -1,
				ReturnResourceParam: -1,
			},
			"worker": {
				ReturnType: "Int", ReturnSlots: 1, ReturnRegionParam: -1,
				ReturnResourceParam: -1, Effects: []string{"mem"},
			},
		},
		Types: map[string]*semantics.TypeInfo{
			"Int": {SlotCount: 1},
		},
	}
	_, err := BuildActorDispatchFunc([]string{"main", "worker"}, checked)
	if err == nil || !strings.Contains(err.Error(), "process-root substitution is forbidden") {
		t.Fatalf("memory task dispatch error = %v", err)
	}
}

func TestBuildActorGlueKeepsLegacyDispatchOutsideLinuxX64(t *testing.T) {
	checked := &semantics.CheckedProgram{
		MainName: "main",
		FuncSigs: map[string]semantics.FuncSig{
			"main": {
				ReturnType: "Int", ReturnSlots: 1, ReturnRegionParam: -1,
				ReturnResourceParam: -1, Effects: []string{"mem"},
			},
		},
		Types: map[string]*semantics.TypeInfo{
			"Int": {SlotCount: 1},
		},
	}
	var emitted []ir.IRFunc
	_, built, err := BuildActorGlueObject(
		&tobj.Object{},
		"macos-x64",
		[]string{"main"},
		checked,
		func(funcs []ir.IRFunc, _ [][]byte) (*tobj.Object, error) {
			emitted = append(emitted, funcs...)
			return &tobj.Object{}, nil
		},
	)
	if err != nil || !built {
		t.Fatalf("BuildActorGlueObject built=%v error=%v", built, err)
	}
	for _, function := range emitted {
		for _, instruction := range function.Instrs {
			if instruction.Kind == ir.IRCall && instruction.Name == "main" {
				if instruction.RequiresMemDomain ||
					instruction.ReacquiresProcessRootMemoryBinding ||
					instruction.ArgSlots != 0 {
					t.Fatalf("non-Linux actor dispatch call = %#v", instruction)
				}
				return
			}
		}
	}
	t.Fatalf("actor glue has no main dispatch call: %#v", emitted)
}
