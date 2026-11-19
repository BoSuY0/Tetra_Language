//go:build linux

package admission

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// ExactPhase separates concurrent work from the terminal quiet phase.
type ExactPhase string

const (
	ExactWork  ExactPhase = "work"
	ExactQuiet ExactPhase = "quiet"
)

// ExactLaneSpec is a fixed logical mask with whole-core reservations.
type ExactLaneSpec struct {
	ID    string     `json:"id"`
	CPUs  string     `json:"cpus"`
	Phase ExactPhase `json:"phase"`
}

// ExactMeterSpec describes every concurrent lane and the run-wide limits.
// Weight reserves scheduling capacity only. Memory hints are not memory.max.
// A zero CPU budget means no cumulative CPU limit.
type ExactMeterSpec struct {
	Lanes                 []ExactLaneSpec `json:"lanes"`
	MaxJobs               int             `json:"max_jobs"`
	MaxWeight             int             `json:"max_reservation_weight"`
	MemoryHintLimitBytes  uint64          `json:"memory_hint_limit_bytes"`
	MemoryReserveBytes    uint64          `json:"memory_reserve_bytes"`
	MaxMemoryPSIAvg10     float64         `json:"max_memory_psi_some_avg10"`
	TotalCPUBudgetSeconds float64         `json:"total_cpu_budget_seconds"`
}

// ExactMeterSummary is eligible only after a successful Close and reconciliation
// with the required job inventory and separate compiler-occupancy receipt.
type ExactMeterSummary struct {
	Spec            ExactMeterSpec                     `json:"spec"`
	ReservedCPUs    map[string]string                  `json:"reserved_cpus_by_lane"`
	QuietBarrier    uint64                             `json:"quiet_barrier"`
	Jobs            uint64                             `json:"jobs"`
	Events          uint64                             `json:"events"`
	PeakJobs        int                                `json:"peak_jobs"`
	PeakWeight      int                                `json:"peak_reservation_weight"`
	PeakHintBytes   uint64                             `json:"peak_memory_hint_bytes"`
	TotalCPUCapUsec uint64                             `json:"total_cpu_cap_usec"`
	TotalCPUUsec    uint64                             `json:"total_cpu_usec"`
	ScopeRemoved    bool                               `json:"scope_removed"`
	PayloadCgroup   string                             `json:"payload_cgroup"`
	Bootstrap       *verifyexec.ExactBootstrapEvidence `json:"bootstrap,omitempty"`
}

// ErrExactCPUBudget rejects a job or run that exceeded its cgroup CPU-time ceiling.
// Sampling triggers a kill; the terminal counter is authoritative.
var ErrExactCPUBudget = errors.New("exact CPU time budget exceeded")

const exactMeterTick = 20 * time.Millisecond

type exactMeterBackend interface {
	run(context.Context, verifyexec.Job, uint64) (verifyexec.Outcome, error)
	cpuUsec() (uint64, error)
	Close() error
}

type exactMeterLane struct {
	phase ExactPhase
	cpu   *exactLane
	busy  bool
}

// ExactMeter owns one exact backend and arbitrates every setup, shard, side and
// live job as well as terminal quiet jobs in the same Go control plane.
type ExactMeter struct {
	mu        sync.Mutex
	changed   chan struct{}
	spec      ExactMeterSpec
	backend   exactMeterBackend
	lanes     map[string]*exactMeterLane
	phase     ExactPhase
	draining  bool
	closed    bool
	pending   int
	active    int
	weight    int
	hints     uint64
	cpuSum    uint64
	failed    error
	summary   ExactMeterSummary
	ctx       context.Context
	stop      context.CancelCauseFunc
	watchDone chan struct{}
	memory    func() (uint64, float64, error)
}

var _ verifyexec.Executor = (*ExactMeter)(nil)

