package testrun

import (
	"flag"
	"io"
	"time"
)

// Flags contains one parsed test command line.
type Flags struct {
	Set          *flag.FlagSet
	Target       *string
	Diagnostics  *string
	ReportFormat *string
	Format       *string
	AllTargets   *bool
	Brutal       *bool
	AbiSuite     *bool
	AtomicStress *bool
	FuzzSuite    *bool
	Pattern      *string
	Jobs         *int
	Timeout      *time.Duration
	Nocapture    *bool
	Benchmark    bool
	Iterations   int
}

func ParseFlags(
	args []string,
	stderr io.Writer,
	targetHelp string,
	hostTarget, mode string,
) (*Flags, int) {
	options := new(Flags)
	fs := flag.NewFlagSet(mode, flag.ContinueOnError)
	fs.SetOutput(stderr)
	options.Target = fs.String("target", hostTarget, "target triple ("+targetHelp+")")
	options.Diagnostics = fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	options.ReportFormat = fs.String("report", "text", "report format: text, json, or toon")
	options.Format = fs.String("format", "", "output format alias for --report: text, json, or toon")
	options.AllTargets = fs.Bool("all-targets", false, "run the required x86/x64/x32 target matrix")
	options.Brutal = fs.Bool("brutal", false, "run the full brutal target matrix")
	options.AbiSuite = fs.Bool("abi", false, "run ABI torture tests for the target")
	options.AtomicStress = fs.Bool("atomic-stress", false, "run atomic stress tests for the target")
	options.FuzzSuite = fs.Bool("fuzz", false, "run fuzz/property tests for the target")
	options.Pattern = fs.String("run", "", "run only cases matching this regular expression")
	options.Jobs = fs.Int("jobs", 1, "number of test processes to run in parallel (1-4)")
	options.Timeout = fs.Duration("timeout", time.Minute, "maximum time per test process")
	options.Nocapture = fs.Bool("nocapture", false, "show program output for passing tests too")
	options.Benchmark, options.Iterations = mode == "bench", 1
	if options.Benchmark {
		fs.IntVar(&options.Iterations, "iterations", 1000, "iterations per benchmark")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil, 0
		}
		return nil, 2
	}
	options.Set = fs
	return options, 0
}
