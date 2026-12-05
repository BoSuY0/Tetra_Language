package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/compose"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

var services verify.Services
var filesystemIsBtrfs = slot.IsBtrfs

func consultNamedProof(ctx context.Context, narrower verify.Narrower, fresh bool,
	testID string) (string, error) {
	if fresh || narrower == nil {
		return "", nil
	}
	return narrower.Skip(ctx, testID)
}

func prepareProofOnlyResults(ctx context.Context, dir string, receipt *ledger.Receipt) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	receipt.Results = nil
	receipt.Status = "passed"
	return nil
}

func canUseSlot(root string) (bool, error) {
	cache := filepath.Join(root, ".cache")
	for _, path := range []string{root, cache} {
		ok, err := filesystemIsBtrfs(path)
		if err != nil || !ok {
			return false, err
		}
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false, err
	}
	cacheInfo, err := os.Stat(cache)
	if err != nil {
		return false, err
	}
	rootStat, rootOK := rootInfo.Sys().(*syscall.Stat_t)
	cacheStat, cacheOK := cacheInfo.Sys().(*syscall.Stat_t)
	if !rootOK || !cacheOK {
		return false, fmt.Errorf("cannot compare source and slot filesystems")
	}
	return rootStat.Dev == cacheStat.Dev, nil
}

type reservedSlot struct {
	path        string
	marker      string
	lock        *os.File
	number      int
	identity    string
	cleanup     time.Duration
	retired     *retiredCleanups
	ownsRetired bool
}

func reserve(ctx context.Context, root string, m slot.Manifest) (*reservedSlot, error) {
	return reserveRange(ctx, root, m, 1, 4)
}

// Full checks use slot 1 so that paths in the actual job environment can match
// the paths in a cold anchor. The normal slot lock also excludes quick runs.
func reserveFull(ctx context.Context, root string, m slot.Manifest) (*reservedSlot, error) {
	return reserveRange(ctx, root, m, 1, 1)
}

func reserveRange(ctx context.Context, root string, m slot.Manifest,
	first, last int,
) (reserved *reservedSlot, returnErr error) {
	retired, _ := ctx.Value(retiredCleanupKey{}).(*retiredCleanups)
	owned := retired == nil
	if owned {
		retired = &retiredCleanups{}
		defer func() {
			if reserved == nil {
				for _, warning := range retired.wait() {
					fmt.Fprintln(os.Stderr, "warning:", warning)
				}
			}
		}()
	}
	resumeRetiredSlots(root, retired)
	base := filepath.Join(root, ".cache/verify/slots")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	notify, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(notify)
	if _, err = syscall.InotifyAddWatch(notify, base,
		syscall.IN_CLOSE_WRITE|syscall.IN_MOVED_TO|syscall.IN_CREATE|syscall.IN_DELETE); err != nil {
		return nil, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, busy, err := tryReserveRange(root, base, m, first, last, retired)
		if s != nil || err != nil {
			if s != nil {
				s.retired, s.ownsRetired = retired, owned
			}
			return s, err
		}
		if !busy {
			return nil, fmt.Errorf("all slots are unsafe; a run ended without releasing " +
				"its slot, and `verify recover-slot <n>` returns it once no process uses it")
		}
		if err := waitForSlot(ctx, notify); err != nil {
			return nil, err
		}
	}
}

func tryReserve(root, base string, m slot.Manifest) (*reservedSlot, bool, error) {
	return tryReserveRange(root, base, m, 1, 4, nil)
}

func tryReserveRange(root, base string, m slot.Manifest, first, last int,
	retired *retiredCleanups,
) (*reservedSlot, bool, error) {
	busy := false
	for n := first; n <= last; n++ {
		f, err := os.OpenFile(filepath.Join(base, strconv.Itoa(n)+".lock"),
			os.O_CREATE|os.O_RDONLY, 0o600)
		if err != nil {
			return nil, busy, err
		}
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			f.Close()
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, busy, err
			}
			busy = true
			continue
		}
		s := &reservedSlot{path: filepath.Join(root, ".cache/v", strconv.Itoa(n)),
			marker: filepath.Join(base, strconv.Itoa(n)+".marker"), lock: f, number: n}
		if _, err := os.Lstat(s.path); err == nil {
			marker, e := os.ReadFile(s.marker)
			identity, idErr := slot.Identity(context.Background(), s.path)
			if e != nil || idErr != nil || string(marker) !=
				"tetra.verify.slot.v1 idle "+identity+"\n" {
				s.release(false)
				continue
			}
			cleanupStart := time.Now()
			err = retireOrCleanupSlot(root, s.path, identity, n, m.Scratch, retired)
			s.cleanup = time.Since(cleanupStart)
			if err != nil {
				s.release(false)
				return nil, busy, fmt.Errorf("clean slot %d: %w", n, err)
			}
		} else if !os.IsNotExist(err) {
			s.release(false)
			return nil, busy, err
		}
		if err = os.WriteFile(s.marker, []byte(busySlotMarker), 0o600); err != nil {
			s.release(false)
			return nil, busy, err
		}
		return s, busy, nil
	}
	return nil, busy, nil
}

