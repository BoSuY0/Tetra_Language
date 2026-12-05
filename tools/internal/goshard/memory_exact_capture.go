package goshard

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

type exactMemoryCapture struct {
	dir      string
	binary   string
	prepared os.FileInfo
	exactMemoryManifest
}

type exactMemoryManifest struct {
	Schema          string                        `json:"schema"`
	Attempt         string                        `json:"attempt"`
	Started         time.Time                     `json:"started"`
	ReportRoot      string                        `json:"report_root"`
	Checkout        string                        `json:"checkout"`
	Inputs          map[string]MemoryEvidenceFile `json:"read_inputs"`
	Preparation     []exactMemoryInvocation       `json:"preparation,omitempty"`
	Binary          *MemoryEvidenceFile           `json:"prepared_go_test_binary,omitempty"`
	Shards          []exactMemoryShard            `json:"shards"`
	LocalStatus     string                        `json:"local_status"`
	ProtectedStatus string                        `json:"protected_status"`
}

type exactMemoryInvocation struct {
	Name              string     `json:"name"`
	Argv              []string   `json:"submitted_argv"`
	Dir               string     `json:"working_directory"`
	EnvSHA256         string     `json:"submitted_environment_sha256"`
	Tier              *string    `json:"submitted_soak_tier,omitempty"`
	Slots             *string    `json:"submitted_soak_slots,omitempty"`
	Pin               *string    `json:"submitted_soak_pin,omitempty"`
	Class             string     `json:"submitted_class"`
	RunKey            string     `json:"submitted_run_key,omitempty"`
	NoSwap            bool       `json:"no_swap_requested"`
	Started           *time.Time `json:"scope_started,omitempty"`
	Ended             *time.Time `json:"scope_ended,omitempty"`
	ProcessExit       *int       `json:"scope_process_exit,omitempty"`
	Swap              *scopeSwap `json:"scope_swap,omitempty"`
	CPUBudgetExceeded bool       `json:"cpu_budget_exceeded"`
}

type exactMemoryLaunch struct {
	Invocation exactMemoryInvocation
	stream     os.FileInfo
}

type exactMemoryShard struct {
	Index      int                    `json:"shard"`
	Invocation *exactMemoryInvocation `json:"invocation,omitempty"`
	Raw        *MemoryEvidenceFile    `json:"raw,omitempty"`
	Cases      []exactMemoryCase      `json:"cases"`
}

type exactMemoryCase struct {
	ID           string `json:"id"`
	Status       string `json:"local_status"`
	GoTerminal   string `json:"go_terminal,omitempty"`
	TerminalLine int    `json:"terminal_line,omitempty"`
	TierLine     int    `json:"historical_exact_tier_line,omitempty"`
	SmapsLine    int    `json:"exact_smaps_line,omitempty"`
	Samples      uint64 `json:"observer_reported_samples,omitempty"`
}

func beginExactMemoryCapture(root, out string, started time.Time) (*exactMemoryCapture, error) {
	dir, err := os.MkdirTemp(out, "exact-memory-evidence-")
	if err != nil {
		return nil, err
	}
	return &exactMemoryCapture{dir: dir, exactMemoryManifest: exactMemoryManifest{
		Schema: "tetra.test.go-shard.exact-memory-evidence.v1", Attempt: filepath.Base(dir),
		Started: started.UTC(), ReportRoot: out, Checkout: root,
		Inputs: map[string]MemoryEvidenceFile{}, Shards: []exactMemoryShard{},
		LocalStatus: "incomplete", ProtectedStatus: "INCOMPLETE",
	}}, nil
}

func exactInvocation(
	job verifyexec.Job, out verifyexec.Outcome, runErr error,
) exactMemoryInvocation {
	call := exactMemoryInvocation{
		Name: job.Name, Argv: slices.Clone(job.Argv), Dir: job.Dir, Class: job.Class,
		RunKey: job.RunKey, NoSwap: job.NoSwap, CPUBudgetExceeded: out.CPUBudgetExceeded,
		EnvSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(job.Env, "\x00")))),
	}
	for key, dst := range map[string]**string{
		"TETRA_MEMORY_SOAK_TIER": &call.Tier, "TETRA_MEMORY_SOAK_SLOTS": &call.Slots,
		"TETRA_MEMORY_SOAK_PIN": &call.Pin,
	} {
		if v, ok := lookupEnv(job.Env, key); ok {
			*dst = &v
		}
	}
	if !out.StartedAt.IsZero() {
		call.Started = &out.StartedAt
		if !out.StartedAt.After(out.EndedAt) {
			call.Ended = &out.EndedAt
			if !out.CPUBudgetExceeded && (runErr == nil || out.ExitCode > 0) {
				call.ProcessExit = &out.ExitCode
			}
		}
	}
	if out.SwapAccounted {
		call.Swap = &scopeSwap{InPages: out.SwapInPages, OutPages: out.SwapOutPages}
	}
	return call
}

func exactEvidenceRef(path string, data []byte) MemoryEvidenceFile {
	return MemoryEvidenceFile{
		Path: path, Bytes: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data)),
	}
}

