package islandsdebugcontract

import (
	"fmt"
	"strings"
)

const (
	OverflowCaseName = "islands_overflow"
	OverflowSource   = "examples/cli/memory/islands/islands_overflow.tetra"

	ModeLiveTrap         = "live_trap"
	ModeGatedUnavailable = "gated_unavailable"
)

type OverflowCase struct {
	Target             string
	SourcePath         string
	ExpectedExit       int
	ActualExit         *int
	Ran                bool
	Pass               bool
	Unsupported        bool
	ExpectedDiagnostic string
	Diagnostic         string
}

func ValidateOverflowCase(c OverflowCase) (string, error) {
	if c.Target != "linux-x64" {
		return "", fmt.Errorf("target = %q, want linux-x64", c.Target)
	}
	if c.SourcePath != OverflowSource {
		return "", fmt.Errorf("src_path = %q, want %s", c.SourcePath, OverflowSource)
	}
	if c.ExpectedExit == 0 {
		return "", fmt.Errorf("expected_exit must be non-zero")
	}
	if !c.Pass {
		return "", fmt.Errorf("case did not pass")
	}
	if c.Ran {
		if c.Unsupported {
			return "", fmt.Errorf("ran case cannot be unsupported")
		}
		if c.ActualExit == nil {
			return "", fmt.Errorf("ran case is missing actual_exit")
		}
		if *c.ActualExit != c.ExpectedExit {
			return "", fmt.Errorf(
				"actual_exit = %d, want %d",
				*c.ActualExit,
				c.ExpectedExit,
			)
		}
		return ModeLiveTrap, nil
	}
	if c.ActualExit != nil {
		return "", fmt.Errorf("unrun case cannot have actual_exit")
	}
	if !c.Unsupported {
		return "", fmt.Errorf("unrun case must be unsupported")
	}
	wantDiagnostic := `ISLANDV2001 target "linux-x64"`
	if c.ExpectedDiagnostic != wantDiagnostic {
		return "", fmt.Errorf(
			"expected_diagnostic = %q, want %q",
			c.ExpectedDiagnostic,
			wantDiagnostic,
		)
	}
	if !strings.Contains(c.Diagnostic, wantDiagnostic) ||
		!strings.Contains(c.Diagnostic, "cannot lower island_new") {
		return "", fmt.Errorf(
			"diagnostic does not prove the exact Island physical-binding gate",
		)
	}
	return ModeGatedUnavailable, nil
}
