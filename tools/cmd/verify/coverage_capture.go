//go:build linux

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/explain"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

const coverageBudget = 120 * time.Second

func coverageSelector(args []string) (string, error) {
	if len(args) == 1 {
		arg := args[0]
		split := strings.LastIndex(arg, "/")
		if split != -1 {
			pkg, name := arg[:split], arg[split+1:]
			if (pkg == "./compiler" || strings.HasPrefix(pkg, "./compiler/")) &&
				liveOnlyPackagePattern.MatchString(pkg) && !strings.Contains(pkg, "...") &&
				strings.HasPrefix(name, "Test") && maps.CanonicalTestID(arg) {
				return arg, nil
			}
		}
	}
	return "", errors.New("name one exact top-level compiler test: ./compiler/pkg/TestName")
}

func captureCoverage(root string, args []string) int {
	testID, err := coverageSelector(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify coverage:", err)
		return 4
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, coverageBudget)
	defer cancel()
	record, err := runCoverageCapture(ctx, root, testID)
	var declined *refused
	if errors.As(err, &declined) {
		fmt.Fprintln(os.Stderr, "verify coverage:", err)
		return 4
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify coverage incomplete:", err)
		return 2
	}
	if err := ctx.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "verify coverage incomplete:", err)
		return 2
	}
	if err := writeCoverageObservation(root, record); err != nil {
		fmt.Fprintln(os.Stderr, "verify coverage incomplete:", err)
		return 2
	}
	fmt.Printf("coverage %s: %s; observed in-process Go coverage only; not proof\n",
		record.Run, record.Test)
	return 0
}

func runCoverageCapture(ctx context.Context, root, testID string) (
	record explain.CoverageRecord, resultErr error,
) {
	opts := options{Selectors: []string{testID}}
	tests, manifest, err := selected(root, opts)
	if err != nil {
		return record, err
	}
	if len(tests) != 1 || tests[0].ID() != testID {
		return record, &refused{"coverage requires one indexed top-level compiler test"}
	}
	if err := prepareJobHome(root); err != nil {
		return record, err
	}
	if sealed, err := canUseSlot(root); err != nil || !sealed {
		return record, errors.Join(errors.New("coverage requires a sealed Btrfs slot"), err)
	}
	legacy := os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy"
	executor, err := admission.New(admission.Config{ForceLegacy: legacy})
	if err != nil {
		return record, err
	}
	if reason := executor.Limitation(); reason != "" {
		return record, fmt.Errorf("coverage requires checked process cleanup: %s", reason)
	}
	id, err := newID()
	if err != nil {
		return record, err
	}
	request, err := executor.RegisterRealRequest(id)
	if err != nil {
		return record, err
	}
	defer func() { resultErr = errors.Join(resultErr, request.Close()) }()
	return collectSealedCoverage(ctx, executor, root, id, opts, tests[0], manifest)
}

func collectSealedCoverage(ctx context.Context, executor verifyexec.Executor, root, id string,
	opts options, test selector.Test, manifest slot.Manifest,
) (record explain.CoverageRecord, resultErr error) {
	ctx = slot.WithMetadataHeadroomCheck(ctx, requireSlotMetadataHeadroom)
	s, err := reserve(ctx, root, manifest)
	if err != nil {
		return record, err
	}
	idle := true
	defer func() { resultErr = errors.Join(resultErr, s.release(idle)) }()
	// A coverage run never derives trust or writes a normal run receipt.
	image, err := slot.Capture(ctx, root, s.path, manifest, nil, slot.Quick)
	if image.Created {
		var identityErr error
		s.identity, identityErr = slot.Identity(ctx, s.path)
		idle = identityErr == nil && s.identity != ""
		err = errors.Join(err, identityErr)
	}
	if err != nil || !image.Sealed || !idle {
		return record, errors.Join(errors.New("could not seal coverage slot"), err)
	}
	actual, _, err := selected(s.path, opts)
	if err != nil || !sameTests([]selector.Test{test}, actual) {
		return record, errors.Join(errors.New("selected test changed during capture"), err)
	}
	liveOnly, err := readLiveOnly(s.path)
	if err != nil {
		return record, err
	}
	if entry, found := liveOnly[test.ID()]; found {
		return record, &refused{"coverage cannot run live-only tests in a sealed slot: " + entry.Reason}
	}
	scratch, err := os.MkdirTemp(filepath.Join(root, ".cache/verify"), "coverage-job-")
	if err != nil {
		return record, err
	}
	defer func() {
		if resultErr == nil {
			resultErr = os.RemoveAll(scratch)
		} else {
			resultErr = fmt.Errorf("%w; scratch: %s", resultErr, scratch)
		}
	}()
	env, err := coverageEnvironment(root, s, scratch)
	if err != nil {
		return record, err
	}
	record, err = observeCoverageJob(ctx, executor, s.path, scratch, id, test, env)
	if errors.Is(err, admission.ErrScopeUncertain) {
		idle = false
		return record, fmt.Errorf("coverage slot retained at %s: %w", s.path, err)
	}
	check, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	identity, identityErr := slot.Identity(check, s.path)
	if identityErr != nil || identity != s.identity {
		idle = false
		return record, errors.Join(err, errors.New("could not verify coverage slot"), identityErr)
	}
	sealErr := requireReadOnlySubvolume(check, s.path)
	idle = sealErr == nil
	return record, errors.Join(err, sealErr)
}

