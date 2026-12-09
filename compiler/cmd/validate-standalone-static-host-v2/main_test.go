package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
)

func sourceRecordV2(path, class string, kind uint16, data []byte) sourceInputV2 {
	digest := sha256.Sum256(data)
	return sourceInputV2{Path: path, Class: class, Kind: kind,
		Bytes: uint64(len(data)), SHA256: "sha256:" + hex.EncodeToString(digest[:])}
}

func writeTestFileV2(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHostV2PinsInventoryAndRepositoryInputs(t *testing.T) {
	if _, err := parseSHA256V2(strings.Repeat("0", 64)); err == nil {
		t.Fatal("zero reviewed pin accepted")
	}
	if _, err := parseSHA256V2("historical"); err == nil {
		t.Fatal("non-hash reviewed pin accepted")
	}
	root := t.TempDir()
	cli := "repo/cli/internal/cmd/tetra_core.go"
	validator := "repo/compiler/cmd/validate-standalone-static-host-v2/main.go"
	view := "source-view/repo/" + generatedGoV2
	for _, path := range []string{cli, validator} {
		writeTestFileV2(t, filepath.Join(root, strings.TrimPrefix(path, "repo/")), []byte(path))
	}
	records := []sourceInputV2{
		sourceRecordV2(cli, "Repository", 1, []byte(cli)),
		sourceRecordV2(validator, "Repository", 1, []byte(validator)),
		sourceRecordV2(view, "SourceView", 12, []byte("typed stub")),
	}
	for len(records) < 100 {
		records = append(
			records,
			sourceRecordV2("module-cache/entry-"+string(rune(len(records)+33)), "Module", 8, []byte("x")),
		)
	}
	inventory := inventoryRootV2{
		Schema: "tetra.runtime-object-trust-manifest.standalone-static.v2",
		Target: "linux-x64",
		Inputs: records,
	}
	raw, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeInventoryV2(raw); err != nil {
		t.Fatal(err)
	}
	if err := verifyRepositoryInputsV2(root, records); err != nil {
		t.Fatal(err)
	}
	writeTestFileV2(t, filepath.Join(root, "cli/internal/cmd/tetra_core.go"), []byte("changed"))
	if err := verifyRepositoryInputsV2(root, records); err == nil {
		t.Fatal("mutated CLI source accepted")
	}
	if err := os.Remove(filepath.Join(root, "cli/internal/cmd/tetra_core.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(
		filepath.Join(root, "compiler/cmd/validate-standalone-static-host-v2/main.go"),
		filepath.Join(root, "cli/internal/cmd/tetra_core.go"),
	); err != nil {
		t.Fatal(err)
	}
	if err := verifyRepositoryInputsV2(root, records); err == nil {
		t.Fatal("symlinked CLI source accepted")
	}
	inventory.Inputs = records[1:]
	raw, err = json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeInventoryV2(raw); err == nil {
		t.Fatal("inventory without CLI driver accepted")
	}
}

func TestHostV2GraphAndModuleIdentity(t *testing.T) {
	modules := map[string]string{
		"tetra_language":          "(devel)",
		"tetra_language/compiler": "(devel)",
		"tetra_language/tools":    "(devel)",
		"golang.org/x/arch":       "v0.31.0",
	}
	packages := []packageIdentityV2{
		{
			ImportPath: "tetra_language/cli/cmd/tetra",
			Module:     &moduleIdentityV2{Path: "tetra_language/cli", Main: true},
		},
		{
			ImportPath: "tetra_language/runtime",
			Module:     &moduleIdentityV2{Path: "tetra_language", Main: true},
		},
		{
			ImportPath: "tetra_language/compiler/runtime",
			Module:     &moduleIdentityV2{Path: "tetra_language/compiler", Main: true},
		},
		{
			ImportPath: "tetra_language/tools/surface",
			Module:     &moduleIdentityV2{Path: "tetra_language/tools", Main: true},
		},
		{
			ImportPath: "golang.org/x/arch/x86/x86asm",
			Module:     &moduleIdentityV2{Path: "golang.org/x/arch", Version: "v0.31.0"},
		},
	}
	if err := requireBuildModulesMatchCLIPlanV2(packages, modules); err != nil {
		t.Fatal(err)
	}
	if err := requireSameCLIPlanV2(
		packages,
		append([]packageIdentityV2(nil), packages...),
	); err != nil {
		t.Fatal(err)
	}
	wrongGraph := append([]packageIdentityV2(nil), packages...)
	wrongGraph[0].Imports = []string{"unsafe"}
	if err := requireSameCLIPlanV2(packages, wrongGraph); err == nil {
		t.Fatal("changed imported package graph accepted")
	}
	wrongModules := make(map[string]string, len(modules))
	for path, version := range modules {
		wrongModules[path] = version
	}
	wrongModules["golang.org/x/arch"] = "v0.30.0"
	if err := requireBuildModulesMatchCLIPlanV2(packages, wrongModules); err == nil {
		t.Fatal("changed selected module accepted")
	}
	packages[2].Module.Replace = &moduleIdentityV2{Path: "../other"}
	if err := requireBuildModulesMatchCLIPlanV2(packages, modules); err == nil {
		t.Fatal("alternate local replacement accepted")
	}
	packages[2].Module.Replace = nil
	packages[4].Module.Path = "unexpected.example/module"
	if err := requireBuildModulesMatchCLIPlanV2(packages, modules); err == nil {
		t.Fatal("unexpected external module accepted")
	}
}

func TestHostV2SnapshotRejectsStaleSourceAndPair(t *testing.T) {
	root, task := t.TempDir(), t.TempDir()
	path := "repo/cli/internal/cmd/tetra_core.go"
	bytes := []byte("original CLI source")
	writeTestFileV2(t, filepath.Join(root, strings.TrimPrefix(path, "repo/")), bytes)
	records := []sourceInputV2{sourceRecordV2(path, "Repository", 1, bytes)}
	generated := []byte("generated V2")
	snapshot, err := copySourceSnapshotV2(root, task, records, generated)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifySnapshotV2(snapshot, records, sha256.Sum256(generated)); err != nil {
		t.Fatal(err)
	}
	writeTestFileV2(t, filepath.Join(snapshot, strings.TrimPrefix(path, "repo/")), []byte("stale"))
	if err := verifySnapshotV2(snapshot, records, sha256.Sum256(generated)); err == nil {
		t.Fatal("stale source snapshot accepted")
	}
	writeTestFileV2(t, filepath.Join(snapshot, strings.TrimPrefix(path, "repo/")), bytes)
	writeTestFileV2(t, filepath.Join(snapshot, generatedGoV2), []byte("changed pair"))
	if err := verifySnapshotV2(snapshot, records, sha256.Sum256(generated)); err == nil {
		t.Fatal("stale generated pair in snapshot accepted")
	}
}

func TestHostV2PinnedPairAndBuildSettings(t *testing.T) {
	root := t.TempDir()
	goBytes := []byte("reviewed generated Go")
	jsonBytes := []byte("reviewed inventory")
	writeTestFileV2(t, filepath.Join(root, generatedGoV2), goBytes)
	writeTestFileV2(t, filepath.Join(root, inventoryV2), jsonBytes)
	config := hostConfigV2{
		root:          root,
		wantGo:        sha256.Sum256(goBytes),
		wantInventory: sha256.Sum256(jsonBytes),
	}
	if _, _, err := readPinnedPairV2(config); err != nil {
		t.Fatal(err)
	}
	writeTestFileV2(t, filepath.Join(root, generatedGoV2), []byte("stale generated Go"))
	if _, _, err := readPinnedPairV2(config); err == nil {
		t.Fatal("changed generated pair accepted")
	}

	info := &debug.BuildInfo{
		GoVersion: goVersionV2, Path: "tetra_language/cli/cmd/tetra",
		Main: debug.Module{Path: "tetra_language/cli"},
		Deps: []*debug.Module{{Path: "golang.org/x/arch", Version: "v0.31.0"}},
		Settings: []debug.BuildSetting{
			{Key: "GOOS", Value: "linux"}, {Key: "GOARCH", Value: "amd64"},
			{Key: "GOAMD64", Value: "v1"}, {Key: "GOEXPERIMENT", Value: "nodwarf5"},
			{Key: "CGO_ENABLED", Value: "0"}, {Key: "-buildmode", Value: "exe"},
			{Key: "-compiler", Value: "gc"},
		},
	}
	if _, _, err := verifyBuildInfoObjectV2(info); err != nil {
		t.Fatal(err)
	}
	info.Settings[4].Value = "1"
	if _, _, err := verifyBuildInfoObjectV2(info); err == nil {
		t.Fatal("CGO1 host build accepted")
	}
	info.Settings[4].Value = "0"
	info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.modified", Value: "true"})
	if _, _, err := verifyBuildInfoObjectV2(info); err == nil {
		t.Fatal("unbound VCS build setting accepted")
	}

	for _, setting := range fixedGoEnvV2("/repo/.cache/task", "/repo/workspace/go.work") {
		if strings.HasPrefix(setting, "GOFLAGS=") && setting != "GOFLAGS=-p=1" {
			t.Fatalf("inherited build flags reached pinned environment: %s", setting)
		}
	}
}

func TestHostV2ManagedPairPublicationAndPartialFailure(t *testing.T) {
	newCase := func(t *testing.T) (string, string, string, [32]byte) {
		t.Helper()
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".cache"), 0o700); err != nil {
			t.Fatal(err)
		}
		task := filepath.Join(root, ".cache", "rtm-standalone-host-v2.test")
		if err := os.Mkdir(task, 0o700); err != nil {
			t.Fatal(err)
		}
		binary := filepath.Join(task, "candidate")
		writeTestFileV2(t, binary, []byte("new executable"))
		return root, task, binary, sha256.Sum256([]byte("new executable"))
	}
	t.Run("success", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		if err := publishManagedPairV2(root, task, binary, hash, nil); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"tetra", "t"} {
			got, err := os.ReadFile(filepath.Join(root, name))
			if err != nil || !reflect.DeepEqual(got, []byte("new executable")) {
				t.Fatalf("%s publication differs: %v", name, err)
			}
		}
	})
	t.Run("second-target-concurrent-create-preserves-first", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		err := publishManagedPairV2(root, task, binary, hash, func() error {
			return os.WriteFile(filepath.Join(root, "t"), []byte("concurrent edit"), 0o600)
		})
		if err == nil {
			t.Fatal("concurrent second-target edit accepted")
		}
		first, firstErr := os.ReadFile(filepath.Join(root, "tetra"))
		second, _ := os.ReadFile(filepath.Join(root, "t"))
		if firstErr != nil || string(first) != "new executable" || string(second) != "concurrent edit" {
			t.Fatalf("partial publication or concurrent state was lost: %v %q %q", firstErr, first, second)
		}
	})
	t.Run("first-target-concurrent-create-is-not-overwritten", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		err := publishManagedPairWithHooksV2(root, task, binary, hash, func() error {
			return os.WriteFile(filepath.Join(root, "tetra"), []byte("concurrent first"), 0o600)
		}, nil)
		if err == nil {
			t.Fatal("atomic no-replace publication overwrote concurrent first target")
		}
		first, _ := os.ReadFile(filepath.Join(root, "tetra"))
		_, secondErr := os.Lstat(filepath.Join(root, "t"))
		if string(first) != "concurrent first" || !os.IsNotExist(secondErr) {
			t.Fatalf("concurrent first target or absent second changed: %q %v", first, secondErr)
		}
	})
	t.Run("published-target-replacement-is-not-removed", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		err := publishManagedPairV2(root, task, binary, hash, func() error {
			if err := os.Remove(filepath.Join(root, "tetra")); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(root, "tetra"), []byte("concurrent edit"), 0o600)
		})
		if err == nil {
			t.Fatal("concurrent published-target edit accepted")
		}
		first, _ := os.ReadFile(filepath.Join(root, "tetra"))
		_, secondErr := os.Lstat(filepath.Join(root, "t"))
		if string(first) != "concurrent edit" || !os.IsNotExist(secondErr) {
			t.Fatalf("concurrent replacement was lost: %q %v", first, secondErr)
		}
	})
	t.Run("preexisting-regular-targets-are-unmanaged", func(t *testing.T) {
		for _, name := range []string{"tetra", "t"} {
			t.Run(name, func(t *testing.T) {
				root, task, binary, hash := newCase(t)
				writeTestFileV2(t, filepath.Join(root, name), []byte("unmanaged sentinel"))
				if err := publishManagedPairV2(root, task, binary, hash, nil); err == nil {
					t.Fatal("unmanaged regular target was accepted")
				}
				got, _ := os.ReadFile(filepath.Join(root, name))
				other := "t"
				if name == "t" {
					other = "tetra"
				}
				_, otherErr := os.Lstat(filepath.Join(root, other))
				if string(got) != "unmanaged sentinel" || !os.IsNotExist(otherErr) {
					t.Fatalf("unmanaged target or absent peer changed: %q %v", got, otherErr)
				}
			})
		}
	})
	t.Run("unmanaged-symlink-refused", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		outside := filepath.Join(t.TempDir(), "outside")
		writeTestFileV2(t, outside, []byte("outside"))
		if err := os.Symlink(outside, filepath.Join(root, "t")); err != nil {
			t.Fatal(err)
		}
		if err := publishManagedPairV2(root, task, binary, hash, nil); err == nil {
			t.Fatal("managed output symlink accepted")
		}
		got, _ := os.ReadFile(outside)
		_, firstErr := os.Lstat(filepath.Join(root, "tetra"))
		if string(got) != "outside" || !os.IsNotExist(firstErr) {
			t.Fatal("publication wrote outside the managed targets")
		}
	})
}

