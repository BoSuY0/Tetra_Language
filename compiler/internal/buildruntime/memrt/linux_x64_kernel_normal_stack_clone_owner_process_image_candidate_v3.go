package memrt

import (
	"bytes"
	"crypto/sha256"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This fixed unselected variant changes only the resource-dependent reclaim
// entry. It shares the genuine V2 lease, charged ledger and five unchanged
// operations. A canonical provider must include exactly one of the variants.
// The process-image record is accounting evidence, never release authority.
const (
	KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3 = "__memrt_kernel_normal_stack_" +
		"reclaim_clone_owner_process_image_candidate_v3"
	KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3 = "__rtm_actor_runtime_process_" +
		"image_resource_get_v4"
	KernelNormalStackCloneOwnerProcessImageResourceReturnSymbolV3 = "__memrt_actor_runtime_process_" +
		"image_resource_get_return_candidate_v3"
)

type kernelNormalStackCloneOwnerResourceKindV3 uint8

const (
	cloneStackStaticImageResourceV2 kernelNormalStackCloneOwnerResourceKindV3 = iota
	cloneStackProcessImageResourceV3
)

func validKernelNormalStackCloneOwnerResourceKindV3(
	kind kernelNormalStackCloneOwnerResourceKindV3,
) bool {
	return kind == cloneStackStaticImageResourceV2 || kind == cloneStackProcessImageResourceV3
}

// BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3 emits the
// actual common charged owner and a distinct row4 resource receiver. Its two
// final BUSY fences remain unconditional. It accepts neither a policy nor a
// source object, report, row, address, writer assertion or authority flag.
func BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	object, _, err := buildLinuxX64KernelNormalStackCloneOwnerForResourceV3(
		identity,
		bindings,
		cloneStackProcessImageResourceV3,
	)
	return object, err
}

func ValidateLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	candidate *tobj.Object,
) error {
	if candidate == nil {
		return fmt.Errorf("clone stack process image v3: object absent")
	}
	want, err := BuildLinuxX64KernelNormalStackCloneOwnerProcessImageCandidateV3(identity, bindings)
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("clone stack process image v3: actual constructor differs")
	}
	return nil
}

// The V2 observation geometry still describes the same native row/generation
// and final refusal instructions. These detached copies grant no authority.
func LinuxX64KernelNormalStackCloneOwnerProcessImageReceiverSitesV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) ([]KernelNormalStackCloneOwnerReceiverEntryV2, error) {
	_, sites, err := buildLinuxX64KernelNormalStackCloneOwnerForResourceV3(
		identity,
		bindings,
		cloneStackProcessImageResourceV3,
	)
	if err != nil {
		return nil, err
	}
	return append([]KernelNormalStackCloneOwnerReceiverEntryV2(nil), sites...), nil
}

func kernelNormalStackCloneOwnerReclaimNameForResourceV3(
	kind kernelNormalStackCloneOwnerResourceKindV3,
) string {
	switch kind {
	case cloneStackStaticImageResourceV2:
		return KernelNormalStackCloneOwnerReclaimSymbolV2
	case cloneStackProcessImageResourceV3:
		return KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3
	default:
		panic("clone stack: unchecked compiler resource kind")
	}
}

func kernelNormalStackCloneOwnerResourceGetterForKindV3(
	kind kernelNormalStackCloneOwnerResourceKindV3,
) (string, string) {
	switch kind {
	case cloneStackStaticImageResourceV2:
		return KernelNormalStackCloneOwnerImageResourceGetterSymbolV2,
			KernelNormalStackCloneOwnerImageResourceReturnSymbolV2
	case cloneStackProcessImageResourceV3:
		return KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3,
			KernelNormalStackCloneOwnerProcessImageResourceReturnSymbolV3
	default:
		panic("clone stack: unchecked compiler resource kind")
	}
}

type kernelNormalStackCloneOwnerResourceFieldV3 struct {
	offset int32
	value  uint64
}

