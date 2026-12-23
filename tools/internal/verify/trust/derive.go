//go:build linux

package trust

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/filehash"
)

// Derivation records the observed time and fixed-point output digest.
type Derivation struct {
	TotalTime, GenerateTime, FixedPointTime, CacheLookupTime time.Duration
	OutputsDigest, InputDigest, CacheDisabled                string
	GenerationReason, FixedPointSkipped                      string
	GenerateSteps, FixedPointSteps                           []time.Duration
	// GenerateQueue is the admission wait inside each generation step.
	GenerateQueue []time.Duration
	CacheHit      bool
}

// Deriver regenerates trust only inside a verify slot. Real generator outputs
// are not reused while their complete input closure is unproved.
type Deriver struct {
	LiveRoot  string
	HeavyPath string
	GoBinary  string
	GoCache   string
	GoTmp     string
	CacheRoot string
	NoCache   bool
	Output    io.Writer
	OnResult  func(Derivation)
	OnInput   func(name, digest string, elapsed time.Duration)
	Executor  verifyexec.Executor
	Class     string
	RunKey    string
	run       func(context.Context, string, []string, []string) error
}

var _ verify.PreSeal = (*Deriver)(nil)

// Prepare runs the pinned generator order and checks the output fixed point.
// It never writes stamps into the live checkout.
func (d *Deriver) Prepare(ctx context.Context, slot string) error {
	startedAll := time.Now()
	slot, err := d.safeSlot(slot)
	if err != nil {
		return err
	}
	cache, err := os.MkdirTemp(filepath.Join(slot, ".cache"), "verify-trust-")
	if err != nil {
		return err
	}
	for _, name := range []string{"gocache", "gotmp"} {
		if err := os.Mkdir(filepath.Join(cache, name), 0o700); err != nil {
			return err
		}
	}
	goCache, goTmp := filepath.Join(cache, "gocache"), filepath.Join(cache, "gotmp")
	if d.GoCache != "" || d.GoTmp != "" {
		if d.GoCache == d.GoTmp {
			return errors.New("trust Go cache and temporary directory must be separate")
		}
		if err := d.checkGoCache(d.GoCache); err != nil {
			return err
		}
		if err := d.checkGoCache(d.GoTmp); err != nil {
			return err
		}
		resolvedCache, _ := filepath.EvalSymlinks(d.GoCache)
		resolvedTmp, _ := filepath.EvalSymlinks(d.GoTmp)
		if resolvedCache == resolvedTmp {
			return errors.New("trust Go cache and temporary directory must be separate")
		}
		goCache, goTmp = d.GoCache, d.GoTmp
	}
	env := generatorJobEnvironment(goCache, goTmp)
	initial, err := readOutputs(slot)
	if err != nil {
		return err
	}
	var cacheDir, key, base string
	var report Derivation
	plan, planErr := Inspect(slot, filepath.Join(slot, ".cache", "trust-plan.lock"))
	switch {
	case planErr != nil:
		report.GenerationReason = "trust inventory unavailable: " + planErr.Error()
	case len(plan.ChangedInputs) != 0:
		report.GenerationReason = "recorded trust inputs changed"
	default:
		// Inspect does not verify the full projected V1 binding or the complete
		// generator input closure. Matching recorded inputs cannot prove a skip.
		report.GenerationReason = "unchanged recorded inputs do not prove all trust bindings"
	}
	var hashes *filehash.Cache
	lookupStarted := time.Now()
	// The current input inventory does not confine or trace all generator reads.
	// A matching inventory therefore cannot prove that a real run is reusable.
	// The injected runner exists only in package tests, where its inputs are known.
	if !d.NoCache && d.run != nil {
		cacheDir, err = d.cacheDir()
		if err != nil {
			report.CacheDisabled = "cache unavailable: " + err.Error()
		} else {
			hashes, _ = filehash.Open(filepath.Join(cacheDir, "file-hashes.json"))
			if hashes != nil {
				defer hashes.Flush()
			}
			key, base, err = d.cacheInputs(ctx, slot, env, initial, hashes)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				report.CacheDisabled = "cannot prove cache inputs: " + err.Error()
				key = ""
			}
			if key != "" {
				if err := withCacheLock(cacheDir, func() error {
					values, hit, err := readCache(cacheDir, key)
					if err != nil {
						report.CacheDisabled = "cache entry unavailable: " + err.Error()
						return nil
					}
					if !hit {
						return nil
					}
					_, current, err := d.cacheInputs(ctx, slot, env, initial, hashes)
					if err != nil || current != base {
						if ctx.Err() != nil {
							return ctx.Err()
						}
						key = ""
						report.CacheDisabled = "trust inputs changed during cache lookup"
						return nil
					}
					if err := restoreOutputs(slot, cacheDir, key, values); err != nil {
						if errors.Is(err, errRestorePartial) {
							return err
						}
						report.CacheDisabled = "cache restore unavailable: " + err.Error()
						return nil
					}
					report.CacheHit, report.InputDigest = true, key
					report.GenerationReason = "verified cache entry restored"
					report.FixedPointSkipped = "verified cache entry restored"
					report.OutputsDigest = outputsDigest(values)
					return nil
				}); err != nil {
					if errors.Is(err, errRestorePartial) || ctx.Err() != nil {
						return err
					}
					report.CacheDisabled = "cache lock unavailable: " + err.Error()
					key = ""
				}
			}
			if report.CacheHit {
				report.CacheLookupTime = time.Since(lookupStarted)
				report.TotalTime = time.Since(startedAll)
				if d.OnResult != nil {
					d.OnResult(report)
				}
				return nil
			}
		}
	} else if d.NoCache {
		report.CacheDisabled = "disabled by caller"
	} else {
		report.CacheDisabled = "no generator read trace proves a complete input closure"
	}
	report.CacheLookupTime = time.Since(lookupStarted)
	goBinary := d.GoBinary
	if goBinary == "" {
		goBinary = "go"
	}
	commands := generatorCommands(goBinary)
	started := time.Now()
	if err := d.generateTimed(ctx, slot, commands, env, &report.GenerateSteps,
		&report.GenerateQueue); err != nil {
		return err
	}
	firstDuration := time.Since(started)
	first, err := readOutputs(slot)
	if err != nil {
		return err
	}
	second := first
	var secondDuration time.Duration
	if sameOutputs(initial, first) {
		report.FixedPointSkipped = "first pass left all five outputs unchanged"
	} else {
		started = time.Now()
		err := d.generateTimed(ctx, slot, commands, env, &report.FixedPointSteps, nil)
		if err != nil {
			return err
		}
		secondDuration = time.Since(started)
		second, err = readOutputs(slot)
		if err != nil {
			return err
		}
		for i, name := range outputs {
			if !bytes.Equal(first[i], second[i]) {
				return fmt.Errorf("runtime trust did not reach a fixed point: %s", name)
			}
		}
	}
	if key != "" {
		_, current, err := d.cacheInputs(ctx, slot, env, initial, hashes)
		if err != nil || current != base {
			return errors.New("trust inputs changed during derivation")
		}
		if err := withCacheLock(cacheDir, func() error {
			return writeCache(cacheDir, key, second)
		}); err != nil {
			report.CacheDisabled = "cache store failed: " + err.Error()
		}
	}
	if d.OnResult != nil {
		report.GenerateTime, report.FixedPointTime = firstDuration, secondDuration
		report.OutputsDigest, report.InputDigest = outputsDigest(second), key
		report.TotalTime = time.Since(startedAll)
		d.OnResult(report)
	}
	return nil
}

