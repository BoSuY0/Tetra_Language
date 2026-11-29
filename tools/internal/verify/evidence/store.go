// Package evidence stores observations for named tests. It never enables a proof.
package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

const maxRecordBytes = 64 << 20

// Binding identifies the exact execution environment. Digests are SHA-256 hex strings.
type Binding struct {
	Test               selector.Test `json:"test"`
	ImageDigest        string        `json:"image_digest"`
	ImageLevel         slot.Level    `json:"image_level"`
	Binary             string        `json:"binary_sha256"`
	Environment        string        `json:"environment_sha256"`
	BuildConfiguration string        `json:"build_configuration_sha256"`
}

// NewBinding refuses live images. The caller hashes the actual binary, full
// environment and build configuration used by the one-test process.
func NewBinding(test selector.Test, image slot.Image, binary, environment,
	configuration string) (Binding, error) {
	b := Binding{Test: test, ImageDigest: image.Digest, ImageLevel: image.Level,
		Binary: binary, Environment: environment, BuildConfiguration: configuration}
	if !image.Sealed || validateBinding(b) != nil {
		return Binding{}, errors.New("incomplete or unsealed execution binding")
	}
	return b, nil
}

// Pass records a fresh, successful execution, including incomplete observations.
// Incomplete inputs may be inspected but must never authorize a skip.
type Pass struct {
	Schema       string           `json:"schema"`
	RunID        string           `json:"run_id"`
	Binding      Binding          `json:"binding"`
	Passed       bool             `json:"passed"`
	OutputDigest string           `json:"output_sha256"`
	Seconds      float64          `json:"seconds"`
	Observation  maps.Observation `json:"observation"`
	Inputs       maps.InputSet    `json:"inputs"`
	LedgerDigest string           `json:"entry_ledger_sha256"`
}

type envelope struct {
	Payload json.RawMessage `json:"payload"`
	Digest  string          `json:"sha256"`
}

// Store places private, immutable records in the repository's evidence cache.
type Store struct{ dir string }

func NewStore(repoRoot string) (*Store, error) {
	if !filepath.IsAbs(repoRoot) || filepath.Clean(repoRoot) != repoRoot {
		return nil, errors.New("repository root must be a clean absolute path")
	}
	return &Store{dir: filepath.Join(repoRoot, ".cache", "verify", "evidence")}, nil
}

// WritePass creates one immutable record. It refuses failed tests and collisions.
func (s *Store) WritePass(record Pass) error {
	if err := validatePass(record); err != nil {
		return err
	}
	return s.write("pass", record.RunID, record.Binding.Test.ID(), record)
}

// ReadPass is the single pass-record reader. It checks the complete expected binding.
func (s *Store) ReadPass(runID string, expected Binding) (Pass, error) {
	var record Pass
	if err := validateBinding(expected); err != nil {
		return Pass{}, err
	}
	if err := s.read("pass", runID, expected.Test.ID(), &record); err != nil {
		return Pass{}, err
	}
	if err := validatePass(record); err != nil {
		return Pass{}, err
	}
	if record.RunID != runID || record.Binding.Test.ID() != expected.Test.ID() ||
		record.Binding.ImageDigest != expected.ImageDigest ||
		record.Binding.ImageLevel != expected.ImageLevel || record.Binding.Binary != expected.Binary ||
		record.Binding.Environment != expected.Environment ||
		record.Binding.BuildConfiguration != expected.BuildConfiguration {
		return Pass{}, errors.New("pass record binding mismatch")
	}
	return record, nil
}

func validateBinding(b Binding) error {
	if !maps.CanonicalTestID(b.Test.ID()) || strings.Contains(b.Test.Name, "/") ||
		!strings.HasPrefix(b.ImageDigest, "sha256:") || !isDigest(b.ImageDigest[7:]) ||
		(b.ImageLevel != slot.Quick && b.ImageLevel != slot.Full) || !isDigest(b.Binary) ||
		!isDigest(b.Environment) || !isDigest(b.BuildConfiguration) {
		return errors.New("invalid execution binding")
	}
	return nil
}

