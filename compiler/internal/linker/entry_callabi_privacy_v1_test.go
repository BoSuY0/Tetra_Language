package linker

import (
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
)

func TestResolveLinuxX64EntryCallABIV3AcceptsPrivacyContextV1(t *testing.T) {
	for _, test := range []struct {
		name        string
		memory      bool
		wantSlots   int
		wantBinding bool
	}{
		{name: "privacy only", wantSlots: 8},
		{name: "memory and privacy", memory: true, wantSlots: 10, wantBinding: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			object := linuxX64PrivacyEntryObjectForTestV1(t, test.memory)
			entry, err := resolveLinuxX64EntryCallABIV3([]*tobj.Object{object}, "main")
			if err != nil {
				t.Fatal(err)
			}
			if entry.paramSlots != test.wantSlots || !entry.requiresPrivacy ||
				(entry.binding != nil) != test.wantBinding {
				t.Fatalf("resolved privacy entry = %#v", entry)
			}
		})
	}
}

func TestResolveLinuxX64EntryCallABIV3RejectsSubstitutedPrivacyIdentityV1(
	t *testing.T,
) {
	object := linuxX64PrivacyEntryObjectForTestV1(t, false)
	object.Symbols[0].ParamSlots = 10
	if _, err := resolveLinuxX64EntryCallABIV3([]*tobj.Object{object}, "main"); err == nil {
		t.Fatal("accepted a privacy-only CallABI digest as memory-and-privacy")
	}
}

func linuxX64PrivacyEntryObjectForTestV1(t *testing.T, memory bool) *tobj.Object {
	t.Helper()
	functionDigest, err := tobj.ParseContractDigest(
		"sha256:abababababababababababababababababababababababababababababababab",
	)
	if err != nil {
		t.Fatal(err)
	}
	owners, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ResultValueSlots:              1,
		OwnerTokens:                   owners,
		RequiresMemDomain:             memory,
		RequiresPrivacyContext:        true,
		LogicalFunctionContractDigest: tobj.FormatContractDigest(functionDigest),
	})
	if err != nil {
		t.Fatal(err)
	}
	physicalDigest, err := tobj.ParseContractDigest(abi.PhysicalDigest)
	if err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target: "linux-x64",
		Module: "privacy-entry",
		Code:   []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name:              "main",
			Section:           tobj.SymbolSectionCodeV1,
			HasSignature:      true,
			ParamSlots:        abi.PhysicalParamSlots,
			ReturnSlots:       1,
			HasContractDigest: true,
			ContractDigest:    functionDigest,
			HasCallABIDigest:  true,
			CallABIDigest:     physicalDigest,
		}},
	}
}
