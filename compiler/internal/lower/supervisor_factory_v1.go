package lower

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

const supervisorFactoryInitializerDomainV1 = "tetra.supervisor.factory-initializer.v1\x00"

type RestartFactoryLoweringInputV1 struct {
	Contract                   semantics.RestartFactoryContractV1
	Config                     []byte
	EntryLogicalDigest         [32]byte
	StateDescriptorDigest      [32]byte
	MessageDescriptorDigest    [32]byte
	StateAlign                 uint32
	StateBytes                 uint64
	StateMaxBytes              uint64
	StateDescriptorRDataOffset uint64
}

type RestartFactoryLoweringV1 struct {
	Definition          runtimeabi.SupervisorFactoryDefinitionV1
	RootAllocationBytes uint64
	DirectDispatchOnly  bool
}

func LowerRestartFactoryV1(input RestartFactoryLoweringInputV1) (RestartFactoryLoweringV1, error) {
	if err := semantics.ValidateRestartFactoryContractV1(input.Contract); err != nil {
		return RestartFactoryLoweringV1{}, err
	}
	if input.Contract.StateBytes != input.StateBytes ||
		len(input.Config) > runtimeabi.SupervisorFactoryMaxConfigBytesV1 ||
		input.EntryLogicalDigest == ([32]byte{}) || input.StateDescriptorDigest == ([32]byte{}) ||
		input.MessageDescriptorDigest == ([32]byte{}) {
		return RestartFactoryLoweringV1{}, fmt.Errorf("restart factory lowering input is inconsistent")
	}
	preimage := make([]byte, 0, len(supervisorFactoryInitializerDomainV1)+len(input.Contract.Name)+
		len(input.Contract.StateType)+16)
	preimage = append(preimage, supervisorFactoryInitializerDomainV1...)
	appendSupervisorLowerStringV1 := func(value string) {
		var size [4]byte
		binary.LittleEndian.PutUint32(size[:], uint32(len(value)))
		preimage = append(preimage, size[:]...)
		preimage = append(preimage, value...)
	}
	appendSupervisorLowerStringV1(input.Contract.Name)
	appendSupervisorLowerStringV1(input.Contract.StateType)
	appendSupervisorLowerStringV1(input.Contract.ConfigParameter)
	definition := runtimeabi.SupervisorFactoryDefinitionV1{
		InitializerLogicalDigest:   sha256.Sum256(preimage),
		EntryLogicalDigest:         input.EntryLogicalDigest,
		StateDescriptorDigest:      input.StateDescriptorDigest,
		MessageDescriptorDigest:    input.MessageDescriptorDigest,
		Config:                     append([]byte(nil), input.Config...),
		StateAlign:                 input.StateAlign,
		StateBytes:                 input.StateBytes,
		StateMaxBytes:              input.StateMaxBytes,
		StateDescriptorRDataOffset: input.StateDescriptorRDataOffset,
	}
	// Build the one-row registry as the authoritative bounds and layout check.
	if _, err := runtimeabi.BuildSupervisorFactoryRegistryV1(
		0x1000,
		[32]byte{1},
		[]runtimeabi.SupervisorFactoryDefinitionV1{definition},
	); err != nil {
		return RestartFactoryLoweringV1{}, err
	}
	allocationBytes := input.StateBytes
	if allocationBytes == 0 {
		allocationBytes = 1
	}
	return RestartFactoryLoweringV1{
		Definition: definition, RootAllocationBytes: allocationBytes, DirectDispatchOnly: true,
	}, nil
}
