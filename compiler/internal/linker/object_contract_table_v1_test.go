package linker

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/macho"
	"tetra_language/compiler/internal/format/pe"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestActorProgramRegistryObjectRequirementRootIsExact(t *testing.T) {
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		t.Fatalf("current Actor program authority: %v", err)
	}
	registry, err := actorprogram.GenerateActorTaskProgramRegistryV1(nil)
	if err != nil {
		t.Fatalf("empty Actor program registry: %v", err)
	}
	object := objectContractFixtureV1(t, "app", "a", "A")
	result, err := linkcore.LinkX64ObjectsWithRequirementRootsV1(
		[]*tobj.Object{object},
		[]tobj.ObjectRequirementProfileV1{authority.RequiredObjectRequirements},
		"main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3},
		1,
		0,
	)
	if err != nil {
		t.Fatalf("link Actor program requirement root: %v", err)
	}
	if !result.ObjectContractProfile.HasRequirement(
		tobj.ObjectRequirementActorEntryABIV1,
	) || !result.ObjectContractProfile.HasRequirement(
		tobj.ObjectRequirementActorRuntimeIntegratedV1,
	) {
		t.Fatal("linker union omitted the Actor program requirement closure")
	}
	want, err := tobj.MergeObjectRequirementProfilesV1(
		*object.RequirementProfile,
		authority.RequiredObjectRequirements,
	)
	if err != nil {
		t.Fatalf("expected Actor program requirement union: %v", err)
	}
	wantBytes := objectContractTableBytesForTest(t, want)
	if !bytes.Equal(result.ObjectContractTable, wantBytes) {
		t.Fatal("linker Actor program requirement union differs")
	}
	if err := actorprogram.ValidateActorTaskProgramTargetNoteInputV1(
		registry.TargetNote,
		registry.Bytes(),
		registry.ObjectRequirements,
	); err != nil {
		t.Fatalf("empty Actor program target-note input: %v", err)
	}
}

func TestObjectContractUnionIsCanonicalAndRDataIsModuleSorted(t *testing.T) {
	first := objectContractFixtureV1(t, "z.module", "z", "Z")
	second := objectContractFixtureV1(t, "a.module", "a", "A")
	result, err := linkcore.LinkX64Objects(
		[]*tobj.Object{first, second},
		"main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3},
		1,
		0,
	)
	if err != nil {
		t.Fatalf("link objects: %v", err)
	}

	profile := baselineObjectContractProfileV1(t, "linux-x64")
	wantTable := objectContractTableBytesForTest(t, profile)
	if !bytes.Equal(result.ObjectContractTable, wantTable) {
		t.Fatalf("object contract union = %x, want %x", result.ObjectContractTable, wantTable)
	}
	if !bytes.Equal(result.RData[:len(wantTable)], wantTable) {
		t.Fatalf("RData does not begin with the exact capability union")
	}
	if got := result.RData[192]; got != 'A' {
		t.Fatalf("first module RData byte = %q, want unsigned-byte-sorted A", got)
	}
	if got := result.RData[256]; got != 'Z' {
		t.Fatalf("second module RData byte = %q, want unsigned-byte-sorted Z", got)
	}
	if got := result.Data[0]; got != 'a' {
		t.Fatalf("first module Data byte = %q, want a", got)
	}
	if got := result.Data[64]; got != 'z' {
		t.Fatalf("second module Data byte = %q, want z", got)
	}
}

func TestObjectContractUnionRejectsMissingProfileAndDuplicateModule(t *testing.T) {
	missing := objectContractFixtureV1(t, "a", "a", "A")
	missing.RequirementProfile = nil
	if _, err := linkcore.LinkX64Objects(
		[]*tobj.Object{missing}, "main", []byte{0xe8, 0, 0, 0, 0}, 1, 0,
	); err == nil || !strings.Contains(err.Error(), tobj.StaleObjectRebuildRequiredDiagnosticV1) {
		t.Fatalf("missing profile error = %v, want stable rebuild-required diagnostic", err)
	}

	left := objectContractFixtureV1(t, "duplicate", "a", "A")
	right := objectContractFixtureV1(t, "duplicate", "b", "B")
	right.Symbols[0].Name = "other"
	if _, err := linkcore.LinkX64Objects(
		[]*tobj.Object{left, right}, "main", []byte{0xe8, 0, 0, 0, 0}, 1, 0,
	); err == nil || !strings.Contains(err.Error(), "duplicate object module") {
		t.Fatalf("duplicate module error = %v", err)
	}
}

