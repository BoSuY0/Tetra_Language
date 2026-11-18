//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
)

// A proof can skip a test only when an earlier pass of it was recorded. Recording reruns the
// test under a tracer, so the answer never waits for it: a run that passed starts one detached
// recording run for the long tests it had to run fresh.
const (
	followUpArgument = "_record_follow_up"
	followUpNote     = "background recording started for later reuse: "
	// A shorter test is cheaper to run again than to record and replay: a replay costs one
	// worker build (about 27 s) plus about 10 s for each test.
	followUpMinSeconds = 45.0
	// One recording run names at most this much summed test time.
	followUpMaxSeconds = 600.0
	// After a recording, a test is recorded again at the earliest after this wait.
	followUpRepeatWait = 10 * time.Minute
	// A test that cannot be recorded is tried again after this wait.
	followUpRefusedWait = 24 * time.Hour
	followUpKeep        = 7 * 24 * time.Hour
	followUpMaxBudget   = time.Hour
)

type followUpAttempt struct {
	Time  time.Time `json:"time"`
	Run   string    `json:"run,omitempty"`
	Image string    `json:"image,omitempty"`
	// Outcome is "recorded", "unrecordable" (a property of the test) or "missed".
	Outcome string `json:"outcome"`
	Detail  string `json:"detail,omitempty"`
}

type followUpState struct {
	Schema string                     `json:"schema"`
	Tests  map[string]followUpAttempt `json:"tests"`
}

type followUpPlan struct {
	tests  []string
	budget time.Duration
}

func followUpDir(root string) string { return filepath.Join(root, ".cache/verify/follow-up") }

func readFollowUpState(root string) followUpState {
	state := followUpState{Schema: "tetra.verify.follow_up.v1", Tests: map[string]followUpAttempt{}}
	raw, err := os.ReadFile(filepath.Join(followUpDir(root), "state.json"))
	if err != nil {
		return state
	}
	var stored followUpState
	if decodeJSON(raw, &stored) != nil || stored.Schema != state.Schema || stored.Tests == nil {
		return state
	}
	return stored
}

