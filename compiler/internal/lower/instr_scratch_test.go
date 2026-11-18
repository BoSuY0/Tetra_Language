package lower

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/testkit/clonecheck"
)

// filledInstrsForTest gives count instructions with every field set, told
// apart by their Imm.
func filledInstrsForTest(t *testing.T, count int) []ir.IRInstr {
	t.Helper()
	var filled ir.IRInstr
	clonecheck.FillTo(t, &filled, 2)
	out := make([]ir.IRInstr, count)
	for index := range out {
		out[index] = filled
		out[index].Imm = int32(index)
	}
	return out
}

func requireZeroInstrsForTest(t *testing.T, what string, instrs []ir.IRInstr) {
	t.Helper()
	for index := range instrs {
		if !reflect.ValueOf(&instrs[index]).Elem().IsZero() {
			t.Fatalf("%s: instruction %d of %d is not zero", what, index, len(instrs))
		}
	}
}

func TestInstrScratchStartsEveryFunctionFromZeroInstructions(t *testing.T) {
	scratch := takeInstrScratch()
	if len(scratch.instrs) != 0 || cap(scratch.instrs) < instrScratchStart {
		t.Fatalf("a scratch buffer has %d instructions and room for %d",
			len(scratch.instrs), cap(scratch.instrs))
	}
	requireZeroInstrsForTest(t, "a taken buffer", scratch.instrs[:cap(scratch.instrs)])

	// A function that fits the buffer, and one that grows out of it.
	for _, count := range []int{1, 7, cap(scratch.instrs), cap(scratch.instrs) + 5} {
		used := append(scratch.instrs, filledInstrsForTest(t, count)...)
		scratch.reset(used)
		if len(scratch.instrs) != 0 || cap(scratch.instrs) != cap(used) {
			t.Fatalf("after %d instructions the buffer has %d and room for %d, want 0 and %d",
				count, len(scratch.instrs), cap(scratch.instrs), cap(used))
		}
		if count > 0 && &scratch.instrs[:1][0] != &used[0] {
			t.Fatalf("after %d instructions the buffer is not the one the function used", count)
		}
		requireZeroInstrsForTest(t, fmt.Sprintf("after %d instructions", count),
			scratch.instrs[:cap(scratch.instrs)])
	}
	// Given back with a function's instructions in it, it holds none.
	used := append(scratch.instrs, filledInstrsForTest(t, 11)...)
	scratch.giveBack(used)
	requireZeroInstrsForTest(t, "a buffer given back", used[:cap(used)])
	requireTakenInstrScratchIsZeroForTest(t)
}

// requireTakenInstrScratchIsZeroForTest looks at what the pool hands out next.
func requireTakenInstrScratchIsZeroForTest(t *testing.T) {
	t.Helper()
	for round := 0; round < 4; round++ {
		next := takeInstrScratch()
		if len(next.instrs) != 0 {
			t.Fatalf("a taken buffer has %d instructions", len(next.instrs))
		}
		requireZeroInstrsForTest(t, "a buffer taken again", next.instrs[:cap(next.instrs)])
		defer next.giveBack(next.instrs)
	}
}

