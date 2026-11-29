//go:build linux

package admission

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

const ExactBootstrapSchema = "tetra.verify.exact-bootstrap.v1"

var errExactBootstrapUsed = errors.New("exact bootstrap lease already consumed")

// ExactBootstrapLease transfers owned control descriptors on the first attempt.
// The caller obtains Expected independently from the frozen outer run inputs.
// These descriptors must be inherited by the verifier only, never a workload.
type ExactBootstrapLease struct {
	Control, Scope, Payload, Leaf, KeeperSource, Proof, Verifier *os.File
	Expected                                                     ExactBootstrapExpected
}

// ExactBootstrapExpected binds the lease to the authoritative cold run. Times
// are CLOCK_MONOTONIC nanoseconds, not Unix timestamps.
type ExactBootstrapExpected struct {
	RunKey, Job, Lane, RunBindingSHA256, KeeperSourceSHA256, CommandSHA256 string
	ColdStartNS, DeadlineNS                                                int64
	Weight, MemoryMiB                                                      int
	JobCPUCapUsec                                                          uint64
}

// ExactBootstrapProof is the immutable keeper observation. Zero-valued baselines
// and success status are mandatory fields, not inferred from missing data.
type ExactBootstrapProof struct {
	Schema             string   `json:"schema"`
	RunKey             string   `json:"run_key"`
	Job                string   `json:"job"`
	Lane               string   `json:"lane"`
	RunBindingSHA256   string   `json:"run_binding_sha256"`
	KeeperSourceSHA256 string   `json:"keeper_source_sha256"`
	CommandSHA256      string   `json:"command_sha256"`
	SpecSHA256         string   `json:"spec_sha256"`
	VerifierSHA256     string   `json:"verifier_sha256"`
	ScopeInode         uint64   `json:"scope_inode"`
	PayloadInode       uint64   `json:"payload_inode"`
	LeafInode          uint64   `json:"leaf_inode"`
	ColdStartNS        int64    `json:"cold_start_ns"`
	DeadlineNS         int64    `json:"deadline_ns"`
	AdmittedNS         int64    `json:"admitted_ns"`
	DrainedNS          int64    `json:"drained_ns"`
	Weight             *int     `json:"reservation_weight"`
	MemoryMiB          int      `json:"memory_mib"`
	JobCPUCapUsec      *uint64  `json:"job_cpu_cap_usec"`
	MemAvailableBytes  uint64   `json:"mem_available_at_admission_bytes"`
	PressureAvg10      *float64 `json:"memory_psi_some_avg10_at_admission"`
	FreshControls      bool     `json:"fresh_controls_verified"`
	PayloadStartUsec   *uint64  `json:"payload_start_cpu_usec"`
	ExitCode           *int     `json:"exit_code"`
}

