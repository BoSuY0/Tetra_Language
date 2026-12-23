package goshard

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const reserveBytes = uint64(3 * 1024 * 1024 * 1024)

type memoryState struct {
	Available uint64
	Pressure  float64
}

func readMemoryState() (memoryState, error) {
	var state memoryState
	mem, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return state, fmt.Errorf("read MemAvailable: %w", err)
	}
	for _, line := range strings.Split(string(mem), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "MemAvailable:" {
			kb, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				return state, err
			}
			state.Available = kb * 1024
		}
	}
	if state.Available == 0 {
		return state, fmt.Errorf("MemAvailable is unavailable")
	}
	pressure, err := os.ReadFile("/proc/pressure/memory")
	if err != nil {
		return state, fmt.Errorf("read memory pressure: %w", err)
	}
	found := false
	for _, line := range strings.Split(string(pressure), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "some" {
			continue
		}
		for _, field := range fields[1:] {
			if value, ok := strings.CutPrefix(field, "avg10="); ok {
				state.Pressure, err = strconv.ParseFloat(value, 64)
				found = err == nil
			}
		}
	}
	if !found {
		return state, fmt.Errorf("memory pressure some avg10 is unavailable")
	}
	return state, nil
}

type swapCounters struct {
	In  uint64
	Out uint64
}

// Without a per-job cgroup, machine-wide counters conservatively invalidate RSS soaks.
func readSwapCounters() (swapCounters, error) {
	var counters swapCounters
	vm, err := os.Open("/proc/vmstat")
	if err != nil {
		return counters, fmt.Errorf("read swap counters: %w", err)
	}
	defer vm.Close()
	scan := bufio.NewScanner(vm)
	var in, out bool
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) != 2 {
			continue
		}
		switch fields[0] {
		case "pswpin":
			counters.In, err = strconv.ParseUint(fields[1], 10, 64)
			in = err == nil
		case "pswpout":
			counters.Out, err = strconv.ParseUint(fields[1], 10, 64)
			out = err == nil
		}
	}
	if !in || !out || scan.Err() != nil {
		return counters, fmt.Errorf("swap counters are unavailable")
	}
	return counters, nil
}

func parseCPUList(value string) ([]int, error) {
	return parseCPUListLimited(value, -1)
}

func parseCPUListLimited(value string, maxCPU int) ([]int, error) {
	var cpus []int
	for part := range strings.SplitSeq(strings.TrimSpace(value), ",") {
		a, b, rangeFound := strings.Cut(part, "-")
		first, err := strconv.Atoi(a)
		if err != nil || first < 0 {
			return nil, fmt.Errorf("invalid CPU list %q", value)
		}
		last := first
		if rangeFound {
			last, err = strconv.Atoi(b)
			if err != nil || last < first {
				return nil, fmt.Errorf("invalid CPU list %q", value)
			}
		}
		if maxCPU >= 0 {
			if last > maxCPU {
				return nil, fmt.Errorf("CPU %d exceeds the native affinity mask", last)
			}
			if last-first >= maxCPU+1-len(cpus) {
				return nil, fmt.Errorf("CPU list has more entries than the native affinity mask")
			}
		} else if last-first > 65535 {
			return nil, fmt.Errorf("invalid CPU list %q", value)
		}
		for cpu := first; ; cpu++ {
			cpus = append(cpus, cpu)
			if cpu == last {
				break
			}
		}
	}
	return cpus, nil
}

type cpuCore struct {
	cpus            []int
	siblings        []int
	freq            int64
	unknownTopology bool
}

func exactTopology(probe func() ([]*cpuCore, error)) ([]*cpuCore, error) {
	if probe != nil {
		return probe()
	}
	return cpuCores()
}

// cpuCores groups the allowed CPUs by core, in CPU-number order.
func cpuCores() ([]*cpuCore, error) {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return nil, err
	}
	var cpus []int
	for _, line := range strings.Split(string(status), "\n") {
		if value, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
			cpus, err = parseCPUList(value)
			if err != nil {
				return nil, err
			}
		}
	}
	if len(cpus) == 0 {
		return nil, fmt.Errorf("the allowed CPU mask is empty")
	}
	var cores []*cpuCore
	byID := make(map[string]*cpuCore)
	for _, cpu := range cpus {
		prefix := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/", cpu)
		idBytes, _ := os.ReadFile(prefix + "topology/core_cpus_list")
		id := strings.TrimSpace(string(idBytes))
		item := byID[id]
		if item == nil || id == "" {
			siblings, err := parseCPUList(id)
			freqBytes, _ := os.ReadFile(prefix + "cpufreq/cpuinfo_max_freq")
			freq, _ := strconv.ParseInt(strings.TrimSpace(string(freqBytes)), 10, 64)
			item = &cpuCore{freq: freq, siblings: siblings, unknownTopology: err != nil}
			byID[id] = item
			cores = append(cores, item)
		}
		item.cpus = append(item.cpus, cpu)
	}
	return cores, nil
}

// threadOrder lists one thread of each core in the given core order, then the
// sibling threads in the same order.
func threadOrder(cores []*cpuCore) []int {
	var ordered []int
	for rank, added := 0, true; added; rank++ {
		added = false
		for _, core := range cores {
			if rank < len(core.cpus) {
				ordered = append(ordered, core.cpus[rank])
				added = true
			}
		}
	}
	return ordered
}

// soakCPUOrder lists the slowest cores first: one thread per core, then the
// siblings. Soak masks come from its head, so the regular pool keeps the fast
// cores. A pinned soak run loses nothing by that: on a fast core whose other
// thread is busy it took 175 s, alone on a slow core 180 s (2026-11-10).
func soakCPUOrder() ([]int, error) {
	cores, err := cpuCores()
	if err != nil {
		return nil, err
	}
	sortSlowFirst(cores)
	return threadOrder(cores), nil
}

