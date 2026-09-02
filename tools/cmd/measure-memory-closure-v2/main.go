package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

const (
	measurementPlanSchema = "tetra.performance.measurement-plan.v1"
	memoryEventPrefix     = "TETRA_MEMORY_CAMPAIGN "
	checksumPrefix        = "TETRA_BENCH_CHECKSUM "
	commandTimeout        = 30 * time.Minute
)

type measurementPlan struct {
	Schema        string          `json:"schema"`
	CampaignID    string          `json:"campaign_id"`
	ProfileSHA256 string          `json:"profile_sha256"`
	CgroupRoot    string          `json:"cgroup_root"`
	Calibrator    commandBinding  `json:"calibrator"`
	MemoryDriver  commandBinding  `json:"memory_driver"`
	MacroRows     []pairedCommand `json:"macro_rows"`
	Telemetry     pairedCommand   `json:"telemetry"`
	Compiler      pairedCommand   `json:"compiler"`
	Validator     fileBinding     `json:"validator"`
	ABI           fileBinding     `json:"abi"`
	Runtime       fileBinding     `json:"runtime"`
	Baseline      fileBinding     `json:"baseline"`
}

type commandBinding struct {
	Path   string   `json:"path"`
	SHA256 string   `json:"sha256"`
	Args   []string `json:"args"`
}

type pairedCommand struct {
	WorkloadID string         `json:"workload_id"`
	Baseline   commandBinding `json:"baseline"`
	Candidate  commandBinding `json:"candidate"`
}

type fileBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type cgroupSnapshot struct {
	ProcessTreeRSSBytes uint64
	MemoryCurrentBytes  uint64
	MappingCount        uint64
	ProcessIDs          []int
	ThreadIDs           []int
}

type memoryEvent struct {
	Type            string                     `json:"type"`
	WorkerTLSID     uint64                     `json:"worker_tls_id"`
	WorkerTID       int                        `json:"worker_tid"`
	MixedOperations campaignv1.OperationCounts `json:"mixed_operations"`
	RoundIndex      int                        `json:"round_index"`
	RoundOperations uint64                     `json:"round_operations"`
	ZeroAfterTrim   campaignv1.ZeroCounters    `json:"zero_after_trim"`
}

type measuredCommand struct {
	ElapsedNS uint64
	PeakBytes uint64
	PID       int
	Checksum  string
}

type commandLogRecord struct {
	WorkloadID string `json:"workload_id"`
	Role       string `json:"role"`
	Sequence   int    `json:"sequence"`
	ElapsedNS  uint64 `json:"elapsed_ns"`
	PeakBytes  uint64 `json:"peak_cgroup_process_tree_rss_bytes"`
	PID        int    `json:"pid"`
	Checksum   string `json:"checksum"`
}

