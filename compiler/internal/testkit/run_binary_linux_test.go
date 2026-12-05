//go:build linux

package testkit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/format/elf"
)

func TestRunBinaryProcessRetriesTransientTextFileBusy(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("minimal regression executable is linux/amd64")
	}

	path := filepath.Join(t.TempDir(), "program")
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{Code: []byte{
		0xb8, 0x3c, 0x00, 0x00, 0x00,
		0x31, 0xff,
		0x0f, 0x05,
	}}); err != nil {
		t.Fatalf("write regression executable: %v", err)
	}
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open regression executable for writing: %v", err)
	}
	closed := make(chan error, 1)
	go func() {
		time.Sleep(25 * time.Millisecond)
		closed <- writer.Close()
	}()

	stdout, stderr, exitCode, runErr := runBinaryProcess(t.Context(), path)
	if closeErr := <-closed; closeErr != nil {
		t.Fatalf("close regression writer: %v", closeErr)
	}
	if runErr != nil {
		t.Fatalf("run after transient ETXTBSY: %v", runErr)
	}
	if stdout != "" || stderr != "" || exitCode != 0 {
		t.Fatalf(
			"regression executable = stdout %q stderr %q exit %d",
			stdout,
			stderr,
			exitCode,
		)
	}
}

func TestRunBinaryProcessRejectsPersistentTextFileBusy(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("minimal regression executable is linux/amd64")
	}

	path := filepath.Join(t.TempDir(), "program")
	if err := elf.WriteELF64LinuxX64(path, &elf.Image{Code: []byte{
		0xb8, 0x3c, 0x00, 0x00, 0x00,
		0x31, 0xff,
		0x0f, 0x05,
	}}); err != nil {
		t.Fatalf("write regression executable: %v", err)
	}
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open regression executable for writing: %v", err)
	}
	defer writer.Close()

	_, _, _, runErr := runBinaryProcess(t.Context(), path)
	if !errors.Is(runErr, syscall.ETXTBSY) {
		t.Fatalf("persistent writer error = %v, want ETXTBSY", runErr)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, runErr = NativeCombinedOutputContext(ctx, path)
	if !errors.Is(runErr, context.DeadlineExceeded) {
		t.Fatalf("persistent writer with deadline: %v", runErr)
	}
}
