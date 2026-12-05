package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/envpolicy"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/slot"
)

type job struct {
	packagePath  string
	tests        []selector.Test
	pattern      string
	estimate     time.Duration
	checkedInput quickNamedCheckedInput
	parallelGo   bool
}

func (j job) compilerWeight() int {
	if j.parallelGo {
		return 2
	}
	return 1
}

const quickWorkers = 4

func makeJobs(tests []selector.Test, manifest slot.Manifest) ([]job, error) {
	return planJobs(tests, manifest, false)
}

func (o options) planJobs(tests []selector.Test, manifest slot.Manifest) ([]job, error) {
	// Keep the separate execution paths for proof, observation and reproduction.
	group := !o.Record && !o.Mutate && !o.FailFast && o.QuickRun == nil && len(o.OwnPaths) == 0
	return planJobs(tests, manifest, group)
}

func planJobs(tests []selector.Test, manifest slot.Manifest, groupPackages bool) ([]job, error) {
	groups := map[string][]selector.Test{}
	parents := map[string]bool{}
	for _, t := range tests {
		if !strings.Contains(t.Name, "/") {
			parents[t.ID()] = true
		}
	}
	for _, t := range tests {
		// A named parent already runs its named subtests. Keep both in its receipt.
		top, _, sub := strings.Cut(t.Name, "/")
		key := t.ID()
		if groupPackages && (!sub || parents[t.Package+"/"+top]) {
			key = "package:" + t.Package
		} else if sub && parents[t.Package+"/"+top] {
			key = t.Package + "/" + top
		}
		for _, pin := range manifest.PinGroups {
			if pin.Matches(t.Package, t.File) {
				key = "pin:" + pin.Package + ":" + pin.File + pin.FilePattern
			}
		}
		groups[key] = append(groups[key], t)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var result []job
	for _, key := range keys {
		list := groups[key]
		topNames := map[string]bool{}
		subNames := map[string]bool{}
		for _, t := range list {
			top, sub, hasSub := strings.Cut(t.Name, "/")
			topNames[top] = true
			if hasSub && !parents[t.Package+"/"+top] {
				subNames[sub] = true
			}
		}
		if len(subNames) > 0 && len(topNames) != 1 {
			return nil, fmt.Errorf("pin group has incompatible subtest selectors; select their parents")
		}
		names := make([]string, 0, len(topNames))
		for name := range topNames {
			names = append(names, regexp.QuoteMeta(name))
		}
		sort.Strings(names)
		pattern := "^(" + strings.Join(names, "|") + ")$"
		if len(subNames) > 0 {
			subs := make([]string, 0, len(subNames))
			for name := range subNames {
				if strings.Contains(name, "/") {
					if len(subNames) != 1 {
						return nil, fmt.Errorf("nested subtests need separate requests")
					}
					for _, part := range strings.Split(name, "/") {
						pattern += "/^(" + regexp.QuoteMeta(part) + ")$"
					}
					continue
				}
				subs = append(subs, regexp.QuoteMeta(name))
			}
			sort.Strings(subs)
			if len(subs) != 0 {
				pattern += "/^(" + strings.Join(subs, "|") + ")$"
			}
		}
		pkg := list[0].Package
		// These packages do not launch nested compiler builds. Reserve one
		// compiler slot for each build process Go is allowed to start.
		parallelGo := groupPackages &&
			(pkg == "./compiler/internal/frontend" || pkg == "./compiler/internal/buildruntime/memrt")
		result = append(result, job{packagePath: pkg, tests: list, pattern: pattern,
			parallelGo: parallelGo})
	}
	return result, nil
}

type testEvent struct {
	Time    time.Time `json:"Time"`
	Action  string    `json:"Action"`
	Package string    `json:"Package"`
	Test    string    `json:"Test"`
	Elapsed float64   `json:"Elapsed"`
	Output  string    `json:"Output"`
}

type resultStream struct {
	mu           sync.Mutex
	f            *os.File
	live         *os.File
	digest       *answer.Stream
	sealedWrites map[string]string
	firstErr     error
}

// readyEventBatch returns all complete records already available in one read.
// Never wait for another record to report a failure. A split line is retained
// by Scanner; the caller keeps its existing per-record size limit.
func readyEventBatch(data []byte, atEOF bool) (int, []byte, error) {
	if n := bytes.LastIndexByte(data, '\n') + 1; n > 0 {
		return n, data[:n], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), append(bytes.Clone(data), '\n'), nil
	}
	return 0, nil, nil
}

