package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/releasefixture"
	"tetra_language/tools/internal/seccompc"
)

func main() {
	if kernelInstallChildRequested(os.Args[1:]) {
		os.Exit(runKernelInstallChild(os.Args[1:]))
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "compile-seccomp-policy:", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) == 0 {
		return errors.New("usage: compile-seccomp-policy <compile|resolve|verify|finalize> [flags]")
	}
	switch arguments[0] {
	case "compile":
		return runCompile(arguments[1:])
	case "resolve":
		return runResolve(arguments[1:])
	case "verify":
		return runVerify(arguments[1:])
	case "finalize":
		return runFinalize(arguments[1:])
	default:
		return fmt.Errorf("unknown subcommand %q", arguments[0])
	}
}

func runCompile(arguments []string) error {
	flags := flag.NewFlagSet("compile", flag.ContinueOnError)
	templatePath := flags.String("template", "", "canonical SeccompPolicyTemplateV3")
	objectDir := flags.String("object-dir", "", "new 32-object output directory")
	receiptPath := flags.String("receipt", "", "new compiler receipt")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *templatePath == "" || *objectDir == "" || *receiptPath == "" {
		return errors.New("compile requires --template, --object-dir, and --receipt")
	}
	raw, err := readRegularNoFollow(*templatePath, seccompc.TemplateByteLimit)
	if err != nil {
		return err
	}
	schemaSHA, err := schemaDigest()
	if err != nil {
		return err
	}
	bundle, err := seccompc.Compile(raw, seccompc.CompileOptions{SchemaSHA256: schemaSHA})
	if err != nil {
		return err
	}
	receipt, err := compilerReceipt(bundle, compilerReceiptOptions{
		Status:       "COMPILED",
		EvidenceMode: "SYMBOLIC_COMPILE_ONLY",
		ResidualNonclaims: []string{
			"NO_FINAL_ELF_RESOLUTION", "NO_WRAPPER_CFG_OR_RTM_PROOF",
			"NO_TERMINAL_POINTED_CONTENT_PROOF", "NO_KERNEL_INSTALLATION",
			"NO_PRODUCT_IMAGE_CLAIM",
		},
	})
	if err != nil {
		return err
	}
	return publishCompileOutputs(*objectDir, *receiptPath, bundle, receipt)
}

func runVerify(arguments []string) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	templatePath := flags.String("template", "", "canonical SeccompPolicyTemplateV3")
	variantsText := flags.String("variants", "", "exact comma-separated variants")
	oraclePath := flags.String("oracle", "", "independent Python oracle")
	outDir := flags.String("out", "", "new verification output directory")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *templatePath == "" || *variantsText == "" || *oraclePath == "" ||
		*outDir == "" {
		return errors.New("verify requires --template, --variants, --oracle, and --out")
	}
	variants, err := parseVariants(*variantsText)
	if err != nil {
		return err
	}
	if len(variants) != 8 {
		return errors.New("verify requires variants exactly 0,1,2,3,4,5,6,7")
	}
	raw, err := readRegularNoFollow(*templatePath, seccompc.TemplateByteLimit)
	if err != nil {
		return err
	}
	template, _, err := seccompc.ParseTemplate(raw)
	if err != nil {
		return err
	}
	schemaSHA, err := schemaDigest()
	if err != nil {
		return err
	}
	first, err := seccompc.Compile(raw, seccompc.CompileOptions{SchemaSHA256: schemaSHA})
	if err != nil {
		return err
	}
	second, err := seccompc.Compile(raw, seccompc.CompileOptions{SchemaSHA256: schemaSHA})
	if err != nil {
		return err
	}
	if !bundlesEqual(first, second) {
		return errors.New("two clean compiler passes are not byte-identical")
	}
	if err := preflightAbsent(*outDir); err != nil {
		return err
	}
	parent := filepath.Dir(*outDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".seccomp-verify-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	objects := filepath.Join(stage, "objects")
	if err := writeObjectDirectory(objects, first); err != nil {
		return err
	}
	templateSnapshot := filepath.Join(stage, "template.json")
	if err := writeAndSync(templateSnapshot, raw, 0o644); err != nil {
		return err
	}
	resolvedDir := filepath.Join(stage, "resolved")
	if err := os.Mkdir(resolvedDir, 0o755); err != nil {
		return err
	}
	resolvedRoots := make([]string, 0, 8)
	finalProgramRoots := make(map[string][32]byte, seccompc.ProgramCount)
	for _, variant := range variants {
		policy, values, err := seccompc.BuildSyntheticResolvedPolicy(template, first, variant)
		if err != nil {
			return err
		}
		encoded, err := seccompc.MarshalCanonical(policy)
		if err != nil {
			return err
		}
		policyPath := filepath.Join(resolvedDir, fmt.Sprintf("variant-%d.json", variant))
		if err := writeAndSync(policyPath, encoded, 0o644); err != nil {
			return err
		}
		resolvedSHA := sha256.Sum256(encoded)
		resolvedRoots = append(resolvedRoots, hex.EncodeToString(resolvedSHA[:]))
		for _, artifact := range first.Programs {
			if artifact.Variant != variant {
				continue
			}
			_, finalSHA, err := seccompc.MaterializeProgram(artifact.Object, values)
			if err != nil {
				return fmt.Errorf("materialize %s: %w", artifact.Name, err)
			}
			finalProgramRoots[artifact.Name] = finalSHA
		}
	}
	oracleRaw, err := readRegularNoFollow(*oraclePath, 2<<20)
	if err != nil {
		return err
	}
	command := exec.Command(
		"python3", "-",
		"--object-dir", objects,
		"--resolved", resolvedDir,
		"--template", templateSnapshot,
		"--structural", "--semantic",
	)
	command.Stdin = bytes.NewReader(oracleRaw)
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"), "PYTHONHASHSEED=0", "PYTHONDONTWRITEBYTECODE=1",
		"LC_ALL=C", "LANG=C",
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("independent oracle: %w: %s", err, output)
	}
	oracleCanonical := bytes.TrimSuffix(output, []byte{'\n'})
	var oracleResult independentOracleResult
	if len(oracleCanonical) == len(output) ||
		strictjson.Decode(
			oracleCanonical, &oracleResult, strictjson.DefaultLimits(),
		) != nil {
		return errors.New("independent oracle output is not one canonical JSON line")
	}
	reencodedOracle, err := seccompc.MarshalCanonical(oracleResult)
	if err != nil || !bytes.Equal(reencodedOracle, oracleCanonical) ||
		oracleResult.Status != "PASS" {
		return errors.New("independent oracle output is not canonical PASS evidence")
	}
	if !oracleResult.hasFullCampaign() {
		return errIncompleteCampaign
	}
	mutationCount, mutationRoot, err := mutationCampaign(first)
	if err != nil {
		return err
	}
	receipt, err := compilerReceipt(first, compilerReceiptOptions{
		Status:       "SYMBOLIC_PASS",
		EvidenceMode: "SYNTHETIC_RESOLUTION_NO_KERNEL",
		ResidualNonclaims: []string{
			"NO_FINAL_ELF_RESOLUTION", "NO_WRAPPER_CFG_OR_RTM_PROOF",
			"NO_TERMINAL_POINTED_CONTENT_PROOF", "NO_KERNEL_INSTALLATION",
			"NO_PRODUCT_IMAGE_CLAIM",
		},
		FinalProgramSHA256:   finalProgramRoots,
		ResolvedPolicySHA256: resolvedRoots,
		IndependentOracleSHA: sha256.Sum256(oracleCanonical),
		OracleResult:         &oracleResult,
		MutationCount:        mutationCount,
		MutationRoot:         mutationRoot,
	})
	if err != nil {
		return err
	}
	if err := writeAndSync(filepath.Join(stage, "verify-receipt.json"), receipt, 0o644); err != nil {
		return err
	}
	if err := syncDirectory(resolvedDir); err != nil {
		return err
	}
	if err := syncDirectory(stage); err != nil {
		return err
	}
	if err := renameNoReplace(stage, *outDir); err != nil {
		return err
	}
	return syncDirectory(parent)
}

