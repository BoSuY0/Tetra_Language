package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/outputformat"
	"tetra_language/internal/strictjson"
	"tetra_language/internal/surface2frame"
	"tetra_language/internal/surface2golden"
	"tetra_language/internal/surface2performance"
	"tetra_language/tools/validators/surface"
	"tetra_language/tools/validators/surfaceinspector"
	"time"
)

// ---- doctor.go ----

type doctorReport struct {
	Status string        `json:"status"`
	Checks []doctorCheck `json:"checks"`
}

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func runDoctor(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "doctor accepts at most one path")
		return 2
	}
	report := doctorReport{}
	if fs.NArg() == 1 {
		report = buildProjectDoctorReport(fs.Arg(0))
	} else if ctx, err := discoverCLIProject("."); err == nil && ctx != nil && ctx.Found {
		report = buildProjectDoctorReport(ctx.Root)
	} else {
		report = buildDoctorReport()
	}
	switch *format {
	case "text", "":
		fmt.Fprintf(stdout, "Tetra doctor: %s\n", report.Status)
		for _, check := range report.Checks {
			if check.Detail == "" {
				fmt.Fprintf(stdout, "  %s: %s\n", check.Name, check.Status)
			} else {
				fmt.Fprintf(stdout, "  %s: %s (%s)\n", check.Name, check.Status, check.Detail)
			}
		}
	case "json", "toon":
		if err := outputformat.WriteStructured(stdout, *format, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
	if report.Status != "pass" {
		return 1
	}
	return 0
}

func buildProjectDoctorReport(start string) doctorReport {
	ctx, err := discoverCLIProject(start)
	if err != nil {
		return doctorReport{
			Status: "fail",
			Checks: []doctorCheck{failCheck("project capsule", err.Error())},
		}
	}
	if ctx == nil || !ctx.Found {
		return doctorReport{
			Status: "fail",
			Checks: []doctorCheck{failCheck("project capsule", "not found")},
		}
	}
	checks := []doctorCheck{
		passCheck("version", compiler.Version()),
		passCheck("project root", ctx.Root),
		passCheck("project capsule", ctx.CapsulePath),
		passCheck("project entry", ctx.EntryPath),
	}
	sourcePaths := existingProjectSourcePaths(ctx)
	if len(sourcePaths) == 0 {
		checks = append(checks, failCheck("project source roots", "no existing source roots"))
	} else {
		var rels []string
		for _, path := range sourcePaths {
			rel, err := filepath.Rel(ctx.Root, path)
			if err != nil {
				rels = append(rels, filepath.ToSlash(path))
				continue
			}
			rels = append(rels, filepath.ToSlash(rel))
		}
		checks = append(checks, passCheck("project source roots", strings.Join(rels, ", ")))
	}
	if len(ctx.DependencyRoots) == 0 {
		checks = append(checks, passCheck("project dependencies", "none"))
	} else {
		checks = append(
			checks,
			passCheck("project dependencies", fmt.Sprintf("%d root(s)", len(ctx.DependencyRoots))),
		)
	}
	if ctx.LockPath == "" {
		checks = append(
			checks,
			passCheck(
				"project lock",
				"not present; run "+projectSyncRepairCommand(ctx.Root, "", false),
			),
		)
	} else if err := validateDiscoveredProjectLock(ctx, ""); err != nil {
		checks = append(checks, failCheck("project lock", err.Error()))
	} else {
		checks = append(checks, passCheck("project lock", ctx.LockPath))
	}
	return doctorReport{Status: doctorStatus(checks), Checks: checks}
}

func buildDoctorReport() doctorReport {
	checks := []doctorCheck{
		passCheck("version", compiler.Version()),
		passCheck("supported targets", strings.Join(ctarget.SupportedTriples(), ", ")),
		passCheck("build-only targets", strings.Join(ctarget.BuildOnlyTriples(), ", ")),
		passCheck("planned targets", strings.Join(ctarget.PlannedTriples(), ", ")),
	}
	root, err := findRepoRoot()
	if err != nil {
		checks = append(checks, failCheck("repo root", err.Error()))
		return doctorReport{Status: doctorStatus(checks), Checks: checks}
	}
	return buildDoctorReportForRootWithChecks(root, checks)
}

func buildDoctorReportForRoot(root string) doctorReport {
	checks := []doctorCheck{
		passCheck("version", compiler.Version()),
		passCheck("supported targets", strings.Join(ctarget.SupportedTriples(), ", ")),
		passCheck("build-only targets", strings.Join(ctarget.BuildOnlyTriples(), ", ")),
		passCheck("planned targets", strings.Join(ctarget.PlannedTriples(), ", ")),
	}
	return buildDoctorReportForRootWithChecks(root, checks)
}

func buildDoctorReportForRootWithChecks(root string, checks []doctorCheck) doctorReport {
	checks = append(checks,
		passCheck("repo root", root),
		pathCheck(root, "__rt/actors_sysv.tetra"),
		pathCheck(root, "__rt/actors_win64.tetra"),
		pathCheck(root, "compiler/selfhostrt/actors_sysv.tetra"),
		pathCheck(root, "compiler/selfhostrt/actors_win64.tetra"),
		pathCheck(root, "examples/flow/flow_hello.tetra"),
		pathCheck(root, "docs/generated/manifest.json"),
		manifestVersionCheck(root),
		manifestSurfaceCheck(root),
		smokeSourcesCheck(root),
		runtimeExportsCheck(root),
		targetMetadataCheck(),
		toolingCommandsCheck(),
	)
	return doctorReport{Status: doctorStatus(checks), Checks: checks}
}

func manifestVersionCheck(root string) doctorCheck {
	path := filepath.Join(root, filepath.FromSlash("docs/generated/manifest.json"))
	raw, err := os.ReadFile(path)
	if err != nil {
		return failCheck("docs manifest version", err.Error())
	}
	var manifest struct {
		CompilerVersion string `json:"compiler_version"`
	}
	if err := strictjson.DecodeExtensible(raw, &manifest, strictjson.DefaultLimits()); err != nil {
		return failCheck("docs manifest version", err.Error())
	}
	if manifest.CompilerVersion != compiler.Version() {
		return failCheck(
			"docs manifest version",
			fmt.Sprintf("got %s want %s", manifest.CompilerVersion, compiler.Version()),
		)
	}
	return passCheck("docs manifest version", manifest.CompilerVersion)
}

func manifestSurfaceCheck(root string) doctorCheck {
	path := filepath.Join(root, filepath.FromSlash("docs/generated/manifest.json"))
	raw, err := os.ReadFile(path)
	if err != nil {
		return failCheck("docs manifest surface", err.Error())
	}
	var manifest struct {
		Formats []struct {
			Extension string `json:"extension,omitempty"`
			FileName  string `json:"file_name,omitempty"`
			Role      string `json:"role"`
			Primary   bool   `json:"primary,omitempty"`
			Legacy    bool   `json:"legacy,omitempty"`
		} `json:"formats"`
		Targets []struct {
			Triple string `json:"triple"`
		} `json:"targets"`
		RuntimeABI struct {
			ActorsSupportedTargets []string `json:"actors_supported_targets"`
			ActorsRequiredSymbols  []string `json:"actors_required_symbols"`
			TimeRequiredSymbols    []string `json:"time_required_symbols"`
		} `json:"runtime_abi"`
	}
	if err := strictjson.DecodeExtensible(raw, &manifest, strictjson.DefaultLimits()); err != nil {
		return failCheck("docs manifest surface", err.Error())
	}
	formatKeys := map[string]bool{}
	var sourcePrimary, sourceLegacy bool
	for _, format := range manifest.Formats {
		key := format.Extension
		if key == "" {
			key = format.FileName
		}
		formatKeys[key] = true
		if key == compiler.T4SourceExtension && format.Role == "source" && format.Primary {
			sourcePrimary = true
		}
		if key == compiler.LegacyTetraSourceExtension && format.Role == "source" && format.Legacy {
			sourceLegacy = true
		}
	}
	requiredFormats := []string{
		compiler.T4SourceExtension,
		compiler.TodexFragmentExtension,
		compiler.T4SeedExtension,
		compiler.T4InterfaceExtension,
		compiler.T4ProofExtension,
		compiler.T4ReplayExtension,
		compiler.T4QuestExtension,
		compiler.NeedMapExtension,
		compiler.SemanticLockFileName,
	}
	for _, key := range requiredFormats {
		if !formatKeys[key] {
			return failCheck("docs manifest surface", "missing format "+key)
		}
	}
	if !sourcePrimary || !sourceLegacy {
		return failCheck("docs manifest surface", "missing source format primary/legacy markers")
	}
	var targetTriples []string
	for _, target := range manifest.Targets {
		targetTriples = append(targetTriples, target.Triple)
	}
	var buildableTargets []string
	for _, target := range ctarget.AllBuildable() {
		buildableTargets = append(buildableTargets, target.Triple)
	}
	if !sameStringSet(targetTriples, buildableTargets) {
		return failCheck(
			"docs manifest surface",
			fmt.Sprintf(
				"targets got %s want %s",
				strings.Join(sortedDoctorStrings(targetTriples), ", "),
				strings.Join(sortedDoctorStrings(buildableTargets), ", "),
			),
		)
	}
	if !sameStringSet(manifest.RuntimeABI.ActorsSupportedTargets, ctarget.ActorRuntimeTriples()) {
		return failCheck(
			"docs manifest surface",
			fmt.Sprintf(
				"actors targets got %s want %s",
				strings.Join(sortedDoctorStrings(manifest.RuntimeABI.ActorsSupportedTargets), ", "),
				strings.Join(sortedDoctorStrings(ctarget.ActorRuntimeTriples()), ", "),
			),
		)
	}
	if !sameStringSet(manifest.RuntimeABI.ActorsRequiredSymbols, actorRuntimeSymbols()) {
		return failCheck(
			"docs manifest surface",
			fmt.Sprintf(
				"runtime symbols got %s want %s",
				strings.Join(sortedDoctorStrings(manifest.RuntimeABI.ActorsRequiredSymbols), ", "),
				strings.Join(sortedDoctorStrings(actorRuntimeSymbols()), ", "),
			),
		)
	}
	if !sameStringSet(manifest.RuntimeABI.TimeRequiredSymbols, timeRuntimeSymbols()) {
		return failCheck(
			"docs manifest surface",
			fmt.Sprintf(
				"time runtime symbols got %s want %s",
				strings.Join(sortedDoctorStrings(manifest.RuntimeABI.TimeRequiredSymbols), ", "),
				strings.Join(sortedDoctorStrings(timeRuntimeSymbols()), ", "),
			),
		)
	}
	return passCheck(
		"docs manifest surface",
		fmt.Sprintf(
			"%d formats, %d targets, %d runtime symbols",
			len(manifest.Formats),
			len(targetTriples),
			len(actorRuntimeSymbols())+len(timeRuntimeSymbols()),
		),
	)
}

func smokeSourcesCheck(root string) doctorCheck {
	seenNames := map[string]bool{}
	seenSources := map[string]bool{}
	var missing []string
	var duplicates []string
	cases := smokeCases(true)
	for _, c := range cases {
		if seenNames[c.name] {
			duplicates = append(duplicates, "name:"+c.name)
		}
		seenNames[c.name] = true
		if seenSources[c.srcPath] {
			duplicates = append(duplicates, "src:"+c.srcPath)
		}
		seenSources[c.srcPath] = true
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(c.srcPath))); err != nil {
			missing = append(missing, c.srcPath)
		}
	}
	if len(missing) > 0 || len(duplicates) > 0 {
		sort.Strings(missing)
		sort.Strings(duplicates)
		parts := []string{}
		if len(missing) > 0 {
			parts = append(parts, "missing "+strings.Join(missing, ", "))
		}
		if len(duplicates) > 0 {
			parts = append(parts, "duplicate "+strings.Join(duplicates, ", "))
		}
		return failCheck("smoke sources", strings.Join(parts, "; "))
	}
	return passCheck("smoke sources", fmt.Sprintf("%d sources", len(cases)))
}

func runtimeExportsCheck(root string) doctorCheck {
	paths := []string{
		"__rt/actors_sysv.tetra",
		"__rt/actors_win64.tetra",
		"compiler/selfhostrt/actors_sysv.tetra",
		"compiler/selfhostrt/actors_win64.tetra",
	}
	required := append(actorRuntimeSymbols(), timeRuntimeSymbols()...)
	var missing []string
	for _, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			missing = append(missing, rel+": "+err.Error())
			continue
		}
		text := string(raw)
		for _, symbol := range required {
			if !strings.Contains(text, "@export("+strconv.Quote(symbol)+")") {
				missing = append(missing, rel+":"+symbol)
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return failCheck("runtime exports", strings.Join(missing, ", "))
	}
	return passCheck(
		"runtime exports",
		fmt.Sprintf("%d files, %d symbols", len(paths), len(required)),
	)
}

func targetMetadataCheck() doctorCheck {
	entries := buildTargetReportEntries()
	seen := map[string]bool{}
	buildOnlyCount := 0
	for _, entry := range entries {
		if seen[entry.Triple] {
			return failCheck("target metadata", "duplicate target "+entry.Triple)
		}
		seen[entry.Triple] = true
		tgt, err := ctarget.Parse(entry.Triple)
		if err != nil {
			return failCheck("target metadata", err.Error())
		}
		if entry.OS != tgt.OS.String() || entry.Arch != tgt.Arch.String() ||
			entry.ABI != tgt.ABI.String() ||
			entry.DataModel != tgt.DataModel.String() ||
			entry.Format != tgt.Format.String() {
			return failCheck("target metadata", fmt.Sprintf("%s metadata mismatch", entry.Triple))
		}
		if entry.PointerWidthBits != tgt.PointerWidthBits ||
			entry.RegisterWidthBits != tgt.RegisterWidthBits ||
			entry.NativeIntWidthBits != tgt.NativeIntWidthBits {
			return failCheck(
				"target metadata",
				fmt.Sprintf("%s width metadata mismatch", entry.Triple),
			)
		}
		if entry.Endian != tgt.Endian.String() ||
			entry.StackAlignmentBytes != tgt.StackAlignmentBytes ||
			entry.MaxAtomicWidthBits != tgt.MaxAtomicWidthBits {
			return failCheck(
				"target metadata",
				fmt.Sprintf("%s layout metadata mismatch", entry.Triple),
			)
		}
		if !sameDoctorInts(entry.AtomicWidthBits, tgt.AtomicWidthBits()) ||
			entry.AtomicPointerWidthBits != atomicPointerWidthBits(tgt) {
			return failCheck(
				"target metadata",
				fmt.Sprintf("%s atomic metadata mismatch", entry.Triple),
			)
		}
		if entry.UnsupportedReason != tgt.UnsupportedReason {
			return failCheck(
				"target metadata",
				fmt.Sprintf(
					"%s unsupported_reason got %q want %q",
					entry.Triple,
					entry.UnsupportedReason,
					tgt.UnsupportedReason,
				),
			)
		}
		if entry.ExeExt != tgt.ExeExt {
			return failCheck(
				"target metadata",
				fmt.Sprintf("%s exe_ext got %q want %q", entry.Triple, entry.ExeExt, tgt.ExeExt),
			)
		}
		buildOnly := ctarget.IsBuildOnlyTarget(entry.Triple)
		if entry.BuildOnly != buildOnly {
			return failCheck(
				"target metadata",
				fmt.Sprintf(
					"%s build_only got %v want %v",
					entry.Triple,
					entry.BuildOnly,
					buildOnly,
				),
			)
		}
		if err := validateDoctorTargetRunMetadata(entry, tgt, buildOnly); err != nil {
			return failCheck("target metadata", err.Error())
		}
		if buildOnly {
			buildOnlyCount++
		}
	}
	wantCount := len(
		ctarget.SupportedTriples(),
	) + len(
		ctarget.BuildOnlyTriples(),
	) + len(
		ctarget.PlannedTriples(),
	)
	if len(entries) != wantCount {
		return failCheck(
			"target metadata",
			fmt.Sprintf("got %d targets want %d", len(entries), wantCount),
		)
	}
	return passCheck(
		"target metadata",
		fmt.Sprintf("%d targets, %d build-only", len(entries), buildOnlyCount),
	)
}

func validateDoctorTargetRunMetadata(
	entry targetReportEntry,
	tgt ctarget.Target,
	buildOnly bool,
) error {
	if entry.RunMode != tgt.RunMode.String() {
		return fmt.Errorf(
			"%s run_mode got %q want %q",
			entry.Triple,
			entry.RunMode,
			tgt.RunMode.String(),
		)
	}
	switch tgt.RunMode {
	case ctarget.RunModeHostNative:
		if buildOnly {
			return fmt.Errorf("%s host_native run mode cannot be build-only", entry.Triple)
		}
		if entry.RunRunner != "" {
			return fmt.Errorf("%s run_runner got %q want empty", entry.Triple, entry.RunRunner)
		}
		if !entry.RunSupported && entry.RunUnsupportedReason == "" {
			return fmt.Errorf(
				"%s run_unsupported_reason is required when run_supported is false",
				entry.Triple,
			)
		}
	case ctarget.RunModeHostProbed:
		if !buildOnly {
			return fmt.Errorf("%s host_probed run mode must be build-only", entry.Triple)
		}
		if entry.RunRunner != "" {
			return fmt.Errorf("%s run_runner got %q want empty", entry.Triple, entry.RunRunner)
		}
		if entry.RunSupported {
			if entry.RunUnsupportedReason != "" {
				return fmt.Errorf(
					"%s run_unsupported_reason got %q want empty when host probe is supported",
					entry.Triple,
					entry.RunUnsupportedReason,
				)
			}
			return nil
		}
		if !strings.Contains(entry.RunUnsupportedReason, "no host fallback") {
			return fmt.Errorf(
				"%s run_unsupported_reason must explain host probe failure and no fallback",
				entry.Triple,
			)
		}
	case ctarget.RunModeWASIRunner:
		if entry.Triple != "wasm32-wasi" || buildOnly {
			return fmt.Errorf(
				"%s wasi_runner mode is only valid for wasm32-wasi supported target",
				entry.Triple,
			)
		}
		if entry.RunSupported {
			if entry.RunRunner != "wasmtime" && entry.RunRunner != "node-wasi" {
				return fmt.Errorf(
					"%s run_runner got %q want wasmtime or node-wasi",
					entry.Triple,
					entry.RunRunner,
				)
			}
			if entry.RunUnsupportedReason != "" {
				return fmt.Errorf(
					"%s run_unsupported_reason got %q want empty when runner is available",
					entry.Triple,
					entry.RunUnsupportedReason,
				)
			}
			return nil
		}
		if entry.RunRunner != "" {
			return fmt.Errorf(
				"%s run_runner got %q want empty when runner is unavailable",
				entry.Triple,
				entry.RunRunner,
			)
		}
		if !strings.Contains(entry.RunUnsupportedReason, "missing WASI runner") {
			return fmt.Errorf(
				"%s run_unsupported_reason must explain missing WASI runner",
				entry.Triple,
			)
		}
	case ctarget.RunModeWebRunner:
		if entry.Triple != "wasm32-web" || buildOnly {
			return fmt.Errorf(
				"%s web_runner mode is only valid for wasm32-web supported target",
				entry.Triple,
			)
		}
		if entry.RunSupported {
			if entry.RunRunner == "" {
				return fmt.Errorf(
					"%s run_runner is required when web runner is available",
					entry.Triple,
				)
			}
			if entry.RunUnsupportedReason != "" {
				return fmt.Errorf(
					"%s run_unsupported_reason got %q want empty when web runner is available",
					entry.Triple,
					entry.RunUnsupportedReason,
				)
			}
			return nil
		}
		if entry.RunRunner != "" {
			return fmt.Errorf("%s run_runner got %q want empty", entry.Triple, entry.RunRunner)
		}
		if !strings.Contains(entry.RunUnsupportedReason, "web runner unavailable") &&
			!strings.Contains(entry.RunUnsupportedReason, "browser runner unavailable") &&
			!strings.Contains(entry.RunUnsupportedReason, "missing web runtime runner") &&
			!strings.Contains(entry.RunUnsupportedReason, "missing web node helper") {
			return fmt.Errorf(
				"%s run_unsupported_reason must explain missing web runner",
				entry.Triple,
			)
		}
	case ctarget.RunModeUnsupported:
		if !buildOnly {
			return fmt.Errorf("%s unsupported run mode must be build-only", entry.Triple)
		}
		if entry.RunSupported {
			return fmt.Errorf("%s run_supported got true for unsupported run mode", entry.Triple)
		}
		if entry.RunRunner != "" {
			return fmt.Errorf("%s run_runner got %q want empty", entry.Triple, entry.RunRunner)
		}
		if entry.RunUnsupportedReason == "" {
			return fmt.Errorf(
				"%s run_unsupported_reason is required for unsupported run mode",
				entry.Triple,
			)
		}
	default:
		return fmt.Errorf("%s has unsupported run_mode %q", entry.Triple, tgt.RunMode.String())
	}
	return nil
}

