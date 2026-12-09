//go:build linux && amd64

package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tetra_language/internal/strictjson"
)

const branchArmMemoryUsage = "usage: validate-test-all-summary read-branch-arm-memory " +
	"--receipt FILE --expectation FILE --expectation-sha256 SHA256"

func runBranchArmMemoryOriginal(args []string, out, diagnostic io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, branchArmMemoryUsage)
		fmt.Fprintln(out, "Linux/amd64 local receipt check. Use absolute paths and a private receipt.")
		fmt.Fprintln(out, "Expectation JSON must contain exactly these fields:")
		fmt.Fprintln(out, "  case, caller_attempt_id, observed_soak_tier, observer, configured_rounds,")
		fmt.Fprintln(out, "  generated_source_sha256, selected_subject_name, selected_path_sha256,")
		fmt.Fprintln(out, "  receipt_size, receipt_sha256")
		fmt.Fprintln(out,
			"Success verifies receipt bytes and scope only; it does not report a test verdict.")
		return 0
	}

	flags := flag.NewFlagSet("read-branch-arm-memory", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options := make(map[string]string, 3)
	for _, name := range []string{"receipt", "expectation", "expectation-sha256"} {
		flags.Func(name, "", func(value string) error {
			if _, seen := options[name]; seen || value == "" {
				return errors.New("option must be supplied exactly once")
			}
			options[name] = value
			return nil
		})
	}
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || len(options) != 3 {
		fmt.Fprintln(diagnostic, branchArmMemoryUsage)
		return 2
	}
	pin := options["expectation-sha256"]
	expected, ok := readBranchArmMemoryExpectation(options["expectation"], pin)
	if !ok {
		fmt.Fprintln(diagnostic,
			"Memory original unavailable: independent expectation is absent or invalid")
		return 2
	}
	observation, err := readBranchArmMemoryOriginal(options["receipt"], expected)
	if err != nil {
		fmt.Fprintln(diagnostic, "Memory original unavailable:", err)
		return 2
	}
	report := map[string]any{
		"status": observation.Status, "expectation_sha256": pin,
		"receipt_size": observation.ReceiptSize, "receipt_sha256": observation.ReceiptSHA256,
		"case": observation.Scope.Case, "caller_attempt_id": observation.Scope.CallerAttemptID,
		"observed_soak_tier": observation.Scope.ObservedSoakTier, "observer": observation.Scope.Observer,
		"configured_rounds":        observation.Scope.ConfiguredRounds,
		"generated_source_sha256":  observation.Scope.GeneratedSourceSHA256,
		"selected_subject_name":    observation.Scope.SelectedSubjectName,
		"selected_path_sha256":     observation.Scope.SelectedPathSHA256,
		"observed_exec_file_match": observation.ObservedExecFileMatch,
		"waited_exit_code":         observation.WaitedExitCode, "samples": observation.Samples,
		"virtual_cap_kib": observation.VirtualCapKiB, "resident_limit_kib": observation.ResidentLimitKiB,
		"peak_rss_kib": observation.PeakRSSKiB, "peak_pss_kib": observation.PeakPSSKiB,
		"peak_anon_huge_kib": observation.PeakAnonHugeKiB,
		"stdout_bytes":       observation.StdoutBytes, "stderr_bytes": observation.StderrBytes,
		"unavailable": append(observation.Unavailable, "independent timing"),
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		fmt.Fprintln(diagnostic, "Memory original observation could not be written")
		return 2
	}
	return 0
}

func readBranchArmMemoryExpectation(path, pin string) (branchArmMemoryExpectation, bool) {
	empty := branchArmMemoryExpectation{}
	name := filepath.Base(path)
	if !filepath.IsAbs(path) || filepath.Clean(path) != path ||
		!retainedOriginalFilename(name) || !protectedSHA256(pin) {
		return empty, false
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return empty, false
	}
	defer root.Close()
	const limit = 4096
	raw, err := readBoundedRetainedOriginal(root, name, limit)
	if err != nil || providerWitnessDigest(raw) != pin {
		return empty, false
	}
	var expected branchArmMemoryExpectation
	fields := []struct {
		name string
		into any
	}{
		{"case", &expected.Scope.Case},
		{"caller_attempt_id", &expected.Scope.CallerAttemptID},
		{"observed_soak_tier", &expected.Scope.ObservedSoakTier},
		{"observer", &expected.Scope.Observer},
		{"configured_rounds", &expected.Scope.ConfiguredRounds},
		{"generated_source_sha256", &expected.Scope.GeneratedSourceSHA256},
		{"selected_subject_name", &expected.Scope.SelectedSubjectName},
		{"selected_path_sha256", &expected.Scope.SelectedPathSHA256},
		{"receipt_size", &expected.ReceiptSize},
		{"receipt_sha256", &expected.ReceiptSHA256},
	}
	limits := strictjson.Limits{MaxInputBytes: limit, MaxDepth: 2, MaxObjectKeys: len(fields),
		MaxArrayItems: 1, MaxValues: len(fields) + 1, MaxStringBytes: 256}
	var values map[string]json.RawMessage
	if strictjson.Decode(raw, &values, limits) != nil || len(values) != len(fields) {
		return empty, false
	}
	for _, field := range fields {
		value := values[field.name]
		if len(value) == 0 || bytes.Equal(value, []byte("null")) ||
			strictjson.Decode(value, field.into, limits) != nil {
			return empty, false
		}
	}
	return expected, true
}
