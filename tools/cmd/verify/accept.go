package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
)

func acceptCommit(root string, args []string, out, diagnostic io.Writer) int {
	id, ref, release, err := acceptOptions(args)
	if err != nil {
		fmt.Fprintln(diagnostic, "verify accept-commit:", err)
		return 4
	}
	dir, err := runDir(root, id)
	if err != nil {
		fmt.Fprintln(diagnostic, "verify accept-commit:", err)
		return 4
	}
	receipt, err := ledger.ReadReceipt(dir)
	if err == nil && receipt.Run != id {
		err = errors.New("receipt run does not match the requested run")
	}
	if err == nil {
		err = receipt.RequireFullCheck()
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "verify accept-commit: invalid full receipt:", err)
		return 4
	}
	if release {
		if err := requireColdReceipt(dir, receipt); err != nil {
			fmt.Fprintln(diagnostic, "verify accept-commit --release:", err)
			return 4
		}
	}
	ctx := context.Background()
	target, paths, err := commitTree(ctx, root, ref)
	if err != nil {
		fmt.Fprintln(diagnostic, "verify accept-commit: cannot read target tree:", err)
		return 4
	}
	if target == receipt.GitTree {
		fmt.Fprintf(out, "Accepted full receipt %s for tree %s.\n", id, target)
		return 0
	}
	fmt.Fprintf(diagnostic, "Receipt tree %s does not match target tree %s.\n",
		receipt.GitTree, target)
	baseline, readErr := verifyfull.ReadTreeManifest(dir, receipt.GitTree)
	if readErr != nil {
		baseline, readErr = readRepositoryTree(ctx, root, receipt.GitTree)
	}
	if readErr != nil {
		fmt.Fprintf(diagnostic, "Differing paths unavailable: %v.\n", readErr)
	} else {
		differences := treeDifferences(baseline.Entries, paths)
		for i, path := range differences {
			if i == 20 {
				break
			}
			fmt.Fprintf(diagnostic, "  %q\n", path)
		}
		if len(differences) > 20 {
			fmt.Fprintf(diagnostic, "  ... and %d more paths\n", len(differences)-20)
		}
	}
	fmt.Fprintln(diagnostic, "A receipt covers one whole tree; "+
		"a shared dirty checkout usually differs.")
	fmt.Fprintln(diagnostic, "Run verify full on a clean worktree of the exact target tree with "+
		"TETRA_VERIFY_ROOT set to that worktree.")
	return 4
}

func acceptOptions(args []string) (id, ref string, release bool, err error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", "", false, errors.New("usage: verify accept-commit <run> [--tree REF] [--release]")
	}
	id = args[0]
	treeSeen := false
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "--release" && !release:
			release = true
		case args[i] == "--tree" && !treeSeen && i+1 < len(args):
			i++
			ref = args[i]
			treeSeen = true
		case strings.HasPrefix(args[i], "--tree=") && !treeSeen:
			ref = strings.TrimPrefix(args[i], "--tree=")
			treeSeen = true
		default:
			return "", "", false, fmt.Errorf("invalid option %q", args[i])
		}
	}
	if treeSeen && ref == "" {
		return "", "", false, errors.New("--tree needs a ref")
	}
	if strings.HasPrefix(ref, "-") {
		return "", "", false, errors.New("invalid tree ref")
	}
	return id, ref, release, nil
}

