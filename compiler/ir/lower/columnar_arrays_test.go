package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func TestColumnarArraysInvalidateOnLayoutEscape(t *testing.T) {
	const source = `
module rows

struct Record:
    kind: u8
    coordinate: Int
    stamp: u64

repr(C) struct Wire:
    kind: u8
    stamp: u64
    next: u8

var data: [8]Record
var wire: [8]Wire

func read() -> Int:
    return data[0].coordinate + wire[1].kind as i32

pub func main() -> Int:
    ESCAPE
    return read()
`
	var previous *ProgramResult
	for _, tc := range []struct {
		name, escape string
		bytes        int
	}{
		{"private array", "", 104},
		{"array alias", "let alias = data", 128},
		{"alias removed", "", 104},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.ReplaceAll(source, "    ESCAPE\n", "    "+tc.escape+"\n")
			previous = lowerColumnarFixture(t, body, previous)
			read := findIRFunc(t, previous.Program, "rows.read")
			var got []int
			for _, ins := range read.Instrs {
				if ins.Kind == ir.IRStrLit && ins.BlobStorage == ir.IRBlobStorageMutableV1 {
					got = append(got, len(ins.Str))
				}
			}
			if len(got) != 2 || got[0] != tc.bytes || got[1] != 192 {
				t.Fatalf("array storage bytes = %v, want [%d 192]", got, tc.bytes)
			}
		})
	}
}

func TestColumnarScalarUpdateSkipsUnchangedFields(t *testing.T) {
	const source = `
module rows

struct Record:
    kind: u8
    x: Int
    y: Int
    stamp: u64

var data: [16]Record

func update(index: Int) -> Int:
    var row = data[index]
    row.x = row.x + 1
    row.y = row.x + 2
    data[index] = row
    return RESULT

pub func main() -> Int:
    return update(0)
`
	for _, tc := range []struct {
		name, result  string
		loads, stores int
	}{
		{"only changed fields", "0", 1, 2},
		{"row used afterward", "row.kind as i32", 4, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := lowerColumnarFixture(t, strings.ReplaceAll(source, "RESULT", tc.result), nil)
			update := findIRFunc(t, result.Program, "rows.update")
			loads := countInstrKind(update, ir.IRRawLoad)
			stores := countInstrKind(update, ir.IRRawStore)
			if loads != tc.loads || stores != tc.stores {
				t.Fatalf("field loads/stores = %d/%d, want %d/%d", loads, stores, tc.loads, tc.stores)
			}
		})
	}
}

func TestColumnVectorPrefixRequiresIndependentFullArrayUpdate(t *testing.T) {
	const source = `
module rows

REPRESENTATION struct Record:
    x: Int
    y: Int
    stamp: u64
    kind: u8

var data: [37]Record

func identity(value: Int) -> Int:
    return value

pub func main() -> Int:
    for i in RANGE:
        var row = data[i]
        row.x = row.x * 19 + row.y
        row.y = EXPRESSION
        data[i] = row
    return data[0].x
`
	for _, tc := range []struct {
		name, representation, interval, expression string
		vector                                     bool
	}{
		{"full update", "", "0..<data.len", "row.x ^ row.y", true},
		{"nonzero start", "", "1..<data.len", "row.x ^ row.y", false},
		{"shortened range", "", "0..<data.len - 1", "row.x ^ row.y", false},
		{"call", "", "0..<data.len", "identity(row.x)", false},
		{"checked division", "", "0..<data.len", "100 / row.x", false},
		{"locked layout", "repr(C)", "0..<data.len", "row.x ^ row.y", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.NewReplacer(
				"REPRESENTATION ", tc.representation+" ", "RANGE", tc.interval,
				"EXPRESSION", tc.expression,
			).Replace(source)
			result := lowerColumnarFixture(t, body, nil)
			main := findIRFunc(t, result.Program, "rows.main")
			want := 0
			if tc.vector {
				want = 1
			}
			if got := countInstrKind(main, ir.IRColumnVectorPrefix); got != want {
				t.Fatalf("vector prefix count = %d, want %d", got, want)
			}
			for _, ins := range main.Instrs {
				if ins.Kind != ir.IRColumnVectorPrefix {
					continue
				}
				loop := ins.ColumnVector
				if loop.Rows != 37 || len(loop.Columns) != 2 || len(loop.Stores) != 2 {
					t.Fatalf("expected two hot columns and 37 rows, got %+v", loop)
				}
				first, second := loop.Stores[0], loop.Stores[1]
				last := loop.Values[second.Value]
				if last.Op != ir.ColumnVectorXor || last.Left != first.Value {
					t.Fatalf("second assignment did not use first assignment: %+v", loop)
				}
			}
		})
	}
}

