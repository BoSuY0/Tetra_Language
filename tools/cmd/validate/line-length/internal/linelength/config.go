package linelength

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"tetra_language/tools/internal/repohealth"
)

var defaultRoots = []string{
	"compiler",
	"cli",
	"tools",
	"lib",
	"examples",
	"docs",
	"scripts",
	".github",
}

var defaultExtensions = []string{
	".go",
	".tetra",
	".sh",
	".js",
	".mjs",
	".ts",
	".md",
	".yml",
	".yaml",
	".json",
	".toml",
}

var defaultExcludeDirs = []string{
	".git",
	".cache",
	".tetra_cache",
	"graphify-out",
	"node_modules",
	"vendor",
	"reports",
	"dumps",
}

var defaultExcludePaths = []string{
	"docs/baselines",
	"docs/generated",
	"docs/release/production/data",
	"docs/release/v0_3/data",
	"docs/release/v0_4/data",
	"tools/cmd/validate/line-length/baseline.json",
}

var defaultSkipSuffixes = []string{
	".lock",
	".sum",
	".min.js",
	".map",
	".svg",
	".png",
	".jpg",
	".wasm",
	".tar.gz",
	"_report.json",
	"-prompt.md",
}

type lineConfig struct {
	Max                  int
	Roots                []string
	Extensions           map[string]bool
	ExcludeDirs          map[string]bool
	ExcludePaths         []string
	SkipSuffixes         []string
	IgnoreMarkdownFences bool
}

type lineViolation struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Length   int    `json:"length"`
	Max      int    `json:"max"`
	LineHash string `json:"line_hash"`
}

type manualIgnoreIssue struct {
	Path     string   `json:"path"`
	Line     int      `json:"line"`
	Problems []string `json:"problems"`
}

type lineReport struct {
	OK                 bool                `json:"ok"`
	Max                int                 `json:"max"`
	ManualIgnores      int                 `json:"manual_ignores"`
	ManualIgnoreIssues []manualIgnoreIssue `json:"manual_ignore_issues,omitempty"`
	BaselineAllowances int                 `json:"baseline_allowances,omitempty"`
	Violations         []lineViolation     `json:"violations"`
}

type lineExplanation struct {
	OK       bool
	Path     string
	Line     int
	Length   int
	Max      int
	LineHash string
	Status   string
	Reasons  []string
	Problems []string
}

type repeatedFlag []string

type lineLengthFlagValues struct {
	Roots                   repeatedFlag
	RootsCSV                string
	Max                     int
	Extensions              string
	BaselinePath            string
	WriteBaselinePath       string
	ConvertBaselinePath     string
	CheckBaselineUpdatePath string
	BaselineSchema          string
	ChangedFrom             string
	ExplainTarget           string
	Format                  string
	Strict                  bool
	Ratchet                 bool
}

type lineLengthOptions struct {
	Config                  lineConfig
	BaselinePath            string
	WriteBaselinePath       string
	ConvertBaselinePath     string
	CheckBaselineUpdatePath string
	BaselineSchema          string
	ChangedFrom             string
	ExplainTarget           string
	Format                  string
	Strict                  bool
}

type lineScanResult struct {
	Violations         []lineViolation
	ManualIgnores      int
	ManualIgnoreIssues []manualIgnoreIssue
}

