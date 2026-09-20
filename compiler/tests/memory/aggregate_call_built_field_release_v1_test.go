package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

// An owned allocation slice reaches an aggregate field two ways: through a local
// that already holds it, or straight from the allocation call in the literal.
// Only the first shape used to compile; the second was quarantined as an
// aggregate transfer even though the allocation is born, released and proved in
// exactly the same place. These tests pin the second shape: that it builds, that
// it answers correctly, that it actually frees, that the release plan's owner
// token survives lowering, and that the shapes next to it stay rejected.
const aggregateCallBuiltTypesV1 = `
struct Box:
    data: []u8

struct Pair:
    first: []u8
    second: []u8

struct Mixed:
    bytes: []u8
    count: Int

struct Nest:
    inner: Box

`

func buildAggregateCallBuiltProgramV1(
	t *testing.T,
	source string,
) (string, error) {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "call-built.tetra")
	binaryPath := filepath.Join(dir, "call-built")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	)
	if err != nil {
		return "", err
	}
	return binaryPath, nil
}

// core.make_u8 hands back zeroed bytes, so every program below returns a value
// it computes from the field it allocated. Exit status 0 then means the field
// really was readable through the aggregate, not merely that nothing crashed.
func TestAggregateCallBuiltOwnedFieldBuildsAndRunsV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, body := range map[string]string{
		"drop-the-call-built-field": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data[0] * 100 + b.data[15] * 10 + b.data.len\n" +
			"    drop(b.data)\n" +
			"    return got - 16\n",
		"read-the-call-built-field-and-leave-it-to-cleanup": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data[0] * 100 + b.data.len\n" +
			"    return got - 16\n",
		"whole-aggregate-drop-of-a-call-built-field": "" +
			"    let b: Box = Box(data: core.make_u8(32))\n" +
			"    let got: Int = b.data[0] * 100 + b.data.len\n" +
			"    drop(b)\n" +
			"    return got - 32\n",
		"one-field-from-a-call-one-from-a-local": "" +
			"    let held: []u8 = core.make_u8(5)\n" +
			"    let p: Pair = Pair(first: core.make_u8(8), second: held)\n" +
			"    let got: Int = p.first.len * 100 + p.second.len\n" +
			"    drop(p.first)\n" +
			"    drop(p.second)\n" +
			"    return got - 805\n",
		"call-built-field-beside-a-scalar-field": "" +
			"    let m: Mixed = Mixed(bytes: core.make_u8(12), count: 7)\n" +
			"    let got: Int = m.bytes.len * 10 + m.count\n" +
			"    drop(m.bytes)\n" +
			"    return got - 127\n",
		"mutable-aggregate-with-a-call-built-field": "" +
			"    var b: Box = Box(data: core.make_u8(16))\n" +
			"    let got: Int = b.data.len\n" +
			"    drop(b.data)\n" +
			"    return got - 16\n",
		"two-aggregates-each-with-its-own-call-built-field": "" +
			"    let a: Box = Box(data: core.make_u8(16))\n" +
			"    let b: Box = Box(data: core.make_u8(24))\n" +
			"    let got: Int = a.data.len + b.data.len\n" +
			"    drop(a.data)\n" +
			"    drop(b.data)\n" +
			"    return got - 40\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, head+body)
			if err != nil {
				t.Fatalf("build: %v\nsource:\n%s", err, head+body)
			}
			output, runErr := exec.Command(binaryPath).CombinedOutput()
			if runErr != nil {
				t.Fatalf("native run: %v\n%s", runErr, output)
			}
			if len(output) != 0 {
				t.Fatalf("unexpected runtime output: %s", output)
			}
		})
	}
}

// The assertion above is only worth having if a wrong answer fails it. This is
// the same program with the expected length changed, so a green run of the test
// above cannot be a program that exits 0 no matter what it read.
func TestAggregateCallBuiltOwnedFieldValueAssertionIsLiveV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source := aggregateCallBuiltTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let b: Box = Box(data: core.make_u8(16))\n" +
		"    let got: Int = b.data[0] * 100 + b.data[15] * 10 + b.data.len\n" +
		"    drop(b.data)\n" +
		"    return got - 9\n"
	binaryPath, err := buildAggregateCallBuiltProgramV1(t, source)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr == nil {
		t.Fatalf("deliberately wrong expectation still exited 0\n%s", output)
	}
}

