package goshard

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tetra_language/internal/strictjson"
)

// Whole packages with ordinary settings can share a Go command. Packages
// with a distinct environment or shard layout still go through the planner.
func developmentBatchPackage(opts Options, settings packageConfig, budget uint64) bool {
	configuredParallel := opts.TestParallel > 1 &&
		(settings.ParallelRSSMiB > 0 || len(settings.ParallelQuietTests) > 0)
	return budget >= 2048<<20 && settings.RSSMiB < 1024 &&
		!settings.MemorySoaks && settings.Shards <= 1 && settings.OwnCPUs == 0 &&
		!configuredParallel && len(settings.QuietTests) == 0 && len(settings.Env) == 0
}

type developmentOutput struct {
	terminals int
	outcome   string
	seconds   float64
	tests     bytes.Buffer
}

type developmentBatch struct {
	jobs  []shard
	slots int
	mib   int
}

func newDevelopmentBatch(jobs []shard, cpus, limit int, budget uint64) developmentBatch {
	rss := 512
	for _, job := range jobs {
		rss = max(rss, job.RSSMiB)
	}
	// Leave room for heavy builds and tests. The batch holds this reservation
	// until the Go command exits; each worker builds or tests one package.
	slots := min(limit, max(1, cpus/2), max(1, int(budget/(3*uint64(rss)<<20))))
	return developmentBatch{jobs: jobs, slots: slots, mib: rss * slots}
}

// A caller may provide a writer that cannot receive concurrent writes.
type lockedStream struct {
	mu sync.Mutex
	io.Writer
}

func (s *lockedStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Writer.Write(p)
}

// stream runs the Go command and keeps its complete JSON stream.
// Only test outcomes and the lines needed to validate them are copied into
// each package's reader. The batch must report one terminal per package.
func (b developmentBatch) stream(ctx context.Context, root, out string, opts Options, mask []int,
) (map[string]*developmentOutput, error) {
	argv := []string{"go", "test", "-json", "-p=" + strconv.Itoa(b.slots),
		"-timeout=" + opts.Timeout.String()}
	stripBatch := len(b.jobs) > 0
	for _, job := range b.jobs {
		if !canStripTestSymbols(opts, job.Package) {
			stripBatch = false
			break
		}
	}
	if stripBatch {
		argv = append(argv, "-ldflags=-s -w")
	}
	if opts.TestParallel > 0 {
		// Most concurrency comes from running different packages here.
		argv = append(argv, "-parallel="+strconv.Itoa(min(opts.TestParallel, 2)))
	}
	if !opts.CacheResults {
		argv = append(argv, "-count=1")
	}
	records := make(map[string]*developmentOutput, len(b.jobs))
	for _, job := range b.jobs {
		argv = append(argv, job.Package.ImportPath)
		records[job.Package.ImportPath] = new(developmentOutput)
	}
	path := filepath.Join(out, "development.jsonl")
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	output := opts.Stream
	if output == nil {
		output = os.Stdout
	}
	_, runErr := executeWeighted(ctx, opts, nil, b.slots, "development", root,
		maskedCommand(mask, argv), jobEnv(opts), b.mib, 0, io.MultiWriter(file, output), file)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, errors.Join(runErr, err, file.Close())
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	for scanner.Scan() {
		var event struct {
			testEvent
			Package string `json:"Package"`
		}
		if strictjson.DecodeExtensible(scanner.Bytes(), &event, strictjson.UnlimitedLimits()) != nil {
			continue
		}
		record := records[event.Package]
		if record == nil {
			continue
		}
		if event.Test == "" {
			switch event.Action {
			case "pass", "fail", "skip":
				record.terminals++
				record.outcome, record.seconds = event.Action, event.Elapsed
			}
			continue
		}
		if event.Action != "output" ||
			strings.HasPrefix(strings.TrimSpace(event.Output), "--- ") ||
			skipMessage.MatchString(event.Output) {
			record.tests.Write(scanner.Bytes())
			record.tests.WriteByte('\n')
		}
	}
	if err := errors.Join(runErr, scanner.Err(), file.Close()); err != nil {
		return records, fmt.Errorf("development: %w (see %s)", err, path)
	}
	return records, nil
}

func checkDevelopmentBatch(root string, opts Options, jobs []shard,
	observed map[string]*developmentOutput, packages map[string]*packageResult,
	names map[string][]string,
) bool {
	failed, env := false, jobEnv(opts)
	for _, job := range jobs {
		path := job.Package.ImportPath
		pkg, result := packages[path], observed[path]
		names[path] = job.Names
		if result == nil || result.terminals != 1 {
			pkg.Outcome, failed = "fail", true
			pkg.Failures = append(pkg.Failures, "missing or duplicate development package result")
			continue
		}
		item := jobResult{Job: job}
		parseShardTests(&result.tests, opts, job, env, &item)
		if _, err := loadPinGroups(root, job.Package, job.Names); err != nil {
			item.Failures = append(item.Failures, fmt.Sprintf("load pin groups: %v", err))
		}
		for _, test := range item.Tests {
			parent, _, _ := strings.Cut(test.Name, "/")
			if !containsName(job.Names, parent) {
				item.Failures = append(item.Failures, "unlisted development test: "+test.Name)
			}
		}
		noTestFiles := len(job.Package.TestGoFiles)+len(job.Package.XTestGoFiles) == 0
		pkg.Outcome, pkg.Seconds = result.outcome, result.seconds
		pkg.Tests, pkg.Failures = append(pkg.Tests, item.Tests...), item.Failures
		if item.Err != nil {
			pkg.Failures = append(pkg.Failures, item.Err.Error())
		}
		if result.outcome != "fail" && (result.outcome == "skip") != noTestFiles {
			pkg.Failures = append(pkg.Failures, "unexpected development package outcome")
		}
		if result.outcome == "fail" || len(pkg.Failures) != 0 {
			pkg.Outcome, failed = "fail", true
		}
	}
	return failed
}

