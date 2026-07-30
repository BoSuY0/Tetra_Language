package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/dynamicbootstrap"
)

const (
	contractLimit  = int64(64 << 20)
	instructionCap = uint64(17_592_186_044_416)
	minimumRate    = uint64(4_525_000)
	wallSeconds    = uint64(3_888_000)
	guestBytes     = uint64(8_589_934_592)
	outputBytes    = uint64(68_719_476_736)
	memoryMax      = uint64(12_884_901_888)
	memoryHigh     = uint64(11_811_160_064)
	machineID      = dynamicbootstrap.MachineID
)

type harnessRequest struct {
	Schema                    string `json:"schema"`
	SelectionPath             string `json:"selection_path"`
	SelectionSHA256           string `json:"selection_sha256"`
	SelectionID               string `json:"selection_id"`
	CapabilityReceiptSHA256   string `json:"capability_receipt_sha256"`
	Slot                      string `json:"slot"`
	ObservationSHA256         string `json:"observation_sha256"`
	BackendRegistrySHA256     string `json:"backend_registry_sha256"`
	SourceCASRoot             string `json:"source_cas_root"`
	SourceLockPath            string `json:"source_lock_path"`
	SourceLockSHA256          string `json:"source_lock_sha256"`
	SourceCASReceiptPath      string `json:"source_cas_receipt_path"`
	SourceCASReceiptSHA256    string `json:"source_cas_receipt_sha256"`
	AuthorityPath             string `json:"authority_path"`
	AuthoritySHA256           string `json:"authority_sha256"`
	RecipeID                  string `json:"recipe_id"`
	PatchPath                 string `json:"patch_path"`
	PatchSHA256               string `json:"patch_sha256"`
	MachineID                 string `json:"machine_id"`
	Backend                   string `json:"backend"`
	Seed                      string `json:"seed"`
	InstructionCap            uint64 `json:"instruction_cap"`
	MinimumRate               uint64 `json:"minimum_rate"`
	WallSeconds               uint64 `json:"wall_seconds"`
	GuestBytes                uint64 `json:"guest_bytes"`
	OutputBytes               uint64 `json:"output_bytes"`
	Jobs                      int    `json:"jobs"`
	Nonpromoting              bool   `json:"nonpromoting"`
	DestroyOutput             bool   `json:"destroy_output"`
	CrossCellCache            bool   `json:"cross_cell_cache"`
	IndependentDecodeRequired bool   `json:"independent_decode_required"`
}

type memoryEvents struct {
	High         uint64 `json:"high"`
	Max          uint64 `json:"max"`
	OOM          uint64 `json:"oom"`
	OOMKill      uint64 `json:"oom_kill"`
	OOMGroupKill uint64 `json:"oom_group_kill"`
}

type suffixResult struct {
	MaintainedBootstrapBuilt bool   `json:"maintained_bootstrap_built"`
	DistTestsPassed          bool   `json:"dist_tests_passed"`
	HelloPassed              bool   `json:"hello_passed"`
	HelloStdout              string `json:"hello_stdout"`
	Go11713Built             bool   `json:"go_1_17_13_built"`
	StdCmdTestsPassed        bool   `json:"std_cmd_tests_passed"`
	Go11713HelloPassed       bool   `json:"go_1_17_13_hello_passed"`
}

type qualificationReceipt struct {
	Schema                  string       `json:"schema"`
	SelectionID             string       `json:"selection_id"`
	SelectionSHA256         string       `json:"selection_sha256"`
	CapabilityReceiptSHA256 string       `json:"capability_receipt_sha256"`
	LeaseID                 string       `json:"lease_id"`
	AttemptID               string       `json:"attempt_id"`
	ProfileID               string       `json:"profile_id"`
	ProfileSHA256           string       `json:"profile_sha256"`
	Slot                    string       `json:"slot"`
	ObservationSHA256       string       `json:"observation_sha256"`
	BackendRegistrySHA256   string       `json:"backend_registry_sha256"`
	Backend                 string       `json:"backend"`
	Seed                    string       `json:"seed"`
	MachineID               string       `json:"machine_id"`
	InstructionCount        uint64       `json:"instruction_count"`
	HostNanoseconds         uint64       `json:"host_nanoseconds"`
	IntegerRate             uint64       `json:"integer_rate"`
	GuestPeakRSS            uint64       `json:"guest_peak_rss"`
	CgroupMemoryPeak        uint64       `json:"cgroup_memory_peak"`
	PageCacheCharge         uint64       `json:"page_cache_charge"`
	MemoryEvents            memoryEvents `json:"memory_events"`
	OutputBytes             uint64       `json:"output_bytes"`
	ExitStatus              int          `json:"exit_status"`
	BaseCutComplete         bool         `json:"base_cut_complete"`
	Suffix                  suffixResult `json:"suffix"`
	TranscriptRootSHA256    string       `json:"transcript_root_sha256"`
	NonpromotingTreeSHA256  string       `json:"nonpromoting_tree_sha256"`
	IndependentDecodeAgrees bool         `json:"independent_decode_agrees"`
	OutputDestroyed         bool         `json:"output_destroyed"`
	CacheDestroyed          bool         `json:"cache_destroyed"`
	Nonpromoting            bool         `json:"nonpromoting"`
	Fixture                 bool         `json:"fixture"`
	ReceiptSHA256           string       `json:"receipt_sha256"`
}