func TestObjectContractUnionIncludesAuthenticatedRequirementRootsBeforeLTO(t *testing.T) {
	object := objectContractFixtureV1(t, "app", "a", "A")
	root, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("runtime trust requirement root: %v", err)
	}
	result, err := linkcore.LinkX64ObjectsWithRequirementRootsV1(
		[]*tobj.Object{object},
		[]tobj.ObjectRequirementProfileV1{root},
		"main",
		[]byte{0xe8, 0, 0, 0, 0, 0xc3},
		1,
		0,
	)
	if err != nil {
		t.Fatalf("link with runtime trust requirement root: %v", err)
	}
	if !result.ObjectContractProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
		t.Fatal("runtime trust requirement root was omitted from the pre-LTO union")
	}
	want, err := tobj.MergeObjectRequirementProfilesV1(
		*object.RequirementProfile,
		root,
	)
	if err != nil {
		t.Fatalf("expected union: %v", err)
	}
	got := result.ObjectContractTable
	wantBytes := objectContractTableBytesForTest(t, want)
	if !bytes.Equal(got, wantBytes) {
		t.Fatalf("root-aware contract table = %x, want %x", got, wantBytes)
	}

	wrongTarget, err := tobj.NewObjectRequirementProfileV1("windows-x64", 0)
	if err != nil {
		t.Fatalf("wrong-target root: %v", err)
	}
	if _, err := linkcore.LinkX64ObjectsWithRequirementRootsV1(
		[]*tobj.Object{object},
		[]tobj.ObjectRequirementProfileV1{wrongTarget},
		"main",
		[]byte{0xe8, 0, 0, 0, 0},
		1,
		0,
	); err == nil || !strings.Contains(err.Error(), "target mismatch") {
		t.Fatalf("wrong-target runtime trust root error = %v", err)
	}
}

func TestRDataAndDataRelocationNamespacesRemainDistinct(t *testing.T) {
	profile := baselineObjectContractProfileV1(t, "linux-x64")
	obj := &tobj.Object{
		Target: "linux-x64", Module: "app", RequirementProfile: &profile,
		Code: []byte{0, 0, 0, 0, 0, 0, 0, 0, 0}, RData: []byte("r"), Data: []byte("d"),
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocRDataDisp32, At: 1},
			{Kind: tobj.RelocDataDisp32, At: 5},
		},
	}
	result, err := linkcore.LinkX64Objects(
		[]*tobj.Object{obj}, "main", []byte{0xe8, 0, 0, 0, 0}, 1, 0,
	)
	if err != nil {
		t.Fatalf("link relocations: %v", err)
	}
	if len(result.RDataRelocs) != 1 || len(result.DataRelocs) != 1 {
		t.Fatalf(
			"relocation namespaces = RData %#v Data %#v",
			result.RDataRelocs,
			result.DataRelocs,
		)
	}
	if result.RDataRelocs[0].TargetOff == result.DataRelocs[0].TargetOff &&
		bytes.Equal(result.RData, result.Data) {
		t.Fatalf("RData and Data relocation namespaces were merged")
	}
}

func TestLifecycleNOBITSRequiresAuthenticatedRuntimeManifest(t *testing.T) {
	obj := objectContractFixtureV1(t, "app", "a", "A")
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: "__tetra_memrt_lifecycle_authority_v1", Section: tobj.SymbolSectionDataV1,
	})
	if _, err := LinkLinuxX64([]*tobj.Object{obj}, "main"); err == nil ||
		!strings.Contains(err.Error(), "reserved lifecycle symbol") {
		t.Fatalf("ordinary lifecycle symbol error = %v", err)
	}
}

