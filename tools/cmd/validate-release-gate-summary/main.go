package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var summaryPath string
	var reportDir string
	expectations := defaultReleaseGateSummaryExpectations()
	flag.StringVar(&summaryPath, "summary", "", "path to release_v0_3_0_gate summary.json")
	flag.StringVar(&reportDir, "report-dir", "", "report directory containing logs")
	flag.StringVar(
		&expectations.ReleaseVersion,
		"expected-version",
		expectations.ReleaseVersion,
		"expected release version",
	)
	flag.StringVar(
		&expectations.ReleaseArtifact,
		"expected-artifact",
		expectations.ReleaseArtifact,
		"expected release artifact",
	)
	flag.StringVar(
		&expectations.ReleaseGateCommand,
		"expected-command",
		expectations.ReleaseGateCommand,
		"expected release gate command",
	)
	flag.Parse()

	if summaryPath == "" {
		fmt.Fprintln(os.Stderr, "error: --summary is required")
		os.Exit(2)
	}
	if err := validateReleaseGateSummaryFileWithExpectations(
		summaryPath,
		reportDir,
		expectations,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
