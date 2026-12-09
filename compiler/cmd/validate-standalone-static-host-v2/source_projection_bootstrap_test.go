package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/runtimeobjecttrustgen"
)

const projectionHelperIdentityV3 = "repo/scripts/tools/rtm_v1_projection_v3.py"

func projectionRepositoryFixtureV3(t *testing.T) (string, []sourceInputV2) {
	t.Helper()
	repository, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	var records []sourceInputV2
	for _, name := range []string{"generated_linux_x64_v1.go", "generated_denials_v1.go"} {
		identity := "repo/compiler/runtime/runtimeobjecttrust/" + name
		raw, err := os.ReadFile(filepath.Join(repository, identity[5:]))
		if err != nil {
			t.Fatal(err)
		}
		projected, err := runtimeobjecttrustgen.ProjectRTMV1GeneratedSourceV3(identity, raw)
		if err != nil {
			t.Fatal(err)
		}
		record := sourceRecordV2(identity, "Repository", 14, projected)
		if record.SHA256 == sourceRecordV2(identity, "Repository", 1, raw).SHA256 {
			t.Fatal("fixture does not distinguish the projection from a raw digest")
		}
		records = append(records, record)
		writeTestFileV2(t, filepath.Join(root, identity[5:]), raw)
	}
	return root, records
}

func TestSourceProjectionV3RepositoryVerifierUsesClosedProjection(t *testing.T) {
	for _, index := range []int{0, 1} {
		t.Run(fmt.Sprintf("input-%d", index), func(t *testing.T) {
			root, records := projectionRepositoryFixtureV3(t)
			if err := verifyRepositoryInputsV2(root, records); err != nil {
				t.Fatalf("unchanged projected inputs refused: %v", err)
			}
			path := filepath.Join(root, records[index].Path[5:])
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw[3] ^= 1
			writeTestFileV2(t, path, raw)
			want := "repository source changed: " + records[index].Path + ": <nil>"
			if err := verifyRepositoryInputsV2(root, records); err == nil || err.Error() != want {
				t.Fatalf("unmasked one-byte change: got %v, want %q", err, want)
			}
		})
	}
}

type projectionBootstrapFixtureV3 struct {
	root, inventory, stub string
	records               []sourceInputV2
}

func (fixture *projectionBootstrapFixtureV3) writeInventory(t *testing.T) {
	t.Helper()
	raw, err := json.Marshal(inventoryRootV2{
		Schema: "tetra.runtime-object-trust-manifest.standalone-static.v2",
		Target: "linux-x64", Inputs: fixture.records,
	})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFileV2(t, fixture.inventory, raw)
}

func projectionBootstrapFixtureForTestV3(t *testing.T) projectionBootstrapFixtureV3 {
	t.Helper()
	root, records := projectionRepositoryFixtureV3(t)
	for _, identity := range []string{
		"repo/cli/internal/cmd/tetra_core.go",
		"repo/compiler/cmd/validate-standalone-static-host-v2/main.go",
	} {
		raw := []byte(identity + "\n")
		writeTestFileV2(t, filepath.Join(root, identity[5:]), raw)
		records = append(records, sourceRecordV2(identity, "Repository", 1, raw))
	}
	stub := filepath.Join(root, "source-view/inert_generated.go")
	stubBytes := []byte("package runtimeobjecttrust\n")
	writeTestFileV2(t, stub, stubBytes)
	records = append(records, sourceRecordV2(
		"source-view/repo/"+generatedGoV2, "SourceView", 12, stubBytes,
	))
	for len(records) < 99 {
		identity := fmt.Sprintf("repo/padding/source-%d.txt", len(records))
		raw := []byte(identity + "\n")
		writeTestFileV2(t, filepath.Join(root, identity[5:]), raw)
		records = append(records, sourceRecordV2(identity, "Repository", 4, raw))
	}
	helper, err := os.ReadFile(filepath.Join("../../..", projectionHelperIdentityV3[5:]))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFileV2(t, filepath.Join(root, projectionHelperIdentityV3[5:]), helper)
	records = append(records, sourceRecordV2(
		projectionHelperIdentityV3, "Repository", 4, helper,
	))
	return projectionBootstrapFixtureV3{
		root: root, inventory: filepath.Join(root, "inventory.json"),
		stub: stub, records: records,
	}
}

