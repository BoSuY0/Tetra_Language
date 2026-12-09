package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"tetra_language/internal/strictjson"
)

const (
	directNamedGoSchema       = "tetra.verify.local-direct-named-go-original.v1"
	directNamedGoDirectory    = "direct-named-go"
	directNamedGoReceiptName  = "receipt.json"
	directNamedGoStdoutName   = "stdout"
	directNamedGoStderrName   = "stderr"
	directNamedGoStreamLimit  = 1 << 20
	directNamedGoSpanLimit    = 16 << 10
	directNamedGoReceiptLimit = 64 << 10
)

var directNamedGoTestName = regexp.MustCompile(`^Test[A-Z0-9_][A-Za-z0-9_]*$`)

type directNamedGoPin struct {
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

func (pin directNamedGoPin) valid(limit int64) bool {
	return pin.Bytes >= 0 && pin.Bytes <= limit && protectedSHA256(pin.SHA256)
}

func directNamedGoBytes(raw []byte) directNamedGoPin {
	return directNamedGoPin{SHA256: providerWitnessDigest(raw), Bytes: int64(len(raw))}
}

type directNamedGoSettings struct {
	GOOS        string `json:"GOOS"`
	GOARCH      string `json:"GOARCH"`
	GOAMD64     string `json:"GOAMD64"`
	Experiment  string `json:"GOEXPERIMENT"`
	CGOEnabled  string `json:"CGO_ENABLED"`
	GOToolchain string `json:"GOTOOLCHAIN"`
	GOENV       string `json:"GOENV"`
	GOFLAGS     string `json:"GOFLAGS"`
	GOPROXY     string `json:"GOPROXY"`
	GOSUMDB     string `json:"GOSUMDB"`
	GOTelemetry string `json:"GOTELEMETRY"`
	GOWORK      string `json:"GOWORK"`
}

type directNamedGoScope struct {
	Attempt       string                `json:"attempt"`
	Candidate     string                `json:"candidate"`
	Tree          string                `json:"tree"`
	Package       string                `json:"package_selector"`
	ImportPath    string                `json:"import_path"`
	Test          string                `json:"test"`
	SelectedTool  directNamedGoPin      `json:"stated_selected_go_tool"`
	Argv          [8]string             `json:"argv"`
	Cwd           string                `json:"cwd"`
	GoEnvironment directNamedGoSettings `json:"supplied_go_environment"`
}

func (s directNamedGoScope) valid() bool {
	pathLabel := func(value string) bool {
		return len(value) <= 4096 && utf8.ValidString(value) && filepath.IsAbs(value) &&
			filepath.Clean(value) == value &&
			!strings.ContainsFunc(value, unicode.IsControl)
	}
	pkg, relative := strings.CutPrefix(s.Package, "./")
	env := s.GoEnvironment
	return shadowAttemptID.MatchString(s.Attempt) && gitObjectID.MatchString(s.Candidate) &&
		gitObjectID.MatchString(s.Tree) && len(s.Candidate) == len(s.Tree) &&
		(s.Package == "." || (relative && goEventPackage(pkg) && !strings.ContainsRune(pkg, '@') &&
			!strings.Contains(pkg, "...") && !strings.HasSuffix(pkg, ".go"))) && goEventPackage(
		s.ImportPath) &&
		len(s.Test) <= 128 && directNamedGoTestName.MatchString(s.Test) && s.Test != "TestMain" &&
		s.SelectedTool.Bytes > 0 && s.SelectedTool.valid(64<<20) &&
		pathLabel(s.Argv[0]) && s.Argv == [8]string{s.Argv[0], "test", "-json", "-count=1", "-p=1",
		"-run", "^" + s.Test + "$", s.Package} && pathLabel(s.Cwd) &&
		env.GOOS == "linux" && env.GOARCH == "amd64" && env.CGOEnabled == "0" &&
		env.GOAMD64 == "v1" && (env.Experiment == "" || env.Experiment == "nodwarf5") &&
		(env.GOToolchain == "local" || env.GOToolchain == "go1.26.5") &&
		env.GOENV == "off" && (env.GOFLAGS == "" || env.GOFLAGS == "-mod=readonly") &&
		env.GOPROXY == "off" && env.GOSUMDB == "off" && env.GOTelemetry == "off" &&
		(env.GOWORK == "off" || (pathLabel(env.GOWORK) && env.GOWORK == filepath.Join(s.Cwd, "go.work")))
}

type directNamedGoWait struct {
	Normal   bool `json:"normal_exit"`
	ExitCode int  `json:"exit_code"`
}

func (w directNamedGoWait) valid() bool {
	return w.Normal && w.ExitCode >= 0 && w.ExitCode <= 255
}

type directNamedGoCapture struct {
	Stdout, Stderr                 []byte
	StdoutComplete, StderrComplete bool
	Wait                           directNamedGoWait
}

type directNamedGoTerminal struct {
	Action  string           `json:"action"`
	Package string           `json:"package"`
	Test    string           `json:"test"`
	Offset  int64            `json:"stdout_offset"`
	Pin     directNamedGoPin `json:"line_pin"`
	Raw     []byte           `json:"line_base64"`
}

type directNamedGoReceipt struct {
	Schema   string                 `json:"schema"`
	Scope    directNamedGoScope     `json:"recorded_scope"`
	Wait     directNamedGoWait      `json:"recorded_go_parent_wait"`
	Stdout   directNamedGoPin       `json:"stdout"`
	Stderr   directNamedGoPin       `json:"stderr"`
	Terminal *directNamedGoTerminal `json:"named_stdout_terminal,omitempty"`
}

type directNamedGoReadback struct {
	Receipt        directNamedGoReceipt
	Stdout, Stderr []byte
}

func directNamedGoStreamComplete(stdout []byte) bool {
	return len(stdout) == 0 || stdout[len(stdout)-1] == '\n'
}

func directNamedGoEvent(stdout []byte, scope directNamedGoScope) *directNamedGoTerminal {
	return directNamedGoEventFor(stdout, scope.ImportPath, scope.Test)
}

func directNamedGoEventFor(stdout []byte, importPath, test string) *directNamedGoTerminal {
	facts, _, complete := scanCanonicalGoStream(bytes.NewReader(stdout))
	pkg := facts[importPath]
	if !complete || len(facts) != 1 || pkg == nil || pkg.cached || len(pkg.tests) != 1 {
		return nil
	}
	named := pkg.tests[test]
	if named == nil || !named.complete() || named.length < 1 || named.length > directNamedGoSpanLimit {
		return nil
	}
	line := stdout[named.offset : named.offset+int64(named.length)]
	return &directNamedGoTerminal{
		Action: named.action, Package: importPath, Test: test, Offset: named.offset,
		Pin: directNamedGoBytes(line), Raw: bytes.Clone(line),
	}
}

func writeDirectNamedGoOriginal(parent *os.Root, scope directNamedGoScope,
	capture directNamedGoCapture) (
	directNamedGoPin, error,
) {
	var unavailable directNamedGoPin
	if !privateRetainedDirectory(parent) || !scope.valid() || !capture.Wait.valid() ||
		!capture.StdoutComplete || !capture.StderrComplete || len(capture.Stdout) >
		directNamedGoStreamLimit ||
		len(capture.Stderr) > directNamedGoStreamLimit || !directNamedGoStreamComplete(capture.Stdout) {
		return unavailable, errors.New("direct named Go scope, wait or original bytes are unavailable")
	}
	receipt := directNamedGoReceipt{
		Schema: directNamedGoSchema, Scope: scope, Wait: capture.Wait,
		Stdout: directNamedGoBytes(capture.Stdout), Stderr: directNamedGoBytes(capture.Stderr),
		Terminal: directNamedGoEvent(capture.Stdout, scope),
	}
	raw, err := json.Marshal(receipt)
	if err != nil || len(raw) >= directNamedGoReceiptLimit {
		return unavailable, errors.New("direct named Go receipt exceeds the supported encoding")
	}
	raw = append(raw, '\n')
	parentDir, err := parent.Open(".")
	if err != nil {
		return unavailable, err
	}
	defer parentDir.Close()
	if err := parent.Mkdir(directNamedGoDirectory, 0o700); err != nil {
		return unavailable, errors.New("direct named Go requires a new private original directory")
	}
	root, err := openNestedDir(parent, directNamedGoDirectory)
	if err != nil {
		return unavailable, err
	}
	defer root.Close()
	if !privateRetainedDirectory(root) {
		return unavailable, errors.New("direct named Go original directory is not private")
	}
	dir, err := root.Open(".")
	if err != nil {
		return unavailable, err
	}
	defer dir.Close()
	const pending = ".receipt-pending"
	for _, file := range []struct {
		name string
		data []byte
	}{{directNamedGoStdoutName, capture.Stdout}, {directNamedGoStderrName, capture.Stderr}, {
		pending, raw}} {
		f, err := root.OpenFile(file.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
		if err != nil {
			return unavailable, err
		}
		n, writeErr := f.Write(file.data)
		if n != len(file.data) && writeErr == nil {
			writeErr = io.ErrShortWrite
		}
		if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
			return unavailable, err
		}
	}
	if err := dir.Sync(); err != nil {
		return unavailable, err
	}
	if err := root.Link(pending, directNamedGoReceiptName); err != nil {
		return unavailable, err
	}
	if err := root.Remove(pending); err != nil {
		return unavailable, err
	}
	if err := errors.Join(dir.Sync(), parentDir.Sync()); err != nil {
		return unavailable, err
	}
	return directNamedGoBytes(raw), nil
}

func readDirectNamedGoOriginal(parent *os.Root, expected directNamedGoScope, pin directNamedGoPin) (
	directNamedGoReadback, error,
) {
	var unavailable directNamedGoReadback
	if !privateRetainedDirectory(parent) || !expected.valid() || pin.Bytes == 0 ||
		!pin.valid(directNamedGoReceiptLimit) {
		return unavailable, errors.New(
			"direct named Go requires private storage and separate scope and receipt pins")
	}
	root, err := openNestedDir(parent, directNamedGoDirectory)
	if err != nil {
		return unavailable, err
	}
	defer root.Close()
	if !privateRetainedDirectory(root) {
		return unavailable, errors.New("direct named Go original directory is not private")
	}
	return readDirectNamedGoPinned(expected, pin, func(name string, limit int64) ([]byte, error) {
		return readBoundedRetainedOriginal(root, name, limit)
	})
}

func readDirectNamedGoPinned(expected directNamedGoScope, pin directNamedGoPin,
	readLeaf func(string, int64) ([]byte, error),
) (directNamedGoReadback, error) {
	var unavailable directNamedGoReadback
	read := func(name string, expected directNamedGoPin) ([]byte, error) {
		raw, err := readLeaf(name, expected.Bytes)
		if err != nil || directNamedGoBytes(raw) != expected {
			return nil, errors.New("direct named Go original does not match its pin")
		}
		return raw, nil
	}
	raw, err := read(directNamedGoReceiptName, pin)
	var receipt directNamedGoReceipt
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = directNamedGoReceiptLimit
	if err != nil || strictjson.Decode(raw, &receipt, limits) != nil {
		return unavailable, errors.New("direct named Go receipt is unavailable")
	}
	canonical, err := json.Marshal(receipt)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) || receipt.Schema !=
		directNamedGoSchema ||
		receipt.Scope != expected || !receipt.Wait.valid() || !receipt.Stdout.valid(
		directNamedGoStreamLimit) ||
		!receipt.Stderr.valid(directNamedGoStreamLimit) {
		return unavailable, errors.New("direct named Go receipt does not match the exact wire or scope")
	}
	stdout, outErr := read(directNamedGoStdoutName, receipt.Stdout)
	stderr, errErr := read(directNamedGoStderrName, receipt.Stderr)
	if outErr != nil || errErr != nil || !directNamedGoStreamComplete(stdout) {
		return unavailable, errors.New("direct named Go split originals are unavailable")
	}
	named, recorded := directNamedGoEvent(stdout, expected), receipt.Terminal
	if (named == nil) != (recorded == nil) || (named != nil &&
		(named.Action != recorded.Action || named.Package != recorded.Package || named.Test !=
			recorded.Test ||
			named.Offset != recorded.Offset || named.Pin != recorded.Pin || !bytes.Equal(named.Raw,
			recorded.Raw))) {
		return unavailable, errors.New("direct named Go terminal differs from its exact stdout span")
	}
	return directNamedGoReadback{Receipt: receipt, Stdout: stdout, Stderr: stderr}, nil
}
