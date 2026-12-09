package plir

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

const asyncNativeLifecycleFixtureV3 = `
async func step(value: Int) -> Int:
    return value

async func sink(bytes: consume []u8) -> Int
uses mem:
    return bytes.len

async func work(flag: Int) -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    let offset: Int = await step(flag)
    drop(bytes)
    return offset

func main() -> Int:
    return 0
`

func TestAsyncNativeLifecycleCertificateV3(t *testing.T) {
	checked, program, source, certificate := buildAsyncNativeLifecycleV3(
		t,
		asyncNativeLifecycleFixtureV3,
		"work",
	)
	if certificate.Schema != AsyncNativeLifecycleSchemaV3 ||
		certificate.PLIRFunctionDigest == "" ||
		certificate.CallerCallABI.LogicalDigest == "" ||
		certificate.CallerCallABI.Physical.PhysicalDigest == "" ||
		len(certificate.ConditionalLifecycle) == 0 ||
		len(certificate.ReleaseDescriptors) == 0 ||
		len(certificate.Suspensions) != 1 {
		t.Fatalf("incomplete PLIR certificate: %#v", certificate)
	}
	foundFrame := false
	for _, suspension := range certificate.Suspensions {
		if suspension.OperationID == "" || suspension.SourceAwaitNodeID == "" ||
			suspension.Source == "" || suspension.AwaitedFunctionID == "" ||
			suspension.AwaitedCallABI.LogicalDigest == "" ||
			suspension.AwaitedCallABI.Physical.PhysicalDigest == "" ||
			suspension.FrameLayoutDigest == "" ||
			suspension.ResumeEdgeID == "" || suspension.CancelEdgeID == "" ||
			suspension.DestroyEdgeID == "" || len(suspension.BindingStates) == 0 {
			t.Fatalf("incomplete suspension proof: %#v", suspension)
		}
		if len(suspension.TerminalClaimants) != 1 ||
			suspension.TerminalClaimants[0].WinnerCardinality != 1 ||
			len(suspension.TerminalClaimants[0].CoveredOutcomes) != 5 ||
			!suspension.TerminalClaimants[0].ExcludesFrameReaders ||
			!suspension.TerminalClaimants[0].ReleasesFrameLast {
			t.Fatalf("terminal claimant = %#v", suspension.TerminalClaimants)
		}
		for _, frame := range suspension.LiveOwnedFrameFacts {
			if frame.Role == AsyncFrameBindingCaptureV1 &&
				frame.BindingDigest != "" &&
				frame.DescriptorID != "" &&
				len(frame.TokenValueIDs) != 0 {
				foundFrame = true
			}
		}
	}
	if !foundFrame {
		t.Fatalf("certificate has no live captured frame owner: %#v", certificate.Suspensions)
	}
	if err := ValidateAsyncNativeLifecycleCertificateV3(
		checked,
		program,
		source,
		certificate,
	); err != nil {
		t.Fatalf("ValidateAsyncNativeLifecycleCertificateV3: %v", err)
	}
}

