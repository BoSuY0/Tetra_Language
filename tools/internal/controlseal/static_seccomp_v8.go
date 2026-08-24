package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"strings"

	"tetra_language/tools/internal/seccompc"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const staticSeccompReceiptByteLimitV8 = 2 << 20

var staticCompilerReceiptKeysV8 = []string{
	"schema", "abi", "decision", "target", "git_head", "git_tree_state",
	"git_status_sha256", "schema_sha256", "policy_template_sha256",
	"linux_uapi_sha256", "compiler_source_sha256",
	"compiler_executable_sha256", "oracle_source_sha256",
	"oracle_executable_sha256", "compiler_projection_sha256",
	"object_inventory_sha256", "semantic_ir_inventory_sha256",
	"control_source_sha256", "subset_proof_sha256",
	"role_disjointness_proof_sha256", "program_count", "programs",
	"selected_programs", "evidence_mode", "residual_nonclaims", "status",
	"resolved_policy_sha256", "program_bundle_sha256",
	"independent_oracle_sha256", "structural_proof_sha256",
	"semantic_proof_sha256", "slot_tail_proof_sha256",
	"exhaustive_projected_proof_sha256", "differential_proof_sha256",
	"mutation_proof_sha256", "mutation_count",
	"exhaustive_projected_rows_per_program",
	"differential_records_per_program", "callsite_manifest_sha256",
	"final_elf_set_sha256", "installed_program_sha256",
	"kernel_receipt_sha256", "negative_campaign_sha256",
	"kernel_installation_count",
}

var staticCompilerProgramKeysV8 = []string{
	"name", "variant", "kind", "profile", "terminal_count",
	"instruction_count", "relocation_count", "semantic_ir_sha256",
	"relocation_table_sha256", "object_sha256", "final_program_sha256",
}

var staticFinalReceiptKeysV8 = []string{
	"schema", "abi", "compiler_projection_sha256",
	"compiler_receipt_sha256", "policy_template_sha256",
	"callsite_manifest_sha256", "final_elf_set_sha256",
	"candidate_resolved_policy_sha256", "worker_resolved_policy_sha256",
	"controller_resolved_policy_sha256", "selected_programs",
	"installed_program_sha256", "independent_oracle_sha256",
	"kernel_receipt_sha256", "negative_campaign_sha256", "status",
}

type staticCompilerProgramV8 struct {
	Name                  string `json:"name"`
	Variant               uint8  `json:"variant"`
	Kind                  string `json:"kind"`
	Profile               string `json:"profile"`
	TerminalCount         uint8  `json:"terminal_count"`
	InstructionCount      uint32 `json:"instruction_count"`
	RelocationCount       uint32 `json:"relocation_count"`
	SemanticIRSHA256      string `json:"semantic_ir_sha256"`
	RelocationTableSHA256 string `json:"relocation_table_sha256"`
	ObjectSHA256          string `json:"object_sha256"`
	FinalProgramSHA256    string `json:"final_program_sha256"`
}

