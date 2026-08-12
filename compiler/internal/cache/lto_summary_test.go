package cache

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/semantics"
)

func TestIncrementalModuleSummaryV1RecordsDependencyHashContractAndRejectsConsumers(
	t *testing.T,
) {
	sigs := map[string]semantics.FuncSig{
		"math.core.add": {
			ParamTypes: []string{"i32", "i32"},
			ReturnType: "i32",
			Public:     true,
		},
	}
	typeSigs := map[string]string{
		"math.core.Vec": "struct{x:i32,y:i32}",
	}
	depHash1, err := DepSigHashFromDepsWithInterfaceHashes(
		[]string{"math.core.add"},
		[]string{"math.core.Vec"},
		sigs,
		typeSigs,
		map[string]string{"math.core": "sha256:1111"},
	)
	if err != nil {
		t.Fatalf("DepSigHashFromDepsWithInterfaceHashes hash1: %v", err)
	}
	depHash2, err := DepSigHashFromDepsWithInterfaceHashes(
		[]string{"math.core.add"},
		[]string{"math.core.Vec"},
		sigs,
		typeSigs,
		map[string]string{"math.core": "sha256:2222"},
	)
	if err != nil {
		t.Fatalf("DepSigHashFromDepsWithInterfaceHashes hash2: %v", err)
	}
	if depHash1 == depHash2 {
		t.Fatalf("interface hash drift did not affect dependency hash")
	}
	profile := cacheProfileForTest(
		t,
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)

	summary, err := BuildIncrementalModuleSummary(IncrementalModuleSummaryInput{
		Module:             "app.main",
		Target:             "linux-x64",
		BuildTag:           "alloc-stack-v1",
		Source:             []byte("module app.main\n"),
		DependencyHash:     depHash1,
		PublicAPIHash:      "sha256:api1111",
		ExternalCallees:    []string{"math.core.add"},
		ExternalTypeDeps:   []string{"math.core.Vec"},
		RequirementProfile: profile,
	})
	if err != nil {
		t.Fatalf("BuildIncrementalModuleSummary: %v", err)
	}
	if summary.SchemaVersion != IncrementalModuleSummarySchemaVersion {
		t.Fatalf("schema = %q", summary.SchemaVersion)
	}
	if summary.MemoryCallABI != callabi.MemoryCallABIContractDigestV3 {
		t.Fatalf("memory CallABI = %q", summary.MemoryCallABI)
	}
	if summary.ObjectFormat != tobj.ObjectFormatIdentityV8 ||
		summary.ObjectRequirementSchema != tobj.ObjectRequirementProfileSchemaV1 ||
		summary.ObjectRequirementBits != uint64(profile.Requirements) ||
		len(summary.ObjectContractRows) != len(profile.Rows) {
		t.Fatalf("TOBJ v8 requirement identity = %#v", summary)
	}
	wantTableDigest, err := tobj.ObjectContractTableDigestV1(profile)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ObjectContractTableHash != formatSummaryHash(wantTableDigest) {
		t.Fatalf(
			"object contract table digest = %q, want %q",
			summary.ObjectContractTableHash,
			formatSummaryHash(wantTableDigest),
		)
	}
	if summary.RuntimeObjectManifestHash == "" ||
		summary.RuntimeObjectProducerSetHash == "" ||
		summary.RuntimeObjectArchitectureHash == "" ||
		summary.RuntimeObjectRegistryHash == "" ||
		summary.RuntimeObjectTargetID != 1 ||
		summary.RuntimeObjectTransformVersion != 1 {
		t.Fatalf("runtime-object trust LTO identity is incomplete: %#v", summary)
	}
	if summary.Module != "app.main" || summary.Target != "linux-x64" ||
		summary.BuildTag != "alloc-stack-v1" {
		t.Fatalf("summary identity = %#v", summary)
	}
	if !strings.HasPrefix(summary.SourceHash, "sha256:") {
		t.Fatalf("source hash = %q", summary.SourceHash)
	}
	if summary.DependencyHash != fmt.Sprintf("sha256:%x", depHash1) {
		t.Fatalf("dependency hash = %q, want hash1", summary.DependencyHash)
	}
	if summary.DependencyHash == fmt.Sprintf("sha256:%x", depHash2) {
		t.Fatalf("summary dependency hash ignored interface hash drift")
	}
	if summary.CodegenConsumer || summary.LinkerConsumer {
		t.Fatalf("summary must be non-consumer evidence only: %#v", summary)
	}
	for _, row := range []string{
		"source_hash",
		"dependency_hash_contract",
		"public_api_hash",
		"cross_module_signature_inputs",
		"memory_call_abi_v3",
		"tobj_v8_requirement_bits",
		"object_contract_dependency_rows",
		"object_contract_table_digest",
		"runtime_object_manifest_digest",
		"runtime_object_producer_set_digest",
		"runtime_object_architecture_digest",
		"runtime_object_registry_digest",
		"runtime_object_target_transform",
		"non_consumer_boundary",
	} {
		if !containsString(summary.ValidationRows, row) {
			t.Fatalf(
				"summary missing validation row %q: %#v",
				row,
				summary.ValidationRows,
			)
		}
	}

	encoded, err := MarshalIncrementalModuleSummary(summary)
	if err != nil {
		t.Fatalf("MarshalIncrementalModuleSummary: %v", err)
	}
	decoded, err := ParseIncrementalModuleSummary(encoded)
	if err != nil {
		t.Fatalf("ParseIncrementalModuleSummary: %v", err)
	}
	reencoded, err := MarshalIncrementalModuleSummary(decoded)
	if err != nil {
		t.Fatalf("MarshalIncrementalModuleSummary(decoded): %v", err)
	}
	if string(encoded) != string(reencoded) {
		t.Fatalf(
			"summary JSON not canonical:\n got %s\nwant %s",
			string(reencoded),
			string(encoded),
		)
	}

	for name, mutate := range map[string]func(IncrementalModuleSummary) IncrementalModuleSummary{
		"wrong schema": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.SchemaVersion = "tetra.incremental.module_summary.v1"
			return s
		},
		"missing memory CallABI": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.MemoryCallABI = ""
			return s
		},
		"missing dependency hash": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.DependencyHash = ""
			return s
		},
		"missing dependency validation row": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.ValidationRows = []string{
				"source_hash",
				"public_api_hash",
				"cross_module_signature_inputs",
				"memory_call_abi_v3",
				"non_consumer_boundary",
			}
			return s
		},
		"wrong object format": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.ObjectFormat = "TOBJ-v7"
			return s
		},
		"missing requirement row": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.ObjectContractRows = append(
				[]IncrementalObjectContractRowV1(nil),
				s.ObjectContractRows[:len(s.ObjectContractRows)-1]...,
			)
			return s
		},
		"tampered requirement bits": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.ObjectRequirementBits = 0
			return s
		},
		"tampered requirement digest": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.ObjectContractRows = append(
				[]IncrementalObjectContractRowV1(nil),
				s.ObjectContractRows...,
			)
			s.ObjectContractRows[0].Digest = "sha256:" + strings.Repeat("01", 32)
			return s
		},
		"tampered runtime manifest": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.RuntimeObjectManifestHash = "sha256:" + strings.Repeat("01", 32)
			return s
		},
		"omitted runtime producer": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.RuntimeObjectProducerSetHash = ""
			return s
		},
		"tampered runtime architecture": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.RuntimeObjectArchitectureHash = "sha256:" + strings.Repeat("02", 32)
			return s
		},
		"tampered runtime registry": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.RuntimeObjectRegistryHash = "sha256:" + strings.Repeat("03", 32)
			return s
		},
		"tampered runtime target": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.RuntimeObjectTargetID++
			return s
		},
		"tampered runtime transform": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.RuntimeObjectTransformVersion++
			return s
		},
		"codegen consumer": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.CodegenConsumer = true
			return s
		},
		"linker consumer": func(s IncrementalModuleSummary) IncrementalModuleSummary {
			s.LinkerConsumer = true
			return s
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateIncrementalModuleSummary(mutate(summary)); err == nil {
				t.Fatalf("ValidateIncrementalModuleSummary accepted %s", name)
			}
		})
	}
}

