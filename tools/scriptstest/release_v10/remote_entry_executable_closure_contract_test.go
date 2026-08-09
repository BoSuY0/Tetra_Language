package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

const (
	remoteClosureProduct  = "docs/architecture/remote_entry_executable_closure_v1.md"
	remoteClosureDecision = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/" +
		"decisions/P74-remote-entry-executable-closure-v1.md"
	remoteCausalDecision = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/" +
		"decisions/P828-p31-v5-g8-causal-authority.md"
	remoteClosureSchema = "docs/contracts/actors/" +
		"remote-entry-executable-closure.v1.schema.json"
	remoteOpcodeContract    = "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json"
	remoteValidatorPrograms = "docs/contracts/actors/" +
		"remote-semantic-ir-validator-programs.v1.json"
	remoteValidatorProgramSchema = "docs/contracts/actors/" +
		"remote-semantic-ir-validator-programs.v1.schema.json"
	remoteSemanticGoldens = "docs/contracts/actors/" +
		"remote-semantic-ir-goldens.v1.json"
	remoteCausalContract = "docs/contracts/actors/" +
		"remote-semantic-ir-causal-sources.v5.json"
	remoteSchemaEngineContract = "docs/contracts/actors/" +
		"remote-semantic-ir-schema-engine.v1.json"
	remoteRegistryContract = "docs/contracts/actors/" +
		"generated-remote-actor-entry-registry.v1.json"
	remoteBindingContract = "docs/contracts/actors/" +
		"remote-entry-implementation-binding.v1.schema.json"
	remoteFormalValidator = "scripts/release/v1_0/" +
		"validate-remote-semantic-contracts.py"
	remoteSchemaEngine = "scripts/release/v1_0/" +
		"p74_exact_draft202012_v1.py"
	remoteContractGenerator = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/" +
		"render_remote_semantic_contracts.py"
	remoteValidatorWrapper = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/" +
		"verify_remote_semantic_contracts.py"
	remoteP161Decision = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/" +
		"decisions/P161-p74-current-authority-verifier-v3.md"
)

func TestRemoteClosureIndependentFormalValidator(t *testing.T) {
	root := repoRoot(t)
	command := exec.Command(
		"python3",
		filepath.Join(root, filepath.FromSlash(remoteFormalValidator)),
		"--root",
		root,
		"--self-test",
		"--json",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("independent formal validator rejected current bytes: %v\n%s", err, output)
	}
	var report struct {
		Status                  string `json:"status"`
		RulePrograms            int    `json:"rule_programs"`
		FrontendPrograms        int    `json:"frontend_programs"`
		NegativeMutations       int    `json:"negative_mutations"`
		CausalBaseFileCount     int    `json:"causal_base_file_count"`
		CausalOptionalJoinCount int    `json:"causal_optional_join_file_count"`
		CausalCapturedFileCount int    `json:"causal_captured_file_count"`
	}
	if err := json.Unmarshal(output, &report); err != nil {
		t.Fatalf("independent validator emitted invalid JSON: %v\n%s", err, output)
	}
	var fields map[string]any
	if err := json.Unmarshal(output, &fields); err != nil {
		t.Fatalf("independent validator field map is invalid: %v", err)
	}
	if _, ambiguous := fields["causal_file_count"]; ambiguous {
		t.Fatal("independent validator retained ambiguous causal_file_count")
	}
	if report.Status != "STRUCTURAL_BASELINE_NONPROMOTABLE" ||
		report.RulePrograms != 145 || report.FrontendPrograms != 68 ||
		report.NegativeMutations < 76 || report.CausalBaseFileCount != 49 ||
		report.CausalOptionalJoinCount != 0 ||
		report.CausalCapturedFileCount != 49 {
		t.Fatalf("independent validator report is incomplete: %#v", report)
	}
}

func TestRemoteClosureOpcodeContractIsMachineComplete(t *testing.T) {
	doc := readRemoteJSON(t, remoteOpcodeContract)
	if err := validateRemoteOpcodeContract(doc); err != nil {
		t.Fatalf("complete opcode validator rejected current contract: %v", err)
	}
	layouts := objectAt(t, doc, "immediate_layouts")
	if len(layouts) != 20 {
		t.Fatalf("immediate layout count = %d, want 20", len(layouts))
	}
	for name, raw := range layouts {
		layout, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("immediate %s is descriptive %T, want structured object", name, raw)
		}
		for _, key := range []string{"id", "encoding", "fields", "constraints"} {
			if _, ok := layout[key]; !ok {
				t.Errorf("immediate %s omits %s", name, key)
			}
		}
	}
	integer := objectAt(t, layouts, "INTEGER")
	for _, raw := range arrayAt(t, integer, "fields") {
		field := raw.(map[string]any)
		if field["name"] == "sign" || field["name"] == "signedness" {
			t.Fatal("INTEGER retains an independent sign byte")
		}
	}

	resultRules := objectAt(t, doc, "result_rules")
	operandRules := objectAt(t, doc, "operand_rules")
	childRules := objectAt(t, doc, "child_rules")
	immediatesByID := make(map[int]string, len(layouts))
	for name, raw := range layouts {
		layout := raw.(map[string]any)
		id := integerAt(t, layout, "id")
		if previous := immediatesByID[id]; previous != "" {
			t.Fatalf("immediate id %d is shared by %s and %s", id, previous, name)
		}
		immediatesByID[id] = name
	}
	opcodes := arrayAt(t, doc, "opcodes")
	if len(opcodes) != 64 {
		t.Fatalf("opcode count = %d, want 64", len(opcodes))
	}
	seenCodes := make(map[int]bool, 64)
	for index, raw := range opcodes {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("opcode row %d is %T", index, raw)
		}
		code := integerAt(t, row, "code")
		if code != index+1 || seenCodes[code] {
			t.Fatalf("opcode row %d has noncanonical code %d", index, code)
		}
		seenCodes[code] = true
		for _, key := range []string{
			"immediate_id",
			"min_children",
			"max_children",
			"child_rule",
			"result_rule",
			"operand_rule",
		} {
			if _, ok := row[key]; !ok {
				t.Errorf("opcode %d omits %s", code, key)
			}
		}
		if name, ok := row["result_rule"].(string); !ok || resultRules[name] == nil {
			t.Errorf("opcode %d has unbound result rule %v", code, row["result_rule"])
		}
		if name, ok := row["operand_rule"].(string); !ok || operandRules[name] == nil {
			t.Errorf("opcode %d has unbound operand rule %v", code, row["operand_rule"])
		}
		if name, ok := row["child_rule"].(string); !ok || childRules[name] == nil {
			t.Errorf("opcode %d has unbound child rule %v", code, row["child_rule"])
		}
		if name := immediatesByID[integerAt(t, row, "immediate_id")]; name == "" {
			t.Errorf("opcode %d has unbound immediate id", code)
		}
		min := integerAt(t, row, "min_children")
		max := integerAt(t, row, "max_children")
		if min < 0 || max < min || max > 65535 {
			t.Errorf("opcode %d child bounds = %d..%d", code, min, max)
		}
	}

	vectors := arrayAt(t, doc, "immediate_golden_vectors")
	if len(vectors) != 64 {
		t.Fatalf("golden vector count = %d, want 64", len(vectors))
	}
	for index, raw := range vectors {
		row := raw.(map[string]any)
		if integerAt(t, row, "code") != index+1 {
			t.Fatalf("golden vector %d is out of order", index)
		}
		opcode := opcodes[index].(map[string]any)
		if row["immediate_id"] != opcode["immediate_id"] ||
			row["result_rule"] != opcode["result_rule"] {
			t.Fatalf("golden vector %d does not bind its opcode", index+1)
		}
		children := integerAt(t, row, "child_count")
		if children < integerAt(t, opcode, "min_children") ||
			children > integerAt(t, opcode, "max_children") {
			t.Fatalf("golden vector %d violates child bounds", index+1)
		}
		encoded, err := hex.DecodeString(row["immediate_hex"].(string))
		if err != nil {
			t.Fatalf("golden vector %d immediate: %v", index+1, err)
		}
		if len(encoded) > 262144 {
			t.Fatalf("golden vector %d immediate is unbounded", index+1)
		}
		layoutName := immediatesByID[integerAt(t, row, "immediate_id")]
		layout := layouts[layoutName].(map[string]any)
		if err := parseRemoteImmediate(layout, encoded); err != nil {
			t.Fatalf("golden vector %d does not parse: %v", index+1, err)
		}
		if err := parseRemoteImmediate(layout, append(encoded, 0)); err == nil {
			t.Fatalf("golden vector %d accepts a trailing byte", index+1)
		}
		if len(encoded) > 0 {
			if err := parseRemoteImmediate(layout, encoded[:len(encoded)-1]); err == nil {
				t.Fatalf("golden vector %d accepts truncation", index+1)
			}
		}
	}
}

func TestRemoteClosureCompleteOpcodeValidatorRejectsEveryFieldMutation(t *testing.T) {
	doc := readRemoteJSON(t, remoteOpcodeContract)
	mutations := map[string]func(map[string]any){
		"code":           func(row map[string]any) { row["code"] = json.Number("4") },
		"name":           func(row map[string]any) { row["name"] = "BLOCK" },
		"immediate":      func(row map[string]any) { row["immediate"] = "NONE" },
		"immediate-id":   func(row map[string]any) { row["immediate_id"] = json.Number("19") },
		"min-children":   func(row map[string]any) { row["min_children"] = json.Number("-1") },
		"max-children":   func(row map[string]any) { row["max_children"] = json.Number("65536") },
		"child-rule":     func(row map[string]any) { row["child_rule"] = "P108_UNKNOWN_CHILD" },
		"result-rule":    func(row map[string]any) { row["result_rule"] = "P108_UNKNOWN_RESULT" },
		"operand-rule":   func(row map[string]any) { row["operand_rule"] = "P108_UNKNOWN_OPERAND" },
		"effect-floor":   func(row map[string]any) { row["effect_floor"] = json.Number("4294967296") },
		"effect-rule":    func(row map[string]any) { row["effect_rule"] = "P108_UNKNOWN_EFFECT" },
		"ownership":      func(row map[string]any) { row["ownership"] = []any{"P108_UNKNOWN"} },
		"ownership-rule": func(row map[string]any) { row["ownership_rule"] = "P108_UNKNOWN_OWNERSHIP" },
		"remote":         func(row map[string]any) { row["remote"] = "P108_UNKNOWN_REMOTE" },
		"surplus":        func(row map[string]any) { row["p108_unconsumed"] = true },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := cloneRemoteValue(doc).(map[string]any)
			row := candidate["opcodes"].([]any)[2].(map[string]any)
			mutate(row)
			err := validateRemoteOpcodeContract(candidate)
			if err == nil {
				t.Fatal("complete opcode field mutation was accepted")
			}
			if _, ok := err.(*remoteOpcodeContractError); !ok {
				t.Fatalf("opcode mutation raised untyped error %T: %v", err, err)
			}
		})
	}
	for _, field := range remoteOpcodeFieldNames {
		field := field
		t.Run("missing-"+field, func(t *testing.T) {
			candidate := cloneRemoteValue(doc).(map[string]any)
			delete(candidate["opcodes"].([]any)[2].(map[string]any), field)
			if err := validateRemoteOpcodeContract(candidate); err == nil {
				t.Fatal("missing opcode field was accepted")
			}
		})
	}
	for _, field := range remoteOpcodeFieldNames {
		field := field
		t.Run("wrong-json-type-"+field, func(t *testing.T) {
			candidate := cloneRemoteValue(doc).(map[string]any)
			row := candidate["opcodes"].([]any)[2].(map[string]any)
			row[field] = map[string]any{"p160": true}
			if field == "ownership" {
				row[field] = []any{map[string]any{"p160": true}}
			}
			err := validateRemoteOpcodeContract(candidate)
			if err == nil {
				t.Fatal("wrong opcode JSON type was accepted")
			}
			if _, ok := err.(*remoteOpcodeContractError); !ok {
				t.Fatalf("wrong opcode type raised untyped error %T: %v", err, err)
			}
		})
	}

	registryOf := func(candidate map[string]any) map[string]any {
		return candidate["validator_rule_registry"].(map[string]any)
	}
	categoriesOf := func(candidate map[string]any) map[string]any {
		return registryOf(candidate)["categories"].(map[string]any)
	}
	childRowOf := func(candidate map[string]any) map[string]any {
		return categoriesOf(candidate)["child_rule"].([]any)[0].(map[string]any)
	}
	registryMutations := map[string]func(map[string]any){
		"effect-bit-u40": func(candidate map[string]any) {
			candidate["effect_bits"].(map[string]any)["P160_HUGE"] = json.Number("1099511627776")
		},
		"effect-bit-missing": func(candidate map[string]any) {
			delete(candidate["effect_bits"].(map[string]any), "actors")
		},
		"effect-bit-wrong-type": func(candidate map[string]any) {
			candidate["effect_bits"].(map[string]any)["actors"] = "1"
		},
		"category-extra": func(candidate map[string]any) {
			categoriesOf(candidate)["p160_extra"] = []any{}
		},
		"category-missing": func(candidate map[string]any) {
			delete(categoriesOf(candidate), "immediate_constraint")
		},
		"category-wrong-type": func(candidate map[string]any) {
			categoriesOf(candidate)["child_rule"] = map[string]any{}
		},
		"rule-row-extra": func(candidate map[string]any) {
			childRowOf(candidate)["p160_extra"] = true
		},
		"rule-row-missing": func(candidate map[string]any) {
			delete(childRowOf(candidate), "algorithm")
		},
		"rule-row-wrong-type": func(candidate map[string]any) {
			childRowOf(candidate)["ordered_inputs"] = []any{map[string]any{}}
		},
		"registry-extra": func(candidate map[string]any) {
			registryOf(candidate)["p160_extra"] = true
		},
		"dispatch-mutation": func(candidate map[string]any) {
			dispatch := registryOf(candidate)["dispatch"].(map[string]any)
			dispatch["default_accept_case"] = "ALLOW"
		},
	}
	for name, mutate := range registryMutations {
		t.Run(name, func(t *testing.T) {
			candidate := cloneRemoteValue(doc).(map[string]any)
			mutate(candidate)
			err := validateRemoteOpcodeContract(candidate)
			if err == nil {
				t.Fatal("open or malformed rule registry was accepted")
			}
			if _, ok := err.(*remoteOpcodeContractError); !ok {
				t.Fatalf("registry mutation raised untyped error %T: %v", err, err)
			}
		})
	}
}

