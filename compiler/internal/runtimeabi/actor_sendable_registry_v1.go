package runtimeabi

import (
	"encoding/json"

	"tetra_language/compiler/internal/actorsendable"
	"tetra_language/compiler/internal/releasecontract"
)

const (
	ActorSendableRegistrySchemaV1  = actorsendable.ActorSendableRegistrySchemaV1
	ActorSendableMaxDepthV1        = actorsendable.ActorSendableMaxDepthV1
	ActorSendableMaxItemsV1        = actorsendable.ActorSendableMaxItemsV1
	ActorSendableMaxEncodedBytesV1 = actorsendable.ActorSendableMaxEncodedBytesV1
	EActorSendableV1               = actorsendable.EActorSendableV1

	ActorSendableKindScalarV1   = actorsendable.ActorSendableKindScalarV1
	ActorSendableKindStructV1   = actorsendable.ActorSendableKindStructV1
	ActorSendableKindEnumV1     = actorsendable.ActorSendableKindEnumV1
	ActorSendableKindOptionalV1 = actorsendable.ActorSendableKindOptionalV1
	ActorSendableKindArrayV1    = actorsendable.ActorSendableKindArrayV1
	ActorSendableKindStringV1   = actorsendable.ActorSendableKindStringV1
	ActorSendableKindSliceV1    = actorsendable.ActorSendableKindSliceV1
	ActorSendableKindIslandV1   = actorsendable.ActorSendableKindIslandV1

	ActorSendableTransferCopyV1     = actorsendable.ActorSendableTransferCopyV1
	ActorSendableTransferMoveV1     = actorsendable.ActorSendableTransferMoveV1
	ActorSendableDirectDropActionV1 = actorsendable.ActorSendableDirectDropActionV1
)

type ActorSendableFieldV1 = actorsendable.ActorSendableFieldV1
type ActorSendableTypeDescriptorV1 = actorsendable.ActorSendableTypeDescriptorV1
type ActorSendableRegistryV1 = actorsendable.ActorSendableRegistryV1
type ActorSendableRootProofV1 = actorsendable.ActorSendableRootProofV1
type ActorSendableDiagnosticV1 = actorsendable.ActorSendableDiagnosticV1

func ActorSendableRegistryContractJSONV1() []byte {
	contract := struct {
		Diagnostic string   `json:"diagnostic"`
		Kinds      []string `json:"kinds"`
		Limits     struct {
			MaxDepth        int `json:"max_depth"`
			MaxEncodedBytes int `json:"max_encoded_bytes"`
			MaxItems        int `json:"max_items"`
		} `json:"limits"`
		LocalTransfer struct {
			OwnershipClosure string `json:"ownership_closure"`
			ScalarOnly       string `json:"scalar_only"`
		} `json:"local_transfer"`
		Remote     string `json:"remote"`
		Release    string `json:"release"`
		Schema     string `json:"schema"`
		Serializer string `json:"serializer"`
		Version    int    `json:"version"`
		WireCopy   string `json:"wire_copy"`
	}{
		Diagnostic: EActorSendableV1,
		Kinds: []string{
			ActorSendableKindArrayV1,
			ActorSendableKindEnumV1,
			ActorSendableKindIslandV1,
			ActorSendableKindOptionalV1,
			ActorSendableKindScalarV1,
			ActorSendableKindSliceV1,
			ActorSendableKindStringV1,
			ActorSendableKindStructV1,
		},
		Remote:     "RemoteCopySafe-only",
		Release:    ActorSendableDirectDropActionV1,
		Schema:     ActorSendableRegistrySchemaV1,
		Serializer: "descriptor-bound",
		Version:    1,
		WireCopy:   "independent-copy",
	}
	contract.Limits.MaxDepth = ActorSendableMaxDepthV1
	contract.Limits.MaxEncodedBytes = ActorSendableMaxEncodedBytesV1
	contract.Limits.MaxItems = ActorSendableMaxItemsV1
	contract.LocalTransfer.OwnershipClosure = ActorSendableTransferMoveV1
	contract.LocalTransfer.ScalarOnly = ActorSendableTransferCopyV1
	raw, err := json.Marshal(contract)
	if err != nil {
		panic("encode frozen Actor Sendable registry contract: " + err.Error())
	}
	return raw
}

func FormatActorSendableDigestV1(digest [32]byte) string {
	return actorsendable.FormatActorSendableDigestV1(digest)
}

func CloneActorSendableRegistryV1(
	registry ActorSendableRegistryV1,
) ActorSendableRegistryV1 {
	return actorsendable.CloneActorSendableRegistryV1(registry)
}

func FinalizeActorSendableTypeDescriptorV1(
	descriptor ActorSendableTypeDescriptorV1,
) (ActorSendableTypeDescriptorV1, error) {
	return actorsendable.FinalizeActorSendableTypeDescriptorV1(descriptor)
}

func ActorSendableSerializerDigestV1(
	descriptor ActorSendableTypeDescriptorV1,
) string {
	return actorsendable.ActorSendableSerializerDigestV1(descriptor)
}

func ActorSendableTypeDescriptorDigestV1(
	descriptor ActorSendableTypeDescriptorV1,
) (string, error) {
	return actorsendable.ActorSendableTypeDescriptorDigestV1(descriptor)
}

func FinalizeActorSendableRegistryV1(
	types []ActorSendableTypeDescriptorV1,
	releasePoolDigest string,
) (ActorSendableRegistryV1, error) {
	return actorsendable.FinalizeActorSendableRegistryV1(types, releasePoolDigest)
}

func ActorSendableRegistryDigestV1(
	registry ActorSendableRegistryV1,
) (string, error) {
	return actorsendable.ActorSendableRegistryDigestV1(registry)
}

func ValidateActorSendableRegistryWithPoolV1(
	registry ActorSendableRegistryV1,
	pool releasecontract.ReleaseDescriptorPoolV1,
) error {
	return actorsendable.ValidateActorSendableRegistryWithPoolV1(registry, pool)
}

func ValidateActorSendableRootV1(
	registry ActorSendableRegistryV1,
	rootDigest string,
	encodedBytes int,
) (ActorSendableRootProofV1, error) {
	return actorsendable.ValidateActorSendableRootV1(registry, rootDigest, encodedBytes)
}
