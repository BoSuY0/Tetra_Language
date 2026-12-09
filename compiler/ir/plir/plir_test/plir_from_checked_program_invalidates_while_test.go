package plir_test

import (
	"strings"
	"testing"
	. "tetra_language/compiler/ir/plir"
)

func TestFromCheckedProgramInvalidatesWhileRangeProofAfterBaseReassignment(
	t *testing.T,
) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "sum_reassign")
	if len(fn.ProofUses) != 0 {
		t.Fatalf(
			"base reassignment should invalidate while proof uses: %#v\n%s",
			fn.ProofUses,
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramInvalidatesWhileRangeProofAfterInoutCall(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "sum_inout")
	if len(fn.ProofUses) != 0 {
		t.Fatalf(
			"inout call should invalidate while proof uses: %#v\n%s",
			fn.ProofUses,
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramInvalidatesWhileRangeProofAfterCallbackInoutCall(
	t *testing.T,
) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	fn := findFunction(t, prog, "sum_callback")
	if len(fn.ProofUses) != 0 {
		t.Fatalf(
			"callback inout call should invalidate while proof uses: %#v\n%s",
			fn.ProofUses,
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramRecordsLessEqualLenMinusOneRangeDerivation(t *testing.T) {
	checked := checkedProgram(t, `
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
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.RangeFacts) != 1 {
		t.Fatalf("range facts = %#v, want one while range fact", fn.RangeFacts)
	}
	if !containsString(fn.RangeFacts[0].Derivation, "less_equal_len_minus_one") {
		t.Fatalf(
			"range derivation = %#v, want less_equal_len_minus_one",
			fn.RangeFacts[0].Derivation,
		)
	}
}

func TestFromCheckedProgramRecordsConstStepWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.ProofGuards) != 1 || fn.ProofGuards[0].Condition != "i < xs.len" {
		t.Fatalf("const step proof guards = %#v, want one while guard", fn.ProofGuards)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf("const step proof uses = %#v, want one index load use", fn.ProofUses)
	}
}

func TestFromCheckedProgramRecordsNotEqualLenWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.ProofGuards) != 1 || fn.ProofGuards[0].Condition != "i != xs.len" {
		t.Fatalf("!= len proof guards = %#v, want one while guard", fn.ProofGuards)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf("!= len proof uses = %#v, want one index load use", fn.ProofUses)
	}
	if len(fn.RangeFacts) != 1 || fn.RangeFacts[0].Upper.Symbol != "xs.len" ||
		fn.RangeFacts[0].InclusiveUpper {
		t.Fatalf("!= len range facts = %#v, want exclusive upper xs.len", fn.RangeFacts)
	}
}

func TestFromCheckedProgramRecordsStartEndAliasWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.ProofGuards) != 1 || fn.ProofGuards[0].Condition != "i < end" {
		t.Fatalf(
			"start/end alias proof guards = %#v, want one i < end while guard",
			fn.ProofGuards,
		)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf(
			"start/end alias proof uses = %#v, want one index load use",
			fn.ProofUses,
		)
	}
	if len(fn.RangeFacts) != 1 || fn.RangeFacts[0].Upper.Symbol != "xs.len" ||
		fn.RangeFacts[0].InclusiveUpper {
		t.Fatalf(
			"start/end alias range facts = %#v, want exclusive upper xs.len",
			fn.RangeFacts,
		)
	}
}

func TestFromCheckedProgramRecordsAllocationLengthAliasWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "main")
	if len(fn.ProofGuards) != 2 || fn.ProofGuards[0].Condition != "i < n" ||
		fn.ProofGuards[1].Condition != "i < n" {
		t.Fatalf(
			"allocation length alias proof guards = %#v, want two i < n while guards",
			fn.ProofGuards,
		)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf(
			"allocation length alias proof uses = %#v, want one index load use",
			fn.ProofUses,
		)
	}
	if len(fn.RangeFacts) != 2 {
		t.Fatalf(
			"allocation length alias range facts = %#v, want two range facts",
			fn.RangeFacts,
		)
	}
	for _, fact := range fn.RangeFacts {
		if fact.Upper.Symbol != "xs.len" || fact.InclusiveUpper {
			t.Fatalf(
				"allocation length alias range fact = %#v, want exclusive upper xs.len",
				fact,
			)
		}
	}
}

func TestFromCheckedProgramRecordsModuloAllocationLengthAliasProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}

	fn := findFunction(t, prog, "main")
	var guard ProofGuard
	for _, candidate := range fn.ProofGuards {
		if strings.HasPrefix(candidate.ID, "proof:modulo:") {
			guard = candidate
			break
		}
	}
	if guard.ID == "" {
		t.Fatalf("missing modulo proof guard:\n%s", FormatText(prog))
	}
	if guard.Condition != "idx = i * 17 % n" || guard.Kind != "range" {
		t.Fatalf("modulo proof guard = %+v", guard)
	}

	var use ProofUse
	for _, candidate := range fn.ProofUses {
		if candidate.ProofID == guard.ID {
			use = candidate
			break
		}
	}
	if use.ProofID == "" {
		t.Fatalf("missing modulo proof use for %q: %#v", guard.ID, fn.ProofUses)
	}
	if !Dominates(fn, guard.Block, use.Block) {
		t.Fatalf(
			"modulo guard block %s should dominate use block %s in %+v",
			guard.Block,
			use.Block,
			fn.Dominators,
		)
	}

	var rangeFact RangeFact
	for _, candidate := range fn.RangeFacts {
		if candidate.ProofID == guard.ID {
			rangeFact = candidate
			break
		}
	}
	if rangeFact.ProofID == "" {
		t.Fatalf("missing modulo range fact for %q: %#v", guard.ID, fn.RangeFacts)
	}
	if rangeFact.Value != "local:idx" ||
		rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
		rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: "xs.len"}) ||
		!rangeFact.InclusiveLower ||
		rangeFact.InclusiveUpper ||
		!containsString(rangeFact.Derivation, "modulo_allocation_length_alias") {
		t.Fatalf("modulo range fact = %+v", rangeFact)
	}

	var term ProofTerm
	for _, candidate := range fn.ProofTerms {
		if candidate.ID == guard.ID {
			term = candidate
			break
		}
	}
	if term.ID == "" {
		t.Fatalf("missing modulo proof term for %q: %#v", guard.ID, fn.ProofTerms)
	}
	if term.SubjectBaseID != "xs" ||
		term.IndexValueID != "local:idx" ||
		term.Operation != "index_load" ||
		term.Range != "idx in [0, xs.len)" ||
		!containsString(term.FactsUsed, "modulo_allocation_length_alias") {
		t.Fatalf("modulo proof term = %+v", term)
	}
}

func TestFromCheckedProgramRecordsMatrixModuloConstInlineProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}

	fn := findFunction(t, prog, "main")
	var guard ProofGuard
	for _, candidate := range fn.ProofGuards {
		if strings.HasPrefix(candidate.ID, "proof:modulo:") {
			guard = candidate
			break
		}
	}
	if guard.ID == "" {
		t.Fatalf("missing matrix modulo const proof guard:\n%s", FormatText(prog))
	}
	if guard.Kind != "range" || !strings.Contains(guard.Condition, "r % 9") {
		t.Fatalf("matrix modulo const proof guard = %+v", guard)
	}

	var use ProofUse
	for _, candidate := range fn.ProofUses {
		if candidate.ProofID == guard.ID {
			use = candidate
			break
		}
	}
	if use.ProofID == "" {
		t.Fatalf(
			"missing matrix modulo const proof use for %q: %#v",
			guard.ID,
			fn.ProofUses,
		)
	}
	if !Dominates(fn, guard.Block, use.Block) {
		t.Fatalf(
			"matrix modulo const guard block %s should dominate use block %s in %+v",
			guard.Block,
			use.Block,
			fn.Dominators,
		)
	}

	var rangeFact RangeFact
	for _, candidate := range fn.RangeFacts {
		if candidate.ProofID == guard.ID {
			rangeFact = candidate
			break
		}
	}
	if rangeFact.ProofID == "" {
		t.Fatalf(
			"missing matrix modulo const range fact for %q: %#v",
			guard.ID,
			fn.RangeFacts,
		)
	}
	if !strings.Contains(rangeFact.Value, "r % 9") ||
		rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
		rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: "c.len"}) ||
		!rangeFact.InclusiveLower ||
		rangeFact.InclusiveUpper ||
		!containsString(rangeFact.Derivation, "modulo_const_allocation_length") {
		t.Fatalf("matrix modulo const range fact = %+v", rangeFact)
	}

	var term ProofTerm
	for _, candidate := range fn.ProofTerms {
		if candidate.ID == guard.ID {
			term = candidate
			break
		}
	}
	if term.ID == "" {
		t.Fatalf(
			"missing matrix modulo const proof term for %q: %#v",
			guard.ID,
			fn.ProofTerms,
		)
	}
	if term.SubjectBaseID != "c" ||
		term.IndexValueID != rangeFact.Value ||
		term.Operation != "index_load" ||
		term.Range != "r % 9 in [0, c.len)" ||
		!containsString(term.FactsUsed, "modulo_const_allocation_length") {
		t.Fatalf("matrix modulo const proof term = %+v", term)
	}
}

func TestFromCheckedProgramRecordsMatrixConstLoopSetupStoreProofs(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}

	fn := findFunction(t, prog, "main")
	termsByBase := map[string]ProofTerm{}
	for _, term := range fn.ProofTerms {
		if !containsString(term.FactsUsed, "const_loop_allocation_length") {
			continue
		}
		switch term.SubjectBaseID {
		case "a", "b", "c":
			termsByBase[term.SubjectBaseID] = term
		}
	}
	if len(termsByBase) != 3 {
		t.Fatalf(
			"setup stores should have one const-loop proof term per base, got %#v\n%s",
			fn.ProofTerms,
			FormatText(prog),
		)
	}

	for _, base := range []string{"a", "b", "c"} {
		term := termsByBase[base]
		if !strings.HasPrefix(term.ID, "proof:while-const:i:"+base+":") ||
			term.IndexValueID != "local:i" ||
			term.Operation != "index_store" ||
			term.Range != "i in [0, "+base+".len)" {
			t.Fatalf("setup store proof term for %s = %+v", base, term)
		}

		var guard ProofGuard
		for _, candidate := range fn.ProofGuards {
			if candidate.ID == term.ID {
				guard = candidate
				break
			}
		}
		if guard.ID == "" {
			t.Fatalf(
				"missing setup store proof guard for %s/%s: %#v",
				base,
				term.ID,
				fn.ProofGuards,
			)
		}
		if guard.Kind != "range" || !strings.Contains(guard.Condition, "i < 9") ||
			!strings.Contains(guard.Condition, base+".len == 9") {
			t.Fatalf("setup store proof guard for %s = %+v", base, guard)
		}

		var use ProofUse
		for _, candidate := range fn.ProofUses {
			if candidate.ProofID == term.ID {
				use = candidate
				break
			}
		}
		if use.ProofID == "" {
			t.Fatalf(
				"missing setup store proof use for %s/%s: %#v",
				base,
				term.ID,
				fn.ProofUses,
			)
		}
		if !Dominates(fn, guard.Block, use.Block) {
			t.Fatalf(
				"setup store guard block %s should dominate use block %s in %+v",
				guard.Block,
				use.Block,
				fn.Dominators,
			)
		}
		var op Operation
		for _, candidate := range fn.Ops {
			if candidate.ID == use.OpID {
				op = candidate
				break
			}
		}
		if op.ID == "" || op.Kind != OpIndexStore || len(op.Inputs) < 2 ||
			op.Inputs[0] != base ||
			op.Inputs[1] != "i" {
			t.Fatalf(
				"setup proof use for %s should target its index_store op, use=%+v op=%+v",
				base,
				use,
				op,
			)
		}

		var rangeFact RangeFact
		for _, candidate := range fn.RangeFacts {
			if candidate.ProofID == term.ID {
				rangeFact = candidate
				break
			}
		}
		if rangeFact.ProofID == "" ||
			rangeFact.Value != "local:i" ||
			rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
			rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: base + ".len"}) ||
			!rangeFact.InclusiveLower ||
			rangeFact.InclusiveUpper ||
			!containsString(rangeFact.Derivation, "const_loop_allocation_length") {
			t.Fatalf("setup store range fact for %s = %+v", base, rangeFact)
		}
	}
}

func TestFromCheckedProgramRecordsMatrixAffineConstStoreProof(t *testing.T) {
	checked := checkedProgram(t, matrixAffinePLIRProgram(
		"var c: []i32 = core.make_i32(9)",
		"row < 3",
		"col < 3",
		"row * 3 + col",
		"row = row + 1",
		"col = col + 1",
		"",
	))

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}

	fn := findFunction(t, prog, "main")
	term, ok := affineProofTermFor(fn, "c", "index_store")
	if !ok {
		t.Fatalf("missing c affine const store proof term:\n%s", FormatText(prog))
	}
	if term.SubjectBaseID != "c" ||
		term.IndexValueID != "local:row * 3 + col" ||
		term.Operation != "index_store" ||
		term.Range != "row * 3 + col in [0, c.len)" ||
		!containsString(term.FactsUsed, "affine_const_extent") {
		t.Fatalf("affine proof term = %+v", term)
	}

	guard, ok := proofGuardForID(fn, term.ID)
	if !ok {
		t.Fatalf("missing affine proof guard for %q: %#v", term.ID, fn.ProofGuards)
	}
	if guard.Kind != "range" ||
		!strings.Contains(guard.Condition, "row < 3") ||
		!strings.Contains(guard.Condition, "col < 3") ||
		!strings.Contains(guard.Condition, "c.len == 9") ||
		!strings.Contains(guard.Condition, "row * 3 + col") {
		t.Fatalf("affine proof guard = %+v", guard)
	}

	use, ok := proofUseForID(fn, term.ID)
	if !ok {
		t.Fatalf("missing affine proof use for %q: %#v", term.ID, fn.ProofUses)
	}
	if !Dominates(fn, guard.Block, use.Block) {
		t.Fatalf(
			"affine guard block %s should dominate use block %s in %+v",
			guard.Block,
			use.Block,
			fn.Dominators,
		)
	}
	op, ok := operationForID(fn, use.OpID)
	if !ok || op.Kind != OpIndexStore || len(op.Inputs) < 2 || op.Inputs[0] != "c" ||
		op.Inputs[1] != "row * 3 + col" {
		t.Fatalf(
			"affine proof use should point at c index_store, use=%+v op=%+v",
			use,
			op,
		)
	}

	rangeFact, ok := rangeFactForProofID(fn, term.ID)
	if !ok {
		t.Fatalf("missing affine range fact for %q: %#v", term.ID, fn.RangeFacts)
	}
	if rangeFact.Value != "local:row * 3 + col" ||
		rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
		rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: "c.len"}) ||
		!rangeFact.InclusiveLower ||
		rangeFact.InclusiveUpper ||
		!containsString(rangeFact.Derivation, "affine_const_extent") {
		t.Fatalf("affine range fact = %+v", rangeFact)
	}
	if !strings.HasPrefix(term.ID, "proof:affine-const:") ||
		!strings.Contains(term.ID, ":c:") {
		t.Fatalf("affine proof id = %q, want base-specific c id", term.ID)
	}
}

func TestFromCheckedProgramRecordsMatrixAffineConstALoadProof(t *testing.T) {
	checked := checkedProgram(t, matrixAffineLoadPLIRProgram(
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}

	fn := findFunction(t, prog, "main")
	aTerms := affineProofTermsForBase(fn, "a")
	if len(aTerms) != 1 {
		t.Fatalf(
			"want exactly one affine proof term for base a, got %#v\n%s",
			aTerms,
			FormatText(prog),
		)
	}
	term := aTerms[0]
	if term.IndexValueID != "local:row * 3 + k" ||
		term.Operation != "index_load" ||
		term.Range != "row * 3 + k in [0, a.len)" ||
		!containsString(term.FactsUsed, "affine_const_extent") {
		t.Fatalf("a affine load proof term = %+v", term)
	}
	if !strings.HasPrefix(term.ID, "proof:affine-const:row_k:a:") {
		t.Fatalf(
			"a affine proof id = %q, want stable base-specific row_k/a id",
			term.ID,
		)
	}
	bTerms := affineProofTermsForBase(fn, "b")
	if len(bTerms) != 1 {
		t.Fatalf(
			"want exactly one affine proof term for base b, got %#v\n%s",
			bTerms,
			FormatText(prog),
		)
	}
	bTerm := bTerms[0]
	if bTerm.IndexValueID != "local:k * 3 + col" ||
		bTerm.Operation != "index_load" ||
		bTerm.Range != "k * 3 + col in [0, b.len)" ||
		!containsString(bTerm.FactsUsed, "affine_const_extent") {
		t.Fatalf("b affine load proof term = %+v", bTerm)
	}
	if bTerm.ID == term.ID ||
		!strings.HasPrefix(bTerm.ID, "proof:affine-const:k_col:b:") {
		t.Fatalf(
			"b affine proof should stay distinct and base-specific to k_col/b: b=%+v a=%+v",
			bTerm,
			term,
		)
	}

	guard, ok := proofGuardForID(fn, term.ID)
	if !ok {
		t.Fatalf("missing affine load proof guard for %q: %#v", term.ID, fn.ProofGuards)
	}
	if guard.Kind != "range" ||
		!strings.Contains(guard.Condition, "row < 3") ||
		!strings.Contains(guard.Condition, "k < 3") ||
		!strings.Contains(guard.Condition, "a.len == 9") ||
		!strings.Contains(guard.Condition, "row * 3 + k") {
		t.Fatalf("a affine proof guard = %+v", guard)
	}

	use, ok := proofUseForID(fn, term.ID)
	if !ok {
		t.Fatalf("missing affine load proof use for %q: %#v", term.ID, fn.ProofUses)
	}
	if !Dominates(fn, guard.Block, use.Block) {
		t.Fatalf(
			"affine load guard block %s should dominate use block %s in %+v",
			guard.Block,
			use.Block,
			fn.Dominators,
		)
	}
	op, ok := operationForID(fn, use.OpID)
	if !ok || op.Kind != OpIndexLoad || len(op.Inputs) < 2 || op.Inputs[0] != "a" ||
		op.Inputs[1] != "row * 3 + k" {
		t.Fatalf(
			"affine proof use should point at a index_load, use=%+v op=%+v",
			use,
			op,
		)
	}

	rangeFact, ok := rangeFactForProofID(fn, term.ID)
	if !ok {
		t.Fatalf("missing affine load range fact for %q: %#v", term.ID, fn.RangeFacts)
	}
	if rangeFact.Value != "local:row * 3 + k" ||
		rangeFact.Lower != (Bound{Kind: BoundConst, Const: 0}) ||
		rangeFact.Upper != (Bound{Kind: BoundSymbol, Symbol: "a.len"}) ||
		!rangeFact.InclusiveLower ||
		rangeFact.InclusiveUpper ||
		!containsString(rangeFact.Derivation, "affine_const_extent") {
		t.Fatalf("a affine load range fact = %+v", rangeFact)
	}

	cTerm, ok := affineProofTermFor(fn, "c", "index_store")
	if !ok || !strings.HasPrefix(cTerm.ID, "proof:affine-const:row_col:c:") {
		t.Fatalf(
			"P38 c store proof should remain intact, got %+v\n%s",
			cTerm,
			FormatText(prog),
		)
	}
}

func TestFromCheckedProgramMatrixAffineProofIDsStayBaseSpecific(t *testing.T) {
	checked := checkedProgram(t, matrixAffinePLIRProgram(
		"var c: []i32 = core.make_i32(9)",
		"row < 3",
		"col < 3",
		"row * 3 + col",
		"row = row + 1",
		"col = col + 1",
		"a[row * 3 + col] = total",
	))

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}

	fn := findFunction(t, prog, "main")
	term, ok := affineProofTermFor(fn, "c", "index_store")
	if !ok {
		t.Fatalf("expected affine proof term for c store:\n%s", FormatText(prog))
	}
	if term.SubjectBaseID != "c" || !strings.Contains(term.ID, ":c:") {
		t.Fatalf("affine proof should stay base-specific to c, got %+v", term)
	}
	for _, candidate := range fn.ProofTerms {
		if !strings.HasPrefix(candidate.ID, "proof:affine-const:") {
			continue
		}
		if candidate.SubjectBaseID == "" ||
			!strings.Contains(candidate.ID, ":"+candidate.SubjectBaseID+":") {
			t.Fatalf("affine proof id is not base-specific: %+v", candidate)
		}
	}
}

func TestFromCheckedProgramRejectsInvalidMatrixAffineConstALoadProofs(t *testing.T) {
	tests := []struct {
		name       string
		aDecl      string
		rowGuard   string
		kGuard     string
		aLoadIndex string
		rowInc     string
		kInc       string
		beforeLoad string
	}{
		{
			name:       "wrong_stride",
			aDecl:      "var a: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			kGuard:     "k < 3",
			aLoadIndex: "row * 4 + k",
			rowInc:     "row = row + 1",
			kInc:       "k = k + 1",
		},
		{
			name:       "mutable_allocation_length",
			aDecl:      "var n: Int = 9\n    var a: []i32 = core.make_i32(n)",
			rowGuard:   "row < 3",
			kGuard:     "k < 3",
			aLoadIndex: "row * 3 + k",
			rowInc:     "row = row + 1",
			kInc:       "k = k + 1",
		},
		{
			name:       "non_unit_k_increment",
			aDecl:      "var a: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			kGuard:     "k < 3",
			aLoadIndex: "row * 3 + k",
			rowInc:     "row = row + 1",
			kInc:       "k = k + 2",
		},
		{
			name:       "non_strict_k_guard",
			aDecl:      "var a: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			kGuard:     "k <= 2",
			aLoadIndex: "row * 3 + k",
			rowInc:     "row = row + 1",
			kInc:       "k = k + 1",
		},
		{
			name:       "base_reassignment_before_load",
			aDecl:      "var a: []i32 = core.make_i32(9)",
			rowGuard:   "row < 3",
			kGuard:     "k < 3",
			aLoadIndex: "row * 3 + k",
			rowInc:     "row = row + 1",
			kInc:       "k = k + 1",
			beforeLoad: "a = core.make_i32(9)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checked := checkedProgram(t, matrixAffineLoadPLIRProgram(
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
			prog, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("FromCheckedProgram: %v", err)
			}
			if err := VerifyProgram(prog); err != nil {
				t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
			}
			fn := findFunction(t, prog, "main")
			if got := affineProofTermsForBase(fn, "a"); len(got) != 0 {
				t.Fatalf(
					"%s: invalid a load shape received affine load proof terms: %#v\n%s",
					tt.name,
					got,
					FormatText(prog),
				)
			}
			for _, use := range fn.ProofUses {
				if strings.HasPrefix(use.ProofID, "proof:affine-const:row_k:a:") {
					t.Fatalf(
						"%s: invalid a load shape received affine proof use: %+v\n%s",
						tt.name,
						use,
						FormatText(prog),
					)
				}
			}
			for _, candidate := range fn.ProofTerms {
				if strings.HasPrefix(candidate.ID, "proof:affine-const:") &&
					(candidate.SubjectBaseID == "" || !strings.Contains(
						candidate.ID,
						":"+candidate.SubjectBaseID+":",
					)) {
					t.Fatalf(
						"%s: affine proof id is not base-specific: %+v",
						tt.name,
						candidate,
					)
				}
			}
			bTerms := affineProofTermsForBase(fn, "b")
			if len(bTerms) > 1 {
				t.Fatalf(
					"%s: want at most one b affine proof, got %#v\n%s",
					tt.name,
					bTerms,
					FormatText(prog),
				)
			}
			if len(bTerms) == 1 {
				bTerm := bTerms[0]
				if bTerm.IndexValueID != "local:k * 3 + col" ||
					bTerm.Operation != "index_load" ||
					bTerm.Range != "k * 3 + col in [0, b.len)" ||
					!strings.HasPrefix(bTerm.ID, "proof:affine-const:k_col:b:") {
					t.Fatalf(
						"%s: b affine proof should be the valid k_col/b proof, got %+v",
						tt.name,
						bTerm,
					)
				}
			}
		})
	}
}

func TestFromCheckedProgramRejectsInvalidMatrixAffineConstStoreProofs(t *testing.T) {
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
			checked := checkedProgram(
				t,
				matrixAffinePLIRProgram(
					tt.cDecl,
					tt.rowGuard,
					tt.colGuard,
					tt.storeIndex,
					tt.rowInc,
					tt.colInc,
					tt.beforeStore,
				),
			)
			prog, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("FromCheckedProgram: %v", err)
			}
			if err := VerifyProgram(prog); err != nil {
				t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
			}
			fn := findFunction(t, prog, "main")
			if _, ok := affineProofTermFor(fn, "c", "index_store"); ok {
				t.Fatalf(
					"%s: invalid affine store shape received c store proof metadata:\n%s",
					tt.name,
					FormatText(prog),
				)
			}
		})
	}
}

func TestFromCheckedProgramPropagatesImmutableLocalConstAllocationLength(t *testing.T) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 256
    var xs: []i32 = make_i32(n)
    return xs.len
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "main")
	xs := findValue(t, fn, "alloc_intent:xs")
	if xs.Alloc == nil {
		t.Fatalf("xs alloc intent missing: %#v", xs)
	}
	if !xs.Alloc.LengthConstKnown || xs.Alloc.LengthConst != 256 {
		t.Fatalf(
			"xs length const = known:%v value:%d, want known:256",
			xs.Alloc.LengthConstKnown,
			xs.Alloc.LengthConst,
		)
	}
	if xs.Alloc.LengthExpr != "n" {
		t.Fatalf("xs length expr = %q, want n", xs.Alloc.LengthExpr)
	}
}

func TestFromCheckedProgramDoesNotRecordMutableAllocationLengthAliasWhileRangeProof(
	t *testing.T,
) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, mem:
    var n: Int = 4
    var xs: []i32 = make_i32(n)
    var total = 0
    var i = 0
    while i < n:
        total = total + xs[i]
        i = i + 1
    return total
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "main")
	if len(fn.ProofGuards) != 0 || len(fn.ProofUses) != 0 {
		t.Fatalf(
			"mutable allocation length alias should not receive proof guards/uses: %#v %#v",
			fn.ProofGuards,
			fn.ProofUses,
		)
	}
	for _, fact := range fn.RangeFacts {
		if fact.Upper.Symbol == "xs.len" {
			t.Fatalf(
				"mutable allocation length alias received xs.len range fact: %#v",
				fact,
			)
		}
	}
}

func TestFromCheckedProgramKeepsMutableLocalAllocationLengthRuntimeGuarded(
	t *testing.T,
) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, mem:
    var n: Int = 256
    var xs: []i32 = make_i32(n)
    return xs.len
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "main")
	xs := findValue(t, fn, "alloc_intent:xs")
	if xs.Alloc == nil {
		t.Fatalf("xs alloc intent missing: %#v", xs)
	}
	if xs.Alloc.LengthConstKnown {
		t.Fatalf(
			"mutable xs length const = known:%v value:%d, want runtime guarded",
			xs.Alloc.LengthConstKnown,
			xs.Alloc.LengthConst,
		)
	}
}

func TestAllocationLengthAliasRejectsMutableMakeLengthBuiltins(t *testing.T) {
	for _, tc := range []struct {
		name      string
		sliceType string
	}{
		{name: "make_u8", sliceType: "[]u8"},
		{name: "make_u16", sliceType: "[]u16"},
		{name: "make_i32", sliceType: "[]i32"},
		{name: "make_bool", sliceType: "[]bool"},
		{name: "core.make_u8", sliceType: "[]u8"},
		{name: "core.make_u16", sliceType: "[]u16"},
		{name: "core.make_i32", sliceType: "[]i32"},
		{name: "core.make_bool", sliceType: "[]bool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked := checkedProgram(t, strings.NewReplacer(
				"$TYPE", tc.sliceType,
				"$BUILTIN", tc.name,
			).Replace(`
func main() -> Int
uses alloc, mem:
    var n: Int = 256
    var xs: $TYPE = $BUILTIN(n)
    return xs.len
`))
			prog, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("FromCheckedProgram: %v", err)
			}
			if err := VerifyProgram(prog); err != nil {
				t.Fatalf("VerifyProgram: %v", err)
			}
			xs := findValue(t, findFunction(t, prog, "main"), "alloc_intent:xs")
			if xs.Alloc == nil {
				t.Fatalf("xs alloc intent missing: %#v", xs)
			}
			if xs.Alloc.LengthConstKnown {
				t.Fatalf(
					"%s mutable length const = known:%v value:%d, want runtime guarded",
					tc.name,
					xs.Alloc.LengthConstKnown,
					xs.Alloc.LengthConst,
				)
			}
		})
	}
}

func TestFromCheckedProgramRecordsViewEndAliasWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.ProofGuards) != 1 || fn.ProofGuards[0].Condition != "i < end" {
		t.Fatalf(
			"view end alias proof guards = %#v, want one i < end while guard",
			fn.ProofGuards,
		)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf(
			"view end alias proof uses = %#v, want one index load use",
			fn.ProofUses,
		)
	}
	if len(fn.RangeFacts) != 1 || fn.RangeFacts[0].Upper.Symbol != "view.len" ||
		fn.RangeFacts[0].InclusiveUpper {
		t.Fatalf(
			"view end alias range facts = %#v, want exclusive upper view.len",
			fn.RangeFacts,
		)
	}
}

func TestFromCheckedProgramRecordsAliasWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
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

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	fn := findFunction(t, prog, "sum")
	if len(fn.ProofGuards) != 1 || fn.ProofGuards[0].Condition != "i < ys.len" {
		t.Fatalf(
			"alias proof guards = %#v, want one ys.len range guard",
			fn.ProofGuards,
		)
	}
	if len(fn.ProofUses) != 1 {
		t.Fatalf("alias proof uses = %#v, want one index load use", fn.ProofUses)
	}
	if len(fn.RangeFacts) != 1 || fn.RangeFacts[0].Upper.Symbol != "ys.len" {
		t.Fatalf("alias range facts = %#v, want upper ys.len", fn.RangeFacts)
	}
}

func TestRawSliceAliasWhileLoopDoesNotReceiveIndexRangeFact(t *testing.T) {
	checked := checkedProgram(t, `
func sum_raw(xs: []u8) -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let view: []u8 = core.raw_slice_u8_from_parts(xs.ptr, xs.len, mem)
        let alias: []u8 = view
        var total = 0
        var i = 0
        while i < alias.len:
            total = total + alias[i]
            i = i + 1
        return total
    return 0

func main() -> Int
uses alloc, capability, mem:
    var xs: []u8 = make_u8(1)
    xs[0] = 1
    return sum_raw(xs)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	fn := findFunction(t, prog, "sum_raw")
	unknownLocals := map[string]bool{}
	for _, fact := range fn.Facts {
		if fact.Kind == FactIndexInRange {
			t.Fatalf(
				"raw alias loop must not receive index_in_range fact: %#v",
				fn.Facts,
			)
		}
		if fact.Kind == FactProvenanceKnown &&
			(fact.ValueID == "local:view" || fact.ValueID == "local:alias") {
			t.Fatalf(
				"raw alias local must not receive provenance_known fact: %#v",
				fact,
			)
		}
		if fact.Kind == FactProvenanceUnknown &&
			(fact.ValueID == "local:view" || fact.ValueID == "local:alias") {
			unknownLocals[fact.ValueID] = true
		}
	}
	if len(fn.ProofGuards) != 0 || len(fn.RangeFacts) != 0 {
		t.Fatalf(
			"raw alias loop must not receive proof metadata: guards=%#v ranges=%#v",
			fn.ProofGuards,
			fn.RangeFacts,
		)
	}
	for _, valueID := range []string{"local:view", "local:alias"} {
		if !unknownLocals[valueID] {
			t.Fatalf(
				"raw alias local %s should record conservative unknown provenance: %#v",
				valueID,
				fn.Facts,
			)
		}
	}
}

func TestBranchJoinInvalidAliasDoesNotReceiveWhileRangeProof(t *testing.T) {
	checked := checkedProgram(t, `
func sum_join(flag: Int) -> Int
uses mem:
    var alias: String = "abc"
    if flag:
        alias = core.string_window("abc", 4, 0)
    else:
        alias = "abc"
    var total = 0
    var i = 0
    while i < alias.len:
        total = total + alias[i]
        i = i + 1
    return total

func main() -> Int
uses mem:
    return sum_join(1)
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	fn := findFunction(t, prog, "sum_join")
	for _, fact := range fn.Facts {
		if fact.Kind == FactIndexInRange {
			t.Fatalf(
				"branch-joined invalid alias must not receive index_in_range fact: %#v",
				fn.Facts,
			)
		}
	}
	if len(fn.ProofGuards) != 0 || len(fn.RangeFacts) != 0 {
		t.Fatalf(
			"branch-joined invalid alias must not receive proof metadata: guards=%#v ranges=%#v",
			fn.ProofGuards,
			fn.RangeFacts,
		)
	}
}

func TestVerifierRejectsUnknownProofUse(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "bad",
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Succs: []string{"body"},
				Ops:   []string{"op0"},
			},
			{ID: "body", Kind: "body", Preds: []string{"entry"}, Ops: []string{"op1"}},
		},
		Ops: []Operation{
			{ID: "op0", Kind: OpGuard, Block: "entry"},
			{ID: "op1", Kind: OpIndexLoad, Block: "body"},
		},
		ProofUses: []ProofUse{{
			ProofID: "proof:missing",
			Block:   "body",
			OpID:    "op1",
			UseKind: "bounds_check",
		}},
	}}}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "unknown proof id") {
		t.Fatalf("VerifyProgram error = %v, want unknown proof id", err)
	}
}

func TestVerifierRejectsNonDominatingProofUse(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "bad",
		Values: []Value{{
			ID:         "local:i",
			Type:       "i32",
			Provenance: Provenance{Kind: ProvenanceStack, Root: "i"},
		}},
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Succs: []string{"then", "sibling"},
			},
			{
				ID:    "then",
				Kind:  "then",
				Preds: []string{"entry"},
				Ops:   []string{"op0"},
				Succs: []string{"join"},
			},
			{
				ID:    "sibling",
				Kind:  "else",
				Preds: []string{"entry"},
				Ops:   []string{"op1"},
				Succs: []string{"join"},
			},
			{ID: "join", Kind: "join", Preds: []string{"then", "sibling"}, Exit: true},
		},
		Ops: []Operation{
			{ID: "op0", Kind: OpGuard, Block: "then"},
			{ID: "op1", Kind: OpIndexLoad, Block: "sibling"},
		},
		Facts: []Fact{{
			ID:      "f0",
			Kind:    FactIndexInRange,
			ValueID: "local:i",
			Range:   "0..xs.len",
			ProofID: "proof:branch",
			Source:  "test:1:1",
		}},
		ProofGuards: []ProofGuard{{
			ID:        "proof:branch",
			Kind:      "range",
			Block:     "then",
			OpID:      "op0",
			Condition: "i < xs.len",
		}},
		ProofUses: []ProofUse{{
			ProofID: "proof:branch",
			Block:   "sibling",
			OpID:    "op1",
			UseKind: "bounds_check",
		}},
	}}}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "does not dominate") {
		t.Fatalf("VerifyProgram error = %v, want non-dominating proof rejection", err)
	}
}

func TestVerifierRejectsInvertedRangeFact(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "bad",
		RangeFacts: []RangeFact{{
			Value:          "i",
			Lower:          Bound{Kind: BoundConst, Const: 2},
			Upper:          Bound{Kind: BoundConst, Const: 1},
			InclusiveLower: true,
			InclusiveUpper: true,
			Source:         "test:1:1",
			ProofID:        "proof:range",
		}},
	}}}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "lower bound exceeds upper bound") {
		t.Fatalf("VerifyProgram error = %v, want inverted range rejection", err)
	}
}

func TestInvalidStringWindowLoopDoesNotReceiveIndexRangeFact(t *testing.T) {
	checked := checkedProgram(t, `
func sum_bad() -> Int:
    var total = 0
    for ch in core.string_window("abc", 4, 0):
        total = total + ch
    return total

func main() -> Int:
    return 0
`)

	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	fn := findFunction(t, prog, "sum_bad")
	for _, fact := range fn.Facts {
		if fact.Kind == FactIndexInRange {
			t.Fatalf(
				"invalid view loop must not receive index_in_range fact: %#v",
				fn.Facts,
			)
		}
	}
}

func TestVerifierRejectsLenStableWithoutKnownProvenance(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "bad",
		Values: []Value{{
			ID:         "v0",
			Type:       "[]u8",
			Region:     "r0",
			Provenance: Provenance{Kind: ProvenanceUnknown},
		}},
		Facts: []Fact{{
			ID:      "f0",
			Kind:    FactLenStable,
			ValueID: "v0",
		}},
	}}}
	err := VerifyProgram(prog)
	if err == nil ||
		!strings.Contains(err.Error(), "len_stable requires known provenance") {
		t.Fatalf("VerifyProgram error = %v", err)
	}
}

func TestVerifierRejectsNoAliasWithoutExclusiveMutableBorrow(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "bad",
		Values: []Value{{
			ID:         "param:xs",
			Kind:       ValueParam,
			Type:       "[]u8",
			Provenance: Provenance{Kind: ProvenanceParam, Root: "param:xs"},
			Lifetime:   Lifetime{Birth: "entry", Death: "return", Owner: "xs"},
			Borrow:     BorrowImm,
		}},
		Facts: []Fact{{
			ID:      "f0",
			Kind:    FactNoAlias,
			ValueID: "param:xs",
			Reason:  "forged immutable alias claim",
		}},
	}}}
	err := VerifyProgram(prog)
	if err == nil ||
		!strings.Contains(err.Error(), "no_alias requires mutable borrow") {
		t.Fatalf(
			"VerifyProgram error = %v, want no_alias mutable-borrow rejection",
			err,
		)
	}
}