func TestRemoteClosureCausalSetAndSchemaEngineArePinned(t *testing.T) {
	causal := readRemoteJSON(t, remoteCausalContract)
	if !remoteHasExactKeys(causal, []string{
		"capture", "decision_id", "digest_domain", "limits", "optional_join",
		"path_prefixes", "receipt_placement", "required_path_count",
		"required_paths", "result_count_abi", "result_scope", "schema",
		"schema_version",
	}) || causal["schema"] != "tetra.actor.remote-semantic-ir-causal-sources.v5" ||
		integerAt(t, causal, "schema_version") != 5 ||
		causal["decision_id"] != "P828-P31-V5-G8-CAUSAL-AUTHORITY" ||
		causal["digest_domain"] != `tetra.p74.structural-causal-set.v6\u0000` ||
		integerAt(t, causal, "required_path_count") != 49 ||
		causal["result_scope"] != "STRUCTURAL_BASELINE_NONPROMOTABLE" {
		t.Fatalf("causal contract identity drifted: %#v", causal)
	}
	paths := remoteCausalPaths(t, causal)
	if len(paths) != 49 || len(paths) > 64 || !sort.StringsAreSorted(paths) {
		t.Fatalf("causal path set is not sorted and bounded: %d", len(paths))
	}
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		if seen[path] {
			t.Fatalf("duplicate causal path %s", path)
		}
		seen[path] = true
	}
	for _, required := range []string{
		remoteClosureProduct,
		remoteClosureDecision,
		remoteCausalDecision,
		remoteOpcodeContract,
		remoteValidatorPrograms,
		remoteValidatorProgramSchema,
		remoteSemanticGoldens,
		remoteCausalContract,
		remoteSchemaEngineContract,
		remoteSchemaEngine,
		remoteFormalValidator,
		remoteContractGenerator,
		remoteValidatorWrapper,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/" +
			"P117-planning-authority-boundary-v1.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/" +
			"P161-p74-current-authority-verifier-v3.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/" +
			"P828-p31-v5-g8-causal-authority.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/" +
			"P156-open-contradiction-closure.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/" +
			"P108-p74-postrepair-independent.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/" +
			"P160-p157-authority-verifier-independent.md",
		"docs/architecture/actor_task_program_registry_v1.md",
		"docs/architecture/actor_distribution_v1.md",
		"docs/architecture/native_toolchain_capsule_v3.md",
		"compiler/internal/frontend/frontend_core.go",
		"compiler/internal/semantics/model/function_contract.go",
		"compiler/internal/releasecontract/types.go",
		"compiler/internal/releasecontract/descriptor.go",
	} {
		if !seen[required] {
			t.Errorf("causal contract omits %s", required)
		}
	}
	optional := objectAt(t, causal, "optional_join")
	wantP31Sources := []string{
		"docs/architecture/actor_distribution_v1.md",
		"docs/architecture/actor_language_api_v1.md",
		"docs/architecture/actor_relations_supervision_v1.md",
		"docs/architecture/actor_runtime_integrated_v1.md",
		"docs/architecture/actor_runtime_v1.md",
		"docs/architecture/actor_structured_scope_v1.md",
		"docs/architecture/actor_task_composite_layout_v1.md",
		"docs/architecture/actor_task_entry_abi_v1.md",
		"docs/architecture/actor_task_program_dispatch_v1.md",
		"docs/architecture/actor_task_program_registry_v1.md",
		"docs/architecture/actor_wire_v1.md",
		"docs/architecture/execution_kernel_memrt_binding_v1.md",
		"docs/architecture/execution_kernel_v1.md",
		"docs/architecture/linux_x64_control_flow_security_profile_v1.md",
		"docs/architecture/native_toolchain_capsule_v3.md",
		"docs/architecture/remote_entry_executable_closure_v1.md",
		"docs/architecture/security_supply_chain_v1.md",
		"docs/architecture/supervisor_factory_registry_v1.md",
		"docs/architecture/trust_bootstrap_v1.md",
	}
	if !remoteExactStringArray(optional["ordered_source_paths"], wantP31Sources) {
		t.Fatal("P31 persisted source authority drifted")
	}
	sourceSetPreimage := []byte("tetra.p31.source-set.v3\x00")
	for _, source := range wantP31Sources {
		sourceSetPreimage = append(sourceSetPreimage, source...)
		sourceSetPreimage = append(sourceSetPreimage, 0)
	}
	sourceSetDigest := sha256.Sum256(sourceSetPreimage)
	sourceSet := objectAt(t, optional, "source_set_digest")
	if sourceSet["domain"] != `tetra.p31.source-set.v3\u0000` ||
		sourceSet["encoding"] != "DOMAIN_THEN_REPEATED_UTF8_PATH_NUL" ||
		sourceSet["sha256"] != hex.EncodeToString(sourceSetDigest[:]) {
		t.Fatalf("P31 source-set digest does not reproduce: %#v", sourceSet)
	}
	for _, source := range wantP31Sources {
		if !seen[source] {
			t.Fatalf("P31 source %s is outside the causal base", source)
		}
	}
	sharedAPI := objectAt(t, optional, "shared_api")
	if !remoteHasExactKeys(sharedAPI, []string{
		"abi", "authority_reject", "duplicate_parser_or_source_tuple",
		"exports", "lease_close", "module_path", "repository_identity_lease",
		"single_owner",
	}) || sharedAPI["abi"] != "tetra.p31.shared-authority-api.v1" ||
		sharedAPI["module_path"] != remoteFormalValidator ||
		sharedAPI["single_owner"] != "P74_VALIDATOR_MODULE" ||
		sharedAPI["duplicate_parser_or_source_tuple"] != "FORBIDDEN" ||
		sharedAPI["repository_identity_lease"] !=
			"RETAINED_EXECUTABLE_HEAD_CONFIG_REF_OBJECT_METADATA_V1" ||
		sharedAPI["lease_close"] != "CALLER_AFTER_FINAL_AUTHORITY_REPLAY" ||
		sharedAPI["authority_reject"] != "P31AuthorityReject" ||
		!remoteExactStringArray(sharedAPI["exports"], []string{
			"load_p31_v3_source_authority",
			"resolve_repository_identity_from_anchor",
			"parse_p31_v3_markdown",
			"verify_p31_v3_from_capture",
		}) {
		t.Fatalf("P31 shared API drifted: %#v", sharedAPI)
	}
	reviewAuthority := objectAt(t, optional, "review_authority")
	if reviewAuthority["marker"] != "TETRA_P31_REVIEW_V1" ||
		reviewAuthority["schema"] != "tetra.p31.independent-review.v1" ||
		reviewAuthority["role"] != "FINAL_INDEPENDENT_P31_REVIEWER" ||
		integerAt(t, reviewAuthority, "required_review_count") != 2 ||
		reviewAuthority["artifact_suffix"] != ".md" ||
		reviewAuthority["reviewer_identity"] !=
			"TWO_DISTINCT_DECLARED_NON_ROOT_NON_AUTHOR_AGENT_IDS" ||
		reviewAuthority["authorship_evidence_kind"] !=
			"COORDINATOR_OBSERVED_AGENT_MEMO" ||
		reviewAuthority["trust_boundary"] !=
			"STRUCTURAL_DECLARATION_P170_MUST_ATTEST_OBSERVED_ASSIGNMENT_AND_RESULT" ||
		reviewAuthority["verdict"] != "ACCEPT_WITH_ZERO_P0_P1" ||
		reviewAuthority["manifest_domain"] !=
			`tetra.p31.review-manifest.v1\u0000` ||
		integerAt(t, reviewAuthority, "manifest_nul_byte") != 0 ||
		reviewAuthority["manifest_encoding"] !=
			"D_PATH_N_SHA256_AGENT_N_ROLE_N_KIND_N_"+
				"SUBJECT_SHA256_P0_N_P1_N" {
		t.Fatalf("P31 review authority drifted: %#v", reviewAuthority)
	}
	outerAuthority := objectAt(t, optional, "outer_authority")
	if !remoteExactStringMap(objectAt(t, outerAuthority, "receipt_path"),
		map[string]string{
			"prefix_id": "RESULTS", "leaf": "P169-p74-current-authority-receipt.json",
		}) || !remoteExactStringMap(
		objectAt(t, outerAuthority, "acceptance_review_path"),
		map[string]string{
			"prefix_id": "REVIEWS", "leaf": "P170-p74-current-authority-acceptance.md",
		}) || outerAuthority["placement"] != "OUTSIDE_CAUSAL_SET_AFTER_P31_INSTALL" ||
		outerAuthority["production_owner"] != "P169_THEN_P170" ||
		outerAuthority["p31_owns_or_aggregates_receipt"] != false {
		t.Fatalf("P31 outer authority drifted: %#v", outerAuthority)
	}
	attestationSchema := objectAt(t, optional, "attestation_schema")
	attestationSchemaRaw, err := json.Marshal(attestationSchema)
	if err != nil {
		t.Fatalf("P31 attestation schema canonicalization failed: %v", err)
	}
	attestationSchemaDigest := sha256.Sum256(attestationSchemaRaw)
	if attestationSchema["$schema"] !=
		"https://json-schema.org/draft/2020-12/schema" ||
		attestationSchema["$id"] !=
			"urn:tetra:p31:actor-kernel-semantic-handoff:v3" ||
		attestationSchema["additionalProperties"] != false ||
		len(arrayAt(t, attestationSchema, "required")) != 17 ||
		optional["attestation_schema_sha256"] !=
			hex.EncodeToString(attestationSchemaDigest[:]) ||
		optional["attestation_schema_sha256"] !=
			"61e8d1bba1d71f4521dc8a030ba38f73301d529e6f1880f502d9501cfbb59312" {
		t.Fatalf("P31 attestation schema is not closed: %#v", attestationSchema)
	}
	attestationProperties := objectAt(t, attestationSchema, "properties")
	inputCaptureSchema := objectAt(t, attestationProperties, "input_capture")
	inputCaptureProperties := objectAt(t, inputCaptureSchema, "properties")
	if objectAt(t, inputCaptureProperties, "domain")["const"] !=
		`tetra.p31.input-manifest.v1\u0000` ||
		integerAt(t, objectAt(t, inputCaptureProperties, "input_count"), "const") != 24 ||
		objectAt(t, inputCaptureProperties, "lease_profile")["const"] !=
			"RETAIN_FDS_REHASH_PATH_INODE_V1" ||
		objectAt(t, inputCaptureProperties, "post_install_replay_required")["const"] != true {
		t.Fatalf("P31 complete-input lease schema drifted: %#v", inputCaptureSchema)
	}
	head := objectAt(t, optional, "head_authentication")
	metadataLocality := objectAt(t, head, "metadata_locality")
	executableBinding := objectAt(t, head, "executable_binding")
	environment := objectAt(t, head, "environment")
	variables := map[string]string{
		"PATH": "/usr/bin:/bin", "HOME": "/nonexistent", "LANG": "C", "LC_ALL": "C",
		"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null",
		"GIT_NO_REPLACE_OBJECTS": "1", "GIT_NO_LAZY_FETCH": "1",
		"GIT_ALLOW_PROTOCOL": "", "GIT_PROTOCOL_FROM_USER": "0",
		"GIT_OPTIONAL_LOCKS": "0", "GIT_TERMINAL_PROMPT": "0",
		"GIT_ASKPASS": "/bin/false", "SSH_ASKPASS": "/bin/false",
	}
	commandConfig := map[string]string{
		"safe.directory": "*", "protocol.allow": "never", "credential.helper": "",
		"core.fsmonitor": "false", "maintenance.auto": "false", "gc.auto": "0",
	}
	processLifecycle := map[string]string{
		"session":           "NEW_SESSION_PROCESS_GROUP",
		"timeout_action":    "SIGKILL_PROCESS_GROUP_THEN_WAIT_LEADER",
		"oversize_action":   "SIGKILL_PROCESS_GROUP_THEN_WAIT_LEADER",
		"leader_reap":       "MANDATORY",
		"group_exit":        "MANDATORY_BEFORE_TYPED_REJECTION",
		"descendant_stdout": "OWNED_UNTIL_EOF_OR_PROCESS_GROUP_KILL",
	}
	if !remoteExactStringMap(metadataLocality, map[string]string{
		"layout":       "IN_ROOT_DOT_GIT_NOFOLLOW_CLOSED_V1",
		"commondir":    "FORBIDDEN",
		"alternates":   "FORBIDDEN_INCLUDING_HTTP_ALTERNATES",
		"config":       "BOUNDED_NOFOLLOW_CLOSED_INERT_PINNED_GIT_CONFIG_GRAMMAR",
		"head_and_ref": "REGULAR_NOFOLLOW_RETAINED_AND_REPLAYED",
		"object_store": "NOFOLLOW_LOCAL_LOOSE_OR_BOUNDED_LOCAL_PACK_METADATA",
	}) {
		t.Fatalf("P31 Git metadata locality drifted: %#v", metadataLocality)
	}
	if !remoteExactStringMap(executableBinding, map[string]string{
		"open":                        "O_RDONLY_O_CLOEXEC_O_NOFOLLOW_RETAINED_FD",
		"invocation":                  "PROC_SELF_FD_WITH_PASS_FDS",
		"evidence":                    "SHA256_SIZE_FILE_IDENTITY_EXACT_VERSION",
		"format":                      "ELF_ONLY",
		"dynamic_dependencies":        "OS_DYNAMIC_LOADER_AND_LIBRARIES_ENVIRONMENT_TRUST_BOUNDARY",
		"resolver_migration_contract": "docs/architecture/native_toolchain_capsule_v3.md",
		"provenance":                  "HOST_OS_DYNAMIC_TRUST_CURRENT_GENERATION",
	}) {
		t.Fatalf("P31 retained Git executable binding drifted: %#v", executableBinding)
	}
	capture := objectAt(t, causal, "capture")
	if capture["stability"] !=
		"TWO_SETS_EQUAL_FDS_LIVE_THROUGH_INSTALL_SAME_FD_REHASH_PATH_INODE_REPLAY" ||
		capture["install"] !=
			"NONBLOCKING_PARENT_LOCK_O_TMPFILE_LINKAT_EMPTY_PATH_"+
				"NOREPLACE_FSYNC_REPLAY_NO_PATH_DELETE" {
		t.Fatalf("P31 retained capture lifecycle drifted: %#v", capture)
	}
	if !remoteHasExactKeys(head, []string{
		"command_config", "environment", "executable", "executable_binding",
		"external_io",
		"metadata_anchor", "metadata_locality", "object_format",
		"process_lifecycle", "resolver", "revision", "root_binding",
		"stability", "stdout", "timeout_milliseconds",
	}) || !remoteHasExactKeys(environment, []string{"inheritance", "variables"}) ||
		optional["schema"] != "tetra.p31.actor-kernel-semantic-handoff.v3" ||
		integerAt(t, optional, "source_count") != 19 ||
		head["resolver"] != "SANITIZED_SYSTEM_GIT_OBJECT_IDENTITY_V2" ||
		head["executable"] != "/usr/bin/git" ||
		head["root_binding"] != "SAME_RETAINED_REPOSITORY_ROOT_DESCRIPTOR" ||
		head["metadata_anchor"] != "RETAINED_IN_ROOT_DOT_GIT_DIRECTORY_O_NOFOLLOW" ||
		head["revision"] != "HEAD^{commit}" ||
		head["object_format"] != "GIT_REV_PARSE_SHOW_OBJECT_FORMAT" ||
		environment["inheritance"] != "EMPTY" ||
		!remoteExactStringMap(environment["variables"], variables) ||
		!remoteExactStringMap(head["command_config"], commandConfig) ||
		!remoteExactStringMap(head["process_lifecycle"], processLifecycle) ||
		head["external_io"] != "LOCAL_OBJECTS_ONLY_NO_FETCH_HELPER_OR_NETWORK" ||
		integerAt(t, head, "timeout_milliseconds") != 5000 ||
		head["stdout"] != "EXACT_OBJECT_FORMAT_LF_ALGORITHM_SIZED_OID_LF" ||
		head["stability"] != "BEFORE_AND_AFTER_COMPLETE_CAUSAL_CAPTURE_EQUAL" {
		t.Fatalf("P31 same-HEAD resolver contract drifted: %#v", optional)
	}
	countABI := objectAt(t, causal, "result_count_abi")
	if countABI["base_field"] != "causal_base_file_count" ||
		integerAt(t, countABI, "base_value") != 49 ||
		countABI["optional_join_field"] != "causal_optional_join_file_count" ||
		integerAt(t, countABI, "optional_join_absent_value") != 0 ||
		integerAt(t, countABI, "optional_join_present_value") != 1 ||
		countABI["captured_field"] != "causal_captured_file_count" ||
		countABI["captured_relation"] != "BASE_PLUS_OPTIONAL_JOIN" {
		t.Fatalf("causal result-count ABI drifted: %#v", countABI)
	}
	receipt := objectAt(t, causal, "receipt_placement")
	decisionPath := objectAt(t, receipt, "decision_path")
	if !remoteHasExactKeys(receipt, []string{
		"aggregate_digest_owner", "decision_path", "forbidden_structured_fields",
		"profile_marker", "profile_schema",
	}) || !remoteExactStringMap(decisionPath, map[string]string{
		"prefix_id": "DECISIONS", "leaf": "P161-p74-current-authority-verifier-v3.md",
	}) || receipt["profile_marker"] != "TETRA_P74_RECEIPT_PLACEMENT_V1" ||
		receipt["profile_schema"] != "tetra.p74.receipt-placement.v1" ||
		receipt["aggregate_digest_owner"] != "OUTER_AUTHORITY_ONLY" ||
		!remoteExactStringArray(receipt["forbidden_structured_fields"], []string{
			"aggregate_digest_sha256", "aggregate_receipt_sha256",
			"causal_set_sha256", "self_digest_sha256", "whole_file_sha256",
		}) {
		t.Fatalf("causal receipt-placement ABI drifted: %#v", receipt)
	}
	engine := readRemoteJSON(t, remoteSchemaEngineContract)
	if engine["engine_id"] != "tetra.p74.exact-draft2020-12-engine.v1" ||
		engine["dialect"] != "https://json-schema.org/draft/2020-12/schema" ||
		engine["network"] != "FORBIDDEN" ||
		engine["external_reference_resolution"] != "FORBIDDEN" ||
		engine["implementation_path"] != remoteSchemaEngine ||
		engine["implementation_sha256"] != remoteFileSHA256(t, remoteSchemaEngine) {
		t.Fatalf("schema-engine implementation identity drifted: %#v", engine)
	}
	engineBytes, ok := remoteExactInteger(engine["implementation_bytes"])
	if !ok {
		t.Fatal("schema-engine byte count is not an integer")
	}
	info, err := os.Stat(filepath.Join(repoRoot(t), filepath.FromSlash(remoteSchemaEngine)))
	if err != nil || engineBytes != info.Size() {
		t.Fatalf("schema-engine byte count drifted: %d, %v", engineBytes, err)
	}
}