func sameDoctorInts(a []int, b []int) bool {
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

func toolingCommandsCheck() doctorCheck {
	commands := []string{
		"check",
		"build",
		"run",
		"fmt",
		"test",
		"doc",
		"interface",
		"smoke",
		"targets",
		"formats",
		"doctor",
		"actor-net",
		"project",
		"new",
		"lsp",
		"eco",
		"clean",
		"version",
	}
	if len(commands) == 0 {
		return failCheck("tooling commands", "no commands registered")
	}
	return passCheck("tooling commands", strings.Join(commands, ", "))
}

func actorRuntimeSymbols() []string {
	return []string{
		"__tetra_entry",
		"__tetra_actor_spawn",
		"__tetra_actor_send",
		"__tetra_actor_send_msg",
		"__tetra_actor_send_begin",
		"__tetra_actor_send_slot",
		"__tetra_actor_send_commit",
		"__tetra_actor_recv",
		"__tetra_actor_recv_msg",
		"__tetra_actor_recv_poll",
		"__tetra_actor_recv_until",
		"__tetra_actor_recv_msg_until",
		"__tetra_actor_recv_begin",
		"__tetra_actor_recv_slot",
		"__tetra_actor_recv_count",
		"__tetra_actor_self",
		"__tetra_actor_sender",
		"__tetra_actor_yield_now",
	}
}

func timeRuntimeSymbols() []string {
	return []string{
		"__tetra_time_now_ms",
		"__tetra_sleep_ms",
		"__tetra_sleep_until_ms",
		"__tetra_deadline_ms",
		"__tetra_timer_ready_ms",
	}
}

func sameStringSet(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		seen[s]--
		if seen[s] < 0 {
			return false
		}
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func sortedDoctorStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func pathCheck(root string, rel string) doctorCheck {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		return failCheck(rel, err.Error())
	}
	return passCheck(rel, "found")
}

func passCheck(name string, detail string) doctorCheck {
	return doctorCheck{Name: name, Status: "pass", Detail: detail}
}

func failCheck(name string, detail string) doctorCheck {
	return doctorCheck{Name: name, Status: "fail", Detail: detail}
}

func doctorStatus(checks []doctorCheck) string {
	for _, check := range checks {
		if check.Status != "pass" {
			return "fail"
		}
	}
	return "pass"
}

// ---- interface.go ----

func runInterface(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("interface", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("o", "", "output .t4i path; stdout when empty")
	checkMode := fs.Bool("check", false, "check that the .t4i public API hash matches the source")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	if fs.NArg() != 1 {
		writeValidationDiagnostic(stderr, *diagnostics, "interface requires exactly one input path")
		return 2
	}
	inputPath := fs.Arg(0)
	if *checkMode {
		path := *outPath
		if path == "" {
			path = compiler.InterfaceOutputPath(inputPath)
		}
		src, err := os.ReadFile(inputPath)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		iface, err := os.ReadFile(path)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if err := compiler.ValidateInterfaceAgainstSource(src, iface, inputPath); err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		fmt.Fprintf(stdout, "Interface current: %s\n", path)
		return 0
	}
	docs, err := compiler.GenerateInterfaceFile(inputPath)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if *outPath == "" {
		fmt.Fprint(stdout, string(docs))
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if err := os.WriteFile(*outPath, docs, 0o644); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote interface: %s\n", *outPath)
	return 0
}

// ---- metadata.go ----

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
	UIRuntimeStatus          string   `json:"ui_runtime_status"`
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

type formatsReport struct {
	Formats []compiler.FormatInfo `json:"formats"`
}

type featuresReport struct {
	Schema   string                 `json:"schema"`
	Version  string                 `json:"version"`
	Features []compiler.FeatureInfo `json:"features"`
}

func runTargets(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("targets", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "targets does not accept positional arguments")
		return 2
	}
	report := targetsReport{
		Supported: ctarget.SupportedTriples(),
		BuildOnly: ctarget.BuildOnlyTriples(),
		Planned:   ctarget.PlannedTriples(),
		Targets:   buildTargetReportEntries(),
	}
	switch *format {
	case "text", "":
		fmt.Fprintln(stdout, "Supported targets:")
		for _, triple := range report.Supported {
			fmt.Fprintf(stdout, "  %s\n", describeTargetForText(triple))
		}
		fmt.Fprintln(stdout, "Build-only targets:")
		for _, triple := range report.BuildOnly {
			fmt.Fprintf(stdout, "  %s\n", describeTargetForText(triple))
		}
		fmt.Fprintln(stdout, "Planned targets:")
		for _, triple := range report.Planned {
			fmt.Fprintf(stdout, "  %s\n", triple)
		}
		return 0
	case "json", "toon":
		if err := outputformat.WriteStructured(stdout, *format, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

func runFeatures(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("features", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "features does not accept positional arguments")
		return 2
	}
	report := featuresReport{
		Schema:   "tetra.features.v1",
		Version:  compiler.Version(),
		Features: compiler.FeatureRegistry(),
	}
	switch *format {
	case "text", "":
		fmt.Fprintf(stdout, "Tetra features (%s):\n", report.Version)
		for _, feature := range report.Features {
			fmt.Fprintf(stdout, "  %s [%s] - %s\n", feature.ID, feature.Status, feature.Name)
		}
		return 0
	case "json", "toon":
		if err := outputformat.WriteStructured(stdout, *format, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

func runFormats(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("formats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "formats does not accept positional arguments")
		return 2
	}
	report := formatsReport{Formats: compiler.T4Formats()}
	switch *format {
	case "text", "":
		fmt.Fprintln(stdout, "T4 formats:")
		for _, item := range report.Formats {
			suffix := item.Extension
			if suffix == "" {
				suffix = item.FileName
			}
			markers := []string{item.Role}
			if item.Primary {
				markers = append(markers, "primary")
			}
			if item.Legacy {
				markers = append(markers, "legacy")
			}
			fmt.Fprintf(stdout, "  %s - %s (%s)\n", suffix, item.Name, strings.Join(markers, ", "))
		}
		return 0
	case "json", "toon":
		if err := outputformat.WriteStructured(stdout, *format, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

func buildTargetReportEntries() []targetReportEntry {
	host, hostOK := hostTarget()
	triples := append([]string{}, ctarget.SupportedTriples()...)
	triples = append(triples, ctarget.BuildOnlyTriples()...)
	triples = append(triples, ctarget.PlannedTriples()...)
	out := make([]targetReportEntry, 0, len(triples))
	for _, triple := range triples {
		tgt, err := ctarget.Parse(triple)
		if err != nil {
			continue
		}
		buildOnly := ctarget.IsBuildOnlyTarget(tgt.Triple)
		runSupported, runRunner, runUnsupportedReason := targetRunSupport(tgt, host, hostOK)
		out = append(out, targetReportEntry{
			Triple:                   tgt.Triple,
			Status:                   tgt.Status.String(),
			OS:                       tgt.OS.String(),
			Arch:                     tgt.Arch.String(),
			ABI:                      tgt.ABI.String(),
			DataModel:                tgt.DataModel.String(),
			Format:                   tgt.Format.String(),
			ExeExt:                   tgt.ExeExt,
			BuildOnly:                buildOnly,
			RunMode:                  tgt.RunMode.String(),
			RunRunner:                runRunner,
			RunSupported:             runSupported,
			RunUnsupportedReason:     runUnsupportedReason,
			UIRuntimeContract:        ctarget.UIRuntimeContract(tgt.Triple),
			UIRuntimeStatus:          ctarget.UIRuntimeStatus(tgt.Triple),
			UIRuntimeEvidence:        ctarget.UIRuntimeEvidence(tgt.Triple),
			PointerWidthBits:         tgt.PointerWidthBits,
			RegisterWidthBits:        tgt.RegisterWidthBits,
			NativeIntWidthBits:       tgt.NativeIntWidthBits,
			Endian:                   tgt.Endian.String(),
			StackAlignmentBytes:      tgt.StackAlignmentBytes,
			MaxAtomicWidthBits:       tgt.MaxAtomicWidthBits,
			AtomicWidthBits:          tgt.AtomicWidthBits(),
			AtomicPointerWidthBits:   atomicPointerWidthBits(tgt),
			UnsupportedReason:        tgt.UnsupportedReason,
			RuntimeStatus:            tgt.RuntimeStatus,
			StdlibStatus:             tgt.StdlibStatus,
			FFIStatus:                tgt.FFIStatus,
			MemoryBuild:              tgt.MemoryBuild,
			MemoryLower:              tgt.MemoryLower,
			MemoryRun:                tgt.MemoryRun,
			MemoryRawDiagnostics:     tgt.MemoryRawDiagnostics,
			MemoryRegionLowering:     tgt.MemoryRegionLowering,
			MemoryAlignmentSemantics: tgt.MemoryAlignmentSemantics,
			MemoryClaimLevel:         tgt.MemoryClaimLevel,
			RunnerProbeCommand:       tgt.RunnerProbeCommand,
			ReleaseGate:              tgt.ReleaseGate,
			EvidenceArtifacts:        append([]string(nil), tgt.EvidenceArtifacts...),
			SyscallInstruction:       tgt.SyscallInstruction,
			SyscallNumbering:         tgt.SyscallNumbering,
			SyscallArgRegisters:      append([]string(nil), tgt.SyscallArgRegisters...),
			SyscallErrorRange:        tgt.SyscallErrorRange,
			SupportsDebugInfo:        tgt.SupportsDebugInfo,
			SupportsReleaseOptimize:  tgt.SupportsReleaseOptimize,
		})
	}
	return out
}

func atomicPointerWidthBits(tgt ctarget.Target) int {
	layout, err := tgt.AtomicPointerLayout()
	if err != nil {
		return 0
	}
	return layout.WidthBits
}

func targetRunSupport(tgt ctarget.Target, host string, hostOK bool) (bool, string, string) {
	switch tgt.RunMode {
	case ctarget.RunModeHostNative:
		if hostOK && host == tgt.Triple {
			return true, "", ""
		}
		return false, "", fmt.Sprintf(
			"%s cannot run on host %s/%s",
			tgt.Triple,
			runtime.GOOS,
			runtime.GOARCH,
		)
	case ctarget.RunModeHostProbed:
		if !ctarget.IsBuildOnlyTarget(tgt.Triple) {
			return false, "", fmt.Sprintf(
				"%s host_probed run mode is only valid for build-only native targets",
				tgt.Triple,
			)
		}
		if canRunBuildOnlyNativeTargetOnHost(tgt) {
			return true, "", ""
		}
		return false, "", buildOnlyNativeRunUnsupportedReason(tgt)
	case ctarget.RunModeWASIRunner:
		runner, err := discoverWASIRunner("")
		if err != nil {
			return false, "", err.Error()
		}
		return true, runner.Name, ""
	case ctarget.RunModeWebRunner:
		runner, err := discoverWebRunner()
		if err != nil {
			return false, "", err.Error()
		}
		return true, runner, ""
	case ctarget.RunModeUnsupported:
		if tgt.UnsupportedReason != "" {
			return false, "", tgt.UnsupportedReason
		}
		return false, "", fmt.Sprintf("%s has unsupported runtime mode", tgt.Triple)
	default:
		return false, "", fmt.Sprintf(
			"%s has unknown runtime mode %s",
			tgt.Triple,
			tgt.RunMode.String(),
		)
	}
}

func describeTargetForText(triple string) string {
	tgt, err := ctarget.Parse(triple)
	if err != nil {
		return triple
	}
	parts := []string{
		triple,
		"os=" + tgt.OS.String(),
		"arch=" + tgt.Arch.String(),
		"abi=" + tgt.ABI.String(),
		"data_model=" + tgt.DataModel.String(),
		"format=" + tgt.Format.String(),
		fmt.Sprintf("ptr=%d", tgt.PointerWidthBits),
		fmt.Sprintf("reg=%d", tgt.RegisterWidthBits),
		fmt.Sprintf("native_int=%d", tgt.NativeIntWidthBits),
		"endian=" + tgt.Endian.String(),
	}
	if tgt.ExeExt != "" {
		parts = append(parts, "exe_ext="+tgt.ExeExt)
	}
	if ctarget.IsBuildOnlyTarget(triple) {
		parts = append(parts, "build-only")
	}
	if tgt.RunMode != ctarget.RunModeUnknown {
		parts = append(parts, "run_mode="+tgt.RunMode.String())
	}
	if tgt.UnsupportedReason != "" {
		parts = append(parts, "unsupported_reason="+tgt.UnsupportedReason)
	}
	return strings.Join(parts, " ")
}

// ---- new_app.go ----

func runNew(args []string, stdout io.Writer, stderr io.Writer) int {
	if isHelpArgs(args) {
		fmt.Fprintln(stdout, "usage: tetra new {app|surface-app} [options] <NameOrPath>")
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "new requires a template")
		return 2
	}
	switch args[0] {
	case "app":
		return runNewAppArgs(args[1:], stdout, stderr)
	case "surface-app":
		return runNewSurfaceAppArgs(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown new template %q\n", args[0])
		return 2
	}
}

type newAppOptions struct {
	WriteLock bool
}

func runNewAppArgs(args []string, stdout io.Writer, stderr io.Writer) int {
	if isHelpArgs(args) {
		fmt.Fprintln(stdout, "usage: tetra new app [--lock] <NameOrPath>")
		return 0
	}
	var path string
	var opt newAppOptions
	for _, arg := range args {
		switch arg {
		case "--lock":
			opt.WriteLock = true
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown new app option %q\n", arg)
				return 2
			}
			if path != "" {
				fmt.Fprintln(stderr, "usage: tetra new app [--lock] <NameOrPath>")
				return 2
			}
			path = arg
		}
	}
	if path == "" {
		fmt.Fprintln(stderr, "usage: tetra new app [--lock] <NameOrPath>")
		return 2
	}
	return runNewApp(path, opt, stdout, stderr)
}

func runNewApp(path string, opt newAppOptions, stdout io.Writer, stderr io.Writer) int {
	if strings.TrimSpace(path) == "" {
		fmt.Fprintln(stderr, "new app requires a name or path")
		return 2
	}
	targetDir := filepath.Clean(filepath.FromSlash(path))
	if _, err := os.Stat(targetDir); err == nil {
		fmt.Fprintf(stderr, "%s already exists\n", targetDir)
		return 2
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(stderr, err)
		return 1
	}
	name := capsuleNameFromPath(targetDir)
	if name == "" {
		fmt.Fprintln(stderr, "new app requires a valid app name")
		return 2
	}
	target := defaultTarget()
	files := map[string]string{
		"Capsule.t4": fmt.Sprintf(`manifest "tetra.capsule.v1"
capsule %s:
    id "tetra://apps/%s"
    version "0.1.0"
    entry "src/main.t4"
    source "src"
    source "tests"
    target "%s"
    permission "io"
`, name, capsuleSlug(name), target),
		"src/main.t4": `func main() -> Int:
    return 0
`,
		"tests/main_test.t4": `test "main returns success":
    expect 40 + 2 == 42
`,
		"README.md": fmt.Sprintf(`# %s

Run:

`+"```bash"+`
tetra check .
tetra build .
tetra run .
tetra test .
`+"```"+`
`, name),
	}
	for rel, content := range files {
		full := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "Created app: %s\n", targetDir)
	if opt.WriteLock {
		lockPath := filepath.Join(targetDir, compiler.SemanticLockFileName)
		if err := buildCapsuleArtifacts(filepath.Join(
			targetDir,
			compiler.CapsuleFileName,
		), capsuleArtifactBuildOptions{
			LockPath: lockPath,
			Jobs:     1,
		}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Created lock: %s\n", lockPath)
	}
	return 0
}

func capsuleNameFromPath(path string) string {
	name := filepath.Base(filepath.Clean(path))
	var b strings.Builder
	capitalizeNext := true
	for _, r := range name {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if b.Len() == 0 && r >= '0' && r <= '9' {
				b.WriteByte('T')
			}
			if capitalizeNext && r >= 'a' && r <= 'z' {
				r = r - 'a' + 'A'
			}
			b.WriteRune(r)
			capitalizeNext = false
			continue
		}
		capitalizeNext = true
	}
	return b.String()
}

func capsuleSlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
			lastDash = false
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// ---- new_surface_app.go ----

const surfaceProjectTemplateModel = "surface-project-template-v2"

var surfaceAppTemplateKinds = []string{
	"minimal",
	"dashboard",
	"settings",
	"studio",
}

type newSurfaceAppOptions struct {
	Template  string
	WriteLock bool
}

type surfaceAppTemplateSpec struct {
	Kind string
}

func runNewSurfaceAppArgs(args []string, stdout io.Writer, stderr io.Writer) int {
	if isHelpArgs(args) {
		fmt.Fprintln(stdout, "usage: tetra new surface-app [--template KIND] [--lock] <NameOrPath>")
		fmt.Fprintf(stdout, "templates: %s\n", strings.Join(surfaceAppTemplateKinds, ", "))
		return 0
	}
	var path string
	opt := newSurfaceAppOptions{Template: "minimal"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--lock":
			opt.WriteLock = true
		case "--template":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "new surface-app --template requires a value")
				return 2
			}
			opt.Template = args[i+1]
			i++
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "unknown new surface-app option %q\n", arg)
				return 2
			}
			if path != "" {
				fmt.Fprintln(
					stderr,
					"usage: tetra new surface-app [--template KIND] [--lock] <NameOrPath>",
				)
				return 2
			}
			path = arg
		}
	}
	if path == "" {
		fmt.Fprintln(stderr, "usage: tetra new surface-app [--template KIND] [--lock] <NameOrPath>")
		return 2
	}
	return runNewSurfaceApp(path, opt, stdout, stderr)
}

func runNewSurfaceApp(
	path string,
	opt newSurfaceAppOptions,
	stdout io.Writer,
	stderr io.Writer,
) int {
	if strings.TrimSpace(path) == "" {
		fmt.Fprintln(stderr, "new surface-app requires a name or path")
		return 2
	}
	spec, ok := surfaceAppTemplateByKind(opt.Template)
	if !ok {
		fmt.Fprintf(stderr, "unknown surface app template %q\n", opt.Template)
		return 2
	}
	targetDir := filepath.Clean(filepath.FromSlash(path))
	if _, err := os.Stat(targetDir); err == nil {
		fmt.Fprintf(stderr, "%s already exists\n", targetDir)
		return 2
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(stderr, err)
		return 1
	}
	name := capsuleNameFromPath(targetDir)
	if name == "" {
		fmt.Fprintln(stderr, "new surface-app requires a valid app name")
		return 2
	}
	target := defaultTarget()
	files := map[string]string{
		"Capsule.t4":            surfaceAppCapsule(name, target),
		"src/main.tetra":        surfaceAppSourceV2(spec),
		"surface-template.json": surfaceAppTemplateMetadataV2(name, spec, target),
		"README.md":             surfaceAppReadmeV2(name, spec),
		"tests/main_test.tetra": surfaceAppTemplateTestSource(),
		"design/recipes.tetra":  surfaceAppDesignRecipesSource(spec),
		"design/tokens.tetra":   surfaceAppDesignTokensSource(),
	}
	for rel, content := range files {
		full := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "Created Surface app: %s\n", targetDir)
	fmt.Fprintf(stdout, "Surface template: %s\n", spec.Kind)
	if opt.WriteLock {
		lockPath := filepath.Join(targetDir, "Tetra.lock")
		if err := buildCapsuleArtifacts(filepath.Join(
			targetDir,
			"Capsule.t4",
		), capsuleArtifactBuildOptions{
			LockPath: lockPath,
			Jobs:     1,
		}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Created lock: %s\n", lockPath)
	}
	return 0
}

func surfaceAppTemplateByKind(kind string) (surfaceAppTemplateSpec, bool) {
	switch strings.TrimSpace(kind) {
	case "minimal":
		return surfaceAppTemplateSpec{Kind: "minimal"}, true
	case "settings":
		return surfaceAppTemplateSpec{Kind: "settings"}, true
	case "dashboard":
		return surfaceAppTemplateSpec{Kind: "dashboard"}, true
	case "studio":
		return surfaceAppTemplateSpec{Kind: "studio"}, true
	default:
		return surfaceAppTemplateSpec{}, false
	}
}

func surfaceAppCapsule(name string, target string) string {
	return fmt.Sprintf(`manifest "tetra.capsule.v1"
capsule %s:
    id "tetra://surface-apps/%s"
    version "0.1.0"
    entry "src/main.tetra"
    source "src"
    source "design"
    target "%s"
    target "wasm32-web"
    permission "io"
`, name, capsuleSlug(name), target)
}

func surfaceAppSourceV2(spec surfaceAppTemplateSpec) string {
	if spec.Kind != "studio" {
		return surfaceAppRuntimeSourceV2(spec)
	}
	childKind := "recipe_kind_button"
	title := "Tetra Surface"
	childLabel := "Готово"
	childAction := 1
	extraNodes := ""
	extraImport := ""
	expectedNodes := 2
	expectedRevision := 1
	stateModel := `struct State:
    revision: Int

enum Action:
    case activate

func init() -> State:
    return State(revision: 0)

func update(state: inout State, action: Action) -> scene.UpdateResult:
    state.revision = state.revision + 1
    return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)`
	mainReducerTrace := "    let result: scene.UpdateResult = update(state, Action.activate)"
	mainViewTrace := "    let node_count: Int = view(state, window)"
	stateGuard := "state.revision == 1"
	sceneGuard := "true"
	viewGuard := "true"
	viewCatalogParam := ""
	viewCatalogSetup := ""
	viewCatalogArg := ""
	viewContextSetup := `    let context: morph.TokenContext = morph.token_context_scaled(morph.theme_graphite_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_default_id(), text_scale_16_16)`
	switch spec.Kind {
	case "dashboard":
		childKind, title, childLabel = "recipe_kind_table", "Dashboard", "Build status"
	case "settings":
		childKind, title, childLabel = "recipe_kind_textbox", "Settings", "Theme"
	case "studio":
		childKind, title, childLabel = "recipe_kind_panel", "Tetra Studio", "Workspace"
		extraNodes = surfaceAppStudioNodesV2()
		viewCatalogParam = ", catalogs: borrow StudioCatalogs"
		viewCatalogSetup = "    let catalogs: StudioCatalogs = studio_catalogs()\n"
		viewCatalogArg = ", catalogs"
		viewContextSetup = `    var theme_id: Int = morph.theme_graphite_id()
    var contrast_id: Int = morph.contrast_standard_id()
    if state.theme == 1:
        theme_id = morph.theme_light_id()
    else if state.theme == 2:
        contrast_id = morph.contrast_high_id()
    var density_id: Int = morph.density_normal_id()
    if state.density == 0:
        density_id = morph.density_compact_id()
    else if state.density == 2:
        density_id = morph.density_comfortable_id()
        scaled_control_height = scaled_control_height + 8 * 64
    if state.density == 0:
        scaled_control_height = scaled_control_height - 4 * 64
    let context: morph.TokenContext = morph.token_context_scaled(theme_id, contrast_id, density_id, 0, morph.state_default_id(), text_scale_16_16)`
		extraImport = "import lib.core.surface as surface\nimport lib.core.text as text\nimport lib.core.i18n as i18n\nimport lib.core.surface_text_frame as text_frame\nimport lib.core.surface_host_v2 as host_packet\nimport lib.core.surface_loop as surface_loop\nimport lib.core.surface_motion as motion\nimport lib.core.surface_host_runtime_v2 as host_runtime\nimport lib.core.surface_frame as frame\nimport lib.core.surface_renderer as cpu\nimport lib.core.surface_gpu as gpu\nimport lib.core.surface_presenter_vulkan_v2 as presenter\nimport lib.core.surface_inspector_v2 as inspector\n"
		expectedNodes = 12
		childAction = 0
		expectedRevision = 6
		stateModel = `struct State:
    editor: text.TextModel
    revision: Int
    palette_open: Bool
    workspace_width: Int
    workspace_view: Int
    diagnostic_offset: Int
    theme: Int
    density: Int
    locale: Int
    text_scale_16_16: Int

enum Action:
    case toggle_palette
    case insert_text([]u8)
    case composition_start
    case composition_update([]u8)
    case composition_commit
    case composition_cancel
    case undo
    case redo
    case backspace
    case delete_forward
    case move_left(Bool)
    case move_right(Bool)
    case move_home(Bool)
    case move_end(Bool)
    case insert_newline
    case select_all
    case request_copy
    case request_cut
    case request_paste
    case cycle_locale
    case cycle_text_scale
    case set_workspace_view(Int)
    case resize_workspace(Int)
    case scroll_diagnostics(Int)
    case cycle_theme
    case cycle_density

struct StudioInspectorController:
    open: Bool
    key_hi: Int
    key_lo: Int

struct StudioCatalogs:
    en_catalog: i18n.CompiledCatalog
    uk_catalog: i18n.CompiledCatalog
    ar_catalog: i18n.CompiledCatalog

struct StudioRuntime:
    scene_words: []i32
    scene_bytes: []u8
    window: scene.WindowRuntime
    state: State
    inspector_controller: StudioInspectorController
    width_26_6: Int
    height_26_6: Int
    scale_26_6: Int
    spec_words: []i32
    handle_words: []i32
    handle: Int
    common_font: surface.FontRegistration
    emoji_font: surface.FontRegistration
    arabic_font: surface.FontRegistration
    catalogs: StudioCatalogs
    fallback_handles: []i32
    fallback: text.FontFallbackChain
    event_words: []i32
    event_text: []u8
    event_route: []i32
    event_state: []i32
    events: scene.EventRuntime
    host_words: []i32
    retry_words: []i32
    required_words: []i32
    metrics_words: []i32
    diff_index: []i32
    diff_entries: []i32
    diff_counts: []i32
    layout_entries: []i32
    layout_index: []i32
    dirty_roots: []i32
    layout_cache: scene.LayoutCache
    intrinsic_words: []i32
    intrinsic: scene.IntrinsicMeasurements
    run_words: []i32
    glyph_words: []i32
    glyph_entries: []i32
    glyph_pixels: []u8
    text_builder: text_frame.TextFrameBuilder
    text_scratch: []u8
    shape_scratch: []i32
    raster_scratch: []u8
    glyph_metrics: []i32
    text_required: []i32
    display_words: []i32
    display_spans: []i32
    display: scene.DisplayList
    tile_words: []i32
    damage_plan: frame.FramePlan
    hashes: []i32
    runtime_metrics: []i32
    allocation_before: []i32
    allocation_after: []i32
    gpu_policy: gpu.GpuPolicy
    gpu_device: []i32
    gpu_command_scratch: []i32
    gpu_resource_packet: []i32
    gpu_backend: []i32
    gpu_probe_metrics: []i32
    gpu_probe_cpu_us: Int
    gpu_probe_gpu_us: Int
    gpu_probe_equivalent: Bool
    gpu_probe_status: Int
    gpu_device_created: Bool
    gpu_inspector_refresh_pending: Bool
    motion_words: []i32
    motion_scheduler: motion.MotionScheduler
    motion_override_words: []i32
    motion_overrides: scene.MotionOverrides
    motion_palette_open: Bool
    motion_overlay_pending: Bool
    view_token_words: []i32
    view_tokens: morph.TokenTable
    view_layout_words: []i32
    render_scratch: []u8
    render_clips: []i32
    shadow_cache_words: []i32
    shadow_cache_pixels: []u8
    shadow_cache: cpu.ShadowCache
    display_storage: []u8
    resource_storage: []u8
    damage_storage: []u8
    metrics_storage: []u8
    packet_storage: []u8
    accessibility_storage: []u8
    lease_words: []i32
    scheduler: surface_loop.FrameScheduler
    settings_key: []u8
    settings_bytes: []u8
    settings_required: []i32
    clipboard_bytes: []u8
    clipboard_required: []i32
    profile_words: []i32
    persisted_revision: Int
    inspector_words: []i32
    inspector_snapshot: inspector.InspectorSnapshot
    inspector_timeline_words: []i32
    inspector_timeline: inspector.InspectorTimeline
    inspector_text: []u8
    inspector_text_len: Int
    initialized: Bool
    editor_focused: Bool

struct StudioInspectorNodes:
    button: scene.NodeRef
    panel: scene.NodeRef

var studio_runtime: StudioRuntime

func draft_studio_inspector_nodes(inspector_controller: borrow StudioInspectorController, window: inout scene.WindowRuntime, layout_words: inout []i32, tokens: borrow morph.TokenTable, context: morph.TokenContext, root: scene.NodeRef, toolbar: scene.NodeRef, command_x: Int, command_y: Int, command_height: Int, status_y: Int, toolbar_height: Int, viewport_width: Int, inspector_content: borrow []u8) -> StudioInspectorNodes
uses alloc, mem:
    let inspector_button_text: scene.TextRef = scene.window_draft_text(window, "Inspector")
    let inspector_button_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_overlay(), command_x - 112 * 64, command_y, 104 * 64, command_height, 31, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 12 * 64, 6 * 64)
    var inspector_button_state: Int = morph.state_default_id()
    if inspector_controller.open:
        inspector_button_state = morph.state_selected_id()
    let inspector_button_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(12, 1), parent: toolbar, content: inspector_button_text, layout: inspector_button_layout, kind: morph.recipe_kind_button(), action: 3, state: inspector_button_state, width: 104 * 64, height: command_height, flags: 0)
    let inspector_button: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, inspector_button_spec)
    var inspector_panel: scene.NodeRef = scene.ref_none()
    if inspector_controller.open:
        var inspector_panel_text: scene.TextRef = scene.window_draft_text(window, "Inspector · awaiting committed frame")
        if inspector_content.len > 0:
            inspector_panel_text = scene.draft_text_bytes(window.scene, inspector_content)
        let inspector_panel_width: Int = 304 * 64
        let inspector_panel_x: Int = viewport_width - inspector_panel_width - 16 * 64
        let inspector_panel_height: Int = status_y - toolbar_height - 16 * 64
        let inspector_panel_layout: scene.LayoutRef = draft_positioned_layout(window.scene, layout_words, scene.layout_mode_column(), inspector_panel_x, toolbar_height + 8 * 64, inspector_panel_width, inspector_panel_height, 50, scene.layout_overflow_clip(), scene.layout_overflow_scroll())
        let inspector_panel_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(13, 1), parent: root, content: inspector_panel_text, layout: inspector_panel_layout, kind: morph.recipe_kind_dialog(), action: 0, state: morph.state_default_id(), width: inspector_panel_width, height: inspector_panel_height, flags: morph.recipe_flag_inspector_metadata())
        inspector_panel = morph.recipe_draft(window.scene, tokens, context, inspector_panel_spec)
    return StudioInspectorNodes(button: inspector_button, panel: inspector_panel)

func draft_studio_inspector_source(window: inout scene.WindowRuntime) -> Int
uses alloc, mem:
    let editor_source_path: scene.TextRef = scene.window_draft_text(window, "src/main.tetra")
    return scene.draft_source_location(window.scene, scene.key(7, 1), editor_source_path, 1, 1, 1)

func initialize_studio_inspector(runtime: inout StudioRuntime) -> Int
uses alloc, mem:
    runtime.inspector_text_len = 0
    return scene.error_ok()

func prepare_studio_inspector(runtime: inout StudioRuntime, old_scene: scene.ResolvedScene, old_display: borrow scene.DisplayList) -> Int
uses alloc, mem:
    let inspector_pre_status: Int = inspector.capture(runtime.inspector_snapshot, runtime.window.scene, old_scene, runtime.layout_cache, old_display, runtime.events, runtime.damage_plan, runtime.scheduler, scene.key(runtime.inspector_controller.key_hi, runtime.inspector_controller.key_lo))
    if inspector_pre_status != scene.error_ok():
        return inspector_pre_status
    let inspector_renderer_status: Int = inspector.capture_renderer(runtime.inspector_snapshot, runtime.gpu_backend[0], runtime.gpu_probe_cpu_us, runtime.gpu_probe_gpu_us, runtime.gpu_probe_equivalent, runtime.gpu_device_created, runtime.gpu_probe_status, runtime.gpu_policy.state, runtime.gpu_policy.benefit_streak)
    if inspector_renderer_status != scene.error_ok():
        return inspector_renderer_status
    let inspector_renderer_phase_status: Int = inspector.capture_renderer_phases(runtime.inspector_snapshot, runtime.gpu_probe_metrics.window(7, 5).borrow())
    if inspector_renderer_phase_status != scene.error_ok():
        return inspector_renderer_phase_status
    if inspector.timeline_last_generation(runtime.inspector_timeline) < runtime.inspector_snapshot.generation:
        let inspector_pre_timeline_status: Int = inspector.timeline_push(runtime.inspector_timeline, runtime.inspector_snapshot)
        if inspector_pre_timeline_status != scene.error_ok():
            return inspector_pre_timeline_status
    if runtime.inspector_text.len < 512:
        return scene.error_capacity()
    let inspector_written: Int = inspector.format_snapshot_with_timeline(runtime.inspector_snapshot, runtime.window.scene, runtime.inspector_timeline, runtime.inspector_text)
    if inspector_written <= 0:
        return scene.error_state()
    runtime.inspector_text_len = inspector_written
    return scene.error_ok()

func capture_studio_inspector(runtime: inout StudioRuntime, resolved: scene.ResolvedScene) -> Int
uses mem:
    let inspector_status: Int = inspector.capture(runtime.inspector_snapshot, runtime.window.scene, resolved, runtime.layout_cache, runtime.display, runtime.events, runtime.damage_plan, runtime.scheduler, scene.key(runtime.inspector_controller.key_hi, runtime.inspector_controller.key_lo))
    if inspector_status != scene.error_ok():
        return inspector_status
    if inspector.timeline_last_generation(runtime.inspector_timeline) < runtime.inspector_snapshot.generation:
        return inspector.timeline_push(runtime.inspector_timeline, runtime.inspector_snapshot)
    return scene.error_ok()

func studio_catalogs() -> StudioCatalogs
uses alloc, mem:
    var en_records: []i32 = core.make_i32(i18n.catalog_required_record_words())
    var en_bytes: []u8 = core.make_u8(256)
    var uk_records: []i32 = core.make_i32(i18n.catalog_required_record_words())
    var uk_bytes: []u8 = core.make_u8(256)
    var ar_records: []i32 = core.make_i32(i18n.catalog_required_record_words())
    var ar_bytes: []u8 = core.make_u8(256)
    let en_catalog: i18n.CompiledCatalog = i18n.catalog_en_us(en_records, en_bytes)
    let uk_catalog: i18n.CompiledCatalog = i18n.catalog_uk_ua(uk_records, uk_bytes)
    let ar_catalog: i18n.CompiledCatalog = i18n.catalog_ar_xb(ar_records, ar_bytes)
    return StudioCatalogs(en_catalog: en_catalog, uk_catalog: uk_catalog, ar_catalog: ar_catalog)

func empty_state() -> State
uses alloc, mem:
    var editor_bytes: []u8 = core.make_u8(2304)
    var editor_words: []i32 = core.make_i32(256)
    let editor: text.TextModel = text.model_init(editor_bytes, editor_words, studio_state_max_editor_bytes(), 32, 16, 2)
    return State(editor: editor, revision: 0, palette_open: false, workspace_width: 220 * 64, workspace_view: 0, diagnostic_offset: 0, theme: 0, density: 1, locale: 0, text_scale_16_16: 65536)

func init() -> State
uses alloc, mem:
    var state: State = empty_state()
    let seeded: text.TextEditResult = text.model_insert_string(state.editor, "module studio.main\n\nfunc main() -> Int:\n    return 42")
    return state

func draft_studio_catalog_text(arena: inout scene.SceneArena, catalog: borrow i18n.CompiledCatalog, key: Int) -> scene.TextRef
uses mem:
    let localized: i18n.LocalizedText = i18n.catalog_lookup(catalog, key)
    if localized.status != i18n.catalog_status_ok() || localized.start < 0 || localized.len <= 0 || localized.start > catalog.bytes_used - localized.len:
        return scene.text_none()
    return scene.draft_text_bytes(arena, catalog.bytes.window(localized.start, localized.len).borrow())

func studio_state_header_bytes() -> Int:
    return 20

func studio_state_max_editor_bytes() -> Int:
    return 384

func studio_state_write_i32(out: inout []u8, offset: Int, value: Int) -> Bool:
    if offset < 0 || offset > out.len - 4 || value < 0 || value > 16777215:
        return false
    out[offset] = value % 256
    out[offset + 1] = value / 256 % 256
    out[offset + 2] = value / 65536 % 256
    out[offset + 3] = 0
    return true

func studio_state_read_i32(input: borrow []u8, offset: Int) -> Int:
    if offset < 0 || offset > input.len - 4 || input[offset + 3] != 0:
        return -1
    return input[offset] + input[offset + 1] * 256 + input[offset + 2] * 65536

func serialize_studio_state(state: borrow State, out: inout []u8) -> Int:
    let editor_len: Int = text.model_len(state.editor)
    let required: Int = studio_state_header_bytes() + editor_len
    if editor_len < 0 || editor_len > studio_state_max_editor_bytes() || required > out.len || state.theme < 0 || state.theme > 2 || state.density < 0 || state.density > 2 || state.locale < 0 || state.locale > 2 || state.text_scale_16_16 != 65536 && state.text_scale_16_16 != 131072:
        return -scene.error_capacity()
    out[0] = 84
    out[1] = 83
    out[2] = 50
    out[3] = 83
    out[4] = 2
    out[5] = 0
    out[6] = state.theme
    out[7] = state.density
    out[8] = state.locale
    out[9] = state.text_scale_16_16 / 65536
    out[10] = 0
    out[11] = 0
    if !studio_state_write_i32(out, 12, state.workspace_width) || !studio_state_write_i32(out, 16, editor_len):
        return -scene.error_invalid()
    var index: Int = 0
    while index < editor_len:
        out[studio_state_header_bytes() + index] = state.editor.bytes[index]
        index = index + 1
    return required

func restore_studio_state(state: inout State, payload: borrow []u8) -> Int
uses alloc, mem:
    if payload.len == 0:
        return scene.error_ok()
    if payload.len < studio_state_header_bytes() || payload[0] != 84 || payload[1] != 83 || payload[2] != 50 || payload[3] != 83 || payload[4] != 1 && payload[4] != 2 || payload[5] != 0 || payload[10] != 0 || payload[11] != 0:
        return scene.error_invalid()
    let theme: Int = payload[6]
    let density: Int = payload[7]
    let locale: Int = payload[8]
    var text_scale_16_16: Int = 65536
    if payload[4] == 1:
        if payload[9] != 0:
            return scene.error_invalid()
    else:
        if payload[9] < 1 || payload[9] > 2:
            return scene.error_invalid()
        text_scale_16_16 = payload[9] * 65536
    let workspace_width: Int = studio_state_read_i32(payload, 12)
    let editor_len: Int = studio_state_read_i32(payload, 16)
    if theme < 0 || theme > 2 || density < 0 || density > 2 || locale < 0 || locale > 2 || workspace_width < 120 * 64 || workspace_width > 480 * 64 || editor_len < 0 || editor_len > studio_state_max_editor_bytes() || payload.len != studio_state_header_bytes() + editor_len:
        return scene.error_invalid()
    let editor_payload: []u8 = payload.window(studio_state_header_bytes(), editor_len).copy()
    if !text.validate_utf8(editor_payload.borrow()):
        return scene.error_invalid()
    var editor_bytes: []u8 = core.make_u8(2304)
    var editor_words: []i32 = core.make_i32(256)
    var restored_editor: text.TextModel = text.model_init(editor_bytes, editor_words, studio_state_max_editor_bytes(), 32, 16, 2)
    let restored: text.TextEditResult = text.model_insert_bytes(restored_editor, editor_payload.borrow())
    if !restored.ok:
        return restored.error
    state = State(editor: restored_editor, revision: 0, palette_open: false, workspace_width: workspace_width, workspace_view: 0, diagnostic_offset: 0, theme: theme, density: density, locale: locale, text_scale_16_16: text_scale_16_16)
    return scene.error_ok()

func initialize_studio_settings_key(key: inout []u8) -> Int:
    if key.len < 18:
        return scene.error_capacity()
    key[0] = 116
    key[1] = 101
    key[2] = 116
    key[3] = 114
    key[4] = 97
    key[5] = 46
    key[6] = 115
    key[7] = 116
    key[8] = 117
    key[9] = 100
    key[10] = 105
    key[11] = 111
    key[12] = 46
    key[13] = 115
    key[14] = 116
    key[15] = 97
    key[16] = 116
    key[17] = 101
    return scene.error_ok()

func persist_studio_state(runtime: inout StudioRuntime) -> Int
uses mem, surface:
    let written: Int = serialize_studio_state(runtime.state, runtime.settings_bytes)
    if written < 0:
        return -written
    var exact: []u8 = runtime.settings_bytes.prefix(written)
    let status: Int = host_runtime.settings(runtime.handle, host_runtime.settings_save(), runtime.settings_key.borrow(), exact, runtime.settings_required)
    if status == scene.error_ok():
        runtime.persisted_revision = runtime.state.revision
    return status

func studio_effect_copy() -> Int:
    return 1

func studio_effect_cut() -> Int:
    return 2

func studio_effect_paste() -> Int:
    return 3

func update(state: inout State, action: Action) -> scene.UpdateResult:
    match action:
        case Action.toggle_palette:
            state.palette_open = !state.palette_open
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.insert_text(value):
            let insert_edit: text.TextEditResult = text.model_insert_bytes(state.editor, value)
            if !insert_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, insert_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.composition_start:
            let composition_error: Int = text.model_composition_begin(state.editor)
            if composition_error != text.error_none():
                return scene.update_result(0, 0, 0, 0, false, composition_error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.composition_update(value):
            let composition_edit: text.TextEditResult = text.model_composition_replace_bytes(state.editor, value)
            if !composition_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, composition_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.composition_commit:
            let commit_edit: text.TextEditResult = text.model_composition_commit(state.editor)
            if !commit_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, commit_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.composition_cancel:
            let cancel_edit: text.TextEditResult = text.model_composition_cancel(state.editor)
            if !cancel_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, cancel_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.undo:
            let undo_edit: text.TextEditResult = text.model_undo(state.editor)
            if !undo_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, undo_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.redo:
            let redo_edit: text.TextEditResult = text.model_redo(state.editor)
            if !redo_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, redo_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.backspace:
            let backspace_edit: text.TextEditResult = text.model_backspace(state.editor)
            if !backspace_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, backspace_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.delete_forward:
            let delete_edit: text.TextEditResult = text.model_delete(state.editor)
            if !delete_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, delete_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.move_left(extend):
            let move_left_position: Int = text.model_move_left(state.editor, extend)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.move_right(extend):
            let move_right_position: Int = text.model_move_right(state.editor, extend)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.move_home(extend):
            let move_home_position: Int = text.model_move_home(state.editor, extend)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.move_end(extend):
            let move_end_position: Int = text.model_move_end(state.editor, extend)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.insert_newline:
            let newline_edit: text.TextEditResult = text.model_insert_string(state.editor, "\n")
            if !newline_edit.ok:
                return scene.update_result(0, 0, 0, 0, false, newline_edit.error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.select_all:
            let select_error: Int = text.model_select(state.editor, 0, text.model_len(state.editor))
            if select_error != text.error_none():
                return scene.update_result(0, 0, 0, 0, false, select_error, 0, state.revision)
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.request_copy:
            return scene.update_result(0, studio_effect_copy(), 0, 0, false, 0, 0, state.revision)
        case Action.request_cut:
            return scene.update_result(0, studio_effect_cut(), 0, 0, false, 0, 0, state.revision)
        case Action.request_paste:
            return scene.update_result(0, studio_effect_paste(), 0, 0, false, 0, 0, state.revision)
        case Action.cycle_locale:
            state.locale = (state.locale + 1) % 3
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.cycle_text_scale:
            if state.text_scale_16_16 == 65536:
                state.text_scale_16_16 = 131072
            else:
                state.text_scale_16_16 = 65536
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.set_workspace_view(workspace_view_value):
            if workspace_view_value < 0 || workspace_view_value > 2:
                return scene.update_result(0, 0, 0, 0, false, scene.error_invalid(), 0, state.revision)
            state.workspace_view = workspace_view_value
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.resize_workspace(workspace_width_value):
            var width: Int = workspace_width_value
            if width < 120 * 64:
                width = 120 * 64
            else if width > 480 * 64:
                width = 480 * 64
            state.workspace_width = width
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.scroll_diagnostics(diagnostic_delta):
            if diagnostic_delta < -1 || diagnostic_delta > 1:
                return scene.update_result(0, 0, 0, 0, false, scene.error_invalid(), 0, state.revision)
            state.diagnostic_offset = (state.diagnostic_offset + diagnostic_delta + 4) % 4
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.cycle_theme:
            state.theme = (state.theme + 1) % 3
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        case Action.cycle_density:
            state.density = (state.density + 1) % 3
            state.revision = state.revision + 1
            return scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
    return scene.update_result(0, 0, 0, 0, false, 1, 0, state.revision)

func dispatch_editor_action(state: inout State, events: borrow scene.EventRuntime, event_index: Int) -> scene.UpdateResult
uses alloc, mem:
    let event: scene.UiEvent = scene.event_at(events, event_index)
    if event.kind == scene.event_kind_composition_start():
        return update(state, Action.composition_start)
    if event.kind == scene.event_kind_composition_commit():
        return update(state, Action.composition_commit)
    if event.kind == scene.event_kind_composition_cancel():
        return update(state, Action.composition_cancel)
    if event.kind == scene.event_kind_key_up():
        return scene.update_unchanged()
    if event.kind == scene.event_kind_key_down():
        let extend: Bool = scene.event_modifier_has(event.modifiers, scene.event_modifier_shift())
        let command: Bool = scene.event_modifier_has(event.modifiers, scene.event_modifier_control()) || scene.event_modifier_has(event.modifiers, scene.event_modifier_meta())
        if command:
            if event.code == 90 || event.code == 122:
                if extend:
                    return update(state, Action.redo)
                return update(state, Action.undo)
            if event.code == 89 || event.code == 121:
                if extend:
                    return update(state, Action.cycle_theme)
                return update(state, Action.redo)
            if event.code == 80 || event.code == 112:
                return update(state, Action.toggle_palette)
            if event.code == 65 || event.code == 97:
                return update(state, Action.select_all)
            if event.code == 67 || event.code == 99:
                return update(state, Action.request_copy)
            if event.code == 88 || event.code == 120:
                return update(state, Action.request_cut)
            if event.code == 86 || event.code == 118:
                return update(state, Action.request_paste)
            if event.code == 49:
                return update(state, Action.set_workspace_view(0))
            if event.code == 50:
                return update(state, Action.set_workspace_view(1))
            if event.code == 51:
                return update(state, Action.set_workspace_view(2))
            if event.code == 33:
                return update(state, Action.scroll_diagnostics(-1))
            if event.code == 34:
                return update(state, Action.scroll_diagnostics(1))
            if extend && (event.code == 76 || event.code == 108):
                return update(state, Action.cycle_locale)
            if extend && (event.code == 84 || event.code == 116):
                return update(state, Action.cycle_text_scale)
            if extend && (event.code == 71 || event.code == 103):
                return update(state, Action.cycle_density)
            return scene.update_unchanged()
        if event.code == scene.event_key_backspace():
            return update(state, Action.backspace)
        if event.code == scene.event_key_delete():
            return update(state, Action.delete_forward)
        if event.code == scene.event_key_left():
            return update(state, Action.move_left(extend))
        if event.code == scene.event_key_right():
            return update(state, Action.move_right(extend))
        if event.code == scene.event_key_home():
            return update(state, Action.move_home(extend))
        if event.code == scene.event_key_end():
            return update(state, Action.move_end(extend))
        if event.code == scene.event_key_enter():
            return update(state, Action.insert_newline)
        return scene.update_unchanged()
    let start: Int = scene.event_text_start(events, event_index)
    let count: Int = scene.event_text_len(events, event_index)
    if start < 0 || count <= 0 || start > events.text.len || count > events.text.len - start:
        return scene.update_result(0, 0, 0, 0, false, text.error_invalid_range(), 0, state.revision)
    let payload: []u8 = events.text.window(start, count).copy()
    if event.kind == scene.event_kind_composition_update():
        return update(state, Action.composition_update(payload))
    if event.kind != scene.event_kind_text():
        return scene.update_result(0, 0, 0, 0, false, text.error_invalid_range(), 0, state.revision)
    return update(state, Action.insert_text(payload))

func dispatch_next_editor_event(state: inout State, window: borrow scene.WindowRuntime, events: inout scene.EventRuntime) -> scene.UpdateResult
uses alloc, mem:
    let resolved: scene.ResolvedScene = scene.resolved_scene(window.scene)
    let prepared: Int = scene.event_prepare_next(events, window.scene, resolved)
    if prepared != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, prepared, 0, state.revision)
    var result: scene.UpdateResult = scene.update_unchanged()
    var route_index: Int = 0
    while route_index < scene.event_route_count(events):
        let step: scene.EventRouteStep = scene.event_route_step_at(events, route_index)
        if step.phase == scene.event_phase_target():
            let routed_event: scene.UiEvent = scene.event_at(events, step.event_index)
            let routed_key: scene.Key = scene.node_key(window.scene, step.node)
            if step.action.hi == scene.event_system_action_namespace() && step.action.lo == scene.event_kind_close():
                result = scene.update_result(0, 0, 0, 0, true, 0, 0, state.revision)
                let applied_close: Int = scene.event_apply_update_result(events, result)
            if step.action.hi == scene.event_action_namespace() && (step.action.lo == 2 || routed_key.hi == 7 && routed_key.lo == 1) && (scene.event_is_key(routed_event.kind) || scene.event_is_text(routed_event.kind)):
                result = dispatch_editor_action(state, events, step.event_index)
                let applied_text: Int = scene.event_apply_update_result(events, result)
            if step.action.hi == scene.event_action_namespace() && step.action.lo == 1:
                if studio_event_activates_control(routed_event):
                    result = update(state, Action.toggle_palette)
                    let applied_palette: Int = scene.event_apply_update_result(events, result)
        let marked: Int = scene.event_mark_route_step_enqueued(events, route_index)
        route_index = route_index + 1
    let default_status: Int = scene.event_apply_default(events, window.scene, resolved)
    let finish_status: Int = scene.event_finish_route(events)
    return result

func dispatch_next_editor_event_with_layout(state: inout State, inspector_controller: inout StudioInspectorController, window: inout scene.WindowRuntime, cache: borrow scene.LayoutCache, events: inout scene.EventRuntime) -> scene.UpdateResult
uses alloc, mem:
    let resolved: scene.ResolvedScene = scene.resolved_scene(window.scene)
    let picker_event_index: Int = events.state[scene.event_state_read_index()]
    let picker_event: scene.UiEvent = scene.event_at(events, picker_event_index)
    let prepared: Int = scene.event_prepare_next_with_layout(events, window.scene, resolved, cache)
    if prepared != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, prepared, 0, state.revision)
    var result: scene.UpdateResult = scene.update_unchanged()
    if picker_event.kind == scene.event_kind_resize() || picker_event.kind == scene.event_kind_scale():
        let metrics_status: Int = scene.window_apply_host_metrics(window, picker_event)
        if metrics_status != scene.error_ok():
            return scene.update_result(0, 0, 0, 0, false, metrics_status, 0, state.revision)
        result = scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
        let applied_metrics: Int = scene.event_apply_update_result(events, result)
    if core.surface_inspector_enabled() && inspector_controller.open && picker_event.kind == scene.event_kind_pointer_down():
        let picked_node: scene.NodeRef = scene.event_inspector_hit_target_with_layout(window.scene, resolved, cache, events, picker_event)
        if scene.resolved_ref_valid(window.scene, resolved, picked_node):
            let picked_key: scene.Key = scene.node_key(window.scene, picked_node)
            inspector_controller.key_hi = picked_key.hi
            inspector_controller.key_lo = picked_key.lo
            result = scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
            let applied_picker: Int = scene.event_apply_update_result(events, result)
    var route_index: Int = 0
    while route_index < scene.event_route_count(events):
        let step: scene.EventRouteStep = scene.event_route_step_at(events, route_index)
        if step.phase == scene.event_phase_target():
            let routed_event: scene.UiEvent = scene.event_at(events, step.event_index)
            let routed_key: scene.Key = scene.node_key(window.scene, step.node)
            if step.action.hi == scene.event_system_action_namespace() && step.action.lo == scene.event_kind_close():
                result = scene.update_result(0, 0, 0, 0, true, 0, 0, state.revision)
                let applied_close: Int = scene.event_apply_update_result(events, result)
            if step.action.hi == scene.event_action_namespace() && (step.action.lo == 2 || routed_key.hi == 7 && routed_key.lo == 1) && (scene.event_is_key(routed_event.kind) || scene.event_is_text(routed_event.kind)):
                result = dispatch_editor_action(state, events, step.event_index)
                let applied_text: Int = scene.event_apply_update_result(events, result)
            if step.action.hi == scene.event_action_namespace() && step.action.lo == 1:
                if studio_event_activates_control(routed_event):
                    result = update(state, Action.toggle_palette)
                    let applied_palette: Int = scene.event_apply_update_result(events, result)
            if step.action.hi == scene.event_action_namespace() && step.action.lo == 3:
                if studio_event_activates_control(routed_event):
                    if core.surface_inspector_enabled():
                        inspector_controller.open = !inspector_controller.open
                        result = scene.update_result(1, 0, 0, 0, false, 0, 0, state.revision)
                        let applied_inspector: Int = scene.event_apply_update_result(events, result)
            if step.action.hi == scene.event_action_namespace() && step.action.lo == 4:
                if !core.surface_inspector_enabled() || !inspector_controller.open:
                    if routed_event.kind == scene.event_kind_pointer_down():
                        let capture_status: Int = scene.event_capture_pointer(events, window.scene, resolved, routed_event.flags, scene.key(5, 1))
                        if capture_status != scene.error_ok():
                            result = scene.update_result(0, 0, 0, 0, false, capture_status, 0, state.revision)
                    if routed_event.kind == scene.event_kind_pointer_down() || routed_event.kind == scene.event_kind_pointer_move():
                        result = update(state, Action.resize_workspace(routed_event.x - 56 * 64))
                        let applied_resize: Int = scene.event_apply_update_result(events, result)
                    if routed_event.kind == scene.event_kind_pointer_up() || routed_event.kind == scene.event_kind_pointer_cancel():
                        let release_status: Int = scene.event_release_pointer(events, routed_event.flags)
                        if release_status != scene.error_ok():
                            result = scene.update_result(0, 0, 0, 0, false, release_status, 0, state.revision)
        let marked: Int = scene.event_mark_route_step_enqueued(events, route_index)
        route_index = route_index + 1
    let default_status: Int = scene.event_apply_default(events, window.scene, resolved)
    let finish_status: Int = scene.event_finish_route(events)
    return result

func studio_event_activates_control(event: scene.UiEvent) -> Bool:
    if event.kind == scene.event_kind_pointer_down():
        return true
    if event.kind == scene.event_kind_accessibility_action():
        return true
    if event.kind == scene.event_kind_submit():
        return true
    if event.kind != scene.event_kind_key_down():
        return false
    return event.code == scene.event_key_enter() || event.code == 32

func dispatch_host_packet(state: inout State, window: borrow scene.WindowRuntime, events: inout scene.EventRuntime, packet: borrow []i32) -> scene.UpdateResult
uses alloc, mem:
    let drained: Int = host_packet.drain_event_packet(events, packet)
    if drained != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, drained, 0, state.revision)
    let event_count: Int = host_packet.event_packet_count(packet)
    var result: scene.UpdateResult = scene.update_unchanged()
    var event_index: Int = 0
    while event_index < event_count:
        let next_result: scene.UpdateResult = dispatch_next_editor_event(state, window, events)
        if next_result.quit || !result.quit:
            result = next_result
        if next_result.diagnostic != 0:
            return next_result
        event_index = event_index + 1
    let batch_status: Int = scene.event_finish_batch(events)
    if batch_status != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, batch_status, 0, state.revision)
    return result

func dispatch_host_packet_with_layout(state: inout State, inspector_controller: inout StudioInspectorController, window: inout scene.WindowRuntime, cache: borrow scene.LayoutCache, events: inout scene.EventRuntime, packet: borrow []i32) -> scene.UpdateResult
uses alloc, mem:
    let drained: Int = host_packet.drain_event_packet(events, packet)
    if drained != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, drained, 0, state.revision)
    let event_count: Int = host_packet.event_packet_count(packet)
    var result: scene.UpdateResult = scene.update_unchanged()
    var event_index: Int = 0
    while event_index < event_count:
        let next_result: scene.UpdateResult = dispatch_next_editor_event_with_layout(state, inspector_controller, window, cache, events)
        if next_result.quit || !result.quit:
            result = next_result
        if next_result.diagnostic != 0:
            return next_result
        event_index = event_index + 1
    let batch_status: Int = scene.event_finish_batch(events)
    if batch_status != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, batch_status, 0, state.revision)
    return result

func wait_and_dispatch_host_packet(state: inout State, inspector_controller: inout StudioInspectorController, window: inout scene.WindowRuntime, cache: borrow scene.LayoutCache, events: inout scene.EventRuntime, host_words: inout []i32, retry_words: inout []i32, required_words: inout []i32, timeout_ms: Int) -> scene.UpdateResult
uses alloc, mem, surface:
    if required_words.len < 1 || timeout_ms < -1:
        return scene.update_result(0, 0, 0, 0, false, scene.error_invalid(), 0, state.revision)
    let wait_status: Int = host_runtime.wait_events(host_words, required_words, timeout_ms)
    if wait_status == scene.error_capacity():
        if required_words[0] < host_packet.event_packet_header_words() || required_words[0] > retry_words.len:
            return scene.update_result(0, 0, 0, 0, false, scene.error_capacity(), 0, state.revision)
        let retry_status: Int = host_runtime.wait_events(retry_words, required_words, timeout_ms)
        if retry_status != scene.error_ok():
            return scene.update_result(0, 0, 0, 0, false, retry_status, 0, state.revision)
        let retry_used: Int = required_words[0]
        if retry_used < host_packet.event_packet_header_words() || retry_used > retry_words.len:
            return scene.update_result(0, 0, 0, 0, false, scene.error_capacity(), 0, state.revision)
        return dispatch_host_packet_with_layout(state, inspector_controller, window, cache, events, retry_words.prefix(retry_used).borrow())
    if wait_status != scene.error_ok():
        return scene.update_result(0, 0, 0, 0, false, wait_status, 0, state.revision)
    let primary_used: Int = required_words[0]
    if primary_used < host_packet.event_packet_header_words() || primary_used > host_words.len:
        return scene.update_result(0, 0, 0, 0, false, scene.error_capacity(), 0, state.revision)
    return dispatch_host_packet_with_layout(state, inspector_controller, window, cache, events, host_words.prefix(primary_used).borrow())

func open_studio_window(spec_words: inout []i32, out_handle: inout []i32, width_26_6: Int, height_26_6: Int, scale_26_6: Int) -> Int
uses mem, surface:
    return host_runtime.window_create_configured(spec_words, out_handle, width_26_6, height_26_6, scale_26_6, 0, 0, "Tetra Studio")

func present_studio_frame(handle: Int, width_26_6: Int, height_26_6: Int, scale_26_6: Int, accessibility_generation: Int, list: borrow scene.DisplayList, resources: borrow cpu.FrameResources, plan: borrow frame.FramePlan, hashes: borrow []i32, runtime_metrics: inout []i32, allocation_before: borrow []i32, allocation_after: inout []i32, policy: borrow gpu.GpuPolicy, device: inout []i32, gpu_command_scratch: inout []i32, gpu_resource_packet: inout []i32, gpu_backend: inout []i32, gpu_probe_metrics: inout []i32, shadow_cache: cpu.ShadowCache, scratch: inout []u8, clips: inout []i32, display_storage: inout []u8, resource_storage: inout []u8, damage_storage: inout []u8, metrics_storage: inout []u8, packet_storage: inout []u8, lease_words: inout []i32) -> Int
uses capability, mem, surface:
    let probe_ready: Bool = policy.state == gpu.state_probe_pending() && device.len > 0 && device[0] > 0
    return presenter.render_and_present_auto(gpu.gpu_active(policy) || probe_ready, probe_ready, handle, width_26_6, height_26_6, scale_26_6, accessibility_generation, list, resources, plan, hashes, runtime_metrics, allocation_before, allocation_after, device, gpu_command_scratch, gpu_resource_packet, gpu_backend, gpu_probe_metrics, shadow_cache, scratch, clips, display_storage, resource_storage, damage_storage, metrics_storage, packet_storage, lease_words)

func prepare_studio_gpu_probe(runtime: inout StudioRuntime) -> Int
uses alloc, mem, surface:
    // A static frame never retains or wakes the Vulkan backend. This keeps
    // post-animation idle RSS and worker/device activity at the CPU baseline.
    if runtime.scheduler.animations == 0 && runtime.gpu_policy.state != gpu.state_probe_pending():
        if runtime.gpu_device_created:
            let idle_destroy_status: Int = core.surface_v2_vulkan_device_destroy(runtime.gpu_device)
            runtime.gpu_device_created = false
            if idle_destroy_status != gpu.status_ok():
                return scene.error_state()
        if runtime.gpu_policy.state == gpu.state_gpu_ready() || runtime.gpu_policy.state == gpu.state_probe_pending():
            let idle_lost_status: Int = gpu.device_lost(runtime.gpu_policy, 0)
            let idle_fallback_status: Int = gpu.fallback_cpu(runtime.gpu_policy)
            if idle_lost_status != gpu.status_ok() || idle_fallback_status != gpu.status_ok():
                return scene.error_state()
        return scene.error_ok()
    if runtime.gpu_policy.state != gpu.state_probe_pending() || runtime.gpu_device_created:
        return scene.error_ok()
    if runtime.scheduler.animations > 0:
        return scene.error_ok()
    let required_gpu_command_words: Int = 3 + gpu.mixed_command_limit() * 11 + gpu.mixed_resource_word_limit()
    if runtime.gpu_command_scratch.len < required_gpu_command_words:
        return scene.error_capacity()
    if runtime.gpu_resource_packet.len < gpu.mixed_resource_word_limit():
        return scene.error_capacity()
    if gpu.begin_backend(runtime.gpu_policy, gpu.backend_vulkan()) != gpu.status_ok():
        runtime.gpu_probe_status = gpu.status_state()
        return scene.error_state()
    if core.surface_v2_vulkan_abi_version() != 1:
        runtime.gpu_probe_status = gpu.status_unsupported()
        let unavailable_lost_status: Int = gpu.device_lost(runtime.gpu_policy, gpu.status_unsupported())
        let unavailable_fallback_status: Int = gpu.fallback_cpu(runtime.gpu_policy)
        if unavailable_lost_status != gpu.status_ok() || unavailable_fallback_status != gpu.status_ok():
            return scene.error_state()
        return scene.error_ok()
    let create_status: Int = core.surface_v2_vulkan_device_create(runtime.gpu_device)
    if create_status != gpu.status_ok():
        runtime.gpu_probe_status = create_status
        let lost_status: Int = gpu.device_lost(runtime.gpu_policy, create_status)
        let fallback_status: Int = gpu.fallback_cpu(runtime.gpu_policy)
        if lost_status != gpu.status_ok() || fallback_status != gpu.status_ok():
            return scene.error_state()
        return scene.error_ok()
    runtime.gpu_device_created = true
    return scene.error_ok()

func finish_studio_gpu_probe(runtime: inout StudioRuntime, generation: Int) -> Int
uses mem, surface:
    if runtime.gpu_policy.state != gpu.state_probe_pending():
        return scene.error_ok()
    runtime.gpu_probe_status = runtime.gpu_probe_metrics[0]
    var required_reduction: Int = runtime.gpu_probe_cpu_us / 10
    if runtime.gpu_probe_cpu_us % 10 != 0:
        required_reduction = required_reduction + 1
    if runtime.gpu_backend[0] == presenter.backend_vulkan() && runtime.gpu_probe_metrics[0] == 1:
        runtime.gpu_probe_gpu_us = runtime.gpu_probe_metrics[1]
        runtime.gpu_probe_equivalent = true
    if runtime.gpu_backend[0] == presenter.backend_vulkan() && runtime.gpu_probe_metrics[0] == 1 && runtime.gpu_probe_cpu_us > 0 && runtime.gpu_probe_metrics[1] <= runtime.gpu_probe_cpu_us - required_reduction:
        return gpu.commit_backend_ready(runtime.gpu_policy, gpu.backend_vulkan(), generation)
    if runtime.gpu_device_created:
        let destroy_status: Int = core.surface_v2_vulkan_device_destroy(runtime.gpu_device)
        runtime.gpu_device_created = false
        if destroy_status != gpu.status_ok():
            return scene.error_state()
    let lost_status: Int = gpu.device_lost(runtime.gpu_policy, gpu.status_unsupported())
    let fallback_status: Int = gpu.fallback_cpu(runtime.gpu_policy)
    if lost_status != gpu.status_ok() || fallback_status != gpu.status_ok():
        return scene.error_state()
    return scene.error_ok()

func observe_studio_gpu_frame(runtime: inout StudioRuntime) -> Int:
    var animated_transform_layers: Int = 0
    var animated_opacity_layers: Int = 0
    if runtime.scheduler.animations > 0:
        var command: Int = 0
        while command < scene.display_list_command_count(runtime.display):
            let opcode: Int = scene.display_list_command_opcode(runtime.display, command)
            if opcode == scene.display_op_transform():
                animated_transform_layers = animated_transform_layers + 1
            else if opcode == scene.display_op_push_opacity():
                animated_opacity_layers = animated_opacity_layers + 1
            command = command + 1
    if runtime.gpu_backend[0] == presenter.backend_cpu() && animated_transform_layers + animated_opacity_layers > 0:
        runtime.gpu_probe_cpu_us = runtime.runtime_metrics[2]
    var estimate_us: Int = 0
    if gpu.gpu_active(runtime.gpu_policy) && runtime.gpu_backend[0] == presenter.backend_vulkan():
        estimate_us = runtime.runtime_metrics[2]
    return gpu.observe_frame(runtime.gpu_policy, animated_transform_layers, animated_opacity_layers, 0, runtime.gpu_probe_cpu_us, estimate_us)

func process_studio_effect_state(state: inout State, handle: Int, clipboard_bytes: inout []u8, clipboard_required: inout []i32, effect: Int) -> scene.UpdateResult
uses alloc, mem, surface:
    if effect == studio_effect_copy() || effect == studio_effect_cut():
        let copied: Int = text.model_copy_selection(state.editor, clipboard_bytes)
        if copied < 0:
            return scene.update_result(0, 0, 0, 0, false, 0 - copied, 0, state.revision)
        if copied == 0:
            return scene.update_unchanged()
        var exact_copy: []u8 = clipboard_bytes.prefix(copied)
        let write_status: Int = host_runtime.clipboard(handle, host_runtime.clipboard_write(), exact_copy, clipboard_required)
        if write_status != scene.error_ok():
            return scene.update_result(0, 0, 0, 0, false, write_status, 0, state.revision)
        if effect == studio_effect_cut():
            return update(state, Action.backspace)
        return scene.update_unchanged()
    if effect == studio_effect_paste():
        let read_status: Int = host_runtime.clipboard(handle, host_runtime.clipboard_read(), clipboard_bytes, clipboard_required)
        if read_status != scene.error_ok():
            return scene.update_result(0, 0, 0, 0, false, read_status, 0, state.revision)
        let count: Int = clipboard_required[0]
        if count < 0 || count > clipboard_bytes.len:
            return scene.update_result(0, 0, 0, 0, false, scene.error_capacity(), 0, state.revision)
        if count == 0:
            return scene.update_unchanged()
        let pasted: []u8 = clipboard_bytes.prefix(count).copy()
        return update(state, Action.insert_text(pasted))
    if effect == 0:
        return scene.update_unchanged()
    return scene.update_result(0, 0, 0, 0, false, scene.error_unsupported(), 0, state.revision)

func process_studio_effect(runtime: inout StudioRuntime, effect: Int) -> scene.UpdateResult
uses alloc, mem, surface:
    return process_studio_effect_state(runtime.state, runtime.handle, runtime.clipboard_bytes, runtime.clipboard_required, effect)

func verify_studio_clipboard_effects() -> Int
uses alloc, mem, surface:
    var spec_words: []i32 = core.make_i32(16)
    var handle_words: []i32 = core.make_i32(1)
    if open_studio_window(spec_words, handle_words, 64 * 64, 64 * 64, 64) != scene.error_ok():
        return 1
    let handle: Int = handle_words[0]
    var state: State = empty_state()
    var initial: []u8 = core.make_u8(3)
    initial[0] = 97
    initial[1] = 98
    initial[2] = 99
    let inserted: scene.UpdateResult = update(state, Action.insert_text(initial))
    let selected: scene.UpdateResult = update(state, Action.select_all)
    var clipboard_bytes: []u8 = core.make_u8(64)
    var required: []i32 = core.make_i32(1)
    let copied: scene.UpdateResult = process_studio_effect_state(state, handle, clipboard_bytes, required, studio_effect_copy())
    let selection_after_rejection: text.TextSelection = text.model_selection(state.editor)
    let close_status: Int = host_runtime.window_destroy(handle)
    if inserted.diagnostic != 0:
        return 2
    if selected.diagnostic != 0:
        return 3
    if copied.diagnostic != scene.error_state():
        return 4
    if state.revision != 2:
        return 5
    if text.model_len(state.editor) != 3 || !selection_after_rejection.active || selection_after_rejection.anchor != 0 || selection_after_rejection.focus != 3:
        return 6
    if state.editor.bytes[0] != 97 || state.editor.bytes[1] != 98 || state.editor.bytes[2] != 99:
        return 8
    if close_status != scene.error_ok():
        return 9
    return 0

func verify_studio_close_route() -> Bool
uses alloc, mem:
    var scene_words: []i32 = core.make_i32(4096)
    var scene_bytes: []u8 = core.make_u8(2048)
    var window: scene.WindowRuntime = scene.window_init(scene_words, scene_bytes, 1)
    if scene.window_set_metrics(window, 800 * 64, 600 * 64, 64, 65536) != scene.error_ok():
        return false
    var state: State = empty_state()
    if view(state, window) != 12:
        return false
    var event_words: []i32 = core.make_i32(40)
    var event_text: []u8 = core.make_u8(1)
    var event_route: []i32 = core.make_i32(24)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, event_route, event_state)
    if scene.event_runtime_reset(events) != scene.error_ok():
        return false
    var packet: []i32 = core.make_i32(32)
    if host_packet.event_packet_begin(packet, 1, 0, 1) != scene.error_ok():
        return false
    if host_packet.event_packet_set_record(packet, 0, scene.event_kind_close(), 1, 0, 0, 0, 0, 1, 0, 0, 0, 1) != scene.error_ok():
        return false
    let close_result: scene.UpdateResult = dispatch_host_packet(state, window, events, packet)
    return close_result.quit && close_result.diagnostic == 0 && close_result.revision_lo == state.revision

func verify_studio_keyboard_route() -> Bool
uses alloc, mem:
    var state: State = empty_state()
    var initial: []u8 = core.make_u8(3)
    initial[0] = 97
    initial[1] = 98
    initial[2] = 99
    let initial_result: scene.UpdateResult = update(state, Action.insert_text(initial))
    if initial_result.diagnostic != 0 || state.revision != 1:
        return false
    var scene_words: []i32 = core.make_i32(4096)
    var scene_bytes: []u8 = core.make_u8(2048)
    var window: scene.WindowRuntime = scene.window_init(scene_words, scene_bytes, 1)
    if scene.window_set_metrics(window, 800 * 64, 600 * 64, 64, 65536) != scene.error_ok() || view(state, window) != 12:
        return false
    var event_words: []i32 = core.make_i32(128)
    var event_text: []u8 = core.make_u8(1)
    var event_route: []i32 = core.make_i32(24)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, event_route, event_state)
    if scene.event_runtime_reset(events) != scene.error_ok() || scene.event_request_focus(events, window.scene, scene.resolved_scene(window.scene), scene.key(7, 1)) != scene.error_ok():
        return false
    var packet: []i32 = core.make_i32(128)
    if host_packet.event_packet_begin(packet, 10, 0, 1) != scene.error_ok():
        return false
    let key_home: Int = host_packet.event_packet_set_record(packet, 0, scene.event_kind_key_down(), 1, scene.event_key_home(), 0, 0, 0, 1, 0, 0, 0, 1)
    let key_select: Int = host_packet.event_packet_set_record(packet, 1, scene.event_kind_key_down(), 1, scene.event_key_right(), 0, 0, scene.event_modifier_shift(), 2, 0, 0, 0, 2)
    let key_backspace: Int = host_packet.event_packet_set_record(packet, 2, scene.event_kind_key_down(), 1, scene.event_key_backspace(), 0, 0, 0, 3, 0, 0, 0, 3)
    let key_end: Int = host_packet.event_packet_set_record(packet, 3, scene.event_kind_key_down(), 1, scene.event_key_end(), 0, 0, 0, 4, 0, 0, 0, 4)
    let key_enter: Int = host_packet.event_packet_set_record(packet, 4, scene.event_kind_key_down(), 1, scene.event_key_enter(), 0, 0, 0, 5, 0, 0, 0, 5)
    let key_undo: Int = host_packet.event_packet_set_record(packet, 5, scene.event_kind_key_down(), 1, 90, 0, 0, scene.event_modifier_control(), 6, 0, 0, 0, 6)
    let key_redo: Int = host_packet.event_packet_set_record(packet, 6, scene.event_kind_key_down(), 1, 90, 0, 0, scene.event_modifier_control() + scene.event_modifier_shift(), 7, 0, 0, 0, 7)
    let key_palette: Int = host_packet.event_packet_set_record(packet, 7, scene.event_kind_key_down(), 1, 80, 0, 0, scene.event_modifier_meta(), 8, 0, 0, 0, 8)
    let key_select_all: Int = host_packet.event_packet_set_record(packet, 8, scene.event_kind_key_down(), 1, 65, 0, 0, scene.event_modifier_control(), 9, 0, 0, 0, 9)
    let key_text_scale: Int = host_packet.event_packet_set_record(packet, 9, scene.event_kind_key_down(), 1, 84, 0, 0, scene.event_modifier_control() + scene.event_modifier_shift(), 10, 0, 0, 0, 10)
    if key_home != scene.error_ok() || key_select != scene.error_ok() || key_backspace != scene.error_ok() || key_end != scene.error_ok() || key_enter != scene.error_ok() || key_undo != scene.error_ok() || key_redo != scene.error_ok() || key_palette != scene.error_ok() || key_select_all != scene.error_ok() || key_text_scale != scene.error_ok():
        return false
    let keyboard_result: scene.UpdateResult = dispatch_host_packet(state, window, events, packet)
    let selection: text.TextSelection = text.model_selection(state.editor)
    return keyboard_result.diagnostic == 0 && keyboard_result.revision_lo == 11 && state.revision == 11 && state.palette_open && state.text_scale_16_16 == 131072 && text.model_len(state.editor) == 3 && state.editor.bytes[0] == 98 && state.editor.bytes[1] == 99 && state.editor.bytes[2] == 10 && selection.active && selection.anchor == 0 && selection.focus == 3

func verify_studio_state_round_trip() -> Bool
uses alloc, mem:
    var state: State = empty_state()
    var editor_text: []u8 = core.make_u8(3)
    editor_text[0] = 97
    editor_text[1] = 98
    editor_text[2] = 99
    let edit: text.TextEditResult = text.model_insert_bytes(state.editor, editor_text.borrow())
    state.workspace_width = 240 * 64
    state.theme = 2
    state.density = 0
    state.locale = 1
    state.text_scale_16_16 = 131072
    var payload: []u8 = core.make_u8(256)
    let written: Int = serialize_studio_state(state, payload)
    if !edit.ok || written != studio_state_header_bytes() + 3:
        return false
    var restored: State = init()
    if restore_studio_state(restored, payload.prefix(written).borrow()) != scene.error_ok():
        return false
    if restored.workspace_width != 240 * 64 || restored.theme != 2 || restored.density != 0 || restored.locale != 1 || restored.text_scale_16_16 != 131072 || text.model_len(restored.editor) != 3 || restored.editor.bytes[0] != 97 || restored.editor.bytes[1] != 98 || restored.editor.bytes[2] != 99:
        return false
    payload[9] = 3
    let rejected: Int = restore_studio_state(restored, payload.prefix(written).borrow())
    return rejected == scene.error_invalid() && restored.workspace_width == 240 * 64 && restored.theme == 2 && text.model_len(restored.editor) == 3

func verify_studio_workspace_surfaces() -> Int
uses alloc, mem:
    var state: State = init()
    var scene_words: []i32 = core.make_i32(8192)
    var scene_bytes: []u8 = core.make_u8(4096)
    var window: scene.WindowRuntime = scene.window_init(scene_words, scene_bytes, 1)
    if scene.window_set_metrics(window, 1280 * 64, 800 * 64, 64, 65536) != scene.error_ok() || view(state, window) != 12:
        return 1
    let dashboard_update: scene.UpdateResult = update(state, Action.set_workspace_view(1))
    if dashboard_update.diagnostic != 0 || view(state, window) != 12 || !scene.text_equals(window.scene, scene.node_text(window.scene, scene.find_key(window.scene, scene.key(7, 1))), "DASHBOARD\n\nBuild                    Passing\nTests                    428\nCoverage                 94%\nLast deploy              2 min ago"):
        return 2
    let settings_update: scene.UpdateResult = update(state, Action.set_workspace_view(2))
    let theme_update: scene.UpdateResult = update(state, Action.cycle_theme)
    let density_update: scene.UpdateResult = update(state, Action.cycle_density)
    if settings_update.diagnostic != 0 || theme_update.diagnostic != 0 || density_update.diagnostic != 0 || view(state, window) != 12 || !scene.text_equals(window.scene, scene.node_text(window.scene, scene.find_key(window.scene, scene.key(7, 1))), "SETTINGS\n\nCtrl+Shift+Y    Cycle theme\nCtrl+Shift+G    Cycle density\nCtrl+Shift+L    Cycle locale\nCtrl+Shift+T    Text 100% / 200%"):
        return 3
    let diagnostics_update: scene.UpdateResult = update(state, Action.scroll_diagnostics(1))
    if diagnostics_update.diagnostic != 0 || view(state, window) != 12 || !scene.text_equals(window.scene, scene.node_text(window.scene, scene.find_key(window.scene, scene.key(8, 1))), "DIAGNOSTICS 5-8 / 16     Ctrl+PageDown\n\n05 assets ready\n06 a11y ready\n07 i18n ready\n08 motion ready"):
        return 4
    let editor_update: scene.UpdateResult = update(state, Action.set_workspace_view(0))
    if editor_update.diagnostic != 0 || view(state, window) != 12:
        return 5
    let resolved: scene.ResolvedScene = scene.resolved_scene(window.scene)
    var layout_entries: []i32 = core.make_i32(1024)
    var layout_index: []i32 = core.make_i32(128)
    var dirty_roots: []i32 = core.make_i32(64)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty_roots)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, window.scene, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, window.scene, resolved, 1280 * 64, 800 * 64, intrinsic) != scene.error_ok():
        return 6
    let tree_index: Int = scene.layout_cache_find_index(cache, scene.key(5, 1))
    if tree_index < 0:
        return 7
    let tree_box: scene.LayoutBox = scene.layout_box_at(cache, tree_index)
    var event_words: []i32 = core.make_i32(96)
    var event_text: []u8 = core.make_u8(1)
    var event_route: []i32 = core.make_i32(64)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, event_route, event_state)
    if scene.event_runtime_reset(events) != scene.error_ok():
        return 8
    var packet: []i32 = core.make_i32(96)
    let pointer_y: Int = tree_box.y + tree_box.height / 2
    if host_packet.event_packet_begin(packet, 3, 0, 1) != scene.error_ok():
        return 9
    let pointer_down: Int = host_packet.event_packet_set_record(packet, 0, scene.event_kind_pointer_down(), 1, 0, tree_box.x + tree_box.width - 64, pointer_y, 0, 1, 7, 0, 0, 1)
    let pointer_move: Int = host_packet.event_packet_set_record(packet, 1, scene.event_kind_pointer_move(), 1, 0, tree_box.x + 300 * 64, pointer_y, 0, 2, 7, 0, 0, 2)
    let pointer_up: Int = host_packet.event_packet_set_record(packet, 2, scene.event_kind_pointer_up(), 1, 0, tree_box.x + 300 * 64, pointer_y, 0, 3, 7, 0, 0, 3)
    if pointer_down != scene.error_ok() || pointer_move != scene.error_ok() || pointer_up != scene.error_ok():
        return 9
    var inspector_controller: StudioInspectorController = StudioInspectorController(open: false, key_hi: 0, key_lo: 0)
    let resize_result: scene.UpdateResult = dispatch_host_packet_with_layout(state, inspector_controller, window, cache, events, packet)
    if resize_result.diagnostic != 0 || state.workspace_width != 300 * 64:
        return 10
    return 0

func verify_studio_inspector_pointer_route() -> Int
uses alloc, mem:
    var state: State = init()
    var inspector_controller: StudioInspectorController = StudioInspectorController(open: false, key_hi: 7, key_lo: 1)
    var scene_words: []i32 = core.make_i32(4096)
    var scene_bytes: []u8 = core.make_u8(2048)
    var window: scene.WindowRuntime = scene.window_init(scene_words, scene_bytes, 1)
    if scene.window_set_metrics(window, 800 * 64, 600 * 64, 64, 65536) != scene.error_ok() || view(state, window) != 12:
        return 1
    let resolved: scene.ResolvedScene = scene.resolved_scene(window.scene)
    var layout_entries: []i32 = core.make_i32(1024)
    var layout_index: []i32 = core.make_i32(128)
    var dirty_roots: []i32 = core.make_i32(64)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty_roots)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, window.scene, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, window.scene, resolved, 800 * 64, 600 * 64, intrinsic) != scene.error_ok():
        return 2
    let inspector_layout_index: Int = scene.layout_cache_find_index(cache, scene.key(12, 1))
    if inspector_layout_index < 0:
        return 11
    let inspector_box: scene.LayoutBox = scene.layout_box_at(cache, inspector_layout_index)
    if inspector_box.width <= 0 || inspector_box.height <= 0:
        return 14
    var event_words: []i32 = core.make_i32(40)
    var event_text: []u8 = core.make_u8(1)
    var event_route: []i32 = core.make_i32(64)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, event_route, event_state)
    if scene.event_runtime_reset(events) != scene.error_ok():
        return 3
    var packet: []i32 = core.make_i32(32)
    let pointer_x: Int = inspector_box.x + inspector_box.width / 2
    let pointer_y: Int = inspector_box.y + inspector_box.height / 2
    if host_packet.event_packet_begin(packet, 1, 0, 1) != scene.error_ok() || host_packet.event_packet_set_record(packet, 0, scene.event_kind_pointer_down(), 1, 1, pointer_x, pointer_y, 0, 1, 0, 0, 0, 1) != scene.error_ok():
        return 4
    if host_packet.drain_event_packet(events, packet) != scene.error_ok() || scene.event_prepare_next_with_layout(events, window.scene, resolved, cache) != scene.error_ok():
        return 8
    var target_action: scene.ActionId = scene.action_id(-1, -1)
    var preflight_index: Int = 0
    while preflight_index < scene.event_route_count(events):
        let preflight_step: scene.EventRouteStep = scene.event_route_step_at(events, preflight_index)
        if preflight_step.phase == scene.event_phase_target():
            target_action = preflight_step.action
        let preflight_marked: Int = scene.event_mark_route_step_enqueued(events, preflight_index)
        preflight_index = preflight_index + 1
    let preflight_default: Int = scene.event_apply_default(events, window.scene, resolved)
    let preflight_finish: Int = scene.event_finish_route(events)
    let preflight_batch: Int = scene.event_finish_batch(events)
    if target_action.hi != scene.event_action_namespace() || target_action.lo != 3:
        return 9
    if scene.event_runtime_reset(events) != scene.error_ok():
        return 10
    let result: scene.UpdateResult = dispatch_host_packet_with_layout(state, inspector_controller, window, cache, events, packet)
    if result.diagnostic != 0:
        return 5
    if result.revision_lo != 0 || !inspector_controller.open:
        return 6
    var empty_inspector: []u8 = core.make_u8(0)
    let inspector_catalogs: StudioCatalogs = studio_catalogs()
    var view_token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    let view_tokens: morph.TokenTable = morph.precision_token_table(view_token_words)
    var view_layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if view_with_inspector(state, inspector_controller.open, scene.key(7, 1), window, inspector_catalogs, empty_inspector.borrow(), view_tokens, view_layout_words) != 13:
        return 7
    let opened: scene.ResolvedScene = scene.resolved_scene(window.scene)
    if scene.layout_cache_bind(cache, window.scene, opened) != scene.error_ok() || scene.layout_cache_compute(cache, window.scene, opened, 800 * 64, 600 * 64, intrinsic) != scene.error_ok() || scene.event_runtime_reset(events) != scene.error_ok():
        return 15
    let tree_layout_index: Int = scene.layout_cache_find_index(cache, scene.key(5, 1))
    if tree_layout_index < 0:
        return 16
    let tree_box: scene.LayoutBox = scene.layout_box_at(cache, tree_layout_index)
    var picker_packet: []i32 = core.make_i32(32)
    if host_packet.event_packet_begin(picker_packet, 1, 0, 2) != scene.error_ok() || host_packet.event_packet_set_record(picker_packet, 0, scene.event_kind_pointer_down(), 1, 1, tree_box.x + tree_box.width / 2, tree_box.y + tree_box.height / 2, 0, 2, 0, 0, 0, 2) != scene.error_ok():
        return 17
    let picker_result: scene.UpdateResult = dispatch_host_packet_with_layout(state, inspector_controller, window, cache, events, picker_packet)
    if picker_result.diagnostic != 0:
        return 18
    if picker_result.revision_lo != 0:
        return 19
    if inspector_controller.key_hi != 5 || inspector_controller.key_lo != 1:
        return 20
    return 0

func initialize_studio_application(runtime: inout StudioRuntime, width_26_6: Int, height_26_6: Int) -> Int
uses alloc, mem, surface:
    if runtime.initialized || width_26_6 <= 0 || height_26_6 <= 0:
        return scene.error_state()
    runtime.window = scene.window_init(runtime.scene_words, runtime.scene_bytes, 1)
    runtime.state = init()
    runtime.inspector_controller = StudioInspectorController(open: false, key_hi: 7, key_lo: 1)
    runtime.width_26_6 = width_26_6
    runtime.height_26_6 = height_26_6
    runtime.scale_26_6 = 64
    let initial_metrics: Int = scene.window_set_metrics(runtime.window, runtime.width_26_6, runtime.height_26_6, runtime.scale_26_6, 65536)
    if initial_metrics != scene.error_ok():
        return initial_metrics
    let open_status: Int = open_studio_window(runtime.spec_words, runtime.handle_words, runtime.width_26_6, runtime.height_26_6, runtime.scale_26_6)
    if open_status != scene.error_ok():
        return open_status
    runtime.handle = runtime.handle_words[0]
    // Host handles include a generation and slot. Bind the canonical scene to
    // that exact identity before any scene generation or Host event exists.
    runtime.window = scene.window_init(runtime.scene_words, runtime.scene_bytes, runtime.handle)
    var initial_host_metrics: []i32 = core.make_i32(host_runtime.window_metrics_word_count())
    let initial_host_metrics_status: Int = host_runtime.metrics(runtime.handle, host_runtime.metrics_window(), initial_host_metrics)
    if initial_host_metrics_status != scene.error_ok():
        let close_initial_metrics_failure: Int = host_runtime.window_destroy(runtime.handle)
        return initial_host_metrics_status
    runtime.width_26_6 = host_runtime.window_metrics_width_26_6(initial_host_metrics)
    runtime.height_26_6 = host_runtime.window_metrics_height_26_6(initial_host_metrics)
    runtime.scale_26_6 = host_runtime.window_metrics_scale_26_6(initial_host_metrics)
    let synchronized_metrics: Int = scene.window_set_metrics(runtime.window, runtime.width_26_6, runtime.height_26_6, runtime.scale_26_6, 65536)
    if synchronized_metrics != scene.error_ok():
        let close_synchronized_metrics_failure: Int = host_runtime.window_destroy(runtime.handle)
        return synchronized_metrics
    let settings_key_status: Int = initialize_studio_settings_key(runtime.settings_key)
    if settings_key_status != scene.error_ok():
        let close_settings_key_failure: Int = host_runtime.window_destroy(runtime.handle)
        return settings_key_status
    let settings_load_status: Int = host_runtime.settings(runtime.handle, host_runtime.settings_load(), runtime.settings_key.borrow(), runtime.settings_bytes, runtime.settings_required)
    if settings_load_status == scene.error_ok():
        let settings_length: Int = runtime.settings_required[0]
        if settings_length < 0 || settings_length > runtime.settings_bytes.len:
            let close_settings_size_failure: Int = host_runtime.window_destroy(runtime.handle)
            return scene.error_capacity()
        if settings_length > 0:
            let restore_status: Int = restore_studio_state(runtime.state, runtime.settings_bytes.prefix(settings_length).borrow())
    if settings_load_status != scene.error_ok() && settings_load_status != scene.error_unsupported():
        let close_settings_load_failure: Int = host_runtime.window_destroy(runtime.handle)
        return settings_load_status
    runtime.persisted_revision = runtime.state.revision
    runtime.catalogs = studio_catalogs()
    if !i18n.catalog_valid(runtime.catalogs.en_catalog) || !i18n.catalog_valid(runtime.catalogs.uk_catalog) || !i18n.catalog_valid(runtime.catalogs.ar_catalog):
        let close_catalog_failure: Int = host_runtime.window_destroy(runtime.handle)
        return scene.error_state()
    var font_handle_words: []i32 = core.make_i32(1)
    runtime.common_font = surface.register_font_pack(text.font_pack_common(), font_handle_words)
    runtime.emoji_font = surface.register_font_pack(text.font_pack_emoji(), font_handle_words)
    runtime.arabic_font = surface.register_font_pack(text.font_pack_arabic(), font_handle_words)
    if runtime.common_font.status != surface.text_status_ok():
        if runtime.emoji_font.status == surface.text_status_ok():
            let release_partial_emoji: Int = surface.release_font(runtime.emoji_font.font)
        if runtime.arabic_font.status == surface.text_status_ok():
            let release_common_failure_arabic: Int = surface.release_font(runtime.arabic_font.font)
        let close_font_failure: Int = host_runtime.window_destroy(runtime.handle)
        return scene.error_state()
    if runtime.emoji_font.status != surface.text_status_ok():
        let release_partial_common: Int = surface.release_font(runtime.common_font.font)
        if runtime.arabic_font.status == surface.text_status_ok():
            let release_emoji_failure_arabic: Int = surface.release_font(runtime.arabic_font.font)
        let close_emoji_font_failure: Int = host_runtime.window_destroy(runtime.handle)
        return scene.error_state()
    if runtime.arabic_font.status != surface.text_status_ok():
        let release_arabic_common: Int = surface.release_font(runtime.common_font.font)
        let release_arabic_emoji: Int = surface.release_font(runtime.emoji_font.font)
        let close_arabic_font_failure: Int = host_runtime.window_destroy(runtime.handle)
        return scene.error_state()
    runtime.fallback_handles[0] = runtime.common_font.font.value
    runtime.fallback_handles[1] = runtime.emoji_font.font.value
    runtime.fallback_handles[2] = runtime.arabic_font.font.value
    runtime.fallback = text.font_fallback_chain(runtime.fallback_handles, 3, text.font_pack_emoji())
    runtime.events = scene.event_runtime_init(runtime.event_words, runtime.event_text, runtime.event_route, runtime.event_state)
    if scene.event_runtime_reset(runtime.events) != scene.error_ok():
        let release_event_common: Int = surface.release_font(runtime.common_font.font)
        let release_event_emoji: Int = surface.release_font(runtime.emoji_font.font)
        let release_event_arabic: Int = surface.release_font(runtime.arabic_font.font)
        let close_event_failure: Int = host_runtime.window_destroy(runtime.handle)
        return scene.error_state()
    runtime.layout_cache = scene.layout_cache_init(runtime.layout_entries, runtime.layout_index, runtime.dirty_roots)
    runtime.intrinsic = scene.intrinsic_measurements(runtime.intrinsic_words, 0)
    // Covers the full canonical Studio scene plus the bounded 512-byte live
    // Inspector report without changing the no-per-frame-allocation contract.
    runtime.text_builder = text_frame.init(runtime.run_words, runtime.glyph_words, runtime.glyph_entries, runtime.glyph_pixels)
    runtime.display = scene.display_list_init(runtime.display_words, runtime.display_spans)
    // Two transactional banks cover the canonical 1280x800 flagship at 2x:
    // 40x25 = 1000 tiles, with two metadata words and two words per tile.
    runtime.damage_plan = frame.init(runtime.tile_words)
    runtime.gpu_policy = gpu.policy(16777216)
    runtime.gpu_probe_cpu_us = 0
    runtime.gpu_probe_gpu_us = 0
    runtime.gpu_probe_equivalent = false
    runtime.gpu_probe_status = 0
    runtime.gpu_device_created = false
    runtime.gpu_inspector_refresh_pending = false
    runtime.motion_scheduler = motion.scheduler(runtime.motion_words, false)
    runtime.motion_overrides = scene.motion_overrides(runtime.motion_override_words, 1)
    runtime.motion_palette_open = false
    runtime.motion_overlay_pending = false
    runtime.view_tokens = morph.precision_token_table(runtime.view_token_words)
    runtime.shadow_cache = cpu.shadow_cache_init(runtime.shadow_cache_words, runtime.shadow_cache_pixels)
    runtime.scheduler = surface_loop.scheduler_init()
    if core.surface_inspector_enabled():
        let inspector_init_status: Int = initialize_studio_inspector(runtime)
        if inspector_init_status != scene.error_ok():
            let release_inspector_common: Int = surface.release_font(runtime.common_font.font)
            let release_inspector_emoji: Int = surface.release_font(runtime.emoji_font.font)
            let release_inspector_arabic: Int = surface.release_font(runtime.arabic_font.font)
            let close_inspector_failure: Int = host_runtime.window_destroy(runtime.handle)
            return inspector_init_status
    runtime.editor_focused = false
    runtime.initialized = true
    return scene.error_ok()

func sync_studio_text_scale(runtime: inout StudioRuntime) -> Int:
    return scene.window_set_metrics(runtime.window, scene.window_width_26_6(runtime.window), scene.window_height_26_6(runtime.window), scene.window_scale_26_6(runtime.window), runtime.state.text_scale_16_16)

func build_studio_frame(runtime: inout StudioRuntime) -> Int
uses alloc, capability, mem, surface:
    if !runtime.initialized:
        return scene.error_state()
    if !surface_loop.scheduler_should_build(runtime.scheduler):
        return scene.error_ok()
    let allocation_before_status: Int = surface.allocation_snapshot(runtime.allocation_before)
    if allocation_before_status != surface.text_status_ok():
        return scene.error_state()
    let text_scale_changed: Bool = scene.window_text_scale_16_16(runtime.window) != runtime.state.text_scale_16_16
    let text_scale_status: Int = sync_studio_text_scale(runtime)
    if text_scale_status != scene.error_ok():
        return text_scale_status
    let old_scene: scene.ResolvedScene = scene.resolved_scene(runtime.window.scene)
    let old_display: scene.DisplayList = runtime.display
    let had_previous_frame: Bool = old_scene.epoch > 0 && scene.display_list_generation(old_display) > 0
    let presentation_changed: Bool = text_scale_changed || runtime.width_26_6 != scene.window_width_26_6(runtime.window) || runtime.height_26_6 != scene.window_height_26_6(runtime.window) || runtime.scale_26_6 != scene.window_scale_26_6(runtime.window)
    var inspector_content: []u8 = runtime.settings_bytes.prefix(0)
    if core.surface_inspector_enabled():
        if runtime.inspector_controller.open && had_previous_frame:
            let inspector_pre_status: Int = prepare_studio_inspector(runtime, old_scene, old_display)
            if inspector_pre_status != scene.error_ok():
                return 85
            inspector_content = runtime.inspector_text.prefix(runtime.inspector_text_len)
    let motion_now_ms: Int = surface.now_ms()
    if motion_now_ms < 0:
        return scene.error_state()
    if runtime.state.palette_open != runtime.motion_palette_open:
        runtime.motion_overlay_pending = true
        runtime.motion_palette_open = runtime.state.palette_open
    let motion_was_active: Bool = runtime.scheduler.animations > 0
    let motion_tick_status: Int = motion.tick(runtime.motion_scheduler, motion_now_ms)
    let motion_sync_status: Int = motion.sync_frame_scheduler(runtime.motion_scheduler, runtime.scheduler)
    if motion_tick_status != motion.status_ok() || motion_sync_status != motion.status_ok():
        return scene.error_state()
    if motion_was_active && runtime.scheduler.animations == 0:
        let final_motion_frame_status: Int = surface_loop.scheduler_request_frame(runtime.scheduler, surface_loop.dirty_paint())
        if final_motion_frame_status != surface_loop.status_ok():
            return scene.error_state()
    if surface_loop.scheduler_begin_frame(runtime.scheduler) != surface_loop.status_frame():
        return 10
    let profile_start: Int = surface.now_ms()
    var expected_studio_nodes: Int = 11
    if runtime.state.palette_open:
        expected_studio_nodes = expected_studio_nodes + 1
    if core.surface_inspector_enabled():
        expected_studio_nodes = expected_studio_nodes + 1
        if runtime.inspector_controller.open:
            expected_studio_nodes = expected_studio_nodes + 1
    var view_focused: scene.Key = scene.event_focused_key(runtime.events)
    if !runtime.editor_focused:
        view_focused = scene.key(7, 1)
    if view_with_inspector(runtime.state, runtime.inspector_controller.open, view_focused, runtime.window, runtime.catalogs, inspector_content.borrow(), runtime.view_tokens, runtime.view_layout_words) != expected_studio_nodes:
        let abort_view: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 11
    if !runtime.editor_focused:
        let focus_status: Int = scene.event_request_focus(runtime.events, runtime.window.scene, scene.resolved_scene(runtime.window.scene), scene.key(7, 1))
        if focus_status != scene.error_ok():
            let abort_focus: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
            return 15
        runtime.editor_focused = true
    let profile_view_done: Int = surface.now_ms()
    let resolved: scene.ResolvedScene = scene.resolved_scene(runtime.window.scene)
    let bind_status: Int = scene.layout_cache_bind(runtime.layout_cache, runtime.window.scene, resolved)
    let layout_status: Int = scene.layout_cache_compute(runtime.layout_cache, runtime.window.scene, resolved, scene.window_width_26_6(runtime.window), scene.window_height_26_6(runtime.window), runtime.intrinsic)
    let profile_layout_done: Int = surface.now_ms()
    var text_status: Int = scene.error_ok()
    if had_previous_frame:
        text_status = text_frame.build_incremental(runtime.text_builder, runtime.window.scene, old_scene, resolved, runtime.fallback, runtime.text_scratch, runtime.shape_scratch, runtime.raster_scratch, runtime.glyph_metrics, runtime.text_required)
    else:
        text_status = text_frame.build(runtime.text_builder, runtime.window.scene, resolved, runtime.fallback, runtime.text_scratch, runtime.shape_scratch, runtime.raster_scratch, runtime.glyph_metrics, runtime.text_required)
    let profile_text_done: Int = surface.now_ms()
    let runs: scene.GlyphRunTable = text_frame.glyph_runs(runtime.text_builder)
    runtime.motion_overrides = scene.motion_overrides(runtime.motion_override_words, resolved.epoch)
    let palette_sample: motion.MotionSample = motion.sample(runtime.motion_scheduler, motion.key(11, 1))
    var motion_override_status: Int = scene.error_ok()
    if palette_sample.status == motion.status_ok() && palette_sample.value < 255:
        motion_override_status = scene.motion_override_put(runtime.motion_overrides, scene.key(11, 1), 0, 0, 65536, 65536, palette_sample.value)
    var display_status: Int = motion_override_status
    if display_status == scene.error_ok():
        display_status = scene.display_list_build_animated(runtime.display, runtime.window.scene, resolved, runtime.layout_cache, runs, runtime.motion_overrides)
    let generation: Int = scene.display_list_generation(runtime.display)
    let physical_width: Int = scene.window_width_26_6(runtime.window) * scene.window_scale_26_6(runtime.window) / 4096
    let physical_height: Int = scene.window_height_26_6(runtime.window) * scene.window_scale_26_6(runtime.window) / 4096
    var damage_begin: Int = scene.error_ok()
    var damage_mark: Int = scene.error_ok()
    if had_previous_frame && !presentation_changed:
        let diff_status: Int = scene.diff_scenes_indexed(runtime.window.scene, old_scene, resolved, runtime.diff_index, runtime.diff_entries, runtime.diff_counts)
        if diff_status != scene.error_ok():
            damage_begin = diff_status
        else:
            damage_begin = frame.build_from_display_diff(runtime.damage_plan, generation, physical_width, physical_height, 64, old_display, runtime.display, runtime.diff_entries)
            if damage_begin == scene.error_ok() && (runtime.scheduler.animations > 0 || motion_was_active):
                let old_palette_span: Int = scene.display_list_span_find(old_display, scene.key(11, 1))
                let new_palette_span: Int = scene.display_list_span_find(runtime.display, scene.key(11, 1))
                if frame.mark_display_span_for_diff(runtime.damage_plan, old_display, old_palette_span, scene.diff_mask_motion(), physical_width, physical_height, 64) != scene.error_ok() || frame.mark_display_span_for_diff(runtime.damage_plan, runtime.display, new_palette_span, scene.diff_mask_motion(), physical_width, physical_height, 64) != scene.error_ok():
                    damage_begin = scene.error_invalid()
    else:
        damage_begin = frame.begin(runtime.damage_plan, generation, physical_width, physical_height, 64)
        if damage_begin == scene.error_ok():
            damage_mark = frame.mark_rect(runtime.damage_plan, 0, 0, scene.window_width_26_6(runtime.window), scene.window_height_26_6(runtime.window), physical_width, physical_height, scene.window_scale_26_6(runtime.window))
    let damage_commit: Int = frame.commit(runtime.damage_plan, generation, physical_width, physical_height, 64)
    if bind_status != scene.error_ok():
        let abort_bind: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 20
    if layout_status != scene.error_ok():
        let abort_layout: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 30
    if text_status != scene.error_ok():
        let abort_text: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 40 + text_status
    if display_status != scene.error_ok():
        let abort_display: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 50
    let accessibility_written: Int = scene.serialize_accessibility_payload_with_focus(runtime.window.scene, resolved, runtime.layout_cache, scene.event_focused_key(runtime.events), runtime.accessibility_storage)
    if accessibility_written <= 0:
        let abort_accessibility: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 55
    let accessibility_status: Int = host_runtime.accessibility(runtime.handle, generation, runtime.accessibility_storage.prefix(accessibility_written).borrow())
    if accessibility_status != scene.error_ok():
        let abort_accessibility_host: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 56
    if damage_begin != scene.error_ok():
        let abort_damage_begin: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 60
    if damage_mark != scene.error_ok():
        let abort_damage_mark: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 70
    if damage_commit != scene.error_ok():
        let abort_damage_commit: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 80
    if core.surface_inspector_enabled():
        if runtime.inspector_controller.open:
            let inspector_status: Int = capture_studio_inspector(runtime, resolved)
            if inspector_status != scene.error_ok():
                let abort_inspector: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
                return 85
    let profile_packet_done: Int = surface.now_ms()
    let resources: cpu.FrameResources = text_frame.frame_resources(runtime.text_builder)
    runtime.runtime_metrics[1] = (profile_packet_done - profile_start) * 1000
    if runtime.runtime_metrics[0] / 4 % 2 == 1:
        runtime.runtime_metrics[0] = runtime.runtime_metrics[0] - 4
    runtime.runtime_metrics[5] = 0
    runtime.runtime_metrics[6] = 0
    let input_timestamp_ms: Int = scene.event_last_input_timestamp(runtime.events)
    let input_serial: Int = scene.event_last_input_serial(runtime.events)
    if input_timestamp_ms > 0 && input_serial > 0:
        runtime.runtime_metrics[0] = runtime.runtime_metrics[0] + 4
        runtime.runtime_metrics[5] = input_timestamp_ms
        runtime.runtime_metrics[6] = input_serial
    let gpu_policy_state_before_prepare: Int = runtime.gpu_policy.state
    let gpu_prepare_status: Int = prepare_studio_gpu_probe(runtime)
    if gpu_prepare_status != scene.error_ok():
        let abort_gpu_prepare: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 86
    let present_status: Int = present_studio_frame(runtime.handle, scene.window_width_26_6(runtime.window), scene.window_height_26_6(runtime.window), scene.window_scale_26_6(runtime.window), generation, runtime.display, resources, runtime.damage_plan, runtime.hashes, runtime.runtime_metrics, runtime.allocation_before.borrow(), runtime.allocation_after, runtime.gpu_policy, runtime.gpu_device, runtime.gpu_command_scratch, runtime.gpu_resource_packet, runtime.gpu_backend, runtime.gpu_probe_metrics, runtime.shadow_cache, runtime.render_scratch, runtime.render_clips, runtime.display_storage, runtime.resource_storage, runtime.damage_storage, runtime.metrics_storage, runtime.packet_storage, runtime.lease_words)
    if present_status != scene.error_ok():
        let abort_present: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        // No mapping was acquired or mutated. Preserve the scheduler's dirty
        // state and let the blocking application step wait for compositor
        // progress before retrying this exact canonical frame.
        if present_status == scene.error_busy():
            return scene.error_busy()
        return 90 + present_status
    var gpu_finish_status: Int = scene.error_ok()
    if runtime.gpu_policy.state != gpu.state_probe_pending() || runtime.gpu_device_created:
        gpu_finish_status = finish_studio_gpu_probe(runtime, generation)
    if gpu_finish_status != scene.error_ok():
        let abort_gpu_finish: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 93
    if runtime.scheduler.animations == 0 && runtime.gpu_policy.state == gpu.state_gpu_ready():
        if runtime.gpu_device_created:
            let static_probe_destroy_status: Int = core.surface_v2_vulkan_device_destroy(runtime.gpu_device)
            runtime.gpu_device_created = false
            if static_probe_destroy_status != gpu.status_ok():
                let abort_static_probe_destroy: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
                return 93
        let static_probe_lost_status: Int = gpu.device_lost(runtime.gpu_policy, 0)
        let static_probe_fallback_status: Int = gpu.fallback_cpu(runtime.gpu_policy)
        if static_probe_lost_status != gpu.status_ok() || static_probe_fallback_status != gpu.status_ok():
            let abort_static_probe_policy: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
            return 93
    let gpu_observe_status: Int = observe_studio_gpu_frame(runtime)
    if gpu_observe_status != gpu.status_ok():
        let abort_gpu_observe: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 93
    let schedule_gpu_probe_frame: Bool = runtime.scheduler.animations == 0 && runtime.gpu_policy.state == gpu.state_probe_pending() && !runtime.gpu_device_created
    let refresh_completed_gpu_probe: Bool = gpu_policy_state_before_prepare == gpu.state_probe_pending() && runtime.gpu_policy.state != gpu.state_probe_pending() && core.surface_inspector_enabled() && runtime.inspector_controller.open
    let refresh_cpu_renderer_after_probe: Bool = runtime.gpu_inspector_refresh_pending && runtime.gpu_backend[0] == presenter.backend_cpu() && core.surface_inspector_enabled() && runtime.inspector_controller.open
    if core.surface_inspector_enabled() && runtime.inspector_controller.open:
        let renderer_inspector_status: Int = inspector.capture_renderer(runtime.inspector_snapshot, runtime.gpu_backend[0], runtime.gpu_probe_cpu_us, runtime.gpu_probe_gpu_us, runtime.gpu_probe_equivalent, runtime.gpu_device_created, runtime.gpu_probe_status, runtime.gpu_policy.state, runtime.gpu_policy.benefit_streak)
        if renderer_inspector_status != scene.error_ok():
            let abort_renderer_inspector: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
            return 93
        let renderer_phase_inspector_status: Int = inspector.capture_renderer_phases(runtime.inspector_snapshot, runtime.gpu_probe_metrics.window(7, 5).borrow())
        if renderer_phase_inspector_status != scene.error_ok():
            let abort_renderer_phase_inspector: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
            return 93
    if scene.event_clear_input_correlation(runtime.events) != scene.error_ok():
        let abort_input_metrics: Int = surface_loop.scheduler_abort_frame(runtime.scheduler)
        return 94
    runtime.width_26_6 = scene.window_width_26_6(runtime.window)
    runtime.height_26_6 = scene.window_height_26_6(runtime.window)
    runtime.scale_26_6 = scene.window_scale_26_6(runtime.window)
    let profile_present_done: Int = surface.now_ms()
    runtime.profile_words[0] = profile_view_done - profile_start
    runtime.profile_words[1] = profile_layout_done - profile_view_done
    runtime.profile_words[2] = profile_text_done - profile_layout_done
    runtime.profile_words[3] = profile_packet_done - profile_text_done
    runtime.profile_words[4] = profile_present_done - profile_packet_done
    runtime.profile_words[5] = profile_present_done - profile_start
    runtime.profile_words[6] = scene.display_list_command_count(runtime.display)
    runtime.profile_words[7] = frame.tile_count(runtime.damage_plan)
    var profile_reset_index: Int = 8
    while profile_reset_index < runtime.profile_words.len:
        runtime.profile_words[profile_reset_index] = 0
        profile_reset_index = profile_reset_index + 1
    var profile_command_index: Int = 0
    while profile_command_index < runtime.profile_words[6]:
        let profile_opcode: Int = scene.display_list_command_opcode(runtime.display, profile_command_index)
        if profile_opcode == scene.display_op_fill_rect() || profile_opcode == scene.display_op_fill_rrect():
            runtime.profile_words[8] = runtime.profile_words[8] + 1
            var profile_alpha_index: Int = 7
            if profile_opcode == scene.display_op_fill_rrect():
                profile_alpha_index = 8
                runtime.profile_words[17] = runtime.profile_words[17] + 1
            else:
                runtime.profile_words[16] = runtime.profile_words[16] + 1
            let profile_fill_alpha: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, profile_alpha_index)
            if profile_fill_alpha == 255:
                runtime.profile_words[14] = runtime.profile_words[14] + 1
                if profile_opcode == scene.display_op_fill_rrect():
                    runtime.profile_words[19] = runtime.profile_words[19] + 1
            else:
                runtime.profile_words[15] = runtime.profile_words[15] + 1
            let profile_fill_width: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 2) / 64
            let profile_fill_height: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 3) / 64
            runtime.profile_words[20] = runtime.profile_words[20] + profile_fill_width * profile_fill_height
        else if profile_opcode == scene.display_op_gradient_rrect():
            runtime.profile_words[9] = runtime.profile_words[9] + 1
        else if profile_opcode == scene.display_op_border_rrect():
            runtime.profile_words[10] = runtime.profile_words[10] + 1
        else if profile_opcode == scene.display_op_shadow_rrect():
            runtime.profile_words[11] = runtime.profile_words[11] + 1
            runtime.profile_words[23] = runtime.profile_words[23] + 1
            let profile_shadow_x: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 0)
            let profile_shadow_y: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 1)
            let profile_shadow_width: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 2)
            let profile_shadow_height: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 3)
            let profile_shadow_offset_x: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 5)
            let profile_shadow_offset_y: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 6)
            let profile_shadow_blur: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 7)
            let profile_shadow_spread: Int = scene.display_list_command_payload_at(runtime.display, profile_command_index, 8)
            let profile_shadow_left: Int = profile_shadow_x + profile_shadow_offset_x - profile_shadow_spread
            let profile_shadow_top: Int = profile_shadow_y + profile_shadow_offset_y - profile_shadow_spread
            let profile_shadow_right: Int = profile_shadow_x + profile_shadow_offset_x + profile_shadow_width + profile_shadow_spread
            let profile_shadow_bottom: Int = profile_shadow_y + profile_shadow_offset_y + profile_shadow_height + profile_shadow_spread
            if profile_shadow_left % 64 == 0 && profile_shadow_top % 64 == 0 && profile_shadow_right % 64 == 0 && profile_shadow_bottom % 64 == 0:
                runtime.profile_words[22] = runtime.profile_words[22] + 1
            else:
                runtime.profile_words[26] = runtime.profile_words[26] + 1
            runtime.profile_words[24] = runtime.profile_words[24] + (profile_shadow_blur + 63) / 64
            runtime.profile_words[25] = runtime.profile_words[25] + ((profile_shadow_right - profile_shadow_left) / 64) * ((profile_shadow_bottom - profile_shadow_top) / 64)
            runtime.profile_words[27] = runtime.profile_words[27] + profile_shadow_spread / 64
        else if profile_opcode == scene.display_op_glyph_run():
            runtime.profile_words[12] = runtime.profile_words[12] + 1
        else if profile_opcode == scene.display_op_clip_rect() || profile_opcode == scene.display_op_clip_rrect() || profile_opcode == scene.display_op_clip_path():
            runtime.profile_words[13] = runtime.profile_words[13] + 1
        profile_command_index = profile_command_index + 1
    runtime.profile_words[18] = cpu.damage_coalesced_rect_count(runtime.damage_plan)
    runtime.profile_words[21] = runtime.profile_words[7] - runtime.profile_words[18]
    runtime.profile_words[28] = cpu.shadow_cache_entry_count(runtime.shadow_cache)
    runtime.profile_words[29] = cpu.shadow_cache_hit_count(runtime.shadow_cache)
    let profile_motion_sample: motion.MotionSample = motion.sample(runtime.motion_scheduler, motion.key(11, 1))
    runtime.profile_words[30] = motion_now_ms
    runtime.profile_words[31] = runtime.scheduler.animations
    runtime.profile_words[32] = profile_motion_sample.value
    runtime.profile_words[33] = runtime.gpu_policy.state
    runtime.profile_words[34] = runtime.gpu_backend[0]
    runtime.profile_words[35] = text_frame.run_count(runtime.text_builder)
    runtime.profile_words[36] = text_frame.glyph_count(runtime.text_builder)
    runtime.profile_words[37] = text_frame.resource_count(runtime.text_builder)
    if surface_loop.scheduler_commit_frame(runtime.scheduler, true, true) != surface_loop.status_ok():
        return 95
    if schedule_gpu_probe_frame:
        if surface_loop.scheduler_request_frame(runtime.scheduler, surface_loop.dirty_paint()) != surface_loop.status_ok():
            return 96
    if refresh_completed_gpu_probe:
        if surface_loop.scheduler_request_frame(runtime.scheduler, surface_loop.dirty_scene()) != surface_loop.status_ok():
            return 96
        runtime.gpu_inspector_refresh_pending = true
    if refresh_cpu_renderer_after_probe:
        if surface_loop.scheduler_request_frame(runtime.scheduler, surface_loop.dirty_scene()) != surface_loop.status_ok():
            return 96
        runtime.gpu_inspector_refresh_pending = false
    if runtime.motion_overlay_pending:
        let overlay_motion_now_ms: Int = surface.now_ms()
        var overlay_motion_status: Int = motion.status_ok()
        if runtime.state.palette_open:
            overlay_motion_status = motion.start(runtime.motion_scheduler, motion.key(11, 1), overlay_motion_now_ms, 360, 255, 0, motion.easing_linear())
        else:
            overlay_motion_status = motion.start(runtime.motion_scheduler, motion.key(11, 1), overlay_motion_now_ms, 360, 0, 255, motion.easing_linear())
        let overlay_motion_sync_status: Int = motion.sync_frame_scheduler(runtime.motion_scheduler, runtime.scheduler)
        if overlay_motion_status != motion.status_ok() || overlay_motion_sync_status != motion.status_ok():
            return 97
        runtime.motion_overlay_pending = false
    return scene.error_ok()

func apply_studio_event_batch(runtime: inout StudioRuntime, event_result: scene.UpdateResult) -> Int
uses alloc, capability, mem, surface:
    if event_result.diagnostic != 0:
        return -event_result.diagnostic
    let deferred_effect: Int = scene.event_take_deferred_effects(runtime.events)
    let effect_result: scene.UpdateResult = process_studio_effect(runtime, deferred_effect)
    if effect_result.diagnostic != 0:
        return -effect_result.diagnostic
    if runtime.state.revision != runtime.persisted_revision:
        let persist_status: Int = persist_studio_state(runtime)
        if persist_status != scene.error_ok() && persist_status != scene.error_unsupported():
            return -98
    if event_result.quit:
        return 1
    var rebuild_scope: Int = scene.event_take_deferred_rebuild_scope(runtime.events)
    if effect_result.rebuild_scope > rebuild_scope:
        rebuild_scope = effect_result.rebuild_scope
    if rebuild_scope > 0:
        let requested: Int = surface_loop.scheduler_request_frame(runtime.scheduler, surface_loop.dirty_scene())
        if requested != surface_loop.status_ok():
            return -97
    return 0

func step_studio_application(runtime: inout StudioRuntime, timeout_ms: Int) -> Int
uses alloc, capability, mem, surface:
    var paced_animation: Bool = false
    if timeout_ms < 0 && runtime.scheduler.animations > 0:
        // Browser re-entry is already requestAnimationFrame-paced. A blocking
        // native loop must instead let Wayland release/frame callbacks arrive
        // before it attempts the next persistent-buffer frame.
        let paced_result: scene.UpdateResult = wait_and_dispatch_host_packet(runtime.state, runtime.inspector_controller, runtime.window, runtime.layout_cache, runtime.events, runtime.host_words, runtime.retry_words, runtime.required_words, 16)
        let paced_status: Int = apply_studio_event_batch(runtime, paced_result)
        if paced_status != 0:
            return paced_status
        paced_animation = true
    let frame_status: Int = build_studio_frame(runtime)
    if frame_status == scene.error_busy():
        if timeout_ms < 0:
            let backpressure_result: scene.UpdateResult = wait_and_dispatch_host_packet(runtime.state, runtime.inspector_controller, runtime.window, runtime.layout_cache, runtime.events, runtime.host_words, runtime.retry_words, runtime.required_words, 16)
            return apply_studio_event_batch(runtime, backpressure_result)
        return 0
    if frame_status != scene.error_ok():
        return -frame_status
    if paced_animation || !surface_loop.scheduler_should_wait(runtime.scheduler):
        return 0
    if surface_loop.scheduler_host_waited(runtime.scheduler) != surface_loop.status_ok():
        return -96
    let event_result: scene.UpdateResult = wait_and_dispatch_host_packet(runtime.state, runtime.inspector_controller, runtime.window, runtime.layout_cache, runtime.events, runtime.host_words, runtime.retry_words, runtime.required_words, timeout_ms)
    let event_status: Int = apply_studio_event_batch(runtime, event_result)
    if event_status != 0:
        return event_status
    if surface_loop.scheduler_should_build(runtime.scheduler):
        let rebuilt: Int = build_studio_frame(runtime)
        if rebuilt != scene.error_ok() && rebuilt != scene.error_busy():
            return -rebuilt
    return 0

func shutdown_studio_application(runtime: inout StudioRuntime) -> Int
uses mem, surface:
    if !runtime.initialized:
        return scene.error_ok()
    var persist_status: Int = scene.error_ok()
    if runtime.state.revision != runtime.persisted_revision:
        persist_status = persist_studio_state(runtime)
    let release_common: Int = surface.release_font(runtime.common_font.font)
    let release_emoji: Int = surface.release_font(runtime.emoji_font.font)
    let release_arabic: Int = surface.release_font(runtime.arabic_font.font)
    var gpu_destroy_status: Int = gpu.status_ok()
    if runtime.gpu_device_created:
        gpu_destroy_status = core.surface_v2_vulkan_device_destroy(runtime.gpu_device)
        runtime.gpu_device_created = false
    let close_status: Int = host_runtime.window_destroy(runtime.handle)
    runtime.initialized = false
    let persist_failed: Bool = persist_status != scene.error_ok() && persist_status != scene.error_unsupported()
    if persist_failed || release_common != surface.text_status_ok() || release_emoji != surface.text_status_ok() || release_arabic != surface.text_status_ok() || gpu_destroy_status != gpu.status_ok() || close_status != scene.error_ok():
        return scene.error_state()
    return scene.error_ok()

@export("tetra_surface_web_step")
func studio_web_step() -> Int
uses alloc, capability, mem, surface:
    var runtime: StudioRuntime = studio_runtime
    let step_status: Int = step_studio_application(runtime, 0)
    if step_status != 0:
        let shutdown_status: Int = shutdown_studio_application(runtime)
    studio_runtime = runtime
    return step_status

@export("tetra_surface_web_animation_active")
func studio_web_animation_active() -> Int:
    if studio_runtime.initialized && studio_runtime.scheduler.animations > 0:
        return 1
    return 0

@export("tetra_surface_web_profile")
func studio_web_profile(index: Int) -> Int
uses mem:
    if index < 0 || index >= studio_runtime.profile_words.len:
        return -1
    return studio_runtime.profile_words[index]

func run_studio_application(max_event_batches: Int) -> Int
uses alloc, capability, mem, surface:
    if max_event_batches < -1:
        return scene.error_invalid()
    var width_26_6: Int = 800 * 64
    var height_26_6: Int = 600 * 64
    if max_event_batches == 0:
        width_26_6 = 320 * 64
        height_26_6 = 640 * 64
    var runtime: StudioRuntime = studio_runtime
    runtime.scene_words = core.make_i32(8192)
    runtime.scene_bytes = core.make_u8(2048)
    runtime.spec_words = core.make_i32(16)
    runtime.handle_words = core.make_i32(1)
    runtime.settings_key = core.make_u8(18)
    runtime.settings_bytes = core.make_u8(512)
    runtime.settings_required = core.make_i32(1)
    runtime.clipboard_bytes = core.make_u8(1024)
    runtime.clipboard_required = core.make_i32(1)
    runtime.profile_words = core.make_i32(38)
    runtime.fallback_handles = core.make_i32(3)
    runtime.event_words = core.make_i32(256)
    runtime.event_text = core.make_u8(2048)
    runtime.event_route = core.make_i32(256)
    runtime.event_state = core.make_i32(scene.event_runtime_state_len())
    runtime.host_words = core.make_i32(256)
    runtime.retry_words = core.make_i32(4096)
    runtime.required_words = core.make_i32(1)
    runtime.metrics_words = core.make_i32(host_runtime.window_metrics_word_count())
    runtime.diff_index = core.make_i32(scene.diff_index_required(16))
    runtime.diff_entries = core.make_i32(scene.diff_entries_required(32))
    runtime.diff_counts = core.make_i32(scene.diff_count_len())
    runtime.layout_entries = core.make_i32(1024)
    runtime.layout_index = core.make_i32(128)
    runtime.dirty_roots = core.make_i32(64)
    runtime.intrinsic_words = core.make_i32(1)
    runtime.run_words = core.make_i32(1024)
    runtime.glyph_words = core.make_i32(16384)
    runtime.glyph_entries = core.make_i32(4096)
    runtime.glyph_pixels = core.make_u8(262144)
    runtime.text_scratch = core.make_u8(2048)
    runtime.shape_scratch = core.make_i32(4096)
    runtime.raster_scratch = core.make_u8(32768)
    runtime.glyph_metrics = core.make_i32(8)
    runtime.text_required = core.make_i32(1)
    runtime.display_words = core.make_i32(16384)
    runtime.display_spans = core.make_i32(512)
    runtime.tile_words = core.make_i32(4096)
    runtime.hashes = core.make_i32(24)
    runtime.runtime_metrics = core.make_i32(8)
    runtime.allocation_before = core.make_i32(4)
    runtime.allocation_after = core.make_i32(4)
    runtime.gpu_device = core.make_i32(32)
    runtime.gpu_command_scratch = core.make_i32(3 + gpu.mixed_command_limit() * 11 + gpu.mixed_resource_word_limit())
    runtime.gpu_resource_packet = core.make_i32(gpu.mixed_resource_word_limit())
    runtime.gpu_backend = core.make_i32(1)
    runtime.gpu_probe_metrics = core.make_i32(12)
    runtime.motion_words = core.make_i32(motion.track_stride() * 4)
    runtime.motion_override_words = core.make_i32(scene.motion_override_stride() * 5)
    runtime.view_token_words = core.make_i32(morph.precision_token_word_count())
    runtime.view_layout_words = core.make_i32(scene.layout_constraints_word_count())
    runtime.render_scratch = core.make_u8(8388608)
    runtime.render_clips = core.make_i32(512)
    runtime.shadow_cache_words = core.make_i32(40)
    runtime.shadow_cache_pixels = core.make_u8(1048576)
    runtime.display_storage = core.make_u8(262144)
    runtime.resource_storage = core.make_u8(524288)
    runtime.damage_storage = core.make_u8(8192)
    runtime.metrics_storage = core.make_u8(48)
    runtime.packet_storage = core.make_u8(524288)
    runtime.accessibility_storage = core.make_u8(8192)
    runtime.lease_words = core.make_i32(6)
    runtime.inspector_words = core.make_i32(inspector.snapshot_words() * 2)
    runtime.inspector_snapshot = inspector.snapshot_init(runtime.inspector_words)
    runtime.inspector_timeline_words = core.make_i32(inspector.timeline_sample_words() * 16)
    runtime.inspector_timeline = inspector.timeline_init(runtime.inspector_timeline_words)
    runtime.inspector_text = core.make_u8(512)
    let init_status: Int = initialize_studio_application(runtime, width_26_6, height_26_6)
    if init_status != scene.error_ok():
        return init_status
    let initial_frame: Int = build_studio_frame(runtime)
    if initial_frame != scene.error_ok():
        let shutdown_frame_failure: Int = shutdown_studio_application(runtime)
        return initial_frame
    if max_event_batches == 0:
        return shutdown_studio_application(runtime)
    let metrics_status: Int = host_runtime.metrics(runtime.handle, host_runtime.metrics_window(), runtime.metrics_words)
    if metrics_status != scene.error_ok():
        let shutdown_metrics_failure: Int = shutdown_studio_application(runtime)
        return metrics_status
    let execution_model: Int = host_runtime.window_metrics_execution_model(runtime.metrics_words)
    if execution_model == host_runtime.execution_model_cooperative():
        studio_runtime = runtime
        return scene.error_ok()
    if execution_model != host_runtime.execution_model_blocking():
        let shutdown_model_failure: Int = shutdown_studio_application(runtime)
        return scene.error_unsupported()
    var batches: Int = 0
    var result: Int = 0
    while result == 0 && (max_event_batches < 0 || batches < max_event_batches):
        result = step_studio_application(runtime, -1)
        batches = batches + 1
    let shutdown_status: Int = shutdown_studio_application(runtime)
    if result < 0:
        return -result
    if shutdown_status != scene.error_ok():
        return shutdown_status
    return scene.error_ok()`
		mainReducerTrace = `    let palette_result: scene.UpdateResult = update(state, Action.toggle_palette)
    var event_words: []i32 = core.make_i32(40)
    var event_text: []u8 = core.make_u8(64)
    var event_route: []i32 = core.make_i32(24)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, event_route, event_state)
    let event_reset: Int = scene.event_runtime_reset(events)
    var scheduler: surface_loop.FrameScheduler = surface_loop.scheduler_init()
    let initial_frame: Int = surface_loop.scheduler_begin_frame(scheduler)
    let initial_count: Int = view(state, window)
    let initial_commit: Int = surface_loop.scheduler_commit_frame(scheduler, true, true)
    let focus_status: Int = scene.event_request_focus(events, window.scene, scene.resolved_scene(window.scene), scene.key(7, 1))
    var host_events: []i32 = core.make_i32(64)
    let packet_begin: Int = host_packet.event_packet_begin(host_events, 3, 26, 1)
    let packet_start: Int = host_packet.event_packet_set_record(host_events, 0, scene.event_kind_composition_start(), 1, 0, 0, 0, 0, 1, 0, 0, 0, 1)
    let packet_update: Int = host_packet.event_packet_set_record(host_events, 1, scene.event_kind_composition_update(), 1, 0, 0, 0, 0, 2, 0, 0, 26, 2)
    let packet_commit: Int = host_packet.event_packet_set_record(host_events, 2, scene.event_kind_composition_commit(), 1, 0, 0, 0, 0, 3, 0, 26, 0, 3)
    var encoded_index: Int = 0
    for encoded_byte in "Привіт, Surface 👋":
        let encoded_status: Int = host_packet.event_packet_set_text_byte(host_events, encoded_index, encoded_byte)
        encoded_index = encoded_index + 1
    let composition_result: scene.UpdateResult = dispatch_host_packet(state, window, events, host_events)
    let rebuild_scope: Int = scene.event_take_deferred_rebuild_scope(events)
    let frame_request: Int = surface_loop.scheduler_request_frame(scheduler, surface_loop.dirty_scene())
    let driver_ready: Bool = event_reset == scene.error_ok() && initial_frame == surface_loop.status_frame() && initial_count == 12 && initial_commit == surface_loop.status_ok() && focus_status == scene.error_ok() && packet_begin == scene.error_ok() && packet_start == scene.error_ok() && packet_update == scene.error_ok() && packet_commit == scene.error_ok() && composition_result.revision_lo == 4 && composition_result.diagnostic == 0 && rebuild_scope == 1 && frame_request == surface_loop.status_ok() && surface_loop.scheduler_should_build(scheduler)
    let undo_result: scene.UpdateResult = update(state, Action.undo)
    let result: scene.UpdateResult = update(state, Action.redo)`
		stateGuard = "driver_ready && state.palette_open && state.workspace_width == 220 * 64 && text.model_len(state.editor) == 26"
		sceneGuard = "scene.text_equals(window.scene, scene.node_text(window.scene, scene.find_key(window.scene, scene.key(7, 1))), \"Привіт, Surface 👋\")"
		mainViewTrace = `    let expanded_count: Int = view(state, window)
    let metrics_status: Int = scene.window_set_metrics(window, 320 * 64, 640 * 64, 80, 2 * 65536)
    let node_count: Int = view(state, window)
    let compact_resolved: scene.ResolvedScene = scene.resolved_scene(window.scene)
    var compact_layout_entries: []i32 = core.make_i32(256)
    var compact_layout_index: []i32 = core.make_i32(32)
    var compact_dirty: []i32 = core.make_i32(16)
    var compact_cache: scene.LayoutCache = scene.layout_cache_init(compact_layout_entries, compact_layout_index, compact_dirty)
    var compact_intrinsic_words: []i32 = core.make_i32(1)
    let compact_intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(compact_intrinsic_words, 0)
    let compact_bind: Int = scene.layout_cache_bind(compact_cache, window.scene, compact_resolved)
    let compact_compute: Int = scene.layout_cache_compute(compact_cache, window.scene, compact_resolved, scene.window_width_26_6(window), scene.window_height_26_6(window), compact_intrinsic)
    let compact_root: scene.LayoutBox = scene.layout_box_at(compact_cache, scene.layout_cache_find_index(compact_cache, scene.key(1, 1)))
    let compact_tree: scene.LayoutBox = scene.layout_box_at(compact_cache, scene.layout_cache_find_index(compact_cache, scene.key(5, 1)))
    let compact_editor: scene.LayoutBox = scene.layout_box_at(compact_cache, scene.layout_cache_find_index(compact_cache, scene.key(7, 1)))
    let compact_status: scene.LayoutBox = scene.layout_box_at(compact_cache, scene.layout_cache_find_index(compact_cache, scene.key(9, 1)))
    let compact_style: scene.TextStyleProps = scene.text_style_at(window.scene, scene.node_text_style(window.scene, scene.find_key(window.scene, scene.key(7, 1))))
    var font_handle_words: []i32 = core.make_i32(1)
    let font_registration: surface.FontRegistration = surface.register_font_pack(text.font_pack_common(), font_handle_words)
    let emoji_font_registration: surface.FontRegistration = surface.register_font_pack(text.font_pack_emoji(), font_handle_words)
    var fallback_handles: []i32 = core.make_i32(2)
    fallback_handles[0] = font_registration.font.value
    fallback_handles[1] = emoji_font_registration.font.value
    let fallback: text.FontFallbackChain = text.font_fallback_chain(fallback_handles, 2, text.font_pack_emoji())
    var run_words: []i32 = core.make_i32(320)
    var glyph_words: []i32 = core.make_i32(4096)
    var glyph_entries: []i32 = core.make_i32(1536)
    var glyph_pixels: []u8 = core.make_u8(262144)
    var text_builder: text_frame.TextFrameBuilder = text_frame.init(run_words, glyph_words, glyph_entries, glyph_pixels)
    var text_scratch: []u8 = core.make_u8(512)
    var shape_scratch: []i32 = core.make_i32(1024)
    var raster_scratch: []u8 = core.make_u8(16384)
    var glyph_metrics: []i32 = core.make_i32(8)
    var text_required: []i32 = core.make_i32(1)
    let text_frame_status: Int = text_frame.build(text_builder, window.scene, compact_resolved, fallback, text_scratch, shape_scratch, raster_scratch, glyph_metrics, text_required)
    var display_words: []i32 = core.make_i32(16384)
    var display_spans: []i32 = core.make_i32(512)
    var display: scene.DisplayList = scene.display_list_init(display_words, display_spans)
    let glyph_runs: scene.GlyphRunTable = text_frame.glyph_runs(text_builder)
    let display_status: Int = scene.display_list_build(display, window.scene, compact_resolved, compact_cache, glyph_runs)
    var rendered_pixels: []u8 = core.make_u8(320 * 640 * 4)
    var render_scratch: []u8 = core.make_u8(1048576)
    var render_clips: []i32 = core.make_i32(256)
    var cpu_target: cpu.CpuSurface = cpu.init(rendered_pixels, render_scratch, render_clips, 320, 640, 320 * 4)
    let frame_resources: cpu.FrameResources = text_frame.frame_resources(text_builder)
    let render_status: Int = cpu.render_with_glyphs(cpu_target, display, frame_resources)
    var painted_alpha: Bool = false
    var alpha_index: Int = 3
    while alpha_index < rendered_pixels.len:
        if rendered_pixels[alpha_index] > 0:
            painted_alpha = true
        alpha_index = alpha_index + 4
    var tile_words: []i32 = core.make_i32(256)
    var damage_plan: frame.FramePlan = frame.init(tile_words)
    let damage_begin: Int = frame.begin(damage_plan, scene.display_list_generation(display), 320, 640, 64)
    let damage_mark: Int = frame.mark_rect(damage_plan, 0, 0, 320 * 64, 640 * 64, 320, 640, 64)
    let damage_commit: Int = frame.commit(damage_plan, scene.display_list_generation(display), 320, 640, 64)
    let font_release: Int = surface.release_font(font_registration.font)
    let emoji_font_release: Int = surface.release_font(emoji_font_registration.font)
    if font_registration.status != surface.text_status_ok():
        return 21
    if text_frame_status != scene.error_ok():
        return 22 + text_frame_status
    if display_status != scene.error_ok():
        return 32 + display_status
    if render_status != scene.error_ok():
        var failed_command: Int = 0
        while failed_command < scene.display_list_command_count(display):
            if cpu.command_preflight_status(display, failed_command, frame_resources) != scene.error_ok():
                return 100 + failed_command
            failed_command = failed_command + 1
        return 42 + render_status
    if !painted_alpha:
        return 52
    if damage_begin != scene.error_ok() || damage_mark != scene.error_ok() || damage_commit != scene.error_ok() || frame.tile_count(damage_plan) != 50:
        return 53
    if font_release != surface.text_status_ok():
        return 54`
		viewGuard = "expanded_count == 12 && metrics_status == scene.error_ok() && compact_bind == scene.error_ok() && compact_compute == scene.error_ok() && compact_root.width == 320 * 64 && compact_root.height == 640 * 64 && compact_tree.x == 48 * 64 && compact_tree.width == 272 * 64 && compact_editor.x == 48 * 64 && compact_editor.y == 216 * 64 && compact_editor.width == 272 * 64 && compact_editor.height == 256 * 64 && compact_status.y == 592 * 64 && compact_status.width == 320 * 64 && compact_status.height == 48 * 64 && compact_style.size_26_6 == 28 * 64 && compact_style.line_height_26_6 == 40 * 64 && font_registration.status == surface.text_status_ok() && emoji_font_registration.status == surface.text_status_ok() && text_frame_status == scene.error_ok() && display_status == scene.error_ok() && render_status == scene.error_ok() && painted_alpha && damage_begin == scene.error_ok() && damage_mark == scene.error_ok() && damage_commit == scene.error_ok() && frame.tile_count(damage_plan) == 50 && font_release == surface.text_status_ok() && emoji_font_release == surface.text_status_ok()"
		mainReducerTrace = `    let app_status: Int = run_studio_application(-1)
    if app_status != scene.error_ok():
        return app_status
    let result: scene.UpdateResult = scene.update_unchanged()`
		mainViewTrace = "    let node_count: Int = 12"
		expectedRevision = 0
		stateGuard = "true"
		sceneGuard = "true"
		viewGuard = "app_status == scene.error_ok()"
	}
	return fmt.Sprintf(`// Surface 2 %s template: static reducer and canonical Morph scene.
module main

import lib.core.scene as scene
import lib.core.morph as morph
%s

%s

func draft_positioned_layout(arena: inout scene.SceneArena, values: inout []i32, mode: Int, x: Int, y: Int, width: Int, height: Int, z_index: Int, overflow_x: Int, overflow_y: Int) -> scene.LayoutRef
uses mem:
    let constraints: scene.LayoutConstraints = scene.layout_constraints(values, mode, x, y, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), overflow_x, overflow_y, 0, 0, z_index, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)
    return scene.draft_layout_constraints(arena, constraints)

func draft_positioned_layout_inset(arena: inout scene.SceneArena, values: inout []i32, mode: Int, x: Int, y: Int, width: Int, height: Int, z_index: Int, overflow_x: Int, overflow_y: Int, padding_x: Int, padding_y: Int) -> scene.LayoutRef
uses mem:
    let constraints: scene.LayoutConstraints = scene.layout_constraints(values, mode, x, y, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height, 0, 0, 0, 0, 0, 0, padding_x, padding_y, padding_x, padding_y, 0, 0, 0, 0, 0, 1, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), overflow_x, overflow_y, 0, 0, z_index, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)
    return scene.draft_layout_constraints(arena, constraints)

func view_with_inspector(state: borrow State, inspector_open: Bool, focused: scene.Key, window: inout scene.WindowRuntime%s, inspector_content: borrow []u8, tokens: borrow morph.TokenTable, layout_words: inout []i32) -> Int
uses alloc, mem:
    if scene.window_begin_scene(window) != scene.error_ok():
        return 0
    if layout_words.len < scene.layout_constraints_word_count():
        let abort_capacity: Int = scene.window_rollback_scene(window)
        return 0
    let text_scale_16_16: Int = scene.window_text_scale_16_16(window)
    let scaled_line_height: Int = 20 * 64 * text_scale_16_16 / 65536
    var scaled_control_height: Int = scaled_line_height + 8 * 64
%s
    let viewport_width: Int = scene.window_width_26_6(window)
    let viewport_height: Int = scene.window_height_26_6(window)
    let profile: scene.ResponsiveProfile = scene.window_responsive_profile(window)
    let title: scene.TextRef = scene.window_draft_text(window, %q)
    let child_text: scene.TextRef = scene.window_draft_text(window, %q)
    let root_layout: scene.LayoutRef = draft_positioned_layout(window.scene, layout_words, scene.layout_mode_overlay(), 0, 0, viewport_width, viewport_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip())
    let root_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(1, 1), parent: scene.ref_none(), content: title, layout: root_layout, kind: morph.recipe_kind_shell(), action: 0, state: morph.state_default_id(), width: viewport_width, height: viewport_height, flags: 0)
    let root: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, root_spec)
    var child_width: Int = 320 * 64
    var child_height: Int = 40 * 64
    if viewport_width < child_width + 8 * 64:
        child_width = viewport_width - 8 * 64
    if scaled_control_height > child_height:
        child_height = scaled_control_height
    let child_layout: scene.LayoutRef = draft_positioned_layout(window.scene, layout_words, scene.layout_mode_overlay(), 4 * 64, 4 * 64, child_width, child_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip())
    let child_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(2, 1), parent: root, content: child_text, layout: child_layout, kind: morph.%s(), action: %d, state: morph.state_default_id(), width: child_width, height: child_height, flags: 0)
    let child: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, child_spec)
%s
    if scene.node_ref_is_none(root) || scene.node_ref_is_none(child) || scene.window_commit_scene(window) != scene.error_ok():
        return 0
    return scene.window_node_count(window)

func view(state: borrow State, window: inout scene.WindowRuntime) -> Int
uses alloc, mem:
    let empty_inspector: []u8 = core.make_u8(0)
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
%s    return view_with_inspector(state, false, scene.key_none(), window%s, empty_inspector.borrow(), tokens, layout_words)

func main() -> Int
uses alloc, capability, mem, surface:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(512)
    var window: scene.WindowRuntime = scene.window_init(words, bytes, 1)
    var state: State = init()
%s
%s
    if result.revision_lo == %d && %s && node_count == %d && %s && %s:
        return 0
    return 1
`, spec.Kind, extraImport, stateModel, viewCatalogParam, viewContextSetup, title, childLabel, childKind, childAction, extraNodes, viewCatalogSetup, viewCatalogArg, mainReducerTrace, mainViewTrace, expectedRevision, stateGuard, expectedNodes, sceneGuard, viewGuard)
}

func surfaceAppStudioNodesV2() string {
	return `    var toolbar_height: Int = 48 * 64
    var status_height: Int = 32 * 64
    var tabs_height: Int = 40 * 64
    var command_height: Int = 32 * 64
    if scaled_control_height > toolbar_height:
        toolbar_height = scaled_control_height
    if scaled_control_height > status_height:
        status_height = scaled_control_height
    if scaled_control_height > tabs_height:
        tabs_height = scaled_control_height
    if scaled_control_height > command_height:
        command_height = scaled_control_height
    var rail_width: Int = 56 * 64
    var tree_x: Int = rail_width
    var tree_y: Int = toolbar_height
    var tree_width: Int = state.workspace_width
    var tree_height: Int = viewport_height - toolbar_height - status_height
    var content_x: Int = tree_x + tree_width
    var content_width: Int = viewport_width - content_x
    var tabs_y: Int = toolbar_height
    var diagnostics_height: Int = 120 * 64
    if profile.short_height:
        diagnostics_height = 80 * 64
    var editor_y: Int = tabs_y + tabs_height
    var editor_height: Int = viewport_height - status_height - editor_y - diagnostics_height
    var command_width: Int = 240 * 64
    var command_margin: Int = 32 * 64
    if profile.kind == scene.layout_profile_medium():
        tree_width = 180 * 64
        content_x = tree_x + tree_width
        content_width = viewport_width - content_x
    if profile.kind == scene.layout_profile_compact():
        rail_width = 48 * 64
        tree_x = rail_width
        tree_width = viewport_width - rail_width
        tree_height = 120 * 64
        content_x = rail_width
        content_width = viewport_width - content_x
        tabs_y = toolbar_height + tree_height
        editor_y = tabs_y + tabs_height
        editor_height = viewport_height - status_height - editor_y - diagnostics_height
        command_width = 72 * 64
        command_margin = 8 * 64
    let diagnostics_y: Int = editor_y + editor_height
    let status_y: Int = viewport_height - status_height
    let rail_height: Int = status_y - toolbar_height
    let toolbar_x: Int = 0
    let toolbar_width: Int = viewport_width
    let command_x: Int = toolbar_width - command_width - command_margin
    let command_y: Int = (toolbar_height - command_height) / 2
    let toast_width: Int = 216 * 64
    let toast_x: Int = viewport_width - toast_width - 32 * 64
    let toast_y: Int = status_y - 72 * 64
    var toolbar_text: scene.TextRef = scene.window_draft_text(window, "TETRA  /  STUDIO")
    if state.locale == 1:
        toolbar_text = scene.window_draft_text(window, "TETRA  /  СТУДІЯ")
    else if state.locale == 2:
        toolbar_text = draft_studio_catalog_text(window.scene, catalogs.ar_catalog, i18n.catalog_key_app_title())
    if profile.kind == scene.layout_profile_compact():
        toolbar_text = scene.window_draft_text(window, "TETRA")
        if state.locale == 2:
            toolbar_text = draft_studio_catalog_text(window.scene, catalogs.ar_catalog, i18n.catalog_key_app_title())
    let toolbar_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_overlay(), toolbar_x, 0, toolbar_width, toolbar_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 16 * 64, 14 * 64)
    let toolbar_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(3, 1), parent: root, content: toolbar_text, layout: toolbar_layout, kind: morph.recipe_kind_toolbar(), action: 0, state: morph.state_default_id(), width: toolbar_width, height: toolbar_height, flags: 0)
    let toolbar: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, toolbar_spec)
    var rail_text: scene.TextRef = scene.window_draft_text(window, "FS\n\nPR\n\nST")
    if state.workspace_view == 1:
        rail_text = scene.window_draft_text(window, "ED\n\n[DB]\n\nST")
    else if state.workspace_view == 2:
        rail_text = scene.window_draft_text(window, "ED\n\nDB\n\n[ST]")
    let rail_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_column(), 0, toolbar_height, rail_width, rail_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 18 * 64, 14 * 64)
    let rail_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(4, 1), parent: root, content: rail_text, layout: rail_layout, kind: morph.recipe_kind_rail(), action: 0, state: morph.state_selected_id(), width: rail_width, height: rail_height, flags: 0)
    let rail: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, rail_spec)
    let tree_text: scene.TextRef = scene.window_draft_text(window, "PROJECT\n\nv tetra-surface\n  > main.tetra\n    design\n    tests")
    let tree_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_scroll(), tree_x, tree_y, tree_width, tree_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_scroll(), 16 * 64, 14 * 64)
    var tree_state: Int = morph.state_default_id()
    if focused.hi == 5 && focused.lo == 1:
        tree_state = morph.state_focus_id()
    let tree_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(5, 1), parent: root, content: tree_text, layout: tree_layout, kind: morph.recipe_kind_tree(), action: 4, state: tree_state, width: tree_width, height: tree_height, flags: 0)
    let tree: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, tree_spec)
    var tabs_text: scene.TextRef = scene.window_draft_text(window, "main.tetra")
    if state.workspace_view == 1:
        tabs_text = scene.window_draft_text(window, "Dashboard     Ctrl+1 Editor     Ctrl+3 Settings")
    else if state.workspace_view == 2:
        tabs_text = scene.window_draft_text(window, "Settings     Ctrl+1 Editor     Ctrl+2 Dashboard")
    let tabs_width: Int = 152 * 64
    let tabs_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_row(), content_x, tabs_y, tabs_width, tabs_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 14 * 64, 10 * 64)
    let tabs_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(6, 1), parent: root, content: tabs_text, layout: tabs_layout, kind: morph.recipe_kind_tabs(), action: 0, state: morph.state_selected_id(), width: tabs_width, height: tabs_height, flags: 0)
    let tabs: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, tabs_spec)
    var editor_text: scene.TextRef = scene.text_none()
    if text.model_len(state.editor) > 0:
        editor_text = scene.draft_text_bytes(window.scene, state.editor.bytes.prefix(text.model_len(state.editor)).borrow())
    var editor_kind: Int = morph.recipe_kind_textbox()
    if state.workspace_view == 1:
        editor_kind = morph.recipe_kind_table()
        editor_text = scene.window_draft_text(window, "DASHBOARD\n\nBuild                    Passing\nTests                    428\nCoverage                 94%\nLast deploy              2 min ago")
    else if state.workspace_view == 2:
        editor_kind = morph.recipe_kind_panel()
        editor_text = scene.window_draft_text(window, "SETTINGS\n\nCtrl+Shift+Y    Cycle theme\nCtrl+Shift+G    Cycle density\nCtrl+Shift+L    Cycle locale\nCtrl+Shift+T    Text 100% / 200%")
    let editor_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_overlay(), content_x, editor_y, content_width, editor_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 16 * 64, 14 * 64)
    var editor_flags: Int = 0
    if core.surface_inspector_enabled() && inspector_open:
        editor_flags = morph.recipe_flag_inspector_metadata()
    var editor_state: Int = morph.state_default_id()
    if focused.hi == 7 && focused.lo == 1:
        editor_state = morph.state_focus_id()
    let editor_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(7, 1), parent: root, content: editor_text, layout: editor_layout, kind: editor_kind, action: 2, state: editor_state, width: content_width, height: editor_height, flags: editor_flags)
    let editor: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, editor_spec)
    if core.surface_inspector_enabled():
        if inspector_open:
            let editor_source_status: Int = draft_studio_inspector_source(window)
    var diagnostics_text: scene.TextRef = scene.window_draft_text(window, "PROBLEMS  0     OUTPUT     TERMINAL\n\nNo problems detected")
    if state.diagnostic_offset == 1:
        diagnostics_text = scene.window_draft_text(window, "DIAGNOSTICS 5-8 / 16     Ctrl+PageDown\n\n05 assets ready\n06 a11y ready\n07 i18n ready\n08 motion ready")
    else if state.diagnostic_offset == 2:
        diagnostics_text = scene.window_draft_text(window, "DIAGNOSTICS 9-12 / 16     Ctrl+PageDown\n\n09 Vulkan idle\n10 WebGPU idle\n11 cache bounded\n12 damage exact")
    else if state.diagnostic_offset == 3:
        diagnostics_text = scene.window_draft_text(window, "DIAGNOSTICS 13-16 / 16     Ctrl+PageUp\n\n13 persistence ready\n14 clipboard ready\n15 Inspector stripped\n16 no problems")
    if state.locale == 1 && state.diagnostic_offset == 0:
        diagnostics_text = scene.window_draft_text(window, "ПРОБЛЕМИ  0     ВИВІД     ТЕРМІНАЛ\n\nПроблем не виявлено")
    else if state.locale == 2 && state.diagnostic_offset == 0:
        diagnostics_text = scene.window_draft_text(window, "المشكلات  0     الإخراج     الطرفية")
    let diagnostics_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_scroll(), content_x, diagnostics_y, content_width, diagnostics_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_scroll(), 16 * 64, 12 * 64)
    let diagnostics_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(8, 1), parent: root, content: diagnostics_text, layout: diagnostics_layout, kind: morph.recipe_kind_list(), action: 0, state: morph.state_default_id(), width: content_width, height: diagnostics_height, flags: 0)
    let diagnostics: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, diagnostics_spec)
    var status_text: scene.TextRef = draft_studio_catalog_text(window.scene, catalogs.en_catalog, i18n.catalog_key_status_ready())
    if state.locale == 1:
        status_text = draft_studio_catalog_text(window.scene, catalogs.uk_catalog, i18n.catalog_key_status_ready())
    else if state.locale == 2:
        status_text = draft_studio_catalog_text(window.scene, catalogs.ar_catalog, i18n.catalog_key_status_ready())
    let status_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_row(), 0, status_y, viewport_width, status_height, 0, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 12 * 64, 6 * 64)
    let status_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(9, 1), parent: root, content: status_text, layout: status_layout, kind: morph.recipe_kind_status(), action: 0, state: morph.state_default_id(), width: viewport_width, height: status_height, flags: 0)
    let status: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, status_spec)
    var command_text: scene.TextRef = scene.window_draft_text(window, "Command palette        Ctrl+P")
    if profile.kind == scene.layout_profile_compact():
        command_text = scene.window_draft_text(window, "Ctrl+P")
    let command_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_overlay(), command_x, command_y, command_width, command_height, 30, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 12 * 64, 6 * 64)
    var command_state: Int = morph.state_default_id()
    if state.palette_open:
        command_state = morph.state_selected_id()
    if focused.hi == 10 && focused.lo == 1:
        command_state = morph.state_focus_id()
    let command_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(10, 1), parent: toolbar, content: command_text, layout: command_layout, kind: morph.recipe_kind_button(), action: 1, state: command_state, width: command_width, height: command_height, flags: 0)
    let command: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, command_spec)
    var palette_panel: scene.NodeRef = scene.ref_none()
    if state.palette_open:
        var palette_width: Int = 480 * 64
        if viewport_width < palette_width + 32 * 64:
            palette_width = viewport_width - 32 * 64
        let palette_x: Int = (viewport_width - palette_width) / 2
        let palette_y: Int = toolbar_height + 16 * 64
        var palette_height: Int = 232 * 64
        if palette_y + palette_height + 16 * 64 > status_y:
            palette_height = status_y - palette_y - 16 * 64
        let palette_text: scene.TextRef = scene.window_draft_text(window, "COMMAND PALETTE\n\n> Search commands\n\nBuild project\nGo to file\nToggle terminal")
        let palette_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_column(), palette_x, palette_y, palette_width, palette_height, 45, scene.layout_overflow_clip(), scene.layout_overflow_scroll(), 16 * 64, 12 * 64)
        let palette_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(14, 1), parent: root, content: palette_text, layout: palette_layout, kind: morph.recipe_kind_menu(), action: 0, state: morph.state_default_id(), width: palette_width, height: palette_height, flags: 0)
        palette_panel = morph.recipe_draft(window.scene, tokens, context, palette_spec)
    let toast_text: scene.TextRef = scene.window_draft_text(window, "OK  Build succeeded")
    let toast_layout: scene.LayoutRef = draft_positioned_layout_inset(window.scene, layout_words, scene.layout_mode_row(), toast_x, toast_y, toast_width, 48 * 64, 40, scene.layout_overflow_clip(), scene.layout_overflow_clip(), 16 * 64, 12 * 64)
    let toast_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(11, 1), parent: root, content: toast_text, layout: toast_layout, kind: morph.recipe_kind_toast(), action: 0, state: morph.state_default_id(), width: toast_width, height: 48 * 64, flags: 0)
    let toast: scene.NodeRef = morph.recipe_draft(window.scene, tokens, context, toast_spec)
    var inspector_button: scene.NodeRef = scene.ref_none()
    var inspector_panel: scene.NodeRef = scene.ref_none()
    if core.surface_inspector_enabled():
        let view_inspector_controller: StudioInspectorController = StudioInspectorController(open: inspector_open, key_hi: 0, key_lo: 0)
        let inspector_nodes: StudioInspectorNodes = draft_studio_inspector_nodes(view_inspector_controller, window, layout_words, tokens, context, root, toolbar, command_x, command_y, command_height, status_y, toolbar_height, viewport_width, inspector_content)
        inspector_button = inspector_nodes.button
        inspector_panel = inspector_nodes.panel
    if scene.node_ref_is_none(toolbar) || scene.node_ref_is_none(rail) || scene.node_ref_is_none(tree) || scene.node_ref_is_none(tabs) || scene.node_ref_is_none(editor) || scene.node_ref_is_none(diagnostics) || scene.node_ref_is_none(status) || scene.node_ref_is_none(command) || state.palette_open && scene.node_ref_is_none(palette_panel) || scene.node_ref_is_none(toast) || core.surface_inspector_enabled() && scene.node_ref_is_none(inspector_button) || core.surface_inspector_enabled() && inspector_open && scene.node_ref_is_none(inspector_panel):
        return 0`
}

func surfaceAppTemplateMetadataV2(name string, spec surfaceAppTemplateSpec, target string) string {
	imports := `"lib.core.scene", "lib.core.morph"`
	if spec.Kind != "studio" {
		imports += `, "lib.core.surface_runtime"`
	}
	if spec.Kind == "studio" {
		imports += `, "lib.core.surface", "lib.core.text", "lib.core.surface_text_frame", "lib.core.surface_host_v2", "lib.core.surface_loop", "lib.core.surface_motion", "lib.core.surface_host_runtime_v2", "lib.core.surface_frame", "lib.core.surface_renderer", "lib.core.surface_gpu", "lib.core.surface_presenter_vulkan_v2", "lib.core.surface_inspector_v2"`
	}
	return fmt.Sprintf(`{
  "schema": "tetra.surface.project-template.v2",
  "model": %q,
  "template": %q,
  "app": %q,
  "release_scope": "surface-2-linux-web-headless",
  "entry": "src/main.tetra",
  "targets": [%q, "wasm32-web", "headless"],
  "imports": [%s],
  "application_model": "static-init-update-view",
  "canonical_scene_only": true,
  "legacy_compatibility": false
}
`, surfaceProjectTemplateModel, spec.Kind, name, target, imports)
}

func surfaceAppReadmeV2(name string, spec surfaceAppTemplateSpec) string {
	return fmt.Sprintf(`# %s

Surface 2 template: %s

This project uses static `+"`init/update/view`"+`, canonical `+"`ResolvedScene`"+`
and typed `+"`Morph 2`"+` recipes.%s

`+"```bash"+`
tetra check .
tetra build --target linux-x64 .
tetra run --target linux-x64 .
tetra build --target wasm32-web .
`+"```"+`
`, name, spec.Kind, surfaceAppReadmeRuntimeNoteV2(spec))
}

func surfaceAppReadmeRuntimeNoteV2(spec surfaceAppTemplateSpec) string {
	if spec.Kind == "studio" {
		return ""
	}
	return `

The view tree is declared with the Morph builder (` + "`morph.ui_*`" + `) and the
window, event loop and wasm32-web entry points come from
` + "`lib.core.surface_runtime`" + `. ` + "`tetra run`" + ` opens a native window
when a display is available and otherwise executes the headless self-check
in ` + "`self_check`" + `, which builds one frame, presses the primary action and
verifies the reducer. See ` + "`docs/user/surface/surface_app_runtime.md`" + `.`
}

func surfaceAppTemplateTestSource() string {
	return `test "surface template math sanity":
    expect 40 + 2 == 42
`
}

func surfaceAppDesignRecipesSource(spec surfaceAppTemplateSpec) string {
	return fmt.Sprintf(`// Recipe catalog marker for the %s Surface template.
func template_recipe_count() -> Int:
    return 4
`, spec.Kind)
}

func surfaceAppDesignTokensSource() string {
	return `// Token catalog marker consumed by Surface template smoke evidence.
func template_token_count() -> Int:
    return 3
`
}

// ---- surface_dev.go ----

type surfaceDevReport struct {
	Schema                 string                            `json:"schema"`
	Model                  string                            `json:"model"`
	ReleaseScope           string                            `json:"release_scope"`
	Command                string                            `json:"command"`
	Source                 string                            `json:"source"`
	Target                 string                            `json:"target"`
	Mode                   string                            `json:"mode"`
	ReloadSemantics        string                            `json:"reload_semantics"`
	ProcessRestartRequired bool                              `json:"process_restart_required"`
	HotReloadClaim         bool                              `json:"hot_reload_claim"`
	Watch                  bool                              `json:"watch"`
	SupportedTargets       []string                          `json:"supported_targets"`
	Steps                  []surfaceDevStep                  `json:"steps"`
	SourceDiagnostics      []surfaceDevDiagnostic            `json:"source_diagnostics"`
	MorphToPixels          *surface.MorphToPixelsChainReport `json:"morph_to_pixels,omitempty"`
	NegativeGuards         surfaceDevGuards                  `json:"negative_guards"`
	Pass                   bool                              `json:"pass"`
}

type surfaceDevStep struct {
	Name            string           `json:"name"`
	Kind            string           `json:"kind"`
	ChangedPath     string           `json:"changed_path"`
	OutputPath      string           `json:"output_path"`
	DurationMS      int64            `json:"duration_ms"`
	CompiledModules []string         `json:"compiled_modules"`
	CacheHits       []string         `json:"cache_hits"`
	PhaseDurations  map[string]int64 `json:"phase_durations_ms,omitempty"`
	StateSlots      int              `json:"state_slots,omitempty"`
	StateSchema     string           `json:"state_schema_sha256,omitempty"`
	Pass            bool             `json:"pass"`
	Error           string           `json:"error,omitempty"`
}

type surfaceDevDiagnostic struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Pass     bool   `json:"pass"`
}

type surfaceDevGuards struct {
	NoHotReloadClaim                   bool `json:"no_hot_reload_claim"`
	FullRestartDocumentedAsFastRebuild bool `json:"full_restart_documented_as_fast_rebuild"`
	NoElectronDevServer                bool `json:"no_electron_dev_server"`
	NoReactFastRefresh                 bool `json:"no_react_fast_refresh"`
	NoDOMHotReload                     bool `json:"no_dom_hot_reload"`
}

type surfaceDevChange struct {
	kind string
	path string
}

func runSurface(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		printSurfaceUsage(stderr)
		return 2
	}
	if isHelpArgs(args) {
		printSurfaceUsage(stdout)
		return 0
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "run":
		return runSurfaceRun(args[1:], stdout, stderr)
	case "dev":
		return runSurfaceDev(args[1:], stdout, stderr)
	case "inspect":
		return runSurfaceInspectCommand(args[1:], stdout, stderr)
	case "migrate":
		return runSurfaceMigrate(args[1:], stdout, stderr)
	case "provenance":
		return runSurfaceProvenance(args[1:], stdout, stderr)
	case "golden":
		return surface2golden.Run(args[1:], stdout, stderr)
	case "measure":
		return surface2performance.Run(args[1:], stdout, stderr)
	case "compile-svg":
		return runSurfaceCompileSVG(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown surface command %q\n", args[0])
		printSurfaceUsage(stderr)
		return 2
	}
}

func printSurfaceUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: tetra surface <check|run|dev|inspect|migrate|provenance|golden|measure|compile-svg> [options]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  check  run Surface-related semantic checks")
	fmt.Fprintln(w, "  run    run a native Surface app through the Wayland host")
	fmt.Fprintln(w, "  dev    run the scoped Surface fast rebuild developer loop")
	fmt.Fprintln(w, "  inspect  build a Surface inspector snapshot from a runtime report")
	fmt.Fprintln(w, "  migrate  audit source for Surface v1 authoring that must be migrated")
	fmt.Fprintln(w, "  provenance  bind canonical source-to-frame SHA-256 evidence")
	fmt.Fprintln(w, "  golden  capture, approve, or compare immutable canonical visual bundles")
	fmt.Fprintln(w, "  measure  collect raw PID/executable-bound Linux performance samples")
	fmt.Fprintln(w, "  compile-svg  compile safe static SVG geometry to a PathBlob")
}

type surfaceMigrationDiagnostic struct {
	Path    string
	Line    int
	Column  int
	Code    string
	Message string
}

type surfaceMigrationPattern struct {
	Needle  string
	Code    string
	Message string
}

var surfaceMigrationPatterns = []surfaceMigrationPattern{
	{Needle: "import lib.core.block", Code: "surface.migrate.block_v1", Message: "replace Block v1 authoring with canonical scene and Morph 2 recipes"},
	{Needle: "LegacyBlock", Code: "surface.migrate.block_v1", Message: "replace LegacyBlock with scene.NodeRef"},
	{Needle: "morph.Capsule", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 Capsule with typed Morph 2 TokenTable"},
	{Needle: "morph.capsule_", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 Capsule helpers with typed Morph 2 tokens"},
	{Needle: "morph.expand_", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 expansion with morph.recipe_draft"},
	{Needle: "RecipeExpansion", Code: "surface.migrate.morph_v1", Message: "replace Morph v1 RecipeExpansion with morph.recipe_draft"},
	{Needle: "ComponentTree", Code: "surface.migrate.component_tree_v1", Message: "replace ComponentTree with ResolvedScene"},
	{Needle: "component_tree_", Code: "surface.migrate.component_tree_v1", Message: "replace ComponentTree helpers with ResolvedScene"},
	{Needle: "import lib.core.component", Code: "surface.migrate.component_tree_v1", Message: "replace ComponentTree with ResolvedScene"},
	{Needle: "import lib.core.draw", Code: "surface.migrate.manual_framebuffer", Message: "replace manual drawing with canonical scene paint records"},
	{Needle: "present_rgba", Code: "surface.migrate.manual_framebuffer", Message: "remove manual framebuffer presentation and commit a canonical scene"},
	{Needle: "present_bgra", Code: "surface.migrate.manual_framebuffer", Message: "remove manual framebuffer presentation and commit a canonical scene"},
	{Needle: "drawRect", Code: "surface.migrate.manual_framebuffer", Message: "replace manual drawing with canonical scene paint records"},
	{Needle: "surface.legacy", Code: "surface.migrate.surface_legacy", Message: "surface.legacy is unavailable to Surface 2 applications"},
	{Needle: "lib.core.widgets", Code: "surface.migrate.widgets_v1", Message: "replace compatibility widgets with Morph 2 recipes"},
	{Needle: "\"command-palette\"", Code: "surface.migrate.template_v1", Message: "replace old template name with minimal, dashboard, settings, or studio"},
	{Needle: "\"editor-shell\"", Code: "surface.migrate.template_v1", Message: "replace old template name with studio"},
	{Needle: "\"studio-shell\"", Code: "surface.migrate.template_v1", Message: "replace old template name with studio"},
	{Needle: "\"multi-window\"", Code: "surface.migrate.template_v1", Message: "replace old template name with studio"},
	{Needle: "\"web-canvas\"", Code: "surface.migrate.template_v1", Message: "replace old template name with minimal"},
}

func runSurfaceMigrate(args []string, stdout io.Writer, stderr io.Writer) int {
	fsFlags := flag.NewFlagSet("surface migrate", flag.ContinueOnError)
	fsFlags.SetOutput(stderr)
	check := fsFlags.Bool("check", false, "audit without modifying source")
	if err := fsFlags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !*check || fsFlags.NArg() > 1 {
		fmt.Fprintln(stderr, "usage: tetra surface migrate --check [PATH]")
		return 2
	}
	root := "."
	if fsFlags.NArg() == 1 {
		root = fsFlags.Arg(0)
	}
	diagnostics, err := scanSurfaceMigration(root)
	if err != nil {
		fmt.Fprintf(stderr, "surface migration check: %v\n", err)
		return 1
	}
	if len(diagnostics) == 0 {
		fmt.Fprintln(stdout, "Surface 2 migration check: clean")
		return 0
	}
	for _, diagnostic := range diagnostics {
		fmt.Fprintf(stdout, "%s:%d:%d: %s: %s\n", diagnostic.Path, diagnostic.Line, diagnostic.Column, diagnostic.Code, diagnostic.Message)
	}
	fmt.Fprintf(stdout, "%d legacy Surface authoring issue(s) found\n", len(diagnostics))
	return 1
}

func scanSurfaceMigration(root string) ([]surfaceMigrationDiagnostic, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	base := root
	if !info.IsDir() {
		base = filepath.Dir(root)
	}
	var diagnostics []surfaceMigrationDiagnostic
	visit := func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		extension := strings.ToLower(filepath.Ext(path))
		if extension != ".tetra" && extension != ".t4" && extension != ".json" {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		relative, relErr := filepath.Rel(base, path)
		if relErr != nil {
			return relErr
		}
		diagnostics = append(diagnostics, surfaceMigrationDiagnosticsForSource(filepath.ToSlash(relative), string(raw))...)
		return nil
	}
	if info.IsDir() {
		err = filepath.WalkDir(root, visit)
	} else {
		entry, entryErr := os.ReadDir(base)
		if entryErr != nil {
			return nil, entryErr
		}
		for _, candidate := range entry {
			if candidate.Name() == filepath.Base(root) {
				err = visit(root, candidate, nil)
				break
			}
		}
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(diagnostics, func(i int, j int) bool {
		if diagnostics[i].Path != diagnostics[j].Path {
			return diagnostics[i].Path < diagnostics[j].Path
		}
		if diagnostics[i].Line != diagnostics[j].Line {
			return diagnostics[i].Line < diagnostics[j].Line
		}
		if diagnostics[i].Column != diagnostics[j].Column {
			return diagnostics[i].Column < diagnostics[j].Column
		}
		return diagnostics[i].Code < diagnostics[j].Code
	})
	return diagnostics, nil
}

func surfaceMigrationDiagnosticsForSource(path string, source string) []surfaceMigrationDiagnostic {
	lines := strings.Split(source, "\n")
	diagnostics := make([]surfaceMigrationDiagnostic, 0)
	for lineIndex, line := range lines {
		seenCodes := make(map[string]bool)
		for _, pattern := range surfaceMigrationPatterns {
			column := strings.Index(line, pattern.Needle)
			if column < 0 || seenCodes[pattern.Code] {
				continue
			}
			seenCodes[pattern.Code] = true
			diagnostics = append(diagnostics, surfaceMigrationDiagnostic{
				Path: path, Line: lineIndex + 1, Column: column + 1,
				Code: pattern.Code, Message: pattern.Message,
			})
		}
	}
	return diagnostics
}

type surfaceProvenanceReport struct {
	Schema             string `json:"schema"`
	SourceSHA256       string `json:"source_sha256"`
	BinarySHA256       string `json:"binary_sha256"`
	DependenciesSHA256 string `json:"dependency_manifest_sha256"`
	RuntimeTraceSHA256 string `json:"runtime_trace_sha256"`
	SceneSHA256        string `json:"scene_sha256"`
	DisplayListSHA256  string `json:"display_list_sha256"`
	FrameSHA256        string `json:"frame_sha256"`
	WindowID           int32  `json:"window_id"`
	Generation         int32  `json:"generation"`
	HostHashesMatch    bool   `json:"host_hashes_match"`
	Pass               bool   `json:"pass"`
}

func runSurfaceProvenance(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface provenance", flag.ContinueOnError)
	flags.SetOutput(stderr)
	sourcePath := flags.String("source", "", "exact Tetra source artifact")
	binaryPath := flags.String("binary", "", "exact packaged application binary")
	dependenciesPath := flags.String("dependencies", "", "pinned dependency manifest")
	tracePath := flags.String("trace", "", "runtime interaction trace")
	framePacketPath := flags.String("frame-packet", "", "canonical Surface 2 frame packet")
	hostPacketPath := flags.String("host-packet", "", "matching Host ABI v2 packet")
	framePath := flags.String("frame", "", "presented frame bytes")
	outPath := flags.String("out", "", "write provenance JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *sourcePath == "" || *binaryPath == "" || *dependenciesPath == "" ||
		*tracePath == "" || *framePacketPath == "" || *hostPacketPath == "" || *framePath == "" || *outPath == "" {
		fmt.Fprintln(stderr, "usage: tetra surface provenance --source FILE --binary FILE --dependencies FILE --trace FILE --frame-packet FILE --host-packet FILE --frame FILE --out FILE")
		return 2
	}
	read := func(label string, path string) ([]byte, bool) {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "read %s: %v\n", label, err)
			return nil, false
		}
		return raw, true
	}
	source, ok := read("source", *sourcePath)
	if !ok {
		return 1
	}
	binaryArtifact, ok := read("binary", *binaryPath)
	if !ok {
		return 1
	}
	dependencies, ok := read("dependency manifest", *dependenciesPath)
	if !ok {
		return 1
	}
	trace, ok := read("runtime trace", *tracePath)
	if !ok {
		return 1
	}
	framePacketRaw, ok := read("frame packet", *framePacketPath)
	if !ok {
		return 1
	}
	hostPacketRaw, ok := read("Host packet", *hostPacketPath)
	if !ok {
		return 1
	}
	frameRaw, ok := read("frame", *framePath)
	if !ok {
		return 1
	}
	framePacket, hostPacket, digests, err := surfaceProvenanceDigests(framePacketRaw, hostPacketRaw, frameRaw)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	hashesMatch := surfaceHostHashesMatch(hostPacket.Hashes, digests)
	if !hashesMatch {
		fmt.Fprintln(stderr, "Surface provenance Host hashes do not match canonical scene, DisplayList, and frame artifacts")
		return 1
	}
	report := surfaceProvenanceReport{
		Schema: "tetra.surface.provenance.v2", SourceSHA256: surfaceSHA256(source),
		BinarySHA256: surfaceSHA256(binaryArtifact), DependenciesSHA256: surfaceSHA256(dependencies),
		RuntimeTraceSHA256: surfaceSHA256(trace), SceneSHA256: hex.EncodeToString(digests[0][:]),
		DisplayListSHA256: hex.EncodeToString(digests[1][:]), FrameSHA256: hex.EncodeToString(digests[2][:]),
		WindowID: framePacket.WindowID, Generation: framePacket.Generation, HostHashesMatch: true, Pass: true,
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeSurfaceArtifactAtomic(*outPath, append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote canonical Surface 2 provenance to %s\n", *outPath)
	return 0
}

func surfaceProvenanceDigests(frameRaw []byte, hostRaw []byte, pixels []byte) (surface2frame.FramePacket, surface2frame.HostFramePacket, [3][32]byte, error) {
	framePacket, err := surface2frame.Decode(frameRaw)
	if err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, [3][32]byte{}, err
	}
	hostPacket, err := surface2frame.DecodeHostPacket(hostRaw)
	if err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, [3][32]byte{}, err
	}
	if framePacket.WindowID != hostPacket.WindowID || framePacket.Generation != hostPacket.Generation ||
		framePacket.Width26_6 != hostPacket.Width26_6 || framePacket.Height26_6 != hostPacket.Height26_6 || framePacket.Scale26_6 != hostPacket.Scale26_6 {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, [3][32]byte{}, errors.New("Surface provenance frame/Host identity mismatch")
	}
	sceneBytes := make([]byte, len(framePacket.Scene.Words)*4+len(framePacket.Scene.Text))
	for index, word := range framePacket.Scene.Words {
		binary.LittleEndian.PutUint32(sceneBytes[index*4:], uint32(word))
	}
	copy(sceneBytes[len(framePacket.Scene.Words)*4:], framePacket.Scene.Text)
	digests := [3][32]byte{sha256.Sum256(sceneBytes), sha256.Sum256(hostPacket.Sections[0]), sha256.Sum256(pixels)}
	return framePacket, hostPacket, digests, nil
}

func surfaceHostHashesMatch(words [3][8]int32, digests [3][32]byte) bool {
	for kind := 0; kind < 3; kind++ {
		for index := 0; index < 8; index++ {
			if words[kind][index] != int32(binary.LittleEndian.Uint32(digests[kind][index*4:])) {
				return false
			}
		}
	}
	return true
}

func surfaceSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func runSurfaceCompileSVG(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("surface compile-svg", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("out", "", "output .pathblob file")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 || strings.TrimSpace(*outPath) == "" {
		fmt.Fprintln(stderr, "usage: tetra surface compile-svg --out FILE.pathblob INPUT.svg")
		return 2
	}
	inputPath := fs.Arg(0)
	source, err := os.ReadFile(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "read Surface SVG: %v\n", err)
		return 1
	}
	blob, err := compiler.CompileSurfaceSVGPathBlob(source)
	if err != nil {
		fmt.Fprintf(stderr, "compile Surface SVG: %v\n", err)
		return 1
	}
	if err := writeSurfaceArtifactAtomic(*outPath, blob); err != nil {
		fmt.Fprintf(stderr, "write Surface PathBlob: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "compiled Surface SVG PathBlob: %s -> %s (%d bytes)\n", inputPath, *outPath, len(blob))
	return 0
}

func writeSurfaceArtifactAtomic(path string, raw []byte) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	committed := false
	defer func() {
		_ = temporary.Close()
		if !committed {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		return err
	}
	if _, err := temporary.Write(raw); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	committed = true
	return nil
}

func runSurfaceInspectCommand(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("surface inspect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	framePacketPath := fs.String("frame-packet", "", "canonical Surface 2 frame packet")
	hostPacketPath := fs.String("host-packet", "", "matching Host ABI v2 packet with DisplayList and damage")
	legacyReportPath := fs.String("report", "", "removed v1 reconstructed-report input")
	outPath := fs.String("out", "", "write inspector snapshot JSON to this path; defaults to stdout")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "surface inspect does not accept positional arguments")
		return 2
	}
	if strings.TrimSpace(*legacyReportPath) != "" {
		fmt.Fprintln(stderr, "surface inspect --report was removed because reconstructed v1 reports are not canonical evidence; use --frame-packet")
		return 2
	}
	if *framePacketPath == "" {
		fmt.Fprintln(stderr, "--frame-packet is required")
		return 2
	}
	raw, err := os.ReadFile(*framePacketPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var hostRaw []byte
	if strings.TrimSpace(*hostPacketPath) != "" {
		hostRaw, err = os.ReadFile(*hostPacketPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	snapshot, err := surfaceinspector.CanonicalSnapshotFromPackets(raw, hostRaw, *framePacketPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	out, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	out = append(out, '\n')
	if *outPath == "" {
		if _, err := stdout.Write(out); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if err := writeSurfaceArtifactAtomic(*outPath, out); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote surface inspector snapshot to %s\n", *outPath)
	return 0
}

func runSurfaceRun(args []string, stdout io.Writer, stderr io.Writer) int {
	runArgs := []string{"--target", "linux-x64"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--host-report":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "surface run --host-report requires a value")
				return 2
			}
			fmt.Fprintln(stderr, "surface run --host-report was removed with the IPC v1 sidecar; use Surface 2 canonical provenance artifacts")
			return 2
		case strings.HasPrefix(arg, "--host-report="):
			fmt.Fprintln(stderr, "surface run --host-report was removed with the IPC v1 sidecar; use Surface 2 canonical provenance artifacts")
			return 2
		default:
			runArgs = append(runArgs, arg)
		}
	}
	return runRun(runArgs, stdout, stderr)
}

func runSurfaceDev(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("surface dev", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sourceFlag := fs.String(
		"source",
		"",
		"Surface app source path; defaults to positional input or discovered project entry",
	)
	targetFlag := fs.String(
		"target",
		"",
		"target triple; current fast rebuild evidence is linux-x64",
	)
	outDirFlag := fs.String("out-dir", "", "directory for dev-loop build artifacts")
	reportPath := fs.String("report", "", "write tetra.surface.dev-workflow.v1 JSON report")
	morphRenderedBeautyReportPath := fs.String(
		"morph-rendered-beauty-report",
		"",
		"attach validated tetra.surface.morph-rendered-beauty.v1 evidence to the dev report",
	)
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	jobs := fs.Int("jobs", 1, "parallel module build jobs")
	watch := fs.Bool(
		"watch",
		false,
		"reserve watch-mode metadata; current command records one fast rebuild loop",
	)
	listen := fs.String("listen", "127.0.0.1:0", "localhost address for wasm32-web watch mode")
	pollInterval := fs.Duration("poll-interval", 100*time.Millisecond, "bounded source polling interval for wasm32-web watch mode")
	var changeFlags multiFlag
	fs.Var(
		&changeFlags,
		"change-file",
		"changed Surface path as kind:path; repeat for token, recipe, and source",
	)
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	if fs.NArg() > 1 {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"surface dev accepts at most one input path",
		)
		return 2
	}
	source := strings.TrimSpace(*sourceFlag)
	if source != "" && fs.NArg() == 1 {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"surface dev accepts either --source or one positional input path, not both",
		)
		return 2
	}
	if source == "" && fs.NArg() == 1 {
		source = fs.Arg(0)
	}
	input, worldOpt, projectCtx, err := resolveCLIProjectInput(source)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	rawTarget := strings.TrimSpace(*targetFlag)
	if rawTarget == "" {
		rawTarget = projectDefaultTarget(projectCtx)
	}
	tgt, ok := parseBuildTargetOrReport(rawTarget, *diagnostics, stderr)
	if !ok {
		return 2
	}
	if tgt.Triple != "linux-x64" && tgt.Triple != "wasm32-web" {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"surface dev supports linux-x64 fast rebuild and wasm32-web transactional generations",
		)
		return 2
	}
	if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	targetLinkObjects, err := projectLinkObjects(projectCtx, tgt.Triple, nil)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	opt, err := buildOptions("exe", "auto", false, "", targetLinkObjects, *jobs)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 2
	}
	opt.ProjectRoot = worldOpt.Root
	opt.SourceRoots = worldOpt.SourceRoots
	opt.DependencyRoots = worldOpt.DependencyRoots

	outDir, cleanup, err := surfaceDevOutputDir(*outDirFlag)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	defer cleanup()

	report := newSurfaceDevReport(input, tgt, *watch)
	if strings.TrimSpace(*morphRenderedBeautyReportPath) != "" {
		chain, err := loadSurfaceDevMorphToPixelsChain(*morphRenderedBeautyReportPath, input)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		report.MorphToPixels = chain
	}
	changes, err := parseSurfaceDevChanges(changeFlags)
	if err != nil {
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	if *watch && tgt.Triple == "wasm32-web" && len(changes) == 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return runSurfaceWebDevWatch(ctx, input, outDir, *listen, *pollInterval, opt, *reportPath, stdout, stderr)
	}
	report.SourceDiagnostics = append(
		report.SourceDiagnostics,
		surfaceDevInfoDiagnostic("source", input),
	)
	for _, change := range changes {
		report.SourceDiagnostics = append(
			report.SourceDiagnostics,
			surfaceDevInfoDiagnostic(change.kind, change.path),
		)
	}

	var webDevSession *compiler.SurfaceWebDevBuildSession
	buildStep := func(name, kind, changedPath string) surfaceDevStep {
		if tgt.Triple != "wasm32-web" {
			return runSurfaceDevBuild(name, kind, changedPath, input, outDir, tgt, opt)
		}
		outputPath := filepath.Join(outDir, kind, "app"+tgt.ExeExt)
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return surfaceDevStep{Name: name, Kind: kind, ChangedPath: filepath.ToSlash(changedPath), OutputPath: filepath.ToSlash(outputPath), Error: err.Error()}
		}
		started := time.Now()
		var stats *compiler.BuildStats
		var buildErr error
		if webDevSession == nil {
			webDevSession, stats, buildErr = compiler.NewSurfaceWebDevBuildSession(input, outputPath, opt)
		} else {
			stats, buildErr = webDevSession.Rebuild(outputPath)
		}
		return surfaceDevStepFromStats(name, kind, changedPath, outputPath, time.Since(started).Milliseconds(), stats, buildErr)
	}

	initial := buildStep("initial build", "initial", "")
	report.Steps = append(report.Steps, initial)
	if !initial.Pass {
		report.Pass = false
		report.SourceDiagnostics = []surfaceDevDiagnostic{
			surfaceDevErrorDiagnostic(input, initial.Error),
		}
		writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
		writeDiagnostic(stderr, *diagnostics, errors.New(initial.Error))
		return 1
	}
	warm := buildStep("warm rebuild", "warm-cache", "")
	report.Steps = append(report.Steps, warm)
	if !warm.Pass {
		report.Pass = false
		report.SourceDiagnostics = []surfaceDevDiagnostic{
			surfaceDevErrorDiagnostic(input, warm.Error),
		}
		writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
		writeDiagnostic(stderr, *diagnostics, errors.New(warm.Error))
		return 1
	}

	restoreFns := make([]func(), 0, len(changes))
	for _, change := range changes {
		restore, err := appendSurfaceDevChange(change)
		if err != nil {
			report.Pass = false
			report.SourceDiagnostics = []surfaceDevDiagnostic{
				surfaceDevErrorDiagnostic(change.path, err.Error()),
			}
			writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		restoreFns = append(restoreFns, restore)
		step := buildStep(
			surfaceDevStepName(change.kind),
			change.kind+"-change",
			change.path,
		)
		report.Steps = append(report.Steps, step)
		if !step.Pass {
			report.Pass = false
			report.SourceDiagnostics = []surfaceDevDiagnostic{
				surfaceDevErrorDiagnostic(change.path, step.Error),
			}
			writeSurfaceDevReportIfRequested(*reportPath, report, stderr)
			writeDiagnostic(stderr, *diagnostics, errors.New(step.Error))
			for i := len(restoreFns) - 1; i >= 0; i-- {
				restoreFns[i]()
			}
			return 1
		}
	}
	for i := len(restoreFns) - 1; i >= 0; i-- {
		restoreFns[i]()
	}

	report.Pass = surfaceDevReportPass(report)
	if err := writeSurfaceDevReportIfRequested(*reportPath, report, stderr); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if report.Pass {
		label := "Surface dev fast rebuild report"
		if tgt.Triple == "wasm32-web" {
			label = "Surface dev incremental generation report"
		}
		fmt.Fprintf(
			stdout,
			"%s: %s\n",
			label,
			defaultReportLabel(*reportPath),
		)
		return 0
	}
	writeDiagnostic(
		stderr,
		*diagnostics,
		errors.New(
			"surface dev fast rebuild report did not satisfy required token/recipe/source evidence",
		),
	)
	return 1
}

func newSurfaceDevReport(input string, tgt ctarget.Target, watch bool) surfaceDevReport {
	report := surfaceDevReport{
		Schema:                 "tetra.surface.dev-workflow.v1",
		Model:                  "surface-dev-workflow-v1",
		ReleaseScope:           "surface-v1-linux-web",
		Command:                "tetra surface dev",
		Source:                 filepath.ToSlash(input),
		Target:                 tgt.Triple,
		Mode:                   "fast-rebuild",
		ReloadSemantics:        "fast-rebuild",
		ProcessRestartRequired: true,
		HotReloadClaim:         false,
		Watch:                  watch,
		SupportedTargets:       []string{"headless", "linux-x64", "wasm32-web"},
		NegativeGuards: surfaceDevGuards{
			NoHotReloadClaim:                   true,
			FullRestartDocumentedAsFastRebuild: true,
			NoElectronDevServer:                true,
			NoReactFastRefresh:                 true,
			NoDOMHotReload:                     true,
		},
	}
	if tgt.Triple == "wasm32-web" {
		report.Schema = "tetra.surface.dev-workflow.v2"
		report.Model = "surface-2-web-incremental-generation"
		report.ReleaseScope = "surface-2-wasm32-web"
		report.Mode = "incremental-generation"
		report.ReloadSemantics = "candidate-first-frame-transaction"
		report.ProcessRestartRequired = false
		report.HotReloadClaim = false
		report.NegativeGuards.FullRestartDocumentedAsFastRebuild = false
	}
	return report
}

func runSurfaceWebDevWatch(
	ctx context.Context,
	input, outDir, listenAddress string,
	pollInterval time.Duration,
	opt compiler.BuildOptions,
	reportPath string,
	stdout, stderr io.Writer,
) int {
	if ctx == nil || pollInterval < 25*time.Millisecond || pollInterval > 5*time.Second {
		fmt.Fprintln(stderr, "surface dev web watch requires a 25ms..5s polling interval")
		return 2
	}
	host, _, err := net.SplitHostPort(listenAddress)
	if err != nil || host != "127.0.0.1" && host != "localhost" && host != "::1" {
		fmt.Fprintln(stderr, "surface dev web watch listens only on localhost")
		return 2
	}
	liveDir := filepath.Join(outDir, "live")
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	outputPath := filepath.Join(liveDir, "app.wasm")
	started := time.Now()
	session, stats, err := compiler.NewSurfaceWebDevBuildSession(input, outputPath, opt)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	initialStep := surfaceDevStepFromStats("initial build", "initial", "", outputPath, time.Since(started).Milliseconds(), stats, nil)
	page := `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Tetra Surface Dev</title><style>html,body,#tetra-surface-root{margin:0;width:100%;height:100%;overflow:hidden}canvas{outline:none}</style></head>
<body><main id="tetra-surface-root"></main><script type="module">
import { watchTetraDevGenerations } from "./app.mjs";
const root = document.getElementById("tetra-surface-root");
let watcher = null;
try {
  watcher = await watchTetraDevGenerations(new URL("./app.wasm-web-generation.json", import.meta.url), {
    surfaceRoot: root,
    onPresent: handle => { root.dataset.tetraLastPresent = String(handle); },
    onApplicationStep: status => { root.dataset.tetraLastStep = String(status); },
    diagnosticSink: reason => { root.dataset.tetraDiagnostic = String(reason); },
    onError: error => console.error("Tetra Surface reload rejected; previous generation remains active", error),
  });
  root.dataset.tetraReady = "true";
} catch (error) {
  root.dataset.tetraError = String(error && error.message || error);
  console.error("Tetra Surface startup failed", error);
}
addEventListener("beforeunload", () => { if (watcher) watcher.close(); }, { once: true });
</script></body></html>
`
	if err := os.WriteFile(filepath.Join(liveDir, "index.html"), []byte(page), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	listener, err := net.Listen("tcp", listenAddress)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer listener.Close()
	files := http.FileServer(http.Dir(liveDir))
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Cache-Control", "no-store")
		response.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(response, request)
	})}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.Serve(listener) }()
	report := newSurfaceDevReport(input, ctarget.Target{Triple: "wasm32-web"}, true)
	report.Mode = "live-hot-reload"
	report.HotReloadClaim = true
	report.NegativeGuards.NoHotReloadClaim = false
	report.Steps = []surfaceDevStep{initialStep}
	report.SourceDiagnostics = []surfaceDevDiagnostic{surfaceDevInfoDiagnostic("source", input)}
	report.Pass = true
	if err := writeSurfaceDevReportIfRequested(reportPath, report, stderr); err != nil {
		_ = server.Close()
		return 1
	}
	fmt.Fprintf(stdout, "Surface dev live URL: http://%s/\n", listener.Addr().String())
	watchFiles, err := surfaceWebWatchFiles(input, opt)
	if err != nil {
		_ = server.Close()
		fmt.Fprintln(stderr, err)
		return 1
	}
	fingerprint, err := surfaceWebWatchFingerprint(watchFiles)
	if err != nil {
		_ = server.Close()
		fmt.Fprintln(stderr, err)
		return 1
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = server.Shutdown(shutdownCtx)
			cancel()
			return 0
		case serveErr := <-serverErrors:
			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				fmt.Fprintln(stderr, serveErr)
				return 1
			}
			return 0
		case <-ticker.C:
			next, scanErr := surfaceWebWatchFingerprint(watchFiles)
			if scanErr != nil {
				fmt.Fprintf(stderr, "surface dev watch scan failed: %v\n", scanErr)
				continue
			}
			if next == fingerprint {
				continue
			}
			buildStarted := time.Now()
			nextStats, buildErr := session.Rebuild(outputPath)
			if buildErr != nil {
				fingerprint = next
				step := surfaceDevStepFromStats("watch rebuild rejected", "watch-change", input, outputPath, time.Since(buildStarted).Milliseconds(), nextStats, buildErr)
				report.Steps = append(report.Steps, step)
				report.SourceDiagnostics = []surfaceDevDiagnostic{surfaceDevErrorDiagnostic(input, buildErr.Error())}
				report.Pass = false
				_ = writeSurfaceDevReportIfRequested(reportPath, report, stderr)
				fmt.Fprintf(stderr, "surface dev rebuild rejected; previous generation remains active: %v\n", buildErr)
				continue
			}
			fingerprint = next
			step := surfaceDevStepFromStats("watch rebuild", "watch-change", input, outputPath, time.Since(buildStarted).Milliseconds(), nextStats, nil)
			report.Steps = append(report.Steps, step)
			report.SourceDiagnostics = []surfaceDevDiagnostic{surfaceDevInfoDiagnostic("source", input)}
			report.Pass = true
			_ = writeSurfaceDevReportIfRequested(reportPath, report, stderr)
			fmt.Fprintf(stdout, "Surface dev generation committed in %dms\n", step.DurationMS)
		}
	}
}

func surfaceWebWatchFiles(input string, opt compiler.BuildOptions) ([]string, error) {
	world, err := compiler.LoadWorldOpt(input, compiler.WorldOptions{
		Root: opt.ProjectRoot, SourceRoots: opt.SourceRoots, DependencyRoots: opt.DependencyRoots,
	})
	if err != nil {
		return nil, err
	}
	if len(world.Files) == 0 || len(world.Files) > 4096 {
		return nil, fmt.Errorf("surface dev watch module closure must contain 1..4096 files")
	}
	seen := make(map[string]bool, len(world.Files))
	files := make([]string, 0, len(world.Files))
	for _, file := range world.Files {
		if file == nil || strings.TrimSpace(file.Path) == "" {
			return nil, fmt.Errorf("surface dev watch module closure contains a source without a path")
		}
		path, absErr := filepath.Abs(file.Path)
		if absErr != nil {
			return nil, absErr
		}
		path = filepath.Clean(path)
		if !seen[path] {
			seen[path] = true
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return files, nil
}

func surfaceWebWatchFingerprint(files []string) ([32]byte, error) {
	var zero [32]byte
	hash := sha256.New()
	if len(files) == 0 || len(files) > 4096 {
		return zero, fmt.Errorf("surface dev watch module closure must contain 1..4096 files")
	}
	for _, path := range files {
		_, _ = hash.Write([]byte(filepath.ToSlash(path)))
		_, _ = hash.Write([]byte{0})
		raw, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				_, _ = hash.Write([]byte("missing"))
				_, _ = hash.Write([]byte{0})
				continue
			}
			return zero, err
		}
		_, _ = hash.Write(raw)
		_, _ = hash.Write([]byte{0})
	}
	copy(zero[:], hash.Sum(nil))
	return zero, nil
}

func surfaceDevOutputDir(raw string) (string, func(), error) {
	if strings.TrimSpace(raw) != "" {
		if err := os.MkdirAll(raw, 0o755); err != nil {
			return "", func() {}, err
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return "", func() {}, err
		}
		return abs, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "tetra-surface-dev-*")
	if err != nil {
		return "", func() {}, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

func parseSurfaceDevChanges(values []string) ([]surfaceDevChange, error) {
	changes := make([]surfaceDevChange, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		kind, path, ok := strings.Cut(raw, ":")
		if !ok {
			return nil, fmt.Errorf("surface dev --change-file must use kind:path")
		}
		kind = strings.TrimSpace(kind)
		path = strings.TrimSpace(path)
		switch kind {
		case "token", "recipe", "source", "block", "morph":
		default:
			return nil, fmt.Errorf("surface dev --change-file kind %q is unsupported", kind)
		}
		if path == "" {
			return nil, fmt.Errorf("surface dev --change-file path is required")
		}
		if seen[kind] {
			return nil, fmt.Errorf("surface dev --change-file duplicate kind %q", kind)
		}
		seen[kind] = true
		changes = append(changes, surfaceDevChange{kind: kind, path: path})
	}
	sort.Slice(changes, func(i, j int) bool {
		order := map[string]int{"token": 0, "recipe": 1, "source": 2, "block": 3, "morph": 4}
		return order[changes[i].kind] < order[changes[j].kind]
	})
	return changes, nil
}

func runSurfaceDevBuild(
	name string,
	kind string,
	changedPath string,
	input string,
	outDir string,
	tgt ctarget.Target,
	opt compiler.BuildOptions,
) surfaceDevStep {
	outputPath := filepath.Join(outDir, kind, "app"+tgt.ExeExt)
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return surfaceDevStep{
			Name:        name,
			Kind:        kind,
			ChangedPath: filepath.ToSlash(changedPath),
			OutputPath:  filepath.ToSlash(outputPath),
			Pass:        false,
			Error:       err.Error(),
		}
	}
	start := time.Now()
	stats, err := compiler.BuildFileWithStatsOpt(input, outputPath, tgt.Triple, opt)
	duration := time.Since(start).Milliseconds()
	return surfaceDevStepFromStats(name, kind, changedPath, outputPath, duration, stats, err)
}

func surfaceDevStepFromStats(name, kind, changedPath, outputPath string, duration int64, stats *compiler.BuildStats, err error) surfaceDevStep {
	step := surfaceDevStep{
		Name:        name,
		Kind:        kind,
		ChangedPath: filepath.ToSlash(changedPath),
		OutputPath:  filepath.ToSlash(outputPath),
		DurationMS:  duration,
		Pass:        err == nil,
	}
	if stats != nil {
		step.CompiledModules = append([]string(nil), stats.CompiledModules...)
		step.CacheHits = append([]string(nil), stats.CacheHits...)
		sort.Strings(step.CompiledModules)
		sort.Strings(step.CacheHits)
		step.StateSlots = stats.SurfaceStateSlots
		step.StateSchema = stats.SurfaceStateSchemaSHA256
		if len(stats.PhaseDurationsMS) > 0 {
			step.PhaseDurations = make(map[string]int64, len(stats.PhaseDurationsMS))
			for phase, elapsed := range stats.PhaseDurationsMS {
				step.PhaseDurations[phase] = elapsed
			}
		}
	}
	if err != nil {
		step.Error = err.Error()
	}
	return step
}

func appendSurfaceDevChange(change surfaceDevChange) (func(), error) {
	raw, err := os.ReadFile(change.path)
	if err != nil {
		return func() {}, err
	}
	next := append([]byte(nil), raw...)
	next = append(
		next,
		[]byte(
			fmt.Sprintf(
				"\n// tetra surface dev %s fast-rebuild change %d\n",
				change.kind,
				time.Now().UnixNano(),
			),
		)...)
	if err := os.WriteFile(change.path, next, 0o644); err != nil {
		return func() {}, err
	}
	return func() { _ = os.WriteFile(change.path, raw, 0o644) }, nil
}

func surfaceDevInfoDiagnostic(kind string, path string) surfaceDevDiagnostic {
	if kind == "" {
		kind = classifySurfaceDevPath(path, nil)
	}
	codeKind := strings.ToUpper(strings.ReplaceAll(kind, "-", "_"))
	return surfaceDevDiagnostic{
		Kind:     kind,
		Path:     filepath.ToSlash(path),
		Line:     1,
		Column:   1,
		Code:     "SURFACE_DEV_" + codeKind + "_PATH",
		Message:  kind + " file participates in Surface fast rebuild",
		Severity: "info",
		Pass:     true,
	}
}

func surfaceDevErrorDiagnostic(path string, message string) surfaceDevDiagnostic {
	diag := compiler.DiagnosticFromError(errors.New(message))
	kind := classifySurfaceDevPath(path, nil)
	line := diag.Line
	column := diag.Column
	if line <= 0 {
		line = 1
	}
	if column <= 0 {
		column = 1
	}
	diagPath := diag.File
	if diagPath == "" {
		diagPath = path
	}
	return surfaceDevDiagnostic{
		Kind:     kind,
		Path:     filepath.ToSlash(diagPath),
		Line:     line,
		Column:   column,
		Code:     diag.Code,
		Message:  diag.Message,
		Severity: "error",
		Pass:     false,
	}
}

func classifySurfaceDevPath(path string, content []byte) string {
	lower := strings.ToLower(filepath.ToSlash(path))
	if len(content) == 0 {
		if raw, err := os.ReadFile(path); err == nil {
			content = raw
		}
	}
	text := strings.ToLower(string(content))
	switch {
	case strings.Contains(lower, "token") || strings.Contains(text, "token"):
		return "token"
	case strings.Contains(lower, "recipe") || strings.Contains(text, "recipe"):
		return "recipe"
	case strings.Contains(lower, "morph") || strings.Contains(text, "morph"):
		return "morph"
	case strings.Contains(lower, "block") || strings.Contains(text, "block"):
		return "block"
	default:
		return "source"
	}
}

func surfaceDevStepName(kind string) string {
	switch kind {
	case "token":
		return "token rebuild"
	case "recipe":
		return "recipe rebuild"
	case "source":
		return "source rebuild"
	case "block":
		return "block rebuild"
	case "morph":
		return "morph rebuild"
	default:
		return kind + " rebuild"
	}
}

func surfaceDevReportPass(report surfaceDevReport) bool {
	kinds := map[string]surfaceDevStep{}
	for _, step := range report.Steps {
		if !step.Pass {
			return false
		}
		kinds[step.Kind] = step
	}
	warm, ok := kinds["warm-cache"]
	if !ok || len(warm.CompiledModules) != 0 || len(warm.CacheHits) == 0 {
		return false
	}
	changeCount := 0
	for kind := range kinds {
		if strings.HasSuffix(kind, "-change") {
			changeCount++
		}
	}
	if changeCount == 0 {
		return len(report.SourceDiagnostics) == 1 && report.SourceDiagnostics[0].Pass &&
			report.SourceDiagnostics[0].Kind == "source"
	}
	for _, kind := range []string{"initial", "token-change", "recipe-change", "source-change"} {
		step, ok := kinds[kind]
		if !ok {
			return false
		}
		if kind != "initial" && len(step.CompiledModules) == 0 {
			verifiedReuse := report.Target == "wasm32-web" && len(step.CacheHits) > 0 &&
				(step.PhaseDurations["incremental_patch"] >= 0 &&
					(step.PhaseDurations["incremental_parse"] > 0 || step.PhaseDurations["publish"] > 0))
			if !verifiedReuse {
				return false
			}
		}
	}
	diagKinds := map[string]bool{}
	for _, diag := range report.SourceDiagnostics {
		diagKinds[diag.Kind] = diag.Pass
	}
	if report.MorphToPixels != nil && !report.MorphToPixels.Pass {
		return false
	}
	return diagKinds["token"] && diagKinds["recipe"] && diagKinds["source"]
}

func loadSurfaceDevMorphToPixelsChain(
	path string,
	expectedSource string,
) (*surface.MorphToPixelsChainReport, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read Morph rendered beauty report %s: %w", path, err)
	}
	if err := surface.ValidateMorphRenderedBeautyReport(raw); err != nil {
		return nil, fmt.Errorf("validate Morph rendered beauty report %s: %w", path, err)
	}
	var report surface.MorphRenderedBeautyReport
	if err := strictjson.DecodeExtensible(raw, &report, strictjson.DefaultLimits()); err != nil {
		return nil, fmt.Errorf("decode Morph rendered beauty report %s: %w", path, err)
	}
	chain := surface.MorphToPixelsChainFromRenderedBeauty(filepath.ToSlash(path), report)
	if err := surface.ValidateMorphToPixelsChainReport(chain, expectedSource); err != nil {
		return nil, fmt.Errorf("validate Morph-to-pixels dev evidence %s: %w", path, err)
	}
	return &chain, nil
}

func writeSurfaceDevReportIfRequested(
	path string,
	report surfaceDevReport,
	stderr io.Writer,
) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := writeJSON(path, report); err != nil {
		fmt.Fprintf(stderr, "surface dev report write failed: %v\n", err)
		return err
	}
	return nil
}

func defaultReportLabel(path string) string {
	if strings.TrimSpace(path) == "" {
		return "(not written)"
	}
	return path
}

// ---- test_command.go ----

func runTest(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", defaultTarget(), "target triple ("+supportedTargetsHelp+")")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	reportFormat := fs.String("report", "text", "report format: text, json, or toon")
	format := fs.String("format", "", "output format alias for --report: text, json, or toon")
	allTargets := fs.Bool("all-targets", false, "run the required x86/x64/x32 target matrix")
	brutal := fs.Bool("brutal", false, "run the full brutal target matrix")
	abiSuite := fs.Bool("abi", false, "run ABI torture tests for the target")
	atomicStress := fs.Bool("atomic-stress", false, "run atomic stress tests for the target")
	fuzzSuite := fs.Bool("fuzz", false, "run fuzz/property tests for the target")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	reportFormatValue, ok := resolveTestReportFormat(
		fs,
		*reportFormat,
		*format,
		*diagnostics,
		stderr,
	)
	if !ok {
		return 2
	}
	if reportFormatValue != outputformat.Text && !outputformat.Structured(reportFormatValue) {
		writeValidationDiagnostic(stderr, *diagnostics, "unsupported --report format")
		return 2
	}
	if *allTargets || *brutal {
		return runAllTargetsSuite(
			*allTargets,
			*brutal,
			*diagnostics,
			reportFormatValue,
			stdout,
			stderr,
		)
	}
	tgt, ok := parseBuildTargetOrReport(*target, *diagnostics, stderr)
	if !ok {
		return 2
	}
	if *abiSuite && !*atomicStress && !*fuzzSuite {
		return runTargetABISuite(*target, *diagnostics, reportFormatValue, stdout, stderr)
	}
	if *atomicStress && !*abiSuite && !*fuzzSuite {
		return runTargetAtomicStressSuite(*target, *diagnostics, reportFormatValue, stdout, stderr)
	}
	if *fuzzSuite && !*abiSuite && !*atomicStress {
		return runTargetFuzzSuite(*target, *diagnostics, reportFormatValue, stdout, stderr)
	}
	if *abiSuite || *atomicStress || *fuzzSuite {
		writeDiagnostic(
			stderr,
			*diagnostics,
			unsupportedTargetTestSuiteDiagnostic(tgt.Triple, *abiSuite, *atomicStress, *fuzzSuite),
		)
		return 2
	}
	paths := fs.Args()
	explicitPaths := len(paths) > 0
	explicitTarget := testArgsIncludeTargetFlag(args)
	explicitSingleFileInput := false
	if len(paths) == 1 {
		if info, err := os.Stat(paths[0]); err == nil && !info.IsDir() {
			explicitSingleFileInput = true
		}
	}
	var projectCtx *cliProjectContext
	var worldOpt compiler.WorldOptions
	if len(paths) == 0 {
		ctx, err := discoverCLIProject(".")
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if ctx != nil && ctx.Found {
			projectCtx = ctx
			worldOpt = compiler.WorldOptions{
				Root:            ctx.Root,
				SourceRoots:     append([]string(nil), ctx.SourceRoots...),
				DependencyRoots: append([]compiler.ModuleRoot(nil), ctx.DependencyRoots...),
			}
			paths = existingProjectSourcePaths(ctx)
		}
		if len(paths) == 0 {
			if explicitTarget && isRequiredTargetSuiteTriple(tgt.Triple) {
				return runTargetDefaultSuite(tgt, reportFormatValue, stdout, stderr)
			}
			paths = []string{"."}
		}
	} else if len(paths) == 1 {
		resolved, resolvedWorldOpt, ctx, err := resolveCLIInput(paths[0])
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if ctx != nil && ctx.Found && isProjectReference(paths[0], ctx) {
			projectCtx = ctx
			worldOpt = resolvedWorldOpt
			paths = existingProjectSourcePaths(ctx)
			if len(paths) == 0 {
				paths = []string{resolved}
			}
		}
	}
	if isWASMTargetTriple(tgt.Triple) {
		writeTargetRuntimeDiagnostic(
			stderr,
			*diagnostics,
			fmt.Sprintf(
				("cannot run tests for target %s: WASM test runner is not part of "+
					"the current production runtime contract; use smoke/runtime reports for "+
					"WASM execution evidence"),
				tgt.Triple,
			),
		)
		return 2
	}
	if ctarget.IsBuildOnlyTarget(tgt.Triple) && !canRunBuildOnlyNativeTargetOnHost(tgt) {
		reason := buildOnlyNativeRunUnsupportedReason(tgt)
		writeTargetRuntimeDiagnostic(
			stderr,
			*diagnostics,
			fmt.Sprintf("cannot run tests for target %s: %s", tgt.Triple, reason),
		)
		return 2
	}
	if !canRunNativeExecutableTargetOnHost(tgt) {
		writeTargetRuntimeDiagnostic(
			stderr,
			*diagnostics,
			fmt.Sprintf(
				"cannot run tests for target %s on host %s/%s",
				tgt.Triple,
				runtime.GOOS,
				runtime.GOARCH,
			),
		)
		return 2
	}
	if !explicitPaths && explicitTarget && projectCtx == nil &&
		isRequiredTargetSuiteTriple(tgt.Triple) {
		return runTargetDefaultSuite(tgt, reportFormatValue, stdout, stderr)
	}
	if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	targetLinkObjects, err := projectLinkObjects(projectCtx, tgt.Triple, nil)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	files, err := collectTetraFiles(paths)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	tmpDir, err := os.MkdirTemp("", "tetra-test-*")
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	defer os.RemoveAll(tmpDir)
	total := 0
	passed := 0
	var results []compiler.TestRunnerResult
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		runners, err := compiler.TestRunnerSources(raw, file)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		for i, runner := range runners {
			total++
			start := time.Now()
			srcPath := filepath.Join(tmpDir, fmt.Sprintf("test_%d.t4", total))
			runnerSource := runner.Source
			sourceModule := modulePathFromSource(runner.Source)
			if sourceModule != "" {
				var err error
				srcPath, runnerSource, err = runnerSourcePathForModuleFile(
					file,
					runner.Source,
					total,
				)
				if err != nil {
					writeDiagnostic(stderr, *diagnostics, err)
					return 1
				}
				defer os.Remove(srcPath)
			}
			outPath := filepath.Join(tmpDir, fmt.Sprintf("test_%d%s", total, tgt.ExeExt))
			if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
				writeDiagnostic(stderr, *diagnostics, err)
				return 1
			}
			if err := os.WriteFile(srcPath, runnerSource, 0o644); err != nil {
				writeDiagnostic(stderr, *diagnostics, err)
				return 1
			}
			if modulePathFromSource(runnerSource) != "" && projectCtx != nil && projectCtx.Found {
				runnerProjectCtx := projectCtx
				runnerWorldOpt := worldOpt
				runnerLinkObjects := targetLinkObjects
				if runnerProjectCtx == nil {
					var err error
					runnerProjectCtx, runnerWorldOpt, runnerLinkObjects, err = testProjectContextForFile(
						file,
						sourceModule,
						tgt.Triple,
					)
					if err != nil {
						writeDiagnostic(stderr, *diagnostics, err)
						return 1
					}
				}
				if runnerProjectCtx != nil && runnerProjectCtx.Found {
					opt := compiler.BuildOptions{
						Jobs:        1,
						ProjectRoot: runnerWorldOpt.Root,
						SourceRoots: append([]string(nil), runnerWorldOpt.SourceRoots...),
						DependencyRoots: append(
							[]compiler.ModuleRoot(nil),
							runnerWorldOpt.DependencyRoots...),
						LinkObjectPaths: append([]string(nil), runnerLinkObjects...),
					}
					if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, tgt.Triple, opt); err != nil {
						writeDiagnostic(stderr, *diagnostics, err)
						return 1
					}
				} else if err := compiler.BuildFile(srcPath, outPath, tgt.Triple); err != nil {
					writeDiagnostic(stderr, *diagnostics, err)
					return 1
				}
			} else if modulePathFromSource(runnerSource) != "" {
				var runnerProjectCtx *cliProjectContext
				var runnerWorldOpt compiler.WorldOptions
				var runnerLinkObjects []string
				if !explicitSingleFileInput {
					var err error
					runnerProjectCtx, runnerWorldOpt, runnerLinkObjects, err = testProjectContextForFile(
						file,
						sourceModule,
						tgt.Triple,
					)
					if err != nil {
						writeDiagnostic(stderr, *diagnostics, err)
						return 1
					}
				}
				if runnerProjectCtx != nil && runnerProjectCtx.Found {
					opt := compiler.BuildOptions{
						Jobs:            1,
						ProjectRoot:     runnerWorldOpt.Root,
						SourceRoots:     append([]string(nil), runnerWorldOpt.SourceRoots...),
						DependencyRoots: append([]compiler.ModuleRoot(nil), runnerWorldOpt.DependencyRoots...),
						LinkObjectPaths: append([]string(nil), runnerLinkObjects...),
					}
					if _, err := compiler.BuildFileWithStatsOpt(srcPath, outPath, tgt.Triple, opt); err != nil {
						writeDiagnostic(stderr, *diagnostics, err)
						return 1
					}
				} else if err := compiler.BuildFile(srcPath, outPath, tgt.Triple); err != nil {
					writeDiagnostic(stderr, *diagnostics, err)
					return 1
				}
			} else {
				if err := compiler.BuildFile(srcPath, outPath, tgt.Triple); err != nil {
					writeDiagnostic(stderr, *diagnostics, err)
					return 1
				}
			}
			code := execNativeProgram(outPath, io.Discard, io.Discard)
			name := runner.Name
			if name == "" {
				name = fmt.Sprintf("%s#%d", file, i+1)
			}
			result := runner.ResultWithDuration(code, nil, elapsedMillis(time.Since(start)))
			results = append(results, result)
			if code == 0 {
				passed++
				if reportFormatValue == "text" {
					fmt.Fprintf(stdout, "PASS %s\n", name)
				}
			} else {
				if reportFormatValue == "text" {
					if result.Error != "" {
						fmt.Fprintf(stdout, "FAIL %s (%s)\n", name, result.Error)
					} else {
						fmt.Fprintf(stdout, "FAIL %s\n", name)
					}
				}
			}
		}
	}
	if outputformat.Structured(reportFormatValue) {
		if err := outputformat.WriteStructured(
			stdout,
			reportFormatValue,
			compiler.NewTestRunnerReportForTarget(results, tgt.Triple),
		); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		fmt.Fprintf(stdout, "Tetra tests: %d/%d passed\n", passed, total)
	}
	if passed != total {
		return 1
	}
	return 0
}

