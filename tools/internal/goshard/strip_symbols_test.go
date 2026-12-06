package goshard

import "testing"

func TestMarkRuntimeTrustUsersAndStripGuard(t *testing.T) {
	packages := []goPackage{
		{
			ImportPath: runtimeObjectTrustPkg,
		},
		{
			ImportPath: "tetra_language/compiler/internal/linker",
			Deps:       []string{runtimeObjectTrustPkg},
		},
		{
			ImportPath:  "tetra_language/tools/internal/uses_linker_in_test",
			TestImports: []string{"tetra_language/compiler/internal/linker"},
		},
		{
			ImportPath:   "tetra_language/tools/internal/unknown_tetra_xtest",
			XTestImports: []string{"tetra_language/compiler/not_in_list"},
		},
		{
			ImportPath:  "tetra_language/tools/internal/pure_util",
			Deps:        []string{"fmt", "os"},
			TestImports: []string{"testing"},
		},
	}
	markRuntimeTrustUsers(packages)

	wantTrust := []bool{true, true, true, true, false}
	for i, pkg := range packages {
		if pkg.UsesRuntimeTrust != wantTrust[i] {
			t.Fatalf("%s UsesRuntimeTrust=%v want %v",
				pkg.ImportPath, pkg.UsesRuntimeTrust, wantTrust[i])
		}
		if canStripTestSymbols(Options{}, pkg) == wantTrust[i] {
			t.Fatalf("%s canStripTestSymbols=%v want %v",
				pkg.ImportPath, !wantTrust[i], !wantTrust[i])
		}
	}

	pure := packages[4]
	if canStripTestSymbols(Options{PerTestCover: true}, pure) {
		t.Fatal("PerTestCover must disable symbol stripping")
	}
	if canStripTestSymbols(Options{ExactMemorySlots: 1}, pure) {
		t.Fatal("ExactMemorySlots must disable symbol stripping")
	}
}
