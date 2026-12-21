// Command verify runs only the tests named by its caller.
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/native"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

const noRetainPassNeedsSlot = "--no-retain-pass requires a sealed Btrfs slot"
const namedDefaultBudget = 120 * time.Second

type options struct {
	Selectors    []string         `json:"selectors"`
	Budget       time.Duration    `json:"budget"`
	FailFast     bool             `json:"fail_fast"`
	Record       bool             `json:"record"`
	Fresh        bool             `json:"fresh"`
	Mutate       bool             `json:"mutate"`
	JSONL        bool             `json:"jsonl"`
	NoWait       bool             `json:"no_wait"`
	Run          string           `json:"run,omitempty"`
	OwnPaths     []string         `json:"own_paths,omitempty"`
	NoRetainPass bool             `json:"no_retain_pass,omitempty"`
	RetainPass   bool             `json:"retain_pass,omitempty"`
	GraphInputs  bool             `json:"graph_inputs,omitempty"`
	QuickRun     *quickRunBinding `json:"advisory_quick,omitempty"`
}

type spec struct {
	Root              string                   `json:"root"`
	ID                string                   `json:"id"`
	Options           options                  `json:"options"`
	Tests             []selector.Test          `json:"tests,omitempty"`
	Manifest          *slot.Manifest           `json:"manifest,omitempty"`
	PreflightWarnings []string                 `json:"preflight_warnings,omitempty"`
	LiveOnly          map[string]liveOnlyEntry `json:"live_only"`
	NeedsDerivedTrust bool                     `json:"needs_derived_trust,omitempty"`
	Subscriber        string                   `json:"subscriber,omitempty"`
	InvocationStarted time.Time                `json:"invocation_started,omitempty"`
	PreflightSeconds  float64                  `json:"preflight_seconds,omitempty"`
	shared            *sharedExecution
	followUp          *followUpPlan
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) != 0 && args[0] == trust.ObserveWorkerArg {
		if err := trust.RunObservedWorker(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "observe trust:", err)
			return 2
		}
		return 0
	}
	if len(args) != 0 && args[0] == "_exact_keeper" {
		return runExactKeeper(args[1:])
	}
	if len(args) != 0 && args[0] == "_exact_keeper_control" {
		return runExactKeeperControl(args[1:])
	}
	if len(args) != 0 && args[0] == "_exact_capture_worker" {
		return runExactCaptureWorker(args[1:])
	}
	invocationStarted := time.Now()
	root := os.Getenv("TETRA_VERIFY_ROOT")
	if root == "" {
		out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, "verify: cannot find repository root")
			return 2
		}
		root = strings.TrimSpace(string(out))
	}
	if len(args) == 2 && args[0] == "_owner" {
		if !readyJobHome(root) {
			return 2
		}
		return owner(root, args[1])
	}
	if len(args) == 1 && args[0] == "_clean_retired" {
		return runRetiredCleaner(root)
	}
	if len(args) >= 3 && args[0] == followUpArgument {
		if !readyJobHome(root) {
			return 2
		}
		return runRecordFollowUp(root, args[1], args[2:])
	}
	if len(args) == 0 {
		usage()
		return 4
	}
	terseShow := args[0] == "show" && slices.Contains(args[1:], "--failures") &&
		!slices.Contains(args[1:], "--jsonl")
	if (args[0] == "run" || args[0] == "show") && !terseShow {
		if err := recoverNotices(root, ""); err != nil {
			fmt.Fprintln(os.Stderr, "notice recovery:", err)
		}
		if subscriber := os.Getenv("TETRA_VERIFY_SUBSCRIBER"); subscriber != "" {
			jsonl := false
			for _, arg := range args {
				jsonl = jsonl || arg == "--jsonl"
			}
			if err := replayNotices(root, subscriber, os.Stdout, jsonl); err != nil {
				fmt.Fprintln(os.Stderr, "notice replay:", err)
			}
		}
	}
	switch args[0] {
	case "native":
		return native.Run(root, args[1:], os.Stdout, os.Stderr)
	case "full":
		code := runFull(root, args[1:])
		launchRetiredCleaner(root)
		return code
	case "accept-commit":
		return acceptCommit(root, args[1:], os.Stdout, os.Stderr)
	case "run":
		opts, err := parseOptions(args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 4
		}
		if opts.Run != "" {
			if len(opts.Selectors) != 0 || len(opts.OwnPaths) != 0 || opts.Record ||
				opts.Mutate || opts.Fresh {
				fmt.Fprintln(os.Stderr, "--run cannot include selectors, owned paths, "+
					"--record, --mutate or --fresh")
				return 4
			}
			return show(root, opts.Run, false, opts.JSONL, !opts.NoWait)
		}
		if opts.Record {
			for _, name := range []string{"TETRA_TEST_ENTRY_LEDGER", "TETRA_TEST_ENTRY_TEST"} {
				if _, set := os.LookupEnv(name); set {
					fmt.Fprintln(os.Stderr, "entry-ledger variables are reserved by --record")
					return 4
				}
			}
		}
		if !readyJobHome(root) {
			return 2
		}
		return start(root, opts, invocationStarted)
	case "restamp":
		if len(args) != 2 || args[1] != "--plan" {
			usage()
			return 4
		}
		lock := filepath.Join(root, ".cache/memory-w3-20261011/locks/trust.lock")
		plan, err := trust.Inspect(root, lock)
		if err != nil {
			fmt.Fprintln(os.Stderr, "trust plan:", err)
			return 2
		}
		return printTrustPlan(os.Stdout, plan)
	case "images":
		return showImages(root, args[1:])
	case "recover-slot":
		return recoverSlot(root, args[1:], os.Stdout, os.Stderr)
	case "explain":
		return explainSubject(root, args[1:])
	case "plan-quick":
		return planQuick(root, args[1:], os.Stdout, os.Stderr)
	case "plan-quick-named":
		return planQuickNamed(root, args[1:], os.Stdout, os.Stderr)
	case "plan-full":
		return planFull(root, args[1:], os.Stdout, os.Stderr)
	case "nested-inventory":
		return printNestedInventory(root, args[1:], os.Stdout, os.Stderr)
	case "reconcile-line-break":
		return reconcileLineBreak(root, args[1:], os.Stdout, os.Stderr)
	case "reconcile-bidi-character":
		return reconcileBidiCharacter(root, args[1:], os.Stdout, os.Stderr)
	case "draft-go-roster":
		return draftGoRoster(root, args[1:], os.Stdout, os.Stderr)
	case "reconcile-go-roster":
		return reconcileGoRoster(root, args[1:], os.Stdout, os.Stderr)
	case "enumerate-go-roster":
		return enumerateGoRoster(root, args[1:], os.Stdout, os.Stderr, runDraftGo)
	case "run-quick":
		return runQuick(root, args[1:], invocationStarted, os.Stdout, os.Stderr)
	case "coverage":
		return captureCoverage(root, args[1:])
	case "memory":
		return failureMemory(root, args[1:])
	case "rank":
		return rankHistory(root, args[1:])
	case "reuse":
		return reuseReport(root, args[1:])
	case "repro":
		if len(args) > 1 && args[1] == "--test-all" {
			return reproTestAll(root, args[2:], os.Stdout, os.Stderr)
		}
		if !readyJobHome(root) {
			return 2
		}
		return repro(root, args[1:])
	case "bisect":
		if !readyJobHome(root) {
			return 2
		}
		return bisectImages(root, args[1:])
	case "watch":
		if !readyJobHome(root) {
			return 2
		}
		code := watch(root, args[1:])
		launchRetiredCleaner(root)
		return code
	case "show":
		if len(args) < 2 || len(args) > 4 {
			usage()
			return 4
		}
		failures, jsonl := false, false
		for _, arg := range args[2:] {
			switch arg {
			case "--failures":
				failures = true
			case "--jsonl":
				jsonl = true
			default:
				fmt.Fprintln(os.Stderr, "unknown option:", arg)
				return 4
			}
		}
		return show(root, args[1], failures, jsonl, false)
	default:
		usage()
		return 4
	}
}

