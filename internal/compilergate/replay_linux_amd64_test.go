//go:build tetra_compiler_gate && tetra_compiler_gate_control

package compilergate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCompilerGateReplayKernelSender(t *testing.T) {
	if os.Getenv("TETRA_GATE_REPLAY_CHILD_CONTROL") == "1" {
		lease, err := EnterReplay("compiler.build")
		if err != nil {
			t.Fatal(err)
		}
		lease.Finish(&err)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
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
	h := sha256.New()
	_, err = io.Copy(h, f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	for _, test := range []string{"real-sender", "wrong-executable", "wrong-cgroup", "creator-frame"} {
		t.Run(test, func(t *testing.T) {
			var childPID int
			b, err := New(Config{
				Limit:     1,
				Authorize: authorizeControl,
				AuthorizeReplay: func(peer ReplayPeer, expected ReplayRequest) (string, error) {
					if peer.PID == os.Getpid() || !replayPIDFDMatches(peer.PIDFD, peer.PID) ||
						expected.ID != test || expected.Job != "control" {
						return "", errors.New("socketpair creator or unknown job")
					}
					return "replay-control", nil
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
			cmd := exec.CommandContext(t.Context(), os.Args[0],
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
			if test == "real-sender" {
				if err != nil || closeErr != nil || !ledger.Reconciled {
					t.Fatalf("worker: %v %s; close: %v", err, raw, closeErr)
				}
			} else if err == nil || closeErr == nil || ledger.HighWater != 0 ||
				ledger.Reconciled {
				t.Fatalf("foreign replay admitted: %v %v %+v", err, closeErr, ledger)
			}
		})
	}
}