func TestRemoteClosureP31FramingAndJCSIndependentOracle(t *testing.T) {
	value := map[string]any{
		"count":   json.Number("19"),
		"enabled": true,
		"empty":   nil,
		"rows":    []any{"alpha", json.Number("-1")},
		"schema":  "tetra.p31.actor-kernel-semantic-handoff.v3",
	}
	payload, err := remoteP31CanonicalJCS(value)
	if err != nil {
		t.Fatalf("canonical P31 fixture: %v", err)
	}
	raw := append([]byte("<!-- BEGIN TETRA_P31_HANDOFF_V3 -->\n```json\n"), payload...)
	raw = append(raw, []byte("\n```\n<!-- END TETRA_P31_HANDOFF_V3 -->\n")...)
	parsed, err := remoteParseP31FramedJCS(raw)
	if err != nil {
		t.Fatalf("independent P31 oracle rejected canonical fixture: %v", err)
	}
	replayed, err := remoteP31CanonicalJCS(parsed)
	if err != nil || !bytes.Equal(replayed, payload) {
		t.Fatalf("independent P31 oracle replay drift: %v", err)
	}

	framed := func(candidate string) []byte {
		return []byte("<!-- BEGIN TETRA_P31_HANDOFF_V3 -->\n```json\n" +
			candidate + "\n```\n<!-- END TETRA_P31_HANDOFF_V3 -->\n")
	}
	mutations := map[string][]byte{
		"duplicate-key":       framed(`{"a":1,"a":1}`),
		"float":               framed(`{"a":1.0}`),
		"non-ascii":           framed("{\"a\":\"é\"}"),
		"noncanonical-key":    framed(`{"z":0,"a":1}`),
		"noncanonical-space":  framed(`{"a": 1}`),
		"noncanonical-escape": framed(`{"a":"\u0061"}`),
		"top-array":           framed(`[]`),
		"prose-prefix":        append([]byte("prose\n"), raw...),
		"duplicate-block":     append(append([]byte(nil), raw...), raw...),
		"crlf":                bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n")),
		"missing-final-lf":    append([]byte(nil), raw[:len(raw)-1]...),
		"extra-final-lf":      append(append([]byte(nil), raw...), '\n'),
	}
	for name, candidate := range mutations {
		t.Run(name, func(t *testing.T) {
			if _, err := remoteParseP31FramedJCS(candidate); err == nil {
				t.Fatal("independent P31 oracle accepted mutation")
			}
		})
	}
}

func TestRemoteClosureReceiptPlacementIsSemanticallyAcyclic(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(remoteP161Decision)))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if bytes.Contains(raw, []byte(hex.EncodeToString(digest[:]))) {
		t.Fatal("P161 decision embeds its current whole-file digest")
	}
	opener := []byte("<!-- BEGIN TETRA_P74_RECEIPT_PLACEMENT_V1 -->\n```json\n")
	closer := []byte("```\n<!-- END TETRA_P74_RECEIPT_PLACEMENT_V1 -->\n")
	if bytes.Count(raw, opener) != 1 || bytes.Count(raw, closer) != 1 {
		t.Fatal("P161 receipt-placement profile framing is not unique")
	}
	start := bytes.Index(raw, opener) + len(opener)
	end := bytes.Index(raw[start:], closer)
	if end < 0 {
		t.Fatal("P161 receipt-placement profile closer is absent")
	}
	profileRaw := raw[start : start+end]
	if err := rejectDuplicateJSONKeys(profileRaw); err != nil {
		t.Fatalf("P161 receipt-placement profile has duplicate keys: %v", err)
	}
	var profile map[string]any
	decoder := json.NewDecoder(bytes.NewReader(profileRaw))
	decoder.UseNumber()
	if err := decoder.Decode(&profile); err != nil {
		t.Fatalf("P161 receipt-placement profile is invalid JSON: %v", err)
	}
	if err := validateRemoteReceiptPlacementProfile(profile); err != nil {
		t.Fatalf("P161 receipt-placement profile drifted: %v", err)
	}
	for _, field := range remoteForbiddenReceiptFields {
		candidate := cloneRemoteValue(profile).(map[string]any)
		candidate[field] = strings.Repeat("a", 64)
		if err := validateRemoteReceiptPlacementProfile(candidate); err == nil {
			t.Fatalf("forbidden structured receipt field %s was accepted", field)
		}
	}
}

func TestRemoteClosureFormalProgramsAndFullGoldensAreClosed(t *testing.T) {
	opcodes := readRemoteJSON(t, remoteOpcodeContract)
	formal := readRemoteJSON(t, remoteValidatorPrograms)
	goldens := readRemoteJSON(t, remoteSemanticGoldens)

	formalRef := objectAt(t, opcodes, "formal_validator_programs")
	if formalRef["path"] != remoteValidatorPrograms ||
		formalRef["sha256"] != remoteFileSHA256(t, remoteValidatorPrograms) ||
		formalRef["schema_path"] != remoteValidatorProgramSchema ||
		formalRef["schema_sha256"] !=
			remoteFileSHA256(t, remoteValidatorProgramSchema) {
		t.Fatal("opcode contract does not bind the exact formal program bytes")
	}
	if objectAt(t, goldens, "source_contract")["sha256"] !=
		remoteFileSHA256(t, remoteOpcodeContract) {
		t.Fatal("goldens do not bind the exact opcode contract")
	}
	if objectAt(t, goldens, "formal_validator_programs")["sha256"] !=
		remoteFileSHA256(t, remoteValidatorPrograms) {
		t.Fatal("goldens do not bind the exact formal programs")
	}
	if objectAt(t, goldens, "formal_validator_program_schema")["sha256"] !=
		remoteFileSHA256(t, remoteValidatorProgramSchema) {
		t.Fatal("goldens do not bind the exact formal-program schema")
	}

	registry := objectAt(t, objectAt(t, opcodes, "validator_rule_registry"), "categories")
	programs := objectAt(t, formal, "programs")
	for category, rawRows := range registry {
		rows := rawRows.([]any)
		programCategory := objectAt(t, programs, category)
		seen := make(map[string]bool, len(rows))
		for index, raw := range rows {
			row := raw.(map[string]any)
			token := row["token"].(string)
			if integerAt(t, row, "algorithm_id") != index+1 {
				t.Fatalf("%s algorithm IDs are not dense at %s", category, token)
			}
			if seen[token] || programCategory[token] == nil {
				t.Fatalf("%s token %s is duplicate or has no program", category, token)
			}
			seen[token] = true
		}
		if len(programCategory) != len(seen) {
			t.Fatalf("%s has an unreferenced formal program", category)
		}
	}
	validateRemoteTypedVM(t, formal)
	validateRemoteFrontendProjection(t, opcodes, formal, goldens)

	opcodeRows := arrayAt(t, opcodes, "opcodes")
	island := opcodeRows[46].(map[string]any)
	if island["name"] != "ISLAND_SCOPE" || island["result_rule"] != "UNIT" ||
		island["ownership_rule"] != "EXACT_OWNED" {
		t.Fatalf("ISLAND_SCOPE statement semantics drifted: %#v", island)
	}

	trees := arrayAt(t, goldens, "semantic_hir_tree_golden_vectors")
	if len(trees) != 14 {
		t.Fatalf("full SemanticHIR tree vectors = %d, want 14", len(trees))
	}
	seenIslandI32 := false
	seenIslandU8 := false
	for _, raw := range trees {
		vector := raw.(map[string]any)
		encoded := decodeRemoteHexChunks(t, vector["encoded_hex_chunks"])
		reencoded := encodeRemoteGoldenTree(t, objectAt(t, vector, "tree"))
		if !bytes.Equal(encoded, reencoded) {
			t.Fatalf("tree %s does not re-encode byte-identically", vector["name"])
		}
		if len(encoded) != integerAt(t, vector, "encoded_bytes") ||
			remoteDigestHex(encoded) != vector["sha256"] {
			t.Fatalf("tree %s length or digest drifted", vector["name"])
		}
		seenIslandI32 = seenIslandI32 || vector["name"] == "island_scope_statement"
		seenIslandU8 = seenIslandU8 || vector["name"] == "island_scope_statement_u8_local"
	}
	if !seenIslandI32 || !seenIslandU8 {
		t.Fatal("full-tree corpus omits one of the exact i32/u8 ISLAND_SCOPE forms")
	}

	artifacts := arrayAt(t, goldens, "closure_artifact_golden_vectors")
	if len(artifacts) != 1 {
		t.Fatalf("complete artifact golden count = %d, want 1", len(artifacts))
	}
	artifactMeta := objectAt(t, artifacts[0].(map[string]any), "artifact")
	artifact := decodeRemoteHexChunks(t, artifactMeta["encoded_hex_chunks"])
	if len(artifact) != integerAt(t, artifactMeta, "total_bytes") ||
		remoteDigestHex(artifact) != artifactMeta["sha256"] {
		t.Fatal("complete artifact length or digest drifted")
	}
	if artifactMeta["opcode_contract_sha256_hex_chunks"] != nil &&
		hex.EncodeToString(decodeRemoteHexChunks(
			t, artifactMeta["opcode_contract_sha256_hex_chunks"])) !=
			remoteFileSHA256(t, remoteOpcodeContract) {
		t.Fatal("complete artifact does not bind current opcode bytes")
	}
	closure := readRemoteJSON(t, remoteClosureSchema)
	contract := objectAt(t, closure, "x-tetra-binary-contract")
	if err := parseRemoteClosureArtifact(contract, artifact); err != nil {
		t.Fatalf("complete artifact golden rejected: %v", err)
	}
}

func TestRemoteFrontendTemplateDigestRejectsPreviouslyUnboundFields(t *testing.T) {
	opcodes := readRemoteJSON(t, remoteOpcodeContract)
	formal := readRemoteJSON(t, remoteValidatorPrograms)
	goldens := readRemoteJSON(t, remoteSemanticGoldens)
	binaryContract := objectAt(t, formal, "template_binary_v1")
	wantEncoding := []string{
		"magic4",
		"version:u16",
		"program_id:u16",
		"program_sha256:digest32",
		"outcome:u8",
		"cleanup:u8",
		"ast_type:str16",
		"selector_case:str16",
		"node_count:u16",
		"nodes",
		"root_local_id:u16",
	}
	if !remoteStringSlicesEqual(
		stringArrayAt(t, binaryContract, "encoding_fields"),
		wantEncoding,
	) {
		t.Fatal("frontend template does not freeze the full-program digest field")
	}

	opcodeNames := make(map[string]int)
	for _, raw := range arrayAt(t, opcodes, "opcodes") {
		row := raw.(map[string]any)
		opcodeNames[row["name"].(string)] = integerAt(t, row, "code")
	}
	vector := arrayAt(t, goldens, "frontend_lowering_golden_vectors")[0].(map[string]any)
	decoded, err := parseRemoteFrontendTemplate(
		decodeRemoteHexChunks(t, vector["encoded_hex_chunks"]),
		opcodeNames,
	)
	if err != nil {
		t.Fatalf("frontend template digest fixture rejected: %v", err)
	}
	rawProgram := objectAt(t, formal, "frontend_programs")[vector["program_ref"].(string)]
	program := rawProgram.(map[string]any)
	matched, err := remoteFrontendProgramDigestMatches(decoded, program, binaryContract)
	if err != nil || !matched {
		t.Fatalf("frontend template does not bind its complete program: %v", err)
	}

	mutations := map[string]func(map[string]any){
		"evaluation": func(candidate map[string]any) {
			candidate["evaluation"] = "REVERSED_CHILD_ORDER"
		},
		"cleanup-algorithm": func(candidate map[string]any) {
			cleanup := cloneRemoteObject(candidate["cleanup"].(map[string]any))
			cleanup["algorithm"] = "DERIVE_CLEANUPS"
			candidate["cleanup"] = cleanup
		},
		"invariants": func(candidate map[string]any) {
			values := append([]any(nil), candidate["invariants"].([]any)...)
			candidate["invariants"] = append(values, "MUTATED_INVARIANT")
		},
		"token": func(candidate map[string]any) {
			candidate["token"] = "MUTATED_TOKEN"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := cloneRemoteObject(program)
			mutate(candidate)
			matched, err := remoteFrontendProgramDigestMatches(
				decoded,
				candidate,
				binaryContract,
			)
			if err != nil {
				t.Fatal(err)
			}
			if matched {
				t.Fatal("previously unbound frontend field mutation was accepted")
			}
		})
	}
}

