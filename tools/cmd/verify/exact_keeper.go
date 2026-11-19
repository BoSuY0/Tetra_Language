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
	"tetra_language/tools/internal/verify/admission"
)

const exactBootstrapJob = "exact.setup.verifier-bootstrap"

type exactKeeperPolicy struct {
	Schema    string `json:"schema"`
	MeterJSON string `json:"meter_spec_json"`
	GoRoot    string `json:"go_root"`
	Modules   string `json:"module_seed"`
	Bootstrap struct {
		Lane          string `json:"lane"`
		GoSHA256      string `json:"go_sha256"`
		Weight        int    `json:"weight"`
		MemoryMiB     int    `json:"memory_mib"`
		JobCPUCapUsec uint64 `json:"cpu_cap_usec"`
	} `json:"bootstrap"`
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

func exactKeeperInputs(args []string) (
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
	policyRaw, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-exact-admission.json"))
	if err != nil {
		return spec, expected, err
	}
	profile, err := os.ReadFile(filepath.Join(root, "scripts/ci/test-exact-cold.json"))
	if err != nil {
		return spec, expected, err
	}
	keeper, err := os.ReadFile(filepath.Join(root, "scripts/ci/verify-exact-keeper.py"))
	if err != nil {
		return spec, expected, err
	}
	var policy exactKeeperPolicy
	if err := decodeJSON(policyRaw, &policy); err != nil ||
		policy.Schema != "tetra.verify.exact-admission.v1" {
		return spec, expected, errors.Join(errors.New("invalid exact keeper policy"), err)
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
	expected = admission.ExactBootstrapExpected{
		RunKey: run, Job: exactBootstrapJob, Lane: boot.Lane, KeeperSourceSHA256: keeperSHA,
		CommandSHA256: command, ColdStartNS: start, DeadlineNS: end, Weight: boot.Weight,
		MemoryMiB: boot.MemoryMiB, JobCPUCapUsec: boot.JobCPUCapUsec,
		RunBindingSHA256: exactKeeperHash(root, scratch, run, source, args[4], args[5],
			exactKeeperSHA(policyRaw), exactKeeperSHA(profile), keeperSHA, command),
	}
	return spec, expected, nil
}

func runExactKeeper(args []string) int {
	if err := exactKeeperHandoff(args); err != nil {
		fmt.Fprintln(os.Stderr, "verify exact keeper:", err)
		return 4
	}
	return 2
}

func exactKeeperHandoff(args []string) (returnErr error) {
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
	spec, expected, err := exactKeeperInputs(args)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lease := admission.ExactBootstrapLease{Control: files[0], Scope: files[1],
		Payload: files[2], Leaf: files[3], KeeperSource: files[4], Proof: files[5],
		Verifier: files[6], Expected: expected}
	meter, boot, err := admission.AdoptExactMeter(ctx, spec, lease)
	if err != nil {
		return err
	}
	defer func() {
		_, err := meter.Close()
		returnErr = errors.Join(returnErr, err)
	}()
	if boot.ExactMeter == nil || boot.ExactMeter.Job != exactBootstrapJob ||
		boot.ExactMeter.RunKey != expected.RunKey || boot.ExactMeter.Admitted != 1 ||
		boot.ExactMeter.Released != 2 || boot.Exact == nil || !boot.Exact.Removed {
		return errors.New("adoption did not return the first bootstrap outcome")
	}
	return errors.New("exact compiler, replay and profile authority are not installed")
}
