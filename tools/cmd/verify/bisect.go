package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/bisect"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func bisectImages(root string, args []string) int {
	if len(args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: verify bisect <test-id> <passing-run> [runs...] <failing-run>")
		return 4
	}
	owner := os.Getenv("TETRA_VERIFY_SUBSCRIBER")
	if strings.TrimSpace(owner) == "" {
		fmt.Fprintln(os.Stderr, "bisect: set TETRA_VERIFY_SUBSCRIBER to the image owner")
		return 4
	}
	owned, err := ownedImages(root, owner)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bisect:", err)
		return 2
	}
	byID := map[string]imageRecord{}
	for _, record := range owned {
		byID[record.Run] = record
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	if _, err := pinnedGo(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "bisect:", err)
		return 2
	}
	var images []bisect.Image
	var manifest slot.Manifest
	var originalPath string
	var test selector.Test
	for index, id := range args[1:] {
		record, ok := byID[id]
		if !ok {
			fmt.Fprintln(os.Stderr, "bisect: image is absent or belongs to another subscriber:", id)
			return 2
		}
		dir, _ := runDir(root, id)
		r, readErr := ledger.ReadReceipt(dir)
		raw, reqErr := os.ReadFile(filepath.Join(dir, "request.json"))
		var req spec
		if readErr != nil || reqErr != nil || decodeJSON(raw, &req) != nil ||
			req.Manifest == nil || req.Root != root || req.ID != id {
			fmt.Fprintln(os.Stderr, "bisect: invalid receipt or original request:", id)
			return 2
		}
		if index == 0 {
			manifest = *req.Manifest
		} else if !reflect.DeepEqual(manifest, *req.Manifest) {
			fmt.Fprintln(os.Stderr, "bisect: image manifests differ")
			return 2
		}
		path, number, pathErr := originalSlotPath(root, filepath.Join(dir, "ledger.jsonl"))
		if pathErr != nil {
			fmt.Fprintln(os.Stderr, "bisect: original execution path or environment differs")
			return 2
		}
		if index == 0 {
			restore, bindErr := bindRecordedRunEnvironment(root, number, r.EnvironmentDigest)
			if bindErr != nil {
				fmt.Fprintln(os.Stderr, "bisect: original execution path or environment differs")
				return 2
			}
			defer restore()
		}
		if index > 0 && path != originalPath ||
			environmentDigest(jobEnvironment(root, number)) != r.EnvironmentDigest {
			fmt.Fprintln(os.Stderr, "bisect: original execution path or environment differs")
			return 2
		}
		originalPath = path
		if index == len(args)-2 {
			test, err = recordedTest(req.Tests, r.Results, args[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, "bisect:", err)
				return 2
			}
		}
		images = append(images, bisect.Image{Path: record.Path, RunDir: dir})
	}
	executor, err := admission.New(admission.Config{
		ForceLegacy: os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "bisect admission:", err)
		return 2
	}
	if executor.Limitation() != "" {
		fmt.Fprintln(os.Stderr, "bisect admission fallback:", executor.Limitation())
	}
	services = verify.Services{Executor: executor}
	result, err := bisect.Bisect(ctx, owner, args[0], images, manifest,
		func(owner string, image bisect.Image, r ledger.Receipt) error {
			if r.Owner != owner || r.RetainedImage != image.Path {
				return errors.New("image ownership differs")
			}
			return nil
		}, func(ctx context.Context, image bisect.Image, r ledger.Receipt,
			id string) (string, error) {
			return runBisectTest(ctx, root, image, r, manifest, test, id)
		})
	if err != nil {
		fmt.Fprintln(os.Stderr, "bisect:", err)
		return 2
	}
	return printJSON(result)
}

func runBisectTest(ctx context.Context, root string, image bisect.Image, r ledger.Receipt,
	manifest slot.Manifest, test selector.Test, id string) (status string, err error) {
	opts := options{Selectors: []string{test.Name}}
	selectedTests, selectedManifest, err := selected(image.Path, opts)
	if err != nil || !reflect.DeepEqual(selectedManifest, manifest) {
		return "incomplete", errors.New("test or manifest is unavailable on an intermediate image")
	}
	matched := false
	for _, candidate := range selectedTests {
		matched = matched || candidate.ID() == id
	}
	if !matched {
		return "incomplete", errors.New("the exact test is absent on an intermediate image")
	}
	_, number, err := originalSlotPath(root, filepath.Join(image.RunDir, "ledger.jsonl"))
	if err != nil || environmentDigest(jobEnvironment(root, number)) != r.EnvironmentDigest {
		return "incomplete", errors.New("the original environment is unavailable")
	}
	s, err := lockExactSlot(ctx, root, number)
	if err != nil {
		return "incomplete", err
	}
	idle := false
	defer func() {
		if releaseErr := s.release(idle); releaseErr != nil {
			status, err = "incomplete", errors.Join(err, releaseErr)
		}
	}()
	if err := prepareReproSlot(ctx, s, r, manifest); err != nil {
		return "incomplete", err
	}
	idle = true
	if err := slot.CheckExceptions(s.path, r.Exceptions); err != nil {
		return "incomplete", fmt.Errorf("before bisect test: %w", err)
	}
	probeID, err := newID()
	if err != nil {
		return "incomplete", err
	}
	dir := filepath.Join(root, ".cache/verify/bisect", probeID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "incomplete", err
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return "incomplete", err
	}
	defer log.Close()
	jobs, err := makeJobs([]selector.Test{test}, manifest)
	if err != nil {
		return "incomplete", err
	}
	req := spec{Root: root, ID: probeID, Options: options{NoWait: true}}
	status, _, err = execute(ctx, req, dir, s, jobs, log)
	if errors.Is(err, admission.ErrScopeUncertain) {
		idle = false
	}
	if err == nil {
		if checkErr := slot.CheckExceptions(s.path, r.Exceptions); checkErr != nil {
			return "incomplete", fmt.Errorf("after bisect test: %w", checkErr)
		}
	}
	fmt.Fprintln(os.Stderr, "bisect result log:", filepath.Join(dir, "results.jsonl"))
	return status, err
}
