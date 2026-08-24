package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func TestCSE3001CaptureContractV6BindsExactSchemaProjection(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	raw := captureContractV6RuntimeFixture(t, inputs)
	contract, err := ParseCaptureContractV6(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.SHA256 != sha256.Sum256(raw) {
		t.Fatal("capture contract digest drifted")
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	mutations := []func(map[string]any){
		func(current map[string]any) { current["protocol_abi"] = float64(4) },
		func(current map[string]any) { current["unknown"] = "forbidden" },
		func(current map[string]any) { current["candidate_elf_sha256"] = strings.Repeat("0", 64) },
		func(current map[string]any) {
			rows := current["delegated_proc_fd_table"].([]any)
			rows[0].(map[string]any)["target_fd"] = float64(201)
		},
	}
	for index, mutate := range mutations {
		var current map[string]any
		if err := json.Unmarshal(raw, &current); err != nil {
			t.Fatal(err)
		}
		mutate(current)
		mutated := canonicalJSONV6(t, current)
		if _, err := ParseCaptureContractV6(mutated); FailureCode(err) != "CSE3001" {
			t.Fatalf("mutation %d failure = %v, want CSE3001", index, err)
		}
	}
	if _, err := ParseCaptureContractV6(append(append([]byte(nil), raw...), '\n')); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("noncanonical failure = %v, want CSE3001", err)
	}
}

func TestCSE3001RuntimeInputClosureV6RejectsEveryDigestSubstitution(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	contract, err := ParseCaptureContractV6(captureContractV6RuntimeFixture(t, inputs))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRuntimeInputDigestsV6(contract, inputs); err != nil {
		t.Fatal(err)
	}

	fixture := reflect.ValueOf(&inputs).Elem()
	for index := 0; index < fixture.NumField(); index++ {
		mutated := inputs
		field := reflect.ValueOf(&mutated).Elem().Field(index)
		field.SetBytes(append(append([]byte(nil), field.Bytes()...), byte(index+1)))
		if err := ValidateRuntimeInputDigestsV6(contract, mutated); FailureCode(err) != "CSE3001" {
			t.Fatalf("field %s failure = %v, want CSE3001", fixture.Type().Field(index).Name, err)
		}
	}
}

func TestCSE3001RuntimeInputFDsV6AreDistinctStableAndReadOnly(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("C6 descriptor closure requires Linux")
	}
	inputs := runtimeInputBytesV6Fixture()
	contractRaw := captureContractV6RuntimeFixture(t, inputs)
	contractFile := writeReadOnlyRuntimeInputV6(t, "contract", contractRaw)
	defer contractFile.Close()
	fds, files, paths := runtimeInputFDsV6Fixture(t, inputs)
	defer closeRuntimeInputFilesV6(files)

	closure, err := LoadRuntimeInputClosureV6(int(contractFile.Fd()), fds)
	if err != nil {
		t.Fatal(err)
	}
	if closure.Contract.SHA256 != sha256.Sum256(contractRaw) ||
		!reflect.DeepEqual(closure.Inputs, inputs) {
		t.Fatal("loaded runtime-input closure drifted")
	}

	aliased := fds
	aliased.WorkerELF = aliased.CandidateELF
	if _, err := LoadRuntimeInputClosureV6(int(contractFile.Fd()), aliased); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("alias failure = %v, want CSE3001", err)
	}

	writable, err := os.OpenFile(paths[0], os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writable.Close()
	writableInput := fds
	writableInput.CandidateELF = int(writable.Fd())
	if _, err := LoadRuntimeInputClosureV6(int(contractFile.Fd()), writableInput); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("writable failure = %v, want CSE3001", err)
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	nonregular := fds
	nonregular.RTMLinkEvidence = int(reader.Fd())
	if _, err := LoadRuntimeInputClosureV6(int(contractFile.Fd()), nonregular); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("nonregular failure = %v, want CSE3001", err)
	}
}