func TestLTOSummaryBindsExactTaskResultTOBJv8Identity(t *testing.T) {
	profile := cacheProfileForTest(
		t,
		"linux-x64",
		tobj.ObjectRequirementTaskResultV1,
	)
	summary, err := BuildIncrementalModuleSummary(IncrementalModuleSummaryInput{
		Module:             "app.async",
		Target:             "linux-x64",
		Source:             []byte("async task result"),
		PublicAPIHash:      "sha256:task-result",
		RequirementProfile: profile,
	})
	if err != nil {
		t.Fatalf("build Task-result LTO summary: %v", err)
	}
	if summary.ObjectFormat != tobj.ObjectFormatIdentityV8 ||
		summary.ObjectRequirementBits&uint64(tobj.ObjectRequirementTaskResultV1) == 0 {
		t.Fatalf("Task-result LTO identity = %#v", summary)
	}
	const want = "sha256:591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa"
	taskRow := -1
	for index, row := range summary.ObjectContractRows {
		if row.Kind == uint32(tobj.ObjectContractTaskResultHeaderV1) {
			taskRow = index
			if row.Digest != want {
				t.Fatalf("Task-result LTO digest = %q, want %q", row.Digest, want)
			}
		}
	}
	if taskRow < 0 {
		t.Fatal("Task-result LTO row is absent")
	}

	for name, mutate := range map[string]func(*IncrementalModuleSummary){
		"TOBJ v7": func(value *IncrementalModuleSummary) {
			value.ObjectFormat = "TOBJ-v7"
		},
		"missing Task-result bit": func(value *IncrementalModuleSummary) {
			value.ObjectRequirementBits &^= uint64(tobj.ObjectRequirementTaskResultV1)
		},
		"missing Task-result row": func(value *IncrementalModuleSummary) {
			value.ObjectContractRows = append(
				value.ObjectContractRows[:taskRow:taskRow],
				value.ObjectContractRows[taskRow+1:]...,
			)
		},
		"tampered Task-result row": func(value *IncrementalModuleSummary) {
			value.ObjectContractRows[taskRow].Digest = "sha256:" + strings.Repeat("00", 32)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := summary
			bad.ObjectContractRows = append(
				[]IncrementalObjectContractRowV1(nil),
				summary.ObjectContractRows...,
			)
			mutate(&bad)
			if err := ValidateIncrementalModuleSummary(bad); err == nil {
				t.Fatalf("LTO summary accepted %s", name)
			}
		})
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