func main() {
	root := flag.String("root", ".", "clean repository root")
	profilePath := flag.String(
		"profile",
		"docs/release/v1_0/perf-profile-linux-x64.v1.json",
		"immutable Linux-x64 performance profile",
	)
	planPath := flag.String("plan", "", "immutable measurement plan JSON")
	rawDir := flag.String("raw-dir", "", "new raw artifact directory outside the repository")
	out := flag.String("out", "", "new raw campaign JSON inside --raw-dir")
	flag.Parse()
	if flag.NArg() != 0 || *planPath == "" || *rawDir == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "required: --plan FILE --raw-dir DIR --out FILE")
		os.Exit(2)
	}
	if err := produce(*root, *profilePath, *planPath, *rawDir, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func produce(root, profilePath, planPath, rawDir, out string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	profilePath, err = absoluteFrom(root, profilePath)
	if err != nil {
		return err
	}
	planPath, err = absoluteFrom(root, planPath)
	if err != nil {
		return err
	}
	rawDir, err = filepath.Abs(rawDir)
	if err != nil {
		return err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return err
	}
	if inside(root, rawDir) {
		return fmt.Errorf("raw artifact directory must be outside the repository")
	}
	if !inside(rawDir, out) {
		return fmt.Errorf("campaign output must be inside the raw artifact directory")
	}
	head, treeSHA, err := cleanSourceIdentity(root)
	if err != nil {
		return err
	}
	profile, profileRaw, err := campaignv1.LoadProfile(profilePath)
	if err != nil {
		return err
	}
	planRaw, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	plan, err := decodePlan(planRaw)
	if err != nil {
		return err
	}
	if err := validatePlan(profile, profileRaw, plan); err != nil {
		return err
	}
	if err := requireCurrentCgroupRoot(plan.CgroupRoot); err != nil {
		return err
	}
	if err := os.Mkdir(rawDir, 0o700); err != nil {
		return fmt.Errorf("create new raw artifact directory: %w", err)
	}
	prePath := filepath.Join(rawDir, "calibration-pre.json")
	postPath := filepath.Join(rawDir, "calibration-post.json")
	memoryEventsPath := filepath.Join(rawDir, "memory-events.jsonl")
	commandEventsPath := filepath.Join(rawDir, "command-events.jsonl")
	if err := runCalibrator(plan.Calibrator, profilePath, "pre", prePath); err != nil {
		return err
	}
	pre, err := loadCalibration(prePath, campaignv1.ExactSHA256(profileRaw), "pre")
	if err != nil {
		return err
	}
	if err := campaignv1.ValidateEnvironmentForProfile(profile, pre.Environment); err != nil {
		return err
	}
	beforeThermal, err := readThermalThrottleCount(pre.Environment.CPUSet)
	if err != nil {
		return err
	}
	beforeCgroupThrottle, err := readCgroupThrottledUSec(plan.CgroupRoot)
	if err != nil {
		return err
	}
	memory, memoryRaw, err := runMemoryDriver(plan.MemoryDriver, plan.CgroupRoot)
	if err != nil {
		return err
	}
	if err := writeExclusive(memoryEventsPath, memoryRaw); err != nil {
		return err
	}
	commandLog, err := os.OpenFile(commandEventsPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	logger := json.NewEncoder(commandLog)
	performance := campaignv1.PerformanceObservation{}
	for _, rowPlan := range plan.MacroRows {
		row, rowErr := runPairedRow(profile, rowPlan, plan.CgroupRoot, logger)
		if rowErr != nil {
			_ = commandLog.Close()
			return rowErr
		}
		performance.MacroRows = append(performance.MacroRows, row)
	}
	performance.Telemetry, err = runPairedRow(profile, plan.Telemetry, plan.CgroupRoot, logger)
	if err != nil {
		_ = commandLog.Close()
		return err
	}
	performance.CompilerRSS, err = runCompilerRSS(profile, plan.Compiler, plan.CgroupRoot, logger)
	if err != nil {
		_ = commandLog.Close()
		return err
	}
	if err := commandLog.Sync(); err != nil {
		_ = commandLog.Close()
		return err
	}
	if err := commandLog.Close(); err != nil {
		return err
	}
	if err := runCalibrator(plan.Calibrator, profilePath, "post", postPath); err != nil {
		return err
	}
	post, err := loadCalibration(postPath, campaignv1.ExactSHA256(profileRaw), "post")
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(pre.Environment, post.Environment) {
		return fmt.Errorf("pre/post calibration environment changed")
	}
	afterThermal, err := readThermalThrottleCount(pre.Environment.CPUSet)
	if err != nil {
		return err
	}
	afterCgroupThrottle, err := readCgroupThrottledUSec(plan.CgroupRoot)
	if err != nil {
		return err
	}
	if afterThermal < beforeThermal || afterCgroupThrottle < beforeCgroupThrottle {
		return fmt.Errorf("campaign throttle counters moved backwards")
	}
	environment := pre.Environment
	environment.ThermalThrottleCount = afterThermal - beforeThermal
	if err := campaignv1.ValidateEnvironmentForProfile(profile, environment); err != nil {
		return err
	}
	if afterCgroupThrottle != beforeCgroupThrottle {
		return fmt.Errorf("campaign incurred cgroup CPU throttling")
	}
	producerPath, err := os.Executable()
	if err != nil {
		return err
	}
	producerSHA, err := fileSHA256(producerPath)
	if err != nil {
		return err
	}
	artifacts := []campaignv1.ArtifactBinding{}
	for _, path := range []string{planPath, prePath, memoryEventsPath, commandEventsPath, postPath} {
		digest, digestErr := fileSHA256(path)
		if digestErr != nil {
			return digestErr
		}
		artifacts = append(artifacts, campaignv1.ArtifactBinding{Path: path, SHA256: digest})
	}
	campaign := campaignv1.Campaign{
		Schema: campaignv1.CampaignSchema, CampaignID: plan.CampaignID,
		ProfileSHA256:             campaignv1.ExactSHA256(profileRaw),
		ImplementationState:       campaignv1.ImplementationExecuted,
		MissingImplementationData: []string{},
		Source: campaignv1.SourceBinding{
			GitCommit: head, TreeSHA256: treeSHA, Clean: true,
		},
		Bindings: campaignv1.CampaignBindings{
			ProducerSHA256: producerSHA, ValidatorSHA256: plan.Validator.SHA256,
			SchemaSHA256:    sha256Text(campaignv1.CampaignSchema),
			ProfileSHA256:   campaignv1.ExactSHA256(profileRaw),
			WorkloadSHA256:  campaignv1.ExactSHA256(planRaw),
			ThresholdSHA256: campaignv1.ExactSHA256(profileRaw),
			ABISHA256:       plan.ABI.SHA256, RuntimeSHA256: plan.Runtime.SHA256,
			BaselineSHA256: plan.Baseline.SHA256,
		},
		Environment: environment,
		Calibration: campaignv1.CalibrationPair{Pre: pre.Observation, Post: post.Observation},
		Memory:      memory, Performance: performance, RawArtifacts: artifacts,
		ProducerNonClaims: append([]string(nil), campaignv1.ProducerNonClaims...),
	}
	raw, err := campaignv1.MarshalCanonical(campaign)
	if err != nil {
		return err
	}
	if _, err := campaignv1.DecodeCampaign(raw); err != nil {
		return fmt.Errorf("raw campaign schema preflight: %w", err)
	}
	return writeExclusive(out, raw)
}

func decodePlan(raw []byte) (measurementPlan, error) {
	var plan measurementPlan
	if err := strictjson.Decode(raw, &plan, strictjson.DefaultLimits()); err != nil {
		return measurementPlan{}, fmt.Errorf("measurement plan JSON: %w", err)
	}
	if plan.Schema != measurementPlanSchema || strings.TrimSpace(plan.CampaignID) == "" {
		return measurementPlan{}, fmt.Errorf("measurement plan identity mismatch")
	}
	return plan, nil
}

func validatePlan(profile campaignv1.Profile, profileRaw []byte, plan measurementPlan) error {
	if plan.ProfileSHA256 != campaignv1.ExactSHA256(profileRaw) || !filepath.IsAbs(plan.CgroupRoot) {
		return fmt.Errorf("measurement plan profile or cgroup binding mismatch")
	}
	if len(plan.Calibrator.Args) != 0 {
		return fmt.Errorf("measurement plan calibrator arguments must be empty")
	}
	if len(plan.MacroRows) != len(profile.Memory.Tier1Workloads) {
		return fmt.Errorf("measurement plan macro workload set is incomplete")
	}
	commands := []commandBinding{
		plan.Calibrator,
		plan.MemoryDriver,
		plan.Telemetry.Baseline,
		plan.Telemetry.Candidate,
		plan.Compiler.Baseline,
		plan.Compiler.Candidate,
	}
	for index, workload := range profile.Memory.Tier1Workloads {
		row := plan.MacroRows[index]
		if row.WorkloadID != workload {
			return fmt.Errorf("measurement plan macro workload order mismatch")
		}
		commands = append(commands, row.Baseline, row.Candidate)
	}
	if plan.Telemetry.WorkloadID != "telemetry_overhead" ||
		plan.Compiler.WorkloadID != "compiler_rss" {
		return fmt.Errorf("measurement plan telemetry or compiler row mismatch")
	}
	for _, command := range commands {
		if err := validateCommandBinding(command); err != nil {
			return err
		}
	}
	for _, binding := range []fileBinding{plan.Validator, plan.ABI, plan.Runtime, plan.Baseline} {
		if err := validateFileBinding(binding); err != nil {
			return err
		}
	}
	return nil
}

func validateCommandBinding(binding commandBinding) error {
	if !filepath.IsAbs(binding.Path) {
		return fmt.Errorf("campaign command path must be absolute: %s", binding.Path)
	}
	file := fileBinding{Path: binding.Path, SHA256: binding.SHA256}
	if err := validateFileBinding(file); err != nil {
		return err
	}
	for _, argument := range binding.Args {
		if strings.ContainsRune(argument, '\x00') {
			return fmt.Errorf("campaign command argument contains NUL")
		}
	}
	return nil
}

func validateFileBinding(binding fileBinding) error {
	if !filepath.IsAbs(binding.Path) || len(binding.SHA256) != 64 {
		return fmt.Errorf("campaign file binding is not absolute or digest-bound")
	}
	info, err := os.Lstat(binding.Path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("campaign binding is not a regular file: %s", binding.Path)
	}
	digest, err := fileSHA256(binding.Path)
	if err != nil {
		return err
	}
	if digest != binding.SHA256 {
		return fmt.Errorf("campaign file digest mismatch: %s", binding.Path)
	}
	return nil
}

func runCalibrator(binding commandBinding, profilePath, phase, out string) error {
	arguments := append([]string(nil), binding.Args...)
	arguments = append(arguments, "--profile", profilePath, "--phase", phase, "--out", out)
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, binding.Path, arguments...)
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("%s calibration timed out", phase)
	}
	if err != nil {
		return fmt.Errorf("%s calibration failed: %w: %s", phase, err, strings.TrimSpace(string(output)))
	}
	if len(bytes.TrimSpace(output)) != 0 {
		return fmt.Errorf("%s calibration wrote undeclared stdout", phase)
	}
	return nil
}

