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

// A soak can prepare its build while other native runs execute. The build
// limit is independent of the native slots and follows the compiler limit.
// Each native slot pins its observer and subject to one CPU on Linux.
const (
	soakSlotsEnvV13        = "TETRA_MEMORY_SOAK_SLOTS"
	soakPinEnvV15          = "TETRA_MEMORY_SOAK_PIN"
	maxDefaultSoakSlotsV13 = 12
	maxSoakBuildsV13       = 4
)

var (
	soakBuildSlotsV13     = make(chan struct{}, maxSoakBuildsV13)
	soakAvailableBytesV13 = soakMemAvailableV15()
	// soakHoldersV13 records the parallel leaves with a build slot.
	soakHoldersV13 sync.Map
	// soakSlotsV13 holds one token per slot: the CPU that slot pins to, or -1.
	soakSlotsV13 = newSoakSlotsV15(soakSlotCountV13(
		os.Getenv(soakSlotsEnvV13), runtime.NumCPU(), soakAvailableBytesV13,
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

func defaultSoakSlotsV13(cpus int, available uint64) int {
	if available == 0 {
		return min(max(cpus/4, 1), 8)
	}
	// Keep room for the host and up to four compiler builds. Budget one GiB
	// for each native subject and its observer, even if the measured RSS is small.
	const buildHeadroom = 6 << 30
	if available <= buildHeadroom {
		return 1
	}
	byCPU := max(min(cpus, 32)*3/8, 1)
	byMemory := max((available-buildHeadroom)>>30, 1)
	return min(byCPU, int(min(byMemory, maxDefaultSoakSlotsV13)))
}

// soakSlotCountV13 reads TETRA_MEMORY_SOAK_SLOTS. An empty value or one
// that is not a number gives the host default; a number below 1 gives 1.
func soakSlotCountV13(value string, cpus int, available uint64) int {
	count, err := strconv.Atoi(value)
	if err != nil {
		return defaultSoakSlotsV13(cpus, available)
	}
	return max(count, 1)
}

// parallelSoakV13 makes t a parallel leaf test that holds a build slot while
// it prepares its native run. Only nativeSoakV13 gives the slot up. A test that calls
// it must not start parallel subtests of its own; a parent of parallel soak
// leaves calls only t.Parallel.
func parallelSoakV13(t *testing.T) {
	t.Helper()
	t.Parallel()
	cpu, ready := admitReadySoakV20(t)
	soakBuildSlotsV13 <- struct{}{}
	soakHoldersV13.Store(t, soakHolderV13{cpu: cpu, ready: ready})
	t.Cleanup(func() {
		soakHoldersV13.Delete(t)
		<-soakBuildSlotsV13
	})
}

// nativeSoakV13 runs one native soak inside a slot. When t holds the
// build slot, it is released for the run and taken back afterwards,
// also when run fails the test. Return the native slot before borrowing
// a build slot again so there is no circular wait.
// run executes on an OS thread pinned to the slot's CPU, so every process it
// starts runs there too; the thread's mask is restored before it is unlocked.
func nativeSoakV13(t *testing.T, run func()) {
	t.Helper()
	value, held := soakHoldersV13.Load(t)
	if held {
		<-soakBuildSlotsV13
		defer func() { soakBuildSlotsV13 <- struct{}{} }()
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
	t.Parallel()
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
func runSoakRSSV13(t *testing.T, name, path string, virtualKB, residentKB int64,
	receiptArgs ...string) {
	t.Helper()
	nativeSoakV13(t, func() {
		runIsolatedNativeRSSV1(t, name, path, virtualKB, residentKB, receiptArgs...)
	})
}

func TestSoakSlotsDefaultV13(t *testing.T) {
	t.Parallel()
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
		if got := soakSlotCountV13(row.value, row.cpus, 0); got != row.want {
			t.Errorf(
				"soakSlotCountV13(%q, %d) = %d, want %d",
				row.value, row.cpus, got, row.want,
			)
		}
	}
	for _, row := range []struct {
		cpus, availGiB, want int
	}{
		{32, 20, 12}, {32, 10, 4}, {32, 5, 1}, {16, 30, 6}, {1, 30, 1},
	} {
		if got := defaultSoakSlotsV13(row.cpus, uint64(row.availGiB)<<30); got != row.want {
			t.Errorf("%d CPUs and %d GiB: got %d slots, want %d",
				row.cpus, row.availGiB, got, row.want)
		}
	}
	if got, want := cap(soakSlotsV13), soakSlotCountV13(
		os.Getenv(soakSlotsEnvV13), runtime.NumCPU(), soakAvailableBytesV13,
	); got != want {
		t.Fatalf("soak slots = %d, want %d", got, want)
	}
}
