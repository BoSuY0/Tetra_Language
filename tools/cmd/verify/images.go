package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/slot"
)

func retainedImageBase(root string) string { return filepath.Join(root, ".cache/verify/images") }
func mutationWorkBase(root string) string  { return filepath.Join(root, ".cache/verify/mutations") }

type imageRecord struct {
	Run, Owner, Image, Path, Status string
	Started                         time.Time
	Identity                        string `json:",omitempty"`
}

type imageState struct {
	record  imageRecord
	leased  bool
	retired bool
	removed bool
	scratch []string
}

var imageLeases = struct {
	sync.Mutex
	files map[string]*os.File
}{files: map[string]*os.File{}}

var defaultImageLimits = slot.RetentionLimits{Count: 24, Bytes: 64 << 30}
var imageRetentionColdLock = filepath.Join(machineLocks, "verify-admission", ".cold.lock")
var requireSlotMetadataHeadroom = slot.RequireMetadataHeadroom
var measureSlotMetadataHeadroom = slot.MetadataHeadroom

const imageLeaseProtocol = "tetra.verify.image-leases.v1"

type artifactCleanupKey struct{}
type detachedArtifactCleanupKey struct{}

var errArtifactCleaned = errors.New("detached artifact cleanup completed")
var cleanupRetentionArtifact = removeRetentionArtifact

// A detached cleaner must not hold the inventory lock while removing files.
// Its caller repeats the retention pass after the lock is reacquired.
func cleanRetentionArtifact(ctx context.Context, f *os.File, artifact retentionArtifact) error {
	detached, _ := ctx.Value(detachedArtifactCleanupKey{}).(bool)
	if !detached {
		return cleanupRetentionArtifact(ctx, artifact)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
		return err
	}
	err := cleanupRetentionArtifact(ctx, artifact)
	lockErr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	if err != nil || lockErr != nil {
		return errors.Join(err, lockErr)
	}
	return errArtifactCleaned
}

func imageInventory(root string) string {
	return filepath.Join(root, ".cache/verify/image-inventory.jsonl")
}