func TestSourceProjectionV3BootstrapChecksHelperBeforeExecution(t *testing.T) {
	script, err := os.ReadFile("../../../scripts/dev/bootstrap-standalone-static-v2.sh")
	if err != nil {
		t.Fatal(err)
	}
	anchor := []byte(`/usr/bin/python3 - "$repo_root" "$inventory" "$source_stub" <<'PY'` + "\n")
	start := bytes.Index(script, anchor)
	if start < 0 {
		t.Fatal("repository preflight is absent")
	}
	start += len(anchor)
	end := bytes.Index(script[start:], []byte("\nPY\n"))
	if end < 0 {
		t.Fatal("repository preflight terminator is absent")
	}
	preflight := script[start : start+end]
	for _, name := range []string{
		"linux-unmasked-byte", "denials-unmasked-byte", "ordinary-unmasked-byte",
		"source-view-unmasked-byte", "helper-unverified-code", "helper-wrong-kind",
		"helper-wrong-class", "helper-wrong-byte-count", "helper-duplicate",
		"helper-symlink", "projection-wrong-kind", "projection-unlisted-path",
	} {
		t.Run(name, func(t *testing.T) {
			fixture := projectionBootstrapFixtureForTestV3(t)
			run := func() ([]byte, error) {
				fixture.writeInventory(t)
				command := exec.Command(
					"/usr/bin/python3", "-", fixture.root, fixture.inventory, fixture.stub,
				)
				command.Stdin = bytes.NewReader(preflight)
				return command.CombinedOutput()
			}
			if output, err := run(); err != nil || len(output) != 0 {
				t.Fatalf("unchanged projected preflight: %v: %s", err, output)
			}
			helperIndex := len(fixture.records) - 1
			helperPath := filepath.Join(fixture.root, projectionHelperIdentityV3[5:])
			want := "standalone static host V2: repository source differs"
			mutateByte := func(path string) {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				raw[3] ^= 1
				writeTestFileV2(t, path, raw)
			}
			switch name {
			case "linux-unmasked-byte", "denials-unmasked-byte", "ordinary-unmasked-byte":
				index := map[string]int{
					"linux-unmasked-byte": 0, "denials-unmasked-byte": 1,
					"ordinary-unmasked-byte": 2,
				}[name]
				mutateByte(filepath.Join(fixture.root, fixture.records[index].Path[5:]))
			case "source-view-unmasked-byte":
				mutateByte(fixture.stub)
			case "helper-unverified-code":
				raw, err := os.ReadFile(helperPath)
				if err != nil {
					t.Fatal(err)
				}
				end := bytes.IndexByte(raw, '\n')
				poison := []byte("raise RuntimeError('UNVERIFIED_HELPER_EXECUTED')")
				if end < len(poison) {
					t.Fatal("helper header is too short for a same-length execution sentinel")
				}
				for index := 0; index < end; index++ {
					raw[index] = ' '
				}
				copy(raw[:end], poison)
				writeTestFileV2(t, helperPath, raw)
				want = "standalone static host V2: projection helper bytes differ"
			case "helper-wrong-kind":
				fixture.records[helperIndex].Kind = 14
				want = "standalone static host V2: projection helper row differs"
			case "helper-wrong-class":
				fixture.records[helperIndex].Class = "SourceView"
				want = "standalone static host V2: projection helper row differs"
			case "helper-wrong-byte-count":
				fixture.records[helperIndex].Bytes++
				want = "standalone static host V2: projection helper bytes differ"
			case "helper-duplicate":
				fixture.records = append(fixture.records, fixture.records[helperIndex])
				want = "standalone static host V2: projection helper row differs"
			case "helper-symlink":
				if err := os.Rename(helperPath, helperPath+".target"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(helperPath+".target", helperPath); err != nil {
					t.Fatal(err)
				}
				want = "standalone static host V2: projection helper symlink"
			case "projection-wrong-kind":
				fixture.records[0].Kind = 1
				want = "RTM projection V3: projection path/kind changed"
			case "projection-unlisted-path":
				fixture.records[2].Kind = 14
				want = "RTM projection V3: projection path/kind changed"
			}
			output, err := run()
			if err == nil || !strings.HasSuffix(strings.TrimSpace(string(output)), want) {
				t.Fatalf("mutation refusal: got %v: %s; want %q", err, output, want)
			}
			if strings.Contains(string(output), "UNVERIFIED_HELPER_EXECUTED") {
				t.Fatal("the preflight executed helper bytes before their raw pin check")
			}
		})
	}
}