func runResolve(arguments []string) error {
	flags := flag.NewFlagSet("resolve", flag.ContinueOnError)
	templatePath := flags.String("template", "", "canonical SeccompPolicyTemplateV3")
	manifestPath := flags.String("callsite-manifest", "", "closed control-seal callsite manifest")
	objectDir := flags.String("object-dir", "", "exact 32-object directory")
	outputDir := flags.String("output-dir", "", "new resolved-policy directory")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *templatePath == "" || *manifestPath == "" || *objectDir == "" ||
		*outputDir == "" {
		return errors.New(
			"resolve requires --template, --callsite-manifest, --object-dir, and --output-dir",
		)
	}
	templateRaw, err := readRegularNoFollow(*templatePath, seccompc.TemplateByteLimit)
	if err != nil {
		return err
	}
	template, _, err := seccompc.ParseTemplate(templateRaw)
	if err != nil {
		return err
	}
	schemaSHA, err := schemaDigest()
	if err != nil {
		return err
	}
	bundle, err := seccompc.Compile(templateRaw, seccompc.CompileOptions{SchemaSHA256: schemaSHA})
	if err != nil {
		return err
	}
	if err := verifyObjectDirectory(*objectDir, bundle); err != nil {
		return err
	}
	manifestRaw, err := readRegularNoFollow(*manifestPath, seccompc.ResolvedByteLimit)
	if err != nil {
		return err
	}
	manifest, _, err := seccompc.ParseCallsiteManifest(manifestRaw)
	if err != nil {
		return err
	}
	if manifest.CompilerProjectionSHA256 != hex.EncodeToString(bundle.ProjectionSHA256[:]) {
		return errors.New("callsite manifest root mismatch")
	}
	elfSetSHA := manifest.Roles[0].ELFOwner.ELFSetSHA256
	for index, role := range manifest.Roles[1:] {
		if role.ELFOwner.ELFSetSHA256 != elfSetSHA {
			return fmt.Errorf("manifest role %d uses a different final ELF set", index+1)
		}
	}
	if err := preflightAbsent(*outputDir); err != nil {
		return err
	}
	parent := filepath.Dir(*outputDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".seccomp-resolve-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	wantRoles := []string{"candidate", "worker", "controller"}
	wantVariants := []uint8{5, 6, 7}
	wantSelected := []string{"C5_R2", "C6_W2", "C7_R2"}
	fileNames := []string{
		"control-seal-seccomp-candidate-resolved-policy.v3.json",
		"control-seal-seccomp-worker-resolved-policy.v3.json",
		"control-seal-seccomp-controller-resolved-policy.v3.json",
	}
	for index, role := range manifest.Roles {
		if role.Role != wantRoles[index] || role.Variant != wantVariants[index] ||
			role.SelectedProgram != wantSelected[index] {
			return fmt.Errorf("manifest role %d order/selection mismatch", index)
		}
		policy, err := resolveManifestRole(template, bundle, role)
		if err != nil {
			return err
		}
		encoded, err := seccompc.MarshalCanonical(policy)
		if err != nil {
			return err
		}
		if err := writeAndSync(filepath.Join(stage, fileNames[index]), encoded, 0o644); err != nil {
			return err
		}
	}
	if err := syncDirectory(stage); err != nil {
		return err
	}
	if err := renameNoReplace(stage, *outputDir); err != nil {
		return err
	}
	return syncDirectory(parent)
}

func resolveManifestRole(
	template *seccompc.Template,
	bundle *seccompc.Bundle,
	role seccompc.ManifestRole,
) (*seccompc.ResolvedPolicy, error) {
	elfRaw, err := readRegularNoFollow(role.ELFOwner.Path, 1<<30)
	if err != nil {
		return nil, err
	}
	return seccompc.ResolveManifestRoleBytes(template, bundle, role, elfRaw)
}

type independentOracleResult struct {
	Schema                            string `json:"schema"`
	ObjectCount                       int    `json:"object_count"`
	StructuralRoot                    string `json:"structural_root"`
	ResolvedPolicyCount               int    `json:"resolved_policy_count"`
	MaterializedProgramCount          int    `json:"materialized_program_count"`
	MaterializedRoot                  string `json:"materialized_root"`
	SlotTailRoot                      string `json:"slot_tail_root"`
	ExhaustiveProjectedRowsPerProgram int    `json:"exhaustive_projected_rows_per_program"`
	ExhaustiveProjectedRoot           string `json:"exhaustive_projected_root"`
	DifferentialRecordsPerProgram     int    `json:"differential_records_per_program"`
	DifferentialRoot                  string `json:"differential_root"`
	Status                            string `json:"status"`
}

var errIncompleteCampaign = errors.New(
	"symbolic verification receipt lacks a complete bounded campaign",
)

func (result independentOracleResult) hasFullCampaign() bool {
	return result.ObjectCount == seccompc.ProgramCount &&
		result.MaterializedProgramCount == seccompc.ProgramCount &&
		result.ExhaustiveProjectedRowsPerProgram == 65_536 &&
		result.DifferentialRecordsPerProgram == 1_048_576
}

type compilerReceiptOptions struct {
	Status               string
	EvidenceMode         string
	ResidualNonclaims    []string
	FinalProgramSHA256   map[string][32]byte
	ResolvedPolicySHA256 []string
	IndependentOracleSHA [32]byte
	OracleResult         *independentOracleResult
	MutationCount        int
	MutationRoot         [32]byte
	Production           *compilerProductionEvidence
}

type compilerProductionEvidence struct {
	CallsiteManifestSHA256  [32]byte
	FinalELFSetSHA256       [32]byte
	InstalledProgramSHA256  []string
	KernelReceiptSHA256     [32]byte
	NegativeCampaignSHA256  [32]byte
	KernelInstallationCount int
}

type compilerRuntimeIdentity struct {
	GitHead                  string
	GitTreeState             string
	GitStatusSHA256          [32]byte
	CompilerSourceSHA256     [32]byte
	CompilerExecutableSHA256 [32]byte
	OracleSourceSHA256       [32]byte
	OracleExecutableSHA256   [32]byte
}

func compilerReceipt(bundle *seccompc.Bundle, options compilerReceiptOptions) ([]byte, error) {
	if options.Status != "COMPILED" && options.Status != "SYMBOLIC_PASS" &&
		options.Status != "PASS" {
		return nil, fmt.Errorf("unsupported compiler receipt status %q", options.Status)
	}
	if options.EvidenceMode == "" || len(options.ResidualNonclaims) == 0 {
		return nil, errors.New(
			"compiler receipt requires explicit evidence mode and residual nonclaims",
		)
	}
	template, _, err := seccompc.ParseTemplate(bundle.CanonicalTemplate)
	if err != nil {
		return nil, fmt.Errorf("reparse compiler receipt template: %w", err)
	}
	identity, err := collectCompilerRuntimeIdentity()
	if err != nil {
		return nil, err
	}
	if options.Status == "PASS" && identity.GitTreeState != "CLEAN" {
		return nil, errors.New("production compiler receipt requires a clean Git tree")
	}
	programs := make([]map[string]any, 0, len(bundle.Programs))
	for _, artifact := range bundle.Programs {
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			return nil, err
		}
		row := map[string]any{
			"name":                    artifact.Name,
			"variant":                 artifact.Variant,
			"kind":                    artifact.Kind,
			"profile":                 artifact.Profile,
			"terminal_count":          artifact.TerminalCount,
			"instruction_count":       object.Header.InstructionCount,
			"relocation_count":        object.Header.RelocationCount,
			"semantic_ir_sha256":      hex.EncodeToString(artifact.SemanticIRSHA256[:]),
			"relocation_table_sha256": hex.EncodeToString(object.Header.RelocationTableSHA256[:]),
			"object_sha256":           hex.EncodeToString(artifact.ObjectSHA256[:]),
		}
		if len(options.FinalProgramSHA256) != 0 {
			finalSHA, ok := options.FinalProgramSHA256[artifact.Name]
			if !ok {
				return nil, fmt.Errorf("missing final program digest for %s", artifact.Name)
			}
			row["final_program_sha256"] = hex.EncodeToString(finalSHA[:])
		}
		programs = append(programs, row)
	}
	if len(options.FinalProgramSHA256) != 0 &&
		len(options.FinalProgramSHA256) != seccompc.ProgramCount {
		return nil, errors.New("final program digest inventory is not exactly 32")
	}
	objectRoot, err := receiptProgramRoot(
		"tetra.seccomp.object-inventory.v2\x00",
		bundle,
		func(artifact seccompc.ProgramArtifact, object *seccompc.ProgramObject) []byte {
			return artifact.ObjectSHA256[:]
		},
	)
	if err != nil {
		return nil, err
	}
	semanticRoot, err := receiptProgramRoot(
		"tetra.seccomp.semantic-ir-inventory.v2\x00",
		bundle,
		func(artifact seccompc.ProgramArtifact, object *seccompc.ProgramObject) []byte {
			return artifact.SemanticIRSHA256[:]
		},
	)
	if err != nil {
		return nil, err
	}
	sourceRoots, err := controlSourceRoots(template)
	if err != nil {
		return nil, err
	}
	subsetRoot, err := templateProjectionRoot("tetra.seccomp.subset-proof.v2\x00", template, false)
	if err != nil {
		return nil, err
	}
	roleRoot, err := templateProjectionRoot(
		"tetra.seccomp.role-disjointness-proof.v2\x00",
		template,
		true,
	)
	if err != nil {
		return nil, err
	}
	receipt := map[string]any{
		"schema":                         "tetra.seccomp.compiler-contract.v2",
		"abi":                            2,
		"decision":                       "ADR-SECCOMP-COMPILER-V2",
		"target":                         seccompc.Target,
		"git_head":                       identity.GitHead,
		"git_tree_state":                 identity.GitTreeState,
		"git_status_sha256":              hex.EncodeToString(identity.GitStatusSHA256[:]),
		"schema_sha256":                  hex.EncodeToString(bundle.SchemaSHA256[:]),
		"policy_template_sha256":         hex.EncodeToString(bundle.TemplateSHA256[:]),
		"linux_uapi_sha256":              hex.EncodeToString(bundle.LinuxUAPISHA256[:]),
		"compiler_source_sha256":         hex.EncodeToString(identity.CompilerSourceSHA256[:]),
		"compiler_executable_sha256":     hex.EncodeToString(identity.CompilerExecutableSHA256[:]),
		"oracle_source_sha256":           hex.EncodeToString(identity.OracleSourceSHA256[:]),
		"oracle_executable_sha256":       hex.EncodeToString(identity.OracleExecutableSHA256[:]),
		"compiler_projection_sha256":     hex.EncodeToString(bundle.ProjectionSHA256[:]),
		"object_inventory_sha256":        hex.EncodeToString(objectRoot[:]),
		"semantic_ir_inventory_sha256":   hex.EncodeToString(semanticRoot[:]),
		"control_source_sha256":          sourceRoots,
		"subset_proof_sha256":            subsetRoot,
		"role_disjointness_proof_sha256": roleRoot,
		"program_count":                  len(programs),
		"programs":                       programs,
		"selected_programs":              []string{"C5_R2", "C6_W2", "C7_R2"},
		"evidence_mode":                  options.EvidenceMode,
		"residual_nonclaims":             append([]string(nil), options.ResidualNonclaims...),
		"status":                         options.Status,
	}
	if options.OracleResult != nil {
		oracle := options.OracleResult
		for label, value := range map[string]string{
			"structural_root": oracle.StructuralRoot, "materialized_root": oracle.MaterializedRoot,
			"slot_tail_root":            oracle.SlotTailRoot,
			"exhaustive_projected_root": oracle.ExhaustiveProjectedRoot,
			"differential_root":         oracle.DifferentialRoot,
		} {
			if _, err := hex.DecodeString(value); err != nil || len(value) != 64 {
				return nil, fmt.Errorf("oracle %s is not SHA-256", label)
			}
		}
		if !oracle.hasFullCampaign() ||
			options.MutationCount <= 0 ||
			options.MutationRoot == ([32]byte{}) ||
			options.IndependentOracleSHA == ([32]byte{}) {
			return nil, errIncompleteCampaign
		}
		bundleRoot, err := programBundleRoot(bundle, options.FinalProgramSHA256, identity)
		if err != nil {
			return nil, err
		}
		receipt["resolved_policy_sha256"] = append([]string(nil), options.ResolvedPolicySHA256...)
		receipt["program_bundle_sha256"] = hex.EncodeToString(bundleRoot[:])
		receipt["independent_oracle_sha256"] = hex.EncodeToString(options.IndependentOracleSHA[:])
		receipt["structural_proof_sha256"] = oracle.StructuralRoot
		receipt["semantic_proof_sha256"] = oracle.MaterializedRoot
		receipt["slot_tail_proof_sha256"] = oracle.SlotTailRoot
		receipt["exhaustive_projected_proof_sha256"] = oracle.ExhaustiveProjectedRoot
		receipt["differential_proof_sha256"] = oracle.DifferentialRoot
		receipt["mutation_proof_sha256"] = hex.EncodeToString(options.MutationRoot[:])
		receipt["mutation_count"] = options.MutationCount
		receipt["exhaustive_projected_rows_per_program"] = oracle.ExhaustiveProjectedRowsPerProgram
		receipt["differential_records_per_program"] = oracle.DifferentialRecordsPerProgram
	}
	if options.Status == "PASS" {
		production := options.Production
		if production == nil || options.EvidenceMode != "REAL_PINNED_KERNEL" ||
			!equalStrings(options.ResidualNonclaims, []string{"NO_PRODUCT_IMAGE_CLAIM"}) ||
			options.OracleResult == nil || len(options.ResolvedPolicySHA256) != 3 ||
			len(production.InstalledProgramSHA256) != 3 ||
			production.KernelInstallationCount != seccompc.ProgramCount ||
			production.CallsiteManifestSHA256 == ([32]byte{}) ||
			production.FinalELFSetSHA256 == ([32]byte{}) ||
			production.KernelReceiptSHA256 == ([32]byte{}) ||
			production.NegativeCampaignSHA256 == ([32]byte{}) {
			return nil, errors.New("production compiler receipt lacks exact real-kernel evidence")
		}
		selected := []string{"C5_R2", "C6_W2", "C7_R2"}
		for index, name := range selected {
			want, ok := options.FinalProgramSHA256[name]
			if !ok || production.InstalledProgramSHA256[index] != hex.EncodeToString(want[:]) {
				return nil, fmt.Errorf("installed program root mismatch for %s", name)
			}
		}
		receipt["callsite_manifest_sha256"] = hex.EncodeToString(
			production.CallsiteManifestSHA256[:],
		)
		receipt["final_elf_set_sha256"] = hex.EncodeToString(production.FinalELFSetSHA256[:])
		receipt["installed_program_sha256"] = append(
			[]string(nil),
			production.InstalledProgramSHA256...)
		receipt["kernel_receipt_sha256"] = hex.EncodeToString(production.KernelReceiptSHA256[:])
		receipt["negative_campaign_sha256"] = hex.EncodeToString(
			production.NegativeCampaignSHA256[:],
		)
		receipt["kernel_installation_count"] = production.KernelInstallationCount
	} else if options.Production != nil {
		return nil, errors.New("non-production compiler receipt contains production evidence")
	}
	return seccompc.MarshalCanonical(receipt)
}