func validatePass(p Pass) error {
	if p.Schema != "tetra.verify.pass.v2" || p.RunID == "" || !p.Passed ||
		validateBinding(p.Binding) != nil || !isDigest(p.OutputDigest) ||
		!isDigest(p.LedgerDigest) || math.IsNaN(p.Seconds) || math.IsInf(p.Seconds, 0) ||
		p.Seconds < 0 || p.Observation.TestID != p.Binding.Test.ID() ||
		!bytes.HasPrefix(p.Observation.TestLog, []byte("# test log\n")) ||
		!bytes.HasSuffix(p.Observation.TestLog, []byte("\n")) {
		return errors.New("invalid or incomplete pass record")
	}
	if p.Inputs.Complete && (!isDigest(p.Inputs.Digest) || !p.Observation.TestLogComplete ||
		!p.Observation.ModulesComplete || !p.Observation.ProcessesComplete ||
		!p.Observation.EnvironmentComplete || !p.Observation.OtherReadsComplete ||
		!p.Observation.ImmutableInputs) {
		return errors.New("complete input fingerprint lacks its observation")
	}
	if p.Inputs.Complete && (p.Inputs.CompleteExceptDetached ||
		p.Observation.CompleteExceptDetached || len(p.Observation.DetachedChildren) != 0) {
		return errors.New("complete input fingerprint has detached children")
	}
	if p.Inputs.CompleteExceptDetached != p.Observation.CompleteExceptDetached {
		return errors.New("partial input fingerprint does not match its observation")
	}
	if p.Inputs.CompleteExceptDetached {
		if !isDigest(p.Inputs.Digest) || !p.Observation.CompleteExceptDetached ||
			len(p.Observation.DetachedChildren) == 0 || !p.Observation.TestLogComplete ||
			!p.Observation.EnvironmentComplete || p.Observation.ModulesComplete ||
			p.Observation.ProcessesComplete || p.Observation.OtherReadsComplete ||
			p.Observation.ImmutableInputs || len(p.Observation.InputReasons) != 0 {
			return errors.New("partial input fingerprint lacks its observation")
		}
		for _, child := range p.Observation.DetachedChildren {
			if !filepath.IsAbs(child.Path) || !isDigest(child.Digest) {
				return errors.New("invalid detached child identity")
			}
		}
	}
	return nil
}

// Digest hashes bytes without retaining their contents, including secret environment values.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func isDigest(value string) bool {
	if len(value) != sha256.Size*2 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (s *Store) filename(kind, runID, testID string) string {
	return filepath.Join(s.dir, kind, Digest([]byte(runID+"\x00"+testID))+".json")
}

// outputPath permits only paths under this checkout's .cache. Every existing
// parent must be a real directory so a cache symlink cannot redirect writes.
func (s *Store) outputPath(path string) error {
	cache := filepath.Dir(filepath.Dir(s.dir))
	rel, err := filepath.Rel(cache, path)
	if err != nil || !filepath.IsAbs(path) || filepath.Clean(path) != path || rel == "." ||
		rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("evidence output must be inside the repository cache")
	}
	return realDirectories(filepath.Dir(cache), filepath.Dir(path), false)
}

func realDirectories(root, target string, create bool) error {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("directory escapes the repository root")
	}
	current := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) && create {
			if err = os.Mkdir(current, 0o700); err != nil && !os.IsExist(err) {
				return err
			}
			info, err = os.Lstat(current)
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe evidence directory: %s", current)
		}
	}
	return nil
}

func (s *Store) write(kind, runID, testID string, value any) error {
	if runID == "" {
		return errors.New("empty run ID")
	}
	payload, err := json.Marshal(value)
	if err != nil || len(payload) > maxRecordBytes {
		return errors.New("record cannot be encoded or is too large")
	}
	data, err := json.Marshal(envelope{Payload: payload, Digest: Digest(payload)})
	if err != nil {
		return err
	}
	path := s.filename(kind, runID, testID)
	if err = realDirectories(filepath.Dir(filepath.Dir(filepath.Dir(s.dir))),
		filepath.Dir(path), true); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// A hard link publishes the complete file without replacing a prior run.
	if err = os.Link(f.Name(), path); err != nil {
		return fmt.Errorf("publish evidence: %w", err)
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *Store) read(kind, runID, testID string, value any) error {
	return s.readPath(s.filename(kind, runID, testID), value)
}

func (s *Store) readPath(path string, value any) error {
	if err := s.outputPath(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("evidence record is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRecordBytes+1025))
	if err != nil || len(data) > maxRecordBytes+1024 {
		return errors.New("unreadable or oversized evidence")
	}
	var env envelope
	if err = decodeOne(data, &env); err != nil || !isDigest(env.Digest) ||
		Digest(env.Payload) != env.Digest {
		return errors.New("truncated or corrupt evidence")
	}
	return decodeOne(env.Payload, value)
}

func decodeOne(data []byte, value any) error {
	return strictjson.Decode(data, value, strictjson.UnlimitedLimits())
}
