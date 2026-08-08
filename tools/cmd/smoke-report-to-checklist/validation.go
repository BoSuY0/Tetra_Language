package main

import (
	"fmt"
	"strings"

	ctarget "tetra_language/compiler/target"
	"tetra_language/tools/internal/reportdecode"
)

func validateSmokeReportCounts(report *smokeReport) error {
	if report == nil {
		return fmt.Errorf("missing report")
	}
	if report.Total == nil && report.Passed == nil && report.Failed == nil {
		return nil
	}
	if report.Total == nil || report.Passed == nil || report.Failed == nil {
		return fmt.Errorf(
			"smoke report counts incomplete: total, passed, and failed must appear together",
		)
	}
	passed := 0
	for _, c := range report.Cases {
		if c.Pass {
			passed++
		}
	}
	total := len(report.Cases)
	failed := total - passed
	if *report.Total != total || *report.Passed != passed || *report.Failed != failed {
		return fmt.Errorf(
			("smoke report counts mismatch: got total=%d passed=%d failed=%d, " +
				"computed total=%d passed=%d failed=%d"),
			*report.Total,
			*report.Passed,
			*report.Failed,
			total,
			passed,
			failed,
		)
	}
	return nil
}

func parseSmokeReport(raw []byte) (*smokeReport, error) {
	return parseSmokeReportFormat(raw, "auto")
}

func parseSmokeReportFormat(raw []byte, format string) (*smokeReport, error) {
	var report smokeReport
	if err := reportdecode.DecodeStrictFormat(raw, format, &report); err != nil {
		return nil, err
	}
	return &report, nil
}

func validateSmokeReport(report *smokeReport) error {
	if err := validateSmokeReportCounts(report); err != nil {
		return err
	}
	if report.Total == nil && report.Passed == nil && report.Failed == nil {
		return nil
	}
	if err := validateSmokeReportHeader(report); err != nil {
		return err
	}
	seenNames, err := validateSmokeReportCases(report)
	if err != nil {
		return err
	}
	if err := validateRequiredSmokeCases(report.Target, seenNames); err != nil {
		return err
	}
	if !report.IslandsDebug {
		return nil
	}
	if err := validateIslandsDebugTrapEvidence(report.Cases); err != nil {
		return err
	}
	return validateIslandsDebugScopeEvidence(report.Cases, report.IslandsDebugScope)
}

func validateSmokeReportHeader(report *smokeReport) error {
	if report.Target == "" {
		return fmt.Errorf("smoke report missing target")
	}
	if !supportedTarget(report.Target) {
		return fmt.Errorf("smoke report unsupported target %s", report.Target)
	}
	if wantBuildOnly := ctarget.IsBuildOnlyTarget(report.Target); report.BuildOnly != wantBuildOnly {
		return fmt.Errorf(
			"smoke report build_only = %v, want %v for target %s",
			report.BuildOnly,
			wantBuildOnly,
			report.Target,
		)
	}
	if report.Host == "" {
		return fmt.Errorf("smoke report missing host")
	}
	if report.Version == "" {
		return fmt.Errorf("smoke report missing version")
	}
	if !strings.HasPrefix(report.Version, "v") {
		return fmt.Errorf("smoke report version must start with v")
	}
	return nil
}

func validateSmokeReportCases(report *smokeReport) (map[string]bool, error) {
	seenNames := map[string]bool{}
	seenSources := map[string]bool{}
	for _, c := range report.Cases {
		if err := validateSmokeReportCase(report, c, seenNames, seenSources); err != nil {
			return nil, err
		}
	}
	return seenNames, nil
}

