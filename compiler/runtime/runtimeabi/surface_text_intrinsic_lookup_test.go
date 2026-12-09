package runtimeabi

import "testing"

func TestSurfaceTextIntrinsicLookupMatchesOnlyExactQualifiedNamesV1(t *testing.T) {
	for index, name := range SurfaceTextIntrinsicFunctionNamesV1() {
		want := surfaceTextIntrinsicContractsV1[index]
		got, ok := surfaceTextIntrinsicContractForFunctionV1(name)
		if !ok || got.function != want.function || got.kind != want.kind {
			t.Fatalf("lookup %q = %q kind %d found %t, want %q kind %d",
				name, got.function, got.kind, ok, want.function, want.kind)
		}
		if !IsSurfaceTextIntrinsicFunctionV1(name) {
			t.Fatalf("%q is not reported as an intrinsic", name)
		}
	}
	first := surfaceTextIntrinsicContractsV1[0].function
	for _, name := range []string{
		"",
		first,
		"." + first,
		SurfaceTextIntrinsicModuleV1,
		SurfaceTextIntrinsicModuleV1 + ".",
		SurfaceTextIntrinsicModuleV1 + first,
		SurfaceTextIntrinsicModuleV1 + "." + first + "x",
		SurfaceTextIntrinsicModuleV1 + "." + first[:len(first)-1],
		SurfaceTextIntrinsicModuleV1 + ".." + first,
		SurfaceTextIntrinsicModuleV1 + "." + first + "." + first,
		"x" + SurfaceTextIntrinsicModuleV1 + "." + first,
		SurfaceTextIntrinsicModuleV1[1:] + "." + first,
		SurfaceTextPrivateCallSymbolV1,
		SurfaceTextResultAbortSymbolV1,
	} {
		if _, ok := surfaceTextIntrinsicContractForFunctionV1(name); ok {
			t.Fatalf("lookup accepted %q", name)
		}
		if IsSurfaceTextIntrinsicFunctionV1(name) {
			t.Fatalf("%q is reported as an intrinsic", name)
		}
	}
}

// The IR verifier asks this question for every instruction of every build.
func TestSurfaceTextIntrinsicLookupDoesNotAllocateV1(t *testing.T) {
	names := SurfaceTextIntrinsicFunctionNamesV1()
	last := names[len(names)-1]
	miss := SurfaceTextIntrinsicModuleV1 + ".absent"
	allocations := testing.AllocsPerRun(100, func() {
		if !IsSurfaceTextIntrinsicFunctionV1(last) ||
			IsSurfaceTextIntrinsicFunctionV1(miss) ||
			IsSurfaceTextIntrinsicFunctionV1("lib.core.scene.build") {
			t.Fatal("lookup answer changed")
		}
	})
	if allocations != 0 {
		t.Fatalf("lookup allocates %.0f times per call set", allocations)
	}
}