type qualificationContext struct {
	SelectionID             string
	SelectionSHA256         string
	CapabilityReceiptSHA256 string
	LeaseID                 string
	AttemptID               string
	ProfileSHA256           string
	Slot                    string
	ObservationSHA256       string
	BackendRegistrySHA256   string
	Backend                 string
	Seed                    string
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (buffer *limitedBuffer) Write(payload []byte) (int, error) {
	if buffer.Len()+len(payload) > buffer.limit {
		return 0, fmt.Errorf("HARNESS_OUTPUT_LIMIT_EXCEEDED")
	}
	return buffer.Buffer.Write(payload)
}

func exactRate(instructions, nanoseconds uint64) (uint64, error) {
	if nanoseconds == 0 {
		return 0, fmt.Errorf("HOST_DURATION_INVALID")
	}
	numerator := new(big.Int).SetUint64(instructions)
	numerator.Mul(numerator, big.NewInt(1_000_000_000))
	numerator.Div(numerator, new(big.Int).SetUint64(nanoseconds))
	if !numerator.IsUint64() {
		return 0, fmt.Errorf("RATE_OVERFLOW")
	}
	return numerator.Uint64(), nil
}

func qualificationDigest(receipt qualificationReceipt) (string, error) {
	raw, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	var value map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	delete(value, "receipt_sha256")
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	hash.Write([]byte(dynamicbootstrap.FeasibilitySchema))
	hash.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	hash.Write(size[:])
	hash.Write(payload)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func validateQualification(receipt qualificationReceipt, expected qualificationContext) error {
	if receipt.Schema != dynamicbootstrap.FeasibilitySchema ||
		receipt.SelectionID != expected.SelectionID ||
		receipt.SelectionSHA256 != expected.SelectionSHA256 ||
		receipt.CapabilityReceiptSHA256 != expected.CapabilityReceiptSHA256 ||
		receipt.LeaseID != expected.LeaseID ||
		receipt.AttemptID != expected.AttemptID ||
		receipt.ProfileID != dynamicbootstrap.ProfileID ||
		receipt.ProfileSHA256 != expected.ProfileSHA256 ||
		receipt.Slot != expected.Slot ||
		receipt.ObservationSHA256 != expected.ObservationSHA256 ||
		receipt.BackendRegistrySHA256 != expected.BackendRegistrySHA256 ||
		receipt.Backend != expected.Backend ||
		receipt.Seed != expected.Seed ||
		receipt.MachineID != machineID {
		return fmt.Errorf("QUALIFICATION_CONTEXT_MISMATCH")
	}
	if receipt.Fixture || !receipt.Nonpromoting || receipt.ExitStatus != 0 ||
		!receipt.BaseCutComplete || !receipt.IndependentDecodeAgrees ||
		!receipt.OutputDestroyed || !receipt.CacheDestroyed {
		return fmt.Errorf("CAPSULE_GO_BOOTSTRAP_UNSUPPORTED")
	}
	if receipt.InstructionCount > instructionCap ||
		receipt.HostNanoseconds > wallSeconds*1_000_000_000 ||
		receipt.OutputBytes > outputBytes ||
		receipt.GuestPeakRSS > guestBytes ||
		receipt.CgroupMemoryPeak > memoryMax ||
		receipt.PageCacheCharge > memoryMax {
		return fmt.Errorf("QUALIFICATION_RESOURCE_CAP_EXCEEDED")
	}
	rate, err := exactRate(receipt.InstructionCount, receipt.HostNanoseconds)
	if err != nil || rate != receipt.IntegerRate || rate < minimumRate {
		return fmt.Errorf("QUALIFICATION_RATE_INVALID")
	}
	events := receipt.MemoryEvents
	if events.High != 0 || events.Max != 0 || events.OOM != 0 ||
		events.OOMKill != 0 || events.OOMGroupKill != 0 {
		return fmt.Errorf("QUALIFICATION_MEMORY_EVENT")
	}
	suffix := receipt.Suffix
	if !suffix.MaintainedBootstrapBuilt || !suffix.DistTestsPassed ||
		!suffix.HelloPassed || suffix.HelloStdout != "hello, world\n" ||
		!suffix.Go11713Built || !suffix.StdCmdTestsPassed ||
		!suffix.Go11713HelloPassed {
		return fmt.Errorf("CAPSULE_GO_BOOTSTRAP_UNSUPPORTED")
	}
	if !validSHA256(receipt.TranscriptRootSHA256) ||
		!validSHA256(receipt.NonpromotingTreeSHA256) {
		return fmt.Errorf("QUALIFICATION_DIGEST_INVALID")
	}
	digest, err := qualificationDigest(receipt)
	if err != nil || digest != receipt.ReceiptSHA256 {
		return fmt.Errorf("QUALIFICATION_RECEIPT_DIGEST_MISMATCH")
	}
	return nil
}

func validSHA256(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func runHarness(path string, request harnessRequest) ([]byte, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	file, err := openRegularNoSymlink(absolute)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(
		context.Background(), time.Duration(wallSeconds)*time.Second,
	)
	defer cancel()
	command := exec.CommandContext(ctx, absolute, "qualify-cell-v2")
	command.Env = []string{
		"HOME=/nonexistent",
		"LANG=C",
		"LC_ALL=C",
		"TZ=UTC",
		"PATH=/nonexistent",
		"TETRA_HOST_CONTROL_SCOPE=implementation-cell-only",
	}
	command.Stdin = bytes.NewReader(append(payload, '\n'))
	stdout := &limitedBuffer{limit: int(contractLimit)}
	stderr := &limitedBuffer{limit: 1 << 20}
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("QUALIFICATION_WALL_CAP_EXCEEDED")
		}
		return nil, fmt.Errorf(
			"HOST_HARNESS_FAILED: %w: %s",
			err, strings.TrimSpace(stderr.String()),
		)
	}
	return stdout.Bytes(), nil
}

func decodeStrictBytes(payload []byte, destination any) error {
	if int64(len(payload)) < 1 || int64(len(payload)) > contractLimit {
		return fmt.Errorf("HARNESS_RECEIPT_SIZE_INVALID")
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = int(contractLimit)
	if err := strictjson.Decode(payload, destination, limits); err != nil {
		return fmt.Errorf("HARNESS_RECEIPT_INVALID: %w", err)
	}
	return nil
}

func digestFile(path string) (string, error) {
	file, err := openRegularNoSymlink(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func readFile(path string) ([]byte, error) {
	file, err := openRegularNoSymlink(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	payload, err := io.ReadAll(io.LimitReader(file, contractLimit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(payload)) > contractLimit {
		return nil, fmt.Errorf("CONTRACT_SIZE_LIMIT_EXCEEDED")
	}
	return payload, nil
}

func openRegularNoSymlink(path string) (*os.File, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("REGULAR_FILE_REQUIRED: %s", absolute)
	}
	return os.Open(absolute)
}

func requireDirectoryNoSymlink(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		if current == absolute && !info.IsDir() {
			return "", fmt.Errorf("DIRECTORY_REQUIRED: %s", absolute)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return absolute, nil
}

func writeNoReplace(path string, payload []byte) error {
	directory := filepath.Dir(path)
	if _, err := requireDirectoryNoSymlink(directory); err != nil {
		return fmt.Errorf("OUTPUT_DIRECTORY_INVALID")
	}
	temporary, err := os.CreateTemp(directory, ".qualification-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(payload); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Link(temporaryPath, path); err != nil {
		return fmt.Errorf("OUTPUT_NO_REPLACE_FAILED: %w", err)
	}
	parent, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}

func findRepositoryRoot(paths ...string) (string, error) {
	starts := []string{}
	if current, err := os.Getwd(); err == nil {
		starts = append(starts, current)
	}
	for _, path := range paths {
		if absolute, err := filepath.Abs(path); err == nil {
			starts = append(starts, filepath.Dir(absolute))
		}
	}
	for _, start := range starts {
		for current := start; ; current = filepath.Dir(current) {
			if info, err := os.Lstat(filepath.Join(current, "go.mod")); err == nil &&
				info.Mode().IsRegular() {
				return current, nil
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
		}
	}
	return "", fmt.Errorf("REPOSITORY_ROOT_NOT_FOUND")
}

func envOr(value, name string) string {
	if value != "" {
		return value
	}
	return os.Getenv(name)
}

func outputPath(out, slot, backend, seed string) string {
	info, err := os.Stat(out)
	if err == nil && info.IsDir() {
		name := strings.NewReplacer("HOST_", "host-", "_", "-", ".", "-").Replace(slot)
		backendName := strings.NewReplacer(".", "-", "/", "-").Replace(backend)
		return filepath.Join(
			out,
			fmt.Sprintf(
				"bootstrap-vmm-feasibility-%s-%s-seed-%s.json",
				strings.ToLower(name), backendName, seed,
			),
		)
	}
	return out
}

func selfTest() error {
	if _, err := exactRate(1, 0); err == nil {
		return fmt.Errorf("SELF_TEST_ZERO_DURATION_FAILED")
	}
	for _, slot := range []string{"HOST_0", "HOST_1"} {
		for _, seed := range []string{"a", "b"} {
			expected, receipt := selfTestReceipt(slot, seed)
			if err := validateQualification(receipt, expected); err != nil {
				return fmt.Errorf("SELF_TEST_VALID_RECEIPT_FAILED: %w", err)
			}
		}
	}
	var duplicate map[string]any
	if err := decodeStrictBytes(
		[]byte(`{"schema":"a","schema":"b"}`), &duplicate,
	); err == nil {
		return fmt.Errorf("SELF_TEST_DUPLICATE_KEY_FAILED")
	}
	expected, receipt := selfTestReceipt("HOST_0", "a")
	mutations := []func(*qualificationReceipt){
		func(value *qualificationReceipt) { value.InstructionCount = instructionCap + 1 },
		func(value *qualificationReceipt) { value.IntegerRate = minimumRate - 1 },
		func(value *qualificationReceipt) { value.OutputDestroyed = false },
		func(value *qualificationReceipt) { value.CacheDestroyed = false },
		func(value *qualificationReceipt) { value.IndependentDecodeAgrees = false },
		func(value *qualificationReceipt) { value.ObservationSHA256 = strings.Repeat("0", 64) },
	}
	for _, mutate := range mutations {
		current := receipt
		mutate(&current)
		current.ReceiptSHA256, _ = qualificationDigest(current)
		if err := validateQualification(current, expected); err == nil {
			return fmt.Errorf("SELF_TEST_MUTATION_REJECTION_FAILED")
		}
	}
	return nil
}

func selfTestReceipt(slot, seed string) (qualificationContext, qualificationReceipt) {
	digest := strings.Repeat("a", 64)
	expected := qualificationContext{
		SelectionID:             strings.Repeat("b", 64),
		SelectionSHA256:         strings.Repeat("c", 64),
		CapabilityReceiptSHA256: strings.Repeat("d", 64),
		LeaseID:                 "self-test-lease", AttemptID: "self-test-attempt",
		ProfileSHA256: strings.Repeat("e", 64), Slot: slot,
		ObservationSHA256:     strings.Repeat("f", 64),
		BackendRegistrySHA256: strings.Repeat("1", 64),
		Backend:               "qemu-tcg-11.0.2", Seed: seed,
	}
	receipt := qualificationReceipt{
		Schema:                  dynamicbootstrap.FeasibilitySchema,
		SelectionID:             expected.SelectionID,
		SelectionSHA256:         expected.SelectionSHA256,
		CapabilityReceiptSHA256: expected.CapabilityReceiptSHA256,
		LeaseID:                 expected.LeaseID, AttemptID: expected.AttemptID,
		ProfileID:     dynamicbootstrap.ProfileID,
		ProfileSHA256: expected.ProfileSHA256, Slot: slot,
		ObservationSHA256:     expected.ObservationSHA256,
		BackendRegistrySHA256: expected.BackendRegistrySHA256,
		Backend:               expected.Backend, Seed: seed, MachineID: machineID,
		InstructionCount: minimumRate, HostNanoseconds: 1_000_000_000,
		IntegerRate: minimumRate, GuestPeakRSS: guestBytes,
		CgroupMemoryPeak: memoryMax, PageCacheCharge: memoryHigh,
		OutputBytes: outputBytes, ExitStatus: 0, BaseCutComplete: true,
		Suffix: suffixResult{
			MaintainedBootstrapBuilt: true, DistTestsPassed: true,
			HelloPassed: true, HelloStdout: "hello, world\n",
			Go11713Built: true, StdCmdTestsPassed: true,
			Go11713HelloPassed: true,
		},
		TranscriptRootSHA256: digest, NonpromotingTreeSHA256: digest,
		IndependentDecodeAgrees: true, OutputDestroyed: true,
		CacheDestroyed: true, Nonpromoting: true,
	}
	receipt.ReceiptSHA256, _ = qualificationDigest(receipt)
	return expected, receipt
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet(
		"qualify-heterogeneous-bootstrap-hosts", flag.ContinueOnError,
	)
	flags.SetOutput(stderr)
	selectionPath := flags.String(
		"selection", "", "validated dynamic bootstrap host-pair selection",
	)
	slot := flags.String("slot", "", "selected host slot: HOST_0 or HOST_1")
	seed := flags.String("seed", "", "seed: a or b")
	destroyOutput := flags.Bool(
		"destroy-output", false, "require rehearsal output and cache destruction",
	)
	out := flags.String(
		"out", "", "exclusive output receipt path or existing report directory",
	)
	harness := flags.String(
		"host-harness", "", "external measured-host harness executable",
	)
	sourceCAS := flags.String(
		"source-cas-root", "", "staged immutable V1-000A source CAS root",
	)
	sourceLock := flags.String(
		"source-lock", "", "staged V1-000A native source lock v2",
	)
	sourceCASReceipt := flags.String(
		"source-cas-receipt", "", "staged V1-000A source CAS root receipt",
	)
	machine := flags.String("machine", machineID, "closed machine identity")
	instructions := flags.Uint64(
		"instruction-cap", instructionCap, "retired guest instruction cap",
	)
	rate := flags.Uint64(
		"minimum-rate", minimumRate, "minimum retired instructions per second",
	)
	wall := flags.Uint64("wall-seconds", wallSeconds, "wall cap")
	guest := flags.Uint64("guest-bytes", guestBytes, "guest RAM")
	jobs := flags.Int("jobs", 1, "build parallelism")
	nonpromoting := flags.Bool(
		"nonpromoting", true, "require nonpromoting rehearsal",
	)
	self := flags.Bool(
		"self-test", false, "run local V2 validator arithmetic checks only",
	)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("UNEXPECTED_POSITIONAL_ARGUMENT")
	}
	if *self {
		if err := selfTest(); err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(map[string]any{
			"qualification": false,
			"status":        "self-test-pass",
			"version":       2,
		})
	}
	if *slot != "HOST_0" && *slot != "HOST_1" {
		return fmt.Errorf("HOST_SLOT_INVALID")
	}
	if *seed != "a" && *seed != "b" {
		return fmt.Errorf("SEED_INVALID")
	}
	if !*destroyOutput || !*nonpromoting {
		return fmt.Errorf("NONPROMOTING_DESTRUCTION_REQUIRED")
	}
	if *machine != machineID || *instructions != instructionCap ||
		*rate != minimumRate || *wall != wallSeconds ||
		*guest != guestBytes || *jobs != 1 {
		return fmt.Errorf("QUALIFICATION_LIMIT_OR_MACHINE_DRIFT")
	}
	selectedPath := envOr(
		*selectionPath, "TETRA_BOOTSTRAP_HOST_PAIR_SELECTION",
	)
	harnessPath := envOr(*harness, "TETRA_BOOTSTRAP_HOST_HARNESS")
	sourceRoot := envOr(*sourceCAS, "TETRA_NATIVE_SOURCE_CAS_ROOT")
	sourceLockPath := envOr(*sourceLock, "TETRA_NATIVE_SOURCE_LOCK")
	sourceCASReceiptPath := envOr(
		*sourceCASReceipt, "TETRA_NATIVE_SOURCE_CAS_RECEIPT",
	)
	if selectedPath == "" {
		return fmt.Errorf("HOST_SELECTION_ABSENT")
	}
	if harnessPath == "" {
		return fmt.Errorf("HOST_HARNESS_ABSENT")
	}
	if sourceRoot == "" || sourceLockPath == "" ||
		sourceCASReceiptPath == "" {
		return fmt.Errorf("SOURCE_CAS_LOCK_AND_RECEIPT_REQUIRED")
	}
	if *out == "" {
		return fmt.Errorf("OUTPUT_PATH_REQUIRED")
	}
	repositoryRoot, err := findRepositoryRoot(selectedPath)
	if err != nil {
		return err
	}
	selectionRaw, err := readFile(selectedPath)
	if err != nil {
		return err
	}
	selection, _, err := dynamicbootstrap.DecodeSelection(
		selectionRaw, repositoryRoot, time.Now().UTC(), false,
	)
	if err != nil {
		return err
	}
	var selected dynamicbootstrap.SelectedHost
	found := false
	for _, host := range selection.Value.Hosts {
		if host.Slot == *slot {
			selected = host
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("HOST_SLOT_NOT_SELECTED")
	}
	var backend dynamicbootstrap.BackendRow
	found = false
	for _, row := range selection.Value.BackendRegistry.Rows {
		if row.Ordinal == selected.BackendOrdinal &&
			row.RowID == selected.BackendRowID {
			backend = row
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("BACKEND_NOT_REGISTERED")
	}
	sourceRootAbsolute, err := requireDirectoryNoSymlink(sourceRoot)
	if err != nil {
		return err
	}
	sourceLockDigest, err := digestFile(sourceLockPath)
	if err != nil {
		return err
	}
	sourceCASReceiptDigest, err := digestFile(sourceCASReceiptPath)
	if err != nil {
		return err
	}
	authorityPath := filepath.Join(
		repositoryRoot, "docs/architecture/native_toolchain_capsule_v17.md",
	)
	authorityDigest, err := digestFile(authorityPath)
	if err != nil {
		return err
	}
	request := harnessRequest{
		Schema:                  "tetra.release.bootstrap-host-harness-request.v2",
		SelectionPath:           selectedPath,
		SelectionSHA256:         selection.Digest,
		SelectionID:             selection.Value.SelectionID,
		CapabilityReceiptSHA256: selection.Value.CapabilityReceiptSHA256,
		Slot:                    *slot, ObservationSHA256: selected.ObservationSHA256,
		BackendRegistrySHA256: selection.Value.BackendRegistrySHA256,
		SourceCASRoot:         sourceRootAbsolute,
		SourceLockPath:        sourceLockPath, SourceLockSHA256: sourceLockDigest,
		SourceCASReceiptPath:   sourceCASReceiptPath,
		SourceCASReceiptSHA256: sourceCASReceiptDigest,
		AuthorityPath:          authorityPath, AuthoritySHA256: authorityDigest,
		RecipeID:  "BOOTSTRAP_CONVERGENCE_CAPSULE_V1+GO_BOOTSTRAP_REHEARSAL_SUFFIX_V1",
		PatchPath: backend.Patch.Path, PatchSHA256: backend.Patch.SHA256,
		MachineID: machineID, Backend: backend.BackendID, Seed: *seed,
		InstructionCap: instructionCap, MinimumRate: minimumRate,
		WallSeconds: wallSeconds, GuestBytes: guestBytes,
		OutputBytes: outputBytes, Jobs: 1, Nonpromoting: true,
		DestroyOutput: true, CrossCellCache: false,
		IndependentDecodeRequired: true,
	}
	payload, err := runHarness(harnessPath, request)
	if err != nil {
		return err
	}
	var receipt qualificationReceipt
	if err := decodeStrictBytes(payload, &receipt); err != nil {
		return err
	}
	expected := qualificationContext{
		SelectionID:             selection.Value.SelectionID,
		SelectionSHA256:         selection.Digest,
		CapabilityReceiptSHA256: selection.Value.CapabilityReceiptSHA256,
		LeaseID:                 selection.Value.CapabilityReceipt.LeaseID,
		AttemptID:               selection.Value.CapabilityReceipt.AttemptID,
		ProfileSHA256:           selection.Value.ProfileSHA256,
		Slot:                    *slot, ObservationSHA256: selected.ObservationSHA256,
		BackendRegistrySHA256: selection.Value.BackendRegistrySHA256,
		Backend:               backend.BackendID, Seed: *seed,
	}
	if err := validateQualification(receipt, expected); err != nil {
		return err
	}
	canonical, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	canonical = append(canonical, '\n')
	finalPath := outputPath(*out, *slot, backend.BackendID, *seed)
	if err := writeNoReplace(finalPath, canonical); err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(map[string]any{
		"backend":            backend.BackendID,
		"output":             finalPath,
		"profile":            dynamicbootstrap.ProfileID,
		"promotion_eligible": false,
		"seed":               *seed,
		"slot":               *slot,
		"status":             "qualified-nonpromoting-cell",
	})
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
