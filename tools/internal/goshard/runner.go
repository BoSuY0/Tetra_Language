package goshard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/skips"
)

func readJSON(path string, value any) error {
	return readShardInput(path, value, nil, "")
}

func readShardInput(path string, value any, capture *exactMemoryCapture, kind string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := strictjson.DecodeExtensible(data, value, strictjson.UnlimitedLimits()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if capture != nil {
		capture.Inputs[kind] = exactEvidenceRef(path, data)
	}
	return nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func defaultFile(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

func loadInputs(root string, opts Options) (durationsFile, configFile, *selectionFile, error) {
	durations := durationsFile{Schema: durationsSchema, Packages: map[string]map[string]float64{}}
	config := configFile{Schema: configSchema, Packages: map[string]packageConfig{}}
	if opts.Durations != "" {
		if err := readShardInput(defaultFile(root, opts.Durations), &durations,
			opts.exactCapture, "durations"); err != nil {
			return durations, config, nil, fmt.Errorf("read durations: %w", err)
		}
		if durations.Schema != durationsSchema || durations.Packages == nil {
			return durations, config, nil, fmt.Errorf("invalid durations schema or packages")
		}
	}
	if opts.Config != "" {
		if err := readShardInput(defaultFile(root, opts.Config), &config,
			opts.exactCapture, "shard_config"); err != nil {
			return durations, config, nil, fmt.Errorf("read shard config: %w", err)
		}
		if config.Schema != configSchema || config.Packages == nil {
			return durations, config, nil, fmt.Errorf("invalid shard config schema or packages")
		}
		if config.DefaultRSSMiB < 0 {
			return durations, config, nil, fmt.Errorf("invalid default_rss_mib")
		}
		if config.SlotLaneCPUs < 0 {
			return durations, config, nil, fmt.Errorf("invalid slot_lane_cpus")
		}
		if tier, _ := lookupEnv(jobEnv(opts), "TETRA_MEMORY_SOAK_TIER"); tier == "" || tier == "light" {
			if err := applyLightSoaks(config, durations); err != nil {
				return durations, config, nil, err
			}
		}
		for pkg, settings := range config.Packages {
			if _, exists := settings.Env["TETRA_MEMORY_SOAK_TIER"]; exists {
				return durations, config, nil, fmt.Errorf("%s: soak tier must come from verify", pkg)
			}
			if settings.ParallelRSSMiB < 0 {
				return durations, config, nil, fmt.Errorf("%s: invalid parallel_rss_mib", pkg)
			}
			for name, width := range settings.SoakWide {
				if width <= 0 || !settings.MemorySoaks {
					return durations, config, nil, fmt.Errorf(
						"%s: soak_wide_cpus needs memory_soaks and a positive CPU count for %s",
						pkg, name)
				}
			}
			if settings.OwnCPUs < 0 {
				return durations, config, nil, fmt.Errorf("%s: invalid own_cpus", pkg)
			}
			for _, name := range slices.Concat(settings.QuietTests, settings.ParallelQuietTests) {
				if !listedName.MatchString(name) || strings.Contains(name, "/") ||
					settings.SoakWide[name] > 0 {
					return durations, config, nil, fmt.Errorf(
						"%s: quiet_tests needs a test name that is not a wide soak: %q", pkg, name)
				}
			}
		}
	}
	if err := configureExactMemory(root, opts, &config); err != nil {
		return durations, config, nil, err
	}
	var selection *selectionFile
	if opts.Select != "" {
		selection = new(selectionFile)
		if err := readShardInput(defaultFile(root, opts.Select), selection,
			opts.exactCapture, "selection"); err != nil {
			return durations, config, nil, fmt.Errorf("read selection: %w", err)
		}
		if selection.Schema != selectionSchema {
			return durations, config, nil, fmt.Errorf("invalid selection schema")
		}
	}
	return durations, config, selection, nil
}

func selectedNames(names []string, selected *selectionPackage) ([]string, error) {
	if selected == nil || selected.Tests == nil {
		return append([]string(nil), names...), nil
	}
	available := make(map[string]bool)
	for _, name := range names {
		available[name] = true
	}
	seen := make(map[string]bool)
	for _, name := range *selected.Tests {
		if !available[name] || seen[name] {
			return nil, fmt.Errorf("selected test %q is missing or duplicated", name)
		}
		seen[name] = true
	}
	return append([]string{}, (*selected.Tests)...), nil
}

// Run executes the selected packages and writes a machine-readable receipt.
func Run(opts Options) error {
	if opts.SealedPlacement != nil || opts.BeforeSealedQuiet != nil {
		return fmt.Errorf("sealed placement requires RunSealedExact")
	}
	return run(opts, nil)
}

func run(opts Options, liveIDs []string) (returnErr error) {
	isolated := !opts.standalone() || len(liveIDs) != 0 || len(opts.Omit) != 0 ||
		opts.PipelineExact || opts.RetainExactMemoryEvidence || opts.TestLog || opts.PerTestCover ||
		opts.RequireCPUBudget || len(opts.PackageCPUBudgets) != 0 ||
		opts.DefaultCPUBudgetSeconds != 0 || opts.TotalCPUBudgetSeconds != 0
	if opts.CacheResults && (isolated || opts.WriteDurations != "") {
		return fmt.Errorf("--cache-results is only for standalone runs without evidence or timing output")
	}
	if opts.Development && (isolated || opts.Select != "") {
		return fmt.Errorf("--development requires standalone whole packages without evidence")
	}
	if opts.ResultCache != "" &&
		(isolated || !opts.Development || opts.Select != "" || opts.WriteDurations != "" ||
			opts.ApproveSkip != nil) {
		return fmt.Errorf("--result-cache requires standalone development without evidence, " +
			"duration output, selection, or a skip callback")
	}
	if opts.TestParallel < 0 || opts.TestParallel > 0 && opts.ExactMemorySlots > 0 {
		return fmt.Errorf("--test-parallel cannot change the exact memory layout")
	}
	if opts.RetainExactMemoryEvidence &&
		(opts.ExactMemorySlots <= 0 || opts.MemoryEvidence != nil || opts.SealedPlacement != nil) {
		return fmt.Errorf("--retain-exact-memory-evidence needs standalone --exact-memory-slots")
	}
	limit := 4
	if opts.MaxSlots > 0 {
		limit = 16
	}
	if opts.Out == "" || opts.MaxHeavy <= 0 || opts.MaxHeavy > limit || opts.Timeout <= 0 {
		return fmt.Errorf("--out, --max-heavy between 1 and 4, and positive --timeout are required")
	}
	slotLimit := 3
	if opts.standalone() {
		slotLimit = 4
	}
	if opts.MaxSlots < 0 || opts.MaxSlots > slotLimit || opts.MaxSlots > opts.MaxHeavy ||
		opts.LightRSSMiB < 0 || (opts.MaxSlots == 0 && opts.LightRSSMiB != 0) {
		return fmt.Errorf("--max-slots must be 0 to %d and at most --max-heavy; "+
			"--light-rss-mib needs --max-slots", slotLimit)
	}
	root := opts.Root
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	out, err := filepath.Abs(opts.Out)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(out, "results.json")); err == nil {
		return fmt.Errorf("output directory already contains results.json: %s", out)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, dir := range []string{out, filepath.Join(out, "shards"), filepath.Join(out, "build")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if opts.TestLog {
		if err := os.MkdirAll(filepath.Join(out, "testlog"), 0o755); err != nil {
			return err
		}
	}
	started := time.Now()
	results := runResults{
		Schema: resultsSchema, Started: started.UTC(), Timeout: opts.Timeout.String(),
		MaxHeavy: opts.MaxHeavy, MaxSlots: opts.MaxSlots, Outcome: "pass",
		Packages: []packageResult{}, Failures: []string{}}
	tests := testsFile{Schema: testsSchema, Packages: map[string][]string{}}
	var binaryDir string
	var retained []jobResult
	var exactPlan []shard
	var resultStore *resultCache
	var cacheContext context.Context
	defer func() {
		if resultStore != nil {
			defer resultStore.lock.Close()
		}
		if capture := opts.exactCapture; capture != nil {
			ref, err := capture.save(exactPlan, retained)
			if err != nil {
				fmt.Fprintf(os.Stderr, "go-shard: could not write local exact Memory evidence: %v\n", err)
			} else {
				results.ExactMemoryEvidence = &ref
			}
			if binaryDir != "" {
				_ = os.RemoveAll(binaryDir)
			}
		}
		results.Seconds = time.Since(started).Seconds()
		sort.Slice(results.Packages, func(i, j int) bool {
			return results.Packages[i].ImportPath < results.Packages[j].ImportPath
		})
		sort.Slice(results.ExternalTests, func(i, j int) bool {
			return results.ExternalTests[i].ID < results.ExternalTests[j].ID
		})
		if err := writeJSON(filepath.Join(out, "tests.json"), tests); err != nil {
			returnErr = errors.Join(returnErr, err)
		}
		if returnErr != nil {
			results.Outcome = "fail"
			results.Failures = append(results.Failures, returnErr.Error())
		}
		if err := writeJSON(filepath.Join(out, "results.json"), results); err != nil {
			returnErr = errors.Join(returnErr, err)
		}
		if returnErr == nil && resultStore != nil && !results.Cached {
			if err := resultStore.save(cacheContext, results, tests); err != nil {
				fmt.Fprintf(os.Stderr, "go-shard: result cache not saved: %v\n", err)
			}
		}
	}()
	if opts.RetainExactMemoryEvidence {
		capture, err := beginExactMemoryCapture(root, out, started)
		if err != nil {
			fmt.Fprintf(os.Stderr, "go-shard: could not start local exact Memory evidence: %v\n", err)
		}
		opts.exactCapture = capture
	}
	durations, cfg, selection, err := loadInputs(root, opts)
	if err != nil {
		return err
	}
	if opts.Development && cfg.SlotLaneCPUs != 0 {
		return fmt.Errorf("--development cannot be used with slot_lane_cpus")
	}
	if opts.CacheResults && selection == nil && cfg.SlotLaneCPUs == 0 {
		opts.Development = true
	}
	var externalByDir map[string][]sealedLiveTest
	if liveIDs != nil {
		externalByDir, err = sealedLiveTests(root, liveIDs)
		if err != nil {
			return err
		}
	}
	var skipEntries []skips.Entry
	if opts.SkipInventory != "" {
		if opts.ApproveSkip != nil {
			return fmt.Errorf("skip inventory cannot be combined with a skip approval callback")
		}
		skipEntries, err = skips.Load(defaultFile(root, opts.SkipInventory))
		if err != nil {
			return fmt.Errorf("read skip inventory: %w", err)
		}
	}
	chosen := make(map[string]*selectionPackage)
	if selection != nil {
		for i := range selection.Packages {
			item := &selection.Packages[i]
			if item.ImportPath == "" || chosen[item.ImportPath] != nil {
				return fmt.Errorf("invalid or duplicate selected package %q", item.ImportPath)
			}
			chosen[item.ImportPath] = item
		}
	}
	if opts.ExactMemorySlots > 0 && selection != nil && chosen[tetraMemoryPackage] == nil {
		return fmt.Errorf("exact memory selection must include %s", tetraMemoryPackage)
	}
	patterns := append([]string{}, opts.Patterns...)
	if len(patterns) == 0 && selection != nil {
		for path := range chosen {
			patterns = append(patterns, path)
		}
		sort.Strings(patterns)
		if len(patterns) == 0 {
			return nil
		}
	}
	if len(patterns) == 0 {
		return fmt.Errorf("at least one package pattern is required")
	}
	var initialCPU map[int]cpuTicks
	if opts.ExactMemorySlots > 0 {
		if opts.SealedPlacement == nil {
			initialCPU = readCPUTicks()
		}
		if opts.Executor == nil {
			if err := useExactMemoryScopes(&opts); err != nil {
				return err
			}
		}
	}
	if opts.UseSoakScopes && opts.Executor == nil {
		var reason string
		opts.soakExecutor, reason = localSoakExecutor(root, out)
		if reason != "" {
			fmt.Fprintf(os.Stderr, "go-shard: using machine swap counters for soaks: %s\n", reason)
		}
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.ResultCache != "" {
		cacheContext = ctx
		resultStore, err = openResultCache(ctx, root, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "go-shard: result cache unavailable: %v\n", err)
		}
	}
	packages, err := listPackages(ctx, root, patterns, opts)
	if err != nil {
		return err
	}
	var selectedPackages []goPackage
	seenSlug := map[string]string{}
	for _, pkg := range packages {
		if selection != nil && chosen[pkg.ImportPath] == nil {
			continue
		}
		if selection != nil && chosen[pkg.ImportPath].Dir != "" {
			selectedDir := defaultFile(root, chosen[pkg.ImportPath].Dir)
			if filepath.Clean(selectedDir) != filepath.Clean(pkg.Dir) {
				return fmt.Errorf("selected directory does not match package %s", pkg.ImportPath)
			}
		}
		if pkg.ImportPath == "tetra_language/tools/scriptstest/release_v10" {
			// This test uses MkdirTemp(.cache, "a-") for its Unix socket.
			socket := filepath.Join(root, ".cache", "a-1234567890", "docs", "socket")
			if len(socket) >= 108 {
				return fmt.Errorf("release_v10 socket path exceeds the Unix limit: %s", socket)
			}
		}
		if prior := seenSlug[slug(pkg.ImportPath)]; prior != "" {
			return fmt.Errorf("package slugs collide: %s and %s", prior, pkg.ImportPath)
		}
		seenSlug[slug(pkg.ImportPath)] = pkg.ImportPath
		selectedPackages = append(selectedPackages, pkg)
		delete(chosen, pkg.ImportPath)
	}
	if len(chosen) > 0 {
		return fmt.Errorf("selected packages do not match the requested patterns")
	}
	if opts.ExactMemorySlots > 0 && seenSlug[slug(tetraMemoryPackage)] != tetraMemoryPackage {
		return fmt.Errorf("exact memory patterns must include %s", tetraMemoryPackage)
	}
	if err := checkSealedLivePackages(externalByDir, selectedPackages); err != nil {
		return err
	}
	if opts.SkipInventory != "" {
		opts.ApproveSkip, err = inventorySkipApprover(root, skipEntries, selectedPackages)
		if err != nil {
			return err
		}
	}
	if opts.ResultCache != "" {
		if resultStore != nil {
			if opts.CacheResults && resultStore.restore(selectedPackages, &results, &tests) {
				return nil
			}
			if err := resultStore.invalidate(); err != nil {
				fmt.Fprintf(os.Stderr, "go-shard: could not clear the old result: %v\n", err)
				resultStore.lock.Close()
				resultStore = nil
			}
		}
		// The checkpoint uses one command path on a miss and on a fresh run.
		// Never fall back to unaccounted Go cache hits for prebuilt soak binaries.
		opts.CacheResults = false
	}
	// Restore the map after checking that all selected packages were found.
	if selection != nil {
		for i := range selection.Packages {
			item := &selection.Packages[i]
			chosen[item.ImportPath] = item
		}
	}
	// Prove whole-package omissions before compiling any package. Discovery is
	// conservative: an extra source name keeps that package on the fresh path.
	discovered := map[string][]string{}
	if len(opts.Omit) != 0 {
		if selection != nil {
			return fmt.Errorf("proof omissions cannot be combined with a selection file")
		}
		items, err := Discover(ctx, opts, patterns)
		if err != nil {
			return fmt.Errorf("discover omitted tests: %w", err)
		}
		for _, item := range items {
			discovered[item.ImportPath] = item.Tests
		}
		for path, names := range opts.Omit {
			available, ok := discovered[path]
			if !ok || len(names) == 0 {
				return fmt.Errorf("omitted package has no discovered tests: %s", path)
			}
			seen := map[string]bool{}
			for _, name := range names {
				if seen[name] || !containsName(available, name) {
					return fmt.Errorf("invalid omitted test %s/%s", path, name)
				}
				seen[name] = true
			}
		}
	}
	memory := readMemoryState
	if opts.memoryState != nil {
		memory = opts.memoryState
	}
	state, err := memory()
	if err != nil {
		return err
	}
	if state.Available <= reserveBytes {
		return fmt.Errorf("memory pressure: MemAvailable %d bytes is below reserve %d bytes",
			state.Available, reserveBytes)
	}
	results.MemoryBudget = state.Available - reserveBytes
	binaryDir, err = os.MkdirTemp(out, ".binaries-")
	if err != nil {
		return err
	}
	if capture := opts.MemoryEvidence; capture != nil {
		if err := capture.begin(root, opts); err != nil {
			capture.Err = err
			opts.MemoryEvidence = nil
		} else {
			capture.finish = func() {
				defer os.RemoveAll(binaryDir)
				capture.Err = capture.save(retained)
			}
		}
	}
	if opts.MemoryEvidence == nil && opts.exactCapture == nil {
		defer os.RemoveAll(binaryDir)
	}
	byPath := make(map[string]*packageResult)
	var prepJobs []shard
	var development []shard
	for _, pkg := range selectedPackages {
		results.Packages = append(results.Packages, packageResult{ImportPath: pkg.ImportPath,
			Dir: pkg.Dir, Outcome: "pass", Tests: []testResult{}, Failures: []string{}})
		if names := discovered[pkg.ImportPath]; len(names) > 0 &&
			len(names) == len(opts.Omit[pkg.ImportPath]) {
			results.Packages[len(results.Packages)-1].Outcome = "skip"
			tests.Packages[pkg.ImportPath] = append([]string{}, names...)
			continue
		}
		settings := cfg.settings(pkg.ImportPath)
		weight := max(settings.RSSMiB, 1024)
		if settings.RSSMiB == 0 {
			weight = 2048
		}
		if opts.Development && developmentBatchPackage(opts, settings, results.MemoryBudget) {
			names, err := developmentNames(pkg)
			if err != nil {
				return fmt.Errorf("inventory %s: %w", pkg.ImportPath, err)
			}
			development = append(development, shard{Package: pkg, Names: names,
				RSSMiB: settings.RSSMiB, ApprovedSkips: settings.ApprovedSkips})
			continue
		}
		var estimate float64
		for name, seconds := range durations.Packages[pkg.ImportPath] {
			if !strings.Contains(name, "/") {
				estimate += seconds
			}
		}
		prepJobs = append(prepJobs, shard{Package: pkg, RSSMiB: weight,
			Seconds: estimate, Env: settings.Env})
	}
	for i := range results.Packages {
		byPath[results.Packages[i].ImportPath] = &results.Packages[i]
	}
	var jobs []shard
	failed := false
	planned := make(map[string]bool)
	planPrepared := func(item jobResult) (_ []shard, planErr error) {
		pkg := byPath[item.Job.Package.ImportPath]
		defer func() {
			if (opts.PipelineExact || opts.Development) && planErr != nil {
				pkg.Outcome = "fail"
				pkg.Failures = append(pkg.Failures, planErr.Error())
			}
		}()
		planned[pkg.ImportPath] = true
		pkg.Seconds += item.Seconds
		if item.Err != nil {
			pkg.Outcome = "fail"
			pkg.Failures = append(pkg.Failures, item.Err.Error())
			failed = true
			return nil, nil
		}
		tests.Packages[pkg.ImportPath] = append([]string{}, item.Listed...)
		external := externalByDir[filepath.Clean(item.Job.Package.Dir)]
		externalNames, err := bindSealedLiveNames(item.Listed, external)
		if err != nil {
			return nil, err
		}
		for _, name := range opts.Omit[pkg.ImportPath] {
			if !containsName(item.Listed, name) {
				return nil, fmt.Errorf("omitted test not present in built test binary: %s/%s",
					pkg.ImportPath, name)
			}
		}
		if len(item.Job.Package.TestGoFiles)+len(item.Job.Package.XTestGoFiles) == 0 {
			if opts.ExactMemorySlots > 0 && pkg.ImportPath == tetraMemoryPackage {
				return nil, fmt.Errorf("the exact memory package has no test files")
			}
			pkg.Outcome = "skip"
			return nil, nil
		}
		if capture := opts.MemoryEvidence; capture != nil && pkg.ImportPath == tetraMemoryPackage {
			capture.bindBinary(item.Job.Binary)
		}
		if capture := opts.exactCapture; capture != nil && pkg.ImportPath == tetraMemoryPackage {
			capture.binary = item.Job.Binary
			capture.prepared, _ = os.Lstat(capture.binary)
		}
		names, selectErr := selectedNames(item.Listed, chosen[pkg.ImportPath])
		if selectErr != nil {
			pkg.Outcome = "fail"
			pkg.Failures = append(pkg.Failures, selectErr.Error())
			failed = true
			return nil, nil
		}
		settings := cfg.settings(pkg.ImportPath)
		if opts.standalone() && opts.TestParallel > 1 {
			settings.RSSMiB = max(settings.RSSMiB, settings.ParallelRSSMiB)
			settings.QuietTests = slices.Concat(settings.QuietTests, settings.ParallelQuietTests)
			settings.groupParallelQuiet = opts.Development
		}
		if settings.exactMemory != nil {
			for parent := range settings.exactMemory {
				if !containsName(item.Listed, parent) {
					return nil, fmt.Errorf("exact memory parent not present in the test binary: %s", parent)
				}
			}
			if len(names) == 0 {
				return nil, fmt.Errorf("no exact memory tests were selected")
			}
		}
		if selection != nil && chosen[pkg.ImportPath].Tests != nil && len(names) == 0 {
			pkg.Outcome = "skip"
			return nil, nil
		}
		groups, err := loadPinGroups(root, item.Job.Package, names)
		if err != nil {
			return nil, fmt.Errorf("load pin groups: %w", err)
		}
		settings.PinGroups = groups
		var soaks map[string]bool
		if settings.MemorySoaks {
			soaks, err = soakTests(item.Job.Package, settings.exactMemory)
			if err != nil {
				return nil, fmt.Errorf("classify memory soaks: %w", err)
			}
		}
		plan, err := planShards(item.Job.Package, names, durations.Packages[pkg.ImportPath],
			settings, soaks, opts.PerTestCover)
		if err != nil {
			return nil, err
		}
		ready := plan[:0]
		for i := range plan {
			if opts.ExactReadyFirst && len(plan[i].ExactMemory) > 0 {
				plan[i].readyLeaves, err = bindReadyMemory(plan[i], jobEnv(opts))
				if err != nil {
					return nil, err
				}
			}
			plan[i].Binary = item.Job.Binary
			plan[i].ApprovedSkips = settings.ApprovedSkips
			plan[i].Light = opts.LightRSSMiB > 0 && settings.RSSMiB > 0 &&
				plan[i].RSSMiB < opts.LightRSSMiB
			plan[i].Own = plan[i].Light && settings.OwnCPUs > 0 && !opts.PerTestCover &&
				!plan[i].Soak && !plan[i].Quiet
			plan[i].External = externalNames
			outside := 0
			for _, name := range plan[i].Names {
				if containsName(opts.Omit[pkg.ImportPath], name) {
					plan[i].Omit = append(plan[i].Omit, name)
					outside++
				} else if containsName(externalNames, name) {
					outside++
				}
			}
			if outside == len(plan[i].Names) && outside > 0 {
				continue
			}
			ready = append(ready, plan[i])
			if opts.exactCapture != nil && len(plan[i].ExactMemory) != 0 {
				exactPlan = append(exactPlan, plan[i])
			}
		}
		jobs = append(jobs, ready...)
		for _, entry := range external {
			results.ExternalTests = append(results.ExternalTests, externalTest{
				ID: entry.id, Disposition: "required_live",
			})
		}
		return ready, nil
	}
	var completed []jobResult
	var runErr error
	if opts.Development {
		var observed map[string]*developmentOutput
		completed, observed, runErr = runDevelopmentPipeline(ctx, root, out, binaryDir, opts,
			cfg, &results, prepJobs, development, memory, planPrepared)
		failed = checkDevelopmentBatch(root, opts, development, observed, byPath, tests.Packages) ||
			failed
	} else if opts.PipelineExact {
		completed, runErr = runExactPipeline(ctx, root, out, binaryDir, opts, &results,
			prepJobs, memory, planPrepared, initialCPU, cfg.exactCPUSet)
	} else {
		prepared, prepErr := prepareAll(ctx, root, out, binaryDir, opts, prepJobs,
			results.MemoryBudget, memory)
		for _, item := range prepared {
			if _, err := planPrepared(item); err != nil {
				return err
			}
		}
		if prepErr != nil {
			for i := range results.Packages {
				pkg := &results.Packages[i]
				if pkg.Outcome != "fail" {
					pkg.Outcome = "fail"
					pkg.Failures = append(pkg.Failures, "package execution did not complete")
				}
			}
			return fmt.Errorf("preparing packages: %w", prepErr)
		}
		if opts.ExactMemorySlots > 0 {
			cfg.exactCPUIdle = idleDuringPreparation(initialCPU, readCPUTicks())
			results.ExactCPUIdle = cfg.exactCPUIdle
		}
		if err := assignMasks(jobs, cfg); err != nil {
			return err
		}
		lanes, err := shardLanes(jobs, cfg.SlotLaneCPUs, opts.MaxHeavy, opts.MaxSlots)
		if err != nil {
			return err
		}
		meters, err := packageMeters(jobs, opts)
		if err != nil {
			return err
		}
		completed, runErr = scheduleLanes(ctx, jobs, opts.MaxHeavy, opts.MaxSlots, lanes,
			results.MemoryBudget, memory, func(ctx context.Context, job shard) jobResult {
				if meter := meters[job.Package.ImportPath]; meter != nil {
					return meter.run(ctx, job, func(job shard) jobResult {
						return runShard(ctx, out, opts, job)
					})
				}
				return runShard(ctx, out, opts, job)
			}, opts.TotalCPUBudgetSeconds)
	}
	if opts.PipelineExact || opts.Development {
		for _, job := range prepJobs {
			if !planned[job.Package.ImportPath] {
				pkg := byPath[job.Package.ImportPath]
				pkg.Outcome = "fail"
				pkg.Failures = append(pkg.Failures, "package preparation did not complete")
			}
		}
	}
	if opts.MemoryEvidence != nil || opts.exactCapture != nil {
		retained = completed
	}
	completedJobs := make(map[string]bool)
	for _, item := range completed {
		pkg := byPath[item.Job.Package.ImportPath]
		timing := shardTiming{Package: pkg.ImportPath,
			Index: item.Job.Index, Seconds: item.Seconds, CPUSeconds: item.CPUSeconds,
			MemoryPeak: item.MemoryPeak, Light: item.Job.Light}
		if opts.ExactMemorySlots > 0 || item.Job.Soak && opts.Development {
			timing.CPUs, timing.Swap = item.Job.Mask, item.Swap
		}
		if lane := item.Job.lane; lane != nil {
			timing.Lane, timing.CPUs = lane.ID, lane.CPUs
		}
		results.Shards = append(results.Shards, timing)
		completedJobs[fmt.Sprintf("%s:%d", pkg.ImportPath, item.Job.Index)] = true
		pkg.Seconds += item.Seconds
		pkg.CPUSeconds += item.CPUSeconds
		pkg.Tests = append(pkg.Tests, item.Tests...)
		pkg.Failures = append(pkg.Failures, item.Failures...)
		if item.Err != nil {
			pkg.Failures = append(pkg.Failures, item.Err.Error())
			failed = true
		}
		if len(item.Failures) > 0 || item.Err != nil {
			pkg.Outcome = "fail"
			failed = true
		}
	}
	sort.Slice(results.Shards, func(i, j int) bool {
		if results.Shards[i].Seconds != results.Shards[j].Seconds {
			return results.Shards[i].Seconds > results.Shards[j].Seconds
		}
		if results.Shards[i].Package != results.Shards[j].Package {
			return results.Shards[i].Package < results.Shards[j].Package
		}
		return results.Shards[i].Index < results.Shards[j].Index
	})
	for _, job := range jobs {
		key := fmt.Sprintf("%s:%d", job.Package.ImportPath, job.Index)
		if !completedJobs[key] {
			pkg := byPath[job.Package.ImportPath]
			pkg.Outcome = "fail"
			pkg.Failures = append(pkg.Failures, fmt.Sprintf("shard %d did not run", job.Index))
			failed = true
		}
	}
	for i := range results.Packages {
		pkg := &results.Packages[i]
		sort.Slice(pkg.Tests, func(i, j int) bool { return pkg.Tests[i].Name < pkg.Tests[j].Name })
		sort.Strings(pkg.Failures)
		if durations.Packages[pkg.ImportPath] == nil {
			durations.Packages[pkg.ImportPath] = map[string]float64{}
		}
		for _, test := range pkg.Tests {
			if !strings.Contains(test.Name, "/") {
				durations.Packages[pkg.ImportPath][test.Name] = test.Seconds
			}
		}
		if pkg.Outcome == "fail" {
			fmt.Fprintf(os.Stderr, "FAIL %s: %s\n", pkg.ImportPath, strings.Join(pkg.Failures, "; "))
		} else {
			fmt.Printf("%s %s (%.2fs)\n", pkg.Outcome, pkg.ImportPath, pkg.Seconds)
		}
	}
	if opts.WriteDurations != "" {
		if err := writeJSON(defaultFile(root, opts.WriteDurations), durations); err != nil {
			return fmt.Errorf("write durations: %w", err)
		}
	}
	if runErr != nil {
		return fmt.Errorf("running shards: %w", runErr)
	}
	if failed {
		return fmt.Errorf("one or more packages failed")
	}
	if len(results.ExternalTests) != len(liveIDs) {
		return fmt.Errorf("sealed exact run did not route every manifest live-only ID")
	}
	return nil
}
