package linker

import "fmt"

// runtimeTrustActorBridgeEntryStubV2 keeps the extra patch site outside the
// frozen V1 entry-patch schema. No production route selects this emitter yet.
type runtimeTrustActorBridgeEntryStubV2 struct {
	V1                runtimeTrustEntryStubV1
	ActorBridgeCallAt int
	AdmissionDenyAt   int
}

type actorBridgeEntrySitesV2 struct {
	callAt int
	denyAt int
}

// emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2 emits the
// versioned pre-worker-attach bridge call. Its caller must authenticate the
// exact ordinary bridge TOBJ, patch this separate CALL to that same-image
// symbol, and validate the final Code before admitting a selected RTM image.
func emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(
	sysExit uint32,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
) (runtimeTrustActorBridgeEntryStubV2, error) {
	sites := actorBridgeEntrySitesV2{callAt: -1, denyAt: -1}
	v1, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfigActorBridgeV2(
		sysExit, mainParamSlots, kernelConfig, &sites,
	)
	if err != nil {
		return runtimeTrustActorBridgeEntryStubV2{}, err
	}
	if sites.callAt < 1 || sites.callAt+4 > len(v1.code) ||
		v1.code[sites.callAt-1] != 0xe8 || sites.denyAt <= sites.callAt+4 ||
		sites.denyAt+4 > len(v1.code) || v1.code[sites.denyAt-1] != 0xe9 ||
		sites.denyAt >= v1.workerAttachAt {
		return runtimeTrustActorBridgeEntryStubV2{},
			fmt.Errorf("Actor Runtime entry bridge call site is not closed")
	}
	return runtimeTrustActorBridgeEntryStubV2{
		V1: v1, ActorBridgeCallAt: sites.callAt, AdmissionDenyAt: sites.denyAt,
	}, nil
}
