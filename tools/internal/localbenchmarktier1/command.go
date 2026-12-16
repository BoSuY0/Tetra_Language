package localbenchmarktier1

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"tetra_language/internal/evidencestop"
	"tetra_language/tools/internal/heaptelemetry"
	"tetra_language/tools/internal/localbenchmarktier1/specs"
	"tetra_language/tools/internal/rsstelemetry"
	"time"
)

func Run(opt Options) error {
	return run(opt)
}

func run(opt options) error {
	if opt.Iterations <= 0 {
		return fmt.Errorf("iterations must be positive")
	}
	if err := os.MkdirAll(opt.OutDir, 0o755); err != nil {
		return err
	}
	for _, rel := range []string{"artifacts", "report.json", "summary.md", localRSSBudgetPolicyFile} {
		if err := os.RemoveAll(filepath.Join(opt.OutDir, rel)); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(opt.OutDir, "artifacts", "src"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(opt.OutDir, "artifacts", "bin"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(opt.OutDir, "artifacts", "raw"), 0o755); err != nil {
		return err
	}

	root, err := os.Getwd()
	if err != nil {
		return err
	}
	env := commandEnv(root)
	tetraTool := filepath.Join(opt.OutDir, "artifacts", "bin", "tetra")
	tetraBuildStdout := filepath.Join(
		opt.OutDir,
		"artifacts",
		"raw",
		"tetra_cli_build.stdout.txt",
	)
	tetraBuildStderr := filepath.Join(
		opt.OutDir,
		"artifacts",
		"raw",
		"tetra_cli_build.stderr.txt",
	)
	if _, _, err := runCaptured(
		opt.Timeout,
		[]string{"go", "build", "-o", tetraTool, "./cli/cmd/tetra"},
		env,
		tetraBuildStdout,
		tetraBuildStderr,
	); err != nil {
		return fmt.Errorf("build local tetra CLI: %w", err)
	}

	versions := compilerVersions(opt.Timeout, env, tetraTool)
	optimizerArtifact, err := writeOptimizerArtifact(opt.OutDir)
	if err != nil {
		return err
	}
	report := tier1Report{
		Schema:      schemaLocalBenchmarkTier1,
		Scope:       scopeP25RealLocalBenchmark,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Host: tier1Host{
			GOOS:      runtime.GOOS,
			GOARCH:    runtime.GOARCH,
			CPUs:      runtime.NumCPU(),
			TargetCPU: detectTargetCPU(),
			GitCommit: gitCommit(opt.Timeout, env),
		},
		Policy: tier1Policy{
			Tier:                "tier1_local_benchmark_evidence",
			ComparableThreshold: 0.20,
			Iterations:          opt.Iterations,
		},
		NonClaims: []string{
			"no fastest-language claim",
			"no official benchmark claim",
			"no cross-machine claim",
			"no TechEmpower claim",
			"no production claim",
		},
		OptimizerValidation: optimizerValidation{
			Status:   "current_supported_subset",
			Artifact: optimizerArtifact,
		},
	}

	rowsByCategory := map[string][]benchmarkRow{}
	for _, spec := range buildBenchmarkSpecs(opt.OutDir) {
		row := executeSpec(spec, opt, env, versions, tetraTool, optimizerArtifact)
		rowsByCategory[spec.Category] = append(rowsByCategory[spec.Category], row)
	}
	for _, category := range requiredP20Categories {
		rows := rowsByCategory[category]
		sort.Slice(rows, func(i, j int) bool {
			return languageOrder(rows[i].Language) < languageOrder(rows[j].Language)
		})
		classification, reason := classifyCategory(
			category,
			rows,
			report.Policy.ComparableThreshold,
		)
		report.Results = append(report.Results, categoryResult{
			Category:             category,
			AlgorithmID:          "p25.0." + slug(category),
			InputDescription:     inputDescription(category),
			Classification:       classification,
			ClassificationReason: reason,
			Rows:                 rows,
		})
	}

	if err := writeJSON(filepath.Join(opt.OutDir, "report.json"), report); err != nil {
		return err
	}
	if err := writeLocalRSSBudgetPolicy(
		filepath.Join(opt.OutDir, localRSSBudgetPolicyFile),
		report,
	); err != nil {
		return err
	}
	if err := writeSummary(filepath.Join(opt.OutDir, "summary.md"), report); err != nil {
		return err
	}
	if err := writeAudit(
		filepath.Join("docs", "audits", "local-benchmark-tier1-v1.md"),
		report,
		opt.OutDir,
	); err != nil {
		return err
	}
	return nil
}

func buildBenchmarkSpecs(outDir string) []benchmarkSpec {
	return specs.Build(outDir)
}

func executeSpec(
	spec benchmarkSpec,
	opt options,
	env []string,
	versions map[string]string,
	tetraTool string,
	optimizerArtifact string,
) benchmarkRow {
	sourcePath := spec.SourceRelPath
	binaryPath := spec.BinaryRelPath
	buildStdout := filepath.Join(
		opt.OutDir,
		"artifacts",
		"raw",
		spec.Name+".build.stdout.txt",
	)
	buildStderr := filepath.Join(
		opt.OutDir,
		"artifacts",
		"raw",
		spec.Name+".build.stderr.txt",
	)
	runStdout := filepath.Join(
		opt.OutDir,
		"artifacts",
		"raw",
		spec.Name+".run.stdout.txt",
	)
	runStderr := filepath.Join(
		opt.OutDir,
		"artifacts",
		"raw",
		spec.Name+".run.stderr.txt",
	)
	heapTelemetryDir := ""
	if spec.Language == "tetra" {
		heapTelemetryDir = filepath.Join(
			opt.OutDir,
			"artifacts",
			"heap-telemetry",
			spec.Name,
			"runtime",
		)
	}
	_ = os.MkdirAll(filepath.Dir(sourcePath), 0o755)
	_ = os.WriteFile(sourcePath, []byte(spec.Source), 0o644)

	buildCommand := buildCommand(spec, tetraTool, heapTelemetryDir)
	runCommand := []string{binaryPath}
	row := benchmarkRow{
		Name:            spec.Name,
		Category:        spec.Category,
		Language:        spec.Language,
		Status:          "measured",
		CompilerVersion: versions[spec.Language],
		BuildCommand:    buildCommand,
		RunCommand:      runCommand,
		SourcePath:      sourcePath,
		BinaryPath:      binaryPath,
		RawOutputArtifacts: []string{
			buildStdout,
			buildStderr,
			runStdout,
			runStderr,
		},
	}
	_, buildDuration, err := runCaptured(
		opt.Timeout,
		buildCommand,
		env,
		buildStdout,
		buildStderr,
	)
	row.CompileTimeMS = millis(buildDuration)
	if err != nil {
		row.Status = "build_failed"
		row.Error = err.Error()
		ensureRawRunArtifacts(runStdout, runStderr, "not run because build failed\n")
		if spec.Language == "tetra" {
			row.TetraMetadata = missingTetraMetadata(binaryPath, optimizerArtifact)
		}
		return row
	}
	if info, err := os.Stat(binaryPath); err == nil {
		row.BinarySizeBytes = info.Size()
	}
	var heapEvidence *runtimeHeapEvidence
	var rssEvidence *runtimeRSSEvidence
	var heapArtifacts []string
	var measurements []float64
	var runErr error
	if spec.Language == "tetra" {
		measurements, heapEvidence, rssEvidence, heapArtifacts, runErr = runIterationsWithHeapTelemetry(
			opt.Timeout,
			runCommand,
			env,
			opt.Iterations,
			runStdout,
			runStderr,
			heapTelemetryDir,
			spec.Name,
			opt.OutDir,
		)
		row.RawOutputArtifacts = append(row.RawOutputArtifacts, heapArtifacts...)
	} else {
		measurements, runErr = runIterations(
			opt.Timeout,
			runCommand,
			env,
			opt.Iterations,
			runStdout,
			runStderr,
		)
	}
	row.RunMeasurementsMS = measurements
	row.MedianRuntimeMS = median(measurements)
	if runErr != nil {
		row.Status = "run_failed"
		row.Error = runErr.Error()
	}
	if spec.Language == "tetra" {
		row.TetraMetadata = collectTetraMetadata(
			spec.Name,
			binaryPath,
			optimizerArtifact,
			heapEvidence,
			rssEvidence,
		)
		if row.Status != "measured" {
			row.TetraMetadata.MemoryEvidence = blockedMemoryEvidence(
				"Tetra benchmark run failed before runtime heap telemetry could be trusted: " + row.Error,
			)
		}
	}
	return row
}

func buildCommand(
	spec benchmarkSpec,
	tetraTool string,
	heapTelemetryDir string,
) []string {
	switch spec.Language {
	case "tetra":
		cmd := []string{tetraTool, "build", "--target", "linux-x64", "--explain"}
		if spec.Category == "actor ping-pong" {
			cmd = append(cmd, "--runtime", "builtin")
		}
		cmd = append(
			cmd,
			"--emit-runtime-heap-telemetry",
			"--runtime-heap-telemetry-dir",
			heapTelemetryDir,
			"-o",
			spec.BinaryRelPath,
			spec.SourceRelPath,
		)
		return cmd
	case "c":
		return []string{"clang", "-O3", spec.SourceRelPath, "-o", spec.BinaryRelPath}
	case "cpp":
		return []string{"clang++", "-O3", spec.SourceRelPath, "-o", spec.BinaryRelPath}
	case "rust":
		return []string{
			"rustc",
			"-C",
			"opt-level=3",
			spec.SourceRelPath,
			"-o",
			spec.BinaryRelPath,
		}
	default:
		return []string{spec.BuildCommandKind}
	}
}

func runIterations(
	timeout time.Duration,
	argv []string,
	env []string,
	iterations int,
	stdoutPath string,
	stderrPath string,
) ([]float64, error) {
	var stdoutAll bytes.Buffer
	var stderrAll bytes.Buffer
	var measurements []float64
	var firstErr error
	for i := 0; i < iterations; i++ {
		stdout, stderr, exitCode, elapsed, err := runCommand(timeout, argv, env)
		fmt.Fprintf(
			&stdoutAll,
			"== iteration %d exit=%d elapsed_ms=%.3f ==\n",
			i+1,
			exitCode,
			millis(elapsed),
		)
		stdoutAll.Write(stdout)
		if len(stdout) > 0 && stdout[len(stdout)-1] != '\n' {
			stdoutAll.WriteByte('\n')
		}
		fmt.Fprintf(
			&stderrAll,
			"== iteration %d exit=%d elapsed_ms=%.3f ==\n",
			i+1,
			exitCode,
			millis(elapsed),
		)
		stderrAll.Write(stderr)
		if len(stderr) > 0 && stderr[len(stderr)-1] != '\n' {
			stderrAll.WriteByte('\n')
		}
		measurements = append(measurements, millis(elapsed))
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	_ = os.WriteFile(stdoutPath, stdoutAll.Bytes(), 0o644)
	_ = os.WriteFile(stderrPath, stderrAll.Bytes(), 0o644)
	return measurements, firstErr
}

func runIterationsWithHeapTelemetry(
	timeout time.Duration,
	argv []string,
	env []string,
	iterations int,
	stdoutPath string,
	stderrPath string,
	telemetryDir string,
	benchmarkName string,
	outDir string,
) ([]float64, *runtimeHeapEvidence, *runtimeRSSEvidence, []string, error) {
	var stdoutAll bytes.Buffer
	var stderrAll bytes.Buffer
	var measurements []float64
	var firstErr error
	var selectedHeap *runtimeHeapEvidence
	var selectedRSS *runtimeRSSEvidence
	var artifacts []string
	var heapSamples []heapTelemetrySummarySample
	var rssSamples []rssTelemetrySummarySample
	if err := os.MkdirAll(telemetryDir, 0o755); err != nil {
		return nil, nil, nil, nil, err
	}
	sourceSidecar := filepath.Join(telemetryDir, filepath.Base(argv[0])+".heap.json")
	for i := 0; i < iterations; i++ {
		_ = os.Remove(sourceSidecar)
		stdout, stderr, exitCode, elapsed, err := runCommand(timeout, argv, env)
		fmt.Fprintf(
			&stdoutAll,
			"== iteration %d exit=%d elapsed_ms=%.3f ==\n",
			i+1,
			exitCode,
			millis(elapsed),
		)
		stdoutAll.Write(stdout)
		if len(stdout) > 0 && stdout[len(stdout)-1] != '\n' {
			stdoutAll.WriteByte('\n')
		}
		fmt.Fprintf(
			&stderrAll,
			"== iteration %d exit=%d elapsed_ms=%.3f ==\n",
			i+1,
			exitCode,
			millis(elapsed),
		)
		stderrAll.Write(stderr)
		if len(stderr) > 0 && stderr[len(stderr)-1] != '\n' {
			stderrAll.WriteByte('\n')
		}
		measurements = append(measurements, millis(elapsed))
		if err != nil && firstErr == nil {
			firstErr = err
		}

		heapArtifact := filepath.Join(
			outDir,
			"artifacts",
			"heap-telemetry",
			benchmarkName,
			fmt.Sprintf("iteration-%02d.heap.json", i+1),
		)
		if copyErr := copyFile(sourceSidecar, heapArtifact); copyErr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf(
					"runtime heap telemetry sidecar for %s iteration %d: %w",
					benchmarkName,
					i+1,
					copyErr,
				)
			}
		} else {
			artifacts = append(artifacts, heapArtifact)
			sample, readErr := heaptelemetry.ReadFile(heapArtifact, outDir)
			if readErr != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf(
						"runtime heap telemetry sidecar for %s iteration %d: %w",
						benchmarkName,
						i+1,
						readErr,
					)
				}
			} else {
				heapSamples = append(heapSamples, heapTelemetrySummarySample{
					Iteration:           i + 1,
					Artifact:            heapArtifact,
					HeapCurrentBytes:    sample.HeapCurrentBytes,
					HeapPeakBytes:       sample.HeapPeakBytes,
					HeapTotalAllocBytes: sample.HeapTotalAllocBytes,
					HeapAllocationCount: sample.HeapAllocationCount,
					BytesRequested:      sample.BytesRequested,
					BytesReserved:       sample.BytesReserved,
				})
				candidate := &runtimeHeapEvidence{SourceArtifact: heapArtifact, Sample: sample}
				if selectedHeap == nil || runtimeHeapSampleBetter(candidate.Sample, selectedHeap.Sample) {
					selectedHeap = candidate
				}
			}
		}

		// Measure resident pages in a separate, untimed execution of this fixture.
		// Keep the timed run and its heap sidecar free of observer overhead.
		if err != nil {
			continue
		}
		observed, diagnostic, _, _, rssSample, rssErr := runCommandWithRSS(
			timeout, argv, env, benchmarkName,
		)
		if rssErr == nil && !bytes.Equal(observed, stdout) {
			rssErr = fmt.Errorf("output differs from the timed iteration")
		}
		if rssErr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("RSS for %s: %w: %s", benchmarkName, rssErr, diagnostic)
			}
			continue
		}
		rssArtifact := filepath.Join(
			outDir,
			"artifacts",
			"rss-telemetry",
			benchmarkName,
			fmt.Sprintf("iteration-%02d.rss.json", i+1),
		)
		if writeErr := writeJSON(rssArtifact, rssSample); writeErr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf(
					"runtime RSS telemetry sidecar for %s iteration %d: %w",
					benchmarkName,
					i+1,
					writeErr,
				)
			}
			continue
		}
		artifacts = append(artifacts, rssArtifact)
		validRSSSample, readErr := rsstelemetry.ReadFile(rssArtifact, outDir)
		if readErr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf(
					"runtime RSS telemetry sidecar for %s iteration %d: %w",
					benchmarkName,
					i+1,
					readErr,
				)
			}
			continue
		}
		rssSamples = append(rssSamples, rssTelemetrySummarySample{
			Iteration:            i + 1,
			Artifact:             rssArtifact,
			SampleCount:          validRSSSample.SampleCount,
			RSSCurrentBytes:      validRSSSample.RSSCurrentBytes,
			RSSPeakBytes:         validRSSSample.RSSPeakBytes,
			RSSPeakSource:        validRSSSample.RSSPeakSource,
			RUMaxRSSRaw:          validRSSSample.RUMaxRSSRaw,
			RUMaxRSSUnit:         validRSSSample.RUMaxRSSUnit,
			SampleIntervalMicros: validRSSSample.SampleIntervalMicros,
		})
		rssCandidate := &runtimeRSSEvidence{
			SourceArtifact: rssArtifact,
			Sample:         validRSSSample,
		}
		if selectedRSS == nil ||
			runtimeRSSSampleBetter(rssCandidate.Sample, selectedRSS.Sample) {
			selectedRSS = rssCandidate
		}
	}
	if len(heapSamples) > 0 {
		summaryPath, err := writeHeapTelemetrySummary(
			outDir,
			benchmarkName,
			selectedHeap,
			heapSamples,
		)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			artifacts = append(artifacts, summaryPath)
		}
	}
	if len(rssSamples) > 0 {
		summaryPath, err := writeRSSTelemetrySummary(
			outDir,
			benchmarkName,
			selectedRSS,
			rssSamples,
		)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			artifacts = append(artifacts, summaryPath)
		}
	}
	_ = os.WriteFile(stdoutPath, stdoutAll.Bytes(), 0o644)
	_ = os.WriteFile(stderrPath, stderrAll.Bytes(), 0o644)
	return measurements, selectedHeap, selectedRSS, artifacts, firstErr
}

