package linelength

import (
	"fmt"
	"io"
)

func Run(args []string, stdout, stderr io.Writer, cwd string) int {
	opts, exitCode, ok := parseLineLengthOptions(args, stderr)
	if !ok {
		return exitCode
	}
	cfg := opts.Config

	if opts.CheckBaselineUpdatePath != "" {
		return runBaselineUpdateCheck(
			opts.CheckBaselineUpdatePath,
			opts.BaselinePath,
			stdout,
			stderr,
		)
	}

	if opts.ConvertBaselinePath != "" {
		return runBaselineConversion(
			opts.ConvertBaselinePath,
			opts.WriteBaselinePath,
			stdout,
			stderr,
		)
	}

	baseline, exitCode := loadLineBaseline(opts.BaselinePath, opts.Strict, stderr)
	if exitCode != 0 {
		return exitCode
	}

	if opts.ExplainTarget != "" {
		return runLineExplain(cwd, cfg, opts.ExplainTarget, baseline, opts.Strict, stdout, stderr)
	}

	scan, err := scanConfiguredLineLengths(cwd, cfg, opts.ChangedFrom)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if opts.WriteBaselinePath != "" {
		return writeLineBaselineMode(
			cfg,
			opts.WriteBaselinePath,
			opts.BaselineSchema,
			scan,
			stdout,
			stderr,
		)
	}

	report := buildLineReportFromScan(cfg, scan, baseline, opts.Strict)
	return emitLineReport(opts.Format, opts.Strict, report, baseline != nil, stdout, stderr)
}

func runBaselineUpdateCheck(
	previousPath string,
	candidatePath string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	previous, err := readBaseline(previousPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	candidate, err := readBaseline(candidatePath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	delta := compareBaselineUpdate(&previous, &candidate)
	if delta.CandidateAllowances > delta.PreviousAllowances {
		fmt.Fprintln(stderr, "line length baseline allowances cannot grow")
		printBaselineUpdateDelta(stderr, delta)
		return 1
	}
	fmt.Fprintln(stdout, "line length baseline update OK")
	printBaselineUpdateDelta(stdout, delta)
	return 0
}

func runBaselineConversion(
	convertBaselinePath string,
	writeBaselinePath string,
	stdout io.Writer,
	stderr io.Writer,
) int {
	converted, err := convertLegacyBaseline(convertBaselinePath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeBaseline(writeBaselinePath, converted); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(
		stdout,
		"converted line length baseline: %s -> %s (%d allowances)\n",
		convertBaselinePath,
		writeBaselinePath,
		baselineAllowanceCount(&converted),
	)
	return 0
}

func loadLineBaseline(
	baselinePath string,
	strict bool,
	stderr io.Writer,
) (*BaselineFile, int) {
	if baselinePath == "" {
		return nil, 0
	}
	loaded, err := readBaseline(baselinePath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, 1
	}
	if strict && baselineAllowanceCount(&loaded) > 0 {
		fmt.Fprintln(stderr, "strict mode does not allow baseline allowances")
		return nil, 1
	}
	return &loaded, 0
}

func runLineExplain(
	cwd string,
	cfg lineConfig,
	target string,
	baseline *BaselineFile,
	strict bool,
	stdout io.Writer,
	stderr io.Writer,
) int {
	explanation, err := explainLine(cwd, cfg, target, baseline, strict)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	printLineExplanation(stdout, explanation)
	if explanation.OK {
		return 0
	}
	return 1
}

func scanConfiguredLineLengths(
	cwd string,
	cfg lineConfig,
	changedFrom string,
) (lineScanResult, error) {
	var (
		violations         []lineViolation
		manualIgnores      int
		manualIgnoreIssues []manualIgnoreIssue
		err                error
	)
	if changedFrom != "" {
		violations, manualIgnores, manualIgnoreIssues, err = scanChangedLineLengths(
			cwd,
			cfg,
			changedFrom,
		)
	} else {
		violations, manualIgnores, manualIgnoreIssues, err = scanLineLengths(cwd, cfg)
	}
	return lineScanResult{
		Violations:         violations,
		ManualIgnores:      manualIgnores,
		ManualIgnoreIssues: manualIgnoreIssues,
	}, err
}

func writeLineBaselineMode(
	cfg lineConfig,
	writeBaselinePath string,
	baselineSchema string,
	scan lineScanResult,
	stdout io.Writer,
	stderr io.Writer,
) int {
	built := buildBaseline(cfg, scan.Violations, baselineSchema)
	if err := writeBaseline(writeBaselinePath, built); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(
		stdout,
		"wrote line length baseline: %s (%d allowances)\n",
		writeBaselinePath,
		baselineAllowanceCount(&built),
	)
	fmt.Fprintf(stdout, "manual ignores: %d\n", scan.ManualIgnores)
	return 0
}

func buildLineReportFromScan(
	cfg lineConfig,
	scan lineScanResult,
	baseline *BaselineFile,
	strict bool,
) lineReport {
	activeViolations := scan.Violations
	if baseline != nil && !strict {
		activeViolations = violationsAboveBaseline(scan.Violations, baseline)
	}
	return lineReport{
		OK: len(activeViolations) == 0 &&
			len(scan.ManualIgnoreIssues) == 0,
		Max:                cfg.Max,
		ManualIgnores:      scan.ManualIgnores,
		ManualIgnoreIssues: scan.ManualIgnoreIssues,
		Violations:         activeViolations,
		BaselineAllowances: baselineAllowanceCount(baseline),
	}
}
