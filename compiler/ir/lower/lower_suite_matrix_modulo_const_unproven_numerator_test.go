package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/sema/semantics"
)

func TestMatrixModuloConstUnprovenNumeratorKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func pick(r: Int) -> Int
uses alloc, mem:
    var c: []i32 = core.make_i32(9)
    return c[r % 9]

func main() -> Int
uses alloc, mem:
    return pick(0)
`)
	fn := findIRFunc(t, prog, "pick")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"unproven modulo numerator should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"unproven modulo numerator unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestModuloMutableAllocationLengthAliasKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var n: Int = 4096
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    i = 0
    while i < 8:
        let idx: Int = (i * 17) % n
        total = total + xs[idx]
        i = i + 1
    return total
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"mutable modulo divisor should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"mutable modulo divisor unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestModuloWrongDivisorKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    let m: Int = 1024
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    i = 0
    while i < 8:
        let idx: Int = (i * 17) % m
        total = total + xs[idx]
        i = i + 1
    return total
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"wrong modulo divisor should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"wrong modulo divisor unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestModuloBaseReassignmentBeforeLoadKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    let n: Int = 4096
    let m: Int = 2
    var xs: []i32 = core.make_i32(n)
    var ys: []i32 = core.make_i32(m)
    var i: Int = 0
    while i < n:
        xs[i] = i % 97
        i = i + 1
    var total: Int = 0
    i = 0
    while i < 8:
        let idx: Int = (i * 17) % n
        xs = ys.borrow()
        total = total + xs[idx]
        i = i + 1
    return total
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"base reassignment before modulo load should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"base reassignment before modulo load unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestModuloInoutMutationBeforeLoadKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func touch(view: inout []i32) -> Int
uses mem:
    return view.len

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
    while i < 8:
        let idx: Int = (i * 17) % n
        touch(xs)
        total = total + xs[idx]
        i = i + 1
    return total
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"inout mutation before modulo load should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"inout mutation before modulo load unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestWhileMutableAllocationLengthAliasKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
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
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"mutable allocation length alias should keep one checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"mutable allocation length alias unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestP55AllocationTetraLiteralZeroUsesProofTaggedStoreAndUncheckedLoad(
	t *testing.T,
) {
	prog := lowerProofFileProgram(t, `
module p25.allocation

func main() -> Int
uses alloc, mem:
    var checksum: Int = 0
    var r: Int = 0
    while r < 1024:
        var xs: []i32 = core.make_i32(32)
        xs[0] = r
        checksum = checksum + xs[0]
        r = r + 1
    if checksum > 0:
        return 0
    return 1
`)
	fn := findIRFunc(t, prog, "p25.allocation.main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"allocation_tetra shape should have one i32 store instruction: %#v",
			fn.Instrs,
		)
	}
	if countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"allocation_tetra literal-zero store should be proof-tagged: %#v",
			fn.Instrs,
		)
	}
	storeProofID := firstProofID(fn, ir.IRIndexStoreI32)
	if !strings.HasPrefix(storeProofID, "proof:allocation-zero:literal0:xs:") {
		t.Fatalf(
			"allocation_tetra store proof id = %q, want allocation-zero literal0 proof; instrs=%#v",
			storeProofID,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"allocation_tetra literal-zero load should not keep checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 1 {
		t.Fatalf(
			"allocation_tetra literal-zero load should be one proof-tagged unchecked i32 load: %#v",
			fn.Instrs,
		)
	}
	loadProofID := firstProofID(fn, ir.IRIndexLoadI32Unchecked)
	if !strings.HasPrefix(loadProofID, "proof:allocation-zero:literal0:xs:") {
		t.Fatalf(
			"allocation_tetra load proof id = %q, want allocation-zero literal0 proof; instrs=%#v",
			loadProofID,
			fn.Instrs,
		)
	}
}

func TestP55AllocationTetraPLIRRecordsLiteralZeroProofUses(t *testing.T) {
	prog := proofPLIRFileProgram(t, `
module p25.allocation

func main() -> Int
uses alloc, mem:
    var checksum: Int = 0
    var r: Int = 0
    while r < 1024:
        var xs: []i32 = core.make_i32(32)
        xs[0] = r
        checksum = checksum + xs[0]
        r = r + 1
    if checksum > 0:
        return 0
    return 1
