package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

func validateLinuxNativeTargets(options validateOptions) error {
	inputIssues := validateLinuxNativeInputOptions(options)
	if len(inputIssues) > 0 {
		return errors.New(strings.Join(inputIssues, "; "))
	}

	targets, err := readTargetsReport(options.TargetsReport)
	if err != nil {
		return err
	}
	issues := validateLinuxNativeTargetReports(options, targets)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateLinuxNativeInputOptions(options validateOptions) []string {
	var issues []string
	if strings.TrimSpace(options.TargetsReport) == "" {
		issues = append(issues, "--targets is required")
	}
	if len(options.TargetReports) == 0 {
		issues = append(issues, "at least one --target report set is required")
	}
	return issues
}

func validateLinuxNativeTargetReports(
	options validateOptions,
	targets targetsReport,
) []string {
	var issues []string
	issues = append(issues, validateLinuxFamilyTopLevel(targets)...)
	byTriple, duplicateIssues := indexTargetReportEntries(targets.Targets)
	issues = append(issues, duplicateIssues...)

	seenInputs := map[string]bool{}
	issues = append(issues, validateTargetReportInputs(options.TargetReports, byTriple, seenInputs)...)
	seenRunnerInputs := map[string]bool{}
	issues = append(
		issues,
		validateRunnerReportInputs(options.RunnerReports, byTriple, seenRunnerInputs)...,
	)
	issues = append(issues, missingRunnerReportIssues(seenInputs, seenRunnerInputs)...)
	issues = append(issues, requiredLinuxFamilyTargetIssues(byTriple)...)
	issues = append(issues, validateBrutalReportOptions(options, seenInputs)...)
	issues = append(issues, validateArtifactHashOptions(options)...)
	return issues
}

func indexTargetReportEntries(
	entries []targetReportEntry,
) (map[string]targetReportEntry, []string) {
	byTriple := map[string]targetReportEntry{}
	var issues []string
	for _, entry := range entries {
		if byTriple[entry.Triple].Triple != "" {
			issues = append(issues, fmt.Sprintf("duplicate target metadata for %s", entry.Triple))
		}
		byTriple[entry.Triple] = entry
	}
	return byTriple, issues
}

func validateTargetReportInputs(
	inputs []targetReportInput,
	byTriple map[string]targetReportEntry,
	seenInputs map[string]bool,
) []string {
	var issues []string
	for _, input := range inputs {
		triple := canonicalLinuxTarget(input.Triple)
		if !isLinuxNativeFamilyTarget(triple) {
			issues = append(
				issues,
				fmt.Sprintf(
					"target %q is not in linux-x64/linux-x86/linux-x32 family",
					input.Triple,
				),
			)
			continue
		}
		if seenInputs[triple] {
			issues = append(issues, fmt.Sprintf("duplicate report set for %s", triple))
			continue
		}
		seenInputs[triple] = true
		entry, ok := byTriple[triple]
		if !ok {
			issues = append(issues, fmt.Sprintf("targets report missing %s", triple))
			continue
		}
		issues = append(issues, validateLinuxTargetMetadata(entry)...)
		issues = append(
			issues,
			validateSuiteReportForTarget(
				input.ABIReport,
				triple+" ABI report",
				requiredABINames(triple),
				triple,
			)...)
		issues = append(
			issues,
			validateSuiteReportForTarget(
				input.AtomicReport,
				triple+" atomic report",
				requiredAtomicNames(triple),
				triple,
			)...)
		issues = append(
			issues,
			validateSuiteReportForTarget(
				input.FuzzReport,
				triple+" fuzz report",
				requiredFuzzNames(triple),
				triple,
			)...)
	}
	return issues
}

func validateRunnerReportInputs(
	inputs []targetRunnerInput,
	byTriple map[string]targetReportEntry,
	seenRunnerInputs map[string]bool,
) []string {
	var issues []string
	for _, input := range inputs {
		triple := canonicalLinuxTarget(input.Triple)
		if !isLinuxNativeFamilyTarget(triple) {
			issues = append(
				issues,
				fmt.Sprintf(
					"runner target %q is not in linux-x64/linux-x86/linux-x32 family",
					input.Triple,
				),
			)
			continue
		}
		if seenRunnerInputs[triple] {
			issues = append(issues, fmt.Sprintf("duplicate runner report for %s", triple))
			continue
		}
		seenRunnerInputs[triple] = true
		issues = append(issues, validateRunnerReport(input.Report, triple, byTriple[triple])...)
	}
	return issues
}

func missingRunnerReportIssues(
	seenInputs map[string]bool,
	seenRunnerInputs map[string]bool,
) []string {
	var issues []string
	for triple := range seenInputs {
		if !seenRunnerInputs[triple] {
			issues = append(
				issues,
				fmt.Sprintf("%s runner report is required for target evidence", triple),
			)
		}
	}
	return issues
}

func requiredLinuxFamilyTargetIssues(byTriple map[string]targetReportEntry) []string {
	var issues []string
	for _, triple := range []string{"linux-x64", "linux-x86", "linux-x32"} {
		if entry, ok := byTriple[triple]; ok {
			issues = append(issues, validateLinuxTargetMetadata(entry)...)
		} else {
			issues = append(issues, fmt.Sprintf("targets report missing %s", triple))
		}
	}
	return issues
}

func validateBrutalReportOptions(options validateOptions, seenInputs map[string]bool) []string {
	var issues []string
	if fullLinuxFamilyEvidence(seenInputs) && strings.TrimSpace(options.BrutalReport) == "" {
		issues = append(issues, "linux native brutal report is required for full-family evidence")
	}
	if strings.TrimSpace(options.BrutalReport) != "" {
		issues = append(
			issues,
			validateSuiteReport(
				options.BrutalReport,
				"linux native brutal report",
				requiredBrutalNames(),
			)...)
		issues = append(
			issues,
			validateForbiddenSuiteResults(
				options.BrutalReport,
				"linux native brutal report",
				forbiddenSuiteResultNames("linux-x64"),
			)...)
	}
	return issues
}

func validateArtifactHashOptions(options validateOptions) []string {
	var issues []string
	if strings.TrimSpace(options.ArtifactHashesManifest) == "" {
		issues = append(issues, "--artifact-hashes is required")
	}
	if strings.TrimSpace(options.ArtifactHashesManifest) != "" {
		issues = append(issues, validateArtifactHashManifest(options.ArtifactHashesManifest)...)
		issues = append(
			issues,
			validateArtifactHashManifestCoversEvidence(
				options.ArtifactHashesManifest,
				evidenceArtifactPaths(options),
			)...)
	}
	return issues
}

func readTargetsReport(path string) (targetsReport, error) {
	var report targetsReport
	raw, err := os.ReadFile(path)
	if err != nil {
		return report, err
	}
	if err := decodeStrictJSON(raw, &report); err != nil {
		return report, fmt.Errorf("%s: %w", path, err)
	}
	return report, nil
}

func validateLinuxFamilyTopLevel(report targetsReport) []string {
	var issues []string
	if !containsString(report.Supported, "linux-x64") {
		issues = append(issues, "supported targets must include linux-x64")
	}
	for _, triple := range []string{"linux-x86", "linux-x32"} {
		if !containsString(report.BuildOnly, triple) {
			issues = append(
				issues,
				fmt.Sprintf(
					"build_only targets must include %s until promotion evidence is real",
					triple,
				),
			)
		}
		if containsString(report.Supported, triple) {
			issues = append(
				issues,
				fmt.Sprintf(
					("%s appears in supported targets without linux native promotion "+
						"validator support; keep it build_only until runtime/stdlib/FFI/smoke "+
						"evidence passes"),
					triple,
				),
			)
		}
	}
	return issues
}

func validateLinuxTargetMetadata(entry targetReportEntry) []string {
	switch entry.Triple {
	case "linux-x64":
		issues := validateExpectedTarget(entry, expectedTarget{
			status: "supported", os: "linux", arch: "x64", abi: "sysv", dataModel: "lp64", format: "elf",
			buildOnly: false, runMode: "host_native", pointerBits: 64, registerBits: 64, nativeIntBits: 64,
			maxAtomicBits: 64, atomicBits: []int{8, 16, 32, 64}, atomicPointerBits: 64,
			debugInfo: true, releaseOptimize: true,
		})
		issues = append(issues, validateLinuxNativeMemoryCapabilityMetadata(entry)...)
		issues = append(issues, validateLinuxNativePromotionMetadata(entry)...)
		return append(issues, validateLinuxNativeSyscallMetadata(entry)...)
	case "linux-x86":
		issues := validateExpectedTarget(entry, expectedTarget{
			status: "build_only", os: "linux", arch: "x86",
			abi: "i386-sysv", dataModel: "ilp32", format: "elf",
			buildOnly: true, runMode: "host_probed", pointerBits: 32, registerBits: 32, nativeIntBits: 32,
			maxAtomicBits: 32, atomicBits: []int{8, 16, 32}, atomicPointerBits: 32,
			debugInfo: false, releaseOptimize: false,
		})
		issues = append(issues, validateLinuxNativeMemoryCapabilityMetadata(entry)...)
		issues = append(issues, validateLinuxNativePromotionMetadata(entry)...)
		issues = append(issues, validateLinuxNativeSyscallMetadata(entry)...)
		return append(issues, validateBuildOnlyLinuxReason(entry, "linux-x86")...)
	case "linux-x32":
		issues := validateExpectedTarget(entry, expectedTarget{
			status: "build_only", os: "linux", arch: "x64", abi: "x32-sysv", dataModel: "x32", format: "elf",
			buildOnly: true, runMode: "host_probed", pointerBits: 32, registerBits: 64, nativeIntBits: 32,
			maxAtomicBits: 64, atomicBits: []int{8, 16, 32, 64}, atomicPointerBits: 32,
			debugInfo: false, releaseOptimize: false,
		})
		issues = append(issues, validateLinuxNativeMemoryCapabilityMetadata(entry)...)
		issues = append(issues, validateLinuxNativePromotionMetadata(entry)...)
		issues = append(issues, validateLinuxNativeSyscallMetadata(entry)...)
		return append(issues, validateBuildOnlyLinuxReason(entry, "linux-x32")...)
	default:
		return nil
	}
}

type linuxNativeMemoryCapabilityExpectation struct {
	build              string
	lower              string
	run                string
	rawDiagnostics     string
	regionLowering     string
	alignmentSemantics string
	claimLevel         string
}

func validateLinuxNativeMemoryCapabilityMetadata(entry targetReportEntry) []string {
	var issues []string
	want := linuxNativeMemoryCapabilityExpectationFor(entry.Triple)
	issues = append(issues, validateLinuxNativeMemoryRuntimeClaim(entry)...)
	issues = append(issues, validateLinuxNativeMemoryCapabilityFields(entry, want)...)
	return issues
}

func linuxNativeMemoryCapabilityExpectationFor(
	triple string,
) linuxNativeMemoryCapabilityExpectation {
	switch triple {
	case "linux-x64":
		return linuxNativeMemoryCapabilityExpectation{
			build:              "yes",
			lower:              "yes",
			run:                "yes",
			rawDiagnostics:     "yes",
			regionLowering:     "yes/partial",
			alignmentSemantics: "yes",
			claimLevel:         "production/host_runtime",
		}
	case "linux-x86":
		return linuxNativeMemoryCapabilityExpectation{
			build:              "yes",
			lower:              "yes",
			run:                "no/host-dependent",
			rawDiagnostics:     "partial",
			regionLowering:     "partial",
			alignmentSemantics: "partial",
			claimLevel:         "build_lower_only",
		}
	case "linux-x32":
		return linuxNativeMemoryCapabilityExpectation{
			build:              "yes",
			lower:              "yes",
			run:                "no/host-dependent",
			rawDiagnostics:     "partial",
			regionLowering:     "partial",
			alignmentSemantics: "special",
			claimLevel:         "build_lower_only",
		}
	default:
		return linuxNativeMemoryCapabilityExpectation{}
	}
}

func validateLinuxNativeMemoryRuntimeClaim(entry targetReportEntry) []string {
	var issues []string
	if entry.BuildOnly &&
		(entry.MemoryRun == "yes" || entry.MemoryClaimLevel == "production/host_runtime") {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s runtime memory claim requires target runtime evidence, but target is build-only",
				entry.Triple,
			),
		)
	}
	if entry.Triple == "linux-x64" &&
		(entry.MemoryRun == "yes" || entry.MemoryClaimLevel == "production/host_runtime") {
		for _, artifact := range []string{"linux-x64-abi.json", "linux-x64-runner.json"} {
			if !containsString(entry.EvidenceArtifacts, artifact) {
				issues = append(
					issues,
					fmt.Sprintf(
						"%s production runtime memory claim requires %s evidence",
						entry.Triple,
						artifact,
					),
				)
			}
		}
	}
	return issues
}

