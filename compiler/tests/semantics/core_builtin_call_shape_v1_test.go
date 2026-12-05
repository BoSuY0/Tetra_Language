package compiler_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
)

// Host extern calls borrow a caller-owned buffer across control flow. These
// cases build only: their host runtime initialization requires a display or IO
// service. Keep them outside memory tests because host runtime objects increase
// the parent process RSS measured by that package's pressure tests.
// Rewritten borrow builtins build and run in the memory dataflow table.

func buildMemoryV2Source(t *testing.T, name, source string) error {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		filepath.Join(dir, name),
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	return err
}

func TestCoreCallBuiltinFrameBuildsOnTheV2Lane(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// `lib.core.surface.poll_event` in miniature: an event buffer is
			// allocated here, filled by the host, and read on both exits.
			name: "a_surface_extern_fills_a_caller_owned_buffer",
			source: `
struct Event:
    kind: Int
    x: Int

func read_one(handle: Int) -> Event
uses alloc, mem, surface:
    var slots: []i32 = core.make_i32(9)
    slots[0] = 3
    let copied: Int = core.surface_poll_event_into(handle, slots)
    if copied >= 9:
        return Event(kind: slots[0], x: slots[1])
    return Event(kind: slots[0], x: slots[1])

func main() -> Int
uses alloc, mem, surface:
    let e: Event = read_one(0)
    return e.kind - 3
`,
		},
		{
			// The net family is the other half of the carve-out, and it
			// reaches the rule by the same route: a caller-owned buffer, a
			// host extern, two exits.
			name: "a_net_extern_takes_a_caller_owned_buffer",
			source: `
func step(n: Int, io_cap: cap.io) -> Int
uses alloc, io, mem:
    var buf: []u8 = core.make_u8(4096)
    buf[0] = 1
    if n < 0:
        let got: Int = core.net_read(0 - 1, buf, 0, 4, io_cap)
        return got
    return buf[0] - 1

func main() -> Int
uses alloc, capability, io, mem:
    unsafe:
        let io_cap: cap.io = core.cap_io()
        return step(1, io_cap)
    return 1
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := buildMemoryV2Source(
				t,
				"core-call-builtin",
				test.source,
			); err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", test.name, err)
			}
		})
	}
}
