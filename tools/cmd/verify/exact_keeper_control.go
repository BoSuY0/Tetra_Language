//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

const (
	keeperControlMode = "keeper-control"
	keeperControlLate = "keeper-control-late-failure"
	keeperWorkLane    = "keeper-work"
	keeperQuietLane   = "keeper-quiet"
	keeperWorkJob     = "exact.control.keeper-inert-work"
	keeperQuietJob    = "exact.control.keeper-inert-quiet"
)

var errKeeperControlLate = errors.New("keeper control deliberate late verifier failure")

func readKeeperControlPolicy(root, scratch, mode string, profile []byte) ([]byte, error) {
	if (mode != keeperControlMode && mode != keeperControlLate) ||
		!strings.HasPrefix(filepath.Base(scratch), "verify-exact-keeper-control-") {
		return nil, errors.New("invalid test-only keeper control")
	}
	if _, err := os.Lstat(filepath.Join(root, "scripts/ci/test-exact-admission.json")); !errors.Is(
		err, os.ErrNotExist,
	) {
		return nil, errors.New("keeper control cannot coexist with a production admission policy")
	}
	var state struct {
		Schema     string   `json:"schema"`
		Unresolved []string `json:"unresolved"`
	}
	if err := strictjson.DecodeExtensible(profile, &state, strictjson.DefaultLimits()); err != nil ||
		state.Schema != "tetra.verify.exact-cold.v1" || len(state.Unresolved) == 0 {
		return nil, errors.New("keeper control requires an unresolved production profile")
	}
	absolute, err := filepath.EvalSymlinks(scratch)
	if err != nil || absolute != scratch {
		return nil, errors.New("keeper control requires a real private directory")
	}
	info, err := os.Lstat(scratch)
	if err != nil {
		return nil, err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || owner.Uid != uint32(os.Geteuid()) || info.Mode().Perm() != 0o700 {
		return nil, errors.New("keeper control requires a private owned directory")
	}
	flags := unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK
	path := filepath.Join(scratch, "keeper-control-policy.json")
	fd, err := unix.Open(path, flags, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err = file.Stat()
	const maxPolicy = 32768
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxPolicy {
		return nil, errors.New("keeper control policy must be a small regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxPolicy+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil, errors.New("keeper control policy changed while reading")
	}
	return raw, nil
}

type keeperControlMeter struct {
	Schema     string                      `json:"schema"`
	Mode       string                      `json:"mode"`
	RunKey     string                      `json:"run_key"`
	Summary    admission.ExactMeterSummary `json:"summary"`
	Jobs       []verifyexec.Outcome        `json:"jobs"`
	Reconciled bool                        `json:"reconciled"`
	Failure    string                      `json:"failure,omitempty"`
}

func runExactKeeperControl(args []string) int {
	if len(args) != 15 || args[0] != keeperControlMode && args[0] != keeperControlLate {
		fmt.Fprintln(os.Stderr, "verify keeper control: invalid fixed control invocation")
		return 4
	}
	err := exactKeeperHandoff(args[1:], exactKeeperWiring{}, args[0])
	if errors.Is(err, errKeeperControlLate) {
		return 42
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify keeper control:", err)
		return 4
	}
	return 0
}

func exactKeeperControl(ctx context.Context, scratch string, spec admission.ExactMeterSpec,
	lease admission.ExactBootstrapLease, mode string,
) error {
	wantLanes := map[string]admission.ExactPhase{
		keeperWorkLane: admission.ExactWork, keeperQuietLane: admission.ExactQuiet,
		"keeper-quiet-reserve-1": admission.ExactQuiet, "keeper-quiet-reserve-2": admission.ExactQuiet,
	}
	if len(spec.Lanes) != len(wantLanes) || spec.MaxJobs != 1 || spec.MaxWeight != 1 ||
		lease.Expected.Lane != keeperWorkLane || lease.Expected.Weight != 1 {
		return errors.New("keeper control needs its fixed work and quiet plan")
	}
	for _, lane := range spec.Lanes {
		if phase, ok := wantLanes[lane.ID]; !ok || phase != lane.Phase {
			return errors.New("keeper control has an undeclared lane")
		}
		delete(wantLanes, lane.ID)
	}
	meter, boot, err := admission.AdoptExactMeter(ctx, spec, lease)
	if err != nil {
		return err
	}
	record := keeperControlMeter{Schema: "tetra.verify.keeper-control-meter.v1",
		Mode: mode, RunKey: lease.Expected.RunKey, Jobs: []verifyexec.Outcome{boot}}
	run := func(name, lane string) error {
		outcome, err := meter.Run(ctx, verifyexec.Job{
			RunKey: record.RunKey, Name: name, Class: "cold", ExactLane: lane, Dir: scratch,
			Argv: []string{"/usr/bin/true"}, Env: []string{"LANG=C", "PATH=/usr/bin:/bin"},
			MemoryMiB: 32, CPUBudgetSeconds: 2,
		})
		record.Jobs = append(record.Jobs, outcome)
		if err == nil && outcome.ExitCode != 0 {
			err = fmt.Errorf("%s exited %d", name, outcome.ExitCode)
		}
		return err
	}
	runErr := run(keeperWorkJob, keeperWorkLane)
	if runErr == nil {
		runErr = meter.BeginQuiet(ctx)
	}
	if runErr == nil {
		runErr = run(keeperQuietJob, keeperQuietLane)
	}
	summary, closeErr := meter.Close()
	record.Summary = summary
	err = errors.Join(runErr, closeErr, ctx.Err())
	if err == nil {
		err = verifyKeeperControlRoster(spec, record, lease.Expected)
	}
	record.Reconciled = err == nil
	if err != nil {
		record.Failure = err.Error()
	}
	raw, marshalErr := json.Marshal(record)
	if marshalErr != nil {
		return errors.Join(err, marshalErr)
	}
	pending := filepath.Join(scratch, "keeper-control-meter.pending")
	if writeErr := writeExactCaptureState(pending, raw); writeErr != nil {
		return errors.Join(err, writeErr)
	}
	final := filepath.Join(scratch, "keeper-control-meter.json")
	if renameErr := os.Rename(pending, final); renameErr != nil {
		return errors.Join(err, renameErr)
	}
	if err == nil && mode == keeperControlLate {
		return errKeeperControlLate
	}
	return err
}

func verifyKeeperControlRoster(spec admission.ExactMeterSpec, record keeperControlMeter,
	expected admission.ExactBootstrapExpected,
) error {
	if err := admission.VerifyExactMeter(spec, record.Summary, record.Jobs); err != nil {
		return err
	}
	if len(record.Jobs) != 3 || record.Summary.QuietBarrier != 5 ||
		record.Summary.PeakJobs != 1 || record.Summary.PeakWeight != 1 {
		return errors.New("keeper control did not run exactly its three serial jobs")
	}
	for i, want := range []struct {
		id, lane, phase    string
		admitted, released uint64
	}{
		{exactBootstrapJob, keeperWorkLane, "work", 1, 2},
		{keeperWorkJob, keeperWorkLane, "work", 3, 4},
		{keeperQuietJob, keeperQuietLane, "quiet", 6, 7},
	} {
		out := record.Jobs[i]
		r := out.ExactMeter
		if r == nil || r.RunKey != expected.RunKey || r.Job != want.id || r.Lane != want.lane ||
			r.Phase != want.phase || r.Admitted != want.admitted || r.Released != want.released ||
			out.ExitCode != 0 {
			return fmt.Errorf("keeper control job %d does not match its declared identity", i+1)
		}
		if i == 0 {
			boot := r.Bootstrap
			if boot == nil || boot.RunBindingSHA256 != expected.RunBindingSHA256 ||
				boot.ColdStartNS != expected.ColdStartNS || boot.DeadlineNS != expected.DeadlineNS {
				return errors.New("keeper control lost the original job-1 handoff")
			}
		} else if r.Bootstrap != nil || r.Weight != 0 || r.MemoryHintBytes != 32<<20 ||
			r.JobCPUCapUsec != 2_000_000 {
			return errors.New("keeper control inert reservation differs from its fixed request")
		}
	}
	return nil
}