func equalStrings(left, right []string) bool {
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

func cloneResolvedSources(sources []seccompc.ResolvedSource) []seccompc.ResolvedSource {
	cloned := make([]seccompc.ResolvedSource, len(sources))
	for index, source := range sources {
		cloned[index] = seccompc.ResolvedSource{
			ID:   source.ID,
			Rows: make([][]string, len(source.Rows)),
		}
		for row := range source.Rows {
			cloned[index].Rows[row] = append([]string(nil), source.Rows[row]...)
		}
	}
	return cloned
}

func collectCompilerRuntimeIdentity() (compilerRuntimeIdentity, error) {
	headOutput, err := exec.Command("git", "rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("resolve compiler Git HEAD: %w", err)
	}
	head := strings.TrimSpace(string(headOutput))
	if len(head) != 40 || strings.ToLower(head) != head {
		return compilerRuntimeIdentity{}, errors.New("compiler Git HEAD is not canonical SHA-1")
	}
	if _, err := hex.DecodeString(head); err != nil {
		return compilerRuntimeIdentity{}, errors.New("compiler Git HEAD is not hexadecimal")
	}
	statusOutput, err := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=normal").
		Output()
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("resolve compiler Git tree state: %w", err)
	}
	treeState := "CLEAN"
	if len(statusOutput) != 0 {
		treeState = "DIRTY"
	}
	compilerSource, err := hashSourceTree(
		"tools/internal/seccompc",
		"tools/scriptstest/release_v10/testdata/compile-seccomp-policy",
	)
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("hash compiler source closure: %w", err)
	}
	compilerExecutable, err := os.Executable()
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("resolve compiler executable: %w", err)
	}
	compilerExecutable, err = filepath.EvalSymlinks(compilerExecutable)
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf(
			"resolve compiler executable symlinks: %w",
			err,
		)
	}
	compilerRaw, err := readRegularNoFollow(compilerExecutable, 256<<20)
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("hash compiler executable: %w", err)
	}
	oracleRaw, err := readRegularNoFollow(
		"scripts/release/verify-seccomp-program-v2.py",
		2<<20,
	)
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("hash oracle source: %w", err)
	}
	oracleExecutable, err := exec.LookPath("python3")
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("resolve oracle executable: %w", err)
	}
	oracleExecutable, err = filepath.EvalSymlinks(oracleExecutable)
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("resolve oracle executable symlinks: %w", err)
	}
	oracleExecutableRaw, err := readRegularNoFollow(oracleExecutable, 256<<20)
	if err != nil {
		return compilerRuntimeIdentity{}, fmt.Errorf("hash oracle executable: %w", err)
	}
	return compilerRuntimeIdentity{
		GitHead:                  head,
		GitTreeState:             treeState,
		GitStatusSHA256:          sha256.Sum256(statusOutput),
		CompilerSourceSHA256:     compilerSource,
		CompilerExecutableSHA256: sha256.Sum256(compilerRaw),
		OracleSourceSHA256:       sha256.Sum256(oracleRaw),
		OracleExecutableSHA256:   sha256.Sum256(oracleExecutableRaw),
	}, nil
}

