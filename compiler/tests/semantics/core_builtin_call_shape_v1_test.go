package compiler_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

// A frame that hands an owned allocation to a `core.` builtin and then
// branches used to be quarantined whatever the builtin was. The cleanup-only
// proof refused the whole `core.` namespace, because PLIR turns some of those
// calls into operations of its own -- a slice view, a copy, an allocation --
// and PLIR's half of the carve-out admits an owner argument on a `call` and on
// nothing else. Refusing the namespace kept the two gates from disagreeing.
//
// It also refused the host externs, which PLIR does not rewrite at all. Those
// are the surface and net families, and they are the ones real programs use:
// `lib.core.surface.poll_event` fills a caller-owned slot buffer and then
// chooses an exit, which is this shape exactly. Forty-eight corpus programs
// stopped there.
//
// The rule now carves those two families out by prefix and keeps the broad
// refusal for everything else. These tests pin both sides of that line,
// measured against a compiler with the carve-out removed: the two shapes below
// were refused with `unsupported: control flow` before it and build after it,
// and the rewritten-builtin shape is refused either way.
//
// # Why nothing here is run
//
// Every builtin the carve-out admits is a host extern, and a binary that links
// one blocks at process start on a headless machine -- measured on both
// families, with the call sitting in a branch the program never takes. So
// these are build assertions. The claim that the planned release actually runs
// in a branching frame is the cleanup-only soak's, two million allocations
// under an address-space cap, and nothing about the callee's name changes it.
//
// # Why they are not in compiler/tests/memory beside that soak
//
// Compiling a program that declares `surface` or `io` pulls the host runtime
// objects into the test process and leaves about 60 MB resident, and
// `debug.FreeOSMemory` does not hand it back. Every soak in that package
// measures its subject through `wait4` rusage, and a forked child inherits the
// parent's resident pages in that number -- measured directly: a parent
// holding 300 MB reports `maxrss` 309,924 kB for `/bin/true`. So a build test
// living there would make every soak after it in the run order read its own
// parent's footprint and fail at 120 MB against a 64 MB budget, which is
// exactly what happened. This package builds surface programs already and
// measures no resident sets.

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

// The other side of the line. `core.slice_borrow_u8` is a core builtin too,
// but PLIR turns it into a view operation rather than a call, and PLIR's half
// of the carve-out has nothing to say about an owner standing in one. If this
// side admitted it the two gates would disagree and the function would fail in
// the verifier instead of being quarantined, which is a worse diagnostic for
// the same refusal.
//
// The borrow is read inline rather than bound to a local, because a `[]u8`
// local born from anything but an allocation is refused one rule earlier and
// the program would stop proving anything about the callee.
func TestRewrittenCoreBuiltinFrameStaysQuarantined(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	err := buildMemoryV2Source(t, "core-rewritten-builtin", `
func step(n: Int) -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if core.slice_borrow_u8(xs)[0] == 0:
        return xs[0] - 7
    return xs[0] - 7

func main() -> Int
uses alloc, mem:
    return step(1)
`)
	if err == nil {
		t.Fatal("shape built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "control flow") &&
		!strings.Contains(err.Error(), "release") {
		t.Fatalf("diagnostic = %v, want a release refusal", err)
	}
}
