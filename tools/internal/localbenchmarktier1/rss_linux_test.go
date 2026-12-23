package localbenchmarktier1

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"tetra_language/tools/internal/rsstelemetry"
)

func TestExitRSSForCompiledStartupExcludesLauncher(t *testing.T) {
	out, cli, env := buildTestCLI(t)
	artifact, err := writeOptimizerArtifact(out)
	if err != nil {
		t.Fatal(err)
	}
	var spec benchmarkSpec
	for _, candidate := range buildBenchmarkSpecs(out) {
		if candidate.Language == "tetra" && candidate.Category == "startup time" {
			spec = candidate
			break
		}
	}
	if spec.Name == "" {
		t.Fatal("missing startup fixture")
	}
	// Fault in the parent's pages. A child returning immediately must not inherit
	// this cost in its reported high-water mark.
	pad := make([]byte, 16<<20)
	for i := 0; i < len(pad); i += os.Getpagesize() {
		pad[i] = 1
	}
	opt := options{OutDir: out, Iterations: 2, Timeout: 20 * time.Second}
	row := executeSpec(spec, opt, env, map[string]string{"tetra": "test"}, cli, artifact)
	runtime.KeepAlive(pad)
	if row.Status != "measured" || row.TetraMetadata == nil ||
		row.TetraMetadata.MemoryEvidence == nil {
		t.Fatalf("startup fixture: %s %s", row.Status, row.Error)
	}
	peak := row.TetraMetadata.MemoryEvidence.RSSPeak
	s, err := rsstelemetry.ReadFile(peak.SourceArtifact, out)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("app peak %d KiB, wait4 %d KiB, exit %+v", peak.Bytes/1024, s.RUMaxRSSRaw, s.ExitMemory)
	if peak.Method != rsstelemetry.MethodLinuxVmHWM || peak.Bytes >= uint64(len(pad)) ||
		peak.Bytes != s.RSSPeakBytes || s.RSSPeakSource != rsstelemetry.PeakSourceVmHWM {
		t.Fatalf("startup RSS: %+v, sample: %+v", peak, s)
	}
}

// Compare the default and forced heap on the same compiled leaf-call workload.
// Observe RSS outside the timed runs: tracing changes short process timings.
func TestLeafBurstRSS(t *testing.T) {
	out, cli, env := buildTestCLI(t)
	input := filepath.Join("..", "..", "..", "benchmarks", "native", "burst.t4")
	var peaks [2]uint64
	for index, name := range []string{"default", "global"} {
		path := filepath.Join(out, name)
		args := []string{cli, "build", "-o", path}
		if name == "global" {
			args = append(args, "--allocator=global")
		}
		_, stderr, code, _, err := runCommand(20*time.Second, append(args, input), env)
		if err != nil || code != 0 {
			t.Fatalf("build %s: exit %d: %v %s", name, code, err, stderr)
		}
		var rss []uint64
		var cpu []time.Duration
		for i := 0; i < 5; i++ {
			_, msg, status, _, sample, err := runCommandWithRSS(
				30*time.Second, []string{path}, env, name,
			)
			if err != nil || status != 0 || sample.RSSPeakBytes == 0 {
				t.Fatalf("observe %s: exit %d: %v %s", name, status, err, msg)
			}
			rss = append(rss, sample.RSSPeakBytes)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			cmd := exec.CommandContext(ctx, path)
			cmd.Env = env
			err = cmd.Run()
			cancel()
			if err != nil {
				t.Fatalf("time %s: %v", name, err)
			}
			cpu = append(cpu, cmd.ProcessState.UserTime()+cmd.ProcessState.SystemTime())
		}
		slices.Sort(rss)
		slices.Sort(cpu)
		peaks[index] = rss[len(rss)/2]
		t.Logf("%s median peak %d KiB, CPU %s", name, peaks[index]/1024, cpu[len(cpu)/2])
	}
	if peaks[0] >= peaks[1] {
		t.Fatalf("default peak %d bytes did not beat forced heap %d", peaks[0], peaks[1])
	}
}

func TestExitRSSPropagatesFailureAndTimeout(t *testing.T) {
	_, _, code, _, sample, err := runCommandWithRSS(2*time.Second,
		[]string{"/bin/sh", "-c", "exit 23"}, os.Environ(), "nonzero")
	if err == nil || code != 23 || sample.ExitStatus != 23 {
		t.Fatalf("exit %d, reported %d, error %v", code, sample.ExitStatus, err)
	}
	_, _, _, _, sample, err = runCommandWithRSS(250*time.Millisecond,
		[]string{"/bin/sleep", "30"}, os.Environ(), "timeout")
	if !errors.Is(err, context.DeadlineExceeded) || sample.ExitStatus != 124 {
		t.Fatalf("timeout reported %d, error %v", sample.ExitStatus, err)
	}
}
