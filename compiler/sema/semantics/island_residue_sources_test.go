package semantics

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

func TestIslandResidueSourcesV10CheckedContracts(t *testing.T) {
	for _, name := range []string{
		"island_cache_pool_service", "memory_island_alias_region_service",
		"memory_island_generic_box_region_service",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "..", "examples", "services", "microservices", "memory",
				"islands", "core", name+".tetra")
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file, err := frontend.ParseFile(source, path)
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, fn := range checked.Funcs {
				sig := checked.FuncSigs[fn.Name]
				if sig.ReleaseLifecycleUnsupported != "" {
					t.Fatalf("proved Island corpus frame retained a quarantine: %s: %q",
						fn.Name, sig.ReleaseLifecycleUnsupported)
				}
				if name == "island_cache_pool_service" && fn.Decl.Name == "make_pair" {
					if sig.ReturnOwnership != "borrow" || sig.ReturnReleaseDescriptor != nil ||
						len(sig.ReturnOwnerSummary) != 2 || len(sig.ReturnRegionSummary) != 2 {
						t.Fatal("view carrier acquired independent allocation authority")
					}
					for field, param := range map[string]int{"hot": 0, "cold": 1} {
						owners := sig.ReturnOwnerSummary[field]
						if len(owners) != 1 || owners[0].ParamIndex != param ||
							owners[0].ParamPath != "" || sig.ReturnRegionSummary[field] != param {
							t.Fatalf("view field %s lost its exact Island parameter", field)
						}
					}
				}
				t.Logf("%s resource=%d/%q summary=%v region=%v owner=%v release=%+v marker=%q",
					fn.Name, sig.ReturnResourceParam, sig.ReturnResourcePath,
					sig.ReturnResourceSummary, sig.ReturnRegionSummary, sig.ReturnOwnerSummary,
					sig.ReturnReleaseDescriptor, sig.ReleaseLifecycleUnsupported)
			}
		})
	}
}
