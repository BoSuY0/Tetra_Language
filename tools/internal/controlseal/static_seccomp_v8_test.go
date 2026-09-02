package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/seccompc"
)

func TestControlSealStaticSeccompClosureV8AcceptsOneExactLineage(t *testing.T) {
	inputs := controlSealStaticSeccompFixtureV8(t)
	closure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"C5_R2", "C6_W2", "C7_R2"} {
		if closure.FinalProgramSHA256[name] == ([32]byte{}) {
			t.Fatalf("selected final program %s is absent", name)
		}
	}
	if closure.FinalELFSetSHA256 == ([32]byte{}) ||
		closure.CompilerReceiptSHA256 != sha256.Sum256(inputs.CompilerReceipt) ||
		closure.FinalReceiptSHA256 != sha256.Sum256(inputs.SeccompFinal) {
		t.Fatal("static closure roots are incomplete")
	}
}

func TestControlSealStaticSeccompClosureV8RejectsLineageSubstitution(t *testing.T) {
	baseline := controlSealStaticSeccompFixtureV8(t)
	mutations := map[string]func(RuntimeInputBytesV8) RuntimeInputBytesV8{
		"elf": func(inputs RuntimeInputBytesV8) RuntimeInputBytesV8 {
			inputs.CandidateELF = append([]byte(nil), inputs.CandidateELF...)
			inputs.CandidateELF[len(inputs.CandidateELF)-1] ^= 1
			return inputs
		},
		"object-bundle": func(inputs RuntimeInputBytesV8) RuntimeInputBytesV8 {
			inputs.SeccompObjectBundle = append([]byte(nil), inputs.SeccompObjectBundle...)
			inputs.SeccompObjectBundle[len(inputs.SeccompObjectBundle)-1] ^= 1
			return inputs
		},
		"cross-role-policy": func(inputs RuntimeInputBytesV8) RuntimeInputBytesV8 {
			inputs.CandidatePolicy = append([]byte(nil), inputs.WorkerPolicy...)
			return inputs
		},
		"compiler-receipt": func(inputs RuntimeInputBytesV8) RuntimeInputBytesV8 {
			inputs.CompilerReceipt = mutateStaticJSONV8(
				t,
				inputs.CompilerReceipt,
				func(root map[string]any) {
					root["program_count"] = 31
				},
			)
			return inputs
		},
		"final-receipt": func(inputs RuntimeInputBytesV8) RuntimeInputBytesV8 {
			inputs.SeccompFinal = mutateStaticJSONV8(
				t,
				inputs.SeccompFinal,
				func(root map[string]any) {
					root["status"] = "FAIL"
				},
			)
			return inputs
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateSeccompStaticInputsV8(mutate(baseline)); err == nil {
				t.Fatal("substituted seccomp lineage was accepted")
			}
		})
	}
}

func TestControlSealStaticSeccompClosureV8RejectsManifestCompilerProjectionSubstitution(
	t *testing.T,
) {
	inputs := controlSealStaticSeccompFixtureV8(t)
	inputs.CallsiteManifest = mutateStaticJSONV8(
		t,
		inputs.CallsiteManifest,
		func(root map[string]any) {
			root["compiler_projection_sha256"] = strings.Repeat("0", 64)
		},
	)
	_, err := ValidateSeccompStaticInputsV8(inputs)
	if err == nil ||
		!strings.Contains(err.Error(), "callsite manifest compiler projection mismatch") {
		t.Fatalf("compiler projection substitution error = %v", err)
	}
}