func hashSourceTree(roots ...string) ([32]byte, error) {
	files := make([]string, 0)
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("source closure contains symlink %s", path)
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("source closure contains non-regular path %s", path)
			}
			files = append(files, filepath.ToSlash(path))
			return nil
		})
		if err != nil {
			return [32]byte{}, err
		}
	}
	sort.Strings(files)
	digest := sha256.New()
	digest.Write([]byte("tetra.seccomp.compiler-source-tree.v2\x00"))
	for _, path := range files {
		raw, err := readRegularNoFollow(filepath.FromSlash(path), 16<<20)
		if err != nil {
			return [32]byte{}, err
		}
		writeU32BE(digest, uint32(len(path)))
		digest.Write([]byte(path))
		writeU64BE(digest, uint64(len(raw)))
		fileSHA := sha256.Sum256(raw)
		digest.Write(fileSHA[:])
	}
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result, nil
}

func receiptProgramRoot(
	domain string,
	bundle *seccompc.Bundle,
	value func(seccompc.ProgramArtifact, *seccompc.ProgramObject) []byte,
) ([32]byte, error) {
	digest := sha256.New()
	digest.Write([]byte(domain))
	for _, artifact := range bundle.Programs {
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			return [32]byte{}, fmt.Errorf("reparse receipt object %s: %w", artifact.Name, err)
		}
		digest.Write([]byte(artifact.Name))
		digest.Write([]byte{0})
		digest.Write(value(artifact, object))
	}
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result, nil
}