func TestRemoteClosureEnvelopeAndReceiptsAreMachineBound(t *testing.T) {
	closure := readRemoteJSON(t, remoteClosureSchema)
	binaryContract := objectAt(t, closure, "x-tetra-binary-contract")
	if integerAt(t, binaryContract, "header_bytes") != 384 ||
		integerAt(t, binaryContract, "directory_row_bytes") != 64 {
		t.Fatalf("binary envelope sizes drifted: %#v", binaryContract)
	}
	tags := arrayAt(t, binaryContract, "section_tags")
	if len(tags) != 12 {
		t.Fatalf("section tag count = %d, want 12", len(tags))
	}
	for index, raw := range tags {
		row := raw.(map[string]any)
		if integerAt(t, row, "tag") != index+1 {
			t.Fatalf("section row %d is not canonical", index)
		}
	}
	if closure["title"] != "RemoteEntryExecutableClosureV1 evidence receipt" {
		t.Fatalf("closure schema still claims to be the binary artifact: %v", closure["title"])
	}
	for _, key := range []string{
		"artifact_bytes",
		"canonical_artifact_sha256",
		"section_directory_sha256",
		"opcode_contract_sha256",
		"function_contract_projection_sha256",
	} {
		if !schemaRequires(closure, key) {
			t.Errorf("closure receipt does not require %s", key)
		}
	}

	registry := readRemoteJSON(t, remoteRegistryContract)
	rules := stringArrayAt(t, registry, "x-tetra-semantic-rules")
	for _, required := range []string{
		"ENTRY_COUNT_EQUALS_ENTRIES_LENGTH",
		"ENTRY_IDS_STRICTLY_INCREASING",
		"ENTRY_REGISTRY_DIGEST_EQUALS_TOP_LEVEL",
		"ENTRY_CONTRACT_DIGEST_RECOMPUTES",
	} {
		if !containsString(rules, required) {
			t.Errorf("registry omits semantic rule %s", required)
		}
	}
	entry := objectAt(t, objectAt(t, registry, "$defs"), "entry")
	if !schemaRequires(entry, "semantic_profile_digest") {
		t.Error("registry entry does not repeat the semantic profile digest")
	}

	binding := readRemoteJSON(t, remoteBindingContract)
	for _, key := range []string{
		"canonical_artifact_sha256",
		"closure_receipt_sha256",
		"closure_schema_sha256",
		"opcode_contract_sha256",
		"canonicalizer_binary_digest",
		"semantic_origin_certificate_schema_digest",
		"toolchain_contract_digest",
	} {
		if !schemaRequires(binding, key) {
			t.Errorf("implementation binding does not require %s", key)
		}
	}
	certificate := objectAt(t, binding, "x-tetra-certificate-binary-contract")
	if integerAt(t, certificate, "header_bytes") != 384 ||
		integerAt(t, certificate, "directory_row_bytes") != 64 ||
		integerAt(t, certificate, "first_payload_offset") != 640 {
		t.Fatalf("certificate envelope is incomplete: %#v", certificate)
	}
	if tags := arrayAt(t, certificate, "section_tags"); len(tags) != 4 {
		t.Fatalf("certificate section count = %d, want 4", len(tags))
	}
}

func TestRemoteClosureEnvelopeRoundTripAndMutations(t *testing.T) {
	closure := readRemoteJSON(t, remoteClosureSchema)
	contract := objectAt(t, closure, "x-tetra-binary-contract")
	artifact := produceRemoteClosureArtifact(t, contract)
	if err := parseRemoteClosureArtifact(contract, artifact); err != nil {
		t.Fatalf("produced artifact did not parse: %v", err)
	}

	mutations := map[string]func([]byte) []byte{
		"truncated": func(raw []byte) []byte { return raw[:len(raw)-1] },
		"bad-magic": func(raw []byte) []byte {
			raw[0] ^= 0xff
			return raw
		},
		"duplicate-tag": func(raw []byte) []byte {
			binary.BigEndian.PutUint16(raw[384+64:384+66], 1)
			return raw
		},
		"reordered-ordinal": func(raw []byte) []byte {
			binary.BigEndian.PutUint32(raw[384+64+4:384+64+8], 0)
			return raw
		},
		"overlap": func(raw []byte) []byte {
			binary.BigEndian.PutUint64(raw[384+64+8:384+64+16], 1152)
			return raw
		},
		"trailing": func(raw []byte) []byte { return append(raw, 0) },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := mutate(append([]byte(nil), artifact...))
			if err := parseRemoteClosureArtifact(contract, candidate); err == nil {
				t.Fatal("mutated artifact unexpectedly parsed")
			}
		})
	}
}

func TestRemoteRegistrySemanticValidatorRejectsMutations(t *testing.T) {
	contract := readRemoteJSON(t, remoteRegistryContract)
	instance := validRemoteRegistryInstance()
	if err := validateRemoteRegistryInstance(contract, instance); err != nil {
		t.Fatalf("valid instance rejected: %v", err)
	}

	mutations := map[string]func(map[string]any){
		"count": func(doc map[string]any) {
			doc["entry_count"] = len(doc["entries"].([]any)) + 1
		},
		"descending": func(doc map[string]any) {
			entries := doc["entries"].([]any)
			first := cloneRemoteObject(entries[0].(map[string]any))
			first["entry_id"] = 4097
			entries = append(entries, first)
			doc["entries"] = entries
			doc["entry_count"] = 2
		},
		"registry-digest": func(doc map[string]any) {
			entry := doc["entries"].([]any)[0].(map[string]any)
			entry["actor_task_program_registry_digest"] = strings.Repeat("e", 64)
		},
		"profile-digest": func(doc map[string]any) {
			doc["entries"].([]any)[0].(map[string]any)["semantic_profile_digest"] = strings.Repeat("e", 64)
		},
		"contract-digest": func(doc map[string]any) {
			doc["entries"].([]any)[0].(map[string]any)["entry_contract_digest"] = strings.Repeat("e", 64)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := cloneRemoteRegistry(instance)
			mutate(candidate)
			if err := validateRemoteRegistryInstance(contract, candidate); err == nil {
				t.Fatal("mutated registry unexpectedly validated")
			}
		})
	}
}

func TestRemoteClosureProductClosesReviewedGrammar(t *testing.T) {
	path := filepath.Join(repoRoot(t), filepath.FromSlash(remoteClosureProduct))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for lineNo, line := range bytes.Split(raw, []byte("\n")) {
		if len(line) > 100 {
			t.Errorf("product line %d has %d bytes", lineNo+1, len(line))
		}
	}
	text := string(raw)
	for _, required := range []string{
		"Status: `DECIDED`",
		"FunctionContractV2Binary",
		"parameter_index:i32",
		"release:sha256:",
		"EMPTY=0",
		"T4RECLV1",
		"non-self-referential",
		"private_dirfd",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("product omits %q", required)
		}
	}
	for _, forbidden := range []string{
		"exact section 10 bytes",
		"exact section 11 bytes",
		"NONE0,RETURN1,FIELD2,ENUM_PAYLOAD3,GLOBAL4",
		"SELECTED — exact-contract replay pending",
	} {
		if strings.Contains(text, forbidden) {
			t.Errorf("product retains rejected text %q", forbidden)
		}
	}
	for _, required := range []string{
		remoteCausalContract,
		"remote-semantic-ir-schema-engine.v1.json",
		"tetra.p74.structural-causal-set.v6\\0",
		"tetra.p31.actor-kernel-semantic-handoff.v3",
		"STRUCTURAL_BASELINE_NONPROMOTABLE",
		"ABSENT_PLANNED_NOT_IMPLEMENTED",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("product omits current causal authority %q", required)
		}
	}
}

func TestRemoteClosureProfileDigestReproduces(t *testing.T) {
	path := filepath.Join(repoRoot(t), filepath.FromSlash(remoteClosureProduct))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	headings := []string{
		"### 5.1 HIR schema component",
		"### 5.2 Function-contract component",
		"### 5.3 Type and constant component",
		"### 5.4 Ownership and release component",
		"### 5.5 Effects, throws and async component",
		"### 5.6 Actor-language component",
		"### 5.7 Memory-language component",
		"### 5.8 Runtime-contract component",
	}
	components, err := extractRemoteProfileComponents(raw, headings)
	if err != nil {
		t.Fatalf("strict profile extraction failed: %v", err)
	}
	text := string(raw)
	preimage := []byte("tetra.actor.remote-executable-semantic-profile.v1\x00")
	for _, value := range []uint32{1, 1, 0} {
		var encoded [4]byte
		binary.BigEndian.PutUint32(encoded[:], value)
		preimage = append(preimage, encoded[:]...)
	}
	for index, body := range components {
		digest := sha256.Sum256(body)
		if !strings.Contains(text, hex.EncodeToString(digest[:])) {
			t.Errorf("product omits reproduced digest for %s", headings[index])
		}
		preimage = append(preimage, digest[:]...)
	}
	profile := sha256.Sum256(preimage)
	if !strings.Contains(text, hex.EncodeToString(profile[:])) {
		t.Fatalf("product omits reproduced profile %x", profile)
	}
	profileStart := bytes.Index(raw, []byte(headings[0]+"\n"))
	if profileStart < 0 {
		t.Fatal("profile start disappeared")
	}
	mutateProfile := func(old, replacement []byte) []byte {
		candidate := append([]byte(nil), raw[:profileStart]...)
		return append(
			candidate,
			bytes.Replace(raw[profileStart:], old, replacement, 1)...,
		)
	}

	mutations := map[string][]byte{
		"bom":        append([]byte{0xef, 0xbb, 0xbf}, raw...),
		"cr":         bytes.Replace(raw, []byte("\n"), []byte("\r\n"), 1),
		"missing-lf": raw[:len(raw)-1],
		"duplicate-heading": append(
			append([]byte(nil), raw...),
			[]byte(headings[0]+"\n")...,
		),
		"duplicate-opener": mutateProfile(
			[]byte("```text\n"),
			[]byte("```text\n```text\n"),
		),
		"duplicate-closer": mutateProfile(
			[]byte("\n```\n"),
			[]byte("\n```\n```\n"),
		),
	}
	for name, candidate := range mutations {
		t.Run(name, func(t *testing.T) {
			if _, err := extractRemoteProfileComponents(candidate, headings); err == nil {
				t.Fatal("noncanonical Markdown profile was accepted")
			}
		})
	}
}

func TestRemoteClosureDecisionBindsCurrentSet(t *testing.T) {
	path := filepath.Join(repoRoot(t), filepath.FromSlash(remoteCausalDecision))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "Status: `DECIDED`") {
		t.Fatal("decision is not DECIDED")
	}
	for _, required := range []string{
		remoteCausalContract,
		"remote-semantic-ir-schema-engine.v1.json",
		"tetra.p74.structural-causal-set.v6\\0",
		"P31-actor-successor-stable-handoff-v3-g8.md",
		"STRUCTURAL_BASELINE_NONPROMOTABLE",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("decision omits current causal authority %q", required)
		}
	}
}

var remoteOpcodeFieldNames = []string{
	"code",
	"name",
	"immediate",
	"immediate_id",
	"min_children",
	"max_children",
	"child_rule",
	"result_rule",
	"operand_rule",
	"effect_floor",
	"effect_rule",
	"ownership",
	"ownership_rule",
	"remote",
}

var remoteForbiddenReceiptFields = []string{
	"aggregate_digest_sha256",
	"aggregate_receipt_sha256",
	"causal_set_sha256",
	"self_digest_sha256",
	"whole_file_sha256",
}

var remoteRuleCategoryNames = []string{
	"child_rule",
	"compound_constraint",
	"effect_rule",
	"immediate_constraint",
	"operand_rule",
	"ownership_rule",
	"pattern_cardinality",
	"remote_disposition",
	"result_rule",
}

var remoteRuleRowFields = []string{
	"algorithm",
	"algorithm_id",
	"failure",
	"ordered_inputs",
	"success",
	"token",
}

var remoteRuleDispatchV1 = map[string]string{
	"key":                      "category_then_exact_token_bytes",
	"implementation":           "EXHAUSTIVE_COMPILED_SWITCH_V1",
	"unknown_category":         "REJECT_BEFORE_ROOT",
	"unknown_token":            "REJECT_BEFORE_ROOT",
	"duplicate_token":          "REJECT_SCHEMA",
	"unreferenced_token":       "REJECT_SCHEMA",
	"missing_referenced_token": "REJECT_SCHEMA",
	"default_accept_case":      "FORBIDDEN",
}

var remoteEffectBitsV1 = map[string]int64{
	"actors":      1,
	"alloc":       2,
	"budget":      4,
	"capability":  8,
	"capsule.io":  16,
	"capsule.mem": 32,
	"control":     64,
	"io":          128,
	"islands":     256,
	"link":        512,
	"mem":         1024,
	"mmio":        2048,
	"privacy":     4096,
	"runtime":     8192,
	"surface":     16384,
}

var remoteOwnershipModesV1 = map[string]int64{
	"OWNED":   0,
	"BORROW":  1,
	"INOUT":   2,
	"CONSUME": 3,
}

var remoteAlgorithmNamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

type remoteOpcodeContractError struct {
	message string
}

func (e *remoteOpcodeContractError) Error() string { return e.message }

func rejectRemoteOpcode(format string, arguments ...any) error {
	return &remoteOpcodeContractError{message: fmt.Sprintf(format, arguments...)}
}

func remoteExactInteger(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	parsed, err := number.Int64()
	return parsed, err == nil
}

func remoteRuleTokens(categories map[string]any, category string) (map[string]bool, error) {
	rawRows, ok := categories[category].([]any)
	if !ok || len(rawRows) == 0 {
		return nil, rejectRemoteOpcode("missing rule category %s", category)
	}
	tokens := make(map[string]bool, len(rawRows))
	for index, raw := range rawRows {
		row, ok := raw.(map[string]any)
		if !ok || !remoteHasExactKeys(row, remoteRuleRowFields) {
			return nil, rejectRemoteOpcode("%s row %d is not closed", category, index)
		}
		token, ok := row["token"].(string)
		identifier, integer := remoteExactInteger(row["algorithm_id"])
		algorithm, algorithmString := row["algorithm"].(string)
		orderedInputs, inputArray := row["ordered_inputs"].([]any)
		if !ok || token == "" || !integer || identifier != int64(index+1) ||
			!algorithmString || !remoteAlgorithmNamePattern.MatchString(algorithm) ||
			!inputArray || len(orderedInputs) == 0 || row["success"] != "CONTINUE" ||
			row["failure"] != "REJECT_BEFORE_ROOT" || tokens[token] {
			return nil, rejectRemoteOpcode("%s row %d is not dense and unique", category, index)
		}
		seenInputs := make(map[string]bool, len(orderedInputs))
		for _, rawInput := range orderedInputs {
			input, stringInput := rawInput.(string)
			if !stringInput || input == "" || seenInputs[input] {
				return nil, rejectRemoteOpcode("%s row %d has invalid inputs", category, index)
			}
			seenInputs[input] = true
		}
		tokens[token] = true
	}
	return tokens, nil
}

