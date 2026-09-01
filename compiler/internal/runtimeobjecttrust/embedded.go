package runtimeobjecttrust

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
)

type EmbeddedBundleV1 struct {
	Manifest       ManifestV1
	ManifestBytes  []byte
	ManifestDigest [32]byte
	Declarations   []RuntimeTrustDeclarationV1
}

var verifiedEmbeddedBundlesV1 [5]EmbeddedBundleV1

func init() {
	for target := TargetLinuxX64; target <= TargetWasm32Web; target++ {
		bundle, err := verifyEmbeddedBundleV1(target)
		if err != nil {
			panic(err)
		}
		verifiedEmbeddedBundlesV1[int(target)-1] = bundle
	}
}

// EmbeddedBundleForTargetV1 returns a defensive copy of the startup-verified
// compiled trust root. There is no path, environment, network, or flag input.
func EmbeddedBundleForTargetV1(target TargetIDV1) (EmbeddedBundleV1, error) {
	if target < TargetLinuxX64 || target > TargetWasm32Web {
		return EmbeddedBundleV1{}, fmt.Errorf("RTM1013 malformed_manifest: target %d", target)
	}
	return cloneEmbeddedBundleV1(verifiedEmbeddedBundlesV1[int(target)-1]), nil
}

// RequireLifecyclePrivilegeV1 is the explicit capability selection gate. An
// ordinary non-Linux build remains valid, but asking that build for lifecycle
// privilege consumes its compiled zero-entry denial manifest and fails closed.
func RequireLifecyclePrivilegeV1(target TargetIDV1) error {
	bundle, err := EmbeddedBundleForTargetV1(target)
	if err != nil {
		return fmt.Errorf("RTM1013 malformed_manifest: %w", err)
	}
	if target != TargetLinuxX64 || len(bundle.Manifest.Entries) == 0 {
		return fmt.Errorf(
			"RTM1011 unsupported_target_privilege: target %s uses an exact zero-entry denial manifest",
			TargetNameV1(target),
		)
	}
	return nil
}

func verifyEmbeddedBundleV1(target TargetIDV1) (EmbeddedBundleV1, error) {
	var raw []byte
	var wantDigest [32]byte
	var declarationRecords []embeddedDeclarationRecordV1
	if target == TargetLinuxX64 {
		raw = embeddedLinuxX64ManifestBytesV1
		wantDigest = embeddedLinuxX64ManifestDigestV1
		declarationRecords = embeddedLinuxX64DeclarationsV1
	} else {
		var ok bool
		raw, ok = embeddedDenialManifestBytesV1[target]
		if !ok {
			return EmbeddedBundleV1{}, fmt.Errorf("RTM1004 entry_missing_or_duplicate: denial target %d", target)
		}
		wantDigest, ok = embeddedDenialManifestDigestsV1[target]
		if !ok {
			return EmbeddedBundleV1{}, fmt.Errorf("RTM1003 manifest_digest_mismatch: denial target %d digest absent", target)
		}
	}
	gotDigest := sha256.Sum256(raw)
	if subtle.ConstantTimeCompare(gotDigest[:], wantDigest[:]) != 1 {
		return EmbeddedBundleV1{}, fmt.Errorf("RTM1003 manifest_digest_mismatch: target %d", target)
	}
	manifest, err := ParseManifestV1(raw)
	if err != nil {
		return EmbeddedBundleV1{}, err
	}
	if manifest.Target != target {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1003 manifest_digest_mismatch: embedded target relabel",
		)
	}
	if target != TargetLinuxX64 {
		if len(declarationRecords) != 0 || len(manifest.Entries) != 0 || len(manifest.Sites) != 0 {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1011 unsupported_target_privilege: denial target has positive data",
			)
		}
		return EmbeddedBundleV1{
			Manifest: manifest, ManifestBytes: append([]byte(nil), raw...), ManifestDigest: gotDigest,
		}, nil
	}
	if manifest.ProducerSetDigest != embeddedLinuxX64ProducerSetDigestV1 {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1003 manifest_digest_mismatch: producer-set binding",
		)
	}
	if len(declarationRecords) != len(manifest.Entries) {
		return EmbeddedBundleV1{}, fmt.Errorf(
			"RTM1015 declaration_or_union_mismatch: embedded declaration count",
		)
	}
	declarations := make([]RuntimeTrustDeclarationV1, len(declarationRecords))
	for index, record := range declarationRecords {
		if record.EntryIndex != uint32(index) {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: embedded declaration order",
			)
		}
		digest := sha256.Sum256(record.Bytes)
		if subtle.ConstantTimeCompare(digest[:], record.Digest[:]) != 1 ||
			subtle.ConstantTimeCompare(
				digest[:],
				manifest.Entries[index].DeclarationDigest[:],
			) != 1 {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: embedded declaration digest %d",
				index,
			)
		}
		declaration, err := ParseDeclarationV1(record.Bytes)
		if err != nil {
			return EmbeddedBundleV1{}, err
		}
		entry := manifest.Entries[index]
		if declaration.Role != entry.Role || declaration.Profile != entry.Profile ||
			declaration.Target != entry.Target || declaration.GeneratorVersion != entry.GeneratorVersion ||
			declaration.RequirementBits != entry.RequirementBits {
			return EmbeddedBundleV1{}, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: embedded declaration identity %d",
				index,
			)
		}
		declarations[index] = cloneRuntimeTrustDeclarationV1(declaration)
	}
	return EmbeddedBundleV1{
		Manifest: manifest, ManifestBytes: append([]byte(nil), raw...),
		ManifestDigest: gotDigest, Declarations: declarations,
	}, nil
}

func cloneEmbeddedBundleV1(bundle EmbeddedBundleV1) EmbeddedBundleV1 {
	bundle.ManifestBytes = append([]byte(nil), bundle.ManifestBytes...)
	bundle.Manifest.Entries = append([]ManifestEntryV1(nil), bundle.Manifest.Entries...)
	bundle.Manifest.Sites = append([]PrivilegedSiteV1(nil), bundle.Manifest.Sites...)
	bundle.Declarations = append([]RuntimeTrustDeclarationV1(nil), bundle.Declarations...)
	for index := range bundle.Declarations {
		bundle.Declarations[index] = cloneRuntimeTrustDeclarationV1(bundle.Declarations[index])
	}
	return bundle
}

func cloneRuntimeTrustDeclarationV1(
	declaration RuntimeTrustDeclarationV1,
) RuntimeTrustDeclarationV1 {
	declaration.ObjectTableImage = append([]byte(nil), declaration.ObjectTableImage...)
	declaration.ClosedTargets = append([]ClosedTargetV1(nil), declaration.ClosedTargets...)
	return declaration
}