func controlSourceRoots(template *seccompc.Template) (map[string]string, error) {
	result := make(map[string]string, 3)
	for variant := uint8(5); variant <= 7; variant++ {
		rows := make([]seccompc.Source, 0)
		for _, source := range template.Sources {
			if source.CardinalityByVariant[variant] != 0 {
				rows = append(rows, source)
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
		encoded, err := seccompc.MarshalCanonical(rows)
		if err != nil {
			return nil, err
		}
		digest := sha256.New()
		digest.Write([]byte(fmt.Sprintf("tetra.seccomp.control-source.C%d.v2\x00", variant)))
		digest.Write(encoded)
		result[fmt.Sprintf("C%d", variant)] = hex.EncodeToString(digest.Sum(nil))
	}
	return result, nil
}

func templateProjectionRoot(
	domain string,
	template *seccompc.Template,
	roleOnly bool,
) (string, error) {
	projection := map[string]any{"programs": template.Programs}
	if roleOnly {
		callsites := make([]seccompc.Callsite, 0)
		sources := make([]seccompc.Source, 0)
		rules := make([]seccompc.Rule, 0)
		for _, row := range template.Callsites {
			if row.Role == "CANDIDATE" || row.Role == "WORKER" || row.Role == "CONTROLLER" {
				callsites = append(callsites, row)
			}
		}
		for _, row := range template.Sources {
			if row.Role == "CANDIDATE" || row.Role == "WORKER" || row.Role == "CONTROLLER" {
				sources = append(sources, row)
			}
		}
		for _, row := range template.Rules {
			if row.Role == "CANDIDATE" || row.Role == "WORKER" || row.Role == "CONTROLLER" {
				rules = append(rules, row)
			}
		}
		projection = map[string]any{"callsites": callsites, "sources": sources, "rules": rules}
	}
	encoded, err := seccompc.MarshalCanonical(projection)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	digest.Write([]byte(domain))
	digest.Write(encoded)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func programBundleRoot(
	bundle *seccompc.Bundle,
	finalPrograms map[string][32]byte,
	identity compilerRuntimeIdentity,
) ([32]byte, error) {
	if len(finalPrograms) != seccompc.ProgramCount {
		return [32]byte{}, errors.New("program-bundle root requires exactly 32 final programs")
	}
	digest := sha256.New()
	digest.Write([]byte("tetra.seccomp.program-bundle.v2\x00"))
	digest.Write(bundle.SchemaSHA256[:])
	digest.Write(bundle.TemplateSHA256[:])
	digest.Write(identity.CompilerExecutableSHA256[:])
	digest.Write(identity.OracleExecutableSHA256[:])
	digest.Write(bundle.LinuxUAPISHA256[:])
	writeU32BE(digest, seccompc.ProgramCount)
	for _, artifact := range bundle.Programs {
		object, err := seccompc.ParseProgramObject(artifact.Object)
		if err != nil {
			return [32]byte{}, err
		}
		kind, ok := map[string]uint8{
			"B0": 0, "C1": 1, "W2": 2, "R2": 3, "H0": 4, "H1": 5, "H2": 6, "H3": 7,
		}[artifact.Kind]
		if !ok {
			return [32]byte{}, fmt.Errorf("unknown program kind %s", artifact.Kind)
		}
		profile, ok := map[string]uint8{
			"NORMAL_TWO_TERMINAL": 0, "HOST_H3_THREE_TERMINAL": 1, "UNUSED_KILL_ONLY": 2,
		}[artifact.Profile]
		if !ok {
			return [32]byte{}, fmt.Errorf("unknown program profile %s", artifact.Profile)
		}
		finalSHA, ok := finalPrograms[artifact.Name]
		if !ok {
			return [32]byte{}, fmt.Errorf("missing final program %s", artifact.Name)
		}
		digest.Write([]byte{kind, artifact.Variant, profile, artifact.TerminalCount})
		writeU32BE(digest, object.Header.InstructionCount)
		digest.Write(artifact.SemanticIRSHA256[:])
		digest.Write(object.Header.RelocationTableSHA256[:])
		digest.Write(finalSHA[:])
	}
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result, nil
}

func writeU32BE(writer io.Writer, value uint32) {
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], value)
	_, _ = writer.Write(raw[:])
}

func writeU64BE(writer io.Writer, value uint64) {
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], value)
	_, _ = writer.Write(raw[:])
}

