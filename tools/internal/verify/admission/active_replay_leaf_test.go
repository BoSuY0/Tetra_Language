//go:build linux

package admission

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestExactReplayProcPIDRequiresMatchingNamespace(t *testing.T) {
	pid, err := exactReplayProcPID("pos:\t0\nPid:\t222\nNSpid:\t222\t2\n")
	if err != nil || pid != 222 {
		t.Fatalf("nested PID = %d, %v", pid, err)
	}
	for _, input := range []string{
		"", "Pid:\t222\n", "Pid:\t-1\nNSpid:\t-1\n", "Pid:\t222\nNSpid:\t223\n",
		"Pid:\t222\nNSpid:\t222\nPid:\t222\n", "Pid:\t222\nNSpid:\t222\nNSpid:\t222\n",
	} {
		if _, err := exactReplayProcPID(input); err == nil {
			t.Errorf("accepted invalid pidfd info %q", input)
		}
	}
}

func TestExactReplayRegistrationIsBoundAndSingleUse(t *testing.T) {
	job := verifyexec.Job{RunKey: "run", Name: "replay", ExactLane: "lane"}
	digest := strings.Repeat("a", 64)
	binding := ExactReplayBinding{
		RunKey: job.RunKey, Job: job.Name, Lane: job.ExactLane, SourceSHA256: digest,
		TracePolicySHA256: digest, WorkerSHA256: digest,
	}
	var registered *ActiveExactLeaf
	register := func(leaf *ActiveExactLeaf) error {
		registered = leaf
		return nil
	}
	unbound := ExactReplayBinding{}
	if _, err := WithExactReplayController(context.Background(), unbound, register); err == nil {
		t.Fatal("accepted missing binding")
	}
	ctx, err := WithExactReplayController(context.Background(), binding, register)
	if err != nil {
		t.Fatal(err)
	}
	wrong := job
	wrong.ExactLane = "other"
	if _, err := registerExactReplayLeaf(ctx, wrong, "", nil); err == nil || registered != nil {
		t.Fatal("registered mismatched job binding")
	}
	leaf, err := registerExactReplayLeaf(ctx, job, "", nil)
	if err != nil || leaf == nil || leaf != registered {
		t.Fatalf("registration = %v, %v", leaf, err)
	}
	if _, err := registerExactReplayLeaf(ctx, job, "", nil); err == nil {
		t.Fatal("registered the same controller twice")
	}
}

func TestExactReplayRefusesInactiveOrUntrustedWorker(t *testing.T) {
	f, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := replayFDStat(f, unix.PID_FS_MAGIC); err == nil {
		t.Fatal("accepted an ordinary FD as a kernel worker lifetime")
	}
	digest := strings.Repeat("b", 64)
	binding := ExactReplayBinding{
		RunKey: "run", Job: "replay", Lane: "lane", SourceSHA256: digest,
		TracePolicySHA256: digest, WorkerSHA256: digest,
	}
	l := &ActiveExactLeaf{ctx: context.Background(), leaf: f, binding: binding}
	grant := func(context.Context, ExactReplayProvenance) error {
		t.Error("broker grant called without an authenticated worker")
		return nil
	}
	wrong := binding
	wrong.TracePolicySHA256 = strings.Repeat("a", 64)
	for _, worker := range []AuthenticatedReplayLifetime{
		{Binding: wrong, TraceEventSHA256: digest, PeerPIDFD: f, PostExecPIDFD: f},
		{Binding: binding, TraceEventSHA256: digest, PeerPIDFD: f},
		{Binding: binding, TraceEventSHA256: digest, PeerPIDFD: f, PostExecPIDFD: f,
			PinnedPostExecImage: f},
	} {
		if err := l.ValidateReplay(worker, grant); err == nil {
			t.Fatal("accepted untrusted worker")
		}
	}
	l.invalidate()
	if err := l.ValidateReplay(AuthenticatedReplayLifetime{}, grant); err == nil ||
		!strings.Contains(err.Error(), "not active") {
		t.Fatalf("expired leaf result = %v", err)
	}
}

func TestExactReplayGrantRefusesCancellationAndClosesLifetime(t *testing.T) {
	for _, tc := range []struct {
		name      string
		preCancel bool
	}{
		{"job CPU budget canceled before handoff", true},
		{"session canceled inside broker commit", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, stop := context.WithCancelCause(context.Background())
			defer stop(nil)
			job, kill := context.WithCancelCause(session)
			defer kill(nil)
			cause := errors.New("meter canceled replay job")
			f, err := os.Open("/dev/null")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if tc.preCancel {
				kill(cause)
			}
			called := false
			grant := func(active context.Context, proof ExactReplayProvenance) error {
				called = true
				if active != job || proof.Lifetime != f || active.Err() != nil {
					t.Fatal("commit did not receive the exact live job and its lifetime")
				}
				stop(cause)
				return context.Cause(active)
			}
			err = commitExactReplayGrant(job, ExactReplayProvenance{Lifetime: f}, grant)
			if !errors.Is(err, cause) || called == tc.preCancel {
				t.Fatalf("grant called=%t, result=%v", called, err)
			}
			if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
				t.Fatalf("failed commit retained a lifetime: %v", err)
			}
		})
	}
}

func TestExactReplayGrantKeepsBrokerLifetimeAfterCommit(t *testing.T) {
	job, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	f, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var owned *os.File
	grant := func(active context.Context, proof ExactReplayProvenance) error {
		if active != job || active.Err() != nil {
			t.Fatal("missing active job context")
		}
		owned = proof.Lifetime
		cancel(context.Canceled)
		return nil
	}
	if err := commitExactReplayGrant(job, ExactReplayProvenance{Lifetime: f}, grant); err != nil {
		t.Fatal(err)
	}
	if owned != f || job.Err() == nil {
		t.Fatal("fixture did not commit and then cancel")
	}
	if _, err := owned.Stat(); err != nil {
		t.Fatalf("admission closed the broker's accepted lifetime: %v", err)
	}
}
