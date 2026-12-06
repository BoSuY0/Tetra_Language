package goshard

import (
	"context"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestScheduleLongestFirstAndBudget(t *testing.T) {
	jobs := []shard{
		{Package: goPackage{ImportPath: "short"}, Seconds: 1, RSSMiB: 1},
		{Package: goPackage{ImportPath: "long"}, Seconds: 10, RSSMiB: 1},
		{Package: goPackage{ImportPath: "medium"}, Seconds: 5, RSSMiB: 1},
	}
	state := func() (memoryState, error) {
		return memoryState{Available: reserveBytes + 4*1024*1024}, nil
	}
	var order []string
	results, err := schedule(context.Background(), jobs, 1, 4*1024*1024, state,
		func(_ context.Context, job shard) jobResult {
			order = append(order, job.Package.ImportPath)
			return jobResult{Job: job}
		})
	want := []string{"long", "medium", "short"}
	if err != nil || len(results) != 3 || !reflect.DeepEqual(order, want) {
		t.Fatalf("order=%v, results=%d, err=%v", order, len(results), err)
	}
	if _, err := schedule(context.Background(), jobs, 1, 1, state, nil); err == nil {
		t.Fatal("accepted a job larger than the memory budget")
	}
}

func TestDevelopmentPipelineRunsReadyTestsWhileBuildAndBatchAreBusy(t *testing.T) {
	makeJob := func(name string, stage pipelineJob, seconds float64) shard {
		return shard{Package: goPackage{ImportPath: name}, stage: stage, Seconds: seconds, RSSMiB: 1}
	}
	prepare := makeJob("first", pipelineBuild, 60)
	batch := makeJob("batch", pipelineDevelopment, 0)
	next := makeJob("second", pipelineBuild, 10)
	long, short := makeJob("long", pipelineRun, 30), makeJob("short", pipelineRun, 20)
	batchStarted, buildStarted, tested := make(chan struct{}), make(chan struct{}), make(chan struct{})
	wait := func(ctx context.Context, ch <-chan struct{}) error {
		select {
		case <-ch:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const budget = 3 << 20
	memory := func() (memoryState, error) {
		return memoryState{Available: reserveBytes + budget}, nil
	}
	lanes := laneSet{development: &developmentSlots{builds: 1, tests: 1}}
	results, err := dispatch(ctx, []shard{prepare, batch}, 4, 0, lanes, budget, memory,
		func(ctx context.Context, job shard) (result jobResult) {
			result.Job = job
			switch job.Package.ImportPath {
			case "first":
				result.Err = wait(ctx, batchStarted)
			case "batch":
				close(batchStarted)
				result.Err = wait(ctx, tested)
			case "second":
				close(buildStarted)
				result.Err = wait(ctx, tested)
			case "long":
				result.Err = wait(ctx, buildStarted)
				close(tested)
			default:
				select {
				case <-tested:
				default:
					t.Error("short test ran before the long test finished")
				}
			}
			return
		}, 0, func(result jobResult) ([]shard, error) {
			if result.Job.Package.ImportPath == "first" {
				return []shard{short, next, long}, result.Err
			}
			return nil, result.Err
		})
	if err != nil || len(results) != 5 {
		t.Fatalf("development pipeline ran %d jobs: %v", len(results), err)
	}
}

func TestDevelopmentSoaksCanRunBesideRegularSlots(t *testing.T) {
	pkg := goPackage{ImportPath: "fixture"}
	tests := []shard{
		{Package: pkg, stage: pipelineRun, RSSMiB: 1, Seconds: 2},
		{Package: pkg, stage: pipelineRun, RSSMiB: 1, Index: 1, Soak: true, Mask: []int{0}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	soakStarted := make(chan struct{})
	lanes := laneSet{development: &developmentSlots{builds: 1, tests: 1}}
	results, err := dispatch(ctx, tests, 2, 0, lanes, 2<<20, fixtureMemory,
		func(ctx context.Context, job shard) jobResult {
			result := jobResult{Job: job}
			if job.Soak {
				close(soakStarted)
				return result
			}
			select {
			case <-soakStarted:
			case <-ctx.Done():
				result.Err = ctx.Err()
			}
			return result
		}, 0, nil)
	if err != nil || len(results) != 2 || results[0].Err != nil || results[1].Err != nil {
		t.Fatalf("soak could not start beside the regular job: %v, %+v", err, results)
	}
}

func TestDevelopmentAdmissionUsesCurrentMemoryHeadroom(t *testing.T) {
	const mib = 1 << 20
	jobs := []shard{
		{Package: goPackage{ImportPath: "large"}, Seconds: 10, RSSMiB: 2},
		{Package: goPackage{ImportPath: "small"}, Seconds: 1, RSSMiB: 1},
	}
	available := reserveBytes + mib
	lanes := laneSet{development: &developmentSlots{builds: 1, tests: 2}}
	memory := func() (memoryState, error) { return memoryState{Available: available}, nil }
	results, err := dispatch(context.Background(), jobs, 2, 0, lanes, 3*mib, memory,
		func(_ context.Context, job shard) jobResult { return jobResult{Job: job} }, 0,
		func(_ jobResult) ([]shard, error) {
			available += mib
			return nil, nil
		})
	if err != nil || len(results) != 2 || results[0].Job.Package.ImportPath != "small" {
		t.Fatalf("admission did not wait for available memory: %+v, %v", results, err)
	}
}

func TestScheduleAggregateCPUBudgetStopsNewShards(t *testing.T) {
	jobs := []shard{
		{Index: 1, RSSMiB: 1}, {Index: 2, RSSMiB: 1}, {Index: 3, RSSMiB: 1},
	}
	started := make(chan int, len(jobs))
	release := make(chan struct{})
	type outcome struct {
		results []jobResult
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		results, err := schedule(context.Background(), jobs, 2, 4*1024*1024,
			func() (memoryState, error) { return memoryState{Available: reserveBytes + 1}, nil },
			func(ctx context.Context, job shard) jobResult {
				started <- job.Index
				<-release
				return jobResult{Job: job, CPUSeconds: 5, Err: ctx.Err()}
			}, 5)
		done <- outcome{results, err}
	}()
	<-started
	<-started
	close(release)
	got := <-done
	if len(got.results) != 2 || got.err == nil ||
		!strings.Contains(got.err.Error(), "10.000 seconds; ceiling 5.000") {
		t.Fatalf("results=%+v err=%v", got.results, got.err)
	}
	for _, result := range got.results {
		if result.Err != nil {
			t.Fatalf("running shard was canceled: %v", result.Err)
		}
	}
	select {
	case third := <-started:
		t.Fatalf("shard %d started after the ceiling", third)
	default:
	}
}

func TestScheduleStopsAdmissionOnPressure(t *testing.T) {
	for _, tc := range []struct {
		state memoryState
		want  string
	}{
		{memoryState{Available: reserveBytes - 1}, "MemAvailable"},
		{memoryState{Available: reserveBytes + 100, Pressure: 10.1}, "PSI some avg10"},
		{memoryState{Available: reserveBytes + 100, Pressure: math.NaN()}, "invalid PSI"},
	} {
		admitted := false
		_, err := schedule(context.Background(), []shard{{RSSMiB: 1}}, 1, 2*1024*1024,
			func() (memoryState, error) { return tc.state, nil },
			func(_ context.Context, job shard) jobResult {
				admitted = true
				return jobResult{Job: job}
			})
		if err == nil || admitted || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("guard did not stop admission: state=%+v admitted=%v err=%v",
				tc.state, admitted, err)
		}
	}
}

func TestScheduleAllowsSwapInWithoutPressure(t *testing.T) {
	admitted := false
	_, err := schedule(context.Background(), []shard{{RSSMiB: 1}}, 1, 2*1024*1024,
		func() (memoryState, error) {
			return memoryState{Available: reserveBytes + 1, Pressure: 0}, nil
		}, func(_ context.Context, job shard) jobResult {
			admitted = true
			return jobResult{Job: job}
		})
	if err != nil || !admitted {
		t.Fatalf("swap-independent admission: admitted=%v err=%v", admitted, err)
	}
}

func TestAssignMasksSeparatesSoaksFromOtherJobs(t *testing.T) {
	order, err := soakCPUOrder()
	if err != nil || len(order) < 3 {
		t.Skipf("three allowed CPUs are needed: %v", err)
	}
	jobs := []shard{
		{Package: goPackage{ImportPath: "first"}, Soak: true},
		{Package: goPackage{ImportPath: "second"}, Soak: true},
		{Package: goPackage{ImportPath: "regular"}},
	}
	cfg := configFile{Packages: map[string]packageConfig{
		"first":  {SoakShards: 2, SoakCPUs: 1},
		"second": {SoakShards: 1, SoakCPUs: 2},
	}}
	if err := assignMasks(jobs, cfg); err != nil {
		t.Fatal(err)
	}
	regular := make(map[int]bool)
	for _, cpu := range jobs[2].Mask {
		regular[cpu] = true
	}
	if len(regular) == 0 {
		t.Fatal("regular pool is empty")
	}
	for _, job := range jobs[:2] {
		if len(job.Mask) == 0 {
			t.Fatal("soak mask is empty")
		}
		for _, cpu := range job.Mask {
			if regular[cpu] {
				t.Fatalf("soak CPU %d also belongs to the regular pool", cpu)
			}
		}
	}
}

func TestAssignMasksGivesWideSoaksTheirOwnCPUs(t *testing.T) {
	order, err := soakCPUOrder()
	if err != nil || len(order) < 8 {
		t.Skipf("eight allowed CPUs are needed: %v", err)
	}
	jobs := []shard{
		{Package: goPackage{ImportPath: "p"}, Soak: true},
		{Package: goPackage{ImportPath: "p"}, Soak: true, Width: 3},
		{Package: goPackage{ImportPath: "p"}, Soak: true},
		{Package: goPackage{ImportPath: "p"}, Soak: true},
		{Package: goPackage{ImportPath: "regular"}},
	}
	cfg := configFile{Packages: map[string]packageConfig{"p": {SoakShards: 2, SoakCPUs: 2}}}
	if err := assignMasks(jobs, cfg); err != nil {
		t.Fatal(err)
	}
	// Two masks of two CPUs, then the wide mask, then the regular pool; the third
	// package soak shard takes its turn on the first mask.
	want := [][]int{order[0:2], order[4:7], order[2:4], order[0:2], order[7:]}
	for i, job := range jobs {
		if !reflect.DeepEqual(job.Mask, want[i]) {
			t.Fatalf("job %d mask = %v, want %v", i, job.Mask, want[i])
		}
	}
}

func TestAssignMasksOverlapsWhenTheMachineIsSmall(t *testing.T) {
	order, err := soakCPUOrder()
	if err != nil || len(order) < 3 {
		t.Skipf("three allowed CPUs are needed: %v", err)
	}
	width := len(order)
	jobs := []shard{
		{Package: goPackage{ImportPath: "p"}, Soak: true},
		{Package: goPackage{ImportPath: "p"}, Soak: true, Width: width},
		{Package: goPackage{ImportPath: "regular"}},
	}
	cfg := configFile{Packages: map[string]packageConfig{"p": {SoakShards: 1, SoakCPUs: 1}}}
	if err := assignMasks(jobs, cfg); err != nil {
		t.Fatal(err)
	}
	// The wide shard cannot have every CPU: it takes the whole soak pool, which
	// includes the other soak shard's CPU, and one CPU stays regular.
	if !reflect.DeepEqual(jobs[0].Mask, order[0:1]) ||
		!reflect.DeepEqual(jobs[1].Mask, order[0:width-1]) ||
		!reflect.DeepEqual(jobs[2].Mask, order[width-1:]) {
		t.Fatalf("masks = %v %v %v", jobs[0].Mask, jobs[1].Mask, jobs[2].Mask)
	}
}

func TestSoakCPUOrderPutsSlowCoresFirst(t *testing.T) {
	cores := []*cpuCore{{cpus: []int{0, 1}, freq: 5}, {cpus: []int{2, 3}, freq: 5},
		{cpus: []int{4}, freq: 4}, {cpus: []int{5}, freq: 4}}
	sortSlowFirst(cores)
	if got, want := threadOrder(cores), []int{4, 5, 0, 2, 1, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestScheduleDoesNotOverlapSoakMasks(t *testing.T) {
	jobs := []shard{
		{Package: goPackage{ImportPath: "first"}, Soak: true, Mask: []int{1, 2}, RSSMiB: 1},
		{Package: goPackage{ImportPath: "second"}, Soak: true, Mask: []int{2, 3}, RSSMiB: 1},
	}
	started := make(chan string, 2)
	release := make(chan struct{}, 2)
	done := make(chan error, 1)
	go func() {
		_, err := schedule(context.Background(), jobs, 2, 4*1024*1024,
			func() (memoryState, error) { return memoryState{Available: reserveBytes + 1}, nil },
			func(_ context.Context, job shard) jobResult {
				started <- job.Package.ImportPath
				<-release
				return jobResult{Job: job}
			})
		done <- err
	}()
	<-started
	select {
	case second := <-started:
		release <- struct{}{}
		release <- struct{}{}
		<-done
		t.Fatalf("overlapping soak %s started while another was running", second)
	case <-time.After(100 * time.Millisecond):
	}
	release <- struct{}{}
	<-started
	release <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestScheduleSlotsLimitsSlotAndLightJobsApart(t *testing.T) {
	var jobs []shard
	for i := 0; i < 6; i++ {
		jobs = append(jobs, shard{Index: i, RSSMiB: 1, Seconds: float64(20 - i)})
		jobs = append(jobs, shard{Index: 10 + i, RSSMiB: 1, Light: true, Seconds: float64(40 - i)})
	}
	var mu sync.Mutex
	slots, lights, maxSlots, maxLights := 0, 0, 0, 0
	results, err := scheduleSlots(context.Background(), jobs, 5, 2, 64*1024*1024,
		func() (memoryState, error) { return memoryState{Available: reserveBytes + 1}, nil },
		func(ctx context.Context, job shard) jobResult {
			mu.Lock()
			if job.Light {
				lights++
			} else {
				slots++
			}
			maxSlots, maxLights = max(maxSlots, slots), max(maxLights, lights)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			if job.Light {
				lights--
			} else {
				slots--
			}
			mu.Unlock()
			return jobResult{Job: job}
		}, 0)
	if err != nil || len(results) != len(jobs) {
		t.Fatalf("results=%d err=%v", len(results), err)
	}
	// Two slot jobs and three light jobs fill the five places; neither kind
	// takes a place of the other.
	if maxSlots != 2 || maxLights != 3 {
		t.Fatalf("peak slot jobs = %d, peak light jobs = %d; want 2 and 3", maxSlots, maxLights)
	}
}

func TestSlotNeed(t *testing.T) {
	for _, tc := range []struct {
		job  shard
		want int
	}{{shard{}, 1}, {shard{Slots: 3}, 3}, {shard{Light: true, Slots: 3}, 0}} {
		if got := slotNeed(tc.job); got != tc.want {
			t.Errorf("slotNeed(%+v) = %d, want %d", tc.job, got, tc.want)
		}
	}
}

func TestQuietShardsRunAfterEveryOtherJob(t *testing.T) {
	jobs := []shard{
		{Index: 0, RSSMiB: 1, Seconds: 90, Quiet: true, Light: true, Mask: []int{0, 1}},
		{Index: 1, RSSMiB: 1, Seconds: 80, Quiet: true, Light: true, Mask: []int{2, 3}},
		{Index: 2, RSSMiB: 1, Seconds: 70, Quiet: true, Light: true, Mask: []int{0, 1}},
		{Index: 3, RSSMiB: 1, Seconds: 5},
		{Index: 4, RSSMiB: 1, Seconds: 4, Light: true},
		{Index: 5, RSSMiB: 1, Seconds: 3, Soak: true, Light: true, Mask: []int{0}},
	}
	var mu sync.Mutex
	loud, quiet, peakQuiet := 0, map[int]bool{}, 0
	var fault string
	results, err := scheduleSlots(context.Background(), jobs, 6, 2, 64*1024*1024,
		func() (memoryState, error) { return memoryState{Available: reserveBytes + 1}, nil },
		func(ctx context.Context, job shard) jobResult {
			mu.Lock()
			switch {
			case !job.Quiet:
				loud++
				if len(quiet) > 0 {
					fault = "a job started beside a quiet shard"
				}
			case loud > 0:
				fault = "a quiet shard started beside another job"
			case job.Index == 2 && quiet[0], job.Index == 0 && quiet[2]:
				fault = "two quiet shards shared a core"
			}
			if job.Quiet {
				quiet[job.Index] = true
				peakQuiet = max(peakQuiet, len(quiet))
			}
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			if job.Quiet {
				delete(quiet, job.Index)
			} else {
				loud--
			}
			mu.Unlock()
			return jobResult{Job: job}
		}, 0)
	if err != nil || len(results) != len(jobs) || fault != "" {
		t.Fatalf("results=%d err=%v fault=%q", len(results), err, fault)
	}
	if peakQuiet != 2 {
		t.Fatalf("peak quiet shards = %d, want 2 on two cores", peakQuiet)
	}
}

func TestAssignMasksGivesOwnShardsSingleCPUsOutsideTheRegularPool(t *testing.T) {
	order, err := soakCPUOrder()
	if err != nil {
		t.Fatal(err)
	}
	jobs := []shard{
		{Package: goPackage{ImportPath: "p"}, Own: true},
		{Package: goPackage{ImportPath: "p"}, Own: true},
		{Package: goPackage{ImportPath: "p"}, Own: true},
		{Package: goPackage{ImportPath: "regular"}},
	}
	cfg := configFile{Packages: map[string]packageConfig{"p": {OwnCPUs: 2}}}
	if err := assignMasks(jobs, cfg); err != nil {
		t.Fatal(err)
	}
	if len(order) < 4 {
		// The regular pool would be smaller than the block: every job shares the machine.
		for i, job := range jobs {
			if job.Own || job.Mask != nil {
				t.Fatalf("job %d on a small machine: own=%v mask=%v", i, job.Own, job.Mask)
			}
		}
		return
	}
	first, second := jobs[0].Mask, jobs[1].Mask
	if len(first) != 1 || len(second) != 1 || first[0] == second[0] ||
		!reflect.DeepEqual(jobs[2].Mask, first) {
		t.Fatalf("own masks = %v %v %v", first, second, jobs[2].Mask)
	}
	if len(jobs[3].Mask) != len(order)-2 {
		t.Fatalf("regular pool = %v of %d CPUs", jobs[3].Mask, len(order))
	}
	for _, cpu := range jobs[3].Mask {
		if cpu == first[0] || cpu == second[0] {
			t.Fatalf("own CPU %d also belongs to the regular pool", cpu)
		}
	}
}

func TestOwnShardsOfOneCPURunInTurn(t *testing.T) {
	jobs := []shard{
		{Index: 0, RSSMiB: 1, Seconds: 9, Own: true, Light: true, Mask: []int{4}},
		{Index: 1, RSSMiB: 1, Seconds: 8, Own: true, Light: true, Mask: []int{5}},
		{Index: 2, RSSMiB: 1, Seconds: 7, Own: true, Light: true, Mask: []int{4}},
		{Index: 3, RSSMiB: 1, Seconds: 6, Light: true, Mask: []int{0, 1}},
	}
	var mu sync.Mutex
	busy, peak := map[int]bool{}, 0
	var fault string
	results, err := scheduleSlots(context.Background(), jobs, 4, 1, 64*1024*1024,
		func() (memoryState, error) { return memoryState{Available: reserveBytes + 1}, nil },
		func(ctx context.Context, job shard) jobResult {
			mu.Lock()
			if job.Own && busy[job.Mask[0]] {
				fault = "two own shards shared a CPU"
			}
			if job.Own {
				busy[job.Mask[0]] = true
				peak = max(peak, len(busy))
			}
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			if job.Own {
				delete(busy, job.Mask[0])
			}
			mu.Unlock()
			return jobResult{Job: job}
		}, 0)
	if err != nil || len(results) != len(jobs) || fault != "" || peak != 2 {
		t.Fatalf("results=%d err=%v fault=%q peak=%d", len(results), err, fault, peak)
	}
}

func TestRegularLanesCutWholeFastCoresForSlots(t *testing.T) {
	cores := []*cpuCore{
		{cpus: []int{0, 1}, freq: 5}, {cpus: []int{2, 3}, freq: 5},
		{cpus: []int{4, 5}, freq: 6}, {cpus: []int{6, 7}, freq: 5},
		{cpus: []int{8}, freq: 3}, {cpus: []int{9}, freq: 3}, {cpus: []int{10}, freq: 3},
	}
	// CPU 10 belongs to a soak, so it is outside the regular pool.
	regular := []int{9, 8, 0, 2, 4, 6, 1, 3, 5, 7}
	lanes := regularLanes(regular, cores, 4, 1, 3)
	want := laneSet{slot: [][]int{{4, 5, 0, 1}}, light: [][]int{{2, 9}, {6, 3}, {8, 7}}}
	if !reflect.DeepEqual(lanes, want) {
		t.Fatalf("lanes = %+v, want %+v", lanes, want)
	}
	lanes = regularLanes(regular, cores, 2, 3, 8)
	want = laneSet{slot: [][]int{{4, 5}, {0, 1}, {2, 3}}, light: [][]int{{6}, {8}, {9}, {7}}}
	if !reflect.DeepEqual(lanes, want) {
		t.Fatalf("lanes = %+v, want %+v", lanes, want)
	}
	for _, tc := range []struct{ laneCPUs, slots, lights int }{
		{4, 3, 2}, {2, 6, 1}, {0, 1, 1}, {2, 0, 1}, {2, 1, 0},
	} {
		if got := regularLanes(regular, cores, tc.laneCPUs, tc.slots, tc.lights); got.active() {
			t.Fatalf("%+v: lanes = %+v, want none", tc, got)
		}
	}
}

func TestScheduleLanesGivesEachRegularJobALaneOfItsOwn(t *testing.T) {
	lanes := laneSet{slot: [][]int{{0, 1}, {2, 3}}, light: [][]int{{4}, {5}}}
	var jobs []shard
	for i := 0; i < 5; i++ {
		jobs = append(jobs, shard{Index: i, RSSMiB: 1, Seconds: float64(20 - i)})
		jobs = append(jobs, shard{Index: 10 + i, RSSMiB: 1, Light: true, Seconds: float64(9 - i)})
	}
	jobs = append(jobs, shard{Index: 20, RSSMiB: 1, Light: true, Soak: true, Mask: []int{6}})
	var mu sync.Mutex
	busy := make(map[int]bool)
	var fault string
	results, err := scheduleLanes(context.Background(), jobs, 8, 2, lanes, 64*1024*1024,
		func() (memoryState, error) { return memoryState{Available: reserveBytes + 1}, nil },
		func(ctx context.Context, job shard) jobResult {
			mu.Lock()
			switch {
			case job.Soak && !reflect.DeepEqual(job.Mask, []int{6}):
				fault = "a soak lost its own mask"
			case !job.Soak && !job.Light && job.Mask[0] > 3, !job.Soak && job.Light && job.Mask[0] < 4:
				fault = "a job ran on a lane of the other kind"
			}
			for _, cpu := range job.Mask {
				if busy[cpu] {
					fault = "two jobs shared a CPU"
				}
				busy[cpu] = true
			}
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
			mu.Lock()
			for _, cpu := range job.Mask {
				delete(busy, cpu)
			}
			mu.Unlock()
			return jobResult{Job: job}
		}, 0)
	if err != nil || len(results) != len(jobs) || fault != "" {
		t.Fatalf("results=%d err=%v fault=%q", len(results), err, fault)
	}
}

func TestAssignMasksBalancesQuietShardsByTheirTime(t *testing.T) {
	cores, err := cpuCores()
	if err != nil {
		t.Fatal(err)
	}
	jobs := []shard{{Quiet: true, Seconds: 25}, {Quiet: true, Seconds: 150},
		{Quiet: true, Seconds: 60}, {Quiet: true, Seconds: 120}, {Quiet: true, Seconds: 50}}
	if err := assignMasks(jobs, configFile{}); err != nil {
		t.Fatal(err)
	}
	load, longest := make(map[string]float64), 0.0
	for _, job := range jobs {
		load[maskKey(job.Mask)] += job.Seconds
		longest = max(longest, load[maskKey(job.Mask)])
	}
	// One core holds all 405 s; two hold 205 and 200; three hold 150, 120 and 135.
	want := map[int]float64{1: 405, 2: 205, 3: 150}[min(quietCores, len(cores))]
	if want != 0 && longest != want {
		t.Fatalf("longest quiet core has %v s of work, want %v: %v", longest, want, load)
	}
}

func TestAssignMasksGivesQuietShardsWholeFastCores(t *testing.T) {
	cores, err := cpuCores()
	if err != nil || len(cores) < 2 {
		t.Skipf("two allowed cores are needed: %v", err)
	}
	jobs := []shard{{Quiet: true}, {Quiet: true}, {}}
	if err := assignMasks(jobs, configFile{}); err != nil {
		t.Fatal(err)
	}
	fastest := int64(0)
	whole := make(map[string]int64)
	for _, core := range cores {
		fastest = max(fastest, core.freq)
		whole[maskKey(core.cpus)] = core.freq
	}
	first, second := maskKey(jobs[0].Mask), maskKey(jobs[1].Mask)
	if whole[first] != fastest || whole[second] == 0 || first == second || jobs[2].Mask != nil {
		t.Fatalf("quiet masks %q and %q, regular mask %v", first, second, jobs[2].Mask)
	}
}
