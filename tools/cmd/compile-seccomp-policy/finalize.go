package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/seccompc"
)

const productionSeccompOracle = "scripts/release/v1_0/verify-seccomp-program-v2.py"

type finalizeOptions struct {
	Template         string
	CallsiteManifest string
	ObjectDir        string
	Candidate        string
	Worker           string
	Controller       string
	SymbolicReceipt  string
	Oracle           string
	Receipt          string
}

type finalProgram struct {
	Name    string
	Variant uint8
	Kind    string
	Bytes   []byte
	SHA256  [32]byte
}

func parseFinalizeOptions(arguments []string) (finalizeOptions, error) {
	flags := flag.NewFlagSet("finalize", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options := finalizeOptions{}
	flags.StringVar(&options.Template, "template", "", "canonical SeccompPolicyTemplateV3")
	flags.StringVar(&options.CallsiteManifest, "callsite-manifest", "", "closed callsite manifest")
	flags.StringVar(&options.ObjectDir, "object-dir", "", "exact 32-object directory")
	flags.StringVar(&options.Candidate, "candidate", "", "candidate resolved policy")
	flags.StringVar(&options.Worker, "worker", "", "worker resolved policy")
	flags.StringVar(&options.Controller, "controller", "", "controller resolved policy")
	flags.StringVar(&options.SymbolicReceipt, "symbolic-receipt", "", "immutable symbolic receipt")
	flags.StringVar(&options.Oracle, "oracle", "", "independent Python oracle")
	flags.StringVar(&options.Receipt, "receipt", "", "new production compiler receipt")
	if err := flags.Parse(arguments); err != nil {
		return finalizeOptions{}, err
	}
	if flags.NArg() != 0 || options.Template == "" || options.CallsiteManifest == "" ||
		options.ObjectDir == "" || options.Candidate == "" || options.Worker == "" ||
		options.Controller == "" || options.SymbolicReceipt == "" || options.Oracle == "" ||
		options.Receipt == "" {
		return finalizeOptions{}, errors.New(
			"finalize requires every named production input and --receipt",
		)
	}
	if filepath.Clean(options.SymbolicReceipt) == filepath.Clean(options.Receipt) {
		return finalizeOptions{}, errors.New("finalize cannot overwrite the symbolic receipt")
	}
	if filepath.Clean(options.Oracle) != filepath.Clean(productionSeccompOracle) {
		return finalizeOptions{}, errors.New(
			"finalize requires the frozen independent oracle locator",
		)
	}
	return options, nil
}

func runFinalize(arguments []string) error {
	options, err := parseFinalizeOptions(arguments)
	if err != nil {
		return err
	}
	if err := preflightAbsent(options.Receipt); err != nil {
		return err
	}
	if err := requireDistinctRegularInputs([]string{
		options.Template,
		options.CallsiteManifest,
		options.Candidate,
		options.Worker,
		options.Controller,
		options.SymbolicReceipt,
		options.Oracle,
	}); err != nil {
		return err
	}
	templateRaw, err := readRegularNoFollow(options.Template, seccompc.TemplateByteLimit)
	if err != nil {
		return err
	}
	template, canonicalTemplate, err := seccompc.ParseTemplate(templateRaw)
	if err != nil || !bytes.Equal(templateRaw, canonicalTemplate) {
		return errors.New("production policy template is not exact canonical bytes")
	}
	schemaSHA, err := schemaDigest()
	if err != nil {
		return err
	}
	bundle, err := seccompc.Compile(
		templateRaw,
		seccompc.CompileOptions{SchemaSHA256: schemaSHA},
	)
	if err != nil {
		return err
	}
	if err := verifyObjectDirectory(options.ObjectDir, bundle); err != nil {
		return err
	}
	if err := verifyExactSymbolicReceipt(options.SymbolicReceipt, bundle); err != nil {
		return err
	}
	manifestRaw, err := readRegularNoFollow(options.CallsiteManifest, seccompc.ResolvedByteLimit)
	if err != nil {
		return err
	}
	manifest, canonicalManifest, err := seccompc.ParseCallsiteManifest(manifestRaw)
	if err != nil || !bytes.Equal(manifestRaw, canonicalManifest) {
		return errors.New("production callsite manifest is not exact canonical bytes")
	}
	if manifest.CompilerProjectionSHA256 != hex.EncodeToString(bundle.ProjectionSHA256[:]) ||
		len(manifest.Roles) != 3 {
		return errors.New("production callsite manifest compiler/role identity mismatch")
	}
	policyPaths := []string{options.Candidate, options.Worker, options.Controller}
	wantRoles := []string{"candidate", "worker", "controller"}
	wantVariants := []uint8{5, 6, 7}
	wantSelections := []string{"C5_R2", "C6_W2", "C7_R2"}
	policyByVariant := make(map[uint8]*seccompc.ResolvedPolicy, 8)
	policyRawByVariant := make(map[uint8][]byte, 8)
	resolvedRoots := make([]string, 0, 3)
	finalELFSet := manifest.Roles[0].ELFOwner.ELFSetSHA256
	for index, role := range manifest.Roles {
		if role.Role != wantRoles[index] || role.Variant != wantVariants[index] ||
			role.SelectedProgram != wantSelections[index] || role.ELFOwner.ELFSetSHA256 != finalELFSet {
			return fmt.Errorf("production manifest role %d identity mismatch", index)
		}
		raw, err := readRegularNoFollow(policyPaths[index], seccompc.ResolvedByteLimit)
		if err != nil {
			return err
		}
		policy, err := resolveManifestRole(template, bundle, role)
		if err != nil {
			return err
		}
		expected, err := seccompc.MarshalCanonical(policy)
		if err != nil {
			return err
		}
		if !bytes.Equal(raw, expected) {
			return fmt.Errorf("resolved policy %s is not the exact manifest projection", role.Role)
		}
		policyByVariant[role.Variant] = policy
		policyRawByVariant[role.Variant] = raw
		root := sha256.Sum256(raw)
		resolvedRoots = append(resolvedRoots, hex.EncodeToString(root[:]))
	}
	finalELFSetRaw, err := decodeSHA256(finalELFSet, "final ELF set")
	if err != nil {
		return err
	}
	for variant := uint8(0); variant <= 4; variant++ {
		policy, _, err := seccompc.BuildSyntheticResolvedPolicy(template, bundle, variant)
		if err != nil {
			return err
		}
		raw, err := seccompc.MarshalCanonical(policy)
		if err != nil {
			return err
		}
		policyByVariant[variant] = policy
		policyRawByVariant[variant] = raw
	}
	valuesByVariant := make(map[uint8]seccompc.ResolutionValues, 8)
	for variant := uint8(0); variant <= 7; variant++ {
		values, err := seccompc.ResolutionFromPolicy(template, policyByVariant[variant])
		if err != nil {
			return fmt.Errorf("resolve values for variant %d: %w", variant, err)
		}
		valuesByVariant[variant] = values
	}
	programs := make([]finalProgram, 0, seccompc.ProgramCount)
	programRoots := make(map[string][32]byte, seccompc.ProgramCount)
	for _, artifact := range bundle.Programs {
		program, root, err := seccompc.MaterializeProgram(
			artifact.Object,
			valuesByVariant[artifact.Variant],
		)
		if err != nil {
			return fmt.Errorf("materialize %s: %w", artifact.Name, err)
		}
		programs = append(programs, finalProgram{
			Name: artifact.Name, Variant: artifact.Variant, Kind: artifact.Kind,
			Bytes: program, SHA256: root,
		})
		programRoots[artifact.Name] = root
	}
	parent := filepath.Dir(options.Receipt)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".seccomp-finalize-work-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	resolvedDirectory := filepath.Join(work, "resolved")
	if err := os.Mkdir(resolvedDirectory, 0o700); err != nil {
		return err
	}
	for variant := uint8(0); variant <= 7; variant++ {
		path := filepath.Join(resolvedDirectory, fmt.Sprintf("variant-%d.json", variant))
		if err := writeAndSync(path, policyRawByVariant[variant], 0o600); err != nil {
			return err
		}
	}
	if err := syncDirectory(resolvedDirectory); err != nil {
		return err
	}
	oracle, oracleSHA, err := runProductionOracle(
		options.Oracle,
		options.ObjectDir,
		resolvedDirectory,
		options.Template,
	)
	if err != nil {
		return err
	}
	mutationCount, mutationRoot, err := mutationCampaign(bundle)
	if err != nil {
		return err
	}
	kernelRoot, installationCount, err := productionKernelReceipt(programs)
	if err != nil {
		return err
	}
	negativeRoot, err := productionNegativeCampaign(
		template,
		programs,
		valuesByVariant,
	)
	if err != nil {
		return err
	}
	selectedRoots := make([]string, len(wantSelections))
	for index, name := range wantSelections {
		root := programRoots[name]
		selectedRoots[index] = hex.EncodeToString(root[:])
	}
	manifestSHA := sha256.Sum256(manifestRaw)
	receipt, err := compilerReceipt(bundle, compilerReceiptOptions{
		Status:       "PASS",
		EvidenceMode: "REAL_PINNED_KERNEL",
		ResidualNonclaims: []string{
			"NO_PRODUCT_IMAGE_CLAIM",
		},
		FinalProgramSHA256:   programRoots,
		ResolvedPolicySHA256: resolvedRoots,
		IndependentOracleSHA: oracleSHA,
		OracleResult:         oracle,
		MutationCount:        mutationCount,
		MutationRoot:         mutationRoot,
		Production: &compilerProductionEvidence{
			CallsiteManifestSHA256:  manifestSHA,
			FinalELFSetSHA256:       finalELFSetRaw,
			InstalledProgramSHA256:  selectedRoots,
			KernelReceiptSHA256:     kernelRoot,
			NegativeCampaignSHA256:  negativeRoot,
			KernelInstallationCount: installationCount,
		},
	})
	if err != nil {
		return err
	}
	return publishProductionReceipt(options.Receipt, receipt)
}

func verifyExactSymbolicReceipt(path string, bundle *seccompc.Bundle) error {
	raw, err := readRegularNoFollow(path, 2<<20)
	if err != nil {
		return err
	}
	expected, err := compilerReceipt(bundle, compilerReceiptOptions{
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
	if !bytes.Equal(raw, expected) {
		return errors.New("symbolic receipt is not the exact current compiler projection")
	}
	return nil
}

func runProductionOracle(
	oraclePath string,
	objectDirectory string,
	resolvedDirectory string,
	templatePath string,
) (*independentOracleResult, [32]byte, error) {
	oracleRaw, err := readRegularNoFollow(oraclePath, 2<<20)
	if err != nil {
		return nil, [32]byte{}, err
	}
	command := exec.Command(
		"python3", "-",
		"--object-dir", objectDirectory,
		"--resolved", resolvedDirectory,
		"--template", templatePath,
		"--structural", "--semantic",
		"--differential-records", "1048576",
	)
	command.Stdin = bytes.NewReader(oracleRaw)
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"), "PYTHONHASHSEED=0", "PYTHONDONTWRITEBYTECODE=1",
		"LC_ALL=C", "LANG=C",
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("production independent oracle: %w: %s", err, output)
	}
	if len(output) < 2 || output[len(output)-1] != '\n' || bytes.Count(output, []byte{'\n'}) != 1 {
		return nil, [32]byte{}, errors.New(
			"production oracle output is not one canonical JSON line",
		)
	}
	canonical := output[:len(output)-1]
	var result independentOracleResult
	if err := strictjson.Decode(canonical, &result, strictjson.DefaultLimits()); err != nil {
		return nil, [32]byte{}, fmt.Errorf("decode production oracle: %w", err)
	}
	reencoded, err := seccompc.MarshalCanonical(result)
	if err != nil || !bytes.Equal(reencoded, canonical) || result.Status != "PASS" {
		return nil, [32]byte{}, errors.New(
			"production oracle result is not canonical PASS evidence",
		)
	}
	return &result, sha256.Sum256(canonical), nil
}

func productionKernelReceipt(programs []finalProgram) ([32]byte, int, error) {
	if len(programs) != seccompc.ProgramCount {
		return [32]byte{}, 0, errors.New("kernel installation inventory is not exactly 32 programs")
	}
	rows, err := installKernelProgramInventory(programs)
	if err != nil {
		return [32]byte{}, 0, err
	}
	identity, err := kernelPlatformIdentity()
	if err != nil {
		return [32]byte{}, 0, err
	}
	payload := map[string]any{
		"schema":        "tetra.seccomp.kernel-installation.v1",
		"target":        seccompc.Target,
		"kernel":        identity,
		"program_count": len(rows),
		"installations": rows,
		"status":        "PASS",
	}
	raw, err := seccompc.MarshalCanonical(payload)
	if err != nil {
		return [32]byte{}, 0, err
	}
	return sha256.Sum256(raw), len(rows), nil
}

func productionNegativeCampaign(
	template *seccompc.Template,
	programs []finalProgram,
	values map[uint8]seccompc.ResolutionValues,
) ([32]byte, error) {
	kernelRows, err := runKernelRejectCampaign()
	if err != nil {
		return [32]byte{}, err
	}
	byName := make(map[string]finalProgram, len(programs))
	for _, program := range programs {
		byName[program.Name] = program
	}
	semanticRows := make([]map[string]any, 0, 10)
	for _, name := range []string{"C5_W2", "C6_R2", "C7_W2"} {
		program := byName[name]
		if len(program.Bytes) != 8 {
			return [32]byte{}, fmt.Errorf("unused leaf %s is not one instruction", name)
		}
		result, err := seccompc.EvaluateProgram(program.Bytes, seccompc.SeccompData{})
		if err != nil || result != seccompc.SeccompRetKillProcess {
			return [32]byte{}, fmt.Errorf("unused leaf %s is not KILL-only", name)
		}
		semanticRows = append(semanticRows, map[string]any{
			"case":           "UNUSED_LEAF_KILL_ONLY_" + name,
			"program_sha256": hex.EncodeToString(program.SHA256[:]),
			"result":         "KILL_PROCESS",
		})
	}
	h3 := byName["H3"]
	hostCallsite := callsiteOrdinal(template, "HOST_CLONE_00")
	if hostCallsite < 0 {
		return [32]byte{}, errors.New("H3 exact clone callsite is absent")
	}
	hostData := seccompc.SeccompData{
		NR: 435, Arch: seccompc.AuditArchX8664,
		IP: values[0].Callsites[hostCallsite],
	}
	result, err := seccompc.EvaluateProgram(h3.Bytes, hostData)
	if err != nil || result != seccompc.SeccompRetErrnoEPERM {
		return [32]byte{}, errors.New("H3 exact active clone row did not return EPERM")
	}
	hostData.Args[0] = 9
	result, err = seccompc.EvaluateProgram(h3.Bytes, hostData)
	if err != nil || result != seccompc.SeccompRetKillProcess {
		return [32]byte{}, errors.New("H3 unmanifested clone row did not kill")
	}
	semanticRows = append(semanticRows,
		map[string]any{"case": "H3_EXACT_ACTIVE_CLONE", "result": "ERRNO_EPERM"},
		map[string]any{"case": "H3_UNMANIFESTED_CLONE", "result": "KILL_PROCESS"},
	)
	controlCases := []struct {
		name       string
		variant    uint8
		callsiteID string
		sourceID   string
	}{
		{"C5_R2", 5, "C5M00", "C5_TERMINAL_MSG_TUPLES"},
		{"C6_W2", 6, "C6M00", "C6_TERMINAL_MSG_TUPLES"},
		{"C7_R2", 7, "C7M00", "C7_TERMINAL_MSG_TUPLES"},
	}
	for _, current := range controlCases {
		callsite := callsiteOrdinal(template, current.callsiteID)
		source := sourceOrdinal(template, current.sourceID)
		if callsite < 0 || source < 0 || len(values[current.variant].Sources[source]) == 0 {
			return [32]byte{}, fmt.Errorf("negative campaign source is absent for %s", current.name)
		}
		number, err := strconv.ParseUint(template.Callsites[callsite].SyscallNR, 16, 32)
		if err != nil {
			return [32]byte{}, err
		}
		data := seccompc.SeccompData{
			NR: uint32(number), Arch: seccompc.AuditArchX8664,
			IP: values[current.variant].Callsites[callsite],
		}
		for index, value := range values[current.variant].Sources[source][0] {
			if index < len(data.Args) {
				data.Args[index] = value
			}
		}
		program := byName[current.name]
		result, err := seccompc.EvaluateProgram(program.Bytes, data)
		if err != nil || result != seccompc.SeccompRetAllow {
			return [32]byte{}, fmt.Errorf(
				"selected lineage %s exact row did not allow",
				current.name,
			)
		}
		data.IP++
		result, err = seccompc.EvaluateProgram(program.Bytes, data)
		if err != nil || result != seccompc.SeccompRetKillProcess {
			return [32]byte{}, fmt.Errorf(
				"selected lineage %s IP mutation did not kill",
				current.name,
			)
		}
		semanticRows = append(semanticRows, map[string]any{
			"case":         "SELECTED_EXACT_AND_IP_MUTATION_" + current.name,
			"exact_result": "ALLOW", "mutation_result": "KILL_PROCESS",
			"program_sha256": hex.EncodeToString(program.SHA256[:]),
		})
	}
	payload := map[string]any{
		"schema":         "tetra.seccomp.negative-campaign.v1",
		"target":         seccompc.Target,
		"kernel_cases":   kernelRows,
		"semantic_cases": semanticRows,
		"status":         "PASS",
	}
	raw, err := seccompc.MarshalCanonical(payload)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

func callsiteOrdinal(template *seccompc.Template, id string) int {
	for index, callsite := range template.Callsites {
		if callsite.ID == id {
			return index
		}
	}
	return -1
}

func sourceOrdinal(template *seccompc.Template, id string) int {
	for index, source := range template.Sources {
		if source.ID == id {
			return index
		}
	}
	return -1
}

func decodeSHA256(text, label string) ([32]byte, error) {
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != sha256.Size || text != hex.EncodeToString(raw) {
		return [32]byte{}, fmt.Errorf("%s is not canonical SHA-256", label)
	}
	var result [32]byte
	copy(result[:], raw)
	return result, nil
}

func requireDistinctRegularInputs(paths []string) error {
	identities := make([]os.FileInfo, len(paths))
	for index, path := range paths {
		identity, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if identity.Mode()&os.ModeSymlink != 0 || !identity.Mode().IsRegular() {
			return fmt.Errorf("production input is not an exact regular file: %s", path)
		}
		identities[index] = identity
	}
	for left := range identities {
		for right := left + 1; right < len(identities); right++ {
			if os.SameFile(identities[left], identities[right]) {
				return fmt.Errorf("production inputs alias: %s and %s", paths[left], paths[right])
			}
		}
	}
	return nil
}

func publishProductionReceipt(path string, raw []byte) (resultErr error) {
	if err := preflightAbsent(path); err != nil {
		return err
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(parent, ".seccomp-production-receipt-stage-")
	if err != nil {
		return err
	}
	stage := file.Name()
	defer os.Remove(stage)
	if err := file.Chmod(0o644); err != nil {
		file.Close()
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
	if err := file.Close(); err != nil {
		return err
	}
	identity, err := os.Lstat(stage)
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if resultErr == nil || !published {
			return
		}
		if rollbackErr := removeOwnedPublishedPath(path, identity, false); rollbackErr != nil {
			resultErr = errors.Join(
				resultErr,
				fmt.Errorf("rollback production receipt: %w", rollbackErr),
			)
		}
		if syncErr := syncDirectory(parent); syncErr != nil {
			resultErr = errors.Join(
				resultErr,
				fmt.Errorf("sync production receipt rollback: %w", syncErr),
			)
		}
	}()
	if err := preflightAbsent(path); err != nil {
		return err
	}
	if err := renameNoReplace(stage, path); err != nil {
		return err
	}
	published = true
	return syncDirectory(parent)
}