// requireImageHeadroom tries the normal retention pass before refusing a new image.
func requireImageHeadroom(ctx context.Context, root, path string) error {
	err := requireSlotMetadataHeadroom(ctx, path)
	var low *slot.MetadataHeadroomError
	if !errors.As(err, &low) {
		return err
	}
	cleaned, cleanErr := drainRetiredSlots(ctx, root)
	waited, waitErr := waitForRetiredSlots(ctx, root)
	if waitErr != nil {
		return errors.Join(low, cleanErr, waitErr)
	}
	if waited || cleaned {
		headroom, measured, measureErr := measureSlotMetadataHeadroom(ctx, path)
		if measureErr != nil {
			return errors.Join(low, measureErr)
		}
		if measured && headroom >= 1<<30 {
			return nil
		}
		if measured {
			low = &slot.MetadataHeadroomError{Bytes: headroom}
		}
	}
	journal := imageInventory(root)
	for _, dir := range []string{root, filepath.Join(root, ".cache"), filepath.Dir(journal)} {
		if err := canonicalOptionalDirectory(dir); err != nil {
			return errors.Join(low, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(journal), 0o700); err != nil {
		return errors.Join(low, fmt.Errorf("prepare retention: %w", err))
	}
	fd, err := syscall.Open(journal,
		syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return errors.Join(low, fmt.Errorf("open retention inventory: %w", err))
	}
	f := os.NewFile(uintptr(fd), "retention-inventory")
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(low, errors.New("invalid retention inventory"), err)
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Join(low, fmt.Errorf("retention is busy: %w", err))
	}
	cleanupContext := context.WithValue(ctx, artifactCleanupKey{}, true)
	if err := pruneImageInventory(cleanupContext, root, f, defaultImageLimits,
		imageRetentionColdLock); err != nil {
		fmt.Fprintln(os.Stderr, "metadata headroom retention warning:", err)
	}
	_ = syscall.Flock(fd, syscall.LOCK_UN)
	_, cleanupErr := drainRetiredSlots(ctx, root)
	_, waitErr = waitForRetiredSlots(ctx, root)
	if waitErr != nil {
		return errors.Join(low, cleanErr, cleanupErr, waitErr)
	}
	headroom, measured, err := slot.MetadataHeadroom(ctx, path)
	if err != nil {
		return errors.Join(low, err)
	}
	if !measured {
		return low
	}
	if headroom < 1<<30 {
		return &slot.MetadataHeadroomError{Bytes: headroom}
	}
	return nil
}

func addImageToInventory(root string, r ledger.Receipt) error {
	if r.Owner == "" || r.Image == "" || r.Started.IsZero() ||
		(r.Status != "passed" && r.Status != "failed") ||
		r.RetainedImage != filepath.Join(root, ".cache/verify/images", r.Run) {
		return errors.New("invalid retained image receipt")
	}
	dir, err := runDir(root, r.Run)
	if err != nil {
		return err
	}
	// The first read validates the new receipt in full and stores its summary.
	summary, err := ledger.ReadSummary(dir)
	checked := summary.Receipt
	if err != nil || checked.Image != r.Image || checked.Owner != r.Owner ||
		checked.RetainedImage != r.RetainedImage || checked.Status != r.Status {
		return fmt.Errorf("retained image receipt is not durable: %v", err)
	}
	path := imageInventory(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	states, protocol, err := readImageJournal(f)
	if err != nil {
		return err
	}
	identity, _ := slot.RetainedIdentity(context.Background(), r.RetainedImage)
	next := imageRecord{Run: r.Run, Owner: r.Owner, Image: r.Image, Path: r.RetainedImage,
		Status: r.Status, Started: r.Started, Identity: identity}
	exists := false
	for _, state := range states {
		record := state.record
		if record.Run == r.Run {
			if !state.retired && record.Run == next.Run && record.Owner == next.Owner &&
				record.Image == next.Image &&
				record.Path == next.Path && record.Status == next.Status &&
				record.Started.Equal(next.Started) &&
				(record.Identity == "" || record.Identity == next.Identity) {
				exists = true
				break
			}
			return errors.New("conflicting image inventory record")
		}
	}
	if !protocol {
		// Older clients reject this marker instead of reading leased images
		// without the lease protocol. Earlier records stay protected.
		marker := map[string]string{"lease_protocol": imageLeaseProtocol}
		if err := appendImageEvent(f, marker); err != nil {
			return err
		}
	}
	if !exists {
		if err := appendImageEvent(f, next); err != nil {
			return err
		}
	}
	return pruneImageInventory(context.Background(), root, f, defaultImageLimits,
		imageRetentionColdLock)
}

func readImageRecords(r io.Reader) ([]imageRecord, error) {
	states, err := readImageStates(r)
	if err != nil {
		return nil, err
	}
	var records []imageRecord
	for _, state := range states {
		if !state.retired && !state.removed {
			records = append(records, state.record)
		}
	}
	return records, nil
}

func readImageStates(r io.Reader) ([]imageState, error) {
	states, _, err := readImageJournal(r)
	return states, err
}

func readImageJournal(r io.Reader) ([]imageState, bool, error) {
	var states []imageState
	protocol := false
	indexes := map[string]int{}
	reader := bufio.NewReader(r)
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			return states, protocol, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("truncated image inventory: %w", err)
		}
		var event struct {
			Protocol string   `json:"lease_protocol"`
			Retired  string   `json:"retired"`
			Removed  string   `json:"removed"`
			Adopted  string   `json:"adopted"`
			Identity string   `json:"identity"`
			Scratch  []string `json:"scratch"`
		}
		if err := decodeJSON(line, &event); err != nil {
			return nil, false, errors.New("invalid image inventory record")
		}
		if event.Protocol != "" {
			if protocol || event.Protocol != imageLeaseProtocol || event.Retired != "" ||
				event.Removed != "" || event.Adopted != "" {
				return nil, false, errors.New("invalid image lease protocol marker")
			}
			protocol = true
			continue
		}
		if event.Adopted != "" {
			index, ok := indexes[event.Adopted]
			if !protocol || !ok || event.Identity == "" || event.Retired != "" ||
				event.Removed != "" || states[index].retired || states[index].removed ||
				(states[index].record.Identity != "" &&
					states[index].record.Identity != event.Identity) {
				return nil, false, errors.New("invalid image adoption record")
			}
			states[index].record.Identity = event.Identity
			states[index].leased = true
			continue
		}
		if event.Retired != "" || event.Removed != "" {
			id := event.Retired
			if id == "" {
				id = event.Removed
			}
			index, ok := indexes[id]
			if !ok || !states[index].leased || event.Retired != "" && event.Removed != "" ||
				states[index].removed ||
				(event.Retired != "" && states[index].retired) ||
				(event.Removed != "" && !states[index].retired) {
				return nil, false, errors.New("invalid image retirement record")
			}
			if event.Retired != "" {
				states[index].retired, states[index].scratch = true, event.Scratch
			} else {
				states[index].removed = true
			}
			continue
		}
		var record imageRecord
		if err := decodeJSON(line, &record); err != nil || record.Run == "" ||
			record.Owner == "" || record.Path == "" || record.Image == "" || record.Started.IsZero() ||
			(record.Status != "passed" && record.Status != "failed") {
			return nil, false, errors.New("invalid image inventory record")
		}
		if _, exists := indexes[record.Run]; exists {
			return nil, false, errors.New("duplicate image inventory record")
		}
		indexes[record.Run] = len(states)
		states = append(states, imageState{record: record, leased: protocol})
	}
}

func appendImageEvent(f *os.File, event any) error {
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(event); err != nil {
		return err
	}
	return f.Sync()
}

func ownedImages(root, owner string) ([]imageRecord, error) {
	f, err := os.Open(imageInventory(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	records, err := readImageRecords(f)
	if err != nil {
		return nil, err
	}
	var result []imageRecord
	for _, record := range records {
		if record.Owner != owner {
			continue
		}
		dir, err := runDir(root, record.Run)
		if err != nil || record.Path != filepath.Join(root, ".cache/verify/images", record.Run) {
			return nil, fmt.Errorf("unsafe image inventory run %s", record.Run)
		}
		summary, err := ledger.ReadSummary(dir)
		r := summary.Receipt
		if err != nil || r.Run != record.Run || r.Owner != record.Owner || r.Image != record.Image ||
			r.RetainedImage != record.Path || r.Status != record.Status || !r.Started.Equal(record.Started) {
			return nil, fmt.Errorf("image inventory does not match receipt %s: %v", record.Run, err)
		}
		info, err := os.Lstat(record.Path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("retained image unavailable for %s", record.Run)
		}
		if err := holdImageForProcess(root, record.Run); err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Started.Before(result[j].Started) })
	return result, nil
}

// Readers retain shared leases until this process and its inheriting children
// exit. That covers compose, bisection and notices after inventory lookup.
func holdImageForProcess(root, run string) error {
	key := filepath.Join(root, ".cache/verify/image-leases", run+".lock")
	imageLeases.Lock()
	defer imageLeases.Unlock()
	if imageLeases.files[key] != nil {
		return nil
	}
	f, err := openImageLease(root, run)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		f.Close()
		return err
	}
	// Keep this descriptor above the admission protocol's reserved descriptors.
	// F_DUPFD makes it inheritable, so an orphaned Git or Btrfs child keeps the
	// image pinned after its owner dies. A child may conservatively keep it longer.
	fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_DUPFD, 64)
	if errno != 0 {
		f.Close()
		return errno
	}
	inherited := os.NewFile(fd, "image-lease")
	if err := f.Close(); err != nil {
		inherited.Close()
		return err
	}
	imageLeases.files[key] = inherited
	return nil
}