`)

	fn := findPLIRFunc(t, prog, "p25.allocation.main")
	termsByOperation := map[string]plir.ProofTerm{}
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:allocation-zero:literal0:xs:") {
			termsByOperation[term.Operation] = term
		}
	}
	if len(termsByOperation) != 2 {
		t.Fatalf(
			"allocation_tetra should have store/load literal-zero proof terms, got %#v\n%s",
			fn.ProofTerms,
			plir.FormatText(prog),
		)
	}
	for _, operation := range []string{"index_store", "index_load"} {
		term := termsByOperation[operation]
		if term.ID == "" ||
			term.SubjectBaseID != "xs" ||
			term.IndexValueID != "local:0" ||
			term.Range != "0 in [0, xs.len)" ||
			!containsStringValue(term.FactsUsed, "allocation_literal_zero") ||
			!containsStringValue(term.FactsUsed, "allocation_length_positive") {
			t.Fatalf("allocation literal-zero %s proof term = %+v", operation, term)
		}

		guard, ok := plirProofGuardForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing allocation literal-zero proof guard for %s/%s: %#v",
				operation,
				term.ID,
				fn.ProofGuards,
			)
		}
		if guard.Kind != "range" ||
			!strings.Contains(guard.Condition, "0 < xs.len") ||
			!strings.Contains(guard.Condition, "xs.len == 32") ||
			guard.Reason != "allocation literal-zero length proof" {
			t.Fatalf("allocation literal-zero %s proof guard = %+v", operation, guard)
		}

		use, ok := plirProofUseForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing allocation literal-zero proof use for %s/%s: %#v",
				operation,
				term.ID,
				fn.ProofUses,
			)
		}
		if !plir.Dominates(fn, guard.Block, use.Block) {
			t.Fatalf(
				"allocation literal-zero guard block %s should dominate use block %s in %+v",
				guard.Block,
				use.Block,
				fn.Dominators,
			)
		}
		op, ok := plirOperationForID(fn, use.OpID)
		if !ok || string(op.Kind) != operation || len(op.Inputs) < 2 ||
			op.Inputs[0] != "xs" ||
			op.Inputs[1] != "0" {
			t.Fatalf(
				"allocation literal-zero proof use should target %s op, use=%+v op=%+v",
				operation,
				use,
				op,
			)
		}

		rangeFact, ok := plirRangeFactForProofID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing allocation literal-zero range fact for %s/%s: %#v",
				operation,
				term.ID,
				fn.RangeFacts,
			)
		}
		if rangeFact.Value != "local:0" ||
			rangeFact.Lower != (plir.Bound{Kind: plir.BoundConst, Const: 0}) ||
			rangeFact.Upper != (plir.Bound{Kind: plir.BoundSymbol, Symbol: "xs.len"}) ||
			!rangeFact.InclusiveLower ||
			rangeFact.InclusiveUpper ||
			!containsStringValue(rangeFact.Derivation, "allocation_literal_zero") ||
			!containsStringValue(rangeFact.Derivation, "allocation_length_positive") {
			t.Fatalf(
				"allocation literal-zero %s range fact = %+v",
				operation,
				rangeFact,
			)
		}
	}
}

func TestP58RegionIslandLiteralZeroUsesProofTaggedStoreAndUncheckedLoad(t *testing.T) {
	prog := lowerProofFileProgram(t, `
module p25.region_island_allocation

func main() -> Int
uses alloc, islands, mem:
    var checksum: Int = 0
    var r: Int = 0
    while r < 256:
        island(256) as isl:
            var xs: []i32 = core.island_make_i32(isl, 16)
            xs[0] = r
            checksum = checksum + xs[0]
        r = r + 1
    if checksum > 0:
        return 0
    return 1
`)
	fn := findIRFunc(t, prog, "p25.region_island_allocation.main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"region_island_allocation shape should have one i32 store instruction: %#v",
			fn.Instrs,
		)
	}
	if countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"region_island_allocation literal-zero store should be proof-tagged: %#v",
			fn.Instrs,
		)
	}
	storeProofID := firstProofID(fn, ir.IRIndexStoreI32)
	if !strings.HasPrefix(storeProofID, "proof:allocation-zero:literal0:xs:") {
		t.Fatalf(
			"region_island_allocation store proof id = %q, want allocation-zero literal0 proof; instrs=%#v",
			storeProofID,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"region_island_allocation literal-zero load should not keep checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 1 {
		t.Fatalf(
			"region_island_allocation literal-zero load should be one proof-tagged unchecked i32 load: %#v",
			fn.Instrs,
		)
	}
	loadProofID := firstProofID(fn, ir.IRIndexLoadI32Unchecked)
	if !strings.HasPrefix(loadProofID, "proof:allocation-zero:literal0:xs:") {
		t.Fatalf(
			"region_island_allocation load proof id = %q, want allocation-zero literal0 proof; instrs=%#v",
			loadProofID,
			fn.Instrs,
		)
	}
}

func TestP58RegionIslandLiteralZeroPLIRRecordsIslandProofUses(t *testing.T) {
	prog := proofPLIRFileProgram(t, `
