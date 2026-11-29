package slot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCaptureSiblingsInitializeParentOnce(t *testing.T) {
	paths := make([]string, captureWorkers)
	for i := range paths {
		paths[i] = fmt.Sprintf("pkg/file-%d", i)
	}
	var initializations atomic.Int32
	started := make(chan struct{}, len(paths))
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- copyCapturePaths(context.Background(), paths, func(
			_ string, parent *captureParent,
		) error {
			started <- struct{}{}
			<-ready
			return parent.initialize(func() error { initializations.Add(1); return nil })
		})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for range paths {
		select {
		case <-started:
		case <-ctx.Done():
			close(ready)
			t.Fatal("sibling copies did not start in parallel")
		}
	}
	close(ready)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
		if got := initializations.Load(); got != 1 {
			t.Fatalf("initialized the sibling parent %d times", got)
		}
	case <-ctx.Done():
		t.Fatal("sibling copies did not finish")
	}
}

func TestCaptureMissingSourceDoesNotCreateParent(t *testing.T) {
	root, dest := t.TempDir(), t.TempDir()
	if err := copyFiles(context.Background(), root, dest, []string{"missing/leaf"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing source changed the destination: %v", err)
	}
}

func TestCaptureConflictingParentsStayEager(t *testing.T) {
	checks := map[string]bool{
		"linked":                true,
		"linked/child":          false,
		"linked/sub/child":      false,
		"regular/another-child": true,
		"linked-sibling/child":  true,
	}
	paths := make([]string, 0, len(checks))
	for path := range checks {
		paths = append(paths, path)
	}
	err := copyCapturePaths(context.Background(), paths, func(
		path string, parent *captureParent,
	) error {
		if (parent != nil) != checks[path] {
			return fmt.Errorf("parent cache active = %t, want %t", parent != nil, checks[path])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCaptureNoncanonicalPathsStayEager(t *testing.T) {
	for _, path := range []string{
		"/", "/parent/leaf", "parent/../leaf", "../leaf", "parent//leaf", ".",
	} {
		t.Run(path, func(t *testing.T) {
			done := make(chan error, 1)
			go func() {
				done <- copyCapturePaths(context.Background(), []string{"regular/leaf", path}, func(
					_ string, parent *captureParent,
				) error {
					if parent != nil {
						return errors.New("noncanonical path did not disable the parent cache")
					}
					return nil
				})
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("copy did not finish for a noncanonical path")
			}
		})
	}
}

func TestCanceledCaptureWaitsForWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		paths := make([]string, captureWorkers+1)
		for i := range paths {
			paths[i] = fmt.Sprintf("pkg/file-%d", i)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ready := make(chan struct{})
		var started, finished atomic.Int32
		done := make(chan error, 1)
		go func() {
			done <- copyCapturePaths(ctx, paths, func(_ string, _ *captureParent) error {
				started.Add(1)
				<-ready
				finished.Add(1)
				return nil
			})
		}()
		synctest.Wait()
		if got := started.Load(); got != captureWorkers {
			t.Errorf("started %d workers before canceling, want %d", got, captureWorkers)
		}
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			close(ready)
			t.Fatalf("canceled copy returned before releasing the workers: %v", err)
		default:
		}
		close(ready)
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("canceled copy returned %v", err)
		}
		if got := finished.Load(); got != captureWorkers {
			t.Errorf("finished %d workers before returning, want %d", got, captureWorkers)
		}
	})
}