func resolveTestReportFormat(
	fs *flag.FlagSet,
	reportValue string,
	formatValue string,
	diagnostics string,
	stderr io.Writer,
) (string, bool) {
	reportProvided := false
	formatProvided := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "report":
			reportProvided = true
		case "format":
			formatProvided = true
		}
	})
	if !formatProvided {
		return reportValue, true
	}
	if formatValue != outputformat.Text && !outputformat.Structured(formatValue) {
		writeValidationDiagnostic(stderr, diagnostics, "unsupported --format")
		return "", false
	}
	if reportProvided && reportValue != formatValue {
		writeValidationDiagnostic(
			stderr,
			diagnostics,
			"--format and --report must match when both are provided",
		)
		return "", false
	}
	return formatValue, true
}

func testProjectContextForFile(
	file string,
	module string,
	target string,
) (*cliProjectContext, compiler.WorldOptions, []string, error) {
	ctx, err := discoverCLIProject(filepath.Dir(file))
	if err != nil {
		return nil, compiler.WorldOptions{}, nil, err
	}
	if ctx == nil || !ctx.Found || !fileModuleMatchesProjectSourceRoots(file, module, ctx) {
		return nil, compiler.WorldOptions{}, nil, nil
	}
	if err := validateDiscoveredProjectLock(ctx, target); err != nil {
		return nil, compiler.WorldOptions{}, nil, err
	}
	linkObjects, err := projectLinkObjects(ctx, target, nil)
	if err != nil {
		return nil, compiler.WorldOptions{}, nil, err
	}
	opt := compiler.WorldOptions{
		Root:            ctx.Root,
		SourceRoots:     append([]string(nil), ctx.SourceRoots...),
		DependencyRoots: append([]compiler.ModuleRoot(nil), ctx.DependencyRoots...),
	}
	return ctx, opt, linkObjects, nil
}

