//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/slot"
)

const exactBootstrapJob = "exact.setup.verifier-bootstrap"

type exactKeeperPolicy struct {
	Schema      string `json:"schema"`
	Teardown    string `json:"control_teardown"`
	ControlCPUs string `json:"control_cpus"`
	MeterJSON   string `json:"meter_spec_json"`
	GoRoot      string `json:"go_root"`
	Modules     string `json:"module_seed"`
	Bootstrap   struct {
		Lane          string `json:"lane"`
		GoSHA256      string `json:"go_sha256"`
		Weight        int    `json:"weight"`
		MemoryMiB     int    `json:"memory_mib"`
		JobCPUCapUsec uint64 `json:"cpu_cap_usec"`
	} `json:"bootstrap"`
}

type exactKeeperWiring struct {
	placement  goshard.SealedPlacement
	compiler   verifyfull.ExactRunAuthority
	replay     verifyfull.ExactReplayAuthority
	replayJobs map[string]admission.ExactReplayBinding
	setupJobs  []string
	capture    *exactCapture
}

func exactKeeperHash(fields ...string) string {
	h := sha256.New()
	for _, field := range fields {
		_, _ = h.Write([]byte(field))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func exactKeeperSHA(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func exactKeeperInputs(args []string, policy *exactKeeperPolicy, mode string) (
	admission.ExactMeterSpec, admission.ExactBootstrapExpected, error,
) {
	var spec admission.ExactMeterSpec
	var expected admission.ExactBootstrapExpected
	root, scratch, run, source := args[0], args[1], args[2], args[3]
	_, runErr := runDir(root, run)
	if !filepath.IsAbs(root) || filepath.Clean(root) != root ||
		filepath.Dir(scratch) != filepath.Join(root, ".cache") ||
		filepath.Clean(scratch) != scratch ||
		args[6] != filepath.Join(scratch, "run-path") ||
		runErr != nil || len(source) != 40 ||
		strings.Trim(source, "0123456789abcdef") != "" {
		return spec, expected, errors.New("invalid exact keeper paths or identity")
	}
	start, a := strconv.ParseInt(args[4], 10, 64)
	end, b := strconv.ParseInt(args[5], 10, 64)
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now); err != nil {
		return spec, expected, err
	}
	if a != nil || b != nil || start <= 0 || start >= now.Nano() ||
		end <= now.Nano() || end-start != int64(300*time.Second) {
		return spec, expected, errors.New("invalid original exact keeper clock")
	}
	var policyRaw []byte
	if mode == "" {
		data, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-exact-admission.json"))
		if err != nil {
			return spec, expected, err
		}
		policyRaw = data
	}
	profile, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-exact-cold.json"))
	if err != nil {
		return spec, expected, err
	}
	if mode != "" {
		policyRaw, err = readKeeperControlPolicy(root, scratch, mode, profile)
		if err != nil {
			return spec, expected, err
		}
	}
	keeper, err := os.ReadFile(filepath.Join(root, "scripts/ci/verify-exact-keeper.py"))
	if err != nil {
		return spec, expected, err
	}
	if err := decodeJSON(policyRaw, policy); err != nil ||
		policy.Schema != "tetra.verify.exact-admission.v1" ||
		policy.Teardown != "keeper-anchor-pidfd-v1" {
		return spec, expected, errors.Join(errors.New("invalid exact keeper policy"), err)
	}
	if err := checkExactControlAffinity(policy.ControlCPUs); err != nil {
		return spec, expected, err
	}
	if err := decodeJSON([]byte(policy.MeterJSON), &spec); err != nil {
		return spec, expected, err
	}
	canon, err := json.Marshal(spec)
	if err != nil || string(canon) != policy.MeterJSON {
		return spec, expected, errors.Join(errors.New("exact meter policy bytes differ"), err)
	}
	env := []string{
		"PATH=/usr/bin:/bin", "HOME=" + filepath.Join(scratch, "home"),
		"XDG_CACHE_HOME=" + filepath.Join(scratch, "xdg"), "LANG=C", "LC_ALL=C",
		"PWD=" + root, "GOROOT=" + policy.GoRoot, "GOMODCACHE=" + policy.Modules,
		"GOCACHE=" + filepath.Join(scratch, "gocache"),
		"GOTMPDIR=" + filepath.Join(scratch, "gotmp"),
		"TMPDIR=" + filepath.Join(scratch, "tmp"), "GOPROXY=off", "GOSUMDB=off",
		"GOTOOLCHAIN=local", "GOENV=off", "GOTELEMETRY=off",
		"GOAMD64=v1", "GOEXPERIMENT=nodwarf5", "CGO_ENABLED=0",
		"GOWORK=" + filepath.Join(root, "go.work"), "GIT_OPTIONAL_LOCKS=0",
	}
	slices.Sort(env)
	argv := []string{filepath.Join(policy.GoRoot, "bin/go"), "build",
		"-mod=readonly", "-buildvcs=false", "-p=1",
		"-o", filepath.Join(scratch, "verifier"), "./tools/cmd/verify"}
	boot := policy.Bootstrap
	command := exactKeeperHash(append(append([]string{root, boot.GoSHA256}, argv...), env...)...)
	keeperSHA := exactKeeperSHA(keeper)
	binding := []string{root, scratch, run, source, args[4], args[5],
		exactKeeperSHA(policyRaw), exactKeeperSHA(profile), keeperSHA, command}
	if mode != "" {
		binding = append(binding, mode)
	}
	expected = admission.ExactBootstrapExpected{
		RunKey: run, Job: exactBootstrapJob, Lane: boot.Lane, KeeperSourceSHA256: keeperSHA,
		CommandSHA256: command, ColdStartNS: start, DeadlineNS: end, Weight: boot.Weight,
		MemoryMiB: boot.MemoryMiB, JobCPUCapUsec: boot.JobCPUCapUsec,
		RunBindingSHA256: exactKeeperHash(binding...),
	}
	return spec, expected, nil
}

func checkExactControlAffinity(mask string) error {
	var wanted, live unix.CPUSet
	for _, entry := range strings.Split(mask, ",") {
		first, last, hasRange := strings.Cut(entry, "-")
		if !hasRange {
			last = first
		}
		a, x := strconv.Atoi(first)
		b, y := strconv.Atoi(last)
		if x != nil || y != nil || a < 0 || a > b || b >= 1024 {
			return errors.New("invalid exact controller CPU mask")
		}
		for cpu := a; cpu <= b; cpu++ {
			wanted.Set(cpu)
		}
	}
	if err := unix.SchedGetaffinity(0, &live); err != nil {
		return err
	}
	if live != wanted {
		return errors.New("exact verifier did not inherit the pinned control-plane affinity")
	}
	return nil
}

func runExactKeeper(args []string) int {
	if err := exactKeeperHandoff(args, exactKeeperWiring{}, ""); err != nil {
		fmt.Fprintln(os.Stderr, "verify exact keeper:", err)
		return 4
	}
	return 2
}

func exactKeeperHandoff(args []string, wiring exactKeeperWiring, mode string) (returnErr error) {
	if len(args) != 14 {
		return errors.New("exact keeper requires one launch identity and seven custody descriptors")
	}
	var files [7]*os.File
	defer func() {
		for _, file := range files {
			if file != nil {
				_ = file.Close()
			}
		}
	}()
	seen := map[int]bool{}
	for i, arg := range args[7:] {
		fd, err := strconv.Atoi(arg)
		if err != nil || fd < 3 || seen[fd] {
			return errors.New("invalid or aliased exact keeper descriptor")
		}
		if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err != nil {
			return err
		}
		seen[fd] = true
		unix.CloseOnExec(fd)
		files[i] = os.NewFile(uintptr(fd), fmt.Sprintf("exact-keeper-%d", i))
	}
	var policy exactKeeperPolicy
	spec, expected, err := exactKeeperInputs(args, &policy, mode)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if mode == "" && (wiring.compiler == nil || wiring.replay == nil || wiring.capture == nil) {
		return errors.New("exact compiler, replay and profile authority are not installed")
	}
	var now unix.Timespec
	wall := time.Now()
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now); err != nil {
		return err
	}
	started := wall.Add(time.Duration(expected.ColdStartNS - now.Nano()))
	ctx, cancel := context.WithDeadline(ctx, wall.Add(time.Duration(expected.DeadlineNS-now.Nano())))
	defer cancel()
	lease := admission.ExactBootstrapLease{Control: files[0], Scope: files[1],
		Payload: files[2], Leaf: files[3], KeeperSource: files[4], Proof: files[5],
		Verifier: files[6], Expected: expected}
	if mode != "" {
		return exactKeeperControl(ctx, args[1], spec, lease, mode)
	}
	capture := wiring.capture
	capture.root, capture.scratch, capture.runKey, capture.commit =
		args[0], args[1], expected.RunKey, args[3]
	capture.goRoot, capture.moduleSeed = policy.GoRoot, policy.Modules
	meter, err := verifyfull.AdoptExactMeterAdmission(ctx, wiring.placement, spec, lease,
		wiring.compiler, wiring.setupJobs, wiring.replay, wiring.replayJobs,
		capture.readCompilerLedgers)
	if err != nil {
		return err
	}
	defer func() {
		returnErr = errors.Join(returnErr, meter.Close())
		if returnErr != nil {
			returnErr = errors.Join(returnErr,
				meter.SaveRawScopes(filepath.Join(capture.scratch, "exact-scopes-partial.json")))
		}
	}()
	capture.meter = meter
	manifest, err := slot.ReadManifest(capture.root)
	if err != nil {
		return err
	}
	tracked := &fullExecutor{inner: meter}
	provider := &fullSlots{root: capture.root, manifest: manifest, exact: capture, executor: tracked}
	opts := verifyfull.Options{Root: capture.root, Cold: true, SkipMaps: true,
		Slots: provider, VerifyImage: provider.verifyImage, LeaseEnvironment: fullLeaseEnvironment,
		Maps: &fullMaps{root: capture.root, executor: tracked}, Output: os.Stdout,
		ColdLockDir: filepath.Join(machineLocks, "verify-admission"),
		ExactCold: &verifyfull.ExactColdOptions{Started: started, RunKey: expected.RunKey,
			Slots: len(wiring.placement.Exact.CPUs), Placement: &wiring.placement,
			ResultPath: args[6]}}
	code, err := verifyfull.Run(ctx, opts, verify.Services{Executor: meter})
	if code != 0 {
		return errors.Join(fmt.Errorf("adopted exact controller exited %d", code), err)
	}
	return err
}
