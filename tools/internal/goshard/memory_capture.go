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

const memoryCasePrefix = "./compiler/tests/memory/"

type MemoryBinding struct {
	Run                   string `json:"run"`
	ImagePath             string `json:"image_path"`
	Image                 string `json:"image"`
	Tree                  string `json:"git_tree"`
	InventorySHA256       string `json:"inventory_sha256"`
	BaseEnvironmentDigest string `json:"base_environment_digest"`
	ModuleCacheDigest     string `json:"module_cache_digest"`
	ToolchainDigest       string `json:"toolchain_digest"`
}

type MemoryEvidenceFile struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type MemoryCapture struct {
	Directory string
	Binding   MemoryBinding
	Required  []string
	Receipt   *MemoryEvidenceFile
	Err       error
	binary    string
	prepared  os.FileInfo
	finish    func()
}

func (c *MemoryCapture) Finish() {
	if finish := c.finish; finish != nil {
		c.finish = nil
		finish()
	}
}

type memoryLaunch struct {
	Index             int                 `json:"shard"`
	Raw               *MemoryEvidenceFile `json:"raw,omitempty"`
	WorkingDirectory  string              `json:"working_directory"`
	Argv              []string            `json:"argv"`
	EnvironmentSHA256 string              `json:"submitted_environment_sha256"`
	Tier              string              `json:"submitted_soak_tier"`
	Slots             string              `json:"submitted_soak_slots"`
	Pin               *string             `json:"submitted_soak_pin,omitempty"`
	Started           time.Time           `json:"scope_started"`
	Ended             time.Time           `json:"scope_ended"`
	Swap              *scopeSwap          `json:"scope_swap,omitempty"`
	NoSwapRequested   bool                `json:"no_swap_requested"`
	ProcessExit       *int                `json:"shard_process_exit,omitempty"`
	CPUBudgetExceeded bool                `json:"cpu_budget_exceeded"`
	closeOK           bool
}

type memoryManifest struct {
	Schema     string              `json:"schema"`
	Profile    string              `json:"profile"`
	Binding    MemoryBinding       `json:"binding"`
	Binary     *MemoryEvidenceFile `json:"go_test_binary,omitempty"`
	Required   []string            `json:"selected_inventory_cases"`
	Shards     []memoryLaunch      `json:"shards"`
	Status     string              `json:"local_status"`
	Failures   []string            `json:"bound_required_failures"`
	Unresolved []string            `json:"unresolved"`
}

func (c *MemoryCapture) begin(root string, opts Options) error {
	b := c.Binding
	tier, _ := lookupEnv(jobEnv(opts), "TETRA_MEMORY_SOAK_TIER")
	if opts.Class != "cold" || opts.Executor == nil || opts.ExactMemorySlots != 0 || tier != "light" ||
		b.Run == "" || opts.RunKey != b.Run || root != b.ImagePath || b.Image == "" ||
		b.Tree == "" || b.InventorySHA256 == "" || b.BaseEnvironmentDigest == "" ||
		b.ModuleCacheDigest == "" || b.ToolchainDigest == "" ||
		!filepath.IsAbs(c.Directory) ||
		filepath.Base(filepath.Dir(c.Directory)) != b.Run || len(c.Required) == 0 {
		return fmt.Errorf("light Memory evidence has no sealed cold launch binding")
	}
	if opts.Config != "scripts/ci/test-shards.json" ||
		opts.Durations != "scripts/ci/test-durations.json" {
		return fmt.Errorf("light Memory evidence requires the sealed shard inputs")
	}
	seen := map[string]bool{}
	for _, id := range c.Required {
		name, ok := strings.CutPrefix(id, memoryCasePrefix)
		if !ok || !listedName.MatchString(name) || seen[id] {
			return fmt.Errorf("light Memory evidence has an invalid or duplicate inventory ID")
		}
		seen[id] = true
	}
	return os.Mkdir(c.Directory, 0o700)
}

func (c *MemoryCapture) bindBinary(path string) {
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		c.binary, c.prepared = path, info
	}
}

