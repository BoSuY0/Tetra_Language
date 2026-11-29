//go:build linux && amd64

package testkit

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
)

func TestNativeLightSoakVmHWMParserV19(t *testing.T) {
	for _, test := range []struct {
		name, status string
		want         int64
		valid        bool
	}{
		{"value", "Name: fixture\nVmHWM:\t1234 kB\n", 1234, true},
		{"zero", "VmHWM: 0 kB\n", 0, true},
		{"missing", "VmRSS: 123 kB\n", 0, false},
		{"units", "VmHWM: 123 bytes\n", 0, false},
		{"negative", "VmHWM: -1 kB\n", 0, false},
		{"non-numeric", "VmHWM: x kB\n", 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseNativeVmHWMV19([]byte(test.status))
			if got != test.want || (err == nil) != test.valid {
				t.Fatalf("VmHWM = %d, %v; want %d, valid=%t", got, err, test.want, test.valid)
			}
		})
	}
}

func TestNativeLightSoakTextBusyV19(t *testing.T) {
	for _, test := range []struct {
		name      string
		transient bool
	}{
		{"transient writer", true},
		{"persistent writer", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := &x64.Emitter{}
			e.MovEdiImm32(0)
			e.MovEaxImm32(syscall.SYS_EXIT_GROUP)
			e.Syscall()
			path := writeNativeRSSFixtureV10c(t, e.Buf)
			writer, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			closed := make(chan error, 1)
			if test.transient {
				go func() {
					time.Sleep(25 * time.Millisecond)
					closed <- writer.Close()
				}()
			}
			process, startErr := startNativeLightSoakV19(path, &os.ProcAttr{
				Env: os.Environ(), Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
			})
			if test.transient {
				if err := <-closed; err != nil {
					t.Fatal(err)
				}
			} else if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if !test.transient {
				if !errors.Is(startErr, syscall.ETXTBSY) {
					t.Fatalf("persistent writer = %v, want ETXTBSY", startErr)
				}
				return
			}
			if startErr != nil {
				t.Fatalf("transient writer: %v", startErr)
			}
			state, err := process.Wait()
			if err != nil || !state.Success() {
				t.Fatalf("native process = %v, %v", state, err)
			}
		})
	}
}

func TestNativeLightSoakRejectsIncompleteV19(t *testing.T) {
	if path := os.Getenv("TETRA_LIGHT_SOAK_FIXTURE_V19"); path != "" {
		RequireNativeLightSoakV19(t, path, 1_500_000, 2_048, 10*time.Second)
		return
	}
	for _, test := range []struct {
		name string
		path func(*testing.T) string
		want string
	}{
		{"missing boundary", func(*testing.T) string { return "/bin/true" }, "boundary=false"},
		{"fork", func(t *testing.T) string {
			e := &x64.Emitter{}
			e.MovEaxImm32(syscall.SYS_FORK)
			e.Syscall()
			e.MovEdiImm32(0)
			e.MovEaxImm32(syscall.SYS_EXIT_GROUP)
			e.Syscall()
			return writeNativeRSSFixtureV10c(t, e.Buf)
		}, "rejects child creation syscall"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestNativeLightSoakRejectsIncompleteV19$", "-test.v")
			cmd.Env = append(os.Environ(), "TETRA_LIGHT_SOAK_FIXTURE_V19="+test.path(t))
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), test.want) {
				t.Fatalf("incomplete observer = %v, output=%q; want %q", err, out, test.want)
			}
		})
	}
}
