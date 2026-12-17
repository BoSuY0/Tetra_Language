// Package goshard runs Go test binaries in independently scheduled processes.
package goshard

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

const (
	resultsSchema   = "tetra.test.go-shard.results.v1"
	testsSchema     = "tetra.test.go-shard.tests.v1"
	durationsSchema = "tetra.test.durations.v1"
	selectionSchema = "tetra.test.selection.v1"
	configSchema    = "tetra.test.go-shard.config.v1"
)

type Options struct {
	Out, Select, Durations, Config, WriteDurations string
	// SkipInventory names the exact conditional skip rules for a standalone run.
	// It cannot be combined with an ApproveSkip callback.
	SkipInventory string
	Patterns      []string
	MaxHeavy      int
	// MaxSlots bounds the jobs that hold a compiler slot at once. Zero keeps the
	// earlier rule: every job holds a slot and MaxHeavy is at most 4.
	MaxSlots int
	// ExactMemorySlots starts the selected historical Tetra memory tests in one
	// bounded pool. Zero leaves the configured shard layout unchanged.
	ExactMemorySlots int
	// PipelineExact overlaps exact memory tests with preparation on other cores.
	PipelineExact bool
	// ExactMemoryMask selects one allowed logical CPU per reserved physical core.
	ExactMemoryMask           string
	RetainExactMemoryEvidence bool
	ExactReadyFirst           bool
	BatchBuildOnly            bool
	SealedPlacement           *SealedPlacement
	// BeforeSealedQuiet hands off the drained work phase to the sealed caller.
	BeforeSealedQuiet func(context.Context) error
	// LightRSSMiB lets a test shard run without a compiler slot when its
	// package's configured RSS is below this value. It needs MaxSlots. With it,
	// the Go builds of the test binaries hold no compiler slot either.
	LightRSSMiB             int
	Timeout                 time.Duration
	TestLog, PerTestCover   bool
	CacheResults            bool   // Reuse test results in a standalone development run.
	ResultCache             string // Optional private directory for a standalone result record.
	Development             bool   // Batch and pipeline standalone whole-package tests.
	TestParallel            int    // Optional per-shard limit for Go's parallel tests.
	UseSoakScopes           bool   // Prefer kernel accounting for standalone soak jobs.
	Root                    string
	Context                 context.Context
	Stream                  io.Writer
	Executor                verifyexec.Executor
	Class, RunKey           string
	Env                     []string
	MemoryEvidence          *MemoryCapture
	PackageCPUBudgets       map[string]float64
	DefaultCPUBudgetSeconds float64
	TotalCPUBudgetSeconds   float64
	RequireCPUBudget        bool
	// ApproveSkip receives the actual shard environment and observed reason.
	ApproveSkip func(pkg, test, message string, env []string) string
	// Omit names already proven by the caller, keyed by Go import path.
	Omit         map[string][]string
	memoryState  func() (memoryState, error)
	exactCores   func() ([]*cpuCore, error)
	swapState    func() (swapCounters, error)
	soakExecutor verifyexec.Executor
	exactCapture *exactMemoryCapture
	// noSwap asks the executor to keep the job's memory out of swap.
	noSwap bool
}

// SetMemoryProbe supplies the executor's available bytes and PSI some avg10.
// The same reserve and pressure checks apply to every probe.
func (o *Options) SetMemoryProbe(probe func() (uint64, float64, error)) {
	o.memoryState = func() (memoryState, error) {
		available, pressure, err := probe()
		return memoryState{Available: available, Pressure: pressure}, err
	}
}

func (opts Options) standalone() bool {
	return opts.Executor == nil && opts.Class == "" && opts.RunKey == "" &&
		opts.ExactMemorySlots == 0 && opts.MemoryEvidence == nil
}

type durationsFile struct {
	Schema   string                        `json:"schema"`
	Packages map[string]map[string]float64 `json:"packages"`
}

type selectionFile struct {
	Schema   string             `json:"schema"`
	Packages []selectionPackage `json:"packages"`
}

type selectionPackage struct {
	ImportPath string    `json:"import_path"`
	Dir        string    `json:"dir"`
	Tests      *[]string `json:"tests"`
	Reasons    []string  `json:"reasons"`
}

