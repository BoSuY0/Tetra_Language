package x64obj

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
)

func p68TwoFunctionEmissionV3(
	e *x64.Emitter,
	fn ir.IRFunc,
	dataBlobs *[][]byte,
	_ *[]LeaPatch,
	calls *[]CallPatch,
	_ *[]ImportPatch,
	_ x64.CodegenOptions,
) error {
	if fn.Name == "entry" {
		e.Emit(0xe8, 0, 0, 0, 0, 0x90, 0xc3)
		*calls = append(*calls, CallPatch{At: 1, Name: "callee", Kind: PatchCallRel32})
		*dataBlobs = append(*dataBlobs, []byte("read-only"))
	} else {
		e.Emit(0xc3)
	}
	return nil
}

func TestP68CodeWitnessRetainsFunctionAndLocalCallV3(t *testing.T) {
	funcs := []ir.IRFunc{{Name: "entry"}, {Name: "callee"}}
	dataPrefix := [][]byte{[]byte("mutable")}
	obj, witness, err := BuildObjectWithDataPrefixAndCodeWitnessV3(
		funcs, dataPrefix, p68TwoFunctionEmissionV3, x64.CodegenOptions{}, Options{},
	)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := BuildObjectWithDataPrefix(
		funcs, dataPrefix, p68TwoFunctionEmissionV3, x64.CodegenOptions{}, Options{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(obj, legacy) {
		t.Fatal("witness capture changed ordinary emitted object")
	}
	extents := witness.FunctionExtentsV3()
	if len(extents) != 2 || extents[0].NameV3() != "entry" ||
		extents[0].StartV3() != 0 || extents[0].EndV3() != 7 ||
		extents[1].NameV3() != "callee" || extents[1].StartV3() != 7 ||
		extents[1].EndV3() != 8 {
		t.Fatalf("function extents = %#v", extents)
	}
	calls := witness.CallPatchesV3()
	if len(calls) != 1 || calls[0] != (CallPatch{At: 1, Name: "callee", Kind: PatchCallRel32}) ||
		obj.Code[1] != 2 {
		t.Fatalf("local call patch or final bytes changed: %#v, %#v", calls, obj.Code)
	}
	if err := witness.MatchesEmittedObjectV3(obj); err != nil {
		t.Fatal(err)
	}
	inventory, err := witness.InspectInstructionSitesV3(obj)
	if err != nil || len(inventory.direct) != 1 ||
		inventory.direct[0].target != 7 || inventory.direct[0].unresolved ||
		len(inventory.indirect) != 0 {
		t.Fatalf("local CALL instruction inventory = %#v: %v", inventory, err)
	}
	// A caller cannot change the witness by mutating returned inventory slices.
	extents[0].start++
	calls[0].At++
	if witness.FunctionExtentsV3()[0].StartV3() != 0 || witness.CallPatchesV3()[0].At != 1 {
		t.Fatal("witness inventory aliases its caller")
	}
}

func TestP68CodeWitnessInstructionPatchClosureV3(t *testing.T) {
	build := func(t *testing.T, code []byte, calls []CallPatch,
		imports []ImportPatch, dataLEAs []LeaPatch, data []byte,
		withCallee bool) (*tobj.Object, *P68CodeWitnessV3) {
		t.Helper()
		funcs := []ir.IRFunc{{Name: "entry"}}
		if withCallee {
			funcs = append(funcs, ir.IRFunc{Name: "callee"})
		}
		emit := func(e *x64.Emitter, fn ir.IRFunc, blobs *[][]byte,
			leas *[]LeaPatch, callPatches *[]CallPatch,
			importPatches *[]ImportPatch, _ x64.CodegenOptions) error {
			if fn.Name == "callee" {
				e.Emit(0xc3)
				return nil
			}
			e.Emit(code...)
			*callPatches = append(*callPatches, calls...)
			*importPatches = append(*importPatches, imports...)
			*leas = append(*leas, dataLEAs...)
			if data != nil {
				*blobs = append(*blobs, data)
			}
			return nil
		}
		obj, witness, err := BuildObjectWithDataPrefixAndCodeWitnessV3(
			funcs, nil, emit, x64.CodegenOptions{},
			Options{CollectImports: true},
		)
		if err != nil {
			t.Fatal(err)
		}
		return obj, witness
	}
	t.Run("raw same-function CALL and context jump", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0xe8, 1, 0, 0, 0, 0x90, 0xc3, 0xff, 0xe0},
			nil, nil, nil, nil, false,
		)
		inventory, err := witness.InspectInstructionSitesV3(obj)
		if err != nil || len(inventory.direct) != 1 ||
			inventory.direct[0].target != 6 ||
			len(inventory.indirect) != 1 ||
			inventory.indirect[0].op != x64decode.OpJMP {
			t.Fatalf("local helper/indirect inventory = %#v: %v", inventory, err)
		}
	})
	t.Run("raw local resume address and indirect jump", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0x48, 0x8d, 0x05, 2, 0, 0, 0, 0xff, 0xe0, 0xc3},
			nil, nil, nil, nil, false,
		)
		inventory, err := witness.InspectInstructionSitesV3(obj)
		if err != nil || len(inventory.codeAddress) != 1 ||
			inventory.codeAddress[0].target != 9 ||
			len(inventory.indirect) != 1 || inventory.indirect[0].op != x64decode.OpJMP {
			t.Fatalf("resume address/indirect jump = %#v: %v", inventory, err)
		}
	})
	t.Run("function address LEA", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0x48, 0x8d, 0x05, 0, 0, 0, 0, 0xc3},
			[]CallPatch{{At: 3, Name: "callee", Kind: PatchFuncAddrRel32}},
			nil, nil, nil, true,
		)
		inventory, err := witness.InspectInstructionSitesV3(obj)
		if err != nil || len(inventory.codeAddress) != 1 ||
			inventory.codeAddress[0].target != 8 {
			t.Fatalf("local function-address LEA = %#v: %v", inventory, err)
		}
		if target, known := inventory.CodeAddressSitesV3()[0].TargetV3(); !known || target != 8 {
			t.Fatalf("local Code address = %d, known = %t", target, known)
		}
	})
	t.Run("external function address remains unresolved", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0x48, 0x8d, 0x05, 0, 0, 0, 0, 0xc3},
			[]CallPatch{{At: 3, Name: "external.func", Kind: PatchFuncAddrRel32}},
			nil, nil, nil, false,
		)
		inventory, err := witness.InspectInstructionSitesV3(obj)
		if err != nil || len(inventory.codeAddress) != 1 {
			t.Fatalf("external function address = %#v: %v", inventory, err)
		}
		if target, known := inventory.CodeAddressSitesV3()[0].TargetV3(); known || target != -1 {
			t.Fatalf("unresolved address leaked placeholder target %d", target)
		}
	})
	t.Run("external direct CALL remains unresolved", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0xe8, 0, 0, 0, 0, 0xc3},
			[]CallPatch{{At: 1, Name: "external.func", Kind: PatchCallRel32}},
			nil, nil, nil, false,
		)
		inventory, err := witness.InspectInstructionSitesV3(obj)
		if err != nil || len(inventory.direct) != 1 {
			t.Fatalf("external direct CALL = %#v: %v", inventory, err)
		}
		if target, known := inventory.DirectSitesV3()[0].TargetV3(); known || target != -1 {
			t.Fatalf("unresolved CALL leaked placeholder target %d", target)
		}
	})
	t.Run("IAT CALL addresses a data slot", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0xff, 0x15, 0, 0, 0, 0, 0xc3},
			nil, []ImportPatch{{At: 2, Name: "foreign.call"}}, nil, nil, false,
		)
		inventory, err := witness.InspectInstructionSitesV3(obj)
		if err != nil || len(inventory.direct) != 0 ||
			len(inventory.indirect) != 1 ||
			inventory.indirect[0].iatPatchAt != 2 ||
			!inventory.indirect[0].addressed ||
			inventory.indirect[0].addressSlot != 6 {
			t.Fatalf("IAT CALL source/data inventory = %#v: %v", inventory, err)
		}
		site := inventory.IndirectSitesV3()[0]
		if at, known := site.IATPatchAtV3(); !known || at != 2 {
			t.Fatalf("IAT patch = %d, known = %t", at, known)
		}
		if slot, known := site.SourceDataSlotV3(); known {
			t.Fatalf("IAT placeholder %#x was exposed as final data slot", slot)
		}
	})
	t.Run("RData LEA", func(t *testing.T) {
		obj, witness := build(t,
			[]byte{0x48, 0x8d, 0x05, 0, 0, 0, 0, 0xc3},
			nil, nil, []LeaPatch{{At: 3, DataIndex: 0}}, []byte{1}, false,
		)
		if _, err := witness.InspectInstructionSitesV3(obj); err != nil {
			t.Fatalf("RData LEA: %v", err)
		}
	})
	for _, test := range []struct {
		name       string
		code       []byte
		withCallee bool
		calls      []CallPatch
		mutate     func(*P68CodeWitnessV3)
	}{
		{"raw foreign CALL", []byte{0xe8, 0x7f, 0, 0, 0, 0xc3}, false, nil, nil},
		{"wrong opcode", []byte{0xe9, 0, 0, 0, 0, 0xc3}, true,
			[]CallPatch{{At: 1, Name: "callee"}}, nil},
		{"wrong disp32 field", []byte{0xe8, 0, 0, 0, 0, 0xc3}, true,
			[]CallPatch{{At: 1, Name: "callee"}},
			func(w *P68CodeWitnessV3) { w.calls[0].At++ }},
		{"overlapping patch", []byte{0xe8, 0, 0, 0, 0, 0xc3}, true,
			[]CallPatch{{At: 1, Name: "callee"}},
			func(w *P68CodeWitnessV3) { w.calls = append(w.calls, w.calls[0]) }},
		{"wrong local target", []byte{0xe8, 0, 0, 0, 0, 0xc3}, true,
			[]CallPatch{{At: 1, Name: "callee"}},
			func(w *P68CodeWitnessV3) { w.calls[0].Name = "entry" }},
		{"instruction interior", []byte{0xe8, 0xfe, 0xff, 0xff, 0xff, 0xc3},
			false, nil, nil},
		{"raw foreign Code-address LEA", []byte{0x48, 0x8d, 0x05, 0x7f, 0, 0, 0, 0xc3},
			false, nil, nil},
		{"raw Code-address interior", []byte{0x48, 0x8d, 0x05, 0xff, 0xff, 0xff, 0xff, 0xc3},
			false, nil, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			obj, witness := build(t, test.code, test.calls, nil, nil, nil,
				test.withCallee)
			if test.mutate != nil {
				test.mutate(witness)
			}
			if _, err := witness.InspectInstructionSitesV3(obj); err == nil {
				t.Fatal("invalid source instruction or patch was accepted")
			}
		})
	}
}

func TestP68CodeWitnessRejectsPostCaptureMutationV3(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"Code", func(obj *tobj.Object) { obj.Code[0] ^= 1 }},
		{"RData", func(obj *tobj.Object) { obj.RData[0] ^= 1 }},
		{"Data", func(obj *tobj.Object) { obj.Data[0] ^= 1 }},
		{"symbol", func(obj *tobj.Object) { obj.Symbols[0].Offset++ }},
		{"relocation", func(obj *tobj.Object) {
			obj.Relocs = append(obj.Relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: 1})
		}},
		{"ISA", func(obj *tobj.Object) { obj.EmittedISARequirement = "foreign" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			funcs := []ir.IRFunc{{Name: "entry"}, {Name: "callee"}}
			obj, witness, err := BuildObjectWithDataPrefixAndCodeWitnessV3(
				funcs, [][]byte{[]byte("mutable")}, p68TwoFunctionEmissionV3,
				x64.CodegenOptions{}, Options{},
			)
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(obj)
			if err := witness.MatchesEmittedObjectV3(obj); err == nil {
				t.Fatal("mutated emitted object matched witness")
			}
		})
	}
}