func validateLinuxNativeMemoryCapabilityFields(
	entry targetReportEntry,
	want linuxNativeMemoryCapabilityExpectation,
) []string {
	fields := []struct {
		name string
		got  string
		want string
	}{
		{name: "memory_build", got: entry.MemoryBuild, want: want.build},
		{name: "memory_lower", got: entry.MemoryLower, want: want.lower},
		{name: "memory_run", got: entry.MemoryRun, want: want.run},
		{name: "memory_raw_diagnostics", got: entry.MemoryRawDiagnostics, want: want.rawDiagnostics},
		{name: "memory_region_lowering", got: entry.MemoryRegionLowering, want: want.regionLowering},
		{
			name: "memory_alignment_semantics",
			got:  entry.MemoryAlignmentSemantics,
			want: want.alignmentSemantics,
		},
		{name: "memory_claim_level", got: entry.MemoryClaimLevel, want: want.claimLevel},
	}

	var issues []string
	for _, field := range fields {
		if field.got != field.want {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s %s = %q, want %q",
					entry.Triple,
					field.name,
					field.got,
					field.want,
				),
			)
		}
	}
	return issues
}

type linuxNativePromotionExpectation struct {
	runtimeStatus string
	stdlibStatus  string
	ffiStatus     string
}

func validateLinuxNativePromotionMetadata(entry targetReportEntry) []string {
	var issues []string
	want := linuxNativePromotionExpectationFor(entry.Triple)
	issues = append(issues, validateLinuxNativePromotionStatuses(entry, want)...)
	issues = append(issues, validateLinuxNativeReleaseGate(entry)...)
	issues = append(issues, validateLinuxNativeRunnerProbe(entry)...)
	issues = append(issues, validateLinuxNativeEvidenceArtifacts(entry)...)
	return issues
}

