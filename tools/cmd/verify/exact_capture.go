//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

type exactCapture struct {
	root, scratch, runKey, commit, goRoot, moduleSeed, trustLock string
	graphify, graphCheckpoint                                    string
	meter                                                        verifyexec.Executor
	requests                                                     map[string]exactCaptureRequest
}

type exactCaptureRequest struct {
	lane   string
	phase  string
	weight int
	memory int
	cpu    float64
}

type exactCaptureResult struct {
	SlotID, Checkpoint     string
	Image                  slot.Image
	ModuleID               string
	Trust                  trust.ColdDerivationPlan
	Outputs                []string
	GraphPath, GraphDigest string
	Scratch                verifyfull.ScratchIdentity
}

type exactCaptureDraft struct {
	Draft          slot.CaptureDraft
	SlotID, Source string
	SourceTree     string
	ManifestSHA256 string
	Graph          exactGraphBinding
}

func (c *exactCapture) run(ctx context.Context, id, dir string, argv, env []string,
	stdout io.Writer,
) error {
	req, ok := c.requests[id]
	if c.meter == nil || !ok || req.lane == "" || req.memory <= 0 || req.cpu <= 0 ||
		(req.phase != "work" && req.phase != "quiet") {
		return fmt.Errorf("no admitted request for %s", id)
	}
	out, err := c.meter.Run(ctx, verifyexec.Job{RunKey: c.runKey, Name: id, Class: "cold",
		Argv: argv, Dir: dir, Env: env, ExactLane: req.lane, CompilerWeight: req.weight,
		MemoryMiB: req.memory, CPUBudgetSeconds: req.cpu, Stdout: stdout, Stderr: os.Stderr})
	if err != nil || out.ExitCode != 0 || out.CPUBudgetExceeded ||
		out.Exact == nil || !out.Exact.Removed || out.ExactMeter == nil ||
		out.ExactMeter.Job != id || out.ExactMeter.Lane != req.lane ||
		out.ExactMeter.RunKey != c.runKey || out.ExactMeter.Phase != req.phase {
		return errors.Join(fmt.Errorf("unproved exact capture job %s", id), err)
	}
	return nil
}

func (c *exactCapture) worker(ctx context.Context, stage, identity, checkpoint string,
	inputs ...string,
) (
	exactCaptureResult, error,
) {
	argv := []string{
		fmt.Sprintf("/proc/%d/exe", os.Getpid()), "_exact_capture_worker",
		stage, c.root, c.scratch, c.runKey, c.commit, c.goRoot, c.moduleSeed, c.trustLock,
		identity, checkpoint, c.graphify,
	}
	argv = append(argv, inputs...)
	env := []string{
		"PATH=" + filepath.Join(c.goRoot, "bin") + ":/usr/bin:/bin", "LANG=C", "LC_ALL=C",
		"HOME=" + filepath.Join(c.scratch, "home"),
		"XDG_CACHE_HOME=" + filepath.Join(c.scratch, "xdg"),
		"TMPDIR=" + filepath.Join(c.scratch, "tmp"),
		"GOROOT=" + c.goRoot, "GOMODCACHE=" + c.moduleSeed,
	}
	var out bytes.Buffer
	id := "exact.setup." + stage
	switch stage {
	case "verify-final-image":
		id = "exact.final.verify-final-image"
	case "final-go-tree-hashes":
		id = verifyfull.ExactFinalTreeHashes
	case "final-go-launcher-hash":
		id = verifyfull.ExactFinalLauncherHash
	case "compiler-ledgers":
		id = verifyfull.ExactFinalCompilerLedgers
	}
	err := c.run(ctx, id, c.root, argv, env, &out)
	var result exactCaptureResult
	if err != nil {
		return result, err
	}
	if out.Len() > 1<<20 {
		return result, errors.New("exact capture result is not bounded")
	}
	err = decodeBoundedJSON(&out, 1<<20+1, &result, true)
	return result, err
}

func (c *exactCapture) acquire(ctx context.Context, p *fullSlots) (*fullLease, error) {
	reserved, err := reserveExactCapture(c.root)
	if err != nil {
		return nil, err
	}
	lease, err := c.capture(ctx, p, reserved)
	if err != nil {
		return nil, errors.Join(err, reserved.release(false))
	}
	return lease, nil
}

