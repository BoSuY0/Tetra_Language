package evidence

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/slot"
)

// MergeSetProfiles combines the parent and each converted Go-child profile.
// Conflicting blocks or a missing, empty, or non-set profile fail closed.
func MergeSetProfiles(profiles ...io.Reader) ([]byte, error) {
	if len(profiles) == 0 {
		return nil, errors.New("no coverage profiles")
	}
	type block struct {
		statements string
		reached    bool
	}
	blocks := make(map[string]block)
	for _, profile := range profiles {
		scanner := bufio.NewScanner(profile)
		scanner.Buffer(make([]byte, 4096), maxRecordBytes)
		if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "mode: set" {
			return nil, errors.New("coverage profile is not set mode")
		}
		rows := 0
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) != 3 || !strings.Contains(fields[0], ":") {
				return nil, errors.New("invalid coverage block")
			}
			if _, err := strconv.ParseUint(fields[1], 10, 32); err != nil ||
				(fields[2] != "0" && fields[2] != "1") {
				return nil, errors.New("invalid set coverage count")
			}
			previous, exists := blocks[fields[0]]
			if exists && previous.statements != fields[1] {
				return nil, errors.New("coverage blocks disagree")
			}
			blocks[fields[0]] = block{statements: fields[1],
				reached: previous.reached || fields[2] == "1"}
			rows++
		}
		if scanner.Err() != nil || rows == 0 {
			return nil, errors.New("empty or unreadable coverage profile")
		}
	}
	keys := make([]string, 0, len(blocks))
	for key := range blocks {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var merged bytes.Buffer
	merged.WriteString("mode: set\n")
	for _, key := range keys {
		value := blocks[key]
		count := 0
		if value.reached {
			count = 1
		}
		fmt.Fprintf(&merged, "%s %s %d\n", key, value.statements, count)
	}
	return merged.Bytes(), nil
}

type InstrumentRequest struct {
	Pass                        Pass
	Image                       slot.Image
	ImageRoot, TraceBinary      string
	ParentProfile, ChildProfile string
	ChildDir                    string
	LedgerPath, TracePath       string
	Environment                 []string
	Source                      maps.Sources
	EquivalentExecution         bool
	ChildClassificationComplete bool
	GoChildren                  map[int]bool
}