func loadCalibration(path, profileSHA, phase string) (campaignv1.CalibrationArtifact, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	artifact, err := campaignv1.DecodeCalibrationArtifact(raw)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	if artifact.ProfileSHA256 != profileSHA || artifact.Observation.Phase != phase {
		return campaignv1.CalibrationArtifact{}, fmt.Errorf("%s calibration binding mismatch", phase)
	}
	return artifact, nil
}

func runMemoryDriver(
	binding commandBinding,
	cgroupRoot string,
) (campaignv1.MemoryObservation, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, binding.Path, binding.Args...)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return campaignv1.MemoryObservation{}, nil, err
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return campaignv1.MemoryObservation{}, nil, err
	}
	waited := false
	defer func() {
		if !waited {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}()
	observation := campaignv1.MemoryObservation{
		WorkerTLSIDs: []uint64{}, WorkerTIDs: []int{},
		Rounds: []campaignv1.MemoryRound{},
	}
	stage := 0
	var raw bytes.Buffer
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		raw.Write(line)
		raw.WriteByte('\n')
		if !bytes.HasPrefix(line, []byte(memoryEventPrefix)) {
			_ = command.Process.Kill()
			_ = command.Wait()
			return campaignv1.MemoryObservation{}, raw.Bytes(),
				fmt.Errorf("memory driver wrote an undeclared stdout line")
		}
		var event memoryEvent
		if err := strictjson.Decode(
			line[len(memoryEventPrefix):],
			&event,
			strictjson.DefaultLimits(),
		); err != nil {
			_ = command.Process.Kill()
			_ = command.Wait()
			return campaignv1.MemoryObservation{}, raw.Bytes(), err
		}
		switch event.Type {
		case "worker":
			err := recordWorkerEvent(
				&observation,
				stage,
				event,
				func() (cgroupSnapshot, error) {
					return readCgroupTreeSnapshot(cgroupRoot, "/proc")
				},
			)
			if err != nil {
				return campaignv1.MemoryObservation{}, raw.Bytes(),
					err
			}
		case "mixed_operations":
			if stage != 0 || len(observation.WorkerTLSIDs) != 4 {
				return campaignv1.MemoryObservation{}, raw.Bytes(),
					fmt.Errorf("memory mixed operation event order mismatch")
			}
			observation.MixedOperations = event.MixedOperations
			stage = 1
		case "warm":
			if stage != 1 {
				return campaignv1.MemoryObservation{}, raw.Bytes(),
					fmt.Errorf("memory warm event order mismatch")
			}
			snapshot, snapshotErr := readCgroupTreeSnapshot(cgroupRoot, "/proc")
			if snapshotErr != nil {
				return campaignv1.MemoryObservation{}, raw.Bytes(), snapshotErr
			}
			observation.WarmRSSBytes = snapshot.ProcessTreeRSSBytes
			stage = 2
		case "round":
			if stage != 2 || event.RoundIndex != len(observation.Rounds)+1 {
				return campaignv1.MemoryObservation{}, raw.Bytes(),
					fmt.Errorf("memory round event order mismatch")
			}
			snapshot, snapshotErr := readCgroupTreeSnapshot(cgroupRoot, "/proc")
			if snapshotErr != nil {
				return campaignv1.MemoryObservation{}, raw.Bytes(), snapshotErr
			}
			observation.Rounds = append(observation.Rounds, campaignv1.MemoryRound{
				Index: event.RoundIndex, Operations: event.RoundOperations,
				CgroupProcessTreeRSSBytes: snapshot.ProcessTreeRSSBytes,
				CgroupMemoryCurrentBytes:  snapshot.MemoryCurrentBytes,
				CgroupMappingCount:        snapshot.MappingCount,
			})
		case "post_trim":
			if stage != 2 || len(observation.Rounds) != 20 {
				return campaignv1.MemoryObservation{}, raw.Bytes(),
					fmt.Errorf("memory trim event order mismatch")
			}
			snapshot, snapshotErr := readCgroupTreeSnapshot(cgroupRoot, "/proc")
			if snapshotErr != nil {
				return campaignv1.MemoryObservation{}, raw.Bytes(), snapshotErr
			}
			observation.ZeroAfterTrim = event.ZeroAfterTrim
			observation.PostTrimRSSBytes = snapshot.ProcessTreeRSSBytes
			observation.PostTrimMappingCount = snapshot.MappingCount
			stage = 3
		default:
			return campaignv1.MemoryObservation{}, raw.Bytes(),
				fmt.Errorf("unknown memory driver event %q", event.Type)
		}
	}
	if err := scanner.Err(); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		return campaignv1.MemoryObservation{}, raw.Bytes(), err
	}
	waitErr := command.Wait()
	waited = true
	if ctx.Err() != nil {
		return campaignv1.MemoryObservation{}, raw.Bytes(), fmt.Errorf("memory driver timed out")
	}
	if waitErr != nil || stage != 3 {
		return campaignv1.MemoryObservation{}, raw.Bytes(), fmt.Errorf(
			"memory driver failed or omitted implementation events: %v: %s",
			waitErr,
			strings.TrimSpace(stderr.String()),
		)
	}
	return observation, raw.Bytes(), nil
}