type configFile struct {
	exactCores   func() ([]*cpuCore, error)
	exactCPUIdle map[int]float64
	exactCPUSet  []int
	Schema       string `json:"schema"`
	// DefaultRSSMiB is the measured peak RSS bound of every package that has no
	// rss_mib of its own. Zero keeps such packages on a compiler slot.
	DefaultRSSMiB int `json:"default_rss_mib"`
	// SlotLaneCPUs gives every running job that is not a soak CPUs of its own:
	// this many threads of whole fast cores for a job on a compiler slot, and one
	// of the remaining CPUs for a light job. Zero keeps one shared pool.
	SlotLaneCPUs int                      `json:"slot_lane_cpus"`
	Packages     map[string]packageConfig `json:"packages"`
}

// settings is a package's configuration with the file's default RSS.
func (c configFile) settings(importPath string) packageConfig {
	item := c.Packages[importPath]
	if item.RSSMiB <= 0 {
		item.RSSMiB = c.DefaultRSSMiB
	}
	return item
}

type packageConfig struct {
	Shards      int  `json:"shards"`
	RSSMiB      int  `json:"rss_mib"`
	SoakShards  int  `json:"soak_shards"`
	SoakRSSMiB  int  `json:"soak_rss_mib"`
	SoakCPUs    int  `json:"soak_cpus_per_shard"`
	MemorySoaks bool `json:"memory_soaks"`
	// ParallelRSSMiB reserves memory for standalone parallel tests and their children.
	ParallelRSSMiB int `json:"parallel_rss_mib"`
	// ParallelQuietTests need an idle core when standalone tests run in parallel.
	ParallelQuietTests []string `json:"parallel_quiet_tests"`
	// SoakWide gives a soak test a shard of its own with this many CPUs.
	SoakWide map[string]int `json:"soak_wide_cpus"`
	// QuietTests have a fixed wall-clock budget that a busy machine breaks. Each
	// is a shard of its own that runs after every other job, on a whole fast core.
	QuietTests []string `json:"quiet_tests"`
	// OwnCPUs is a block of CPUs that the package's light shards that are neither
	// soak nor quiet take turns on, one CPU each, when compiler slots are limited.
	OwnCPUs int `json:"own_cpus"`
	// LightSoaks replaces the soak layout and test times above, which describe
	// the 2,000,000-round form, in a run whose TETRA_MEMORY_SOAK_TIER is "light".
	LightSoaks         *lightSoakConfig  `json:"light_soaks"`
	Env                map[string]string `json:"env"`
	ApprovedSkips      []string          `json:"approved_skips"`
	PinGroups          [][]string        `json:"-"`
	exactMemory        map[string][]string
	groupParallelQuiet bool
}

func (c packageConfig) withStandaloneParallel(opts Options) packageConfig {
	if opts.standalone() && opts.TestParallel > 1 {
		c.RSSMiB = max(c.RSSMiB, c.ParallelRSSMiB)
		c.QuietTests = slices.Concat(c.QuietTests, c.ParallelQuietTests)
		c.groupParallelQuiet = opts.Development
	}
	return c
}

type lightSoakConfig struct {
	SoakShards int                `json:"soak_shards"`
	SoakCPUs   int                `json:"soak_cpus_per_shard"`
	SoakWide   map[string]int     `json:"soak_wide_cpus"`
	Seconds    map[string]float64 `json:"seconds"`
}

// applyLightSoaks makes the light soak form's layout and times the current ones.
func applyLightSoaks(config configFile, durations durationsFile) error {
	for pkg, settings := range config.Packages {
		light := settings.LightSoaks
		if light == nil {
			continue
		}
		if !settings.MemorySoaks || light.SoakShards < 0 || light.SoakCPUs < 0 {
			return fmt.Errorf("%s: light_soaks needs memory_soaks and counts of 0 or more", pkg)
		}
		settings.SoakShards, settings.SoakCPUs = light.SoakShards, light.SoakCPUs
		settings.SoakWide, settings.LightSoaks = light.SoakWide, nil
		config.Packages[pkg] = settings
		if len(light.Seconds) == 0 {
			continue
		}
		seconds := make(map[string]float64, len(durations.Packages[pkg])+len(light.Seconds))
		for name, value := range durations.Packages[pkg] {
			seconds[name] = value
		}
		for name, value := range light.Seconds {
			if value < 0 {
				return fmt.Errorf("%s: light_soaks has a negative time for %s", pkg, name)
			}
			seconds[name] = value
		}
		durations.Packages[pkg] = seconds
	}
	return nil
}

