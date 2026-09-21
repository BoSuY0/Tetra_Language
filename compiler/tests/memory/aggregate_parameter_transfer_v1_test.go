package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"

	compiler "tetra_language/compiler"
)

// Two shapes land here together, because both are about an owned allocation
// that a struct carries and neither frame is confused about who owns it.
//
// The first is an element store into an owned local before the struct takes
// it: `words[0] = 7` writes through the binding, it does not write over it, so
// the allocation the plan bound is the same one before and after.
//
// The second is a pass-through: a function packs owned allocation slices it
// was handed into a struct and returns it. Nothing is born in that frame, so
// nothing in it is released, and the struct carries the caller's own
// allocation back to the caller.
//
// The boundary these pin is a measured one. An allocation born in the callee
// and returned inside a struct is freed at the return and the caller reads
// freed memory -- reproduced as a segmentation fault on linux-x64. The
// refusal table below keeps that shape quarantined.

const aggregateParameterTransferSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = pack(words, 2)
    return box.words[0] + box.words[1] - 42
`

const aggregateElementStoreSourceV1 = `
struct Box:
    words: []i32
    count: Int

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = Box(words: words, count: 2)
    return box.words[0] + box.words[1] - 42
`

// An element store into an owned local, then the struct that takes it, then a
// read back through the struct's field. A non-zero exit means a read did not
// observe its own write.
func TestAggregateElementStoreBeforeConstructionRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-element-store",
		aggregateElementStoreSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The pass-through, end to end. The caller allocates and writes, the callee
// packs and returns, and the caller reads its own bytes back through the
// struct the callee built.
func TestAggregateParameterTransferRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer",
		aggregateParameterTransferSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func TestAggregateParameterTransferValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateParameterTransferSourceV1,
		"- 42",
		"- 41",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// The shapes that stay behind the aggregate transfer quarantine. Each is a
// release this carve-out has not proved, and the compiler must say so rather
// than emit the program.
//
// One row left this table: an allocation born in the callee, bound to a local
// and returned inside the struct. That is the aggregate escape, and it is
// admitted and measured in aggregate_escape_v1_test.go. The birth written
// straight into the literal, immediately below, is still refused -- the
// cleanup plan records the escape by retiring the owner a field names, and a
// call standing in the field position has no owner to retire.
func TestAggregateParameterTransferQuarantineHolds(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The same birth written inside the literal.
			source: `
struct Box:
    words: []i32
    count: Int

func pack(count: Int) -> Box
uses alloc, mem:
    return Box(words: core.make_i32(4), count: count)

func main() -> Int
uses alloc, mem:
    let box: Box = pack(1)
    return box.words[0]
`,
		},
		{
			// The literal has already taken the source, so the loop that
			// follows reads through a binding that has moved.
			name: "the_loop_reads_a_source_the_literal_took",
			source: `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    let box: Box = Box(words: words, count: 0)
    for word in words:
        count = count + 1
    return box

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words)
    return box.count
`,
		},
		{
			// A return inside the counting loop carries the struct out on
			// some iterations and not others.
			name: "the_return_stands_inside_the_loop",
			source: `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    for word in words:
        return Box(words: words, count: 1)
    return Box(words: words, count: 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words)
    return box.count - 1
`,
		},
		{
			// A `consume` parameter moves the struct out of the frame that
			// received it, and the claim has to move with it. It does when
			// the struct arrived carrying an allocation the callee made --
			// that shape is admitted and measured in
			// aggregate_consume_sink_v1_test.go. Here the struct is this
			// frame's own owner passed through a packer, so the claim is
			// still on `words` under the name this frame allocated into and
			// there is nothing bound at `box.words` to hand anywhere.
			// Retiring an aliased owner at a hand-off is a rung of its own.
			name: "the_aggregate_is_passed_to_a_consuming_call",
			source: `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func widen(box: consume Box) -> Int:
    return box.count

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return widen(box) - 1
`,
		},
		{
			// A store through the struct's own field is an alias write this
			// proof has not spoken for.
			name: "a_store_through_the_aggregate_field",
			source: `
struct Box:
    words: []i32
    count: Int

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var box: Box = Box(words: words, count: 1)
    box.words[0] = 7
    return box.words[0] - 7
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(
				t,
				"aggregate-transfer-refused",
				test.source,
			)
			if err == nil {
				t.Fatal("shape built, want a release diagnostic")
			}
			if !strings.Contains(err.Error(), "aggregate transfer") &&
				!strings.Contains(err.Error(), "release") {
				t.Fatalf("diagnostic = %v, want a release refusal", err)
			}
		})
	}
}

