package lower

import (
	"testing"

	"tetra_language/compiler/internal/semantics"
)

func TestRestartFactoryLoweringBindsConfigAndDirectDispatchV1(t *testing.T) {
	input := restartFactoryLoweringInputForTestV1()
	first, err := LowerRestartFactoryV1(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Config = []byte("other")
	second, err := LowerRestartFactoryV1(input)
	if err != nil {
		t.Fatal(err)
	}
	if !first.DirectDispatchOnly || first.Definition.InitializerLogicalDigest == ([32]byte{}) ||
		string(first.Definition.Config) != "config" {
		t.Fatalf("lowered restart factory = %#v", first)
	}
	if first.Definition.InitializerLogicalDigest != second.Definition.InitializerLogicalDigest {
		t.Fatal("packaged config changed the initializer identity")
	}
}

func TestRestartFactoryLoweringUsesRealByteForZeroStateV1(t *testing.T) {
	input := restartFactoryLoweringInputForTestV1()
	input.Contract.StateBytes = 0
	input.StateBytes = 0
	input.StateMaxBytes = 0
	lowered, err := LowerRestartFactoryV1(input)
	if err != nil {
		t.Fatal(err)
	}
	if lowered.Definition.StateBytes != 0 || lowered.RootAllocationBytes != 1 {
		t.Fatalf("zero-state lowering = %#v", lowered)
	}
}

func TestRestartFactoryLoweringRejectsSemanticDriftV1(t *testing.T) {
	input := restartFactoryLoweringInputForTestV1()
	input.Contract.Async = true
	if _, err := LowerRestartFactoryV1(input); err == nil {
		t.Fatal("async restart factory lowered")
	}
}

func restartFactoryLoweringInputForTestV1() RestartFactoryLoweringInputV1 {
	return RestartFactoryLoweringInputV1{
		Contract: semantics.RestartFactoryContractV1{
			Name: "worker", ConfigParameter: semantics.SupervisorFactoryConfigParameterV1,
			StateType: "WorkerState", ReleaseDescriptorsComplete: true, StateBytes: 64,
		},
		Config: []byte("config"), EntryLogicalDigest: [32]byte{1},
		StateDescriptorDigest: [32]byte{2}, MessageDescriptorDigest: [32]byte{3},
		StateAlign: 8, StateBytes: 64, StateMaxBytes: 64, StateDescriptorRDataOffset: 0x2000,
	}
}
