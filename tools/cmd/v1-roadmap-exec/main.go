package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
	"tetra_language/tools/internal/v1roadmapexec/recovery"
	"tetra_language/tools/internal/v1roadmapexec/runner"
	"tetra_language/tools/internal/v1roadmapexec/scheduler"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == runner.InternalLaunchArg {
		if err := runner.InternalLaunchFromFDs(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(125)
		}
		os.Exit(0)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	if len(argv) != 1 || argv[0] != "policy" {
		fmt.Fprintln(stderr, "usage: v1-roadmap-exec policy")
		return 2
	}
	payload := struct {
		Schema      string                       `json:"schema"`
		States      []controller.State           `json:"states"`
		Transitions []string                     `json:"transitions"`
		Profiles    map[string]scheduler.Profile `json:"profiles"`
		Outputs     []string                     `json:"transaction_outputs"`
	}{"tetra.v1.roadmap-exec-policy.v1", controller.States(), controller.Transitions(), scheduler.Profiles(), recovery.ActiveOutputPaths()}
	encoded, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := stdout.Write(append(jcs, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