func TestCompactColumnStorageFollowsEveryWriter(t *testing.T) {
	const source = `module rows

struct Record:
    x: Int
    delta: Int
    bias: Int
    stamp: u64

var data: [37]Record

func fill(key: u32) -> void:
    for i in 0..<data.len:
        data[i] = Record(
            x: 7,
            delta: (key & 255u32) as i32 - 128,
            bias: (key & 65535u32) as i32,
            stamp: i as u64,
        )

func change(unknown: Int) -> void:
    EXTRA_WRITE
    for i in 0..<data.len:
        var row = data[i]
        row.x = row.x + row.delta + row.bias
        data[i] = row

pub func main() -> Int:
    fill(300u32)
    change(21)
    return data[36].x
`
	var previous *ProgramResult
	for _, tc := range []struct {
		name, store string
		want        []uint8
		bytes       int32
	}{
		{"copy preserves width", "data[0] = data[1]", []uint8{4, 1, 2}, 555},
		{"unknown widens one field", "data[0] = Record(x: 0, delta: unknown, bias: 900, stamp: 0u64)",
			[]uint8{4, 4, 2}, 666},
		{"literal expands signed range", "data[0] = Record(x: 0, delta: 150, bias: 0, stamp: 0u64)",
			[]uint8{4, 2, 2}, 592},
		{"copy restores compact layout", "data[0] = data[1]", []uint8{4, 1, 2}, 555},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(source, "EXTRA_WRITE", tc.store, 1)
			previous = lowerColumnarFixture(t, body, previous)
			fn := findIRFunc(t, previous.Program, "rows.change")
			for _, ins := range fn.Instrs {
				if ins.Kind != ir.IRColumnVectorPrefix {
					continue
				}
				loop := ins.ColumnVector
				if loop.Bytes != tc.bytes || len(loop.Columns) != len(tc.want) {
					t.Fatalf("unexpected vector layout: %+v", loop)
				}
				for i, width := range tc.want {
					if c := loop.Columns[i]; c.Width != width || c.Signed != (i != 2) {
						t.Fatalf("column %d = %+v; want width %d", i, c, width)
					}
				}
				return
			}
			t.Fatal("compact scalar loads did not retain the SIMD prefix")
		})
	}
}

func TestColumnarHotColdSelectionRequiresProjectedAccess(t *testing.T) {
	const source = `module rows

REPRstruct Record:
    x: Int
    y: Int
    a: u64
    b: u64
    c: u64
    d: u64
    e: u64
    f: u64
    g: u64

var data: [19]Record

func peek(row: Record) -> Int:
    return row.a as Int

pub func main() -> Int:
    var result = 0
    for i in 0..<data.len:
        result = result + data[i].x + ACCESS
    return result + data[17].b as Int
`
	for _, tc := range []struct {
		name, repr, access string
		coldStride         int
	}{
		{"projected", "", "data[i].y", 56},
		{"whole row in loop", "", "peek(data[i])", 8},
		{"locked", "repr(C) ", "data[i].y", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.NewReplacer("REPR", tc.repr, "ACCESS", tc.access).Replace(source)
			checked := checkColumnarFixture(t, body)
			layout, ok := collectColumnarArrays(checked, true)["rows"]["data"]
			if tc.coldStride == 0 {
				if ok {
					t.Fatal("locked array changed layout")
				}
				return
			}
			if !ok || layout.Bytes != 19*64 || layout.Columns[3].Stride != tc.coldStride {
				t.Fatalf("want cold field stride %d: %+v", tc.coldStride, layout)
			}
		})
	}
}

func checkColumnarFixture(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "rows.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func lowerColumnarFixture(t *testing.T, source string, previous *ProgramResult) *ProgramResult {
	t.Helper()
	return lowerLayoutFixture(t, source, Options{ColumnarArrayLowering: true}, previous)
}

func lowerLayoutFixture(
	t *testing.T, source string, opt Options, previous *ProgramResult,
) *ProgramResult {
	t.Helper()
	checked := checkColumnarFixture(t, source)
	state, err := memorypipeline.Build(
		checked, memorypipeline.Options{AllocPlan: allocationPlannerOptions(opt)},
	)
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, opt, previous, map[string]bool{"rows": true},
		map[string]bool{"rows.main": true},
	)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