// Each line in batch ends in LF. The entire batch must be durable before
// the first failure in it is published.
func (s *resultStream) write(batch []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.firstErr != nil {
		return
	}
	_, s.firstErr = s.f.Write(batch)
	if s.firstErr == nil {
		s.firstErr = s.f.Sync()
	}
	if s.firstErr == nil && s.digest != nil {
		if s.sealedWrites == nil {
			s.sealedWrites = make(map[string]string)
		}
		for line := range bytes.Lines(batch) {
			var event testEvent
			if decodeJSON(line, &event) == nil {
				noteSealedWrite(s.sealedWrites, event)
			}
			if s.firstErr = s.digest.Accept(line); s.firstErr != nil {
				return
			}
		}
	}
}

type jobResult struct {
	quickObservation *quickNamedObservation
	results          []ledger.Result
	infrastructure   bool
	err              error
}

func execute(ctx context.Context, req spec, dir string, s *reservedSlot, jobs []job,
	log *ledger.Writer) (string, []ledger.Result, error) {
	f, err := os.OpenFile(filepath.Join(dir, "results.jsonl"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		result := ledger.Result{ID: "results", Status: "incomplete", Detail: err.Error()}
		return "incomplete", []ledger.Result{result}, nil
	}
	defer f.Close()
	observeNamed := req.Options.QuickRun != nil && req.Options.QuickRun.ObserveNamed
	emptyStream := false
	if observeNamed {
		info, err := f.Stat()
		emptyStream = err == nil && info.Mode().IsRegular() && info.Size() == 0
	}
	stream := &resultStream{f: f, sealedWrites: make(map[string]string)}
	if !req.Options.NoWait {
		stream.live = os.NewFile(4, "live-events")
		if stream.live != nil {
			defer stream.live.Close()
		}
	}
	logPath := filepath.Join(dir, "results.jsonl")
	stream.digest = answer.NewStream(logPath, func(failure answer.Failure) {
		if stream.live == nil {
			return
		}
		if hint := sealedWriteFor(stream.sealedWrites, failure.Test); hint != "" {
			failure.Summary = hint
		}
		event, err := json.Marshal(struct {
			Event   string         `json:"event"`
			Failure answer.Failure `json:"failure"`
		}{"failure", failure})
		if err == nil {
			_, _ = stream.live.Write(append(event, '\n'))
		}
	})
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	queue := make(chan job)
	done := make(chan jobResult, len(jobs))
	var wg sync.WaitGroup
	for i := 0; i < min(quickWorkers, len(jobs)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				done <- executeJob(ctx, req, dir, s, j, stream, log, cancel)
			}
		}()
	}
	go func() {
		for _, j := range jobs {
			queue <- j
		}
		close(queue)
		wg.Wait()
		close(done)
	}()
	status := "passed"
	var all []ledger.Result
	var uncertain error
	ranOrProven := false
	var quickObservation *quickNamedObservation
	for result := range done {
		if len(jobs) == 1 {
			quickObservation = result.quickObservation
		}
		if errors.Is(result.err, admission.ErrScopeUncertain) {
			uncertain = errors.Join(uncertain, result.err)
		}
		if result.infrastructure && status == "passed" {
			status = "incomplete"
		}
		for _, r := range result.results {
			if r.Status == "failed" {
				status = "failed"
			}
			ranOrProven = ranOrProven || r.Status == "passed"
			if r.Status != "passed" && r.Status != "failed" && r.Status != "approved-skip" &&
				status == "passed" {
				status = "incomplete"
			}
			all = append(all, r)
		}
	}
	synced := f.Sync() == nil && stream.firstErr == nil
	if !synced {
		if status == "passed" {
			status = "incomplete"
		}
		all = append(all, ledger.Result{ID: "results", Status: "incomplete",
			Detail: "result stream write failed"})
	}
	if len(all) == 0 || (status == "passed" && !ranOrProven) {
		status = "incomplete"
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		status = "incomplete"
	}
	if uncertain != nil {
		status = "incomplete"
	}
	if observeNamed {
		if !emptyStream || !synced || ctx.Err() != nil || quickObservation == nil ||
			quickObservation.retain(dir, f) != nil {
			_ = log.Append(ledger.Event{Time: time.Now(), Kind: "quick_named_observation_unavailable"})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return status, all, uncertain
}

func executeJob(ctx context.Context, req spec, dir string, s *reservedSlot, j job,
	stream *resultStream, log *ledger.Writer, cancel context.CancelFunc) jobResult {
	results := make(map[string]ledger.Result, len(j.tests))
	var requested []string
	for _, t := range j.tests {
		results[t.Name] = ledger.Result{ID: t.ID(), Status: "not started"}
		requested = append(requested, t.Name)
	}
	if ctx.Err() != nil {
		return withError(results, fmt.Errorf("deadline or fail-fast stopped this test"))
	}
	cache := sharedGoCache(req.Root)
	tmp := filepath.Join(req.Root, ".cache/verify/gotmp", strconv.Itoa(s.number))
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return withError(results, err)
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return withError(results, err)
	}
	telemetry := filepath.Join(req.Root, ".cache/verify/telemetry", strconv.Itoa(s.number))
	if err := os.MkdirAll(telemetry, 0o700); err != nil {
		return withError(results, err)
	}
	resolved, err := filepath.EvalSymlinks(telemetry)
	if err != nil || resolved != telemetry {
		return withError(results, fmt.Errorf("telemetry path is unavailable or contains a symlink"))
	}
	argv := namedJobArgv(j)
	jobEnv, workspace := namedJobEnvironment(req, s)
	reader, writer := io.Pipe()
	events := make(chan error, 1)
	go func() {
		defer reader.Close()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 32<<10), 4<<20)
		scanner.Split(readyEventBatch)
		messages := map[string]string{}
		var inventory []skips.Entry
		inventoryLoaded := false
		consume := func(line []byte) {
			var event testEvent
			if decodeJSON(line, &event) != nil {
				return
			}
			if event.Action == "output" {
				if message := ledger.SkipMessage(event.Output); message != "" {
					messages[event.Package+"\x00"+event.Test] = message
				}
				return
			}
			if event.Action != "pass" && event.Action != "fail" && event.Action != "skip" {
				return
			}
			detail := ""
			if event.Action == "skip" {
				if !inventoryLoaded {
					inventory, _ = skips.Load(filepath.Join(s.path, "scripts/ci/test-tiers.json"))
					inventoryLoaded = true
				}
				pkg := "tetra_language/" + strings.TrimPrefix(j.packagePath, "./")
				if j.packagePath == "." {
					pkg = "tetra_language"
				}
				if event.Package == pkg {
					detail = approvedSkipDetail(inventory, j.packagePath, event.Test,
						messages[event.Package+"\x00"+event.Test], jobEnv)
				}
			}
			for _, name := range requested {
				if event.Test != name && strings.HasPrefix(event.Test, name+"/") {
					// Only a skipped subtest gets its own result. A passing or failing
					// subtest stays covered by its named parent.
					if _, ok := results[event.Test]; !ok && event.Action == "skip" {
						results[event.Test] = ledger.Result{
							ID: j.packagePath + "/" + event.Test, Status: "not started"}
					}
					if (event.Action == "skip" && detail == "") || event.Action == "fail" {
						parent := results[name]
						if event.Action == "fail" {
							parent.Status = "failed"
						} else if parent.Status != "failed" {
							parent.Status = "incomplete"
							parent.Detail = "subtest skipped without a verify proof: " + event.Test
						}
						results[name] = parent
					}
				}
			}
			if r, ok := results[event.Test]; ok {
				r.Seconds = event.Elapsed
				switch event.Action {
				case "pass":
					if r.Status != "incomplete" && r.Status != "failed" {
						r.Status = "passed"
					}
				case "fail":
					r.Status = "failed"
				case "skip":
					if detail != "" {
						r.Status, r.Detail = "approved-skip", detail
					} else {
						r.Status, r.Detail = "skipped (no proof)", "test skipped without a verify proof"
					}
				}
				results[event.Test] = r
			}
			if event.Action == "fail" && event.Test != "" {
				if req.Options.FailFast {
					cancel()
				}
			}
		}
		for scanner.Scan() {
			batch := scanner.Bytes()
			// Match ScanLines' original LF normalization.
			if bytes.Contains(batch, []byte("\r\n")) {
				batch = bytes.ReplaceAll(batch, []byte("\r\n"), []byte("\n"))
			}
			stream.write(batch)
			for line := range bytes.Lines(batch) {
				consume(line)
			}
		}
		events <- scanner.Err()
	}()
	errFile, err := os.OpenFile(filepath.Join(dir, "stderr.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		writer.Close()
		<-events
		return withError(results, err)
	}
	defer errFile.Close()
	start := time.Now()
	_ = log.Append(ledger.Event{Time: start, Kind: "start", Detail: j.packagePath + " " + j.pattern})
	launch := verifyexec.Job{
		RunKey: req.ID, Name: j.packagePath, Class: "interactive", Argv: argv, Dir: s.path,
		Env: jobEnv, CompilerWeight: j.compilerWeight(), Stdout: writer, Stderr: errFile,
	}
	out, checkedInput, runErr := runNamedExecutor(ctx, req, j, launch, workspace,
		services.EffectiveExecutor())
	if errors.Is(runErr, admission.ErrScopeUncertain) {
		cancel()
	}
	_ = writer.Close()
	scanErr := <-events
	if scanErr != nil && runErr == nil {
		runErr = scanErr
	}
	infra := runErr != nil
	for name, r := range results {
		if r.Status == "not started" {
			r.Status = "incomplete"
			r.Detail = "no terminal test event"
			if ctx.Err() != nil {
				r.Detail = "deadline or fail-fast stopped this test"
			}
			results[name] = r
			infra = true
		}
		if req.Options.QuickRun == nil && (r.Status == "passed" || r.Status == "failed") {
			e := ledger.Event{Time: time.Now(), Kind: "test_end", Test: r.ID,
				Status: r.Status, Seconds: r.Seconds, SoakForm: os.Getenv(soakTierVariable)}
			if runErr == nil && out.ExitCode == 0 && r.Status == "passed" &&
				len(j.tests) == 1 && len(results) == 1 && !strings.Contains(name, "/") &&
				!out.StartedAt.IsZero() && out.EndedAt.After(out.StartedAt) {
				e.ProcessSeconds = out.EndedAt.Sub(out.StartedAt).Seconds()
			}
			history := filepath.Join(req.Root, ".cache/verify/history.jsonl")
			if err := ledger.RecordHistory(history, e); err != nil {
				infra = true
			}
		}
	}
	if out.ExitCode != 0 {
		failed := false
		for _, r := range results {
			failed = failed || r.Status == "failed"
		}
		if !failed {
			infra = true
		}
	}
	if err := log.Append(ledger.Event{Time: time.Now(), Kind: "job_end", Detail: fmt.Sprintf(
		"exit=%d duration=%s error=%v; zero peak means unavailable", out.ExitCode,
		time.Since(start).Round(time.Millisecond), runErr), CPUSeconds: out.CPUSeconds,
		QueueWaitSeconds: out.QueueWait.Seconds(), MemoryPeakBytes: out.MemoryPeakBytes,
		Load1: systemLoad()}); err != nil {
		infra = true
	}
	rows := values(results)
	var observation *quickNamedObservation
	if !infra && ctx.Err() == nil {
		observation = observeQuickNamedJob(req, j, launch, out, rows, checkedInput)
	}
	return jobResult{quickObservation: observation, results: rows, infrastructure: infra, err: runErr}
}

