package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/sema/semantics"
)

func lowerProofProgram(t *testing.T, src string) *ir.IRProgram {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	out, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	return out
}

func lowerProofFileProgram(t *testing.T, src string) *ir.IRProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "p25/hash_table.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semantics.CheckOptions{RequireMain: true},
	)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	out, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	return out
}

func proofPLIRFileProgram(t *testing.T, src string) *plir.Program {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "p25/allocation.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semantics.CheckOptions{RequireMain: true},
	)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{AllocPlan: allocationPlannerOptions(Options{})},
	)
	if err != nil {
		t.Fatalf("memorypipeline.Build: %v", err)
	}
	if state.PLIR == nil {
		t.Fatalf("memorypipeline.Build returned nil PLIR")
	}
	return state.PLIR
}

func TestForSliceLoopUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    for x in xs:
        total = total + x
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf("sum still contains checked i32 index load: %#v", fn.Instrs)
	}
	var proofID string
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRIndexLoadI32Unchecked {
			proofID = instr.ProofID
			break
		}
	}
	if proofID == "" {
		t.Fatalf("sum missing proof-tagged unchecked i32 index load: %#v", fn.Instrs)
	}
}

func TestExternalIndexKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func get(xs: []i32, i: Int) -> Int
uses mem:
    return xs[i]

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return get(xs, 0)
`)
	fn := findIRFunc(t, prog, "get")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("get should keep one checked i32 index load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf("get unexpectedly contains unchecked i32 index load: %#v", fn.Instrs)
	}
}

func TestWhileLessThanLenUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf("sum still contains checked i32 index load: %#v", fn.Instrs)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"while unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileCompoundIncrementUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i += 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"compound increment while loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"compound increment unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileCommutedIncrementUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i = 1 + i
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"commuted increment while loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"commuted increment unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileConstStepOneIncrementUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    let step: Int = 1
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i = i + step
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"const step-one while loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"const step-one unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileNonUnitIncrementKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        total = total + xs[i]
        i = i + 2
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("non-unit increment should keep one checked load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf("non-unit increment unexpectedly removed bounds check: %#v", fn.Instrs)
	}
}

func TestWhileAliasLessThanLenUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    let ys: []i32 = xs
    var total = 0
    var i = 0
    while i < ys.len:
        total = total + ys[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"alias while loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"alias while unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileLessEqualLenMinusOneUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i <= xs.len - 1:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(0)
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"sum still contains checked i32 index load for <= len - 1 proof: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"while <= unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileNotEqualLenUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i != xs.len:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"while != len loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"while != len unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileStartEndAliasesUseProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    let start: Int = 0
    let end: Int = xs.len
    var total = 0
    var i = start
    while i < end:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"start/end alias while loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"start/end alias unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileViewEndAliasUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    let view: []i32 = xs.prefix(2)
    let end: Int = view.len
    var total = 0
    var i = 0
    while i < end:
        total = total + view[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"view end alias while loop still contains checked i32 index load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"view end alias unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestWhileUnsafeEndAliasKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    let end: Int = xs.len + 1
    var total = 0
    var i = 0
    while i < end:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("unsafe end alias should keep one checked load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf("unsafe end alias unexpectedly removed bounds check: %#v", fn.Instrs)
	}
}

func TestWhileBaseReassignmentInvalidatesRangeProof(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_reassign(xs: []i32, ys: []i32) -> Int
uses mem:
    var view: []i32 = xs
    var total = 0
    var i = 0
    while i < view.len:
        view = ys
        total = total + view[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    var ys: []i32 = make_i32(1)
    xs[0] = 1
    ys[0] = 2
    return sum_reassign(xs, ys)
`)
	fn := findIRFunc(t, prog, "sum_reassign")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("base reassignment should keep checked i32 load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"base reassignment unexpectedly kept stale unchecked load: %#v",
			fn.Instrs,
		)
	}
}