func TestCSE3001RuntimeInputFDsV7BindOnlyTheC7Contract(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("C7 descriptor closure requires Linux")
	}
	inputs := runtimeInputBytesV6Fixture()
	contractRaw := captureContractV7RuntimeFixture(t, inputs)
	contractFile := writeReadOnlyRuntimeInputV6(t, "contract-v7", contractRaw)
	defer contractFile.Close()
	fds, files, _ := runtimeInputFDsV6Fixture(t, inputs)
	defer closeRuntimeInputFilesV6(files)

	closure, err := LoadRuntimeInputClosureV7(int(contractFile.Fd()), fds)
	if err != nil {
		t.Fatal(err)
	}
	if closure.Contract.SHA256 != sha256.Sum256(contractRaw) ||
		!reflect.DeepEqual(closure.Inputs, inputs) {
		t.Fatal("loaded C7 runtime-input closure drifted")
	}
	if _, err := LoadRuntimeInputClosureV6(
		int(contractFile.Fd()),
		fds,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("C7 contract accepted by C6 closure: %v", err)
	}
}

func TestCSE3001CaptureContractV8BindsExecutionIdentityClosure(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable")
	raw := captureContractV8RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV8(raw)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	for name, want := range map[string][32]byte{
		"attempt_binding_sha256":              sha256.Sum256([]byte("attempt")),
		"execution_generation_id":             sha256.Sum256([]byte("generation")),
		"head_commit":                         sha256.Sum256([]byte("head")),
		"source_tree_sha256":                  sha256.Sum256([]byte("source-tree")),
		"capture_producer_binding_sha256":     sha256.Sum256(currentExecutable),
		"validator_executable_binding_sha256": sha256.Sum256([]byte("validator-executable")),
	} {
		got, ok := contract.Digest(name)
		if !ok || got != want {
			t.Fatalf("C8 digest %s = %x, %v, want %x", name, got, ok, want)
		}
	}
	if identity.AttemptBindingSHA256 != sha256.Sum256([]byte("attempt")) ||
		identity.ExecutionGenerationID != sha256.Sum256([]byte("generation")) ||
		identity.HeadCommitSHA256 != sha256.Sum256([]byte("head")) ||
		identity.SourceTreeSHA256 != sha256.Sum256([]byte("source-tree")) ||
		identity.CaptureProducerBindingSHA256 != sha256.Sum256(currentExecutable) ||
		identity.ValidatorExecutableBindingSHA256 != sha256.Sum256([]byte("validator-executable")) {
		t.Fatalf("C8 execution identity = %#v", identity)
	}
	if _, err := ParseCaptureContractV7(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C8 contract accepted by C7 parser: %v", err)
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"attempt_binding_sha256",
		"execution_generation_id",
		"head_commit",
		"source_tree_sha256",
		"capture_producer_binding_sha256",
		"validator_executable_binding_sha256",
	} {
		mutated := cloneJSONMapV8(t, value)
		mutated[name] = strings.Repeat("0", 64)
		if _, err := ParseCaptureContractV8(canonicalJSONV6(t, mutated)); FailureCode(
			err,
		) != "CSE3001" {
			t.Fatalf("zero C8 identity %s failure = %v, want CSE3001", name, err)
		}
		mutated = cloneJSONMapV8(t, value)
		delete(mutated, name)
		if _, err := ParseCaptureContractV8(canonicalJSONV6(t, mutated)); FailureCode(
			err,
		) != "CSE3001" {
			t.Fatalf("missing C8 identity %s failure = %v, want CSE3001", name, err)
		}
	}
	mutated := cloneJSONMapV8(t, value)
	mutated["dirty"] = true
	if _, err := ParseCaptureContractV8(canonicalJSONV6(t, mutated)); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("dirty C8 contract failure = %v, want CSE3001", err)
	}
}

func TestCSE3001CaptureContractV9BindsPreTraceLaunchAuthority(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v9")
	raw := captureContractV9RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV9(raw)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][32]byte{
		"controller_identity_sha256":    sha256.Sum256([]byte("controller-identity-v9")),
		"receipt_sink_policy_sha256":    sha256.Sum256([]byte("receipt-sink-policy-v9")),
		"capture_ready_callsite_sha256": sha256.Sum256([]byte("capture-ready-callsite-v9")),
	} {
		got, ok := contract.Digest(name)
		if !ok || got != want {
			t.Fatalf("C9 digest %s = %x, %v, want %x", name, got, ok, want)
		}
	}
	if _, err := ParseCaptureContractV8(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C9 contract accepted by C8 parser: %v", err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"controller_identity_sha256",
		"receipt_sink_policy_sha256",
		"capture_ready_callsite_sha256",
	} {
		mutated := cloneJSONMapV8(t, value)
		delete(mutated, name)
		if _, err := ParseCaptureContractV9(
			canonicalJSONV6(t, mutated),
		); FailureCode(err) != "CSE3001" {
			t.Fatalf("missing C9 authority %s failure = %v, want CSE3001", name, err)
		}
	}
}

