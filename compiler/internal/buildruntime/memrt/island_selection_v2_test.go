package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func islandSelectionCallerForTest(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", islandConsumerRequirementsV2)
	if err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{Target: "linux-x64", Module: "island.selection.caller",
		RequirementProfile: &profile, Code: []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1}},
		Relocs: []tobj.Reloc{{Kind: tobj.RelocCallRel32, At: 1,
			Name: runtimeabi.MemoryRuntimeIslandNewV2Symbol}}}
}

func TestIslandSelectionClosesAndPreservesExactObjects(t *testing.T) {
	caller := islandSelectionCallerForTest(t)
	selected, err := SelectProvider("linux-x64", []*tobj.Object{caller})
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 5 || selected[0] != caller {
		t.Fatalf("selected closure has %d objects or changed the caller", len(selected))
	}
	if err := ValidateIslandConsumerObject(selected[1]); err != nil {
		t.Fatal(err)
	}
	if err := ValidateIslandBackingObject(selected[2]); err != nil {
		t.Fatal(err)
	}
	if selected[3].Module != runtimeabi.MemoryRuntimeIslandBootstrapModuleV1 {
		t.Fatal("standalone selection omitted its private bootstrap")
	}
	if profile, err := ValidateProviderObject(selected[4]); err != nil ||
		profile != MemoryRuntimeProviderProfileV2Full {
		t.Fatalf("selected Memory profile = %v, %v", profile, err)
	}
	again, err := SelectProvider("linux-x64", selected)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(selected) {
		t.Fatal("reselection duplicated providers")
	}
	for i := range selected {
		if selected[i] != again[i] {
			t.Fatal("reselection replaced an existing exact object")
		}
	}
}

func TestIslandSelectionRejectsSubstitutionsAndPrivateImports(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func([]*tobj.Object) []*tobj.Object
		want string
	}{
		{"v1-provider", func(o []*tobj.Object) []*tobj.Object {
			v1, err := BuildLinuxX64Object()
			if err != nil {
				t.Fatal(err)
			}
			o[4] = v1
			return o
		}, "MEMRT1007"},
		{"changed-full", func(o []*tobj.Object) []*tobj.Object {
			o[4].Code[0] ^= 1
			return o
		}, "ISLANDSELECT3004"},
		{"changed-bootstrap", func(o []*tobj.Object) []*tobj.Object {
			o[3].Code[0] ^= 1
			return o
		}, "ISLANDSELECT3002"},
		{"duplicate-bootstrap", func(o []*tobj.Object) []*tobj.Object {
			return append(o, o[3])
		}, "ISLANDSELECT3004"},
		{"bootstrap-import", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol
			return o
		}, "ISLANDSELECT3003"},
		{"changed-consumer", func(o []*tobj.Object) []*tobj.Object {
			o[1].Code[0] ^= 1
			return o
		}, "ISLANDSELECT3002"},
		{"partial-backing", func(o []*tobj.Object) []*tobj.Object {
			o[2].Symbols = o[2].Symbols[:1]
			return o
		}, "ISLANDSELECT3002"},
		{"reordered-backing", func(o []*tobj.Object) []*tobj.Object {
			o[2].Symbols[0], o[2].Symbols[1] = o[2].Symbols[1], o[2].Symbols[0]
			return o
		}, "ISLANDSELECT3002"},
		{"orphan-backing", func(o []*tobj.Object) []*tobj.Object { return o[2:] }, "ISLANDSELECT3004"},
		{"duplicate-consumer", func(o []*tobj.Object) []*tobj.Object {
			return append(o, o[1])
		}, "ISLANDSELECT3004"},
		{"backing-import", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol
			return o
		}, "ISLANDSELECT3003"},
		{"cleanup-import", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol
			return o
		}, "ISLANDSELECT3003"},
		{"function-address", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Kind = tobj.RelocFuncAddrDisp32
			return o
		}, "ISLANDSELECT3003"},
		{"non-call-opcode", func(o []*tobj.Object) []*tobj.Object {
			o[0].Code[0] = 0xe9
			return o
		}, "ISLANDSELECT3003"},
		{"missing-requirements", func(o []*tobj.Object) []*tobj.Object {
			o[0].RequirementProfile = nil
			return o
		}, "ISLANDSELECT3003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			objects, err := SelectProvider("linux-x64", []*tobj.Object{islandSelectionCallerForTest(t)})
			if err != nil {
				t.Fatal(err)
			}
			_, err = SelectProvider("linux-x64", test.edit(objects))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("substitution %s: got %v, want %s", test.name, err, test.want)
			}
		})
	}
	caller := islandSelectionCallerForTest(t)
	if _, err := SelectProvider("linux-x32", []*tobj.Object{caller}); err == nil {
		t.Fatal("Island selection accepted a different target")
	}
}
