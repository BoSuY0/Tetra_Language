package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"tetra_language/compiler/internal/entryledger"
	"tetra_language/internal/compilergate"
	"tetra_language/internal/strictjson"
)

const buildVerdictSchema = "tetra.test.build-verdict.v1"

type buildVerdictRecord struct {
	Schema                   string              `json:"schema"`
	LedgerDigest             string              `json:"ledger_digest"`
	ValidationDigest         string              `json:"validation_digest"`
	BaselineImageIdentity    string              `json:"baseline_image_identity"`
	CurrentImageIdentity     string              `json:"current_image_identity"`
	BaselineCompilerIdentity []string            `json:"baseline_compiler_identities"`
	CurrentCompilerIdentity  string              `json:"current_compiler_identity"`
	GoBuilderIdentity        string              `json:"go_builder_identity"`
	ValidatorIdentity        string              `json:"validator_identity"`
	RequestedTests           []string            `json:"requested_tests"`
	Entries                  []buildVerdictEntry `json:"entries"`
	Tests                    []buildVerdictTest  `json:"tests"`
}

type buildVerdictEntry struct {
	Index            int    `json:"index"`
	EntryDigest      string `json:"entry_digest"`
	Test             string `json:"test"`
	CompilerIdentity string `json:"baseline_compiler_identity"`
	Status           string `json:"status"`
	Reason           string `json:"reason"`
	Detail           string `json:"detail,omitempty"`
	IRDiff           string `json:"ir_diff,omitempty"`
	ElapsedNS        int64  `json:"replay_elapsed_ns,omitempty"`
}

