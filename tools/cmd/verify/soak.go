package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"tetra_language/tools/internal/verify/selector"
)

const soakTierVariable = "TETRA_MEMORY_SOAK_TIER"

// runEnvironment changes only the new run owner's environment. Full and other
// commands keep their existing environment, including an explicitly empty tier.
func runEnvironment(base []string) []string {
	result := append([]string(nil), base...)
	for _, item := range result {
		name, _, ok := strings.Cut(item, "=")
		if ok && name == soakTierVariable {
			return result
		}
	}
	return append(result, soakTierVariable+"=light")
}

// Empty and absent historical records share the empty history key. On the
// front door, absence means light; an explicitly empty value stays historical.
func runSoakTier() string {
	if tier, present := os.LookupEnv(soakTierVariable); present {
		return tier
	}
	return "light"
}

// Reproduction also supports old receipts made before run defaulted to light.
// The complete recorded environment must still match before the job can run.
func bindRecordedRunEnvironment(root string, number int, expected string) (func(), error) {
	if expected != "" && environmentDigest(jobEnvironment(root, number)) == expected {
		return func() {}, nil
	}
	if _, present := os.LookupEnv(soakTierVariable); present {
		return nil, errors.New("recorded environment differs")
	}
	if err := os.Setenv(soakTierVariable, "light"); err != nil {
		return nil, err
	}
	restore := func() { _ = os.Unsetenv(soakTierVariable) }
	if expected == "" || environmentDigest(jobEnvironment(root, number)) != expected {
		restore()
		return nil, errors.New("recorded environment differs")
	}
	return restore, nil
}

func soakFormName(tier string) string {
	if tier == "" {
		return "historical"
	}
	return tier
}

func selectedSoakForm(tests []selector.Test) string {
	for _, test := range tests {
		if test.Package == "./compiler/tests/memory" {
			return soakFormName(os.Getenv(soakTierVariable))
		}
	}
	return ""
}

func soakBudgetDescription(tier string) string {
	switch tier {
	case "light", "short":
		return "memory soak form: " + tier + " (200,000 rounds)"
	case "":
		return "memory soak form: historical (2,000,000 rounds); " +
			"light and short forms have 200,000 rounds"
	default:
		return fmt.Sprintf("memory soak form: %q; light and short forms have 200,000 rounds", tier)
	}
}

func soakFormDescription(form string) string {
	switch form {
	case "light":
		return "memory soak: light, 200,000 rounds, counters and peak at exit; " +
			"2,000,000-round step-by-step form runs only on request"
	case "short":
		return "memory soak: short, 200,000 rounds with the step-by-step observer; " +
			"2,000,000 rounds run only on request"
	case "historical":
		return "memory soak: historical, 2,000,000 rounds with the step-by-step observer"
	default:
		return fmt.Sprintf("memory soak: unrecognized form %q", form)
	}
}