func approvedSkipDetail(entries []skips.Entry, pkg, test, message string, env []string) string {
	values := make(map[string]string, len(env))
	for _, item := range env {
		name, value, ok := strings.Cut(item, "=")
		if ok {
			values[name] = value
		}
	}
	host := skips.CurrentHost()
	if values["GOOS"] != "" {
		host.OS = values["GOOS"]
	}
	if values["GOARCH"] != "" {
		host.Arch = values["GOARCH"]
	}
	return skips.Approve(entries, pkg, test, message, env, host)
}

func systemLoad() float64 {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	load, _ := strconv.ParseFloat(fields[0], 64)
	return load
}

func values(results map[string]ledger.Result) []ledger.Result {
	out := make([]ledger.Result, 0, len(results))
	for _, r := range results {
		out = append(out, r)
	}
	return out
}

func withError(results map[string]ledger.Result, err error) jobResult {
	for name, r := range results {
		r.Status, r.Detail = "incomplete", err.Error()
		results[name] = r
	}
	return jobResult{results: values(results), infrastructure: true}
}

func envWith(base []string, changes map[string]string) []string {
	var result []string
	for _, item := range base {
		key, _, _ := strings.Cut(item, "=")
		if _, ok := changes[key]; !ok {
			result = append(result, item)
		}
	}
	for key, value := range changes {
		result = append(result, key+"="+value)
	}
	return result
}

