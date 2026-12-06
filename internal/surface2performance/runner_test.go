package surface2performance

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/internal/surface2buildmanifest"
)

func TestParseLinuxAuxvClockTicksIsBoundedAndFailClosed(t *testing.T) {
	entry := func(kind, value uint64) []byte {
		var raw [16]byte
		binary.LittleEndian.PutUint64(raw[0:8], kind)
		binary.LittleEndian.PutUint64(raw[8:16], value)
		return raw[:]
	}
	raw := append(entry(6, 4096), entry(17, 100)...)
	raw = append(raw, entry(0, 0)...)
	if got := parseLinuxAuxvClockTicks(raw, 8); got != 100 {
		t.Fatalf("AT_CLKTCK = %d, want 100", got)
	}
	if got := parseLinuxAuxvClockTicks(raw[:len(raw)-1], 8); got != 0 {
		t.Fatalf("truncated auxv yielded %d", got)
	}
	conflict := append(append([]byte(nil), raw[:16]...), entry(17, 250)...)
	conflict = append(conflict, entry(17, 100)...)
	conflict = append(conflict, entry(0, 0)...)
	if got := parseLinuxAuxvClockTicks(conflict, 8); got != 0 {
		t.Fatalf("conflicting AT_CLKTCK yielded %d", got)
	}
	if got := parseLinuxAuxvClockTicks(make([]byte, (maxLinuxAuxvBytes/16+1)*16), 8); got != 0 {
		t.Fatalf("oversized auxv yielded %d", got)
	}
}

