package controlseal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const maxCaptureContractBytesV6 = 2 << 20

var captureContractConstantProjectionSHA256V6 = [32]byte{
	0x74, 0xae, 0x20, 0x25, 0xae, 0xa1, 0x98, 0x44,
	0x60, 0xc7, 0xf1, 0xa8, 0x0a, 0xf9, 0x8b, 0xac,
	0x43, 0x59, 0xa2, 0x2e, 0x82, 0x18, 0x23, 0xb3,
	0x52, 0xb4, 0x6d, 0x55, 0xd9, 0xdd, 0x80, 0x4a,
}

var captureContractConstantProjectionSHA256V7 = [32]byte{
	0x5f, 0x43, 0x0c, 0x7a, 0x83, 0x07, 0xd0, 0xd2,
	0xc0, 0xdc, 0x97, 0xf0, 0x2d, 0x24, 0xc1, 0xad,
	0x4a, 0x86, 0xc4, 0xa8, 0x07, 0x7a, 0xf1, 0x3b,
	0x91, 0x80, 0x52, 0x66, 0xc7, 0xbc, 0x92, 0x3b,
}

var captureContractConstantProjectionSHA256V8 = [32]byte{
	0xd5, 0x46, 0xdf, 0x5e, 0x94, 0xaa, 0x14, 0xf3,
	0x82, 0x58, 0xd1, 0x8e, 0x0e, 0xcb, 0xf7, 0x55,
	0x18, 0x32, 0x7f, 0x84, 0x11, 0xc8, 0x1c, 0xe3,
	0x4c, 0xe8, 0xd3, 0x81, 0xb4, 0x3d, 0xd8, 0xcd,
}

var captureContractConstantProjectionSHA256V9 = [32]byte{
	0xbc, 0x15, 0xa3, 0x5e, 0x7e, 0x6e, 0xda, 0x75,
	0xe6, 0x55, 0xc9, 0x0b, 0x5e, 0x48, 0xc5, 0x9a,
	0x20, 0xf1, 0x09, 0x3d, 0x67, 0x1e, 0xdb, 0x50,
	0x03, 0x76, 0x49, 0x0c, 0x4b, 0x29, 0x4d, 0x27,
}

var captureContractConstantProjectionSHA256V10 = [32]byte{
	0x2d, 0x7f, 0xf0, 0xe6, 0x5d, 0x92, 0xf0, 0xa3,
	0x57, 0x4d, 0x10, 0x85, 0xaf, 0xfb, 0xcd, 0xc8,
	0x1b, 0xd7, 0x7a, 0x4a, 0x95, 0xea, 0x83, 0x55,
	0x04, 0x26, 0x36, 0x96, 0xb9, 0xa4, 0x4a, 0x6d,
}

var captureContractDynamicDigestNamesV6 = [...]string{
	"trace_isolation_bundle_sha256",
	"trace_authority_identity_sha256",
	"trace_authority_key_id_sha256",
	"candidate_elf_sha256",
	"worker_elf_sha256",
	"controller_elf_sha256",
	"policy_template_sha256",
	"terminal_callsite_manifest_sha256",
	"seccomp_compiler_receipt_sha256",
	"seccomp_object_bundle_sha256",
	"candidate_seccomp_profile_sha256",
	"worker_seccomp_profile_sha256",
	"controller_seccomp_profile_sha256",
	"seccomp_v2_final_receipt_sha256",
	"rtm_manifest_sha256",
	"rtm_link_evidence_sha256",
	"launch_receipt_schema_sha256",
	"snapshot_receipt_schema_sha256",
	"capture_receipt_schema_sha256",
	"raw_evidence_receipt_schema_sha256",
	"domain_verdict_schema_sha256",
}

var captureContractExecutionIdentityDigestNamesV8 = [...]string{
	"attempt_binding_sha256",
	"execution_generation_id",
	"head_commit",
	"source_tree_sha256",
	"capture_producer_binding_sha256",
	"validator_executable_binding_sha256",
}