func linuxNativePromotionExpectationFor(triple string) linuxNativePromotionExpectation {
	switch triple {
	case "linux-x64":
		return linuxNativePromotionExpectation{
			runtimeStatus: "production",
			stdlibStatus:  "production",
			ffiStatus:     "scalar_object_smokes_partial",
		}
	case "linux-x86", "linux-x32":
		return linuxNativePromotionExpectation{
			runtimeStatus: "partial_build_only",
			stdlibStatus:  "partial_build_only",
			ffiStatus:     "ilp32_scalar_object_smokes_partial",
		}
	default:
		return linuxNativePromotionExpectation{}
	}
}

func validateLinuxNativePromotionStatuses(
	entry targetReportEntry,
	want linuxNativePromotionExpectation,
) []string {
	var issues []string
	if entry.RuntimeStatus != want.runtimeStatus {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s runtime_status = %q, want %q",
				entry.Triple,
				entry.RuntimeStatus,
				want.runtimeStatus,
			),
		)
	}
	if entry.StdlibStatus != want.stdlibStatus {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s stdlib_status = %q, want %q",
				entry.Triple,
				entry.StdlibStatus,
				want.stdlibStatus,
			),
		)
	}
	if entry.FFIStatus != want.ffiStatus {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s ffi_status = %q, want %q",
				entry.Triple,
				entry.FFIStatus,
				want.ffiStatus,
			),
		)
	}
	return issues
}

