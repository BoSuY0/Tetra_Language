package goshard

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type jobResult struct {
	Job          shard
	Seconds      float64
	Dispatched   time.Time
	CPUSeconds   float64
	MemoryPeak   int64
	Swap         *scopeSwap
	Tests        []testResult
	Listed       []string
	Failures     []string
	Err          error
	memoryLaunch *memoryLaunch
	exactLaunch  *exactMemoryLaunch
	development  map[string]*developmentOutput
}

func maskKey(mask []int) string {
	parts := make([]string, len(mask))
	for i, cpu := range mask {
		parts[i] = strconv.Itoa(cpu)
	}
	return strings.Join(parts, ",")
}

// assignMasks gives every soak shard CPUs of its own and all other jobs the
// rest. A package's soak shards take turns on its block of masks; each wide
// soak shard gets its own mask after the block. Masks that do not fit on a
// small machine overlap, and the scheduler then runs those shards in turn.
// Quiet shards take turns on the three fastest whole cores. Own shards take
// turns on their package's block of single CPUs, outside the regular pool.
func assignMasks(jobs []shard, cfg configFile) error {
	if err := assignQuietMasks(jobs); err != nil {
		return err
	}
	return assignReservedMasks(jobs, jobs, cfg)
}

// reserved describes the complete run, even when jobs from other packages are
// still being built. It keeps their CPUs free for later soak and own shards.
func assignReservedMasks(jobs, reserved []shard, cfg configFile) error {
	if settings := cfg.Packages[tetraMemoryPackage]; settings.exactMemory != nil {
		cores, err := exactTopology(cfg.exactCores)
		if err != nil {
			return err
		}
		native, regular, err := exactMemoryCPUs(cores, settings.SoakCPUs, cfg.exactCPUIdle, nil)
		if err != nil {
			return err
		}
		return assignExactMasks(jobs, native, regular)
	}
	block, wide, need, own := 0, 0, false, false
	for _, job := range reserved {
		own = own || job.Own
		if !job.Soak {
			continue
		}
		need = true
		if job.Width > 0 {
			wide += job.Width
			continue
		}
		settings := cfg.Packages[job.Package.ImportPath]
		block = max(block, max(1, settings.SoakCPUs)*max(1, settings.SoakShards))
	}
	if !need && !own {
		return nil
	}
	order, err := soakCPUOrder()
	if err != nil {
		return fmt.Errorf("determine soak CPU masks: %w", err)
	}
	pool := 0
	if need {
		if len(order) < 2 {
			return fmt.Errorf("soak isolation needs at least two CPUs")
		}
		pool = min(block+wide, len(order)-1)
	}
	block = min(block, pool)
	regular, own, err := assignOwnMasks(jobs, reserved, cfg, order[pool:])
	if err != nil {
		return err
	}
	if !need && !own {
		return nil
	}
	next := block
	assigned := make(map[string]int)
	for i := range jobs {
		job := &jobs[i]
		switch {
		case job.Quiet, job.Own:
		case !job.Soak:
			job.Mask = append([]int(nil), regular...)
		case job.Width > 0:
			width := min(job.Width, pool)
			next = min(next, pool-width)
			job.Mask = append([]int(nil), order[next:next+width]...)
			next += width
		default:
			settings := cfg.Packages[job.Package.ImportPath]
			width := max(1, settings.SoakCPUs)
			count := min(max(1, settings.SoakShards), block/width)
			if count == 0 {
				return fmt.Errorf("not enough CPUs for a %d-CPU soak mask and regular pool", width)
			}
			index := assigned[job.Package.ImportPath] % count
			assigned[job.Package.ImportPath]++
			job.Mask = append([]int(nil), order[index*width:(index+1)*width]...)
		}
	}
	return nil
}

