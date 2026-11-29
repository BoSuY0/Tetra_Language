package proof

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/maps"
)

type ReplayConsult struct {
	Consult       bool    `json:"consult"`
	TestSeconds   float64 `json:"test_seconds"`
	ReplaySeconds float64 `json:"replay_seconds"`
	Reason        string  `json:"reason"`
}

// ConsultReplay permits one calibration when the replay cost is not measured.
// The caller must record that measurement and supply it to later consults.
// testSeconds is the last fresh, untraced duration of the whole test.
func ConsultReplay(testSeconds, replaySeconds float64, ready bool) ReplayConsult {
	result := ReplayConsult{TestSeconds: testSeconds, ReplaySeconds: replaySeconds}
	if !ready {
		result.Reason = "replay provenance or execution inputs are incomplete"
	} else if math.IsNaN(replaySeconds) || math.IsInf(replaySeconds, 0) || replaySeconds < 0 {
		result.Reason = "replay cost is invalid"
	} else if math.IsNaN(testSeconds) || math.IsInf(testSeconds, 0) {
		result.Reason = "test duration is invalid"
	} else if replaySeconds == 0 {
		result.Consult = true
		result.Reason = "measure replay cost once"
	} else if testSeconds <= 0 {
		result.Reason = "avoidable test duration is not measured"
	} else if testSeconds <= replaySeconds {
		result.Reason = "measured test duration does not exceed replay cost"
	} else {
		result.Consult = true
		result.Reason = "measured test duration exceeds replay cost"
	}
	return result
}

// ConsultAndReplay invokes the supplied replay at most once and only when the
// expected saving exceeds its measured cost or a calibration is needed, and
// the caller has bound inputs.
func ConsultAndReplay(ctx context.Context, testSeconds, replaySeconds float64, ready bool,
	replay func(context.Context) (VerdictOutcome, error)) (ReplayConsult, *VerdictOutcome, error) {
	decision := ConsultReplay(testSeconds, replaySeconds, ready && replay != nil)
	if !decision.Consult {
		return decision, nil, nil
	}
	if err := ctx.Err(); err != nil {
		return decision, nil, err
	}
	outcome, err := replay(ctx)
	return decision, &outcome, err
}

// VerdictAttestation contains facts established outside the compiler verdict.
// Every field is required before the adapter can produce a replay candidate.
type VerdictAttestation struct {
	LedgerOrigin, ValidationOrigin, VerdictOrigin, ImageLease, WorkerProvenance bool
	ToolchainAndModules, Instruments, TestAttribution                           bool
	WholeEnvironment, NonCompilerInputs, CacheAndProfile                        bool
}

// VerdictBinding supplies independently obtained identities. Digests are hex
// SHA-256, except the two full image IDs, which carry the sha256: prefix.
type VerdictBinding struct {
	TestID, LedgerDigest, ValidationDigest string
	VerdictDigest, LookupSourceDigest      string
	BaselineImage, CurrentImage, Validator string
	CurrentWorker, GoBuilder               string
	EnvironmentDigest, EnvironmentSnapshot string
	ArgumentsDigest, RuntimeDigest         string
	RequestedTests                         []string
	Attestation                            VerdictAttestation
}

type VerdictOutcome struct {
	TestID         string       `json:"test_id"`
	ReportedStatus string       `json:"reported_status"`
	Reason         string       `json:"reason,omitempty"`
	Entries        int          `json:"entries"`
	Changed        int          `json:"changed"`
	Candidate      bool         `json:"candidate"`
	Replay         ReplayReport `json:"-"`
}

type buildVerdict struct {
	Schema                string   `json:"schema"`
	LedgerDigest          string   `json:"ledger_digest"`
	ValidationDigest      string   `json:"validation_digest"`
	BaselineImageIdentity string   `json:"baseline_image_identity"`
	CurrentImageIdentity  string   `json:"current_image_identity"`
	BaselineCompilers     []string `json:"baseline_compiler_identities"`
	CurrentCompiler       string   `json:"current_compiler_identity"`
	GoBuilder             string   `json:"go_builder_identity"`
	Validator             string   `json:"validator_identity"`
	Requested             []string `json:"requested_tests"`
	Entries               []verdictEntry
	Tests                 []verdictTest
}