func writeTestBuildManifest(t *testing.T, binary string, release bool) string {
	t.Helper()
	unitSHA, err := sha256File(binary)
	if err != nil {
		t.Fatal(err)
	}
	units := []surface2buildmanifest.SourceUnit{{Module: "__entry", SHA256: unitSHA}}
	closureSHA, err := surface2buildmanifest.SourceClosureSHA256(units)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := surface2buildmanifest.Create(binary, binary, "linux-x64", "exe", release, surface2buildmanifest.Provenance{
		CompilerVersion:     "test",
		CompilerPath:        binary,
		SourceClosureSHA256: closureSHA,
		SourceUnits:         units,
		VCS:                 surface2buildmanifest.VCSIdentity{Kind: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := surface2buildmanifest.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "build-manifest.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeTestActionTrace(t *testing.T) string {
	return writeTestActionTraceWithIdle(t, "3000ms")
}

func writeTestActionTraceWithIdle(t *testing.T, duration string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "action-trace.json")
	raw := strings.Replace(canonicalIdleTrace, "3000ms", duration, 1)
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeTestInteractiveActionTrace(t *testing.T) string {
	t.Helper()
	trace := testInteractiveActionTrace()
	raw, err := json.MarshalIndent(trace, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "interactive-action-trace.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testRawBuildManifest(binarySHA string, release bool) surface2buildmanifest.Manifest {
	units := []surface2buildmanifest.SourceUnit{{Module: "__entry", SHA256: strings.Repeat("9", 64)}}
	closureSHA, err := surface2buildmanifest.SourceClosureSHA256(units)
	if err != nil {
		panic(err)
	}
	artifacts := []surface2buildmanifest.OutputArtifact{{Role: "app", File: "app", SHA256: binarySHA, Bytes: 4096}}
	outputSetSHA, err := surface2buildmanifest.OutputSetSHA256(artifacts)
	if err != nil {
		panic(err)
	}
	return surface2buildmanifest.Manifest{
		Schema:              surface2buildmanifest.SchemaV2,
		Target:              "linux-x64",
		Emit:                "exe",
		ReleaseOptimize:     release,
		InputSHA256:         strings.Repeat("9", 64),
		CompilerVersion:     "test",
		CompilerSHA256:      strings.Repeat("7", 64),
		SourceClosureSHA256: closureSHA,
		SourceUnits:         units,
		OutputSetSHA256:     outputSetSHA,
		OutputArtifacts:     artifacts,
		VCS:                 surface2buildmanifest.VCSIdentity{Kind: "git", Commit: strings.Repeat("6", 40), Dirty: false},
		BinarySHA256:        binarySHA,
	}
}

func testRawElectronBuildManifest(binarySHA string) surface2buildmanifest.Manifest {
	manifest := testRawBuildManifest(binarySHA, true)
	manifest.Target = surface2buildmanifest.ElectronLinuxX64Target
	manifest.CompilerVersion = surface2buildmanifest.ElectronProducerVersionV1 + " electron/42.1.0"
	manifest.SourceUnits = []surface2buildmanifest.SourceUnit{{Module: "electron-app/main.js", SHA256: strings.Repeat("9", 64)}}
	closureSHA, err := surface2buildmanifest.SourceClosureSHA256(manifest.SourceUnits)
	if err != nil {
		panic(err)
	}
	manifest.SourceClosureSHA256 = closureSHA
	if err := surface2buildmanifest.ValidateElectron(manifest); err != nil {
		panic(err)
	}
	return manifest
}

func TestSurfacePerfSmokeCollectsPIDAndExecutableBoundRawSamples(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Surface 2 raw sampler is Linux-only")
	}
	out := filepath.Join(t.TempDir(), "raw-performance.json")
	manifest := writeTestBuildManifest(t, "/bin/sleep", true)
	actionTrace := writeTestActionTrace(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", "/bin/sleep", "--package", "/bin/sleep", "--build-manifest", manifest, "--interval", "5ms", "--out", out,
		"--pair-id", "studio-run-01", "--run-index", "1", "--workload-id", "studio-1280x800",
		"--phase", "startup",
		"--variant", "surface", "--dataset-sha256", strings.Repeat("a", 64),
		"--font-sha256", strings.Repeat("b", 64), "--action-trace", actionTrace, "--width", "1280", "--height", "800", "--release",
		"--", "0.12",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("raw sampler code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var report rawPerformanceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != rawPerformanceSchemaV2 || report.PID <= 0 || report.Executable.SHA256 == "" ||
		report.Executable.RuntimeSHA256 == "" || report.SampleIntervalMicros != 5000 || len(report.Samples) == 0 ||
		report.StartedUnixNano <= 0 || report.FinishedUnixNano < report.StartedUnixNano || report.ExitStatus != 0 ||
		report.Package.Kind != "file" || report.Package.Bytes == 0 || report.Package.FileCount != 1 ||
		report.Environment.ClockTicksPerSecond == 0 || report.Environment.ClockTicksMethod != rawClockTicksMethodLinuxAuxv ||
		report.Termination != "natural_exit" || report.PromotionEligible || len(report.Nonclaims) == 0 {
		t.Fatalf("raw report = %#v", report)
	}
	if report.Sampler.Schema != "tetra.surface2.performance.sampler.v1" || report.Sampler.ResolvedPath == "" || !validRawSHA256(report.Sampler.SHA256) {
		t.Fatalf("raw sampler identity = %#v", report.Sampler)
	}
	if report.Workload.PairID != "studio-run-01" || report.Workload.RunIndex != 1 || report.Workload.Variant != "surface" ||
		report.Workload.ActionTraceSHA256 != shaBytes([]byte(canonicalIdleTrace)) || report.Workload.Width != 1280 || report.Workload.Height != 800 || !report.Workload.ReleaseMode {
		t.Fatalf("raw workload identity = %#v", report.Workload)
	}
	for _, point := range report.Samples {
		if point.UnixNano <= 0 || point.RSSBytes == 0 {
			t.Fatalf("invalid raw point = %#v", point)
		}
	}
}

func TestSurfacePerfSmokeDrivesInteractiveTraceThroughInheritedActionChannel(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Surface 2 raw sampler is Linux-only")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "interactive-raw.json")
	manifest := writeTestBuildManifest(t, executable, true)
	actionTrace := writeTestInteractiveActionTrace(t)
	t.Setenv("TETRA_SURFACE2_TEST_ACTION_TARGET", "1")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", executable, "--package", executable, "--build-manifest", manifest,
		"--interval", "5ms", "--max-duration", "2s", "--out", out,
		"--pair-id", "studio-interaction-01", "--run-index", "1",
		"--workload-id", "studio-1280x800-interaction", "--phase", "interaction", "--variant", "surface",
		"--dataset-sha256", strings.Repeat("a", 64), "--font-sha256", strings.Repeat("b", 64),
		"--action-trace", actionTrace, "--width", "1280", "--height", "800", "--release",
		"--", "-test.run=^TestSurfacePerfInteractiveActionTargetHelper$",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("interactive raw sampler code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var report rawPerformanceReport
	raw, err := os.ReadFile(out)
	if err != nil || json.Unmarshal(raw, &report) != nil {
		t.Fatalf("read interactive raw report: %v raw=%q", err, raw)
	}
	if report.Termination != rawTerminationNatural || report.ActionTrace.CompletedSteps != 5 ||
		report.ActionTrace.TargetCompletedSteps != 5 || report.ActionTrace.Driver != "runner-action-channel+target-present-v1" ||
		report.ActionTrace.TargetDriver != "test-target-action-channel-v1" || len(report.ActionTrace.TargetReceipts) != 4 ||
		report.ActionTrace.TargetReceipts[1].Kind != "key" || report.ActionTrace.TargetReceipts[3].Completion != "closed" {
		t.Fatalf("interactive raw action evidence = %#v", report.ActionTrace)
	}
}

func TestSurfacePerfInteractiveActionTargetHelper(t *testing.T) {
	if os.Getenv("TETRA_SURFACE2_TEST_ACTION_TARGET") != "1" {
		return
	}
	commandFD, err := strconv.Atoi(os.Getenv("TETRA_SURFACE2_ACTION_COMMAND_FD"))
	if err != nil || commandFD != 3 {
		t.Fatalf("interactive command fd = %q: %v", os.Getenv("TETRA_SURFACE2_ACTION_COMMAND_FD"), err)
	}
	receiptFD, err := strconv.Atoi(os.Getenv("TETRA_SURFACE2_ACTION_RECEIPT_FD"))
	if err != nil || receiptFD != 4 {
		t.Fatalf("interactive receipt fd = %q: %v", os.Getenv("TETRA_SURFACE2_ACTION_RECEIPT_FD"), err)
	}
	commands := os.NewFile(uintptr(commandFD), "surface2-action-commands")
	receipts := os.NewFile(uintptr(receiptFD), "surface2-action-receipts")
	if commands == nil || receipts == nil {
		t.Fatal("interactive action channel files are missing")
	}
	defer commands.Close()
	defer receipts.Close()
	if err := writeInteractiveActionReceipt(receipts, targetActionWireReceipt{
		Sequence: 2, Completion: "ready", Generation: 1, TargetMonotonicMicros: 100,
		Driver: "test-target-action-channel-v1",
	}); err != nil {
		t.Fatal(err)
	}
	generation := uint64(1)
	for {
		step, err := readInteractiveActionCommand(commands)
		if err != nil {
			t.Fatal(err)
		}
		completion := "presented"
		if step.Kind == "close" {
			completion = "closed"
		} else {
			generation++
		}
		if err := writeInteractiveActionReceipt(receipts, targetActionWireReceipt{
			Sequence: step.Sequence, Completion: completion, Generation: generation,
			TargetMonotonicMicros: uint64(100 + step.Sequence*10),
		}); err != nil {
			t.Fatal(err)
		}
		if step.Kind == "close" {
			return
		}
	}
}

func TestSurfacePerfSmokeCollectsTimedIdleProcessWithExplicitSamplerTermination(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Surface 2 raw sampler is Linux-only")
	}
	out := filepath.Join(t.TempDir(), "timed-idle.json")
	manifest := writeTestBuildManifest(t, "/usr/bin/bash", true)
	actionTrace := writeTestActionTraceWithIdle(t, "1000ms")
	targetAckScript := `trap 'exit 0' TERM; printf '{\n  "schema": "tetra.surface2.performance.target-action-ack.v1",\n  "action_trace_sha256": "%s",\n  "workload_id": "%s",\n  "completed_steps": 2,\n  "driver": "test-target-v1"\n}\n' "$TETRA_SURFACE2_ACTION_TRACE_SHA256" "$TETRA_SURFACE2_WORKLOAD_ID" > "$TETRA_SURFACE2_ACTION_ACK_PATH"; while true; do sleep 1; done`
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", "/usr/bin/bash", "--package", "/usr/bin/bash", "--build-manifest", manifest, "--interval", "20ms", "--warmup-duration", "1s", "--max-duration", "1s",
		"--stop-after-duration", "--out", out, "--pair-id", "studio-idle-01", "--run-index", "1",
		"--workload-id", "studio-1280x800", "--phase", "idle", "--variant", "surface",
		"--dataset-sha256", strings.Repeat("a", 64), "--font-sha256", strings.Repeat("b", 64), "--action-trace", actionTrace,
		"--width", "1280", "--height", "800", "--release", "--", "-c", targetAckScript,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("timed raw sampler code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var report rawPerformanceReport
	raw, err := os.ReadFile(out)
	if err != nil || json.Unmarshal(raw, &report) != nil {
		t.Fatalf("read timed raw report: %v raw=%q", err, raw)
	}
	if report.Termination != "sampler_sigterm_graceful" || report.ExitStatus != 0 || report.WarmupDurationMicros != 1_000_000 || len(report.Samples) < 10 ||
		report.Wait4PeakRSSBytes == 0 || report.PeakRSSBytes < report.Wait4PeakRSSBytes || report.PeakRSSMethod != rawPeakRSSMethodCombined ||
		report.ActionTrace.StepCount != 3 || report.ActionTrace.CompletedSteps != 3 || report.ActionTrace.Driver != "runner-process+target-ready-v1" ||
		report.ActionTrace.TargetCompletedSteps != 2 || report.ActionTrace.TargetDriver != "test-target-v1" || report.ProcessGroupID != report.PID {
		t.Fatalf("timed raw report = %#v", report)
	}
	maxProcesses := 0
	for _, point := range report.Samples {
		if point.ProcessCount > maxProcesses {
			maxProcesses = point.ProcessCount
		}
	}
	if maxProcesses < 2 {
		t.Fatalf("idle process-tree sample count = %d, want root plus child", maxProcesses)
	}
}

func TestSurfacePerfSmokeRejectsTimedIdleWithoutTargetReadyAcknowledgement(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Surface 2 raw sampler is Linux-only")
	}
	out := filepath.Join(t.TempDir(), "timed-idle.json")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := writeTestBuildManifest(t, "/bin/sleep", true)
	actionTrace := writeTestActionTraceWithIdle(t, "1000ms")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", "/bin/sleep", "--package", "/bin/sleep", "--build-manifest", manifest, "--interval", "20ms", "--warmup-duration", "1s", "--max-duration", "1s",
		"--stop-after-duration", "--out", out, "--pair-id", "studio-idle-no-ready", "--run-index", "1",
		"--workload-id", "studio-1280x800", "--phase", "idle", "--variant", "surface",
		"--dataset-sha256", strings.Repeat("a", 64), "--font-sha256", strings.Repeat("b", 64), "--action-trace", actionTrace,
		"--width", "1280", "--height", "800", "--release", "--", "30",
	}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "target action acknowledgement") {
		t.Fatalf("missing target acknowledgement code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if raw, err := os.ReadFile(out); err != nil || string(raw) != "keep" {
		t.Fatalf("missing target acknowledgement replaced output: %q %v", raw, err)
	}
}

func TestSurfacePerfSmokeRejectsMissingExecutableBeforeReplacingOutput(t *testing.T) {
	out := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := writeTestBuildManifest(t, "/bin/true", true)
	actionTrace := writeTestActionTrace(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--executable", filepath.Join(t.TempDir(), "missing"), "--package", "/bin/true", "--build-manifest", manifest, "--out", out,
		"--pair-id", "pair-1", "--run-index", "1", "--workload-id", "studio-1280x800", "--variant", "surface",
		"--phase", "idle",
		"--dataset-sha256", strings.Repeat("a", 64), "--font-sha256", strings.Repeat("b", 64), "--action-trace", actionTrace,
		"--width", "1280", "--height", "800", "--release"}, &stdout, &stderr)
	if code == 0 || stdout.Len() != 0 {
		t.Fatalf("missing executable code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "keep" {
		t.Fatalf("rejected run replaced output: %q %v", raw, err)
	}
}

func TestSurfacePerfSmokeRefusesSuccessfulOutputReplacement(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Surface 2 raw sampler is Linux-only")
	}
	out := filepath.Join(t.TempDir(), "raw-performance.json")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := writeTestBuildManifest(t, "/bin/sleep", true)
	actionTrace := writeTestActionTrace(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", "/bin/sleep", "--package", "/bin/sleep", "--build-manifest", manifest, "--interval", "5ms", "--out", out,
		"--pair-id", "studio-no-replace", "--run-index", "1", "--workload-id", "studio-1280x800", "--phase", "startup",
		"--variant", "surface", "--dataset-sha256", strings.Repeat("a", 64), "--font-sha256", strings.Repeat("b", 64),
		"--action-trace", actionTrace, "--width", "1280", "--height", "800", "--release", "--", "0.12",
	}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("successful raw capture replaced output stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if raw, err := os.ReadFile(out); err != nil || string(raw) != "keep" {
		t.Fatalf("successful raw capture changed immutable output: %q %v", raw, err)
	}
}

func TestWriteRawPerformanceAtomicRejectsSymlinkedParent(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "evidence-link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(link, "raw.json")
	if err := writeRawPerformanceAtomic(out, []byte("evidence\n")); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlinked output parent was accepted: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(target, "raw.json")); !os.IsNotExist(err) {
		t.Fatalf("symlinked output was published: %v", err)
	}
}

func TestWriteRawPerformanceAtomicDoesNotCreateThroughSymlinkedAncestor(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "evidence-link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(link, "new-evidence-dir", "raw.json")
	if err := writeRawPerformanceAtomic(out, []byte("evidence\n")); err == nil {
		t.Fatal("output through symlinked ancestor was accepted")
	}
	if _, err := os.Lstat(filepath.Join(target, "new-evidence-dir")); !os.IsNotExist(err) {
		t.Fatalf("rejected output created a directory through symlink: %v", err)
	}
}

func TestWriteRawPerformanceAtomicRejectsParentSwapAfterValidation(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "evidence")
	redirect := filepath.Join(root, "redirect")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(redirect, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(parent, "raw.json")
	err := writeRawPerformanceAtomicAfterParentOpen(out, []byte("evidence\n"), func() error {
		if err := os.Rename(parent, parent+"-moved"); err != nil {
			return err
		}
		return os.Symlink(redirect, parent)
	})
	if err == nil || !strings.Contains(err.Error(), "changed during publication") {
		t.Fatalf("swapped output parent was accepted: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(redirect, "raw.json")); !os.IsNotExist(err) {
		t.Fatalf("output was redirected after parent validation: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(parent+"-moved", "raw.json")); !os.IsNotExist(err) {
		t.Fatalf("rejected output was published into detached parent: %v", err)
	}
}

func TestSurfacePerfSmokeRejectsPackageMutationDuringMeasuredProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Surface 2 raw sampler is Linux-only")
	}
	if args := flag.Args(); len(args) == 2 && args[0] == "surface-perf-mutation-child" {
		conn, err := net.DialTimeout("unix", args[1], 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var ack [1]byte
		if _, err := io.ReadFull(conn, ack[:]); err != nil || ack[0] != 1 {
			t.Fatalf("mutation acknowledgement: %v, %v", ack, err)
		}
		// Keep the process live for the sampler's next 10 ms interval.
		time.Sleep(50 * time.Millisecond)
		return
	}
	socket := "@tetra-surface-mutation-" + strconv.Itoa(os.Getpid())
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	root := t.TempDir()
	binary := filepath.Join(root, "app")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	selfBinary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, selfBinary, 0o755); err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(root, "asset.bin")
	if err := os.WriteFile(asset, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := writeTestBuildManifest(t, binary, true)
	actionTrace := writeTestActionTrace(t)
	out := filepath.Join(t.TempDir(), "raw.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	mutation := make(chan error, 1)
	go func() {
		// The measured process stays alive until the asset is changed.
		conn, err := listener.Accept()
		if err != nil {
			mutation <- err
			return
		}
		defer conn.Close()
		if err = os.WriteFile(asset, []byte("after"), 0o644); err == nil {
			_, err = conn.Write([]byte{1})
		}
		mutation <- err
	}()
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", binary, "--package", root, "--build-manifest", manifest,
		"--interval", "10ms", "--out", out, "--pair-id", "mutated-package-1",
		"--run-index", "1", "--workload-id", "studio-1280x800", "--phase", "startup",
		"--variant", "surface", "--dataset-sha256", strings.Repeat("a", 64),
		"--font-sha256", strings.Repeat("b", 64), "--action-trace", actionTrace,
		"--width", "1280", "--height", "800",
		"--release", "--", "-test.run=^TestSurfacePerfSmokeRejectsPackageMutationDuringMeasuredProcess$",
		"--", "surface-perf-mutation-child", listener.Addr().String(),
	}, &stdout, &stderr)
	_ = listener.Close()
	if err := <-mutation; err != nil {
		t.Fatalf("fixture asset mutation: %v; sampler: %s", err, stderr.String())
	}
	if code == 0 || !strings.Contains(stderr.String(), "package changed") {
		t.Fatalf("package mutation code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "keep" {
		t.Fatalf("package mutation replaced output: %q %v", raw, err)
	}
}

func TestSurfacePerfSmokeRequiresBuildManifestForEveryRawRun(t *testing.T) {
	actionTrace := writeTestActionTrace(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--executable", "/bin/true", "--package", "/bin/true", "--out", filepath.Join(t.TempDir(), "raw.json"),
		"--pair-id", "pair-1", "--run-index", "1", "--workload-id", "studio-1280x800", "--variant", "surface",
		"--phase", "startup", "--dataset-sha256", strings.Repeat("a", 64), "--font-sha256", strings.Repeat("b", 64),
		"--action-trace", actionTrace,
		"--width", "1280", "--height", "800",
	}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stdout.String(), "--build-manifest") {
		t.Fatalf("missing manifest code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerfSmokeHelpAdvertisesOnlyRawEvidence(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("help code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "--executable") || !strings.Contains(stdout.String(), "--package") || !strings.Contains(stdout.String(), "--build-manifest") || !strings.Contains(stdout.String(), "--pair-id") || !strings.Contains(stdout.String(), "--stop-after-duration") || !strings.Contains(stdout.String(), "raw") || strings.Contains(stdout.String(), "claim-faster") {
		t.Fatalf("raw harness help = %q", stdout.String())
	}
}

func TestSurfacePerfSmokeRejectsMissingPairIdentity(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--executable", "/bin/true", "--out", filepath.Join(t.TempDir(), "raw.json")}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing pair identity code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestValidateRawPerformanceReportRejectsMutatedIdentityAndSamples(t *testing.T) {
	trace := actionTrace{
		Schema:     actionTraceSchemaV1,
		WorkloadID: "studio",
		Steps: []actionTraceStep{
			{Sequence: 1, Kind: "launch", Target: "studio"},
			{Sequence: 2, Kind: "wait-ready", Target: "studio"},
			{Sequence: 3, Kind: "wait-idle", Target: "studio", Value: "1000ms"},
		},
	}
	traceRaw, err := canonicalActionTraceBytes(trace)
	if err != nil {
		t.Fatal(err)
	}
	traceSHA := shaBytes(traceRaw)
	report := rawPerformanceReport{
		Schema:              rawPerformanceSchemaV2,
		Sampler:             rawSamplerIdentity{Schema: rawSamplerSchemaV1, ResolvedPath: "/runner/surface-perf-smoke", SHA256: strings.Repeat("4", 64)},
		Executable:          rawExecutableIdentity{RequestedPath: "/package/app", ResolvedPath: "/package/app", SHA256: strings.Repeat("a", 64), RuntimePath: "/package/app", RuntimeSHA256: strings.Repeat("a", 64)},
		Package:             rawPackageIdentity{RequestedPath: "/package", ResolvedPath: "/package", Kind: "directory", SHA256: strings.Repeat("f", 64), Bytes: 8192, FileCount: 2},
		BuildManifest:       testRawBuildManifest(strings.Repeat("a", 64), true),
		BuildManifestSHA256: strings.Repeat("8", 64),
		PID:                 7, ProcessGroupID: 7, StartedUnixNano: 10, FinishedUnixNano: 20, SampleIntervalMicros: 10000, MaxDurationMicros: 1_000_000,
		Samples:      []rawPerformancePoint{{UnixNano: 11, ProcessCount: 1, RSSBytes: 4096, PSSBytes: 8192, UserCPUTicks: 1}},
		PeakRSSBytes: 4096, Wait4PeakRSSBytes: 4096, PeakRSSMethod: rawPeakRSSMethodCombined, ExitStatus: 0, Termination: rawTerminationNatural,
		Environment: rawPerformanceEnvironment{GOOS: "linux", GOARCH: "amd64", KernelRelease: "test", CPUInfoSHA256: strings.Repeat("b", 64), PageSize: 4096, ClockTicksPerSecond: 100, ClockTicksMethod: rawClockTicksMethodLinuxAuxv},
		Nonclaims:   []string{"not promotion evidence"},
		Workload: rawPerformanceWorkload{PairID: "pair-1", RunIndex: 1, WorkloadID: "studio", Phase: "startup", Variant: "surface",
			DatasetSHA256: strings.Repeat("d", 64), FontSHA256: strings.Repeat("e", 64), ActionTraceSHA256: traceSHA, Width: 1280, Height: 800, ReleaseMode: true},
		ActionTrace: rawActionTraceExecution{SHA256: traceSHA, StepCount: 3, Steps: trace.Steps, CompletedSteps: 1, Driver: "runner-process-v1"},
	}
	manifestSHA, err := canonicalBuildManifestSHA(report.BuildManifest)
	if err != nil {
		t.Fatal(err)
	}
	report.BuildManifestSHA256 = manifestSHA
	if err := validateRawPerformanceReport(report); err != nil {
		t.Fatalf("valid report rejected: %v", err)
	}
	report.Sampler.SHA256 = "invalid"
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("invalid sampler identity was accepted")
	}
	report.Sampler.SHA256 = strings.Repeat("4", 64)
	report.Environment.ClockTicksMethod = "external-getconf"
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("untrusted clock-tick source was accepted")
	}
	report.Environment.ClockTicksMethod = rawClockTicksMethodLinuxAuxv
	report.Environment.GOARCH = "arm64"
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("non-linux-x64 raw environment was accepted")
	}
	report.Environment.GOARCH = "amd64"
	report.Samples[0].UserCPUTicks = ^uint64(0)
	report.Samples[0].SystemCPUTicks = 1
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("combined CPU tick overflow was accepted")
	}
	report.Samples[0].UserCPUTicks = 1
	report.Samples[0].SystemCPUTicks = 0
	report.ProcessGroupID = report.PID + 1
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("mismatched process-group identity was accepted")
	}
	report.ProcessGroupID = report.PID
	report.Samples[0].ProcessCount = 0
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("zero-member process-tree sample was accepted")
	}
	report.Samples[0].ProcessCount = 1
	report.Workload.Phase = "idle"
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("idle report without a warmup boundary was accepted")
	}
	report.Workload.Phase = "startup"
	report.Executable.RuntimeSHA256 = strings.Repeat("c", 64)
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("runtime executable identity mutation was accepted")
	}
	report.Executable.RuntimeSHA256 = report.Executable.SHA256
	report.Termination = rawTerminationSamplerSIGTERM
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("sampler termination with natural exit status was accepted")
	}
	report.Termination = rawTerminationNatural
	report.Samples[0].RSSBytes = 0
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("zero RSS raw sample was accepted")
	}
}

