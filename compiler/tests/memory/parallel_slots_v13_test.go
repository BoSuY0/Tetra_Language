package memory_test

import (
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The slow soaks in this package run native images for millions of rounds
// under the exact RSS observer. One after another they need more than two
// hours, so they run as parallel tests. Only the native run is concurrent:
// all work a soak does in this process (building, reading reports, keeping
// counts) holds soakProcessLockV13, so no compiler state is ever shared
// between goroutines. At most TETRA_MEMORY_SOAK_SLOTS native runs (at least
// 1) are in flight at once. Without the variable the host decides: a quarter
// of the CPUs, from 1 to 8. The bounds, round counts and observers are the
// same as in a serial run; each native run is still its own process. Each
// slot owns a CPU and pins its native run there (soak_budget_v15_linux_test.go);
// TETRA_MEMORY_SOAK_PIN=0 turns pinning off.
const (
	soakSlotsEnvV13        = "TETRA_MEMORY_SOAK_SLOTS"
	soakPinEnvV15          = "TETRA_MEMORY_SOAK_PIN"
	maxDefaultSoakSlotsV13 = 8
)

var (
	soakProcessLockV13 sync.Mutex
	// soakHoldersV13 records the tests that hold soakProcessLockV13.
	soakHoldersV13 sync.Map
	// soakSlotsV13 holds one token per slot: the CPU that slot pins to, or -1.
	soakSlotsV13 = newSoakSlotsV15(soakSlotCountV13(
		os.Getenv(soakSlotsEnvV13), runtime.NumCPU(),
	))
)

type soakHolderV13 struct {
	cpu   int
	ready bool
}

func newSoakSlotsV15(count int) chan int {
	slots := make(chan int, count)
	for _, cpu := range soakSlotCPUsV15(count) {
		slots <- cpu
	}
	return slots
}

// defaultSoakSlotsV13 is clamp(cpus/4, 1, 8).
func defaultSoakSlotsV13(cpus int) int {
	return min(max(cpus/4, 1), maxDefaultSoakSlotsV13)
}

// soakSlotCountV13 reads TETRA_MEMORY_SOAK_SLOTS. An empty value or one
// that is not a number gives the host default; a number below 1 gives 1.
func soakSlotCountV13(value string, cpus int) int {
	count, err := strconv.Atoi(value)
	if err != nil {
		return defaultSoakSlotsV13(cpus)
	}
	return max(count, 1)
}

// parallelSoakV13 makes t a parallel leaf test that holds the in-process
// lock until it ends. Only nativeSoakV13 gives the lock up. A test that calls
// it must not start parallel subtests of its own; a parent of parallel soak
// leaves calls only t.Parallel.
func parallelSoakV13(t *testing.T) {
	t.Helper()
	t.Parallel()
	cpu, ready := admitReadySoakV20(t)
	soakProcessLockV13.Lock()
	soakHoldersV13.Store(t, soakHolderV13{cpu: cpu, ready: ready})
	t.Cleanup(func() {
		soakHoldersV13.Delete(t)
		soakProcessLockV13.Unlock()
	})
}

// nativeSoakV13 runs one native soak inside a slot. When t holds the
// in-process lock, it is released for the run and taken back afterwards,
// also when run fails the test. The slot is returned before the lock is
// taken back, so no goroutine ever waits for the lock while it holds a slot.
// run executes on an OS thread pinned to the slot's CPU, so every process it
// starts runs there too; the thread's mask is restored before it is unlocked.
func nativeSoakV13(t *testing.T, run func()) {
	t.Helper()
	value, held := soakHoldersV13.Load(t)
	if held {
		soakProcessLockV13.Unlock()
		defer soakProcessLockV13.Lock()
	}
	var cpu int
	if readySoakV20 != nil {
		if !held || !value.(soakHolderV13).ready {
			t.Fatal("exact ready-first native soak did not hold its assigned CPU")
		}
		cpu = value.(soakHolderV13).cpu
	} else {
		cpu = <-soakSlotsV13
		defer func() { soakSlotsV13 <- cpu }()
	}
	runtime.LockOSThread()
	restore := func() bool { return true }
	defer func() {
		if restore() {
			runtime.UnlockOSThread()
		}
	}()
	mask := os.Getenv("TETRA_MEMORY_SOAK_CPU_MASK")
	if mask != "" && !matchesSoakMaskV13(mask, currentSoakThreadCPUsV15(), cpu) {
		t.Fatalf("soak slot CPU %d does not match the assigned affinity %s", cpu, mask)
	}
	restore = pinSoakThreadV15(cpu)
	if mask != "" && !slices.Equal(currentSoakThreadCPUsV15(), []int{cpu}) {
		t.Fatalf("could not pin native soak to CPU %d", cpu)
	}
	if mask != "" && os.Getenv("TETRA_MEMORY_SOAK_REPORT_CPU") == "1" {
		t.Logf("native soak CPU=%d", cpu)
	}
	run()
}

func matchesSoakMaskV13(mask string, allowed []int, slot int) bool {
	expected := strings.Split(mask, ",")
	if len(allowed) != len(expected) || !slices.Contains(allowed, slot) {
		return false
	}
	for _, cpu := range allowed {
		if !slices.Contains(expected, strconv.Itoa(cpu)) {
			return false
		}
	}
	return true
}

func TestSoakSlotAssignedMaskV13(t *testing.T) {
	allowed := []int{3, 5}
	if !matchesSoakMaskV13("5,3", allowed, 3) {
		t.Fatal("the complete assigned mask should match in either order")
	}
	for _, test := range []struct {
		mask string
		slot int
	}{
		{"3", 3}, {"3,3", 3}, {"3,5", 4}, {"3,5", -1}, {"3,5,7", 3},
	} {
		if matchesSoakMaskV13(test.mask, allowed, test.slot) {
			t.Errorf("accepted mask %q with slot %d and actual affinity %v", test.mask, test.slot, allowed)
		}
	}
}

// runSoakRSSV13 is runIsolatedNativeRSSV1 inside a soak slot.
func runSoakRSSV13(t *testing.T, name, path string, virtualKB, residentKB int64, receiptArgs ...string) {
	t.Helper()
	nativeSoakV13(t, func() {
		runIsolatedNativeRSSV1(t, name, path, virtualKB, residentKB, receiptArgs...)
	})
}

func TestSoakSlotsDefaultV13(t *testing.T) {
	for _, row := range []struct {
		value string
		cpus  int
		want  int
	}{
		{value: "", cpus: 32, want: 8},
		{value: "", cpus: 64, want: 8},
		{value: "", cpus: 16, want: 4},
		{value: "", cpus: 7, want: 1},
		{value: "", cpus: 1, want: 1},
		{value: "", cpus: 0, want: 1},
		{value: "four", cpus: 32, want: 8},
		{value: "4.5", cpus: 12, want: 3},
		{value: " 4", cpus: 32, want: 8},
		{value: "0", cpus: 32, want: 1},
		{value: "-3", cpus: 32, want: 1},
		{value: "2", cpus: 32, want: 2},
		{value: "12", cpus: 32, want: 12},
		{value: "64", cpus: 4, want: 64},
		{value: "99999999999999999999", cpus: 32, want: 8},
	} {
		if got := soakSlotCountV13(row.value, row.cpus); got != row.want {
			t.Errorf(
				"soakSlotCountV13(%q, %d) = %d, want %d",
				row.value, row.cpus, got, row.want,
			)
		}
	}
	if got, want := cap(soakSlotsV13), soakSlotCountV13(
		os.Getenv(soakSlotsEnvV13), runtime.NumCPU(),
	); got != want {
		t.Fatalf("soak slots = %d, want %d", got, want)
	}
}
