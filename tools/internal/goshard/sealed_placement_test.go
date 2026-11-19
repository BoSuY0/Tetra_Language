package goshard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func placementFixture(t *testing.T) (SealedPlacement, string) {
	t.Helper()
	sysfs := t.TempDir()
	fixtureFile(t, sysfs, "online", "0-15\n")
	for cpu := range 16 {
		path := fmt.Sprintf("cpu%d/topology/thread_siblings_list", cpu)
		fixtureFile(t, sysfs, path, fmt.Sprintf("%d-%d\n", cpu&^1, cpu|1))
	}
	return SealedPlacement{
		Setup:   SealedLane{"setup", []int{2}, []int{2, 3}},
		Prep:    []SealedLane{{"prep", []int{4}, []int{4, 5}}},
		Exact:   SealedLane{"exact", []int{1}, []int{0, 1}},
		Regular: []SealedLane{{"regular", []int{8}, []int{8, 9}}},
		Quiet: []SealedLane{
			{"quiet-1", []int{10, 11}, []int{10, 11}},
			{"quiet-2", []int{12, 13}, []int{12, 13}},
			{"quiet-3", []int{14, 15}, []int{14, 15}},
		},
	}, sysfs
}

func TestSealedPlacementValidatesExplicitPhysicalReservations(t *testing.T) {
	plan, sysfs := placementFixture(t)
	bound, err := bindSealedPlacement(plan, 1, sysfs)
	if err != nil {
		t.Fatal(err)
	}
	plan.Exact.CPUs[0], plan.Prep[0].ReservedCPUs[0], plan.Quiet[0].CPUs[0] = 0, 0, 0
	if bound.Exact.CPUs[0] != 1 || bound.Prep[0].ReservedCPUs[0] != 4 || bound.Quiet[0].CPUs[0] != 10 {
		t.Fatal("bound plan retained caller-owned CPU slices")
	}
	for _, c := range []struct {
		name, want string
		edit       func(*SealedPlacement)
	}{
		{"missing quiet", "at least 3 quiet lanes", func(p *SealedPlacement) { p.Quiet = p.Quiet[:2] }},
		{"duplicate ID", "duplicate sealed lane", func(p *SealedPlacement) { p.Prep[0].ID = p.Setup.ID }},
		{"wrong width", "1 native CPU tokens", func(p *SealedPlacement) { p.Exact.CPUs = []int{0, 1} }},
		{"quiet reuses a sibling", "share physical sibling", func(p *SealedPlacement) {
			p.Quiet[0].CPUs, p.Quiet[0].ReservedCPUs = []int{0, 1}, []int{0, 1}
		}},
		{"partial quiet core", "one whole physical core",
			func(p *SealedPlacement) { p.Quiet[0].CPUs = []int{10} }},
		{"ignored sibling", "exact whole-core reservation",
			func(p *SealedPlacement) { p.Exact.ReservedCPUs = []int{1} }},
		{"disallowed CPU", "offline CPU", func(p *SealedPlacement) { p.Prep[0].CPUs = []int{16} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan, sysfs := placementFixture(t)
			c.edit(&plan)
			if err := checkSealedPlacement(plan, 1, sysfs); err == nil ||
				!strings.Contains(err.Error(), c.want) {
				t.Fatalf("expected %q, got %v", c.want, err)
			}
		})
	}
	plan, sysfs = placementFixture(t)
	plan.Exact.CPUs = []int{0, 1}
	if err := checkSealedPlacement(plan, 2, sysfs); err == nil ||
		!strings.Contains(err.Error(), "repeat physical core") {
		t.Fatalf("accepted SMT stacking in exact tokens: %v", err)
	}
	plan, sysfs = placementFixture(t)
	fixtureFile(t, sysfs, "cpu0/topology/thread_siblings_list", "0\n")
	if err := checkSealedPlacement(plan, 1, sysfs); err == nil ||
		!strings.Contains(err.Error(), "inconsistent sealed sibling topology") {
		t.Fatalf("accepted nonreciprocal topology: %v", err)
	}
}

