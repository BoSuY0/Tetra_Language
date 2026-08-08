package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func validateRunnerReport(path string, triple string, entry targetReportEntry) []string {
	label := triple + " runner report"
	if strings.TrimSpace(path) == "" {
		return []string{label + " path is required"}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", label, err)}
	}
	issues := rejectPaperEvidence(raw, label)
	if isDiagnosticJSON(raw) {
		var diag diagnosticReport
		if err := decodeStrictJSON(raw, &diag); err != nil {
			return append(issues, fmt.Sprintf("%s: %v", label, err))
		}
		if entry.Triple != "" && entry.RunSupported {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s is a no-host diagnostic but %s metadata has run_supported=true",
					label,
					triple,
				),
			)
		}
		return append(issues, validateRunnerDiagnostic(diag, triple, label)...)
	}
	if entry.Triple != "" && entry.RunMode == "host_probed" && !entry.RunSupported {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s is a passing runner report but %s metadata has run_supported=false",
				label,
				triple,
			),
		)
	}
	return append(
		issues,
		validateSuiteReportForTarget(path, label, requiredRunnerNames(triple), triple)...)
}

func isDiagnosticJSON(raw []byte) bool {
	var probe struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}
	return strings.TrimSpace(probe.Code) != "" || strings.TrimSpace(probe.Message) != ""
}

func validateRunnerDiagnostic(diag diagnosticReport, triple string, label string) []string {
	var issues []string
	if triple == "linux-x64" {
		return []string{
			label + " cannot be a blocked diagnostic; linux-x64 must run as the baseline",
		}
	}
	if triple != "linux-x86" && triple != "linux-x32" {
		return []string{
			label + " diagnostic is only valid for linux-x86/linux-x32 host-probed targets",
		}
	}
	if diag.Code == "" {
		issues = append(issues, label+" diagnostic code is required")
	} else if diag.Code != targetRuntimeDiagnosticCode {
		issues = append(
			issues,
			fmt.Sprintf("%s diagnostic code = %q, want %s", label, diag.Code, targetRuntimeDiagnosticCode),
		)
	}
	if diag.Severity != "error" {
		issues = append(
			issues,
			fmt.Sprintf("%s diagnostic severity = %q, want error", label, diag.Severity),
		)
	}
	if !strings.Contains(diag.Message, triple) {
		issues = append(issues, fmt.Sprintf("%s diagnostic message must mention %s", label, triple))
	}
	if !strings.Contains(diag.Message, "no host fallback") {
		issues = append(issues, label+" diagnostic message must mention no host fallback")
	}
	if !strings.Contains(diag.Message, "host ") {
		issues = append(issues, label+" diagnostic message must include host identity")
	}
	if !strings.Contains(diag.Message, "probe command:") {
		issues = append(issues, label+" diagnostic message must include probe command")
	}
	if wantFlag := runnerProbeTargetFlag(triple); wantFlag != "" &&
		!strings.Contains(diag.Message, wantFlag) {
		issues = append(
			issues,
			fmt.Sprintf("%s diagnostic message must include %s probe command", label, wantFlag),
		)
	}
	return issues
}

func runnerProbeTargetFlag(triple string) string {
	switch triple {
	case "linux-x86":
		return "--target x86"
	case "linux-x32":
		return "--target x32"
	default:
		return ""
	}
}

func validateSuiteReport(path string, label string, requiredNames []string) []string {
	var issues []string
	if strings.TrimSpace(path) == "" {
		return []string{label + " path is required"}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", label, err)}
	}
	issues = append(issues, rejectPaperEvidence(raw, label)...)
	var report testRunnerReport
	if err := decodeStrictJSON(raw, &report); err != nil {
		return append(issues, fmt.Sprintf("%s: %v", label, err))
	}
	if report.Total <= 0 {
		issues = append(issues, fmt.Sprintf("%s total = %d, want positive", label, report.Total))
	}
	if report.Passed != report.Total || report.Failed != 0 {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s pass/fail = %d/%d of %d, want all pass",
				label,
				report.Passed,
				report.Failed,
				report.Total,
			),
		)
	}
	if len(report.Files) == 0 {
		issues = append(issues, fmt.Sprintf("%s files must not be empty", label))
	}
	if len(report.Results) != report.Total {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s results count = %d, want total %d",
				label,
				len(report.Results),
				report.Total,
			),
		)
	}
	seenNames := map[string]bool{}
	for i, result := range report.Results {
		name := strings.TrimSpace(result.Name)
		if name == "" {
			issues = append(issues, fmt.Sprintf("%s result[%d] name is required", label, i))
			continue
		}
		seenNames[name] = true
		if strings.TrimSpace(result.Filename) == "" {
			issues = append(issues, fmt.Sprintf("%s result %s filename is required", label, name))
		}
		if !strings.HasPrefix(result.FunctionName, "__tetra_test_") {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s result %s function_name = %q, want __tetra_test_ prefix",
					label,
					name,
					result.FunctionName,
				),
			)
		}
		if !result.Passed {
			issues = append(issues, fmt.Sprintf("%s result %s did not pass", label, name))
		}
		if result.ExitCode != 0 {
			issues = append(
				issues,
				fmt.Sprintf("%s result %s exit_code = %d, want 0", label, name, result.ExitCode),
			)
		}
		if strings.TrimSpace(result.Error) != "" {
			issues = append(issues, fmt.Sprintf("%s result %s error must be empty", label, name))
		}
	}
	for _, name := range requiredNames {
		if !seenNames[name] {
			issues = append(issues, fmt.Sprintf("%s missing required result %q", label, name))
		}
	}
	return issues
}