func waitForSlot(ctx context.Context, fd int) error {
	cancelRead, cancelWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	defer cancelRead.Close()
	defer cancelWrite.Close()
	stop := context.AfterFunc(ctx, func() { _, _ = cancelWrite.Write([]byte{1}) })
	defer stop()
	var read syscall.FdSet
	cancelFD := int(cancelRead.Fd())
	if fd < 0 || fd/64 >= len(read.Bits) || cancelFD/64 >= len(read.Bits) {
		return fmt.Errorf("slot notification descriptor is out of range")
	}
	read.Bits[fd/64] |= 1 << (uint(fd) % 64)
	read.Bits[cancelFD/64] |= 1 << (uint(cancelFD) % 64)
	maxFD := fd
	if cancelFD > fd {
		maxFD = cancelFD
	}
	var timeout *syscall.Timeval
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.DeadlineExceeded
		}
		value := syscall.NsecToTimeval(remaining.Nanoseconds())
		timeout = &value
	}
	ready, err := syscall.Select(maxFD+1, &read, nil, nil, timeout)
	if errors.Is(err, syscall.EINTR) {
		return nil
	}
	if err != nil {
		return err
	}
	if ready == 0 {
		return context.DeadlineExceeded
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var buffer [4096]byte
	_, err = syscall.Read(fd, buffer[:])
	if errors.Is(err, syscall.EAGAIN) {
		return nil
	}
	return err
}

func (s *reservedSlot) release(idle bool) error {
	var err error
	if idle {
		err = os.WriteFile(s.marker,
			[]byte("tetra.verify.slot.v1 idle "+s.identity+"\n"), 0o600)
	}
	_ = syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
	if e := s.lock.Close(); err == nil {
		err = e
	}
	if idle && err == nil {
		// Notify waiters only after releasing the slot lock.
		f, e := os.OpenFile(s.marker, os.O_WRONLY|os.O_APPEND, 0)
		if e == nil {
			e = f.Close()
		}
		if e != nil {
			err = e
		}
	}
	if s.ownsRetired {
		for _, warning := range s.retired.wait() {
			fmt.Fprintln(os.Stderr, "warning:", warning)
		}
	}
	return err
}