func readyJobHome(root string) bool {
	if err := prepareJobHome(root); err != nil {
		fmt.Fprintln(os.Stderr, "verify job environment:", err)
		return false
	}
	return true
}

func usage() {
	fmt.Fprintln(os.Stderr, "       verify native run|history|repro|bisect|mutate|property")
	fmt.Fprintln(os.Stderr, "usage: verify run <selector>... [--budget=120s] [--fail-fast]"+
		" [--record] [--fresh [--no-retain-pass]] [--retain-pass] [--mutate]"+
		" [--jsonl] [--no-wait] [--graph-inputs] [--own PATH] [--run=ID]")
	fmt.Fprintln(os.Stderr, "       verify full [--cold] [--maps] [--allow-long] [--mutants]"+
		" [--detection-matrix] [--max-mutants=N] [--mutation-time=D] [--retain-memory-evidence]")
	fmt.Fprintln(os.Stderr, "       verify accept-commit <run> [--tree REF] [--release]")
	fmt.Fprintln(os.Stderr, "       verify show <run> [--failures] [--jsonl]")
	fmt.Fprintln(os.Stderr, "       verify restamp --plan")
	fmt.Fprintln(os.Stderr, "       verify images")
	fmt.Fprintln(os.Stderr, "       verify recover-slot <1-4>")
	fmt.Fprintln(os.Stderr, "       verify explain <file-or-function>")
	fmt.Fprintln(os.Stderr, "       verify plan-quick --base REF --head REF")
	fmt.Fprintln(os.Stderr, "       verify plan-quick-named --base REF --head REF")
	fmt.Fprintln(os.Stderr,
		"       verify plan-full --approved SHA --head SHA --attempt ID [--nested]")
	fmt.Fprintln(os.Stderr, "       verify nested-inventory --approved SHA --profile PROFILE")
	fmt.Fprintln(os.Stderr, "       verify reconcile-line-break --help")
	fmt.Fprintln(os.Stderr, "       verify reconcile-bidi-character --help")
	fmt.Fprintln(os.Stderr, "       verify draft-go-roster --approved SHA --package DIRECTORY")
	fmt.Fprintln(os.Stderr, "       verify reconcile-go-roster --approved SHA --head SHA"+
		" --enumeration FILE --enumeration-sha256 SHA --draft FILE")
	fmt.Fprintln(os.Stderr, "       verify enumerate-go-roster --approved SHA --toolchain-cache DIR")
	fmt.Fprintln(os.Stderr, "       verify run-quick --base REF --head REF")
	fmt.Fprintln(os.Stderr, "       verify coverage <compiler-package/TestName>")
	fmt.Fprintln(os.Stderr, "       verify memory <run> <test-id> | verify rank")
	fmt.Fprintln(os.Stderr, "       verify reuse")
	fmt.Fprintln(os.Stderr, "       verify repro <run> <test-id>")
	fmt.Fprintln(os.Stderr, "       verify bisect <test-id> <passing-run> [runs...] <failing-run>")
	fmt.Fprintln(os.Stderr, "       verify watch <selector>...")
}

