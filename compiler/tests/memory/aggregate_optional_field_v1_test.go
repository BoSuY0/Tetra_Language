package memory_test

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The twenty-first slice: the owner is put into an *optional* struct field and
// read back through the local an `if let` binds.
//
// Before this slice the optional alone was the refusal. Three probes separate
// it from everything else it could have been: a struct with an optional field
// and no read of it at all was refused, an `if let` over an `Int?` beside a
// live owner was already admitted, and `let maybe: []u8? = raw` with no struct
// anywhere was refused too. So neither the read nor the aggregate was the
// obstacle -- the coercion was, because the type walk follows an optional into
// its element and then finds a leaf it calls a nested aggregate.
//
// An optional is the one wrapper where that is wrong. It stores the same slice
// an unwrapped field stores, with a tag beside it, so the field aliases the
// local's allocation exactly as `[]u8` would and the plan's owner is
// unchanged. The release in every program here is planned: there is no `drop`
// anywhere, and the soak is what measures that the plan fires.

// aggregateOptionalFieldSourceV1 is
// examples/microservices/memory/slices/memory_slice_optional_service.tetra,
// the corpus row this slice cleared, written out here so the value assertion
// can be moved.
const aggregateOptionalFieldSourceV1 = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`

// End to end: the stores fill the allocation, the optional field takes it, the
// unwrap binds it, and the three element reads come back through the binding.
func TestAggregateOptionalFieldRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field",
		aggregateOptionalFieldSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
// Moving the expected total takes the other exit of the arm, which returns the
// sum the three reads actually produced.
func TestAggregateOptionalFieldValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateOptionalFieldSourceV1,
		"total == 42",
		"total == 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-wrong",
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
// and handing it to an optional field -- 8.2 GB if the plan never fires --
// under an address-space cap far below that, with the 1 GB reference cap
// proving the 4 GB result means something.
func TestAggregateOptionalFieldReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Buffer:
    bytes: []u8?

func step(n: Int) -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99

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
		"aggregate-optional-field-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 optional passes under a 4 GB cap: %v\n%s",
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

// The boundary, kept end to end. The local an unwrap binds is on no PLIR
// operation at all, so it is held to element reads exactly as the field is; a
// bare read of its length is wider than that, and the shape stays behind the
// aggregate transfer quarantine it was always behind.
func TestAggregateOptionalPayloadQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-optional-field-refused",
		`
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload.len - 45
    return 99
`,
	)
	if err == nil {
		t.Fatal("the bare length read built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}

// The other half of the boundary, measured rather than assumed: an allocation
// called straight into an optional field has no local to carry its birth, and
// the plan's search for the stores that fill the binding does not cross the
// tag. Admitting it reached lowering as `unplanned release birth` -- an
// internal failure rather than a documented refusal -- so the scan refuses it
// and the quarantine is what the compiler reports.
func TestAggregateOptionalInPlaceBirthQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	_, err := buildBlockLocalSource(
		t,
		"aggregate-optional-in-place-birth",
		`
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer(bytes: core.make_u8(3))
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
	)
	if err == nil {
		t.Fatal("the in-place birth built, want a release diagnostic")
	}
	if !strings.Contains(err.Error(), "aggregate transfer") {
		t.Fatalf("diagnostic = %v, want an aggregate transfer refusal", err)
	}
}
