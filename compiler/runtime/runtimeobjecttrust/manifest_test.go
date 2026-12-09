package runtimeobjecttrust

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"testing"
)

func TestManifestV1DenialRoundTripExact(t *testing.T) {
	manifest := ManifestV1{
		Target:                             TargetMacOSX64,
		ToolchainContractDigest:            testDigestV1("toolchain"),
		ArchitectureContractDigest:         ArchitectureContractDigestV1,
		ObjectContractRegistrySchemaDigest: testDigestV1("registry"),
		ProducerSetDigest:                  testDigestV1("producer"),
	}
	raw, err := MarshalManifestV1(manifest)
	if err != nil {
		t.Fatalf("marshal denial manifest: %v", err)
	}
	if len(raw) != ManifestHeaderBytesV1 {
		t.Fatalf("denial manifest bytes = %d, want %d", len(raw), ManifestHeaderBytesV1)
	}
	parsed, err := ParseManifestV1(raw)
	if err != nil {
		t.Fatalf("parse denial manifest: %v", err)
	}
	if parsed.Target != TargetMacOSX64 || len(parsed.Entries) != 0 || len(parsed.Sites) != 0 {
		t.Fatalf("unexpected denial manifest: %#v", parsed)
	}
	reencoded, err := MarshalManifestV1(parsed)
	if err != nil {
		t.Fatalf("remarshal denial manifest: %v", err)
	}
	if !bytes.Equal(raw, reencoded) {
		t.Fatal("denial manifest did not round-trip byte-exact")
	}
}

func TestManifestV1LinuxPositiveRequiresExactCartesianAndSites(t *testing.T) {
	manifest := testLinuxManifestV1(t)
	raw, err := MarshalManifestV1(manifest)
	if err != nil {
		t.Fatalf("marshal Linux manifest: %v", err)
	}
	wantBytes := ManifestHeaderBytesV1 + 4*ManifestEntryBytesV1 + 4*ManifestSiteBytesV1
	if len(raw) != wantBytes {
		t.Fatalf("Linux manifest bytes = %d, want %d", len(raw), wantBytes)
	}
	parsed, err := ParseManifestV1(raw)
	if err != nil {
		t.Fatalf("parse Linux manifest: %v", err)
	}
	if len(parsed.Entries) != 4 || len(parsed.Sites) != 4 {
		t.Fatalf("Linux cardinality = %d/%d, want 4/4", len(parsed.Entries), len(parsed.Sites))
	}

	broken := append([]byte(nil), raw...)
	firstEntry := ManifestHeaderBytesV1
	binary.LittleEndian.PutUint32(broken[firstEntry:firstEntry+4], uint32(RoleLifecycleCoordinator))
	if _, err := ParseManifestV1(broken); err == nil ||
		!strings.Contains(err.Error(), "entry order") {
		t.Fatalf("role-order mutation error = %v", err)
	}

	broken = append([]byte(nil), raw...)
	firstSite := ManifestHeaderBytesV1 + 4*ManifestEntryBytesV1
	binary.LittleEndian.PutUint32(broken[firstSite+4:firstSite+8], 1)
	if _, err := ParseManifestV1(broken); err == nil ||
		!strings.Contains(err.Error(), "privileged site digest") {
		t.Fatalf("site ordinal mutation error = %v", err)
	}
}