func coverageEnvironment(root string, s *reservedSlot, scratch string) ([]string, error) {
	for _, name := range []string{"gotmp", "tmp", "telemetry"} {
		if err := os.Mkdir(filepath.Join(scratch, name), 0o700); err != nil {
			return nil, err
		}
	}
	base := jobEnvironment(root, s.number)
	filtered := base[:0]
	for _, item := range base {
		// Keep caller-supplied test modes and output paths out of this command.
		if !strings.HasPrefix(item, "TETRA_") {
			filtered = append(filtered, item)
		}
	}
	return envWith(filtered, map[string]string{
		"GOTMPDIR": filepath.Join(scratch, "gotmp"), "TMPDIR": filepath.Join(scratch, "tmp"),
		"TEST_TELEMETRY_DIR": filepath.Join(scratch, "telemetry"),
		"GOWORK":             filepath.Join(s.path, "go.work"), "GOFLAGS": "", "GO111MODULE": "on",
		"GOOS": runtime.GOOS, "GOARCH": runtime.GOARCH,
		"GONOPROXY": "", "GOVCS": "*:off",
		"TETRA_VERIFY_IMAGE_ROOT": s.path, "TETRA_VERIFY_ROOT": s.path,
		"TETRA_VERIFY_CACHE_ROOT": filepath.Join(s.path, ".cache/compiler-cache"),
	}), nil
}

func observeCoverageJob(ctx context.Context, executor verifyexec.Executor,
	image, scratch, id string, test selector.Test, env []string,
) (explain.CoverageRecord, error) {
	var record explain.CoverageRecord
	before, err := maps.SourceTree(image, "compiler")
	if err != nil {
		return record, err
	}
	const create = os.O_CREATE | os.O_EXCL
	events, err := os.OpenFile(filepath.Join(scratch, "events.jsonl"), os.O_RDWR|create, 0o600)
	if err != nil {
		return record, err
	}
	defer events.Close()
	stderr, err := os.OpenFile(filepath.Join(scratch, "stderr.log"), os.O_WRONLY|create, 0o600)
	if err != nil {
		return record, err
	}
	defer stderr.Close()
	profile := filepath.Join(scratch, "cover.out")
	args := []string{"go", "test", "-json", "-p=1", "-count=1", "-parallel=1", "-covermode=set",
		"-coverpkg=./compiler/...", "-coverprofile=" + profile,
		"-run=^" + regexp.QuoteMeta(test.Name) + "$", test.Package}
	if err := ctx.Err(); err != nil {
		return record, err
	}
	outcome, err := executor.Run(ctx, verifyexec.Job{RunKey: id, Name: test.ID() + ":coverage",
		Class: "interactive", CompilerWeight: 1, Argv: args, Dir: image, Env: env,
		Stdout: events, Stderr: stderr})
	if err != nil || ctx.Err() != nil {
		return record, errors.Join(err, ctx.Err())
	}
	if outcome.ExitCode != 0 {
		return record, fmt.Errorf("instrumented Go test exited %d", outcome.ExitCode)
	}
	if _, err := events.Seek(0, io.SeekStart); err != nil {
		return record, err
	}
	if err := coveragePassed(events, test); err != nil {
		return record, err
	}
	after, err := maps.SourceTree(image, "compiler")
	if err != nil || after.Digest != before.Digest {
		return record, errors.Join(errors.New("compiler Go source changed during coverage"), err)
	}
	paths := make(map[string]string, len(before.Files))
	for rel := range before.Files {
		paths["tetra_language/"+rel] = rel
	}
	f, err := openCoverageFile(profile, 64<<20)
	if err != nil {
		return record, err
	}
	defer f.Close()
	observed, err := maps.ObserveCoverage(before, f, paths)
	if err != nil || ctx.Err() != nil {
		return record, errors.Join(err, ctx.Err())
	}
	return explain.CoverageRecord{Run: id, Test: test.ID(),
		SourceDigest: before.Digest, Observed: &observed}, nil
}

func coveragePassed(events io.Reader, test selector.Test) error {
	scanner := bufio.NewScanner(events)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	packageID := "tetra_language/" + strings.TrimPrefix(test.Package, "./")
	var started, passed, packagePassed bool
	for scanner.Scan() {
		var event testEvent
		if err := decodeJSON(scanner.Bytes(), &event); err != nil {
			return err
		}
		if event.Package != packageID {
			continue
		}
		if event.Test == test.Name {
			switch event.Action {
			case "run":
				if started {
					return errors.New("instrumented run started the selected test more than once")
				}
				started = true
			case "pass":
				passed = started
			case "skip", "fail":
				return fmt.Errorf("instrumented test ended with %s", event.Action)
			}
		} else if event.Test == "" && event.Action == "pass" {
			packagePassed = true
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if !passed || !packagePassed {
		return errors.New("instrumented run has no matching passing test")
	}
	return nil
}
