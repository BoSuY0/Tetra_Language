//go:build linux && amd64

package testkit

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestReadNativeOutputKeepsChildStreamsAndOffsets(t *testing.T) {
	dir := t.TempDir()
	stdout, err := os.CreateTemp(dir, "stdout-")
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	stderr, err := os.CreateTemp(dir, "stderr-")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	const diagnostic = "native failed\n"
	output := strings.Repeat("native output\n", 1024)
	const script = `printf '%s' "$1"; printf '%s' "$2" >&2; exit 17`
	cmd := exec.Command("/bin/sh", "-c", script, "native", output, diagnostic)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 17 {
		t.Fatalf("fixture did not exit 17: %v", err)
	}
	for _, stream := range []struct {
		file *os.File
		want string
	}{{stdout, output}, {stderr, diagnostic}} {
		if err := os.Remove(stream.file.Name()); err != nil {
			t.Fatal(err)
		}
		got, err := readNativeOutput(stream.file)
		if err != nil || string(got) != stream.want {
			t.Fatalf("%s: got %d bytes, %v; want %d bytes",
				stream.file.Name(), len(got), err, len(stream.want))
		}
		offset, err := stream.file.Seek(0, io.SeekCurrent)
		if err != nil || offset != int64(len(stream.want)) {
			t.Fatalf("%s: child output offset changed: %d, %v", stream.file.Name(), offset, err)
		}
	}
}
