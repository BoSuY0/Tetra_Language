package plir

import (
	"fmt"
	"math/rand"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

// verifyCFGByCopiesForTest is the CFG check as it was before it stopped
// copying blocks and operations: every block and every operation goes into a
// map by value. verifyCFG and verifyCFGPositions are held to it.
func verifyCFGByCopiesForTest(fn Function) (map[string]BasicBlock, map[string]Operation, error) {
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block.ID == "" {
			return nil, nil, fmt.Errorf("plir verifier: %s has block with empty id", fn.Name)
		}
		if _, exists := blocks[block.ID]; exists {
			return nil, nil, fmt.Errorf("plir verifier: %s duplicate block %q", fn.Name, block.ID)
		}
		blocks[block.ID] = block
	}
	ops := make(map[string]Operation, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == "" {
			return nil, nil, fmt.Errorf("plir verifier: %s has operation with empty id", fn.Name)
		}
		if _, exists := ops[op.ID]; exists {
			return nil, nil, fmt.Errorf("plir verifier: %s duplicate operation %q", fn.Name, op.ID)
		}
		if op.Block != "" {
			if _, ok := blocks[op.Block]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s operation %q references unknown block %q",
					fn.Name, op.ID, op.Block,
				)
			}
		}
		ops[op.ID] = op
	}
	opOwner := make(map[string]string, len(fn.Ops))
	for _, block := range fn.Blocks {
		for _, pred := range block.Preds {
			if _, ok := blocks[pred]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown predecessor %q",
					fn.Name, block.ID, pred,
				)
			}
		}
		for _, succ := range block.Succs {
			if _, ok := blocks[succ]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown successor %q",
					fn.Name, block.ID, succ,
				)
			}
		}
		for _, opID := range block.Ops {
			op, ok := ops[opID]
			if !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown operation %q",
					fn.Name, block.ID, opID,
				)
			}
			if op.Block != "" && op.Block != block.ID {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q contains operation %q assigned to block %q",
					fn.Name, block.ID, opID, op.Block,
				)
			}
			if owner, duplicate := opOwner[opID]; duplicate {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s operation %q is listed by blocks %q and %q",
					fn.Name, opID, owner, block.ID,
				)
			}
			opOwner[opID] = block.ID
		}
	}
	if err := verifyCFGStructureByCopiesForTest(fn, blocks); err != nil {
		return nil, nil, err
	}
	return blocks, ops, nil
}

func verifyCFGStructureByCopiesForTest(fn Function, blocks map[string]BasicBlock) error {
	if len(fn.Blocks) == 0 {
		return nil
	}
	for _, block := range fn.Blocks {
		for _, succ := range block.Succs {
			if !containsString(blocks[succ].Preds, block.ID) {
				return fmt.Errorf(
					("plir verifier: %s block %q lists successor %q that does not " +
						"list it as a predecessor"),
					fn.Name, block.ID, succ,
				)
			}
		}
		for _, pred := range block.Preds {
			if !containsString(blocks[pred].Succs, block.ID) {
				return fmt.Errorf(
					("plir verifier: %s block %q lists predecessor %q that does not " +
						"list it as a successor"),
					fn.Name, block.ID, pred,
				)
			}
		}
	}
	entry := ""
	for _, block := range fn.Blocks {
		if !block.Entry {
			continue
		}
		if entry != "" {
			return fmt.Errorf(
				"plir verifier: %s has entry blocks %q and %q, want exactly one",
				fn.Name, entry, block.ID,
			)
		}
		entry = block.ID
	}
	if entry == "" {
		return fmt.Errorf("plir verifier: %s has no entry block", fn.Name)
	}
	if preds := blocks[entry].Preds; len(preds) != 0 {
		return fmt.Errorf(
			"plir verifier: %s entry block %q has predecessor %q", fn.Name, entry, preds[0],
		)
	}
	live := reachableCFGBlocksByCopiesForTest(blocks, []string{entry})
	deadRoots := []string(nil)
	for _, block := range fn.Blocks {
		if !live[block.ID] && len(block.Preds) == 0 {
			deadRoots = append(deadRoots, block.ID)
		}
	}
	reached := reachableCFGBlocksByCopiesForTest(blocks, deadRoots)
	for _, block := range fn.Blocks {
		if live[block.ID] || reached[block.ID] {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s block %q is unreachable from entry block %q and " +
				"from every dead continuation"),
			fn.Name, block.ID, entry,
		)
	}
	return nil
}