type staticCompilerReceiptV8 struct {
	Schema                         string                    `json:"schema"`
	ABI                            uint32                    `json:"abi"`
	Decision                       string                    `json:"decision"`
	Target                         string                    `json:"target"`
	GitHead                        string                    `json:"git_head"`
	GitTreeState                   string                    `json:"git_tree_state"`
	GitStatusSHA256                string                    `json:"git_status_sha256"`
	SchemaSHA256                   string                    `json:"schema_sha256"`
	PolicyTemplateSHA256           string                    `json:"policy_template_sha256"`
	LinuxUAPISHA256                string                    `json:"linux_uapi_sha256"`
	CompilerSourceSHA256           string                    `json:"compiler_source_sha256"`
	CompilerExecutableSHA256       string                    `json:"compiler_executable_sha256"`
	OracleSourceSHA256             string                    `json:"oracle_source_sha256"`
	OracleExecutableSHA256         string                    `json:"oracle_executable_sha256"`
	CompilerProjectionSHA256       string                    `json:"compiler_projection_sha256"`
	ObjectInventorySHA256          string                    `json:"object_inventory_sha256"`
	SemanticIRInventorySHA256      string                    `json:"semantic_ir_inventory_sha256"`
	ControlSourceSHA256            map[string]string         `json:"control_source_sha256"`
	SubsetProofSHA256              string                    `json:"subset_proof_sha256"`
	RoleDisjointnessProofSHA256    string                    `json:"role_disjointness_proof_sha256"`
	ProgramCount                   int                       `json:"program_count"`
	Programs                       []staticCompilerProgramV8 `json:"programs"`
	SelectedPrograms               []string                  `json:"selected_programs"`
	EvidenceMode                   string                    `json:"evidence_mode"`
	ResidualNonclaims              []string                  `json:"residual_nonclaims"`
	Status                         string                    `json:"status"`
	ResolvedPolicySHA256           []string                  `json:"resolved_policy_sha256"`
	ProgramBundleSHA256            string                    `json:"program_bundle_sha256"`
	IndependentOracleSHA256        string                    `json:"independent_oracle_sha256"`
	StructuralProofSHA256          string                    `json:"structural_proof_sha256"`
	SemanticProofSHA256            string                    `json:"semantic_proof_sha256"`
	SlotTailProofSHA256            string                    `json:"slot_tail_proof_sha256"`
	ExhaustiveProjectedProofSHA256 string                    `json:"exhaustive_projected_proof_sha256"`
	DifferentialProofSHA256        string                    `json:"differential_proof_sha256"`
	MutationProofSHA256            string                    `json:"mutation_proof_sha256"`
	MutationCount                  int                       `json:"mutation_count"`
	ExhaustiveRowsPerProgram       int                       `json:"exhaustive_projected_rows_per_program"`
	DifferentialRecordsPerProgram  int                       `json:"differential_records_per_program"`
	CallsiteManifestSHA256         string                    `json:"callsite_manifest_sha256"`
	FinalELFSetSHA256              string                    `json:"final_elf_set_sha256"`
	InstalledProgramSHA256         []string                  `json:"installed_program_sha256"`
	KernelReceiptSHA256            string                    `json:"kernel_receipt_sha256"`
	NegativeCampaignSHA256         string                    `json:"negative_campaign_sha256"`
	KernelInstallationCount        int                       `json:"kernel_installation_count"`
}

type staticFinalReceiptV8 struct {
	Schema                         string   `json:"schema"`
	ABI                            uint32   `json:"abi"`
	CompilerProjectionSHA256       string   `json:"compiler_projection_sha256"`
	CompilerReceiptSHA256          string   `json:"compiler_receipt_sha256"`
	PolicyTemplateSHA256           string   `json:"policy_template_sha256"`
	CallsiteManifestSHA256         string   `json:"callsite_manifest_sha256"`
	FinalELFSetSHA256              string   `json:"final_elf_set_sha256"`
	CandidateResolvedPolicySHA256  string   `json:"candidate_resolved_policy_sha256"`
	WorkerResolvedPolicySHA256     string   `json:"worker_resolved_policy_sha256"`
	ControllerResolvedPolicySHA256 string   `json:"controller_resolved_policy_sha256"`
	SelectedPrograms               []string `json:"selected_programs"`
	InstalledProgramSHA256         []string `json:"installed_program_sha256"`
	IndependentOracleSHA256        string   `json:"independent_oracle_sha256"`
	KernelReceiptSHA256            string   `json:"kernel_receipt_sha256"`
	NegativeCampaignSHA256         string   `json:"negative_campaign_sha256"`
	Status                         string   `json:"status"`
}

// SeccompStaticClosureV8 is the fully replayed immutable compiler, ELF,
// callsite, policy, program, and receipt lineage used before child launch.
type SeccompStaticClosureV8 struct {
	Template              *seccompc.Template
	Bundle                *seccompc.Bundle
	Manifest              *seccompc.CallsiteManifest
	Policies              [3]*seccompc.ResolvedPolicy
	FinalProgramSHA256    map[string][32]byte
	FinalELFSetSHA256     [32]byte
	CompilerReceiptSHA256 [32]byte
	FinalReceiptSHA256    [32]byte
}

