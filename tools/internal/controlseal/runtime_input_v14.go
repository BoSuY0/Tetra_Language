package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
)

var captureContractConstantProjectionSHA256V14 = [32]byte{
	0xf2, 0x60, 0x14, 0x90, 0xe1, 0x51, 0xd5, 0x3a,
	0x58, 0x7f, 0x3a, 0x1b, 0x08, 0x42, 0x25, 0x84,
	0xcf, 0x97, 0xc6, 0x65, 0x22, 0xb2, 0x34, 0x97,
	0xca, 0xc4, 0xb4, 0xae, 0xf9, 0x28, 0xd1, 0x25,
}

// CaptureContractV14 adds the exact candidate sink callsite binding while
// retaining the complete C13 descriptor-only runtime-input closure.
type CaptureContractV14 struct {
	captureContractFieldsV6
}

func (contract CaptureContractV14) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV14) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

type RuntimeInputBytesV14 = RuntimeInputBytesV13
type RuntimeInputFDsV14 = RuntimeInputFDsV13

type RuntimeInputClosureV14 struct {
	Contract CaptureContractV14
	Inputs   RuntimeInputBytesV14
}

// ParseCaptureContractV14 accepts only the canonical C14 contract, including
// the fixed candidate callsite domain, logical operation map, and replay rules.
func ParseCaptureContractV14(raw []byte) (CaptureContractV14, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C14",
		captureContractConstantProjectionSHA256V14,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV14{}, err
	}
	return CaptureContractV14{captureContractFieldsV6: fields}, nil
}

func trustedCaptureContractV14(contract CaptureContractV14) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V14 ||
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

func validateRuntimeInputDigestsV14(
	contract CaptureContractV14,
	inputs RuntimeInputBytesV14,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V14,
		"C14",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV14(
	contract CaptureContractV14,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV14(contract) || len(raw) == 0 {
		return failure("CSE3001", "C14 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C14 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV14(
	contract CaptureContractV14,
	inputs RuntimeInputBytesV14,
) error {
	if err := validateRuntimeInputDigestsV14(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV14(
		contract,
		inputs.CurrentExecutable,
		"capture_producer_binding_sha256",
		"capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV14(
	contract CaptureContractV14,
	inputs RuntimeInputBytesV14,
) error {
	if err := validateRuntimeInputDigestsV14(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV14(
		contract,
		inputs.CurrentExecutable,
		"validator_executable_binding_sha256",
		"validator",
	)
}

func ValidateControllerExecutableBytesV14(
	contract CaptureContractV14,
	raw []byte,
) error {
	return validateExecutableBytesV14(
		contract,
		raw,
		"controller_elf_sha256",
		"controller",
	)
}