func validateLinuxNativeReleaseGate(entry targetReportEntry) []string {
	var issues []string
	if entry.ReleaseGate != "scripts/release/post_v0_4/linux-native-targets-smoke.sh" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s release_gate = %q, want linux native smoke script",
				entry.Triple,
				entry.ReleaseGate,
			),
		)
	}
	return issues
}

func validateLinuxNativeRunnerProbe(entry targetReportEntry) []string {
	var issues []string
	if strings.TrimSpace(entry.RunnerProbeCommand) == "" {
		issues = append(issues, fmt.Sprintf("%s runner_probe_command is required", entry.Triple))
	}
	if entry.Triple == "linux-x86" && !strings.Contains(entry.RunnerProbeCommand, "--target x86") {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s runner_probe_command = %q, want x86 target probe",
				entry.Triple,
				entry.RunnerProbeCommand,
			),
		)
	}
	if entry.Triple == "linux-x32" && !strings.Contains(entry.RunnerProbeCommand, "--target x32") {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s runner_probe_command = %q, want x32 target probe",
				entry.Triple,
				entry.RunnerProbeCommand,
			),
		)
	}
	return issues
}

func validateLinuxNativeEvidenceArtifacts(entry targetReportEntry) []string {
	var issues []string
	for _, artifact := range requiredLinuxNativeEvidenceArtifacts(entry.Triple) {
		if !containsString(entry.EvidenceArtifacts, artifact) {
			issues = append(
				issues,
				fmt.Sprintf("%s evidence_artifacts missing %s", entry.Triple, artifact),
			)
		}
	}
	return issues
}

