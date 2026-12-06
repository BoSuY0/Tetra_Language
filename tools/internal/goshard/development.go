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
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
)

// Whole packages with ordinary settings can share a Go command. Packages
// with a distinct environment or shard layout still go through the planner.
func developmentBatchPackage(opts Options, selection *selectionFile,
	settings packageConfig, budget uint64,
) bool {
	configuredParallel := opts.standalone() && opts.TestParallel > 1 &&
		(settings.ParallelRSSMiB > 0 || len(settings.ParallelQuietTests) > 0)
	return opts.CacheResults && selection == nil && budget >= 2048<<20 &&
		!settings.MemorySoaks && settings.Shards <= 1 && settings.OwnCPUs == 0 &&
		!configuredParallel && len(settings.QuietTests) == 0 && len(settings.Env) == 0
}

type developmentOutput struct {
	terminals int
	outcome   string
	seconds   float64
	listed    []string
	tests     bytes.Buffer
}

// streamDevelopment runs the Go command and keeps its complete JSON stream.
// Only test outcomes and the lines needed to validate them are copied into
// each package's reader. The batch must report one terminal per package.
func streamDevelopment(ctx context.Context, root, out string, opts Options, jobs []shard,
	light, listing bool, budget uint64,
) (map[string]*developmentOutput, error) {
	slots, rss := opts.MaxHeavy, 2048
	if light {
		rss = 1024
	}
	if opts.MaxSlots > 0 && !light {
		slots = opts.MaxSlots
	}
	for _, job := range jobs {
		rss = max(rss, job.RSSMiB)
	}
	slots = min(slots, max(1, int(budget/(uint64(rss)<<20))))
	argv := []string{"go", "test", "-json", "-p=" + strconv.Itoa(slots),
		"-timeout=" + opts.Timeout.String()}
	stripBatch := len(jobs) > 0
	for _, job := range jobs {
		if !canStripTestSymbols(opts, job.Package) {
			stripBatch = false
			break
		}
	}
	if stripBatch {
		argv = append(argv, "-ldflags=-s -w")
	}
	if opts.TestParallel > 0 && !light {
		argv = append(argv, "-parallel="+strconv.Itoa(opts.TestParallel))
	}
	label := "development"
	if listing {
		label += "-list"
		argv = append(argv, "-list=.")
	} else {
		// The list command already ran the regular Go test vet checks.
		argv = append(argv, "-vet=off")
	}
	if light {
		label += "-light"
	}
	records := make(map[string]*developmentOutput, len(jobs))
	for _, job := range jobs {
		argv = append(argv, job.Package.ImportPath)
		records[job.Package.ImportPath] = new(developmentOutput)
	}
	path := filepath.Join(out, label+".jsonl")
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	output := opts.Stream
	if output == nil {
		output = os.Stdout
	}
	_, runErr := executeWeighted(ctx, opts, nil, slots, label, root, argv, jobEnv(opts),
		rss*slots, 0, io.MultiWriter(file, output), file)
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
			case "output":
				if name := strings.TrimSpace(event.Output); listing && listedName.MatchString(name) {
					record.listed = append(record.listed, name)
				}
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
		return records, fmt.Errorf("%s: %w (see %s)", label, err, path)
	}
	return records, nil
}

func runDevelopmentBatch(ctx context.Context, root, out string, opts Options, jobs []shard,
	light bool, budget uint64, packages map[string]*packageResult, names map[string][]string,
) (bool, error) {
	if len(jobs) == 0 {
		return false, nil
	}
	listed, err := streamDevelopment(ctx, root, out, opts, jobs, light, true, budget)
	if err != nil {
		for _, job := range jobs {
			pkg := packages[job.Package.ImportPath]
			pkg.Outcome = "fail"
			pkg.Failures = append(pkg.Failures, "development listing did not complete")
		}
		return true, err
	}
	observed, runErr := streamDevelopment(ctx, root, out, opts, jobs, light, false, budget)
	failed, env := false, jobEnv(opts)
	for _, job := range jobs {
		path := job.Package.ImportPath
		pkg, listing, result := packages[path], listed[path], observed[path]
		if listing == nil || result == nil || listing.terminals != 1 || result.terminals != 1 {
			pkg.Outcome, failed = "fail", true
			pkg.Failures = append(pkg.Failures, "missing or duplicate development package result")
			continue
		}
		names[path] = append([]string{}, listing.listed...)
		job.Names = listing.listed
		item := jobResult{Job: job}
		parseShardTests(&result.tests, opts, job, env, &item)
		if _, err := loadPinGroups(root, job.Package, listing.listed); err != nil {
			item.Failures = append(item.Failures, fmt.Sprintf("load pin groups: %v", err))
		}
		noTestFiles := len(job.Package.TestGoFiles)+len(job.Package.XTestGoFiles) == 0
		pkg.Outcome, pkg.Seconds = result.outcome, result.seconds
		pkg.Tests, pkg.Failures = append(pkg.Tests, item.Tests...), item.Failures
		if item.Err != nil {
			pkg.Failures = append(pkg.Failures, item.Err.Error())
		}
		if listing.outcome != result.outcome || result.outcome == "skip" && !noTestFiles {
			pkg.Failures = append(pkg.Failures, "Go listed and executed different package outcomes")
		}
		if result.outcome == "fail" || len(pkg.Failures) != 0 {
			pkg.Outcome, failed = "fail", true
		}
	}
	return failed, runErr
}
