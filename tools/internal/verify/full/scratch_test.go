package full

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type pinnedScratchExecutor struct{ module string }

func (e pinnedScratchExecutor) Run(_ context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	root := filepath.Join(e.module, ".verify-toolchain")
	switch job.Name {
	case "go toolchain path":
		_, _ = fmt.Fprintln(job.Stdout, root)
	case "go launcher path":
		_, _ = fmt.Fprintln(job.Stdout, filepath.Join(root, "bin", "go"))
	default:
		return verifyexec.Outcome{}, errors.New("unexpected scratch job")
	}
	return verifyexec.Outcome{}, nil
}

func TestScratchDigestsUsePinnedDirectoryAfterReplacement(t *testing.T) {
	root := t.TempDir()
	module := filepath.Join(root, "module")
	writeTree := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(path, ".verify-toolchain", "bin"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "input"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, ".verify-toolchain", "bin", "go"),
			[]byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(module, "original")
	pinned, err := os.Open(module)
	if err != nil {
		t.Fatal(err)
	}
	defer pinned.Close()
	executor := pinnedScratchExecutor{module: module}
	before, err := scratchDigests(context.Background(), executor, "run", root, module, pinned, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(module, module+"-old"); err != nil {
		t.Fatal(err)
	}
	writeTree(module, "replacement")
	after, err := scratchDigests(context.Background(), executor, "run", root, module, pinned, nil)
	if err != nil || before != after {
		t.Fatalf("pinned digest changed: before=%+v after=%+v err=%v", before, after, err)
	}
}

func TestScratchDigestsBindBytesAndRejectEscapingLinks(t *testing.T) {
	opts, _, _, slots, _ := machineFixture(t)
	root := slots.lease.path
	cache := filepath.Join(root, "module-cache")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	module := filepath.Join(cache, "module")
	tool := filepath.Join(root, ".toolchain", "tool")
	write(module, "one")
	write(tool, "one")
	executor := &fakeExecutor{}
	digest := func() scratchIdentity {
		t.Helper()
		id, err := scratchDigests(context.Background(), executor, "run", root, cache, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := digest()
	write(module, "two")
	second := digest()
	if first.ModuleCache == second.ModuleCache || first.Toolchain != second.Toolchain {
		t.Fatal("module cache content was not independently bound")
	}
	write(tool, "two")
	third := digest()
	if third.Toolchain == second.Toolchain || third.ModuleCache != second.ModuleCache {
		t.Fatal("toolchain content was not independently bound")
	}
	outside := filepath.Join(opts.Root, "external")
	write(outside, "external")
	if err := os.Symlink(outside, filepath.Join(cache, "external-link")); err != nil {
		t.Fatal(err)
	}
	_, err := scratchDigests(context.Background(), executor, "run", root, cache, nil, nil)
	if err == nil {
		t.Fatal("external scratch input was not rejected")
	}
}