func fileModuleMatchesProjectSourceRoots(file string, module string, ctx *cliProjectContext) bool {
	if module == "" || ctx == nil || !ctx.Found {
		return false
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(ctx.Root, abs)
	if err != nil {
		return false
	}
	cleanRel := filepath.Clean(rel)
	if cleanRel == "." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(cleanRel) {
		return false
	}
	for _, root := range ctx.SourceRoots {
		cleanRoot := filepath.Clean(filepath.FromSlash(root))
		moduleRel := cleanRel
		if root != "" && cleanRoot != "." {
			if cleanRel == cleanRoot ||
				!strings.HasPrefix(cleanRel, cleanRoot+string(filepath.Separator)) {
				continue
			}
			moduleRel = strings.TrimPrefix(cleanRel, cleanRoot+string(filepath.Separator))
		}
		if cliModuleRelPathMatches(module, moduleRel) {
			return true
		}
	}
	return false
}

func testArgsIncludeTargetFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--target" || arg == "-target" || strings.HasPrefix(arg, "--target=") ||
			strings.HasPrefix(arg, "-target=") {
			return true
		}
	}
	return false
}

func isRequiredTargetSuiteTriple(triple string) bool {
	switch triple {
	case "linux-x86", "linux-x64", "linux-x32":
		return true
	default:
		return false
	}
}

