package memory_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	compiler "tetra_language/compiler"
)

func TestMemoryRuntimeDefaultSelectionV10LateRefusalPublication(t *testing.T) {
	t.Parallel()
	if runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 selection")
	}
	for _, test := range []struct {
		name    string
		options compiler.BuildOptions
	}{
		{"ram_contract", compiler.BuildOptions{EmitMemoryReport: true}},
		{"phase_report", compiler.BuildOptions{EmitCompilerPhaseReport: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			if err := os.WriteFile(input,
				[]byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
			if err != nil {
				t.Fatal(err)
			}
			defer syscall.Close(fd)
			if _, err := syscall.InotifyAddWatch(fd, dir, syscall.IN_MOVED_TO); err != nil {
				t.Fatal(err)
			}
			options := test.options
			options.RAMContractFile = filepath.Join(dir, "missing-contract.json")
			_, err = compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
			if err == nil || !strings.Contains(err.Error(), "missing-contract.json") {
				t.Fatalf("fallback diagnostic = %v", err)
			}
			moves := readDefaultPublicationEventsV10(t, fd)
			// RAM enforcement occurs after linking and report construction. Only
			// the fresh previous-default build may publish here; V2 stays private.
			for _, name := range []string{
				"program", "program.memory.json", "program.compiler-profile.json",
			} {
				if moves[name] > 1 {
					t.Fatalf("failed V2 candidate published %s: %v", name, moves)
				}
			}
			if moves["program"] != 1 {
				t.Fatalf("previous-default output publication missing: %v", moves)
			}
			if options.EmitMemoryReport && moves["program.memory.json"] != 1 ||
				options.EmitCompilerPhaseReport && moves["program.compiler-profile.json"] != 1 {
				t.Fatalf("previous-default report publication missing: %v", moves)
			}
			private, err := filepath.Glob(filepath.Join(dir, ".tetra-v2-*"))
			if err != nil || len(private) != 0 {
				t.Fatalf("refused candidate remains: %v, error %v", private, err)
			}
		})
	}
}

func readDefaultPublicationEventsV10(t *testing.T, fd int) map[string]int {
	t.Helper()
	moves := make(map[string]int)
	buffer := make([]byte, 64*1024)
	for {
		n, err := syscall.Read(fd, buffer)
		if err == syscall.EAGAIN {
			return moves
		}
		if err != nil {
			t.Fatal(err)
		}
		for offset := 0; offset < n; {
			if n-offset < syscall.SizeofInotifyEvent {
				t.Fatal("truncated inotify event")
			}
			mask := binary.NativeEndian.Uint32(buffer[offset+4:])
			length := int(binary.NativeEndian.Uint32(buffer[offset+12:]))
			start := offset + syscall.SizeofInotifyEvent
			if length > n-start || mask&syscall.IN_Q_OVERFLOW != 0 {
				t.Fatal("inotify event overflow")
			}
			name := strings.TrimRight(string(buffer[start:start+length]), "\x00")
			if mask&syscall.IN_MOVED_TO != 0 {
				moves[name]++
			}
			offset = start + length
		}
	}
}