var captureContractDynamicDigestNamesV8 = func() []string {
	result := make([]string, 0,
		len(captureContractDynamicDigestNamesV6)+
			len(captureContractExecutionIdentityDigestNamesV8),
	)
	result = append(result, captureContractDynamicDigestNamesV6[:]...)
	result = append(result, captureContractExecutionIdentityDigestNamesV8[:]...)
	return result
}()

var captureContractPreTraceDigestNamesV9 = [...]string{
	"controller_identity_sha256",
	"receipt_sink_policy_sha256",
	"capture_ready_callsite_sha256",
}

var captureContractDynamicDigestNamesV9 = func() []string {
	result := make([]string, 0,
		len(captureContractDynamicDigestNamesV8)+
			len(captureContractPreTraceDigestNamesV9),
	)
	result = append(result, captureContractDynamicDigestNamesV8...)
	result = append(result, captureContractPreTraceDigestNamesV9[:]...)
	return result
}()

type captureContractFieldsV6 struct {
	SHA256                   [32]byte
	TraceAuthorityPublicKey  [ed25519.PublicKeySize]byte
	TraceAuthorityKeyID      [32]byte
	digests                  map[string][32]byte
	constantProjectionSHA256 [32]byte
}

// CaptureContractV6 is an authenticated closed C6 contract. The unexported
// projection marker prevents callers from constructing a trusted value without
// parsing the exact canonical contract bytes.
type CaptureContractV6 struct {
	captureContractFieldsV6
}

// CaptureContractV7 is the closed C7 contract that binds the exact raw-output
// envelope. It cannot be substituted for a parsed C6 contract.
type CaptureContractV7 struct {
	captureContractFieldsV6
}

// CaptureContractV8 is the closed C8 contract. It binds the attempt,
// generation, clean source state, producer executable, controller executable,
// and independent validator executable.
type CaptureContractV8 struct {
	captureContractFieldsV6
}

// CaptureContractV9 adds the exact pre-trace child contexts and ordered final
// ELF-set authority while retaining the C8 execution identity.
type CaptureContractV9 struct {
	captureContractFieldsV6
}

// CaptureContractV10 replaces the impossible future-observation bootstrap
// reservation with a causal prepare-time reservation and post-commit adoption.
type CaptureContractV10 struct {
	captureContractFieldsV6
}

// ExecutionIdentityV1 is the exact dynamic identity projected through C8,
// L4, Y2, and V3. Dirty is absent because the trusted C8 projection permits
// only the literal false value.
type ExecutionIdentityV1 struct {
	AttemptBindingSHA256             [32]byte
	ExecutionGenerationID            [32]byte
	HeadCommitSHA256                 [32]byte
	SourceTreeSHA256                 [32]byte
	CaptureProducerBindingSHA256     [32]byte
	ValidatorExecutableBindingSHA256 [32]byte
}

// Digest returns one contract-bound dynamic digest without exposing the map.
func (contract CaptureContractV6) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

// Digest returns one C7 contract-bound dynamic digest.
func (contract CaptureContractV7) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

// Digest returns one C8 contract-bound dynamic digest.
func (contract CaptureContractV8) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV9) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

func (contract CaptureContractV10) Digest(name string) ([32]byte, bool) {
	value, ok := contract.digests[name]
	return value, ok
}

// ExecutionIdentityV1 returns the six C8 identity bindings.
func (contract CaptureContractV8) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

func (contract CaptureContractV9) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

func (contract CaptureContractV10) ExecutionIdentityV1() ExecutionIdentityV1 {
	return ExecutionIdentityV1{
		AttemptBindingSHA256:             contract.digests["attempt_binding_sha256"],
		ExecutionGenerationID:            contract.digests["execution_generation_id"],
		HeadCommitSHA256:                 contract.digests["head_commit"],
		SourceTreeSHA256:                 contract.digests["source_tree_sha256"],
		CaptureProducerBindingSHA256:     contract.digests["capture_producer_binding_sha256"],
		ValidatorExecutableBindingSHA256: contract.digests["validator_executable_binding_sha256"],
	}
}

