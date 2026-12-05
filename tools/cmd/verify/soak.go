package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"tetra_language/tools/internal/verify/selector"
)

const soakTierVariable = "TETRA_MEMORY_SOAK_TIER"

// runEnvironment gives a new run an explicit tier. Replay still binds the
// original environment of its retained image.
func runEnvironment(base []string) []string {
	result := append([]string(nil), base...)
	for i, item := range result {
		name, tier, ok := strings.Cut(item, "=")
		if ok && name == soakTierVariable {
			if tier == "" {
				result[i] = soakTierVariable + "=light"
			}
			return result
		}
	}
	return append(result, soakTierVariable+"=light")
}

func runSoakTier() string {
	if tier := os.Getenv(soakTierVariable); tier != "" {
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
			return runSoakTier()
		}
	}
	return ""
}

func soakBudgetDescription(tier string) string {
	switch tier {
	case "light", "short":
		return "memory soak form: " + tier + " (200,000 rounds)"
	case "full":
		return "memory soak form: full (2,000,000 rounds)"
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
	case "full":
		return "memory soak: full, 2,000,000 rounds with the step-by-step observer"
	case "historical": // Older retained receipts still use this name.
		return "memory soak: historical, 2,000,000 rounds with the step-by-step observer"
	default:
		return fmt.Sprintf("memory soak: unrecognized form %q", form)
	}
}