func TestControlSealSeccompTerminalManifestV87RequiresC17MessageTopology(t *testing.T) {
	template, _, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	wants := []struct {
		variant uint8
		role    string
		source  string
		prefix  string
		numbers []uint32
	}{
		{
			variant: 5,
			role:    "CANDIDATE",
			source:  "C5_TERMINAL_MSG_TUPLES",
			prefix:  "C5M",
			numbers: []uint32{46, 47, 47, 46, 47, 46, 47, 46, 46, 47},
		},
		{
			variant: 6,
			role:    "WORKER",
			source:  "C6_TERMINAL_MSG_TUPLES",
			prefix:  "C6M",
			numbers: []uint32{47, 46, 47, 47, 47, 46, 47, 46, 47},
		},
		{
			variant: 7,
			role:    "CONTROLLER",
			source:  "C7_TERMINAL_MSG_TUPLES",
			prefix:  "C7M",
			numbers: []uint32{47, 46, 46, 47, 46, 47, 46, 46, 47, 46, 47, 46},
		},
	}
	for _, want := range wants {
		source := controlSealTemplateSourceV87(t, template, want.source)
		if got := int(source.CardinalityByVariant[want.variant]); got != len(want.numbers) {
			t.Fatalf("%s cardinality = %d, want %d", want.source, got, len(want.numbers))
		}
		prefixCount := 0
		for _, rule := range template.Rules {
			if strings.HasPrefix(rule.ID, want.prefix) {
				prefixCount++
			}
		}
		if prefixCount != len(want.numbers) {
			t.Fatalf("%s rule count = %d, want %d", want.prefix, prefixCount, len(want.numbers))
		}
		for row, number := range want.numbers {
			id := fmt.Sprintf("%s%02d", want.prefix, row)
			rule := controlSealTemplateRuleV87(t, template, id)
			if rule.Role != want.role || rule.CallsiteID != id ||
				rule.SyscallNR != fmt.Sprintf("%08x", number) ||
				len(rule.Tuples) != 1 || len(rule.Tuples[0].Args) != 6 {
				t.Fatalf("%s identity or syscall topology mismatch", id)
			}
			for argument := 0; argument < 3; argument++ {
				if !controlSealExactSourceV87(
					rule.Tuples[0].Args[argument],
					want.source,
					uint16(row),
					uint16(argument),
				) {
					t.Fatalf("%s argument %d is not its exact source field", id, argument)
				}
			}
			for argument := 3; argument < 6; argument++ {
				if !controlSealExactZeroV87(rule.Tuples[0].Args[argument]) {
					t.Fatalf("%s argument %d is not exact zero", id, argument)
				}
			}
		}
	}
}

func TestControlSealSeccompTerminalManifestV87RequiresExactSixArgumentBindings(t *testing.T) {
	template, _, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range template.Sources {
		variant := uint8(0)
		for index, count := range source.CardinalityByVariant {
			if count != 0 {
				variant = uint8(index)
			}
		}
		if variant < 5 || strings.HasSuffix(source.ID, "TERMINAL_MSG_TUPLES") {
			continue
		}
		for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
			matches := 0
			for _, rule := range template.Rules {
				for _, tuple := range rule.Tuples {
					if !controlSealTupleUsesRowV87(tuple, source.ID, row) {
						continue
					}
					matches++
					if len(tuple.Args) != 6 {
						t.Fatalf(
							"%s row %d has %d arguments, want six",
							source.ID,
							row,
							len(tuple.Args),
						)
					}
					sourceBindings := 0
					for argument, domain := range tuple.Args {
						if domain.Kind != "EXACT" {
							t.Fatalf("%s row %d argument %d is not exact", source.ID, row, argument)
						}
						switch domain.Value.Kind {
						case "SOURCE":
							if domain.Value.SourceID != source.ID ||
								domain.Value.RowOrdinal != row ||
								int(domain.Value.FieldOrdinal) >= len(source.Fields) {
								t.Fatalf(
									"%s row %d argument %d has a substituted source binding",
									source.ID,
									row,
									argument,
								)
							}
							sourceBindings++
						case "LITERAL":
							if len(domain.Value.Value) != 16 {
								t.Fatalf(
									"%s row %d argument %d has a noncanonical literal",
									source.ID,
									row,
									argument,
								)
							}
						default:
							t.Fatalf(
								"%s row %d argument %d is not source-backed or literal",
								source.ID,
								row,
								argument,
							)
						}
					}
					if sourceBindings == 0 {
						t.Fatalf("%s row %d has no exact source binding", source.ID, row)
					}
				}
			}
			if matches != 1 {
				t.Fatalf("%s row %d maps to %d tuples, want one", source.ID, row, matches)
			}
		}
	}
}