func reachableCFGBlocksByCopiesForTest(
	blocks map[string]BasicBlock,
	roots []string,
) map[string]bool {
	reached := make(map[string]bool, len(blocks))
	pending := append([]string(nil), roots...)
	for _, root := range roots {
		reached[root] = true
	}
	for len(pending) != 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, succ := range blocks[id].Succs {
			if reached[succ] {
				continue
			}
			reached[succ] = true
			pending = append(pending, succ)
		}
	}
	return reached
}

// linkCFGBlocksForTest adds the edge once, to both of its ends.
func linkCFGBlocksForTest(fn *Function, from, to int) {
	fromID, toID := fn.Blocks[from].ID, fn.Blocks[to].ID
	if containsString(fn.Blocks[from].Succs, toID) {
		return
	}
	fn.Blocks[from].Succs = append(fn.Blocks[from].Succs, toID)
	fn.Blocks[to].Preds = append(fn.Blocks[to].Preds, fromID)
}

// likelyValidCFGForTest draws a function whose graph is usually a valid one:
// an entry, blocks reached from earlier blocks, a few blocks with no way in
// (dead continuations), loops, and operations listed by their blocks.
func likelyValidCFGForTest(random *rand.Rand) Function {
	fn := Function{Name: "module.function"}
	blockCount := 1 + random.Intn(7)
	for index := 0; index < blockCount; index++ {
		fn.Blocks = append(fn.Blocks, BasicBlock{
			ID:     fmt.Sprintf("b%d", index),
			Kind:   "block",
			Entry:  index == 0,
			Exit:   random.Intn(3) == 0,
			Source: fmt.Sprintf("source %d", index),
		})
	}
	for index := 1; index < blockCount; index++ {
		if random.Intn(5) != 0 {
			linkCFGBlocksForTest(&fn, random.Intn(index), index)
		}
	}
	for extra := random.Intn(4); extra > 0 && blockCount > 1; extra-- {
		linkCFGBlocksForTest(&fn, random.Intn(blockCount), 1+random.Intn(blockCount-1))
	}
	for index, opCount := 0, random.Intn(9); index < opCount; index++ {
		owner := random.Intn(blockCount)
		op := Operation{
			ID:      fmt.Sprintf("o%d", index),
			Kind:    OpAssign,
			Note:    fmt.Sprintf("note %d", index),
			Outputs: []string{fmt.Sprintf("value%d", index)},
		}
		if random.Intn(3) != 0 {
			op.Block = fn.Blocks[owner].ID
		}
		fn.Ops = append(fn.Ops, op)
		if random.Intn(8) != 0 {
			fn.Blocks[owner].Ops = append(fn.Blocks[owner].Ops, op.ID)
		}
	}
	return fn
}

// breakCFGForTest makes one change of the kinds the CFG check exists to
// refuse. Some changes leave a valid graph; the reference decides.
func breakCFGForTest(random *rand.Rand, fn *Function) {
	block := func() *BasicBlock { return &fn.Blocks[random.Intn(len(fn.Blocks))] }
	op := func() *Operation { return &fn.Ops[random.Intn(len(fn.Ops))] }
	choice := random.Intn(22)
	if len(fn.Blocks) == 0 || (len(fn.Ops) == 0 && choice < 6) {
		return
	}
	switch choice {
	case 0:
		op().ID = ""
	case 1:
		op().ID = op().ID
	case 2:
		op().Block = "nowhere"
	case 3:
		op().Block = block().ID
	case 4:
		target := block()
		target.Ops = append(target.Ops, op().ID)
	case 5:
		target := block()
		target.Ops = append([]string{op().ID}, target.Ops...)
	case 6:
		block().ID = ""
	case 7:
		block().ID = block().ID
	case 8:
		target := block()
		target.Preds = append(target.Preds, "nowhere")
	case 9:
		target := block()
		target.Succs = append(target.Succs, "nowhere")
	case 10:
		target := block()
		target.Ops = append(target.Ops, "nowhere")
	case 11:
		if target := block(); len(target.Preds) != 0 {
			target.Preds = target.Preds[:len(target.Preds)-1]
		}
	case 12:
		if target := block(); len(target.Succs) != 0 {
			target.Succs = target.Succs[1:]
		}
	case 13:
		target := block()
		target.Entry = !target.Entry
	case 14:
		for index := range fn.Blocks {
			fn.Blocks[index].Entry = false
		}
	case 15:
		// A way into a random block, the entry among them.
		linkCFGBlocksForTest(fn, random.Intn(len(fn.Blocks)), random.Intn(len(fn.Blocks)))
	case 16:
		// A loop no block leads into.
		fn.Blocks = append(fn.Blocks,
			BasicBlock{ID: "x", Preds: []string{"y"}, Succs: []string{"y"}},
			BasicBlock{ID: "y", Preds: []string{"x"}, Succs: []string{"x"}},
		)
	case 17:
		// A dead continuation that leads into such a loop, or into the graph.
		last := len(fn.Blocks)
		fn.Blocks = append(fn.Blocks, BasicBlock{ID: "dead"})
		linkCFGBlocksForTest(fn, last, random.Intn(last+1))
	case 18:
		fn.Blocks = nil
	case 19:
		fn.Ops = nil
	case 20:
		random.Shuffle(len(fn.Blocks), func(i, j int) {
			fn.Blocks[i], fn.Blocks[j] = fn.Blocks[j], fn.Blocks[i]
		})
	case 21:
		random.Shuffle(len(fn.Ops), func(i, j int) {
			fn.Ops[i], fn.Ops[j] = fn.Ops[j], fn.Ops[i]
		})
	}
}

