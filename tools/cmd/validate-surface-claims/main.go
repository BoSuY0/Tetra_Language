package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var opt surfaceClaimOptions
	var reportDirs stringListFlag
	flag.StringVar(&opt.Root, "root", ".", "repository root to scan")
	flag.Var(&reportDirs, "report-dir", "Surface report directory to scan; may be repeated")
	flag.Parse()
	opt.ReportDirs = []string(reportDirs)
	if err := validateSurfaceClaims(opt); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