func recordWorkerEvent(
	observation *campaignv1.MemoryObservation,
	stage int,
	event memoryEvent,
	readSnapshot func() (cgroupSnapshot, error),
) error {
	if stage != 0 || len(observation.WorkerTLSIDs) >= 4 {
		return fmt.Errorf("memory worker event order mismatch")
	}
	if event.WorkerTID <= 0 {
		return fmt.Errorf("memory worker event has an invalid OS thread ID")
	}
	for _, tid := range observation.WorkerTIDs {
		if tid == event.WorkerTID {
			return fmt.Errorf("memory worker OS thread IDs are not distinct")
		}
	}
	observation.WorkerTLSIDs = append(observation.WorkerTLSIDs, event.WorkerTLSID)
	observation.WorkerTIDs = append(observation.WorkerTIDs, event.WorkerTID)
	if len(observation.WorkerTLSIDs) != 4 {
		return nil
	}
	idle, err := readSnapshot()
	if err != nil {
		return err
	}
	threadSet := make(map[int]bool, len(idle.ThreadIDs))
	for _, tid := range idle.ThreadIDs {
		threadSet[tid] = true
	}
	for _, tid := range observation.WorkerTIDs {
		if !threadSet[tid] {
			return fmt.Errorf("reported worker is absent from the cgroup thread set")
		}
	}
	observation.IdleRSSBytes = idle.ProcessTreeRSSBytes
	observation.IdleMappingCount = idle.MappingCount
	return nil
}

