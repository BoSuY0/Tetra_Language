package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var options validateOptions
	var targets targetReportFlags
	var runners targetRunnerFlags
	flag.StringVar(
		&options.TargetsReport,
		"targets",
		"",
		"path to tetra targets --format=json report",
	)
	flag.StringVar(
		&options.BrutalReport,
		"brutal",
		"",
		("tetra test --all-targets --brutal --format=json or --" +
			"report=json report; required when all Linux native family targets are " +
			"provided"),
	)
	flag.StringVar(
		&options.ArtifactHashesManifest,
		"artifact-hashes",
		"",
		"path to artifact-hashes.json manifest for this Linux native evidence directory",
	)
	flag.Var(
		&targets,
		"target",
		"target evidence as TRIPLE:ABI_REPORT:ATOMIC_REPORT:FUZZ_REPORT; repeatable",
	)
	flag.Var(
		&runners,
		"runner",
		("runner evidence as TRIPLE:REPORT; repeatable; REPORT may be a " +
			"passing test report or no-host-fallback diagnostic for build-only " +
			"targets"),
	)
	flag.Parse()
	options.TargetReports = append(options.TargetReports, targets...)
	options.RunnerReports = append(options.RunnerReports, runners...)
	if err := validateLinuxNativeTargets(options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
