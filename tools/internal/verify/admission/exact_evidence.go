//go:build linux

package admission

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func exactEvidence(group string, lane *exactLane,
	fresh bool) (*verifyexec.ExactScope, scopeMetric, error) {
	var metric scopeMetric
	live, err := populated(group)
	if err != nil || live {
		return nil, metric, fmt.Errorf("exact cgroup must be empty (populated=%t): %v", live, err)
	}
	for _, control := range []string{"cpuset.cpus", "cpuset.cpus.effective"} {
		raw, err := readControl(group, control)
		if err != nil {
			return nil, metric, err
		}
		cpus, err := exactCPUList(raw)
		if err != nil || formatExactCPUs(cpus) != lane.mask {
			return nil, metric, fmt.Errorf("%s = %q, exact lane requires %q", control, raw, lane.mask)
		}
	}
	for _, control := range [][2]string{
		{"cgroup.type", "domain"}, {"cgroup.max.descendants", "0"},
		{"memory.swap.max", "0"}, {"memory.swap.current", "0"}, {"memory.swap.peak", "0"},
	} {
		raw, err := readControl(group, control[0])
		if err != nil {
			return nil, metric, err
		}
		if raw != control[1] {
			return nil, metric, fmt.Errorf("%s = %q, exact lane requires %q",
				control[0], raw, control[1])
		}
	}
	events, err := exactCounters(group, "memory.swap.events", "high", "max", "fail")
	if err != nil {
		return nil, metric, err
	}
	for event, count := range events {
		if count != 0 {
			return nil, metric, fmt.Errorf("exact cgroup registered swap event %s=%d", event, count)
		}
	}
	pages, err := exactCounters(group, "memory.stat", "pswpin", "pswpout")
	if err != nil {
		return nil, metric, err
	}
	if pages["pswpin"] != 0 || pages["pswpout"] != 0 {
		return nil, metric, fmt.Errorf("exact cgroup recorded swapped pages: %v", pages)
	}
	cpu, err := exactCounters(group, "cpu.stat", "usage_usec")
	if err != nil {
		return nil, metric, err
	}
	peak, err := readControl(group, "memory.peak")
	if err != nil {
		return nil, metric, err
	}
	metric.MemoryPeakBytes, err = strconv.ParseInt(peak, 10, 64)
	if err != nil || metric.MemoryPeakBytes < 0 || (!fresh && metric.MemoryPeakBytes == 0) {
		return nil, metric, fmt.Errorf("invalid exact cgroup memory peak %q", peak)
	}
	metric.CPUUsec = int64(cpu["usage_usec"])
	if metric.CPUUsec < 0 || fresh && (metric.MemoryPeakBytes != 0 || metric.CPUUsec != 0) {
		return nil, metric, fmt.Errorf("invalid accounting baseline in exact cgroup %s", group)
	}
	rel, err := filepath.Rel(exactCgroupRoot, group)
	if err != nil {
		return nil, metric, err
	}
	return &verifyexec.ExactScope{
		Cgroup: "/" + rel, EffectiveCPUs: lane.mask, ReservedCPUs: lane.reserved, SwapEvents: events,
	}, metric, nil
}

func exactCounters(group, file string, keys ...string) (map[string]uint64, error) {
	raw, err := readControl(group, file)
	if err != nil {
		return nil, err
	}
	found := make(map[string]uint64, len(keys))
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, " ")
		if !slices.Contains(keys, key) {
			continue
		}
		n, err := strconv.ParseUint(value, 10, 64)
		_, dup := found[key]
		if !ok || err != nil || dup {
			return nil, fmt.Errorf("invalid exact cgroup counter %s: %q", file, line)
		}
		found[key] = n
	}
	if len(found) != len(keys) {
		return nil, fmt.Errorf("required exact cgroup counters %v missing in %s", keys, file)
	}
	return found, nil
}