func openImageLease(root, run string) (*os.File, error) {
	if _, err := runDir(root, run); err != nil {
		return nil, err
	}
	dir := filepath.Join(root, ".cache/verify/image-leases")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return nil, errors.Join(errors.New("image lease directory is not canonical"), err)
	}
	fd, err := syscall.Open(filepath.Join(dir, run+".lock"),
		syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "image-lease")
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.Join(errors.New("invalid image lease file"), err)
	}
	return f, nil
}

type retentionImage struct {
	state   imageState
	receipt ledger.Receipt
	size    uint64
}

type retentionArtifact struct {
	path, parent, run, kind, identity string
	retirement                        string
	scratch                           []string
	device, inode                     uint64
	started                           time.Time
	eligible                          bool
	retiring                          bool
}

type artifactRun struct {
	dir         string
	receipt     ledger.Receipt
	receiptRead bool
	trials      map[string]mutate.Trial
	duplicate   map[string]bool
	uncertain   map[string]bool
	report      bool
	unsafe      bool
	module      string
}

func (state *artifactRun) loadReceipt(run string) {
	if state.receiptRead {
		return
	}
	state.receiptRead = true
	summary, err := ledger.ReadSummary(state.dir)
	if receipt := summary.Receipt; err == nil && receipt.Run == run && !receipt.Started.IsZero() {
		state.receipt = receipt
	}
}

// additionalImageInventory records only artifacts whose ownership can be tied
// to a terminal receipt. Every other discovered artifact remains protected.
func additionalImageInventory(ctx context.Context, root string) (
	map[string]retentionArtifact, []slot.RetentionItem, error,
) {
	runs := map[string]*artifactRun{}
	runsBase := filepath.Join(root, ".cache/verify/runs")
	if err := canonicalOptionalDirectory(runsBase); err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(runsBase)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(runsBase, entry.Name())
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil || resolved != dir {
			continue
		}
		state := &artifactRun{dir: dir, trials: map[string]mutate.Trial{}, duplicate: map[string]bool{},
			uncertain: map[string]bool{}}
		runs[entry.Name()] = state
		if _, err := runDir(root, entry.Name()); err != nil {
			state.receiptRead = true // An invalid run name cannot own an artifact.
			continue
		}
		// Read every report to detect cross-run claims and recover retirement
		// markers after an image disappears. Other receipts can wait for a match.
		ordinary, ordinaryErr := readOrdinaryMutationReport(filepath.Join(dir, "mutation.json"))
		cold, coldErr := verifyfull.ReadMutationReport(dir)
		if ordinaryErr == nil && errors.Is(coldErr, os.ErrNotExist) {
			state.report = true
			state.addTrials(ordinary.Trials)
		} else if coldErr == nil && errors.Is(ordinaryErr, os.ErrNotExist) {
			state.report = true
			state.addTrials(cold.Report.Trials)
		}
		if state.report {
			state.loadReceipt(entry.Name())
		}
	}
	artifacts := map[string]retentionArtifact{}
	var items []slot.RetentionItem
	add := func(a retentionArtifact, size uint64) {
		id := a.kind + ":" + a.path
		artifacts[id] = a
		items = append(items, slot.RetentionItem{ID: id, Started: a.started,
			Bytes: size, Protected: true})
	}
	measure := func(path string) (uint64, error) {
		size, err := slot.AllocatedBytes(ctx, path)
		if err != nil {
			return 0, fmt.Errorf("measure retained artifact %s: %w", path, err)
		}
		return size, nil
	}
	workBase := mutationWorkBase(root)
	if err := canonicalOptionalDirectory(workBase); err != nil {
		return nil, nil, err
	}
	workEntries, err := os.ReadDir(workBase)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	for _, entry := range workEntries {
		path := filepath.Join(workBase, entry.Name())
		size, err := measure(path)
		if err != nil {
			return nil, nil, err
		}
		a := retentionArtifact{path: path, parent: workBase, run: entry.Name(), kind: "work"}
		state := runs[a.run]
		if state != nil {
			state.loadReceipt(a.run)
			a.started = state.receipt.Started
		}
		info, statErr := os.Lstat(path)
		if statErr != nil {
			return nil, nil, statErr
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if ok {
			a.device, a.inode = uint64(stat.Dev), stat.Ino
		}
		a.eligible = state != nil && state.report && !state.unsafe &&
			!state.receipt.Started.IsZero() && entry.IsDir() && ok && stat.Ino != 256
		if entry.IsDir() {
			discovered := map[string]bool{}
			children, err := os.ReadDir(path)
			if err != nil {
				return nil, nil, err
			}
			for _, child := range children {
				if child.Name() == "trust-gotmp" && child.IsDir() {
					continue
				}
				if !strings.HasPrefix(child.Name(), "mutant-") || !child.IsDir() {
					a.eligible = false
					continue
				}
				parent := filepath.Join(path, child.Name())
				imagePath := filepath.Join(parent, "image")
				if _, err := os.Lstat(imagePath); errors.Is(err, os.ErrNotExist) {
					remaining, readErr := os.ReadDir(parent)
					if readErr != nil || len(remaining) != 0 {
						a.eligible = false
					}
					continue
				} else if err != nil {
					return nil, nil, err
				}
				imageSize, err := measure(imagePath)
				if err != nil || imageSize > size {
					return nil, nil, errors.Join(errors.New("invalid mutation work size"), err)
				}
				size -= imageSize
				image := retainedMutant(ctx, imagePath, parent, runs)
				add(image, imageSize)
				discovered[imagePath] = true
				// Remove a work directory only in a later pass, after its images are gone.
				a.eligible = false
			}
			walkErr := filepath.WalkDir(path, func(current string, item os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				if !item.IsDir() || current == path {
					return nil
				}
				if discovered[current] {
					return filepath.SkipDir
				}
				info, err := item.Info()
				if err != nil {
					return err
				}
				stat, ok := info.Sys().(*syscall.Stat_t)
				if !ok || stat.Ino != 256 {
					return nil
				}
				imageSize, err := measure(current)
				if err != nil || imageSize > size {
					return errors.Join(errors.New("invalid unrecorded work image size"), err)
				}
				size -= imageSize
				add(retentionArtifact{path: current, kind: "unrecorded"}, imageSize)
				a.eligible = false
				return filepath.SkipDir
			})
			if walkErr != nil {
				return nil, nil, walkErr
			}
		}
		add(a, size)
	}
	base := slotTreeBase(root)
	if err := canonicalOptionalDirectory(base); err != nil {
		return nil, nil, err
	}
	entries, err = os.ReadDir(base)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "mutant-") {
			continue
		}
		path := filepath.Join(base, entry.Name())
		size, err := measure(path)
		if err != nil {
			return nil, nil, err
		}
		add(retainedMutant(ctx, path, base, runs), size)
	}
	for run, state := range runs {
		parent := filepath.Join(runsBase, run, "replay")
		if err := canonicalOptionalDirectory(parent); err != nil {
			// A symbolic replay directory is itself protected; do not follow it.
			info, statErr := os.Lstat(parent)
			if statErr != nil || info.Mode()&os.ModeSymlink == 0 {
				return nil, nil, err
			}
			size, sizeErr := measure(parent)
			if sizeErr != nil {
				return nil, nil, sizeErr
			}
			add(retentionArtifact{path: parent, run: run, kind: "unrecorded"}, size)
			continue
		}
		path := filepath.Join(parent, "sealed-modules")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		size, err := measure(path)
		if err != nil {
			return nil, nil, err
		}
		state.loadReceipt(run)
		state.module = replayModulesIdentity(filepath.Join(runsBase, run, "ledger.jsonl"))
		identity, idErr := slot.RetainedIdentity(ctx, path)
		a := retentionArtifact{path: path, parent: filepath.Dir(path), run: run,
			kind: "replay", identity: identity, started: state.receipt.Started}
		a.eligible = idErr == nil && identity == state.module && state.module != "" &&
			!state.receipt.Started.IsZero()
		add(a, size)
	}
	// A crash after the image disappeared can leave only its retirement record.
	for run, state := range runs {
		if !state.report || state.receipt.Started.IsZero() {
			continue
		}
		for path := range state.trials {
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				continue
			}
			marker := mutantRetirementPath(state.dir, path)
			record, err := readMutantRetirement(marker)
			if err != nil || record.Run != run || record.Path != path {
				continue
			}
			a := retentionArtifact{path: path, run: run, kind: "retirement", retirement: marker,
				identity: record.Identity, scratch: record.Scratch, started: state.receipt.Started,
				eligible: true, retiring: true}
			artifacts["retirement:"+marker] = a
		}
	}
	return artifacts, items, nil
}

