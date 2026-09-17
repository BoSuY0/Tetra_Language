package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "amd-host-validation:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("amd-host-validation", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	outPath := flags.String("out", "amd-host-report.json", "private JSON report path")
	inputPath := flags.String("input", "", "validate a snapshot file instead of live CPUID")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}

	var snapshot AMDSnapshot
	var source string
	var err error
	if *inputPath == "" {
		snapshot, err = captureNativeSnapshot()
		source = reportSourceLiveCPUID
	} else {
		snapshot, err = readSnapshotFile(*inputPath)
		source = reportSourceSnapshotFile
	}
	if err != nil {
		return err
	}
	derived, err := validateAMDSnapshot(snapshot)
	if err != nil {
		return err
	}
	digest, err := snapshotSHA256(snapshot)
	if err != nil {
		return err
	}
	report := AMDHostReport{
		SchemaVersion:      reportSchemaV1,
		CapturedAtUTC:      time.Now().UTC().Format(time.RFC3339Nano),
		Source:             source,
		SnapshotSHA256:     digest,
		Snapshot:           snapshot,
		Derived:            derived,
		ExecutionAuthority: false,
	}
	raw, err := marshalReport(report)
	if err != nil {
		return err
	}
	if err := writePrivateAtomic(*outPath, raw); err != nil {
		return err
	}
	fmt.Printf(
		"AMD host validated: family=%d model=%d stepping=%d tier=%s snapshot=%s\n",
		derived.Family,
		derived.Model,
		derived.Stepping,
		derived.TestTier,
		digest,
	)
	fmt.Printf("Report: %s\n", *outPath)
	return nil
}
