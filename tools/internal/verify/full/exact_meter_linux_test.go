//go:build linux

package full

import (
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestExactColdMeterRosterReconcilesKnownJobs(t *testing.T) {
	const pkg = "tetra_language/compiler/tests/example"
	final := ExactFinalControlIDs()
	required := append([]string{"setup", "go list", "build " + pkg, "list " + pkg,
		"shard " + pkg + ":0"}, final...)
	row := func(name, phase string, code int) verifyexec.Outcome {
		return verifyexec.Outcome{ExitCode: code,
			ExactMeter: &verifyexec.ExactMeterReceipt{Job: name, Phase: phase}}
	}
	passed := func() []verifyexec.Outcome {
		out := []verifyexec.Outcome{row("vet all", "work", 1), row("vet "+pkg, "work", 0)}
		for _, name := range required {
			phase := "work"
			if strings.HasPrefix(name, "exact.final.") {
				phase = "quiet"
			}
			out = append(out, row(name, phase, 0))
		}
		return out
	}
	if err := reconcileExactJobs(required, passed()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func([]verifyexec.Outcome) []verifyexec.Outcome
	}{
		{"unplanned workload", func(rows []verifyexec.Outcome) []verifyexec.Outcome {
			return append(rows, row("undeclared go build", "work", 0))
		}},
		{"no fallback vet after failed shared vet", func(rows []verifyexec.Outcome) []verifyexec.Outcome {
			return append(rows[:1], rows[2:]...)
		}},
		{"missing final control", func(rows []verifyexec.Outcome) []verifyexec.Outcome {
			return rows[:len(rows)-1]
		}},
		{"duplicate control", func(rows []verifyexec.Outcome) []verifyexec.Outcome {
			return append(rows, rows[len(rows)-1])
		}},
		{"final control in work phase", func(rows []verifyexec.Outcome) []verifyexec.Outcome {
			rows[len(rows)-1].ExactMeter.Phase = "work"
			return rows
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := reconcileExactJobs(required, tc.edit(passed())); err == nil {
				t.Fatal("meter accepted missing, duplicate or misplaced work")
			}
		})
	}
}