func runPairedRow(
	profile campaignv1.Profile,
	plan pairedCommand,
	cgroupRoot string,
	logger *json.Encoder,
) (campaignv1.PairedRow, error) {
	for warmup := 0; warmup < profile.Campaign.Warmups; warmup++ {
		if _, err := runMeasuredCommand(plan.Baseline, cgroupRoot); err != nil {
			return campaignv1.PairedRow{}, err
		}
		if _, err := runMeasuredCommand(plan.Candidate, cgroupRoot); err != nil {
			return campaignv1.PairedRow{}, err
		}
	}
	row := campaignv1.PairedRow{WorkloadID: plan.WorkloadID, Blocks: []campaignv1.PairedBlock{}}
	sequence := 0
	for index := 1; index <= profile.Campaign.PairedBlocks; index++ {
		first := "baseline"
		commands := []struct {
			role    string
			binding commandBinding
		}{{"baseline", plan.Baseline}, {"candidate", plan.Candidate}}
		if index%2 == 0 {
			first = "candidate"
			commands[0], commands[1] = commands[1], commands[0]
		}
		results := map[string]measuredCommand{}
		for _, item := range commands {
			sequence++
			result, err := runMeasuredCommand(item.binding, cgroupRoot)
			if err != nil {
				return campaignv1.PairedRow{}, err
			}
			results[item.role] = result
			if err := logger.Encode(commandLogRecord{
				WorkloadID: plan.WorkloadID, Role: item.role, Sequence: sequence,
				ElapsedNS: result.ElapsedNS, PeakBytes: result.PeakBytes,
				PID: result.PID, Checksum: result.Checksum,
			}); err != nil {
				return campaignv1.PairedRow{}, err
			}
		}
		row.Blocks = append(row.Blocks, campaignv1.PairedBlock{
			Index: index, First: first,
			BaselineValue:     results["baseline"].ElapsedNS,
			CandidateValue:    results["candidate"].ElapsedNS,
			BaselineChecksum:  results["baseline"].Checksum,
			CandidateChecksum: results["candidate"].Checksum,
		})
	}
	return row, nil
}