func TestHostV2ReceiptPublishesOnlyAfterBothManagedOutputs(t *testing.T) {
	newCase := func(t *testing.T) (string, string, string, [32]byte) {
		t.Helper()
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".cache"), 0o700); err != nil {
			t.Fatal(err)
		}
		task := filepath.Join(root, ".cache", "rtm-standalone-host-v2.receipt")
		if err := os.Mkdir(task, 0o700); err != nil {
			t.Fatal(err)
		}
		binary := filepath.Join(task, "candidate")
		writeTestFileV2(t, binary, []byte("new executable"))
		return root, task, binary, sha256.Sum256([]byte("new executable"))
	}
	readReceipt := func(t *testing.T, task string) hostReceiptV2 {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(task, "host-build-receipt.json"))
		if err != nil {
			t.Fatal(err)
		}
		var receipt hostReceiptV2
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	t.Run("second-output-failure-retains-first-and-incomplete-receipt", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		receipt := hostReceiptV2{Schema: "tetra.runtime-object.standalone-static.host-build.v2"}
		reachedFirst := false
		err := publishAndRecordHostV2(root, task, binary, hash, receipt, func() error {
			first, readErr := os.ReadFile(filepath.Join(root, "tetra"))
			if readErr != nil || string(first) != "new executable" {
				return errors.New("first publication was not reached")
			}
			reachedFirst = true
			return errors.New("injected second-output failure")
		})
		if err == nil || !reachedFirst ||
			!strings.Contains(err.Error(), "injected second-output failure") {
			t.Fatalf("second-output fault was not reached: %v", err)
		}
		got := readReceipt(t, task)
		if got.PublicationState != "incomplete" || len(got.Outputs) != 0 ||
			!reflect.DeepEqual(got.LinkSucceeded, []string{"tetra"}) ||
			!strings.Contains(got.Failure, "injected second-output failure") || got.Recovery == "" {
			t.Fatalf("failure left a success receipt: %#v", got)
		}
		if len(got.ObservedOutputs) != 2 || got.ObservedOutputs[0].Name != "tetra" ||
			got.ObservedOutputs[0].State != "regular" || got.ObservedOutputs[0].Identity == "" ||
			got.ObservedOutputs[0].SHA256 != hex.EncodeToString(hash[:]) ||
			got.ObservedOutputs[1].Name != "t" || got.ObservedOutputs[1].State != "absent" {
			t.Fatalf("partial outputs lack exact observed recovery evidence: %#v", got.ObservedOutputs)
		}
		first, readErr := os.ReadFile(filepath.Join(root, "tetra"))
		if readErr != nil || string(first) != "new executable" {
			t.Fatalf("visible first output was removed: %q %v", first, readErr)
		}
		if _, readErr := os.Lstat(filepath.Join(root, "t")); !os.IsNotExist(readErr) {
			t.Fatalf("second output unexpectedly exists: %v", readErr)
		}
		if _, stageErr := os.Lstat(
			filepath.Join(task, "managed-output-stages"),
		); !os.IsNotExist(
			stageErr,
		) {
			t.Fatalf("private staging was retained: %v", stageErr)
		}
	})
	t.Run("concurrent-second-target-is-preserved-in-recovery-receipt", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		receipt := hostReceiptV2{Schema: "tetra.runtime-object.standalone-static.host-build.v2"}
		err := publishAndRecordHostV2(root, task, binary, hash, receipt, func() error {
			return os.WriteFile(filepath.Join(root, "t"), []byte("concurrent edit"), 0o600)
		})
		if err == nil {
			t.Fatal("concurrent second target was accepted")
		}
		got := readReceipt(t, task)
		concurrentSHA := sha256.Sum256([]byte("concurrent edit"))
		if got.PublicationState != "incomplete" || len(got.Outputs) != 0 ||
			!reflect.DeepEqual(got.LinkSucceeded, []string{"tetra"}) ||
			len(got.ObservedOutputs) != 2 || got.ObservedOutputs[0].SHA256 != hex.EncodeToString(hash[:]) ||
			got.ObservedOutputs[1].SHA256 != hex.EncodeToString(concurrentSHA[:]) ||
			got.ObservedOutputs[1].Identity == "" || got.Recovery == "" {
			t.Fatalf("concurrent target lacks recovery evidence: %#v", got)
		}
		first, firstErr := os.ReadFile(filepath.Join(root, "tetra"))
		second, secondErr := os.ReadFile(filepath.Join(root, "t"))
		if firstErr != nil || secondErr != nil || string(first) != "new executable" ||
			string(second) != "concurrent edit" {
			t.Fatalf(
				"visible destinations changed on failure: %q %v %q %v",
				first,
				firstErr,
				second,
				secondErr,
			)
		}
	})
	t.Run("concurrent-first-target-replacement-is-preserved-in-recovery-receipt", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		receipt := hostReceiptV2{Schema: "tetra.runtime-object.standalone-static.host-build.v2"}
		err := publishAndRecordHostV2(root, task, binary, hash, receipt, func() error {
			if err := os.Remove(filepath.Join(root, "tetra")); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(root, "tetra"), []byte("replacement"), 0o600)
		})
		if err == nil {
			t.Fatal("concurrent first-target replacement was accepted")
		}
		got := readReceipt(t, task)
		replacementSHA := sha256.Sum256([]byte("replacement"))
		if got.PublicationState != "incomplete" || len(got.Outputs) != 0 ||
			!reflect.DeepEqual(got.LinkSucceeded, []string{"tetra"}) ||
			len(
				got.ObservedOutputs,
			) != 2 || got.ObservedOutputs[0].SHA256 != hex.EncodeToString(replacementSHA[:]) ||
			got.ObservedOutputs[0].Identity == "" ||
			got.ObservedOutputs[1].State != "absent" ||
			got.Recovery == "" {
			t.Fatalf("replacement lacks recovery evidence: %#v", got)
		}
		first, firstErr := os.ReadFile(filepath.Join(root, "tetra"))
		_, secondErr := os.Lstat(filepath.Join(root, "t"))
		if firstErr != nil || string(first) != "replacement" || !os.IsNotExist(secondErr) {
			t.Fatalf("concurrent replacement changed on failure: %q %v %v", first, firstErr, secondErr)
		}
	})
	t.Run("pre-link-failure-retains-candidate-state", func(t *testing.T) {
		root, task, binary, _ := newCase(t)
		wrong := sha256.Sum256([]byte("wrong binary"))
		err := publishAndRecordHostV2(root, task, binary, wrong,
			hostReceiptV2{Schema: "tetra.runtime-object.standalone-static.host-build.v2"}, nil)
		if err == nil {
			t.Fatal("wrong candidate digest was accepted")
		}
		got := readReceipt(t, task)
		if got.PublicationState != "candidate" || len(got.Outputs) != 0 || len(got.LinkSucceeded) != 0 ||
			len(got.ObservedOutputs) != 2 || got.ObservedOutputs[0].State != "absent" ||
			got.ObservedOutputs[1].State != "absent" || got.Failure == "" || got.Recovery == "" {
			t.Fatalf("pre-link failure was not recorded as candidate: %#v", got)
		}
	})
	t.Run("success-reads-back-both-before-status", func(t *testing.T) {
		root, task, binary, hash := newCase(t)
		if err := publishAndRecordHostV2(root, task, binary, hash,
			hostReceiptV2{Schema: "tetra.runtime-object.standalone-static.host-build.v2"}, nil); err != nil {
			t.Fatal(err)
		}
		got := readReceipt(t, task)
		if got.PublicationState != "published" ||
			!reflect.DeepEqual(got.Outputs, []string{"tetra", "t"}) ||
			!reflect.DeepEqual(got.LinkSucceeded, []string{"tetra", "t"}) ||
			len(got.ObservedOutputs) != 2 || got.Failure != "" {
			t.Fatalf("successful pair has no exact publication status: %#v", got)
		}
		for index, name := range got.Outputs {
			if err := requireSHAFileV2(filepath.Join(root, name), hash); err != nil {
				t.Fatal(err)
			}
			if got.ObservedOutputs[index].Name != name || got.ObservedOutputs[index].State != "regular" ||
				got.ObservedOutputs[index].SHA256 != hex.EncodeToString(
					hash[:],
				) || got.ObservedOutputs[index].Identity == "" {
				t.Fatalf("published destination lacks readback identity: %#v", got.ObservedOutputs[index])
			}
		}
	})
}
