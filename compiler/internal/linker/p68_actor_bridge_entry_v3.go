package linker

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

// p68ActorBridgeEntryCandidateV3 is an isolated pre-final Code candidate. It
// cannot modify the retained Result or its RTM plan digest and is not a
// private-root permit, selected image, or admission authorization.
type p68ActorBridgeEntryCandidateV3 struct {
	code         []byte
	bridgeCallAt int
	bridgeTarget int
}

func (candidate p68ActorBridgeEntryCandidateV3) codeCopyV3() []byte {
	return append([]byte(nil), candidate.code...)
}

// buildP68ActorBridgeEntryCandidateV3 regenerates the closed V2 entry Code,
// checks its exact ordinary-link prefix and main CALL, then patches only the
// bridge CALL in a copy. The retained bridge/root object origin comes from
// linkcore's actual ordinary placement ledger. Future final RTM linking must
// authenticate the injected calls and resulting whole image separately.
func buildP68ActorBridgeEntryCandidateV3(
	result *linkcore.Result,
	mainName string,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
	bridge *tobj.Object,
	root *tobj.Object,
	actor *tobj.Object,
) (p68ActorBridgeEntryCandidateV3, error) {
	var zero p68ActorBridgeEntryCandidateV3
	if result == nil || mainName == "" || result.EntryOffset != 0 {
		return zero, fmt.Errorf("P68 entry: exact ordinary entry result is missing")
	}
	stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(
		60, mainParamSlots, kernelConfig,
	)
	if err != nil {
		return zero, err
	}
	template := stub.V1.code
	mainAt, bridgeAt := stub.V1.mainCallAt, stub.ActorBridgeCallAt
	if len(template) > len(result.Text) ||
		mainAt < 1 || mainAt+4 > len(template) ||
		bridgeAt < 1 || bridgeAt+4 > len(template) ||
		mainAt+4 > bridgeAt && bridgeAt+4 > mainAt ||
		template[mainAt-1] != 0xe8 || template[bridgeAt-1] != 0xe8 ||
		binary.LittleEndian.Uint32(template[mainAt:mainAt+4]) != 0 ||
		binary.LittleEndian.Uint32(template[bridgeAt:bridgeAt+4]) != 0 {
		return zero, fmt.Errorf("P68 entry: emitted CALL sites are not closed")
	}
	for index, want := range template {
		if index >= mainAt && index < mainAt+4 {
			continue
		}
		if result.Text[index] != want {
			return zero, fmt.Errorf("P68 entry: ordinary entry byte %d changed", index)
		}
	}
	mainTarget, ok := result.Symbols[mainName]
	if !ok || mainTarget < len(template) || mainTarget >= len(result.Text) ||
		p68EntryRel32TargetV3(result.Text, mainAt) != int64(mainTarget) {
		return zero, fmt.Errorf("P68 entry: ordinary main CALL target changed")
	}
	origin, err := linkcore.InspectP68ActorBridgeOriginV3(result, bridge, root, actor)
	if err != nil {
		return zero, err
	}
	bridgeTarget := origin.BridgeCodeOffsetV3()
	if bridgeTarget < len(template) || bridgeTarget >= len(result.Text) {
		return zero, fmt.Errorf("P68 entry: bridge target is not ordinary Code")
	}
	candidate := append([]byte(nil), result.Text...)
	if err := x64.PatchRel32(candidate, bridgeAt, bridgeTarget); err != nil {
		return zero, fmt.Errorf("P68 entry: bridge CALL is out of range: %w", err)
	}
	if p68EntryRel32TargetV3(candidate, bridgeAt) != int64(bridgeTarget) ||
		binary.LittleEndian.Uint32(result.Text[bridgeAt:bridgeAt+4]) != 0 {
		return zero, fmt.Errorf("P68 entry: bridge CALL did not bind its retained source")
	}
	for index := range result.Text {
		if index >= bridgeAt && index < bridgeAt+4 {
			continue
		}
		if candidate[index] != result.Text[index] {
			return zero, fmt.Errorf("P68 entry: candidate changed an unrelated byte")
		}
	}
	return p68ActorBridgeEntryCandidateV3{
		code: candidate, bridgeCallAt: bridgeAt, bridgeTarget: bridgeTarget,
	}, nil
}

func p68EntryRel32TargetV3(code []byte, at int) int64 {
	if at < 1 || at+4 > len(code) || code[at-1] != 0xe8 {
		return -1
	}
	return int64(at) + 4 + int64(int32(binary.LittleEndian.Uint32(code[at:at+4])))
}