// RuntimeInputBytesV6 contains the thirteen static inputs on fds 5 through 17.
// The trace-authority socket is authenticated separately and is not static
// content.
type RuntimeInputBytesV6 struct {
	CandidateELF        []byte
	WorkerELF           []byte
	ControllerELF       []byte
	PolicyTemplate      []byte
	CallsiteManifest    []byte
	CompilerReceipt     []byte
	SeccompObjectBundle []byte
	CandidatePolicy     []byte
	WorkerPolicy        []byte
	ControllerPolicy    []byte
	SeccompFinal        []byte
	RTMManifest         []byte
	RTMLinkEvidence     []byte
}

// RuntimeInputFDsV6 names the thirteen fixed regular descriptors on the C6
// producer and V6 verifier boundaries.
type RuntimeInputFDsV6 struct {
	CandidateELF        int
	WorkerELF           int
	ControllerELF       int
	PolicyTemplate      int
	CallsiteManifest    int
	CompilerReceipt     int
	SeccompObjectBundle int
	CandidatePolicy     int
	WorkerPolicy        int
	ControllerPolicy    int
	SeccompFinal        int
	RTMManifest         int
	RTMLinkEvidence     int
}

// RuntimeInputClosureV6 is the fully read and digest-bound static input set.
type RuntimeInputClosureV6 struct {
	Contract CaptureContractV6
	Inputs   RuntimeInputBytesV6
}

type RuntimeInputBytesV7 = RuntimeInputBytesV6
type RuntimeInputFDsV7 = RuntimeInputFDsV6

// RuntimeInputClosureV7 is the fully read C7 static input set.
type RuntimeInputClosureV7 struct {
	Contract CaptureContractV7
	Inputs   RuntimeInputBytesV7
}

// RuntimeInputBytesV8 contains the thirteen historical static inputs and the
// exact sealed current-executable object on fd19.
type RuntimeInputBytesV8 struct {
	CandidateELF        []byte
	WorkerELF           []byte
	ControllerELF       []byte
	PolicyTemplate      []byte
	CallsiteManifest    []byte
	CompilerReceipt     []byte
	SeccompObjectBundle []byte
	CandidatePolicy     []byte
	WorkerPolicy        []byte
	ControllerPolicy    []byte
	SeccompFinal        []byte
	RTMManifest         []byte
	RTMLinkEvidence     []byte
	CurrentExecutable   []byte
}

// RuntimeInputFDsV8 names the fourteen immutable content descriptors on the
// C8 producer and validator boundaries. fd18 remains the distinct output.
type RuntimeInputFDsV8 struct {
	CandidateELF        int
	WorkerELF           int
	ControllerELF       int
	PolicyTemplate      int
	CallsiteManifest    int
	CompilerReceipt     int
	SeccompObjectBundle int
	CandidatePolicy     int
	WorkerPolicy        int
	ControllerPolicy    int
	SeccompFinal        int
	RTMManifest         int
	RTMLinkEvidence     int
	CurrentExecutable   int
}

// RuntimeInputClosureV8 is the fully read C8 producer or validator input set.
// The loader validates the role-specific current-executable binding.
type RuntimeInputClosureV8 struct {
	Contract CaptureContractV8
	Inputs   RuntimeInputBytesV8
}

type RuntimeInputBytesV9 = RuntimeInputBytesV8
type RuntimeInputFDsV9 = RuntimeInputFDsV8

type RuntimeInputClosureV9 struct {
	Contract CaptureContractV9
	Inputs   RuntimeInputBytesV9
}

