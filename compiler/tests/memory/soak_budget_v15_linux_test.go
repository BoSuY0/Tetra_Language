//go:build linux

package memory_test

import (
	"os"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// A soak's observer stops the native image at every memory syscall, so a
// soak is millions of tracer-tracee hand-offs. When the two run on different
// CPUs, each hand-off is a cross-CPU wake-up; on one CPU it is a direct
// switch, and the same run takes about half the time (246 s against 122 s on
// the 14900HX). Each soak slot therefore owns one CPU, and the native run in
// that slot is pinned to it: the forked helper, its observer and the traced
// image all inherit the mask of the thread that starts them. Pinning changes
// only where the processes run, not what the observer samples.

type soakCPUMaskV15 [16]uint64

func soakMemAvailableV15() uint64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "MemAvailable:" && fields[2] == "kB" {
			kib, err := strconv.ParseUint(fields[1], 10, 54)
			if err == nil {
				return kib << 10
			}
		}
	}
	return 0
}

func soakAffinityV15(mask *soakCPUMaskV15, set bool) error {
	number := uintptr(syscall.SYS_SCHED_GETAFFINITY)
	if set {
		number = syscall.SYS_SCHED_SETAFFINITY
	}
	_, _, errno := syscall.RawSyscall(number, 0, unsafe.Sizeof(*mask),
		uintptr(unsafe.Pointer(mask)))
	if errno != 0 {
		return errno
	}
	return nil
}

func (mask *soakCPUMaskV15) cpus() []int {
	var cpus []int
	for word, bits := range mask {
		for bit := 0; bit < 64; bit++ {
			if bits&(1<<bit) != 0 {
				cpus = append(cpus, word*64+bit)
			}
		}
	}
	return cpus
}

// soakCPUOrderV15 orders the allowed CPUs best first: one thread of each core,
// the cores with the highest maximum frequency first, then the remaining
// threads in the same order. Ties keep the CPU number order.
func soakCPUOrderV15(allowed []int, coreOf func(int) string, freqOf func(int) int64) []int {
	type core struct {
		threads []int
		freq    int64
	}
	var cores []*core
	byName := map[string]*core{}
	for _, cpu := range allowed {
		name := coreOf(cpu)
		if name == "" {
			name = "cpu" + strconv.Itoa(cpu)
		}
		entry := byName[name]
		if entry == nil {
			entry = &core{freq: freqOf(cpu)}
			byName[name] = entry
			cores = append(cores, entry)
		}
		entry.threads = append(entry.threads, cpu)
	}
	sort.SliceStable(cores, func(i, j int) bool { return cores[i].freq > cores[j].freq })
	var order []int
	for rank := 0; len(order) < len(allowed); rank++ {
		for _, entry := range cores {
			if rank < len(entry.threads) {
				order = append(order, entry.threads[rank])
			}
		}
	}
	return order
}