func runtimeHeapSampleBetter(
	candidate heaptelemetry.Sample,
	current heaptelemetry.Sample,
) bool {
	if candidate.HeapPeakBytes != current.HeapPeakBytes {
		return candidate.HeapPeakBytes > current.HeapPeakBytes
	}
	if candidate.HeapTotalAllocBytes != current.HeapTotalAllocBytes {
		return candidate.HeapTotalAllocBytes > current.HeapTotalAllocBytes
	}
	return candidate.HeapAllocationCount > current.HeapAllocationCount
}

func runtimeRSSSampleBetter(
	candidate rsstelemetry.Sample,
	current rsstelemetry.Sample,
) bool {
	if candidate.RSSPeakBytes != current.RSSPeakBytes {
		return candidate.RSSPeakBytes > current.RSSPeakBytes
	}
	if candidate.SampleCount > 0 != (current.SampleCount > 0) {
		return candidate.SampleCount > 0
	}
	return candidate.SampleCount > current.SampleCount
}

func writeHeapTelemetrySummary(
	outDir string,
	benchmarkName string,
	selected *runtimeHeapEvidence,
	samples []heapTelemetrySummarySample,
) (string, error) {
	path := filepath.Join(
		outDir,
		"artifacts",
		"heap-telemetry",
		benchmarkName,
		"summary.json",
	)
	selectedArtifact := ""
	if selected != nil {
		selectedArtifact = selected.SourceArtifact
	}
	data := map[string]any{
		"schema":            "tetra.local_benchmark.runtime_heap_summary.v1",
		"benchmark":         benchmarkName,
		"method":            heaptelemetry.MethodLinuxX64HeapTelemetryV1,
		"selected_artifact": selectedArtifact,
		"samples":           samples,
	}
	if err := writeJSON(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func writeRSSTelemetrySummary(
	outDir string,
	benchmarkName string,
	selected *runtimeRSSEvidence,
	samples []rssTelemetrySummarySample,
) (string, error) {
	path := filepath.Join(
		outDir,
		"artifacts",
		"rss-telemetry",
		benchmarkName,
		"summary.json",
	)
	selectedArtifact := ""
	method := rsstelemetry.MethodLinuxExitRSS
	if selected != nil {
		selectedArtifact = selected.SourceArtifact
		method = selected.Sample.Method
	}
	data := map[string]any{
		"schema":            "tetra.local_benchmark.process_rss_summary.v1",
		"benchmark":         benchmarkName,
		"method":            method,
		"selected_artifact": selectedArtifact,
		"samples":           samples,
	}
	if err := writeJSON(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func copyFile(src string, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0o644)
}

func runCaptured(
	timeout time.Duration,
	argv []string,
	env []string,
	stdoutPath string,
	stderrPath string,
) (int, time.Duration, error) {
	stdout, stderr, exitCode, elapsed, err := runCommand(timeout, argv, env)
	_ = os.WriteFile(stdoutPath, stdout, 0o644)
	_ = os.WriteFile(stderrPath, stderr, 0o644)
	return exitCode, elapsed, err
}

func runCommand(
	timeout time.Duration,
	argv []string,
	env []string,
) ([]byte, []byte, int, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = env
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	start := time.Now()
	err := evidencestop.Run(cmd)
	elapsed := time.Since(start)
	if ctx.Err() == context.DeadlineExceeded {
		return stdout.Bytes(), stderr.Bytes(), -1, elapsed, ctx.Err()
	}
	if err == nil {
		return stdout.Bytes(), stderr.Bytes(), 0, elapsed, nil
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return stdout.Bytes(), stderr.Bytes(), exit.ExitCode(), elapsed, err
	}
	return stdout.Bytes(), stderr.Bytes(), -1, elapsed, err
}

func commandOutput(timeout time.Duration, argv []string, env []string) string {
	stdout, stderr, _, _, err := runCommand(timeout, argv, env)
	text := strings.TrimSpace(string(stdout))
	if text == "" {
		text = strings.TrimSpace(string(stderr))
	}
	if err != nil && text == "" {
		return err.Error()
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0])
	}
	return text
}

func compilerVersions(
	timeout time.Duration,
	env []string,
	tetraTool string,
) map[string]string {
	return map[string]string{
		"tetra": commandOutput(timeout, []string{tetraTool, "version"}, env),
		"c":     commandOutput(timeout, []string{"clang", "--version"}, env),
		"cpp":   commandOutput(timeout, []string{"clang++", "--version"}, env),
		"rust": commandOutput(
			timeout,
			[]string{"rustc", "--version", "--verbose"},
			env,
		),
	}
}

func gitCommit(timeout time.Duration, env []string) string {
	out := commandOutput(timeout, []string{"git", "rev-parse", "HEAD"}, env)
	if strings.TrimSpace(out) == "" {
		return "unknown"
	}
	return out
}

func detectTargetCPU() string {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "model name") ||
					strings.HasPrefix(line, "Hardware") {
					if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
						if cpu := strings.TrimSpace(parts[1]); cpu != "" {
							return cpu
						}
					}
				}
			}
		}
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

func commandEnv(root string) []string {
	env := os.Environ()
	if os.Getenv("GOCACHE") != "" {
		return env
	}
	env = append(env, "GOCACHE="+filepath.Join(root, ".cache", "go-build-p25-tier1"))
	return env
}

func writeOptimizerArtifact(outDir string) (string, error) {
	path := filepath.Join(outDir, "artifacts", "optimizer-validation.json")
	data := map[string]any{
		"schema": "tetra.local_benchmark.optimizer_validation_metadata.v1",
		"status": "current_supported_subset",
		"artifacts": []string{
			"compiler/driver/compiler_evidence_gates.go",
			"compiler/opt/passes/opt_core.go",
			"compiler/ir/validation/validation.go",
		},
		"non_claim": ("optimizer validation metadata is current supported-subset " +
			"evidence, not exhaustive optimizer completeness"),
	}
	if err := writeJSON(path, data); err != nil {
		return "", err
	}
	return path, nil
}