func TestCSE3001RuntimeInputFDsV8RequireExactSealedCurrentExecutable(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("C8 executable closure requires Linux x86-64")
	}
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable")
	contractRaw := captureContractV8RuntimeFixture(t, inputs, currentExecutable)
	contractFile := writeReadOnlyRuntimeInputV6(t, "contract-v8", contractRaw)
	defer contractFile.Close()
	fds, files, _ := runtimeInputFDsV6Fixture(t, inputs)
	defer closeRuntimeInputFilesV6(files)
	executable := writeSealedRuntimeExecutableV8(t, "capture", currentExecutable)
	defer executable.Close()
	v8fds := runtimeInputFDsV8Fixture(fds, int(executable.Fd()))

	closure, err := LoadCaptureRuntimeInputClosureV8(int(contractFile.Fd()), v8fds)
	if err != nil {
		t.Fatal(err)
	}
	if closure.Contract.SHA256 != sha256.Sum256(contractRaw) ||
		!bytesEqualV8(closure.Inputs.CurrentExecutable, currentExecutable) {
		t.Fatal("loaded C8 execution closure drifted")
	}
	if _, err := LoadValidatorRuntimeInputClosureV8(
		int(contractFile.Fd()), v8fds,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("capture executable accepted as validator: %v", err)
	}

	unsealed := writeReadOnlyRuntimeInputV6(t, "unsealed-executable", currentExecutable)
	defer unsealed.Close()
	bad := v8fds
	bad.CurrentExecutable = int(unsealed.Fd())
	if _, err := LoadCaptureRuntimeInputClosureV8(
		int(contractFile.Fd()), bad,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("unsealed executable failure = %v, want CSE3001", err)
	}

	substituted := writeSealedRuntimeExecutableV8(t, "substituted", []byte("other-executable"))
	defer substituted.Close()
	bad = v8fds
	bad.CurrentExecutable = int(substituted.Fd())
	if _, err := LoadCaptureRuntimeInputClosureV8(
		int(contractFile.Fd()), bad,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("substituted executable failure = %v, want CSE3001", err)
	}

	cloexec, err := syscall.Dup(int(executable.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(cloexec)
	if _, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL, uintptr(cloexec), syscall.F_SETFD, syscall.FD_CLOEXEC,
	); errno != 0 {
		t.Fatal(errno)
	}
	bad = v8fds
	bad.CurrentExecutable = cloexec
	if _, err := LoadCaptureRuntimeInputClosureV8(
		int(contractFile.Fd()), bad,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("close-on-exec executable failure = %v, want CSE3001", err)
	}
}

