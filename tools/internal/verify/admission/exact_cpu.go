//go:build linux

package admission

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const hostCPU = "/sys/devices/system/cpu"

type exactLane struct {
	mask     string
	reserved string
	cores    int
	busy     bool
}

func exactLayout(root string, plan map[string]string) (map[string]*exactLane, error) {
	if len(plan) == 0 {
		return nil, fmt.Errorf("exact admission requires at least one CPU lane")
	}
	online, err := readControl(root, "online")
	if err != nil {
		return nil, err
	}
	cpus, err := exactCPUList(online)
	if err != nil {
		return nil, err
	}
	owners := make(map[int]string)
	lanes := make(map[string]*exactLane, len(plan))
	for name, mask := range plan {
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("exact admission has an empty lane name")
		}
		selected, err := exactCPUList(mask)
		if err != nil {
			return nil, fmt.Errorf("exact lane %q: %w", name, err)
		}
		physical := make(map[int]bool)
		cores := make(map[int]bool)
		for _, cpu := range selected {
			if !slices.Contains(cpus, cpu) {
				return nil, fmt.Errorf("exact lane %q requests offline CPU %d", name, cpu)
			}
			group, err := exactSiblings(root, cpu)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(group, cpu) {
				return nil, fmt.Errorf("exact CPU %d is absent from its sibling group", cpu)
			}
			cores[group[0]] = true
			for _, sibling := range group {
				if !slices.Contains(cpus, sibling) {
					return nil, fmt.Errorf("exact CPU %d has an offline sibling %d", cpu, sibling)
				}
				reciprocal, err := exactSiblings(root, sibling)
				if err != nil {
					return nil, err
				}
				if !slices.Equal(group, reciprocal) {
					return nil, fmt.Errorf("inconsistent sibling topology for CPU %d", sibling)
				}
				if other, ok := owners[sibling]; ok && other != name {
					return nil, fmt.Errorf(
						"exact lanes %q and %q share physical CPU sibling %d", name, other, sibling,
					)
				}
				owners[sibling], physical[sibling] = name, true
			}
		}
		reserved := make([]int, 0, len(physical))
		for cpu := range physical {
			reserved = append(reserved, cpu)
		}
		slices.Sort(reserved)
		lanes[name] = &exactLane{
			mask: formatExactCPUs(selected), reserved: formatExactCPUs(reserved), cores: len(cores),
		}
	}
	return lanes, nil
}

func exactSiblings(root string, cpu int) ([]int, error) {
	dir := filepath.Join(root, fmt.Sprintf("cpu%d", cpu), "topology")
	raw, err := readControl(dir, "thread_siblings_list")
	if err != nil {
		return nil, err
	}
	return exactCPUList(raw)
}

func exactCPUList(raw string) ([]int, error) {
	const maxCPU = 1<<16 - 1
	invalid := func() ([]int, error) { return nil, fmt.Errorf("invalid exact CPU list %q", raw) }
	var result []int
	seen := make(map[int]bool)
	for _, item := range strings.Split(raw, ",") {
		lo, hi, isRange := strings.Cut(item, "-")
		a, err := strconv.ParseUint(lo, 10, 16)
		if err != nil || a > maxCPU {
			return invalid()
		}
		b := a
		if isRange {
			b, err = strconv.ParseUint(hi, 10, 16)
			if err != nil || b < a || b > maxCPU {
				return invalid()
			}
		}
		for cpu := int(a); cpu <= int(b); cpu++ {
			if seen[cpu] {
				return invalid()
			}
			seen[cpu] = true
			result = append(result, cpu)
		}
	}
	slices.Sort(result)
	return result, nil
}

func formatExactCPUs(cpus []int) string {
	values := make([]string, len(cpus))
	for i, cpu := range cpus {
		values[i] = strconv.Itoa(cpu)
	}
	return strings.Join(values, ",")
}

func readControl(group, name string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(group, name))
	return strings.TrimSpace(string(raw)), err
}