var quotedCFGNameForTest = regexp.MustCompile(`"[^"]*"`)

// The check that copies nothing accepts and refuses exactly what the check
// that copied every block and operation did, with the same words.
func TestVerifyCFGPositionsRulesLikeTheCopyingCheck(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	rulings := map[string]int{}
	for round := 0; round < 40000; round++ {
		fn := likelyValidCFGForTest(random)
		for breaks := random.Intn(4); breaks > 0; breaks-- {
			breakCFGForTest(random, &fn)
		}
		wantBlocks, wantOps, wantErr := verifyCFGByCopiesForTest(fn)

		gotBlocks, gotOps, gotErr := verifyCFG(fn)
		if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("round %d: verifyCFG = %v, want %v\n%+v", round, gotErr, wantErr, fn)
		}
		if !reflect.DeepEqual(gotBlocks, wantBlocks) || !reflect.DeepEqual(gotOps, wantOps) {
			t.Fatalf("round %d: verifyCFG returns other blocks or operations\n%+v", round, fn)
		}

		blockAt, opAt, err := verifyCFGPositions(fn)
		if fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Fatalf("round %d: verifyCFGPositions = %v, want %v\n%+v", round, err, wantErr, fn)
		}
		if wantErr != nil {
			if blockAt != nil || opAt != nil {
				t.Fatalf("round %d: a refused function has positions", round)
			}
			rulings[quotedCFGNameForTest.ReplaceAllString(wantErr.Error(), `""`)]++
			continue
		}
		rulings["accepted"]++
		// The positions name the same IDs the copies were filed under.
		if len(blockAt) != len(wantBlocks) || len(opAt) != len(wantOps) {
			t.Fatalf("round %d: %d block and %d operation positions, want %d and %d",
				round, len(blockAt), len(opAt), len(wantBlocks), len(wantOps))
		}
		for id, position := range blockAt {
			if !reflect.DeepEqual(fn.Blocks[position], wantBlocks[id]) {
				t.Fatalf("round %d: block %q is not at position %d", round, id, position)
			}
		}
		for id, position := range opAt {
			if !reflect.DeepEqual(fn.Ops[position], wantOps[id]) {
				t.Fatalf("round %d: operation %q is not at position %d", round, id, position)
			}
		}
	}

	// Every ruling the check can give was given, and often.
	const prefix = "plir verifier: module.function "
	for _, ruling := range []string{
		"accepted",
		prefix + `has block with empty id`,
		prefix + `duplicate block ""`,
		prefix + `has operation with empty id`,
		prefix + `duplicate operation ""`,
		prefix + `operation "" references unknown block ""`,
		prefix + `block "" references unknown predecessor ""`,
		prefix + `block "" references unknown successor ""`,
		prefix + `block "" references unknown operation ""`,
		prefix + `block "" contains operation "" assigned to block ""`,
		prefix + `operation "" is listed by blocks "" and ""`,
		prefix + `block "" lists successor "" that does not list it as a predecessor`,
		prefix + `block "" lists predecessor "" that does not list it as a successor`,
		prefix + `has entry blocks "" and "", want exactly one`,
		prefix + `has no entry block`,
		prefix + `entry block "" has predecessor ""`,
		prefix + `block "" is unreachable from entry block "" and from every dead continuation`,
	} {
		if rulings[ruling] < 50 {
			t.Errorf("ruling %q was given %d times", ruling, rulings[ruling])
		}
		delete(rulings, ruling)
	}
	if len(rulings) != 0 {
		t.Errorf("rulings this test does not know: %v", rulings)
	}
}

