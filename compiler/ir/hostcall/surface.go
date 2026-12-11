// Package hostcall binds checked host calls after target selection.
package hostcall

import (
	"fmt"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

// Span names the local slots of a checked buffer. Count is in elements.
type Span struct {
	Base, Count int
}

// SurfaceExchange binds the same window packet on Linux and Web. The caller
// supplies a word buffer and, except for frame waits, input and output bytes.
// The host cannot retain any of these buffers after the call returns.
func SurfaceExchange(
	target string, spans []Span, newLabel func() int, emit func(ir.IRInstr),
) error {
	wait := len(spans) == 1
	if !wait && len(spans) != 3 {
		return fmt.Errorf("invalid Surface buffer count")
	}
	var symbol string
	var pointerBytes int
	switch target {
	case "linux-x64":
		symbol, pointerBytes = runtimeabi.SurfaceLinuxDispatchSymbol, 8
	case "wasm32-web":
		symbol, pointerBytes = runtimeabi.SurfaceWebDispatchSymbol, 4
	default:
		return fmt.Errorf("Surface exchange is unavailable on %s", target)
	}

	load := func(local int) { emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local}) }
	constant := func(value int32) { emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value}) }
	label := func(kind ir.IRInstrKind, target int) { emit(ir.IRInstr{Kind: kind, Label: target}) }
	deny, done := newLabel(), newLabel()
	request := spans[0]
	guard := func(upper int32) {
		constant(1)
		emit(ir.IRInstr{Kind: ir.IRSubI32})
		constant(upper - 1)
		emit(ir.IRInstr{Kind: ir.IRCmpLeU32})
		label(ir.IRJmpIfZero, deny)
	}
	wordAt := func(index int32) {
		load(request.Base)
		load(request.Count)
		constant(index)
		emit(ir.IRInstr{Kind: ir.IRIndexLoadI32})
	}
	require := func(want int32) {
		constant(want)
		emit(ir.IRInstr{Kind: ir.IRCmpEqI32})
		label(ir.IRJmpIfZero, deny)
	}
	load(request.Count)
	if wait {
		require(3)
		wordAt(0)
		require(4)
	} else {
		guard(9)
		wordAt(0)
		// Open, close, view, poll, event and cursor. Other operations
		// require separate bindings.
		guard(6)
	}

	params := make([]ir.CValue, 0, 6)
	word := ir.CScalarValue("i32", 4)
	if wait && target == "wasm32-web" {
		// Only a program that explicitly waits needs JS Promise Integration.
		symbol = runtimeabi.SurfaceWebPollSymbol
		wordAt(1)
		params = append(params, word)
	} else {
		pointer := ir.CScalarValue("ptr", pointerBytes)
		for i := range 3 {
			params = append(params, pointer, word)
			if i < len(spans) {
				load(spans[i].Base)
				load(spans[i].Count)
			} else {
				emit(ir.IRInstr{Kind: ir.IRConstI64})
				constant(0)
			}
		}
	}
	emit(ir.IRInstr{
		Kind: ir.IRCall, Name: symbol, ArgSlots: len(params), RetSlots: 1,
		CABI: &ir.CCallABI{Params: params, Return: word, Fixed: len(params)},
	})
	label(ir.IRJmp, done)
	label(ir.IRLabel, deny)
	constant(-1)
	label(ir.IRLabel, done)
	return nil
}
