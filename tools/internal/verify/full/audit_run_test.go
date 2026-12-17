package full

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/proof"
)

type auditExecutor func(context.Context, verifyexec.Job) (verifyexec.Outcome, error)

// Simulated jobs share a simulated machine, independent of concurrent host tests.
func (auditExecutor) shardMemory() (uint64, float64, error) {
	return 16 << 30, 0, nil
}

func (f auditExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	return f(ctx, job)
}

func TestAuditIncompleteDoesNotDisableRule(t *testing.T) {
	store := AuditStore{Dir: filepath.Join(t.TempDir(), "audit")}
	opts := AuditOptions{RunID: "run", AnchorID: "anchor", ImageDir: t.TempDir(),
		Budget: 20 * time.Millisecond, Store: store,
		Candidates: []AuditCandidate{{TestID: "./sample/TestExample", Rule: string(proof.ExactRepeat)}},
		Executor: auditExecutor(func(ctx context.Context, _ verifyexec.Job) (verifyexec.Outcome, error) {
			<-ctx.Done()
			return verifyexec.Outcome{}, ctx.Err()
		})}
	sample, err := RunAudit(context.Background(), opts)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) || len(sample.Tests) != 1 {
		t.Fatalf("sample=%+v err=%v", sample, err)
	}
	disabled, err := store.Disabled()
	if err != nil || len(disabled) != 0 {
		t.Fatalf("disabled=%v err=%v", disabled, err)
	}
}

func TestAuditRejectsSyntheticTerminalPass(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want bool
	}{
		{"explicit", `{"Action":"output","Test":"TestOne","Output":"--- PASS: TestOne (0.00s)\n"}` +
			"\n" + `{"Action":"pass","Test":"TestOne"}`, true},
		{"synthetic", `{"Action":"pass","Test":"TestOne"}`, false},
		{"duplicate", `{"Action":"pass","Test":"TestOne"}` + "\n" +
			`{"Action":"pass","Test":"TestOne"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := auditTerminal([]byte(tc.data), "TestOne")
			if (err == nil) != tc.want {
				t.Fatalf("err=%v want pass=%v", err, tc.want)
			}
		})
	}
}

func TestAuditMismatchMarksEarlierReceipts(t *testing.T) {
	store := AuditStore{Dir: filepath.Join(t.TempDir(), "audit")}
	if err := store.RegisterUse("earlier", []proof.Rule{proof.ExactRepeat}); err != nil {
		t.Fatal(err)
	}
	const events = "{\"Action\":\"output\",\"Test\":\"TestOne\"," +
		"\"Output\":\"--- FAIL: TestOne (0.00s)\\n\"}\n" +
		"{\"Action\":\"fail\",\"Test\":\"TestOne\"}\n"
	called := false
	executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
		called = true
		_, err := job.Stdout.Write([]byte(events))
		return verifyexec.Outcome{ExitCode: 1}, err
	})
	sample, err := RunAudit(context.Background(), AuditOptions{RunID: "current", AnchorID: "anchor",
		ImageDir: t.TempDir(), Budget: time.Second, Store: store, Executor: executor,
		Candidates: []AuditCandidate{{TestID: "./sample/TestOne", Rule: string(proof.ExactRepeat)}}})
	if err == nil || !strings.Contains(err.Error(), "audit mismatch") || !called ||
		len(sample.Tests) != 1 {
		t.Fatalf("sample=%+v called=%v err=%v", sample, called, err)
	}
	for _, run := range []string{"earlier", "current"} {
		affected, err := store.Affected(run)
		if err != nil || len(affected) != 1 || affected[0] != proof.ExactRepeat {
			t.Fatalf("run=%s affected=%v err=%v", run, affected, err)
		}
	}
	disabled, err := store.Disabled()
	if err != nil || !disabled[proof.ExactRepeat] {
		t.Fatalf("disabled=%v err=%v", disabled, err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "audit-state.json")); err != nil {
		t.Fatal(err)
	}
}

func TestAuditSkippedSubtestDisablesProof(t *testing.T) {
	store := AuditStore{Dir: filepath.Join(t.TempDir(), "audit")}
	const events = `{"Action":"skip","Test":"TestOne/child"}` + "\n" +
		`{"Action":"output","Test":"TestOne","Output":"--- PASS: TestOne (0.00s)\n"}` + "\n" +
		`{"Action":"pass","Test":"TestOne"}` + "\n"
	executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
		_, err := job.Stdout.Write([]byte(events))
		return verifyexec.Outcome{}, err
	})
	_, err := RunAudit(context.Background(), AuditOptions{RunID: "run", AnchorID: "anchor",
		ImageDir: t.TempDir(), Budget: time.Second, Store: store, Executor: executor,
		Candidates: []AuditCandidate{{TestID: "./sample/TestOne", Rule: string(proof.EqualOutput)}}})
	if err == nil || !strings.Contains(err.Error(), "audit mismatch") {
		t.Fatalf("skipped audit was accepted: %v", err)
	}
	affected, err := store.Affected("run")
	if err != nil || len(affected) != 1 || affected[0] != proof.EqualOutput {
		t.Fatalf("affected=%v err=%v", affected, err)
	}
}
