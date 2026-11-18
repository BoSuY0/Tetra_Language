package evidence

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/maps"
)

type ledgerEntry struct {
	Schema       *string           `json:"schema"`
	Test         *string           `json:"test"`
	Entry        *string           `json:"entry"`
	InputDigest  *string           `json:"input_digest"`
	EnvDigest    *string           `json:"env_digest"`
	Reason       *string           `json:"reason"`
	Unrecordable *bool             `json:"unrecordable"`
	Outputs      map[string]string `json:"output_digests"`
	Build        *struct {
		Files *[]struct {
			Class  string `json:"class"`
			Scope  string `json:"scope"`
			Path   string `json:"path"`
			Digest string `json:"digest"`
		} `json:"files"`
	} `json:"build"`
}

type LedgerInputs struct {
	Modules     []string
	Executables map[string]bool
	Complete    bool
	Reason      string
}

// ReadLedger extracts compiler-observed image files and executable digests.
// Empty ledgers need independent assurance that no unrecorded compiler API ran.
// Unrecordable entries or unsupported file states leave the input set incomplete.
func ReadLedger(raw []byte, testID, imageRoot string) (LedgerInputs, error) {
	result := LedgerInputs{Executables: make(map[string]bool), Complete: true}
	if !maps.CanonicalTestID(testID) || !filepath.IsAbs(imageRoot) ||
		(len(raw) != 0 && raw[len(raw)-1] != '\n') {
		return LedgerInputs{}, errors.New("invalid or truncated entry ledger")
	}
	modules := make(map[string]bool)
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), maxRecordBytes)
	for scanner.Scan() {
		var entry ledgerEntry
		err := strictjson.DecodeExtensible(scanner.Bytes(), &entry, strictjson.UnlimitedLimits())
		if err != nil || entry.Schema == nil ||
			*entry.Schema != "tetra.test.entry-ledger.v1" || entry.Test == nil ||
			*entry.Test != testID || entry.Entry == nil || *entry.Entry == "" ||
			entry.InputDigest == nil || entry.EnvDigest == nil || !isDigest(*entry.EnvDigest) ||
			entry.Reason == nil ||
			entry.Unrecordable == nil || entry.Outputs == nil {
			return LedgerInputs{}, errors.New("invalid or misattributed entry ledger row")
		}
		// An explicitly unrecordable entry may have no captured input to hash.
		// It remains unusable as proof, but is not a malformed ledger row.
		if !isDigest(*entry.InputDigest) && !(*entry.Unrecordable && *entry.Reason != "" &&
			*entry.InputDigest == "") {
			return LedgerInputs{}, errors.New("invalid or misattributed entry ledger row")
		}
		if digest := entry.Outputs["executable"]; digest != "" {
			if !isDigest(digest) {
				return LedgerInputs{}, errors.New("invalid executable digest")
			}
			result.Executables[digest] = true
		}
		if *entry.Unrecordable || *entry.Reason != "" || entry.Build == nil || entry.Build.Files == nil {
			result.Complete = false
			result.Reason = "compiler entry is unrecordable or lacks a build input list"
			continue
		}
		for _, file := range *entry.Build.Files {
			if file.Class != "image" || file.Path == "" || !isDigest(file.Digest) ||
				filepath.IsAbs(file.Path) || filepath.Clean(file.Path) != file.Path ||
				file.Path == ".." || strings.HasPrefix(file.Path, ".."+string(os.PathSeparator)) {
				result.Complete = false
				result.Reason = "compiler file state is not a sealed image file"
				continue
			}
			// A symlink could redirect the later recheck outside the image.
			path := imageRoot
			for _, part := range strings.Split(file.Path, string(os.PathSeparator)) {
				path = filepath.Join(path, part)
				info, err := os.Lstat(path)
				if err != nil || info.Mode()&os.ModeSymlink != 0 {
					return LedgerInputs{}, fmt.Errorf("unknown compiler input %s", file.Path)
				}
			}
			data, err := os.ReadFile(path)
			if err != nil || Digest(data) != file.Digest {
				return LedgerInputs{}, fmt.Errorf("compiler input changed: %s", file.Path)
			}
			modules[file.Path] = true
		}
	}
	if err := scanner.Err(); err != nil {
		return LedgerInputs{}, err
	}
	for path := range modules {
		result.Modules = append(result.Modules, path)
	}
	sort.Strings(result.Modules)
	return result, nil
}

// KnownChildren accepts only executables whose digest is in this test's ledger.
// It does not attest child reads, Go coverage, or compiler entry completeness.
func KnownChildren(trace TraceReport, testBinary string, ledger LedgerInputs) error {
	if trace.Schema != "tetra.verify.process-trace.v1" || !trace.Complete || trace.Reason != "" ||
		trace.ExitCode != 0 || len(trace.Executions) == 0 || !isDigest(testBinary) ||
		trace.Executions[0].Digest != testBinary {
		return errors.New("incomplete or mismatched process trace")
	}
	for _, child := range trace.Executions[1:] {
		if child.PID == trace.Executions[0].PID || !isDigest(child.Digest) ||
			!ledger.Executables[child.Digest] {
			return fmt.Errorf("unknown child executable: %s", child.Path)
		}
	}
	return nil
}
