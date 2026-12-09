//go:build linux

package command

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify/testallplan"
)

const nativeTargetsFile = "targets.json"
const nativeTargetsID = "targets-metadata"
const nativeTargetsRecordFile = "nested-native-targets.json"
const nativeValidationFile = "nested-native-validation.json"
const nativeValidationSchema = "tetra.test-all.native-validation.v1"

var nativeValidatorPending = []string{
	"x86 island free executable smoke",
	"x86 actor-state self-host runtime smoke",
	"x32 island free executable smoke",
	"x32 actor-state self-host runtime smoke",
}

type nativeTargetsRecord struct {
	captureIdentity
	Artifact nestedArtifact `json:"artifact"`
}

type nativeValidationContext struct {
	captureIdentity
	Schema         string `json:"schema"`
	FamilyID       string `json:"family_id"`
	FamilyRevision string `json:"family_revision_sha256"`
	Protocol       string `json:"protocol"`
	Mode           string `json:"validator_mode"`
	ContractSHA    string `json:"contract_sha256"`
	ApprovedCommit string `json:"approved_commit"`
	ApprovedTree   string `json:"approved_tree"`
}

type nativeValidationPayload struct {
	ID           string `json:"id"`
	SnapshotPath string `json:"snapshot_path"`
	nestedArtifact
}

type nativeValidationReceipt struct {
	nativeValidationContext
	Argv     []string                  `json:"argv"`
	ExitCode *int                      `json:"exit_code"`
	Payloads []nativeValidationPayload `json:"payloads"`
}

func nativeContext(state captureState, family testallplan.ChildFamily) nativeValidationContext {
	return nativeValidationContext{captureIdentity: state.identity(), Schema: nativeValidationSchema,
		FamilyID: family.ID, FamilyRevision: family.RevisionSHA256, Protocol: family.Protocol,
		Mode: "suites-only", ContractSHA: state.Plan.ContractSHA256,
		ApprovedCommit: state.Nested.ApprovedCommit, ApprovedTree: state.Nested.ApprovedTree}
}

func captureNativeTargets(report string, state captureState) error {
	var raw bytes.Buffer
	sum, err := readShadowFile(nativeCapturePath(nativeTargetsFile), &raw)
	if err != nil {
		return err
	}
	dir := filepath.Join(report, captureDir)
	if err := writeNestedBytes(dir, nativeTargetsFile, raw.Bytes()); err != nil {
		return err
	}
	record := nativeTargetsRecord{captureIdentity: state.identity(),
		Artifact: *nestedArtifactRef(nativeTargetsFile, sum)}
	return captureWrite(dir, nativeTargetsRecordFile, record)
}

func nativeValidatorArgv(paths map[string]string) []string {
	argv := []string{"go", "run", "-buildvcs=false", "./tools/cmd/repo", "validate-linux-native-targets",
		"--suites-only", "--targets", paths[nativeTargetsID]}
	for _, arch := range []string{"x86", "x64", "x32"} {
		target := "linux-" + arch
		id := "native/" + target + "/"
		argv = append(argv, "--target", strings.Join([]string{
			target, paths[id+"abi"], paths[id+"atomic-stress"], paths[id+"fuzz"],
		}, ":"))
	}
	for _, name := range nativeValidatorPending {
		argv = append(argv, "--pending", name)
	}
	return argv
}

func runNativeValidation(
	report string, state captureState, out, diagnostic io.Writer,
) (int, error) {
	family := nestedFamily(state, nestedNativeFamily)
	if !supportedCaptureFamily(family) || !slices.Equal(family.Pending, nativeValidatorPending) {
		return 2, errors.New("native validation does not match the planned suites and pending policy")
	}
	scratch := filepath.Dir(nativeCapturePath(nativeTargetsFile))
	if info, err := os.Lstat(scratch); !filepath.IsAbs(scratch) || err != nil || !info.IsDir() {
		return 2, errors.New("native validation scratch directory is unavailable")
	}
	if err := os.Mkdir(filepath.Join(scratch, ".validator-claim"), 0o700); err != nil {
		return 2, errors.New("native validation invocation already claimed or unavailable")
	}
	dir, err := openNestedCapture(report)
	if err != nil {
		return 2, err
	}
	defer dir.Close()
	artifacts, err := openNestedDir(dir, nestedArtifacts)
	if err != nil {
		return 2, err
	}
	defer artifacts.Close()
	var metadata nativeTargetsRecord
	if readNestedJSON(dir, nativeTargetsRecordFile, &metadata) != nil ||
		metadata.captureIdentity != state.identity() {
		return 2, errors.New("original targets command metadata is unavailable")
	}
	receipt := nativeValidationReceipt{nativeValidationContext: nativeContext(state, family)}
	paths := map[string]string{}
	var files []*os.File
	defer func() {
		for _, file := range files {
			file.Close()
		}
	}()
	prepare := func(id, name string, expected *nestedArtifact) error {
		raw, err := readNestedBytes(artifacts, name)
		if err != nil {
			return err
		}
		ref := *nestedArtifactRef(name, fmt.Sprintf("%x", sha256.Sum256(raw)))
		if expected != nil && ref != *expected {
			return errors.New("original native payload bytes changed before validation")
		}
		file, err := sealNativePayload(name, raw)
		if err != nil {
			return err
		}
		files = append(files, file)
		path := fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), file.Fd())
		paths[id] = path
		receipt.Payloads = append(receipt.Payloads, nativeValidationPayload{
			ID: id, SnapshotPath: path, nestedArtifact: ref})
		return nil
	}
	if err := prepare(nativeTargetsID, nativeTargetsFile, &metadata.Artifact); err != nil {
		return 2, fmt.Errorf("snapshot %s: %w", nativeTargetsFile, err)
	}
	capture := filepath.Join(report, captureDir)
	for _, child := range family.Required {
		record, ok := readNestedRecord(capture, state, family, child)
		if !ok || record.ExitCode == nil || *record.ExitCode != 0 || record.NativePayload == nil {
			return 2, fmt.Errorf("no complete early native command receipt for %s", child.ID)
		}
		if err := prepare(child.ID, child.Artifact, record.NativePayload); err != nil {
			return 2, fmt.Errorf("snapshot %s: %w", child.Artifact, err)
		}
	}
	receipt.Argv = nativeValidatorArgv(paths)
	cmd := exec.Command(receipt.Argv[0], receipt.Argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, diagnostic
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return 2, err
		}
		code = exit.ExitCode()
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			code = 128 + int(status.Signal())
		}
		if code < 0 || code > 255 {
			return 2, errors.New("native validator exit is not observable")
		}
	}
	receipt.ExitCode = &code
	if err := captureWrite(capture, nativeValidationFile, receipt); err != nil {
		if code == 0 {
			return 2, err
		}
		return code, err
	}
	return code, nil
}