// ValidateSeccompStaticInputsV8 replays the complete static seccomp lineage
// from supplied bytes only. It does not open a manifest pathname.
func ValidateSeccompStaticInputsV8(inputs RuntimeInputBytesV8) (SeccompStaticClosureV8, error) {
	result, err := validateSeccompStaticInputsV8(inputs)
	if err != nil {
		return SeccompStaticClosureV8{}, failure("CSE3001", "static seccomp closure: %v", err)
	}
	return result, nil
}

func validateSeccompStaticInputsV8(inputs RuntimeInputBytesV8) (SeccompStaticClosureV8, error) {
	objects, err := seccompc.ParseProgramObjectBundle(inputs.SeccompObjectBundle)
	if err != nil {
		return SeccompStaticClosureV8{}, err
	}
	template, canonicalTemplate, err := seccompc.ParseTemplate(inputs.PolicyTemplate)
	if err != nil || !bytes.Equal(inputs.PolicyTemplate, canonicalTemplate) {
		return SeccompStaticClosureV8{}, errors.New("policy template is not exact canonical bytes")
	}
	bundle, err := seccompc.Compile(inputs.PolicyTemplate, seccompc.CompileOptions{
		SchemaSHA256: objects[0].Header.SchemaSHA256,
	})
	if err != nil {
		return SeccompStaticClosureV8{}, fmt.Errorf("replay policy compiler: %w", err)
	}
	expectedObjectBundle, err := seccompc.MarshalProgramObjectBundle(bundle)
	if err != nil || !bytes.Equal(inputs.SeccompObjectBundle, expectedObjectBundle) {
		return SeccompStaticClosureV8{}, errors.New(
			"32-object bundle is not the exact compiler replay",
		)
	}
	manifest, canonicalManifest, err := seccompc.ParseCallsiteManifest(inputs.CallsiteManifest)
	if err != nil || !bytes.Equal(inputs.CallsiteManifest, canonicalManifest) {
		return SeccompStaticClosureV8{}, errors.New(
			"callsite manifest is not exact canonical bytes",
		)
	}
	if manifest.CompilerProjectionSHA256 != encodeStaticDigestV8(bundle.ProjectionSHA256) {
		return SeccompStaticClosureV8{}, errors.New(
			"callsite manifest compiler projection mismatch",
		)
	}
	elfInputs := [...][]byte{inputs.CandidateELF, inputs.WorkerELF, inputs.ControllerELF}
	policyInputs := [...][]byte{
		inputs.CandidatePolicy,
		inputs.WorkerPolicy,
		inputs.ControllerPolicy,
	}
	var policies [3]*seccompc.ResolvedPolicy
	finalELFSet := ""
	for index, role := range manifest.Roles {
		if role.ELFOwner.ELFSetSHA256 != finalELFSet && finalELFSet != "" {
			return SeccompStaticClosureV8{}, errors.New(
				"manifest roles do not share one final ELF set",
			)
		}
		finalELFSet = role.ELFOwner.ELFSetSHA256
		expected, err := seccompc.ResolveManifestRoleBytes(template, bundle, role, elfInputs[index])
		if err != nil {
			return SeccompStaticClosureV8{}, fmt.Errorf("resolve manifest role %d: %w", index, err)
		}
		actual, canonicalPolicy, err := seccompc.ParseResolvedPolicy(
			policyInputs[index],
			template,
			bundle,
		)
		if err != nil || !bytes.Equal(policyInputs[index], canonicalPolicy) {
			return SeccompStaticClosureV8{}, fmt.Errorf(
				"resolved policy %d is not exact canonical bytes",
				index,
			)
		}
		expectedRaw, err := seccompc.MarshalCanonical(expected)
		if err != nil || !bytes.Equal(policyInputs[index], expectedRaw) {
			return SeccompStaticClosureV8{}, fmt.Errorf(
				"resolved policy %d is not the exact ELF/manifest projection",
				index,
			)
		}
		policies[index] = actual
	}
	finalELFSetDigest, err := decodeDigestV6(finalELFSet)
	if err != nil {
		return SeccompStaticClosureV8{}, fmt.Errorf("final ELF set: %w", err)
	}
	if err := validateOrderedELFSetV9(elfInputs, finalELFSetDigest); err != nil {
		return SeccompStaticClosureV8{}, err
	}
	finalPrograms, err := materializeStaticProgramsV8(template, bundle, policies)
	if err != nil {
		return SeccompStaticClosureV8{}, err
	}
	compilerReceipt, err := validateStaticCompilerReceiptV8(
		inputs.CompilerReceipt,
		bundle,
		inputs.CallsiteManifest,
		policyInputs,
		finalPrograms,
		finalELFSetDigest,
	)
	if err != nil {
		return SeccompStaticClosureV8{}, err
	}
	if err := validateStaticFinalReceiptV8(
		inputs.SeccompFinal,
		inputs.CompilerReceipt,
		bundle,
		inputs.CallsiteManifest,
		policyInputs,
		finalPrograms,
		finalELFSetDigest,
		compilerReceipt,
	); err != nil {
		return SeccompStaticClosureV8{}, err
	}
	return SeccompStaticClosureV8{
		Template:              template,
		Bundle:                bundle,
		Manifest:              manifest,
		Policies:              policies,
		FinalProgramSHA256:    finalPrograms,
		FinalELFSetSHA256:     finalELFSetDigest,
		CompilerReceiptSHA256: sha256.Sum256(inputs.CompilerReceipt),
		FinalReceiptSHA256:    sha256.Sum256(inputs.SeccompFinal),
	}, nil
}

