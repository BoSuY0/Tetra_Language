package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/compose"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type chainedPreSeal struct{ first, second verify.PreSeal }

func (h chainedPreSeal) Prepare(ctx context.Context, path string) error {
	if err := h.first.Prepare(ctx, path); err != nil {
		return err
	}
	if h.second != nil {
		return h.second.Prepare(ctx, path)
	}
	return nil
}

func lastOwnedGreen(root, owner string, before time.Time,
	manifest slot.Manifest) (imageRecord, error) {
	images, err := ownedImages(root, owner)
	if err != nil {
		return imageRecord{}, err
	}
	for i := len(images) - 1; i >= 0; i-- {
		candidate := images[i]
		if candidate.Status != "passed" || !candidate.Started.Before(before) {
			continue
		}
		dir, err := runDir(root, candidate.Run)
		if err != nil {
			return imageRecord{}, err
		}
		raw, err := os.ReadFile(filepath.Join(dir, "request.json"))
		var request spec
		if err != nil || decodeJSON(raw, &request) != nil || request.Manifest == nil ||
			request.ID != candidate.Run || request.Root != root ||
			!reflect.DeepEqual(*request.Manifest, manifest) {
			return imageRecord{}, fmt.Errorf("last green image has a different or missing manifest")
		}
		return candidate, nil
	}
	return imageRecord{}, fmt.Errorf("no retained green image for this subscriber; " +
		"set a stable TETRA_VERIFY_SUBSCRIBER and first run a passing test")
}

func stageOwnedImage(ctx context.Context, req spec, s *reservedSlot,
	r ledger.Receipt, manifest slot.Manifest) (path, dir string, err error) {
	dir = filepath.Join(req.Root, ".cache/verify/compose-inputs", req.ID)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, "image")
	r.Status, r.Results, r.RetainedImage = "incomplete", nil, ""
	if err = compose.RetainCandidatePinned(ctx, s.path, path, r, manifest); err != nil {
		return "", "", err
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return "", "", err
	}
	err = log.Append(ledger.Event{Time: time.Now(), Kind: "end", Status: "incomplete"})
	if closeErr := log.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", "", err
	}
	if err = ledger.WriteReceipt(dir, r); err != nil {
		return "", "", err
	}
	return path, dir, nil
}

func buildOwnedImage(ctx context.Context, req spec, green imageRecord, ownPath, ownDir, dest string,
	manifest slot.Manifest) (slot.Image, error) {
	greenDir, err := runDir(req.Root, green.Run)
	if err != nil {
		return slot.Image{}, err
	}
	capture := compose.SnapshotCapture(manifest)
	greenReceipt, err := ledger.ReadReceipt(greenDir)
	if err != nil {
		return slot.Image{}, err
	}
	if greenReceipt.QuickCandidates != nil {
		candidates := append([]string{}, (*greenReceipt.QuickCandidates)...)
		candidates = append(candidates, req.Options.OwnPaths...)
		candidates = append(candidates,
			"compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
			"compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
			"compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go",
			"docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
			"docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json")
		capture = compose.SnapshotCaptureWithCandidates(manifest, candidates)
	}
	return compose.Compose(ctx, compose.Request{GreenPath: green.Path, GreenRun: greenDir,
		OwnPath: ownPath, OwnRun: ownDir, Destination: dest, Paths: req.Options.OwnPaths,
		Manifest: manifest}, func(ctx context.Context, base, target string,
		overlay verify.PreSeal) (slot.Image, error) {
		return capture(ctx, base, target, chainedPreSeal{first: overlay, second: services.PreSeal})
	})
}