func runTargetDefaultSuite(
	tgt ctarget.Target,
	reportFormat string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	return writeTargetSuiteReport(runABISuiteResults(tgt), tgt.Triple, reportFormat, stdout, stderr)
}

func unsupportedTargetTestSuiteDiagnostic(
	target string,
	abiSuite bool,
	atomicStress bool,
	fuzzSuite bool,
) error {
	var suites []string
	var flags []string
	if abiSuite {
		suites = append(suites, "ABI torture")
		flags = append(flags, "--abi")
	}
	if atomicStress {
		suites = append(suites, "atomic stress")
		flags = append(flags, "--atomic-stress")
	}
	if fuzzSuite {
		suites = append(suites, "fuzz")
		flags = append(flags, "--fuzz")
	}
	return fmt.Errorf(
		("test suite %s (%s) for target %s is not implemented yet: no " +
			"real target runner or oracle is wired; no fake or skipped tests will be " +
			"emitted"),
		strings.Join(suites, ", "),
		strings.Join(flags, ", "),
		target,
	)
}

func runAllTargetsSuite(
	allTargets bool,
	brutal bool,
	diagnostics string,
	reportFormat string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	targets := []string{"x86", "x64", "macos-x64", "windows-x64", "x32"}
	results := make([]compiler.TestRunnerResult, 0, 55)
	for _, raw := range targets {
		tgt, err := ctarget.Parse(raw)
		if err != nil {
			results = append(
				results,
				targetSuiteResult(0, "tetra:all-targets", raw+" target parse", 1, err),
			)
			continue
		}
		results = append(results, runABISuiteResults(tgt)...)
	}
	if brutal {
		for _, raw := range targets {
			tgt, err := ctarget.Parse(raw)
			if err != nil {
				results = append(
					results,
					targetSuiteResult(0, "tetra:atomic-stress", raw+" atomic target parse", 1, err),
				)
				continue
			}
			results = append(results, runAtomicStressSuiteResults(tgt)...)
		}
		for _, raw := range targets {
			tgt, err := ctarget.Parse(raw)
			if err != nil {
				results = append(
					results,
					targetSuiteResult(0, "tetra:fuzz", raw+" fuzz target parse", 1, err),
				)
				continue
			}
			results = append(results, runFuzzSuiteResults(tgt)...)
		}
	}
	return writeTargetSuiteReport(results, "", reportFormat, stdout, stderr)
}