func writeFollowUpState(root string, state followUpState, now time.Time) error {
	for test, attempt := range state.Tests {
		if now.Sub(attempt.Time) > followUpKeep {
			delete(state.Tests, test)
		}
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(followUpDir(root), "state.json")
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// planFollowUp names the tests of a passed run that ran fresh, took long enough to matter and
// had no record a proof could use. It never names a test for a run that asked for a recording,
// a fresh run or mutation.
func planFollowUp(opts options, status string, results []ledger.Result, jobs []job,
	decisions []proof.Decision, image string, state followUpState, now time.Time) followUpPlan {
	if opts.Record || opts.Fresh || opts.Mutate || status != "passed" || image == "" {
		return followUpPlan{}
	}
	single := map[string]bool{}
	for _, job := range jobs {
		if len(job.tests) == 1 && !strings.Contains(job.tests[0].Name, "/") {
			single[job.tests[0].ID()] = true
		}
	}
	proven := map[string]bool{}
	for _, decision := range decisions {
		proven[decision.Test] = proven[decision.Test] || decision.WouldSkip
	}
	blocked := approvedSkipBranches(results)
	var chosen []ledger.Result
	for _, result := range results {
		if result.Status != "passed" || result.Proof != "" || result.Seconds < followUpMinSeconds ||
			!single[result.ID] || proven[result.ID] || blocked[result.ID] {
			continue
		}
		if attempt, tried := state.Tests[result.ID]; tried {
			age := now.Sub(attempt.Time)
			switch {
			case attempt.Outcome == "unrecordable" && age < followUpRefusedWait:
				continue
			case attempt.Outcome == "recorded" && attempt.Image == image:
				// The record is of this very tree and still proved nothing.
				continue
			case age < followUpRepeatWait:
				continue
			}
		}
		chosen = append(chosen, result)
	}
	sort.SliceStable(chosen, func(i, j int) bool {
		if chosen[i].Seconds != chosen[j].Seconds {
			return chosen[i].Seconds > chosen[j].Seconds
		}
		return chosen[i].ID < chosen[j].ID
	})
	var plan followUpPlan
	total := 0.0
	for _, result := range chosen {
		if len(plan.tests) != 0 && total+result.Seconds > followUpMaxSeconds {
			continue
		}
		plan.tests = append(plan.tests, result.ID)
		total += result.Seconds
	}
	if len(plan.tests) != 0 {
		// The run repeats each test fresh and then once more under the tracer.
		plan.budget = min(followUpMaxBudget,
			10*time.Minute+time.Duration(4*total*float64(time.Second)))
	}
	return plan
}

func followUpDisabled(environment []string) bool {
	for _, item := range environment {
		if item == "TETRA_VERIFY_FOLLOW_UP=off" {
			return true
		}
	}
	return false
}

// followUpBusy reports whether a recording run already holds the single-instance lock.
func followUpBusy(root string) bool {
	fd, err := syscall.Open(filepath.Join(followUpDir(root), "lock"),
		syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return false
	}
	defer syscall.Close(fd)
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	_ = syscall.Flock(fd, syscall.LOCK_UN)
	return false
}

func followUpNames(tests []string) string {
	names := make([]string, 0, len(tests))
	for _, test := range tests {
		names = append(names, test[strings.LastIndexByte(test, '/')+1:])
	}
	return strings.Join(names, ", ")
}

var followUpCommand = func(executable, run string, plan followUpPlan) *exec.Cmd {
	args := append([]string{followUpArgument, run, plan.budget.String()}, plan.tests...)
	return exec.Command(executable, args...)
}

var spawnRecordFollowUp = startRecordFollowUp

// startRecordFollowUp starts the detached recording run with the environment the triggering
// client had, so its records bind to the same environment as an ordinary run.
func startRecordFollowUp(root, run string, plan followUpPlan, environment []string) error {
	dir := followUpDir(root)
	for _, path := range []string{root, filepath.Join(root, ".cache"),
		filepath.Join(root, ".cache/verify"), dir} {
		if err := canonicalOptionalDirectory(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fd, err := syscall.Open(filepath.Join(dir, run+".log"),
		syscall.O_CREAT|syscall.O_WRONLY|syscall.O_APPEND|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0o600)
	if err != nil {
		return err
	}
	log := os.NewFile(uintptr(fd), "follow-up-log")
	defer log.Close()
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := followUpCommand(executable, run, plan)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, log, log
	cmd.Env = append(append([]string(nil), environment...), "TETRA_VERIFY_ROOT="+root)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// runRecordFollowUp is the detached helper: one at a time, at the lowest CPU and I/O priority,
// it runs `verify run --record` for the named tests and notes what each recording gave.
func runRecordFollowUp(root, trigger string, args []string) int {
	budget, err := time.ParseDuration(args[0])
	tests := args[1:]
	if err != nil || budget <= 0 || budget > followUpMaxBudget || len(tests) == 0 {
		fmt.Fprintln(os.Stderr, "follow-up: invalid request")
		return 4
	}
	dir := followUpDir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "follow-up:", err)
		return 2
	}
	fd, err := syscall.Open(filepath.Join(dir, "lock"),
		syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "follow-up:", err)
		return 2
	}
	defer syscall.Close(fd)
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Println("follow-up: another recording run is active; nothing started")
			return 0
		}
		fmt.Fprintln(os.Stderr, "follow-up:", err)
		return 2
	}
	defer syscall.Flock(fd, syscall.LOCK_UN)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if syscall.Getpgrp() != os.Getpid() {
		fmt.Fprintln(os.Stderr, "follow-up is not in its own process group")
		return 2
	}
	// The recording run and every job under it inherit both priorities.
	if err := syscall.Setpriority(syscall.PRIO_PGRP, 0, 19); err != nil {
		fmt.Fprintln(os.Stderr, "follow-up nice:", err)
		return 2
	}
	// Linux IOPRIO_WHO_PGRP=2, IOPRIO_CLASS_IDLE=3.
	if _, _, errno := syscall.Syscall(syscall.SYS_IOPRIO_SET, 2, 0, 3<<13); errno != 0 {
		fmt.Fprintln(os.Stderr, "follow-up I/O priority:", errno)
		return 2
	}
	fmt.Printf("follow-up of run %s: recording %s\n", trigger, strings.Join(tests, ", "))
	var run string
	code := startRun(root, options{Selectors: tests, Budget: budget, Record: true}, time.Now(),
		func(id string) { run = id })
	now := time.Now()
	state := readFollowUpState(root)
	for test, attempt := range followUpOutcome(root, run, tests, code, now) {
		state.Tests[test] = attempt
		fmt.Printf("follow-up: %s: %s %s\n", test, attempt.Outcome, attempt.Detail)
	}
	if err := writeFollowUpState(root, state, now); err != nil {
		fmt.Fprintln(os.Stderr, "follow-up state:", err)
		return 2
	}
	return 0
}

// followUpOutcome reads what the recording run gave each test. Only a passed, readable receipt
// with a recorded pass and a usable input map counts as recorded.
func followUpOutcome(root, run string, tests []string, code int,
	now time.Time) map[string]followUpAttempt {
	result := map[string]followUpAttempt{}
	missed := func(detail string) map[string]followUpAttempt {
		for _, test := range tests {
			result[test] = followUpAttempt{Time: now, Run: run, Outcome: "missed", Detail: detail}
		}
		return result
	}
	if run == "" {
		return missed(fmt.Sprintf("the recording run did not start (exit %d)", code))
	}
	dir, err := runDir(root, run)
	if err != nil {
		return missed(err.Error())
	}
	receipt, err := ledger.ReadReceipt(dir)
	if err != nil {
		return missed("the recording run has no readable receipt")
	}
	if receipt.Status != "passed" {
		return missed("the recording run ended " + receipt.Status)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return missed(err.Error())
	}
	events, err := decodeJSONObjects[ledger.Event](raw)
	if err != nil {
		return missed("the recording run has no readable ledger")
	}
	recorded, inputs, refused := map[string]bool{}, map[string]string{}, map[string]string{}
	for _, event := range events {
		switch event.Kind {
		case "recorded_pass":
			recorded[event.Test] = true
		case "record_input_map":
			inputs[event.Test] = event.Status
		case "record_refused":
			refused[event.Test] = event.Detail
		}
	}
	for _, test := range tests {
		attempt := followUpAttempt{Time: now, Run: run, Image: receipt.Image, Outcome: "missed",
			Detail: "the recording run did not record this test"}
		switch {
		case refused[test] != "":
			attempt.Outcome, attempt.Detail = "unrecordable", refused[test]
		case recorded[test] && inputs[test] == "incomplete":
			attempt.Outcome, attempt.Detail = "unrecordable", "the recorded input map is incomplete"
		case recorded[test]:
			attempt.Outcome, attempt.Detail = "recorded", ""
		}
		result[test] = attempt
	}
	return result
}