// Exit status cannot tell a release from a leak. This runs the receiving shape
// two million times with a 4 KB allocation each pass -- 8.2 GB if nothing is
// freed -- under an address-space cap well below that. The reference build
// proves the cap binds.
func TestAggregateParameterTransferReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = n
    let box: Box = pack(words, 1)
    return box.words[0]

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step(1)
        i = i + 1
    return total - 2000000
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-transfer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 hand-offs of 4096 bytes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
	// 8.192 GB requested, 64 MB allowed resident. The measured figure is
	// about 8 MB; the headroom is for allocator variation, not for a leak,
	// which would be three orders of magnitude larger.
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

// A parameter is a hand-off source too: the frame received the allocation
// owned, so it may pass it into the struct a call returns. This is the shape
// lib.slices.score is written in.
func TestAggregateParameterHandOffFromAParameterRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func score(words: []i32) -> Int:
    let box: Box = pack(words, 2)
    return box.words[0] + box.words[1]

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    return score(words) - 42
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-hand-off",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
	wrong := strings.Replace(source, "- 42", "- 41", 1)
	wrongPath, err := buildBlockLocalSource(
		t,
		"aggregate-parameter-hand-off-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build wrong: %v", err)
	}
	if err := exec.Command(wrongPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// The two lanes must agree on every shape this slice touches: what the
// canonical release lowering now emits has to behave exactly like the default
// stack-and-region lowering of the same program.
func TestAggregateParameterTransferLanesNeverDisagreeV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for index, source := range []string{
		aggregateElementStoreSourceV1,
		aggregateParameterTransferSourceV1,
	} {
		t.Run(fmt.Sprintf("shape_%d", index), func(t *testing.T) {
			v2Path, err := buildBlockLocalSource(
				t,
				fmt.Sprintf("aggregate-lane-v2-%d", index),
				source,
			)
			if err != nil {
				t.Fatalf("build v2: %v", err)
			}
			defaultPath, err := buildDefaultLaneSourceV1(
				t,
				fmt.Sprintf("aggregate-lane-default-%d", index),
				source,
			)
			if err != nil {
				t.Fatalf("build default: %v", err)
			}
			v2Code := aggregateExitCodeV1(v2Path)
			defaultCode := aggregateExitCodeV1(defaultPath)
			if v2Code != defaultCode {
				t.Fatalf(
					"exit codes differ: v2=%d default=%d",
					v2Code,
					defaultCode,
				)
			}
		})
	}
}

// buildDefaultLaneSourceV1 compiles one program on the default lane -- stack
// lowering, regions and the small heap -- so a shape can be compared against
// the canonical release lane that this slice widened.
func buildDefaultLaneSourceV1(
	t *testing.T,
	name, source string,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, name+".tetra")
	binaryPath := filepath.Join(dir, name)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	)
	return binaryPath, err
}

// aggregateExitCodeV1 runs a built program and reports the exit status a shell
// would see. A signal is reported as 128+signal, the way a shell reports it, so
// a segfault on one lane never reads as an ordinary non-zero exit.
func aggregateExitCodeV1(binaryPath string) int {
	err := exec.Command(binaryPath).Run()
	if err == nil {
		return 0
	}
	exitErr, isExit := err.(*exec.ExitError)
	if !isExit {
		return -1
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok {
		return exitErr.ExitCode()
	}
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return status.ExitStatus()
}

// The counting producer: lib.core.collections.hash_map_from_slices is this
// pass-through with a loop that counts its source in front of it. Iterating a
// source reads it and cannot move it, so the sources are still the frame's to
// hand over when the literal takes them.
const aggregateCountingProducerSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + 1
    return Box(words: words, count: count)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    words[1] = 22
    let box: Box = pack(words)
    return box.words[0] + box.words[1] + box.count - 46
`

// End to end: the caller allocates and writes, the producer counts and packs,
// and the caller reads its own bytes back plus the count the loop produced.
func TestAggregateCountingProducerRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer",
		aggregateCountingProducerSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func TestAggregateCountingProducerValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		aggregateCountingProducerSourceV1,
		"- 46",
		"- 45",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million passes, each
// allocating 4096 bytes plus one -- 8.2 GB if nothing is freed -- with the
// counting loop reading one of the two sources on every pass. The second
// source is one byte long so the loop stays cheap; the point is that it reads
// a source at all.
func TestAggregateCountingProducerReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    words: []i32
    tags: []u8
    count: Int

func pack(words: []i32, tags: []u8) -> Box
uses mem:
    var count: Int = 0
    for tag in tags:
        count = count + 1
    return Box(words: words, tags: tags, count: count)

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var tags: []u8 = core.make_u8(1)
    words[0] = n
    let box: Box = pack(words, tags)
    return box.words[0] + box.count - 1

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step(1)
        i = i + 1
    return total - 2000000
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"aggregate-counting-producer-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 counted hand-offs under a 4 GB cap: %v\n%s",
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

// The eighteenth slice: a call moves an argument only when the callee's
// parameter says `consume`. Everything below follows from that one fact.
//
// `pack` does not consume `words`, so the owner is still this frame's after
// the hand-off and may be read, written and handed over a second time. The two
// structs that come back name one allocation between them, and the frame still
// holds the single release for it. `word_at` is the other half: a frame that
// receives an aggregate by value and only reads it -- the shape the
// seventeenth slice cleared, which until now nothing could call, because every
// admitted caller shape refused to pass an aggregate anywhere.
const nonConsumingHandOffSourceV1 = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func word_at(box: Box, index: Int) -> i32:
    return box.words[index]

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 20
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + words[0] + word_at(second, 0) + second.count - 62
`

// End to end: three readings of one allocation -- through the first struct,
// through the still-live owner, and through a reader frame handed the second
// struct -- plus the count that reader's caller kept.
func TestNonConsumingHandOffRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off",
		nonConsumingHandOffSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong bytes would change it.
func TestNonConsumingHandOffValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		nonConsumingHandOffSourceV1,
		"- 62",
		"- 61",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"non-consuming-hand-off-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong total still exited zero")
	}
}