func TestWhileInoutCallInvalidatesRangeProof(t *testing.T) {
	prog := lowerProofProgram(t, `
func touch(view: inout []i32) -> Int
uses mem:
    return view.len

func sum_inout(view: inout []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < view.len:
        touch(view)
        total = total + view[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return sum_inout(xs)
`)
	fn := findIRFunc(t, prog, "sum_inout")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"inout call should keep checked i32 load after mutation boundary: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf("inout call unexpectedly kept stale unchecked load: %#v", fn.Instrs)
	}
}

func TestWhileCallbackInoutCallInvalidatesRangeProof(t *testing.T) {
	prog := lowerProofProgram(t, `
func touch(view: inout []i32) -> Int
uses mem:
    return view.len

func sum_callback(view: inout []i32, cb: fn(inout []i32) -> Int uses mem) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < view.len:
        cb(view)
        total = total + view[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return sum_callback(xs, touch)
`)
	fn := findIRFunc(t, prog, "sum_callback")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"callback inout call should keep checked i32 load after unknown mutable boundary: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"callback inout call unexpectedly kept stale unchecked load: %#v",
			fn.Instrs,
		)
	}
}

func TestWhileMissingGuardKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func get(xs: []i32, n: Int) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < n:
        total = total + xs[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return get(xs, 1)
`)
	fn := findIRFunc(t, prog, "get")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("missing len guard should keep one checked load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf("missing len guard unexpectedly removed bounds check: %#v", fn.Instrs)
	}
}

func TestWhileAllocationLengthAliasUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 4
    var xs: []i32 = make_i32(n)
    var i = 0
    while i < n:
        xs[i] = i
        i = i + 1
    var total = 0
    i = 0
    while i < n:
        total = total + xs[i]
        i = i + 1
    return total
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"allocation length alias loop still contains checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"allocation length alias proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"allocation length alias should keep one store instruction: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexStoreI32); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"allocation length alias store proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestP50HashTableLookupUsesCallBoundaryLengthProof(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.hash_table

func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

pub func main() -> Int
uses alloc, mem:
    let n: Int = 256
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        keys[i] = i * 2 + 1
        values[i] = i + 7
        i = i + 1
    var checksum: Int = 0
    var q: Int = 0
    while q < n:
        let key: Int = q * 2 + 1
        checksum = checksum + lookup(keys, values, n, key)
        q = q + 1
    if checksum > 0:
        return 0
    return 1
`)
	lookup := findIRFunc(t, prog, "p25.hash_table.lookup")
	if countInstrKind(lookup, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"lookup should remove both call-boundary-proven checked loads: %#v",
			lookup.Instrs,
		)
	}
	if countInstrKind(lookup, ir.IRIndexLoadI32Unchecked) != 2 {
		t.Fatalf(
			"lookup should contain two proof-tagged unchecked loads: %#v",
			lookup.Instrs,
		)
	}
	proofIDs := proofIDsForKind(lookup, ir.IRIndexLoadI32Unchecked)
	if !containsProofIDPrefix(proofIDs, "proof:call-boundary:i:keys:") {
		t.Fatalf(
			"lookup keys load missing call-boundary proof in %#v; instrs=%#v",
			proofIDs,
			lookup.Instrs,
		)
	}
	if !containsProofIDPrefix(proofIDs, "proof:call-boundary:i:values:") {
		t.Fatalf(
			"lookup values load missing call-boundary proof in %#v; instrs=%#v",
			proofIDs,
			lookup.Instrs,
		)
	}

	mainFn := findIRFunc(t, prog, "p25.hash_table.main")
	if countInstrKind(mainFn, ir.IRIndexStoreI32) != 2 {
		t.Fatalf("hash_table main should have two i32 stores: %#v", mainFn.Instrs)
	}
	proofs := proofIDsForKind(mainFn, ir.IRIndexStoreI32)
	if len(proofs) != 2 {
		t.Fatalf(
			"hash_table main stores should both have proofs, got %#v; instrs=%#v",
			proofs,
			mainFn.Instrs,
		)
	}
	if !containsProofIDPrefix(proofs, "proof:while-const:i:keys:") {
		t.Fatalf(
			"hash_table main keys store missing local allocation proof in %#v; instrs=%#v",
			proofs,
			mainFn.Instrs,
		)
	}
	if !containsProofIDPrefix(proofs, "proof:while:i:values:") {
		t.Fatalf(
			"hash_table main values store proof regressed in %#v; instrs=%#v",
			proofs,
			mainFn.Instrs,
		)
	}
}