func runCompilerRSS(
	profile campaignv1.Profile,
	plan pairedCommand,
	cgroupRoot string,
	logger *json.Encoder,
) (campaignv1.CompilerRSSObservation, error) {
	result := campaignv1.CompilerRSSObservation{
		BaselineBytes: []uint64{}, CandidateBytes: []uint64{},
		BaselineProcessIDs: []string{}, CandidateProcessIDs: []string{},
	}
	sequence := 0
	for index := 1; index <= profile.Memory.CompilerFreshProcesses; index++ {
		commands := []struct {
			role    string
			binding commandBinding
		}{{"baseline", plan.Baseline}, {"candidate", plan.Candidate}}
		if index%2 == 0 {
			commands[0], commands[1] = commands[1], commands[0]
		}
		for _, item := range commands {
			sequence++
			measured, err := runMeasuredCommand(item.binding, cgroupRoot)
			if err != nil {
				return campaignv1.CompilerRSSObservation{}, err
			}
			identity := fmt.Sprintf("%s:%d:%d", item.binding.SHA256, measured.PID, sequence)
			if item.role == "baseline" {
				result.BaselineBytes = append(result.BaselineBytes, measured.PeakBytes)
				result.BaselineProcessIDs = append(result.BaselineProcessIDs, identity)
			} else {
				result.CandidateBytes = append(result.CandidateBytes, measured.PeakBytes)
				result.CandidateProcessIDs = append(result.CandidateProcessIDs, identity)
			}
			if err := logger.Encode(commandLogRecord{
				WorkloadID: "compiler_rss", Role: item.role, Sequence: sequence,
				ElapsedNS: measured.ElapsedNS, PeakBytes: measured.PeakBytes,
				PID: measured.PID, Checksum: measured.Checksum,
			}); err != nil {
				return campaignv1.CompilerRSSObservation{}, err
			}
		}
	}
	return result, nil
}