// NewExactMeter creates an exact session; ctx controls its entire lifetime.
func NewExactMeter(ctx context.Context, spec ExactMeterSpec) (*ExactMeter, error) {
	m, hard, err := prepareExactMeter(hostCPU, spec)
	if err != nil {
		return nil, err
	}
	backend, err := newExact(ctx, hard)
	if err != nil {
		return nil, err
	}
	backend.jobs = filepath.Join(backend.root, "payload")
	if err := os.Mkdir(backend.jobs, 0o700); err != nil {
		return nil, errors.Join(ErrExactUnavailable, err, backend.Close())
	}
	const controllers = "+cpuset +cpu +memory"
	if err := writeControl(backend.jobs, "cgroup.subtree_control", controllers); err != nil {
		return nil, errors.Join(ErrExactUnavailable, err, backend.Close())
	}
	used, err := backend.cpuUsec()
	if err != nil || used != 0 {
		return nil, errors.Join(ErrExactUnavailable, err, backend.Close(),
			fmt.Errorf("exact payload CPU baseline: %d", used))
	}
	m.summary.PayloadCgroup = backend.jobs[len(exactCgroupRoot):]
	m.start(ctx, backend, exactHostMemory)
	return m, nil
}

func exactHostMemory() (uint64, float64, error) {
	available, err := availableMemory()
	if err != nil {
		return 0, 0, err
	}
	pressure, err := memoryPressureAvg10()
	return available, pressure, err
}

func (e *Exact) cpuUsec() (uint64, error) { return exactCPUUsec(e.jobs) }

func exactLimitUsec(seconds float64) (uint64, error) {
	if seconds == 0 {
		return 0, nil
	}
	usec := seconds * 1e6
	if math.IsNaN(usec) || usec < 1 || usec >= float64(uint64(1)<<63) {
		return 0, fmt.Errorf("invalid exact CPU budget %v seconds", seconds)
	}
	return uint64(usec), nil
}

func prepareExactMeter(root string, spec ExactMeterSpec) (
	*ExactMeter, map[string]*exactLane, error,
) {
	if spec.MaxJobs <= 0 || spec.MaxWeight < 1 || spec.MaxWeight > 4 ||
		spec.MemoryHintLimitBytes == 0 || spec.MemoryReserveBytes == 0 ||
		spec.MemoryHintLimitBytes > math.MaxUint64-spec.MemoryReserveBytes ||
		math.IsNaN(spec.MaxMemoryPSIAvg10) || spec.MaxMemoryPSIAvg10 < 0 ||
		spec.MaxMemoryPSIAvg10 > 100 {
		return nil, nil, errors.New("invalid exact meter limits")
	}
	cpu, err := exactLimitUsec(spec.TotalCPUBudgetSeconds)
	if err != nil {
		return nil, nil, err
	}
	m := &ExactMeter{spec: spec, phase: ExactWork, changed: make(chan struct{}),
		lanes: make(map[string]*exactMeterLane), watchDone: make(chan struct{})}
	m.spec.Lanes = append([]ExactLaneSpec(nil), spec.Lanes...)
	m.summary = ExactMeterSummary{Spec: m.spec, TotalCPUCapUsec: cpu,
		ReservedCPUs: make(map[string]string)}
	byPhase := map[ExactPhase]map[string]string{ExactWork: {}, ExactQuiet: {}}
	for _, lane := range m.spec.Lanes {
		if _, ok := m.lanes[lane.ID]; ok {
			return nil, nil, fmt.Errorf("duplicate exact lane %q", lane.ID)
		}
		plan, ok := byPhase[lane.Phase]
		if !ok {
			return nil, nil, fmt.Errorf("unknown exact lane phase %q", lane.Phase)
		}
		plan[lane.ID] = lane.CPUs
		m.lanes[lane.ID] = &exactMeterLane{phase: lane.Phase}
	}
	if len(byPhase[ExactQuiet]) < 3 {
		return nil, nil, errors.New("quiet phase needs at least three distinct physical core lanes")
	}
	hard := make(map[string]*exactLane, len(m.lanes))
	for phase, lanes := range byPhase {
		layout, err := exactLayout(root, lanes)
		if err != nil {
			return nil, nil, fmt.Errorf("exact %s layout: %w", phase, err)
		}
		for id, lane := range layout {
			if phase == ExactQuiet && lane.cores != 1 {
				return nil, nil, fmt.Errorf("quiet lane %q must use exactly one physical core", id)
			}
			hard[id], m.lanes[id].cpu, m.summary.ReservedCPUs[id] = lane, lane, lane.reserved
		}
	}
	return m, hard, nil
}

