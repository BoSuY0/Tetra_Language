package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
)

const (
	quickNamedObservationFile = "quick-named-observation.json"
	quickNamedStreamLimit     = 8 << 20
)

type quickNamedObservation struct {
	Schema            string            `json:"schema"`
	Run               string            `json:"run"`
	Head              string            `json:"head"`
	Tree              string            `json:"tree"`
	PlannedID         string            `json:"planned_id"`
	Package           string            `json:"package"`
	Test              string            `json:"test"`
	Argv              []string          `json:"argv"`
	Directory         string            `json:"directory"`
	LaunchSource      string            `json:"launch_source"`
	Environment       map[string]string `json:"launch_environment_allowlist"`
	ExitCode          int               `json:"executor_exit_code"`
	StreamSHA256      string            `json:"results_sha256"`
	StreamBytes       int64             `json:"results_size"`
	Start             quickNamedEvent   `json:"named_start"`
	Terminal          quickNamedEvent   `json:"named_terminal"`
	TimeBasis         string            `json:"named_time_basis"`
	Executable        string            `json:"exact_executable"`
	ModuleClosure     string            `json:"module_closure"`
	IndependentOrigin string            `json:"independent_observation_origin"`
	ComparableTime    string            `json:"cross_arm_time_basis"`
}

type quickNamedEvent struct {
	Action string     `json:"action"`
	Offset int64      `json:"offset"`
	Size   int        `json:"size"`
	SHA256 string     `json:"sha256"`
	Time   *time.Time `json:"time,omitempty"`
}

func observeQuickNamedJob(req spec, j job, launch verifyexec.Job, outcome verifyexec.Outcome,
	rows []ledger.Result,
) *quickNamedObservation {
	b := req.Options.QuickRun
	if b == nil || !b.ObserveNamed || !req.Options.Fresh || len(b.Tests) != 1 || len(j.tests) != 1 ||
		len(rows) != 1 || b.Head == "" || b.Tree == "" || req.ID == "" || launch.RunKey != req.ID {
		return nil
	}
	test := b.Tests[0]
	if !sameTests(b.Tests, j.tests) || j.packagePath != test.Package ||
		!slices.Equal(req.Options.Selectors, []string{test.ID()}) || !quickRunName.MatchString(test.Name) ||
		test.Name == "TestMain" || rows[0].ID != test.ID() || rows[0].Proof != "" ||
		!((rows[0].Status == "passed" && outcome.ExitCode == 0) ||
			(rows[0].Status == "failed" && outcome.ExitCode == 1)) {
		return nil
	}
	pkg, ok := strings.CutPrefix(j.packagePath, "./")
	if !ok || pkg == "" {
		return nil
	}
	env := make(map[string]string)
	for _, entry := range launch.Env {
		name, val, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch name {
		case "GOOS", "GOARCH", "GOTOOLCHAIN", "GOAMD64", "CGO_ENABLED", "GOEXPERIMENT",
			"GOFLAGS", "GOENV", "GOWORK", "GO111MODULE":
			if _, exists := env[name]; exists {
				return nil
			}
			env[name] = val
		}
	}
	return &quickNamedObservation{
		Schema: "tetra.verify.quick-named-observation.v1", Run: req.ID, Head: b.Head, Tree: b.Tree,
		PlannedID: test.ID(), Package: "tetra_language/" + pkg, Test: test.Name,
		Argv: slices.Clone(launch.Argv), Directory: launch.Dir, LaunchSource: "local-executor-job",
		Environment: env, ExitCode: outcome.ExitCode, TimeBasis: "unavailable",
		Executable: "unavailable", ModuleClosure: "unavailable",
		IndependentOrigin: "unavailable", ComparableTime: "unavailable",
	}
}

func (obs *quickNamedObservation) retain(dir string, written *os.File) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat("results.jsonl")
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > quickNamedStreamLimit {
		return errors.New("quick named stream unavailable")
	}
	stream, err := root.Open("results.jsonl")
	if err != nil {
		return err
	}
	defer stream.Close()
	opened, err := stream.Stat()
	original, originalErr := written.Stat()
	if err != nil || originalErr != nil || !os.SameFile(opened, info) || !os.SameFile(opened, original) ||
		opened.Size() != info.Size() || !opened.ModTime().Equal(info.ModTime()) {
		return errors.New("quick named stream identity changed")
	}
	digest := sha256.New()
	reader := bufio.NewReaderSize(io.TeeReader(io.NewSectionReader(stream, 0, info.Size()), digest), 1<<20)
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil {
			return errors.New("quick named event frame unavailable")
		}
		var event testEvent
		if strictjson.DecodeExtensible(bytes.TrimSuffix(line, []byte{'\n'}), &event, strictjson.DefaultLimits()) != nil {
			return errors.New("invalid quick named event")
		}
		if event.Test != "" {
			if event.Package != obs.Package || event.Test != obs.Test {
				return errors.New("event outside the single planned Go case")
			}
			ref := quickNamedEvent{Action: event.Action, Offset: obs.StreamBytes, Size: len(line)}
			sum := sha256.Sum256(line)
			ref.SHA256 = hex.EncodeToString(sum[:])
			if !event.Time.IsZero() {
				ref.Time = &event.Time
			}
			switch event.Action {
			case "run":
				if obs.Start.Action != "" || obs.Terminal.Action != "" {
					return errors.New("conflicting quick named start")
				}
				obs.Start = ref
			case "pass", "fail":
				if obs.Start.Action == "" || obs.Terminal.Action != "" ||
					(event.Action == "pass") != (obs.ExitCode == 0) {
					return errors.New("conflicting quick named terminal")
				}
				obs.Terminal = ref
			case "output":
			default:
				return errors.New("unsupported quick named event")
			}
		}
		obs.StreamBytes += int64(len(line))
	}
	after, err := root.Lstat("results.jsonl")
	if err != nil || !os.SameFile(opened, after) || after.Size() != info.Size() ||
		!after.ModTime().Equal(info.ModTime()) || obs.StreamBytes != info.Size() ||
		obs.Start.Action == "" || obs.Terminal.Action == "" {
		return errors.New("quick named stream incomplete or changed")
	}
	obs.StreamSHA256 = hex.EncodeToString(digest.Sum(nil))
	if obs.Start.Time != nil && obs.Terminal.Time != nil && !obs.Terminal.Time.Before(*obs.Start.Time) {
		obs.TimeBasis = "go-test-json-named-run-to-terminal"
	} else {
		obs.Start.Time, obs.Terminal.Time = nil, nil
	}
	file, err := root.OpenFile(quickNamedObservationFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(obs)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, root.Remove(quickNamedObservationFile))
	}
	return nil
}
