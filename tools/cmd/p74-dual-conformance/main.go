package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	sysOpenat2         = 437
	sysMemfdCreate     = 319
	resolveNoMagicLink = 0x02
	resolveNoSymlink   = 0x04
	resolveBeneath     = 0x08
	memfdCloexec       = 0x0001
	memfdAllowSealing  = 0x0002
	fcntlAddSeals      = 1033
	fcntlGetSeals      = 1034
	sealSeal           = 0x0001
	sealShrink         = 0x0002
	sealGrow           = 0x0004
	sealWrite          = 0x0008
	maxFileBytes       = 33_554_432
	maxCaptureBytes    = 268_435_456
	maxOutcomeBytes    = 8_388_608
	maxCommandOutput   = 1_048_576
	interpreterTimeout = 600 * time.Second
)

var authorityPaths = []string{
	"docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json",
	"docs/contracts/actors/remote-semantic-execution-fixtures.v1.schema.json",
	"docs/contracts/actors/remote-semantic-execution-fixtures.v1.json",
	"docs/contracts/actors/remote-semantic-outcome.v1.schema.json",
	"docs/contracts/actors/remote-semantic-ir-opcodes.v1.json",
	"docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json",
	"docs/contracts/actors/remote-semantic-ir-goldens.v1.json",
	"docs/contracts/actors/remote-semantic-ir-schema-engine.v1.json",
	"go.mod",
	"go.sum",
}

type openHow struct {
	Flags   uint64
	Mode    uint64
	Resolve uint64
}

type fileIdentity struct {
	Device    uint64
	Inode     uint64
	Mode      uint32
	UID       uint32
	Links     uint64
	Size      int64
	MtimeSec  int64
	MtimeNsec int64
	CtimeSec  int64
	CtimeNsec int64
}

type capturedFile struct {
	identity fileIdentity
	digest   [32]byte
	original *os.File
	sealed   *os.File
}

type snapshot struct {
	root  *os.File
	files map[string]*capturedFile
	order []string
}