func (m *ExactMeter) start(ctx context.Context, backend exactMeterBackend,
	memory func() (uint64, float64, error),
) {
	m.ctx, m.stop = context.WithCancelCause(ctx)
	m.backend, m.memory = backend, memory
	go m.watch()
}

func (m *ExactMeter) signal() {
	close(m.changed)
	m.changed = make(chan struct{})
}

func (m *ExactMeter) fail(err error) {
	if m.failed == nil {
		m.failed = err
		m.stop(err)
	}
}

func (m *ExactMeter) memoryOK() (uint64, float64, error) {
	available, pressure, err := m.memory()
	if err == nil && (math.IsNaN(pressure) || math.IsInf(pressure, 0) || pressure < 0 ||
		pressure > m.spec.MaxMemoryPSIAvg10 || available < m.spec.MemoryReserveBytes) {
		err = fmt.Errorf("exact memory reserve/pressure: available %d bytes, PSI some avg10 %.2f",
			available, pressure)
	}
	return available, pressure, err
}

func (m *ExactMeter) watch() {
	defer close(m.watchDone)
	ticker := time.NewTicker(exactMeterTick)
	defer ticker.Stop()
	var lastMemory time.Time
	for {
		select {
		case <-m.ctx.Done():
			return
		case now := <-ticker.C:
			m.mu.Lock()
			if m.active != 0 && !m.closed && m.failed == nil {
				if limit := m.summary.TotalCPUCapUsec; limit != 0 {
					used, err := m.backend.cpuUsec()
					if err != nil {
						m.fail(err)
					} else if used > limit {
						m.fail(fmt.Errorf("%w: total %d µs, limit %d µs",
							ErrExactCPUBudget, used, limit))
					}
				}
				if now.Sub(lastMemory) >= 200*time.Millisecond && m.failed == nil {
					_, _, err := m.memoryOK()
					if err != nil {
						m.fail(err)
					}
					lastMemory = now
					m.signal()
				}
			}
			m.mu.Unlock()
		}
	}
}

// BeginQuiet closes work admission and waits through cleanup of every
// previously submitted work job. No further work jobs may follow the barrier.
func (m *ExactMeter) BeginQuiet(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.draining || m.phase != ExactWork {
		return errors.New("exact quiet barrier already requested or closed")
	}
	m.draining = true
	for {
		if err := context.Cause(m.ctx); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			m.fail(err)
			return err
		}
		if m.pending == 0 {
			m.phase = ExactQuiet
			m.summary.Events++
			m.summary.QuietBarrier = m.summary.Events
			return nil
		}
		changed := m.changed
		m.mu.Unlock()
		select {
		case <-m.ctx.Done():
		case <-ctx.Done():
		case <-changed:
		}
		m.mu.Lock()
	}
}