func requiredLinuxNativeEvidenceArtifacts(triple string) []string {
	return []string{
		"targets.json",
		triple + "-abi.json",
		triple + "-atomic-stress.json",
		triple + "-fuzz.json",
		triple + "-runner.json",
		"linux-native-targets-brutal.json",
		"artifact-hashes.json",
	}
}

func validateLinuxNativeSyscallMetadata(entry targetReportEntry) []string {
	type wantSyscall struct {
		instruction string
		numbering   string
		registers   []string
	}
	want := map[string]wantSyscall{
		"linux-x64": {
			instruction: "syscall",
			numbering:   "x86_64",
			registers:   []string{"rax", "rdi", "rsi", "rdx", "r10", "r8", "r9"},
		},
		"linux-x86": {
			instruction: "int 0x80",
			numbering:   "i386",
			registers:   []string{"eax", "ebx", "ecx", "edx", "esi", "edi", "ebp"},
		},
		"linux-x32": {
			instruction: "syscall",
			numbering:   "x32_syscall_bit",
			registers:   []string{"rax", "rdi", "rsi", "rdx", "r10", "r8", "r9"},
		},
	}[entry.Triple]
	var issues []string
	if entry.SyscallInstruction != want.instruction {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s syscall_instruction = %q, want %q",
				entry.Triple,
				entry.SyscallInstruction,
				want.instruction,
			),
		)
	}
	if entry.SyscallNumbering != want.numbering {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s syscall_numbering = %q, want %q",
				entry.Triple,
				entry.SyscallNumbering,
				want.numbering,
			),
		)
	}
	if !sameStringSequence(entry.SyscallArgRegisters, want.registers) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s syscall_arg_registers = %v, want %v",
				entry.Triple,
				entry.SyscallArgRegisters,
				want.registers,
			),
		)
	}
	if entry.SyscallErrorRange != "-4095..-1" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s syscall_error_range = %q, want -4095..-1",
				entry.Triple,
				entry.SyscallErrorRange,
			),
		)
	}
	return issues
}