func TestValidateRawPerformanceReportRejectsEditedInteractivePerActionEvidence(t *testing.T) {
	report := pairedRawReport("interaction-1", 1, "surface", 16<<20, 3)
	trace := testInteractiveActionTrace()
	traceRaw, err := canonicalActionTraceBytes(trace)
	if err != nil {
		t.Fatal(err)
	}
	report.Workload.WorkloadID = trace.WorkloadID
	report.Workload.Phase = "interaction"
	report.Workload.ActionTraceSHA256 = shaBytes(traceRaw)
	report.WarmupDurationMicros = 0
	report.Termination = rawTerminationNatural
	report.ExitStatus = 0
	report.ActionTrace = rawActionTraceExecution{
		SHA256: report.Workload.ActionTraceSHA256, StepCount: len(trace.Steps), Steps: trace.Steps, CompletedSteps: len(trace.Steps),
		Driver: "runner-action-channel+target-present-v1", TargetCompletedSteps: 5,
		TargetDriver: "surface-linux-host-action-channel-v1",
		TargetReceipts: []targetActionReceipt{
			{Sequence: 2, Kind: "wait-ready", Target: "studio", ValueSHA256: shaBytes(nil), Completion: "ready", Generation: 1, TargetMonotonicMicros: 100},
			{Sequence: 3, Kind: "key", Target: "editor", ValueSHA256: shaBytes([]byte("ctrl+p")), Completion: "presented", Generation: 2, TargetMonotonicMicros: 120},
			{Sequence: 4, Kind: "key", Target: "command-palette", ValueSHA256: shaBytes([]byte("escape")), Completion: "presented", Generation: 3, TargetMonotonicMicros: 140},
			{Sequence: 5, Kind: "close", Target: "studio", ValueSHA256: shaBytes(nil), Completion: "closed", Generation: 3, TargetMonotonicMicros: 150},
		},
	}
	if err := validateRawPerformanceReport(report); err != nil {
		t.Fatalf("valid interactive raw report rejected: %v", err)
	}
	cases := map[string]func(*rawPerformanceReport){
		"missing receipt": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.TargetReceipts = candidate.ActionTrace.TargetReceipts[:3]
		},
		"edited value hash": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.TargetReceipts[1].ValueSHA256 = strings.Repeat("0", 64)
		},
		"reordered sequence": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.TargetReceipts[2].Sequence = 3
		},
		"unpresented action": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.TargetReceipts[1].Completion = "ready"
		},
		"generation rollback": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.TargetReceipts[2].Generation = 1
		},
		"runner target driver": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.TargetDriver = "runner-action-channel-v1"
		},
		"edited canonical step": func(candidate *rawPerformanceReport) {
			candidate.ActionTrace.Steps[2].Value = "ctrl+shift+p"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := report
			candidate.ActionTrace.Steps = append([]actionTraceStep(nil), report.ActionTrace.Steps...)
			candidate.ActionTrace.TargetReceipts = append([]targetActionReceipt(nil), report.ActionTrace.TargetReceipts...)
			mutate(&candidate)
			if err := validateRawPerformanceReport(candidate); err == nil {
				t.Fatal("edited interactive per-action evidence was accepted")
			}
		})
	}
}

