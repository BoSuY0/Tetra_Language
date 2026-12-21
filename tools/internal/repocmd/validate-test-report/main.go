package command

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"tetra_language/tools/internal/reportdecode"
	"tetra_language/tools/internal/verify/testreport"
)

type testReportEnvelope = testreport.Envelope

const testReportArtifact = "tetra.release.v0_2_0.test-report.v1"

func main() {
	var reportPath, sourceRoots, native string
	var selection sourceSelection
	flag.StringVar(&reportPath, "report", "", "path to tetra test JSON or TOON report")
	flag.StringVar(&native, "run-native", "", "run this native CLI and emit its JSON report")
	flag.StringVar(&sourceRoots, "source-roots", "", "comma-separated examples,lib,packages")
	flag.StringVar(&selection.root, "source-tree", ".", "checkout for the source check")
	flag.StringVar(&selection.target, "source-target", "", "canonical target for the source check")
	flag.StringVar(&selection.filter, "source-run", "", "expected test name filter")
	flag.IntVar(&selection.jobs, "source-jobs", 1, "native test workers (1..4)")
	flag.Parse()
	if selection.jobs < 1 || selection.jobs > 4 || native == "" && selection.jobs != 1 {
		fmt.Fprintln(os.Stderr, "--source-jobs needs --run-native and a worker count of 1..4")
		os.Exit(2)
	}

	if (reportPath == "") == (native == "") || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "provide exactly one of --report and --run-native")
		os.Exit(2)
	}
	var inv *sourceInventory
	var err error
	if sourceRoots != "" || native != "" || selection.root != "." ||
		selection.target != "" || selection.filter != "" {
		selection.roots = strings.Split(sourceRoots, ",")
		inv, err = selection.inventory()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	var raw []byte
	if native != "" {
		raw, err = selection.run(native, inv)
		if _, writeErr := os.Stdout.Write(raw); err == nil {
			err = writeErr
		}
	} else {
		raw, err = os.ReadFile(reportPath)
		if err == nil {
			err = validateTestReport(raw, inv)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateTestReport(raw []byte, inv *sourceInventory) error {
	var report testReportEnvelope
	if err := reportdecode.DecodeStrict(raw, &report); err != nil {
		return err
	}
	if err := report.Validate(inv != nil); err != nil {
		return err
	}
	if inv != nil {
		return inv.validate(report)
	}
	return nil
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