func publishCompileOutputs(
	objectDestination, receiptDestination string,
	bundle *seccompc.Bundle,
	receipt []byte,
) (resultErr error) {
	if err := preflightAbsent(objectDestination); err != nil {
		return err
	}
	if err := preflightAbsent(receiptDestination); err != nil {
		return err
	}
	objectParent := filepath.Dir(objectDestination)
	receiptParent := filepath.Dir(receiptDestination)
	for _, parent := range []string{objectParent, receiptParent} {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	objectStage, err := os.MkdirTemp(objectParent, ".seccomp-objects-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(objectStage)
	if err := writeObjectDirectory(objectStage, bundle); err != nil {
		return err
	}
	receiptFile, err := os.CreateTemp(receiptParent, ".seccomp-receipt-stage-")
	if err != nil {
		return err
	}
	receiptStage := receiptFile.Name()
	defer os.Remove(receiptStage)
	if err := receiptFile.Chmod(0o644); err != nil {
		receiptFile.Close()
		return err
	}
	if _, err := receiptFile.Write(receipt); err != nil {
		receiptFile.Close()
		return err
	}
	if err := receiptFile.Sync(); err != nil {
		receiptFile.Close()
		return err
	}
	if err := receiptFile.Close(); err != nil {
		return err
	}
	if err := preflightAbsent(objectDestination); err != nil {
		return err
	}
	if err := preflightAbsent(receiptDestination); err != nil {
		return err
	}
	objectPublished := false
	receiptPublished := false
	objectIdentity, err := os.Lstat(objectStage)
	if err != nil {
		return err
	}
	receiptIdentity, err := os.Lstat(receiptStage)
	if err != nil {
		return err
	}
	defer func() {
		if resultErr == nil {
			return
		}
		var rollbackErrors []error
		if receiptPublished {
			rollbackErrors = append(
				rollbackErrors,
				removeOwnedPublishedPath(receiptDestination, receiptIdentity, false),
			)
		}
		if objectPublished {
			rollbackErrors = append(
				rollbackErrors,
				removeOwnedPublishedPath(objectDestination, objectIdentity, true),
			)
		}
		for _, parent := range uniqueStrings([]string{objectParent, receiptParent}) {
			rollbackErrors = append(rollbackErrors, syncDirectory(parent))
		}
		for _, rollbackErr := range rollbackErrors {
			if rollbackErr != nil {
				resultErr = errors.Join(
					resultErr,
					fmt.Errorf("rollback compile publication: %w", rollbackErr),
				)
			}
		}
	}()
	if err := renameNoReplace(objectStage, objectDestination); err != nil {
		return err
	}
	objectPublished = true
	if err := renameNoReplace(receiptStage, receiptDestination); err != nil {
		return err
	}
	receiptPublished = true
	for _, parent := range uniqueStrings([]string{objectParent, receiptParent}) {
		if err := syncDirectory(parent); err != nil {
			return err
		}
	}
	return nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func writeObjectDirectory(directory string, bundle *seccompc.Bundle) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	if len(bundle.Programs) != seccompc.ProgramCount {
		return errors.New("bundle does not contain exactly 32 objects")
	}
	for _, artifact := range bundle.Programs {
		path := filepath.Join(directory, artifact.Name+".tscbpf2")
		if err := writeAndSync(path, artifact.Object, 0o644); err != nil {
			return err
		}
	}
	return syncDirectory(directory)
}

func verifyObjectDirectory(directory string, bundle *seccompc.Bundle) error {
	descriptor, err := syscall.Open(
		directory,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_DIRECTORY,
		0,
	)
	if err != nil {
		return err
	}
	directoryFile := os.NewFile(uintptr(descriptor), directory)
	if directoryFile == nil {
		_ = syscall.Close(descriptor)
		return fmt.Errorf("open object directory snapshot %s", directory)
	}
	defer directoryFile.Close()
	info, err := directoryFile.Stat()
	if err != nil || !info.IsDir() {
		return fmt.Errorf("object directory is not an exact directory: %s", directory)
	}
	entries, err := directoryFile.ReadDir(-1)
	if err != nil {
		return err
	}
	if len(entries) != seccompc.ProgramCount {
		return fmt.Errorf("object directory has %d entries, want 32", len(entries))
	}
	expected := make(map[string][32]byte, len(bundle.Programs))
	for _, artifact := range bundle.Programs {
		expected[artifact.Name+".tscbpf2"] = artifact.ObjectSHA256
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return fmt.Errorf("object directory entry %s is not a regular file", entry.Name())
		}
		want, ok := expected[entry.Name()]
		if !ok {
			return fmt.Errorf("unexpected object %s", entry.Name())
		}
		childDescriptor, err := syscall.Openat(
			descriptor,
			entry.Name(),
			syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
			0,
		)
		if err != nil {
			return fmt.Errorf("open object %s from immutable directory: %w", entry.Name(), err)
		}
		child := os.NewFile(uintptr(childDescriptor), filepath.Join(directory, entry.Name()))
		if child == nil {
			_ = syscall.Close(childDescriptor)
			return fmt.Errorf("open object snapshot %s", entry.Name())
		}
		raw, err := readOpenedRegular(
			child,
			filepath.Join(directory, entry.Name()),
			int(seccompc.ObjectByteLimit),
		)
		closeErr := child.Close()
		if err == nil && closeErr != nil {
			err = closeErr
		}
		if err != nil || sha256.Sum256(raw) != want {
			return fmt.Errorf("object %s digest mismatch", entry.Name())
		}
	}
	finalEntries, err := readDirectoryEntriesAt(descriptor, directory)
	if err != nil {
		return err
	}
	if len(finalEntries) != len(expected) {
		return errors.New("object directory changed during immutable snapshot")
	}
	for _, entry := range finalEntries {
		if _, ok := expected[entry.Name()]; !ok || entry.Type()&os.ModeSymlink != 0 ||
			!entry.Type().IsRegular() {
			return errors.New("object directory changed during immutable snapshot")
		}
	}
	return nil
}

func readDirectoryEntriesAt(descriptor int, label string) ([]os.DirEntry, error) {
	freshDescriptor, err := syscall.Openat(
		descriptor,
		".",
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_DIRECTORY,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("reopen object directory snapshot %s: %w", label, err)
	}
	fresh := os.NewFile(uintptr(freshDescriptor), label)
	if fresh == nil {
		_ = syscall.Close(freshDescriptor)
		return nil, fmt.Errorf("reopen object directory snapshot %s", label)
	}
	defer fresh.Close()
	return fresh.ReadDir(-1)
}

func mutationCampaign(bundle *seccompc.Bundle) (int, [32]byte, error) {
	count := 0
	digest := sha256.New()
	digest.Write([]byte("tetra.seccomp.every-byte-mutation.v2\x00"))
	for _, artifact := range bundle.Programs {
		for index := range artifact.Object {
			mutation := append([]byte(nil), artifact.Object...)
			mutation[index] ^= 1
			parsed, err := seccompc.ParseProgramObject(mutation)
			if err == nil && sha256.Sum256(parsed.Bytes) == artifact.ObjectSHA256 {
				return 0, [32]byte{}, fmt.Errorf(
					"%s byte mutation %d escaped",
					artifact.Name,
					index,
				)
			}
			writeU32BE(digest, uint32(len(artifact.Name)))
			digest.Write([]byte(artifact.Name))
			writeU32BE(digest, uint32(index))
			mutationSHA := sha256.Sum256(mutation)
			digest.Write(mutationSHA[:])
			if err != nil {
				digest.Write([]byte{0})
			} else {
				digest.Write([]byte{1})
			}
			count++
		}
	}
	var root [32]byte
	copy(root[:], digest.Sum(nil))
	return count, root, nil
}

func bundlesEqual(left, right *seccompc.Bundle) bool {
	if left.ProjectionSHA256 != right.ProjectionSHA256 ||
		len(left.Programs) != len(right.Programs) {
		return false
	}
	for index := range left.Programs {
		if left.Programs[index].Name != right.Programs[index].Name ||
			!bytes.Equal(left.Programs[index].Object, right.Programs[index].Object) {
			return false
		}
	}
	return true
}

func parseVariants(text string) ([]uint8, error) {
	parts := strings.Split(text, ",")
	if len(parts) != 8 {
		return nil, errors.New("variants must be exactly 0,1,2,3,4,5,6,7")
	}
	variants := make([]uint8, len(parts))
	for index, part := range parts {
		value, err := strconv.ParseUint(part, 10, 8)
		if err != nil || value > 7 || part != strconv.FormatUint(value, 10) ||
			(index > 0 && uint8(value) <= variants[index-1]) {
			return nil, errors.New("variants must be strictly increasing canonical values 0..7")
		}
		variants[index] = uint8(value)
	}
	for index, variant := range variants {
		if variant != uint8(index) {
			return nil, errors.New("variants must be exactly 0,1,2,3,4,5,6,7")
		}
	}
	return variants, nil
}

func schemaDigest() ([32]byte, error) {
	raw, err := releasefixture.Read("seccomp-policy-template.v3.schema.json")
	if err != nil {
		return [32]byte{}, fmt.Errorf("read exact policy-template schema: %w", err)
	}
	if len(raw) == 0 || len(raw) > 2<<20 {
		return [32]byte{}, errors.New("policy-template schema size outside bounds")
	}
	return sha256.Sum256(raw), nil
}

func readRegularNoFollow(path string, maximum int) ([]byte, error) {
	if maximum < 1 {
		return nil, errors.New("regular-file byte bound must be positive")
	}
	descriptor, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(descriptor), path)
	if file == nil {
		_ = syscall.Close(descriptor)
		return nil, fmt.Errorf("open immutable snapshot %s", path)
	}
	defer file.Close()
	return readOpenedRegular(file, path, maximum)
}

