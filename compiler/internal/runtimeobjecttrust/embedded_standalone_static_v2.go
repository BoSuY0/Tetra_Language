package runtimeobjecttrust

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"runtime"
	"runtime/debug"
	"sync"
)

var verifyCompiledStandaloneStaticSettings = sync.OnceValue(func() error {
	info, ok := debug.ReadBuildInfo()
	return validateStandaloneStaticBuildInfoV2(info, ok)
})

var readCompiledStandaloneStaticBundle = sync.OnceValues(func() (EmbeddedBundleV1, error) {
	return verifyStandaloneStaticCompiledV2(
		embeddedLinuxX64StandaloneStaticManifestBytesV2,
		embeddedLinuxX64StandaloneStaticManifestDigestV2,
		embeddedLinuxX64StandaloneStaticProducerSetDigestV2,
		embeddedLinuxX64StandaloneStaticDeclarationsV2,
	)
})

// EmbeddedLinuxX64StandaloneStaticBundleV2 checks the compiled build mode and
// parses the versioned root once and returns an owned copy. The
// selected binary still needs the separately audited source and build receipt.
func EmbeddedLinuxX64StandaloneStaticBundleV2() (EmbeddedBundleV1, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || !standaloneStaticCGO0V2() {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1011 unsupported_target_privilege: standalone static V2 requires linux/amd64 without cgo",
		)
	}
	if err := verifyCompiledStandaloneStaticSettings(); err != nil {
		return EmbeddedBundleV1{}, err
	}
	if embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2 == ([32]byte{}) {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1003 manifest_digest_mismatch: standalone static V2 source digest is absent",
		)
	}
	bundle, err := readCompiledStandaloneStaticBundle()
	if err != nil {
		return EmbeddedBundleV1{}, err
	}
	return cloneEmbeddedBundleV1(bundle), nil
}

// ReadBuildInfo is evidence of the compiler settings recorded in this Go
// binary. It is not a proof that arbitrary source bytes or a caller-supplied
// binary were produced by the approved repository build workflow.
func validateStandaloneStaticBuildInfoV2(info *debug.BuildInfo, ok bool) error {
	if !ok || info == nil || info.GoVersion != "go1.26.5-X:nodwarf5" {
		return fmt.Errorf(
			"RTM1011 unsupported_target_privilege: standalone static V2 Go distribution differs",
		)
	}
	want := map[string]string{
		"-buildmode": "exe", "-compiler": "gc",
		"CGO_ENABLED": "0", "GOARCH": "amd64", "GOAMD64": "v1",
		"GOEXPERIMENT": "nodwarf5", "GOOS": "linux",
	}
	seen := make(map[string]bool, len(want))
	for _, setting := range info.Settings {
		expected, known := want[setting.Key]
		if !known || seen[setting.Key] || setting.Value != expected {
			return fmt.Errorf(
				"RTM1011 unsupported_target_privilege: standalone static V2 build setting %q differs",
				setting.Key,
			)
		}
		seen[setting.Key] = true
	}
	if len(seen) != len(want) {
		return fmt.Errorf(
			"RTM1011 unsupported_target_privilege: standalone static V2 build setting is absent",
		)
	}
	return nil
}

// verifyStandaloneStaticCompiledV2 is a private parser for the separately
// generated Linux root. It does not select that root or authorize a link.
func verifyStandaloneStaticCompiledV2(
	raw []byte,
	wantManifest [32]byte,
	wantProducer [32]byte,
	records []embeddedDeclarationRecordV1,
) (EmbeddedBundleV1, error) {
	if len(raw) == 0 || len(records) != 4 || wantManifest == ([32]byte{}) ||
		wantProducer == ([32]byte{}) {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1003 manifest_digest_mismatch: standalone static V2 root is incomplete",
		)
	}
	got := sha256.Sum256(raw)
	if subtle.ConstantTimeCompare(got[:], wantManifest[:]) != 1 {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1003 manifest_digest_mismatch: standalone static V2 bytes",
		)
	}
	manifest, err := ParseManifestV1(raw)
	if err != nil {
		return EmbeddedBundleV1{}, err
	}
	if manifest.Target != TargetLinuxX64 || len(manifest.Entries) != 4 ||
		manifest.ProducerSetDigest != wantProducer {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1003 manifest_digest_mismatch: standalone static V2 identity",
		)
	}
	declarations := make([]RuntimeTrustDeclarationV1, 4)
	for index, record := range records {
		entry := manifest.Entries[index]
		wantGenerator := uint32(1)
		if index == 0 {
			wantGenerator = 2
		}
		if entry.Role != RoleV1(1+index/2) || entry.Profile != ProfileV1(1+index%2) ||
			entry.Target != TargetLinuxX64 || entry.GeneratorVersion != wantGenerator ||
			record.EntryIndex != uint32(index) {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: standalone static V2 role order",
			)
		}
		if index > 0 && entry != verifiedEmbeddedBundlesV1[0].Manifest.Entries[index] {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: frozen V1 role changed",
			)
		}
		digest := sha256.Sum256(record.Bytes)
		if subtle.ConstantTimeCompare(digest[:], record.Digest[:]) != 1 ||
			subtle.ConstantTimeCompare(digest[:], entry.DeclarationDigest[:]) != 1 {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: standalone static V2 declaration digest",
			)
		}
		declaration, err := ParseDeclarationV1(record.Bytes)
		if err != nil {
			return EmbeddedBundleV1{}, err
		}
		if declaration.Role != entry.Role || declaration.Profile != entry.Profile ||
			declaration.Target != entry.Target || declaration.GeneratorVersion != entry.GeneratorVersion ||
			declaration.RequirementBits != entry.RequirementBits {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: standalone static V2 declaration identity",
			)
		}
		declarations[index] = cloneRuntimeTrustDeclarationV1(declaration)
	}
	return EmbeddedBundleV1{
		Manifest:       manifest,
		ManifestBytes:  append([]byte(nil), raw...),
		ManifestDigest: got,
		Declarations:   declarations,
	}, nil
}