func sortSlowFirst(cores []*cpuCore) {
	sort.SliceStable(cores, func(i, j int) bool { return cores[i].freq < cores[j].freq })
}

// Each exact observer and its child share one logical CPU. Leave its siblings
// idle within this run: a busy sibling would share that core's execution time.
func exactMemoryCPUs(
	cores []*cpuCore, slots int, idle map[int]float64, fixed []int,
) (native, regular []int, err error) {
	if len(fixed) == 0 && (slots < 1 || slots >= len(cores)) {
		return nil, nil, fmt.Errorf(
			"%d exact memory slots need %d distinct cores including one for other tests; found %d",
			slots, slots+1, len(cores),
		)
	}
	const spare = 3
	if len(fixed) > 0 && (slots < 1 || slots > len(cores)-spare) {
		return nil, nil, fmt.Errorf("%d exact slots need %d spare physical cores; found %d total",
			slots, spare, len(cores))
	}
	observed, allFreq := true, true
	owner := make(map[int]*cpuCore)
	for _, core := range cores {
		if core.unknownTopology || len(core.cpus) == 0 {
			return nil, nil, fmt.Errorf("cannot establish physical core isolation for exact memory tests")
		}
		siblings := core.siblings
		if len(siblings) == 0 {
			siblings = core.cpus
		}
		allFreq = allFreq && core.freq > 0
		for _, cpu := range siblings {
			if owner[cpu] != nil {
				return nil, nil, fmt.Errorf("overlapping physical core topology for CPU %d", cpu)
			}
			owner[cpu] = core
			_, ok := idle[cpu]
			observed = observed && ok
		}
	}
	for _, core := range cores {
		for _, cpu := range core.cpus {
			if owner[cpu] != core {
				return nil, nil, fmt.Errorf("inconsistent physical core topology for CPU %d", cpu)
			}
		}
	}
	if len(fixed) > 0 {
		if len(fixed) != slots {
			return nil, nil, fmt.Errorf("expected %d explicit exact CPUs; got %d", slots, len(fixed))
		}
		reserved := make(map[*cpuCore]bool)
		for _, cpu := range fixed {
			core := owner[cpu]
			if core == nil || !slices.Contains(core.cpus, cpu) {
				return nil, nil, fmt.Errorf("exact CPU %d is not in the allowed affinity", cpu)
			}
			if reserved[core] {
				return nil, nil, fmt.Errorf("exact CPU %d repeats an already reserved physical core", cpu)
			}
			reserved[core] = true
		}
		var remaining []*cpuCore
		for _, core := range cores {
			if !reserved[core] {
				remaining = append(remaining, core)
			}
		}
		return slices.Clone(fixed), threadOrder(remaining), nil
	}
	type ranked struct {
		core   *cpuCore
		thread int
		score  float64
	}
	order := make([]ranked, 0, len(cores))
	for _, core := range cores {
		thread, score := core.cpus[0], float64(core.freq)
		if observed {
			if !allFreq {
				score = 1
			}
			for _, cpu := range core.cpus {
				if idle[cpu] > idle[thread] {
					thread = cpu
				}
			}
			siblings := core.siblings
			if len(siblings) == 0 {
				siblings = core.cpus
			}
			var sum float64
			for _, cpu := range siblings {
				sum += idle[cpu]
			}
			// A busy sibling shares the physical core. Use the mean idle
			// fraction to rank cores, then pin to the least busy allowed thread.
			score *= sum / float64(len(siblings))
		}
		order = append(order, ranked{core, thread, score})
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].score > order[j].score })
	var remaining []*cpuCore
	for i, item := range order {
		if i < slots {
			native = append(native, item.thread)
		} else {
			remaining = append(remaining, item.core)
		}
	}
	return native, threadOrder(remaining), nil
}

type cpuTicks struct{ idle, total uint64 }

// The first eight fields of /proc/stat count time once; guest time also
// appears in user and nice, so the guest fields must not be added again.
func cpuTimeSample(data string) map[int]cpuTicks {
	result := make(map[int]cpuTicks)
	for line := range strings.SplitSeq(data, "\n") {
		name, values, found := strings.Cut(line, " ")
		if !found || !strings.HasPrefix(name, "cpu") {
			break
		}
		cpu, err := strconv.Atoi(name[3:])
		if err != nil || cpu < 0 {
			continue
		}
		fields := strings.Fields(values)
		if len(fields) < 8 {
			continue
		}
		var sample cpuTicks
		valid := true
		for i, s := range fields[:8] {
			n, err := strconv.ParseUint(s, 10, 64)
			if err != nil || ^uint64(0)-sample.total < n {
				valid = false
				break
			}
			sample.total += n
			if i == 3 || i == 4 {
				sample.idle += n
			}
		}
		if valid {
			result[cpu] = sample
		}
	}
	return result
}

func readCPUTicks() map[int]cpuTicks {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return nil
	}
	return cpuTimeSample(string(data))
}

func idleDuringPreparation(before, after map[int]cpuTicks) map[int]float64 {
	result := make(map[int]float64)
	for cpu, b := range after {
		a, ok := before[cpu]
		if !ok || b.total <= a.total || b.idle < a.idle {
			continue
		}
		total, idle := b.total-a.total, b.idle-a.idle
		if total >= 10 && idle <= total {
			result[cpu] = float64(idle) / float64(total)
		}
	}
	return result
}
