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
	"tetra_language/compiler/internal/plir"
)

// An owned allocation born and dropped inside one loop iteration returns its
// binding to the absent state on every backedge, so the canonical release
// lowering must admit it even though the function is not straight line. The
// loop allocates far more than the process can hold at once: a release that
// did not happen would exhaust the allocator instead of exiting zero.
func TestLoopLocalOwnedAllocationDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "loop-local-owned-drop.tetra")
	binaryPath := filepath.Join(dir, "loop-local-owned-drop")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 200000:
        let bytes: []u8 = core.make_u8(4096)
        drop(bytes)
        index = index + 1
    return index - 200000
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(loop-local owned drop): %v", err)
	}
	if output, err := exec.Command(binaryPath).CombinedOutput(); err != nil {
		t.Fatalf("native loop-local owned allocation/drop: %v\n%s", err, output)
	}
}

// The semantic predicate that lifts the control-flow release quarantine is a
// syntactic approximation of the PLIR loop proof, so the two can disagree on a
// shape at the boundary. One disagreement is benign: the predicate declines and
// the function keeps the documented `release lifecycle unsupported` quarantine.
// The other is a compiler defect: the predicate lifts the quarantine and the
// PLIR proof then rejects the same function, which surfaces as an internal
// consistency error. This test admits the first and fails on the second.
func TestLoopLocalReleaseBoundaryShapesNeverDisagree(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cases := []struct {
		name   string
		source string
	}{
		{
			name: "compound_loop_condition",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64 && index >= 0:
        let bytes: []u8 = core.make_u8(16)
        drop(bytes)
        index = index + 1
    return index - 64
`,
		},
		{
			name: "two_owners_one_body",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64:
        let first: []u8 = core.make_u8(16)
        let second: []u8 = core.make_u8(32)
        drop(first)
        drop(second)
        index = index + 1
    return index - 64
`,
		},
		{
			name: "non_owning_statement_between_birth_and_drop",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64:
        let bytes: []u8 = core.make_u8(16)
        let step: Int = index + 1
        drop(bytes)
        index = step
    return index - 64
`,
		},
		{
			name: "branch_inside_body",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 64:
        if index > 32:
            index = index + 1
        else:
            index = index + 1
        let bytes: []u8 = core.make_u8(16)
        drop(bytes)
    return index - 64
`,
		},
		{
			name: "owner_outside_loop",
			source: `
func main() -> Int
uses alloc, mem:
    let outer: []u8 = core.make_u8(16)
    var index: Int = 0
    while index < 64:
        index = index + 1
    drop(outer)
    return index - 64
`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "loop-shape.tetra")
			binaryPath := filepath.Join(dir, "loop-shape")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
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
					t.Fatalf("native loop shape: %v\n%s", runErr, output)
				}
				return
			}
			if !strings.Contains(err.Error(), "release lifecycle unsupported") {
				t.Fatalf(
					"shape neither built nor kept its quarantine: %v",
					err,
				)
			}
			t.Logf("quarantined as expected: %v", err)
		})
	}
}

