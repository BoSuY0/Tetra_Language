//go:build linux && amd64

package auditfacts

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify/answer"
)

const executableFDPath = "/proc/self/fd/3"
const inputFDPath = "/proc/self/fd/4"

func runAudit(
	ctx context.Context, dir string, executable, document []byte, retained Artifact, facts *Facts,
) (boundedOutput, error) {
	var out boundedOutput
	binary, err := sealAuditFile(executableName, executable, 0o500)
	if err != nil {
		return out, errors.New("cannot establish sealed audit executable")
	}
	defer binary.Close()
	input, err := sealAuditFile(documentName, document, 0o400)
	if err != nil {
		return out, errors.New("cannot establish sealed audit input")
	}
	defer input.Close()
	work, err := os.MkdirTemp(dir, ".run-")
	if err != nil {
		return out, errors.New("cannot stage audit working directory")
	}
	logical := filepath.Join(work, answer.TestAllAuditPath)
	paths := []string{work, filepath.Join(work, "docs"), filepath.Join(work, "docs", "release"),
		filepath.Dir(logical)}
	defer func() {
		for _, path := range paths {
			_ = os.Chmod(path, 0o700)
		}
		_ = os.RemoveAll(work)
	}()
	if os.MkdirAll(filepath.Dir(logical), 0o700) != nil || os.Symlink(inputFDPath, logical) != nil {
		return out, errors.New("cannot stage the fixed audit document path")
	}
	for _, path := range paths {
		if os.Chmod(path, 0o500) != nil {
			return out, errors.New("cannot make audit working paths read-only")
		}
	}
	queue, watch, err := watchAuditInput(input)
	if err != nil {
		return out, errors.New("cannot observe access to the sealed audit input")
	}
	defer unix.Close(queue)
	cmd := exec.CommandContext(ctx, executableFDPath)
	cmd.Args, cmd.Env, cmd.Dir = answer.TestAllAuditArgv(), answer.TestAllAuditEnv(), work
	cmd.ExtraFiles = []*os.File{binary, input}
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return out, errors.New("pinned audit did not execute")
	}
	facts.Launch = &Launch{Path: cmd.Path, Argv: cmd.Args, Env: cmd.Env, Executable: retained,
		Toolchain: answer.TestAllAuditToolchain}
	runErr := cmd.Wait()
	end := time.Now()
	var exit *exec.ExitError
	if ctx.Err() != nil || cmd.ProcessState == nil || (runErr != nil && !errors.As(runErr, &exit)) {
		return out, errors.New("pinned audit has no certain process terminal")
	}
	facts.Terminal = measuredTerminal(start, end, cmd.ProcessState.ExitCode())
	if facts.Terminal == nil {
		return out, errors.New("pinned audit has no complete observer clock and exit")
	}
	if facts.Terminal.ExitCode != 0 && facts.Terminal.ExitCode != 1 {
		return out, errors.New("pinned audit did not reach a semantic terminal")
	}
	if path, err := os.Readlink(logical); err != nil || path != inputFDPath ||
		!observedAuditRead(queue, watch) {
		return out, errors.New("exact read-only audit input was not observed")
	}
	return out, nil
}

func measuredTerminal(start, end time.Time, code int) *Terminal {
	if start.IsZero() || end.IsZero() || start == start.Round(0) || end == end.Round(0) ||
		start.UnixNano() <= 0 || end.UTC().Before(start.UTC()) || code < 0 || code > 255 {
		return nil
	}
	elapsed := end.Sub(start)
	if elapsed <= 0 {
		return nil
	}
	return &Terminal{StartedAt: start.UTC(), EndedAt: end.UTC(),
		MonotonicDurationNS: elapsed.Nanoseconds(), ExitCode: code}
}

func sealAuditFile(name string, raw []byte, mode os.FileMode) (*os.File, error) {
	fd, err := unix.MemfdCreate("tetra-"+name, unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, err
	}
	writer := os.NewFile(uintptr(fd), name)
	defer writer.Close()
	if _, err := writer.Write(raw); err != nil {
		return nil, err
	}
	if err := writer.Chmod(mode); err != nil {
		return nil, err
	}
	seals := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(writer.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		return nil, err
	}
	return os.Open(fmt.Sprintf("/proc/self/fd/%d", writer.Fd()))
}

func watchAuditInput(input *os.File) (int, int, error) {
	queue, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return -1, -1, err
	}
	mask := uint32(unix.IN_OPEN | unix.IN_ACCESS | unix.IN_CLOSE_NOWRITE | unix.IN_CLOSE_WRITE |
		unix.IN_ATTRIB | unix.IN_MODIFY)
	watch, err := unix.InotifyAddWatch(queue, fmt.Sprintf("/proc/self/fd/%d", input.Fd()), mask)
	if err != nil {
		unix.Close(queue)
		return -1, -1, err
	}
	return queue, watch, nil
}

func observedAuditRead(queue, watch int) bool {
	var buf [4096]byte
	const eventSize = unix.SizeofInotifyEvent
	state := 0
	for {
		n, err := unix.Read(queue, buf[:])
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if errors.Is(err, unix.EAGAIN) {
			return state == 3
		}
		if err != nil || n == 0 || n%eventSize != 0 {
			return false
		}
		for off := 0; off < n; off += eventSize {
			id := binary.NativeEndian.Uint32(buf[off : off+4])
			mask := binary.NativeEndian.Uint32(buf[off+4 : off+8])
			nameBytes := binary.NativeEndian.Uint32(buf[off+12 : off+16])
			if id != uint32(watch) || nameBytes != 0 {
				return false
			}
			switch {
			case state == 0 && mask == unix.IN_OPEN:
				state = 1
			case (state == 1 || state == 2) && mask == unix.IN_ACCESS:
				state = 2
			case state == 2 && mask == unix.IN_CLOSE_NOWRITE:
				state = 3
			default:
				return false
			}
		}
	}
}

type boundedOutput struct {
	buffer   bytes.Buffer
	exceeded bool
}

func (w *boundedOutput) Bytes() []byte { return w.buffer.Bytes() }

func (w *boundedOutput) Write(p []byte) (int, error) {
	if w.exceeded || len(p) > limitDocument-w.buffer.Len() {
		w.exceeded = true
		return len(p), nil
	}
	return w.buffer.Write(p)
}
