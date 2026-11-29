//go:build linux

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"tetra_language/tools/internal/verify/slot"
)

type exactGraphBinding struct {
	SourceTree string
	Graphify   string
	CodeGraph  string
}

func (p *fullSlots) PrepareExactGraph(ctx context.Context) error {
	c := p.exact
	if c == nil || c.graphCheckpoint != "" {
		return errors.New("exact graph preparation has no unused admitted worker")
	}
	result, err := c.worker(ctx, "graph-refresh", "", "")
	if err != nil {
		return err
	}
	if len(result.Checkpoint) != 64 {
		return errors.New("fresh graph worker returned no source-bound receipt")
	}
	c.graphCheckpoint = result.Checkpoint
	return nil
}

func (l *fullLease) CopyExactCodeGraph(ctx context.Context) (string, string, string, error) {
	c := l.provider.exact
	if c == nil || l.exactCheckpoint == "" {
		return "", "", "", errors.New("CodeGraph copy requires a verified exact lease")
	}
	result, err := c.worker(ctx, "codegraph-copy", l.reserved.identity, l.exactCheckpoint)
	if err != nil {
		return "", "", "", err
	}
	return result.GraphPath, result.GraphDigest, c.graphify, nil
}

func refreshExactGraph(ctx context.Context, root, scratch, sourceTree, graphify, goRoot string) (
	exactCaptureResult, error,
) {
	var result exactCaptureResult
	launcher, err := filepath.EvalSymlinks(graphify)
	if err != nil || !filepath.IsAbs(graphify) || launcher != graphify {
		return result, errors.Join(errors.New("fresh graph needs a pinned Graphify launcher"), err)
	}
	for _, item := range []string{"graphify-out", ".codegraph", "tetra", "t"} {
		if _, err := os.Lstat(filepath.Join(root, item)); !os.IsNotExist(err) {
			return result, fmt.Errorf("exact graph job refuses a pre-existing %s", item)
		}
	}
	graphCache := filepath.Join(scratch, "graph-go-cache")
	graphTmp := filepath.Join(scratch, "graph-go-tmp")
	for _, path := range []string{graphCache, graphTmp} {
		if err := os.Mkdir(path, 0o700); err != nil {
			return result, err
		}
	}
	log, err := os.OpenFile(filepath.Join(scratch, "graph-refresh.json"),
		os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return result, err
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/bash", "scripts/tools/knowledge_graph.sh",
		"refresh", "--root", root, "--json")
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, log, os.Stderr
	cmd.Env = envWith(os.Environ(), map[string]string{
		"GRAPHIFY_BIN": graphify, "GOROOT": goRoot, "GOCACHE": graphCache,
		"GOTMPDIR": graphTmp, "GOENV": "off", "GOTOOLCHAIN": "local", "GOAMD64": "v1",
		"GOPROXY": "off", "GOSUMDB": "off", "GOEXPERIMENT": "nodwarf5",
		"GOTELEMETRY": "off", "CGO_ENABLED": "0", "PYTHONDONTWRITEBYTECODE": "1",
	})
	if err := errors.Join(cmd.Run(), log.Close()); err != nil {
		return result, fmt.Errorf("fresh graph refresh: %w", err)
	}
	graph, err := exactGraphDigests(ctx, root, sourceTree)
	if err != nil {
		return result, err
	}
	raw, err := json.Marshal(graph)
	if err != nil {
		return result, err
	}
	if err := writeExactCaptureState(filepath.Join(scratch, "graph.json"), raw); err != nil {
		return result, err
	}
	return exactCaptureResult{Checkpoint: exactKeeperSHA(raw)}, nil
}

func exactGraphDigests(ctx context.Context, root, sourceTree string) (exactGraphBinding, error) {
	var binding exactGraphBinding
	graph := filepath.Join(root, "graphify-out", "graph.json")
	path, err := filepath.EvalSymlinks(graph)
	if err != nil || path != graph {
		return binding, errors.Join(errors.New("fresh Graphify artifact is unavailable"), err)
	}
	file, err := os.Open(graph)
	if err != nil {
		return binding, err
	}
	hash := sha256.New()
	info, statErr := file.Stat()
	if statErr != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return binding, errors.Join(errors.New("invalid fresh graph artifact"), statErr, file.Close())
	}
	n, readErr := io.Copy(hash, fullContextReader{ctx, file})
	if err := errors.Join(readErr, file.Close()); err != nil || n != info.Size() {
		return binding, errors.Join(errors.New("fresh graph changed during hashing"), err)
	}
	codeGraph, err := slot.Hash(ctx, filepath.Join(root, ".codegraph"), nil)
	if err != nil {
		return binding, err
	}
	return exactGraphBinding{SourceTree: sourceTree, Graphify: fmt.Sprintf("sha256:%x", hash.Sum(nil)),
		CodeGraph: codeGraph}, nil
}

func (b exactGraphBinding) verify(ctx context.Context, image, sourceTree string) error {
	actual, err := exactGraphDigests(ctx, image, sourceTree)
	if err != nil || actual != b {
		return errors.Join(errors.New("sealed graph differs from the fresh graph receipt"), err)
	}
	return nil
}

func copyExactCodeGraph(
	ctx context.Context, target, sealed, identity, checkpoint, sourceTree string,
) (exactCaptureResult, error) {
	image, err := readExactSealedImage(sealed, identity, checkpoint, sourceTree)
	if err != nil {
		return exactCaptureResult{}, err
	}
	path, digest, err := slot.PrepareCodeGraphCopy(ctx, target)
	if err != nil || digest != image.GraphDigest {
		return exactCaptureResult{}, errors.Join(
			errors.New("CodeGraph copy differs from fresh graph"), err,
		)
	}
	return exactCaptureResult{GraphPath: path, GraphDigest: digest}, nil
}