func TestCSE3009ExecutionIdentityProjectionRejectsEveryMismatch(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable")
	contract, err := ParseCaptureContractV8(
		captureContractV8RuntimeFixture(t, inputs, currentExecutable),
	)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	l4 := executionIdentityProjectionFixtureV8(t, contract, "L4")
	y2 := executionIdentityProjectionFixtureV8(t, contract, "Y2")
	v3 := executionIdentityProjectionFixtureV8(t, contract, "V3")
	if err := ValidateLaunchReceiptExecutionIdentityV1(contract, l4); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV1(contract, y2); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDomainVerdictExecutionIdentityV1(contract, v3); err != nil {
		t.Fatal(err)
	}

	for _, fixture := range []struct {
		name     string
		raw      []byte
		validate func([]byte) error
		fields   []string
	}{
		{"L4", l4, func(raw []byte) error { return ValidateLaunchReceiptExecutionIdentityV1(contract, raw) }, []string{"attempt_binding_sha256", "execution_generation_id", "head_commit", "source_tree_sha256", "dirty", "capture_contract_sha256"}},
		{"Y2", y2, func(raw []byte) error { return ValidateRawEvidenceReceiptExecutionIdentityV1(contract, raw) }, []string{"attempt_binding_sha256", "execution_generation_id", "head_commit", "source_tree_sha256", "dirty", "capture_producer_binding_sha256", "control_seal_capture_contract_sha256"}},
		{"V3", v3, func(raw []byte) error { return ValidateDomainVerdictExecutionIdentityV1(contract, raw) }, []string{"attempt_binding_sha256", "execution_generation_id", "head_commit", "source_tree_sha256", "dirty", "validator_executable_binding_sha256", "control_seal_capture_contract_sha256"}},
	} {
		var root map[string]any
		if err := json.Unmarshal(fixture.raw, &root); err != nil {
			t.Fatal(err)
		}
		for _, field := range fixture.fields {
			mutated := cloneJSONMapV8(t, root)
			if field == "dirty" {
				mutated[field] = true
			} else {
				mutated[field] = hexDigestV6([]byte("changed:" + field))
			}
			if err := fixture.validate(canonicalJSONV6(t, mutated)); err == nil {
				t.Fatalf("%s identity mutation %s passed", fixture.name, field)
			}
		}
	}
	if identity.CaptureProducerBindingSHA256 != sha256.Sum256(currentExecutable) {
		t.Fatal("C8 capture-producer identity drifted")
	}
}

func TestCSE3001RuntimeOutputFDV6IsEmptyBoundedAndReadbackExact(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("C6 descriptor closure requires Linux")
	}
	path := t.TempDir() + "/output"
	output, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	payload := []byte("bounded-output")
	if err := WriteNewOutputFDV6(int(output.Fd()), payload, 64); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(payload))
	if _, err := output.ReadAt(got, 0); err != nil || !reflect.DeepEqual(got, payload) {
		t.Fatalf("output readback = %q, %v", got, err)
	}
	if err := WriteNewOutputFDV6(int(output.Fd()), payload, 64); FailureCode(err) != "CSE3001" {
		t.Fatalf("overwrite failure = %v, want CSE3001", err)
	}
	if err := WriteNewOutputFDV6(int(output.Fd()), make([]byte, 65), 64); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("oversize failure = %v, want CSE3001", err)
	}
}

func runtimeInputBytesV6Fixture() RuntimeInputBytesV6 {
	return RuntimeInputBytesV6{
		CandidateELF:        []byte("candidate-elf"),
		WorkerELF:           []byte("worker-elf"),
		ControllerELF:       []byte("controller-elf"),
		PolicyTemplate:      []byte(`{"policy":"template"}`),
		CallsiteManifest:    []byte(`{"callsite":"manifest"}`),
		CompilerReceipt:     []byte(`{"compiler":"receipt"}`),
		SeccompObjectBundle: []byte("seccomp-object-bundle"),
		CandidatePolicy:     []byte(`{"policy":"candidate"}`),
		WorkerPolicy:        []byte(`{"policy":"worker"}`),
		ControllerPolicy:    []byte(`{"policy":"controller"}`),
		SeccompFinal:        []byte(`{"seccomp":"final"}`),
		RTMManifest:         []byte(`{"rtm":"manifest"}`),
		RTMLinkEvidence:     []byte(`{"rtm":"link-evidence"}`),
	}
}