func TestManifestV1RejectsTrailingReservedAndPositiveNonLinux(t *testing.T) {
	denial, err := MarshalManifestV1(ManifestV1{
		Target:                             TargetWindowsX64,
		ToolchainContractDigest:            testDigestV1("toolchain"),
		ArchitectureContractDigest:         ArchitectureContractDigestV1,
		ObjectContractRegistrySchemaDigest: testDigestV1("registry"),
		ProducerSetDigest:                  testDigestV1("producer"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifestV1(append(denial, 0)); err == nil ||
		!strings.Contains(err.Error(), "manifest_bytes") {
		t.Fatalf("trailing-byte error = %v", err)
	}
	broken := append([]byte(nil), denial...)
	broken[60] = 1
	if _, err := ParseManifestV1(broken); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("reserved-byte error = %v", err)
	}

	positive := testLinuxManifestV1(t)
	positive.Target = TargetWindowsX64
	if _, err := MarshalManifestV1(positive); err == nil ||
		!strings.Contains(err.Error(), "denial target") {
		t.Fatalf("positive non-Linux error = %v", err)
	}
}

func testLinuxManifestV1(t *testing.T) ManifestV1 {
	t.Helper()
	sites := make([]PrivilegedSiteV1, 4)
	entries := make([]ManifestEntryV1, 4)
	roles := []RoleV1{
		RoleMemrtProvider,
		RoleMemrtProvider,
		RoleLifecycleCoordinator,
		RoleLifecycleCoordinator,
	}
	profiles := []ProfileV1{
		ProfileStandalone,
		ProfileKernelCombined,
		ProfileStandalone,
		ProfileKernelCombined,
	}
	for index := range entries {
		site := PrivilegedSiteV1{
			EntryIndex:          uint32(index),
			SiteOrdinal:         0,
			SourceSection:       SourceSectionCodeV1,
			PatchKind:           PatchX64LEAR11RIPRel32V1,
			InstructionOffset:   0,
			PatchOffset:         3,
			PatchWidth:          4,
			TargetKind:          TargetLifecycleProfileV1,
			TargetOffset:        0,
			Formula:             FormulaSPlusAMinusPNextV1,
			InstructionBytes:    7,
			DisplacementOffset:  3,
			AccessClass:         AccessImmutableFieldReadV1,
			AccessBytes:         4,
			InstructionTemplate: LEATemplateDigestV1,
		}
		code := []byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0}
		if roles[index] == RoleLifecycleCoordinator {
			code = []byte{0xe8, 0, 0, 0, 0}
			site.PatchKind = PatchX64CallRel32V1
			site.PatchOffset = 1
			site.TargetKind = TargetPrivateFreezeHelperCodeV1
			site.InstructionBytes = 5
			site.DisplacementOffset = 1
			site.AccessClass = AccessFreezeTransactionCallV1
			site.AccessBytes = 0
			site.InstructionTemplate = CallTemplateDigestV1
		}
		if roles[index] == RoleLifecycleCoordinator && profiles[index] == ProfileKernelCombined {
			code = append(code, 0x0f, 0x05)
		}
		sites[index] = site
		table := make([]byte, 16)
		binary.LittleEndian.PutUint32(table[0:4], 1)
		entry := ManifestEntryV1{
			Role:                   roles[index],
			Profile:                profiles[index],
			Target:                 TargetLinuxX64,
			Module:                 ModuleForRoleV1(roles[index]),
			GeneratorVersion:       1,
			TransformVersion:       1,
			CodeBytes:              uint32(len(code)),
			ObjectTableImageBytes:  uint32(len(table)),
			PrivilegedSiteFirst:    uint32(index),
			PrivilegedSiteCount:    1,
			PreinjectionWireBytes:  1,
			CodeDigest:             sha256.Sum256(code),
			RDataDigest:            sha256.Sum256(nil),
			DataDigest:             sha256.Sum256(nil),
			ObjectTableImageDigest: sha256.Sum256(table),
			OrdinaryRelocDigest:    OrdinaryRelocationDigestV1(nil),
			PrivilegedSiteDigest:   PrivilegedSiteDigestV1([]PrivilegedSiteV1{site}),
			PreinjectionWireDigest: sha256.Sum256([]byte{byte(index + 1)}),
			AllowedTargetSetDigest: ClosedTargetSetDigestV1(nil),
			DeclarationDigest:      testDigestV1("declaration-" + string(rune('0'+index))),
		}
		if roles[index] == RoleLifecycleCoordinator && profiles[index] == ProfileKernelCombined {
			entry.EvidenceStopSyscallOffset = 5
		}
		entries[index] = entry
	}
	return ManifestV1{
		Target:                             TargetLinuxX64,
		ToolchainContractDigest:            testDigestV1("toolchain"),
		ArchitectureContractDigest:         ArchitectureContractDigestV1,
		ObjectContractRegistrySchemaDigest: testDigestV1("registry"),
		ProducerSetDigest:                  testDigestV1("producer"),
		Entries:                            entries,
		Sites:                              sites,
	}
}

func testDigestV1(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}