func jobEnvironment(root string, number int) []string {
	var base []string
	for _, item := range os.Environ() {
		name, _, ok := strings.Cut(item, "=")
		if ok && name != "TETRA_TEST_ENTRY_LEDGER" && name != "TETRA_TEST_ENTRY_TEST" &&
			name != "TETRA_VERIFY_IMAGE_ROOT" && name != "TETRA_VERIFY_CACHE_ROOT" &&
			envpolicy.EnvironmentAllowed(name) {
			base = append(base, item)
		}
	}
	goPath := os.Getenv("GOPATH")
	if goPath == "" {
		if home, err := os.UserHomeDir(); err == nil {
			goPath = filepath.Join(home, "go")
		}
	}
	workDir := root
	if number != 0 {
		workDir = filepath.Join(root, ".cache/v", strconv.Itoa(number))
	}
	changes := map[string]string{
		"HOME":        jobHome(root),
		"PWD":         workDir,
		"GOPATH":      goPath,
		"GOCACHE":     sharedGoCache(root),
		"GOTMPDIR":    filepath.Join(root, ".cache/verify/gotmp", strconv.Itoa(number)),
		"GOTOOLCHAIN": "go1.26.5", "GOEXPERIMENT": "nodwarf5", "CGO_ENABLED": "0",
		"GOAMD64": "v1", "GOPROXY": "off", "GOTELEMETRY": "off", "GOENV": "off",
	}
	if number != 0 {
		changes["TETRA_VERIFY_IMAGE_ROOT"] = workDir
		changes["TETRA_VERIFY_CACHE_ROOT"] = filepath.Join(workDir, ".cache", "compiler-cache")
	}
	return envWith(base, changes)
}

// Keep the previously warmed slot-1 cache and share it across all slot paths.
func sharedGoCache(root string) string {
	return filepath.Join(root, ".cache/verify/gocache/1")
}

func environmentDigest(env []string) string {
	ordered := append([]string(nil), env...)
	sort.Strings(ordered)
	raw, _ := json.Marshal(ordered)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
