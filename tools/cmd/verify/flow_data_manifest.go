package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	verifyfull "tetra_language/tools/internal/verify/full"
)

const flowDataManifestSchema = "tetra.verify.flow-data-manifest.v1"

var flowDataRoots = [...]string{"examples", "lib", "__rt", "compiler/selfhostrt"}

type flowDataManifest struct {
	Schema    string                 `json:"schema"`
	Candidate string                 `json:"candidate"`
	Tree      string                 `json:"tree"`
	Entries   []verifyfull.TreeEntry `json:"entries"`
}

func verifyFlowDataManifest(ctx context.Context, repo, candidate, tree, pin string, raw []byte) error {
	manifest, err := decodeFlowDataManifest(candidate, tree, pin, raw)
	if err != nil {
		return err
	}
	commit, err := gitRead(ctx, repo, nil, "rev-parse", "--verify", "--end-of-options", candidate+"^{commit}")
	if err != nil || string(commit) != candidate+"\n" {
		return errors.New("Flow manifest candidate commit unavailable")
	}
	resolved, err := gitRead(ctx, repo, nil, "rev-parse", "--verify", "--end-of-options", candidate+"^{tree}")
	if err != nil || string(resolved) != tree+"\n" {
		return errors.New("Flow manifest candidate tree mismatch")
	}
	args := append([]string{"ls-tree", "-z", "--full-tree", tree, "--"}, flowDataRoots[:]...)
	rawRoots, err := gitRead(ctx, repo, nil, args...)
	if err != nil || len(rawRoots) == 0 || rawRoots[len(rawRoots)-1] != 0 {
		return errors.New("Flow manifest candidate roots unavailable")
	}
	roots := make(map[string]string, len(flowDataRoots))
	for _, row := range bytes.Split(rawRoots[:len(rawRoots)-1], []byte{0}) {
		header, name, ok := bytes.Cut(row, []byte{'\t'})
		fields := strings.Fields(string(header))
		if !ok || !slices.Contains(flowDataRoots[:], string(name)) || roots[string(name)] != "" ||
			len(fields) != 3 || fields[0] != "040000" || fields[1] != "tree" ||
			!fullObjectID.MatchString(fields[2]) || len(fields[2]) != len(tree) {
			return errors.New("Flow manifest candidate roots are not exact Git directories")
		}
		roots[string(name)] = fields[2]
	}
	if len(roots) != len(flowDataRoots) {
		return errors.New("Flow manifest candidate roots are incomplete")
	}
	subtrees := make(map[string][]verifyfull.TreeEntry, len(roots))
	for _, name := range flowDataRoots {
		subtree, err := readRepositoryTree(ctx, repo, roots[name])
		if err != nil {
			return fmt.Errorf("Flow manifest cannot prove Git directory %s: %w", name, err)
		}
		subtrees[name] = subtree.Entries
	}
	return manifest.match(subtrees)
}

func decodeFlowDataManifest(candidate, tree, pin string, raw []byte) (flowDataManifest, error) {
	var manifest flowDataManifest
	limits := strictjson.DefaultLimits()
	if !fullObjectID.MatchString(candidate) || !fullObjectID.MatchString(tree) ||
		len(candidate) != len(tree) || len(raw) > limits.MaxInputBytes ||
		fmt.Sprintf("%x", sha256.Sum256(raw)) != pin {
		return manifest, errors.New("Flow manifest requires exact candidate, tree and independently matched digest")
	}
	if err := strictjson.Decode(raw, &manifest, limits); err != nil {
		return manifest, err
	}
	canonical, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) ||
		manifest.Schema != flowDataManifestSchema || manifest.Candidate != candidate ||
		manifest.Tree != tree || manifest.Entries == nil {
		return manifest, errors.New("Flow manifest is not canonical for the expected candidate tree")
	}
	return manifest, nil
}

func (manifest flowDataManifest) match(subtrees map[string][]verifyfull.TreeEntry) error {
	var expected []verifyfull.TreeEntry
	for _, root := range flowDataRoots {
		entries, ok := subtrees[root]
		if !ok {
			return errors.New("Flow manifest candidate roots are incomplete")
		}
		for _, entry := range entries {
			dir, base := path.Split(string(entry.Path))
			if strings.HasPrefix(dir, ".") || strings.Contains(dir, "/.") {
				continue
			}
			if entry.Mode == "160000" {
				if strings.HasPrefix(base, ".") {
					continue
				}
				return errors.New("Flow manifest cannot represent a visible Git submodule directory")
			}
			ext := strings.ToLower(path.Ext(base))
			if base == "Capsule.t4" || base == "Tetra.capsule" || (ext != ".t4" && ext != ".tetra") {
				continue
			}
			if entry.Mode != "100644" && entry.Mode != "100755" {
				return errors.New("Flow manifest source input is not a Git regular blob")
			}
			entry.Path = []byte(root + "/" + string(entry.Path))
			expected = append(expected, entry)
		}
	}
	slices.SortFunc(expected, func(a, b verifyfull.TreeEntry) int { return bytes.Compare(a.Path, b.Path) })
	if !slices.EqualFunc(expected, manifest.Entries, func(a, b verifyfull.TreeEntry) bool {
		return bytes.Equal(a.Path, b.Path) && a.Mode == b.Mode && a.OID == b.OID
	}) {
		return errors.New("Flow manifest entries differ from the canonical Git source inventory")
	}
	return nil
}
