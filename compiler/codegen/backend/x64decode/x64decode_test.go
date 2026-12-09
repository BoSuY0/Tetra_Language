package x64decode

import (
	"errors"
	"strings"
	"testing"
)

type fixedDecoderV1 struct{ inst Inst }

func (decoder fixedDecoderV1) DecodeX64([]byte) (Inst, error) { return decoder.inst, nil }

// withoutRegistrationV1 runs body with an empty process registration and
// restores the previous one afterwards.
func withoutRegistrationV1(t *testing.T, body func()) {
	t.Helper()
	previous := registered.Swap(nil)
	defer registered.Store(previous)
	body()
}

func mustPanicV1(t *testing.T, want string, body func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if text, ok := recovered.(string); !ok || !strings.Contains(text, want) {
			t.Fatalf("panic = %#v, want %q", recovered, want)
		}
	}()
	body()
}

func TestDecodeWithoutRegisteredDecoderFailsClosedV1(t *testing.T) {
	withoutRegistrationV1(t, func() {
		if Registered() {
			t.Fatal("empty registration reports a decoder")
		}
		for _, code := range [][]byte{nil, {0xc3}, {0xe8, 0, 0, 0, 0}} {
			inst, err := Decode(code)
			if !errors.Is(err, ErrNoDecoder) || inst != (Inst{}) {
				t.Fatalf("Decode(%x) = %#v, %v; want zero facts and ErrNoDecoder", code, inst, err)
			}
		}
	})
}

func TestRegisterAcceptsExactlyOneDecoderV1(t *testing.T) {
	withoutRegistrationV1(t, func() {
		mustPanicV1(t, "nil decoder", func() { Register(nil) })
		if Registered() {
			t.Fatal("a nil decoder was registered")
		}
		want := Inst{Op: OpRET, Name: "RET", Len: 1}
		Register(fixedDecoderV1{inst: want})
		if !Registered() {
			t.Fatal("registered decoder is absent")
		}
		mustPanicV1(t, "already registered", func() {
			Register(fixedDecoderV1{inst: Inst{Op: OpUD2}})
		})
		if got, err := Decode([]byte{0xc3}); err != nil || got != want {
			t.Fatalf("Decode = %#v, %v; want the first registered decoder's %#v", got, err, want)
		}
	})
}

func TestOpIdentitiesAreDistinctV1(t *testing.T) {
	named := NamedOps()
	if len(named) != int(opNamedEnd-OpCALL) || named[0] != OpCALL || named[len(named)-1] != OpMOV {
		t.Fatalf("named operations = %v", named)
	}
	names := make(map[string]Op, len(named))
	for _, op := range named {
		name := op.String()
		if !op.Named() || op.Opaque() || name == "" || strings.HasPrefix(name, "Op(") {
			t.Fatalf("named operation %d has identity %q", uint64(op), name)
		}
		if previous, duplicate := names[name]; duplicate {
			t.Fatalf("operations %d and %d share name %q", uint64(previous), uint64(op), name)
		}
		names[name] = op
	}
	if OpInvalid.Named() || OpInvalid.Opaque() || opNamedEnd.Named() {
		t.Fatal("an invalid operation has a name")
	}
	for _, id := range []uint32{0, 1, uint32(OpCALL), uint32(OpMOV), 1 << 31, ^uint32(0)} {
		op := OpaqueOp(id)
		if !op.Opaque() || op.Named() || op == OpInvalid {
			t.Fatalf("opaque operation %d lost its class", id)
		}
		for _, other := range named {
			if op == other {
				t.Fatalf("opaque operation %d equals named %s", id, other)
			}
		}
		if OpaqueOp(id) != op || (id != 0 && OpaqueOp(id-1) == op) {
			t.Fatalf("opaque operation %d is not injective", id)
		}
	}
}

func TestArgFactsMatchTheirKindV1(t *testing.T) {
	relative := Arg{Kind: ArgRelative, Rel: -5}
	if rel, ok := relative.Relative(); !ok || rel != -5 || relative.Memory() {
		t.Fatal("relative operand facts changed")
	}
	if _, ok := relative.RIPMemory(); ok {
		t.Fatal("relative operand reports RIP memory")
	}
	rip := Arg{Kind: ArgMemory, RIPBase: true, Disp: 0x1234}
	if disp, ok := rip.RIPMemory(); !ok || disp != 0x1234 || !rip.Memory() {
		t.Fatal("RIP memory operand facts changed")
	}
	if _, ok := rip.Relative(); ok {
		t.Fatal("memory operand reports a relative displacement")
	}
	based := Arg{Kind: ArgMemory, Disp: 0x1234}
	if _, ok := based.RIPMemory(); ok || !based.Memory() {
		t.Fatal("non-RIP memory operand reports RIP memory")
	}
	for _, arg := range []Arg{{}, {Kind: ArgRegister}, {Kind: ArgImmediate, Rel: 1, RIPBase: true}} {
		if _, ok := arg.Relative(); ok {
			t.Fatalf("%#v reports a relative displacement", arg)
		}
		if _, ok := arg.RIPMemory(); ok || arg.Memory() {
			t.Fatalf("%#v reports memory", arg)
		}
	}
	inst := Inst{Args: [6]Arg{{Kind: ArgRegister}, {}, {}, {}, {}, relative}}
	if !inst.HasRelative() || (Inst{}).HasRelative() {
		t.Fatal("relative operand presence changed")
	}
}