func TestLoweredInstrsIsACopyOfExactlyItsSize(t *testing.T) {
	if got := loweredInstrs(nil, 0, nil); got == nil || len(got) != 0 || cap(got) != 0 {
		t.Fatalf("no instructions give %#v with room for %d, want an empty list", got, cap(got))
	}
	emitted := filledInstrsForTest(t, 9)
	inserted := filledInstrsForTest(t, 3)
	for index := range inserted {
		inserted[index].Imm += 100
	}
	for _, insert := range [][]ir.IRInstr{nil, inserted[:1], inserted} {
		for at := 0; at <= len(emitted); at++ {
			// Spare room behind what was emitted must not be written.
			buffer := append(make([]ir.IRInstr, 0, 2*len(emitted)), emitted...)
			got := loweredInstrs(buffer, at, insert)

			var want []int32
			for _, instr := range emitted[:at] {
				want = append(want, instr.Imm)
			}
			for _, instr := range insert {
				want = append(want, instr.Imm)
			}
			for _, instr := range emitted[at:] {
				want = append(want, instr.Imm)
			}
			var order []int32
			for index := range got {
				order = append(order, got[index].Imm)
				// Everything but the Imm is the same in every instruction.
				whole := got[index]
				whole.Imm = emitted[0].Imm
				if !reflect.DeepEqual(whole, emitted[0]) {
					t.Fatalf("instruction %d lost a field", index)
				}
			}
			if !reflect.DeepEqual(order, want) {
				t.Fatalf("%d inserted at %d: order %v, want %v", len(insert), at, order, want)
			}
			if cap(got) != len(got) {
				t.Fatalf("%d inserted at %d: room for %d, holds %d",
					len(insert), at, cap(got), len(got))
			}
			requireZeroInstrsForTest(t, "the room behind the emitted instructions",
				buffer[len(emitted):cap(buffer)])

			// The copy is the function's own: clearing the buffer leaves it whole.
			before, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			clear(buffer)
			clear(insert)
			after, err := json.Marshal(got)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("%d inserted at %d: the copy changed with the buffer, %v",
					len(insert), at, err)
			}
			copy(inserted, filledInstrsForTest(t, len(inserted)))
			for index := range inserted {
				inserted[index].Imm += 100
			}
		}
	}
}

// A function lowers to the same instructions whatever was lowered before it,
// and keeps them when other functions are lowered after it.
func TestLoweringIsUntouchedByTheFunctionsAroundIt(t *testing.T) {
	small := `
func helper(value: Int) -> Int:
    return value + 1

func main() -> Int:
    let first: Int = helper(2)
    return first + 3
`
	var long strings.Builder
	long.WriteString("\nfunc main() -> Int:\n    var total: Int = 0\n")
	for index := 0; index < 700; index++ {
		fmt.Fprintf(&long, "    total = total + %d\n", index)
	}
	long.WriteString("    return total\n")

	lower := func(source string) (*ir.IRProgram, []byte) {
		t.Helper()
		program := lowerDeterministicCleanupProgram(t, source, Options{})
		// Lowering left nothing in the buffer it used. This looks before
		// anything else is done, while the pool still holds that buffer.
		requireTakenInstrScratchIsZeroForTest(t)
		text, err := json.Marshal(program)
		if err != nil {
			t.Fatal(err)
		}
		return program, text
	}
	requireSame := func(what string, program *ir.IRProgram, want []byte) {
		t.Helper()
		text, err := json.Marshal(program)
		if err != nil || !bytes.Equal(text, want) {
			t.Fatalf("%s: the program changed, %v", what, err)
		}
	}

	first, firstText := lower(small)
	big, bigText := lower(long.String())
	requireSame("the small program after the long one was lowered", first, firstText)
	if count := len(findIRFunc(t, big, "main").Instrs); count <= instrScratchStart {
		t.Fatalf("the long function has %d instructions; it has to outgrow a new buffer of %d",
			count, instrScratchStart)
	}
	again, againText := lower(small)
	if !bytes.Equal(againText, firstText) {
		t.Fatal("the small program lowers differently after the long one")
	}
	bigAgain, bigAgainText := lower(long.String())
	if !bytes.Equal(bigAgainText, bigText) {
		t.Fatal("the long program lowers differently the second time")
	}
	requireSame("the small program, first lowering", first, firstText)
	requireSame("the small program, second lowering", again, firstText)
	requireSame("the long program, first lowering", big, bigText)

	for _, program := range []*ir.IRProgram{first, again, big, bigAgain} {
		for _, fn := range program.Funcs {
			if fn.Instrs == nil || cap(fn.Instrs) != len(fn.Instrs) {
				t.Fatalf("%s holds %d instructions in room for %d",
					fn.Name, len(fn.Instrs), cap(fn.Instrs))
			}
		}
	}
}