func parseOptions(args []string) (options, error) {
	o := options{Budget: namedDefaultBudget}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--fail-fast":
			o.FailFast = true
		case arg == "--record":
			o.Record = true
		case arg == "--fresh":
			o.Fresh = true
		case arg == "--no-retain-pass":
			o.NoRetainPass = true
		case arg == "--retain-pass":
			o.RetainPass = true
		case arg == "--graph-inputs":
			o.GraphInputs = true
		case arg == "--mutate":
			o.Mutate = true
		case arg == "--jsonl":
			o.JSONL = true
		case arg == "--no-wait":
			o.NoWait = true
		case arg == "--own":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return o, errors.New("--own requires a repository-relative path")
			}
			i++
			o.OwnPaths = append(o.OwnPaths, args[i])
		case strings.HasPrefix(arg, "--own="):
			path := strings.TrimPrefix(arg, "--own=")
			if path == "" {
				return o, errors.New("--own requires a repository-relative path")
			}
			o.OwnPaths = append(o.OwnPaths, path)
		case strings.HasPrefix(arg, "--budget="):
			d, err := time.ParseDuration(strings.TrimPrefix(arg, "--budget="))
			if err != nil || d <= 0 {
				return o, errors.New("budget must be a positive duration")
			}
			o.Budget = d
		case strings.HasPrefix(arg, "--run="):
			o.Run = strings.TrimPrefix(arg, "--run=")
			if o.Run == "" {
				return o, errors.New("--run requires a run ID")
			}
		case strings.HasPrefix(arg, "-"):
			return o, fmt.Errorf("unknown option %s", arg)
		default:
			o.Selectors = append(o.Selectors, arg)
		}
	}
	if err := o.validatePassRetention(); err != nil {
		return o, err
	}
	if len(o.Selectors) == 0 && o.Run == "" {
		return o, errors.New("at least one selector is required")
	}
	return o, nil
}

func (o options) validatePassRetention() error {
	if !o.NoRetainPass {
		return nil
	}
	if o.RetainPass {
		return errors.New("--retain-pass cannot be combined with --no-retain-pass")
	}
	if !o.Fresh {
		return errors.New("--no-retain-pass requires --fresh")
	}
	if o.Record || o.Mutate || len(o.OwnPaths) != 0 || o.Run != "" {
		return errors.New("--no-retain-pass cannot be combined with --record, --mutate, --own or --run")
	}
	return nil
}