// The loop proof judges only the operations that mention the owner, so nothing
// in it rules out an operation between the birth and the drop that leaves the
// loop body and skips the release. The only Tetra statement that can do so is a
// call to a throwing function, which the language requires to be marked `try`.
//
// The two programs below differ in exactly one token: the call in the window is
// `try mayThrow(index)` in one and `touch(index)` in the other. Everything else
// -- the throwing signature on `work`, the `catch` in `main`, the allocation,
// the element access, the drop -- is identical, so the non-throwing half proves
// the quarantine on the throwing half is about unwinding and nothing else.
//
// The caller catches and keeps running, so admitting the throwing half would be
// a real, observable leak. This test is that boundary: widen the loop proof to
// admit calls in the window and it fails, and whoever widens it has to answer
// for unwinding first.
func TestLoopLocalThrowingCallInsideTheWindowStaysQuarantined(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	// %s is the call that sits between the birth and the drop, and the return
	// adjustment that makes a successful run exit zero.
	const template = `
enum Boom:
    case bad

func mayThrow(x: Int) -> Int throws Boom:
    if x > 1:
        throw Boom.bad
    return x

func touch(x: Int) -> Int:
    return x

func work() -> Int throws Boom
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(4096)
        a[0] = 1
        var k: Int = %s
        total = total + k + a[0]
        drop(a)
        index = index + 1
    return total

func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var round: Int = 0
    while round < 4:
        let r: Int = catch work():
        case Boom.bad:
            1
        total = total + r
        round = round + 1
    return total - %d
`
	buildWindowCall := func(t *testing.T, name, call string, adjust int) error {
		t.Helper()
		dir := t.TempDir()
		sourcePath := filepath.Join(dir, name+".tetra")
		binaryPath := filepath.Join(dir, name)
		source := fmt.Sprintf(template, call, adjust)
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
			return err
		}
		if output, runErr := exec.Command(binaryPath).CombinedOutput(); runErr != nil {
			t.Fatalf("%s did not run clean: %v\n%s", name, runErr, output)
		}
		return nil
	}
	// The control. Four rounds of four iterations each add index plus the byte
	// read back, so a clean run exits zero and proves the shape is otherwise
	// fully supported.
	if err := buildWindowCall(t, "inert-window-call", "touch(index)", 40); err != nil {
		t.Fatalf("the non-throwing control was refused, so the differential proves nothing: %v", err)
	}
	err := buildWindowCall(t, "throwing-window-call", "try mayThrow(index)", 0)
	if err == nil {
		t.Fatal("a throwing call between birth and drop built, so every unwind leaks")
	}
	message := err.Error()
	if !strings.Contains(message, "release lifecycle unsupported") {
		t.Fatalf("shape was refused for the wrong reason: %v", err)
	}
	// A predicate wider than the proof behind it refuses through an internal
	// consistency error instead of this diagnostic, which is a defect of its
	// own even when the refusal is correct.
	for _, internal := range []string{"lacks semantic quarantine", "plir verifier:"} {
		if strings.Contains(message, internal) {
			t.Fatalf("shape reached an internal error %q: %v", internal, err)
		}
	}
}

// An owned allocation that is written and read between its birth and its drop
// is the ordinary reason to allocate at all. The PLIR loop proof once demanded
// that the owner value reach no operation but its own produce and drop, which
// proved "never used" rather than "never escapes" and rejected this shape even
// though the semantic loop predicate sanctioned it. The program below both
// builds and returns zero: four iterations each store 7 and read it back, so a
// non-zero exit means the read did not observe the write.
func TestLoopLocalOwnedAllocationReadThenDropRunsNatively(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "loop-local-read-drop.tetra")
	binaryPath := filepath.Join(dir, "loop-local-read-drop")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 28
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(loop-local read/drop): %v", err)
	}
	if output, err := exec.Command(binaryPath).CombinedOutput(); err != nil {
		t.Fatalf("native loop-local read then drop: %v\n%s", err, output)
	}
}

