package xarchdecoder

import (
	"math/rand"
	"testing"

	"golang.org/x/arch/x86/x86asm"

	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/buildruntime/memrt"
)

func TestImportRegistersTheX86asmDecoderV1(t *testing.T) {
	if !x64decode.Registered() {
		t.Fatal("importing xarchdecoder did not register a decoder")
	}
	inst, err := x64decode.Decode([]byte{0xc3})
	if err != nil || inst.Op != x64decode.OpRET || inst.Len != 1 || inst.Name != "RET" {
		t.Fatalf("registered decoder decoded RET as %#v, %v", inst, err)
	}
}

func TestNamedOpsMatchX86asmNamesV1(t *testing.T) {
	covered := make(map[x64decode.Op]x86asm.Op, len(namedOpsV1))
	for source, named := range namedOpsV1 {
		if !named.Named() || named.String() != source.String() || projectOpV1(source) != named {
			t.Fatalf("x86asm %s projects to %s", source, named)
		}
		if previous, duplicate := covered[named]; duplicate {
			t.Fatalf("x86asm %s and %s both project to %s", previous, source, named)
		}
		covered[named] = source
	}
	for _, named := range x64decode.NamedOps() {
		if _, ok := covered[named]; !ok {
			t.Fatalf("Tetra operation %s has no x86asm source", named)
		}
	}
}

func TestOpProjectionIsInjectiveV1(t *testing.T) {
	if projectOpV1(0) != x64decode.OpInvalid {
		t.Fatal("x86asm invalid operation has a valid projection")
	}
	seen := make(map[x64decode.Op]x86asm.Op)
	// x86asm operation identifiers are dense and far below this bound; the
	// tail exercises identifiers it does not name.
	for raw := 1; raw < 1<<13; raw++ {
		source := x86asm.Op(raw)
		projected := projectOpV1(source)
		if projected == x64decode.OpInvalid {
			t.Fatalf("x86asm operation %d projects to OpInvalid", raw)
		}
		if previous, duplicate := seen[projected]; duplicate {
			t.Fatalf("x86asm operations %d and %d both project to %s", previous, raw, projected)
		}
		seen[projected] = source
		if _, named := namedOpsV1[source]; !named {
			if !projected.Opaque() {
				t.Fatalf("unnamed x86asm %s projects to a named operation", source)
			}
			for _, tetra := range x64decode.NamedOps() {
				if tetra.String() == source.String() {
					t.Fatalf("x86asm %s shares a Tetra name but projects opaquely", source)
				}
			}
		}
	}
}

// recoverDecodeV1 reports a decoder panic as a value. x86asm v0.31.0 can
// panic on some truncated VEX inputs; the projection must neither hide nor
// add such a panic.
func recoverDecodeV1(decode func()) (panicked any) {
	defer func() { panicked = recover() }()
	decode()
	return nil
}

func requireFaithfulDecodeV1(t *testing.T, code []byte) int {
	t.Helper()
	var want x86asm.Inst
	var got x64decode.Inst
	var wantErr, gotErr error
	wantPanic := recoverDecodeV1(func() { want, wantErr = x86asm.Decode(code, 64) })
	gotPanic := recoverDecodeV1(func() { got, gotErr = decoderV1{}.DecodeX64(code) })
	if (wantPanic == nil) != (gotPanic == nil) {
		t.Fatalf("decode %x panic = %v, want %v", code, gotPanic, wantPanic)
	}
	if wantPanic != nil {
		return 0
	}
	if (wantErr == nil) != (gotErr == nil) ||
		(wantErr != nil && wantErr.Error() != gotErr.Error()) {
		t.Fatalf("decode %x error = %v, want %v", code, gotErr, wantErr)
	}
	if got.Op != projectOpV1(want.Op) || got.Name != want.Op.String() ||
		got.Len != want.Len || got.PCRel != want.PCRel || got.PCRelOff != want.PCRelOff {
		t.Fatalf("decode %x = %#v, want %#v", code, got, want)
	}
	for index, arg := range want.Args {
		var expected x64decode.Arg
		switch value := arg.(type) {
		case nil:
		case x86asm.Reg:
			expected.Kind = x64decode.ArgRegister
		case x86asm.Imm:
			expected.Kind = x64decode.ArgImmediate
		case x86asm.Mem:
			expected = x64decode.Arg{
				Kind: x64decode.ArgMemory, RIPBase: value.Base == x86asm.RIP, Disp: value.Disp,
			}
		case x86asm.Rel:
			expected = x64decode.Arg{Kind: x64decode.ArgRelative, Rel: int32(value)}
		default:
			t.Fatalf("decode %x operand %d has type %T", code, index, arg)
		}
		if got.Args[index] != expected {
			t.Fatalf("decode %x operand %d = %#v, want %#v", code, index, got.Args[index], expected)
		}
	}
	return want.Len
}

func TestDecodeProjectsX86asmFactsV1(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	if len(provider.Code) == 0 {
		t.Fatal("full Memory provider has no Code")
	}
	for at := 0; at < len(provider.Code); {
		length := requireFaithfulDecodeV1(t, provider.Code[at:])
		if length < 1 {
			length = 1
		}
		at += length
	}
	random := rand.New(rand.NewSource(0x7e7a))
	code := make([]byte, 16)
	for range 200000 {
		random.Read(code)
		requireFaithfulDecodeV1(t, code[:1+random.Intn(len(code))])
	}
	for _, code := range [][]byte{
		nil,
		{0xe8, 1, 0, 0, 0},
		{0xff, 0x25, 0x10, 0, 0, 0},
		{0x48, 0x8d, 0x05, 0xf0, 0xff, 0xff, 0xff},
		{0x48, 0x8b, 0x05, 0x10, 0, 0, 0},
		{0x0f, 0x84, 0, 0, 0, 0x80},
		{0xe3, 0xfe},
		{0xcd, 0x80},
		{0x0f, 0x0b},
		{0x62, 0x00},
	} {
		requireFaithfulDecodeV1(t, code)
	}
}