func newID() (string, error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(nonce[:]), nil
}

func runDir(root, id string) (string, error) {
	if len(id) != 32 || id[8] != 'T' || id[15] != '-' {
		return "", errors.New("invalid run ID")
	}
	for i, c := range id {
		if i == 8 || i == 15 {
			continue
		}
		if !(c >= '0' && c <= '9') && !(i > 15 && c >= 'a' && c <= 'f') {
			return "", errors.New("invalid run ID")
		}
	}
	return filepath.Join(root, ".cache/verify/runs", id), nil
}

func start(root string, opts options, invocationStarted time.Time) int {
	return startRun(root, opts, invocationStarted, nil)
}

// startRun tells started the run ID as soon as the run has one.
func startRun(root string, opts options, invocationStarted time.Time, started func(string)) int {
	preflightStarted := time.Now()
	tests, manifest, liveOnly, warnings, err := checkRequest(root, opts)
	preflightSeconds := time.Since(preflightStarted).Seconds()
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, "preflight:", warning)
	}
	if err != nil {
		var refusal *refused
		if errors.As(err, &refusal) {
			fmt.Fprintln(os.Stderr, refusal, "\nran: none; skipped: none")
			return 4
		}
		fmt.Fprintln(os.Stderr, err, "\nran: none; skipped: none")
		return 2
	}
	id, err := newID()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if started != nil {
		started(id)
	}
	dir, _ := runDir(root, id)
	if err = os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err = os.Mkdir(dir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	b, err := json.Marshal(spec{Root: root, ID: id, Options: opts, Tests: tests,
		Manifest: &manifest, LiveOnly: liveOnly, PreflightWarnings: warnings,
		NeedsDerivedTrust: len(warnings) != 0,
		Subscriber:        subscriberID(id), InvocationStarted: invocationStarted,
		PreflightSeconds: preflightSeconds})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err = os.WriteFile(filepath.Join(dir, "request.json"), b, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer readyR.Close()
	eventR, eventW, err := os.Pipe()
	if err != nil {
		readyW.Close()
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer eventR.Close()
	log, err := os.OpenFile(filepath.Join(dir, "owner.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		readyW.Close()
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer log.Close()
	child := exec.Command(executable, "_owner", id)
	child.Dir, child.Stdout, child.Stderr = root, log, log
	child.Env = append(runEnvironment(os.Environ()), "TETRA_VERIFY_ROOT="+root)
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	child.ExtraFiles = []*os.File{readyW, eventW}
	if err = child.Start(); err != nil {
		readyW.Close()
		eventW.Close()
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	readyW.Close()
	eventW.Close()
	ready := make([]byte, 1)
	if _, err = io.ReadFull(readyR, ready); err != nil || ready[0] != 1 {
		_ = child.Wait()
		fmt.Fprintln(os.Stderr, "verify: owner did not start; inspect", filepath.Join(dir, "owner.log"))
		return 2
	}
	if opts.QuickRun != nil {
		_, _ = io.Copy(io.Discard, eventR)
		_ = child.Wait()
		launchRetiredCleaner(root)
		return child.ProcessState.ExitCode()
	}
	if opts.JSONL {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"event": "run", "id": id,
			"status": "running", "planned": opts.Selectors, "ran": []string{}, "skipped": []string{}})
	} else {
		fmt.Printf("run %s: running; planned: %s; ran: none yet; skipped: none; "+
			"details: verify show %s\n", id, strings.Join(opts.Selectors, ", "), id)
	}
	if opts.NoWait {
		_ = child.Process.Release()
		return 3
	}
	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		s := bufio.NewScanner(eventR)
		s.Buffer(make([]byte, 4096), 4<<20)
		for s.Scan() {
			if opts.JSONL {
				fmt.Println(s.Text())
				continue
			}
			var e struct {
				Event   string         `json:"event"`
				Failure answer.Failure `json:"failure"`
			}
			if decodeJSON(s.Bytes(), &e) == nil && e.Event == "failure" {
				fmt.Printf("failed: %s", e.Failure.Test)
				if e.Failure.Summary != "" {
					fmt.Printf(" — %s", e.Failure.Summary)
				}
				fmt.Printf(" (log: %s)\n", e.Failure.Log)
			}
		}
	}()
	_ = child.Wait()
	<-streamDone
	showStarted := time.Now()
	code := showReceipt(root, id, false, opts.JSONL, false, true)
	phaseLog, phaseErr := ledger.Open(filepath.Join(dir, "phase-events.jsonl"))
	if phaseErr == nil {
		_ = phaseLog.Append(ledger.TimedEvent{Time: time.Now(), Kind: "response_display",
			Seconds: time.Since(showStarted).Seconds()})
		_ = phaseLog.Close()
	}
	launchRetiredCleaner(root)
	return code
}

func show(root, id string, failures, jsonl, wait bool) int {
	return showReceipt(root, id, failures, jsonl, wait, false)
}

func showReceipt(root, id string, failures, jsonl, wait, compact bool) int {
	dir, err := runDir(root, id)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	var req spec
	if raw, readErr := os.ReadFile(filepath.Join(dir, "request.json")); readErr == nil {
		_ = decodeJSON(raw, &req)
	}
	subscriber := req.Subscriber
	if subscriber == "" {
		subscriber = id
	}
	if !failures || jsonl {
		if err := replayNotices(root, subscriber, os.Stdout, jsonl); err != nil {
			fmt.Fprintln(os.Stderr, "notice replay:", err)
		}
	}
	f, err := os.OpenFile(filepath.Join(dir, "owner.lock"), os.O_RDWR, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "run not found:", id)
		return 4
	}
	defer f.Close()
	mode := syscall.LOCK_EX
	if !wait {
		mode |= syscall.LOCK_NB
	}
	if err = syscall.Flock(int(f.Fd()), mode); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			if jsonl {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"run": id, "status": "running",
					"ran": []string{}, "skipped": []string{}})
			} else {
				fmt.Printf("run %s: running; ran: pending; skipped: none\n", id)
			}
			return 3
		}
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	r, err := ledger.ReadReceipt(dir)
	if err != nil {
		if jsonl {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"run": id, "status": "incomplete", "error": err.Error(), "results": r.Results,
			})
		} else {
			fmt.Printf("run %s: incomplete (%v)\n", id, err)
			if failures {
				return 2
			}
			if len(r.Results) == 0 {
				fmt.Println("ran: unknown; skipped: unknown")
			}
			for _, result := range r.Results {
				fmt.Printf("%s: %s", result.ID, result.Status)
				if result.Proof != "" {
					fmt.Printf(" (proof: %s)", result.Proof)
				}
				fmt.Println()
			}
		}
		return 2
	}
	if jsonl {
		_ = json.NewEncoder(os.Stdout).Encode(r)
	} else {
		fmt.Printf("run %s: %s; image %s (%s)\n", id, r.Status, r.Image, r.ImageKind)
		if r.PassImageOmitted && r.Status == "passed" {
			fmt.Println("note: passing image was not retained; use --retain-pass to keep it")
		}
		if failures {
			showFailures(dir, r.Results)
		} else {
			if allApprovedSkips(r.Results) {
				fmt.Println("nothing ran")
			}
			if r.SoakForm != "" {
				fmt.Println(soakFormDescription(r.SoakForm))
			}
			if r.GitTree != "" {
				fmt.Println("captured Git tree:", r.GitTree)
			}
			if len(r.Results) == 0 {
				fmt.Println("ran: none")
			}
			skipped := false
			for _, result := range r.Results {
				skipped = skipped || result.Status == "skipped" || result.Status == "skipped (no proof)" ||
					result.Status == "approved-skip"
				fmt.Printf("%s: %s", result.ID, result.Status)
				if result.Proof != "" {
					fmt.Printf(" (proof: %s)", result.Proof)
				}
				if result.Detail != "" {
					fmt.Printf(" — %s", result.Detail)
				}
				fmt.Println()
			}
			if !skipped {
				fmt.Println("skipped: none")
			}
			printReceiptWarnings(os.Stdout, r.Warnings, id, compact)
			fmt.Println("unchecked:", r.Unchecked)
		}
	}
	if !failures || jsonl {
		showColdMutationReport(os.Stdout, dir, jsonl)
	}
	switch r.Status {
	case "passed":
		return 0 // ReadReceipt validated fresh passes and enforced proofs.
	case "failed":
		return 1
	case "refused":
		return 4
	default:
		return 2
	}
}