func validateOrderedELFSetV9(elfInputs [3][]byte, want [32]byte) error {
	got, err := ControlSealFinalELFSetSHA256V2(
		sha256.Sum256(elfInputs[0]),
		sha256.Sum256(elfInputs[1]),
		sha256.Sum256(elfInputs[2]),
	)
	if err != nil || got != want {
		return errors.New("C9 ordered final ELF set digest mismatch")
	}
	return nil
}

func materializeStaticProgramsV8(
	template *seccompc.Template,
	bundle *seccompc.Bundle,
	policies [3]*seccompc.ResolvedPolicy,
) (map[string][32]byte, error) {
	policyByVariant := map[uint8]*seccompc.ResolvedPolicy{
		5: policies[0], 6: policies[1], 7: policies[2],
	}
	for variant := uint8(0); variant <= 4; variant++ {
		policy, _, err := seccompc.BuildSyntheticResolvedPolicy(template, bundle, variant)
		if err != nil {
			return nil, err
		}
		policyByVariant[variant] = policy
	}
	values := make(map[uint8]seccompc.ResolutionValues, 8)
	for variant := uint8(0); variant <= 7; variant++ {
		current, err := seccompc.ResolutionFromPolicy(template, policyByVariant[variant])
		if err != nil {
			return nil, err
		}
		values[variant] = current
	}
	result := make(map[string][32]byte, seccompc.ProgramCount)
	for _, artifact := range bundle.Programs {
		_, root, err := seccompc.MaterializeProgram(artifact.Object, values[artifact.Variant])
		if err != nil {
			return nil, fmt.Errorf("materialize %s: %w", artifact.Name, err)
		}
		result[artifact.Name] = root
	}
	return result, nil
}