func validateSmokeReportCase(
	report *smokeReport,
	c smokeCaseReport,
	seenNames map[string]bool,
	seenSources map[string]bool,
) error {
	if c.Name == "" {
		return fmt.Errorf("smoke report case missing name")
	}
	if seenNames[c.Name] {
		return fmt.Errorf("duplicate smoke report case %s", c.Name)
	}
	seenNames[c.Name] = true
	if c.SrcPath == "" {
		return fmt.Errorf("smoke report case %s missing src_path", c.Name)
	}
	if !strings.HasSuffix(c.SrcPath, ".tetra") {
		return fmt.Errorf("smoke report case %s src_path must be a .tetra file", c.Name)
	}
	if seenSources[c.SrcPath] {
		return fmt.Errorf("duplicate smoke report src_path %s", c.SrcPath)
	}
	seenSources[c.SrcPath] = true
	if c.ExpectedExit < 0 || c.ExpectedExit > 255 {
		return fmt.Errorf(
			"smoke report case %s expected_exit = %d, want 0..255",
			c.Name,
			c.ExpectedExit,
		)
	}
	if err := validateUnsupportedSmokeCase(c); err != nil {
		return err
	}
	if c.Ran && c.ActualExit == nil {
		return fmt.Errorf("smoke report case %s ran without actual_exit", c.Name)
	}
	if report.BuildOnly && c.Ran && report.Runner == "" {
		return fmt.Errorf(
			"smoke report case %s ran for build-only target %s",
			c.Name,
			report.Target,
		)
	}
	if c.ActualExit != nil && (*c.ActualExit < 0 || *c.ActualExit > 255) {
		return fmt.Errorf(
			"smoke report case %s actual_exit = %d, want 0..255",
			c.Name,
			*c.ActualExit,
		)
	}
	if c.Ran && c.Pass && c.ActualExit != nil && *c.ActualExit != c.ExpectedExit {
		return fmt.Errorf(
			"smoke report case %s passed with actual_exit %d, want %d",
			c.Name,
			*c.ActualExit,
			c.ExpectedExit,
		)
	}
	if c.Pass && c.Error != "" {
		return fmt.Errorf("smoke report case %s passed with error text", c.Name)
	}
	return nil
}

func validateUnsupportedSmokeCase(c smokeCaseReport) error {
	if c.Unsupported {
		if c.ExpectedDiagnostic == "" {
			return fmt.Errorf(
				"unsupported smoke report case %s missing expected_diagnostic",
				c.Name,
			)
		}
		if c.Diagnostic == "" {
			return fmt.Errorf("unsupported smoke report case %s missing diagnostic", c.Name)
		}
		if !strings.Contains(c.Diagnostic, c.ExpectedDiagnostic) {
			return fmt.Errorf(
				"unsupported smoke report case %s diagnostic = %q, want containing %q",
				c.Name,
				c.Diagnostic,
				c.ExpectedDiagnostic,
			)
		}
		if c.Ran {
			return fmt.Errorf("unsupported smoke report case %s ran unexpectedly", c.Name)
		}
		if c.ActualExit != nil {
			return fmt.Errorf(
				"unsupported smoke report case %s cannot include actual_exit",
				c.Name,
			)
		}
		if c.OutPath != "" {
			return fmt.Errorf("unsupported smoke report case %s cannot include out_path", c.Name)
		}
		return nil
	}
	if c.ExpectedDiagnostic != "" || c.Diagnostic != "" {
		return fmt.Errorf(
			"smoke report case %s has diagnostic metadata but is not marked unsupported",
			c.Name,
		)
	}
	return nil
}

func validateRequiredSmokeCases(target string, seen map[string]bool) error {
	switch target {
	case "linux-x64", "windows-x64", "macos-x64":
		return validateRequiredSmokeCaseList(target, seen, []string{
			"flow_hello",
			"flow_struct_smoke",
			"flow_islands_smoke",
			"flow_unsafe_cap_mem_smoke",
			"core_async_smoke",
			"core_capability_smoke",
			"core_collections_smoke",
			"core_component_smoke",
			"core_crypto_smoke",
			"core_filesystem_smoke",
			"core_io_smoke",
			"core_math_smoke",
			"core_memory_smoke",
			"core_networking_smoke",
			"core_serialization_smoke",
			"core_slices_smoke",
			"core_strings_smoke",
			"core_sync_smoke",
			"core_testing_smoke",
			"core_time_smoke",
		})
	case "wasm32-wasi", "wasm32-web":
		return validateRequiredSmokeProfileList(target, seen, []string{
			"legacy_hello",
			"effects_io_smoke",
			"ui_web_smoke",
			"dogfood_wasi",
			"dogfood_web_ui",
		})
	default:
		return nil
	}
}

func validateRequiredSmokeCaseList(target string, seen map[string]bool, required []string) error {
	for _, name := range required {
		if !seen[name] {
			return fmt.Errorf(
				"smoke report missing required smoke case %s for target %s",
				name,
				target,
			)
		}
	}
	return nil
}

func validateRequiredSmokeProfileList(
	target string,
	seen map[string]bool,
	required []string,
) error {
	for _, name := range required {
		if !seen[name] {
			return fmt.Errorf(
				"smoke report missing required smoke profile for target %s",
				target,
			)
		}
	}
	return nil
}

func supportedTarget(target string) bool {
	for _, triple := range ctarget.SupportedTriples() {
		if target == triple {
			return true
		}
	}
	for _, triple := range ctarget.BuildOnlyTriples() {
		if target == triple {
			return true
		}
	}
	return false
}
