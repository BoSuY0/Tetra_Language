package semantics

import (
	"fmt"
	"strings"
)

const (
	SupervisorFactoryConfigParameterV1 = "borrow []UInt8"
	SupervisorFactorySourceSchemaV1    = "tetra.supervisor.restart-factory-source.v1"
)

// RestartFactoryContractV1 is the closed semantic form accepted by TD-005-RS.
// It does not describe an ordinary callable value and cannot be invoked through
// a function pointer.
type RestartFactoryContractV1 struct {
	Name                       string
	ConfigParameter            string
	StateType                  string
	Generic                    bool
	Async                      bool
	Throws                     bool
	CaptureCount               uint32
	Effects                    []string
	ReleaseDescriptorsComplete bool
	StateBytes                 uint64
	EmitsZeroStatePlaceholder  bool
}

func ValidateRestartFactoryContractV1(contract RestartFactoryContractV1) error {
	if !validSupervisorFactoryIdentifierV1(contract.Name) ||
		strings.TrimSpace(contract.StateType) == "" {
		return fmt.Errorf("restart factory name or state type is invalid")
	}
	if contract.ConfigParameter != SupervisorFactoryConfigParameterV1 {
		return fmt.Errorf(
			"restart factory config parameter must be %q",
			SupervisorFactoryConfigParameterV1,
		)
	}
	if contract.Generic || contract.Async || contract.Throws || contract.CaptureCount != 0 {
		return fmt.Errorf(
			"restart factory must be monomorphic, synchronous, nonthrowing and noncapturing",
		)
	}
	if len(contract.Effects) != 0 {
		return fmt.Errorf("restart factory ambient effects are forbidden")
	}
	if !contract.ReleaseDescriptorsComplete {
		return fmt.Errorf("restart factory release descriptors are incomplete")
	}
	if contract.StateBytes == 0 && contract.EmitsZeroStatePlaceholder {
		return fmt.Errorf("zero-size restart state must not emit a placeholder byte")
	}
	return nil
}

type SupervisorApplicationSourceV1 struct {
	Name            string
	RootSpec        string
	BootstrapCount  uint32
	RuntimeNameExpr bool
}

func ValidateSupervisorApplicationSourceV1(value SupervisorApplicationSourceV1) error {
	if !validSupervisorFactoryIdentifierV1(value.Name) ||
		!validSupervisorFactoryIdentifierV1(value.RootSpec) ||
		value.BootstrapCount != 1 || value.RuntimeNameExpr {
		return fmt.Errorf("supervisor application must have one static root specification")
	}
	return nil
}

func validSupervisorFactoryIdentifierV1(value string) bool {
	if value == "" || value[0] != '_' && (value[0] < 'a' || value[0] > 'z') &&
		(value[0] < 'A' || value[0] > 'Z') {
		return false
	}
	for index := 1; index < len(value); index++ {
		character := value[index]
		if character != '_' && (character < 'a' || character > 'z') &&
			(character < 'A' || character > 'Z') && (character < '0' || character > '9') {
			return false
		}
	}
	return true
}
