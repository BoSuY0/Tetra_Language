package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorsrt"
	structuredcontractsv1 "tetra_language/compiler/internal/taskscopeabi/structured_contracts_v1"
)

const repositoryRootV1 = "../../.."

// legacyReportV1 is exactly what the command printed before V1-066A.
func legacyReportV1(t *testing.T) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(actorsrt.ActorSystemLayoutReport(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

func TestActorSystemLayoutReportDefaultOutputUnchangedV1(t *testing.T) {
	want := legacyReportV1(t)
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Fatal("default stdout differs from the legacy report")
	}
	out := filepath.Join(t.TempDir(), "nested", "report.json")
	if code := run([]string{"-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("-out exit %d, stderr %q", code, stderr.String())
	}
	written, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, want) {
		t.Fatal("-out bytes differ from the legacy report")
	}
	if code := run([]string{"-unknown"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown flag exit %d, want 2", code)
	}
}

func TestActorSystemLayoutReportStructuredContractsV1(t *testing.T) {
	out := filepath.Join(t.TempDir(), "structured.json")
	var stdout, stderr bytes.Buffer
	args := []string{"--structured-contracts", "--root", repositoryRootV1, "--out", out}
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Schema          string `json:"schema"`
		Task            string `json:"task"`
		CompiledRuntime struct {
			Schema string `json:"schema"`
		} `json:"compiled_runtime"`
		Artifacts []struct {
			Check string `json:"check"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != structuredcontractsv1.ReportSchemaV1 || report.Task != "V1-066A" ||
		report.CompiledRuntime.Schema != "tetra.actor.structured-contracts.v1" ||
		len(report.Artifacts) != 9 {
		t.Fatalf("unexpected report header: %+v", report)
	}
	stdout.Reset()
	if code := run(nil, &stdout, &stderr); code != 0 ||
		!bytes.Equal(stdout.Bytes(), legacyReportV1(t)) {
		t.Fatal("structured mode leaked into the default report")
	}
}

// copyRootV1 copies every file the structured mode reads into a new root.
func copyRootV1(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	paths := []string{
		structuredcontractsv1.ActorLanguagePathV1, structuredcontractsv1.StructuredScopePathV1,
		structuredcontractsv1.ExecutionKernelPathV1, structuredcontractsv1.ObjectContractPathV1,
		structuredcontractsv1.DigestSuccessorPathV1, structuredcontractsv1.ScopeLayoutGoPathV1,
		structuredcontractsv1.IOBindingGoPathV1,
	}
	for path := range (structuredcontractsv1.ArtifactsV1{}).JSONArtifactPathsV1() {
		paths = append(paths, path)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(filepath.Join(repositoryRootV1, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestActorSystemLayoutReportStructuredContractsRefusesMutationV1(t *testing.T) {
	cases := []struct {
		name, path, old, new, diagnostic string
	}{
		{
			"binding_mapping", structuredcontractsv1.ExecutionKernelPathV1,
			"KernelScopeOperationBindingV1|size=64|align=64|count=33024|mapping_bytes=2113536",
			"KernelScopeOperationBindingV1|size=64|align=64|count=33024|mapping_bytes=2129920",
			"structured-contracts-v1: REJECT R5_BINDING_MAPPING: ",
		},
		{
			"go_artifact", structuredcontractsv1.IOBindingGoPathV1,
			"_ [48 - _taskScopeBindingActualOffset5]byte",
			"_ [40 - _taskScopeBindingActualOffset5]byte",
			"structured-contracts-v1: REJECT GO_ARTIFACT: binding prev_handle offset " +
				"assertion 40, derived 48\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := copyRootV1(t)
			target := filepath.Join(root, filepath.FromSlash(tc.path))
			raw, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(raw, []byte(tc.old)) != 1 {
				t.Fatalf("mutation anchor %q is not unique", tc.old)
			}
			raw = bytes.Replace(raw, []byte(tc.old), []byte(tc.new), 1)
			if err := os.WriteFile(target, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(root, "report.json")
			var stdout, stderr bytes.Buffer
			args := []string{"--structured-contracts", "--root", root, "--out", out}
			if code := run(args, &stdout, &stderr); code != 1 {
				t.Fatalf("exit %d, want 1", code)
			}
			if !strings.HasPrefix(stderr.String(), tc.diagnostic) {
				t.Fatalf("stderr %q, want prefix %q", stderr.String(), tc.diagnostic)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("a refused run wrote %s", out)
			}
		})
	}
}
