package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"tetra_language/compiler/internal/entryledger"
)

const validationSchema = "tetra.test.build-validation.v1"

type validationRecord struct {
	Schema             string            `json:"schema"`
	LedgerDigest       string            `json:"ledger_digest"`
	ImageIdentity      string            `json:"image_identity"`
	ValidatorIdentity  string            `json:"validator_identity"`
	LookupSourceDigest string            `json:"lookup_source_bound_digest,omitempty"`
	Entries            []validationEntry `json:"entries"`
}

type validationEntry struct {
	Index            int    `json:"index"`
	EntryDigest      string `json:"entry_digest"`
	CompilerIdentity string `json:"compiler_identity"`
	Validated        bool   `json:"validated"`
	Reason           string `json:"reason"`
	Detail           string `json:"detail,omitempty"`
	ElapsedNS        int64  `json:"validation_elapsed_ns,omitempty"`
}

// Validation is additive. Records emitted here cannot authorize a skip.
func validateRecording(ledger, workDir, imageRoot, imageID, output string) error {
	if !validDigest(strings.TrimPrefix(imageID, "sha256:")) ||
		!strings.HasPrefix(imageID, "sha256:") {
		return fmt.Errorf("original image identity must be a sha256 digest")
	}
	imageRoot, err := filepath.EvalSymlinks(imageRoot)
	if err != nil {
		return fmt.Errorf("original image unavailable: %w", err)
	}
	imageRoot, err = filepath.Abs(imageRoot)
	if err != nil {
		return err
	}
	if err := verifyImageIdentity(imageRoot, imageID); err != nil {
		return err
	}
	workDir, err = filepath.EvalSymlinks(workDir)
	if err != nil {
		return err
	}
	workDir, err = filepath.Abs(workDir)
	if err != nil || !insideWorkspaceCache(workDir) {
		return fmt.Errorf("work directory must be inside a workspace .cache")
	}
	if output == "" {
		return fmt.Errorf("validation record path is required")
	}
	output, err = filepath.Abs(output)
	if err != nil || filepath.Base(output) == "." ||
		filepath.Base(output) == string(os.PathSeparator) {
		return fmt.Errorf("validation record path is required")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil || !insideWorkspaceCache(parent) {
		return fmt.Errorf("validation record must be inside a workspace .cache")
	}
	output = filepath.Join(parent, filepath.Base(output))
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		return fmt.Errorf("validation record already exists or is inaccessible")
	}
	before, err := digestFile(ledger)
	if err != nil {
		return err
	}
	entries, err := readLedger(ledger)
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("invalid or empty entry ledger")
	}
	after, err := digestFile(ledger)
	if err != nil || before != after {
		return fmt.Errorf("entry ledger changed while reading")
	}
	identity, err := entryledger.CompilerDigest()
	if err != nil || !validDigest(identity) {
		return fmt.Errorf("validator compiler identity unavailable")
	}
	lookupSource, err := lookupSourceIdentity(imageRoot)
	if err != nil || !validDigest(lookupSource) {
		return fmt.Errorf("original lookup source identity unavailable")
	}
	root, err := makeReplayRoot(workDir, "")
	if err != nil {
		return err
	}
	record := validationRecord{Schema: validationSchema, LedgerDigest: before,
		ImageIdentity: imageID, ValidatorIdentity: identity, LookupSourceDigest: lookupSource,
		Entries: make([]validationEntry, len(entries))}
	tainted := taintedEnvironments(entries)
	for index, entry := range entries {
		raw, marshalErr := json.Marshal(entry)
		if marshalErr != nil {
			return fmt.Errorf("serialize recorded entry: %w", marshalErr)
		}
		row := validationEntry{Index: index, EntryDigest: entryledger.Digest(raw)}
		var refusal string
		row.CompilerIdentity, refusal = originalValidationRefusal(entry, ledger, imageRoot, tainted)
		if refusal == "" {
			observation := replay(root, job{index: index, entry: entry, imageRoot: imageRoot,
				ledger: ledger, isolated: true, traced: true})
			row.ElapsedNS = observation.took.Nanoseconds()
			switch {
			case observation.err != nil:
				row.Reason, row.Detail = "tracer_refusal", observation.err.Error()
			case observation.entry == nil:
				row.Reason = "observation_missing"
			case observation.entry.Reason != entryledger.ShadowReason:
				row.Reason, row.Detail = "recording_incomplete", observation.entry.Reason
			case entry.EnvDigest != observation.entry.EnvDigest:
				row.Reason = "environment_mismatch"
			case entry.RuntimeDigest == "" || entry.RuntimeDigest != observation.entry.RuntimeDigest:
				row.Reason = "runtime_mismatch"
			case !slices.Equal(entry.Build.ProcessArgs, observation.entry.Build.ProcessArgs):
				row.Reason = "arguments_mismatch"
			case !outputsEqual(entry, *observation.entry):
				row.Reason = "output_mismatch"
			default:
				row.Validated = true
			}
		} else {
			row.Reason, row.Detail = validationRefusalCode(refusal), refusal
		}
		record.Entries[index] = row
	}
	finalDigest, err := digestFile(ledger)
	if err != nil || finalDigest != before {
		return fmt.Errorf("entry ledger changed during validation")
	}
	if err := verifyImageIdentity(imageRoot, imageID); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, writeErr := f.Write(append(raw, '\n'))
	closeErr := f.Close()
	if writeErr != nil || n != len(raw)+1 || closeErr != nil {
		return fmt.Errorf("write validation record failed")
	}
	return nil
}

