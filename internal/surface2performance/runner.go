package surface2performance

import (
	"bufio"
	"context"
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
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"tetra_language/internal/surface2buildmanifest"
	"time"
)

const rawPerformanceSchemaV2 = "tetra.surface2.performance.raw.v2"
const rawSamplerSchemaV1 = "tetra.surface2.performance.sampler.v1"
const rawTerminationNatural = "natural_exit"
const rawTerminationSamplerSIGTERM = "sampler_sigterm"
const rawTerminationSamplerSIGTERMGraceful = "sampler_sigterm_graceful"
const rawPeakRSSMethodCombined = "linux_process_group_procfs_plus_root_wait4_v1"
const rawClockTicksMethodLinuxAuxv = "linux_auxv_at_clktck_v1"
const maxLinuxAuxvBytes = 64 << 10

type rawExecutableIdentity struct {
	RequestedPath string `json:"requested_path"`
	ResolvedPath  string `json:"resolved_path"`
	SHA256        string `json:"sha256"`
	RuntimePath   string `json:"runtime_path"`
	RuntimeSHA256 string `json:"runtime_sha256"`
}

type rawPackageIdentity struct {
	RequestedPath string `json:"requested_path"`
	ResolvedPath  string `json:"resolved_path"`
	Kind          string `json:"kind"`
	SHA256        string `json:"sha256"`
	Bytes         uint64 `json:"bytes"`
	FileCount     uint64 `json:"file_count"`
}

type rawSamplerIdentity struct {
	Schema       string `json:"schema"`
	ResolvedPath string `json:"resolved_path"`
	SHA256       string `json:"sha256"`
}

type rawPerformancePoint struct {
	UnixNano       int64  `json:"unix_nano"`
	ProcessCount   int    `json:"process_count"`
	RSSBytes       uint64 `json:"rss_bytes"`
	PSSBytes       uint64 `json:"pss_bytes,omitempty"`
	UserCPUTicks   uint64 `json:"user_cpu_ticks"`
	SystemCPUTicks uint64 `json:"system_cpu_ticks"`
}

type rawPerformanceEnvironment struct {
	GOOS                string `json:"goos"`
	GOARCH              string `json:"goarch"`
	KernelRelease       string `json:"kernel_release"`
	CPUInfoSHA256       string `json:"cpuinfo_sha256"`
	PageSize            int    `json:"page_size"`
	ClockTicksPerSecond uint64 `json:"clock_ticks_per_second"`
	ClockTicksMethod    string `json:"clock_ticks_method"`
}