func kernelNormalStackCloneOwnerResourceFieldsV3(
	kind kernelNormalStackCloneOwnerResourceKindV3,
) []kernelNormalStackCloneOwnerResourceFieldV3 {
	switch kind {
	case cloneStackStaticImageResourceV2:
		// Preserve the predecessor's full scalar order and literal values.
		return []kernelNormalStackCloneOwnerResourceFieldV3{
			{0, 0x000033494d525441}, {8, 3}, {16, 192}, {24, 2}, {32, 11},
			{40, 8423424}, {48, 8425472}, {56, 2048}, {64, 4096}, {72, 1}, {176, 0}, {184, 0},
		}
	case cloneStackProcessImageResourceV3:
		fixed := runtimeabi.RuntimeProcessImageResourceFixedFieldsV2()
		fields := make([]kernelNormalStackCloneOwnerResourceFieldV3, 0, len(fixed)+2)
		for index, value := range fixed {
			fields = append(fields, kernelNormalStackCloneOwnerResourceFieldV3{int32(index * 8), value})
		}
		return append(
			fields,
			kernelNormalStackCloneOwnerResourceFieldV3{
				runtimeabi.RuntimeProcessImageResourceReservedOffsetV2,
				0,
			},
			kernelNormalStackCloneOwnerResourceFieldV3{
				runtimeabi.RuntimeProcessImageResourceReservedOffsetV2 + 8,
				0,
			},
		)
	default:
		panic("clone stack: unchecked compiler resource kind")
	}
}

func verifyKernelNormalStackCloneOwnerProcessImageABIV3() error {
	contract := runtimeabi.RuntimeProcessImageLifetimeReportContractPreimageV2()
	policy := runtimeabi.RuntimeProcessImageResourcePolicyPreimageV2()
	wantContract, err := tobj.ParseContractDigest(
		"sha256:" + runtimeabi.RuntimeProcessImageLifetimeReportContractSHA256V2,
	)
	if err != nil {
		return err
	}
	wantPolicy, err := tobj.ParseContractDigest(
		"sha256:" + runtimeabi.RuntimeProcessImageResourcePolicySHA256V2,
	)
	if err != nil {
		return err
	}
	wantOrigin, err := tobj.ParseContractDigest(
		"sha256:" + runtimeabi.RuntimeProcessImageResourceNativeOriginContractSHA256V2,
	)
	if err != nil {
		return err
	}
	if len(contract) != runtimeabi.RuntimeProcessImageLifetimeReportContractPreimageBytesV2 ||
		len(policy) != runtimeabi.RuntimeProcessImageResourcePolicyPreimageBytesV2 ||
		runtimeabi.RuntimeProcessImageLifetimeReportContractDigestV2() != wantContract ||
		runtimeabi.RuntimeProcessImageResourcePolicyDigestV2() != wantPolicy ||
		runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2() != wantOrigin {
		return fmt.Errorf("clone stack process image v3: fixed approved resource ABI differs")
	}
	if runtimeabi.RuntimeProcessImageResourceRecordBytesV2 != 192 ||
		runtimeabi.RuntimeProcessImageResourceRecordAlignmentV2 != 64 ||
		runtimeabi.RuntimeProcessImageResourceLogicalBytesV2 != 8423424 ||
		runtimeabi.RuntimeProcessImageResourcePhysicalBytesV2 != 8425472 ||
		runtimeabi.RuntimeProcessImageResourceZeroTailBytesV2 != 2048 ||
		runtimeabi.RuntimeProcessImageResourceSourceWireDigestOffsetV2 != 80 ||
		runtimeabi.RuntimeProcessImageResourceNativeOriginDigestOffsetV2 != 112 ||
		runtimeabi.RuntimeProcessImageResourcePolicyDigestOffsetV2 != 144 ||
		runtimeabi.RuntimeProcessImageResourceReservedOffsetV2 != 176 ||
		runtimeabi.RuntimeProcessImageResourceReservedBytesV2 != 16 {
		return fmt.Errorf("clone stack process image v3: fixed resource record geometry differs")
	}
	return nil
}

func kernelNormalStackCloneOwnerProcessImageReclaimDigestV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	internalOwnerDigest [32]byte,
) [32]byte {
	return sha256.Sum256([]byte(fmt.Sprintf(
		"tetra.memrt.kernel-normal-stack-clone-owner-process-image-private.v3\nname=%s\nparams="+
			"0\nreturns=1\nidentity=%x\nbindings=%x\ninternal-owner=%x\nledger=256\nlease=64\nreader168="+
			"oneway\nstartup176=all-six-no-borrow\ncapture=2\nactivation=%016x\ncontext=%016x\nfinal="+
			"locked-runtime-source-recheck\nbind=busy-until-writer-origin-closure\nreclaim=busy-until-"+
			"resource-origin-closure\nimage-resource=own-getter-process-image-row192-v4\nresource-policy="+
			"%x\nreport-contract=%x\ncredit=none\npermission=none\n",
		KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3,
		identity.DigestV2(),
		bindings.DigestV2(),
		internalOwnerDigest,
		cloneStackIssuedActivationGenerationV2,
		cloneStackIssuedContextGenerationV2,
		runtimeabi.RuntimeProcessImageResourcePolicyDigestV2(),
		runtimeabi.RuntimeProcessImageLifetimeReportContractDigestV2(),
	)))
}