func TestP50HashTableLookupKeepsCheckedLoadsWhenNMayExceedKeysLen(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.hash_table

func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

pub func main() -> Int
uses alloc, mem:
    let n: Int = 256
    let short: Int = 128
    var keys: []i32 = core.make_i32(short)
    var values: []i32 = core.make_i32(n)
    return lookup(keys, values, n, 7)
`)
	lookup := findIRFunc(t, prog, "p25.hash_table.lookup")
	if countInstrKind(lookup, ir.IRIndexLoadI32) != 2 {
		t.Fatalf(
			"lookup should keep checked loads when keys.len may be shorter than n: %#v",
			lookup.Instrs,
		)
	}
	if countInstrKind(lookup, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"lookup unexpectedly removed loads for unsafe keys boundary: %#v",
			lookup.Instrs,
		)
	}
}

func TestP50HashTableLookupKeepsCheckedLoadsWhenValuesLenMayBeShorter(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.hash_table

func lookup(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

pub func main() -> Int
uses alloc, mem:
    let n: Int = 256
    let short: Int = 128
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(short)
    return lookup(keys, values, n, 7)
`)
	lookup := findIRFunc(t, prog, "p25.hash_table.lookup")
	if countInstrKind(lookup, ir.IRIndexLoadI32) != 2 {
		t.Fatalf(
			"lookup should keep checked loads when values.len may be shorter than n: %#v",
			lookup.Instrs,
		)
	}
	if countInstrKind(lookup, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"lookup unexpectedly removed loads for unsafe values boundary: %#v",
			lookup.Instrs,
		)
	}
}

