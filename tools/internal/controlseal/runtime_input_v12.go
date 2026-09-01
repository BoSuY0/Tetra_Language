package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
)

var captureContractConstantProjectionSHA256V12 = [32]byte{
	0xca, 0x7a, 0x3c, 0xda, 0x64, 0x4f, 0xc0, 0x17,
	0xa5, 0xd3, 0x60, 0x76, 0xd5, 0x1a, 0xcb, 0x94,
	0xb7, 0xb1, 0xe4, 0x94, 0xb5, 0x92, 0x7e, 0xe7,
	0x09, 0x4f, 0x7a, 0xd3, 0x69, 0xb2, 0x5c, 0x50,
}

// CaptureContractV12 adds the exact controller receipt-seal readback record
// while retaining the complete C11 runtime-input closure.
type CaptureContractV12 struct {
	captureContractFieldsV6
}

func (contract CaptureContractV12) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV12) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

type RuntimeInputBytesV12 = RuntimeInputBytesV11
type RuntimeInputFDsV12 = RuntimeInputFDsV11

type RuntimeInputClosureV12 struct {
	Contract CaptureContractV12
	Inputs   RuntimeInputBytesV12
}

// ParseCaptureContractV12 accepts only the canonical C12 contract and exact
// receipt-seal readback projection.
func ParseCaptureContractV12(raw []byte) (CaptureContractV12, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C12",
		captureContractConstantProjectionSHA256V12,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV12{}, err
	}
	return CaptureContractV12{captureContractFieldsV6: fields}, nil
}

func trustedCaptureContractV12(contract CaptureContractV12) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V12 ||
		len(contract.digests) != len(captureContractDynamicDigestNamesV9) ||
		contract.TraceAuthorityPublicKey == ([ed25519.PublicKeySize]byte{}) ||
		contract.TraceAuthorityKeyID != TraceAuthorityKeyIDV1(contract.TraceAuthorityPublicKey) {
		return false
	}
	for _, name := range captureContractExecutionIdentityDigestNamesV8 {
		if digestIsZero(contract.digests[name]) {
			return false
		}
	}
	for _, name := range captureContractPreTraceDigestNamesV9 {
		if digestIsZero(contract.digests[name]) {
			return false
		}
	}
	return true
}

func validateRuntimeInputDigestsV12(
	contract CaptureContractV12,
	inputs RuntimeInputBytesV12,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V12,
		"C12",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV12(
	contract CaptureContractV12,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV12(contract) || len(raw) == 0 {
		return failure("CSE3001", "C12 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C12 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV12(
	contract CaptureContractV12,
	inputs RuntimeInputBytesV12,
) error {
	if err := validateRuntimeInputDigestsV12(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV12(
		contract,
		inputs.CurrentExecutable,
		"capture_producer_binding_sha256",
		"capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV12(
	contract CaptureContractV12,
	inputs RuntimeInputBytesV12,
) error {
	if err := validateRuntimeInputDigestsV12(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV12(
		contract,
		inputs.CurrentExecutable,
		"validator_executable_binding_sha256",
		"validator",
	)
}

func ValidateControllerExecutableBytesV12(
	contract CaptureContractV12,
	raw []byte,
) error {
	return validateExecutableBytesV12(
		contract,
		raw,
		"controller_elf_sha256",
		"controller",
	)
}