func validateStaticCompilerReceiptV8(
	raw []byte,
	bundle *seccompc.Bundle,
	manifestRaw []byte,
	policyInputs [3][]byte,
	finalPrograms map[string][32]byte,
	finalELFSet [32]byte,
) (*staticCompilerReceiptV8, error) {
	var receipt staticCompilerReceiptV8
	root, err := decodeExactCanonicalObjectV8(raw, staticSeccompReceiptByteLimitV8, &receipt)
	if err != nil || !exactStaticKeysV8(root, staticCompilerReceiptKeysV8) {
		return nil, errors.New("compiler receipt is not exact closed canonical JSON")
	}
	var programRows []map[string]json.RawMessage
	if err := json.Unmarshal(root["programs"], &programRows); err != nil ||
		len(programRows) != seccompc.ProgramCount {
		return nil, errors.New("compiler receipt program inventory shape mismatch")
	}
	for index := range programRows {
		if !exactStaticKeysV8(programRows[index], staticCompilerProgramKeysV8) {
			return nil, fmt.Errorf("compiler receipt program %d is not closed", index)
		}
	}
	if receipt.Schema != "tetra.seccomp.compiler-contract.v2" || receipt.ABI != 2 ||
		receipt.Decision != "ADR-SECCOMP-COMPILER-V2" || receipt.Target != seccompc.Target ||
		receipt.GitTreeState != "CLEAN" || receipt.Status != "PASS" ||
		receipt.EvidenceMode != "REAL_PINNED_KERNEL" ||
		!equalStaticStringsV8(receipt.ResidualNonclaims, []string{"NO_PRODUCT_IMAGE_CLAIM"}) ||
		receipt.ProgramCount != seccompc.ProgramCount || len(receipt.Programs) != seccompc.ProgramCount ||
		receipt.MutationCount <= 0 || receipt.ExhaustiveRowsPerProgram != 65_536 ||
		receipt.DifferentialRecordsPerProgram != 1_048_576 ||
		receipt.KernelInstallationCount != seccompc.ProgramCount {
		return nil, errors.New("compiler receipt fixed production contract mismatch")
	}
	if len(receipt.GitHead) != 40 || strings.ToLower(receipt.GitHead) != receipt.GitHead {
		return nil, errors.New("compiler receipt Git head is not canonical SHA-1")
	}
	if decoded, err := hex.DecodeString(receipt.GitHead); err != nil || len(decoded) != 20 {
		return nil, errors.New("compiler receipt Git head is not hexadecimal")
	}
	wantSelected := []string{"C5_R2", "C6_W2", "C7_R2"}
	if !equalStaticStringsV8(receipt.SelectedPrograms, wantSelected) ||
		len(receipt.ResolvedPolicySHA256) != 3 || len(receipt.InstalledProgramSHA256) != 3 {
		return nil, errors.New("compiler receipt selected program inventory mismatch")
	}
	if receipt.SchemaSHA256 != encodeStaticDigestV8(bundle.SchemaSHA256) ||
		receipt.PolicyTemplateSHA256 != encodeStaticDigestV8(bundle.TemplateSHA256) ||
		receipt.LinuxUAPISHA256 != encodeStaticDigestV8(bundle.LinuxUAPISHA256) ||
		receipt.CompilerProjectionSHA256 != encodeStaticDigestV8(bundle.ProjectionSHA256) ||
		receipt.CallsiteManifestSHA256 != encodeStaticDigestV8(sha256.Sum256(manifestRaw)) ||
		receipt.FinalELFSetSHA256 != encodeStaticDigestV8(finalELFSet) {
		return nil, errors.New("compiler receipt static input lineage mismatch")
	}
	if receipt.ObjectInventorySHA256 != encodeStaticDigestV8(
		staticInventoryRootV8(bundle, false),
	) ||
		receipt.SemanticIRInventorySHA256 != encodeStaticDigestV8(staticInventoryRootV8(bundle, true)) {
		return nil, errors.New("compiler receipt object inventory lineage mismatch")
	}
	for index, artifact := range bundle.Programs {
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			return nil, err
		}
		row := receipt.Programs[index]
		if row.Name != artifact.Name || row.Variant != artifact.Variant ||
			row.Kind != artifact.Kind || row.Profile != artifact.Profile ||
			row.TerminalCount != artifact.TerminalCount ||
			row.InstructionCount != object.Header.InstructionCount ||
			row.RelocationCount != object.Header.RelocationCount ||
			row.SemanticIRSHA256 != encodeStaticDigestV8(artifact.SemanticIRSHA256) ||
			row.RelocationTableSHA256 != encodeStaticDigestV8(
				object.Header.RelocationTableSHA256,
			) ||
			row.ObjectSHA256 != encodeStaticDigestV8(artifact.ObjectSHA256) ||
			row.FinalProgramSHA256 != encodeStaticDigestV8(finalPrograms[artifact.Name]) {
			return nil, fmt.Errorf("compiler receipt program %d lineage mismatch", index)
		}
	}
	for index, name := range wantSelected {
		if receipt.ResolvedPolicySHA256[index] != encodeStaticDigestV8(
			sha256.Sum256(policyInputs[index]),
		) ||
			receipt.InstalledProgramSHA256[index] != encodeStaticDigestV8(finalPrograms[name]) {
			return nil, fmt.Errorf("compiler receipt selected program %d lineage mismatch", index)
		}
	}
	compilerExecutable, err := decodeDigestV6(receipt.CompilerExecutableSHA256)
	if err != nil {
		return nil, errors.New("compiler receipt compiler executable digest is invalid")
	}
	oracleExecutable, err := decodeDigestV6(receipt.OracleExecutableSHA256)
	if err != nil {
		return nil, errors.New("compiler receipt oracle executable digest is invalid")
	}
	wantBundle, err := staticProgramBundleRootV8(
		bundle,
		finalPrograms,
		compilerExecutable,
		oracleExecutable,
	)
	if err != nil || receipt.ProgramBundleSHA256 != encodeStaticDigestV8(wantBundle) {
		return nil, errors.New("compiler receipt program-bundle root mismatch")
	}
	if err := validateStaticCompilerOpaqueRootsV8(&receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func validateStaticCompilerOpaqueRootsV8(receipt *staticCompilerReceiptV8) error {
	values := []string{
		receipt.GitStatusSHA256, receipt.CompilerSourceSHA256,
		receipt.CompilerExecutableSHA256, receipt.OracleSourceSHA256,
		receipt.OracleExecutableSHA256, receipt.SubsetProofSHA256,
		receipt.RoleDisjointnessProofSHA256, receipt.ProgramBundleSHA256,
		receipt.IndependentOracleSHA256, receipt.StructuralProofSHA256,
		receipt.SemanticProofSHA256, receipt.SlotTailProofSHA256,
		receipt.ExhaustiveProjectedProofSHA256, receipt.DifferentialProofSHA256,
		receipt.MutationProofSHA256, receipt.KernelReceiptSHA256,
		receipt.NegativeCampaignSHA256,
	}
	for _, value := range values {
		if _, err := decodeDigestV6(value); err != nil {
			return errors.New("compiler receipt contains an invalid proof digest")
		}
	}
	if len(receipt.ControlSourceSHA256) != 3 {
		return errors.New("compiler receipt control-source root inventory mismatch")
	}
	for _, name := range []string{"C5", "C6", "C7"} {
		if _, err := decodeDigestV6(receipt.ControlSourceSHA256[name]); err != nil {
			return errors.New("compiler receipt control-source root is invalid")
		}
	}
	return nil
}

func validateStaticFinalReceiptV8(
	raw []byte,
	compilerRaw []byte,
	bundle *seccompc.Bundle,
	manifestRaw []byte,
	policyInputs [3][]byte,
	finalPrograms map[string][32]byte,
	finalELFSet [32]byte,
	compiler *staticCompilerReceiptV8,
) error {
	var receipt staticFinalReceiptV8
	root, err := decodeExactCanonicalObjectV8(raw, staticSeccompReceiptByteLimitV8, &receipt)
	if err != nil || !exactStaticKeysV8(root, staticFinalReceiptKeysV8) {
		return errors.New("final seccomp receipt is not exact closed canonical JSON")
	}
	wantSelected := []string{"C5_R2", "C6_W2", "C7_R2"}
	if receipt.Schema != "tetra.control-seal.seccomp-final.v1" || receipt.ABI != 1 ||
		receipt.Status != "PASS" || !equalStaticStringsV8(receipt.SelectedPrograms, wantSelected) ||
		len(receipt.InstalledProgramSHA256) != 3 {
		return errors.New("final seccomp receipt fixed contract mismatch")
	}
	policyRoots := [...]string{
		receipt.CandidateResolvedPolicySHA256,
		receipt.WorkerResolvedPolicySHA256,
		receipt.ControllerResolvedPolicySHA256,
	}
	for index, name := range wantSelected {
		if policyRoots[index] != encodeStaticDigestV8(sha256.Sum256(policyInputs[index])) ||
			receipt.InstalledProgramSHA256[index] != encodeStaticDigestV8(finalPrograms[name]) {
			return fmt.Errorf("final seccomp receipt selected program %d mismatch", index)
		}
	}
	if receipt.CompilerProjectionSHA256 != encodeStaticDigestV8(bundle.ProjectionSHA256) ||
		receipt.CompilerReceiptSHA256 != encodeStaticDigestV8(sha256.Sum256(compilerRaw)) ||
		receipt.PolicyTemplateSHA256 != encodeStaticDigestV8(bundle.TemplateSHA256) ||
		receipt.CallsiteManifestSHA256 != encodeStaticDigestV8(sha256.Sum256(manifestRaw)) ||
		receipt.FinalELFSetSHA256 != encodeStaticDigestV8(finalELFSet) ||
		receipt.IndependentOracleSHA256 != compiler.IndependentOracleSHA256 ||
		receipt.KernelReceiptSHA256 != compiler.KernelReceiptSHA256 ||
		receipt.NegativeCampaignSHA256 != compiler.NegativeCampaignSHA256 {
		return errors.New("final seccomp receipt lineage mismatch")
	}
	return nil
}

func decodeExactCanonicalObjectV8(
	raw []byte,
	limit int,
	target any,
) (map[string]json.RawMessage, error) {
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, limit)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return nil, errors.New("input is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return nil, err
	}
	return root, nil
}