// assignOwnMasks gives every own shard one CPU of its package's block and
// returns the regular pool that is left of rest. The blocks are the slowest
// whole cores of rest. When the blocks would leave the regular pool smaller
// than they are, no shard keeps a CPU of its own and the answer is false.
func assignOwnMasks(jobs, reserved []shard, cfg configFile, rest []int) ([]int, bool, error) {
	base, total := make(map[string]int), 0
	for _, job := range reserved {
		path := job.Package.ImportPath
		if _, seen := base[path]; job.Own && !seen {
			base[path] = total
			total += max(1, cfg.Packages[path].OwnCPUs)
		}
	}
	if total == 0 {
		return rest, false, nil
	}
	if 2*total > len(rest) {
		for i := range jobs {
			jobs[i].Own = false
		}
		return rest, false, nil
	}
	cores, err := cpuCores()
	if err != nil {
		return nil, false, fmt.Errorf("determine own CPU masks: %w", err)
	}
	sortSlowFirst(cores)
	inRest := make(map[int]bool, len(rest))
	for _, cpu := range rest {
		inRest[cpu] = true
	}
	var blocks []int
	taken := make(map[int]bool, total)
	for _, core := range cores {
		for _, cpu := range core.cpus {
			if inRest[cpu] && len(blocks) < total {
				blocks = append(blocks, cpu)
				taken[cpu] = true
			}
		}
	}
	var regular []int
	for _, cpu := range rest {
		if !taken[cpu] {
			regular = append(regular, cpu)
		}
	}
	turn := make(map[string]int)
	for i := range jobs {
		if !jobs[i].Own {
			continue
		}
		path := jobs[i].Package.ImportPath
		width := max(1, cfg.Packages[path].OwnCPUs)
		jobs[i].Mask = []int{blocks[base[path]+turn[path]%width]}
		turn[path]++
	}
	return regular, true, nil
}

// quietCores is the number of quiet shards that may run at once. More busy cores
// pull the machine's clock speed down, which is what a quiet shard must avoid.
const quietCores = 3

func assignQuietMasks(jobs []shard) error {
	for _, job := range jobs {
		if job.Quiet {
			cores, err := cpuCores()
			if err != nil {
				return fmt.Errorf("determine quiet CPU masks: %w", err)
			}
			assignQuietMasksOn(jobs, cores)
			break
		}
	}
	return nil
}

func assignQuietMasksOn(jobs []shard, cores []*cpuCore) {
	var quiet []int
	for i := range jobs {
		if jobs[i].Quiet {
			quiet = append(quiet, i)
		}
	}
	cores = append([]*cpuCore(nil), cores...)
	sortSlowFirst(cores)
	// The longest shard first, each on the core with the least work so far.
	sort.SliceStable(quiet, func(a, b int) bool {
		return jobs[quiet[a]].Seconds > jobs[quiet[b]].Seconds
	})
	load := make([]float64, min(quietCores, len(cores)))
	for _, i := range quiet {
		least := 0
		for core := range load {
			if load[core] < load[least] {
				least = core
			}
		}
		jobs[i].Mask = append([]int(nil), cores[len(cores)-1-least].cpus...)
		load[least] += max(jobs[i].Seconds, 1)
	}
}

// laneSet gives the jobs of the regular pool CPUs of their own while they run.
type laneSet struct {
	slot, light [][]int
	sealed      *SealedPlacement
	beforeQuiet func(context.Context) error
	development *developmentSlots
}

type developmentSlots struct{ builds, tests int }

func (l laneSet) active() bool { return len(l.slot) > 0 && len(l.light) > 0 }

// regularLanes cuts the regular pool into one lane per compiler slot, each of
// whole fastest cores with at least laneCPUs threads, and up to lights lanes
// for light jobs from the remaining CPUs. It returns no lanes when the pool is
// too small; the jobs then share the pool as before.
func regularLanes(regular []int, cores []*cpuCore, laneCPUs, slots, lights int) laneSet {
	if laneCPUs <= 0 || slots <= 0 || lights <= 0 {
		return laneSet{}
	}
	inPool := make(map[int]bool, len(regular))
	for _, cpu := range regular {
		inPool[cpu] = true
	}
	var pool []*cpuCore
	for _, core := range cores {
		part := &cpuCore{freq: core.freq}
		for _, cpu := range core.cpus {
			if inPool[cpu] {
				part.cpus = append(part.cpus, cpu)
			}
		}
		if len(part.cpus) > 0 {
			pool = append(pool, part)
		}
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].freq > pool[j].freq })
	var lanes laneSet
	for range slots {
		var lane []int
		for len(lane) < laneCPUs && len(pool) > 0 {
			lane = append(lane, pool[0].cpus...)
			pool = pool[1:]
		}
		if len(lane) < laneCPUs {
			return laneSet{}
		}
		lanes.slot = append(lanes.slot, lane)
	}
	rest := threadOrder(pool)
	count := min(lights, len(rest))
	if count == 0 {
		return laneSet{}
	}
	lanes.light = make([][]int, count)
	for i, cpu := range rest {
		lanes.light[i%count] = append(lanes.light[i%count], cpu)
	}
	return lanes
}

