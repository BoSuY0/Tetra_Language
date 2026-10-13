//go:build linux && amd64

package actorprogramrt

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestFatalV2NativeTerminalBehavior(t *testing.T) {
	for _, test := range []struct {
		name        string
		closeStderr bool
		badPointer  bool
	}{
		{"exact_diagnostic", false, false},
		{"write_EBADF", true, false},
		{"write_EFAULT", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := &nativeEmitterV2{}
			if test.closeStderr {
				e.imm32(regAX, 3)
				e.imm32(regDI, 2)
				e.emit(0x0f, 0x05) // fixture SYS_close(2)
				for len(e.code)%16 != 0 {
					e.emit(0x90)
				}
			}
			messageAddress := uint64(0x800000)
			if test.badPointer {
				messageAddress = 0xa00000 // deliberately unmapped fixture target
			}
			fatal, err := BuildFatalV2(0x401000+uint64(len(e.code)), messageAddress)
			if err != nil {
				t.Fatal(err)
			}
			e.code = append(e.code, fatal.Code...)
			image := nativePayloadELFForTestV2(e.code, fatal.Message, 0x800000)
			path := filepath.Join(t.TempDir(), "fatal")
			if err := os.WriteFile(path, image, 0o755); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, path)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			err = command.Run()
			if ctx.Err() != nil {
				t.Fatalf("native fatal timed out: %v", ctx.Err())
			}
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 70 {
				t.Fatalf("fatal did not exit_group(70): %v", err)
			}
			want := FatalMessageV2
			if test.closeStderr || test.badPointer {
				want = ""
			}
			if stdout.Len() != 0 || stderr.String() != want {
				t.Fatalf("stdout=%q stderr=%q, want stderr=%q", stdout.String(), stderr.String(), want)
			}
		})
	}
}