func soakSysfsV15(cpu int, name string) string {
	data, err := os.ReadFile("/sys/devices/system/cpu/cpu" + strconv.Itoa(cpu) + "/" + name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// soakSlotCPUsV15 gives each of count slots a CPU, or -1 for every slot when
// TETRA_MEMORY_SOAK_PIN=0 or the affinity of this process cannot be read.
// More slots than CPUs share CPUs round-robin.
func soakSlotCPUsV15(count int) []int {
	slots := make([]int, count)
	var mask soakCPUMaskV15
	var order []int
	if os.Getenv(soakPinEnvV15) != "0" && soakAffinityV15(&mask, false) == nil {
		order = soakCPUOrderV15(mask.cpus(),
			func(cpu int) string { return soakSysfsV15(cpu, "topology/core_cpus_list") },
			func(cpu int) int64 {
				freq, _ := strconv.ParseInt(soakSysfsV15(cpu, "cpufreq/cpuinfo_max_freq"), 10, 64)
				return freq
			})
	}
	for index := range slots {
		slots[index] = -1
		if len(order) != 0 {
			slots[index] = order[index%len(order)]
		}
	}
	return slots
}

// pinSoakThreadV15 pins the calling OS thread to cpu and returns the function
// that restores its previous mask. The caller holds runtime.LockOSThread for
// the whole span and unlocks only when the restore reports true; otherwise the
// thread stays locked and Go discards it when the goroutine ends. A CPU that
// cannot be pinned leaves the thread as it was.
func pinSoakThreadV15(cpu int) func() bool {
	var previous soakCPUMaskV15
	if cpu < 0 || cpu >= len(previous)*64 || soakAffinityV15(&previous, false) != nil {
		return func() bool { return true }
	}
	var pinned soakCPUMaskV15
	pinned[cpu/64] = 1 << (cpu % 64)
	if soakAffinityV15(&pinned, true) != nil {
		return func() bool { return true }
	}
	return func() bool { return soakAffinityV15(&previous, true) == nil }
}

func currentSoakThreadCPUsV15() []int {
	var mask soakCPUMaskV15
	if soakAffinityV15(&mask, false) != nil {
		return nil
	}
	return mask.cpus()
}

func TestSoakSlotCPUOrderV15(t *testing.T) {
	t.Parallel()
	// Two fast two-thread cores, two slow single-thread cores, one CPU with
	// no topology, and a fast core whose second thread is not allowed.
	core := map[int]string{0: "0-1", 1: "0-1", 2: "2-3", 3: "2-3", 4: "4", 5: "5", 7: "7-8"}
	freq := map[int]int64{0: 56, 1: 56, 2: 56, 3: 56, 4: 41, 5: 41, 6: 41, 7: 56}
	got := soakCPUOrderV15([]int{0, 1, 2, 3, 4, 5, 6, 7},
		func(cpu int) string { return core[cpu] },
		func(cpu int) int64 { return freq[cpu] })
	if want := []int{0, 2, 7, 4, 5, 6, 1, 3}; !slices.Equal(got, want) {
		t.Fatalf("soakCPUOrderV15 = %v, want %v", got, want)
	}
	if got := soakCPUOrderV15(nil, nil, nil); len(got) != 0 {
		t.Fatalf("soakCPUOrderV15(nil) = %v", got)
	}
}

func TestSoakSlotCPUsV15(t *testing.T) {
	allowed := currentSoakThreadCPUsV15()
	if len(allowed) == 0 {
		t.Fatal("soak thread affinity is unreadable")
	}
	for _, count := range []int{1, 3, len(allowed), len(allowed) + 2} {
		slots := soakSlotCPUsV15(count)
		if len(slots) != count {
			t.Fatalf("soakSlotCPUsV15(%d) gave %d slots", count, len(slots))
		}
		for index, cpu := range slots {
			if !slices.Contains(allowed, cpu) {
				t.Fatalf("slot %d of %d pins to CPU %d, allowed %v", index, count, cpu, allowed)
			}
			if index < len(allowed) && slices.Contains(slots[:index], cpu) {
				t.Fatalf("slots %v of %d share a CPU before every CPU is used", slots, count)
			}
		}
	}
	t.Setenv(soakPinEnvV15, "0")
	for _, cpu := range soakSlotCPUsV15(4) {
		if cpu != -1 {
			t.Fatalf("%s=0 still pins slots to CPU %d", soakPinEnvV15, cpu)
		}
	}
}

func TestSoakSlotPinRestoresV15(t *testing.T) {
	t.Parallel()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before := currentSoakThreadCPUsV15()
	if len(before) == 0 {
		t.Fatal("soak thread affinity is unreadable")
	}
	cpu := before[len(before)-1]
	restore := pinSoakThreadV15(cpu)
	if pinned := currentSoakThreadCPUsV15(); !slices.Equal(pinned, []int{cpu}) {
		restore()
		t.Fatalf("pinned thread runs on %v, want [%d]", pinned, cpu)
	}
	if !restore() {
		t.Fatal("soak thread mask was not restored")
	}
	if after := currentSoakThreadCPUsV15(); !slices.Equal(after, before) {
		t.Fatalf("restored mask %v, want %v", after, before)
	}
	if !pinSoakThreadV15(-1)() {
		t.Fatal("an unpinned slot reported a failed restore")
	}
	if after := currentSoakThreadCPUsV15(); !slices.Equal(after, before) {
		t.Fatalf("slot -1 changed the mask to %v", after)
	}
}