func allApprovedSkips(results []ledger.Result) bool {
	if len(results) == 0 {
		return false
	}
	for _, result := range results {
		if result.Status != "approved-skip" {
			return false
		}
	}
	return true
}

func printReceiptWarnings(w io.Writer, warnings []string, id string, compact bool) {
	shadowDetails := 0
	quickLimits := 0
	for _, warning := range warnings {
		if compact && standingQuickLimit(warning) {
			quickLimits++
			continue
		}
		if compact && routineShadowWarning(warning) {
			shadowDetails++
			continue
		}
		if compact && quietShadowSummary(warning) {
			continue
		}
		if strings.HasPrefix(warning, followUpNote) {
			fmt.Fprintln(w, "note:", warning)
			continue
		}
		fmt.Fprintln(w, "warning:", warning)
	}
	if quickLimits != 0 {
		plural := "s"
		if quickLimits == 1 {
			plural = ""
		}
		fmt.Fprintf(w, "limits of a quick run: %d note%s; see verify show %s\n",
			quickLimits, plural, id)
	}
	if shadowDetails != 0 {
		plural := "s"
		if shadowDetails == 1 {
			plural = ""
		}
		fmt.Fprintf(w, "warning: %d shadow test detail%s; see verify show %s\n",
			shadowDetails, plural, id)
	}
}