// ExactMeterSpecSHA256 binds the field order and encoding used in bootstrap proof.
func ExactMeterSpecSHA256(spec ExactMeterSpec) (string, error) {
	data, err := json.Marshal(spec)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// AdoptExactMeter consumes a live keeper lease on its original cold clock. The
// returned bootstrap outcome is the first job the caller must reconcile.
func AdoptExactMeter(ctx context.Context, spec ExactMeterSpec, lease ExactBootstrapLease) (
	outMeter *ExactMeter, out verifyexec.Outcome, err error,
) {
	if err := claimExactBootstrap(lease.Control); err != nil {
		if !errors.Is(err, errExactBootstrapUsed) {
			for _, fd := range lease.files() {
				if fd != nil {
					_ = fd.Close()
				}
			}
		}
		return nil, out, err
	}
	for _, fd := range lease.files() {
		if fd != nil {
			defer fd.Close()
		}
	}
	conn, peer, err := authenticateExactBootstrap(lease)
	if err != nil {
		return nil, out, err
	}
	_ = lease.Control.Close()
	var cleanup func() error
	defer func() {
		if outMeter == nil {
			if cleanup != nil {
				err = errors.Join(err, cleanup())
			} else {
				conn.Close()
			}
		}
	}()
	scope, err := exactOwnedBootstrapScope(lease.Scope)
	if err != nil {
		return nil, out, err
	}
	identity, err := lease.Scope.Stat()
	if err != nil {
		return nil, out, err
	}
	meter, lanes, err := prepareExactMeter(hostCPU, spec)
	if err != nil {
		return nil, out, err
	}
	raw, err := readExactSealed(lease.Proof, 16<<10)
	if err != nil {
		return nil, out, err
	}
	var proof ExactBootstrapProof
	if err := strictjson.Decode(raw, &proof, strictjson.UnlimitedLimits()); err != nil {
		return nil, out, fmt.Errorf("invalid sealed exact bootstrap proof: %w", err)
	}
	proofDigest := sha256.Sum256(raw)
	wall := time.Now()
	now, err := exactMonotonicNS()
	if err != nil {
		return nil, out, err
	}
	receipt, err := validateExactBootstrap(meter, lease.Expected, proof, now)
	if err != nil {
		return nil, out, err
	}
	if err := checkExactBootstrapInode(lease.Scope, proof.ScopeInode); err != nil {
		return nil, out, err
	}
	cleanup = func() error { return releaseExactBootstrap(conn, scope, identity) }
	bootCtx, cancel := context.WithDeadline(ctx,
		wall.Add(time.Duration(proof.DeadlineNS-now)))
	defer func() {
		if outMeter == nil {
			cancel()
		}
	}()
	if err := verifyExactBinary(lease.Verifier, "/proc/self/exe", proof.VerifierSHA256); err != nil {
		return nil, out, err
	}
	payload, leaf, err := exactBootstrapHierarchy(lease, scope)
	if err != nil {
		return nil, out, err
	}
	for _, match := range []struct {
		file  *os.File
		inode uint64
	}{
		{lease.Payload, proof.PayloadInode},
		{lease.Leaf, proof.LeafInode},
	} {
		if err := checkExactBootstrapInode(match.file, match.inode); err != nil {
			return nil, out, err
		}
	}
	if err := exactDelegatedLanes(exactFDPath(lease.Payload), lanes); err != nil {
		return nil, out, err
	}
	lane := lanes[receipt.Lane]
	evidence, metrics, err := exactEvidence(exactFDPath(lease.Leaf), lane, false)
	if err != nil {
		return nil, out, err
	}
	used, err := exactCPUUsec(exactFDPath(lease.Payload))
	if err != nil {
		return nil, out, err
	}
	if used == 0 || used != uint64(metrics.CPUUsec) {
		return nil, out, errors.New("bootstrap is not the sole charge in the payload")
	}
	limit := meter.summary.TotalCPUCapUsec
	if limit != 0 && used > limit || receipt.JobCPUCapUsec != 0 && used > receipt.JobCPUCapUsec {
		return nil, out, fmt.Errorf("%w: bootstrap used %d µs", ErrExactCPUBudget, used)
	}
	if err := ackExactBootstrap(bootCtx, conn, peer, proofDigest); err != nil {
		return nil, out, err
	}
	if err := bootCtx.Err(); err != nil {
		return nil, out, err
	}
	if live, err := exactCgroupDescriptor(lease.Leaf); err != nil || live != leaf {
		return nil, out, errors.Join(ErrScopeUncertain, err)
	}
	if err := os.Remove(leaf); err != nil {
		return nil, out, errors.Join(ErrScopeUncertain, err)
	}
	evidence.Cgroup, evidence.CPUUsec, evidence.Removed = leaf[len(exactCgroupRoot):], used, true
	receipt.Bootstrap.ProofSHA256 = hex.EncodeToString(proofDigest[:])
	out = verifyexec.Outcome{
		StartedAt:       wall.Add(time.Duration(proof.AdmittedNS - now)),
		EndedAt:         wall.Add(time.Duration(proof.DrainedNS - now)),
		MemoryPeakBytes: metrics.MemoryPeakBytes,
		CPUSeconds:      float64(used) / 1e6,
		SwapAccounted:   true,
		Exact:           evidence,
		ExactMeter:      receipt,
	}
	backend := &Exact{lanes: lanes, root: scope, jobs: payload, unit: filepath.Base(scope)}
	backend.custody = func() error {
		cancel()
		return cleanup()
	}
	meter.seedBootstrap(payload, used, receipt)
	meter.start(bootCtx, backend, exactHostMemory)
	go func() {
		var b [1]byte
		_, err := conn.Read(b[:])
		meter.mu.Lock()
		defer meter.mu.Unlock()
		if !meter.closed {
			meter.fail(fmt.Errorf("live exact bootstrap keeper lost: %v", err))
		}
	}()
	return meter, out, nil
}

func validateExactBootstrap(m *ExactMeter, expect ExactBootstrapExpected,
	proof ExactBootstrapProof, now int64,
) (*verifyexec.ExactMeterReceipt, error) {
	specHash, err := ExactMeterSpecSHA256(m.spec)
	if err != nil {
		return nil, err
	}
	if proof.Schema != ExactBootstrapSchema || proof.SpecSHA256 != specHash ||
		proof.RunKey != expect.RunKey || proof.Job != expect.Job || proof.Lane != expect.Lane ||
		proof.RunBindingSHA256 != expect.RunBindingSHA256 ||
		proof.CommandSHA256 != expect.CommandSHA256 ||
		proof.KeeperSourceSHA256 != expect.KeeperSourceSHA256 ||
		expect.RunKey == "" || expect.Job == "" ||
		!exactHexDigest(expect.RunBindingSHA256) || !exactHexDigest(expect.CommandSHA256) ||
		!exactHexDigest(expect.KeeperSourceSHA256) || !exactHexDigest(proof.VerifierSHA256) {
		return nil, errors.New("exact bootstrap bindings do not match the frozen run")
	}
	if expect.ColdStartNS <= 0 || expect.DeadlineNS <= expect.ColdStartNS ||
		expect.DeadlineNS-expect.ColdStartNS > int64(300*time.Second) ||
		proof.ColdStartNS != expect.ColdStartNS || proof.DeadlineNS != expect.DeadlineNS ||
		proof.AdmittedNS < expect.ColdStartNS || proof.DrainedNS <= proof.AdmittedNS ||
		proof.DrainedNS > now || now >= expect.DeadlineNS {
		return nil, errors.New("exact bootstrap is outside the unchanged cold clock")
	}
	lane := m.lanes[expect.Lane]
	if lane == nil || lane.phase != ExactWork || proof.Weight == nil ||
		*proof.Weight != expect.Weight || *proof.Weight < 0 || *proof.Weight > m.spec.MaxWeight ||
		proof.MemoryMiB != expect.MemoryMiB || proof.MemoryMiB <= 0 ||
		uint64(proof.MemoryMiB) > m.spec.MemoryHintLimitBytes>>20 ||
		proof.JobCPUCapUsec == nil || *proof.JobCPUCapUsec != expect.JobCPUCapUsec ||
		*proof.JobCPUCapUsec >= 1<<63 {
		return nil, errors.New("exact bootstrap reservation is invalid")
	}
	hint := uint64(proof.MemoryMiB) << 20
	if !proof.FreshControls || proof.PayloadStartUsec == nil || *proof.PayloadStartUsec != 0 ||
		proof.ExitCode == nil || *proof.ExitCode != 0 ||
		proof.MemAvailableBytes < m.spec.MemoryReserveBytes+hint ||
		proof.PressureAvg10 == nil || math.IsNaN(*proof.PressureAvg10) ||
		*proof.PressureAvg10 < 0 || *proof.PressureAvg10 > m.spec.MaxMemoryPSIAvg10 {
		return nil, errors.New("exact bootstrap fresh controls, exit or admission evidence failed")
	}
	return &verifyexec.ExactMeterReceipt{
		Job: proof.Job, RunKey: proof.RunKey, Lane: proof.Lane, Phase: string(ExactWork),
		Admitted: 1, Released: 2, Weight: *proof.Weight, MemoryHintBytes: hint,
		JobCPUCapUsec: *proof.JobCPUCapUsec, MemAvailableBytes: proof.MemAvailableBytes,
		PressureAvg10: *proof.PressureAvg10,
		Bootstrap: &verifyexec.ExactBootstrapEvidence{
			RunBindingSHA256: proof.RunBindingSHA256, KeeperSourceSHA256: proof.KeeperSourceSHA256,
			CommandSHA256: proof.CommandSHA256, VerifierSHA256: proof.VerifierSHA256,
			ColdStartNS: proof.ColdStartNS, DeadlineNS: proof.DeadlineNS,
			AdmittedNS: proof.AdmittedNS, DrainedNS: proof.DrainedNS,
		},
	}, nil
}

func (m *ExactMeter) seedBootstrap(payload string, cpu uint64, boot *verifyexec.ExactMeterReceipt) {
	m.summary.PayloadCgroup = payload[len(exactCgroupRoot):]
	m.summary.Jobs, m.summary.Events, m.summary.PeakJobs = 1, 2, 1
	m.summary.PeakWeight, m.summary.PeakHintBytes = boot.Weight, boot.MemoryHintBytes
	binding := *boot.Bootstrap
	m.summary.Bootstrap = &binding
	m.cpuSum = cpu
}

func (lease ExactBootstrapLease) files() []*os.File {
	return []*os.File{lease.Control, lease.Scope, lease.Payload, lease.Leaf,
		lease.KeeperSource, lease.Proof, lease.Verifier}
}

func ackExactBootstrap(ctx context.Context, conn net.Conn, peer int,
	digest [sha256.Size]byte,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline := time.Now().Add(3 * time.Second)
	if bound, ok := ctx.Deadline(); ok && bound.Before(deadline) {
		deadline = bound
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	unwatch := context.AfterFunc(ctx, func() { conn.Close() })
	defer unwatch()
	packet := append([]byte{'A'}, digest[:]...)
	if n, err := conn.Write(packet); err != nil || n != len(packet) {
		return fmt.Errorf("exact bootstrap takeover request failed: %v", err)
	}
	var reply [2 + sha256.Size]byte
	if n, err := conn.Read(reply[:]); err != nil || n != len(packet) || reply[0] != 'K' ||
		!bytes.Equal(reply[1:n], digest[:]) || os.Getppid() != peer || ctx.Err() != nil {
		return fmt.Errorf("exact bootstrap keeper did not acknowledge custody: %v", err)
	}
	return conn.SetDeadline(time.Time{})
}
