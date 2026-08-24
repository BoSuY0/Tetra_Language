package linker

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

const (
	runtimeLifecycleBindingDigestHexV1 = "8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a"
	runtimeStatusABIDigestHexV1        = "422e7d3a6716ee4d5de577473226a9d9cda99490bc95ebcc570f000de263bf4e"
	runtimeRemoteRouteDigestHexV1      = "133018c09f953254c0db0fd2d4d5d0665526a3d2d6ee8a04a335fa55711a4cdb"
)

type RuntimeLifecycleRecordsV1 struct {
	ProfileBytes       []byte
	ConfigurationBytes []byte

	ProfileDigest       [32]byte
	ConfigurationDigest [32]byte
	CapabilityUnion     [32]byte
	ExpectedBoundMask   uint64
	ExpectedPresentMask uint64
}

// BuildRuntimeLifecycleRecordsV1 emits the two immutable linker-owned records.
// ordinary is the pre-trust-root object closure used for link-time profile
// selection; union is the final closure after the selected RTM declarations
// were registered before LTO.
func BuildRuntimeLifecycleRecordsV1(
	profile runtimeobjecttrust.ProfileV1,
	ordinary tobj.ObjectRequirementProfileV1,
	union tobj.ObjectRequirementProfileV1,
) (RuntimeLifecycleRecordsV1, error) {
	var output RuntimeLifecycleRecordsV1
	if err := tobj.ValidateObjectRequirementProfileV1(ordinary); err != nil {
		return output, fmt.Errorf("runtime lifecycle ordinary closure: %w", err)
	}
	if err := tobj.ValidateObjectRequirementProfileV1(union); err != nil {
		return output, fmt.Errorf("runtime lifecycle final closure: %w", err)
	}
	if ordinary.Target != "linux-x64" || union.Target != ordinary.Target {
		return output, fmt.Errorf(
			"runtime lifecycle target mismatch %q and %q",
			ordinary.Target,
			union.Target,
		)
	}
	if ordinary.Requirements&^union.Requirements != 0 {
		return output, fmt.Errorf("runtime lifecycle final union omits ordinary requirement bits")
	}

	boundMask, presentMask := runtimeLifecycleMasksV1(ordinary.Requirements)
	switch profile {
	case runtimeobjecttrust.ProfileStandalone:
		if ordinary.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) ||
			boundMask&^uint64(0x4) != 0 {
			return output, fmt.Errorf(
				"runtime lifecycle standalone profile conflicts with ordinary closure",
			)
		}
	case runtimeobjecttrust.ProfileKernelCombined:
		if !ordinary.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
			return output, fmt.Errorf(
				"runtime lifecycle kernel-combined profile lacks an ordinary kernel requirement",
			)
		}
		// V1-042 publishes only the REQUEST, ISLAND, and RUNTIME owner
		// descriptors. ActorTask and Surface remain downstream publishers, so
		// their object requirements cannot advertise bindings that do not yet
		// exist in this lifecycle transaction.
		boundMask = 0x0e
		presentMask = 0x1c
	default:
		return output, fmt.Errorf("runtime lifecycle unknown profile %d", profile)
	}

	unionTable, err := tobj.ObjectContractTableBytesV1(union)
	if err != nil {
		return output, fmt.Errorf("runtime lifecycle capability union: %w", err)
	}
	unionDigest := sha256.Sum256(unionTable)
	lifecycleDigest, err := runtimeLifecycleLiteralDigestV1(runtimeLifecycleBindingDigestHexV1)
	if err != nil {
		return output, err
	}
	statusDigest, err := runtimeLifecycleLiteralDigestV1(runtimeStatusABIDigestHexV1)
	if err != nil {
		return output, err
	}
	remoteRouteDigest, err := runtimeLifecycleLiteralDigestV1(runtimeRemoteRouteDigestHexV1)
	if err != nil {
		return output, err
	}
	memoryFull, err := runtimeLifecycleRowDigestV1(union, tobj.ObjectContractMemoryFullProviderV1)
	if err != nil {
		return output, err
	}
	registry, err := runtimeLifecycleRowDigestV1(union, tobj.ObjectContractRegistrySchemaV1)
	if err != nil {
		return output, err
	}
	processRoot, err := runtimeLifecycleRowDigestV1(union, tobj.ObjectContractMemoryProcessRootV1)
	if err != nil {
		return output, err
	}
	domainOwner, err := runtimeLifecycleRowDigestV1(union, tobj.ObjectContractMemoryDomainOwnerV1)
	if err != nil {
		return output, err
	}
	allocator, err := runtimeLifecycleRowDigestV1(
		union,
		tobj.ObjectContractMemoryAllocatorAuthorityV1,
	)
	if err != nil {
		return output, err
	}
	typedDirectory, err := runtimeLifecycleRowDigestV1(
		union,
		tobj.ObjectContractMemoryTypedOwnerDirectoryV1,
	)
	if err != nil {
		return output, err
	}

	profileBytes := make([]byte, 256)
	binary.LittleEndian.PutUint32(profileBytes[0:4], 1)
	binary.LittleEndian.PutUint32(profileBytes[4:8], uint32(len(profileBytes)))
	binary.LittleEndian.PutUint32(profileBytes[8:12], uint32(profile))
	copy(profileBytes[16:48], lifecycleDigest[:])
	copy(profileBytes[48:80], memoryFull[:])
	if profile == runtimeobjecttrust.ProfileKernelCombined {
		maintenance, rowErr := runtimeLifecycleRowDigestV1(
			union,
			tobj.ObjectContractMemrtKernelExtensionProviderV1,
		)
		if rowErr != nil {
			return output, rowErr
		}
		combined, rowErr := runtimeLifecycleRowDigestV1(union, tobj.ObjectContractKernelCombinedV1)
		if rowErr != nil {
			return output, rowErr
		}
		copy(profileBytes[80:112], maintenance[:])
		copy(profileBytes[112:144], combined[:])
	}
	copy(profileBytes[144:176], unionDigest[:])
	copy(profileBytes[176:208], registry[:])
	binary.LittleEndian.PutUint32(profileBytes[208:212], uint32(boundMask))
	binary.LittleEndian.PutUint32(profileBytes[212:216], uint32(presentMask))
	copy(profileBytes[216:248], statusDigest[:])

	configuration := make([]byte, 512)
	binary.LittleEndian.PutUint32(configuration[0:4], 3)
	binary.LittleEndian.PutUint32(configuration[4:8], uint32(len(configuration)))
	binary.LittleEndian.PutUint32(configuration[8:12], uint32(runtimeobjecttrust.TargetLinuxX64))
	binary.LittleEndian.PutUint32(configuration[12:16], 4096)
	copy(configuration[16:48], lifecycleDigest[:])
	copy(configuration[48:80], memoryFull[:])
	copy(configuration[80:112], statusDigest[:])
	copy(configuration[112:144], processRoot[:])
	copy(configuration[144:176], domainOwner[:])
	copy(configuration[176:208], allocator[:])
	copy(configuration[208:240], typedDirectory[:])
	copy(configuration[240:272], remoteRouteDigest[:])
	if ordinary.HasRequirement(tobj.ObjectRequirementIslandBackingV1) {
		islandLayout, rowErr := runtimeLifecycleRowDigestV1(
			union,
			tobj.ObjectContractIslandLayoutV1,
		)
		if rowErr != nil {
			return output, rowErr
		}
		islandProvider, rowErr := runtimeLifecycleRowDigestV1(
			union,
			tobj.ObjectContractIslandBackingProviderV1,
		)
		if rowErr != nil {
			return output, rowErr
		}
		copy(configuration[272:304], islandLayout[:])
		copy(configuration[304:336], islandProvider[:])
	}
	if profile == runtimeobjecttrust.ProfileKernelCombined {
		combined, rowErr := runtimeLifecycleRowDigestV1(union, tobj.ObjectContractKernelCombinedV1)
		if rowErr != nil {
			return output, rowErr
		}
		copy(configuration[336:368], combined[:])
	}
	copy(configuration[368:400], registry[:])
	copy(configuration[400:432], unionDigest[:])
	binary.LittleEndian.PutUint32(configuration[432:436], uint32(profile))
	binary.LittleEndian.PutUint32(configuration[436:440], 8192)
	binary.LittleEndian.PutUint32(configuration[440:444], 4096)
	binary.LittleEndian.PutUint32(configuration[444:448], 4104)
	binary.LittleEndian.PutUint32(configuration[448:452], 4104)
	binary.LittleEndian.PutUint32(configuration[452:456], 5)
	binary.LittleEndian.PutUint32(configuration[456:460], 16384)
	binary.LittleEndian.PutUint32(configuration[460:464], 128)
	binary.LittleEndian.PutUint64(configuration[464:472], 1<<32)
	if ordinary.HasRequirement(tobj.ObjectRequirementIslandBackingV1) {
		binary.LittleEndian.PutUint64(configuration[472:480], 1<<32)
	}
	binary.LittleEndian.PutUint64(configuration[480:488], presentMask)
	binary.LittleEndian.PutUint64(configuration[488:496], boundMask)
	binary.LittleEndian.PutUint64(configuration[496:504], 525376)
	binary.LittleEndian.PutUint64(configuration[504:512], 528384)

	output.ProfileBytes = profileBytes
	output.ConfigurationBytes = configuration
	output.ProfileDigest = sha256.Sum256(profileBytes)
	output.ConfigurationDigest = sha256.Sum256(configuration)
	output.CapabilityUnion = unionDigest
	output.ExpectedBoundMask = boundMask
	output.ExpectedPresentMask = presentMask
	return output, nil
}