func TestAsyncNativeLifecycleCertificateMutationMatrixV3(t *testing.T) {
	checked, program, source, original := buildAsyncNativeLifecycleV3(
		t,
		asyncNativeLifecycleFixtureV3,
		"work",
	)
	frameIndex := -1
	for index := range original.Suspensions {
		if len(original.Suspensions[index].LiveOwnedFrameFacts) != 0 {
			frameIndex = index
			break
		}
	}
	if frameIndex < 0 {
		t.Fatal("fixture has no live frame fact")
	}
	for _, test := range []struct {
		name      string
		recompute bool
		mutate    func(*AsyncNativeLifecycleCertificateV3)
	}{
		{
			name:      "conditional_lifecycle",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.ConditionalLifecycle = value.ConditionalLifecycle[1:]
			},
		},
		{
			name:      "conditional_lifecycle_altered",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.ConditionalLifecycle[0].Event = "altered"
			},
		},
		{
			name:      "binding_state",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[frameIndex].BindingStates[0].PossibleBefore = nil
			},
		},
		{
			name:      "live_frame_fact",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[frameIndex].LiveOwnedFrameFacts = nil
			},
		},
		{
			name:      "frame_descriptor",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[frameIndex].LiveOwnedFrameFacts[0].DescriptorID =
					"release:sha256:altered"
			},
		},
		{
			name:      "release_descriptor",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.ReleaseDescriptors = value.ReleaseDescriptors[1:]
			},
		},
		{
			name:      "call_abi",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.CallerCallABI.Physical.PhysicalDigest = "sha256:altered"
			},
		},
		{
			name:      "awaited_call_abi",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].AwaitedCallABI.LogicalDigest = "sha256:altered"
			},
		},
		{
			name:      "frame_layout",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].FrameLayoutDigest = "async-frame:sha256:altered"
			},
		},
		{
			name:      "cleanup",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].CleanupDigest = "cleanup:sha256:altered"
			},
		},
		{
			name:      "resume_edge",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].ResumeEdgeID = "altered:resume"
			},
		},
		{
			name:      "cancel_edge",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].CancelEdgeID = "altered:cancel"
			},
		},
		{
			name:      "destroy_edge",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].DestroyEdgeID = "altered:destroy"
			},
		},
		{
			name:      "terminal_claimant_missing",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].TerminalClaimants = nil
			},
		},
		{
			name:      "terminal_claimant_duplicated",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				claim := value.Suspensions[0].TerminalClaimants[0]
				value.Suspensions[0].TerminalClaimants = append(
					value.Suspensions[0].TerminalClaimants,
					claim,
				)
			},
		},
		{
			name:      "terminal_claimant_altered",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Suspensions[0].TerminalClaimants[0].ReleasesFrameLast = false
			},
		},
		{
			name:      "source_certificate",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.SourceCertificateDigest = "async-admission:sha256:altered"
			},
		},
		{
			name:      "plir_identity",
			recompute: true,
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.PLIRFunctionDigest = "plir-function:sha256:altered"
			},
		},
		{
			name: "digest",
			mutate: func(value *AsyncNativeLifecycleCertificateV3) {
				value.Digest = "async-lifecycle:sha256:altered"
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			mutated := cloneAsyncNativeLifecycleV3(t, original)
			test.mutate(&mutated)
			if test.recompute {
				var err error
				mutated.Digest, err = asyncNativeLifecycleDigestV3(mutated)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := ValidateAsyncNativeLifecycleCertificateV3(
				checked,
				program,
				source,
				mutated,
			); err == nil {
				t.Fatal("mutated PLIR certificate was accepted")
			}
		})
	}
}

func TestAsyncNativeLifecycleCorpusV3(t *testing.T) {
	root := repoRootForTest(t)
	rows := []struct {
		path     string
		function string
		admit    bool
		reason   string
	}{
		{"examples/actors/async/async_smoke.tetra", "caller", true, ""},
		{"examples/actors/async/core_async_smoke.tetra", "lib.core.async.pair_sum", true, ""},
		{
			"examples/cli/flow/flow_grammar_surface_smoke.tetra",
			"examples.cli.flow.flow_grammar_surface_smoke.async_caller",
			true,
			"",
		},
		{
			"examples/services/microservices/backend/misc/backend_sync_async_status_service.tetra",
			"lib.core.async.pair_sum",
			true,
			"",
		},
		{
			"examples/services/microservices/compiler_async_interface_pack/app/main.tetra",
			"lib.asyncs.score",
			true,
			"",
		},
		asyncNativeCorpusRefusalV3(
			"compiler_async_optional_pack",
			"lib.async_optionals.boxed_score",
			semantics.AsyncNativeRefusalTypedCarrierV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_slice_memory_pack",
			"lib.async_slice_memory.sum_local",
			semantics.AsyncNativeRefusalBorrowedU8V3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_slice_lane_memory_pack",
			"lib.async_slice_lanes.sum_i32_local",
			semantics.AsyncNativeRefusalCollectionV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_slice_shape_pack",
			"lib.async_slice_shapes.sum_optional_local",
			semantics.AsyncNativeRefusalCollectionV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_string_memory_pack",
			"lib.async_string_memory.score_local",
			semantics.AsyncNativeRefusalStringV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_optional_generic_string_pack",
			"lib.async_string_shapes.score_optional_local",
			semantics.AsyncNativeRefusalStringV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_resource_pack",
			"lib.async_resources.relay_task",
			semantics.AsyncNativeRefusalAffineV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_resource_wrapper_pack",
			"lib.async_wrappers.relay_task_box",
			semantics.AsyncNativeRefusalAffineV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_generic_resource_pack",
			"lib.async_generics.relay_int",
			semantics.AsyncNativeRefusalTypedCarrierV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_throw_resource_pack",
			"lib.async_throw_resources.relay_task",
			semantics.AsyncNativeRefusalAffineV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_throw_resource_wrapper_pack",
			"lib.async_throw_wrappers.relay_task_box",
			semantics.AsyncNativeRefusalAffineV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_throw_generic_resource_pack",
			"lib.async_throw_generics.relay_int",
			semantics.AsyncNativeRefusalTypedCarrierV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_memory_pack",
			"lib.async_memory.relay_sum",
			semantics.AsyncNativeRefusalInoutV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_throw_memory_ptr_pack",
			"lib.async_throw_memory.load_local",
			semantics.AsyncNativeRefusalPointerV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_optional_memory_ptr_pack",
			"lib.async_optional_memory.load_optional_local",
			semantics.AsyncNativeRefusalPointerV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_generic_memory_ptr_pack",
			"lib.async_generic_memory.load_generic_local",
			semantics.AsyncNativeRefusalPointerV3,
		),
		asyncNativeCorpusRefusalV3(
			"compiler_async_enum_memory_ptr_pack",
			"lib.async_enum_memory.load_route_local",
			semantics.AsyncNativeRefusalPointerV3,
		),
	}
	if len(rows) != 22 {
		t.Fatalf("corpus rows = %d, want 22", len(rows))
	}
	for index, row := range rows {
		t.Run(filepath.Base(filepath.Dir(row.path)), func(t *testing.T) {
			world, err := module.LoadWorld(filepath.Join(root, filepath.FromSlash(row.path)))
			if err != nil {
				t.Fatalf("LoadWorld: %v", err)
			}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				TargetTriple:                "linux-x64",
				RequireMain:                 true,
				CanonicalAggregateReleaseV1: true,
			})
			if err != nil {
				t.Fatalf("CheckWorldOpt: %v", err)
			}
			source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(
				checked,
				row.function,
			)
			if !row.admit {
				var refusal *semantics.AsyncNativeAdmissionRefusalV3
				if !errors.As(err, &refusal) || refusal.Reason != row.reason {
					t.Fatalf("row %d refusal = %v, want %q", index+1, err, row.reason)
				}
				t.Logf(
					"P1-CORPUS row=%02d refusal=%s reason=%s",
					index+1,
					refusal.Code,
					refusal.Reason,
				)
				return
			}
			if err != nil {
				t.Fatalf("row %d source certificate: %v", index+1, err)
			}
			program, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("row %d FromCheckedProgram: %v", index+1, err)
			}
			lifecycle, err := BuildAsyncNativeLifecycleCertificateV3(
				checked,
				program,
				source,
			)
			if err != nil {
				t.Fatalf("row %d lifecycle certificate: %v", index+1, err)
			}
			t.Logf(
				"P1-CORPUS row=%02d source=%s lifecycle=%s",
				index+1,
				source.Digest,
				lifecycle.Digest,
			)
		})
	}
}