func developmentReservations(opts Options, cfg configFile, prep []shard) []shard {
	var reserved []shard
	for _, job := range prep {
		settings := cfg.settings(job.Package.ImportPath)
		if settings.MemorySoaks {
			reserved = append(reserved, shard{Package: job.Package, Soak: true})
			for _, width := range settings.SoakWide {
				reserved = append(reserved, shard{Package: job.Package, Soak: true, Width: width})
			}
		}
		rss := settings.RSSMiB
		if opts.TestParallel > 1 {
			rss = max(rss, settings.ParallelRSSMiB)
		}
		if settings.OwnCPUs > 0 && rss > 0 && rss < opts.LightRSSMiB {
			reserved = append(reserved, shard{Package: job.Package, Own: true})
		}
	}
	return reserved
}

func runDevelopmentPipeline(ctx context.Context, root, out, binaryDir string, opts Options,
	cfg configFile, results *runResults, prep, light []shard, memory func() (memoryState, error),
	plan func(jobResult) ([]shard, error),
) (ran []jobResult, batch map[string]*developmentOutput, runErr error) {
	reserved := developmentReservations(opts, cfg, prep)
	initial := append([]shard(nil), prep...)
	for i := range initial {
		initial[i].stage = pipelineBuild
	}
	batchJob := len(initial)
	if len(light) != 0 {
		initial = append(initial, shard{stage: pipelineDevelopment})
	}
	if err := assignReservedMasks(initial, reserved, cfg); err != nil {
		return nil, nil, err
	}
	cpus := runtime.GOMAXPROCS(0)
	budget := results.MemoryBudget
	limits := developmentSlots{builds: opts.MaxSlots, tests: min(8, max(1, cpus/4))}
	if limits.builds == 0 {
		limits.builds = min(4, opts.MaxHeavy)
	}
	if budget+reserveBytes < 24<<30 {
		limits.tests = min(limits.tests, 6)
	}
	var dev developmentBatch
	if len(light) != 0 {
		job := &initial[batchJob]
		dev = newDevelopmentBatch(light, cpus, opts.MaxHeavy, budget)
		job.RSSMiB = dev.mib
	}
	if opts.Stream == nil {
		opts.Stream = os.Stdout
	}
	opts.Stream = &lockedStream{Writer: opts.Stream}
	fmt.Fprintf(os.Stderr, "go-shard: development workers=%d, build slots=%d, test slots=%d\n",
		dev.slots, limits.builds, limits.tests)
	completed, runErr := dispatch(ctx, initial, opts.MaxHeavy, 0, laneSet{development: &limits},
		budget, memory, func(ctx context.Context, job shard) jobResult {
			switch job.stage {
			case pipelineBuild:
				// Run the same vet analyzers as prepareAll, in the build command.
				return prepare(ctx, root, out, binaryDir, opts, job, false, 1)
			case pipelineDevelopment:
				start := time.Now()
				observed, err := dev.stream(ctx, root, out, opts, job.Mask)
				return jobResult{Job: job, development: observed, Err: err,
					Seconds: time.Since(start).Seconds()}
			default:
				return runShard(ctx, out, opts, job)
			}
		}, 0, func(item jobResult) ([]shard, error) {
			if item.Job.stage != pipelineBuild {
				return nil, nil
			}
			jobs, err := plan(item)
			if err == nil {
				err = assignReservedMasks(jobs, reserved, cfg)
			}
			return jobs, err
		})
	for _, item := range completed {
		job := item.Job
		entry := pipelineStage{Package: job.Package.ImportPath, Index: job.Index,
			Dispatched: item.Dispatched.UTC(), Seconds: item.Seconds, CPUs: job.Mask}
		if item.Err != nil {
			entry.Error = item.Err.Error()
		}
		switch job.stage {
		case pipelineBuild:
			entry.Stage, entry.CompilerSlots = "build-list", 1
		case pipelineDevelopment:
			entry.Stage, entry.CompilerSlots = "development", dev.slots
			batch, runErr = item.development, errors.Join(runErr, item.Err)
		default:
			entry.Stage = "test"
			ran = append(ran, item)
		}
		results.Pipeline = append(results.Pipeline, entry)
	}
	sort.Slice(results.Pipeline, func(i, j int) bool {
		return results.Pipeline[i].Dispatched.Before(results.Pipeline[j].Dispatched)
	})
	return ran, batch, runErr
}
