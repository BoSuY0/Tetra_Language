//go:build linux && amd64

package evidence

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

const (
	traceLauncherArg  = "--tetra-verify-internal-launcher"
	traceMarkerPrefix = "TETRA_VERIFY_INTERNAL_TRACE_"
	ptraceSeize       = 0x4206
	ptraceInterrupt   = 0x4207
	ptraceListen      = 0x4208
	ptraceEventStop   = 128
)

// The helper waits before exec so the parent can attach without an untraced
// interval in the test. Its private environment marker is removed before exec.
func init() {
	if len(os.Args) < 5 || os.Args[1] != traceLauncherArg || os.Args[2] == "" ||
		(os.Args[3] != "plain" && os.Args[3] != "filter") {
		return
	}
	marker := traceMarkerPrefix + os.Args[2]
	if os.Getenv(marker) != "1" {
		return
	}
	_ = os.Unsetenv(marker)
	if n, err := syscall.Write(4, []byte{1}); err != nil || n != 1 {
		os.Exit(125)
	}
	_ = syscall.Close(4)
	var gate [1]byte
	for {
		n, err := syscall.Read(3, gate[:])
		if err == syscall.EINTR {
			continue
		}
		_ = syscall.Close(3)
		if err != nil || n != 1 || gate[0] != 1 {
			os.Exit(125)
		}
		break
	}
	runtime.LockOSThread()
	if os.Args[3] == "filter" {
		_ = installTraceFilter()
	}
	if err := syscall.Exec(os.Args[4], os.Args[4:], os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "verify-trace launcher:", err)
		os.Exit(125)
	}
}

func ptraceRequest(request, pid int, data uintptr) error {
	_, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, uintptr(request), uintptr(pid), 0, data, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func startSeized(argv []string, stdout, stderr io.Writer,
	options int, plain bool) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(random[:])
	marker := traceMarkerPrefix + token
	if _, exists := os.LookupEnv(marker); exists {
		return nil, fmt.Errorf("private trace launcher marker already exists")
	}
	mode := "filter"
	if plain {
		mode = "plain"
	}
	args := append([]string{traceLauncherArg, token, mode}, argv...)
	cmd := exec.Command(self, args...)
	cmd.Env = append(os.Environ(), marker+"=1")
	readGate, writeGate, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer readGate.Close()
	defer writeGate.Close()
	readyRead, readyWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer readyRead.Close()
	defer readyWrite.Close()
	cmd.ExtraFiles = []*os.File{readGate, readyWrite}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	failed := true
	defer func() {
		if failed {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	_ = readyWrite.Close()
	if err := readyRead.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return nil, err
	}
	var ready [1]byte
	if _, err := io.ReadFull(readyRead, ready[:]); err != nil || ready[0] != 1 {
		return nil, fmt.Errorf("test launcher did not become ready: %v", err)
	}
	if err := ptraceRequest(ptraceSeize, cmd.Process.Pid, uintptr(options)); err != nil {
		return nil, fmt.Errorf("seize test launcher: %w", err)
	}
	if err := ptraceRequest(ptraceInterrupt, cmd.Process.Pid, 0); err != nil {
		return nil, fmt.Errorf("interrupt test launcher: %w", err)
	}
	var status syscall.WaitStatus
	pid, err := syscall.Wait4(cmd.Process.Pid, &status, waitAll, nil)
	if err != nil || pid != cmd.Process.Pid || !status.Stopped() ||
		int(uint32(status)>>16) != ptraceEventStop {
		return nil, fmt.Errorf("test launcher did not enter the seized stop: pid %d, status %#x: %v",
			pid, uint32(status), err)
	}
	if _, err := writeGate.Write([]byte{1}); err != nil {
		return nil, fmt.Errorf("release test launcher: %w", err)
	}
	failed = false
	return cmd, nil
}
