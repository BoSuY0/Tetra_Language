package runtimeobjecttrust

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestRuntimeObjectManifestV1PreimageAuthenticatesExactPrivateTOBJ(t *testing.T) {
	wire, declaration, entry, sites := testTrustedProviderPreimageV1(t)
	verified, err := VerifyPreinjectionV1(wire, declaration, entry, sites)
	if err != nil {
		t.Fatalf("verify exact preimage: %v", err)
	}
	if verified.Object.Module != "__memrt" ||
		!bytes.Equal(verified.Object.Code, []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0}) {
		t.Fatalf("verified object = %#v", verified.Object)
	}

	mutated := append([]byte(nil), wire...)
	mutated[len(mutated)-1] ^= 1
	if _, err := VerifyPreinjectionV1(mutated, declaration, entry, sites); err == nil ||
		!strings.Contains(err.Error(), "RTM1005") {
		t.Fatalf("wire mutation error = %v", err)
	}

	mutatedDeclaration := declaration
	mutatedDeclaration.RequirementBits = 1
	if _, err := VerifyPreinjectionV1(wire, mutatedDeclaration, entry, sites); err == nil ||
		!strings.Contains(err.Error(), "RTM1015") {
		t.Fatalf("declaration mutation error = %v", err)
	}

	mutatedSites := append([]PrivilegedSiteV1(nil), sites...)
	mutatedSites[0].AccessBytes = 8
	if _, err := VerifyPreinjectionV1(wire, declaration, entry, mutatedSites); err == nil ||
		!strings.Contains(err.Error(), "RTM1006") {
		t.Fatalf("site mutation error = %v", err)
	}
}

func TestRuntimeObjectManifestV1ClosedTargetsAndRelocationsFailClosed(t *testing.T) {
	contract := sha256.Sum256([]byte("contract"))
	callABI := sha256.Sum256([]byte("call-abi"))
	valid := []ClosedTargetV1{{
		Namespace: ClosedTargetNamespaceLocalV1, RelocKindMask: 1,
		Name: "local_helper", UseMask: ClosedTargetUseCallV1,
		ContractDigest: contract, CallABIDigest: callABI,
	}}
	if err := ValidateClosedTargetsV1(RoleMemrtProvider, valid); err != nil {
		t.Fatalf("valid closed target: %v", err)
	}
	for name, rows := range map[string][]ClosedTargetV1{
		"provider nonlocal": {{
			Namespace: ClosedTargetNamespaceOtherRoleV1, RelocKindMask: 1,
			Name: "provider", UseMask: ClosedTargetUseCallV1,
			ContractDigest: contract, CallABIDigest: callABI,
		}},
		"reserved": {{
			Namespace: ClosedTargetNamespaceLocalV1, RelocKindMask: 1 << 7,
			Name: "__tetra_memrt_lifecycle_profile_v1", UseMask: ClosedTargetUseDataV1,
		}},
		"mixed mask": {{
			Namespace: ClosedTargetNamespaceLocalV1, RelocKindMask: (1 << 6) | (1 << 7),
			Name: "local_data", UseMask: ClosedTargetUseDataV1,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateClosedTargetsV1(RoleMemrtProvider, rows); err == nil ||
				!strings.Contains(err.Error(), "RTM1016") {
				t.Fatalf("error = %v", err)
			}
		})
	}

	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__memrt", RequirementProfile: &profile,
		Code:   []byte{0, 0, 0, 0},
		Relocs: []tobj.Reloc{{Kind: tobj.RelocCallRel32, At: 0, Name: "local_helper"}},
	}
	rows, err := CanonicalOrdinaryRelocationsV1(object, RoleMemrtProvider, valid)
	if err != nil {
		t.Fatalf("canonical relocation: %v", err)
	}
	if len(rows) != 1 || rows[0].TargetNamespace != ClosedTargetNamespaceLocalV1 {
		t.Fatalf("canonical rows = %#v", rows)
	}
	object.Relocs[0].Name = "undeclared"
	if _, err := CanonicalOrdinaryRelocationsV1(object, RoleMemrtProvider, valid); err == nil ||
		!strings.Contains(err.Error(), "RTM1016") {
		t.Fatalf("undeclared relocation error = %v", err)
	}
}

func testTrustedProviderPreimageV1(
	t *testing.T,
) ([]byte, RuntimeTrustDeclarationV1, ManifestEntryV1, []PrivilegedSiteV1) {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__memrt", CompilerVersion: "test",
		RequirementProfile: &profile,
		Code:               []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0},
		Symbols: []tobj.Symbol{{
			Name: "provider_entry", Section: tobj.SymbolSectionCodeV1, Offset: 0,
		}},
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	table, err := tobj.ObjectContractTableBytesV1(profile)
	if err != nil {
		t.Fatal(err)
	}
	declaration := RuntimeTrustDeclarationV1{
		Role: RoleMemrtProvider, Profile: ProfileStandalone, Target: TargetLinuxX64,
		GeneratorVersion: 1, RequirementBits: uint64(profile.Requirements),
		ObjectTableImage: table,
	}
	declarationDigest, err := DeclarationDigestV1(declaration)
	if err != nil {
		t.Fatal(err)
	}
	targetDigest, err := ClosedTargetSetDigestCheckedV1(RoleMemrtProvider, nil)
	if err != nil {
		t.Fatal(err)
	}
	sites := []PrivilegedSiteV1{{
		EntryIndex: 0, SiteOrdinal: 0, SourceSection: SourceSectionCodeV1,
		PatchKind: PatchX64LEAR11RIPRel32V1, InstructionOffset: 0, PatchOffset: 3,
		PatchWidth: 4, TargetKind: TargetLifecycleProfileV1,
		Formula: FormulaSPlusAMinusPNextV1, InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: AccessImmutableFieldReadV1, AccessBytes: 4,
		InstructionTemplate: LEATemplateDigestV1,
	}}
	entry := ManifestEntryV1{
		Role: RoleMemrtProvider, Profile: ProfileStandalone, Target: TargetLinuxX64,
		Module: "__memrt", GeneratorVersion: 1, TransformVersion: 1,
		CodeBytes: uint32(len(object.Code)), ObjectTableImageBytes: uint32(len(table)),
		PrivilegedSiteCount: 1, RequirementBits: uint64(profile.Requirements),
		PreinjectionWireBytes: uint64(len(wire)),
		CodeDigest:            sha256.Sum256(object.Code), RDataDigest: sha256.Sum256(nil),
		DataDigest: sha256.Sum256(nil), ObjectTableImageDigest: sha256.Sum256(table),
		OrdinaryRelocDigest:    OrdinaryRelocationDigestV1(nil),
		PrivilegedSiteDigest:   PrivilegedSiteDigestV1(sites),
		PreinjectionWireDigest: sha256.Sum256(wire),
		AllowedTargetSetDigest: targetDigest, DeclarationDigest: declarationDigest,
	}
	return wire, declaration, entry, sites
}