func asyncNativeCorpusRefusalV3(
	pack string,
	function string,
	reason string,
) struct {
	path     string
	function string
	admit    bool
	reason   string
} {
	return struct {
		path     string
		function string
		admit    bool
		reason   string
	}{
		path:     "examples/services/microservices/" + pack + "/app/main.tetra",
		function: function,
		reason:   reason,
	}
}

func buildAsyncNativeLifecycleV3(
	t *testing.T,
	sourceText string,
	function string,
) (
	*semantics.CheckedProgram,
	*Program,
	semantics.AsyncNativeAdmissionCertificateV3,
	AsyncNativeLifecycleCertificateV3,
) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(sourceText), "async-native-lifecycle-v3.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(checked, function)
	if err != nil {
		t.Fatalf("BuildAsyncNativeAdmissionCertificateV3: %v", err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	certificate, err := BuildAsyncNativeLifecycleCertificateV3(
		checked,
		program,
		source,
	)
	if err != nil {
		t.Fatalf("BuildAsyncNativeLifecycleCertificateV3: %v", err)
	}
	return checked, program, source, certificate
}

func cloneAsyncNativeLifecycleV3(
	t *testing.T,
	value AsyncNativeLifecycleCertificateV3,
) AsyncNativeLifecycleCertificateV3 {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var clone AsyncNativeLifecycleCertificateV3
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}

func TestAsyncNativeLifecycleStillHasNoAdmissionHookV3(t *testing.T) {
	file, err := frontend.ParseFile(
		[]byte(asyncNativeLifecycleFixtureV3),
		"async-native-lifecycle-v3.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err == nil || !strings.Contains(err.Error(), "ASYNCV2001") {
		t.Fatalf("explicit-v2 admission changed: %v", err)
	}
	backendErr := ir.RejectSynchronousAsyncFallbackV1("linux-x64", ir.IRFunc{
		Name: "work",
		Instrs: []ir.IRInstr{{
			Name:                 "step",
			HasAsyncSuspendPoint: true,
		}},
	})
	if backendErr == nil || !strings.Contains(backendErr.Error(), "ASYNCV1001") {
		t.Fatalf("backend async fallback changed: %v", backendErr)
	}
}
