package islandsdebugcontract

import "testing"

func TestValidateOverflowCaseAcceptsLiveTrap(t *testing.T) {
	actual := 1
	mode, err := ValidateOverflowCase(OverflowCase{
		Target:       "linux-x64",
		SourcePath:   OverflowSource,
		ExpectedExit: 1,
		ActualExit:   &actual,
		Ran:          true,
		Pass:         true,
	})
	if err != nil || mode != ModeLiveTrap {
		t.Fatalf("ValidateOverflowCase = %q, %v", mode, err)
	}
}

func TestValidateOverflowCaseAcceptsExactPhysicalBindingGate(t *testing.T) {
	mode, err := ValidateOverflowCase(OverflowCase{
		Target:             "linux-x64",
		SourcePath:         OverflowSource,
		ExpectedExit:       1,
		Unsupported:        true,
		ExpectedDiagnostic: `ISLANDV2001 target "linux-x64"`,
		Diagnostic: (`ISLANDV2001 target "linux-x64" cannot lower island_new ` +
			`in function "main" until its exact TD-004-I physical binding is active`),
		Pass: true,
	})
	if err != nil || mode != ModeGatedUnavailable {
		t.Fatalf("ValidateOverflowCase = %q, %v", mode, err)
	}
}

func TestValidateOverflowCaseRejectsUnprovedUnavailableCase(t *testing.T) {
	_, err := ValidateOverflowCase(OverflowCase{
		Target:       "linux-x64",
		SourcePath:   OverflowSource,
		ExpectedExit: 1,
		Unsupported:  true,
		Diagnostic:   "not supported",
		Pass:         true,
	})
	if err == nil {
		t.Fatal("ValidateOverflowCase accepted an unproved unavailable case")
	}
}