type RuntimeInputBytesV10 = RuntimeInputBytesV9
type RuntimeInputFDsV10 = RuntimeInputFDsV9

type RuntimeInputClosureV10 struct {
	Contract CaptureContractV10
	Inputs   RuntimeInputBytesV10
}

// ParseCaptureContractV6 accepts only exact RFC 8785 bytes, the complete C6
// constant projection, one nonzero Ed25519 key, and twenty-one nonzero
// lowercase SHA-256 values.
func ParseCaptureContractV6(raw []byte) (CaptureContractV6, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C6",
		captureContractConstantProjectionSHA256V6,
		captureContractDynamicDigestNamesV6[:],
	)
	if err != nil {
		return CaptureContractV6{}, err
	}
	return CaptureContractV6{captureContractFieldsV6: fields}, nil
}

// ParseCaptureContractV7 accepts only the exact canonical C7 contract and its
// raw-output-envelope constant projection.
func ParseCaptureContractV7(raw []byte) (CaptureContractV7, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C7",
		captureContractConstantProjectionSHA256V7,
		captureContractDynamicDigestNamesV6[:],
	)
	if err != nil {
		return CaptureContractV7{}, err
	}
	return CaptureContractV7{captureContractFieldsV6: fields}, nil
}

// ParseCaptureContractV8 accepts only the exact canonical C8 contract and its
// execution-identity/runtime-input/output-envelope constant projection.
func ParseCaptureContractV8(raw []byte) (CaptureContractV8, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C8",
		captureContractConstantProjectionSHA256V8,
		captureContractDynamicDigestNamesV8,
	)
	if err != nil {
		return CaptureContractV8{}, err
	}
	return CaptureContractV8{captureContractFieldsV6: fields}, nil
}

func ParseCaptureContractV9(raw []byte) (CaptureContractV9, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C9",
		captureContractConstantProjectionSHA256V9,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV9{}, err
	}
	return CaptureContractV9{captureContractFieldsV6: fields}, nil
}

func ParseCaptureContractV10(raw []byte) (CaptureContractV10, error) {
	fields, err := parseCaptureContractV6(
		raw,
		"C10",
		captureContractConstantProjectionSHA256V10,
		captureContractDynamicDigestNamesV9,
	)
	if err != nil {
		return CaptureContractV10{}, err
	}
	return CaptureContractV10{captureContractFieldsV6: fields}, nil
}

func parseCaptureContractV6(
	raw []byte,
	label string,
	constantProjectionSHA256 [32]byte,
	dynamicDigestNames []string,
) (captureContractFieldsV6, error) {
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, maxCaptureContractBytesV6)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return captureContractFieldsV6{}, failure(
			"CSE3001",
			"%s contract is not exact canonical JSON",
			label,
		)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return captureContractFieldsV6{}, failure("CSE3001", "decode %s contract: %v", label, err)
	}
	publicKey, err := decodePublicKeyV6(root["trace_authority_public_key_ed25519_hex"])
	if err != nil {
		return captureContractFieldsV6{}, failure(
			"CSE3001",
			"%s trace-authority public key is invalid",
			label,
		)
	}
	delete(root, "trace_authority_public_key_ed25519_hex")

	digests := make(map[string][32]byte, len(dynamicDigestNames))
	for _, name := range dynamicDigestNames {
		encoded, ok := root[name]
		if !ok {
			return captureContractFieldsV6{}, failure(
				"CSE3001",
				"%s contract digest %s is absent",
				label,
				name,
			)
		}
		var text string
		if err := json.Unmarshal(encoded, &text); err != nil {
			return captureContractFieldsV6{}, failure(
				"CSE3001",
				"%s contract digest %s is not a string",
				label,
				name,
			)
		}
		value, err := decodeDigestV6(text)
		if err != nil {
			return captureContractFieldsV6{}, failure(
				"CSE3001",
				"%s contract digest %s is invalid",
				label,
				name,
			)
		}
		digests[name] = value
		delete(root, name)
	}
	keyID := TraceAuthorityKeyIDV1(publicKey)
	if digests["trace_authority_key_id_sha256"] != keyID {
		return captureContractFieldsV6{}, failure(
			"CSE3001",
			"%s trace-authority key identifier mismatch",
			label,
		)
	}
	projectionRaw, err := json.Marshal(root)
	if err != nil {
		return captureContractFieldsV6{}, failure(
			"CSE3001",
			"encode %s constant projection: %v",
			label,
			err,
		)
	}
	projectionRaw, err = canonical.CanonicalizeBounded(
		projectionRaw,
		maxCaptureContractBytesV6,
	)
	if err != nil || sha256.Sum256(projectionRaw) != constantProjectionSHA256 {
		return captureContractFieldsV6{}, failure(
			"CSE3001",
			"%s constant projection drifted",
			label,
		)
	}
	return captureContractFieldsV6{
		SHA256:                   sha256.Sum256(raw),
		TraceAuthorityPublicKey:  publicKey,
		TraceAuthorityKeyID:      keyID,
		digests:                  digests,
		constantProjectionSHA256: constantProjectionSHA256,
	}, nil
}