// Exit status cannot tell a release from a double free, and neither can tell
// either from a leak. Two million passes, each allocating 4096 bytes and
// handing that one allocation to two calls -- 8.2 GB if nothing is freed, and
// a crash if the second hand-off made a second claim on it.
func TestNonConsumingHandOffReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Box:
    words: []i32
    count: Int

func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func total(box: Box) -> Int:
    return box.count

func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    words[0] = n
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + words[0] + total(second) + second.count - 6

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
		"non-consuming-hand-off-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 double hand-offs under a 4 GB cap: %v\n%s",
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

// lib.core.text.buffer_init: the transferred parameter fills the owned field
// and its length fills a scalar one beside it.
//
//	func buffer_init(storage: []u8) -> TextBuffer:
//	    return TextBuffer(bytes: storage, len: 0, capacity: storage.len)
//
// The read copies an i32 out of the slice header. It aliases nothing, so the
// parameter still has exactly one claim-carrying use -- the field it fills --
// and the caller is still the one frame holding the release.
const transferredLengthSourceV1 = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

func buffer_init(storage: []u8) -> Buffer:
    return Buffer(bytes: storage, len: 0, capacity: storage.len)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(8)
    raw[0] = 34
    let buf: Buffer = buffer_init(raw)
    return buf.bytes[0] + buf.capacity - 42
`

// End to end: the caller allocates, the transfer frame reads the length and
// packs, and the caller reads both the byte it wrote and the length it never
// passed in.
func TestTransferredLengthRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length",
		transferredLengthSourceV1,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// The exit code above is only evidence if the wrong length would change it.
func TestTransferredLengthValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	wrong := strings.Replace(
		transferredLengthSourceV1,
		"core.make_u8(8)",
		"core.make_u8(9)",
		1,
	)
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length-wrong",
		wrong,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := exec.Command(binaryPath).Run(); err == nil {
		t.Fatal("a wrong capacity still exited zero")
	}
}

// Exit status cannot tell a release from a leak. Two million transfers of a
// 4 KB allocation -- 8.2 GB if none of them is freed -- under an
// address-space cap well below that, with the reference build proving the cap
// binds.
func TestTransferredLengthReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Buffer:
    bytes: []u8
    len: Int
    capacity: Int

func buffer_init(storage: []u8) -> Buffer:
    return Buffer(bytes: storage, len: 0, capacity: storage.len)

func step() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4096)
    raw[0] = 42
    let buf: Buffer = buffer_init(raw)
    return buf.bytes[0] + buf.capacity - 4138

func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 2000000:
        total = total + step()
        i = i + 1
    return total
`
	binaryPath, err := buildBlockLocalSource(
		t,
		"transferred-length-soak",
		source,
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// The measurement below is `wait4` rusage, and a forked child's Maxrss
	// includes the pages its parent had resident. Compiling the program
	// above leaves some of those behind, so hand them back before forking.
	debug.FreeOSMemory()
	capped := exec.Command("sh", "-c", "ulimit -v 4000000; exec "+binaryPath)
	output, runErr := capped.CombinedOutput()
	if runErr != nil {
		t.Fatalf(
			"2000000 transfers of 4096 bytes under a 4 GB cap: %v\n%s",
			runErr,
			output,
		)
	}
	usage, ok := capped.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("no rusage for the capped run")
	}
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
