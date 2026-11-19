// Package exec defines the execution boundary used by verify.
package exec

import (
	"context"
	"io"
	"os"
	"time"
)

// Job is one process admitted by an Executor.
type Job struct {
	RunKey, Name     string
	Class            string // "interactive", "merge" or "cold"
	Argv             []string
	Dir              string
	Env              []string
	CompilerWeight   int     // compiler slots held at once, 0..4
	MemoryMiB        int     // 0 means unknown: treated as the largest class
	CPUBudgetSeconds float64 // 0 means no CPU budget; includes descendants
	Stdout, Stderr   io.Writer
	// NoSwap keeps the job's memory out of swap, for a job that measures
	// resident memory. An executor without resource scopes ignores it.
	NoSwap bool
	// InheritedFiles start at descriptor 5+CompilerWeight in the admitted command.
	// The caller keeps them open until Run returns. Legacy admission refuses them.
	InheritedFiles []*os.File
	// ExactLane requires a kernel-scoped executor and names its fixed CPU mask.
	ExactLane string
}

// Outcome records the resources and result of an admitted process.
type Outcome struct {
	ExitCode          int
	StartedAt         time.Time
	EndedAt           time.Time
	QueueWait         time.Duration
	MemoryPeakBytes   int64
	CPUSeconds        float64
	CPUBudgetExceeded bool
	SwapAccounted     bool
	SwapInPages       uint64
	SwapOutPages      uint64
	// Bound lists what a wrapping executor bound to this job alone, after the
	// common environment digest: added variables and the digests of their targets.
	Bound []string
	// Exact records CPU and swap controls for a completed job in an exact lane.
	Exact *ExactScope
	// ExactMeter records the reservation and lifecycle of a metered job.
	ExactMeter *ExactMeterReceipt
}

// ExactScope is cgroup evidence, not a compiler-budget or whole-host isolation receipt.
type ExactScope struct {
	Cgroup        string            `json:"cgroup"`
	EffectiveCPUs string            `json:"effective_cpus"`
	ReservedCPUs  string            `json:"reserved_cpus"`
	SwapMaxBytes  uint64            `json:"swap_max_bytes"`
	SwapPeakBytes uint64            `json:"swap_peak_bytes"`
	SwapEvents    map[string]uint64 `json:"swap_events"`
	CPUUsec       uint64            `json:"cpu_usec"`
	Removed       bool              `json:"removed"`
}

// ExactMeterReceipt accounts for the shared scheduler, not compiler executions.
type ExactMeterReceipt struct {
	Job               string                  `json:"job"`
	RunKey            string                  `json:"run_key"`
	Lane              string                  `json:"lane"`
	Phase             string                  `json:"phase"`
	Admitted          uint64                  `json:"admitted"`
	Released          uint64                  `json:"released"`
	Weight            int                     `json:"reservation_weight"`
	MemoryHintBytes   uint64                  `json:"memory_hint_bytes"`
	JobCPUCapUsec     uint64                  `json:"job_cpu_cap_usec"`
	MemAvailableBytes uint64                  `json:"mem_available_at_admission_bytes"`
	PressureAvg10     float64                 `json:"memory_psi_some_avg10_at_admission"`
	Bootstrap         *ExactBootstrapEvidence `json:"bootstrap,omitempty"`
}

// ExactBootstrapEvidence binds job 1 to the original clock and live keeper.
type ExactBootstrapEvidence struct {
	RunBindingSHA256   string `json:"run_binding_sha256"`
	KeeperSourceSHA256 string `json:"keeper_source_sha256"`
	CommandSHA256      string `json:"command_sha256"`
	VerifierSHA256     string `json:"verifier_sha256"`
	ProofSHA256        string `json:"proof_sha256"`
	ColdStartNS        int64  `json:"cold_start_ns"`
	DeadlineNS         int64  `json:"deadline_ns"`
	AdmittedNS         int64  `json:"admitted_ns"`
	DrainedNS          int64  `json:"drained_ns"`
}

// Executor runs a job until it exits or its context is canceled.
type Executor interface {
	Run(ctx context.Context, j Job) (Outcome, error)
}