// aggregateCallBuiltRoundsV1 writes a straight-line program that moves `rounds`
// pairs of 100 MB allocations into aggregates, each field built straight from
// its allocation call. `release` says how each round closes them.
func aggregateCallBuiltRoundsV1(rounds int, release string) string {
	var body strings.Builder
	body.WriteString(aggregateCallBuiltTypesV1)
	body.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for round := 1; round <= rounds; round++ {
		fmt.Fprintf(&body, "    let held%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(
			&body,
			"    let p%d: Pair = Pair(first: core.make_u8(100000000), "+
				"second: held%d)\n",
			round, round,
		)
		switch release {
		case "fields":
			fmt.Fprintf(&body, "    drop(p%d.first)\n    drop(p%d.second)\n", round, round)
		case "whole":
			fmt.Fprintf(&body, "    drop(p%d)\n", round)
		default:
			fmt.Fprintf(
				&body,
				"    let live%d: Int = p%d.first.len + p%d.second.len\n",
				round, round, round,
			)
		}
	}
	body.WriteString("    return 0\n")
	return body.String()
}

// Compiling is not releasing. The call-built field has to hand the allocation
// back at the drop, so the program is run with its address space capped below
// what the same program needs when nothing is released; the reference build
// proves the cap binds before any conclusion is drawn from the other arms.
func TestAggregateCallBuiltOwnedFieldReleasesNativelyV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const rounds = 8
	const addressSpaceKB = 1000000
	leakingSource := aggregateCallBuiltRoundsV1(rounds, "none")
	leaking, err := buildAggregateCallBuiltProgramV1(t, leakingSource)
	if err != nil {
		t.Fatalf("build retaining reference: %v", err)
	}
	if err := runUnderAddressSpaceLimitV1(leaking, addressSpaceKB); err == nil {
		t.Skipf(
			"address space cap %d KB does not bind: %d retained rounds still fit",
			addressSpaceKB,
			rounds,
		)
	}
	for _, release := range []string{"fields", "whole"} {
		t.Run(release, func(t *testing.T) {
			source := aggregateCallBuiltRoundsV1(rounds, release)
			releasing, err := buildAggregateCallBuiltProgramV1(t, source)
			if err != nil {
				t.Fatalf("build releasing arm: %v", err)
			}
			if err := runUnderAddressSpaceLimitV1(releasing, addressSpaceKB); err != nil {
				t.Fatalf(
					"drop by %s did not release: %v (%d rounds under %d KB)",
					release,
					err,
					rounds,
					addressSpaceKB,
				)
			}
		})
	}
}

// The island slice tracker and the canonical release plan deliberately share one
// local for an owned allocation's owner token. Once a release binding is anchored
// at a dotted path the statement that binds the aggregate sweeps the subtree the
// plan has just written, and zeroing the shared local there hands the runtime a
// token the plan never wrote: MEMRT2003 at run time instead of a diagnostic at
// compile time. These shapes all reach that sweep, so a regression shows up here
// as a fatal runtime exit rather than as a build failure.
func TestAggregateCallBuiltOwnedFieldKeepsThePlanOwnerTokenV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, body := range map[string]string{
		"let-binds-the-aggregate-the-plan-just-wrote": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b.data)\n    return 0\n",
		"var-binds-the-aggregate-the-plan-just-wrote": "" +
			"    var b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b.data)\n    return 0\n",
		"whole-drop-after-the-sweep": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(b)\n    return 0\n",
		"cleanup-releases-after-the-sweep": "" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    return b.data.len - 16\n",
		"two-swept-subtrees-in-a-row": "" +
			"    let a: Box = Box(data: core.make_u8(16))\n" +
			"    let b: Box = Box(data: core.make_u8(16))\n" +
			"    drop(a.data)\n    drop(b.data)\n    return 0\n",
		"a-second-owned-field-swept-by-the-same-bind": "" +
			"    let held: []u8 = core.make_u8(9)\n" +
			"    let p: Pair = Pair(first: core.make_u8(8), second: held)\n" +
			"    drop(p.first)\n    drop(p.second)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, head+body)
			if err != nil {
				t.Fatalf("build: %v\nsource:\n%s", err, head+body)
			}
			output, runErr := exec.Command(binaryPath).CombinedOutput()
			text := string(output)
			if strings.Contains(text, "MEMRT2003") ||
				strings.Contains(text, "zero_or_malformed_token") {
				t.Fatalf("release plan owner token was clobbered: %v\n%s", runErr, text)
			}
			if runErr != nil {
				t.Fatalf("native run: %v\n%s", runErr, text)
			}
		})
	}
}