func TestControlSealSeccompTerminalManifestV87RejectsValueOnlyFalseGreen(t *testing.T) {
	template, _, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	const sourceID = "C5_ADOPTION_TUPLES"
	for index := range template.Sources {
		if template.Sources[index].ID == sourceID {
			template.Sources[index].Fields = []seccompc.SourceField{{ID: "VALUE", Width: 32}}
		}
	}
	for ruleIndex := range template.Rules {
		for tupleIndex := range template.Rules[ruleIndex].Tuples {
			tuple := &template.Rules[ruleIndex].Tuples[tupleIndex]
			row, ok := controlSealTupleSourceRowV87(*tuple, sourceID)
			if !ok {
				continue
			}
			tuple.Args = []seccompc.Domain{
				{
					Kind: "EXACT",
					Value: seccompc.Scalar{
						Kind: "SOURCE", SourceID: sourceID, RowOrdinal: row,
					},
				},
				controlSealZeroDomainV87(),
				controlSealZeroDomainV87(),
				controlSealZeroDomainV87(),
				controlSealZeroDomainV87(),
				controlSealZeroDomainV87(),
			}
		}
	}
	if err := seccompc.ValidateTemplate(template); err == nil {
		t.Fatal("VALUE-only non-message source that zeros required arguments passed")
	}
}

func controlSealTemplateSourceV87(
	t *testing.T,
	template *seccompc.Template,
	id string,
) seccompc.Source {
	t.Helper()
	for _, source := range template.Sources {
		if source.ID == id {
			return source
		}
	}
	t.Fatalf("missing source %s", id)
	return seccompc.Source{}
}

func controlSealTemplateRuleV87(
	t *testing.T,
	template *seccompc.Template,
	id string,
) seccompc.Rule {
	t.Helper()
	for _, rule := range template.Rules {
		if rule.ID == id {
			return rule
		}
	}
	t.Fatalf("missing rule %s", id)
	return seccompc.Rule{}
}

func controlSealExactSourceV87(
	domain seccompc.Domain,
	sourceID string,
	row uint16,
	field uint16,
) bool {
	return domain.Kind == "EXACT" &&
		domain.Value.Kind == "SOURCE" &&
		domain.Value.SourceID == sourceID &&
		domain.Value.RowOrdinal == row &&
		domain.Value.FieldOrdinal == field
}

func controlSealExactZeroV87(domain seccompc.Domain) bool {
	return domain.Kind == "EXACT" &&
		domain.Value.Kind == "LITERAL" &&
		domain.Value.Value == "0000000000000000"
}

func controlSealTupleUsesRowV87(tuple seccompc.Tuple, sourceID string, row uint16) bool {
	_, ok := controlSealTupleSourceRowV87(tuple, sourceID)
	if !ok {
		return false
	}
	for _, argument := range tuple.Args {
		if argument.Kind == "EXACT" &&
			argument.Value.Kind == "SOURCE" &&
			argument.Value.SourceID == sourceID &&
			argument.Value.RowOrdinal == row {
			return true
		}
	}
	return false
}

func controlSealTupleSourceRowV87(
	tuple seccompc.Tuple,
	sourceID string,
) (uint16, bool) {
	for _, argument := range tuple.Args {
		if argument.Kind == "EXACT" &&
			argument.Value.Kind == "SOURCE" &&
			argument.Value.SourceID == sourceID {
			return argument.Value.RowOrdinal, true
		}
	}
	return 0, false
}

func controlSealZeroDomainV87() seccompc.Domain {
	return seccompc.Domain{
		Kind: "EXACT",
		Value: seccompc.Scalar{
			Kind: "LITERAL", Value: "0000000000000000",
		},
	}
}