func validateSuiteReportForTarget(
	path string,
	label string,
	requiredNames []string,
	expectedTarget string,
) []string {
	issues := validateSuiteReport(path, label, requiredNames)
	raw, err := os.ReadFile(path)
	if err != nil {
		return issues
	}
	var report testRunnerReport
	if err := decodeStrictJSON(raw, &report); err != nil {
		return issues
	}
	if strings.TrimSpace(expectedTarget) != "" && report.Target != expectedTarget {
		issues = append(
			issues,
			fmt.Sprintf("%s target = %q, want %s", label, report.Target, expectedTarget),
		)
	}
	issues = append(
		issues,
		validateForbiddenResultNames(report, label, forbiddenSuiteResultNames(expectedTarget))...)
	return issues
}

func validateForbiddenSuiteResults(path string, label string, forbiddenNames []string) []string {
	if len(forbiddenNames) == 0 {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var report testRunnerReport
	if err := decodeStrictJSON(raw, &report); err != nil {
		return nil
	}
	return validateForbiddenResultNames(report, label, forbiddenNames)
}

func validateForbiddenResultNames(
	report testRunnerReport,
	label string,
	forbiddenNames []string,
) []string {
	if len(forbiddenNames) == 0 {
		return nil
	}
	forbidden := map[string]bool{}
	for _, name := range forbiddenNames {
		forbidden[name] = true
	}
	var issues []string
	for _, result := range report.Results {
		name := strings.TrimSpace(result.Name)
		if forbidden[name] {
			issues = append(
				issues,
				fmt.Sprintf("%s contains build-only boundary result %q", label, name),
			)
		}
	}
	return issues
}

func forbiddenSuiteResultNames(triple string) []string {
	switch triple {
	case "linux-x64":
		return []string{
			"x64 stdlib runtime boundary diagnostics",
			"x64 target runtime boundary diagnostics",
			"x64 networking runtime boundary diagnostics",
			"x64 surface/distributed runtime boundary diagnostics",
		}
	default:
		return nil
	}
}

func rejectPaperEvidence(raw []byte, label string) []string {
	lower := strings.ToLower(string(raw))
	forbidden := []string{
		"metadata-only",
		"docs-only",
		"report-only",
		"sidecar-only",
		"fake",
		"mock",
		"placeholder",
		"skipped",
		"skip-only",
	}
	var issues []string
	for _, marker := range forbidden {
		if strings.Contains(lower, marker) {
			issues = append(
				issues,
				fmt.Sprintf("%s contains paper evidence marker %q", label, marker),
			)
		}
	}
	return issues
}

func requiredABINames(triple string) []string {
	switch triple {
	case "linux-x86":
		return requiredX86ABINames()
	case "linux-x64":
		return requiredX64ABINames()
	case "linux-x32":
		return requiredX32ABINames()
	default:
		return nil
	}
}

func requiredX86ABINames() []string {
	return []string{
		"x86 target model",
		"x86 i386 SysV classifier",
		"x86 varargs and sret ABI",
		"x86 pointer FFI object smoke",
		"x86 c_int FFI object smoke",
		"x86 c_uint FFI object smoke",
		"x86 ILP32 native/libc FFI object smoke",
		"x86 ref FFI null-return diagnostics",
		"x86 function-pointer FFI diagnostics",
		"x86 source native scalar diagnostics",
		"x86 stdout executable smoke",
		"x86 stderr fd runtime smoke",
		"x86 allocator executable smoke",
		"x86 allocator failure executable smoke",
		"x86 raw memory bounds executable smoke",
		"x86 raw pointer slot executable smoke",
		"x86 raw pointer offset slot executable smoke",
		"x86 island free executable smoke",
		"x86 stdlib runtime boundary diagnostics",
		"x86 filesystem runtime smoke",
		"x86 filesystem scheduler composition smoke",
		"x86 time runtime smoke",
		"x86 single-actor self-host runtime smoke",
		"x86 single-task self-host runtime smoke",
		"x86 typed-task self-host runtime smoke",
		"x86 staged typed-task self-host runtime smoke",
		"x86 task-group self-host runtime smoke",
		"x86 typed-task-group self-host runtime smoke",
		"x86 actor-state self-host runtime smoke",
		"x86 ctx_switch object smoke",
		"x86 target runtime boundary diagnostics",
		"x86 networking runtime boundary diagnostics",
		"x86 networking lifecycle runtime smoke",
		"x86 surface/distributed runtime boundary diagnostics",
		"x86 pointer atomic ABI width",
		"x86 object ABI smoke",
		"x86 atomic ABI object",
		"x86 executable matrix smoke",
	}
}

func requiredX64ABINames() []string {
	return []string{
		"x64 target model",
		"x64 SysV classifier",
		"x64 SysV varargs and aggregates",
		"x64 source native scalar diagnostics",
		"x64 pointer FFI regression smoke",
		"x64 c_int FFI object smoke",
		"x64 c_uint FFI object smoke",
		"x64 filesystem scheduler composition smoke",
		"x64 networking runtime smoke",
		"x64 scheduler restriction regression smoke",
		"x64 pointer atomic ABI width",
		"x64 object ABI smoke",
		"x64 atomic ABI object",
		"x64 executable matrix smoke",
	}
}

func requiredX32ABINames() []string {
	return []string{
		"x32 target model",
		"x32 SysV classifier",
		"x32 SysV varargs and aggregates",
		"x32 pointer FFI object smoke",
		"x32 c_int FFI object smoke",
		"x32 c_uint FFI object smoke",
		"x32 ILP32 native/libc FFI object smoke",
		"x32 ref FFI null-return diagnostics",
		"x32 function-pointer FFI diagnostics",
		"x32 source native scalar diagnostics",
		"x32 stdout executable smoke",
		"x32 stderr fd runtime smoke",
		"x32 allocator executable smoke",
		"x32 allocator failure executable smoke",
		"x32 raw memory bounds executable smoke",
		"x32 raw pointer slot executable smoke",
		"x32 raw pointer offset slot executable smoke",
		"x32 island free executable smoke",
		"x32 stdlib runtime boundary diagnostics",
		"x32 time runtime smoke",
		"x32 filesystem runtime smoke",
		"x32 filesystem scheduler composition smoke",
		"x32 single-actor self-host runtime smoke",
		"x32 single-task self-host runtime smoke",
		"x32 typed-task self-host runtime smoke",
		"x32 staged typed-task self-host runtime smoke",
		"x32 task-group self-host runtime smoke",
		"x32 typed-task-group self-host runtime smoke",
		"x32 actor-state self-host runtime smoke",
		"x32 ctx_switch object smoke",
		"x32 target runtime boundary diagnostics",
		"x32 networking runtime boundary diagnostics",
		"x32 networking lifecycle runtime smoke",
		"x32 surface/distributed runtime boundary diagnostics",
		"x32 pointer atomic ABI width",
		"x32 object ABI smoke",
		"x32 atomic ABI object",
		"x32 executable matrix smoke",
	}
}

func requiredAtomicNames(triple string) []string {
	prefix := targetPrefix(triple)
	if prefix == "" {
		return nil
	}
	return []string{
		prefix + " atomic object matrix",
		prefix + " pointer atomic object width",
		prefix + " atomic concurrency stress oracle",
	}
}

func requiredFuzzNames(triple string) []string {
	prefix := targetPrefix(triple)
	if prefix == "" {
		return nil
	}
	return []string{prefix + " layout fuzz", prefix + " object signature fuzz"}
}

func requiredRunnerNames(triple string) []string {
	switch triple {
	case "linux-x64", "linux-x86", "linux-x32":
		return []string{
			"runner arithmetic",
			"runner alloc memory",
			"runner filesystem",
			"runner stderr fd",
			"runner time",
			"runner network socket",
			"runner network options",
			"runner task join",
		}
	default:
		return nil
	}
}

func requiredBrutalNames() []string {
	triples := []string{"linux-x86", "linux-x64", "linux-x32"}
	var names []string
	for _, triple := range triples {
		names = append(names, requiredABINames(triple)...)
	}
	for _, triple := range triples {
		names = append(names, requiredAtomicNames(triple)...)
	}
	for _, triple := range triples {
		names = append(names, requiredFuzzNames(triple)...)
	}
	return names
}