type expectedTarget struct {
	status            string
	os                string
	arch              string
	abi               string
	dataModel         string
	format            string
	buildOnly         bool
	runMode           string
	pointerBits       int
	registerBits      int
	nativeIntBits     int
	maxAtomicBits     int
	atomicBits        []int
	atomicPointerBits int
	debugInfo         bool
	releaseOptimize   bool
}

func validateExpectedTarget(entry targetReportEntry, want expectedTarget) []string {
	var issues []string
	issues = append(issues, validateExpectedTargetStatus(entry, want)...)
	issues = append(issues, validateExpectedTargetPlatform(entry, want)...)
	issues = append(issues, validateExpectedTargetRunMode(entry, want)...)
	issues = append(issues, validateExpectedTargetWidths(entry, want)...)
	issues = append(issues, validateExpectedTargetAtomics(entry, want)...)
	issues = append(issues, validateExpectedTargetSupport(entry, want)...)
	issues = append(issues, validateExpectedTargetRunSupport(entry)...)
	return issues
}

func validateExpectedTargetStatus(entry targetReportEntry, want expectedTarget) []string {
	if entry.Status == want.status {
		return nil
	}
	return []string{
		fmt.Sprintf("%s status = %q, want %q", entry.Triple, entry.Status, want.status),
	}
}

func validateExpectedTargetPlatform(entry targetReportEntry, want expectedTarget) []string {
	if entry.OS == want.os && entry.Arch == want.arch && entry.ABI == want.abi &&
		entry.DataModel == want.dataModel &&
		entry.Format == want.format {
		return nil
	}
	return []string{
		fmt.Sprintf(
			("%s platform = os:%s arch:%s abi:%s data_model:%s format:%s, " +
				"want os:%s arch:%s abi:%s data_model:%s format:%s"),
			entry.Triple,
			entry.OS,
			entry.Arch,
			entry.ABI,
			entry.DataModel,
			entry.Format,
			want.os,
			want.arch,
			want.abi,
			want.dataModel,
			want.format,
		),
	}
}

func validateExpectedTargetRunMode(entry targetReportEntry, want expectedTarget) []string {
	var issues []string
	if entry.BuildOnly != want.buildOnly {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s build_only = %v, want %v",
				entry.Triple,
				entry.BuildOnly,
				want.buildOnly,
			),
		)
	}
	if entry.RunMode != want.runMode {
		issues = append(
			issues,
			fmt.Sprintf("%s run_mode = %q, want %q", entry.Triple, entry.RunMode, want.runMode),
		)
	}
	return issues
}

func validateExpectedTargetWidths(entry targetReportEntry, want expectedTarget) []string {
	var issues []string
	if entry.PointerWidthBits != want.pointerBits || entry.RegisterWidthBits != want.registerBits ||
		entry.NativeIntWidthBits != want.nativeIntBits {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s widths = pointer:%d register:%d native_int:%d, "+
					"want pointer:%d register:%d native_int:%d"),
				entry.Triple,
				entry.PointerWidthBits,
				entry.RegisterWidthBits,
				entry.NativeIntWidthBits,
				want.pointerBits,
				want.registerBits,
				want.nativeIntBits,
			),
		)
	}
	if entry.Endian != "little" {
		issues = append(
			issues,
			fmt.Sprintf("%s endian = %q, want little", entry.Triple, entry.Endian),
		)
	}
	if entry.StackAlignmentBytes != 16 {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s stack_alignment_bytes = %d, want 16",
				entry.Triple,
				entry.StackAlignmentBytes,
			),
		)
	}
	return issues
}