func runMeasuredCommand(binding commandBinding, cgroupRoot string) (measuredCommand, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, binding.Path, binding.Args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	start := time.Now()
	if err := command.Start(); err != nil {
		return measuredCommand{}, err
	}
	result := measuredCommand{PID: command.Process.Pid}
	wait := make(chan error, 1)
	go func() { wait <- command.Wait() }()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	sample := func() error {
		snapshot, err := readCgroupTreeSnapshot(cgroupRoot, "/proc")
		if err != nil {
			return err
		}
		if snapshot.ProcessTreeRSSBytes > result.PeakBytes {
			result.PeakBytes = snapshot.ProcessTreeRSSBytes
		}
		return nil
	}
	if err := sample(); err != nil {
		_ = command.Process.Kill()
		<-wait
		return measuredCommand{}, err
	}
	for {
		select {
		case err := <-wait:
			result.ElapsedNS = uint64(time.Since(start).Nanoseconds())
			if ctx.Err() != nil {
				return measuredCommand{}, fmt.Errorf("campaign command timed out")
			}
			if err != nil {
				return measuredCommand{}, fmt.Errorf(
					"campaign command failed: %w: %s",
					err,
					strings.TrimSpace(stderr.String()),
				)
			}
			checksum, checksumErr := parseChecksum(stdout.Bytes())
			if checksumErr != nil {
				return measuredCommand{}, checksumErr
			}
			result.Checksum = checksum
			if result.ElapsedNS == 0 || result.PeakBytes == 0 {
				return measuredCommand{}, fmt.Errorf("campaign command produced a zero measurement")
			}
			return result, nil
		case <-ticker.C:
			if err := sample(); err != nil {
				_ = command.Process.Kill()
				<-wait
				return measuredCommand{}, err
			}
		case <-ctx.Done():
			_ = command.Process.Kill()
			<-wait
			return measuredCommand{}, fmt.Errorf("campaign command timed out")
		}
	}
}

func parseChecksum(raw []byte) (string, error) {
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], checksumPrefix) {
		return "", fmt.Errorf("campaign command must emit exactly one checksum line")
	}
	checksum := strings.TrimSpace(strings.TrimPrefix(lines[0], checksumPrefix))
	if checksum == "" {
		return "", fmt.Errorf("campaign command checksum is empty")
	}
	return checksum, nil
}

func readCgroupTreeSnapshot(cgroupRoot, procRoot string) (cgroupSnapshot, error) {
	memoryRaw, err := os.ReadFile(filepath.Join(cgroupRoot, "memory.current"))
	if err != nil {
		return cgroupSnapshot{}, err
	}
	memoryCurrent, err := strconv.ParseUint(strings.TrimSpace(string(memoryRaw)), 10, 64)
	if err != nil || memoryCurrent == 0 {
		return cgroupSnapshot{}, fmt.Errorf("cgroup memory.current is not a positive integer")
	}
	processes := map[int]bool{}
	err = filepath.Walk(cgroupRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.IsDir() {
			return nil
		}
		raw, readErr := os.ReadFile(filepath.Join(path, "cgroup.procs"))
		if errors.Is(readErr, os.ErrNotExist) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
		for _, field := range strings.Fields(string(raw)) {
			pid, parseErr := strconv.Atoi(field)
			if parseErr != nil || pid <= 0 {
				return fmt.Errorf("invalid cgroup process ID %q", field)
			}
			processes[pid] = true
		}
		return nil
	})
	if err != nil {
		return cgroupSnapshot{}, err
	}
	if len(processes) == 0 {
		return cgroupSnapshot{}, fmt.Errorf("cgroup process tree is empty")
	}
	pids := make([]int, 0, len(processes))
	for pid := range processes {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	threadSet := map[int]bool{}
	var mappings uint64
	var rssBytes uint64
	for _, pid := range pids {
		raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "maps"))
		if err != nil {
			return cgroupSnapshot{}, err
		}
		count := uint64(bytes.Count(raw, []byte{'\n'}))
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			count++
		}
		if count == 0 || ^uint64(0)-mappings < count {
			return cgroupSnapshot{}, fmt.Errorf("invalid process mapping count for PID %d", pid)
		}
		mappings += count
		smaps, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "smaps_rollup"))
		if err != nil {
			return cgroupSnapshot{}, err
		}
		processRSS, err := parseSmapsRollupRSS(smaps)
		if err != nil || ^uint64(0)-rssBytes < processRSS {
			return cgroupSnapshot{}, fmt.Errorf("invalid process RSS for PID %d", pid)
		}
		rssBytes += processRSS
		tasks, err := os.ReadDir(filepath.Join(procRoot, strconv.Itoa(pid), "task"))
		if err != nil {
			return cgroupSnapshot{}, err
		}
		for _, task := range tasks {
			if !task.IsDir() {
				continue
			}
			tid, err := strconv.Atoi(task.Name())
			if err != nil || tid <= 0 {
				return cgroupSnapshot{}, fmt.Errorf("invalid thread ID for PID %d", pid)
			}
			threadSet[tid] = true
		}
	}
	if rssBytes == 0 || len(threadSet) == 0 {
		return cgroupSnapshot{}, fmt.Errorf("cgroup process tree RSS or thread set is empty")
	}
	tids := make([]int, 0, len(threadSet))
	for tid := range threadSet {
		tids = append(tids, tid)
	}
	sort.Ints(tids)
	return cgroupSnapshot{
		ProcessTreeRSSBytes: rssBytes, MemoryCurrentBytes: memoryCurrent,
		MappingCount: mappings, ProcessIDs: pids, ThreadIDs: tids,
	}, nil
}