func (c *exactCapture) capture(ctx context.Context, p *fullSlots, reserved *reservedSlot) (
	*fullLease, error,
) {
	if c.graphCheckpoint == "" {
		return nil, errors.New("exact capture has no fresh admitted graph")
	}
	first, err := c.worker(ctx, "capture-populate", "", c.graphCheckpoint)
	if err != nil {
		return nil, err
	}
	if first.SlotID == "" || len(first.Checkpoint) != 64 || len(first.Trust.Commands) != 5 ||
		len(first.Outputs) != 5 || len(first.Trust.Env) == 0 {
		return nil, errors.New("exact capture returned an incomplete pre-seal checkpoint")
	}
	reserved.identity = first.SlotID
	trustPasses := 0
	for pass := 1; pass <= 2; pass++ {
		for i, command := range first.Trust.Commands {
			name := fmt.Sprintf("exact.setup.trust-%d-%d", pass, i+1)
			if c.requests[name].weight != 1 {
				return nil, fmt.Errorf("%s does not retain the trust reservation", name)
			}
			if err := c.run(ctx, name, reserved.path, command, first.Trust.Env, os.Stderr); err != nil {
				return nil, err
			}
		}
		stage := fmt.Sprintf("trust-observe-%d", pass)
		result, err := c.worker(ctx, stage, first.SlotID, first.Checkpoint)
		if err != nil || len(result.Outputs) != len(first.Outputs) {
			return nil, errors.Join(errors.New("incomplete scoped trust output observations"), err)
		}
		if slices.Equal(first.Outputs, result.Outputs) {
			trustPasses = pass
			break
		}
		if pass == 2 {
			return nil, errors.New("runtime trust did not reach its original output fixed point")
		}
		first.Outputs = result.Outputs
	}
	last, err := c.worker(ctx, "capture-finish", first.SlotID, first.Checkpoint)
	if err != nil {
		return nil, err
	}
	if err := last.Image.RequireFull(); err != nil || last.SlotID != first.SlotID ||
		last.ModuleID == "" || len(last.Checkpoint) != 64 {
		return nil, errors.Join(errors.New("exact capture returned an unbound image"), err)
	}
	return &fullLease{provider: p, reserved: reserved, image: last.Image,
		moduleCreated: true, moduleID: last.ModuleID,
		exactCheckpoint: last.Checkpoint, exactTrustPasses: trustPasses}, nil
}

func reserveExactCapture(root string) (*reservedSlot, error) {
	dir := filepath.Join(root, ".cache/verify/slots")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "1.lock"),
		os.O_CREATE|os.O_RDONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	reserved := &reservedSlot{path: filepath.Join(root, ".cache/v/1"),
		marker: filepath.Join(dir, "1.marker"), lock: lock, number: 1}
	for _, path := range []string{reserved.path, reserved.marker} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return nil, errors.Join(errors.New("exact capture requires a fresh slot and marker"),
				reserved.release(false))
		}
	}
	marker, err := os.OpenFile(reserved.marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, errors.Join(err, reserved.release(false))
	}
	_, writeErr := marker.WriteString(busySlotMarker)
	if err := errors.Join(writeErr, marker.Close()); err != nil {
		return nil, errors.Join(err, reserved.release(false))
	}
	return reserved, nil
}

func runExactCaptureWorker(args []string) int {
	result, err := exactCaptureWorker(context.Background(), args)
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify exact capture:", err)
		return 2
	}
	return 0
}