func runABISuiteResults(tgt ctarget.Target) []compiler.TestRunnerResult {
	if tgt.Triple == "linux-x86" {
		results, err := runX86ABISuite()
		if err != nil {
			return []compiler.TestRunnerResult{
				targetSuiteResult(0, "tetra:x86-abi", "x86 ABI suite", 1, err),
			}
		}
		return results
	}
	if tgt.Triple == "linux-x64" {
		results, err := runX64ABISuite()
		if err != nil {
			return []compiler.TestRunnerResult{
				targetSuiteResult(0, "tetra:x64-abi", "x64 ABI suite", 1, err),
			}
		}
		return results
	}
	if tgt.Triple == "linux-x32" {
		results, err := runX32ABISuite()
		if err != nil {
			return []compiler.TestRunnerResult{
				targetSuiteResult(0, "tetra:x32-abi", "x32 ABI suite", 1, err),
			}
		}
		return results
	}
	checks, err := compiler.RunTargetABIChecks(tgt.Triple)
	if err != nil {
		return []compiler.TestRunnerResult{
			targetSuiteResult(
				0,
				fmt.Sprintf("tetra:%s-abi", tgt.Arch),
				tgt.Arch.String()+" ABI suite",
				1,
				err,
			),
		}
	}
	return targetABICheckResults(tgt, checks)
}

