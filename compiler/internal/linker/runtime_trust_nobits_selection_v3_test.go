package linker

import (
	"debug/elf"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	tetraelf "tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeTrustNOBITSSelectionV3RefusesDroppedOrdinaryStorage(t *testing.T) {
	cases := []struct {
		name  string
		reloc bool
		want  string
	}{
		{"BSS relocation", true, "ordinary BSS relocations"},
		{"stray NOBITS", false, "ordinary NOBITS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			object := objectContractFixtureV1(t, "app", "", "")
			object.BSSBytes, object.BSSAlign = 4096, 4096
			if tc.reloc {
				object.Code = []byte{0x48, 0x8d, 0x05, 0, 0, 0, 0, 0xc3}
				object.Relocs = []tobj.Reloc{{Kind: tobj.RelocBSSDisp32, At: 3}}
			}
			image, err := LinkLinuxX64RuntimeTrustV1(
				runtimeTrustLinkObjectsV1(t, object), "main", runtimeobjecttrust.ProfileStandalone,
			)
			if image != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("dropped storage returned image=%v, error=%v", image != nil, err)
			}
		})
	}
}

func TestRuntimeTrustNOBITSSelectionV3RefusesRelocationWithoutExtent(t *testing.T) {
	cases := []struct {
		name   string
		result *linkcore.Result
	}{
		{"missing result", nil},
		{"relocation only", &linkcore.Result{BSSRelocs: []linkcore.BSSDisp32Reloc{{At: 3}}}},
		{"alignment only", &linkcore.Result{BSSAlign: 4096}},
		{"forged selection", &linkcore.Result{BSSSize: 4096}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var selection *runtimeTrustNOBITSSelectionV3
			if tc.name == "forged selection" {
				selection = &runtimeTrustNOBITSSelectionV3{}
			}
			if err := validateRuntimeTrustNOBITSSelectionV3(tc.result, selection); err == nil {
				t.Fatal("unplaced ordinary storage accepted")
			}
		})
	}
}

func TestRuntimeTrustNOBITSSelectionV3PlacesOnlyExactUnselectedPair(t *testing.T) {
	cases := []struct {
		name     string
		selected bool
		extra    bool
		wantOK   bool
	}{
		{"production refuses pair", false, false, false},
		{"exact versioned placement", true, false, true},
		{"selected stray NOBITS", true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			locator, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
			if err != nil {
				t.Fatal(err)
			}
			ticket, err := execkernel.BuildLinuxX64KernelTicketArenaObjectV2()
			if err != nil {
				t.Fatal(err)
			}
			object := objectContractFixtureV1(t, "app", "", "")
			profile, err := tobj.NewObjectRequirementProfileV1(
				"linux-x64", tobj.ObjectRequirementKernelMemrtV1,
			)
			if err != nil {
				t.Fatal(err)
			}
			object.RequirementProfile = &profile
			objects, err := buildruntime.SelectKernelMemrtBindingV1("linux-x64", []*tobj.Object{object}, nil)
			if err != nil {
				t.Fatal(err)
			}
			objects = append(objects, locator, ticket)
			if tc.extra {
				extra := objectContractFixtureV1(t, "stray", "", "")
				extra.BSSBytes, extra.BSSAlign = 4096, 4096
				objects = append(objects, extra)
			}
			var selection *runtimeTrustNOBITSSelectionV3
			if tc.selected {
				selection = &runtimeTrustNOBITSSelectionV3{locator: locator, ticket: ticket}
			}
			image, err := linkLinuxX64RuntimeTrustWithNOBITSChoiceV3(
				objects, "main", runtimeobjecttrust.ProfileKernelCombined, nil, nil,
				runtimeTrustRootV1, selection,
			)
			if !tc.wantOK {
				if image != nil || err == nil {
					t.Fatalf("unplaced storage returned image=%v, error=%v", image != nil, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "selected.elf")
			if err := tetraelf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			parsed, err := elf.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer parsed.Close()
			for name, size := range map[string]uint64{
				".bss.tetra.actor.p68.locator.v2":         4096,
				".bss.tetra.kernel.actor_ticket_arena.v2": 1_572_864,
			} {
				section := parsed.Section(name)
				if section == nil || section.Type != elf.SHT_NOBITS || section.Size != size {
					t.Fatalf("section %q does not have the exact NOBITS extent", name)
				}
			}
		})
	}
}