func TestValidateRawPerformanceReportRejectsExecutableOutsideReleasePackage(t *testing.T) {
	report := pairedRawReport("pair-1", 1, "surface", 32<<20, 1)
	report.Executable.RequestedPath = "/outside/app"
	report.Executable.ResolvedPath = "/outside/app"
	report.Executable.RuntimePath = "/outside/app"
	if err := validateRawPerformanceReport(report); err == nil || !strings.Contains(err.Error(), "package") {
		t.Fatalf("executable outside package was accepted: %v", err)
	}
}

func TestValidateRawPerformanceReportRejectsLegacyRootPIDSchemaV1(t *testing.T) {
	report := pairedRawReport("pair-legacy-v1", 1, "surface", 32<<20, 1)
	report.Schema = "tetra.surface2.performance.raw.v1"
	if err := validateRawPerformanceReport(report); err == nil {
		t.Fatal("legacy root-PID raw.v1 report entered process-group evidence")
	}
}

func TestValidateRawPerformanceReportRejectsEmbeddedBuildManifestHashMismatch(t *testing.T) {
	report := pairedRawReport("pair-1", 1, "surface", 32<<20, 1)
	rawManifest, err := surface2buildmanifest.Marshal(report.BuildManifest)
	if err != nil {
		t.Fatal(err)
	}
	report.BuildManifestSHA256 = shaBytes(rawManifest)
	report.BuildManifest.VCS.Commit = strings.Repeat("5", 40)
	if err := validateRawPerformanceReport(report); err == nil || !strings.Contains(err.Error(), "manifest") {
		t.Fatalf("mutated embedded build manifest was accepted: %v", err)
	}
}