func runAtomicStressSuiteResults(tgt ctarget.Target) []compiler.TestRunnerResult {
	checks, err := compiler.RunTargetAtomicStressChecks(tgt.Triple)
	if err != nil {
		return []compiler.TestRunnerResult{
			targetSuiteResult(
				0,
				fmt.Sprintf("tetra:%s-atomic-stress", tgt.Arch),
				tgt.Arch.String()+" atomic stress",
				1,
				err,
			),
		}
	}
	return targetAtomicStressCheckResults(tgt, checks)
}

func runFuzzSuiteResults(tgt ctarget.Target) []compiler.TestRunnerResult {
	checks, err := compiler.RunTargetFuzzChecks(tgt.Triple)
	if err != nil {
		return []compiler.TestRunnerResult{
			targetSuiteResult(
				0,
				fmt.Sprintf("tetra:%s-fuzz", tgt.Arch),
				tgt.Arch.String()+" fuzz",
				1,
				err,
			),
		}
	}
	return targetFuzzCheckResults(tgt, checks)
}

func unsupportedMatrixResult(
	filename string,
	name string,
	message string,
) compiler.TestRunnerResult {
	return targetSuiteResult(0, filename, name, 1, fmt.Errorf("%s", message))
}

func runTargetABISuite(
	targetName string,
	diagnostics string,
	reportFormat string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	tgt, ok := parseBuildTargetOrReport(targetName, diagnostics, stderr)
	if !ok {
		return 2
	}
	if tgt.Triple == "linux-x86" {
		results, err := runX86ABISuite()
		if err != nil {
			writeDiagnostic(stderr, diagnostics, err)
			return 1
		}
		return writeTargetSuiteReport(results, tgt.Triple, reportFormat, stdout, stderr)
	}
	if tgt.Triple == "linux-x64" {
		results, err := runX64ABISuite()
		if err != nil {
			writeDiagnostic(stderr, diagnostics, err)
			return 1
		}
		return writeTargetSuiteReport(results, tgt.Triple, reportFormat, stdout, stderr)
	}
	if tgt.Triple != "linux-x32" {
		checks, err := compiler.RunTargetABIChecks(tgt.Triple)
		if err != nil {
			writeDiagnostic(
				stderr,
				diagnostics,
				unsupportedTargetTestSuiteDiagnostic(tgt.Triple, true, false, false),
			)
			return 2
		}
		return writeTargetSuiteReport(
			targetABICheckResults(tgt, checks),
			tgt.Triple,
			reportFormat,
			stdout,
			stderr,
		)
	}
	results, err := runX32ABISuite()
	if err != nil {
		writeDiagnostic(stderr, diagnostics, err)
		return 1
	}
	return writeTargetSuiteReport(results, tgt.Triple, reportFormat, stdout, stderr)
}