func owner(root, id string) int {
	// The client's environment, before this process changes its own.
	environment := os.Environ()
	dir, err := runDir(root, id)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	raw, err := os.ReadFile(filepath.Join(dir, "request.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var req spec
	if err = decodeJSON(raw, &req); err != nil || req.ID != id || req.Root != root {
		fmt.Fprintln(os.Stderr, "invalid request file")
		return 2
	}
	if err := req.Options.validatePassRetention(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 4
	}
	advisory := req.Options.QuickRun != nil
	if req.Subscriber == "" {
		req.Subscriber = id
	}
	if req.Options.NoWait {
		defer launchRetiredCleaner(root)
	}
	shared := sharedExecution{store: admission.Sharing{
		Root:    filepath.Join(root, ".cache/verify/sharing"),
		RunsDir: filepath.Join(root, ".cache/verify/runs"),
	}}
	req.shared = &shared
	var followUp followUpPlan
	req.followUp = &followUp
	lock, err := os.OpenFile(filepath.Join(dir, "owner.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fmt.Fprintln(os.Stderr, "run already has an owner")
		return 2
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	ready := os.NewFile(3, "ready")
	if ready == nil {
		return 2
	}
	_, err = ready.Write([]byte{1})
	_ = ready.Close()
	if err != nil {
		return 2
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer log.Close()
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "incomplete",
		CheckClass: "quick", Owner: req.Subscriber,
		Started: time.Now(), Unchecked: "changed code outside the named tests is not mapped"}
	if advisory {
		r.CheckClass, r.Unchecked = quickRunClass, quickRunUnchecked
	}
	r.SoakForm = selectedSoakForm(req.Tests)
	r.Warnings = append(r.Warnings, req.PreflightWarnings...)
	_ = log.Append(ledger.Event{Time: r.Started, Kind: "enqueue"})
	if !req.InvocationStarted.IsZero() {
		_ = log.Append(ledger.TimedEvent{Time: r.Started, Kind: "request_setup",
			Seconds: r.Started.Sub(req.InvocationStarted).Seconds()})
		_ = log.Append(ledger.TimedEvent{Time: r.Started, Kind: "preflight",
			Seconds: req.PreflightSeconds})
	}
	ctx, cancel := context.WithTimeout(context.Background(), req.Options.Budget)
	defer cancel()
	executor, err := admission.New(admission.Config{
		ForceLegacy: os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy",
	})
	if err != nil {
		r.Warnings = append(r.Warnings, "admission: "+err.Error())
	} else {
		services.Executor = executor
		request, requestErr := executor.RegisterRealRequest(id)
		if requestErr != nil {
			r.Warnings = append(r.Warnings, "request notification: "+requestErr.Error())
		} else {
			defer request.Close()
		}
		if limitation := executor.Limitation(); limitation != "" {
			r.Warnings = append(r.Warnings, "admission fallback: "+limitation)
		}
		sealed, sealErr := canUseSlot(root)
		if sealErr == nil && sealed {
			var goBinary string
			goBinary, sealErr = pinnedGo(ctx)
			if sealErr == nil && !advisory {
				hook := slotTrust{root: root, goBinary: goBinary, log: log}
				if !req.Options.Record && !req.Options.Mutate && len(req.Options.OwnPaths) == 0 {
					hook.quickTests = req.Tests
				}
				services.PreSeal = hook
			}
		}
		if sealErr != nil {
			r.Warnings = append(r.Warnings, "prepare derived trust: "+sealErr.Error())
		} else {
			runOwner(ctx, req, dir, log, &r)
		}
	}
	failedTest := false
	for _, result := range r.Results {
		failedTest = failedTest || result.Status == "failed"
	}
	if failedTest && !advisory && r.Image != "" && !shared.joined {
		changed, changeErr := changedSinceGreen(ctx, req, r)
		if changeErr != nil {
			r.Warnings = append(r.Warnings, "changed files since last green are unknown: "+
				changeErr.Error())
		}
		if err := prepareFailureNotices(req, r, shared.owner, changed, log); err != nil {
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, "prepare failure notice: "+err.Error())
		}
	}
	recordLater := len(followUp.tests) != 0 && r.Status == "passed" && !shared.joined &&
		!followUpDisabled(environment) && !followUpBusy(root)
	if recordLater {
		r.Warnings = append(r.Warnings, followUpNote+followUpNames(followUp.tests))
	}
	r.Ended = time.Now()
	if err = log.Append(ledger.Event{Time: r.Ended, Kind: "end", Status: r.Status}); err != nil {
		r.Status = "incomplete"
		r.PassImageOmitted = false
		r.Warnings = append(r.Warnings, "ledger: "+err.Error())
	}
	publicationStarted := time.Now()
	if err = publishQuickReceipt(root, dir, &r, shared.joined); err != nil {
		fmt.Fprintln(os.Stderr, "write receipt:", err)
		return 2
	}
	if shared.owner {
		status := r.Status
		if verified, verifyErr := ledger.ReadReceipt(dir); verifyErr != nil ||
			verified.Run != id || verified.Status != status || verified.Image != r.Image {
			status = "incomplete"
		}
		if err := shared.store.Complete(id, status); err != nil {
			fmt.Fprintln(os.Stderr, "complete shared run:", err)
			return 2
		}
	}
	if err := recoverNotices(root, id); err != nil {
		fmt.Fprintln(os.Stderr, "notice recovery:", err)
	}
	// A sealed terminal run gets its history summary here, after full validation.
	_, _ = ledger.ReadSummary(dir)
	phaseLog, phaseErr := ledger.Open(filepath.Join(dir, "phase-events.jsonl"))
	if phaseErr == nil {
		_ = phaseLog.Append(ledger.TimedEvent{Time: time.Now(), Kind: "receipt_publication",
			Seconds: time.Since(publicationStarted).Seconds()})
		_ = phaseLog.Close()
	}
	if recordLater && r.Status == "passed" {
		// The detached helper must not hold the client's ready and event pipes open.
		syscall.CloseOnExec(3)
		syscall.CloseOnExec(4)
		if err := spawnRecordFollowUp(root, id, followUp, environment); err != nil {
			fmt.Fprintln(os.Stderr, "follow-up recording:", err)
		}
	}
	return ownerExitCode(r.Status)
}

func publishQuickReceipt(root, dir string, r *ledger.Receipt, joined bool) error {
	if err := ledger.WriteReceipt(dir, *r); err != nil {
		return err
	}
	if r.RetainedImage != "" && !joined {
		if err := addImageToInventory(root, *r); err != nil {
			r.Warnings = append(r.Warnings, "image inventory: "+err.Error())
			return ledger.WriteReceipt(dir, *r)
		}
	}
	return nil
}

func ownerExitCode(status string) int {
	if status == "passed" {
		return 0
	}
	if status == "failed" {
		return 1
	}
	if status == "refused" {
		return 4
	}
	return 2
}

func runOwner(ctx context.Context, req spec, dir string, log *ledger.Writer, r *ledger.Receipt) {
	if !req.Options.Record && !req.Options.Mutate && req.Options.QuickRun == nil &&
		len(req.Options.OwnPaths) == 0 {
		ctx = slot.WithBinaryHashCache(ctx)
		ctx = slot.WithQuickSourceBase(ctx)
	}
	binding := req.Options.QuickRun
	retired := &retiredCleanups{}
	ctx = context.WithValue(ctx, retiredCleanupKey{}, retired)
	defer collectRetiredWarnings(r, retired)
	ctx = slot.WithMetadataHeadroomCheck(ctx, func(ctx context.Context, path string) error {
		return requireImageHeadroom(ctx, req.Root, path)
	})
	selectStart := time.Now()
	tests := req.Tests
	manifest, err := slot.ReadManifest(req.Root)
	if err == nil && len(tests) == 0 {
		// Requests saved by an older verifier do not have a preflight plan.
		tests, manifest, err = selected(req.Root, req.Options)
	} else if err == nil {
		manifest = namedSlotManifest(manifest, req.Options, tests)
	}
	if err == nil && req.Manifest != nil && !reflect.DeepEqual(*req.Manifest, manifest) {
		err = fmt.Errorf("slot manifest changed since preflight")
	}
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "selection", Detail: "preflight plan",
		Seconds: time.Since(selectStart).Seconds()})
	if err != nil {
		r.Warnings = append(r.Warnings, err.Error())
		return
	}
	r.SoakForm = selectedSoakForm(tests)
	for _, t := range tests {
		r.Results = append(r.Results, ledger.Result{ID: t.ID(), Status: "not started"})
	}
	onBtrfs, err := canUseSlot(req.Root)
	if err != nil {
		r.Warnings = append(r.Warnings, err.Error())
		return
	}
	if req.Options.NoRetainPass && !onBtrfs {
		r.Status = "refused"
		r.Warnings = append(r.Warnings, noRetainPassNeedsSlot)
		return
	}
	if binding != nil && !onBtrfs {
		r.Status = "refused"
		r.Warnings = append(r.Warnings, "advisory quick requires a sealed Btrfs slot")
		return
	}
	if req.NeedsDerivedTrust && (!onBtrfs || services.PreSeal == nil) {
		r.Warnings = append(r.Warnings, "stale trust requires a sealed derived-trust run")
		return
	}
	var s *reservedSlot
	idle := false
	slotReleased := false
	retainTree := false
	reserveStart := time.Now()
	if onBtrfs {
		s, err = reserve(ctx, req.Root, manifest)
		if err == nil {
			defer func() {
				if slotReleased {
					return
				}
				if err := s.release(idle); err != nil {
					r.Status = "incomplete"
					r.PassImageOmitted = false
					r.Warnings = append(r.Warnings, "release slot: "+err.Error())
				}
			}()
		}
	} else {
		if services.PreSeal != nil {
			r.Warnings = append(r.Warnings, "pre-seal hook cannot run on an unsealed live tree")
			return
		}
		var lock *treeLock
		lock, err = acquireTreeLock(ctx, req.Root, req.ID)
		if err == nil {
			s = &reservedSlot{path: req.Root}
			defer func() {
				if retainTree {
					return
				}
				if err := lock.release(); err != nil {
					r.Status = "incomplete"
					r.Warnings = append(r.Warnings, "release tree lock: "+err.Error())
				}
			}()
		}
	}
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "reserve", Detail: "slot or tree lock",
		Seconds: time.Since(reserveStart).Seconds()})
	if err != nil {
		r.Warnings = append(r.Warnings, err.Error())
		return
	}
	if onBtrfs {
		_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "slot_cleanup",
			Seconds: s.cleanup.Seconds()})
	}
	captureStart := time.Now()
	_ = log.Append(ledger.Event{Time: captureStart, Kind: "capture_start", Detail: s.path})
	var image slot.Image
	if onBtrfs {
		capture, hook, level := manifest, services.PreSeal, slot.Quick
		if binding != nil {
			capture.IgnoredInputs, capture.FullIgnoredInputs, capture.Seeds = nil, nil, nil
			hook, level = nil, slot.Full
		}
		image, err = slot.Capture(ctx, req.Root, s.path, capture, hook, level)
	} else {
		image, err = slot.CaptureLive(ctx, req.Root, manifest)
	}
	for _, p := range image.Phases {
		r.CapturePhases = append(r.CapturePhases, ledger.CapturePhase{
			Name: p.Name, Seconds: p.Duration.Seconds(), Count: p.Count, Error: p.Error,
		})
		status := "done"
		if p.Error != "" {
			status = "failed"
		} else if !onBtrfs && p.Name != "identity" {
			status = "not_applicable"
		}
		_ = log.Append(ledger.TimedEvent{Time: p.Started, Kind: "capture_phase", Test: p.Name,
			Status: status, Seconds: p.Duration.Seconds(), Detail: p.Error})
	}
	if err != nil {
		r.Warnings = append(r.Warnings, "capture: "+err.Error())
		for _, phase := range image.Phases {
			if phase.Name == "pre_seal" && phase.Error != "" && services.PreSeal != nil {
				r.Warnings = append(r.Warnings, "partial slot retained: derived-trust scope "+
					"completion was not independently verified")
				return
			}
		}
		// No jobs started, so this partially created slot is safe to clean.
		if !onBtrfs {
			return
		} else if !image.Created {
			idle = true
			return
		} else if _, e := os.Lstat(s.path); e == nil {
			identity, _ := slot.Identity(context.Background(), s.path)
			if e = retireOrCleanupSlot(req.Root, s.path, identity, s.number,
				manifest.Scratch, retired); e != nil {
				r.Warnings = append(r.Warnings, "partial slot kept: "+e.Error())
			} else {
				idle = true
			}
		} else {
			idle = true
		}
		return
	}
	if onBtrfs {
		s.identity, err = slot.Identity(ctx, s.path)
		if err != nil {
			r.Warnings = append(r.Warnings, "identify captured slot: "+err.Error())
			return
		}
	}
	r.Image, r.CaptureLevel, r.Sealed = image.Digest, image.Level, image.Sealed
	if image.Sealed && image.Level == slot.Quick {
		candidates := append([]string{}, image.QuickCandidates...)
		r.QuickCandidates = &candidates
	}
	if onBtrfs {
		r.ImageKind = "Btrfs slot with writable exceptions"
	} else {
		r.ImageKind = "unsealed live-tree run"
		r.Warnings = append(r.Warnings, "writers may ignore the tree lock; "+
			"live-tree runs cannot be used for full checks, proof anchors or commit acceptance")
	}
	r.GitTree = image.GitTree
	jobEnv, _ := namedJobEnvironment(req, s)
	r.EnvironmentDigest = environmentDigest(jobEnv)
	r.Exceptions = image.Exceptions
	if binding == nil {
		r.Warnings = append(r.Warnings,
			"capture can combine concurrent live edits; not a full-check receipt")
		r.Warnings = append(r.Warnings, "quick identity uses Git's dirty-file detection; "+
			"metadata collisions or transient edits may be missed")
	} else {
		r.Warnings = append(r.Warnings, "full capture binds inputs only; this is not a full check")
	}
	if services.Executor == nil {
		r.Warnings = append(r.Warnings,
			"direct execution does not record cgroup memory peaks or enforce descendant lifetimes")
	}
	if len(image.Exceptions) != 0 {
		r.Warnings = append(r.Warnings, "writable inputs are checked before and after tests; "+
			"a temporary change restored between checks is not detected")
	}
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "capture_end", Detail: image.Digest,
		Seconds: time.Since(captureStart).Seconds()})
	var checkedInput quickNamedCheckedInput
	if binding != nil {
		if checkedInput, err = binding.checkImage(ctx, s.path, image); err != nil {
			r.Status = "refused"
			r.Warnings = append(r.Warnings, err.Error())
			idle = true
			return
		}
	}
	selectStart = time.Now()
	sealed, sealedManifest, err := selected(s.path, req.Options)
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "selection", Detail: "captured",
		Seconds: time.Since(selectStart).Seconds()})
	if err != nil || !sameTests(tests, sealed) || !reflect.DeepEqual(manifest, sealedManifest) ||
		(binding != nil && !sameTests(binding.Tests, sealed)) {
		if err == nil {
			err = fmt.Errorf("selected tests or slot manifest changed during capture")
		}
		r.Warnings = append(r.Warnings, err.Error())
		if binding != nil {
			r.Status = "refused"
		}
		idle = true
		return
	}
	if len(req.Options.OwnPaths) != 0 {
		if !onBtrfs {
			r.Warnings = append(r.Warnings, "owned composition requires a sealed Btrfs image")
			return
		}
		green, composeErr := lastOwnedGreen(req.Root, req.Subscriber, r.Started, manifest)
		if composeErr != nil {
			r.Warnings = append(r.Warnings, "compose: "+composeErr.Error())
			idle = true
			return
		}
		ownPath, ownDir, composeErr := stageOwnedImage(ctx, req, s, *r, manifest)
		if composeErr != nil {
			r.Warnings = append(r.Warnings, "compose input: "+composeErr.Error())
			idle = true
			return
		}
		slotReleased = true
		if composeErr = s.release(true); composeErr != nil {
			r.Warnings = append(r.Warnings, "release compose input slot: "+composeErr.Error())
			return
		}
		s, composeErr = reserve(ctx, req.Root, manifest)
		if composeErr != nil {
			r.Warnings = append(r.Warnings, "reserve composed slot: "+composeErr.Error())
			return
		}
		slotReleased, idle = false, false
		composeStart := time.Now()
		image, composeErr = buildOwnedImage(ctx, req, green, ownPath, ownDir, s.path, manifest)
		if composeErr != nil {
			r.Warnings = append(r.Warnings, "compose incomplete; slot retained: "+composeErr.Error())
			if _, statErr := os.Lstat(s.path); errors.Is(statErr, os.ErrNotExist) {
				idle = true
			}
			return
		}
		s.identity, composeErr = slot.Identity(ctx, s.path)
		if composeErr != nil {
			r.Warnings = append(r.Warnings, "identify composed slot: "+composeErr.Error())
			return
		}
		r.Image, r.CaptureLevel = image.Digest, image.Level
		r.Sealed, r.GitTree = image.Sealed, image.GitTree
		r.QuickCandidates = nil
		if image.QuickCandidates != nil {
			candidates := append([]string{}, image.QuickCandidates...)
			r.QuickCandidates = &candidates
		}
		r.Exceptions = image.Exceptions
		r.EnvironmentDigest = environmentDigest(jobEnvironment(req.Root, s.number))
		r.ImageKind = "composed Btrfs image with writable exceptions"
		r.Warnings = append(r.Warnings, "composed from green run "+green.Run+
			" and the explicitly owned paths")
		_ = log.Append(ledger.Event{Time: time.Now(), Kind: "compose_end", Detail: image.Digest,
			Seconds: time.Since(composeStart).Seconds()})
		sealed, sealedManifest, composeErr = selected(s.path, req.Options)
		if composeErr != nil || !sameTests(tests, sealed) ||
			!reflect.DeepEqual(manifest, sealedManifest) {
			r.Warnings = append(r.Warnings, "composed image changes the named test plan")
			idle = true
			return
		}
	}
	if req.Options.Record && !onBtrfs {
		r.Warnings = append(r.Warnings, "recording requires a sealed Btrfs image")
		return
	}
	executable := sealed
	var liveIncomplete []ledger.Result
	if onBtrfs {
		liveOnly, inventoryErr := readLiveOnly(s.path)
		if inventoryErr != nil {
			r.Warnings = append(r.Warnings, "read live-only inventory: "+inventoryErr.Error())
			idle = true
			return
		}
		if req.LiveOnly != nil && !reflect.DeepEqual(req.LiveOnly, liveOnly) {
			r.Warnings = append(r.Warnings, "live-only inventory changed during capture")
			idle = true
			return
		}
		executable, liveIncomplete = excludeLiveOnly(sealed, liveOnly)
	}
	if binding != nil && len(liveIncomplete) != 0 {
		r.Status = "refused"
		r.Warnings = append(r.Warnings, "an inferred test requires live-only inputs")
		idle = true
		return
	}
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "execution_path", Detail: s.path})
	setupStarted := time.Now()
	timings, err := requestTimings(req.Root, executable, sealedManifest, req.Options)
	if err != nil {
		r.Status = "refused"
		r.Warnings = append(r.Warnings, err.Error())
		idle = true
		return
	}
	var shadow *shadowRun
	var settings proof.RuleSettings
	if onBtrfs {
		var warning string
		settings, warning = proof.ReadRuleSettings(s.path)
		if warning != "" {
			r.Warnings = append(r.Warnings, warning)
		}
	}
	if req.Options.Fresh {
		r.Warnings = append(r.Warnings, "fresh run requested; no proof was consulted")
	}
	if onBtrfs && len(executable) != 0 && !req.Options.Fresh && services.Narrower == nil {
		disabled, disabledErr := (verifyfull.AuditStore{
			Dir: filepath.Join(req.Root, ".cache/verify/full-audit"),
		}).Disabled()
		if disabledErr != nil {
			r.Warnings = append(r.Warnings, "proof audit state unavailable; running fresh: "+
				disabledErr.Error())
		} else {
			shadow, err = newShadowRun(req.Root, req.ID, executable, image, log, settings.Run, disabled)
			if err != nil {
				r.Warnings = append(r.Warnings, "shadow rules: "+err.Error())
				idle = true
				return
			}
			r.RunPhases = append(r.RunPhases, ledger.CapturePhase{Name: "recorded_pass_history",
				Seconds: shadow.historyDuration.Seconds(), Count: 1})
			shadow.replay = &shadowReplay{root: req.Root, run: req.ID, imagePath: s.path,
				class: "interactive", image: image, env: jobEnvironment(req.Root, s.number),
				executor: services.EffectiveExecutor(), log: log}
			defer func() {
				count := 0
				if shadow.replay.historyWalked {
					count = 1
				}
				r.RunPhases = append(r.RunPhases, ledger.CapturePhase{Name: "replay_history",
					Seconds: shadow.replay.historyDuration.Seconds(), Count: count})
				r.RunPhases = append(r.RunPhases, ledger.CapturePhase{Name: "replay_consults",
					Seconds: shadow.replay.consultDuration.Seconds(), Count: shadow.replay.consultCount})
			}()
			prepared, prepareErr := shadow.prepare(ctx, req, image, s)
			if prepareErr != nil {
				r.Warnings = append(r.Warnings, "shadow evidence: "+prepareErr.Error())
				idle = true
				return
			}
			if len(prepared.binaries) != 0 {
				previousExecutor := services.Executor
				services.Executor = prepared
				defer func() { services.Executor = previousExecutor }()
			}
			services.Narrower = shadow
			defer func() { services.Narrower = nil }()
			if len(proof.ActiveRuleNames(settings.Run, disabled)) == 0 {
				r.Warnings = append(r.Warnings, "proof rules run in shadow; no rule can skip a test")
			}
		}
	}
	var runnable []selector.Test
	var skipped []ledger.Result
	if !onBtrfs && services.Narrower != nil {
		r.Warnings = append(r.Warnings, "proof narrowing is disabled for an unsealed live tree")
	}
	for _, test := range executable {
		proof := ""
		if onBtrfs && services.Narrower != nil {
			proof, err = consultNamedProof(ctx, services.Narrower, req.Options.Fresh, test.ID())
			if err != nil {
				r.Warnings = append(r.Warnings, "narrowing: "+err.Error())
				idle = true
				return
			}
			recordShadowReason(r, shadow, test.ID())
		}
		if proof == "" {
			runnable = append(runnable, test)
			continue
		}
		skipped = append(skipped, ledger.Result{ID: test.ID(), Status: "skipped", Proof: proof})
	}
	if len(skipped) != 0 {
		used := map[proof.Rule]bool{}
		for _, result := range skipped {
			used[proof.Rule(result.Proof)] = true
		}
		r.EnforcedRules = proof.ActiveRuleNames(used, nil)
		var rules []proof.Rule
		for _, name := range r.EnforcedRules {
			rules = append(rules, proof.Rule(name))
		}
		store := verifyfull.AuditStore{Dir: filepath.Join(req.Root, ".cache/verify/full-audit")}
		if err := store.RegisterUse(req.ID, rules); err != nil {
			r.Warnings = append(r.Warnings, "proof registration failed; running fresh: "+err.Error())
			runnable, skipped, r.EnforcedRules = executable, nil, nil
		} else {
			for _, rule := range r.EnforcedRules {
				count := 0
				for _, result := range skipped {
					if result.Proof == rule {
						count++
					}
				}
				r.Warnings = append(r.Warnings, fmt.Sprintf("%d tests proven by %s", count, rule))
			}
		}
	}
	jobs, err := req.Options.planJobs(runnable, sealedManifest)
	if err != nil {
		r.Status = "refused"
		r.Warnings = append(r.Warnings, err.Error())
		idle = true
		return
	}
	if len(req.Options.OwnPaths) == 0 {
		checkedInput.attach(req.ID, jobs)
	}
	timings.schedule(jobs)
	if err = slot.CheckExceptions(s.path, image.Exceptions); err != nil {
		r.Warnings = append(r.Warnings, "before tests: "+err.Error())
		_ = log.Append(ledger.Event{Time: time.Now(), Kind: "exception_before", Status: "changed"})
		idle = true
		return
	}
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "exception_before", Status: "unchanged"})
	_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "execution_setup",
		Seconds: time.Since(setupStarted).Seconds()})
	if req.Options.Record {
		r.Warnings = append(r.Warnings, "recording reruns named passing tests; "+
			"their first fresh results remain authoritative")
	}
	if req.shared != nil && onBtrfs && len(skipped) == 0 && len(liveIncomplete) == 0 &&
		!req.Options.Record &&
		!req.Options.Mutate && !req.Options.Fresh && hasShareCandidate(req.ID, r) {
		keys, metadataOnly, keyErr := shareKeys(ctx, req, image, sealedManifest, sealed, s.number, log)
		if len(metadataOnly) != 0 {
			r.Warnings = append(r.Warnings, "sharing identifies unreadable tools by metadata: "+
				strings.Join(metadataOnly, ", "))
		}
		if keyErr != nil {
			r.Warnings = append(r.Warnings, "sharing unavailable; running fresh: "+keyErr.Error())
		} else {
			view, shareErr := req.shared.store.RegisterMatching(admission.ShareRequest{
				ID: req.ID, Key: keys[s.number-1], Image: image.Digest, Class: "interactive",
				Subscriber: req.Subscriber,
			}, keys)
			if shareErr != nil {
				r.Warnings = append(r.Warnings, "sharing unavailable; running fresh: "+shareErr.Error())
			} else if view.StartOwner {
				if shareErr = req.shared.store.OwnerStarted(req.ID); shareErr != nil {
					r.Warnings = append(r.Warnings, "start shared owner: "+shareErr.Error())
					idle = true
					return
				}
				req.shared.owner = true
				_ = log.Append(ledger.Event{Time: time.Now(), Kind: "share_owner", Detail: view.Run})
			} else {
				req.shared.joined = true
				_ = log.Append(ledger.Event{Time: time.Now(), Kind: "join", Detail: view.Run})
				slotReleased = true
				if err := s.release(true); err != nil {
					r.Warnings = append(r.Warnings, "release joined slot: "+err.Error())
					return
				}
				for view.Status == "starting" || view.Status == "running" || view.Status == "pending" {
					view, shareErr = req.shared.store.WaitChange(ctx, req.ID, view)
					if shareErr != nil {
						r.Warnings = append(r.Warnings, "wait for shared run: "+shareErr.Error())
						return
					}
				}
				environments := map[string]bool{}
				for n := 1; n <= 4; n++ {
					environments[environmentDigest(jobEnvironment(req.Root, n))] = true
				}
				joined, shareErr := readJoinedReceipt(req.Root, view, sealed, environments, dir)
				if shareErr != nil {
					r.Warnings = append(r.Warnings, "shared run: "+shareErr.Error())
					return
				}
				started, warnings := r.Started, r.Warnings
				*r = joined
				r.Run, r.SharedRun, r.Started = req.ID, view.Run, started
				r.Warnings = append(r.Warnings, warnings...)
				r.Warnings = append(r.Warnings, "joined running work "+view.Run)
				if shadow != nil {
					if err := shadow.compare(r.Results, shadowComplete(r), log); err != nil {
						r.Status = "incomplete"
						r.Warnings = append(r.Warnings, "shadow comparison: "+err.Error())
					} else {
						r.Warnings = append(r.Warnings, shadowSummaryLines(shadow.summary)...)
					}
				}
				return
			}
		}
	}
	var executionErr error
	if len(jobs) == 0 && len(skipped) != 0 {
		executionErr = prepareProofOnlyResults(ctx, dir, r)
		if executionErr != nil {
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, "proof-only result stream unavailable")
		}
	} else {
		r.Status, r.Results, executionErr = execute(ctx, req, dir, s, jobs, log)
	}
	r.Results = append(r.Results, skipped...)
	r.Status, r.Results = includeLiveOnlyResults(r.Status, r.Results, liveIncomplete)
	if binding != nil {
		r.Status = quickRunOutcome(r.Status, r.Results, binding.Tests)
	}
	if req.Options.Record && executionErr == nil && shadowComplete(r) {
		recordStart := time.Now()
		_ = log.Append(ledger.Event{Time: recordStart, Kind: "record_start"})
		warnings, recordErr := recordSelected(ctx, req, s, image, jobs, r.Results, log)
		_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "record_end",
			Seconds: time.Since(recordStart).Seconds()})
		r.Warnings = append(r.Warnings, warnings...)
		if recordErr != nil {
			executionErr = recordErr
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, "recording incomplete: "+recordErr.Error())
		}
	}
	if errors.Is(executionErr, admission.ErrScopeUncertain) {
		if shadow != nil {
			if err := shadow.compare(r.Results, false, log); err != nil {
				r.Warnings = append(r.Warnings, "shadow comparison: "+err.Error())
			} else {
				r.Warnings = append(r.Warnings, shadowSummaryLines(shadow.summary)...)
			}
		}
		retainTree = !onBtrfs
		r.Status = "incomplete"
		r.Warnings = append(r.Warnings, "execution scope is uncertain; "+
			"the slot or tree lock is retained: "+executionErr.Error())
		return
	}
	finishExceptions(s.path, image.Exceptions, log, r)
	if shadow != nil {
		if err := shadow.compare(r.Results, executionErr == nil && shadowComplete(r), log); err != nil {
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, "shadow comparison: "+err.Error())
		} else {
			r.Warnings = append(r.Warnings, shadowSummaryLines(shadow.summary)...)
		}
	}
	if req.Options.Mutate && onBtrfs && executionErr == nil && shadowComplete(r) &&
		r.Status == "passed" {
		summary, uncertain, mutateErr := runMutation(ctx, req, dir, s, image, sealed, r.Results, log)
		reportMutationOutcome(r, summary, mutateErr)
		if uncertain {
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, "mutation scope is uncertain; the slot is retained")
			return
		}
	} else if req.Options.Mutate {
		r.Warnings = append(r.Warnings,
			"mutation was not run: named tests did not pass in a sealed image")
	}
	if onBtrfs {
		digest, err := recordScratchFiles(s.path, dir, manifest.Scratch)
		if err != nil {
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, "scratch inventory: "+err.Error())
		} else {
			r.ScratchInventory = "scratch-files.jsonl"
			r.ScratchInventoryDigest = digest
		}
	}
	if binding == nil && onBtrfs && (r.Status == "passed" || r.Status == "failed") {
		finalizeQuickImage(ctx, req, s.path, sealedManifest, log, r)
	}
	if shadow != nil && image.Sealed && req.followUp != nil {
		*req.followUp = planFollowUp(req.Options, r.Status, r.Results, jobs,
			shadow.engine.Decisions(), image.Digest, readFollowUpState(req.Root), time.Now())
	}
	idle = true
}