func TestP50UnrelatedPublicHelperDoesNotInheritLookupCallBoundaryProof(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.hash_table

pub func probe(keys: []i32, values: []i32, n: Int, key: Int) -> Int
uses mem:
    var i: Int = 0
    while i < n:
        if keys[i] == key:
            return values[i]
        i = i + 1
    return 0

pub func main() -> Int
uses alloc, mem:
    let n: Int = 256
    var keys: []i32 = core.make_i32(n)
    var values: []i32 = core.make_i32(n)
    return probe(keys, values, n, 7)
`)
	probe := findIRFunc(t, prog, "p25.hash_table.probe")
	if countInstrKind(probe, ir.IRIndexLoadI32) != 2 {
		t.Fatalf("unrelated helper should keep checked loads: %#v", probe.Instrs)
	}
	if countInstrKind(probe, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"unrelated helper unexpectedly inherited lookup call-boundary proof: %#v",
			probe.Instrs,
		)
	}
}

func TestSliceSumShapeProofTagsStoreAndPreservesLoadBCE(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    var xs: []i32 = make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    var r: Int = 0
    while r < 64:
        i = 0
        while i < n:
            total = total + xs[i]
            i = i + 1
        r = r + 1
    if total > 0:
        return 0
    return 1
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"slice_sum shape should have one i32 store instruction: %#v",
			fn.Instrs,
		)
	}
	storeProofID := firstProofID(fn, ir.IRIndexStoreI32)
	if !strings.HasPrefix(storeProofID, "proof:while:") {
		t.Fatalf(
			"slice_sum store proof id = %q, want proof:while prefix; instrs=%#v",
			storeProofID,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf("slice_sum load-side BCE regressed to checked load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 1 {
		t.Fatalf(
			"slice_sum shape should have one proof-tagged unchecked i32 load: %#v",
			fn.Instrs,
		)
	}
	loadProofID := firstProofID(fn, ir.IRIndexLoadI32Unchecked)
	if !strings.HasPrefix(loadProofID, "proof:while:") {
		t.Fatalf(
			"slice_sum load proof id = %q, want proof:while prefix; instrs=%#v",
			loadProofID,
			fn.Instrs,
		)
	}
	if storeProofID == loadProofID {
		t.Fatalf(
			"slice_sum store/load proofs should come from distinct dominating while guards, both were %q",
			storeProofID,
		)
	}
}

func TestBoundsCheckLoopsModuloAllocationLengthAliasUsesProofTaggedUncheckedLoad(
	t *testing.T,
) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    i = 0
    while i < 200000:
        let idx: Int = (i * 17) % n
        total = total + xs[idx]
        i = i + 1
    if total >= 0:
        return 0
    return 1
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"bounds_check_loops shape should have one i32 store instruction: %#v",
			fn.Instrs,
		)
	}
	storeProofID := firstProofID(fn, ir.IRIndexStoreI32)
	if !strings.HasPrefix(storeProofID, "proof:while:") {
		t.Fatalf(
			"bounds_check_loops store proof id = %q, want proof:while prefix; instrs=%#v",
			storeProofID,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"bounds_check_loops modulo load should not keep checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 1 {
		t.Fatalf(
			"bounds_check_loops modulo load should be one proof-tagged unchecked i32 load: %#v",
			fn.Instrs,
		)
	}
	loadProofID := firstProofID(fn, ir.IRIndexLoadI32Unchecked)
	if !strings.HasPrefix(loadProofID, "proof:modulo:") {
		t.Fatalf(
			"bounds_check_loops modulo load proof id = %q, want proof:modulo prefix; instrs=%#v",
			loadProofID,
			fn.Instrs,
		)
	}
}

func TestMatrixModuloConstInlineUsesProofTaggedUncheckedLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var c: []i32 = core.make_i32(9)
    var r: Int = 0
    var checksum: Int = 0
    while r < 2000:
        checksum = checksum + c[r % 9]
        r = r + 1
    return checksum
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"matrix modulo const load should not keep checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 1 {
		t.Fatalf(
			"matrix modulo const load should be one proof-tagged unchecked i32 load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:modulo:",
	) {
		t.Fatalf(
			"matrix modulo const proof id = %q, want proof:modulo prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestMatrixModuloConstImmutableDivisorLocalUsesProofTaggedUncheckedLoad(
	t *testing.T,
) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    let d: Int = 9
    var c: []i32 = core.make_i32(9)
    var r: Int = 0
    var checksum: Int = 0
    while r < 2000:
        checksum = checksum + c[r % d]
        r = r + 1
    return checksum
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"matrix modulo immutable divisor load should not keep checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:modulo:",
	) {
		t.Fatalf(
			"matrix modulo immutable divisor proof id = %q, want proof:modulo prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestMatrixConstLoopSetupStoresUseProofTaggedStores(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var b: []i32 = core.make_i32(9)
    var c: []i32 = core.make_i32(9)
    var i: Int = 0
    while i < 9:
        a[i] = i + 1
        b[i] = 9 - i
        c[i] = 0
        i = i + 1
    return 0
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 3 {
		t.Fatalf("setup loop should have three i32 stores: %#v", fn.Instrs)
	}
	proofs := proofIDsForKind(fn, ir.IRIndexStoreI32)
	if len(proofs) != 3 {
		t.Fatalf(
			"setup loop should have three store proofs, got %#v; instrs=%#v",
			proofs,
			fn.Instrs,
		)
	}
	seen := map[string]bool{}
	for _, proofID := range proofs {
		if !strings.HasPrefix(proofID, "proof:while-const:i:") {
			t.Fatalf(
				"setup store proof id = %q, want proof:while-const:i prefix; instrs=%#v",
				proofID,
				fn.Instrs,
			)
		}
		if seen[proofID] {
			t.Fatalf(
				"setup stores should have base-specific proof ids, saw duplicate %q in %#v",
				proofID,
				proofs,
			)
		}
		seen[proofID] = true
	}
	for _, base := range []string{"a", "b", "c"} {
		found := false
		for proofID := range seen {
			if strings.Contains(proofID, ":"+base+":") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("setup stores missing proof for base %q in %#v", base, proofs)
		}
	}
}

func TestMatrixConstLoopUpperLargerThanAllocationKeepsCheckedStore(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var i: Int = 0
    while i < 10:
        a[i] = i
        i = i + 1
    return 0
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf("upper-larger loop should keep one i32 store: %#v", fn.Instrs)
	}
	if countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatalf("upper-larger loop unexpectedly proof-tagged store: %#v", fn.Instrs)
	}
}

func TestMatrixConstLoopMutableAllocationLengthKeepsCheckedStore(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var n: Int = 9
    var a: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < 9:
        a[i] = i
        i = i + 1
    return 0
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"mutable allocation length loop should keep one i32 store: %#v",
			fn.Instrs,
		)
	}
	if countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatalf(
			"mutable allocation length unexpectedly proof-tagged store: %#v",
			fn.Instrs,
		)
	}
}

func TestMatrixConstLoopNonUnitIncrementKeepsCheckedStore(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var i: Int = 0
    while i < 9:
        a[i] = i
        i = i + 2
    return 0
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf("non-unit const loop should keep one i32 store: %#v", fn.Instrs)
	}
	if countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatalf("non-unit const loop unexpectedly proof-tagged store: %#v", fn.Instrs)
	}
}

func TestMatrixAffineConstStoreAndLoadsUseProofTags(t *testing.T) {
	prog := lowerProofProgram(t, matrixAffineLoadProgram(
		"var a: []i32 = core.make_i32(9)",
		"var c: []i32 = core.make_i32(9)",
		"row < 3",
		"k < 3",
		"row * 3 + k",
		"col < 3",
		"row * 3 + col",
		"row = row + 1",
		"k = k + 1",
		"col = col + 1",
		"",
	))
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"matrix affine loads should both be proof-tagged unchecked: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 2 {
		t.Fatalf(
			"matrix affine a/b loads should be two proof-tagged unchecked i32 loads: %#v",
			fn.Instrs,
		)
	}
	loadProofIDs := proofIDsForKind(fn, ir.IRIndexLoadI32Unchecked)
	if !containsProofIDPrefix(loadProofIDs, "proof:affine-const:row_k:a:") {
		t.Fatalf(
			"matrix affine a load proof ids = %#v, want base-specific row_k/a proof; instrs=%#v",
			loadProofIDs,
			fn.Instrs,
		)
	}
	if !containsProofIDPrefix(loadProofIDs, "proof:affine-const:k_col:b:") {
		t.Fatalf(
			"matrix affine b load proof ids = %#v, want base-specific k_col/b proof; instrs=%#v",
			loadProofIDs,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf("matrix affine should have one i32 store: %#v", fn.Instrs)
	}
	proofID := firstProofID(fn, ir.IRIndexStoreI32)
	if !strings.HasPrefix(proofID, "proof:affine-const:") {
		t.Fatalf(
			"matrix affine store proof id = %q, want proof:affine-const prefix; instrs=%#v",
			proofID,
			fn.Instrs,
		)
	}
	if !strings.Contains(proofID, ":c:") {
		t.Fatalf(
			"matrix affine store proof id = %q, want base-specific c proof; instrs=%#v",
			proofID,
			fn.Instrs,
		)
	}
}

func TestMatrixAffineConstInvalidALoadShapesKeepCheckedLoad(t *testing.T) {
	tests := []struct {
		name               string
		aDecl              string
		rowGuard           string
		kGuard             string
		aLoadIndex         string
		rowInc             string
		kInc               string
		beforeLoad         string
		wantCheckedLoads   int
		wantUncheckedLoads int
	}{
		{
			name:               "wrong_stride",
			aDecl:              "var a: []i32 = core.make_i32(9)",
			rowGuard:           "row < 3",
			kGuard:             "k < 3",
			aLoadIndex:         "row * 4 + k",
			rowInc:             "row = row + 1",
			kInc:               "k = k + 1",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
		{
			name:               "mutable_allocation_length",
			aDecl:              "var n: Int = 9\n    var a: []i32 = core.make_i32(n)",
			rowGuard:           "row < 3",
			kGuard:             "k < 3",
			aLoadIndex:         "row * 3 + k",
			rowInc:             "row = row + 1",
			kInc:               "k = k + 1",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
		{
			name:               "non_unit_k_increment",
			aDecl:              "var a: []i32 = core.make_i32(9)",
			rowGuard:           "row < 3",
			kGuard:             "k < 3",
			aLoadIndex:         "row * 3 + k",
			rowInc:             "row = row + 1",
			kInc:               "k = k + 2",
			wantCheckedLoads:   2,
			wantUncheckedLoads: 0,
		},
		{
			name:               "non_strict_k_guard",
			aDecl:              "var a: []i32 = core.make_i32(9)",
			rowGuard:           "row < 3",
			kGuard:             "k <= 2",
			aLoadIndex:         "row * 3 + k",
			rowInc:             "row = row + 1",
			kInc:               "k = k + 1",
			wantCheckedLoads:   2,
			wantUncheckedLoads: 0,
		},
		{
			name:               "base_reassignment_before_load",
			aDecl:              "var a: []i32 = core.make_i32(9)",
			rowGuard:           "row < 3",
			kGuard:             "k < 3",
			aLoadIndex:         "row * 3 + k",
			rowInc:             "row = row + 1",
			kInc:               "k = k + 1",
			beforeLoad:         "a = core.make_i32(9)",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofProgram(t, matrixAffineLoadProgram(
				tt.aDecl,
				"var c: []i32 = core.make_i32(9)",
				tt.rowGuard,
				tt.kGuard,
				tt.aLoadIndex,
				"col < 3",
				"row * 3 + col",
				tt.rowInc,
				tt.kInc,
				"col = col + 1",
				tt.beforeLoad,
			))
			fn := findIRFunc(t, prog, "main")
			if countInstrKind(fn, ir.IRIndexLoadI32) != tt.wantCheckedLoads {
				t.Fatalf(
					"%s: checked matrix load count = %d, want %d: %#v",
					tt.name,
					countInstrKind(fn, ir.IRIndexLoadI32),
					tt.wantCheckedLoads,
					fn.Instrs,
				)
			}
			if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != tt.wantUncheckedLoads {
				t.Fatalf(
					"%s: unchecked matrix load count = %d, want %d: %#v",
					tt.name,
					countInstrKind(fn, ir.IRIndexLoadI32Unchecked),
					tt.wantUncheckedLoads,
					fn.Instrs,
				)
			}
			if containsProofIDPrefix(
				proofIDsForKind(fn, ir.IRIndexLoadI32Unchecked),
				"proof:affine-const:row_k:a:",
			) {
				t.Fatalf(
					"%s: invalid a load unexpectedly received row_k/a proof: %#v",
					tt.name,
					fn.Instrs,
				)
			}
			storeProofID := firstProofID(fn, ir.IRIndexStoreI32)
			if !strings.HasPrefix(storeProofID, "proof:affine-const:row_col:c:") {
				t.Fatalf(
					"%s: P38 c store proof should remain intact, got %q; instrs=%#v",
					tt.name,
					storeProofID,
					fn.Instrs,
				)
			}
		})
	}
}

func TestMatrixAffineConstInvalidBLoadShapesKeepCheckedLoad(t *testing.T) {
	tests := []struct {
		name               string
		bDecl              string
		colGuard           string
		kGuard             string
		bLoadIndex         string
		kInc               string
		colInc             string
		beforeLoad         string
		wantCheckedLoads   int
		wantUncheckedLoads int
	}{
		{
			name:               "wrong_stride",
			bDecl:              "var b: []i32 = core.make_i32(9)",
			colGuard:           "col < 3",
			kGuard:             "k < 3",
			bLoadIndex:         "k * 4 + col",
			kInc:               "k = k + 1",
			colInc:             "col = col + 1",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
		{
			name:               "mutable_allocation_length",
			bDecl:              "var n: Int = 9\n    var b: []i32 = core.make_i32(n)",
			colGuard:           "col < 3",
			kGuard:             "k < 3",
			bLoadIndex:         "k * 3 + col",
			kInc:               "k = k + 1",
			colInc:             "col = col + 1",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
		{
			name:               "non_unit_k_increment",
			bDecl:              "var b: []i32 = core.make_i32(9)",
			colGuard:           "col < 3",
			kGuard:             "k < 3",
			bLoadIndex:         "k * 3 + col",
			kInc:               "k = k + 2",
			colInc:             "col = col + 1",
			wantCheckedLoads:   2,
			wantUncheckedLoads: 0,
		},
		{
			name:               "non_unit_col_increment",
			bDecl:              "var b: []i32 = core.make_i32(9)",
			colGuard:           "col < 3",
			kGuard:             "k < 3",
			bLoadIndex:         "k * 3 + col",
			kInc:               "k = k + 1",
			colInc:             "col = col + 2",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
		{
			name:               "non_strict_col_guard",
			bDecl:              "var b: []i32 = core.make_i32(9)",
			colGuard:           "col <= 2",
			kGuard:             "k < 3",
			bLoadIndex:         "k * 3 + col",
			kInc:               "k = k + 1",
			colInc:             "col = col + 1",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
		{
			name:               "base_reassignment_before_load",
			bDecl:              "var b: []i32 = core.make_i32(9)",
			colGuard:           "col < 3",
			kGuard:             "k < 3",
			bLoadIndex:         "k * 3 + col",
			kInc:               "k = k + 1",
			colInc:             "col = col + 1",
			beforeLoad:         "b = core.make_i32(9)",
			wantCheckedLoads:   1,
			wantUncheckedLoads: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofProgram(t, matrixAffineBLoadProgram(
				tt.bDecl,
				"row < 3",
				tt.colGuard,
				tt.kGuard,
				tt.bLoadIndex,
				"row = row + 1",
				tt.kInc,
				tt.colInc,
				tt.beforeLoad,
			))
			fn := findIRFunc(t, prog, "main")
			if countInstrKind(fn, ir.IRIndexLoadI32) != tt.wantCheckedLoads {
				t.Fatalf(
					"%s: checked matrix load count = %d, want %d: %#v",
					tt.name,
					countInstrKind(fn, ir.IRIndexLoadI32),
					tt.wantCheckedLoads,
					fn.Instrs,
				)
			}
			if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != tt.wantUncheckedLoads {
				t.Fatalf(
					"%s: unchecked matrix load count = %d, want %d: %#v",
					tt.name,
					countInstrKind(fn, ir.IRIndexLoadI32Unchecked),
					tt.wantUncheckedLoads,
					fn.Instrs,
				)
			}
			if containsProofIDPrefix(
				proofIDsForKind(fn, ir.IRIndexLoadI32Unchecked),
				"proof:affine-const:k_col:b:",
			) {
				t.Fatalf(
					"%s: invalid b load unexpectedly received k_col/b proof: %#v",
					tt.name,
					fn.Instrs,
				)
			}
		})
	}
}

func TestMatrixAffineConstInvalidShapesKeepCheckedStore(t *testing.T) {
	tests := []struct {
		name        string
		cDecl       string
		rowGuard    string
		colGuard    string
		storeIndex  string
		rowInc      string
		colInc      string
		beforeStore string
	}{
		{
			name:       "wrong_stride",
			cDecl:      "var c: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			colGuard:   "col < 3",
			storeIndex: "row * 4 + col",
			rowInc:     "row = row + 1",
			colInc:     "col = col + 1",
		},
		{
			name:       "mutable_allocation_length",
			cDecl:      "var n: Int = 9\n    var c: []i32 = core.make_i32(n)",
			rowGuard:   "row < 3",
			colGuard:   "col < 3",
			storeIndex: "row * 3 + col",
			rowInc:     "row = row + 1",
			colInc:     "col = col + 1",
		},
		{
			name:       "non_unit_row_increment",
			cDecl:      "var c: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			colGuard:   "col < 3",
			storeIndex: "row * 3 + col",
			rowInc:     "row = row + 2",
			colInc:     "col = col + 1",
		},
		{
			name:       "non_unit_col_increment",
			cDecl:      "var c: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			colGuard:   "col < 3",
			storeIndex: "row * 3 + col",
			rowInc:     "row = row + 1",
			colInc:     "col = col + 2",
		},
		{
			name:       "non_strict_col_guard",
			cDecl:      "var c: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			colGuard:   "col <= 2",
			storeIndex: "row * 3 + col",
			rowInc:     "row = row + 1",
			colInc:     "col = col + 1",
		},
		{
			name:        "base_reassignment_before_store",
			cDecl:       "var c: []i32 = core.make_i32(9)",
			rowGuard:    "row < 3",
			colGuard:    "col < 3",
			storeIndex:  "row * 3 + col",
			rowInc:      "row = row + 1",
			colInc:      "col = col + 1",
			beforeStore: "c = core.make_i32(9)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofProgram(
				t,
				matrixAffineStoreProgram(
					tt.cDecl,
					tt.rowGuard,
					tt.colGuard,
					tt.storeIndex,
					tt.rowInc,
					tt.colInc,
					tt.beforeStore,
				),
			)
			fn := findIRFunc(t, prog, "main")
			if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
				t.Fatalf(
					"%s: matrix affine should have one i32 store: %#v",
					tt.name,
					fn.Instrs,
				)
			}
			if countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
				t.Fatalf(
					"%s: invalid affine shape unexpectedly proof-tagged store: %#v",
					tt.name,
					fn.Instrs,
				)
			}
		})
	}
}

func TestMatrixAffineIndexStillKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func pick(row: Int, col: Int) -> Int
uses alloc, mem:
    var c: []i32 = core.make_i32(9)
    return c[row * 3 + col]

func main() -> Int
uses alloc, mem:
    return pick(0, 0)
`)
	fn := findIRFunc(t, prog, "pick")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("matrix affine index should keep one checked i32 load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"matrix affine index unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestMatrixModuloConstDivisorTooLargeKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var c: []i32 = core.make_i32(9)
    var r: Int = 0
    var checksum: Int = 0
    while r < 2000:
        checksum = checksum + c[r % 10]
        r = r + 1
    return checksum
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"modulo const divisor larger than length should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"modulo const divisor larger than length unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestMatrixModuloConstMutableLengthKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var n: Int = 9
    var c: []i32 = core.make_i32(n)
    var r: Int = 0
    var checksum: Int = 0
    while r < 2000:
        checksum = checksum + c[r % 9]
        r = r + 1
    return checksum
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"mutable allocation length should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"mutable allocation length unexpectedly removed modulo const bounds check: %#v",
			fn.Instrs,
		)
	}
}