// shardLanes builds the lanes of a planned run from its masks: the regular pool
// is the mask assignMasks gave the jobs that are neither soak nor quiet, or
// every allowed CPU when there are no masks. Light places not held by a soak
// mask become light lanes.
func shardLanes(jobs []shard, laneCPUs, maxHeavy, maxSlots int) (laneSet, error) {
	if laneCPUs <= 0 || maxSlots <= 0 {
		return laneSet{}, nil
	}
	cores, err := cpuCores()
	if err != nil {
		return laneSet{}, fmt.Errorf("determine CPU lanes: %w", err)
	}
	var regular []int
	soakMasks := make(map[string]bool)
	found := false
	for _, job := range jobs {
		switch {
		case job.Soak:
			soakMasks[maskKey(job.Mask)] = true
		case !job.Quiet && !job.Own && len(job.Mask) > 0 && !found:
			regular, found = job.Mask, true
		}
	}
	if !found {
		for _, core := range cores {
			regular = append(regular, core.cpus...)
		}
	}
	return regularLanes(regular, cores, laneCPUs, maxSlots,
		maxHeavy-maxSlots-len(soakMasks)), nil
}

// schedule keeps the longest ready jobs first, within RSS and CPU-mask limits.
func schedule(ctx context.Context, jobs []shard, maxHeavy int, budget uint64,
	memory func() (memoryState, error), run func(context.Context, shard) jobResult,
	cpuLimit ...float64,
) ([]jobResult, error) {
	ceiling := float64(0)
	if len(cpuLimit) != 0 {
		ceiling = cpuLimit[0]
	}
	return scheduleSlots(ctx, jobs, maxHeavy, 0, budget, memory, run, ceiling)
}

// slotNeed is the number of compiler slots a job holds while it runs.
func slotNeed(job shard) int {
	if job.Light {
		return 0
	}
	return max(job.Slots, 1)
}

// scheduleSlots is schedule with a second limit: jobs that are not light hold
// at most maxSlots compiler slots between them, and light jobs take at most the
// other maxHeavy-maxSlots places. Zero maxSlots sets no such limit.
func scheduleSlots(ctx context.Context, jobs []shard, maxHeavy, maxSlots int, budget uint64,
	memory func() (memoryState, error), run func(context.Context, shard) jobResult,
	ceiling float64,
) ([]jobResult, error) {
	return scheduleLanes(ctx, jobs, maxHeavy, maxSlots, laneSet{}, budget, memory, run, ceiling)
}

func jobKey(job shard) string { return fmt.Sprintf("%s:%d", job.Package.ImportPath, job.Index) }

// scheduleLanes is scheduleSlots with two more rules. With lanes, a job that is
// neither soak nor quiet runs only on a free lane of its kind and is masked to
// it. A quiet job starts only after every other job has ended.
func scheduleLanes(ctx context.Context, jobs []shard, maxHeavy, maxSlots int, lanes laneSet,
	budget uint64, memory func() (memoryState, error),
	run func(context.Context, shard) jobResult, ceiling float64,
) ([]jobResult, error) {
	return dispatch(ctx, jobs, maxHeavy, maxSlots, lanes, budget, memory, run, ceiling, nil)
}

