package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type validateOptions struct {
	TargetsReport          string
	BrutalReport           string
	ArtifactHashesManifest string
	TargetReports          []targetReportInput
	RunnerReports          []targetRunnerInput
}

type targetReportInput struct {
	Triple       string
	ABIReport    string
	AtomicReport string
	FuzzReport   string
}

type targetReportFlags []targetReportInput

type targetRunnerInput struct {
	Triple string
	Report string
}

type targetRunnerFlags []targetRunnerInput

func (f *targetReportFlags) String() string {
	if f == nil {
		return ""
	}
	parts := make([]string, 0, len(*f))
	for _, item := range *f {
		parts = append(
			parts,
			item.Triple+":"+item.ABIReport+":"+item.AtomicReport+":"+item.FuzzReport,
		)
	}
	return strings.Join(parts, ",")
}

func (f *targetReportFlags) Set(value string) error {
	parts := strings.Split(value, ":")
	if len(parts) != 4 {
		return fmt.Errorf("--target must be TRIPLE:ABI_REPORT:ATOMIC_REPORT:FUZZ_REPORT")
	}
	*f = append(*f, targetReportInput{
		Triple:       canonicalLinuxTarget(parts[0]),
		ABIReport:    parts[1],
		AtomicReport: parts[2],
		FuzzReport:   parts[3],
	})
	return nil
}

func (f *targetRunnerFlags) String() string {
	if f == nil {
		return ""
	}
	parts := make([]string, 0, len(*f))
	for _, item := range *f {
		parts = append(parts, item.Triple+":"+item.Report)
	}
	return strings.Join(parts, ",")
}

func (f *targetRunnerFlags) Set(value string) error {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return fmt.Errorf("--runner must be TRIPLE:REPORT")
	}
	*f = append(*f, targetRunnerInput{
		Triple: canonicalLinuxTarget(parts[0]),
		Report: parts[1],
	})
	return nil
}

type targetsReport struct {
	Supported []string            `json:"supported"`
	BuildOnly []string            `json:"build_only"`
	Planned   []string            `json:"planned"`
	Targets   []targetReportEntry `json:"targets"`
}

type targetReportEntry struct {
	Triple                   string   `json:"triple"`
	Status                   string   `json:"status"`
	OS                       string   `json:"os"`
	Arch                     string   `json:"arch"`
	ABI                      string   `json:"abi"`
	DataModel                string   `json:"data_model"`
	Format                   string   `json:"format"`
	ExeExt                   string   `json:"exe_ext"`
	BuildOnly                bool     `json:"build_only"`
	RunMode                  string   `json:"run_mode"`
	RunRunner                string   `json:"run_runner,omitempty"`
	RunSupported             bool     `json:"run_supported"`
	RunUnsupportedReason     string   `json:"run_unsupported_reason,omitempty"`
	UIRuntimeContract        string   `json:"ui_runtime_contract,omitempty"`
	UIRuntimeStatus          string   `json:"ui_runtime_status,omitempty"`
	UIRuntimeEvidence        string   `json:"ui_runtime_evidence,omitempty"`
	PointerWidthBits         int      `json:"pointer_width_bits"`
	RegisterWidthBits        int      `json:"register_width_bits"`
	NativeIntWidthBits       int      `json:"native_int_width_bits"`
	Endian                   string   `json:"endian"`
	StackAlignmentBytes      int      `json:"stack_alignment_bytes"`
	MaxAtomicWidthBits       int      `json:"max_atomic_width_bits"`
	AtomicWidthBits          []int    `json:"atomic_width_bits"`
	AtomicPointerWidthBits   int      `json:"atomic_pointer_width_bits"`
	UnsupportedReason        string   `json:"unsupported_reason,omitempty"`
	RuntimeStatus            string   `json:"runtime_status,omitempty"`
	StdlibStatus             string   `json:"stdlib_status,omitempty"`
	FFIStatus                string   `json:"ffi_status,omitempty"`
	MemoryBuild              string   `json:"memory_build"`
	MemoryLower              string   `json:"memory_lower"`
	MemoryRun                string   `json:"memory_run"`
	MemoryRawDiagnostics     string   `json:"memory_raw_diagnostics"`
	MemoryRegionLowering     string   `json:"memory_region_lowering"`
	MemoryAlignmentSemantics string   `json:"memory_alignment_semantics"`
	MemoryClaimLevel         string   `json:"memory_claim_level"`
	RunnerProbeCommand       string   `json:"runner_probe_command,omitempty"`
	ReleaseGate              string   `json:"release_gate,omitempty"`
	EvidenceArtifacts        []string `json:"evidence_artifacts,omitempty"`
	SyscallInstruction       string   `json:"syscall_instruction,omitempty"`
	SyscallNumbering         string   `json:"syscall_numbering,omitempty"`
	SyscallArgRegisters      []string `json:"syscall_arg_registers,omitempty"`
	SyscallErrorRange        string   `json:"syscall_error_range,omitempty"`
	SupportsDebugInfo        bool     `json:"supports_debug_info"`
	SupportsReleaseOptimize  bool     `json:"supports_release_optimize"`
}

type testRunnerReport struct {
	Total      int                    `json:"total"`
	Passed     int                    `json:"passed"`
	Failed     int                    `json:"failed"`
	Target     string                 `json:"target,omitempty"`
	DurationMS int64                  `json:"duration_ms"`
	Files      []testRunnerFileReport `json:"files"`
	Results    []testRunnerResult     `json:"results"`
}

type testRunnerFileReport struct {
	Filename   string `json:"filename"`
	Total      int    `json:"total"`
	Passed     int    `json:"passed"`
	Failed     int    `json:"failed"`
	DurationMS int64  `json:"duration_ms"`
}

type testRunnerResult struct {
	Name         string `json:"name"`
	Filename     string `json:"filename"`
	Index        int    `json:"index"`
	FunctionName string `json:"function_name"`
	ExitCode     int    `json:"exit_code"`
	Passed       bool   `json:"passed"`
	DurationMS   int64  `json:"duration_ms"`
	Error        string `json:"error,omitempty"`
}

type diagnosticReport struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Hint     string `json:"hint,omitempty"`
	Severity string `json:"severity"`
}

const targetRuntimeDiagnosticCode = "TETRA3003"
const artifactHashManifestSchema = "tetra.release-artifact-hashes.v1alpha1"

type artifactHashManifest struct {
	Schema    string                    `json:"schema"`
	Root      string                    `json:"root"`
	Artifacts []artifactHashManifestRow `json:"artifacts"`
}

type artifactHashManifestRow struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Schema string `json:"schema,omitempty"`
}

func fullLinuxFamilyEvidence(seen map[string]bool) bool {
	for _, triple := range []string{"linux-x64", "linux-x86", "linux-x32"} {
		if !seen[triple] {
			return false
		}
	}
	return true
}

func targetPrefix(triple string) string {
	switch triple {
	case "linux-x86":
		return "x86"
	case "linux-x64":
		return "x64"
	case "linux-x32":
		return "x32"
	default:
		return ""
	}
}

func canonicalLinuxTarget(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "x86", "linux-x86":
		return "linux-x86"
	case "x64", "linux-x64":
		return "linux-x64"
	case "x32", "linux-x32":
		return "linux-x32"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func isLinuxNativeFamilyTarget(triple string) bool {
	return triple == "linux-x64" || triple == "linux-x86" || triple == "linux-x32"
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func sameStringSequence(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameInts(a []int, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func decodeStrictJSON(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("JSON must contain a single document")
	}
	return nil
}