// finalizeQuickImage runs before the owner releases the execution slot.
func finalizeQuickImage(ctx context.Context, req spec, source string, manifest slot.Manifest,
	log *ledger.Writer, r *ledger.Receipt,
) {
	started := time.Now()
	phase, action := "retention", "image retention"
	if r.Status == "passed" && omitQuickPassImage(req) {
		phase, action = "pass_image_verification", "passing image verification"
		if err := compose.VerifyGreenSourcePinned(ctx, source, *r, manifest); err != nil {
			r.Status = "incomplete"
			r.Warnings = append(r.Warnings, action+" incomplete: "+err.Error())
		} else {
			r.PassImageOmitted = true
		}
	} else {
		dest := filepath.Join(req.Root, ".cache/verify/images", req.ID)
		var retainErr error
		if r.Status == "passed" {
			retainErr = compose.RetainGreenPinned(ctx, source, dest, *r, manifest)
		} else {
			retainErr = compose.RetainPinned(ctx, source, dest, *r, manifest)
		}
		if retainErr != nil {
			r.Warnings = append(r.Warnings, action+" incomplete: "+retainErr.Error())
		} else {
			r.RetainedImage = dest
		}
	}
	if ctx.Err() != nil {
		r.Status = "incomplete"
		r.RetainedImage = ""
		r.PassImageOmitted = false
		r.Warnings = append(r.Warnings, "deadline expired during "+action)
	}
	_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: phase,
		Seconds: time.Since(started).Seconds()})
}

