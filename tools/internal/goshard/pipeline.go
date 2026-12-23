package goshard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type pipelineJob uint8

const (
	pipelineRun pipelineJob = iota
	pipelineBuild
	pipelineVet
	pipelineBuildOnly
	pipelineDevelopment
)

func pipelinePriority(job shard) int {
	switch {
	case len(job.ExactMemory) > 0,
		job.stage == pipelineBuild && job.Package.ImportPath == tetraMemoryPackage:
		return 2
	case job.stage == pipelineVet:
		return 1
	case job.stage == pipelineBuildOnly:
		return -1
	default:
		return 0
	}
}

func assignExactMasks(jobs []shard, native, regular []int) error {
	for i := range jobs {
		job := &jobs[i]
		switch {
		case job.Own || job.Soak && (job.Package.ImportPath != tetraMemoryPackage || job.Width != 0):
			return fmt.Errorf("unexpected CPU reservation in the exact memory layout: %s",
				job.Package.ImportPath)
		case job.Quiet:
		case job.Soak:
			job.Mask = native
		default:
			job.Mask = regular
		}
	}
	return nil
}

func runExactPipeline(ctx context.Context, root, out, binaryDir string, opts Options,
	results *runResults, prep []shard, memory func() (memoryState, error),
	plan func(jobResult) ([]shard, error), initialCPU map[int]cpuTicks, fixed []int,
) ([]jobResult, error) {
	placement := opts.SealedPlacement
	var cores []*cpuCore
	var native, regular []int
	if placement == nil {
		var err error
		cores, err = exactTopology(opts.exactCores)
		if err != nil {
			return nil, err
		}
		results.ExactCPUIdle = idleDuringPreparation(initialCPU, readCPUTicks())
		native, regular, err = exactMemoryCPUs(
			cores, opts.ExactMemorySlots, results.ExactCPUIdle, fixed,
		)
		if err != nil {
			return nil, err
		}
	}
	limit := min(opts.MaxHeavy, 3)
	if opts.MaxSlots > 0 {
		limit = min(limit, opts.MaxSlots)
	}
	memorySlots := int(results.MemoryBudget / (2048 << 20))
	buildSlots := max(1, min(limit, memorySlots))
	vetSlots := min(max(1, limit-1), memorySlots)
	var initial, ordinary []shard
	var vetPackages []string
	for _, job := range prep {
		job.Mask, job.stage = regular, pipelineBuild
		if job.Package.ImportPath == tetraMemoryPackage {
			job.Slots = buildSlots
			job.RSSMiB = max(job.RSSMiB, 2048*buildSlots)
			initial = append(initial, job)
			continue
		}
		ordinary = append(ordinary, job)
		vetPackages = append(vetPackages, job.Package.ImportPath)
	}
	if vetSlots > 0 && len(ordinary) > 0 {
		initial = append(initial, shard{stage: pipelineVet, Slots: vetSlots,
			RSSMiB: 2048 * vetSlots, Mask: regular})
	} else {
		initial = append(initial, ordinary...)
	}
	vetted := false
	var buildOnly []shard
	var buildOnlyPackages []string
	unblock := func(result jobResult) ([]shard, error) {
		if errors.Is(result.Err, errSealedPlacement) {
			return nil, result.Err
		}
		switch result.Job.stage {
		case pipelineVet:
			vetted = result.Err == nil
			if !vetted || !opts.BatchBuildOnly {
				return ordinary, nil
			}
			var next []shard
			batch := shard{stage: pipelineBuildOnly, Mask: regular}
			for _, job := range ordinary {
				if len(job.Package.TestGoFiles)+len(job.Package.XTestGoFiles) == 0 {
					buildOnly = append(buildOnly, job)
					buildOnlyPackages = append(buildOnlyPackages, job.Package.ImportPath)
					batch.RSSMiB = max(batch.RSSMiB, job.RSSMiB)
				} else {
					next = append(next, job)
				}
			}
			if len(buildOnly) < 2 {
				return ordinary, nil
			}
			return append(next, batch), nil
		case pipelineBuildOnly:
			if result.Err != nil {
				return buildOnly, nil
			}
			for _, job := range buildOnly {
				if next, err := plan(jobResult{Job: job}); err != nil || len(next) != 0 {
					return nil, fmt.Errorf("plan build-only package %s: jobs=%d: %v",
						job.Package.ImportPath, len(next), err)
				}
			}
			return nil, nil
		case pipelineBuild:
			jobs, err := plan(result)
			if err != nil {
				return nil, err
			}
			if placement == nil {
				assignQuietMasksOn(jobs, cores)
			}
			if err := assignExactMasks(jobs, native, regular); err != nil {
				return nil, err
			}
			meters, err := packageMeters(jobs, opts)
			if err != nil {
				return nil, err
			}
			for i := range jobs {
				jobs[i].meter = meters[jobs[i].Package.ImportPath]
			}
			return jobs, nil
		}
		return nil, nil
	}
	lanes := laneSet{sealed: placement, beforeQuiet: opts.BeforeSealedQuiet}
	completed, runErr := dispatch(ctx, initial, opts.MaxHeavy, limit, lanes, results.MemoryBudget,
		memory, func(ctx context.Context, job shard) jobResult {
			switch job.stage {
			case pipelineVet:
				started := time.Now()
				err := vetAll(ctx, root, out, opts, vetPackages, vetSlots, job.Mask, job.lane)
				return jobResult{Job: job, Err: err, Seconds: time.Since(started).Seconds()}
			case pipelineBuild:
				if job.Package.ImportPath == tetraMemoryPackage {
					return prepare(ctx, root, out, binaryDir, opts, job, false, buildSlots)
				}
				return prepare(ctx, root, out, binaryDir, opts, job, vetted, 0)
			case pipelineBuildOnly:
				return buildOnlyPackagesOnce(ctx, root, out, opts, job, buildOnlyPackages)
			default:
				if job.meter != nil {
					return job.meter.run(ctx, job, func(job shard) jobResult {
						return runShard(ctx, out, opts, job)
					})
				}
				return runShard(ctx, out, opts, job)
			}
		}, opts.TotalCPUBudgetSeconds, unblock)
	var ran []jobResult
	for _, item := range completed {
		job := item.Job
		entry := pipelineStage{Package: job.Package.ImportPath, Index: job.Index,
			Dispatched: item.Dispatched.UTC(), Seconds: item.Seconds,
			CPUs: job.Mask, CompilerSlots: slotNeed(job)}
		if job.lane != nil {
			entry.Lane, entry.CPUs = job.lane.ID, job.lane.CPUs
		}
		if item.Err != nil {
			entry.Error = item.Err.Error()
		}
		switch job.stage {
		case pipelineVet:
			entry.Stage = "shared-vet"
		case pipelineBuild:
			entry.Stage = "build-list"
		case pipelineBuildOnly:
			entry.Stage = "build-only"
			entry.Packages = buildOnlyPackages
		default:
			entry.Stage = "test"
			ran = append(ran, item)
		}
		results.Pipeline = append(results.Pipeline, entry)
	}
	sort.Slice(results.Pipeline, func(i, j int) bool {
		return results.Pipeline[i].Dispatched.Before(results.Pipeline[j].Dispatched)
	})
	return ran, runErr
}

func buildOnlyPackagesOnce(ctx context.Context, root, out string, opts Options,
	job shard, packages []string,
) (result jobResult) {
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	started := time.Now()
	result.Job = job
	defer func() { result.Seconds = time.Since(started).Seconds() }()
	log, err := os.Create(filepath.Join(out, "build", "build-only.log"))
	if err != nil {
		result.Err = err
		return result
	}
	defer log.Close()
	args := []string{"go", "test", "-c", "-vet=off", "-p=1", "-o", os.DevNull}
	argv := maskedCommand(job.Mask, append(args, packages...))
	_, result.Err = executeWeighted(ctx, opts, nil, slotNeed(job), "build no-test packages", root,
		argv, jobEnv(opts), job.RSSMiB, 0, log, log)
	return result
}