func captureContractV6RuntimeFixture(t *testing.T, inputs RuntimeInputBytesV6) []byte {
	t.Helper()
	schemaRaw, err := os.ReadFile(
		"../../../docs/contracts/release/control-seal-capture-contract.v6.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	digests := runtimeInputDigestStringsV6(inputs)
	seed := sha256.Sum256([]byte("tetra trace authority runtime-input test key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	var publicKey [ed25519.PublicKeySize]byte
	copy(publicKey[:], privateKey[ed25519.SeedSize:])
	keyID := TraceAuthorityKeyIDV1(publicKey)
	value := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		property := schema.Properties[name]
		if constant, ok := property["const"]; ok {
			value[name] = constant
			continue
		}
		if name == "delegated_proc_fd_table" {
			value[name] = delegatedProcFDTableV6Fixture()
			continue
		}
		if name == "trace_authority_public_key_ed25519_hex" {
			value[name] = hex.EncodeToString(publicKey[:])
			continue
		}
		if name == "trace_authority_key_id_sha256" {
			value[name] = hex.EncodeToString(keyID[:])
			continue
		}
		if digest, ok := digests[name]; ok {
			value[name] = digest
		} else {
			value[name] = hexDigestV6([]byte("fixture:" + name))
		}
	}
	return canonicalJSONV6(t, value)
}

func captureContractV8RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) []byte {
	t.Helper()
	schemaRaw, err := os.ReadFile(
		"../../../docs/contracts/release/control-seal-capture-contract.v8.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	digests := runtimeInputDigestStringsV6(inputs)
	for name, raw := range map[string][]byte{
		"attempt_binding_sha256":              []byte("attempt"),
		"execution_generation_id":             []byte("generation"),
		"head_commit":                         []byte("head"),
		"source_tree_sha256":                  []byte("source-tree"),
		"capture_producer_binding_sha256":     currentExecutable,
		"validator_executable_binding_sha256": []byte("validator-executable"),
	} {
		digests[name] = hexDigestV6(raw)
	}
	seed := sha256.Sum256([]byte("tetra trace authority runtime-input test key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	var publicKey [ed25519.PublicKeySize]byte
	copy(publicKey[:], privateKey[ed25519.SeedSize:])
	keyID := TraceAuthorityKeyIDV1(publicKey)
	value := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		property := schema.Properties[name]
		if constant, ok := property["const"]; ok {
			value[name] = constant
			continue
		}
		switch name {
		case "delegated_proc_fd_table":
			value[name] = delegatedProcFDTableV6Fixture()
		case "trace_authority_public_key_ed25519_hex":
			value[name] = hex.EncodeToString(publicKey[:])
		case "trace_authority_key_id_sha256":
			value[name] = hex.EncodeToString(keyID[:])
		default:
			if digest, ok := digests[name]; ok {
				value[name] = digest
			} else {
				value[name] = hexDigestV6([]byte("fixture:" + name))
			}
		}
	}
	return canonicalJSONV6(t, value)
}

func captureContractV9RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) []byte {
	t.Helper()
	schemaRaw, err := os.ReadFile(
		"../../../docs/contracts/release/control-seal-capture-contract.v9.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	digests := runtimeInputDigestStringsV6(inputs)
	for name, raw := range map[string][]byte{
		"attempt_binding_sha256":              []byte("attempt"),
		"execution_generation_id":             []byte("generation"),
		"head_commit":                         []byte("head"),
		"source_tree_sha256":                  []byte("source-tree"),
		"capture_producer_binding_sha256":     currentExecutable,
		"validator_executable_binding_sha256": []byte("validator-executable"),
		"controller_identity_sha256":          []byte("controller-identity-v9"),
		"receipt_sink_policy_sha256":          []byte("receipt-sink-policy-v9"),
		"capture_ready_callsite_sha256":       []byte("capture-ready-callsite-v9"),
	} {
		digests[name] = hexDigestV6(raw)
	}
	seed := sha256.Sum256([]byte("tetra trace authority runtime-input test key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	var publicKey [ed25519.PublicKeySize]byte
	copy(publicKey[:], privateKey[ed25519.SeedSize:])
	keyID := TraceAuthorityKeyIDV1(publicKey)
	value := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		property := schema.Properties[name]
		if constant, ok := property["const"]; ok {
			value[name] = constant
			continue
		}
		switch name {
		case "delegated_proc_fd_table":
			value[name] = delegatedProcFDTableV6Fixture()
		case "trace_authority_public_key_ed25519_hex":
			value[name] = hex.EncodeToString(publicKey[:])
		case "trace_authority_key_id_sha256":
			value[name] = hex.EncodeToString(keyID[:])
		default:
			if digest, ok := digests[name]; ok {
				value[name] = digest
			} else {
				value[name] = hexDigestV6([]byte("fixture:" + name))
			}
		}
	}
	return canonicalJSONV6(t, value)
}

func cloneJSONMapV8(t *testing.T, input map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func runtimeInputFDsV8Fixture(base RuntimeInputFDsV6, executable int) RuntimeInputFDsV8 {
	return RuntimeInputFDsV8{
		CandidateELF: base.CandidateELF, WorkerELF: base.WorkerELF,
		ControllerELF: base.ControllerELF, PolicyTemplate: base.PolicyTemplate,
		CallsiteManifest: base.CallsiteManifest, CompilerReceipt: base.CompilerReceipt,
		SeccompObjectBundle: base.SeccompObjectBundle,
		CandidatePolicy:     base.CandidatePolicy, WorkerPolicy: base.WorkerPolicy,
		ControllerPolicy: base.ControllerPolicy, SeccompFinal: base.SeccompFinal,
		RTMManifest: base.RTMManifest, RTMLinkEvidence: base.RTMLinkEvidence,
		CurrentExecutable: executable,
	}
}

func writeSealedRuntimeExecutableV8(t *testing.T, name string, raw []byte) *os.File {
	t.Helper()
	encodedName := append([]byte("tetra-control-seal-"+name), 0)
	created, _, errno := syscall.Syscall(
		319,
		uintptr(unsafe.Pointer(&encodedName[0])),
		uintptr(0x0001|0x0002),
		0,
	)
	if errno != 0 {
		t.Fatalf("memfd_create: %v", errno)
	}
	writable := os.NewFile(created, name+"-writable")
	if writable == nil {
		t.Fatal("memfd descriptor is unavailable")
	}
	if written, err := writable.WriteAt(raw, 0); err != nil || written != len(raw) {
		writable.Close()
		t.Fatalf("write memfd: %d, %v", written, err)
	}
	if err := writable.Sync(); err != nil {
		writable.Close()
		t.Fatal(err)
	}
	if _, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL, writable.Fd(), 1033, 0x0f,
	); errno != 0 {
		writable.Close()
		t.Fatalf("seal memfd: %v", errno)
	}
	readOnlyFD, err := syscall.Open(
		"/proc/self/fd/"+strconv.FormatUint(uint64(writable.Fd()), 10),
		syscall.O_RDONLY,
		0,
	)
	if err != nil {
		writable.Close()
		t.Fatal(err)
	}
	if err := writable.Close(); err != nil {
		_ = syscall.Close(readOnlyFD)
		t.Fatal(err)
	}
	result := os.NewFile(uintptr(readOnlyFD), name+"-read-only")
	if result == nil {
		_ = syscall.Close(readOnlyFD)
		t.Fatal("read-only memfd descriptor is unavailable")
	}
	return result
}

func bytesEqualV8(left, right []byte) bool {
	return reflect.DeepEqual(left, right)
}

func executionIdentityProjectionFixtureV8(
	t *testing.T,
	contract CaptureContractV8,
	kind string,
) []byte {
	t.Helper()
	identity := contract.ExecutionIdentityV1()
	value := map[string]any{
		"attempt_binding_sha256":  hex.EncodeToString(identity.AttemptBindingSHA256[:]),
		"execution_generation_id": hex.EncodeToString(identity.ExecutionGenerationID[:]),
		"head_commit":             hex.EncodeToString(identity.HeadCommitSHA256[:]),
		"source_tree_sha256":      hex.EncodeToString(identity.SourceTreeSHA256[:]),
		"dirty":                   false,
	}
	switch kind {
	case "L4":
		value["capture_contract_sha256"] = hex.EncodeToString(contract.SHA256[:])
	case "Y2":
		value["capture_producer_binding_sha256"] = hex.EncodeToString(
			identity.CaptureProducerBindingSHA256[:],
		)
		value["control_seal_capture_contract_sha256"] = hex.EncodeToString(contract.SHA256[:])
	case "V3":
		value["validator_executable_binding_sha256"] = hex.EncodeToString(
			identity.ValidatorExecutableBindingSHA256[:],
		)
		value["control_seal_capture_contract_sha256"] = hex.EncodeToString(contract.SHA256[:])
	default:
		t.Fatalf("unknown execution identity projection %s", kind)
	}
	return canonicalJSONV6(t, value)
}

func runtimeInputDigestStringsV6(inputs RuntimeInputBytesV6) map[string]string {
	return map[string]string{
		"candidate_elf_sha256":              hexDigestV6(inputs.CandidateELF),
		"worker_elf_sha256":                 hexDigestV6(inputs.WorkerELF),
		"controller_elf_sha256":             hexDigestV6(inputs.ControllerELF),
		"policy_template_sha256":            hexDigestV6(inputs.PolicyTemplate),
		"terminal_callsite_manifest_sha256": hexDigestV6(inputs.CallsiteManifest),
		"seccomp_compiler_receipt_sha256":   hexDigestV6(inputs.CompilerReceipt),
		"seccomp_object_bundle_sha256":      hexDigestV6(inputs.SeccompObjectBundle),
		"candidate_seccomp_profile_sha256":  hexDigestV6(inputs.CandidatePolicy),
		"worker_seccomp_profile_sha256":     hexDigestV6(inputs.WorkerPolicy),
		"controller_seccomp_profile_sha256": hexDigestV6(inputs.ControllerPolicy),
		"seccomp_v2_final_receipt_sha256":   hexDigestV6(inputs.SeccompFinal),
		"rtm_manifest_sha256":               hexDigestV6(inputs.RTMManifest),
		"rtm_link_evidence_sha256":          hexDigestV6(inputs.RTMLinkEvidence),
	}
}

func hexDigestV6(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func canonicalJSONV6(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, 2<<20)
	if err != nil {
		t.Fatal(err)
	}
	return canonicalRaw
}

func delegatedProcFDTableV6Fixture() []map[string]any {
	type row struct {
		role, name, flags, access, origin string
		fmode                             uint32
	}
	rows := []row{
		{
			"PROC_DIRECTORY",
			".",
			"O_PATH|O_DIRECTORY|O_CLOEXEC",
			"PATH_ONLY",
			"CONTROLLER_BOUND_TARGET_PROCDIR",
			0,
		},
		{"PROC_MEM", "mem", "O_RDONLY|O_CLOEXEC", "READ_ONLY", "CANDIDATE_SELF_OPENED", 30},
		{"PROC_MAPS_A", "maps", "O_RDONLY|O_CLOEXEC", "READ_ONLY", "CANDIDATE_SELF_OPENED", 0},
		{"PROC_MAPS_B", "maps", "O_RDONLY|O_CLOEXEC", "READ_ONLY", "CANDIDATE_SELF_OPENED", 0},
		{"PROC_STAT", "stat", "O_RDONLY|O_CLOEXEC", "READ_ONLY", "CANDIDATE_SELF_OPENED", 0},
		{"PROC_STATUS_A", "status", "O_RDONLY|O_CLOEXEC", "READ_ONLY", "CANDIDATE_SELF_OPENED", 0},
		{"PROC_STATUS_B", "status", "O_RDONLY|O_CLOEXEC", "READ_ONLY", "CANDIDATE_SELF_OPENED", 0},
	}
	result := make([]map[string]any, len(rows))
	for index, current := range rows {
		result[index] = map[string]any{
			"ordinal": index, "target_fd": 200 + index,
			"role": current.role, "relative_name": current.name,
			"open_flags": current.flags, "access": current.access,
			"origin":           current.origin,
			"transfer_stage":   "AFTER_CANDIDATE_RECEIPT_SEALED_READBACK",
			"write_capability": false, "kernel_fmode_bit": current.fmode,
		}
	}
	return result
}

func runtimeInputFDsV6Fixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
) (RuntimeInputFDsV6, []*os.File, []string) {
	t.Helper()
	inputValue := reflect.ValueOf(inputs)
	var descriptors RuntimeInputFDsV6
	descriptorValue := reflect.ValueOf(&descriptors).Elem()
	if inputValue.NumField() != descriptorValue.NumField() {
		t.Fatal("runtime input byte/fd models have different cardinality")
	}
	files := make([]*os.File, inputValue.NumField())
	paths := make([]string, inputValue.NumField())
	for index := 0; index < inputValue.NumField(); index++ {
		name := fmt.Sprintf("input-%02d", index)
		file := writeReadOnlyRuntimeInputV6(t, name, inputValue.Field(index).Bytes())
		files[index] = file
		paths[index] = file.Name()
		descriptorValue.Field(index).SetInt(int64(file.Fd()))
	}
	return descriptors, files, paths
}

func writeReadOnlyRuntimeInputV6(t *testing.T, name string, raw []byte) *os.File {
	t.Helper()
	path := t.TempDir() + "/" + name
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func closeRuntimeInputFilesV6(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}
