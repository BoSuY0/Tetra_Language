package buildnative

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSurfaceHostV2LinuxWritesTargetReadyAckAfterCanonicalPresent(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 target acknowledgement contract")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	dir := t.TempDir()
	harness := filepath.Join(dir, "action-ack.c")
	if err := os.WriteFile(harness, []byte(`
#include <stdint.h>
#include "native/surface_host_v2_linux_x64.c"
int main(void) {
    return host_write_action_ready_ack() == TETRA_OK ? 0 : 1;
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(dir, "action-ack")
	compile := exec.Command(clang,
		"-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-fno-builtin", "-fno-stack-protector",
		"-I"+surfaceHostTestRoot, harness, "-o", executable,
	)
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile target acknowledgement harness: %v\n%s", err, output)
	}
	ackPath := filepath.Join(dir, "target-ready.json")
	traceSHA := strings.Repeat("a", 64)
	command := exec.Command(executable)
	command.Env = append(os.Environ(),
		"TETRA_SURFACE2_ACTION_ACK_PATH="+ackPath,
		"TETRA_SURFACE2_ACTION_TRACE_SHA256="+traceSHA,
		"TETRA_SURFACE2_WORKLOAD_ID=studio-1280x800",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("write target acknowledgement: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(ackPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"schema\": \"tetra.surface2.performance.target-action-ack.v1\",\n  \"action_trace_sha256\": \"" + traceSHA + "\",\n  \"workload_id\": \"studio-1280x800\",\n  \"completed_steps\": 2,\n  \"driver\": \"surface-linux-host-present-v1\"\n}\n"
	if string(raw) != want {
		t.Fatalf("target acknowledgement = %q, want %q", raw, want)
	}
	if output, err := command.CombinedOutput(); err == nil {
		t.Fatalf("exclusive target acknowledgement was overwritten: %s", output)
	}

	source, err := os.ReadFile(surfaceHostTestSource)
	if err != nil {
		t.Fatal(err)
	}
	_, present, found := strings.Cut(string(source), "int32_t __tetra_surface_host_v2_present_damage")
	present, _, _ = strings.Cut(present, "\n}\n")
	commit := strings.Index(present, "host_send(window, window->surface, 6, NULL, 0)")
	finish := strings.Index(present, "host_after_present(window)")
	if !found || commit < 0 || finish < commit {
		t.Fatal("Host v2 presentation receipt is not ordered after the Wayland surface commit")
	}
	_, completed, found := strings.Cut(string(source), "static int32_t host_after_present(")
	completed, _, _ = strings.Cut(completed, "\n}\n")
	count := strings.Index(completed, "++window->present_count;")
	ack := strings.Index(completed, "host_write_action_ready_ack()")
	if !found || count < 0 || ack < count {
		t.Fatal("target acknowledgement is not ordered after canonical present commit")
	}
}

func TestSurfaceHostV2LinuxRejectsPartialTargetAckEnvironment(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 target acknowledgement contract")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	dir := t.TempDir()
	harness := filepath.Join(dir, "action-ack-partial.c")
	if err := os.WriteFile(harness, []byte(`#include "native/surface_host_v2_linux_x64.c"
int main(void) { return host_write_action_ready_ack() == TETRA_STATE ? 0 : 1; }
`), 0o600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(dir, "action-ack-partial")
	compile := exec.Command(clang,
		"-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-fno-builtin", "-fno-stack-protector",
		"-I"+surfaceHostTestRoot, harness, "-o", executable,
	)
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile partial acknowledgement harness: %v\n%s", err, output)
	}
	command := exec.Command(executable)
	command.Env = []string{"TETRA_SURFACE2_ACTION_ACK_PATH=" + filepath.Join(dir, "partial.json")}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("partial target acknowledgement environment was not rejected: %v\n%s", err, output)
	}
}
