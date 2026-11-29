package goshard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// SealedPlacement is the sharder part of one caller-owned, kernel-scoped layout.
type SealedPlacement struct {
	Setup, Exact         SealedLane
	Prep, Regular, Quiet []SealedLane
}

// SealedLane names a hard executor lane, its online CPU set and its whole-core reservation.
type SealedLane struct {
	ID                 string
	CPUs, ReservedCPUs []int
}

var errSealedPlacement = errors.New("sealed placement refused")

func bindSealedPlacement(plan SealedPlacement, slots int, sysfs string) (SealedPlacement, error) {
	cloneLane := func(lane SealedLane) SealedLane {
		lane.CPUs = slices.Clone(lane.CPUs)
		lane.ReservedCPUs = slices.Clone(lane.ReservedCPUs)
		return lane
	}
	plan.Setup, plan.Exact = cloneLane(plan.Setup), cloneLane(plan.Exact)
	plan.Prep = slices.Clone(plan.Prep)
	plan.Regular = slices.Clone(plan.Regular)
	plan.Quiet = slices.Clone(plan.Quiet)
	for _, group := range [][]SealedLane{plan.Prep, plan.Regular, plan.Quiet} {
		for i := range group {
			group[i] = cloneLane(group[i])
		}
	}
	return plan, checkSealedPlacement(plan, slots, sysfs)
}

func checkSealedPlacement(plan SealedPlacement, slots int, sysfs string) error {
	if len(plan.Prep) == 0 || len(plan.Regular) == 0 || len(plan.Quiet) < quietCores {
		return fmt.Errorf("sealed placement requires prep, regular and at least %d quiet lanes",
			quietCores)
	}
	if slots < 1 || slots > 8 || len(plan.Exact.CPUs) != slots {
		return fmt.Errorf("the sealed exact lane must supply %d native CPU tokens", slots)
	}
	data, err := os.ReadFile(filepath.Join(sysfs, "online"))
	if err != nil {
		return fmt.Errorf("read sealed lane CPU topology: %w", err)
	}
	online, err := parseCPUList(string(data))
	if err != nil {
		return err
	}
	siblings := make(map[int][]int)
	readSiblings := func(cpu int) ([]int, error) {
		if set, ok := siblings[cpu]; ok {
			return set, nil
		}
		file := filepath.Join(sysfs, fmt.Sprintf("cpu%d/topology/thread_siblings_list", cpu))
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read sealed lane CPU topology: %w", err)
		}
		set, err := parseCPUList(string(raw))
		if err != nil || !slices.Contains(set, cpu) {
			return nil, fmt.Errorf("invalid sealed lane topology for CPU %d", cpu)
		}
		slices.Sort(set)
		if len(slices.Compact(slices.Clone(set))) != len(set) {
			return nil, fmt.Errorf("duplicate sealed lane siblings for CPU %d", cpu)
		}
		siblings[cpu] = set
		return set, nil
	}
	seenLane := make(map[string]bool)
	owners := make(map[int]string)
	groups := [][]SealedLane{{plan.Setup}, plan.Prep, {plan.Exact}, plan.Regular, plan.Quiet}
	for _, group := range groups {
		for _, lane := range group {
			if lane.ID == "" || strings.TrimSpace(lane.ID) != lane.ID || seenLane[lane.ID] ||
				len(lane.CPUs) == 0 {
				return fmt.Errorf("missing, invalid or duplicate sealed lane %q", lane.ID)
			}
			seenLane[lane.ID] = true
			selected := make(map[int]bool, len(lane.CPUs))
			reserved := make(map[int]bool, len(lane.ReservedCPUs))
			for _, cpu := range lane.CPUs {
				if !slices.Contains(online, cpu) || selected[cpu] {
					return fmt.Errorf("sealed lane %q repeats or requests offline CPU %d", lane.ID, cpu)
				}
				selected[cpu] = true
				group, err := readSiblings(cpu)
				if err != nil {
					return err
				}
				for _, sibling := range group {
					if !slices.Contains(online, sibling) {
						return fmt.Errorf("sealed lane %q has an offline sibling %d", lane.ID, sibling)
					}
					reciprocal, err := readSiblings(sibling)
					if err != nil || !slices.Equal(group, reciprocal) {
						return fmt.Errorf("inconsistent sealed sibling topology for CPU %d: %v",
							sibling, err)
					}
					if prior, exists := owners[sibling]; exists && prior != lane.ID {
						return fmt.Errorf("sealed lanes %q and %q share physical sibling %d",
							prior, lane.ID, sibling)
					}
					owners[sibling] = lane.ID
					reserved[sibling] = true
				}
			}
			if len(reserved) != len(lane.ReservedCPUs) {
				return fmt.Errorf("sealed lane %q must declare its exact whole-core reservation", lane.ID)
			}
			for _, cpu := range lane.ReservedCPUs {
				if !reserved[cpu] {
					return fmt.Errorf("sealed lane %q has a false or duplicate reserved CPU %d",
						lane.ID, cpu)
				}
				delete(reserved, cpu)
			}
		}
	}
	for _, cpu := range plan.Exact.CPUs {
		if cpu > exactMaxCPU {
			return fmt.Errorf("sealed exact CPU %d cannot fit the native affinity mask", cpu)
		}
		for _, sibling := range siblings[cpu] {
			if sibling != cpu && slices.Contains(plan.Exact.CPUs, sibling) {
				return fmt.Errorf("sealed exact CPU tokens repeat physical core %d/%d", cpu, sibling)
			}
		}
	}
	for _, lane := range plan.Quiet {
		group := siblings[lane.CPUs[0]]
		if len(group) != len(lane.CPUs) || !slices.Equal(slices.Sorted(slices.Values(group)),
			slices.Sorted(slices.Values(lane.CPUs))) {
			return fmt.Errorf("sealed quiet lane %q must contain one whole physical core", lane.ID)
		}
	}
	return nil
}