module p25.region_island_allocation

func main() -> Int
uses alloc, islands, mem:
    var checksum: Int = 0
    var r: Int = 0
    while r < 256:
        island(256) as isl:
            var xs: []i32 = core.island_make_i32(isl, 16)
            xs[0] = r
            checksum = checksum + xs[0]
        r = r + 1
    if checksum > 0:
        return 0
    return 1
`)

	fn := findPLIRFunc(t, prog, "p25.region_island_allocation.main")
	termsByOperation := map[string]plir.ProofTerm{}
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:allocation-zero:literal0:xs:") {
			termsByOperation[term.Operation] = term
		}
	}
	if len(termsByOperation) != 2 {
		t.Fatalf(
			"region_island_allocation should have store/load literal-zero proof terms, got %#v\n%s",
			fn.ProofTerms,
			plir.FormatText(prog),
		)
	}
	for _, operation := range []string{"index_store", "index_load"} {
		term := termsByOperation[operation]
		if term.ID == "" ||
			term.SubjectBaseID != "xs" ||
			term.IndexValueID != "local:0" ||
			term.Range != "0 in [0, xs.len)" ||
			term.IslandID != "island:isl" ||
			term.Epoch <= 0 ||
			term.BaseID == "" ||
			!containsStringValue(term.FactsUsed, "allocation_literal_zero") ||
			!containsStringValue(term.FactsUsed, "allocation_length_positive") {
			t.Fatalf(
				"region island allocation literal-zero %s proof term = %+v",
				operation,
				term,
			)
		}

		guard, ok := plirProofGuardForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing region island allocation literal-zero proof guard for %s/%s: %#v",
				operation,
				term.ID,
				fn.ProofGuards,
			)
		}
		if guard.Kind != "range" ||
			!strings.Contains(guard.Condition, "0 < xs.len") ||
			!strings.Contains(guard.Condition, "xs.len == 16") ||
			guard.Reason != "allocation literal-zero length proof" {
			t.Fatalf(
				"region island allocation literal-zero %s proof guard = %+v",
				operation,
				guard,
			)
		}

		use, ok := plirProofUseForID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing region island allocation literal-zero proof use for %s/%s: %#v",
				operation,
				term.ID,
				fn.ProofUses,
			)
		}
		if !plir.Dominates(fn, guard.Block, use.Block) {
			t.Fatalf(
				"region island allocation literal-zero guard block %s should dominate use block %s in %+v",
				guard.Block,
				use.Block,
				fn.Dominators,
			)
		}
		op, ok := plirOperationForID(fn, use.OpID)
		if !ok || string(op.Kind) != operation || len(op.Inputs) < 2 ||
			op.Inputs[0] != "xs" ||
			op.Inputs[1] != "0" {
			t.Fatalf(
				"region island allocation literal-zero proof use should target %s op, use=%+v op=%+v",
				operation,
				use,
				op,
			)
		}

		rangeFact, ok := plirRangeFactForProofID(fn, term.ID)
		if !ok {
			t.Fatalf(
				"missing region island allocation literal-zero range fact for %s/%s: %#v",
				operation,
				term.ID,
				fn.RangeFacts,
			)
		}
		if rangeFact.Value != "local:0" ||
			rangeFact.Lower != (plir.Bound{Kind: plir.BoundConst, Const: 0}) ||
			rangeFact.Upper != (plir.Bound{Kind: plir.BoundSymbol, Symbol: "xs.len"}) ||
			!rangeFact.InclusiveLower ||
			rangeFact.InclusiveUpper ||
			!containsStringValue(rangeFact.Derivation, "allocation_literal_zero") ||
			!containsStringValue(rangeFact.Derivation, "allocation_length_positive") {
			t.Fatalf(
				"region island allocation literal-zero %s range fact = %+v",
				operation,
				rangeFact,
			)
		}
	}
}

func TestP55AllocationLiteralZeroMutableLengthKeepsChecks(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, mem:
    var n: Int = 32
    var xs: []i32 = core.make_i32(n)
    xs[0] = 7
    return xs[0]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 ||
		countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatalf(
			"mutable allocation length literal-zero store should keep checked store: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 ||
		countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"mutable allocation length literal-zero load should keep checked load: %#v",
			fn.Instrs,
		)
	}
}

func TestP55AllocationLiteralZeroInoutMutationKeepsChecks(t *testing.T) {
	prog := lowerProofProgram(t, `