// The read does not keep the buffer alive past the drop. This loop allocates
// four kilobytes two hundred thousand times and reads each buffer before
// releasing it; a release that did not happen, or happened once per two
// allocations, would grow the process without bound instead of exiting zero.
func TestLoopLocalOwnedAllocationReadThenDropDoesNotLeak(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "loop-local-read-drop-many.tetra")
	binaryPath := filepath.Join(dir, "loop-local-read-drop-many")
	source := []byte(`
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 200000:
        var a: []u8 = core.make_u8(4096)
        a[0] = 1
        total = total + a[0]
        drop(a)
        index = index + 1
    return total - 200000
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(loop-local read/drop many): %v", err)
	}
	if output, err := exec.Command(binaryPath).CombinedOutput(); err != nil {
		t.Fatalf("native loop-local read then drop at scale: %v\n%s", err, output)
	}
}

// Widening the birth-to-drop window admits element reads and writes and nothing
// else. Each shape below hands the owner itself to something that can hold it
// past the drop, or touches it outside the window, and must stay rejected.
//
// The assertion is deliberately two-sided. A rejection is required, and the
// diagnostic must not be the PLIR escape error: that error means the semantic
// predicate lifted the release quarantine from a function the verifier then
// refused, which is the internal inconsistency this lane exists to prevent.
func TestLoopLocalOwnedAllocationEscapeShapesStayRejected(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cases := []struct {
		name   string
		source string
	}{
		{
			name: "owner_passed_to_callee_inside_loop",
			source: `
func sink(b: []u8) -> Int:
    return b[0]

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        total = total + sink(a)
        drop(a)
        index = index + 1
    return total - 28
`,
		},
		{
			name: "owner_assigned_to_local_outside_loop",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var keep: []u8 = core.make_u8(1)
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        keep = a
        drop(a)
        index = index + 1
    drop(keep)
    return 0
`,
		},
		{
			name: "owner_used_after_drop_in_same_iteration",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        drop(a)
        total = total + a[0]
        index = index + 1
    return total - 28
`,
		},
		{
			name: "owner_dropped_twice_in_same_iteration",
			source: `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        total = total + a[0]
        drop(a)
        drop(a)
        index = index + 1
    return total - 28
`,
		},
		{
			name: "owner_captured_by_aggregate_inside_loop",
			source: `
struct Box:
    data: []u8

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        var box: Box = Box{data: a}
        drop(a)
        index = index + 1
    return index - 4
`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "loop-escape.tetra")
			binaryPath := filepath.Join(dir, "loop-escape")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatalf("write source: %v", err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				binaryPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil {
				t.Fatalf("owner escape shape built instead of being rejected")
			}
			if strings.Contains(err.Error(), "loop owner value") {
				t.Fatalf(
					"semantic predicate and PLIR proof disagree on this shape: %v",
					err,
				)
			}
			t.Logf("rejected as expected: %v", err)
		})
	}
}

// canonicalLoopOwnerProbeV1 builds the minimal canonical release loop the PLIR
// proof admits — entry, header, body, exit, one guard, one owner produced and
// dropped in the body — and splices the operations under test into the body.
//
// Driving the proof directly matters because the source checker rejects some of
// these shapes earlier, on its own move analysis. A test written only in Tetra
// would therefore never reach the verifier, and a later weakening of the
// verifier would go unnoticed.
func canonicalLoopOwnerProbeV1(
	typeName string,
	beforeProduce []plir.Operation,
	betweenProduceAndDrop []plir.Operation,
	afterDrop []plir.Operation,
	headerExtras []plir.Operation,
) plir.Function {
	const ownerValue = "alloc_intent:a"
	produce := plir.Operation{
		ID:      "op_produce",
		Kind:    plir.OpAllocIntent,
		Outputs: []string{ownerValue},
		ReleaseUses: []plir.ReleaseUseV1{{
			Role:      plir.ReleaseUseProduce,
			BindingID: "binding:probe:owner",
		}},
	}
	drop := plir.Operation{
		ID:     "op_drop",
		Kind:   plir.OpRelease,
		Inputs: []string{"a"},
		ReleaseUses: []plir.ReleaseUseV1{{
			Role:      plir.ReleaseUseDrop,
			BindingID: "binding:probe:owner",
		}},
	}
	bodyOps := make([]plir.Operation, 0, 8)
	bodyOps = append(bodyOps, beforeProduce...)
	bodyOps = append(bodyOps, produce)
	bodyOps = append(bodyOps, betweenProduceAndDrop...)
	bodyOps = append(bodyOps, drop)
	bodyOps = append(bodyOps, afterDrop...)

	headerOps := make([]plir.Operation, 0, 2)
	headerOps = append(headerOps, plir.Operation{
		ID:     "op_guard",
		Kind:   plir.OpGuard,
		Inputs: []string{"index < 4"},
	})
	headerOps = append(headerOps, headerExtras...)

	groups := []struct {
		block string
		ops   []plir.Operation
	}{
		{block: "entry", ops: []plir.Operation{{
			ID:      "op_entry",
			Kind:    plir.OpAssign,
			Inputs:  []string{"0"},
			Outputs: []string{"index"},
		}}},
		{block: "header", ops: headerOps},
		{block: "body", ops: bodyOps},
		{block: "after", ops: []plir.Operation{{
			ID:     "op_return",
			Kind:   plir.OpReturn,
			Inputs: []string{"index - 4"},
		}}},
	}
	ops := make([]plir.Operation, 0, 16)
	blockOps := map[string][]string{}
	for _, group := range groups {
		for _, op := range group.ops {
			op.Block = group.block
			blockOps[group.block] = append(blockOps[group.block], op.ID)
			ops = append(ops, op)
		}
	}
	return plir.Function{
		Name: "probe",
		Blocks: []plir.BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Succs: []string{"header"},
				Ops:   blockOps["entry"],
			},
			{
				ID:    "header",
				Kind:  "while_header",
				Preds: []string{"entry", "body"},
				Succs: []string{"body", "after"},
				Ops:   blockOps["header"],
			},
			{
				ID:    "body",
				Kind:  "while_body",
				Preds: []string{"header"},
				Succs: []string{"header"},
				Ops:   blockOps["body"],
			},
			{
				ID:    "after",
				Kind:  "while_after",
				Preds: []string{"header"},
				Ops:   blockOps["after"],
			},
		},
		Ops:    ops,
		Values: []plir.Value{{ID: ownerValue, Kind: plir.ValueAllocIntent}},
		ReleaseBindings: []plir.ReleaseBindingV1{{
			ID:       "binding:probe:owner",
			ValueID:  ownerValue,
			BirthID:  "op_produce:output:0",
			TypeName: typeName,
		}},
	}
}

func canonicalLoopProbeOpV1(
	id string,
	kind plir.OperationKind,
	inputs []string,
	outputs []string,
) plir.Operation {
	return plir.Operation{ID: id, Kind: kind, Inputs: inputs, Outputs: outputs}
}

// The PLIR loop proof must accept exactly the confined element accesses that
// the semantic loop predicate sanctions, and reject every other mention of the
// owner value. The allow-list is positive: an opcode nobody classified here is
// rejected, so adding one to PLIR cannot silently widen this proof.
func TestCanonicalLoopOwnerConfinementProofV1(t *testing.T) {
	const owner = "alloc_intent:a"
	cases := []struct {
		name    string
		fn      plir.Function
		proven  bool
		because string
	}{
		{
			name:    "no_use_between_produce_and_drop",
			fn:      canonicalLoopOwnerProbeV1("[]u8", nil, nil, nil, nil),
			proven:  true,
			because: "the shape that already worked must keep working",
		},
		{
			name: "element_load_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"a", "0"}, nil),
			}, nil, nil),
			proven:  true,
			because: "a load consumes the pointer and yields the element",
		},
		{
			name: "element_store_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexStore, []string{"a", "0"}, nil),
			}, nil, nil),
			proven:  true,
			because: "a store names the owner only as the destination base",
		},
		{
			name: "call_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpCall, []string{"a"}, []string{"local:r"}),
			}, nil, nil),
			because: "a callee may retain the owner",
		},
		{
			name: "aggregate_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpAggregate, []string{"a"}, []string{"box"}),
			}, nil, nil),
			because: "an aggregate holds the owner past the drop",
		},
		{
			name: "assign_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpAssign, []string{"a"}, []string{"keep"}),
			}, nil, nil),
			because: "a copy into another local outlives the iteration",
		},
		{
			name: "global_store_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpGlobalStore, []string{"a"}, []string{"g"}),
			}, nil, nil),
			because: "a global outlives every iteration",
		},
		{
			name: "print_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpPrint, []string{"a"}, nil),
			}, nil, nil),
			because: "handing the buffer to the runtime carries no retention proof",
		},
		{
			name: "slice_window_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpSliceWindow, []string{"a", "0"}, []string{"view:w"}),
			}, nil, nil),
			because: "a window derives an alias that can outlive the owner",
		},
		{
			name: "unsafe_boundary_between_produce_and_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpUnsafe, []string{"a", "0"}, nil),
			}, nil, nil),
			because: "an unsafe boundary is unconstrained by construction",
		},
		{
			name: "element_load_after_drop",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"a", "0"}, nil),
			}, nil),
			because: "a load after the drop reads released memory",
		},
		{
			name: "element_load_before_produce",
			fn: canonicalLoopOwnerProbeV1("[]u8", []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"a", "0"}, nil),
			}, nil, nil, nil),
			because: "a load before the produce reads the previous iteration's buffer",
		},
		{
			name: "element_load_in_header_block",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, nil, nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"a", "0"}, nil),
			}),
			because: "the header runs on an iteration where the owner is absent",
		},
		{
			name: "element_load_redefines_the_owner",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"a", "0"}, []string{owner}),
			}, nil, nil),
			because: "an operation that defines the owner value is a second birth",
		},
		{
			name: "owner_in_the_index_operand",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"buf", "a"}, nil),
			}, nil, nil),
			because: "only the element base reads through the owner",
		},
		{
			name: "element_access_with_an_unexpected_operand_count",
			fn: canonicalLoopOwnerProbeV1("[]u8", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexStore, []string{"a", "0", "a"}, nil),
			}, nil, nil),
			because: "an operand shape this proof did not classify must fail closed",
		},
		{
			name: "element_load_on_a_non_scalar_owner_type",
			fn: canonicalLoopOwnerProbeV1("raw.Allocation", nil, []plir.Operation{
				canonicalLoopProbeOpV1("op_use", plir.OpIndexLoad, []string{"a", "0"}, nil),
			}, nil, nil),
			because: "a load from a non-scalar owner can yield another owner",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := plir.ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1(test.fn)
			if got != test.proven {
				t.Fatalf(
					"canonical loop proof = %v, want %v: %s",
					got,
					test.proven,
					test.because,
				)
			}
		})
	}
}
