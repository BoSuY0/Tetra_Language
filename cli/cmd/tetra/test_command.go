package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/internal/outputformat"
	"time"
)

// ---- test_command.go ----

func (cli cliInvocation) runTest(args []string, stdout io.Writer, stderr io.Writer) int {
	return cli.runTestMode("test", args, stdout, stderr)
}

func (cli cliInvocation) runTestMode(mode string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(mode, flag.ContinueOnError)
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
	pattern := fs.String("run", "", "run only cases matching this regular expression")
	jobs := fs.Int("jobs", 1, "number of test processes to run in parallel (1-4)")
	timeout := fs.Duration("timeout", time.Minute, "maximum time per test process")
	nocapture := fs.Bool("nocapture", false, "show program output for passing tests too")
	benchmark, iterations := mode == "bench", 1
	if benchmark {
		fs.IntVar(&iterations, "iterations", 1000, "iterations per benchmark")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	filter, err := regexp.Compile(*pattern)
	if err != nil || *jobs < 1 || *jobs > 4 || *timeout <= 0 || iterations < 1 ||
		iterations > 1000000000 {
		if err == nil {
			err = fmt.Errorf("require --jobs 1-4, a positive --timeout and valid --iterations")
		}
		writeValidationDiagnostic(stderr, *diagnostics, err.Error())
		return 2
	}
	timeoutSet := false
	fs.Visit(func(f *flag.Flag) { timeoutSet = timeoutSet || f.Name == "timeout" })
	if benchmark && (*allTargets || *brutal || *abiSuite || *atomicStress || *fuzzSuite) {
		writeValidationDiagnostic(stderr, *diagnostics, "bench does not run target test suites")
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
	paths := cli.paths(fs.Args())
	explicitPaths := len(paths) > 0
	explicitTarget := testArgsIncludeTargetFlag(args)
	var projectCtx *cliProjectContext
	if len(paths) == 0 {
		ctx, err := discoverCLIProject(cli.path("."))
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if ctx != nil && ctx.Found {
			projectCtx = ctx
			paths = existingProjectSourcePaths(ctx)
		}
		if len(paths) == 0 {
			if !benchmark && explicitTarget && *pattern == "" && isRequiredTargetSuiteTriple(tgt.Triple) {
				return runTargetDefaultSuite(tgt, reportFormatValue, stdout, stderr)
			}
			paths = []string{cli.path(".")}
		}
	} else if len(paths) == 1 {
		resolved, _, ctx, err := cli.resolveCLIInput(paths[0])
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if ctx != nil && ctx.Found && isProjectReference(paths[0], ctx) {
			projectCtx = ctx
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
	if ctarget.IsBuildOnlyTarget(tgt.Triple) && !cli.canRunBuildOnlyNativeTargetOnHost(tgt) {
		reason := buildOnlyNativeRunUnsupportedReason(tgt)
		writeTargetRuntimeDiagnostic(
			stderr,
			*diagnostics,
			fmt.Sprintf("cannot run tests for target %s: %s", tgt.Triple, reason),
		)
		return 2
	}
	if !cli.canRunNativeExecutableTargetOnHost(tgt) {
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
	if !benchmark && *pattern == "" && !explicitPaths && explicitTarget && projectCtx == nil &&
		isRequiredTargetSuiteTriple(tgt.Triple) {
		return runTargetDefaultSuite(tgt, reportFormatValue, stdout, stderr)
	}
	if err := validateDiscoveredProjectLock(projectCtx, tgt.Triple); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	files, err := collectTetraFiles(paths)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	opt := packageTestOptions{
		target: tgt, filter: filter, jobs: *jobs, timeout: *timeout,
		nocapture: *nocapture, bench: benchmark, iterations: iterations,
		textReport: reportFormatValue == "text", useLegacy: !timeoutSet,
	}
	packages, err := planPackageTests(files, projectCtx, opt)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	passed := 0
	var results []compiler.TestRunnerResult
	for _, pkg := range packages {
		values, err := cli.executeTestPackage(pkg, opt, stdout, stderr)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		results = append(results, values...)
		for _, value := range values {
			if value.Passed {
				passed++
			}
		}
	}
	total := len(results)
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

// runX32AtomicABIObject checks the x32 object itself rather than reusing the
// shared atomic object matrix result. x32 mixes 64-bit registers with 32-bit
// pointers, so the qword and dword lock-cmpxchg encodings are the part worth
// pinning: a regression there reads as a plain width mistake in the object.
func runX32AtomicABIObject(tmpDir string) error {
	srcPath := filepath.Join(tmpDir, "x32_atomic_abi.tetra")
	outPath := filepath.Join(tmpDir, "x32_atomic_abi.tobj")
	src := `
func atomic_probe() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(8)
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

// runExecutableMatrixSmoke builds every matrix case the target can lower and
// checks the image it produced. A target that can lower nothing is a mistake in
// the case table, not a pass.
func runExecutableMatrixSmoke(
	tmpDir string,
	target string,
	validate func(string) error,
) error {
	built := 0
	for _, tc := range executableMatrixCases() {
		if !tc.runsOn(target) {
			continue
		}
		stem := target + "_matrix_" + tc.name
		srcPath := filepath.Join(tmpDir, stem+".tetra")
		outPath := filepath.Join(tmpDir, stem)
		if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
			return err
		}
		if _, err := compiler.BuildFileWithStatsOpt(
			srcPath,
			outPath,
			target,
			compiler.BuildOptions{Jobs: 1},
		); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
		if err := validate(outPath); err != nil {
			return fmt.Errorf("%s: %w", tc.name, err)
		}
		built++
	}
	if built == 0 {
		return fmt.Errorf("no executable matrix case runs on %s", target)
	}
	return nil
}

func runX64ExecutableMatrixSmoke(tmpDir string) error {
	return runExecutableMatrixSmoke(tmpDir, "x64", validateX64Executable)
}

func runX86ExecutableMatrixSmoke(tmpDir string) error {
	return runExecutableMatrixSmoke(tmpDir, "x86", validateX86Executable)
}

func runX32ExecutableMatrixSmoke(tmpDir string) error {
	return runExecutableMatrixSmoke(tmpDir, "x32", validateX32Executable)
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
	// targets names the build targets that can lower this case today. A case
	// with no targets is parked: it is written against a surface this tree
	// does not expose, and the comment on the case says which.
	targets []string
}

func (c executableMatrixCase) runsOn(target string) bool {
	for _, candidate := range c.targets {
		if candidate == target {
			return true
		}
	}
	return false
}

func tetraSource(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func executableMatrixCases() []executableMatrixCase {
	return []executableMatrixCase{
		{
			name:    "recursion",
			targets: []string{"x86", "x32", "x64"},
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
			name:    "globals_strings",
			targets: []string{"x86", "x32", "x64"},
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
			name:    "direct_callback",
			targets: []string{"x86", "x32", "x64"},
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
			name:    "control",
			targets: []string{"x86", "x32", "x64"},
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
			name:    "aggregates",
			targets: []string{"x86", "x32", "x64"},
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
			// Hidden Memory needs the owner-token CallABI v3 physical
			// adapter, which only linux-x64 binds.
			name:    "memory",
			targets: []string{"x64"},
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
			// Parked: core.alloc_bytes is no longer a public builtin. The
			// raw allocation surface is core.__alloc_bytes_internal, which
			// is deliberately absent from the builtin manifest, so this case
			// has no target it can be written against today.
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
			// Parked: linux-x64 refuses island_new until its TD-004-I
			// physical binding is active (ISLANDV2001), and linux-x86 and
			// linux-x32 have no hidden Memory adapter at all.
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
			// Parked for the same reason as raw_memory.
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
