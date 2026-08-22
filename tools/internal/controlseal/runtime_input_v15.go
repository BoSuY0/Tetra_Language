package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
)

var captureContractConstantProjectionSHA256V15 = [32]byte{
	0x31, 0xf8, 0xc0, 0x5c, 0x30, 0xd5, 0xc5, 0x13,
	0x7f, 0xa2, 0x2d, 0x79, 0x93, 0xbc, 0xa0, 0xa7,
	0xa8, 0x01, 0xa3, 0xa2, 0x1b, 0x37, 0x00, 0x55,
	0x50, 0x48, 0x5e, 0xa2, 0x84, 0xf8, 0x7f, 0x3b,
}

// CaptureContractV15 is the v15 product protocol bound to the active C17
// contract and its causal receipt-readback barrier.
type CaptureContractV15 struct {
	captureContractFieldsV6
}

func (contract CaptureContractV15) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV15) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

type RuntimeInputBytesV15 = RuntimeInputBytesV14
type RuntimeInputFDsV15 = RuntimeInputFDsV14

type RuntimeInputClosureV15 struct {
	Contract CaptureContractV15
	Inputs   RuntimeInputBytesV15
}

// ParseCaptureContractV15 accepts only the canonical active C17 contract.
func ParseCaptureContractV15(raw []byte) (CaptureContractV15, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C17",
		captureContractConstantProjectionSHA256V15,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV15{}, err
	}
	return CaptureContractV15{captureContractFieldsV6: fields}, nil
}

func trustedCaptureContractV15(contract CaptureContractV15) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V15 ||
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

func validateRuntimeInputDigestsV15(
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V15,
		"C15",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV15(
	contract CaptureContractV15,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV15(contract) || len(raw) == 0 {
		return failure("CSE3001", "C17 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C17 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV15(
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
) error {
	if err := validateRuntimeInputDigestsV15(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV15(
		contract,
		inputs.CurrentExecutable,
		"capture_producer_binding_sha256",
		"capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV15(
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
) error {
	if err := validateRuntimeInputDigestsV15(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV15(
		contract,
		inputs.CurrentExecutable,
		"validator_executable_binding_sha256",
		"validator",
	)
}

func ValidateControllerExecutableBytesV15(
	contract CaptureContractV15,
	raw []byte,
) error {
	return validateExecutableBytesV15(
		contract,
		raw,
		"controller_elf_sha256",
		"controller",
	)
}