// ValidateRuntimeInputDigestsV6 binds every static descriptor byte string to
// the parsed C6 contract before any child launch or evidence read.
func ValidateRuntimeInputDigestsV6(
	contract CaptureContractV6,
	inputs RuntimeInputBytesV6,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V6,
		"C6",
		len(captureContractDynamicDigestNamesV6),
		inputs,
	)
}

// ValidateRuntimeInputDigestsV7 binds the same thirteen immutable inputs to a
// parsed C7 contract.
func ValidateRuntimeInputDigestsV7(
	contract CaptureContractV7,
	inputs RuntimeInputBytesV7,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V7,
		"C7",
		len(captureContractDynamicDigestNamesV6),
		inputs,
	)
}

// ValidateCaptureRuntimeInputDigestsV8 binds all fourteen immutable producer
// inputs, including the exact executable that entered through fd19.
func ValidateCaptureRuntimeInputDigestsV8(
	contract CaptureContractV8,
	inputs RuntimeInputBytesV8,
) error {
	if err := validateRuntimeInputDigestsV8(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV8(
		contract,
		inputs.CurrentExecutable,
		"capture_producer_binding_sha256",
		"capture producer",
	)
}

// ValidateValidatorRuntimeInputDigestsV8 binds all fourteen immutable
// validator inputs and rejects a producer executable substituted on fd19.
func ValidateValidatorRuntimeInputDigestsV8(
	contract CaptureContractV8,
	inputs RuntimeInputBytesV8,
) error {
	if err := validateRuntimeInputDigestsV8(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV8(
		contract,
		inputs.CurrentExecutable,
		"validator_executable_binding_sha256",
		"validator",
	)
}

// ValidateControllerExecutableBytesV8 binds the exact descriptor-launched
// controller image to controller_elf_sha256 before execveat.
func ValidateControllerExecutableBytesV8(
	contract CaptureContractV8,
	raw []byte,
) error {
	return validateExecutableBytesV8(
		contract,
		raw,
		"controller_elf_sha256",
		"controller",
	)
}

func validateRuntimeInputDigestsV8(
	contract CaptureContractV8,
	inputs RuntimeInputBytesV8,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V8,
		"C8",
		len(captureContractDynamicDigestNamesV8),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV8(
	contract CaptureContractV8,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV8(contract) || len(raw) == 0 {
		return failure("CSE3001", "C8 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C8 %s executable digest mismatch", role)
	}
	return nil
}

func trustedCaptureContractV8(contract CaptureContractV8) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V8 ||
		len(contract.digests) != len(captureContractDynamicDigestNamesV8) ||
		contract.TraceAuthorityPublicKey == ([ed25519.PublicKeySize]byte{}) ||
		contract.TraceAuthorityKeyID != TraceAuthorityKeyIDV1(contract.TraceAuthorityPublicKey) {
		return false
	}
	for _, name := range captureContractExecutionIdentityDigestNamesV8 {
		if digestIsZero(contract.digests[name]) {
			return false
		}
	}
	return true
}

func trustedCaptureContractV9(contract CaptureContractV9) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V9 ||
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

func trustedCaptureContractV10(contract CaptureContractV10) bool {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V10 ||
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

func validateRuntimeInputDigestsV9(
	contract CaptureContractV9,
	inputs RuntimeInputBytesV9,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V9,
		"C9",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV9(
	contract CaptureContractV9,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV9(contract) || len(raw) == 0 {
		return failure("CSE3001", "C9 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C9 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV9(
	contract CaptureContractV9,
	inputs RuntimeInputBytesV9,
) error {
	if err := validateRuntimeInputDigestsV9(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV9(
		contract, inputs.CurrentExecutable,
		"capture_producer_binding_sha256", "capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV9(
	contract CaptureContractV9,
	inputs RuntimeInputBytesV9,
) error {
	if err := validateRuntimeInputDigestsV9(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV9(
		contract, inputs.CurrentExecutable,
		"validator_executable_binding_sha256", "validator",
	)
}

func ValidateControllerExecutableBytesV9(
	contract CaptureContractV9,
	raw []byte,
) error {
	return validateExecutableBytesV9(
		contract, raw, "controller_elf_sha256", "controller",
	)
}

func validateRuntimeInputDigestsV10(
	contract CaptureContractV10,
	inputs RuntimeInputBytesV10,
) error {
	return validateRuntimeInputDigestsV6(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V10,
		"C10",
		len(captureContractDynamicDigestNamesV9),
		runtimeInputBytesV6FromV8(inputs),
	)
}

func validateExecutableBytesV10(
	contract CaptureContractV10,
	raw []byte,
	digestName string,
	role string,
) error {
	if !trustedCaptureContractV10(contract) || len(raw) == 0 {
		return failure("CSE3001", "C10 %s executable input is not trusted", role)
	}
	want, ok := contract.digests[digestName]
	if !ok || sha256.Sum256(raw) != want {
		return failure("CSE3001", "C10 %s executable digest mismatch", role)
	}
	return nil
}

func ValidateCaptureRuntimeInputDigestsV10(
	contract CaptureContractV10,
	inputs RuntimeInputBytesV10,
) error {
	if err := validateRuntimeInputDigestsV10(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV10(
		contract, inputs.CurrentExecutable,
		"capture_producer_binding_sha256", "capture producer",
	)
}

func ValidateValidatorRuntimeInputDigestsV10(
	contract CaptureContractV10,
	inputs RuntimeInputBytesV10,
) error {
	if err := validateRuntimeInputDigestsV10(contract, inputs); err != nil {
		return err
	}
	return validateExecutableBytesV10(
		contract, inputs.CurrentExecutable,
		"validator_executable_binding_sha256", "validator",
	)
}

func ValidateControllerExecutableBytesV10(
	contract CaptureContractV10,
	raw []byte,
) error {
	return validateExecutableBytesV10(
		contract, raw, "controller_elf_sha256", "controller",
	)
}

func runtimeInputBytesV6FromV8(inputs RuntimeInputBytesV8) RuntimeInputBytesV6 {
	return RuntimeInputBytesV6{
		CandidateELF:        inputs.CandidateELF,
		WorkerELF:           inputs.WorkerELF,
		ControllerELF:       inputs.ControllerELF,
		PolicyTemplate:      inputs.PolicyTemplate,
		CallsiteManifest:    inputs.CallsiteManifest,
		CompilerReceipt:     inputs.CompilerReceipt,
		SeccompObjectBundle: inputs.SeccompObjectBundle,
		CandidatePolicy:     inputs.CandidatePolicy,
		WorkerPolicy:        inputs.WorkerPolicy,
		ControllerPolicy:    inputs.ControllerPolicy,
		SeccompFinal:        inputs.SeccompFinal,
		RTMManifest:         inputs.RTMManifest,
		RTMLinkEvidence:     inputs.RTMLinkEvidence,
	}
}

func validateRuntimeInputDigestsV6(
	contract captureContractFieldsV6,
	constantProjectionSHA256 [32]byte,
	label string,
	dynamicDigestCount int,
	inputs RuntimeInputBytesV6,
) error {
	if contract.SHA256 == ([32]byte{}) ||
		contract.constantProjectionSHA256 != constantProjectionSHA256 ||
		len(contract.digests) != dynamicDigestCount ||
		contract.TraceAuthorityPublicKey == ([ed25519.PublicKeySize]byte{}) ||
		contract.TraceAuthorityKeyID != TraceAuthorityKeyIDV1(contract.TraceAuthorityPublicKey) {
		return failure("CSE3001", "%s contract was not parsed from trusted bytes", label)
	}
	rows := [...]struct {
		name string
		raw  []byte
	}{
		{"candidate_elf_sha256", inputs.CandidateELF},
		{"worker_elf_sha256", inputs.WorkerELF},
		{"controller_elf_sha256", inputs.ControllerELF},
		{"policy_template_sha256", inputs.PolicyTemplate},
		{"terminal_callsite_manifest_sha256", inputs.CallsiteManifest},
		{"seccomp_compiler_receipt_sha256", inputs.CompilerReceipt},
		{"seccomp_object_bundle_sha256", inputs.SeccompObjectBundle},
		{"candidate_seccomp_profile_sha256", inputs.CandidatePolicy},
		{"worker_seccomp_profile_sha256", inputs.WorkerPolicy},
		{"controller_seccomp_profile_sha256", inputs.ControllerPolicy},
		{"seccomp_v2_final_receipt_sha256", inputs.SeccompFinal},
		{"rtm_manifest_sha256", inputs.RTMManifest},
		{"rtm_link_evidence_sha256", inputs.RTMLinkEvidence},
	}
	for _, row := range rows {
		if len(row.raw) == 0 || sha256.Sum256(row.raw) != contract.digests[row.name] {
			return failure("CSE3001", "%s runtime input %s digest mismatch", label, row.name)
		}
	}
	return nil
}

func decodePublicKeyV6(encoded json.RawMessage) ([ed25519.PublicKeySize]byte, error) {
	var result [ed25519.PublicKeySize]byte
	var text string
	if len(encoded) == 0 || json.Unmarshal(encoded, &text) != nil ||
		len(text) != hex.EncodedLen(len(result)) {
		return result, fmt.Errorf("Ed25519 public key encoding is invalid")
	}
	decoded, err := hex.DecodeString(text)
	if err != nil || hex.EncodeToString(decoded) != text {
		return result, fmt.Errorf("Ed25519 public key is not lowercase hexadecimal")
	}
	copy(result[:], decoded)
	if result == ([ed25519.PublicKeySize]byte{}) {
		return result, fmt.Errorf("Ed25519 public key is zero")
	}
	return result, nil
}

func decodeDigestV6(text string) ([32]byte, error) {
	var result [32]byte
	if len(text) != hex.EncodedLen(len(result)) {
		return result, fmt.Errorf("SHA-256 text has %d bytes", len(text))
	}
	decoded, err := hex.DecodeString(text)
	if err != nil || hex.EncodeToString(decoded) != text {
		return result, fmt.Errorf("SHA-256 text is not lowercase hexadecimal")
	}
	copy(result[:], decoded)
	if result == ([32]byte{}) {
		return result, fmt.Errorf("SHA-256 value is zero")
	}
	return result, nil
}
