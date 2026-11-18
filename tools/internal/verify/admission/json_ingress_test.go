//go:build linux

package admission

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestJSONIngressHeavyLedgers(t *testing.T) {
	row := `{"schema":"tetra.heavy.event.v1","id":"not-a-pid",` +
		`"event":"enqueue","time":"2026-11-10T03:15:49Z","future":1}`
	for _, tc := range []struct {
		name, raw string
		wantError bool
	}{
		{"future field", row + "\n", false},
		{"complete final line without newline", row, true},
		{"torn final line", row[:len(row)-1], true},
		{"malformed line", row[:len(row)-1] + "\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "heavy.events.jsonl")
			if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			_, metricErr := SummarizeHeavy(path)
			_, pendingErr := pendingLegacy(path)
			if (metricErr != nil) != tc.wantError || (pendingErr != nil) != tc.wantError {
				t.Fatalf("metrics error = %v, pending error = %v", metricErr, pendingErr)
			}
		})
	}
}

func TestJSONIngressScopeMetrics(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		budget    float64
		wantError bool
	}{
		{"metric future field", `{"memory_peak_bytes":42,"cpu_usec":2000000,"future":1}`, 0, false},
		{"metric torn", `{"memory_peak_bytes":42`, 0, true},
		{"budget future field", `{"memory_peak_bytes":42,"cpu_usec":2000000,"future":1}`, 1, false},
		{"budget torn", `{"memory_peak_bytes":42`, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := isolatedState(t)
			e.cgroupBase = t.TempDir()
			name := "scope.json"
			if tc.budget > 0 {
				name = "scope.budget-exceeded.json"
			}
			path := filepath.Join(e.cfg.StateDir, "metrics", name)
			if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			done <- nil
			got, err := e.finish(context.Background(), &exec.Cmd{}, done, "scope",
				verifyexec.Outcome{}, tc.budget)
			if (err != nil) != tc.wantError || (err == nil && got.MemoryPeakBytes != 42) {
				t.Fatalf("scope outcome = %+v, error = %v", got, err)
			}
		})
	}
}

func TestJSONIngressTicketAndRequest(t *testing.T) {
	for _, kind := range []string{"ticket", "request"} {
		for _, tc := range []struct {
			name      string
			change    func(string) string
			wantError bool
		}{
			{"future field", func(s string) string {
				return strings.Replace(s, "{", `{"future":1,`, 1)
			}, false},
			{"torn", func(s string) string { return s[:len(s)-1] }, true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				e := isolatedState(t)
				var path string
				if kind == "ticket" {
					ticket, err := e.enqueue("interactive")
					if err != nil {
						t.Fatal(err)
					}
					path = ticket.Path
				} else {
					if err := os.Mkdir(filepath.Join(e.cfg.StateDir, "requests"), 0o700); err != nil {
						t.Fatal(err)
					}
					request, err := e.RegisterRealRequest("request")
					if err != nil {
						t.Fatal(err)
					}
					path = request.path
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.change(string(raw))), 0o600); err != nil {
					t.Fatal(err)
				}
				if kind == "ticket" {
					_, err = e.tickets()
				} else {
					_, err = e.hasRealRequests("")
				}
				if (err != nil) != tc.wantError {
					t.Fatalf("read error = %v, want error %t", err, tc.wantError)
				}
			})
		}
	}
}

func TestJSONIngressSharingAndPeaks(t *testing.T) {
	for _, tc := range []struct {
		name, sharing, peaks string
		wantError            bool
	}{
		{"future fields", `{"schema":"tetra.verify.sharing.v1","runs":{},` +
			`"requests":{},"future":1}`, `{"merge":123,"future":42}`, false},
		{"torn sharing", `{"schema":`, `{}`, true},
		{"torn peaks", `{"schema":"tetra.verify.sharing.v1","runs":{},"requests":{}}`,
			`{"merge":`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := isolatedState(t)
			root := e.cfg.StateDir
			sharingPath := filepath.Join(root, "sharing.json")
			if err := os.WriteFile(sharingPath, []byte(tc.sharing), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "peaks.json"), []byte(tc.peaks), 0o600); err != nil {
				t.Fatal(err)
			}
			sharingErr := (Sharing{Root: root}).update(func(*sharedState) error { return nil })
			_, peaksErr := e.requiredMemory("merge", 1, 1, true)
			if (sharingErr != nil || peaksErr != nil) != tc.wantError {
				t.Fatalf("sharing error = %v, peaks error = %v", sharingErr, peaksErr)
			}
		})
	}
}
