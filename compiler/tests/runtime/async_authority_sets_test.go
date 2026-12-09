package compiler_test

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/runtime/buildruntime/actors"
	"tetra_language/compiler/runtime/buildruntime/execkernel"
	"tetra_language/compiler/sema/semantics"
)

// asyncAuthoritySetRowV3 names one candidate-set root by its own checked
// program: the example file and the async source function to admit.
type asyncAuthoritySetRowV3 struct {
	path     string
	function string
	exit     int
}

func asyncAuthoritySetRowsV3() []asyncAuthoritySetRowV3 {
	return []asyncAuthoritySetRowV3{
		{"examples/actors/async/async_smoke.tetra", "caller", 42},
		{"examples/actors/async/core_async_smoke.tetra", "lib.core.async.pair_sum", 42},
		{
			"examples/cli/flow/flow_grammar_surface_smoke.tetra",
			"examples.cli.flow.flow_grammar_surface_smoke.async_caller",
			4,
		},
		{
			"examples/services/microservices/backend/misc/backend_sync_async_status_service.tetra",
			"lib.core.async.pair_sum",
			0,
		},
		{
			"examples/services/microservices/compiler_async_interface_pack/app/main.tetra",
			"lib.asyncs.score",
			0,
		},
	}
}

func asyncAuthoritySetRepoRootV3(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			t.Fatalf("could not find repo root from %s", dir)
		}
		dir = next
	}
}

// TestAsyncAuthoritySetShapesV3 reports the per-root certificate shape so the
// native harness can be sized: suspension count, frame bytes per suspension.
func TestAsyncAuthoritySetShapesV3(t *testing.T) {
	root := asyncAuthoritySetRepoRootV3(t)
	for index, row := range asyncAuthoritySetRowsV3() {
		world, err := module.LoadWorld(filepath.Join(root, filepath.FromSlash(row.path)))
		if err != nil {
			t.Fatalf("row %d LoadWorld: %v", index+1, err)
		}
		checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
			TargetTriple:                "linux-x64",
			RequireMain:                 true,
			CanonicalAggregateReleaseV1: true,
		})
		if err != nil {
			t.Fatalf("row %d CheckWorldOpt: %v", index+1, err)
		}
		source, err := semantics.BuildAsyncNativeAdmissionCertificateV3(checked, row.function)
		if err != nil {
			t.Fatalf("row %d admission: %v", index+1, err)
		}
		program, err := plir.FromCheckedProgram(checked)
		if err != nil {
			t.Fatalf("row %d FromCheckedProgram: %v", index+1, err)
		}
		lifecycle, err := plir.BuildAsyncNativeLifecycleCertificateV3(checked, program, source)
		if err != nil {
			t.Fatalf("row %d lifecycle: %v", index+1, err)
		}
		leaf, err := actors.BuildAsyncSourceLeafV3(lifecycle)
		if err != nil {
			t.Fatalf("row %d leaf: %v", index+1, err)
		}
		ops := leaf.EntryV3().OperationsV3()
		frameBytes := make([]uint32, len(lifecycle.Suspensions))
		for sIndex := range lifecycle.Suspensions {
			contract, err := execkernel.BuildAsyncFrameNativeContractFromP1V3(lifecycle, sIndex)
			if err != nil {
				t.Fatalf("row %d contract %d: %v", index+1, sIndex, err)
			}
			frameBytes[sIndex] = contract.FrameBytesV3()
		}
		obj, err := leaf.ObjectV3()
		if err != nil {
			t.Fatalf("row %d object: %v", index+1, err)
		}
		t.Logf("SET row=%d fn=%s suspensions=%d ops=%d frameBytes=%v leafCode=%d exit=%d",
			index+1, row.function, len(lifecycle.Suspensions), len(ops), frameBytes,
			len(obj.Code), row.exit)
	}
}
