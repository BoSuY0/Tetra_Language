package memory_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type readySoakWaiterV20 struct {
	admitted chan struct{}
	slot     int
}

type readySoakGateV20 struct {
	mu        sync.Mutex
	ordered   []string
	estimates map[string]int
	arrived   map[string]*readySoakWaiterV20
	cpus      []int
	available []bool
	next      int
	abort     chan struct{}
	err       error
}

var readySoakV20, readySoakErrV20 = loadReadySoakV20(
	os.Getenv("TETRA_MEMORY_EXACT_READY"), runtime.Version(),
)

func loadReadySoakV20(raw, version string) (*readySoakGateV20, error) {
	if raw == "" {
		return nil, nil
	}
	if version != "go1.26.5" && version != "go1.26.5-X:nodwarf5" {
		return nil, fmt.Errorf("exact ready-first needs the audited Go 1.26.5, got %q", version)
	}
	var estimates map[string]int
	if err := json.Unmarshal([]byte(raw), &estimates); err != nil {
		return nil, err
	}
	if len(estimates) != 93 {
		return nil, fmt.Errorf("exact ready-first requires 93 audited leaf registrations")
	}
	width := min(cap(soakSlotsV13), runtime.GOMAXPROCS(0))
	return newReadySoakGateV20(estimates, soakSlotCPUsV15(width))
}

func newReadySoakGateV20(estimates map[string]int, cpus []int,
) (*readySoakGateV20, error) {
	if len(cpus) == 0 || len(cpus) > len(estimates) {
		return nil, fmt.Errorf("invalid ready-first gate bounds")
	}
	g := &readySoakGateV20{estimates: estimates, cpus: cpus, available: make([]bool, len(cpus)),
		arrived: make(map[string]*readySoakWaiterV20), abort: make(chan struct{})}
	for i, cpu := range cpus {
		if cpu < 0 || slices.Contains(cpus[:i], cpu) {
			return nil, fmt.Errorf("ready-first needs a distinct CPU for each slot: %v", cpus)
		}
		g.available[i] = true
	}
	for name, estimate := range estimates {
		if name == "" || estimate < 0 {
			return nil, fmt.Errorf("invalid ready-first estimate for %q", name)
		}
		g.ordered = append(g.ordered, name)
	}
	slices.SortFunc(g.ordered, func(a, b string) int {
		if order := cmp.Compare(estimates[b], estimates[a]); order != 0 {
			return order
		}
		return cmp.Compare(a, b)
	})
	return g, nil
}

func (g *readySoakGateV20) refuseLocked(err error) {
	if g.err == nil {
		g.err = err
		close(g.abort)
	}
}

func (g *readySoakGateV20) fillLocked() {
	if g.err != nil || len(g.arrived) != len(g.ordered) {
		return
	}
	for slot, free := range g.available {
		if !free || g.next == len(g.ordered) {
			continue
		}
		request := g.arrived[g.ordered[g.next]]
		g.next++
		g.available[slot] = false
		request.slot = slot
		close(request.admitted)
	}
}

func (g *readySoakGateV20) take(ctx context.Context, name string) (int, func(), error) {
	g.mu.Lock()
	if err := ctx.Err(); err != nil {
		g.refuseLocked(err)
	}
	if _, ok := g.estimates[name]; !ok || g.arrived[name] != nil {
		g.refuseLocked(fmt.Errorf("unexpected or duplicate exact ready-first leaf %q", name))
	}
	if g.err != nil {
		err := g.err
		g.mu.Unlock()
		return 0, nil, err
	}
	request := &readySoakWaiterV20{admitted: make(chan struct{}), slot: -1}
	g.arrived[name] = request
	g.fillLocked()
	g.mu.Unlock()

	select {
	case <-request.admitted:
	case <-g.abort:
	case <-ctx.Done():
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := ctx.Err(); err != nil {
		g.refuseLocked(fmt.Errorf("ready-first canceled with %d of %d leaves ready: %w",
			len(g.arrived), len(g.ordered), err))
	}
	if g.err != nil {
		if request.slot >= 0 {
			g.available[request.slot] = true
			request.slot = -1
		}
		return 0, nil, g.err
	}
	return g.cpus[request.slot], func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if request.slot < 0 {
			g.refuseLocked(fmt.Errorf("exact ready-first leaf %q released twice", name))
			return
		}
		g.available[request.slot] = true
		request.slot = -1
		g.fillLocked()
	}, nil
}

