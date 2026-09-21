package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The twentieth slice: an owner aliased into a struct field, read back through
// that field, with loops and a branch between the birth and the exits.
//
// Until now the aggregate proof admitted only straight-line bodies, so a
// single `while` was enough to keep this program on the default lane. The
// relaxation is narrow on purpose. Nothing inside a branch or a loop may
// change what the frame owns -- no allocation born there, no explicit drop,
// no rebinding -- and with control flow present the struct may be read only as
// `agg.field[i]`, because PLIR's cleanup-only verifier, which then has to
// prove the same function, reads operations and can follow an element load
// through a field and nothing finer.
//
// The release itself is planned, not written: there is no `drop` in any of
// these programs. What the plan must do is retire the one allocation once at
// each of the two exits, and the soak below is what measures that.

// aggregateAliasControlFlowSourceV1 is
// examples/microservices/memory/slices/memory_slice_struct_loop_service.tetra,
// the corpus row this slice cleared, written out here so the value assertion
// can be moved.
const aggregateAliasControlFlowSourceV1 = `
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total
`

// End to end: the loop fills the allocation, the struct takes it, the second
// loop reads every byte back through the field, and the branch picks the exit.
func TestAggregateAliasAcrossControlFlowRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow",
		aggregateAliasControlFlowSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other arm of the branch, which returns
// the sum the loop actually computed.
func TestAggregateAliasAcrossControlFlowValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateAliasControlFlowSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a planned release from a leak, and neither can tell
// either from a double free. Two million passes, each allocating 4096 bytes
// and handing it to a struct -- 8.2 GB if the plan never fires -- under an
// address-space cap far below that, with the 1 GB reference cap proving the
// 4 GB result means something.
func TestAggregateAliasAcrossControlFlowReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Window:
    bytes: []u8

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var acc: Int = 0
    while i < 2000000:
        acc = acc + step(1)
        i = i + 1
    return acc
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 aliased passes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.2 GB requested, 64 MB allowed resident. A leak would be three
	// orders of magnitude larger than the headroom.
	const maxResidentKB = 64 * 1024
	if usage.Maxrss > maxResidentKB {
		t.Fatalf(
			"peak resident set %d kB, want at most %d kB",
			usage.Maxrss,
			maxResidentKB,
		)
	}
	// The cap has to be the thing that would stop a leak, so prove it binds.
	tight := exec.Command("sh", "-c", "ulimit -v 1000000; exec "+binaryPath)
	if tightErr := tight.Run(); tightErr == nil {
		t.Fatal("the 1 GB cap did not bind, so the 4 GB result proves nothing")
	}
}

// The boundary, kept end to end: with control flow in the body the struct may
// be read only one element at a time. A bare field read is wider than that and
// the two proofs would no longer agree, so the shape stays quarantined -- and
// the diagnostic still names the aggregate transfer it was always behind.
func TestAggregateAliasControlFlowQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-alias-control-flow-refused",
		`
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes.len
    if total == 4:
        total = total + 3
    return total - 7
`,
	)
	if err == nil {
		t.Fatal("the bare field read built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