func generatorEnvironment() []string {
	var env []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if key == "INVOCATION_ID" || key == "SYSTEMD_EXEC_PID" || key == "JOURNAL_STREAM" ||
			key == "CODEX_TOOL_CALL_ID" || key == "TETRA_VERIFY_SUBSCRIBER" ||
			key == "TETRA_STANDALONE_STATIC_V2_GOCACHE" {
			continue
		}
		env = append(env, value)
	}
	return env
}

func generatorJobEnvironment(goCache, goTmp string) []string {
	env := append(generatorEnvironment(), "GOTOOLCHAIN=go1.26.5", "GOEXPERIMENT=nodwarf5",
		"CGO_ENABLED=0", "GOAMD64=v1", "GOPROXY=off", "GOTELEMETRY=off", "GOENV=off",
		"GOFLAGS=-buildvcs=false", "GOCACHE="+goCache, "GOTMPDIR="+goTmp,
		"TETRA_STANDALONE_STATIC_V2_GOCACHE="+goCache)
	if os.Getenv("W3_SESSION") == "" {
		env = append(env, "W3_SESSION=verify-trust")
	}
	return env
}

func (d *Deriver) checkGoCache(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("trust Go cache path must be absolute and clean")
	}
	root, err := filepath.EvalSymlinks(filepath.Join(d.LiveRoot, ".cache"))
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return errors.New("trust Go cache must be inside the repository cache")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return errors.New("trust Go cache is not a directory")
	}
	return nil
}