func standingQuickLimit(warning string) bool {
	switch warning {
	case "trust is derived in the sealed slot; verify live stamps before committing",
		"capture can combine concurrent live edits; not a full-check receipt",
		"quick identity uses Git's dirty-file detection; " +
			"metadata collisions or transient edits may be missed",
		"writable inputs are checked before and after tests; " +
			"a temporary change restored between checks is not detected",
		"proof rules run in shadow; no rule can skip a test":
		return true
	default:
		return false
	}
}

func routineShadowWarning(warning string) bool {
	if !strings.HasPrefix(warning, "shadow ./") {
		return false
	}
	_, reason, ok := strings.Cut(warning, ": ")
	if !ok {
		return false
	}
	const absent = "no authenticated fresh baseline record"
	if reason == absent || reason == "directory-lookup fingerprint predates version 2; record again" ||
		reason == "native execution is not established by the input observation" {
		return true
	}
	const prefix = absent + "; replay not consulted: replay provenance or execution inputs are " +
		"incomplete: no recorded pass; test import closure is unavailable; " +
		"process classification is unavailable"
	rest, ok := strings.CutPrefix(reason, prefix)
	if !ok {
		return false
	}
	rest = strings.TrimPrefix(rest, "; expected replay time is not measured")
	rest, ok = strings.CutPrefix(rest, " (test ")
	if !ok {
		return false
	}
	rest, ok = strings.CutSuffix(rest, "s)")
	if !ok {
		return false
	}
	test, replay, ok := strings.Cut(rest, "s, replay ")
	if !ok {
		return false
	}
	_, testErr := strconv.ParseFloat(test, 64)
	_, replayErr := strconv.ParseFloat(replay, 64)
	return testErr == nil && replayErr == nil
}

func quietShadowSummary(warning string) bool {
	for _, prefix := range []string{"shadow N1 exact repeat:", "shadow N2 changed code not reached:",
		"shadow N3 equal output:"} {
		if strings.HasPrefix(warning, prefix) &&
			(strings.HasSuffix(warning, "differences: 0") ||
				strings.HasSuffix(warning, "differences: not compared")) {
			return true
		}
	}
	return false
}

func showFailures(dir string, results []ledger.Result) {
	path := filepath.Join(dir, "results.jsonl")
	var digests []answer.Failure
	var sealedWrites map[string]string
	if f, err := os.Open(path); err == nil {
		digests, err = answer.ReadFailures(f, path)
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr == nil {
			sealedWrites = readSealedWrites(f)
		}
		_ = f.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, "failure digest:", err)
		}
	}
	for _, result := range results {
		if result.Status == "incomplete" && strings.HasPrefix(result.Detail, "live-only:") {
			fmt.Printf("incomplete: %s — %s\n", result.ID, result.Detail)
			continue
		}
		if result.Status != "failed" {
			continue
		}
		summary := result.Detail
		for _, digest := range digests {
			if (digest.Test == result.ID || strings.HasPrefix(digest.Test, result.ID+"/")) &&
				digest.Summary != "" {
				summary = digest.Summary
				break
			}
		}
		if hint := sealedWriteFor(sealedWrites, result.ID); hint != "" {
			summary = hint
		}
		if summary == "" {
			summary = "failure details unavailable"
		}
		line, _, _ := strings.Cut(summary, "\n")
		fmt.Printf("failure: %s — %s (log: %s)\n", result.ID, strings.TrimSpace(line), path)
	}
}
