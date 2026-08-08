package main

import (
	"fmt"
	"strings"
)

type surfaceClaimOptions struct {
	Root       string
	ReportDirs []string
	GitHead    string
}

type stringListFlag []string

func (f *stringListFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *stringListFlag) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("empty report-dir")
	}
	*f = append(*f, value)
	return nil
}

type surfaceClaimIssue struct {
	Path    string
	Line    int
	Rule    string
	Snippet string
}

type surfaceClaimClause struct {
	Text string
	Line int
}

type surfaceClaimEvidence struct {
	WindowsProductionTargetHost bool
	MacOSProductionTargetHost   bool
	MorphRenderedBeautySameHead bool
	MorphRenderedBeautyProduct  bool
	NativeSurfaceHostStrict     bool
}

var defaultSurfaceClaimScanPaths = []string{
	"README.md",
	"docs/spec",
	"docs/release",
	"docs/user",
	"docs/audits",
	"docs/design",
	"docs/backend",
	"docs/checklists",
	"docs/generated/manifest.json",
	"docs/generated/v1_0/manifest.json",
	"compiler/compiler_facade.go",
	"examples",
	"lib/core",
	"scripts/release/surface",
	"tools/validators/surface",
	"tools/cmd/validate-surface-runtime",
	"tools/cmd/validate-surface-release-state",
	"tools/cmd/validate-surface-block-report",
	"tools/cmd/validate-surface-block-examples",
	"tools/cmd/validate-surface-morph-report",
	"tools/cmd/validate-surface-morph-rendered-beauty",
}
