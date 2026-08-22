package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
)

var captureContractConstantProjectionSHA256V13 = [32]byte{
	0x4f, 0xd5, 0x24, 0x66, 0xb3, 0x7a, 0x66, 0xca,
	0x5e, 0xbe, 0x74, 0x5f, 0x1e, 0x3d, 0x93, 0x1e,
	0xf3, 0xc7, 0x60, 0x82, 0xca, 0x35, 0x6f, 0xc4,
	0x42, 0x7e, 0x22, 0x05, 0xc1, 0x56, 0x28, 0x1f,
}

// CaptureContractV13 adds the exact receipt-readback callsite binding while
// retaining the complete C12 descriptor-only runtime-input closure.
type CaptureContractV13 struct {
	captureContractFieldsV6
}

func (contract CaptureContractV13) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV13) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

type RuntimeInputBytesV13 = RuntimeInputBytesV12
type RuntimeInputFDsV13 = RuntimeInputFDsV12

type RuntimeInputClosureV13 struct {
	Contract CaptureContractV13
	Inputs   RuntimeInputBytesV13
}

// ParseCaptureContractV13 accepts only the canonical C13 contract, including
// the fixed callsite digest domain, preimage, operation map, and replay rules.
func ParseCaptureContractV13(raw []byte) (CaptureContractV13, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C13",
		captureContractConstantProjectionSHA256V13,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV13{}, err
	}
	return CaptureContractV13{captureContractFieldsV6: fields}, nil
}

func trustedCaptureContractV13(contract CaptureContractV13) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V13 ||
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

func validateRuntimeInputDigestsV13(
	contract CaptureContractV13,
	inputs RuntimeInputBytesV13,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V13,
		"C13",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV13(
	contract CaptureContractV13,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV13(contract) || len(raw) == 0 {
		return failure("CSE3001", "C13 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C13 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV13(
	contract CaptureContractV13,
	inputs RuntimeInputBytesV13,
) error {
	if err := validateRuntimeInputDigestsV13(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV13(
		contract,
		inputs.CurrentExecutable,
		"capture_producer_binding_sha256",
		"capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV13(
	contract CaptureContractV13,
	inputs RuntimeInputBytesV13,
) error {
	if err := validateRuntimeInputDigestsV13(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV13(
		contract,
		inputs.CurrentExecutable,
		"validator_executable_binding_sha256",
		"validator",
	)
}

func ValidateControllerExecutableBytesV13(
	contract CaptureContractV13,
	raw []byte,
) error {
	return validateExecutableBytesV13(
		contract,
		raw,
		"controller_elf_sha256",
		"controller",
	)
}