func dispatch(ctx context.Context, jobs []shard, maxHeavy, maxSlots int, lanes laneSet,
	budget uint64, memory func() (memoryState, error),
	run func(context.Context, shard) jobResult, ceiling float64,
	unblock func(jobResult) ([]shard, error),
) ([]jobResult, error) {
	if ceiling < 0 || math.IsNaN(ceiling) || math.IsInf(ceiling, 0) {
		return nil, fmt.Errorf("invalid aggregate CPU budget")
	}
	checked := unblock != nil || lanes.sealed != nil
	buildNeed := slotNeed
	if lanes.development != nil {
		buildNeed = func(job shard) int {
			if job.stage == pipelineBuild {
				return 1
			}
			return 0
		}
	}
	if lanes.sealed != nil && lanes.beforeQuiet == nil {
		return nil, fmt.Errorf("sealed dispatch requires the outer pre-quiet callback")
	}
	var queue []shard
	loud, pendingBuilds := 0, 0
	startedPackages := make(map[string]bool)
	// Soaks have their own CPU masks and RSS reservations. Do not leave
	// those CPUs idle to reserve regular test slots for other packages.
	regularTest := func(job shard) bool {
		return job.stage == pipelineRun && (lanes.development == nil || !job.Soak)
	}
	priority := func(job shard) int {
		if lanes.development == nil {
			return pipelinePriority(job)
		}
		switch {
		case job.stage == pipelineDevelopment:
			return 3
		case job.stage == pipelineBuild:
			return 2
		case !job.Quiet && !startedPackages[job.Package.ImportPath]:
			// Let each ready package enter the run queue before giving all
			// its slots to one package. Each group is ordered by LPT.
			return 1
		default:
			return 0
		}
	}
	sortQueue := func() {
		sort.SliceStable(queue, func(i, j int) bool {
			a, b := priority(queue[i]), priority(queue[j])
			if a != b {
				return a > b
			}
			return queue[i].Seconds > queue[j].Seconds
		})
	}
	enqueue := func(jobs []shard) error {
		if len(jobs) == 0 {
			return nil
		}
		for _, job := range jobs {
			if uint64(job.RSSMiB)*1024*1024 > budget {
				return fmt.Errorf("%s shard %d needs %d MiB, over the memory budget",
					job.Package.ImportPath, job.Index, job.RSSMiB)
			}
			if checked && maxSlots > 0 &&
				(slotNeed(job) > maxSlots || job.Light && maxSlots == maxHeavy) {
				return fmt.Errorf("%s shard %d cannot fit the compiler slot budget",
					job.Package.ImportPath, job.Index)
			}
		}
		for _, job := range jobs {
			if !job.Quiet {
				loud++
			}
			if lanes.development != nil && job.stage == pipelineBuild {
				pendingBuilds++
			}
		}
		queue = append(queue, jobs...)
		sortQueue()
		return nil
	}
	if err := enqueue(jobs); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan jobResult, maxHeavy)
	var results []jobResult
	used := uint64(0)
	running, slots, lights, tests := 0, 0, 0, 0
	runningTests := make(map[string]int)
	soakCPUs := make(map[int]bool)
	sealedBusy := make(map[string]bool)
	slotBusy, lightBusy := make([]bool, len(lanes.slot)), make([]bool, len(lanes.light))
	held := make(map[string]func())
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var stopErr error
	var cpu float64
	cpuExceeded := false
	quietReady := lanes.sealed == nil
	quietPlaced := lanes.development == nil
	for len(queue) > 0 || running > 0 || !quietReady {
		if stopErr == nil && ctx.Err() != nil {
			stopErr = ctx.Err()
			cancel()
		}
		if stopErr == nil && !quietReady && loud == 0 {
			err := lanes.beforeQuiet(ctx)
			if err == nil {
				err = ctx.Err()
			}
			if err != nil {
				stopErr = fmt.Errorf("begin sealed quiet phase: %w", err)
				cancel()
			}
			quietReady = true
			if len(queue) == 0 && running == 0 {
				break
			}
		}
		if stopErr == nil && !quietPlaced && loud == 0 {
			if err := assignQuietMasks(queue); err != nil {
				stopErr = err
				cancel()
			}
			quietPlaced = true
		}
		admitted := false
		if stopErr == nil && len(queue) > 0 && running < maxHeavy {
			state, err := memory()
			switch {
			case err != nil:
				stopErr = err
				cancel()
			case state.Available < reserveBytes:
				stopErr = fmt.Errorf("memory pressure: MemAvailable %d bytes is below reserve %d bytes",
					state.Available, reserveBytes)
				cancel()
			case state.Pressure < 0 || math.IsNaN(state.Pressure) || math.IsInf(state.Pressure, 0):
				stopErr = fmt.Errorf("memory pressure: invalid PSI some avg10 %v", state.Pressure)
				cancel()
			case state.Pressure > 10:
				stopErr = fmt.Errorf("memory pressure: PSI some avg10 %.2f exceeds 10.00",
					state.Pressure)
				cancel()
			default:
				for i, job := range queue {
					weight := uint64(job.RSSMiB) * 1024 * 1024
					conflict := job.Quiet && (loud > 0 || !quietReady)
					if job.Soak || job.Quiet || job.Own {
						for _, cpu := range job.Mask {
							conflict = conflict || soakCPUs[cpu]
						}
					}
					if used+weight > budget || conflict {
						continue
					}
					if limits := lanes.development; limits != nil {
						if weight > state.Available-reserveBytes ||
							slots+buildNeed(job) > limits.builds {
							continue
						}
						// Leave capacity for the first jobs of packages still building.
						if regularTest(job) && (tests >= limits.tests ||
							pendingBuilds > 0 && runningTests[job.Package.ImportPath] > 0) {
							continue
						}
					}
					if maxSlots > 0 && (slots+slotNeed(job) > maxSlots ||
						(job.Light && lights >= maxHeavy-maxSlots)) {
						continue
					}
					if lanes.sealed != nil {
						eligible := lanes.sealed.eligible(job)
						for i := range eligible {
							if !sealedBusy[eligible[i].ID] {
								job.lane = &eligible[i]
								break
							}
						}
						if job.lane == nil {
							continue
						}
						sealedBusy[job.lane.ID] = true
					} else if lanes.active() && !job.Soak && !job.Quiet && !job.Own {
						masks, busy := lanes.light, lightBusy
						if slotNeed(job) > 0 {
							masks, busy = lanes.slot, slotBusy
						}
						free := -1
						for lane := range busy {
							if !busy[lane] {
								free = lane
								break
							}
						}
						if free < 0 {
							continue
						}
						busy[free] = true
						job.Mask = append([]int(nil), masks[free]...)
						held[jobKey(job)] = func() { busy[free] = false }
					}
					queue = append(queue[:i], queue[i+1:]...)
					used += weight
					slots += buildNeed(job)
					if regularTest(job) {
						tests++
						path := job.Package.ImportPath
						runningTests[path]++
						if lanes.development != nil && !startedPackages[path] {
							startedPackages[path] = true
							sortQueue()
						}
					}
					if job.Light {
						lights++
					}
					if job.Soak || job.Quiet || job.Own {
						for _, cpu := range job.Mask {
							soakCPUs[cpu] = true
						}
					}
					running++
					go func(j shard, dispatched time.Time) {
						result := run(ctx, j)
						result.Dispatched = dispatched
						done <- result
					}(job, time.Now())
					admitted = true
					break
				}
			}
		}
		if admitted {
			continue
		}
		if running == 0 && (stopErr != nil || checked) {
			if stopErr == nil {
				stopErr = fmt.Errorf("no queued job fits the available admission capacity")
			}
			break
		}
		select {
		case result := <-done:
			running--
			slots -= buildNeed(result.Job)
			if regularTest(result.Job) {
				tests--
				runningTests[result.Job.Package.ImportPath]--
			}
			if lanes.development != nil && result.Job.stage == pipelineBuild {
				pendingBuilds--
			}
			if result.Job.Light {
				lights--
			}
			used -= uint64(result.Job.RSSMiB) * 1024 * 1024
			if result.Job.Soak || result.Job.Quiet || result.Job.Own {
				for _, cpu := range result.Job.Mask {
					delete(soakCPUs, cpu)
				}
			}
			if !result.Job.Quiet {
				loud--
			}
			if result.Job.lane != nil {
				delete(sealedBusy, result.Job.lane.ID)
			}
			if release := held[jobKey(result.Job)]; release != nil {
				release()
				delete(held, jobKey(result.Job))
			}
			results = append(results, result)
			if result.CPUSeconds < 0 || math.IsNaN(result.CPUSeconds) ||
				math.IsInf(result.CPUSeconds, 0) {
				stopErr = fmt.Errorf("invalid aggregate CPU accounting")
			} else {
				cpu += result.CPUSeconds
				if ceiling > 0 && cpu >= ceiling {
					cpuExceeded = true
				}
			}
			if cpuExceeded {
				stopErr = fmt.Errorf("aggregate CPU budget reached: %.3f seconds; ceiling %.3f",
					cpu, ceiling)
			}
			if unblock != nil && stopErr == nil && ctx.Err() == nil {
				children, err := unblock(result)
				if err == nil {
					err = enqueue(children)
				}
				if err != nil {
					stopErr = err
					cancel()
				}
			}
		case <-tick.C:
		case <-ctx.Done():
			if stopErr == nil {
				stopErr = ctx.Err()
				cancel()
			}
		}
	}
	if checked && stopErr == nil {
		stopErr = ctx.Err()
	}
	return results, stopErr
}