func touch(view: inout []i32) -> Int
uses mem:
    return view.len

func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(32)
    touch(xs)
    xs[0] = 7
    return xs[0]
`)
	fn := findIRFunc(t, prog, "main")
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 ||
		countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
		t.Fatalf(
			"inout mutation before literal-zero store should keep checked store: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 ||
		countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"inout mutation before literal-zero load should keep checked load: %#v",
			fn.Instrs,
		)
	}
}

func TestP55AllocationNonzeroOrOutOfRangeLiteralKeepsChecks(t *testing.T) {
	tests := []struct {
		name   string
		length string
		index  string
	}{
		{name: "nonzero_literal", length: "32", index: "1"},
		{name: "zero_length_literal_zero", length: "0", index: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofProgram(t, strings.NewReplacer(
				"$LENGTH", tt.length,
				"$INDEX", tt.index,
			).Replace(`
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32($LENGTH)
    xs[$INDEX] = 7
    return xs[$INDEX]
`))
			fn := findIRFunc(t, prog, "main")
			if countInstrKind(fn, ir.IRIndexStoreI32) != 1 ||
				countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
				t.Fatalf("%s store should keep checked store: %#v", tt.name, fn.Instrs)
			}
			if countInstrKind(fn, ir.IRIndexLoadI32) != 1 ||
				countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
				t.Fatalf("%s load should keep checked load: %#v", tt.name, fn.Instrs)
			}
		})
	}
}

func TestP58RegionIslandLiteralZeroNegativeCasesKeepChecks(t *testing.T) {
	tests := []struct {
		name       string
		lengthDecl string
		makeLength string
		index      string
	}{
		{name: "zero_length_literal_zero", makeLength: "0", index: "0"},
		{
			name:       "dynamic_length_literal_zero",
			lengthDecl: "var n: Int = 16",
			makeLength: "n",
			index:      "0",
		},
		{name: "nonzero_literal", makeLength: "16", index: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := lowerProofFileProgram(t, strings.NewReplacer(
				"$LENGTH_DECL", tt.lengthDecl,
				"$MAKE_LENGTH", tt.makeLength,
				"$INDEX", tt.index,
			).Replace(`
module p58.region_island_negative

func main() -> Int
uses alloc, islands, mem:
    island(256) as isl:
        $LENGTH_DECL
        var xs: []i32 = core.island_make_i32(isl, $MAKE_LENGTH)
        xs[$INDEX] = 7
        return xs[$INDEX]
    return 0