// Lifting the quarantine for one construction shape must not lift it for the
// neighbours. Each program here has to be refused, and refused by the marker
// named beside it: a different marker means the rejection moved to another
// stage, and an internal consistency error means the semantic predicate and the
// later stages stopped agreeing about the same program.
func TestAggregateCallBuiltOwnedFieldNegativesStayRejectedV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const quarantine = "release lifecycle unsupported: aggregate transfer"
	head := aggregateCallBuiltTypesV1 + "func main() -> Int\nuses alloc, mem:\n"
	for name, negative := range map[string]struct {
		source string
		marker string
	}{
		"whole-drop-of-a-nested-aggregate": {
			source: head +
				"    let n: Nest = Nest(inner: Box(data: core.make_u8(16)))\n" +
				"    drop(n)\n    return 0\n",
			marker: "drop expects an owned value",
		},
		"field-reassigned-after-construction": {
			source: head +
				"    var b: Box = Box(data: core.make_u8(16))\n" +
				"    b.data = core.make_u8(32)\n" +
				"    drop(b.data)\n    return 0\n",
			marker: quarantine,
		},
		"the-call-built-field-dropped-twice": {
			source: head +
				"    let b: Box = Box(data: core.make_u8(16))\n" +
				"    drop(b.data)\n    drop(b.data)\n    return 0\n",
			marker: "cannot use consumed value",
		},
		"borrowed-parameter-dropped": {
			source: aggregateCallBuiltTypesV1 +
				"func sink(d: []u8) -> Int\nuses mem:\n" +
				"    drop(d)\n    return 0\n\n" +
				"func main() -> Int\nuses alloc, mem:\n" +
				"    let d: []u8 = core.make_u8(16)\n" +
				"    return sink(d)\n",
			marker: "drop requires owned allocation authority",
		},
		"two-owned-fields-born-in-the-same-literal": {
			source: head +
				"    let p: Pair = Pair(first: core.make_u8(8), " +
				"second: core.make_u8(9))\n" +
				"    drop(p.first)\n    drop(p.second)\n    return 0\n",
			marker: quarantine,
		},
		"field-built-from-an-opaque-call": {
			source: aggregateCallBuiltTypesV1 +
				"func mk() -> []u8\nuses alloc, mem:\n" +
				"    return core.make_u8(16)\n\n" +
				"func main() -> Int\nuses alloc, mem:\n" +
				"    let b: Box = Box(data: mk())\n" +
				"    drop(b.data)\n    return 0\n",
			marker: quarantine,
		},
		"field-dropped-then-the-whole-aggregate": {
			source: head +
				"    let b: Box = Box(data: core.make_u8(16))\n" +
				"    drop(b.data)\n    drop(b)\n    return 0\n",
			marker: "cannot use consumed value",
		},
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath, err := buildAggregateCallBuiltProgramV1(t, negative.source)
			if err == nil {
				output, _ := exec.Command(binaryPath).CombinedOutput()
				t.Fatalf("expected rejection, built instead\n%s", output)
			}
			text := err.Error()
			if !strings.Contains(text, negative.marker) {
				t.Fatalf("want marker %q, got: %v", negative.marker, err)
			}
			for _, internal := range []string{
				"panic",
				"goroutine",
				"runtime error",
				"internal error",
				"maps to",
			} {
				if strings.Contains(text, internal) {
					t.Fatalf("rejection is an internal consistency failure: %v", err)
				}
			}
		})
	}
}