func exactCaptureWorker(ctx context.Context, args []string) (exactCaptureResult, error) {
	var result exactCaptureResult
	if len(args) < 11 {
		return result, errors.New("exact capture worker requires its plan and identity")
	}
	stage, root, scratch, run, commit := args[0], args[1], args[2], args[3], args[4]
	goRoot, modules, trustLock, identity, checkpoint := args[5], args[6], args[7], args[8], args[9]
	graphify, inputs := args[10], args[11:]
	_, runErr := runDir(root, run)
	if !filepath.IsAbs(root) || filepath.Clean(root) != root ||
		filepath.Dir(scratch) != filepath.Join(root, ".cache") ||
		runErr != nil || len(commit) != 40 ||
		strings.Trim(commit, "0123456789abcdef") != "" {
		return result, errors.New("wrong exact capture run paths or source identity")
	}
	group, err := os.ReadFile("/proc/self/cgroup")
	wanted := "/tetraverify-exact-" + strings.ReplaceAll(run, "-", "") + ".scope/payload/job-"
	left, leaf, ok := strings.Cut(strings.TrimSpace(string(group)), wanted)
	if err != nil || !ok || !strings.HasPrefix(left, "0::/") ||
		leaf == "" || strings.ContainsAny(leaf, "/\r\n") {
		return result, errors.New("exact capture worker is not in its admitted run")
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/git", "rev-parse", "HEAD", "HEAD^{tree}")
	cmd.Dir = root
	out, err := cmd.Output()
	source, sourceTree, ok := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if err != nil || !ok || source != commit || len(sourceTree) != 40 ||
		strings.Trim(sourceTree, "0123456789abcdef") != "" {
		return result, errors.Join(errors.New("exact capture source commit changed"), err)
	}
	if stage == "graph-refresh" {
		if len(inputs) != 0 || identity != "" || checkpoint != "" {
			return result, errors.New("invalid fresh graph job input")
		}
		return refreshExactGraph(ctx, root, scratch, sourceTree, graphify, goRoot)
	}
	if stage == "compiler-ledgers" {
		if identity != "" || checkpoint != "" || len(inputs) != 0 {
			return result, errors.New("invalid late compiler ledger reader input")
		}
		dir := filepath.Join(root, ".cache/verify/runs", run)
		ledger, inventory, err := verifyfull.ReadExactCompilerLedgers(dir)
		return exactCaptureResult{Outputs: []string{ledger, inventory}}, err
	}
	ctx = slot.WithMetadataHeadroomCheck(ctx, exactCaptureHeadroom)
	m, err := slot.ReadManifest(root)
	if err != nil {
		return result, err
	}
	rawManifest, err := json.Marshal(m)
	if err != nil {
		return result, err
	}
	target, state := filepath.Join(root, ".cache/v/1"), filepath.Join(scratch, "capture.json")
	if stage == "capture-populate" {
		if identity != "" || checkpoint == "" {
			return result, errors.New("exact capture cannot repopulate a slot")
		}
		raw, err := os.ReadFile(filepath.Join(scratch, "graph.json"))
		if err != nil || exactKeeperSHA(raw) != checkpoint {
			return result, errors.Join(errors.New("exact graph receipt changed before capture"), err)
		}
		var graph exactGraphBinding
		if err := decodeJSON(raw, &graph); err != nil || graph.SourceTree != sourceTree {
			return result, errors.Join(errors.New("exact graph does not bind the captured source"), err)
		}
		return exactCapturePopulate(ctx, root, scratch, target, state, goRoot, commit,
			sourceTree, rawManifest, m, graph)
	}
	actual, err := slot.Identity(ctx, target)
	if err != nil || identity == "" || actual != identity {
		return result, errors.Join(errors.New("exact capture identity changed"), err)
	}
	sealed := filepath.Join(scratch, "sealed-image.json")
	switch stage {
	case "verify-initial-image", "verify-final-image", "record-tree-manifest":
		return exactCaptureCheck(ctx, stage, root, target, sealed, run, trustLock,
			identity, checkpoint, sourceTree)
	case "codegraph-copy":
		return copyExactCodeGraph(ctx, target, sealed, identity, checkpoint, sourceTree)
	case "go-tree-hashes", "go-launcher-hash", "final-go-tree-hashes", "final-go-launcher-hash":
		return hashExactScratch(ctx, stage, target, sealed, identity, checkpoint,
			sourceTree, inputs)
	}
	raw, err := os.ReadFile(state)
	if err != nil || exactKeeperSHA(raw) != checkpoint {
		return result, errors.Join(errors.New("exact capture checkpoint changed"), err)
	}
	var draft exactCaptureDraft
	if err := decodeJSON(raw, &draft); err != nil || draft.SlotID != identity ||
		draft.Source != commit || draft.SourceTree != sourceTree ||
		draft.ManifestSHA256 != exactKeeperSHA(rawManifest) {
		return result, errors.Join(errors.New("unbound exact capture checkpoint"), err)
	}
	switch stage {
	case "trust-observe-1", "trust-observe-2":
		digests, err := trust.ColdOutputDigests(target)
		return exactCaptureResult{Outputs: digests}, err
	case "capture-finish":
		image, err := slot.FinishFull(ctx, root, target, m, draft.Draft)
		if err != nil {
			return result, err
		}
		if image.GitTree != sourceTree {
			return result, errors.New("captured Git bytes do not match the frozen source tree")
		}
		if err := draft.Graph.verify(ctx, target, sourceTree); err != nil {
			return result, err
		}
		p := &fullSlots{root: root, moduleSource: modules, goRoot: goRoot,
			manifest: m, trustLock: trustLock, executor: &fullExecutor{}}
		reserved := &reservedSlot{path: target, identity: identity}
		lease := &fullLease{provider: p, reserved: reserved, image: image}
		if err := p.verifyImage(ctx, lease); err != nil {
			return result, err
		}
		if err := lease.seedModuleCache(ctx); err != nil {
			return result, err
		}
		if err := p.verifyImage(ctx, lease); err != nil {
			return result, err
		}
		result = exactCaptureResult{SlotID: identity, ModuleID: lease.moduleID, Image: image,
			GraphDigest: draft.Graph.CodeGraph}
		raw, err := json.Marshal(result)
		if err != nil {
			return exactCaptureResult{}, err
		}
		if err := writeExactCaptureState(sealed, raw); err != nil {
			return exactCaptureResult{}, err
		}
		result.Checkpoint = exactKeeperSHA(raw)
		return result, nil
	default:
		return result, errors.New("unknown exact capture worker stage")
	}
}

func exactCaptureCheck(ctx context.Context, stage, root, target, sealed, run, trustLock,
	identity, checkpoint, sourceTree string,
) (exactCaptureResult, error) {
	result, err := readExactSealedImage(sealed, identity, checkpoint, sourceTree)
	if err != nil {
		return result, err
	}
	p := &fullSlots{root: root, trustLock: trustLock, executor: &fullExecutor{}}
	reserved := &reservedSlot{path: target, identity: identity}
	lease := &fullLease{provider: p, reserved: reserved, image: result.Image,
		moduleCreated: true, moduleID: result.ModuleID}
	if stage == "record-tree-manifest" {
		manifest, err := verifyfull.CaptureTreeManifest(ctx, target, result.Image.GitTree)
		if err != nil {
			return exactCaptureResult{}, err
		}
		runDir := filepath.Join(root, ".cache/verify/runs", run)
		return result, verifyfull.WriteTreeManifest(runDir, manifest)
	}
	return result, p.verifyImage(ctx, lease)
}

func readExactSealedImage(sealed, identity, checkpoint, sourceTree string) (
	exactCaptureResult, error,
) {
	var result exactCaptureResult
	raw, err := os.ReadFile(sealed)
	if err != nil || exactKeeperSHA(raw) != checkpoint {
		return result, errors.Join(errors.New("sealed exact image checkpoint changed"), err)
	}
	if err := decodeJSON(raw, &result); err != nil || result.SlotID != identity ||
		result.Image.RequireFull() != nil || result.Image.GitTree != sourceTree ||
		result.ModuleID == "" {
		return exactCaptureResult{}, errors.Join(errors.New("unbound sealed exact image"), err)
	}
	return result, nil
}

func exactCapturePopulate(ctx context.Context, root, scratch, target, state, goRoot, commit,
	sourceTree string, rawManifest []byte, m slot.Manifest, graph exactGraphBinding,
) (exactCaptureResult, error) {
	var result exactCaptureResult
	draft, err := slot.PopulateFull(ctx, root, target, m)
	if err != nil {
		return result, err
	}
	identity, err := slot.Identity(ctx, target)
	if err != nil {
		return result, err
	}
	d := trust.Deriver{LiveRoot: root, GoBinary: filepath.Join(goRoot, "bin/go"),
		GoCache: filepath.Join(scratch, "trust-go-cache"),
		GoTmp:   filepath.Join(scratch, "trust-go-tmp")}
	for _, dir := range []string{d.GoCache, d.GoTmp} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return result, err
		}
	}
	plan, err := d.ColdPlan(target)
	if err != nil {
		return result, err
	}
	digests, err := trust.ColdOutputDigests(target)
	if err != nil {
		return result, err
	}
	raw, err := json.Marshal(exactCaptureDraft{Draft: draft, SlotID: identity, Source: commit,
		SourceTree: sourceTree, ManifestSHA256: exactKeeperSHA(rawManifest), Graph: graph})
	if err != nil {
		return result, err
	}
	if err := writeExactCaptureState(state, raw); err != nil {
		return result, err
	}
	return exactCaptureResult{SlotID: identity, Checkpoint: exactKeeperSHA(raw),
		Trust: plan, Outputs: digests}, nil
}

func exactCaptureHeadroom(ctx context.Context, path string) error {
	headroom, measured, err := slot.MetadataHeadroom(ctx, path)
	if err != nil || !measured {
		return errors.Join(errors.New("cannot verify exact Btrfs metadata headroom"), err)
	}
	if headroom < 1<<30 {
		return &slot.MetadataHeadroomError{Bytes: headroom}
	}
	return nil
}

func writeExactCaptureState(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	return errors.Join(writeErr, file.Close())
}

func (c *exactCapture) readCompilerLedgers(
	ctx context.Context, dir string,
) (string, string, error) {
	if dir != filepath.Join(c.root, ".cache/verify/runs", c.runKey) {
		return "", "", errors.New("compiler ledger reader does not match the adopted run")
	}
	result, err := c.worker(ctx, "compiler-ledgers", "", "")
	if err != nil || len(result.Outputs) != 2 {
		return "", "", errors.Join(errors.New("metered compiler ledger read is incomplete"), err)
	}
	return result.Outputs[0], result.Outputs[1], nil
}
