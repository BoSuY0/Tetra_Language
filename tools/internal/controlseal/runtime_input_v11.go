package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
)

var captureContractConstantProjectionSHA256V11 = [32]byte{
	0x8e, 0x76, 0x71, 0x74, 0xff, 0x6b, 0x6f, 0xf4,
	0xd4, 0xc4, 0x85, 0x89, 0x17, 0xb3, 0xe7, 0x7a,
	0xd9, 0x19, 0xbe, 0x4b, 0x88, 0x7c, 0xa1, 0x23,
	0xaa, 0x31, 0xf6, 0x65, 0x57, 0x79, 0x0a, 0xc6,
}

// CaptureContractV11 adds the post-Ready bootstrap resource materialization
// profile while retaining the complete C10 runtime-input closure.
type CaptureContractV11 struct {
	captureContractFieldsV6
}

func (contract CaptureContractV11) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV11) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

type RuntimeInputBytesV11 = RuntimeInputBytesV10
type RuntimeInputFDsV11 = RuntimeInputFDsV10

type RuntimeInputClosureV11 struct {
	Contract CaptureContractV11
	Inputs   RuntimeInputBytesV11
}

// ParseCaptureContractV11 accepts only the canonical C11 contract and exact
// bootstrap resource materialization projection.
func ParseCaptureContractV11(raw []byte) (CaptureContractV11, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C11",
		captureContractConstantProjectionSHA256V11,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV11{}, err
	}
	return CaptureContractV11{captureContractFieldsV6: fields}, nil
}

func trustedCaptureContractV11(contract CaptureContractV11) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V11 ||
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

func validateRuntimeInputDigestsV11(
	contract CaptureContractV11,
	inputs RuntimeInputBytesV11,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V11,
		"C11",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV11(
	contract CaptureContractV11,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV11(contract) || len(raw) == 0 {
		return failure("CSE3001", "C11 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C11 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV11(
	contract CaptureContractV11,
	inputs RuntimeInputBytesV11,
) error {
	if err := validateRuntimeInputDigestsV11(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV11(
		contract,
		inputs.CurrentExecutable,
		"capture_producer_binding_sha256",
		"capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV11(
	contract CaptureContractV11,
	inputs RuntimeInputBytesV11,
) error {
	if err := validateRuntimeInputDigestsV11(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV11(
		contract,
		inputs.CurrentExecutable,
		"validator_executable_binding_sha256",
		"validator",
	)
}

func ValidateControllerExecutableBytesV11(
	contract CaptureContractV11,
	raw []byte,
) error {
	return validateExecutableBytesV11(
		contract,
		raw,
		"controller_elf_sha256",
		"controller",
	)
}