func controlSealStaticSeccompFixtureV8(t *testing.T) RuntimeInputBytesV8 {
	t.Helper()
	template, templateRaw, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	schemaRaw := readControlSealStaticFixtureV8(t,
		"..", "..", "..", "docs", "contracts", "release",
		"seccomp-policy-template.v3.schema.json",
	)
	bundle, err := seccompc.Compile(templateRaw, seccompc.CompileOptions{
		SchemaSHA256: sha256.Sum256(schemaRaw),
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw := readControlSealStaticFixtureV8(t,
		"..", "..", "..", "docs", "contracts", "release",
		"control-seal-seccomp-callsite-manifest.v1.json",
	)
	manifest, _, err := seccompc.ParseCallsiteManifest(manifestRaw)
	if err != nil {
		t.Fatal(err)
	}
	elfRaw := readControlSealStaticFixtureV8(t,
		"..", "..", "scriptstest", "release_v10", "testdata",
		"control_seal_v3_runtime", "control-seal-callsites.elf",
	)

	policyByVariant := make(map[uint8]*seccompc.ResolvedPolicy, 8)
	policyRaw := make([][]byte, 3)
	for index, role := range manifest.Roles {
		policy, err := seccompc.ResolveManifestRoleBytes(template, bundle, role, elfRaw)
		if err != nil {
			t.Fatal(err)
		}
		policyByVariant[role.Variant] = policy
		policyRaw[index], err = seccompc.MarshalCanonical(policy)
		if err != nil {
			t.Fatal(err)
		}
	}
	for variant := uint8(0); variant <= 4; variant++ {
		policy, _, err := seccompc.BuildSyntheticResolvedPolicy(template, bundle, variant)
		if err != nil {
			t.Fatal(err)
		}
		policyByVariant[variant] = policy
	}

	finalRoots := make(map[string][32]byte, seccompc.ProgramCount)
	for _, artifact := range bundle.Programs {
		values, err := seccompc.ResolutionFromPolicy(template, policyByVariant[artifact.Variant])
		if err != nil {
			t.Fatal(err)
		}
		_, root, err := seccompc.MaterializeProgram(artifact.Object, values)
		if err != nil {
			t.Fatal(err)
		}
		finalRoots[artifact.Name] = root
	}
	objectBundle, err := seccompc.MarshalProgramObjectBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	compilerReceipt := buildStaticCompilerReceiptV8(t, bundle, manifestRaw, policyRaw, finalRoots)
	finalReceipt := buildStaticFinalReceiptV8(
		t,
		bundle,
		manifest,
		manifestRaw,
		policyRaw,
		finalRoots,
		compilerReceipt,
	)
	return RuntimeInputBytesV8{
		CandidateELF:        append([]byte(nil), elfRaw...),
		WorkerELF:           append([]byte(nil), elfRaw...),
		ControllerELF:       append([]byte(nil), elfRaw...),
		PolicyTemplate:      templateRaw,
		CallsiteManifest:    manifestRaw,
		CompilerReceipt:     compilerReceipt,
		SeccompObjectBundle: objectBundle,
		CandidatePolicy:     policyRaw[0],
		WorkerPolicy:        policyRaw[1],
		ControllerPolicy:    policyRaw[2],
		SeccompFinal:        finalReceipt,
		RTMManifest:         []byte(`{"schema":"rtm-fixture"}`),
		RTMLinkEvidence:     []byte(`{"schema":"rtm-link-fixture"}`),
		CurrentExecutable:   []byte("current-executable-fixture"),
	}
}

func buildStaticCompilerReceiptV8(
	t *testing.T,
	bundle *seccompc.Bundle,
	manifestRaw []byte,
	policyRaw [][]byte,
	finalRoots map[string][32]byte,
) []byte {
	t.Helper()
	compilerExecutable := staticDigestV8("compiler-executable")
	oracleExecutable := staticDigestV8("oracle-executable")
	programs := make([]map[string]any, len(bundle.Programs))
	for index, artifact := range bundle.Programs {
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			t.Fatal(err)
		}
		programs[index] = map[string]any{
			"name":                    artifact.Name,
			"variant":                 artifact.Variant,
			"kind":                    artifact.Kind,
			"profile":                 artifact.Profile,
			"terminal_count":          artifact.TerminalCount,
			"instruction_count":       object.Header.InstructionCount,
			"relocation_count":        object.Header.RelocationCount,
			"semantic_ir_sha256":      digestHexV8(artifact.SemanticIRSHA256),
			"relocation_table_sha256": digestHexV8(object.Header.RelocationTableSHA256),
			"object_sha256":           digestHexV8(artifact.ObjectSHA256),
			"final_program_sha256":    digestHexV8(finalRoots[artifact.Name]),
		}
	}
	resolvedRoots := make([]string, len(policyRaw))
	for index, raw := range policyRaw {
		resolvedRoots[index] = digestHexV8(sha256.Sum256(raw))
	}
	selected := []string{"C5_R2", "C6_W2", "C7_R2"}
	installed := make([]string, len(selected))
	for index, name := range selected {
		installed[index] = digestHexV8(finalRoots[name])
	}
	receipt := map[string]any{
		"schema":                     "tetra.seccomp.compiler-contract.v2",
		"abi":                        2,
		"decision":                   "ADR-SECCOMP-COMPILER-V2",
		"target":                     seccompc.Target,
		"git_head":                   strings.Repeat("1", 40),
		"git_tree_state":             "CLEAN",
		"git_status_sha256":          staticDigestTextV8("git-status"),
		"schema_sha256":              digestHexV8(bundle.SchemaSHA256),
		"policy_template_sha256":     digestHexV8(bundle.TemplateSHA256),
		"linux_uapi_sha256":          digestHexV8(bundle.LinuxUAPISHA256),
		"compiler_source_sha256":     staticDigestTextV8("compiler-source"),
		"compiler_executable_sha256": digestHexV8(compilerExecutable),
		"oracle_source_sha256":       staticDigestTextV8("oracle-source"),
		"oracle_executable_sha256":   digestHexV8(oracleExecutable),
		"compiler_projection_sha256": digestHexV8(bundle.ProjectionSHA256),
		"object_inventory_sha256": digestHexV8(
			staticProgramInventoryRootV8("tetra.seccomp.object-inventory.v2\x00", bundle, false),
		),
		"semantic_ir_inventory_sha256": digestHexV8(
			staticProgramInventoryRootV8(
				"tetra.seccomp.semantic-ir-inventory.v2\x00",
				bundle,
				true,
			),
		),
		"control_source_sha256": map[string]string{
			"C5": staticDigestTextV8("C5-source"),
			"C6": staticDigestTextV8("C6-source"),
			"C7": staticDigestTextV8("C7-source"),
		},
		"subset_proof_sha256":            staticDigestTextV8("subset-proof"),
		"role_disjointness_proof_sha256": staticDigestTextV8("role-proof"),
		"program_count":                  seccompc.ProgramCount,
		"programs":                       programs,
		"selected_programs":              selected,
		"evidence_mode":                  "REAL_PINNED_KERNEL",
		"residual_nonclaims":             []string{"NO_PRODUCT_IMAGE_CLAIM"},
		"status":                         "PASS",
		"resolved_policy_sha256":         resolvedRoots,
		"program_bundle_sha256": digestHexV8(
			buildFixtureProgramBundleRootV8(
				t,
				bundle,
				finalRoots,
				compilerExecutable,
				oracleExecutable,
			),
		),
		"independent_oracle_sha256":             staticDigestTextV8("independent-oracle"),
		"structural_proof_sha256":               staticDigestTextV8("structural-proof"),
		"semantic_proof_sha256":                 staticDigestTextV8("semantic-proof"),
		"slot_tail_proof_sha256":                staticDigestTextV8("slot-tail-proof"),
		"exhaustive_projected_proof_sha256":     staticDigestTextV8("exhaustive-proof"),
		"differential_proof_sha256":             staticDigestTextV8("differential-proof"),
		"mutation_proof_sha256":                 staticDigestTextV8("mutation-proof"),
		"mutation_count":                        1,
		"exhaustive_projected_rows_per_program": 65_536,
		"differential_records_per_program":      1_048_576,
		"callsite_manifest_sha256":              digestHexV8(sha256.Sum256(manifestRaw)),
		"final_elf_set_sha256":                  staticFinalELFSetV8(t),
		"installed_program_sha256":              installed,
		"kernel_receipt_sha256":                 staticDigestTextV8("kernel-receipt"),
		"negative_campaign_sha256":              staticDigestTextV8("negative-campaign"),
		"kernel_installation_count":             seccompc.ProgramCount,
	}
	raw, err := seccompc.MarshalCanonical(receipt)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func buildStaticFinalReceiptV8(
	t *testing.T,
	bundle *seccompc.Bundle,
	manifest *seccompc.CallsiteManifest,
	manifestRaw []byte,
	policyRaw [][]byte,
	finalRoots map[string][32]byte,
	compilerReceipt []byte,
) []byte {
	t.Helper()
	selected := []string{"C5_R2", "C6_W2", "C7_R2"}
	installed := make([]string, len(selected))
	for index, name := range selected {
		installed[index] = digestHexV8(finalRoots[name])
	}
	receipt := map[string]any{
		"schema":                            "tetra.control-seal.seccomp-final.v1",
		"abi":                               1,
		"compiler_projection_sha256":        digestHexV8(bundle.ProjectionSHA256),
		"compiler_receipt_sha256":           digestHexV8(sha256.Sum256(compilerReceipt)),
		"policy_template_sha256":            digestHexV8(bundle.TemplateSHA256),
		"callsite_manifest_sha256":          digestHexV8(sha256.Sum256(manifestRaw)),
		"final_elf_set_sha256":              manifest.Roles[0].ELFOwner.ELFSetSHA256,
		"candidate_resolved_policy_sha256":  digestHexV8(sha256.Sum256(policyRaw[0])),
		"worker_resolved_policy_sha256":     digestHexV8(sha256.Sum256(policyRaw[1])),
		"controller_resolved_policy_sha256": digestHexV8(sha256.Sum256(policyRaw[2])),
		"selected_programs":                 selected,
		"installed_program_sha256":          installed,
		"independent_oracle_sha256":         staticDigestTextV8("independent-oracle"),
		"kernel_receipt_sha256":             staticDigestTextV8("kernel-receipt"),
		"negative_campaign_sha256":          staticDigestTextV8("negative-campaign"),
		"status":                            "PASS",
	}
	raw, err := seccompc.MarshalCanonical(receipt)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func staticProgramInventoryRootV8(domain string, bundle *seccompc.Bundle, semantic bool) [32]byte {
	digest := sha256.New()
	digest.Write([]byte(domain))
	for _, artifact := range bundle.Programs {
		digest.Write([]byte(artifact.Name))
		digest.Write([]byte{0})
		if semantic {
			digest.Write(artifact.SemanticIRSHA256[:])
		} else {
			digest.Write(artifact.ObjectSHA256[:])
		}
	}
	return sumStaticDigestV8(digest)
}

func buildFixtureProgramBundleRootV8(
	t *testing.T,
	bundle *seccompc.Bundle,
	finalRoots map[string][32]byte,
	compilerExecutable [32]byte,
	oracleExecutable [32]byte,
) [32]byte {
	t.Helper()
	digest := sha256.New()
	digest.Write([]byte("tetra.seccomp.program-bundle.v2\x00"))
	digest.Write(bundle.SchemaSHA256[:])
	digest.Write(bundle.TemplateSHA256[:])
	digest.Write(compilerExecutable[:])
	digest.Write(oracleExecutable[:])
	digest.Write(bundle.LinuxUAPISHA256[:])
	writeStaticU32V8(digest, uint32(seccompc.ProgramCount))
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
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			t.Fatal(err)
		}
		digest.Write(
			[]byte{
				kinds[artifact.Kind],
				artifact.Variant,
				profiles[artifact.Profile],
				artifact.TerminalCount,
			},
		)
		writeStaticU32V8(digest, object.Header.InstructionCount)
		digest.Write(artifact.SemanticIRSHA256[:])
		digest.Write(object.Header.RelocationTableSHA256[:])
		root := finalRoots[artifact.Name]
		digest.Write(root[:])
	}
	return sumStaticDigestV8(digest)
}

func staticFinalELFSetV8(t *testing.T) string {
	t.Helper()
	elfRaw := readControlSealStaticFixtureV8(t,
		"..", "..", "scriptstest", "release_v10", "testdata",
		"control_seal_v3_runtime", "control-seal-callsites.elf",
	)
	elfSHA := sha256.Sum256(elfRaw)
	digest, err := ControlSealFinalELFSetSHA256V2(elfSHA, elfSHA, elfSHA)
	if err != nil {
		t.Fatal(err)
	}
	return digestHexV8(digest)
}

func mutateStaticJSONV8(t *testing.T, raw []byte, mutate func(map[string]any)) []byte {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	mutate(root)
	result, err := seccompc.MarshalCanonical(root)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func readControlSealStaticFixtureV8(t *testing.T, parts ...string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func staticDigestV8(label string) [32]byte {
	return sha256.Sum256([]byte("control-seal-static-fixture-v8:" + label))
}

func staticDigestTextV8(label string) string {
	return digestHexV8(staticDigestV8(label))
}

func digestHexV8(value [32]byte) string {
	return hex.EncodeToString(value[:])
}

func writeStaticU32V8(digest hash.Hash, value uint32) {
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], value)
	digest.Write(raw[:])
}

func sumStaticDigestV8(digest hash.Hash) [32]byte {
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result
}