type goPackage struct {
	ImportPath       string
	Dir              string
	GoFiles          []string
	CgoFiles         []string
	TestGoFiles      []string
	XTestGoFiles     []string
	Deps             []string
	TestImports      []string
	XTestImports     []string
	UsesRuntimeTrust bool `json:"-"`
}

type testResult struct {
	Name               string  `json:"name"`
	Outcome            string  `json:"outcome"`
	Seconds            float64 `json:"seconds"`
	Detail             string  `json:"detail,omitempty"`
	ExactMemorySamples uint64  `json:"exact_memory_samples,omitempty"`
}

type packageResult struct {
	ImportPath string       `json:"import_path"`
	Dir        string       `json:"dir"`
	Outcome    string       `json:"outcome"`
	Seconds    float64      `json:"seconds"`
	CPUSeconds float64      `json:"cpu_seconds,omitempty"`
	Tests      []testResult `json:"tests"`
	Failures   []string     `json:"failures"`
}

type shardTiming struct {
	Package    string     `json:"package"`
	Index      int        `json:"index"`
	Seconds    float64    `json:"seconds"`
	CPUSeconds float64    `json:"cpu_seconds"`
	MemoryPeak int64      `json:"memory_peak_bytes"`
	Light      bool       `json:"light,omitempty"`
	CPUs       []int      `json:"cpus,omitempty"`
	Lane       string     `json:"lane,omitempty"`
	Swap       *scopeSwap `json:"scope_swap,omitempty"`
}

// Scope totals include all descendants from the start of this job.
type scopeSwap struct {
	InPages  uint64 `json:"in_pages"`
	OutPages uint64 `json:"out_pages"`
}

type runResults struct {
	ExactCPUIdle  map[int]float64 `json:"cpu_idle_fraction_during_preparation,omitempty"`
	Schema        string          `json:"schema"`
	Started       time.Time       `json:"started"`
	Seconds       float64         `json:"seconds"`
	Timeout       string          `json:"timeout"`
	MaxHeavy      int             `json:"max_heavy"`
	MaxSlots      int             `json:"max_slots,omitempty"`
	Outcome       string          `json:"outcome"`
	Cached        bool            `json:"cached,omitempty"`
	Packages      []packageResult `json:"packages"`
	Shards        []shardTiming   `json:"shards,omitempty"`
	Pipeline      []pipelineStage `json:"pipeline,omitempty"`
	ExternalTests []externalTest  `json:"external_tests,omitempty"`
	Failures      []string        `json:"failures"`
	MemoryBudget  uint64          `json:"memory_budget_bytes"`

	ExactMemoryEvidence *MemoryEvidenceFile `json:"exact_memory_evidence,omitempty"`
}

type externalTest struct {
	ID          string `json:"id"`
	Disposition string `json:"disposition"`
}

type pipelineStage struct {
	Stage         string    `json:"stage"`
	Package       string    `json:"package,omitempty"`
	Packages      []string  `json:"packages,omitempty"`
	Index         int       `json:"index"`
	Dispatched    time.Time `json:"dispatched"`
	Seconds       float64   `json:"seconds"`
	CPUs          []int     `json:"cpus"`
	Lane          string    `json:"lane,omitempty"`
	CompilerSlots int       `json:"compiler_slots"`
	Error         string    `json:"error,omitempty"`
}

type testsFile struct {
	Schema   string              `json:"schema"`
	Packages map[string][]string `json:"packages"`
}

type shard struct {
	Package goPackage
	Index   int
	Names   []string
	Seconds float64
	RSSMiB  int
	Soak    bool
	// ExactMemory names the historical leaves that must run in this shard.
	ExactMemory []string
	readyLeaves map[string]readyLeafEvidence
	// Width is the CPU count of a wide soak shard; zero is the package's width.
	Width int
	// Quiet shards run after all other jobs, on a core of their own.
	Quiet bool
	// Own shards run on one CPU that no other job of the run uses meanwhile.
	Own              bool
	Mask             []int
	Env              map[string]string
	Binary           string
	ApprovedSkips    []string
	CPUBudgetSeconds float64
	Omit             []string
	External         []string
	// Light jobs hold no compiler slot; Slots is the count a slot job holds.
	Light bool
	Slots int
	stage pipelineJob
	meter *packageMeter
	lane  *SealedLane
}
