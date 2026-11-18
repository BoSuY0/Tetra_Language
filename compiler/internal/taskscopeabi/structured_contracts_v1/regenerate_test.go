package structuredcontractsv1

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

const repositoryRootV1 = "../../../.."

func TestStructuredContractsV1RegeneratesRepositoryJSONExactly(t *testing.T) {
	input, err := LoadInputsV1(repositoryRootV1)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := RegenerateV1(input)
	if err != nil {
		t.Fatal(err)
	}
	outputs := artifacts.JSONArtifactPathsV1()
	paths := make([]string, 0, len(outputs))
	for path := range outputs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		disk, err := os.ReadFile(filepath.Join(repositoryRootV1, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(disk, outputs[path]) {
			t.Errorf("%s: regenerated %d bytes differ from %d disk bytes", path,
				len(outputs[path]), len(disk))
		}
	}
	derived := artifacts.Derived
	if derived.MappingBytes != 46_153_728 || derived.ScopeRows != 131_104 ||
		derived.BindingMappingBytes != 2_113_536 || derived.Deadline.Bytes != 548_864 ||
		derived.CompleteFixedBytes != 114_311_168 || derived.DynamicStateBytes != 422_559_744 {
		t.Fatalf("derived selection drift: %+v", derived.Deadline)
	}
}

func TestStructuredContractsV1GoArtifactsBindDerivedRows(t *testing.T) {
	input, err := LoadInputsV1(repositoryRootV1)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := RegenerateV1(input)
	if err != nil {
		t.Fatal(err)
	}
	for path, check := range map[string]func([]byte, ArtifactsV1) error{
		ScopeLayoutGoPathV1: CheckScopeLayoutGoV1,
		IOBindingGoPathV1:   CheckIOBindingGoV1,
	} {
		source, err := os.ReadFile(filepath.Join(repositoryRootV1, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if err := check(source, artifacts); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestStructuredContractsV1ReportRefusesMutatedGoArtifact(t *testing.T) {
	input, err := LoadInputsV1(repositoryRootV1)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := RegenerateV1(input)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repositoryRootV1, filepath.FromSlash(IOBindingGoPathV1))
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string][2]string{
		"binding_count": {
			"KernelScopeOperationBindingCountV1        = 33024",
			"KernelScopeOperationBindingCountV1        = 33280",
		},
		"binding_offset": {"_ [48 - _taskScopeBindingActualOffset5]byte",
			"_ [40 - _taskScopeBindingActualOffset5]byte"},
	}
	for name, mutation := range mutations {
		mutated := bytes.Replace(source, []byte(mutation[0]), []byte(mutation[1]), 1)
		if bytes.Equal(mutated, source) {
			t.Fatalf("%s: mutation did not apply", name)
		}
		if err := CheckIOBindingGoV1(mutated, artifacts); RejectionCodeV1(err) != "GO_ARTIFACT" {
			t.Fatalf("%s: got %v, want GO_ARTIFACT", name, err)
		}
	}
}