func hasShareCandidate(id string, r *ledger.Receipt) bool {
	ex, ok := services.Executor.(*admission.Executor)
	if !ok {
		return true
	}
	active, err := ex.HasOtherRealRequest(id)
	if err != nil {
		r.Warnings = append(r.Warnings, "cannot check for concurrent runs: "+err.Error())
		return false
	}
	return active
}

func omitQuickPassImage(req spec) bool {
	o := req.Options
	return o.NoRetainPass || !o.RetainPass && !o.Record && !o.Mutate && o.QuickRun == nil &&
		len(o.OwnPaths) == 0 && (req.shared == nil || !req.shared.owner)
}

func reportMutationOutcome(r *ledger.Receipt, summary string, err error) {
	if summary != "" {
		r.Warnings = append(r.Warnings, "mutation: "+summary)
	}
	if err != nil {
		r.Warnings = append(r.Warnings, "mutation incomplete: "+err.Error())
		var low *slot.MetadataHeadroomError
		if errors.As(err, &low) {
			r.Status = "incomplete"
		}
	}
}

func recordShadowReason(r *ledger.Receipt, shadow *shadowRun, test string) {
	if shadow != nil && shadow.reasons[test] != "" {
		r.Warnings = append(r.Warnings, "shadow "+test+": "+shadow.reasons[test])
	}
}

func finishExceptions(path string, expected map[string]slot.ExceptionState,
	log *ledger.Writer, r *ledger.Receipt) {
	if err := slot.CheckExceptions(path, expected); err != nil {
		r.Status = "incomplete"
		r.Warnings = append(r.Warnings, "after tests: "+err.Error())
		_ = log.Append(ledger.Event{Time: time.Now(), Kind: "exception_after", Status: "changed"})
	} else {
		_ = log.Append(ledger.Event{Time: time.Now(), Kind: "exception_after", Status: "unchanged"})
	}
}

func sameTests(a, b []selector.Test) bool {
	if len(a) != len(b) {
		return false
	}
	aa, bb := make([]string, 0, len(a)), make([]string, 0, len(b))
	for _, t := range a {
		aa = append(aa, t.ID()+":"+t.File)
	}
	for _, t := range b {
		bb = append(bb, t.ID()+":"+t.File)
	}
	sort.Strings(aa)
	sort.Strings(bb)
	return strings.Join(aa, "\x00") == strings.Join(bb, "\x00")
}
