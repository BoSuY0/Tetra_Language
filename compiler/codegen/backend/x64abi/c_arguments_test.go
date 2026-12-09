package x64abi

import (
	"testing"

	ctarget "tetra_language/compiler/target"
)

func TestCABIHiddenResultAndAggregateVarargs(t *testing.T) {
	result := ABIParam{Type: "Wide", Fields: []ctarget.LayoutField{
		{Type: "i64"}, {Type: "i64"}, {Type: "i64"},
	}}
	sig := ABISignature{
		Variadic: true, FixedParamCount: 1, Return: &result,
		Params: []ABIParam{
			{Type: "c_int"},
			{Type: "Mixed", Fields: []ctarget.LayoutField{{Type: "f64"}, {Type: "i64"}}},
			{Type: "f64"},
			{Type: "i64"},
		},
	}
	linux, err := mustClassifier(t, "linux-x64").ClassifySignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	if !linux.Return.Indirect || linux.Return.Register != "rdi" ||
		linux.Params[0].Register != "rsi" ||
		!sameStrings(linux.Params[1].Registers, []string{"xmm0", "rdx"}) ||
		linux.Params[2].Register != "xmm1" || linux.SysV_ALSSERegisterCount != 2 {
		t.Fatalf("wrong SysV hidden return or variadic registers: %+v", linux)
	}
	win, err := mustClassifier(t, "windows-x64").ClassifySignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	if !win.Return.Indirect || win.Return.Register != "rcx" ||
		win.Win64ShadowSpaceBytes != 32 || win.Params[0].Register != "rdx" ||
		!win.Params[1].Indirect || win.Params[1].Register != "r8" ||
		win.Params[2].Register != "xmm3" || win.Params[3].StackSlotBytes != 8 ||
		!sameMirrors(win.Win64VarargFloatMirrors, []VarargFloatMirror{{2, "xmm3", "r9"}}) {
		t.Fatalf("wrong Win64 hidden return or variadic registers: %+v", win)
	}
}

func TestCABILiteralZeroSSEVarargsAndShadowSpace(t *testing.T) {
	sig := ABISignature{Variadic: true, FixedParamCount: 1, Params: []ABIParam{{Type: "i32"}}}
	linux, err := mustClassifier(t, "linux-x64").ClassifySignature(sig)
	if err != nil || !linux.SysVRequiresAL || linux.SysV_ALSSERegisterCount != 0 {
		t.Fatalf("SysV integer-only variadic call must set AL to zero: %+v (%v)", linux, err)
	}
	sig.Variadic = false
	win, err := mustClassifier(t, "windows-x64").ClassifySignature(sig)
	if err != nil || win.Win64ShadowSpaceBytes != 32 {
		t.Fatalf("every Win64 call needs 32 bytes of shadow space: %+v (%v)", win, err)
	}
}