func (c *MemoryCapture) launch(
	streamPath string, job shard, argv, env []string, scope verifyexec.Outcome, runErr, closeErr error,
) *memoryLaunch {
	tier, _ := lookupEnv(env, "TETRA_MEMORY_SOAK_TIER")
	slots, _ := lookupEnv(env, "TETRA_MEMORY_SOAK_SLOTS")
	launch := &memoryLaunch{
		Index: job.Index, WorkingDirectory: job.Package.Dir, Argv: slices.Clone(argv),
		Raw: &MemoryEvidenceFile{Path: filepath.Base(streamPath)}, closeOK: closeErr == nil,
		EnvironmentSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(env, "\x00")))),
		Tier:              tier, Slots: slots, Started: scope.StartedAt, Ended: scope.EndedAt,
		NoSwapRequested: job.Soak, CPUBudgetExceeded: scope.CPUBudgetExceeded,
	}
	if pin, ok := lookupEnv(env, "TETRA_MEMORY_SOAK_PIN"); ok {
		launch.Pin = &pin
	}
	if !scope.StartedAt.IsZero() && !scope.StartedAt.After(scope.EndedAt) &&
		(runErr == nil || scope.ExitCode != 0) {
		launch.ProcessExit = &scope.ExitCode
	}
	if scope.SwapAccounted {
		launch.Swap = &scopeSwap{InPages: scope.SwapInPages, OutPages: scope.SwapOutPages}
	}
	return launch
}

