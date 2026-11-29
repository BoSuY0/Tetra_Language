package compiler_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
)

const (
	unicodeFactsDirEnv       = "TETRA_UNICODE_FACTS_DIR"
	unicodeFactsAttemptEnv   = "TETRA_UNICODE_FACTS_ATTEMPT"
	unicodeFactsFixtureLimit = 1 << 20
	unicodeFactsBinaryLimit  = 64 << 20
)

var unicodeFactsAttemptID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
var unicodeFactsProtocolStatus = regexp.MustCompile(`^[PF][0-9a-f]{12}$`)

type unicodeFactsDigest struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func unicodeDigest(bytes []byte) unicodeFactsDigest {
	sum := sha256.Sum256(bytes)
	return unicodeFactsDigest{Size: int64(len(bytes)), SHA256: hex.EncodeToString(sum[:])}
}

type unicodeCheckerFacts struct {
	directory   *os.Root
	attempt     string
	subject     string
	scope       string
	fixturePath string
	fixture     unicodeFactsDigest
}

func startUnicodeCheckerFacts(t *testing.T, subject, fixturePath string) *unicodeCheckerFacts {
	t.Helper()
	dir, attempt := os.Getenv(unicodeFactsDirEnv), os.Getenv(unicodeFactsAttemptEnv)
	if dir == "" && attempt == "" {
		return nil
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" ||
		os.Getenv("TETRA_SURFACE2_EXHAUSTIVE_UNICODE") != "1" ||
		os.Getenv("TETRA_BIDI_CASE_START") != "" || os.Getenv("TETRA_BIDI_CASE_END") != "" {
		t.Fatal("Unicode checker evidence requires the Linux x64 whole-file mode")
	}
	facts, err := openUnicodeCheckerFacts(dir, attempt, subject, "whole-file", fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := facts.directory.Close(); err != nil {
			t.Error(err)
		}
	})
	return facts
}

func openUnicodeCheckerFacts(dir, attempt, subject, scope, fixturePath string,
) (*unicodeCheckerFacts, error) {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir ||
		!unicodeFactsAttemptID.MatchString(attempt) {
		return nil, fmt.Errorf("Unicode checker evidence requires a private absolute directory " +
			"and an attempt ID")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("Unicode checker evidence directory is not private")
	}
	name := attempt + "." + subject
	if err := root.Mkdir(name, 0o700); err != nil {
		return nil, err
	}
	directory, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return &unicodeCheckerFacts{directory: directory, attempt: attempt, subject: subject,
		scope: scope, fixturePath: fixturePath}, nil
}

type unicodeCheckerCall struct {
	facts   *unicodeCheckerFacts
	control string
}

func (facts *unicodeCheckerFacts) call(control string) unicodeCheckerCall {
	return unicodeCheckerCall{facts: facts, control: control}
}

type unicodeCheckerIdentity struct {
	file   *os.File
	info   os.FileInfo
	digest unicodeFactsDigest
}

func (call unicodeCheckerCall) prepare(path string, frame []byte) (*unicodeCheckerIdentity, error) {
	if call.facts.fixture.Size <= 0 || call.facts.fixture.SHA256 == "" {
		return nil, fmt.Errorf("Unicode checker evidence has no fixture identity")
	}
	if len(frame) > unicodeConformanceHeader+unicodeConformanceBatchBytes+1 {
		return nil, fmt.Errorf("Unicode checker evidence frame exceeds its limit")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > unicodeFactsBinaryLimit {
		return nil, fmt.Errorf("invalid Unicode checker executable")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, unicodeFactsBinaryLimit+1))
	identity := &unicodeCheckerIdentity{file: file, info: info,
		digest: unicodeFactsDigest{Size: size, SHA256: hex.EncodeToString(digest.Sum(nil))}}
	if err == nil && size != info.Size() {
		err = fmt.Errorf("Unicode checker executable size changed")
	}
	if err == nil {
		err = identity.check(path)
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return identity, nil
}

func (identity *unicodeCheckerIdentity) check(path string) error {
	openInfo, err := identity.file.Stat()
	if err != nil {
		return err
	}
	pathInfo, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(identity.info, openInfo) || !os.SameFile(openInfo, pathInfo) ||
		openInfo.Size() != identity.info.Size() || openInfo.ModTime() != identity.info.ModTime() {
		return fmt.Errorf("Unicode checker executable changed")
	}
	return nil
}

type unicodeCheckerFactsRecord struct {
	Schema       string             `json:"schema"`
	Attempt      string             `json:"attempt"`
	Scope        string             `json:"scope"`
	Target       string             `json:"target"`
	Subject      string             `json:"subject"`
	CaseID       string             `json:"case_id"`
	Control      string             `json:"control,omitempty"`
	Mode         string             `json:"mode"`
	FixturePath  string             `json:"fixture_path"`
	Fixture      unicodeFactsDigest `json:"fixture"`
	Checker      unicodeFactsDigest `json:"checker"`
	Frame        unicodeFactsDigest `json:"frame"`
	FrameBytes   []byte             `json:"frame_bytes"`
	ProcessState string             `json:"process_state"`
	ExitCode     *int               `json:"exit_code,omitempty"`
	Interrupted  bool               `json:"interrupted"`
	Status       string             `json:"status,omitempty"`
	StdoutSize   int                `json:"stdout_size"`
	StderrSize   int                `json:"stderr_size"`
}

func (call unicodeCheckerCall) retain(test, path string, identity *unicodeCheckerIdentity,
	frame []byte, wantExit int, state *os.ProcessState, interrupted bool, stdout []byte,
	stderrSize int,
) error {
	if state == nil {
		return fmt.Errorf("Unicode checker has no observed process terminal")
	}
	if err := identity.check(path); err != nil {
		return err
	}
	var mode string
	switch wantExit {
	case 42:
		mode = "run"
	case 1:
		mode = "rejection"
	default:
		return fmt.Errorf("unsupported Unicode checker assertion exit %d", wantExit)
	}
	facts := call.facts
	rec := unicodeCheckerFactsRecord{
		Schema: "tetra.test.unicode-checker-facts.v1", Attempt: facts.attempt,
		Scope: facts.scope, Target: "linux-x64", Subject: facts.subject,
		CaseID: "./compiler/tests/semantics/" + test, Control: call.control, Mode: mode,
		FixturePath: facts.fixturePath, Fixture: facts.fixture, Checker: identity.digest,
		Frame: unicodeDigest(frame), FrameBytes: append([]byte{}, frame...),
		ProcessState: "abnormal", Interrupted: interrupted,
		StdoutSize: len(stdout), StderrSize: stderrSize,
	}
	if state.Exited() {
		exit := state.ExitCode()
		rec.ProcessState, rec.ExitCode = "exited", &exit
	}
	if unicodeFactsProtocolStatus.Match(stdout) {
		rec.Status = string(stdout)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	name := unicodeDigest([]byte(rec.CaseID+"\x00"+rec.Control)).SHA256 + ".json"
	file, err := facts.directory.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return err
	}
	_, err = file.Write(append(raw, '\n'))
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, facts.directory.Remove(name))
	}
	return nil
}