func (state *artifactRun) addTrials(trials []mutate.Trial) {
	for _, trial := range trials {
		state.unsafe = state.unsafe || trial.ScopeUncertain
		if trial.RetainedAt == "" {
			continue
		}
		state.uncertain[trial.RetainedAt] = state.uncertain[trial.RetainedAt] || trial.ScopeUncertain
		if _, exists := state.trials[trial.RetainedAt]; exists {
			state.unsafe = true
			state.duplicate[trial.RetainedAt] = true
		}
		state.trials[trial.RetainedAt] = trial
	}
}

func readOrdinaryMutationReport(path string) (mutate.Report, error) {
	var payload struct {
		Report *mutate.Report `json:"report"`
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return mutate.Report{}, errors.Join(err, errors.New("invalid mutation report"))
	}
	file, err := os.Open(path)
	if err != nil {
		return mutate.Report{}, err
	}
	defer file.Close()
	if err := decodeBoundedJSON(file, 64<<20, &payload, false); err != nil || payload.Report == nil {
		return mutate.Report{}, errors.Join(errors.New("invalid mutation report"), err)
	}
	return *payload.Report, nil
}

func retainedMutant(ctx context.Context, path, parent string,
	runs map[string]*artifactRun) retentionArtifact {
	a := retentionArtifact{path: path, parent: parent, kind: "mutant"}
	var owner *artifactRun
	for _, state := range runs {
		if state.uncertain[path] {
			fmt.Fprintf(os.Stderr, "retention warning: uncertain mutant image %s; "+
				"after confirming all related processes stopped, use btrfs property set -ts "+
				"to turn off ro on it and nested subvolumes, make directories writable, "+
				"then remove contents and rmdir deepest first without following links\n", path)
			break
		}
	}
	for run, state := range runs {
		trial, ok := state.trials[path]
		if !ok {
			continue
		}
		if a.run != "" {
			a.eligible = false
			return a
		}
		a.run, a.started = run, state.receipt.Started
		owner = state
		if state.uncertain[path] {
			continue
		}
		switch trial.Status {
		case "caught", "invalid", "incomplete", "abandoned":
			a.eligible = state.report && !state.duplicate[path] && !state.receipt.Started.IsZero()
		}
	}
	if a.eligible {
		var err error
		a.identity, err = slot.RetainedIdentity(ctx, path)
		if err == nil {
			a.retirement = mutantRetirementPath(owner.dir, path)
			record, recordErr := readMutantRetirement(a.retirement)
			if recordErr == nil {
				if record.Run != a.run || record.Path != path || record.Identity != a.identity {
					err = errors.New("mutant retirement identity changed")
				} else {
					a.scratch, a.retiring = record.Scratch, true
				}
			} else if !errors.Is(recordErr, os.ErrNotExist) {
				err = recordErr
			} else {
				var manifest slot.Manifest
				manifest, err = slot.ReadManifest(path)
				a.scratch = manifest.Scratch
			}
			if err == nil {
				err = slot.ValidateRetainedCleanup(ctx, path, a.identity, a.scratch)
			}
		}
		a.eligible = err == nil && filepath.Dir(path) == parent
	}
	return a
}