func admitReadySoakV20(t *testing.T) (int, bool) {
	t.Helper()
	if readySoakErrV20 != nil {
		t.Fatalf("exact ready-first configuration: %v", readySoakErrV20)
	}
	if readySoakV20 == nil {
		return 0, false
	}
	deadline, ok := t.Deadline()
	if !ok {
		t.Fatal("exact ready-first requires a test deadline")
	}
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	cpu, release, err := readySoakV20.take(ctx, t.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	t.Log("exact ready-first body admitted")
	return cpu, true
}

func TestReadySoakGateV20ParentBarrier(t *testing.T) {
	const childKey = "TETRA_READY_FIRST_BARRIER_CHILD"
	if os.Getenv(childKey) == "" {
		t.Setenv(childKey, "1")
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestReadySoakGateV20ParentBarrier$",
			"-test.parallel=3", "-test.timeout=3s")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("nested Go fixture: %v\n%s", err, output)
		}
		return
	}
	base := t.Name() + "/parent/"
	g, err := newReadySoakGateV20(map[string]int{
		base + "unknown": 0, base + "short": 1, base + "long": 2,
	}, []int{7})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	t.Run("parent", func(parent *testing.T) {
		parent.Cleanup(func() {
			if !slices.Equal(order, []string{"long", "short", "unknown"}) {
				parent.Errorf("ready-first execution and cleanup order: %v", order)
			}
		})
		for _, name := range []string{"unknown", "short", "long"} {
			parent.Run(name, func(t *testing.T) {
				t.Parallel()
				cpu, release, err := g.take(t.Context(), t.Name())
				if err != nil || cpu != 7 {
					t.Fatalf("ready-first lease: CPU %d: %v", cpu, err)
				}
				t.Cleanup(release)
				t.Cleanup(func() { order = append(order, name) })
			})
		}
	})
}

func TestReadySoakGateV20CanonicalRuntime(t *testing.T) {
	for _, version := range []string{"go1.26.5", "go1.26.5-X:nodwarf5"} {
		_, err := loadReadySoakV20("{", version)
		if _, ok := err.(*json.SyntaxError); !ok {
			t.Fatalf("audited runtime %s: expected a JSON syntax error, got %v", version, err)
		}
	}
	if _, err := loadReadySoakV20("{", "go1.26.6"); err == nil {
		t.Fatal("accepted a different runtime")
	} else if _, ok := err.(*json.SyntaxError); ok {
		t.Fatal("reached the payload without an audited runtime")
	}
}

func TestReadySoakGateV20RefusesInvalidBatch(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"missing", "duplicate", "unexpected", "canceled"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g, err := newReadySoakGateV20(map[string]int{"a": 1, "b": 0}, []int{7})
				if err != nil {
					t.Fatal(err)
				}
				var ctx context.Context
				var cancel context.CancelFunc
				if kind == "missing" {
					ctx, cancel = context.WithTimeout(t.Context(), time.Second)
				} else {
					ctx, cancel = context.WithCancel(t.Context())
				}
				defer cancel()
				waiting := make(chan error, 1)
				go func() {
					_, release, err := g.take(ctx, "a")
					if release != nil {
						release()
					}
					waiting <- err
				}()
				synctest.Wait()
				switch kind {
				case "duplicate", "unexpected":
					name := "a"
					if kind == "unexpected" {
						name = "unknown"
					}
					if _, _, err := g.take(ctx, name); err == nil {
						t.Fatalf("admitted impossible leaf %s", name)
					}
				case "canceled":
					cancel()
				}
				if err := <-waiting; err == nil {
					t.Fatal("an incomplete or refused batch admitted work")
				}
				g.mu.Lock()
				defer g.mu.Unlock()
				if !g.available[0] {
					t.Fatal("held a CPU lease after refusing batch")
				}
			})
		})
	}
}

func TestReadySoakGateV20LeasesRankedCPUs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g, err := newReadySoakGateV20(map[string]int{"long": 3, "medium": 2, "short": 1}, []int{7, 16})
		if err != nil {
			t.Fatal(err)
		}
		type claim struct {
			name    string
			cpu     int
			release func()
			err     error
		}
		claims := make(chan claim, 3)
		for _, name := range []string{"short", "medium", "long"} {
			go func() {
				cpu, release, err := g.take(t.Context(), name)
				claims <- claim{name, cpu, release, err}
			}()
			synctest.Wait()
		}
		if len(claims) != 2 {
			t.Fatalf("admitted %d leaves to two CPUs", len(claims))
		}
		started := make(map[string]claim)
		for range 2 {
			c := <-claims
			started[c.name] = c
		}
		if started["long"].cpu != 7 || started["medium"].cpu != 16 ||
			started["long"].err != nil || started["medium"].err != nil {
			t.Fatalf("ranked initial leases: %+v", started)
		}
		started["medium"].release()
		if c := <-claims; c.name != "short" || c.cpu != 16 || c.err != nil {
			t.Fatalf("reused lease: %+v", c)
		} else {
			c.release()
		}
		started["long"].release()
	})
}