type verdictEntry struct {
	Index            *int    `json:"index"`
	EntryDigest      string  `json:"entry_digest"`
	Test             string  `json:"test"`
	BaselineCompiler string  `json:"baseline_compiler_identity"`
	Status           string  `json:"status"`
	Reason           *string `json:"reason"`
	Detail           string  `json:"detail,omitempty"`
	IRDiff           string  `json:"ir_diff,omitempty"`
	ElapsedNS        int64   `json:"replay_elapsed_ns,omitempty"`
}

type verdictTest struct {
	Test, Status string
	Reason       *string `json:"reason"`
	Entries      []int
}

type verdictValidation struct {
	Schema       string `json:"schema"`
	LedgerDigest string `json:"ledger_digest"`
	Image        string `json:"image_identity"`
	Validator    string `json:"validator_identity"`
	LookupSource string `json:"lookup_source_bound_digest,omitempty"`
	Entries      []struct {
		Index            *int    `json:"index"`
		EntryDigest      string  `json:"entry_digest"`
		CompilerIdentity string  `json:"compiler_identity"`
		Validated        *bool   `json:"validated"`
		Reason           *string `json:"reason"`
		Detail           string  `json:"detail,omitempty"`
		ElapsedNS        int64   `json:"validation_elapsed_ns,omitempty"`
	}
}

type verdictLedgerEntry struct {
	Schema, Test, Entry string
	Environment         string `json:"env_digest"`
	Runtime             string `json:"runtime_digest"`
	Build               *struct {
		ProcessArgs []string `json:"process_args"`
		Environment *struct {
			Digest string `json:"digest"`
		} `json:"environment_snapshot"`
		Files []struct {
			Class, Path, Digest string
		} `json:"files"`
	} `json:"build"`
}

// ReadBuildVerdict authenticates the exact ledger, validation bytes, image
// IDs, validator and per-test attribution. It never enables a proof rule.
// The input readers must refer to immutable bytes held for the whole call.
func ReadBuildVerdict(verdictReader, validationReader, ledgerReader io.Reader,
	binding VerdictBinding) (VerdictOutcome, error) {
	var outcome VerdictOutcome
	outcome.TestID = binding.TestID
	if !maps.CanonicalTestID(binding.TestID) || !validVerdictDigest(binding.LedgerDigest) ||
		!validVerdictDigest(binding.ValidationDigest) || !validVerdictImage(binding.BaselineImage) ||
		!validVerdictImage(binding.CurrentImage) || !validVerdictDigest(binding.Validator) ||
		len(binding.RequestedTests) == 0 {
		return outcome, errors.New("verdict binding is incomplete")
	}
	selected := map[string]bool{}
	for _, id := range binding.RequestedTests {
		if !maps.CanonicalTestID(id) || selected[id] {
			return outcome, errors.New("invalid or duplicate requested test")
		}
		selected[id] = true
	}
	if !selected[binding.TestID] {
		return outcome, errors.New("test is absent from the authenticated request")
	}
	verdictRaw, err := io.ReadAll(io.LimitReader(verdictReader, 64<<20+1))
	if err != nil || len(verdictRaw) > 64<<20 ||
		(binding.VerdictDigest != "" && verdictHash(verdictRaw) != binding.VerdictDigest) {
		return outcome, errors.New("verdict bytes are unavailable or differ from their recorded digest")
	}
	var verdict buildVerdict
	if err := readVerdictJSON(bytes.NewReader(verdictRaw), &verdict); err != nil {
		return outcome, fmt.Errorf("invalid build verdict: %w", err)
	}
	if verdict.Schema != "tetra.test.build-verdict.v1" ||
		verdict.LedgerDigest != binding.LedgerDigest ||
		verdict.ValidationDigest != binding.ValidationDigest ||
		verdict.BaselineImageIdentity != binding.BaselineImage ||
		verdict.CurrentImageIdentity != binding.CurrentImage || verdict.Validator != binding.Validator ||
		!validVerdictDigest(verdict.CurrentCompiler) || !validVerdictDigest(verdict.GoBuilder) ||
		!sameVerdictStrings(verdict.Requested, binding.RequestedTests) {
		return outcome, errors.New("build verdict identity or request does not match")
	}
	validationRaw, err := io.ReadAll(io.LimitReader(validationReader, 64<<20+1))
	if err != nil || len(validationRaw) > 64<<20 ||
		verdictHash(validationRaw) != binding.ValidationDigest {
		return outcome, errors.New("validation record digest does not match")
	}
	var validation verdictValidation
	if err := readVerdictJSON(bytes.NewReader(validationRaw), &validation); err != nil ||
		validation.Schema != "tetra.test.build-validation.v1" ||
		validation.LedgerDigest != binding.LedgerDigest || validation.Image != binding.BaselineImage ||
		validation.Validator != binding.Validator || len(validation.Entries) != len(verdict.Entries) {
		return outcome, errors.New("validation record identity or entries do not match")
	}
	if binding.LookupSourceDigest != "" && validation.LookupSource != binding.LookupSourceDigest {
		return outcome, errors.New("module lookup source differs from the validation record")
	}
	return readVerdictLedger(verdict, validation, ledgerReader, binding, outcome)
}