`))
			fn := findIRFunc(t, prog, "p58.region_island_negative.main")
			if countInstrKind(fn, ir.IRIndexStoreI32) != 1 ||
				countProofTaggedInstrKind(fn, ir.IRIndexStoreI32) != 0 {
				t.Fatalf("%s store should keep checked store: %#v", tt.name, fn.Instrs)
			}
			if countInstrKind(fn, ir.IRIndexLoadI32) != 1 ||
				countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
				t.Fatalf("%s load should keep checked load: %#v", tt.name, fn.Instrs)
			}
		})
	}
}

func TestAllocationLengthAliasRejectsMutableMakeLengthBuiltins(t *testing.T) {
	for _, name := range []string{
		"make_u8", "make_u16", "make_i32", "make_bool",
		"core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool",
	} {
		t.Run(name, func(t *testing.T) {
			l := &lowerer{locals: map[string]semantics.LocalInfo{
				"n": {Mutable: true},
			}}
			_, ok := l.allocationLengthBoundLocal(&frontend.CallExpr{
				Name: name,
				Args: []frontend.Expr{&frontend.IdentExpr{Name: "n"}},
			})
			if ok {
				t.Fatalf(
					"allocationLengthBoundLocal(%s, mutable n) accepted mutable length",
					name,
				)
			}
		})
	}
}

func TestNonDominatingIfGuardKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func get(xs: []i32, i: Int) -> Int
uses mem:
    var j = i
    if j < xs.len:
        j = j + 0
    return xs[j]

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return get(xs, 0)
`)
	fn := findIRFunc(t, prog, "get")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf("non-dominating branch guard should keep checked load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"non-dominating branch guard unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestDominatingIfGuardWithZeroIndexUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func get(xs: []i32) -> Int
uses mem:
    var i = 0
    if i < xs.len:
        return xs[i]
    return 0

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 7
    return get(xs)
`)
	fn := findIRFunc(t, prog, "get")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"dominating if guard with zero index should remove checked load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:if:",
	) {
		t.Fatalf(
			"if unchecked load proof id = %q, want proof:if prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestDominatingIfGuardWithExplicitLowerBoundUsesProofTaggedUncheckedIndexLoad(
	t *testing.T,
) {
	prog := lowerProofProgram(t, `
func get(xs: []i32, i: Int) -> Int
uses mem:
    if i >= 0 && i < xs.len:
        return xs[i]
    return 0

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 7
    return get(xs, 0)
`)
	fn := findIRFunc(t, prog, "get")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"dominating if guard with explicit lower bound should remove checked load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:if:",
	) {
		t.Fatalf(
			"if lower-bound unchecked load proof id = %q, want proof:if prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestIfUpperGuardWithoutLowerBoundKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func get(xs: []i32, i: Int) -> Int
uses mem:
    if i < xs.len:
        return xs[i]
    return 0

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 7
    return get(xs, 0)
`)
	fn := findIRFunc(t, prog, "get")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"if upper guard without lower bound should keep checked load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"if upper guard without lower bound unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestNestedWhileLoopUsesInnerProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_nested(xs: []i32) -> Int
uses mem:
    var total = 0
    var i = 0
    while i < xs.len:
        var j = 0
        while j < xs.len:
            total = total + xs[j]
            j = j + 1
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return sum_nested(xs)
`)
	fn := findIRFunc(t, prog, "sum_nested")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf("nested while loop should remove checked inner load: %#v", fn.Instrs)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"nested while unchecked load proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestRawSliceWhileLoopKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_raw(xs: []u8) -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let view: []u8 = core.raw_slice_u8_from_parts(xs.ptr, xs.len, mem)
        var total = 0
        var i = 0
        while i < view.len:
            total = total + view[i]
            i = i + 1
        return total
    return 0

func main() -> Int
uses alloc, capability, mem:
    var xs: []u8 = make_u8(1)
    xs[0] = 1
    return sum_raw(xs)
`)
	fn := findIRFunc(t, prog, "sum_raw")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf("raw slice while loop should keep checked u8 load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"raw slice while loop unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestRawI32SliceWhileLoopKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_raw(xs: []i32) -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let view: []i32 = core.raw_slice_i32_from_parts(xs.ptr, xs.len, mem)
        var total = 0
        var i = 0
        while i < view.len:
            total = total + view[i]
            i = i + 1
        return total
    return 0

func main() -> Int
uses alloc, capability, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return sum_raw(xs)
`)
	fn := findIRFunc(t, prog, "sum_raw")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 1 {
		t.Fatalf(
			"raw i32 slice while loop should keep checked i32 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 0 {
		t.Fatalf(
			"raw i32 slice while loop unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestTextInsertBytesSourceLoopUsesProofTaggedUncheckedLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func insert_shape(buf: inout []u8, idx: Int, bytes: []u8) -> Int
uses mem:
    var i: Int = 0
    while i < bytes.len:
        buf[idx + i] = bytes[i]
        i = i + 1
    return i

func main() -> Int
uses alloc, mem:
    var buf: []u8 = make_u8(4)
    var bytes: []u8 = make_u8(2)
    bytes[0] = 79
    bytes[1] = 75
    return insert_shape(buf, 0, bytes)
`)
	fn := findIRFunc(t, prog, "insert_shape")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 0 {
		t.Fatalf(
			"insert_bytes source loop should not keep checked bytes[i] load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadU8Unchecked); !strings.HasPrefix(
		got,
		"proof:while:",
	) {
		t.Fatalf(
			"insert_bytes source loop proof id = %q, want proof:while prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexStoreU8) != 1 {
		t.Fatalf(
			"insert_bytes destination store should remain one checked buf[idx+i] store: %#v",
			fn.Instrs,
		)
	}
}

func TestRawSliceFromPartsLowersElementSizeShift(t *testing.T) {
	prog := lowerProofProgram(t, `
func main() -> Int
uses alloc, capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(16)
        let xs: []i32 = core.raw_slice_i32_from_parts(p, 2, mem)
        return xs.len
    return 0
`)
	fn := findIRFunc(t, prog, "main")
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRRawSliceFromParts {
			if instr.Imm != 2 {
				t.Fatalf(
					"raw_slice_i32_from_parts shift = %d, want 2: %#v",
					instr.Imm,
					fn.Instrs,
				)
			}
			return
		}
	}
	t.Fatalf("main missing IRRawSliceFromParts: %#v", fn.Instrs)
}

func TestRawSliceAliasWhileLoopKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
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
	fn := findIRFunc(t, prog, "sum_raw")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"raw slice alias while loop should keep checked u8 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"raw slice alias while loop unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestInvalidStringViewAliasLoopKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_bad() -> Int:
    let view: String = core.string_window("abc", 4, 0)
    let alias: String = view
    var total = 0
    var i = 0
    while i < alias.len:
        total = total + alias[i]
        i = i + 1
    return total

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "sum_bad")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"invalid String alias while loop should keep checked u8 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"invalid String alias while loop unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestBranchJoinInvalidAliasWhileLoopKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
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
	fn := findIRFunc(t, prog, "sum_join")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"branch-joined invalid alias while loop should keep checked u8 load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"branch-joined invalid alias while loop unexpectedly removed bounds check: %#v",
			fn.Instrs,
		)
	}
}

func TestForSliceWindowLoopUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    var total = 0
    for x in xs.window(1, 2):
        total = total + x
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(3)
    xs[0] = 1
    xs[1] = 2
    xs[2] = 3
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf("sum still contains checked i32 index load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadI32Unchecked) != 1 {
		t.Fatalf("sum missing unchecked i32 index load over window: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRSliceWindow) != 1 {
		t.Fatalf("sum missing slice window constructor IR: %#v", fn.Instrs)
	}
}

func TestForStringWindowLoopUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(text: String) -> Int
uses mem:
    var total = 0
    for ch in text.window(1, 3):
        total = total + ch
    return total

func main() -> Int
uses mem:
    let text: String = "abcdef"
    return sum(text)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 0 {
		t.Fatalf("sum still contains checked u8 index load: %#v", fn.Instrs)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 1 {
		t.Fatalf(
			"sum missing unchecked u8 index load over String window: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRSliceWindow) != 1 {
		t.Fatalf("sum missing String window constructor IR: %#v", fn.Instrs)
	}
}

func TestForSlicePrefixSuffixViewChainUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum(xs: []i32) -> Int
uses mem:
    let view: []i32 = xs.prefix(4).suffix(1)
    var total = 0
    for x in view:
        total = total + x
    return total

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(4)
    xs[0] = 1
    xs[1] = 2
    xs[2] = 3
    xs[3] = 4
    return sum(xs)
`)
	fn := findIRFunc(t, prog, "sum")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"safe prefix/suffix view chain should use unchecked load: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:for-collection",
	) {
		t.Fatalf(
			"view-chain for proof id = %q, want proof:for-collection prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestForInvalidIntermediateStringViewChainKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_bad_chain() -> Int:
    let view: String = core.string_suffix(core.string_window("abc", 4, 0), 0)
    var total = 0
    for ch in view:
        total = total + ch
    return total

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "sum_bad_chain")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"invalid intermediate String view chain should keep checked u8 index load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"invalid intermediate String view chain unexpectedly contains unchecked u8 index load: %#v",
			fn.Instrs,
		)
	}
}

func TestForRawSliceViewChainKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_raw_chain(xs: []u8) -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let raw: []u8 = core.raw_slice_u8_from_parts(xs.ptr, xs.len, mem)
        let view: []u8 = raw.prefix(1).suffix(0)
        var total = 0
        for x in view:
            total = total + x
        return total
    return 0

func main() -> Int
uses alloc, capability, mem:
    var xs: []u8 = make_u8(1)
    xs[0] = 1
    return sum_raw_chain(xs)
`)
	fn := findIRFunc(t, prog, "sum_raw_chain")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"raw-derived view chain should keep checked u8 index load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"raw-derived view chain unexpectedly contains unchecked u8 index load: %#v",
			fn.Instrs,
		)
	}
}

func TestForInvalidStringViewAliasKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_bad() -> Int:
    let view: String = core.string_window("abc", 4, 0)
    var total = 0
    for ch in view:
        total = total + ch
    return total

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "sum_bad")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"invalid String view alias for-loop should keep checked u8 index load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"invalid String view alias for-loop unexpectedly contains unchecked u8 index load: %#v",
			fn.Instrs,
		)
	}
}

func TestCopyLoopSourceLoadUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func copied_len(xs: []i32) -> Int
uses alloc, mem:
    let copied: []i32 = xs.copy()
    return copied.len

func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(1)
    xs[0] = 1
    return copied_len(xs)
`)
	fn := findIRFunc(t, prog, "copied_len")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"copy loop source load should be proof-tagged unchecked: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:copy-loop:",
	) {
		t.Fatalf(
			"copy loop proof id = %q, want proof:copy-loop prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestCopyIntoLoopSourceLoadUsesProofTaggedUncheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func copy_count(src: []i32, dst: inout []i32) -> Int
uses mem:
    return src.copy_into(dst)

func main() -> Int
uses alloc, mem:
    var src: []i32 = make_i32(1)
    var dst: []i32 = make_i32(1)
    src[0] = 1
    return copy_count(src, dst)
`)
	fn := findIRFunc(t, prog, "copy_count")
	if countInstrKind(fn, ir.IRIndexLoadI32) != 0 {
		t.Fatalf(
			"copy_into loop source load should be proof-tagged unchecked: %#v",
			fn.Instrs,
		)
	}
	if got := firstProofID(fn, ir.IRIndexLoadI32Unchecked); !strings.HasPrefix(
		got,
		"proof:copy-loop:",
	) {
		t.Fatalf(
			"copy_into loop proof id = %q, want proof:copy-loop prefix; instrs=%#v",
			got,
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexStoreI32) != 1 {
		t.Fatalf(
			"copy_into destination store should remain checked store: %#v",
			fn.Instrs,
		)
	}
}

func TestInvalidStringViewLoopKeepsCheckedIndexLoad(t *testing.T) {
	prog := lowerProofProgram(t, `
func sum_bad() -> Int:
    var total = 0
    for ch in core.string_window("abc", 4, 0):
        total = total + ch
    return total

func main() -> Int:
    return 0
`)
	fn := findIRFunc(t, prog, "sum_bad")
	if countInstrKind(fn, ir.IRIndexLoadU8) != 1 {
		t.Fatalf(
			"invalid String view loop should keep checked u8 index load: %#v",
			fn.Instrs,
		)
	}
	if countInstrKind(fn, ir.IRIndexLoadU8Unchecked) != 0 {
		t.Fatalf(
			"invalid String view loop unexpectedly contains unchecked u8 index load: %#v",
			fn.Instrs,
		)
	}
}

func findIRFunc(t *testing.T, prog *ir.IRProgram, name string) ir.IRFunc {
	t.Helper()
	for _, fn := range prog.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing IR function %s", name)
	return ir.IRFunc{}
}

func findPLIRFunc(t *testing.T, prog *plir.Program, name string) plir.Function {
	t.Helper()
	for _, fn := range prog.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing PLIR function %s", name)
	return plir.Function{}
}

func countInstrKind(fn ir.IRFunc, kind ir.IRInstrKind) int {
	total := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == kind {
			total++
		}
	}
	return total
}

func firstProofID(fn ir.IRFunc, kind ir.IRInstrKind) string {
	for _, instr := range fn.Instrs {
		if instr.Kind == kind {
			return instr.ProofID
		}
	}
	return ""
}

func proofIDsForKind(fn ir.IRFunc, kind ir.IRInstrKind) []string {
	var out []string
	for _, instr := range fn.Instrs {
		if instr.Kind == kind && instr.ProofID != "" {
			out = append(out, instr.ProofID)
		}
	}
	return out
}

func containsProofIDPrefix(ids []string, prefix string) bool {
	for _, id := range ids {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

func containsStringValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func plirProofGuardForID(fn plir.Function, id string) (plir.ProofGuard, bool) {
	for _, guard := range fn.ProofGuards {
		if guard.ID == id {
			return guard, true
		}
	}
	return plir.ProofGuard{}, false
}

func plirProofUseForID(fn plir.Function, id string) (plir.ProofUse, bool) {
	for _, use := range fn.ProofUses {
		if use.ProofID == id {
			return use, true
		}
	}
	return plir.ProofUse{}, false
}

func plirOperationForID(fn plir.Function, id string) (plir.Operation, bool) {
	for _, op := range fn.Ops {
		if op.ID == id {
			return op, true
		}
	}
	return plir.Operation{}, false
}

func plirRangeFactForProofID(fn plir.Function, id string) (plir.RangeFact, bool) {
	for _, fact := range fn.RangeFacts {
		if fact.ProofID == id {
			return fact, true
		}
	}
	return plir.RangeFact{}, false
}

func countProofTaggedInstrKind(fn ir.IRFunc, kind ir.IRInstrKind) int {
	total := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == kind && instr.ProofID != "" {
			total++
		}
	}
	return total
}

func countProofIDPrefixForKind(fn ir.IRFunc, kind ir.IRInstrKind, prefix string) int {
	total := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == kind && strings.HasPrefix(instr.ProofID, prefix) {
			total++
		}
	}
	return total
}

