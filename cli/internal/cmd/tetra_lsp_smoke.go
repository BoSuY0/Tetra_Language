package cmd

import (
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/outputformat"
	"time"
)

// Smoke command and its case registry.

type smokeCaseReport struct {
	Name               string `json:"name"`
	SrcPath            string `json:"src_path"`
	OutPath            string `json:"out_path"`
	ExpectedExit       int    `json:"expected_exit"`
	Unsupported        bool   `json:"unsupported,omitempty"`
	ExpectedDiagnostic string `json:"expected_diagnostic,omitempty"`
	Diagnostic         string `json:"diagnostic,omitempty"`
	ActualExit         *int   `json:"actual_exit,omitempty"`
	Ran                bool   `json:"ran"`
	Pass               bool   `json:"pass"`
	Error              string `json:"error,omitempty"`
}

type islandsDebugScopeRow struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	CaseName string `json:"case_name,omitempty"`
	SrcPath  string `json:"src_path,omitempty"`
	Evidence string `json:"evidence"`
	Reason   string `json:"reason"`
}

type smokeReport struct {
	Timestamp         string                 `json:"timestamp"`
	Target            string                 `json:"target"`
	BuildOnly         bool                   `json:"build_only"`
	Runner            string                 `json:"runner,omitempty"`
	Host              string                 `json:"host"`
	Version           string                 `json:"version"`
	GitHead           string                 `json:"git_head,omitempty"`
	IslandsDebug      bool                   `json:"islands_debug"`
	IslandsDebugScope []islandsDebugScopeRow `json:"islands_debug_scope,omitempty"`
	Total             int                    `json:"total"`
	Passed            int                    `json:"passed"`
	Failed            int                    `json:"failed"`
	Cases             []smokeCaseReport      `json:"cases"`
}

type smokeCase struct {
	name               string
	srcPath            string
	expectedExit       int
	deterministicClock bool
	debugOnly          bool
	expectedDiagnostic string
}

type smokeListCase struct {
	Name               string `json:"name"`
	SrcPath            string `json:"src_path"`
	TargetGroup        string `json:"target_group"`
	ExpectedExit       int    `json:"expected_exit"`
	Unsupported        bool   `json:"unsupported,omitempty"`
	ExpectedDiagnostic string `json:"expected_diagnostic,omitempty"`
	DebugOnly          bool   `json:"debug_only,omitempty"`
}

type smokeExcludedExample struct {
	SrcPath string `json:"src_path"`
	Reason  string `json:"reason"`
}

type smokeListReport struct {
	Target           string                 `json:"target"`
	BuildOnly        bool                   `json:"build_only"`
	RunSupported     bool                   `json:"run_supported"`
	Total            int                    `json:"total"`
	IslandsDebug     bool                   `json:"islands_debug"`
	Cases            []smokeListCase        `json:"cases"`
	ExcludedExamples []smokeExcludedExample `json:"excluded_examples,omitempty"`
}

