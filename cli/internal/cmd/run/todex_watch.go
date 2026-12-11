package runproc

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"time"

	todex "tetra_language/cli/internal/cmd/materialize"
	native "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/ir/tsir"
)

// LoadTodex returns the source or bundle paths that can affect the next build.
type LoadTodex func(context.Context) (*tsir.Bundle, []string, error)

func WatchTodex(path string, opt TodexOptions, load LoadTodex, stdout, stderr io.Writer) int {
	if opt.Adaptive {
		fmt.Fprintln(stderr, "Todex: --watch and --adaptive-opt cannot be combined")
		return 2
	}
	if load == nil {
		load = func(context.Context) (*tsir.Bundle, []string, error) {
			b, _, err := todex.Open(path)
			return b, []string{path}, err
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	root, err := todex.CacheRoot()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	dir, err := os.MkdirTemp(root, "todex-watch-")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	w := watcher{output: filepath.Join(dir, "program"), options: opt, stdout: stdout, stderr: stderr}
	defer w.stop()
	paths := []string{path}
	state := fileState(paths)
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		b, next, err := load(ctx)
		if err == nil {
			err = w.update(ctx, b)
		}
		if err != nil && ctx.Err() == nil {
			fmt.Fprintln(stderr, err)
		}
		if len(next) > 0 {
			if err == nil {
				paths = next
			} else {
				paths = append(paths, next...)
			}
		}
		// Keep pre-build stats for existing paths. A save during a build
		// must trigger another pass, even if the prior build succeeds.
		after := fileState(paths)
		for path := range after {
			if before, ok := state[path]; ok {
				after[path] = before
			}
		}
		for {
			select {
			case <-ctx.Done():
				return 0
			case <-ticker.C:
			}
			now := fileState(paths)
			if filesChanged(after, now) {
				state = now
				break
			}
		}
	}
}

type watcher struct {
	output, variant string
	options         TodexOptions
	stdout, stderr  io.Writer
	digest          [32]byte
	session         *native.Incremental
	exec            *exec.Cmd
	done            chan error
}

func (w *watcher) update(ctx context.Context, b *tsir.Bundle) error {
	if b.Digest() == w.digest {
		return nil
	}
	sandbox, err := authorize(b, w.options, w.stderr)
	if err != nil {
		return err
	}
	if w.session == nil || sandbox != (w.variant == "sandbox") {
		builder, err := hostBuilder(w.options, sandbox, w.stderr)
		if err != nil {
			return err
		}
		w.session, err = builder.Incremental()
		if err != nil {
			return err
		}
		w.variant = ""
		if sandbox {
			w.variant = "sandbox"
		}
	}
	change, err := w.session.Update(ctx, b, w.output)
	if err != nil {
		return err
	}
	fmt.Fprintf(w.stderr, "Todex watch: compiled %d, reused %d\n", change.Compiled, change.Reused)
	w.stop()
	cmd := exec.CommandContext(ctx, w.output, w.options.Args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = w.options.WorkDir, w.stdout, w.stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	w.digest = b.Digest()
	done := make(chan error, 1)
	w.exec, w.done = cmd, done
	go func() { done <- cmd.Wait() }()
	return nil
}

func (w *watcher) stop() {
	if w.exec != nil {
		_ = w.exec.Process.Kill()
		<-w.done
		w.exec, w.done = nil, nil
	}
}

func fileState(paths []string) map[string]os.FileInfo {
	files := make(map[string]os.FileInfo, len(paths))
	for _, path := range paths {
		info, _ := os.Stat(path)
		files[path] = info
	}
	return files
}

func filesChanged(a, b map[string]os.FileInfo) bool {
	if len(a) != len(b) {
		return true
	}
	for path, current := range b {
		before, ok := a[path]
		if !ok || (before == nil) != (current == nil) {
			return true
		}
		if before != nil && (!os.SameFile(before, current) ||
			before.Size() != current.Size() || !before.ModTime().Equal(current.ModTime())) {
			return true
		}
	}
	return false
}