// The check runs for every function each time a program is verified, so its
// cost must not grow with the size of an operation: it files positions, and
// needs a handful of allocations whatever the number of operations.
func TestVerifyCFGPositionsCopiesNoOperation(t *testing.T) {
	fn := Function{Name: "module.function"}
	for index := 0; index < 12; index++ {
		fn.Blocks = append(fn.Blocks, BasicBlock{ID: fmt.Sprintf("b%d", index), Entry: index == 0})
		if index != 0 {
			linkCFGBlocksForTest(&fn, index-1, index)
		}
	}
	linkCFGBlocksForTest(&fn, 11, 3)
	for index := 0; index < 600; index++ {
		owner := &fn.Blocks[index%len(fn.Blocks)]
		fn.Ops = append(fn.Ops, Operation{ID: fmt.Sprintf("o%d", index), Block: owner.ID})
		owner.Ops = append(owner.Ops, fn.Ops[index].ID)
	}
	if _, _, err := verifyCFGByCopiesForTest(fn); err != nil {
		t.Fatal(err)
	}
	var err error
	allocations := testing.AllocsPerRun(20, func() {
		_, _, err = verifyCFGPositions(fn)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Two maps, and three lists of the size of the graph.
	if allocations > 40 {
		t.Fatalf("the check of 600 operations allocates %v times, want a handful", allocations)
	}
}

// operationsByCopyForTest is the index the release contract check used to
// build: every operation copied into a map, the later of two with one ID
// winning.
func operationsByCopyForTest(ops []Operation) map[string]Operation {
	operations := make(map[string]Operation, len(ops))
	for _, op := range ops {
		operations[op.ID] = op
	}
	return operations
}

// releaseBindingBirthOperationByCopyForTest is the birth lookup over that
// map, as it was.
func releaseBindingBirthOperationByCopyForTest(
	binding releasecontract.ReleaseBindingV1,
	operations map[string]Operation,
) (Operation, string, bool) {
	for _, op := range operations {
		for ordinal, output := range op.Outputs {
			if binding.BirthID == fmt.Sprintf("%s:output:%d", op.ID, ordinal) &&
				releaseOperationValueMatches(binding.ValueID, output) {
				return op, output, true
			}
		}
	}
	return Operation{}, "", false
}

func TestOperationIndexFindsWhatTheCopiedMapHeld(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	ids := []string{"", "a", "b", "c", "a:output:0", "a:output", "d"}
	found, born := 0, 0
	for round := 0; round < 4000; round++ {
		var ops []Operation
		for index, count := 0, random.Intn(8); index < count; index++ {
			op := Operation{
				ID:   ids[random.Intn(len(ids)-1)],
				Kind: OpAssign,
				Note: fmt.Sprintf("operation %d of round %d", index, round),
			}
			for output, outputs := 0, random.Intn(4); output < outputs; output++ {
				op.Outputs = append(op.Outputs, valueID(ValueLocal, ids[1+random.Intn(3)]))
			}
			ops = append(ops, op)
		}
		want := operationsByCopyForTest(ops)
		index := newOperationIndex(ops)
		if len(index) != len(want) {
			t.Fatalf("round %d: the index holds %d operations, want %d",
				round, len(index), len(want))
		}
		for _, id := range ids {
			wantOp, wantFound := want[id]
			gotOp, gotFound := index.find(id)
			if gotFound != wantFound || !reflect.DeepEqual(gotOp, wantOp) ||
				!reflect.DeepEqual(index.at(id), wantOp) {
				t.Fatalf("round %d: operation %q: found %v %+v, want %v %+v",
					round, id, gotFound, gotOp, wantFound, wantOp)
			}
			if wantFound {
				found++
			}

			// The birth of a binding, named by each ID, output and value.
			for ordinal := 0; ordinal < 3; ordinal++ {
				binding := releasecontract.ReleaseBindingV1{
					BirthID: fmt.Sprintf("%s:output:%d", id, ordinal),
					ValueID: valueID(ValueLocal, ids[1+random.Intn(3)]),
				}
				if random.Intn(8) == 0 {
					binding.BirthID = strings.TrimSuffix(binding.BirthID, "0")
				}
				wantOp, wantOutput, wantBorn :=
					releaseBindingBirthOperationByCopyForTest(binding, want)
				gotOp, gotOutput, gotBorn := releaseBindingBirthOperation(binding, index)
				if gotBorn != wantBorn || gotOutput != wantOutput ||
					(gotBorn && !reflect.DeepEqual(*gotOp, wantOp)) || (!gotBorn && gotOp != nil) {
					t.Fatalf("round %d: birth %q of %q: %v %q, want %v %q",
						round, binding.BirthID, binding.ValueID,
						gotBorn, gotOutput, wantBorn, wantOutput)
				}
				if wantBorn {
					born++
					// The one operation alone answers for itself the same way.
					output, ok := releaseBindingBirthOutput(binding, &wantOp)
					if !ok || output != wantOutput {
						t.Fatalf("round %d: operation %q alone gives birth %q, %v",
							round, wantOp.ID, output, ok)
					}
				}
			}
		}
		// An operation that does not hold the birth says so.
		if len(ops) != 0 {
			binding := releasecontract.ReleaseBindingV1{BirthID: "nowhere:output:0", ValueID: "x"}
			if output, ok := releaseBindingBirthOutput(binding, &ops[0]); ok || output != "" {
				t.Fatalf("round %d: a foreign operation gives birth %q", round, output)
			}
		}
	}
	if found < 1000 || born < 300 {
		t.Fatalf("only %d operations were found and %d births", found, born)
	}

	// The index points into the list: it copies no operation.
	ops := make([]Operation, 200)
	for position := range ops {
		ops[position].ID = fmt.Sprintf("o%d", position)
	}
	index := newOperationIndex(ops)
	for position := range ops {
		if index[ops[position].ID] != &ops[position] {
			t.Fatalf("operation %d is found outside the list", position)
		}
	}
	allocations := testing.AllocsPerRun(20, func() { index = newOperationIndex(ops) })
	if allocations > 20 {
		t.Fatalf("an index of 200 operations allocates %v times, want a handful", allocations)
	}
}

// An assignment that moves a release binding gives birth to the target binding
// at one of its own outputs, and nowhere else.
func TestReleaseAssignContinuityRequiresTheExactBirth(t *testing.T) {
	const refusal = "does not have an exact assignment birth"
	cases := []struct {
		name    string
		outputs []string
		birthID string
		valueID string
		want    string
	}{
		{"the first output", []string{"dst"}, "move:output:0", "dst", ""},
		{"the second output", []string{"other", "dst"}, "move:output:1", "dst", ""},
		{"an output the assignment lacks", []string{"dst"}, "move:output:1", "dst", refusal},
		{"the output of another operation", []string{"dst"}, "earlier:output:0", "dst", refusal},
		{"another value at that output", []string{"other", "dst"}, "move:output:0", "dst", refusal},
		{"no outputs", nil, "move:output:0", "dst", refusal},
		{"no birth", []string{"dst"}, "", "dst", refusal},
	}
	for _, tc := range cases {
		fn := Function{
			Name: "f",
			Ops: []Operation{
				{ID: "earlier", Kind: OpAssign, Outputs: []string{"dst"}},
				{
					ID:      "move",
					Kind:    OpAssign,
					Outputs: tc.outputs,
					ReleaseUses: []ReleaseUseV1{
						{Role: ReleaseUseTransfer, BindingID: "source"},
						{Role: ReleaseUseProduce, BindingID: "target"},
					},
				},
			},
		}
		bindings := map[string]releasecontract.ReleaseBindingV1{
			"source": {ID: "source"},
			"target": {ID: "target", BirthID: tc.birthID, ValueID: tc.valueID},
		}
		err := verifyReleaseAssignContinuity(fn, bindings)
		switch {
		case tc.want == "" && err != nil:
			t.Fatalf("%s: refused: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Fatalf("%s: got %v, want a refusal with %q", tc.name, err, tc.want)
		}
	}
}