func checkPlacedReceipt(lane *SealedLane, job verifyexec.Job, phase string,
	out verifyexec.Outcome,
) error {
	rec := out.ExactMeter
	if rec == nil || rec.Job != job.Name || rec.RunKey != job.RunKey || rec.Lane != lane.ID ||
		rec.Phase != phase || rec.Admitted == 0 || rec.Released <= rec.Admitted ||
		rec.Weight != job.CompilerWeight || rec.MemoryHintBytes != uint64(job.MemoryMiB)<<20 ||
		(job.CPUBudgetSeconds > 0 && rec.JobCPUCapUsec != uint64(job.CPUBudgetSeconds*1e6)) {
		return fmt.Errorf("missing or invalid meter reservation for lane %q", lane.ID)
	}
	scope := out.Exact
	if scope == nil || scope.Cgroup == "" || !scope.Removed || !out.SwapAccounted ||
		out.SwapInPages != 0 || out.SwapOutPages != 0 ||
		scope.SwapMaxBytes != 0 || scope.SwapPeakBytes != 0 {
		return fmt.Errorf("missing or invalid CPU/swap scope evidence for lane %q", lane.ID)
	}
	for _, key := range []string{"high", "max", "fail"} {
		if count, ok := scope.SwapEvents[key]; !ok || count != 0 {
			return fmt.Errorf("missing or nonzero swap event %q for lane %q", key, lane.ID)
		}
	}
	effective, err := parseCPUList(scope.EffectiveCPUs)
	reserved, reserveErr := parseCPUList(scope.ReservedCPUs)
	slices.Sort(effective)
	slices.Sort(reserved)
	if err != nil || reserveErr != nil ||
		!slices.Equal(effective, slices.Sorted(slices.Values(lane.CPUs))) ||
		!slices.Equal(reserved, slices.Sorted(slices.Values(lane.ReservedCPUs))) {
		return fmt.Errorf("scope CPU receipt does not match sealed lane %q", lane.ID)
	}
	return nil
}

func (plan SealedPlacement) eligible(job shard) []SealedLane {
	switch {
	case job.stage == pipelineBuild || job.stage == pipelineVet:
		return plan.Prep
	case job.Quiet:
		return plan.Quiet
	case job.Soak:
		return []SealedLane{plan.Exact}
	default:
		return plan.Regular
	}
}
