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

const aggregateReleaseTypesV1 = `
struct Pair:
    first: []u8
    second: []u8

struct Trio:
    a: []u8
    b: []u8
    c: []u8

struct Mixed:
    bytes: []u8
    count: Int

struct Nest:
    inner: Pair
    tail: []u8

`

// aggregateReleaseRoundsV1 builds a straight-line program that moves two fresh
// allocations into an aggregate once per round. `release` says how the round
// closes it: through each field, through the whole aggregate, or not at all, so
// the programs differ only in whether and how the releases happen.
func aggregateReleaseRoundsV1(rounds int, release string) string {
	var body strings.Builder
	body.WriteString(aggregateReleaseTypesV1)
	body.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for round := 1; round <= rounds; round++ {
		fmt.Fprintf(&body, "    let a%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(&body, "    let b%d: []u8 = core.make_u8(100000000)\n", round)
		fmt.Fprintf(
			&body,
			"    let p%d: Pair = Pair(first: a%d, second: b%d)\n",
			round, round, round,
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

func buildAggregateReleaseProgramV1(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "aggregate-release.tetra")
	binaryPath := filepath.Join(dir, "aggregate-release")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v\nsource:\n%s", err, source)
	}
	return binaryPath
}

// runUnderAddressSpaceLimitV1 runs a binary with the address space capped, so a
// program that never releases runs out of room where the same program with its
// releases does not.
func runUnderAddressSpaceLimitV1(binaryPath string, kilobytes int) error {
	return exec.Command(
		"sh",
		"-c",
		fmt.Sprintf("ulimit -v %d; exec %s", kilobytes, binaryPath),
	).Run()
}

// An allocation moved into an aggregate field must still be released when the
// field is dropped. Exit status alone cannot tell a release from a leak, so the
// program is run with its address space capped below what the same program
// needs when nothing is released: the reference build proves the cap binds.
func TestAggregateOwnedSliceDropReleasesNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const rounds = 8
	const addressSpaceKB = 1000000
	leaking := buildAggregateReleaseProgramV1(
		t,
		aggregateReleaseRoundsV1(rounds, "none"),
	)
	if err := runUnderAddressSpaceLimitV1(leaking, addressSpaceKB); err == nil {
		t.Skipf(
			"address space cap %d KB does not bind: %d retained rounds still fit",
			addressSpaceKB,
			rounds,
		)
	}
	for _, release := range []string{"fields", "whole"} {
		t.Run(release, func(t *testing.T) {
			releasing := buildAggregateReleaseProgramV1(
				t,
				aggregateReleaseRoundsV1(rounds, release),
			)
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

// The canonical aggregate release shape must also produce the right answers,
// not merely free memory: a field that was not dropped stays readable and the
// cleanup frame still owns it.
func TestAggregateOwnedSliceReleaseShapesRunNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateReleaseTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let first: []u8 = core.make_u8(19)\n" +
		"    let second: []u8 = core.make_u8(37)\n"
	for name, tail := range map[string]string{
		"drop-both-fields": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"drop-fields-in-reverse": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.second)\n    drop(pair.first)\n    return 0\n",
		"drop-one-field-cleanup-the-other": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    return pair.second.len - 37\n",
		"drop-through-the-source-local": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(first)\n    drop(pair.second)\n    return 0\n",
		"cleanup-owns-every-field": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    return pair.first.len + pair.second.len - 56\n",
		"two-aggregates-share-both-sources": "    let a: Pair = Pair(first: first, second: second)\n" +
			"    let b: Pair = Pair(first: first, second: second)\n" +
			"    drop(a.first)\n    drop(b.second)\n" +
			"    return 0\n",
		"mutable-aggregate-without-a-write": "    var pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"whole-aggregate-drop": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    drop(pair)\n    return 0\n",
		"whole-aggregate-drop-of-a-mutable-local": "    var pair: Pair = " +
			"Pair(first: first, second: second)\n" +
			"    drop(pair)\n    return 0\n",
		"whole-drop-leaves-the-other-aggregate-to-cleanup": "    let a: Pair = " +
			"Pair(first: first, second: second)\n" +
			"    let b: Pair = Pair(first: first, second: second)\n" +
			"    drop(a)\n    return 0\n",
		"whole-drop-of-a-partly-scalar-aggregate": "    let box: Mixed = " +
			"Mixed(bytes: first, count: 7)\n" +
			"    drop(box)\n    return second.len - 37\n",
		"whole-drop-of-three-fields": "    let third: []u8 = core.make_u8(5)\n" +
			"    let trio: Trio = Trio(a: first, b: second, c: third)\n" +
			"    drop(trio)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			binaryPath := buildAggregateReleaseProgramV1(t, head+tail)
			if output, err := exec.Command(binaryPath).CombinedOutput(); err != nil {
				t.Fatalf("native run: %v\n%s", err, output)
			}
		})
	}
}

// The semantic predicate that lifts the aggregate transfer quarantine is a
// syntactic approximation of what lowering can plan, so the two can disagree at
// the boundary. One disagreement is benign: the predicate declines and the
// function keeps the documented `release lifecycle unsupported` quarantine. The
// other is a compiler defect: the predicate lifts the quarantine and a later
// stage rejects the same function with an internal consistency error. This test
// admits the first and fails on the second.
func TestAggregateOwnedSliceReleaseBoundaryShapesNeverDisagree(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	head := aggregateReleaseTypesV1 +
		"func main() -> Int\nuses alloc, mem:\n" +
		"    let first: []u8 = core.make_u8(19)\n" +
		"    let second: []u8 = core.make_u8(37)\n"
	for name, tail := range map[string]string{
		"whole-drop-of-a-nested-aggregate": "    let tail: []u8 = core.make_u8(5)\n" +
			"    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let nest: Nest = Nest(inner: pair, tail: tail)\n" +
			"    drop(nest)\n    return 0\n",
		"field-written-after-construction": "    var pair: Pair = Pair(first: first, second: second)\n" +
			"    pair.first = core.make_u8(11)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"field-built-from-a-call": "    let pair: Pair = " +
			"Pair(first: core.make_u8(19), second: second)\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"nested-aggregate": "    let tail: []u8 = core.make_u8(5)\n" +
			"    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let nest: Nest = Nest(inner: pair, tail: tail)\n" +
			"    drop(nest.tail)\n    return 0\n",
		"aggregate-moved-into-an-option": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    let maybe: Pair? = pair\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"branch-around-the-drops": "    let pair: Pair = Pair(first: first, second: second)\n" +
			"    if first.len > 0:\n" +
			"        drop(pair.first)\n        drop(pair.second)\n        return 0\n" +
			"    drop(pair.first)\n    drop(pair.second)\n    return 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "boundary.tetra")
			binaryPath := filepath.Join(dir, "boundary")
			if err := os.WriteFile(sourcePath, []byte(head+tail), 0o644); err != nil {
				t.Fatalf("write source: %v", err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				binaryPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil {
				if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
					t.Fatalf("native run: %v\n%s", runErr, output)
				}
				return
			}
			if !strings.Contains(err.Error(), "release lifecycle unsupported") {
				t.Fatalf("want documented quarantine or a build, got: %v", err)
			}
		})
	}
}