func requireColdReceipt(dir string, receipt ledger.Receipt) error {
	for _, result := range receipt.Results {
		if result.Proof != "" || result.Status != "passed" {
			return errors.New("release requires every test to run fresh without a proof")
		}
	}
	var record struct {
		Schema, Run string
		Cold        bool `json:"cold"`
		Fresh       bool `json:"everything_ran_fresh"`
		Complete    bool `json:"complete"`
		Legs        []struct {
			Status          string
			Tests           []ledger.Result
			OmittedPackages []string `json:"omitted_packages"`
		} `json:"legs"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "full.json"))
	if err != nil || decodeJSON(data, &record) != nil ||
		record.Schema != "tetra.verify.full-result.v1" || record.Run != receipt.Run ||
		!record.Cold || !record.Fresh || !record.Complete || len(record.Legs) == 0 {
		return errors.New("release requires a complete, explicitly recorded cold run")
	}
	for _, leg := range record.Legs {
		if leg.Status != "passed" || len(leg.OmittedPackages) != 0 {
			return errors.New("release requires every leg to run and pass")
		}
		for _, test := range leg.Tests {
			if test.Proof != "" || test.Status != "passed" {
				return errors.New("release requires every test to run fresh without a proof")
			}
		}
	}
	return nil
}

// commitTree uses an index copy and a private object directory. Git can update
// its private cache tree and create tree objects without changing the repository.
func commitTree(ctx context.Context, root, ref string) (string, []verifyfull.TreeEntry, error) {
	if ref != "" {
		tree, err := gitRead(ctx, root, nil, "rev-parse", "--verify", "--end-of-options", ref+"^{tree}")
		if err != nil {
			return "", nil, err
		}
		id := strings.TrimSpace(string(tree))
		manifest, err := readRepositoryTree(ctx, root, id)
		return id, manifest.Entries, err
	}
	index, err := gitPath(ctx, root, "index")
	if err != nil {
		return "", nil, err
	}
	file, err := os.Open(index)
	if err != nil {
		return "", nil, err
	}
	before, err := file.Stat()
	if err != nil {
		file.Close()
		return "", nil, err
	}
	data, err := io.ReadAll(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return "", nil, errors.Join(err, closeErr)
	}
	split, err := indexHasSharedFile(data)
	if err != nil {
		return "", nil, err
	}
	if split {
		return "", nil, errors.New("split Git index cannot be checked without touching " +
			"its shared index; use --tree REF")
	}
	cache := filepath.Join(root, ".cache")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return "", nil, err
	}
	temp, err := os.MkdirTemp(cache, "verify-index-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(temp) // This directory was created for this invocation.
	privateIndex := filepath.Join(temp, "index")
	privateObjects := filepath.Join(temp, "objects")
	if err := os.MkdirAll(filepath.Join(privateObjects, "info"), 0o700); err != nil {
		return "", nil, err
	}
	if err := os.WriteFile(privateIndex, data, 0o600); err != nil {
		return "", nil, err
	}
	env := []string{"GIT_INDEX_FILE=" + privateIndex, "GIT_OBJECT_DIRECTORY=" + privateObjects,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES="}
	raw, err := gitRead(ctx, root, env, "-c", "core.splitIndex=false", "write-tree", "--missing-ok")
	if err != nil {
		return "", nil, err
	}
	id := strings.TrimSpace(string(raw))
	manifest, err := readTreeWithEnv(ctx, root, id, env)
	if err != nil {
		return "", nil, err
	}
	after, err := os.Stat(index)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() ||
		!before.ModTime().Equal(after.ModTime()) {
		return "", nil, errors.New("Git index changed during verification")
	}
	current, err := os.ReadFile(index)
	if err != nil || !bytes.Equal(data, current) {
		return "", nil, errors.New("Git index changed during verification")
	}
	return id, manifest.Entries, nil
}

// Git can refresh a split index's shared file even when GIT_INDEX_FILE points
// to a private copy. Inspect the index bytes before invoking Git on the copy.
func indexHasSharedFile(data []byte) (bool, error) {
	if len(data) < 12+sha1.Size || string(data[:4]) != "DIRC" {
		return false, errors.New("invalid Git index header")
	}
	version, count := binary.BigEndian.Uint32(data[4:8]), binary.BigEndian.Uint32(data[8:12])
	if version < 2 || version > 4 {
		return false, errors.New("unsupported Git index version")
	}
	hashSize := 0
	if len(data) >= 12+sha256.Size {
		sum := sha256.Sum256(data[:len(data)-sha256.Size])
		if bytes.Equal(sum[:], data[len(data)-sha256.Size:]) {
			hashSize = sha256.Size
		}
	}
	if hashSize == 0 {
		sum := sha1.Sum(data[:len(data)-sha1.Size])
		if bytes.Equal(sum[:], data[len(data)-sha1.Size:]) {
			hashSize = sha1.Size
		}
	}
	if hashSize == 0 {
		return false, errors.New("Git index checksum is invalid")
	}
	end, offset := len(data)-hashSize, 12
	for n := uint32(0); n < count; n++ {
		start := offset
		fixed := 40 + hashSize + 2
		if offset > end-fixed {
			return false, errors.New("Git index entry is truncated")
		}
		flags := binary.BigEndian.Uint16(data[offset+40+hashSize : offset+fixed])
		offset += fixed
		if flags&0x4000 != 0 {
			if version < 3 || offset > end-2 {
				return false, errors.New("invalid extended Git index entry")
			}
			offset += 2
		}
		if version == 4 {
			for i := 0; ; i++ {
				if offset >= end || i >= 10 {
					return false, errors.New("invalid Git index path prefix")
				}
				value := data[offset]
				offset++
				if value&0x80 == 0 {
					break
				}
			}
		}
		nul := bytes.IndexByte(data[offset:end], 0)
		if nul < 0 {
			return false, errors.New("unterminated Git index path")
		}
		offset += nul + 1
		if version < 4 {
			offset = start + (offset-start+7)&^7
		}
		if offset > end {
			return false, errors.New("Git index entry padding is truncated")
		}
	}
	for offset < end {
		if offset > end-8 {
			return false, errors.New("Git index extension is truncated")
		}
		name, size := string(data[offset:offset+4]), binary.BigEndian.Uint32(data[offset+4:offset+8])
		offset += 8
		if uint64(size) > uint64(end-offset) {
			return false, errors.New("Git index extension length is invalid")
		}
		if name == "link" {
			return true, nil
		}
		offset += int(size)
	}
	return false, nil
}

func gitPath(ctx context.Context, root, name string) (string, error) {
	raw, err := gitRead(ctx, root, nil, "rev-parse", "--git-path", name)
	if err != nil {
		return "", err
	}
	path := strings.TrimSuffix(string(raw), "\n")
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return filepath.Abs(path)
}

func gitRead(ctx context.Context, root string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_REPLACE_OBJECTS=1",
		"GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	cmd.Env = append(cmd.Env, env...)
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, err
	}
	return output, nil
}

func readRepositoryTree(ctx context.Context, root, id string) (verifyfull.TreeManifest, error) {
	return readTreeWithEnv(ctx, root, id, nil)
}

func readTreeWithEnv(ctx context.Context, root, id string,
	env []string) (verifyfull.TreeManifest, error) {
	var result verifyfull.TreeManifest
	format, err := gitRead(ctx, root, env, "rev-parse", "--show-object-format")
	if err != nil {
		return result, err
	}
	raw, err := gitRead(ctx, root, env, "ls-tree", "-r", "-z", "--full-tree", id)
	if err != nil {
		return result, err
	}
	result = verifyfull.TreeManifest{Schema: "tetra.verify.git-tree-manifest.v1",
		Format: strings.TrimSpace(string(format)), Entries: []verifyfull.TreeEntry{}}
	for _, row := range bytes.Split(raw, []byte{0}) {
		if len(row) == 0 {
			continue
		}
		header, name, ok := bytes.Cut(row, []byte{'\t'})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 3 || (fields[1] != "blob" && fields[1] != "commit") {
			return result, errors.New("invalid Git tree listing")
		}
		result.Entries = append(result.Entries, verifyfull.TreeEntry{Path: bytes.Clone(name),
			Mode: fields[0], OID: fields[2]})
	}
	return result, result.Validate(id)
}

func treeDifferences(old, current []verifyfull.TreeEntry) []string {
	entries := map[string]verifyfull.TreeEntry{}
	for _, entry := range old {
		entries[string(entry.Path)] = entry
	}
	var paths []string
	for _, entry := range current {
		name := string(entry.Path)
		previous, ok := entries[name]
		if !ok || previous.Mode != entry.Mode || previous.OID != entry.OID {
			paths = append(paths, name)
		}
		delete(entries, name)
	}
	for name := range entries {
		paths = append(paths, name)
	}
	sort.Strings(paths)
	return paths
}