// Instrument runs only when explicitly called. The caller must establish that
// instrumentation preserved the test's behavior and that every Go child was
// instrumented; an identical output alone cannot establish either fact.
func Instrument(ctx context.Context, executor verifyexec.Executor, store *Store,
	request InstrumentRequest) (maps.Reachability, error) {
	if executor == nil || store == nil || validatePass(request.Pass) != nil ||
		!request.Pass.Inputs.Complete || !request.EquivalentExecution || request.Environment == nil ||
		!request.Image.Sealed || request.Image.Digest != request.Pass.Binding.ImageDigest ||
		request.Image.Level != request.Pass.Binding.ImageLevel {
		return maps.Reachability{}, errors.New("instrumented rerun lacks a complete passing baseline")
	}
	stored, err := store.ReadPass(request.Pass.RunID, request.Pass.Binding)
	if err != nil || !reflect.DeepEqual(stored, request.Pass) {
		return maps.Reachability{}, errors.New("instrumented baseline does not match its pass record")
	}
	actualSources, err := maps.SourceTree(request.ImageRoot, "compiler")
	if err != nil || !reflect.DeepEqual(actualSources, request.Source) {
		return maps.Reachability{}, errors.New("coverage source inventory does not match the image")
	}
	for _, path := range []string{request.ImageRoot, request.TraceBinary, request.ParentProfile,
		request.ChildProfile, request.ChildDir, request.LedgerPath, request.TracePath} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path ||
			strings.ContainsAny(path, " \t\n\"'") {
			return maps.Reachability{}, errors.New("invalid instrumentation path")
		}
	}
	stdoutPath, stderrPath := request.TracePath+".stdout", request.TracePath+".stderr"
	for _, path := range []string{request.ParentProfile, request.ChildProfile,
		request.LedgerPath, request.TracePath, stdoutPath, stderrPath} {
		if err := store.outputPath(path); err != nil {
			return maps.Reachability{}, err
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return maps.Reachability{}, errors.New("instrumentation output already exists")
		}
	}
	entries, err := os.ReadDir(request.ChildDir)
	if err != nil || len(entries) != 0 {
		return maps.Reachability{}, errors.New("coverage directory must exist and be empty")
	}
	if err := store.outputPath(filepath.Join(request.ChildDir, "output")); err != nil {
		return maps.Reachability{}, err
	}
	test := request.Pass.Binding.Test
	args, extra, err := maps.Instrumentation(test.Package, test.Name, request.ParentProfile,
		request.ChildDir)
	if err != nil {
		return maps.Reachability{}, err
	}
	// go test's -exec runs the tracer only around the resulting test binary,
	// not around the Go compiler or other build processes.
	last := len(args) - 1
	wrapper := request.TraceBinary + " -report " + request.TracePath + " -stdout " + stdoutPath +
		" -stderr " + stderrPath + " --"
	args = append(args[:last], append([]string{"-v", "-exec=" + wrapper}, args[last:]...)...)
	runRequest := RecordRequest{Test: test, LedgerPath: request.LedgerPath,
		Environment: request.Environment}
	env, envValues, err := recordingEnvironment(runRequest)
	if err != nil {
		return maps.Reachability{}, err
	}
	if err := requireTelemetryInCache(store, envValues); err != nil {
		return maps.Reachability{}, err
	}
	for _, item := range env {
		if strings.HasPrefix(item, "GOCOVERDIR=") {
			return maps.Reachability{}, errors.New("GOCOVERDIR is reserved for instrumentation")
		}
	}
	env = append(env, extra...)
	ledgerFile, err := os.OpenFile(request.LedgerPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return maps.Reachability{}, err
	}
	if err = ledgerFile.Close(); err != nil {
		return maps.Reachability{}, err
	}
	var stdout, stderr limitedOutput
	job := verifyexec.Job{RunKey: request.Pass.RunID, Name: test.ID() + ":coverage", Class: "cold",
		Argv: args, Dir: request.ImageRoot, Env: env, CompilerWeight: 1,
		Stdout: &stdout, Stderr: &stderr}
	outcome, err := executor.Run(ctx, job)
	if err != nil || outcome.ExitCode != 0 || stdout.overflow || stderr.overflow {
		return maps.Reachability{}, errors.New("instrumented test did not complete successfully")
	}
	testStdout, outErr := os.ReadFile(stdoutPath)
	testStderr, errErr := os.ReadFile(stderrPath)
	if outErr != nil || errErr != nil {
		return maps.Reachability{}, errors.New("instrumented test output capture is unavailable")
	}
	testStdout, err = withoutCoverageReport(testStdout)
	if err != nil {
		return maps.Reachability{}, err
	}
	status, normalized := testOutput(test.Name, testStdout)
	if status != "pass" || outputDigest(normalized, testStderr) != request.Pass.OutputDigest {
		return maps.Reachability{}, errors.New("instrumented output differs from the original pass")
	}
	traceRaw, err := os.ReadFile(request.TracePath)
	var trace TraceReport
	if err != nil || decodeOne(traceRaw, &trace) != nil || len(trace.Executions) == 0 {
		return maps.Reachability{}, errors.New("instrumented process trace is unavailable")
	}
	ledgerRaw, err := os.ReadFile(request.LedgerPath)
	if err != nil {
		return maps.Reachability{}, err
	}
	ledger, err := ReadLedger(ledgerRaw, test.ID(), request.ImageRoot)
	if err != nil || KnownChildren(trace, trace.Executions[0].Digest, ledger) != nil {
		return maps.Reachability{}, errors.New("instrumented child process is unknown")
	}
	parent, err := os.ReadFile(request.ParentProfile)
	if err != nil {
		return maps.Reachability{}, err
	}
	profiles := []io.Reader{bytes.NewReader(parent)}
	entries, err = os.ReadDir(request.ChildDir)
	if err != nil {
		return maps.Reachability{}, err
	}
	if len(trace.Executions) > 1 && !request.ChildClassificationComplete {
		return maps.Reachability{}, errors.New("Go child classification is not established")
	}
	childPIDs := make(map[int]bool)
	for _, child := range trace.Executions[1:] {
		if childPIDs[child.PID] {
			return maps.Reachability{}, errors.New("a child executed more than one image")
		}
		if _, classified := request.GoChildren[child.PID]; !classified {
			return maps.Reachability{}, errors.New("a traced child has no Go/native classification")
		}
		childPIDs[child.PID] = true
	}
	for pid := range request.GoChildren {
		if !childPIDs[pid] {
			return maps.Reachability{}, errors.New("Go child is absent from the trace")
		}
	}
	for pid, isGo := range request.GoChildren {
		if !isGo {
			continue
		}
		found := false
		for _, entry := range entries {
			fields := strings.Split(entry.Name(), ".")
			if len(fields) == 4 && fields[0] == "covcounters" && fields[2] == strconv.Itoa(pid) {
				found = true
			}
		}
		if !found {
			return maps.Reachability{}, errors.New("a Go child did not write its coverage counters")
		}
	}
	if len(entries) > 0 {
		convert := verifyexec.Job{RunKey: request.Pass.RunID, Name: test.ID() + ":covdata",
			Class: "cold", Dir: request.ImageRoot, Env: env, CompilerWeight: 1,
			Argv: []string{"go", "tool", "covdata", "textfmt", "-i=" + request.ChildDir,
				"-o=" + request.ChildProfile}, Stdout: &stdout, Stderr: &stderr}
		outcome, err = executor.Run(ctx, convert)
		if err != nil || outcome.ExitCode != 0 {
			return maps.Reachability{}, errors.New("child coverage conversion failed")
		}
		child, err := os.ReadFile(request.ChildProfile)
		if err != nil {
			return maps.Reachability{}, err
		}
		profiles = append(profiles, bytes.NewReader(child))
	}
	merged, err := MergeSetProfiles(profiles...)
	if err != nil {
		return maps.Reachability{}, err
	}
	paths := make(map[string]string, len(actualSources.Files))
	for path := range actualSources.Files {
		if strings.HasPrefix(path, "compiler/") {
			paths["tetra_language/compiler/"+strings.TrimPrefix(path, "compiler/")] = path
		}
	}
	reach, err := maps.Coverage(actualSources, bytes.NewReader(merged), paths,
		maps.CoverageContext{TestID: test.ID(), Image: request.Pass.Binding.ImageDigest,
			Complete: true, MatchesPass: true})
	if err != nil {
		return maps.Reachability{}, err
	}
	if err := store.WriteCoverage(request.Pass.RunID, reach); err != nil {
		return maps.Reachability{}, err
	}
	return reach, nil
}