type placementRecorder func(verifyexec.Job) (verifyexec.Outcome, error)

func (e placementRecorder) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	return e(job)
}

func placementEvidence(lane SealedLane, job verifyexec.Job, phase string) verifyexec.Outcome {
	return verifyexec.Outcome{SwapAccounted: true, Exact: &verifyexec.ExactScope{
		Cgroup: "/fixture/" + lane.ID, EffectiveCPUs: maskKey(lane.CPUs),
		ReservedCPUs: maskKey(lane.ReservedCPUs),
		SwapEvents:   map[string]uint64{"high": 0, "max": 0, "fail": 0},
		Removed:      true,
	}, ExactMeter: &verifyexec.ExactMeterReceipt{
		Job: job.Name, RunKey: job.RunKey, Lane: lane.ID, Phase: phase,
		Admitted: 1, Released: 2, Weight: job.CompilerWeight,
		MemoryHintBytes: uint64(job.MemoryMiB) << 20,
		JobCPUCapUsec:   uint64(job.CPUBudgetSeconds * 1e6),
	}}
}

func TestSealedPlacementRejectsMissingOrMismatchedExecutorEvidence(t *testing.T) {
	plan, _ := placementFixture(t)
	lane := &plan.Exact
	for _, c := range []struct {
		name string
		edit func(*verifyexec.Outcome)
	}{
		{"complete", nil},
		{"no receipt", func(o *verifyexec.Outcome) { o.Exact = nil }},
		{"no meter", func(o *verifyexec.Outcome) { o.ExactMeter = nil }},
		{"meter weight drift", func(o *verifyexec.Outcome) { o.ExactMeter.Weight-- }},
		{"meter CPU budget drift", func(o *verifyexec.Outcome) { o.ExactMeter.JobCPUCapUsec-- }},
		{"meter phase drift", func(o *verifyexec.Outcome) { o.ExactMeter.Phase = "quiet" }},
		{"scope not removed", func(o *verifyexec.Outcome) { o.Exact.Removed = false }},
		{"wrong mask", func(o *verifyexec.Outcome) { o.Exact.EffectiveCPUs = "0" }},
		{"missing reservation", func(o *verifyexec.Outcome) { o.Exact.ReservedCPUs = "1" }},
		{"no swap accounting", func(o *verifyexec.Outcome) { o.SwapAccounted = false }},
		{"nonzero swap", func(o *verifyexec.Outcome) { o.SwapOutPages = 1 }},
		{"missing swap counter", func(o *verifyexec.Outcome) { delete(o.Exact.SwapEvents, "max") }},
		{"cpu over budget", func(o *verifyexec.Outcome) { o.CPUBudgetExceeded = true }},
	} {
		t.Run(c.name, func(t *testing.T) {
			opts := Options{SealedPlacement: &plan, Class: "cold", noSwap: true}
			opts.Executor = placementRecorder(func(job verifyexec.Job) (verifyexec.Outcome, error) {
				if job.ExactLane != lane.ID || job.CompilerWeight != 2 || job.MemoryMiB != 1234 ||
					job.CPUBudgetSeconds != 56 || !job.NoSwap || job.Class != "cold" ||
					!slices.Equal(job.Argv, []string{"go", "test"}) {
					t.Errorf("meter request changed: %+v", job)
				}
				outcome := placementEvidence(*lane, job, "work")
				if c.edit != nil {
					c.edit(&outcome)
				}
				return outcome, nil
			})
			_, err := executeWeighted(t.Context(), opts, lane, 2, "fixture", t.TempDir(),
				[]string{"go", "test"}, nil, 1234, 56, io.Discard, io.Discard)
			if c.edit == nil && err != nil || c.edit != nil && !errors.Is(err, errSealedPlacement) {
				t.Fatalf("wrong result: %v", err)
			}
		})
	}
}