func (c *exactMemoryCapture) save(plan []shard, completed []jobResult) (MemoryEvidenceFile, error) {
	if c.prepared != nil {
		ref, err := readMemoryEvidenceFile(c.binary, nil)
		if info, statErr := os.Lstat(c.binary); err == nil && statErr == nil &&
			sameMemoryFile(c.prepared, info) {
			c.Binary = &ref
		}
	}
	items := map[int]jobResult{}
	for _, item := range completed {
		if item.Job.Package.ImportPath != tetraMemoryPackage || len(item.Job.ExactMemory) == 0 {
			continue
		}
		if _, exists := items[item.Job.Index]; exists {
			items[item.Job.Index] = jobResult{}
			continue
		}
		items[item.Job.Index] = item
	}
	for _, job := range plan {
		record := exactMemoryShard{Index: job.Index}
		item := items[job.Index]
		states := make(map[string]*exactMemoryCaseState, len(job.ExactMemory))
		for _, name := range job.ExactMemory {
			states[name] = new(exactMemoryCaseState)
		}
		if launch := item.exactLaunch; launch != nil {
			record.Invocation = &launch.Invocation
			path := filepath.Join("shards", fmt.Sprintf("%s-%d.jsonl", slug(tetraMemoryPackage), job.Index))
			abs := filepath.Join(c.ReportRoot, path)
			if launch.stream != nil && launch.Invocation.Started != nil {
				ref, err := readMemoryEvidenceFile(abs, func(r io.Reader) error {
					return scanExactMemoryCases(r, states)
				})
				if info, statErr := os.Lstat(abs); err == nil && statErr == nil &&
					sameMemoryFile(launch.stream, info) {
					ref.Path = path
					record.Raw = &ref
				}
			}
		}
		for _, name := range job.ExactMemory {
			row := exactMemoryCase{ID: memoryCasePrefix + name, Status: "not_observed"}
			if record.Raw != nil {
				call, state := record.Invocation, states[name]
				bound := c.Binary != nil && c.Binary.Path == job.Binary &&
					c.Binary.Path == item.Job.Binary && slices.Contains(call.Argv, job.Binary) &&
					slices.Equal(item.Job.ExactMemory, job.ExactMemory) &&
					call.Ended != nil && call.Dir == job.Package.Dir && call.NoSwap &&
					call.Tier != nil && *call.Tier == "full"
				if bound {
					state.apply(&row, call)
				} else {
					row.Status = "incomplete"
				}
			}
			if row.Status == "failed" {
				c.LocalStatus = "failed"
			}
			record.Cases = append(record.Cases, row)
		}
		c.Shards = append(c.Shards, record)
	}
	var empty MemoryEvidenceFile
	data, err := json.MarshalIndent(c.exactMemoryManifest, "", "  ")
	if err != nil {
		return empty, err
	}
	data = append(data, '\n')
	path := filepath.Join(c.Attempt, "manifest.json")
	f, err := os.OpenFile(filepath.Join(c.dir, "manifest.json"),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return empty, err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return empty, err
	}
	return exactEvidenceRef(path, data), nil
}

type exactMemoryCaseState struct {
	starts, terminals, markers int
	explicit, action           string
	terminalLine, tierLine     int
	smapsLine                  int
	invalid                    bool
	proof                      exactMemoryProof
}

func scanExactMemoryCases(r io.Reader, states map[string]*exactMemoryCaseState) error {
	proofs := make(map[string]*exactMemoryProof, len(states))
	for name, state := range states {
		proofs[name] = &state.proof
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	for n := 1; scanner.Scan(); n++ {
		var row struct {
			Package string
			testEvent
		}
		if strictjson.DecodeExtensible(scanner.Bytes(), &row, strictjson.UnlimitedLimits()) != nil {
			continue
		}
		s := states[row.Test]
		if s == nil || row.Package != tetraMemoryPackage {
			continue
		}
		switch row.Action {
		case "run":
			s.starts++
		case "output":
			line := strings.TrimSpace(row.Output)
			for _, action := range []string{"FAIL", "PASS", "SKIP"} {
				if rest, ok := strings.CutPrefix(line, "--- "+action+": "); ok {
					s.markers++
					if s.starts == 1 && s.terminals == 0 && strings.HasPrefix(rest, row.Test+" (") {
						s.explicit = strings.ToLower(action)
					}
				}
			}
			before := s.proof
			err := observeExactMemory(proofs, row.Test, line)
			if err != nil || (strings.Contains(line, ": soak tier=") && s.proof.markers == before.markers) {
				s.invalid = true
			}
			if s.proof.markers != before.markers || s.proof.readings != before.readings {
				s.invalid = s.invalid || s.starts != 1 || s.markers != 0 || s.terminals != 0
			}
			if s.proof.markers != before.markers {
				s.tierLine = n
			}
			if s.proof.readings != before.readings {
				s.smapsLine = n
			}
		case "pass", "skip", "fail":
			s.terminals++
			s.action, s.terminalLine = row.Action, n
		}
	}
	return scanner.Err()
}

func (s exactMemoryCaseState) apply(row *exactMemoryCase, call *exactMemoryInvocation) {
	if s.starts == 0 && s.markers == 0 && s.terminals == 0 && s.tierLine == 0 && s.smapsLine == 0 {
		return
	}
	row.Status = "incomplete"
	if !s.invalid && s.proof.markers == 1 {
		row.TierLine = s.tierLine
	}
	if !s.invalid && s.proof.readings == 1 {
		row.SmapsLine, row.Samples = s.smapsLine, s.proof.samples
	}
	if s.starts != 1 || s.markers != 1 || s.terminals != 1 || s.explicit != s.action {
		return
	}
	row.GoTerminal, row.TerminalLine = s.action, s.terminalLine
	switch {
	case s.action == "fail":
		row.Status = "failed"
	case s.action == "skip":
		row.Status = "skipped"
	case !s.invalid && s.tierLine < s.smapsLine && s.proof.passed(s.action):
		if call.Swap == nil || call.Swap.InPages != 0 || call.Swap.OutPages != 0 ||
			call.ProcessExit == nil {
			row.Status = "not_measured"
		} else {
			row.Status = "observed"
		}
	}
}
