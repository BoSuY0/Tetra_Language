//go:build tetra_compiler_gate && tetra_compiler_gate_control

package compilergate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestCompilerGateReplayKernelSender(t *testing.T) {
	if os.Getenv("TETRA_GATE_REPLAY_CHILD_CONTROL") == "1" {
		lease, err := EnterReplay("compiler.build")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println("replay-control-granted")
		lease.Finish(&err)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	cgroup, digest := replayControlScope(t)
	for _, test := range []string{
		"real-sender", "wrong-executable", "wrong-cgroup", "creator-frame",
		"retired-leaf", "concurrent-teardown", "lost-lifetime", "wrong-binding",
		"missing-commit", "rollback-after-commit",
	} {
		t.Run(test, func(t *testing.T) {
			var childPID int
			var retained *os.File
			var b *Broker
			var err error
			var callbackProblem error
			var validated bool
			var leaf sync.Mutex
			job, cancelJob := context.WithCancel(t.Context())
			defer cancelJob()
			retired := test == "retired-leaf"
			retiring, retiredDone := make(chan struct{}), make(chan struct{})
			b, err = New(Config{
				Limit:     1,
				Authorize: authorizeControl,
				AuthorizeReplay: func(peer ReplayPeer, expected ReplayRequest, commit ReplayCommit) error {
					fd := peer.PIDFD.Fd()
					if peer.PID == os.Getpid() || !replayPIDFDMatches(int(fd), peer.PID) ||
						expected.ID != test || expected.Job != "control" {
						return errors.New("socketpair creator or unknown job")
					}
					leaf.Lock()
					defer leaf.Unlock()
					validated = true
					b.mu.Lock()
					pendingOnly := len(b.slots) == 1 && b.ledger.HighWater == 0 &&
						len(b.live) == 0 && len(b.ledger.Events) == 0
					b.mu.Unlock()
					if !pendingOnly {
						callbackProblem = errors.New("reservation already counted as a start")
						return callbackProblem
					}
					if retired {
						return errors.New("retired leaf")
					}
					if test == "concurrent-teardown" {
						go func() {
							cancelJob()
							close(retiring)
							leaf.Lock()
							retired = true
							leaf.Unlock()
							close(retiredDone)
						}()
						<-retiring
					}
					if test == "missing-commit" {
						return nil
					}
					dup, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_DUPFD_CLOEXEC, 0)
					if errno != 0 {
						return errno
					}
					lifetime := os.NewFile(dup, "replay-control-lifetime")
					approval := ReplayApproval{expected, "replay-control", lifetime}
					if test == "wrong-binding" {
						approval.Request.Job = "wrong"
					}
					if test == "lost-lifetime" {
						_ = lifetime.Close()
					}
					if err := commit(job, approval); err != nil {
						_ = lifetime.Close()
						return err
					}
					retained = lifetime
					b.mu.Lock()
					committed := len(b.live) == 1 && len(b.ledger.Events) == 1 &&
						b.live[b.ledger.Events[0].Lease].replayLifetime == lifetime
					b.mu.Unlock()
					if !committed {
						callbackProblem = errors.New("lease not committed before releasing leaf lock")
						return callbackProblem
					}
					if test == "rollback-after-commit" {
						return errors.New("controller refused before grant")
					}
					return nil
				},
				Reconcile: func(ledger Ledger) error {
					if ledger.HighWater != 1 || ledger.Active != 0 || len(ledger.Events) != 2 {
						return errors.New("missing replay begin and end")
					}
					for _, e := range ledger.Events {
						if e.PID != childPID || e.Replay != test || e.Hook != "compiler.build" {
							return errors.New("replay receipt did not identify the child")
						}
					}
					return nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _, _ = b.Close() })
			request := ReplayRequest{
				ID: test, Job: "control", Cgroup: cgroup, Hook: "compiler.build",
				Policy: ReplayPolicy, ImageSHA256: digest, LauncherSHA256: digest,
				ExecutableSHA256: digest, TraceSHA256: digest,
			}
			switch test {
			case "wrong-cgroup":
				request.Cgroup += "/not-actual-cgroup"
			case "wrong-executable":
				request.ExecutableSHA256 = strings.Repeat("0", 64)
			}
			capability, err := b.PrepareReplay(request)
			if err != nil {
				t.Fatal(err)
			}
			descriptor := capability.Take()
			defer descriptor.Close()
			if capability.Take() != nil {
				t.Fatal("capability could be taken twice")
			}
			if extra, err := b.PrepareReplay(request); err == nil {
				_ = extra.Take().Close()
				t.Fatal("duplicate replay launch accepted")
			}
			if test == "creator-frame" {
				frame := replayMessage(replayBegin, replayHook(request.Hook))
				if _, err := descriptor.Write(frame[:]); err != nil {
					t.Fatal(err)
				}
				var response [5]byte
				if n, _ := descriptor.Read(response[:]); n != 0 {
					t.Fatal("socketpair creator got an admission response")
				}
				_ = descriptor.Close()
				ledger, err := b.Close()
				if err == nil || ledger.HighWater != 0 || ledger.Reconciled {
					t.Fatalf("creator sent a credited begin: %v %+v", err, ledger)
				}
				return
			}
			placeholder, err := os.Open("/dev/null")
			if err != nil {
				t.Fatal(err)
			}
			defer placeholder.Close()
			childCtx, cancelChild := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancelChild()
			cmd := exec.CommandContext(childCtx, os.Args[0],
				"-test.run=^TestCompilerGateReplayKernelSender$")
			cmd.Env = []string{"TETRA_GATE_REPLAY_CHILD_CONTROL=1"}
			cmd.ExtraFiles = []*os.File{placeholder, descriptor}
			raw, err := cmd.CombinedOutput()
			_ = descriptor.Close()
			if cmd.Process == nil {
				t.Fatalf("replay child never exec'd: %v", err)
			}
			childPID = cmd.Process.Pid
			ledger, closeErr := b.Close()
			if callbackProblem != nil {
				t.Fatal(callbackProblem)
			}
			if test == "concurrent-teardown" {
				select {
				case <-retiredDone:
				case <-childCtx.Done():
					t.Fatal("concurrent leaf teardown never completed")
				}
			}
			if want := test != "wrong-cgroup" && test != "wrong-executable"; validated != want {
				t.Fatalf("controller validation reached = %t, want %t", validated, want)
			}
			granted := strings.Contains(string(raw), "replay-control-granted")
			if ledger.Active != 0 || len(b.slots) != 0 ||
				retained != nil && retained.Fd() != ^uintptr(0) {
				t.Fatalf("replay did not release its slot or lifetime: %+v", ledger)
			}
			if test == "real-sender" {
				if err != nil || closeErr != nil || !ledger.Reconciled || !granted || retained == nil {
					t.Fatalf("worker: %v %s; close: %v", err, raw, closeErr)
				}
			} else {
				if err == nil || closeErr == nil || granted || ledger.Reconciled {
					t.Fatalf("refused replay admitted: %v %v %+v\n%s", err, closeErr, ledger, raw)
				}
				if test == "rollback-after-commit" {
					if ledger.HighWater != 1 || len(ledger.Events) != 2 ||
						ledger.Events[0].Kind != "begin" || ledger.Events[1].Kind != "abort" ||
						ledger.Events[1].Reason != "replay-refused-before-grant" || retained == nil {
						t.Fatalf("missing rollback receipt: %+v", ledger)
					}
				} else if ledger.HighWater != 0 || len(ledger.Events) != 0 || retained != nil {
					t.Fatalf("refused replay consumed an actual lease: %+v", ledger)
				}
			}
		})
	}
}

func TestCompilerGateReplayFifthCanceled(t *testing.T) {
	cgroup, digest := replayControlScope(t)
	called := false
	b, err := New(Config{
		Limit:     MaxActive,
		Authorize: authorizeControl,
		AuthorizeReplay: func(ReplayPeer, ReplayRequest, ReplayCommit) error {
			called = true
			return errors.New("fifth replay reached validation")
		},
		Reconcile: reconcileControl,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = b.Close() })
	var leases []*Lease
	for i := 0; i < MaxActive; i++ {
		lease, err := acquire(t.Context(), b.Binding(), "in-process")
		if err != nil {
			t.Fatal(err)
		}
		leases = append(leases, lease)
	}
	request := ReplayRequest{
		ID: "fifth", Job: "control", Cgroup: cgroup, Hook: "compiler.build",
		Policy: ReplayPolicy, ImageSHA256: digest, LauncherSHA256: digest,
		ExecutableSHA256: digest, TraceSHA256: digest,
	}
	capability, err := b.PrepareReplay(request)
	if err != nil {
		t.Fatal(err)
	}
	descriptor := capability.Take()
	t.Cleanup(func() { _ = descriptor.Close() })
	begin := replayMessage(replayBegin, replayHook(request.Hook))
	if n, err := descriptor.Write(begin[:]); err != nil || n != len(begin) {
		t.Fatalf("replay begin write = %d, %v", n, err)
	}
	if err := descriptor.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.stopped:
	case <-time.After(wireTimeout):
		t.Fatal("canceled replay did not refuse while four transactions held capacity")
	}
	for _, lease := range leases {
		lease.Finish(&err)
	}
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := b.Close()
	if err == nil || called || ledger.Reconciled || len(b.slots) != 0 ||
		ledger.Active != 0 || ledger.HighWater != MaxActive || len(ledger.Events) != 2*MaxActive ||
		ledger.Fault != "replay worker disconnected or sent a terminal before grant" {
		t.Fatalf("fifth replay validated or changed occupancy: %v, %t, %+v", err, called, ledger)
	}
}

func replayControlScope(t *testing.T) (cgroup, digest string) {
	t.Helper()
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		t.Fatal(err)
	}
	cgroup, ok := strings.CutPrefix(strings.TrimSuffix(string(raw), "\n"), "0::")
	if !ok || cgroup == "/" {
		t.Fatalf("focused replay control needs an owned unified cgroup")
	}
	f, err := os.Open("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return cgroup, hex.EncodeToString(h.Sum(nil))
}