type fdEntry struct {
	Path   string `json:"path"`
	FD     int    `json:"fd"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type fdSet struct {
	Schema        string    `json:"schema"`
	SchemaVersion uint16    `json:"schema_version"`
	Entries       []fdEntry `json:"entries"`
}

type interpreterSummary struct {
	Schema              string            `json:"schema"`
	SchemaVersion       uint16            `json:"schema_version"`
	TargetID            string            `json:"target_id"`
	Interpreter         string            `json:"interpreter"`
	ProcessID           int               `json:"process_id"`
	SourceDigests       map[string]string `json:"source_digests"`
	OutcomeCount        int               `json:"outcome_count"`
	PositiveCount       int               `json:"positive_count"`
	SingleFaultCount    int               `json:"single_fault_count"`
	OutcomeStreamBytes  uint64            `json:"outcome_stream_bytes"`
	OutcomeStreamSHA256 string            `json:"outcome_stream_sha256"`
	Network             string            `json:"network"`
	Status              string            `json:"status"`
}

type conformanceSummary struct {
	Schema              string            `json:"schema"`
	SchemaVersion       uint16            `json:"schema_version"`
	TargetID            string            `json:"target_id"`
	GoProcessID         int               `json:"go_process_id"`
	PythonProcessID     int               `json:"python_process_id"`
	SourceDigests       map[string]string `json:"source_digests"`
	OutcomeCount        int               `json:"outcome_count"`
	PositiveCount       int               `json:"positive_count"`
	SingleFaultCount    int               `json:"single_fault_count"`
	OutcomeStreamBytes  uint64            `json:"outcome_stream_bytes"`
	OutcomeStreamSHA256 string            `json:"outcome_stream_sha256"`
	Comparison          string            `json:"comparison"`
	GenerationReplay    string            `json:"generation_replay"`
	HarnessExceptions   int               `json:"accepted_harness_exceptions"`
	Status              string            `json:"status"`
}

type boundedOutput struct {
	buffer bytes.Buffer
	limit  int
}

func (w *boundedOutput) Write(raw []byte) (int, error) {
	remaining := w.limit - w.buffer.Len()
	if remaining <= 0 {
		return 0, errors.New("P74_RESOURCE_LIMIT: command output")
	}
	if len(raw) > remaining {
		_, _ = w.buffer.Write(raw[:remaining])
		return remaining, errors.New("P74_RESOURCE_LIMIT: command output")
	}
	return w.buffer.Write(raw)
}

func (w *boundedOutput) String() string { return w.buffer.String() }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	flags := flag.NewFlagSet("p74-dual-conformance", flag.ContinueOnError)
	rootPath := flags.String("root", "", "captured repository root")
	outPath := flags.String("out", "", "private result directory")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *rootPath == "" || *outPath == "" {
		return errors.New("P74_FRAMING: root and out are required")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("P74_CAPTURE: linux-x64 is required")
	}
	snap, err := capture(*rootPath)
	if err != nil {
		return err
	}
	defer snap.close()
	if err := os.Mkdir(*outPath, 0o755); err != nil {
		return fmt.Errorf("P74_FRAMING: create result root: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(*outPath)
		}
	}()
	controlPath := filepath.Join(*outPath, "sealed-fd-set.json")
	if err := snap.writeControl(controlPath); err != nil {
		return err
	}
	goOut := filepath.Join(*outPath, "go")
	pythonOut := filepath.Join(*outPath, "python")
	if err := snap.execute(interpreterTimeout, []string{
		"go", "run", "-buildvcs=false", "./tools/cmd/p74-go-interpreter",
		"--sealed-fd-set", controlPath, "--out", goOut,
	}); err != nil {
		return fmt.Errorf("P74_INTERNAL_HARNESS: Go interpreter: %w", err)
	}
	if err := snap.execute(interpreterTimeout, []string{
		"python3", "scripts/release/v1_0/p74_reference_interpreter.py",
		"--sealed-fd-set", controlPath, "--out", pythonOut,
	}); err != nil {
		return fmt.Errorf("P74_INTERNAL_HARNESS: Python interpreter: %w", err)
	}
	goStream, goSummary, err := readResult(goOut)
	if err != nil {
		return err
	}
	pythonStream, pythonSummary, err := readResult(pythonOut)
	if err != nil {
		return err
	}
	if err := compareResults(goStream, pythonStream, goSummary, pythonSummary); err != nil {
		return err
	}
	expectedDigests := snap.digestMap()
	if !equalDigestMaps(goSummary.SourceDigests, expectedDigests) ||
		!equalDigestMaps(pythonSummary.SourceDigests, expectedDigests) {
		return errors.New("P74_CAPTURE: interpreter source-generation mismatch")
	}
	if err := snap.verify(); err != nil {
		return err
	}
	digest := sha256.Sum256(goStream)
	summary := conformanceSummary{
		Schema: "tetra.actor.remote-dual-conformance.v1", SchemaVersion: 1,
		TargetID: "linux-x64", GoProcessID: goSummary.ProcessID,
		PythonProcessID: pythonSummary.ProcessID, SourceDigests: goSummary.SourceDigests,
		OutcomeCount: goSummary.OutcomeCount, PositiveCount: goSummary.PositiveCount,
		SingleFaultCount:   goSummary.SingleFaultCount,
		OutcomeStreamBytes: uint64(len(goStream)), OutcomeStreamSHA256: hex.EncodeToString(digest[:]),
		Comparison: "COMPLETE_OUTCOME_BYTE_EQUALITY", GenerationReplay: "PASS",
		HarnessExceptions: 0, Status: "PASS",
	}
	raw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	if err := writeExclusive(filepath.Join(*outPath, "summary.json"), append(raw, '\n')); err != nil {
		return err
	}
	if err := os.Remove(controlPath); err != nil {
		return fmt.Errorf("P74_FRAMING: remove private control: %w", err)
	}
	committed = true
	return nil
}

func capture(rootPath string) (*snapshot, error) {
	root, err := os.Open(rootPath)
	if err != nil {
		return nil, fmt.Errorf("P74_CAPTURE: open root: %w", err)
	}
	result := &snapshot{root: root, files: make(map[string]*capturedFile)}
	result.order = append([]string(nil), authorityPaths...)
	sort.Strings(result.order)
	var total uint64
	for _, relative := range result.order {
		entry, captureErr := captureOne(int(root.Fd()), relative)
		if captureErr != nil {
			result.close()
			return nil, captureErr
		}
		total += uint64(entry.identity.Size)
		if total > maxCaptureBytes {
			entry.original.Close()
			entry.sealed.Close()
			result.close()
			return nil, errors.New("P74_RESOURCE_LIMIT: captured authority bytes")
		}
		result.files[relative] = entry
	}
	return result, nil
}

func captureOne(rootFD int, relative string) (*capturedFile, error) {
	if relative == "" || strings.HasPrefix(relative, "/") || path.Clean(relative) != relative ||
		strings.HasPrefix(relative, "../") || strings.Contains(relative, "//") {
		return nil, fmt.Errorf("P74_CAPTURE: invalid path %q", relative)
	}
	fd, err := openat2(rootFD, relative)
	if err != nil {
		return nil, err
	}
	original := os.NewFile(uintptr(fd), relative)
	before, err := identity(original)
	if err != nil || before.Mode&syscall.S_IFMT != syscall.S_IFREG || before.Links != 1 ||
		before.UID != uint32(os.Getuid()) || before.Mode&0o022 != 0 ||
		before.Size < 0 || before.Size > maxFileBytes {
		original.Close()
		return nil, fmt.Errorf("P74_CAPTURE: unsafe authority identity: %s", relative)
	}
	raw, err := readAt(original, before.Size)
	if err != nil || !validText(raw) {
		original.Close()
		return nil, fmt.Errorf("P74_FRAMING: authority read: %s", relative)
	}
	after, err := identity(original)
	if err != nil || before != after {
		original.Close()
		return nil, fmt.Errorf("P74_CAPTURE: authority changed: %s", relative)
	}
	sealed, err := sealBytes(relative, raw)
	if err != nil {
		original.Close()
		return nil, err
	}
	return &capturedFile{
		identity: before, digest: sha256.Sum256(raw),
		original: original, sealed: sealed,
	}, nil
}

func openat2(rootFD int, relative string) (int, error) {
	name := append([]byte(relative), 0)
	flags := syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	how := openHow{Flags: uint64(flags),
		Resolve: resolveBeneath | resolveNoSymlink | resolveNoMagicLink}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(rootFD), uintptr(unsafe.Pointer(&name[0])),
		uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return -1, fmt.Errorf("P74_CAPTURE: openat2 %s: %w", relative, errno)
	}
	return int(fd), nil
}

func identity(file *os.File) (fileIdentity, error) {
	var value syscall.Stat_t
	if err := syscall.Fstat(int(file.Fd()), &value); err != nil {
		return fileIdentity{}, err
	}
	return fileIdentity{Device: uint64(value.Dev), Inode: value.Ino, Mode: value.Mode,
		UID: value.Uid, Links: uint64(value.Nlink), Size: value.Size,
		MtimeSec: value.Mtim.Sec, MtimeNsec: value.Mtim.Nsec,
		CtimeSec: value.Ctim.Sec, CtimeNsec: value.Ctim.Nsec}, nil
}

func readAt(file *os.File, size int64) ([]byte, error) {
	if size < 0 || size > maxFileBytes {
		return nil, errors.New("P74_RESOURCE_LIMIT: read extent")
	}
	raw := make([]byte, int(size))
	read, err := file.ReadAt(raw, 0)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if read != len(raw) {
		return nil, errors.New("short descriptor read")
	}
	return raw, nil
}

func validText(raw []byte) bool {
	validFraming := len(raw) > 0 && raw[len(raw)-1] == '\n' &&
		!bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) &&
		!bytes.ContainsRune(raw, 0) && !bytes.ContainsRune(raw, '\r')
	return validFraming && strings.ToValidUTF8(string(raw), "�") == string(raw)
}

func sealBytes(name string, raw []byte) (*os.File, error) {
	label := append([]byte("tetra-p74-dual-"+path.Base(name)), 0)
	fd, _, errno := syscall.Syscall(sysMemfdCreate, uintptr(unsafe.Pointer(&label[0])),
		memfdCloexec|memfdAllowSealing, 0)
	if errno != 0 {
		return nil, errno
	}
	writer := os.NewFile(fd, name+":writer")
	if written, err := writer.Write(raw); err != nil || written != len(raw) {
		writer.Close()
		return nil, errors.New("P74_CAPTURE: sealed snapshot write")
	}
	seals := sealSeal | sealShrink | sealGrow | sealWrite
	_, _, errno = syscall.Syscall(
		syscall.SYS_FCNTL, fd, fcntlAddSeals, uintptr(seals),
	)
	if errno != 0 {
		writer.Close()
		return nil, errno
	}
	actual, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, fcntlGetSeals, 0)
	if errno != 0 || int(actual) != seals {
		writer.Close()
		return nil, errors.New("P74_CAPTURE: memfd seals mismatch")
	}
	readerPath := fmt.Sprintf("/proc/self/fd/%d", fd)
	readerFD, err := syscall.Open(readerPath, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		writer.Close()
		return nil, err
	}
	reader := os.NewFile(uintptr(readerFD), name+":reader")
	if err := writer.Close(); err != nil {
		reader.Close()
		return nil, err
	}
	readback, err := readAt(reader, int64(len(raw)))
	if err != nil || !bytes.Equal(readback, raw) {
		reader.Close()
		return nil, errors.New("P74_CAPTURE: sealed readback mismatch")
	}
	return reader, nil
}

func (s *snapshot) writeControl(controlPath string) error {
	set := fdSet{Schema: "tetra.actor.remote-authority-fd-set.v1", SchemaVersion: 1}
	for index, relative := range s.order {
		entry := s.files[relative]
		set.Entries = append(set.Entries, fdEntry{Path: relative, FD: index + 3,
			Bytes: uint64(entry.identity.Size), SHA256: hex.EncodeToString(entry.digest[:])})
	}
	raw, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		return err
	}
	return writeExclusive(controlPath, append(raw, '\n'))
}

func (s *snapshot) execute(timeout time.Duration, argv []string) error {
	command := exec.Command(argv[0], argv[1:]...)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	for _, relative := range s.order {
		command.ExtraFiles = append(command.ExtraFiles, s.files[relative].sealed)
	}
	stdout := boundedOutput{limit: maxCommandOutput}
	stderr := boundedOutput{limit: maxCommandOutput}
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var err error
	select {
	case err = <-done:
	case <-timer.C:
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		<-done
		return errors.New("interpreter deadline")
	}
	if err != nil {
		return fmt.Errorf("%w; stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	return nil
}

func (s *snapshot) digestMap() map[string]string {
	result := make(map[string]string, len(s.order))
	for _, relative := range s.order {
		result[relative] = hex.EncodeToString(s.files[relative].digest[:])
	}
	return result
}

func (s *snapshot) verify() error {
	for _, relative := range s.order {
		entry := s.files[relative]
		current, err := identity(entry.original)
		raw, readErr := readAt(entry.original, entry.identity.Size)
		if err != nil || readErr != nil || current != entry.identity ||
			sha256.Sum256(raw) != entry.digest {
			return fmt.Errorf("P74_CAPTURE: retained generation changed: %s", relative)
		}
		fd, err := openat2(int(s.root.Fd()), relative)
		if err != nil {
			return err
		}
		reopened := os.NewFile(uintptr(fd), relative+":replay")
		replayIdentity, statErr := identity(reopened)
		replayRaw, replayErr := readAt(reopened, entry.identity.Size)
		closeErr := reopened.Close()
		if statErr != nil || replayErr != nil || closeErr != nil || replayIdentity != entry.identity ||
			sha256.Sum256(replayRaw) != entry.digest {
			return fmt.Errorf("P74_CAPTURE: descriptor replay changed: %s", relative)
		}
	}
	return nil
}

func (s *snapshot) close() {
	for _, relative := range s.order {
		if entry := s.files[relative]; entry != nil {
			_ = entry.original.Close()
			_ = entry.sealed.Close()
		}
	}
	if s.root != nil {
		_ = s.root.Close()
	}
}

func readResult(directory string) ([]byte, interpreterSummary, error) {
	stream, err := os.ReadFile(filepath.Join(directory, "outcomes.t4rsov1"))
	if err != nil {
		return nil, interpreterSummary{}, fmt.Errorf("P74_FRAMING: read outcome stream: %w", err)
	}
	summaryRaw, err := os.ReadFile(filepath.Join(directory, "summary.json"))
	if err != nil {
		return nil, interpreterSummary{}, fmt.Errorf("P74_FRAMING: read summary: %w", err)
	}
	var summary interpreterSummary
	decoder := json.NewDecoder(bytes.NewReader(summaryRaw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&summary); err != nil {
		return nil, interpreterSummary{}, fmt.Errorf("P74_FRAMING: summary: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, interpreterSummary{}, errors.New("P74_FRAMING: trailing summary token")
	}
	return stream, summary, nil
}

func compareResults(
	goStream, pythonStream []byte,
	goSummary, pythonSummary interpreterSummary,
) error {
	if !bytes.Equal(goStream, pythonStream) {
		return errors.New("P74_RECEIVER_JOIN: outcome streams differ")
	}
	count, err := validateStream(goStream)
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(goStream))
	if goSummary.Schema != "tetra.actor.remote-go-authority.v1" ||
		pythonSummary.Schema != "tetra.actor.remote-python-authority.v1" ||
		goSummary.SchemaVersion != 1 || pythonSummary.SchemaVersion != 1 ||
		goSummary.TargetID != "linux-x64" || pythonSummary.TargetID != "linux-x64" ||
		goSummary.ProcessID <= 0 || pythonSummary.ProcessID <= 0 ||
		goSummary.ProcessID == pythonSummary.ProcessID || goSummary.SourceDigests == nil ||
		!equalDigestMaps(goSummary.SourceDigests, pythonSummary.SourceDigests) ||
		count != goSummary.OutcomeCount || count != pythonSummary.OutcomeCount ||
		count != 357 || goSummary.PositiveCount != 213 || pythonSummary.PositiveCount != 213 ||
		goSummary.SingleFaultCount != 144 || pythonSummary.SingleFaultCount != 144 ||
		goSummary.OutcomeStreamBytes != uint64(len(goStream)) ||
		pythonSummary.OutcomeStreamBytes != uint64(len(goStream)) ||
		goSummary.OutcomeStreamSHA256 != digest || pythonSummary.OutcomeStreamSHA256 != digest ||
		goSummary.Network != "FORBIDDEN" || pythonSummary.Network != "FORBIDDEN" ||
		goSummary.Status != "PASS" || pythonSummary.Status != "PASS" {
		return errors.New("P74_RECEIVER_JOIN: interpreter summary mismatch")
	}
	return nil
}

func validateStream(raw []byte) (int, error) {
	count := 0
	for len(raw) != 0 {
		if len(raw) < 192 || !bytes.Equal(raw[:8], []byte("T4RSOV1\x00")) ||
			binary.BigEndian.Uint16(raw[8:10]) != 1 || binary.BigEndian.Uint16(raw[10:12]) != 192 ||
			!allZero(raw[22:24]) || !allZero(raw[28:32]) || !allZero(raw[176:192]) {
			return 0, errors.New("P74_FRAMING: outcome header")
		}
		bodyBytes := binary.BigEndian.Uint64(raw[136:144])
		if bodyBytes > maxOutcomeBytes-192 || bodyBytes > uint64(len(raw)-192) {
			return 0, errors.New("P74_FRAMING: outcome extent")
		}
		total := 192 + int(bodyBytes)
		body := raw[192:total]
		status := raw[12]
		failure := binary.BigEndian.Uint16(raw[14:16])
		if status == 1 {
			digest := sha256.Sum256(body)
			if failure != 0 || !bytes.Equal(raw[144:176], digest[:]) {
				return 0, errors.New("P74_FRAMING: accepted outcome")
			}
		} else if status != 2 || failure == 0 || failure >= 14 || !allZero(raw[32:64]) ||
			!allZero(raw[128:192]) {
			return 0, errors.New("P74_FRAMING: rejected outcome")
		}
		count++
		raw = raw[total:]
	}
	return count, nil
}

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func equalDigestMaps(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func writeExclusive(name string, raw []byte) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_CLOEXEC, 0o644)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(name)
		}
	}()
	written, err := file.Write(raw)
	if err != nil || written != len(raw) {
		return errors.New("short private result write")
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}