func readOpenedRegular(file *os.File, path string, maximum int) ([]byte, error) {
	if maximum < 1 {
		return nil, errors.New("regular-file byte bound must be positive")
	}
	before, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > int64(maximum) {
		return nil, fmt.Errorf("%s is not a bounded regular file", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(maximum)+1))
	if err != nil {
		return nil, fmt.Errorf("read %s within bound: %w", path, err)
	}
	if len(raw) > maximum {
		return nil, fmt.Errorf("read %s within %d-byte bound", path, maximum)
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() ||
		int64(len(raw)) != before.Size() {
		return nil, fmt.Errorf("%s changed during read", path)
	}
	return raw, nil
}

func renameNoReplace(oldPath, newPath string) error {
	// The product target and this compiler contract are Linux x86-64. Using the
	// target's renameat2 ABI keeps publication atomic and makes an intervening
	// destination creation fail instead of overwriting it.
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("atomic no-replace publication requires linux-x64")
	}
	oldPointer, err := syscall.BytePtrFromString(oldPath)
	if err != nil {
		return err
	}
	newPointer, err := syscall.BytePtrFromString(newPath)
	if err != nil {
		return err
	}
	const (
		sysRenameat2    = uintptr(316)
		renameNoreplace = uintptr(1)
	)
	atFDCWD := ^uintptr(99) // uintptr representation of Linux AT_FDCWD (-100).
	_, _, errno := syscall.Syscall6(
		sysRenameat2,
		atFDCWD,
		uintptr(unsafe.Pointer(oldPointer)),
		atFDCWD,
		uintptr(unsafe.Pointer(newPointer)),
		renameNoreplace,
		0,
	)
	if errno != 0 {
		return &os.LinkError{Op: "renameat2-noreplace", Old: oldPath, New: newPath, Err: errno}
	}
	return nil
}

func removeOwnedPublishedPath(path string, identity os.FileInfo, directory bool) error {
	current, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(identity, current) {
		return fmt.Errorf("refuse rollback of replaced publication %s", path)
	}
	if directory {
		return os.RemoveAll(path)
	}
	return os.Remove(path)
}

