package runtimeabi_test

import (
	"crypto/sha256"
	"testing"

	buildactors "tetra_language/compiler/internal/buildruntime/actors"
)

func TestSupervisorFactoryDispatchV1GoldenShapes(t *testing.T) {
	for _, count := range []int{0, 1, 2, 3, 4096} {
		cases := supervisorFactoryDispatchCasesV1(count)
		program, err := buildactors.BuildSupervisorFactoryDispatchProgramV1(cases)
		if err != nil {
			t.Fatalf("count %d: %v", count, err)
		}
		if program.InitSymbol != buildactors.SupervisorFactoryDispatchSymbolV1 ||
			program.DropSymbol != buildactors.SupervisorFactoryDropSymbolV1 {
			t.Fatalf("count %d: unexpected symbols: %#v", count, program)
		}
		if !program.DirectRel32 || program.HasIndirectTarget {
			t.Fatalf("count %d: dispatch is not direct-rel32-only: %#v", count, program)
		}
		if program.LogicalDigest == ([32]byte{}) {
			t.Fatalf("count %d: empty logical digest", count)
		}
		if count == 4096 {
			if program.RootFactoryID != 0x1800 || program.MaxEqualityComparisons != 13 {
				t.Fatalf(
					"4096-row shape = root %#x, depth %d",
					program.RootFactoryID,
					program.MaxEqualityComparisons,
				)
			}
		}
	}
}

func TestSupervisorFactoryDispatchV1RejectsNondenseOrUnauthenticatedCases(t *testing.T) {
	valid := supervisorFactoryDispatchCasesV1(2)
	for name, cases := range map[string][]buildactors.SupervisorFactoryDispatchCaseV1{
		"permuted": {valid[1], valid[0]},
		"gap": {
			valid[0],
			{FactoryID: 0x1002, CaseDigest: valid[1].CaseDigest},
		},
		"zero-digest": {
			valid[0],
			{FactoryID: 0x1001},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := buildactors.BuildSupervisorFactoryDispatchProgramV1(cases); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestSupervisorFactoryDispatchV1DigestBindsEveryCase(t *testing.T) {
	base := supervisorFactoryDispatchCasesV1(3)
	want, err := buildactors.BuildSupervisorFactoryDispatchProgramV1(base)
	if err != nil {
		t.Fatal(err)
	}
	mutated := append([]buildactors.SupervisorFactoryDispatchCaseV1(nil), base...)
	mutated[1].CaseDigest[0] ^= 0x80
	got, err := buildactors.BuildSupervisorFactoryDispatchProgramV1(mutated)
	if err != nil {
		t.Fatal(err)
	}
	if got.LogicalDigest == want.LogicalDigest {
		t.Fatal("case digest substitution did not change the switch digest")
	}
}

func supervisorFactoryDispatchCasesV1(count int) []buildactors.SupervisorFactoryDispatchCaseV1 {
	cases := make([]buildactors.SupervisorFactoryDispatchCaseV1, count)
	for index := range cases {
		cases[index] = buildactors.SupervisorFactoryDispatchCaseV1{
			FactoryID:  0x1000 + uint32(index),
			CaseDigest: sha256.Sum256([]byte{byte(index), byte(index >> 8)}),
		}
	}
	return cases
}