type buildVerdictTest struct {
	Test    string `json:"test"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Entries []int  `json:"entries"`
}

type replayPhaseTimings struct {
	ImageBeforeNS  int64 `json:"image_before_ns"`
	LedgerBeforeNS int64 `json:"ledger_before_ns"`
	WorkerBuildNS  int64 `json:"worker_build_ns"`
	ReplaysNS      int64 `json:"replays_ns"`
	LedgerAfterNS  int64 `json:"ledger_after_ns"`
	ImageAfterNS   int64 `json:"image_after_ns"`
	WriteNS        int64 `json:"write_ns"`
}

// replayValidated produces shadow evidence only. The caller must establish worker provenance
// and the non-compiler test inputs separately; this record does not authorize a skip.
func replayValidated(ledger, workDir, imageRoot, imageID, baselineImageID, validatorID,
	validationPath, output, replayDir string, workers int, requested []string,
	worker externalWorker, phases *replayPhaseTimings,
) error {
	if !imageDigest(imageID) || !imageDigest(baselineImageID) || !validDigest(validatorID) {
		return fmt.Errorf("current image, baseline image, and validator identities are required")
	}
	if workers < 1 || workers > 4 {
		return fmt.Errorf("worker count must be between 1 and 4")
	}
	imageRoot, err := filepath.EvalSymlinks(imageRoot)
	if err != nil {
		return fmt.Errorf("current image unavailable: %w", err)
	}
	imageRoot, err = filepath.Abs(imageRoot)
	if err != nil {
		return err
	}
	type imageCheck struct {
		elapsed int64
		err     error
	}
	imageResult := make(chan imageCheck, 1)
	go func() {
		start := time.Now()
		err := verifyImageIdentity(imageRoot, imageID)
		imageResult <- imageCheck{elapsed: time.Since(start).Nanoseconds(), err: err}
	}()
	imagePending := true
	defer func() {
		if imagePending {
			<-imageResult
		}
	}()
	start := time.Now()
	workDir, err = filepath.EvalSymlinks(workDir)
	if err != nil {
		return err
	}
	workDir, err = filepath.Abs(workDir)
	if err != nil || !insideWorkspaceCache(workDir) {
		return fmt.Errorf("work directory must be inside a workspace .cache")
	}
	output, err = newCacheRecordPath(output)
	if err != nil {
		return err
	}
	ledgerDigest, err := digestFile(ledger)
	if err != nil {
		return err
	}
	entries, err := readLedger(ledger)
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("invalid or empty entry ledger")
	}
	raw, err := os.ReadFile(validationPath)
	if err != nil {
		return fmt.Errorf("validation record unavailable: %w", err)
	}
	validationDigest := entryledger.Digest(raw)
	baseline, err := readValidationRecord(raw, entries, ledgerDigest, baselineImageID, validatorID)
	if err != nil {
		return err
	}
	selected := make(map[string]bool, len(requested))
	for _, name := range requested {
		selected[name] = true
	}
	if compilergate.MustEnroll() {
		for i, entry := range entries {
			if baseline.Entries[i].Validated && (requested == nil || selected[entry.Test]) &&
				entry.Entry != "NewIncrementalBuildSession" {
				return errIsolatedAdmission
			}
		}
	}
	if needsRecordedLookup(entries, requested) {
		if err := checkLookupSource(imageRoot, baseline.LookupSourceDigest); err != nil {
			return err
		}
	}
	phases.LedgerBeforeNS = time.Since(start).Nanoseconds()
	checked := <-imageResult
	imagePending = false
	phases.ImageBeforeNS = checked.elapsed
	if checked.err != nil {
		return checked.err
	}
	root, err := makeReplayRoot(workDir, replayDir)
	if err != nil {
		return err
	}
	start = time.Now()
	var binary, identity, goIdentity string
	if worker.path == "" && worker.digest == "" && worker.builder == "" {
		binary, identity, goIdentity, err = buildReplayWorker(imageRoot, root)
	} else {
		binary, identity, goIdentity, err = checkExternalWorker(worker)
	}
	if err != nil {
		return err
	}
	phases.WorkerBuildNS = time.Since(start).Nanoseconds()
	start = time.Now()
	record := buildVerdictRecord{
		Schema: buildVerdictSchema, LedgerDigest: ledgerDigest, ValidationDigest: validationDigest,
		BaselineImageIdentity: baselineImageID, CurrentImageIdentity: imageID,
		CurrentCompilerIdentity: identity, GoBuilderIdentity: goIdentity, ValidatorIdentity: validatorID,
		RequestedTests: requested, Entries: make([]buildVerdictEntry, len(entries)),
	}
	compilerIDs := make(map[string]bool)
	jobs := make(chan job)
	observations := make(chan observation, len(entries))
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				observations <- replay(root, item)
			}
		}()
	}
	for index, entry := range entries {
		prior := baseline.Entries[index]
		row := buildVerdictEntry{Index: index, EntryDigest: prior.EntryDigest, Test: entry.Test,
			CompilerIdentity: prior.CompilerIdentity, Status: "refused"}
		if prior.CompilerIdentity != "" {
			compilerIDs[prior.CompilerIdentity] = true
		}
		switch {
		case requested != nil && !selected[entry.Test]:
			row.Reason = "not_requested"
		case !prior.Validated:
			row.Reason, row.Detail = "baseline_unvalidated", prior.Reason
		default:
			jobs <- job{index: index, entry: entry, imageRoot: imageRoot, ledger: ledger,
				worker: binary, isolated: true, traced: true}
		}
		record.Entries[index] = row
	}
	close(jobs)
	wg.Wait()
	close(observations)
	for observation := range observations {
		row := &record.Entries[observation.index]
		row.ElapsedNS = observation.took.Nanoseconds()
		row.Status, row.Reason, row.Detail = classifyTracedReplay(observation, identity)
		if row.Status == "changed" {
			row.IRDiff = filepath.Join(root, fmt.Sprintf("entry-%06d.ir.diff", row.Index))
			if err := writeIRDiff(row.IRDiff, observation.job.entry, *observation.entry); err != nil {
				return err
			}
		}
	}
	for id := range compilerIDs {
		record.BaselineCompilerIdentity = append(record.BaselineCompilerIdentity, id)
	}
	sort.Strings(record.BaselineCompilerIdentity)
	if record.BaselineCompilerIdentity == nil {
		record.BaselineCompilerIdentity = []string{}
	}
	record.Tests = buildTestVerdicts(entries, record.Entries, requested)
	phases.ReplaysNS = time.Since(start).Nanoseconds()
	start = time.Now()
	if final, err := digestFile(ledger); err != nil || final != ledgerDigest {
		return fmt.Errorf("entry ledger changed during replay")
	}
	if final, err := digestFile(validationPath); err != nil || final != validationDigest {
		return fmt.Errorf("validation record changed during replay")
	}
	if final, err := digestFile(binary); err != nil || final != identity {
		return fmt.Errorf("current compiler executable changed during replay")
	}
	phases.LedgerAfterNS = time.Since(start).Nanoseconds()
	start = time.Now()
	if err := verifyImageIdentity(imageRoot, imageID); err != nil {
		return err
	}
	phases.ImageAfterNS = time.Since(start).Nanoseconds()
	start = time.Now()
	err = writeNewRecord(output, record)
	phases.WriteNS = time.Since(start).Nanoseconds()
	return err
}

func needsRecordedLookup(entries []entryledger.Entry, requested []string) bool {
	selected := make(map[string]bool, len(requested))
	for _, name := range requested {
		selected[name] = true
	}
	for _, entry := range entries {
		if entry.Build == nil || requested != nil && !selected[entry.Test] {
			continue
		}
		for _, file := range entry.Build.Files {
			if file.Class == "present" {
				return true
			}
		}
	}
	return false
}

func checkLookupSource(imageRoot, baselineDigest string) error {
	current, err := lookupSourceIdentity(imageRoot)
	if err != nil || !validDigest(baselineDigest) || current != baselineDigest {
		return fmt.Errorf("recorded lookup source is missing or changed")
	}
	return nil
}

func lookupSourceIdentity(imageRoot string) (string, error) {
	path := filepath.Join(imageRoot, "compiler/internal/module/loader.go")
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return "", fmt.Errorf("lookup source is unavailable or symbolic")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("lookup source is not a regular file")
	}
	return digestFile(path)
}

func imageDigest(value string) bool {
	return strings.HasPrefix(value, "sha256:") && validDigest(strings.TrimPrefix(value, "sha256:"))
}

func newCacheRecordPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("verdict record path is required")
	}
	absolute, err := filepath.Abs(path)
	if err != nil || filepath.Base(absolute) == "." || filepath.Base(absolute) == "/" {
		return "", fmt.Errorf("invalid verdict record path")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil || !insideWorkspaceCache(parent) {
		return "", fmt.Errorf("verdict record must be inside a workspace .cache")
	}
	path = filepath.Join(parent, filepath.Base(absolute))
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return "", fmt.Errorf("verdict record already exists or is inaccessible")
	}
	return path, nil
}

func writeNewRecord(path string, record buildVerdictRecord) error {
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, writeErr := f.Write(append(raw, '\n'))
	closeErr := f.Close()
	if writeErr != nil || n != len(raw)+1 || closeErr != nil {
		return fmt.Errorf("write verdict record failed")
	}
	return nil
}

func readValidationRecord(raw []byte, entries []entryledger.Entry, ledgerDigest,
	imageID, validatorID string,
) (validationRecord, error) {
	var record validationRecord
	if err := strictjson.Decode(raw, &record, strictjson.UnlimitedLimits()); err != nil {
		return record, fmt.Errorf("invalid validation record: %w", err)
	}
	if record.Schema != validationSchema || record.LedgerDigest != ledgerDigest ||
		record.ImageIdentity != imageID || record.ValidatorIdentity != validatorID {
		return record, fmt.Errorf("validation record identity differs")
	}
	if len(record.Entries) != len(entries) {
		return record, fmt.Errorf("validation record entry count differs")
	}
	for index, entry := range entries {
		row := record.Entries[index]
		encoded, err := json.Marshal(entry)
		if err != nil || row.Index != index || row.EntryDigest != entryledger.Digest(encoded) {
			return record, fmt.Errorf("validation record entry %d differs", index)
		}
		compiler, valid := recordedCompilerIdentity(entry.Build)
		identityMismatch := compiler != row.CompilerIdentity || (!valid && row.Validated)
		if identityMismatch || (row.Validated && row.Reason != "") ||
			(!row.Validated && !validationReason(row.Reason)) {
			return record, fmt.Errorf("validation record entry %d has invalid identity or reason", index)
		}
		if row.Validated {
			if compiler == "" || replayRefusal(entry) != "" || !entry.Unrecordable ||
				entry.Reason != entryledger.ShadowReason {
				return record, fmt.Errorf("validation record entry %d is not replayable", index)
			}
			build, err := json.Marshal(entry.Build)
			if err != nil || entry.InputDigest != entryledger.Digest(build) {
				return record, fmt.Errorf("validation record entry %d input digest differs", index)
			}
		}
	}
	return record, nil
}

func recordedCompilerIdentity(build *entryledger.BuildInput) (string, bool) {
	identity := ""
	if build == nil {
		return "", true
	}
	for _, file := range build.Files {
		if file.Class != "compiler" {
			continue
		}
		if identity != "" || file.Path != "/proc/self/exe" || !validDigest(file.Digest) {
			return "", false
		}
		identity = file.Digest
	}
	return identity, true
}

func validationReason(reason string) bool {
	switch reason {
	case "cache_hit", "recording_incomplete", "environment_mismatch", "runtime_mismatch",
		"arguments_mismatch", "image_mismatch", "input_mismatch", "tracer_refusal",
		"observation_missing", "output_mismatch":
		return true
	}
	return false
}

func classifyTracedReplay(observation observation, compilerID string) (string, string, string) {
	if observation.err != nil {
		return "refused", "tracer_refusal", observation.err.Error()
	}
	got, old := observation.entry, observation.job.entry
	if got == nil || got.Build == nil {
		return "refused", "observation_missing", ""
	}
	if got.Reason != entryledger.ShadowReason {
		return "refused", "recording_incomplete", got.Reason
	}
	identity, valid := recordedCompilerIdentity(got.Build)
	if !valid || identity != compilerID {
		return "refused", "compiler_mismatch", ""
	}
	if got.EnvDigest != old.EnvDigest {
		return "refused", "environment_mismatch", ""
	}
	if old.RuntimeDigest == "" || got.RuntimeDigest != old.RuntimeDigest ||
		got.Build.GoRuntimeVersion != old.Build.GoRuntimeVersion {
		return "refused", "runtime_mismatch", ""
	}
	if !slices.Equal(old.Build.ProcessArgs, got.Build.ProcessArgs) {
		return "refused", "arguments_mismatch", ""
	}
	if !outputsEqual(old, *got) {
		return "changed", "output_mismatch", ""
	}
	return "equal", "", ""
}

func buildTestVerdicts(entries []entryledger.Entry, results []buildVerdictEntry,
	requested []string,
) []buildVerdictTest {
	byTest := make(map[string][]int)
	unknown := false
	for index, entry := range entries {
		if entry.Test == "" || entry.Test == "unknown" {
			unknown = true
			continue
		}
		byTest[entry.Test] = append(byTest[entry.Test], index)
	}
	names := append([]string(nil), requested...)
	if requested == nil {
		for name := range byTest {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := make([]buildVerdictTest, 0, len(names))
	for _, name := range names {
		indices := byTest[name]
		if indices == nil {
			indices = []int{}
		}
		test := buildVerdictTest{Test: name, Status: "equal", Entries: indices}
		switch {
		case len(indices) == 0:
			test.Status, test.Reason = "unknown", "zero_builds"
		case requested == nil:
			test.Status, test.Reason = "unknown", "request_manifest_missing"
		case unknown:
			test.Status, test.Reason = "unknown", "unknown_attribution"
		}
		for _, index := range indices {
			row := results[index]
			if row.Status == "changed" {
				test.Status, test.Reason = "changed", row.Reason
				break
			}
			if row.Status != "equal" && test.Status == "equal" {
				test.Status, test.Reason = "unknown", row.Reason
			}
		}
		out = append(out, test)
	}
	return out
}