// Run admits the original requests as one reservation, then lowers only the
// consumed hints and weight into a fresh scoped launch. CPU limits keep using
// the descendant-inclusive kernel counters after the command exits.
func (m *ExactMeter) Run(ctx context.Context, j verifyexec.Job) (verifyexec.Outcome, error) {
	var out verifyexec.Outcome
	if j.Name == "" || len(j.Argv) == 0 || j.Argv[0] == "" || len(j.InheritedFiles) != 0 ||
		(j.Class != "" && j.Class != "cold") {
		return out, fmt.Errorf("invalid command, class or inherited descriptors for exact job %q", j.Name)
	}
	if j.CompilerWeight < 0 || j.CompilerWeight > m.spec.MaxWeight ||
		j.MemoryMiB <= 0 || uint64(j.MemoryMiB) > m.spec.MemoryHintLimitBytes>>20 {
		return out, fmt.Errorf("exact job %q weight or memory hint is infeasible", j.Name)
	}
	limit, err := exactLimitUsec(j.CPUBudgetSeconds)
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	unlink := context.AfterFunc(m.ctx, func() { cancel(context.Cause(m.ctx)) })
	defer unlink()
	queued := time.Now()
	m.mu.Lock()
	lane := m.lanes[j.ExactLane]
	switch {
	case m.closed:
		err = errors.New("exact meter already closed")
	case lane == nil:
		err = fmt.Errorf("exact job %q uses an unknown lane %q", j.Name, j.ExactLane)
	case m.phase != lane.phase || (m.phase == ExactWork && m.draining):
		err = fmt.Errorf("exact job %q cannot enter lane %q in the current phase", j.Name, j.ExactLane)
	default:
		m.pending++
	}
	if err != nil {
		m.mu.Unlock()
		return out, err
	}
	defer func() {
		m.mu.Lock()
		m.pending--
		m.signal()
		m.mu.Unlock()
	}()
	receipt := &verifyexec.ExactMeterReceipt{
		Job: j.Name, RunKey: j.RunKey, Lane: j.ExactLane, Phase: string(lane.phase),
		Weight: j.CompilerWeight, MemoryHintBytes: uint64(j.MemoryMiB) << 20, JobCPUCapUsec: limit,
	}
	err = m.reserve(ctx, lane, receipt)
	m.mu.Unlock()
	if err != nil {
		return out, err
	}
	j.CompilerWeight, j.MemoryMiB, j.CPUBudgetSeconds = 0, 0, 0
	out, runErr := m.backend.run(ctx, j, limit)
	m.mu.Lock()
	defer m.mu.Unlock()
	lane.busy = false
	m.active--
	m.weight -= receipt.Weight
	m.hints -= receipt.MemoryHintBytes
	m.summary.Events++
	receipt.Released = m.summary.Events
	out.ExactMeter = receipt
	if !out.StartedAt.IsZero() {
		out.QueueWait = out.StartedAt.Sub(queued)
	}
	if runErr != nil {
		m.fail(runErr)
	}
	if e := out.Exact; e != nil {
		if e.CPUUsec > math.MaxUint64-m.cpuSum {
			m.fail(errors.New("exact CPU sum overflow"))
		} else {
			m.cpuSum += e.CPUUsec
		}
	}
	if runErr == nil {
		if err := verifyExactJob(out, lane.cpu, limit); err != nil {
			m.fail(err)
		}
	}
	if m.failed == nil {
		if err := m.checkTotalCPU(); err != nil {
			m.fail(err)
		}
	}
	return out, errors.Join(runErr, m.failed)
}