func originalValidationRefusal(
	entry entryledger.Entry, ledger, imageRoot string, tainted map[string]bool,
) (string, string) {
	compilerIdentity := ""
	if entry.Build != nil {
		for _, file := range entry.Build.Files {
			if file.Class != "compiler" {
				continue
			}
			if compilerIdentity != "" || file.Path != "/proc/self/exe" || !validDigest(file.Digest) {
				return "", "compiler executable identity invalid"
			}
			compilerIdentity = file.Digest
		}
	}
	if reason := replayRefusal(entry); reason != "" {
		return compilerIdentity, reason
	}
	if !entry.Unrecordable || entry.Reason != entryledger.ShadowReason {
		return compilerIdentity, "recording is unrecordable: " + entry.Reason
	}
	if entry.Build.ImageRoot != imageRoot {
		return compilerIdentity, "recorded image path differs"
	}
	if len(entry.Build.ProcessArgs) == 0 {
		return compilerIdentity, "recorded process arguments unavailable"
	}
	if len(entry.Build.ProcessArgs) == 2 && entry.Build.ProcessArgs[1] == "-internal-tracer-fd" {
		return compilerIdentity, "recorded process arguments conflict with tracer control"
	}
	if entry.Build.GoRuntimeVersion != "go1.26.5-X:nodwarf5" ||
		entry.Build.GoRuntimeVersion != runtime.Version() {
		return compilerIdentity, "recorded runtime version differs"
	}
	buildRaw, err := json.Marshal(entry.Build)
	if err != nil || entryledger.Digest(buildRaw) != entry.InputDigest {
		return compilerIdentity, "recorded build input digest differs"
	}
	ref := entry.Build.Environment
	if ref == nil || tainted[ref.File] {
		return compilerIdentity, "process environment is incomplete or changed"
	}
	snapshot, err := entryledger.ReadEnvironmentSnapshot(ledger, ref)
	if err != nil {
		return compilerIdentity, err.Error()
	}
	if _, err := replayEnvironment(entry, snapshot); err != nil {
		return compilerIdentity, err.Error()
	}
	if !filepath.IsAbs(snapshot.LedgerPath) ||
		filepath.Clean(snapshot.LedgerPath) != snapshot.LedgerPath {
		return compilerIdentity, "original recorder control path unavailable"
	}
	for _, file := range entry.Build.Files {
		switch file.Class {
		case "image":
			name := filepath.Join(imageRoot, filepath.FromSlash(file.Path))
			resolved, err := filepath.EvalSymlinks(name)
			if err != nil {
				return compilerIdentity, "original image input unavailable"
			}
			if _, ok := relativeWithin(imageRoot, resolved); !ok {
				return compilerIdentity, "original image input escapes its root"
			}
			digest, err := digestFile(resolved)
			if err != nil || digest != file.Digest {
				return compilerIdentity, "original image input digest differs"
			}
		}
	}
	if compilerIdentity == "" {
		return "", "compiler executable identity unavailable"
	}
	for _, key := range []string{"error", "build_stats"} {
		if !validDigest(entry.OutputDigests[key]) {
			return compilerIdentity, "recorded output digest unavailable: " + key
		}
	}
	if entry.Entry != "NewIncrementalBuildSession" && entry.Error == "" &&
		!validDigest(entry.OutputDigests["executable"]) {
		return compilerIdentity, "recorded executable digest unavailable"
	}
	return compilerIdentity, ""
}

// validationRefusalCode is the closed set used for original-recording refusals.
func validationRefusalCode(reason string) string {
	switch {
	case strings.Contains(reason, "build reused the compiler cache"):
		return "cache_hit"
	case strings.Contains(reason, "environment") || strings.Contains(reason, "recorder control"):
		return "environment_mismatch"
	case strings.Contains(reason, "runtime"):
		return "runtime_mismatch"
	case strings.Contains(reason, "arguments"):
		return "arguments_mismatch"
	case strings.Contains(reason, "image"):
		return "image_mismatch"
	case strings.Contains(reason, "input digest"):
		return "input_mismatch"
	default:
		return "recording_incomplete"
	}
}

func taintedEnvironments(entries []entryledger.Entry) map[string]bool {
	tainted := make(map[string]bool)
	for _, entry := range entries {
		if entry.Build == nil || entry.Build.Environment == nil {
			continue
		}
		if strings.Contains(entry.Reason, "environment variable outside the allowlist:") ||
			strings.Contains(entry.Reason, "test changed the environment") ||
			strings.Contains(entry.Reason, "recorder controls changed during test") {
			tainted[entry.Build.Environment.File] = true
		}
	}
	return tainted
}

func validDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func digestFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