func remoteParseP31FramedJCS(raw []byte) (map[string]any, error) {
	opener := []byte("<!-- BEGIN TETRA_P31_HANDOFF_V3 -->\n```json\n")
	closer := []byte("\n```\n<!-- END TETRA_P31_HANDOFF_V3 -->\n")
	if len(raw) == 0 || len(raw) > 262144 || !utf8.Valid(raw) ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte{0}) || bytes.Contains(raw, []byte{'\r'}) ||
		bytes.Count(raw, []byte{'\n'}) != 5 ||
		bytes.Count(raw, opener) != 1 || bytes.Count(raw, closer) != 1 ||
		!bytes.HasPrefix(raw, opener) || !bytes.HasSuffix(raw, closer) {
		return nil, fmt.Errorf("P31 framing is not exact")
	}
	payload := raw[len(opener) : len(raw)-len(closer)]
	if len(payload) == 0 || bytes.Contains(payload, []byte{'\n'}) {
		return nil, fmt.Errorf("P31 payload is not one line")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	value, err := remoteReadP31JCSValue(decoder, 0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("P31 payload has trailing JSON tokens")
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("P31 payload is not an object")
	}
	canonical, err := remoteP31CanonicalJCS(object)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(canonical, payload) {
		return nil, fmt.Errorf("P31 payload is not canonical JCS subset bytes")
	}
	return object, nil
}

func remoteReadP31JCSValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > 16 {
		return nil, fmt.Errorf("P31 JCS depth exceeds bound")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("P31 JSON token: %w", err)
	}
	switch value := token.(type) {
	case json.Delim:
		switch value {
		case '{':
			object := make(map[string]any)
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, fmt.Errorf("P31 object key: %w", err)
				}
				key, ok := keyToken.(string)
				if !ok || !remoteP31PrintableASCII(key) {
					return nil, fmt.Errorf("P31 object key is not printable ASCII")
				}
				if _, duplicate := object[key]; duplicate {
					return nil, fmt.Errorf("P31 object has duplicate key")
				}
				item, err := remoteReadP31JCSValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				object[key] = item
			}
			closeToken, err := decoder.Token()
			if err != nil || closeToken != json.Delim('}') {
				return nil, fmt.Errorf("P31 object is not closed")
			}
			return object, nil
		case '[':
			items := make([]any, 0)
			for decoder.More() {
				item, err := remoteReadP31JCSValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				items = append(items, item)
			}
			closeToken, err := decoder.Token()
			if err != nil || closeToken != json.Delim(']') {
				return nil, fmt.Errorf("P31 array is not closed")
			}
			return items, nil
		default:
			return nil, fmt.Errorf("P31 JSON has unexpected delimiter")
		}
	case string:
		if !remoteP31PrintableASCII(value) {
			return nil, fmt.Errorf("P31 string is not printable ASCII")
		}
		return value, nil
	case json.Number:
		rawNumber := value.String()
		if rawNumber == "-0" ||
			!regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)$`).MatchString(rawNumber) {
			return nil, fmt.Errorf("P31 number is not a canonical integer")
		}
		return value, nil
	case bool, nil:
		return value, nil
	default:
		return nil, fmt.Errorf("P31 JSON value is outside the JCS subset")
	}
}

func remoteP31CanonicalJCS(value any) ([]byte, error) {
	var output bytes.Buffer
	if err := remoteAppendP31CanonicalJCS(&output, value, 0); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func remoteAppendP31CanonicalJCS(output *bytes.Buffer, value any, depth int) error {
	if depth > 16 {
		return fmt.Errorf("P31 JCS depth exceeds bound")
	}
	switch item := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(item))
		for key := range item {
			if !remoteP31PrintableASCII(key) {
				return fmt.Errorf("P31 object key is not printable ASCII")
			}
			keys = append(keys, key)
		}
		sort.Strings(keys)
		output.WriteByte('{')
		for index, key := range keys {
			if index > 0 {
				output.WriteByte(',')
			}
			output.WriteString(strconv.Quote(key))
			output.WriteByte(':')
			if err := remoteAppendP31CanonicalJCS(output, item[key], depth+1); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	case []any:
		output.WriteByte('[')
		for index, child := range item {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := remoteAppendP31CanonicalJCS(output, child, depth+1); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case string:
		if !remoteP31PrintableASCII(item) {
			return fmt.Errorf("P31 string is not printable ASCII")
		}
		output.WriteString(strconv.Quote(item))
	case json.Number:
		rawNumber := item.String()
		if rawNumber == "-0" ||
			!regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)$`).MatchString(rawNumber) {
			return fmt.Errorf("P31 number is not a canonical integer")
		}
		output.WriteString(rawNumber)
	case bool:
		output.WriteString(strconv.FormatBool(item))
	case nil:
		output.WriteString("null")
	default:
		return fmt.Errorf("P31 value is outside the JCS subset")
	}
	return nil
}

func remoteP31PrintableASCII(value string) bool {
	for _, character := range value {
		if character < 0x20 || character > 0x7e {
			return false
		}
	}
	return true
}

func remoteHasExactKeys(object map[string]any, names []string) bool {
	if len(object) != len(names) {
		return false
	}
	for _, name := range names {
		if _, exists := object[name]; !exists {
			return false
		}
	}
	return true
}

func remoteExactStringMap(value any, expected map[string]string) bool {
	object, ok := value.(map[string]any)
	if !ok || len(object) != len(expected) {
		return false
	}
	for key, want := range expected {
		actual, stringValue := object[key].(string)
		if !stringValue || actual != want {
			return false
		}
	}
	return true
}

func remoteExactStringArray(value any, expected []string) bool {
	array, ok := value.([]any)
	if !ok || len(array) != len(expected) {
		return false
	}
	for index, want := range expected {
		actual, stringValue := array[index].(string)
		if !stringValue || actual != want {
			return false
		}
	}
	return true
}

func remoteObjectKeySet(value any) (map[string]bool, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	keys := make(map[string]bool, len(object))
	for key := range object {
		keys[key] = true
	}
	return keys, true
}

func remoteSameStringSet(left, right map[string]bool) bool {
	if len(left) != len(right) {
		return false
	}
	for value := range left {
		if !right[value] {
			return false
		}
	}
	return true
}