func canonicalOptionalDirectory(path string) error {
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || resolved != path {
		return errors.Join(fmt.Errorf("retention directory is not canonical: %s", path), err)
	}
	return nil
}

func replayModulesIdentity(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	identity := ""
	for scanner.Scan() {
		var event ledger.Event
		if decodeJSON(scanner.Bytes(), &event) != nil {
			return ""
		}
		if event.Kind == "replay_modules" && event.Status == "sealed" {
			var detail struct {
				Identity string `json:"subvolume_identity"`
				Digest   string `json:"content_sha256"`
			}
			if identity != "" || decodeJSON([]byte(event.Detail), &detail) != nil ||
				detail.Identity == "" || detail.Digest == "" {
				return ""
			}
			identity = detail.Identity
		}
	}
	if scanner.Err() != nil {
		return ""
	}
	return identity
}

// pruneImageInventory is called under the inventory's exclusive lock, only
// after an ordinary run records its retained image. It never runs on a timer.
func pruneImageInventory(ctx context.Context, root string, f *os.File,
	limits slot.RetentionLimits, coldLock string) (result error) {
	removeArtifacts, _ := ctx.Value(artifactCleanupKey{}).(bool)
	var legacyScanErr error
	defer func() { result = errors.Join(result, legacyAdoptionWarning(legacyScanErr)) }()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	states, protocol, err := readImageJournal(f)
	if err != nil {
		return err
	}
	base := retainedImageBase(root)
	entries, err := os.ReadDir(base)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	byName := make(map[string]os.DirEntry, len(entries))
	for _, entry := range entries {
		byName[entry.Name()] = entry
	}
	images := make(map[string]retentionImage)
	lastGreen := make(map[string]imageRecord)
	lastFailure := make(map[string]imageRecord)
	ownerActivity := make(map[string]imageRecord)
	items := make([]slot.RetentionItem, 0, len(entries))
	pending := false
	var adoptionProblems []string
	legacyScanned := false
	for _, state := range states {
		if state.removed {
			continue
		}
		record := state.record
		dir, err := runDir(root, record.Run)
		if err != nil || record.Path != filepath.Join(base, record.Run) {
			return fmt.Errorf("unsafe image inventory run %s", record.Run)
		}
		summary, err := ledger.ReadSummary(dir)
		receipt := summary.Receipt
		if err != nil || receipt.Run != record.Run || receipt.Owner != record.Owner ||
			receipt.Image != record.Image || receipt.RetainedImage != record.Path ||
			receipt.Status != record.Status || !receipt.Started.Equal(record.Started) {
			return fmt.Errorf("image inventory does not match receipt %s: %v", record.Run, err)
		}
		if !state.retired {
			owner := retentionOwner(record)
			previous, exists := ownerActivity[owner]
			if !exists || previous.Started.Before(record.Started) ||
				(previous.Started.Equal(record.Started) && previous.Run < record.Run) {
				ownerActivity[owner] = record
			}
		}
		if !state.retired && record.Status == "passed" {
			owner := retentionOwner(record)
			previous, exists := lastGreen[owner]
			if !exists || previous.Started.Before(record.Started) ||
				(previous.Started.Equal(record.Started) && previous.Run < record.Run) {
				lastGreen[owner] = record
			}
		}
		if !state.retired && record.Status == "failed" {
			owner := retentionOwner(record)
			previous, exists := lastFailure[owner]
			if !exists || previous.Started.Before(record.Started) ||
				(previous.Started.Equal(record.Started) && previous.Run < record.Run) {
				lastFailure[owner] = record
			}
		}
		if _, exists := byName[record.Run]; !exists {
			if !state.retired {
				return fmt.Errorf("retained image unavailable for %s", record.Run)
			}
			held, err := retiredImageHeld(root, record.Run)
			if err != nil {
				return err
			}
			if held {
				continue
			}
			if err := appendImageEvent(f, map[string]string{"removed": record.Run}); err != nil {
				return err
			}
			continue
		}
		delete(byName, record.Run)
		if !state.leased && !legacyScanned {
			legacyScanErr = legacyReadersStopped(root)
			legacyScanned = true
		}
		if (!state.leased && legacyScanErr == nil || state.leased && record.Identity == "") &&
			!state.retired {
			identity, identityErr := slot.RetainedIdentity(ctx, record.Path)
			if identityErr == nil && (record.Identity == "" || record.Identity == identity) {
				if !protocol {
					if err := appendImageEvent(f, map[string]string{
						"lease_protocol": imageLeaseProtocol,
					}); err != nil {
						return err
					}
					protocol = true
				}
				if err := appendImageEvent(f, map[string]string{
					"adopted": record.Run, "identity": identity,
				}); err != nil {
					return err
				}
				record.Identity, state.record.Identity, state.leased = identity, identity, true
			} else {
				adoptionProblems = append(adoptionProblems, record.Run)
			}
		}
		size, err := retainedImageBytes(ctx, root, state)
		if err != nil {
			return fmt.Errorf("measure retained image %s: %w", record.Run, err)
		}
		images[record.Run] = retentionImage{state: state, receipt: receipt, size: size}
		items = append(items, slot.RetentionItem{ID: record.Run, Started: record.Started,
			Bytes: size, Protected: true})
		pending = pending || state.retired
	}
	// Unrecorded or partially created artifacts count toward both bounds but
	// are never deleted without a durable receipt and identity.
	for name := range byName {
		size, err := slot.AllocatedBytes(ctx, filepath.Join(base, name))
		if err != nil {
			return fmt.Errorf("measure unrecorded image %s: %w", name, err)
		}
		items = append(items, slot.RetentionItem{ID: "unrecorded:" + name,
			Bytes: size, Protected: true})
	}
	artifacts, extra, err := additionalImageInventory(ctx, root)
	if err != nil {
		return err
	}
	items = append(items, extra...)
	for _, artifact := range artifacts {
		pending = pending || artifact.eligible && (artifact.kind == "replay" || artifact.retiring)
	}
	initial, err := slot.PlanRetention(items, limits)
	if err != nil || (!initial.OverLimit && !pending) {
		return errors.Join(err, imageAdoptionWarning(adoptionProblems))
	}
	if err := os.MkdirAll(filepath.Dir(coldLock), 0o700); err != nil {
		return err
	}
	cold, err := os.OpenFile(coldLock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer cold.Close()
	if err := syscall.Flock(int(cold.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("retention postponed while a cold run holds its lock: %w", err)
	}
	defer syscall.Flock(int(cold.Fd()), syscall.LOCK_UN)
	anchors, err := anchorImageDigests(filepath.Join(root, ".cache/verify/anchors"))
	if err != nil {
		return err
	}
	owners := make([]string, 0, len(ownerActivity))
	for owner := range ownerActivity {
		owners = append(owners, owner)
	}
	sort.Slice(owners, func(i, j int) bool {
		a, b := ownerActivity[owners[i]], ownerActivity[owners[j]]
		if a.Started.Equal(b.Started) {
			return a.Run > b.Run
		}
		return a.Started.After(b.Started)
	})
	if len(owners) > 4 {
		owners = owners[:4]
	}
	locked := map[string]*os.File{}
	runLocks := map[string]*os.File{}
	defer func() {
		for _, lease := range locked {
			_ = syscall.Flock(int(lease.Fd()), syscall.LOCK_UN)
			_ = lease.Close()
		}
		for _, lock := range runLocks {
			_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			_ = lock.Close()
		}
	}()
	latestRun := ""
	var latest time.Time
	for _, artifact := range artifacts {
		if artifact.kind != "replay" && artifact.kind != "retirement" &&
			artifact.run != "" && !artifact.started.IsZero() &&
			(latestRun == "" || latest.Before(artifact.started) ||
				latest.Equal(artifact.started) && latestRun < artifact.run) {
			latestRun, latest = artifact.run, artifact.started
		}
	}
	for _, artifact := range artifacts {
		if !artifact.eligible || runLocks[artifact.run] != nil {
			continue
		}
		lock, err := lockRetentionRun(root, artifact.run, artifact.started)
		if err != nil {
			continue // Active, incomplete or changed runs stay protected.
		}
		runLocks[artifact.run] = lock
	}
	releaseUnrelatedLocks := func(run string) {
		detached, _ := ctx.Value(detachedArtifactCleanupKey{}).(bool)
		if !detached {
			return
		}
		for id, lease := range locked {
			_ = syscall.Flock(int(lease.Fd()), syscall.LOCK_UN)
			_ = lease.Close()
			delete(locked, id)
		}
		for id, lock := range runLocks {
			if id != run {
				_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
				_ = lock.Close()
				delete(runLocks, id)
			}
		}
	}
	for _, artifact := range artifacts {
		if removeArtifacts && artifact.kind == "retirement" && artifact.eligible &&
			runLocks[artifact.run] != nil {
			releaseUnrelatedLocks(artifact.run)
			if err := cleanRetentionArtifact(ctx, f, artifact); err != nil {
				return err
			}
		}
	}
	remainingExtra := items[:0]
	for _, item := range items {
		artifact, known := artifacts[item.ID]
		if known && (artifact.kind == "replay" || artifact.retiring) && artifact.eligible &&
			runLocks[artifact.run] != nil {
			if removeArtifacts {
				releaseUnrelatedLocks(artifact.run)
				if err := cleanRetentionArtifact(ctx, f, artifact); err != nil {
					return err
				}
			}
			continue
		}
		remainingExtra = append(remainingExtra, item)
	}
	items = remainingExtra
	// kept names what protects each remaining item, for the over-limit warning.
	kept := map[string]string{}
	unprotect := func(recent []string) error {
		recentOwners := make(map[string]bool, len(recent))
		for _, owner := range recent {
			recentOwners[owner] = true
		}
		for i := range items {
			if !items[i].Protected {
				continue
			}
			if artifact, known := artifacts[items[i].ID]; known {
				if artifact.eligible && artifact.kind != "replay" &&
					artifact.run != latestRun && runLocks[artifact.run] != nil {
					items[i].Protected = false
				} else {
					kept[items[i].ID] = artifact.kind
				}
				continue
			}
			image, known := images[items[i].ID]
			if !known {
				kept[items[i].ID] = "unrecorded"
				continue
			}
			r := image.state.record
			owner := retentionOwner(r)
			latest := recentOwners[owner] && (lastGreen[owner].Run == r.Run && r.Status == "passed" ||
				lastFailure[owner].Run == r.Run && r.Status == "failed")
			switch {
			case !image.state.leased || r.Identity == "":
				kept[r.Run] = "not adopted"
			case image.receipt.CaptureLevel != slot.Quick:
				kept[r.Run] = "complete capture"
			case anchors[r.Image] || anchors[r.Path]:
				kept[r.Run] = "anchor"
			case latest:
				kept[r.Run] = "recent owner"
			default:
				lease, err := openImageLease(root, r.Run)
				if err != nil {
					return err
				}
				err = syscall.Flock(int(lease.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
				if err != nil {
					lease.Close()
					if errors.Is(err, syscall.EWOULDBLOCK) {
						kept[r.Run] = "lease"
						continue
					}
					return err
				}
				locked[r.Run] = lease
				items[i].Protected = false
			}
		}
		return nil
	}
	// The latest images of up to four recent owners are protected. When those
	// do not fit the bounds, the least recently active owners lose that
	// protection first; the most recent owner always keeps it.
	for n := len(owners); ; n-- {
		if err := unprotect(owners[:n]); err != nil {
			return err
		}
		trial, err := slot.PlanRetention(items, limits)
		if err != nil {
			return err
		}
		if !trial.OverLimit || n <= 1 {
			break
		}
	}
	// Finish an interrupted retirement before selecting additional images.
	sort.Slice(items, func(i, j int) bool {
		if items[i].Started.Equal(items[j].Started) {
			return items[i].ID < items[j].ID
		}
		return items[i].Started.Before(items[j].Started)
	})
	remaining := items[:0]
	for _, item := range items {
		image, known := images[item.ID]
		if known && image.state.retired && !item.Protected {
			if err := removeRetainedImage(ctx, root, f, image); err != nil {
				return err
			}
			continue
		}
		remaining = append(remaining, item)
	}
	plan, err := slot.PlanRetention(remaining, limits)
	if err != nil {
		return err
	}
	for _, id := range plan.Remove {
		if artifact, ok := artifacts[id]; ok {
			if removeArtifacts {
				releaseUnrelatedLocks(artifact.run)
				if err := cleanRetentionArtifact(ctx, f, artifact); err != nil {
					return err
				}
			}
		} else {
			if err := removeRetainedImage(ctx, root, f, images[id]); err != nil {
				return err
			}
		}
	}
	if plan.OverLimit {
		reasons := map[string]int{}
		for _, item := range remaining {
			if item.Protected {
				reasons[kept[item.ID]]++
			}
		}
		names := make([]string, 0, len(reasons))
		for reason := range reasons {
			names = append(names, reason)
		}
		sort.Strings(names)
		for i, reason := range names {
			names[i] = fmt.Sprintf("%d %s", reasons[reason], reason)
		}
		return errors.Join(fmt.Errorf("retention bounds exceeded: %d kept items (%s), "+
			"%d allocated bytes", plan.Count, strings.Join(names, ", "), plan.Bytes),
			imageAdoptionWarning(adoptionProblems))
	}
	return imageAdoptionWarning(adoptionProblems)
}

func legacyAdoptionWarning(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("pre-lease images remain protected; an older reader may be running: %w", err)
}

func imageAdoptionWarning(runs []string) error {
	if len(runs) == 0 {
		return nil
	}
	sort.Strings(runs)
	return fmt.Errorf("legacy images remain protected; identity could not be adopted: %s",
		strings.Join(runs, ", "))
}

func lockRetentionRun(root, run string, started time.Time) (*os.File, error) {
	dir, err := runDir(root, run)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open(filepath.Join(dir, "owner.lock"),
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "retention-run-lock")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, errors.Join(errors.New("invalid run lock"), err)
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	summary, err := ledger.ReadSummary(dir)
	receipt := summary.Receipt
	if err != nil || receipt.Run != run || !receipt.Started.Equal(started) {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		file.Close()
		return nil, errors.Join(errors.New("run receipt changed"), err)
	}
	return file, nil
}

type mutantRetirement struct {
	Schema   string   `json:"schema"`
	Run      string   `json:"run"`
	Path     string   `json:"path"`
	Identity string   `json:"identity"`
	Scratch  []string `json:"scratch"`
}

func mutantRetirementPath(runDir, path string) string {
	sum := sha256.Sum256([]byte(path))
	return filepath.Join(runDir, ".retiring-mutant-"+hex.EncodeToString(sum[:])+".json")
}

func readMutantRetirement(path string) (mutantRetirement, error) {
	var record mutantRetirement
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return record, err
	}
	file := os.NewFile(uintptr(fd), "mutant-retirement")
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return record, errors.Join(errors.New("invalid mutant retirement file"), err)
	}
	if err := decodeBoundedJSON(file, 1<<20, &record, true); err != nil {
		return record, err
	}
	if record.Schema != "tetra.verify.mutant-retirement.v1" || record.Run == "" ||
		record.Path == "" || record.Identity == "" {
		return record, errors.New("invalid mutant retirement record")
	}
	return record, nil
}

func writeMutantRetirement(a retentionArtifact) error {
	want := mutantRetirement{Schema: "tetra.verify.mutant-retirement.v1", Run: a.run,
		Path: a.path, Identity: a.identity, Scratch: a.scratch}
	check := func() error {
		got, err := readMutantRetirement(a.retirement)
		if err != nil {
			return err
		}
		if got.Schema != want.Schema || got.Run != want.Run || got.Path != want.Path ||
			got.Identity != want.Identity || !slices.Equal(got.Scratch, want.Scratch) {
			return errors.New("mutant retirement record changed")
		}
		return nil
	}
	if err := check(); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(a.retirement)
	file, err := os.CreateTemp(dir, ".retiring-mutant-tmp-")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	if err = json.NewEncoder(file).Encode(want); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Link(temp, a.retirement); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := check(); err != nil {
			return err
		}
	}
	return syncRetirementDirectory(dir)
}

func removeMutantRetirement(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncRetirementDirectory(filepath.Dir(path))
}

func syncRetirementDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func removeRetentionArtifact(ctx context.Context, a retentionArtifact) error {
	if a.kind == "retirement" {
		if _, err := os.Lstat(a.path); !errors.Is(err, os.ErrNotExist) {
			return errors.New("retiring mutant reappeared")
		}
		return removeMutantRetirement(a.retirement)
	}
	if filepath.Dir(a.path) != a.parent {
		return fmt.Errorf("unsafe retained artifact parent: %s", a.path)
	}
	parent, err := filepath.EvalSymlinks(a.parent)
	if err != nil || parent != a.parent {
		return errors.Join(fmt.Errorf("unsafe retained artifact parent: %s", a.parent), err)
	}
	if a.kind == "work" {
		err = slot.CleanupRetainedDirectory(ctx, a.parent, a.path, a.device, a.inode)
	} else {
		if a.kind == "mutant" {
			if err := writeMutantRetirement(a); err != nil {
				return err
			}
		}
		err = slot.CleanupRetained(ctx, a.path, a.identity, a.scratch)
	}
	if err != nil {
		return fmt.Errorf("remove retained %s %s: %w", a.kind, a.path, err)
	}
	if a.kind == "mutant" {
		return removeMutantRetirement(a.retirement)
	}
	return nil
}

// Without a subscriber, the runner uses its unique run ID as a temporary owner.
// Group those records so every ordinary run does not become a permanent green.
func retentionOwner(record imageRecord) string {
	if record.Owner == record.Run {
		return ""
	}
	return record.Owner
}

func removeRetainedImage(ctx context.Context, root string, f *os.File, image retentionImage) error {
	record := image.state.record
	scratch := image.state.scratch
	if !image.state.retired {
		manifest, err := slot.ReadManifest(record.Path)
		if err != nil {
			return fmt.Errorf("retained image manifest %s: %w", record.Run, err)
		}
		scratch = manifest.Scratch
	}
	if err := slot.ValidateRetainedCleanup(ctx, record.Path, record.Identity, scratch); err != nil {
		return fmt.Errorf("retained image %s is unsafe to remove: %w", record.Run, err)
	}
	if !image.state.retired {
		event := struct {
			Retired string   `json:"retired"`
			Scratch []string `json:"scratch"`
		}{record.Run, scratch}
		if err := appendImageEvent(f, event); err != nil {
			return err
		}
	}
	if err := retireTree(root, record.Path, record.Identity, 0, scratch, record.Run); err != nil {
		var moved *retiredMovedError
		if errors.As(err, &moved) {
			return fmt.Errorf("retained image %s retirement sync failed: %w", record.Run, err)
		}
		cleanupErr := slot.CleanupRetained(ctx, record.Path, record.Identity, scratch)
		if cleanupErr == nil {
			cleanupErr = appendImageEvent(f, map[string]string{"removed": record.Run})
		}
		return errors.Join(fmt.Errorf("retained image %s cleanup used inline fallback: %w",
			record.Run, err), cleanupErr)
	}
	return nil
}

func anchorImageDigests(dir string) (map[string]bool, error) {
	result := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		stem := strings.TrimSuffix(entry.Name(), ".json")
		n, err := strconv.ParseUint(stem, 10, 64)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != stem || !entry.Type().IsRegular() {
			return nil, fmt.Errorf("unknown cold anchor: %s", entry.Name())
		}
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var anchor struct {
			Body struct {
				Schema  string `json:"schema"`
				Receipt struct {
					Image         string `json:"image"`
					RetainedImage string `json:"retained_image"`
				} `json:"receipt"`
			} `json:"body"`
		}
		decodeErr := decodeBoundedJSON(file, 128<<20, &anchor, false)
		closeErr := file.Close()
		if decodeErr != nil || closeErr != nil || anchor.Body.Schema != "tetra.verify.full-anchor.v1" ||
			anchor.Body.Receipt.Image == "" {
			return nil, errors.Join(fmt.Errorf("invalid cold anchor %s", entry.Name()),
				decodeErr, closeErr)
		}
		result[anchor.Body.Receipt.Image] = true
		if anchor.Body.Receipt.RetainedImage != "" {
			result[anchor.Body.Receipt.RetainedImage] = true
		}
	}
	return result, nil
}

func showImages(root string, args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, "usage: verify images")
		return 4
	}
	owner := os.Getenv("TETRA_VERIFY_SUBSCRIBER")
	if strings.TrimSpace(owner) == "" {
		fmt.Fprintln(os.Stderr, "set TETRA_VERIFY_SUBSCRIBER to the owner identity")
		return 4
	}
	images, err := ownedImages(root, owner)
	if err != nil {
		fmt.Fprintln(os.Stderr, "image inventory:", err)
		return 2
	}
	if len(images) == 0 {
		fmt.Println("no retained images for this owner")
		return 0
	}
	for _, image := range images {
		fmt.Printf("%s %s %s %s\n", image.Run, image.Status, image.Image, image.Path)
	}
	return 0
}
