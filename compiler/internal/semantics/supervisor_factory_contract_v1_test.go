package semantics

import "testing"

func TestRestartFactorySemanticContractIsClosedV1(t *testing.T) {
	valid := RestartFactoryContractV1{
		Name: "worker_state", ConfigParameter: SupervisorFactoryConfigParameterV1,
		StateType: "WorkerState", ReleaseDescriptorsComplete: true, StateBytes: 64,
	}
	if err := ValidateRestartFactoryContractV1(valid); err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(*RestartFactoryContractV1){
		"generic": func(value *RestartFactoryContractV1) { value.Generic = true },
		"async":   func(value *RestartFactoryContractV1) { value.Async = true },
		"throws":  func(value *RestartFactoryContractV1) { value.Throws = true },
		"capture": func(value *RestartFactoryContractV1) { value.CaptureCount = 1 },
		"effect":  func(value *RestartFactoryContractV1) { value.Effects = []string{"io"} },
		"config":  func(value *RestartFactoryContractV1) { value.ConfigParameter = "[]UInt8" },
		"release": func(value *RestartFactoryContractV1) { value.ReleaseDescriptorsComplete = false },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			bad := valid
			mutate(&bad)
			if err := ValidateRestartFactoryContractV1(bad); err == nil {
				t.Fatal("invalid restart factory accepted")
			}
		})
	}
}

func TestRestartFactoryZeroStateHasNoSyntheticByteV1(t *testing.T) {
	contract := RestartFactoryContractV1{
		Name: "empty", ConfigParameter: SupervisorFactoryConfigParameterV1,
		StateType: "Empty", ReleaseDescriptorsComplete: true,
	}
	if err := ValidateRestartFactoryContractV1(contract); err != nil {
		t.Fatal(err)
	}
	contract.EmitsZeroStatePlaceholder = true
	if err := ValidateRestartFactoryContractV1(contract); err == nil {
		t.Fatal("one-byte zero-state placeholder accepted")
	}
}

func TestApplicationSpecRequiresOneStaticRootV1(t *testing.T) {
	valid := SupervisorApplicationSourceV1{Name: "demo", RootSpec: "root", BootstrapCount: 1}
	if err := ValidateSupervisorApplicationSourceV1(valid); err != nil {
		t.Fatal(err)
	}
	valid.RuntimeNameExpr = true
	if err := ValidateSupervisorApplicationSourceV1(valid); err == nil {
		t.Fatal("runtime application root expression accepted")
	}
}