func generatorCommands(goBinary string) [][]string {
	v1 := []string{goBinary, "run", "-buildvcs=false",
		"./compiler/cmd/generate-runtime-object-trust-manifest-internal", "--target", "linux-x64",
		"--out-go", outputs[0], "--inventory", v1Inventory}
	denials := []string{goBinary, "run", "-buildvcs=false",
		"./compiler/cmd/generate-runtime-object-trust-manifest-internal",
		"--denial-targets", "macos-x64,windows-x64,wasm32-wasi,wasm32-web",
		"--out-go", outputs[1]}
	v2 := []string{"bash", "scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh"}
	return [][]string{v1, denials, v2, v1, denials}
}

func (d *Deriver) generate(ctx context.Context, slot string, commands [][]string,
	env []string) error {
	return d.generateTimed(ctx, slot, commands, env, nil, nil)
}

func (d *Deriver) generateTimed(ctx context.Context, slot string, commands [][]string,
	env []string, times, queued *[]time.Duration) error {
	for _, command := range commands {
		if err := ctx.Err(); err != nil {
			return err
		}
		started := time.Now()
		wait, err := d.generateStep(ctx, slot, command, env)
		if times != nil {
			*times = append(*times, time.Since(started))
		}
		if queued != nil {
			*queued = append(*queued, wait)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *Deriver) generateStep(ctx context.Context, slot string, command, env []string) (
	time.Duration, error) {
	if d.run != nil {
		return 0, d.run(ctx, slot, command, env)
	}
	output := d.Output
	if output == nil {
		output = os.Stderr
	}
	if d.Executor != nil {
		out, err := d.Executor.Run(ctx, verifyexec.Job{RunKey: d.RunKey,
			Name: "derive trust", Class: d.Class, Argv: command, Dir: slot, Env: env,
			CompilerWeight: 1, Stdout: output, Stderr: output})
		if err != nil {
			return out.QueueWait, fmt.Errorf("trust generator %s: %w", command[0], err)
		}
		if out.ExitCode != 0 {
			return out.QueueWait, fmt.Errorf("trust generator %s exited %d", command[0],
				out.ExitCode)
		}
		return out.QueueWait, nil
	}
	heavy := d.HeavyPath
	if heavy == "" || !filepath.IsAbs(heavy) {
		return 0, errors.New("derived trust requires an absolute heavy guard path")
	}
	cmd := exec.Command(heavy, command...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = slot, append(env, "HEAVY_SLOTS=1"), output, output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return 0, fmt.Errorf("trust generator %s: %w", command[0], err)
		}
		return 0, nil
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return 0, ctx.Err()
	}
}

func sameOutputs(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func readOutputs(slot string) ([][]byte, error) {
	result := make([][]byte, 0, len(outputs))
	for _, name := range outputs {
		data, err := os.ReadFile(filepath.Join(slot, name))
		if err != nil {
			return nil, fmt.Errorf("read generated trust %s: %w", name, err)
		}
		result = append(result, data)
	}
	return result, nil
}

func (d *Deriver) safeSlot(slot string) (string, error) {
	if !filepath.IsAbs(d.LiveRoot) || !filepath.IsAbs(slot) {
		return "", errors.New("trust live root and slot must be absolute")
	}
	root, err := filepath.EvalSymlinks(d.LiveRoot)
	if err != nil {
		return "", err
	}
	cache := filepath.Join(root, ".cache")
	for _, path := range []string{cache, filepath.Join(cache, "v")} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("trust slot parent is not a real directory: %s", path)
		}
	}
	slot, err = filepath.EvalSymlinks(slot)
	if err != nil {
		return "", err
	}
	base := filepath.Join(cache, "v")
	rel, err := filepath.Rel(base, slot)
	if err != nil || rel == "." || rel == ".." || strings.ContainsRune(rel, '/') {
		return "", errors.New("trust derivation requires a direct verify slot")
	}
	scratch, err := os.Lstat(filepath.Join(slot, ".cache"))
	if err != nil || !scratch.IsDir() || scratch.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("trust slot cache is not a real directory")
	}
	for _, name := range outputs {
		path := filepath.Join(slot, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("trust output is not a regular slot file: %s", name)
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			return "", fmt.Errorf("trust output has a symlinked parent: %s", name)
		}
	}
	return slot, nil
}
