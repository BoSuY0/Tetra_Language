package buildnative

import (
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSurfaceHostV2LinuxInteractiveActionChannelRequiresReducerPresentAndDestroyReceipts(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 interactive action channel contract")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	dir := t.TempDir()
	harness := filepath.Join(dir, "action-channel.c")
	if err := os.WriteFile(harness, []byte(`
#include <stdint.h>
#include <unistd.h>
#include "native/surface_host_v2_linux_x64.c"
int main(void) {
    host_window *window = &host_windows[0];
    int idle[2];
    int32_t packet[32] = {0};
    int32_t required = 0;
    if (pipe(idle) != 0) return 10;
    window->active = 1;
    window->epoch = 1;
    window->fd = idle[0];
    window->present_count = 1;
    if (host_action_channel_initialize(window) != TETRA_OK) return 1;
    if (__tetra_surface_host_v2_wait_events(packet, 32, &required, -1) != TETRA_OK || required != 20 || packet[8] != 6 || packet[9] != 65 || packet[10] != 80 || packet[13] != 2) return 2;
    window->present_count = 2;
    if (host_action_channel_complete_present(window) != TETRA_OK) return 3;
    if (__tetra_surface_host_v2_wait_events(packet, 32, &required, -1) != TETRA_OK || required != 20 || packet[8] != 6 || packet[9] != 65 || packet[10] != 27 || packet[13] != 0) return 4;
    window->present_count = 3;
    if (host_action_channel_complete_present(window) != TETRA_OK) return 5;
    if (__tetra_surface_host_v2_wait_events(packet, 32, &required, -1) != TETRA_OK || required != 20 || packet[8] != 1 || packet[9] != 65) return 6;
    if (host_action_channel_complete_close(window) != TETRA_OK) return 7;
    close(idle[0]);
    close(idle[1]);
    return 0;
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(dir, "action-channel")
	compile := exec.Command(clang,
		"-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-fno-builtin", "-fno-stack-protector",
		"-I"+surfaceHostTestRoot, harness, "-o", executable,
	)
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile interactive action channel harness: %v\n%s", err, output)
	}
	commandRead, commandWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer commandRead.Close()
	defer commandWrite.Close()
	receiptRead, receiptWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer receiptRead.Close()
	defer receiptWrite.Close()
	command := exec.Command(executable)
	command.ExtraFiles = []*os.File{commandRead, receiptWrite}
	command.Env = append(os.Environ(),
		"TETRA_SURFACE2_ACTION_COMMAND_FD=3",
		"TETRA_SURFACE2_ACTION_RECEIPT_FD=4",
		"TETRA_SURFACE2_ACTION_TRACE_SHA256="+strings.Repeat("a", 64),
		"TETRA_SURFACE2_WORKLOAD_ID=studio-1280x800-interaction",
	)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	commandRead.Close()
	receiptWrite.Close()

	ready := readSurfaceHostActionReceipt(t, receiptRead)
	if ready.sequence != 2 || ready.completion != 1 || ready.generation != 1 || ready.driver != "surface-linux-host-action-channel-v1" {
		t.Fatalf("Surface Host ready receipt = %#v", ready)
	}
	writeSurfaceHostActionCommand(t, commandWrite, 3, 2, "editor", "ctrl+p")
	first := readSurfaceHostActionReceipt(t, receiptRead)
	if first.sequence != 3 || first.completion != 2 || first.generation != 2 || first.driver != "" {
		t.Fatalf("Surface Host first key receipt = %#v", first)
	}
	writeSurfaceHostActionCommand(t, commandWrite, 4, 2, "command-palette", "escape")
	second := readSurfaceHostActionReceipt(t, receiptRead)
	if second.sequence != 4 || second.completion != 2 || second.generation != 3 {
		t.Fatalf("Surface Host second key receipt = %#v", second)
	}
	writeSurfaceHostActionCommand(t, commandWrite, 5, 5, "studio", "")
	closed := readSurfaceHostActionReceipt(t, receiptRead)
	if closed.sequence != 5 || closed.completion != 3 || closed.generation != 3 {
		t.Fatalf("Surface Host close receipt = %#v", closed)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("Surface Host interactive action harness: %v", err)
	}
}

type surfaceHostActionReceipt struct {
	sequence   uint32
	completion uint32
	generation uint64
	monotonic  uint64
	driver     string
}

func writeSurfaceHostActionCommand(t *testing.T, writer io.Writer, sequence, kind uint32, target, value string) {
	t.Helper()
	raw := make([]byte, 28+len(target)+len(value))
	binary.LittleEndian.PutUint32(raw[0:4], 0x41325354)
	binary.LittleEndian.PutUint32(raw[4:8], 1)
	binary.LittleEndian.PutUint32(raw[8:12], sequence)
	binary.LittleEndian.PutUint32(raw[12:16], kind)
	binary.LittleEndian.PutUint32(raw[16:20], uint32(len(target)))
	binary.LittleEndian.PutUint32(raw[20:24], uint32(len(value)))
	copy(raw[28:], target)
	copy(raw[28+len(target):], value)
	if _, err := writer.Write(raw); err != nil {
		t.Fatal(err)
	}
}

func readSurfaceHostActionReceipt(t *testing.T, reader io.Reader) surfaceHostActionReceipt {
	t.Helper()
	header := make([]byte, 40)
	if _, err := io.ReadFull(reader, header); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(header[0:4]) != 0x52325354 || binary.LittleEndian.Uint32(header[4:8]) != 1 || binary.LittleEndian.Uint32(header[36:40]) != 0 {
		t.Fatalf("invalid Surface Host action receipt header: %x", header)
	}
	driver := make([]byte, binary.LittleEndian.Uint32(header[32:36]))
	if _, err := io.ReadFull(reader, driver); err != nil {
		t.Fatal(err)
	}
	receipt := surfaceHostActionReceipt{
		sequence:   binary.LittleEndian.Uint32(header[8:12]),
		completion: binary.LittleEndian.Uint32(header[12:16]),
		generation: binary.LittleEndian.Uint64(header[16:24]),
		monotonic:  binary.LittleEndian.Uint64(header[24:32]),
		driver:     string(driver),
	}
	if receipt.monotonic == 0 {
		t.Fatal("Surface Host action receipt has zero monotonic timestamp")
	}
	return receipt
}
