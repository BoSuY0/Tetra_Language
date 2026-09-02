package cache

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

type runtimeTrustCacheIdentityV1 struct {
	ManifestDigest       [32]byte
	ProducerSetDigest    [32]byte
	ArchitectureDigest   [32]byte
	RegistrySchemaDigest [32]byte
	ObjectFormat         string
	TargetID             uint32
	TransformVersion     uint32
}

func currentRuntimeTrustCacheIdentityV1(target string) (runtimeTrustCacheIdentityV1, error) {
	var targetID runtimeobjecttrust.TargetIDV1
	switch target {
	case "linux-x64":
		targetID = runtimeobjecttrust.TargetLinuxX64
	case "macos-x64":
		targetID = runtimeobjecttrust.TargetMacOSX64
	case "windows-x64":
		targetID = runtimeobjecttrust.TargetWindowsX64
	case "wasm32-wasi":
		targetID = runtimeobjecttrust.TargetWasm32WASI
	case "wasm32-web":
		targetID = runtimeobjecttrust.TargetWasm32Web
	case "linux-x32", "linux-x86":
		registry, err := tobj.ParseContractDigest(
			"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
		)
		if err != nil {
			return runtimeTrustCacheIdentityV1{}, err
		}
		manifest := sha256.Sum256(
			[]byte("tetra.runtime-object.linux-non-x64-denial.v1\x00" + target),
		)
		producer := sha256.Sum256(
			[]byte("tetra.runtime-object.linux-non-x64-producer.v1\x00" + target),
		)
		return runtimeTrustCacheIdentityV1{
			ManifestDigest: manifest, ProducerSetDigest: producer,
			ArchitectureDigest:   runtimeobjecttrust.ArchitectureContractDigestV1,
			RegistrySchemaDigest: registry,
			ObjectFormat:         tobj.ObjectFormatIdentityV9,
			TransformVersion:     1,
		}, nil
	default:
		return runtimeTrustCacheIdentityV1{}, fmt.Errorf(
			"cache runtime trust: unsupported target %q",
			target,
		)
	}
	bundle, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(targetID)
	if err != nil {
		return runtimeTrustCacheIdentityV1{}, fmt.Errorf("cache runtime trust: %w", err)
	}
	return runtimeTrustCacheIdentityV1{
		ManifestDigest:       bundle.ManifestDigest,
		ProducerSetDigest:    bundle.Manifest.ProducerSetDigest,
		ArchitectureDigest:   bundle.Manifest.ArchitectureContractDigest,
		RegistrySchemaDigest: bundle.Manifest.ObjectContractRegistrySchemaDigest,
		ObjectFormat:         tobj.ObjectFormatIdentityV9,
		TargetID:             uint32(targetID),
		TransformVersion:     1,
	}, nil
}

func runtimeTrustCacheIdentityBytesV1(identity runtimeTrustCacheIdentityV1) ([]byte, error) {
	if len(identity.ObjectFormat) == 0 || len(identity.ObjectFormat) > 127 ||
		identity.TransformVersion == 0 {
		return nil, fmt.Errorf("cache runtime trust: malformed identity")
	}
	preimage := []byte("tetra.cache.runtime-object-trust.v1\x00")
	preimage = binary.LittleEndian.AppendUint32(preimage, identity.TargetID)
	preimage = binary.LittleEndian.AppendUint32(preimage, identity.TransformVersion)
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(identity.ObjectFormat)))
	preimage = append(preimage, identity.ObjectFormat...)
	preimage = append(preimage, identity.ManifestDigest[:]...)
	preimage = append(preimage, identity.ProducerSetDigest[:]...)
	preimage = append(preimage, identity.ArchitectureDigest[:]...)
	preimage = append(preimage, identity.RegistrySchemaDigest[:]...)
	return preimage, nil
}