func preflightAbsent(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("output already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func writeAndSync(path string, raw []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := file.Write(raw); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func exactHiddenFunction(file *elf.File, name, sectionName string) (elf.Symbol, []byte, error) {
	all := make([]elf.Symbol, 0)
	if symbols, err := file.Symbols(); err == nil {
		all = append(all, symbols...)
	} else if !errors.Is(err, elf.ErrNoSymbols) {
		return elf.Symbol{}, nil, fmt.Errorf("read static ELF symbols: %w", err)
	}
	if symbols, err := file.DynamicSymbols(); err == nil {
		all = append(all, symbols...)
	} else if !errors.Is(err, elf.ErrNoSymbols) {
		return elf.Symbol{}, nil, fmt.Errorf("read dynamic ELF symbols: %w", err)
	}
	var matches []elf.Symbol
	for _, symbol := range all {
		if symbol.Name != name || elf.ST_TYPE(symbol.Info) != elf.STT_FUNC ||
			elf.ST_VISIBILITY(symbol.Other) != elf.STV_HIDDEN {
			continue
		}
		matches = append(matches, symbol)
	}
	if len(matches) != 1 {
		return elf.Symbol{}, nil, fmt.Errorf(
			"ELF has %d exact hidden STT_FUNC symbols named %s",
			len(matches),
			name,
		)
	}
	symbol := matches[0]
	if symbol.Section == elf.SHN_UNDEF || int(symbol.Section) >= len(file.Sections) {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s has an invalid section", name)
	}
	section := file.Sections[symbol.Section]
	sectionCount := 0
	for _, current := range file.Sections {
		if current.Name == sectionName {
			sectionCount++
		}
	}
	if sectionCount != 1 || section.Name != sectionName || section.Type != elf.SHT_PROGBITS ||
		section.Flags&(elf.SHF_ALLOC|elf.SHF_EXECINSTR) != elf.SHF_ALLOC|elf.SHF_EXECINSTR {
		return elf.Symbol{}, nil, fmt.Errorf(
			"ELF function %s section %s mismatch",
			name,
			sectionName,
		)
	}
	sectionBytes, err := section.Data()
	if err != nil {
		return elf.Symbol{}, nil, fmt.Errorf("read ELF function %s section bytes: %w", name, err)
	}
	if symbol.Value < section.Addr {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s begins before section", name)
	}
	offset := symbol.Value - section.Addr
	if symbol.Size < 2 || offset > uint64(len(sectionBytes)) ||
		symbol.Size > uint64(len(sectionBytes))-offset {
		return elf.Symbol{}, nil, fmt.Errorf("ELF function %s file range mismatch", name)
	}
	return symbol, append([]byte(nil), sectionBytes[offset:offset+symbol.Size]...), nil
}

func checkedAddU64(values ...uint64) (uint64, error) {
	var total uint64
	for _, value := range values {
		if ^uint64(0)-total < value {
			return 0, errors.New("u64 addition overflow")
		}
		total += value
	}
	return total, nil
}

func exactSyscallInFunction(
	symbol elf.Symbol,
	functionBytes []byte,
	offset uint64,
) (uint64, uint64, error) {
	if offset > uint64(len(functionBytes)) || uint64(len(functionBytes))-offset < 2 ||
		!bytes.Equal(functionBytes[offset:offset+2], []byte{0x0f, 0x05}) {
		return 0, 0, errors.New("declared syscall offset is not exact 0f05")
	}
	opcodeCount := 0
	for index := 0; index+1 < len(functionBytes); index++ {
		if functionBytes[index] == 0x0f && functionBytes[index+1] == 0x05 {
			opcodeCount++
		}
	}
	if opcodeCount != 1 {
		return 0, 0, fmt.Errorf("function contains %d syscall opcodes, want one", opcodeCount)
	}
	syscallAddress, err := checkedAddU64(symbol.Value, offset)
	if err != nil {
		return 0, 0, fmt.Errorf("syscall address: %w", err)
	}
	postLabel, err := checkedAddU64(syscallAddress, 2)
	if err != nil {
		return 0, 0, fmt.Errorf("post label: %w", err)
	}
	return syscallAddress, postLabel, nil
}

func rejectELFRelocationOverlap(file *elf.File, syscallAddress, postLabel uint64) error {
	protectedEnd, err := checkedAddU64(postLabel, 1)
	if err != nil {
		return err
	}
	for _, section := range file.Sections {
		if section.Type != elf.SHT_REL && section.Type != elf.SHT_RELA {
			continue
		}
		raw, err := section.Data()
		if err != nil {
			return fmt.Errorf("read relocation section %s: %w", section.Name, err)
		}
		entryBytes := 16
		if section.Type == elf.SHT_RELA {
			entryBytes = 24
		}
		if len(raw)%entryBytes != 0 {
			return fmt.Errorf("relocation section %s has invalid extent", section.Name)
		}
		for offset := 0; offset < len(raw); offset += entryBytes {
			relocationOffset := binary.LittleEndian.Uint64(raw[offset : offset+8])
			relocationInfo := binary.LittleEndian.Uint64(raw[offset+8 : offset+16])
			typeID := elf.R_X86_64(elf.R_TYPE64(relocationInfo))
			if typeID == elf.R_X86_64_NONE {
				continue
			}
			width := x8664RelocationWidth(typeID)
			relocationEnd, err := checkedAddU64(relocationOffset, width)
			if err != nil {
				return fmt.Errorf("relocation section %s address overflow", section.Name)
			}
			if relocationOffset < protectedEnd && syscallAddress < relocationEnd {
				return fmt.Errorf(
					"relocation %s overlaps syscall instruction or post label",
					typeID,
				)
			}
		}
	}
	return nil
}

func x8664RelocationWidth(typeID elf.R_X86_64) uint64 {
	switch typeID {
	case elf.R_X86_64_8, elf.R_X86_64_PC8:
		return 1
	case elf.R_X86_64_16, elf.R_X86_64_PC16:
		return 2
	case elf.R_X86_64_PC32, elf.R_X86_64_GOT32, elf.R_X86_64_PLT32,
		elf.R_X86_64_GOTPCREL, elf.R_X86_64_32, elf.R_X86_64_32S,
		elf.R_X86_64_TLSGD, elf.R_X86_64_TLSLD, elf.R_X86_64_DTPOFF32,
		elf.R_X86_64_GOTTPOFF, elf.R_X86_64_TPOFF32, elf.R_X86_64_GOTPC32,
		elf.R_X86_64_SIZE32, elf.R_X86_64_GOTPC32_TLSDESC,
		elf.R_X86_64_PC32_BND, elf.R_X86_64_PLT32_BND,
		elf.R_X86_64_GOTPCRELX, elf.R_X86_64_REX_GOTPCRELX:
		return 4
	case elf.R_X86_64_TLSDESC:
		return 16
	default:
		// All remaining defined x86-64 relocations write an eight-byte field or
		// are call markers. Treating an unknown/marker row as eight bytes is
		// conservative at the protected three-byte callsite boundary.
		return 8
	}
}

func findTemplateCallsite(callsites []seccompc.Callsite, id string) *seccompc.Callsite {
	for index := range callsites {
		if callsites[index].ID == id {
			return &callsites[index]
		}
	}
	return nil
}
