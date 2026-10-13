package islandv2

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// allCodegenTargets is every triple that calls ValidateCodegenTarget from a
// backend entry point. Keep it in sync with the seven islandv2 gate call sites.
var allCodegenTargets = []string{
	"linux-x64",
	"linux-x86",
	"linux-x32",
	"windows-x64",
	"macos-x64",
	"wasm32-wasi",
	"wasm32-web",
}

// secondBlockerTargets are refused a second time, independently of this gate,
// by the missing physical owner-token / hidden-Memory adapter in lowering.
var secondBlockerTargets = []string{
	"windows-x64",
	"macos-x64",
	"wasm32-wasi",
	"wasm32-web",
}

func islandNewDiagnostic(t *testing.T, target string) string {
	t.Helper()
	err := ValidateCodegenTarget(target, []ir.IRFunc{{
		Name:   "main",
		Instrs: []ir.IRInstr{{Kind: ir.IRIslandNew}},
	}})
	if err == nil {
		t.Fatalf("ValidateCodegenTarget(%q) accepted island_new", target)
	}
	return err.Error()
}

func requireContains(t *testing.T, target string, got string, want ...string) {
	t.Helper()
	for _, fragment := range want {
		if !strings.Contains(got, fragment) {
			t.Fatalf("%s diagnostic is missing %q:\n%s", target, fragment, got)
		}
	}
}

// TestIslandDiagnosticKeepsTheDiagnosticCode pins the code itself. Renaming or
// splitting it would silently retire every ISLANDV2001 assertion in the tree.
func TestIslandDiagnosticKeepsTheDiagnosticCode(t *testing.T) {
	if UnavailableDiagnosticV1 != "ISLANDV2001" {
		t.Fatalf("UnavailableDiagnosticV1 = %q, want ISLANDV2001", UnavailableDiagnosticV1)
	}
	for _, target := range allCodegenTargets {
		got := islandNewDiagnostic(t, target)
		requireContains(t, target, got, "ISLANDV2001")
	}
}

// TestIslandDiagnosticKeepsTheIslandsDebugContractPrefix pins the two fragments
// tools/internal/islandsdebugcontract/overflow.go requires of a gated Island
// case. That file is bound by SHA-256 in
// docs/architecture/memory_production_evidence_successor_v1.md, so the
// diagnostic has to satisfy it rather than the other way round.
func TestIslandDiagnosticKeepsTheIslandsDebugContractPrefix(t *testing.T) {
	got := islandNewDiagnostic(t, "linux-x64")
	requireContains(
		t,
		"linux-x64",
		got,
		`ISLANDV2001 target "linux-x64"`,
		"cannot lower island_new",
	)
}

// Every unavailable lane names its required provider and frozen contract.
func TestIslandDiagnosticNamesTheMissingProviderAndContract(t *testing.T) {
	for _, target := range allCodegenTargets {
		t.Run(target, func(t *testing.T) {
			got := islandNewDiagnostic(t, target)
			requireContains(
				t,
				target,
				got,
				"tetra.memrt.island-backing.v1",
				"TD-004-I",
				"docs/architecture/island_runtime_v1.md",
			)
		})
	}
}

// A flag cannot supply an absent target adapter. Linux x64 names its proved
// canonical capability lane instead of claiming that every mode is disabled.
func TestIslandDiagnosticNamesAvailableLane(t *testing.T) {
	for _, target := range allCodegenTargets {
		t.Run(target, func(t *testing.T) {
			got := islandNewDiagnostic(t, target)
			if target == "linux-x64" {
				requireContains(t, target, got,
					"use --memory-runtime-v2 for the canonical capability ABI")
				return
			}
			requireContains(
				t,
				target,
				got,
				"no flag or build mode enables islands",
				"--memory-runtime-v2 does not apply",
			)
		})
	}
}

// TestIslandDiagnosticStatesTheSecondIndependentBlocker asserts the four
// non-Linux targets say they are blocked by the absent owner-token /
// hidden-Memory adapter too. Empirically that adapter error is the one a build
// actually reports, because lowering runs before codegen, so a reader who does
// reach this gate must not conclude the provider is the only thing missing.
func TestIslandDiagnosticStatesTheSecondIndependentBlocker(t *testing.T) {
	for _, target := range secondBlockerTargets {
		t.Run(target, func(t *testing.T) {
			got := islandNewDiagnostic(t, target)
			requireContains(
				t,
				target,
				got,
				"owner-token",
				"hidden-Memory",
				`("uses mem")`,
				"lifting this gate alone would not help",
			)
		})
	}
}

// TestIslandDiagnosticDistinguishesTheLinuxTargets asserts the three Linux
// targets each describe their own distance, rather than sharing one
// undifferentiated sentence.
func TestIslandDiagnosticDistinguishesTheLinuxTargets(t *testing.T) {
	x64 := islandNewDiagnostic(t, "linux-x64")
	x86 := islandNewDiagnostic(t, "linux-x86")
	x32 := islandNewDiagnostic(t, "linux-x32")
	requireContains(t, "linux-x64", x64, "V1-042", "Kernel-combined")
	requireContains(t, "linux-x64", x64, "native backing transactions", "sealed selection",
		"standalone paths", "physical capability adapter is implemented",
		"native source admission requires canonical release lowering",
		"legacy pointer-shaped Island IR remains disabled")
	requireContains(t, "linux-x86", x86, "16-byte", "32-byte")
	requireContains(t, "linux-x32", x32, "no island lowering exists at all")
	for _, target := range secondBlockerTargets {
		got := islandNewDiagnostic(t, target)
		if strings.Contains(got, "V1-042") {
			t.Fatalf("%s diagnostic claims linux-x64 progress:\n%s", target, got)
		}
	}
	if x86 == x32 {
		t.Fatalf("linux-x86 and linux-x32 share one diagnostic:\n%s", x86)
	}
}

// Untyped Island IR still names the rejected operation on every target.
func TestIslandDiagnosticNamesEveryIslandInstruction(t *testing.T) {
	kinds := []ir.IRInstrKind{
		ir.IRIslandNew,
		ir.IRIslandMakeSliceU8,
		ir.IRIslandMakeSliceU16,
		ir.IRIslandMakeSliceI32,
		ir.IRIslandFree,
		ir.IRIslandReset,
	}
	for _, target := range allCodegenTargets {
		for _, kind := range kinds {
			name := IslandInstructionName(kind)
			t.Run(target+"/"+name, func(t *testing.T) {
				err := ValidateCodegenTarget(target, []ir.IRFunc{{
					Name:   "worker",
					Instrs: []ir.IRInstr{{Kind: kind}},
				}})
				if err == nil {
					t.Fatalf("ValidateCodegenTarget(%q, %s) accepted", target, name)
				}
				requireContains(
					t,
					target,
					err.Error(),
					"cannot lower "+name,
					`in function "worker"`,
				)
			})
		}
	}
}

// TestIslandDiagnosticUnknownTargetStaysHonest asserts an unrecognised triple
// gets a truthful line instead of a per-target claim invented for it.
func TestIslandDiagnosticUnknownTargetStaysHonest(t *testing.T) {
	got := islandNewDiagnostic(t, "test-target")
	requireContains(
		t,
		"test-target",
		got,
		`ISLANDV2001 target "test-target"`,
		"tetra.memrt.island-backing.v1",
		"no physical island binding",
	)
	if strings.Contains(got, "V1-042") || strings.Contains(got, "owner-token") {
		t.Fatalf("unknown target inherited a per-target claim:\n%s", got)
	}
}