func readVerdictLedger(verdict buildVerdict, validation verdictValidation, ledgerReader io.Reader,
	binding VerdictBinding, outcome VerdictOutcome) (VerdictOutcome, error) {
	h := sha256.New()
	reader := bufio.NewReader(io.TeeReader(ledgerReader, h))
	var selectedEntries []replayEntry
	var selectedIndices []int
	compilers := map[string]bool{}
	unknownAttribution, needsLookup := false, false
	index := 0
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil || len(line) > 64<<20 || len(line) == 1 || index >= len(verdict.Entries) {
			return outcome, errors.New("entry ledger is truncated, oversized, or has extra rows")
		}
		line = line[:len(line)-1]
		var entry verdictLedgerEntry
		if strictjson.DecodeExtensible(line, &entry, strictjson.UnlimitedLimits()) != nil ||
			entry.Schema != "tetra.test.entry-ledger.v1" ||
			entry.Entry == "" {
			return outcome, fmt.Errorf("invalid ledger entry %d", index)
		}
		row, baseline := verdict.Entries[index], validation.Entries[index]
		digest := verdictHash(line)
		if row.Index == nil || *row.Index != index || baseline.Index == nil || *baseline.Index != index ||
			row.EntryDigest != digest || baseline.EntryDigest != digest || row.Test != entry.Test ||
			baseline.Validated == nil || baseline.Reason == nil || row.Reason == nil ||
			row.BaselineCompiler != baseline.CompilerIdentity {
			return outcome, fmt.Errorf("verdict or validation entry %d differs from the ledger", index)
		}
		compiler, err := ledgerCompiler(entry)
		if err != nil || compiler != baseline.CompilerIdentity ||
			(*baseline.Validated && (compiler == "" || *baseline.Reason != "")) ||
			(!*baseline.Validated && !validValidationReason(*baseline.Reason)) {
			return outcome, fmt.Errorf("invalid compiler identity or validation at entry %d", index)
		}
		if compiler != "" {
			compilers[compiler] = true
		}
		if err := checkVerdictRow(row, *baseline.Validated, *baseline.Reason,
			entry.Test, binding.RequestedTests); err != nil {
			return outcome, fmt.Errorf("entry %d: %w", index, err)
		}
		if entry.Test == "" || entry.Test == "unknown" {
			unknownAttribution = true
		} else if !maps.CanonicalTestID(entry.Test) {
			return outcome, fmt.Errorf("invalid ledger test attribution at entry %d", index)
		}
		if entry.Test == binding.TestID {
			if entry.Build != nil {
				for _, file := range entry.Build.Files {
					needsLookup = needsLookup || file.Class == "present"
				}
			}
			if err := checkVerdictContext(entry, binding); err != nil {
				return outcome, fmt.Errorf("entry %d: %w", index, err)
			}
			selectedIndices = append(selectedIndices, index)
			outcome.Entries++
			if row.Status == "changed" {
				outcome.Changed++
			}
			entryName, status, reason, unrecordable, rowIndex := entry.Entry, row.Status, *row.Reason,
				row.Status == "refused", index
			selectedEntries = append(selectedEntries, replayEntry{Index: &rowIndex, Entry: &entryName,
				Status: &status, Reason: &reason, Unrecordable: &unrecordable})
		}
		index++
	}
	if index == 0 || index != len(verdict.Entries) ||
		hex.EncodeToString(h.Sum(nil)) != binding.LedgerDigest {
		return outcome, errors.New("ledger digest or entry count does not match")
	}
	compilerIDs := make([]string, 0, len(compilers))
	for id := range compilers {
		compilerIDs = append(compilerIDs, id)
	}
	sort.Strings(compilerIDs)
	if !sameVerdictStrings(compilerIDs, verdict.BaselineCompilers) {
		return outcome, errors.New("baseline compiler identity list differs")
	}
	var testRow *verdictTest
	seenTests := map[string]bool{}
	for i := range verdict.Tests {
		row := &verdict.Tests[i]
		if !maps.CanonicalTestID(row.Test) || row.Reason == nil || seenTests[row.Test] {
			return outcome, errors.New("invalid or duplicate verdict test")
		}
		seenTests[row.Test] = true
		if row.Test == binding.TestID {
			testRow = row
		}
	}
	if len(seenTests) != len(binding.RequestedTests) || testRow == nil ||
		!sameVerdictIndices(testRow.Entries, selectedIndices) {
		return outcome, errors.New("verdict test attribution or entry list differs")
	}
	for _, id := range binding.RequestedTests {
		if !seenTests[id] {
			return outcome, errors.New("requested verdict test is missing")
		}
	}
	status, reason := "equal", ""
	if len(selectedEntries) == 0 {
		status, reason = "unknown", "zero_builds"
	} else if unknownAttribution {
		status, reason = "unknown", "unknown_attribution"
	}
	for _, entry := range selectedEntries {
		if *entry.Status == "changed" {
			status, reason = "changed", *entry.Reason
			break
		}
		if *entry.Status != "equal" && status == "equal" {
			status, reason = "unknown", *entry.Reason
		}
	}
	if testRow.Status != status || *testRow.Reason != reason {
		return outcome, errors.New("test verdict does not match its entries")
	}
	outcome.ReportedStatus, outcome.Reason = status, reason
	if status != "equal" {
		return outcome, nil
	}
	missing := verdictMissingBindings(binding, verdict, validation, needsLookup)
	if len(missing) != 0 {
		outcome.Reason = "equal output is not a candidate: " + strings.Join(missing, ", ")
		return outcome, nil
	}
	schema, mode, inside, empty := "tetra.test.build-replay.v1", "replay", true, ""
	testID := binding.TestID
	outcome.Replay = ReplayReport{Schema: &schema, Mode: &mode, Tests: []replayTest{{Test: &testID,
		InsideRecord: &inside, Reason: &empty, Entries: selectedEntries}}}
	if !outcome.Replay.equal(binding.TestID) {
		return VerdictOutcome{}, errors.New("authenticated replay failed its own validation")
	}
	outcome.Candidate = true
	return outcome, nil
}