func (c *MemoryCapture) save(completed []jobResult) error {
	result := memoryManifest{
		Schema: "tetra.verify.light-memory-evidence.v1", Profile: "cold.sharded-historical-soaks",
		Binding: c.Binding, Required: c.Required, Shards: []memoryLaunch{}, Status: "incomplete",
		Failures: []string{}, Unresolved: []string{
			"independently approved family revision, provider custody, and native subject bytes and argv",
			"raw native boundary stdout, effective kernel CPU placement, and exact smaps",
		},
	}
	if c.prepared != nil {
		ref, readErr := readMemoryEvidenceFile(c.binary, nil)
		after, statErr := os.Lstat(c.binary)
		if readErr == nil && statErr == nil && sameMemoryFile(c.prepared, after) {
			result.Binary = &ref
		}
	}
	if result.Binary == nil {
		result.Unresolved = append(result.Unresolved, "stable fresh Go test binary bytes")
	}
	required := map[string]bool{}
	for _, id := range c.Required {
		required[strings.TrimPrefix(id, memoryCasePrefix)] = true
	}
	counts, terminalsSeen := map[string]int{}, map[string]memoryTerminal{}
	for _, item := range completed {
		if item.memoryLaunch == nil {
			continue
		}
		launch := *item.memoryLaunch
		terminals := map[string]memoryTerminal{}
		if launch.closeOK {
			path := filepath.Join(c.Directory, launch.Raw.Path)
			ref, err := readMemoryEvidenceFile(path, func(r io.Reader) error {
				return scanMemoryTerminals(r, required, terminals)
			})
			if err == nil {
				ref.Path = filepath.Base(ref.Path)
				launch.Raw = &ref
			} else {
				launch.Raw = nil
			}
		} else {
			launch.Raw = nil
		}
		result.Shards = append(result.Shards, launch)
		if launch.Raw == nil {
			gap := fmt.Sprintf("raw stream of shard %d", launch.Index)
			result.Unresolved = append(result.Unresolved, gap)
			continue
		}
		if result.Binary == nil || item.Job.Binary != result.Binary.Path || launch.Tier != "light" ||
			launch.Started.IsZero() || launch.Started.After(launch.Ended) ||
			!slices.Contains(launch.Argv, result.Binary.Path) ||
			launch.WorkingDirectory != filepath.Join(c.Binding.ImagePath, "compiler/tests/memory") {
			result.Unresolved = append(result.Unresolved, fmt.Sprintf("launch of shard %d", launch.Index))
			continue
		}
		if item.Job.Soak &&
			(launch.Swap == nil || launch.Swap.InPages != 0 || launch.Swap.OutPages != 0) {
			gap := fmt.Sprintf("RSS measurement of shard %d", launch.Index)
			result.Unresolved = append(result.Unresolved, gap)
		}
		for name, terminal := range terminals {
			parent, _, _ := strings.Cut(name, "/")
			if !slices.Contains(item.Job.Names, parent) || slices.Contains(item.Job.Omit, parent) {
				continue
			}
			counts[name]++
			terminalsSeen[name] = terminal
		}
	}
	for _, id := range c.Required {
		name := strings.TrimPrefix(id, memoryCasePrefix)
		terminal := terminalsSeen[name]
		switch {
		case counts[name] == 1 && terminal.runs == 1 && terminal.actions == 1 && terminal.failed:
			result.Failures = append(result.Failures, id)
		case counts[name] != 1 || terminal.runs != 1 ||
			terminal.actions != 1 || terminal.markers != 1:
			result.Unresolved = append(result.Unresolved, "missing or ambiguous named stream: "+id)
		}
	}
	if len(result.Failures) != 0 {
		result.Status = "failed"
	}
	slices.SortFunc(result.Shards, func(a, b memoryLaunch) int { return a.Index - b.Index })
	slices.Sort(result.Unresolved)
	raw, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	file, err := os.OpenFile(filepath.Join(c.Directory, "manifest.json"),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	c.Receipt = &MemoryEvidenceFile{
		Path: filepath.Join(filepath.Base(c.Directory), "manifest.json"), Bytes: int64(len(raw)),
		SHA256: fmt.Sprintf("%x", sha256.Sum256(raw)),
	}
	return nil
}

type memoryTerminal struct {
	runs, actions, markers int
	failed                 bool
}

func scanMemoryTerminals(
	r io.Reader, required map[string]bool, dst map[string]memoryTerminal,
) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	for scanner.Scan() {
		var row struct {
			Package string
			testEvent
		}
		err := strictjson.DecodeExtensible(scanner.Bytes(), &row, strictjson.UnlimitedLimits())
		if err != nil {
			continue
		}
		if row.Package != tetraMemoryPackage || !required[row.Test] {
			continue
		}
		state := dst[row.Test]
		switch row.Action {
		case "run":
			state.runs++
		case "output":
			line := strings.TrimSpace(row.Output)
			for _, outcome := range []string{"FAIL", "PASS", "SKIP"} {
				if strings.HasPrefix(line, "--- "+outcome+": "+row.Test+" (") {
					state.markers++
					state.failed = outcome == "FAIL" && state.runs == 1 && state.actions == 0
				}
			}
		case "pass", "skip", "fail":
			state.actions++
			state.failed = state.failed && state.markers == 1 && row.Action == "fail"
		}
		dst[row.Test] = state
	}
	return scanner.Err()
}

func readMemoryEvidenceFile(
	path string, inspect func(io.Reader) error,
) (MemoryEvidenceFile, error) {
	var ref MemoryEvidenceFile
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ref, fmt.Errorf("Memory evidence payload is not a nonempty regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return ref, err
	}
	defer file.Close()
	hash := sha256.New()
	reader := io.TeeReader(file, hash)
	if inspect != nil {
		err = inspect(reader)
	} else {
		_, err = io.Copy(io.Discard, reader)
	}
	after, statErr := os.Lstat(path)
	openInfo, openErr := file.Stat()
	if err != nil || statErr != nil || openErr != nil || !sameMemoryFile(info, openInfo) ||
		!sameMemoryFile(info, after) {
		return ref, fmt.Errorf("Memory evidence payload changed while reading")
	}
	ref = MemoryEvidenceFile{Path: path, Bytes: info.Size(), SHA256: fmt.Sprintf("%x", hash.Sum(nil))}
	return ref, nil
}

func sameMemoryFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime() == b.ModTime() &&
		a.Mode() == b.Mode()
}