func parseLineLengthOptions(args []string, stderr io.Writer) (lineLengthOptions, int, bool) {
	flags := flag.NewFlagSet("validate-line-length", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var values lineLengthFlagValues
	bindLineLengthFlags(flags, &values)
	if err := flags.Parse(args); err != nil {
		return lineLengthOptions{}, 2, false
	}
	if err := validateLineLengthFlagValues(values); err != nil {
		fmt.Fprintln(stderr, err)
		return lineLengthOptions{}, 2, false
	}
	opts := lineLengthOptions{
		Config:                  buildLineConfig(values),
		BaselinePath:            values.BaselinePath,
		WriteBaselinePath:       values.WriteBaselinePath,
		ConvertBaselinePath:     values.ConvertBaselinePath,
		CheckBaselineUpdatePath: values.CheckBaselineUpdatePath,
		BaselineSchema:          values.BaselineSchema,
		ChangedFrom:             values.ChangedFrom,
		ExplainTarget:           values.ExplainTarget,
		Format:                  values.Format,
		Strict:                  values.Strict,
	}
	if err := validateLineLengthConfig(opts.Config); err != nil {
		fmt.Fprintln(stderr, err)
		return lineLengthOptions{}, 2, false
	}
	return opts, 0, true
}

func bindLineLengthFlags(flags *flag.FlagSet, values *lineLengthFlagValues) {
	flags.Var(&values.Roots, "root", "root to scan; repeatable")
	flags.StringVar(&values.RootsCSV, "roots", "", "comma-separated roots to scan")
	flags.IntVar(&values.Max, "max", 100, "maximum visible characters per line")
	flags.StringVar(
		&values.Extensions,
		"extensions",
		strings.Join(defaultExtensions, ","),
		"comma-separated extensions to scan",
	)
	flags.StringVar(&values.BaselinePath, "baseline", "", "optional baseline JSON")
	flags.StringVar(&values.WriteBaselinePath, "write-baseline", "", "write baseline JSON")
	flags.StringVar(
		&values.ConvertBaselinePath,
		"convert-baseline",
		"",
		"convert an existing v1 baseline JSON to compact v2",
	)
	flags.StringVar(
		&values.CheckBaselineUpdatePath,
		"check-baseline-update",
		"",
		"compare a previous baseline JSON with --baseline and reject allowance growth",
	)
	flags.StringVar(
		&values.BaselineSchema,
		"baseline-schema",
		"v1",
		"baseline schema when writing: v1 or v2",
	)
	flags.StringVar(&values.ChangedFrom, "changed-from", "", "git ref for changed-content mode")
	flags.StringVar(&values.ExplainTarget, "explain", "", "explain why path:line passes or fails")
	flags.StringVar(&values.Format, "format", "text", "output format: text or json")
	flags.BoolVar(&values.Strict, "strict", false, "reject all baseline allowances")
	flags.BoolVar(&values.Ratchet, "ratchet", false, "require a baseline and reject new debt")
}

func validateLineLengthFlagValues(values lineLengthFlagValues) error {
	if values.Max < 1 {
		return fmt.Errorf("error: --max must be positive")
	}
	if values.Format != "text" && values.Format != "json" {
		return fmt.Errorf("error: --format must be text or json")
	}
	if values.ExplainTarget != "" && values.Format != "text" {
		return fmt.Errorf("error: --explain requires --format text")
	}
	if values.BaselineSchema != "v1" && values.BaselineSchema != "v2" {
		return fmt.Errorf("error: --baseline-schema must be v1 or v2")
	}
	return validateLineLengthFlagRelationships(values)
}

func validateLineLengthFlagRelationships(values lineLengthFlagValues) error {
	rules := []struct {
		when    bool
		message string
	}{
		{
			when:    values.Ratchet && values.BaselinePath == "",
			message: "error: --ratchet requires --baseline",
		},
		{
			when:    values.CheckBaselineUpdatePath != "" && values.BaselinePath == "",
			message: "error: --check-baseline-update requires --baseline",
		},
		{
			when: values.CheckBaselineUpdatePath != "" &&
				values.WriteBaselinePath != "",
			message: "error: --check-baseline-update cannot be combined with --write-baseline",
		},
		{
			when: values.CheckBaselineUpdatePath != "" &&
				values.ConvertBaselinePath != "",
			message: "error: --check-baseline-update cannot be combined with --convert-baseline",
		},
		{
			when: values.CheckBaselineUpdatePath != "" &&
				values.ChangedFrom != "",
			message: "error: --check-baseline-update cannot be combined with --changed-from",
		},
		{
			when:    values.ExplainTarget != "" && values.WriteBaselinePath != "",
			message: "error: --explain cannot be combined with --write-baseline",
		},
		{
			when:    values.ExplainTarget != "" && values.ConvertBaselinePath != "",
			message: "error: --explain cannot be combined with --convert-baseline",
		},
		{
			when: values.ExplainTarget != "" &&
				values.CheckBaselineUpdatePath != "",
			message: "error: --explain cannot be combined with --check-baseline-update",
		},
		{
			when:    values.ExplainTarget != "" && values.ChangedFrom != "",
			message: "error: --explain cannot be combined with --changed-from",
		},
		{
			when:    values.ConvertBaselinePath != "" && values.WriteBaselinePath == "",
			message: "error: --convert-baseline requires --write-baseline",
		},
		{
			when:    values.ConvertBaselinePath != "" && values.BaselinePath != "",
			message: "error: --convert-baseline cannot be combined with --baseline",
		},
		{
			when:    values.ChangedFrom != "" && values.BaselinePath != "",
			message: "error: --changed-from cannot be combined with --baseline",
		},
		{
			when:    values.ChangedFrom != "" && values.WriteBaselinePath != "",
			message: "error: --changed-from cannot be combined with --write-baseline",
		},
	}
	for _, rule := range rules {
		if rule.when {
			return fmt.Errorf("%s", rule.message)
		}
	}
	return nil
}

func buildLineConfig(values lineLengthFlagValues) lineConfig {
	selectedRoots := append([]string(nil), values.Roots...)
	selectedRoots = append(selectedRoots, repohealth.SplitCSV(values.RootsCSV)...)
	if len(selectedRoots) == 0 {
		selectedRoots = append([]string(nil), defaultRoots...)
	}
	return lineConfig{
		Max:                  values.Max,
		Roots:                repohealth.NormalizePaths(selectedRoots),
		Extensions:           repohealth.ExtensionSet(repohealth.SplitCSV(values.Extensions)),
		ExcludeDirs:          repohealth.StringSet(defaultExcludeDirs),
		ExcludePaths:         repohealth.NormalizePaths(defaultExcludePaths),
		SkipSuffixes:         append([]string(nil), defaultSkipSuffixes...),
		IgnoreMarkdownFences: !values.Strict,
	}
}

func validateLineLengthConfig(cfg lineConfig) error {
	if len(cfg.Roots) == 0 {
		return fmt.Errorf("error: --root must name at least one root")
	}
	if len(cfg.Extensions) == 0 {
		return fmt.Errorf("error: --extensions must not be empty")
	}
	return nil
}

func (f *repeatedFlag) String() string {
	if f == nil {
		return ""
	}
	return strings.Join(*f, ",")
}

func (f *repeatedFlag) Set(value string) error {
	*f = append(*f, repohealth.SplitCSV(value)...)
	return nil
}