func (cli cliInvocation) runSmoke(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("smoke", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String(
		"target",
		defaultTarget(),
		"target triple ("+supportedTargetsHelp+")",
	)
	runBuilt := fs.Bool("run", true, "run built binaries when host matches target")
	reportPath := fs.String("report", "", "write smoke report")
	reportFormat := fs.String(
		"report-format",
		outputformat.JSON,
		"smoke report format: json, toon, or both",
	)
	listCases := fs.Bool("list", false, "list smoke cases without building")
	listFormat := fs.String(
		"format",
		outputformat.Text,
		"smoke list format: text, json, or toon",
	)
	islandsDebug := fs.Bool(
		"islands-debug",
		false,
		"enable islands debug runtime checks",
	)
	runtimeMode := fs.String(
		"runtime",
		"auto",
		"actors runtime: auto, selfhost, or builtin",
	)
	jobs := fs.Int("jobs", 1, "parallel module build jobs")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "smoke does not accept positional arguments")
		return 2
	}
	if *listCases {
		tgt, ok := parseBuildTargetOrReport(*target, "text", stderr)
		if !ok {
			return 2
		}
		return cli.writeSmokeList(
			stdout,
			stderr,
			smokeCasesForTarget(*islandsDebug, tgt),
			*islandsDebug,
			*listFormat,
			tgt,
		)
	}
	if *listFormat != "text" {
		fmt.Fprintln(stderr, "--format is only supported with --list")
		return 2
	}
	tgt, ok := parseBuildTargetOrReport(*target, "text", stderr)
	if !ok {
		return 2
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	tmpDir, err := os.MkdirTemp("", "tetra-smoke-*")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer os.RemoveAll(tmpDir)
	outputDir := tmpDir
	if tgt.Arch == ctarget.ArchWASM32 && *reportPath != "" {
		outputDir = smokeArtifactDir(*reportPath)
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}

	host := ""
	hostTriple, hostOK := hostTarget()
	if hostOK {
		host = hostTriple
	}
	cases := smokeCasesForTarget(*islandsDebug, tgt)
	shouldRun := *runBuilt && hostOK && hostTriple == tgt.Triple
	runWASI := false
	var wasiRunner wasiRunner
	runWeb := false
	var webRunner string
	if *runBuilt && tgt.Triple == "wasm32-wasi" {
		runner, err := cli.discoverWASIRunner(repoRoot)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		wasiRunner = runner
		runWASI = true
		shouldRun = true
	}
	if *runBuilt && tgt.Triple == "wasm32-web" {
		runner, err := cli.discoverWebRunner()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		webRunner = runner
		runWeb = true
		shouldRun = true
	}
	opt, err := buildOptions("exe", *runtimeMode, *islandsDebug, "", nil, *jobs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if tgt.Triple == "linux-x64" {
		opt.MemoryRuntimeV2 = true
	}
	report := smokeReport{
		Timestamp:    time.Now().UTC().Format(time.RFC3339),
		Target:       tgt.Triple,
		BuildOnly:    ctarget.IsBuildOnlyTarget(tgt.Triple),
		Runner:       runnerName(wasiRunner.Name, webRunner),
		Host:         host,
		Version:      compiler.Version(),
		GitHead:      gitHead(repoRoot),
		IslandsDebug: *islandsDebug,
	}
	for _, c := range cases {
		outPath := filepath.Join(outputDir, c.name+tgt.ExeExt)
		srcAbs := filepath.Join(repoRoot, filepath.FromSlash(c.srcPath))
		caseReport := smokeCaseReport{
			Name:               c.name,
			SrcPath:            c.srcPath,
			OutPath:            outPath,
			ExpectedExit:       c.expectedExit,
			Unsupported:        c.expectedDiagnostic != "",
			ExpectedDiagnostic: c.expectedDiagnostic,
		}
		caseOpt := opt
		caseOpt.DeterministicClock = c.deterministicClock
		if _, err := compiler.BuildFileWithStatsOpt(srcAbs, outPath, tgt.Triple, caseOpt); err != nil {
			if c.expectedDiagnostic != "" {
				caseReport.OutPath = ""
				caseReport.Diagnostic = err.Error()
				if strings.Contains(err.Error(), c.expectedDiagnostic) {
					caseReport.Pass = true
				} else {
					caseReport.Error = "build diagnostic mismatch: " + err.Error()
				}
				report.Cases = append(report.Cases, caseReport)
				continue
			}
			caseReport.Error = "build: " + err.Error()
			report.Cases = append(report.Cases, caseReport)
			continue
		}
		if c.expectedDiagnostic != "" {
			caseReport.Error = "build succeeded, want diagnostic containing " + c.expectedDiagnostic
			report.Cases = append(report.Cases, caseReport)
			continue
		}
		if shouldRun {
			caseReport.Ran = true
			var actual int
			if runWASI {
				actual, err = execWASMProgramWithRunner(
					outPath,
					wasiRunner,
					io.Discard,
					io.Discard,
				)
				if err != nil {
					caseReport.Error = "run: " + err.Error()
					caseReport.Pass = false
					report.Cases = append(report.Cases, caseReport)
					continue
				}
			} else if runWeb {
				actual, err = cli.execWebProgramWithBrowserRunner(outPath, webRunner, io.Discard, io.Discard)
				if err != nil {
					caseReport.Error = "run: " + err.Error()
					caseReport.Pass = false
					report.Cases = append(report.Cases, caseReport)
					continue
				}
			} else {
				actual = execProgram(outPath, io.Discard, io.Discard)
			}
			caseReport.ActualExit = &actual
			caseReport.Pass = actual == c.expectedExit
		} else {
			caseReport.Pass = true
		}
		report.Cases = append(report.Cases, caseReport)
	}

	if *islandsDebug {
		report.IslandsDebugScope = islandsDebugScopeRows(report.Cases)
	}
	passed := 0
	for _, c := range report.Cases {
		if c.Pass {
			passed++
		}
	}
	report.Total = len(report.Cases)
	report.Passed = passed
	report.Failed = report.Total - report.Passed
	fmt.Fprintf(
		stdout,
		"Smoke %s: %d/%d passed\n",
		tgt.Triple,
		passed,
		len(report.Cases),
	)
	if *reportPath != "" {
		if _, err := outputformat.WriteStructuredFiles(*reportPath, *reportFormat, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if passed != len(report.Cases) {
		return 1
	}
	return 0
}

func islandsDebugScopeRows(cases []smokeCaseReport) []islandsDebugScopeRow {
	overflow := islandsDebugScopeRow{
		Name:     "overflow_trap",
		Status:   "not_run_nonclaim",
		CaseName: "islands_overflow",
		SrcPath:  "examples/cli/memory/islands/islands_overflow.tetra",
		Evidence: "cases.islands_overflow: ran, pass, actual_exit and expected_exit",
		Reason:   "no live overflow exit was checked in this report",
	}
	for _, c := range cases {
		if c.Name != overflow.CaseName || !c.Ran || c.ActualExit == nil || c.Unsupported {
			continue
		}
		overflow.Status = "runtime_check_failed"
		overflow.Reason = "the live overflow case did not reach its expected fatal exit"
		if c.Pass && *c.ActualExit == 70 && c.ExpectedExit == 70 {
			overflow.Status = "live_trap"
			overflow.Reason = "the native overflow case exited 70; diagnostic text is not checked here"
		}
	}
	return []islandsDebugScopeRow{
		overflow,
		{
			Name:     "double_free",
			Status:   "static_only_nonclaim",
			CaseName: "islands_double_free",
			SrcPath:  "examples/cli/memory/islands/islands_double_free.tetra",
			Evidence: ("compiler/tests/runtime/resource_finalization_test.go; compiler/" +
				"compiler_suite_test.go; compiler/codegen/backend/x64abi/abi_test.go"),
			Reason: ("static semantics reject double-free before runtime; backend " +
				"freed-marker trap is covered, but no live double-free bypass is claimed"),
		},
		{
			Name:   "use_after_free",
			Status: "static_only_nonclaim",
			Evidence: ("compiler/ir/validation/validation_test.go; compiler/tests/" +
				"runtime/resource_finalization_test.go"),
			Reason: ("static validation rejects island use-after-free before runtime; " +
				"no live UAF sanitizer row is claimed"),
		},
		{
			Name:   "stale_epoch",
			Status: "static_only_nonclaim",
			Evidence: ("compiler/tests/runtime/resource_finalization_test.go; compiler/" +
				"internal/islandkernel/kernel_test.go; compiler/internal/memoryfacts_" +
				"test/report_test.go"),
			Reason: ("reset/stale-epoch misuse is covered by static/kernel/report " +
				"validators; no live stale-epoch sanitizer row is claimed"),
		},
		{
			Name:   "wrong_island",
			Status: "static_only_nonclaim",
			Evidence: ("compiler/runtime/islandkernel/kernel_test.go; tools/validators/" +
				"islandproof/proof_test.go"),
			Reason: ("wrong-island proof/report misuse is covered by static verifier " +
				"evidence; no live wrong-island sanitizer row is claimed"),
		},
	}
}

func runnerName(names ...string) string {
	for _, name := range names {
		if name != "" {
			return name
		}
	}
	return ""
}

func smokeArtifactDir(reportPath string) string {
	base := filepath.Base(reportPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" || stem == "." {
		stem = "smoke"
	}
	return filepath.Join(filepath.Dir(reportPath), stem+"-artifacts")
}

func (cli cliInvocation) writeSmokeList(
	stdout io.Writer,
	stderr io.Writer,
	cases []smokeCase,
	islandsDebug bool,
	format string,
	tgt ctarget.Target,
) int {
	host, hostOK := hostTarget()
	runSupported, _, _ := cli.targetRunSupport(tgt, host, hostOK)
	report := smokeListReport{
		Target:       tgt.Triple,
		BuildOnly:    ctarget.IsBuildOnlyTarget(tgt.Triple),
		RunSupported: runSupported,
		Total:        len(cases),
		IslandsDebug: islandsDebug,
		Cases:        make([]smokeListCase, 0, len(cases)),
	}
	for _, c := range cases {
		report.Cases = append(report.Cases, smokeListCase{
			Name:               c.name,
			SrcPath:            c.srcPath,
			TargetGroup:        smokeTargetGroup(tgt.Triple),
			ExpectedExit:       c.expectedExit,
			Unsupported:        c.expectedDiagnostic != "",
			ExpectedDiagnostic: c.expectedDiagnostic,
			DebugOnly:          c.debugOnly,
		})
	}
	if repoRoot, err := findRepoRoot(); err == nil {
		report.ExcludedExamples = smokeExampleExclusions(repoRoot, cases, tgt)
	}
	switch format {
	case "", "text":
		for _, c := range report.Cases {
			if c.DebugOnly {
				fmt.Fprintf(
					stdout,
					"%s %s exit=%d debug-only\n",
					c.Name,
					c.SrcPath,
					c.ExpectedExit,
				)
			} else {
				fmt.Fprintf(stdout, "%s %s exit=%d\n", c.Name, c.SrcPath, c.ExpectedExit)
			}
		}
		return 0
	case outputformat.JSON, outputformat.TOON:
		if err := outputformat.WriteStructured(stdout, format, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

func smokeExampleExclusions(
	repoRoot string,
	cases []smokeCase,
	tgt ctarget.Target,
) []smokeExcludedExample {
	covered := map[string]bool{}
	for _, c := range cases {
		covered[filepath.ToSlash(filepath.Clean(c.srcPath))] = true
	}

	examplesRoot := filepath.Join(repoRoot, "examples")
	var out []smokeExcludedExample
	walkErr := filepath.WalkDir(
		examplesRoot,
		func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !compiler.IsSourceFile(path) {
				return nil
			}
			rel, err := filepath.Rel(examplesRoot, path)
			if err != nil {
				return nil
			}
			srcPath := "examples/" + filepath.ToSlash(rel)
			if covered[srcPath] {
				return nil
			}
			out = append(out, smokeExcludedExample{
				SrcPath: srcPath,
				Reason:  fmt.Sprintf("not part of %s smoke profile", tgt.Triple),
			})
			return nil
		},
	)
	if walkErr != nil && len(out) == 0 {
		return out
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SrcPath < out[j].SrcPath })
	return out
}

func smokeTargetGroup(target string) string {
	if target == "wasm32-wasi" || target == "wasm32-web" {
		return "wasm"
	}
	return "native"
}

// ---- smoke_registry.go ----

type smokeSourceSet string

const (
	smokeSourceSetNative            smokeSourceSet = "native"
	smokeSourceSetWasmBuildOnly     smokeSourceSet = "wasm-build-only"
	smokeSourceSetWasmWASIBuildOnly smokeSourceSet = "wasm-wasi-build-only"
)

//go:embed smoke.list
var smokeData string

// The native compiler reads the same ordered lists, including timing and
// negative cases. Keep platform-specific diagnostics in each backend.
var smokeCaseRegistry = smokeRegistry(smokeData)

func smokeRegistry(raw string) map[smokeSourceSet][]smokeCase {
	fields := strings.Fields(raw)
	registry := make(map[smokeSourceSet][]smokeCase)
	if len(fields) == 0 || len(fields)%5 != 0 {
		panic("invalid smoke registry")
	}
	for len(fields) != 0 {
		set := smokeSourceSet(fields[0])
		switch set {
		case smokeSourceSetNative, smokeSourceSetWasmBuildOnly, smokeSourceSetWasmWASIBuildOnly:
		default:
			panic("invalid smoke source set")
		}
		exit, err := strconv.Atoi(fields[2])
		if err != nil || exit < 0 || exit > 255 {
			panic("invalid expected smoke exit")
		}
		c := smokeCase{name: fields[1], srcPath: fields[4], expectedExit: exit}
		switch fields[3] {
		case "clock":
			c.deterministicClock = true
		case "actors":
			c.expectedDiagnostic = "runtime not supported on wasm32"
		case "normal":
		default:
			panic("invalid smoke property")
		}
		registry[set] = append(registry[set], c)
		fields = fields[5:]
	}
	return registry
}

func smokeRegistryCases(set smokeSourceSet) []smokeCase {
	cases := smokeCaseRegistry[set]
	out := make([]smokeCase, len(cases))
	copy(out, cases)
	return out
}

func smokeCases(islandsDebug bool) []smokeCase {
	return smokeRegistryCases(smokeSourceSetNative)
}

func smokeCasesForTarget(islandsDebug bool, tgt ctarget.Target) []smokeCase {
	if tgt.Triple == "wasm32-wasi" {
		return smokeCasesWithTargetDiagnostics(
			smokeRegistryCases(smokeSourceSetWasmWASIBuildOnly),
			tgt,
		)
	}
	if tgt.Triple == "wasm32-web" {
		return smokeCasesWithTargetDiagnostics(
			smokeRegistryCases(smokeSourceSetWasmBuildOnly),
			tgt,
		)
	}
	return smokeCasesWithTargetDiagnostics(smokeCases(islandsDebug), tgt)
}

func smokeCasesWithTargetDiagnostics(cases []smokeCase, tgt ctarget.Target) []smokeCase {
	for i := range cases {
		if diagnostic := smokeExpectedTargetDiagnostic(cases[i].name, tgt); diagnostic != "" {
			cases[i].expectedDiagnostic = diagnostic
		}
	}
	return cases
}

func smokeExpectedTargetDiagnostic(name string, tgt ctarget.Target) string {
	callABIDiagnostic := "target \"" + tgt.Triple +
		"\" has no physical adapter for hidden Memory or owner-token CallABI v3"
	if tgt.Triple == "wasm32-wasi" {
		if name == "core_slices_smoke" {
			return callABIDiagnostic
		}
		return ""
	}
	if tgt.Triple == "wasm32-web" {
		switch name {
		case "core_slices_smoke", "surface_counter", "surface_text_input":
			return callABIDiagnostic
		default:
			return ""
		}
	}
	if tgt.Triple == "linux-x64" {
		return ""
	}
	if tgt.Triple != "macos-x64" && tgt.Triple != "windows-x64" {
		return ""
	}
	if name == "core_filesystem_smoke" {
		return "filesystem runtime not supported on " + tgt.Triple
	}
	switch name {
	case "async_smoke", "core_async_smoke":
		if tgt.Triple == "windows-x64" {
			return "main must not be async"
		}
	case "actor_sleep_pingpong", "task_smoke", "time_sleep_smoke",
		"task_sleep_deadline_smoke", "task_join_wait_smoke",
		"task_group_cancel_smoke", "task_group_lifecycle_smoke",
		"deadline_aware_waits_smoke", "wait_composition_smoke",
		"dogfood_actor_task":
		return "kernel memrt binding requires linux-x64"
	}
	if smokeCaseRequiresPhysicalCallABI(name) {
		return callABIDiagnostic
	}
	return ""
}

func smokeCaseRequiresPhysicalCallABI(name string) bool {
	switch name {
	case "islands_hello", "islands_i32", "islands_overflow",
		"mmio_smoke", "cap_mem_smoke", "memset_smoke",
		"flow_islands_smoke", "flow_unsafe_cap_mem_smoke",
		"for_collection_smoke", "for_collection_u8_smoke",
		"effects_mem_smoke", "core_memory_smoke", "core_slices_smoke",
		"core_io_smoke", "core_collections_smoke", "core_component_smoke",
		"core_serialization_smoke", "core_crypto_smoke",
		"core_capability_smoke", "surface_counter",
		"surface_text_input",
		"surface_migration_ui_web_smoke",
		"surface_migration_ui_native_shell_smoke",
		"surface_migration_dogfood_web_ui":
		return true
	default:
		return false
	}
}