type rawPerformanceWorkload struct {
	PairID            string `json:"pair_id"`
	RunIndex          int    `json:"run_index"`
	WorkloadID        string `json:"workload_id"`
	Phase             string `json:"phase"`
	Variant           string `json:"variant"`
	DatasetSHA256     string `json:"dataset_sha256"`
	FontSHA256        string `json:"font_sha256"`
	ActionTraceSHA256 string `json:"action_trace_sha256"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	ReleaseMode       bool   `json:"release_mode"`
}

type rawActionTraceExecution struct {
	SHA256               string                `json:"sha256"`
	StepCount            int                   `json:"step_count"`
	Steps                []actionTraceStep     `json:"steps"`
	CompletedSteps       int                   `json:"completed_steps"`
	Driver               string                `json:"driver"`
	TargetCompletedSteps int                   `json:"target_completed_steps"`
	TargetDriver         string                `json:"target_driver"`
	TargetReceipts       []targetActionReceipt `json:"target_receipts,omitempty"`
}

type rawPerformanceReport struct {
	Schema               string                         `json:"schema"`
	Sampler              rawSamplerIdentity             `json:"sampler"`
	Executable           rawExecutableIdentity          `json:"executable"`
	Package              rawPackageIdentity             `json:"package"`
	BuildManifest        surface2buildmanifest.Manifest `json:"build_manifest"`
	BuildManifestSHA256  string                         `json:"build_manifest_sha256"`
	Args                 []string                       `json:"args"`
	PID                  int                            `json:"pid"`
	ProcessGroupID       int                            `json:"process_group_id"`
	StartedUnixNano      int64                          `json:"started_unix_nano"`
	FinishedUnixNano     int64                          `json:"finished_unix_nano"`
	SampleIntervalMicros uint64                         `json:"sample_interval_micros"`
	WarmupDurationMicros uint64                         `json:"warmup_duration_micros"`
	MaxDurationMicros    uint64                         `json:"max_duration_micros"`
	Samples              []rawPerformancePoint          `json:"samples"`
	PeakRSSBytes         uint64                         `json:"peak_rss_bytes"`
	Wait4PeakRSSBytes    uint64                         `json:"wait4_peak_rss_bytes"`
	PeakRSSMethod        string                         `json:"peak_rss_method"`
	ExitStatus           int                            `json:"exit_status"`
	Termination          string                         `json:"termination"`
	Environment          rawPerformanceEnvironment      `json:"environment"`
	Workload             rawPerformanceWorkload         `json:"workload"`
	ActionTrace          rawActionTraceExecution        `json:"action_trace"`
	PromotionEligible    bool                           `json:"promotion_eligible"`
	Nonclaims            []string                       `json:"nonclaims"`
}

// Run collects raw, non-promotable Linux performance evidence for one exact
// executable. Threshold and comparison verdicts belong to a separate gate.
func Run(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "compare" {
		return runPairedComparison(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "freeze-pairs" {
		return runFreezePairedManifest(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "soak" {
		return runSoakValidation(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "web-latency" {
		return runWebLatencyValidation(args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("surface-perf-smoke", flag.ContinueOnError)
	flags.SetOutput(stderr)
	executable := flags.String("executable", "", "exact Linux executable to measure")
	packagePath := flags.String("package", "", "exact release package file or directory to hash and size")
	buildManifest := flags.String("build-manifest", "", "compiler/build-tool manifest binding release mode to the exact executable SHA-256")
	out := flags.String("out", "", "atomic raw evidence JSON output")
	interval := flags.Duration("interval", 10*time.Millisecond, "live /proc sampling interval")
	warmupDuration := flags.Duration("warmup-duration", 0, "delay raw sampling until a long-lived workload reaches idle steady state")
	maxDuration := flags.Duration("max-duration", 30*time.Second, "fail-closed workload timeout")
	stopAfterDuration := flags.Bool("stop-after-duration", false, "sample a long-lived workload for max-duration, then stop it with sampler-owned SIGTERM")
	pairID := flags.String("pair-id", "", "stable paired-run identity")
	runIndex := flags.Int("run-index", 0, "paired run index starting at 1")
	workloadID := flags.String("workload-id", "", "identical workload identity across variants")
	phase := flags.String("phase", "", "measurement phase: idle, startup, interaction, or soak")
	variant := flags.String("variant", "", "surface or electron")
	datasetSHA := flags.String("dataset-sha256", "", "exact workload dataset SHA-256")
	fontSHA := flags.String("font-sha256", "", "exact canonical font-set SHA-256")
	actionTracePath := flags.String("action-trace", "", "canonical interaction trace JSON")
	width := flags.Int("width", 0, "viewport width in pixels")
	height := flags.Int("height", 0, "viewport height in pixels")
	releaseMode := flags.Bool("release", false, "measure a release-mode artifact")
	flags.Usage = func() {
		fmt.Fprintln(stdout, "usage: surface-perf-smoke --executable FILE --package PATH --build-manifest FILE --out FILE --pair-id ID --run-index N --workload-id ID --phase idle|startup|interaction|soak --variant surface|electron --dataset-sha256 HEX --font-sha256 HEX --action-trace FILE --width PX --height PX [--release] [--warmup-duration DURATION] [--stop-after-duration] [-- ARGS...]")
		fmt.Fprintln(stdout, "collects raw isolated-process-group Linux RSS, PSS, CPU-tick, executable-hash, and root wait4 evidence; it makes no promotion claim")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*executable) == "" || strings.TrimSpace(*packagePath) == "" || strings.TrimSpace(*buildManifest) == "" || strings.TrimSpace(*out) == "" || strings.TrimSpace(*actionTracePath) == "" || *interval < time.Millisecond || *interval > time.Second || *warmupDuration < 0 || *warmupDuration > 10*time.Minute || *maxDuration < time.Second || *maxDuration > time.Hour || *warmupDuration+*maxDuration > time.Hour || *maxDuration / *interval > 500000 {
		flags.Usage()
		return 2
	}
	actionTrace, actionTraceSHA, err := readCanonicalActionTrace(*actionTracePath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	workload := rawPerformanceWorkload{PairID: *pairID, RunIndex: *runIndex, WorkloadID: *workloadID, Phase: *phase, Variant: *variant,
		DatasetSHA256: *datasetSHA, FontSHA256: *fontSHA, ActionTraceSHA256: actionTraceSHA, Width: *width, Height: *height, ReleaseMode: *releaseMode}
	if actionTrace.WorkloadID != workload.WorkloadID || !validRawWorkload(workload) {
		flags.Usage()
		return 2
	}
	report, err := collectRawPerformance(*executable, *packagePath, *buildManifest, flags.Args(), *interval, *warmupDuration, *maxDuration, *stopAfterDuration, workload, actionTrace)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := validateRawPerformanceReport(report); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeRawPerformanceAtomic(*out, append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %d raw Surface 2 performance samples for PID %d to %s\n", len(report.Samples), report.PID, *out)
	return 0
}

func collectRawPerformance(executable, packagePath, buildManifestPath string, args []string, interval, warmupDuration, maxDuration time.Duration, stopAfterDuration bool, workload rawPerformanceWorkload, actionTrace actionTrace) (rawPerformanceReport, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return rawPerformanceReport{}, errors.New("raw Surface 2 performance sampling currently requires linux-x64 procfs")
	}
	sampler, err := currentRawSamplerIdentity()
	if err != nil {
		return rawPerformanceReport{}, fmt.Errorf("identify performance sampler: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return rawPerformanceReport{}, fmt.Errorf("resolve executable: %w", err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return rawPerformanceReport{}, fmt.Errorf("absolute executable path: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return rawPerformanceReport{}, fmt.Errorf("executable %s is not an executable regular file", resolved)
	}
	requestedSHA, err := sha256File(resolved)
	if err != nil {
		return rawPerformanceReport{}, err
	}
	packageIdentity, err := identifyRawPackage(packagePath)
	if err != nil {
		return rawPerformanceReport{}, fmt.Errorf("identify release package: %w", err)
	}
	executableIdentity := rawExecutableIdentity{RequestedPath: executable, ResolvedPath: resolved}
	if !executableBelongsToPackage(executableIdentity, packageIdentity) {
		return rawPerformanceReport{}, errors.New("measured executable is outside the hashed release package")
	}
	var verifiedManifest surface2buildmanifest.VerifiedManifest
	if workload.Variant == "electron" {
		verifiedManifest, err = surface2buildmanifest.ReadAndVerifyElectron(buildManifestPath, resolved)
	} else {
		verifiedManifest, err = surface2buildmanifest.ReadAndVerifySurfaceLinux(buildManifestPath, resolved)
	}
	if err != nil {
		return rawPerformanceReport{}, err
	}
	buildManifestSHA, err := canonicalBuildManifestSHA(verifiedManifest.Manifest)
	if err != nil {
		return rawPerformanceReport{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), warmupDuration+maxDuration)
	defer cancel()
	cmd := exec.Command(resolved, args...)
	if err := configureIsolatedProcessGroup(cmd); err != nil {
		return rawPerformanceReport{}, err
	}
	var targetAckPath string
	var actionCommandRead *os.File
	var actionCommandWrite *os.File
	var actionReceiptRead *os.File
	var actionReceiptWrite *os.File
	if requiresTargetReady(workload.Phase) {
		targetAckDir, err := os.MkdirTemp("", "tetra-surface2-action-ack-")
		if err != nil {
			return rawPerformanceReport{}, err
		}
		defer os.RemoveAll(targetAckDir)
		targetAckPath = filepath.Join(targetAckDir, "target-ready.json")
		cmd.Env = targetActionAckEnvironment(targetAckPath, workload.ActionTraceSHA256, workload.WorkloadID)
	} else if workload.Phase == "interaction" {
		if warmupDuration != 0 || stopAfterDuration {
			return rawPerformanceReport{}, errors.New("interactive action trace requires zero warmup and natural target completion")
		}
		if err := validateInteractiveActionTraceLifecycle(actionTrace); err != nil {
			return rawPerformanceReport{}, err
		}
		actionCommandRead, actionCommandWrite, err = os.Pipe()
		if err != nil {
			return rawPerformanceReport{}, fmt.Errorf("create interactive action command pipe: %w", err)
		}
		actionReceiptRead, actionReceiptWrite, err = os.Pipe()
		if err != nil {
			actionCommandRead.Close()
			actionCommandWrite.Close()
			return rawPerformanceReport{}, fmt.Errorf("create interactive action receipt pipe: %w", err)
		}
		defer actionCommandRead.Close()
		defer actionCommandWrite.Close()
		defer actionReceiptRead.Close()
		defer actionReceiptWrite.Close()
		cmd.ExtraFiles = []*os.File{actionCommandRead, actionReceiptWrite}
		cmd.Env = targetActionChannelEnvironment(3, 4, workload.ActionTraceSHA256, workload.WorkloadID)
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	started := time.Now()
	if err := cmd.Start(); err != nil {
		return rawPerformanceReport{}, fmt.Errorf("start measured executable: %w", err)
	}
	if workload.Phase == "interaction" {
		actionCommandRead.Close()
		actionReceiptWrite.Close()
	}
	pid := cmd.Process.Pid
	processGroupID, groupErr := isolatedProcessGroupID(pid)
	if groupErr != nil || processGroupID != pid {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return rawPerformanceReport{}, errors.New("measured executable did not enter an isolated process group")
	}
	runtimePath, runtimeSHA, err := bindRuntimeExecutable(ctx, pid, info)
	if err != nil {
		killProcessGroup(pid)
		_ = cmd.Wait()
		return rawPerformanceReport{}, fmt.Errorf("bind runtime executable: %w", err)
	}
	if runtimeSHA != requestedSHA {
		killProcessGroup(pid)
		_ = cmd.Wait()
		return rawPerformanceReport{}, errors.New("runtime executable SHA-256 differs from the pre-launch executable identity")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	type interactiveActionResult struct {
		ack targetActionAcknowledgement
		err error
	}
	var actionResults chan interactiveActionResult
	if warmupDuration > 0 {
		warmup := time.NewTimer(warmupDuration)
		select {
		case waitErr := <-done:
			warmup.Stop()
			if waitErr == nil {
				return rawPerformanceReport{}, errors.New("measured executable exited before warmup completed")
			}
			return rawPerformanceReport{}, fmt.Errorf("measured executable failed during warmup: %w", waitErr)
		case <-warmup.C:
		}
	}
	var targetAck *targetActionAcknowledgement
	if requiresTargetReady(workload.Phase) {
		ack, ackErr := readTargetActionAcknowledgement(targetAckPath, actionTrace, workload.ActionTraceSHA256)
		if ackErr != nil {
			killProcessGroup(pid)
			<-done
			return rawPerformanceReport{}, fmt.Errorf("target action acknowledgement: %w", ackErr)
		}
		targetAck = &ack
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	points := make([]rawPerformancePoint, 0, 128)
	processes := processGroupTracker{last: make(map[processTickIdentity]processTicks)}
	sample := func() {
		rss, pss, user, system, count, ok := processes.sample(pid, pid)
		if !ok || rss == 0 {
			return
		}
		startActions := workload.Phase == "interaction" && len(points) == 0
		points = append(points, rawPerformancePoint{UnixNano: time.Now().UnixNano(), ProcessCount: count, RSSBytes: rss, PSSBytes: pss, UserCPUTicks: user, SystemCPUTicks: system})
		// A short trace can close the target before the sampler sees it.
		// Record one live sample before sending the first action.
		if startActions {
			actionResults = make(chan interactiveActionResult, 1)
			go func(results chan<- interactiveActionResult) {
				ack, driveErr := driveInteractiveActionTrace(actionCommandWrite, actionReceiptRead, actionTrace, workload.ActionTraceSHA256)
				actionCommandWrite.Close()
				actionReceiptRead.Close()
				results <- interactiveActionResult{ack: ack, err: driveErr}
			}(actionResults)
		}
	}
	sample()
	termination := rawTerminationNatural
sampling:
	for {
		select {
		case actionResult := <-actionResults:
			if actionResult.err != nil {
				killProcessGroup(pid)
				<-done
				return rawPerformanceReport{}, fmt.Errorf("interactive target action channel: %w", actionResult.err)
			}
			targetAck = &actionResult.ack
			actionResults = nil
		case waitErr := <-done:
			if waitErr != nil {
				return rawPerformanceReport{}, fmt.Errorf("measured executable failed: %w", waitErr)
			}
			break sampling
		case <-ticker.C:
			sample()
		case <-ctx.Done():
			if !stopAfterDuration {
				killProcessGroup(pid)
				<-done
				return rawPerformanceReport{}, fmt.Errorf("measured executable exceeded %s", maxDuration)
			}
			sample()
			if err := terminateProcessGroup(pid); err != nil {
				killProcessGroup(pid)
				<-done
				return rawPerformanceReport{}, fmt.Errorf("stop measured executable with SIGTERM: %w", err)
			}
			select {
			case waitErr := <-done:
				if waitErr == nil && cmd.ProcessState != nil &&
					cmd.ProcessState.Exited() && cmd.ProcessState.ExitCode() == 0 {
					termination = rawTerminationSamplerSIGTERMGraceful
					break sampling
				}
				if !processStateTerminatedBySamplerSignal(cmd.ProcessState) {
					return rawPerformanceReport{}, fmt.Errorf("measured executable did not terminate from sampler SIGTERM: %v", waitErr)
				}
				termination = rawTerminationSamplerSIGTERM
				break sampling
			case <-time.After(2 * time.Second):
				killProcessGroup(pid)
				<-done
				return rawPerformanceReport{}, errors.New("measured executable ignored sampler SIGTERM")
			}
		}
	}
	if len(points) == 0 {
		return rawPerformanceReport{}, errors.New("measured process exited before a live RSS sample was observed")
	}
	if actionResults != nil {
		actionResult := <-actionResults
		if actionResult.err != nil {
			return rawPerformanceReport{}, fmt.Errorf("interactive target action channel: %w", actionResult.err)
		}
		targetAck = &actionResult.ack
	}
	finalPackageIdentity, err := identifyRawPackage(packagePath)
	if err != nil {
		return rawPerformanceReport{}, fmt.Errorf("release package changed during measured process: %w", err)
	}
	if finalPackageIdentity != packageIdentity {
		return rawPerformanceReport{}, errors.New("release package changed during measured process")
	}
	wait4Peak := processStateMaxRSSBytes(cmd.ProcessState)
	peak := wait4Peak
	for _, point := range points {
		if point.RSSBytes > peak {
			peak = point.RSSBytes
		}
	}
	traceExecution, err := runnerActionTraceExecution(actionTrace, workload, warmupDuration, stopAfterDuration, targetAck)
	if err != nil {
		return rawPerformanceReport{}, err
	}
	return rawPerformanceReport{
		Schema:     rawPerformanceSchemaV2,
		Sampler:    sampler,
		Executable: rawExecutableIdentity{RequestedPath: executable, ResolvedPath: resolved, SHA256: requestedSHA, RuntimePath: runtimePath, RuntimeSHA256: runtimeSHA},
		Package:    packageIdentity, BuildManifest: verifiedManifest.Manifest, BuildManifestSHA256: buildManifestSHA,
		Args: append([]string(nil), args...), PID: pid, ProcessGroupID: pid, StartedUnixNano: started.UnixNano(), FinishedUnixNano: time.Now().UnixNano(),
		SampleIntervalMicros: uint64(interval / time.Microsecond), WarmupDurationMicros: uint64(warmupDuration / time.Microsecond), MaxDurationMicros: uint64(maxDuration / time.Microsecond), Samples: points, PeakRSSBytes: peak, Wait4PeakRSSBytes: wait4Peak, PeakRSSMethod: rawPeakRSSMethodCombined,
		ExitStatus: cmd.ProcessState.ExitCode(), Termination: termination, Environment: rawPerformanceEnvironment{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, KernelRelease: readTrimmed("/proc/sys/kernel/osrelease"), CPUInfoSHA256: sha256OptionalFile("/proc/cpuinfo"), PageSize: os.Getpagesize(), ClockTicksPerSecond: readClockTicksPerSecond(), ClockTicksMethod: rawClockTicksMethodLinuxAuxv},
		Workload:          workload,
		ActionTrace:       traceExecution,
		PromotionEligible: false,
		Nonclaims:         []string{"allocation counts require runtime metrics channel", "input-to-present and presentation timestamps require canonical trace correlation", "procfs sampling overhead is present and must be measured by the pinned runner", "Electron comparison and threshold verdict require paired pinned-runner samples"},
	}, nil
}

func targetActionAckEnvironment(path, traceSHA, workloadID string) []string {
	const pathKey = "TETRA_SURFACE2_ACTION_ACK_PATH="
	const traceKey = "TETRA_SURFACE2_ACTION_TRACE_SHA256="
	const workloadKey = "TETRA_SURFACE2_WORKLOAD_ID="
	const commandKey = "TETRA_SURFACE2_ACTION_COMMAND_FD="
	const receiptKey = "TETRA_SURFACE2_ACTION_RECEIPT_FD="
	environment := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, pathKey) || strings.HasPrefix(entry, traceKey) || strings.HasPrefix(entry, workloadKey) ||
			strings.HasPrefix(entry, commandKey) || strings.HasPrefix(entry, receiptKey) {
			continue
		}
		environment = append(environment, entry)
	}
	return append(environment, pathKey+path, traceKey+traceSHA, workloadKey+workloadID)
}

func targetActionChannelEnvironment(commandFD, receiptFD int, traceSHA, workloadID string) []string {
	const pathKey = "TETRA_SURFACE2_ACTION_ACK_PATH="
	const traceKey = "TETRA_SURFACE2_ACTION_TRACE_SHA256="
	const workloadKey = "TETRA_SURFACE2_WORKLOAD_ID="
	const commandKey = "TETRA_SURFACE2_ACTION_COMMAND_FD="
	const receiptKey = "TETRA_SURFACE2_ACTION_RECEIPT_FD="
	environment := make([]string, 0, len(os.Environ())+4)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, pathKey) || strings.HasPrefix(entry, traceKey) || strings.HasPrefix(entry, workloadKey) ||
			strings.HasPrefix(entry, commandKey) || strings.HasPrefix(entry, receiptKey) {
			continue
		}
		environment = append(environment, entry)
	}
	return append(environment,
		traceKey+traceSHA,
		workloadKey+workloadID,
		commandKey+strconv.Itoa(commandFD),
		receiptKey+strconv.Itoa(receiptFD),
	)
}

func validateRawPerformanceReport(report rawPerformanceReport) error {
	if report.Schema != rawPerformanceSchemaV2 || report.PromotionEligible {
		return errors.New("raw performance report schema or non-promotion identity is invalid")
	}
	if report.Sampler.Schema != rawSamplerSchemaV1 || !filepath.IsAbs(report.Sampler.ResolvedPath) ||
		filepath.Clean(report.Sampler.ResolvedPath) != report.Sampler.ResolvedPath || !validRawSHA256(report.Sampler.SHA256) {
		return errors.New("raw performance sampler identity is invalid")
	}
	if report.PID <= 0 || report.ProcessGroupID != report.PID || report.StartedUnixNano <= 0 || report.FinishedUnixNano < report.StartedUnixNano ||
		report.SampleIntervalMicros == 0 || report.MaxDurationMicros < 1_000_000 || report.MaxDurationMicros > uint64(time.Hour/time.Microsecond) || len(report.Samples) == 0 ||
		(report.Termination == rawTerminationNatural && report.ExitStatus != 0) ||
		(report.Termination == rawTerminationSamplerSIGTERM && report.ExitStatus != -1) ||
		(report.Termination == rawTerminationSamplerSIGTERMGraceful && report.ExitStatus != 0) ||
		(report.Termination != rawTerminationNatural && report.Termination != rawTerminationSamplerSIGTERM && report.Termination != rawTerminationSamplerSIGTERMGraceful) {
		return errors.New("raw performance process identity is invalid")
	}
	if strings.TrimSpace(report.Executable.RequestedPath) == "" || strings.TrimSpace(report.Executable.ResolvedPath) == "" ||
		strings.TrimSpace(report.Executable.RuntimePath) == "" || !validRawSHA256(report.Executable.SHA256) ||
		!validRawSHA256(report.Executable.RuntimeSHA256) || report.Executable.SHA256 != report.Executable.RuntimeSHA256 {
		return errors.New("raw performance executable identity is invalid")
	}
	if strings.TrimSpace(report.Package.RequestedPath) == "" || strings.TrimSpace(report.Package.ResolvedPath) == "" ||
		(report.Package.Kind != "file" && report.Package.Kind != "directory") || !validRawSHA256(report.Package.SHA256) ||
		report.Package.Bytes == 0 || report.Package.FileCount == 0 || (report.Package.Kind == "file" && report.Package.FileCount != 1) {
		return errors.New("raw performance package identity is invalid")
	}
	if !executableBelongsToPackage(report.Executable, report.Package) {
		return errors.New("raw performance executable is outside the hashed release package")
	}
	manifestSHA, err := canonicalBuildManifestSHA(report.BuildManifest)
	if err != nil || !validRawSHA256(report.BuildManifestSHA256) || manifestSHA != report.BuildManifestSHA256 {
		return errors.New("raw performance embedded build manifest hash mismatch")
	}
	if report.BuildManifest.BinarySHA256 != report.Executable.SHA256 || report.BuildManifest.ReleaseOptimize != report.Workload.ReleaseMode {
		return errors.New("raw performance build manifest identity is invalid")
	}
	if report.Workload.Variant == "electron" {
		if err := surface2buildmanifest.ValidateElectron(report.BuildManifest); err != nil {
			return fmt.Errorf("raw Electron build manifest identity is invalid: %w", err)
		}
	} else if err := surface2buildmanifest.ValidateSurfaceLinux(report.BuildManifest); err != nil {
		return fmt.Errorf("raw Surface build manifest identity is invalid: %w", err)
	}
	if report.PeakRSSBytes == 0 || report.Wait4PeakRSSBytes == 0 || report.PeakRSSBytes < report.Wait4PeakRSSBytes || report.PeakRSSMethod != rawPeakRSSMethodCombined ||
		report.Environment.GOOS != "linux" || report.Environment.GOARCH != "amd64" ||
		strings.TrimSpace(report.Environment.KernelRelease) == "" || !validRawSHA256(report.Environment.CPUInfoSHA256) ||
		report.Environment.PageSize <= 0 || report.Environment.ClockTicksPerSecond == 0 || len(report.Nonclaims) == 0 {
		return errors.New("raw performance environment or peak evidence is invalid")
	}
	if report.Environment.ClockTicksMethod != rawClockTicksMethodLinuxAuxv {
		return errors.New("raw performance clock-tick source is invalid")
	}
	if !validRawWorkload(report.Workload) {
		return errors.New("raw performance workload identity is invalid")
	}
	traceBytes, traceErr := canonicalActionTraceBytes(actionTrace{Schema: actionTraceSchemaV1, WorkloadID: report.Workload.WorkloadID, Steps: report.ActionTrace.Steps})
	if traceErr != nil || report.ActionTrace.SHA256 != report.Workload.ActionTraceSHA256 || report.ActionTrace.SHA256 != shaBytes(traceBytes) ||
		report.ActionTrace.StepCount <= 0 || report.ActionTrace.StepCount != len(report.ActionTrace.Steps) ||
		report.ActionTrace.CompletedSteps < 0 || report.ActionTrace.CompletedSteps > report.ActionTrace.StepCount {
		return errors.New("raw performance action trace execution is invalid")
	}
	if requiresTargetReady(report.Workload.Phase) {
		if report.ActionTrace.CompletedSteps != report.ActionTrace.StepCount || report.ActionTrace.Driver != "runner-process+target-ready-v1" || report.ActionTrace.TargetCompletedSteps != 2 || !validPerformanceIdentity(report.ActionTrace.TargetDriver) || strings.HasPrefix(report.ActionTrace.TargetDriver, "runner-") || (report.Termination != rawTerminationSamplerSIGTERM && report.Termination != rawTerminationSamplerSIGTERMGraceful) {
			return errors.New("raw idle performance action trace is incomplete")
		}
		if report.WarmupDurationMicros < 1_000_000 {
			return errors.New("raw idle performance evidence requires at least one second of explicit warmup")
		}
	} else if report.Workload.Phase == "interaction" {
		if report.WarmupDurationMicros != 0 || report.Termination != rawTerminationNatural || !validRawInteractiveActionExecution(report.ActionTrace) {
			return errors.New("raw interactive performance action trace is incomplete")
		}
	} else if report.ActionTrace.Driver != "runner-process-v1" || report.ActionTrace.TargetCompletedSteps != 0 || report.ActionTrace.TargetDriver != "" {
		return errors.New("raw performance action trace execution is invalid")
	}
	var previousTime int64
	var previousUser, previousSystem uint64
	for index, point := range report.Samples {
		if point.UnixNano < report.StartedUnixNano || point.UnixNano > report.FinishedUnixNano || point.ProcessCount <= 0 || point.RSSBytes == 0 || report.PeakRSSBytes < point.RSSBytes {
			return fmt.Errorf("raw performance sample %d has invalid memory or time evidence: time=%d range=%d..%d rss=%d pss=%d peak=%d",
				index, point.UnixNano, report.StartedUnixNano, report.FinishedUnixNano, point.RSSBytes, point.PSSBytes, report.PeakRSSBytes)
		}
		if point.UserCPUTicks > ^uint64(0)-point.SystemCPUTicks {
			return fmt.Errorf("raw performance sample %d CPU ticks overflow", index)
		}
		if index > 0 && (point.UnixNano < previousTime || point.UserCPUTicks < previousUser || point.SystemCPUTicks < previousSystem) {
			return fmt.Errorf("raw performance sample %d is not monotonic", index)
		}
		previousTime, previousUser, previousSystem = point.UnixNano, point.UserCPUTicks, point.SystemCPUTicks
	}
	return nil
}

func validRawInteractiveActionExecution(execution rawActionTraceExecution) bool {
	if execution.StepCount < 3 || execution.CompletedSteps != execution.StepCount ||
		execution.Driver != "runner-action-channel+target-present-v1" || execution.TargetCompletedSteps != execution.StepCount ||
		!validPerformanceIdentity(execution.TargetDriver) || strings.HasPrefix(execution.TargetDriver, "runner-") ||
		len(execution.TargetReceipts) != execution.StepCount-1 {
		return false
	}
	var previousGeneration uint64
	var previousMonotonicMicros uint64
	for index, receipt := range execution.TargetReceipts {
		step := execution.Steps[index+1]
		wantSequence := index + 2
		if receipt.Sequence != wantSequence || !validActionTraceKind(receipt.Kind) || !validPerformanceIdentity(receipt.Target) ||
			receipt.Sequence != step.Sequence || receipt.Kind != step.Kind || receipt.Target != step.Target ||
			receipt.ValueSHA256 != shaBytes([]byte(step.Value)) || receipt.Generation == 0 || receipt.TargetMonotonicMicros == 0 ||
			receipt.TargetMonotonicMicros <= previousMonotonicMicros {
			return false
		}
		if index == 0 {
			if receipt.Kind != "wait-ready" || receipt.Completion != "ready" || receipt.Generation <= previousGeneration {
				return false
			}
		} else if index == len(execution.TargetReceipts)-1 {
			if receipt.Kind != "close" || receipt.Completion != "closed" || receipt.Generation != previousGeneration {
				return false
			}
		} else if receipt.Kind == "launch" || receipt.Kind == "wait-ready" || receipt.Kind == "wait-idle" || receipt.Kind == "close" ||
			receipt.Completion != "presented" || receipt.Generation <= previousGeneration {
			return false
		}
		previousGeneration = receipt.Generation
		previousMonotonicMicros = receipt.TargetMonotonicMicros
	}
	return true
}

func currentRawSamplerIdentity() (rawSamplerIdentity, error) {
	path, err := os.Executable()
	if err != nil {
		return rawSamplerIdentity{}, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return rawSamplerIdentity{}, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return rawSamplerIdentity{}, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return rawSamplerIdentity{}, fmt.Errorf("sampler %s is not a regular file", path)
	}
	hash, err := sha256File(path)
	if err != nil {
		return rawSamplerIdentity{}, err
	}
	return rawSamplerIdentity{Schema: rawSamplerSchemaV1, ResolvedPath: path, SHA256: hash}, nil
}

func canonicalBuildManifestSHA(manifest surface2buildmanifest.Manifest) (string, error) {
	raw, err := surface2buildmanifest.Marshal(manifest)
	if err != nil {
		return "", err
	}
	return shaBytes(raw), nil
}

func executableBelongsToPackage(executable rawExecutableIdentity, packageIdentity rawPackageIdentity) bool {
	executablePath := filepath.Clean(executable.ResolvedPath)
	packagePath := filepath.Clean(packageIdentity.ResolvedPath)
	if !filepath.IsAbs(executablePath) || !filepath.IsAbs(packagePath) {
		return false
	}
	if packageIdentity.Kind == "file" {
		return executablePath == packagePath
	}
	if packageIdentity.Kind != "directory" {
		return false
	}
	relative, err := filepath.Rel(packagePath, executablePath)
	return err == nil && relative != "." && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func readClockTicksPerSecond() uint64 {
	if runtime.GOOS != "linux" || (strconv.IntSize != 32 && strconv.IntSize != 64) {
		return 0
	}
	file, err := os.Open("/proc/self/auxv")
	if err != nil {
		return 0
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxLinuxAuxvBytes+1))
	if err != nil {
		return 0
	}
	return parseLinuxAuxvClockTicks(raw, strconv.IntSize/8)
}

func parseLinuxAuxvClockTicks(raw []byte, wordBytes int) uint64 {
	const atClockTicks = 17
	entryBytes := wordBytes * 2
	if len(raw) == 0 || len(raw) > maxLinuxAuxvBytes || (wordBytes != 4 && wordBytes != 8) || len(raw)%entryBytes != 0 {
		return 0
	}
	readWord := func(value []byte) uint64 {
		if wordBytes == 4 {
			return uint64(binary.LittleEndian.Uint32(value))
		}
		return binary.LittleEndian.Uint64(value)
	}
	var clockTicks uint64
	for offset := 0; offset < len(raw); offset += entryBytes {
		kind := readWord(raw[offset : offset+wordBytes])
		value := readWord(raw[offset+wordBytes : offset+entryBytes])
		if kind == 0 {
			if value != 0 || offset+entryBytes != len(raw) {
				return 0
			}
			return clockTicks
		}
		if kind != atClockTicks {
			continue
		}
		if value == 0 || value > 1_000_000 || (clockTicks != 0 && clockTicks != value) {
			return 0
		}
		clockTicks = value
	}
	return 0
}

func identifyRawPackage(requested string) (rawPackageIdentity, error) {
	if strings.TrimSpace(requested) == "" {
		return rawPackageIdentity{}, errors.New("package path is empty")
	}
	resolved, err := filepath.EvalSymlinks(requested)
	if err != nil {
		return rawPackageIdentity{}, err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return rawPackageIdentity{}, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return rawPackageIdentity{}, err
	}
	identity := rawPackageIdentity{RequestedPath: requested, ResolvedPath: resolved}
	if info.Mode().IsRegular() {
		identity.Kind, identity.Bytes, identity.FileCount = "file", uint64(info.Size()), 1
		if info.Size() <= 0 {
			return rawPackageIdentity{}, errors.New("package file is empty")
		}
		identity.SHA256, err = sha256File(resolved)
		return identity, err
	}
	if !info.IsDir() {
		return rawPackageIdentity{}, errors.New("package is neither a regular file nor directory")
	}
	identity.Kind = "directory"
	h := sha256.New()
	_, _ = io.WriteString(h, "tetra.surface2.package-tree.v1\x00")
	err = filepath.WalkDir(resolved, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == resolved {
			return nil
		}
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if entryInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("package tree contains symlink %s", path)
		}
		if entryInfo.IsDir() {
			return nil
		}
		if !entryInfo.Mode().IsRegular() {
			return fmt.Errorf("package tree contains non-regular file %s", path)
		}
		if identity.FileCount >= 1_000_000 || entryInfo.Size() < 0 || uint64(entryInfo.Size()) > ^uint64(0)-identity.Bytes {
			return errors.New("package tree size or file count overflow")
		}
		rel, err := filepath.Rel(resolved, path)
		if err != nil {
			return err
		}
		contentSHA, err := sha256File(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%d:%s:%o:%d:%s\x00", len(filepath.ToSlash(rel)), filepath.ToSlash(rel), entryInfo.Mode().Perm(), entryInfo.Size(), contentSHA)
		identity.Bytes += uint64(entryInfo.Size())
		identity.FileCount++
		return nil
	})
	if err != nil {
		return rawPackageIdentity{}, err
	}
	if identity.Bytes == 0 || identity.FileCount == 0 {
		return rawPackageIdentity{}, errors.New("package directory has no non-empty regular payload")
	}
	identity.SHA256 = hex.EncodeToString(h.Sum(nil))
	return identity, nil
}

func validRawWorkload(workload rawPerformanceWorkload) bool {
	validID := func(value string) bool {
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 160 || strings.Contains(value, "..") {
			return false
		}
		for _, ch := range value {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune("._:-", ch)) {
				return false
			}
		}
		return true
	}
	validPhase := workload.Phase == "idle" || workload.Phase == "startup" || workload.Phase == "interaction" || workload.Phase == "soak"
	return validID(workload.PairID) && validID(workload.WorkloadID) && validPhase && workload.RunIndex >= 1 && workload.RunIndex <= 1000 &&
		(workload.Variant == "surface" || workload.Variant == "electron") && validRawSHA256(workload.DatasetSHA256) &&
		validRawSHA256(workload.FontSHA256) && validRawSHA256(workload.ActionTraceSHA256) && workload.Width >= 1 && workload.Width <= 8192 && workload.Height >= 1 &&
		workload.Height <= 8192 && workload.ReleaseMode
}

func validRawSHA256(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func readProcessCPUTicks(pid int) (uint64, uint64, bool) {
	_, user, system, _, ok := readProcessStatIdentity(pid)
	return user, system, ok
}

type processTickIdentity struct {
	pid       int
	startTime uint64
}

type processTicks struct {
	user   uint64
	system uint64
}

type processGroupTracker struct {
	last          map[processTickIdentity]processTicks
	retiredUser   uint64
	retiredSystem uint64
}

type processGroupObservation struct {
	identity processTickIdentity
	user     uint64
	system   uint64
	rss      uint64
	pss      uint64
	rssOK    bool
}

func (tracker *processGroupTracker) sample(processGroupID, rootPID int) (uint64, uint64, uint64, uint64, int, bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil || len(entries) > 32768 {
		return 0, 0, 0, 0, 0, false
	}
	observations := make([]processGroupObservation, 0, 16)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		group, user, system, startTime, ok := readProcessStatIdentity(pid)
		if !ok || group != processGroupID {
			continue
		}
		identity := processTickIdentity{pid: pid, startTime: startTime}
		memberRSS, rssOK := readProcessRSSBytes(pid)
		memberPSS := uint64(0)
		if rssOK && memberRSS > 0 {
			memberPSS = readProcessPSSBytes(pid)
		}
		observations = append(observations, processGroupObservation{
			identity: identity, user: user, system: system, rss: memberRSS, pss: memberPSS, rssOK: rssOK && memberRSS > 0,
		})
	}
	return tracker.accumulateObservations(rootPID, observations)
}

func (tracker *processGroupTracker) accumulateObservations(rootPID int, observations []processGroupObservation) (uint64, uint64, uint64, uint64, int, bool) {
	current := make(map[processTickIdentity]processTicks, len(observations))
	var rss, pss, currentUser, currentSystem uint64
	count := 0
	rootSeen := false
	for _, observation := range observations {
		if observation.identity.pid <= 0 || observation.identity.startTime == 0 {
			return 0, 0, 0, 0, 0, false
		}
		if _, duplicate := current[observation.identity]; duplicate || currentUser > ^uint64(0)-observation.user || currentSystem > ^uint64(0)-observation.system {
			return 0, 0, 0, 0, 0, false
		}
		current[observation.identity] = processTicks{user: observation.user, system: observation.system}
		currentUser += observation.user
		currentSystem += observation.system
		if observation.identity.pid == rootPID {
			rootSeen = true
		}
		if !observation.rssOK {
			continue
		}
		if observation.rss == 0 || rss > ^uint64(0)-observation.rss || pss > ^uint64(0)-observation.pss {
			return 0, 0, 0, 0, 0, false
		}
		rss += observation.rss
		pss += observation.pss
		count++
	}
	for identity, ticks := range tracker.last {
		if _, live := current[identity]; live {
			continue
		}
		if tracker.retiredUser > ^uint64(0)-ticks.user || tracker.retiredSystem > ^uint64(0)-ticks.system {
			return 0, 0, 0, 0, 0, false
		}
		tracker.retiredUser += ticks.user
		tracker.retiredSystem += ticks.system
	}
	tracker.last = current
	if currentUser > ^uint64(0)-tracker.retiredUser || currentSystem > ^uint64(0)-tracker.retiredSystem {
		return 0, 0, 0, 0, 0, false
	}
	return rss, pss, tracker.retiredUser + currentUser, tracker.retiredSystem + currentSystem, count, rootSeen && count > 0
}

func readProcessStatIdentity(pid int) (int, uint64, uint64, uint64, bool) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, 0, 0, 0, false
	}
	close := strings.LastIndexByte(string(raw), ')')
	if close < 0 {
		return 0, 0, 0, 0, false
	}
	fields := strings.Fields(string(raw[close+1:]))
	if len(fields) <= 19 {
		return 0, 0, 0, 0, false
	}
	group, errGroup := strconv.Atoi(fields[2])
	user, errUser := strconv.ParseUint(fields[11], 10, 64)
	system, errSystem := strconv.ParseUint(fields[12], 10, 64)
	startTime, errStart := strconv.ParseUint(fields[19], 10, 64)
	return group, user, system, startTime, errGroup == nil && errUser == nil && errSystem == nil && errStart == nil && group > 0 && startTime > 0
}

func readProcessRSSBytes(pid int) (uint64, bool) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "VmRSS:" {
			kb, err := strconv.ParseUint(fields[1], 10, 64)
			return kb * 1024, err == nil
		}
	}
	return 0, false
}

func readProcessPSSBytes(pid int) uint64 {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", pid))
	if err != nil || len(raw) == 0 {
		return 0
	}
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "Pss:" {
			kb, _ := strconv.ParseUint(fields[1], 10, 64)
			return kb * 1024
		}
	}
	return 0
}

func bindRuntimeExecutable(
	ctx context.Context, pid int, requested os.FileInfo,
) (path, sha string, err error) {
	sampler, err := os.Stat("/proc/self/exe")
	if err != nil {
		return "", "", err
	}
	procExe := fmt.Sprintf("/proc/%d/exe", pid)
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	for {
		file, err := os.Open(procExe)
		if err != nil {
			return "", "", err
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return "", "", err
		}
		if !os.SameFile(info, sampler) || os.SameFile(info, requested) {
			defer file.Close()
			path, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", file.Fd()))
			if err != nil {
				return "", "", err
			}
			sha, err := sha256Reader(file)
			return path, sha, err
		}
		file.Close()
		// Linux closes the Go exec status pipe before publishing the new image.
		// Wait only while procfs still shows the sampler's own executable.
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(time.Millisecond):
		}
	}
}

func sha256File(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open hash input %s: %w", path, err)
	}
	defer file.Close()
	sum, err := sha256Reader(file)
	if err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return sum, nil
}

func sha256Reader(file io.Reader) (string, error) {
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func sha256OptionalFile(path string) string {
	value, _ := sha256File(path)
	return value
}

func readTrimmed(path string) string {
	raw, _ := os.ReadFile(path)
	return strings.TrimSpace(string(raw))
}

func writeRawPerformanceAtomic(path string, raw []byte) (err error) {
	return writeRawPerformanceAtomicAfterParentOpen(path, raw, nil)
}

func writeRawPerformanceAtomicAfterParentOpen(path string, raw []byte, afterParentOpen func() error) (err error) {
	path = filepath.Clean(path)
	if path == "." || path == "" {
		return errors.New("raw performance output path is invalid")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	parent := filepath.Dir(path)
	parentInfo, err := os.Lstat(parent)
	if err != nil {
		return errors.New("performance output parent must be an existing regular directory")
	}
	if parentInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("performance output parent contains a symlink")
	}
	if !parentInfo.IsDir() {
		return errors.New("performance output parent must be an existing regular directory")
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return err
	}
	if filepath.Clean(resolvedParent) != filepath.Clean(parent) {
		return errors.New("performance output parent contains a symlink")
	}
	directory, err := os.Open(parent)
	if err != nil {
		return fmt.Errorf("open performance output directory: %w", err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil || !directoryInfo.IsDir() || !os.SameFile(parentInfo, directoryInfo) {
		return errors.New("performance output parent changed during publication")
	}
	if afterParentOpen != nil {
		if err := afterParentOpen(); err != nil {
			return err
		}
	}
	parentStable := func() bool {
		current, statErr := os.Lstat(parent)
		return statErr == nil && current.Mode()&os.ModeSymlink == 0 && current.IsDir() && os.SameFile(directoryInfo, current)
	}
	if !parentStable() {
		return errors.New("performance output parent changed during publication")
	}
	fdParent := fmt.Sprintf("/proc/self/fd/%d", directory.Fd())
	temporary, err := os.CreateTemp(fdParent, ".surface2-performance-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}()
	if err = temporary.Chmod(0o644); err != nil {
		return err
	}
	if _, err = temporary.Write(raw); err != nil {
		return err
	}
	if err = temporary.Sync(); err != nil {
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	publishedPath := filepath.Join(fdParent, filepath.Base(path))
	if err = os.Link(temporaryPath, publishedPath); err != nil {
		return fmt.Errorf("publish immutable performance output: %w", err)
	}
	if !parentStable() {
		_ = os.Remove(publishedPath)
		_ = directory.Sync()
		return errors.New("performance output parent changed during publication")
	}
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("sync performance output directory: %w", err)
	}
	return nil
}