func parseSmapsRollupRSS(raw []byte) (uint64, error) {
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "Rss:" && fields[2] == "kB" {
			kilobytes, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil || kilobytes == 0 || kilobytes > ^uint64(0)/1024 {
				return 0, fmt.Errorf("invalid smaps_rollup Rss")
			}
			return kilobytes * 1024, nil
		}
	}
	return 0, fmt.Errorf("smaps_rollup lacks Rss")
}

func requireCurrentCgroupRoot(want string) error {
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return err
	}
	var path string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.HasPrefix(line, "0::/") {
			path = strings.TrimPrefix(line, "0::")
			break
		}
	}
	if path == "" {
		return fmt.Errorf("current process has no cgroup v2 path")
	}
	actual := filepath.Clean(filepath.Join("/sys/fs/cgroup", path))
	want = filepath.Clean(want)
	if actual != want {
		return fmt.Errorf("measurement plan cgroup root = %s, current process root = %s", want, actual)
	}
	return nil
}

func readThermalThrottleCount(cpus []uint32) (uint64, error) {
	var total uint64
	count := 0
	for _, cpu := range cpus {
		pattern := fmt.Sprintf(
			"/sys/devices/system/cpu/cpu%d/thermal_throttle/*_throttle_count",
			cpu,
		)
		paths, err := filepath.Glob(pattern)
		if err != nil {
			return 0, err
		}
		for _, path := range paths {
			raw, err := os.ReadFile(path)
			if err != nil {
				return 0, err
			}
			value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
			if err != nil || ^uint64(0)-total < value {
				return 0, fmt.Errorf("invalid thermal throttle counter")
			}
			total += value
			count++
		}
	}
	if count == 0 {
		return 0, fmt.Errorf("thermal throttle counters are unavailable")
	}
	return total, nil
}

func readCgroupThrottledUSec(root string) (uint64, error) {
	raw, err := os.ReadFile(filepath.Join(root, "cpu.stat"))
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "throttled_usec" {
			return strconv.ParseUint(fields[1], 10, 64)
		}
	}
	return 0, fmt.Errorf("cgroup cpu.stat lacks throttled_usec")
}

func cleanSourceIdentity(root string) (string, string, error) {
	status, err := gitOutput(root, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return "", "", err
	}
	if status != "" {
		return "", "", fmt.Errorf("performance campaign requires a clean source checkout")
	}
	head, err := gitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	index, err := gitOutput(root, "ls-files", "-s")
	if err != nil {
		return "", "", err
	}
	return head, sha256Text(index), nil
}

func gitOutput(root string, args ...string) (string, error) {
	arguments := append([]string{"-C", root}, args...)
	command := exec.Command("git", arguments...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf(
			"git %s: %w: %s",
			strings.Join(args, " "),
			err,
			strings.TrimSpace(stderr.String()),
		)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func sha256Text(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(raw); err != nil {
		return err
	}
	return file.Sync()
}

func absoluteFrom(root, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return filepath.Abs(path)
}

func inside(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil &&
		relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(relative)
}