func TestValidateRawPerformanceReportRejectsGenericManifestForElectronVariant(t *testing.T) {
	report := pairedRawReport("pair-1", 1, "electron", 120<<20, 1)
	report.BuildManifest = testRawBuildManifest(report.Executable.SHA256, true)
	manifestSHA, err := canonicalBuildManifestSHA(report.BuildManifest)
	if err != nil {
		t.Fatal(err)
	}
	report.BuildManifestSHA256 = manifestSHA
	if err := validateRawPerformanceReport(report); err == nil || !strings.Contains(err.Error(), "Electron") {
		t.Fatalf("generic Surface manifest entered Electron evidence: %v", err)
	}
}

func TestValidateRawPerformanceReportRejectsElectronManifestForSurfaceVariant(t *testing.T) {
	report := pairedRawReport("pair-1", 1, "surface", 40<<20, 1)
	report.BuildManifest = testRawElectronBuildManifest(report.Executable.SHA256)
	manifestSHA, err := canonicalBuildManifestSHA(report.BuildManifest)
	if err != nil {
		t.Fatal(err)
	}
	report.BuildManifestSHA256 = manifestSHA
	if err := validateRawPerformanceReport(report); err == nil || !strings.Contains(err.Error(), "Surface") {
		t.Fatalf("Electron manifest entered Surface evidence: %v", err)
	}
}

func TestPackageIdentityHashesARegularDirectoryTreeAndRejectsSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app"), []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "assets", "font.bin"), []byte("font"), 0o644); err != nil {
		t.Fatal(err)
	}
	identity, err := identifyRawPackage(root)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Kind != "directory" || identity.Bytes != 10 || identity.FileCount != 2 || !validRawSHA256(identity.SHA256) {
		t.Fatalf("package identity = %#v", identity)
	}
	if err := os.Symlink("app", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := identifyRawPackage(root); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("package symlink was accepted: %v", err)
	}
}
