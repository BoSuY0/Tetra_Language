package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/runtimeobjecttrustgen"
)

func standaloneStaticPairTestRootV2(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, relative := range []string{standaloneStaticGoOutputV2, standaloneStaticInventoryOutputV2} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, relative)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func standaloneStaticReadOutputV2(t *testing.T, root, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func standaloneStaticOldOutputsV2(t *testing.T, root string) {
	t.Helper()
	for _, item := range []struct{ path, value string }{
		{standaloneStaticGoOutputV2, "old Go"},
		{standaloneStaticInventoryOutputV2, "old inventory"},
	} {
		if err := os.WriteFile(filepath.Join(root, item.path), []byte(item.value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStandaloneStaticV2PairPublication(t *testing.T) {
	t.Run("new outputs", func(t *testing.T) {
		root := standaloneStaticPairTestRootV2(t)
		if err := writeExactPairV2(root, []byte("new Go"), []byte("new inventory")); err != nil {
			t.Fatal(err)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticGoOutputV2,
		); !bytes.Equal(
			got,
			[]byte("new Go"),
		) {
			t.Fatalf("Go output = %q", got)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticInventoryOutputV2,
		); !bytes.Equal(
			got,
			[]byte("new inventory"),
		) {
			t.Fatalf("inventory output = %q", got)
		}
	})
	t.Run("replace exact old outputs", func(t *testing.T) {
		root := standaloneStaticPairTestRootV2(t)
		standaloneStaticOldOutputsV2(t, root)
		unrelated := filepath.Join(root, "docs/contracts/runtime/unrelated.json")
		if err := os.WriteFile(unrelated, []byte("unrelated"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := writeExactPairV2(root, []byte("new Go"), []byte("new inventory")); err != nil {
			t.Fatal(err)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticGoOutputV2,
		); !bytes.Equal(
			got,
			[]byte("new Go"),
		) {
			t.Fatalf("Go output = %q", got)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticInventoryOutputV2,
		); !bytes.Equal(
			got,
			[]byte("new inventory"),
		) {
			t.Fatalf("inventory output = %q", got)
		}
		if got, err := os.ReadFile(unrelated); err != nil || string(got) != "unrelated" {
			t.Fatalf("unrelated output changed: %q, %v", got, err)
		}
	})
	t.Run("second rename refusal restores exact old pair", func(t *testing.T) {
		root := standaloneStaticPairTestRootV2(t)
		standaloneStaticOldOutputsV2(t, root)
		calls := 0
		denied := errors.New("injected second rename refusal")
		err := writeExactPairWithRenameV2(
			root,
			[]byte("new Go"),
			[]byte("new inventory"),
			func(from, to string) error {
				calls++
				if calls == 2 {
					return denied
				}
				return os.Rename(from, to)
			},
		)
		if !errors.Is(err, denied) || calls != 2 {
			t.Fatalf("error = %v, renames = %d", err, calls)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticGoOutputV2,
		); string(
			got,
		) != "old Go" {
			t.Fatalf("Go rollback = %q", got)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticInventoryOutputV2,
		); string(
			got,
		) != "old inventory" {
			t.Fatalf("inventory rollback = %q", got)
		}
	})
	t.Run("second rename refusal removes only new first output", func(t *testing.T) {
		root := standaloneStaticPairTestRootV2(t)
		calls := 0
		err := writeExactPairWithRenameV2(
			root,
			[]byte("new Go"),
			[]byte("new inventory"),
			func(from, to string) error {
				calls++
				if calls == 2 {
					return errors.New("injected refusal")
				}
				return os.Rename(from, to)
			},
		)
		if err == nil || calls != 2 {
			t.Fatalf("error = %v, renames = %d", err, calls)
		}
		for _, relative := range []string{standaloneStaticGoOutputV2, standaloneStaticInventoryOutputV2} {
			if _, err := os.Lstat(filepath.Join(root, relative)); !os.IsNotExist(err) {
				t.Fatalf("output left at %s: %v", relative, err)
			}
		}
	})
	t.Run("concurrent Go mutation refuses rollback", func(t *testing.T) {
		root := standaloneStaticPairTestRootV2(t)
		standaloneStaticOldOutputsV2(t, root)
		calls := 0
		err := writeExactPairWithRenameV2(
			root,
			[]byte("new Go"),
			[]byte("new inventory"),
			func(from, to string) error {
				calls++
				if calls == 2 {
					return errors.New("injected refusal")
				}
				if err := os.Rename(from, to); err != nil {
					return err
				}
				return os.WriteFile(to, []byte("foreign Go"), 0o644)
			},
		)
		if err == nil || !strings.Contains(err.Error(), "changed before rollback") {
			t.Fatalf("mutation should refuse rollback: %v", err)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticGoOutputV2,
		); string(
			got,
		) != "foreign Go" {
			t.Fatalf("foreign Go bytes were overwritten: %q", got)
		}
		if got := standaloneStaticReadOutputV2(
			t,
			root,
			standaloneStaticInventoryOutputV2,
		); string(
			got,
		) != "old inventory" {
			t.Fatalf("inventory changed: %q", got)
		}
		backups, err := filepath.Glob(
			filepath.Join(
				filepath.Dir(filepath.Join(root, standaloneStaticGoOutputV2)),
				".rtm-standalone-static-v2-*",
			),
		)
		if err != nil || len(backups) != 1 {
			t.Fatalf("old backup not retained: %v, %v", backups, err)
		}
		if got, err := os.ReadFile(backups[0]); err != nil || string(got) != "old Go" {
			t.Fatalf("old backup bytes = %q, %v", got, err)
		}
	})
	t.Run("prepublication same-byte substitution is refused", func(t *testing.T) {
		root := standaloneStaticPairTestRootV2(t)
		standaloneStaticOldOutputsV2(t, root)
		output, err := stageExactOutputV2(root, standaloneStaticGoOutputV2, []byte("new Go"))
		if err != nil {
			t.Fatal(err)
		}
		defer output.cleanup()
		replacement, err := stageExactBytesV2(filepath.Dir(output.path), []byte("old Go"), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(replacement, output.path); err != nil {
			t.Fatal(err)
		}
		if err := output.stillMatchesOld(); err == nil {
			t.Fatal("same-byte inode substitution was accepted")
		}
	})
}

// This copies exact source/config bytes into a task-local repository and runs
// the real wrapper there. The fixture's old generated Go imports a poison
// package and panics in init. Neither fixture file is allowed into the new
// constructor source inventory. No live output path is written.
func TestStandaloneStaticV2ShadowWrapperRegeneration(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Clean(filepath.Join(root, "../../.."))
	seed := os.Getenv("TETRA_STANDALONE_STATIC_V2_SEED_CACHE")
	if seed == "" || !filepath.IsAbs(seed) {
		t.Skip("an explicit local pinned module seed is required for the shadow wrapper test")
	}
	type liveOutputV2 struct {
		present bool
		bytes   int
		digest  [32]byte
		info    os.FileInfo
	}
	liveOutputs := make(map[string]liveOutputV2)
	checkLiveOutput := func(relative string) liveOutputV2 {
		t.Helper()
		path := filepath.Join(root, relative)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return liveOutputV2{}
		}
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("live V2 output is not a regular file: %s: %v", relative, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil || int64(len(raw)) != info.Size() {
			t.Fatalf("live V2 output changed during read: %s: %v", relative, err)
		}
		return liveOutputV2{present: true, bytes: len(raw), digest: sha256.Sum256(raw), info: info}
	}
	for _, relative := range []string{standaloneStaticGoOutputV2, standaloneStaticInventoryOutputV2} {
		liveOutputs[relative] = checkLiveOutput(relative)
	}
	closure, err := runtimeobjecttrustgen.CollectStandaloneStaticClosureV2(root)
	if err != nil {
		t.Fatal(err)
	}
	records := make(map[string]runtimeobjecttrustgen.SourceRecordV1)
	for _, set := range [][]runtimeobjecttrustgen.SourceRecordV1{
		closure.ProducerRecords, closure.LinkerRecords, closure.ModuleRecords,
	} {
		for _, record := range set {
			if !strings.HasPrefix(record.Path, "repo/") {
				continue
			}
			relative := strings.TrimPrefix(record.Path, "repo/")
			if old, exists := records[relative]; exists &&
				(old.Bytes != record.Bytes || old.Digest != record.Digest) {
				t.Fatalf("inconsistent source record for %s", relative)
			}
			records[relative] = record
		}
	}
	if len(records) < 600 {
		t.Fatalf("incomplete copied source set: %d", len(records))
	}
	paths := make([]string, 0, len(records))
	for path := range records {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	shadow, err := os.MkdirTemp(filepath.Join(root, ".cache"), "rtm-v2-shadow-wrapper-*")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_STANDALONE_STATIC_V2_KEEP_SHADOW") != "1" {
		t.Cleanup(func() { _ = os.RemoveAll(shadow) })
	}
	shadowRoot := filepath.Join(shadow, "repo")
	if err := os.MkdirAll(filepath.Join(shadowRoot, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	var manifest strings.Builder
	for _, relative := range paths {
		record := records[relative]
		fmt.Fprintf(&manifest, "%s\t%d\t%x\n", relative, record.Bytes, record.Digest)
		live := filepath.Join(root, filepath.FromSlash(relative))
		if record.Bytes == 0 && record.Digest == ([32]byte{}) {
			if _, err := os.Lstat(live); !os.IsNotExist(err) {
				t.Fatalf("optional missing source appeared: %s: %v", relative, err)
			}
			continue
		}
		info, err := os.Lstat(live)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("source is not a regular file: %s: %v", relative, err)
		}
		raw, err := os.ReadFile(live)
		if err != nil || uint64(len(raw)) != record.Bytes || sha256.Sum256(raw) != record.Digest {
			t.Fatalf("source changed during copy: %s: %v", relative, err)
		}
		target := filepath.Join(shadowRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, raw, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
		copied, err := os.ReadFile(target)
		if err != nil || sha256.Sum256(copied) != record.Digest {
			t.Fatalf("copied source differs: %s: %v", relative, err)
		}
	}
	beforeManifest := []byte(manifest.String())
	if err := os.WriteFile(
		filepath.Join(shadow, "source-before.tsv"),
		beforeManifest,
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	verifySnapshot := func() []byte {
		t.Helper()
		var verified strings.Builder
		for _, relative := range paths {
			record := records[relative]
			fmt.Fprintf(&verified, "%s\t%d\t%x\n", relative, record.Bytes, record.Digest)
			for _, origin := range []string{root, shadowRoot} {
				path := filepath.Join(origin, filepath.FromSlash(relative))
				if record.Bytes == 0 && record.Digest == ([32]byte{}) {
					if _, err := os.Lstat(path); !os.IsNotExist(err) {
						t.Fatalf("optional source appeared: %s: %v", path, err)
					}
					continue
				}
				info, err := os.Lstat(path)
				if err != nil || !info.Mode().IsRegular() {
					t.Fatalf("source changed from regular file: %s: %v", path, err)
				}
				raw, err := os.ReadFile(path)
				if err != nil || uint64(len(raw)) != record.Bytes || sha256.Sum256(raw) != record.Digest {
					t.Fatalf("source/config changed during shadow wrapper test: %s: %v", path, err)
				}
			}
		}
		return []byte(verified.String())
	}
	if afterCopy := verifySnapshot(); !bytes.Equal(afterCopy, beforeManifest) {
		t.Fatal("source manifest changed during copy")
	} else if err := os.WriteFile(
		filepath.Join(shadow, "source-after-copy.tsv"),
		afterCopy,
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	poison := filepath.Join(shadowRoot, "compiler", "poison", "poison.go")
	if err := os.MkdirAll(filepath.Dir(poison), 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(shadow, "poison-ran")
	poisonSource := fmt.Sprintf(
		"package poison\nimport \"os\"\nfunc init(){_ = os.WriteFile(%q, []byte(\"ran\"), 0600); "+
			"panic(\"foreign init ran\")}\n",
		marker,
	)
	if err := os.WriteFile(poison, []byte(poisonSource), 0o600); err != nil {
		t.Fatal(err)
	}
	oldGo := []byte(
		"package runtimeobjecttrust\nimport _ \"tetra_language/compiler/poison\"\nfunc " +
			"init(){panic(\"old generated init ran\")}\n",
	)
	goPath := filepath.Join(shadowRoot, standaloneStaticGoOutputV2)
	if err := os.WriteFile(goPath, oldGo, 0o600); err != nil {
		t.Fatal(err)
	}
	oldInventory := []byte("{\"stale\":true}\n")
	inventoryPath := filepath.Join(shadowRoot, standaloneStaticInventoryOutputV2)
	if err := os.MkdirAll(filepath.Dir(inventoryPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inventoryPath, oldInventory, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		"/usr/bin/bash",
		"scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh",
	)
	command.Dir = shadowRoot
	command.Env = append(os.Environ(), "TETRA_STANDALONE_STATIC_V2_SEED_CACHE="+seed)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("shadow wrapper did not regenerate the pair: %v\n%s", err, output)
	}
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatalf("prior generated init or foreign import executed: %v", err)
	}
	newGo, err := os.ReadFile(goPath)
	if err != nil || bytes.Equal(newGo, oldGo) || len(newGo) < 100 {
		t.Fatalf("old generated Go was not replaced: %v", err)
	}
	newInventory, err := os.ReadFile(inventoryPath)
	if err != nil || bytes.Equal(newInventory, oldInventory) || len(newInventory) < 100 {
		t.Fatalf("old inventory was not replaced: %v", err)
	}
	var decoded struct {
		Schema string `json:"schema"`
		Inputs []struct {
			Path string `json:"path"`
		} `json:"inputs"`
	}
	if err := json.Unmarshal(newInventory, &decoded); err != nil ||
		decoded.Schema != "tetra.runtime-object-trust-manifest.standalone-static.v2" {
		t.Fatalf("replacement inventory is invalid: %v", err)
	}
	sourceView, poisonSeen, oldSeen := false, false, false
	for _, item := range decoded.Inputs {
		sourceView = sourceView || item.Path == "source-view/repo/"+standaloneStaticGoOutputV2
		poisonSeen = poisonSeen || strings.Contains(item.Path, "/poison/")
		oldSeen = oldSeen || item.Path == "repo/"+standaloneStaticGoOutputV2
	}
	if !sourceView || poisonSeen || oldSeen {
		t.Fatal("prior output or foreign package contaminated the new producer inventory")
	}
	afterWrapper := verifySnapshot()
	if !bytes.Equal(afterWrapper, beforeManifest) {
		t.Fatal("source manifest changed during wrapper generation")
	}
	for _, relative := range []string{standaloneStaticGoOutputV2, standaloneStaticInventoryOutputV2} {
		got, before := checkLiveOutput(relative), liveOutputs[relative]
		if got.present != before.present || got.bytes != before.bytes ||
			got.digest != before.digest ||
			(got.present && !os.SameFile(got.info, before.info)) {
			t.Fatalf("live V2 output changed: %s", relative)
		}
	}
	if err := os.WriteFile(
		filepath.Join(shadow, "source-after-wrapper.tsv"),
		afterWrapper,
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	t.Logf(
		"shadow=%s copied-inputs=%d source-manifest-sha256=%x output-go-sha256=%x "+
			"output-inventory-sha256=%x",
		shadow,
		len(paths),
		sha256.Sum256(beforeManifest),
		sha256.Sum256(newGo),
		sha256.Sum256(newInventory),
	)
}
