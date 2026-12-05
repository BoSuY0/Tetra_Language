// Package tracetest builds the shared trace isolation test fixture.
package tracetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
)

const RoleCount = 6

// BuildGuest uses the shared Go cache for dependencies. Give the main source
// a unique trailing comment and the linker a private scratch directory so
// two passes still assemble and link the guest independently.
func BuildGuest(ctx context.Context, repository, source, output string) error {
	scratch, err := os.MkdirTemp(filepath.Dir(output), "link-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	overlaySource := filepath.Join(scratch, "guest.go")
	raw = fmt.Appendf(raw, "\n// Independent fixture build %s.\n", filepath.Base(scratch))
	if err := os.WriteFile(overlaySource, raw, 0o600); err != nil {
		return err
	}
	overlay := filepath.Join(scratch, "overlay.json")
	overlayRaw, err := json.Marshal(map[string]map[string]string{
		"Replace": {source: overlaySource},
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(overlay, overlayRaw, 0o600); err != nil {
		return err
	}
	// With trimpath, the scratch path has no effect on the executable bytes.
	ldflags := "-buildid= " + strconv.Quote("-tmpdir="+scratch)
	command := exec.CommandContext(ctx, "go", "build", "-buildvcs=false",
		"-trimpath", "-overlay", overlay, "-ldflags", ldflags, "-o", output, source)
	command.Dir = repository
	command.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64")
	if diagnostic, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("build guest: %w\n%s", err, diagnostic)
	}
	return nil
}

// BuildRoles builds the six distinct C roles with at most four compiler jobs.
func BuildRoles(ctx context.Context, repository, source, outputDir string) ([]string, error) {
	paths := make([]string, RoleCount)
	var results [RoleCount]error
	slots := make(chan struct{}, 4)
	var workers sync.WaitGroup
	for i := range paths {
		role := strconv.Itoa(i + 1)
		paths[i] = filepath.Join(outputDir, "role-"+role)
		workers.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			command := exec.CommandContext(ctx, "gcc",
				"-Wall", "-Wextra", "-Werror", "-nostdlib", "-static-pie", "-fPIE",
				"-fno-ident", "-fno-stack-protector", "-frandom-seed=tetra-trace-role-"+role,
				"-Wl,--build-id=none,-z,noexecstack,-e,_start", "-DTETRA_TRACE_ROLE="+role,
				source, "-o", paths[i])
			command.Dir = repository
			command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
			if diagnostic, err := command.CombinedOutput(); err != nil {
				results[i] = fmt.Errorf("build role %s: %w\n%s", role, err, diagnostic)
			}
		})
	}
	workers.Wait()
	return paths, errors.Join(results[:]...)
}
