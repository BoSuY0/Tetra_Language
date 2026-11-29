//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func watch(root string, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "watch requires explicit selectors")
		return 4
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintln(os.Stderr, "watch accepts selectors only")
			return 4
		}
	}
	opts := options{Selectors: args}
	tests, manifest, liveOnly, warnings, err := checkInputs(root, opts)
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, "preflight:", warning)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "watch:", err)
		return 4
	}
	if _, incomplete := excludeLiveOnly(tests, liveOnly); len(incomplete) != 0 {
		fmt.Fprintln(os.Stderr, "watch cannot run live-only tests in a sealed image")
		return 4
	}
	sealed, err := canUseSlot(root)
	if err != nil || !sealed {
		fmt.Fprintln(os.Stderr, "watch needs Btrfs slots:", err)
		return 2
	}
	executor, err := admission.New(admission.Config{
		ForceLegacy: os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy",
	})
	if err != nil || executor.Limitation() != "" {
		if err == nil {
			err = errors.New(executor.Limitation())
		}
		fmt.Fprintln(os.Stderr, "watch needs scope-aware admission:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// A slow or unread output pipe must not keep a slot or delay cancellation.
	messages := make(chan string, 16)
	emit := func(message string) {
		select {
		case messages <- "watch: " + message:
		default:
		}
	}
	go func() {
		for {
			select {
			case message := <-messages:
				fmt.Println(message)
			case <-ctx.Done():
				return
			}
		}
	}()
	goBinary, err := pinnedGo(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "watch:", err)
		return 2
	}
	id, err := newID()
	if err != nil {
		fmt.Fprintln(os.Stderr, "watch:", err)
		return 2
	}
	work := filepath.Join(root, ".cache/verify/watch", id)
	for _, dir := range []string{work, sharedGoCache(root),
		filepath.Join(root, ".cache/verify/gotmp/0"),
		filepath.Join(root, ".cache/verify/telemetry/0")} {
		if err = os.MkdirAll(dir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "watch:", err)
			return 2
		}
	}
	var named []mutate.Test
	for _, test := range tests {
		named = append(named, mutate.Test{Package: test.Package, Name: test.Name})
	}
	watchServices := verify.Services{Executor: executor}
	preSeal := slotTrust{root: root, goBinary: goBinary, executor: executor,
		class: "cold", runKey: id}
	err = mutate.Watch(ctx, mutate.WatchOptions{
		LiveRoot: root, WorkDir: work, RunKey: id, Tests: named, Services: watchServices,
		CompileBudget: 2 * time.Minute,

		Env: jobEnvironment(root, 0), PreemptContext: func(ctx context.Context) (<-chan struct{}, error) {
			return executor.RealRequestSignal(ctx, "")
		},
		Acquire: func(ctx context.Context) (mutate.WatchLease, error) {
			emit("capturing a sealed image")
			lease, err := acquireWatchImage(ctx, root, opts, tests, manifest, liveOnly, preSeal)
			if err == nil {
				emit("image ready; compiling named packages")
			}
			return lease, err
		},
		Publish: func(_ context.Context, prepared mutate.Prepared) error {
			emit(fmt.Sprintf("compiled %d package(s); binaries are not reused", len(prepared.Binaries)))
			return nil
		},
		Ready:   func() { emit("waiting for saves; press Ctrl-C to stop") },
		OnEvent: emit,
	})
	return watchResult(err)
}

func watchResult(err error) int {
	if errors.Is(err, admission.ErrScopeUncertain) {
		fmt.Fprintln(os.Stderr, "watch retained an uncertain scope:", err)
		return 2
	}
	if errors.Is(err, context.Canceled) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "watch:", err)
		return 2
	}
	return 0
}

func acquireWatchImage(ctx context.Context, root string, opts options, tests []selector.Test,
	manifest slot.Manifest, expectedLiveOnly map[string]liveOnlyEntry,
	preSeal verify.PreSeal) (mutate.WatchLease, error) {
	s, err := reserve(ctx, root, manifest)
	if err != nil {
		return mutate.WatchLease{}, err
	}
	image, err := slot.Capture(ctx, root, s.path, manifest, preSeal, slot.Quick)
	if err != nil {
		if errors.Is(err, admission.ErrScopeUncertain) {
			_ = s.release(false)
			return mutate.WatchLease{}, fmt.Errorf("watch slot retained at %s: %w", s.path, err)
		}
		if image.Created {
			identity, _ := slot.Identity(context.Background(), s.path)
			if cleanup := retireOrCleanupSlot(root, s.path, identity, s.number,
				manifest.Scratch, s.retired); cleanup != nil {
				_ = s.release(false)
				return mutate.WatchLease{}, errors.Join(err, fmt.Errorf("watch slot retained: %w", cleanup))
			}
		}
		return mutate.WatchLease{}, errors.Join(err, s.release(true))
	}
	s.identity, err = slot.Identity(ctx, s.path)
	if err != nil {
		_ = s.release(false)
		return mutate.WatchLease{}, err
	}
	actual, actualManifest, err := selected(s.path, opts)
	if err != nil || !sameTests(tests, actual) || !reflect.DeepEqual(manifest, actualManifest) {
		if err == nil {
			err = errors.New("watch selector plan changed during capture")
		}
		return mutate.WatchLease{}, errors.Join(err, s.release(true))
	}
	liveOnly, err := readLiveOnly(s.path)
	if err != nil || !reflect.DeepEqual(expectedLiveOnly, liveOnly) {
		if err == nil {
			err = errors.New("watch live-only inventory changed during capture")
		}
		return mutate.WatchLease{}, errors.Join(err, s.release(true))
	}
	return mutate.WatchLease{Source: mutate.Source{Root: s.path, Image: image},
		Release: func() error { return s.release(true) }}, nil
}
