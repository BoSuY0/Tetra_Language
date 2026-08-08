package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	var reportPath string
	var islandsChecklist string
	var actorsChecklist string
	var validateOnly bool
	var format string

	flag.StringVar(&reportPath, "report", "", "path to tetra smoke structured report")
	flag.StringVar(
		&islandsChecklist,
		"islands-checklist",
		filepath.FromSlash("docs/checklists/islands_platform_smoke.md"),
		"path to islands platform checklist",
	)
	flag.StringVar(
		&actorsChecklist,
		"actors-checklist",
		filepath.FromSlash("docs/checklists/actors_platform_smoke.md"),
		"path to actors platform checklist",
	)
	flag.BoolVar(
		&validateOnly,
		"validate-only",
		false,
		"validate smoke report without updating checklists",
	)
	flag.StringVar(&format, "format", "auto", "report format: auto, json, or toon")
	flag.Parse()

	if reportPath == "" {
		fmt.Fprintln(os.Stderr, "error: --report is required")
		os.Exit(2)
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	report, err := parseSmokeReportFormat(raw, format)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := validateSmokeReport(report); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if validateOnly {
		return
	}
	if err := updateSmokeChecklists(report, islandsChecklist, actorsChecklist); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
