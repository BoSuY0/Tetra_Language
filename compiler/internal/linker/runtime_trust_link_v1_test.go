package linker

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1LinuxLinkInjectsRecordsAndTrustedRoles(t *testing.T) {
	object := objectContractFixtureV1(t, "app", "a", "A")
	image, err := LinkLinuxX64RuntimeTrustV1(
		runtimeTrustLinkObjectsV1(t, object),
		"main",
		runtimeobjecttrust.ProfileStandalone,
	)
	if err != nil {
		t.Fatalf("runtime trust link: %v", err)
	}
	if !image.LifecycleV1 || image.Lifecycle == nil {
		t.Fatal("runtime trust link omitted lifecycle metadata")
	}
	metadata := image.Lifecycle
	if metadata.ManifestDigest == ([32]byte{}) || metadata.CapabilityUnionDigest == ([32]byte{}) {
		t.Fatal("runtime trust link omitted manifest or capability-union identity")
	}
	profileAt := int(metadata.ProfileRDataOffset)
	configurationAt := int(metadata.ConfigurationRDataOffset)
	if profileAt < 0 || profileAt+256 > len(image.RData) ||
		configurationAt < 0 || configurationAt+512 > len(image.RData) {
		t.Fatalf(
			"lifecycle RData offsets = %d/%d for %d bytes",
			profileAt,
			configurationAt,
			len(image.RData),
		)
	}
	if got := binary.LittleEndian.Uint32(image.RData[profileAt+8 : profileAt+12]); got != uint32(
		runtimeobjecttrust.ProfileStandalone,
	) {
		t.Fatalf("linked profile = %d, want standalone", got)
	}
	if got := image.RData[profileAt+144 : profileAt+176]; !bytes.Equal(
		got,
		metadata.CapabilityUnionDigest[:],
	) {
		t.Fatalf("profile capability digest = %x, want %x", got, metadata.CapabilityUnionDigest)
	}
	if got := image.RData[configurationAt+400 : configurationAt+432]; !bytes.Equal(
		got,
		metadata.CapabilityUnionDigest[:],
	) {
		t.Fatalf(
			"configuration capability digest = %x, want %x",
			got,
			metadata.CapabilityUnionDigest,
		)
	}
	if len(image.Code) <= len(object.Code) ||
		metadata.FreezeHelperCodeOffset >= uint64(len(image.Code)) {
		t.Fatalf(
			"trusted code extent/helper offset = %d/%d",
			len(image.Code),
			metadata.FreezeHelperCodeOffset,
		)
	}
}

func TestRuntimeObjectManifestV1LinuxLinkRejectsProfileAndDynamicSubstitution(t *testing.T) {
	baseline := objectContractFixtureV1(t, "app", "a", "A")
	if _, err := LinkLinuxX64RuntimeTrustV1(
		runtimeTrustLinkObjectsV1(t, baseline),
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	); err == nil {
		t.Fatal("kernel-combined link accepted a standalone ordinary closure")
	}

	dynamic := objectContractFixtureV1(t, "app", "a", "A")
	dynamic.Relocs = []tobj.Reloc{{Kind: tobj.RelocImportCallRel32, At: 0, Name: "libc.so.6:puts"}}
	dynamic.Code = make([]byte, 5)
	if _, err := LinkLinuxX64RuntimeTrustV1(
		runtimeTrustLinkObjectsV1(t, dynamic),
		"main",
		runtimeobjecttrust.ProfileStandalone,
	); err == nil {
		t.Fatal("runtime trust link accepted a dynamic import")
	}
}