func (m *ExactMeter) reserve(ctx context.Context, lane *exactMeterLane,
	receipt *verifyexec.ExactMeterReceipt,
) error {
	for {
		if err := context.Cause(m.ctx); err != nil {
			return err
		}
		if err := context.Cause(ctx); err != nil {
			m.fail(err)
			return err
		}
		if !lane.busy && m.active < m.spec.MaxJobs &&
			receipt.Weight <= m.spec.MaxWeight-m.weight &&
			receipt.MemoryHintBytes <= m.spec.MemoryHintLimitBytes-m.hints {
			available, pressure, err := m.memoryOK()
			if err != nil {
				m.fail(err)
				return err
			}
			needed := m.spec.MemoryReserveBytes + m.hints + receipt.MemoryHintBytes
			if available >= needed {
				lane.busy = true
				m.active++
				m.weight += receipt.Weight
				m.hints += receipt.MemoryHintBytes
				m.summary.PeakJobs = max(m.summary.PeakJobs, m.active)
				m.summary.PeakWeight = max(m.summary.PeakWeight, m.weight)
				m.summary.PeakHintBytes = max(m.summary.PeakHintBytes, m.hints)
				m.summary.Jobs++
				m.summary.Events++
				receipt.Admitted = m.summary.Events
				receipt.MemAvailableBytes, receipt.PressureAvg10 = available, pressure
				return nil
			}
			if m.active == 0 {
				err := fmt.Errorf("exact job %q needs %d available bytes, host has %d",
					receipt.Job, needed, available)
				m.fail(err)
				return err
			}
		}
		changed := m.changed
		m.mu.Unlock()
		select {
		case <-m.ctx.Done():
		case <-ctx.Done():
		case <-changed:
		}
		m.mu.Lock()
	}
}

func verifyExactJob(out verifyexec.Outcome, lane *exactLane, limit uint64) error {
	e := out.Exact
	if e == nil || e.Cgroup == "" || !e.Removed || e.EffectiveCPUs != lane.mask ||
		e.ReservedCPUs != lane.reserved || !out.SwapAccounted ||
		e.SwapMaxBytes != 0 || e.SwapPeakBytes != 0 || out.SwapInPages != 0 || out.SwapOutPages != 0 {
		return errors.New("exact job returned no valid scope, CPU mask, cleanup or zero-swap proof")
	}
	for _, key := range []string{"high", "max", "fail"} {
		if count, ok := e.SwapEvents[key]; !ok || count != 0 {
			return fmt.Errorf("exact job returned missing or nonzero swap event %s", key)
		}
	}
	if out.CPUBudgetExceeded || limit != 0 && e.CPUUsec > limit {
		return fmt.Errorf("%w: job used %d µs, limit %d µs", ErrExactCPUBudget, e.CPUUsec, limit)
	}
	return nil
}

func (m *ExactMeter) checkTotalCPU() error {
	limit := m.summary.TotalCPUCapUsec
	if limit == 0 {
		return nil
	}
	used, err := m.backend.cpuUsec()
	if err == nil && used > limit {
		err = fmt.Errorf("%w: total %d µs, limit %d µs", ErrExactCPUBudget, used, limit)
	}
	return err
}

// Close finalizes the meter only when no submitted job remains. It reconciles
// the payload ancestor's inclusive CPU counter with every completed job.
func (m *ExactMeter) Close() (ExactMeterSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.pending != 0 {
		return ExactMeterSummary{}, errors.New("exact meter closed or still has pending jobs")
	}
	m.closed = true
	err := errors.Join(m.failed, context.Cause(m.ctx))
	if m.summary.QuietBarrier == 0 {
		err = errors.Join(err, errors.New("exact quiet phase was never entered"))
	}
	m.stop(nil)
	used, cpuErr := m.backend.cpuUsec()
	m.summary.TotalCPUUsec = used
	if cpuErr == nil && err == nil && !exactCPUReconciles(used, m.cpuSum, m.summary.Jobs) {
		cpuErr = fmt.Errorf("exact payload used %d µs, jobs accounted %d µs", used, m.cpuSum)
	}
	if cap := m.summary.TotalCPUCapUsec; cap != 0 && used > cap {
		cpuErr = errors.Join(cpuErr,
			fmt.Errorf("%w: total %d µs, limit %d µs", ErrExactCPUBudget, used, cap))
	}
	m.mu.Unlock()
	<-m.watchDone
	m.mu.Lock()
	closeErr := m.backend.Close()
	m.summary.ScopeRemoved = closeErr == nil
	return m.summary, errors.Join(err, cpuErr, closeErr)
}

func exactCPUReconciles(parent, sum, jobs uint64) bool {
	return parent == sum || parent > sum && parent-sum < jobs
}