func readVerdictJSON(reader io.Reader, value any) error {
	raw, err := io.ReadAll(io.LimitReader(reader, 64<<20+1))
	if err != nil || len(raw) > 64<<20 {
		return errors.New("JSON is unavailable or oversized")
	}
	return strictjson.Decode(raw, value, strictjson.UnlimitedLimits())
}

func validVerdictDigest(value string) bool {
	if len(value) != sha256.Size*2 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validVerdictImage(value string) bool {
	return strings.HasPrefix(value, "sha256:") &&
		validVerdictDigest(strings.TrimPrefix(value, "sha256:"))
}

func verdictHash(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func sameVerdictStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameVerdictIndices(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ledgerCompiler(entry verdictLedgerEntry) (string, error) {
	if entry.Build == nil {
		return "", nil
	}
	identity := ""
	for _, file := range entry.Build.Files {
		if file.Class != "compiler" {
			continue
		}
		if identity != "" || file.Path != "/proc/self/exe" || !validVerdictDigest(file.Digest) {
			return "", errors.New("invalid recorded compiler identity")
		}
		identity = file.Digest
	}
	return identity, nil
}

func validValidationReason(reason string) bool {
	switch reason {
	case "cache_hit", "recording_incomplete", "environment_mismatch", "runtime_mismatch",
		"arguments_mismatch", "image_mismatch", "input_mismatch", "tracer_refusal",
		"observation_missing", "output_mismatch":
		return true
	}
	return false
}

func checkVerdictRow(row verdictEntry, validated bool, validationReason, test string,
	requested []string) error {
	selected := false
	for _, id := range requested {
		selected = selected || id == test
	}
	if row.ElapsedNS < 0 {
		return errors.New("negative replay duration")
	}
	if !selected {
		if row.Status != "refused" || *row.Reason != "not_requested" {
			return errors.New("unrequested entry was replayed")
		}
		return nil
	}
	if !validated {
		if row.Status != "refused" || *row.Reason != "baseline_unvalidated" ||
			row.Detail != validationReason {
			return errors.New("unvalidated baseline was replayed")
		}
		return nil
	}
	switch row.Status {
	case "equal":
		if *row.Reason == "" {
			return nil
		}
	case "changed":
		if *row.Reason == "output_mismatch" {
			return nil
		}
	case "refused":
		switch *row.Reason {
		case "tracer_refusal", "observation_missing", "recording_incomplete", "compiler_mismatch",
			"environment_mismatch", "runtime_mismatch", "arguments_mismatch":
			return nil
		}
	}
	return errors.New("invalid replay status or reason")
}

func checkVerdictContext(entry verdictLedgerEntry, binding VerdictBinding) error {
	if binding.EnvironmentDigest != "" && entry.Environment != binding.EnvironmentDigest {
		return errors.New("whole environment differs")
	}
	if binding.RuntimeDigest != "" && entry.Runtime != binding.RuntimeDigest {
		return errors.New("runtime profile differs")
	}
	if binding.ArgumentsDigest != "" || binding.EnvironmentSnapshot != "" {
		if entry.Build == nil || entry.Build.Environment == nil {
			return errors.New("recorded arguments or environment snapshot are absent")
		}
		args, err := json.Marshal(entry.Build.ProcessArgs)
		if err != nil ||
			(binding.ArgumentsDigest != "" && verdictHash(args) != binding.ArgumentsDigest) ||
			(binding.EnvironmentSnapshot != "" &&
				entry.Build.Environment.Digest != binding.EnvironmentSnapshot) {
			return errors.New("recorded arguments or environment snapshot differ")
		}
	}
	return nil
}

func verdictMissingBindings(b VerdictBinding, v buildVerdict,
	validation verdictValidation, needsLookup bool) []string {
	var missing []string
	add := func(ok bool, name string) {
		if !ok {
			missing = append(missing, name)
		}
	}
	add(b.Attestation.LedgerOrigin, "ledger origin")
	add(b.Attestation.ValidationOrigin, "validation origin")
	add(b.Attestation.VerdictOrigin && validVerdictDigest(b.VerdictDigest), "verdict origin")
	add(b.Attestation.ImageLease, "image lease")
	add(b.Attestation.WorkerProvenance && validVerdictDigest(b.CurrentWorker) &&
		b.CurrentWorker == v.CurrentCompiler, "worker provenance (recorded digest missing or mismatched)")
	add(b.Attestation.ToolchainAndModules && validVerdictDigest(b.GoBuilder) &&
		b.GoBuilder == v.GoBuilder, "toolchain and module inputs (identity missing or mismatched)")
	add(b.Attestation.Instruments, "instrument identity (instrument set not independently recorded)")
	if needsLookup {
		add(validVerdictDigest(b.LookupSourceDigest) && b.LookupSourceDigest == validation.LookupSource,
			"module lookup source")
	}
	add(b.Attestation.TestAttribution, "test attribution")
	add(b.Attestation.WholeEnvironment && validVerdictDigest(b.EnvironmentDigest) &&
		validVerdictDigest(b.EnvironmentSnapshot) && validVerdictDigest(b.ArgumentsDigest) &&
		validVerdictDigest(b.RuntimeDigest), "whole environment and arguments (context not bound)")
	add(b.Attestation.NonCompilerInputs, "non-compiler inputs (map or import closure not established)")
	add(b.Attestation.CacheAndProfile, "cache and profile (reads not ruled out)")
	return missing
}