func sealNativePayload(name string, raw []byte) (_ *os.File, err error) {
	fd, err := unix.MemfdCreate("tetra-native-"+name, unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	if _, err := file.Write(raw); err != nil {
		return nil, err
	}
	seals := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(file.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		return nil, err
	}
	return file, nil
}

type nativeValidationEvidence struct {
	exit     *int
	ready    bool
	payloads map[string]nestedArtifact
}

func readNativeValidation(dir, artifacts *os.Root, state captureState) nativeValidationEvidence {
	family := nestedFamily(state, nestedNativeFamily)
	var receipt nativeValidationReceipt
	if readNestedJSON(dir, nativeValidationFile, &receipt) != nil ||
		receipt.nativeValidationContext != nativeContext(state, family) ||
		receipt.ExitCode == nil || *receipt.ExitCode < 0 || *receipt.ExitCode > 255 ||
		!slices.Equal(family.Pending, nativeValidatorPending) ||
		len(receipt.Payloads) != 1+len(family.Required) {
		return nativeValidationEvidence{}
	}
	names := map[string]string{nativeTargetsID: nativeTargetsFile}
	for _, child := range family.Required {
		names[child.ID] = child.Artifact
	}
	paths := map[string]string{}
	refs := map[string]nestedArtifact{}
	fds := map[string]bool{}
	var owner string
	for _, payload := range receipt.Payloads {
		pid, ok := nativeSnapshotPID(payload.SnapshotPath)
		name, planned := names[payload.ID]
		if !ok || !planned || paths[payload.ID] != "" || fds[payload.SnapshotPath] ||
			(owner != "" && pid != owner) || !captureContractSHA.MatchString(payload.SHA256) ||
			payload.nestedArtifact != *nestedArtifactRef(name, payload.SHA256) {
			return nativeValidationEvidence{}
		}
		owner = pid
		fds[payload.SnapshotPath] = true
		paths[payload.ID], refs[payload.ID] = payload.SnapshotPath, payload.nestedArtifact
	}
	if !slices.Equal(receipt.Argv, nativeValidatorArgv(paths)) {
		return nativeValidationEvidence{}
	}
	result := nativeValidationEvidence{exit: receipt.ExitCode, payloads: refs}
	if *receipt.ExitCode != 0 || artifacts == nil {
		return result
	}
	var metadata nativeTargetsRecord
	if readNestedJSON(dir, nativeTargetsRecordFile, &metadata) != nil ||
		metadata.captureIdentity != state.identity() || metadata.Artifact != refs[nativeTargetsID] {
		return result
	}
	raw, err := readNestedBytes(artifacts, nativeTargetsFile)
	result.ready = err == nil && fmt.Sprintf("%x", sha256.Sum256(raw)) == metadata.Artifact.SHA256
	return result
}

func nativeSnapshotPID(path string) (string, bool) {
	pieces := strings.Split(path, "/")
	if len(pieces) != 5 || pieces[0] != "" || pieces[1] != "proc" || pieces[3] != "fd" {
		return "", false
	}
	pid, pidErr := strconv.Atoi(pieces[2])
	fd, fdErr := strconv.Atoi(pieces[4])
	return pieces[2], pidErr == nil && fdErr == nil && pid > 0 && fd >= 3 &&
		strconv.Itoa(pid) == pieces[2] && strconv.Itoa(fd) == pieces[4]
}
