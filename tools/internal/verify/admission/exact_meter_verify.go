//go:build linux

package admission

import (
	"errors"
	"fmt"
	"math"
	"path"
	"reflect"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// VerifyExactMeter replays the admitted and released ordinals against the
// frozen plan. The caller must also reconcile job names and results against
// its manifest, retain the receipts, and verify compiler accounting separately.
func VerifyExactMeter(expected ExactMeterSpec, summary ExactMeterSummary,
	outcomes []verifyexec.Outcome,
) error {
	return verifyExactMeter(hostCPU, expected, summary, outcomes)
}

func verifyExactMeter(root string, expected ExactMeterSpec, summary ExactMeterSummary,
	outcomes []verifyexec.Outcome,
) error {
	if !reflect.DeepEqual(expected, summary.Spec) || !summary.ScopeRemoved ||
		!path.IsAbs(summary.PayloadCgroup) ||
		path.Clean(summary.PayloadCgroup) != summary.PayloadCgroup ||
		path.Base(summary.PayloadCgroup) != "payload" || summary.Jobs != uint64(len(outcomes)) ||
		summary.Events != 2*summary.Jobs+1 || summary.QuietBarrier == 0 ||
		summary.QuietBarrier > summary.Events {
		return errors.New("exact meter summary is incomplete or unrelated to the requested plan")
	}
	plan, _, err := prepareExactMeter(root, expected)
	if err != nil || !reflect.DeepEqual(plan.summary.ReservedCPUs, summary.ReservedCPUs) ||
		plan.summary.TotalCPUCapUsec != summary.TotalCPUCapUsec {
		return fmt.Errorf("exact meter plan or limits do not match physical layout: %v", err)
	}
	if cap := summary.TotalCPUCapUsec; cap != 0 && summary.TotalCPUUsec > cap {
		return ErrExactCPUBudget
	}
	events := make([]*verifyexec.ExactMeterReceipt, summary.Events+1)
	groups := make(map[string]bool, len(outcomes))
	var cpu uint64
	var bootstrap *verifyexec.ExactBootstrapEvidence
	for _, out := range outcomes {
		receipt := out.ExactMeter
		if receipt == nil || receipt.Job == "" || receipt.Admitted == 0 ||
			receipt.Admitted >= receipt.Released || receipt.Released > summary.Events ||
			receipt.Admitted == summary.QuietBarrier || receipt.Released == summary.QuietBarrier ||
			events[receipt.Admitted] != nil || events[receipt.Released] != nil {
			return errors.New("exact meter job has invalid admission or release ordinals")
		}
		lane := plan.lanes[receipt.Lane]
		if lane == nil || string(lane.phase) != receipt.Phase || receipt.Weight < 0 ||
			receipt.Weight > expected.MaxWeight || receipt.MemoryHintBytes == 0 ||
			receipt.MemoryHintBytes > expected.MemoryHintLimitBytes ||
			math.IsNaN(receipt.PressureAvg10) || receipt.PressureAvg10 < 0 ||
			receipt.PressureAvg10 > expected.MaxMemoryPSIAvg10 {
			return errors.New("exact meter job reservation exceeds the requested plan")
		}
		if err := verifyExactJob(out, lane.cpu, receipt.JobCPUCapUsec); err != nil {
			return err
		}
		if receipt.Bootstrap != nil {
			if bootstrap != nil || receipt.Admitted != 1 || receipt.Released != 2 ||
				receipt.Phase != string(ExactWork) || out.ExitCode != 0 ||
				!exactHexDigest(receipt.Bootstrap.ProofSHA256) {
				return errors.New("exact bootstrap is not the first successful work job")
			}
			bootstrap = receipt.Bootstrap
		}
		name := out.Exact.Cgroup
		if path.Clean(name) != name || path.Dir(name) != summary.PayloadCgroup ||
			groups[name] || out.Exact.CPUUsec > math.MaxUint64-cpu {
			return errors.New("exact job cgroup does not belong to this payload or is duplicated")
		}
		groups[name] = true
		cpu += out.Exact.CPUUsec
		events[receipt.Admitted], events[receipt.Released] = receipt, receipt
	}
	if !reflect.DeepEqual(summary.Bootstrap, bootstrap) {
		return errors.New("exact meter bootstrap evidence does not reconcile")
	}
	if !exactCPUReconciles(summary.TotalCPUUsec, cpu, summary.Jobs) {
		return errors.New("exact meter CPU counter does not reconcile with the job scopes")
	}
	busy := make(map[string]bool, len(plan.lanes))
	active, weight, peakJobs, peakWeight := 0, 0, 0, 0
	var hints, peakHints uint64
	for i := uint64(1); i <= summary.Events; i++ {
		receipt := events[i]
		if i == summary.QuietBarrier {
			if active != 0 {
				return errors.New("exact quiet barrier did not drain all work")
			}
			continue
		}
		if receipt == nil || (i < summary.QuietBarrier) != (receipt.Phase == string(ExactWork)) {
			return errors.New("exact meter job crossed the quiet barrier or missing event")
		}
		if i == receipt.Admitted {
			if busy[receipt.Lane] || active == expected.MaxJobs ||
				receipt.Weight > expected.MaxWeight-weight ||
				receipt.MemoryHintBytes > expected.MemoryHintLimitBytes-hints {
				return errors.New("exact meter exceeded lane, job, weight or hint capacity")
			}
			busy[receipt.Lane] = true
			active++
			weight += receipt.Weight
			hints += receipt.MemoryHintBytes
			if expected.MemoryReserveBytes+hints > receipt.MemAvailableBytes {
				return errors.New("exact meter violated memory reserve at admission")
			}
			peakJobs, peakWeight, peakHints = max(peakJobs, active),
				max(peakWeight, weight), max(peakHints, hints)
		} else {
			busy[receipt.Lane] = false
			active--
			weight -= receipt.Weight
			hints -= receipt.MemoryHintBytes
		}
	}
	if active != 0 || peakJobs != summary.PeakJobs || peakWeight != summary.PeakWeight ||
		peakHints != summary.PeakHintBytes {
		return errors.New("exact meter high-water or terminal state does not reconcile")
	}
	return nil
}