func runtimeLifecycleMasksV1(requirements tobj.ObjectRequirementV1) (uint64, uint64) {
	var bound uint64
	if requirements&tobj.ObjectRequirementOwnerActorTaskV1 != 0 {
		bound |= 1 << 0
	}
	if requirements&tobj.ObjectRequirementOwnerRequestV1 != 0 {
		bound |= 1 << 1
	}
	if requirements&tobj.ObjectRequirementOwnerIslandV1 != 0 {
		bound |= 1 << 2
	}
	if requirements&tobj.ObjectRequirementOwnerRuntimeV1 != 0 {
		bound |= 1 << 3
	}
	if requirements&tobj.ObjectRequirementOwnerSurfaceRenderV1 != 0 {
		bound |= 1 << 4
	}
	if requirements&tobj.ObjectRequirementOwnerSurfaceTextV1 != 0 {
		bound |= 1 << 5
	}
	var present uint64
	if bound&(1<<4|1<<5) == 1<<4|1<<5 {
		present |= 1 << 0
	}
	if bound&1 != 0 {
		present |= 1 << 1
	}
	if bound&(1<<3) != 0 {
		present |= 1 << 2
	}
	if bound&(1<<2) != 0 {
		present |= 1 << 3
	}
	if bound&(1<<1) != 0 {
		present |= 1 << 4
	}
	return bound, present
}

func runtimeLifecycleRowDigestV1(
	profile tobj.ObjectRequirementProfileV1,
	kind tobj.ObjectContractKindV1,
) ([32]byte, error) {
	for _, row := range profile.Rows {
		if row.Kind == kind {
			if row.Digest == ([32]byte{}) {
				break
			}
			return row.Digest, nil
		}
	}
	return [32]byte{}, fmt.Errorf("runtime lifecycle final union lacks contract kind %d", kind)
}

func runtimeLifecycleLiteralDigestV1(value string) ([32]byte, error) {
	var digest [32]byte
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != len(digest) {
		return digest, fmt.Errorf("runtime lifecycle invalid compiled digest authority")
	}
	copy(digest[:], raw)
	return digest, nil
}
