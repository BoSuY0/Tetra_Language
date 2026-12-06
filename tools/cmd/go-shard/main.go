// Command go-shard runs Go test packages as independently scheduled shards.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"tetra_language/tools/internal/goshard"
)

func main() {
	var opts goshard.Options
	flag.StringVar(&opts.Out, "out", "", "directory for results and shard streams")
	flag.StringVar(&opts.Select, "select", "", "test selection file")
	flag.StringVar(&opts.Durations, "durations", "scripts/ci/test-durations.json", "durations file")
	flag.StringVar(&opts.Config, "config", "scripts/ci/test-shards.json", "package shard settings")
	flag.StringVar(&opts.SkipInventory, "skip-inventory", "scripts/ci/test-tiers.json",
		"conditional skip inventory (empty: no inventory approvals)")
	flag.IntVar(&opts.MaxHeavy, "max-heavy", 4,
		"maximum concurrent jobs (1 to 4, or up to 16 with --max-slots)")
	flag.IntVar(&opts.MaxSlots, "max-slots", 0,
		"maximum jobs holding a compiler slot (0: every job holds one)")
	flag.IntVar(&opts.ExactMemorySlots, "exact-memory-slots", 0,
		"start the exact Tetra memory tests first with this many native slots "+
			"(0: use the configured layout)")
	flag.BoolVar(&opts.RetainExactMemoryEvidence, "retain-exact-memory-evidence", false,
		"bind original historical exact Memory shard streams to a local attempt")
	flag.BoolVar(&opts.PipelineExact, "pipeline-exact", false,
		"overlap exact memory tests with other package preparation on separate physical cores")
	flag.StringVar(&opts.ExactMemoryMask, "exact-memory-cpus", "",
		"with --pipeline-exact, place exact slots on these CPUs, one per physical core")
	flag.BoolVar(&opts.ExactReadyFirst, "exact-ready-first", false,
		"prioritize the ready leaves of the source-bound historical exact memory shard")
	flag.BoolVar(&opts.BatchBuildOnly, "batch-build-only", false,
		"with --pipeline-exact, compile packages without tests as one batch after shared vet")
	flag.IntVar(&opts.LightRSSMiB, "light-rss-mib", 0,
		"with --max-slots, test shards configured below this RSS hold no slot")
	flag.DurationVar(&opts.Timeout, "timeout", 45*time.Minute, "per-build and per-shard wall deadline")
	flag.BoolVar(&opts.TestLog, "testlog", false, "record Go test input logs")
	flag.BoolVar(&opts.PerTestCover, "per-test-cover", false, "record coverage for each test")
	flag.BoolVar(&opts.CacheResults, "cache-results", false, "reuse valid standalone test results")
	flag.StringVar(&opts.ResultCache, "result-cache", "",
		"private directory for the last validated development result (including fresh runs)")
	flag.BoolVar(&opts.Development, "development", false, "batch and pipeline standalone tests")
	flag.BoolVar(&opts.UseSoakScopes, "soak-scopes", false,
		"use per-job swap accounting for standalone soaks when user systemd is available")
	flag.IntVar(&opts.TestParallel, "test-parallel", 0, "limit parallel tests in each heavy shard")
	flag.StringVar(&opts.WriteDurations, "write-durations", "", "write observed test durations")
	flag.Parse()
	opts.Patterns = flag.Args()
	fmt.Fprintln(os.Stderr,
		"go-shard: experimental; sealed execution, CPU budgets, and full parity are not established")
	if err := goshard.Run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "go-shard:", err)
		os.Exit(1)
	}
}