func exactStaticKeysV8[T any](root map[string]T, want []string) bool {
	if len(root) != len(want) {
		return false
	}
	for _, name := range want {
		if _, ok := root[name]; !ok {
			return false
		}
	}
	return true
}

func staticInventoryRootV8(bundle *seccompc.Bundle, semantic bool) [32]byte {
	digest := sha256.New()
	if semantic {
		digest.Write([]byte("tetra.seccomp.semantic-ir-inventory.v2\x00"))
	} else {
		digest.Write([]byte("tetra.seccomp.object-inventory.v2\x00"))
	}
	for _, artifact := range bundle.Programs {
		digest.Write([]byte(artifact.Name))
		digest.Write([]byte{0})
		if semantic {
			digest.Write(artifact.SemanticIRSHA256[:])
		} else {
			digest.Write(artifact.ObjectSHA256[:])
		}
	}
	return sumStaticHashV8(digest)
}

func staticProgramBundleRootV8(
	bundle *seccompc.Bundle,
	finalPrograms map[string][32]byte,
	compilerExecutable [32]byte,
	oracleExecutable [32]byte,
) ([32]byte, error) {
	if len(finalPrograms) != seccompc.ProgramCount {
		return [32]byte{}, errors.New("program-bundle root requires exactly 32 programs")
	}
	digest := sha256.New()
	digest.Write([]byte("tetra.seccomp.program-bundle.v2\x00"))
	digest.Write(bundle.SchemaSHA256[:])
	digest.Write(bundle.TemplateSHA256[:])
	digest.Write(compilerExecutable[:])
	digest.Write(oracleExecutable[:])
	digest.Write(bundle.LinuxUAPISHA256[:])
	writeStaticU32BEV8(digest, uint32(seccompc.ProgramCount))
	kinds := map[string]uint8{
		"B0": 0,
		"C1": 1,
		"W2": 2,
		"R2": 3,
		"H0": 4,
		"H1": 5,
		"H2": 6,
		"H3": 7,
	}
	profiles := map[string]uint8{
		"NORMAL_TWO_TERMINAL":    0,
		"HOST_H3_THREE_TERMINAL": 1,
		"UNUSED_KILL_ONLY":       2,
	}
	for _, artifact := range bundle.Programs {
		kind, kindOK := kinds[artifact.Kind]
		profile, profileOK := profiles[artifact.Profile]
		root, rootOK := finalPrograms[artifact.Name]
		if !kindOK || !profileOK || !rootOK {
			return [32]byte{}, errors.New("program-bundle row identity mismatch")
		}
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			return [32]byte{}, err
		}
		digest.Write([]byte{kind, artifact.Variant, profile, artifact.TerminalCount})
		writeStaticU32BEV8(digest, object.Header.InstructionCount)
		digest.Write(artifact.SemanticIRSHA256[:])
		digest.Write(object.Header.RelocationTableSHA256[:])
		digest.Write(root[:])
	}
	return sumStaticHashV8(digest), nil
}

func writeStaticU32BEV8(digest hash.Hash, value uint32) {
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], value)
	digest.Write(raw[:])
}

func sumStaticHashV8(digest hash.Hash) [32]byte {
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result
}

func encodeStaticDigestV8(value [32]byte) string {
	return hex.EncodeToString(value[:])
}

func equalStaticStringsV8(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