func TestObjectContractIncrementalRoundTripMatchesFullNativeLinks(t *testing.T) {
	tests := []struct {
		target string
		write  func(string, []*tobj.Object) error
	}{
		{
			target: "linux-x64",
			write: func(path string, objects []*tobj.Object) error {
				image, err := LinkLinuxX64RuntimeTrustV1(
					runtimeTrustLinkObjectsV1(t, objects...),
					"main",
					runtimeobjecttrust.ProfileStandalone,
				)
				if err != nil {
					return err
				}
				return elf.WriteELF64LinuxX64(path, image)
			},
		},
		{
			target: "windows-x64",
			write: func(path string, objects []*tobj.Object) error {
				image, err := LinkWindowsX64(objects, "main")
				if err != nil {
					return err
				}
				return pe.WritePE64WindowsX64(path, image)
			},
		},
		{
			target: "macos-x64",
			write: func(path string, objects []*tobj.Object) error {
				image, err := LinkMacOSX64(objects, "main")
				if err != nil {
					return err
				}
				return macho.WriteMachO64MacOSX64(path, image)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.target, func(t *testing.T) {
			full := nativeObjectContractFixturesV1(t, test.target)
			incremental := make([]*tobj.Object, 0, len(full))
			for index := len(full) - 1; index >= 0; index-- {
				wire, err := tobj.MarshalObject(full[index])
				if err != nil {
					t.Fatalf("marshal persisted object %d: %v", index, err)
				}
				object, err := tobj.ParseObject(wire)
				if err != nil {
					t.Fatalf("parse persisted object %d: %v", index, err)
				}
				incremental = append(incremental, object)
			}

			fullPath := filepath.Join(t.TempDir(), "full")
			incrementalPath := filepath.Join(t.TempDir(), "incremental")
			if err := test.write(fullPath, full); err != nil {
				t.Fatalf("full link: %v", err)
			}
			if err := test.write(incrementalPath, incremental); err != nil {
				t.Fatalf("incremental link: %v", err)
			}
			fullBytes, err := os.ReadFile(fullPath)
			if err != nil {
				t.Fatal(err)
			}
			incrementalBytes, err := os.ReadFile(incrementalPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fullBytes, incrementalBytes) {
				t.Fatalf(
					"full and persisted-TOBJ incremental outputs differ: %d/%d bytes",
					len(fullBytes),
					len(incrementalBytes),
				)
			}
		})
	}
}

func nativeObjectContractFixturesV1(t *testing.T, target string) []*tobj.Object {
	t.Helper()
	profile := baselineObjectContractProfileV1(t, target)
	mainObject := &tobj.Object{
		Target: target, Module: "z.main",
		RequirementProfile: &profile,
		Code:               []byte{0x31, 0xc0, 0xc3},
		RData:              []byte("z-immutable"),
		Data:               []byte("z-mutable"),
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
	}
	helperProfile := tobj.CloneObjectRequirementProfileV1(profile)
	helperObject := &tobj.Object{
		Target: target, Module: "a.helper",
		RequirementProfile: &helperProfile,
		Code:               []byte{0xc3},
		RData:              []byte("a-immutable"),
		Data:               []byte("a-mutable"),
		Symbols: []tobj.Symbol{{
			Name: "helper", Section: tobj.SymbolSectionCodeV1,
		}},
	}
	return []*tobj.Object{mainObject, helperObject}
}

func objectContractFixtureV1(t *testing.T, module, data, rdata string) *tobj.Object {
	t.Helper()
	profile := baselineObjectContractProfileV1(t, "linux-x64")
	name := "main"
	if module != "z.module" && module != "a.module" && module != "duplicate" && module != "app" {
		name = module + ".main"
	}
	if module == "z.module" {
		name = "z.main"
	}
	return &tobj.Object{
		Target: "linux-x64", Module: module, RequirementProfile: &profile,
		Code: []byte{0xc3}, RData: []byte(rdata), Data: []byte(data),
		Symbols: []tobj.Symbol{{Name: name, Section: tobj.SymbolSectionCodeV1}},
	}
}

func baselineObjectContractProfileV1(t *testing.T, target string) tobj.ObjectRequirementProfileV1 {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(target, 0)
	if err != nil {
		t.Fatalf("baseline object profile: %v", err)
	}
	return profile
}

func objectContractTableBytesForTest(
	t *testing.T,
	profile tobj.ObjectRequirementProfileV1,
) []byte {
	t.Helper()
	raw := make([]byte, 16+40*len(profile.Rows))
	binary.LittleEndian.PutUint32(raw[0:4], uint32(len(profile.Rows)))
	binary.LittleEndian.PutUint64(raw[8:16], uint64(profile.Requirements))
	for index, row := range profile.Rows {
		offset := 16 + index*40
		binary.LittleEndian.PutUint32(raw[offset:offset+4], uint32(row.Kind))
		copy(raw[offset+8:offset+40], row.Digest[:])
	}
	return raw
}