func TestSealedPlacementDispatcherUsesEligibleOneJobLanes(t *testing.T) {
	plan, _ := placementFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	started := make(chan shard, 5)
	release := make(chan struct{})
	enteredQuiet := make(chan struct{})
	allowQuiet := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		initial := []shard{{Index: 1, stage: pipelineBuild}, {Index: 2, stage: pipelineBuild},
			{Index: 4, Quiet: true}}
		lanes := laneSet{sealed: &plan, beforeQuiet: func(ctx context.Context) error {
			close(enteredQuiet)
			select {
			case <-allowQuiet:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}}
		results, err := dispatch(ctx, initial, 3, 3, lanes, 10<<20, fixtureMemory,
			func(ctx context.Context, job shard) jobResult {
				started <- job
				select {
				case <-release:
				case <-ctx.Done():
				}
				return jobResult{Job: job}
			}, 0, func(item jobResult) ([]shard, error) {
				if item.Job.Index == 1 {
					return []shard{{Index: 3, Soak: true}, {Index: 5}}, nil
				}
				return nil, nil
			})
		if err == nil && len(results) != 5 {
			err = fmt.Errorf("finished %d jobs, want 5", len(results))
		}
		done <- err
	}()
	next := func() shard {
		t.Helper()
		select {
		case job := <-started:
			return job
		case <-ctx.Done():
			t.Fatal("placement dispatch stalled")
			return shard{}
		}
	}
	if first := next(); first.Index != 1 || first.lane.ID != "prep" {
		t.Fatalf("unexpected initial admission: %+v", first)
	}
	select {
	case early := <-started:
		t.Fatalf("second job admitted before prep lane drained: %+v", early)
	case <-time.After(10 * time.Millisecond):
	}
	close(release)
	want := map[int]string{2: "prep", 3: "exact", 5: "regular"}
	for range len(want) {
		job := next()
		if job.lane == nil || job.lane.ID != want[job.Index] {
			t.Fatalf("unexpected eligible lane/tail: %+v pending %v", job, want)
		}
		delete(want, job.Index)
	}
	select {
	case <-enteredQuiet:
	case <-ctx.Done():
		t.Fatal("missing pre-quiet callback")
	}
	select {
	case early := <-started:
		t.Fatalf("quiet job admitted before callback completed: %+v", early)
	default:
	}
	close(allowQuiet)
	if job := next(); job.Index != 4 || job.lane == nil || job.lane.ID != "quiet-1" {
		t.Fatalf("wrong quiet lane: %+v", job)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSealedPlacementClosesOnQuietCallbackErrorOrCancellation(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
	}{
		{"error", errors.New("outer refused quiet")},
		{"cancellation", context.Canceled},
		{"no quiet jobs", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			plan, _ := placementFixture(t)
			var ran, called int
			lanes := laneSet{sealed: &plan, beforeQuiet: func(context.Context) error {
				called++
				if c.err == context.Canceled {
					cancel()
					return nil
				}
				return c.err
			}}
			jobs := []shard{{}}
			if c.err != nil {
				jobs = append(jobs, shard{Quiet: true})
			}
			_, err := dispatch(ctx, jobs, 3, 3, lanes, 10<<20, fixtureMemory,
				func(_ context.Context, job shard) jobResult {
					ran++
					return jobResult{Job: job}
				}, 0, nil)
			if called != 1 || ran != 1 || !errors.Is(err, c.err) {
				t.Fatalf("callback=%d jobs=%d err=%v", called, ran, err)
			}
		})
	}
}

func TestSealedPlacementDoesNotFallBackToStandaloneRun(t *testing.T) {
	err := Run(Options{SealedPlacement: &SealedPlacement{}})
	if err == nil || !strings.Contains(err.Error(), "requires RunSealedExact") {
		t.Fatalf("standalone runner accepted sealed placement: %v", err)
	}
}
