package cmd

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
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

var smokeCaseRegistry = map[smokeSourceSet][]smokeCase{
	smokeSourceSetNative: {
		{
			name:         "islands_hello",
			srcPath:      "examples/cli/memory/islands/islands_hello.tetra",
			expectedExit: 0,
		},
		{
			name:         "islands_i32",
			srcPath:      "examples/cli/memory/islands/islands_i32.tetra",
			expectedExit: 55,
		},
		{
			name:         "islands_overflow",
			srcPath:      "examples/cli/memory/islands/islands_overflow.tetra",
			expectedExit: 70,
		},
		{
			name:         "mmio_smoke",
			srcPath:      "examples/cli/memory/raw/mmio_smoke.tetra",
			expectedExit: 123,
		},
		{
			name:         "cap_mem_smoke",
			srcPath:      "examples/cli/memory/raw/cap_mem_smoke.tetra",
			expectedExit: 77,
		},
		{
			name:         "memset_smoke",
			srcPath:      "examples/cli/memory/raw/memset_smoke.tetra",
			expectedExit: 88,
		},
		{
			name:         "actors_pingpong",
			srcPath:      "examples/actors/actors_pingpong.tetra",
			expectedExit: 0,
		},
		{
			name:               "actor_sleep_pingpong",
			srcPath:            "examples/actors/actor_sleep_pingpong.tetra",
			expectedExit:       0,
			deterministicClock: true,
		},
		{
			name:         "flow_hello",
			srcPath:      "examples/cli/flow/flow_hello.tetra",
			expectedExit: 0,
		},
		{
			name:         "flow_struct_smoke",
			srcPath:      "examples/cli/flow/flow_struct_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "flow_islands_smoke",
			srcPath:      "examples/cli/flow/flow_islands_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "flow_unsafe_cap_mem_smoke",
			srcPath:      "examples/cli/flow/flow_unsafe_cap_mem_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "ui_native_shell_smoke",
			srcPath:      "examples/apps/ui/ui_native_shell_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "bool_smoke",
			srcPath:      "examples/cli/smoke/scalars/bool_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "for_range_smoke",
			srcPath:      "examples/cli/smoke/control/for_range_smoke.tetra",
			expectedExit: 55,
		},
		{
			name:         "for_collection_smoke",
			srcPath:      "examples/cli/smoke/control/for_collection_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "for_collection_u8_smoke",
			srcPath:      "examples/cli/smoke/control/for_collection_u8_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "loop_control_smoke",
			srcPath:      "examples/cli/smoke/control/loop_control_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "complex_control_flow_smoke",
			srcPath:      "examples/cli/smoke/control/complex_control_flow_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "unary_not_smoke",
			srcPath:      "examples/cli/smoke/scalars/unary_not_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "const_smoke",
			srcPath:      "examples/cli/smoke/scalars/const_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "const_bool_smoke",
			srcPath:      "examples/cli/smoke/scalars/const_bool_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "local_const_smoke",
			srcPath:      "examples/cli/smoke/scalars/local_const_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "compound_assignment_smoke",
			srcPath:      "examples/cli/smoke/scalars/compound_assignment_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "else_if_smoke",
			srcPath:      "examples/cli/smoke/control/else_if_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "enum_match_smoke",
			srcPath:      "examples/cli/smoke/types/enum_match_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "enum_exhaustive_match_smoke",
			srcPath:      "examples/cli/smoke/types/enum_exhaustive_match_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "effects_io_smoke",
			srcPath:      "examples/cli/effects/effects_io_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "effects_mem_smoke",
			srcPath:      "examples/cli/effects/effects_mem_smoke.tetra",
			expectedExit: 17,
		},
		{
			name:         "effects_actors_smoke",
			srcPath:      "examples/cli/effects/effects_actors_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "optional_smoke",
			srcPath:      "examples/cli/smoke/types/optional_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "optional_match_smoke",
			srcPath:      "examples/cli/smoke/types/optional_match_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "optional_match_some_smoke",
			srcPath:      "examples/cli/smoke/types/optional_match_some_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "ownership_smoke",
			srcPath:      "examples/cli/memory/ownership/ownership_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "typed_errors_smoke",
			srcPath:      "examples/cli/smoke/errors/typed_errors_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "async_smoke",
			srcPath:      "examples/actors/async/async_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "task_smoke",
			srcPath:      "examples/actors/tasks/task_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "time_sleep_smoke",
			srcPath:      "examples/actors/async/time_sleep_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:               "task_sleep_deadline_smoke",
			srcPath:            "examples/actors/tasks/task_sleep_deadline_smoke.tetra",
			expectedExit:       0,
			deterministicClock: true,
		},
		{
			name:               "task_join_wait_smoke",
			srcPath:            "examples/actors/tasks/task_join_wait_smoke.tetra",
			expectedExit:       5,
			deterministicClock: true,
		},
		{
			name:               "task_group_cancel_smoke",
			srcPath:            "examples/actors/tasks/task_group_cancel_smoke.tetra",
			expectedExit:       1,
			deterministicClock: true,
		},
		{
			name:         "task_group_lifecycle_smoke",
			srcPath:      "examples/actors/tasks/task_group_lifecycle_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:               "deadline_aware_waits_smoke",
			srcPath:            "examples/actors/async/deadline_aware_waits_smoke.tetra",
			expectedExit:       0,
			deterministicClock: true,
		},
		{
			name:               "wait_composition_smoke",
			srcPath:            "examples/actors/async/wait_composition_smoke.tetra",
			expectedExit:       0,
			deterministicClock: true,
		},
		{
			name:         "core_math_smoke",
			srcPath:      "examples/cli/core/data/core_math_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_memory_smoke",
			srcPath:      "examples/cli/core/memory/core_memory_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_strings_smoke",
			srcPath:      "examples/cli/core/data/core_strings_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_slices_smoke",
			srcPath:      "examples/cli/core/data/core_slices_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_io_smoke",
			srcPath:      "examples/cli/core/platform/core_io_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_testing_smoke",
			srcPath:      "examples/cli/core/runtime/core_testing_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_collections_smoke",
			srcPath:      "examples/cli/core/data/core_collections_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_component_smoke",
			srcPath:      "examples/cli/core/surface/core_component_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_serialization_smoke",
			srcPath:      "examples/cli/core/data/core_serialization_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_filesystem_smoke",
			srcPath:      "examples/cli/core/platform/core_filesystem_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_networking_smoke",
			srcPath:      "examples/cli/core/platform/core_networking_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_async_smoke",
			srcPath:      "examples/actors/async/core_async_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_sync_smoke",
			srcPath:      "examples/cli/core/runtime/core_sync_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_time_smoke",
			srcPath:      "examples/cli/core/platform/core_time_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_crypto_smoke",
			srcPath:      "examples/cli/core/memory/core_crypto_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "core_capability_smoke",
			srcPath:      "examples/cli/core/memory/core_capability_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "extension_smoke",
			srcPath:      "examples/cli/smoke/language/extension_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "generic_smoke",
			srcPath:      "examples/cli/smoke/language/generic_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "protocol_impl_smoke",
			srcPath:      "examples/cli/smoke/language/protocol_impl_smoke.tetra",
			expectedExit: 42,
		},
		{
			name:         "surface_counter",
			srcPath:      "examples/apps/surface/runtime/surface_counter.tetra",
			expectedExit: 1,
		},
		{
			name:         "surface_text_input",
			srcPath:      "examples/apps/surface/runtime/surface_text_input.tetra",
			expectedExit: 42,
		},
		{
			name:         "surface_migration_ui_web_smoke",
			srcPath:      "examples/apps/surface/migration/surface_migration_ui_web_smoke.tetra",
			expectedExit: 26,
		},
		{
			name:         "surface_migration_ui_native_shell_smoke",
			srcPath:      "examples/apps/surface/migration/surface_migration_ui_native_shell_smoke.tetra",
			expectedExit: 27,
		},
		{
			name:         "surface_migration_dogfood_web_ui",
			srcPath:      "examples/apps/surface/migration/surface_migration_dogfood_web_ui.tetra",
			expectedExit: 43,
		},
		{
			name:         "dogfood_cli",
			srcPath:      "examples/cli/projects/dogfood_cli/src/main.tetra",
			expectedExit: 0,
		},
		{
			name:         "dogfood_actor_task",
			srcPath:      "examples/cli/projects/dogfood_actor_task/src/main.tetra",
			expectedExit: 0,
		},
	},
	smokeSourceSetWasmBuildOnly: {
		{
			name:         "legacy_hello",
			srcPath:      "examples/cli/smoke/basic/hello.tetra",
			expectedExit: 0,
		},
		{
			name:         "effects_io_smoke",
			srcPath:      "examples/cli/effects/effects_io_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "ui_web_smoke",
			srcPath:      "examples/apps/ui/ui_web_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "core_slices_smoke",
			srcPath:      "examples/cli/core/data/core_slices_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_globals_smoke",
			srcPath:      "examples/apps/wasm/wasm_globals_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "surface_counter",
			srcPath:      "examples/apps/surface/runtime/surface_counter.tetra",
			expectedExit: 1,
		},
		{
			name:         "surface_text_input",
			srcPath:      "examples/apps/surface/runtime/surface_text_input.tetra",
			expectedExit: 42,
		},
		{
			name:         "wasm_multi_return_2_smoke",
			srcPath:      "examples/apps/wasm/wasm_multi_return_2_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_multi_return_3_smoke",
			srcPath:      "examples/apps/wasm/wasm_multi_return_3_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_multi_return_4_smoke",
			srcPath:      "examples/apps/wasm/wasm_multi_return_4_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "dogfood_wasi",
			srcPath:      "examples/cli/projects/dogfood_wasi/src/main.tetra",
			expectedExit: 0,
		},
		{
			name:         "dogfood_web_ui",
			srcPath:      "examples/cli/projects/dogfood_web_ui/src/main.tetra",
			expectedExit: 0,
		},
		{
			name:               "time_sleep_smoke",
			srcPath:            "examples/actors/async/time_sleep_smoke.tetra",
			expectedExit:       0,
			expectedDiagnostic: "runtime not supported on wasm32",
		},
		{
			name:               "task_smoke",
			srcPath:            "examples/actors/tasks/task_smoke.tetra",
			expectedExit:       42,
			expectedDiagnostic: "runtime not supported on wasm32",
		},
		{
			name:               "actors_pingpong",
			srcPath:            "examples/actors/actors_pingpong.tetra",
			expectedExit:       0,
			expectedDiagnostic: "runtime not supported on wasm32",
		},
	},
	smokeSourceSetWasmWASIBuildOnly: {
		{
			name:         "legacy_hello",
			srcPath:      "examples/cli/smoke/basic/hello.tetra",
			expectedExit: 0,
		},
		{
			name:         "effects_io_smoke",
			srcPath:      "examples/cli/effects/effects_io_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "ui_web_smoke",
			srcPath:      "examples/apps/ui/ui_web_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "core_slices_smoke",
			srcPath:      "examples/cli/core/data/core_slices_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_globals_smoke",
			srcPath:      "examples/apps/wasm/wasm_globals_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_multi_return_2_smoke",
			srcPath:      "examples/apps/wasm/wasm_multi_return_2_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_multi_return_3_smoke",
			srcPath:      "examples/apps/wasm/wasm_multi_return_3_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "wasm_multi_return_4_smoke",
			srcPath:      "examples/apps/wasm/wasm_multi_return_4_smoke.tetra",
			expectedExit: 0,
		},
		{
			name:         "dogfood_wasi",
			srcPath:      "examples/cli/projects/dogfood_wasi/src/main.tetra",
			expectedExit: 0,
		},
		{
			name:         "dogfood_web_ui",
			srcPath:      "examples/cli/projects/dogfood_web_ui/src/main.tetra",
			expectedExit: 0,
		},
		{
			name:               "time_sleep_smoke",
			srcPath:            "examples/actors/async/time_sleep_smoke.tetra",
			expectedExit:       0,
			expectedDiagnostic: "runtime not supported on wasm32",
		},
		{
			name:               "task_smoke",
			srcPath:            "examples/actors/tasks/task_smoke.tetra",
			expectedExit:       42,
			expectedDiagnostic: "runtime not supported on wasm32",
		},
		{
			name:               "actors_pingpong",
			srcPath:            "examples/actors/actors_pingpong.tetra",
			expectedExit:       0,
			expectedDiagnostic: "runtime not supported on wasm32",
		},
	},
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