func matrixAffineStoreProgram(
	cDecl string,
	rowGuard string,
	colGuard string,
	storeIndex string,
	rowInc string,
	colInc string,
	beforeStore string,
) string {
	if beforeStore != "" {
		beforeStore = "\n            " + beforeStore
	}
	return strings.NewReplacer(
		"$C_DECL", cDecl,
		"$ROW_GUARD", rowGuard,
		"$COL_GUARD", colGuard,
		"$STORE_INDEX", storeIndex,
		"$ROW_INC", rowInc,
		"$COL_INC", colInc,
		"$BEFORE_STORE", beforeStore,
	).Replace(`
func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var b: []i32 = core.make_i32(9)
    $C_DECL
    var row: Int = 0
    while $ROW_GUARD:
        var col: Int = 0
        while $COL_GUARD:
            var k: Int = 0
            var total: Int = 0
            while k < 3:
                total = total + a[row * 3 + k] * b[k * 3 + col]
                k = k + 1$BEFORE_STORE
            c[$STORE_INDEX] = total
            $COL_INC
        $ROW_INC
    return 0
`)
}

func matrixAffineBLoadProgram(
	bDecl string,
	rowGuard string,
	colGuard string,
	kGuard string,
	bLoadIndex string,
	rowInc string,
	kInc string,
	colInc string,
	beforeLoad string,
) string {
	if beforeLoad != "" {
		beforeLoad = "\n                " + beforeLoad
	}
	return strings.NewReplacer(
		"$B_DECL", bDecl,
		"$ROW_GUARD", rowGuard,
		"$COL_GUARD", colGuard,
		"$K_GUARD", kGuard,
		"$B_LOAD_INDEX", bLoadIndex,
		"$ROW_INC", rowInc,
		"$K_INC", kInc,
		"$COL_INC", colInc,
		"$BEFORE_LOAD", beforeLoad,
	).Replace(`
func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    $B_DECL
    var c: []i32 = core.make_i32(9)
    var row: Int = 0
    while $ROW_GUARD:
        var col: Int = 0
        while $COL_GUARD:
            var k: Int = 0
            var total: Int = 0
            while $K_GUARD:$BEFORE_LOAD
                total = total + a[row * 3 + k] * b[$B_LOAD_INDEX]
                $K_INC
            c[row * 3 + col] = total
            $COL_INC
        $ROW_INC
    return 0
`)
}

func matrixAffineLoadProgram(
	aDecl string,
	cDecl string,
	rowGuard string,
	kGuard string,
	aLoadIndex string,
	colGuard string,
	storeIndex string,
	rowInc string,
	kInc string,
	colInc string,
	beforeLoad string,
) string {
	if beforeLoad != "" {
		beforeLoad = "\n                " + beforeLoad
	}
	return strings.NewReplacer(
		"$A_DECL", aDecl,
		"$C_DECL", cDecl,
		"$ROW_GUARD", rowGuard,
		"$K_GUARD", kGuard,
		"$A_LOAD_INDEX", aLoadIndex,
		"$COL_GUARD", colGuard,
		"$STORE_INDEX", storeIndex,
		"$ROW_INC", rowInc,
		"$K_INC", kInc,
		"$COL_INC", colInc,
		"$BEFORE_LOAD", beforeLoad,
	).Replace(`
func main() -> Int
uses alloc, mem:
    $A_DECL
    var b: []i32 = core.make_i32(9)
    $C_DECL
    var row: Int = 0
    while $ROW_GUARD:
        var col: Int = 0
        while $COL_GUARD:
            var k: Int = 0
            var total: Int = 0
            while $K_GUARD:$BEFORE_LOAD
                total = total + a[$A_LOAD_INDEX] * b[k * 3 + col]
                $K_INC
            c[$STORE_INDEX] = total
            $COL_INC
        $ROW_INC
    return 0
`)
}