var coverageReport = regexp.MustCompile(
	`^coverage: (?:[0-9.]+% of statements.*|\[no statements\])$`)

func withoutCoverageReport(output []byte) ([]byte, error) {
	lines := bytes.Split(output, []byte("\n"))
	removed := false
	var result [][]byte
	for i, line := range lines {
		if i > 0 && string(lines[i-1]) == "PASS" && coverageReport.Match(line) && !removed {
			removed = true
			continue
		}
		result = append(result, line)
	}
	if !removed {
		return nil, errors.New("instrumented test coverage report is missing")
	}
	return bytes.Join(result, []byte("\n")), nil
}

func (s *Store) WriteCoverage(runID string, reach maps.Reachability) error {
	if runID == "" || !maps.CanonicalTestID(reach.TestID) || reach.Image == "" ||
		reach.SourceDigest == "" || !reach.Complete || reach.Reached == nil {
		return errors.New("incomplete coverage map")
	}
	return s.write("coverage", runID, reach.TestID, reach)
}

func (s *Store) ReadCoverage(runID, testID, image, sources string) (maps.Reachability, error) {
	var reach maps.Reachability
	if err := s.read("coverage", runID, testID, &reach); err != nil {
		return maps.Reachability{}, err
	}
	if !validCoverageBinding(reach, runID, testID, image, sources) {
		return maps.Reachability{}, errors.New("coverage binding mismatch")
	}
	return reach, nil
}

func validCoverageBinding(reach maps.Reachability, runID, testID, image, sources string) bool {
	return runID != "" && maps.CanonicalTestID(testID) && reach.Complete && reach.Reached != nil &&
		reach.TestID == testID && reach.Image == image && image != "" &&
		reach.SourceDigest == sources && sources != ""
}