func validateRemoteReceiptPlacementProfile(profile map[string]any) error {
	if !remoteHasExactKeys(profile, []string{
		"aggregate_receipt", "forbidden_structured_fields", "schema",
		"whole_file_digest",
	}) || profile["schema"] != "tetra.p74.receipt-placement.v1" ||
		!remoteExactStringMap(profile["aggregate_receipt"], map[string]string{
			"owner": "OUTER_AUTHORITY_ONLY", "causal_member_storage": "FORBIDDEN",
		}) || !remoteExactStringMap(profile["whole_file_digest"], map[string]string{
		"causal_member_storage": "FORBIDDEN",
	}) || !remoteExactStringArray(
		profile["forbidden_structured_fields"], remoteForbiddenReceiptFields,
	) {
		return fmt.Errorf("receipt-placement profile is not exact")
	}
	var visit func(any) error
	visit = func(value any) error {
		switch typed := value.(type) {
		case map[string]any:
			for _, forbidden := range remoteForbiddenReceiptFields {
				if _, present := typed[forbidden]; present {
					return fmt.Errorf("forbidden receipt field %s", forbidden)
				}
			}
			for _, child := range typed {
				if err := visit(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range typed {
				if err := visit(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(profile)
}

func validateRemoteOpcodeContract(doc map[string]any) error {
	layouts, ok := doc["immediate_layouts"].(map[string]any)
	if !ok || len(layouts) != 20 {
		return rejectRemoteOpcode("immediate layout count is not 20")
	}
	immediateByID := make(map[int64]string, len(layouts))
	for name, raw := range layouts {
		layout, ok := raw.(map[string]any)
		if !ok || len(layout) != 4 || layout["encoding"] == nil ||
			layout["fields"] == nil || layout["constraints"] == nil {
			return rejectRemoteOpcode("immediate layout %s is not closed", name)
		}
		identifier, ok := remoteExactInteger(layout["id"])
		if !ok || identifier < 0 || identifier > 19 || immediateByID[identifier] != "" {
			return rejectRemoteOpcode("immediate layout %s has invalid id", name)
		}
		immediateByID[identifier] = name
	}
	for identifier := int64(0); identifier < 20; identifier++ {
		if immediateByID[identifier] == "" {
			return rejectRemoteOpcode("immediate IDs are not dense")
		}
	}
	registry, ok := doc["validator_rule_registry"].(map[string]any)
	if !ok || !remoteHasExactKeys(registry, []string{"categories", "dispatch"}) ||
		!remoteExactStringMap(registry["dispatch"], remoteRuleDispatchV1) {
		return rejectRemoteOpcode("validator rule registry is not exact")
	}
	categories, ok := registry["categories"].(map[string]any)
	if !ok || !remoteHasExactKeys(categories, remoteRuleCategoryNames) {
		return rejectRemoteOpcode("validator rule categories are not exact")
	}
	tokens := make(map[string]map[string]bool, len(remoteRuleCategoryNames))
	for _, category := range remoteRuleCategoryNames {
		var err error
		tokens[category], err = remoteRuleTokens(categories, category)
		if err != nil {
			return err
		}
	}
	for category, definition := range map[string]string{
		"child_rule":     "child_rules",
		"result_rule":    "result_rules",
		"operand_rule":   "operand_rules",
		"ownership_rule": "ownership_rules",
	} {
		keys, ok := remoteObjectKeySet(doc[definition])
		if !ok || !remoteSameStringSet(tokens[category], keys) {
			return rejectRemoteOpcode("%s differs from definitions", category)
		}
	}
	effectRule, ok := doc["effect_rule"].(map[string]any)
	expectedEffectInputs := []string{
		"opcode.effect_floor",
		"children.effect_bits",
		"bound_function_contract.effect_bits",
		"bound_runtime_contract.effect_bits",
	}
	if !ok || !remoteHasExactKeys(effectRule, []string{
		"extra_or_missing_bits", "operation", "ordered_inputs", "token",
	}) || effectRule["token"] != "EXACT_FLOOR_CHILD_CONTRACT_UNION" ||
		effectRule["operation"] != "bitwise_or_exact" ||
		effectRule["extra_or_missing_bits"] != "REJECT" ||
		!remoteExactStringArray(effectRule["ordered_inputs"], expectedEffectInputs) ||
		len(tokens["effect_rule"]) != 1 ||
		!tokens["effect_rule"]["EXACT_FLOOR_CHILD_CONTRACT_UNION"] {
		return rejectRemoteOpcode("effect rule registry is not exact")
	}
	effectBits, ok := doc["effect_bits"].(map[string]any)
	if !ok || len(effectBits) != len(remoteEffectBitsV1) {
		return rejectRemoteOpcode("effect-bit name/value registry is not exact")
	}
	var allowedEffects uint64
	for name, want := range remoteEffectBitsV1 {
		raw, exists := effectBits[name]
		value, ok := remoteExactInteger(raw)
		if !exists || !ok || value != want || value <= 0 || value > int64(^uint32(0)) {
			return rejectRemoteOpcode("effect-bit name/value registry is not exact")
		}
		bit := uint64(value)
		if bit&(bit-1) != 0 {
			return rejectRemoteOpcode("effect bit is not a power of two")
		}
		allowedEffects |= bit
	}
	ownershipModes, ok := doc["ownership_modes"].(map[string]any)
	if !ok || len(ownershipModes) != len(remoteOwnershipModesV1) {
		return rejectRemoteOpcode("ownership modes are not exact")
	}
	for name, want := range remoteOwnershipModesV1 {
		raw, exists := ownershipModes[name]
		identifier, ok := remoteExactInteger(raw)
		if !exists || !ok || identifier != want {
			return rejectRemoteOpcode("ownership modes are not exact")
		}
	}
	exactKeys := make(map[string]bool, len(remoteOpcodeFieldNames))
	for _, key := range remoteOpcodeFieldNames {
		exactKeys[key] = true
	}
	rawRows, ok := doc["opcodes"].([]any)
	if !ok || len(rawRows) != 64 {
		return rejectRemoteOpcode("opcode row count is not 64")
	}
	seenNames := make(map[string]bool, 64)
	namePattern := regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	for index, raw := range rawRows {
		row, ok := raw.(map[string]any)
		if !ok || len(row) != len(exactKeys) {
			return rejectRemoteOpcode("opcode row %d is not a fourteen-field object", index+1)
		}
		for key := range row {
			if !exactKeys[key] {
				return rejectRemoteOpcode("opcode row %d has surplus field %s", index+1, key)
			}
		}
		for key := range exactKeys {
			if _, exists := row[key]; !exists {
				return rejectRemoteOpcode("opcode row %d omits field %s", index+1, key)
			}
		}
		code, integer := remoteExactInteger(row["code"])
		name, stringName := row["name"].(string)
		if !integer || code != int64(index+1) || !stringName ||
			!namePattern.MatchString(name) || seenNames[name] {
			return rejectRemoteOpcode("opcode identity is invalid at row %d", index+1)
		}
		seenNames[name] = true
		immediate, immediateString := row["immediate"].(string)
		immediateID, immediateInteger := remoteExactInteger(row["immediate_id"])
		if !immediateString || !immediateInteger || immediateByID[immediateID] != immediate {
			return rejectRemoteOpcode("opcode %d immediate name/id mismatch", code)
		}
		minimum, minInteger := remoteExactInteger(row["min_children"])
		maximum, maxInteger := remoteExactInteger(row["max_children"])
		if !minInteger || !maxInteger || minimum < 0 || maximum < minimum || maximum > 65535 {
			return rejectRemoteOpcode("opcode %d child bounds are invalid", code)
		}
		for field, category := range map[string]string{
			"child_rule":     "child_rule",
			"result_rule":    "result_rule",
			"operand_rule":   "operand_rule",
			"effect_rule":    "effect_rule",
			"ownership_rule": "ownership_rule",
			"remote":         "remote_disposition",
		} {
			value, ok := row[field].(string)
			if !ok || !tokens[category][value] {
				return rejectRemoteOpcode("opcode %d has unbound %s", code, field)
			}
		}
		floor, floorInteger := remoteExactInteger(row["effect_floor"])
		if !floorInteger || floor < 0 || floor > int64(^uint32(0)) ||
			uint64(floor)&^allowedEffects != 0 {
			return rejectRemoteOpcode("opcode %d effect floor is invalid", code)
		}
		ownership, ok := row["ownership"].([]any)
		if !ok || len(ownership) == 0 {
			return rejectRemoteOpcode("opcode %d ownership set is empty", code)
		}
		seenOwnership := make(map[string]bool, len(ownership))
		for _, rawOwnership := range ownership {
			value, ok := rawOwnership.(string)
			if !ok || ownershipModes[value] == nil || seenOwnership[value] {
				return rejectRemoteOpcode("opcode %d ownership set is invalid", code)
			}
			seenOwnership[value] = true
		}
	}
	return nil
}

func cloneRemoteValue(input any) any {
	switch value := input.(type) {
	case map[string]any:
		out := make(map[string]any, len(value))
		for key, item := range value {
			out[key] = cloneRemoteValue(item)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for index, item := range value {
			out[index] = cloneRemoteValue(item)
		}
		return out
	default:
		return value
	}
}

func extractRemoteProfileComponents(raw []byte, headings []string) ([][]byte, error) {
	if len(raw) == 0 || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.ContainsRune(raw, '\x00') || bytes.ContainsRune(raw, '\r') ||
		!bytes.HasSuffix(raw, []byte("\n")) || bytes.HasSuffix(raw, []byte("\n\n")) {
		return nil, fmt.Errorf("product framing is not canonical UTF-8/LF")
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("product is not UTF-8")
	}
	components := make([][]byte, len(headings))
	for index, heading := range headings {
		marker := []byte(heading + "\n")
		if bytes.Count(raw, marker) != 1 {
			return nil, fmt.Errorf("heading %q is missing or duplicate", heading)
		}
		start := bytes.Index(raw, marker) + len(marker)
		end := len(raw)
		if index+1 < len(headings) {
			next := bytes.Index(raw, []byte(headings[index+1]+"\n"))
			if next <= start {
				return nil, fmt.Errorf("profile headings are out of order")
			}
			end = next
		} else if nextSection := bytes.Index(raw[start:], []byte("\n## 6.")); nextSection >= 0 {
			end = start + nextSection
		}
		section := raw[start:end]
		opener := []byte("```text\n")
		openerAt := bytes.Index(section, opener)
		if openerAt < 0 || bytes.Contains(section[:openerAt], []byte("```")) {
			return nil, fmt.Errorf("heading %q has noncanonical fences", heading)
		}
		bodyStart := openerAt + len(opener)
		bodyTail := section[bodyStart:]
		closeAt := bytes.Index(bodyTail, []byte("```"))
		if closeAt < 1 || bodyTail[closeAt-1] != '\n' {
			return nil, fmt.Errorf("heading %q has invalid closing fence", heading)
		}
		body := bodyTail[:closeAt]
		if !bytes.HasSuffix(body, []byte("\n")) || bytes.Contains(body, []byte("```")) {
			return nil, fmt.Errorf("heading %q has invalid normative body", heading)
		}
		afterClose := bodyTail[closeAt+3:]
		if bytes.HasPrefix(afterClose, []byte("\n```\n")) ||
			bytes.HasPrefix(afterClose, []byte("\n```text\n")) {
			return nil, fmt.Errorf("heading %q has a duplicate closing or opening fence", heading)
		}
		components[index] = append([]byte(nil), body...)
	}
	return components, nil
}

func validateRemoteTypedVM(t *testing.T, formal map[string]any) {
	t.Helper()
	vm := objectAt(t, formal, "vm")
	if vm["kind"] != "BOUNDED_NON_TURING_TYPED_TREE_VM_V1" ||
		vm["arbitrary_jumps"] != "FORBIDDEN" ||
		vm["recursion"] != "FORBIDDEN" ||
		vm["host_callbacks"] != "FORBIDDEN" ||
		vm["map_iteration"] != "FORBIDDEN" {
		t.Fatal("formal validator is not the closed bounded VM")
	}
	exprKinds := remoteStringSet(t, arrayAt(t, vm, "expression_kinds"))
	applyFns := remoteStringSet(t, arrayAt(t, vm, "apply_functions"))
	paths := make(map[string]bool)
	for index, raw := range arrayAt(t, vm, "context_paths") {
		row := raw.(map[string]any)
		if integerAt(t, row, "path_id") != index+1 {
			t.Fatal("typed VM path IDs are not dense")
		}
		path := row["path"].(string)
		if paths[path] {
			t.Fatalf("duplicate typed VM path %s", path)
		}
		paths[path] = true
	}
	instructions := make(map[string]map[string]bool)
	for index, raw := range arrayAt(t, vm, "instruction_set") {
		row := raw.(map[string]any)
		if integerAt(t, row, "id") != index+1 {
			t.Fatal("typed VM instruction IDs are not dense")
		}
		op := row["op"].(string)
		if instructions[op] != nil {
			t.Fatalf("duplicate typed VM instruction %s", op)
		}
		required := map[string]bool{"op": true}
		for _, name := range stringArrayAt(t, row, "required") {
			required[name] = true
		}
		instructions[op] = required
	}

	views := make(map[string]map[string]bool)
	environment := objectAt(t, formal, "environment_v1")
	if environment["immutability"] != "SEALED_BEFORE_FIRST_PROGRAM" ||
		environment["cardinality"] != "EXACTLY_ONE_OR_INVALID" ||
		environment["map_iteration"] != "FORBIDDEN" {
		t.Fatal("EnvironmentV1 is not immutable and fail-closed")
	}
	for index, raw := range arrayAt(t, environment, "views") {
		row := raw.(map[string]any)
		if integerAt(t, row, "view_id") != index+1 {
			t.Fatal("EnvironmentV1 view IDs are not dense")
		}
		name := row["name"].(string)
		fields := make(map[string]bool)
		for _, fieldRaw := range arrayAt(t, row, "result_fields") {
			field := fieldRaw.(map[string]any)["name"].(string)
			if fields[field] {
				t.Fatalf("duplicate EnvironmentV1 field %s.%s", name, field)
			}
			fields[field] = true
		}
		views[name] = fields
	}

	programs := objectAt(t, formal, "programs")
	for category, rawCategory := range programs {
		for token, rawProgram := range rawCategory.(map[string]any) {
			program := rawProgram.(map[string]any)
			code := arrayAt(t, program, "code")
			if len(code) == 0 || len(code) > 64 {
				t.Fatalf("%s:%s instruction count = %d", category, token, len(code))
			}
			for _, rawInstruction := range code {
				instruction, ok := rawInstruction.(map[string]any)
				if !ok {
					t.Fatalf("%s:%s retains free-form instruction %T", category, token, rawInstruction)
				}
				op, ok := instruction["op"].(string)
				if !ok || instructions[op] == nil {
					t.Fatalf("%s:%s has unknown instruction %v", category, token, instruction["op"])
				}
				expected := instructions[op]
				if len(instruction) != len(expected) {
					t.Fatalf("%s:%s instruction %s has extra or missing fields", category, token, op)
				}
				for field := range expected {
					if _, ok := instruction[field]; !ok {
						t.Fatalf("%s:%s instruction %s omits %s", category, token, op, field)
					}
				}
				for field, value := range instruction {
					if field == "op" {
						continue
					}
					if row, ok := value.(map[string]any); ok {
						validateRemoteExpression(t, row, exprKinds, applyFns, paths, views, 0)
					}
					if rows, ok := value.([]any); ok {
						for _, rawExpr := range rows {
							validateRemoteExpression(
								t, rawExpr.(map[string]any), exprKinds, applyFns, paths, views, 0)
						}
					}
				}
			}
		}
	}
}

func validateRemoteExpression(
	t *testing.T,
	expr map[string]any,
	exprKinds map[string]bool,
	applyFns map[string]bool,
	paths map[string]bool,
	views map[string]map[string]bool,
	depth int,
) {
	t.Helper()
	if depth > 32 {
		t.Fatal("typed VM expression depth exceeds 32")
	}
	kind, ok := expr["expr"].(string)
	if !ok || !exprKinds[kind] {
		t.Fatalf("unknown typed VM expression %v", expr["expr"])
	}
	switch kind {
	case "REF":
		if len(expr) != 2 || !paths[expr["path"].(string)] {
			t.Fatalf("unknown typed VM REF %#v", expr)
		}
	case "CONST":
		if len(expr) != 3 {
			t.Fatalf("invalid typed VM CONST %#v", expr)
		}
	case "QUERY":
		view := expr["view"].(string)
		field := expr["field"].(string)
		if len(expr) != 4 || views[view] == nil || !views[view][field] {
			t.Fatalf("unknown typed VM query %s.%s", view, field)
		}
		for _, raw := range arrayAt(t, expr, "keys") {
			validateRemoteExpression(t, raw.(map[string]any), exprKinds, applyFns, paths, views, depth+1)
		}
	case "APPLY":
		if len(expr) != 3 || !applyFns[expr["fn"].(string)] {
			t.Fatalf("unknown typed VM apply %#v", expr)
		}
		for _, raw := range arrayAt(t, expr, "args") {
			validateRemoteExpression(t, raw.(map[string]any), exprKinds, applyFns, paths, views, depth+1)
		}
	case "LIST":
		if len(expr) != 2 {
			t.Fatalf("invalid typed VM LIST %#v", expr)
		}
		for _, raw := range arrayAt(t, expr, "items") {
			validateRemoteExpression(t, raw.(map[string]any), exprKinds, applyFns, paths, views, depth+1)
		}
	default:
		t.Fatalf("unhandled typed VM expression %s", kind)
	}
}

func validateRemoteFrontendProjection(
	t *testing.T,
	opcodes map[string]any,
	formal map[string]any,
	goldens map[string]any,
) {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(
		repoRoot(t), "compiler/internal/frontend/frontend_core.go"))
	if err != nil {
		t.Fatal(err)
	}
	provenance := objectAt(t, formal, "provenance")
	if provenance["frontend_source_sha256"] != remoteDigestHex(source) {
		t.Fatal("formal frontend source digest does not match current source bytes")
	}
	pattern := regexp.MustCompile(
		`func \([A-Za-z]+ \*([A-Za-z][A-Za-z0-9_]*)\) (stmtNode|exprNode)\(\)`)
	actual := map[string]map[string]bool{"Stmt": {}, "Expr": {}}
	for _, match := range pattern.FindAllSubmatch(source, -1) {
		kind := "Expr"
		if string(match[2]) == "stmtNode" {
			kind = "Stmt"
		}
		actual[kind][string(match[1])] = true
	}
	projection := arrayAt(t, formal, "frontend_ast_projection")
	if len(projection) != 37 || len(actual["Stmt"]) != 19 || len(actual["Expr"]) != 18 {
		t.Fatalf(
			"frontend AST coverage = %d rows, %d Stmt, %d Expr",
			len(projection),
			len(actual["Stmt"]),
			len(actual["Expr"]),
		)
	}
	frontendPrograms := objectAt(t, formal, "frontend_programs")
	referenced := make(map[string]bool)
	for index, raw := range projection {
		row := raw.(map[string]any)
		if integerAt(t, row, "type_id") != index+1 {
			t.Fatal("frontend projection IDs are not dense")
		}
		kind := row["interface"].(string)
		goType := row["go_type"].(string)
		if !actual[kind][goType] {
			t.Fatalf("projection invents %s %s", kind, goType)
		}
		delete(actual[kind], goType)
		for _, programRef := range stringArrayAt(t, row, "program_refs") {
			if frontendPrograms[programRef] == nil {
				t.Fatalf("projection %s references absent %s", goType, programRef)
			}
			referenced[programRef] = true
		}
	}
	if len(actual["Stmt"]) != 0 || len(actual["Expr"]) != 0 ||
		len(referenced) != len(frontendPrograms) {
		t.Fatal("frontend projection is not a closed cover of the Go AST and programs")
	}
	validateRemoteFrontendShapes(t, source, projection, formal)

	opcodeNames := make(map[string]int)
	for _, raw := range arrayAt(t, opcodes, "opcodes") {
		row := raw.(map[string]any)
		opcodeNames[row["name"].(string)] = integerAt(t, row, "code")
	}
	ids := make([]int, 0, len(frontendPrograms))
	for name, raw := range frontendPrograms {
		program := raw.(map[string]any)
		if program["token"] != name {
			t.Fatalf("frontend program token mismatch at %s", name)
		}
		ids = append(ids, integerAt(t, program, "program_id"))
		for _, rawNode := range arrayAt(t, program, "nodes") {
			node := rawNode.(map[string]any)
			if opcodeNames[node["opcode"].(string)] == 0 {
				t.Fatalf("frontend program %s has unknown opcode %v", name, node["opcode"])
			}
		}
	}
	sort.Ints(ids)
	for index, id := range ids {
		if id != index+1 {
			t.Fatal("frontend program IDs are not dense")
		}
	}

	vectors := arrayAt(t, goldens, "frontend_lowering_golden_vectors")
	if len(vectors) != len(frontendPrograms) {
		t.Fatalf("frontend golden count = %d, want %d", len(vectors), len(frontendPrograms))
	}
	binaryContract := objectAt(t, formal, "template_binary_v1")
	for index, raw := range vectors {
		vector := raw.(map[string]any)
		if integerAt(t, vector, "program_id") != index+1 ||
			frontendPrograms[vector["program_ref"].(string)] == nil {
			t.Fatal("frontend golden program binding is not dense and closed")
		}
		encoded := decodeRemoteHexChunks(t, vector["encoded_hex_chunks"])
		if len(encoded) != integerAt(t, vector, "encoded_bytes") ||
			remoteDigestHex(encoded) != vector["sha256"] {
			t.Fatal("frontend golden length or digest drifted")
		}
		decoded, err := parseRemoteFrontendTemplate(encoded, opcodeNames)
		if err != nil || decoded.ProgramID != index+1 {
			t.Fatalf("frontend golden rejected: id=%d err=%v", decoded.ProgramID, err)
		}
		validateRemoteFrontendTemplateEqual(
			t,
			decoded,
			frontendPrograms[vector["program_ref"].(string)].(map[string]any),
			binaryContract,
		)
		if _, err := parseRemoteFrontendTemplate(encoded[:len(encoded)-1], opcodeNames); err == nil {
			t.Fatal("frontend template truncation was accepted")
		}
	}
	coverage := objectAt(t, goldens, "typed_vm_required_coverage")
	vm := objectAt(t, formal, "vm")
	if len(arrayAt(t, coverage, "instructions")) !=
		len(arrayAt(t, vm, "instruction_set")) ||
		len(arrayAt(t, coverage, "expressions")) !=
			len(stringArrayAt(t, vm, "expression_kinds")) ||
		len(arrayAt(t, coverage, "apply_functions")) !=
			len(stringArrayAt(t, vm, "apply_functions")) ||
		len(arrayAt(t, coverage, "queries")) !=
			len(arrayAt(t, objectAt(t, formal, "environment_v1"), "views")) {
		t.Fatal("typed VM required coverage is incomplete")
	}
	implementations := arrayAt(t, coverage, "required_independent_implementations")
	if len(implementations) != 2 {
		t.Fatal("typed VM must require two independent implementations")
	}
	for _, raw := range implementations {
		implementation := raw.(map[string]any)
		if implementation["status"] !=
			"REQUIRED_BY_IMPLEMENTATION_TASK_NOT_CURRENT_EVIDENCE" {
			t.Fatal("future interpreter requirement was presented as current evidence")
		}
	}
}

func validateRemoteFrontendShapes(
	t *testing.T,
	source []byte,
	projection []any,
	formal map[string]any,
) {
	t.Helper()
	shape := objectAt(t, formal, "frontend_ast_shape_v1")
	rows := arrayAt(t, shape, "rows")
	if len(rows) != len(projection) {
		t.Fatal("frontend AST shape row count drifted")
	}
	var preimage bytes.Buffer
	preimage.WriteString("tetra.actor.remote-frontend-ast-shape.v1\x00")
	for index, raw := range projection {
		projected := raw.(map[string]any)
		name := projected["go_type"].(string)
		pattern := regexp.MustCompile(
			`(?ms)^type ` + regexp.QuoteMeta(name) + ` struct \{\n(.*?)^\}$`,
		)
		match := pattern.FindSubmatch(source)
		if match == nil {
			t.Fatalf("frontend struct %s is absent", name)
		}
		type field struct{ name, goType string }
		fields := make([]field, 0)
		for _, line := range strings.Split(string(match[1]), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "//") {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) != 2 {
				t.Fatalf("unsupported frontend field shape %s: %s", name, line)
			}
			fields = append(fields, field{name: parts[0], goType: parts[1]})
		}
		stored := rows[index].(map[string]any)
		if integerAt(t, stored, "type_id") != index+1 ||
			stored["interface"] != projected["interface"] ||
			stored["go_type"] != name {
			t.Fatalf("frontend AST shape identity drifted at %s", name)
		}
		storedFields := arrayAt(t, stored, "fields")
		if len(storedFields) != len(fields) {
			t.Fatalf("frontend AST field count drifted at %s", name)
		}
		fmt.Fprintf(
			&preimage,
			"%d|%s|%s|%d|",
			index+1,
			projected["interface"],
			name,
			len(fields),
		)
		for fieldIndex, current := range fields {
			storedField := storedFields[fieldIndex].(map[string]any)
			if storedField["name"] != current.name ||
				storedField["go_type"] != current.goType {
				t.Fatalf("frontend AST field drifted at %s.%s", name, current.name)
			}
			if fieldIndex > 0 {
				preimage.WriteByte(',')
			}
			fmt.Fprintf(&preimage, "%s:%s", current.name, current.goType)
		}
		preimage.WriteByte('\n')
	}
	if shape["sha256"] != remoteDigestHex(preimage.Bytes()) {
		t.Fatal("frontend AST shape digest drifted")
	}
}

func remoteStringSet(t *testing.T, values []any) map[string]bool {
	t.Helper()
	out := make(map[string]bool, len(values))
	for _, raw := range values {
		value, ok := raw.(string)
		if !ok || out[value] {
			t.Fatalf("invalid or duplicate string enum value %v", raw)
		}
		out[value] = true
	}
	return out
}

type remoteFrontendTemplateNode struct {
	LocalID   int
	Opcode    string
	Codec     string
	Bindings  []string
	ChildRole []string
}

type remoteFrontendTemplate struct {
	ProgramID     int
	ProgramSHA256 string
	Outcome       string
	CleanupMode   string
	ASTType       string
	Selector      string
	Nodes         []remoteFrontendTemplateNode
	RootLocalID   int
}

func parseRemoteFrontendTemplate(
	raw []byte,
	opcodes map[string]int,
) (remoteFrontendTemplate, error) {
	var decoded remoteFrontendTemplate
	offset := 0
	need := func(count int) ([]byte, error) {
		if count < 0 || offset+count > len(raw) {
			return nil, fmt.Errorf("truncated frontend template")
		}
		part := raw[offset : offset+count]
		offset += count
		return part, nil
	}
	readU16 := func() (int, error) {
		part, err := need(2)
		if err != nil {
			return 0, err
		}
		return int(binary.BigEndian.Uint16(part)), nil
	}
	readString := func() (string, error) {
		length, err := readU16()
		if err != nil {
			return "", err
		}
		part, err := need(length)
		if err != nil || !utf8.Valid(part) {
			return "", fmt.Errorf("invalid frontend template string")
		}
		return string(part), nil
	}
	magic, err := need(4)
	if err != nil || string(magic) != "F74P" {
		return decoded, fmt.Errorf("bad frontend template magic")
	}
	version, err := readU16()
	if err != nil || version != 1 {
		return decoded, fmt.Errorf("bad frontend template version")
	}
	decoded.ProgramID, err = readU16()
	if err != nil {
		return decoded, err
	}
	programDigest, err := need(sha256.Size)
	if err != nil {
		return decoded, err
	}
	decoded.ProgramSHA256 = hex.EncodeToString(programDigest)
	flags, err := need(2)
	if err != nil || flags[0] < 1 || flags[0] > 3 || flags[1] > 6 {
		return decoded, fmt.Errorf("bad frontend template outcome or cleanup")
	}
	outcomes := map[byte]string{1: "VALID_REMOTE", 2: "VALID_LOCAL_ONLY", 3: "INVALID"}
	cleanups := map[byte]string{
		0: "NONE", 1: "EXIT_TO_FUNCTION",
		2: "EXIT_TO_NEAREST_CATCH_OR_FUNCTION", 3: "EXIT_TO_NEAREST_LOOP",
		4: "EXIT_TO_NEAREST_LOOP_BODY", 5: "EXIT_ISLAND",
		6: "EXIT_TO_NEAREST_CATCH_OR_FUNCTION_ON_ERROR",
	}
	decoded.Outcome = outcomes[flags[0]]
	decoded.CleanupMode = cleanups[flags[1]]
	decoded.ASTType, err = readString()
	if err != nil {
		return decoded, err
	}
	decoded.Selector, err = readString()
	if err != nil {
		return decoded, err
	}
	nodeCount, err := readU16()
	if err != nil || nodeCount < 1 {
		return decoded, fmt.Errorf("bad frontend template node count")
	}
	opcodeNames := make(map[int]string, len(opcodes))
	for name, code := range opcodes {
		opcodeNames[code] = name
	}
	decoded.Nodes = make([]remoteFrontendTemplateNode, 0, nodeCount)
	for index := 0; index < nodeCount; index++ {
		localID, err := readU16()
		if err != nil || localID != index+1 {
			return decoded, fmt.Errorf("frontend template local IDs are not dense")
		}
		code, err := readU16()
		if err != nil || opcodeNames[code] == "" {
			return decoded, fmt.Errorf("frontend template opcode is invalid")
		}
		codec, err := readString()
		if err != nil {
			return decoded, err
		}
		bindings, err := readU16()
		if err != nil {
			return decoded, err
		}
		bindingRows := make([]string, 0, bindings)
		for ordinal := 0; ordinal < bindings; ordinal++ {
			value, err := readString()
			if err != nil {
				return decoded, err
			}
			bindingRows = append(bindingRows, value)
		}
		roles, err := readU16()
		if err != nil {
			return decoded, err
		}
		roleRows := make([]string, 0, roles)
		for ordinal := 0; ordinal < roles; ordinal++ {
			value, err := readString()
			if err != nil {
				return decoded, err
			}
			roleRows = append(roleRows, value)
		}
		decoded.Nodes = append(decoded.Nodes, remoteFrontendTemplateNode{
			LocalID:   localID,
			Opcode:    opcodeNames[code],
			Codec:     codec,
			Bindings:  bindingRows,
			ChildRole: roleRows,
		})
	}
	decoded.RootLocalID, err = readU16()
	if err != nil || decoded.RootLocalID < 1 ||
		decoded.RootLocalID > nodeCount || offset != len(raw) {
		return decoded, fmt.Errorf("bad frontend template root or trailing bytes")
	}
	return decoded, nil
}

func validateRemoteFrontendTemplateEqual(
	t *testing.T,
	decoded remoteFrontendTemplate,
	program map[string]any,
	binaryContract map[string]any,
) {
	t.Helper()
	digestMatches, err := remoteFrontendProgramDigestMatches(
		decoded,
		program,
		binaryContract,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !digestMatches {
		t.Fatal("frontend template full-program digest differs from its formal program")
	}
	cleanup := objectAt(t, program, "cleanup")
	if decoded.ProgramID != integerAt(t, program, "program_id") ||
		decoded.Outcome != program["outcome"] ||
		decoded.CleanupMode != cleanup["mode"] ||
		decoded.ASTType != program["ast_type"] ||
		decoded.Selector != program["selector_case"] ||
		decoded.RootLocalID != integerAt(t, program, "root_local_id") {
		t.Fatal("frontend template header differs from its formal program")
	}
	nodes := arrayAt(t, program, "nodes")
	if len(decoded.Nodes) != len(nodes) {
		t.Fatal("frontend template node count differs from its formal program")
	}
	for index, node := range decoded.Nodes {
		expected := nodes[index].(map[string]any)
		if node.LocalID != integerAt(t, expected, "local_id") ||
			node.Opcode != expected["opcode"] ||
			node.Codec != expected["immediate_codec"] ||
			!remoteStringSlicesEqual(
				node.Bindings,
				stringArrayAt(t, expected, "immediate_bindings"),
			) || !remoteStringSlicesEqual(
			node.ChildRole,
			stringArrayAt(t, expected, "child_roles"),
		) {
			t.Fatalf("frontend template node %d differs from its formal program", index)
		}
	}
}

func remoteFrontendProgramDigestMatches(
	decoded remoteFrontendTemplate,
	program map[string]any,
	binaryContract map[string]any,
) (bool, error) {
	domain, ok := binaryContract["program_digest_domain"].(string)
	if !ok || domain != "tetra.actor.remote-frontend-program.v1\x00" {
		return false, fmt.Errorf("invalid frontend program digest domain")
	}
	if binaryContract["program_digest_canonicalization"] !=
		"JSON_UTF8_SORTED_KEYS_COMPACT_INTEGER_V1" {
		return false, fmt.Errorf("invalid frontend program canonicalization")
	}
	canonical, err := json.Marshal(program)
	if err != nil {
		return false, fmt.Errorf("canonical frontend program: %w", err)
	}
	preimage := append([]byte(domain), canonical...)
	digest := sha256.Sum256(preimage)
	return decoded.ProgramSHA256 == hex.EncodeToString(digest[:]), nil
}

func remoteStringSlicesEqual(left, right []string) bool {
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

func decodeRemoteHexChunks(t *testing.T, raw any) []byte {
	t.Helper()
	rows, ok := raw.([]any)
	if !ok {
		t.Fatalf("hex chunks are %T, want array", raw)
	}
	var encoded strings.Builder
	for index, value := range rows {
		chunk, ok := value.(string)
		if !ok {
			t.Fatalf("hex chunk %d is %T", index, value)
		}
		encoded.WriteString(chunk)
	}
	decoded, err := hex.DecodeString(encoded.String())
	if err != nil {
		t.Fatalf("hex chunks: %v", err)
	}
	return decoded
}

func encodeRemoteGoldenTree(t *testing.T, tree map[string]any) []byte {
	t.Helper()
	resultDigest := decodeRemoteHexChunks(t, tree["result_type_digest_hex_chunks"])
	if len(resultDigest) != sha256.Size {
		t.Fatalf("result digest has %d bytes", len(resultDigest))
	}
	immediate := decodeRemoteHexChunks(t, tree["immediate_hex_chunks"])
	children := arrayAt(t, tree, "children")
	encoded := make([]byte, 0, 48+len(immediate))
	var fixed [4]byte
	var short [2]byte
	binary.BigEndian.PutUint16(short[:], uint16(integerAt(t, tree, "opcode")))
	encoded = append(encoded, short[:]...)
	encoded = append(encoded, resultDigest...)
	binary.BigEndian.PutUint32(fixed[:], uint32(integerAt(t, tree, "effect_bits")))
	encoded = append(encoded, fixed[:]...)
	encoded = append(encoded, byte(integerAt(t, tree, "ownership_mode")))
	encoded = append(encoded, byte(integerAt(t, tree, "immediate_kind")))
	binary.BigEndian.PutUint32(fixed[:], uint32(len(immediate)))
	encoded = append(encoded, fixed[:]...)
	encoded = append(encoded, immediate...)
	binary.BigEndian.PutUint32(fixed[:], uint32(len(children)))
	encoded = append(encoded, fixed[:]...)
	for _, raw := range children {
		encoded = append(encoded, encodeRemoteGoldenTree(t, raw.(map[string]any))...)
	}
	return encoded
}

func remoteDigestHex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func readRemoteJSON(t *testing.T, rel string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	var out map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return out
}

func objectAt(t *testing.T, object map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := object[key].(map[string]any)
	if !ok {
		t.Fatalf("%s is %T, want object", key, object[key])
	}
	return value
}

func arrayAt(t *testing.T, object map[string]any, key string) []any {
	t.Helper()
	value, ok := object[key].([]any)
	if !ok {
		t.Fatalf("%s is %T, want array", key, object[key])
	}
	return value
}

func integerAt(t *testing.T, object map[string]any, key string) int {
	t.Helper()
	number, ok := object[key].(json.Number)
	if !ok {
		t.Fatalf("%s is %T, want integer", key, object[key])
	}
	value, err := number.Int64()
	if err != nil {
		t.Fatalf("%s is not an integer: %v", key, err)
	}
	return int(value)
}

func stringArrayAt(t *testing.T, object map[string]any, key string) []string {
	t.Helper()
	values := arrayAt(t, object, key)
	out := make([]string, len(values))
	for index, value := range values {
		var ok bool
		out[index], ok = value.(string)
		if !ok {
			t.Fatalf("%s[%d] is %T, want string", key, index, value)
		}
	}
	return out
}

func remoteCausalPaths(t *testing.T, contract map[string]any) []string {
	t.Helper()
	prefixes := objectAt(t, contract, "path_prefixes")
	values := arrayAt(t, contract, "required_paths")
	out := make([]string, len(values))
	for index, value := range values {
		if path, ok := value.(string); ok {
			out[index] = path
			continue
		}
		row, ok := value.(map[string]any)
		if !ok || len(row) != 2 {
			t.Fatalf("required_paths[%d] is not a closed path row", index)
		}
		prefixID, prefixOK := row["prefix_id"].(string)
		leaf, leafOK := row["leaf"].(string)
		prefix, bound := prefixes[prefixID].(string)
		if !prefixOK || !leafOK || !bound || leaf == "" || strings.Contains(leaf, "/") {
			t.Fatalf("required_paths[%d] has invalid prefix or leaf", index)
		}
		out[index] = prefix + "/" + leaf
	}
	return out
}

func schemaRequires(schema map[string]any, name string) bool {
	required, ok := schema["required"].([]any)
	if !ok {
		return false
	}
	for _, raw := range required {
		if raw == name {
			return true
		}
	}
	return false
}

func containsString(values []string, want string) bool {
	index := sort.SearchStrings(values, want)
	if index < len(values) && values[index] == want {
		return true
	}
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func produceRemoteClosureArtifact(t *testing.T, contract map[string]any) []byte {
	t.Helper()
	headerBytes := integerAt(t, contract, "header_bytes")
	rowBytes := integerAt(t, contract, "directory_row_bytes")
	firstPayload := integerAt(t, contract, "first_payload_offset")
	tags := arrayAt(t, contract, "section_tags")
	payloads := make([][]byte, len(tags))
	total := firstPayload
	for index := range payloads {
		payloads[index] = make([]byte, 8)
		total += len(payloads[index])
	}
	raw := make([]byte, total)
	copy(raw[:8], []byte(contract["magic_ascii"].(string)))
	binary.BigEndian.PutUint32(raw[8:12], 1)
	binary.BigEndian.PutUint32(raw[12:16], 1)
	binary.BigEndian.PutUint32(raw[16:20], uint32(headerBytes))
	binary.BigEndian.PutUint32(raw[20:24], uint32(len(tags)))
	binary.BigEndian.PutUint64(raw[32:40], uint64(total))
	for offset := 40; offset < 168; offset += sha256.Size {
		copy(raw[offset:offset+sha256.Size], bytes.Repeat([]byte{byte(offset)}, 32))
	}

	payloadOffset := firstPayload
	for index, tagRaw := range tags {
		row := raw[headerBytes+index*rowBytes : headerBytes+(index+1)*rowBytes]
		tag := tagRaw.(map[string]any)
		binary.BigEndian.PutUint16(row[0:2], uint16(integerAt(t, tag, "tag")))
		binary.BigEndian.PutUint32(row[4:8], uint32(index))
		binary.BigEndian.PutUint64(row[8:16], uint64(payloadOffset))
		binary.BigEndian.PutUint64(row[16:24], uint64(len(payloads[index])))
		digest := sha256.Sum256(payloads[index])
		copy(row[32:64], digest[:])
		copy(raw[payloadOffset:], payloads[index])
		payloadOffset += len(payloads[index])
	}
	directory := raw[headerBytes:firstPayload]
	domain := strings.ReplaceAll(
		contract["directory_digest_domain"].(string), `\u0000`, "\x00")
	digest := sha256.Sum256(append([]byte(domain), directory...))
	copy(raw[168:200], digest[:])
	return raw
}

func parseRemoteClosureArtifact(contract map[string]any, raw []byte) error {
	headerBytes := jsonInt(contract["header_bytes"])
	rowBytes := jsonInt(contract["directory_row_bytes"])
	firstPayload := jsonInt(contract["first_payload_offset"])
	tags := contract["section_tags"].([]any)
	if len(raw) < firstPayload || string(raw[:8]) != contract["magic_ascii"] {
		return fmt.Errorf("bad header or magic")
	}
	if binary.BigEndian.Uint32(raw[8:12]) != 1 ||
		binary.BigEndian.Uint32(raw[12:16]) != 1 ||
		binary.BigEndian.Uint32(raw[16:20]) != uint32(headerBytes) ||
		binary.BigEndian.Uint32(raw[20:24]) != uint32(len(tags)) ||
		binary.BigEndian.Uint32(raw[24:28]) != 0 ||
		binary.BigEndian.Uint32(raw[28:32]) != 0 {
		return fmt.Errorf("bad fixed header field")
	}
	if binary.BigEndian.Uint64(raw[32:40]) != uint64(len(raw)) ||
		!allZero(raw[288:384]) {
		return fmt.Errorf("bad total or reserved tail")
	}
	directory := raw[headerBytes:firstPayload]
	domain := strings.ReplaceAll(
		contract["directory_digest_domain"].(string), `\u0000`, "\x00")
	directoryDigest := sha256.Sum256(append([]byte(domain), directory...))
	if !bytes.Equal(directoryDigest[:], raw[168:200]) {
		return fmt.Errorf("directory digest mismatch")
	}
	wantOffset := firstPayload
	for index, tagRaw := range tags {
		row := directory[index*rowBytes : (index+1)*rowBytes]
		tag := tagRaw.(map[string]any)
		if int(binary.BigEndian.Uint16(row[0:2])) != jsonInt(tag["tag"]) ||
			binary.BigEndian.Uint16(row[2:4]) != 0 ||
			int(binary.BigEndian.Uint32(row[4:8])) != index {
			return fmt.Errorf("bad directory identity at %d", index)
		}
		offset := int(binary.BigEndian.Uint64(row[8:16]))
		length := int(binary.BigEndian.Uint64(row[16:24]))
		if offset != wantOffset || length < 8 || offset+length > len(raw) {
			return fmt.Errorf("bad section extent at %d", index)
		}
		payload := raw[offset : offset+length]
		count := binary.BigEndian.Uint64(payload[:8])
		if count != binary.BigEndian.Uint64(row[24:32]) {
			return fmt.Errorf("record count mismatch at %d", index)
		}
		digest := sha256.Sum256(payload)
		if !bytes.Equal(digest[:], row[32:64]) {
			return fmt.Errorf("payload digest mismatch at %d", index)
		}
		wantOffset += length
	}
	if wantOffset != len(raw) {
		return fmt.Errorf("trailing artifact bytes")
	}
	return nil
}

func validRemoteRegistryInstance() map[string]any {
	digest := strings.Repeat("a", 64)
	entry := map[string]any{
		"entry_id":                           4096,
		"remote_spawn_safe":                  true,
		"entry_logical_digest":               digest,
		"state_schema_digest":                digest,
		"state_serializer_digest":            digest,
		"message_schema_digest":              digest,
		"runtime_config_digest":              digest,
		"capability_digest":                  digest,
		"executable_digest":                  digest,
		"actor_task_program_registry_digest": digest,
		"semantic_profile_digest":            digest,
		"max_encoded_bytes":                  65136,
		"max_decoded_owned_bytes":            65136,
	}
	entry["entry_contract_digest"] = remoteEntryContractDigest(entry)
	return map[string]any{
		"schema":                             "tetra.actor.generated-remote-entry-registry.v1",
		"schema_version":                     1,
		"target_id":                          1,
		"actor_task_program_registry_digest": digest,
		"semantic_profile_digest":            digest,
		"entry_count":                        1,
		"entries":                            []any{entry},
	}
}

func validateRemoteRegistryInstance(_ map[string]any, doc map[string]any) error {
	entries, ok := doc["entries"].([]any)
	if !ok || jsonInt(doc["entry_count"]) != len(entries) {
		return fmt.Errorf("entry count mismatch")
	}
	previous := 4095
	for _, raw := range entries {
		entry := raw.(map[string]any)
		id := jsonInt(entry["entry_id"])
		if id <= previous || id < 4096 || id > 8191 {
			return fmt.Errorf("entry IDs are not canonical")
		}
		previous = id
		if entry["actor_task_program_registry_digest"] !=
			doc["actor_task_program_registry_digest"] {
			return fmt.Errorf("program registry digest mismatch")
		}
		if entry["semantic_profile_digest"] != doc["semantic_profile_digest"] {
			return fmt.Errorf("semantic profile digest mismatch")
		}
		if entry["entry_contract_digest"] != remoteEntryContractDigest(entry) {
			return fmt.Errorf("entry contract digest mismatch")
		}
	}
	return nil
}

func remoteEntryContractDigest(entry map[string]any) string {
	preimage := []byte("tetra.actor.remote-entry.v1\x00")
	id := make([]byte, 4)
	binary.BigEndian.PutUint32(id, uint32(jsonInt(entry["entry_id"])))
	preimage = append(preimage, id...)
	for _, key := range []string{
		"entry_logical_digest",
		"state_schema_digest",
		"state_serializer_digest",
		"message_schema_digest",
		"runtime_config_digest",
		"capability_digest",
		"executable_digest",
		"actor_task_program_registry_digest",
	} {
		raw, _ := hex.DecodeString(entry[key].(string))
		preimage = append(preimage, raw...)
	}
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:])
}

func cloneRemoteRegistry(input map[string]any) map[string]any {
	out := cloneRemoteObject(input)
	entries := input["entries"].([]any)
	cloned := make([]any, len(entries))
	for index, entry := range entries {
		cloned[index] = cloneRemoteObject(entry.(map[string]any))
	}
	out["entries"] = cloned
	return out
}

func cloneRemoteObject(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func jsonInt(value any) int {
	switch number := value.(type) {
	case json.Number:
		parsed, _ := number.Int64()
		return int(parsed)
	case int:
		return number
	default:
		return -1
	}
}

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func remoteFileSHA256(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func parseRemoteImmediate(layout map[string]any, raw []byte) error {
	offset := 0
	values := map[string]int{}
	fields, ok := layout["fields"].([]any)
	if !ok {
		return fmt.Errorf("layout fields are not an array")
	}
	for _, fieldRaw := range fields {
		field := fieldRaw.(map[string]any)
		name := field["name"].(string)
		kind := field["type"].(string)
		value, next, err := parseRemoteImmediateField(kind, raw, offset, values)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		values[name] = value
		offset = next
	}
	if offset != len(raw) {
		return fmt.Errorf("%d trailing bytes", len(raw)-offset)
	}
	return nil
}

func parseRemoteImmediateField(
	kind string,
	raw []byte,
	offset int,
	values map[string]int,
) (int, int, error) {
	need := func(count int) ([]byte, error) {
		if count < 0 || offset < 0 || offset+count > len(raw) {
			return nil, fmt.Errorf("truncated %s", kind)
		}
		return raw[offset : offset+count], nil
	}
	switch kind {
	case "U8", "BOOL8":
		part, err := need(1)
		if err != nil {
			return 0, offset, err
		}
		if kind == "BOOL8" && part[0] > 1 {
			return 0, offset, fmt.Errorf("invalid boolean")
		}
		return int(part[0]), offset + 1, nil
	case "U16BE":
		part, err := need(2)
		if err != nil {
			return 0, offset, err
		}
		return int(binary.BigEndian.Uint16(part)), offset + 2, nil
	case "U32BE":
		part, err := need(4)
		if err != nil {
			return 0, offset, err
		}
		return int(binary.BigEndian.Uint32(part)), offset + 4, nil
	case "RAW32_NONZERO":
		part, err := need(32)
		if err != nil {
			return 0, offset, err
		}
		if allZero(part) {
			return 0, offset, fmt.Errorf("zero digest")
		}
		return 0, offset + 32, nil
	case "BYTES_U16BE":
		return parseRemoteLengthBytes(raw, offset, 2, false)
	case "BYTES_U32BE", "UTF8_BYTES_U32BE":
		return parseRemoteLengthBytes(raw, offset, 4, kind == "UTF8_BYTES_U32BE")
	case "PATTERN_V1_BYTES_U32BE":
		_, next, err := parseRemoteLengthBytes(raw, offset, 4, false)
		if err != nil {
			return 0, offset, err
		}
		length := int(binary.BigEndian.Uint32(raw[offset : offset+4]))
		pattern := raw[offset+4 : offset+4+length]
		patternEnd, err := parseRemotePattern(pattern, 0, 0)
		if err != nil || patternEnd != len(pattern) {
			return 0, offset, fmt.Errorf("invalid pattern")
		}
		return 0, next, nil
	case "OPTIONAL_CONTROL_TARGET:has_default":
		if values["has_default"] == 0 {
			return 0, offset, nil
		}
		if _, err := need(6); err != nil {
			return 0, offset, err
		}
		return 0, offset + 6, nil
	case "U32BE_VECTOR_U16_COUNT:type_argument_count":
		count := values["type_argument_count"]
		if _, err := need(count * 4); err != nil {
			return 0, offset, err
		}
		return count, offset + count*4, nil
	case "MATCH_ARM_VECTOR_U16_COUNT:arm_count":
		cursor := offset
		for index := 0; index < values["arm_count"]; index++ {
			_, next, err := parseRemoteLengthBytes(raw, cursor, 4, false)
			if err != nil {
				return 0, offset, err
			}
			length := int(binary.BigEndian.Uint32(raw[cursor : cursor+4]))
			pattern := raw[cursor+4 : cursor+4+length]
			patternEnd, err := parseRemotePattern(pattern, 0, 0)
			if err != nil || patternEnd != len(pattern) {
				return 0, offset, fmt.Errorf("invalid arm pattern %d", index)
			}
			cursor = next
			if cursor+7 > len(raw) || raw[cursor] > 1 {
				return 0, offset, fmt.Errorf("truncated arm %d", index)
			}
			cursor += 7
		}
		return values["arm_count"], cursor, nil
	default:
		return 0, offset, fmt.Errorf("unimplemented field type %q", kind)
	}
}

func parseRemoteLengthBytes(
	raw []byte,
	offset int,
	width int,
	requireUTF8 bool,
) (int, int, error) {
	if offset < 0 || offset+width > len(raw) {
		return 0, offset, fmt.Errorf("truncated length")
	}
	var length int
	if width == 2 {
		length = int(binary.BigEndian.Uint16(raw[offset : offset+2]))
	} else {
		length = int(binary.BigEndian.Uint32(raw[offset : offset+4]))
	}
	start := offset + width
	if length < 0 || start+length > len(raw) {
		return 0, offset, fmt.Errorf("truncated bytes")
	}
	if requireUTF8 && !utf8.Valid(raw[start:start+length]) {
		return 0, offset, fmt.Errorf("invalid UTF-8")
	}
	return length, start + length, nil
}

func parseRemotePattern(raw []byte, offset int, depth int) (int, error) {
	if depth > 64 || offset+4 > len(raw) {
		return offset, fmt.Errorf("truncated pattern")
	}
	kind := raw[offset]
	if raw[offset+1] != 0 {
		return offset, fmt.Errorf("pattern flags are nonzero")
	}
	children := int(binary.BigEndian.Uint16(raw[offset+2 : offset+4]))
	cursor := offset + 4
	switch kind {
	case 1:
	case 2, 7:
		cursor += 4
	case 3:
		if cursor+8 > len(raw) {
			return offset, fmt.Errorf("truncated integer pattern")
		}
		width := int(binary.BigEndian.Uint16(raw[cursor+4 : cursor+6]))
		valueBytes := int(binary.BigEndian.Uint16(raw[cursor+6 : cursor+8]))
		if width != 32 && width != 64 || valueBytes != width/8 {
			return offset, fmt.Errorf("invalid integer pattern width")
		}
		cursor += 8 + valueBytes
	case 4:
		cursor++
	case 5:
		if cursor >= len(raw) || raw[cursor] > 1 {
			return offset, fmt.Errorf("invalid NONE pattern discriminator")
		}
		if raw[cursor] == 1 {
			cursor += 5
		} else {
			cursor++
		}
	case 6:
		cursor += 12
	default:
		return offset, fmt.Errorf("unknown pattern kind")
	}
	if cursor > len(raw) {
		return offset, fmt.Errorf("truncated pattern body")
	}
	if kind <= 5 && children != 0 {
		return offset, fmt.Errorf("leaf pattern has children")
	}
	for index := 0; index < children; index++ {
		if cursor+4 > len(raw) {
			return offset, fmt.Errorf("truncated child length")
		}
		length := int(binary.BigEndian.Uint32(raw[cursor : cursor+4]))
		start := cursor + 4
		end := start + length
		if length < 4 || end > len(raw) {
			return offset, fmt.Errorf("invalid child extent")
		}
		childEnd, err := parseRemotePattern(raw[start:end], 0, depth+1)
		if err != nil {
			return offset, err
		}
		if childEnd != length {
			return offset, fmt.Errorf("pattern child has trailing bytes")
		}
		cursor = end
	}
	return cursor, nil
}
