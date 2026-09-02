package t4iface

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorRelationMetadataRoundTripUsesGeneratedAuthorityV1(t *testing.T) {
	report := sampleInterfaceContractReport("lib.actor_relations", "link")
	block, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	decoded, err := DecodeInterfaceContractBlock(block)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if decoded.ActorRelationsABI != runtimeabi.ActorRelationsPhysicalABISHA256V1 ||
		decoded.ActorRelationsSourceAPI != runtimeabi.ActorRelationsSourceAPISHA256V1 ||
		decoded.ActorSystemMessageSchema != runtimeabi.ActorRelationsSystemMessageSchemaV1 {
		t.Fatalf("Actor relation metadata = %#v", decoded)
	}
}

func TestActorRelationMetadataRejectsMissingAndStaleSerializedAuthorityV1(t *testing.T) {
	base := sampleInterfaceContractReport("lib.actor_relations", "link")
	tests := []struct {
		name string
		edit func(*InterfaceFunctionContractsV1)
		want string
	}{
		{
			name: "missing",
			edit: func(*InterfaceFunctionContractsV1) {},
			want: "Actor relations ABI",
		},
		{
			name: "stale",
			edit: func(report *InterfaceFunctionContractsV1) {
				report.ActorRelationsABI = strings.Repeat("0", 64)
				report.ActorRelationsSourceAPI = runtimeabi.ActorRelationsSourceAPISHA256V1
				report.ActorSystemMessageSchema =
					runtimeabi.ActorRelationsSystemMessageSchemaV1
			},
			want: "Actor relations ABI",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := base
			tt.edit(&report)
			payload, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			raw := rawInterfaceContractBlockWithMarkersForT4ITest(
				payload,
				ContractBlockBeginV6,
				ContractBlockEndV6,
			)
			_, err = DecodeInterfaceContractBlock(raw)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("DecodeInterfaceContractBlock error = %v, want %q", err, tt.want)
			}
		})
	}
}