func validateExpectedTargetAtomics(entry targetReportEntry, want expectedTarget) []string {
	var issues []string
	if entry.MaxAtomicWidthBits != want.maxAtomicBits {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s max_atomic_width_bits = %d, want %d",
				entry.Triple,
				entry.MaxAtomicWidthBits,
				want.maxAtomicBits,
			),
		)
	}
	if !sameInts(entry.AtomicWidthBits, want.atomicBits) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s atomic_width_bits = %v, want %v",
				entry.Triple,
				entry.AtomicWidthBits,
				want.atomicBits,
			),
		)
	}
	if entry.AtomicPointerWidthBits != want.atomicPointerBits {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s atomic_pointer_width_bits = %d, want %d",
				entry.Triple,
				entry.AtomicPointerWidthBits,
				want.atomicPointerBits,
			),
		)
	}
	return issues
}

func validateExpectedTargetSupport(entry targetReportEntry, want expectedTarget) []string {
	var issues []string
	if entry.SupportsDebugInfo != want.debugInfo {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s supports_debug_info = %v, want %v",
				entry.Triple,
				entry.SupportsDebugInfo,
				want.debugInfo,
			),
		)
	}
	if entry.SupportsReleaseOptimize != want.releaseOptimize {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s supports_release_optimize = %v, want %v",
				entry.Triple,
				entry.SupportsReleaseOptimize,
				want.releaseOptimize,
			),
		)
	}
	return issues
}

func validateExpectedTargetRunSupport(entry targetReportEntry) []string {
	var issues []string
	if entry.RunSupported && entry.RunUnsupportedReason != "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s run_unsupported_reason must be empty when run_supported is true",
				entry.Triple,
			),
		)
	}
	if !entry.RunSupported && entry.RunMode == "host_probed" {
		issues = append(issues, validateExpectedTargetUnsupportedRunReason(entry)...)
	}
	if entry.Triple == "linux-x64" && !entry.RunSupported {
		issues = append(issues, "linux-x64 must be runnable for the linux native baseline smoke")
	}
	if entry.Triple == "linux-x64" && entry.RunUnsupportedReason != "" {
		issues = append(
			issues,
			"linux-x64 run_unsupported_reason must be empty for the linux native baseline smoke",
		)
	}
	return issues
}

func validateExpectedTargetUnsupportedRunReason(entry targetReportEntry) []string {
	var issues []string
	if !strings.Contains(entry.RunUnsupportedReason, "no host fallback") {
		issues = append(
			issues,
			fmt.Sprintf("%s run_unsupported_reason must mention no host fallback", entry.Triple),
		)
	}
	if !strings.Contains(entry.RunUnsupportedReason, "host ") {
		issues = append(
			issues,
			fmt.Sprintf("%s run_unsupported_reason must include host identity", entry.Triple),
		)
	}
	if !strings.Contains(entry.RunUnsupportedReason, "probe command:") {
		issues = append(
			issues,
			fmt.Sprintf("%s run_unsupported_reason must include probe command", entry.Triple),
		)
	}
	if entry.RunnerProbeCommand != "" &&
		!strings.Contains(entry.RunUnsupportedReason, entry.RunnerProbeCommand) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s run_unsupported_reason must include runner_probe_command %q",
				entry.Triple,
				entry.RunnerProbeCommand,
			),
		)
	}
	return issues
}

func validateBuildOnlyLinuxReason(entry targetReportEntry, triple string) []string {
	var issues []string
	if entry.Status != "build_only" || !entry.BuildOnly || entry.RunMode != "host_probed" {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s must stay build_only with host_probed run mode until full "+
					"runtime/stdlib/FFI promotion evidence exists"),
				triple,
			),
		)
	}
	reason := strings.ToLower(entry.UnsupportedReason)
	for _, want := range []string{"not implemented yet", "runtime", "stdlib", "ffi"} {
		if !strings.Contains(reason, want) {
			issues = append(
				issues,
				fmt.Sprintf("%s unsupported_reason must mention %s", triple, want),
			)
		}
	}
	return issues
}