func runTargetAtomicStressSuite(
	targetName string,
	diagnostics string,
	reportFormat string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	tgt, ok := parseBuildTargetOrReport(targetName, diagnostics, stderr)
	if !ok {
		return 2
	}
	checks, err := compiler.RunTargetAtomicStressChecks(tgt.Triple)
	if err != nil {
		writeDiagnostic(
			stderr,
			diagnostics,
			unsupportedTargetTestSuiteDiagnostic(tgt.Triple, false, true, false),
		)
		return 2
	}
	return writeTargetSuiteReport(
		targetAtomicStressCheckResults(tgt, checks),
		tgt.Triple,
		reportFormat,
		stdout,
		stderr,
	)
}

func runTargetFuzzSuite(
	targetName string,
	diagnostics string,
	reportFormat string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	tgt, ok := parseBuildTargetOrReport(targetName, diagnostics, stderr)
	if !ok {
		return 2
	}
	checks, err := compiler.RunTargetFuzzChecks(tgt.Triple)
	if err != nil {
		writeDiagnostic(
			stderr,
			diagnostics,
			unsupportedTargetTestSuiteDiagnostic(tgt.Triple, false, false, true),
		)
		return 2
	}
	return writeTargetSuiteReport(
		targetFuzzCheckResults(tgt, checks),
		tgt.Triple,
		reportFormat,
		stdout,
		stderr,
	)
}

func writeTargetSuiteReport(
	results []compiler.TestRunnerResult,
	target string,
	reportFormat string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	passed := 0
	for _, result := range results {
		if result.Passed {
			passed++
			if reportFormat == "text" {
				fmt.Fprintf(stdout, "PASS %s\n", result.Name)
			}
			continue
		}
		if reportFormat == "text" {
			if result.Error != "" {
				fmt.Fprintf(stdout, "FAIL %s (%s)\n", result.Name, result.Error)
			} else {
				fmt.Fprintf(stdout, "FAIL %s\n", result.Name)
			}
		}
	}
	if outputformat.Structured(reportFormat) {
		if err := outputformat.WriteStructured(
			stdout,
			reportFormat,
			compiler.NewTestRunnerReportForTarget(results, target),
		); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		fmt.Fprintf(stdout, "Tetra tests: %d/%d passed\n", passed, len(results))
	}
	if passed != len(results) {
		return 1
	}
	return 0
}

func runX32ABISuite() ([]compiler.TestRunnerResult, error) {
	tmpDir, err := os.MkdirTemp("", "tetra-x32-abi-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	tgt, err := ctarget.Parse("x32")
	if err != nil {
		return nil, err
	}
	checks, err := compiler.RunTargetABIChecks(tgt.Triple)
	if err != nil {
		return nil, err
	}
	results := targetABICheckResults(tgt, checks)
	cases := []struct {
		name string
		run  func(string) error
	}{
		{name: "x32 object ABI smoke", run: runX32ObjectABISmoke},
		{name: "x32 atomic ABI object", run: runX32AtomicABIObject},
		{name: "x32 executable matrix smoke", run: runX32ExecutableMatrixSmoke},
	}
	for i, tc := range cases {
		start := time.Now()
		err := tc.run(tmpDir)
		results = append(
			results,
			targetSuiteResult(
				len(checks)+i,
				"tetra:x32-abi",
				tc.name,
				elapsedMillis(time.Since(start)),
				err,
			),
		)
	}
	return results, nil
}

func targetABICheckResults(
	tgt ctarget.Target,
	checks []compiler.ABICheck,
) []compiler.TestRunnerResult {
	filename := fmt.Sprintf("tetra:%s-abi", targetSuiteFilenameStem(tgt))
	results := make([]compiler.TestRunnerResult, 0, len(checks))
	for i, check := range checks {
		err := error(nil)
		if check.Error != "" {
			err = fmt.Errorf("%s", check.Error)
		}
		results = append(results, targetSuiteResult(i, filename, check.Name, 1, err))
	}
	return results
}

func targetAtomicStressCheckResults(
	tgt ctarget.Target,
	checks []compiler.AtomicStressCheck,
) []compiler.TestRunnerResult {
	filename := fmt.Sprintf("tetra:%s-atomic-stress", targetSuiteFilenameStem(tgt))
	results := make([]compiler.TestRunnerResult, 0, len(checks))
	for i, check := range checks {
		err := error(nil)
		if check.Error != "" {
			err = fmt.Errorf("%s", check.Error)
		}
		results = append(results, targetSuiteResult(i, filename, check.Name, 1, err))
	}
	return results
}

func targetFuzzCheckResults(
	tgt ctarget.Target,
	checks []compiler.FuzzCheck,
) []compiler.TestRunnerResult {
	filename := fmt.Sprintf("tetra:%s-fuzz", targetSuiteFilenameStem(tgt))
	results := make([]compiler.TestRunnerResult, 0, len(checks))
	for i, check := range checks {
		err := error(nil)
		if check.Error != "" {
			err = fmt.Errorf("%s", check.Error)
		}
		results = append(results, targetSuiteResult(i, filename, check.Name, 1, err))
	}
	return results
}

func targetSuiteFilenameStem(tgt ctarget.Target) string {
	switch tgt.Triple {
	case "linux-x86":
		return "x86"
	case "linux-x64":
		return "x64"
	case "linux-x32":
		return "x32"
	default:
		return tgt.Triple
	}
}

func targetSuiteResult(
	index int,
	filename string,
	name string,
	durationMS int64,
	err error,
) compiler.TestRunnerResult {
	result := compiler.TestRunnerResult{
		Name:         name,
		Filename:     filename,
		Index:        index,
		FunctionName: targetSuiteFunctionName(name),
		Passed:       err == nil,
		DurationMS:   durationMS,
	}
	if err != nil {
		result.ExitCode = 1
		result.Error = err.Error()
	}
	return result
}

func targetSuiteFunctionName(name string) string {
	replacer := strings.NewReplacer(" ", "_", "-", "_", "/", "_", ":", "_")
	return "__tetra_test_" + replacer.Replace(strings.ToLower(strings.TrimSpace(name)))
}

func runX86ABISuite() ([]compiler.TestRunnerResult, error) {
	tmpDir, err := os.MkdirTemp("", "tetra-x86-abi-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	tgt, err := ctarget.Parse("x86")
	if err != nil {
		return nil, err
	}
	checks, err := compiler.RunTargetABIChecks(tgt.Triple)
	if err != nil {
		return nil, err
	}
	results := targetABICheckResults(tgt, checks)
	cases := []struct {
		name string
		run  func(string) error
	}{
		{name: "x86 object ABI smoke", run: runX86ObjectABISmoke},
		{
			name: "x86 atomic ABI object",
			run:  func(string) error { return runAtomicABIObjectCheck("x86", "x86") },
		},
		{name: "x86 executable matrix smoke", run: runX86ExecutableMatrixSmoke},
	}
	for i, tc := range cases {
		start := time.Now()
		err := tc.run(tmpDir)
		results = append(
			results,
			targetSuiteResult(
				len(checks)+i,
				"tetra:x86-abi",
				tc.name,
				elapsedMillis(time.Since(start)),
				err,
			),
		)
	}
	return results, nil
}

func runX64ABISuite() ([]compiler.TestRunnerResult, error) {
	tmpDir, err := os.MkdirTemp("", "tetra-x64-abi-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	tgt, err := ctarget.Parse("x64")
	if err != nil {
		return nil, err
	}
	checks, err := compiler.RunTargetABIChecks(tgt.Triple)
	if err != nil {
		return nil, err
	}
	results := targetABICheckResults(tgt, checks)
	cases := []struct {
		name string
		run  func(string) error
	}{
		{name: "x64 object ABI smoke", run: runX64ObjectABISmoke},
		{
			name: "x64 atomic ABI object",
			run:  func(string) error { return runAtomicABIObjectCheck("x64", "x64") },
		},
		{name: "x64 executable matrix smoke", run: runX64ExecutableMatrixSmoke},
	}
	for i, tc := range cases {
		start := time.Now()
		err := tc.run(tmpDir)
		results = append(
			results,
			targetSuiteResult(
				len(checks)+i,
				"tetra:x64-abi",
				tc.name,
				elapsedMillis(time.Since(start)),
				err,
			),
		)
	}
	return results, nil
}

func runAtomicABIObjectCheck(targetName string, prefix string) error {
	checks, err := compiler.RunTargetAtomicStressChecks(targetName)
	if err != nil {
		return err
	}
	want := prefix + " atomic object matrix"
	for _, check := range checks {
		if check.Name != want {
			continue
		}
		if check.Error != "" {
			return fmt.Errorf("%s: %s", want, check.Error)
		}
		return nil
	}
	return fmt.Errorf("atomic object matrix check %q was not produced for %s", want, targetName)
}

func runX64ObjectABISmoke(tmpDir string) error {
	srcPath := filepath.Join(tmpDir, "x64_abi_smoke.tetra")
	outPath := filepath.Join(tmpDir, "x64_abi_smoke.tobj")
	src := tetraSource(
		`@export("ffi_say_i32")`,
		"fun say(): i32 uses io {",
		`  print("x64 abi\n")`,
		"  return 0",
		"}",
	)
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		return err
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x64",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		return err
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		return err
	}
	if obj.Target != "linux-x64" {
		return fmt.Errorf("target mismatch: got %q want linux-x64", obj.Target)
	}
	if !abiObjectHasSymbolSignature(obj, "ffi_say_i32", 0, 1) {
		return fmt.Errorf("object missing scalar exported ffi_say_i32 symbol: %#v", obj.Symbols)
	}
	if !containsMovEaxImm32(obj.Code, 1) || !bytes.Contains(obj.Code, []byte{0x0F, 0x05}) {
		return fmt.Errorf("missing linux-x64 write syscall in object code")
	}
	if containsMovEaxImm32(obj.Code, 0x40000001) {
		return fmt.Errorf("linux-x64 object emitted x32 write syscall number")
	}
	for _, reloc := range obj.Relocs {
		if reloc.Kind == compiler.RelocIATDisp32 {
			return fmt.Errorf(
				"linux-x64 object unexpectedly has Windows IAT reloc: %#v",
				obj.Relocs,
			)
		}
	}
	return nil
}

func runX64ExecutableMatrixSmoke(tmpDir string) error {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "control",
			src: tetraSource(
				"func add(a: Int, b: Int) -> Int:",
				"    return a + b",
				"",
				"func main() -> Int:",
				"    var i: Int = 0",
				"    var acc: Int = 0",
				"    while i < 3:",
				"        acc = acc + i",
				"        i = i + 1",
				"    return add(acc, 39)",
			),
		},
		{
			name: "aggregates",
			src: tetraSource(
				"struct Pair:",
				"    left: Int",
				"    right: Int",
				"",
				"enum Msg:",
				"    case value(Pair)",
				"    case empty",
				"",
				"func pick() -> Msg:",
				"    return Msg.value(Pair(left: 40, right: 2))",
				"",
				"func main() -> Int:",
				"    match pick():",
				"    case Msg.value(pair):",
				"        return pair.left + pair.right",
				"    case Msg.empty:",
				"        return 0",
			),
		},
		{
			name: "memory",
			src: tetraSource(
				"fun main(): i32 uses alloc, mem {",
				"  var bytes: []u8 = make_u8(2)",
				"  var words: []u16 = make_u16(2)",
				"  var flags: []bool = make_bool(1)",
				"  bytes[0] = 40",
				"  bytes[1] = 1",
				"  words[0] = bytes[0] + bytes[1]",
				"  flags[0] = true",
				"  if flags[0] {",
				"    return words[0] + 1",
				"  }",
				"  return 0",
				"}",
			),
		},
	}
	for _, tc := range cases {
		srcPath := filepath.Join(tmpDir, "x64_matrix_"+tc.name+".tetra")
		outPath := filepath.Join(tmpDir, "x64_matrix_"+tc.name)
		if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
			return err
		}
		if _, err := compiler.BuildFileWithStatsOpt(
			srcPath,
			outPath,
			"x64",
			compiler.BuildOptions{Jobs: 1},
		); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
		if err := validateX64Executable(outPath); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
	}
	return nil
}

func validateX64Executable(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 64 {
		return fmt.Errorf("x64 executable too small: %d bytes", len(data))
	}
	if string(data[:4]) != "\x7fELF" {
		return fmt.Errorf("x64 executable missing ELF magic: % x", data[:4])
	}
	if data[4] != 2 {
		return fmt.Errorf("x64 executable class = %d, want ELFCLASS64", data[4])
	}
	if machine := binary.LittleEndian.Uint16(data[18:20]); machine != 0x3e {
		return fmt.Errorf("x64 executable machine = %#x, want EM_X86_64", machine)
	}
	if !containsMovEaxImm32(data, 60) || !bytes.Contains(data, []byte{0x0F, 0x05}) {
		return fmt.Errorf("x64 executable missing x64 exit syscall")
	}
	if containsMovEaxImm32(data, 0x4000003c) {
		return fmt.Errorf("x64 executable emitted x32 exit syscall number")
	}
	if bytes.Contains(data, []byte{0xCD, 0x80}) {
		return fmt.Errorf("x64 executable emitted i386 int 0x80 syscall")
	}
	return nil
}

func runX86ObjectABISmoke(tmpDir string) error {
	srcPath := filepath.Join(tmpDir, "x86_abi_smoke.tetra")
	outPath := filepath.Join(tmpDir, "x86_abi_smoke.tobj")
	src := tetraSource(
		`@export("ffi_say_i32")`,
		"fun say(): i32 uses io {",
		`  print("x86 abi\n")`,
		"  return 0",
		"}",
	)
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		return err
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x86",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		return err
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		return err
	}
	if obj.Target != "linux-x86" {
		return fmt.Errorf("target mismatch: got %q want linux-x86", obj.Target)
	}
	if !abiObjectHasSymbolSignature(obj, "ffi_say_i32", 0, 1) {
		return fmt.Errorf("object missing scalar exported ffi_say_i32 symbol: %#v", obj.Symbols)
	}
	if !bytes.Contains(obj.Code, []byte{0xB8, 0x04, 0x00, 0x00, 0x00, 0xCD, 0x80}) {
		return fmt.Errorf("missing i386 write syscall in object code")
	}
	for _, reloc := range obj.Relocs {
		if reloc.Kind == compiler.RelocIATDisp32 {
			return fmt.Errorf(
				"linux-x86 object unexpectedly has Windows IAT reloc: %#v",
				obj.Relocs,
			)
		}
	}
	return nil
}

type executableMatrixCase struct {
	name string
	src  string
}

func tetraSource(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func x86FamilyExecutableMatrixCases() []executableMatrixCase {
	return []executableMatrixCase{
		{
			name: "recursion",
			src: tetraSource(
				"func fact(n: Int) -> Int:",
				"    if n <= 1:",
				"        return 1",
				"    return n * fact(n - 1)",
				"",
				"func main() -> Int:",
				"    return fact(5)",
			),
		},
		{
			name: "globals_strings",
			src: tetraSource(
				`val greeting: String = "hello"`,
				"var answer: Int = 1",
				"",
				"func main() -> Int:",
				`    let local: String = "abc"`,
				"    answer = greeting.len + local.len + 34",
				"    return answer",
			),
		},
		{
			name: "direct_callback",
			src: tetraSource(
				"func add1(x: Int) -> Int:",
				"    return x + 1",
				"",
				"func apply(cb: fn(Int) -> Int, x: Int) -> Int:",
				"    return cb(x)",
				"",
				"func main() -> Int:",
				"    return apply(add1, 41)",
			),
		},
		{
			name: "control",
			src: tetraSource(
				"func add(a: Int, b: Int) -> Int:",
				"    return a + b",
				"",
				"func main() -> Int:",
				"    var i: Int = 0",
				"    var acc: Int = 0",
				"    while i < 3:",
				"        acc = acc + i",
				"        i = i + 1",
				"    return add(acc, 39)",
			),
		},
		{
			name: "aggregates",
			src: tetraSource(
				"struct Pair:",
				"    left: Int",
				"    right: Int",
				"",
				"enum Msg:",
				"    case value(Pair)",
				"    case empty",
				"",
				"func pick() -> Msg:",
				"    return Msg.value(Pair(left: 40, right: 2))",
				"",
				"func main() -> Int:",
				"    match pick():",
				"    case Msg.value(pair):",
				"        return pair.left + pair.right",
				"    case Msg.empty:",
				"        return 0",
			),
		},
		{
			name: "memory",
			src: tetraSource(
				"fun main(): i32 uses alloc, mem {",
				"  var bytes: []u8 = make_u8(2)",
				"  var words: []u16 = make_u16(2)",
				"  var flags: []bool = make_bool(1)",
				"  bytes[0] = 40",
				"  bytes[1] = 1",
				"  words[0] = bytes[0] + bytes[1]",
				"  flags[0] = true",
				"  if flags[0] {",
				"    return words[0] + 1",
				"  }",
				"  return 0",
				"}",
			),
		},
		{
			name: "raw_memory",
			src: tetraSource(
				"func main() -> Int",
				"uses alloc, capability, mem:",
				"    unsafe:",
				"        let mem: cap.mem = core.cap_mem()",
				"        let p: ptr = core.alloc_bytes(16)",
				"        let stored: Int = core.store_i32(core.ptr_add(p, 4, mem), 42, mem)",
				"        let value: Int = core.load_i32(core.ptr_add(p, 4, mem), mem)",
				"        let stored_ptr: ptr = core.store_ptr(core.ptr_add(p, 8, mem), p, mem)",
				"        let loaded_ptr: ptr = core.load_ptr(core.ptr_add(p, 8, mem), mem)",
				"        if value == 42:",
				"            return 0",
				"    return 1",
			),
		},
		{
			name: "scoped_island",
			src: tetraSource(
				"fun main(): i32 uses alloc, islands, mem {",
				"  var out: i32 = 0",
				"  island(64) as isl {",
				"    var xs: []u16 = core.island_make_u16(isl, 2)",
				"    xs[0] = 40",
				"    xs[1] = 2",
				"    out = xs[0] + xs[1]",
				"  }",
				"  return out",
				"}",
			),
		},
		{
			name: "mmio",
			src: tetraSource(
				"func main() -> Int",
				"uses alloc, capability, io, mem, mmio:",
				"    unsafe:",
				"        let mem: cap.mem = core.cap_mem()",
				"        let io_cap: cap.io = core.cap_io()",
				"        let p: ptr = core.alloc_bytes(4)",
				"        let stored: Int = core.store_i32(p, 41, mem)",
				"        let written: Int = core.mmio_write_i32(p, 42, io_cap)",
				"        return core.mmio_read_i32(p, io_cap)",
				"    return 0",
			),
		},
	}
}

func runX86ExecutableMatrixSmoke(tmpDir string) error {
	for _, tc := range x86FamilyExecutableMatrixCases() {
		srcPath := filepath.Join(tmpDir, "x86_matrix_"+tc.name+".tetra")
		outPath := filepath.Join(tmpDir, "x86_matrix_"+tc.name)
		if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
			return err
		}
		if _, err := compiler.BuildFileWithStatsOpt(
			srcPath,
			outPath,
			"x86",
			compiler.BuildOptions{Jobs: 1},
		); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
		if err := validateX86Executable(outPath); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
	}
	return nil
}

func validateX86Executable(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 52 {
		return fmt.Errorf("x86 executable too small: %d bytes", len(data))
	}
	if string(data[:4]) != "\x7fELF" {
		return fmt.Errorf("x86 executable missing ELF magic: % x", data[:4])
	}
	if data[4] != 1 {
		return fmt.Errorf("x86 executable class = %d, want ELFCLASS32", data[4])
	}
	if machine := binary.LittleEndian.Uint16(data[18:20]); machine != 3 {
		return fmt.Errorf("x86 executable machine = %#x, want EM_386", machine)
	}
	if !bytes.Contains(data, []byte{0x89, 0xC3, 0xB8, 0x01, 0x00, 0x00, 0x00, 0xCD, 0x80}) {
		return fmt.Errorf("x86 executable missing i386 exit int 0x80 stub")
	}
	if containsMovEaxImm32(data, 60) {
		return fmt.Errorf("x86 executable emitted x64 exit syscall number")
	}
	return nil
}

func runX32ObjectABISmoke(tmpDir string) error {
	srcPath := filepath.Join(tmpDir, "x32_abi_smoke.tetra")
	outPath := filepath.Join(tmpDir, "x32_abi_smoke.tobj")
	src := tetraSource(
		`@export("ffi_say_i32")`,
		"fun say(): i32 uses io {",
		`  print("x32 abi\n")`,
		"  return 0",
		"}",
	)
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		return err
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x32",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		return err
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		return err
	}
	if obj.Target != "linux-x32" {
		return fmt.Errorf("target mismatch: got %q want linux-x32", obj.Target)
	}
	if !abiObjectHasSymbolSignature(obj, "ffi_say_i32", 0, 1) {
		return fmt.Errorf("object missing scalar exported ffi_say_i32 symbol: %#v", obj.Symbols)
	}
	if !containsMovEaxImm32(obj.Code, 0x40000001) {
		return fmt.Errorf("missing x32 write syscall number in object code")
	}
	if containsMovEaxImm32(obj.Code, 1) {
		return fmt.Errorf("linux-x32 object emitted plain x64 write syscall number")
	}
	for _, reloc := range obj.Relocs {
		if reloc.Kind == compiler.RelocIATDisp32 {
			return fmt.Errorf(
				"linux-x32 object unexpectedly has Windows IAT reloc: %#v",
				obj.Relocs,
			)
		}
	}
	return nil
}

func runX32AtomicABIObject(tmpDir string) error {
	srcPath := filepath.Join(tmpDir, "x32_atomic_abi.tetra")
	outPath := filepath.Join(tmpDir, "x32_atomic_abi.tobj")
	src := `
func atomic_probe() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.alloc_bytes(8)
        let loaded: i64 = core.atomic_load_i64_acquire(p, mem)
        let exchanged: i64 = core.atomic_exchange_i64_seq_cst(p, loaded, mem)
        let weak64: i64 = core.atomic_compare_exchange_weak_i64_seq_cst(p, loaded, exchanged, mem)
        var ignored_store: i64 = core.atomic_store_i64_release(p, weak64, mem)
        return core.atomic_compare_exchange_weak_i32_seq_cst(p, 0, 1, mem)
    return 0
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		return err
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"x32",
		compiler.BuildOptions{Emit: compiler.EmitLibrary},
	); err != nil {
		return err
	}
	obj, err := compiler.ReadObject(outPath)
	if err != nil {
		return err
	}
	if obj.Target != "linux-x32" {
		return fmt.Errorf("target mismatch: got %q want linux-x32", obj.Target)
	}
	if !abiObjectHasSymbol(obj, "atomic_probe") {
		return fmt.Errorf("object missing atomic_probe symbol: %#v", obj.Symbols)
	}
	if !bytes.Contains(obj.Code, []byte{0xF0, 0x4C, 0x0F, 0xB1, 0x07}) {
		return fmt.Errorf("missing qword weak-CAS codegen for i64 atomic on x32")
	}
	if !bytes.Contains(obj.Code, []byte{0xF0, 0x44, 0x0F, 0xB1, 0x07}) {
		return fmt.Errorf("missing dword weak-CAS codegen for i32 atomic on x32")
	}
	return nil
}

func runX32ExecutableMatrixSmoke(tmpDir string) error {
	for _, tc := range x86FamilyExecutableMatrixCases() {
		srcPath := filepath.Join(tmpDir, "x32_matrix_"+tc.name+".tetra")
		outPath := filepath.Join(tmpDir, "x32_matrix_"+tc.name)
		if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
			return err
		}
		if _, err := compiler.BuildFileWithStatsOpt(
			srcPath,
			outPath,
			"x32",
			compiler.BuildOptions{Jobs: 1},
		); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
		if err := validateX32Executable(outPath); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
	}
	return nil
}

func validateX32Executable(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 52 {
		return fmt.Errorf("x32 executable too small: %d bytes", len(data))
	}
	if string(data[:4]) != "\x7fELF" {
		return fmt.Errorf("x32 executable missing ELF magic: % x", data[:4])
	}
	if data[4] != 1 {
		return fmt.Errorf("x32 executable class = %d, want ELFCLASS32", data[4])
	}
	if machine := binary.LittleEndian.Uint16(data[18:20]); machine != 0x3e {
		return fmt.Errorf("x32 executable machine = %#x, want EM_X86_64", machine)
	}
	if !containsMovEaxImm32(data, 0x4000003c) {
		return fmt.Errorf("x32 executable missing x32 exit syscall number")
	}
	if containsMovEaxImm32(data, 60) {
		return fmt.Errorf("x32 executable emitted plain x64 exit syscall number")
	}
	if bytes.Contains(data, []byte{0xCD, 0x80}) {
		return fmt.Errorf("x32 executable emitted i386 int 0x80 syscall")
	}
	return nil
}

func abiObjectHasSymbol(obj *compiler.Object, name string) bool {
	if obj == nil {
		return false
	}
	for _, sym := range obj.Symbols {
		if strings.EqualFold(sym.Name, name) || sym.Name == name {
			return true
		}
	}
	return false
}

func abiObjectHasSymbolSignature(obj *compiler.Object, name string, params int, returns int) bool {
	if obj == nil {
		return false
	}
	for _, sym := range obj.Symbols {
		if !(strings.EqualFold(sym.Name, name) || sym.Name == name) {
			continue
		}
		return sym.HasSignature && sym.ParamSlots == params && sym.ReturnSlots == returns
	}
	return false
}

func containsMovEaxImm32(buf []byte, imm uint32) bool {
	for i := 0; i+5 <= len(buf); i++ {
		if buf[i] == 0xB8 && binary.LittleEndian.Uint32(buf[i+1:i+5]) == imm {
			return true
		}
	}
	return false
}

func elapsedMillis(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	ms := d.Milliseconds()
	if ms == 0 {
		return 1
	}
	return ms
}
