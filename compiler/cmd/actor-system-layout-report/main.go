package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"tetra_language/compiler/internal/actorsrt"
	structuredcontractsv1 "tetra_language/compiler/internal/taskscopeabi/structured_contracts_v1"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses its own flag set. actorsrt registers a structured-contracts
// flag on flag.CommandLine, so this command never parses that set.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("actor-system-layout-report", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String(
		"out",
		"",
		"optional path to write the actor system layout report",
	)
	structured := flags.Bool(
		"structured-contracts",
		false,
		"regenerate and report the V1-066A structured-scope contracts",
	)
	root := flags.String(
		"root",
		".",
		"repository root holding the structured-contracts authorities and artifacts",
	)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	var value any = actorsrt.ActorSystemLayoutReport()
	if *structured {
		report, err := structuredReportV1(*root)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		value = report
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw = append(raw, '\n')
	if *out == "" {
		_, _ = stdout.Write(raw)
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.WriteFile(*out, raw, 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// structuredReportV1 regenerates the contracts from the authorities under
// root and binds the compiled actorsrt layout to the same derived rows.
func structuredReportV1(root string) (structuredcontractsv1.ReportV1, error) {
	report, err := structuredcontractsv1.BuildReportV1(root)
	if err != nil {
		return structuredcontractsv1.ReportV1{}, err
	}
	compiled := actorsrt.StructuredContractsLayoutReportV1()
	if err := bindCompiledRuntimeV1(report, compiled); err != nil {
		return structuredcontractsv1.ReportV1{}, err
	}
	report.CompiledRuntime = compiled
	return report, nil
}

func refuseV1(format string, args ...any) error {
	return fmt.Errorf("structured-contracts-v1: REJECT COMPILED_RUNTIME: "+format, args...)
}

func bindCompiledRuntimeV1(
	report structuredcontractsv1.ReportV1,
	compiled actorsrt.StructuredContractsReportV1,
) error {
	s := report.Selected
	scalars := []struct {
		name     string
		got      int
		selected uint64
	}{
		{"structured_mapping_bytes", compiled.StructuredMappingBytes, s.StructuredMappingBytes},
		{"kernel_binding_bytes", compiled.KernelBindingBytes, s.KernelBindingBytes},
		{"kernel_deadline_bytes", compiled.KernelDeadlineBytes, s.KernelDeadlineBytes},
		{"complete_fixed_bytes", compiled.CompleteFixedBytes, s.CompleteFixedBytes},
		{"dynamic_state_bytes", compiled.DynamicStateBytes, s.DynamicStateBytes},
	}
	for _, scalar := range scalars {
		if scalar.got < 0 || uint64(scalar.got) != scalar.selected {
			return refuseV1("%s compiled %d, regenerated %d", scalar.name, scalar.got,
				scalar.selected)
		}
	}
	if len(compiled.Records) != len(report.Records) {
		return refuseV1("%d compiled records, regenerated %d", len(compiled.Records),
			len(report.Records))
	}
	sizes := map[string]uintptr{
		"ActorScopeRegistryV1":          unsafe.Sizeof(actorsrt.ActorScopeRegistryV1{}),
		"ActorScopeOwnerV1":             unsafe.Sizeof(actorsrt.ActorScopeOwnerV1{}),
		"TaskScopeRowV1":                unsafe.Sizeof(actorsrt.TaskScopeRowV1{}),
		"TaskScopeMembershipV1":         unsafe.Sizeof(actorsrt.TaskScopeMembershipV1{}),
		"TaskCompletionIndexV1":         unsafe.Sizeof(actorsrt.TaskCompletionIndexV1{}),
		"KernelScopeOperationBindingV1": unsafe.Sizeof(actorsrt.KernelScopeOperationBindingV1{}),
	}
	for index, record := range report.Records {
		got := compiled.Records[index]
		if got.Name != record.Name || uint64(got.Size) != record.SizeBytes ||
			uint64(got.Alignment) != record.AlignBytes || uint64(got.Count) != record.Count ||
			uint64(got.TotalBytes) != record.TotalBytes {
			return refuseV1("record %d compiled %+v, regenerated %+v", index, got, record)
		}
		if size, ok := sizes[record.Name]; !ok || uint64(size) != record.SizeBytes {
			return refuseV1("%s unsafe.Sizeof %d, regenerated %d", record.Name, size,
				record.SizeBytes)
		}
	}
	for _, invariant := range compiled.Invariants {
		if !invariant.Pass {
			return refuseV1("compiled invariant %s fails", invariant.Name)
		}
	}
	return nil
}
