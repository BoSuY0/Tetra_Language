package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"tetra_language/tools/validators/surface"
	"tetra_language/tools/validators/surfacesecurity"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("validate-surface-security-report", flag.ContinueOnError)
	reportPath := fs.String(
		"report",
		"",
		"path to tetra.surface.security-report.v1, security-permission.v1, or runtime report",
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *reportPath == "" {
		return fmt.Errorf("--report is required")
	}
	raw, err := os.ReadFile(*reportPath)
	if err != nil {
		return err
	}
	return validateSecurityReport(raw)
}

func validateSecurityReport(raw []byte) error {
	var envelope struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	if envelope.Schema == surfacesecurity.SchemaV1 {
		return surfacesecurity.ValidateReport(raw)
	}
	return surface.ValidateSecurityPermissionReport(raw)
}
